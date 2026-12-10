### Added

- Add `pkg/kiln` authoring API (`Check`, `CheckFS`, `Formats`, `Spec`, `Specs`, `Schema`, `Build`, `BuildFS`) sharing one implementation with the CLI, with `context.Context` cancellation, `fs.FS` confinement, read/looked-for dependency tracking, `QualityDraft` fast coarse previews, and an optional LRU-bounded content-addressed disk cache (#166 by @oneo-me).
