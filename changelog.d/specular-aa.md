### Added

- Add `kiln texmip -roughness-from-normal` to raise each mip level's roughness by the Toksvig variance of a normal map, and `-o` to write the chain as KTX2 (#2341 by @houko).
- Add `-specular-aa` to `kiln export`, `kiln mesh` and `kiln glbopt` with `-texture-format ktx2`, raising metallic-roughness mips from each material's normal map and reporting materials it skips (#2341 by @houko).
- Add `kiln texsettings -specular-aa`, which sets Godot's `roughness/mode` and `roughness/src_normal` and Unreal's composite texture for roughness maps paired with a normal map (#2341 by @houko).
