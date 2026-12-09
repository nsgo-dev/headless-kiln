# Upstream workarounds

Kiln tracks gaps in [NSGo](https://github.com/nsgo-dev/nsgo) and [NSGo Game](https://github.com/nsgo-dev/nsgo-game) here so workarounds can be removed once fixed upstream. Report new upstream bugs to those repositories and link the issue from every workaround.

| Upstream gap | Kiln workaround |
| --- | --- |
| No public package linked only NSGo's headless GPU backend ([nsgo-dev/nsgo#3607](https://github.com/nsgo-dev/nsgo/issues/3607)), so `gpu.NewHardwareRenderer` returned `ErrUnsupported`. | `cmd/kiln/gpu.go` blank-imports the root `nsgo` package, which also locks the main thread and strips `-nsgo-*` flags. Replace it with `gpu/headless` once NSGo Game builds against NSGo main ([nsgo-dev/nsgo-game#3745](https://github.com/nsgo-dev/nsgo-game/issues/3745)). |
| Hardware GPU backends could not read back `RGBA16Float` ([nsgo-dev/nsgo#3606](https://github.com/nsgo-dev/nsgo/issues/3606)). | `-format png16`, `hdr`, `exr` and `-tonemap falsecolor` render on the CPU under `-device gpu` and `auto`, with the reason in `deviceFallback`. Same unblock as above. |
| `gpu.AdapterInfo` did not name the graphics API ([nsgo-dev/nsgo#3608](https://github.com/nsgo-dev/nsgo/issues/3608)). | `deviceBackend` is derived from the operating system. Same unblock as above. |
