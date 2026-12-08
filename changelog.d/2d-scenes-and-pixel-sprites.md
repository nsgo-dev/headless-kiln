### Added

- Render, check and inspect NSGo Game 2D scenes (sprite layers, tilemaps, 2D cameras and timeline cutscenes) with diagnostics on their lines; see `examples/hop` (#74 by @houko).
- Add `kiln sprite -pixel-art` with `-oversample`, `-filter area|nearest`, median-cut or file `-palette`, ordered `-dither` and an alpha-mask `-outline` (#74 by @houko).
- Add `kiln sprite -trim` packing, `-pot` sheet sizes and `-atlas-format texturepacker` JSON Hash atlases with per-direction frame tags (#74 by @houko).

### Changed

- Frame orthographic `kiln sprite` cells to the posed subject with one scale and anchor pixel for the whole sheet (`-fit`, `-margin`; `-fit=false` restores the old framing) (#74 by @houko).
- Render `kiln sprite` cells and small `kiln frames` frames in parallel on scene replicas with byte-identical output (`-workers N`; `-workers 1` is serial) (#74 by @houko).
