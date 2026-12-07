package study

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

func (f Finder) supplementPath(pdf PDF, kind catalog.StudyFileKind) string {
	name, hasPDF := strings.CutSuffix(path.Base(pdf.Route), ".pdf")
	if f.Directory == "" || !hasPDF || name == "" {
		return ""
	}
	switch kind {
	case catalog.StudyNotebook:
		return filepath.Join(f.Directory, "notebooks", name+".ipynb")
	case catalog.StudyPython:
		return filepath.Join(f.Directory, "sources", name+".py")
	default:
		return ""
	}
}

func (f Finder) SaveSupplement(pdf PDF, kind catalog.StudyFileKind, data []byte) error {
	filename := f.supplementPath(pdf, kind)
	if filename == "" || len(data) == 0 {
		return errors.New("cannot save the supplemental file")
	}
	return writeAtomic(filename, data)
}

func (f Finder) CachedSupplement(pdf PDF) catalog.StudyFileKind {
	for _, kind := range []catalog.StudyFileKind{catalog.StudyNotebook, catalog.StudyPython} {
		filename := f.supplementPath(pdf, kind)
		if filename == "" {
			return ""
		}
		info, err := os.Lstat(filename)
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return kind
		}
	}
	return ""
}
