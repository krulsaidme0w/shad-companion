package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestLearningCycleDiagnosesAndSavesAssistedPractice(t *testing.T) {
	planner, mux := sessionFixture(t)
	planner.study.configured = true
	const prompt = "Найдите ядро проекции."
	const draft = "Начинаю с образа вектора."
	const skill = "Ядро"
	planner.study.ask = func(_ context.Context, material catalog.Material, question string) (assistant.Answer, error) {
		if material.Title != skill || !strings.Contains(question, prompt) || !strings.Contains(question, draft) {
			t.Fatalf("assistant lost the learning context: %s, %s", material.Title, question)
		}
		if strings.Contains(question, "наводящий вопрос") {
			return assistant.Answer{Text: `{"hint":"Что должно получиться после проекции?"}`}, nil
		}
		return assistant.Answer{Text: `{"correct":true,"feedback":"Проверено условие нулевого образа."}`}, nil
	}
	entry := studydata.QuizQuestion{ID: "warmup", Prompt: "Какой образ у вектора из ядра?", Choices: []string{"Ноль", "Единица"},
		CorrectChoice: 0, Feedback: "Ядро определяется нулевым образом.", Topic: skill}
	other := studydata.QuizQuestion{ID: "other", Prompt: "Укажите образ.", Choices: []string{"Прямая", "Вектор"}, Topic: "Образ"}
	plan := studydata.CoursePlan{Title: "Алгебра", Lessons: []studydata.LessonPlan{{ID: "maps", Notes: []studydata.Note{
		{Topic: skill, Theory: "Ядро состоит из прообразов нуля.", Challenge: &entry, Quiz: []studydata.QuizQuestion{other}, Tasks: []string{prompt}},
	}}}}
	if err := plan.Save(filepath.Join(planner.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	const base = "/api/study/courses/algebra/topics"
	topic := base + "/" + topicID(skill)
	challengeID := topicID(entry.ID + entry.Prompt)
	tasks := topic + "/tasks/"
	request := func(method, url, body string, code int, result any) {
		t.Helper()
		response := sessionRequest(mux, method, url, body)
		if response.Code != code {
			t.Fatalf("unexpected HTTP %d for %s %s: %s", response.Code, method, url, response.Body)
		}
		if result != nil {
			if err := json.Unmarshal(response.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	var summary struct{ Next *topicStep }
	request(http.MethodGet, base, "", 200, &summary)
	if summary.Next == nil || summary.Next.Mode != "challenge" || summary.Next.TaskID != challengeID {
		t.Fatalf("unexpected initial step: %+v", summary.Next)
	}
	var result struct {
		studydata.Assessment
		Next       string                  `json:"next"`
		PracticeID string                  `json:"practice_id"`
		Skills     []studydata.SkillSignal `json:"skills"`
	}
	request(http.MethodPost, tasks+challengeID, `{"attempt_id":"entry1","choice":1,"phase":"challenge"}`, 200, &result)
	if result.Next != "theory" || result.PracticeID != topicID(prompt) || len(result.Skills) != 1 || result.Skills[0].State != "focus" {
		t.Fatalf("wrong-answer remediation: %+v", result)
	}
	request(http.MethodPost, tasks+challengeID, `{"attempt_id":"entry1","choice":1,"phase":"challenge"}`, 200, &result)
	request(http.MethodPost, tasks+challengeID, `{"attempt_id":"entry2","choice":0,"phase":"challenge"}`, 409, nil)
	request(http.MethodPost, topic+"/challenge/skip", `{"task_id":"`+challengeID+`"}`, 409, nil)
	request(http.MethodPost, tasks+challengeID, `{"attempt_id":"retry","choice":0,"phase":"practice"}`, 200, &result)
	if len(result.Skills) != 1 || result.Skills[0].State != "focus" {
		t.Fatalf("immediate retake erased the gap: %+v", result.Skills)
	}

	practice := tasks + topicID(prompt)
	hint := map[string]string{}
	request(http.MethodPost, practice+"/hint", `{"phase":"review"}`, 400, nil)
	request(http.MethodPost, practice+"/hint", `{"phase":"practice","answer":"Начинаю с образа вектора."}`, 200, &hint)
	if !strings.Contains(hint["hint"], "Что должно") {
		t.Fatalf("unexpected hint: %v", hint)
	}
	request(http.MethodPost, practice, `{"attempt_id":"practice1","phase":"practice","answer":"Начинаю с образа вектора."}`, 200, &result)
	if !result.Correct || !result.Assisted || len(result.Skills) != 1 || result.Skills[0].Total != 1 {
		t.Fatalf("assisted attempt became independent evidence: %+v", result)
	}
	var saved studyTopic
	request(http.MethodGet, topic, "", 200, &saved)
	if saved.ChallengeID != "" || len(saved.Tasks[0].Attempts) != 2 || len(saved.Tasks[2].Attempts) != 1 ||
		!saved.Tasks[2].Attempts[0].Assisted || saved.Tasks[2].Hint != "" || saved.Tasks[2].Draft != draft {
		t.Fatalf("learning state did not persist correctly: %+v", saved.Tasks)
	}
}

func TestSkippedChallengeRemainsAvailableAsPractice(t *testing.T) {
	planner, mux := sessionFixture(t)
	const skill = "Ядро"
	challenge := studydata.QuizQuestion{ID: "short", Prompt: "Какой образ?", Choices: []string{"Ноль", "Единица"}}
	plan := studydata.CoursePlan{Lessons: []studydata.LessonPlan{{ID: "maps", Notes: []studydata.Note{
		{Topic: skill, Quiz: []studydata.QuizQuestion{challenge}},
	}}}}
	if err := plan.Save(filepath.Join(planner.directory, "algebra.json")); err != nil {
		t.Fatal(err)
	}
	path := "/api/study/courses/algebra/topics/" + topicID(skill)
	id := topicID(challenge.ID + challenge.Prompt)
	skip := sessionRequest(mux, http.MethodPost, path+"/challenge/skip", `{"task_id":"`+id+`"}`)
	if skip.Code != http.StatusOK {
		t.Fatalf("skip HTTP %d: %s", skip.Code, skip.Body)
	}
	loaded := sessionRequest(mux, http.MethodGet, path, "")
	var topic studyTopic
	if err := json.Unmarshal(loaded.Body.Bytes(), &topic); err != nil || topic.ChallengeID != "" ||
		topic.PracticeID != id || len(topic.Skills) != 0 {
		t.Fatalf("skipping changed the learning evidence: %s (%v)", loaded.Body, err)
	}
}
