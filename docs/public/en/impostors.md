---
title: Octahedral impostors
description: Bake a model into octahedral impostor atlases and draw them in Unity, Unreal, Godot or NSGo Game with a generated shader, into a billboard cloud of cards that needs none, or bake its clips into animated impostors for crowds.
group: Guides
order: 46
---

`kiln billboard -mode octahedral` renders a model from a grid of directions over its upper hemisphere (the default, for things that stand on the ground) or, with `-hemi=false`, the whole sphere, and packs the frames into `albedo.png`, `normal.png` and `depth.png` with `impostor.json`. A game then draws one camera-facing card in place of the model: its shader picks the three frames nearest the view, blends them, and shifts each by its depth so the card keeps parallax as the camera moves. `-shader` writes that shader with the bake's constants filled in:

```sh
kiln billboard -mode octahedral -grid 8 -mesh out/tree-impostor/card.glb -shader unity-hlsl,godot tree.glb
```

| `-shader` | Files | Use |
|---|---|---|
| `unity-hlsl` | `KilnImpostor.hlsl` | Shader Graph Custom Function file, so one graph serves URP, HDRP and the Built-in pipeline: a vertex function for Vertex Position and a fragment function for Base Color, Alpha, Alpha Clip Threshold and an object-space Normal. |
| `unreal-hlsl` | `KilnImpostorVertex.hlsl`, `KilnImpostorPixel.hlsl`, `KilnImpostorUnreal.md` | Code for two Custom expressions, one for World Position Offset and one for the pixel outputs, and the nodes to wire into them. |
| `godot` | `kiln_impostor.gdshader` | Godot 4 spatial shader. |
| `wgsl` | `kiln_impostor.wgsl` | NSGo Game custom material shader; other WGSL renderers bind the same camera, draw and texture names. |

The files land in `<-o>/shaders` unless `-shader-out` names another directory, and each one's header says what to connect.

## Drawing the card

- The vertex stage rebuilds the card facing the camera and large enough to cover the bounding sphere, so any quad works and only its UVs matter. Place it where the model's origin was, scale it uniformly and draw both faces.
- `albedo.png` is the lit render, so draw it unlit, or bake under flat lighting before an engine lights it again.
- Import the atlases with mipmaps off and clamped edges, and `normal.png` and `depth.png` as linear data rather than normal maps. The frames abut without gutters, so a mip level would mix neighbouring views.
- The shaders map Kiln's axes to the engine's the way its glTF importer does: Unity mirrors X, and Unreal swaps Y and Z and scales metres to centimetres. A card brought in another way needs the one-line `FromEngine` swizzle changed.

Kiln's tests compile the WGSL shader with NSGo Game and, where glslang is installed, the HLSL and Godot frame mapping with its HLSL and GLSL front ends; Unity, Unreal and Godot themselves do not compile them in CI.

## Billboard clouds

When a far level must hold up from every side without a runtime shader, `kiln billboard -mode cloud` fits cards to the model's own surfaces rather than crossing them through its centre, after Décoret et al.'s *Billboard Clouds for Extreme Model Simplification* (2003). Each card stands for the triangles within `-cloud-error` of it, a share of the bounding diagonal, and shows them as rendered on their own, so the result is a plain `.glb` of alpha-tested quads that keeps the silhouette from above and between the cards, where crossed cards thin to a line. `kiln lodgen -far-lod cloud` appends one as the last level of a chain.

```sh
kiln billboard -mode cloud -cloud-planes 12 -o out/tree-cloud.glb tree.glb
```

Triangles left without a card when `-cloud-planes` runs out are not drawn; the JSON's `cloud` counts them beside the largest distance any vertex moved. Raise the budget until they are few, and lower the error if thin parts such as a trunk split into cards that stand apart.

## Animated impostors

Crowds and distant characters move, so a still impostor will not do. `kiln animimpostor` bakes a skinned model's glTF clips frame by frame from a ring of yaw views (`-layout yaw`, for upright characters on a card that turns about Y) or the same octahedral grid (`hemi` or `octa`), in the spirit of Unreal's crowd LODs and octahedral impostors extended over time.

```sh
kiln animimpostor hero.glb -clips idle,walk -views 8 -frames 8 -size 64x128 -depth -o out/hero-crowd
```

- Every cell shares one framing and the pivot, the root's rest position at the lowest foot, so the card stands on the entity's position. The root's travel is taken out of the cells and written per frame to `impostor.json` as `rootMotion`, for the game to move the entity by; `-root-motion keep` leaves it in.
- `impostor.json` gives each view's direction and camera axes, each clip's frames, rate and loop, and each frame's page and offset. A shader picks the view nearest the camera (for yaw views, the azimuth `atan2(x, z)` of the camera seen from the character, rounded to a multiple of 360° / `-views`) and the frame from the clip's time, then samples `frames[f].uvOffset + views[v].uvOffset + uv * cell.uvScale`.
- `normal.png` holds camera-space normals for relighting the card, and `-depth` writes `depth.png` for parallax or depth-offset blending, through the sphere in `bounds`. `-ktx2` also writes every page as KTX2.
- `impostor.scene.yaml` plays each clip's front view in NSGo Game as a `sprite3d`. A `sprite3d` loops every cell of its sheet and cannot pick a cell by the camera's direction ([nsgo-game#4127](https://github.com/nsgo-dev/nsgo-game/issues/4127)), so the full impostor needs a shader of your own.
