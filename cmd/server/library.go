package main

import (
	"context"
	"errors"
	"log"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

type syncCourseSource interface {
	Courses(context.Context) ([]catalog.Course, error)
}

type libraryPreparation struct {
	Total  int    `json:"total"`
	Done   int    `json:"done"`
	Failed int    `json:"failed"`
	Course string `json:"course,omitempty"`
	Error  string `json:"error,omitempty"`
}

func visibleCourses(courses []catalog.Course, hidden []string) []catalog.Course {
	visible := slices.DeleteFunc(slices.Clone(courses), func(course catalog.Course) bool {
		return slices.Contains(hidden, course.ID)
	})
	for i := range visible {
		visible[i].Title = courseDisplayTitle(visible[i].Title)
	}
	return visible
}

var preparatoryCourseSuffix = regexp.MustCompile(`(?i)\s*подготовка к шад 1[.,]5 года(?: 20[0-9]{2})?$`)

func courseDisplayTitle(title string) string {
	normalized := strings.Join(strings.Fields(title), " ")
	switch strings.ToLower(normalized) {
	case "математический практикум 1.5 годовой поток", "математический практикум 1,5 годовой поток":
		return "Математический практикум"
	case "пробный экзамен 2025":
		return "Пробный экзамен"
	}
	match := preparatoryCourseSuffix.FindStringIndex(normalized)
	if match == nil {
		return title
	}
	short := strings.TrimRight(normalized[:match[0]], " -–—·")
	if short == "" {
		return title
	}
	return short
}

func (p *coursePlanner) registerLibrary(mux *http.ServeMux, source syncCourseSource) {
	mux.HandleFunc("GET /api/study/prepare", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		info, running := p.batch, p.library
		p.mu.Unlock()
		writeJSON(w, 200, struct {
			libraryPreparation
			Running bool `json:"running"`
		}{info, running})
	})
	mux.HandleFunc("POST /api/study/prepare", func(w http.ResponseWriter, r *http.Request) {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			writeError(w, 415, "Send the data as JSON.")
			return
		}
		if !p.source.Configured() || !p.study.configured {
			writeError(w, 503, "Configure a course source and a tutor.")
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if !p.library {
			if p.active != "" {
				writeError(w, 409, "A course is already being prepared.")
				return
			}
			p.library, p.batch = true, libraryPreparation{}
			go p.prepareLibrary(source)
		}
		writeJSON(w, 202, map[string]bool{"running": true})
	})
}

func (p *coursePlanner) prepareLibrary(source syncCourseSource) {
	defer func() {
		p.mu.Lock()
		p.library, p.active = false, ""
		p.batch.Course = ""
		p.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
	defer cancel()
	setError := func(err error) {
		p.mu.Lock()
		p.batch.Error = err.Error()
		p.mu.Unlock()
	}
	courses, err := source.Courses(ctx)
	if err != nil {
		setError(err)
		return
	}
	courses = visibleCourses(courses, p.curriculum.HiddenCourses)
	p.mu.Lock()
	p.batch.Total = len(courses)
	p.mu.Unlock()
	probe := catalog.Material{Title: "Проверка подключения", OutputTokens: 40}
	if _, err := p.study.ask(ctx, probe, "Ответь одним словом: готов."); err != nil {
		setError(err)
		return
	}
	for _, course := range slices.Backward(courses) {
		if ctx.Err() != nil {
			setError(errors.New("Course preparation timed out. Completed lessons were saved."))
			return
		}
		if !studyID.MatchString(course.ID) {
			continue
		}
		p.mu.Lock()
		p.active, p.batch.Course = course.ID, course.Title
		p.mu.Unlock()
		courseCtx, stop := context.WithTimeout(ctx, 2*time.Hour)
		err := p.prepareCourse(courseCtx, course.ID, false)
		stop()
		p.mu.Lock()
		if err != nil {
			p.batch.Failed++
			log.Printf("prepare course %s: %v", course.ID, err)
		} else {
			p.batch.Done++
			log.Printf("prepared course %s", course.ID)
		}
		p.mu.Unlock()
	}
}
