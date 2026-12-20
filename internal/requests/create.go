package requests

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// DefaultAPIURL is the BlueRequests API gateway. Creating a change request
// goes through it, to trm-backend-go's REST API, exactly as the web, iOS and
// Android apps do (POST /rest/trm/v1/change-request/create with the full
// request body). The TRM BFF's gRPC create sends only part of that body
// (no createdBy), which trm-backend-go refuses.
const DefaultAPIURL = "https://api.bluefunda.com/requests"

// ErrNotSignedIn is returned when the API refuses the token. Its text
// contains "not signed in" so callers can point the user at `bai login`.
var ErrNotSignedIn = errors.New("not signed in to BlueRequests, or the sign-in expired")

// API is a client of the BlueRequests REST API, acting as the signed-in user.
type API struct {
	// BaseURL defaults to DefaultAPIURL.
	BaseURL string
	// Token returns the user's current access token.
	Token func() (string, error)
	// HTTP defaults to a client with a 30s timeout.
	HTTP *http.Client
}

// NewChangeRequest is what a caller gives to create a change request.
// RequestType, Severity and Assignee take what a person would type (a
// type or severity label, a username, email or name) or an ID.
type NewChangeRequest struct {
	Title       string // short description; derived from Description when empty
	Description string
	ProjectID   string
	RequestType string
	Severity    string
	Assignee    string
}

// createBody is POST /change-request/create's body, field for field as cai
// web (newRequestModel.js buildPayload) and cai-ios (NewChangeRequestPayload)
// send it for a request with no platforms and no stages of its own (the
// project's default template is applied by the backend).
type createBody struct {
	ShortDescription   string         `json:"shortDescription"`
	Description        string         `json:"description"`
	ProjectID          int            `json:"projectId"`
	RequestType        string         `json:"requestType"`
	Severity           string         `json:"severity"`
	RequestedBy        string         `json:"requestedBy"`
	AssignedTo         string         `json:"assignedTo,omitempty"`
	CreatedBy          string         `json:"createdBy"`
	UpdatedBy          string         `json:"updatedBy"`
	TicketURL          string         `json:"ticketUrl"`
	Archive            bool           `json:"archive"`
	Platform           []any          `json:"platform"`
	Template           *string        `json:"template"`
	Stage              []any          `json:"stage"`
	RequestID          string         `json:"requestId"`
	DeploymentBranches []deployBranch `json:"deploymentBranches"`
	Repo               string         `json:"repo"`
	QualityCheck       string         `json:"qualityCheck"`
}

type deployBranch struct {
	System string `json:"system"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// reference is a request type or severity.
type reference struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

type user struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
}

// CreateChangeRequest creates a change request as the signed-in user and
// returns its ID.
func (a *API) CreateChangeRequest(ctx context.Context, in NewChangeRequest) (string, error) {
	description := strings.TrimSpace(in.Description)
	if description == "" {
		return "", errors.New("description is required")
	}
	projectID, err := strconv.Atoi(strings.TrimSpace(in.ProjectID))
	if err != nil || projectID <= 0 {
		return "", errors.New("project_id is required: the numeric project ID (it is in the project's URL, e.g. .../requests/projects/53)")
	}
	token, err := a.Token()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNotSignedIn, err)
	}
	me, err := subject(token)
	if err != nil {
		return "", err
	}

	requestType, err := a.resolveReference(ctx, token, "request_type", "/rest/trm/v1/requestType/all", in.RequestType)
	if err != nil {
		return "", err
	}
	severity, err := a.resolveReference(ctx, token, "severity", "/rest/trm/v1/severity/all", in.Severity)
	if err != nil {
		return "", err
	}
	var assignee string
	if strings.TrimSpace(in.Assignee) != "" {
		if assignee, err = a.resolveUser(ctx, token, in.Assignee); err != nil {
			return "", err
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = TitleFromDescription(description)
	}

	body := createBody{
		ShortDescription: title,
		Description:      description,
		ProjectID:        projectID,
		RequestType:      requestType,
		Severity:         severity,
		RequestedBy:      me,
		AssignedTo:       assignee,
		CreatedBy:        me,
		UpdatedBy:        me,
		Platform:         []any{},
		Stage:            []any{},
		DeploymentBranches: []deployBranch{
			{System: "qa"}, {System: "prd"},
		},
		QualityCheck: "pending",
	}
	raw, err := a.do(ctx, token, http.MethodPost, "/rest/trm/v1/change-request/create", nil, body)
	if err != nil {
		return "", err
	}
	return createdID(raw)
}

// createdID reads the create response: the flat created request ({"id": 117,
// ...}), or, on failure, HTTP 200 with [{"status":"error","message":"..."}].
func createdID(raw []byte) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var errs []struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		}
		if json.Unmarshal(trimmed, &errs) == nil && len(errs) > 0 && errs[0].Message != "" {
			return "", fmt.Errorf("BlueRequests refused the change request: %s", errs[0].Message)
		}
		return "", fmt.Errorf("BlueRequests refused the change request: %s", snippet(trimmed))
	}
	var created struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(trimmed, &created); err != nil || len(created.ID) == 0 || string(created.ID) == "null" {
		return "", fmt.Errorf("unexpected response from BlueRequests: %s", snippet(trimmed))
	}
	return strings.Trim(string(created.ID), `"`), nil
}

// resolveReference turns a request type or severity label into its ID.
// Matching ignores case, spaces, hyphens and underscores, so "break fix"
// finds "Break-fix". An ID passes through unchanged.
func (a *API) resolveReference(ctx context.Context, token, field, path, value string) (string, error) {
	value = strings.TrimSpace(value)
	if isUUID(value) {
		return value, nil
	}
	raw, err := a.do(ctx, token, http.MethodGet, path, nil, nil)
	if err != nil {
		return "", fmt.Errorf("look up %s values: %w", field, err)
	}
	var refs []reference
	if err := decodeList(raw, &refs); err != nil {
		return "", fmt.Errorf("look up %s values: unexpected response: %s", field, snippet(raw))
	}
	choices := make([]string, 0, len(refs))
	for _, r := range refs {
		choices = append(choices, r.Type)
		if value != "" && (fold(r.Type) == fold(value) || fold(r.Description) == fold(value)) {
			return r.ID, nil
		}
	}
	slices.Sort(choices)
	if value == "" {
		return "", fmt.Errorf("%s is required: one of %s", field, strings.Join(choices, ", "))
	}
	return "", fmt.Errorf("unknown %s %q: one of %s", field, value, strings.Join(choices, ", "))
}

// resolveUser turns a username, email or name into a user ID. It must match
// exactly one user.
func (a *API) resolveUser(ctx context.Context, token, who string) (string, error) {
	who = strings.TrimSpace(who)
	if isUUID(who) {
		return who, nil
	}
	var query url.Values
	if strings.Contains(who, "@") {
		query = url.Values{"email": {who}}
	}
	raw, err := a.do(ctx, token, http.MethodGet, "/rest/trm/v1/user", query, nil)
	if err != nil {
		return "", fmt.Errorf("look up assignee %q: %w", who, err)
	}
	var users []user
	if err := decodeList(raw, &users); err != nil {
		return "", fmt.Errorf("look up assignee %q: unexpected response: %s", who, snippet(raw))
	}
	var matches []user
	for _, u := range users {
		full := strings.TrimSpace(u.FirstName + " " + u.LastName)
		if strings.EqualFold(u.Email, who) || strings.EqualFold(u.Name, who) || strings.EqualFold(full, who) {
			matches = append(matches, u)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0].ID, nil
	case 0:
		return "", fmt.Errorf("no BlueRequests user matches assignee %q: give their email", who)
	default:
		return "", fmt.Errorf("%d users match assignee %q: give their email", len(matches), who)
	}
}

// decodeList reads a list that the API returns either bare ([...]) or
// wrapped in an object under one key ({"requestTypes": [...]}).
func decodeList[T any](raw []byte, out *[]T) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		return json.Unmarshal(trimmed, out)
	}
	var wrapped map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &wrapped); err != nil {
		return err
	}
	var lists []json.RawMessage
	for _, v := range wrapped {
		if v = bytes.TrimSpace(v); len(v) > 0 && v[0] == '[' {
			lists = append(lists, v)
		}
	}
	if len(lists) != 1 {
		return fmt.Errorf("expected one list in the response, found %d", len(lists))
	}
	return json.Unmarshal(lists[0], out)
}

// do sends one request with the same headers the apps send and returns the
// body of a 2xx response.
func (a *API) do(ctx context.Context, token, method, path string, query url.Values, body any) ([]byte, error) {
	base := strings.TrimRight(a.BaseURL, "/")
	if base == "" {
		base = DefaultAPIURL
	}
	u := base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Access-Token", token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := a.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("BlueRequests API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("BlueRequests API: read response: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%w (HTTP %d)", ErrNotSignedIn, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, fmt.Errorf("BlueRequests API: %s %s: HTTP %d: %s", method, path, resp.StatusCode, snippet(raw))
	}
	return raw, nil
}

// TitleFromDescription is the short description the web app derives when
// none is given: the first sentence of the first line, at most 8 words and
// 80 characters (cai newRequestModel.js titleFromDescription).
func TitleFromDescription(description string) string {
	var first string
	for line := range strings.SplitSeq(strings.TrimSpace(description), "\n") {
		if strings.TrimSpace(line) != "" {
			first = strings.TrimSpace(line)
			break
		}
	}
	if loc := sentenceEnd.FindStringIndex(first); loc != nil {
		first = first[:loc[0]+1]
	}
	first = strings.TrimRight(strings.TrimSpace(first), ".!?")
	words := strings.Fields(first)
	short := strings.Join(words[:min(len(words), 8)], " ")
	if len(words) > 8 {
		short += "…"
	}
	if r := []rune(short); len(r) > 80 {
		short = string(r[:79]) + "…"
	}
	return short
}

var (
	sentenceEnd = regexp.MustCompile(`[.!?]\s`)
	uuidRE      = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	foldRE      = regexp.MustCompile(`[\s_-]+`)
)

func isUUID(s string) bool { return uuidRE.MatchString(s) }

func fold(s string) string { return strings.ToLower(foldRE.ReplaceAllString(s, "")) }

// subject is the token's sub claim: the user's BlueRequests user ID. The
// signature is not checked here; the API verifies the token.
func subject(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("%w: malformed access token", ErrNotSignedIn)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("%w: malformed access token", ErrNotSignedIn)
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Sub == "" {
		return "", fmt.Errorf("%w: access token has no subject", ErrNotSignedIn)
	}
	return claims.Sub, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
