package study

import "time"

const dailyGoal = 3

type ActivityDay struct {
	Date   string `json:"date"`
	Solved int    `json:"solved"`
}

type StudyActivity struct {
	Goal   int           `json:"goal"`
	Streak int           `json:"streak"`
	Days   []ActivityDay `json:"days"`
}

// Activity counts different topic problems solved independently on each day.
func (s *Store) Activity(now time.Time) StudyActivity {
	s.mu.Lock()
	defer s.mu.Unlock()

	counts := make(map[string]int)
	for _, item := range s.items {
		seen := make(map[string]bool)
		for _, attempt := range item.TopicAttempts {
			if !attempt.Correct || attempt.Assisted || attempt.At.IsZero() || attempt.At.After(now) {
				continue
			}
			day := attempt.At.In(now.Location()).Format(time.DateOnly)
			if !seen[day] {
				counts[day]++
				seen[day] = true
			}
		}
	}

	result := StudyActivity{Goal: dailyGoal, Days: make([]ActivityDay, 0, 7)}
	for ago := 6; ago >= 0; ago-- {
		day := now.AddDate(0, 0, -ago).Format(time.DateOnly)
		result.Days = append(result.Days, ActivityDay{Date: day, Solved: counts[day]})
	}
	day := now
	if counts[day.Format(time.DateOnly)] < dailyGoal {
		day = day.AddDate(0, 0, -1)
	}
	for counts[day.Format(time.DateOnly)] >= dailyGoal {
		result.Streak++
		day = day.AddDate(0, 0, -1)
	}
	return result
}
