### Fixed

- `.blend` import writes an object's or bone's translation, rotation or scale whose keys are all CONSTANT, or that holds one value throughout, as a STEP channel, as Blender's glTF exporter does, so pops no longer blend over a frame (#3006 by @houko)
