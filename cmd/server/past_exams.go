package main

import (
	"fmt"
	"strings"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type examReference struct {
	Year    int    `json:"year"`
	Variant string `json:"variant,omitempty"`
	Number  int    `json:"number"`
	URL     string `json:"url"`
	rubric  string
}

type examEvidence struct {
	Problems int `json:"problems"`
	Passed   int `json:"passed"`
}

func (e *examEvidence) add(attempts []studydata.Assessment) {
	e.Problems++
	if len(attempts) > 0 && attempts[0].Correct && !attempts[0].Assisted && attempts[0].Phase == "practice" {
		e.Passed++
	}
}

type pastExamProblem struct {
	Course  string `json:"course"`
	Topic   string `json:"topic"`
	Year    int    `json:"year"`
	Variant string `json:"variant,omitempty"`
	Number  int    `json:"number"`
	Prompt  string `json:"prompt"`
	Rubric  string `json:"rubric"`
	URL     string `json:"url"`
}

func (t *studyTopic) addPastExams(course string, problems []pastExamProblem) {
	for _, problem := range problems {
		if problem.Course != course || !strings.EqualFold(t.Title, problem.Topic) ||
			problem.Year < 1 || problem.Number < 1 || problem.Rubric == "" ||
			(!strings.HasPrefix(problem.URL, "https://shad.yandex.ru/") &&
				!strings.HasPrefix(problem.URL, "https://yastatic.net/s3/academy/") &&
				!strings.HasPrefix(problem.URL, "https://yastatic.net/s3/education-portal/media/") &&
				!strings.HasPrefix(problem.URL, "https://efiminem.github.io/supershad/") &&
				!strings.HasPrefix(problem.URL, "https://habr.com/ru/")) {
			continue
		}
		identity := fmt.Sprintf("shad-exam/%d/%d", problem.Year, problem.Number)
		if problem.Variant != "" {
			identity += "/" + problem.Variant
		}
		t.addTask(topicTask{
			ID: topicID(identity), Prompt: problem.Prompt,
			Origin: "exam", Skill: t.Title, Exam: &examReference{
				Year: problem.Year, Variant: problem.Variant, Number: problem.Number, URL: problem.URL, rubric: problem.Rubric,
			},
		})
	}
}

func (t topicTask) gradingGuide() string {
	rubric := t.rubric
	if t.Exam != nil {
		rubric = t.Exam.rubric
	}
	if rubric == "" {
		return ""
	}
	return "\nPrivate grading reference. Require a valid argument and accept equivalent solutions. " +
		"Use the reference to assess the submitted work. Do not write out the reference solution in feedback. " + rubric
}
