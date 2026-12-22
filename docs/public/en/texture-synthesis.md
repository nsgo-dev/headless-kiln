---
title: Texture synthesis
description: Grow a seamless tile of any size from a photo sample with its PBR maps aligned, and write the data and shaders of histogram-preserving stochastic tiling.
group: Guides
order: 48
---

`kiln texseamless` makes an image tile by blending or mirroring its own edges, which ghosts features near the seam and keeps the image's size or at most doubles it. `kiln texsynth` builds a new texture out of pieces of a sample instead, so features stay whole and the tile can be any size.

## Quilting a tile

```sh
kiln texsynth -in rocks.png -out rocks_tile.png -width 1024 -height 1024 \
  -companion normal=rocks_normal.png -companion roughness=rocks_rough.png
```

Image quilting (Efros and Freeman 2001) lays overlapping patches of the sample in rows. Each patch is the sample position whose colours best match what is already under its overlap, picked at random among those within `-tolerance` of the best, and it is cut into its neighbours along the path of least difference through the overlap. The last column and row overlap the first ones across the tile's edges and are cut the same way, so the tile wraps without a seam of its own. The `-json` report gives the difference across the wrap edges beside the one between all other neighbouring pixels, and the sample's own wrap difference for comparison.

- `-patch` should hold the sample's largest feature, such as a stone or a plank end; it defaults to a quarter of the sample's shorter side, and `-overlap` to a sixth of the patch.
- Each companion gets the colour map's patches and cuts, so a PBR set stays aligned pixel for pixel; it is written beside the tile as `<tile>_<name>.png`, keeping its bit depth.
- The same inputs and `-seed` give the same bytes on every machine.
- Quilting only rearranges the sample: a lighting gradient across it becomes patches of different brightness, so run `kiln texdelight` on the sample first.

## Stochastic tiling

Even a seamless tile repeats visibly across a large floor or cliff. Stochastic tiling (Heitz and Neyret 2018; Deliot and Heitz 2019 for Unity) hides the repetition at run time: the shader reads the tile three times at random offsets on a triangle grid and blends the reads. Blending colours would wash them out between the grid's vertices, so the tile is first remapped onto a Gaussian, the blend keeps that Gaussian's spread, and a lookup table maps the result back onto the tile's own histogram.

```sh
kiln texsynth -mode stochastic -in rocks_tile.png -companion normal=rocks_tile_normal.png \
  -out-dir out/rocks -shader glsl,godot,unity-hlsl -preview out/rocks/preview.png
```

| File | Contents |
|---|---|
| `<map>_gauss.png` | T, the map remapped onto a Gaussian of mean 0.5 and deviation 1/6, per channel. |
| `<map>_lut.png` | The inverse lookup table, `-lut-width` × 1: channel k of a texel holds channel k's value at that Gaussian quantile. |
| `stochastic.json` | Each map's colour space (`origin` and `axes`), the LUT layout and the decoding, spelled out. |
| `shaders/` | One file per `-shader` target, each with its wiring in its header. |

| `-shader` | Files | Use |
|---|---|---|
| `glsl` | `kiln_stochastic.glsl` | GLSL functions, one per map, sharing one grid. |
| `unity-hlsl` | `KilnStochastic.hlsl` | Shader Graph Custom Function file, so one graph serves URP, HDRP and the Built-in pipeline. |
| `unreal-hlsl` | `KilnStochastic<Map>.hlsl`, `KilnStochasticUnreal.md` | Code for one Custom expression per map, and the nodes to wire into them. |
| `godot` | `kiln_stochastic.gdshader` | Godot 4 spatial shader filling albedo, normal map, roughness, metallic, AO or emission from maps of those names. |
| `wgsl` | `kiln_stochastic.wgsl` | NSGo Game custom material shader drawing the base map unlit. |

- The input should already tile: quilt it, or run `kiln texseamless`, first.
- With `-decorrelate`, the default, each map is remapped along its principal colour axes, as the papers do, so blending its channels independently does not produce colours the map never had.
- Import T and the LUT as linear data, not sRGB: T with repeat wrapping and mipmaps, the LUT without mipmaps. The shaders decode an sRGB base map (`-srgb`) after the lookup.
- The LUT is not prefiltered per mip level as Deliot and Heitz's is, so at a distance the texture's contrast drifts toward its median colour.
- NSGo Game uploads textures at 8 bits per channel, so there T keeps 256 levels even from a 16-bit PNG ([nsgo-game#4118](https://github.com/nsgo-dev/nsgo-game/issues/4118)).
- Alpha is ignored.

Kiln's tests compile the WGSL shader with NSGo Game and, where glslang is installed, the GLSL, Godot and HLSL code with its GLSL and HLSL front ends; Unity, Unreal and Godot themselves do not compile them in CI.
