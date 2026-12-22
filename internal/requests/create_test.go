package requests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	me        = "11111111-2222-3333-4444-555555555555"
	enhanceID = "681d3d39-7946-40d1-9a3c-f6bd4274e92f"
	mediumID  = "5d3304a7-7455-4655-98a8-a9c5dfadcde2"
	danaID    = "99999999-8888-7777-6666-555555555555"
)

// tokenFor builds an unsigned JWT with the given sub; the API client only
// reads the claim, the backend verifies the signature.
func tokenFor(sub string) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]string{"alg": "RS256"}) + "." + enc(map[string]string{"sub": sub}) + ".sig"
}

// fakeTRM serves the routes the apps use, from in-memory reference data.
type fakeTRM struct {
	t          *testing.T
	created    map[string]any
	createResp string
	status     int
}

func (f *fakeTRM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if got := r.Header.Get("Authorization"); got != "Bearer "+tokenFor(me) || r.Header.Get("Access-Token") != tokenFor(me) {
		f.t.Errorf("%s %s: auth headers = %q / %q", r.Method, r.URL.Path, got, r.Header.Get("Access-Token"))
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /rest/trm/v1/requestType/all":
		// Production wraps the list (seen on the live gateway).
		_, _ = io.WriteString(w, `{"requestTypes":[{"id":"`+enhanceID+`","type":"Enhancement"},{"id":"a","type":"Break-fix"},{"id":"b","type":"Emergency"}]}`)
	case "GET /rest/trm/v1/severity/all":
		_, _ = io.WriteString(w, `{"severities":[{"id":"h","type":"High"},{"id":"`+mediumID+`","type":"Medium"},{"id":"l","type":"Low"}]}`)
	case "GET /rest/trm/v1/user":
		if r.URL.Query().Get("email") != "dana@example.test" {
			_, _ = io.WriteString(w, `[]`)
			return
		}
		_, _ = io.WriteString(w, `[{"id":"`+danaID+`","name":"Dana","email":"dana@example.test"}]`)
	case "POST /rest/trm/v1/change-request/create":
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			f.t.Errorf("content type %q", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(&f.created); err != nil {
			f.t.Fatal(err)
		}
		resp := f.createResp
		if resp == "" {
			resp = `{"id":117,"description":"x"}`
		}
		_, _ = io.WriteString(w, resp)
	default:
		f.t.Errorf("unexpected %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}
}

func newAPI(t *testing.T, f *fakeTRM) *API {
	f.t = t
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &API{BaseURL: srv.URL, Token: func() (string, error) { return tokenFor(me), nil }}
}

func TestCreateSendsTheAppsPayload(t *testing.T) {
	f := &fakeTRM{}
	id, err := newAPI(t, f).CreateChangeRequest(context.Background(), NewChangeRequest{
		Description: "cai-gw: HireFlow routes. Add KrakenD endpoints.\nMore detail.",
		ProjectID:   "53", RequestType: "enhancement", Severity: "Medium", Assignee: "dana@example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != "117" {
		t.Fatalf("id = %q", id)
	}
	b := f.created
	want := map[string]any{
		"shortDescription": "cai-gw: HireFlow routes",
		"projectId":        float64(53),
		"requestType":      enhanceID,
		"severity":         mediumID,
		"createdBy":        me, // the missing field the BFF's create left out
		"updatedBy":        me,
		"requestedBy":      me,
		"assignedTo":       danaID,
		"archive":          false,
		"template":         nil,
		"qualityCheck":     "pending",
		"requestId":        "",
		"ticketUrl":        "",
		"repo":             "",
	}
	for k, v := range want {
		if b[k] != v {
			t.Errorf("%s = %#v, want %#v", k, b[k], v)
		}
	}
	for _, k := range []string{"stage", "platform"} {
		if arr, ok := b[k].([]any); !ok || len(arr) != 0 {
			t.Errorf("%s = %#v, want []", k, b[k])
		}
	}
	if br, _ := b["deploymentBranches"].([]any); len(br) != 2 {
		t.Errorf("deploymentBranches = %#v", b["deploymentBranches"])
	}
}

func TestCreateWithoutAssigneeLeavesItOut(t *testing.T) {
	f := &fakeTRM{}
	if _, err := newAPI(t, f).CreateChangeRequest(context.Background(), NewChangeRequest{
		Title: "Given title", Description: "d", ProjectID: "53", RequestType: enhanceID, Severity: mediumID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.created["assignedTo"]; ok {
		t.Error("assignedTo sent without an assignee")
	}
	if f.created["shortDescription"] != "Given title" {
		t.Errorf("title = %v", f.created["shortDescription"])
	}
}

func TestCreateSurfacesTheBackendError(t *testing.T) {
	f := &fakeTRM{createResp: `[{"time":"2026-12-20T19:42:26Z","status":"error","message":"insert failed for change request"}]`}
	_, err := newAPI(t, f).CreateChangeRequest(context.Background(), NewChangeRequest{
		Description: "d", ProjectID: "53", RequestType: "Enhancement", Severity: "Medium",
	})
	if err == nil || !strings.Contains(err.Error(), "insert failed for change request") {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateValidation(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		in   NewChangeRequest
		want string
	}{
		{"no description", NewChangeRequest{ProjectID: "53"}, "description is required"},
		{"no project", NewChangeRequest{Description: "d"}, "project_id is required"},
		{"bad project", NewChangeRequest{Description: "d", ProjectID: "hireflow"}, "project_id is required"},
		{"no type", NewChangeRequest{Description: "d", ProjectID: "53", Severity: "Low"}, "request_type is required: one of Break-fix, Emergency, Enhancement"},
		{"unknown type", NewChangeRequest{Description: "d", ProjectID: "53", RequestType: "change", Severity: "Low"}, `unknown request_type "change": one of Break-fix, Emergency, Enhancement`},
		{"unknown severity", NewChangeRequest{Description: "d", ProjectID: "53", RequestType: "Break fix", Severity: "critical"}, `unknown severity "critical": one of High, Low, Medium`},
		{"unknown assignee", NewChangeRequest{Description: "d", ProjectID: "53", RequestType: "Emergency", Severity: "High", Assignee: "nobody@example.test"}, "no BlueRequests user matches"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeTRM{}
			_, err := newAPI(t, f).CreateChangeRequest(ctx, tt.in)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			if f.created != nil {
				t.Fatal("created despite invalid input")
			}
		})
	}
}

func TestCreateRejectedTokenIsNotSignedIn(t *testing.T) {
	f := &fakeTRM{status: http.StatusUnauthorized}
	_, err := newAPI(t, f).CreateChangeRequest(context.Background(), NewChangeRequest{Description: "d", ProjectID: "53", RequestType: "x", Severity: "y"})
	if !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("err = %v", err)
	}
}

func TestTitleFromDescription(t *testing.T) {
	tests := map[string]string{
		"Fix login. Then more.":                            "Fix login",
		"\n\n  First line here\nnext":                      "First line here",
		"one two three four five six seven eight nine ten": "one two three four five six seven eight…",
		"Done!": "Done",
	}
	for in, want := range tests {
		if got := TitleFromDescription(in); got != want {
			t.Errorf("TitleFromDescription(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodeListAcceptsBareAndWrapped(t *testing.T) {
	for _, raw := range []string{`[{"id":"1"}]`, `{"users":[{"id":"1"}],"total":1}`} {
		var out []user
		if err := decodeList([]byte(raw), &out); err != nil || len(out) != 1 || out[0].ID != "1" {
			t.Errorf("%s: %v %v", raw, out, err)
		}
	}
	var out []user
	if err := decodeList([]byte(`{"a":[],"b":[]}`), &out); err == nil {
		t.Error("two lists accepted")
	}
}

func TestResolveRepo(t *testing.T) {
	repos := []Repo{{ID: "1", FullName: "bluefunda/hireflow"}, {ID: "2", FullName: "bluefunda/hireflow-bff"}, {ID: "3", FullName: "other/hireflow"}}
	for _, c := range []struct {
		name, want, errHas string
	}{
		{name: "bluefunda/hireflow-bff", want: "2"},
		{name: "HireFlow-BFF", want: "2"},
		{name: "other/hireflow", want: "3"},
		{name: "hireflow", errHas: "more than one"},
		{name: "nope", errHas: "not bound"},
		{name: "", errHas: "has 3 repos"},
	} {
		got, err := ResolveRepo(repos, c.name)
		if c.errHas != "" {
			if err == nil || !strings.Contains(err.Error(), c.errHas) {
				t.Errorf("%q: err = %v, want %q", c.name, err, c.errHas)
			}
			continue
		}
		if err != nil || got.ID != c.want {
			t.Errorf("%q: got %+v, %v", c.name, got, err)
		}
	}
	if got, err := ResolveRepo(repos[:1], ""); err != nil || got.ID != "1" {
		t.Errorf("only repo: %+v, %v", got, err)
	}
	if _, err := ResolveRepo(nil, "x"); !errors.Is(err, ErrNoRepos) {
		t.Errorf("no repos: %v", err)
	}
}
