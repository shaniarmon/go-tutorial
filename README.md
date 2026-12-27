# Go tutorial

An interactive course from first functions to runtime internals. It runs
entirely on your own machine.

## Run it with Docker

```bash
docker run --rm -it --pull=always -p 127.0.0.1:4747:4747 -v go-tutorial:/data ghcr.io/shaniarmon/go-tutorial
```

Then open http://localhost:4747. It works on arm64 and x64. Your progress and
exercises are kept in the `go-tutorial` volume.

Keep `127.0.0.1` in the command. The tutorial runs any code it is sent, so its
port should not be reachable from other machines.

## Run it with Go

```bash
go run .
```

The page opens at http://localhost:4747. Stop it with Ctrl+C. An older Go
downloads the version named in `go.mod` first.

## How it works

- Each lesson has examples you can edit and run, a short quiz, and an exercise.
- With `go run`, exercises are ordinary files in `exercises/`. Edit them on the
  page or in your own editor. The page picks up changes when you return to it.
  To check one from a terminal: `go test ./exercises/01-values`
- A quiz question you miss comes back for review after later lessons.
- After repeated failed checks, the page offers a hint and an earlier lesson.
- Progress is kept in `progress.json`. Delete that file to start over.

## Changing the course

Lessons are in `course/`. After an edit, `go test .` checks that every solution
passes, every starter fails, and every example runs. A push to `main` runs the
same tests on both architectures and publishes a new image.

## License

[MIT](LICENSE)
