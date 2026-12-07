package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/config"
)

func TestNativeReadinessRejectsStaleMenuMarker(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "review.ready")
	t.Setenv("RM_NATIVE_REVIEW_READY", marker)
	t.Setenv("RM_NATIVE_IMPORT_DIR", t.TempDir())
	for _, contents := range []string{"", "1 42", "2 999999999"} {
		if err := os.WriteFile(marker, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		nativeReadiness(config.Settings{Assistant: "codex"}, nativeReviewInstalled, nil)(recorder,
			httptest.NewRequest(http.MethodGet, "/api/native/ready", nil))
		var result struct {
			Ready   bool
			Message string
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || recorder.Code != 200 ||
			result.Ready || result.Message == "" {
			t.Fatalf("marker %q: %d %s (%v)", contents, recorder.Code, recorder.Body, err)
		}
	}
}

func TestNativeReadinessAllowsOpeningWithoutCodex(t *testing.T) {
	t.Setenv("RM_NATIVE_IMPORT_DIR", t.TempDir())
	t.Setenv("RM_NATIVE_REVIEW_READY", "")
	recorder := httptest.NewRecorder()
	nativeReadiness(config.Settings{}, func(path string) bool { return path == nativeHandoffMarker },
		func(_ context.Context, key string) (string, error) {
			if key != "0123456789abcdef01234567" {
				t.Fatalf("unexpected worksheet key: %s", key)
			}
			return "My worksheet", nil
		})(recorder, httptest.NewRequest(http.MethodGet, "/api/native/ready?worksheet=0123456789abcdef01234567", nil))
	var result struct {
		Ready       bool
		ReviewReady bool `json:"review_ready"`
		Name        string
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil ||
		recorder.Code != http.StatusOK || !result.Ready || result.ReviewReady || result.Name != "My worksheet" {
		t.Fatalf("unexpected readiness: %d %s (%v)", recorder.Code, recorder.Body, err)
	}
}
