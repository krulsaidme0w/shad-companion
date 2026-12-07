package study

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"
)

type CoursePlan struct {
	Title   string       `json:"title"`
	Lessons []LessonPlan `json:"lessons"`
	Error   string       `json:"error,omitempty"`
}

type LessonPlan struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Section string   `json:"section"`
	Locked  bool     `json:"locked"`
	Done    bool     `json:"done"`
	Notes   []Note   `json:"notes,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
}

type Note struct {
	Title           string            `json:"title"`
	Topic           string            `json:"topic,omitempty"`
	Example         string            `json:"example,omitempty"`
	Intuition       string            `json:"intuition,omitempty"`
	PDF             string            `json:"pdf,omitempty"`
	First           int               `json:"first_page,omitempty"`
	Last            int               `json:"last_page,omitempty"`
	Chunk           int               `json:"chunk,omitempty"`
	SourceDigest    string            `json:"source_digest,omitempty"`
	Goals           []string          `json:"goals"`
	Tasks           []string          `json:"tasks,omitempty"`
	PracticeRubrics map[string]string `json:"practice_rubrics,omitempty"`
	OriginalTasks   []string          `json:"original_tasks,omitempty"`
	Theory          string            `json:"theory,omitempty"`
	Definition      string            `json:"definition,omitempty"`
	Derivation      string            `json:"derivation,omitempty"`
	Illustration    string            `json:"illustration,omitempty"`
	ApplicationID   string            `json:"application_id,omitempty"`
	Excerpt         string            `json:"excerpt,omitempty"`
	Quiz            []QuizQuestion    `json:"quiz,omitempty"`
	Challenge       *QuizQuestion     `json:"challenge,omitempty"`
	PracticeSkill   string            `json:"practice_skill,omitempty"`
	Requires        []string          `json:"requires,omitempty"`
	Reading         []Reading         `json:"reading,omitempty"`
	LegacyTopics    []string          `json:"legacy_topics,omitempty"`
}

type Reading struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type QuizQuestion struct {
	ID            string   `json:"id"`
	Prompt        string   `json:"prompt"`
	Choices       []string `json:"choices"`
	CorrectChoice int      `json:"correct_choice"`
	Feedback      string   `json:"feedback"`
	Topic         string   `json:"topic"`
}

type PlanStep struct {
	LessonID string `json:"lesson_id"`
	Title    string `json:"title"`
	Review   bool   `json:"review"`
}

func ReadPlan(path string) (CoursePlan, error) {
	var plan CoursePlan
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return plan, nil
	}
	if err != nil {
		return plan, err
	}
	return plan, json.Unmarshal(data, &plan)
}

func (p CoursePlan) Save(path string) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

func (p CoursePlan) Lesson(id string) LessonPlan {
	for _, item := range p.Lessons {
		if item.ID == id {
			return item
		}
	}
	return LessonPlan{}
}

func (l LessonPlan) Goals() []string {
	var goals []string
	for _, note := range l.Notes {
		for _, goal := range note.Goals {
			if !slices.Contains(goals, goal) {
				goals = append(goals, goal)
			}
		}
	}
	return goals
}

func (p CoursePlan) Next(course string, store *Store, now time.Time) *PlanStep {
	var newLesson, practice *PlanStep
	var nextReview time.Time
	for _, lesson := range p.Lessons {
		if lesson.Locked || !lesson.Done || len(lesson.Notes) == 0 {
			continue
		}
		record := store.Record(Subject{CourseID: course, MaterialID: lesson.ID})
		step := PlanStep{LessonID: lesson.ID, Title: lesson.Title}
		if record.Attempts == 0 {
			if newLesson == nil {
				newLesson = &step
			}
			continue
		}
		step.Review = true
		if !record.ReviewAt.After(now) {
			return &step
		}
		if record.Level < 5 && (practice == nil || record.ReviewAt.Before(nextReview)) {
			practice, nextReview = &step, record.ReviewAt
		}
	}
	if newLesson != nil {
		return newLesson
	}
	return practice
}

type TextChunk struct {
	First, Last int
	Text        string
}

// SplitSource keeps page numbers even when a long page spans multiple requests.
func SplitSource(pages []string) []TextChunk {
	const limit = 12000
	var chunks []TextChunk
	var body strings.Builder
	first, last, count := 0, 0, 0
	flush := func() {
		if count > 0 {
			chunks = append(chunks, TextChunk{first, last, body.String()})
			body.Reset()
			count = 0
		}
	}
	for i, page := range pages {
		runes := []rune(strings.TrimSpace(page))
		number := i + 1
		for len(runes) > 0 {
			if count > 0 && count+len(runes)+2 > limit {
				flush()
			}
			if count == 0 {
				first = number
			} else {
				body.WriteString("\n\n")
				count += 2
			}
			last = number
			n := min(len(runes), limit-count)
			body.WriteString(string(runes[:n]))
			count += n
			runes = runes[n:]
		}
	}
	flush()
	return chunks
}
