package study

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProgressUsesLatestTopicRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	data := `{
		"algebra/topic-kernel-first": {
			"course_id": "algebra", "material_id": "topic-kernel-first", "lesson_title": "Old title",
			"read_seconds": 10, "attempts": 2, "correct": 1, "level": 1, "streak": 0,
			"updated_at": "2026-11-25T10:00:00Z", "review_at": "2026-11-27T10:00:00Z"
		},
		"algebra/topic-kernel-second": {
			"course_id": "algebra", "material_id": "topic-kernel-second", "lesson_title": "Current title",
			"read_seconds": 20, "attempts": 3, "correct": 2, "level": 2, "streak": 1,
			"updated_at": "2026-11-26T10:00:00Z", "review_at": "2026-11-29T10:00:00Z"
		}
	}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	review := updated.AddDate(0, 0, 1)
	for range 100 {
		got := store.Progress()
		if len(got) != 1 {
			t.Fatalf("got %d rows, want one topic summary", len(got))
		}
		item := got[0]
		if item.MaterialID != "topic-kernel" || item.Lesson != "Current title" || item.Level != 2 || item.Streak != 1 ||
			item.ReadSeconds != 30 || item.Attempts != 5 || item.Correct != 3 ||
			!item.UpdatedAt.Equal(updated) || !item.ReviewAt.Equal(review) {
			t.Fatalf("unexpected topic summary: %+v", item)
		}
	}
}
