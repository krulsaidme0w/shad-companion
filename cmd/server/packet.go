package main

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type packetAttachment struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	PDF   string `json:"pdf"`
}

type lessonPacket struct {
	Title       string             `json:"title"`
	Course      string             `json:"course"`
	Homework    string             `json:"homework"`
	Goals       []string           `json:"goals"`
	Tasks       []string           `json:"tasks"`
	References  []studydata.Page   `json:"references"`
	Attachments []packetAttachment `json:"attachments"`
}

func (p *coursePlanner) packet(w http.ResponseWriter, r *http.Request) {
	courseID, lessonID := r.PathValue("course"), r.PathValue("lesson")
	if !studyID.MatchString(courseID) || !studyID.MatchString(lessonID) {
		writeError(w, 400, "Invalid course or lesson.")
		return
	}
	if !p.source.Configured() {
		writeError(w, 503, "No external lesson source is configured.")
		return
	}
	ctx := r.Context()
	lesson, err := p.source.Lesson(ctx, courseID, lessonID)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	resolveCachedSupplements(p.study.finder, lesson.Attachments)
	plan, err := studydata.ReadPlan(filepath.Join(p.directory, courseID+".json"))
	if err != nil {
		plan = studydata.CoursePlan{}
	}
	entry := plan.Lesson(lessonID)
	courseTitle := plan.Title
	if courseTitle == "" {
		course, _ := p.source.Course(ctx, courseID)
		courseTitle = course.Title
		if courseTitle == "" {
			courseTitle = courseID
		}
	}
	packet := lessonPacket{
		Title: lesson.Title, Course: courseTitle, Homework: lesson.Homework,
		Goals: append([]string{}, entry.Goals()...), Tasks: []string{},
		References: []studydata.Page{}, Attachments: []packetAttachment{},
	}
	for _, note := range entry.Notes {
		for _, task := range note.Tasks {
			if !slices.Contains(packet.Tasks, task) {
				packet.Tasks = append(packet.Tasks, task)
			}
		}
	}
	hasHomeworkPDF := false
	for _, attachment := range lesson.Attachments {
		if attachment.Section == "homework" {
			packet.Attachments = append(packet.Attachments, packetAttachment{attachment.Title, attachment.URL, attachment.PDF})
			hasHomeworkPDF = hasHomeworkPDF || attachment.PDF != ""
		}
	}
	goals := firstRunes(strings.Join(packet.Goals, "\n"), 3200)
	if strings.TrimSpace(lesson.Homework+goals) != "" || hasHomeworkPDF {
		files, excerpts := p.preparePacketPDFs(ctx, courseID, lessonID, lesson.Attachments)
		if len(excerpts) > 0 {
			packet.Homework = strings.TrimSpace(strings.Join(append([]string{packet.Homework}, excerpts...), "\n\n"))
		}
		query := strings.TrimSpace(firstRunes(packet.Homework, 6000) + "\n" + goals)
		if query != "" {
			packet.References = p.packetReferences(ctx, courseID, lessonID, plan, files, query)
		}
	}
	writeJSON(w, 200, packet)
}

func (p *coursePlanner) preparePacketPDFs(ctx context.Context, courseID, lessonID string,
	attachments []catalog.Attachment,
) ([]studydata.PDF, []string) {
	finder := p.study.finder
	if finder.Directory == "" || finder.Extractor == "" {
		return nil, nil
	}
	var files []studydata.PDF
	var excerpts []string
	remaining := 6000
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for _, attachment := range attachments {
		if !packetPDFRoute(courseID, lessonID, attachment.PDF) {
			continue
		}
		pdf := studydata.PDF{Title: attachment.Title, Route: attachment.PDF}
		homework := attachment.Section == "homework"
		if !homework {
			files = append(files, pdf)
		}
		if ctx.Err() != nil || (homework && remaining <= 0) {
			continue
		}
		if attachment.Download != "" && !finder.HasPDF(pdf) {
			_ = p.cachePDF(ctx, pdf, attachment.Download)
		}
		if homework {
			pages, err := finder.FirstPages(ctx, pdf, 3)
			if err != nil {
				continue
			}
			body := strings.TrimSpace(strings.Join(pages, "\n\n"))
			text := firstRunes(body, remaining)
			remaining -= utf8.RuneCountInString(text)
			if len(text) < len(body) {
				text += "…"
			}
			if text != "" {
				excerpts = append(excerpts, attachment.Title+" · фрагмент PDF\n"+text)
			}
		}
	}
	return files, excerpts
}

func (p *coursePlanner) packetReferences(ctx context.Context, courseID, lessonID string,
	plan studydata.CoursePlan, files []studydata.PDF, query string,
) []studydata.Page {
	references := []studydata.Page{}
	pdfLessons := map[string]string{}
	for _, pdf := range files {
		pdfLessons[pdf.Route] = lessonID
	}
	for _, entry := range plan.Lessons {
		if entry.ID == lessonID || entry.Locked || !studyID.MatchString(entry.ID) {
			continue
		}
		for _, note := range entry.Notes {
			if _, seen := pdfLessons[note.PDF]; seen || !packetPDFRoute(courseID, entry.ID, note.PDF) {
				continue
			}
			pdfLessons[note.PDF] = entry.ID
			files = append(files, studydata.PDF{Title: note.Title, Route: note.PDF})
		}
	}
	matches := p.study.finder.FindPages(ctx, files, query, 16)
	verifyCtx, cancelVerify := context.WithTimeout(ctx, 8*time.Second)
	defer cancelVerify()
	checked := map[string]map[string]string{}
	for _, page := range matches {
		sourceID := pdfLessons[page.Route]
		if sourceID != lessonID {
			allowed, ok := checked[sourceID]
			if !ok {
				allowed = map[string]string{}
				checked[sourceID] = allowed
				if source, err := p.source.Lesson(verifyCtx, courseID, sourceID); err == nil {
					for _, attachment := range source.Attachments {
						if attachment.Section != "homework" {
							allowed[attachment.PDF] = attachment.Title
						}
					}
				}
			}
			var allowedPage bool
			page.Title, allowedPage = allowed[page.Route]
			if !allowedPage {
				continue
			}
		}
		references = append(references, page)
		if len(references) == 4 {
			break
		}
	}
	return references
}

func packetPDFRoute(courseID, lessonID, route string) bool {
	prefix := "/api/courses/" + courseID + "/lessons/" + lessonID + "/pdf/"
	file, ok := strings.CutPrefix(route, prefix)
	name, pdf := strings.CutSuffix(file, ".pdf")
	return ok && pdf && studyID.MatchString(name)
}

func resolveCachedSupplements(finder studydata.Finder, attachments []catalog.Attachment) {
	for i := range attachments {
		file := &attachments[i]
		if kind := finder.CachedSupplement(studydata.PDF{Route: file.PDF}); kind != "" {
			file.Kind, file.PDF = string(kind), ""
		}
	}
}
