package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestTopicCourseKeepsWorkAndSchedulesOldTasks(t *testing.T) {
	p, mux := sessionFixture(t)
	const base = "/api/study/courses/algebra/topics"
	quiz := studydata.QuizQuestion{ID: "check", Prompt: "Что такое ядро?", Choices: []string{"Прообразы нуля", "Все образы"},
		CorrectChoice: 0, Feedback: "Образ каждого вектора ядра равен нулю."}
	plan := studydata.CoursePlan{Title: "Линейная алгебра", Lessons: []studydata.LessonPlan{
		{ID: "maps", Notes: []studydata.Note{
			{Topic: "Ядро отображения", Theory: "Определение ядра.", Example: "Возьми проекцию на первую координату.",
				Quiz: []studydata.QuizQuestion{quiz}},
			{Topic: "Ядро  отображения", PDF: "/api/courses/algebra/lessons/maps/pdf/notes.pdf", First: 2, Last: 3,
				Intuition:     "Что произойдёт, если убрать вторую координату?",
				OriginalTasks: []string{"Найдите ядро проекции."}, Tasks: []string{"Найдите ядро проекции."}},
		}},
		{ID: "image", Notes: []studydata.Note{{Topic: "Образ отображения", Tasks: []string{"Найдите образ проекции."}}}},
	}}
	if err := plan.Save(filepath.Join(p.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string, want int) string {
		t.Helper()
		res := sessionRequest(mux, method, path, body)
		if res.Code != want {
			t.Fatalf("%s %s got %d: %s", method, path, res.Code, res.Body)
		}
		return res.Body.String()
	}
	topicPath := base + "/" + topicID("Ядро отображения")
	read := func() studyTopic {
		t.Helper()
		body := request(http.MethodGet, topicPath, "", 200)
		if strings.Contains(body, "correct_choice") {
			t.Fatal("topic exposed answer key")
		}
		var topic studyTopic
		if err := json.Unmarshal([]byte(body), &topic); err != nil {
			t.Fatal(err)
		}
		return topic
	}
	topic := read()
	if topic.Total != 2 || topic.Example == "" || topic.Intuition != "Что произойдёт, если убрать вторую координату?" || len(topic.Sources) != 1 ||
		topic.Sources[0].Number != 2 || topic.Tasks[1].Origin != "course" ||
		topic.Tasks[0].WorksheetKey == "" || topic.Tasks[0].WorksheetKey == topic.Tasks[1].WorksheetKey {
		t.Fatalf("unexpected topic projection: %+v", topic)
	}
	request(http.MethodPost, topicPath+"/notes", `{"text":"Мой конспект"}`, 200)
	request(http.MethodPost, topicPath+"/tasks/"+topic.Tasks[1].ID, `{"answer":"Черновик доказательства"}`, 200)
	request(http.MethodPost, topicPath+"/tasks/"+topic.Tasks[1].ID,
		`{"answer":"Дополненный черновик","attempt_id":"needs-codex"}`, 503)
	check := topicPath + "/tasks/" + topic.Tasks[0].ID
	for range 2 {
		request(http.MethodPost, check, `{"choice":0,"attempt_id":"attempt-1"}`, 200)
	}
	topic = read()
	if topic.Notes != "Мой конспект" || topic.Tasks[1].Draft != "Дополненный черновик" || topic.Solved != 1 ||
		len(topic.Tasks[0].Attempts) != 1 || topic.Tasks[0].Attempts[0].Answer != quiz.Choices[0] {
		t.Fatalf("work was lost or duplicated: %+v", topic)
	}
	// Reopen the store and seed a different task with a past review date.
	store, err := studydata.Open(filepath.Join(p.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = store
	if out := read(); out.Notes != topic.Notes || out.Tasks[1].Draft != topic.Tasks[1].Draft {
		t.Fatal("saved work did not survive restart")
	}
	subject := topic.subject("algebra", plan.Title, topic.Tasks[1].ID)
	if _, err := store.AssessTopic(subject, studydata.Assessment{ExerciseID: "older", Correct: true}, time.Now().AddDate(0, 0, -3)); err != nil {
		t.Fatal(err)
	}
	var agenda struct {
		Next topicStep `json:"next"`
	}
	body := request(http.MethodGet, base, "", 200)
	if err := json.Unmarshal([]byte(body), &agenda); err != nil {
		t.Fatal(err)
	}
	if !agenda.Next.Review || agenda.Next.TaskID != topic.Tasks[1].ID {
		t.Fatalf("due task did not take priority: %+v", agenda.Next)
	}
}

func TestLegacyTopicCanExploreWithAnotherQuizQuestion(t *testing.T) {
	p, _ := sessionFixture(t)
	entry := studydata.QuizQuestion{ID: "entry", Prompt: "Что такое ядро?", Choices: []string{"Нуль", "Образы"}}
	another := studydata.QuizQuestion{ID: "another", Prompt: "Когда ядро проекции меняется?", Choices: []string{"Меняется", "Нет"}}
	plan := studydata.CoursePlan{Lessons: []studydata.LessonPlan{
		{ID: "maps", Notes: []studydata.Note{{Topic: "Ядро", Challenge: &entry, Quiz: []studydata.QuizQuestion{another}}}},
	}}
	topic := p.topics("algebra", plan, time.Now())[0]
	if topic.Intuition != another.Prompt || topic.ChallengeID == "" {
		t.Fatalf("expected an unused course question before theory, got %+v", topic)
	}
}

func TestDueTaskGetsFreshWorksheetForEachReviewRound(t *testing.T) {
	p, _ := sessionFixture(t)
	const course = "algebra"
	plan := studydata.CoursePlan{Title: "Algebra", Lessons: []studydata.LessonPlan{
		{ID: "maps", Notes: []studydata.Note{{Topic: "Linear maps", Tasks: []string{"Find the kernel."}}}},
	}}
	now := time.Now()
	topic := p.topics(course, plan, now)[0]
	practice := topic.Tasks[0]
	subject := topic.subject(course, plan.Title, practice.ID)
	store := p.study.store
	if practice.WorksheetKey != topicID(course+"/"+topic.ID+"/"+practice.ID) || practice.Due {
		t.Fatalf("initial task = %+v", practice)
	}
	if _, err := store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "practice", Phase: "practice", Correct: true, WorksheetKey: practice.WorksheetKey,
	}, now); err != nil {
		t.Fatal(err)
	}
	firstReviewAt := store.Record(subject).ReviewAt
	upcoming := p.topics(course, plan, firstReviewAt.Add(-time.Second))[0].Tasks[0]
	firstReview := p.topics(course, plan, firstReviewAt)[0].Tasks[0]
	if upcoming.WorksheetKey != practice.WorksheetKey || !firstReview.Due ||
		firstReview.WorksheetKey == practice.WorksheetKey || !firstReview.ReviewAt.Equal(firstReviewAt) {
		t.Fatalf("upcoming key = %q, first review = %+v", upcoming.WorksheetKey, firstReview)
	}
	ongoing := p.topics(course, plan, firstReviewAt.Add(time.Minute))[0].Tasks[0]
	if ongoing.WorksheetKey != firstReview.WorksheetKey {
		t.Fatalf("same review round changed key from %q to %q", firstReview.WorksheetKey, ongoing.WorksheetKey)
	}
	if _, err := store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "first-review", Phase: "review", Correct: true, WorksheetKey: firstReview.WorksheetKey, ReviewAt: firstReviewAt,
	}, firstReviewAt); err != nil {
		t.Fatal(err)
	}
	secondReviewAt := store.Record(subject).ReviewAt
	secondReview := p.topics(course, plan, secondReviewAt)[0].Tasks[0]
	if secondReview.ID != practice.ID || !secondReview.Due || secondReview.WorksheetKey == practice.WorksheetKey ||
		secondReview.WorksheetKey == firstReview.WorksheetKey || len(secondReview.Attempts) != 2 ||
		secondReview.Attempts[0].WorksheetKey != practice.WorksheetKey || secondReview.Attempts[1].WorksheetKey != firstReview.WorksheetKey {
		t.Fatalf("second review did not get a fresh key with the same task and history: %+v", secondReview)
	}
}

func TestReviewDraftSurvivesGradingFailureAndClearsAfterAssessment(t *testing.T) {
	p, mux := sessionFixture(t)
	const title = "Ядро отображения"
	const prompt = "Найдите ядро проекции."
	plan := studydata.CoursePlan{Title: "Алгебра", Lessons: []studydata.LessonPlan{
		{ID: "maps", Notes: []studydata.Note{{Topic: title, Tasks: []string{prompt}}}},
	}}
	if err := plan.Save(filepath.Join(p.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	topic := studyTopic{ID: topicID(title), Title: title}
	subject := topic.subject("algebra", plan.Title, topicID(prompt))
	topicPath := "/api/study/courses/algebra/topics/" + topic.ID
	taskPath := topicPath + "/tasks/" + topicID(prompt)
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		res := sessionRequest(mux, method, path, body)
		if res.Code != status {
			t.Fatalf("%s %s: HTTP %d %s", method, path, res.Code, res.Body)
		}
		return res.Body.Bytes()
	}
	checkDrafts := func(practice, review string) {
		t.Helper()
		var payload struct {
			Tasks []struct {
				Draft       string `json:"draft"`
				ReviewDraft string `json:"review_draft"`
			} `json:"tasks"`
		}
		body := request(http.MethodGet, topicPath, "", 200)
		if err := json.Unmarshal(body, &payload); err != nil || len(payload.Tasks) != 1 ||
			payload.Tasks[0].Draft != practice || payload.Tasks[0].ReviewDraft != review {
			t.Fatalf("unexpected drafts: %s (%v)", body, err)
		}
	}
	request(http.MethodPost, taskPath, `{"answer":"practice draft"}`, 200)
	request(http.MethodPost, taskPath, `{"answer":"premature","phase":"review"}`, 409)
	if _, err := p.study.store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "practice", Answer: "graded answer", Correct: true,
	}, time.Now().AddDate(0, 0, -3)); err != nil {
		t.Fatal(err)
	}
	checkDrafts("practice draft", "")
	request(http.MethodPost, taskPath, `{"answer":"saved review","phase":"review"}`, 200)
	checkDrafts("practice draft", "saved review")
	request(http.MethodPost, taskPath, `{"attempt_id":"empty","phase":"review"}`, 400)
	checkDrafts("practice draft", "saved review")
	const review = `{"answer":"submitted review","attempt_id":"review","phase":"review"}`
	p.study.configured = true
	p.study.ask = func(context.Context, catalog.Material, string) (assistant.Answer, error) {
		return assistant.Answer{}, errors.New("mock tutor offline")
	}
	request(http.MethodPost, taskPath, review, 502)
	store, err := studydata.Open(filepath.Join(p.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = store
	checkDrafts("practice draft", "submitted review")
	p.study.ask = func(context.Context, catalog.Material, string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"correct":true,"feedback":"Correct."}`}, nil
	}
	for range 2 {
		var grade struct {
			studydata.Assessment
			ReviewAt time.Time `json:"review_at"`
		}
		body := request(http.MethodPost, taskPath, review, 200)
		if err := json.Unmarshal(body, &grade); err != nil || grade.Phase != "review" ||
			!grade.ReviewAt.After(time.Now()) || !grade.ReviewAt.Equal(store.Record(subject).ReviewAt) {
			t.Fatalf("unexpected review result: %s (%v)", body, err)
		}
	}
	checkDrafts("practice draft", "")
	request(http.MethodPost, taskPath, `{"answer":"late","phase":"review"}`, 409)
}

func TestPastExamEvidenceRequiresFirstIndependentSubmission(t *testing.T) {
	p, mux := sessionFixture(t)
	const title = "Монотонность функций"
	const practice = "Show that the function is increasing."
	const course = "analysis-fixture"
	p.curriculum.Exams = []pastExamProblem{{
		Course: course, Topic: title, Year: 2016, Number: 5,
		Prompt: "Provide a rigorous argument.", Rubric: "private grading fixture",
		URL: "https://yastatic.net/s3/academy/shad/enroll/shad2016.pdf#page=1",
	}}
	plan := studydata.CoursePlan{Title: "Analysis", Lessons: []studydata.LessonPlan{{
		ID: "fixture", Notes: []studydata.Note{{Topic: title, Tasks: []string{practice}}},
	}}}
	if err := plan.Save(filepath.Join(p.directory, course+".json")); err != nil {
		t.Fatal(err)
	}
	path := "/api/study/courses/" + course + "/topics/" + topicID(title)
	read := func(passed int) studyTopic {
		t.Helper()
		res := sessionRequest(mux, http.MethodGet, path, "")
		var topic studyTopic
		if err := json.Unmarshal(res.Body.Bytes(), &topic); res.Code != http.StatusOK || err != nil {
			t.Fatalf("read topic: HTTP %d: %v", res.Code, err)
		}
		if strings.Contains(res.Body.String(), "private grading fixture") {
			t.Fatal("the public task exposed its grading guide")
		}
		if topic.ExamEvidence != (examEvidence{Problems: 1, Passed: passed}) ||
			len(topic.Tasks) != 2 || topic.Tasks[1].Exam == nil || topic.Tasks[1].Exam.Year != 2016 ||
			topic.Tasks[1].Exam.Number != 5 || !strings.Contains(topic.Tasks[1].Exam.URL, "shad2016.pdf") {
			t.Fatalf("exam evidence or source missing: %+v", topic)
		}
		return topic
	}
	topic := read(0)
	task := topic.Tasks[1]
	if status := sessionRequest(mux, http.MethodPost, path+"/tasks/"+task.ID+"/hint", `{"phase":"practice"}`).Code; status != http.StatusServiceUnavailable {
		t.Fatalf("exam hint without a tutor returned %d, want 503", status)
	}
	now := time.Now().AddDate(0, 0, -7)
	assess := func(id string, assessment studydata.Assessment, at time.Time) {
		t.Helper()
		subject := topic.subject(course, plan.Title, id)
		if _, err := p.study.store.AssessTopic(subject, assessment, at); err != nil {
			t.Fatal(err)
		}
	}
	assess(topic.Tasks[0].ID, studydata.Assessment{ExerciseID: "practice", Correct: true}, now)
	read(0)
	assess(task.ID, studydata.Assessment{ExerciseID: "first"}, now)
	due := p.study.store.Record(topic.subject(course, plan.Title, task.ID)).ReviewAt
	assess(task.ID, studydata.Assessment{ExerciseID: "review", Correct: true}, due)
	read(0)

	p.study.store, _ = studydata.Open("")
	subject := topic.subject(course, plan.Title, task.ID)
	if _, err := p.study.store.SavePracticeHint(subject, 0, "", "draft", "hint", now); err != nil {
		t.Fatal(err)
	}
	assess(task.ID, studydata.Assessment{ExerciseID: "assisted", Correct: true, Assisted: true}, now)
	read(0)

	p.study.store, _ = studydata.Open("")
	assess(task.ID, studydata.Assessment{ExerciseID: "independent", Correct: true}, now)
	read(1)
}
