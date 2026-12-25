### Fixed

- `.blend` import refuses a compressed file that decompresses to far more than a real one, and reports a geometry node, modifier, curve or cached frame whose settings would use all memory or never finish, instead of running it (#3360 by @houko)
- `.tmx`, `.ldtk`, `.osm` and `.bvh` import refuses a map size, cell height, area or clip length that no real file has before using memory for it (#3360 by @houko)
