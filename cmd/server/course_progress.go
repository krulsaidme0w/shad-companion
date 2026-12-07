package main

func topicProgress(course string, topic studyTopic) (complete, total int) {
	if course == examArchiveID {
		return topic.ExamEvidence.Passed, topic.ExamEvidence.Problems
	}
	for _, task := range topic.Tasks {
		if task.Origin == "quiz" || task.Extra {
			continue
		}
		total++
		if task.Solved {
			complete++
		}
	}
	return complete, total
}

func courseProgressPercent(course string, topics []studyTopic) *int {
	solved, total := 0, 0
	for _, topic := range topics {
		complete, problems := topicProgress(course, topic)
		solved += complete
		total += problems
	}
	return progressPercent(solved, total)
}

func progressPercent(solved, total int) *int {
	if total == 0 {
		return nil
	}
	percent := 100 * solved / total
	return &percent
}
