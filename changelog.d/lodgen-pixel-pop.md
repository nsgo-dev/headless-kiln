### Added

- Add `kiln lodgen -pixel-pop N`, which sets each level's switch screen size from rendered pops, the largest size where fewer than N pixels change against the level before it across `-pixel-views` turntable views and `-pixel-steps` screen sizes, and reports it beside the deviation-based size in `-json` and `lods.json`. (#2533 by @houko)
