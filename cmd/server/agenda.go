package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type agendaStep struct {
	topicStep
	CourseID    string `json:"course_id"`
	CourseTitle string `json:"course_title"`
}

func (p *coursePlanner) studyAgenda(w http.ResponseWriter, _ *http.Request) {
	entries, err := os.ReadDir(p.directory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		writeError(w, 500, "Could not open the study agenda.")
		return
	}
	var result struct {
		ReviewCount int         `json:"review_count"`
		Next        *agendaStep `json:"next"`
	}
	now := time.Now()
	var oldest time.Time
	for _, entry := range entries {
		course, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !entry.Type().IsRegular() || !studyID.MatchString(course) || slices.Contains(p.curriculum.HiddenCourses, course) {
			continue
		}
		plan, err := studydata.ReadPlan(filepath.Join(p.directory, entry.Name()))
		if err != nil {
			continue
		}
		review, due, count := dueTopics(p.topics(course, plan, now))
		result.ReviewCount += count
		if review == nil || (result.Next != nil && !due.Before(oldest)) {
			continue
		}
		title := plan.Title
		if title == "" {
			title = course
		}
		result.Next = &agendaStep{topicStep: *review, CourseID: course, CourseTitle: courseDisplayTitle(title)}
		oldest = due
	}
	writeJSON(w, 200, result)
}
