package client

import (
	"encoding/json"
	"testing"

	"github.com/tom-redmine/go-redmine-cli/internal/models"
)

// decodeIssueBody marshals a request the same way the HTTP client does and
// returns the nested "issue" object for assertion.
func decodeIssueBody(t *testing.T, req any) map[string]json.RawMessage {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	var body struct {
		Issue map[string]json.RawMessage `json:"issue"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	return body.Issue
}

func TestIssueCreateRequestUsesParentIssueID(t *testing.T) {
	parentID := 123
	issue := decodeIssueBody(t, IssueCreateRequest{Issue: models.IssueRequest{
		Subject:       "child",
		ParentIssueID: &parentID,
	}})

	got, ok := issue["parent_issue_id"]
	if !ok {
		t.Fatalf("create body is missing issue.parent_issue_id: %v", issue)
	}
	if string(got) != "123" {
		t.Errorf("issue.parent_issue_id = %s, want 123", got)
	}
	if _, ok := issue["parent_id"]; ok {
		t.Errorf("create body must not contain issue.parent_id: %v", issue)
	}
}

func TestIssueUpdateRequestUsesParentIssueID(t *testing.T) {
	t.Run("with parent", func(t *testing.T) {
		parentID := 456
		issue := decodeIssueBody(t, IssueUpdateRequest{Issue: models.IssueUpdate{
			Subject:       strPtr("renamed"),
			ParentIssueID: &parentID,
		}})

		got, ok := issue["parent_issue_id"]
		if !ok {
			t.Fatalf("update body is missing issue.parent_issue_id: %v", issue)
		}
		if string(got) != "456" {
			t.Errorf("issue.parent_issue_id = %s, want 456", got)
		}
		if _, ok := issue["parent_id"]; ok {
			t.Errorf("update body must not contain issue.parent_id: %v", issue)
		}
		if string(issue["subject"]) != `"renamed"` {
			t.Errorf("issue.subject = %s, want %q", issue["subject"], "renamed")
		}
	})

	t.Run("without parent", func(t *testing.T) {
		issue := decodeIssueBody(t, IssueUpdateRequest{Issue: models.IssueUpdate{Subject: strPtr("renamed")}})
		if _, ok := issue["parent_issue_id"]; ok {
			t.Errorf("unrelated update must omit issue.parent_issue_id: %v", issue)
		}
		if string(issue["subject"]) != `"renamed"` {
			t.Errorf("issue.subject = %s, want %q", issue["subject"], "renamed")
		}
	})
}

// Parent filtering is a query parameter, not a write attribute. It must keep
// its API name even though issue writes now use parent_issue_id.
func TestParentFilterStaysQueryParam(t *testing.T) {
	opts := IssueListOpts{ParentID: 123}
	params := opts.Params()
	if got := params.Get("parent_id"); got != "123" {
		t.Errorf("parent_id = %q, want 123", got)
	}
	if got := params.Get("parent_issue_id"); got != "" {
		t.Errorf("parent_issue_id = %q, want empty", got)
	}
}
