package study

import (
	"slices"
	"time"
)

type TheoryTurn struct {
	Question     string    `json:"question"`
	Answer       string    `json:"answer"`
	At           time.Time `json:"at"`
	WorksheetPDF string    `json:"worksheet_pdf,omitempty"`
	Page         int       `json:"page,omitempty"`
}

func (s *Store) SaveTheoryTurn(subject Subject, turn TheoryTurn) ([]TheoryTurn, error) {
	record, err := s.update(subject, func(p *Progress) error {
		const historySize = 32
		previous := p.TheoryTurns[max(0, len(p.TheoryTurns)-historySize+1):]
		p.TheoryTurns = append(slices.Clone(previous), turn)
		return nil
	})
	return record.TheoryTurns, err
}
