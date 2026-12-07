package mathtext

import (
	"encoding/base64"
	"image"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

func TestTallMatrixFencesEncloseEveryRow(t *testing.T) {
	source := `\(\begin{pmatrix}2&0&2&3\\0&0&0&2\\4&0&4&5\\2&0&2&2\end{pmatrix}\)`
	output := HTML(source, 19, 650)
	if !strings.HasPrefix(output, "<br><img") || !strings.HasSuffix(output, "<br>") {
		t.Fatal("tall matrix should occupy its own line")
	}
	match := regexp.MustCompile(`src="data:image/png;base64,([^"]+)"`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatal("matrix did not render as a PNG")
	}
	picture, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(match[1])))
	if err != nil {
		t.Fatal(err)
	}
	size := picture.Bounds().Size()
	width := size.X / 11
	for y := 4; y < size.Y-4; y++ {
		left := image.Rect(0, y, width, y+1)
		right := image.Rect(size.X-width, y, size.X, y+1)
		if !matrixInk(picture, left) || !matrixInk(picture, right) {
			t.Fatalf("matrix fence is broken at row %d of %d", y, size.Y)
		}
	}
}

func matrixInk(picture image.Image, area image.Rectangle) bool {
	for x := area.Min.X; x < area.Max.X; x++ {
		_, _, _, alpha := picture.At(x, area.Min.Y).RGBA()
		if alpha >= 0x3000 {
			return true
		}
	}
	return false
}
