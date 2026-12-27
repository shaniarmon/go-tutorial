# The tutorial compiles Go code while it runs, so the final image needs the
# whole toolchain, and a C compiler for the race detector on Linux.
FROM golang:1.27.5-trixie

RUN useradd --create-home gopher && install -d -o gopher -g gopher /data /src
USER gopher
ENV GOPATH=/home/gopher/go GOTOOLCHAIN=local

WORKDIR /src
COPY --chown=gopher:gopher . .
# Running every lesson here proves the course works on this architecture. It
# also fills the build cache, so a learner's first run is quick.
RUN go test . && go build -o /home/gopher/gotutorial .

WORKDIR /data
VOLUME /data
EXPOSE 4747
ENTRYPOINT ["/home/gopher/gotutorial", "-host=0.0.0.0", "-open=false", "-data=/data"]
