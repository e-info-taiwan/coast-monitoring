package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"strings"
	"testing"
)

// Old observation round-trip fixtures now pass through the real review workflow.
func mergeAndConfirmFixture(t *testing.T, ctx context.Context, repo ReefDataRepository, id int) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := repo.db.Exec(ctx, `INSERT INTO event_submission(event_id,payload) SELECT id,submission_snapshot-'activity_code' FROM event WHERE id=$1 AND submission_snapshot IS NOT NULL AND NOT EXISTS(SELECT 1 FROM event_submission WHERE event_id=$1)`, id)
	must(err)
	review, err := repo.MergeReview(ctx, id)
	must(err)
	merger := policy.User{ID: uuid.New(), Role: policy.RoleAdmin, Status: policy.StatusActive}
	confirmer := merger
	confirmer.ID = uuid.New()
	for _, u := range []policy.User{merger, confirmer} {
		_, err = repo.db.Exec(ctx, `INSERT INTO users(id,email,name,role) VALUES($1,$2,'Review fixture','admin')`, u.ID, u.ID.String()+"@example.invalid")
		must(err)
	}
	if len(review.IdentityCandidates) > 0 {
		must(repo.ResolveEventIdentity(ctx, id, 0, review.Version, merger.ID.String()))
		review, err = repo.MergeReview(ctx, id)
		must(err)
	}
	resolutions := map[string]json.RawMessage{}
	for _, f := range review.Fields {
		if f.Conflict && !strings.HasSuffix(f.Path, "/recorders") {
			raw, _ := json.Marshal(f.Choices[0].Value)
			resolutions[f.Path] = raw
		}
	}
	must(repo.MergeEvent(ctx, id, service.EventMergeInput{Version: review.Version, Resolutions: resolutions}, merger))
	review, err = repo.MergeReview(ctx, id)
	must(err)
	must(repo.ConfirmEvent(ctx, id, review.Version, confirmer))
	must(repo.SetPublication(ctx, id, "published", merger.ID.String()))
}
