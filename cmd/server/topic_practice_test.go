package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

func TestTopicPracticePlainAndNoteUseDistinctInputs(t *testing.T) {
	p, mux, _, _ := nativeAttemptFixture(t, nil)
	topic := topicID(nativeTestTopic)
	legacy := p.topicWorksheetKey("algebra", topic, "practice-note")
	note := p.practiceWorksheetKey("algebra", topic)
	if note == legacy || !p.matchesPracticeWorksheet("algebra", topic, legacy) {
		t.Fatal("the revised note would replace an existing worksheet or reject its saved ink")
	}
	reads := 0
	p.native.exportWorksheet = func(_ context.Context, worksheet string, out io.Writer) error {
		if worksheet != note {
			t.Fatalf("exported %q instead of the practice note", worksheet)
		}
		_, err := io.WriteString(out, "%PDF-1.7\nPractice note fixture")
		return err
	}
	p.native.inspect = func(_ context.Context, material catalog.Material, _ string, pages []string) (assistant.Answer, error) {
		if len(pages) == 0 || material.Context != "" {
			t.Fatalf("the practice note inherited a solved problem: %q, %v", material.Context, pages)
		}
		reads++
		return assistant.Answer{Text: `{"focus":"kernel"}`}, nil
	}
	p.study.configured = true
	p.study.ask = func(_ context.Context, _ catalog.Material, prompt string) (assistant.Answer, error) {
		problem := "Give a linear map with a one-dimensional kernel."
		if reads > 0 {
			if !strings.Contains(prompt, `"kernel"`) {
				t.Fatal("the generated practice ignored the note")
			}
			problem = "Compute the kernel of the projection of (x,y,z) onto (x,0,0)."
		}
		return assistant.Answer{Text: fmt.Sprintf(`{"task":%q,"evidence":%q}`, problem, nativeTestTheory)}, nil
	}
	response := sessionRequest(mux, http.MethodGet, "/api/study/courses/algebra/topics/"+topic, "")
	var opened studyTopic
	if err := json.Unmarshal(response.Body.Bytes(), &opened); err != nil || opened.PracticeWorksheet != note {
		t.Fatalf("the topic did not advertise the revised note: %d %v", response.Code, err)
	}
	post := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/study/courses/algebra/topics/"+topic+"/more", strings.NewReader(body))
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	if response := post(`{}`); response.Code != http.StatusCreated || reads != 0 {
		t.Fatalf("plain practice tried to read handwriting: HTTP %d %s", response.Code, response.Body)
	}
	if response := post(fmt.Sprintf(`{"worksheet":%q}`, p.theoryWorksheetKey("algebra", topic))); response.Code != http.StatusBadRequest || reads != 0 {
		t.Fatalf("the unrelated theory sheet was accepted: HTTP %d %s", response.Code, response.Body)
	}
	if response := post(fmt.Sprintf(`{"worksheet":%q}`, note)); response.Code != http.StatusCreated || reads != 1 {
		t.Fatalf("the practice note did not produce an exercise: HTTP %d %s", response.Code, response.Body)
	}
}

func TestTopicPracticeGeneratesFromSavedTheoryAndWorksheetFocus(t *testing.T) {
	p, mux, key, _ := nativeAttemptFixture(t, nil)
	const generated = "Find the kernel of the projection of (x,y,z) onto (x,0,0)."
	work := 0
	p.native.inspect = func(_ context.Context, material catalog.Material, _ string, pages []string) (assistant.Answer, error) {
		if len(pages) != 2 || material.Context != nativeTestProblem {
			t.Fatalf("unexpected worksheet context: %q, %v", material.Context, pages)
		}
		work++
		return assistant.Answer{Text: `{"focus":"kernel"}`}, nil
	}
	p.study.configured = true
	p.study.ask = func(_ context.Context, material catalog.Material, prompt string) (assistant.Answer, error) {
		if !strings.Contains(material.Context, nativeTestTheory) ||
			!strings.Contains(prompt, nativeTestProblem) || !strings.Contains(prompt, `"kernel"`) {
			t.Fatalf("extra practice did not use both the local theory and worksheet focus: %q, %q", material.Context, prompt)
		}
		return assistant.Answer{Text: fmt.Sprintf(`{"task":%q,"evidence":%q}`, generated, nativeTestTheory)}, nil
	}
	path := "/api/study/courses/algebra/topics/" + topicID(nativeTestTopic)
	post := func(sheet string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, path+"/more", strings.NewReader(
			fmt.Sprintf(`{"task_id":%q,"worksheet":%q}`, topicID(nativeTestProblem), sheet)))
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	if response := post(strings.Repeat("a", 24)); response.Code != http.StatusBadRequest || work != 0 {
		t.Fatalf("unrelated worksheet reached the tutor: HTTP %d", response.Code)
	}
	if response := post(key); response.Code != http.StatusCreated || work != 1 {
		t.Fatalf("focused practice was not saved: HTTP %d %s", response.Code, response.Body)
	}
	if response := post(key); response.Code != http.StatusNotFound {
		t.Fatalf("a repeated problem was accepted: HTTP %d %s", response.Code, response.Body)
	}
	response := sessionRequest(mux, http.MethodGet, path, "")
	var topic studyTopic
	if err := json.Unmarshal(response.Body.Bytes(), &topic); err != nil || len(topic.Tasks) != 2 {
		t.Fatalf("the topic did not contain exactly one extra problem: HTTP %d %v", response.Code, err)
	}
	problem := topic.Tasks[0]
	if problem.Prompt != generated || problem.Origin != "generated" || !problem.Extra || problem.Source != nil ||
		problem.WorksheetKey == "" || topic.ExamEvidence.Problems != 0 {
		t.Fatalf("generated problem had the wrong provenance: %+v", problem)
	}
	if _, total := topicProgress("algebra", topic); total != 1 {
		t.Fatalf("extra practice changed course completion: total=%d", total)
	}
}
