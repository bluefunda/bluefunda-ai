package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// maxMistypedWords bounds how long an argument list can be and still be read as a mistyped
// command: "agnet list --repo x" is a command, "fix the agnet loop in x.go" is a prompt.
const maxMistypedWords = 3

// mistypedCommand returns an error when args look like a mistyped subcommand (`bai agnet list`,
// `bai teleprot <id>`) rather than a prompt: a short argument list whose first word is close
// to a command name. Prompts never match: they are longer, or their first word isn't near any
// command. The error names the command(s) it meant, like cobra's "Did you mean this?".
func mistypedCommand(root *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	// A quoted prompt arrives as one argument with spaces in it: never a command.
	for _, a := range args {
		if strings.ContainsAny(a, " \t\n") {
			return nil
		}
	}
	words := args
	if len(words) > maxMistypedWords {
		return nil
	}
	first := words[0]
	if strings.ContainsAny(first, "/.\\\"'?") {
		return nil // a path, a file or a question, not a command
	}
	suggestions := typoSuggestions(root, first)
	if len(suggestions) == 0 {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "unknown command %q for %q\n\nDid you mean this?\n", first, root.CommandPath())
	for _, s := range suggestions {
		fmt.Fprintf(&b, "\t%s %s\n", root.CommandPath(), strings.Join(append([]string{s}, words[1:]...), " "))
	}
	fmt.Fprintf(&b, "\nTo ask the AI instead, quote it: %s %q\nRun '%s --help' for usage.", root.CommandPath(), strings.Join(words, " "), root.CommandPath())
	return fmt.Errorf("%s", b.String())
}

// typoSuggestions returns the commands first is a typo of: within one edit (a swapped, missing,
// extra or wrong letter) of a command name, or two for names of 8+ letters. Stricter than
// cobra's SuggestionsFor, which also matches prefixes ("hi" → "history") and two edits on short
// names ("hello" → "help"), both common first words of a prompt.
func typoSuggestions(root *cobra.Command, first string) []string {
	first = strings.ToLower(first)
	if len(first) < 3 {
		return nil
	}
	var out []string
	for _, c := range root.Commands() {
		if !c.IsAvailableCommand() {
			continue
		}
		for _, name := range append([]string{c.Name()}, c.Aliases...) {
			if name == first {
				return nil // a real command: cobra would have run it
			}
			limit := 1
			if len(name) >= 8 {
				limit = 2
			}
			if d := editDistance(first, name); d > 0 && d <= limit {
				out = append(out, c.Name())
				break
			}
		}
	}
	return out
}

// editDistance is the optimal string alignment distance: insertions, deletions,
// substitutions and swaps of adjacent letters each cost 1 ("agnet" → "agent" is 1).
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
