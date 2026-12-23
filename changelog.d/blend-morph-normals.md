### Fixed

- `.blend` import writes each shape key's normal deltas as its morph target's NORMAL, splitting vertices on them as Blender's glTF exporter does, so lighting follows an expression as the face deforms (#3004 by @houko)
