### Added

- `.blend` import writes every UV map of a mesh, the render one as `TEXCOORD_0` and the others as `TEXCOORD_1` on in their order, splitting vertices where any map has a seam, as Blender's glTF exporter does (#3057 by @houko)
