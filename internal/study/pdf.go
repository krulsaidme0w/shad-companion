package study

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type PDF struct {
	Title string
	Route string
}

type Page struct {
	Title   string `json:"title"`
	Route   string `json:"pdf"`
	Number  int    `json:"page"`
	Snippet string `json:"snippet"`
}

type Finder struct {
	Directory string
	Extractor string
}

const pdfSignature = "%PDF-"

var ErrPDFExtractorUnavailable = errors.New("не удалось запустить чтение PDF")

// TextPages returns the complete text layer, with one entry per PDF page.
func (f Finder) TextPages(ctx context.Context, pdf PDF) ([]string, error) {
	return f.textPages(ctx, pdf)
}

func (f Finder) FirstPages(ctx context.Context, pdf PDF, limit int) ([]string, error) {
	return f.textPages(ctx, pdf, "-l", strconv.Itoa(limit))
}

func (f Finder) textPages(ctx context.Context, pdf PDF, options ...string) ([]string, error) {
	file, err := f.localPDF(pdf)
	if err != nil {
		return nil, err
	}
	if f.Extractor == "" {
		return nil, ErrPDFExtractorUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := f.extract(ctx, file, 8<<20, options...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("не удалось прочитать текст PDF: %w", ctx.Err())
		}
		return nil, err
	}
	if strings.TrimSpace(data) == "" {
		return nil, errors.New("нет текстового слоя")
	}
	return strings.Split(strings.TrimSuffix(data, "\f"), "\f"), nil
}

func (f Finder) SavePDF(pdf PDF, data []byte) error {
	file := path.Base(pdf.Route)
	if f.Directory == "" || !strings.HasSuffix(file, ".pdf") || !bytes.HasPrefix(data, []byte(pdfSignature)) {
		return errors.New("не удалось сохранить PDF")
	}
	return writeAtomic(filepath.Join(f.Directory, file), data)
}

func (f Finder) HasPDF(pdf PDF) bool {
	file, err := f.OpenPDF(pdf)
	if err != nil {
		return false
	}
	file.Close()
	return true
}

// OpenPDF opens a local PDF and positions it at the start of the file.
func (f Finder) OpenPDF(pdf PDF) (*os.File, error) {
	name, err := f.localPDF(pdf)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	var signature [len(pdfSignature)]byte
	if _, err := file.ReadAt(signature[:], 0); err != nil || string(signature[:]) != pdfSignature {
		file.Close()
		return nil, errors.New("invalid PDF")
	}
	return file, nil
}

func (f Finder) localPDF(pdf PDF) (string, error) {
	if f.Directory == "" {
		return "", errors.New("папка PDF недоступна")
	}
	root, err := filepath.EvalSymlinks(f.Directory)
	if err != nil {
		return "", err
	}
	file, err := filepath.EvalSymlinks(filepath.Join(root, path.Base(pdf.Route)))
	if err != nil {
		return "", err
	}
	info, err := os.Stat(file)
	if err != nil || filepath.Dir(file) != root || !strings.HasSuffix(file, ".pdf") || !info.Mode().IsRegular() {
		return "", errors.New("PDF недоступен")
	}
	return file, nil
}

func (f Finder) Find(ctx context.Context, files []PDF, query string) []Page {
	return f.FindPages(ctx, files, query, 4)
}

func (f Finder) FindPages(ctx context.Context, files []PDF, query string, limit int) []Page {
	type match struct {
		Page
		score int
	}
	var matches []match
	if f.Directory == "" || f.Extractor == "" || limit < 1 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	expected := terms(query)
	for _, pdf := range files {
		if ctx.Err() != nil {
			break
		}
		file, err := f.localPDF(pdf)
		if err != nil {
			continue
		}
		data, _ := f.extract(ctx, file, 2<<20, "-l", "300")
		for index, text := range strings.Split(data, "\f") {
			found := 0
			for word := range terms(text) {
				if expected[word] {
					found++
				}
			}
			if found > 0 {
				matches = append(matches, match{Page{pdf.Title, pdf.Route, index + 1, snippet(text, expected)}, found})
			}
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	pages := make([]Page, 0, min(limit, len(matches)))
	for _, hit := range matches[:min(limit, len(matches))] {
		pages = append(pages, hit.Page)
	}
	return pages
}

func (f Finder) extract(ctx context.Context, file string, limit int64, options ...string) (string, error) {
	args := append([]string{"-layout", "-enc", "UTF-8"}, options...)
	cmd := exec.CommandContext(ctx, f.Extractor, append(args, file, "-")...)
	output, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return "", ErrPDFExtractorUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(output, limit+1))
	if int64(len(data)) > limit {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return string(data[:limit]), errors.New("текст PDF превышает лимит чтения")
	}
	if waitErr := cmd.Wait(); err != nil || waitErr != nil {
		return "", errors.New("не удалось прочитать текст PDF")
	}
	return string(data), nil
}

func terms(text string) map[string]bool {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	result := make(map[string]bool)
	for _, word := range words {
		runes := []rune(word)
		if len(runes) < 3 {
			continue
		}
		switch word {
		case "как", "где", "найди", "покажи", "есть", "для", "это", "что", "the", "and", "with":
			continue
		}
		result[string(runes[:min(len(runes), 6)])] = true
	}
	return result
}

func snippet(text string, expected map[string]bool) string {
	lines := strings.Split(text, "\n")
	start := 0
	for i, line := range lines {
		found := false
		for word := range terms(line) {
			if expected[word] {
				found = true
				break
			}
		}
		if found {
			start = i
			break
		}
	}
	words := strings.Fields(strings.Join(lines[start:], " "))
	runes := []rune(strings.Join(words, " "))
	if len(runes) > 620 {
		return string(runes[:620]) + "…"
	}
	return string(runes)
}
