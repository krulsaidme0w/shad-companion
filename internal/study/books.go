package study

import (
	"errors"
	"slices"
)

type BookProblem struct {
	Prompt      string `json:"prompt"`
	Source      Page   `json:"source,omitzero"`
	Origin      string `json:"origin,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

var ErrBookProblemExists = errors.New("textbook problem already saved")

func (s *Store) AddBookProblem(subject Subject, problem BookProblem) error {
	_, err := s.update(subject, func(p *Progress) error {
		if slices.ContainsFunc(p.BookProblems, func(saved BookProblem) bool {
			return saved.Prompt == problem.Prompt || (problem.Fingerprint != "" && saved.Fingerprint == problem.Fingerprint)
		}) {
			return ErrBookProblemExists
		}
		p.BookProblems = append(slices.Clone(p.BookProblems), problem)
		return nil
	})
	return err
}
