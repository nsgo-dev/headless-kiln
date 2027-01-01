---
title: Mesh commands
description: The kiln mesh commands, the tools that edit, inspect and repair meshes, with their usage lines and flags, generated from the command table.
group: Reference
order: 51
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every `kiln mesh…` command, with its usage line and flags: the tools that edit, inspect and repair meshes. The procedural mesh generators are on [Mesh generators](cli-reference-gen-mesh.md), and the [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.

## kiln mesh

Run several geometry modifiers in one pass (repair, weld, Loop subdivision, mirror, Taubin smoothing, taper, twist, bend, lattice, cast, wave, shear, stretch, displace, shrinkwrap, solidify, array, QEM decimation, LOD chains, auto-UV unwrap, edge-split, weighted-normal, center, ground, normalize-size) and export to .glb, which keeps skins, vertex colours and PBR maps, or .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD, which warn about what they drop.

```sh
kiln mesh [flags] <scene.yaml|model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-shape name=file` |  | add a morph target name=file (repeatable) that moves each vertex to where file, the model deformed with the same meshes and vertices (such as a kiln mesh -bend output or a posed copy from another tool), holds it at rest, before the other modifiers, so decimation and -lods carry it; needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output |
| `-add-shapes sets` |  | add preset morph target sets, comma-separated: visemes (the 15 Oculus viseme\_ shapes), arkit (ARKit's 52 blend shapes) and vrm (VRM's 17 expressions, for a face painted on the base colour texture or in vertex colours, drawing lids and a mouth over it), generated procedurally on the face found on the model's head (Y up, facing +Z or -Z), and body (character-creator sliders body\_weight, body\_muscle, body\_height\_torso, body\_chest, body\_hips, body\_waist, body\_shoulders, body\_arm\_length, body\_leg\_length and body\_belly) generated from the skin weights of a rigged humanoid model file whose bones kiln retargetmap maps, the length sliders with bone offsets in -json and -body-offsets; after any -add-shape and before the other modifiers; approximations for an artist to refine; needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output |
| `-array count` |  | instance each visible part count times (>= 2) merged into the part, linearly (-array-offset) or radially (-array-radial) |
| `-array-offset x,y,z` |  | with -array, per-copy linear translation x,y,z in metres (defaults to X bounding extent when omitted without -array-radial) |
| `-array-radial axis:degrees` |  | with -array, per-copy rotation around axis:degrees (e.g. y:60 with -array 6 places 6 copies around 360 degrees) |
| `-bend axis:degrees` |  | bend geometry into an arc along axis:degrees (e.g. y:45) |
| `-body-offsets .json` |  | with -add-shapes body, write the sliders' humanoid bones and bone offsets to this .json file: per slider, the translation each joint's rest local translation gains at weight 1, which an engine scales by the slider's weight alongside its morph target |
| `-cast shape:factor[:radius]` |  | morph vertices toward a sphere, cylinder or cuboid shape:factor\[:radius\] (factor in \[-1, 2\]; radius defaults to mesh bounds) |
| `-center` |  | center world-space geometry at X=0, Z=0 (and Y=0 unless -ground) |
| `-cleanup passes` |  | comma-separated cleanup passes run before the other modifiers, for the debris image-to-3D generators leave: duplicates (degenerate and repeated triangles), islands (shells smaller than -min-island), enclosed (shells wholly inside another closed shell) and hidden (triangles no ray from outside reaches at rest, such as those inside where a generated surface runs into itself; it opens the surface there, which a pose may reveal and which holds decimation and kiln rig back, so it is best left for a model that is not decimated further); they only drop triangles, so they run on skinned parts and parts with morph targets |
| `-collision shape` |  | add game collision to the .glb as collision-only nodes NSGo Game's glTF loader reads: shape hull (one convex hull), box (an oriented box), capsule, decompose\[:N\] (an approximate convex decomposition into at most N hulls, default 32, at most 64), or bones\[:capsule\|box\] (for a skinned model, a hitbox per bone fitted to the vertices whose largest weight is that bone's, as a child of the joint named \<bone>-capsulecolonly or \<bone>-boxcolonly); every hull keeps at most 256 corners |
| `-decimate ratio` |  | QEM decimation target triangle ratio in (0, 1) (excludes -target-tris and -lods) |
| `-displace type:strength[:scale]` |  | displace vertices along smoothed normals using deterministic procedural noise type:strength\[:scale\] (type is fbm, voronoi or wave; strength in metres; default scale 1) |
| `-edge-split degrees` | `-1` | split vertices along sharp edges whose dihedral angle exceeds degrees in \[0, 180\] and recompute per-group normals |
| `-face-blush` | `true` | with -face-parts, paint the concept's blush on the face's skin |
| `-face-parts image` |  | replace the face of a rigged character facing +Z with the parts design's, from the concept's front view image: a head template fitted to the model's head, under its hair, with eyes, lashes, brows and a mouth redrawn from the concept as meshes of their own on a crisp atlas, jaw and eye joints under the Head joint, and the -add-shapes sets moving those parts alone (vrm also adds neutral); needs -add-shapes and a .glb output |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-free-seams` |  | decimate across UV seams and give each new triangle the UVs of the source chart under it, so a model cut into many small charts, as image-to-3D generators unwrap theirs, reaches small budgets with its own textures; the texture stretches a little along seams where decimation moved the surface |
| `-ground` |  | shift world-space geometry vertically so minY == 0 |
| `-hair-from views` | `views` | with -hair-parts, what the clumps are built from: views, the front and back views' outline, or mesh, the model's own hair, rebuilt as clean clumps that follow its locks |
| `-hair-kinds kinds` |  | with -hair-parts, the clump kinds to build, comma-separated, of ahoge, fringe, side and back; all when empty |
| `-hair-parts image` |  | with -face-parts, replace the model's hair with the parts design's, from the concept's front view and this back view image: anime clumps swept over the face's head template, one per tip along the views' hair, over a darker cap, with a cel hair material, the hairpin the front view wears, and a spring chain Hair\<n>\_0 to \_2 down each clump with colliders fitted to the head, neck and shoulders, written as the VRMC\_springBone setup; needs a rig without hair chains (kiln rig -chains skirt) |
| `-jpeg-quality quality` | `90` | quality (1-100) of the textures written as JPEG |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-hidden` |  | keep the separate shells nothing outside the model sees, such as washers under bolt heads, which -decimate, -target-tris and the coarser -lods leave out; a scene whose camera goes inside may need them |
| `-keep-seams` |  | with a .glb -lods chain, keep every level's UV seams even when they hold a level well past its target; without it, such a level is decimated across them as -free-seams does, and the level's freeSeams in the JSON says so |
| `-ktx2-mips` | `true` | with -texture-format ktx2, write a full mip chain into each image |
| `-lattice file` |  | apply a 3D FFD lattice grid from YAML file (dims, interp: linear\|bernstein, points or sparse offsets) mapped onto the mesh's world bounds |
| `-lod-layout layout` | `auto` | layout of a .glb -lods chain: msft lists each node's coarser levels as MSFT\_lod alternates the scene does not draw, which NSGo Game switches on every node; siblings keeps each level as a \<node>\_LOD\<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft; face decals switch with the body they lie on under msft |
| `-lod-shapes N` |  | keep morph targets on the N finest levels of -lods only, so a face's expressions, which only show up close, do not multiply the file by the level count; face decals keep theirs on every level, so a painted face still blinks and speaks at a distance (0 keeps them on every level) |
| `-lods levels` |  | comma-separated levels of a LOD chain, finest first, each a triangle ratio in (0, 1\] or a whole triangle count above 1 for the whole model (e.g. 1.0,0.5,0.25,0.1 or 30000,15000,5000): a .glb holds every level as \<node>\_LOD\<n> nodes (see -lod-layout) sharing one copy of the textures, with a \<file>.import.yaml giving NSGo Game the screen-ratio thresholds; other formats write a file per level and lods.json; excludes -decimate and -target-tris; kiln lodgen makes a chain with far cards, skeleton and material LODs, and kiln lodpack one with a collider, an icon and a manifest |
| `-max-error metres` |  | maximum object-space geometric error in metres during decimation (0 unlimited) |
| `-max-texture pixels` |  | downscale every texture the .glb embeds so its longer side is at most pixels (1-16384), renormalising normal maps (0 keeps sizes) |
| `-min-island share` | `0.01` | with -cleanup islands, the share of its object's bounding box diagonal, in (0, 1), under which a shell other than the largest is an island |
| `-mirror axis` |  | mirror across the plane through the origin normal to axis (x, y or z): keeps the side holding most of the geometry, cuts it at the plane, drops faces lying in the plane and welds the seam, interpolating vertex colours, UVs, normals and tangents at the cut; refused on skinned parts, whose joints have no left/right map |
| `-model-clips mode` | `keep` | mode for the glTF animations the models carry: keep writes them into a .glb, .fbx or .dae and the first into a .usda, .usdc or .usdz, drop leaves them out |
| `-normalize-height metres` |  | uniformly scale geometry so its height (Y extent) equals metres, however wide its arms or props reach (excludes -normalize-size) |
| `-normalize-size metres` |  | uniformly scale geometry so its largest dimension equals metres |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (default out/\<name>-processed.glb, or out/\<name>-lods/\<name>.glb with -lods); with -lods also a directory for \<name>.glb |
| `-only ids` |  | comma-separated object ids (and descendants) to process from a scene file |
| `-parts-keep-surface` |  | with -face-parts, -hair-parts and -hair-from mesh, keep the model's own painted face and textured hair: the head template is only fitted, to place the hair's chains, which are traced along the model's locks as -hair-from mesh traces them, join the rig under the Head joint with their colliders and spring setup, and weight the model's hair to the lock nearest each vertex; the -add-shapes sets move the painted face as without -face-parts |
| `-pow2` |  | round each side of every texture the .glb embeds, after -max-texture, down to a power of two |
| `-protect regions` |  | semicolon-separated regions whose detail decimation keeps finer, each a preset or x,y,z,radius in metres in world coordinates after the modifiers that move or add geometry, such as -mirror, -bend and -array, optionally followed by :weight above 1 (default 3), the factor the region's quadric error is stretched by. Presets: head, a sphere around the top of an upright character; and, from the humanoid landmarks kiln rig fits (a character standing along +Y, facing +Z or -Z), face, hands (both, wrist to fingertips) and character (head, face and hands). E.g. character, head:4;0,0.9,0.1,0.15 |
| `-repair` |  | before the other modifiers, weld vertices within 0.01 mm (or a millionth of the model's size), drop degenerate and duplicate triangles, orient each object's surface consistently and outward and fill its holes (planar ones by ear clipping, others as a fan); refused on skinned parts; kiln meshclean cleans a whole model and picks the passes |
| `-report-out file` |  | with -decimate, -target-tris or -lods, also write a PNG file comparing the model before decimation with each result from the front, the side and at the head, labelled with triangle counts and the largest sampled deviation from the source in millimetres |
| `-shear axis:dir:amount` |  | linearly shear vertices along axis:dir:amount proportional to normalized position along axis (e.g. y:x:0.3) |
| `-shrinkwrap file` |  | project vertices onto the nearest surface point of target mesh file (.glb, .gltf, .obj or .stl) |
| `-shrinkwrap-offset distance` |  | with -shrinkwrap, offset projected vertices along the target surface normal by distance (metres) |
| `-smooth N` |  | Taubin volume-preserving smoothing iterations N (0-50) for organic rounding |
| `-solidify thickness` |  | add shell thickness (metres) along smoothed vertex normals with a reversed inner shell and stitched rim quads |
| `-solidify-offset offset` | `-1` | with -solidify, shell placement offset in \[-1, 1\] (-1 inward, 0 centered, 1 outward) |
| `-specular-aa` |  | with -texture-format ktx2, raise the roughness of each metallic-roughness image's mips by the variance of its material's normal map (Toksvig), so shiny normal-mapped surfaces stop shimmering at a distance; materials whose two textures use different UVs or share an image with other uses are reported and left alone |
| `-stretch axis:factor` |  | apply volume-preserving squash-and-stretch along axis:factor (factor > -1; e.g. y:0.4 elongates Y and narrows X/Z) |
| `-subdivide N` |  | Loop subdivision levels N (1-3) |
| `-taper axis:factor` |  | linearly taper cross-section along axis:factor (e.g. y:-0.4 narrows top to 60%, y:0.5 flares top to 150%) |
| `-target-tris N` |  | QEM decimation target triangle count N for the whole model, shared among its mesh parts by the error each would suffer (excludes -decimate and -lods) |
| `-texture-format format` | `keep` | format of the .glb's textures: keep; png; jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at -jpeg-quality and keeps normal maps and images with alpha PNG; auto, which writes opaque base colour and emissive maps as JPEG and every other map as PNG; or ktx2, which writes every PNG and JPEG map as Basis Universal UASTC behind a required KHR\_texture\_basisu, sRGB for base colour and emissive and linear for data maps, each side rounded to a multiple of 4 (UASTC is the only codec: NSGo Game's encoder cannot write ETC1S, and the extension allows no BC, ETC2 or ASTC) |
| `-toon` |  | before decimation, split a generated character's one material into face, skin, hair and cloth by its texture colours and the head found at the top of the model, or keep each material of a model of several whole as the part its name says (such as Hair, Face, Body\_SKIN or Hood) or most of its surface reads as, warning toon-material-unsure where that is under three quarters, each with a toon look of its own (warm skin shadows, cool hair and cloth shadows, outlines in the part's own hue) in the material's extras and as VRMC\_materials\_mtoon, which kiln render and import read; the look carries a shade ramp, a rim colour and, on the skin, face and hair, an outline width mask in the vertex colours' alpha, thicker under the chin, thinner at hair tips and none on lashes or about the painted eyes and mouth; the parts draw a delit albedo (-toon-flat) without metal-roughness or normal maps, which the .glb leaves out; hair is opaque; needs a .glb output; the decimation and -lods treat the parts as one surface, which -protect weights as before |
| `-toon-debug` |  | with -toon, paint each part a flat colour instead of its texture (face red, skin orange, hair green, cloth blue) to check the split |
| `-toon-face share` | `0.85` | with -toon, the share (0-1) by which the face's normals turn toward an ellipsoid around the head, so bands cross the face as they cross a ball, without nose and cheek shadows, and the outline does not trace the nose and lips; the lips' groove, which no longer shades, is inked into the face's base colour by the same share |
| `-toon-face-shadow` | `true` | with -toon, shade the face from a threshold map of the light's angle about the head, NSGo Game's toon.faceShadow on the head joint, instead of its normals, so its shadow sweeps across it in one clean line as the light turns: the face moves into a texture twice as wide whose left half holds its colours texel for texel and whose map's right half holds the thresholds for a light on the left, as the map is read mirrored for one; the map rides in the face's occlusion texture at strength 0 |
| `-toon-flat share` | `1` | with -toon, the share (0-1) by which the base colour moves to a delit cel albedo: the shading the generator painted in divided out within each colour region, so the toon bands are the only shading, while stripes, trims, a gem or painted eyes keep theirs; the plain area of each region takes one colour and hair loses its painted sheen |
| `-toon-flat-keep parts` |  | with -toon, the parts, of cloth, skin, face and hair, comma-separated, whose base colour -toon-flat leaves as painted, such as a texture projected from concept views whose highlights and gradients are the design's |
| `-toon-lines strength` |  | with -toon, the strength (0-1) of ink painted into the clothes' base colour along folds and hems |
| `-toon-ring strength` | `0.6` | with -toon, the strength (0-1) of the hair's angel ring, a toon strand highlight that rings the crown and moves with the view |
| `-twist axis:degrees` |  | twist geometry smoothly around axis:degrees (e.g. y:90) |
| `-unit unit` |  | length unit of an .stl, .obj, .ply, .3mf, .step or .fbx output: m, cm, mm or in (default mm for .stl and .3mf, m for .obj, .ply, .step and .fbx) |
| `-unwrap-uv` |  | generate non-overlapping planar UV charts and replace UVs/UV2s; refused on parts whose material samples texture maps through UVs |
| `-up axis` |  | up axis of an .stl, .obj or .ply output: y or z (default z for .stl, as slicers expect, and y for .obj and .ply) |
| `-uv-size texels` | `1024` | with -unwrap-uv, scale the UV charts to fill the UV square and keep 8 texels between them for a texture of texels per side, a power of two from 64 to 4096, whatever the size of the model |
| `-visible-eyes heights` | `1.7` | with -visible-from playbounds or navmesh, the comma-separated eye heights in metres above the floor viewpoints stand at |
| `-visible-from source` |  | remove the triangles no viewpoint of source sees, rendering a triangle-ID cube map from each on the CPU (repeatable, a triangle is kept when any source keeps it): cameras (the scene's cameras at rest), playbounds (the floors kiln playbounds finds the player reaches from the largest walkable region), navmesh or navmesh:\<file.json> (every floor of the navigation mesh kiln navmesh builds or wrote; the built one leaves out liquids and the beds too deep under them, so to count a liquid as floor pass the file of kiln navmesh -area-map), both sampled every -visible-spacing at -visible-eyes; x,y,z;x,y,z;... or a file of points (JSON \[\[x,y,z\],...\] or one x,y,z per line); or ground or ground:\<y>, a plane no viewpoint goes below (default the model's lowest point), which removes the faces turned down at or below it |
| `-visible-grow rings` |  | with -visible-from, also keep the triangles within rings of shared corners of a kept one (0-16), so faces seen only between viewpoints or pixels do not open holes |
| `-visible-min-pixels pixels` | `1` | with -visible-from, the pixels a triangle must cover from one viewpoint to stay; a triangle smaller than a pixel counts one where its centre is not hidden |
| `-visible-res pixels` | `256` | with -visible-from, the side in pixels of each cube face a viewpoint renders (1-2048) |
| `-visible-spacing metres` | `2` | with -visible-from playbounds or navmesh, the grid metres between viewpoints on the floors |
| `-wave height:width[:speed[:offset]]` |  | apply sine-wave displacement along +Y height:width\[:speed\[:offset\]\] (height and width in metres, width > 0; default speed 1, offset 0) |
| `-wave-axis axis` | `radial` | with -wave, wave travel axis: radial, x, y or z |
| `-weighted-normal` |  | recompute vertex normals weighted by face area and/or corner angle within each smoothing group |
| `-weighted-normal-mode mode` | `area` | weighting mode for -weighted-normal: area, angle or area-angle |
| `-weld distance` |  | merge vertices within distance (metres) without hole filling or reorientation, remapping indices and dropping degenerate triangles |

## kiln meshdiff

Compare two 3D meshes geometrically (symmetric Hausdorff distance, RMS surface error, normal deviation, bounding-box drift and optional error heatmap GLB).

```sh
kiln meshdiff [flags] <ref.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm|scene.yaml> <cand>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-heatmap .glb` |  | optional output .glb baking per-vertex distance error onto \<cand.glb> as COLOR\_0 (blue to red) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error threshold` |  | optional Hausdorff error threshold (world metres, or fraction of reference diagonal with -normalized); exits 1 when exceeded |
| `-normalized` |  | interpret -max-error as a fraction of the reference bounding-box diagonal instead of world metres |
| `-samples N` | `4096` | area-weighted surface samples N per direction (1-1000000) |

## kiln meshclean

Clean up a mesh for game export: weld by distance, drop degenerate/duplicate faces and loose vertices, fix inside-out shells, and strip unused materials; -all also welds across hard edges, fills holes, orients every face outward and computes face-weighted normals.

```sh
kiln meshclean [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | repair everything in one pass: weld across hard edges (and UV seams with -ignore-seams, which leaves textured faces without UV area), drop degenerate and duplicate triangles and loose vertices, and turn on -fill-holes, -orient and -weighted-normals, any of which =false leaves out |
| `-drop-empty` | `true` | remove primitives with zero remaining triangles after cleanup |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fill-holes` |  | find open boundary edge loops of up to -max-hole-edges edges and cap them by ear clipping or a centroid fan; hard edges, UV seams, the borders between materials and the outline of a flat sheet are no holes; kiln cap fills with more control |
| `-fix-nan` |  | set NaN and Inf in positions, normals, tangents, UVs, colours and skin weights to 0 before the other passes |
| `-fix-normals` |  | replace missing, NaN, Inf and near-zero normals with smooth face normals and normalize the rest |
| `-fix-tangents` |  | make existing tangents unit length and perpendicular to their normals, with w -1 or +1 |
| `-fix-winding` | `true` | flip closed inside-out mesh shells (negative signed volume) and recompute their normals and tangents |
| `-hard-angle degrees` | `45` | angle in degrees (0-180) between faces above which -weighted-normals splits their edge |
| `-ignore-seams` |  | weld vertices within -weld-tol distance even across hard edges and UV seams |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-hole-edges N` | `32` | largest boundary edge count N of a hole that -fill-holes fills |
| `-min-area m^2` | `1e-10` | minimum triangle area in m^2 kept by -remove-degenerate |
| `-normal-angle degrees` | `30` | normal angle threshold in degrees (0-180) preserving hard edges during -weld-tol |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (default out/\<name>-cleaned.glb) |
| `-orient` |  | give the faces of each connected shell one winding, turn closed shells outward and recompute smooth normals, where -fix-winding only flips shells that are inside out as a whole |
| `-recalc-normals` |  | recompute unit vertex normals and glTF tangents on all primitives |
| `-remove-degenerate` | `true` | remove triangles without area or with corners at one place, and exact duplicate triangles unless -remove-duplicates=false; a closed surface stays closed, since a triangle without area is merged along its short edge or folded into its neighbour, and one that allows neither stays and is counted as degen-kept |
| `-remove-duplicates` | `true` | remove exact duplicate triangles sharing an unordered vertex triple, such as the back face of a double-sided sheet (default: as -remove-degenerate) |
| `-remove-loose` | `true` | remove unreferenced loose vertices and compact vertex buffers |
| `-strip-unused-materials` | `true` | drop materials not referenced by any remaining primitive and compact material indices |
| `-uv-tol float` | `0.0001` | UV seam threshold for -weld-tol |
| `-weight-mode mode` | `area` | face weighting mode for -weighted-normals: area, angle or combined |
| `-weight-power f` | `1` | exponent f (> 0) of the face weights of -weighted-normals; higher favours large flat faces |
| `-weighted-normals` |  | compute Blender-style face-weighted vertex normals, splitting edges sharper than -hard-angle |
| `-weld-tol metres` | `1e-05` | spatial vertex weld distance in metres (0 disables) |

## kiln meshflip

Flip triangle winding, auto-orient connected shells outward or inward, and optionally recompute crease-aware vertex normals.

```sh
kiln meshflip [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crease-deg degrees` | `60` | crease angle threshold in degrees \[0..180\] for normal recomputation |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `outward` | orientation mode: outward, inward or flip |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-recalc-normals` |  | recalculate angle-weighted smooth/creased vertex normals after winding orientation |
| `-weld-tol metres` | `1e-05` | spatial weld tolerance in metres for connected-shell adjacency (> 0) |

## kiln meshformula

Edit any mesh with formulas: positions, normals, UVs, vertex colours, skin weights and attributes computed per vertex, corner or face from position, normal, height, slope, noise or the distance to another model.

```sh
kiln meshformula [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm> '<name> = <formula>' ...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-f file` |  | read formulas from this file, one per line, before the ones of the command line; # starts a comment, - is stdin |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-on element` | `vertex` | compute the formulas per element: vertex, corner (of each triangle, so neighbours can differ) or face (one value per triangle, which moves as a whole) |
| `-part name` |  | edit only the parts whose node, object or material has this name or matches this glob pattern |
| `-to model` |  | model that dist, tx, ty and tz measure to |
| `-where condition` |  | edit only where this condition holds, such as 'y > 1 && slope \< 30'; a value between 0 and 1 blends the edit in |

## kiln meshnodes

Make or edit a mesh with a node graph written in YAML: Blender's Geometry Nodes without Blender, on any model, keeping its materials, skeleton and morph targets.

```sh
kiln meshnodes [flags] <graph.geonodes.yaml> [model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame frame` | `1` | frame at 24 a second that Scene Time reads and a Simulation zone, which starts at 1, is stepped to |
| `-from file` |  | write the Geometry Nodes graph of this .blend file as a graph file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-nodes word` |  | print the node types whose name holds this word, or everything about the one it names; all lists them |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz; with -from the graph file ending in .yaml, else stdout |
| `-part name` |  | run the graph only on the parts whose node, object or material has this name or matches this glob pattern; with -from the object whose graph is written |
| `-set name=value` |  | give an input of the graph a value, as name=value; repeat for more |

## kiln meshbounds

Analyze tight AABB, bounding sphere, PCA OBB, capsule footprint, surface area, and signed volume of a GLB mesh.

```sh
kiln meshbounds [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ground-tol metres` | `0.001` | maximum \|minY\| distance in metres considered grounded |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-extent metres` |  | fail if any AABB dimension exceeds this limit in metres (0 disables) |
| `-max-radius metres` |  | fail if bounding sphere radius exceeds this limit in metres (0 disables) |
| `-per-primitive` |  | include per-primitive bounds, sphere, surface area, and signed volume |
| `-require-grounded` |  | fail if \|minY\| exceeds -ground-tol |

## kiln meshjitter

Apply deterministic seam-welded organic vertex jitter to GLB meshes.

```sh
kiln meshjitter [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount metres` | `0.05` | maximum displacement magnitude in metres (> 0) |
| `-axes axes` | `xyz` | spatial axes mask: combination of x, y, z (case-insensitive) |
| `-frequency frequency` | `2` | spatial frequency in cycles/metre for smooth noise (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-base` |  | lock vertices near minY so grounded meshes stay flush on the base plane |
| `-mode mode` | `uniform` | displacement mode: uniform, normal or axes |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-recalc-normals` | `true` | recompute smooth vertex normals after jittering |
| `-seed seed` | `1` | deterministic hash seed |
| `-uniformity factor` |  | blend factor between per-vertex hash jitter (0) and smooth 3D value noise (1) |

## kiln meshinflate

Shrink or fatten meshes along welded vertex normals (Blender Alt+S).

```sh
kiln meshinflate [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount metres` | `0.02` | signed offset distance in metres along welded vertex normals (positive inflates, negative shrinks) |
| `-axes axes` | `xyz` | spatial axes mask: combination of x, y, z (case-insensitive) |
| `-clamp metres` |  | optional maximum displacement magnitude in metres (> 0; 0 disables clamping) |
| `-even` | `true` | enable even-offset corner compensation so sharp corners keep uniform thickness |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-grounded` |  | move the result along Y so its lowest vertex is back at the height the lowest vertex had |
| `-limit-axis axis` | `y` | axis of -limits: x, y or z |
| `-limits min,max` | `0,1` | normalized min,max span in \[0, 1\] along -limit-axis of the vertices to offset; the others stay put |
| `-lock-base` |  | lock vertices near minY so grounded meshes stay flush on the base plane |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-recalc-normals` |  | recompute smooth vertex normals after displacement |

## kiln meshflatten

Flatten GLB mesh regions onto a plane along X, Y or Z with optional falloff and grounding.

```sh
kiln meshflatten [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | flattening plane normal axis: x, y or z (case-insensitive) |
| `-falloff thickness` |  | smoothstep transition thickness (>= 0) outside the plane |
| `-fraction fraction` | `0.15` | normalized bounding-box fraction in \[0, 1\] when -plane is not set |
| `-ground` |  | shift mesh vertically so the flattened plane rests at y = 0 when -axis y and -side min |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix strength` | `1` | blend strength toward the target plane in \[0, 1\] (1 = strictly planar) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-plane coordinate` |  | explicit plane coordinate in meters (overrides -fraction when set) |
| `-recalc-normals` | `true` | recompute smooth vertex normals after flattening |
| `-side side` | `min` | which side of the plane to flatten: min, max or both |

## kiln meshextrude

Extrude mesh faces along normals, one by one with optional inset tapering and greeble jitter or as regions picked by a face selector.

```sh
kiln meshextrude [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distance metres` | `0.1` | base extrusion distance in metres along each face normal (non-zero; positive protrudes, negative recesses) |
| `-faces selector` |  | face selector (all, normal:x,y,z\[,angle\], material:N, joint:\<name>\[@min\], color:r\|g\|b\|a\[@min\], box:x0,y0,z0,x1,y1,z1, sphere:x,y,z,r, connected:x,y,z\[,angle\]; join with \| for union and & for intersection, prefix ! to invert); replaces -select, -min-dot, -ratio, -inset, -jitter and -seed, which it refuses |
| `-inset 0..0.95` |  | cap taper factor toward face centroid in 0..0.95 (0 straight prism, 0.5 frustum, 0.95 sharp spike) |
| `-jitter 0..1` |  | seeded height variation factor in 0..1 (distance \* (1 + uniform(-jitter, +jitter))) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-dot 0..1` | `0.5` | world-Y normal alignment threshold in 0..1 for up/down selection |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-ratio 0.01..1.0` | `0.5` | fraction of triangles extruded in 0.01..1.0 when -select random |
| `-region` |  | extrude each connected patch of selected faces as one region along its average normal, with walls only along its outline (implies -faces all when -faces is not set) |
| `-seed seed` | `1` | deterministic RNG seed for -select random and -jitter |
| `-select filter` | `all` | face filter: all, up, down, sides, or random |

## kiln meshskirt

Extrude a downward grounding skirt along open mesh boundary edges.

```sh
kiln meshskirt [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cap-bottom` |  | close the underside of a flat-bottom skirt with a flat bottom cap polygon fan |
| `-depth metres` | `0.5` | downward skirt drop distance in metres (> 0) |
| `-flat-bottom` | `true` | align skirt bottom to a flat horizontal plane at minY - depth (false follows terrain contour) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-height metres` |  | only skirt open edges within metres of minY (0 disables filtering) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-taper taper` |  | horizontal skirt bottom taper in \[-0.5, 0.5\] (> 0 flares outward, \< 0 tucks inward) |

## kiln meshdirtskirt

Blend a placed object into the ground with a terrain-hugging dirt skirt that fades out from where they meet.

```sh
kiln meshdirtskirt [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#5c4a37` | skirt material base color as sRGB #RRGGBB |
| `-contact height` | `0.02` | height above the ground the object is cut at to find where it meets it |
| `-ground file` |  | ground model file, or for a scene the id of its ground object (a mesh or heightmap terrain); a flat plane at -y when empty |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift metres` | `0.005` | metres the skirt floats above the ground to avoid z-fighting |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-only` |  | write the skirt alone instead of the model with the skirt added (always so for a scene) |
| `-segments rows` | `4` | rows across the skirt; columns along it are -width/-segments apart |
| `-uv mapping` | `strip` | UV mapping: strip (u along the contact line, v across, in metres) or world (world X and Z in metres) |
| `-width metres` | `0.5` | how far the skirt reaches out from the contact line, in metres |
| `-y height` |  | flat ground height in metres when there is no -ground |

## kiln meshdecimate

Decimate GLB meshes, reducing the triangle count to a share or a number, with Garland-Heckbert QEM edge collapses (Blender Decimate modifier); a model with texture maps, vertex colours or parts that meet goes through the simplifier of kiln mesh -target-tris, which keeps its picture in place and its seams closed; for a model of many pieces, such as one with bolts and pipes, use kiln lodgen or kiln mesh -target-tris, which also keeps a face finer with -protect.

```sh
kiln meshdecimate [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-allow-seams` |  | with -attr-weight, let collapses cross UV seams and part (material) borders |
| `-attr-weight w` |  | weight w (>= 0) of UV, normal and vertex colour error in the collapse cost; > 0 also locks UV seams and part borders; a model with texture maps, vertex colours or parts that meet keeps those without it, so there it counts only beside -max-error, -symmetry, -vgroup or -allow-seams |
| `-invert-vgroup` |  | use 1 - w for the -vgroup weights |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error error` |  | maximum quadric error threshold (>= 0; stops early when exceeded) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-pin-boundaries` | `true` | lock open boundary edges, those between two materials among them, so terrain tiles and skirts keep crisp perimeters and no gap opens between materials; the locked edges keep their triangles, so -pin-boundaries=false reaches a lower -target-tris |
| `-ratio float` | `0.5` | target fraction of original triangles to retain in \[0.01..1.0\] |
| `-recalc-normals` | `true` | recompute smooth weighted vertex normals after decimation |
| `-symmetry axis` |  | collapse each edge with its mirror image across the local axis plane x, y or z so a symmetric mesh stays symmetric |
| `-target-tris count` |  | explicit target triangle count (>= 0; overrides -ratio when > 0); -pin-boundaries and -max-error can stop the decimation above it, which a warning then says |
| `-vgroup channel` |  | per-vertex weight channel whose weighted vertices resist collapse: joint:\<name> (that joint's skin weights) or color:r\|g\|b\|a (a COLOR\_0 channel) |
| `-vgroup-factor f` | `1` | strength f in \[0..1000\] of -vgroup: a weighted edge's cost is scaled by 1 + f\*(w0+w1) |

## kiln meshbridge

Bridge open boundary edge loops with smooth multi-segment rings.

```sh
kiln meshbridge [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all-pairs` |  | greedily bridge all mutually closest open boundary loop pairs instead of only the closest pair |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merge` |  | weld each loop pair onto one shared ring instead of adding faces (loops need equal vertex counts) |
| `-merge-factor factor` | `0.5` | merged ring position factor in \[0, 1\] from Loop A to Loop B |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-recalc-normals` | `true` | recompute smooth area-weighted normals on the bridged geometry |
| `-segments segments` | `1` | number of longitudinal bridge segments in \[1, 64\] |
| `-smooth smooth` |  | cubic Hermite / bulge profile smooth factor in \[-1, 1\] (> 0 curves outward, \< 0 pinches inward) |
| `-twist twist` |  | integer vertex twist offset around Loop B |

## kiln meshtangent

Compute MikkTSpace vertex tangents with bitangent handedness for normal-mapped GLB assets.

```sh
kiln meshtangent [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel channel` |  | UV attribute channel to derive tangents from (0 or 1) |
| `-flip-handedness` |  | negate tangent handedness w (+1 \<-> -1) for opposite bitangent sign conventions |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-overwrite` | `true` | recompute tangents on submeshes that already have them (false keeps the input's tangents) |
| `-recalc-normals` |  | recompute smooth angle-weighted vertex normals before tangent generation |
| `-weight mode` | `angle` | triangle tangent weighting mode: angle (MikkTSpace), area, or uniform |

## kiln meshuvcheck

Validate GLB UV maps for out-of-bounds islands, mirrored faces, degenerate faces, overlaps, coverage, and texel density.

```sh
kiln meshuvcheck [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel index` |  | UV channel index to inspect: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1 lightmap) |
| `-check-overlaps` | `true` | detect strictly interior-overlapping UV triangle pairs |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lightmap-res N` |  | measure each mesh's UVs as a lightmap of N texels per side (8-4096): gutters, overlaps, small charts, charts outside \[0,1\] and the smallest resolution that keeps -min-gutter-px; -channel defaults to 1 (0 disables) |
| `-min-chart-px texels` | `1` | with -lightmap-res, fail if a chart's bounding box is narrower than texels |
| `-min-coverage fraction` |  | fail if UV coverage ratio is below this fraction in \[0, 1\] (0 disables) |
| `-min-gutter-px texels` | `2` | with -lightmap-res, fail if fewer than texels that no chart samples bilinearly separate two charts |
| `-no-degenerate` |  | fail if any UV triangles have near-zero area |
| `-no-flipped` |  | fail if any UV triangles are mirrored on the surface, where text in a texture would read backwards |
| `-no-overlaps` |  | fail if any overlapping UV triangle pairs are detected |
| `-require-texel-snap` |  | with -lightmap-res, fail if a chart's bounds are off Unreal Engine's lightmap texel grid (spacing 1/(N-2), one padding texel per side) |
| `-require-unit-box` |  | fail if UVs are missing or any UV falls outside \[0,1\]x\[0,1\] |
| `-tex-size pixels` | `1024` | reference square texture resolution in pixels (>= 16) for texel density |

## kiln meshoutline

Generate a crack-free inverted-hull anime/cel-shaded outline shell along welded smooth normals for GLB meshes.

```sh
kiln meshoutline [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#141418` | outline material sRGB #RRGGBB base color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `outline` | outline material name |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-relative` |  | scale -thickness proportionally by the input bounding-box diagonal |
| `-shell-only` |  | output only the inverted-hull outline shell without original submeshes |
| `-thickness distance` | `0.02` | outline extrusion distance in metres (> 0, or fraction of bbox diagonal with -relative) |
| `-weld-tol metres` | `1e-05` | spatial weld tolerance in metres joining coincident vertices before smooth normals are averaged, so corners stay closed (> 0) |

## kiln meshground

Snap or conform a GLB prop onto a flat ground plane or target terrain GLB surface.

```sh
kiln meshground [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-slope factor` |  | slope normal alignment factor in \[0, 1\] (drop mode with -terrain) |
| `-center-xz` |  | center XZ bounding box to (0, 0) before grounding (when no -terrain) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `drop` | grounding mode: drop or conform |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-per-component` |  | ground each loose connected component independently |
| `-sink offset` |  | vertical offset in metres after grounding (negative sinks base into ground) |
| `-terrain file` |  | optional target terrain GLB file (flat plane at -y when empty) |
| `-y elevation` |  | target flat ground elevation in metres (fallback height outside terrain) |

## kiln meshquantize

Quantize a mesh's vertex positions and UVs to fixed-point bit depths, or snap them to a world grid by axis and rounding mode and to texel steps, and set the model on the ground.

```sh
kiln meshquantize [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes axes` | `xyz` | world axes -grid snaps: one or more of x, y and z |
| `-drop-degenerate` | `true` | remove triangles collapsed to zero area after quantization |
| `-grid step` |  | explicit world-space grid step (> 0 overrides -pos-bits) |
| `-ground` |  | after quantization, move the model up or down until its lowest vertex is at y = 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `nearest` | rounding mode of -grid, -uv-grid and -texel-size: nearest, floor or ceil |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-pos-bits depth` | `12` | fixed-point position bit depth in \[0, 16\] across the mesh bounds (0 disables) |
| `-recalc-normals` |  | recompute vertex normals after quantization |
| `-smooth-seams` |  | with -recalc-normals, give the vertices at one position one normal, so UV seams and hard edges shade smooth |
| `-texel-size pixels` |  | snap UVs to the texels of a texture this many pixels wide, as -uv-grid 1/N does (0 disables) |
| `-uv-bits depth` |  | UV quantization bit depth in \[0, 16\] (0 disables) |
| `-uv-grid step` |  | snap UVs to multiples of this step (0 disables) |

## kiln meshshadow

Generate a single-draw-call GPU shadow-caster and depth-prepass proxy GLB.

```sh
kiln meshshadow [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias bias` |  | inward normal shadow bias in \[-0.5, 0.5\] (positive shrinks inward) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `shadow_proxy` | single matte material name for the shadow proxy |
| `-min-part-tris triangles` |  | drop loose connected parts with fewer than this many triangles (>= 0) |
| `-min-tris count` | `4` | minimum triangle count preserved during decimation (>= 1) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-ratio float` | `0.5` | target fraction of welded triangles to retain in (0, 1\] |
| `-target-tris count` |  | explicit target triangle count (>= 0; overrides -ratio when > 0) |
| `-weld-tol meters` | `0.0001` | spatial vertex weld radius in meters (>= 0) |

## kiln meshstrip

Strip unused vertex attributes, animations, skins, textures, or extras from a GLB and compact its binary buffer.

```sh
kiln meshstrip [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-compact` |  | garbage-collect unreferenced accessors/bufferViews and repack the BIN buffer even without a -drop-\* flag |
| `-drop-anims` |  | remove the animations array and its keyframe buffers |
| `-drop-colors` |  | remove COLOR\_0 vertex attributes |
| `-drop-extras` |  | remove extras metadata and cameras |
| `-drop-normals` |  | remove NORMAL vertex attributes |
| `-drop-skins` |  | remove JOINTS\_\*/WEIGHTS\_\* attributes, skins array, and node skin references |
| `-drop-tangents` |  | remove TANGENT vertex attributes |
| `-drop-textures` |  | remove images, textures, samplers, and material texture references while keeping PBR scalar factors |
| `-drop-uv0` |  | remove TEXCOORD\_0 vertex attributes |
| `-drop-uv1` |  | remove TEXCOORD\_1 vertex attributes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output .glb file (required) |

## kiln meshskinfix

Clean, prune, limit per-vertex bone influences, repair out-of-range joints, and renormalize the skin weights of a rigged model, as kiln rigcheck finds them broken.

```sh
kiln meshskinfix [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fallback-joint index` |  | fallback joint index (>= 0) assigned to zero-weight vertices |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-influences [1, 4]` | `4` | maximum bone influences per vertex in \[1, 4\] |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-prune threshold` | `0.001` | prune bone weights strictly below threshold in \[0, 0.5\] |
| `-quantize N` |  | snap weights to whole steps of 1/N that still sum to 1 (0 disables, e.g. 255 for 8-bit) |
| `-sort` | `true` | sort each vertex's (joint, weight) pairs descending by weight |
| `-weight-format format` | `float` | WEIGHTS\_0 storage format: float, or normalized u8 or u16 summing exactly to 255 or 65535 per vertex, which also narrows JOINTS\_0 to u8 when joint indices fit |

## kiln meshlets

Split every triangle primitive into mesh-shader meshlets with bounding spheres and backface cones, optionally a Nanite-style cluster LOD DAG, in a \<model>.meshlets.json sidecar.

```sh
kiln meshlets [flags] <model.glb|.gltf>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-colors file` |  | also write a copy of the model coloured by meshlet to this GLB file |
| `-cone-weight float` | `0.25` | 0-1: favour normal coherence (tighter culling cones) over spatial compactness |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lod` |  | also build a cluster LOD DAG: groups simplified by half with locked borders, with per-cluster and parent errors for watertight cuts |
| `-max-triangles N` | `124` | triangles per meshlet N, a multiple of 4 (4-512) |
| `-max-vertices N` | `64` | vertices per meshlet N (3-256) |
| `-o file` |  | sidecar JSON file (default \<model>.meshlets.json) |

## kiln meshlodcheck

Validate a multi-LOD GLB chain for monotonic triangle reduction, bounding-box drift, material parity, and surface-to-surface geometric deviation.

```sh
kiln meshlodcheck [flags] <lod0.glb|.gltf|.obj|.stl> <lod1> [lod2 ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-look` | `true` | compare every LOD's picture with LOD0's from ten sides, and fail one with small parts gone, folded faces, spikes, holes, or an outline or shading too far off for its triangle count |
| `-max-bounds-drift ratio` |  | fail if any LOD's normalized AABB corner drift exceeds this ratio (0 disables) |
| `-max-error-pct percent` |  | fail if any LOD's max symmetric surface error exceeds this percent of LOD0 bbox diagonal (0 disables) |
| `-require-monotonic` | `true` | fail if any LOD has >= triangles than the previous LOD |
| `-require-same-materials` |  | fail if any LOD's material count differs from LOD0 |
| `-samples count` | `512` | deterministic surface sample count per LOD (16-8192) |

## kiln meshboundsfix

Audit and repair glTF POSITION and animation timestamp accessor min/max bounds with optional frustum-culling padding, or with -anim compute culling bounds that hold every animation clip and write them for glTF and game engines.

```sh
kiln meshboundsfix [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | recompute min/max for all numeric accessors, not only POSITION and animation input |
| `-anim clips` |  | sample clips (all, or comma-separated names) with skins and morph targets posed and write bounds holding every pose: per clip and combined on the glTF scene's extras.kiln\_bounds in model space, per mesh node on its extras in node space |
| `-check-only` |  | audit bounds without writing an output file and fail if any bounds are missing or stale |
| `-engine engines` |  | with -anim: comma-separated engines to write the bounds for: godot (\<stem>.bounds.gd setting custom\_aabb, named in the model's .import), unreal (\<stem>.bounds.unreal.py setting the Skeletal Mesh bounds extensions) or unity (\<stem>.bounds.unity.json and KilnAnimBounds.cs setting SkinnedMeshRenderer.localBounds) |
| `-fps N` | `30` | with -anim: samples per second N (1-240), besides every key time |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output GLB path (required unless -check-only) |
| `-out-dir directory` |  | with -engine: directory for the engine files (default the directory of -o); a Godot .import always sits beside the model |
| `-pad metres` |  | symmetric world-space padding in metres (>= 0) added to POSITION bounds for frustum-culling safety; with -anim it pads the animated bounds instead and POSITION bounds stay exact |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o file name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity sidecar and its editor script, in an Editor folder, into this .unitypackage file |

## kiln meshexplode

Separate loose parts, submeshes, or faces radially or along an axis for bake separation and exploded views.

```sh
kiln meshexplode [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | world axis for -mode axis: x, y, or z |
| `-distance distance` | `0.5` | explosion separation distance (>= 0) |
| `-group mode` | `loose` | part grouping mode: loose, submesh, or face |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-center` |  | keep the part closest to the assembly center stationary |
| `-mode mode` | `radial` | displacement mode: radial or axis |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-proportional` |  | scale radial push proportionally to initial distance from assembly center; with -mode axis, move each loose part or submesh by -distance times its centre's offset along -axis instead of spacing them evenly |
| `-weld-tol metres` | `1e-05` | grid spacing in metres to which -group loose rounds vertex positions, joining triangles whose vertices land on one grid point into one part (> 0) |

## kiln meshdouble

Convert thin single-sided GLB meshes into double-sided assets by duplicating their faces, flipped, as back faces.

```sh
kiln meshdouble [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-back-u` |  | mirror back-face U coordinate (1 - u) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match substring` |  | optional case-insensitive material name substring filter |
| `-mode mode` | `geometry` | conversion mode: geometry, which duplicates flipped back faces and is the only one, since setting the material's doubleSided flag is kiln matswap -double-sided true |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (required) |
| `-offset offset` |  | back-face separation offset in metres along -normal (>= 0) |

## kiln meshdeform

Deform a model with a closed low-poly cage bound by mean value coordinates (Blender Mesh Deform modifier).

```sh
kiln meshdeform [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bake-morphs` |  | bake the -cage file's glTF clip into one morph target per frame and a weights clip, instead of -deformed |
| `-bind method` | `mvc` | binding method: mvc (mean value coordinates) |
| `-cage file` |  | closed cage file (model or scene) at rest, the shape the target binds to (required) |
| `-clip name` |  | cage clip name or 0-based index to bake with -bake-morphs (the only clip when omitted; required when the cage has several) |
| `-deformed file` |  | deformed cage file: the -cage mesh with its vertices moved, same parts, vertex counts and triangles |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fps rate` | `30` | sample rate of the -bake-morphs bake in frames per second (1-240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz (default out/\<name>-meshdeform.glb); -bake-morphs writes .glb, .fbx, .dae, .usda, .usdc or .usdz |
| `-strength factor` | `1` | blend factor in \[0, 1\] between the input and the full deformation |
| `-vgroup channel` |  | limit the deformation by a per-vertex weight channel: joint:\<name> (that joint's skin weights) or color:r\|g\|b\|a (a COLOR\_0 channel) |

## kiln meshsculpt

Sculpt an existing mesh with brush strokes: draw, clay, inflate, crease, grab, flatten, smooth or pinch along world-space polylines, with falloff curves, mirror symmetry, front-face and connected masks, and local splitting of the triangles a stroke stretches.

```sh
kiln meshsculpt [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brush brush` | `draw` | brush: draw (raise along the area normal), clay (build up to a plane above the area), inflate (push along each vertex normal), crease (cut a groove and pinch it sharp), grab (drag from the first point to the last), flatten (toward the area plane), smooth (toward the neighbours' mean), pinch (toward the stroke) |
| `-connected` |  | only move vertices joined to the surface under the stamp centre by edges inside the radius, so a stroke leaves nearby separate parts alone |
| `-falloff curve` | `smooth` | falloff curve from the stamp centre to its radius: smooth, sphere, root, sharp, linear or constant |
| `-front-faces` |  | only move vertices whose normal faces the same way as the surface under the stamp centre, so a stroke on one side of a thin part leaves the other side alone |
| `-invert` |  | reverse draw, clay, inflate, crease, flatten and pinch (push in, carve, deflate, raise a ridge, exaggerate relief, spread) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-tris N` |  | cap on the triangles -remesh may grow the model to (N; 0 means four times the input); the JSON says remeshCapped when it stops there |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `0.05` | brush radius in metres for points that give none (> 0) |
| `-remesh ratio` |  | split every edge a stroke stretches beyond this ratio of the input's local edge length (in (1, 10\]; 0 keeps the topology), so drawn-out areas keep their detail; refused on skinned parts |
| `-spacing fraction` | `0.25` | distance between stamps along a stroke as a fraction of the radius in (0, 1\]; a stroke applies about its strength wherever it passes, however densely it is stamped |
| `-strength strength` |  | brush strength for points that give none (> 0): how far a stroke moves the surface as a fraction of the radius for draw, inflate and crease's depth, clay's height, the fraction of the way to the target for flatten, smooth and pinch, and of the drag for grab; at most 1 for clay, crease, flatten, smooth and pinch (default 0.5, 1 for grab) |
| `-stroke polyline` |  | world-space polyline of x,y,z points separated by semicolons or spaces, each optionally x,y,z,radius or x,y,z,radius,strength (repeatable; required); a stamp centre within its radius of the surface moves onto the nearest point of it, and one farther off does nothing |
| `-symmetry axes` |  | mirror every stamp across the world planes through the origin normal to these axes: any of x, y and z |

## kiln meshcache

Apply a PC2 or MDD vertex cache to a model as Blender's Mesh Cache modifier does, as morph targets and a weights clip or one evaluated frame, or export a model's animation to PC2 or MDD.

```sh
kiln meshcache [flags] apply|export <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache .pc2\|.mdd` |  | apply: the .pc2\|.mdd cache file to read |
| `-clip name` |  | apply: name of the baked clip (default meshcache); export: embedded clip name or 0-based index to sample (the only clip when omitted; required when the model has several) |
| `-deform-mode mode` | `overwrite` | apply: mode overwrite moves vertices to the cache, integrate adds the cache's offset from its frame 0 to the mesh |
| `-eval-frame frame` |  | apply: cache frame custom play mode evaluates, fractional between frames |
| `-factor factor` | `1` | apply: blend factor from the mesh (0) to the cached result (1) |
| `-flip-axis axes` |  | Kiln axes (any of x, y, z) negated after the axis conversion |
| `-forward-axis axis` | `-z` | the cache's forward axis (x, y, z, -x, -y, -z), which maps to Kiln's -z; y with -up-axis z reads Blender object space |
| `-fps N` | `30` | frames per second N of the applied clip or the exported samples (1-240) |
| `-frame-scale scale` | `1` | apply: cache frames per scene frame, the scale scene frame f reads cache frame scale\*f - frame-start at |
| `-frame-start frame` |  | apply: scene frame the cache's frame 0 plays at (scene play mode) |
| `-interpolation mode` | `linear` | apply: mode none reads the nearest cache frame, linear blends the two around it |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | apply: output file .glb (default out/\<name>-meshcache.glb); export: the .pc2 or .mdd file to write (required); kiln export writes an Alembic .abc |
| `-play-mode mode` | `scene` | apply: mode scene keys a clip over the cache, custom bakes the frame -eval-frame into the mesh |
| `-space space` | `object` | space of the cache positions: object (each mesh's node space) or world (against the rest-pose transforms) |
| `-up-axis axis` | `y` | the cache's up axis, which maps to Kiln's y |

## kiln meshanalysis

Run Blender's Mesh Analysis on each mesh part: overhang, wall thickness, self-intersections, quad distortion and sharp edges, with an optional heatmap preview.

```sh
kiln meshanalysis [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-analyses list` | `overhang,thickness,intersect,distortion,sharp` | comma-separated list of analyses to run: overhang, thickness, intersect, distortion, sharp |
| `-axis axis` | `-y` | overhang axis, such as -y (faces looking down) or +x |
| `-az degrees` | `35` | preview camera azimuth in degrees (needs -o) |
| `-distort-max degrees` | `45` | and at most this many degrees |
| `-distort-min degrees` | `5` | flag quads whose two triangles bend at least this many degrees |
| `-el degrees` | `25` | preview camera elevation in degrees, negative to look from below (needs -o) |
| `-fail-on list` |  | comma-separated list of analyses that fail the command when they flag anything |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | write a heatmap preview PNG file of one analysis, flagged faces blue (mild) to red (worst), the rest grey |
| `-overhang-max degrees` | `45` | and at most this many degrees |
| `-overhang-min degrees` |  | flag faces whose normal is at least this many degrees from the axis |
| `-sharp-max degrees` | `180` | and at most this many degrees |
| `-sharp-min degrees` | `90` | flag edges whose faces meet at least this many degrees apart |
| `-show analysis` |  | analysis the preview colours (default the first one run; needs -o) |
| `-size N\|WxH` | `640x360` | preview size N\|WxH (needs -o) |
| `-thickness-max metres` | `0.1` | and at most this thick, in metres |
| `-thickness-min metres` |  | flag walls at least this thick, in metres |
| `-thickness-samples N` | `1` | thickness rays cast per face, N in \[1, 64\]; the thinnest wins |
