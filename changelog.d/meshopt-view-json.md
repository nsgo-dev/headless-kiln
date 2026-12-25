### Fixed

- `-meshopt` and `-meshopt-khr` of `kiln glbopt` and `kiln export` leave a buffer view uncompressed when the extension's JSON would take more than compressing it saves (#3250 by @houko)
- `kiln glbopt` and `kiln export` write a model without the meshopt extension, and warn with `meshopt-unused`, when compressing it would save nothing (#3250 by @houko)
