### Changed

- `kiln uv -project cylinder|sphere|unfold|lscm|abf|follow-quads` and `kiln unwrap` lay UVs out with V pointing down the image as glTF has it, so a texture reads unmirrored on the surface, and upright round a cylinder or sphere, and generated lightmap UVs do the same; `-axis` of `kiln unwrap -mode planar` faces the positive end of the axis (#3541 by @houko)
- Generated meshes, kits, curves, plants, snow covers, OpenStreetMap buildings and 3D text carry UVs on which a texture with text or a direction reads unmirrored, upright on faces that are not level; a material made for the old UVs has to be turned round (#3541 by @houko)
- The atlas UVs of `kiln cad`, `kiln mesh -unwrap-uv` and the other commands that unwrap have V pointing down the image as glTF has it, and those projected onto a part whose node mirrors it read unmirrored too; a texture painted for an old layout has to be flipped (#3541 by @houko)

### Fixed

- `kiln meshuvcheck -no-flipped` counts the faces that show a texture mirrored, glTF's V pointing down and mirroring nodes included, and no longer fails unmirrored ones (#3541 by @houko)
- The faces `kiln boolean`, `bisect`, `cap`, `wire`, `voxelize`, `meshdirtskirt` and `destruct` make show a texture unmirrored (#3541 by @houko)
