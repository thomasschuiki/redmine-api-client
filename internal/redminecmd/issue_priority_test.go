package redminecmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// issueUpdateTestServer captures the body of PUT /issues/43473.json, which is
// what `redmine issue update 43473` sends.
func issueUpdateTestServer(t *testing.T, got *map[string]json.RawMessage, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/issues/43473.json" {
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
			return
		}
		calls.Add(1)
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var body struct {
			Issue map[string]json.RawMessage `json:"issue"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		*got = body.Issue
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setupIssueUpdateClient(t *testing.T, baseURL string) {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := filepath.Join(xdg, "redmine-cli")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	cfg := "url: " + baseURL + "\nauth:\n  type: api_key\n  key: test-token\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(cfg), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	previous := redmineClient
	redmineClient = nil
	t.Cleanup(func() { redmineClient = previous })
}

func runIssueUpdate(t *testing.T, args ...string) error {
	t.Helper()
	base := []string{
		"redmine", "--connect-timeout", "5s", "--max-time", "10s", "--retries", "0",
		"issue", "update", "43473",
	}
	return Run().Run(context.Background(), append(base, args...))
}

func TestIssueUpdateSendsPriorityID(t *testing.T) {
	var got map[string]json.RawMessage
	var calls atomic.Int32
	srv := issueUpdateTestServer(t, &got, &calls)
	setupIssueUpdateClient(t, srv.URL)

	if err := runIssueUpdate(t, "--priority", "5"); err != nil {
		t.Fatalf("run issue update --priority 5: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("request count = %d, want 1", calls.Load())
	}
	if string(got["priority_id"]) != "5" {
		t.Errorf("issue.priority_id = %s, want 5", got["priority_id"])
	}
	if len(got) != 1 {
		t.Errorf("update body has unexpected fields: %v", got)
	}
}

func TestIssueUpdateOmitsPriorityWhenUnset(t *testing.T) {
	var got map[string]json.RawMessage
	var calls atomic.Int32
	srv := issueUpdateTestServer(t, &got, &calls)
	setupIssueUpdateClient(t, srv.URL)

	if err := runIssueUpdate(t, "--status", "3"); err != nil {
		t.Fatalf("run issue update --status 3: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("request count = %d, want 1", calls.Load())
	}
	if _, ok := got["priority_id"]; ok {
		t.Errorf("update body must omit priority_id when --priority is unset: %v", got)
	}
	if string(got["status_id"]) != "3" {
		t.Errorf("issue.status_id = %s, want 3", got["status_id"])
	}
}

func TestIssueUpdateRejectsNonPositivePriority(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			var got map[string]json.RawMessage
			var calls atomic.Int32
			srv := issueUpdateTestServer(t, &got, &calls)
			setupIssueUpdateClient(t, srv.URL)

			err := runIssueUpdate(t, "--priority", value)
			if err == nil || !strings.Contains(err.Error(), "--priority must be positive") {
				t.Fatalf("error = %v, want '--priority must be positive'", err)
			}
			if calls.Load() != 0 {
				t.Errorf("request count = %d, want 0 for invalid priority", calls.Load())
			}
		})
	}
}
