package main

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/remarkable"
)

const nativeHandoffMarker = "/run/shad-worksheet.ready"

type worksheetOpen struct {
	Document     string `json:"document"`
	Key          string `json:"worksheet"`
	Window       int    `json:"window"`
	Percent      int    `json:"percent"`
	Quiz         bool   `json:"quiz"`
	Exam         bool   `json:"exam"`
	Theory       bool   `json:"theory,omitempty"`
	PracticeNote bool   `json:"practice_note,omitempty"`
	Course       string `json:"course,omitempty"`
	Topic        string `json:"topic,omitempty"`
}

type worksheetHandoff struct {
	mu      sync.Mutex
	request worksheetOpen
	until   time.Time
}

func (p *coursePlanner) openNativeWorksheet(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Key          string `json:"worksheet"`
		Window       *int   `json:"window"`
		Course       string `json:"course,omitempty"`
		Topic        string `json:"topic,omitempty"`
		PracticeNote bool   `json:"practice_note,omitempty"`
	}
	if !readTopicInput(w, r, &input) {
		return
	}
	if !worksheetKeyPattern.MatchString(input.Key) || input.Window == nil || *input.Window < 0 || *input.Window >= 10_000_000 {
		writeError(w, 400, "Invalid worksheet window.")
		return
	}
	if !localTabletRequest(r) || !nativeReviewInstalled(nativeHandoffMarker) {
		writeError(w, 503, "Open the worksheet in My Files.")
		return
	}
	target := worksheetOpen{Key: input.Key, Window: *input.Window, Percent: -1}
	if input.PracticeNote {
		if input.Course == examArchiveID || !p.canReadPracticeInk() ||
			!p.matchesPracticeWorksheet(input.Course, input.Topic, input.Key) {
			writeError(w, 404, "This note is not linked to the topic.")
			return
		}
		r.SetPathValue("course", input.Course)
		r.SetPathValue("topic", input.Topic)
		if _, _, ok := p.requestedTopic(w, r); !ok {
			return
		}
		target.PracticeNote = true
	} else if input.Course != "" || input.Topic != "" {
		r.SetPathValue("course", input.Course)
		r.SetPathValue("topic", input.Topic)
		if _, _, ok := p.requestedTheory(w, r); !ok {
			return
		}
		if input.Key != p.theoryWorksheetKey(input.Course, input.Topic) {
			writeError(w, 404, "This sheet is not linked to the topic.")
			return
		}
		target.Theory = true
		target.Course, target.Topic = input.Course, input.Topic
	} else {
		topic, task, subject, ok := p.worksheetTask(input.Key)
		if !ok {
			writeError(w, 404, "This worksheet is not linked to a problem in Companion.")
			return
		}
		target.Percent, target.Quiz, target.Exam = worksheetPercent(subject.CourseID, topic), task.quiz != nil, task.Exam != nil
	}
	document, _, err := remarkable.WorksheetDocument(r.Context(), input.Key)
	if document == "" || err != nil {
		writeError(w, 404, "Could not locate the worksheet in My Files.")
		return
	}
	handoff := &p.native.worksheetOpen
	handoff.mu.Lock()
	target.Document = document
	handoff.request = target
	handoff.until = time.Now().Add(10 * time.Second)
	handoff.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"requested": true})
}

func (p *coursePlanner) takeNativeWorksheet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTabletRequest(r) {
		writeError(w, 403, "Tablet connection required.")
		return
	}
	handoff := &p.native.worksheetOpen
	handoff.mu.Lock()
	request := handoff.request
	expires := handoff.until
	handoff.request = worksheetOpen{}
	handoff.mu.Unlock()
	if request.Document == "" || time.Now().After(expires) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, 200, request)
}

func localTabletRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(host).IsLoopback()
}
