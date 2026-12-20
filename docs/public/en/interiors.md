---
title: Interiors
description: Bake furnished room atlases so a game shader draws a different room behind every window, or build walkable interiors with rooms, doorways and stairs.
group: Guides
order: 47
---

`kiln interiormap` gives city buildings rooms behind their windows without modelling them. `-atlas` renders furnished box rooms from just outside their open front, so each room is one image in one-point perspective: the back wall in the middle, the side walls, floor and ceiling around it. This is the 2D room atlas that Unreal's and Unity's fake-interior materials and games such as Spider-Man use in place of cubemaps. Rooms run across the atlas and variants down it. `-facade` finds the windows of a building and moves them into an `interior` material that tells a shader which room each window shows.

```sh
kiln building -style modern -floors 6 -o out/block.glb
kiln interiormap -atlas out/rooms.png -rooms 4 -variants unlit,lit,lit+curtains,lit+occupied \
  -facade out/block.glb -o out/block-interior.glb -lit-ratio 0.35 -preview out/preview.png
```

| Output | Holds |
|---|---|
| `rooms.png` | `-rooms` columns by one row per variant, each cell `-cell` pixels square. |
| `rooms.json` | `cols`, `rows`, `depth`, `backWall` and the variants, which the shader needs. |
| Tagged `.glb` | Window faces in material `interior`. `TEXCOORD_0` is the window's own UVs, 0 to 1 across each window, and `TEXCOORD_1` is `(cell, lit)`, where cell is `variant * cols + room`. |

A variant joins modifiers with `+`: `lit` or `unlit`, `curtains` or `blinds`, `occupied` (a silhouette) or `empty`, and `warm` or `cool` light. Windows are glass faces at least `-min-window` metres across that face outward. `-seed` deals the rooms out evenly, and `-lit-ratio` lights that share of the windows with a lit variant.

## The shader

The shader casts the view ray into a box behind the window, `depth` times as deep as it is wide, and finds where the baked image shows the wall it hits:

```hlsl
// uv: TEXCOORD_0. dir: view direction in tangent space, pointing into the wall.
float2 KilnInteriorUV(float2 uv, float3 dir, float cell, float cols, float rows, float depth)
{
    dir.z /= depth;
    float3 t = (step(0, dir) - float3(uv, 0)) / dir;
    float3 p = float3(uv, 0) + min(min(t.x, t.y), t.z) * dir;
    float2 room = 0.5 + (p.xy - 0.5) / (1 + 2 * depth * p.z);
    return (float2(fmod(cell, cols), floor(cell / cols)) + room) / float2(cols, rows);
}
```

Sample the atlas there and output it as emissive, brighter for lit windows at night. `depth` must be the bake's, since the back wall fills `1 / (1 + 2 * depth)` of a cell.

- **Unreal**: a Custom expression with `uv` from `TexCoord[0]`, `cell` and `lit` from `TexCoord[1]`, `dir` the negated `CameraVector` through a world-to-tangent Transform Vector, and `cols`, `rows` and `depth` as scalar parameters.
- **Unity (URP Shader Graph)**: a Custom Function node with UV0, UV1, and `dir` the negated View Direction node in tangent space. Unity's glTF importers flip V, so read lit as `1 - uv1.y` and count atlas rows from the bottom: `rows - 1 - floor(cell / cols)`.
- **Godot**: a spatial shader with `uniform sampler2D rooms : source_color` and float uniforms `cols`, `rows` and `depth`, `uv` from `UV`, `cell` and `lit` from `UV2`, and `dir = vec3(-dot(VIEW, TANGENT), dot(VIEW, BINORMAL), dot(VIEW, NORMAL))`.
- **NSGo Game**: add `-engine nsgo` (with `-atlas` and `-facade`) and kiln writes the shader as `kiln_interior.wgsl`, `<name>.interior.material.yaml` binding the atlas and its grid, and `<name>.scene.yaml`, which draws `<name>.shell.glb`, the facade without its windows, and `<name>.windows.glb` through the material. NSGo Game's custom shaders read only `TEXCOORD_0`, so in `<name>.windows.glb` each window's u is moved `2 * cell` along. The rooms draw unlit, as baked, and come out encoded twice in a scene with `environment.glow` ([nsgo-game#4242](https://github.com/nsgo-dev/nsgo-game/issues/4242)).

Import the atlas as sRGB without mipmaps, which would blend neighbouring rooms. Furniture is baked onto the walls, so it slides with them rather than standing in the room; this is the technique's own limit.

## Walkable interiors

`kiln floorplan` models the rooms themselves, for buildings a player walks through. Every floor of the footprint is split into rooms along a corridor, every room gets a doorway, and a stair core climbs through all floors with openings cut in the slabs. Windows sit inside the outside wall of the room they light, so no interior wall meets the facade behind glass.

```sh
kiln floorplan -footprint l -floors 3 -furnish -o out/house.glb
kiln navmesh out/house.glb -o out/house-nav.json
```

`-footprint` takes a preset, `rect`, `l`, `u` or `t`, or the corners of any outline with axis-aligned edges on a 0.5 m grid. The same `-seed` gives the same building. Next to the model, `house.rooms.json` holds the room graph: each room's floor, type, clear polygon, area and an `anchor` point on its walkable floor; doorways as edges between rooms, the entrance as an edge to `outside`; and the flights that link the stair core on one floor to the next. With `-furnish`, rooms get furniture by type against their walls, kept out of doorways, and a room you pass through to reach another keeps a clear way across it.

`-engine nsgo` also writes `house.scene.yaml`, an NSGo Game scene that keeps the level editable as CSG, as a Godot CSG blockout does. Each storey and the roof is a combiner with a collider: its walls are box primitives with the doorways and windows as `subtract` boxes, so moving a door is editing one box, and its slab and trim (window frames and panes, the entrance frame, the stair rail) are boxes unioned after the cuts. The primitives name `house.<material>.material.yaml` files with the model's colours, and the stairs and furniture, which are not boxes, come from `house.props.glb`, one node per storey. The scene builds to the same bounds as `house.glb` and renders like it.
