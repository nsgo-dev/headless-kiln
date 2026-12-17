### Added

- Add `kiln texsettings`, which writes texture import settings for NSGo Game, Unity, Unreal or Godot from each texture's material role (color space, normal-map and alpha formats, mipmaps, per-platform `-targets`) and reports conflicting roles, with `-preview` PSNR per target format (#2322 by @houko).
- Add `kiln texpack -preset hdrp-detail` for Unity HDRP detail maps (#2322 by @houko).
