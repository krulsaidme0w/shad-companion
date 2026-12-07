package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type studyTopic struct {
	ID                string                  `json:"id"`
	Title             string                  `json:"title"`
	LessonID          string                  `json:"lesson_id"`
	Theory            string                  `json:"theory"`
	Definition        string                  `json:"definition,omitempty"`
	Derivation        string                  `json:"derivation,omitempty"`
	Illustration      string                  `json:"illustration,omitempty"`
	IllustrationImage string                  `json:"illustration_image,omitempty"`
	TheoryWorksheet   string                  `json:"theory_worksheet,omitempty"`
	PracticeWorksheet string                  `json:"practice_worksheet,omitempty"`
	ApplicationID     string                  `json:"application_id,omitempty"`
	Example           string                  `json:"example,omitempty"`
	Intuition         string                  `json:"intuition,omitempty"`
	Notes             string                  `json:"notes"`
	Sources           []sessionReference      `json:"sources"`
	Tasks             []topicTask             `json:"tasks"`
	Solved            int                     `json:"solved"`
	Due               int                     `json:"due"`
	Total             int                     `json:"total"`
	ChallengeID       string                  `json:"challenge_id,omitempty"`
	PracticeID        string                  `json:"practice_id,omitempty"`
	Skills            []studydata.SkillSignal `json:"skills,omitempty"`
	BookPractice      bool                    `json:"book_practice,omitempty"`
	ExtraPractice     bool                    `json:"extra_practice,omitempty"`
	InkPractice       bool                    `json:"ink_practice,omitempty"`
	ExamEvidence      examEvidence            `json:"exam_evidence"`
	Requires          []string                `json:"requires,omitempty"`
	Reading           []studydata.Reading     `json:"reading,omitempty"`
	entryTask         string
}

type topicTask struct {
	ID           string                 `json:"id"`
	Prompt       string                 `json:"prompt"`
	Origin       string                 `json:"origin"`
	Label        string                 `json:"label,omitempty"`
	Skill        string                 `json:"skill"`
	Choices      []string               `json:"choices,omitempty"`
	Source       *sessionReference      `json:"source,omitempty"`
	Extra        bool                   `json:"extra,omitempty"`
	Exam         *examReference         `json:"exam,omitempty"`
	Draft        string                 `json:"draft,omitempty"`
	ReviewDraft  string                 `json:"review_draft,omitempty"`
	Solved       bool                   `json:"solved"`
	Due          bool                   `json:"due"`
	ReviewAt     time.Time              `json:"review_at,omitzero"`
	Attempts     []studydata.Assessment `json:"attempts,omitempty"`
	Hint         string                 `json:"hint,omitempty"`
	WorksheetKey string                 `json:"worksheet_key,omitempty"`
	quiz         *studydata.QuizQuestion
	rubric       string
}

type topicStep struct {
	TopicID string `json:"topic_id"`
	TaskID  string `json:"task_id,omitempty"`
	Title   string `json:"title"`
	Review  bool   `json:"review"`
	Mode    string `json:"mode"`
}

func topicID(text string) string {
	hash := sha256.Sum256([]byte(strings.ToLower(strings.Join(strings.Fields(text), " "))))
	return hex.EncodeToString(hash[:12])
}

func (t studyTopic) subject(course, title, task string) studydata.Subject {
	id := "topic-" + t.ID
	if task != "" {
		id += "-" + task
	}
	return studydata.Subject{CourseID: course, MaterialID: id, Course: title, Lesson: t.Title}
}

func noteTopic(note studydata.Note) string {
	if name := strings.TrimSpace(note.Topic); name != "" {
		return name
	}
	if manuallyPrepared(note) {
		return note.Title
	}
	if len(note.Quiz) > 0 && note.Quiz[0].Topic != "" {
		return note.Quiz[0].Topic
	}
	if len(note.Goals) > 0 {
		return note.Goals[0]
	}
	return ""
}

func (p *coursePlanner) topics(course string, plan studydata.CoursePlan, now time.Time) []studyTopic {
	topics := []studyTopic{}
	indices := map[string]int{}
	lessons := p.curriculum.lessonsFor(course, plan.Lessons, func(title string) bool {
		return p.hasTopicWork(course, topicID(title))
	})
	for _, lesson := range lessons {
		if lesson.Locked {
			continue
		}
		for _, note := range lesson.Notes {
			title := noteTopic(note)
			if title == "" {
				continue
			}
			id := topicID(title)
			index, exists := indices[id]
			if !exists {
				index = len(topics)
				indices[id] = index
				topics = append(topics, studyTopic{ID: id, Title: title, LessonID: lesson.ID,
					Tasks: []topicTask{}, Sources: []sessionReference{}})
			}
			topic := &topics[index]
			if topic.Theory == "" {
				topic.Theory = note.Theory
			}
			if topic.Definition == "" {
				topic.Definition = note.Definition
			}
			if topic.Derivation == "" {
				topic.Derivation = note.Derivation
			}
			if topic.Illustration == "" {
				topic.Illustration = note.Illustration
			}
			if topic.ApplicationID == "" {
				topic.ApplicationID = note.ApplicationID
			}
			if topic.Example == "" {
				topic.Example = note.Example
			}
			if topic.Intuition == "" {
				topic.Intuition = note.Intuition
			}
			if len(topic.Requires) == 0 {
				topic.Requires = note.Requires
			}
			if len(topic.Reading) == 0 {
				topic.Reading = note.Reading
			}
			var source *sessionReference
			if note.First > 0 && note.Last >= note.First && packetPDFRoute(course, lesson.ID, note.PDF) {
				ref := sessionReference{Page: studydata.Page{Title: note.Title, Route: note.PDF, Number: note.First}, Last: note.Last}
				source = &ref
				if len(topic.Sources) < 4 && !slices.Contains(topic.Sources, ref) {
					topic.Sources = append(topic.Sources, ref)
				}
			}
			if note.Challenge != nil && topic.entryTask == "" {
				topic.entryTask = topic.addQuestion(*note.Challenge, source)
			}
			for _, question := range note.Quiz {
				topic.addQuestion(question, source)
			}
			for _, text := range note.OriginalTasks {
				topic.addTask(topicTask{ID: topicID(text), Prompt: text, Origin: "course", Skill: title, Source: source})
			}
			skill := strings.TrimSpace(note.PracticeSkill)
			if skill == "" {
				skill = title
			}
			for _, text := range note.Tasks {
				topic.addTask(topicTask{ID: topicID(text), Prompt: text, Origin: "practice", Skill: skill, Source: source,
					rubric: note.PracticeRubrics[text]})
			}
		}
	}
	exams := p.curriculum.Exams
	var books []practiceBook
	if course != examArchiveID {
		books = p.practiceBooks()
	}
	for i := range topics {
		topic := &topics[i]
		topic.addPastExams(course, exams)
		work := p.study.store.Record(topic.subject(course, plan.Title, ""))
		topic.addBookProblems(work.BookProblems)
		topic.BookPractice = len(books) > 0 && (topic.Theory != "" || topic.Definition != "" || len(topic.Tasks) > 0)
		if topic.BookPractice {
			topic.addBookStarter(books)
		}
		topic.setApplication()
		topic.Total = len(topic.Tasks)
		topic.Notes = work.Notes
		problemNumber := 0
		for j := range topic.Tasks {
			task := &topic.Tasks[j]
			if task.Origin != "quiz" {
				problemNumber++
				task.Label = task.problemLabel(problemNumber)
			}
			record := p.study.store.Record(topic.subject(course, plan.Title, task.ID))
			task.Solved = record.Last != nil && record.Last.Correct
			task.Due = !record.ReviewAt.IsZero() && !record.ReviewAt.After(now)
			task.ReviewAt = record.ReviewAt
			task.Draft, task.ReviewDraft, task.Attempts = record.Draft, record.ReviewDraft, record.TopicAttempts
			task.Hint = record.PendingHint
			task.WorksheetKey = topicID(course + "/" + topic.ID + "/" + task.ID)
			if p.worksheetEpoch != "" {
				task.WorksheetKey = topicID(task.WorksheetKey + "/" + p.worksheetEpoch)
			}
			if task.Solved {
				topic.Solved++
			}
			if task.Due {
				task.WorksheetKey = topicID(task.WorksheetKey + "/review/" + task.ReviewAt.UTC().Format(time.RFC3339Nano))
				topic.Due++
			}
		}
		topic.prepareLearning(work.SkippedChallenge)
		if topic.Intuition == "" {
			for _, task := range topic.Tasks {
				if task.quiz != nil && task.ID != topic.entryTask {
					topic.Intuition = task.Prompt
					break
				}
			}
		}
	}
	return topics
}

func (t topicTask) problemLabel(number int) string {
	if t.Exam != nil {
		paper := strings.TrimSpace(fmt.Sprintf("%d %s", t.Exam.Year, t.Exam.Variant))
		return fmt.Sprintf("%s · Problem %d", paper, t.Exam.Number)
	}
	if t.Origin == "course" {
		return fmt.Sprintf("Course · Problem %d", number)
	}
	if t.Extra {
		return "Extra Practice"
	}
	return fmt.Sprintf("Practice · Problem %d", number)
}

func (t *studyTopic) setApplication() {
	if slices.ContainsFunc(t.Tasks, func(task topicTask) bool {
		return task.ID == t.ApplicationID && task.Origin != "quiz"
	}) {
		return
	}
	t.ApplicationID = ""
	for _, origin := range []string{"exam", "course", "practice"} {
		for _, task := range t.Tasks {
			if task.Origin == origin {
				t.ApplicationID = task.ID
				return
			}
		}
	}
}

func (t *studyTopic) addQuestion(question studydata.QuizQuestion, source *sessionReference) string {
	if len(question.Choices) < 2 || question.CorrectChoice < 0 || question.CorrectChoice >= len(question.Choices) ||
		strings.TrimSpace(question.Prompt) == "" {
		return ""
	}
	skill := strings.TrimSpace(question.Topic)
	if skill == "" {
		skill = t.Title
	}
	id := topicID(question.ID + question.Prompt)
	t.addTask(topicTask{ID: id, Prompt: question.Prompt, Origin: "quiz", Skill: skill,
		Choices: question.Choices, Source: source, quiz: &question})
	return id
}

func (t *studyTopic) prepareLearning(skipped string) {
	t.ExamEvidence = examEvidence{}
	t.ChallengeID = ""
	t.PracticeID = ""
	if t.entryTask == "" {
		for _, task := range t.Tasks {
			if task.quiz != nil {
				t.entryTask = task.ID
				break
			}
		}
	}
	evidence := make([]studydata.SkillEvidence, 0, len(t.Tasks))
	hasAttempts := false
	for _, task := range t.Tasks {
		evidence = append(evidence, studydata.SkillEvidence{Skill: task.Skill, Attempts: task.Attempts})
		if task.Exam != nil {
			t.ExamEvidence.add(task.Attempts)
		}
		hasAttempts = hasAttempts || len(task.Attempts) > 0
		if task.ID == t.entryTask && len(task.Attempts) == 0 && skipped != task.ID {
			t.ChallengeID = task.ID
		}
	}
	if hasAttempts {
		t.ChallengeID = ""
	}
	t.Skills = studydata.Diagnose(evidence)
	for _, signal := range t.Skills {
		if signal.State != "focus" {
			continue
		}
		for _, task := range t.Tasks {
			if len(task.Attempts) == 0 && topicID(task.Skill) == topicID(signal.Skill) {
				t.PracticeID = task.ID
				return
			}
		}
	}
	for _, task := range t.Tasks {
		if len(task.Attempts) == 0 {
			t.PracticeID = task.ID
			return
		}
	}
}

func (t *studyTopic) addTask(task topicTask) {
	if strings.TrimSpace(task.Prompt) == "" {
		return
	}
	index := slices.IndexFunc(t.Tasks, func(existing topicTask) bool { return existing.ID == task.ID })
	if index == -1 {
		t.Tasks = append(t.Tasks, task)
	} else if task.Origin == "course" {
		t.Tasks[index] = task
	}
}

func dueTopics(topics []studyTopic) (*topicStep, time.Time, int) {
	var review *topicStep
	var earliest time.Time
	count := 0
	for _, topic := range topics {
		for _, task := range topic.Tasks {
			if !task.Due {
				continue
			}
			count++
			if review == nil || task.ReviewAt.Before(earliest) {
				review = &topicStep{TopicID: topic.ID, TaskID: task.ID, Title: topic.Title, Review: true, Mode: "review"}
				earliest = task.ReviewAt
			}
		}
	}
	return review, earliest, count
}

func nextStudyTopic(topics []studyTopic) *topicStep {
	for _, topic := range topics {
		if topic.ChallengeID != "" {
			return &topicStep{TopicID: topic.ID, TaskID: topic.ChallengeID, Title: topic.Title, Mode: "challenge"}
		}
		if topic.PracticeID != "" {
			return &topicStep{TopicID: topic.ID, Title: topic.Title, Mode: "study"}
		}
	}
	return nil
}

func (p *coursePlanner) loadTopics(w http.ResponseWriter, r *http.Request) (studydata.CoursePlan, []studyTopic, bool) {
	course := r.PathValue("course")
	if !studyID.MatchString(course) {
		writeError(w, 400, "Invalid course.")
		return studydata.CoursePlan{}, nil, false
	}
	plan, err := p.readPlan(course)
	if err != nil {
		writeError(w, 500, "Could not open the course topics.")
		return plan, nil, false
	}
	return plan, p.topics(course, plan, time.Now()), true
}
