package main

import (
	"path/filepath"
	"slices"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

const examArchiveID = "shad-exam-archive"
const examArchiveTitle = "SHAD Past Exams"
const linearAlgebra = "Linear Algebra"

func archiveCourse() catalog.Course {
	return catalog.Course{ID: examArchiveID, Title: examArchiveTitle}
}

func (p *coursePlanner) hasLocalExamArchive() bool {
	return !slices.Contains(p.curriculum.HiddenCourses, examArchiveID) &&
		slices.ContainsFunc(p.curriculum.Exams, func(problem pastExamProblem) bool { return problem.Course == examArchiveID })
}

func (p *coursePlanner) readPlan(course string) (studydata.CoursePlan, error) {
	if course == examArchiveID {
		if p.hasLocalExamArchive() {
			return examArchivePlan(), nil
		}
		return studydata.CoursePlan{}, nil
	}
	return studydata.ReadPlan(filepath.Join(p.directory, course+".json"))
}

func examArchivePlan() studydata.CoursePlan {
	plan := studydata.CoursePlan{Title: examArchiveTitle}
	for _, title := range []string{
		linearAlgebra, "Limits and Derivatives", "Probability and Statistics", "Combinatorics and Graphs", "Logic and Sets",
	} {
		plan.Lessons = append(plan.Lessons, studydata.LessonPlan{
			Done: true, Notes: []studydata.Note{{Topic: title}},
		})
	}
	return plan
}
