---
title: Sprite shapes
description: Build 2D spline terrain with a tiled fill, edge sprites chosen by slope, corner pieces and colliders, for NSGo Game, Godot and Unity.
group: Guides
order: 48
---

`kiln spriteshape` dresses 2D splines as platformer terrain, the way Unity's Sprite Shape, Ferr2D and Godot's SmartShape2D do, but from a text file and without an editor. A closed spline gets a fill tiled in world space; every spline gets edge sprites, chosen by which way its outward normal points and tiled along the edge; sharp points can get corner sprites; and a collider follows the outline.

```sh
kiln spriteshape level.spriteshape.yaml -o out/level -engine nsgo,godot,unity -show-collider
```

![A closed ground with a pit and an open ledge, grass on the slopes, rock on the walls and cobble corners](https://files.sugi.moe/2aowcv2x.png)

`kiln spec spriteshape` lists every key and `kiln schema spriteshape` gives the JSON Schema; the file may be YAML or JSON. Points are in world units with y up, and `pixelsPerUnit` sets how large the sprites are. Sprite paths are relative to the file, and the command copies the sprites into the output directory, so every engine file finds them beside itself.

```yaml
version: 1
pixelsPerUnit: 32
fill: {texture: dirt.png}
edges:
  - {name: top, angles: [50, 130], sprites: [grass.png, grass2.png]}
  - {name: wall, angles: [130, 410], sprites: [rock.png]}
corners: {outer: corner.png, inner: inner.png, angle: 50}
splines:
  - name: ground
    closed: true
    points:
      - {pos: [0, 0]}
      - {pos: [0, 4]}
      - {pos: [5, 5], mode: continuous}
      - {pos: [9, 4]}
      - {pos: [9, 0]}
  - name: ledge
    points: [{pos: [10, 6.5]}, {pos: [11.5, 7], mode: continuous}, {pos: [13, 6.5]}]
```

## Splines

A point's `mode` is `linear` (no handles), `continuous` (opposite handles, so the curve is smooth; with no handles given it curves through its neighbours) or `broken` (independent `in` and `out` handles). The spline is sampled until it lies within `tolerance` of the curve, a quarter pixel by default.

A closed spline is turned clockwise, so the normal left of travel points out of it. An open spline keeps its direction: running right, its normal points up.

## Edges and corners

Each sampled edge takes the first edge set whose `angles` hold its outward normal, counted counter-clockwise from +x: `[45, 135]` is the top, and a range may pass 360. An edge no set holds stays bare. Runs of edges in one set form a segment, whose strip is mitred at every bend and tiled with the set's sprites, the top of each sprite outward. `fit` tiles a whole number of sprites stretched to the segment's length; `stretch` keeps their width and stretches the last one. `seed` picks among a set's sprites per tile.

A point where the spline turns by at least `corners.angle` gets the `outer` sprite when it is convex and `inner` when it is concave; segments end at it instead of mitring through. The outer sprite is drawn as a shape's top-right corner, the inner one as a pit's bottom-right, both rotated to each corner.

## Files

| Engine | Files | Holds |
|---|---|---|
| preview | `<name>.preview.png` | The shape drawn on the CPU, the same pixels on every run; `-show-collider` draws the collider over it. |
| `nsgo` | `<name>.scene.yaml` | NSGo Game `polygon2d` objects for the fill, each tile and each corner, and a static `segment` collider per collider edge. |
| `godot` | `<name>.tscn` | Per spline a repeating `Polygon2D` fill, a `Polygon2D` per sprite listing its tiles, and a `StaticBody2D` with a `CollisionPolygon2D` (closed) or a `ConcavePolygonShape2D` of segments (open). |
| `unity` | `<name>.spriteshape.json`, `KilnSpriteShape.cs` | Assets > Kiln > Build Sprite Shape on the sidecar makes a prefab of mesh renderers with a `PolygonCollider2D` (closed) or `EdgeCollider2D` (open). `-unitypackage` packs them with the sprites. |

Godot gets `Polygon2D`s rather than a textured `Line2D` because a `Line2D` repeats one texture along the whole line, so it could not change sprites between segments or place corners. NSGo Game scenes get one object per tile and segment colliders because `polygon2d` takes a single outline and `collider2d` has no polygon or chain shape.

`collider.offset` moves the collider out (or, negative, in) along the normal, and `collider.tolerance` simplifies it, two pixels by default.
