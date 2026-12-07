package config

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type Settings struct {
	Assistant, CodexBinary, CodexHome, StudyFile, DownloadDir, PDFText string
	Listen, AccessToken, OpenAIKey, Model, Proxy                       string
	CodexModel, ArtifactDir, ReaderListen                              string
	WorksheetEpoch                                                     string
}

func (s Settings) StudyArtifacts() string {
	if s.ArtifactDir != "" {
		return s.ArtifactDir
	}
	return filepath.Join(filepath.Dir(s.StudyFile), "artifacts")
}

func Load(path string) (Settings, error) {
	values := map[string]string{}
	file, err := os.Open(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Settings{}, err
	}
	if file != nil {
		defer file.Close()
		scan := bufio.NewScanner(file)
		for line := 1; scan.Scan(); line++ {
			text := strings.TrimSpace(scan.Text())
			if text == "" || strings.HasPrefix(text, "#") {
				continue
			}
			key, value, ok := strings.Cut(text, "=")
			if !ok || strings.TrimSpace(key) == "" {
				return Settings{}, fmt.Errorf("invalid .env line %d", line)
			}
			value = strings.TrimSpace(value)
			if len(value) >= 2 && (value[0] == '\'' || value[0] == '"') && value[0] == value[len(value)-1] {
				value = value[1 : len(value)-1]
			}
			values[strings.TrimSpace(key)] = value
		}
		if err := scan.Err(); err != nil {
			return Settings{}, err
		}
	}

	get := func(key, fallback string) string {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
		if value, ok := values[key]; ok {
			return value
		}
		return fallback
	}
	home, _ := os.UserHomeDir()
	cfg := Settings{
		Listen:         get("RM_LISTEN", "127.0.0.1:8787"),
		ReaderListen:   get("RM_READER_LISTEN", ""),
		AccessToken:    get("RM_ACCESS_TOKEN", ""),
		OpenAIKey:      get("OPENAI_API_KEY", ""),
		Model:          get("OPENAI_MODEL", "gpt-4.1-mini"),
		Proxy:          get("OPENAI_PROXY_URL", ""),
		Assistant:      get("RM_ASSISTANT", ""),
		CodexBinary:    get("RM_CODEX_BIN", "codex"),
		CodexHome:      get("RM_CODEX_HOME", "data/codex"),
		CodexModel:     get("RM_CODEX_MODEL", ""),
		StudyFile:      get("RM_STUDY_FILE", "data/study.json"),
		DownloadDir:    get("RM_DOWNLOAD_DIR", filepath.Join(home, "Documents", "SHAD Companion")),
		PDFText:        get("RM_PDF_TEXT", "pdftotext"),
		ArtifactDir:    get("RM_STUDY_ARTIFACTS", ""),
		WorksheetEpoch: get("RM_WORKSHEET_EPOCH", ""),
	}
	host, _, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return Settings{}, errors.New("invalid RM_LISTEN, expected host:port")
	}
	if host != "localhost" && !net.ParseIP(host).IsLoopback() && cfg.AccessToken == "" {
		return Settings{}, errors.New("RM_ACCESS_TOKEN is required for a non-loopback listener")
	}
	if cfg.ReaderListen != "" {
		host, _, err := net.SplitHostPort(cfg.ReaderListen)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			return Settings{}, errors.New("RM_READER_LISTEN requires a numeric loopback address and port")
		}
	}
	return cfg, nil
}
