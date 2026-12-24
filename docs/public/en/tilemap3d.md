---
title: 3D levels from tile maps
description: Turn a Tiled or LDtk tile map into a textured, chunked 3D level with colliders, kit pieces and the map's objects as scene nodes.
group: Guides
order: 49
---

`kiln tilemap3d` turns a 2D tile map into a 3D level, the way Crocotile, Sprytile and Godot's GridMap build levels from tiles: cells become blocks textured from the tileset, ramps, crossed or billboard sprites and modular kit pieces, and the map's objects become scene nodes. It reads Tiled maps (`.tmx`, `.tmj`) and LDtk projects (`.ldtk`) through NSGo Game's loaders and writes an NSGo Game scene with its models beside it.

```sh
kiln modular -grid 1 -wall-height 1 -out-dir level/kit
kiln tilemap3d level/dungeon.tmj -o level/dungeon.scene.yaml -json
kiln render level/dungeon.scene.yaml -camera eye -o eye.png
```

| Tiled map | Built level | From the player's eye |
|---|---|---|
| ![The dungeon map in 2D](https://files.sugi.moe/vldsxpuo.png) | ![The dungeon as a 3D level](https://files.sugi.moe/mj03493l.png) | ![The dungeon seen from the spawn point](https://files.sugi.moe/i1tpbxbc.png) |

The mapping file, `<map>.tilemap3d.yaml` beside the map unless `-mapping` names another, says what each layer and tile becomes. `kiln spec tilemap3d` lists every key and `kiln schema tilemap3d` gives the JSON Schema.

```yaml
version: 1
tileSize: 1
chunk: 16
terrain: {layer: height, step: 0.5}
layers:
  - {name: walls, height: 2}
rules:
  - {name: wall, layer: walls, class: wall, extrude: {top: 15, side: 3}}
  - {name: floor, layer: ground, extrude: {}}
  - {name: ramp, class: ramp, slope: {}}
  - {name: grass, class: grass, cross: {height: 0.8}}
  - {name: torch, tiles: [7], billboard: {}}
  - {name: rail, layer: rails, kit: {kit: kit, piece: wall}}
objects:
  - {type: PlayerStart, kind: spawn}
  - {type: Torch, kind: light, y: 1.6, light: {color: "#ffb060"}}
  - {type: Trigger, kind: trigger, height: 2.5}
```

## Rules

A cell takes the first rule that matches it. A rule matches by `layer`, local tile IDs (`tiles`, counted from 0 in `tileset`), a Tiled tile's class or an LDtk tile's enum tag (`class`), a tile property (`property: name` or `name=value`), or LDtk IntGrid values (`intgrid`). An IntGrid cell is textured by its layer's auto tiles.

- `extrude` raises a block of the layer's `height`, or the rule's; 0 lays a flat tile. The top shows the cell's tile, turned and mirrored by its flip flags, unless `top` names another; the sides repeat `side` upright every tile. Faces two blocks share are left out.
- `slope` lays a ramp rising toward the lowest neighbour that stands above it, up to that neighbour's top unless `rise` is set, so a ramp beside a wall still climbs to the terrace on its other side.
- `cross` stands the tile up as two crossed quads, as for grass; `billboard` stands it up as a sprite turning about Y to face the camera.
- `kit` places a piece of a `kiln modular` kit. With `rotate: flags`, the default, the piece turns and mirrors as the cell's flip flags turn and mirror its tile. `autotile` instead picks `single`, `end`, `straight`, `corner`, `tee` or `cross` from which neighbours the same rule matches, and turns it to fit.

Layers stand at their `elevation`; `stack: true` stands each cell on what earlier layers built there. The `terrain` layer raises every cell by its height times `step`: an LDtk IntGrid layer by its values, or a Tiled layer by its tiles' `height` property. Cells and IntGrid values no rule matches are listed under `unmapped` in the report, with how many cells hold each.

## Output

Blocks, ramps and sprites are merged per tileset into chunks of `chunk` cells, each split into quarters until it holds no more than `chunkTriangles`. Each tileset's tiles are packed into an atlas whose tiles repeat their edge pixels `pad` pixels around them, and the models sample it nearest without mipmaps, so pixel art stays crisp and no tile bleeds into its neighbour. Cutout sprites go in separate `decor` models.

| File | Holds |
|---|---|
| `<name>.scene.yaml` | The `level` layer placing chunks, kit pieces and billboards; the `collision` layer; the `objects` layer; a `camera` looking down from the south-east, an `eye` camera at the first spawn and a `sun`. |
| `<name>_chunks/chunk_X_Y.glb`, `decor_X_Y.glb` | The chunk models, named by their first cell. |
| `<name>_chunks/sprite_*.png` | Each billboard's tile. |
| `<name>_chunks/kit.gridmap.yaml`, `kit.meshlib.glb` | With `-format gridmap`, the kit pieces as one NSGo Game grid map, placed by the `kit_gridmap` object in place of an object each, and its mesh library. |

`collision: boxes`, the default, merges cells whose solid spans match into the fewest boxes, gives each ramp a tilted box and each flat tile a box `floor` thick. `mesh` gives each chunk a triangle mesh collider and `none` writes no colliders. Kit pieces get static bodies; in a grid map, a game makes them from each item's bounds with `world3d.GridMap.AddCollidersToWorld`, since kiln does not yet set the scene's `gridMapColliders` ([nsgo-game#4165](https://github.com/nsgo-dev/nsgo-game/issues/4165)).

Objects become nodes by the first `objects` rule whose `layer`, `type` and `name` match, and join the group named by the rule's `kind`: a `trigger` gets a trigger box over the object's rectangle, at least a cell wide, a `light` gets a point light, and `spawn` and `marker` nodes are positions; an object no rule matches is a marker. Each node keeps the object's custom fields, its type and its layer as properties.

With `-json`, the report counts tiles, blocks, ramps, sprites and kit pieces, and lists the chunks with their triangles, the atlases, the colliders, the nodes and the unmapped tiles. The same map and mapping always write the same bytes.

## Grid maps

`-format gridmap` places the kit pieces as Godot's GridMap places MeshLibrary items. A cell is `tileSize` along X and Z, and as tall as the largest step every piece's height is a whole number of from the lowest, so each piece stands where the object would. The mesh library holds every piece of each kit, scaled to `tileSize`, and a mirrored copy of each piece a cell's flips mirror, since kiln does not yet write the grid map's mirrored orientations ([nsgo-game#4165](https://github.com/nsgo-dev/nsgo-game/issues/4165)). A cell holds one item, so two kit pieces in one cell at one height are an error.

## Limits

Only orthogonal, finite maps up to 4096 cells a side are read. The scene names kit pieces by path from its own directory, so the kit must sit in or below the scene's directory. NSGo Game's loaders drop LDtk IntGrid values, Tiled tile classes and LDtk enum tags, so Kiln reads them from the map file itself.
