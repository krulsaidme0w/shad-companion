package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

func installFoundations(directory string) error {
	name := foundationsCourseID + ".json"
	destination := filepath.Join(directory, name)
	if _, err := os.Stat(destination); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, err := catalog.Courses.ReadFile("courses/" + name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".foundations-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := os.Link(file.Name(), destination); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}
