package study

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Subject struct {
	CourseID   string `json:"course_id"`
	MaterialID string `json:"material_id"`
	Course     string `json:"course_title"`
	Lesson     string `json:"lesson_title"`
}

type Exercise struct {
	ID     string `json:"id"`
	Task   string `json:"task"`
	Rubric string `json:"rubric"`
}

type Assessment struct {
	ExerciseID       string           `json:"exercise_id"`
	Correct          bool             `json:"correct"`
	Feedback         string           `json:"feedback"`
	Answer           string           `json:"answer,omitempty"`
	At               time.Time        `json:"at,omitzero"`
	Assisted         bool             `json:"assisted,omitempty"`
	Phase            string           `json:"phase,omitempty"`
	WorksheetKey     string           `json:"worksheet_key,omitempty"`
	WorksheetPage    int              `json:"worksheet_page,omitempty"`
	WorksheetAnchor  *WorksheetAnchor `json:"worksheet_anchor,omitempty"`
	ConfirmationHash string           `json:"confirmation_hash,omitempty"`
	NextReviewAt     time.Time        `json:"next_review_at,omitzero"`
	ReviewAt         time.Time        `json:"-"`
	ExpectedAttempts int              `json:"-"`
}

type nativeFeedbackRound struct {
	Phase    string    `json:"phase"`
	ReviewAt time.Time `json:"review_at,omitzero"`
}

type WorksheetComment struct {
	Worksheet string           `json:"worksheet"`
	Page      int              `json:"page"`
	Text      string           `json:"text"`
	Anchor    *WorksheetAnchor `json:"anchor,omitempty"`
	At        time.Time        `json:"at,omitzero"`
	Hint      bool             `json:"hint,omitempty"`
}

// WorksheetAnchor is a point in the native page scene, independent of zoom.
type WorksheetAnchor struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
}

type Progress struct {
	Subject
	ReadSeconds           int64                `json:"read_seconds"`
	PDFSeconds            int64                `json:"pdf_seconds"`
	PracticeSeconds       int64                `json:"practice_seconds"`
	Level                 int                  `json:"level"`
	Attempts              int                  `json:"attempts"`
	Correct               int                  `json:"correct"`
	Streak                int                  `json:"streak"`
	ReviewAt              time.Time            `json:"review_at"`
	UpdatedAt             time.Time            `json:"updated_at"`
	Exercise              *Exercise            `json:"exercise,omitempty"`
	Last                  *Assessment          `json:"last,omitempty"`
	LastTask              string               `json:"last_task,omitempty"`
	WeakArea              string               `json:"weak_area,omitempty"`
	Notes                 string               `json:"notes,omitempty"`
	Draft                 string               `json:"draft,omitempty"`
	ReviewDraft           string               `json:"review_draft,omitempty"`
	TopicAttempts         []Assessment         `json:"topic_attempts,omitempty"`
	PendingHint           string               `json:"pending_hint,omitempty"`
	PendingNativeFeedback *nativeFeedbackRound `json:"pending_native_feedback_round,omitempty"`
	WorksheetComments     []WorksheetComment   `json:"worksheet_comments,omitempty"`
	RecentWorksheetHints  []WorksheetComment   `json:"recent_worksheet_hints,omitempty"`
	SkippedChallenge      string               `json:"skipped_challenge,omitempty"`
	BookProblems          []BookProblem        `json:"book_problems,omitempty"`
	TheoryTurns           []TheoryTurn         `json:"theory_turns,omitempty"`
}

type Store struct {
	path  string
	mu    sync.Mutex
	items map[string]Progress
}

var ErrChallengeComplete = errors.New("входной челлендж уже пройден")
var ErrHintExpired = errors.New("учебный шаг изменился")
var ErrLearningPhaseChanged = errors.New("этап задачи изменился")

func Open(path string) (*Store, error) {
	store := &Store{path: path, items: map[string]Progress{}}
	if path == "" {
		return store, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &store.items); err != nil {
		return nil, err
	}
	if store.items == nil {
		store.items = map[string]Progress{}
	}
	return store, nil
}

func key(s Subject) string { return s.CourseID + "/" + s.MaterialID }

func (s *Store) Record(subject Subject) Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.items[key(subject)]
}

func (s *Store) Records() []Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]Progress, 0, len(s.items))
	for _, item := range s.items {
		records = append(records, item)
	}
	return records
}

func (s *Store) HasTopicActivity(course, topic string) bool {
	id := course + "/topic-" + topic
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.items {
		if key == id || strings.HasPrefix(key, id+"-") {
			return true
		}
	}
	return false
}

func (s *Store) LessonWeakArea(courseID, lessonID string) string {
	return s.Record(Subject{CourseID: courseID, MaterialID: lessonID}).WeakArea
}

func (s *Store) RememberWeakArea(subject Subject, topic string) error {
	_, err := s.update(subject, func(p *Progress) error {
		p.WeakArea = topic
		return nil
	})
	return err
}

func (s *Store) Progress() []Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	summary := make(map[string]Progress, len(s.items))
	for _, item := range s.items {
		id := item.CourseID + "/" + summaryMaterialID(item.MaterialID)
		if old, exists := summary[id]; exists {
			if old.UpdatedAt.After(item.UpdatedAt) ||
				(old.UpdatedAt.Equal(item.UpdatedAt) && old.MaterialID < item.MaterialID) {
				item, old = old, item
			}
			item.ReadSeconds += old.ReadSeconds
			item.PDFSeconds += old.PDFSeconds
			item.PracticeSeconds += old.PracticeSeconds
			item.Attempts += old.Attempts
			item.Correct += old.Correct
			if !old.ReviewAt.IsZero() && (item.ReviewAt.IsZero() || old.ReviewAt.Before(item.ReviewAt)) {
				item.ReviewAt = old.ReviewAt
			}
		}
		summary[id] = item
	}
	list := make([]Progress, 0, len(summary))
	for _, item := range summary {
		item.MaterialID = summaryMaterialID(item.MaterialID)
		item.Exercise, item.Last = nil, nil
		item.LastTask = ""
		item.Notes, item.Draft, item.ReviewDraft, item.TopicAttempts = "", "", "", nil
		item.PendingHint, item.SkippedChallenge = "", ""
		item.PendingNativeFeedback = nil
		item.WorksheetComments = nil
		item.RecentWorksheetHints = nil
		item.BookProblems = nil
		item.TheoryTurns = nil
		list = append(list, item)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].UpdatedAt.Equal(list[j].UpdatedAt) {
			return key(list[i].Subject) < key(list[j].Subject)
		}
		return list[i].UpdatedAt.After(list[j].UpdatedAt)
	})
	return list
}

func summaryMaterialID(materialID string) string {
	if id, ok := strings.CutPrefix(materialID, "topic-"); ok {
		topic, _, _ := strings.Cut(id, "-")
		return "topic-" + topic
	}
	return materialID
}

func (s *Store) AddTime(subject Subject, mode string, seconds int64) error {
	_, err := s.update(subject, func(p *Progress) error {
		switch mode {
		case "lesson":
			p.ReadSeconds += seconds
		case "pdf":
			p.PDFSeconds += seconds
		case "practice":
			p.PracticeSeconds += seconds
		default:
			return errors.New("unknown study activity")
		}
		return nil
	})
	return err
}

func (s *Store) SetExercise(subject Subject, exercise Exercise) (Progress, error) {
	return s.update(subject, func(p *Progress) error {
		if p.Exercise == nil {
			p.Exercise = &exercise
		}
		return nil
	})
}

func (s *Store) Assess(subject Subject, assessment Assessment, now time.Time) (Progress, error) {
	return s.update(subject, func(p *Progress) error {
		if p.Last != nil && p.Last.ExerciseID == assessment.ExerciseID {
			return nil
		}
		if p.Exercise == nil || p.Exercise.ID != assessment.ExerciseID {
			return errors.New("exercise is not active")
		}
		p.LastTask = p.Exercise.Task
		p.Exercise = nil
		recordAssessment(p, assessment, now)
		return nil
	})
}

func recordAssessment(p *Progress, assessment Assessment, now time.Time) {
	p.Last = &assessment
	p.Attempts++
	if assessment.Correct {
		p.Correct++
	}
	if assessment.Correct && !assessment.Assisted {
		p.Streak++
		if p.Streak >= 2 && p.Level < 5 {
			p.Level++
			p.Streak = 0
		}
		days := []int{1, 1, 2, 3, 7, 14}
		p.ReviewAt = now.AddDate(0, 0, days[p.Level])
	} else {
		if !assessment.Correct && !p.ReviewAt.IsZero() && !p.ReviewAt.After(now) && p.Level > 0 {
			p.Level--
		}
		p.Streak = 0
		p.ReviewAt = now.AddDate(0, 0, 1)
	}
}

func (s *Store) SaveNotes(subject Subject, text string) error {
	_, err := s.update(subject, func(p *Progress) error {
		p.Notes = text
		return nil
	})
	return err
}

func (s *Store) SaveDraft(subject Subject, text string) error {
	_, err := s.update(subject, func(p *Progress) error {
		p.Draft = text
		return nil
	})
	return err
}

func (s *Store) SaveReviewDraft(subject Subject, text string, scheduled, now time.Time) error {
	_, err := s.update(subject, func(p *Progress) error {
		if p.ReviewAt.IsZero() || p.ReviewAt.After(now) || !p.ReviewAt.Equal(scheduled) {
			return ErrLearningPhaseChanged
		}
		p.ReviewDraft = text
		return nil
	})
	return err
}

func (s *Store) SaveNativeFeedback(subject Subject, attempts int, reviewAt time.Time, phase string, now time.Time, comments ...WorksheetComment) error {
	_, err := s.update(subject, func(p *Progress) error {
		if len(p.TopicAttempts) != attempts {
			return ErrHintExpired
		}
		currentPhase := "practice"
		if !p.ReviewAt.IsZero() && !p.ReviewAt.After(now) {
			currentPhase = "review"
		}
		if phase != currentPhase || !p.ReviewAt.Equal(reviewAt) {
			return ErrLearningPhaseChanged
		}
		p.PendingNativeFeedback = &nativeFeedbackRound{Phase: phase, ReviewAt: reviewAt}
		for _, comment := range comments {
			comment.At = now
			previous := slices.DeleteFunc(slices.Clone(p.WorksheetComments), func(item WorksheetComment) bool {
				return item.Worksheet == comment.Worksheet && item.Page == comment.Page
			})
			p.WorksheetComments = append(previous, comment)
			if comment.Hint {
				const historySize = 3
				recent := p.RecentWorksheetHints
				recent = slices.DeleteFunc(slices.Clone(recent), func(earlier WorksheetComment) bool {
					return earlier.Worksheet == comment.Worksheet && earlier.Page == comment.Page && earlier.Text == comment.Text
				})
				p.RecentWorksheetHints = append(recent[max(0, len(recent)-historySize+1):], comment)
			}
		}
		return nil
	})
	return err
}

func (s *Store) SavePracticeHint(subject Subject, attempts int, previousDraft, draft, hint string, now time.Time) (string, error) {
	_, err := s.update(subject, func(p *Progress) error {
		if len(p.TopicAttempts) != attempts || (p.Draft != previousDraft && p.Draft != draft) ||
			(!p.ReviewAt.IsZero() && !p.ReviewAt.After(now)) {
			return ErrHintExpired
		}
		if p.PendingHint == "" {
			p.PendingHint = hint
		}
		hint = p.PendingHint
		p.Draft = draft
		return nil
	})
	return hint, err
}

func (s *Store) SkipChallenge(subject Subject, task string) error {
	_, err := s.update(subject, func(p *Progress) error {
		if p.SkippedChallenge == task {
			return nil
		}
		if s.topicHasAttempts(key(subject)) {
			return ErrChallengeComplete
		}
		p.SkippedChallenge = task
		return nil
	})
	return err
}

// topicHasAttempts runs while update holds s.mu.
func (s *Store) topicHasAttempts(topicKey string) bool {
	for id, progress := range s.items {
		if strings.HasPrefix(id, topicKey+"-") && len(progress.TopicAttempts) > 0 {
			return true
		}
	}
	return false
}

func (s *Store) AssessTopic(subject Subject, assessment Assessment, now time.Time) (Assessment, error) {
	_, err := s.update(subject, func(p *Progress) error {
		for _, previous := range p.TopicAttempts {
			if previous.ExerciseID == assessment.ExerciseID {
				assessment = previous
				return nil
			}
		}
		if assessment.WorksheetKey != "" && !p.ReviewAt.Equal(assessment.ReviewAt) {
			return ErrLearningPhaseChanged
		}
		if assessment.ConfirmationHash != "" && len(p.TopicAttempts) != assessment.ExpectedAttempts {
			return ErrLearningPhaseChanged
		}
		if assessment.Phase == "challenge" {
			topicID, taskID, _ := strings.Cut(strings.TrimPrefix(subject.MaterialID, "topic-"), "-")
			topicKey := subject.CourseID + "/topic-" + topicID
			if (taskID != "" && s.items[topicKey].SkippedChallenge == taskID) || s.topicHasAttempts(topicKey) {
				return ErrChallengeComplete
			}
		}
		due := !p.ReviewAt.IsZero() && !p.ReviewAt.After(now)
		if assessment.Phase == "" {
			assessment.Phase = "practice"
			if due {
				assessment.Phase = "review"
			}
		}
		if (assessment.Phase == "review" && !due) || (assessment.Phase == "practice" && due) {
			return ErrLearningPhaseChanged
		}
		assessment.At = now
		feedback := p.PendingNativeFeedback
		feedbackPhase := assessment.Phase
		if feedbackPhase == "challenge" {
			feedbackPhase = "practice"
		}
		nativeAssistance := feedback != nil && feedback.Phase == feedbackPhase && feedback.ReviewAt.Equal(p.ReviewAt)
		assessment.Assisted = nativeAssistance || (assessment.Assisted && assessment.Phase == "practice" && p.PendingHint != "")
		p.PendingNativeFeedback = nil
		p.PendingHint = ""
		if assessment.Phase == "review" {
			p.ReviewDraft = ""
		}
		earlyRetry := assessment.Phase == "practice" && len(p.TopicAttempts) > 0
		level, streak, reviewAt := p.Level, p.Streak, p.ReviewAt
		recordAssessment(p, assessment, now)
		if earlyRetry {
			p.Level, p.Streak, p.ReviewAt = level, streak, reviewAt
		}
		if assessment.WorksheetKey != "" {
			assessment.NextReviewAt = p.ReviewAt
			p.Last = &assessment
		}
		p.TopicAttempts = append(append([]Assessment(nil), p.TopicAttempts...), assessment)
		return nil
	})
	return assessment, err
}

func (s *Store) update(subject Subject, change func(*Progress) error) (Progress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := key(subject)
	old, existed := s.items[id]
	current := old
	current.Subject = subject
	current.UpdatedAt = time.Now()
	if err := change(&current); err != nil {
		return Progress{}, err
	}
	s.items[id] = current
	if err := s.save(); err != nil {
		if existed {
			s.items[id] = old
		} else {
			delete(s.items, id)
		}
		return Progress{}, err
	}
	return current, nil
}

func (s *Store) save() error {
	if s.path == "" {
		return nil
	}
	data, err := json.Marshal(s.items)
	if err != nil {
		return err
	}
	return writeAtomic(s.path, data)
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".study-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
