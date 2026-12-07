package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type librarySourceFixture struct {
	*planSourceFixture
	courses []catalog.Course
}

func TestCourseDisplayTitle(t *testing.T) {
	tests := map[string]string{
		"Введение в анализ Подготовка к ШАД 1.5 года 2024": "Введение в анализ",
		"Теория вероятностей — Подготовка к ШАД 1,5 года":  "Теория вероятностей",
		"Математический практикум 1.5 годовой поток":       "Математический практикум",
		"Пробный экзамен 2025":                             "Пробный экзамен",
		"Пробный экзамен 2024":                             "Пробный экзамен 2024",
		"Подготовка к ШАД 1.5 года":                        "Подготовка к ШАД 1.5 года",
	}
	for input, want := range tests {
		if got := courseDisplayTitle(input); got != want {
			t.Errorf("courseDisplayTitle(%q) = %q, want %q", input, got, want)
		}
	}
}

func (s librarySourceFixture) Courses(context.Context) ([]catalog.Course, error) {
	return s.courses, nil
}

func (s librarySourceFixture) Course(_ context.Context, id string) (catalog.Course, error) {
	for _, course := range s.courses {
		if course.ID == id {
			return course, nil
		}
	}
	return catalog.Course{}, errors.New("unknown course")
}

func TestLibraryPreparationStartsAtBottomAndMovesPastFailedCourse(t *testing.T) {
	planner, mux := sessionFixture(t)
	source := librarySourceFixture{
		planSourceFixture: &planSourceFixture{lessons: map[string]catalog.Lesson{
			"first":  {Text: "First"},
			"second": {Text: "Second"},
		}},
		courses: []catalog.Course{
			{ID: "one", Materials: []catalog.Material{{ID: "first", URL: "/first"}}},
			{ID: "two", Materials: []catalog.Material{{ID: "second", URL: "/second"}}},
		},
	}
	planner.source, planner.study.configured = source, true
	var prepared []string
	planner.study.ask = func(_ context.Context, material catalog.Material, _ string) (assistant.Answer, error) {
		if material.Context != "" {
			prepared = append(prepared, material.Context)
		}
		if material.Context == "Second" {
			return assistant.Answer{}, errors.New("temporary error")
		}
		return assistant.Answer{Text: `{"goals":["Prepare lesson"]}`}, nil
	}
	starter := studydata.CoursePlan{Lessons: []studydata.LessonPlan{{ID: "second", Notes: []studydata.Note{{Theory: "Saved starter"}}}}}
	two := filepath.Join(planner.directory, "two.json")
	if err := starter.Save(two); err != nil {
		t.Fatal(err)
	}
	planner.registerLibrary(mux, source)
	const route = "/api/study/prepare"
	if got := sessionRequest(mux, http.MethodPost, route, "{}"); got.Code != http.StatusAccepted {
		t.Fatalf("start HTTP %d: %s", got.Code, got.Body)
	}
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		got := sessionRequest(mux, http.MethodGet, route, "")
		var status struct {
			libraryPreparation
			Running bool
		}
		if err := json.Unmarshal(got.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if status.Running {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if status.Total != 2 || status.Done != 1 || status.Failed != 1 {
			t.Fatalf("unexpected preparation status: %+v", status)
		}
		if !slices.Equal(prepared, []string{"Second", "First"}) {
			t.Fatalf("expected to start at the bottom of the catalog, got %v", prepared)
		}
		plan, err := studydata.ReadPlan(two)
		if err != nil || len(plan.Lesson("second").Notes) != 1 || plan.Lesson("second").Notes[0].Theory != "Saved starter" {
			t.Fatalf("preparation replaced the starter: %+v (%v)", plan, err)
		}
		return
	}
	t.Fatal("library preparation did not finish")
}
