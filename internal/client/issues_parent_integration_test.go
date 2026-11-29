//go:build integration

package client

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/tom-redmine/go-redmine-cli/internal/config"
	"github.com/tom-redmine/go-redmine-cli/internal/models"
)

// TestIssueParentWritesAgainstRedmine checks parent create/update writes against
// a live Redmine 7 instance. Run with:
//
//	REDMINE_URL=https://redmine.example REDMINE_API_KEY=... REDMINE_PROJECT=myproject \
//	  go test -tags=integration ./internal/client -run TestIssueParentWritesAgainstRedmine
func TestIssueParentWritesAgainstRedmine(t *testing.T) {
	baseURL := os.Getenv("REDMINE_URL")
	apiKey := os.Getenv("REDMINE_API_KEY")
	projectIdentifier := os.Getenv("REDMINE_PROJECT")
	if baseURL == "" || apiKey == "" || projectIdentifier == "" {
		t.Skip("set REDMINE_URL, REDMINE_API_KEY and REDMINE_PROJECT to run Redmine integration tests")
	}

	cl := New(&config.Config{
		URL:  baseURL,
		Auth: config.AuthConfig{Type: "api_key", APIKey: apiKey},
	}, 5*time.Second, 30*time.Second, 0)
	ctx := context.Background()

	project, err := cl.ResolveProject(ctx, projectIdentifier)
	if err != nil {
		t.Fatalf("resolve project %q: %v", projectIdentifier, err)
	}

	createIssue := func(subject string, parentID *int) *Issue {
		t.Helper()
		req := IssueCreateRequest{Issue: models.IssueRequest{
			Subject:       subject,
			ProjectID:     &project.ID,
			ParentIssueID: parentID,
		}}
		issue, err := cl.CreateIssue(ctx, req)
		if err != nil {
			t.Fatalf("create issue %q: %v", subject, err)
		}
		t.Cleanup(func() {
			if err := cl.DeleteIssue(ctx, issue.ID); err != nil {
				t.Errorf("cleanup issue %d: %v", issue.ID, err)
			}
		})
		return issue
	}

	parent := createIssue("parent write test", nil)
	child := createIssue("child parent write test", &parent.ID)

	got, err := cl.GetIssue(ctx, child.ID, "")
	if err != nil {
		t.Fatalf("get child after create: %v", err)
	}
	if got.Parent == nil || got.Parent.ID != parent.ID {
		t.Fatalf("child parent after create = %v, want %d", got.Parent, parent.ID)
	}

	newParent := createIssue("reparent target", nil)
	if err := cl.UpdateIssue(ctx, child.ID, IssueUpdateRequest{
		Issue: models.IssueUpdate{ParentIssueID: &newParent.ID},
	}); err != nil {
		t.Fatalf("update issue parent: %v", err)
	}

	got, err = cl.GetIssue(ctx, child.ID, "")
	if err != nil {
		t.Fatalf("get child after update: %v", err)
	}
	if got.Parent == nil || got.Parent.ID != newParent.ID {
		t.Fatalf("child parent after update = %v, want %d", got.Parent, newParent.ID)
	}
}
