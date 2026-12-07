package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/krulsaidme0w/rmshad/internal/mathtext"
)

func formatMath(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Text     string `json:"text"`
		FontSize int    `json:"font_size"`
		Width    int    `json:"width"`
	}
	if !readTopicInput(w, r, &input) {
		return
	}
	writeJSON(w, 200, map[string]string{"html": mathtext.HTML(input.Text, input.FontSize, input.Width)})
}

// formatPDFMath runs in the local server executable so the PDF writer can
// typeset formulas even when the HTTP service is unavailable.
func formatPDFMath(input io.Reader, output io.Writer) error {
	var paragraphs []string
	decoder := json.NewDecoder(io.LimitReader(input, 192<<10))
	if err := decoder.Decode(&paragraphs); err != nil || len(paragraphs) > 48 {
		return errors.New("invalid PDF math input")
	}
	for i, paragraph := range paragraphs {
		paragraphs[i] = mathtext.HTML(paragraph, 16, 440)
	}
	return json.NewEncoder(output).Encode(paragraphs)
}
