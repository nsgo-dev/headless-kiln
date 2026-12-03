# Architecture

## Layout

| Path | What it holds |
| --- | --- |
| `apps/kiln` | The Kiln command line: a Go module (`github.com/nsgo-dev/kiln-app/apps/kiln`) that depends on NSGo Game (`github.com/nsgo-dev/game`) and NSGo (`github.com/nsgo-dev/nsgo`) at pinned commits. |
| `.github/workflows` | CI (`ci.yml`): `go vet` and `go test` of `apps/kiln` on macOS, Windows and Linux for every push to `main` and every pull request. |

## Rendering

Kiln renders without a window or GPU through NSGo's pure-Go software GPU device (`gpu.NewSoftwareRenderer`), drawing scenes that NSGo Game builds from scene files (`scenemodel.Build`, `scenemodel.NewRenderer`). Upstream does not offer this as a command yet: nsgo-dev/nsgo-game#3075 proposes `game render`, and Kiln keeps its own render path until it lands.
