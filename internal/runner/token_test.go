package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestServiceTokens_ClientCredentialsAndCache(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "client_credentials" ||
			r.PostForm.Get("client_id") != "bai-runner" || r.PostForm.Get("client_secret") != "s3cret" {
			http.Error(w, `{"error":"unauthorized_client"}`, http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"svc-token","expires_in":300}`))
	}))
	defer srv.Close()

	s := &ServiceTokens{TokenURL: srv.URL, ClientID: "bai-runner", ClientSecret: "s3cret"}
	for range 3 {
		tok, err := s.Token(context.Background())
		if err != nil || tok != "svc-token" {
			t.Fatalf("Token() = %q, %v", tok, err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("fetched %d times; a valid token should be cached", calls.Load())
	}

	bad := &ServiceTokens{TokenURL: srv.URL, ClientID: "bai-runner", ClientSecret: "wrong"}
	if _, err := bad.Token(context.Background()); err == nil {
		t.Error("a rejected client should be an error")
	}
}
