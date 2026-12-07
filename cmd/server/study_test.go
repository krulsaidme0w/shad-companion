package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestStudyFindPracticeAndProgress(t *testing.T) {
	extractor, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	dir := t.TempDir()
	pdf, err := catalog.Assets.ReadFile("assets/rank-nullity.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rank-nullity.pdf"), pdf, 0600); err != nil {
		t.Fatal(err)
	}
	progressFile := filepath.Join(dir, "progress.json")
	store, err := studydata.Open(progressFile)
	if err != nil {
		t.Fatal(err)
	}
	tasks := 0
	checks := 0
	s := studyService{
		sample: catalog.Sample(), store: store, configured: true,
		finder: studydata.Finder{Directory: dir, Extractor: extractor},
		ask: func(_ context.Context, material catalog.Material, prompt string) (assistant.Answer, error) {
			if material.Title != "Kernel and Image" {
				t.Fatalf("incorrect lesson: %s", material.Title)
			}
			if strings.Contains(prompt, "Критерий:") {
				checks++
				if !strings.Contains(prompt, "dim ker") || !strings.Contains(prompt, "Решение ученика:") {
					t.Fatalf("grading context is incomplete: %s", prompt)
				}
				return assistant.Answer{Text: `{"correct":true,"feedback":"Критерий выполнен."}`}, nil
			}
			tasks++
			return assistant.Answer{Text: fmt.Sprintf(`{"task":"Назови размерность ядра для случая %d","rubric":"dim ker"}`, tasks)}, nil
		},
	}
	mux := http.NewServeMux()
	s.register(mux)
	post := func(action, input string) map[string]any {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/study/"+action, strings.NewReader(input))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != 200 {
			t.Fatalf("%s: HTTP %d: %s", action, res.Code, res.Body)
		}
		var result map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	pages := post("find", `{"material_id":"rank-nullity","question":"Kernel image"}`)["pages"].([]any)
	if len(pages) != 1 || pages[0].(map[string]any)["page"] != float64(1) {
		t.Fatalf("unexpected pages: %+v", pages)
	}
	info := `"material_id":"rank-nullity","course_title":"Алгебра","lesson_title":"Ядро и образ"`
	post("time", "{"+info+`,"mode":"pdf","seconds":15}`)
	for i := 0; i < 2; i++ {
		exercise := post("exercise", "{"+info+"}")
		if exercise["rubric"] != nil {
			t.Fatal("private grading criteria leaked")
		}
		if resumed := post("exercise", "{"+info+"}"); resumed["id"] != exercise["id"] {
			t.Fatal("opening practice generated a second task")
		}
		input := "{" + info + `,"exercise_id":"` + exercise["id"].(string) + `","question":"Размерность ядра равна двум"}`
		post("check", input)
		post("check", input)
	}
	if tasks != 2 || checks != 2 {
		t.Fatalf("duplicate model calls: tasks %d checks %d", tasks, checks)
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest("GET", "/api/study/progress", nil))
	if strings.Contains(res.Body.String(), "rubric") {
		t.Fatal("progress exposes grading rubric")
	}
	saved, err := studydata.Open(progressFile)
	if err != nil {
		t.Fatal(err)
	}
	progress := saved.Progress()
	if len(progress) != 1 || progress[0].Level != 1 || progress[0].Attempts != 2 ||
		progress[0].PDFSeconds != 15 || progress[0].ReviewAt.IsZero() {
		t.Fatalf("unexpected saved progress: %+v", progress)
	}
}
