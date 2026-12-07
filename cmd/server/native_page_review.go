package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/mathtext"
	"github.com/krulsaidme0w/rmshad/internal/remarkable"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

var worksheetKeyPattern = regexp.MustCompile(`^[a-f0-9]{24}$`)

type nativePageInput struct {
	Worksheet    string                     `json:"worksheet"`
	Page         int                        `json:"page"`
	FontSize     int                        `json:"font_size"`
	Width        int                        `json:"width"`
	Submit       bool                       `json:"submit"`
	Hint         bool                       `json:"hint"`
	Confirmation string                     `json:"confirmation"`
	Anchor       *studydata.WorksheetAnchor `json:"anchor,omitempty"`
}

func (p *coursePlanner) reviewNativePage(w http.ResponseWriter, r *http.Request) {
	var input nativePageInput
	if !readTopicInput(w, r, &input) {
		return
	}
	if !worksheetKeyPattern.MatchString(input.Worksheet) || input.Page < 1 || input.Page > 1000 {
		writeError(w, 400, "Invalid worksheet or page.")
		return
	}
	if input.Hint && (input.Submit || input.Confirmation != "") {
		writeError(w, 400, "Choose Hint or Review.")
		return
	}
	if a := input.Anchor; a != nil && (math.Abs(a.X) > 1e7 || math.Abs(a.Y) > 1e7 ||
		a.Width < 0 || a.Width > 1e7 || a.Height < 0 || a.Height > 1e7) {
		writeError(w, 400, "Invalid worksheet position.")
		return
	}
	work := &p.native
	if work.queue == "" || work.renderer == "" || work.exportWorksheet == nil {
		writeError(w, 503, "Handwriting review needs Codex and the reMarkable PDF tools.")
		return
	}
	topic, task, subject, ok := p.worksheetTask(input.Worksheet)
	if !ok {
		if input.Confirmation != "" {
			writeError(w, http.StatusGone, "This worksheet is no longer available to confirm.")
			return
		}
		writeError(w, 404, "This worksheet is not linked to a problem in Companion.")
		return
	}
	if task.Exam != nil && !input.Submit && !input.Hint {
		writeError(w, 409, "Submit your independent solution to see feedback.")
		return
	}
	if input.Confirmation != "" && task.quiz == nil {
		writeError(w, http.StatusBadRequest, "This worksheet does not use quiz confirmation.")
		return
	}
	if task.WorksheetKey != input.Worksheet && input.Confirmation == "" && (task.quiz != nil || !input.Submit) {
		writeError(w, http.StatusConflict, learningStepChangedMessage)
		return
	}
	if work.inspect == nil && input.Confirmation == "" {
		writeError(w, 503, "Handwriting review needs Codex.")
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(125 * time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "shad-page-review-")
	if err != nil {
		writeError(w, 500, "Could not prepare the review.")
		return
	}
	defer os.RemoveAll(dir)
	pdf := filepath.Join(dir, "worksheet.pdf")
	if err := exportReviewPDF(ctx, work.exportWorksheet, input.Worksheet, pdf); err != nil {
		switch {
		case errors.Is(err, remarkable.ErrWorksheetMissing):
			writeError(w, 404, "Keep the worksheet in My Files with its ID in the name.")
		case errors.Is(err, remarkable.ErrWorksheetAmbiguous):
			writeError(w, 409, "More than one worksheet has this ID. Keep one copy in My Files.")
		default:
			writeError(w, 502, "Could not export the worksheet. Check USB web interface.")
		}
		return
	}
	if input.Submit || (task.quiz != nil && !input.Hint) {
		pages, err := renderHandwriting(ctx, work.renderer, pdf)
		if err != nil {
			writeError(w, 422, err.Error())
			return
		}
		if input.Page > len(pages) {
			writeError(w, 422, "This page is missing from the exported worksheet.")
			return
		}
		p.reviewNativeAttempt(w, r, input, topic, task, subject, pdf, pages)
		return
	}
	page, _, err := renderReviewPage(ctx, work.renderer, pdf, input.Page)
	if err != nil {
		writeError(w, 422, err.Error())
		return
	}
	var previous []studydata.WorksheetComment
	if input.Hint {
		record := p.study.store.Record(subject)
		previous = worksheetHintHistory(record, input.Worksheet)
	}
	comments, ok := work.reviewPages(w, r, topic, task, []string{page}, input.Page, input.Hint, previous)
	if !ok {
		return
	}
	var feedback []string
	now := time.Now()
	for i := range comments {
		comments[i].Anchor = input.Anchor
		comments[i].At = now
		feedback = append(feedback, comments[i].Text)
	}
	saved := studydata.WorksheetComment{
		Worksheet: input.Worksheet, Page: input.Page, Text: strings.Join(feedback, "\n\n"), Anchor: input.Anchor, Hint: input.Hint,
	}
	if p.saveNativeFeedback(w, subject, task, saved) {
		writeJSON(w, 200, input.result(comments, false))
	}
}

func (p *coursePlanner) nativeWorksheetDetails(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, err := strconv.Atoi(query.Get("page"))
	key := query.Get("worksheet")
	if err != nil || page < 1 || page > 1000 || !worksheetKeyPattern.MatchString(key) {
		writeError(w, 400, "Invalid worksheet or page.")
		return
	}
	topic, task, subject, ok := p.worksheetTask(key)
	if !ok {
		writeError(w, 404, "This worksheet is not linked to a problem in Companion.")
		return
	}
	var comments []handwritingComment
	submitted, correct := false, false
	for _, attempt := range slices.Backward(task.Attempts) {
		if attempt.WorksheetKey == key && max(attempt.WorksheetPage, 1) == page {
			comments = append(comments, handwritingComment{Page: page, Text: attempt.Feedback, Anchor: attempt.WorksheetAnchor, At: attempt.At})
			submitted, correct = true, attempt.Correct
			break
		}
	}
	for _, comment := range p.study.store.Record(subject).WorksheetComments {
		if comment.Worksheet == key && comment.Page == page {
			comments = append(comments, handwritingComment{Page: page, Text: comment.Text, Anchor: comment.Anchor, At: comment.At})
		}
	}
	size, _ := strconv.Atoi(query.Get("font_size"))
	width, _ := strconv.Atoi(query.Get("width"))
	input := nativePageInput{FontSize: size, Width: width}
	result := input.result(comments, submitted)
	result["correct"] = correct
	result["quiz"] = task.quiz != nil
	result["exam"] = task.Exam != nil
	result["percent"] = worksheetPercent(subject.CourseID, topic)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, result)
}

func worksheetPercent(course string, topic studyTopic) int {
	solved, total := topicProgress(course, topic)
	if percent := progressPercent(solved, total); percent != nil {
		return *percent
	}
	return -1
}

func (input nativePageInput) result(comments []handwritingComment, submitted bool) map[string]any {
	paragraphs := make([]string, 0, len(comments))
	for i := range comments {
		comment := &comments[i]
		paragraphs = append(paragraphs, comment.Text)
		if comment.Anchor != nil {
			comment.HTML = mathtext.HTML(comment.Text, input.FontSize, input.Width)
		}
	}
	return map[string]any{
		"comments":  comments,
		"html":      mathtext.HTML(strings.Join(paragraphs, "\n\n"), input.FontSize, input.Width),
		"submitted": submitted,
	}
}

func (p *coursePlanner) worksheetTask(key string) (studyTopic, topicTask, studydata.Subject, bool) {
	if topic, task, subject, found := p.worksheetInPlan(key, examArchiveID, examArchivePlan()); found {
		return topic, task, subject, true
	}
	entries, err := os.ReadDir(p.directory)
	if err != nil {
		return studyTopic{}, topicTask{}, studydata.Subject{}, false
	}
	for _, entry := range entries {
		course, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !entry.Type().IsRegular() || !studyID.MatchString(course) {
			continue
		}
		plan, err := studydata.ReadPlan(filepath.Join(p.directory, entry.Name()))
		if err != nil {
			continue
		}
		if topic, task, subject, found := p.worksheetInPlan(key, course, plan); found {
			return topic, task, subject, true
		}
	}
	return studyTopic{}, topicTask{}, studydata.Subject{}, false
}

func (p *coursePlanner) worksheetInPlan(key, course string, plan studydata.CoursePlan) (studyTopic, topicTask, studydata.Subject, bool) {
	for _, topic := range p.topics(course, plan, time.Now()) {
		for _, task := range topic.Tasks {
			if task.WorksheetKey == key || historicalWorksheetKey(course, topic, task, key) {
				return topic, task, topic.subject(course, plan.Title, task.ID), true
			}
		}
	}
	return studyTopic{}, topicTask{}, studydata.Subject{}, false
}

func historicalWorksheetKey(course string, topic studyTopic, task topicTask, key string) bool {
	for _, attempt := range task.Attempts {
		if attempt.WorksheetKey == key {
			return true
		}
		if attempt.WorksheetKey == "" && strings.HasPrefix(attempt.ExerciseID, "ink-") &&
			key == topicID(course+"/"+topic.ID+"/"+task.ID) {
			return true
		}
	}
	return false
}
