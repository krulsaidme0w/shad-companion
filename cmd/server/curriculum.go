package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type authoredCurriculum struct {
	Course        string                      `json:"course"`
	Lessons       map[string][]studydata.Note `json:"lessons"`
	Supplement    string                      `json:"supplement"`
	Exams         []pastExamProblem           `json:"exams"`
	HiddenCourses []string                    `json:"hidden_courses"`
}

func readAuthoredCurriculum(dataDir string) (authoredCurriculum, error) {
	var curriculum authoredCurriculum
	data, err := os.ReadFile(filepath.Join(dataDir, "curriculum.json"))
	if errors.Is(err, os.ErrNotExist) {
		return curriculum, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &curriculum)
	}
	if err != nil {
		return authoredCurriculum{}, fmt.Errorf("read local curriculum: %w", err)
	}
	return curriculum, nil
}

func (c authoredCurriculum) lessonsFor(course string, lessons []studydata.LessonPlan, keepTopic func(string) bool) []studydata.LessonPlan {
	if course != c.Course {
		return lessons
	}
	result := slices.Clone(lessons)
	for i := range result {
		lesson := &result[i]
		if lesson.Locked {
			continue
		}
		authored := c.Lessons[lesson.ID]
		if len(authored) == 0 {
			continue
		}
		notes := make([]studydata.Note, 0, len(authored)+len(lesson.Notes))
		var covered []string
		for _, note := range authored {
			if note.PDF != "" && !packetPDFRoute(course, lesson.ID, note.PDF) {
				continue
			}
			for _, original := range lesson.Notes {
				title := noteTopic(original)
				if title == note.Topic || (slices.Contains(note.LegacyTopics, title) &&
					(keepTopic == nil || !keepTopic(title))) {
					note.Tasks = appendUniqueTasks(note.Tasks, original.Tasks)
					note.OriginalTasks = appendUniqueTasks(note.OriginalTasks, original.OriginalTasks)
					note.Quiz = append(slices.Clone(note.Quiz), original.Quiz...)
					note.Challenge = original.Challenge
					note.PracticeSkill = original.PracticeSkill
					covered = append(covered, title)
				}
			}
			notes = append(notes, note)
			covered = append(covered, note.Topic)
		}
		for _, note := range lesson.Notes {
			if !slices.Contains(covered, noteTopic(note)) {
				notes = append(notes, note)
			}
		}
		lesson.Notes = notes
	}
	if index := slices.IndexFunc(result, func(lesson studydata.LessonPlan) bool {
		return lesson.ID == c.Supplement
	}); index >= 0 {
		warmup := result[index]
		copy(result[index:], result[index+1:])
		result[len(result)-1] = warmup
	}
	return result
}

func appendUniqueTasks(initial, additional []string) []string {
	tasks := slices.Clone(initial)
	for _, task := range additional {
		if strings.TrimSpace(task) != "" && !slices.Contains(tasks, task) {
			tasks = append(tasks, task)
		}
	}
	return tasks
}
