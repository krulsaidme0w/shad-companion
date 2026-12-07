package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

var testExamProblems = []pastExamProblem{
	{Course: examArchiveID, Topic: linearAlgebra, Year: 2000, Variant: "Fixture", Number: 1,
		Prompt: "Let x=y-3. Find x-y.", Rubric: "Subtract y from each side.", URL: "https://shad.yandex.ru/"},
	{Course: examArchiveID, Topic: linearAlgebra, Year: 2000, Variant: "Fixture", Number: 2,
		Prompt: "What is the rank of the zero matrix?", Rubric: "Its image has dimension zero.", URL: "https://shad.yandex.ru/"},
}

func TestLocalExamArchiveWorksWithoutDownloadedPlans(t *testing.T) {
	store, err := studydata.Open("")
	if err != nil {
		t.Fatal(err)
	}
	planner := coursePlanner{directory: t.TempDir(), study: studyService{store: store}, curriculum: authoredCurriculum{Exams: testExamProblems}}
	plan, err := planner.readPlan(examArchiveID)
	if err != nil {
		t.Fatal(err)
	}
	topics := planner.topics(examArchiveID, plan, time.Now())
	keys := map[string]bool{}
	for _, topic := range topics {
		if topic.Theory != "" || topic.Definition != "" || topic.Derivation != "" || topic.Example != "" {
			t.Fatalf("the exam archive exposed theory for %s", topic.Title)
		}
		for _, task := range topic.Tasks {
			if task.Exam == nil || task.Exam.rubric == "" || keys[task.WorksheetKey] {
				t.Fatalf("missing reference or duplicate worksheet for %s", task.ID)
			}
			keys[task.WorksheetKey] = true
			_, resolved, subject, found := planner.worksheetTask(task.WorksheetKey)
			if !found || resolved.ID != task.ID || subject.CourseID != examArchiveID {
				t.Fatalf("worksheet did not resolve: %s", task.WorksheetKey)
			}
			public, err := json.Marshal(task)
			if err != nil || strings.Contains(string(public), task.Exam.rubric) || strings.Contains(string(public), "rubric") {
				t.Fatalf("private grading reference leaked in task JSON: %v", err)
			}
		}
	}
	if len(topics) != 5 || len(keys) != len(testExamProblems) {
		t.Fatalf("wrong archive coverage: %d topics, %d distinct worksheets", len(topics), len(keys))
	}
}

func TestExamArchiveReferenceReachesBothGraders(t *testing.T) {
	var topic studyTopic
	topic.Title = linearAlgebra
	topic.addPastExams(examArchiveID, testExamProblems)
	if len(topic.Tasks) == 0 {
		t.Fatal("no archive problems")
	}
	task := topic.Tasks[0]
	probe := func(prompt string) {
		t.Helper()
		if !strings.Contains(prompt, task.Exam.rubric) || !strings.Contains(prompt, "Do not write out") {
			t.Fatal("grader did not receive the private reference and feedback instruction")
		}
	}
	const reply = `{"readable_work":true,"correct":true,"answer":"a=-3","feedback":"The row relation is valid."}`
	planner := coursePlanner{study: studyService{ask: func(_ context.Context, _ catalog.Material, prompt string) (assistant.Answer, error) {
		probe(prompt)
		return assistant.Answer{Text: reply}, nil
	}}}
	planner.native.inspect = func(_ context.Context, _ catalog.Material, prompt string, _ []string) (assistant.Answer, error) {
		probe(prompt)
		return assistant.Answer{Text: reply}, nil
	}
	request := httptest.NewRequest("POST", "/", nil)
	if attempt := (studydata.Assessment{Answer: "a=-3"}); !planner.gradeTopicAnswer(httptest.NewRecorder(), request, topic, task, &attempt) || !attempt.Correct {
		t.Fatal("typed answer did not grade")
	}
	if attempt, ok := planner.native.gradeNativeWriting(httptest.NewRecorder(), request, topic, task, []string{"page.png"}); !ok || !attempt.Correct {
		t.Fatal("handwritten answer did not grade")
	}
}
