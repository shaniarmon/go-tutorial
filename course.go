package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// A Question is one multiple-choice check. Answer indexes Options.
type Question struct {
	Ask     string   `json:"ask"`
	Options []string `json:"options"`
	Answer  int      `json:"answer"`
	Why     string   `json:"why"`
}

// A Lesson is one folder under course/.
type Lesson struct {
	Slug     string     `json:"slug"`
	Title    string     `json:"title"`
	Stage    string     `json:"stage"`
	Summary  string     `json:"summary"`
	Task     string     `json:"task"`
	Race     bool       `json:"race"`
	Revisit  []string   `json:"revisit"`
	Hints    []string   `json:"hints"`
	Quiz     []Question `json:"quiz"`
	Body     string     `json:"body"`
	starter  string
	check    string
	solution string
}

func (l *Lesson) exerciseFile(root string) string {
	return filepath.Join(root, l.Slug, "exercise.go")
}

// A Course is every lesson in order.
type Course struct {
	Lessons []*Lesson
}

func (c *Course) Find(slug string) *Lesson {
	for _, lesson := range c.Lessons {
		if lesson.Slug == slug {
			return lesson
		}
	}
	return nil
}

func LoadCourse(files fs.FS) (*Course, error) {
	folders, err := fs.ReadDir(files, "course")
	if err != nil {
		return nil, err
	}
	course := &Course{}
	for _, folder := range folders {
		lesson := &Lesson{}
		encoded, err := fs.ReadFile(files, path.Join("course", folder.Name(), "lesson.json"))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(encoded, lesson); err != nil {
			return nil, fmt.Errorf("%s: %w", folder.Name(), err)
		}
		lesson.Slug = folder.Name()
		for name, target := range map[string]*string{
			"lesson.html":     &lesson.Body,
			"starter.go.txt":  &lesson.starter,
			"check.go.txt":    &lesson.check,
			"solution.go.txt": &lesson.solution,
		} {
			content, err := fs.ReadFile(files, path.Join("course", folder.Name(), name))
			if err != nil {
				return nil, err
			}
			*target = string(content)
		}
		course.Lessons = append(course.Lessons, lesson)
	}
	return course, nil
}

// CreateExercises writes the files the learner works on. It never replaces an
// existing exercise.go; the tests always match the course.
func (c *Course) CreateExercises(root string) error {
	for _, lesson := range c.Lessons {
		folder := filepath.Join(root, lesson.Slug)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(folder, "exercise_test.go"), []byte(lesson.check), 0o644); err != nil {
			return err
		}
		if _, err := os.Stat(lesson.exerciseFile(root)); errors.Is(err, fs.ErrNotExist) {
			if err := os.WriteFile(lesson.exerciseFile(root), []byte(lesson.starter), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}
