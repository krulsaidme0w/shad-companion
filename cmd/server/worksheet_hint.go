package main

import (
	"fmt"
	"slices"
	"strings"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

func worksheetHintHistory(record studydata.Progress, worksheet string) []studydata.WorksheetComment {
	recent := slices.DeleteFunc(slices.Clone(record.RecentWorksheetHints), func(comment studydata.WorksheetComment) bool {
		return comment.Worksheet != worksheet
	})
	if len(recent) > 0 {
		return recent
	}
	// Older study data keeps only the last worksheet comment per page.
	for _, comment := range slices.Backward(record.WorksheetComments) {
		if comment.Worksheet == worksheet {
			return []studydata.WorksheetComment{comment}
		}
	}
	return nil
}

func worksheetHelpContext(topic studyTopic, task topicTask, previous []studydata.WorksheetComment) string {
	var prompt strings.Builder
	if len(previous) > 0 {
		prompt.WriteString("\nPrevious help for this worksheet, oldest first (context only):\n")
		for _, comment := range previous {
			fmt.Fprintf(&prompt, "Page %d: %q\n", comment.Page, firstRunes(comment.Text, 400))
		}
	}
	source := task.Source
	if source == nil && len(topic.Sources) > 0 {
		source = &topic.Sources[0]
	}
	if source != nil && source.Title != "" && source.Number > 0 {
		fmt.Fprintf(&prompt, "\nAvailable lesson reading: %q, pages %d–%d.", source.Title, source.Number, max(source.Number, source.Last))
	}
	if len(topic.Reading) > 0 {
		fmt.Fprintf(&prompt, "\nAvailable further reading: %q.", topic.Reading[0].Title)
	}
	return prompt.String()
}
