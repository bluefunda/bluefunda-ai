package requests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Repo is a GitHub repository bound to a BlueRequests project. A CR's
// issues and pull requests live in the project's bound repos.
type Repo struct {
	ID            string `json:"id"`
	FullName      string `json:"fullName"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
}

// Link is a GitHub issue or pull request linked to a change request.
type Link struct {
	ID       string `json:"id"`
	Repo     string `json:"repoFullName"`
	Number   int    `json:"number"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	State    string `json:"state"`
	Origin   string `json:"origin,omitempty"`
	MergedAt string `json:"mergedAt,omitempty"`
}

// ProjectRepos lists the repos bound to a project (GET /projects/{id}/repos,
// as the web app's GitHub tab reads them).
func (a *API) ProjectRepos(ctx context.Context, projectID string) ([]Repo, error) {
	id, err := numericID("project_id", projectID)
	if err != nil {
		return nil, err
	}
	token, err := a.token()
	if err != nil {
		return nil, err
	}
	raw, err := a.do(ctx, token, http.MethodGet, "/projects/"+url.PathEscape(id)+"/repos", nil, nil)
	if err != nil {
		return nil, err
	}
	var repos []Repo
	if err := decodeList(raw, &repos); err != nil {
		return nil, fmt.Errorf("BlueRequests API: read project repos: %w", err)
	}
	return repos, nil
}

// ResolveRepo picks the project's bound repo that name refers to: its full
// name ("owner/repo") or just the repo's name, case ignored. With name empty
// it picks the only bound repo. ErrNoRepos means the project has none.
func ResolveRepo(repos []Repo, name string) (Repo, error) {
	if len(repos) == 0 {
		return Repo{}, ErrNoRepos
	}
	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = r.FullName
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if len(repos) == 1 {
			return repos[0], nil
		}
		return Repo{}, fmt.Errorf("the project has %d repos: give repo, one of %s", len(repos), strings.Join(names, ", "))
	}
	var found []Repo
	for _, r := range repos {
		_, short, _ := strings.Cut(r.FullName, "/")
		if strings.EqualFold(r.FullName, name) || strings.EqualFold(short, name) {
			found = append(found, r)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return Repo{}, fmt.Errorf("repo %q is not bound to the project; bound repos: %s (bind more on the project's GitHub settings in BlueRequests)", name, strings.Join(names, ", "))
	default:
		return Repo{}, fmt.Errorf("repo %q matches more than one bound repo: give the full owner/name, one of %s", name, strings.Join(names, ", "))
	}
}

// ErrNoRepos is returned by ResolveRepo when the project has no bound repos.
var ErrNoRepos = errors.New("the project has no GitHub repos bound; bind one on the project's GitHub settings in BlueRequests")

// CreateIssue opens a GitHub issue in a bound repo and links it to the CR,
// as the web app's "Create issue" does. An empty title makes the backend use
// the CR's short description.
func (a *API) CreateIssue(ctx context.Context, crID, repoID, title, body string) (Link, error) {
	return a.link(ctx, crID, "issues", map[string]any{"projectRepoId": repoID, "mode": "create", "title": title, "body": body})
}

// LinkPullRequest links an open pull request in a bound repo to the CR. When
// the CR's workflow reaches its merge step, BlueRequests merges linked PRs.
func (a *API) LinkPullRequest(ctx context.Context, crID, repoID string, number int) (Link, error) {
	if number <= 0 {
		return Link{}, errors.New("number is required: the pull request number")
	}
	return a.link(ctx, crID, "pull-requests", map[string]any{"projectRepoId": repoID, "number": number})
}

func (a *API) link(ctx context.Context, crID, kind string, body map[string]any) (Link, error) {
	id, err := numericID("change_request_id", crID)
	if err != nil {
		return Link{}, err
	}
	token, err := a.token()
	if err != nil {
		return Link{}, err
	}
	raw, err := a.do(ctx, token, http.MethodPost, "/change-requests/"+url.PathEscape(id)+"/"+kind, nil, body)
	if err != nil {
		return Link{}, err
	}
	var l Link
	if err := json.Unmarshal(raw, &l); err != nil || l.Number == 0 {
		return Link{}, fmt.Errorf("BlueRequests API: unexpected %s response: %s", kind, snippet(raw))
	}
	return l, nil
}

func (a *API) token() (string, error) {
	t, err := a.Token()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotSignedIn, err)
	}
	return t, nil
}

func numericID(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if n, err := strconv.Atoi(v); err != nil || n <= 0 {
		return "", fmt.Errorf("%s is required: a numeric ID", field)
	}
	return v, nil
}
