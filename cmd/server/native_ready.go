package main

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/config"
	"github.com/krulsaidme0w/rmshad/internal/remarkable"
)

func nativeReadiness(cfg config.Settings, installed func(string) bool, worksheetTitle func(context.Context, string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("worksheet")
		if key != "" && !worksheetKeyPattern.MatchString(key) {
			writeError(w, 400, "Invalid worksheet.")
			return
		}
		ready, reviewReady := false, false
		var name, message string
		marker := nativeHandoffMarker
		if configured := os.Getenv("RM_NATIVE_REVIEW_READY"); configured != "" {
			marker = configured
		}
		switch {
		case os.Getenv("RM_NATIVE_IMPORT_DIR") == "" || !installed(marker):
			message = "Opening in reMarkable is unavailable. You can open a PDF here."
		default:
			var err error
			name, err = worksheetTitle(r.Context(), key)
			if errors.Is(err, remarkable.ErrWorksheetAmbiguous) {
				message = "More than one worksheet has this ID. Keep one copy in My Files or answer here."
			} else if err != nil {
				message = "Enable USB web interface in reMarkable Storage settings, then try again."
			} else {
				ready = true
				switch {
				case cfg.Assistant != "codex" || !executable(cfg.CodexBinary) || !hasCodexSignIn(cfg.CodexHome):
					message = "You can write in reMarkable. Sign in to Codex to check handwriting."
				case !executable(os.Getenv("RM_PDF_RENDERER")):
					message = "You can write in reMarkable. Checking handwriting needs the PDF tools."
				default:
					reviewReady = true
				}
			}
		}
		writeJSON(w, 200, map[string]any{"ready": ready, "review_ready": reviewReady, "message": message, "name": name})
	}
}

func nativeReviewInstalled(marker string) bool {
	if marker == "" {
		return false
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		return false
	}
	parts := strings.Fields(string(data))
	if len(parts) != 2 || parts[0] != "2" {
		return false
	}
	pid, err := strconv.Atoi(parts[1])
	if err != nil || pid <= 1 {
		return false
	}
	if isXochitlProcess(pid) {
		return true
	}
	if marker != nativeHandoffMarker && marker != "/run/shad-review.ready" {
		return false
	}
	// A restarted Xochitl can load the same enabled patch. Accept the new PID
	// only if that process announced that its worksheet navigator is ready.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	current, err := exec.CommandContext(ctx, "systemctl", "show", "xochitl", "-p", "MainPID", "--value").Output()
	if err != nil {
		return false
	}
	pid, err = strconv.Atoi(strings.TrimSpace(string(current)))
	if err != nil || pid <= 1 || !isXochitlProcess(pid) {
		return false
	}
	command := exec.CommandContext(ctx, "journalctl", "-u", "xochitl", "_PID="+strconv.Itoa(pid), "--no-pager", "-q")
	log, err := command.StdoutPipe()
	if err != nil || command.Start() != nil {
		return false
	}
	ready := false
	for lines := bufio.NewScanner(log); lines.Scan(); {
		if strings.Contains(lines.Text(), "SHAD worksheet navigation ready") {
			ready = true
			break
		}
	}
	cancel()
	_ = command.Wait()
	if !ready || !isXochitlProcess(pid) {
		return false
	}
	if file, err := os.CreateTemp(filepath.Dir(marker), ".shad-ready-"); err == nil {
		defer os.Remove(file.Name())
		_, writeErr := file.WriteString("2 " + strconv.Itoa(pid) + "\n")
		if closeErr := file.Close(); writeErr == nil && closeErr == nil {
			_ = os.Rename(file.Name(), marker)
		}
	}
	return true
}

func isXochitlProcess(pid int) bool {
	process, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	return err == nil && strings.TrimSpace(string(process)) == "xochitl"
}

func executable(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func hasCodexSignIn(directory string) bool {
	info, err := os.Stat(filepath.Join(directory, "auth.json"))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}
