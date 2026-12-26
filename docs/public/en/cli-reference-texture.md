---
title: Texture commands
description: The kiln tex commands, the tools that filter, pack, bake and audit textures, with their usage lines and flags, generated from the command table.
group: Reference
order: 52
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every `kiln tex…` command, with its usage line and flags: the tools that filter, pack, bake and audit textures. The procedural texture generators are on [Texture generators](cli-reference-gen-texture.md), and the [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.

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
| `-o dir` |  | output dir for PNG maps + \*.material.yaml (default out/\<name>), or output .glb file when a model input is given |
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
| `-in file` |  | input image file for standalone -dilate, -size or -pow2 processing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic source` |  | metallic source for -preset (defaults to 0.0) |
| `-normal file` |  | input normal map file to convert (excludes channel packing flags and -preset), or the detail normal map of -preset hdrp-detail |
| `-normal-strength factor` | `1` | scale normal XY tangent slope by factor (>= 0) and re-normalize; 0 flattens to (0,0,1) |
| `-o file` |  | output PNG file (required) |
| `-pow2` |  | round output width and height up to the next power of two |
| `-preset preset` |  | PBR channel packing preset: orm (R=AO, G=Roughness, B=Metallic), rma (R=Roughness, G=Metallic, B=AO), unity-mask (R=Metallic, G=AO, B=Detail, A=~Roughness), albedo-alpha (RGB=Albedo, A=Alpha) or hdrp-detail (R=desaturated -albedo, G=-normal Y, B=~-roughness, A=-normal X) |
| `-r source` |  | red channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-renormalize` |  | re-normalize every normal pixel to unit length 1.0 |
| `-roughness source` |  | roughness source for -preset (defaults to 1.0) |
| `-size N\|WxH` |  | output size N\|WxH (defaults to the largest input image size) |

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
| `-o dir` |  | short for -out-dir: the output dir |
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
| `-atlas-format format` | `json` | metadata format: json, phaser, godot, unity, libgdx, spine, starling, cocos2d or nsgo (the JSON NSGo Game's sprite.LoadAtlas loads, one file per -multipack page) |
| `-dilate pixels` | `1px` | -polygon: grow the opaque area by this many pixels (0-64, rounded up to whole pixels) before fitting the outline, as kiln cardfit does |
| `-extrude pixels` | `1` | outer edge bleed extrusion in pixels around each sprite (>= 0) |
| `-groups mode` | `parts` | .psd/.ora inputs: what each top-level layer group becomes, a mode: parts (one sprite merged from its layers), skins (a skin whose layers are sprites named \<skin>/\<layer>) or flatten (every layer its own sprite) |
| `-hidden mode` | `skip` | .psd/.ora inputs: what to do with hidden layers and groups, a mode: skip them, or keep them as if they were shown |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `2048` | maximum atlas width and height in pixels (16-8192) |
| `-multipack` |  | start a new page \<name>-\<n> whenever sprites no longer fit -max-size, instead of failing; libgdx, spine and godot list every page in one file |
| `-name name` | `atlas` | base name for output files (\<name>.png and \<name>.json, .tres, .atlas, .xml or .plist) |
| `-o dir` |  | short for -out-dir: the output dir |
| `-out-dir directory` |  | output directory for the packed atlas PNG and metadata file (required) |
| `-pad pixels` | `2` | transparent padding gutter in pixels between packed sprites (>= 0) |
| `-polygon` |  | pack sprites by their outline polygons, which may interlock where their rectangles would overlap, and write each sprite's mesh; keeps the rectangle packing when that is no larger (json, phaser, unity or cocos2d) |
| `-polygon-verts vertices` | `8` | -polygon: most outline vertices per sprite (4-64); a larger budget keeps more of a concave outline |
| `-pow2` | `true` | round atlas width and height up to minimal power of two |
| `-rotate` |  | let MaxRects turn sprites 90 degrees where they pack tighter, in the direction -atlas-format's engine reads (not godot, unity or nsgo) |
| `-scales scales` |  | comma-separated scales, such as 1,0.5: pack each scale of the sprites as its own variant, 1 as \<name> and others as \<name>@\<scale>x |
| `-threshold fraction` | `0.02` | -polygon: alpha fraction (0-1) a pixel must exceed for the outline to keep it, as kiln cardfit counts it |
| `-trim` | `true` | auto-trim transparent alpha borders while preserving original pivot offsets |

## kiln texarray

Stack same-size layer textures into a sliced sheet that engines import as a 2D texture array, with engine import settings, or into a KTX2 texture array.

```sh
kiln texarray [flags] [layer.png...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine engines` |  | comma-separated engines to write import settings for beside the sheet: unity (.meta), godot (.import), unreal (\<sheet>\_texarray.py building a Texture2DArray from the layer textures) or nsgo (.import.yaml, cutting the sheet into a texture array) |
| `-in png` |  | layer png or quoted glob such as 'layer\*.png' (sorted by name); further layers follow as arguments, or repeat -in; layers keep the order given |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `columns` | sheet layout: columns (one row), rows (one column) or grid (the factor pair of the layer count closest to square) |
| `-linear` |  | the layers are linear data such as ORM or masks |
| `-mips` | `true` | give each slice mipmaps: the engines generate them on import, and a .ktx2 holds them |
| `-normal` |  | the layers are tangent-space normal maps (linear, in each engine's normal format) |
| `-o file` |  | output file (required): a .png sheet, or a .ktx2 2D texture array with one RGBA8 layer per input, which takes no -engine or -layout |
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

## kiln texblur

Blur or sharpen PBR textures with Gaussian, box, bilateral, directional, zoom or spin blurs, or unsharp, high-pass or Laplacian sharpening.

```sh
kiln texblur [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount strength` | `1` | sharpening strength for unsharp, highpass and laplacian modes (0..100) |
| `-angle degrees` |  | motion blur direction in degrees for directional mode, or the arc of spin mode (0 is 15 there) |
| `-center-x x` | `0.5` | normalized horizontal centre x of zoom and spin modes |
| `-center-y y` | `0.5` | normalized vertical centre y of zoom and spin modes |
| `-iterations passes` | `1` | passes of a blur mode (1..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-luma-only` |  | sharpen luminance only, keeping each pixel's chroma, in unsharp, highpass and laplacian modes |
| `-mode mode` | `gaussian` | filter mode: gaussian, box, bilateral, directional, zoom (radial towards -center-x,-center-y) or spin (rotational around it) blur; unsharp sharpening, highpass (the 0.5-centred detail layer) or laplacian (3x3 8-neighbour sharpening) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-premultiply` |  | filter a blur mode in premultiplied alpha, so transparent pixels do not bleed their colour into opaque ones; with -preserve-alpha=false the alpha is blurred too |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified |
| `-radius pixels` | `2` | filter radius in pixels (0.5..64): the Gaussian sigma of gaussian, unsharp and highpass, the half-width of box and directional, and the bilateral window (twice it without -sigma-space); unused by zoom, spin and laplacian |
| `-samples taps` |  | bilinear taps of directional, zoom and spin modes (2..128); 0 takes one per pixel step for directional and 16 for zoom and spin |
| `-sigma-color value` | `0.15` | range sigma value for bilateral mode (0.01..1.0) |
| `-sigma-space pixels` |  | spatial Gaussian sigma in pixels for bilateral mode (0.1..64), making -radius the window's half-width; 0 uses -radius as the sigma |
| `-strength fraction` | `0.15` | zoom blur length as a fraction of the distance to the centre (0..1) |
| `-threshold threshold` |  | minimum luma detail threshold for unsharp, highpass and laplacian modes (0..1) |
| `-wrap` |  | wrap coordinates toroidally so seamless textures stay tileable across borders |

## kiln texdiff

Compare two PNG or JPEG images with regression metrics and visual diff output.

```sh
kiln texdiff [flags] <image-a> <image-b>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplify factor` | `8` | visual error amplification factor (1..64) |
| `-compare-alpha` |  | include the alpha channel in metrics and mismatch detection |
| `-fail-on-diff` |  | exit 1 when any pixel differs beyond -tolerance, whatever -max-mismatch-pct and -min-psnr allow |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-mismatch-pct P` | `0.5` | maximum mismatched pixel percentage P (0..100) for pass |
| `-min-psnr dB` |  | minimum PSNR in dB for pass (0 disables) |
| `-o file` |  | optional output PNG file for the visual diff image |
| `-strict` |  | exit non-zero when the comparison fails thresholds |
| `-tolerance N` | `3` | per-channel mismatch tolerance N (0..255) |
| `-visual mode` | `heatmap` | visual diff mode (heatmap, abs, overlay, side-by-side or panel, a labelled A \| B \| DIFF sheet with the mismatched pixels boxed) |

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
| `-pad l,t,r,b` |  | canvas padding l,t,r,b or uniform N in pixels (>= 0) |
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
| `-wrap` | `true` | enable seamless periodic wrapping for tileable game textures |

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
| `-wrap` | `true` | enable periodic toroidal wrapping for tileable game heightmaps |

## kiln texroughness

Synthesize a physically calibrated PBR roughness or gloss map from an albedo or heightmap texture.

```sh
kiln texroughness [flags] <input-image>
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
| `-o file` |  | output 8-bit grayscale RGBA PNG or JPEG file (required) |
| `-preset preset` |  | material preset whose roughness range and variance weight replace the defaults of -min, -max and -variance-weight: metal, stone, wood, plastic, fabric, wet |
| `-radius radius` | `2` | local variance window radius in pixels (1..32) |
| `-variance-weight weight` | `0.35` | local micro-contrast variance weight (0..1) |
| `-wrap` | `true` | enable seamless periodic wrapping for tileable game textures |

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
| `-wrap` | `true` | enable periodic toroidal wrapping for tileable game textures |

## kiln texcurvature

Bake a signed curvature, convexity edge-wear, or concave cavity map from a heightmap or normal map.

```sh
kiln texcurvature [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur sigma` |  | Gaussian post-smoothing sigma in pixels (>=0, 0 disables) |
| `-contrast contrast` | `1` | output tonal contrast (>0) |
| `-directx` |  | flip normal map green channel for DirectX (-Y-up) tangent-space normal maps |
| `-input kind` | `height` | input map kind: height (luminance heightmap) or normal (tangent-space normal map) |
| `-invert` |  | invert the output mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `signed` | output curvature mode: signed (0.5 flat), convex (edge-wear mask), or concave (cavity grime mask) |
| `-multi-scale` |  | average every dyadic sampling scale 1, 2, 4, ... up to -radius instead of blending -radius with -radius/2 |
| `-o file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `2` | multi-scale curvature sampling radius in pixels (1..16) |
| `-strength strength` | `4` | curvature amplitude strength multiplier (>0) |
| `-wrap` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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
| `-wrap` |  | enable periodic toroidal wrapping for seamless tileable masks |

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
| `-blend mode` | `replace` | relief blend mode: replace (shaded relief), overlay (albedo relief pop), or multiply |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-angle degrees` | `315` | directional light azimuth in degrees, clockwise from the top as on texbevel (0=top, 90=right, 315=top-left) |
| `-light-color #RRGGBB` | `#ffffff` | highlight tint #RRGGBB or #RGB hex color |
| `-light-elevation degrees` | `45` | directional light elevation in degrees (5..89) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-shadow-color #RRGGBB` | `#000000` | shadow tint #RRGGBB or #RGB hex color |
| `-specular intensity` |  | Blinn-Phong specular highlight intensity (0..1) |
| `-strength strength` | `2` | relief normal gradient strength multiplier (>0) |
| `-wrap` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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
| `-wrap` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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
| `-pow2` |  | pad the output canvas to the next power-of-two dimensions |
| `-square` |  | pad the output canvas into a square (max(w, h) x max(w, h)) |
| `-threshold cutoff` | `0.01` | auto-trim cutoff in \[0..1\] |
| `-trim-by mode` | `alpha` | auto-trim mode: alpha (alpha > threshold) or corner (RGB distance from top-left pixel > threshold) |
| `-width pixels` |  | explicit crop width in pixels (>0; disables -auto) |
| `-x pixels` |  | explicit crop origin X in pixels (>=0) |
| `-y pixels` |  | explicit crop origin Y in pixels (>=0) |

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

## kiln texnormalblend

Blend base and detail tangent-space normal maps (RNM, Whiteout, UDN, Linear).

```sh
kiln texnormalblend [flags] <base.png> <detail.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-directx` |  | read the base normal map as DirectX (-Y, green down) instead of OpenGL (+Y) |
| `-base-strength strength` | `1` | base normal XY slope strength (0..4) |
| `-detail-directx` |  | read the detail normal map as DirectX (-Y, green down) instead of OpenGL (+Y) |
| `-detail-strength strength` | `1` | detail normal XY slope strength (0..4) |
| `-detail-tile tiling` | `1` | detail UV tiling factor (>0) |
| `-directx` |  | write the output normal map as DirectX (-Y, green down) instead of OpenGL (+Y) |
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
| `-directx` |  | write the normal map in the DirectX convention (-Y, green down) instead of OpenGL's (+Y) |
| `-filter filter` | `sobel` | gradient filter: sobel, scharr, prewitt, or central |
| `-in file` |  | input heightmap file (PNG or JPEG, required) |
| `-invert` |  | invert height values before differentiating |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output 8-bit RGBA PNG normal map file (required) |
| `-strength multiplier` | `2` | slope multiplier before normalization (> 0) |
| `-wrap` | `true` | wrap border sampling seamlessly for tileable heightmaps (clamp when false) |

## kiln texheightbake

Bake tangent-space normal, horizon AO and curvature maps from a heightmap image.

```sh
kiln texheightbake [flags] <heightmap-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao-radius pixels` | `8` | horizon ray-march radius in pixels for ambient occlusion (1..32) |
| `-ao-strength intensity` | `1.5` | ambient occlusion intensity (0..4) |
| `-curvature-strength multiplier` | `4` | discrete Laplacian curvature multiplier (0.1..16) |
| `-directx` |  | invert green channel for DirectX -Y normal convention |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o dir` |  | short for -out-dir: the output dir |
| `-out-dir directory` |  | output directory for normal.png, ao.png, curvature.png and heightbake.json (required) |
| `-strength multiplier` | `4` | normal gradient multiplier (0.1..32) |
| `-wrap` | `true` | wrap coordinates toroidally so seamless heightmaps stay tileable across borders |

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
| `-o dir` |  | short for -out-dir: the output dir |
| `-order order` | `row-major` | grid traversal order: row-major or col-major |
| `-out-dir directory` |  | output directory for numbered PNG frames (required) |
| `-prefix prefix` | `frame_` | output filename prefix (\<prefix>000.png, ...) |
| `-rows rows` | `4` | grid rows (>=1) |
| `-skip-empty` |  | skip frames where every pixel has alpha == 0 |
| `-spacing pixels` |  | gap in pixels between adjacent cells (>=0) |
| `-trim` |  | trim transparent border (alpha == 0) per frame |

## kiln texnormal2height

Reconstruct a grayscale height or displacement map from a tangent-space normal map via multi-scale Poisson integration.

```sh
kiln texnormal2height [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | read the input as a DirectX (-Y, green down) normal map instead of an OpenGL (+Y) one |
| `-in file` |  | input tangent-space normal map PNG or JPEG file (required) |
| `-invert` |  | invert final grayscale heightmap |
| `-iterations iterations` | `64` | Gauss-Seidel relaxation iterations per pyramid level (1..1024) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize` | `true` | stretch reconstructed height to \[0, 1\] (false centers around 0.5 scaled by -scale) |
| `-o file` |  | output grayscale heightmap PNG or JPEG file (required) |
| `-scale multiplier` | `1` | height scale multiplier (>0) before clamping to \[0, 1\] |
| `-wrap` | `true` | use seamless toroidal boundary conditions |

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
| `-o file` |  | quilt: output PNG file; each companion is written beside it as \<name>\_\<companion>.png (required) |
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
| `-format format` |  | block format of -o and -dds: bc1, bc3, bc4, bc5, bc7, etc2, etc2-rgba, eac-r11, eac-rg11, astc4x4 (astc4 is astc4x4); BC4 and EAC R11 store red, BC5 and EAC RG11 red and green, and these four are linear only (default -role's format, else UASTC for -o) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | optional output JSON file holding the report: each level's size, file and alpha coverage, and the source, filter and outputs |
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

## kiln texunpack

Unpack a packed ORM, Unity MaskMap, MRA, or RGBA texture into individual grayscale PNG channel maps.

```sh
kiln texunpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels filter` |  | optional channel subset filter from r, g, b, a (e.g. rgb or rg) |
| `-in file` |  | input packed RGBA PNG or JPEG file (required) |
| `-invert-channels invert` |  | optional channels to invert as 255-v (e.g. a for Unity smoothness to roughness) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o dir` |  | short for -out-dir: the output dir |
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
| `-o file` |  | output opaque RGBA PNG emissive map file (required) |
| `-softness width` | `0.1` | smooth knee feather width in \[0, 1\] |
| `-threshold threshold` | `0.75` | Rec.709 luminance threshold in \[0, 1\] for luma and chroma modes |
| `-tint #RRGGBB` |  | optional #RRGGBB hex tint multiplied onto extracted emissive pixels |
| `-tolerance tolerance` | `0.25` | Euclidean RGB distance tolerance in (0, 1.74\] for color mode |
| `-wrap` | `true` | wrap glow blur seamlessly across image borders for tileable textures |

## kiln textrim

Auto-crop transparent or solid-color margins from sprites and UI icons with padding, canvas snapping, and pivot reporting.

```sh
kiln textrim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` | `1` | lowest alpha value (1..255) a pixel needs to be kept in alpha mode; pixels below it are trimmed |
| `-bg-color color` |  | background hex color (#RRGGBB or #RGB) for color mode; defaults to top-left pixel when empty |
| `-even` |  | round output width and height up to even numbers |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `alpha` | trim mode: alpha or color |
| `-o file` |  | output PNG file (required) |
| `-padding pixels` |  | uniform transparent border in pixels (>= 0) around the trimmed sprite |
| `-pow2` |  | round output width and height up to the next power of two, centered |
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
| `-flip-y` |  | invert green channel (G = 255 - G) to convert OpenGL \<-> DirectX normal maps |
| `-horizontal` |  | mirror horizontally (left-right) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map` |  | transform tangent-space normal (nx, ny) vectors consistently with the spatial operation |
| `-o file` |  | output PNG file (required) |
| `-rotate degrees` |  | clockwise rotation degrees (0, 90, 180 or 270; negative multiples of 90 accepted) |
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
| `-o file` |  | output PNG file (required) |
| `-offset-x pixels` | `4` | shadow horizontal displacement in pixels (0 for centered outer glow) |
| `-offset-y pixels` | `4` | shadow vertical displacement in pixels (0 for centered outer glow) |
| `-opacity [0..1]` | `0.65` | shadow opacity multiplier in \[0..1\] |
| `-shadow-only` |  | output only the shadow layer without compositing the sprite on top |
| `-spread pixels` |  | circular alpha dilation radius in pixels applied before blurring (>= 0) |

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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-pivot-x pivot` | `0.5` | normalized horizontal rotation pivot in \[0..1\] |
| `-pivot-y pivot` | `0.5` | normalized vertical rotation pivot in \[0..1\] |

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
| `-o file` |  | output PNG or JPEG file (required) |
| `-preset preset` | `none` | look preset (none, cinematic, warm, cold, noir, vintage or cyberpunk) |
| `-saturation multiplier` | `1` | saturation multiplier (0..4) |
| `-temperature shift` |  | white-balance temperature shift (-1 cool blue .. +1 warm amber) |
| `-tint shift` |  | white-balance tint shift (-1 green .. +1 magenta) |
| `-vibrance boost` |  | vibrance boost (-1..1; boosts muted colors more than vivid colors) |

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
| `-o file` |  | output repaired normal map PNG or JPEG file (required) |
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
| `-bleed iterations` |  | bleed and unpremultiply modes: anti-halo RGB dilation iterations into alpha==0 pixels (>=0; defaults to 8 in bleed mode) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | perform premultiply, unpremultiply, and flatten in linear light (sRGB \<-> linear) |
| `-mode mode` | `premultiply` | alpha mode: premultiply, unpremultiply, bleed, or flatten |
| `-o file` |  | output 8-bit RGBA PNG file (required) |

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
| `-mix strength` | `1` | color-grading blend strength in \[0..1\] for apply mode |
| `-mode mode` |  | workflow mode: identity (generate 3D LUT) or apply (grade image with LUT); defaults to identity when -in is empty, apply when -in and -lut are set |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-size size` | `16` | cube size in \[4..64\] for strip layout (produces size\*size x size, e.g. 16 -> 256x16) |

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
| `-mix weight` | `1` | blend weight in \[0..1\] between original and swapped color |
| `-mode mode` | `exact` | swap mode: exact, nearest, or preserve-luma |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-softness width` |  | smooth edge feather width in \[0..1\] around tolerance |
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
| `-o file` |  | output PNG file (required for hcross, vcross, strip, equirect) |
| `-out-dir directory` |  | output directory for 6 face PNGs (required for faces) |
| `-prefix prefix` | `sky` | filename prefix for faces layout (\<prefix>\_px.png, ...) |
| `-yaw degrees` |  | horizontal skybox rotation in degrees |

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
| `-light id` |  | id of the spot or point light in -scene |
| `-linear` |  | write the cookies' transmittance linear instead of sRGB-encoded; the profiles are always linear 16-bit |
| `-name name` |  | base name of the output files (default: the IES file's name) |
| `-o dir` |  | short for -out-dir: the output dir |
| `-out-dir directory` |  | output directory for \<name>\_\<output>.png (required) |
| `-outputs outputs` | `all` | comma-separated outputs: profile (1D, vertical angle), latlong (horizontal by vertical angle), spot (spot cookie), cube (point cubemap cookie), preview (floor and wall lit by the profile), or all |
| `-preview WxH` | `512x256` | preview WxH in pixels |
| `-profile-width pixels` | `256` | 1D profile width in pixels |
| `-scene file` |  | scene file to edit in place, rewritten with two-space indents and its comments kept: the spot light -light gets the spot cookie, turned to the light's own frame, as its projector, its outerCone the cookie's half angle and its innerCone one degree inside it, and a point light gets the cube cookie |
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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-o file` |  | output contact-sheet PNG file (required) |
| `-padding pixels` |  | gap in pixels between adjacent cells (>=0) |
| `-pow2` |  | pad output canvas up to power-of-two dimensions (top-left anchored) |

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
| `-require-pow2` |  | fail if width or height is not a power of two |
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
| `-o file` |  | output blended 8-bit RGBA PNG file (required) |
| `-offset offset` |  | height bias offset added to material A in \[-1, 1\] |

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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-o file` |  | output opaque 8-bit RGBA PNG file (required) |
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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-o dir` |  | short for -out-dir: the output dir |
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
| `-exponent exponent` | `2.2` | power-curve exponent (> 0, out = c^exponent) for gamma mode |
| `-exposure stops` |  | linear exposure stops in \[-6, 6\] (scaled by 2^exposure) for aces and reinhard modes |
| `-in file` |  | input texture image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `to-linear` | conversion mode (to-linear, to-srgb, gamma, aces or reinhard) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |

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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-o dir` |  | short for -out-dir: the output dir |
| `-orm file` |  | optional packed glTF ORM PNG/JPEG file (G=roughness, B=metallic) |
| `-out-dir directory` |  | output directory for diffuse.png, specular.png, and glossiness.png (required) |
| `-pack-gloss-alpha` |  | pack glossiness into specular.png alpha channel |
| `-prefix prefix` |  | optional filename prefix prepended to output PNGs |
| `-roughness file` |  | optional linear Roughness PNG/JPEG file (overrides -orm green channel) |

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
| `-o file` |  | output PNG grayscale map file (required) |
| `-preserve-alpha` | `true` | preserve input alpha channel instead of forcing opaque alpha |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color multiplied onto grayscale values |
| `-weights r,g,b` | `0.2126,0.7152,0.0722` | comma-separated r,g,b channel-mixer weights for weights mode |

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
| `-o file` |  | output PNG file (required) |
| `-scale factor` |  | integer scale factor (0 = algo default; 2/4/8 for scale2x/eagle2x, 3/9 for scale3x, 1..16 for nearest) |
| `-wrap` |  | sample borders toroidally for seamlessly tiling pixel-art tilesets |

## kiln texspritetint

Generate hit-flash, status-effect and silhouette sprite variants while preserving alpha.

```sh
kiln texspritetint [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-scale multiplier` | `1` | output alpha multiplier in \[0..1\] for ghost/fading variants |
| `-blend mode` | `tint` | blend mode: tint, flash, multiply, screen, or silhouette |
| `-color color` | `#ffffff` | RGB hex color (#RRGGBB); overrides preset color when passed |
| `-in file` |  | input transparent PNG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix strength` | `0.75` | effect blend strength in \[0..1\] |
| `-o file` |  | output PNG file (required) |
| `-preset preset` | `custom` | status-effect preset: custom, hit-flash, poison, frozen, burn, petrified, ghost, gold, shadow, or silhouette |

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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-saturation multiplier` | `1` | saturation multiplier \[0..4\] for hsv mode |
| `-shadow #RRGGBB` | `#1a1033` | shadow #RRGGBB color for duotone/tritone |
| `-target-hue degrees` |  | target hue in degrees \[0..360) for selective hsv or colorize |
| `-target-saturation value` | `0.7` | target saturation value \[0..1\] for colorize mode |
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
| `-frequency frequency` | `4` | wave, ripple, or turbulence frequency (>0) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `wave` | warp mode: wave, ripple, bulge, turbulence, polar, or cartesian |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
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
| `-directx` |  | read the input as a DirectX (-Y, green down) normal map instead of an OpenGL (+Y) one |
| `-in file` |  | input tangent-space normal map file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output opaque grayscale RGBA PNG or JPEG file (required) |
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
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-severity severity` | `1` | deficiency or correction severity in \[0..1\] |
| `-type type` | `deuteranopia` | deficiency type: protanopia, deuteranopia, tritanopia, or achromatopsia |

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
| `-o file` |  | output PNG or JPEG file (required) |
| `-offset r,g,b` | `0,0,0` | additive RGB bias r,g,b (-1..1 per channel; overrides preset) |
| `-preset preset` | `custom` | color-matrix preset (custom, sepia, nightvision, infrared, cross-process, swap-rb, cyber-teal, warm-amber, bleached) |
| `-red r,g,b` | `1,0,0` | output red row weights r,g,b (overrides preset) |

## kiln texminimap

Render a top-down 2D game minimap and topographic contour map from a grayscale heightmap.

```sh
kiln texminimap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contours bands` | `10` | number of topographic contour bands in \[0..64\] (0 disables) |
| `-grid divisions` |  | tactical map grid divisions in \[0..32\] (0 disables) |
| `-height-scale scale` | `16` | relief gradient height scale (> 0) |
| `-hillshade strength` | `0.55` | directional sun relief shading strength in \[0..1\] |
| `-in file` |  | input grayscale heightmap PNG/JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output 8-bit opaque RGBA PNG minimap file (required) |
| `-style style` | `topo` | cartography style (topo, parchment, tactical or satellite) |
| `-sun-azimuth azimuth` | `315` | sun light azimuth in degrees (315 = NW) |
| `-water-level threshold` | `0.25` | sea-level elevation threshold in \[0..1\] |

## kiln texlayer

Mix image-based PBR texture sets (Principled BSDF inputs as maps or constants) under masks from curvature, cavity, AO, height, noise or a file through a Color Ramp, as Blender Mix Shader stacks, into one glTF texture set and \*.material.yaml.

```sh
kiln texlayer [flags] <spec.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-masks` |  | also write each layer's final mix factor as mask-\<nn>-\<layer>.png |
| `-o dir` |  | short for -out-dir: the output dir |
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
| `-directx` |  | write DirectX normals (green down) whatever -engine says |
| `-engine engine` | `generic` | target engine: generic or unity or godot (OpenGL normals, green up), unreal (DirectX, green down) or nsgo (NSGo Game's lights2d, green down) |
| `-height-mask file` |  | optional height mask file the size of -in whose luminance embosses the sprite |
| `-in file` |  | sprite or sprite sheet PNG file with alpha (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#ffffff` | preview lights' CSS color |
| `-light-radius pixels` |  | preview point light's reach in pixels (default 2.5 times the sprite's longer side) |
| `-light-z height` | `32` | preview point light's height in pixels above the sprite, lights2d's Light.Height |
| `-maps maps` | `normal,specular,roughness,ao` | comma-separated maps to write: normal, specular, roughness, ao, height |
| `-mask-strength pixels` | `4` | pixels of height a white -height-mask pixel adds (negative carves) |
| `-name name` |  | base name of the outputs (default: -in's file name without extension) |
| `-o dir` |  | short for -out-dir: the output dir |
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

## kiln texblend

Composite two textures with Blender Mix modes or Reoriented Normal Mapping (RNM).

```sh
kiln texblend [flags] <base.png> <layer.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | treat normal maps as DirectX (-Y-up) in normal-rnm mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask mask` |  | optional grayscale PNG mask modulating per-pixel blend factor |
| `-mix strength` | `1` | global blend strength in \[0, 1\] |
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
| `-alpha-threshold value` | `1` | lowest alpha value (1..255) a pixel needs to count as visible |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin pixels` |  | transparent border padding in pixels (0..256) around the trimmed bounding box when writing -o |
| `-o file` |  | optional output PNG file for the trimmed texture |
| `-pow2` |  | expand trimmed canvas centered up to the next power-of-two width and height when writing -o |
| `-square` |  | pad trimmed canvas centered to a square (max(w,h) x max(w,h)) when writing -o |

## kiln texchannel

Swizzle, invert, extract or combine RGBA texture channels and convert normal map Y polarity.

```sh
kiln texchannel [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a expr` |  | output A channel expr replacing its -swizzle token (see -r) |
| `-alpha file` |  | grayscale/luminance mask file to inject into the output alpha channel (bilinearly resized if needed) |
| `-b expr` |  | output B channel expr replacing its -swizzle token (see -r) |
| `-flip-y` |  | invert green channel (255 - g) to convert between OpenGL (+Y) and DirectX (-Y) normal maps |
| `-g expr` |  | output G channel expr replacing its -swizzle token (see -r) |
| `-invert-channels channels` |  | output channels from r, g, b, a to invert after -swizzle and the channel expressions (e.g. g, rgb, rgba) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | invert values derived from RGB in linear space through the sRGB transfer curves, keeping perceived midtones; alpha and constants invert as stored |
| `-o file` |  | output PNG file (required) |
| `-premul` |  | premultiply output RGB channels by output alpha (excludes -unpremul) |
| `-r expr` |  | output R channel expr replacing its -swizzle token: a token, luma, avg, min or max of RGB, or a constant in \[0,1\], each optionally after a 1- or ! prefix that inverts it |
| `-renormalize` |  | renormalize RGB channels as a unit tangent-space normal vector |
| `-swizzle spec` | `rgba` | 4-token output RGBA channel spec using r, g, b, a, l (luminance), 0, 1, or uppercase R, G, B, A, L to invert |
| `-unpremul` |  | unpremultiply output RGB channels by output alpha (excludes -premul) |

## kiln texgamma

Convert texture color spaces and transfer functions (IEC 61966-2-1 sRGB/linear, power gamma, linear EV exposure, Rec.709-to-sRGB).

```sh
kiln texgamma [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ev stops` |  | exposure stops (-10..10) applied in linear light for -op exposure |
| `-exponent exponent` | `2.2` | power-law exponent (0.05..10.0, out = c^exponent) for -op pow |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-op operation` | `srgb-to-linear` | color-space operation: srgb-to-linear, linear-to-srgb, pow, exposure or rec709-to-srgb |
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
| `-mix strength` | `1` | LUT blend strength for -mode apply (0..1) |
| `-mode mode` | `apply` | operation mode (gen or apply) |
| `-o file` |  | output image file (required; .png for gen, .png/.jpg/.jpeg for apply) |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified in -mode apply |
| `-preset preset` |  | LUT look preset (identity, teal-orange, noir-bw, vintage-warm, cyber-magenta, bleach-bypass, forest-emerald or horror-desat; defaults to identity in gen mode) |
| `-size N` | `16` | LUT cube dimension N for -mode gen (8, 16 or 32; outputs N\*N x N strip PNG) |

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

## kiln texoutline

Add solid antialiased outline, radial outer glow and blurred drop shadow to transparent sprites or icons.

```sh
kiln texoutline [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` | `128` | minimum alpha value (0..255) treated as foreground |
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

## kiln texquantize

Quantize textures to N colors, retro console or custom palettes or per-channel levels, with ordered or error-diffusion dithering and optional pixelation.

```sh
kiln texquantize [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-dither` |  | dither alpha to 0 or 255 with -dither, cutting at 128 |
| `-alpha-threshold value` | `1` | lowest alpha value counted in the median-cut palette and kept opaque by -binary-alpha (0..255) |
| `-binary-alpha` |  | snap alpha to 255 at or above -alpha-threshold and to 0 below it |
| `-colors N` | `16` | target color count N for the median-cut and grayscale palettes (2..256) |
| `-dither mode` | `bayer4` | dithering mode: none, bayer2, bayer4 or bayer8 (ordered), or floyd, atkinson, stucki or sierra-lite (error diffusion) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels steps` | `6` | quantization steps per channel for -palette levels (2..64) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-palette palette` | `median-cut` | quantization palette: median-cut, gameboy, pico8, nes, cga, c64, ps1-5bit, sweetie16, sepia, 1bit, grayscale (-colors evenly spaced grays), levels (-levels steps per channel) or a comma-separated #RRGGBB list |
| `-pixel-size N` | `1` | average blocks of NxN pixels into one macro-pixel before quantizing (1 keeps every pixel) |
| `-preserve-alpha` | `true` | preserve input alpha channel in output |
| `-serpentine` |  | alternate the scan direction on odd rows for the error-diffusion dithers |
| `-strength strength` | `1` | dithering strength (0..1) |

## kiln texseamless

Make textures seamlessly tileable or audit border seam error.

```sh
kiln texseamless [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-audit` |  | measure border seam error without writing an output image |
| `-axis axis` | `xy` | tiling axis (xy, x or y) |
| `-center-seam` |  | roll the result by half a tile on each tiling axis so the healed seam sits in the middle for inspection |
| `-double-size` |  | with -mode mirror, write the image beside its mirror copies, twice the size on each tiling axis, instead of folding it into the input size |
| `-high-pass strength` |  | even out low-frequency lighting before tiling: 0 disables it, up to 1 is the strength with a blur radius of a quarter of the shorter side, and above 1 is the blur radius in pixels |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `blend` | seamless synthesis mode: blend (half-offset cross-blend), mirror (mirror fold), edge (border feather) or offset (toroidal roll that moves the seam inside the tile, without blending) |
| `-o file` |  | output PNG or JPEG file (required unless -audit) |
| `-overlap fraction` | `0.25` | border feathering overlap fraction (0.05..0.5) |
| `-px-x pixels` |  | with -mode offset, horizontal roll in pixels, replacing -shift-x |
| `-px-y pixels` |  | with -mode offset, vertical roll in pixels, replacing -shift-y |
| `-sharpness sharpness` | `1` | blend and edge transition curve sharpness (> 0; above 1 steepens the raised cosine, below 1 softens it) |
| `-shift-x fraction` | `0.5` | with -mode offset, horizontal roll as a fraction of the width in \[0, 1) |
| `-shift-y fraction` | `0.5` | with -mode offset, vertical roll as a fraction of the height in \[0, 1) |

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
| `-u U` | `0.5` | normalized horizontal center U in 0..1 |
| `-v V` | `0.5` | normalized vertical center V in 0..1 |
| `-wrap` |  | wrap out-of-bounds stamp pixels toroidally across opposite texture edges |
| `-x coord` |  | pixel X center coord on base image (mutually exclusive with -u/-v) |
| `-y coord` |  | pixel Y center coord on base image (mutually exclusive with -u/-v) |
