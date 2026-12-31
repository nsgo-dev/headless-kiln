# Fix and optimise: repair, shrink, convert or report on a model you were given

Scan or AI mesh, wrong units, too many triangles, holes, LODs, baking, budgets, other formats. 5 to 10 calls. Every tool reads .glb .gltf .obj .stl .fbx .usda .usdc .usdz .dae .blend .ply .3mf and writes what the `-o` name says. Work in .glb and convert last: only .glb keeps every map, skin and clip.

## 1. Measure before touching anything

```sh
kiln inspect in.obj -topology | head -9
kiln check -budget desktop -require-whole-watertight in.obj | cut -c1-300
kiln views in.obj -size 380x300 -o before.png
```

Read off: `bounds` (metres? a person 1.8), triangles, materials, draw calls, textures; then boundary edges (holes), non-manifold, inconsistent (flipped faces), degenerate, duplicate, shells (loose bits). In `before.png` the model must stand upright and FRONT must show its face. If only a report is asked for, these three outputs are it; add `-json` to parse them and stop here.

## 2. The whole job: scan in, game asset out

Tried on a 144,000 triangle scan in centimetres, Z up, with holes, flipped and doubled faces, crumbs and noise. Result: 8,000 triangles, watertight, one material, same look, in a minute.

```sh
kiln pivot in.obj -axis-convert z-up-to-y-up -units cm-to-m -o a.glb
kiln meshclean a.glb -all -max-hole-edges 400 -o b.glb
kiln split b.glb -min-tris 200 -o c.glb | tail -1
kiln smooth c.glb -iterations 8 -o d.glb
kiln bakemaps d.glb -target-tris 8000 -size 2048 -device auto -lods 1,0.5,0.25,0.1 -o game.glb
kiln check -budget desktop -require-whole-watertight game.glb | cut -c1-300
kiln render d.glb -orbit 40,15 -size 700x550 -o high.png && kiln render game.glb -orbit 40,15 -size 700x550 -o low.png
```

1. `pivot`: leave out the flag you do not need. Units: `mm-to-m`, `in-to-m`, `ft-to-m`; size simply wrong: `-fit-height 1.8` or `-fit-size 0.3`; facing away: `-rotate-y 180`; lying on its side: `-rotate 90,0,0`. The origin goes to the middle of the bottom; `-origin center` or `keep` otherwise. Rigged models keep skin and clips.
2. `meshclean -all`: welds, drops doubled faces, fills holes, turns faces outward. Its line must say `boundary n->0, non-manifold n->0`. Raise `-max-hole-edges` for bigger holes; add `-fill-holes=false` when the openings are meant (a cup is fine, a cut-off bust, cloth and hair cards are not).
3. `split`: drops loose crumbs under 200 triangles. Look at what it leaves out (drop the `tail`) when the model has small real parts such as eyes or buttons. `-largest-only` keeps a single shell.
4. `smooth`: takes the jitter off a scan. Leave it out for a clean model or for hard edges.
5. `bakemaps`: decimates, unwraps, and bakes normal, AO, roughness, metal and colour of the detailed mesh onto the light one, with all LODs in one file (leave out `-lods` for a single mesh). With sharp detail to keep take `-size 4096`. `-maps-dir maps` also writes the PNGs, `-normal-format directx` for Unreal.

Compare `high.png` and `low.png`: same outline and colours, no dark blotches, also where the holes were.

**Only a repair asked for**: steps 2 and 3 on the file, which keep its triangles, with `-hard-angle 180` on a rounded thing for smooth shading everywhere; no `remesh`, which moves every vertex.

**A textured scan with holes**: the patches show stray bits of the texture. Bake from a copy whose holes stay open onto a new closed skin; the patches then take the colour around them:

```sh
kiln meshclean a.glb -all -fill-holes=false -o e.glb && kiln split e.glb -min-tris 200 -o e.glb >/dev/null && kiln smooth e.glb -iterations 8 -o open.glb
kiln remesh d.glb -resolution 300 -smooth 4 -target-tris 8000 -o low.glb
kiln bakemaps open.glb -low low.glb -unwrap-uv -size 2048 -device auto -lods 1,0.5,0.25 -o game.glb
```

Still not watertight, or shells that pass through each other and should be one (3D print, AI mesh)? Build a new skin and bake onto it:

```sh
kiln remesh c.glb -resolution 300 -smooth 4 -target-tris 8000 -o low.glb
kiln bakemaps d.glb -low low.glb -unwrap-uv -size 2048 -device auto -o game.glb
```

`-resolution` is cells along the longest side; parts thinner than two cells vanish. For a print stop after `remesh` and export .stl or .3mf.

A high and a low mesh both given: `kiln bakemaps high.glb -low low.glb -size 2048 -o baked.glb`, plus `-unwrap-uv` when the low one has no UVs. Rays that miss show as holes in the colour: `-cage-offset 0.02` (metres).

New UVs to paint on, or to bake onto without `-unwrap-uv`: `kiln uv low.glb -project slim -o low.uv.glb`, few charts, hardly any stretch, no overlap.

## 3. Only fewer triangles

A clean model with its own textures, a rigged character with clips, a prop:

```sh
kiln mesh in.glb -target-tris 15000 -o small.glb          # keeps UVs, textures, materials, skin, clips; or -decimate 0.4
kiln lodgen small.glb -ratios 1,0.5,0.25 -o lods.glb       # -out-dir lods for one file a level
```

A face is kept finer with `-protect character` (stands along Y) or `-protect 0,1.5,0.1,0.2` (x,y,z,radius). Triangles that keep a good silhouette: prop 1,000 to 5,000, character 10,000 to 30,000, hero 60,000 and up.

Levels of a model of many parts, such as a hydrant or a machine, lose whole sides and rings, never single bolts. Check them: `kiln lodgen small.glb -ratios 1,0.5,0.25 -out-dir lods && kiln meshlodcheck lods/*.glb` fails a level that lost a part, folded or tore, and says which.

A static prop ready for an engine, with LODs, colliders and icon: `kiln lodpack prop.glb -o pack`.

## 4. Budgets, draw calls, file size

Limits of `kiln check -budget`; errors must go, warnings are advice:

| preset | triangles | draw calls, materials | texture side | texture memory | file |
|---|---|---|---|---|---|
| mobile | 15,000 | 8 | 1024 | 16 MB | 5 MB |
| web | 30,000 | 16 | 2048 | 32 MB | 10 MB |
| nsgo | 50,000 | 8 | 2048 | 32 MB | 10 MB |
| desktop | 100,000 | 32 | 4096 | 128 MB | 50 MB |

Also `vr` (web with 4 draw calls), `console`, `hero` (250,000). Texture memory counts uncompressed: one 1024 map is 5.3 MB, one 2048 map 21 MB. This takes a 60,000 triangle character with 10 materials to mobile with its painted face and clips intact:

```sh
kiln budgetfit in.glb -profile mobile -o fit
kiln check -budget mobile fit/in.mobile.glb | cut -c1-300
```

It decimates, then bakes the materials into one atlas by the surface each covers. `atlas` alone needs `-mode rebake` for that: without it every material gets an equal tile, which turns faces and prints to mush. Only the file too big: `kiln glbopt small.glb -max-texture 1024 -texture-format auto -o light.glb`.

Ignore, and say so: slivers, ACMR, a few zero-area UV triangles, fewer than ten non-manifold edges after decimation.

## 5. Convert

```sh
kiln convert in.fbx -o out.glb          # anything to .glb; PNGs lying beside it go inside
kiln export out.glb -o out.fbx          # .fbx .usdz .usdc .obj .stl .3mf .step; -clip name for .usdz and .usdc
kiln gltfcheck out.glb && kiln inspect out.fbx | head -2
```

Read the result back: triangles and bounds must match. .fbx and .obj lose roughness and metal maps, .stl and .3mf all colour; the command says what it dropped, pass that on to the user. For Unity and Unreal send the .fbx plus `-maps-dir` PNGs, or the .glb.

## 6. Shape, colour or weights by formula

```sh
kiln meshformula in.glb 'x = cx + (x-cx)*(1-0.6*h)' -o out.glb # h: 0 foot, 1 top
```

Its help has twist, wave, moss, weights; node graphs: `kiln spec geonodes`.

## What goes wrong

- `missing-asset` for a texture nobody has: delete the line that names it (`map_Kd` in the .mtl) and say so.
- Black or inside-out patches: flipped faces: `kiln meshclean in.glb -orient -o out.glb`.
- Model looks faceted: normals missing or split: `kiln meshclean in.glb -weld-tol 0.0001 -recalc-normals -normal-angle 60 -o out.glb`.
- `meshclean` first on a model in centimetres welds nothing and on one in kilometres everything: `pivot` before it, tolerances are metres.
- Decimated or cleaned before looking: keep `in.*` untouched and give every step its own output.

Stop when the check has no errors, the before and after pictures match, and the read-back numbers are the ones asked for.
