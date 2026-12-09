# Upstream workarounds

Kiln tracks gaps in [NSGo](https://github.com/nsgo-dev/nsgo) and [NSGo Game](https://github.com/nsgo-dev/nsgo-game) here so workarounds can be removed once fixed upstream. Report new upstream bugs to those repositories and link the issue from every workaround.

| Upstream gap | Kiln workaround |
| --- | --- |
| `sceneformat.Build` names a 2D scene's failing object only in its error message prefix, as `scenemodel.Build` did before it returned `scenemodel.ObjectError` ([nsgo-dev/nsgo-game#3700](https://github.com/nsgo-dev/nsgo-game/issues/3700)). | `scene.Load2D` parses the pinned `sceneformat: layer %q object %q: ` prefix (`splitBuildErrorWith`), skips the object and retries so one run reports all failures. |
| `pkg/random` imports `testing` for its deprecated `Assert*` helpers, which move to `random/randomtest` and leave `random` in the next minor release ([nsgo-dev/nsgo-game#3666](https://github.com/nsgo-dev/nsgo-game/issues/3666)); `scenemodel`, `proctex` and `procgen` import `random`, so the `kiln` binary links `testing`. | None needed: kiln calls none of the helpers, and `go list -deps ./cmd/kiln` loses `testing` once the pin reaches that release. |
