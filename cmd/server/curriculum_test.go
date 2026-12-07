package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/config"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestLocalCurriculumPreservesExistingTasks(t *testing.T) {
	dir := t.TempDir()
	blank, err := readAuthoredCurriculum(dir)
	if err != nil || blank.Course != "" {
		t.Fatalf("missing curriculum = %+v, %v", blank, err)
	}
	profile := `{
	  "course": "sample-math",
	  "supplement": "warmup",
	  "lessons": {"intro": [{"topic":"Functions","theory":"Every input has one output.",
	                        "legacy_topics":["Old topic"]}]}
	}`
	if err := os.WriteFile(filepath.Join(dir, "curriculum.json"), []byte(profile), 0600); err != nil {
		t.Fatal(err)
	}
	curated, err := readAuthoredCurriculum(dir)
	if err != nil {
		t.Fatal(err)
	}
	const previousTask = "Existing attempt-linked problem"
	lessons := []studydata.LessonPlan{
		{ID: "warmup"},
		{ID: "intro", Notes: []studydata.Note{{Topic: "Old topic", Tasks: []string{previousTask}}}},
	}
	got := curated.lessonsFor("sample-math", lessons, nil)
	if got[0].ID != "intro" || got[1].ID != "warmup" || len(got[0].Notes) != 1 ||
		got[0].Notes[0].Topic != "Functions" || !slices.Contains(got[0].Notes[0].Tasks, previousTask) ||
		lessons[0].ID != "warmup" || lessons[1].Notes[0].Topic != "Old topic" {
		t.Fatalf("local curriculum changed the wrong lessons or lost work: %+v", got)
	}
	if unrelated := curated.lessonsFor("other-course", lessons, nil); unrelated[0].ID != "warmup" {
		t.Fatal("local curriculum affected another course")
	}
}

func TestLocalFoundationsCanBeStudiedWithoutTilda(t *testing.T) {
	dir := t.TempDir()
	plans := filepath.Join(dir, "plans")
	if err := os.Mkdir(plans, 0700); err != nil {
		t.Fatal(err)
	}
	const prompt = "Find the domain and range of a square on this interval."
	const rubric = "Private reference: check both endpoints."
	plan := studydata.CoursePlan{
		Title: "SHAD Math Foundations",
		Lessons: []studydata.LessonPlan{{ID: "functions", Done: true, Notes: []studydata.Note{{
			Topic: "Functions", Definition: "D(f) is the domain, E(f) is the range.",
			Tasks: []string{prompt}, PracticeRubrics: map[string]string{prompt: rubric},
		}}}},
	}
	if err := plan.Save(filepath.Join(plans, foundationsCourseID+".json")); err != nil {
		t.Fatal(err)
	}
	app, err := newApp(config.Settings{StudyFile: filepath.Join(dir, "study.json")})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/study/courses/" + foundationsCourseID
	for path, want := range map[string]string{
		"/api/catalog?source=auto":               `"progress_percent":0`,
		"/api/courses/" + foundationsCourseID:    "SHAD Math Foundations",
		base + "/topics":                         `"progress_percent":0`,
		base + "/topics/" + topicID("Functions"): "D(f) is the domain",
		base:                                     "SHAD Math Foundations",
	} {
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) ||
			strings.Contains(response.Body.String(), rubric) {
			t.Errorf("%s did not show the expected public content: HTTP %d", path, response.Code)
		}
	}
	store, err := studydata.Open(filepath.Join(dir, "study.json"))
	if err != nil {
		t.Fatal(err)
	}
	planner := coursePlanner{directory: plans, study: studyService{store: store}}
	topics := planner.topics(foundationsCourseID, plan, time.Now())
	if len(topics) != 1 || len(topics[0].Tasks) != 1 ||
		!strings.Contains(topics[0].Tasks[0].gradingGuide(), rubric) {
		t.Fatal("the locally authored grading reference was missing")
	}
	if _, task, _, ok := planner.worksheetTask(topics[0].Tasks[0].WorksheetKey); !ok || task.Prompt != prompt {
		t.Fatal("the native worksheet could not resolve the local problem")
	}
}
