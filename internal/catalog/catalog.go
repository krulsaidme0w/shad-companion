package catalog

import (
	"embed"
	"errors"
)

var ErrPDFTemporarilyUnavailable = errors.New("PDF temporarily unavailable")

//go:embed assets/*.pdf
var Assets embed.FS

//go:embed courses/*.json
var Courses embed.FS

type Library struct {
	Source  string   `json:"source"`
	Courses []Course `json:"courses"`
	Offline bool     `json:"offline,omitempty"`
}

type Course struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Subtitle        string     `json:"subtitle,omitempty"`
	Symbol          string     `json:"symbol,omitempty"`
	Materials       []Material `json:"materials,omitempty"`
	ProgressPercent *int       `json:"progress_percent,omitempty"`
}

type Material struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Section      string `json:"section"`
	Kind         string `json:"kind"`
	PDF          string `json:"pdf,omitempty"`
	URL          string `json:"url,omitempty"`
	Locked       bool   `json:"locked,omitempty"`
	Context      string `json:"-"`
	Hint         string `json:"-"`
	OutputTokens int    `json:"-"`
}

func Sample() Library {
	return Library{
		Source: "demo",
		Courses: []Course{
			{
				ID: "linear-algebra", Title: "Linear Algebra", Symbol: "λ",
				Subtitle: "Linear Maps",
				Materials: []Material{{
					ID: "rank-nullity", Title: "Kernel and Image", Section: "Linear Maps", Kind: "Problem",
					PDF:     "/materials/rank-nullity.pdf",
					Context: "Let T: V → W be linear and V finite-dimensional. Prove that dim ker T + dim im T = dim V.",
					Hint:    "Extend a basis of the kernel to a basis of V. The images of the added vectors span im T. For independence, consider a linear combination of added basis vectors whose image is zero.",
				}},
			},
			{
				ID: "probability", Title: "Probability", Symbol: "ℙ",
				Subtitle: "Conditional Probability",
				Materials: []Material{{
					ID: "conditional", Title: "Two Coin Tosses", Section: "Conditional Probability", Kind: "Problem",
					PDF:     "/materials/conditional.pdf",
					Context: "A fair coin lands heads at least once in two tosses. Find the conditional probability of two heads.",
					Hint:    "List the four equally likely ordered outcomes. Exclude two tails, then count the outcomes with two heads.",
				}},
			},
		},
	}
}

func (l Library) FindMaterial(id string) (Material, bool) {
	for _, course := range l.Courses {
		for _, material := range course.Materials {
			if material.ID == id {
				return material, true
			}
		}
	}
	return Material{}, false
}

type Lesson struct {
	ID          string       `json:"id"`
	CourseID    string       `json:"course_id"`
	Title       string       `json:"title"`
	Text        string       `json:"text"`
	Homework    string       `json:"homework,omitempty"`
	URL         string       `json:"url"`
	Attachments []Attachment `json:"attachments"`
}

type Attachment struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	Section  string `json:"section,omitempty"`
	Kind     string `json:"kind,omitempty"`
	PDF      string `json:"pdf,omitempty"`
	Download string `json:"-"`
}

type StudyFileKind string

const (
	StudyPDF      StudyFileKind = "pdf"
	StudyNotebook StudyFileKind = "notebook"
	StudyPython   StudyFileKind = "python"
)
