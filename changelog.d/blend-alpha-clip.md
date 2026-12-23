### Fixed

- `.blend` import writes a material that clips its alpha with Math nodes, as Blender 4.2 and later do in place of the Alpha Clip blend mode, as glTF alpha `MASK` with the cutoff Blender's glTF exporter finds, baking the alpha before the clip, and a material whose alpha is zero throughout as `MASK` too (#3055 by @houko)
