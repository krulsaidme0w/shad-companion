package mathtext

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
)

func TestFormulaImagesContainInk(t *testing.T) {
	for _, expression := range []string{
		`\(\frac{x^2+1}{2}\)`,
		`$$\begin{pmatrix}1&2\\3&4\end{pmatrix}$$`,
		`\[\begin{aligned}a&=\sum_{k=1}^n k\\b&=\sqrt{2}\end{aligned}\]`,
		`$P(A\mid B)$`,
	} {
		value := HTML(expression, 24, 500)
		_, encoded, ok := strings.Cut(value, "data:image/png;base64,")
		if !ok {
			t.Fatalf("no rendered formula for %s: %s", expression, value)
		}
		text, _, _ := strings.Cut(encoded, "\"")
		data, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		ink, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		bounds := ink.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y && !found; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if _, _, _, alpha := ink.At(x, y).RGBA(); alpha != 0 {
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatalf("fully transparent formula: %s", expression)
		}
	}
}

func TestEscapesTextAndLeavesInvalidMathVisible(t *testing.T) {
	text := `<img onerror=alert(1)> Cost $20 or $30. \(\def\x{1}\x\) and \(x^2\).`
	value := HTML(text, 18, 500)
	if strings.Count(value, "<img") != 1 || !strings.Contains(value, "&lt;img") ||
		!strings.Contains(value, "$20 or $30.") || !strings.Contains(value, `\(\def\x{1}\x\)`) {
		t.Fatalf("unexpected markup or lost text: %s", value)
	}
	if value := HTML(`Cost $20 or $30.`, 18, 500); value != "" {
		t.Fatalf("currency was interpreted as math: %s", value)
	}
}
