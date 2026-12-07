package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	moreExerciseStart      = regexp.MustCompile(`(?i)^(?:задача|задание|упражнение|exercise|problem|task)[ \t]*(?:[№#]?[ \t]*[0-9]+(?:[.][0-9]+)*[a-zа-яё]?)?(?:[ \t]*[.:)–—-][ \t]*|[ \t]+|$)`)
	moreExerciseNumber     = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)*[.)]|[0-9]+\.[0-9]+(?:\.[0-9]+)*)[ \t]+`)
	moreExerciseCollection = regexp.MustCompile(`(?i)задач|упражн|практик|задан|exercise|problem set|practice|homework|worksheet`)
	moreExerciseHeading    = regexp.MustCompile(`(?i)^(?:задачи(?: для самостоятельного решения)?|упражнения|задания|самостоятельная работа|exercises|problems|practice problems|problem set|worksheet)(?:\s+[0-9]+)?[.:]?$`)
	moreAnswerHeading      = regexp.MustCompile(`(?i)^(?:решения|ответы|подсказки|solutions|answers|hints)[.:]?$`)
	moreExerciseAnswer     = regexp.MustCompile(`(?i)(^[ \t]*|[.!?][ \t]+)(?:решение|решения|ответ|ответы|указание|подсказка|доказательство|solutions?|answers?|hints?|proof)(?:[ .:)–—-]|$)`)
)

// Only complete, explicitly marked exercises are copied out of the PDF text layer.
func sourceExerciseTexts(page string, numbered bool) []string {
	var exercises []string
	var lines []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(lines, "\n"))
		lines = nil
		body := strings.TrimSpace(moreExerciseNumber.ReplaceAllString(moreExerciseStart.ReplaceAllString(text, ""), ""))
		end := strings.TrimRight(body, ")]»”\"")
		if utf8.RuneCountInString(body) < 12 || utf8.RuneCountInString(text) > 1000 ||
			strings.ContainsRune(body, '\ufffd') || !strings.HasSuffix(end, ".") && !strings.HasSuffix(end, "?") && !strings.HasSuffix(end, "!") ||
			!strings.ContainsRune(body, '?') && !containsExerciseAction(body) {
			return
		}
		exercises = append(exercises, text)
	}
	for _, line := range strings.Split(page, "\n") {
		trimmed := strings.TrimSpace(line)
		if moreExerciseHeading.MatchString(trimmed) || moreAnswerHeading.MatchString(trimmed) {
			flush()
			numbered = moreExerciseHeading.MatchString(trimmed)
			continue
		}
		startsTask := moreExerciseStart.MatchString(trimmed) || numbered && moreExerciseNumber.MatchString(trimmed)
		if startsTask {
			flush()
		}
		if trimmed == "" || strings.Trim(trimmed, "0123456789") == "" {
			flush()
			continue
		}
		if !startsTask && len(lines) == 0 {
			continue
		}
		if answer := moreExerciseAnswer.FindStringIndex(line); len(answer) > 0 {
			end := answer[0]
			if end > 0 {
				lines = append(lines, line[:end+1])
			}
			flush()
			continue
		}
		lines = append(lines, strings.TrimRightFunc(line, unicode.IsSpace))
	}
	flush()
	return exercises
}

func moreWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
}

func moreTerms(text string) map[string]bool {
	result := map[string]bool{}
	for _, word := range moreWords(text) {
		switch word {
		case "или", "что", "для", "при", "это", "как", "который", "задача", "упражнение", "урок", "лекция", "через",
			"the", "and", "for", "from", "problem", "exercise", "worksheet", "help":
			continue
		}
		if utf8.RuneCountInString(word) < 3 || exerciseAction(word) != 0 {
			continue
		}
		result[firstRunes(word, 5)] = true
	}
	return result
}

func moreTopicScore(text string, query map[string]bool) int {
	var score int
	for term := range moreTerms(text) {
		if query[term] {
			score++
		}
	}
	return score
}

func exerciseDifficulty(task string) int {
	difficulty, actions := 1, 0
	for _, word := range moreWords(task) {
		if action := exerciseAction(word); action != 0 {
			actions++
			difficulty = max(difficulty, action)
		}
	}
	if actions > 1 || strings.Contains(task, "★") || strings.Contains(task, "(*)") {
		return 3
	}
	return difficulty
}

func containsExerciseAction(task string) bool {
	for _, word := range moreWords(task) {
		if exerciseAction(word) != 0 {
			return true
		}
	}
	return false
}

func exerciseAction(word string) int {
	switch word {
	case "найдите", "найти", "вычислите", "вычислить", "решите", "определите", "посчитайте", "постройте", "приведите", "проверьте", "укажите", "оцените",
		"find", "compute", "determine", "solve", "calculate", "construct", "give", "write", "list", "identify", "estimate":
		return 1
	case "докажите", "доказать", "покажите", "обоснуйте", "объясните", "выведите", "сравните", "охарактеризуйте", "исследуйте",
		"prove", "show", "justify", "explain", "derive", "compare", "characterize":
		return 2
	}
	return 0
}
