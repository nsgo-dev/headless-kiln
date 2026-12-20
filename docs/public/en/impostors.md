---
title: Octahedral impostors
description: Bake a model into octahedral impostor atlases and draw them in Unity, Unreal, Godot or NSGo Game with a generated shader, into a billboard cloud of cards that needs none, or bake its clips into animated impostors for crowds.
group: Guides
order: 46
---

`kiln billboard -mode octahedral` renders a model from a grid of directions over its upper hemisphere (the default, for things that stand on the ground) or, with `-hemi=false`, the whole sphere, and packs the frames into `albedo.png`, `normal.png` and `depth.png` with `impostor.json`. A game then draws one camera-facing card in place of the model: its shader picks the three frames nearest the view, ray-marches each one's depth to find where the view ray meets the surface that frame saw, and blends the hits, so the card keeps parallax as the camera moves. `-shader` writes that shader with the bake's constants filled in:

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

## In NSGo Game

With `wgsl`, `kiln billboard` also writes into `-o` what NSGo Game needs to draw the impostor:

- `impostor.material.yaml` draws the card through `kiln_impostor.wgsl`, binding the atlases to its `impostor_albedo`, `impostor_normal` and `impostor_depth` textures, on both faces, filtered linearly without mipmaps and clamped.
- `model.glb` is the model (a `.glb` input as it is, anything else exported), and `card.glb` the card unless `-mesh` names another file.
- `impostor.scene.yaml` places both at the origin and switches between them by camera distance with `visibilityRange`. The model draws up to the JSON's `lodDistance`, where the bounding sphere is no taller in a 1080-pixel, 60° view than one baked cell, and the card beyond it. The two dither across the last tenth of that distance, and the card's shader inverts NSGo Game's dither so they fill complementary pixels ([nsgo-game#4086](https://github.com/nsgo-dev/nsgo-game/issues/4086)). Copy the two objects into a level, or change their distances.
- Every path is relative to the project root, the nearest directory at or above `-o` holding `game.yaml`. A `-shader-out` outside it gets a copy of the WGSL in `<-o>/shaders`, and a `-mesh` outside it a `card.glb` in `-o`.

## Drawing the card

- The vertex stage rebuilds the card facing the camera and large enough to cover the bounding sphere, so any quad works and only its UVs matter. Place it where the model's origin was, scale it uniformly and draw both faces.
- `albedo.png` is the lit render, so draw it unlit, or bake under flat lighting before an engine lights it again.
- Import the atlases with mipmaps off and clamped edges, and `normal.png` and `depth.png` as linear data rather than normal maps. The frames abut without gutters, so a mip level would mix neighbouring views.
- The shaders map Kiln's axes to the engine's the way its glTF importer does: Unity mirrors X, and Unreal swaps Y and Z and scales metres to centimetres. A card brought in another way needs the one-line `FromEngine` swizzle changed.

## Depth parallax

- With `depth.png`, each blended frame marches the pixel's ray from the near side of the bounding sphere to the far in 8 even steps and refines the first step that passes behind the surface with 4 halvings. A ray that enters the silhouette through its side more than 3% of the depth range behind the surface passes behind what that frame saw: the frame then drops out of the blend instead of thinning it. The header's `KILN_MARCH_STEPS`, `KILN_REFINE_STEPS` and `KILN_SHELL` set these.
- `depth.png` holds straight (not premultiplied) depth with the render's alpha, and gives the empty pixels beside the silhouette their neighbours' depth, so filtering never reads a depth of zero there. Bake the atlases and the shader with the same Kiln version.
- The shaders also return how far along the ray the surface lies, so the card can meet the ground and other geometry where the surface does. Godot writes `DEPTH` when `#define KILN_WRITE_DEPTH` is uncommented. The Unity and Unreal snippets output `DepthOffset`, for HDRP's Depth Offset and Unreal's Pixel Depth Offset (times the object's scale). Both only push pixels away, so a surface in front of the card keeps the card's depth. URP and Built-in have no such output. NSGo Game cannot write fragment depth yet ([nsgo#5097](https://github.com/nsgo-dev/nsgo/issues/5097)), so its cards keep their own; the WGSL's `kiln_clip_depth` gives the value for renderers that can.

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
- `-shader` writes the runtime shader for the same targets as `kiln billboard`, with the bake's views, framing, pages and clips filled in. It picks the yaw view nearest the camera, or blends the two nearest (`-shader-blend`, the default), or blends the three nearest grid views. It then takes the frame `floor(t × fps)` within the clip's range, wrapping a looping clip and holding the last frame of one that does not, samples the cell, relights it from `normal.png` and ray-marches `depth.png` as `kiln billboard` does.

```sh
kiln animimpostor hero.glb -clips idle,walk -views 8 -depth -shader unity-hlsl,unreal-hlsl,godot,wgsl -o out/hero-crowd
```

An instance plays clip `Clip` at `TimeOffset + Speed × Time` seconds, so one material serves a desynchronised crowd:

| Engine | Clock | Per instance |
|---|---|---|
| Unity | `Time` input from the Time node | `Clip`, `TimeOffset`, `Speed` from a `MaterialPropertyBlock` or instanced properties |
| Unreal | `Time` input from the Time node | `PerInstanceCustomData` 0, 1 and 2 of an Instanced Static Mesh, or Custom Primitive Data |
| Godot | `TIME` | `instance uniform`s `kiln_clip`, `kiln_time_offset`, `kiln_speed`, set with `set_instance_shader_parameter` |
| NSGo Game | the object's `tint` | `kiln_clip`, `kiln_time_offset`, `kiln_speed` material params |

- `impostor.scene.yaml` draws one card per clip in NSGo Game with `shaders/kiln_anim_impostor.wgsl` through `impostor.material.yaml`. NSGo Game gives a custom shader no clock and fixes material params when the scene compiles ([nsgo-game#4130](https://github.com/nsgo-dev/nsgo-game/issues/4130)), so the game sets each card's playhead in its `tint`: red is the clip index, and green × 256 + blue is the time in milliseconds. A white tint plays `kiln_clip` at `kiln_time`. The WGSL binds each page as its own texture, up to 16 in all.
- `-scene-sprites` writes the older scene instead, which plays each clip's front view from `strips/` as a `sprite3d`. It plays without the game setting a playhead, but a `sprite3d` cannot pick a cell by the camera's direction ([nsgo-game#4127](https://github.com/nsgo-dev/nsgo-game/issues/4127)).
