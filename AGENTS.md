# Kiln

Kiln is a headless 3D modeling, rendering and animation tool for agents, built on NSGo Game. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code, then any relevant subject under `docs/architecture/`.

## Principles

- Keep each app under `apps/`: the Kiln CLI and Go library live in `apps/kiln`; run Go commands there.
- The website and docs are served by [nsgo.dev](https://nsgo.dev/kiln/) ([nsgo-dev/nsgo-website](https://github.com/nsgo-dev/nsgo-website)), which builds from `main` and renders the reader docs under `docs/public/<lang>/`; every page there starts with `title`, `description`, `group` and `order` front matter.
- Keep internal documentation at the repository root and architecture subjects under `docs/architecture/`.
- Put a new `mesh*` generator command in `apps/kiln/internal/meshgen/<letter>/mesh<prefix>` (the first letter after `mesh`, then the package of that letter whose name is the longest prefix of the command's name), defined with `internal/clikit` and listed in that package's `Commands`, wrapped in `internal/cli/clipose/meshgen_commands.go` and added to the command table in `internal/cli/cliassetgraph/cli.go`; never in `internal/cli` itself: Go compiles a package as one unit, and when `internal/cli` held every generator the hosted macOS and Windows runners could no longer build it.
- Keep every directory under `apps/kiln` at 50 entries or fewer (files and subdirectories; `changelog.d` does not count). When a package outgrows that, split it into subpackages by topic, and nest those in group directories when one directory would list too many; never let a package grow back past it. A new standalone package under `apps/kiln/internal` goes in the group directory it belongs to: `formats` (file formats read and written), `game2d` (sprites, tiles, 2D UI and fonts), `level` (level layout and gameplay data), `character` (rigging, bodies, faces, clothes and hair) or `fx` (lights, effects and simulations). GitHub truncates directory listings, and one huge package also has to compile as one unit.
- Scenes are NSGo Game scene files; Kiln adds rendering, animation and diagnostics without forking the format.
- Keep `-device cpu` output deterministic within each `GOARCH` (recorded in `manifest.json`); the default, `auto`, renders on the GPU where there is one, except for `sprite` and `batch`, which ship assets and default to `cpu`. Hold cross-architecture guarantees with pose goldens at `1e-4`, and keep pixel goldens at most 64x36 using `gametest.AssertGoldenTolerant` (within 3 per channel, at most 0.5% pixels off).
- Report NSGo issues to [nsgo-dev/nsgo](https://github.com/nsgo-dev/nsgo/issues) and NSGo Game issues to [nsgo-dev/nsgo-game](https://github.com/nsgo-dev/nsgo-game/issues), and link the issue from any workaround.

## Working with the user

- Ask before breaking the public Go API (`apps/kiln/pkg/kiln`), changing dependencies or publishing a release.
- An explicit request to publish a named version authorizes the release commit, tag and push; requests to prepare a release or edit documents do not.

## Verification

- Run the vet and test commands in [README.md](README.md#development) from `apps/kiln`. CI runs them on macOS, Windows and Linux (on pull requests, macOS and Windows only when `.github/scripts/desktop-scope.sh` says so), so render tests must hold on all three.
- After changing a CLI command or flag, regenerate the [command reference](docs/public/en/cli-reference.md) pages, `docs/public/en/cli-reference*.md`, with `go test ./internal/cli/clitests8 -run TestReference -update`; a command's name prefix picks its page.

## Documentation

- Update a document only when a fact its reader needs changes, and repair documents you touch instead of only appending to them.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries and reasons, not names, fields, defaults or step-by-step behavior.
- Keep each document within its budget; check its size after editing and trim before handing off when it is over.
- Record user-visible outcomes as one-clause bullets with author credits (`(#12 by @alice)`) in a kebab-case `changelog.d/` fragment (`### Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`), never directly in `CHANGELOG.md`.
- Fold `changelog.d/` into `CHANGELOG.md` at release time, and remove the published section once its GitHub Release is live.
- Do not keep roadmap files in the repository; track planned work and gaps in GitHub Issues.
- Keep `README.md` and `README.zh-CN.md` equivalent, and each `docs/public/zh/` page equivalent to its English page (`authoring.md` and the generated `cli-reference*.md` pages stay English-only); everything else, including code comments, is English.
- Keep documentation on the code branch and reconcile it during merges.
