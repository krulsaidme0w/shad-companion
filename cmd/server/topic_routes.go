package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func (p *coursePlanner) registerTopics(mux *http.ServeMux) {
	const base = "/api/study/courses/{course}/topics"
	mux.HandleFunc("GET /api/study/agenda", p.studyAgenda)
	mux.HandleFunc("GET "+base, p.topicList)
	mux.HandleFunc("GET "+base+"/{topic}", p.openTopic)
	mux.HandleFunc("POST "+base+"/{topic}/more", p.addTopicPractice)
	mux.HandleFunc("GET /api/study/books/{file}", p.servePracticeBook)
	mux.HandleFunc("POST "+base+"/{topic}/notes", p.saveTopicNotes)
	mux.HandleFunc("GET "+base+"/{topic}/theory-question", p.getTheoryDialogue)
	mux.HandleFunc("POST "+base+"/{topic}/theory-question", p.askTheoryQuestion)
	mux.HandleFunc("GET "+base+"/{topic}/theory-question/{file}", p.theoryWorksheetPDF)
	mux.HandleFunc("POST "+base+"/{topic}/challenge/skip", p.skipTopicChallenge)
	mux.HandleFunc("POST "+base+"/{topic}/tasks/{task}", p.saveTopicTask)
	mux.HandleFunc("POST "+base+"/{topic}/tasks/{task}/hint", p.topicHint)
	mux.HandleFunc("POST "+base+"/{topic}/tasks/{task}/handwriting-review", p.reviewHandwriting)
	mux.HandleFunc("POST /api/native/import", p.importNativePDFs)
	mux.HandleFunc("POST /api/native/open-worksheet", p.openNativeWorksheet)
	mux.HandleFunc("GET /api/native/open-worksheet", p.takeNativeWorksheet)
	mux.HandleFunc("GET /api/native/worksheet", p.nativeWorksheetDetails)
	mux.HandleFunc("POST /api/native/review-page", p.reviewNativePage)
}

func (p *coursePlanner) topicList(w http.ResponseWriter, r *http.Request) {
	plan, topics, ok := p.loadTopics(w, r)
	if !ok {
		return
	}
	type summary struct {
		ID              string `json:"id"`
		Title           string `json:"title"`
		Solved          int    `json:"solved"`
		Total           int    `json:"total"`
		Due             int    `json:"due"`
		Focus           bool   `json:"focus,omitempty"`
		LessonTitle     string `json:"lesson_title,omitempty"`
		ProgressPercent *int   `json:"progress_percent,omitempty"`
	}
	course := r.PathValue("course")
	list := make([]summary, 0, len(topics))
	lessonTitles := make(map[string]string, len(plan.Lessons))
	for _, lesson := range plan.Lessons {
		lessonTitles[lesson.ID] = lesson.Title
	}
	for _, topic := range topics {
		focus := slices.ContainsFunc(topic.Skills, func(skill studydata.SkillSignal) bool {
			return skill.State == "focus"
		})
		solved, total := topicProgress(course, topic)
		list = append(list, summary{
			ID: topic.ID, Title: topic.Title, Solved: topic.Solved, Total: topic.Total, Due: topic.Due, Focus: focus,
			LessonTitle: lessonTitles[topic.LessonID], ProgressPercent: progressPercent(solved, total),
		})
	}
	p.mu.Lock()
	running := p.active == course || p.library
	p.mu.Unlock()
	ready, total := 0, 0
	for _, lesson := range plan.Lessons {
		if lesson.Locked {
			continue
		}
		total++
		if lesson.Done {
			ready++
		}
	}
	next, _, due := dueTopics(topics)
	studyNext := nextStudyTopic(topics)
	if next == nil {
		next = studyNext
	}
	writeJSON(w, 200, map[string]any{
		"archive":          course == examArchiveID,
		"course_id":        course,
		"progress_percent": courseProgressPercent(course, topics),
		"topics":           list, "next": next, "study_next": studyNext, "running": running, "error": plan.Error,
		"needs_preparation": plan.Error != "" || ready < total,
		"review_count":      due, "lessons_ready": ready, "lessons_total": total,
	})
}

func (p *coursePlanner) requestedTopic(w http.ResponseWriter, r *http.Request) (studydata.CoursePlan, studyTopic, bool) {
	plan, topics, ok := p.loadTopics(w, r)
	if !ok {
		return plan, studyTopic{}, false
	}
	index := slices.IndexFunc(topics, func(topic studyTopic) bool { return topic.ID == r.PathValue("topic") })
	if index == -1 {
		writeError(w, 404, "This topic is unavailable.")
		return plan, studyTopic{}, false
	}
	return plan, topics[index], true
}

func (p *coursePlanner) openTopic(w http.ResponseWriter, r *http.Request) {
	if _, topic, ok := p.requestedTopic(w, r); ok {
		course := r.PathValue("course")
		topic.IllustrationImage = p.topicFigure(course, topic.ID)
		topic.ExtraPractice = course != examArchiveID && (topic.BookPractice || p.canGeneratePractice(topic))
		topic.InkPractice = topic.ExtraPractice && p.canReadPracticeInk()
		if topic.InkPractice {
			topic.PracticeWorksheet = p.practiceWorksheetKey(course, topic.ID)
		}
		if course != examArchiveID && strings.TrimSpace(theoryMaterial(topic)) != "" {
			topic.TheoryWorksheet = p.theoryWorksheetKey(course, topic.ID)
		}
		writeJSON(w, 200, topic)
	}
}

func readTopicInput(w http.ResponseWriter, r *http.Request, input any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, 415, "Send the data as JSON.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
	if err := decoder.Decode(input); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, 400, "Could not read the data.")
		return false
	}
	return true
}

func (p *coursePlanner) saveTopicNotes(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Text string `json:"text"`
	}
	if !readTopicInput(w, r, &input) {
		return
	}
	if len([]rune(input.Text)) > 12000 {
		writeError(w, 400, "Notes must be at most 12,000 characters.")
		return
	}
	plan, topic, ok := p.requestedTopic(w, r)
	if !ok {
		return
	}
	if err := p.study.store.SaveNotes(topic.subject(r.PathValue("course"), plan.Title, ""), input.Text); err != nil {
		writeError(w, 500, "Could not save the notes.")
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}

func (p *coursePlanner) skipTopicChallenge(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TaskID string `json:"task_id"`
	}
	if !readTopicInput(w, r, &input) {
		return
	}
	plan, topic, ok := p.requestedTopic(w, r)
	if !ok {
		return
	}
	if input.TaskID == "" || input.TaskID != topic.entryTask {
		writeError(w, 400, "Warm-up not found.")
		return
	}
	if err := p.study.store.SkipChallenge(topic.subject(r.PathValue("course"), plan.Title, ""), topic.entryTask); err != nil {
		if errors.Is(err, studydata.ErrChallengeComplete) {
			writeError(w, 409, learningStepChangedMessage)
			return
		}
		writeError(w, 500, "Could not save this step.")
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}

func (p *coursePlanner) requestedTask(w http.ResponseWriter, r *http.Request) (studyTopic, int, studydata.Subject, bool) {
	plan, topic, ok := p.requestedTopic(w, r)
	if !ok {
		return topic, 0, studydata.Subject{}, false
	}
	index := slices.IndexFunc(topic.Tasks, func(task topicTask) bool { return task.ID == r.PathValue("task") })
	if index == -1 {
		writeError(w, 404, "Problem not found in this topic.")
		return topic, 0, studydata.Subject{}, false
	}
	return topic, index, topic.subject(r.PathValue("course"), plan.Title, topic.Tasks[index].ID), true
}

func (p *coursePlanner) saveTopicTask(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Answer    string `json:"answer"`
		Choice    *int   `json:"choice"`
		AttemptID string `json:"attempt_id"`
		Phase     string `json:"phase"`
	}
	if !readTopicInput(w, r, &input) {
		return
	}
	if len([]rune(input.Answer)) > 6000 || (input.AttemptID != "" && !studyID.MatchString(input.AttemptID)) ||
		(input.Phase != "" && input.Phase != "challenge" && input.Phase != "practice" && input.Phase != "review") {
		writeError(w, 400, "Invalid answer.")
		return
	}
	topic, index, subject, ok := p.requestedTask(w, r)
	if !ok {
		return
	}
	task := topic.Tasks[index]
	for _, attempt := range task.Attempts {
		if attempt.ExerciseID == input.AttemptID {
			writeLearningResult(w, topic, task, attempt, subject, p.study.store)
			return
		}
	}
	if input.Phase == "challenge" && task.ID != topic.ChallengeID {
		writeError(w, 409, learningStepChangedMessage)
		return
	}
	if (input.Phase == "review" && !task.Due) || (input.AttemptID != "" && input.Phase == "practice" && task.Due) {
		writeError(w, 409, learningStepChangedMessage)
		return
	}
	if input.Phase == "" && input.AttemptID != "" && task.Due {
		input.Phase = "review"
	}
	assessment := studydata.Assessment{ExerciseID: input.AttemptID, Answer: input.Answer, Phase: input.Phase, Assisted: task.Hint != ""}
	if task.quiz != nil {
		if input.AttemptID == "" || input.Choice == nil || *input.Choice < 0 || *input.Choice >= len(task.Choices) {
			writeError(w, 400, "Choose an answer.")
			return
		}
		assessment.Answer = task.Choices[*input.Choice]
		assessment.Correct = *input.Choice == task.quiz.CorrectChoice
		assessment.Feedback = task.quiz.Feedback
	} else {
		if input.AttemptID != "" && strings.TrimSpace(input.Answer) == "" {
			writeError(w, 400, "Enter your solution.")
			return
		}
		var err error
		if input.Phase == "review" {
			err = p.study.store.SaveReviewDraft(subject, input.Answer, task.ReviewAt, time.Now())
		} else {
			err = p.study.store.SaveDraft(subject, input.Answer)
		}
		if errors.Is(err, studydata.ErrLearningPhaseChanged) {
			writeError(w, 409, learningStepChangedMessage)
			return
		}
		if err != nil {
			writeError(w, 500, "Could not save your solution.")
			return
		}
		if input.AttemptID == "" {
			writeJSON(w, 200, map[string]bool{"saved": true})
			return
		}
		if !p.study.configured {
			writeError(w, 503, "Solution saved. Connect Codex to check it.")
			return
		}
		if !p.gradeTopicAnswer(w, r, topic, task, &assessment) {
			return
		}
	}
	assessment, err := p.study.store.AssessTopic(subject, assessment, time.Now())
	if errors.Is(err, studydata.ErrChallengeComplete) || errors.Is(err, studydata.ErrLearningPhaseChanged) {
		writeError(w, 409, learningStepChangedMessage)
		return
	}
	if err != nil {
		writeError(w, 500, "Could not save the result.")
		return
	}
	writeLearningResult(w, topic, task, assessment, subject, p.study.store)
}

const learningStepChangedMessage = "This step has changed. Refresh the topic."

func writeLearningResult(w http.ResponseWriter, topic studyTopic, task topicTask, assessment studydata.Assessment,
	subject studydata.Subject, store *studydata.Store,
) {
	record := store.Record(subject)
	for i := range topic.Tasks {
		if topic.Tasks[i].ID == task.ID {
			topic.Tasks[i].Attempts = record.TopicAttempts
			break
		}
	}
	topic.prepareLearning("")
	next := "practice"
	if !assessment.Correct || assessment.Assisted {
		next = "theory"
	}
	writeJSON(w, 200, struct {
		studydata.Assessment
		Skill        string                  `json:"skill"`
		Next         string                  `json:"next"`
		PracticeID   string                  `json:"practice_id,omitempty"`
		Skills       []studydata.SkillSignal `json:"skills"`
		ExamEvidence examEvidence            `json:"exam_evidence"`
		ReviewAt     time.Time               `json:"review_at,omitzero"`
	}{assessment, task.Skill, next, topic.PracticeID, topic.Skills, topic.ExamEvidence, record.ReviewAt})
}

func (p *coursePlanner) gradeTopicAnswer(w http.ResponseWriter, r *http.Request, topic studyTopic, task topicTask, assessment *studydata.Assessment) bool {
	prompt := fmt.Sprintf("%s\n\nПроверь решение. Верни JSON с полями correct (boolean) и feedback (до трёх предложений).\nПроверяемый навык: %q\nЗадача: %q\nРешение: %q",
		knowledgeCheckSkill, task.Skill, task.Prompt, assessment.Answer)
	prompt += task.gradingGuide()
	material := catalog.Material{Title: topic.Title, Context: topic.Theory, OutputTokens: 700}
	var result struct {
		Correct  *bool  `json:"correct"`
		Feedback string `json:"feedback"`
	}
	if err := p.study.askJSON(r.Context(), material, prompt, &result); err != nil {
		writeError(w, 502, "Solution saved. "+err.Error())
		return false
	}
	if result.Correct == nil || strings.TrimSpace(result.Feedback) == "" {
		writeError(w, 502, "Solution saved. The tutor did not return a result.")
		return false
	}
	assessment.Correct = *result.Correct
	assessment.Feedback = firstRunes(result.Feedback, 1600)
	return true
}
