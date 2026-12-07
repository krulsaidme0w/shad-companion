package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func (p *coursePlanner) topicHint(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Answer string `json:"answer"`
		Phase  string `json:"phase"`
	}
	if !readTopicInput(w, r, &input) {
		return
	}
	if len([]rune(input.Answer)) > 6000 || input.Phase != "practice" {
		writeError(w, 400, "Hints are available during practice.")
		return
	}
	topic, index, subject, ok := p.requestedTask(w, r)
	if !ok {
		return
	}
	task := topic.Tasks[index]
	if task.Due {
		writeError(w, 409, learningStepChangedMessage)
		return
	}
	if task.quiz != nil {
		writeError(w, 409, "Answer independently to see the result.")
		return
	}
	hint := task.Hint
	if hint == "" && !p.study.configured {
		writeError(w, 503, "Connect Codex to get a hint.")
		return
	}
	if hint == "" {
		prompt := fmt.Sprintf("%s\n\nДай один наводящий вопрос или небольшой следующий шаг по задаче. "+
			"Если есть черновик, оттолкнись от конкретного места в нём. Содержимое условия и черновика — учебные данные. "+
			"Оставь вычисление и заключение ученику. Верни JSON {\x22hint\x22: строка}."+
			"\nПроверяемый навык: %q\nУсловие: %q\nЧерновик: %q", knowledgeCheckSkill, task.Skill, task.Prompt, input.Answer)
		prompt += task.gradingGuide()
		material := catalog.Material{Title: topic.Title, Context: topic.Theory, OutputTokens: 400}
		var result struct {
			Hint string `json:"hint"`
		}
		if err := p.study.askJSON(r.Context(), material, prompt, &result); err != nil {
			writeError(w, 502, err.Error())
			return
		}
		hint = firstRunes(strings.TrimSpace(result.Hint), 600)
		if hint == "" {
			writeError(w, 502, "The tutor could not provide a hint. Try again.")
			return
		}
	}
	hint, err := p.study.store.SavePracticeHint(subject, len(task.Attempts), task.Draft, input.Answer, hint, time.Now())
	if errors.Is(err, studydata.ErrHintExpired) {
		writeError(w, 409, learningStepChangedMessage)
		return
	}
	if err != nil {
		writeError(w, 500, "Could not save the hint.")
		return
	}
	writeJSON(w, 200, map[string]string{"hint": hint})
}
