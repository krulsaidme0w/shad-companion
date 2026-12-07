package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type practiceBook struct {
	studydata.PDF
	route string
	size  int64
}

func (p *coursePlanner) practiceBooks() []practiceBook {
	if p.books.Directory == "" {
		return nil
	}
	entries, err := os.ReadDir(p.books.Directory)
	if err != nil {
		return nil
	}
	var books []practiceBook
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".pdf") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() > 64<<20 {
			continue
		}
		id := sha256.Sum256([]byte(name + "\x00" + strconv.FormatInt(info.Size(), 10)))
		books = append(books, practiceBook{
			PDF:   studydata.PDF{Title: strings.TrimSuffix(name, ".pdf"), Route: name},
			route: "/api/study/books/book-" + hex.EncodeToString(id[:12]) + ".pdf",
			size:  info.Size(),
		})
	}
	return books
}

func (p *coursePlanner) servePracticeBook(w http.ResponseWriter, r *http.Request) {
	for _, book := range p.practiceBooks() {
		if book.route != r.URL.Path {
			continue
		}
		file, err := p.books.OpenPDF(book.PDF)
		if err != nil {
			break
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || info.Size() > 64<<20 {
			break
		}
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeContent(w, r, filepath.Base(book.route), info.ModTime(), file)
		return
	}
	writeError(w, 404, "This textbook PDF is unavailable.")
}

// These English section terms connect the curated Russian topics to Basic Analysis I.
var bookTopicTerms = map[string]string{
	"Числовые множества":                                  "rational irrational real number",
	"Промежутки и операции над множествами":               "interval union intersection",
	"Функция, область определения и значения":             "domain range function",
	"Равномощность и попарные средние":                    "countable countability bijection",
	"Монотонность функций":                                "monotone increasing decreasing",
	"Обратная функция и корни":                            "inverse injective",
	"Непрерывность и производная":                         "continuous differentiable derivative",
	"Наибольшее и наименьшее значения функции на отрезке": "extremum maximum minimum",
	"Ролль и корни многочлена":                            "Rolle roots polynomial",
	"Телескопические суммы":                               "telescoping telescopes",
	"Степенные средние":                                   "power mean",
	"Неравенство Йенсена":                                 "Jensen convex",
	"Неравенство Коши и скалярное произведение":           "Cauchy Schwarz inner product",
}

func (p *coursePlanner) findBookProblem(ctx context.Context, topic studyTopic, books []practiceBook, focus string) moreExercise {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	query := topic.Title + " " + bookTopicTerms[topic.Title]
	var differentTopic map[string]bool
	if topic.Title == "Монотонность функций" {
		differentTopic = moreTerms("sequence последовательность")
	}
	topicTerms := moreTerms(query)
	selection := moreSelection{level: "focus", query: topicTerms, excluded: map[string]bool{}}
	if focus != "" {
		selection.query = moreTerms(focus)
	}
	for _, task := range topic.Tasks {
		selection.excluded[moreExerciseID(task.Prompt)] = true
	}
	for _, problem := range reviewedBookProblems(books, topic.Title) {
		id := moreExerciseID(problem.Prompt)
		if focus == "" && !selection.excluded[id] {
			return moreExercise{ID: id, Task: problem.Prompt, Origin: "book", Reference: &problem.Source}
		}
		selection.consider(problem.Prompt, "book", &problem.Source, true)
	}
	for _, book := range books {
		if ctx.Err() != nil {
			break
		}
		if len(book.reviewedProblems()) > 0 {
			continue
		}
		pages, err := p.books.TextPages(ctx, book.PDF)
		if err != nil {
			continue
		}
		for page, text := range pages {
			for _, problem := range sourceExerciseTexts(text, false) {
				if moreTopicScore(problem, differentTopic) > 0 ||
					(focus != "" && moreTopicScore(problem, topicTerms) == 0) {
					continue
				}
				ref := studydata.Page{Title: book.Title, Route: book.route, Number: page + 1}
				selection.consider(problem, "book", &ref, false)
			}
		}
	}
	return selection.best
}

func (t studyTopic) bookTask(problem studydata.BookProblem) topicTask {
	origin := problem.Origin
	if origin == "" {
		origin = "book"
	}
	task := topicTask{ID: topicID(problem.Prompt), Prompt: problem.Prompt, Origin: origin, Skill: t.Title}
	if problem.Source.Route != "" && problem.Source.Number > 0 {
		task.Source = &sessionReference{Page: problem.Source}
	}
	return task
}

func (t *studyTopic) addBookProblems(problems []studydata.BookProblem) {
	for _, problem := range problems {
		if slices.ContainsFunc(t.Tasks, func(existing topicTask) bool {
			return moreExerciseID(existing.Prompt) == moreExerciseID(problem.Prompt)
		}) {
			continue
		}
		task := t.bookTask(problem)
		task.Extra = true
		t.Tasks = append([]topicTask{task}, t.Tasks...)
	}
}
