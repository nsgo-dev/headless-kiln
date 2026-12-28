### Changed

- `kiln uv -project cylinder|sphere|unfold|lscm|abf|follow-quads` and `kiln unwrap` lay UVs out with V pointing down the image as glTF has it, so a texture reads unmirrored on the surface, and upright round a cylinder or sphere, and generated lightmap UVs do the same; `-axis` of `kiln unwrap -mode planar` faces the positive end of the axis (#17 by @houko)
- Generated meshes, kits, curves, plants, snow covers, OpenStreetMap buildings and 3D text carry UVs on which a texture with text or a direction reads unmirrored, upright on faces that are not level; a material made for the old UVs has to be turned round (#25 by @houko)

### Fixed

- `kiln meshuvcheck -no-flipped` counts the faces that show a texture mirrored, glTF's V pointing down and mirroring nodes included, and no longer fails unmirrored ones (#16 by @houko)
