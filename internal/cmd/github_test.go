package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// apiServer is the API gateway: GitHub connected or not, and the token it saw.
func apiServer(t *testing.T, connected bool) (*httptest.Server, *string) {
	t.Helper()
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if auth != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/oauth/github/status":
			if connected {
				_, _ = w.Write([]byte(`{"connected":true,"username":"octo"}`))
			} else {
				_, _ = w.Write([]byte(`{"connected":false,"username":""}`))
			}
		case "/oauth/github/authorize":
			_, _ = w.Write([]byte(`{"authorizeUrl":"https://github.com/login/oauth/authorize?x=1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("BAI_API_URL", srv.URL)
	t.Setenv("BAI_TOKEN_COMMAND", "echo test-token")
	return srv, &auth
}

func TestFetchGitHubStatus(t *testing.T) {
	_, auth := apiServer(t, true)
	st, _, err := fetchGitHubStatus(context.Background())
	if err != nil || !st.Connected || st.Username != "octo" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if *auth != "Bearer test-token" {
		t.Errorf("Authorization = %q, want the user's token", *auth)
	}
}

func TestAPIGet_SignedOut(t *testing.T) {
	apiServer(t, false)
	t.Setenv("BAI_TOKEN_COMMAND", "echo wrong-token")
	var st githubStatus
	if _, err := apiGet(context.Background(), "/oauth/github/status", &st); err == nil || !strings.Contains(err.Error(), "login") {
		t.Errorf("err = %v, want a hint to log in", err)
	}
}

func TestAPIGet_Authorize(t *testing.T) {
	apiServer(t, false)
	var start struct {
		AuthorizeURL string `json:"authorizeUrl"`
	}
	if _, err := apiGet(context.Background(), "/oauth/github/authorize", &start); err != nil || !strings.HasPrefix(start.AuthorizeURL, "https://github.com/") {
		t.Errorf("authorize = %+v, %v", start, err)
	}
}

func TestGitHubConnect_AlreadyConnected(t *testing.T) {
	apiServer(t, true)
	if err := runGitHubConnect(githubConnectCmd, nil); err != nil {
		t.Errorf("connect when connected: %v", err)
	}
}
