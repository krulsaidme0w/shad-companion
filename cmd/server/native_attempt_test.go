package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

const nativeTestTopic = "Projection"
const nativeTestTheory = "The kernel is the preimage of zero."
const nativeTestProblem = "Find the kernel of the projection."

func TestNativeQuizValidatesMarksAndRetriesTheSameAttempt(t *testing.T) {
	quiz := studydata.QuizQuestion{ID: "entry", Prompt: "Find the image of the origin.",
		Choices: []string{"The zero vector", "A basis vector"}, CorrectChoice: 0, Feedback: `By linearity, \(T(0)=0\).`}
	p, mux, key, subject := nativeAttemptFixture(t, &quiz)

	response := `{"clear":true,"marked":[]}`
	calls := 0
	p.native.inspect = func(_ context.Context, material catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		calls++
		if len(images) != 2 || material.Context != "" || strings.Contains(prompt, quiz.Prompt) ||
			strings.Contains(prompt, quiz.Feedback) || !strings.Contains(prompt, quiz.Choices[0]) ||
			!strings.Contains(prompt, quiz.Choices[1]) {
			t.Fatalf("unexpected mark recognition input: %+v, %s, %v", material, prompt, images)
		}
		return assistant.Answer{Text: response}, nil
	}
	for _, invalid := range []string{
		`{"clear":true,"marked":[]}`,
		`{"clear":true,"marked":["A","B"]}`,
		`{"clear":false,"marked":["B"]}`,
		`{"clear":true,"marked":["C"]}`,
	} {
		response = invalid
		reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeAttemptInput(key, 1, false))
		if reply.Code != http.StatusUnprocessableEntity || len(p.study.store.Record(subject).TopicAttempts) != 0 {
			t.Fatalf("invalid mark %s: HTTP %d, %s", invalid, reply.Code, reply.Body)
		}
	}
	response = `{"clear":true,"marked":["B"]}`
	token := previewNativeQuiz(t, mux, key, true, "B")
	record := p.study.store.Record(subject)
	if len(record.TopicAttempts) != 0 || record.PendingNativeFeedback != nil || !record.ReviewAt.IsZero() {
		t.Fatalf("quiz preview changed progress: %+v", record)
	}
	if entries, err := os.ReadDir(p.artifacts); err != nil || len(entries) != 0 {
		t.Fatalf("quiz preview created artifacts: %v (%v)", entries, err)
	}
	callsBeforeConfirm := calls
	var result struct {
		Submitted bool
		Correct   *bool
		Answer    string
		Feedback  string
		Comments  []handwritingComment
		HTML      string
		ReviewAt  time.Time `json:"review_at"`
	}
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(key, 1, token))
	if err := json.Unmarshal(reply.Body.Bytes(), &result); err != nil || reply.Code != http.StatusOK ||
		!result.Submitted || result.Correct == nil || *result.Correct || result.Answer != quiz.Choices[1] ||
		result.Feedback != quiz.Feedback || len(result.Comments) != 1 || result.HTML == "" || result.ReviewAt.IsZero() ||
		calls != callsBeforeConfirm {
		t.Fatalf("quiz result: HTTP %d, %s (%v)", reply.Code, reply.Body, err)
	}
	confirmationBody := reply.Body.String()
	attempts := p.study.store.Record(subject).TopicAttempts
	if len(attempts) != 1 || !strings.HasPrefix(attempts[0].ExerciseID, "ink-") || attempts[0].Phase != "challenge" ||
		attempts[0].Correct || attempts[0].Feedback != quiz.Feedback || attempts[0].WorksheetKey != key {
		t.Fatalf("recorded attempts: %+v", attempts)
	}
	worksheet := filepath.Join(p.artifacts, "algebra", topicID(nativeTestTopic), topicID(quiz.ID+quiz.Prompt),
		attempts[0].ExerciseID[:24]+".pdf")
	if data, err := os.ReadFile(worksheet); err != nil || !worksheetName.MatchString(filepath.Base(worksheet)) ||
		string(data) != "%PDF-1.7\nWorksheet fixture" {
		t.Fatalf("worksheet snapshot %q: %q (%v)", worksheet, data, err)
	}
	reply = sessionRequest(mux, http.MethodGet, "/api/study/courses/algebra/topics/"+topicID(nativeTestTopic), "")
	var topic studyTopic
	if err := json.Unmarshal(reply.Body.Bytes(), &topic); err != nil || reply.Code != http.StatusOK || topic.ChallengeID != "" ||
		len(topic.Tasks) == 0 || len(topic.Tasks[0].Attempts) != 1 || topic.Tasks[0].Attempts[0].ExerciseID != attempts[0].ExerciseID {
		t.Fatalf("Companion did not see the submitted challenge: HTTP %d, %s (%v)", reply.Code, reply.Body, err)
	}
	callsBeforeRetry := calls
	reply = sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(key, 1, token))
	result.Answer = ""
	if err := json.Unmarshal(reply.Body.Bytes(), &result); err != nil || reply.Code != http.StatusOK ||
		reply.Body.String() != confirmationBody || calls != callsBeforeRetry || len(p.study.store.Record(subject).TopicAttempts) != 1 {
		t.Fatalf("retry was not idempotent: HTTP %d, %s, %d model calls (%v)", reply.Code, reply.Body, calls, err)
	}
}

func previewNativeQuiz(t *testing.T, mux *http.ServeMux, key string, submit bool, choice string) string {
	t.Helper()
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeAttemptInput(key, 1, submit))
	var fields map[string]any
	if err := json.Unmarshal(reply.Body.Bytes(), &fields); err != nil || reply.Code != http.StatusOK {
		t.Fatalf("quiz preview: HTTP %d, %s (%v)", reply.Code, reply.Body, err)
	}
	token, _ := fields["confirmation"].(string)
	if token == "" || len(fields) != 3 || fields["choice"] != choice || fields["submitted"] != false {
		t.Fatalf("preview should only report the selected letter and confirmation token: %s", reply.Body)
	}
	return token
}

func nativeConfirmInput(key string, page int, token string) string {
	return fmt.Sprintf(`{"worksheet":%q,"page":%d,"confirmation":%q}`, key, page, token)
}

func TestNativeQuizDueAttemptUsesReviewPhase(t *testing.T) {
	quiz := studydata.QuizQuestion{ID: "entry", Prompt: "Find the image of the origin.",
		Choices: []string{"The zero vector", "A basis vector"}, CorrectChoice: 0}
	p, mux, key, subject := nativeAttemptFixture(t, &quiz)
	if _, err := p.study.store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "older", Correct: true, Phase: "challenge", WorksheetKey: key,
	}, time.Now().AddDate(0, 0, -2)); err != nil {
		t.Fatal(err)
	}
	topicReply := sessionRequest(mux, http.MethodGet, "/api/study/courses/algebra/topics/"+topicID(nativeTestTopic), "")
	var topic studyTopic
	if err := json.Unmarshal(topicReply.Body.Bytes(), &topic); err != nil || topicReply.Code != http.StatusOK ||
		len(topic.Tasks) == 0 || !topic.Tasks[0].Due || topic.Tasks[0].WorksheetKey == key {
		t.Fatalf("due quiz did not receive a fresh worksheet: HTTP %d, %s (%v)", topicReply.Code, topicReply.Body, err)
	}
	reviewKey := topic.Tasks[0].WorksheetKey
	p.native.exportWorksheet = func(_ context.Context, worksheet string, out io.Writer) error {
		if worksheet != reviewKey {
			t.Fatalf("exported worksheet %q, expected %q", worksheet, reviewKey)
		}
		_, err := io.WriteString(out, "%PDF-1.7\nWorksheet fixture")
		return err
	}
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"clear":true,"marked":["A"]}`}, nil
	}
	stale := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeAttemptInput(key, 1, false))
	if stale.Code != http.StatusConflict {
		t.Fatalf("old worksheet entered a new review: HTTP %d, %s", stale.Code, stale.Body)
	}
	token := previewNativeQuiz(t, mux, reviewKey, false, "A")
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(reviewKey, 1, token))
	record := p.study.store.Record(subject)
	if reply.Code != http.StatusOK || record.Last == nil || !record.Last.Correct || record.Last.Assisted ||
		record.Last.Phase != "review" || !record.ReviewAt.After(time.Now()) || len(record.TopicAttempts) != 2 {
		t.Fatalf("due quiz: HTTP %d, %s, %+v", reply.Code, reply.Body, record)
	}
	if _, err := p.study.store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "another-round", Correct: true, Phase: "review",
	}, record.ReviewAt); err != nil {
		t.Fatal(err)
	}
	// An exact retry resolves through persisted attempts after the original review key expires.
	reopened, err := studydata.Open(filepath.Join(p.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = reopened
	p.native.confirmations = nativeConfirmations{}
	retry := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(reviewKey, 1, token))
	if retry.Code != http.StatusOK || retry.Body.String() != reply.Body.String() ||
		len(p.study.store.Record(subject).TopicAttempts) != 3 {
		t.Fatalf("historical quiz retry: HTTP %d, %s", retry.Code, retry.Body)
	}
}

func TestConcurrentNativeQuizConfirmationsRecordOneAttempt(t *testing.T) {
	quiz := studydata.QuizQuestion{ID: "entry", Prompt: "Find the image of the origin.",
		Choices: []string{"The zero vector", "A basis vector"}, CorrectChoice: 0}
	p, mux, key, subject := nativeAttemptFixture(t, &quiz)
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"clear":true,"marked":["A"]}`}, nil
	}
	token := previewNativeQuiz(t, mux, key, false, "A")
	p.native.inspect = nil
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			results <- sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(key, 1, token))
		}()
	}
	first, second := <-results, <-results
	if first.Code != http.StatusOK || second.Code != http.StatusOK || first.Body.String() != second.Body.String() ||
		len(p.study.store.Record(subject).TopicAttempts) != 1 {
		t.Fatalf("parallel confirmations returned HTTP %d, %s and HTTP %d, %s", first.Code, first.Body, second.Code, second.Body)
	}
}

func TestNativeQuizConfirmationRejectsChangedInkAndPage(t *testing.T) {
	quiz := studydata.QuizQuestion{ID: "entry", Prompt: "Find the image of the origin.",
		Choices: []string{"The zero vector", "A basis vector"}, CorrectChoice: 0}
	p, mux, key, subject := nativeAttemptFixture(t, &quiz)
	const endpoint = "/api/native/review-page"
	calls := 0
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		calls++
		if calls == 1 {
			return assistant.Answer{Text: `{"clear":true,"marked":["B"]}`}, nil
		}
		return assistant.Answer{Text: `{"clear":true,"marked":["A"]}`}, nil
	}
	token := previewNativeQuiz(t, mux, key, false, "B")
	wrongPage := sessionRequest(mux, http.MethodPost, endpoint, nativeConfirmInput(key, 2, token))
	if wrongPage.Code != http.StatusConflict {
		t.Fatalf("wrong page confirmation: HTTP %d, %s", wrongPage.Code, wrongPage.Body)
	}
	raster := image.NewGray(image.Rect(0, 0, 12, 20))
	raster.SetGray(4, 5, color.Gray{Y: 255})
	file, err := os.Create(filepath.Join(filepath.Dir(p.native.renderer), "fixture.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, raster); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	changedInk := sessionRequest(mux, http.MethodPost, endpoint, nativeConfirmInput(key, 1, token))
	if changedInk.Code != http.StatusConflict || calls != 1 || len(p.study.store.Record(subject).TopicAttempts) != 0 {
		t.Fatalf("changed ink confirmation: HTTP %d, %s, %d model calls", changedInk.Code, changedInk.Body, calls)
	}
	nextToken := previewNativeQuiz(t, mux, key, false, "A")
	superseded := sessionRequest(mux, http.MethodPost, endpoint, nativeConfirmInput(key, 1, token))
	if superseded.Code != http.StatusGone {
		t.Fatalf("superseded confirmation: HTTP %d, %s", superseded.Code, superseded.Body)
	}
	confirmed := sessionRequest(mux, http.MethodPost, endpoint, nativeConfirmInput(key, 1, nextToken))
	record := p.study.store.Record(subject)
	if confirmed.Code != http.StatusOK || calls != 2 || len(record.TopicAttempts) != 1 || !record.TopicAttempts[0].Correct {
		t.Fatalf("updated ink confirmation: HTTP %d, %s, %d model calls, %+v", confirmed.Code, confirmed.Body, calls, record)
	}
}

func TestNativeQuizConfirmationRejectsCompletedRound(t *testing.T) {
	quiz := studydata.QuizQuestion{ID: "entry", Prompt: "Find the image of the origin.",
		Choices: []string{"The zero vector", "A basis vector"}, CorrectChoice: 0}
	p, mux, key, subject := nativeAttemptFixture(t, &quiz)
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"clear":true,"marked":["A"]}`}, nil
	}
	token := previewNativeQuiz(t, mux, key, false, "A")
	if _, err := p.study.store.AssessTopic(subject, studydata.Assessment{
		ExerciseID: "typed", Correct: true, Phase: "challenge",
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(key, 1, token))
	if reply.Code != http.StatusConflict || len(p.study.store.Record(subject).TopicAttempts) != 1 {
		t.Fatalf("stale quiz confirmation: HTTP %d, %s", reply.Code, reply.Body)
	}
}

func TestNativeWrittenGradeUsesWholeWorksheetAndCountsPriorFeedbackAsAssisted(t *testing.T) {
	p, mux, key, subject := nativeAttemptFixture(t, nil)
	studyFile := filepath.Join(t.TempDir(), "study.json")
	store, err := studydata.Open(studyFile)
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = store
	p.native.inspect = func(_ context.Context, material catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		if material.Context != nativeTestTheory || !strings.Contains(prompt, nativeTestProblem) {
			t.Fatalf("unexpected worksheet context: %+v, %s", material, prompt)
		}
		if len(images) == 1 && filepath.Base(images[0]) == "page-2.png" {
			return assistant.Answer{Text: `{"readable_work":true,"comments":[{"page":2,"text":"Check which component is zero."}]}`}, nil
		}
		if len(images) != 2 {
			t.Fatalf("expected the whole worksheet: %v", images)
		}
		return assistant.Answer{Text: `{"readable_work":true,"correct":true,"answer":"x = 0","feedback":"The first component must be zero."}`}, nil
	}
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page",
		fmt.Sprintf(`{"worksheet":%q,"page":2,"anchor":{"x":310,"y":240}}`, key))
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), `"submitted":false`) ||
		len(p.study.store.Record(subject).TopicAttempts) != 0 {
		t.Fatalf("page preview: HTTP %d, %s", reply.Code, reply.Body)
	}
	reply = sessionRequest(mux, http.MethodPost, "/api/native/review-page",
		fmt.Sprintf(`{"worksheet":%q,"page":2,"submit":true,"anchor":{"x":310,"y":280}}`, key))
	attempts := p.study.store.Record(subject).TopicAttempts
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), `"submitted":true`) ||
		len(attempts) != 1 || !attempts[0].Correct || attempts[0].Answer != "x = 0" ||
		attempts[0].Phase != "practice" || !attempts[0].Assisted || p.study.store.Record(subject).Streak != 0 {
		t.Fatalf("written grade: HTTP %d, %s, %+v", reply.Code, reply.Body, attempts)
	}
	store, err = studydata.Open(studyFile)
	if err != nil {
		t.Fatal(err)
	}
	p.study.store = store
	details := sessionRequest(mux, http.MethodGet, "/api/native/worksheet?worksheet="+key+"&page=2", "")
	if details.Code != http.StatusOK || !strings.Contains(details.Body.String(), `"percent":100`) ||
		!strings.Contains(details.Body.String(), `"text":"Check which component is zero.","anchor":{"x":310,"y":240}`) ||
		!strings.Contains(details.Body.String(), `"text":"The first component must be zero.","anchor":{"x":310,"y":280}`) {
		t.Fatalf("reopened page: HTTP %d, %s", details.Code, details.Body)
	}
	other := sessionRequest(mux, http.MethodGet, "/api/native/worksheet?worksheet="+key+"&page=1", "")
	if other.Code != http.StatusOK || strings.Contains(other.Body.String(), "component") {
		t.Fatalf("feedback leaked to a different page: HTTP %d, %s", other.Code, other.Body)
	}
}

func TestNativeWrittenGradeRefusesUnreadableWork(t *testing.T) {
	p, mux, key, subject := nativeAttemptFixture(t, nil)
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"readable_work":false,"correct":false}`}, nil
	}
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeAttemptInput(key, 1, true))
	if reply.Code != http.StatusUnprocessableEntity || !strings.Contains(reply.Body.String(), "Rewrite") ||
		len(p.study.store.Record(subject).TopicAttempts) != 0 {
		t.Fatalf("unreadable grade: HTTP %d, %s", reply.Code, reply.Body)
	}
}

func TestExamHintStartsABlankWorksheetAndMarksAttemptAsAssisted(t *testing.T) {
	p, mux, _, _ := nativeAttemptFixture(t, nil)
	p.curriculum.Exams = testExamProblems
	topic := p.topics(examArchiveID, examArchivePlan(), time.Now())[0]
	if len(topic.Tasks) == 0 {
		t.Fatal("missing local exam problem")
	}
	task := topic.Tasks[0]
	p.native.exportWorksheet = func(_ context.Context, key string, dst io.Writer) error {
		if key != task.WorksheetKey {
			t.Fatalf("unexpected worksheet key: %s", key)
		}
		_, err := io.WriteString(dst, "%PDF-1.7\nBlank exam sheet")
		return err
	}
	p.native.inspect = func(_ context.Context, _ catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		if len(images) == 1 && strings.Contains(prompt, "even if the worksheet is blank") {
			return assistant.Answer{Text: `{"readable_work":false,"comments":[{"page":1,"text":"Compare the squared norm of Av with the sum of squares in A."}]}`}, nil
		}
		return assistant.Answer{Text: `{"readable_work":true,"correct":true,"answer":"valid proof","feedback":"Correct."}`}, nil
	}
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page",
		fmt.Sprintf(`{"worksheet":%q,"page":1,"hint":true}`, task.WorksheetKey))
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), "Compare the squared norm") {
		t.Fatalf("hint failed: HTTP %d %s", reply.Code, reply.Body)
	}
	reply = sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeAttemptInput(task.WorksheetKey, 1, true))
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), `"assisted":true`) {
		t.Fatalf("exam attempt overlooked assistance: HTTP %d %s", reply.Code, reply.Body)
	}
	current := p.topics(examArchiveID, examArchivePlan(), time.Now())[0]
	if current.ExamEvidence.Passed != 0 {
		t.Fatal("an exam attempt with a hint was counted as independent")
	}
}

func TestNativeHintUsesNewInkAndRecentHelpForTheSameWorksheet(t *testing.T) {
	p, mux, key, subject := nativeAttemptFixture(t, nil)
	const definition = "The kernel contains exactly the vectors mapped to zero."
	planPath := filepath.Join(p.directory, "algebra.json")
	plan, err := studydata.ReadPlan(planPath)
	if err != nil {
		t.Fatal(err)
	}
	note := &plan.Lessons[0].Notes[0]
	note.Definition = definition
	note.Title, note.First, note.Last = "Linear maps", 21, 22
	note.PDF = "/api/courses/algebra/lessons/projection/pdf/notes.pdf"
	if err := plan.Save(planPath); err != nil {
		t.Fatal(err)
	}
	err = p.study.store.SaveNativeFeedback(subject, 0, time.Time{}, "practice", time.Now(),
		studydata.WorksheetComment{Worksheet: key, Page: 2, Text: "Legacy advice for this worksheet"},
		studydata.WorksheetComment{Worksheet: "another-worksheet", Page: 2, Text: "Unrelated advice"})
	if err != nil {
		t.Fatal(err)
	}
	hints := []string{"Hint one on the kernel", "Hint two explains a preimage", "Hint three uses a tiny example", "Hint four points to Linear maps"}
	calls := 0
	p.native.inspect = func(_ context.Context, material catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		if !strings.Contains(material.Context, definition) || !strings.Contains(prompt, `"Linear maps", pages 21–22`) ||
			strings.Contains(prompt, "Unrelated advice") || len(images) != 1 || filepath.Base(images[0]) != "page-2.png" {
			t.Fatalf("unexpected hint input: %+v, %v, %s", material, images, prompt)
		}
		if calls == 0 && !strings.Contains(prompt, "Legacy advice for this worksheet") {
			t.Fatal("existing worksheet advice was lost")
		}
		for _, earlier := range hints[:calls] {
			if !strings.Contains(prompt, earlier) {
				t.Fatalf("follow-up was missing %q", earlier)
			}
		}
		text := fmt.Sprintf(`{"readable_work":true,"comments":[{"page":2,"text":%q}]}`, hints[calls])
		calls++
		return assistant.Answer{Text: text}, nil
	}
	for _, hint := range hints {
		response := sessionRequest(mux, http.MethodPost, "/api/native/review-page",
			fmt.Sprintf(`{"worksheet":%q,"page":2,"hint":true}`, key))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), hint) {
			t.Fatalf("hint failed: HTTP %d %s", response.Code, response.Body)
		}
	}
	persisted, err := studydata.Open(filepath.Join(p.directory, "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	recent := worksheetHintHistory(persisted.Record(subject), key)
	if len(recent) != 3 || recent[0].Text != hints[1] || recent[2].Text != hints[3] {
		t.Fatalf("unexpected persisted history: %+v", recent)
	}
	details := sessionRequest(mux, http.MethodGet, "/api/native/worksheet?worksheet="+key+"&page=2", "")
	if details.Code != http.StatusOK || !strings.Contains(details.Body.String(), hints[3]) ||
		strings.Contains(details.Body.String(), hints[2]) {
		t.Fatalf("worksheet should show the latest hint: HTTP %d %s", details.Code, details.Body)
	}
}

func TestNativeQuizHintReadsSinglePageWithoutRecordingAnAnswer(t *testing.T) {
	quiz := studydata.QuizQuestion{ID: "entry", Prompt: "Find the image of the origin.",
		Choices: []string{"The zero vector", "A basis vector"}, CorrectChoice: 0}
	p, mux, key, subject := nativeAttemptFixture(t, &quiz)
	p.native.inspect = func(_ context.Context, _ catalog.Material, prompt string, images []string) (assistant.Answer, error) {
		if !strings.Contains(prompt, worksheetHelpSkill) || !strings.Contains(prompt, quiz.Prompt) ||
			len(images) != 1 || filepath.Base(images[0]) != "page-2.png" {
			t.Fatalf("unexpected hint input: %s (%v)", prompt, images)
		}
		return assistant.Answer{Text: `{"readable_work":true,"comments":[{"page":2,"text":"Apply linearity to the sum of two zeros."}]}`}, nil
	}
	reply := sessionRequest(mux, http.MethodPost, "/api/native/review-page",
		fmt.Sprintf(`{"worksheet":%q,"page":2,"hint":true}`, key))
	record := p.study.store.Record(subject)
	if reply.Code != http.StatusOK || len(record.TopicAttempts) != 0 || len(record.WorksheetComments) != 1 ||
		record.WorksheetComments[0].Page != 2 || strings.Contains(reply.Body.String(), "confirmation") {
		t.Fatalf("quiz hint: HTTP %d, %s, %+v", reply.Code, reply.Body, record)
	}
	p.native.inspect = func(context.Context, catalog.Material, string, []string) (assistant.Answer, error) {
		return assistant.Answer{Text: `{"clear":true,"marked":["A"]}`}, nil
	}
	token := previewNativeQuiz(t, mux, key, true, "A")
	reply = sessionRequest(mux, http.MethodPost, "/api/native/review-page", nativeConfirmInput(key, 1, token))
	attempts := p.study.store.Record(subject).TopicAttempts
	if reply.Code != http.StatusOK || len(attempts) != 1 || !attempts[0].Assisted {
		t.Fatalf("quiz checked after hint: HTTP %d, %s, %+v", reply.Code, reply.Body, attempts)
	}
}

func nativeAttemptFixture(t *testing.T, quiz *studydata.QuizQuestion) (*coursePlanner, *http.ServeMux, string, studydata.Subject) {
	t.Helper()
	p, mux := sessionFixture(t)
	note := studydata.Note{Topic: nativeTestTopic, Theory: nativeTestTheory, Tasks: []string{nativeTestProblem}, Challenge: quiz}
	plan := studydata.CoursePlan{Title: "Algebra", Lessons: []studydata.LessonPlan{{ID: "projection", Notes: []studydata.Note{note}}}}
	if err := plan.Save(filepath.Join(p.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	taskID := topicID(nativeTestProblem)
	if quiz != nil {
		taskID = topicID(quiz.ID + quiz.Prompt)
	}
	topic := studyTopic{ID: topicID(nativeTestTopic), Title: nativeTestTopic}
	subject := topic.subject("algebra", plan.Title, taskID)
	key := topicID("algebra/" + topic.ID + "/" + taskID)
	p.native.queue = t.TempDir()
	p.artifacts = t.TempDir()
	p.native.renderer = handwritingRenderer(t)
	p.native.exportWorksheet = func(_ context.Context, worksheet string, out io.Writer) error {
		if worksheet != key {
			t.Fatalf("exported worksheet %q, expected %q", worksheet, key)
		}
		_, err := io.WriteString(out, "%PDF-1.7\nWorksheet fixture")
		return err
	}
	return p, mux, key, subject
}

func nativeAttemptInput(key string, page int, submit bool) string {
	if submit {
		return fmt.Sprintf(`{"worksheet":%q,"page":%d,"submit":true}`, key, page)
	}
	return fmt.Sprintf(`{"worksheet":%q,"page":%d}`, key, page)
}
