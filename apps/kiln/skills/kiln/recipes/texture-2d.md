# Texture and 2D: tileable PBR textures, sprite sheets

Pick the shortest route. An ordinary surface: a preset, 1 call. A surface with its own character (stone with moss, worn paint, lava): a texture file, 3 to 5 calls. A photo: `kiln texture -from photo.png -size 1024 -o out`. A model as 2D frames: the last part, 2 to 4 calls.

## Preset

```sh
kiln texture -preset rust -size 1024 -o rust -preview rust_p.png -tile-preview rust_t.png
```

Good as they are: clay-brick, desert-sand, marble, rust, steel-panel, snow, asphalt. Plain or coarse, better written yourself: cobblestone, planks, fabric, leather, scifi-hull, grass-ground, mud, mossy-bark, linen. A wrong name prints the list.

## Texture file

Take the closest, read it, change it:

- `texture-2d/wall.texture.yaml`: hand-cut stones with moss, 13 layers. The one to learn from.
- `texture-2d/wood.texture.yaml`: boards with grain shifted per board.
- `texture-2d/plate.texture.yaml`: worn painted metal plates with rivets.
- `texture-2d/lava.texture.yaml`: glow between plates of crust.

```sh
kiln skill texture-2d/wall.texture.yaml > wall.texture.yaml
kiln texture wall.texture.yaml -o wall -preview wall_p.png -tile-preview wall_t.png
```

This writes `wall/wall_basecolor.png`, `_normal.png` (OpenGL, green up), `_orm.png` (occlusion, roughness, metal in R, G, B), `_height.png`, `_emissive.png` when used, and `wall.material.yaml`.

How it works: layers paint in order. A pattern gives 0 to 1, `levels: [a, b]` stretches that range, a list of colours is a ramp across it. One colour covers its mask only as far as the pattern is bright, so fbm half covers it: to fill a mask write `pattern: solid`. `opacity: 0` keeps a layer only for others to name in `mask`, `warp` or `of`; `height`, `cavity`, `slope` and `curvature` can be named too. `period` is cells per tile, whole numbers so it wraps. Patterns: fbm perlin ridged musgrave cells bricks tiles planks hexes stripes wave checker gradient scratches weave solid sum product.

Order that works for any surface: bent shape with `height: 1`, its mask, a tone per piece, broad variation, cracks, fine grain, growth or wear, dirt in the cavities.

Look at both pictures in one call. The ball shows relief and gloss, the 3x3 tile shows repetition.

Put it on a model at real scale, 2 m per repeat here, and look once:

```sh
kiln texture wall.texture.yaml model.glb -tile-size 2 -o textured.glb
kiln render textured.glb -studio -size 900x600 -o textured.png
```

## Sprite sheet

From a model with clips (`kiln skill rig-animate`):

```sh
kiln clip walk hero.glb -in-place -o s.glb
kiln animspeed s.glb -clip walk -duration 0.8 -o s.glb
kiln sprite s.glb -clip walk -dirs 8 -size 128 -fps 10 -loop -studio -normal-map -device auto -o walk.png
kiln sprite s.glb -clip walk -dirs 4 -size 64 -fps 10 -loop -pixel-art -palette 24 -outline '#1b1420' -studio -device auto -o pixel.png
```

- `-in-place`, or the figure walks out of its cell.
- `-loop` needs seconds × fps to be a whole number: 0.8 s at 10 fps is 8 frames.
- `-device auto` takes seconds; the default, `cpu`, takes minutes on a detailed model.
- `walk.json` is a TexturePacker atlas with a tag for each direction (`walk_S`, `walk_SW`, ...). One sheet per clip keeps one row per direction.
- Isometric game: `-projection dimetric -start-angle 45`. Side view: `-dirs 1 -elevation 0 -start-angle 270` faces right.

Look at the sheet once: feet stay on one line, nothing is cut at a cell edge, the face reads at real size. At 64 pixels give the model a big head and flat, contrasting colours, not more detail.

## Good numbers

1024 pixels for 2 m of wall, 2048 only for what fills the screen. A texture takes a few seconds, a sheet of 64 cells about 4 s.

## What goes wrong

- One patch or bright stone catches the eye nine times: raise its `period`, or narrow its `levels`.
- Noise patches have straight edges: raise `octaves` to 7 and add `warp: wobble`.
- Fine grain looks like square pixels: `perlin` with octaves, not `noise`.
- Holes look like polka dots: do not use `cells` for pits; threshold `ridged` or `fbm`.
- A layer covers only half: a single colour is painted as strongly as the pattern is bright. Give two colours, even the same one twice, to cover the whole mask.
- Plastic look: roughness too even; give it a range of 0.15 or more. Metal is 0 or 1, never between.
- A third round of colour changes: the shape layer is wrong, not the colours.

Stop when the ball looks like the material at arm's length, the 3x3 shows no seam and no repeated landmark, and the pieces have a believable size on the model.
