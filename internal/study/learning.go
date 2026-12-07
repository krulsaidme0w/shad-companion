package study

import "strings"

type SkillEvidence struct {
	Skill    string
	Attempts []Assessment
}

type SkillSignal struct {
	Skill   string `json:"skill"`
	State   string `json:"state"`
	Correct int    `json:"correct"`
	Total   int    `json:"total"`
}

// Diagnose uses the first result and scheduled reviews from each distinct task.
func Diagnose(tasks []SkillEvidence) []SkillSignal {
	var signals []SkillSignal
	bySkill := make(map[string]int)
	for _, task := range tasks {
		for i := len(task.Attempts) - 1; i >= 0; i-- {
			attempt := task.Attempts[i]
			if attempt.Assisted || (i > 0 && attempt.Phase == "practice") {
				continue
			}
			key := strings.ToLower(strings.Join(strings.Fields(task.Skill), " "))
			index, found := bySkill[key]
			if !found {
				index = len(signals)
				bySkill[key] = index
				signals = append(signals, SkillSignal{Skill: task.Skill})
			}
			signal := &signals[index]
			signal.Total++
			if attempt.Correct {
				signal.Correct++
			}
			break
		}
	}
	for i := range signals {
		signal := &signals[i]
		switch {
		case signal.Correct < signal.Total:
			signal.State = "focus"
		case signal.Correct >= 2:
			signal.State = "strong"
		default:
			signal.State = "started"
		}
	}
	return signals
}
