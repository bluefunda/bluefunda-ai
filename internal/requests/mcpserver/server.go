// Package mcpserver exposes BlueRequests (TRM change and release management)
// as a Model Context Protocol server, so MCP clients such as Claude Code can
// read and change change requests, comments and A4H sessions with the
// signed-in bai user's identity. `bai requests mcp` runs it over stdio.
//
// Reads and additive writes are always available. Tools that remove data
// (deleting a change request or comment, terminating an A4H session, which
// deletes its system) are registered only with Options.AllowDelete.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	trmpb "github.com/bluefunda/bluefunda-ai/api/proto/trm"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/requests"
	"github.com/bluefunda/bluefunda-ai/internal/requests/a4h"
)

// callTimeout bounds one TRM call, like the CLI's caigrpc.ContextWithTimeout.
const callTimeout = 30 * time.Second

// Dialer opens a TRM client. close releases it. It is called lazily on the
// first tool call and again after an authentication failure, so a server
// started before `bai login` picks up the new sign-in.
type Dialer func() (client trmpb.BFFServiceClient, close func() error, err error)

// Options configures the server.
type Options struct {
	// Version is reported to MCP clients.
	Version string
	// AllowDelete registers the tools that remove data.
	AllowDelete bool
	// LoginHint is the command that signs in, shown when the user is not
	// signed in or the session expired (e.g. "bai login").
	LoginHint string
	// API creates change requests through the BlueRequests REST API, as the
	// web and mobile apps do. Without it create_change_request fails.
	API *requests.API
}

const instructions = `BlueRequests is BlueFunda's SAP change and release management. Tools here read and change ` +
	`change requests (CRs), their comments and stages, and the caller's A4H (SAP ABAP developer edition) ` +
	`session. Every call acts as the signed-in user. Look a CR up (get_change_request or ` +
	`list_change_requests) before changing it, and confirm the CR ID with the user when it is ambiguous. ` +
	`create_change_request also opens the CR's GitHub issue in the project's bound repo (pass repo when ` +
	`the project has several; list_project_repos lists them). Link the CR's pull request with ` +
	`link_pull_request once it is open. ` +
	`Starting an A4H session takes several minutes: poll a4h_session_status until the state is ` +
	`sap_running before giving the user connection details.`

// Server is a BlueRequests MCP server.
type Server struct {
	*mcp.Server
	dial  Dialer
	login string
	api   *requests.API

	mu     sync.Mutex
	client trmpb.BFFServiceClient
	close  func() error
}

// New builds the server and registers its tools.
func New(dial Dialer, opts Options) *Server {
	login := opts.LoginHint
	if login == "" {
		login = "bai login"
	}
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	s := &Server{
		Server: mcp.NewServer(&mcp.Implementation{Name: "bluerequests", Title: "BlueRequests", Version: version},
			&mcp.ServerOptions{Instructions: instructions}),
		dial:  dial,
		login: login,
		api:   opts.API,
	}
	s.registerReads()
	s.registerWrites()
	if opts.AllowDelete {
		s.registerDeletes()
	}
	return s
}

// Close releases the TRM connection, if one was opened.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reset()
}

func (s *Server) reset() error {
	var err error
	if s.close != nil {
		err = s.close()
	}
	s.client, s.close = nil, nil
	return err
}

// conn returns the TRM client, dialing on first use.
func (s *Server) conn() (trmpb.BFFServiceClient, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		return s.client, nil
	}
	c, closeFn, err := s.dial()
	if err != nil {
		return nil, s.explain(err)
	}
	s.client, s.close = c, closeFn
	return c, nil
}

// call runs one TRM RPC with a timeout and turns its error into one an
// agent can act on. An authentication failure drops the connection so the
// next call re-reads the sign-in.
func call[T any](ctx context.Context, s *Server, rpc func(context.Context, trmpb.BFFServiceClient) (T, error)) (T, error) {
	var zero T
	c, err := s.conn()
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	out, err := rpc(ctx, c)
	if err != nil {
		if caigrpc.IsAuthError(err) {
			s.mu.Lock()
			_ = s.reset()
			s.mu.Unlock()
		}
		return zero, s.explain(err)
	}
	return out, nil
}

func (s *Server) explain(err error) error {
	if caigrpc.IsAuthError(err) || strings.Contains(err.Error(), "not signed in") {
		return fmt.Errorf("not signed in to BlueRequests, or the sign-in expired: ask the user to run `%s` in a terminal, then retry (%v)", s.login, err)
	}
	switch status.Code(err) {
	case codes.NotFound:
		return fmt.Errorf("not found: %s", status.Convert(err).Message())
	case codes.InvalidArgument, codes.FailedPrecondition:
		return fmt.Errorf("rejected by BlueRequests: %s", status.Convert(err).Message())
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("BlueRequests is not responding; try again shortly (%s)", status.Convert(err).Message())
	}
	return err
}

var errNoAPI = errors.New("GitHub links and creating change requests are not configured in this server")

// crRepo reads CR id and resolves name among its project's bound repos.
func (s *Server) crRepo(ctx context.Context, id, name string) (ChangeRequest, requests.Repo, error) {
	if err := required("change_request_id", id); err != nil {
		return ChangeRequest{}, requests.Repo{}, err
	}
	if s.api == nil {
		return ChangeRequest{}, requests.Repo{}, errNoAPI
	}
	r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.GetChangeRequestResponse, error) {
		return c.GetChangeRequest(ctx, &trmpb.GetChangeRequestRequest{Id: id})
	})
	if err != nil {
		return ChangeRequest{}, requests.Repo{}, err
	}
	cr := crOf(r.GetChangeRequest())
	if cr.ID == "" || cr.ProjectID == "" {
		return ChangeRequest{}, requests.Repo{}, fmt.Errorf("change request %s not found", id)
	}
	repos, err := s.api.ProjectRepos(ctx, cr.ProjectID)
	if err != nil {
		return ChangeRequest{}, requests.Repo{}, s.explain(err)
	}
	repo, err := requests.ResolveRepo(repos, name)
	return cr, repo, err
}

// issueBody is a CR's issue text: its description and where it is tracked.
func issueBody(crID, description string) string {
	return strings.TrimSpace(description) + "\n\n---\nTracked in BlueRequests CR " + crID + "."
}

func required(name, v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s is required", name)
	}
	return nil
}

// ─── Result shapes ───────────────────────────────────────────────────────────

// ChangeRequest is a CR as tools return it.
type ChangeRequest struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Status      string `json:"status"`
	RequestType string `json:"request_type,omitempty"`
	Severity    string `json:"severity,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Assignee    string `json:"assignee,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	Archived    bool   `json:"archived"`
	CreatedAt   string `json:"created_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

func crOf(c *trmpb.ChangeRequest) ChangeRequest {
	return ChangeRequest{
		ID: c.GetId(), Description: c.GetDescription(), Status: c.GetStatus(), RequestType: c.GetRequestType(),
		Severity: c.GetSeverity(), Owner: c.GetRequestOwner(), Assignee: c.GetAssignee(),
		ProjectID: c.GetProjectId(), Archived: c.GetArchive(), CreatedAt: c.GetCreatedAt(), UpdatedAt: c.GetUpdatedAt(),
	}
}

// Comment is a CR comment as tools return it.
type Comment struct {
	ID              string `json:"id"`
	ChangeRequestID string `json:"change_request_id"`
	Message         string `json:"message"`
	Author          string `json:"author,omitempty"`
	CreatedAt       string `json:"created_at,omitempty"`
	UpdatedAt       string `json:"updated_at,omitempty"`
}

func commentOf(c *trmpb.Comment) Comment {
	return Comment{
		ID: c.GetId(), ChangeRequestID: c.GetChangeRequestId(), Message: c.GetMessage(),
		Author: c.GetCreatedBy(), CreatedAt: c.GetCreatedAt(), UpdatedAt: c.GetUpdatedAt(),
	}
}

// A4HSession is the caller's A4H session as tools return it. Connection
// details appear once the VM is running; SAP is usable at sap_running.
type A4HSession struct {
	State         string `json:"state"`
	Label         string `json:"label"`
	Ready         bool   `json:"ready"`
	System        string `json:"system,omitempty"`
	Host          string `json:"host,omitempty"`
	SAPGUI        string `json:"sap_gui,omitempty"`
	ADTHTTP       string `json:"adt_http,omitempty"`
	ADTHTTPS      string `json:"adt_https,omitempty"`
	Deadline      string `json:"deadline,omitempty"`
	TimeRemaining string `json:"time_remaining,omitempty"`
}

func sessionOf(s *trmpb.A4HSession, now time.Time) A4HSession {
	state := s.GetState()
	if state == "" {
		state = a4h.StateNone
	}
	out := A4HSession{State: state, Label: a4h.Label(state), Ready: state == a4h.StateSAPRunning, System: s.GetInstanceName()}
	if s.GetPublicIp() != "" && a4h.IsActive(state) {
		c := a4h.ConnectionFor(s.GetPublicIp())
		out.Host, out.SAPGUI, out.ADTHTTP, out.ADTHTTPS = c.Host, c.SAPGUI, c.ADTHTTP, c.ADTTLS
	}
	if state == a4h.StateSAPRunning && s.GetDeadline() != "" {
		out.Deadline = s.GetDeadline()
		out.TimeRemaining = a4h.Remaining(s.GetDeadline(), now)
	}
	return out
}

func sessionResult(r *trmpb.A4HSessionResponse, err error) (*mcp.CallToolResult, A4HSession, error) {
	if err != nil {
		return nil, A4HSession{}, err
	}
	return nil, sessionOf(r.GetSession(), time.Now()), nil
}

// a4hCall is call for A4H RPCs: NotFound there means no session is running.
func a4hCall(ctx context.Context, s *Server, rpc func(context.Context, trmpb.BFFServiceClient) (*trmpb.A4HSessionResponse, error)) (*trmpb.A4HSessionResponse, error) {
	return call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.A4HSessionResponse, error) {
		r, err := rpc(ctx, c)
		if status.Code(err) == codes.NotFound {
			return nil, errors.New("no running A4H session")
		}
		return r, err
	})
}

// ─── Tool inputs and outputs ─────────────────────────────────────────────────

type ListCRsIn struct {
	ProjectID       string `json:"project_id,omitempty" jsonschema:"only CRs in this project"`
	Description     string `json:"description,omitempty" jsonschema:"partial match on the description"`
	Status          string `json:"status,omitempty" jsonschema:"only CRs with this status"`
	RequestType     string `json:"request_type,omitempty" jsonschema:"only CRs of this request type"`
	Severity        string `json:"severity,omitempty" jsonschema:"low, medium, high or critical"`
	Assignee        string `json:"assignee,omitempty" jsonschema:"only CRs assigned to this user"`
	IncludeArchived bool   `json:"include_archived,omitempty" jsonschema:"also return archived (deleted) CRs"`
}

type CRListOut struct {
	ChangeRequests []ChangeRequest `json:"change_requests"`
}

type CRIDIn struct {
	ID string `json:"id" jsonschema:"change request ID"`
}

type CROut struct {
	ChangeRequest ChangeRequest `json:"change_request"`
	// Issue is the GitHub issue create_change_request opened for the CR.
	Issue *requests.Link `json:"issue,omitempty"`
	// IssueNote says why no issue was opened, when one wasn't.
	IssueNote string `json:"issue_note,omitempty"`
}

type ReposIn struct {
	ProjectID string `json:"project_id" jsonschema:"numeric ID of the project"`
}

type ReposOut struct {
	Repos []requests.Repo `json:"repos"`
}

type CreateIssueIn struct {
	ChangeRequestID string `json:"change_request_id" jsonschema:"change request ID"`
	Repo            string `json:"repo,omitempty" jsonschema:"bound repo to open the issue in (owner/name or name); needed only when the CR's project has more than one"`
	Title           string `json:"title,omitempty" jsonschema:"issue title; the CR's short description when omitted"`
	Body            string `json:"body,omitempty" jsonschema:"issue body; the CR's description when omitted"`
}

type LinkPRIn struct {
	ChangeRequestID string `json:"change_request_id" jsonschema:"change request ID"`
	Repo            string `json:"repo,omitempty" jsonschema:"bound repo the pull request is in (owner/name or name); needed only when the CR's project has more than one"`
	Number          int    `json:"number" jsonschema:"pull request number"`
}

type LinkOut struct {
	Link requests.Link `json:"link"`
}

type CreateCRIn struct {
	Description string `json:"description" jsonschema:"what the change is"`
	ProjectID   string `json:"project_id" jsonschema:"numeric ID of the project to create the CR in"`
	Title       string `json:"title,omitempty" jsonschema:"short description shown in lists; derived from the description when omitted"`
	RequestType string `json:"request_type,omitempty" jsonschema:"request type as the project names it, e.g. Enhancement or Break-fix; an invalid value is answered with the valid ones"`
	Severity    string `json:"severity,omitempty" jsonschema:"severity as the project names it, e.g. High, Medium or Low; an invalid value is answered with the valid ones"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"email (or exact name) of the user to assign"`
	Repo        string `json:"repo,omitempty" jsonschema:"bound GitHub repo to open the CR's issue in (owner/name or name); needed only when the project has more than one"`
	NoIssue     bool   `json:"no_issue,omitempty" jsonschema:"do not open a GitHub issue for the CR"`
}

type UpdateCRIn struct {
	ID          string `json:"id" jsonschema:"change request ID"`
	Description string `json:"description,omitempty" jsonschema:"new description; omit to keep"`
	Status      string `json:"status,omitempty" jsonschema:"new status; omit to keep"`
	RequestType string `json:"request_type,omitempty" jsonschema:"new request type; omit to keep"`
	Severity    string `json:"severity,omitempty" jsonschema:"new severity; omit to keep"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"new assignee; omit to keep"`
}

type StageIn struct {
	ID    string `json:"id" jsonschema:"change request ID"`
	Stage string `json:"stage" jsonschema:"stage to move the CR to (the TRM workflow decides which moves are allowed)"`
}

type CommentListIn struct {
	ChangeRequestID string `json:"change_request_id" jsonschema:"change request ID"`
}

type CommentListOut struct {
	Comments []Comment `json:"comments"`
}

type AddCommentIn struct {
	ChangeRequestID string `json:"change_request_id" jsonschema:"change request ID"`
	Message         string `json:"message" jsonschema:"comment text"`
}

type UpdateCommentIn struct {
	ID      string `json:"id" jsonschema:"comment ID"`
	Message string `json:"message" jsonschema:"new comment text"`
}

type CommentIDIn struct {
	ID string `json:"id" jsonschema:"comment ID"`
}

type CommentOut struct {
	Comment Comment `json:"comment"`
}

type NoIn struct{}

type DeletedOut struct {
	Deleted string `json:"deleted"`
}

type UserOut struct {
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
}

// ─── Tools ───────────────────────────────────────────────────────────────────

func boolPtr(b bool) *bool { return &b }

var (
	readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	additive = &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)}
	// overwrites covers updates and deletes: both replace or remove data.
	overwrites = &mcp.ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: true, OpenWorldHint: boolPtr(false)}
)

func (s *Server) registerReads() {
	mcp.AddTool(s.Server, &mcp.Tool{Name: "get_current_user", Description: "Who the BlueRequests tools act as (the signed-in bai user).", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ NoIn) (*mcp.CallToolResult, UserOut, error) {
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.GetUserInfoResponse, error) {
				return c.GetUserInfo(ctx, &trmpb.GetUserInfoRequest{})
			})
			if err != nil {
				return nil, UserOut{}, err
			}
			return nil, UserOut{Username: r.GetPreferredUsername(), Name: r.GetName(), Email: r.GetEmail()}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "list_change_requests", Description: "List change requests, optionally filtered. Archived (deleted) CRs are left out unless include_archived is set.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in ListCRsIn) (*mcp.CallToolResult, CRListOut, error) {
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.ListChangeRequestsResponse, error) {
				return c.ListChangeRequests(ctx, &trmpb.ListChangeRequestsRequest{
					ProjectId: in.ProjectID, Description: in.Description, Status: in.Status, RequestType: in.RequestType,
					Severity: in.Severity, Assignee: in.Assignee, IncludeArchived: in.IncludeArchived,
				})
			})
			if err != nil {
				return nil, CRListOut{}, err
			}
			out := CRListOut{ChangeRequests: []ChangeRequest{}}
			for _, cr := range r.GetChangeRequests() {
				if cr == nil || cr.GetId() == "" || cr.GetId() == "<nil>" {
					continue
				}
				out.ChangeRequests = append(out.ChangeRequests, crOf(cr))
			}
			return nil, out, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "list_project_repos", Description: "List the GitHub repos bound to a project: where its change requests' issues and pull requests live.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in ReposIn) (*mcp.CallToolResult, ReposOut, error) {
			if err := required("project_id", in.ProjectID); err != nil {
				return nil, ReposOut{}, err
			}
			if s.api == nil {
				return nil, ReposOut{}, errNoAPI
			}
			ctx, cancel := context.WithTimeout(ctx, callTimeout)
			defer cancel()
			repos, err := s.api.ProjectRepos(ctx, in.ProjectID)
			if err != nil {
				return nil, ReposOut{}, s.explain(err)
			}
			if repos == nil {
				repos = []requests.Repo{}
			}
			return nil, ReposOut{Repos: repos}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "get_change_request", Description: "Get one change request by ID.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in CRIDIn) (*mcp.CallToolResult, CROut, error) {
			if err := required("id", in.ID); err != nil {
				return nil, CROut{}, err
			}
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.GetChangeRequestResponse, error) {
				return c.GetChangeRequest(ctx, &trmpb.GetChangeRequestRequest{Id: in.ID})
			})
			if err != nil {
				return nil, CROut{}, err
			}
			return nil, CROut{ChangeRequest: crOf(r.GetChangeRequest())}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "list_comments", Description: "List the comments on a change request.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in CommentListIn) (*mcp.CallToolResult, CommentListOut, error) {
			if err := required("change_request_id", in.ChangeRequestID); err != nil {
				return nil, CommentListOut{}, err
			}
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.ListCommentsResponse, error) {
				return c.ListComments(ctx, &trmpb.ListCommentsRequest{ChangeRequestId: in.ChangeRequestID})
			})
			if err != nil {
				return nil, CommentListOut{}, err
			}
			out := CommentListOut{Comments: []Comment{}}
			for _, c := range r.GetComments() {
				out.Comments = append(out.Comments, commentOf(c))
			}
			return nil, out, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "a4h_session_status", Description: "The caller's A4H (SAP ABAP developer edition) session: state, and connection details once the system is up. state none means no session.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ NoIn) (*mcp.CallToolResult, A4HSession, error) {
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.A4HSessionResponse, error) {
				r, err := c.GetA4HSession(ctx, &trmpb.GetA4HSessionRequest{})
				if status.Code(err) == codes.NotFound {
					return &trmpb.A4HSessionResponse{}, nil
				}
				return r, err
			})
			return sessionResult(r, err)
		})
}

func (s *Server) registerWrites() {
	mcp.AddTool(s.Server, &mcp.Tool{Name: "create_change_request", Description: "Create a change request.", Annotations: additive},
		func(ctx context.Context, _ *mcp.CallToolRequest, in CreateCRIn) (*mcp.CallToolResult, CROut, error) {
			if err := errors.Join(required("description", in.Description), required("project_id", in.ProjectID)); err != nil {
				return nil, CROut{}, err
			}
			if s.api == nil {
				return nil, CROut{}, errNoAPI
			}
			ctx, cancel := context.WithTimeout(ctx, callTimeout)
			defer cancel()
			// Pick the issue's repo before creating anything, so a wrong or
			// missing repo never leaves a CR without its issue.
			var repo requests.Repo
			note := ""
			if in.NoIssue {
				note = "no issue: no_issue was set"
			} else {
				repos, err := s.api.ProjectRepos(ctx, in.ProjectID)
				if err != nil {
					return nil, CROut{}, s.explain(err)
				}
				if repo, err = requests.ResolveRepo(repos, in.Repo); errors.Is(err, requests.ErrNoRepos) {
					note = "no issue: " + err.Error()
				} else if err != nil {
					return nil, CROut{}, err
				}
			}
			id, err := s.api.CreateChangeRequest(ctx, requests.NewChangeRequest{
				Title: in.Title, Description: in.Description, ProjectID: in.ProjectID,
				RequestType: in.RequestType, Severity: in.Severity, Assignee: in.Assignee,
			})
			if err != nil {
				return nil, CROut{}, s.explain(err)
			}
			// The create response is the bare row; read it back for the
			// labelled fields, as the apps do. The CR exists either way.
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.GetChangeRequestResponse, error) {
				return c.GetChangeRequest(ctx, &trmpb.GetChangeRequestRequest{Id: id})
			})
			out := CROut{ChangeRequest: ChangeRequest{ID: id, Description: in.Description, ProjectID: in.ProjectID}, IssueNote: note}
			if err == nil && r.GetChangeRequest().GetId() != "" {
				out.ChangeRequest = crOf(r.GetChangeRequest())
			}
			if repo.ID != "" {
				// The CR exists now: an issue failure is reported, not fatal.
				link, err := s.api.CreateIssue(ctx, id, repo.ID, in.Title, issueBody(id, in.Description))
				if err != nil {
					out.IssueNote = fmt.Sprintf("CR %s was created, but opening its issue in %s failed: %v (retry with create_issue)", id, repo.FullName, s.explain(err))
				} else {
					out.Issue = &link
				}
			}
			return nil, out, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "create_issue", Description: "Open a GitHub issue for an existing change request in one of its project's bound repos, and link it to the CR.", Annotations: additive},
		func(ctx context.Context, _ *mcp.CallToolRequest, in CreateIssueIn) (*mcp.CallToolResult, LinkOut, error) {
			cr, repo, err := s.crRepo(ctx, in.ChangeRequestID, in.Repo)
			if err != nil {
				return nil, LinkOut{}, err
			}
			body := in.Body
			if strings.TrimSpace(body) == "" {
				body = issueBody(cr.ID, cr.Description)
			}
			link, err := s.api.CreateIssue(ctx, cr.ID, repo.ID, in.Title, body)
			if err != nil {
				return nil, LinkOut{}, s.explain(err)
			}
			return nil, LinkOut{Link: link}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "link_pull_request", Description: "Link an open GitHub pull request to a change request. When the CR's workflow reaches its merge step, BlueRequests merges the linked pull requests.", Annotations: additive},
		func(ctx context.Context, _ *mcp.CallToolRequest, in LinkPRIn) (*mcp.CallToolResult, LinkOut, error) {
			if in.Number <= 0 {
				return nil, LinkOut{}, errors.New("number is required: the pull request number")
			}
			cr, repo, err := s.crRepo(ctx, in.ChangeRequestID, in.Repo)
			if err != nil {
				return nil, LinkOut{}, err
			}
			link, err := s.api.LinkPullRequest(ctx, cr.ID, repo.ID, in.Number)
			if err != nil {
				return nil, LinkOut{}, s.explain(err)
			}
			return nil, LinkOut{Link: link}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "update_change_request", Description: "Change fields of a change request. Only the fields given are changed.", Annotations: overwrites},
		func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateCRIn) (*mcp.CallToolResult, CROut, error) {
			if err := required("id", in.ID); err != nil {
				return nil, CROut{}, err
			}
			if in.Description == "" && in.Status == "" && in.RequestType == "" && in.Severity == "" && in.Assignee == "" {
				return nil, CROut{}, errors.New("nothing to update: give at least one of description, status, request_type, severity, assignee")
			}
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.UpdateChangeRequestResponse, error) {
				return c.UpdateChangeRequest(ctx, &trmpb.UpdateChangeRequestRequest{
					Id: in.ID, Description: in.Description, Status: in.Status, RequestType: in.RequestType,
					Severity: in.Severity, Assignee: in.Assignee,
				})
			})
			if err != nil {
				return nil, CROut{}, err
			}
			return nil, CROut{ChangeRequest: crOf(r.GetChangeRequest())}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "set_change_request_stage", Description: "Move a change request to another stage of the TRM workflow.", Annotations: overwrites},
		func(ctx context.Context, _ *mcp.CallToolRequest, in StageIn) (*mcp.CallToolResult, CROut, error) {
			if err := errors.Join(required("id", in.ID), required("stage", in.Stage)); err != nil {
				return nil, CROut{}, err
			}
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.UpdateChangeRequestStageResponse, error) {
				return c.UpdateChangeRequestStage(ctx, &trmpb.UpdateChangeRequestStageRequest{Id: in.ID, Stage: in.Stage})
			})
			if err != nil {
				return nil, CROut{}, err
			}
			return nil, CROut{ChangeRequest: crOf(r.GetChangeRequest())}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "add_comment", Description: "Add a comment to a change request, as the signed-in user.", Annotations: additive},
		func(ctx context.Context, _ *mcp.CallToolRequest, in AddCommentIn) (*mcp.CallToolResult, CommentOut, error) {
			if err := errors.Join(required("change_request_id", in.ChangeRequestID), required("message", in.Message)); err != nil {
				return nil, CommentOut{}, err
			}
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.AddCommentResponse, error) {
				return c.AddComment(ctx, &trmpb.AddCommentRequest{ChangeRequestId: in.ChangeRequestID, Message: in.Message})
			})
			if err != nil {
				return nil, CommentOut{}, err
			}
			return nil, CommentOut{Comment: commentOf(r.GetComment())}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "update_comment", Description: "Replace the text of a comment.", Annotations: overwrites},
		func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateCommentIn) (*mcp.CallToolResult, CommentOut, error) {
			if err := errors.Join(required("id", in.ID), required("message", in.Message)); err != nil {
				return nil, CommentOut{}, err
			}
			r, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.UpdateCommentResponse, error) {
				return c.UpdateComment(ctx, &trmpb.UpdateCommentRequest{Id: in.ID, Message: in.Message})
			})
			if err != nil {
				return nil, CommentOut{}, err
			}
			return nil, CommentOut{Comment: commentOf(r.GetComment())}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "a4h_session_start", Description: "Start the caller's A4H session, or return the one already running. The system takes several minutes to come up: poll a4h_session_status until ready is true.", Annotations: additive},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ NoIn) (*mcp.CallToolResult, A4HSession, error) {
			return sessionResult(a4hCall(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.A4HSessionResponse, error) {
				return c.StartA4HSession(ctx, &trmpb.StartA4HSessionRequest{})
			}))
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "a4h_session_extend", Description: "Extend the running A4H session by one hour.", Annotations: additive},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ NoIn) (*mcp.CallToolResult, A4HSession, error) {
			return sessionResult(a4hCall(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.A4HSessionResponse, error) {
				return c.ExtendA4HSession(ctx, &trmpb.ExtendA4HSessionRequest{})
			}))
		})
}

func (s *Server) registerDeletes() {
	mcp.AddTool(s.Server, &mcp.Tool{Name: "delete_change_request", Description: "Delete (archive) a change request. Confirm with the user first.", Annotations: overwrites},
		func(ctx context.Context, _ *mcp.CallToolRequest, in CRIDIn) (*mcp.CallToolResult, DeletedOut, error) {
			if err := required("id", in.ID); err != nil {
				return nil, DeletedOut{}, err
			}
			if _, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.DeleteChangeRequestResponse, error) {
				return c.DeleteChangeRequest(ctx, &trmpb.DeleteChangeRequestRequest{Id: in.ID})
			}); err != nil {
				return nil, DeletedOut{}, err
			}
			return nil, DeletedOut{Deleted: in.ID}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "delete_comment", Description: "Delete a comment. Confirm with the user first.", Annotations: overwrites},
		func(ctx context.Context, _ *mcp.CallToolRequest, in CommentIDIn) (*mcp.CallToolResult, DeletedOut, error) {
			if err := required("id", in.ID); err != nil {
				return nil, DeletedOut{}, err
			}
			if _, err := call(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.DeleteCommentResponse, error) {
				return c.DeleteComment(ctx, &trmpb.DeleteCommentRequest{Id: in.ID})
			}); err != nil {
				return nil, DeletedOut{}, err
			}
			return nil, DeletedOut{Deleted: in.ID}, nil
		})

	mcp.AddTool(s.Server, &mcp.Tool{Name: "a4h_session_terminate", Description: "End the caller's A4H session and delete its system, including any unsaved work on it. Confirm with the user first.", Annotations: overwrites},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ NoIn) (*mcp.CallToolResult, A4HSession, error) {
			return sessionResult(a4hCall(ctx, s, func(ctx context.Context, c trmpb.BFFServiceClient) (*trmpb.A4HSessionResponse, error) {
				return c.TerminateA4HSession(ctx, &trmpb.TerminateA4HSessionRequest{})
			}))
		})
}
