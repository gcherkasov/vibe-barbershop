# The Vibe Barbershop

A simple barbershop booking system. Single Go binary, SQLite storage, embedded frontend.

## Quickstart

```
go run ./cmd/barbershop
```

Then open [http://localhost:8080](http://localhost:8080).

Override the port with `PORT=3000 go run ./cmd/barbershop`.

## Stack

- Go 1.22, [chi v5](https://github.com/go-chi/chi) for routing
- [modernc.org/sqlite](https://modernc.org/sqlite) — pure-Go SQLite, no CGO
- `html/template` + `embed` — templates and migrations compiled into the binary
- Tailwind CSS via CDN — zero frontend build step

## Tests

```
go test -race ./...
```

## Deploy

This repo is designed to be deployed via **emma Deploy from Chat**: the
analyzer detects `cmd/barbershop`, runs `go build -o app ./cmd/barbershop`,
and starts `./app` — no Dockerfile, no multi-stage build.
