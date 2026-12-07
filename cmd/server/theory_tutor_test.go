package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestTheoryDialogueRemembersTypedAndMarkedQuestions(t *testing.T) {
	p, mux, exerciseKey, _ := nativeAttemptFixture(t, nil)
	topic := topicID(nativeTestTopic)
	path := "/api/study/courses/algebra/topics/" + topic + "/theory-question"
	decode := func(response *httptest.ResponseRecorder, length int) theoryDialogue {
		t.Helper()
		var result theoryDialogue
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != http.StatusOK ||
			!worksheetKeyPattern.MatchString(result.Worksheet) || result.Worksheet == exerciseKey || result.Turns == nil ||
			len(result.Turns) != length {
			t.Fatalf("theory dialogue: HTTP %d, %s (%v)", response.Code, response.Body, err)
		}
		return result
	}
	initial := decode(sessionRequest(mux, http.MethodGet, path, ""), 0)
	if initial.Worksheet != topicID("algebra/"+topic+"/theory") {
		t.Fatalf("unexpected theory worksheet: %q", initial.Worksheet)
	}
	p.worksheetEpoch = "new-study-session"
	newKey := decode(sessionRequest(mux, http.MethodGet, path, ""), 0).Worksheet
	if initial.Worksheet == newKey {
		t.Fatal("worksheet key survived a reset epoch")
	}
	p.study.ask = func(_ context.Context, material catalog.Material, prompt string) (assistant.Answer, error) {
		if material.Context != nativeTestTheory || !strings.Contains(prompt, "What is a preimage?") {
			t.Fatalf("missing typed question or lesson context: %+v, %s", material, prompt)
		}
		return assistant.Answer{Text: `{"answer":"The inputs that map to a chosen output."}`}, nil
	}
	typed := decode(sessionRequest(mux, http.MethodPost, path, `{"question":"What is a preimage?"}`), 1)
	if typed.Turns[0].Question != "What is a preimage?" || typed.Turns[0].WorksheetPDF != "" {
		t.Fatalf("unexpected saved typed turn: %+v", typed.Turns[0])
	}
	if response := sessionRequest(mux, http.MethodPost, path, fmt.Sprintf(`{"worksheet":%q}`, exerciseKey)); response.Code != http.StatusBadRequest {
		t.Fatalf("exercise was accepted as theory worksheet: HTTP %d", response.Code)
	}
	p.native.exportWorksheet = func(_ context.Context, key string, out io.Writer) error {
		if key != newKey {
			t.Fatalf("exported the wrong worksheet key: %s", key)
		}
		_, err := io.WriteString(out, "%PDF-1.7\nTheory marks")
		return err
	}
	visionResponse := `{"answer":"","marked_excerpt":""}`
	p.native.inspect = func(_ context.Context, _ catalog.Material, prompt string, pages []string) (assistant.Answer, error) {
		if len(pages) != 2 || !strings.Contains(prompt, "What is a preimage?") {
			t.Fatalf("missing dialogue and worksheet pages: %s, %v", prompt, pages)
		}
		return assistant.Answer{Text: visionResponse}, nil
	}
	input := fmt.Sprintf(`{"worksheet":%q}`, newKey)
	if response := sessionRequest(mux, http.MethodPost, path, input); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unmarked worksheet was accepted: HTTP %d %s", response.Code, response.Body)
	}
	decode(sessionRequest(mux, http.MethodGet, path, ""), 1)
	visionResponse = `{"answer":"Zero is an output value.","marked_excerpt":"preimage of zero"}`
	marked := decode(sessionRequest(mux, http.MethodPost, path, input), 2)
	turn := marked.Turns[1]
	if turn.Question != "preimage of zero" || !worksheetName.MatchString(turn.WorksheetPDF) {
		t.Fatalf("unexpected saved marked turn: %+v", turn)
	}
	persisted, err := studydata.Open(filepath.Join(p.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = persisted
	reopened := decode(sessionRequest(mux, http.MethodGet, path, ""), 2)
	if reopened.Turns[1].Answer != turn.Answer || reopened.Turns[1].WorksheetPDF != turn.WorksheetPDF {
		t.Fatalf("marked question was lost on reopening: %+v", reopened.Turns)
	}
	pdf := sessionRequest(mux, http.MethodGet, path+"/"+turn.WorksheetPDF, "")
	if pdf.Code != http.StatusOK || pdf.Body.String() != "%PDF-1.7\nTheory marks" {
		t.Fatalf("saved handwriting was not accessible: HTTP %d %s", pdf.Code, pdf.Body)
	}
	const pageAnswer = `The domain contains the possible inputs \(x\).`
	p.native.inspect = func(_ context.Context, _ catalog.Material, _ string, pages []string) (assistant.Answer, error) {
		if len(pages) != 1 || filepath.Base(pages[0]) != "page-2.png" {
			t.Fatalf("native Ask Tutor did not inspect just the displayed page: %v", pages)
		}
		return assistant.Answer{Text: `{"answer":"The domain contains the possible inputs \\(x\\).","marked_excerpt":"domain?"}`}, nil
	}
	currentPage := fmt.Sprintf(`{"worksheet":%q,"page":2,"font_size":18,"width":430}`, newKey)
	native := decode(sessionRequest(mux, http.MethodPost, path, currentPage), 3)
	if native.Answer != pageAnswer || native.HTML == "" ||
		native.Turns[2].Page != 2 || native.Turns[2].WorksheetPDF == "" {
		t.Fatalf("the page did not get a saved tutor reply: %+v", native)
	}
	for _, page := range []int{1, 2} {
		saved := decode(sessionRequest(mux, http.MethodGet, fmt.Sprintf("%s?page=%d", path, page), ""), 3)
		if (page == 1 && saved.Answer != "") || (page == 2 && saved.Answer != native.Answer) {
			t.Fatalf("unexpected saved reply for page %d: %+v", page, saved)
		}
	}
	unlinked := "ink-" + strings.Repeat("0", 20) + ".pdf"
	if err := os.WriteFile(filepath.Join(p.artifacts, "algebra", topic, "theory", unlinked), []byte("%PDF-1.7\nUnlinked"), 0600); err != nil {
		t.Fatal(err)
	}
	if response := sessionRequest(mux, http.MethodGet, path+"/"+unlinked, ""); response.Code != http.StatusNotFound {
		t.Fatalf("unlinked PDF was accessible: HTTP %d", response.Code)
	}
	archivePath := "/api/study/courses/" + examArchiveID + "/topics/" + topicID(linearAlgebra) + "/theory-question"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if response := sessionRequest(mux, method, archivePath, `{"question":"Help on the archive"}`); response.Code != http.StatusNotFound {
			t.Fatalf("%s archive theory: HTTP %d", method, response.Code)
		}
	}
}
