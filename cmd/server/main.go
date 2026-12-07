package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/assistant"
	"github.com/krulsaidme0w/rmshad/internal/catalog"
	"github.com/krulsaidme0w/rmshad/internal/config"
	"github.com/krulsaidme0w/rmshad/internal/remarkable"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "format-pdf-math" {
		if err := formatPDFMath(os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "import-pdfs" {
		if err := remarkable.ImportQueue(os.Getenv("RM_NATIVE_IMPORT_DIR")); err != nil {
			log.Fatal(err)
		}
		return
	}
	envFile := os.Getenv("RM_ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	cfg, err := config.Load(envFile)
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "export-study" {
		if err := exportStudy(cfg, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && (os.Args[1] == "codex-login" || os.Args[1] == "codex-status") {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		codex := assistant.Codex{Binary: cfg.CodexBinary, Home: cfg.CodexHome, Proxy: cfg.Proxy}
		if err := codex.Login(ctx, os.Args[1] == "codex-status"); err != nil {
			log.Fatal(err)
		}
		return
	}
	app, err := newApp(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.ReaderListen != "" {
		reader := companionServer(cfg.ReaderListen, app.reader)
		go func() {
			log.Printf("SHAD Reader: %s", cfg.ReaderListen)
			log.Printf("SHAD Reader stopped: %v", reader.ListenAndServe())
		}()
	}
	server := companionServer(cfg.Listen, app)
	log.Printf("SHAD Companion: %s", cfg.Listen)
	log.Fatal(server.ListenAndServe())
}

func companionServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      105 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

type companionApp struct {
	http.Handler
	reader http.Handler
}

func newApp(cfg config.Settings) (*companionApp, error) {
	transport, err := assistant.Transport(cfg.Proxy)
	if err != nil {
		return nil, err
	}
	ask := assistant.New(cfg.OpenAIKey, cfg.Model, transport).Ask
	var inspect imageTutor
	if cfg.Assistant == "codex" {
		codex := assistant.Codex{Binary: cfg.CodexBinary, Home: cfg.CodexHome, Proxy: cfg.Proxy, Model: cfg.CodexModel}
		ask = codex.Ask
		inspect = codex.AskImages
	}
	sample := catalog.Sample()
	store, err := studydata.Open(cfg.StudyFile)
	if err != nil {
		return nil, err
	}
	dataDir := filepath.Dir(cfg.StudyFile)
	curriculum, err := readAuthoredCurriculum(dataDir)
	if err != nil {
		return nil, err
	}
	planDir := filepath.Join(dataDir, "plans")
	if cfg.StudyFile != "" {
		if err := installFoundations(planDir); err != nil {
			return nil, err
		}
	}
	study := studyService{sample: sample, store: store, ask: ask,
		finder:     studydata.Finder{Directory: cfg.DownloadDir, Extractor: cfg.PDFText},
		planDir:    planDir,
		configured: cfg.Assistant == "codex" || cfg.OpenAIKey != ""}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/math/format", formatMath)
	mux.HandleFunc("GET /api/native/ready", nativeReadiness(cfg, nativeReviewInstalled, remarkable.WorksheetTitle))
	study.register(mux)
	planner := &coursePlanner{directory: study.planDir, curriculum: curriculum, artifacts: cfg.StudyArtifacts(), study: study,
		worksheetEpoch: cfg.WorksheetEpoch,
		books:          studydata.Finder{Directory: filepath.Join(dataDir, "books"), Extractor: cfg.PDFText},
		native: nativeWork{
			queue: os.Getenv("RM_NATIVE_IMPORT_DIR"), renderer: os.Getenv("RM_PDF_RENDERER"),
			exportWorksheet: remarkable.ExportWorksheet, inspect: inspect,
		}}
	planner.register(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	planner.registerCatalog(mux, sample)
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if cfg.AccessToken != "" {
			got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
			want := sha256.Sum256([]byte("Bearer " + cfg.AccessToken))
			if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				writeError(w, 401, "Check the server access token.")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	return &companionApp{Handler: api, reader: newReader(planner)}, nil
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"error": message})
}
