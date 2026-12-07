package main

import (
	"embed"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	"github.com/krulsaidme0w/rmshad/internal/mathtext"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

//go:embed reader/page.html reader/style.css
var readerAssets embed.FS

var readerTemplate = template.Must(template.New("page.html").Funcs(template.FuncMap{
	"math":   readerMath,
	"status": readerTaskStatus,
}).ParseFS(readerAssets, "reader/page.html"))

type readerCourse struct {
	catalog.Course
	Topics, Complete, Problems int
}

type readerTopicLink struct {
	Title, URL, Progress string
	Selected             bool
}

type readerPage struct {
	Courses                        []readerCourse
	TopicCount, Solved, ExamPassed int
	Course                         catalog.Course
	Topic                          *studyTopic
	Figure                         template.URL
	ProblemPage, ProblemCount      int
	Topics                         []readerTopicLink
	Problems                       []topicTask
	Previous, Next                 *readerTopicLink
}

type studyReader struct {
	planner *coursePlanner
}

func newReader(planner *coursePlanner) http.Handler {
	reader := studyReader{planner}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", reader.library)
	mux.HandleFunc("GET /courses/{course}", reader.topic)
	mux.HandleFunc("GET /courses/{course}/topics/{topic}", reader.topic)
	mux.HandleFunc("GET /courses/{course}/topics/{topic}/pdf/{source}", reader.pdf)
	mux.HandleFunc("GET /reader.css", func(w http.ResponseWriter, _ *http.Request) {
		css, _ := readerAssets.ReadFile("reader/style.css")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(css)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "Open the reader through its localhost address.", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		mux.ServeHTTP(w, r)
	})
}

func (reader studyReader) library(w http.ResponseWriter, _ *http.Request) {
	courses := offlineCourses(reader.planner.directory, reader.planner.curriculum.HiddenCourses)
	if reader.planner.hasLocalExamArchive() {
		courses = append(courses, archiveCourse())
	}
	now := time.Now()
	var page readerPage
	for _, course := range courses {
		plan, err := reader.planner.readPlan(course.ID)
		if err != nil {
			continue
		}
		topics := reader.planner.topics(course.ID, plan, now)
		row := readerCourse{Course: course, Topics: len(topics)}
		for _, topic := range topics {
			solved, total := topicProgress(course.ID, topic)
			row.Complete += solved
			row.Problems += total
			page.ExamPassed += topic.ExamEvidence.Passed
		}
		if course.ID != examArchiveID {
			page.Solved += row.Complete
		}
		page.TopicCount += row.Topics
		page.Courses = append(page.Courses, row)
	}
	renderReader(w, page)
}

func (reader studyReader) courseTopics(course string) (catalog.Course, []studyTopic) {
	if !studyID.MatchString(course) || slices.Contains(reader.planner.curriculum.HiddenCourses, course) {
		return catalog.Course{}, nil
	}
	plan, err := reader.planner.readPlan(course)
	if err != nil || strings.TrimSpace(plan.Title) == "" {
		return catalog.Course{}, nil
	}
	return catalog.Course{ID: course, Title: courseDisplayTitle(plan.Title)}, reader.planner.topics(course, plan, time.Now())
}

func (reader studyReader) topic(w http.ResponseWriter, r *http.Request) {
	course, topics := reader.courseTopics(r.PathValue("course"))
	if course.ID == "" {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("topic")
	if id == "" && len(topics) > 0 {
		id = topics[0].ID
	}
	page := readerPage{Course: course}
	index := -1
	for i, topic := range topics {
		solved, total := topicProgress(course.ID, topic)
		item := readerTopicLink{Title: topic.Title, URL: readerTopicURL(course.ID, topic.ID), Selected: id == topic.ID}
		if total > 0 {
			item.Progress = fmt.Sprintf("%d / %d", solved, total)
		}
		page.Topics = append(page.Topics, item)
		if item.Selected {
			index = i
		}
	}
	if index >= 0 {
		page.Topic = &topics[index]
		// topicFigure emits a data URI for a validated PNG.
		page.Figure = template.URL(reader.planner.topicFigure(course.ID, page.Topic.ID))
		if index > 0 {
			page.Previous = &page.Topics[index-1]
		}
		if index+1 < len(topics) {
			page.Next = &page.Topics[index+1]
		}
		for _, task := range page.Topic.Tasks {
			if task.Origin != "quiz" {
				page.Problems = append(page.Problems, task)
			}
		}
		if course.ID == examArchiveID && len(page.Problems) > 0 {
			page.ProblemPage = 1
			page.ProblemCount = len(page.Problems)
			if query := r.URL.Query().Get("page"); query != "" {
				number, err := strconv.Atoi(query)
				if err != nil || number < 1 || number > page.ProblemCount {
					http.NotFound(w, r)
					return
				}
				page.ProblemPage = number
			}
			page.Problems = page.Problems[page.ProblemPage-1 : page.ProblemPage]
			page.Previous, page.Next = nil, nil
			if page.ProblemPage > 1 {
				page.Previous = readerProblemLink(course.ID, id, page.ProblemPage-1, page.ProblemCount)
			}
			if page.ProblemPage < page.ProblemCount {
				page.Next = readerProblemLink(course.ID, id, page.ProblemPage+1, page.ProblemCount)
			}
		} else if index := slices.IndexFunc(page.Problems, func(problem topicTask) bool {
			return problem.ID == page.Topic.ApplicationID
		}); index > 0 {
			problem := page.Problems[index]
			copy(page.Problems[1:index+1], page.Problems[:index])
			page.Problems[0] = problem
		}
	} else if id != "" {
		http.NotFound(w, r)
		return
	}
	renderReader(w, page)
}

func readerProblemLink(course, topic string, number, total int) *readerTopicLink {
	return &readerTopicLink{
		Title: fmt.Sprintf("Problem %d of %d", number, total),
		URL:   readerTopicURL(course, topic) + "?page=" + strconv.Itoa(number),
	}
}

func readerTaskStatus(task topicTask) string {
	if task.Exam != nil && len(task.Attempts) > 0 {
		first := task.Attempts[0]
		if first.Correct && !first.Assisted && first.Phase == "practice" {
			return "Independent pass"
		}
	}
	if task.Solved {
		if len(task.Attempts) > 0 && task.Attempts[len(task.Attempts)-1].Assisted {
			return "Solved with help"
		}
		return "Solved"
	}
	if len(task.Attempts) > 0 {
		return "Needs review"
	}
	return ""
}

func readerTopicURL(course, topic string) string {
	return "/courses/" + course + "/topics/" + topic
}

func renderReader(w http.ResponseWriter, page readerPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := readerTemplate.Execute(w, page); err != nil {
		log.Printf("render study reader: %v", err)
	}
}

func readerMath(source string) any {
	if rendered := mathtext.HTML(source, 19, 650); rendered != "" {
		// The math renderer escapes text and emits only generated formula images.
		return template.HTML(rendered)
	}
	return source
}

func readerSources(topic studyTopic) []sessionReference {
	var sources []sessionReference
	sources = append(sources, topic.Sources...)
	for _, task := range topic.Tasks {
		if task.Source != nil && !slices.Contains(sources, *task.Source) {
			sources = append(sources, *task.Source)
		}
	}
	return sources
}

func (reader studyReader) pdf(w http.ResponseWriter, r *http.Request) {
	_, topics := reader.courseTopics(r.PathValue("course"))
	topic := slices.IndexFunc(topics, func(topic studyTopic) bool { return topic.ID == r.PathValue("topic") })
	if topic < 0 {
		http.NotFound(w, r)
		return
	}
	sources := readerSources(topics[topic])
	index := slices.IndexFunc(sources, func(source sessionReference) bool {
		return readerSourceID(source) == r.PathValue("source")
	})
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	file, err := reader.openPDF(sources[index])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	http.ServeContent(w, r, path.Base(sources[index].Route), info.ModTime(), file)
}

func readerSourceID(source sessionReference) string {
	return topicID(fmt.Sprintf("%s#page=%d", source.Route, source.Number))
}

func (reader studyReader) openPDF(source sessionReference) (*os.File, error) {
	if strings.HasPrefix(source.Route, "/api/study/books/") {
		for _, book := range reader.planner.practiceBooks() {
			if book.route == source.Route {
				return reader.planner.books.OpenPDF(book.PDF)
			}
		}
		return nil, os.ErrNotExist
	}
	return reader.planner.study.finder.OpenPDF(studydata.PDF{Route: source.Route})
}
