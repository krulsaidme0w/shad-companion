package study

import (
	"testing"
	"time"
)

func TestActivityCountsIndependentSolutionsAndKeepsYesterdayStreak(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 30, 0, 0, time.FixedZone("test", 3*60*60))
	recent := now.Add(-15 * time.Minute).UTC()
	yesterday := now.AddDate(0, 0, -1).UTC()
	twoDaysAgo := now.AddDate(0, 0, -2).UTC()
	base := []Assessment{{At: yesterday, Correct: true}, {At: twoDaysAgo, Correct: true}}
	store := Store{items: map[string]Progress{
		"first": {TopicAttempts: append(append([]Assessment{}, base...), Assessment{At: recent, Correct: true},
			Assessment{At: recent, Correct: true})},
		"second": {TopicAttempts: append(append([]Assessment{}, base...), Assessment{At: recent, Correct: true, Assisted: true},
			Assessment{At: recent}, Assessment{At: now.Add(time.Hour), Correct: true})},
		"third": {TopicAttempts: base},
	}}

	got := store.Activity(now)
	if got.Goal != 3 || got.Streak != 2 || len(got.Days) != 7 {
		t.Fatalf("unexpected activity: %+v", got)
	}
	if got.Days[4].Solved != 3 || got.Days[5].Solved != 3 ||
		got.Days[6] != (ActivityDay{Date: "2026-11-30", Solved: 1}) {
		t.Fatalf("unexpected activity days: %+v", got.Days)
	}
	if got := store.Activity(now.AddDate(0, 0, 1)); got.Streak != 0 {
		t.Fatalf("an incomplete day should end the streak: %+v", got)
	}
}
