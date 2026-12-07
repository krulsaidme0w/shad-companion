package mathtext

import (
	"fmt"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Tall OpenType assembled glyphs can cross or fail to enclose a matrix in
// go-tex. Keep its cell layout and draw the outer fences as single paths.
func standaloneMatrix(expression string) (content, fence string) {
	for _, matrix := range []struct{ begin, end, fence string }{
		{`\begin{pmatrix}`, `\end{pmatrix}`, "("},
		{`\begin{bmatrix}`, `\end{bmatrix}`, "["},
		{`\begin{vmatrix}`, `\end{vmatrix}`, "|"},
		{`\begin{Vmatrix}`, `\end{Vmatrix}`, "‖"},
		{`\left(\begin{matrix}`, `\end{matrix}\right)`, "("},
		{`\left[\begin{matrix}`, `\end{matrix}\right]`, "["},
	} {
		body, ok := strings.CutPrefix(expression, matrix.begin)
		if !ok {
			continue
		}
		body, ok = strings.CutSuffix(body, matrix.end)
		if ok && !strings.Contains(body, matrix.end) {
			return `\begin{matrix}` + body + `\end{matrix}`, matrix.fence
		}
	}
	return expression, ""
}

func drawMatrixFence(dasher *rasterx.Dasher, fence string, width, height, padding float64) bool {
	stroke := max(1, padding*.15)
	top, bottom := stroke, height-stroke
	left := matrixFencePath(fence, padding, top, bottom)
	svg := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="%g" height="%g" viewBox="0 0 %g %g"><g fill="none" stroke="#171717" stroke-width="%g"><path d="%s"/><path transform="translate(%g 0) scale(-1 1)" d="%s"/></g></svg>`,
		width, height, width, height, stroke, left, width, left,
	)
	icon, err := oksvg.ReadIconStream(strings.NewReader(svg))
	if err != nil {
		return false
	}
	icon.Draw(dasher, 1)
	return true
}

func matrixFencePath(fence string, padding, top, bottom float64) string {
	switch fence {
	case "(":
		return fmt.Sprintf("M%g %g C%g %g %g %g %g %g",
			.75*padding, top, .12*padding, top+(bottom-top)/4,
			.12*padding, bottom-(bottom-top)/4, .75*padding, bottom)
	case "[":
		return fmt.Sprintf("M%g %g H%g V%g H%g", .75*padding, top, .35*padding, bottom, .75*padding)
	case "‖":
		return fmt.Sprintf("M%g %g V%g M%g %g V%g", .30*padding, top, bottom, .62*padding, top, bottom)
	default:
		return fmt.Sprintf("M%g %g V%g", .48*padding, top, bottom)
	}
}
