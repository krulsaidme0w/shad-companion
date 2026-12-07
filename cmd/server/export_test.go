package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/config"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestExportStudyIncludesOnlyStudyStateAndScopedWorksheets(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Settings{StudyFile: filepath.Join(dir, "study.json"), DownloadDir: filepath.Join(dir, "downloads")}
	store, err := studydata.Open(cfg.StudyFile)
	if err != nil {
		t.Fatal(err)
	}
	topic := studyTopic{ID: topicID("Ядро"), Title: "Ядро"}
	task := topicID("Найдите ядро.")
	if err := store.SaveNotes(topic.subject("algebra", "Алгебра", ""), "Моё определение"); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 29, 15, 0, 0, 0, time.UTC)
	subject := topic.subject("algebra", "Алгебра", task)
	if _, err := store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "attempt", Answer: "Моё решение", Feedback: "Верно", Correct: true,
	}, at); err != nil {
		t.Fatal(err)
	}
	const committedInk = "ink-12345678901234567890.pdf"
	const orphanInk = "ink-01234567890123456789.pdf"
	if _, err := store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "ink-12345678901234567890" + strings.Repeat("a", 44), Correct: true,
	}, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	plan := studydata.CoursePlan{Title: "Алгебра", Lessons: []studydata.LessonPlan{
		{ID: "lecture", Notes: []studydata.Note{{Topic: "Ядро", Tasks: []string{"Найдите ядро."}}}},
	}}
	if err := plan.Save(filepath.Join(dir, "plans", "algebra.json")); err != nil {
		t.Fatal(err)
	}
	const worksheet = "worksheet-12345678901234567890.pdf"
	pdf := filepath.Join(dir, "artifacts", "algebra", topic.ID, task, worksheet)
	if err := os.MkdirAll(filepath.Dir(pdf), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdf, []byte("%PDF-worksheet"), 0600); err != nil {
		t.Fatal(err)
	}
	const review = "review-01234567890123456789.pdf"
	if err := os.WriteFile(filepath.Join(filepath.Dir(pdf), review), []byte("%PDF-review"), 0600); err != nil {
		t.Fatal(err)
	}
	otherTask := filepath.Join(dir, "artifacts", "algebra", topic.ID, topicID("Другая задача."))
	if err := os.MkdirAll(otherTask, 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		filepath.Join(filepath.Dir(pdf), committedInk): "%PDF-committed",
		filepath.Join(filepath.Dir(pdf), orphanInk):    "%PDF-uncommitted",
		filepath.Join(otherTask, committedInk):         "%PDF-wrong-task",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.env"), []byte("OPENAI_API_KEY=fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cfg.DownloadDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.DownloadDir, "lecture.pdf"), []byte("%PDF-original"), 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := exportStudy(cfg, &output); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	reader := tar.NewReader(&output)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = string(data)
	}
	topicDir := "courses/algebra/topics/" + topic.ID
	taskDir := topicDir + "/tasks/" + task
	if len(files) != 8 || files[taskDir+"/"+worksheet] != "%PDF-worksheet" ||
		files[taskDir+"/"+review] != "%PDF-review" || !strings.Contains(files[taskDir+"/README.md"], review) ||
		files[taskDir+"/"+committedInk] != "%PDF-committed" || !strings.Contains(files[taskDir+"/README.md"], committedInk) ||
		strings.Contains(files[taskDir+"/README.md"], orphanInk) ||
		!strings.Contains(files[taskDir+"/README.md"], "Моё решение") ||
		!strings.Contains(files[topicDir+"/README.md"], "Моё определение") ||
		!strings.Contains(files["README.md"], "| 2026-11-29 | 2 | 2 |") {
		t.Fatalf("unexpected export: %+v", files)
	}
}
