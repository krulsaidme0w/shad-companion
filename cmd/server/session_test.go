package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

const sessionTestRoute = "/api/study/courses/algebra/lessons/maps/session"

func TestSessionUsesLessonTextBeforeReview(t *testing.T) {
	_, mux := sessionFixture(t)
	res := sessionRequest(mux, http.MethodGet, sessionTestRoute, "")
	var session struct {
		Title  string          `json:"title"`
		Theory string          `json:"theory"`
		Quiz   json.RawMessage `json:"quiz"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &session); err != nil || res.Code != 200 {
		t.Fatalf("session HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
	if session.Title != "Линейные отображения" || session.Theory != "Текст урока о линейных отображениях." || string(session.Quiz) != "[]" {
		t.Fatalf("unexpected session fallback: %+v", session)
	}
}

func TestSessionOffersLecturePDFAndMatchingOriginalHomework(t *testing.T) {
	planner, mux := sessionFixture(t)
	source := planner.source.(*planSourceFixture)
	source.lessons["maps"] = catalog.Lesson{Title: "Лекция 1", Attachments: source.lessons["maps"].Attachments}
	source.lessons["homework"] = catalog.Lesson{Title: "Домашнее задание 1", Homework: "Решите задачи 1–3.", Attachments: []catalog.Attachment{
		{Title: "Условия", PDF: "/api/courses/algebra/lessons/homework/pdf/tasks.pdf"},
	}}
	source.course.Materials = []catalog.Material{
		{ID: "locked", Title: "Домашнее задание 1", URL: "/locked", Locked: true},
		{ID: "different", Title: "Домашнее задание 10", URL: "/different"},
		{ID: "homework", Title: "Домашнее задание 1", URL: "/homework"},
	}
	res := sessionRequest(mux, http.MethodGet, sessionTestRoute, "")
	var session struct {
		References []studydata.Page `json:"references"`
		Homework   struct {
			ID    string           `json:"id"`
			Text  string           `json:"text"`
			Files []studydata.Page `json:"files"`
		} `json:"homework"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &session); err != nil || res.Code != 200 {
		t.Fatalf("session HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
	if len(session.References) != 1 || session.References[0].Number != 1 ||
		session.Homework.ID != "homework" || session.Homework.Text != "Решите задачи 1–3." ||
		len(session.Homework.Files) != 1 || !strings.HasSuffix(session.Homework.Files[0].Route, "/homework/pdf/tasks.pdf") {
		t.Fatalf("unexpected starter content: %+v", session)
	}
}

func TestSessionUsesReviewedTheoryAndTrustedReferences(t *testing.T) {
	planner, mux := sessionFixture(t)
	saveSessionPlan(t, planner)
	res := sessionRequest(mux, http.MethodGet, sessionTestRoute, "")
	var session struct {
		Theory     string `json:"theory"`
		References []struct {
			studydata.Page
			Last int `json:"last_page"`
		} `json:"references"`
		Quiz  []map[string]json.RawMessage `json:"quiz"`
		Tasks []string                     `json:"tasks"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &session); err != nil || res.Code != 200 {
		t.Fatalf("session HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
	if session.Theory != "Ядро состоит из векторов, которые переходят в нуль." {
		t.Errorf("unexpected theory: %q", session.Theory)
	}
	if len(session.Tasks) != 1 || session.Tasks[0] != "Найдите ядро заданного отображения." {
		t.Errorf("unexpected practice: %v", session.Tasks)
	}
	if len(session.References) != 1 || session.References[0].Route != "/api/courses/algebra/lessons/maps/pdf/notes.pdf" ||
		session.References[0].Title != "Конспект" || session.References[0].Number != 2 || session.References[0].Last != 3 ||
		!strings.Contains(session.References[0].Snippet, "Нулевой образ") {
		t.Errorf("unexpected references: %+v", session.References)
	}
	if len(session.Quiz) != 1 || len(session.Quiz[0]) != 3 || session.Quiz[0]["id"] == nil ||
		session.Quiz[0]["prompt"] == nil || session.Quiz[0]["choices"] == nil {
		t.Fatalf("unexpected public quiz: %s", res.Body)
	}
	status := sessionRequest(mux, http.MethodGet, "/api/study/courses/algebra", "")
	if status.Code != 200 || strings.Contains(status.Body.String(), "correct_choice") || strings.Contains(status.Body.String(), "Ядро определяется нулевым образом.") {
		t.Errorf("public course status disclosed quiz answer data: %s", status.Body)
	}
}

func TestSessionQuizGradesAndRemembersMissedTopic(t *testing.T) {
	planner, mux := sessionFixture(t)
	saveSessionPlan(t, planner)
	res := sessionRequest(mux, http.MethodGet, sessionTestRoute, "")
	var session struct {
		Quiz []struct {
			ID string `json:"id"`
		} `json:"quiz"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &session); err != nil || res.Code != 200 || len(session.Quiz) != 1 {
		t.Fatalf("session HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
	id := session.Quiz[0].ID
	for _, input := range []string{
		`{"id":"` + id + `"}`,
		`{"id":"` + id + `","choice":-1}`,
		`{"id":"` + id + `","choice":2}`,
	} {
		if got := sessionRequest(mux, http.MethodPost, sessionTestRoute+"/quiz", input); got.Code != 400 {
			t.Errorf("invalid answer returned HTTP %d: %s", got.Code, got.Body)
		}
	}
	if got := sessionRequest(mux, http.MethodPost, sessionTestRoute+"/quiz", `{"id":"stale","choice":0}`); got.Code != 404 {
		t.Errorf("unknown question returned HTTP %d: %s", got.Code, got.Body)
	}
	for _, tt := range []struct {
		choice  string
		correct bool
	}{
		{choice: "1", correct: false},
		{choice: "0", correct: true},
	} {
		got := sessionRequest(mux, http.MethodPost, sessionTestRoute+"/quiz", `{"id":"`+id+`","choice":`+tt.choice+`}`)
		var result struct {
			Correct  *bool  `json:"correct"`
			Feedback string `json:"feedback"`
			WeakArea string `json:"weak_area"`
		}
		if err := json.Unmarshal(got.Body.Bytes(), &result); err != nil || got.Code != 200 || result.Correct == nil ||
			*result.Correct != tt.correct || result.Feedback != "Ядро определяется нулевым образом." {
			t.Errorf("choice %s returned HTTP %d: %s (%v)", tt.choice, got.Code, got.Body, err)
		}
		if !tt.correct && result.WeakArea != "Ядро отображения" {
			t.Errorf("missed choice should report its weak area: %s", got.Body)
		}
	}
	store, err := studydata.Open(filepath.Join(planner.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	record := store.Record(studydata.Subject{CourseID: "algebra", MaterialID: "maps"})
	if store.LessonWeakArea("algebra", "maps") != "Ядро отображения" || record.Attempts != 0 {
		t.Errorf("quiz failed to remember missed topic independently of exercise stats: %+v", record)
	}
	res = sessionRequest(mux, http.MethodGet, sessionTestRoute, "")
	var reopened struct {
		WeakArea string `json:"weak_area"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &reopened); err != nil || res.Code != 200 || reopened.WeakArea != "Ядро отображения" {
		t.Errorf("reopened session returned HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
}

func sessionFixture(t *testing.T) (*coursePlanner, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	store, err := studydata.Open(filepath.Join(dir, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	source := &planSourceFixture{lessons: map[string]catalog.Lesson{
		"maps": {Title: "Линейные отображения", Text: "Текст урока о линейных отображениях.", Homework: "Домашнее задание", Attachments: []catalog.Attachment{
			{Title: "Конспект", PDF: "/api/courses/algebra/lessons/maps/pdf/notes.pdf"},
			{Title: "Внешняя ссылка", PDF: "https://example.invalid/unsafe.pdf"},
		}},
	}}
	planner := &coursePlanner{directory: dir, source: source, study: studyService{store: store}}
	mux := http.NewServeMux()
	planner.register(mux)
	return planner, mux
}

func saveSessionPlan(t *testing.T, p *coursePlanner) {
	t.Helper()
	p.study.ask = func(_ context.Context, _ catalog.Material, _ string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{
			"goals":["Определить ядро отображения"],
			"tasks":["Найдите ядро заданного отображения."],
			"theory":"Ядро состоит из векторов, которые переходят в нуль.",
			"quiz":[
				{"prompt":"Какие векторы входят в ядро?","choices":["С образом 0","С образом 1"],"correct_choice":0,"feedback":"Ядро определяется нулевым образом.","topic":"Ядро отображения"},
				{"prompt":"Вопрос без ключа","choices":["А","Б"],"feedback":"Пояснение"},
				{"prompt":"Ключ вне списка","choices":["А","Б"],"correct_choice":2,"feedback":"Пояснение"},
				{"prompt":"Одинаковые варианты","choices":["А","а"],"correct_choice":0,"feedback":"Пояснение"}
			]
		}`}, nil
	}
	entry := studydata.LessonPlan{ID: "maps", Title: "Линейные отображения", Done: true,
		Notes: []studydata.Note{
			{Title: "Чужой PDF", PDF: "/api/courses/algebra/lessons/other/pdf/notes.pdf", First: 1, Last: 1, Goals: []string{"Чужая цель"}},
			{Title: "Старое вложение", PDF: "/api/courses/algebra/lessons/maps/pdf/removed.pdf", First: 1, Last: 1, Goals: []string{"Старая цель"}},
			{Title: "Внешняя ссылка", PDF: "https://example.invalid/unsafe.pdf", First: 1, Last: 1, Goals: []string{"Чужая ссылка"}},
		}}
	pages := []string{"", "Нулевой образ определяет ядро отображения.", "Образ отображения — подпространство."}
	if err := p.reviewSource(t.Context(), &entry, studydata.PDF{Title: "Метка в старом плане", Route: "/api/courses/algebra/lessons/maps/pdf/notes.pdf"}, pages); err != nil {
		t.Fatal(err)
	}
	plan := studydata.CoursePlan{Title: "Алгебра", Lessons: []studydata.LessonPlan{entry}}
	if err := plan.Save(filepath.Join(p.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
}

func sessionRequest(mux *http.ServeMux, method, target, body string) *httptest.ResponseRecorder {
	res := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	mux.ServeHTTP(res, req)
	return res
}
