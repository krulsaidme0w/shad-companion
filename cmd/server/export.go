package main

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/config"
	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

var worksheetName = regexp.MustCompile(`^(notes|worksheet|review|ink)-[a-f0-9]{20}\.pdf$`)
var inkAttemptID = regexp.MustCompile(`^ink-[a-f0-9]{64}$`)

func inkPDFName(attemptID string) string {
	if !inkAttemptID.MatchString(attemptID) {
		return ""
	}
	return attemptID[:len("ink-")+20] + ".pdf"
}

func exportStudy(cfg config.Settings, output io.Writer) error {
	store, err := studydata.Open(cfg.StudyFile)
	if err != nil {
		return err
	}
	data := filepath.Dir(cfg.StudyFile)
	planDir := filepath.Join(data, "plans")
	plans, err := os.ReadDir(planDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	curriculum, err := readAuthoredCurriculum(data)
	if err != nil {
		return err
	}
	planner := coursePlanner{study: studyService{store: store}, curriculum: curriculum,
		books: studydata.Finder{Directory: filepath.Join(data, "books")}}
	archive := tar.NewWriter(output)
	pdfs, err := exportWorksheets(archive, cfg.StudyArtifacts(), store)
	if err != nil {
		return err
	}
	now := time.Now()
	var index strings.Builder
	index.WriteString("# Подготовка к ШАД\n\n")
	index.WriteString("| Курс | Темы | Решено | К повторению | Время |\n| --- | ---: | ---: | ---: | ---: |\n")
	history := map[string][2]int{}
	records := map[string]studydata.Progress{}
	for _, record := range store.Records() {
		records[record.CourseID+"/"+record.MaterialID] = record
		for _, attempt := range record.TopicAttempts {
			if attempt.At.IsZero() {
				continue
			}
			day := attempt.At.Format(time.DateOnly)
			count := history[day]
			count[0]++
			if attempt.Correct {
				count[1]++
			}
			history[day] = count
		}
	}
	progress := store.Progress()
	for _, file := range plans {
		course := strings.TrimSuffix(file.Name(), ".json")
		if !file.Type().IsRegular() || course == file.Name() || !studyID.MatchString(course) {
			continue
		}
		plan, err := studydata.ReadPlan(filepath.Join(planDir, file.Name()))
		if err != nil {
			return err
		}
		name := plan.Title
		if name == "" {
			name = course
		}
		folder := path.Join("courses", course)
		topics := planner.topics(course, plan, now)
		var coursePage strings.Builder
		fmt.Fprintf(&coursePage, "# %s\n\n", titleLine(name))
		solved, total, due := 0, 0, 0
		for _, topic := range topics {
			solved += topic.Solved
			total += topic.Total
			due += topic.Due
			relative := path.Join("topics", topic.ID)
			fmt.Fprintf(&coursePage, "- [%s](%s/README.md) — решено %d из %d, повторить %d\n",
				titleLine(topic.Title), relative, topic.Solved, topic.Total, topic.Due)
			if err := exportTopic(archive, path.Join(folder, relative), pdfs, topic); err != nil {
				return err
			}
		}
		seconds := int64(0)
		for _, record := range progress {
			if record.CourseID == course {
				seconds += record.ReadSeconds + record.PracticeSeconds + record.PDFSeconds
			}
		}
		fmt.Fprintf(&index, "| [%s](%s/README.md) | %d | %d из %d | %d | %d мин |\n",
			strings.ReplaceAll(titleLine(name), "|", "\\|"), folder, len(topics), solved, total, due, seconds/60)
		if err := archiveText(archive, path.Join(folder, "README.md"), coursePage.String()); err != nil {
			return err
		}
	}
	days := make([]string, 0, len(history))
	for day := range history {
		days = append(days, day)
	}
	slices.Sort(days)
	if len(days) > 0 {
		index.WriteString("\n## История попыток\n\n| Дата | Попытки | Зачтено |\n| --- | ---: | ---: |\n")
		for _, day := range slices.Backward(days) {
			fmt.Fprintf(&index, "| %s | %d | %d |\n", day, history[day][0], history[day][1])
		}
	}
	state, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	if err := archiveText(archive, "progress.json", string(state)+"\n"); err != nil {
		return err
	}
	if err := archiveText(archive, "README.md", index.String()); err != nil {
		return err
	}
	return archive.Close()
}

func exportTopic(archive *tar.Writer, folder string, pdfs map[string][]string, topic studyTopic) error {
	var page strings.Builder
	fmt.Fprintf(&page, "# %s\n\nРешено %d из %d. К повторению %d.\n", titleLine(topic.Title), topic.Solved, topic.Total, topic.Due)
	section(&page, "Теория", topic.Theory)
	section(&page, "Определение", topic.Definition)
	if topic.Illustration != "" {
		fmt.Fprintf(&page, "\n## Схема\n\n```text\n%s\n```\n", topic.Illustration)
	}
	section(&page, "Вывод", topic.Derivation)
	section(&page, "Разобранный пример", topic.Example)
	section(&page, "Мой конспект", topic.Notes)
	artifactLinks(&page, pdfs[folder])
	for i, task := range topic.Tasks {
		relative := path.Join("tasks", task.ID)
		fmt.Fprintf(&page, "\n- [Задача %d](%s/README.md) — %s\n", i+1, relative, titleLine(task.Prompt))
		var work strings.Builder
		fmt.Fprintf(&work, "# Задача %d\n\n%s\n", i+1, task.Prompt)
		if !task.ReviewAt.IsZero() {
			fmt.Fprintf(&work, "\nСледующее повторение — %s.\n", task.ReviewAt.Format(time.DateOnly))
		}
		section(&work, "Черновик", task.Draft)
		for j, attempt := range task.Attempts {
			heading := fmt.Sprintf("Попытка %d", j+1)
			if !attempt.At.IsZero() {
				heading += " · " + attempt.At.Format(time.DateOnly)
			}
			outcome := "Стоит повторить"
			if attempt.Correct {
				outcome = "Зачтено"
			}
			if attempt.Assisted {
				outcome += " · была подсказка"
			}
			section(&work, heading, attempt.Answer+"\n\n**"+outcome+"**. "+attempt.Feedback)
		}
		taskFolder := path.Join(folder, relative)
		artifactLinks(&work, pdfs[taskFolder])
		if err := archiveText(archive, path.Join(taskFolder, "README.md"), work.String()); err != nil {
			return err
		}
	}
	return archiveText(archive, path.Join(folder, "README.md"), page.String())
}

func section(out *strings.Builder, heading, content string) {
	if content != "" {
		fmt.Fprintf(out, "\n## %s\n\n%s\n", heading, content)
	}
}

func titleLine(title string) string {
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]").Replace(strings.Join(strings.Fields(title), " "))
}

func artifactLinks(out *strings.Builder, names []string) {
	for _, name := range names {
		title := "Рабочий лист PDF"
		if strings.HasPrefix(name, "notes-") {
			title = "Конспект PDF"
		} else if strings.HasPrefix(name, "review-") {
			title = "Рукописное решение с комментариями"
		} else if strings.HasPrefix(name, "ink-") {
			title = "Сданный рукописный лист"
		}
		fmt.Fprintf(out, "\n- [%s](%s)\n", title, name)
	}
}

func archiveText(out *tar.Writer, name, content string) error {
	if err := out.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(content))}); err != nil {
		return err
	}
	_, err := io.WriteString(out, content)
	return err
}

func exportWorksheets(out *tar.Writer, directory string, store *studydata.Store) (map[string][]string, error) {
	links := map[string][]string{}
	root, err := os.OpenRoot(directory)
	if errors.Is(err, os.ErrNotExist) {
		return links, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(relative string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || !worksheetName.MatchString(entry.Name()) {
			return err
		}
		parts := strings.Split(relative, "/")
		if (len(parts) != 3 && len(parts) != 4) || !studyID.MatchString(parts[0]) || !studyID.MatchString(parts[1]) {
			return nil
		}
		folder := path.Join("courses", parts[0], "topics", parts[1])
		if len(parts) == 4 {
			if !studyID.MatchString(parts[2]) {
				return nil
			}
			folder = path.Join(folder, "tasks", parts[2])
		}
		if strings.HasPrefix(entry.Name(), "ink-") {
			if len(parts) != 4 {
				return nil
			}
			subject := (studyTopic{ID: parts[1]}).subject(parts[0], "", parts[2])
			if !slices.ContainsFunc(store.Record(subject).TopicAttempts, func(attempt studydata.Assessment) bool {
				return inkPDFName(attempt.ExerciseID) == entry.Name()
			}) {
				return nil
			}
		}
		if err := archiveWorksheet(out, root, relative, path.Join(folder, entry.Name())); err != nil {
			return err
		}
		links[folder] = append(links[folder], entry.Name())
		return nil
	})
	return links, err
}

func archiveWorksheet(out *tar.Writer, root *os.Root, file, name string) error {
	input, err := root.Open(file)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	var signature [5]byte
	if !info.Mode().IsRegular() || info.Size() <= 5 || info.Size() > 32<<20 {
		return fmt.Errorf("недопустимый размер рабочего PDF %s", name)
	}
	if _, err := io.ReadFull(input, signature[:]); err != nil || string(signature[:]) != "%PDF-" {
		return fmt.Errorf("не удалось прочитать рабочий PDF %s", name)
	}
	if err := out.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: info.Size()}); err != nil {
		return err
	}
	if _, err := out.Write(signature[:]); err != nil {
		return err
	}
	_, err = io.CopyN(out, input, info.Size()-5)
	return err
}
