### Added

- Export a cutscene's signal markers into a `kiln export` `.glb` as clip events instead of dropping its signal tracks, and warn with a fix when a clip's events have no animated channels to travel on (#208 by @houko).

### Changed

- Give a `kiln sprite -mirror` frame the pivot of the frame it mirrors in both atlas formats, as its points and boxes already were, since NSGo Game's `sprite.LoadAtlas` now reads `flipX` and mirrors the pivot with the picture; a game no longer sets `Sprite.FlipX` for mirrored frames (#208 by @houko).
