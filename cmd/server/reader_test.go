package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	"github.com/krulsaidme0w/rmshad/internal/config"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestReaderSharesLiveStudyDataAndServesOnlyReadRoutes(t *testing.T) {
	dir := t.TempDir()
	plans := filepath.Join(dir, "plans")
	if err := os.Mkdir(plans, 0700); err != nil {
		t.Fatal(err)
	}
	problem := studydata.Note{
		Title: "Lecture notes", Topic: "Limits",
		Theory:       `The limit of \(1/n\) is zero. <script>alert(1)</script>`,
		Definition:   `A limit describes the value approached by the sequence.`,
		Illustration: "Three terms approaching zero.",
		Derivation:   `For a positive bound \(\varepsilon\), take \(n>1/\varepsilon\).`,
		PDF:          "/api/courses/analysis/lessons/lecture/pdf/notes.pdf", First: 1, Last: 1,
		Tasks: []string{"Find the limit."},
		Quiz: []studydata.QuizQuestion{{ID: "check", Prompt: "Hidden quiz",
			Choices: []string{"Private choice", "Other choice"}, CorrectChoice: 0}},
	}
	for id, title := range map[string]string{"analysis": "Introduction to Analysis", "hidden": "Hidden course"} {
		plan := studydata.CoursePlan{Title: title, Lessons: []studydata.LessonPlan{{ID: "lecture", Done: true, Notes: []studydata.Note{problem}}}}
		if err := plan.Save(filepath.Join(plans, id+".json")); err != nil {
			t.Fatal(err)
		}
	}
	pdf, err := catalog.Assets.ReadFile("assets/rank-nullity.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.pdf"), pdf, 0600); err != nil {
		t.Fatal(err)
	}
	figures := filepath.Join(dir, "figures", "analysis")
	if err := os.MkdirAll(figures, 0700); err != nil {
		t.Fatal(err)
	}
	var figure bytes.Buffer
	if err := png.Encode(&figure, image.NewGray(image.Rect(0, 0, 20, 10))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(figures, topicID("Limits")+".png"), figure.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "curriculum.json"), []byte(`{"hidden_courses":["hidden"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	app, err := newApp(config.Settings{StudyFile: filepath.Join(dir, "study.json"), DownloadDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	const local = "http://127.0.0.1:28750"
	get := func(url string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		app.reader.ServeHTTP(out, httptest.NewRequest(http.MethodGet, local+url, nil))
		return out
	}
	library := get("/")
	if library.Code != 200 || !strings.Contains(library.Body.String(), "Introduction to Analysis") ||
		!strings.Contains(library.Body.String(), "SHAD Math Foundations") || strings.Contains(library.Body.String(), examArchiveTitle) || strings.Contains(library.Body.String(), "Hidden course") {
		t.Fatalf("unexpected reader library: %d", library.Code)
	}
	topic := "/courses/analysis/topics/" + topicID("Limits")
	mutation := "/api/study" + topic + "/notes"
	write := httptest.NewRequest(http.MethodPost, local+mutation, strings.NewReader(`{"text":"Saved on the tablet"}`))
	write.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	app.ServeHTTP(out, write)
	if out.Code != 200 {
		t.Fatalf("tablet API did not accept notes: %d %s", out.Code, out.Body)
	}
	page := get(topic)
	body := page.Body.String()
	sourceURL := topic + "/pdf/" + readerSourceID(sessionReference{Page: studydata.Page{Route: problem.PDF, Number: 1}})
	if page.Code != 200 || !strings.Contains(body, "Saved on the tablet") ||
		!strings.Contains(body, "data:image/png;base64,") || strings.Contains(body, sourceURL) ||
		!strings.Contains(body, "A limit describes the value") || !strings.Contains(body, `<figure class="theory-figure">`) ||
		!strings.Contains(body, "Three terms approaching zero.") ||
		!strings.Contains(body, "<h3>Derivation</h3>") ||
		strings.Contains(body, "<script>") || strings.Contains(body, "Private choice") {
		t.Fatalf("unexpected rendered topic: %d", page.Code)
	}
	document := get(sourceURL)
	if document.Code != 200 || document.Header().Get("Content-Type") != "application/pdf" || !bytes.Equal(document.Body.Bytes(), pdf) {
		t.Fatalf("source PDF did not pass through: %d", document.Code)
	}
	cached := httptest.NewRecorder()
	app.ServeHTTP(cached, httptest.NewRequest(http.MethodGet, local+problem.PDF, nil))
	if cached.Code != http.StatusOK || !bytes.Equal(cached.Body.Bytes(), pdf) {
		t.Fatalf("the topic PDF was unavailable to the tablet while offline: %d", cached.Code)
	}
	unlisted := httptest.NewRecorder()
	app.ServeHTTP(unlisted, httptest.NewRequest(http.MethodGet, local+"/api/courses/analysis/lessons/other/pdf/notes.pdf", nil))
	if unlisted.Code < 400 {
		t.Fatalf("the API exposed a cached basename under the wrong lesson: %d", unlisted.Code)
	}
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodPost, local+mutation, strings.NewReader(`{"text":"Browser write"}`)),
		httptest.NewRequest(http.MethodGet, local+"/api/study/progress", nil),
		httptest.NewRequest(http.MethodGet, local+topic+"/pdf/missing", nil),
		httptest.NewRequest(http.MethodGet, local+"/courses/hidden", nil),
		httptest.NewRequest(http.MethodGet, "http://example.test/", nil),
	} {
		blocked := httptest.NewRecorder()
		app.reader.ServeHTTP(blocked, request)
		if blocked.Code < 400 {
			t.Errorf("reader accepted %s %s: %d", request.Method, request.URL, blocked.Code)
		}
	}
	if body := get(topic).Body.String(); !strings.Contains(body, "Saved on the tablet") || strings.Contains(body, "Browser write") {
		t.Fatal("reader changed the note")
	}
}

func TestReaderPaginatesTheExamArchiveWithoutTheory(t *testing.T) {
	dir := t.TempDir()
	data, err := json.Marshal(authoredCurriculum{Exams: testExamProblems})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "curriculum.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	app, err := newApp(config.Settings{StudyFile: filepath.Join(dir, "study.json")})
	if err != nil {
		t.Fatal(err)
	}
	url := "http://127.0.0.1:28750" + readerTopicURL(examArchiveID, topicID(linearAlgebra))
	get := func(query string) *httptest.ResponseRecorder {
		reply := httptest.NewRecorder()
		app.reader.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, url+query, nil))
		return reply
	}
	for _, query := range []string{"", "?page=2"} {
		page := get(query)
		body := page.Body.String()
		if page.Code != http.StatusOK || strings.Count(body, "problem-meta") != 1 ||
			strings.Contains(body, `id="theory"`) || !strings.Contains(body, "of 2") {
			t.Fatalf("unexpected exam list for %q: %d", query, page.Code)
		}
	}
	if page := get("?page=3"); page.Code != http.StatusNotFound {
		t.Fatalf("page past the last exam problem returned %d", page.Code)
	}
}

func TestReaderShowsProblemStatusWithoutExposingReview(t *testing.T) {
	planner, _, key, subject := nativeAttemptFixture(t, nil)
	const answer = "Transcribed answer"
	const feedback = "Check the last line."
	_, err := planner.study.store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "ink-" + strings.Repeat("a", 64), Phase: "practice", WorksheetKey: key,
		WorksheetPage: 2, Correct: true, Answer: answer, Feedback: feedback,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	reader := newReader(planner)
	response := httptest.NewRecorder()
	reader.ServeHTTP(response, httptest.NewRequest(http.MethodGet,
		"http://127.0.0.1:28750"+readerTopicURL("algebra", topicID(nativeTestTopic)), nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, ">Solved<") {
		t.Fatalf("problem status was missing: HTTP %d", response.Code)
	}
	for _, hidden := range []string{answer, feedback, "Last review", "Open submitted PDF"} {
		if strings.Contains(body, hidden) {
			t.Errorf("reader exposed %q", hidden)
		}
	}
}
