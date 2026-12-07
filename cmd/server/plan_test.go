package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type planSourceFixture struct {
	course    catalog.Course
	lessons   map[string]catalog.Lesson
	loadPDF   func() ([]byte, error)
	visited   []string
	downloads int
}

func (*planSourceFixture) Configured() bool { return true }

func (f *planSourceFixture) Course(_ context.Context, _ string) (catalog.Course, error) {
	return f.course, nil
}

func (f *planSourceFixture) Lesson(_ context.Context, _, id string) (catalog.Lesson, error) {
	f.visited = append(f.visited, id)
	return f.lessons[id], nil
}

func (f *planSourceFixture) DownloadPDF(_ context.Context, _ string) ([]byte, error) {
	f.downloads++
	return f.loadPDF()
}

func TestPrepareCourseRecoversARecordingOnlyLesson(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "practicum.json")
	const recording = "https://player.vimeo.com/video/123"
	old := studydata.CoursePlan{
		Title: "Practicum", Error: "could not connect to Tilda",
		Lessons: []studydata.LessonPlan{{ID: "video", Title: "December 16", Done: true}},
	}
	if err := old.Save(path); err != nil {
		t.Fatal(err)
	}
	store, err := studydata.Open("")
	if err != nil {
		t.Fatal(err)
	}
	source := &planSourceFixture{
		course: catalog.Course{Title: old.Title, Materials: []catalog.Material{
			{ID: "video", Title: "December 16", URL: "/lesson/video"},
		}},
		lessons: map[string]catalog.Lesson{"video": {Attachments: []catalog.Attachment{
			{Title: "Recording", URL: recording}, {Title: "Invalid link", URL: "javascript:alert(1)"},
		}}},
	}
	p := coursePlanner{directory: dir, source: source, study: studyService{store: store}}
	if err := p.prepareCourse(t.Context(), "practicum", false); err != nil {
		t.Fatal(err)
	}
	plan, err := studydata.ReadPlan(path)
	if err != nil {
		t.Fatal(err)
	}
	topics := p.topics("practicum", plan, time.Now())
	if plan.Error != "" || !slices.Equal(source.visited, []string{"video"}) ||
		len(topics) != 1 || topics[0].Title != "December 16" || topics[0].Theory != "" ||
		len(topics[0].Tasks) != 0 || !slices.Equal(topics[0].Reading, []studydata.Reading{{Title: "Recording", URL: recording}}) {
		t.Fatalf("recording-only lesson not recovered: %+v %+v", plan, topics)
	}
}

func TestCoursePlanResumesFromSavedLessons(t *testing.T) {
	extractor, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	dir := t.TempDir()
	store, err := studydata.Open(filepath.Join(dir, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	const pdfRoute = "/api/courses/algebra/lessons/maps/pdf/notes.pdf"
	const intuition = "Что меняется, если отбросить ещё одну координату?"
	firstPage := []string{"PDF_FIRST_PAGE"}
	for i := 0; i < 110; i++ {
		firstPage = append(firstPage, strings.Repeat("linear map ", 13)+"rank")
	}
	firstPage = append(firstPage, "PDF_END_FIRST_PAGE")
	pdf := planTestPDF(firstPage, nil, []string{"PDF_LAST_PAGE"})
	source := &planSourceFixture{
		course: catalog.Course{Title: "Алгебра", Materials: []catalog.Material{
			{ID: "maps", Title: "Отображения", Section: "Линейная алгебра", URL: "/lesson/maps"},
			{ID: "restricted", Title: "Закрыто", URL: "/lesson/restricted", Locked: true},
			{ID: "spaces", Title: "Пространства", Section: "Линейная алгебра", URL: "/lesson/spaces"},
		}},
		lessons: map[string]catalog.Lesson{
			"maps": {Text: "LESSON_MAPS", Attachments: []catalog.Attachment{
				{Title: "Конспект", PDF: pdfRoute, Download: "fixture/notes.pdf"},
				{Title: "Видеозапись", URL: "fixture/video"},
			}},
			"spaces": {Text: "LESSON_SPACES"},
		},
		loadPDF: func() ([]byte, error) { return pdf, nil },
	}
	interrupt := true
	var reviewedPDF []string
	service := studyService{
		store: store, configured: true,
		finder: studydata.Finder{Directory: filepath.Join(dir, "pdfs"), Extractor: extractor},
		ask: func(_ context.Context, material catalog.Material, _ string) (assistant.Answer, error) {
			if material.Context == "LESSON_SPACES" && interrupt {
				return assistant.Answer{}, errors.New("модель временно недоступна")
			}
			if strings.HasSuffix(material.Title, "Конспект") {
				reviewedPDF = append(reviewedPDF, material.Context)
			}
			if material.Context == "LESSON_MAPS" {
				return assistant.Answer{Text: `{"goals":["Проверить свойства линейного отображения"],"intuition":"` +
					intuition + `","tasks":["   "," Найти ранг ","Найти ранг","Найти ядро","Найти образ"]}`}, nil
			}
			return assistant.Answer{Text: `{"goals":["Проверить свойства линейного отображения"]}`}, nil
		},
	}
	newMux := func() *http.ServeMux {
		mux := http.NewServeMux()
		service.register(mux)
		(&coursePlanner{directory: filepath.Join(dir, "plans"), source: source, study: service}).register(mux)
		return mux
	}
	type status struct {
		studydata.CoursePlan
		Running bool                `json:"running"`
		Next    *studydata.PlanStep `json:"next"`
	}
	read := func(mux *http.ServeMux) status {
		t.Helper()
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/study/courses/algebra", nil))
		var got status
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
			t.Fatalf("status HTTP %d: %s (%v)", res.Code, res.Body, err)
		}
		return got
	}
	run := func(mux *http.ServeMux) status {
		t.Helper()
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/study/courses/algebra", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(res, req)
		if res.Code != http.StatusAccepted {
			t.Fatalf("start HTTP %d: %s", res.Code, res.Body)
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if got := read(mux); !got.Running {
				return got
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("course plan is still running")
		return status{}
	}
	first := run(newMux())
	maps := first.Lesson("maps")
	if first.Title != "Алгебра" || !strings.Contains(first.Error, "модель временно недоступна") ||
		len(first.Lessons) != 3 || !maps.Done || maps.Section != "Линейная алгебра" || first.Lesson("spaces").Done ||
		!first.Lesson("restricted").Locked || first.Lesson("restricted").Done {
		t.Fatalf("unexpected interrupted plan: %+v", first)
	}
	if len(reviewedPDF) != 2 || !strings.Contains(reviewedPDF[0], "PDF_FIRST_PAGE") ||
		!strings.Contains(reviewedPDF[1], "PDF_END_FIRST_PAGE") || !strings.Contains(reviewedPDF[1], "PDF_LAST_PAGE") {
		t.Fatalf("expected both PDF chunks including the final page, got %d chunks", len(reviewedPDF))
	}
	if len(maps.Notes) != 3 || maps.Notes[1].PDF != pdfRoute || maps.Notes[1].First != 1 || maps.Notes[1].Last != 1 ||
		maps.Notes[2].PDF != pdfRoute || maps.Notes[2].First != 1 || maps.Notes[2].Last != 3 {
		t.Fatalf("unexpected source page ranges: %+v", maps.Notes)
	}
	if !slices.Equal(maps.Notes[0].Tasks, []string{"Найти ранг", "Найти ядро"}) ||
		len(maps.Notes[1].Tasks) != 0 || len(maps.Notes[2].Tasks) != 0 {
		t.Fatalf("unexpected training tasks: %+v", maps.Notes)
	}
	saved, err := studydata.ReadPlan(filepath.Join(dir, "plans", "algebra.json"))
	if err != nil || saved.Lesson("maps").Notes[0].Intuition != intuition || maps.Notes[0].Intuition != "" {
		t.Fatalf("reasoning prompt must be saved in the plan and omitted from the course overview: %v", err)
	}
	if !slices.Equal(maps.Skipped, []string{"Конспект · p. 2 has no text", "Видеозапись · external link"}) {
		t.Fatalf("unexpected unavailable sources: %+v", maps.Skipped)
	}
	mux := newMux()
	if reopened := read(mux); !reflect.DeepEqual(reopened.CoursePlan, first.CoursePlan) {
		t.Fatalf("reopened plan differs from saved plan: %+v", reopened)
	}
	interrupt = false
	last := run(mux)
	if last.Error != "" || !last.Lesson("spaces").Done || !reflect.DeepEqual(last.Lesson("maps"), maps) {
		t.Fatalf("unexpected resumed plan: %+v", last)
	}
	if !slices.Equal(source.visited, []string{"maps", "spaces", "spaces"}) || source.downloads != 1 {
		t.Fatalf("visited %v with %d downloads", source.visited, source.downloads)
	}
	if last.Next == nil || last.Next.LessonID != "maps" || last.Next.Title != "Отображения" || last.Next.Review {
		t.Fatalf("unexpected first step: %+v", last.Next)
	}
	subject := studydata.Subject{CourseID: "algebra", MaterialID: "maps"}
	if _, err := store.SetExercise(subject, studydata.Exercise{ID: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Assess(subject, studydata.Assessment{ExerciseID: "test", Correct: true}, time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if review := read(mux).Next; review == nil || review.LessonID != "maps" || !review.Review {
		t.Fatalf("due review must be the next step: %+v", review)
	}
}

func TestCoursePlanCancellationDoesNotCompleteLesson(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := &planSourceFixture{
		course:  catalog.Course{Materials: []catalog.Material{{ID: "test", URL: "/lesson/test"}}},
		lessons: map[string]catalog.Lesson{"test": {Attachments: []catalog.Attachment{{Title: "Конспект", PDF: "/notes.pdf"}}}},
		loadPDF: func() ([]byte, error) {
			cancel()
			return nil, ctx.Err()
		},
	}
	planner := coursePlanner{source: source, study: studyService{finder: studydata.Finder{Directory: t.TempDir()}}}
	file := filepath.Join(t.TempDir(), "plan.json")
	plan, err := planner.build(ctx, "course", file, studydata.CoursePlan{}, false)
	if !errors.Is(err, context.Canceled) || plan.Lesson("test").Done {
		t.Fatalf("canceled PDF completed the lesson: plan %+v, error %v", plan, err)
	}
}

func TestRefreshPreservesStudiedContentWithoutAccumulatingUntouchedNotes(t *testing.T) {
	store, err := studydata.Open("")
	if err != nil {
		t.Fatal(err)
	}
	planner := coursePlanner{study: studyService{store: store}}
	studied := studydata.Note{Title: lessonTextTitle, Topic: "Ядро", Tasks: []string{"Найдите ядро."}}
	untouched := studydata.Note{Title: homeworkTextTitle, Topic: "Старая формулировка"}
	if err := store.SaveNotes(studyTopic{ID: topicID(studied.Topic)}.subject("algebra", "Алгебра", ""), "Мой конспект"); err != nil {
		t.Fatal(err)
	}
	revised := []studydata.Note{
		{Title: lessonTextTitle, Topic: "Переименованное ядро", Tasks: []string{"Новое условие."}},
		{Title: homeworkTextTitle, Topic: "Новая формулировка"},
	}
	want := []studydata.Note{studied, revised[1]}
	got := planner.keepStudiedNotes("algebra", []studydata.Note{studied, untouched}, revised)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("refresh changed studied source or kept an unused draft: %+v", got)
	}
	if again := planner.keepStudiedNotes("algebra", got, revised); !reflect.DeepEqual(again, want) {
		t.Fatalf("repeat refresh accumulated content: %+v", again)
	}
}

func TestRefreshDistinguishesChunksAndSourceChanges(t *testing.T) {
	artifacts := t.TempDir()
	planner := coursePlanner{artifacts: artifacts}
	worked := studydata.Note{Title: lessonTextTitle, Topic: "Ядро", Chunk: 1, SourceDigest: "unchanged"}
	unworked := studydata.Note{Title: lessonTextTitle, Topic: "Образ", Chunk: 2, SourceDigest: "other"}
	folder := filepath.Join(artifacts, "algebra", topicID(worked.Topic))
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "worksheet.pdf"), []byte("%PDF-test"), 0600); err != nil {
		t.Fatal(err)
	}
	revised := []studydata.Note{worked, unworked}
	revised[0].Topic = "Другое название ядра"
	revised[1].Topic = "Образ проекции"
	if got, want := planner.keepStudiedNotes("algebra", []studydata.Note{worked, unworked}, revised),
		[]studydata.Note{worked, revised[1]}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a protected chunk suppressed its sibling: %+v", got)
	}
	revised[0].SourceDigest = "changed"
	if got := planner.keepStudiedNotes("algebra", []studydata.Note{worked, unworked}, revised); len(got) != 3 {
		t.Fatalf("source changes must not be suppressed by archived work: %+v", got)
	}
	worked.Chunk, unworked.Chunk = 0, 0
	if got := planner.keepStudiedNotes("algebra", []studydata.Note{worked, unworked}, revised); len(got) != 3 {
		t.Fatalf("an ambiguous legacy chunk must not suppress fresh topics: %+v", got)
	}
}

func TestReviewReadsInlineHomeworkAndRetriesTemporaryPDF(t *testing.T) {
	const homework = "Докажите, что образ линейного отображения является подпространством."
	source := &planSourceFixture{
		lessons: map[string]catalog.Lesson{"maps": {Text: "Введение", Homework: homework, Attachments: []catalog.Attachment{
			{Title: "Задачи", PDF: "/tasks.pdf", Download: "fixture/tasks.pdf"},
		}}},
		loadPDF: func() ([]byte, error) { return nil, catalog.ErrPDFTemporarilyUnavailable },
	}
	planner := coursePlanner{source: source, study: studyService{
		finder: studydata.Finder{Directory: t.TempDir()},
		ask: func(_ context.Context, material catalog.Material, _ string) (assistant.Answer, error) {
			if material.Context == homework {
				return assistant.Answer{Text: fmt.Sprintf(`{"goals":["Обосновать линейность"],"original_tasks":[%q]}`, homework)}, nil
			}
			return assistant.Answer{Text: `{"goals":[]}`}, nil
		},
	}}
	entry := studydata.LessonPlan{ID: "maps"}
	if err := planner.reviewLesson(t.Context(), "algebra", &entry); !errors.Is(err, catalog.ErrPDFTemporarilyUnavailable) {
		t.Fatalf("temporary PDF failure should remain retryable: %v", err)
	}
	if len(entry.Notes) != 1 || entry.Notes[0].Title != homeworkTextTitle ||
		!slices.Equal(entry.Notes[0].OriginalTasks, []string{homework}) {
		t.Fatalf("inline homework was not recorded: %+v", entry.Notes)
	}
}

func planTestPDF(pages ...[]string) []byte {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>"}
	var kids []string
	for _, page := range pages {
		pageID := len(objects) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", pageID))
		pageObject := fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 1200 1500] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", pageID+1)
		var stream strings.Builder
		stream.WriteString("BT /F1 10 Tf 12 TL 30 1450 Td\n")
		for _, line := range page {
			fmt.Fprintf(&stream, "(%s) Tj T*\n", line)
		}
		stream.WriteString("ET\n")
		objects = append(objects, pageObject, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", stream.Len(), stream.String()))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return pdf.Bytes()
}
