### Changed

- `gen mesh -o` exits 2 for a file format the kind does not write, instead of writing GLB bytes under another extension (#3431 by @houko)
- `meshinst`, `meshquantize`, `meshstrip` and `meshboundsfix` exit 2 for an `-o` that is not a `.glb`, the only format that holds what they make (#3431 by @houko)

### Fixed

- `weld`, `islands`, `fitscale`, `gridfill` and 20 `mesh*` tools such as `meshdecimate` write the format the `-o` extension names, instead of GLB bytes into a `.obj` or `.stl` (#3431 by @houko)
- `convert`, `pose`, `skinbind`, `proxy`, `vbake`, `meshanalysis` and six `gen mesh` kinds create the folder of `-o` when it does not exist (#3431 by @houko)
