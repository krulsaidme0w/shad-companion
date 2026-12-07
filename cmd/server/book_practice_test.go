package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestTopicAddsOneTextbookProblemWithItsOriginalPDFPage(t *testing.T) {
	extractor, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	p, mux := sessionFixture(t)
	p.books = studydata.Finder{Directory: filepath.Join(p.directory, "books"), Extractor: extractor}
	const title = "Телескопические суммы"
	const exact = "Exercise 2. Find the sum of the telescoping series."
	pdf := planTestPDF([]string{"Exercise 1. Find the period of the trigonometric function."}, []string{exact})
	if err := p.books.SavePDF(studydata.PDF{Route: "Textbook with spaces.pdf"}, pdf); err != nil {
		t.Fatal(err)
	}
	plan := studydata.CoursePlan{Title: "Analysis", Lessons: []studydata.LessonPlan{{
		ID: "sums", Notes: []studydata.Note{{Topic: title}},
	}}}
	if err := plan.Save(filepath.Join(p.directory, "analysis.json")); err != nil {
		t.Fatal(err)
	}
	path := "/api/study/courses/analysis/topics/" + topicID(title)
	if res := sessionRequest(mux, http.MethodPost, path+"/more", "{}"); res.Code != http.StatusCreated {
		t.Fatalf("add practice: HTTP %d: %s", res.Code, res.Body)
	}
	if res := sessionRequest(mux, http.MethodPost, path+"/more", "{}"); res.Code != http.StatusNotFound {
		t.Fatalf("duplicate practice: HTTP %d: %s", res.Code, res.Body)
	}
	store, err := studydata.Open(filepath.Join(p.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = store
	res := sessionRequest(mux, http.MethodGet, path, "")
	var topic studyTopic
	if err := json.Unmarshal(res.Body.Bytes(), &topic); err != nil || len(topic.Tasks) != 1 || !topic.BookPractice {
		t.Fatalf("read topic: HTTP %d %s: %v", res.Code, res.Body, err)
	}
	task := topic.Tasks[0]
	if task.Prompt != exact || task.Source == nil || task.Source.Number != 2 || task.Origin != "book" ||
		task.WorksheetKey == "" || topic.ExamEvidence.Problems != 0 {
		t.Fatalf("wrong textbook result: %+v", task)
	}
	res = sessionRequest(mux, http.MethodGet, task.Source.Route, "")
	if res.Code != http.StatusOK || res.Body.String() != string(pdf) || !strings.Contains(res.Header().Get("Content-Type"), "application/pdf") {
		t.Fatalf("serve textbook: HTTP %d %v", res.Code, res.Header())
	}
}

func TestReviewedTextbookStarterAndMoreUseTheSameEdition(t *testing.T) {
	book := practiceBook{
		PDF:   studydata.PDF{Route: "OpenStax - Calculus Volume 2.pdf", Title: "Calculus Volume 2"},
		route: "/api/study/books/book-fixture.pdf",
		size:  47350759,
	}
	topic := studyTopic{Title: "Телескопические суммы"}
	topic.addBookStarter([]practiceBook{book})
	if len(topic.Tasks) != 1 || topic.Tasks[0].Origin != "book" || topic.Tasks[0].Exam != nil ||
		topic.Tasks[0].Source == nil || !strings.HasSuffix(topic.Tasks[0].Source.Title, "#112") ||
		topic.Tasks[0].Source.Number != 418 {
		t.Fatalf("starter = %+v", topic.Tasks)
	}
	planner := coursePlanner{}
	result := planner.findBookProblem(context.Background(), topic, []practiceBook{book}, "")
	if result.Origin != "book" || result.Task == topic.Tasks[0].Prompt || result.Reference == nil ||
		result.Reference.Route != book.route || !strings.HasSuffix(result.Reference.Title, "#113") {
		t.Fatalf("next reviewed exercise = %+v", result)
	}
	book.size++
	if problems := reviewedBookProblems([]practiceBook{book}, topic.Title); len(problems) != 0 {
		t.Fatalf("different edition matched the starter data: %+v", problems)
	}
}
