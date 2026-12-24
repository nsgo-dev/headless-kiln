### Added

- `.blend` import evaluates the Shrinkwrap modifier's target normal projection with every wrap mode, matching where Blender moves each vertex; a vertex that no target normal passes through, or that lies nearer the target's open edges than the point one does, is reported (#3254 by @houko)

### Fixed

- `.blend` import lifts a Shrinkwrap modifier's Above Surface vertices along the normal of the face they land on when the target has smooth faces, as Blender does, instead of along the target's interpolated vertex normals (#3254 by @houko)
