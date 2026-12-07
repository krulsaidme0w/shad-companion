package main

import (
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestReviewHandwritingUsesExportedPagesAndPreservesSource(t *testing.T) {
	p, mux := sessionFixture(t)
	const title, problem = "Kernel", "Find the kernel of the projection."
	plan := studydata.CoursePlan{Title: "Algebra", Lessons: []studydata.LessonPlan{{ID: "projection", Notes: []studydata.Note{
		{Topic: title, Theory: "The kernel is the preimage of zero.", Tasks: []string{problem}},
	}}}}
	if err := plan.Save(filepath.Join(p.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	p.artifacts = t.TempDir()
	p.native.queue = t.TempDir()
	p.native.renderer = handwritingRenderer(t)
	const source = "%PDF-1.7\nSaved worksheet with handwriting"
	topic, task := topicID(title), topicID(problem)
	key := topicID("algebra/" + topic + "/" + task)
	p.native.exportWorksheet = func(_ context.Context, worksheet string, out io.Writer) error {
		if worksheet != key {
			t.Fatalf("looked up the wrong worksheet: %q", worksheet)
		}
		_, err := io.WriteString(out, source)
		return err
	}
	p.native.inspect = func(_ context.Context, material catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		if len(images) != 2 || !strings.Contains(prompt, problem) || material.Title != title {
			t.Fatalf("review lost its task context: %v, %s, %s", images, prompt, material.Title)
		}
		for _, image := range images {
			if _, err := os.Stat(image); err != nil {
				t.Fatal(err)
			}
		}
		return assistant.Answer{Text: `{"readable_work":true,"comments":[{"page":2,"text":"Recheck the second component."},{"page":3,"text":"No such page."},{"page":1,"text":"Good first step."}]}`}, nil
	}
	path := "/api/study/courses/algebra/topics/" + topic + "/tasks/" + task + "/handwriting-review"
	reply := sessionRequest(mux, http.MethodPost, path, "{}")
	var review struct {
		Bundle   string
		Pages    int
		Comments []handwritingComment
	}
	if err := json.Unmarshal(reply.Body.Bytes(), &review); err != nil || reply.Code != 200 ||
		review.Pages != 2 || len(review.Comments) != 2 || review.Comments[0].Page != 1 || review.Comments[1].Page != 2 {
		t.Fatalf("unexpected handwriting review: %d %s (%v)", reply.Code, reply.Body, err)
	}
	folder := filepath.Join(p.artifacts, "algebra", topic, task)
	captured, err := os.ReadFile(filepath.Join(folder, review.Bundle, "worksheet.pdf"))
	if err != nil || string(captured) != source {
		t.Fatalf("worksheet export was altered: %q (%v)", captured, err)
	}
	p.native.inspect = func(_ context.Context, _ catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		if len(images) != 1 || filepath.Base(images[0]) != "page-2.png" || !strings.Contains(prompt, "source page 2") {
			t.Fatalf("single-page review got %v: %s", images, prompt)
		}
		return assistant.Answer{Text: `{"readable_work":true,"comments":[{"page":1,"text":"Wrong page."},{"page":2,"text":"Good first step. \\(\\frac{1}{2}\\)"}]}`}, nil
	}
	inline := sessionRequest(mux, http.MethodPost, "/api/native/review-page", `{"worksheet":"`+key+`","page":2}`)
	if inline.Code != 200 || strings.Contains(inline.Body.String(), "Wrong page") ||
		!strings.Contains(inline.Body.String(), "Good first step") || !strings.Contains(inline.Body.String(), "data:image/png;base64,") {
		t.Fatalf("native page review: %d %s", inline.Code, inline.Body)
	}
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"readable_work":false,"comments":[]}`}, nil
	}
	reply = sessionRequest(mux, http.MethodPost, path, "{}")
	if reply.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank worksheet got %d: %s", reply.Code, reply.Body)
	}
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unreadable worksheet left a bundle: %v (%v)", entries, err)
	}
}

func TestReviewHandwritingFromHistoryUsesLatestSavedAttemptWithoutAssistance(t *testing.T) {
	p, mux := sessionFixture(t)
	const title, problem = "Kernel", "Find the kernel of the projection."
	plan := studydata.CoursePlan{Title: "Algebra", Lessons: []studydata.LessonPlan{{ID: "projection", Notes: []studydata.Note{
		{Topic: title, Theory: "The kernel is the preimage of zero.", Tasks: []string{problem}},
	}}}}
	if err := plan.Save(filepath.Join(p.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	p.artifacts = t.TempDir()
	p.native.queue = t.TempDir()
	p.native.renderer = handwritingRenderer(t)
	p.native.exportWorksheet = func(context.Context, string, io.Writer) error {
		t.Fatal("history review tried to export the current worksheet")
		return nil
	}
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"readable_work":true,"comments":[{"page":1,"text":"Good first step."}]}`}, nil
	}
	topic := studyTopic{ID: topicID(title), Title: title}
	task := topicID(problem)
	path := "/api/study/courses/algebra/topics/" + topic.ID + "/tasks/" + task + "/handwriting-review"
	review := func(status int) map[string]any {
		t.Helper()
		reply := sessionRequest(mux, http.MethodPost, path, `{"history":true}`)
		if reply.Code != status {
			t.Fatalf("history review returned %d, want %d: %s", reply.Code, status, reply.Body)
		}
		var result map[string]any
		if err := json.Unmarshal(reply.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	review(http.StatusNotFound)
	store := p.study.store
	subject := topic.subject("algebra", plan.Title, task)
	const prefix = "ink-12345678901234567890"
	if _, err := store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: prefix + strings.Repeat("a", 44), Answer: "Handwritten answer", Correct: true,
	}, time.Now().AddDate(0, 0, -2)); err != nil {
		t.Fatal(err)
	}
	review(http.StatusNotFound)
	folder := filepath.Join(p.artifacts, "algebra", topic.ID, task)
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	const source = "%PDF-1.7\nHandwriting from the accepted attempt"
	if err := os.WriteFile(filepath.Join(folder, prefix+".pdf"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	checkSavedPDF := func() {
		t.Helper()
		result := review(http.StatusOK)
		bundle, _ := result["bundle"].(string)
		captured, err := os.ReadFile(filepath.Join(folder, bundle, "worksheet.pdf"))
		if err != nil || string(captured) != source {
			t.Fatalf("history review used %q (%v)", captured, err)
		}
	}
	checkSavedPDF()
	assessment, err := store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "typed-review", Answer: "New solution", Correct: true,
	}, time.Now())
	if err != nil || assessment.Assisted {
		t.Fatalf("history review changed assistance for the next attempt: %+v (%v)", assessment, err)
	}
	checkSavedPDF()
}

func handwritingRenderer(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	file, err := os.Create(filepath.Join(directory, "fixture.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, 12, 20))); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(directory, "render-page")
	const render = "#!/bin/sh\nprintf '2\\n' >&2\ncat \"$(dirname \"$0\")/fixture.png\"\n"
	if err := os.WriteFile(script, []byte(render), 0700); err != nil {
		t.Fatal(err)
	}
	return script
}
