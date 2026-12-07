package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

const nativeQuizLabels = "ABCD"

type nativeConfirmation struct {
	token, attemptID, phase string
	page, choice, attempts  int
	reviewAt, expiresAt     time.Time
}

type nativeConfirmations struct {
	mu      sync.Mutex
	pending map[string]nativeConfirmation
}

func (c *nativeConfirmations) save(worksheet string, pending nativeConfirmation) {
	const maxPending = 64
	now := time.Now()
	pending.expiresAt = now.Add(10 * time.Minute)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil {
		c.pending = make(map[string]nativeConfirmation)
	}
	var oldestKey string
	var oldestTime time.Time
	for key, previous := range c.pending {
		if !previous.expiresAt.After(now) {
			delete(c.pending, key)
		} else if oldestKey == "" || previous.expiresAt.Before(oldestTime) {
			oldestKey, oldestTime = key, previous.expiresAt
		}
	}
	if _, exists := c.pending[worksheet]; !exists && len(c.pending) >= maxPending {
		delete(c.pending, oldestKey)
	}
	c.pending[worksheet] = pending
}

func (c *nativeConfirmations) get(worksheet, token string) (nativeConfirmation, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pending, exists := c.pending[worksheet]
	if exists && !pending.expiresAt.After(time.Now()) {
		delete(c.pending, worksheet)
		return nativeConfirmation{}, false
	}
	return pending, exists && pending.token == token
}

// A digest of the token and page lets a committed confirmation survive a restart.
func (input nativePageInput) confirmationHash() string {
	hash := sha256.Sum256([]byte(strconv.Itoa(input.Page) + ":" + input.Confirmation))
	return hex.EncodeToString(hash[:])
}

func (p *coursePlanner) previewNativeQuiz(w http.ResponseWriter, r *http.Request, input nativePageInput,
	task topicTask, pages []string, id, phase string,
) {
	choice, ok := p.native.readNativeQuiz(w, r, task, pages)
	if !ok || r.Context().Err() != nil {
		return
	}
	token := rand.Text()
	p.native.confirmations.save(input.Worksheet, nativeConfirmation{
		token: token, attemptID: id, phase: phase, page: input.Page, choice: choice,
		attempts: len(task.Attempts), reviewAt: task.ReviewAt,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"confirmation": token,
		"choice":       string(nativeQuizLabels[choice]),
		"submitted":    false,
	})
}

func (p *coursePlanner) confirmNativeQuiz(w http.ResponseWriter, input nativePageInput, task topicTask,
	id, phase, confirmationHash string,
) (studydata.Assessment, bool) {
	pending, ok := p.native.confirmations.get(input.Worksheet, input.Confirmation)
	if !ok {
		writeError(w, http.StatusGone, "This confirmation expired. Read the worksheet again.")
		return studydata.Assessment{}, false
	}
	if pending.attemptID != id || pending.page != input.Page {
		writeError(w, http.StatusConflict, "The worksheet or page changed. Read the handwriting again before confirming.")
		return studydata.Assessment{}, false
	}
	if pending.phase != phase || pending.attempts != len(task.Attempts) || !pending.reviewAt.Equal(task.ReviewAt) ||
		pending.choice >= len(task.Choices) {
		writeError(w, http.StatusConflict, learningStepChangedMessage)
		return studydata.Assessment{}, false
	}
	feedback := strings.TrimSpace(task.quiz.Feedback)
	if feedback == "" {
		feedback = "You selected " + string(nativeQuizLabels[pending.choice]) + "."
	}
	return studydata.Assessment{
		Answer: task.Choices[pending.choice], Correct: pending.choice == task.quiz.CorrectChoice, Feedback: feedback,
		ConfirmationHash: confirmationHash, ExpectedAttempts: pending.attempts,
	}, true
}
