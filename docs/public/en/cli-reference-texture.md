---
title: Texture commands
description: The kiln tex commands, procedural texture generators and texture tools, with their usage lines and flags, generated from the command table.
group: Reference
order: 52
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every `kiln tex…` command, with its usage line and flags: the procedural texture generators and the tools that filter, pack, bake and audit textures. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.

## kiln texture

Synthesize deterministic, tileable procedural PBR maps (BaseColor, Normal, packed ORM, Height and Emissive) and a \*.material.yaml from a -preset or a \*.texture.yaml layer stack or graph, apply them onto a 3D model .glb, or export a graph as a procedural MaterialX document.

```sh
kiln texture [flags] [file.texture.yaml] [model-file]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao file` |  | optional input baked AO PNG file |
| `-apply-to file` |  | optional output .glb file with the -bake-3d smart material or 3D texture applied directly onto a copy of the model |
| `-bake-3d model` |  | bake a seamless 3D object-space UV atlas for this 3D model (.glb, .gltf, .obj, .cad.yaml) using -smart-material, a \*.texture.yaml, or -preset (default -size 1024) |
| `-basecolor file` |  | optional input baked basecolor PNG file |
| `-bump float` | `-1` | optional micro-normal bump strength override (>= 0) |
| `-color #rrggbb` |  | optional hex base color override #rrggbb for a -preset |
| `-crevice-grime float` | `-1` | optional AO/cavity crevice grime intensity in \[0, 1\] |
| `-curvature file` |  | optional input baked curvature PNG file |
| `-edge-wear float` | `-1` | optional curvature-driven edge wear intensity in \[0, 1\] |
| `-from image` |  | make the maps from a photo or generated image (PNG or JPEG) instead of a preset: centre-cropped and resampled to -size (default each side rounded down to a power of two), blended with wrapped copies so it tiles, with height, normal, roughness (-roughness, default 0.55,0.9) and AO derived from its high-passed luminance |
| `-grime-color #rrggbb` |  | optional hex crevice grime color override #rrggbb |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-maps-dir directory` |  | optional directory to also save standalone PNG maps and \*.material.yaml when exporting a .glb |
| `-margin texels` | `4` | UV island dilation border in texels (0..64) for -bake-3d |
| `-metallic float` | `-1` | optional base metallic factor override in \[0, 1\] for a -preset |
| `-mtlx file` |  | write the \*.texture.yaml graph as a procedural MaterialX 1.39 file (.mtlx) an engine evaluates itself, in place of maps |
| `-mtlx-shader shader` | `openpbr` | MaterialX surface shader of -mtlx: openpbr or standard\_surface |
| `-name name` |  | base output name for map files and material (default preset name or model stem) |
| `-normal file` |  | optional input baked tangent-space normal PNG file (blended via RNM) |
| `-o dir` |  | output dir for PNG maps + \*.material.yaml (default out/\<name>), or output .glb \`file\` when a model input is given |
| `-palette file` |  | fail on any colour the \*.texture.yaml, its strips' files or -color, -wear-color and -grime-color give that is not in this .hex file, in place of the texture file's palette key |
| `-preset preset` | `brushed-metal` | procedural surface preset used without a \*.texture.yaml: brushed-metal, painted-metal, leather, wood, fabric, stone, brick, tiles, planks, cobblestone, metal-plate, stylized-flat, stylized-toon |
| `-preview file` |  | optional studio PBR preview PNG file |
| `-roughness min,max` |  | optional roughness min,max range override in \[0, 1\] for a -preset |
| `-scale multiplier` | `1` | procedural pattern frequency multiplier (> 0) |
| `-seam-blend fraction` | `0.5` | with -from, the fraction of each half of the texture over which the wrapped copy fades in toward the edges (0 keeps the image's own edges) |
| `-seed seed` |  | deterministic random seed |
| `-size N\|WxH` | `512` | texture size N\|WxH in texels, each side a power of two in 64..4096 (a \*.texture.yaml's size when not given) |
| `-smart-material preset` |  | built-in 3D smart material preset for -bake-3d: worn-metal, mossy-stone, snowy-rock, muddy-prop |
| `-strip strip` |  | map the model's faces onto this strip of a \*.texture.yaml trim sheet: each face's height spans the strip once and its length repeats it at the strip's aspect, in place of -tile-size |
| `-tile-preview file` |  | also write the base colour tiled 3x3 to this PNG file, at most 1536 px a side, to show any seam |
| `-tile-size metres` | `1` | metres one repeat covers across the texture's width: a model gets world-scale box-projected UVs, and with -triplanar the \*.material.yaml repeats at that scale; 0 stretches one repeat over the model's UV atlas, as the baked -ao, -curvature, -normal and -basecolor inputs need |
| `-triplanar` |  | write uv: {triplanar: true, scale} into the \*.material.yaml so NSGo Game projects the maps in object space at -tile-size instead of reading mesh UVs |
| `-wear-color #rrggbb` |  | optional hex secondary/wear color override #rrggbb |

## kiln texpack

Pack PBR texture channels (ORM/RMA/Unity Mask/Albedo+Alpha), convert DirectX/OpenGL normal maps and dilate alpha seams.

```sh
kiln texpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a source` |  | alpha channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 (defaults to 1.0) |
| `-albedo file` |  | albedo image file for -preset albedo-alpha or hdrp-detail |
| `-alpha source` |  | alpha/opacity source for -preset albedo-alpha (defaults to 1.0) |
| `-ao source` |  | ambient occlusion source for -preset (defaults to 1.0) |
| `-b source` |  | blue channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-detail source` |  | detail mask source for -preset unity-mask (defaults to 1.0) |
| `-dilate N` |  | extend non-transparent island RGB outward by N pixels into transparent background to prevent mipmap seams |
| `-flip-y` |  | invert green channel to convert between DirectX (-Y) and OpenGL/glTF (+Y) normal maps |
| `-g source` |  | green channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-in file` |  | input image file for standalone -dilate, -size or -pot processing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic source` |  | metallic source for -preset (defaults to 0.0) |
| `-normal file` |  | input normal map file to convert (excludes channel packing flags and -preset), or the detail normal map of -preset hdrp-detail |
| `-normal-strength factor` | `1` | scale normal XY tangent slope by factor (>= 0) and re-normalize; 0 flattens to (0,0,1) |
| `-o file` |  | output PNG file (required) |
| `-pot` |  | round output width and height up to the next power of two |
| `-preset preset` |  | PBR channel packing preset: orm (R=AO, G=Roughness, B=Metallic), rma (R=Roughness, G=Metallic, B=AO), unity-mask (R=Metallic, G=AO, B=Detail, A=~Roughness), albedo-alpha (RGB=Albedo, A=Alpha) or hdrp-detail (R=desaturated -albedo, G=-normal Y, B=~-roughness, A=-normal X) |
| `-r source` |  | red channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-renormalize` |  | re-normalize every normal pixel to unit length 1.0 |
| `-roughness source` |  | roughness source for -preset (defaults to 1.0) |
| `-size WxH` |  | output size WxH (defaults to the largest input image size) |

## kiln texvolume

Generate seamlessly tileable 3D noise volumes for volumetric clouds, fog and smoke detail: Nubis-style Perlin-Worley shape and Worley detail volumes, curl distortion and a cloud weather map.

```sh
kiln texvolume [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels N` |  | channels N (1-4) of a perlin-worley, worley or perlin volume, channel c at frequency·2^c (default 1) |
| `-format encoding` | `slices-png` | volume encoding: slices-png, raw-half, raw-float; slices-png is one 16-bit atlas of the Z slices in kiln sdfbake's layout |
| `-frequency cells` |  | noise cells across the longest side in the first octave of the first channel (default 8 for nubis, else 4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for the textures and volume.json (default out/texvolume) |
| `-octaves octaves` | `3` | fBm octaves (1-8), each with twice the cells and half the weight of the last; octaves finer than two voxels a cell are left out |
| `-res N` | `128` | voxels N a side, or WxHxD, at most 256; a depth of 1 makes a 2D texture; for nubis the shape volume's, the detail volume getting a quarter and the curl texture W×H |
| `-seed seed` | `1` | noise seed |
| `-type type` | `nubis` | noise type: nubis, perlin-worley, worley, perlin, curl; nubis writes the shape, detail and curl textures of Guerrilla's Nubis clouds |
| `-weather file` |  | also write a tileable cloud weather map to this PNG file: R coverage, G cloud type |
| `-weather-size pixels` | `512` | weather map side in pixels |

## kiln texbake

Bake seamless tileable procedural PBR material maps (albedo, normal, ORM, height) from the built-in library.

```sh
kiln texbake [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list all built-in procedural PBR materials and exit |
| `-material preset` | `brick` | PBR material preset: brick, cobblestone, wood-planks, bark, concrete, asphalt, metal-plate, rust, fabric, sand, snow, mud, marble, ceramic-tile, scifi-hull, grass-ground |
| `-normal-strength multiplier` | `2.5` | tangent-space normal slope multiplier (> 0) |
| `-out-dir directory` |  | output directory for albedo.png, normal.png, orm.png, height.png and material.json (required unless -list) |
| `-scale count` | `1` | integer tiling repeat count (1-16) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture resolution in pixels (16-4096) |
| `-wear amount` |  | weathering, grime and roughness boost amount (0-1) |

## kiln texaudit

Audit texture VRAM budgets, power-of-2 sizes and wasted alpha, and batch downscale.

```sh
kiln texaudit [flags] <dir|image.png|image.jpg|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-budget-mb MB` |  | maximum total VRAM budget in MB for -format (0 disables budget check) |
| `-fix` |  | downscale oversized or non-power-of-2 textures and write results to -out-dir |
| `-format format` | `bc7` | target GPU compression format for budget check: bc7, bc1, astc4, astc6 or rgba8 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `2048` | maximum allowed texture width or height in pixels |
| `-mipmaps` | `true` | include mipmap chain (~1.333x) in VRAM estimates |
| `-out-dir directory` |  | output directory for -fix (required with -fix) |
| `-pow2` |  | snap non-power-of-2 dimensions to the nearest power of two \<= -max-size when -fix is set |
| `-strict` |  | fail if any texture has non-power-of-2 dimensions or exceeds -max-size |
| `-strip-alpha` |  | strip fully opaque alpha channels to 24-bit RGB PNG when -fix is set |

## kiln texsettings

Write per-engine texture import settings (color space, compression, mipmaps, per-platform formats) from each texture's material role.

```sh
kiln texsettings [flags] <model.glb|dir|sheet.png>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine engine` | `nsgo` | engine to write settings for: nsgo (\<tex>.import.yaml), unity (\<tex>.meta), unreal (\<model>\_texsettings.py) or godot (\<tex>.import) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-preview` |  | encode each texture in each target format with NSGo Game's KTX2 encoder and report the PSNR |
| `-role role` | `color` | role of -shape array sheets: color (sRGB), normal or data (linear) |
| `-shape shape` | `2d` | texture shape: 2d for the textures of models, or array:COLUMNSxROWS for .png or .jpg sheets of equal slices, cut row by row from the top left, that Unity and Godot import as a 2D texture array |
| `-specular-aa` |  | turn on the engine's import-time specular anti-aliasing for each metallic-roughness texture with a normal map: Godot's roughness/mode and roughness/src\_normal (needs a project.godot above the textures), Unreal's composite texture (CompositeTexture, CompositeTextureMode); NSGo Game and Unity have none and get a note |
| `-targets formats` | `desktop=bc7,mobile=astc4x4` | per-platform formats as name=format\[:maxSize\] pairs, names desktop and mobile, formats rgba8, bc1, bc3, bc7, etc2, etc2-rgba, astc4x4 or uastc |
| `-unity-root folder` |  | -unitypackage: project folder the textures go in (default Assets/Kiln/\<first input name>) |
| `-unitypackage file` |  | -engine unity: also pack the textures with their .meta into this .unitypackage file, in the folders they share below their common directory |

## kiln texatlas

Pack 2D sprites, icons and VFX frames into a MaxRects or polygon texture atlas with multi-engine metadata.

```sh
kiln texatlas [flags] <dir|png|psd|ora...>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alias` |  | store pixel-identical sprites once, every name pointing at the shared rectangle |
| `-dilate pixels` | `1px` | -polygon: grow the opaque area by this many pixels (0-64, rounded up to whole pixels) before fitting the outline, as kiln cardfit does |
| `-extrude pixels` | `1` | outer edge bleed extrusion in pixels around each sprite (>= 0) |
| `-format format` | `json` | metadata format: json, phaser, godot, unity, libgdx, spine, starling, cocos2d or nsgo (the JSON NSGo Game's sprite.LoadAtlas loads, one file per -multipack page) |
| `-groups mode` | `parts` | .psd/.ora inputs: what each top-level layer group becomes, a mode: parts (one sprite merged from its layers), skins (a skin whose layers are sprites named \<skin>/\<layer>) or flatten (every layer its own sprite) |
| `-hidden mode` | `skip` | .psd/.ora inputs: what to do with hidden layers and groups, a mode: skip them, or keep them as if they were shown |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `2048` | maximum atlas width and height in pixels (16-8192) |
| `-multipack` |  | start a new page \<name>-\<n> whenever sprites no longer fit -max-size, instead of failing; libgdx, spine and godot list every page in one file |
| `-name name` | `atlas` | base name for output files (\<name>.png and \<name>.json, .tres, .atlas, .xml or .plist) |
| `-out-dir directory` |  | output directory for the packed atlas PNG and metadata file (required) |
| `-pad pixels` | `2` | transparent padding gutter in pixels between packed sprites (>= 0) |
| `-polygon` |  | pack sprites by their outline polygons, which may interlock where their rectangles would overlap, and write each sprite's mesh; keeps the rectangle packing when that is no larger (json, phaser, unity or cocos2d) |
| `-polygon-verts vertices` | `8` | -polygon: most outline vertices per sprite (4-64); a larger budget keeps more of a concave outline |
| `-pow2` | `true` | round atlas width and height up to minimal power of two |
| `-rotate` |  | let MaxRects turn sprites 90 degrees where they pack tighter, in the direction -format's engine reads (not godot, unity or nsgo) |
| `-scales scales` |  | comma-separated scales, such as 1,0.5: pack each scale of the sprites as its own variant, 1 as \<name> and others as \<name>@\<scale>x |
| `-threshold fraction` | `0.02` | -polygon: alpha fraction (0-1) a pixel must exceed for the outline to keep it, as kiln cardfit counts it |
| `-trim` | `true` | auto-trim transparent alpha borders while preserving original pivot offsets |

## kiln texarray

Stack same-size layer textures into a sliced sheet that Unity and Godot import as a 2D texture array, with engine import settings.

```sh
kiln texarray [flags] [layer.png...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine engines` |  | comma-separated engines to write import settings for beside the sheet: unity (.meta), godot (.import), unreal (\<sheet>\_texarray.py building a Texture2DArray from the layer textures) or nsgo (.import.yaml, as one 2D texture) |
| `-in png` |  | layer png or quoted glob such as 'layer\*.png' (sorted by name); further layers follow as arguments, or repeat -in; layers keep the order given |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `columns` | sheet layout: columns (one row), rows (one column) or grid (the factor pair of the layer count closest to square) |
| `-linear` |  | the layers are linear data such as ORM or masks |
| `-mips` | `true` | have the engines generate mipmaps for each slice |
| `-normal` |  | the layers are tangent-space normal maps (linear, in each engine's normal format) |
| `-o file` |  | output sheet file: .png (required); .ktx2 is refused because NSGo Game's KTX2 encoder and loader have no array layers |
| `-out-dir directory` |  | directory to write the sheet and its settings into; -o is then a file name inside it |
| `-srgb` |  | the layers are sRGB color (the default when the PNGs carry no linear tag) |
| `-unity-root folder` |  | -unitypackage: project folder the sheet goes in (default Assets/Kiln/\<-o file name>) |
| `-unitypackage file` |  | -engine unity: also pack the sheet with its .meta into this .unitypackage file |

## kiln texfilter

Post-process and convert PBR texture maps (normal, curvature, AO, seamless, blur, sharpen, roughness, desaturate).

```sh
kiln texfilter [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `1` | desaturation amount for desaturate (0..1) |
| `-blend-width fraction` | `0.2` | border cross-blend fraction for seamless-blend (0.05..0.45) |
| `-directx` |  | use DirectX (-Y-up) normal map convention instead of OpenGL (+Y-up) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG file (required) |
| `-op operation` |  | filter operation (required): height-to-normal, normal-to-curvature, normal-invert-y, ao-from-height, seamless-blend, sharpen, blur, roughness-invert or desaturate |
| `-radius pixels` |  | filter radius in pixels (defaults: 1.0 for normal-to-curvature and sharpen; 2.0 for blur; 8.0 for ao-from-height) |
| `-strength strength` |  | effect strength (defaults: 2.0 for height-to-normal; 1.0 for normal-to-curvature, ao-from-height and sharpen) |
| `-wrap` |  | wrap texture coordinates periodically across borders for seamless tiling |

## kiln texel

Audit, equalize, or scale UV island texel density (px/m) to a target resolution.

```sh
kiln texel [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `check` | texel density mode: check, equalize or set |
| `-o file` |  | output GLB file for -mode equalize or set (default out/\<name>-texel.glb) |
| `-repack` |  | with -mode equalize or set, translate scaled islands into a non-overlapping shelf layout without changing their texel density |
| `-strict` |  | in -mode check with -target > 0, exit non-zero if any non-degenerate island is outside -tolerance |
| `-target px/m` |  | target texel density in px/m (required for -mode set and -strict) |
| `-tex-size pixels` | `1024` | reference texture pixels per side (e.g. 512, 1024, 2048, 4096) |
| `-tolerance tolerance` | `0.2` | relative tolerance in \[0, 1) around -target (default 0.2 = ±20%) |

## kiln texresize

Downscale and optimize embedded PNG/JPEG textures in a GLB and repack its binary buffer.

```sh
kiln texresize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-format format` | `keep` | output image format: keep, auto, png or jpeg |
| `-jpeg-quality quality` | `85` | JPEG encoding quality in \[1, 100\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `1024` | maximum texture width or height in pixels (>= 1) |
| `-o file` |  | output GLB file (required) |
| `-pow2` |  | snap resized texture dimensions down to powers of two |

## kiln texblur

Blur or sharpen PBR textures with Gaussian, box, bilateral, directional or unsharp filters.

```sh
kiln texblur [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount strength` | `1` | sharpening strength for unsharp mode (0..5.0) |
| `-angle degrees` |  | motion blur direction in degrees for directional mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `gaussian` | blur mode (gaussian, box, bilateral, directional or unsharp) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified |
| `-radius pixels` | `2` | filter radius in pixels (0.5..64) |
| `-sigma-color value` | `0.15` | range sigma value for bilateral mode (0.01..1.0) |
| `-threshold threshold` |  | luma threshold for unsharp mode (0..1) |
| `-tile` |  | wrap coordinates toroidally so seamless textures stay tileable across borders |

## kiln texdiff

Compare two PNG or JPEG images with regression metrics and visual diff output.

```sh
kiln texdiff [flags] <image-a> <image-b>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplify factor` | `8` | visual error amplification factor (1..64) |
| `-compare-alpha` |  | include the alpha channel in metrics and mismatch detection |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-mismatch-pct P` | `0.5` | maximum mismatched pixel percentage P (0..100) for pass |
| `-min-psnr dB` |  | minimum PSNR in dB for pass (0 disables) |
| `-o file` |  | optional output PNG file for the visual diff image |
| `-strict` |  | exit non-zero when the comparison fails thresholds |
| `-tol N` | `3` | per-channel mismatch tolerance N (0..255) |
| `-visual mode` | `heatmap` | visual diff mode (heatmap, abs, overlay or side-by-side) |

## kiln textransform

Crop, pad, tile, rotate, flip or toroidally offset PNG or JPEG textures.

```sh
kiln textransform [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crop x,y,w,h` |  | crop rectangle x,y,w,h in pixels |
| `-flip-h` |  | flip image horizontally |
| `-flip-v` |  | flip image vertically |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-offset dx,dy` |  | toroidal offset roll dx,dy in pixels (negative allowed) |
| `-pad l,t,r,b` |  | canvas padding l,t,r,b or uniform \`N\` in pixels (>= 0) |
| `-pad-mode mode` | `transparent` | pad fill mode (transparent, clamp, #RRGGBB or #RRGGBBAA) |
| `-rotate degrees` |  | clockwise rotation degrees (0, 90, 180 or 270) |
| `-tile NxM` | `1x1` | tile repeat NxM (each 1..16) |

## kiln texcomic

Stylize textures with cel-shaded posterization, Sobel ink contours and rotated halftone dots.

```sh
kiln texcomic [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-edge-strength strength` | `0.85` | dark-ink Sobel contour blend strength (0..1) |
| `-edge-threshold cutoff` | `0.2` | Sobel gradient magnitude cutoff (0.05..0.95) |
| `-halftone-angle degrees` | `45` | halftone screen rotation in degrees |
| `-halftone-size pixels` | `6` | Ben-Day halftone cell pitch in pixels (0 disables, or 2..32) |
| `-halftone-strength strength` | `0.35` | halftone dot overlay strength (0..1) |
| `-ink-color #RRGGBB` | `#101014` | ink contour and halftone dot #RRGGBB color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels channel` | `5` | posterization tone bands per channel (2..16) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified |
| `-saturation multiplier` | `1.15` | comic color pop saturation multiplier (0..2.5) |

## kiln texpattern

Generate 2D-seamless procedural geometric pattern and tile mask textures with optional heightmap output.

```sh
kiln texpattern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#d8dce2` | primary tile #RRGGBB hex color |
| `-color-b #RRGGBB` | `#9aa5b4` | secondary alternating tile #RRGGBB hex color |
| `-grout fraction` | `0.08` | mortar or border thickness fraction (0..0.4) |
| `-grout-color #RRGGBB` | `#2b3038` | grout or background #RRGGBB hex color |
| `-height height` | `256` | output texture height in pixels (16..2048) |
| `-height-out file` |  | optional grayscale heightmap PNG file for bump or normal baking |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output pattern PNG file (required) |
| `-scale count` | `4` | integer periodic repeat count (1..32) |
| `-seed seed` | `1` | deterministic seed for per-tile tonal variation |
| `-type type` | `hex` | geometric pattern type (hex, brick, herringbone, chevron, scales, diamond, weave, polka) |
| `-variation amount` |  | per-tile tonal variation amount (0..0.5) |
| `-width width` | `256` | output texture width in pixels (16..2048) |

## kiln texweather

Composite procedural weathering (rust, moss, grime, dust or scratches) onto a game texture.

```sh
kiln texweather [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.5` | weathering amount (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `rust` | weathering mode (rust, moss, grime, dust or scratches) |
| `-o file` |  | output weathered PNG or JPEG file |
| `-scale scale` | `1` | procedural pattern frequency scale (>0) |
| `-seed seed` | `1` | deterministic noise seed |
| `-tile` | `true` | enable seamless periodic wrapping for tileable game textures |

## kiln texvoronoi

Generate 2D-seamless procedural Voronoi and cellular textures modeled after Blender's Voronoi Texture node.

```sh
kiln texvoronoi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#000000` | low-value #RRGGBB hex tint for grayscale modes |
| `-color-b #RRGGBB` | `#ffffff` | high-value #RRGGBB hex tint for grayscale modes |
| `-exponent exponent` | `2` | Minkowski distance exponent (0.25..16) |
| `-feature feature` | `f1` | Voronoi feature (f1, f2, smooth-f1, distance-to-edge, cell-color, crackle) |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metric metric` | `euclidean` | distance metric (euclidean, manhattan, chebyshev, minkowski) |
| `-o file` |  | output Voronoi PNG file (required) |
| `-randomness amount` | `1` | cell point jitter amount (0..1) |
| `-scale frequency` | `8` | integer periodic cell grid frequency (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-smoothness radius` | `0.25` | polynomial smoothing radius for smooth-f1 (0..1) |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |

## kiln texwave

Generate 2D-seamless procedural wave textures (wood grain, marble veins, sand dunes, ripples).

```sh
kiln texwave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a color` | `#000000` | low-value hex color (#RRGGBB) |
| `-color-b color` | `#ffffff` | high-value hex color (#RRGGBB) |
| `-detail octaves` | `3` | distortion fBM octaves (1..8) |
| `-detail-roughness roughness` | `0.5` | distortion octave roughness (0..1) |
| `-detail-scale multiplier` | `2` | integer distortion frequency multiplier (1..16) |
| `-direction axis` | `x` | wave orientation axis (x, y, diagonal) |
| `-distortion amount` | `4` | periodic fBM phase warp amount (0..32) |
| `-height pixels` | `512` | output height in pixels (16..2048) |
| `-invert` |  | invert output values (1 - x) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output wave PNG file (required) |
| `-phase offset` |  | wave phase offset in radians |
| `-profile profile` | `sin` | periodic wave profile (sin, saw, triangle) |
| `-scale frequency` | `6` | integer periodic wave frequency (1..64) |
| `-seed seed` | `1` | deterministic RNG seed for distortion |
| `-size N\|WxH` |  | shorthand output size N\|WxH in pixels (16..2048; overridden by -width/-height) |
| `-type type` | `bands` | wave type (bands, rings) |
| `-width pixels` | `512` | output width in pixels (16..2048) |

## kiln texmagic

Generate 2D-seamless iridescent interference, oil-slick, and arcane-energy textures modeled after Blender's Magic Texture node.

```sh
kiln texmagic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#000000` | low-value #RRGGBB hex tint for duotone mode |
| `-color-b #RRGGBB` | `#ffffff` | high-value #RRGGBB hex tint for duotone mode |
| `-depth depth` | `2` | trigonometric cascade depth (0..10) |
| `-distortion distortion` | `1` | trigonometric cascade distortion (0..100) |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, fac, iridescent, duotone) |
| `-o file` |  | output Magic texture PNG file (required) |
| `-scale frequency` | `4` | integer periodic torus frequency (1..128) |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |
| `-z-slice offset` |  | phase offset along the Z slice |

## kiln texbrick

Generate 2D-seamless procedural brick, ashlar masonry, height, and mortar textures modeled after Blender's Brick Texture node.

```sh
kiln texbrick [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias bias` |  | per-brick color bias toward -color-1 or -color-2 (-1..1) |
| `-color-1 #RRGGBB` | `#a64b32` | primary brick #RRGGBB hex color |
| `-color-2 #RRGGBB` | `#6e2c1b` | secondary brick #RRGGBB hex color |
| `-cols columns` | `6` | integer brick columns across X (1..128) |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, height, mortar, id) |
| `-mortar thickness` | `0.04` | mortar joint thickness relative to cell (0..0.45) |
| `-mortar-color #RRGGBB` | `#b8b2a6` | mortar joint #RRGGBB hex color |
| `-mortar-smooth falloff` | `0.2` | mortar bevel smoothstep falloff (0..1) |
| `-o file` |  | output brick texture PNG file (required) |
| `-offset offset` | `0.5` | running bond row stagger offset (0..1) |
| `-offset-freq N` | `2` | apply row stagger every N rows (1..64) |
| `-rows rows` | `12` | integer brick rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-squash multiplier` | `1` | horizontal brick width multiplier on squash rows (0.1..16) |
| `-squash-freq N` | `2` | apply horizontal squash every N rows (1..64) |
| `-wear amount` | `0.15` | periodic micro-grain and edge roughness amount (0..1) |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |

## kiln texgradient

Generate procedural gradient and multi-stop color ramp textures modeled after Blender's Gradient Texture node.

```sh
kiln texgradient [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-from-fac` |  | write gradient factor into the alpha channel for transparent particle masks |
| `-angle degrees` |  | rotation degrees around gradient center |
| `-center-x x` | `0.5` | normalized center x coordinate (0..1) |
| `-center-y y` | `0.5` | normalized center y coordinate (0..1) |
| `-dither` |  | apply ordered 4x4 Bayer dithering to reduce 8-bit banding |
| `-height height` |  | output texture height in pixels (1..4096; defaults to -size) |
| `-invert` |  | invert gradient factor (1 - fac) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output gradient PNG file (required) |
| `-repeat mode` | `clamp` | coordinate wrap mode (clamp, repeat, pingpong) |
| `-scale scale` | `1` | gradient coordinate scale (0.001..1000) |
| `-size pixels` | `512` | square texture pixels (1..4096) when -width or -height is unset |
| `-stops #RRGGBB` | `#000000,#ffffff` | comma-separated #RRGGBB, \`#RRGGBBAA\`, or \`pos:#RRGGBB\` color ramp stops |
| `-type type` | `linear` | gradient type (linear, quadratic, easing, diagonal, spherical, quadratic-sphere, radial, diamond) |
| `-width width` |  | output texture width in pixels (1..4096; defaults to -size) |

## kiln texao

Bake a Horizon-Based Ambient Occlusion (HBAO) or inverted cavity map from a grayscale heightmap.

```sh
kiln texao [flags] <heightmap-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias threshold` | `0.05` | minimum horizon elevation threshold to avoid self-shadowing (0..0.9) |
| `-dirs directions` | `16` | number of equally-spaced 2D ray directions (4..32) |
| `-gamma gamma` | `1` | output contrast gamma (>0) |
| `-height-scale scale` | `8` | vertical relief scale in pixels (>0) |
| `-invert` |  | output inverted cavity mask where deep crevices are bright white |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output grayscale RGBA PNG or JPEG file |
| `-radius radius` | `12` | horizon ray-march radius in pixels (1..64) |
| `-strength strength` | `1` | occlusion strength multiplier (>=0) |
| `-tile` | `true` | enable periodic toroidal wrapping for tileable game heightmaps |

## kiln texchecker

Generate 2D-seamless procedural checkerboard, diamond-tile, octagonal floor, and nested UV-test textures modeled after Blender's Checker Texture node.

```sh
kiln texchecker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-1 #RRGGBB` | `#e8e4dc` | primary tile #RRGGBB hex color |
| `-color-2 #RRGGBB` | `#2b2e33` | secondary tile #RRGGBB hex color |
| `-cols columns` | `8` | even checker columns across X (2..256) |
| `-grout width` |  | recessed tile grout seam width relative to cell (0..0.25) |
| `-grout-color #RRGGBB` | `#555555` | recessed grout seam #RRGGBB hex color |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, mask, height) |
| `-o file` |  | output checker texture PNG file (required) |
| `-rows rows` | `8` | even checker rows across Y (2..256) |
| `-scale cells` |  | even checker cells for both -cols and -rows (2..256; overridden by -cols/-rows) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-softness falloff` | `0.01` | anti-aliased edge smoothing falloff (0..0.25) |
| `-style style` | `classic` | checker pattern style (classic, diamond, octagonal, nested) |
| `-wear amount` |  | seeded periodic tile tint and grain amount (0..1) |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |

## kiln texrough

Synthesize a physically calibrated PBR roughness or gloss map from an albedo or heightmap texture.

```sh
kiln texrough [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast contrast` | `1` | roughness signal contrast (>0) |
| `-edge-polish bias` | `-0.15` | Sobel edge roughness bias (-1..1; negative polishes worn edges, positive roughens chipped edges) |
| `-gamma gamma` | `1` | roughness signal gamma (>0) |
| `-gloss` |  | output inverted glossiness (1 - roughness) for specular-gloss workflows |
| `-invert-luma` | `true` | invert Rec.709 luminance so darker crevices are rougher and brighter highlights are smoother |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max value` | `0.85` | maximum PBR roughness value (0..1) |
| `-min value` | `0.2` | minimum PBR roughness value (0..1) |
| `-o file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `2` | local variance window radius in pixels (1..32) |
| `-tile` | `true` | enable seamless periodic wrapping for tileable game textures |
| `-variance-weight weight` | `0.35` | local micro-contrast variance weight (0..1) |

## kiln texmetallic

Synthesize a PBR metallic and bare-metal edge-wear mask from an albedo texture.

```sh
kiln texmetallic [flags] <albedo-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-binary` |  | snap output strictly to 0 or 255 for binary metallic/dielectric masks |
| `-edge-wear strength` | `0.6` | bare-metal edge-wear chip strength (0..1) |
| `-invert` |  | invert the resulting metallic mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-luma-min floor` | `0.35` | minimum luminance floor for metallic classification (0..1) |
| `-mode mode` | `luma-sat` | synthesis mode (luma-sat, edge-wear, painted or threshold) |
| `-o file` |  | output grayscale RGBA PNG or JPEG file |
| `-rust-cut strength` | `0.5` | rust-hue dielectric suppression strength in painted mode (0..1) |
| `-sat-max ceiling` | `0.35` | maximum saturation ceiling for metallic classification (0..1) |
| `-scale scale` | `1` | procedural wear noise frequency scale (>0) |
| `-seed seed` | `1` | deterministic wear noise seed |
| `-softness softness` | `0.1` | smoothstep transition softness (0..1) |
| `-threshold threshold` | `0.5` | luminance threshold for threshold mode (0..1) |
| `-tile` | `true` | enable periodic toroidal wrapping for tileable game textures |

## kiln texcurv

Bake a signed curvature, convexity edge-wear, or concave cavity map from a heightmap or normal map.

```sh
kiln texcurv [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast contrast` | `1` | output tonal contrast (>0) |
| `-directx` |  | flip normal map green channel for DirectX (-Y-up) tangent-space normal maps |
| `-input kind` | `height` | input map kind: height (luminance heightmap) or normal (tangent-space normal map) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `signed` | output curvature mode: signed (0.5 flat), convex (edge-wear mask), or concave (cavity grime mask) |
| `-o file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `2` | multi-scale curvature sampling radius in pixels (1..16) |
| `-strength strength` | `4` | curvature amplitude strength multiplier (>0) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

## kiln texflow

Generate 2D-seamless game flow-map and curl-noise vector-field textures.

```sh
kiln texflow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | flow direction degrees (river heading or radial rotation) |
| `-blue-speed` | `true` | encode flow speed in blue channel (false writes neutral 128) |
| `-center-x center` | `0.5` | normalized horizontal center for vortex/radial modes (0..1) |
| `-center-y center` | `0.5` | normalized vertical center for vortex/radial modes (0..1) |
| `-flip-y` |  | invert green channel Y velocity for DirectX vs OpenGL UV conventions |
| `-height pixels` | `512` | output height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `curl` | flow field mode (curl, river, vortex, radial, waterfall) |
| `-o file` |  | output flow-map PNG file (required) |
| `-octaves octaves` | `3` | periodic curl fBM octaves (1..6) |
| `-scale scale` | `4` | integer periodic curl frequency scale (1..64) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | shorthand output size N\|WxH in pixels (16..2048; overridden by -width/-height) |
| `-spiral spiral` |  | inward/outward vortex spiral factor (-1..1) |
| `-strength multiplier` | `1` | velocity field magnitude multiplier (> 0..16) |
| `-turbulence amount` | `0.35` | curl eddy perturbation amount (0..8) |
| `-width pixels` | `512` | output width in pixels (16..2048) |

## kiln texsdf

Bake an exact 2D Signed Distance Field (SDF) texture from an alpha or channel mask.

```sh
kiln texsdf [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-copy` |  | write the baked SDF into the output alpha channel as well as RGB |
| `-channel channel` | `alpha` | source mask channel: alpha, luma (Rec.709), r, g, or b |
| `-invert` |  | swap inside and outside mask regions |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `signed` | distance output mode: signed (0.5 on boundary), unsigned (exterior halo), or inner (interior bevel) |
| `-o file` |  | output grayscale RGBA PNG or JPEG file (required) |
| `-spread radius` | `16` | SDF falloff radius in pixels (>0) |
| `-threshold threshold` | `0.5` | mask binarization threshold in \[0..1\] |
| `-tile` |  | enable periodic toroidal wrapping for seamless tileable masks |

## kiln texspark

Generate procedural game VFX particle, flare, shockwave, slash-arc, and magic-rune sprite textures.

```sh
kiln texspark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | sprite rotation degrees |
| `-arms arms` | `6` | spike or polygon arms for star and rune-ring (3..16) |
| `-color #RRGGBB` | `#ff8822` | outer glow hex #RRGGBB color |
| `-core-color #RRGGBB` | `#ffffff` | hot core hex #RRGGBB color |
| `-height pixels` | `256` | output height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amount` | `0.25` | fBM turbulence amount (0..1) |
| `-o file` |  | output VFX sprite PNG file (required) |
| `-opaque-bg` |  | render over opaque black background (alpha=255) for pure additive blending |
| `-premultiply` |  | output premultiplied alpha RGB for additive/premul shaders |
| `-seed seed` | `1` | deterministic RNG seed |
| `-shape shape` | `flare` | VFX sprite shape (flare, star, ring, shockwave, puff, slash, rune-ring, spark) |
| `-size N\|WxH` |  | shorthand output size N\|WxH in pixels (16..2048; overridden by -width/-height) |
| `-softness softness` | `0.35` | falloff softness (> 0..10) |
| `-thickness thickness` | `0.15` | ring, slash, rune, or streak thickness (> 0..1) |
| `-width pixels` | `256` | output width in pixels (16..2048) |

## kiln texchroma

Remove a chroma-key or solid-color backdrop from a sprite or texture with edge feathering and despill.

```sh
kiln texchroma [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-despill strength` | `0.75` | edge spill decontamination strength in \[0..1\] to suppress key-color fringe |
| `-erode radius` |  | alpha matte erosion radius in pixels (0..4) to trim stubborn backdrop halos |
| `-invert` |  | keep only the keyed backdrop region as a mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key color` | `auto` | backdrop key color: auto (4-corner median), green, blue, magenta, black, white, or #RRGGBB |
| `-o file` |  | output transparent RGBA PNG file (required) |
| `-softness width` | `0.1` | smoothstep feather width in \[0..1\] above -tolerance for semi-transparent edges |
| `-space space` | `ycbcr` | color distance space: ycbcr (chroma-weighted for shaded screens) or rgb (Euclidean for flat backdrops) |
| `-tolerance threshold` | `0.15` | key distance threshold in \[0..1\] below which pixels become fully transparent |

## kiln texemboss

Apply directional emboss, shaded-relief, and baked-lighting stylization to a texture.

```sh
kiln texemboss [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ambient level` | `0.35` | ambient fill light level (0..1) |
| `-angle degrees` | `135` | directional light azimuth in degrees (0=+X right, 90=+Y top, 135=top-left) |
| `-blend mode` | `replace` | relief blend mode: replace (shaded relief), overlay (albedo relief pop), or multiply |
| `-elevation degrees` | `45` | directional light elevation in degrees (5..89) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color #RRGGBB` | `#ffffff` | highlight tint #RRGGBB or \`#RGB\` hex color |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-shadow-color #RRGGBB` | `#000000` | shadow tint #RRGGBB or \`#RGB\` hex color |
| `-specular intensity` |  | Blinn-Phong specular highlight intensity (0..1) |
| `-strength strength` | `2` | relief normal gradient strength multiplier (>0) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

## kiln texdelight

Remove uneven baked lighting gradients and directional shadows from an albedo texture.

```sh
kiln texdelight [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-gain clamp` | `3` | maximum multiplicative gain clamp (1..8) in ratio mode |
| `-mode mode` | `ratio` | de-lighting mode: ratio (multiplicative albedo recovery) or highpass (subtractive gradient removal) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preserve-chroma` | `true` | preserve hue ratios when bright lifted pixels approach the highlight gamut limit |
| `-radius radius` | `32` | low-pass Gaussian illumination blur radius in pixels (1..128) |
| `-shadow-floor floor` | `0.08` | minimum low-pass luminance floor (0.01..0.5) to prevent dark shadow noise amplification |
| `-strength strength` | `0.85` | de-lighting correction strength (0..1) |
| `-target-luma luminance` |  | explicit target mean luminance in (0..1\] (0 preserves the input mean luminance) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

## kiln texsharpen

Sharpen or isolate high-frequency detail in a texture with unsharp mask, high-pass, or Laplacian filtering.

```sh
kiln texsharpen [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `1` | sharpening amount multiplier (>=0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-luma-only` |  | sharpen luminance only while preserving original chroma ratios |
| `-mode mode` | `unsharp` | sharpening mode: unsharp (Gaussian unsharp mask), highpass (0.5-centered detail layer), or laplacian (3x3 8-neighbor kernel) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-radius radius` | `2` | Gaussian blur radius in pixels for unsharp and highpass modes (1..32) |
| `-threshold threshold` |  | minimum detail difference threshold before sharpening (0..1) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

## kiln texbilateral

Apply an edge-preserving bilateral denoise and painterly paint-smoothing filter to a texture.

```sh
kiln texbilateral [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-iterations passes` | `1` | number of bilateral filter passes (1..8; 3-5 for stylized paint smoothing) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preserve-alpha` | `true` | preserve the input alpha channel verbatim instead of filtering it |
| `-radius radius` | `3` | spatial kernel radius in pixels (1..12) |
| `-sigma-color sigma` | `0.15` | color range sigma in normalized \[0..1\] RGB distance ((0..1\]) |
| `-sigma-space sigma` | `2` | spatial Gaussian sigma in pixels (>0) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

## kiln texinvert

Invert selected RGBA channels, flip OpenGL/DirectX normal map Y, or swizzle PBR texture channels.

```sh
kiln texinvert [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels string` |  | channels to invert as a subset of r,g,b,a (e.g. g, rgb, a, rgba; defaults to rgb when -preset is custom and -swizzle is empty) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | invert RGB channels in linear space using sRGB transfer curves |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preset preset` | `custom` | inversion preset: custom, normal-y (OpenGL\<->DirectX Y-flip), rough-to-gloss, gloss-to-rough, alpha, rgb, or rgba |
| `-renormalize-normal` |  | renormalize RGB as a unit tangent-space normal with nz >= 0 after channel operations |
| `-swizzle mapping` |  | 4-character output channel mapping from r,g,b,a,R,G,B,A,0,1 (uppercase inverts, e.g. rGb1, bgra, rrr1) |

## kiln texvignette

Apply a radial, box, or superellipse vignette, alpha border fade, or decal falloff mask to a texture.

```sh
kiln texvignette [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-x center` | `0.5` | normalized horizontal center in \[0..1\] |
| `-center-y center` | `0.5` | normalized vertical center in \[0..1\] |
| `-color color` | `#000000` | target hex color (#RGB or #RRGGBB) used when -mode is color |
| `-invert` |  | invert falloff to fade the center instead of the outer edges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `alpha` | vignette mode: alpha (fade border alpha), darken (darken RGB toward black), or color (blend RGB toward -color) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-power exponent` | `1` | falloff curve exponent (>0; higher values push fade closer to the edge) |
| `-radius radius` | `0.65` | inner untouched radius in \[0..1\] before falloff begins |
| `-roundness exponent` | `4` | superellipse Lp exponent (>=1; 2 matches circle, higher values approach box) |
| `-shape shape` | `circle` | falloff shape: circle (elliptical radial), box (rectangular Chebyshev), or superellipse (rounded-rect Lp norm) |
| `-softness width` | `0.35` | transition width in (0..1\] from inner radius to full falloff |
| `-strength strength` | `1` | maximum falloff strength in \[0..1\] |

## kiln texwrap

Tile a texture seamlessly via toroidal offset, raised-cosine cross-seam blend, or 2x2 mirroring.

```sh
kiln texwrap [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-expand` |  | double output dimensions (2x2) in mirror mode instead of preserving input size |
| `-feather width` | `0.25` | raised-cosine cross-seam feather width fraction in (0..0.5\] for blend mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `blend` | wrap mode: blend (cross-seam feather heal), offset (toroidal roll), or mirror (2x2 mirrored tile) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-px-x pixels` |  | horizontal toroidal offset in pixels for offset mode (overrides -shift-x when set) |
| `-px-y pixels` |  | vertical toroidal offset in pixels for offset mode (overrides -shift-y when set) |
| `-shift-x fraction` | `0.5` | horizontal toroidal offset fraction in \[0..1) for offset mode |
| `-shift-y fraction` | `0.5` | vertical toroidal offset fraction in \[0..1) for offset mode |
| `-unroll` | `true` | roll blended output back so the original composition stays centered |

## kiln texposter

Quantize, palette-map, pixelate, and ordered-dither a texture into a retro or pixel-art style.

```sh
kiln texposter [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cut threshold` |  | alpha cutout threshold (0 preserves alpha; >0 snaps alpha to 0/255) |
| `-colors colors` |  | comma-separated #RRGGBB hex colors for -palette custom |
| `-dither matrix` | `bayer4` | ordered dithering matrix: none, bayer2, bayer4, or bayer8 |
| `-dither-strength strength` | `0.35` | ordered dithering strength (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels steps` | `6` | per-channel quantization steps for -palette levels (2..64) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-palette mode` | `levels` | palette mode: levels (uniform channel steps), gameboy, pico8, sweetie16, cga, sepia, or custom |
| `-pixel-size size` | `1` | macro-pixel block size in pixels before palette mapping (>=1) |

## kiln texcrop

Auto-trim sprite margins, crop an explicit sub-rectangle, and pad to square or power-of-two canvases.

```sh
kiln texcrop [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align alignment` | `center` | sprite alignment inside padded canvas: center, top-left, or bottom-center |
| `-auto` | `true` | auto-trim empty margins (default true unless an explicit -x/-y/-width/-height crop rectangle is given) |
| `-bg color` | `transparent` | padded margin fill color: transparent, #RRGGBB, or #RRGGBBAA |
| `-height pixels` |  | explicit crop height in pixels (>0; disables -auto) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-pad pixels` |  | safety margin pixels added on each side of the cropped sprite (>=0) |
| `-pot` |  | pad the output canvas to the next power-of-two dimensions |
| `-square` |  | pad the output canvas into a square (max(w, h) x max(w, h)) |
| `-threshold cutoff` | `0.01` | auto-trim cutoff in \[0..1\] |
| `-trim-by mode` | `alpha` | auto-trim mode: alpha (alpha > threshold) or corner (RGB distance from top-left pixel > threshold) |
| `-width pixels` |  | explicit crop width in pixels (>0; disables -auto) |
| `-x pixels` |  | explicit crop origin X in pixels (>=0) |
| `-y pixels` |  | explicit crop origin Y in pixels (>=0) |

## kiln texsplat

Synthesize a normalized 4-layer RGBA terrain splat weight map from a heightmap.

```sh
kiln texsplat [flags] <heightmap.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend width` | `0.12` | smoothstep transition width in \[0.01..0.5\] between material bands (overrides preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amplitude` | `0.06` | deterministic 2D value-noise breakup amplitude in \[0..0.5\] (overrides preset) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preset preset` | `alpine` | biome preset: alpine, desert, volcanic, coastal, or tundra |
| `-rock-slope threshold` | `0.35` | normalized Sobel slope threshold in \[0..1\] above which rock/cliff dominates (overrides preset) |
| `-sand-height threshold` | `0.25` | normalized elevation threshold in \[0..1\] below which sand/dirt dominates (overrides preset) |
| `-seed seed` | `1` | deterministic RNG/noise seed |
| `-snow-height threshold` | `0.72` | normalized elevation threshold in \[0..1\] above which snow/peak dominates (overrides preset) |
| `-strength multiplier` | `4` | height-to-slope Sobel multiplier in \[0.1..20\] (overrides preset) |
| `-wrap` |  | wrap Sobel gradient sampling at edges for seamless tiling |

## kiln texgrid

Synthesize anti-aliased procedural sci-fi tech-grid, blueprint, polar radar, isometric, and HUD reticle textures.

```sh
kiln texgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` |  | background #RRGGBB or \`#RRGGBBAA\` hex color (defaults to mode palette, or transparent with -transparent) |
| `-cells count` | `8` | major cell or polar ring count (1..128) |
| `-glow radius` |  | soft outer glow halo radius in pixels around major lines (0..16) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width pixels` | `2` | major line thickness in pixels (0.25..64) |
| `-major #RRGGBB` |  | major line #RRGGBB or \`#RRGGBBAA\` hex color (defaults to mode palette) |
| `-minor #RRGGBB` |  | minor line #RRGGBB or \`#RRGGBBAA\` hex color (defaults to mode palette) |
| `-minor-width pixels` | `1` | minor line thickness in pixels (0..32; 0 hides minor lines) |
| `-mode mode` | `cartesian` | pattern mode (cartesian, blueprint, polar, isometric, reticle) |
| `-o file` |  | output grid texture PNG file (required) |
| `-subdivisions multiplier` | `4` | minor subdivisions per major cell or polar spoke multiplier (1..32) |
| `-transparent` |  | render on a transparent alpha background for HUD and decal overlays |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texhalftone

Apply stylized comic or manga halftone dot, line-screen, diamond, or CMYK rosette screening to a texture.

```sh
kiln texhalftone [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `45` | base screen rotation angle in degrees |
| `-cell-size pitch` | `8` | halftone screen cell pitch in pixels (2..128) |
| `-contrast contrast` | `1` | tonal contrast curve applied before dot sizing (0.1..4.0) |
| `-ink #RRGGBB` | `#111111` | foreground ink #RRGGBB hex color in mono mode |
| `-invert` |  | invert luminance (light dots on dark ink) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-mode mode` | `mono` | halftone screening mode: mono, cmyk, or color |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-paper #RRGGBB` | `#F6F2E8` | background paper #RRGGBB hex color in mono mode |
| `-shape shape` | `circle` | halftone dot shape: circle, diamond, line, or square |
| `-softness softness` | `0.15` | anti-alias edge softness of halftone dots (0..1) |

## kiln texbloom

Apply Blender Compositor-style fog-glow, anamorphic streaks, or starburst bloom to a texture.

```sh
kiln texbloom [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | streak or starburst rotation angle in degrees |
| `-bloom-only` |  | output only the extracted bloom pass for additive engine compositing |
| `-intensity strength` | `0.85` | additive bloom strength (0..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `fog-glow` | bloom mode (fog-glow, streaks or star) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-radius radius` | `8` | bloom spread radius in pixels (1..128) |
| `-soft-knee width` | `0.25` | quadratic soft-knee width around threshold (0..1) |
| `-streaks rays` | `4` | number of glare rays for star mode (1..8) |
| `-threshold threshold` | `0.75` | luminance threshold above which pixels emit bloom (0..1) |
| `-tint hex` | `#FFFFFF` | bloom color hex tint (#RGB or #RRGGBB) |
| `-wrap` |  | wrap coordinates seamlessly across borders for tileable emissive textures |

## kiln texglitch

Apply deterministic cyberpunk, VHS, datamosh, or CRT glitch post-processing to a PNG image.

```sh
kiln texglitch [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-intensity strength` | `0.5` | overall glitch strength (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-mode mode` | `cyber` | glitch mode: cyber, vhs, datamosh, or crt |
| `-noise amount` | `0.1` | digital static snow and grain amount (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-rgb-split offset` | `4` | horizontal red/blue chromatic split offset in pixels (0..64) |
| `-scanlines depth` | `0.25` | CRT scanline darkening depth (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-shift shift` | `12` | maximum horizontal tear shift in pixels (0..256) |
| `-slices bands` | `12` | number of torn horizontal displacement bands (0..128) |

## kiln texpixelate

Pixelate or downscale a texture into crisp pixel art with optional binary alpha, silhouette outline, and pixel grid.

```sh
kiln texpixelate [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold threshold` | `128` | binary alpha threshold (0 preserves continuous alpha; 1..255 snaps alpha to 0/255) |
| `-block size` | `8` | pixel block size in source pixels (1..256) |
| `-downscale` |  | output low-resolution pixel grid (ceil(W/block) x ceil(H/block)) instead of upscaled source size |
| `-grid-alpha opacity` |  | pixel-grid separator line opacity between blocks when -downscale is false (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `average` | block sampling mode: average, center, or dominant |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-outline` |  | draw a 1-block silhouette outline around opaque sprite blocks |
| `-outline-color #RRGGBB` | `#141013` | silhouette outline #RRGGBB hex color when -outline is set |

## kiln texcaustic

Synthesize seamless tileable underwater and glass light-caustics textures with optional RGB chromatic dispersion.

```sh
kiln texcaustic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | deep water background #RRGGBB hex color |
| `-brightness multiplier` | `1` | caustic intensity multiplier (0.1..4) |
| `-cells count` | `8` | periodic cell grid count for seamless tiling (2..64) |
| `-color #RRGGBB` | `#B8F2FF` | caustic light #RRGGBB hex tint |
| `-dispersion offset` | `0.015` | RGB chromatic offset used in prism mode (0..0.1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `water` | caustic synthesis mode (water, prism, ripples) |
| `-o file` |  | output caustic texture PNG file (required) |
| `-phase phase` |  | periodic animation phase in \[0, 1) where 0 and 1 match identically |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness exponent` | `3.5` | caustic filament contrast exponent (0.5..16) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texwood

Synthesize seamless procedural wood grain, floorboards, herringbone parquet, and end-grain PBR textures.

```sh
kiln texwood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distortion distortion` | `2.5` | fBm turbulence grain distortion (0..20) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output wood texture PNG file (required) |
| `-pattern pattern` | `planks` | wood layout pattern (planks, grain, herringbone, endgrain) |
| `-planks-x columns` | `2` | plank columns across X for planks and herringbone (1..32) |
| `-planks-y rows` | `6` | plank rows across Y (1..64) |
| `-preset preset` | `oak` | wood species color preset (oak, walnut, pine, cherry, ebony, weathered) |
| `-rings density` | `12` | annual wood ring density (1..100) |
| `-seam fraction` | `0.03` | plank bevel seam gap fraction (0..0.25) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texfabric

Synthesize seamless procedural woven cloth, denim twill, tartan plaid, quilted gambeson, and chainmail PBR textures.

```sh
kiln texfabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output fabric texture PNG file (required) |
| `-preset preset` | `linen` | color palette preset (linen, denim, burlap, crimson-tartan, gambeson, steel-mail) |
| `-roughness strength` | `0.15` | fiber micro-variation and fuzz noise strength (0..1) |
| `-seed seed` | `1` | deterministic integer seed |
| `-threads count` | `32` | seamless thread or cell repeat count across the tile (4..256) |
| `-warp #RRGGBB` |  | optional warp #RRGGBB hex color override |
| `-weave weave` | `plain` | fabric weave pattern (plain, twill, tartan, quilted, chainmail) |
| `-weft #RRGGBB` |  | optional weft #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texmarble

Synthesize seamless procedural marble, granite, travertine, and terrazzo architectural stone textures.

```sh
kiln texmarble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base #RRGGBB` |  | optional base stone #RRGGBB hex color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/roughness map with recessed veins and pores |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stone texture PNG file (required) |
| `-pattern pattern` | `veined` | stone pattern (veined, granite, travertine, terrazzo) |
| `-preset preset` | `carrara` | stone color preset (carrara, nero-gold, emerald, rose, granite-gray, terrazzo-cream) |
| `-scale frequency` | `4` | periodic feature frequency (1..32; rounded to integer period for seamless tiling) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-sharpness exponent` | `2.5` | vein and pore contrast exponent (0.5..12) |
| `-turbulence intensity` | `3.5` | domain-warp distortion intensity (0..16) |
| `-vein #RRGGBB` |  | optional vein or aggregate #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texclouds

Synthesize seamless tileable procedural clouds, sky-dome cirrus/cumulus, billowing smoke, and space nebula textures.

```sh
kiln texclouds [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output transparent-background PNG where cloud density drives alpha |
| `-cloud #RRGGBB` |  | lit cloud/plasma #RRGGBB hex color (defaults to mode palette) |
| `-coverage coverage` | `0.5` | cloud density coverage bias (0.05..0.95) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cumulus` | cloud synthesis mode (cumulus, cirrus, smoke, nebula) |
| `-o file` |  | output clouds texture PNG file (required) |
| `-octaves octaves` | `5` | fBm detail octaves (1..8) |
| `-scale frequency` | `4` | base periodic cell frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-shadow #RRGGBB` |  | cloud underside/secondary #RRGGBB hex color (defaults to mode palette) |
| `-sky #RRGGBB` |  | background sky #RRGGBB hex color (defaults to mode palette) |
| `-softness softness` | `0.35` | cloud edge transition softness (0.05..1) |
| `-warp strength` | `0.6` | domain-warp turbulence strength (0..4) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texdither

Apply error-diffusion or ordered dithering with retro console palettes to a texture.

```sh
kiln texdither [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-dither` |  | dither alpha channel to binary 0/255 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `4` | per-channel quantization levels when -palette uniform (2..64) |
| `-method algorithm` | `floyd-steinberg` | dithering algorithm: floyd-steinberg, atkinson, stucki, sierra-lite, bayer4, or bayer8 |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-palette palette` | `uniform` | target color palette: uniform, 1bit, gameboy, pico8, cga, or c64 |
| `-serpentine` | `true` | alternate scanline direction on odd rows for error diffusion |
| `-strength strength` | `1` | error diffusion or ordered dither strength (0..1) |

## kiln texedge

Extract edge-wear masks, ink contours, or stylized line-art overlays from a texture.

```sh
kiln texedge [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#FFFFFF` | background #RRGGBB hex color for ink style |
| `-color-edges` | `true` | compute max gradient across R, G, B channels instead of luminance only |
| `-edge-color #RRGGBB` | `#111111` | edge line #RRGGBB hex color for ink, overlay, and alpha styles |
| `-invert` |  | invert extracted edge mask intensity |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-method method` | `sobel` | edge detection method: sobel, scharr, laplacian, or dog |
| `-mix opacity` | `1` | edge overlay opacity in overlay style (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-sigma sigma` | `1.2` | base Gaussian sigma in pixels for dog mode (0.3..8.0) |
| `-strength multiplier` | `1.5` | edge gain multiplier (0.1..20.0) |
| `-style style` | `mask` | output style: mask, ink, overlay, or alpha |
| `-threshold floor` |  | soft-threshold noise floor below which weak gradients are suppressed (0..1) |
| `-wrap` |  | wrap border sampling seamlessly for tileable textures |

## kiln texradial

Synthesize procedural radial particle, shockwave ring, starburst flare, vortex, and magic halo VFX sprites.

```sh
kiln texradial [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write intensity to alpha channel (false outputs additive RGB on opaque black) |
| `-falloff exponent` | `2.2` | radial falloff exponent (0.2..16) |
| `-height height` | `256` | output sprite height in pixels (16..4096) |
| `-inner #RRGGBB` | `#FFFFFF` | hot core #RRGGBB hex color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise noise` |  | organic angular/radial noise modulation (0..1) |
| `-o file` |  | output radial VFX sprite PNG file (required) |
| `-outer #RRGGBB` | `#38BDF8` | outer glow tint #RRGGBB hex color |
| `-radius radius` | `0.65` | ring or halo peak radius in normalized \[0, 1\] (0.05..0.95) |
| `-rays count` | `6` | ray or arm count for starburst, vortex, and halo (1..32) |
| `-seed seed` | `1` | deterministic RNG seed for noise modulation |
| `-shape shape` | `glow` | radial VFX shape (glow, ring, starburst, vortex, halo) |
| `-thickness thickness` | `0.12` | ring or halo radial thickness (0.01..0.5) |
| `-twist twist` | `3` | spiral twist factor for vortex (-20..20) |
| `-width width` | `256` | output sprite width in pixels (16..4096) |

## kiln texmosaic

Stylize a texture into stained-glass, Voronoi crystal, hexagonal honeycomb, triangular, or diamond mosaic cells.

```sh
kiln texmosaic [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel strength` | `0.2` | directional glass-facet shading strength across each cell (0..1) |
| `-border width` | `1.5` | stained-glass leading / grout width in pixels (0..16; 0 disables borders) |
| `-border-color #RRGGBB` | `#141418` | leading / grout #RRGGBB hex color |
| `-cell-size pixels` | `16` | mosaic cell pitch in pixels (3..256) |
| `-jitter jitter` | `0.75` | Voronoi cell seed jitter (0..1; 0 is a square grid, 1 is full organic Voronoi) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor between original image and mosaic output (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-sample mode` | `average` | cell color sampling mode: average or center |
| `-seed seed` | `1` | deterministic RNG seed for Voronoi jitter |
| `-shape shape` | `voronoi` | mosaic cell shape: voronoi, hex, triangle, or diamond |
| `-wrap` |  | wrap cells periodically across image edges for seamless tileable textures |

## kiln texmetal

Synthesize seamless procedural brushed, diamond-plate, corrugated, riveted, and hex-mesh industrial metal PBR textures.

```sh
kiln texmetal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output metal texture PNG file (required) |
| `-pattern pattern` | `brushed` | metal surface pattern (brushed, diamond-plate, corrugated, riveted, hex-mesh) |
| `-preset preset` | `steel` | metal alloy color preset (steel, aluminum, copper, brass, gunmetal, rusted-iron) |
| `-scale count` | `8` | integer tile repeat count across the texture (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear amount` | `0.25` | patina, rust, grime, and micro-scratch amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texswirl

Apply smooth bilinear UV distortion warps (swirl, bulge/pinch, ripple, or barrel lens) to a PNG image.

```sh
kiln texswirl [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `180` | peak vortex twist angle in degrees for swirl mode (-1440..1440) |
| `-cx center` | `0.5` | normalized horizontal warp center |
| `-cy center` | `0.5` | normalized vertical warp center |
| `-edge edge` | `clamp` | out-of-bounds edge sampling mode: clamp, wrap, or transparent |
| `-frequency cycles` | `6` | wave cycles across the image for ripple mode (0.5..64) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-mode mode` | `swirl` | distortion mode: swirl, bulge, ripple, or barrel |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-phase phase` |  | periodic wave phase in \[0, 1) for ripple mode |
| `-radius radius` | `0.5` | normalized effect radius for swirl and bulge modes (0.05..2) |
| `-strength intensity` | `0.5` | warp intensity for bulge/pinch, ripple, or barrel/pincushion mode (-2..2) |

## kiln texthreshold

Extract binary or soft-feathered masks, alpha cutouts, and duotone ramps from a texture.

```sh
kiln texthreshold [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | background #RRGGBB color for duotone output |
| `-bias bias` |  | offset bias in \[-0.5, 0.5\] added to local mean in adaptive mode |
| `-channel channel` | `luma` | source channel (luma, red, green, blue, alpha, saturation) |
| `-cutoff cutoff` | `0.5` | normalized threshold cutoff in \[0, 1\] for fixed mode |
| `-fg #RRGGBB` | `#FFFFFF` | foreground #RRGGBB color for duotone output |
| `-high bound` | `0.75` | upper bandpass bound in (0, 1\] for range mode |
| `-invert` |  | invert the resulting mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-low bound` | `0.25` | lower bandpass bound in \[0, 1) for range mode |
| `-method method` | `fixed` | thresholding method (fixed, otsu, range, adaptive) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-output mode` | `mask` | output mode (mask, cutout, duotone) |
| `-softness width` |  | smoothstep feather width in \[0, 0.5\] (0 for crisp binary) |
| `-window width` | `15` | local neighborhood width (odd 3..127) for adaptive mode |

## kiln texlevels

Remap PBR texture histogram levels, gamma, auto-contrast and output range.

```sh
kiln texlevels [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto` |  | compute input black and white points from histogram percentiles |
| `-auto-clip fraction` | `0.01` | tail percentile fraction clipped on each end with -auto (0..0.25) |
| `-channel channel` | `rgb` | target channel (rgb, r, g, b, a or rgba) |
| `-gamma curve` | `1` | midtone gamma curve (0.05..10; >1 brightens, \<1 darkens) |
| `-in-black [0..1]` |  | input shadow clip point in \[0..1\] |
| `-in-white [0..1]` | `1` | input highlight clip point in \[0..1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-out-black [0..1]` |  | output black point in \[0..1\] |
| `-out-white [0..1]` | `1` | output white point in \[0..1\] |

## kiln texrust

Synthesize seamless tileable procedural iron rust, peeling industrial paint, copper verdigris patina, and rain-streak corrosion PBR textures.

```sh
kiln texrust [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base #RRGGBB` |  | base metal or paint #RRGGBB hex color override (defaults to mode palette) |
| `-coverage coverage` | `0.55` | rust or corrosion coverage fraction (0.05..0.95) |
| `-drips intensity` | `0.35` | vertical downward streak bleeding intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask` |  | output grayscale corrosion/roughness mask (0=clean metal/paint, 255=heavy corrosion) |
| `-mode mode` | `iron-rust` | corrosion synthesis mode (iron-rust, peeling-paint, verdigris, rain-streaks) |
| `-o file` |  | output rust texture PNG file (required) |
| `-rust #RRGGBB` |  | primary oxide or patina #RRGGBB hex color override (defaults to mode palette) |
| `-scale frequency` | `6` | base integer periodic frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texstripes

Synthesize seamless procedural industrial hazard, chevron, racing, crosswalk, and barber-pole stripe textures.

```sh
kiln texstripes [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` |  | primary stripe #RRGGBB or \`#RRGGBBAA\` hex color override |
| `-color-b #RRGGBB` |  | background stripe #RRGGBB or \`#RRGGBBAA\` hex color override (ignored with -transparent) |
| `-duty fraction` | `0.5` | primary stripe width fraction (0.05..0.95) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stripe texture PNG file (required) |
| `-pattern pattern` | `hazard` | stripe pattern (hazard, chevron, racing, crosswalk, barber) |
| `-preset preset` | `caution` | color palette preset (caution, danger, cyber, racing-red, road) |
| `-repeat repeat` | `6` | integer tile repeat count for seamless tiling (1..64) |
| `-seed seed` | `1` | deterministic seed for -wear distress noise |
| `-transparent` |  | make the background transparent alpha for trim-sheet and road-decal overlays |
| `-wear amount` |  | painted-wear chipping and tire-scuff grime amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texcurves

Apply RGB tone curves and split-channel color grading to a texture.

```sh
kiln texcurves [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-b points` |  | blue channel control points as "x0:y0,x1:y1,..." applied on top of the master curve |
| `-g points` |  | green channel control points as "x0:y0,x1:y1,..." applied on top of the master curve |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-points points` |  | master RGB curve control points as "x0:y0,x1:y1,..." with strictly increasing x in \[0,1\] and y in \[0,1\] |
| `-preset preset` |  | tone-curve preset: custom, s-curve, filmic, faded-film, cross-process, noir, or solarize (default s-curve, or custom when points are given) |
| `-r points` |  | red channel control points as "x0:y0,x1:y1,..." applied on top of the master curve |

## kiln texscratches

Synthesize seamless tileable procedural micro-scratches, weapon gouges, brushed wear, and spiderweb impact crack PBR masks.

```sh
kiln texscratches [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output transparent-background PNG where scratch intensity drives alpha |
| `-angle degrees` |  | preferred orientation in degrees (used in directional mode) |
| `-count N` | `180` | number of scratches or crack branches N (1..5000) |
| `-curvature bend` | `0.35` | quadratic Bezier arc bend (0..2) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-invert` |  | output dark scratches on white background instead of bright scratches on black |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width width` | `1.5` | peak scratch stroke width in pixels (0.5..24) |
| `-max-len length` | `0.22` | maximum stroke length as fraction of image diagonal (0..1\] |
| `-min-len length` | `0.04` | minimum stroke length as fraction of image diagonal (0..1\] |
| `-mode mode` | `micro` | scratch synthesis mode (micro, gouges, directional, cracks) |
| `-o file` |  | output scratches texture PNG file (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-spread spread` | `15` | angular spread in degrees for directional mode (0..180) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texscales

Synthesize seamless procedural dragon/fish scales, roof shingles, and scale-mail armor PBR textures.

```sh
kiln texscales [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` |  | override scale center/highlight #RRGGBB color |
| `-color-b #RRGGBB` |  | override scale edge/shadow #RRGGBB color |
| `-cols columns` | `8` | scale columns across X (2..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output scale texture PNG file (required) |
| `-pattern pattern` | `dragon` | overlapping scale pattern (dragon, fish, shingles, armor) |
| `-preset preset` | `emerald-dragon` | material color preset (emerald-dragon, crimson-wyrm, koi-gold, slate-roof, cedar-shingle, steel-lamellar) |
| `-rows rows` | `10` | scale rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-variation jitter` | `0.2` | per-scale color and value jitter (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texcamo

Synthesize seamless tileable military and sci-fi camouflage PBR textures (woodland, digital, splinter, tiger, hex).

```sh
kiln texcamo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain noise` |  | fabric or matte paint micro-grain noise (0..0.5) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output camouflage texture PNG file (required) |
| `-palette palette` | `woodland` | 4-color camouflage palette (woodland, desert, arctic, urban, naval, cyber) |
| `-pattern pattern` | `woodland` | camouflage pattern (woodland, digital, splinter, tiger, hex) |
| `-scale frequency` | `4` | integer periodic base frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness crispness` | `1` | edge crispness from soft spray (0) to hard paint (1) (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texcircuit

Synthesize seamless procedural sci-fi PCB circuit board, 45-degree trace, via pad, and microchip textures.

```sh
kiln texcircuit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` |  | board solder-mask #RRGGBB hex color override |
| `-chips blocks` | `4` | number of IC microchip blocks with perimeter pins (0..32) |
| `-density density` | `0.7` | trace population density (0.1..1) |
| `-glow radius` |  | outer emissive glow radius in pixels around traces and vias (0..12) |
| `-grid cells` | `24` | toroidal routing grid cells per axis (8..128) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height and emissive mask (bright features on black) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output circuit texture PNG file (required) |
| `-pad #RRGGBB` |  | solder via pad #RRGGBB hex color override |
| `-preset preset` | `pcb-green` | circuit palette preset (pcb-green, cyber-cyan, crimson-core, gold-wafer, blueprint) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-trace #RRGGBB` |  | copper or neon trace #RRGGBB hex color override |
| `-trace-width pixels` | `2.5` | trace line width in pixels (0.8..16) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texdots

Synthesize seamless procedural dot, perforation, raised grip stud, concentric ring, and scatter textures.

```sh
kiln texdots [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#1E293B` | background #RRGGBB or \`#RRGGBBAA\` hex color (ignored with -transparent) |
| `-cols columns` | `12` | dot grid columns across the tile (2..128) |
| `-dot-color #RRGGBB` | `#F8FAFC` | dot foreground #RRGGBB or \`#RRGGBBAA\` hex color |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output a grayscale height/bump map (raised dots bright, background dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output texture PNG file (required) |
| `-pattern pattern` | `hex-dots` | dot pattern (hex-dots, grid-dots, rings, studs, scatter) |
| `-radius radius` | `0.32` | dot radius as a fraction of cell pitch (0.05..0.48) |
| `-rows rows` | `12` | dot grid rows across the tile (2..128; odd counts round up to even for hex-stagger) |
| `-seed seed` | `1` | deterministic RNG seed for scatter positions and subtle dot-size variation |
| `-softness softness` | `0.04` | anti-alias edge softness fraction (0..0.5) |
| `-transparent` |  | render on a transparent alpha background for UI and decal overlays |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texknurl

Synthesize seamless procedural diamond knurling, carbon-fiber weave, stippling, speaker grille, and rubber tread PBR textures.

```sh
kiln texknurl [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | relief depth and cavity shadow contrast (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output knurl texture PNG file (required) |
| `-pattern pattern` | `diamond` | knurl/grip surface pattern (diamond, carbon, stipple, grille, tread) |
| `-preset preset` | `gunmetal` | material color preset (gunmetal, carbon-black, polymer-fde, anodized-red, brass-machined, rubber-matte) |
| `-scale count` | `16` | integer tile repeat count across the texture (2..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texice

Synthesize seamless tileable procedural glacial ice, window frost crystals, frozen lake cracks, and sastrugi snow crust PBR/height textures.

```sh
kiln texice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks density` | `0.55` | fracture and fissure density (0..1) |
| `-depth-color #RRGGBB` |  | deep ice or water #RRGGBB hex color override (defaults to mode palette) |
| `-frost intensity` | `0.4` | surface frost and snow dusting intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/roughness map instead of albedo RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `glacier` | ice synthesis mode (glacier, frost, frozen-lake, snow-crust) |
| `-o file` |  | output ice texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-surface-color #RRGGBB` |  | bright frost or fracture #RRGGBB hex color override (defaults to mode palette) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texlava

Synthesize seamless tileable volcanic magma, cracked basalt crust, and emissive molten fissure textures.

```sh
kiln texlava [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crust thickness` | `0.5` | cooled dark basalt crust thickness (0.05..0.95) |
| `-emissive` |  | output pure emissive map (black cooled crust, vivid glowing magma veins) |
| `-heat intensity` | `0.55` | molten glow fraction and blackbody temperature intensity (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale heightmap (raised basalt plates, recessed molten fissures) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cracked` | lava synthesis mode (cracked, flowing, embers, plasma) |
| `-o file` |  | output lava texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-warp turbulence` | `1.2` | organic domain-warp turbulence distorting crust plates (0..6) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texbark

Synthesize seamless procedural tree bark furrows, birch lenticels, pine plates, and mossy trunk PBR textures.

```sh
kiln texbark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | furrow and fissure depth contrast (0.1..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss moss` |  | organic forest moss and lichen coverage in crevices (0..1) |
| `-o file` |  | output tree bark texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic base frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-species species` | `oak` | tree bark species (oak, birch, pine, redwood, charred) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texcobble

Synthesize seamless procedural cobblestone, flagstone, street sett, and medieval ashlar stone textures.

```sh
kiln texcobble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map with domed stones bright and mortar joints dark |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mortar width` | `0.12` | mortar joint width (0.02..0.4) |
| `-moss amount` |  | moss growth amount in mortar joints (0..1; preset mossy-ruin defaults to 0.55) |
| `-o file` |  | output cobblestone texture PNG file (required) |
| `-pattern pattern` | `cobble` | stone paving pattern (cobble, flagstone, sett, ashlar) |
| `-preset preset` | `granite` | stone color preset (granite, sandstone, mossy-ruin, basalt-wet, dungeon-slate, roman-travertine) |
| `-scale count` | `6` | periodic stone count across tile (2..32) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texgrass

Synthesize seamless tileable procedural meadow grass blades, forest moss, autumn fallen leaves, and mowed turf lawn PBR/height textures.

```sh
kiln texgrass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | blade, leaf, or clump coverage density (0.1..1) |
| `-flowers density` |  | scattered wildflower or clover accent density (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (bright raised tips/leaves/tufts, dark soil gaps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `meadow` | ground foliage synthesis mode (meadow, moss, autumn, turf) |
| `-o file` |  | output grass texture PNG file (required) |
| `-preset preset` | `spring` | foliage color palette preset (spring, dry-savanna, forest-deep, autumn-gold, alien-teal) |
| `-scale frequency` | `8` | base integer periodic frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texsand

Synthesize seamless tileable procedural desert sand ripples, wet beach sand, cracked dry mudflats, and riverbed gravel PBR/height textures.

```sh
kiln texsand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain amplitude` | `0.25` | fine mineral sand grain micro-noise amplitude (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (ripple crests and pebbles bright, troughs and cracks dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ripples` | terrain synthesis mode (ripples, beach, cracked-mud, gravel) |
| `-o file` |  | output sand texture PNG file (required) |
| `-preset preset` | `sahara` | mineral color preset (sahara, red-mars, white-coral, black-volcanic, dry-clay, river-pebble) |
| `-scale frequency` | `8` | integer periodic ripple or plate frequency for seamless tiling (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-warp distortion` | `0.6` | wind-drift domain-warp distortion (0..4) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texconcrete

Synthesize seamless procedural brutalist formwork concrete, cracked asphalt, sidewalk slabs, and exposed aggregate PBR textures.

```sh
kiln texconcrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks intensity` | `0.2` | surface hairline crack and spalling intensity (0..1) |
| `-grime dirt` | `0.3` | water-stain, efflorescence, and surface mottling dirt (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map with dark pores, tie-rod holes, joints, and cracks |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `formwork` | concrete surface mode (formwork, asphalt, sidewalk, aggregate) |
| `-o file` |  | output concrete texture PNG file (required) |
| `-preset preset` | `raw-gray` | material color preset (raw-gray, weathered-bunker, wet-asphalt, warm-limestone, painted-industrial) |
| `-scale frequency` | `4` | periodic panel/cell frequency (1..32) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texwater

Synthesize seamless tileable water surface textures, wave heightmaps, and tangent-space normal maps.

```sh
kiln texwater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-choppiness sharpness` | `0.6` | wave crest steepness and ridge sharpness (0..1) |
| `-deep-color #RRGGBB` |  | optional deep water #RRGGBB hex override |
| `-foam coverage` | `0.25` | whitecap and stylized foam coverage (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale wave heightfield instead of shaded albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ocean` | water surface synthesis mode (ocean, pond, toon, rapids) |
| `-normal-map` |  | output tangent-space RGB normal map derived from the periodic wave heightfield |
| `-o file` |  | output water texture PNG file (required) |
| `-phase phase` |  | periodic animation phase in \[0, 1) where 0 and 1 match identically |
| `-scale frequency` | `6` | periodic integer wave frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-shallow-color #RRGGBB` |  | optional shallow water #RRGGBB hex override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texleather

Synthesize seamless procedural pebbled full-grain leather, crocodile hide, stitched saddle leather, and suede PBR textures.

```sh
kiln texleather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pebbled` | leather surface mode (pebbled, crocodile, stitched, suede) |
| `-o file` |  | output leather texture PNG file (required) |
| `-preset preset` | `saddle-brown` | color palette preset (saddle-brown, obsidian-black, oxblood-red, tan-vintage, emerald-hide, ivory-parchment) |
| `-scale scale` | `12` | periodic cell or panel repeat scale across the tile (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear wear` | `0.25` | distress creases, scuff lightening, and patina wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texplaster

Synthesize seamless tileable procedural Venetian stucco, rough adobe plaster, painted drywall, and peeling antique wallpaper PBR/height textures.

```sh
kiln texplaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage intensity` | `0.2` | hairline cracks, water-stain mottling, and peeling intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (trowel ridges bright, pits/cracks/peeled-undercoat dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `stucco` | plaster synthesis mode (stucco, adobe, drywall, peeling) |
| `-o file` |  | output plaster texture PNG file (required) |
| `-preset preset` | `warm-cream` | architectural plaster palette preset (warm-cream, terracotta-adobe, sage-stucco, aged-ochre, haunted-teal, gallery-white) |
| `-roughness amplitude` | `0.4` | surface troweling and grit bump amplitude (0..1) |
| `-scale frequency` | `4` | base integer periodic frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texsnow

Synthesize seamless tileable procedural fresh powder snow, wind-swept alpine drifts, packed trail footprints, and road slush PBR or height textures.

```sh
kiln texsnow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth contrast` | `0.5` | shadow and height relief contrast (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (drift crests bright, shadow troughs and footprints dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `powder` | snow surface synthesis mode (powder, drifts, packed, slush) |
| `-o file` |  | output snow texture PNG file (required) |
| `-preset preset` | `alpine-blue` | snow lighting and color preset (alpine-blue, sunset-pink, overcast-gray, arctic-teal, urban-slush) |
| `-scale frequency` | `6` | integer periodic drift frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sparkle density` | `0.3` | crystalline ice-glint sparkle density (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln textile

Synthesize seamless procedural architectural ceramic subway, square, hex, checkerboard, and Moroccan zellige tile PBR textures.

```sh
kiln textile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.08` | beveled tile edge profile width (0..0.3) |
| `-cols columns` | `6` | tile columns across X (2..64) |
| `-grout fraction` | `0.06` | grout line width fraction (0.01..0.25) |
| `-grout-color #RRGGBB` |  | optional grout #RRGGBB hex color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output ceramic tile texture PNG file (required) |
| `-pattern pattern` | `subway` | tile layout pattern (subway, square, hex, checker, moroccan) |
| `-preset preset` | `white-subway` | ceramic tile color preset (white-subway, pool-aqua, terracotta, diner-bw, emerald-zellige, slate-modern) |
| `-rows rows` | `12` | tile rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-tile-color #RRGGBB` |  | optional primary tile #RRGGBB hex color override |
| `-variation amount` | `0.12` | per-tile glaze shade jitter and surface micro-glaze amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texsky

Synthesize seamless 360-degree equirectangular skybox dome textures with Rayleigh/Mie scattering, sun, clouds, stars, and aurora.

```sh
kiln texsky [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clouds fraction` | `0.35` | upper-hemisphere cloud cover fraction (0..1) |
| `-ground #RRGGBB` |  | lower-hemisphere ground bounce #RRGGBB hex color (defaults to preset) |
| `-height height` | `512` | output skybox height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output equirectangular skybox PNG file (required) |
| `-preset preset` | `day` | sky dome preset (day, sunset, night, aurora, overcast, alien) |
| `-seed seed` | `1` | deterministic integer seed |
| `-stars density` | `-1` | starfield density (0..1, or -1 for preset default) |
| `-sun-azimuth degrees` | `180` | sun compass heading degrees (0..360) |
| `-sun-elevation degrees` |  | sun elevation degrees (-30..90; defaults per preset) |
| `-turbidity turbidity` | `2.5` | atmospheric Mie haze turbidity (1..10) |
| `-width width` | `1024` | output skybox width in pixels (32..4096) |

## kiln texdecal

Synthesize alpha-transparent procedural game decals (scorch marks, bullet holes, splatters, puddles, and cracked glass).

```sh
kiln texdecal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional #RRGGBB hex color override (defaults per decal type) |
| `-detail int` | `14` | count of radiating rays, crack arms, or satellite droplets (3..64) |
| `-height height` | `512` | output decal height in pixels (32..4096) |
| `-intensity intensity` | `0.9` | peak decal opacity intensity (0.1..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output alpha-transparent decal PNG file (required) |
| `-radius radius` | `0.72` | normalized outer decal radius (0.15..0.92) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `scorch` | game decal type (scorch, bullet-hole, splatter, puddle, glass-crack) |
| `-width width` | `512` | output decal width in pixels (32..4096) |

## kiln texrune

Synthesize procedural arcane magic circle, eldritch sigil, sci-fi holo-ring, and alchemy floor rune decals.

```sh
kiln texrune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | background #RRGGBB hex color used when -transparent=false |
| `-color #RRGGBB` | `#38BDF8` | emissive rune #RRGGBB hex color (hot white core with tinted glow) |
| `-glow radius` | `6` | soft outer emissive glow halo radius in pixels (0..24) |
| `-height height` | `512` | output decal height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width thickness` | `3` | primary stroke thickness in pixels (1..16) |
| `-o file` |  | output rune decal PNG file (required) |
| `-points order` | `6` | inscribed star/polygon symmetry order (3..12) |
| `-seed seed` | `1` | deterministic RNG seed for procedural rune glyphs and arc gaps |
| `-style style` | `arcane` | rune decal style (arcane, eldritch, holo, alchemy) |
| `-transparent` | `true` | transparent alpha background for floor decals (false renders opaque background for additive blending) |
| `-width width` | `512` | output decal width in pixels (64..4096) |

## kiln texfoliage

Synthesize procedural RGBA alpha-cutout foliage cards for branches, ferns, grass tufts, palms, and ivy.

```sh
kiln texfoliage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output opaque grayscale opacity cutout mask (R=G=B=alpha, A=255) |
| `-density N` | `18` | number of leaves, blades, or leaflet pairs N (4..128) |
| `-height height` | `512` | output foliage card height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output foliage card PNG file (required) |
| `-season palette` | `summer` | seasonal color palette (summer, spring, autumn, winter, alien) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `branch` | foliage card type (branch, fern, grass-tuft, palm, ivy) |
| `-width width` | `512` | output foliage card width in pixels (64..4096) |

## kiln texfire

Synthesize procedural flame tongue, fireball, plasma thruster, and cel-shaded wisp VFX sprites.

```sh
kiln texfire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write density to alpha channel (false outputs additive RGB on opaque black) |
| `-height height` | `256` | output sprite height in pixels (32..4096) |
| `-intensity multiplier` | `1` | brightness and core temperature multiplier (0.2..3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `flame` | fire VFX sprite mode (flame, fireball, thruster, wisp) |
| `-o file` |  | output fire VFX sprite PNG file (required) |
| `-palette palette` | `fire` | temperature color palette (fire, plasma, fel, soul) |
| `-phase phase` |  | periodic rising turbulence phase in \[0, 1) for seamless looping flipbooks |
| `-seed seed` | `1` | deterministic RNG seed for turbulence synthesis |
| `-turbulence distortion` | `0.6` | turbulent upward fBm curl distortion (0..2) |
| `-width width` | `256` | output sprite width in pixels (32..4096) |

## kiln texcarpet

Synthesize seamless procedural hotel corridor carpet, Persian rug, tatami mat, plush shag, and ceremonial runner PBR textures.

```sh
kiln texcarpet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale pile/weave heightmap instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output carpet texture PNG file (required) |
| `-pattern pattern` | `hotel` | carpet or mat pattern (hotel, persian, tatami, shag, runner) |
| `-pile amplitude` | `0.35` | tufted yarn and pile micro-texture amplitude (0..1) |
| `-preset preset` | `crimson-gold` | color palette preset (crimson-gold, overlook-orange, royal-navy, tatami-straw, emerald-velvet, charcoal-office) |
| `-scale count` | `4` | integer motif repeat count across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear wear` | `0.1` | traffic-path fading and pile compression wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texlightning

Synthesize procedural lightning bolt, forked electric arc, Tesla orb, and storm web VFX sprites.

```sh
kiln texlightning [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write intensity to alpha channel (false outputs additive RGB on opaque black) |
| `-bolts bolts` | `2` | number of main discharge bolts (1..16) |
| `-branches branches` | `6` | number of forked secondary branches (0..48) |
| `-color #RRGGBB` | `#38BDF8` | corona glow #RRGGBB hex color |
| `-glow radius` | `14` | exponential outer corona glow radius in pixels (1..64) |
| `-height height` | `512` | output sprite height in pixels (64..4096) |
| `-jaggedness amplitude` | `0.35` | midpoint-displacement zigzag amplitude (0.05..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bolt` | lightning VFX mode (bolt, arc, orb, web) |
| `-o file` |  | output lightning VFX sprite PNG file (required) |
| `-seed seed` | `1` | deterministic RNG seed for arc displacement |
| `-thickness width` | `2.5` | core white filament width in pixels (0.8..16) |
| `-width width` | `512` | output sprite width in pixels (64..4096) |

## kiln texsmoke

Synthesize volumetric smoke puff, exhaust plume, dust cloud, and explosion VFX sprites.

```sh
kiln texsmoke [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | peak smoke opacity density (0.1..1) |
| `-height height` | `256` | output sprite height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light #RRGGBB` | `#E2E8F0` | lit highlight smoke tint #RRGGBB hex color |
| `-mode mode` | `puff` | volumetric smoke mode (puff, plume, dust, explosion) |
| `-o file` |  | output volumetric smoke sprite PNG file (required) |
| `-phase phase` |  | periodic swirling turbulence phase in \[0, 1) (0.0 and 1.0 match bit-for-bit) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-shadow #RRGGBB` | `#334155` | shadowed underside smoke tint #RRGGBB hex color |
| `-softness softness` | `0.4` | outer edge feather softness (0.05..1) |
| `-turbulence turbulence` | `0.6` | curl/fBm billow turbulence distortion (0..2) |
| `-width width` | `256` | output sprite width in pixels (32..4096) |

## kiln texstone

Synthesize seamless procedural cliff rock, sedimentary canyon wall, columnar basalt, and limestone cave PBR textures.

```sh
kiln texstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cliff` | geological rock mode (cliff, canyon, basalt, cave) |
| `-moss coverage` |  | upper-ledge moss and lichen coverage (0..1; mossy-cliff defaults to 0.45 when unset) |
| `-o file` |  | output stone texture PNG file (required) |
| `-preset preset` | `alpine-granite` | natural stone color preset (alpine-granite, red-canyon, obsidian-basalt, mossy-cliff, limestone-cave, desert-ochre) |
| `-scale frequency` | `6` | integer periodic rock/stratum frequency (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness sharpness` | `0.65` | rock facet and fracture ridge sharpness (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texslime

Synthesize seamless tileable toxic acid slime, bubbling swamp ooze, alien bio-membrane, and ectoplasm textures.

```sh
kiln texslime [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bubbles density` | `0.6` | bubble and blister density and dome prominence (0..1) |
| `-emissive` |  | output pure glowing neon-core emissive mask on black |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale heightmap (domed bubbles and veins bright, troughs dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bubbles` | slime synthesis mode (bubbles, veins, swamp, ectoplasm) |
| `-o file` |  | output slime texture PNG file (required) |
| `-phase phase` |  | periodic bubbling and pulsing animation phase in \[0, 1) (0.0 and 1.0 match bit-for-bit) |
| `-preset preset` | `toxic-green` | color palette preset (toxic-green, alien-purple, swamp-murk, ecto-cyan, amber-ichor) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texroof

Synthesize seamless procedural terracotta, slate, thatch, and standing-seam metal roof PBR textures.

```sh
kiln texroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `8` | tile or panel columns across X (2..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `terracotta` | roofing geometry mode (terracotta, slate, thatch, standing-seam) |
| `-moss coverage` |  | mossy lichen seam coverage (0..1) |
| `-o file` |  | output roof texture PNG file (required) |
| `-preset preset` | `tuscan-clay` | material color preset (tuscan-clay, english-slate, cottage-thatch, copper-patina, charcoal-zinc, japanese-kawara) |
| `-rows rows` | `8` | tile or eaves rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear wear` | `0.2` | per-tile tonal aging, soot, and edge chipping wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texgem

Synthesize seamless tileable procedural faceted crystal gem, geode quartz cluster, iridescent opal, and glowing mana crystal PBR/height textures.

```sh
kiln texgem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-edge-glow accent` | `0.35` | bright crystal ridge and bevel edge accent (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of albedo RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `faceted` | crystal synthesis mode (faceted, geode, opal, mana) |
| `-o file` |  | output crystal gem texture PNG file (required) |
| `-preset preset` | `amethyst` | gemstone palette preset (amethyst, ruby, emerald, sapphire, citrine, obsidian-prism) |
| `-scale frequency` | `8` | integer periodic crystal facet frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sparkle intensity` | `0.4` | specular facet highlight glint intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texpaper

Synthesize seamless tileable procedural aged parchment, corrugated cardboard, crumpled paper, Japanese washi, and vintage ledger PBR/height textures.

```sh
kiln texpaper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aging intensity` | `0.35` | foxing spots, stain blotches, and yellowing wear intensity (0..1) |
| `-fibers density` | `0.3` | visible paper fiber strand density (0..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/bump map (creases, flutes, and fibers crisp and measurable) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `parchment` | paper synthesis mode (parchment, cardboard, crumpled, washi, ledger) |
| `-o file` |  | output paper texture PNG file (required) |
| `-preset preset` | `antique` | paper color preset (antique, kraft-brown, ivory-vellum, charred-scroll, blueprint-paper, rice-white) |
| `-scale frequency` | `6` | integer periodic crease, flute, or fiber frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texpanel

Synthesize seamless procedural sci-fi hull plating, greeble bulkhead, and trim-sheet armor PBR, height, and emissive textures.

```sh
kiln texpanel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.06` | seam groove and panel bevel width (0.01..0.2) |
| `-emissive` |  | output pure glowing LED emissive mask on black |
| `-grid count` | `4` | base periodic tile subdivision count (2..16) |
| `-height height` | `512` | output texture height in pixels (64..4096) |
| `-heightmap` |  | output grayscale height/bump map (raised beveled plates and bolts bright, seams and vents dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include small emissive status LED strips and indicator dots on selected panels |
| `-mode mode` | `hull` | panel synthesis mode (hull, bulkhead, greeble, trim) |
| `-o file` |  | output panel texture PNG file (required) |
| `-preset preset` | `titanium` | sci-fi armor color preset (titanium, orbital-white, military-olive, cyber-dark, rust-freighter) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear amount` | `0.2` | edge scuffing and seam grime amount (0..1) |
| `-width width` | `512` | output texture width in pixels (64..4096) |

## kiln texglass

Synthesize seamless tileable raindrop-streaked window glass, frosted privacy glass, fluted reeded glass, and shattered tempered glass PBR/normal/height textures.

```sh
kiln texglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.6` | droplet, frost, or crack density (0.1..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/roughness map instead of tinted glass albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `raindrops` | glass synthesis mode (raindrops, frosted, fluted, shattered) |
| `-normal-map` |  | output tangent-space RGB refraction normal map instead of tinted glass albedo |
| `-o file` |  | output glass texture PNG file (required) |
| `-phase phase` |  | periodic downward rain-scroll phase in \[0, 1) where 0 and 1 match identically |
| `-scale frequency` | `12` | integer periodic droplet, flute, or cell frequency (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-tint #RRGGBB` | `#BAE6FD` | glass #RRGGBB hex tint color |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texskin

Synthesize seamless procedural character skin pores, reptilian hide, undead decay, and alien chitin PBR textures.

```sh
kiln texskin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blemishes blemishes` | `0.25` | freckles, mottling, and vein/scar pigmentation blemishes (0..1) |
| `-depth depth` | `0.5` | pore and crease bump relief depth (0.05..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale micro-pore/bump heightmap instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pores` | skin surface mode (pores, reptile, undead, chitin) |
| `-o file` |  | output skin texture PNG file (required) |
| `-preset preset` | `warm-fair` | color palette preset (warm-fair, olive-tan, deep-umber, orc-green, undead-ash, alien-crimson) |
| `-scale scale` | `16` | periodic pore or scale repeat scale across the tile (4..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texfur

Synthesize seamless tileable procedural animal fur strands, wolf/bear pelts, tiger stripes, leopard rosettes, and curly sheep wool PBR/height textures.

```sh
kiln texfur [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | fur strand thickness and layering density (0.1..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale fur-strand height/bump map (overlapping hair tips bright, undercoat dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pelt` | fur or wool synthesis mode (pelt, tiger, leopard, wool) |
| `-o file` |  | output fur texture PNG file (required) |
| `-preset preset` | `timber-wolf` | coat color palette preset (timber-wolf, grizzly-brown, arctic-white, bengal-orange, savanna-gold, cream-wool) |
| `-scale frequency` | `8` | integer periodic clump/pattern frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wave waviness` | `0.35` | natural strand curl and waviness (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texneon

Synthesize procedural cyberpunk neon tube signboard, synthwave sunset/grid, glowing arrow, equalizer bar, and emblem emissive textures.

```sh
kiln texneon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow radius` | `18` | outer neon bloom spread radius in pixels (2..64) |
| `-height height` | `512` | output texture height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `frame` | neon sign mode (frame, arrow, synthwave, bars, emblem) |
| `-o file` |  | output neon texture PNG file (required) |
| `-palette palette` | `cyber-pink` | dual-color neon palette (cyber-pink, outrun, toxic-lime, amber-noir, ice-blue) |
| `-primary #RRGGBB` |  | optional primary neon #RRGGBB hex color override |
| `-scanlines strength` |  | holographic scanline modulation strength (0..1) |
| `-secondary #RRGGBB` |  | optional secondary neon #RRGGBB hex color override |
| `-seed seed` | `1` | deterministic integer seed for tube flicker and segment accents |
| `-transparent` |  | render on a transparent alpha background for overlay decals |
| `-tube-width pixels` | `4` | neon glass tube core width in pixels (1..24) |
| `-width width` | `512` | output texture width in pixels (64..4096) |

## kiln texgold

Synthesize seamless procedural hammered gold, ornate filigree, coin hoard, and Damascus forged steel PBR and heightmap textures.

```sh
kiln texgold [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale relief heightmap instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `hammered` | precious-metal synthesis mode (hammered, filigree, coins, damascus) |
| `-o file` |  | output gold texture PNG file (required) |
| `-preset preset` | `royal-gold` | metal alloy color preset (royal-gold, antique-bronze, rose-gold, sterling-silver, damascus-steel, eldorado-jade) |
| `-scale scale` | `8` | integer periodic motif scale across the texture (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-tarnish amount` | `0.2` | antique oxidation and recess tarnish amount (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texmud

Synthesize seamless tileable wet swamp mud, tire-rut dirt road, forest humus soil, and rain-puddled clay PBR albedo, height, and roughness textures.

```sh
kiln texmud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/bump map (puddle basins flat-dark, mud ridges bright) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `wet-mud` | mud terrain synthesis mode (wet-mud, tire-ruts, forest-soil, red-clay) |
| `-o file` |  | output mud texture PNG file (required) |
| `-pebbles density` | `0.25` | embedded stone and grit density (0..1) |
| `-preset preset` | `peat-brown` | soil color preset (peat-brown, trench-dark, red-laterite, marsh-olive, pale-silt) |
| `-roughness-map` |  | output grayscale PBR roughness map (water puddles smooth/dark, dry soil rough/bright) |
| `-scale frequency` | `6` | integer periodic lump or rut frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wetness level` | `0.45` | water puddle flood level (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texnormalblend

Blend base and detail tangent-space normal maps (RNM, Whiteout, UDN, Linear).

```sh
kiln texnormalblend [flags] <base.png> <detail.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-strength strength` | `1` | base normal XY slope strength (0..4) |
| `-detail-strength strength` | `1` | detail normal XY slope strength (0..4) |
| `-detail-tile tiling` | `1` | detail UV tiling factor (>0) |
| `-flip-base-y` |  | invert base normal green channel (OpenGL \<-> DirectX) |
| `-flip-detail-y` |  | invert detail normal green channel (OpenGL \<-> DirectX) |
| `-flip-out-y` |  | invert output normal green channel (OpenGL \<-> DirectX) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask file` |  | optional grayscale mask PNG file (0=base only, 1=full detail) |
| `-method method` | `rnm` | blend method (rnm, whiteout, udn or linear) |
| `-o file` |  | output normal map PNG file (required) |

## kiln texormpack

Pack or unpack PBR channel maps in glTF/Unreal ORM, MRA or Unity Mask layouts.

```sh
kiln texormpack [flags] [packed.png]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao file` |  | ambient occlusion input PNG/JPEG file (for -mode pack) |
| `-ao-val [0..1]` | `1` | constant AO value in \[0..1\] when -ao is omitted |
| `-height file` |  | height, detail or alpha input PNG/JPEG file (for -mode pack) |
| `-height-px height` |  | explicit output height in pixels for -mode pack (0 = largest input or 256) |
| `-height-val [0..1]` | `1` | constant height/alpha value in \[0..1\] when -height is omitted |
| `-invert-roughness` |  | invert roughness \<-> smoothness on the fly |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `orm` | channel layout (orm, mra or unity-mask) |
| `-metallic file` |  | metallic input PNG/JPEG file (for -mode pack) |
| `-metallic-val [0..1]` |  | constant metallic value in \[0..1\] when -metallic is omitted |
| `-mode mode` | `pack` | operation mode (pack or unpack) |
| `-o file` |  | output packed PNG file (required for -mode pack) |
| `-out-dir directory` |  | output directory for unpacked grayscale PNGs (required for -mode unpack) |
| `-roughness file` |  | roughness input PNG/JPEG file (for -mode pack) |
| `-roughness-val [0..1]` | `0.5` | constant roughness value in \[0..1\] when -roughness is omitted |
| `-width width` |  | explicit output width in pixels for -mode pack (0 = largest input or 256) |

## kiln texheight2normal

Convert a grayscale heightmap into a tangent-space normal map.

```sh
kiln texheight2normal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur sigma` |  | optional Gaussian pre-smoothing sigma in pixels (>= 0) |
| `-channel channel` | `luma` | height source channel: luma, r, g, b, or a |
| `-filter filter` | `sobel` | gradient filter: sobel, scharr, prewitt, or central |
| `-flip-y` |  | flip green channel from OpenGL (+Y up) to DirectX (-Y down) |
| `-in file` |  | input heightmap file (PNG or JPEG, required) |
| `-invert` |  | invert height values before differentiating |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG normal map file (required) |
| `-strength multiplier` | `2` | slope multiplier before normalization (> 0) |
| `-wrap` | `true` | wrap border sampling seamlessly for tileable heightmaps (clamp when false) |

## kiln texslice

Slice a sprite sheet or flipbook grid into numbered PNG frames.

```sh
kiln texslice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `4` | grid columns (>=1) |
| `-in file` |  | input sprite sheet image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin pixels` |  | outer margin in pixels on all four sides (>=0) |
| `-max-frames frames` |  | maximum frames to write (0 = all cols\*rows cells) |
| `-order order` | `row-major` | grid traversal order: row-major or col-major |
| `-out-dir directory` |  | output directory for numbered PNG frames (required) |
| `-prefix prefix` | `frame_` | output filename prefix (\<prefix>000.png, ...) |
| `-rows rows` | `4` | grid rows (>=1) |
| `-skip-empty` |  | skip frames where every pixel has alpha == 0 |
| `-spacing pixels` |  | gap in pixels between adjacent cells (>=0) |
| `-trim` |  | trim transparent border (alpha == 0) per frame |

## kiln texchannel

Swizzle, invert, extract luminance from, or remap RGBA texture channels with expressions and constants.

```sh
kiln texchannel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a expr` |  | output A channel expr (default "a") |
| `-b expr` |  | output B channel expr (default "b") |
| `-g expr` |  | output G channel expr (default "g") |
| `-in file` |  | input PNG or JPEG file (required) |
| `-invert channels` |  | output channels from r,g,b,a to invert after mapping (e.g. g, rgb, rgba) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-r expr` |  | output R channel expr (default "r": r, g, b, a, luma, avg, min, max, constant in \[0,1\], or 1-/! prefix) |
| `-swizzle swizzle` |  | 4-character channel swizzle from r,g,b,a,0,1 (e.g. bgra, rrr1, grb1) overriding unset -r/-g/-b/-a |

## kiln texnormal2height

Reconstruct a grayscale height or displacement map from a tangent-space normal map via multi-scale Poisson integration.

```sh
kiln texnormal2height [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-y` |  | invert normal green channel for DirectX (-Y) normal maps |
| `-in file` |  | input tangent-space normal map PNG or JPEG file (required) |
| `-invert` |  | invert final grayscale heightmap |
| `-iterations iterations` | `64` | Gauss-Seidel relaxation iterations per pyramid level (1..1024) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize` | `true` | stretch reconstructed height to \[0, 1\] (false centers around 0.5 scaled by -scale) |
| `-out file` |  | output grayscale heightmap PNG or JPEG file (required) |
| `-scale multiplier` | `1` | height scale multiplier (>0) before clamping to \[0, 1\] |
| `-wrap` | `true` | use seamless toroidal boundary conditions |

## kiln texpad

Dilate UV island border colors into empty texture gutters with iterative dilation or Voronoi bleed.

```sh
kiln texpad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold threshold` |  | alpha threshold in \[0..254\]: pixels with alpha > threshold are UV island foreground |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `dilate` | padding mode: dilate (iterative 8-neighbor RGB average) or voronoi (nearest valid pixel) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-pixels pixels` | `16` | dilation margin in pixels (>=0; 0 fills the entire empty gutter) |
| `-preserve-alpha` |  | keep original gutter alpha while writing bled RGB (false sets padded pixels to A=255) |
| `-wrap` |  | wrap padding toroidally across opposite image borders |

## kiln texcurvature

Derive convex edge-wear and concave cavity curvature masks from a tangent-space normal map.

```sh
kiln texcurvature [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur radius` |  | optional Gaussian post-smoothing radius in pixels (>=0) |
| `-flip-y` |  | flip normal map green channel for DirectX (-Y) normal maps |
| `-in file` |  | input tangent-space normal map file (required) |
| `-invert` |  | invert output mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `both` | curvature output mode: both (0.5 flat), convex (edge wear), or concave (cavity) |
| `-multi-scale` |  | combine dyadic sample scales (1, 2, 4, ...) up to -radius |
| `-out file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `1` | sample step radius in pixels (1..16) |
| `-strength strength` | `1` | curvature contrast strength multiplier (>0) |
| `-wrap` | `true` | enable seamless toroidal border sampling |

## kiln texseamless

Convert a texture into a seamlessly tileable game texture using half-offset cross-blend, mirror symmetry, or border feathering.

```sh
kiln texseamless [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-double-size` |  | output a 2W x 2H 4-quadrant mirror tile when -mode mirror is selected |
| `-feather fraction` | `0.25` | blend or border feather width as a fraction of texture size in (0, 0.5\] |
| `-high-pass float` |  | low-frequency lighting equalization (>= 0; 0 disables, 0..1 sets blend strength with auto radius, >1 sets blur radius in pixels) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `blend` | tiling synthesis mode: blend (half-offset cosine cross-blend), mirror (2x2 mirror fold), or edge (border feather) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-sharpness sharpness` | `1` | mask transition curve sharpness (> 0) |

## kiln texsynth

Grow textures from a sample: quilt a seamless tile of any size with aligned companion maps, or write histogram-preserving stochastic tiling data and shaders.

```sh
kiln texsynth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bits depth` | `16` | stochastic: depth of the T and LUT PNGs, 8 or 16 |
| `-companion name=file` |  | companion map name=file the size of -in (normal, roughness, height...), repeatable: quilt cuts it along the same patches and seams, stochastic Gaussianizes it as linear data for the same grid |
| `-decorrelate` | `true` | stochastic: Gaussianize along each map's principal colour axes rather than R, G and B |
| `-height pixels` |  | quilt: tile height in pixels (0: twice the sample's) |
| `-in file` |  | sample or base colour image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lut-width texels` | `256` | stochastic: inverse histogram LUT width in texels (16..4096) |
| `-mode mode` | `quilt` | synthesis mode: quilt (image quilting into a tile that wraps on both axes) or stochastic (Gaussianized texture, inverse histogram LUT, stochastic.json and shaders for histogram-preserving stochastic tiling of a tileable texture) |
| `-out file` |  | quilt: output PNG file; each companion is written beside it as \<name>\_\<companion>.png (required) |
| `-out-dir directory` |  | stochastic: output directory for \<map>\_gauss.png, \<map>\_lut.png, stochastic.json and shaders/ (required) |
| `-overlap pixels` |  | quilt: overlap between patches in pixels, at most a third of -patch (0: a sixth of -patch, at least 2) |
| `-patch pixels` |  | quilt: patch size in pixels, at most the sample's shorter side (0: a quarter of it, 8 to 64) |
| `-preview file` |  | PNG file showing the result over 2x2 repetitions: the quilted tile repeated, or the stochastic tiling drawn by the shaders' Go reference |
| `-search positions` | `4096` | quilt: most source positions compared per patch, spread over a coarser grid of the sample when it has more |
| `-seed seed` | `1` | quilt: random seed; the same seed and inputs give the same bytes |
| `-shader targets` | `glsl` | stochastic: comma-separated runtime shader targets to write into \<-out-dir>/shaders, or none: glsl (GLSL functions), unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader) |
| `-srgb` | `true` | stochastic: -in is sRGB-encoded colour, which the engine shaders decode to linear; companions are always linear data |
| `-tolerance fraction` | `0.1` | quilt: pick among the source positions whose overlap error is within this fraction of the best (>= 0) |
| `-width pixels` |  | quilt: tile width in pixels (0: twice the sample's) |

## kiln texmip

Generate mipmap chains, preview strips and block-compressed KTX2 or DDS textures with sRGB-linear filtering, normal renormalization, and alpha-cutout preservation.

```sh
kiln texmip [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutout threshold` |  | preserve alpha-test coverage fraction at this threshold in \[0, 1\] (0 disables) |
| `-channel channel` | `g` | channel holding roughness with -roughness-from-normal: r, g (glTF metallic-roughness and ORM), b or a |
| `-dds file` |  | output .dds file holding the chain in -format, a BC format; with a DX10 header for BC4, BC5, BC7 and sRGB |
| `-filter filter` | `box` | downsampling filter: box, bilinear, or lanczos |
| `-format format` |  | block format of -o and -dds: bc1, bc3, bc4, bc5, bc7, etc2, etc2-rgba, eac-r11, eac-rg11, astc4x4; BC4 and EAC R11 store red, BC5 and EAC RG11 red and green, and these four are linear only (default -role's format, else UASTC for -o) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-levels levels` |  | maximum number of mip levels to generate (0 = full chain) |
| `-min-size pixels` | `1` | stop once both width and height are \<= pixels (>= 1) |
| `-normal-map` |  | treat input as tangent-space normal map and renormalize each mip pixel to unit length |
| `-o file` |  | output .ktx2 file holding the chain in -format, or without one as Basis Universal UASTC, which needs the full chain (default -min-size and -max-levels); sRGB when -srgb applies |
| `-out-dir directory` |  | output directory for generated mipmap PNG levels (required without -o or -dds) |
| `-prefix prefix` | `mip_` | filename prefix for output levels (\<prefix>0.png, \<prefix>1.png, ...) |
| `-role role` |  | texture role choosing -format for -target and the filtering: color (BC7 or ASTC 4x4, sRGB), normal (BC5 or EAC RG11, -normal-map), mask (BC4 or EAC R11, red, linear) or data (BC7 or ASTC 4x4, linear); flags given explicitly win |
| `-roughness-from-normal file` |  | tangent-space normal map file whose variance over each texel's footprint raises the roughness of every level after the first (Toksvig variance added to GGX alpha squared), so shiny normal-mapped surfaces stop shimmering at a distance; the input is filtered as linear data and its OpenGL or DirectX green convention gives the same result |
| `-smoothness` |  | with -roughness-from-normal, the channel holds smoothness (1 - roughness), as Unity mask maps do |
| `-srgb` | `true` | convert RGB from sRGB to linear light before downsampling and back to sRGB (ignored with -normal-map) |
| `-strength k` | `1` | with -roughness-from-normal, scale of the variance added to alpha squared (k, >= 0) |
| `-strip file` |  | optional output PNG file packing all mip levels side-by-side horizontally |
| `-target platform` | `desktop` | platform of -role's format: desktop or mobile |
| `-wrap` | `true` | wrap coordinates toroidally at texture borders for tileable textures |

## kiln texroughness

Synthesize a physically bounded PBR roughness or Unity smoothness map from an albedo or height texture.

```sh
kiln texroughness [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast multiplier` | `1` | roughness contrast multiplier around 0.5 (>0) |
| `-in file` |  | input albedo or height texture file (required) |
| `-invert-luma` | `true` | invert luminance so dark crevices are rougher than bright ridges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max bound` | `0.85` | maximum roughness bound in \[0, 1\] (overrides preset when set) |
| `-min bound` | `0.15` | minimum roughness bound in \[0, 1\] (overrides preset when set) |
| `-out file` |  | output grayscale RGBA PNG or JPEG file (required) |
| `-preset preset` | `custom` | material roughness preset (custom, metal, stone, wood, plastic, fabric, wet) |
| `-radius radius` | `2` | local micro-variance neighborhood radius in pixels (1..16) |
| `-smoothness` |  | output Unity-style smoothness map (1 - roughness) |
| `-variance weight` | `0.3` | local micro-variance blend weight in \[0, 1\] (overrides preset when set) |
| `-wrap` | `true` | wrap neighborhood sampling toroidally for tileable textures |

## kiln texunpack

Unpack a packed ORM, Unity MaskMap, MRA, or RGBA texture into individual grayscale PNG channel maps.

```sh
kiln texunpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels filter` |  | optional channel subset filter from r, g, b, a (e.g. rgb or rg) |
| `-in file` |  | input packed RGBA PNG or JPEG file (required) |
| `-invert invert` |  | optional channels to invert as 255-v (e.g. a for Unity smoothness to roughness) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for unpacked grayscale PNG files (required) |
| `-prefix prefix` |  | output filename prefix (defaults to input filename stem) |
| `-preset preset` | `rgba` | channel naming preset: rgba, orm (ao/roughness/metallic), maskmap (metallic/ao/detail/smoothness), or mra (metallic/roughness/ao) |
| `-skip-opaque-alpha` | `true` | skip writing alpha PNG when all pixels have A=255 (unless a is in -channels or -preset is maskmap) |

## kiln texemissive

Extract a PBR emissive map and optional Gaussian glow halo from an albedo texture using luminance, chroma, or color keying.

```sh
kiln texemissive [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#00ffff` | target key #RRGGBB hex color for color mode |
| `-glow-radius radius` |  | optional separable Gaussian halo radius in pixels (>= 0) |
| `-glow-strength strength` | `0.5` | additive Gaussian glow strength (>= 0) |
| `-in file` |  | input albedo image file (required) |
| `-intensity multiplier` | `1` | emissive gain multiplier (> 0) applied before clamping to \[0, 1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-sat threshold` | `0.4` | minimum HSV saturation threshold in \[0, 1\] for chroma mode |
| `-mode mode` | `luma` | extraction mode (luma, chroma or color) |
| `-out file` |  | output opaque RGBA PNG emissive map file (required) |
| `-softness width` | `0.1` | smooth knee feather width in \[0, 1\] |
| `-threshold threshold` | `0.75` | Rec.709 luminance threshold in \[0, 1\] for luma and chroma modes |
| `-tint #RRGGBB` |  | optional #RRGGBB hex tint multiplied onto extracted emissive pixels |
| `-tolerance tolerance` | `0.25` | Euclidean RGB distance tolerance in (0, 1.74\] for color mode |
| `-wrap` | `true` | wrap glow blur seamlessly across image borders for tileable textures |

## kiln texflowmap

Synthesize RG-encoded 2D UV flowmaps (curl, swirl, radial, river, waves) for water, lava, and VFX shaders.

```sh
kiln texflowmap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | flow direction degrees for river mode |
| `-encode-speed` | `true` | encode normalized flow speed in blue channel (false writes 128) |
| `-flip-y` |  | negate green-channel Y velocity for DirectX/Unreal UV convention |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `curl` | flow pattern mode (curl, swirl, radial, river, waves) |
| `-octaves octaves` | `3` | periodic FBM octaves (1..8) |
| `-out file` |  | output flowmap PNG file (required) |
| `-scale scale` | `4` | noise/wave frequency scale (> 0, rounded to integer periods) |
| `-seed seed` | `1` | deterministic integer seed |
| `-strength strength` | `1` | flow velocity strength (-4..4, non-zero) |
| `-turbulence amount` | `0.35` | periodic curl turbulence amount for river mode (0..1) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln texquantize

Quantize a sprite or texture to an N-color median-cut, retro preset, or custom palette with optional dithering.

```sh
kiln texquantize [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` | `128` | minimum alpha value included in quantization and binary cutout (0..255) |
| `-binary-alpha` |  | snap output alpha to 0 or 255 at -alpha-threshold instead of preserving alpha |
| `-colors count` | `16` | target palette color count for median-cut or grayscale (2..256) |
| `-dither mode` | `none` | dithering mode: none, bayer4, or floyd |
| `-dither-strength strength` | `0.5` | dithering strength (0..1) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-palette colors` |  | comma-separated #RRGGBB hex colors when -preset custom |
| `-preset preset` | `median-cut` | palette preset: median-cut, gameboy, pico8, cga, grayscale, or custom |

## kiln textrim

Auto-crop transparent or solid-color margins from sprites and UI icons with padding, canvas snapping, and pivot reporting.

```sh
kiln textrim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` |  | alpha cutoff value in \[0, 254\] for alpha mode; pixels with alpha \<= threshold are trimmed |
| `-bg-color color` |  | background hex color (#RRGGBB or #RGB) for color mode; defaults to top-left pixel when empty |
| `-even` |  | round output width and height up to even numbers |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `alpha` | trim mode: alpha or color |
| `-out file` |  | output PNG file (required) |
| `-padding pixels` |  | uniform transparent border in pixels (>= 0) around the trimmed sprite |
| `-pot` |  | round output width and height up to the next power of two, centered |
| `-square` |  | expand trimmed canvas symmetrically to max(w, h) x max(w, h), centered |
| `-tolerance tolerance` |  | per-channel RGB tolerance in \[0, 255\] for color mode |

## kiln texflip

Flip, transpose, or rotate textures by 90-degree increments with tangent-space normal map vector correction.

```sh
kiln texflip [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | interpret normal map green channel using DirectX (-Y) convention instead of OpenGL (+Y) |
| `-horizontal` |  | mirror horizontally (left-right) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map` |  | transform tangent-space normal (nx, ny) vectors consistently with the spatial operation |
| `-out file` |  | output PNG file (required) |
| `-rotate degrees` |  | clockwise rotation degrees (0, 90, 180 or 270; negative multiples of 90 accepted) |
| `-swap-normal-y` |  | invert green channel (G = 255 - G) to convert OpenGL \<-> DirectX normal maps |
| `-transpose` |  | swap X and Y axes (WxH -> HxW) |
| `-vertical` |  | mirror vertically (top-bottom) |

## kiln texshadow

Generate drop shadows, outer glows and sticker outlines behind transparent 2D sprites and UI icons.

```sh
kiln texshadow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur pixels` | `4` | separable Gaussian blur sigma in pixels (>= 0) |
| `-color color` | `#000000` | shadow or glow RGB hex color (#RRGGBB) |
| `-expand` |  | expand output canvas automatically so shadows are never clipped |
| `-in file` |  | input transparent PNG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-offset-x pixels` | `4` | shadow horizontal displacement in pixels (0 for centered outer glow) |
| `-offset-y pixels` | `4` | shadow vertical displacement in pixels (0 for centered outer glow) |
| `-opacity [0..1]` | `0.65` | shadow opacity multiplier in \[0..1\] |
| `-out file` |  | output PNG file (required) |
| `-shadow-only` |  | output only the shadow layer without compositing the sprite on top |
| `-spread pixels` |  | circular alpha dilation radius in pixels applied before blurring (>= 0) |

## kiln texgrime

Synthesize procedural dirt, vertical drip streaks, ground splash, splatter, and soot grime masks or composite them onto an albedo texture.

```sh
kiln texgrime [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.5` | grime coverage and intensity amount (0..1) |
| `-color #RRGGBB` | `#3a3228` | grime tint #RRGGBB hex color when compositing onto -in |
| `-height height` | `256` | output mask height in pixels when -in is not given (1..4096) |
| `-in file` |  | optional base albedo PNG or JPEG file to composite grime onto |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask-only` |  | output grayscale grime mask even when -in is provided |
| `-out file` |  | output grime mask or composited PNG file (required) |
| `-scale scale` | `6` | procedural pattern frequency scale (>0) |
| `-seed seed` | `1` | deterministic noise seed |
| `-streak-length factor` | `0.7` | vertical drip elongation factor for streaks style (0..1) |
| `-style style` | `streaks` | grime weathering style (streaks, ground, splatter or soot) |
| `-width width` | `256` | output mask width in pixels when -in is not given (1..4096) |

## kiln texwear

Synthesize procedural or curvature-driven PBR edge-wear, paint-chipping, scuff, and scratch masks.

```sh
kiln texwear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.45` | overall wear coverage amount (0..1) |
| `-contrast contrast` | `0.75` | edge sharpness contrast (0=soft, 1=razor-sharp chips) |
| `-height height` | `256` | output height in pixels when -in is omitted |
| `-in file` |  | optional input curvature, AO, or height mask file |
| `-invert` |  | invert the output wear mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output grayscale wear mask PNG file (required) |
| `-scale scale` | `6` | grunge and chip feature frequency scale (>0) |
| `-scratches float` | `0.25` | additive micro-scratch overlay weight (0..1) |
| `-seed seed` | `1` | deterministic noise seed |
| `-style style` | `chips` | wear style (chips, scuffs, scratches, or rust-edge) |
| `-width width` | `256` | output width in pixels when -in is omitted |

## kiln texdetail

Extract high-pass albedo and normal micro-detail maps, low-pass macro bases, or detail-enhanced textures.

```sh
kiln texdetail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grayscale` |  | convert extracted detail output to grayscale luminance |
| `-in file` |  | input texture image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `overlay` | extraction mode: overlay, enhance, lowpass, or normal |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-radius radius` | `4` | Gaussian low-pass blur radius in pixels (>0) |
| `-strength strength` | `1` | high-pass detail residual strength multiplier (>0) |
| `-wrap` | `true` | wrap border sampling toroidally for seamless tiling |

## kiln texrotate

Rotate a texture by an arbitrary angle with filtering, seamless wrap or expanded canvas, and normal vector rotation.

```sh
kiln texrotate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | clockwise rotation degrees |
| `-border border` | `transparent` | out-of-bounds border mode (transparent, clamp or wrap) |
| `-directx` |  | use DirectX (+Y down) green channel convention with -normal-map |
| `-expand` |  | expand output canvas to the rotated bounding box |
| `-filter filter` | `bilinear` | resampling filter (nearest, bilinear or bicubic) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map` |  | rotate tangent-space normal XY vectors and renormalize |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-pivot-x pivot` | `0.5` | normalized horizontal rotation pivot in \[0..1\] |
| `-pivot-y pivot` | `0.5` | normalized vertical rotation pivot in \[0..1\] |

## kiln texsplatmap

Generate a normalized 4-layer RGBA terrain splatmap (sand, grass, rock slope, snow) from a grayscale heightmap.

```sh
kiln texsplatmap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend width` | `0.08` | smoothstep transition band width in \`(0..0.5\]\` |
| `-height-scale scale` | `16` | Sobel gradient height scale factor (> 0) |
| `-in file` |  | input grayscale heightmap PNG/JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amount` | `0.05` | organic boundary noise breakup amount in \`\[0..0.5\]\` |
| `-out file` |  | output 8-bit RGBA PNG splatmap file (required) |
| `-rock-slope [0..1]` | `0.38` | minimum normalized slope for cliff/rock B layer in \[0..1\] |
| `-sand-max [0..1]` | `0.25` | maximum normalized elevation for lowland/sand R layer in \[0..1\] |
| `-seed seed` | `1` | deterministic noise seed |
| `-snow-min [0..1]` | `0.78` | minimum normalized elevation for highland/snow A layer in \[0..1\] |
| `-wrap` |  | wrap Sobel neighborhood across tile borders for seamless heightmaps |

## kiln texcolorgrade

Color-grade textures with ASC-CDL lift/gamma/gain, exposure, white balance, contrast, saturation, vibrance and look presets.

```sh
kiln texcolorgrade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast multiplier` | `1` | contrast multiplier pivoted around 0.5 (0..4) |
| `-exposure stops` |  | exposure shift in stops (-5..5) |
| `-gain r,g,b` | `1,1,1` | ASC-CDL highlight gain r,g,b (>=0 per channel) |
| `-gamma r,g,b` | `1,1,1` | ASC-CDL midtone gamma r,g,b (>0 per channel) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift r,g,b` | `0,0,0` | ASC-CDL shadow lift r,g,b (-1..1 per channel) |
| `-out file` |  | output PNG or JPEG file (required) |
| `-preset preset` | `none` | look preset (none, cinematic, warm, cold, noir, vintage or cyberpunk) |
| `-saturation multiplier` | `1` | saturation multiplier (0..4) |
| `-temperature shift` |  | white-balance temperature shift (-1 cool blue .. +1 warm amber) |
| `-tint shift` |  | white-balance tint shift (-1 green .. +1 magenta) |
| `-vibrance boost` |  | vibrance boost (-1..1; boosts muted colors more than vivid colors) |

## kiln texmatcap

Synthesize spherical MatCap shader textures with studio lighting, Fresnel rim, and border extension.

```sh
kiln texmatcap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional #RRGGBB base color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key-azimuth degrees` | `-35` | key light horizontal degrees |
| `-key-elevation degrees` | `45` | key light vertical degrees |
| `-metallic factor` | `-1` | metallic reflection factor (0..1, -1 uses preset default) |
| `-out file` |  | output MatCap texture PNG file (required) |
| `-preset preset` | `clay` | MatCap shading preset (clay, chrome, gold, toon, jade, pearl, normal) |
| `-rim-color #RRGGBB` |  | optional #RRGGBB Fresnel rim color override |
| `-rim-strength strength` | `-1` | Fresnel rim light strength (0..2, -1 uses preset default) |
| `-roughness roughness` | `-1` | specular surface roughness (0.02..1, -1 uses preset default) |
| `-size size` | `256` | square texture size in pixels (32..2048) |
| `-toon-steps bands` |  | cel-shading quantization bands (0 = preset default/smooth, 2..8 = quantized) |

## kiln texnormalfix

Repair, renormalize, scale strength, flip OpenGL/DirectX axes, reconstruct BC5 Z, and unpack DXT5nm normal maps.

```sh
kiln texnormalfix [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clamp-z value` | `0.01` | minimum Z value in \[0, 1\] before renormalization |
| `-flip-x` |  | negate normal X (red) channel |
| `-flip-y` |  | negate normal Y (green) channel for OpenGL/DirectX conversion |
| `-in file` |  | input tangent-space normal map PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output repaired normal map PNG or JPEG file (required) |
| `-reconstruct-z` |  | reconstruct blue Z channel from RG via sqrt(max(0, 1 - x^2 - y^2)) for BC5/ATI2 maps |
| `-renormalize` | `true` | normalize (nx, ny, nz) to unit length |
| `-strength multiplier` | `1` | normal slope multiplier (>=0; 0 flattens to neutral 128,128,255) |
| `-unpack-dxt5nm` |  | unpack DXT5nm AG->RG swizzled normal map and reconstruct Z |

## kiln texpremul

Convert textures between straight and premultiplied alpha, bleed RGB into transparent pixels, or flatten onto a solid matte.

```sh
kiln texpremul [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` | `#000000` | matte background #RRGGBB color for flatten mode |
| `-bleed iterations` |  | anti-halo RGB dilation iterations into alpha==0 pixels (>=0; defaults to 8 in bleed mode) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | perform premultiply, unpremultiply, and flatten in linear light (sRGB \<-> linear) |
| `-mode mode` | `premultiply` | alpha mode: premultiply, unpremultiply, bleed, or flatten |
| `-out file` |  | output 8-bit RGBA PNG file (required) |

## kiln texhald

Generate identity 3D LUT strips or Hald CLUTs and apply graded 3D LUTs via trilinear interpolation.

```sh
kiln texhald [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-in file` |  | input PNG or JPEG file for apply mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `strip` | identity LUT layout: strip (N\*N x N horizontal strip) or hald (L^3 x L^3 square Hald CLUT) |
| `-level level` | `8` | Hald CLUT level in \[2..16\] for hald layout (produces level^3 x level^3, e.g. 8 -> 512x512) |
| `-lut file` |  | 3D LUT strip or Hald CLUT PNG file for apply mode |
| `-mode mode` |  | workflow mode: identity (generate 3D LUT) or apply (grade image with LUT); defaults to identity when -in is empty, apply when -in and -lut are set |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-size size` | `16` | cube size in \[4..64\] for strip layout (produces size\*size x size, e.g. 16 -> 256x16) |
| `-strength strength` | `1` | color-grading blend strength in \[0..1\] for apply mode |

## kiln texpaletteswap

Swap sprite or texture color palettes using explicit pairs, nearest-palette remapping, or luminance-preserving recoloring.

```sh
kiln texpaletteswap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-from-palette #RRGGBB` |  | comma-separated source #RRGGBB hex colors (paired with -to-palette) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map src=dst` |  | comma-separated src=dst hex color pairs (e.g. #ff0000=#0066ff,#880000=#002288) |
| `-mode mode` | `exact` | swap mode: exact, nearest, or preserve-luma |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-softness width` |  | smooth edge feather width in \[0..1\] around tolerance |
| `-strength weight` | `1` | blend weight in \[0..1\] between original and swapped color |
| `-to-palette #RRGGBB` |  | comma-separated target #RRGGBB hex colors (paired with -from-palette) |
| `-tolerance tolerance` | `0.05` | Euclidean RGB match tolerance in \[0..1.74\] for exact and preserve-luma modes |

## kiln texcubemap

Convert between 2:1 equirectangular skyboxes and 6-face cubemaps (horizontal cross, vertical cross, strip, or face PNGs).

```sh
kiln texcubemap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-face-size pixels` |  | cubemap face pixels (0 = auto, or 16..2048) |
| `-filter filter` | `bilinear` | resampling filter: nearest or bilinear |
| `-in file` |  | input equirectangular or cubemap image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `hcross` | output layout: hcross, vcross, strip, faces, or equirect |
| `-out file` |  | output PNG file (required for hcross, vcross, strip, equirect) |
| `-out-dir directory` |  | output directory for 6 face PNGs (required for faces) |
| `-prefix prefix` | `sky` | filename prefix for faces layout (\<prefix>\_px.png, ...) |
| `-yaw degrees` |  | horizontal skybox rotation in degrees |

## kiln texcookie

Generate light cookies (gobos): window, blinds, bars, fan, flashlight, foliage, caustics and stained-glass patterns for spot lights or as point-light cubemaps.

```sh
kiln texcookie [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | project directory the -scene projector path starts from, which must contain -out (defaults to the scene directory) |
| `-border pixels` | `2` | black pixels along each edge of a spot cookie, so clamped sampling stays dark outside it |
| `-count count` |  | preset repeat count: window panes across, slats, bars, blades, rings, or the foliage, caustics and stained-glass density (0 = the preset's own) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `spot` | light kind: spot (one square texture across the cone) or point (a cubemap around the light) |
| `-layout layout` | `hcross` | point cookie layout: hcross, vcross, strip or faces, as texcubemap writes them |
| `-light id` |  | id of the spot light in -scene |
| `-linear` |  | write linear transmittance instead of sRGB-encoded values |
| `-out file` |  | output PNG file: the spot cookie, or the cubemap in -layout hcross, vcross or strip |
| `-out-dir directory` |  | output directory for -layout faces (\<prefix>\_px.png, ...) |
| `-prefix prefix` | `cookie` | file name prefix for -layout faces |
| `-preset preset` | `window` | cookie preset: window (window frame of count x rows panes with mullions), blinds (venetian blinds of count slats), bars (prison bars, count bars and two crossbars), fan (ceiling or vent fan of count swept blades behind a grille), flashlight (flashlight hot spot, falloff and count reflector rings), foliage (seeded dappled light through leaves, count sets leaf density), caustics (seeded water caustic network, count sets cell density), stained-glass (seeded coloured glass cells with lead came, count sets cell density) |
| `-rows int` |  | window panes down (0 = the preset's own) |
| `-scene file` |  | scene file to edit in place, rewritten with two-space indents and its comments kept: the spot light -light gets the cookie as its projector, so kiln render and NSGo Game project it |
| `-seed seed` | `1` | random seed of the foliage, caustics and stained-glass patterns |
| `-size pixels` |  | spot cookie or cubemap face side in pixels, 16..4096 (default 256 for spot, 128 for point) |
| `-softness float` |  | edge softness, 0 (crisp) to 1 (very soft), as from a large or distant light |

## kiln texies

Turn an IES LM-63 photometric profile into engine textures (1D and lat-long profiles, spot and cubemap cookies), a floor and wall preview, and its peak candela and lumens.

```sh
kiln texies [flags] <file.ies>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | project directory the -scene projector path starts from, which must contain -out-dir (defaults to the scene directory) |
| `-border pixels` | `2` | black pixels along each edge of the spot cookie |
| `-cube-size pixels` | `128` | cubemap cookie face side in pixels |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-latlong WxH` | `256x128` | lat-long profile WxH in pixels |
| `-layout layout` | `hcross` | cubemap cookie layout: hcross, vcross, strip or faces, as texcubemap writes them |
| `-light id` |  | id of the spot light in -scene |
| `-linear` |  | write the cookies' transmittance linear instead of sRGB-encoded; the profiles are always linear 16-bit |
| `-name name` |  | base name of the output files (default: the IES file's name) |
| `-out-dir directory` |  | output directory for \<name>\_\<output>.png (required) |
| `-outputs outputs` | `all` | comma-separated outputs: profile (1D, vertical angle), latlong (horizontal by vertical angle), spot (spot cookie), cube (point cubemap cookie), preview (floor and wall lit by the profile), or all |
| `-preview WxH` | `512x256` | preview WxH in pixels |
| `-profile-width pixels` | `256` | 1D profile width in pixels |
| `-scene file` |  | scene file to edit in place, rewritten with two-space indents and its comments kept: the spot light -light gets the spot cookie, turned to the light's own frame, as its projector, its outerCone the cookie's half angle and its innerCone one degree inside it |
| `-spot-angle degrees` |  | spot cookie half angle in degrees, 1..85 (0 = the profile's 1% cutoff, kept within 5..80) |
| `-spot-size pixels` | `256` | spot cookie side in pixels |

## kiln tex9slice

Resize a 9-slice UI panel or button texture while keeping corners pixel-crisp and stretching or tiling edges and center.

```sh
kiln tex9slice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-border pixels` |  | uniform border inset in pixels applied to any unspecified -left/-right/-top/-bottom |
| `-bottom pixels` |  | bottom slice inset in pixels (>=0) |
| `-corner-scale factor` | `1` | integer pixel-art magnification factor for corners and border thickness (1-8) |
| `-fill-mode mode` | `stretch` | edge and center fill mode: stretch or tile |
| `-filter filter` | `bilinear` | stretch resampling filter: bilinear or nearest |
| `-height height` |  | target output panel height in pixels (>0, required) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-left pixels` |  | left slice inset in pixels (>=0) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-right pixels` |  | right slice inset in pixels (>=0) |
| `-top pixels` |  | top slice inset in pixels (>=0) |
| `-width width` |  | target output panel width in pixels (>0, required) |

## kiln texcontactsheet

Assemble PNG/JPEG frames into a uniform flipbook or contact-sheet grid.

```sh
kiln texcontactsheet [flags] [frame1.png frame2.png ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align alignment` | `center` | frame alignment inside each cell: center, top-left or bottom-center |
| `-bg-color color` | `transparent` | background color: transparent, #RRGGBB or #RRGGBBAA |
| `-cell-height height` |  | cell height in pixels (0 = auto max frame height, >=0) |
| `-cell-width width` |  | cell width in pixels (0 = auto max frame width, >=0) |
| `-cols columns` |  | grid columns (0 = auto ceil(sqrt(N)), >=0) |
| `-in-dir directory` |  | input directory of PNG/JPEG frames sorted by filename |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | optional output JSON manifest file with cell coordinates and UVs |
| `-margin pixels` |  | outer border margin in pixels (>=0) |
| `-out file` |  | output contact-sheet PNG file (required) |
| `-padding pixels` |  | gap in pixels between adjacent cells (>=0) |
| `-pot` |  | pad output canvas up to power-of-two dimensions (top-left anchored) |

## kiln texstats

Inspect game texture dimensions, block alignment, alpha usage, seamlessness, VRAM and budget gates.

```sh
kiln texstats [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-seam-error [0,1]` |  | maximum allowed wrap-edge seam error in \[0,1\] (0 disables) |
| `-max-size pixels` |  | maximum allowed texture width or height in pixels (0 disables) |
| `-require-mul4` |  | fail if width or height is not a multiple of 4 (required for BCn/ETC2 block compression) |
| `-require-opaque` |  | fail if the texture contains any non-opaque pixels |
| `-require-pot` |  | fail if width or height is not a power of two |
| `-require-square` |  | fail if width does not equal height |

## kiln texheightblend

Blend two PBR textures using heightmaps, an optional weight mask, and adjustable transition contrast.

```sh
kiln texheightblend [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a file` |  | material A texture image file (required) |
| `-b file` |  | material B texture image file (required) |
| `-contrast contrast` | `0.2` | height transition contrast width in \[0.001, 1.0\] (smaller is sharper) |
| `-factor factor` | `0.5` | material B blend factor in \[0, 1\] |
| `-height-a file` |  | optional heightmap image file for material A (defaults to material A luminance) |
| `-height-b file` |  | optional heightmap image file for material B (defaults to material B luminance) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | blend RGB channels in linear light instead of sRGB |
| `-mask file` |  | optional grayscale spatial blend mask file modulated by -factor |
| `-mask-out file` |  | optional output PNG file for the computed grayscale height-blend mask |
| `-offset offset` |  | height bias offset added to material A in \[-1, 1\] |
| `-out file` |  | output blended 8-bit RGBA PNG file (required) |

## kiln texmedian

Apply an edge-preserving 2D median/rank filter and Cycles firefly despeckler to a texture.

```sh
kiln texmedian [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-filter-alpha` |  | also median-filter the alpha channel instead of preserving it |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor in \[0, 1\] between original and filtered pixel |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-percentile percentile` | `0.5` | rank order percentile in \[0, 1\] (0=erosion, 0.5=median, 1=dilation) |
| `-radius radius` | `1` | neighborhood half-size radius in pixels (1..16) |
| `-threshold threshold` |  | despeckle RGB difference threshold in \[0, 1\] (>0 replaces only outlier fireflies) |
| `-wrap` | `true` | enable toroidal border wrapping for seamless tileable textures |

## kiln texoutline2d

Generate pixel-perfect (4-way/8-way), smooth Euclidean round, or inner-rim stroke outlines for transparent 2D sprites.

```sh
kiln texoutline2d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold cutoff` | `128` | alpha cutoff in \[1..255\] defining the sprite silhouette |
| `-color color` | `#000000` | outline stroke hex color (#RRGGBB or #RRGGBBAA) |
| `-expand` |  | expand output canvas by ceil(thickness+feather) on all four sides to avoid clipping outer strokes |
| `-feather pixels` | `0.5` | anti-aliasing softness in pixels in \[0..8\] for round mode (0 is hard edge) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `round` | outline mode: round (smooth Euclidean SDF), pixel4 (4-connected Manhattan), pixel8 (8-connected Chebyshev), or inner (interior rim) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-outline-only` |  | output only the stroke ring without the original sprite interior |
| `-thickness pixels` | `2` | outline stroke width in pixels (>0) |

## kiln texcrt

Apply retro CRT barrel curvature, scanlines, RGB phosphor grille, chromatic aberration, and vignette to a screen texture.

```sh
kiln texcrt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brightness multiplier` | `1.15` | gain multiplier in (0, 4\] to compensate for scanline/phosphor attenuation |
| `-chromatic offset` | `1.5` | radial horizontal R/B chromatic aberration offset in pixels \[0, 16\] |
| `-curvature strength` | `0.15` | CRT barrel distortion strength in \[0, 1\] (0 for flat screen) |
| `-in file` |  | input screen or monitor texture file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output opaque 8-bit RGBA PNG file (required) |
| `-phosphor strength` | `0.2` | RGB vertical aperture-grille phosphor strength in \[0, 1\] |
| `-scanline-pitch period` | `2` | pixels per scanline period (>= 1.0) |
| `-scanlines depth` | `0.35` | horizontal scanline darkening depth in \[0, 1\] |
| `-vignette strength` | `0.3` | CRT tube corner darkening strength in \[0, 1\] |

## kiln texborder

Add RPG rarity frames, beveled borders, rounded corners, and vignette backing to 2D icons and sprites.

```sh
kiln texborder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` |  | optional radial-vignette backing #RRGGBB color behind transparent pixels |
| `-color #RRGGBB` | `#d4af37` | border #RRGGBB color (overrides -rarity when explicitly set) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-inset` | `true` | draw border inside original bounds (false expands canvas by 2\*thickness) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-radius pixels` |  | rounded corner radius in pixels (>=0) |
| `-rarity preset` | `custom` | rarity color preset: custom, common, uncommon, rare, epic, legendary, or mythic |
| `-style style` | `bevel` | border style: solid, bevel, double, or glow |
| `-thickness pixels` | `4` | frame width in pixels (>=1) |

## kiln texspec2metal

Convert PBR Specular/Glossiness textures into glTF 2.0 Metallic/Roughness maps.

```sh
kiln texspec2metal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-default-gloss float` | `0.5` | fallback glossiness in \[0, 1\] when neither -gloss nor specular alpha is used |
| `-diffuse file` |  | input diffuse (albedo) PNG or JPEG file (required) |
| `-f0 float` | `0.04` | dielectric linear F0 reflectance in (0, 1) |
| `-gloss file` |  | optional separate glossiness grayscale PNG or JPEG file (overrides specular alpha) |
| `-gloss-from-spec-alpha` | `true` | read glossiness from specular alpha channel when -gloss is omitted |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for generated Metallic/Roughness PNG files (required) |
| `-pack-orm` |  | also write a glTF 2.0 packed ORM PNG (R=255 AO, G=roughness, B=metallic) |
| `-prefix prefix` |  | output filename prefix (defaults to diffuse filename stem) |
| `-specular file` |  | input specular RGB (and optional gloss alpha) PNG or JPEG file (required) |

## kiln texsrgb

Convert a texture between IEC sRGB and linear light, apply custom gamma, or apply ACES Filmic or Reinhard tone mapping.

```sh
kiln texsrgb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-affect-alpha` |  | also transform the alpha channel instead of preserving it untouched |
| `-exposure stops` |  | linear exposure stops in \[-6, 6\] (scaled by 2^exposure) for aces and reinhard modes |
| `-gamma exponent` | `2.2` | power-curve exponent (> 0, out = c^gamma) for gamma mode |
| `-in file` |  | input texture image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `to-linear` | conversion mode (to-linear, to-srgb, gamma, aces or reinhard) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |

## kiln texgradientmap

Remap a grayscale, luminance, or channel texture through a multi-stop color ramp or game-art preset.

```sh
kiln texgradientmap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-in file` |  | input grayscale or color image file (required) |
| `-interp interpolation` | `linear` | stop interpolation mode (linear, smooth or constant) |
| `-invert` |  | reverse ramp lookup direction (t = 1 - t) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | interpolate stops and mix in linear RGB instead of sRGB |
| `-mix factor` | `1` | blend factor in \[0, 1\] between original RGB (0) and remapped ramp (1) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-preset preset` | `custom` | built-in ramp preset (custom, fire, ice, thermal, terrain, gold, toxic or sunset) |
| `-source channel` | `luma` | input scalar channel (luma, r, g, b or a) |
| `-stops stops` |  | custom ramp stops as pos:#RRGGBB,... or evenly spaced #RRGGBB,... (at least 2) |

## kiln texmetal2spec

Convert PBR Metallic/Roughness or packed ORM textures into Specular/Glossiness diffuse, specular, and glossiness maps.

```sh
kiln texmetal2spec [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basecolor file` |  | input sRGB BaseColor PNG/JPEG file (required) |
| `-default-metallic metallic` |  | fallback scalar metallic in \[0, 1\] when no metallic/ORM map is supplied |
| `-default-roughness roughness` | `0.5` | fallback scalar roughness in \[0, 1\] when no roughness/ORM map is supplied |
| `-f0 f0` | `0.04` | linear dielectric specular reflectance f0 in \[0, 1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic file` |  | optional linear Metallic PNG/JPEG file (overrides -orm blue channel) |
| `-orm file` |  | optional packed glTF ORM PNG/JPEG file (G=roughness, B=metallic) |
| `-out-dir directory` |  | output directory for diffuse.png, specular.png, and glossiness.png (required) |
| `-pack-gloss-alpha` |  | pack glossiness into specular.png alpha channel |
| `-prefix prefix` |  | optional filename prefix prepended to output PNGs |
| `-roughness file` |  | optional linear Roughness PNG/JPEG file (overrides -orm green channel) |

## kiln texflipbook

Synthesize procedural VFX particle flipbook sprite sheets with clean cell-border falloff and grid metadata.

```sh
kiln texflipbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-size pixels` | `64` | per-frame square pixels (16..512) |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override |
| `-cols columns` | `4` | flipbook grid columns (1..16) |
| `-effect preset` | `explosion` | VFX particle preset (explosion, smoke, spark, shockwave, portal or flame) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output flipbook PNG sprite-sheet file (required) |
| `-rows rows` | `4` | flipbook grid rows (1..16) |
| `-seed seed` | `1` | deterministic integer seed |

## kiln texmotionvec

Estimate a motion-vector sheet for an existing flipbook sprite sheet by optical flow, encoded as kiln smokesim and kiln sprite write theirs.

```sh
kiln texmotionvec [flags] <sheet.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frames N` |  | frames on the sheet N (default every cell of -grid) |
| `-grid CxR` |  | the sheet's frame grid CxR; its frames, filling rows from the top left, play as one clip (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | the last frame moves into the first; without it the last frame takes the motion into it from the one before |
| `-motion-range string` | `auto` | per-frame offset, as a fraction of the cell, at the edge of the encoding (> 0), or auto for the smallest that holds every offset |
| `-o .png` |  | output motion-vector sheet .png, laid out like the input (required) |

## kiln texgrayscale

Convert a color texture into a perceptual grayscale, channel-mixed, auto-normalized, or tinted monochrome map.

```sh
kiln texgrayscale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto-normalize` |  | linearly stretch grayscale range \[min, max\] to \[0, 1\] |
| `-in file` |  | input color image file (required) |
| `-invert` |  | invert output grayscale values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `luma709` | conversion mode (luma709, luma601, average, lightness, max, min or weights) |
| `-out file` |  | output PNG grayscale map file (required) |
| `-preserve-alpha` | `true` | preserve input alpha channel instead of forcing opaque alpha |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color multiplied onto grayscale values |
| `-weights r,g,b` | `0.2126,0.7152,0.0722` | comma-separated r,g,b channel-mixer weights for weights mode |

## kiln texblur2d

Apply premultiplied-alpha Gaussian, box, directional motion, radial zoom, or rotational spin blur to a 2D texture.

```sh
kiln texblur2d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | motion direction or spin arc in degrees (spin defaults to 15 when 0) |
| `-center-x x` | `0.5` | normalized horizontal origin x for zoom and spin modes |
| `-center-y y` | `0.5` | normalized vertical origin y for zoom and spin modes |
| `-in file` |  | input PNG or JPEG file (required) |
| `-iterations passes` | `1` | box blur passes (1..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `gaussian` | blur mode: gaussian, box, motion, zoom, or spin |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-radius pixels` | `3` | blur radius in pixels (> 0; sigma for gaussian, half-width for box, length for motion) |
| `-samples samples` | `16` | bilinear samples for motion, zoom, and spin modes (2..128) |
| `-strength strength` | `0.15` | radial zoom strength (0..1; must be > 0 for zoom) |
| `-wrap` |  | wrap coordinates toroidally for seamless tiling textures |

## kiln texpixelscale

Upscale pixel-art sprites and tilesets by integer factors using Nearest, Scale2x/EPX, Scale3x, or Eagle2x.

```sh
kiln texpixelscale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-algo algorithm` | `scale2x` | upscaling algorithm: scale2x, scale3x, eagle2x, or nearest |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output PNG file (required) |
| `-scale factor` |  | integer scale factor (0 = algo default; 2/4/8 for scale2x/eagle2x, 3/9 for scale3x, 1..16 for nearest) |
| `-wrap` |  | sample borders toroidally for seamlessly tiling pixel-art tilesets |

## kiln texspritetint

Generate hit-flash, status-effect and silhouette sprite variants while preserving alpha.

```sh
kiln texspritetint [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-scale multiplier` | `1` | output alpha multiplier in \`\[0..1\]\` for ghost/fading variants |
| `-blend mode` | `tint` | blend mode: tint, flash, multiply, screen, or silhouette |
| `-color color` | `#ffffff` | RGB hex color (#RRGGBB); overrides preset color when passed |
| `-in file` |  | input transparent PNG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output PNG file (required) |
| `-preset preset` | `custom` | status-effect preset: custom, hit-flash, poison, frozen, burn, petrified, ghost, gold, shadow, or silhouette |
| `-strength strength` | `0.75` | effect blend strength in \`\[0..1\]\` |

## kiln texcolorize

Recolor a texture via global or selective-hue HSV shifting, fixed-hue colorize, or duotone/tritone remapping.

```sh
kiln texcolorize [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-highlight #RRGGBB` | `#ffdd88` | highlight #RRGGBB color for duotone/tritone |
| `-hue-range degrees` |  | selective hue half-width in degrees \[0..180\] (0 shifts all hues) |
| `-hue-shift degrees` |  | hue rotation in degrees \[-360..360\] for hsv mode |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-midtone #RRGGBB` | `#cc4466` | midtone #RRGGBB color for tritone |
| `-min-sat float` | `0.15` | minimum saturation threshold \[0..1\] for selective hue shifting |
| `-mix float` | `1` | blend factor \[0..1\] between original and recolored texture |
| `-mode mode` | `hsv` | recolor mode (hsv, colorize, duotone, or tritone) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-sat-scale float` | `1` | saturation multiplier \[0..4\] for hsv mode |
| `-saturation float` | `0.7` | target saturation \[0..1\] for colorize mode |
| `-shadow #RRGGBB` | `#1a1033` | shadow #RRGGBB color for duotone/tritone |
| `-target-hue degrees` |  | target hue in degrees \[0..360) for selective hsv or colorize |
| `-val-scale float` | `1` | value multiplier \[0..4\] for hsv mode |

## kiln texwarp

Warp a texture with procedural UV distortion (wave, ripple, bulge/pinch, FBM turbulence, polar ring, or cartesian unwrap).

```sh
kiln texwarp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-border border` | `wrap` | out-of-bounds border mode: wrap, clamp, or transparent |
| `-center-x center` | `0.5` | normalized horizontal center in \[0..1\] |
| `-center-y center` | `0.5` | normalized vertical center in \[0..1\] |
| `-freq frequency` | `4` | wave, ripple, or turbulence frequency (>0) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `wave` | warp mode: wave, ripple, bulge, turbulence, polar, or cartesian |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-phase offset` |  | phase offset in radians |
| `-radius radius` | `0.5` | normalized effect radius in (0..2\] for bulge, polar, and cartesian modes |
| `-seed seed` | `1` | deterministic RNG seed for turbulence mode |
| `-strength strength` | `0.05` | distortion strength in \[-2..2\] (negative pinches in bulge mode) |

## kiln texnormal2ao

Bake multi-directional horizon ambient occlusion maps directly from tangent-space normal maps.

```sh
kiln texnormal2ao [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias bias` | `0.05` | minimum horizon elevation bias to ignore flat-surface noise (0..0.5) |
| `-directions directions` | `16` | number of evenly spaced 2D ray directions (4..64) |
| `-flip-y` |  | flip green channel for DirectX (-Y) tangent-space normal maps |
| `-in file` |  | input tangent-space normal map file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output opaque grayscale RGBA PNG or JPEG file (required) |
| `-power exponent` | `1` | ambient occlusion contrast gamma exponent (>0) |
| `-radius radius` | `16` | horizon ray-march radius in pixels (1..64) |
| `-strength strength` | `1.2` | ambient occlusion strength multiplier (>0) |
| `-wrap` | `true` | wrap border sampling toroidally for seamless tiling |

## kiln texcolorblind

Simulate color vision deficiency (protanopia, deuteranopia, tritanopia, achromatopsia) or apply Daltonize correction in linear RGB.

```sh
kiln texcolorblind [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `simulate` | processing mode: simulate (CVD preview) or daltonize (error-redistribution correction) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-severity severity` | `1` | deficiency or correction severity in \[0..1\] |
| `-type type` | `deuteranopia` | deficiency type: protanopia, deuteranopia, tritanopia, or achromatopsia |

## kiln texworley

Synthesize seamless tileable Worley and Voronoi cellular noise textures (F1, F2, F2-F1, distance-to-edge, smooth-F1, cell-color).

```sh
kiln texworley [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells count` | `8` | periodic toroidal cell grid count (1..128) |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-invert` |  | invert output values |
| `-jitter jitter` | `1` | feature point randomness jitter inside each cell (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metric metric` | `euclidean` | distance metric (euclidean, manhattan, or chebyshev) |
| `-mode mode` | `f1` | cellular synthesis mode (f1, f2, f2-f1, edge, smooth-f1, or cell-color) |
| `-octaves octaves` | `1` | FBM octaves for scalar modes (1..6) |
| `-out file` |  | output cellular noise texture PNG file (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-smoothness smoothness` | `0.25` | smooth-minimum smoothness for smooth-f1 mode (0..1) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln texchannelmix

Transform texture RGB channels with a 3x3 color matrix, bias offsets, row normalization, linear-light mode and presets.

```sh
kiln texchannelmix [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blue r,g,b` | `0,0,1` | output blue row weights r,g,b (overrides preset) |
| `-green r,g,b` | `0,1,0` | output green row weights r,g,b (overrides preset) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | apply matrix multiply in IEC linear light instead of sRGB |
| `-mix factor` | `1` | blend factor between original and matrix-mixed RGB (0..1) |
| `-normalize-rows` |  | normalize each matrix row with non-zero sum to sum to 1.0 |
| `-offset r,g,b` | `0,0,0` | additive RGB bias r,g,b (-1..1 per channel; overrides preset) |
| `-out file` |  | output PNG or JPEG file (required) |
| `-preset preset` | `custom` | color-matrix preset (custom, sepia, nightvision, infrared, cross-process, swap-rb, cyber-teal, warm-amber, bleached) |
| `-red r,g,b` | `1,0,0` | output red row weights r,g,b (overrides preset) |

## kiln texuvgrid

Generate color-coded, monochrome, or texel-density UV calibration grid textures.

```sh
kiln texuvgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrows` | `true` | draw upward +V orientation chevrons inside each tile |
| `-circles` | `true` | draw anti-aliased stretch-detection circles inside each tile |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-labels` | `true` | draw 5x7 bitmap coordinate labels (A1..H8) in each tile |
| `-out file` |  | output UV calibration grid PNG file (required) |
| `-size size` | `512` | square texture size in pixels (64..4096) |
| `-style style` | `color` | grid visual style (color, mono, texel) |
| `-subdiv divisions` | `2` | sub-checker divisions per major tile (1..8) |
| `-tiles divisions` | `8` | major grid divisions per axis (2..26; e.g. 8 gives A1..H8) |

## kiln texperlin

Synthesize mathematically seamless periodic Perlin FBM, ridged, billow, domain-warped, and 3-channel RGB noise textures.

```sh
kiln texperlin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lacunarity multiplier` | `2` | integer frequency multiplier per octave (2..4) |
| `-mode mode` | `fbm` | noise synthesis mode (fbm, ridged, billow, warped, rgb) |
| `-normalize` | `true` | stretch output range cleanly to \[0, 1\] |
| `-octaves octaves` | `4` | fractal octaves count (1..8) |
| `-out file` |  | output Perlin noise PNG file (required) |
| `-persistence gain` | `0.5` | amplitude gain per octave (0..1\] |
| `-scale period` | `4` | base integer tiling period (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-warp amplitude` | `0.35` | periodic domain warp amplitude (0..4) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln texlensflare

Synthesize procedural optical lens-flare, sun starburst, anamorphic streak, bokeh, sparkle, and halo VFX sprites.

```sh
kiln texlensflare [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades sides` | `6` | aperture polygon sides for bokeh (3..12) |
| `-chromatic strength` | `0.35` | rainbow dispersion strength on halos and rings (0..1) |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override |
| `-intensity multiplier` | `1` | optical brightness multiplier (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output lens-flare PNG file (required) |
| `-preset preset` | `sun` | optical flare preset (sun, anamorphic, bokeh, sparkle, ring) |
| `-rays count` | `8` | diffraction starburst count for sun and sparkle (2..32) |
| `-size size` | `256` | square texture size in pixels (32..2048) |
| `-transparent` |  | encode flare intensity into alpha for standard alpha-blended quads instead of additive RGB on black |

## kiln texnebula

Synthesize procedural 2:1 equirectangular or seamless tileable space skyboxes with starfields and cosmic nebulae.

```sh
kiln texnebula [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-equirect` | `true` | evaluate 3D unit-sphere clouds for pinch-free 2:1 equirectangular skyboxes (false for periodic 2D tiling) |
| `-height pixels` | `256` | output height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-nebula-strength multiplier` | `1` | nebula cloud brightness multiplier (0..3; 0 disables nebula) |
| `-out file` |  | output space skybox PNG file (required) |
| `-preset preset` | `carina` | cosmic palette preset (carina, orion, void, inferno, emerald) |
| `-seed seed` | `1` | deterministic integer seed |
| `-star-density multiplier` | `1` | starfield density multiplier (0..5; 0 disables stars) |
| `-width pixels` | `512` | output width in pixels (32..4096) |

## kiln texwaternormal

Synthesize seamless, loop-animatable Gerstner-wave and capillary ripple tangent-space water normal maps.

```sh
kiln texwaternormal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-y` |  | negate green Y channel for DirectX -Y normal convention |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output tangent-space water normal map PNG or JPEG file (required) |
| `-phase phase` |  | looping animation phase in \[0, 1) where 0 and 1 match identically |
| `-preset preset` | `ocean` | water surface preset (ocean, pond, rain, river) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size size` | `256` | square output texture size in pixels (32..2048) |
| `-strength intensity` | `1` | normal slope intensity (> 0) |
| `-waves drops` | `12` | number of harmonic wave components or rain drops (2..48) |
| `-wind-angle angle` | `30` | dominant wave travel angle in degrees |

## kiln texhexgrid

Synthesize seamless tileable hexagonal energy-shield, beveled armor, honeycomb, heightmap, and grid-mask textures.

```sh
kiln texhexgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.15` | edge bevel or glow falloff width in \[0, 0.5\] |
| `-cell-color #RRGGBB` |  | optional #RRGGBB hex cell interior color override |
| `-cols columns` | `8` | horizontal hex columns (2..64; odd values round up to even for seamless tiling) |
| `-height height` | `256` | output texture height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-color #RRGGBB` |  | optional #RRGGBB hex border or groove color override |
| `-line-width width` | `0.12` | normalized hex groove or border width in (0, 0.5) |
| `-out file` |  | output hex-grid texture PNG file (required) |
| `-rows rows` | `8` | vertical hex rows (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `shield` | hex-grid visual style (shield, armor, honeycomb, height, mask) |
| `-variation variation` | `0.25` | per-cell deterministic brightness and color variation in \[0, 1\] |
| `-width width` | `256` | output texture width in pixels (32..4096) |

## kiln texcrosshair

Generate anti-aliased SDF FPS/TPS HUD crosshair and tactical reticle PNGs.

```sh
kiln texcrosshair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-dot` | `true` | include center aiming dot |
| `-color color` | `#00ff66` | reticle fill hex color (#RRGGBB) |
| `-gap gap` | `8` | center gap radius in pixels (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `18` | bar length or ring radius in pixels (> 0) |
| `-out file` |  | output transparent RGBA PNG file (required) |
| `-outline width` | `1.5` | contrast outline width in pixels (>= 0; 0 disables outline) |
| `-outline-color color` | `#000000` | contrast outline hex color (#RRGGBB) |
| `-size size` | `128` | output square size in pixels (16..1024) |
| `-style style` | `cross` | reticle style (cross, dot, circle, chevron, shotgun, sniper) |
| `-thickness thickness` | `3` | bar or stroke thickness in pixels (> 0) |

## kiln texdamage

Synthesize transparent-background impact decals (bullet hole, scorch, crack, slash, and splatter) with zero-border alpha falloff.

```sh
kiln texdamage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override (e.g. #33cc44) |
| `-intensity multiplier` | `1` | opacity and density multiplier in (0..2\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output transparent RGBA PNG file (required) |
| `-radius radius` | `0.75` | normalized decal spread radius in (0.1..0.95\] |
| `-seed seed` | `1` | deterministic integer seed |
| `-size size` | `256` | square decal size in pixels (32..2048) |
| `-style style` | `bullet` | damage decal style (bullet, scorch, crack, slash, splatter) |

## kiln texminimap

Render a top-down 2D game minimap and topographic contour map from a grayscale heightmap.

```sh
kiln texminimap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contours bands` | `10` | number of topographic contour bands in \`\[0..64\]\` (\`0\` disables) |
| `-grid divisions` |  | tactical map grid divisions in \`\[0..32\]\` (\`0\` disables) |
| `-height-scale scale` | `16` | relief gradient height scale (> 0) |
| `-hillshade strength` | `0.55` | directional sun relief shading strength in \`\[0..1\]\` |
| `-in file` |  | input grayscale heightmap PNG/JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit opaque RGBA PNG minimap file (required) |
| `-style style` | `topo` | cartography style (topo, parchment, tactical or satellite) |
| `-sun-azimuth azimuth` | `315` | sun light azimuth in degrees (\`315\` = NW) |
| `-water-level threshold` | `0.25` | sea-level elevation threshold in \`\[0..1\]\` |

## kiln texbrickwall

Synthesize seamless procedural multi-bond brick wall PBR albedo, height, roughness, and mask textures.

```sh
kiln texbrickwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.03` | edge smoothness and bevel width (0..0.2) |
| `-bond bond` | `running` | masonry bond pattern (running, flemish, stack, herringbone, basketweave, ashlar) |
| `-color1 #RRGGBB` | `#a84a32` | primary brick #RRGGBB hex color |
| `-color2 #RRGGBB` | `#6d2e1f` | secondary brick #RRGGBB hex color |
| `-cols cols` | `4` | brick grid cols across X (1..128) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary PBR output mode (albedo, height, roughness, mask) |
| `-mortar thickness` | `0.04` | mortar joint thickness (0..0.3) |
| `-mortar-color #RRGGBB` | `#b8b2a6` | mortar joint #RRGGBB hex color |
| `-o file` |  | primary output PNG file (required) |
| `-offset offset` | `0.5` | running bond row stagger offset (0..1) |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-mask file` |  | optional companion brick-vs-mortar mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `8` | brick grid rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear strength` | `0.25` | surface chipping and weathering strength (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texwoodplank

Synthesize seamless procedural wood plank, floorboard, decking, parquet, chevron, and shipdeck PBR maps.

```sh
kiln texwoodplank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.02` | plank edge bevel width (0..0.15) |
| `-color1 #RRGGBB` | `#c69258` | primary earlywood #RRGGBB hex color |
| `-color2 #RRGGBB` | `#7b4b24` | secondary latewood #RRGGBB hex color |
| `-cols columns` | `2` | plank columns across X (1..32) |
| `-gap width` | `0.025` | plank seam width (0..0.15) |
| `-gap-color #RRGGBB` | `#24160c` | plank seam or caulk #RRGGBB hex color |
| `-grain contrast` | `1` | wood ring and fiber contrast (0..2) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots intensity` | `0.3` | wood knot density and intensity (0..1) |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-nails` |  | add recessed nail-head or wood-plug dots near plank ends |
| `-o file` |  | output primary wood plank PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale plank-vs-seam mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pattern pattern` | `staggered` | plank layout pattern (staggered, decking, parquet, chevron, shipdeck) |
| `-rows rows` | `8` | plank rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texmetalplate

Synthesize seamless procedural industrial treadplate, riveted armor, sci-fi hull panels, corrugated metal, and walkway grate PBR textures.

```sh
kiln texmetalplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#7a848e` | base metallic #RRGGBB hex color |
| `-cols columns` | `4` | integer panel/pattern columns across X (1..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, metallic) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-metallic file` |  | optional grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-pattern pattern` | `riveted` | metal plate pattern (treadplate, riveted, scifi, corrugated, grate) |
| `-rivets` |  | add raised perimeter dome rivets (defaults to true when -pattern riveted) |
| `-rows rows` | `4` | integer panel/pattern rows across Y (1..64) |
| `-rust amount` | `0.15` | oxidation and rust weathering amount (0..1) |
| `-rust-color #RRGGBB` | `#8c3d1e` | rust oxidation #RRGGBB hex color |
| `-scratches intensity` | `0.25` | brushed metal and micro-scratch wear intensity (0..1) |
| `-seam width` | `0.025` | panel seam groove width (0..0.15) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texcobblestone

Synthesize seamless procedural cobblestone, flagstone, fan-paver, ashlar, and riverstone PBR street textures.

```sh
kiln texcobblestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#8e8a82` | primary stone #RRGGBB hex color |
| `-color2 #RRGGBB` | `#5b5852` | secondary stone #RRGGBB hex color |
| `-gap width` | `0.08` | mortar joint width (0..0.3) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-jitter amount` | `0.75` | Voronoi and stone irregularity amount (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-mortar-color #RRGGBB` | `#3b3730` | recessed mortar #RRGGBB hex color |
| `-moss moss` |  | green moss growth inside mortar crevices (0..1) |
| `-o file` |  | primary output texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion stone-vs-joint mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-pattern pattern` | `cobble` | paving pattern (cobble, flagstone, fan, ashlar, riverstone) |
| `-roundness rounding` | `0.5` | stone crown dome and bevel rounding (0..1) |
| `-scale count` | `8` | tile cell grid count for seamless tiling (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texfoliagecard

Synthesize procedural game foliage cards (branch, fern, grass, pine, vine) with albedo, alpha dilation, mask, normal, and translucency maps.

```sh
kiln texfoliagecard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#2d5a27` | base leaf hex RGB color (e.g. #2d5a27) |
| `-color2 color` | `#72a83c` | tip leaf hex RGB color (e.g. #72a83c) |
| `-density density` | `1` | leaf/blade count density multiplier (0.2..2) |
| `-dilate pixels` | `4` | RGB edge dilation pixels into transparent areas for mipmap fringe prevention (0..16) |
| `-height height` | `512` | output foliage card height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `branch` | foliage card kind (branch, fern, grass, pine, vine) |
| `-mode mode` | `albedo` | primary output channel mode (albedo, mask, normal, translucency) |
| `-o file` |  | primary output foliage card PNG file (required) |
| `-out-mask file` |  | optional companion opacity mask PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-translucency file` |  | optional companion translucency mask PNG file |
| `-seed seed` | `1` | deterministic RNG seed |
| `-stem-color color` | `#5a4228` | woody stem hex RGB color (e.g. #5a4228) |
| `-width width` | `512` | output foliage card width in pixels (16..4096) |

## kiln texroofing

Synthesize seamless procedural terracotta, slate, scallop, wood shake, and thatch roofing PBR texture sets.

```sh
kiln texroofing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary tile #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary tile #RRGGBB hex color (defaults to style palette) |
| `-cols columns` | `8` | tile or shingle columns across X (1..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-moss amount` | `0.1` | moss and lichen overlap weathering amount (0..1) |
| `-moss-color #RRGGBB` | `#4A6132` | moss and lichen #RRGGBB hex color |
| `-o file` |  | output primary roofing texture PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-mask file` |  | optional tile-vs-seam mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-rows rows` | `8` | tile or shingle rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `terracotta` | roofing tile style (terracotta, slate, scallop, shake, thatch) |
| `-wear variation` | `0.2` | surface chipping and weathering variation (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texchainmail

Synthesize seamless procedural chainmail, Japanese kusari, brigandine, and scale-mail PBR textures.

```sh
kiln texchainmail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color color` | `#221D1A` | backing leather or cloth hex RGB color (e.g. #221D1A) |
| `-cols columns` | `12` | ring or scale repeat columns (1..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#B8C0C8` | base metal hex RGB color (e.g. #B8C0C8) |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, height, metallic, roughness, mask) |
| `-o file` |  | primary output chainmail texture PNG file (required) |
| `-out-height file` |  | optional auxiliary seamless heightmap PNG file |
| `-out-mask file` |  | optional auxiliary opacity/cutout mask PNG file |
| `-out-metallic file` |  | optional auxiliary metallic map PNG file |
| `-out-roughness file` |  | optional auxiliary roughness map PNG file |
| `-pattern pattern` | `european` | armor weave pattern (european, japanese, scale, brigandine, ringmesh) |
| `-rows rows` | `12` | ring or scale repeat rows (1..64) |
| `-rust amount` | `0.1` | rust and tarnish weathering amount (0..1) |
| `-rust-color color` | `#8B421E` | rust and oxidation hex RGB color (e.g. #8B421E) |
| `-seed seed` | `1` | deterministic integer seed |
| `-transparent` |  | emit transparent alpha (A=0) in open gaps between rings for alpha-cutout armor |
| `-width width` | `512` | output texture width in pixels (16..4096) |
| `-wire ratio` | `0.24` | wire or ring thickness ratio (0.1..0.45) |

## kiln texstainedglass

Synthesize procedural Gothic rose window, lancet, diamond quarry, Voronoi mosaic, and arcane stained-glass PBR textures.

```sh
kiln texstainedglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lead thickness` | `0.04` | lead came line thickness (0.01..0.15) |
| `-lead-color color` | `#1c1e22` | hex RGB color for lead cames (e.g. #1c1e22) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, emissive, roughness, mask) |
| `-o file` |  | output stained-glass PNG file (required) |
| `-out-emissive file` |  | optional companion backlit emissive PNG file |
| `-out-mask file` |  | optional companion glass-vs-lead opacity mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-palette palette` | `cathedral` | jewel-tone glass color palette (cathedral, royal, arcane, warm, ice) |
| `-pattern pattern` | `rose` | stained-glass layout pattern (rose, lancet, diamond, mosaic, arcane) |
| `-petals petals` | `12` | radial symmetry petals for rose and arcane (4..24) |
| `-scale scale` | `8` | cell grid density scale for diamond and mosaic (2..64) |
| `-seed seed` | `1` | deterministic integer seed for pane colors and glass mottle |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texcircuitry

Synthesize seamless procedural sci-fi PCB, cyberpunk glowing traces, IC chip pads, and alien circuitry PBR textures.

```sh
kiln texcircuitry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` |  | optional substrate #RRGGBB hex color override |
| `-chips packages` | `4` | number of IC chip packages (0..16) |
| `-density density` | `0.7` | trace fill density (0.2..1) |
| `-grid count` | `24` | routing grid cell count (8..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, emissive, height, metallic) |
| `-o file` |  | output circuitry texture PNG file for -mode (required) |
| `-out-emissive file` |  | optional companion emissive mask PNG file |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-metallic file` |  | optional companion metallic mask PNG file |
| `-pad-color #RRGGBB` |  | optional via pad #RRGGBB hex color override |
| `-seed seed` | `42` | deterministic routing and chip layout seed |
| `-style style` | `pcb` | circuitry visual style (pcb, cyberpunk, gold, blueprint, alien) |
| `-trace-color #RRGGBB` |  | optional conductive trace #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texmarbletile

Synthesize seamless procedural palace marble tile, checkerboard ballroom, octagon-dot, hex mosaic, and veined travertine PBR textures.

```sh
kiln texmarbletile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#F3EFE8` | primary marble slab #RRGGBB hex color |
| `-color2 #RRGGBB` | `#23262C` | secondary/alternating marble slab #RRGGBB hex color |
| `-cols columns` | `4` | tile columns across X (1..64) |
| `-grout fraction` | `0.02` | grout seam width fraction (0.005..0.1) |
| `-grout-color #RRGGBB` | `#6E6A63` | grout seam #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary marble tile texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion tile-vs-grout mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pattern pattern` | `checker` | tile layout pattern (checker, grid, octagon, hex, brick) |
| `-rows rows` | `4` | tile rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed for per-tile vein rotation and tonal variation |
| `-vein-color #RRGGBB` | `#8C8984` | mineral vein #RRGGBB hex color |
| `-veins intensity` | `1` | marble veining intensity (0..2; 0 disables veins) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texparquet

Synthesize seamless procedural luxury hardwood parquet (Versailles, herringbone, basketweave, chevron, star-inlay) PBR textures.

```sh
kiln texparquet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#B8844E` | primary hardwood hex RGB color (#RRGGBB) |
| `-color2 color` | `#6E4427` | secondary contrasting hardwood hex RGB color (#RRGGBB) |
| `-gap width` | `0.015` | joint seam width in tile units (0.005..0.08) |
| `-gap-color color` | `#24160D` | joint seam hex RGB color (#RRGGBB) |
| `-gloss factor` | `0.65` | varnish polish factor affecting roughness (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output parquet texture PNG file (required) |
| `-out-height file` |  | optional extra output PNG file for grayscale heightmap |
| `-out-mask file` |  | optional extra output PNG file for wood-vs-seam mask |
| `-out-roughness file` |  | optional extra output PNG file for grayscale roughness map |
| `-pattern pattern` | `versailles` | parquet layout pattern (versailles, herringbone, basketweave, chevron, star) |
| `-scale count` | `4` | tile repeat count across texture (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texgravel

Synthesize seamless procedural crushed gravel, river pebble, railway ballast, volcanic scree, and beach shingle PBR maps.

```sh
kiln texgravel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary stone #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary stone #RRGGBB hex color (defaults to style palette) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary gravel PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale stone-vs-soil mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale density` | `12` | primary stone grid density across tile (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-soil-color #RRGGBB` |  | substrate soil or sand #RRGGBB hex color (defaults to style palette) |
| `-style style` | `crushed` | gravel surface style (crushed, river, ballast, scree, shingle) |
| `-wet wetness` |  | surface wetness darkening albedo and lowering roughness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texmoss

Synthesize seamless procedural forest cushion moss, lichen crust, clover turf, swamp peat, and ruin stone moss PBR maps.

```sh
kiln texmoss [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#3d362d` | underlying soil or stone #RRGGBB hex color |
| `-coverage density` | `0.75` | moss growth density over substrate (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-moss-color1 #RRGGBB` | `#5a8a32` | primary sunlit moss #RRGGBB hex color |
| `-moss-color2 #RRGGBB` | `#294a1a` | secondary shaded moss #RRGGBB hex color |
| `-o file` |  | output primary moss texture PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale moss-coverage splatmask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale frequency` | `8` | noise and colony spatial frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `cushion` | moss surface style (cushion, lichen, clover, swamp, ruin) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texdirt

Synthesize seamless procedural forest loam, cracked clay, plowed farmland, dusty trail, and red clay PBR maps.

```sh
kiln texdirt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#6d4e35` | primary topsoil #RRGGBB hex color |
| `-color2 #RRGGBB` | `#3b281a` | secondary dark soil or crevice #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary dirt PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale clod/plate/pebble mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pebbles density` | `0.25` | embedded small pebble density (0..1) |
| `-scale frequency` | `8` | primary soil, crack, or furrow frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `loam` | dirt terrain style (loam, cracked, plowed, trail, redclay) |
| `-wet wetness` |  | soil moisture and mud wetness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texasphalt

Synthesize seamless procedural urban asphalt, cracked tarmac, highway, dashed, crosswalk, and wet puddle PBR maps.

```sh
kiln texasphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#3a3d42` | base asphalt #RRGGBB hex color |
| `-cracks density` | `0.25` | Voronoi fissure road crack density (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary asphalt PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale paint-marking and puddle mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-paint-color #RRGGBB` | `#e6e2d5` | road marking paint #RRGGBB hex color |
| `-puddles coverage` |  | rain puddle wet coverage (0..1) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `weathered` | road surface style (fresh, weathered, highway, dashed, crosswalk) |
| `-wear intensity` | `0.3` | paint chipping and tire-track wear intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texterrazzo

Synthesize seamless procedural Venetian, modern, dark, pastel, and brass-inlay terrazzo PBR textures.

```sh
kiln texterrazzo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional #RRGGBB hex override for cement binder color |
| `-chip-scale scale` | `1` | stone chip size scale multiplier (0.4..2.5) |
| `-density density` | `1` | stone chip scatter density multiplier (0.2..2) |
| `-grid count` | `2` | brass divider strip panel count per tile axis for brass style (1..16) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion chip-vs-binder mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `venetian` | terrazzo style (venetian, modern, dark, pastel, brass) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texwallpaper

Synthesize seamless procedural embossed interior wallpaper PBR maps (damask, artdeco, stripes, seigaiha, trellis).

```sh
kiln texwallpaper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-age intensity` |  | antique yellowing, damp stain, and wear intensity (0..1) |
| `-bg-color #RRGGBB` | `#263c35` | base paper #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, metallic) |
| `-o file` |  | output primary wallpaper PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-metallic file` |  | optional extra grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pattern pattern` | `damask` | wallpaper motif pattern (damask, artdeco, stripes, seigaiha, trellis) |
| `-pattern-color #RRGGBB` | `#c9a45c` | embossed motif #RRGGBB hex color |
| `-scale count` | `4` | motif tile repeat count (1..32) |
| `-seed seed` | `1` | deterministic integer seed for fiber grain and aging |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texdenim

Synthesize seamless procedural denim twill, duck canvas, ripstop cloth, herringbone tweed, and burlap PBR maps.

```sh
kiln texdenim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary woven textile PNG file (required) |
| `-out-height file` |  | optional extra grayscale weave heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale warp/weft or yarn/gap mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale frequency` | `32` | thread repeat frequency across the tile (4..256) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `denim` | woven textile style (denim, canvas, ripstop, tweed, burlap) |
| `-warp-color #RRGGBB` |  | warp yarn #RRGGBB hex color (defaults per style) |
| `-wear intensity` | `0.2` | stonewash fading and fuzz distress intensity (0..1) |
| `-weft-color #RRGGBB` |  | weft yarn #RRGGBB hex color (defaults per style) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texceramic

Synthesize seamless procedural glazed ceramic tile PBR albedo, height, roughness, and mask textures.

```sh
kiln texceramic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#edf2f4` | primary glazed ceramic #RRGGBB hex color |
| `-color2 #RRGGBB` | `#2e6f8e` | secondary ceramic glaze or motif #RRGGBB hex color |
| `-cols cols` | `4` | tile grid cols across X (1..128) |
| `-grout width` | `0.035` | grout seam width (0.01..0.15) |
| `-grout-color #RRGGBB` | `#c8c4bc` | recessed grout #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary PBR output mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-mask file` |  | optional companion tile-vs-grout mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `8` | tile grid rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `subway` | ceramic tile style (subway, mosaic, zellige, scallop, azulejo) |
| `-wear wear` | `0.1` | grout grime and glaze crazing wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texknit

Synthesize seamless procedural wool sweater knit (stockinette, rib, cable, nordic) and wicker basketweave PBR textures.

```sh
kiln texknit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#9e382e` | primary yarn or reed hex RGB color (e.g. #9e382e) |
| `-color2 color` | `#efe6d5` | secondary/accent yarn or weft hex RGB color (e.g. #efe6d5) |
| `-cols cols` | `16` | horizontal stitch repeat cols across the tile (2..128) |
| `-fuzz amount` | `0.35` | yarn micro-fiber fuzz and ply twist amount (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional companion seamless heightmap PNG file |
| `-out-mask file` |  | optional companion yarn-loop-vs-gap mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `16` | vertical stitch repeat rows across the tile (2..128) |
| `-seed seed` | `1` | deterministic integer seed for yarn fuzz and dye variation |
| `-style style` | `stockinette` | knit or weave style (stockinette, rib, cable, nordic, wicker) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texhologram

Synthesize procedural sci-fi hologram scanline, hex energy shield, HUD radar, matrix data-stream, and wiregrid textures.

```sh
kiln texhologram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#FF3DF0` | secondary highlight and glitch #RRGGBB hex RGB \`color\` |
| `-color #RRGGBB` | `#00E5FF` | primary hologram #RRGGBB hex RGB \`color\` |
| `-density density` | `1` | line, cell, or column density multiplier (0.2..2.5) |
| `-glitch intensity` | `0.2` | horizontal scanline tear and chromatic aberration intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `rgba` | primary output mode (rgba, emissive, alpha) |
| `-o file` |  | primary output hologram texture PNG file (required) |
| `-out-alpha file` |  | optional auxiliary grayscale opacity/energy mask PNG file |
| `-out-emissive file` |  | optional auxiliary opaque bloom-ready emissive PNG file |
| `-phase phase` |  | animation scroll and pulse phase (0..1) |
| `-seed seed` | `1` | deterministic integer seed for glitch bands, glyphs, and impact ripples |
| `-style style` | `scanline` | hologram style (scanline, shield, hud, matrix, wiregrid) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texcarbon

Synthesize seamless procedural 2x2 twill carbon fiber, plain weave, Kevlar aramid, forged marbled carbon, and hex tech-mesh PBR textures.

```sh
kiln texcarbon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clearcoat level` | `0.8` | glossy resin clearcoat level (0..1) |
| `-color1 color` |  | optional primary carbon tow hex RGB color override (default #1A1D22) |
| `-color2 color` |  | optional secondary sheen or Kevlar accent hex RGB color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, height, roughness, anisotropy) |
| `-o file` |  | primary output carbon texture PNG file (required) |
| `-out-anisotropy file` |  | optional auxiliary anisotropy direction-angle map PNG file |
| `-out-height file` |  | optional auxiliary seamless heightmap PNG file |
| `-out-roughness file` |  | optional auxiliary roughness map PNG file |
| `-scale scale` | `16` | weave or flake repeat scale (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `twill` | carbon composite style (twill, plain, kevlar, forged, hexmesh) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texsandstone

Synthesize procedural seamless stratified desert sandstone, red canyon cliff, Egyptian masonry, badlands, and columnar cliff PBR textures.

```sh
kiln texsandstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#c86d3b` | primary hex RGB mineral color (e.g. #c86d3b) |
| `-color2 color` | `#e2b07a` | secondary hex RGB mineral color (e.g. #e2b07a) |
| `-erosion intensity` | `0.45` | wind-warp and vertical fracture intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output sandstone PNG file (required) |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion hard-strata vs crevice mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-seed seed` | `1` | deterministic integer seed for geological strata and crack variation |
| `-strata count` | `10` | horizontal sedimentary layer frequency count (3..24) |
| `-style style` | `canyon` | sandstone geological style (canyon, desert, blocks, badlands, cliff) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texwarning

Synthesize seamless procedural industrial hazard stripes, chevrons, caution borders, radiation decals, and sci-fi airlock PBR maps.

```sh
kiln texwarning [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#f2b705` | primary safety hazard #RRGGBB hex color |
| `-color2 #RRGGBB` | `#1c1e21` | secondary contrast #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, roughness, metallic, mask) |
| `-o file` |  | output primary hazard warning PNG file (required) |
| `-out-mask file` |  | optional extra grayscale stripe pattern mask PNG file |
| `-out-metallic file` |  | optional extra grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-seed seed` | `1` | deterministic integer seed for paint chipping and scuff variation |
| `-stripes count` | `6` | stripe repeat count per tile (2..24) |
| `-style style` | `stripes` | hazard layout style (stripes, chevron, border, radiation, airlock) |
| `-wear intensity` | `0.3` | chipped paint and scuffing intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texslate

Synthesize seamless procedural cleaved slate, hexagonal basalt, shale cliff, obsidian, and slate tile PBR textures.

```sh
kiln texslate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary rock #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary rock #RRGGBB hex color (defaults to style palette) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary slate texture PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-mask file` |  | optional shelf-vs-crevice mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-scale frequency` | `8` | fracture or column spatial frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness sharpness` | `0.7` | cleavage step and facet sharpness (0..1) |
| `-style style` | `cleaved` | dark rock and slate style (cleaved, basalt, shale, obsidian, tiles) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texmetalgrid

Synthesize seamless procedural chain-link fence, perforated steel, expanded diamond mesh, industrial bar grating, and hex grille PBR maps.

```sh
kiln texmetalgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #RRGGBB` | `#B4BCC4` | base steel #RRGGBB hex color |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary metal grid PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale cutout opacity mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-rust amount` | `0.1` | rust weathering amount on steel strands (0..1) |
| `-rust-color #RRGGBB` | `#8C4420` | rust weathering #RRGGBB hex color |
| `-scale frequency` | `10` | periodic cell repeat frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `chainlink` | metal grid style (chainlink, perforated, expanded, grating, hexgrille) |
| `-thickness ratio` | `0.22` | wire or bar thickness ratio (0.08..0.45) |
| `-transparent` | `true` | emit transparent alpha (A=0) in open holes for alpha-cutout fences and catwalks |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texpebble

Synthesize seamless procedural river pebbles, zen garden stones, mosaic courtyard paving, beach shingle, and wet stream cobbles PBR textures.

```sh
kiln texpebble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.55` | per-pebble color and mineral variation (0..1) |
| `-density density` | `0.78` | pebble packing density (0.1..1) |
| `-grout-depth depth` | `0.65` | recessed sand/mortar bed depth (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary pebble texture PNG file (required) |
| `-out-albedo file` |  | optional companion albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `river` | pebble surface preset (river, zen, mosaic, beach, stream) |
| `-roundness roundness` | `0.75` | pebble silhouette and crown roundness (0..1) |
| `-scale scale` | `1` | tiling scale multiplier (0.25..4) |
| `-seed seed` | `42` | deterministic integer seed for pebble placement and mineral variation |
| `-wetness wetness` | `0.3` | surface wetness and specular sheen (0..1; uses preset default when omitted) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texthatch

Synthesize seamless procedural straw, palm, mossy reed, Japanese kayabuki, and woven grass thatch PBR textures.

```sh
kiln texthatch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-moss-amount amount` | `0.25` | damp moss growth amount along seams (0..1) |
| `-o file` |  | output primary thatch texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `straw` | thatch material preset (straw, palm, mossy, kayabuki, woven) |
| `-scale scale` | `1` | tiling pattern scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for stalk variation and weathering |
| `-stalk-density density` | `1` | stalk, reed, or leaflet packing density (0.25..4) |
| `-tiers tiers` | `4` | horizontal bundle courses or twine tiers across Y (1..32) |
| `-weathering weathering` | `0.35` | sun-bleaching and age weathering factor (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texstucco

Synthesize seamless procedural Mediterranean lime plaster, Tuscan terracotta stucco, desert adobe clay, weathered render, and Venetian marmorino PBR textures.

```sh
kiln texstucco [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks crack` | `0.25` | hairline and shrinkage crack density (0..1) |
| `-grit grit` | `0.4` | fine mineral sand grit intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary stucco texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `mediterranean` | stucco material preset (mediterranean, tuscan, adobe, weathered, venetian) |
| `-scale scale` | `4` | spatial pattern repeat scale (0.5..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-trowel strength` | `0.5` | hand-trowel sweep relief strength (0..1) |
| `-weathering weathering` | `0.3` | patina, staining, and flaking weathering intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texbamboo

Synthesize seamless procedural bamboo stalk, woven basketry, tropical green, smoked slat, and Japanese fence PBR textures.

```sh
kiln texbamboo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fiber-strength intensity` | `0.55` | longitudinal vascular fiber grain intensity (0..1) |
| `-gloss factor` | `0.65` | natural waxy silica sheen factor (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-node-freq frequency` | `3` | horizontal bamboo node ring frequency per tile (1..12) |
| `-o file` |  | output primary bamboo texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-poles int` | `8` | vertical bamboo poles or weave repeats across X (2..32) |
| `-preset preset` | `stalks` | bamboo surface preset (stalks, woven, green, smoked, fence) |
| `-seed seed` | `1` | deterministic integer seed for pole variation and fiber detail |
| `-weathering intensity` | `0.25` | age mottling, sun-bleach, and patina intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texshingle

Synthesize seamless procedural cedar wood shake, Victorian fish-scale, asphalt, mossy cabin, and diamond slate roof shingle PBR textures.

```sh
kiln texshingle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `6` | shingle columns across X (2..64) |
| `-grain-strength intensity` | `0.65` | wood grain, mineral grit, or slate cleavage intensity (0..1.5) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-moss-amount amount` | `0.2` | damp moss and lichen growth amount under overhangs (0..1) |
| `-o file` |  | output primary shingle texture PNG file (required) |
| `-out-albedo file` |  | optional companion albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-overlap overlap` | `0.35` | course overhang overlap fraction (0.05..0.75) |
| `-preset preset` | `cedar` | shingle material and geometry preset (cedar, fishscale, asphalt, mossy, diamond) |
| `-rows rows` | `8` | shingle course rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed for shingle variation |
| `-weathering amount` | `0.35` | surface aging, fading, and edge wear amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texbone

Synthesize seamless procedural weathered bone, polished ivory, porous marrow, mineralized fossil, and catacomb ossuary PBR textures.

```sh
kiln texbone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aging level` | `0.45` | weathering patina and crevice stain level (0..1) |
| `-crack-density density` | `0.45` | desiccation crack or mineral vein density (0..1) |
| `-gloss level` | `0.3` | surface polish and sheen level (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output bone PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-porosity level` | `0.35` | cortical pitting and trabecular pore level (0..1) |
| `-preset preset` | `weathered` | bone material preset (weathered, ivory, porous, fossil, ossuary) |
| `-scale scale` | `1` | feature tiling scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for bone grain, cracks, and layout |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texcoral

Synthesize seamless procedural tropical brain-coral, honeycomb star-coral, bleached reef limestone, living reef crust, and bioluminescent deep-sea coral PBR textures.

```sh
kiln texcoral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.5` | colony pigment hue and patch variation (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output coral PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pore-depth depth` | `0.55` | calcareous pore, septa, and valley recess depth (0..1) |
| `-preset preset` | `brain` | coral biological preset (brain, honeycomb, bleached, reef, biolum) |
| `-ridge-freq frequency` | `1` | labyrinth ridge and corallite frequency multiplier (0.25..4) |
| `-scale scale` | `1` | overall seamless tiling scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for coral colony variation |
| `-wetness wetness` | `0.45` | marine moisture sheen wetness lowering roughness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texfeather

Synthesize seamless procedural overlapping hawk, peacock, swan, raven, and parrot plumage PBR textures.

```sh
kiln texfeather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barb-density density` | `0.65` | angled barb striation density (0..1) |
| `-cols cols` | `4` | overlapping feather cols across the tile (2..32) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-iridescence strength` | `0.5` | structural iridescence and sheen strength (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output feather PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-overlap overlap` | `0.55` | imbricated feather overlap factor (0..1) |
| `-preset preset` | `hawk` | plumage species preset (hawk, peacock, swan, raven, parrot) |
| `-rows rows` | `6` | overlapping feather rows across the tile (2..32) |
| `-seed seed` | `1` | deterministic integer seed for feather jitter, barring, and barb variation |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln textartan

Synthesize seamless procedural Scottish Highland wool tartan, buffalo-check flannel, Black Watch clan plaid, estate tweed, and picnic gingham PBR textures.

```sh
kiln textartan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fuzz intensity` | `0.35` | brushed wool nap and fiber fuzz intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output tartan PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-preset preset` | `royal` | tartan plaid preset (royal, flannel, blackwatch, tweed, gingham) |
| `-scale count` | `2` | full sett repeat count across the tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for yarn slub, nap, and wear variation |
| `-thread-count repeat` | `64` | warp and weft threads per sett repeat (16..256) |
| `-wear amount` | `0.15` | surface abrasion and dye fade amount (0..1) |
| `-weave-depth depth` | `0.55` | twill or plain-weave micro-relief depth (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texvelvet

Synthesize seamless procedural crushed velvet, tufted Victorian upholstery, embossed Baroque damask, corduroy velveteen, and theater-curtain drape PBR textures.

```sh
kiln texvelvet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crush-amount amount` | `0.65` | swirling crushed nap patch amount (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary velvet PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-pile-strength strength` | `0.75` | velvet pile depth and micro-fuzz strength (0..1) |
| `-preset preset` | `crushed` | velvet fabric preset (crushed, tufted, damask, corduroy, curtain) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..16) |
| `-seed seed` | `1` | deterministic integer seed for nap and fiber variation |
| `-sheen sheen` | `0.7` | grazing anisotropic velvet sheen intensity (0..1) |
| `-tuft-count count` | `4` | diamond tuft button grid repeat count (1..16) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texlace

Synthesize seamless procedural Chantilly floral, Gothic spiderweb, crochet doily, gold filigree, and sheer curtain lace PBR textures.

```sh
kiln texlace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-motif-density density` | `0.55` | embroidered medallion and scroll density (0..1) |
| `-net-density density` | `0.55` | backing tulle and lattice net density (0..1) |
| `-o file` |  | output lace PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `chantilly` | lace fabric preset (chantilly, gothic, crochet, filigree, curtain) |
| `-scale scale` | `1` | pattern repeat scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for thread tension and wear variation |
| `-thread-thickness thickness` | `0.5` | thread and cordonnet thickness (0.1..1) |
| `-wear wear` | `0.15` | fraying, aging, and patina wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texfelt

Synthesize seamless procedural billiard baize, architectural acoustic wool, nomadic yurt wool, craft needle-felt, and vintage fur-felt PBR textures.

```sh
kiln texfelt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fiber-density density` | `0.65` | entangled wool fiber density (0..1) |
| `-fuzz fuzz` | `0.55` | surface micro-nap and velvety fuzz (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output felt PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale height/displacement PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-pilling pilling` | `0.25` | raised wool nub and fiber clump pilling (0..1) |
| `-preset preset` | `baize` | felt material preset (baize, acoustic, yurt, craft, hat) |
| `-scale scale` | `1` | fiber and mottling tiling scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for fiber layout and wear variation |
| `-wear wear` | `0.3` | chalk, ball-track, brushed sheen, or mottling wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texsuede

Synthesize seamless procedural brushed buckskin suede, nubuck leather, charcoal Alcantara microsuede, saddle-stitched suede panels, and distressed tactical suede PBR textures.

```sh
kiln texsuede [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain-scale scale` | `1` | micro-fiber suede grain frequency scale (0.25..4) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-nap-strength strength` | `0.55` | brushed directional nap cloud strength (0..1) |
| `-o file` |  | primary output suede PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `buckskin` | suede material preset (buckskin, nubuck, alcantara, stitched, distressed) |
| `-scale scale` | `4` | directional nap cloud and panel repeat scale (0.5..16) |
| `-scuff-amount amount` | `0.35` | scuff streak and burnished wear amount (0..1) |
| `-seed seed` | `1` | deterministic integer seed for nap, scuff, and panel variation |
| `-stitching intensity` | `0.5` | recessed seam and saddle-stitching intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texcork

Synthesize seamless procedural pressed corkboard, natural wine-stopper cork, smoked acoustic cork, raw cork-oak bark, and hexagonal cork tile PBR textures.

```sh
kiln texcork [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.5` | per-granule and per-tile tonal variation (0..1) |
| `-grain-size size` | `1` | cork granule or bark plate size multiplier (0.25..4) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output cork texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pore-depth depth` | `0.55` | lenticel pore, binder crevice, and fissure depth (0..1) |
| `-preset preset` | `board` | cork material preset (board, natural, smoked, raw, tiled) |
| `-scale scale` | `1` | pattern tiling frequency scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for cork granule and pore layout |
| `-wear wear` | `0.25` | pin-hole, scuff, lichen, and chamfer wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texchevron

Synthesize seamless procedural chevron oak parquet, industrial safety barrier, veined marble tile, woven textile, and sci-fi armor PBR textures.

```sh
kiln texchevron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `45` | chevron V-seam slant degrees (15..75) |
| `-bevel-width width` | `0.04` | seam and chamfer bevel width fraction (0..0.25) |
| `-cols count` | `4` | number of chevron V-column pairs across U count (1..32) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output chevron PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `parquet` | chevron material preset (parquet, safety, marble, fabric, scifi) |
| `-rows count` | `8` | number of chevron strips along V count (1..64) |
| `-seed seed` | `1` | deterministic integer seed for grain, veining, and wear variation |
| `-wear intensity` | `0.25` | scuff, chipping, and aging wear intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texfoam

Synthesize seamless procedural acoustic wedge foam, ocean seafoam, styrofoam beads, open-cell sponge, and tactical EVA foam PBR textures.

```sh
kiln texfoam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-density density` | `1` | bubble, bead, or pore density multiplier (0.25..4) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output foam PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-pore-depth depth` | `0.5` | pore, seam, or tread relief depth (0..1) |
| `-preset preset` | `acoustic` | foam material preset (acoustic, seafoam, styrofoam, sponge, eva) |
| `-ridge-count count` | `4` | acoustic wedge or EVA diamond tread count (1..16) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for cellular and noise variation |
| `-wear wear` | `0.15` | surface scuffing, compression, and aging wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texsatin

Synthesize seamless procedural bridal champagne silk satin, draped crimson gown satin, kimono brocade, shot-silk taffeta, and quilted satin PBR textures.

```sh
kiln texsatin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fold-depth depth` | `0.55` | drape fold and pillow puff depth (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary satin PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale displacement/height map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `champagne` | silk satin material preset (champagne, crimson, kimono, shotsilk, quilted) |
| `-quilt-size count` | `6` | diamond quilt or kimono motif cell count per tile (2..24) |
| `-scale scale` | `1` | drape and motif tiling scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for drape and weave variation |
| `-sheen sheen` | `0.75` | directional silk luster and specular sheen (0..1) |
| `-thread-density density` | `96` | satin warp/weft thread density per tile (16..512) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texpaisley

Synthesize seamless procedural Kashmiri silk, bandana cotton, Victorian brocade, bohemian indigo linen, and 1970s velvet paisley PBR maps.

```sh
kiln texpaisley [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic-accent intensity` | `0.35` | metallic gold thread sheen intensity (0..1) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-motif-density density` | `0.65` | paisley boteh and floral filler density (0..1) |
| `-o file` |  | output primary paisley PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `kashmir` | paisley textile preset (kashmir, bandana, brocade, indigo, psychedelic) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..4) |
| `-seed seed` | `1` | deterministic integer seed for paisley motif placement and variation |
| `-wear intensity` | `0.15` | fabric fading and fiber wear intensity (0..1) |
| `-weave-depth depth` | `0.5` | textile weave and nap relief depth (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texhoundstooth

Synthesize seamless procedural woven wool houndstooth, detective tweed, puppytooth suiting, Prince of Wales glen check, and upholstery PBR textures.

```sh
kiln texhoundstooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fuzz fuzz` | `0.35` | wool micro-fiber nap and slub fuzz (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output houndstooth PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `classic` | houndstooth fabric preset (classic, tweed, puppytooth, glencheck, upholstery) |
| `-scale scale` | `4` | houndstooth motif repeat scale per tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for yarn slubs, fiber fuzz, and wear |
| `-thread-count count` | `8` | warp/weft yarns per motif count (4..32) |
| `-wear wear` | `0.15` | fabric pilling and dye fading wear (0..1) |
| `-weave-depth depth` | `0.55` | yarn twill relief and crevice depth (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texdiamond

Synthesize seamless procedural industrial diamond-plate steel tread, checker-plate flooring, rusted deck, painted safety tread, and rubber mat PBR textures.

```sh
kiln texdiamond [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells count` | `8` | periodic tread cell repeat count per tile (1..64) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory, file prefix, or albedo PNG path for synthesized PBR maps (required) |
| `-preset preset` | `aluminum` | diamond-plate material preset (aluminum, steel, rusted, painted, rubber, fivebar) |
| `-relief relief` | `1` | normal map bump depth and height relief (0..2) |
| `-seed seed` | `42` | deterministic integer seed for scratches, grain, and weathering |
| `-size pixels` | `512` | square texture resolution pixels (16..4096) |
| `-wear contrast` | `0.35` | crest polish, paint-chip, grime, and rust contrast (0..1) |

## kiln texhoneycomb

Synthesize seamless procedural hexagonal honeycomb PBR textures (sci-fi armor, beeswax, vent grille, cyber conduits, aerospace foil, and ceramic hex tile).

```sh
kiln texhoneycomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.14` | cell wall bevel thickness (0.01..0.45) |
| `-cells columns` | `8` | hexagonal cell columns per tile (2..64) |
| `-depth depth` | `0.75` | cell cavity relief depth (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output albedo PNG file or base path prefix; writes albedo, normal, roughness, metallic, height, and ao PNGs (required) |
| `-preset preset` | `armor` | honeycomb material preset (armor, beeswax, vent, cyber, aerospace, tile) |
| `-seed seed` | `42` | deterministic integer seed for cell and micro-surface variation |
| `-size pixels` | `512` | output texture resolution in pixels (16..4096) |

## kiln texcopper

Synthesize seamless procedural hammered copper, verdigris oxidized roof sheets, riveted bronze plates, and brushed rose-copper PBR maps.

```sh
kiln texcopper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output albedo PNG file or base path prefix for PBR maps (required) |
| `-patina coverage` | `0.55` | verdigris oxidation coverage in \[0..1\] (uses preset default when omitted) |
| `-preset preset` | `verdigris` | copper material preset (verdigris, hammered, riveted, brushed, tarnished, roof) |
| `-roughness roughness` | `0.28` | base metal roughness in \[0..1\] (uses preset default when omitted) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..2048) |

## kiln texwoodgrain

Synthesize seamless procedural continuous timber woodgrain PBR textures with growth rings, knots, pores, medullary rays, and varnish.

```sh
kiln texwoodgrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots knots` | `2` | number of organic warped wood knots (0..6; uses preset default when omitted) |
| `-out file` |  | output albedo PNG file or path prefix for PBR maps (required) |
| `-preset preset` | `oak` | timber species preset (oak, walnut, pine, mahogany, driftwood, charred) |
| `-rings frequency` | `12` | growth ring frequency per tile (2..48; uses preset default when omitted) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (32..2048) |
| `-varnish smoothness` | `0.35` | clearcoat gloss smoothness (0..1; uses preset default when omitted) |

## kiln texstonewall

Synthesize seamless procedural castle ashlar, dry-stone, mossy dungeon, sandstone, basalt, and ruin masonry PBR textures.

```sh
kiln texstonewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mortar width` | `0.04` | mortar joint width fraction (0.005..0.25) |
| `-moss moss` |  | crevice moss growth factor (0..1; uses preset default when omitted) |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-preset preset` | `castle` | stone wall material preset (castle, drystone, dungeon, sandstone, basalt, ruin) |
| `-rows courses` | `6` | masonry courses per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-weathering weathering` | `0.25` | surface chipping and erosion weathering factor (0..1; uses preset default when omitted) |

## kiln texleaf

Synthesize seamless procedural fallen leaves, forest foliage, hedge canopy, tropical leaves, dead litter, and clover bed PBR textures.

```sh
kiln texleaf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `120` | leaf scatter density per tile (10..1000) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, height, ao) (required) |
| `-preset preset` | `autumn` | foliage surface preset (autumn, forest, hedge, tropical, dead, clover) |
| `-seed seed` | `42` | deterministic integer seed for leaf placement and color variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-veins veins` | `0.7` | leaf midrib and lateral veins normal relief strength (0..1) |
| `-wet wetness` | `0.25` | surface wetness and roughness reduction (0..1; uses preset default when omitted) |

## kiln texscifi

Synthesize seamless procedural sci-fi hull paneling, bulkhead plating, deck grating, cyberpunk conduits, and weathered starship PBR textures.

```sh
kiln texscifi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.035` | panel seam bevel width (0.002..0.25) |
| `-emissive` | `true` | generate emissive status strips, conduits, and indicator accents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (writes albedo/normal/roughness/metallic/height/ao/emissive PNGs) or \`.png\` file prefix (required) |
| `-panels density` | `4` | base panel grid subdivision density (1..32) |
| `-preset preset` | `hull` | sci-fi paneling material preset (hull, corridor, bulkhead, deck, cyber, weathered) |
| `-seed seed` | `1` | deterministic integer seed for panel layout, greebles, and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-wear intensity` | `0.25` | edge wear, scratches, and grime intensity (0..1; uses preset default when omitted) |

## kiln texcarbonfiber

Synthesize seamless procedural carbon-fiber composite PBR textures (twill, plain, forged, kevlar, dry, tinted).

```sh
kiln texcarbonfiber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells repeats` | `8` | weave or flake repeats per tile (2..64) |
| `-gloss glossiness` | `0.85` | clearcoat glossiness (0..1; uses preset default when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-preset preset` | `twill` | carbon-fiber composite preset (twill, plain, forged, kevlar, dry, tinted) |
| `-seed seed` | `42` | deterministic integer seed for fiber and flake variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-tint tint` | `charcoal` | clearcoat or resin tint (charcoal, red, blue, gold, green) |

## kiln texscale

Generate seamless procedural dragon, scale-mail armor, and koi fish scale PBR textures.

```sh
kiln texscale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `8` | overlapping scale columns across X (2..64) |
| `-height height` |  | output texture height in pixels (16..4096; defaults to -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, ao, height) |
| `-o file` |  | primary output scale texture PNG file (required) |
| `-out-albedo file` |  | optional companion seamless albedo PNG file |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-metallic file` |  | optional companion seamless grayscale metallic PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-overlap overlap` | `0.55` | imbricated scale overlap factor (0.1..0.9) |
| `-rows rows` | `10` | overlapping scale rows across Y (2..64) |
| `-seed seed` | `42` | deterministic integer seed for scale jitter, pigment, and micro-detail |
| `-size pixels` | `256` | square texture pixels (16..4096) when -width or -height is unset |
| `-style style` | `dragon` | scale material and geometry style (dragon, armor, koi) |
| `-wear intensity` | `0.35` | edge wear, patina, or organic mottling intensity (0..1) |
| `-width width` |  | output texture width in pixels (16..4096; defaults to -size) |

## kiln texdamascus

Synthesize seamless procedural Damascus steel, mokume-gane copper-gold woodgrain metal, and Valyrian folded-steel PBR texture sets.

```sh
kiln texdamascus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-etch depth` | `0.6` | acid-etch relief and micro-groove depth (0..1) |
| `-hammer intensity` | `0.25` | forged hammer dimple intensity (0..1) |
| `-height height` |  | optional output texture height in pixels (16..4096; overrides -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers count` | `10` | folded billet lamination band count (2..32) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, height, ao) |
| `-o file` |  | output primary Damascus metal PNG file (required) |
| `-out-albedo file` |  | optional companion sRGB albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-metallic file` |  | optional companion grayscale metallic map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-seed seed` | `1` | deterministic integer seed for swirl and hammer variation |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `steel` | folded-metal style (steel, mokume, valyrian) |
| `-warp strength` | `0.75` | domain-warp swirl turbulence strength (0..2) |
| `-width width` |  | optional output texture width in pixels (16..4096; overrides -size) |

## kiln texbraid

Synthesize seamless procedural braided hemp rope, woven rattan wicker basket, and steel wire-mesh cable braid PBR textures.

```sh
kiln texbraid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `256` | output texture height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, height, ao) |
| `-normal-strength strength` | `2.5` | tangent-space normal map strength (0.1..10) |
| `-o file` |  | primary output braided texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-metallic file` |  | optional companion grayscale metallic map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-seed seed` | `42` | deterministic integer seed for fiber, tonal, and wear variation |
| `-size size` | `256` | square texture size in pixels (16..2048; overridden by -width/-height) |
| `-strands count` | `4` | periodic braid repeat count per tile (1..16) |
| `-style style` | `rope` | braid material style (rope, wicker, wire) |
| `-tightness tightness` | `0.72` | braid weave packing tightness (0.2..1) |
| `-wear wear` | `0.2` | aging, fray, scuff, or tarnish wear intensity (0..1) |
| `-width width` | `256` | output texture width in pixels (16..2048) |

## kiln texcorrugated

Synthesize seamless procedural galvanized corrugated metal roofing, ribbed shipping container steel, rusted scrap iron, and painted cladding PBR maps.

```sh
kiln texcorrugated [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional base paint or metal tint #RRGGBB hex \`color\` override |
| `-depth depth` | `1` | corrugation profile relief depth (0.1..2) |
| `-height height` |  | optional output texture height in pixels (16..4096; 0 uses -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, ao, height) |
| `-o file` |  | output primary corrugated metal PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-metallic file` |  | optional companion grayscale metallic map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-ribs ribs` | `8` | corrugated ribs across tile width (2..64) |
| `-seams seams` | `2` | horizontal sheet overlap seams per tile (0..8) |
| `-seed seed` | `1` | deterministic integer seed for spangle, rust, and weathering |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `galvanized` | corrugated metal style (galvanized, container, rusted, painted) |
| `-wear intensity` | `0.35` | rust, paint chipping, dents, and grime intensity (0..1) |
| `-width width` |  | optional output texture width in pixels (16..4096; 0 uses -size) |

## kiln texrattan

Synthesize seamless procedural woven rattan, wicker, and Viennese cane PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln texrattan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `6` | weave pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for strand and fiber variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `cane` | woven rattan style (cane, wicker, herringbone) |
| `-tint tint` | `natural` | rattan finish tint (natural, honey, walnut, bleached, ebony) |
| `-wear wear` | `0.15` | surface wear, fiber fray, and patina aging factor (0..1) |

## kiln texherringbone

Synthesize seamless procedural herringbone parquet, paving brick, glazed ceramic tile, and tweed fabric PBR texture sets.

```sh
kiln texherringbone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or \`.png\` file prefix (required) |
| `-repeat repeats` | `4` | herringbone pattern repeats across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for per-piece variation and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `parquet` | herringbone material style (parquet, brick, tile, tweed) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint applied to the base material palette |
| `-wear intensity` | `0.25` | surface wear, grime, chipping, or abrasion intensity (0..1; uses style default when omitted) |

## kiln texquilt

Synthesize seamless procedural diamond-quilted tufted Chesterfield leather, padded satin, and channel-quilted upholstery PBR textures.

```sh
kiln texquilt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5 PBR PNG maps (required) |
| `-repeat repeats` | `4` | quilt pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, mottling, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `chesterfield` | quilted upholstery style (chesterfield, diamond, channel) |
| `-tint color` |  | optional base upholstery color (#RRGGBB hex or named tint: oxblood, cognac, espresso, emerald, navy, ivory, charcoal, burgundy) |
| `-wear wear` | `0.2` | surface patina, crest scuffing, and crease wear intensity (0..1) |

## kiln texsequin

Synthesize seamless procedural overlapping metallic sequin, iridescent disc, and spangle fabric PBR textures (round, diamond, mermaid).

```sh
kiln texsequin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `12` | sequin column repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for disc tilt, shimmer, and flip variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `round` | sequin geometry style (round, diamond, mermaid) |
| `-tint tint` | `gold` | metallic or iridescent tint (gold, silver, rose, emerald, sapphire, obsidian, holo, or #RRGGBB; defaults by style when omitted) |
| `-wear amount` | `0.12` | surface scuffing, micro-scratches, and edge tarnish amount (0..1) |

## kiln texknurling

Synthesize seamless procedural machined metal grip knurling PBR textures (diamond, straight, annular).

```sh
kiln texknurling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG output (required) |
| `-repeat repeats` | `16` | periodic knurling pitch repeats per tile (2..128) |
| `-seed seed` | `42` | deterministic integer seed for lathe striations, tool chatter, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `diamond` | machined knurling pattern style (diamond, straight, annular) |
| `-tint tint` | `steel` | metal alloy finish tint (steel, gunmetal, brass, titanium, anodized, copper, or #RRGGBB) |
| `-wear intensity` | `0.3` | peak burnishing, edge wear, and oiled crevice grime intensity (0..1) |

## kiln texmacrame

Synthesize seamless procedural knotted macrame, rope lattice, and cargo-netting PBR textures (diamond, cargo, braid).

```sh
kiln texmacrame [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory or file \`prefix\` for PBR PNG maps (required) |
| `-repeat repeats` | `4` | lattice or column pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for twist, fiber, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `diamond` | knotted-cord pattern style (diamond, cargo, braid) |
| `-tint #RRGGBB` |  | optional cord #RRGGBB hex color or named \`tint\` (natural, ecru, hemp, terracotta, indigo, olive, charcoal) |
| `-wear intensity` | `0.25` | fiber fraying, fuzz, and weathering intensity (0..1) |

## kiln texcircuitboard

Synthesize seamless procedural PCB circuit board PBR textures (motherboard, cyber, vintage).

```sh
kiln texcircuitboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `2` | periodic circuit tile repeats per axis (1..16) |
| `-seed seed` | `42` | deterministic integer seed for circuit layout and patina |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `motherboard` | circuit board style (motherboard, cyber, vintage) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex tint applied to the solder mask |
| `-wear wear` | `0.2` | surface oxidation, flux residue, and micro-scratch wear (0..1; uses style default when omitted) |

## kiln texcheckplate

Synthesize seamless procedural industrial diamond tread, five-bar checker-plate, and studded catwalk steel floor PBR textures.

```sh
kiln texcheckplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory or file prefix for albedo, normal, roughness, AO, and height PNGs (required) |
| `-repeat repeats` | `8` | pattern cell repeats per tile along U and V (1..64) |
| `-seed seed` | `42` | deterministic integer seed for surface wear, scratches, and grime variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `diamond` | industrial tread plate style (diamond, fivebar, studded) |
| `-tint tint` |  | optional metal or coating tint (#RRGGBB or steel, aluminum, gunmetal, galvanized, safety-yellow, oxide) |
| `-wear intensity` | `0.3` | foot-traffic scuffing, corner grime, and rust intensity (0..1) |

## kiln texterracotta

Synthesize seamless procedural Mediterranean terracotta clay floor tiles, octagon-dot pavers, and hexagonal kiln-baked cotto PBR textures.

```sh
kiln texterracotta [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG output (required) |
| `-repeat repeats` | `4` | tile pattern repeats per axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for kiln firing variation and clay pores |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `saltillo` | terracotta tile style (saltillo, octagon, hex) |
| `-tint tint` | `terracotta` | clay base tint (terracotta, ochre, sienna, tuscan, adobe, rose or #RRGGBB) |
| `-wear wear` | `0.35` | surface wear, efflorescence, and chipped edge patina (0..1) |

## kiln texwroughtiron

Synthesize seamless procedural hammered wrought-iron, ornamental scrollwork grille, and riveted forged metal PBR textures.

```sh
kiln texwroughtiron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `2` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hammered` | wrought-iron surface style (hammered, scrollwork, lattice) |
| `-tint tint` | `charcoal` | forged iron finish tint (charcoal, gunmetal, bronze, verdigris, rust) |
| `-wear wear` | `0.35` | forge-scale oxidation, rust, and edge burnish wear intensity (0..1) |

## kiln texshoji

Synthesize seamless procedural Japanese shoji washi-paper screen, kumiko cedar lattice, and koshi panel PBR textures.

```sh
kiln texshoji [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | lattice cell repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for wood grain, washi fibers, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `grid` | Japanese shoji lattice style (grid, asanoha, koshi) |
| `-tint tint` | `hinoki` | wood and washi color tint (hinoki, cedar, smoked, ebony, ivory) |
| `-wear wear` | `0.2` | paper aging, foxing, and wood patina wear (0..1) |

## kiln texazulejo

Synthesize seamless procedural Portuguese & Spanish hand-painted azulejo glazed ceramic tile PBR textures (albedo, normal, roughness, ao, height).

```sh
kiln texazulejo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | tile repeats per axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for brushwork and kiln variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `lisbon` | azulejo ceramic style (lisbon, moorish, talavera) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex glaze tint for primary pigment |
| `-wear amount` | `0.18` | glaze craquelure, chipping, and grout aging amount (0..1) |

## kiln texsanddune

Synthesize seamless procedural wind-rippled desert sand dunes, wet beach tide ripples, and Martian red dune PBR textures.

```sh
kiln texsanddune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `6` | primary ripple wave repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for dune ripples and grain variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sahara` | sand terrain style (sahara, beach, mars) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint blended over the style palette |
| `-wear intensity` | `0.35` | surface erosion, trough debris, or water-film intensity (0..1; uses style default when omitted) |

## kiln texglacier

Synthesize seamless procedural glacial blue ice, crevasse, and frozen lake PBR textures.

```sh
kiln texglacier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | structural fracture and ridge repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for fracture and frost variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `blueice` | glacial ice style (blueice, crevasse, frozenlake) |
| `-tint tint` | `glacial` | ice color tint (glacial, arctic, cobalt, turquoise, midnight, or #RRGGBB) |
| `-wear wear` | `0.35` | frost dust, snowpack drift, and scuff wear intensity (0..1) |

## kiln texburlap

Synthesize seamless procedural coarse woven jute burlap, coffee grain-sack, and hemp sandbag PBR textures.

```sh
kiln texburlap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `8` | plain-weave cycle repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for yarn slub, twist, stray fibers, and patina |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sack` | coarse burlap fabric style (sack, sandbag, striped) |
| `-tint #RGB` |  | optional #RGB or \`#RRGGBB\` hex color tint blended onto the fabric albedo |
| `-wear wear` | `0.35` | fraying, stray fiber fuzz, dust, and age-stain wear (0..1) |

## kiln texlouver

Synthesize seamless procedural architectural metal vent louvers, wooden plantation shutters, and stamped cooling grille PBR textures.

```sh
kiln texlouver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix, PNG path, or directory for PBR maps (required) |
| `-repeat repeats` | `6` | louver slat or blister repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, spangle, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `vent` | architectural louver style (vent, shutter, stamped) |
| `-tint tint` |  | optional base color tint (#RRGGBB or named: galvanized, slate, olive, cream, navy, terracotta, charcoal, rust) |
| `-wear intensity` | `0.25` | surface weathering, soot streaks, and chipped-paint intensity (0..1) |

## kiln texlinen

Synthesize seamless procedural slubbed natural linen, canvas sailcloth, and woven damask fabric PBR maps.

```sh
kiln texlinen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory, prefix, or primary albedo PNG path for seamless PBR maps (required) |
| `-repeat repeat` | `12` | weave repeat count per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for yarn slubs, weave variation, and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (32..2048) |
| `-style style` | `natural` | linen fabric style (natural, sailcloth, damask) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex dye tint applied to the fabric palette |
| `-wear wear` | `0.2` | surface wear, fading, and patina intensity (0..1; uses style default when omitted) |

## kiln texpegboard

Synthesize seamless procedural pegboard, tool-wall, and perforated grille PBR textures (masonite, metal, hex).

```sh
kiln texpegboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNGs (required) |
| `-repeat repeats` | `8` | perforation grid repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for grain and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `masonite` | perforated board style (masonite, metal, hex) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for the board surface |
| `-wear wear` | `0.35` | surface scuff, oil, and edge-chip wear intensity (0..1) |

## kiln texfleece

Synthesize seamless procedural sherpa fleece, brushed wool felt, and polar microfleece PBR texture sets.

```sh
kiln texfleece [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory, file prefix, or PNG path for synthesized PBR maps (required) |
| `-repeat repeats` | `4` | periodic pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for tufts, fibers, and pilling |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sherpa` | fleece and wool fabric style (sherpa, felt, polar) |
| `-tint tint` | `natural` | wool dye tint (natural, cream, oatmeal, charcoal, forest, navy, burgundy, camel, or #RRGGBB hex) |
| `-wear intensity` | `0.25` | surface matting, pilling, and wear intensity (0..1) |

## kiln texacoustic

Synthesize seamless procedural recording studio acoustic foam and timber diffuser PBR textures (wedge, pyramid, diffuser).

```sh
kiln texacoustic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `2` | panel tile repeats per axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for micro-grain and block variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `wedge` | acoustic panel style (wedge, pyramid, diffuser) |
| `-tint tint` | `charcoal` | surface color tint (charcoal, slate, crimson, cobalt, ochre, walnut, natural; defaults to natural for diffuser) |
| `-wear wear` | `0.15` | dust, ridge scuffing, and aging wear factor (0..1) |

## kiln textatami

Synthesize seamless procedural Japanese woven igusa rush tatami floor mat PBR textures (classic, ryukyu, dojo).

```sh
kiln textatami [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `2` | tatami layout repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for rush and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `classic` | tatami mat style (classic, ryukyu, dojo) |
| `-tint tint` | `fresh` | igusa rush and border color tint (fresh, aged, amber, charcoal) |
| `-wear intensity` | `0.25` | barefoot traffic wear and reed smoothing intensity (0..1) |

## kiln texrubbermat

Synthesize seamless procedural rubber mat PBR textures (gym, drainage, ribbed, puzzle).

```sh
kiln texrubbermat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeat` | `4` | pattern tile repeat count per edge (1..32) |
| `-seed seed` | `42` | deterministic integer seed for rubber grain and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `gym` | rubber mat style (gym, drainage, ribbed, puzzle) |
| `-tint tint` | `charcoal` | base rubber tint (charcoal, slate, navy, terracotta, forest or #RRGGBB) |
| `-wear wear` | `0.25` | surface scuffing, dust, and traffic wear intensity (0..1) |

## kiln texcanvas

Synthesize seamless procedural primed oil canvas, heavy tent duck tarpaulin, and aged military canvas PBR textures.

```sh
kiln texcanvas [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for 5-map PBR PNG set (required) |
| `-repeat density` | `16` | weave thread repeat density per tile (2..128) |
| `-seed seed` | `42` | deterministic integer seed for slub, crease, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `primed` | canvas material style (primed, tarp, aged) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint overriding style base tone |
| `-wear wear` | `0.35` | surface aging, crease, grime, and fiber fray wear factor (0..1; uses style default when omitted) |

## kiln texbasalt

Synthesize seamless procedural hexagonal columnar basalt, volcanic vesicular lava rock, and fractured cliff-face basalt PBR textures.

```sh
kiln texbasalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | periodic pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `columnar` | volcanic basalt terrain style (columnar, vesicular, cliff) |
| `-tint tint` | `charcoal` | basalt mineral tint (charcoal, obsidian, iron, ash, mossy) |
| `-wear wear` | `0.35` | surface chipping, lichen, and weathering wear factor (0..1) |

## kiln texcorkboard

Synthesize seamless procedural corkboard, cork flooring tiles, and raw cork bark PBR textures (albedo, normal, roughness, ao, height).

```sh
kiln texcorkboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | tile or granule pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for cork granules, pores, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `bulletin` | cork surface style (bulletin, tiles, bark) |
| `-tint tint` | `natural` | cork color tint (natural, honey, smoked, bleach, espresso) |
| `-wear wear` | `0.25` | surface aging, pinholes, and patina wear (0..1) |

## kiln textravertine

Synthesize seamless procedural Roman pitted travertine limestone, vein-cut ashlar, and Versailles paver PBR textures.

```sh
kiln textravertine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `2` | pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `veincut` | travertine stone style (veincut, ashlar, versailles) |
| `-tint tint` | `roman` | mineral color tint (roman, ivory, walnut, silver, gold, or #RRGGBB) |
| `-wear wear` | `0.35` | surface pitting, chipping, and weathering wear (0..1; uses style default when omitted) |

## kiln texgranite

Synthesize seamless procedural polished countertop, bush-hammered monument, and split-face ashlar granite PBR textures.

```sh
kiln texgranite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | tileable pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `polished` | granite surface style (polished, hammered, ashlar) |
| `-tint tint` | `gray` | mineral palette tint (gray, rose, charcoal, ivory, emerald) |
| `-wear wear` | `0.25` | surface micro-pitting, grime, and edge chipping wear factor (0..1) |

## kiln texobsidian

Synthesize seamless procedural volcanic obsidian glass, snowflake obsidian, and carved monolith PBR textures.

```sh
kiln texobsidian [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for PBR PNG maps (required) |
| `-repeat repeat` | `4` | tileable pattern repeat density (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `conchoidal` | obsidian volcanic glass style (conchoidal, snowflake, monolith) |
| `-tint tint` | `jet` | volcanic mineral sheen tint (jet, indigo, mahogany, emerald, silver) |
| `-wear wear` | `0.25` | volcanic ash dust, edge chipping, and abrasion wear (0..1) |

## kiln texlimestone

Synthesize seamless procedural limestone ashlar, karst cliff strata, and fossiliferous honed stone PBR textures.

```sh
kiln texlimestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `ashlar` | limestone material style (ashlar, strata, fossil) |
| `-tint tint` | `natural` | mineral color tint (natural, cream, honey, chalk, slate, buff, or #RRGGBB) |
| `-wear wear` | `0.3` | weathering, pitting, and erosion wear factor (0..1) |

## kiln texpatina

Synthesize seamless procedural oxidized copper roof, cast-bronze statue patina, and riveted copper hull PBR maps.

```sh
kiln texpatina [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output albedo PNG file or base path prefix for 5-map PBR set (required) |
| `-repeat repeats` | `2` | periodic pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for patina variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `roof` | patina surface style (roof, bronze, riveted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint blended into the verdigris patina |
| `-wear intensity` | `0.55` | oxidation and weathering intensity in \[0..1\] (uses style default when omitted) |

## kiln texwetasphalt

Synthesize seamless procedural wet asphalt, puddled city street, tar-cracked highway, and oil-slick parking lot PBR textures.

```sh
kiln texwetasphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | macro surface feature repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for aggregate, puddles, and cracks |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `puddled` | wet asphalt surface style (puddled, cracked, oilslick) |
| `-tint tint` | `charcoal` | wet tarmac color tint (charcoal, slate, warm, midnight) |
| `-wear intensity` | `0.35` | traffic abrasion, aggregate exposure, and weathering intensity (0..1) |

## kiln texmossyrock

Synthesize seamless procedural mossy woodland boulders, wet creek river stones, and overgrown ruin cliff rock PBR textures.

```sh
kiln texmossyrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | macro boulder or masonry repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `forest` | mossy rock surface style (forest, creek, ruin) |
| `-tint #RGB` |  | optional #RGB or \`#RRGGBB\` hex color tint blended onto albedo |
| `-wear wear` | `0.35` | weathering, moss spread, and erosion wear factor (0..1; uses style default when omitted) |

## kiln texsnowtrack

Synthesize seamless procedural snow track PBR textures (tire ruts, groomed corduroy, and boot-trampled trail).

```sh
kiln texsnowtrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for 5-map PBR PNGs (required) |
| `-repeat repeats` | `2` | periodic track or rib repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for drift, tracks, and crystal sparkle |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `tire` | snow track style (tire, corduroy, trail) |
| `-tint tint` | `fresh` | snow and ice color tint (fresh, alpine, slush, twilight) |
| `-wear wear` | `0.35` | compaction, slush thaw, and grit wear intensity (0..1) |

## kiln texpinebark

Synthesize seamless procedural ponderosa pine, redwood fibrous, and wildfire-charred conifer bark PBR textures.

```sh
kiln texpinebark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeat` | `4` | periodic bark plate or ridge repeat frequency (1..16) |
| `-seed seed` | `42` | deterministic integer seed for bark plates and fissures |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ponderosa` | conifer bark style (ponderosa, redwood, charred) |
| `-tint #RGB` |  | optional #RGB or \`#RRGGBB\` hex tint applied to bark albedo |
| `-wear wear` | `0.3` | bark weathering, flaking, moss, or ash wear factor (0..1) |

## kiln texrustplate

Synthesize seamless procedural weathered ship-hull steel plate, peeling painted bulkhead, and flaked oxide corrosion PBR maps.

```sh
kiln texrustplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory or file prefix for 5-map PBR PNGs (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `2` | plate grid tile repeat count across U and V (1..16) |
| `-seed seed` | `42` | deterministic integer seed for plate variation, rust streaks, and oxide scales |
| `-size pixels` | `512` | square texture resolution in pixels (32..2048) |
| `-style style` | `hull` | corroded steel plate style (hull, peeling, flaked) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for base steel or paint |
| `-wear intensity` | `0.55` | corrosion, rust-bleed, paint peeling, and pitting intensity (0..1; uses style default when omitted) |

## kiln texwetcobble

Synthesize seamless procedural rain-soaked European fan-pattern, granite setts, and medieval puddled cobblestone PBR textures.

```sh
kiln texwetcobble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | periodic pattern repeat count per tile (2..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `setts` | wet cobblestone pattern style (setts, fan, medieval) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex stone albedo tint |
| `-wear wear` | `0.35` | surface wear, edge rounding, and rainwater pooling wear factor (0..1) |

## kiln texbirch

Synthesize seamless procedural peeling paper birch, silver birch, and mossy boreal birch bark PBR textures.

```sh
kiln texbirch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `2` | periodic bark pattern repeat count per tile (1..8) |
| `-seed seed` | `42` | deterministic integer seed for bark features and variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-style style` | `paper` | birch bark style (paper, silver, mossy) |
| `-tint tint` | `natural` | bark color tint (natural, warm, cool, aged) |
| `-wear wear` | `0.45` | peeling, fissure, and weathering wear intensity (0..1; uses style default when omitted) |

## kiln texforestfloor

Synthesize seamless procedural woodland fallen autumn leaf litter, conifer pine-needle duff, and damp root-laced forest humus PBR texture sets.

```sh
kiln texforestfloor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory, prefix, or \`.png\` path for seamless 5-map PBR PNGs (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | base pattern tiling repeat density (1..32) |
| `-seed seed` | `42` | deterministic integer seed for organic scatter and noise |
| `-size size` | `512` | square texture size in pixels (32..4096) |
| `-style style` | `autumn` | woodland terrain style (autumn, needles, humus) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex albedo color \`tint\` |
| `-wear intensity` | `0.35` | decay, moisture, and weathering intensity (0..1) |

## kiln texcrackedmud

Synthesize seamless procedural sun-baked desert playa, red clay lakebed, and alkali salt-flat cracked mud PBR textures.

```sh
kiln texcrackedmud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `6` | primary polygonal mud-plate repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `playa` | desiccated terrain style (playa, redclay, alkali) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex albedo tint blended over the style palette |
| `-wear wear` | `0.35` | rim chipping, micro-cracking, and windblown dust wear factor (0..1; uses style default when omitted) |

## kiln texmuddyground

Synthesize seamless procedural muddy ground PBR texture sets (ruts, trench, marsh: albedo, normal, roughness, ao, height).

```sh
kiln texmuddyground [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `2` | integer tile repeat count for ruts, churn, and drainage features (1..16) |
| `-seed seed` | `42` | deterministic integer seed for mud relief, footprints, puddles, and debris |
| `-size resolution` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `ruts` | muddy ground style (ruts, trench, marsh) |
| `-tint tint` |  | optional soil color tint (brown, clay, peat, silt, ochre, or #RRGGBB hex) |
| `-wear wear` | `0.5` | rain saturation, puddle depth, and churn wear (0..1) |

## kiln texbrushedsteel

Generate seamless procedural anisotropic brushed stainless steel, engine-turned perlage metal, and CNC-milled aluminum PBR textures.

```sh
kiln texbrushedsteel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeat` | `4` | integer periodic pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for micro-striations, scratches, and smudges |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `linear` | machined metal surface style (linear, perlage, milled) |
| `-tint tint` | `steel` | metal alloy tint (steel, chrome, titanium, aluminum, bronze, gunmetal or #RRGGBB) |
| `-wear wear` | `0.3` | smudge, scuff, oxidation, and scratch wear intensity (0..1) |

## kiln texcarbonweave

Generate seamless procedural glossy 2x2 twill carbon-fiber, Kevlar-carbon hybrid, and forged chopped-tow carbon PBR textures.

```sh
kiln texcarbonweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory, file prefix, or albedo PNG path for the 5-map PBR set (required) |
| `-repeat repeat` | `8` | weave or chopped-tow pattern repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for filament, flake, and wear variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `twill` | carbon-fiber composite style (twill, kevlar, forged) |
| `-tint tint` | `none` | optional clearcoat or resin tint (none, charcoal, red, blue, gold, green, or #RRGGBB) |
| `-wear wear` | `0.15` | clearcoat micro-scratch, scuffing, and resin-haze wear (0..1) |

## kiln texchainlink

Synthesize seamless procedural galvanized diamond chain-link fence, welded wire cage grid, and hexagonal chicken-wire PBR maps.

```sh
kiln texchainlink [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `8` | mesh cell repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for zinc spangle, rust, and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `diamond` | wire-mesh fencing style (diamond, welded, chicken) |
| `-tint tint` | `galvanized` | wire finish tint (galvanized, black, green, rust, brass, or #RRGGBB hex) |
| `-wear wear` | `0.3` | rust, oxidation, zinc flaking, and grime wear intensity (0..1) |

## kiln texgravelroad

Synthesize seamless procedural crushed-limestone gravel driveway, river-pea shingle path, and railway track ballast PBR texture sets.

```sh
kiln texgravelroad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `8` | periodic primary stone cell repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for stone layout and mineral variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `driveway` | gravel aggregate style (driveway, pea, ballast) |
| `-tint #RRGGBB` |  | optional stone aggregate #RRGGBB hex tint override |
| `-wear wear` | `0.35` | tire-track dust, pebble polish, or rail-rust wear intensity (0..1) |

## kiln texdryearth

Synthesize seamless procedural sun-parched arid steppe dirt, packed hiking trail earth, and pebbled desert hardpan PBR texture sets.

```sh
kiln texdryearth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeat` | `4` | periodic pattern repeat multiplier per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for terrain micro-detail and stone scatter |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `steppe` | dry earth terrain style (steppe, trail, hardpan) |
| `-tint #RRGGBB` |  | optional base soil #RRGGBB hex \`tint\` override |
| `-wear intensity` | `0.45` | fracture, erosion, and weathering intensity (0..1) |

## kiln texredclay

Synthesize seamless procedural red laterite, terracotta earth, and eroded canyon clay PBR texture maps.

```sh
kiln texredclay [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `2` | periodic pattern repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for mineral, crack, and pebble variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `laterite` | red clay terrain style (laterite, terracotta, canyon) |
| `-tint #RRGGBB` |  | optional base clay #RRGGBB hex color \`tint\` override |
| `-wear wear` | `0.35` | weathering, desiccation cracking, and dust wear (0..1) |

## kiln texhexmesh

Synthesize seamless procedural hexagonal expanded-metal grating, honeycomb grille, and sci-fi armor mesh PBR textures.

```sh
kiln texhexmesh [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeats` | `4` | hexagonal cell repeats across tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, wear, and cell variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `grating` | hexagonal mesh style (grating, honeycomb, scifi) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color \`tint\` override |
| `-wear intensity` | `0.35` | surface wear, scratches, and edge abrasion intensity (0..1) |

## kiln texbarbedwire

Synthesize seamless procedural barbed wire, razor concertina, and rusted perimeter wire PBR textures.

```sh
kiln texbarbedwire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | wire run repeats per tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for weathering and variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `twisted` | barbed wire style (twisted, razor, rusted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex \`color\` override for wire tint |
| `-wear wear` | `0.35` | corrosion, grime, and scratch wear intensity (0..1) |

## kiln texcobblewet

Synthesize seamless procedural rain-slicked wet cobblestone, reflective puddle sett paving, and mossy rain-drenched medieval cobbles PBR maps.

```sh
kiln texcobblewet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | cobble course repeat factor per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for stone layout, puddles, and moss |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `rain` | wet cobblestone surface style (rain, puddle, mossy) |
| `-tint #RRGGBB` |  | optional base stone #RRGGBB hex color \`override\` |
| `-wear factor` | `0.35` | surface wear, puddle pooling, and moss encroachment factor (0..1) |

## kiln texslateroof

Synthesize seamless procedural overlapping slate roof shingle PBR maps (rectangular Welsh slate, scalloped fish-scale, and weathered mossy slate).

```sh
kiln texslateroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | shingle column repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for tile variation and weathering |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `rectangular` | slate roof shingle style (rectangular, scalloped, mossy) |
| `-tint #RRGGBB` |  | optional slate base tint #RRGGBB hex \`color\` override |
| `-wear wear` | `0.35` | weathering, chipping, and moss/lichen wear intensity (0..1) |

## kiln texterrazzotile

Synthesize seamless procedural polished Venetian, modern, and dark basalt-brass terrazzo tile PBR texture maps.

```sh
kiln texterrazzotile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `2` | tile bay repeat count per axis (1..16) |
| `-seed seed` | `1` | deterministic integer seed for aggregate chip scatter and noise |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `venetian` | terrazzo material style (venetian, modern, basalt) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for binder tint |
| `-wear wear` | `0.15` | surface scuffing, micro-pitting, and matte wear intensity (0..1) |

## kiln texmudcrack

Synthesize seamless procedural sun-baked cracked mud, alkali salt-flat polygon crust, and damp river-silt PBR textures.

```sh
kiln texmudcrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | periodic polygon plate repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for polygon layout and surface detail |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `baked` | mud-crack material style (baked, saltflat, damp) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color \`tint\` override |
| `-wear wear` | `0.35` | desiccation, dust, erosion, and sub-crack wear intensity (0..1) |

## kiln texsanddunes

Synthesize seamless procedural wind-rippled desert sand dunes, damp shoreline sand, and Martian regolith PBR textures.

```sh
kiln texsanddunes [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | primary wind or wave ripple repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for ripples, grains, and weathering |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `sahara` | sand dune style (sahara, shore, mars) |
| `-tint #RRGGBB` |  | optional base sand #RRGGBB hex \`color\` override |
| `-wear intensity` | `0.35` | wind scour, trough sediment, shell, or gravel intensity (0..1) |

## kiln texicecrack

Synthesize seamless procedural fractured glacial blue ice, frozen lake pressure cracks, and frosted permafrost PBR texture sets.

```sh
kiln texicecrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | periodic fracture cell repeat count per tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for fracture and crystal variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `glacier` | cracked ice style (glacier, lake, frosted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex ice tint \`color\` override |
| `-wear intensity` | `0.35` | fracture weathering, frost, and scratch intensity (0..1) |

## kiln texlavaflow

Synthesize seamless procedural volcanic lava PBR textures (magma fissures, ropey pahoehoe folds, and glassy obsidian flow).

```sh
kiln texlavaflow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern tile repeat count per axis (1..16) |
| `-seed seed` | `42` | deterministic integer seed for fractures, flow warps, and ash |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `magma` | volcanic lava flow style (magma, pahoehoe, obsidian) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color \`tint\` override |
| `-wear wear` | `0.35` | volcanic ash, cooling crust, and pumice dust wear (0..1) |

## kiln texmossrock

Synthesize seamless procedural mossy granite boulder, lichen-crusted cliff stone, and wet stream-bed rock PBR textures.

```sh
kiln texmossrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `3` | rock formation repeat cells per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for rock fracture and organic growth |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `forest` | mossy rock material style (forest, lichen, stream) |
| `-tint #RRGGBB` |  | optional rock base #RRGGBB hex \`color\` tint override |
| `-wear intensity` | `0.45` | moss, lichen, and weathering intensity (0..1) |

## kiln texsnowdrift

Synthesize seamless procedural wind-sculpted arctic snowdrifts, sun-glazed snowpack, and slushy trodden winter snow PBR maps.

```sh
kiln texsnowdrift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | wind drift pattern repeats across tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for snowdrift variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `powder` | snowdrift surface style (powder, crust, slush) |
| `-tint color` |  | optional snow albedo #RRGGBB hex color override |
| `-wear wear` | `0.35` | wind scour, refreeze glaze, or slush rut wear (0..1) |

## kiln texparquetwood

Synthesize seamless procedural parquet wood flooring PBR maps (herringbone oak, chevron walnut, aged Versailles panels).

```sh
kiln texparquetwood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for parquet PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeats` | `2` | parquet pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for wood grain and board variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `herringbone` | parquet wood flooring style (herringbone, chevron, versailles) |
| `-tint #RRGGBB` |  | optional wood stain #RRGGBB hex \`color\` override |
| `-wear intensity` | `0.25` | varnish scuff, patina, and joint wear intensity (0..1) |

## kiln texashground

Synthesize seamless procedural volcanic ash, smoldering charcoal embers, and burned wildfire soot ground PBR maps.

```sh
kiln texashground [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `3` | tiling pattern repeat frequency per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for ash, ember, and cinder variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `volcanic` | ash ground style (volcanic, embers, wildfire) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for base ash and soot tone |
| `-wear wear` | `0.35` | erosion, ash buildup, and surface wear (0..1) |

## kiln texcorrugatedrust

Synthesize seamless procedural rusted corrugated iron, flaking shanty cladding, and weathered galvanized barn tin PBR textures.

```sh
kiln texcorrugatedrust [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | corrugation tile repeat density across the sheet (1..32) |
| `-seed seed` | `1` | deterministic integer seed for corrosion, spangle, and weathering |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `rust` | corrugated weathered metal style (rust, shanty, barn) |
| `-tint #RRGGBB` |  | optional base metal or paint #RRGGBB hex \`color\` override |
| `-wear intensity` | `0.55` | corrosion, flaking, oxidation, and denting intensity (0..1) |

## kiln texcinderblock

Synthesize seamless procedural concrete masonry CMU cinderblock wall PBR maps (raw, painted, weathered).

```sh
kiln texcinderblock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for cinderblock PBR PNG maps (required) |
| `-repeat repeats` | `4` | running-bond block column repeats per tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for block, pore, and stain variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `raw` | cinderblock wall style (raw, painted, weathered) |
| `-tint #RRGGBB` |  | optional base concrete or paint #RRGGBB hex \`color\` override |
| `-wear intensity` | `0.35` | weathering, scuffing, chipping, and grime intensity (0..1) |

## kiln textatamiweave

Synthesize seamless procedural Japanese woven igusa rush tatami flooring PBR textures (fresh, aged, ryukyu).

```sh
kiln textatamiweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | tatami pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for stalk, weave, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `fresh` | tatami flooring style (fresh, aged, ryukyu) |
| `-tint override` |  | optional hex color override (#RRGGBB) blended into the rush albedo |
| `-wear wear` | `0.2` | fiber fray, edge wear, and foot-traffic sheen wear intensity (0..1) |

## kiln texleatherquilt

Synthesize seamless procedural quilted leather PBR textures (chesterfield, gambeson, cockpit).

```sh
kiln texleatherquilt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `3` | diamond quilt repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for grain, mottling, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `chesterfield` | quilted leather style (chesterfield, gambeson, cockpit) |
| `-tint tint` |  | optional hex color tint override for base leather (e.g. #8B2635) |
| `-wear wear` | `0.25` | surface wear, rub marks, and creasing intensity (0..1) |

## kiln texscalesarmor

Synthesize seamless procedural medieval steel scale mail, gilded dragon-scale cuirass, and oxidized bronze lamellar armor PBR maps.

```sh
kiln texscalesarmor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | seamless scale grid repeat factor (1..32) |
| `-seed seed` | `42` | deterministic integer seed for forging, scratches, and patina |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `steel` | scale armor style (steel, dragon, bronze) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base metal or lacquer \`tint\` override |
| `-wear intensity` | `0.35` | surface wear, scratches, polish, and patina intensity (0..1) |

## kiln texcanvasfabric

Synthesize seamless procedural sailcloth canvas, waxed military tent duck cloth, and coarse woven burlap PBR textures.

```sh
kiln texcanvasfabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | macro weave and seam repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for yarn, slub, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sailcloth` | canvas fabric style (sailcloth, tent, burlap) |
| `-tint #RRGGBB` |  | optional hex color #RRGGBB override for fabric dye tint |
| `-wear wear` | `0.25` | fading, creasing, staining, or fraying wear intensity (0..1) |

## kiln texbamboomat

Synthesize seamless procedural woven split-bamboo screen mat, charred dark bamboo panel, and lashed coastal reed fencing PBR textures.

```sh
kiln texbamboomat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeat` | `3` | periodic pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for fiber, node, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `woven` | bamboo mat material style (woven, charred, reed) |
| `-tint tint` |  | optional hex color tint override (e.g. #d4a259) |
| `-wear wear` | `0.2` | aging, scuffing, and weathering wear intensity (0..1) |

## kiln texbarkpine

Synthesize seamless procedural pine, giant redwood, and mossy boreal spruce conifer bark PBR texture maps.

```sh
kiln texbarkpine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeats` | `3` | pattern tiling repeats across tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for bark plates, grain, and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ponderosa` | conifer bark style (ponderosa, redwood, mossy) |
| `-tint #RRGGBB` |  | optional base bark #RRGGBB hex color \`tint\` override |
| `-wear intensity` | `0.35` | bark flaking, weathering, or moss intensity (0..1) |

## kiln texbarkbirch

Synthesize seamless procedural white paper-birch, peeling silver-birch, and mature fissured birch bark PBR texture maps.

```sh
kiln texbarkbirch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `3` | seamless pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for lenticels, scars, and bark variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `paper` | birch bark style (paper, peeling, mature) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for bark tint |
| `-wear wear` | `0.35` | weathering, peel, and fissure wear intensity (0..1) |

## kiln texterracottaroof

Synthesize seamless procedural terracotta barrel roof tile PBR textures (Spanish clay, weathered Tuscan villa, and glazed imperial ceramic).

```sh
kiln texterracottaroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeats` | `4` | tile course repeats per seamless texture (1..32) |
| `-seed seed` | `42` | deterministic integer seed for tile variation and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `spanish` | terracotta roof tile style (spanish, tuscan, imperial) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for clay or glaze base |
| `-wear intensity` | `0.35` | weathering, dust, lichen, moss, and glaze wear intensity (0..1) |

## kiln texstuccowall

Synthesize seamless procedural Mediterranean lime stucco, sun-baked adobe plaster, and peeling colonial wall PBR texture sets.

```sh
kiln texstuccowall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required) |
| `-repeat repeat` | `3` | macro plaster pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for plaster strokes, cracks, and weathering |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `mediterranean` | stucco wall style (mediterranean, adobe, peeling) |
| `-tint #RRGGBB` |  | optional base plaster tint #RRGGBB hex color override |
| `-wear intensity` | `0.35` | weathering, flaking, cracking, and pitting intensity (0..1) |

## kiln texgranitepolish

Synthesize seamless procedural polished grey granite, rose-pink Balmoral granite, and iridescent blue-flash labradorite PBR texture sets.

```sh
kiln texgranitepolish [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for polished granite PBR PNG maps (required) |
| `-repeat repeat` | `3` | crystal pattern tile repeat frequency (1..32) |
| `-seed seed` | `42` | deterministic integer seed for crystal grain and mineralization |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `grey` | polished granite style (grey, rose, labradorite) |
| `-tint #RRGGBB` |  | optional base stone #RRGGBB hex \`color\` override |
| `-wear intensity` | `0.15` | surface polish wear, micro-scratches, and pitting intensity (0..1) |

## kiln texmarblevein

Synthesize seamless procedural Carrara white, Nero Marquina gold-veined black, and Verde Guatemala emerald marble PBR texture sets.

```sh
kiln texmarblevein [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out string` |  | output directory for seamless veined marble PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `2` | vein pattern tile repeat frequency (1..16) |
| `-seed seed` | `42` | deterministic integer seed for domain-warped mineral veining |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `carrara` | marble stone style (carrara, nero, verde) |
| `-tint #RRGGBB` |  | optional base stone #RRGGBB hex color override |
| `-wear wear` | `0.15` | surface polish wear, micro-etching, and fissure wear (0..1) |

## kiln texbasaltcolumn

Synthesize seamless procedural Giant's Causeway hexagonal basalt columns, weathered coastal sea-stack basalt, and glowing-seam volcanic rift basalt PBR maps.

```sh
kiln texbasaltcolumn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | hexagonal column repeat count per tile axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for column layout, stepping, and surface detail |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `causeway` | basalt column style (causeway, coastal, rift) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base basalt \`color\` override |
| `-wear intensity` | `0.35` | weathering, edge chipping, and surface wear intensity (0..1) |

## kiln texcarpetpersian

Synthesize seamless procedural Persian medallion carpet, tribal kilim rug, and royal hall runner PBR textures.

```sh
kiln texcarpetpersian [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo, normal, roughness, ao, and height PNG maps (required) |
| `-repeat repeat` | `2` | pattern repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for dye abrash, knot, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `medallion` | carpet weave and motif style (medallion, kilim, runner) |
| `-tint color` |  | optional hex color override for primary carpet field (e.g. #8B1E24) |
| `-wear wear` | `0.18` | foot-traffic fading and pile wear intensity (0..1) |

## kiln texcrystalvein

Synthesize seamless procedural fantasy cave crystal ore vein PBR maps (amethyst geode seam, cyan mana-quartz matrix, emerald cavern pockets).

```sh
kiln texcrystalvein [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for synthesized PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `3` | periodic vein network repeat frequency per tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for fractures, veins, and crystal facets |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `amethyst` | crystal ore vein style (amethyst, mana, emerald) |
| `-tint #RRGGBB` |  | optional crystal #RRGGBB hex \`color\` override |
| `-wear wear` | `0.35` | cavern dust, crystal chipping, and rock erosion wear (0..1) |

## kiln texfabricvelvet

Synthesize seamless procedural royal crimson velvet, gold-on-burgundy Baroque damask brocade, and gothic crushed indigo velvet PBR textures.

```sh
kiln texfabricvelvet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `3` | pattern tiling repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for pile, mottling, and crease variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `royal` | velvet fabric style (royal, damask, crushed) |
| `-tint override` |  | optional hex color override (e.g. #8B1A2B or 1A6B3C) |
| `-wear wear` | `0.15` | fabric rubbing, fray, and aging wear intensity (0..1) |

## kiln texhologrid

Synthesize seamless procedural sci-fi tactical holographic floor grid, cyberpunk neon circuit deck, and alien hexagonal energy-field matrix PBR textures.

```sh
kiln texhologrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for synthesized PBR PNG maps (required) |
| `-repeat repeat` | `4` | grid pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for circuit routing, noise, and wear |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `tactical` | holographic grid style (tactical, cyber, alien) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for energy grid and glow |
| `-wear intensity` | `0.25` | surface scuffing, micro-scratch, and wear intensity (0..1) |

## kiln texceramicmosaic

Synthesize seamless procedural Moroccan zellige star-and-cross ceramic, Roman stone tesserae, and glossy pool glass mosaic PBR texture sets.

```sh
kiln texceramicmosaic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | mosaic pattern repeat count per tile axis (1..32) |
| `-seed seed` | `1` | deterministic integer seed for tile variation and weathering |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `zellige` | ceramic or tesserae mosaic style (zellige, roman, pool) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color \`tint\` override for mosaic glaze or stone |
| `-wear wear` | `0.25` | aging, crazing, chipping, and grime wear (0..1) |

## kiln texplastercrack

Synthesize seamless procedural spider-cracked aged lime plaster, exposed wooden lath-and-plaster ruin wall, and damp mold-stained cellar plaster PBR maps.

```sh
kiln texplastercrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | base seamless tile pattern repeat frequency (1..16) |
| `-seed seed` | `1` | deterministic integer seed for cracks, spalling, wood grain, and stains |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `aged` | plaster degradation style (aged, lath, damp) |
| `-tint #RRGGBB` |  | optional base plaster #RRGGBB hex \`color\` override |
| `-wear intensity` | `0.45` | cracking, spalling, lath exposure, and mold/damp intensity (0..1) |

## kiln texdenimtwill

Synthesize seamless procedural denim twill fabric PBR textures (raw indigo, stone-washed, and heavy charcoal workwear).

```sh
kiln texdenimtwill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | twill weave pattern repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for slub, fiber, and distress variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `indigo` | denim twill fabric style (indigo, stonewash, charcoal) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for warp yarn dyeing |
| `-wear wear` | `0.25` | fading, whiskering, and abrasion wear intensity (0..1) |

## kiln texknitwool

Synthesize seamless procedural chunky Aran cable-knit, 2x2 ribbed fisherman, and Nordic Fair-Isle wool PBR textures.

```sh
kiln texknitwool [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for yarn fiber, ply, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `cable` | knitted wool style (cable, ribbed, nordic) |
| `-tint color` |  | optional hex RGB color override for primary yarn (e.g. #c89d6c) |
| `-wear wear` | `0.15` | wool pilling, fuzz, and fade wear intensity (0..1) |

## kiln textweedwool

Synthesize seamless procedural Scottish herringbone Harris tweed, houndstooth suiting, and Highland tartan wool PBR textures.

```sh
kiln textweedwool [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for yarn, fleck, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `herringbone` | wool weave style (herringbone, houndstooth, tartan) |
| `-tint override` |  | optional hex color override (e.g. #4a6b52 or #7a3b2e) |
| `-wear intensity` | `0.15` | fabric nap wear, pilling, and fading intensity (0..1) |

## kiln texlinenweave

Synthesize seamless procedural unbleached flax, fine ivory table linen, and coarse medieval homespun linen PBR textures.

```sh
kiln texlinenweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | macro weave repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `flax` | linen fabric style (flax, ivory, homespun) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for the fabric base tone |
| `-wear wear` | `0.2` | pilling, crease fray, and fading wear intensity (0..1) |

## kiln texpaperwall

Synthesize seamless procedural vintage Victorian wallpaper, peeling manor wallpaper, and Japanese shoji washi paper PBR maps.

```sh
kiln texpaperwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern repeat count across tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, stains, tears, and fibers |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `victorian` | wallpaper or paper style (victorian, peeling, washi) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base color override |
| `-wear intensity` | `0.35` | aging, damp staining, peeling, or fiber-wear intensity (0..1) |

## kiln texpaintchip

Synthesize seamless procedural chipped and peeling paint PBR textures (industrial machinery enamel, distressed coastal wood, and battle-worn military armor).

```sh
kiln texpaintchip [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required) |
| `-repeat repeat` | `3` | periodic pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for flake pattern, grain, and corrosion |
| `-size pixels` | `512` | square texture resolution pixels (16..4096) |
| `-style style` | `industrial` | chipped paint surface style (industrial, wood, military) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex \`color\` override for the top paint coat |
| `-wear intensity` | `0.45` | peeling, chipping, and weathering intensity (0..1) |

## kiln texgoldleaf

Synthesize seamless procedural gold-leaf gilding PBR textures (baroque, hammered, antique).

```sh
kiln texgoldleaf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeats` | `3` | tileable pattern repeats across each axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for leaf variation, hammer dimples, and craquelure |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `baroque` | gold-leaf gilding style (baroque, hammered, antique) |
| `-tint #RRGGBB` |  | optional hex #RRGGBB \`color\` tint override for the gold foil |
| `-wear intensity` | `0.3` | rubbing, tarnish, and bole exposure intensity (0..1) |

## kiln texconcreteform

Synthesize seamless procedural architectural formwork concrete PBR texture sets (board, brutalist, ribbed).

```sh
kiln texconcreteform [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | formwork pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for concrete grain and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `board` | formwork concrete style (board, brutalist, ribbed) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for concrete tint |
| `-wear intensity` | `0.3` | weathering, chipping, and streaking intensity (0..1) |

## kiln texanodized

Synthesize seamless procedural brushed anodized gunmetal aluminum, bead-blasted tactical titanium, and satin cobalt anodized alloy PBR texture sets.

```sh
kiln texanodized [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory where albedo.png, normal.png, roughness.png, ao.png, and height.png are written (required) |
| `-repeat repeat` | `3` | machined panel or rib tiling repeat count (1..16) |
| `-seed seed` | `42` | deterministic integer seed for grain, scratches, and heat-tint variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `gunmetal` | anodized metal style (gunmetal, titanium, cobalt) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex \`color\` override for the anodized alloy dye |
| `-wear wear` | `0.35` | edge abrasion and micro-scratch wear intensity (0..1) |

## kiln texsilverplate

Synthesize seamless procedural mirror-polished sterling silver, ornate chased Baroque silverware engraving, and tarnished antique pewter-silver armor plate PBR texture sets.

```sh
kiln texsilverplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeat` | `3` | integer periodic motif repeat across the tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sterling` | silver plate style (sterling, engraved, tarnished) |
| `-tint #RRGGBB` |  | optional #RRGGBB or \`#RGB\` hex color override for the silver alloy |
| `-wear wear` | `0.25` | surface handling smudge, patina, and scratch wear (0..1) |

## kiln texgraffitiwall

Synthesize seamless procedural urban graffiti concrete wall, street-art alley brick wall, and tagged glossy subway tile PBR texture sets.

```sh
kiln texgraffitiwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeat` | `2` | integer tile repeat count for panels, bricks, or tiles (1..16) |
| `-seed seed` | `1` | deterministic integer seed for tags, drips, and surface distress |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `concrete` | graffiti wall style (concrete, brick, subway) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for graffiti accent palette |
| `-wear intensity` | `0.35` | weathering, flaking paint, grime streaks, and crack intensity (0..1) |

## kiln texastroturf

Synthesize seamless procedural stadium striped artificial football turf, manicured golf putting-green turf, and worn backyard synthetic grass PBR maps.

```sh
kiln texastroturf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | pattern tiling repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for blade, infill, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `stadium` | synthetic turf style (stadium, golf, backyard) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex grass color \`tint\` override |
| `-wear wear` | `0.25` | surface foot-traffic and scuff wear intensity (0..1) |

## kiln texcourtmaple

Generate seamless procedural hardwood maple basketball court, multi-sport gym strip, and vintage scuffed school gym PBR texture sets.

```sh
kiln texcourtmaple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `3` | maple strip tile repeat factor (1..32) |
| `-seed seed` | `42` | deterministic integer seed for board tone, grain, and scuffs |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `pro` | maple court flooring style (pro, gym, vintage) |
| `-tint #RRGGBB` |  | optional wood base #RRGGBB hex \`color\` override |
| `-wear wear` | `0.25` | scuffing, varnish dulling, and traffic wear (0..1) |

## kiln texclaycourt

Synthesize seamless procedural tennis clay court (red Roland-Garros, green Har-Tru) and groomed baseball infield dirt PBR maps.

```sh
kiln texclaycourt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `3` | pattern sweep or rake repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for grit, mottling, and scuff patterns |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `redclay` | surface style (redclay, greenclay, infield) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base color override |
| `-wear wear` | `0.35` | surface wear, scuff, and loose-dust intensity (0..1) |

## kiln textrackrubber

Synthesize seamless procedural Olympic tartan running track, cobalt-blue Mondo track, and speckled gym rubber flooring PBR maps.

```sh
kiln textrackrubber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeats` | `3` | running lanes or interlocking gym tile repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for granules, speckles, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `olympic` | athletic rubber surface style (olympic, blue, gym) |
| `-tint #RRGGBB` |  | optional base rubber tint #RRGGBB hex color override |
| `-wear intensity` | `0.25` | spike scuffs, chalk dust, and lane wear intensity (0..1) |

## kiln texpoolwater

Synthesize seamless procedural swimming pool caustic water, tropical turquoise lagoon, and woodland pond ripple PBR texture maps.

```sh
kiln texpoolwater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern tiling repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for waves, caustics, and surface detail |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `pool` | water surface style (pool, lagoon, pond) |
| `-tint #RRGGBB` |  | optional water color override #RRGGBB hex \`tint\` |
| `-wear intensity` | `0.35` | ripple choppiness and wind turbulence intensity (0..1) |

## kiln texfoammat

Synthesize seamless procedural interlocking EVA gym puzzle foam mat, martial-arts dojo vinyl tatami, and padded wrestling mat PBR textures.

```sh
kiln texfoammat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern repeat count across the tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation and wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `puzzle` | mat surface style (puzzle, dojo, wrestling) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for primary mat tint |
| `-wear wear` | `0.25` | surface scuffs, traffic polish, and chalk wear intensity (0..1) |

## kiln texrubbergrid

Synthesize seamless procedural studded, perforated, and ribbed rubber flooring PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln texrubbergrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, scuff, and dust variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `coin` | rubber flooring style (coin, perforated, ribbed) |
| `-tint #RRGGBB` |  | optional #RRGGBB or \`#RGB\` hex base rubber color override |
| `-wear wear` | `0.25` | surface wear, scuffing, and dust accumulation factor (0..1) |

## kiln texcheckerplate

Synthesize seamless procedural industrial diamond-tread steel, 5-bar brushed aluminum, and rusted catwalk checker plate PBR textures.

```sh
kiln texcheckerplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (or .png base path) for PBR PNG maps (required) |
| `-repeat repeats` | `4` | checker pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for mill-scale, scuffs, and rust |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `steel` | checker plate style (steel, aluminum, rusted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base metal tint override |
| `-wear wear` | `0.3` | surface wear, boot scuffs, grime, and rust factor (0..1) |

## kiln texperforatedmetal

Synthesize seamless procedural perforated steel sheet, slotted ventilation panel, and micro-perforated speaker grille PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln texperforatedmetal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required) |
| `-repeat repeats` | `4` | perforation grid repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, foam, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `round` | perforated metal style (round, slotted, speaker) |
| `-tint #RRGGBB` |  | optional base metal or paint #RRGGBB hex \`color\` override |
| `-wear wear` | `0.15` | surface wear, edge scratching, and oxidation factor (0..1) |

## kiln texasphaltstripe

Synthesize seamless procedural striped road asphalt PBR textures (highway centerline, zebra crosswalk, parking stall).

```sh
kiln texasphaltstripe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | lane or stripe pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for aggregate, cracks, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `highway` | road asphalt stripe style (highway, crosswalk, parking) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex \`color\` override for road marking paint |
| `-wear wear` | `0.3` | surface wear, paint chipping, tire scuffing, and crack weathering factor (0..1) |

## kiln texweldedseam

Synthesize seamless procedural welded steel hull plates, riveted battleship armor, and heat-blued TIG stainless weld seam PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln texweldedseam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | plate pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for plate, weld, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hull` | welded steel plate style (hull, armor, tig) |
| `-tint #RRGGBB` |  | optional base paint or steel #RRGGBB hex \`color\` override |
| `-wear wear` | `0.3` | surface wear, rust, scratches, and oxidation intensity (0..1) |

## kiln texcastiron

Synthesize seamless procedural seasoned sand-cast iron, Victorian decorative relief, and hammered forged wrought iron PBR textures.

```sh
kiln texcastiron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for casting grain and hammer variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `seasoned` | cast iron surface style (seasoned, victorian, forged) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for iron base tone |
| `-wear wear` | `0.2` | surface wear, ridge polish, and patina aging factor (0..1) |

## kiln texterracottatile

Synthesize seamless procedural Mexican Saltillo, Provençal hexagonal tomette, and weathered courtyard quarry terracotta floor tile PBR texture sets.

```sh
kiln texterracottatile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or \`.png\` file prefix (required) |
| `-repeat repeats` | `4` | terracotta tile repeats across the texture (1..32) |
| `-seed seed` | `1` | deterministic integer seed for per-tile kiln variation and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `saltillo` | terracotta tile style (saltillo, hexagonal, quarry) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint applied to the clay tile palette |
| `-wear intensity` | `0.25` | surface wear, scuffing, dust, and corner chipping intensity (0..1; uses style default when omitted) |

## kiln texporcelain

Synthesize seamless procedural glazed porcelain, Ming blue-and-white ceramic, and crackle-glazed jade celadon PBR textures.

```sh
kiln texporcelain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for glaze pooling, crackle, and brushwork |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `bone` | porcelain glaze style (bone, ming, celadon) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex \`color\` tint override for the glaze body |
| `-wear wear` | `0.15` | surface wear, micro-scratches, crazing, and glaze aging factor (0..1) |

## kiln texmosaicglass

Synthesize seamless procedural Gothic cathedral stained glass, Art-Nouveau Tiffany glass mosaic, and architectural glass block PBR texture sets.

```sh
kiln texmosaicglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or \`.png\` file prefix (required) |
| `-repeat repeats` | `3` | pattern repeats across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for pane colors, swirls, and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `cathedral` | glass mosaic style (cathedral, tiffany, glassblock) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint applied to the glass palette |
| `-wear intensity` | `0.2` | patina, oxidation, dust, and grime intensity (0..1; uses style default when omitted) |

## kiln texcircuitgold

Synthesize seamless procedural gold-trace emerald PCB, matte-black server motherboard, and cyberpunk glowing microcircuit wafer PBR textures.

```sh
kiln texcircuitgold [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (writes albedo.png, normal.png, roughness.png, ao.png, height.png) or \`.png\` file prefix (required) |
| `-repeat repeats` | `3` | circuit pattern repeats across the tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for trace routing, IC layout, and wear variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `pcb` | circuit board style (pcb, server, cyber) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for substrate or conduit palette |
| `-wear amount` | `0.15` | surface scuffing, flux patina, tarnish, and dust amount (0..1) |

## kiln texsolarcell

Synthesize seamless procedural photovoltaic solar panel PBR textures (mono, satellite, thinfilm).

```sh
kiln texsolarcell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or \`.png\` file prefix (required) |
| `-repeat repeats` | `4` | solar cell grid repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for wafer variation, grain shimmer, and weathering |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `mono` | photovoltaic solar panel style (mono, satellite, thinfilm) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for the photovoltaic wafer palette |
| `-wear amount` | `0.15` | surface dust, micro-scratches, and glass hazing amount (0..1) |

## kiln texceramicglaze

Synthesize seamless procedural raku, glazed subway tile, and speckled stoneware ceramic PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln texceramicglaze [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for glaze flow, crazing, and speckle variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `raku` | ceramic glaze style (raku, subway, stoneware) |
| `-tint #RRGGBB` |  | optional glaze #RRGGBB hex \`color\` override |
| `-wear wear` | `0.15` | surface wear, crazing patina, and glaze abrasion factor (0..1) |

## kiln texacoustictile

Synthesize seamless procedural studio acoustic foam, fissured mineral ceiling tile, and slatted oak acoustic panel PBR textures.

```sh
kiln texacoustictile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for 5-map PBR PNG output (required) |
| `-repeat repeats` | `4` | periodic tile repeats per axis (1..64) |
| `-seed seed` | `42` | deterministic integer seed for pores, fissures, wood grain, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `foam` | acoustic tile pattern style (foam, ceiling, slat) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for the primary tile surface |
| `-wear intensity` | `0.25` | surface dust, yellowing, scuffing, and edge wear intensity (0..1) |

## kiln texventlouver

Synthesize seamless procedural industrial HVAC, factory storm-shutter, and sci-fi bulkhead exhaust louver PBR textures.

```sh
kiln texventlouver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for 5-map PBR PNG output (required) |
| `-repeat repeats` | `3` | periodic louver bay repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for metal grain, spangle, rust, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hvac` | louver vent architectural style (hvac, factory, scifi) |
| `-tint tint` |  | optional #RRGGBB hex color tint override for frame and louver blades |
| `-wear intensity` | `0.3` | dust, rust streaks, paint chipping, soot, and edge-wear intensity (0..1) |

## kiln texkevlarweave

Synthesize seamless procedural tactical Kevlar weave, aramid composite twill, and military ripstop nylon PBR textures.

```sh
kiln texkevlarweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory or file prefix for 5-map PBR PNG output (required) |
| `-repeat repeats` | `4` | periodic weave pattern repeats per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for fiber striations, dye jitter, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ballistic` | tactical fabric weave style (ballistic, aramid, ripstop) |
| `-tint override` |  | optional hex color override (#RRGGBB) for primary fabric fibers |
| `-wear intensity` | `0.2` | tactical scuffing, crest abrasion, and dust intensity (0..1) |

## kiln texribbedrubber

Synthesize seamless procedural anti-slip ribbed rubber floor runner, gym speckled cable-mat, and truck-bed liner PBR textures.

```sh
kiln texribbedrubber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | rib or mat cell repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for micro-pebble grain, EPDM speckles, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `corrugated` | anti-slip rubber style (corrugated, gym, truckbed) |
| `-tint tint` | `charcoal` | rubber compound color tint (charcoal, black, slate, terracotta, safety) |
| `-wear wear` | `0.2` | scuffing, crown abrasion, and groove dust wear (0..1) |

## kiln texacousticfoam

Synthesize seamless procedural studio acoustic foam PBR textures (wedge, pyramid, and eggcrate profiles).

```sh
kiln texacousticfoam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | acoustic module repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for open-cell foam pores, speckle, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `wedge` | acoustic foam profile style (wedge, pyramid, eggcrate) |
| `-tint tint` | `charcoal` | polyurethane foam color tint (charcoal, slate, cobalt, crimson, ochre) |
| `-wear wear` | `0.2` | foam oxidation, valley dust, and ridge scuffing wear (0..1) |

## kiln texchainlinkfence

Synthesize seamless procedural galvanized diamond chain-link fence, rust-weathered perimeter mesh, and vinyl-coated security fence PBR textures.

```sh
kiln texchainlinkfence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | diamond mesh tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `galvanized` | chain-link wire mesh style (galvanized, rusted, vinyl) |
| `-tint tint` | `zinc` | wire coating or metal finish tint (zinc, steel, green, black, rust) |
| `-wear wear` | `0.3` | oxidation, rust, and vinyl chipping wear intensity (0..1) |

## kiln texcarbonhoneycomb

Synthesize seamless procedural aerospace carbon-fiber honeycomb panel, anodized aluminum honeycomb mesh, and sci-fi metallic hex armor plating PBR textures.

```sh
kiln texcarbonhoneycomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | hexagonal lattice repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `carbon` | honeycomb surface style (carbon, aluminum, armor) |
| `-tint tint` | `graphite` | aerospace finish tint (graphite, titanium, gold, cobalt, crimson, emerald) |
| `-wear wear` | `0.25` | edge chipping, scuffing, clearcoat abrasion, and grime wear intensity (0..1) |

## kiln texbrushedtitanium

Synthesize seamless procedural brushed titanium, heat-tinted exhaust alloy, and bead-blasted tactical titanium PBR textures.

```sh
kiln texbrushedtitanium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `linear` | brushed titanium surface style (linear, heattint, beadblast) |
| `-tint tint` | `raw` | titanium alloy finish tint (raw, gunmetal, anodized, champagne, stealth) |
| `-wear wear` | `0.25` | surface micro-scratch, scuff, and oxide wear intensity (0..1) |

## kiln texperforatedsteel

Synthesize seamless procedural perforated sheet-metal PBR textures (staggered round-hole grate, slotted louver vent, hex acoustic grille).

```sh
kiln texperforatedsteel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `round` | perforated sheet style (round, slotted, hex) |
| `-tint tint` | `galvanized` | sheet-metal finish tint (galvanized, gunmetal, stainless, anodized, rust) |
| `-wear wear` | `0.3` | punch-edge burr burnish, oxidation, rust, and grime wear intensity (0..1) |

## kiln texquiltedleather

Synthesize seamless procedural diamond-tufted Chesterfield, sports-car stitched, and padded gambeson leather PBR textures.

```sh
kiln texquiltedleather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | diamond tuft repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for hide grain and variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `chesterfield` | quilted leather style (chesterfield, sportscar, gambeson) |
| `-tint tint` | `oxblood` | leather dye tint (oxblood, cognac, espresso, obsidian, olive) |
| `-wear wear` | `0.3` | patina, scuffing, and crease wear intensity (0..1) |

## kiln texbamboofloor

Synthesize seamless procedural bamboo strip plank flooring, carbonized parquet bamboo tiles, and woven split-bamboo matting PBR textures.

```sh
kiln texbamboofloor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix, PNG path, or directory for PBR maps (required) |
| `-repeat repeats` | `4` | bamboo plank, parquet block, or weave repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for culm fiber, node placement, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `plank` | bamboo flooring style (plank, parquet, woven) |
| `-tint tint` |  | optional base color tint (#RRGGBB or named: natural, honey, carbonized, espresso, blonde, sage, amber, walnut) |
| `-wear intensity` | `0.25` | surface scuffing, varnish dulling, and seam grime intensity (0..1) |

## kiln texvolcanicrock

Synthesize seamless procedural volcanic basalt lava crust, glowing magma-vein caldera rock, and fractured obsidian PBR textures.

```sh
kiln texvolcanicrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `basalt` | volcanic rock surface style (basalt, magma, obsidian) |
| `-tint tint` | `charcoal` | volcanic mineral tint (charcoal, ash, sulfur, ember, iron) |
| `-wear wear` | `0.35` | pyroclastic ash, mineral crusting, and weathering wear intensity (0..1) |

## kiln texslatecliff

Synthesize seamless procedural stratified slate cliff, sedimentary red-ochre canyon rock layers, and coastal wet-sheen sea-cliff shale PBR textures.

```sh
kiln texslatecliff [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | strata pattern repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for geological variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `slate` | cliff rockface style (slate, canyon, shale) |
| `-tint tint` | `bluegrey` | mineral rockface tint (bluegrey, ochre, charcoal, moss, iron) |
| `-wear wear` | `0.35` | erosion, crevice debris, and weathering wear intensity (0..1) |

## kiln texwovenrattan

Synthesize seamless procedural woven rattan, open-hex Viennese chair cane, interlaced wicker, and tropical palm-reed PBR textures.

```sh
kiln texwovenrattan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | weave pattern repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for strand and fiber variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `cane` | woven rattan basketry style (cane, wicker, tropical) |
| `-tint tint` | `natural` | rattan and cane finish tint (natural, honey, bleached, espresso, weathered) |
| `-wear wear` | `0.25` | fiber fraying, sun-bleach scuffing, and crevice patina wear intensity (0..1) |

## kiln texcopperpatina

Synthesize seamless procedural oxidized verdigris copper, riveted boiler plate, and patinated statue bronze PBR textures (albedo, normal, roughness, ao, height).

```sh
kiln texcopperpatina [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | panel, plate, or casting pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for oxidation streaks, hammering, and patina |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `roof` | copper patina surface style (roof, riveted, statue) |
| `-tint tint` | `verdigris` | metal alloy and patina tint (verdigris, copper, bronze, brass, antique) |
| `-wear wear` | `0.45` | verdigris oxidation and patina buildup wear (0..1) |

## kiln texmossystone

Synthesize seamless procedural overgrown mossy ruin stone, temple masonry, fieldstone wall, and damp dungeon cobble PBR textures.

```sh
kiln texmossystone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | masonry pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `temple` | mossy stone masonry style (temple, fieldstone, dungeon) |
| `-tint tint` | `jungle` | stone and moss color tint (jungle, granite, sandstone, slate, limestone) |
| `-wear wear` | `0.45` | moss, lichen, and overgrowth wear intensity (0..1) |

## kiln texiceglacier

Synthesize seamless procedural glacial ice wall, fractured frozen lake, and arctic sastrugi snow-ice crust PBR textures.

```sh
kiln texiceglacier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for 5-map PBR PNG set (required) |
| `-repeat density` | `4` | fracture, bubble, or sastrugi repeat density per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for fracture, bubble, and drift variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `glacier` | ice/snow terrain style (glacier, frozenlake, sastrugi) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint overriding style base ice tone |
| `-wear wear` | `0.35` | surface frost, crack crazing, and wind-scour wear factor (0..1; uses style default when omitted) |

## kiln texhaircard

Render clumped, kinked hair strands into a tiled hair-card atlas with alpha, depth, root-to-tip, strand ID and flow maps.

```sh
kiln texhaircard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clump 0..1` | `0.6` | how far strand tips pull onto their clump centre, 0..1 |
| `-clumps N` | `3` | clumps N per tile (1..16) |
| `-dilate pixels` | `4` | albedo RGB bleed into transparent pixels against mipmap fringes (0..16) |
| `-height height` | `1024` | atlas height in pixels (16..4096) |
| `-jitter 0..1` | `0.12` | per-strand brightness variation, 0..1 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kink 0..1` | `0.08` | wave amplitude as a share of the tile width, 0..1 |
| `-kink-freq N` | `2` | waves N along a strand (0..16) |
| `-length-var 0..1` | `0.35` | random strand shortening, 0..1 of the full length |
| `-o file` |  | output RGBA albedo PNG file (required) |
| `-out-alpha file` |  | optional greyscale coverage PNG file |
| `-out-depth file` |  | optional depth PNG file, white for the nearest strand |
| `-out-flow file` |  | optional strand-direction flow PNG file (RG = 0.5 + 0.5 \* image-space direction) |
| `-out-id file` |  | optional per-strand random grey ID PNG file |
| `-out-root-tip file` |  | optional PNG file black at strand roots and white at tips |
| `-root-color #rrggbb` | `#2b1a10` | strand root sRGB #rrggbb |
| `-roughness 0..1` | `0.3` | per-strand frizz, 0..1 |
| `-seed seed` | `1` | deterministic RNG seed |
| `-strands N` | `96` | strands N per tile (1..2048) |
| `-taper 0..1` | `0.25` | tip width as a share of the root width, 0..1 |
| `-thickness pixels` | `1.6` | root strand width in pixels (0.3..16) |
| `-tiles N` | `4` | equal-width strand tiles N side by side (1..16); pass the same N to haircard -atlas-tiles |
| `-tip-color #rrggbb` | `#7a5236` | strand tip sRGB #rrggbb |
| `-width width` | `1024` | atlas width in pixels (16..4096) |

## kiln texcorrugatedtin

Synthesize seamless procedural corrugated tin, galvanized roofing, rust-streaked siding, and painted warehouse cladding PBR textures.

```sh
kiln texcorrugatedtin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | corrugation tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `galvanized` | corrugated sheet metal style (galvanized, rusted, painted) |
| `-tint tint` | `zinc` | sheet metal or enamel tint (zinc, oxide, slate, olive, ochre) |
| `-wear wear` | `0.35` | oxidation, rust streaks, and paint-chipping wear intensity (0..1) |

## kiln texdamagedplaster

Synthesize seamless procedural peeling stucco, cracked lime plaster over wood lath, and weathered terracotta plaster PBR textures.

```sh
kiln texdamagedplaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `brick` | damaged plaster material style (brick, lath, stucco) |
| `-tint tint` | `natural` | plaster color tint (natural, ochre, terracotta, chalk, sage, slate, or #RRGGBB) |
| `-wear wear` | `0.38` | plaster spalling and peeling wear factor (0..1) |

## kiln texmarbleslab

Synthesize seamless procedural veined architectural marble slab PBR textures across Carrara, Nero Marquina, and Verde Alpi styles.

```sh
kiln texmarbleslab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | slab tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for vein and slab variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `carrara` | marble slab style (carrara, nero, verde) |
| `-tint tint` | `natural` | mineral color tint (natural, ivory, champagne, slate, emerald, obsidian, or #RRGGBB) |
| `-wear wear` | `0.25` | surface acid-etching and scuff wear roughness intensity (0..1) |

## kiln texleatherstitch

Synthesize seamless procedural stitched leather panel, saddle seam, pebbled contrast-thread jacket, and distressed flight-jacket PBR maps.

```sh
kiln texleatherstitch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory or file prefix for 5-map PBR PNGs (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `4` | leather panel grid tile repeat count across U and V (1..16) |
| `-seed seed` | `42` | deterministic integer seed for leather grain, creases, and stitch variation |
| `-size pixels` | `512` | square texture resolution in pixels (32..2048) |
| `-style style` | `saddle` | stitched leather style (saddle, pebbled, vintage) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for base leather hide |
| `-wear intensity` | `0.35` | edge scuffing, pull-up patina, and crease wear intensity (0..1; uses style default when omitted) |

## kiln texcobblestreet

Synthesize seamless procedural European fan-arch granite setts, medieval river-cobble alleyway, and rain-slicked Victorian basalt street PBR textures.

```sh
kiln texcobblestreet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | periodic pattern repeat count per tile (2..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `fan` | cobblestone street pattern style (fan, medieval, wet) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex stone albedo tint |
| `-wear wear` | `0.35` | surface wear, edge chipping, and weathering wear factor (0..1) |

## kiln texhexpaver

Synthesize seamless procedural hexagonal concrete sidewalk pavers, Mediterranean terracotta hex tiles, and mossy weathered park path hex stones PBR textures.

```sh
kiln texhexpaver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | periodic hex grid repeat count per tile (2..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `concrete` | hexagonal paver style (concrete, terracotta, mossy) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex paver albedo tint |
| `-wear wear` | `0.35` | surface wear, edge chipping, and weathering wear factor (0..1) |

## kiln texbrassplate

Synthesize seamless procedural riveted steampunk brass hull plate, engine-turned perlage guilloche, and aged naval beveled brass panel PBR textures.

```sh
kiln texbrassplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `riveted` | brass plate surface style (riveted, perlage, naval) |
| `-tint tint` | `antique` | brass finish tint (antique, polished, naval, bronze, verdigris) |
| `-wear wear` | `0.35` | tarnish, verdigris patina, and surface scratch wear intensity (0..1) |

## kiln texstainedwood

Synthesize seamless procedural stained wood PBR textures (varnished walnut planks, charred Shou-Sugi-Ban cedar siding, and weathered barnwood boards).

```sh
kiln texstainedwood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output directory or file prefix for 5-map PBR PNGs (required) |
| `-repeat repeats` | `4` | periodic plank courses or siding boards repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, knots, char scales, and board variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `walnut` | stained wood style (walnut, charred, barnwood) |
| `-tint tint` | `espresso` | wood stain and patina tint (espresso, amber, ash, mahogany) |
| `-wear wear` | `0.35` | varnish scuff, char flaking, and weathering wear intensity (0..1) |

## kiln texdenimfabric

Synthesize seamless procedural raw selvedge indigo twill denim, stonewashed faded denim, and heavy workwear duck-canvas PBR textures.

```sh
kiln texdenimfabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | periodic weave repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for yarn slubs, fading, and surface variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-style style` | `raw` | denim fabric style (raw, stonewash, workwear) |
| `-tint tint` | `natural` | fabric dye tint (natural, warm, cool, aged) |
| `-wear wear` | `0.22` | fading, whiskering, abrasion, and lint wear intensity (0..1; uses style default when omitted) |

## kiln texagedconcrete

Synthesize seamless procedural brutalist formwork, spalled bunker, and oil-stained warehouse concrete PBR textures.

```sh
kiln texagedconcrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | periodic concrete panel or slab repeat count per tile (1..8) |
| `-seed seed` | `42` | deterministic integer seed for concrete features and variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-style style` | `formwork` | aged concrete style (formwork, bunker, warehouse) |
| `-tint tint` | `natural` | concrete color tint (natural, warm, cool, aged) |
| `-wear wear` | `0.45` | spalling, cracking, and staining wear intensity (0..1; uses style default when omitted) |

## kiln texslatefloor

Synthesize seamless procedural cleft slate flagstone and architectural stone floor tile PBR textures.

```sh
kiln texslatefloor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | tile course repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ashlar` | slate floor style (ashlar, multicolor, honed) |
| `-tint tint` | `charcoal` | slate stone tint (charcoal, bluegrey, autumn, sage, graphite) |
| `-wear wear` | `0.3` | surface scuffing, edge chipping, and crevice dust wear intensity (0..1) |

## kiln texceramicgrid

Synthesize seamless procedural glazed subway brick, swimming-pool mosaic, and grimy clinical ceramic grid tile PBR textures.

```sh
kiln texceramicgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | tile grid repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for tile, crack, and grime variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `subway` | ceramic tile grid style (subway, pool, clinical) |
| `-tint tint` | `auto` | ceramic glaze tint (auto, white, turquoise, mint, cobalt, ivory, sage or #RRGGBB) |
| `-wear wear` | `0.35` | grime, cracked glaze, chipped edges, and grout mildew wear intensity (0..1) |

## kiln texwovenburlap

Synthesize seamless procedural coarse jute burlap sack, military sandbag canvas, and medieval undyed hemp cloth PBR textures.

```sh
kiln texwovenburlap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | weave pattern repeats per edge (1..32) |
| `-seed seed` | `42` | deterministic integer seed for weave and fiber variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `jute` | woven cloth style (jute, sandbag, hemp) |
| `-tint tint` | `natural` | cloth dye or fiber tint (natural, oatmeal, olive, khaki, charcoal) |
| `-wear wear` | `0.3` | fraying, dirt, and sun-bleached fiber wear intensity (0..1) |

## kiln texcrackedasphalt

Generate seamless procedural weathered highway asphalt with tar-sealed cracks, freshly patched urban street asphalt, and rain-dampened oil-sheen parking lot tarmac PBR textures.

```sh
kiln texcrackedasphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out path` |  | output directory, file prefix, or albedo PNG path for the 5-map PBR set (required) |
| `-repeat repeat` | `4` | crack network and patch repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for cracks, aggregate, patches, and puddles |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `tarseal` | cracked asphalt surface style (tarseal, patched, wet) |
| `-tint tint` | `none` | optional mineral or dust tint (none, charcoal, slate, warm, cool, ochre, rust, or #RRGGBB) |
| `-wear wear` | `0.35` | crack density, pothole spalling, and aggregate raveling wear (0..1) |

## kiln texrustysteel

Generate seamless procedural corroded shipyard hull, flaking red-oxide Corten weathering steel, and blistered painted industrial steel PBR textures.

```sh
kiln texrustysteel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeat` | `4` | integer periodic plate/pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for corrosion pits, rust flakes, drips, and blisters |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hull` | corroded steel surface style (hull, corten, blistered) |
| `-tint tint` | `oxide` | oxide or industrial paint tint (oxide, corten, navy, ochre, slate, crimson or #RRGGBB) |
| `-wear wear` | `0.55` | corrosion, pitting, rust bleed-through, and paint flaking wear coverage (0..1) |

## kiln texbrickherringbone

Synthesize seamless procedural 45-degree herringbone brick courtyard and promenade paver PBR texture maps.

```sh
kiln texbrickherringbone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `4` | periodic herringbone repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for brick firing, chipping, and mortar variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `redclay` | herringbone brick paver style (redclay, charcoal, terracotta) |
| `-tint #RRGGBB` |  | optional base brick #RRGGBB hex color \`tint\` override |
| `-wear wear` | `0.35` | weathering, edge chipping, and joint sand/grime wear (0..1) |

## kiln texwoodshingles

Synthesize seamless procedural split cedar shakes, tapered red-cedar shingles, and moss-crested scalloped wood shingles PBR texture maps.

```sh
kiln texwoodshingles [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `4` | periodic course repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for wood grain, shake width, and moss variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `weathered` | wood shingle roofing style (weathered, cedar, scalloped) |
| `-tint #RRGGBB` |  | optional base wood #RRGGBB hex color \`tint\` override |
| `-wear wear` | `0.35` | weathering, splits, lichen, and moss wear (0..1) |

## kiln texmossybark

Synthesize seamless procedural old-growth oak bark with moss, peeling paper-birch bark, and flaky redwood pine bark PBR textures.

```sh
kiln texmossybark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `oak` | tree bark surface style (oak, birch, pine) |
| `-tint tint` | `forest` | woodland bark and moss tint (forest, emerald, autumn, lichen, charred) |
| `-wear wear` | `0.4` | moss and lichen growth coverage wear intensity (0..1) |

## kiln texsandstonewall

Synthesize seamless procedural Sahara ashlar sandstone, Petra rose-red stratified temple masonry, and sun-baked adobe mudbrick plaster PBR maps.

```sh
kiln texsandstonewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | masonry course repeat factor per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for block layout, strata, and erosion |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `ashlar` | sandstone masonry style (ashlar, petra, adobe) |
| `-tint #RRGGBB` |  | optional base sandstone #RRGGBB hex color \`override\` |
| `-wear factor` | `0.35` | wind erosion, plaster spalling, and mortar recession factor (0..1) |

## kiln texwetconcrete

Synthesize seamless procedural rain-slicked concrete sidewalk, wet underground parking garage, and storm-drenched brutalist rooftop PBR maps.

```sh
kiln texwetconcrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out directory` |  | output directory for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | concrete slab repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for slab variation, cracks, and puddles |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `sidewalk` | wet concrete surface style (sidewalk, garage, rooftop) |
| `-tint #RRGGBB` |  | optional base concrete #RRGGBB hex color \`override\` |
| `-wear factor` | `0.35` | puddle coverage, wetness contrast, and surface wear factor (0..1) |

## kiln texlayer

Mix image-based PBR texture sets (Principled BSDF inputs as maps or constants) under masks from curvature, cavity, AO, height, noise or a file through a Color Ramp, as Blender Mix Shader stacks, into one glTF texture set and \*.material.yaml.

```sh
kiln texlayer [flags] <spec.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-masks` |  | also write each layer's final mix factor as mask-\<nn>-\<layer>.png |
| `-out-dir directory` |  | output directory for albedo.png, normal.png, orm.png, height.png, emissive.png (when a layer glows) and \<name>.material.yaml (default out/\<name>-layered) |
| `-size pixels` |  | square output pixels overriding the spec's size (16-4096) |

## kiln texspritelight

Generate normal, specular, roughness, AO and parallax height maps for hand-drawn 2D sprites from their alpha.

```sh
kiln texspritelight [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ambient color` | `#262633` | preview ambient light CSS color |
| `-ao-radius radius` | `4` | ambient occlusion search radius in pixels (0 off) |
| `-ao-strength strength` | `1` | ambient occlusion strength |
| `-atlas file` |  | atlas JSON file of the sheet (kiln sprite's kiln or texturepacker, kiln texatlas's json, phaser or unity); each frame is processed alone |
| `-bevel width` | `8` | bevel width in pixels over which the height rises from the alpha edge |
| `-depth fraction` | `1` | height the bevel reaches as a fraction of its width |
| `-engine engine` | `generic` | target engine: generic or unity or godot (OpenGL normals, green up), unreal (DirectX, green down) or nsgo (NSGo Game's lights2d, green down) |
| `-flip-y` |  | write DirectX normals (green down) whatever -engine says |
| `-height-mask file` |  | optional height mask file the size of -in whose luminance embosses the sprite |
| `-in file` |  | sprite or sprite sheet PNG file with alpha (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#ffffff` | preview lights' CSS color |
| `-light-radius pixels` |  | preview point light's reach in pixels (default 2.5 times the sprite's longer side) |
| `-light-z height` | `32` | preview point light's height in pixels above the sprite, lights2d's Light.Height |
| `-maps maps` | `normal,specular,roughness,ao` | comma-separated maps to write: normal, specular, roughness, ao, height |
| `-mask-strength pixels` | `4` | pixels of height a white -height-mask pixel adds (negative carves) |
| `-name name` |  | base name of the outputs (default: -in's file name without extension) |
| `-occluder x,y,w,h` |  | x,y,w,h rectangle in the sprite's pixels that casts shadows in the preview (repeatable) |
| `-out-dir directory` |  | output directory for \<name>\_\<map>.png (required) |
| `-preview file` |  | write a contact sheet PNG file of the sprite lit as NSGo Game's lights2d shades it: a point light at -preview-frames positions around it, ambient alone and a directional light |
| `-preview-frames number` | `8` | number of point light positions on the -preview sheet, 1 to 64; the GIF has four times as many |
| `-preview-gif file` |  | write an animated GIF file of the point light orbiting the sprite |
| `-profile profile` | `round` | bevel profile: round, linear, flat-top or pillow (rises over the whole frame, ignoring -bevel's width) |
| `-relief pixels` |  | pixels of height per unit of high-passed luminance added inside the sprite (0 off) |
| `-relief-radius pixels` | `2` | Gaussian sigma in pixels of the high-pass that -relief keeps detail finer than |
| `-roughness roughness` | `0.6` | roughness in \[0..1\] of an unoccluded pixel; creases are rougher |
| `-specular intensity` | `0.5` | specular intensity in \[0..1\] of an unoccluded white pixel |

## kiln texbevel

Generate beveled height, tangent-space normal and directional-lit embossed maps from an icon or decal mask.

```sh
kiln texbevel [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cutoff threshold` | `0.5` | foreground mask threshold (0..1) |
| `-directx` |  | flip normal green channel for DirectX (-Y) |
| `-height-out file` |  | output beveled grayscale heightmap PNG file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-angle degrees` | `315` | directional light azimuth in degrees for embossed output (0=top, 315=top-left) |
| `-light-elevation degrees` | `45` | directional light elevation in degrees (5..85) |
| `-normal-out file` |  | output tangent-space normal map PNG file |
| `-o file` |  | output directional-lit embossed RGBA PNG or JPEG file |
| `-profile profile` | `smooth` | bevel profile (linear, smooth, round or chisel) |
| `-source source` | `alpha` | mask channel source (alpha or luma) |
| `-strength strength` | `6` | normal gradient strength multiplier (0.1..32) |
| `-width pixels` | `8` | bevel inset width in pixels (1..128) |

## kiln texbleed

Extrude opaque edge RGB colors into transparent pixels while preserving alpha to prevent bilinear and mipmap halos.

```sh
kiln texbleed [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutoff threshold` |  | alpha threshold (0..254): pixels with alpha \<= threshold receive bled RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG file (required) |
| `-preserve-alpha` | `true` | keep the original alpha channel unchanged (false sets bled pixels to A=255 for inspection) |
| `-radius pixels` |  | maximum dilation passes in pixels (0 flood-fills the entire transparent region) |
| `-tile` |  | wrap 8-neighbor lookups across opposite edges for seamless textures |

## kiln texblend

Composite two textures with Blender Mix modes or Reoriented Normal Mapping (RNM).

```sh
kiln texblend [flags] <base.png> <layer.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | treat normal maps as DirectX (-Y-up) in normal-rnm mode |
| `-factor strength` | `1` | global blend strength in \[0, 1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask mask` |  | optional grayscale PNG mask modulating per-pixel blend factor |
| `-mode mode` | `mix` | blend mode: mix, multiply, screen, overlay, soft-light, add, subtract, darken, lighten or normal-rnm |
| `-o file` |  | output PNG file (required) |
| `-tile-layer factor` | `1` | repeat tiling factor for the layer texture (> 0) |

## kiln texbounds

Audit texture alpha bounds, recommend alpha mode and trim transparent borders.

```sh
kiln texbounds [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` |  | alpha cutoff value (0..254); pixels with A > threshold count as visible |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin pixels` |  | transparent border padding in pixels (0..256) around the trimmed bounding box when writing -o |
| `-o file` |  | optional output PNG file for the trimmed texture |
| `-pow2` |  | expand trimmed canvas centered up to the next power-of-two width and height when writing -o |
| `-square` |  | pad trimmed canvas centered to a square (max(w,h) x max(w,h)) when writing -o |

## kiln texchan

Swizzle, invert, extract or combine RGBA texture channels and convert normal map Y polarity.

```sh
kiln texchan [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha file` |  | grayscale/luminance mask file to inject into the output alpha channel (bilinearly resized if needed) |
| `-flip-normal-y` |  | invert green channel (255 - g) to convert between OpenGL (+Y) and DirectX (-Y) normal maps |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG file (required) |
| `-premul` |  | premultiply output RGB channels by output alpha (excludes -unpremul) |
| `-renormalize` |  | renormalize RGB channels as a unit tangent-space normal vector |
| `-swizzle spec` | `rgba` | 4-token output RGBA channel spec using r, g, b, a, l (luminance), 0, 1, or uppercase R, G, B, A, L to invert |
| `-unpremul` |  | unpremultiply output RGB channels by output alpha (excludes -premul) |

## kiln texgamma

Convert texture color spaces and transfer functions (IEC 61966-2-1 sRGB/linear, power gamma, linear EV exposure, Rec.709 luma, Rec.709-to-sRGB).

```sh
kiln texgamma [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ev stops` |  | exposure stops (-10..10) applied in linear light for -op exposure |
| `-gamma exponent` | `2.2` | power-law exponent (0.05..10.0) for -op pow |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-op operation` | `srgb-to-linear` | color-space operation: srgb-to-linear, linear-to-srgb, pow, exposure, luma or rec709-to-srgb |
| `-preserve-alpha` | `true` | keep the input alpha channel unchanged (false sets output alpha to 255) |

## kiln texgrade

Color-grade PBR textures with HSV, levels, brightness/contrast, gamma, temperature, tint and invert.

```sh
kiln texgrade [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brightness offset` |  | additive brightness offset (-1..1) |
| `-contrast multiplier` | `1` | contrast multiplier pivoted around 0.5 (0..3) |
| `-gamma exponent` | `1` | gamma exponent pow(c, gamma) (0.1..5; >1 darkens, \<1 brightens) |
| `-hue degrees` |  | hue rotation in degrees (-180..180) |
| `-invert` |  | invert RGB channels while preserving alpha |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels-in min,max` | `0,1` | input levels remap min,max in 0..1 |
| `-o file` |  | output PNG or JPEG file (required) |
| `-saturation multiplier` | `1` | HSV saturation multiplier (0..3) |
| `-temp shift` |  | color temperature shift (-1 cool .. +1 warm) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex multiply tint |
| `-tint-strength strength` | `0.5` | tint blend strength (0..1) |
| `-value multiplier` | `1` | HSV value multiplier (0..3) |

## kiln texhist

Compute texture histograms, audit PBR albedo limits and normalize levels.

```sh
kiln texhist [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto-levels` |  | stretch per-channel \[p01, p99\] range to \[0, 255\] when writing -o |
| `-equalize` |  | apply luminance-preserving CDF histogram equalization when writing -o |
| `-fix-pbr` |  | clamp out-of-range albedo RGB into \[pbr-min, pbr-max\] when writing -o |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | optional output PNG or JPEG file for the normalized texture |
| `-pbr-max value` | `240` | maximum dielectric albedo sRGB value (1..255) |
| `-pbr-min value` | `30` | minimum dielectric albedo sRGB value (0..254) |
| `-strict` |  | exit non-zero when the PBR histogram audit fails |
| `-type type` | `albedo` | PBR texture map type (albedo, roughness, metallic, ao or generic) |

## kiln texlut

Generate or apply game-engine horizontal strip 3D color grading LUTs.

```sh
kiln texlut [flags] [input-image]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lut file` |  | horizontal strip 3D LUT PNG file for -mode apply |
| `-mode mode` | `apply` | operation mode (gen or apply) |
| `-o file` |  | output image file (required; .png for gen, .png/.jpg/.jpeg for apply) |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified in -mode apply |
| `-preset preset` |  | LUT look preset (identity, teal-orange, noir-bw, vintage-warm, cyber-magenta, bleach-bypass, forest-emerald or horror-desat; defaults to identity in gen mode) |
| `-size N` | `16` | LUT cube dimension N for -mode gen (8, 16 or 32; outputs N\*N x N strip PNG) |
| `-strength strength` | `1` | LUT blend strength for -mode apply (0..1) |

## kiln texmask

Generate binary threshold, Sobel edge, morphological erode/dilate or exact Euclidean SDF masks from textures.

```sh
kiln texmask [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-invert` |  | invert output mask values |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `sdf` | mask mode (sdf, threshold, sobel, erode or dilate) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-radius pixels` | `2` | morphological disk kernel radius in pixels for erode/dilate modes (1..32) |
| `-softness width` |  | smoothstep feather width for threshold mode (0..0.5) |
| `-source source` | `luma` | input channel source (luma, alpha, r, g or b) |
| `-spread pixels` | `16` | SDF max distance spread in pixels (1..128) |
| `-threshold threshold` | `0.5` | foreground threshold (0..1) |

## kiln texnoise

Generate strictly 2D-seamless procedural noise PNG textures.

```sh
kiln texnoise [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a color` | `#000000` | low-value hex color (#RRGGBB) |
| `-color-b color` | `#ffffff` | high-value hex color (#RRGGBB) |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 (0.1..4) |
| `-gain persistence` | `0.5` | amplitude persistence per octave (0.1..0.9) |
| `-height pixels` | `256` | output height in pixels (16..2048) |
| `-invert` |  | invert output values (1 - x) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lacunarity multiplier` | `2` | integer frequency multiplier per octave (2..4) |
| `-o file` |  | output PNG file (required) |
| `-octaves octaves` | `4` | fractal octaves (1..8) |
| `-scale frequency` | `4` | integer periodic cell frequency (1..64) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `fbm` | noise type (perlin, fbm, ridged, voronoi-f1, voronoi-edge, voronoi-color, marble or wood-rings) |
| `-width pixels` | `256` | output width in pixels (16..2048) |

## kiln texoutline

Add solid antialiased outline, radial outer glow and blurred drop shadow to transparent sprites or icons.

```sh
kiln texoutline [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutoff value` | `128` | minimum alpha value (0..255) treated as foreground |
| `-expand` |  | auto-pad the canvas so outline, glow and shadow never clip |
| `-glow-color color` | `#ffdd44` | outer glow hex color (#RRGGBB or #RRGGBBAA) |
| `-glow-intensity intensity` | `0.8` | outer glow intensity multiplier (0..2) |
| `-glow-radius pixels` |  | outer radial glow radius in pixels (0..64) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG file (required) |
| `-outline-color color` | `#000000` | outline hex color (#RRGGBB or #RRGGBBAA) |
| `-outline-width pixels` | `2` | solid outline width in pixels (0..64) |
| `-shadow-blur pixels` |  | drop shadow Gaussian blur radius in pixels (0..32) |
| `-shadow-color color` | `#000000` | drop shadow hex color (#RRGGBB or #RRGGBBAA) |
| `-shadow-dx pixels` |  | drop shadow horizontal offset in pixels |
| `-shadow-dy pixels` |  | drop shadow vertical offset in pixels |
| `-shadow-opacity opacity` | `0.5` | drop shadow opacity (0..1) |

## kiln texquant

Quantize textures to N colors or retro console palettes with optional dithering.

```sh
kiln texquant [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-colors N` | `16` | target color count N for median-cut palette (2..256) |
| `-dither mode` | `bayer4` | dithering mode (none, bayer4, bayer8 or floyd) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-palette palette` | `median-cut` | quantization palette (median-cut, gameboy, pico8, nes, cga, c64 or ps1-5bit) |
| `-preserve-alpha` | `true` | preserve input alpha channel in output |
| `-strength strength` | `1` | dithering strength (0..1) |

## kiln texramp

Generate procedural color ramp, particle glow, vignette, checker or calibration grid PNG textures.

```sh
kiln texramp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | orientation angle in degrees for linear and angular ramps |
| `-cells count` | `8` | subdivision count per axis for checker and grid types (2..128) |
| `-gamma exponent` | `1` | falloff curve exponent (0.1..8.0) |
| `-gradient file` |  | also write the ramp's colours as an NSGo Game gradient resource file \<name>.gradient.yaml, stop for stop, or with extra stops where -gamma or -smooth bends the mix |
| `-height pixels` | `256` | output height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width pixels` | `2` | grid line thickness in pixels for grid type (1..16) |
| `-o file` |  | output PNG file (required) |
| `-smooth` |  | use smoothstep interpolation between ramp stops instead of linear |
| `-stops stops` |  | comma-separated hex color stops (#RRGGBB or #RRGGBBAA with optional :pos in 0..1; defaults to #000000,#ffffff) |
| `-type type` | `linear` | ramp type (linear, radial, angular, diamond, checker or grid) |
| `-width pixels` | `256` | output width in pixels (1..4096) |

## kiln texseam

Make textures seamlessly tileable or audit border seam error.

```sh
kiln texseam [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-audit` |  | measure border seam error without writing an output image |
| `-axis axis` | `xy` | tiling axis (xy, x or y) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `blend` | seamless synthesis mode (blend, mirror or edge) |
| `-o file` |  | output PNG or JPEG file (required unless -audit) |
| `-overlap fraction` | `0.25` | border feathering overlap fraction (0.05..0.5) |

## kiln texsheet

Pack ordered frames into a flipbook sprite sheet or unpack a sheet into frames.

```sh
kiln texsheet [flags] <frame1> [frame2 ...] | <sheet.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg color` | `transparent` | background fill color (transparent, #RRGGBB or #RRGGBBAA; pack mode) |
| `-cell-size WxH` |  | target cell resolution WxH in pixels for pack mode (defaults to first frame size) |
| `-cols N` |  | grid columns N (0 = auto ceil(sqrt(frames)) in pack mode; >= 1 required in unpack mode) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-frames N` |  | maximum frames N to unpack (0 = cols\*rows; unpack mode) |
| `-meta file` |  | optional output JSON manifest file with normalized UV rects (pack mode) |
| `-mode mode` | `pack` | operation mode (pack or unpack) |
| `-o .png` |  | output sprite sheet .png file (required in pack mode) |
| `-out-dir directory` |  | output directory for unpacked frame\_NNN.png files (required in unpack mode) |
| `-padding pixels` |  | padding in pixels between adjacent grid cells (>= 0) |
| `-rows N` |  | grid rows N (>= 1 required in unpack mode) |

## kiln texstamp

Composite a decal, logo, stencil or grime overlay onto a texture.

```sh
kiln texstamp [flags] <base-image> <decal-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend mode` | `normal` | blend mode (normal, multiply, screen, overlay or add) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output image file (required; .png, .jpg or .jpeg) |
| `-opacity opacity` | `1` | stamp opacity (0..1) |
| `-rotate degrees` |  | clockwise rotation in degrees around stamp center |
| `-scale scale` | `1` | uniform decal scale factor (> 0) |
| `-tile` |  | wrap out-of-bounds stamp pixels toroidally across opposite texture edges |
| `-u U` | `0.5` | normalized horizontal center U in 0..1 |
| `-v V` | `0.5` | normalized vertical center V in 0..1 |
| `-x coord` |  | pixel X center coord on base image (mutually exclusive with -u/-v) |
| `-y coord` |  | pixel Y center coord on base image (mutually exclusive with -u/-v) |
