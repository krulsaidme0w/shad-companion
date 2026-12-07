package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	"github.com/krulsaidme0w/rmshad/internal/config"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestDemoCatalogAndPDF(t *testing.T) {
	app, err := newApp(config.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest("GET", "/api/catalog?source=demo", nil))
	var result catalog.Library
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || result.Source != "demo" || len(result.Courses) == 0 || len(result.Courses[0].Materials) == 0 {
		t.Fatalf("unexpected catalog: %s", response.Body)
	}

	document := httptest.NewRecorder()
	app.ServeHTTP(document, httptest.NewRequest("GET", result.Courses[0].Materials[0].PDF, nil))
	if document.Code != http.StatusOK || !bytes.HasPrefix(document.Body.Bytes(), []byte("%PDF-")) {
		t.Fatal("catalog material did not resolve to a PDF")
	}
}

func TestCatalogUsesPreparedLocalCourses(t *testing.T) {
	dir := t.TempDir()
	plans := filepath.Join(dir, "plans")
	if err := os.Mkdir(plans, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "curriculum.json"), []byte(`{"hidden_courses":["hidden"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	prepared := studydata.CoursePlan{
		Title:   "Analysis",
		Lessons: []studydata.LessonPlan{{ID: "limits", Notes: []studydata.Note{{Title: "Limits"}}}},
	}
	for _, id := range []string{"analysis", "hidden"} {
		if err := prepared.Save(filepath.Join(plans, id+".json")); err != nil {
			t.Fatal(err)
		}
	}
	if err := (studydata.CoursePlan{Title: "Pending"}).Save(filepath.Join(plans, "pending.json")); err != nil {
		t.Fatal(err)
	}
	app, err := newApp(config.Settings{StudyFile: filepath.Join(dir, "study.json")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	response := httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/catalog?source=auto", nil))
	var result catalog.Library
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || result.Offline || result.Source != "local" ||
		len(result.Courses) != 2 || result.Courses[0].ID != "analysis" || result.Courses[1].ID != foundationsCourseID {
		t.Fatalf("unexpected local catalog: %d %s", response.Code, response.Body)
	}
}

func TestAssistantGroundsQuestionAndLabelsDemo(t *testing.T) {
	app, err := newApp(config.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		body string
		code int
	}{
		{`{"material_id":"rank-nullity","question":"Дай подсказку"}`, http.StatusOK},
		{`{"material_id":"absent","question":"Дай подсказку"}`, http.StatusBadRequest},
		{`{"material_id":"rank-nullity","question":"  "}`, http.StatusBadRequest},
	} {
		result := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/ask", strings.NewReader(test.body))
		req.Header.Set("Content-Type", "application/json")
		app.ServeHTTP(result, req)
		if result.Code != test.code || test.code == http.StatusOK && !strings.Contains(result.Body.String(), `"source":"demo"`) {
			t.Fatalf("%s: status %d: %s", test.body, result.Code, result.Body)
		}
	}
}

func TestProxyIsExplicit(t *testing.T) {
	transport, err := assistant.Transport("socks5://user:secret@127.0.0.1:1080")
	if err != nil {
		t.Fatal(err)
	}
	target := httptest.NewRequest("GET", "https://api.openai.com/v1/responses", nil)
	proxy, err := transport.Proxy(target)
	if err != nil || proxy == nil || proxy.Host != "127.0.0.1:1080" {
		t.Fatalf("unexpected proxy: %v", err)
	}
	if _, err := assistant.Transport("file:///tmp/example"); err == nil {
		t.Fatal("unsupported proxy was accepted")
	}
}

func TestServerRequiresConfiguredToken(t *testing.T) {
	app, err := newApp(config.Settings{AccessToken: "local-test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", "local-test"} {
		result := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/catalog", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		app.ServeHTTP(result, req)
		want := http.StatusUnauthorized
		if token != "" {
			want = http.StatusOK
		}
		if result.Code != want {
			t.Fatalf("got %d, want %d", result.Code, want)
		}
	}
}

func TestAssistantRejectsPlainTextRequests(t *testing.T) {
	app, err := newApp(config.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/ask", strings.NewReader(`{"material_id":"rank-nullity","question":"Дай подсказку"}`))
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	result := httptest.NewRecorder()
	app.ServeHTTP(result, req)
	if result.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("got %d, want %d", result.Code, http.StatusUnsupportedMediaType)
	}
}

func TestBundledFoundationsOnFreshInstall(t *testing.T) {
	cfg := config.Settings{StudyFile: filepath.Join(t.TempDir(), "study.json")}
	app, err := newApp(cfg)
	if err != nil {
		t.Fatal(err)
	}
	get := func(url string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", url, w.Code, w.Body)
		}
		return w
	}
	var library catalog.Library
	if err := json.Unmarshal(get("/api/catalog").Body.Bytes(), &library); err != nil ||
		library.Source != "local" || len(library.Courses) != 1 || library.Courses[0].ID != foundationsCourseID {
		t.Fatalf("unexpected first-launch library: %+v (%v)", library, err)
	}
	const topicsURL = "/api/study/courses/" + foundationsCourseID + "/topics"
	var overview struct{ Topics []struct{ ID string } }
	if err := json.Unmarshal(get(topicsURL).Body.Bytes(), &overview); err != nil || len(overview.Topics) != 24 {
		t.Fatalf("wanted 24 topics, got %d (%v)", len(overview.Topics), err)
	}
	problems := 0
	for _, entry := range overview.Topics {
		var topic studyTopic
		if err := json.Unmarshal(get(topicsURL+"/"+entry.ID).Body.Bytes(), &topic); err != nil ||
			topic.Theory == "" || topic.Example == "" || topic.TheoryWorksheet == "" {
			t.Fatalf("missing course content for %s (%v)", entry.ID, err)
		}
		problems += len(topic.Tasks)
	}
	if problems != 48 {
		t.Fatalf("wanted 48 course exercises, got %d", problems)
	}
}
