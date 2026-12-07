package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func TestStudyAgendaOffersOldestDueTaskAcrossCourses(t *testing.T) {
	planner, mux := sessionFixture(t)
	planner.curriculum.HiddenCourses = []string{"algorithms", "data-analysis"}
	const agendaPath = "/api/study/agenda"
	read := func(path string, result any) {
		t.Helper()
		res := sessionRequest(mux, http.MethodGet, path, "")
		if err := json.Unmarshal(res.Body.Bytes(), result); res.Code != 200 || err != nil {
			t.Fatalf("GET %s: HTTP %d %s (%v)", path, res.Code, res.Body, err)
		}
	}
	var agenda struct {
		ReviewCount int `json:"review_count"`
		Next        *struct {
			topicStep
			CourseID    string `json:"course_id"`
			CourseTitle string `json:"course_title"`
		}
	}
	read(agendaPath, &agenda)
	if agenda.ReviewCount != 0 || agenda.Next != nil {
		t.Fatalf("initial agenda: %+v", agenda)
	}
	now := time.Now()
	for _, course := range []struct {
		id, title string
		extraDays int
	}{{"algebra", "Линейная алгебра", -2}, {"probability", "Теория вероятностей", -4},
		{"algorithms", "Алгоритмы и структуры данных", -7},
		{"data-analysis", "Введение в анализ данных", -9}} {
		const topicTitle = "Основы"
		plan := studydata.CoursePlan{Title: course.title, Lessons: []studydata.LessonPlan{
			{ID: "prepared", Done: true, Notes: []studydata.Note{{Topic: topicTitle, Tasks: []string{"Задача", "Другая задача"}}}},
			{ID: "waiting"},
			{ID: "locked", Locked: true, Done: true, Notes: []studydata.Note{{Topic: "Закрытая тема", Tasks: []string{"Закрытая задача"}}}},
		}}
		if err := plan.Save(filepath.Join(planner.directory, course.id+".json")); err != nil {
			t.Fatal(err)
		}
		for _, task := range []struct {
			topic, title string
			days         int
		}{
			{topicTitle, "Задача", course.extraDays},
			{topicTitle, "Другая задача", 0},
			{"Закрытая тема", "Закрытая задача", -10},
		} {
			topic := studyTopic{ID: topicID(task.topic), Title: task.topic}
			subject := topic.subject(course.id, plan.Title, topicID(task.title))
			if _, err := planner.study.store.AssessTopic(subject, studydata.Assessment{ExerciseID: "answer", Correct: true}, now.AddDate(0, 0, task.days)); err != nil {
				t.Fatal(err)
			}
		}
	}
	var course struct {
		ReviewCount  int `json:"review_count"`
		LessonsReady int `json:"lessons_ready"`
		LessonsTotal int `json:"lessons_total"`
	}
	read("/api/study/courses/algebra/topics", &course)
	if course.ReviewCount != 1 || course.LessonsReady != 1 || course.LessonsTotal != 2 {
		t.Fatalf("course agenda: %+v", course)
	}
	read(agendaPath, &agenda)
	if agenda.ReviewCount != 2 || agenda.Next == nil || agenda.Next.CourseID != "probability" ||
		agenda.Next.CourseTitle != "Теория вероятностей" || agenda.Next.TopicID != topicID("Основы") ||
		agenda.Next.TaskID != topicID("Задача") || agenda.Next.Title != "Основы" ||
		agenda.Next.Mode != "review" || !agenda.Next.Review {
		t.Fatalf("global agenda count=%d next=%+v", agenda.ReviewCount, agenda.Next)
	}
}
