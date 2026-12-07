package main

import "testing"

func TestCourseProgressWeightsProblemsAndKeepsExamEvidenceIndependent(t *testing.T) {
	topics := []studyTopic{
		{Tasks: []topicTask{{Solved: true}, {Origin: "quiz", Solved: true}},
			ExamEvidence: examEvidence{Passed: 0, Problems: 1}},
		{Tasks: []topicTask{{}, {}, {}}, ExamEvidence: examEvidence{Passed: 1, Problems: 2}},
	}
	if got := courseProgressPercent(foundationsCourseID, topics); got == nil || *got != 25 {
		t.Fatalf("expected 25%% across four practice problems, got %v", got)
	}
	if got := courseProgressPercent(examArchiveID, topics); got == nil || *got != 33 {
		t.Fatalf("expected one independent pass out of three, got %v", got)
	}
	if got := courseProgressPercent(foundationsCourseID, []studyTopic{{Tasks: []topicTask{{Origin: "quiz"}}}}); got != nil {
		t.Fatalf("a quiz-only course should not report practice progress, got %v", got)
	}
}
