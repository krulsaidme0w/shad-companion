package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestPacketUsesRealPageMatches(t *testing.T) {
	extractor, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	dir := t.TempDir()
	const route = "/api/courses/algebra/lessons/maps/pdf/notes.pdf"
	const homeworkPDF = "/api/courses/algebra/lessons/maps/pdf/assignment.pdf"
	const homeworkURL = "https://example.test/assignment.pdf"
	const textbook = "/api/courses/algebra/lessons/spaces/pdf/textbook.pdf"
	const removed = "/api/courses/algebra/lessons/spaces/pdf/removed.pdf"
	const injected = "/api/courses/other/lessons/spaces/pdf/unsafe.pdf"
	source := &planSourceFixture{
		course: catalog.Course{Title: "Линейная алгебра", Materials: []catalog.Material{
			{ID: "maps", Title: "Отображения", URL: "/lesson/maps"},
			{ID: "spaces", Title: "Пространства", URL: "/lesson/spaces"},
		}},
		lessons: map[string]catalog.Lesson{
			"maps": {Title: "Отображения", Text: "Study guide", Homework: "kernel vector nullity", Attachments: []catalog.Attachment{
				{Title: "Конспект", PDF: route, Download: "fixture/notes.pdf"},
				{Title: "Задания", Section: "homework", PDF: homeworkPDF, URL: homeworkURL},
			}},
			"spaces": {Attachments: []catalog.Attachment{{Title: "Учебник", PDF: textbook}}},
		},
		loadPDF: func() ([]byte, error) {
			return planTestPDF([]string{"eigenvalue spectrum"}, nil, []string{"kernel vector example"}), nil
		},
	}
	planner := &coursePlanner{directory: filepath.Join(dir, "plans"), source: source, study: studyService{
		finder: studydata.Finder{Directory: filepath.Join(dir, "pdfs"), Extractor: extractor},
		ask: func(_ context.Context, _ catalog.Material, _ string) (assistant.Answer, error) {
			t.Fatal("packet requested assistance")
			return assistant.Answer{}, nil
		},
	}}
	mux := http.NewServeMux()
	planner.register(mux)
	type packetResponse struct {
		Title       string               `json:"title"`
		Course      string               `json:"course"`
		Homework    string               `json:"homework"`
		Goals       []string             `json:"goals"`
		Tasks       []string             `json:"tasks"`
		References  []studydata.Page     `json:"references"`
		Attachments []catalog.Attachment `json:"attachments"`
	}
	read := func() packetResponse {
		t.Helper()
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/study/courses/algebra/lessons/maps/packet", nil))
		var got packetResponse
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
			t.Fatalf("packet HTTP %d: %s (%v)", res.Code, res.Body, err)
		}
		return got
	}
	first := read()
	if first.Title != "Отображения" || first.Course != "Линейная алгебра" || first.Homework != "kernel vector nullity" ||
		first.Goals == nil || len(first.Goals) != 0 || first.Tasks == nil || len(first.Tasks) != 0 {
		t.Fatalf("unexpected packet without plan: %+v", first)
	}
	if len(first.Attachments) != 1 || first.Attachments[0].Title != "Задания" ||
		first.Attachments[0].PDF != homeworkPDF || first.Attachments[0].URL != homeworkURL {
		t.Fatalf("unexpected homework attachments: %+v", first.Attachments)
	}
	if len(first.References) != 1 || first.References[0].Route != route || first.References[0].Number != 3 ||
		!strings.Contains(first.References[0].Snippet, "kernel vector example") {
		t.Fatalf("unexpected current lesson matches: %+v", first.References)
	}

	if err := planner.study.finder.SavePDF(studydata.PDF{Route: homeworkPDF},
		planTestPDF([]string{"kernel vector nullity"}, nil, nil, []string{"extra fourth page"})); err != nil {
		t.Fatal(err)
	}
	lesson := source.lessons["maps"]
	lesson.Homework = ""
	source.lessons["maps"] = lesson
	withHomeworkPDF := read()
	if len(withHomeworkPDF.References) != 1 || withHomeworkPDF.References[0].Route != route ||
		len(withHomeworkPDF.Tasks) != 0 || withHomeworkPDF.Homework != "Задания · фрагмент PDF\nkernel vector nullity" {
		t.Fatalf("unexpected textbook references for PDF homework: %+v", withHomeworkPDF)
	}

	for _, file := range []string{textbook, removed, injected} {
		err := planner.study.finder.SavePDF(studydata.PDF{Route: file},
			planTestPDF(nil, []string{"kernel vector nullity theorem"}))
		if err != nil {
			t.Fatal(err)
		}
	}
	plan := studydata.CoursePlan{Title: "Линейная алгебра", Lessons: []studydata.LessonPlan{
		{ID: "maps", Done: true, Notes: []studydata.Note{
			{Goals: []string{"nullity theorem"}, Tasks: []string{"Find the nullity."}},
			{Goals: []string{"nullity theorem"}, Tasks: []string{"Find the nullity.", "Give a basis for the kernel."}},
		}},
		{ID: "spaces", Done: true, Notes: []studydata.Note{
			{PDF: textbook, Title: "Учебник", First: 1, Last: 8},
			{PDF: removed, Title: "Старый учебник", First: 1, Last: 8},
			{PDF: injected, Title: "Другой курс", First: 1, Last: 8},
		}},
	}}
	if err := plan.Save(filepath.Join(planner.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	got := read()
	if !slices.Equal(got.Goals, []string{"nullity theorem"}) ||
		!slices.Equal(got.Tasks, []string{"Find the nullity.", "Give a basis for the kernel."}) || len(got.References) != 2 ||
		got.References[0].Route != textbook || got.References[0].Number != 2 ||
		got.References[1].Route != route || source.downloads != 1 {
		t.Fatalf("unexpected packet after saving plan: %+v (downloads %d)", got, source.downloads)
	}
}
