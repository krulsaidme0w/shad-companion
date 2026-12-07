package main

import (
	"encoding/json"
	"mime"
	"net/http"
	"strings"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func (s studyService) askQuestion(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Send the question as JSON.")
		return
	}
	var input struct {
		MaterialID string `json:"material_id"`
		CourseID   string `json:"course_id"`
		Question   string `json:"question"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&input); err != nil {
		writeError(w, 400, "Invalid request.")
		return
	}
	question := strings.TrimSpace(input.Question)
	if question == "" || len(question) > 4000 {
		writeError(w, 400, "Enter a question up to 4,000 bytes long.")
		return
	}
	if input.CourseID != "" && !s.configured {
		writeError(w, 503, "Connect Codex or OpenAI.")
		return
	}
	material, files, err := s.material(r.Context(), studydata.Subject{CourseID: input.CourseID, MaterialID: input.MaterialID})
	if err != nil {
		status := 502
		if input.CourseID == "" {
			status = 400
		}
		writeError(w, status, err.Error())
		return
	}
	pages := s.finder.Find(r.Context(), files, question)
	appendPages(&material, pages)
	answer, err := s.ask(r.Context(), material, question+`
Если указываешь страницу, используй только номера найденных отрывков. Формулы оформляй в \(…\) или \[…\].`)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, struct {
		assistant.Answer
		Pages []studydata.Page `json:"pages,omitempty"`
	}{answer, pages})
}
