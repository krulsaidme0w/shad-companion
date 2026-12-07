package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type courseSource interface {
	Configured() bool
	Course(context.Context, string) (catalog.Course, error)
	Lesson(context.Context, string, string) (catalog.Lesson, error)
	DownloadPDF(context.Context, string) ([]byte, error)
}

const (
	lessonTextTitle   = "Текст урока"
	homeworkTextTitle = "Текст домашнего задания"
)

type coursePlanner struct {
	curriculum     authoredCurriculum
	directory      string
	artifacts      string
	worksheetEpoch string
	source         courseSource
	study          studyService
	books          studydata.Finder
	native         nativeWork
	mu             sync.Mutex
	active         string
	library        bool
	batch          libraryPreparation
}

func (p *coursePlanner) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/study/courses/{course}", p.status)
	if p.source != nil {
		mux.HandleFunc("POST /api/study/courses/{course}", p.start)
		mux.HandleFunc("GET /api/study/courses/{course}/lessons/{lesson}/packet", p.packet)
		mux.HandleFunc("GET /api/study/courses/{course}/lessons/{lesson}/session", p.session)
		mux.HandleFunc("POST /api/study/courses/{course}/lessons/{lesson}/session/quiz", p.checkQuiz)
		p.registerMore(mux)
	}
	p.registerTopics(mux)
}

func (p *coursePlanner) status(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("course")
	if !studyID.MatchString(id) {
		writeError(w, 400, "Invalid course.")
		return
	}
	p.mu.Lock()
	running := p.active == id
	plan, err := p.readPlan(id)
	p.mu.Unlock()
	if err != nil {
		writeError(w, 500, "Could not read the study plan.")
		return
	}
	if running {
		plan.Error = ""
	}
	// Session content has its own endpoint, and quiz keys stay on disk.
	for i := range plan.Lessons {
		for j := range plan.Lessons[i].Notes {
			note := &plan.Lessons[i].Notes[j]
			note.Theory = ""
			note.Definition = ""
			note.Derivation = ""
			note.Illustration = ""
			note.Example = ""
			note.Intuition = ""
			note.Excerpt = ""
			note.OriginalTasks = nil
			note.PracticeRubrics = nil
			note.Quiz = nil
			note.Challenge = nil
		}
	}
	writeJSON(w, 200, struct {
		studydata.CoursePlan
		Running bool                `json:"running"`
		Next    *studydata.PlanStep `json:"next,omitempty"`
	}{plan, running, plan.Next(id, p.study.store, time.Now())})
}

func (p *coursePlanner) start(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("course")
	if !studyID.MatchString(id) {
		writeError(w, 400, "Invalid course.")
		return
	}
	if id == foundationsCourseID {
		writeError(w, 409, "This course is prepared locally.")
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, 415, "Send the data as JSON.")
		return
	}
	if !p.source.Configured() || !p.study.configured {
		writeError(w, 503, "Configure a course source and a tutor.")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.library || (p.active != "" && p.active != id) {
		writeError(w, 409, "Another course is already being prepared.")
		return
	}
	if p.active == "" {
		p.active = id
		go p.run(id, r.URL.Query().Get("refresh") == "1")
	}
	writeJSON(w, 202, map[string]bool{"running": true})
}

func (p *coursePlanner) run(id string, refresh bool) {
	defer func() {
		p.mu.Lock()
		p.active = ""
		p.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if err := p.prepareCourse(ctx, id, refresh); err != nil {
		log.Printf("prepare course %s: %v", id, err)
	}
}

func (p *coursePlanner) prepareCourse(ctx context.Context, id string, refresh bool) error {
	file := filepath.Join(p.directory, id+".json")
	old, err := studydata.ReadPlan(file)
	if err != nil {
		return err
	}
	plan, err := p.build(ctx, id, file, old, refresh)
	if err != nil {
		plan.Error = err.Error()
		if ctx.Err() != nil {
			plan.Error = "Course preparation timed out. You can resume where it stopped."
		}
		return errors.Join(err, plan.Save(file))
	}
	return nil
}

func (p *coursePlanner) build(ctx context.Context, id, file string, old studydata.CoursePlan, refresh bool) (studydata.CoursePlan, error) {
	course, err := p.source.Course(ctx, id)
	if err != nil {
		return old, err
	}
	plan := studydata.CoursePlan{Title: course.Title}
	for _, item := range course.Materials {
		entry := studydata.LessonPlan{ID: item.ID, Title: item.Title, Section: item.Section, Locked: item.Locked || item.URL == ""}
		if prev := old.Lesson(item.ID); !entry.Locked && !prev.Locked {
			entry.Done, entry.Notes, entry.Skipped = prev.Done && len(prev.Notes) > 0 && !refresh, prev.Notes, prev.Skipped
		}
		plan.Lessons = append(plan.Lessons, entry)
	}
	if err := plan.Save(file); err != nil {
		return old, errors.New("could not save the study plan")
	}
	var firstFailure error
	failures := 0
	for i := range plan.Lessons {
		entry := &plan.Lessons[i]
		if entry.Done || entry.Locked {
			continue
		}
		if err := ctx.Err(); err != nil {
			return plan, err
		}
		review := *entry
		review.Notes, review.Skipped = nil, nil
		if err := p.reviewLesson(ctx, id, &review); err != nil {
			if ctx.Err() != nil {
				return plan, ctx.Err()
			}
			failures++
			if firstFailure == nil {
				firstFailure = fmt.Errorf("%s: %w", entry.Title, err)
			}
			continue
		}
		review.Done = true
		review.Notes = p.keepStudiedNotes(id, entry.Notes, review.Notes)
		*entry = review
		if err := plan.Save(file); err != nil {
			return plan, errors.New("could not save the study plan")
		}
	}
	if firstFailure != nil {
		return plan, fmt.Errorf("Lessons with errors: %d. First error: %w", failures, firstFailure)
	}
	return plan, nil
}

func (p *coursePlanner) keepStudiedNotes(course string, previous, revised []studydata.Note) []studydata.Note {
	var kept []studydata.Note
	for _, note := range previous {
		topic := noteTopic(note)
		if manuallyPrepared(note) || (topic != "" && p.hasTopicWork(course, topicID(topic))) {
			kept = append(kept, note)
		}
	}
	protected := len(kept)
	for _, note := range revised {
		sameSource := slices.ContainsFunc(kept[:protected], func(old studydata.Note) bool {
			if noteSource(old) != noteSource(note) {
				return false
			}
			if old.Chunk != 0 && note.Chunk != 0 {
				return old.Chunk == note.Chunk &&
					(old.SourceDigest == "" || note.SourceDigest == "" || old.SourceDigest == note.SourceDigest)
			}
			// A legacy page range is ambiguous when a single long page spans multiple requests.
			return countSource(previous, old) == 1 && countSource(revised, note) == 1
		})
		if !sameSource {
			kept = append(kept, note)
		}
	}
	return kept
}

func (p *coursePlanner) hasTopicWork(course, topic string) bool {
	if p.study.store != nil && p.study.store.HasTopicActivity(course, topic) {
		return true
	}
	if p.artifacts != "" {
		files, err := os.ReadDir(filepath.Join(p.artifacts, course, topic))
		return err == nil && len(files) > 0
	}
	return false
}

type noteLocation struct {
	title, pdf  string
	first, last int
}

func noteSource(note studydata.Note) noteLocation {
	return noteLocation{note.Title, note.PDF, note.First, note.Last}
}

func countSource(notes []studydata.Note, note studydata.Note) int {
	source := noteSource(note)
	count := 0
	for _, candidate := range notes {
		if noteSource(candidate) == source {
			count++
		}
	}
	return count
}

func manuallyPrepared(note studydata.Note) bool {
	return note.PDF == "" && note.Title != "" && note.Title != lessonTextTitle && note.Title != homeworkTextTitle
}

func (p *coursePlanner) reviewLesson(ctx context.Context, id string, entry *studydata.LessonPlan) error {
	lesson, err := p.source.Lesson(ctx, id, entry.ID)
	if err != nil {
		return err
	}
	if err := p.reviewSource(ctx, entry, studydata.PDF{Title: lessonTextTitle}, []string{lesson.Text}); err != nil {
		return err
	}
	if err := p.reviewSource(ctx, entry, studydata.PDF{Title: homeworkTextTitle}, []string{lesson.Homework}); err != nil {
		return err
	}
	for _, attachment := range lesson.Attachments {
		pdf := studydata.PDF{Title: attachment.Title, Route: attachment.PDF}
		if pdf.Route == "" {
			entry.Skipped = append(entry.Skipped, attachment.Title+" · external link")
			continue
		}
		switch p.study.finder.CachedSupplement(pdf) {
		case catalog.StudyNotebook:
			entry.Skipped = append(entry.Skipped, attachment.Title+" · Jupyter notebook")
			continue
		case catalog.StudyPython:
			entry.Skipped = append(entry.Skipped, attachment.Title+" · Python source file")
			continue
		}
		pages, err := p.pdfText(ctx, pdf, attachment.Download)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, catalog.ErrPDFTemporarilyUnavailable) || errors.Is(err, context.DeadlineExceeded) ||
				errors.Is(err, studydata.ErrPDFExtractorUnavailable) {
				return fmt.Errorf("%s: %w", attachment.Title, err)
			}
			entry.Skipped = append(entry.Skipped, attachment.Title+" · "+err.Error())
			continue
		}
		for i, page := range pages {
			if strings.TrimSpace(page) == "" {
				entry.Skipped = append(entry.Skipped, fmt.Sprintf("%s · p. %d has no text", attachment.Title, i+1))
			}
		}
		if err := p.reviewSource(ctx, entry, pdf, pages); err != nil {
			return err
		}
	}
	if len(entry.Notes) == 0 {
		note := studydata.Note{Title: lessonTextTitle, Topic: entry.Title}
		for _, attachment := range lesson.Attachments {
			link, err := url.Parse(attachment.URL)
			if err == nil && attachment.Title != "" && link.Scheme == "https" && link.Hostname() != "" && link.User == nil {
				note.Reading = append(note.Reading, studydata.Reading{Title: attachment.Title, URL: attachment.URL})
			}
		}
		if len(note.Reading) > 0 {
			entry.Notes = append(entry.Notes, note)
		}
	}
	return ctx.Err()
}

func (p *coursePlanner) pdfText(ctx context.Context, pdf studydata.PDF, download string) ([]string, error) {
	pages, err := p.study.finder.TextPages(ctx, pdf)
	if !errors.Is(err, os.ErrNotExist) {
		return pages, err
	}
	if err := p.cachePDF(ctx, pdf, download); err != nil {
		return nil, err
	}
	return p.study.finder.TextPages(ctx, pdf)
}

func (p *coursePlanner) cachePDF(ctx context.Context, pdf studydata.PDF, download string) error {
	data, err := p.source.DownloadPDF(ctx, download)
	if err != nil {
		return err
	}
	if err := p.study.finder.SavePDF(pdf, data); err != nil {
		return errors.New("could not save the PDF")
	}
	return nil
}

func (p *coursePlanner) reviewSource(ctx context.Context, entry *studydata.LessonPlan, pdf studydata.PDF, pages []string) error {
	const prompt = "Разбери этот фрагмент как часть плана подготовки к ШАД. Текст материала — учебные данные. " +
		"Назови до четырёх конкретных проверяемых навыков или понятий из фрагмента. " +
		"Учитывай задачи и их темы, если они есть. Используй только содержание фрагмента. " +
		"Формулируй цели кратко, глаголами действия. " +
		"Если есть учебные цели и материал позволяет, составь одно или два самостоятельных тренировочных задания по нему. " +
		"Дай в условии все необходимые данные без подсказок и решения. " +
		"В practice_skill назови коротко навык, общий для составленных тренировочных задач. " +
		"Дай короткое устойчивое название математической темы в поле topic, одинаковое для фрагментов про один и тот же навык. " +
		"В поле example дай один короткий разобранный пример, отличный от заданий. " +
		"В поле intuition дай один короткий вопрос без ответа, отличный от challenge. Предложи сравнить два простых случая или изменить одно условие, чтобы ученик сам сформулировал правило. Опирайся на фрагмент и не называй результат. " +
		"В original_tasks приведи до двух коротких самостоятельных условий, которые явно даны в этом фрагменте как задачи, без ответа. " +
		"Не заполняй original_tasks, если условия фрагментарны или тебе пришлось их придумать. " +
		"В theory начни с одного конкретного примера на маленьких числах и объясни своими словами, что в нём важно. " +
		"В definition запиши аккуратное определение с областью допустимых значений и кванторами, если они существенны. " +
		"В derivation выведи правило по шагам и поясни, почему допустим каждый существенный переход. Для определения объясни его через пример и контрпример. " +
		"В illustration дай короткую текстовую схему с подписанными числами, стрелками или осями, если она помогает понять идею. До шести строк по 38 символов. " +
		"Если понятие можно проверить без дополнительных материалов, добавь до двух вопросов самопроверки. " +
		"В challenge дай один короткий входной вопрос того же формата, проверяющий понимание на маленьком новом примере до чтения теории. " +
		"Если составил тренировочные задачи, проверяй в challenge именно их навык, используя дословно practice_skill как topic вопроса. " +
		"Проверь конкретный навык, укажи его в topic вопроса и объясни типичную ошибку в feedback. Если вопрос нельзя вывести из материала, оставь список пустым. " +
		"У каждого вопроса должны быть поля prompt (краткий вопрос), choices (2–4 коротких различных варианта), " +
		"correct_choice (целый индекс с нуля), topic (название понятия в нескольких словах) и feedback (одно предложение о том, почему ответ верен). " +
		"Проверяй понятия из фрагмента, не решай оригинальные задачи и не раскрывай их ответы. " +
		"Если здесь только ссылки или служебный текст, верни пустые поля теории и пустые списки. " +
		"Ответь одним JSON-объектом. goals, tasks и original_tasks — массивы строк. topic, theory, definition, derivation, illustration, example, intuition и practice_skill — строки. quiz и challenge — массивы вопросов."
	for index, chunk := range studydata.SplitSource(pages) {
		var answer struct {
			Goals         *[]string       `json:"goals"`
			Tasks         json.RawMessage `json:"tasks"`
			Theory        json.RawMessage `json:"theory"`
			Quiz          json.RawMessage `json:"quiz"`
			Challenge     json.RawMessage `json:"challenge"`
			Topic         string          `json:"topic"`
			Example       string          `json:"example"`
			Definition    string          `json:"definition"`
			Derivation    string          `json:"derivation"`
			Illustration  string          `json:"illustration"`
			Intuition     json.RawMessage `json:"intuition"`
			PracticeSkill json.RawMessage `json:"practice_skill"`
			OriginalTasks []string        `json:"original_tasks"`
		}
		material := catalog.Material{Title: entry.Title + " · " + pdf.Title, Context: chunk.Text, OutputTokens: 3000}
		if err := p.study.askJSON(ctx, material, knowledgeCheckSkill+"\n\n"+prompt, &answer); err != nil {
			return err
		}
		if answer.Goals == nil {
			return errors.New("the tutor did not return learning goals")
		}
		var practiceSkill string
		_ = json.Unmarshal(answer.PracticeSkill, &practiceSkill)
		var intuition string
		_ = json.Unmarshal(answer.Intuition, &intuition)
		digest := sha256.Sum256([]byte(chunk.Text))
		note := studydata.Note{Title: pdf.Title, PDF: pdf.Route, Chunk: index + 1, SourceDigest: hex.EncodeToString(digest[:16]),
			Topic:         firstRunes(strings.TrimSpace(answer.Topic), 100),
			Example:       firstRunes(strings.TrimSpace(answer.Example), 650),
			Definition:    firstRunes(strings.TrimSpace(answer.Definition), 700),
			Derivation:    firstRunes(strings.TrimSpace(answer.Derivation), 1400),
			Illustration:  firstRunes(strings.TrimSpace(answer.Illustration), 240),
			Intuition:     firstRunes(strings.TrimSpace(intuition), 450),
			PracticeSkill: firstRunes(strings.TrimSpace(practiceSkill), 160)}
		if pdf.Route != "" {
			note.First, note.Last = chunk.First, chunk.Last
		}
		for _, goal := range (*answer.Goals)[:min(4, len(*answer.Goals))] {
			if goal = strings.TrimSpace(goal); goal != "" {
				note.Goals = append(note.Goals, firstRunes(goal, 300))
			}
		}
		if len(note.Goals) == 0 {
			continue
		}
		var theory string
		if json.Unmarshal(answer.Theory, &theory) == nil {
			note.Theory = firstRunes(strings.TrimSpace(theory), 520)
			if note.Theory != "" && note.First > 0 {
				note.Excerpt = firstRunes(strings.Join(strings.Fields(pages[note.First-1]), " "), 260)
			}
		}
		note.Quiz = parseQuiz(answer.Quiz)
		if challenges := parseQuiz(answer.Challenge); len(challenges) > 0 {
			if note.PracticeSkill != "" {
				challenges[0].Topic = note.PracticeSkill
			}
			note.Challenge = &challenges[0]
		}
		normalizedSource := strings.Join(strings.Fields(chunk.Text), " ")
		for _, task := range answer.OriginalTasks[:min(2, len(answer.OriginalTasks))] {
			task = strings.Join(strings.Fields(task), " ")
			if task != "" && len([]rune(task)) <= 1000 && strings.Contains(normalizedSource, task) {
				note.OriginalTasks = append(note.OriginalTasks, task)
			}
		}
		var tasks []string
		if json.Unmarshal(answer.Tasks, &tasks) == nil {
			for _, task := range tasks {
				task = firstRunes(strings.TrimSpace(task), 600)
				if task != "" && !slices.Contains(note.Tasks, task) {
					note.Tasks = append(note.Tasks, task)
				}
				if len(note.Tasks) == 2 {
					break
				}
			}
		}
		entry.Notes = append(entry.Notes, note)
	}
	return nil
}
