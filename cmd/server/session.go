package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

const sessionQuizLimit = 4

type lessonSession struct {
	lesson     catalog.Lesson
	subject    studydata.Subject
	theory     string
	references []sessionReference
	questions  []studydata.QuizQuestion
	tasks      []string
}

type sessionReference struct {
	studydata.Page
	Last int `json:"last_page,omitempty"`
}

type sessionHomework struct {
	ID    string             `json:"id"`
	Text  string             `json:"text,omitempty"`
	Files []sessionReference `json:"files"`
}

var (
	sessionLectureNumber  = regexp.MustCompile(`(?i)^(?:лекция|занятие)\s*№?\s*([0-9]+)\b`)
	sessionHomeworkNumber = regexp.MustCompile(`(?i)^(?:домашнее задание|дз|домашка)\s*№?\s*([0-9]+)\b`)
)

type publicQuizQuestion struct {
	ID      string   `json:"id"`
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices"`
}

func (p *coursePlanner) session(w http.ResponseWriter, r *http.Request) {
	session, ok := p.loadSession(w, r)
	if !ok {
		return
	}
	quiz := make([]publicQuizQuestion, 0, len(session.questions))
	for _, question := range session.questions {
		quiz = append(quiz, publicQuizQuestion{question.ID, question.Prompt, question.Choices})
	}
	writeJSON(w, 200, struct {
		Title      string               `json:"title"`
		Theory     string               `json:"theory"`
		References []sessionReference   `json:"references"`
		Quiz       []publicQuizQuestion `json:"quiz"`
		Tasks      []string             `json:"tasks,omitempty"`
		WeakArea   string               `json:"weak_area,omitempty"`
		Homework   *sessionHomework     `json:"homework,omitempty"`
	}{session.subject.Lesson, session.theory, session.references, quiz, session.tasks,
		p.study.store.LessonWeakArea(session.subject.CourseID, session.subject.MaterialID),
		p.originalHomework(r, session)})
}

func (p *coursePlanner) originalHomework(r *http.Request, session lessonSession) *sessionHomework {
	courseID, lessonID := session.subject.CourseID, session.subject.MaterialID
	lesson := session.lesson
	files := sessionFiles(courseID, lessonID, lesson.Attachments, "homework")
	if lesson.Homework != "" || len(files) > 0 {
		return &sessionHomework{lessonID, lesson.Homework, files}
	}
	if sessionHomeworkNumber.MatchString(lesson.Title) || strings.EqualFold(lesson.Title, "Условие") {
		files = sessionFiles(courseID, lessonID, lesson.Attachments, "")
		if lesson.Text != "" || len(files) > 0 {
			return &sessionHomework{lessonID, lesson.Text, files}
		}
	}
	number := sessionLectureNumber.FindStringSubmatch(lesson.Title)
	if number == nil {
		return nil
	}
	course, err := p.source.Course(r.Context(), courseID)
	if err != nil {
		return nil
	}
	for _, material := range course.Materials {
		match := sessionHomeworkNumber.FindStringSubmatch(material.Title)
		if material.Locked || material.URL == "" || match == nil || match[1] != number[1] {
			continue
		}
		homework, err := p.source.Lesson(r.Context(), courseID, material.ID)
		if err != nil {
			return nil
		}
		resolveCachedSupplements(p.study.finder, homework.Attachments)
		text := homework.Homework
		if text == "" {
			text = homework.Text
		}
		files := sessionFiles(courseID, material.ID, homework.Attachments, "")
		if text != "" || len(files) > 0 {
			return &sessionHomework{material.ID, text, files}
		}
	}
	return nil
}

func sessionFiles(courseID, lessonID string, attachments []catalog.Attachment, section string) []sessionReference {
	files := []sessionReference{}
	for _, attachment := range attachments {
		if (section == "" || section == attachment.Section) && packetPDFRoute(courseID, lessonID, attachment.PDF) {
			files = append(files, sessionReference{Page: studydata.Page{Title: attachment.Title, Route: attachment.PDF, Number: 1}})
		}
	}
	return files
}

func (p *coursePlanner) checkQuiz(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, 415, "Send the data as JSON.")
		return
	}
	var input struct {
		ID     string `json:"id"`
		Choice *int   `json:"choice"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF ||
		!studyID.MatchString(input.ID) || input.Choice == nil || *input.Choice < 0 {
		writeError(w, 400, "Invalid quiz answer.")
		return
	}
	session, ok := p.loadSession(w, r)
	if !ok {
		return
	}
	for _, question := range session.questions {
		if question.ID != input.ID {
			continue
		}
		if *input.Choice >= len(question.Choices) {
			writeError(w, 400, "Invalid answer choice.")
			return
		}
		correct := *input.Choice == question.CorrectChoice
		weakArea := ""
		if !correct {
			weakArea = question.Topic
			if err := p.study.store.RememberWeakArea(session.subject, weakArea); err != nil {
				writeError(w, 500, "Could not save the quiz result.")
				return
			}
		}
		writeJSON(w, 200, struct {
			Correct       bool   `json:"correct"`
			CorrectChoice int    `json:"correct_choice"`
			Feedback      string `json:"feedback"`
			WeakArea      string `json:"weak_area,omitempty"`
		}{correct, question.CorrectChoice, question.Feedback, weakArea})
		return
	}
	writeError(w, 404, "This quiz question is unavailable.")
}

func (p *coursePlanner) loadSession(w http.ResponseWriter, r *http.Request) (lessonSession, bool) {
	courseID, lessonID := r.PathValue("course"), r.PathValue("lesson")
	if !studyID.MatchString(courseID) || !studyID.MatchString(lessonID) {
		writeError(w, 400, "Invalid course or lesson.")
		return lessonSession{}, false
	}
	if !p.source.Configured() {
		writeError(w, 503, "No external lesson source is configured.")
		return lessonSession{}, false
	}
	lesson, err := p.source.Lesson(r.Context(), courseID, lessonID)
	if err != nil {
		writeError(w, 502, err.Error())
		return lessonSession{}, false
	}
	resolveCachedSupplements(p.study.finder, lesson.Attachments)
	plan, err := studydata.ReadPlan(filepath.Join(p.directory, courseID+".json"))
	if err != nil {
		plan = studydata.CoursePlan{}
	}
	entry := plan.Lesson(lessonID)
	session := lessonSession{
		lesson:     lesson,
		subject:    studydata.Subject{CourseID: courseID, MaterialID: lessonID, Course: plan.Title, Lesson: lesson.Title},
		references: []sessionReference{},
	}
	if session.subject.Course == "" {
		session.subject.Course = courseID
	}
	if session.subject.Lesson == "" {
		session.subject.Lesson = entry.Title
	}

	attachments := make(map[string]string)
	for _, attachment := range lesson.Attachments {
		if attachment.Section != "homework" && packetPDFRoute(courseID, lessonID, attachment.PDF) {
			attachments[attachment.PDF] = attachment.Title
		}
	}
	seenReferences := make(map[sessionReference]bool)
	seenQuestions := make(map[string]bool)
	var summaries []string
	for _, note := range entry.Notes {
		if note.PDF != "" {
			title, trusted := attachments[note.PDF]
			if !trusted || note.First < 1 || note.Last < note.First {
				continue
			}
			page := sessionReference{Page: studydata.Page{Title: title, Route: note.PDF, Number: note.First}}
			if note.Last > note.First {
				page.Last = note.Last
			}
			if len(session.references) < 4 && !seenReferences[page] {
				seenReferences[page] = true
				page.Snippet = note.Excerpt
				session.references = append(session.references, page)
			}
		}
		if note.Theory != "" && len(summaries) < 4 && !slices.Contains(summaries, note.Theory) {
			summaries = append(summaries, note.Theory)
		}
		for _, task := range note.Tasks {
			if len(session.tasks) == 2 {
				break
			}
			if task != "" && !slices.Contains(session.tasks, task) {
				session.tasks = append(session.tasks, task)
			}
		}
		for _, question := range note.Quiz {
			if len(session.questions) == sessionQuizLimit {
				break
			}
			if !seenQuestions[question.ID] {
				seenQuestions[question.ID] = true
				session.questions = append(session.questions, question)
			}
		}
	}
	session.theory = strings.Join(summaries, "\n\n")
	if session.theory == "" {
		session.theory = firstRunes(strings.TrimSpace(lesson.Text), 2600)
	}
	if len(session.references) == 0 {
		for _, attachment := range lesson.Attachments {
			if title, ok := attachments[attachment.PDF]; ok {
				session.references = append(session.references, sessionReference{Page: studydata.Page{
					Title: title, Route: attachment.PDF, Number: 1,
				}})
				if len(session.references) == 2 {
					break
				}
			}
		}
	}
	return session, true
}

func parseQuiz(data json.RawMessage) []studydata.QuizQuestion {
	var drafts []json.RawMessage
	if json.Unmarshal(data, &drafts) != nil {
		return nil
	}
	var questions []studydata.QuizQuestion
	for _, draft := range drafts {
		var answer struct {
			studydata.QuizQuestion
			CorrectChoice *int `json:"correct_choice"`
		}
		if json.Unmarshal(draft, &answer) != nil || answer.CorrectChoice == nil || len(answer.Choices) < 2 ||
			len(answer.Choices) > 5 || *answer.CorrectChoice < 0 || *answer.CorrectChoice >= len(answer.Choices) {
			continue
		}
		q := answer.QuizQuestion
		q.Prompt = firstRunes(strings.TrimSpace(q.Prompt), 400)
		q.Feedback = firstRunes(strings.TrimSpace(q.Feedback), 400)
		q.Topic = firstRunes(strings.TrimSpace(q.Topic), 160)
		if q.Prompt == "" || q.Feedback == "" {
			continue
		}
		choices := make(map[string]bool, len(q.Choices))
		for i, choice := range q.Choices {
			q.Choices[i] = firstRunes(strings.TrimSpace(choice), 200)
			if q.Choices[i] != "" {
				choices[strings.ToLower(q.Choices[i])] = true
			}
		}
		if len(choices) != len(q.Choices) {
			continue
		}
		if q.Topic == "" {
			q.Topic = firstRunes(q.Prompt, 160)
		}
		q.CorrectChoice = *answer.CorrectChoice
		public, _ := json.Marshal(publicQuizQuestion{Prompt: q.Prompt, Choices: q.Choices})
		hash := sha256.Sum256(public)
		q.ID = hex.EncodeToString(hash[:12])
		questions = append(questions, q)
		if len(questions) == 2 {
			break
		}
	}
	return questions
}
