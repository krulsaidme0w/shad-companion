package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

// topicFigure is called for a selected topic, never for a course listing.
func (p *coursePlanner) topicFigure(course, topic string) string {
	if course == examArchiveID || !studyID.MatchString(course) || !worksheetKeyPattern.MatchString(topic) {
		return ""
	}
	root, err := os.OpenRoot(filepath.Join(filepath.Dir(p.directory), "figures"))
	if err != nil {
		return ""
	}
	defer root.Close()
	file, err := root.Open(filepath.Join(course, topic+".png"))
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return figureDataURL(file)
}

func figureDataURL(src io.Reader) string {
	const maxFigureSize = 192 << 10
	data, err := io.ReadAll(io.LimitReader(src, maxFigureSize+1))
	if err != nil || len(data) > maxFigureSize {
		return ""
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 1600 || cfg.Height > 1000 {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
