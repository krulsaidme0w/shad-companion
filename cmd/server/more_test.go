package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestMoreExercisesUseVerifiedPDFTasks(t *testing.T) {
	extractor, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	dir := t.TempDir()
	const own = "/api/courses/algebra/lessons/maps/pdf/practice.pdf"
	const other = "/api/courses/algebra/lessons/spaces/pdf/textbook.pdf"
	const removed = "/api/courses/algebra/lessons/spaces/pdf/removed.pdf"
	const locked = "/api/courses/algebra/lessons/locked/pdf/locked.pdf"
	const homework = "/api/courses/algebra/lessons/maps/pdf/homework.pdf"
	const unrelated = "/api/courses/other/lessons/maps/pdf/unrelated.pdf"
	const direct = "Exercise 1. Find the rank of the zero matrix."
	const next = "Exercise 2. Find the rank of the identity matrix."
	const focus = "Problem 3. Compute the kernel of the zero map."
	const harder = "4. Compute the nullity of the linear map and prove it cannot be injective."
	const restricted = "Exercise 5. Find the rank of the restricted matrix."
	finder := studydata.Finder{Directory: filepath.Join(dir, "pdfs"), Extractor: extractor}
	for route, pages := range map[string][][]string{
		own:     {{"Exercise 0. Linear maps, kernel, nullity and rank of matrices.", direct, next + " Solution. Skip the answer."}, {focus}},
		other:   {nil, {"Exercises", harder, "Solutions", "5. Compute the rank of the solved matrix."}},
		removed: {{restricted}}, locked: {{restricted}}, homework: {{restricted}}, unrelated: {{restricted}},
	} {
		if err := finder.SavePDF(studydata.PDF{Route: route}, planTestPDF(pages...)); err != nil {
			t.Fatal(err)
		}
	}
	source := &planSourceFixture{lessons: map[string]catalog.Lesson{
		"maps": {Title: "Linear maps", Text: "Rank, kernel and nullity of a linear map.", Attachments: []catalog.Attachment{
			{Title: "Homework", Section: "homework", PDF: homework},
			{Title: "Injected", PDF: unrelated},
			{Title: "Practice sheets", PDF: own},
		}},
		"spaces": {Attachments: []catalog.Attachment{{Title: "Current textbook title", PDF: other}}},
		"locked": {Attachments: []catalog.Attachment{{Title: "Restricted", PDF: locked}}},
	}}
	planner := &coursePlanner{directory: filepath.Join(dir, "plans"), source: source, study: studyService{finder: finder}}
	plan := studydata.CoursePlan{Lessons: []studydata.LessonPlan{
		{ID: "maps", Notes: []studydata.Note{{Goals: []string{"Compute rank and nullity of matrices"}}}},
		{ID: "spaces", Notes: []studydata.Note{{PDF: other}, {PDF: removed}}},
		{ID: "locked", Locked: true, Notes: []studydata.Note{{PDF: locked}}},
	}}
	if err := plan.Save(filepath.Join(planner.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	planner.register(mux)
	first := requestMoreExercise(t, mux, "same", "", nil)
	if first.Task != direct || first.Origin != "source" || first.ID == "" || first.Reference == nil ||
		first.Reference.Snippet != direct || first.Reference.Route != own || first.Reference.Number != 1 {
		t.Fatalf("expected exact first exercise and its real page, got %+v (%+v)", first, first.Reference)
	}
	second := requestMoreExercise(t, mux, "same", "", []string{first.ID})
	if second.Task != next || second.ID == first.ID {
		t.Fatalf("excluded task repeated: %+v", second)
	}
	byFocus := requestMoreExercise(t, mux, "focus", "kernel", nil)
	if byFocus.Task != focus || byFocus.Reference == nil || byFocus.Reference.Number != 2 {
		t.Fatalf("expected a kernel exercise, got %+v (%+v)", byFocus, byFocus.Reference)
	}
	byDifficulty := requestMoreExercise(t, mux, "harder", "", nil)
	if byDifficulty.Task != harder || byDifficulty.Reference == nil || byDifficulty.Reference.Route != other ||
		byDifficulty.Reference.Title != "Current textbook title" || byDifficulty.Reference.Number != 2 {
		t.Fatalf("expected harder exercise from an accessible textbook, got %+v (%+v)", byDifficulty, byDifficulty.Reference)
	}
	missing := sendMoreRequest(t, mux, "same", "", []string{first.ID, second.ID, byFocus.ID})
	if missing.Code != http.StatusNotFound || source.downloads != 0 {
		t.Fatalf("unexpected remaining accessible task or a live download: %d %s, downloads %d", missing.Code, missing.Body, source.downloads)
	}
}

func TestMoreExercisesUseGroundedGeneration(t *testing.T) {
	const evidence = "The kernel of a linear map is a subspace."
	const task = "Prove that the kernel of the map T(x,y) = x is a subspace."
	source := &planSourceFixture{lessons: map[string]catalog.Lesson{"maps": {Title: "Maps", Text: evidence}}}
	planner := &coursePlanner{directory: t.TempDir(), source: source, study: studyService{
		configured: true,
		ask: func(_ context.Context, material catalog.Material, _ string) (assistant.Answer, error) {
			if !strings.Contains(material.Context, evidence) {
				t.Fatal("generation lost the lesson evidence")
			}
			return assistant.Answer{Text: `{"task":"` + task + `","evidence":"` + evidence + `"}`}, nil
		},
	}}
	mux := http.NewServeMux()
	planner.register(mux)
	got := requestMoreExercise(t, mux, "harder", "", nil)
	if got.Task != task || got.Origin != "generated" || got.ID == "" || got.Reference != nil {
		t.Fatalf("unexpected generated task: %+v", got)
	}
	duplicate := sendMoreRequest(t, mux, "harder", "", []string{got.ID})
	if duplicate.Code != http.StatusNotFound {
		t.Fatalf("generated a duplicate task: %d %s", duplicate.Code, duplicate.Body)
	}
}

func TestMoreExercisesUseStoredWeaknessAndSkipThePreviousExercise(t *testing.T) {
	const previous = "Find the kernel of the zero map."
	const next = "Find the kernel of the identity map."
	const other = "Find the rank of the zero matrix."
	dir := t.TempDir()
	path := filepath.Join(dir, "progress.json")
	store, err := studydata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	subject := studydata.Subject{CourseID: "algebra", MaterialID: "maps"}
	if err := store.RememberWeakArea(subject, "kernel"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetExercise(subject, studydata.Exercise{ID: "fixture", Task: previous}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Assess(subject, studydata.Assessment{ExerciseID: "fixture", Correct: false}, time.Now()); err != nil {
		t.Fatal(err)
	}
	store, err = studydata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	plan := studydata.CoursePlan{Lessons: []studydata.LessonPlan{
		{ID: "maps", Notes: []studydata.Note{{Tasks: []string{other, previous, next}}}},
	}}
	if err := plan.Save(filepath.Join(dir, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	lesson := catalog.Lesson{Title: "Maps", Text: "Exercise 1. " + previous}
	planner := &coursePlanner{directory: dir, source: &planSourceFixture{lessons: map[string]catalog.Lesson{"maps": lesson}},
		study: studyService{store: store}}
	mux := http.NewServeMux()
	planner.register(mux)
	got := requestMoreExercise(t, mux, "focus", "", nil)
	if got.Task != next || got.Origin != "generated" || got.Reference != nil {
		t.Fatalf("expected the cached task on the saved weak topic, got %+v", got)
	}
}

type moreExerciseFixtureResponse struct {
	ID        string          `json:"id"`
	Task      string          `json:"task"`
	Origin    string          `json:"origin"`
	Reference *studydata.Page `json:"reference"`
}

func requestMoreExercise(t *testing.T, mux *http.ServeMux, level, focus string, exclude []string) moreExerciseFixtureResponse {
	t.Helper()
	res := sendMoreRequest(t, mux, level, focus, exclude)
	var data moreExerciseFixtureResponse
	if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil || res.Code != http.StatusOK {
		t.Fatalf("more HTTP %d: %s (%v)", res.Code, res.Body, err)
	}
	return data
}

func sendMoreRequest(t *testing.T, mux *http.ServeMux, level, focus string, exclude []string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]any{"level": level, "focus": focus, "exclude": exclude})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/study/courses/algebra/lessons/maps/session/more", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return res
}
