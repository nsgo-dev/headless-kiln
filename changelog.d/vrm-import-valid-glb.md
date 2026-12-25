### Fixed

- `kiln import` and `kiln convert` keep a VRM's morph weight animations and node weights valid when an expression adds a morph target to the mesh they drive (#3351 by @houko)
- `kiln import` and `kiln convert` refuse a VRM whose glTF is damaged, naming the place, instead of writing an invalid `.glb`; errors that loaders read past, such as an emission above 1, are reported and kept (#3351 by @houko)
