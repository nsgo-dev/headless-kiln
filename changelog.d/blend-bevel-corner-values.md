### Fixed

- `.blend` import gives the vertices, UVs, colours, vertex group weights and materials of far more bevels the values Blender does, inside corner patches, where faces have an equal claim to a vertex, at the border of an open mesh and where UV seams meet a corner (#3529 by @houko)
- `.blend` import places a bevel's Patch and Arc miters where Blender does at corners that are not square and on faces that are not flat, which it got wrong without saying so, and leaves out the miter within 2 degrees of a straight line (#3529 by @houko)
- `.blend` import gives the face that closes a miter in one segment the material and face attributes Blender does (#3529 by @houko)
- `.blend` import rounds a bevel's corner between faces that are not flat, and slides it along an edge beside a face that turns back, as Blender does (#3529 by @houko)
- `.blend` import evaluates a bevel in one segment that meets an edge running on in line from it along an axis, as on a box cut into a grid, which it reported before (#3529 by @houko)
