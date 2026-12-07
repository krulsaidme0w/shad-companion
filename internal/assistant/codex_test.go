package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

func TestCodexAsk(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OPENAI_API_KEY", "must-stay-in-server")
	path := filepath.Join(home, "codex-test")
	script := `#!/bin/sh
set -eu
test -z "${OPENAI_API_KEY:-}"
test -f "$CODEX_HOME/auth.json"
output=""
model=""
effort=""
images=""
while [ "$#" -gt 0 ]; do
    if [ "$1" = "--output-last-message" ]; then
        shift
        output="$1"
    fi
    if [ "$1" = "--model" ]; then
        shift
        model="$1"
    fi
    if [ "$1" = 'model_reasoning_effort="high"' ]; then
        effort=high
    fi
    if [ "$1" = "--image" ]; then
        shift
        images="$images|${1##*/}"
    fi
    shift
done
test -n "$output"
test "$model" = gpt-6.2-sol
test "$effort" = high
prompt=$(cat)
case "$prompt" in
    *Images*) test "$images" = '|sheet 1.png|sheet-2.png'; printf 'Good start.\n' > "$output" ;;
    *Задача*Условие*Подсказка*) printf 'Начни с базиса.\n' > "$output" ;;
    *) exit 1 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	codex := Codex{Binary: path, Home: home}
	material := catalog.Material{Title: "Задача", Context: "Условие"}
	if _, err := codex.Ask(t.Context(), material, "Подсказка"); err == nil || !strings.Contains(err.Error(), "codex-login") {
		t.Fatalf("unexpected result without device login: %v", err)
	}
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	answer, err := codex.Ask(t.Context(), material, "Подсказка")
	if err != nil || answer.Source != "codex" || answer.Text != "Начни с базиса." {
		t.Fatalf("unexpected answer: %+v (%v)", answer, err)
	}
	answer, err = codex.AskImages(t.Context(), material, "Images", []string{
		filepath.Join(home, "sheet 1.png"), filepath.Join(home, "sheet-2.png"),
	})
	if err != nil || answer.Text != "Good start." {
		t.Fatalf("image prompt returned %+v (%v)", answer, err)
	}
}
