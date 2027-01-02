# Kiln

Kiln is a headless 3D modeling, rendering and animation tool for agents, built on NSGo Game. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code, then any relevant subject under `docs/architecture/`.

## Principles

- Keep each app under `apps/`: the Kiln CLI and Go library live in `apps/kiln`; run Go commands there.
- The website and docs are served by [nsgo.dev](https://nsgo.dev/kiln/) ([nsgo-dev/nsgo-website](https://github.com/nsgo-dev/nsgo-website)), which builds from `main` and renders the reader docs under `docs/public/<lang>/`; every page there starts with `title`, `description`, `group` and `order` front matter.
- Keep internal documentation at the repository root and architecture subjects under `docs/architecture/`.
- Put a new `mesh*` or `tex*` command in the `apps/kiln/internal/meshgen/<letter>/mesh<prefix>` or `internal/texgen/<letter>/tex<prefix>` package with the longest matching prefix. A generator, which makes an asset from its flags alone, goes in that package's `Generators` and runs as `kiln gen mesh|tex <kind>`, a new package of generators joining the list in `internal/cli/cligen`; a tool, which works on an input model or image, goes in its `Tools`, is wrapped in `internal/cli/clipose/meshgen_commands.go` or `internal/cli/clirestored/texgen_commands.go` and is added to `internal/cli/cliassetgraph/cli.go`.
- Make a generator of a themed set or a whole place a `kit`: it lives in `internal/commands`, is listed in `internal/cli/cligen/commands.go` and runs as `kiln gen kit <kind>`. No generator is a command of its own.
- Give every new command and generator a line in `internal/cli/clicore/searchsaid.tsv`: the everyday English and Chinese phrases `kiln help -search` finds it by.
- Give a command whose `-h` would pass 5000 bytes a `Guide` in `internal/cli/clicore/guides*.go`: examples, the usual flags and a group for every other flag.
- Never put generators in `internal/cli` itself: when it held all of them, hosted macOS and Windows runners could no longer compile it.
- Keep every directory under `apps/kiln` at 50 entries or fewer, since GitHub truncates long listings; split a package that outgrows it into topic subpackages, and put a new standalone package in its group (`formats`, `game2d`, `level`, `character` or `fx`).
- Scenes are NSGo Game scene files; Kiln adds rendering, animation and diagnostics without forking the format.
- Keep `-device cpu` output deterministic within each `GOARCH`. Commands whose output is an asset default to `cpu`, so the same inputs give the same bytes on every machine: renders that ship as game art (`sprite`, `batch`, icons, billboards, tilesets, store art and the like, through `clicore.AddAssetDeviceFlag`) and commands that compute model or texture data on the device (`bake`, `bakemaps`, `vcolor`, `sculpt`, `cad`, `liquidsim`). Previews and inspection renders, such as `render`, `frames` and `views`, default to `auto`.
- Hold cross-architecture guarantees with pose goldens at `1e-4`, and keep pixel goldens at most 64x36 with `gametest.AssertGoldenTolerant`.
- Report NSGo issues to [nsgo-dev/nsgo](https://github.com/nsgo-dev/nsgo/issues) and NSGo Game issues to [nsgo-dev/nsgo-game](https://github.com/nsgo-dev/nsgo-game/issues), and link the issue from any workaround.

## Working with the user

- Ask before breaking the public Go API (`apps/kiln/pkg/kiln`), changing dependencies or publishing a release.
- An explicit request to publish a release authorizes running the Release workflow by hand (`gh workflow run release.yml`, with `-f version=X.Y.Z` for a named version); requests to prepare a release or edit documents do not, and a dry run (`-f dry_run=true`) needs no request.

## Verification

- Run the vet and test commands in [README.md](README.md#development) from `apps/kiln`, and from `apps/preview` when it changes. CI runs them on macOS, Windows and Linux (pull requests test on Linux the packages a change can alter, by `.github/scripts/affected.sh`, and add macOS, Windows or Linux arm64 only when `.github/scripts/desktop-scope.sh` says so, and there test only the packages the change can break unless the repository variable `NSGO_PR_FULL_DESKTOP_TESTS` is `true`; main tests everything on all three), so render tests must hold on all three. CI also fails when `go mod tidy` would change either module or the Release workflow could not parse a `changelog.d/` fragment, and `govulncheck` runs weekly and on every `go.mod` change.
- After changing a CLI command or flag, regenerate the [command reference](docs/public/en/cli-reference.md) pages, `docs/public/en/cli-reference*.md`, with `go test ./internal/cli/clitests8 -run TestReference -update`; a command's name prefix picks its page.

## Documentation

- Update a document only when a fact its reader needs changes, and repair documents you touch instead of only appending to them.
- Keep each document within its budget; check its size after editing and trim before handing off when it is over.
- Record user-visible outcomes as one-clause bullets with author credits (`(#12 by @alice)`) in a kebab-case `changelog.d/` fragment (`### Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`), never directly in `CHANGELOG.md`.
- Never fold or delete `changelog.d/` fragments by hand: the Release workflow (`.github/workflows/release.yml`) releases every Monday when there are fragments, publishes them as the GitHub Release's notes and then deletes them from `main`; a fragment's section decides the version bump (`Added`, `Changed`, `Deprecated` or `Removed` raise the minor version, `Fixed` and `Security` alone the patch).
- Do not keep roadmap files in the repository; track planned work and gaps in GitHub Issues.
- Keep `README.md` and `docs/readme/README.zh-CN.md` equivalent, and each `docs/public/zh/` page equivalent to its English page (`authoring.md` and the generated `cli-reference*.md` pages stay English-only); everything else, including code comments, is English.
- Keep documentation on the code branch and reconcile it during merges.
