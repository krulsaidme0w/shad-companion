// Package mathtext formats mathematical TeX in plain text for Qt rich text.
package mathtext

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/png"
	"math"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	tex "github.com/go-tex/math"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

var loadRenderer = sync.OnceValues(func() (*tex.Renderer, error) {
	return tex.New(tex.DefaultFont())
})
var macroDefinition = regexp.MustCompile(`\\(?:def|gdef|edef|xdef|let|newcommand|renewcommand|providecommand|DeclareMathOperator)\b`)

// HTML returns an escaped rich-text fragment, or an empty string when there is
// nothing to typeset. Invalid expressions stay visible in their original form.
func HTML(source string, size, width int) string {
	if len(source) > 24<<10 {
		return ""
	}
	if size == 0 {
		size = 18
	}
	if width == 0 {
		width = 520
	}
	size = max(12, min(size, 96))
	width = max(80, min(width, 1800))
	var out strings.Builder
	start := 0
	rendered := 0
	attempts := 0
	for i := 0; i < len(source) && attempts < 24; {
		open, close, display := delimiter(source, i)
		if open == "" {
			i++
			continue
		}
		attempts++
		end := findClose(source, i+len(open), close, display)
		if end < 0 {
			i += len(open)
			continue
		}
		expression := strings.TrimSpace(source[i+len(open) : end])
		next := end + len(close)
		if fragment := formula(expression, size, width, display); fragment != "" {
			out.WriteString(escapedText(source[start:i]))
			out.WriteString(fragment)
			start = next
			rendered++
		}
		i = next
	}
	if rendered == 0 {
		return ""
	}
	out.WriteString(escapedText(source[start:]))
	return out.String()
}

func escapedText(source string) string {
	return strings.ReplaceAll(html.EscapeString(source), "\n", "<br>")
}

func delimiter(source string, i int) (open, close string, display bool) {
	part := source[i:]
	if !(part[0] == '$' || strings.HasPrefix(part, `\(`) || strings.HasPrefix(part, `\[`)) || escaped(source, i) {
		return "", "", false
	}
	switch {
	case strings.HasPrefix(part, "$$"):
		return "$$", "$$", true
	case strings.HasPrefix(part, `\[`):
		return `\[`, `\]`, true
	case strings.HasPrefix(part, `\(`):
		return `\(`, `\)`, false
	case part[0] == '$' && len(part) > 1 && !mathSpace(part[1]):
		return "$", "$", false
	default:
		return "", "", false
	}
}

func findClose(source string, start int, close string, display bool) int {
	for i := start; i < len(source); i++ {
		if !display && source[i] == '\n' {
			break
		}
		if !strings.HasPrefix(source[i:], close) || escaped(source, i) {
			continue
		}
		if close == "$" {
			if i == start || mathSpace(source[i-1]) ||
				(i+1 < len(source) && (source[i+1] == '$' || source[i+1] >= '0' && source[i+1] <= '9')) {
				continue
			}
		}
		return i
	}
	return -1
}

func escaped(source string, i int) bool {
	count := 0
	for i > 0 && source[i-1] == '\\' {
		count++
		i--
	}
	return count%2 != 0
}

func mathSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func formula(expression string, size, maxWidth int, display bool) string {
	if expression == "" || len(expression) > 800 || !utf8.ValidString(expression) || macroDefinition.MatchString(expression) {
		return ""
	}
	renderer, err := loadRenderer()
	if err != nil {
		return ""
	}
	render := renderer.RenderSVGMetrics
	if display {
		render = renderer.RenderDisplaySVGMetrics
	}
	content, fence := standaloneMatrix(expression)
	svg, metrics, err := render(content, size*2)
	height := metrics.Height + metrics.Depth
	if err != nil || len(svg) > 300<<10 || metrics.Width <= 0 || height <= 0 {
		return ""
	}
	padding := 0.0
	if fence != "" {
		padding = float64(size) * .9
		display = display || height > float64(size*6)
	}
	mathWidth := metrics.Width + 2*padding
	scale := math.Min(1, math.Min(float64(maxWidth*2)/mathWidth, float64(size*16)/height))
	widthPx, heightPx := math.Ceil(mathWidth*scale), math.Ceil(height*scale)
	if !(widthPx >= 1 && widthPx <= 3600 && heightPx >= 1 && heightPx <= 1536) {
		return ""
	}
	icon, err := oksvg.ReadReplacingCurrentColor(strings.NewReader(svg), "#171717")
	if err != nil {
		return ""
	}
	width, imageHeight := int(widthPx), int(heightPx)
	image := image.NewRGBA(image.Rect(0, 0, width, imageHeight))
	icon.SetTarget(padding*scale, 0, widthPx-2*padding*scale, heightPx)
	dasher := rasterx.NewDasher(width, imageHeight, rasterx.NewScannerGV(width, imageHeight, image, image.Bounds()))
	icon.Draw(dasher, 1)
	if fence != "" && !drawMatrixFence(dasher, fence, widthPx, heightPx, padding*scale) {
		return ""
	}
	var output bytes.Buffer
	if png.Encode(&output, image) != nil {
		return ""
	}
	tag := fmt.Sprintf(`<img src="data:image/png;base64,%s" width="%d" height="%d" align="middle" alt="%s">`,
		base64.StdEncoding.EncodeToString(output.Bytes()), (width+1)/2, (imageHeight+1)/2, html.EscapeString(expression))
	if display {
		return "<br>" + tag + "<br>"
	}
	return tag
}
