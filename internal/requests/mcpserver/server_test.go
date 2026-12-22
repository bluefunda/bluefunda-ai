package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	trmpb "github.com/bluefunda/bluefunda-ai/api/proto/trm"
	"github.com/bluefunda/bluefunda-ai/internal/requests"
)

// fakeTRM implements the RPCs the tests call; any other RPC panics through
// the nil embedded interface.
type fakeTRM struct {
	trmpb.BFFServiceClient

	listReq   *trmpb.ListChangeRequestsRequest
	listResp  *trmpb.ListChangeRequestsResponse
	listErr   error
	updates   int
	deleted   []string
	a4hGet    *trmpb.A4HSessionResponse
	a4hGetErr error
	got       *trmpb.ChangeRequest
}

func (f *fakeTRM) GetChangeRequest(_ context.Context, in *trmpb.GetChangeRequestRequest, _ ...grpc.CallOption) (*trmpb.GetChangeRequestResponse, error) {
	if f.got == nil || f.got.GetId() != in.GetId() {
		return &trmpb.GetChangeRequestResponse{}, nil
	}
	return &trmpb.GetChangeRequestResponse{ChangeRequest: f.got}, nil
}

func (f *fakeTRM) ListChangeRequests(_ context.Context, in *trmpb.ListChangeRequestsRequest, _ ...grpc.CallOption) (*trmpb.ListChangeRequestsResponse, error) {
	f.listReq = in
	return f.listResp, f.listErr
}

func (f *fakeTRM) UpdateChangeRequest(_ context.Context, in *trmpb.UpdateChangeRequestRequest, _ ...grpc.CallOption) (*trmpb.UpdateChangeRequestResponse, error) {
	f.updates++
	return &trmpb.UpdateChangeRequestResponse{ChangeRequest: &trmpb.ChangeRequest{Id: in.GetId(), Severity: in.GetSeverity()}}, nil
}

func (f *fakeTRM) DeleteChangeRequest(_ context.Context, in *trmpb.DeleteChangeRequestRequest, _ ...grpc.CallOption) (*trmpb.DeleteChangeRequestResponse, error) {
	f.deleted = append(f.deleted, in.GetId())
	return &trmpb.DeleteChangeRequestResponse{}, nil
}

func (f *fakeTRM) GetA4HSession(context.Context, *trmpb.GetA4HSessionRequest, ...grpc.CallOption) (*trmpb.A4HSessionResponse, error) {
	return f.a4hGet, f.a4hGetErr
}

// connect starts the server with dial and returns a connected client session.
func connect(t *testing.T, dial Dialer, allowDelete bool) *mcp.ClientSession {
	t.Helper()
	return connectWith(t, dial, Options{Version: "test", AllowDelete: allowDelete})
}

func connectWith(t *testing.T, dial Dialer, opts Options) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	srv := New(dial, opts)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close(); _ = ss.Close(); _ = srv.Close() })
	return cs
}

func dialTo(f *fakeTRM, dials *int) Dialer {
	return func() (trmpb.BFFServiceClient, func() error, error) {
		*dials++
		return f, func() error { return nil }, nil
	}
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out != nil && !res.IsError {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: decode %s: %v", name, b, err)
		}
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func toolNames(t *testing.T, cs *mcp.ClientSession) []string {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	return names
}

func TestDeleteToolsOnlyWithAllowDelete(t *testing.T) {
	deletes := []string{"a4h_session_terminate", "delete_change_request", "delete_comment"}
	var dials int
	without := strings.Join(toolNames(t, connect(t, dialTo(&fakeTRM{}, &dials), false)), " ")
	with := strings.Join(toolNames(t, connect(t, dialTo(&fakeTRM{}, &dials), true)), " ")
	for _, d := range deletes {
		if strings.Contains(without, d) {
			t.Errorf("%s offered without --allow-delete: %s", d, without)
		}
		if !strings.Contains(with, d) {
			t.Errorf("%s missing with --allow-delete: %s", d, with)
		}
	}
	for _, w := range []string{"create_change_request", "update_change_request", "set_change_request_stage", "add_comment", "a4h_session_start"} {
		if !strings.Contains(without, w) {
			t.Errorf("write tool %s missing by default: %s", w, without)
		}
	}
	if dials != 0 {
		t.Errorf("listing tools dialed TRM %d times; want lazy dial", dials)
	}
}

func TestToolAnnotations(t *testing.T) {
	var dials int
	res, err := connect(t, dialTo(&fakeTRM{}, &dials), true).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		a := tool.Annotations
		destructive := a.DestructiveHint == nil || *a.DestructiveHint
		switch {
		case strings.HasPrefix(tool.Name, "list_"), strings.HasPrefix(tool.Name, "get_"), tool.Name == "a4h_session_status":
			if !a.ReadOnlyHint {
				t.Errorf("%s should be read-only", tool.Name)
			}
		case strings.HasPrefix(tool.Name, "delete_"), tool.Name == "a4h_session_terminate":
			if a.ReadOnlyHint || !destructive {
				t.Errorf("%s should be destructive", tool.Name)
			}
		}
	}
}

func TestListChangeRequestsPassesFiltersAndSkipsBlankRows(t *testing.T) {
	f := &fakeTRM{listResp: &trmpb.ListChangeRequestsResponse{ChangeRequests: []*trmpb.ChangeRequest{
		{Id: "CR-1", Description: "Fix pricing", Status: "planned", RequestOwner: "ana"},
		{Id: "<nil>"}, nil, {},
	}}}
	var dials int
	cs := connect(t, dialTo(f, &dials), false)
	var out CRListOut
	res := callTool(t, cs, "list_change_requests", map[string]any{"status": "planned", "assignee": "ana", "include_archived": true}, &out)
	if res.IsError {
		t.Fatalf("tool error: %s", text(res))
	}
	if f.listReq.GetStatus() != "planned" || f.listReq.GetAssignee() != "ana" || !f.listReq.GetIncludeArchived() {
		t.Errorf("filters not passed: %v", f.listReq)
	}
	if len(out.ChangeRequests) != 1 || out.ChangeRequests[0].ID != "CR-1" || out.ChangeRequests[0].Owner != "ana" {
		t.Errorf("got %+v", out.ChangeRequests)
	}
}

func TestUpdateWithNothingToChangeIsRejected(t *testing.T) {
	f := &fakeTRM{}
	var dials int
	cs := connect(t, dialTo(f, &dials), false)
	res := callTool(t, cs, "update_change_request", map[string]any{"id": "CR-1"}, nil)
	if !res.IsError || !strings.Contains(text(res), "nothing to update") {
		t.Errorf("want a nothing-to-update error, got %v %q", res.IsError, text(res))
	}
	var out CROut
	if res := callTool(t, cs, "update_change_request", map[string]any{"id": "CR-1", "severity": "high"}, &out); res.IsError {
		t.Fatalf("tool error: %s", text(res))
	}
	if f.updates != 1 || out.ChangeRequest.Severity != "high" {
		t.Errorf("updates=%d out=%+v", f.updates, out)
	}
}

func TestDeleteChangeRequest(t *testing.T) {
	f := &fakeTRM{}
	var dials int
	var out DeletedOut
	res := callTool(t, connect(t, dialTo(f, &dials), true), "delete_change_request", map[string]any{"id": "CR-9"}, &out)
	if res.IsError || out.Deleted != "CR-9" || len(f.deleted) != 1 || f.deleted[0] != "CR-9" {
		t.Errorf("res=%q out=%+v deleted=%v", text(res), out, f.deleted)
	}
}

func TestNotSignedInPointsAtLogin(t *testing.T) {
	var dials int
	cs := connect(t, func() (trmpb.BFFServiceClient, func() error, error) {
		dials++
		return nil, nil, errors.New("not signed in — run `bai login`")
	}, false)
	res := callTool(t, cs, "list_change_requests", nil, nil)
	if !res.IsError || !strings.Contains(text(res), "`bai login`") {
		t.Errorf("want a login hint, got %v %q", res.IsError, text(res))
	}
	callTool(t, cs, "list_change_requests", nil, nil)
	if dials != 2 {
		t.Errorf("dials = %d; a failed dial should be retried on the next call", dials)
	}
}

func TestAuthErrorRedialsOnNextCall(t *testing.T) {
	f := &fakeTRM{listErr: status.Error(codes.Unauthenticated, "token expired"), listResp: &trmpb.ListChangeRequestsResponse{}}
	var dials int
	cs := connect(t, dialTo(f, &dials), false)
	res := callTool(t, cs, "list_change_requests", nil, nil)
	if !res.IsError || !strings.Contains(text(res), "bai login") {
		t.Errorf("want a login hint, got %q", text(res))
	}
	f.listErr = nil
	if res := callTool(t, cs, "list_change_requests", nil, nil); res.IsError {
		t.Fatalf("tool error after re-login: %s", text(res))
	}
	if dials != 2 {
		t.Errorf("dials = %d; an auth failure should drop the connection", dials)
	}
}

func TestA4HStatus(t *testing.T) {
	var dials int
	none := &fakeTRM{a4hGetErr: status.Error(codes.NotFound, "no session")}
	var out A4HSession
	if res := callTool(t, connect(t, dialTo(none, &dials), false), "a4h_session_status", nil, &out); res.IsError {
		t.Fatalf("tool error: %s", text(res))
	}
	if out.State != "none" || out.Ready || out.Host != "" {
		t.Errorf("no session: got %+v", out)
	}

	ready := &fakeTRM{a4hGet: &trmpb.A4HSessionResponse{Session: &trmpb.A4HSession{
		State: "sap_running", InstanceName: "a4h-ana", PublicIp: "203.0.113.7", Deadline: "2099-01-01T00:00:00Z",
	}}}
	out = A4HSession{}
	callTool(t, connect(t, dialTo(ready, &dials), false), "a4h_session_status", nil, &out)
	if !out.Ready || out.System != "a4h-ana" || out.Host == "" || out.SAPGUI == "" || out.TimeRemaining == "" {
		t.Errorf("ready session: got %+v", out)
	}
}

func TestRequiredArguments(t *testing.T) {
	var dials int
	cs := connect(t, dialTo(&fakeTRM{}, &dials), false)
	res := callTool(t, cs, "add_comment", map[string]any{"change_request_id": "CR-1", "message": "  "}, nil)
	if !res.IsError || !strings.Contains(text(res), "message is required") {
		t.Errorf("got %v %q", res.IsError, text(res))
	}
	if dials != 0 {
		t.Errorf("invalid arguments dialed TRM")
	}
}

// apiServer is a stand-in for the BlueRequests API gateway: the reference
// lookups and the create route the web and mobile apps use.
func apiServer(t *testing.T, createResp string, created *map[string]any) *requests.API {
	t.Helper()
	return (&fakeAPI{createResp: createResp, created: created, repos: `[]`}).start(t)
}

// fakeAPI is the BlueRequests REST API as the MCP server uses it.
type fakeAPI struct {
	createResp string
	created    *map[string]any
	repos      string // GET /projects/{id}/repos response
	issueCode  int    // status for POST .../issues; 0 = 201

	calls []string       // method + path, in order
	issue map[string]any // last issue request body
	pr    map[string]any // last pull-request link body
}

func (f *fakeAPI) start(t *testing.T) *requests.API {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		switch {
		case r.URL.Path == "/rest/trm/v1/requestType/all":
			_, _ = io.WriteString(w, `[{"id":"6f1c0b5e-0000-4000-8000-000000000001","type":"Enhancement"}]`)
		case r.URL.Path == "/rest/trm/v1/severity/all":
			_, _ = io.WriteString(w, `[{"id":"6f1c0b5e-0000-4000-8000-000000000002","type":"Medium"}]`)
		case r.URL.Path == "/rest/trm/v1/change-request/create":
			created := map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&created)
			if f.created != nil {
				*f.created = created
			}
			_, _ = io.WriteString(w, f.createResp)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/projects/") && strings.HasSuffix(r.URL.Path, "/repos"):
			_, _ = io.WriteString(w, f.repos)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/issues"):
			_ = json.NewDecoder(r.Body).Decode(&f.issue)
			if f.issueCode != 0 {
				w.WriteHeader(f.issueCode)
				_, _ = io.WriteString(w, `{"error":{"code":"github_unavailable","message":"GitHub did not answer"}}`)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":"l-1","crId":117,"repoFullName":"bluefunda/hireflow-bff","number":12,"url":"https://github.com/bluefunda/hireflow-bff/issues/12","title":"t","state":"open","origin":"created"}`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/pull-requests"):
			_ = json.NewDecoder(r.Body).Decode(&f.pr)
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":"l-2","crId":117,"repoFullName":"bluefunda/hireflow-bff","number":3,"url":"https://github.com/bluefunda/hireflow-bff/pull/3","title":"feat","state":"open"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	// header.{"sub":"u-1"}.sig
	return &requests.API{BaseURL: srv.URL, Token: func() (string, error) { return "e30.eyJzdWIiOiJ1LTEifQ.sig", nil }}
}

const oneRepo = `[{"id":"r-1","fullName":"bluefunda/hireflow-bff","defaultBranch":"main"}]`
const twoRepos = `[{"id":"r-1","fullName":"bluefunda/hireflow-bff"},{"id":"r-2","fullName":"bluefunda/bff"}]`

func newCR() *fakeTRM {
	return &fakeTRM{got: &trmpb.ChangeRequest{Id: "117", Description: "hireflow-bff: REST pass-through", ProjectId: "53", Status: "planned"}}
}

func TestCreateOpensIssueInTheOnlyRepo(t *testing.T) {
	f := &fakeAPI{createResp: `{"id":117}`, repos: oneRepo}
	var dials int
	cs := connectWith(t, dialTo(newCR(), &dials), Options{Version: "test", API: f.start(t)})

	var out CROut
	res := callTool(t, cs, "create_change_request", map[string]any{
		"description": "hireflow-bff: REST pass-through", "project_id": "53", "request_type": "Enhancement", "severity": "Medium", "title": "hireflow-bff",
	}, &out)
	if res.IsError {
		t.Fatalf("create failed: %s", text(res))
	}
	if out.Issue == nil || out.Issue.Number != 12 || out.Issue.URL == "" || out.IssueNote != "" {
		t.Fatalf("issue = %+v, note %q", out.Issue, out.IssueNote)
	}
	if f.issue["projectRepoId"] != "r-1" || f.issue["mode"] != "create" || f.issue["title"] != "hireflow-bff" {
		t.Fatalf("issue request = %v", f.issue)
	}
	if body, _ := f.issue["body"].(string); !strings.Contains(body, "REST pass-through") || !strings.Contains(body, "CR 117") {
		t.Fatalf("issue body = %q", body)
	}
}

func TestCreateWithSeveralReposNeedsRepoBeforeCreating(t *testing.T) {
	f := &fakeAPI{createResp: `{"id":117}`, repos: twoRepos}
	var dials int
	cs := connectWith(t, dialTo(newCR(), &dials), Options{Version: "test", API: f.start(t)})

	res := callTool(t, cs, "create_change_request", map[string]any{"description": "x", "project_id": "53", "request_type": "Enhancement", "severity": "Medium"}, nil)
	if !res.IsError || !strings.Contains(text(res), "bluefunda/bff") {
		t.Fatalf("want an error listing the repos, got %s", text(res))
	}
	for _, c := range f.calls {
		if strings.Contains(c, "change-request/create") {
			t.Fatal("the CR was created even though the issue's repo was unknown")
		}
	}

	var out CROut
	res = callTool(t, cs, "create_change_request", map[string]any{"description": "x", "project_id": "53", "request_type": "Enhancement", "severity": "Medium", "repo": "hireflow-bff"}, &out)
	if res.IsError || out.Issue == nil || f.issue["projectRepoId"] != "r-1" {
		t.Fatalf("repo by short name: %s, issue request %v", text(res), f.issue)
	}
}

func TestCreateKeepsCRWhenIssueFails(t *testing.T) {
	f := &fakeAPI{createResp: `{"id":117}`, repos: oneRepo, issueCode: http.StatusBadGateway}
	var dials int
	cs := connectWith(t, dialTo(newCR(), &dials), Options{Version: "test", API: f.start(t)})

	var out CROut
	res := callTool(t, cs, "create_change_request", map[string]any{"description": "x", "project_id": "53", "request_type": "Enhancement", "severity": "Medium"}, &out)
	if res.IsError || out.ChangeRequest.ID != "117" || out.Issue != nil {
		t.Fatalf("res %s, out %+v", text(res), out)
	}
	if !strings.Contains(out.IssueNote, "create_issue") || !strings.Contains(out.IssueNote, "GitHub did not answer") {
		t.Fatalf("note = %q", out.IssueNote)
	}
}

func TestCreateWithoutReposOrWithNoIssue(t *testing.T) {
	f := &fakeAPI{createResp: `{"id":117}`, repos: `[]`}
	var dials int
	cs := connectWith(t, dialTo(newCR(), &dials), Options{Version: "test", API: f.start(t)})

	var out CROut
	res := callTool(t, cs, "create_change_request", map[string]any{"description": "x", "project_id": "53", "request_type": "Enhancement", "severity": "Medium"}, &out)
	if res.IsError {
		t.Fatalf("no repos: %s", text(res))
	}
	if out.ChangeRequest.ID != "117" || out.Issue != nil || !strings.Contains(out.IssueNote, "no GitHub repos") {
		t.Fatalf("no repos: %+v", out)
	}

	f.calls = nil
	out = CROut{}
	callTool(t, cs, "create_change_request", map[string]any{"description": "x", "project_id": "53", "request_type": "Enhancement", "severity": "Medium", "no_issue": true}, &out)
	for _, c := range f.calls {
		if strings.HasSuffix(c, "/repos") || strings.HasSuffix(c, "/issues") {
			t.Fatalf("no_issue still called %s", c)
		}
	}
	if out.ChangeRequest.ID != "117" || !strings.Contains(out.IssueNote, "no_issue") {
		t.Fatalf("no_issue: %+v", out)
	}
}

func TestCreateIssueAndLinkPullRequestForExistingCR(t *testing.T) {
	f := &fakeAPI{repos: oneRepo}
	var dials int
	cs := connectWith(t, dialTo(newCR(), &dials), Options{Version: "test", API: f.start(t)})

	var issue LinkOut
	if res := callTool(t, cs, "create_issue", map[string]any{"change_request_id": "117"}, &issue); res.IsError {
		t.Fatalf("create_issue: %s", text(res))
	}
	if issue.Link.Number != 12 || !strings.HasPrefix(f.issue["body"].(string), "hireflow-bff: REST pass-through") {
		t.Fatalf("issue %+v, request %v", issue.Link, f.issue)
	}

	var pr LinkOut
	if res := callTool(t, cs, "link_pull_request", map[string]any{"change_request_id": "117", "number": 3}, &pr); res.IsError {
		t.Fatalf("link_pull_request: %s", text(res))
	}
	if pr.Link.Number != 3 || f.pr["projectRepoId"] != "r-1" || f.pr["number"] != float64(3) {
		t.Fatalf("pr %+v, request %v", pr.Link, f.pr)
	}

	if res := callTool(t, cs, "link_pull_request", map[string]any{"change_request_id": "117"}, nil); !res.IsError {
		t.Fatal("link_pull_request without a number succeeded")
	}
}

func TestListProjectRepos(t *testing.T) {
	f := &fakeAPI{repos: twoRepos}
	var dials int
	cs := connectWith(t, dialTo(newCR(), &dials), Options{Version: "test", API: f.start(t)})
	var out ReposOut
	if res := callTool(t, cs, "list_project_repos", map[string]any{"project_id": "53"}, &out); res.IsError {
		t.Fatalf("list_project_repos: %s", text(res))
	}
	if len(out.Repos) != 2 || out.Repos[1].FullName != "bluefunda/bff" {
		t.Fatalf("repos = %+v", out.Repos)
	}
}

func TestCreateChangeRequestTool(t *testing.T) {
	var created map[string]any
	f := &fakeTRM{got: &trmpb.ChangeRequest{Id: "117", Description: "cai-gw routes", ProjectId: "53", RequestType: "Enhancement", Severity: "Medium", Status: "planned"}}
	var dials int
	cs := connectWith(t, dialTo(f, &dials), Options{Version: "test", API: apiServer(t, `{"id":117}`, &created)})

	var out CROut
	res := callTool(t, cs, "create_change_request", map[string]any{
		"description": "cai-gw routes", "project_id": "53", "request_type": "Enhancement", "severity": "Medium",
	}, &out)
	if res.IsError {
		t.Fatalf("create failed: %s", text(res))
	}
	if out.ChangeRequest.ID != "117" || out.ChangeRequest.Status != "planned" || out.ChangeRequest.Severity != "Medium" {
		t.Fatalf("out = %+v", out.ChangeRequest)
	}
	if created["createdBy"] != "u-1" || created["requestedBy"] != "u-1" || created["projectId"] != float64(53) {
		t.Fatalf("payload = %v", created)
	}
}

func TestCreateChangeRequestToolReportsBackendError(t *testing.T) {
	var created map[string]any
	var dials int
	cs := connectWith(t, dialTo(&fakeTRM{}, &dials), Options{Version: "test",
		API: apiServer(t, `[{"status":"error","message":"project 53 has no default template"}]`, &created)})
	res := callTool(t, cs, "create_change_request", map[string]any{
		"description": "x", "project_id": "53", "request_type": "Enhancement", "severity": "Medium",
	}, nil)
	if !res.IsError || !strings.Contains(text(res), "project 53 has no default template") {
		t.Fatalf("want the backend's message as a tool error, got error=%v %q", res.IsError, text(res))
	}
}

func TestCreateChangeRequestToolNeedsProject(t *testing.T) {
	var dials int
	cs := connectWith(t, dialTo(&fakeTRM{}, &dials), Options{Version: "test", API: &requests.API{}})
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_change_request", Arguments: map[string]any{"description": "x"}})
	if err == nil && !res.IsError {
		t.Fatal("create without project_id succeeded")
	}
}
