### Added

- Add `kiln dynpaint`, a Blender Dynamic Paint bake for footprints, tire tracks, wetness and scorch marks: `-brush` meshes moved by their glTF clip, `-brush-node` meshes picked out of the canvas file or a `-path` point brush paint a `-canvas` as `paint`, `wetmap` or `displace` surfaces in `volume` or `proximity` mode with `smooth`, `constant` or `ramp` falloff, `-dry` and `-dissolve` fading, auto substeps that keep tracks continuous, and output as per-frame or `-final` PNG maps through the canvas UVs or as COLOR_0 and displaced vertices (#2155 by @houko).
