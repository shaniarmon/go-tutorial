package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const maxOutputBytes = 64 << 10

// A Result is what the page shows after running or checking code.
type Result struct {
	Passed bool   `json:"passed"`
	Output string `json:"output"`
}

// limitedBuffer keeps the first maxOutputBytes and drops the rest.
type limitedBuffer struct {
	bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(chunk []byte) (int, error) {
	if room := maxOutputBytes - b.Len(); len(chunk) > room {
		b.truncated = true
		b.Buffer.Write(chunk[:room])
	} else {
		b.Buffer.Write(chunk)
	}
	return len(chunk), nil
}

// RunSnippet builds and runs one program. Mode selects extra diagnostics.
func RunSnippet(ctx context.Context, code, mode string) (Result, error) {
	folder, err := writeModule(map[string]string{"main.go": code})
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(folder)

	build := []string{"build", "-o", "snippet"}
	var environment []string
	switch mode {
	case "race":
		build = append(build, "-race")
	case "escape":
		build = append(build, "-gcflags=-m")
	case "gctrace":
		environment = []string{"GODEBUG=gctrace=1"}
	case "schedtrace":
		environment = []string{"GODEBUG=schedtrace=50"}
	}
	built := execute(ctx, checkTimeout, folder, nil, "go", append(build, ".")...)
	if !built.Passed {
		return built, nil
	}
	ran := execute(ctx, runTimeout, folder, environment, filepath.Join(folder, "snippet"))
	if mode == "escape" {
		ran.Output = "Compiler notes:\n" + strings.TrimPrefix(built.Output, "# snippet\n") + "\nProgram output:\n" + ran.Output
	}
	return ran, nil
}

// CheckExercise runs the lesson's tests against the learner's code.
func CheckExercise(ctx context.Context, code, check string, race bool) (Result, error) {
	folder, err := writeModule(map[string]string{"exercise.go": code, "exercise_test.go": check})
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(folder)

	arguments := []string{"test", "-count=1", "-timeout=15s"}
	if race {
		arguments = append(arguments, "-race")
	}
	return execute(ctx, checkTimeout, folder, nil, "go", append(arguments, ".")...), nil
}

func writeModule(files map[string]string) (string, error) {
	folder, err := os.MkdirTemp("", "gotutorial-")
	if err != nil {
		return "", err
	}
	// On macOS the temporary folder is behind a symbolic link. Tools print the
	// real path, and execute removes it from their output.
	if folder, err = filepath.EvalSymlinks(folder); err != nil {
		return "", err
	}
	files["go.mod"] = "module snippet\n\ngo " + strings.TrimPrefix(runtime.Version(), "go") + "\n"
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644); err != nil {
			os.RemoveAll(folder)
			return "", err
		}
	}
	return folder, nil
}

func execute(ctx context.Context, timeout time.Duration, folder string, environment []string, name string, arguments ...string) Result {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var output limitedBuffer
	command := exec.CommandContext(ctx, name, arguments...)
	command.Dir = folder
	command.Env = append(append(os.Environ(), "GOWORK=off"), environment...)
	command.Stdout = &output
	command.Stderr = &output
	// Go starts child processes, so a timeout has to stop the whole group.
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = time.Second
	err := command.Run()

	text := strings.ReplaceAll(output.String(), folder+string(filepath.Separator), "")
	if output.truncated {
		text += "\n… output cut here"
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		text += fmt.Sprintf("\nStopped after %s. Is there an endless loop or a goroutine that never finishes?", timeout)
	} else if err != nil && text == "" {
		text = err.Error()
	}
	return Result{Passed: err == nil, Output: text}
}
