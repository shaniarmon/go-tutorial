package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func loadCourse(t *testing.T) *Course {
	t.Helper()
	course, err := LoadCourse(embedded)
	if err != nil {
		t.Fatal(err)
	}
	return course
}

func TestLessonsAreComplete(t *testing.T) {
	course := loadCourse(t)
	for _, lesson := range course.Lessons {
		if lesson.Title == "" || lesson.Stage == "" || lesson.Task == "" || len(lesson.Hints) < 2 || len(lesson.Quiz) < 2 {
			t.Errorf("%s: a field is missing", lesson.Slug)
		}
		for _, slug := range lesson.Revisit {
			if course.Find(slug) == nil {
				t.Errorf("%s: revisit names unknown lesson %q", lesson.Slug, slug)
			}
		}
		for _, question := range lesson.Quiz {
			if question.Answer < 0 || question.Answer >= len(question.Options) || question.Why == "" {
				t.Errorf("%s: bad question %q", lesson.Slug, question.Ask)
			}
		}
	}
}

func TestSolutionsPassAndStartersFail(t *testing.T) {
	for _, lesson := range loadCourse(t).Lessons {
		t.Run(lesson.Slug, func(t *testing.T) {
			t.Parallel()
			solved, err := CheckExercise(t.Context(), lesson.solution, lesson.check, lesson.Race)
			if err != nil {
				t.Fatal(err)
			}
			if !solved.Passed {
				t.Errorf("solution fails:\n%s", solved.Output)
			}
			started, err := CheckExercise(t.Context(), lesson.starter, lesson.check, lesson.Race)
			if err != nil {
				t.Fatal(err)
			}
			if started.Passed {
				t.Error("starter already passes")
			}
			if strings.Contains(started.Output, "build failed") {
				t.Errorf("starter does not compile:\n%s", started.Output)
			}
		})
	}
}

var snippetPattern = regexp.MustCompile(`(?s)<pre class="run"([^>]*)>(.*?)</pre>`)
var modePattern = regexp.MustCompile(`data-mode="(\w+)"`)

func TestSnippetsRun(t *testing.T) {
	for _, lesson := range loadCourse(t).Lessons {
		snippets := snippetPattern.FindAllStringSubmatch(lesson.Body, -1)
		if len(snippets) == 0 {
			t.Errorf("%s has no runnable snippet", lesson.Slug)
		}
		for _, snippet := range snippets {
			t.Run(lesson.Slug, func(t *testing.T) {
				t.Parallel()
				mode := ""
				if match := modePattern.FindStringSubmatch(snippet[1]); match != nil {
					mode = match[1]
				}
				result, err := RunSnippet(t.Context(), html.UnescapeString(snippet[2]), mode)
				if err != nil {
					t.Fatal(err)
				}
				wantFailure := strings.Contains(snippet[1], "data-fails")
				if result.Passed == wantFailure {
					t.Errorf("passed = %v:\n%s", result.Passed, result.Output)
				}
				t.Log("\n" + result.Output)
			})
		}
	}
}

func TestExistingWorkIsKept(t *testing.T) {
	course := loadCourse(t)
	root := t.TempDir()
	if err := course.CreateExercises(root); err != nil {
		t.Fatal(err)
	}
	path := course.Lessons[0].exerciseFile(root)
	if err := os.WriteFile(path, []byte("my work"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := course.CreateExercises(root); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(path); string(content) != "my work" {
		t.Errorf("exercise was replaced with %q", content)
	}
}

func TestOtherSitesAreRefused(t *testing.T) {
	handler := localOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, test := range []struct {
		name, host, origin, contentType string
		want                            int
	}{
		{"own page", "127.0.0.1:4747", "http://127.0.0.1:4747", "application/json", 200},
		{"published on another port", "localhost:8080", "http://localhost:8080", "application/json", 200},
		{"another local page", "localhost:4747", "http://localhost:3000", "application/json", 403},
		{"other origin", "127.0.0.1:4747", "https://example.com", "application/json", 403},
		{"rebound host", "example.com:4747", "http://example.com:4747", "application/json", 403},
		{"plain form", "127.0.0.1:4747", "", "text/plain", 415},
	} {
		request := httptest.NewRequest("POST", "/api/run", strings.NewReader("{}"))
		request.Host = test.host
		request.Header.Set("Content-Type", test.contentType)
		if test.origin != "" {
			request.Header.Set("Origin", test.origin)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != test.want {
			t.Errorf("%s: status %d, want %d", test.name, recorder.Code, test.want)
		}
	}
}
