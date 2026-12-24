### Added

- Let every texture generator's `-size` take `WxH` as well as `N`, such as `gen tex acoustic -size 1024x512`: each axis spans one tile, so the maps stay seamless and features stretch with the aspect ratio, and JSON reports add `resolution` while keeping `size` for square output; generators whose image must be square, `gen tex cookie`, `crosshair`, `damage`, `lensflare`, `matcap` and `uvgrid`, answer unequal sides with a "square only" usage error (#3211, #3260, #3230, #3231, #3232, #3233, #3234 by @houko)
