# Kiln

**English** | [简体中文](README.zh-CN.md)

Headless 3D modeling, rendering and animation for agents, built on [NSGo Game](https://github.com/nsgo-dev/nsgo-game).

An agent writes a scene as an NSGo Game scene file, Kiln renders it to PNG images or frame sequences on the CPU, with no window or GPU, and reports what it built, so the agent can render, look and fix in a loop.

## Status

Kiln is at its start: the repository layout is in place and the first version of the command line is being built. Nothing here is usable yet.

## Development

The command line is the Go module in `apps/kiln`:

```sh
cd apps/kiln
go vet ./...
go test ./...
```
