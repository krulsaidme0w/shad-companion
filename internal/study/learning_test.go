package study

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDiagnoseCountsIndependentResultsOnDistinctTasks(t *testing.T) {
	result := Diagnose([]SkillEvidence{
		{Skill: "Множества", Attempts: []Assessment{{Correct: true}, {Correct: true}}},
		{Skill: "множества", Attempts: []Assessment{{Correct: true}}},
		{Skill: "Множества", Attempts: []Assessment{{Correct: true, Assisted: true}}},
		{Skill: "Инъекции", Attempts: []Assessment{{Correct: false, Phase: "challenge"}, {Correct: true, Phase: "practice"}, {Correct: true, Assisted: true}}},
		{Skill: "Биекции", Attempts: []Assessment{{Correct: true, Assisted: true}}},
		{Skill: "Сюръекции", Attempts: []Assessment{{Correct: true}}},
	})
	want := []SkillSignal{
		{Skill: "Множества", State: "strong", Correct: 2, Total: 2},
		{Skill: "Инъекции", State: "focus", Total: 1},
		{Skill: "Сюръекции", State: "started", Correct: 1, Total: 1},
	}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("signals = %+v, want %+v", result, want)
	}
}

func TestPracticeHintCannotAffectNextIndependentReview(t *testing.T) {
	store, _ := Open("")
	subject := Subject{CourseID: "algebra", MaterialID: "topic-kernel-projection"}
	now := time.Now()
	if _, err := store.SavePracticeHint(subject, 0, "", "черновик", "подсказка", now); err != nil {
		t.Fatal(err)
	}
	if saved := store.Record(subject); saved.Draft != "черновик" || saved.PendingHint != "подсказка" {
		t.Fatalf("hint did not save with draft: %+v", saved)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "practice", Phase: "practice", Correct: true, Assisted: true}, now); err != nil || !result.Assisted {
		t.Fatalf("practice = %+v, %v", result, err)
	}
	if _, err := store.SavePracticeHint(subject, 0, "черновик", "", "устаревшая подсказка", now); !errors.Is(err, ErrHintExpired) {
		t.Fatalf("outdated hint returned %v", err)
	}
	due := store.Record(subject).ReviewAt
	if _, err := store.SavePracticeHint(subject, 1, "черновик", "ещё один черновик", "новая подсказка", now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AssessTopic(subject, Assessment{ExerciseID: "stale", Phase: "practice"}, due); !errors.Is(err, ErrLearningPhaseChanged) {
		t.Fatalf("stale practice returned %v", err)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "review", Correct: true}, due); err != nil ||
		result.Assisted || result.Phase != "review" {
		t.Fatalf("independent review = %+v, %v", result, err)
	}
	if saved := store.Record(subject); saved.PendingHint != "" || saved.Streak != 1 {
		t.Fatalf("review did not replace the pending practice step: %+v", saved)
	}
}

func TestHintCannotOverwriteNewerDraftOrChangeSubmittedGrade(t *testing.T) {
	store, _ := Open("")
	subject := Subject{CourseID: "algebra", MaterialID: "topic-kernel-projection"}
	now := time.Now()
	if err := store.SaveDraft(subject, "новый черновик"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SavePracticeHint(subject, 0, "", "первый черновик", "подсказка", now); !errors.Is(err, ErrHintExpired) {
		t.Fatalf("outdated draft hint returned %v", err)
	}
	if _, err := store.SavePracticeHint(subject, 0, "новый черновик", "новый черновик", "подсказка", now); err != nil {
		t.Fatal(err)
	}
	// The answer began grading before the hint was available.
	result, err := store.AssessTopic(subject, Assessment{ExerciseID: "answer", Phase: "practice", Correct: true}, now)
	if err != nil || result.Assisted {
		t.Fatalf("independent answer = %+v, %v", result, err)
	}
}

func TestChallengeAnswerAndSkipCannotBothSucceed(t *testing.T) {
	store, _ := Open("")
	topic := Subject{CourseID: "algebra", MaterialID: "topic-kernel"}
	task := Subject{CourseID: "algebra", MaterialID: "topic-kernel-warmup"}
	attempt := Assessment{ExerciseID: "answer", Phase: "challenge", Correct: true}
	skipped := make(chan error, 1)
	go func() { skipped <- store.SkipChallenge(topic, "warmup") }()
	_, answerErr := store.AssessTopic(task, attempt, time.Now())
	skipErr := <-skipped
	if !((errors.Is(answerErr, ErrChallengeComplete) && skipErr == nil) ||
		(errors.Is(skipErr, ErrChallengeComplete) && answerErr == nil)) {
		t.Fatalf("answer error = %v, skip error = %v", answerErr, skipErr)
	}
	if answerErr == nil {
		if _, err := store.AssessTopic(task, attempt, time.Now()); err != nil || len(store.Record(task).TopicAttempts) != 1 {
			t.Fatalf("answer replay = %v", err)
		}
	}
}

func TestNativeFeedbackMarksOnlyTheAssessmentForItsPhaseAndRound(t *testing.T) {
	store, _ := Open("")
	subject := Subject{CourseID: "algebra", MaterialID: "topic-kernel-projection"}
	now := time.Now()
	if _, err := store.AssessTopic(subject, Assessment{ExerciseID: "first", Phase: "practice", Correct: true}, now); err != nil {
		t.Fatal(err)
	}
	due := store.Record(subject).ReviewAt
	if err := store.SaveNativeFeedback(subject, 0, due, "practice", now); !errors.Is(err, ErrHintExpired) {
		t.Fatalf("stale native feedback returned %v", err)
	}
	if err := store.SaveNativeFeedback(subject, 1, due, "practice", now); err != nil {
		t.Fatal(err)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "first"}, now); err != nil || result.Assisted {
		t.Fatalf("first assessment replay = %+v, %v", result, err)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "retry", Phase: "practice", Correct: true}, now); err != nil || !result.Assisted {
		t.Fatalf("practice after native feedback = %+v, %v", result, err)
	}
	if err := store.SaveNativeFeedback(subject, 2, due, "practice", now); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveNativeFeedback(subject, 2, due, "practice", due); !errors.Is(err, ErrLearningPhaseChanged) {
		t.Fatalf("practice feedback completing during review returned %v", err)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "review", Phase: "review", Correct: true}, due); err != nil || result.Assisted {
		t.Fatalf("review after practice feedback = %+v, %v", result, err)
	}
	secondDue := store.Record(subject).ReviewAt
	if err := store.SaveNativeFeedback(subject, 3, due, "review", secondDue); !errors.Is(err, ErrLearningPhaseChanged) {
		t.Fatalf("feedback from prior review round returned %v", err)
	}
	if err := store.SaveNativeFeedback(subject, 3, secondDue, "review", secondDue); err != nil {
		t.Fatal(err)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "second-review", Phase: "review", Correct: true}, secondDue); err != nil || !result.Assisted {
		t.Fatalf("review with native feedback = %+v, %v", result, err)
	}
	if result, err := store.AssessTopic(subject, Assessment{ExerciseID: "third-review", Phase: "review", Correct: true}, store.Record(subject).ReviewAt); err != nil || result.Assisted {
		t.Fatalf("next independent review = %+v, %v", result, err)
	}
}

func TestLegacyNativeFeedbackDoesNotCountAsReviewAssistance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	if err := os.WriteFile(path, []byte(`{"algebra/topic-kernel-projection":{"review_at":"2026-11-30T10:00:00Z","pending_native_feedback":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	subject := Subject{CourseID: "algebra", MaterialID: "topic-kernel-projection"}
	due := store.Record(subject).ReviewAt
	result, err := store.AssessTopic(subject, Assessment{ExerciseID: "review", Phase: "review", Correct: true}, due)
	if err != nil || result.Assisted {
		t.Fatalf("review after unscoped legacy feedback = %+v, %v", result, err)
	}
}

func TestNativeAssessmentRejectsStaleRoundEvenWhenPhaseMatches(t *testing.T) {
	store, _ := Open("")
	subject := Subject{CourseID: "algebra", MaterialID: "topic-kernel-projection"}
	now := time.Now()
	if _, err := store.AssessTopic(subject, Assessment{ExerciseID: "first", Phase: "practice", Correct: true}, now); err != nil {
		t.Fatal(err)
	}
	due := store.Record(subject).ReviewAt
	review := Assessment{ExerciseID: "review", Phase: "review", Correct: true, WorksheetKey: "review-sheet", ReviewAt: due}
	practice := Assessment{ExerciseID: "practice", Phase: "practice", Correct: true, WorksheetKey: "practice-sheet", ReviewAt: due}
	result, err := store.AssessTopic(subject, review, due)
	if err != nil || result.WorksheetKey != review.WorksheetKey || !result.NextReviewAt.Equal(store.Record(subject).ReviewAt) {
		t.Fatalf("review = %+v, %v", result, err)
	}
	if _, err := store.AssessTopic(subject, practice, due.Add(time.Minute)); !errors.Is(err, ErrLearningPhaseChanged) {
		t.Fatalf("stale practice after review returned %v", err)
	}
	nextDue := store.Record(subject).ReviewAt
	review.ExerciseID = "stale-review"
	if _, err := store.AssessTopic(subject, review, nextDue); !errors.Is(err, ErrLearningPhaseChanged) {
		t.Fatalf("stale review during a later review round returned %v", err)
	}
	review.ExerciseID = "review"
	replayed, err := store.AssessTopic(subject, review, nextDue)
	if err != nil || replayed != result || len(store.Record(subject).TopicAttempts) != 2 {
		t.Fatalf("replayed review = %+v, %v", replayed, err)
	}
}

func TestNativeConfirmationRejectsAnInterveningPracticeAttempt(t *testing.T) {
	store, _ := Open("")
	subject := Subject{CourseID: "algebra", MaterialID: "topic-kernel-projection"}
	now := time.Now()
	if _, err := store.AssessTopic(subject, Assessment{ExerciseID: "first", Phase: "practice", Correct: true}, now); err != nil {
		t.Fatal(err)
	}
	before := store.Record(subject)
	confirmation := Assessment{
		ExerciseID: "native-final", Phase: "practice", Correct: true, WorksheetKey: "practice-sheet",
		ReviewAt: before.ReviewAt, ConfirmationHash: "confirmation", ExpectedAttempts: len(before.TopicAttempts),
	}
	if _, err := store.AssessTopic(subject, Assessment{ExerciseID: "typed-retry", Phase: "practice", Correct: true}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AssessTopic(subject, confirmation, now); !errors.Is(err, ErrLearningPhaseChanged) {
		t.Fatalf("stale confirmation returned %v", err)
	}
	if got := len(store.Record(subject).TopicAttempts); got != 2 {
		t.Fatalf("recorded %d attempts, want 2", got)
	}
}
