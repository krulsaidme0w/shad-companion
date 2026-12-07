package main

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

const foundationsCourseID = "shad-foundations"

func (p *coursePlanner) registerCatalog(mux *http.ServeMux, sample catalog.Library) {
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		source := r.URL.Query().Get("source")
		if source == "demo" {
			writeJSON(w, http.StatusOK, sample)
			return
		}
		if source != "" && source != "auto" && source != "local" {
			writeError(w, http.StatusBadRequest, "Unknown catalog source.")
			return
		}
		courses := offlineCourses(p.directory, p.curriculum.HiddenCourses)
		if p.hasLocalExamArchive() {
			courses = append(courses, archiveCourse())
		}
		now := time.Now()
		for i, course := range courses {
			if plan, err := p.readPlan(course.ID); err == nil && len(plan.Lessons) > 0 {
				courses[i].ProgressPercent = courseProgressPercent(course.ID, p.topics(course.ID, plan, now))
			}
		}
		writeJSON(w, http.StatusOK, catalog.Library{Source: "local", Courses: courses})
	})
	mux.HandleFunc("GET /api/courses/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !studyID.MatchString(id) || slices.Contains(p.curriculum.HiddenCourses, id) {
			writeError(w, http.StatusNotFound, "Course not found.")
			return
		}
		plan, err := p.readPlan(id)
		if err != nil || len(plan.Lessons) == 0 || strings.TrimSpace(plan.Title) == "" {
			writeError(w, http.StatusNotFound, "Course not found.")
			return
		}
		writeJSON(w, http.StatusOK, catalog.Course{ID: id, Title: courseDisplayTitle(plan.Title)})
	})
	mux.HandleFunc("GET /api/courses/{id}/lessons/{lesson}/pdf/{file}", func(w http.ResponseWriter, r *http.Request) {
		file := p.openCachedLessonPDF(r.PathValue("id"), r.PathValue("lesson"), r.URL.Path)
		if file == nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeContent(w, r, path.Base(r.URL.Path), info.ModTime(), file)
	})
	mux.HandleFunc("GET /materials/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if name != path.Base(name) || !strings.HasSuffix(name, ".pdf") {
			http.NotFound(w, r)
			return
		}
		data, err := catalog.Assets.ReadFile("assets/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(data)
	})
}

func (p *coursePlanner) openCachedLessonPDF(course, lesson, route string) *os.File {
	if !studyID.MatchString(course) || !studyID.MatchString(lesson) || !packetPDFRoute(course, lesson, route) {
		return nil
	}
	plan, err := p.readPlan(course)
	if err != nil {
		return nil
	}
	entry := plan.Lesson(lesson)
	if entry.ID == "" || entry.Locked || !slices.ContainsFunc(entry.Notes, func(note studydata.Note) bool {
		return note.PDF == route
	}) {
		return nil
	}
	pdf, err := p.study.finder.OpenPDF(studydata.PDF{Route: route})
	if err != nil {
		return nil
	}
	return pdf
}

func offlineCourses(planDir string, hidden []string) []catalog.Course {
	entries, _ := os.ReadDir(planDir)
	courses := []catalog.Course{}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !entry.Type().IsRegular() || !studyID.MatchString(id) || slices.Contains(hidden, id) {
			continue
		}
		plan, err := studydata.ReadPlan(filepath.Join(planDir, entry.Name()))
		if err != nil || strings.TrimSpace(plan.Title) == "" {
			continue
		}
		if slices.ContainsFunc(plan.Lessons, func(lesson studydata.LessonPlan) bool {
			return !lesson.Locked && len(lesson.Notes) > 0
		}) {
			courses = append(courses, catalog.Course{ID: id, Title: courseDisplayTitle(plan.Title)})
		}
	}
	return courses
}
