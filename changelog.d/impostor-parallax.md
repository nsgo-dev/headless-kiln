### Added

- Return the hit distance from the impostor shaders: Godot writes `DEPTH` under `#define KILN_WRITE_DEPTH`, and the Unity and Unreal snippets output `DepthOffset` for HDRP's Depth Offset and Unreal's Pixel Depth Offset. (#2524 by @houko)

### Changed

- Ray-march each blended frame's depth in the `kiln billboard -mode octahedral -shader` and `kiln animimpostor -shader` shaders, so raised and in-between views keep trunks and limbs without stray fragments. (#2524 by @houko)
- Write `depth.png` as straight depth whose empty pixels beside the silhouette carry their neighbours' depth; bake the atlases and the shaders with the same Kiln version. (#2524 by @houko)
