### Added

- Add repeatable `kiln sprite -anim name=file` clips tagged `<clip>_<direction>`, with `-loop=name,...` for the clips that loop. (#160 by @houko)
- Add `kiln sprite -subjects` to pack object ids or scene files into one atlas named by id, with `-ppm N|shared` for one scale. (#160 by @houko)
- Add `kiln sprite -points` as per-frame Aseprite slices that `sprite.Frame.Point` reads, and `-hitboxes` as per-frame shapes. (#160 by @houko)
- Add `kiln sprite -mirror`, which renders one side and records the mirrored directions as `flipX` frames reusing its pixels. (#160 by @houko)
- Add `kiln.BakeSprite` to bake spritesheets from Go. (#160 by @houko)

### Changed

- Make `-atlas-format texturepacker`, which NSGo Game's `sprite.LoadAtlas` reads, the default of `kiln sprite`; pass `-atlas-format kiln` for the old atlas. (#160 by @houko)
- Write an import sidecar with the grid slice and pivots for every `kiln sprite` sheet, not only `-pixel-art` ones. (#160 by @houko)

### Fixed

- Tag clips without `-loop` to play once in TexturePacker atlases, which `sprite.LoadAtlas` looped. (#160 by @houko)
