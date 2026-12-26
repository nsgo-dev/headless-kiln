### Added

- `kiln texlut` writes `.cube` files with `-format cube` and `-title`, grades with `-exposure`, `-contrast`, `-saturation`, `-temperature`, `-tint`, `-lift`, `-gamma` and `-gain`, lists its looks with `-list` and has the nine looks of `kiln lens` (#3479 by @houko)
- `kiln texcolorgrade` takes `-brightness`, `-value`, `-hsv-saturation` and a multiply tint, `-tint-color` with `-tint-strength` (#3479 by @houko)
- `kiln texwarp` has the `swirl` and `barrel` modes, `-circular` for round effects on a non-square image and `-mix`, and takes a `-strength` of -3 to 3 and a center outside the image (#3479 by @houko)
- `kiln texoutline` grows a drop shadow with `-shadow-spread`, writes it alone with `-shadow-only` and blurs it by up to 256 pixels (#3479 by @houko)
- `kiln texnormalfix -keep-alpha` keeps the alpha channel (#3479 by @houko)

### Changed

- `kiln texlut -layout` is `-format`, and the power-law `-gamma` of `texao`, `texroughness` and `gen tex ramp`, which darkens above 1 where every other texture `-gamma` brightens, is `-exponent`, each old name answering with its new one (#3479 by @houko)
- `kiln texlut -preset` on an image grades through an unrounded cube, so a channel may differ by one level from before (#3479 by @houko)

### Removed

- Remove `kiln lens`, merged into `kiln texlut`, `kiln texgrade` into `kiln texcolorgrade`, where its `-gamma G` is `-gamma 1/G`, `kiln texswirl` into `kiln texwarp` and `kiln texshadow` into `kiln texoutline`, each old name answering with its whole mapping (#3479 by @houko)
- Remove the `duotone` and `tritone` modes of `kiln texcolorize`, which are `kiln texgradientmap -stops`, the `bleed` mode of `kiln texpremul` and the standalone `-dilate` of `kiln texpack`, which are `kiln dilate`, and the normal map mode of `kiln texpack`, which is `kiln texnormalfix` (#3479 by @houko)

### Fixed

- Blur the drop shadow of `kiln texoutline` past the canvas edge, so a sprite that touches the edge keeps its full shadow there (#3479 by @houko)
