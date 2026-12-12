// Package checkpoint keeps what an agent session changes in the working
// tree, so /rewind can put files back as they were before an earlier
// message, like Claude Code's checkpoints.
//
// Each message the user sends starts a turn. Two records are kept:
//
//   - Snapshots: at the start of each turn the session's git work tree is
//     recorded as a git tree in a private git directory (see snapshotter),
//     so changes made by any means — edit tools, shell commands,
//     formatters, code generators — can be undone. Ignored files are left
//     out, as from `git status`, and so are files over MaxFileBytes (a
//     restore never removes one of those). The user's repository is never
//     touched.
//   - Backups: before an edit tool first changes a file during a turn, the
//     file's previous contents (or the fact that it did not exist) are
//     kept in memory. These cover files the snapshot does not: ignored
//     files, files outside the repository, and every file when snapshots
//     are unavailable (not a git repository, git missing, or a capture
//     failed or took too long).
//
// Restoring to turn N gives every file changed in turn N or later the
// contents it had before N: first from the backups, then from turn N's
// snapshot when there is one. Without a snapshot only edit tools' changes
// are restored.
package checkpoint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Limits on what is kept in memory. A file over MaxFileBytes is not saved;
// once MaxTotalBytes is used, no more files are saved this session.
const (
	MaxFileBytes  = 5 << 20
	MaxTotalBytes = 100 << 20
)

// Point is one message the user sent, as listed by /rewind.
type Point struct {
	Turn   int
	Prompt string    // as the user typed it
	At     time.Time // when it was sent
	// HistoryLen is the conversation's length before this message, and
	// Message the exact message added there. The conversation can be cut
	// back to it only while that message is still at that position:
	// compaction or a retry rewrites history and invalidates it.
	HistoryLen int
	Message    string
	// Files is how many files were changed in this turn or later.
	Files int
	// NoSnapshot says why changes made by shell commands since this
	// message cannot be restored; empty when they can.
	NoSnapshot string
}

type backup struct {
	turn    int
	path    string // absolute
	existed bool
	data    []byte
	mode    os.FileMode
}

// Store holds a session's checkpoints. It is safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	turn    int
	points  []Point
	backups []backup // in the order taken; turn is non-decreasing
	total   int
	skipped map[string]string // path → why it could not be saved

	snap    *snapshotter   // nil when snapshots are off
	trees   map[int]string // turn → snapshot taken at its start
	snapOff string         // why snapshots are off
}

// New returns an empty store, without snapshots until EnableSnapshots.
func New() *Store {
	return &Store{skipped: map[string]string{}, trees: map[int]string{}, snapOff: "snapshots are off"}
}

// EnableSnapshots records the git work tree containing dir at the start of
// each turn, in a new directory under base that Close removes (leftovers
// older than SnapshotMaxAge are pruned). On error, e.g. dir is not in a
// git repository, the store keeps only the edit tools' backups.
func (s *Store) EnableSnapshots(dir, base string) error {
	snap, err := newSnapshotter(dir, base)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.snapOff = err.Error()
		return err
	}
	s.snap.Close()
	s.snap, s.snapOff = snap, ""
	return nil
}

// Close removes the store's snapshots.
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snap.Close()
	s.snap = nil
	s.trees = map[int]string{}
	s.snapOff = "snapshots are off"
}

// disableSnapshots turns snapshots off after a failure. Called with mu held.
func (s *Store) disableSnapshots(err error) {
	s.snap.Close()
	s.snap = nil
	s.trees = map[int]string{}
	s.snapOff = "snapshot failed: " + err.Error()
}

// Begin starts a new turn for a message the user sent: prompt as typed,
// message as added to the conversation at position historyLen. With
// snapshots on, the work tree is recorded first.
func (s *Store) Begin(prompt, message string, historyLen int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn++
	if s.snap != nil {
		if tree, err := s.snap.capture(); err != nil {
			s.disableSnapshots(err)
		} else {
			s.trees[s.turn] = tree
		}
	}
	// Messages at or after this position are gone from the conversation (a
	// retry or rewind replaced them); their backups stay.
	kept := s.points[:0]
	for _, p := range s.points {
		if p.HistoryLen < historyLen {
			kept = append(kept, p)
		}
	}
	s.points = append(kept, Point{Turn: s.turn, Prompt: prompt, At: time.Now(), HistoryLen: historyLen, Message: message})
}

// BeforeEdit saves path's current contents if this is the first change to
// it in the current turn. Call it before the edit runs.
func (s *Store) BeforeEdit(path string) {
	if s == nil {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == 0 {
		return
	}
	for i := len(s.backups) - 1; i >= 0 && s.backups[i].turn == s.turn; i-- {
		if s.backups[i].path == abs {
			return
		}
	}
	b := backup{turn: s.turn, path: abs}
	info, err := os.Stat(abs)
	switch {
	case errors.Is(err, os.ErrNotExist):
		// Restoring removes it.
	case err != nil:
		s.skipped[abs] = err.Error()
		return
	case info.Size() > MaxFileBytes:
		s.skipped[abs] = fmt.Sprintf("larger than %d MB", MaxFileBytes>>20)
		return
	case s.total+int(info.Size()) > MaxTotalBytes:
		s.skipped[abs] = "checkpoint memory limit reached"
		return
	default:
		data, err := os.ReadFile(abs)
		if err != nil {
			s.skipped[abs] = err.Error()
			return
		}
		b.existed, b.data, b.mode = true, data, info.Mode().Perm()
		s.total += len(data)
	}
	s.backups = append(s.backups, b)
}

// Points lists the messages that can be rewound to, oldest first, with how
// many files each would restore.
func (s *Store) Points() []Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The work tree now, to compare each message's snapshot with.
	var now string
	if s.snap != nil && len(s.trees) > 0 {
		var err error
		if now, err = s.snap.capture(); err != nil {
			s.disableSnapshots(err)
		}
	}
	out := make([]Point, len(s.points))
	for i, p := range s.points {
		files := map[string]bool{}
		for path := range s.earliestFrom(p.Turn) {
			files[path] = true
		}
		p.NoSnapshot = s.snapOff
		if tree := s.trees[p.Turn]; tree != "" && now != "" {
			if changed, err := s.snap.changedSince(tree, now); err == nil {
				p.NoSnapshot = ""
				for _, path := range changed {
					files[path] = true
				}
			}
		} else if s.snapOff == "" {
			p.NoSnapshot = "no snapshot was taken for this message"
		}
		p.Files = len(files)
		out[i] = p
	}
	return out
}

// earliestFrom returns, per path, the first backup taken in turn or later.
func (s *Store) earliestFrom(turn int) map[string]backup {
	first := map[string]backup{}
	for _, b := range s.backups {
		if b.turn < turn {
			continue
		}
		if _, ok := first[b.path]; !ok {
			first[b.path] = b
		}
	}
	return first
}

// RestoreCode puts every file changed in turn or later back as it was
// before that turn and returns the paths restored (sorted). Backups and
// snapshots from after turn are dropped: the files are now in that earlier
// state. turn's own snapshot stays, so it can be restored to again.
func (s *Store) RestoreCode(turn int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	restored, err := s.restoreBackups(turn)
	if tree := s.trees[turn]; tree != "" && s.snap != nil {
		fromSnap, snapErr := s.snap.restore(tree)
		restored = append(restored, fromSnap...)
		err = errors.Join(err, snapErr)
	}
	for t := range s.trees {
		if t > turn {
			delete(s.trees, t)
		}
	}
	slices.Sort(restored)
	return slices.Compact(restored), err
}

// restoreBackups restores the edit tools' backups from turn on and drops
// them. Called with mu held.
func (s *Store) restoreBackups(turn int) ([]string, error) {
	var restored []string
	var errs []error
	for path, b := range s.earliestFrom(turn) {
		var err error
		if b.existed {
			if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
				err = os.WriteFile(path, b.data, b.mode)
			}
		} else if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		restored = append(restored, path)
	}
	kept := s.backups[:0]
	s.total = 0
	for _, b := range s.backups {
		if b.turn < turn {
			kept = append(kept, b)
			s.total += len(b.data)
		}
	}
	s.backups = kept
	slices.Sort(restored)
	return restored, errors.Join(errs...)
}

// DropPointsFrom removes the message at turn and later ones from the list,
// after the conversation is cut back to before it. Their backups stay, so
// restoring code to an earlier message still covers their files.
func (s *Store) DropPointsFrom(turn int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.points[:0]
	for _, p := range s.points {
		if p.Turn < turn {
			kept = append(kept, p)
		}
	}
	s.points = kept
}

// Skipped returns files that changed but could not be saved, with why.
func (s *Store) Skipped() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.skipped))
	for k, v := range s.skipped {
		out[k] = v
	}
	return out
}
