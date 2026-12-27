// Command gotutorial serves an interactive Go course on this machine.
//
// The page runs whatever Go code it is sent, so the server listens on the
// loopback address by default and refuses requests from any other site.
// Listening elsewhere is only safe inside a container whose port is published
// on the host's loopback address.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed course web
var embedded embed.FS

const (
	runTimeout    = 20 * time.Second
	checkTimeout  = 90 * time.Second
	maxBodyBytes  = 1 << 20
	progressFile  = "progress.json"
	exercisesPath = "exercises"
)

func main() {
	host := flag.String("host", "127.0.0.1", "address to listen on; change it only inside a container")
	port := flag.Int("port", 4747, "port to listen on")
	openPage := flag.Bool("open", true, "open the tutorial in the default browser")
	data := flag.String("data", ".", "folder for exercises and progress")
	flag.Parse()

	if *data == "." {
		if _, err := os.Stat(filepath.Join("course", "01-values")); err != nil {
			log.Fatal("run this from the go-tutorial folder, or pass -data")
		}
	} else if err := os.Chdir(*data); err != nil {
		log.Fatal(err)
	}
	course, err := LoadCourse(embedded)
	if err != nil {
		log.Fatal(err)
	}
	if err := course.CreateExercises(exercisesPath); err != nil {
		log.Fatal(err)
	}

	pageURL := fmt.Sprintf("http://localhost:%d", *port)
	listener, err := net.Listen("tcp", net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		log.Fatalf("%v\nIs the tutorial already running? Try %s or pass -port.", err, pageURL)
	}
	fmt.Printf("Go tutorial: %s   (Ctrl+C to stop)\n", pageURL)
	if *openPage {
		openBrowser(pageURL)
	}
	log.Fatal(http.Serve(listener, localOnly(routes(course, *host == "127.0.0.1"))))
}

func openBrowser(address string) {
	command := "xdg-open"
	if runtime.GOOS == "darwin" {
		command = "open"
	}
	if err := exec.Command(command, address).Start(); err != nil {
		fmt.Println("Open that address in your browser.")
	}
}

// localOnly rejects cross-site requests and DNS rebinding. It accepts any
// port, because a container can be published on a different one.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		address := url.URL{Host: r.Host}
		local := address.Hostname() == "localhost" || address.Hostname() == "127.0.0.1"
		if !local || (origin != "" && origin != "http://"+r.Host) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// routes serves the page and its API. The page shows where the exercise files
// are only when showFolder is set; in a container that path means nothing.
func routes(course *Course, showFolder bool) http.Handler {
	mux := http.NewServeMux()

	web, err := fs.Sub(embedded, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(web))

	mux.HandleFunc("GET /api/course", func(w http.ResponseWriter, r *http.Request) {
		folder, err := filepath.Abs(exercisesPath)
		if err != nil {
			respondError(w, err)
			return
		}
		if !showFolder {
			folder = ""
		}
		respond(w, map[string]any{"lessons": course.Lessons, "folder": folder})
	})

	mux.HandleFunc("GET /api/progress", func(w http.ResponseWriter, r *http.Request) {
		saved, err := os.ReadFile(progressFile)
		if errors.Is(err, fs.ErrNotExist) {
			saved = []byte("{}")
		} else if err != nil {
			respondError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(saved)
	})

	mux.HandleFunc("PUT /api/progress", func(w http.ResponseWriter, r *http.Request) {
		var progress map[string]any
		if !decode(w, r, &progress) {
			return
		}
		encoded, err := json.MarshalIndent(progress, "", "  ")
		if err == nil {
			err = writeAtomically(progressFile, encoded)
		}
		if err != nil {
			respondError(w, err)
			return
		}
		respond(w, map[string]bool{"saved": true})
	})

	// lesson looks up the lesson named in the URL, so that a request can never
	// name a path of its own.
	lesson := func(handle func(http.ResponseWriter, *http.Request, *Lesson)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			found := course.Find(r.PathValue("slug"))
			if found == nil {
				http.NotFound(w, r)
				return
			}
			handle(w, r, found)
		}
	}

	mux.HandleFunc("GET /api/lessons/{slug}/code", lesson(func(w http.ResponseWriter, r *http.Request, l *Lesson) {
		code, err := os.ReadFile(l.exerciseFile(exercisesPath))
		if err != nil {
			respondError(w, err)
			return
		}
		respond(w, map[string]string{"code": string(code)})
	}))

	mux.HandleFunc("GET /api/lessons/{slug}/solution", lesson(func(w http.ResponseWriter, r *http.Request, l *Lesson) {
		respond(w, map[string]string{"code": l.solution})
	}))

	// Saving names the text the page started from. If the file has changed
	// since, in another editor for example, the save is refused.
	mux.HandleFunc("PUT /api/lessons/{slug}/code", lesson(func(w http.ResponseWriter, r *http.Request, l *Lesson) {
		var request struct {
			Code, Base string
			Force      bool
		}
		if !decode(w, r, &request) {
			return
		}
		path := l.exerciseFile(exercisesPath)
		current, err := os.ReadFile(path)
		if err != nil {
			respondError(w, err)
			return
		}
		if !request.Force && string(current) != request.Base {
			http.Error(w, "the file changed on disk", http.StatusConflict)
			return
		}
		if err := writeAtomically(path, []byte(request.Code)); err != nil {
			respondError(w, err)
			return
		}
		respond(w, map[string]bool{"saved": true})
	}))

	mux.HandleFunc("POST /api/lessons/{slug}/check", lesson(func(w http.ResponseWriter, r *http.Request, l *Lesson) {
		code, err := os.ReadFile(l.exerciseFile(exercisesPath))
		if err != nil {
			respondError(w, err)
			return
		}
		result, err := CheckExercise(r.Context(), string(code), l.check, l.Race)
		if err != nil {
			respondError(w, err)
			return
		}
		respond(w, result)
	}))

	mux.HandleFunc("POST /api/lessons/{slug}/reset", lesson(func(w http.ResponseWriter, r *http.Request, l *Lesson) {
		if err := writeAtomically(l.exerciseFile(exercisesPath), []byte(l.starter)); err != nil {
			respondError(w, err)
			return
		}
		respond(w, map[string]string{"code": l.starter})
	}))

	mux.HandleFunc("POST /api/run", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Code, Mode string }
		if !decode(w, r, &request) {
			return
		}
		result, err := RunSnippet(r.Context(), request.Code, request.Mode)
		if err != nil {
			respondError(w, err)
			return
		}
		respond(w, result)
	})
	return mux
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Print(err)
	}
}

func respondError(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func writeAtomically(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+strings.TrimSuffix(filepath.Base(path), ".go")+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, writeErr := temporary.Write(content)
	if err := errors.Join(writeErr, temporary.Chmod(0o644), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}
