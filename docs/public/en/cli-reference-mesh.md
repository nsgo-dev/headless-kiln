---
title: Mesh commands
description: The kiln mesh commands, procedural mesh generators and mesh tools, with their usage lines and flags, generated from the command table.
group: Reference
order: 51
---

<!-- Code generated from kiln's command table by `go test ./internal/cli -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every `kiln mesh…` command, with its usage line and flags: the procedural mesh generators and the tools that edit, inspect and repair meshes. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.

## kiln mesh

Run geometry modifiers (repair, weld, Loop subdivision, mirror, Taubin smoothing, taper, twist, bend, lattice, cast, wave, shear, stretch, displace, shrinkwrap, solidify, array, QEM decimation, LOD chains, auto-UV unwrap, edge-split, weighted-normal, center, ground, normalize-size) and export to .glb, which keeps skins, vertex colours and PBR maps, or .obj, .stl, .3mf, .step, .fbx or USD, which warn about what they drop.

```sh
kiln mesh [flags] <scene.yaml|model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-shape name=file` |  | add a morph target name=file (repeatable) that moves each vertex to where file, the model deformed with the same meshes and vertices (such as a kiln mesh -bend output or a posed copy from another tool), holds it at rest, before the other modifiers, so decimation and -lods carry it; needs a .glb, .fbx, .usda or .usdz output |
| `-add-shapes sets` |  | add preset morph target sets, comma-separated: visemes (the 15 Oculus viseme\_ shapes) and arkit (ARKit's 52 blend shapes), generated procedurally on the face found on the model's head (Y up, facing +Z or -Z), after any -add-shape and before the other modifiers; approximations for an artist to refine; needs a .glb, .fbx, .usda or .usdz output |
| `-array count` |  | instance each visible part count times (>= 2) merged into the part, linearly (-array-offset) or radially (-array-radial) |
| `-array-offset x,y,z` |  | with -array, per-copy linear translation x,y,z in metres (defaults to X bounding extent when omitted without -array-radial) |
| `-array-radial axis:degrees` |  | with -array, per-copy rotation around axis:degrees (e.g. y:60 with -array 6 places 6 copies around 360 degrees) |
| `-bend axis:degrees` |  | bend geometry into an arc along axis:degrees (e.g. y:45) |
| `-cast shape:factor[:radius]` |  | morph vertices toward a sphere, cylinder or cuboid shape:factor\[:radius\] (factor in \[-1, 2\]; radius defaults to mesh bounds) |
| `-center` |  | center world-space geometry at X=0, Z=0 (and Y=0 unless -ground) |
| `-cleanup passes` |  | comma-separated cleanup passes run before the other modifiers, for the debris image-to-3D generators leave: duplicates (degenerate and repeated triangles), islands (shells smaller than -min-island), enclosed (shells wholly inside another closed shell) and hidden (triangles no ray from outside reaches at rest, such as those inside where a generated surface runs into itself; it opens the surface there, which a pose may reveal and which holds decimation and kiln rig back, so it is best left for a model that is not decimated further); they only drop triangles, so they run on skinned parts and parts with morph targets |
| `-collision shape` |  | add game collision to the .glb as collision-only nodes NSGo Game's glTF loader reads: shape hull (one convex hull), box (an oriented box), capsule, decompose\[:N\] (an approximate convex decomposition into at most N hulls, default 32, at most 64), or bones\[:capsule\|box\] (for a skinned model, a hitbox per bone fitted to the vertices whose largest weight is that bone's, as a child of the joint named \<bone>-capsulecolonly or \<bone>-boxcolonly); every hull keeps at most 256 corners |
| `-decimate ratio` |  | QEM decimation target triangle ratio in (0, 1) (excludes -target-tris and -lods) |
| `-displace type:strength[:scale]` |  | displace vertices along smoothed normals using deterministic procedural noise type:strength\[:scale\] (type is fbm, voronoi or wave; strength in metres; default scale 1) |
| `-edge-split degrees` | `-1` | split vertices along sharp edges whose dihedral angle exceeds degrees in \[0, 180\] and recompute per-group normals |
| `-face-blush` | `true` | with -face-parts, paint the concept's blush on the face's skin |
| `-face-parts image` |  | replace the face of a rigged character facing +Z with the parts design's, from the concept's front view image: a head template fitted to the model's head, under its hair, with eyes, lashes, brows and a mouth redrawn from the concept as meshes of their own on a crisp atlas, jaw and eye joints under the Head joint, and the -add-shapes sets moving those parts alone (vrm also adds neutral); needs -add-shapes and a .glb output |
| `-free-seams` |  | decimate across UV seams and give each new triangle the UVs of the source chart under it, so a model cut into many small charts, as image-to-3D generators unwrap theirs, reaches small budgets with its own textures; the texture stretches a little along seams where decimation moved the surface |
| `-ground` |  | shift world-space geometry vertically so minY == 0 |
| `-hair-from views` | `views` | with -hair-parts, what the clumps are built from: views, the front and back views' outline, or mesh, the model's own hair, rebuilt as clean clumps that follow its locks |
| `-hair-kinds kinds` |  | with -hair-parts, the clump kinds to build, comma-separated, of ahoge, fringe, side and back; all when empty |
| `-hair-parts image` |  | with -face-parts, replace the model's hair with the parts design's, from the concept's front view and this back view image: anime clumps swept over the face's head template, one per tip along the views' hair, over a darker cap, with a cel hair material, the hairpin the front view wears, and a spring chain Hair\<n>\_0 to \_2 down each clump with colliders fitted to the head, neck and shoulders, written as the VRMC\_springBone setup; needs a rig without hair chains (kiln rig -chains skirt) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-seams` |  | with a .glb -lods chain, keep every level's UV seams even when they hold a level well past its target; without it, such a level is decimated across them as -free-seams does, and the level's freeSeams in the JSON says so |
| `-lattice file` |  | apply a 3D FFD lattice grid from YAML file (dims, interp: linear\|bernstein, points or sparse offsets) mapped onto the mesh's world bounds |
| `-lod-layout layout` | `auto` | layout of a .glb -lods chain: msft lists each node's coarser levels as MSFT\_lod alternates the scene does not draw, which NSGo Game, reading the import sidecar instead, switches for the file's first drawable node only; siblings keeps each level as a \<node>\_LOD\<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft unless that leaves NSGo Game drawing a node's real coarser levels at its finest level, and siblings then; face decals switch with the body they lie on under msft, and NSGo Game draws their finest level |
| `-lod-shapes N` |  | keep morph targets on the N finest levels of -lods only, so a face's expressions, which only show up close, do not multiply the file by the level count; face decals keep theirs on every level, so a painted face still blinks and speaks at a distance (0 keeps them on every level) |
| `-lods levels` |  | comma-separated levels of a LOD chain, finest first, each a triangle ratio in (0, 1\] or a whole triangle count above 1 for the whole model (e.g. 1.0,0.5,0.25,0.1 or 30000,15000,5000): a .glb holds every level as \<node>\_LOD\<n> nodes (see -lod-layout) sharing one copy of the textures, with a \<file>.import.yaml giving NSGo Game the screen-ratio thresholds; other formats write a file per level and lods.json; excludes -decimate and -target-tris |
| `-max-error metres` |  | maximum object-space geometric error in metres during decimation (0 unlimited) |
| `-max-texture pixels` |  | downscale every texture the .glb embeds so its longer side is at most pixels (16-16384), renormalising normal maps (0 keeps sizes) |
| `-min-island share` | `0.01` | with -cleanup islands, the share of its object's bounding box diagonal, in (0, 1), under which a shell other than the largest is an island |
| `-mirror axis` |  | mirror across the plane through the origin normal to axis (x, y or z): keeps the side holding most of the geometry, cuts it at the plane, drops faces lying in the plane and welds the seam, interpolating vertex colours, UVs, normals and tangents at the cut; refused on skinned parts, whose joints have no left/right map |
| `-model-clips mode` | `keep` | mode for the glTF animations the models carry: keep writes them into a .glb, drop leaves them out |
| `-normalize-height metres` |  | uniformly scale geometry so its height (Y extent) equals metres, however wide its arms or props reach (excludes -normalize-size) |
| `-normalize-size metres` |  | uniformly scale geometry so its largest dimension equals metres |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-processed.glb, or out/\<name>-lods/\<name>.glb with -lods); with -lods also a directory for \<name>.glb |
| `-only ids` |  | comma-separated object ids (and descendants) to process from a scene file |
| `-parts-keep-surface` |  | with -face-parts, -hair-parts and -hair-from mesh, keep the model's own painted face and textured hair: the head template is only fitted, to place the hair's chains, which are traced along the model's locks as -hair-from mesh traces them, join the rig under the Head joint with their colliders and spring setup, and weight the model's hair to the lock nearest each vertex; the -add-shapes sets move the painted face as without -face-parts |
| `-protect regions` |  | semicolon-separated regions whose detail decimation keeps finer, each a preset or x,y,z,radius in metres in world coordinates after -repair, -subdivide, -mirror, -smooth, -taper, -twist and -bend have moved the geometry, optionally followed by :weight above 1 (default 3), the factor the region's quadric error is stretched by. Presets: head, a sphere around the top of an upright character; and, from the humanoid landmarks kiln rig fits (a character standing along +Y, facing +Z or -Z), face, hands (both, wrist to fingertips) and character (head, face and hands). E.g. character, head:4;0,0.9,0.1,0.15 |
| `-repair` |  | before the other modifiers, weld vertices within 0.01 mm (or a millionth of the model's size), drop degenerate and duplicate triangles, orient each object's surface consistently and outward and fill its holes (planar ones by ear clipping, others as a fan); refused on skinned parts |
| `-report file` |  | with -decimate, -target-tris or -lods, also write a PNG file comparing the model before decimation with each result from the front, the side and at the head, labelled with triangle counts and the largest sampled deviation from the source in millimetres |
| `-shear axis:dir:amount` |  | linearly shear vertices along axis:dir:amount proportional to normalized position along axis (e.g. y:x:0.3) |
| `-shrinkwrap file` |  | project vertices onto the nearest surface point of target mesh file (.glb, .gltf, .obj or .stl) |
| `-shrinkwrap-offset distance` |  | with -shrinkwrap, offset projected vertices along the target surface normal by distance (metres) |
| `-smooth N` |  | Taubin volume-preserving smoothing iterations N (0-50) for organic rounding |
| `-solidify thickness` |  | add shell thickness (metres) along smoothed vertex normals with a reversed inner shell and stitched rim quads |
| `-solidify-offset offset` | `-1` | with -solidify, shell placement offset in \[-1, 1\] (-1 inward, 0 centered, 1 outward) |
| `-stretch axis:factor` |  | apply volume-preserving squash-and-stretch along axis:factor (factor > -1; e.g. y:0.4 elongates Y and narrows X/Z) |
| `-subdivide N` |  | Loop subdivision levels N (1-3) |
| `-taper axis:factor` |  | linearly taper cross-section along axis:factor (e.g. y:-0.4 narrows top to 60%, y:0.5 flares top to 150%) |
| `-target-tris N` |  | QEM decimation target triangle count N per mesh part (excludes -decimate and -lods) |
| `-texture-format format` | `keep` | format of the .glb's textures: keep, png, or jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at quality 90 and keeps normal maps and images with alpha PNG |
| `-toon` |  | before decimation, split a generated character's one material into face, skin, hair and cloth by its texture colours and the head found at the top of the model, each with a toon look of its own (warm skin shadows, cool hair and cloth shadows, outlines in the part's own hue) in the material's extras and as VRMC\_materials\_mtoon, which kiln render and import read; the look carries a shade ramp, a rim colour and, on the skin, face and hair, an outline width mask in the vertex colours' alpha, thicker under the chin, thinner at hair tips and none on lashes or about the painted eyes and mouth; the parts draw a delit albedo (-toon-flat) without metal-roughness or normal maps, which the .glb leaves out; hair is opaque; needs a .glb output; the decimation and -lods treat the parts as one surface, so -target-tris counts the whole model and -protect weights it as before |
| `-toon-debug` |  | with -toon, paint each part a flat colour instead of its texture (face red, skin orange, hair green, cloth blue) to check the split |
| `-toon-face share` | `0.85` | with -toon, the share (0-1) by which the face's normals turn toward an ellipsoid around the head, so bands cross the face as they cross a ball, without nose and cheek shadows, and the outline does not trace the nose and lips; the lips' groove, which no longer shades, is inked into the face's base colour by the same share |
| `-toon-face-shadow` | `true` | with -toon, shade the face from a threshold map of the light's angle about the head, NSGo Game's toon.faceShadow on the head joint, instead of its normals, so its shadow sweeps across it in one clean line as the light turns: the face moves into a texture twice as wide whose left half holds its colours texel for texel and whose map's right half holds the thresholds for a light on the left, as the map is read mirrored for one; the map rides in the face's occlusion texture at strength 0 |
| `-toon-flat share` | `1` | with -toon, the share (0-1) by which the base colour moves to a delit cel albedo: the shading the generator painted in divided out within each colour region, so the toon bands are the only shading, while stripes, trims, a gem or painted eyes keep theirs; the plain area of each region takes one colour and hair loses its painted sheen |
| `-toon-flat-keep parts` |  | with -toon, the parts, of cloth, skin, face and hair, comma-separated, whose base colour -toon-flat leaves as painted, such as a texture projected from concept views whose highlights and gradients are the design's |
| `-toon-lines strength` |  | with -toon, the strength (0-1) of ink painted into the clothes' base colour along folds and hems |
| `-toon-ring strength` | `0.6` | with -toon, the strength (0-1) of the hair's angel ring, a toon strand highlight that rings the crown and moves with the view |
| `-twist axis:degrees` |  | twist geometry smoothly around axis:degrees (e.g. y:90) |
| `-unit unit` |  | length unit of an .stl, .obj, .3mf, .step or .fbx output: m, cm, mm or in (default mm for .stl and .3mf, m for .obj, .step and .fbx) |
| `-unwrap-uv` |  | generate non-overlapping planar UV charts and replace UVs/UV2s; refused on parts whose material samples texture maps through UVs |
| `-up axis` |  | up axis of an .stl or .obj output: y or z (default z for .stl, as slicers expect, and y for .obj) |
| `-uv-size texels` | `1024` | with -unwrap-uv, scale the UV charts to fill the UV square and keep 8 texels between them for a texture of texels per side, a power of two from 64 to 4096, whatever the size of the model |
| `-wave height:width[:speed[:offset]]` |  | apply sine-wave displacement along +Y height:width\[:speed\[:offset\]\] (height and width in metres, width > 0; default speed 1, offset 0) |
| `-wave-axis axis` | `radial` | with -wave, wave travel axis: radial, x, y or z |
| `-weighted-normal` |  | recompute vertex normals weighted by face area and/or corner angle within each smoothing group |
| `-weighted-normal-mode mode` | `area` | weighting mode for -weighted-normal: area, angle or area-angle |
| `-weld distance` |  | merge vertices within distance (metres) without hole filling or reorientation, remapping indices and dropping degenerate triangles |

## kiln meshdiff

Compare two 3D meshes geometrically (symmetric Hausdorff distance, RMS surface error, normal deviation, bounding-box drift and optional error heatmap GLB).

```sh
kiln meshdiff [flags] <ref.glb> <cand.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-heatmap .glb` |  | optional output .glb baking per-vertex distance error onto \<cand.glb> as COLOR\_0 (blue to red) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error threshold` |  | optional Hausdorff error threshold (world metres, or fraction of reference diagonal with -normalized); exits 1 when exceeded |
| `-normalized` |  | interpret -max-error as a fraction of the reference bounding-box diagonal instead of world metres |
| `-samples N` | `4096` | area-weighted surface samples N per direction (1-1000000) |

## kiln meshclean

Clean up a mesh for game export: weld by distance, drop degenerate/duplicate faces and loose vertices, fix inside-out shells, and strip unused materials.

```sh
kiln meshclean [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-drop-empty` | `true` | remove primitives with zero remaining triangles after cleanup |
| `-fix-winding` | `true` | flip closed inside-out mesh shells (negative signed volume) and recompute their normals and tangents |
| `-ignore-seams` |  | weld vertices within -weld distance even across hard edges and UV seams |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-area m^2` | `1e-10` | minimum triangle area in m^2 kept by -remove-degenerate |
| `-normal-angle degrees` | `30` | normal angle threshold in degrees (0-180) preserving hard edges during -weld |
| `-o file` |  | output GLB file (default out/\<name>-cleaned.glb) |
| `-recalc-normals` |  | recompute unit vertex normals and glTF tangents on all primitives |
| `-remove-degenerate` | `true` | remove repeated-index, near-zero-area, and exact duplicate triangles |
| `-remove-loose` | `true` | remove unreferenced loose vertices and compact vertex buffers |
| `-strip-unused-materials` | `true` | drop materials not referenced by any remaining primitive and compact material indices |
| `-uv-eps float` | `0.0001` | UV seam threshold for -weld |
| `-weld metres` | `1e-05` | spatial vertex weld distance in metres (0 disables) |

## kiln meshcut

Slice a mesh along an exact plane with optional destructible gap separation and planar-UV cross-section caps.

```sh
kiln meshcut [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | cutting plane axis: x, y or z (ignored when -normal is set) |
| `-cap` | `true` | close cross-section boundary loops on the cut plane with planar-UV cap faces |
| `-gap metres` |  | separation gap in metres between pos and neg halves when -keep=both (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep mode` | `both` | side(s) to keep: mode is pos, neg or both |
| `-normal nx,ny,nz` |  | custom cutting plane normal as nx,ny,nz (overrides -axis) |
| `-o file` |  | output GLB file (required) |
| `-offset offset` | `0.5` | plane offset: normalized \[0..1\] along bounds when -relative is true, or world-space distance in metres when -relative=false |
| `-relative` | `true` | interpret -offset as a normalized fraction \[0..1\] along mesh bounds |

## kiln meshpivot

Align a GLB mesh origin and ground pivot to a bounding-box preset, vertex centroid, or custom point.

```sh
kiln meshpivot [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-centroid` |  | use vertex centroid instead of bounding-box center when -preset is center |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-offset-x metres` |  | fine X translation offset in metres added after the preset shift |
| `-offset-y metres` |  | fine Y translation offset in metres added after the preset shift |
| `-offset-z metres` |  | fine Z translation offset in metres added after the preset shift |
| `-preset preset` | `bottom-center` | pivot alignment preset: bottom-center, center, top-center, min-corner, max-corner, front-bottom, back-bottom or custom |
| `-x metres` |  | custom pivot X coordinate in metres when -preset is custom |
| `-y metres` |  | custom pivot Y coordinate in metres when -preset is custom |
| `-z metres` |  | custom pivot Z coordinate in metres when -preset is custom |

## kiln meshflip

Flip triangle winding, auto-orient connected shells outward or inward, and optionally recompute crease-aware vertex normals.

```sh
kiln meshflip [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crease-deg degrees` | `60` | crease angle threshold in degrees \[0..180\] for normal recomputation |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `outward` | orientation mode: outward, inward or flip |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` |  | recalculate angle-weighted smooth/creased vertex normals after winding orientation |
| `-weld-tol metres` | `1e-05` | spatial weld tolerance in metres for connected-shell adjacency (> 0) |

## kiln meshscale

Bake physical-unit conversion, uniform or non-uniform scaling, and mirrored winding fixes into a GLB mesh.

```sh
kiln meshscale [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pivot pivot` | `origin` | scaling reference pivot: origin, center or bottom-center |
| `-scale factor` | `1` | uniform scale factor applied to axes without an explicit override |
| `-sx factor` |  | optional X-axis scale factor overriding -scale |
| `-sy factor` |  | optional Y-axis scale factor overriding -scale |
| `-sz factor` |  | optional Z-axis scale factor overriding -scale |
| `-unit preset` | `none` | physical unit conversion preset: none, cm-to-m, mm-to-m, inch-to-m, ft-to-m, m-to-cm or m-to-mm |

## kiln meshrot

Rotate a GLB mesh by an axis-up preset and extrinsic XYZ Euler angles around a chosen pivot.

```sh
kiln meshrot [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pivot pivot` | `origin` | rotation pivot: origin, center or bottom-center |
| `-preset preset` | `none` | axis-up or cardinal preset applied before Euler angles: none, z-up-to-y-up, y-up-to-z-up, flip-front, quarter-y or neg-quarter-y |
| `-rx degrees` |  | extrinsic X-axis Euler rotation in degrees |
| `-ry degrees` |  | extrinsic Y-axis Euler rotation in degrees |
| `-rz degrees` |  | extrinsic Z-axis Euler rotation in degrees |

## kiln meshtangents

Compute orthogonalized glTF 2.0 per-vertex TANGENT Vec4 attributes with handedness for normal-mapped GLB meshes.

```sh
kiln meshtangents [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle-weight` | `true` | weight per-triangle tangent contributions by vertex corner angle (false uses triangle area) |
| `-flip-handedness` |  | invert tangent handedness w (+1 \<-> -1) for DirectX vs OpenGL normal-map conventions |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-overwrite` | `true` | recompute TANGENT on primitives that already have per-vertex tangents |
| `-recompute-normals` |  | regenerate smooth angle-weighted vertex normals before computing tangents |

## kiln meshbounds

Analyze tight AABB, bounding sphere, PCA OBB, capsule footprint, surface area, and signed volume of a GLB mesh.

```sh
kiln meshbounds [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ground-tol metres` | `0.001` | maximum \|minY\| distance in metres considered grounded |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-extent metres` |  | fail if any AABB dimension exceeds this limit in metres (0 disables) |
| `-max-radius metres` |  | fail if bounding sphere radius exceeds this limit in metres (0 disables) |
| `-per-primitive` |  | include per-primitive bounds, sphere, surface area, and signed volume |
| `-require-grounded` |  | fail if \|minY\| exceeds -ground-tol |

## kiln meshalign

Snap GLB mesh vertices to a spatial grid and optionally quantize UVs to texel steps.

```sh
kiln meshalign [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes axes` | `xyz` | spatial axes to snap: combination of x, y, z (case-insensitive) |
| `-grid metres` | `0.05` | spatial vertex snap step in metres (0 disables position snapping when -uv-grid or -texel-size is set) |
| `-ground` |  | shift the snapped mesh vertically so its minimum Y rests on y=0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `nearest` | rounding mode: nearest, floor or ceil |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` |  | recompute smooth vertex normals after quantization |
| `-texel-size resolution` |  | texture pixel resolution for UV snapping (sets UV step to 1/N; mutually exclusive with -uv-grid) |
| `-uv-grid step` |  | UV coordinate snap step (0 disables UV snapping) |

## kiln meshjitter

Apply deterministic seam-welded organic vertex jitter to GLB meshes.

```sh
kiln meshjitter [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount metres` | `0.05` | maximum displacement magnitude in metres (> 0) |
| `-axes axes` | `xyz` | spatial axes mask: combination of x, y, z (case-insensitive) |
| `-frequency frequency` | `2` | spatial frequency in cycles/metre for smooth noise (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-base` |  | lock vertices near minY so grounded meshes stay flush on the base plane |
| `-mode mode` | `uniform` | displacement mode: uniform, normal or axes |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` | `true` | recompute smooth vertex normals after jittering |
| `-seed seed` | `1` | deterministic hash seed |
| `-uniformity factor` |  | blend factor between per-vertex hash jitter (0) and smooth 3D value noise (1) |

## kiln meshinflate

Shrink or fatten GLB meshes along welded vertex normals (Blender Alt+S).

```sh
kiln meshinflate [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount metres` | `0.02` | signed offset distance in metres along welded vertex normals (positive inflates, negative shrinks) |
| `-axes axes` | `xyz` | spatial axes mask: combination of x, y, z (case-insensitive) |
| `-clamp metres` |  | optional maximum displacement magnitude in metres (> 0; 0 disables clamping) |
| `-even` | `true` | enable even-offset corner compensation so sharp corners keep uniform thickness |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-base` |  | lock vertices near minY so grounded meshes stay flush on the base plane |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` |  | recompute smooth vertex normals after displacement |

## kiln meshtaper

Taper GLB meshes smoothly along an axis with configurable limits and falloff curves.

```sh
kiln meshtaper [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | primary taper axis: x, y or z (case-insensitive) |
| `-curve curve` | `linear` | falloff curve: linear, smooth, quadratic or bulge |
| `-factor factor` | `0.5` | taper factor (negative narrows, positive flares) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limit-max limit` | `1` | upper deform limit along axis in (limit-min, 1\] |
| `-limit-min limit` |  | lower deform limit along axis in \[0, limit-max) |
| `-lock-axis axis` |  | optional transverse axis to keep unscaled: x, y or z (must differ from -axis) |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` | `true` | recompute smooth vertex normals after tapering |

## kiln meshtwist

Helically twist GLB meshes around an axis with configurable deform limits.

```sh
kiln meshtwist [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `90` | total twist degrees across the active deform range (\[-3600, 3600\]) |
| `-axis axis` | `y` | twist axis: x, y or z (case-insensitive) |
| `-center` | `true` | twist around the mesh bounding-box center on the transverse axes |
| `-curve curve` | `linear` | twist progression curve: linear, smooth or ease-in |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limit-max limit` | `1` | normalized upper deform limit along the twist axis ((limit-min, 1\]) |
| `-limit-min limit` |  | normalized lower deform limit along the twist axis (\[0, 1)) |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` | `true` | recompute smooth vertex normals after twisting |

## kiln meshbend

Bend GLB meshes smoothly into circular arcs along a configurable axis and direction.

```sh
kiln meshbend [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `90` | total bend arc angle in degrees across the active deform span \[-360, 360\] |
| `-axis axis` | `x` | longitudinal axis along which the mesh stretches: x, y or z |
| `-bend-axis axis` |  | transverse axis toward which the mesh curves: x, y or z (default: y for x/z, z for y) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limit-max fraction` | `1` | upper deform limit fraction in (0, 1\] along -axis |
| `-limit-min fraction` |  | lower deform limit fraction in \[0, 1) along -axis |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` | `true` | recompute smooth vertex normals after bending |

## kiln meshshear

Shear or slant GLB meshes along any axis pair with Blender-style deform limits.

```sh
kiln meshshear [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | shear angle in degrees within (-85, 85); when non-zero, overrides -factor |
| `-axis axis` | `y` | driving coordinate axis: x, y or z |
| `-factor factor` | `0.5` | shear slope factor tan(angle) (1.0 = 45 deg miter) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limit-max limit` | `1` | upper deform limit along -axis in (0, 1\] |
| `-limit-min limit` |  | lower deform limit along -axis in \[0, 1) |
| `-o file` |  | output GLB file (required) |
| `-pivot plane` | `min` | zero-displacement reference plane: min, center or origin |
| `-recompute-normals` | `true` | recompute smooth vertex normals after shearing |
| `-shear-axis axis` |  | displacement axis: x, y or z (default: auto perpendicular axis) |

## kiln meshspherize

Cast or spherize GLB meshes onto a sphere, cylinder or cuboid (Blender Cast / To Sphere).

```sh
kiln meshspherize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes axes` | `xyz` | spatial axes mask: combination of x, y, z (case-insensitive) |
| `-axis axis` | `y` | cylinder alignment axis: x, y or z (used when -shape cylinder) |
| `-center center` | `bounds` | projection center: bounds, centroid or origin |
| `-factor factor` | `1` | blend factor between original (0) and target shape (1), range \[-1, 2\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius metres` |  | target radius in metres (0 uses mean radial distance from center) |
| `-recompute-normals` | `true` | recompute smooth vertex normals after projection |
| `-shape shape` | `sphere` | target projection shape: sphere, cylinder or cuboid |

## kiln meshwave

Deform GLB meshes with radial, linear, or crossed sinusoidal waves (Blender Wave modifier).

```sh
kiln meshwave [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplitude metres` | `0.15` | wave peak amplitude in metres |
| `-axis axis` | `y` | displacement axis: x, y, or z (case-insensitive) |
| `-falloff metres` |  | radial attenuation cutoff radius in metres (>= 0; 0 disables falloff) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `radial` | wave mode: radial, linear, or crossed |
| `-o file` |  | output GLB file (required) |
| `-phase cycles` |  | phase offset in cycles (0..1 wraps seamlessly) |
| `-pin-borders` |  | lock perimeter vertices near transverse bounding-box edges to zero displacement |
| `-recompute-normals` | `true` | recompute smooth vertex normals after wave deformation |
| `-wave-axis axis` |  | propagation axis for linear mode: x, y, or z (default perpendicular to -axis) |
| `-wavelength metres` | `1` | wave crest-to-crest period in metres (> 0) |

## kiln meshcenter

Center a GLB mesh to the origin, anchor it vertically, and optionally fit it to a target meter size.

```sh
kiln meshcenter [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchor anchor` | `bottom` | vertical Y anchor: bottom (minY=0), center (midY=0), top (maxY=0) or keep |
| `-fit-axis axis` | `max` | extent axis matched by -fit-size: max, x, y or z |
| `-fit-size metres` |  | optional uniform target size in metres (0 disables scaling) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bounds` | horizontal XZ centering mode: bounds (bounding-box midpoint), centroid (mean vertex) or keep |
| `-o file` |  | output GLB file (required) |
| `-offset-x metres` |  | post-centering world X offset in metres |
| `-offset-y metres` |  | post-centering world Y offset in metres |
| `-offset-z metres` |  | post-centering world Z offset in metres |

## kiln meshnormalize

Sanitize and normalize GLB mesh geometry, normals, tangents, skin weights, UVs, and degenerate triangles.

```sh
kiln meshnormalize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-area-eps float` | `1e-10` | degenerate triangle area threshold (>= 0) |
| `-clamp-uvs` |  | clamp TEXCOORD\_0 coordinates into \[0, 1\] |
| `-drop-degenerates` | `true` | remove triangles with repeated indices or area below -area-eps |
| `-fix-nan` | `true` | replace NaN and Inf position or attribute values with 0.0 |
| `-fix-normals` | `true` | normalize non-unit normals and replace zero or NaN normals with face normals |
| `-fix-tangents` | `true` | orthonormalize existing TANGENT vectors against normals and enforce w in {-1, +1} |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize-weights` | `true` | normalize WEIGHTS\_0 skinning weights to sum to 1.0 |
| `-o file` |  | output GLB file (required) |

## kiln meshflatten

Flatten GLB mesh regions onto a plane along X, Y or Z with optional falloff and grounding.

```sh
kiln meshflatten [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | flattening plane normal axis: x, y or z (case-insensitive) |
| `-falloff thickness` |  | smoothstep transition thickness (>= 0) outside the plane |
| `-fraction fraction` | `0.15` | normalized bounding-box fraction in \[0, 1\] when -plane is not set |
| `-ground` |  | shift mesh vertically so the flattened plane rests at y = 0 when -axis y and -side min |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plane coordinate` |  | explicit plane coordinate in meters (overrides -fraction when set) |
| `-recompute-normals` | `true` | recompute smooth vertex normals after flattening |
| `-side side` | `min` | which side of the plane to flatten: min, max or both |
| `-strength strength` | `1` | blend strength toward the target plane in \[0, 1\] (1 = strictly planar) |

## kiln meshrelax

Smooth or relax GLB meshes with seam-welded Taubin or Laplacian passes.

```sh
kiln meshrelax [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes axes` | `xyz` | spatial axes mask: combination of x, y, z (case-insensitive) |
| `-factor lambda` | `0.5` | smoothing step lambda (0.01..1.0) |
| `-iterations iterations` | `5` | number of smoothing iterations (1..100) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-method method` | `taubin` | smoothing method: taubin (volume-preserving) or laplacian |
| `-o file` |  | output GLB file (required) |
| `-pin-boundaries` | `true` | lock open boundary edges so terrain tiles and shells keep border alignment |
| `-recompute-normals` | `true` | recompute smooth vertex normals after relaxing |

## kiln meshdisplace

Displace GLB mesh vertices from a PNG heightmap along welded normals or an axis.

```sh
kiln meshdisplace [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel channel` | `luma` | heightmap channel: luma, r, g, b, or a |
| `-direction direction` | `normal` | displacement direction: normal, x, y, or z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map file` |  | heightmap PNG file (required) |
| `-midlevel value` | `0.5` | heightmap value in \[0, 1\] producing zero displacement |
| `-o file` |  | output GLB file (required) |
| `-pin-borders` |  | lock open boundary edges to zero displacement |
| `-recompute-normals` | `true` | recompute smooth vertex normals after displacement |
| `-strength metres` | `0.1` | signed displacement scale in metres (negative carves inward) |
| `-uv-scale scale` | `1` | UV tiling scale multiplier (> 0) |
| `-wrap` | `true` | wrap UVs modulo 1.0 for seamless tiling (false clamps to \[0, 1\]) |

## kiln meshmirror

Mirror a mesh across X, Y and/or Z planes with optional seam clipping, UV flipping and normal recomputation.

```sh
kiln meshmirror [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes axes` | `x` | mirror axes: combination of x, y, z (e.g. x, xz, xyz) |
| `-clip` |  | snap vertices within -merge-threshold of the mirror plane onto the exact plane |
| `-flip-u` |  | mirror TEXCOORD\_0.u -> 1 - u on mirrored copies |
| `-flip-v` |  | mirror TEXCOORD\_0.v -> 1 - v on mirrored copies |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merge-threshold distance` | `0.001` | center-plane snap/clip distance in metres (>= 0) |
| `-mirror-groups` | `true` | bind the mirrored copy of skinned parts to the opposite-side bones (humanoid roles, .L/.R, \_L/\_R, Left/Right), as the Mirror modifier's Vertex Groups option; unset, copies mirrored across X are rebound, true rebinds on every axis and false keeps the original side's bones |
| `-o file` |  | output GLB file (required) |
| `-plane offset` |  | mirror plane offset along the mirrored axis in metres |
| `-recompute-normals` |  | recompute smooth normals across the center seam after mirroring |

## kiln meshsolidify

Add wall thickness, reversed inner shell, and stitched perimeter rims to GLB meshes (Blender Solidify).

```sh
kiln meshsolidify [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-even` | `true` | enable even-thickness miter compensation so sharp corners keep uniform wall thickness |
| `-fill-rim` | `true` | stitch open boundary edges between outer and inner shells with rim quads |
| `-flip-normals` |  | invert the resulting shell winding and vertex normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-offset offset` | `-1` | shell placement offset in \[-1, 1\] (-1 inward, 0 centered, +1 outward) |
| `-thickness metres` | `0.05` | shell wall thickness in metres (> 0) |

## kiln mesharray

Duplicate a GLB mesh in a linear row, radial ring, or 2D grid (Blender Array modifier).

```sh
kiln mesharray [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-tangent` | `true` | rotate each radial copy to face outward/tangentially around the ring |
| `-arc degrees` | `360` | angular sweep in degrees for radial mode (-360..360, non-zero) |
| `-axis axis` | `y` | rotation axis for radial mode: x, y, or z |
| `-cols columns` | `3` | grid columns along X for grid mode (1..64) |
| `-count count` | `4` | copy count for linear and radial modes (1..256) |
| `-jitter metres` |  | seeded random position jitter amplitude in metres (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `linear` | array mode: linear, radial, or grid |
| `-o file` |  | output GLB file (required) |
| `-ox metres` |  | constant X offset per copy in metres |
| `-oy metres` |  | constant Y offset per copy in metres |
| `-oz metres` |  | constant Z offset per copy in metres |
| `-radius metres` | `2` | circle radius in metres for radial mode (>= 0) |
| `-rows rows` | `3` | grid rows along Z for grid mode (1..64) |
| `-rx factor` |  | bounding-box-relative X factor (defaults to 1 in linear/grid when all offsets are 0) |
| `-ry factor` |  | bounding-box-relative Y factor |
| `-rz factor` |  | bounding-box-relative Z factor (defaults to 1 in grid when all offsets are 0) |
| `-seed seed` | `1` | deterministic PRNG seed for jitter |
| `-step-rot-y degrees` |  | incremental Y rotation in degrees per linear step |
| `-step-scale scale` | `1` | incremental uniform scale multiplier per linear step (0.1..5.0) |

## kiln meshwireframe

Convert GLB mesh edges into 3D polygonal wireframe struts and corner hubs.

```sh
kiln meshwireframe [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boundary-only` |  | emit struts only on open boundary edges |
| `-crease degrees` |  | minimum dihedral angle in degrees (0..180); skips flatter internal edges such as quad diagonals |
| `-hubs` | `true` | place octahedral joint hubs at active vertices to seal mitered corners |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `0.02` | strut tube radius in metres (> 0) |
| `-replace` | `true` | replace original mesh faces with the wireframe cage (false overlays struts on original mesh) |
| `-sides sides` | `6` | cross-section polygon sides per strut (3..24) |

## kiln meshsubdiv

Subdivide GLB meshes with Loop smooth or Simple 1-to-4 refinement (Blender Subdivision Surface modifier).

```sh
kiln meshsubdiv [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `1` | subdivision levels in \[1..4\] (each level multiplies triangle count by 4) |
| `-mode mode` | `loop` | subdivision mode: loop or simple |
| `-o file` |  | output GLB file (required) |
| `-pin-boundaries` |  | lock open boundary vertex positions in loop mode so borders stay flush |
| `-recompute-normals` | `true` | recompute smooth welded vertex normals after subdivision |

## kiln meshextrude

Extrude individual GLB mesh faces along normals with optional inset tapering and greeble jitter.

```sh
kiln meshextrude [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distance metres` | `0.1` | base extrusion distance in metres along each face normal (non-zero; positive protrudes, negative recesses) |
| `-inset 0..0.95` |  | cap taper factor toward face centroid in 0..0.95 (0 straight prism, 0.5 frustum, 0.95 sharp spike) |
| `-jitter 0..1` |  | seeded height variation factor in 0..1 (distance \* (1 + uniform(-jitter, +jitter))) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-dot 0..1` | `0.5` | world-Y normal alignment threshold in 0..1 for up/down selection |
| `-o file` |  | output GLB file (required) |
| `-ratio 0.01..1.0` | `0.5` | fraction of triangles extruded in 0.01..1.0 when -select random |
| `-seed seed` | `1` | deterministic RNG seed for -select random and -jitter |
| `-select filter` | `all` | face filter: all, up, down, sides, or random |

## kiln meshscrew

Revolve a 2D profile or preset around an axis with optional helical screw pitch into a GLB mesh.

```sh
kiln meshscrew [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `360` | angular sweep per iteration in degrees (-360..360, non-zero) |
| `-axis axis` | `y` | revolution axis: x, y, or z (case-insensitive) |
| `-cap-ends` | `true` | close open top and bottom circular caps when -screw is 0 and \|-angle\| is 360 |
| `-color color` | `#CBD5E1` | base PBR material hex color (#RRGGBB) |
| `-iterations turns` | `1` | number of stacked helical turns (1..32; defaults to 4 for spring, 5 for bolt-thread) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic factor` | `0.1` | PBR metallic factor in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `vase` | built-in lathe/helical profile preset (ignored when -profile is set): vase, goblet, bottle, column, spring, bolt-thread, nozzle, custom |
| `-profile r:y` |  | custom comma-separated 2D r:y profile points in meters (e.g. "0.5:0,0.2:0.5,0.4:1.0") |
| `-roughness factor` | `0.45` | PBR roughness factor in \[0, 1\] |
| `-scale multiplier` | `1` | uniform output size multiplier (> 0) |
| `-screw meters` |  | axial helical advance per full iteration in meters (defaults to 0.14 for spring, 0.08 for bolt-thread) |
| `-steps N` | `32` | angular segments N per iteration (3..256) |

## kiln meshlattice

Deform GLB meshes with an 8-corner free-form lattice cage and stylized presets.

```sh
kiln meshlattice [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-back-scale-y scale` | `1` | Y height scale of the back (z=min) cage corners (> 0) |
| `-bottom-scale-x scale` | `1` | X scale of the bottom 4 cage corners (> 0) |
| `-bottom-scale-z scale` | `1` | Z scale of the bottom 4 cage corners (> 0) |
| `-front-scale-y scale` | `1` | Y height scale of the front (z=max) cage corners (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `custom` | stylized lattice preset: custom, cartoon-lean, keystone, wedge, squash-stretch or perspective |
| `-recompute-normals` | `true` | recompute smooth vertex normals after lattice deformation |
| `-smooth` |  | ease cage (u,v,w) coordinates with smoothstep for organic S-curved transitions |
| `-strength strength` | `1` | blend strength multiplier on cage displacements in \[0, 2\] |
| `-top-scale-x scale` | `1` | X scale of the top 4 cage corners (> 0) |
| `-top-scale-z scale` | `1` | Z scale of the top 4 cage corners (> 0) |
| `-top-shift-x offset` |  | X offset in meters applied to the top 4 cage corners |
| `-top-shift-z offset` |  | Z offset in meters applied to the top 4 cage corners |

## kiln meshvoxel

Voxelize GLB meshes into cubic block hulls with exposed-face extraction.

```sh
kiln meshvoxel [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel factor` |  | micro-gap face inset factor in \[0.0, 0.2\] for stylized block seams |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-materials` | `true` | assign each voxel the material of the nearest intersecting source triangle |
| `-o file` |  | output GLB file (required) |
| `-resolution divisions` | `16` | voxel grid divisions along the longest bounding axis (2..96) |
| `-solid` | `true` | fill enclosed interior volume via Z-column parity for a solid block hull |
| `-voxel-size length` |  | explicit cubic voxel edge length in meters (> 0 overrides -resolution, max 128 cells per axis) |

## kiln meshshrinkwrap

Conform a GLB mesh onto a target GLB surface or PNG terrain heightmap.

```sh
kiln meshshrinkwrap [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | projection axis for project mode: x, y, or z |
| `-heightmap file` |  | target terrain heightmap PNG file (mutually exclusive with -target) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-method method` |  | wrap method: nearest or project (default nearest for -target, project for -heightmap) |
| `-o file` |  | output GLB file (required) |
| `-offset metres` |  | signed surface clearance in metres along the surface normal or projection axis |
| `-preserve-height` |  | preserve each vertex's original elevation above the mesh base when draping |
| `-recompute-normals` | `true` | recompute smooth vertex normals after wrapping |
| `-strength factor` | `1` | blend factor in \[0, 1\] between original and wrapped positions |
| `-target file` |  | target surface GLB file (mutually exclusive with -heightmap) |
| `-terrain-height metres` | `1` | peak vertical elevation in metres for heightmap value 1.0 |
| `-terrain-size metres` |  | world XZ extent of the heightmap in metres (0 fits to source mesh XZ bounds) |

## kiln meshskirt

Extrude a downward grounding skirt along open mesh boundary edges.

```sh
kiln meshskirt [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cap-bottom` |  | close the underside of a flat-bottom skirt with a flat bottom cap polygon fan |
| `-depth metres` | `0.5` | downward skirt drop distance in metres (> 0) |
| `-flat-bottom` | `true` | align skirt bottom to a flat horizontal plane at minY - depth (false follows terrain contour) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-height metres` |  | only skirt open edges within metres of minY (0 disables filtering) |
| `-o file` |  | output GLB file (required) |
| `-taper taper` |  | horizontal skirt bottom taper in \[-0.5, 0.5\] (> 0 flares outward, \< 0 tucks inward) |

## kiln meshcap

Detect and cap open boundary edge loops on GLB meshes to make them watertight (Blender Fill Holes).

```sh
kiln meshcap [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip` |  | reverse cap face winding and normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-sides int` |  | maximum boundary loop edge count to fill (0 fills all closed loops) |
| `-method method` | `fan` | cap triangulation method (fan or earclip) |
| `-o file` |  | output GLB file (required) |

## kiln meshcrease

Split smoothing groups along sharp crease edges and compute weighted auto-smooth vertex normals.

```sh
kiln meshcrease [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `30` | crease angle threshold in degrees (0..180; 0 flat, 180 fully smooth) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preserve-uv-seams` | `true` | keep distinct vertices across UV seam boundaries when smoothing normals |
| `-recompute-tangents` |  | refresh per-vertex glTF TANGENT vectors when TANGENT is present |
| `-weight area-angle` | `area-angle` | normal weighting scheme inside each smoothing group (area-angle, \`area\`, or \`uniform\`) |

## kiln meshbevel

Bevel sharp crease edges with chamfer strips and corner fills (Blender Bevel).

```sh
kiln meshbevel [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `30` | dihedral angle threshold in degrees (0..180); edges steeper than this are beveled |
| `-clamp-overlap` | `true` | clamp bevel offsets per face and edge to prevent overlapping or inverted triangles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-smooth-normals` |  | recompute area-weighted smooth normals across bevel strips |
| `-width metres` | `0.05` | bevel inset/chamfer distance in metres (> 0) |

## kiln meshweld

Merge duplicate and nearly-coincident GLB mesh vertices by distance while optionally preserving UV and normal seams.

```sh
kiln meshweld [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distance float` | `0.001` | spatial merge threshold in meters (> 0) |
| `-drop-degenerates` | `true` | drop triangles whose welded vertex indices collapse |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `all` | Blender Weld mode: all merges every vertex pair within -distance, connected merges only the ends of edges shorter than -distance so touching shells stay apart |
| `-normal-angle float` | `30` | normal angle tolerance in degrees \[0, 180\] when -respect-normals is enabled |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` |  | recompute smooth vertex normals after welding |
| `-respect-normals` |  | only weld vertices whose normals are within -normal-angle degrees |
| `-respect-uvs` | `true` | only weld vertices whose TEXCOORD\_0 coordinates match within -uv-threshold |
| `-uv-threshold float` | `0.0001` | 2D UV distance tolerance when -respect-uvs is enabled (>= 0) |

## kiln meshuvproject

Project clean TEXCOORD\_0 UVs (box, planar, cylindrical, or spherical) onto GLB meshes with optional tangent recomputation.

```sh
kiln meshuvproject [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | primary projection axis: x, y, or z (used by planar, cylindrical, and spherical) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `box` | UV projection mode: box, planar, cylindrical, or spherical |
| `-normalize` |  | remap projected UVs into \[0, 1\]^2 |
| `-o file` |  | output GLB file (required) |
| `-recompute-tangents` | `true` | recompute per-vertex TANGENT attributes after projecting UVs |
| `-scale scale` | `1` | world-space UV tiling scale in tiles per metre (> 0) |

## kiln meshuvtransform

Scale, offset, rotate, flip or normalize TEXCOORD\_0/TEXCOORD\_1 UVs in a GLB.

```sh
kiln meshuvtransform [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel index` |  | UV channel index: 0 for TEXCOORD\_0 or 1 for TEXCOORD\_1 |
| `-flip-u` |  | mirror U coordinates (1 - u) |
| `-flip-v` |  | mirror V coordinates (1 - v) for OpenGL/DirectX conversion |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-aspect` | `true` | preserve UV aspect ratio when -normalize is enabled |
| `-margin fraction` |  | border padding fraction in \[0, 0.25\] when -normalize is enabled |
| `-normalize` |  | fit transformed UVs into \[margin, 1-margin\]^2 |
| `-o file` |  | output GLB file (required) |
| `-offset-u offset` |  | horizontal UV translation offset |
| `-offset-v offset` |  | vertical UV translation offset |
| `-pivot-u coordinate` | `0.5` | horizontal pivot coordinate for scale and rotation |
| `-pivot-v coordinate` | `0.5` | vertical pivot coordinate for scale and rotation |
| `-recompute-tangents` |  | refresh vertex TANGENT vectors after UV transformation |
| `-rotate degrees` |  | counter-clockwise UV rotation in degrees around the pivot |
| `-scale-u factor` | `1` | horizontal UV tiling factor (non-zero) |
| `-scale-v factor` | `1` | vertical UV tiling factor (non-zero) |

## kiln meshcolorbake

Bake procedural AO, height, slope or curvature into GLB COLOR\_0 vertex colors.

```sh
kiln meshcolorbake [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#1E293B` | low/occluded/bottom #RRGGBB hex color |
| `-color-b #RRGGBB` | `#FFFFFF` | high/exposed/top #RRGGBB hex color |
| `-contrast exponent` | `1` | gamma exponent applied to baked scalar (0.1..8.0) |
| `-invert` |  | invert baked scalar (t -> 1 - t) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with existing COLOR\_0 or white (0.0..1.0) |
| `-mode mode` | `ao` | bake mode: ao, height, slope, curvature or ao-height |
| `-o file` |  | output GLB file (required) |
| `-radius distance` |  | AO max ray distance in meters (0 = auto 0.5 \* bbox diagonal) |
| `-samples count` | `32` | hemisphere ray count for ao and ao-height (8..128) |

## kiln meshmatassign

Override PBR material properties on all or name-matched materials in a GLB, or assign a new material if none exists.

```sh
kiln meshmatassign [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha [0, 1]` | `1` | base color alpha override in \[0, 1\] |
| `-alpha-cutoff [0, 1]` | `0.5` | alpha mask cutoff threshold in \[0, 1\] |
| `-alpha-mode mode` |  | glTF alpha mode: opaque, mask or blend |
| `-color #RRGGBB` |  | base color override as sRGB hex #RRGGBB or \`#RRGGBBAA\` |
| `-double-sided true` |  | override double-sided rendering (true or \`-double-sided=false\`) |
| `-emissive #RRGGBB` |  | emissive color override as sRGB hex #RRGGBB |
| `-emissive-strength scale` | `1` | emissive intensity scale (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match filter` |  | case-insensitive substring filter on material names (empty updates all materials) |
| `-metallic [0, 1]` |  | metallic factor override in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-rename name` |  | new name for matched material(s) or a created material |
| `-roughness [0, 1]` | `0.5` | roughness factor override in \[0, 1\] |

## kiln meshremesh

Isotropically remesh GLB surfaces to uniform target edge lengths (split, collapse, flip, tangential relax).

```sh
kiln meshremesh [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-iterations passes` | `3` | number of split-collapse-flip-relax passes in \[1..12\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-triangles cap` | `50000` | safety triangle cap in \[100..250000\] during edge splitting |
| `-o file` |  | output GLB file (required) |
| `-preserve-borders` | `true` | lock open boundary vertices during collapse and smoothing |
| `-recompute-normals` | `true` | recompute smooth weighted vertex normals after remeshing |
| `-smooth weight` | `0.25` | tangential Laplacian smoothing weight per pass in \[0.0..0.8\] |
| `-target-edge length` |  | target edge length in meters (>= 0; 0 uses 0.5 \* input mean edge length) |

## kiln meshdecimate

Decimate GLB meshes with Garland-Heckbert QEM edge collapses for LOD generation (Blender Decimate modifier).

```sh
kiln meshdecimate [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-allow-seams` |  | with -attr-weight, let collapses cross UV seams and part (material) borders |
| `-attr-weight w` |  | weight w (>= 0) of UV, normal and vertex colour error in the collapse cost; > 0 also locks UV seams and part borders |
| `-invert-vgroup` |  | use 1 - w for the -vgroup weights |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error error` |  | maximum quadric error threshold (>= 0; stops early when exceeded) |
| `-o file` |  | output GLB file (required) |
| `-preserve-borders` | `true` | lock open boundary edges so terrain tiles and skirts keep crisp perimeters |
| `-ratio float` | `0.5` | target fraction of original triangles to retain in \[0.01..1.0\] |
| `-recompute-normals` | `true` | recompute smooth weighted vertex normals after decimation |
| `-symmetry axis` |  | collapse each edge with its mirror image across the local axis plane x, y or z so a symmetric mesh stays symmetric |
| `-target-tris count` |  | explicit target triangle count (>= 0; overrides -ratio when > 0) |
| `-vgroup channel` |  | per-vertex weight channel whose weighted vertices resist collapse: joint:\<name> (that joint's skin weights) or color:r\|g\|b\|a (a COLOR\_0 channel) |
| `-vgroup-factor f` | `1` | strength f in \[0..1000\] of -vgroup: a weighted edge's cost is scaled by 1 + f\*(w0+w1) |

## kiln meshcollider

Generate watertight low-poly physics collision proxy meshes from a GLB.

```sh
kiln meshcollider [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | primary axis (x, y, z) for capsule and cylinder |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin margin` |  | uniform outward collision padding margin in meters (>= 0) |
| `-name name` | `UCX_collider` | collider node and mesh name inside the exported GLB (e.g. UCX\_prop) |
| `-o file` |  | output GLB file (required) |
| `-segments segments` | `16` | tessellation segments for sphere, capsule, and cylinder (6..64) |
| `-shape shape` | `hull` | collision proxy shape: hull, box, sphere, capsule, or cylinder |

## kiln meshscatter

Scatter instanced prop GLBs across a surface mesh with Poisson-disk spacing and slope/elevation filters.

```sh
kiln meshscatter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-normal [0, 1]` |  | blend prop +Y from world +Y (0) to surface normal (1) in \[0, 1\] |
| `-count instances` | `32` | target number of prop instances (>= 1) |
| `-include-surface` |  | include the original surface mesh alongside scattered props |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `90` | maximum surface slope angle from +Y in degrees (\[0, 180\]) |
| `-max-y metres` |  | optional maximum world-Y elevation in metres |
| `-min-dist metres` |  | Poisson-disk minimum Euclidean spacing in metres (>= 0) |
| `-min-y metres` |  | optional minimum world-Y elevation in metres |
| `-o file` |  | output GLB file (required) |
| `-prop file` |  | prop GLB file to instance across the surface (required) |
| `-random-yaw` | `true` | apply random \[0, 360) degree rotation around local up axis |
| `-scale-max factor` | `1.2` | maximum uniform random scale factor (>= scale-min) |
| `-scale-min factor` | `0.8` | minimum uniform random scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-sink metres` |  | offset along surface normal in metres (negative sinks prop into surface) |
| `-surface file` |  | surface terrain or mesh GLB file to scatter onto (required) |

## kiln meshinfo

Inspect GLB geometry, topology, watertightness, UV bounds, surface area, volume, and game-asset budget gates.

```sh
kiln meshinfo [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-tris N` |  | fail if triangle count exceeds N (0 disables) |
| `-max-verts N` |  | fail if vertex count exceeds N (0 disables) |
| `-no-nonmanifold` |  | fail if mesh has any non-manifold edges |
| `-require-unit-uv` |  | fail if any UV vertex lies outside \[0, 1\] x \[0, 1\] |
| `-require-uvs` |  | fail if mesh has no UV coordinates |
| `-require-watertight` |  | fail if mesh is not watertight |

## kiln meshbridge

Bridge open boundary edge loops with smooth multi-segment rings.

```sh
kiln meshbridge [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all-pairs` |  | greedily bridge all mutually closest open boundary loop pairs instead of only the closest pair |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merge` |  | weld each loop pair onto one shared ring instead of adding faces (loops need equal vertex counts) |
| `-merge-factor factor` | `0.5` | merged ring position factor in \[0, 1\] from Loop A to Loop B |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` | `true` | recompute smooth area-weighted normals on the bridged geometry |
| `-segments segments` | `1` | number of longitudinal bridge segments in \[1, 64\] |
| `-smooth smooth` |  | cubic Hermite / bulge profile smooth factor in \[-1, 1\] (> 0 curves outward, \< 0 pinches inward) |
| `-twist twist` |  | integer vertex twist offset around Loop B |

## kiln meshslice

Bisect a GLB mesh along an axis or custom plane with optional cut-face capping and half separation.

```sh
kiln meshslice [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | cutting plane normal axis: x, y, z or custom (case-insensitive) |
| `-cap` | `true` | cap closed cut-plane cross-section loops with outward normals and planar UVs |
| `-gap gap` |  | separation gap (>= 0) along +/-normal when -keep both |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep half` | `above` | which half to keep: above, below or both |
| `-normal nx,ny,nz` |  | custom cutting plane normal as nx,ny,nz (normalized automatically; implies -axis custom) |
| `-o file` |  | output GLB file (required) |
| `-offset offset` |  | signed plane offset along the plane normal in metres |
| `-recompute-normals` |  | recompute vertex normals after slicing |

## kiln meshtangent

Compute Gram-Schmidt orthogonalized vertex tangents with bitangent handedness for normal-mapped GLB assets.

```sh
kiln meshtangent [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-handedness` |  | negate tangent handedness w (+1 \<-> -1) for opposite bitangent sign conventions |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` |  | recompute smooth angle-weighted vertex normals before tangent generation |
| `-uv-channel channel` |  | UV attribute channel to derive tangents from (0 or 1) |
| `-weight mode` | `angle` | triangle tangent weighting mode: angle, area, or uniform |

## kiln meshlod

Generate a multi-level LOD GLB chain (LOD0..LODn) via QEM edge-collapse decimation and write a screen-height manifest.

```sh
kiln meshlod [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | optional JSON manifest output file path |
| `-min-tris int` | `4` | minimum triangle count floor per LOD level (>= 1) |
| `-out-dir directory` |  | output directory for generated \<prefix>\_LOD\<n>.glb files (required) |
| `-prefix prefix` |  | output filename prefix (default derived from input filename stem) |
| `-preserve-borders` | `true` | lock open boundary vertices so modular and terrain tiles never crack at lower LODs |
| `-ratios ratios` | `1.0,0.5,0.25,0.12` | comma-separated non-increasing target triangle ratios in (0, 1\] |
| `-recompute-normals` | `true` | recompute smooth weighted vertex normals on decimated LODs |

## kiln meshmerge

Combine multiple GLB assets into one static draw-call-batched GLB with material merging.

```sh
kiln meshmerge [flags] <in1.glb> <in2.glb> [in3.glb ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-batch-by-material` | `true` | merge submeshes sharing identical materials into a single draw call |
| `-dedup-verts` |  | weld duplicate vertices sharing position, normal and UV |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-recenter` |  | recenter combined bounds to X/Z = 0 and Y-min = 0 (ground flush) |
| `-recompute-normals` |  | recompute smooth area-weighted vertex normals after merging |
| `-spacing metres` |  | optional horizontal +X gap in metres between consecutive input bounding boxes (>= 0) |

## kiln meshsplit

Split a GLB mesh into separate GLB files by loose parts, material, or submesh.

```sh
kiln meshsplit [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-tris count` | `1` | minimum triangle count to keep a split part (>= 1) |
| `-mode mode` | `loose` | split mode: loose, material, or submesh |
| `-out-dir directory` |  | output directory for split GLB files (required) |
| `-prefix prefix` |  | output filename prefix (defaults to input filename stem) |
| `-recenter` |  | recenter each split part's pivot to X/Z center = 0, Y-min = 0 |

## kiln meshnormal

Edit vertex normals (face-weighted, auto-smooth, flat, smooth, radial) and triangle winding.

```sh
kiln meshnormal [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `35` | dihedral angle threshold in degrees (0..180) for autosmooth |
| `-flip` |  | reverse triangle winding and negate normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode string` | `weighted` | normal mode: weighted, smooth, flat, autosmooth, or radial |
| `-o file` |  | output GLB file (required) |
| `-recalc-outside` |  | flip closed connected components with negative signed volume so normals point outward |
| `-weight-power float` | `2` | face-area weight exponent (0..10) for weighted and autosmooth |

## kiln meshrepair

Clean and repair GLB mesh geometry: weld vertices preserving UV seams, drop degenerate/duplicate triangles, compact unused vertices, fix invalid normals, and orient closed shells outward.

```sh
kiln meshrepair [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-area-eps m^2` | `1e-10` | minimum triangle area in m^2 kept by -drop-degenerate (>= 0) |
| `-compact-unused` | `true` | remove unreferenced orphan vertices and remap indices densely |
| `-drop-degenerate` | `true` | remove triangles with repeated vertex indices or area below -area-eps |
| `-drop-duplicate-tris` | `true` | remove exact duplicate triangles sharing the same unordered vertex triple |
| `-fix-normals` | `true` | replace NaN/Inf/near-zero normals (\|n\| \< 1e-6) with incident smooth normals and normalize all normals |
| `-fix-winding` | `true` | flip closed connected components (0 boundary edges) with negative signed volume outward |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preserve-uv-seams` | `true` | preserve UV seams (UV distance > 1e-4) when welding coincident vertices |
| `-weld metres` | `1e-05` | spatial vertex weld distance in metres (>= 0; 0 disables welding) |

## kiln meshuvcheck

Validate GLB UV maps for out-of-bounds islands, flipped winding, degenerate faces, overlaps, coverage, and texel density.

```sh
kiln meshuvcheck [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-check-overlaps` | `true` | detect strictly interior-overlapping UV triangle pairs |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-coverage fraction` |  | fail if UV coverage ratio is below this fraction in \[0, 1\] (0 disables) |
| `-no-degenerate` |  | fail if any UV triangles have near-zero area |
| `-no-flipped` |  | fail if any UV triangles have negative signed area |
| `-no-overlaps` |  | fail if any overlapping UV triangle pairs are detected |
| `-require-unit-box` |  | fail if UVs are missing or any UV falls outside \[0,1\]x\[0,1\] |
| `-tex-size pixels` | `1024` | reference square texture resolution in pixels (>= 16) for texel density |
| `-uv-channel index` |  | UV channel index to inspect: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1 lightmap) |

## kiln meshtransform

Bake translation, Euler rotation, scale, axis conversion, and unit scaling into a GLB mesh.

```sh
kiln meshtransform [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis-convert preset` | `none` | coordinate-system preset: none, z-up-to-y-up, y-up-to-z-up or flip-z |
| `-ground` |  | shift Y after transforming so the minimum Y bound sits at 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rotate rx,ry,rz` | `0,0,0` | XYZ Euler rotation rx,ry,rz in degrees |
| `-scale s` | `1,1,1` | uniform s or per-axis \`sx,sy,sz\` scale (non-zero on all axes) |
| `-translate x,y,z` | `0,0,0` | translation x,y,z applied after scale and rotation |
| `-units preset` | `none` | physical unit preset: none, cm-to-m, mm-to-m, m-to-cm or inch-to-m |

## kiln meshuvpack

Repack GLB UV islands into \[0, 1\] with gutter margins, optional 90-degree rotation, and uniform texel-density normalization.

```sh
kiln meshuvpack [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-copy-from-uv0` |  | copy UV0 into UV1 before packing when -uv-channel=1 and UV1 is missing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin float` | `0.01` | normalized UV gutter margin in \[0, 0.25) between islands and around borders |
| `-normalize-scale` | `true` | normalize each island scale by sqrt(worldArea / uvArea) for uniform texel density |
| `-o file` |  | output GLB file (required) |
| `-rotate` | `true` | allow 90-degree island rotation during packing to improve utilization |
| `-uv-channel int` |  | UV channel to pack: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1) |

## kiln meshoutline

Generate a crack-free inverted-hull anime/cel-shaded outline shell along welded smooth normals for GLB meshes.

```sh
kiln meshoutline [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#141418` | outline material sRGB #RRGGBB base color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `outline` | outline material name |
| `-o file` |  | output GLB file (required) |
| `-relative` |  | scale -thickness proportionally by the input bounding-box diagonal |
| `-shell-only` |  | output only the inverted-hull outline shell without original submeshes |
| `-thickness distance` | `0.02` | outline extrusion distance in metres (> 0, or fraction of bbox diagonal with -relative) |

## kiln meshcage

Generate a topology-preserving smooth-normal baking cage for a low-poly GLB mesh.

```sh
kiln meshcage [flags] <low.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-high file` |  | optional high-poly source GLB file for automatic envelope fitting |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin distance` | `0.005` | extra clearance distance beyond high-poly protrusions during auto-fit (>= 0) |
| `-max-push distance` |  | maximum per-vertex push distance in metres (0 disables clamping) |
| `-o file` |  | output cage GLB file (required) |
| `-push distance` | `0.02` | base outward extrusion distance along welded smooth normals (>= 0) |
| `-recompute-normals` | `true` | recompute smooth cage vertex normals after extrusion |
| `-relative` |  | scale -push by the low-poly bounding box diagonal |
| `-smooth-passes passes` | `2` | Laplacian smoothing passes on per-vertex push scalar (0-16) |

## kiln meshbillboard

Generate crossed-card, star-card, and clumped foliage billboard GLBs.

```sh
kiln meshbillboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backfaces` |  | duplicate back-facing triangles with inverted normals |
| `-bend bend` |  | quadratic bend along card forward axis (-1..1) |
| `-cards cards` |  | number of cards (0 uses layout default: 1 single, 2 cross, 3 star, 5 clump; star 2..12, clump 2..16) |
| `-color color` | `#ffffff` | material base color in #RRGGBB hex |
| `-double-sided` | `true` | set glTF material doubleSided flag |
| `-height height` | `1` | card height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `cross` | card layout: single, cross, star, or clump |
| `-material name` | `billboard` | glTF material name |
| `-normal-mode mode` | `up` | vertex normal mode: up, radial, or face |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for clump layout |
| `-spread radius` | `0.35` | scatter radius in meters for clump layout (>= 0) |
| `-subdiv-y subdivisions` | `1` | vertical quad subdivisions (1..8) |
| `-width width` | `1` | card width in meters (> 0) |
| `-wind-colors` | `true` | write COLOR\_0 root-to-tip wind-sway gradient (0 at root to 1 at tips) |

## kiln meshground

Snap or conform a GLB prop onto a flat ground plane or target terrain GLB surface.

```sh
kiln meshground [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-slope factor` |  | slope normal alignment factor in \[0, 1\] (drop mode with -terrain) |
| `-center-xz` |  | center XZ bounding box to (0, 0) before grounding (when no -terrain) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `drop` | grounding mode: drop or conform |
| `-o file` |  | output GLB file (required) |
| `-per-component` |  | ground each loose connected component independently |
| `-sink offset` |  | vertical offset in metres after grounding (negative sinks base into ground) |
| `-terrain file` |  | optional target terrain GLB file (flat plane at -y when empty) |
| `-y elevation` |  | target flat ground elevation in metres (fallback height outside terrain) |

## kiln meshlightmap

Unwrap and pack non-overlapping lightmap UVs onto TEXCOORD\_1 (or TEXCOORD\_0) via planar chart clustering and MaxRects packing.

```sh
kiln meshlightmap [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `66` | maximum face-normal degrees deviation within a planar chart (1..179) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pad-pixels pixels` | `4` | gutter padding between charts in pixels (>= 0) |
| `-resolution pixels` | `512` | target lightmap atlas pixels per side (16..16384) |
| `-uv-channel channel` | `1` | target UV channel: 1 for TEXCOORD\_1 (preserves TEXCOORD\_0) or 0 for TEXCOORD\_0 |

## kiln meshquantize

Quantize GLB vertex positions and UVs to fixed-point bit depths or a world grid.

```sh
kiln meshquantize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-drop-degenerate` | `true` | remove triangles collapsed to zero area after quantization |
| `-grid step` |  | explicit world-space grid step (> 0 overrides -pos-bits) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pos-bits depth` | `12` | fixed-point position bit depth in \[0, 16\] across the mesh bounds (0 disables) |
| `-recompute-normals` |  | recompute vertex normals after quantization |
| `-uv-bits depth` |  | UV quantization bit depth in \[0, 16\] (0 disables) |

## kiln meshshadow

Generate a single-draw-call GPU shadow-caster and depth-prepass proxy GLB.

```sh
kiln meshshadow [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias bias` |  | inward normal shadow bias in \[-0.5, 0.5\] (positive shrinks inward) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `shadow_proxy` | single matte material name for the shadow proxy |
| `-min-part-tris triangles` |  | drop loose connected parts with fewer than this many triangles (>= 0) |
| `-min-tris count` | `4` | minimum triangle count preserved during decimation (>= 1) |
| `-o file` |  | output GLB file (required) |
| `-ratio float` | `0.5` | target fraction of welded triangles to retain in (0, 1\] |
| `-target-tris count` |  | explicit target triangle count (>= 0; overrides -ratio when > 0) |
| `-weld meters` | `0.0001` | spatial vertex weld radius in meters (>= 0) |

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
| `-o file` |  | output GLB file (required) |

## kiln meshskincheck

Validate rigged GLB bone weights, joint index bounds, influence counts, unused joints, and GPU skinning joint budgets.

```sh
kiln meshskincheck [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-joints N` |  | fail if total joint count exceeds N (0 disables) |
| `-require-skin` |  | fail if the GLB has no skins |
| `-strict-weights` | `true` | fail on unnormalized, zero, negative, NaN weights or out-of-range joint indices |
| `-tolerance float` | `0.001` | maximum allowed \|sum(weights) - 1.0\| per skinned vertex |

## kiln meshdecal

Project a surface-conforming decal mesh onto GLB geometry via 6-plane box clipping and UV projection.

```sh
kiln meshdecal [flags] <surface.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#ffffff` | decal material base color as sRGB #RRGGBB |
| `-depth depth` | `1` | decal box depth (> 0) along projection direction in metres |
| `-dir dx,dy,dz` | `0,-1,0` | projection ray dx,dy,dz direction (normalized automatically) |
| `-height height` | `1` | decal box height (> 0) along local up axis in metres |
| `-include-surface` |  | retain the original surface mesh alongside the projected decal submesh |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `decal` | material name assigned to the projected decal mesh |
| `-max-angle angle` | `80` | maximum surface normal angle in (0, 180\] degrees against -dir |
| `-o file` |  | output GLB file (required) |
| `-offset offset` | `0.003` | normal push offset (>= 0) along surface normals in metres to prevent Z-fighting |
| `-origin x,y,z` | `0,0,0` | world-space center x,y,z of the decal projection box |
| `-roll degrees` |  | in-plane decal rotation in degrees around projection direction |
| `-width width` | `1` | decal box width (> 0) along local right axis in metres |

## kiln meshnavmesh

Extract a walkable AI navigation mesh from a level GLB using slope, ceiling clearance, and region-area filters.

```sh
kiln meshnavmesh [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` |  | minimum vertical +Y overhead clearance in metres (>= 0, 0 disables ceiling raycast) |
| `-color #RRGGBB` | `#22ccff` | NavMesh material #RRGGBB hex color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `navmesh` | NavMesh material name inside the exported GLB |
| `-max-slope degrees` | `45` | maximum walkable surface slope angle from +Y in degrees (\[0, 89.9\]) |
| `-max-y metres` |  | optional maximum world-Y elevation in metres |
| `-min-area square-metres` |  | minimum connected walkable region area in square-metres (>= 0) |
| `-min-y metres` |  | optional minimum world-Y elevation in metres |
| `-o file` |  | output NavMesh GLB file (required) |
| `-y-offset metres` | `0.02` | upward +Y overlay lift in metres (>= 0) |

## kiln meshskinfix

Clean, prune, limit per-vertex bone influences, repair out-of-range joints, and renormalize skin weights in a rigged GLB.

```sh
kiln meshskinfix [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fallback-joint index` |  | fallback joint index (>= 0) assigned to zero-weight vertices |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-influences [1, 4]` | `4` | maximum bone influences per vertex in \[1, 4\] |
| `-o file` |  | output GLB file (required) |
| `-prune threshold` | `0.001` | prune bone weights strictly below threshold in \[0, 0.5\] |
| `-sort` | `true` | sort each vertex's (joint, weight) pairs descending by weight |

## kiln meshsymmetry

Clip and symmetrize a mesh across an X, Y or Z plane with center-seam snapping and UV options.

```sh
kiln meshsymmetry [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-direction direction` | `+x-to--x` | symmetry direction: +x-to--x, -x-to-+x, +y-to--y, -y-to-+y, +z-to--z or -z-to-+z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mirror-groups` | `true` | bind the mirrored copy of skinned parts to the opposite-side bones (humanoid roles, .L/.R, \_L/\_R, Left/Right), as the Mirror modifier's Vertex Groups option; unset, copies mirrored across X are rebound, true rebinds on every axis and false keeps the original side's bones |
| `-mirror-uv` |  | mirror TEXCOORD\_0.u -> 1 - u on the mirrored half |
| `-o file` |  | output GLB file (required) |
| `-offset coordinate` |  | symmetry plane coordinate along the chosen axis in metres |
| `-recompute-normals` |  | recompute smooth area-weighted normals across the welded center seam |
| `-shift-uv offset` |  | optional U offset added to the mirrored half UVs (e.g. 1.0 for UDIM+1 baking) |
| `-weld tolerance` | `0.0001` | center-plane snap tolerance in metres (>= 0) |

## kiln meshoptimize

Optimize GLB triangle order for GPU post-transform vertex-cache locality (Forsyth ACMR/ATVR), vertex-fetch order, and duplicate vertices.

```sh
kiln meshoptimize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache` | `true` | reorder triangles with Tom Forsyth linear-speed vertex-cache optimization |
| `-cache-size N` | `32` | simulated GPU vertex-cache size N (8-64) |
| `-dedup` | `true` | merge identical-attribute vertices and drop unreferenced vertices before cache optimization |
| `-fetch` | `true` | reorder vertex buffers by first appearance for sequential GPU vertex-fetch reads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |

## kiln meshinst

Create a zero-duplication multi-node instanced GLB scene from a JSON/CSV transform list or procedural layout.

```sh
kiln meshinst [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols count` | `3` | grid column count along +X |
| `-count count` |  | instance count for circle (default 8) or line (default 5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout mode` | `grid` | procedural layout mode: grid, circle or line |
| `-o file` |  | output GLB file (required) |
| `-radius meters` | `3` | circle layout radius in meters |
| `-random-yaw [0, 360)` |  | add deterministic random Y rotation in \[0, 360) degrees |
| `-rows count` | `3` | grid row count along +Z |
| `-scale-jitter [0, 0.9]` |  | deterministic uniform scale jitter in \[0, 0.9\] |
| `-seed seed` | `1` | deterministic random seed for -random-yaw and -scale-jitter |
| `-spacing meters` | `2` | instance spacing along +X in meters |
| `-spacing-z meters` |  | grid spacing along +Z in meters (defaults to -spacing) |
| `-transforms file` |  | explicit JSON array or CSV transform file |

## kiln meshlodcheck

Validate a multi-LOD GLB chain for monotonic triangle reduction, bounding-box drift, material parity, and surface-to-surface geometric deviation.

```sh
kiln meshlodcheck [flags] <lod0.glb> <lod1.glb> [lod2.glb ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-bounds-drift ratio` |  | fail if any LOD's normalized AABB corner drift exceeds this ratio (0 disables) |
| `-max-error-pct percent` |  | fail if any LOD's max symmetric surface error exceeds this percent of LOD0 bbox diagonal (0 disables) |
| `-require-monotonic` | `true` | fail if any LOD has >= triangles than the previous LOD |
| `-require-same-materials` |  | fail if any LOD's material count differs from LOD0 |
| `-samples count` | `512` | deterministic surface sample count per LOD (16-8192) |

## kiln meshvcolor

Paint, gradient-fill, material-ID tag, invert or blend GLB COLOR\_0 vertex colors.

```sh
kiln meshvcolor [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | gradient axis: x, y or z |
| `-blend op` | `replace` | blend op with existing COLOR\_0: replace, multiply, add or lerp |
| `-channels mask` | `rgba` | channel write mask: non-empty subset of r, g, b, a |
| `-color-a #RRGGBB` | `#ffffff` | primary #RRGGBB or \`#RRGGBBAA\` sRGB hex color |
| `-color-b #RRGGBB` | `#000000` | secondary #RRGGBB or \`#RRGGBBAA\` sRGB hex color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor for multiply, add or lerp (0.0..1.0) |
| `-mode mode` | `solid` | paint mode: solid, gradient, radial, material-id or invert |
| `-o file` |  | output GLB file (required) |
| `-power exponent` | `1` | gradient curve exponent (> 0) |

## kiln meshboundsfix

Audit and repair glTF POSITION and animation timestamp accessor min/max bounds with optional frustum-culling padding.

```sh
kiln meshboundsfix [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | recompute min/max for all numeric accessors, not only POSITION and animation input |
| `-check-only` |  | audit bounds without writing an output file and fail if any bounds are missing or stale |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output GLB path (required unless -check-only) |
| `-pad metres` |  | symmetric world-space padding in metres (>= 0) added to POSITION bounds for frustum-culling safety |

## kiln meshexplode

Separate loose parts, submeshes, or faces radially or along an axis for bake separation and exploded views.

```sh
kiln meshexplode [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | world axis for -mode axis: x, y, or z |
| `-distance distance` | `0.5` | explosion separation distance (>= 0) |
| `-group mode` | `loose` | part grouping mode: loose, submesh, or face |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-center` |  | keep the part closest to the assembly center stationary |
| `-mode mode` | `radial` | displacement mode: radial or axis |
| `-o file` |  | output GLB file (required) |
| `-proportional` |  | scale radial push proportionally to initial distance from assembly center |

## kiln meshgrid

Generate a subdivided terrain or floor grid GLB with optional heightmap displacement and perimeter skirt.

```sh
kiln meshgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-y metres` |  | base elevation offset in metres |
| `-color #RRGGBB` | `#889977` | base sRGB #RRGGBB material colour |
| `-depth depth` | `10` | grid world Z depth centered at 0 (> 0) |
| `-height-scale metres` | `2` | maximum vertical displacement metres when -heightmap is set (>= 0) |
| `-heightmap file` |  | optional PNG/JPEG heightmap file for vertical displacement |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `terrain` | glTF material name |
| `-o file` |  | output GLB file (required) |
| `-segs-x int` | `32` | quad subdivisions along X in \[1, 512\] |
| `-segs-z int` | `32` | quad subdivisions along Z in \[1, 512\] |
| `-skirt depth` |  | downward perimeter skirt depth below base-y (>= 0) |
| `-uv-tile-u float` | `1` | UV repeat count along U (> 0) |
| `-uv-tile-v float` | `1` | UV repeat count along V (> 0) |
| `-width width` | `10` | grid world X width centered at 0 (> 0) |

## kiln meshsubmesh

Inspect, filter, prune, and draw-order sort GLB submeshes by material, glob, index, or triangle count.

```sh
kiln meshsubmesh [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-drop patterns` |  | comma-separated submesh indices, material names, or glob patterns to drop (mutually exclusive with -keep) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep patterns` |  | comma-separated submesh indices, material names, or glob patterns to keep (mutually exclusive with -drop) |
| `-min-tris N` |  | drop submeshes with fewer than N triangles (>= 0) |
| `-o file` |  | output GLB file (omit for inspect-only mode) |
| `-sort order` | `none` | submesh sort order: none, draw-order, tris-desc, or material |

## kiln meshuvcopy

Copy, swap or move TEXCOORD UV channels across primitives in a GLB without modifying binary buffers.

```sh
kiln meshuvcopy [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-from index` |  | source UV channel index in \[0, 3\] (TEXCOORD\_N) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match filter` |  | case-insensitive substring filter on material names (empty targets all primitives) |
| `-mode mode` | `copy` | UV channel operation mode: copy, swap or move |
| `-o file` |  | output GLB file (required) |
| `-only-missing` |  | in copy mode, only populate primitives missing the destination UV channel |
| `-to index` | `1` | destination UV channel index in \[0, 3\] (TEXCOORD\_N) |

## kiln meshuvtile

Calibrate UV texel density (px/m), apply repeat tiling, or offset UVs into a UDIM tile.

```sh
kiln meshuvtile [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match substring` |  | optional case-insensitive material name substring filter |
| `-o file` |  | output GLB file (required) |
| `-repeat-u multiplier` | `1` | horizontal UV tiling multiplier (non-zero) |
| `-repeat-v multiplier` | `1` | vertical UV tiling multiplier (non-zero) |
| `-tex-size pixels` | `1024` | reference square texture pixels for texel density (>= 16) |
| `-texel-density px/m` |  | target area-weighted texel density in px/m (0 disables) |
| `-udim number` |  | UDIM tile number in 1001..1100 (0 disables) |
| `-uv-channel index` |  | UV channel index: 0 for TEXCOORD\_0 or 1 for TEXCOORD\_1 |

## kiln meshdouble

Convert thin single-sided GLB meshes into double-sided assets via geometry duplication or material flags.

```sh
kiln meshdouble [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-back-u` |  | mirror back-face U coordinate (1 - u) in geometry mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match substring` |  | optional case-insensitive material name substring filter |
| `-mode mode` | `geometry` | conversion mode: geometry (duplicate flipped back faces) or material (set glTF doubleSided=true) |
| `-o file` |  | output GLB file (required) |
| `-offset offset` |  | back-face separation offset in metres along -normal (>= 0, geometry mode) |

## kiln meshpipe

Sweep a twist-free 3D pipe, cable, duct, or hose along control points or a preset into a GLB mesh.

```sh
kiln meshpipe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cap` | `true` | cap open start and end circles (ignored when -closed is set) |
| `-closed` |  | close the path seamlessly into a loop |
| `-color color` | `#7a8490` | base PBR material hex color (#RRGGBB) |
| `-end-radius radius` |  | optional end radius in meters for tapered pipes (0 uses -radius) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `pipe` | embedded PBR material name |
| `-o file` |  | output GLB file (required) |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z control points in meters (e.g. "0,0,0;0,2,0;2,2,0") |
| `-preset preset` | `l-bend` | built-in 3D path preset (ignored when -points is set): l-bend, u-bend, s-curve, arch, coil |
| `-radius radius` | `0.1` | tube cross-section radius in meters (> 0) |
| `-sides segments` | `12` | radial cross-section segments (3..64) |
| `-smooth` | `true` | subdivide path with a centripetal Catmull-Rom spline |
| `-steps steps` | `8` | spline subdivision steps per segment when -smooth is enabled (1..64) |
| `-uv-tile-v scale` | `1` | UV V-coordinate scale per meter of arc length (> 0) |

## kiln meshwall

Generate modular game-level wall pieces (solid, doorway, window, archway, corner) with optional trim moldings and seamless world-space UVs.

```sh
kiln meshwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#b8b0a4` | wall material sRGB #RRGGBB base color |
| `-height height` | `3` | wall height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-opening-height height` |  | opening height in metres (0 uses style default: 2.2 doorway/archway, 1.2 window) |
| `-opening-width width` |  | opening width in metres (0 uses style default: 1.2 doorway/archway, 1.4 window) |
| `-sill-height height` | `1` | window sill height in metres (>= 0) |
| `-style style` | `solid` | wall module style: solid, doorway, window, archway, or corner |
| `-thickness thickness` | `0.3` | wall thickness in metres (> 0) |
| `-trim` |  | add baseboard, crown molding, and opening frame casing in a dedicated trim material |
| `-trim-color #RRGGBB` | `#5a4a3c` | trim material sRGB #RRGGBB base color |
| `-uv-scale float` | `1` | metres per world-space UV repeat (> 0) |
| `-width width` | `4` | wall width in metres (> 0) |

## kiln meshstairs

Generate procedural modular game staircases (straight, l-turn, u-turn, spiral) with world-space UVs and optional railings.

```sh
kiln meshstairs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#9a948c` | stairs material sRGB #RRGGBB base color |
| `-depth depth` | `0.3` | per-step tread depth in metres (> 0) |
| `-height height` | `3` | total vertical height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `straight` | staircase layout: straight, l-turn, u-turn, or spiral |
| `-o file` |  | output GLB file (required) |
| `-rail-color #RRGGBB` | `#3a3e44` | railing material sRGB #RRGGBB base color |
| `-railings` |  | add side handrails and vertical support posts in a distinct railing material |
| `-solid` | `true` | extrude solid underside down to Y=0 (false for floating treads) |
| `-spiral-deg degrees` | `360` | total sweep degrees around +Y for spiral staircases (non-zero) |
| `-steps steps` | `12` | number of stair steps in \[2, 128\] |
| `-width width` | `1.5` | stair tread width in metres (> 0) |

## kiln meshterrain

Generate seeded procedural 3D terrain chunk GLBs.

```sh
kiln meshterrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome-colors` | `true` | bake elevation and slope biome shading into COLOR\_0 |
| `-depth depth` | `20` | chunk depth along Z in meters (> 0) |
| `-freq frequency` | `2` | base procedural noise frequency (> 0) |
| `-height relief` | `5` | maximum vertical relief in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-octaves octaves` | `5` | noise octaves (1..8) |
| `-preset preset` | `hills` | terrain preset: hills, mountains, canyon, island, crater, or dunes |
| `-seed seed` | `1` | deterministic heightfield seed |
| `-segs N` | `64` | grid resolution N producing N x N quads (4..256) |
| `-skirt depth` |  | downward perimeter chunk skirt depth in meters (>= 0) |
| `-uv-tile tiling` | `4` | world-space UV tiling factor (> 0) |
| `-width width` | `20` | chunk width along X in meters (> 0) |

## kiln meshroof

Generate modular architectural roof GLBs (gable, hip, shed, pagoda, dome).

```sh
kiln meshroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#8c4234` | roof material base color in #RRGGBB hex |
| `-depth depth` | `4` | building footprint depth along Z in meters (> 0) |
| `-height height` | `1.8` | roof peak height above Y=0 in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-overhang overhang` | `0.3` | horizontal eaves overhang beyond footprint in meters (>= 0) |
| `-style style` | `gable` | roof style: gable, hip, shed, pagoda, or dome |
| `-thickness thickness` | `0.12` | roof slab thickness in meters (> 0) |
| `-trim` | `true` | add ridge beam, fascia, or drum trim in a separate trim material |
| `-trim-color color` | `#4a3a2e` | trim material base color in #RRGGBB hex |
| `-uv-scale scale` | `1` | world-space shingle/tile UV scale (> 0) |
| `-width width` | `4` | building footprint width along X in meters (> 0) |

## kiln meshrock

Generate procedural boulders, cliff slabs, crystal clusters, stalagmites, and low-poly rock GLBs.

```sh
kiln meshrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#7a7670` | base rock color in #RRGGBB hex |
| `-detail level` | `3` | icosphere subdivision level (1..5) |
| `-flat` |  | use flat per-triangle normals (defaults to true for lowpoly and crystal) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss strength` |  | upward-facing moss strength baked into COLOR\_0 (0..1) |
| `-moss-color color` | `#4a6b3a` | moss tint color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `1` | base scale radius in meters (> 0) |
| `-roughness strength` | `0.35` | surface displacement and angularity strength (0..1) |
| `-scale-y ratio` | `0.75` | vertical aspect ratio (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `boulder` | rock style: boulder, cliff, crystal, stalagmite, or lowpoly |

## kiln meshfence

Generate modular picket, wrought-iron, ranch-rail, stone-wall, and roadblock barrier GLBs.

```sh
kiln meshfence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#9e7b56` | panel or body material color in #RRGGBB hex |
| `-height height` | `1.2` | fence height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3` | segment length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pickets int` | `10` | pickets or bars per bay for picket/iron styles (2..64) |
| `-post-color color` | `#5c4632` | post or trim material color in #RRGGBB hex |
| `-segments bays` | `1` | number of repeated fence bays (1..32) |
| `-style style` | `picket` | fence style: picket, iron, rail, stone, or barrier |

## kiln meshtree

Generate stylized procedural game tree GLBs (pine, oak, palm, birch, deadwood).

```sh
kiln meshtree [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bark-color color` |  | optional bark color override in #RRGGBB hex |
| `-crown-radius radius` | `1.6` | foliage crown radius in meters (> 0) |
| `-height height` | `5` | total tree height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leaf-color color` |  | optional foliage color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-species species` | `pine` | tree species: pine, oak, palm, birch, or deadwood |
| `-trunk-radius radius` | `0.22` | base trunk radius in meters (> 0) |
| `-wind-colors` | `true` | write COLOR\_0 wind-sway weights (R=height, G=radial flutter) |

## kiln meshpillar

Generate modular architectural column and pillar GLBs (doric, square, octagon, broken, scifi).

```sh
kiln meshpillar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#c8c0b4` | shaft material color in #RRGGBB hex |
| `-flutes flutes` | `12` | sinusoidal shaft flutes for doric/broken styles (0..32) |
| `-height height` | `4` | total pillar height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.35` | shaft base radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for broken pillar fracture |
| `-sides segments` | `24` | radial segments for circular/fluted shafts (4..64) |
| `-style style` | `doric` | pillar style: doric, square, octagon, broken, or scifi |
| `-taper ratio` | `0.88` | top-to-bottom shaft radius ratio (0.2..1.5\] |
| `-trim-color color` | `#8e867c` | base, capital, and trim color in #RRGGBB hex |

## kiln meshwindow

Generate modular casement, arched, shuttered, industrial, and porthole window GLBs.

```sh
kiln meshwindow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.2` | frame depth in meters (> 0) |
| `-frame-color color` | `#5a4432` | frame material color in #RRGGBB hex |
| `-glass` | `true` | include translucent glass submesh |
| `-glass-color color` | `#99cce6` | glass material color in #RRGGBB hex |
| `-height height` | `1.2` | window height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-panes-x panes` | `2` | horizontal mullion panes (1..8) |
| `-panes-y panes` | `2` | vertical mullion panes (1..8) |
| `-style style` | `casement` | window style: casement, arched, shuttered, industrial, or porthole |
| `-width width` | `1.4` | window width in meters (> 0) |

## kiln meshcrate

Generate procedural storage and loot prop GLBs (crate, barrel, chest, pallet, scifi).

```sh
kiln meshcrate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | optional primary body color override in #RRGGBB hex |
| `-depth depth` | `1` | prop depth in meters (> 0) |
| `-height height` | `1` | prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-style style` | `crate` | prop style: crate, barrel, chest, pallet, or scifi |
| `-trim-color color` |  | optional trim or metal band color override in #RRGGBB hex |
| `-width width` | `1` | prop width in meters (> 0) |

## kiln meshroad

Sweep 3D roads, paths, racetracks, and bridge decks along splines with curbs and lane UVs.

```sh
kiln meshroad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-camber camber` |  | center road crown camber height in meters (0..0.5) |
| `-closed` |  | close spline into a loop (loop preset defaults to true) |
| `-color color` | `#3c3f44` | road surface base color in #RRGGBB hex |
| `-curb-color color` | `#9a9690` | curb base color in #RRGGBB hex |
| `-curbs` | `true` | add raised left and right sidewalk curbs in a separate curb material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-points x,y,z` |  | semicolon-separated x,y,z control points (overrides -preset) |
| `-preset preset` | `straight` | built-in path preset: straight, s-curve, turn90, loop, or bridge |
| `-steps steps` | `12` | spline subdivision steps per control segment (1..64) |
| `-thickness thickness` | `0.15` | road slab thickness below top surface in meters (> 0) |
| `-uv-tile-v repeats` | `0.25` | UV V repeats per meter along arc length (> 0) |
| `-width width` | `6` | roadbed lane width in meters (> 0) |

## kiln meshdoor

Generate modular game doorways and interactive doors (panel, dungeon, double, scifi, gate).

```sh
kiln meshdoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#7a5236` | door leaf color in #RRGGBB hex |
| `-depth depth` | `0.2` | doorframe depth in meters (> 0) |
| `-frame` | `true` | include outer doorframe casing (false exports only the door leaf) |
| `-frame-color color` | `#4a3525` | doorframe color in #RRGGBB hex |
| `-hardware-color color` | `#c8a858` | hardware/status strip color in #RRGGBB hex |
| `-height height` | `2.2` | doorway height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | hinge swing or slide angle in degrees (-120..120) |
| `-style style` | `panel` | door style: panel, dungeon, double, scifi, or gate |
| `-width width` | `1.2` | doorway width in meters (> 0) |

## kiln meshlamp

Generate grounded game lighting prop GLBs with emissive glow materials.

```sh
kiln meshlamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#2a2e34` | body material base color in #RRGGBB hex |
| `-glow-color color` |  | emissive glow color in #RRGGBB hex (default depends on style) |
| `-glow-strength factor` | `2.5` | emissive intensity factor (>= 0) |
| `-height height` |  | prop height in meters (0 uses style default: 3.5 streetlamp/scifi, 1.0 bollard, 0.6 torch, 0.4 lantern) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-style style` | `streetlamp` | lighting prop style: streetlamp, torch, lantern, bollard, or scifi |

## kiln meshsword

Generate grip-centered RPG melee weapon GLBs (broadsword, katana, greatsword, dagger, scifi).

```sh
kiln meshsword [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-color color` |  | blade color in #RRGGBB hex (default #d0d6dc, or #33ddff for scifi) |
| `-blade-width width` |  | blade width in meters (0 uses style default) |
| `-grip-color color` | `#4a2e1e` | grip color in #RRGGBB hex |
| `-guard-color color` | `#c4a24c` | guard and pommel color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall length in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-style style` | `broadsword` | weapon style: broadsword, katana, greatsword, dagger, or scifi |

## kiln meshsign

Generate grounded game signage props (waypost, tavern, noticeboard, roadsign, billboard) with \[0, 1\] panel UVs.

```sh
kiln meshsign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boards boards` | `3` | number of directional arrow boards for waypost style (1..6) |
| `-height height` |  | total sign height in meters (0 uses style default: 2.4 waypost/tavern/roadsign, 2.2 noticeboard, 4.5 billboard) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-panel-color color` | `#c4a47c` | sign panel base color in #RRGGBB hex |
| `-post-color color` | `#5a422e` | post/frame base color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for board angle and roadsign shape variation |
| `-style style` | `waypost` | sign style: waypost, tavern, noticeboard, roadsign, or billboard |

## kiln meshshield

Generate centered procedural RPG shield GLBs (heater, round, kite, tower, scifi).

```sh
kiln meshshield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curvature depth` | `0.12` | horizontal cylindrical bow depth along +Z in \[0, 0.5\] |
| `-face-color color` | `#2b4a78` | shield face base color as sRGB #RRGGBB |
| `-grip-color color` | `#4a301e` | rear grip handle color as sRGB #RRGGBB |
| `-height height` |  | shield height in meters (0 uses style default; heater/kite 0.8, round 0.7, tower 1.2, scifi 0.9) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rim-color color` | `#b8bec6` | shield metallic rim color as sRGB #RRGGBB |
| `-style style` | `heater` | shield style: heater, round, kite, tower, or scifi |
| `-thickness thickness` | `0.04` | shield body thickness in meters (> 0) |
| `-width width` |  | shield width in meters (0 uses style default; heater/kite 0.6, round 0.7, tower 0.65, scifi 0.75) |

## kiln meshflag

Generate fluttering flags, hanging banners, pennants, tapestries, and guild standards.

```sh
kiln meshflag [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cloth-color color` | `#b82a2a` | cloth material color in #RRGGBB hex |
| `-flag-height height` |  | cloth height in meters (0 uses style default: 0.9 flagpole/pennant, 1.8 banner/tapestry/stand) |
| `-flag-width width` |  | cloth width in meters (0 uses style default: 1.4 flagpole/pennant, 0.8 banner/tapestry/stand) |
| `-height height` | `3.5` | total pole or prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pole-color color` | `#7a7e84` | pole/hardware material color in #RRGGBB hex |
| `-style style` | `flagpole` | flag style: flagpole, banner, pennant, tapestry, or stand |
| `-wave amplitude` | `0.12` | sinusoidal cloth ripple amplitude (0..1) |
| `-wind-colors` | `true` | write COLOR\_0 cloth flutter weights (0 at pinned edge to 1 at free edge) |

## kiln meshfootbridge

Generate modular game footbridges and catwalks (wood, stone, rope, catwalk, japanese).

```sh
kiln meshfootbridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arch-height height` | `0.6` | mid-span arch rise or rope sag height in meters (0..3) |
| `-deck-color color` |  | optional deck material color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6` | bridge span length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` |  | optional railing material color in #RRGGBB hex |
| `-railings` | `true` | include side railings or parapet walls |
| `-style style` | `wood` | bridge style: wood, stone, rope, catwalk, or japanese |
| `-width width` | `2` | walkable deck width along Z in meters (> 0) |

## kiln mesharch

Generate freestanding Roman, Gothic, Torii, ruin, and sci-fi archway GLBs.

```sh
kiln mesharch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | optional body color override in #RRGGBB hex |
| `-depth depth` | `0.8` | front-to-back archway depth in meters (> 0) |
| `-height height` | `4` | total archway height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed (used by ruin style) |
| `-segments segments` | `12` | curve segments along the arch ring (4..48) |
| `-span span` | `3` | clear inner opening span between piers in meters (> 0) |
| `-style style` | `roman` | archway style: roman, gothic, torii, ruin, or scifi |
| `-trim-color color` |  | optional trim/keystone/glow color override in #RRGGBB hex |

## kiln meshtent

Generate procedural camp tents, tournament pavilions, yurts, market stalls, and survival tarp shelters.

```sh
kiln meshtent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.2` | footprint depth along Z in metres (> 0) |
| `-fabric-color #RRGGBB` | `#d8ccb8` | canvas cloth #RRGGBB hex color |
| `-height metres` | `2.1` | peak height along +Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open-front` | `true` | leave front entry opening or folded-back flaps |
| `-out .glb` |  | output .glb or \`.json\` scene \`file\` (required) |
| `-ropes` | `true` | generate angled guy-ropes and ground stakes |
| `-sag 0..0.4` | `0.12` | catenary fabric sag between poles and ridges in 0..0.4 |
| `-seed seed` | `1` | deterministic RNG seed for organic cloth ripple and stake variation |
| `-segments count` | `12` | cloth panel tessellation count (2..64) |
| `-stripe-color #RRGGBB` | `#8c2f27` | accent stripe and trim #RRGGBB hex color |
| `-style style` | `aframe` | shelter style: aframe, pavilion, yurt, stall, tarp |
| `-width metres` | `2.6` | footprint width along X in metres (> 0) |
| `-wood-color #RRGGBB` | `#6e4b30` | wooden poles and frame #RRGGBB hex color |

## kiln meshbench

Generate procedural park, tavern, stone, picnic, and modern bench GLBs.

```sh
kiln meshbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armrests` | `true` | include armrests or carved side volutes (defaults to true for park, false for other styles unless set) |
| `-backrest` | `true` | include backrest (defaults to true for park, false for other styles unless set) |
| `-frame-color color` |  | frame/pedestal base color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.8` | overall bench length in meters (0.6..6.0) |
| `-o file` |  | output GLB file (required) |
| `-seat-height height` | `0.45` | seat height in meters (0.25..0.85) |
| `-seed seed` | `1` | deterministic PRNG seed for organic plank and stone variation |
| `-slats slats` | `4` | number of wooden slats on seat and backrest (1..12) |
| `-style style` | `park` | bench style: park, tavern, stone, picnic, or modern |
| `-wood-color color` |  | seat/plank base color in #RRGGBB hex (empty uses style default) |

## kiln meshbarrel

Generate procedural wooden barrels, oil drums, explosive barrels, kegs, and sci-fi canisters.

```sh
kiln meshbarrel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body material base color in #RRGGBB hex (empty uses style default) |
| `-bulge bulge` | `-1` | belly bulge factor 0..0.4 (-1 uses style default: 0.15 for wooden/keg, 0.0 for oildrum/explosive/scifi) |
| `-height height` | `0.9` | overall barrel height in meters (> 0) |
| `-hoop-color color` |  | hoop/rim material base color in #RRGGBB hex (empty uses style default) |
| `-hoops hoops` | `4` | number of metal hoops or ribs (0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-top` |  | remove top lid and carve a hollow interior cavity |
| `-radius radius` | `0.3` | base radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for stave/dent variation |
| `-segments segments` | `20` | radial segments (6..128) |
| `-style style` | `wooden` | barrel style: wooden, oildrum, explosive, keg, or scifi |

## kiln meshwell

Generate procedural RPG wishing well, stone cistern, oriental basin, desert well, and ruined wellhead GLBs.

```sh
kiln meshwell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bucket` | `true` | include crank/pulley, hanging rope, and suspended bucket or clay jar |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.75` | outer wellhead radius in meters (0.25..5.0) |
| `-roof` | `true` | include overhead roof/canopy (default true for village/oriental, false for stone/desert/ruined) |
| `-roof-color color` |  | roof/shingle base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone jitter and ruin breakage |
| `-segments segments` | `16` | radial segments for circular wellhead (6..64) |
| `-stone-color color` |  | masonry base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `village` | well style: village, stone, oriental, desert, or ruined |
| `-wall-height height` | `0.85` | stone wellhead height in meters (0.25..4.0) |
| `-wood-color color` |  | timber base color in #RRGGBB hex (empty uses style default) |

## kiln meshchest

Generate procedural hinged treasure, pirate, coffer, footlocker, and sci-fi chest GLBs.

```sh
kiln meshchest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | override body wood/hull color in #RRGGBB hex |
| `-depth depth` | `0.55` | overall chest depth in meters (0.05..50) |
| `-height height` | `0.6` | overall closed chest height in meters (0.05..50) |
| `-hollow` | `true` | build hollow interior cavity inside the base and lid |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-color color` |  | override lock/clasp or emissive accent color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | hinged lid opening angle in degrees (0..120) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `treasure` | chest style: treasure, pirate, coffer, footlocker, or scifi |
| `-trim-color color` |  | override metal straps/trim color in #RRGGBB hex |
| `-width width` | `0.9` | overall chest width in meters (0.05..50) |

## kiln meshcampfire

Generate procedural survival/RPG campfire, cookfire, brazier, bonfire, or stone firepit GLB props.

```sh
kiln meshcampfire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ember-color #RRGGBB` | `#ff5511` | glowing ember sRGB #RRGGBB color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit glowing emissive coals and ember core (false for extinguished charcoal) |
| `-logs logs` | `6` | number of stacked firewood logs (0..32) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.65` | outer stone ring or fire bowl radius in metres (\[0.15, 5.0\]) |
| `-seed seed` | `1` | deterministic RNG seed for organic stone and log placement |
| `-stone-color #RRGGBB` | `#7a756c` | stone material sRGB #RRGGBB color |
| `-stones stones` | `12` | number of perimeter stones for stone-ring and ashlar styles (3..64) |
| `-style style` | `campfire` | campfire style: campfire, cookfire, brazier, bonfire, or firepit |
| `-wood-color #RRGGBB` | `#6e472b` | wood material sRGB #RRGGBB color |

## kiln meshcart

Generate procedural handcart, covered wagon, minecart, wheelbarrow, and flatbed GLBs.

```sh
kiln meshcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | add arched canvas tarp canopy over wagon hoops |
| `-canopy-color color` | `#d9cfb8` | canopy material base color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.8` | bed length in meters (> 0) |
| `-metal-color color` | `#3e434a` | metal material base color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-spokes spokes` | `8` | wheel spokes count for spoked-wheel styles (3..32) |
| `-style style` | `handcart` | cart style: handcart, wagon, minecart, wheelbarrow, or flatbed |
| `-wheel-radius radius` | `0.42` | wheel radius in meters (> 0) |
| `-width width` | `1` | bed width in meters (> 0) |
| `-wood-color color` | `#8b5a2b` | wood material base color in #RRGGBB hex |

## kiln meshfountain

Generate procedural architectural fountain GLB props (tiered, plaza, wall, zen, modern).

```sh
kiln meshfountain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#5e6a52` | bronze, trim or bamboo accent PBR base color as #RRGGBB |
| `-height metres` | `2.2` | total fountain height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `1.6` | outer basin radius in metres |
| `-seed seed` | `1` | deterministic RNG seed for subtle architectural variations |
| `-segments segments` | `20` | radial segments for lathed basins and bowls (6..128) |
| `-stone-color #RRGGBB` | `#9b968c` | stone or concrete PBR base color as #RRGGBB |
| `-style style` | `tiered` | fountain style: tiered, plaza, wall, zen, modern |
| `-tiers 1..4` | `2` | number of stacked water bowls for tiered/modern styles (1..4) |
| `-water` | `true` | include glossy translucent water pool and cascade stream submesh |
| `-water-color #RRGGBB` | `#2b7ca8` | water PBR base color as #RRGGBB |

## kiln meshtable

Generate procedural tavern, round pedestal, crafting workbench, banquet, and sci-fi holo-table GLB props.

```sh
kiln meshtable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional sRGB #RRGGBB override for hardware, cloth runner, or holo-display accents |
| `-backboard` |  | add a rear tool-pegboard backboard on workbench tables (defaults to true for workbench) |
| `-height height` | `0.78` | tabletop surface height along Y in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-color #RRGGBB` |  | optional sRGB #RRGGBB override for the legs and structural frame material |
| `-length length` | `1.6` | overall table length along X in metres |
| `-o file` |  | output GLB file (required, must end in .glb) |
| `-planks planks` | `4` | number of tabletop wood planks (1-16) for tavern, workbench, and banquet styles |
| `-runner` |  | add a draped cloth table runner on banquet tables (defaults to true for banquet) |
| `-seed seed` | `1` | deterministic RNG seed for subtle plank variation |
| `-shelf` |  | add a lower storage shelf between the legs (defaults to true for workbench) |
| `-style style` | `tavern` | table style: tavern, round, workbench, banquet, or scifi |
| `-top-color #RRGGBB` |  | optional sRGB #RRGGBB override for the tabletop material |
| `-width width` | `0.9` | overall table width along Z in metres |

## kiln meshanvil

Generate procedural RPG blacksmith anvils, stump forge blocks, dwarven runic anvils, and stake anvils.

```sh
kiln meshanvil [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-face-color #rrggbb` | `#b8bfc8` | polished hardened steel top face sRGB #rrggbb colour |
| `-hammer` |  | place a resting blacksmith cross-peen hammer on the anvil face |
| `-height metres` |  | total prop height in metres (0 uses 0.35 bare or 0.85 with stand/stump/stake) |
| `-iron-color #rrggbb` | `#34383e` | forged iron body sRGB #rrggbb colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `0.72` | overall horn-to-heel anvil length in metres (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for subtle organic variation |
| `-stand` |  | mount the anvil on a banded wooden tree-stump stand block |
| `-style style` | `london` | anvil style: london, continental, dwarven, stump, or stake |
| `-wood-color #rrggbb` | `#6b472a` | timber stump and hammer handle sRGB #rrggbb colour |

## kiln meshchair

Generate procedural tavern chairs, pub stools, royal thrones, armchairs, and sci-fi command seats.

```sh
kiln meshchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim/metal/emissive accent color in #RRGGBB hex (default: style preset) |
| `-armrests` |  | include armrests (default: false for tavern/stool, true for throne/armchair/scifi) |
| `-back-height height` | `0.95` | total chair height including backrest in meters (0.15..4) |
| `-cushion` |  | include upholstered cushion submesh (default: false for tavern/stool, true for throne/armchair/scifi) |
| `-cushion-color color` |  | upholstery cushion color in #RRGGBB hex (default: style preset) |
| `-depth depth` | `0.5` | seat footprint depth in meters (0.15..4) |
| `-frame-color color` |  | primary frame color in #RRGGBB hex (default: style preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seat-height height` | `0.46` | seat height above floor in meters (0.15..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variations |
| `-style style` | `tavern` | chair style: tavern, stool, throne, armchair, or scifi |
| `-width width` | `0.5` | seat footprint width in meters (0.15..4) |

## kiln meshcauldron

Generate procedural RPG alchemy cauldrons, witch pots, tripod kettles and ritual vessels as GLB.

```sh
kiln meshcauldron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional #RRGGBB sRGB override for the vessel body material |
| `-glow` | `true` | enable emissive glow on the liquid potion material |
| `-height metres` |  | vessel or tripod assembly height in metres (0 uses style default: 0.55 for witch, 1.45 for tripod) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-liquid` | `true` | generate interior liquid surface disc and bubbling spheres submesh |
| `-liquid-color #RRGGBB` |  | optional #RRGGBB sRGB override for the interior liquid material |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `0.36` | belly radius in metres |
| `-seed seed` | `1` | deterministic RNG seed for bubble placement |
| `-segments segments` | `20` | radial lathe segments (6..96) |
| `-style style` | `witch` | cauldron style: witch, tripod, alchemy, ritual, kettle |
| `-trim-color #RRGGBB` |  | optional #RRGGBB sRGB override for handles, rings, bands and tripod hardware |

## kiln meshbookshelf

Generate procedural RPG library, tavern, wizard, industrial, and modern bookshelf GLBs with book rows.

```sh
kiln meshbookshelf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-book-color1 color` | `#7a2222` | primary book cover color in #RRGGBB hex |
| `-book-color2 color` | `#1f4b6e` | secondary book cover color in #RRGGBB hex |
| `-depth depth` | `0.36` | overall bookcase depth in meters (0.15..4) |
| `-fill density` | `0.75` | book fill density across shelves (0..1; 0 for empty shelf) |
| `-height height` | `2` | overall bookcase height in meters (0.5..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for book layout, heights, tilts, and colors |
| `-shelves tiers` | `5` | number of horizontal shelf tiers (2..8) |
| `-style style` | `library` | bookshelf style: library, tavern, wizard, industrial, or modern |
| `-width width` | `1.2` | overall bookcase width in meters (0.3..12) |
| `-wood-color color` | `#6b4423` | frame material base color in #RRGGBB hex |

## kiln meshgrave

Generate procedural Gothic cemetery tombstones, Celtic crosses, obelisks, sarcophagi and burial mounds as GLB.

```sh
kiln meshgrave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height meters` | `1.2` | total monument height in meters |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mound` |  | add an earthy burial mound and stone border curb submesh |
| `-mound-color #RRGGBB` | `#4b4335` | burial mound sRGB #RRGGBB color |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for chipping and weathering |
| `-stone-color #RRGGBB` | `#7a7d78` | carved stone sRGB #RRGGBB color |
| `-style style` | `headstone` | monument style: headstone, cross, obelisk, sarcophagus, pointed |
| `-tilt degrees` |  | weathered lean angle in degrees (-25..25) |
| `-wear float` | `0.25` | deterministic corner chipping and weathering intensity (0..1) |
| `-width meters` | `0.65` | monument width in meters |

## kiln meshstatue

Generate procedural RPG monument statue, runic monolith, bust, temple idol or sword-in-stone GLB.

```sh
kiln meshstatue [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#c8a24a` | accent trim and rune sRGB #RRGGBB colour |
| `-glow` |  | add subtle emissive glow on runes, eyes or gems |
| `-height metres` | `2.4` | total monument height including plinth in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-plinth` | `true` | include stepped base pedestal under the sculpture |
| `-plinth-color #RRGGBB` | `#5a5d60` | plinth pedestal sRGB #RRGGBB colour |
| `-seed seed` | `1` | deterministic weathering seed |
| `-statue-color #RRGGBB` | `#8a8d8f` | statue body sRGB #RRGGBB colour |
| `-style style` | `knight` | monument style: knight, monolith, bust, idol, swordstone |
| `-wear [0, 1]` | `0.15` | deterministic weathered stone chipping in \[0, 1\] |

## kiln meshcrystal

Generate procedural cave crystal clusters, mana spires, geodes, ore nodes and floating arcane shards.

```sh
kiln meshcrystal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base` | `true` | generate faceted bedrock or boulder base submesh |
| `-base-color #RRGGBB` | `#3b3e47` | rock base #RRGGBB sRGB hex color |
| `-crystal-color #RRGGBB` | `#4fd4ff` | crystal #RRGGBB sRGB hex color |
| `-glow` | `true` | add emissive glow to the crystal material |
| `-height metres` | `1.4` | overall height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for shard angles, heights and rock facets |
| `-shards prisms` | `7` | number of crystal prisms or ore nuggets (1..24) |
| `-sides sides` | `6` | prism cross-section sides (4..8) |
| `-style style` | `cluster` | crystal style: cluster, spire, geode, ore or floating |

## kiln meshladder

Generate procedural wooden, steel, caged, rope, and step ladder GLBs.

```sh
kiln meshladder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brackets` | `true` | add wall standoff mounting brackets on steel and caged ladders |
| `-height height` | `3` | overall vertical ladder height in meters (0.6..30.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lean degrees` |  | lean angle in degrees for wood and steel ladders (0..25) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` |  | rail material base color in #RRGGBB hex (empty uses style default) |
| `-rung-color color` |  | rung material base color in #RRGGBB hex (empty uses style default) |
| `-rungs rungs` |  | number of rungs (0 auto-calculates at ~0.3m spacing; 2..100) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation on wood and rope ladders |
| `-style style` | `wood` | ladder style: wood, steel, caged, rope, or step |
| `-width width` | `0.5` | ladder width between rail centers in meters (0.25..2.0) |

## kiln meshportal

Generate procedural stargate, arcane, obsidian, sci-fi, and telepad portal GLBs.

```sh
kiln meshportal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent trim and rune color in #RRGGBB hex (empty uses style default) |
| `-active` | `true` | generate glowing double-sided portal energy vortex submesh |
| `-chevrons count` | `7` | radial chevron or rune block count (4..12) |
| `-frame-color color` |  | frame material color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `1.5` | portal opening radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone variation |
| `-steps` | `true` | add stepped entrance dais or ramp at the base |
| `-style style` | `stargate` | portal style: stargate, arcane, obsidian, scifi, or telepad |
| `-vortex-color color` |  | vortex energy color in #RRGGBB hex (empty uses style default) |

## kiln meshpottery

Generate a procedural RPG clay pot, Greek amphora, dungeon urn, ceramic vase, or terracotta planter GLB mesh.

```sh
kiln meshpottery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#B85D3B` | main clay/ceramic body PBR hex color (#RRGGBB) |
| `-handles` | `true` | add curved twin side loop handles (defaults to true for amphora and urn, false for others) |
| `-height meters` | `0.65` | overall vessel body height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid` |  | add a fitted domed knobbed lid atop the vessel rim |
| `-o file` |  | output GLB file (required) |
| `-radius meters` | `0.24` | maximum belly radius in meters (> 0) |
| `-seed seed` |  | deterministic seed for subtle handmade ceramic profile variation (0 for canonical) |
| `-segments N` | `24` | radial lathe segments N (6..128) |
| `-style style` | `amphora` | vessel silhouette style: amphora, urn, pot, vase, planter |
| `-trim-color color` | `#D4A373` | decorative collar/glaze band PBR hex color (#RRGGBB) |

## kiln meshbarricade

Generate tactical cover and defensive barricade GLBs (sandbag, jersey, spikes, sawhorse, scifi).

```sh
kiln meshbarricade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent material color in #RRGGBB hex (empty uses style default) |
| `-body-color color` |  | primary material color in #RRGGBB hex (empty uses style default) |
| `-curve angle` |  | arc curvature angle in degrees (0..90) |
| `-height height` | `1.1` | cover height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.4` | barricade length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic bag/stake jitter |
| `-style style` | `sandbag` | barricade style: sandbag, jersey, spikes, sawhorse, or scifi |

## kiln meshbed

Generate procedural RPG inn, canopy, bunk, bedroll, and sci-fi berth bed GLBs.

```sh
kiln meshbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blanket` | `true` | add draped folded blanket layer over the lower mattress |
| `-blanket-color color` | `#7c2d2d` | blanket material color in #RRGGBB hex |
| `-frame-color color` | `#6b4423` | frame material color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2` | bed length in meters (0.6..8.0) |
| `-o file` |  | output GLB file (required) |
| `-pillows pillows` | `1` | number of pillows (0..2) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cushion variation |
| `-sheet-color color` | `#e8e2d5` | sheet and pillow material color in #RRGGBB hex |
| `-style style` | `inn` | bed style: inn, canopy, bunk, bedroll, or scifi |
| `-width width` | `1.1` | bed width in meters (0.4..8.0) |

## kiln meshgear

Generate procedural spur, spoked, helical, bevel, and sprocket mechanical gear GLBs.

```sh
kiln meshgear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bore ratio` | `0.2` | central axle bore ratio of pitch radius (0.05..0.5) |
| `-gear-color color` | `#b8924a` | gear body PBR base color in #RRGGBB hex |
| `-hub-color color` | `#464c56` | axle hub PBR base color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.5` | pitch radius in meters (> 0) |
| `-skew angle` | `20` | helical tooth twist angle in degrees for helical style (-45..45) |
| `-spokes spokes` | `5` | number of radial spokes for spoked and sprocket styles (3..8) |
| `-style style` | `spur` | gear style: spur, spoked, helical, bevel, or sprocket |
| `-teeth teeth` | `16` | number of gear teeth (6..64) |
| `-thickness thickness` | `0.14` | face width thickness in meters (> 0) |

## kiln meshchain

Generate procedural interlocking hanging, catenary, anchor, shackle, and coiled iron chain GLBs.

```sh
kiln meshchain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain-color color` | `#4a4e54` | forged iron chain color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2` | total chain length or catenary span in meters (> 0) |
| `-link-size length` | `0.14` | single link outer length in meters (> 0) |
| `-mount-color color` | `#2c2f35` | contrasting mount plate, stud, and cuff color in #RRGGBB hex |
| `-mounts` | `true` | add end anchor rings, wall mounting plates, or anchor shackles |
| `-o file` |  | output GLB file (required) |
| `-sag droop` | `0.45` | catenary vertical droop in meters for catenary style (>= 0) |
| `-seed seed` | `1` | deterministic PRNG seed for natural link twist jitter |
| `-style style` | `hanging` | chain style: hanging, catenary, anchor, shackle, or coiled |
| `-thickness radius` | `0.018` | wire/bar cross-section radius in meters (> 0) |

## kiln meshaltar

Generate procedural RPG temple altars, enchanting pedestals, gothic shrines and runic slabs.

```sh
kiln meshaltar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#D4AF37` | trim metal and emissive glow hex color (#RRGGBB) |
| `-candles` | `true` | add wax pillar candles with flame tips at the altar corners |
| `-cloth-color color` | `#7A1F2B` | altar cloth or offering wood hex color (#RRGGBB) |
| `-depth metres` | `0.9` | overall altar depth in metres |
| `-glow` | `true` | enable emissive glow on runes, flames and arcane focus |
| `-height metres` | `1.05` | overall altar height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for stone and candle variation |
| `-steps` | `true` | add a stepped stone dais base underneath the altar |
| `-stone-color color` | `#8A867E` | primary carved stone hex color (#RRGGBB) |
| `-style style` | `temple` | altar preset style: temple, runic, enchant, shrine, gothic |
| `-width metres` | `1.8` | overall altar width in metres |

## kiln meshbeacon

Generate procedural sci-fi, radio, buoy, pylon, and signal-fire beacon GLBs.

```sh
kiln meshbeacon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | illuminate the emissive beacon core, lantern, or signal fire |
| `-beam` |  | add a translucent emissive vertical sky-marker light pillar above the beacon |
| `-body-color color` |  | primary hull/structure color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | emissive beacon/beam color in #RRGGBB hex (empty uses style default) |
| `-height height` | `3.2` | overall beacon height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.75` | base footprint radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `scifi` | beacon style: scifi, radio, buoy, pylon, or signal |
| `-trim-color color` |  | secondary frame/trim color in #RRGGBB hex (empty uses style default) |

## kiln meshdock

Generate a modular waterfront wooden pier, fishing jetty, T-dock, floating pontoon, or stone harbor quay GLB.

```sh
kiln meshdock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#C2A678` | base sRGB #RRGGBB colour for ropes, bollards, rings, or bumpers |
| `-bollards` | `true` | add mooring bollards, cleats, or iron rings along deck edges |
| `-deck-height metres` | `1.4` | deck surface elevation above Y=0 in metres in \[0.4, 12.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `6` | dock span along Z in metres in \[1.0, 80.0\] |
| `-o file` |  | output GLB file (required) |
| `-piling-color #RRGGBB` | `#4E3D2E` | base sRGB #RRGGBB colour for pilings, framing, floats, or fenders |
| `-ropes` | `true` | add catenary guard ropes between posts or coiled mooring rope accents |
| `-seed seed` | `1` | deterministic seed for organic plank and piling variation |
| `-style style` | `pier` | dock style: pier, jetty, tdock, pontoon, or quay |
| `-width metres` | `2.4` | deck width along X in metres in \[0.8, 30.0\] |
| `-wood-color #RRGGBB` | `#8B6B4A` | base sRGB #RRGGBB colour for deck planks or quay masonry |

## kiln meshboat

Generate a procedural wooden rowboat, canoe, Viking longboat, survival raft, or fishing skiff GLB.

```sh
kiln meshboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam metres` | `1.35` | maximum hull width along X in metres (> 0) |
| `-hull-color #RRGGBB` | `#7A4E2D` | sRGB #RRGGBB hull timber colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `3.6` | overall boat length along Z in metres (> 0) |
| `-o file` |  | output GLB file (required) |
| `-oars` | `true` | add a pair of resting wooden oars or paddles |
| `-sail` |  | add mast, yardarm, and curved double-sided billowing sail (defaults true for longboat) |
| `-sail-color #RRGGBB` | `#E8DFC8` | sRGB #RRGGBB sail cloth and rope lashing colour |
| `-seed seed` | `1` | deterministic seed for organic plank and log variation |
| `-style string` | `rowboat` | watercraft style: rowboat, canoe, longboat, raft, or skiff |
| `-trim-color #RRGGBB` | `#4A2E1B` | sRGB #RRGGBB gunwale, rib, and trim colour |

## kiln meshtower

Generate a procedural castle, watchtower, wizard spire, lighthouse, or sci-fi guard tower GLB.

```sh
kiln meshtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional trim/accent sRGB #RRGGBB material colour override |
| `-height metres` | `8` | total tower height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merlons int` | `10` | number of battlement merlons around the castle parapet in \[6, 24\] |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `2` | base tower radius in metres (> 0) |
| `-roof` | `true` | add conical/pitched/domed roof cap; false leaves open battlement or lookout deck |
| `-roof-color #RRGGBB` |  | optional roof sRGB #RRGGBB material colour override |
| `-seed seed` | `1` | deterministic seed for organic architectural variation |
| `-style style` | `castle` | tower style: castle, watchtower, wizard, lighthouse, or scifi |
| `-wall-color #RRGGBB` |  | optional wall sRGB #RRGGBB material colour override |

## kiln meshwindmill

Generate a procedural multi-material windmill or wind turbine GLB (dutch, stone, farm, mediterranean, turbine).

```sh
kiln meshwindmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `15` | initial rotor rotation angle in degrees |
| `-blade-length metres` | `4.2` | sail or blade radius from hub in metres (> 0, \< height) |
| `-blades int` |  | number of sails or blades (0 = style default: 4 dutch/stone/mediterranean, 12 farm, 3 turbine) |
| `-height metres` | `8` | tower height to rotor hub in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color #RRGGBB` |  | optional cap/timber/nacelle sRGB #RRGGBB colour override |
| `-sail-color #RRGGBB` |  | optional sail cloth/blade sRGB #RRGGBB colour override |
| `-seed seed` |  | deterministic variation seed (0 = canonical) |
| `-style style` | `dutch` | windmill style: dutch, stone, farm, mediterranean, or turbine |
| `-wall-color #RRGGBB` |  | optional tower wall/steel sRGB #RRGGBB colour override |

## kiln meshlantern

Generate a procedural handheld, paper, stone, hurricane, or wall-mounted lantern GLB with emissive core.

```sh
kiln meshlantern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color #RRGGBB` |  | optional sRGB #RRGGBB override for the frame material |
| `-glow-color #RRGGBB` |  | optional sRGB #RRGGBB override for the glowing glass/paper core material |
| `-handle` | `true` | include top carrying bail ring, hanging chain hook, or roof finial ring |
| `-height metres` |  | overall lantern height in metres (0 uses style default: 0.42m, or 1.4m for stone) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the emissive glass/paper core material |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style string` | `medieval` | lantern style: medieval, paper, stone, hurricane, or wall |

## kiln meshballista

Generate a procedural medieval siege ballista, Roman scorpion, rampart turret, harpoon launcher, or elven repeating ballista GLB.

```sh
kiln meshballista [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elevation angle` | `10` | aim pitch angle in degrees (in \[-15, 45\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.2` | firing rail length in metres (in \[0.4, 20\]) |
| `-loaded` | `true` | draw the bowstring back and place a bolt or harpoon on the rail |
| `-metal-color #RRGGBB` | `#4a4f55` | sRGB #RRGGBB colour for iron/brass fittings and bolt heads |
| `-o file` |  | output GLB file (required) |
| `-rope-color #RRGGBB` | `#b89c6f` | sRGB #RRGGBB colour for torsion skeins, bowstring, and rope coils |
| `-seed seed` | `1` | deterministic variation seed |
| `-span wingspan` | `2` | bow-arm tip-to-tip wingspan in metres (in \[0.4, 20\]) |
| `-style style` | `siege` | ballista style: siege, scorpion, rampart, harpoon, or elven |
| `-wood-color #RRGGBB` | `#6b4423` | sRGB #RRGGBB colour for timber frame components |

## kiln meshcannon

Generate a procedural naval cannon, field artillery, siege mortar, fortress casemate gun, or sci-fi plasma turret GLB.

```sh
kiln meshcannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional accent/iron/coil sRGB #RRGGBB material colour override |
| `-ammo` |  | add a stacked pyramid of iron cannonballs (or plasma cells) beside the carriage |
| `-barrel-color #RRGGBB` |  | optional barrel sRGB #RRGGBB material colour override |
| `-carriage-color #RRGGBB` |  | optional carriage sRGB #RRGGBB material colour override |
| `-elevation degrees` | `10` | barrel pitch elevation degrees in \[-10, 60\] (mortar defaults to 45 when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.8` | barrel length in metres in \[0.25, 20\] |
| `-o file` |  | output GLB file (required) |
| `-seed seed` |  | deterministic variation seed |
| `-style style` | `naval` | artillery style: naval, field, mortar, fortress, or scifi |

## kiln meshcatapult

Generate a procedural medieval siege engine GLB (mangonel, trebuchet, onager, ram, or warwagon).

```sh
kiln meshcatapult [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle degrees` | `25` | throwing arm or ram pose degrees \[0, 90\] |
| `-height height` | `2.4` | overall frame height in metres \[0.5, 50\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3.4` | overall chassis length in metres \[0.5, 50\] |
| `-loaded` | `true` | place a faceted stone boulder projectile in the cup/sling (or ballast on ram) |
| `-metal-color #RRGGBB` | `#3f4348` | sRGB #RRGGBB forged iron colour |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic RNG seed for boulder faceting and timber variation |
| `-stone-color #RRGGBB` | `#85827c` | sRGB #RRGGBB stone boulder colour |
| `-style style` | `mangonel` | siege engine style: mangonel, trebuchet, onager, ram, or warwagon |
| `-wood-color #RRGGBB` | `#6b472a` | sRGB #RRGGBB timber colour |

## kiln meshaxe

Generate a grip-centered procedural 3D axe, greataxe, hatchet, halberd, or sci-fi plasma axe GLB.

```sh
kiln meshaxe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-color #RRGGBB` |  | optional #RRGGBB blade steel or sci-fi emissive energy colour |
| `-grip-color #RRGGBB` |  | optional #RRGGBB leather/tactical grip colour |
| `-haft-color #RRGGBB` |  | optional #RRGGBB shaft/haft colour |
| `-head-size scale` | `1` | blade head scale multiplier in \[0.5, 2.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | total weapon length in metres (0 = style default: 0.95m battleaxe/scifi, 1.55m greataxe, 2.10m halberd, 0.45m hatchet) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` |  | deterministic variation seed |
| `-style style` | `battleaxe` | axe style: battleaxe, greataxe, hatchet, halberd, or scifi |

## kiln meshbow

Generate a procedural recurve, longbow, compound, crossbow, or sci-fi energy bow GLB with draw pose and optional arrow.

```sh
kiln meshbow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrow` |  | nock a feathered arrow or crossbow bolt onto the bowstring at the current -draw pose |
| `-draw factor` |  | draw pull factor in \[0, 1\] (0 = braced, 1 = full V-draw) |
| `-grip-color #RRGGBB` |  | override sRGB #RRGGBB grip/stock material colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | bow tip-to-tip height in metres, or stock length for crossbow (0 uses style default: 1.45m, 0.85m for crossbow) |
| `-limb-color #RRGGBB` |  | override sRGB #RRGGBB limb material colour |
| `-o file` |  | output GLB file (required) |
| `-seed seed` |  | deterministic variation seed |
| `-string-color #RRGGBB` |  | override sRGB #RRGGBB bowstring/plasma material colour |
| `-style style` | `recurve` | bow style: recurve, longbow, compound, crossbow, or scifi |

## kiln meshstaff

Generate a procedural RPG caster staff or scepter GLB with grip-centered origin and emissive crystal focus.

```sh
kiln meshstaff [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-gem-color #RRGGBB` |  | optional sRGB #RRGGBB override for the crystal/orb focus |
| `-glow` | `true` | illuminate the crystal/orb focus material with emissive output |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | total staff length in metres (0 uses style default: 1.75m, or 0.65m for scepter) |
| `-metal-color #RRGGBB` |  | optional sRGB #RRGGBB override for metallic hardware and prongs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic seed for organic gnarl and crystal facet variation |
| `-shaft-color #RRGGBB` |  | optional sRGB #RRGGBB override for the shaft material |
| `-style string` | `arcane` | staff archetype: arcane, druid, cleric, crescent, or scepter |

## kiln meshhelm

Generate procedural RPG, historical, and sci-fi helmets (greathelm, viking, spartan, kabuto, scifi) centered for head-bone sockets.

```sh
kiln meshhelm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#b82e2e` | plume, horn, crest, or visor accent sRGB #RRGGBB base color |
| `-crest` | `true` | add style crest attachment (crown ridge, viking horns, spartan plume, kabuto kuwagata, or scifi fin/antenna) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.13` | skull/bowl outer radius in metres in \[0.03, 2.0\] |
| `-seed seed` |  | deterministic variation seed |
| `-shell-color #RRGGBB` | `#8c929c` | primary armor shell sRGB #RRGGBB base color |
| `-style style` | `greathelm` | helmet style: greathelm, viking, spartan, kabuto, or scifi |
| `-trim-color #RRGGBB` | `#c9a24b` | reinforcing bands and metallic trim sRGB #RRGGBB base color |

## kiln meshpotion

Generate procedural RPG potion flasks and alchemy bottles (round, conical, vial, square, elixir) with translucent glass, glowing inner liquid, and cork stoppers.

```sh
kiln meshpotion [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cork` | `true` | include tapered cork or crystal stopper in the bottle neck |
| `-cork-color #RRGGBB` | `#a67b4b` | cork stopper sRGB #RRGGBB color |
| `-fill fill` | `0.72` | inner potion liquid fill level in \[0, 1\] (0 produces an empty bottle) |
| `-glass-color #RRGGBB` | `#d8eef8` | outer glass shell sRGB #RRGGBB tint color |
| `-glow` | `true` | enable emissive glow on the inner potion liquid material |
| `-height height` | `0.24` | total bottle height including stopper in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-liquid-color #RRGGBB` | `#e6283c` | inner potion liquid sRGB #RRGGBB color |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for subtle glass and bubble variation |
| `-style style` | `round` | potion bottle style: round, conical, vial, square, or elixir |

## kiln meshtorch

Generate procedural dungeon wall sconce, handheld wood, iron cage brazier, tiki, and arcane crystal torches with optional emissive flame and wall bracket.

```sh
kiln meshtorch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bracket` | `true` | add wrought-iron wall mounting plate and ring holder (defaults true for sconce and cage, false for others unless set) |
| `-flame-color #RRGGBB` | `#ff7b1c` | emissive flame/crystal sRGB #RRGGBB base color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | torch shaft length in metres (0 uses style default: 0.65m, or 1.5m for tiki) |
| `-lit` | `true` | generate sculpted emissive flame or glowing crystal submesh |
| `-metal-color #RRGGBB` | `#3b3e42` | iron/metal fittings sRGB #RRGGBB base color |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic seed for organic flame and wood variation |
| `-style style` | `sconce` | torch style: sconce, handheld, cage, tiki, or arcane |
| `-wood-color #RRGGBB` | `#5c3a21` | wood shaft sRGB #RRGGBB base color |

## kiln meshcontainer

Generate procedural ISO shipping containers, walkthrough open-door cargo boxes, tanktainers, and sci-fi drop-freight pods.

```sh
kiln meshcontainer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` | `#2c5d8f` | painted steel body sRGB #RRGGBB base color |
| `-door-angle angle` |  | rear double-door opening angle in degrees (0..160; default 110 for open, 0 otherwise) |
| `-height height` |  | container height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | container length in metres (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-ribs ribs` | `16` | number of side corrugation or structural ribs per side (2..64) |
| `-seed seed` |  | deterministic seed for subtle procedural variation |
| `-style style` | `iso20` | container style: iso20, iso40, open, tank, or scifi |
| `-trim-color #RRGGBB` | `#8c9298` | metallic hardware and corner trim sRGB #RRGGBB base color |
| `-width width` |  | container width in metres (0 uses style default) |

## kiln meshkey

Generate procedural quest-item keys (skeleton, ornate, modern, arcane, keycard) with seeded bit teeth, PBR metals, and optional emissive gems.

```sh
kiln meshkey [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | accent gem or stripe sRGB #RRGGBB color (empty uses style default) |
| `-gem` |  | add a faceted glowing gem or status accent in the key bow (enabled by default for ornate and arcane) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `0.14` | overall key length in metres (> 0) |
| `-metal-color #RRGGBB` |  | primary metal sRGB #RRGGBB base color (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bit tooth profile variation |
| `-style style` | `skeleton` | key style: skeleton, ornate, modern, arcane, or keycard |
| `-teeth N` | `3` | number of bit notches or cuts N (2-6) |

## kiln meshbook

Generate procedural RPG book and scroll props (tome, open, grimoire, stack, scroll) with multi-material PBR leather, parchment, and brass trim.

```sh
kiln meshbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count stack` | `4` | number of books in stack style (2..8) |
| `-cover-color #RRGGBB` | `#5c2a1d` | leather cover or scroll dowel sRGB #RRGGBB base color |
| `-glow` |  | illuminate arcane centerpiece gem or trim (defaults to true for grimoire unless set) |
| `-height height` | `0.25` | single book height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-page-color #RRGGBB` | `#e8dcc4` | parchment page sRGB #RRGGBB base color |
| `-seed seed` | `1` | deterministic seed for stack rotation and size variation |
| `-style style` | `tome` | book prop style: tome, open, grimoire, stack, or scroll |
| `-thickness thickness` | `0.045` | single book thickness in metres (> 0) |
| `-trim-color #RRGGBB` | `#c89d46` | brass clasp, bezel, or wax seal sRGB #RRGGBB base color |
| `-width width` | `0.18` | single book width in metres (> 0) |

## kiln meshscaffolding

Generate procedural modular scaffolding (steel, timber, bamboo, rolling, stage) with decks, guardrails, and climbing ladder.

```sh
kiln meshscaffolding [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bay-width width` | `2.2` | modular bay width along X in metres (> 0) |
| `-bays count` | `2` | horizontal bay count along X in \[1, 6\] |
| `-depth depth` | `1.2` | platform depth along Z in metres (> 0) |
| `-floor-height height` | `2` | vertical tier height in metres (> 0) |
| `-floors count` | `2` | vertical floor tier count along Y in \[1, 6\] |
| `-frame-color #RRGGBB` |  | frame material sRGB #RRGGBB base color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | add vertical climbing access ladder connecting all floors |
| `-o file` |  | output GLB file (required) |
| `-plank-color #RRGGBB` |  | deck plank material sRGB #RRGGBB base color (empty uses style default) |
| `-rails` | `true` | add safety guardrails and toe-boards along outer deck edges |
| `-seed seed` |  | deterministic seed for subtle plank variation |
| `-style style` | `steel` | scaffolding style: steel, timber, bamboo, rolling, or stage |

## kiln meshchandelier

Generate procedural overhead chandelier and candelabra lighting fixtures (wheel, gothic, crystal, candelabra, industrial) with PBR frame, wax, and emissive flame materials.

```sh
kiln meshchandelier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candle-color #RRGGBB` | `#f2ead6` | wax candle or lamp diffuser sRGB #RRGGBB base color |
| `-drop drop` | `1.4` | suspension drop height in metres (> 0; standing height for candelabra) |
| `-frame-color #RRGGBB` |  | frame material sRGB #RRGGBB base color (empty uses style default) |
| `-glow-color #RRGGBB` | `#ff9e3d` | emissive flame or bulb sRGB #RRGGBB glow color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights lights` | `8` | number of candles or pendant lights around the fixture (4..16) |
| `-lit` | `true` | generate glowing emissive flames or bulbs (false for unlit fixture) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.9` | outer ring radius in metres (> 0) |
| `-seed seed` | `1` | random seed for deterministic candle and cord height variation |
| `-style style` | `wheel` | fixture style: wheel, gothic, crystal, candelabra, or industrial |
| `-tiers tiers` | `1` | number of stacked rings for gothic and crystal tiers (1..3) |

## kiln meshcrane

Generate procedural structural cranes (tower, harbor, gantry, jib, derrick) with multi-material PBR and slewable hoist.

```sh
kiln meshcrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | accent/counterweight material sRGB #RRGGBB base color (empty = style default) |
| `-frame-color #RRGGBB` |  | primary frame material sRGB #RRGGBB base color (empty = style default) |
| `-height height` |  | mast height in metres (0 = style default: 12.0 tower, 5.5 harbor/gantry/derrick, 3.5 jib) |
| `-hook-drop drop` | `2.5` | hanging hoist cable drop in metres (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-reach reach` |  | boom/jib horizontal reach in metres (0 = style default: 10.0 tower, 4.0 harbor, 6.0 gantry, 3.5 jib, 6.5 derrick) |
| `-seed seed` |  | deterministic variation seed |
| `-style style` | `tower` | crane style: tower, harbor, gantry, jib, or derrick |
| `-yaw degrees` |  | upper jib/spreader slew rotation degrees around +Y |

## kiln meshhydrant

Generate procedural urban fire hydrant, standpipe, and bollard GLBs (american, european, industrial, bollard, vintage).

```sh
kiln meshhydrant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#c42820` | painted cast-iron body color in #RRGGBB hex |
| `-bolts` | `true` | add hex bolt heads around base and bonnet flanges |
| `-cap-color color` | `#c8cdd2` | metallic nozzle cap, bolt, and hardware color in #RRGGBB hex |
| `-height height` | `0.82` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial lathe segments (8..64) |
| `-style style` | `american` | hydrant style: american, european, industrial, bollard, or vintage |

## kiln meshhammer

Generate procedural RPG warhammer, dwarven maul, flanged mace, sledge, and sci-fi gravity hammer GLBs.

```sh
kiln meshhammer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grip-color color` | `#3b281c` | grip leather/wrap color in #RRGGBB hex |
| `-head-color color` | `#8a929a` | head metal color in #RRGGBB hex |
| `-head-size multiplier` | `1` | head scale multiplier (0.5..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `0.95` | total weapon length in meters (> 0; defaults to 1.35 for maul/scifi when unset) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weapon variation |
| `-shaft-color color` | `#6b4423` | shaft material color in #RRGGBB hex |
| `-style style` | `warhammer` | weapon style: warhammer, maul, mace, sledge, or scifi |

## kiln meshspear

Generate grip-centered procedural polearm GLBs (spear, lance, trident, glaive, scifi).

```sh
kiln meshspear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-color color` | `#c8d0d8` | blade and metal/emissive color in #RRGGBB hex |
| `-grip-color color` | `#3a2618` | grip wrap color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.1` | total weapon length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weapon variation |
| `-shaft-color color` | `#6e4b30` | shaft color in #RRGGBB hex |
| `-style style` | `spear` | polearm style: spear, lance, trident, glaive, or scifi |

## kiln meshvending

Generate procedural urban/cyberpunk vending machine and kiosk GLBs (drink, snack, retro, kiosk, scifi).

```sh
kiln meshvending [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#d9362e` | painted cabinet body color in #RRGGBB hex |
| `-depth depth` | `0.78` | cabinet depth in meters (> 0) |
| `-glow-color color` | `#66e8ff` | emissive display and marquee color in #RRGGBB hex |
| `-height height` | `1.85` | cabinet height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive display showcase, screen, and marquee |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for shelf item variation |
| `-stocked` | `true` | populate interior shelves with miniature cans or snack boxes |
| `-style style` | `drink` | machine style: drink, snack, retro, kiosk, or scifi |
| `-trim-color color` | `#242830` | metallic trim, bezel, and chute color in #RRGGBB hex |
| `-width width` | `1.05` | cabinet width in meters (> 0) |

## kiln meshcoin

Generate procedural gold coin pickup, stack, treasure pile, ancient coin, and sci-fi credit chip GLBs.

```sh
kiln meshcoin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emblem or strip material color in #RRGGBB hex (empty uses style default) |
| `-count count` | `12` | coin count for stack or pile (1..40) |
| `-glow` |  | add subtle emissive glow on emblem or denomination strip |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | primary metal material color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | single coin radius in meters (0 uses style default: 0.12 pickup/ancient/credchip, 0.03 stack/pile) |
| `-seed seed` | `1` | deterministic RNG seed for stack jitter and pile scatter |
| `-style style` | `pickup` | coin style: pickup, stack, pile, ancient, or credchip |

## kiln mesharcade

Generate procedural retro arcade cabinet GLBs (upright, candy, cocktail, pinball, racing).

```sh
kiln mesharcade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | cabinet body color in #RRGGBB hex (empty = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive CRT screen and marquee (false = powered off) |
| `-o file` |  | output GLB file (required) |
| `-players players` | `2` | control players (1 or 2 joystick/button clusters on upright/candy/cocktail) |
| `-screen-color color` | `#28e0ff` | emissive CRT screen color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle proportion and control variation |
| `-style style` | `upright` | arcade style: upright, candy, cocktail, pinball, or racing |
| `-trim-color color` | `#1a1d24` | bezel, deck, and trim color in #RRGGBB hex |

## kiln meshgem

Generate procedural gemstone and RPG crystal pickup GLBs (brilliant, emerald, rupee, bipyramid, cabochon).

```sh
kiln meshgem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cut cut` | `brilliant` | gemstone cut: brilliant, emerald, rupee, bipyramid, or cabochon |
| `-facets facets` | `12` | radial facets count for brilliant, bipyramid, or cabochon (6..32) |
| `-gem-color color` |  | optional gemstone color override in #RRGGBB hex |
| `-glow` | `true` | add subtle emissive inner glow for RPG pickup visibility |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | optional metallic setting color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.15` | gemstone outer radius in meters (> 0) |
| `-setting` |  | add a metallic bezel and claw-prong setting around the girdle |

## kiln meshtrashcan

Generate procedural urban trash can and dumpster prop GLBs (metal, dumpster, wheelie, park, office).

```sh
kiln meshtrashcan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | optional body color override in #RRGGBB hex |
| `-height height` |  | optional overall height override in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid` | `true` | include lid on metal, dumpster, and wheelie styles |
| `-lid-color color` |  | optional lid or accent color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | lid hinge opening angle in degrees (0..120) |
| `-seed seed` |  | deterministic seed for subtle prop variation |
| `-style style` | `metal` | container style: metal, dumpster, wheelie, park, or office |

## kiln meshbunker

Generate grounded procedural military pillbox, shelter, guardhouse, dugout, and sci-fi outpost bunker GLBs.

```sh
kiln meshbunker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent sandbag/trim/emissive color in #RRGGBB hex (default depends on style) |
| `-depth depth` | `4` | bunker footprint depth in meters (> 0) |
| `-height height` | `2.6` | bunker total height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#3a4046` | steel door/vent/frame base color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-slits slits` | `3` | number of firing embrasure slits on pillbox/scifi (1..5) |
| `-style style` | `pillbox` | bunker style: pillbox, shelter, guardhouse, dugout, or scifi |
| `-wall-color color` | `#7c7d78` | wall concrete/armor base color in #RRGGBB hex |
| `-width width` | `4.5` | bunker footprint width in meters (> 0) |

## kiln meshbusstop

Generate grounded bus stop shelter and transit signpost GLBs.

```sh
kiln meshbusstop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include integrated waiting bench |
| `-depth depth` | `1.6` | shelter depth in meters (> 0) |
| `-frame-color color` |  | frame/structure base color in #RRGGBB hex (default depends on style) |
| `-glow-color color` |  | emissive display/light color in #RRGGBB hex (default depends on style) |
| `-height height` | `2.5` | shelter height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate ad-lightbox, roof light strip, and timetable display |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof/canopy base color in #RRGGBB hex (default depends on style) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `modern` | bus stop style: modern, rural, retro, cyberpunk, or signpost |
| `-width width` | `3.4` | shelter width in meters (> 0) |

## kiln meshmailbox

Generate grounded procedural mailbox props (suburban, pillar, street, japanese, wall).

```sh
kiln meshmailbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | mailbox body material color in #RRGGBB hex (default depends on style) |
| `-flag-color color` |  | flag, handle, or trim material color in #RRGGBB hex (default depends on style) |
| `-flag-up` |  | raise the outgoing-mail signal flag vertically on suburban mailboxes |
| `-height height` | `1.25` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | front mail door, chute, or lid opening angle in degrees (0..110) |
| `-post-color color` |  | post, plinth, or mount material color in #RRGGBB hex (default depends on style) |
| `-seed seed` |  | deterministic variation seed (0 disables variation) |
| `-style style` | `suburban` | mailbox style: suburban, pillar, street, japanese, or wall |

## kiln meshhourglass

Generate grounded hourglass and sand-clock prop GLBs with translucent glass and progress-posed sand.

```sh
kiln meshhourglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color color` |  | frame material base color in #RRGGBB hex (default depends on style) |
| `-glass-color color` | `#cfe8f5` | glass tint color in #RRGGBB hex |
| `-glow` |  | illuminate sand with emissive arcane glow (defaults to true for gothic) |
| `-height height` |  | overall hourglass height in meters (0 uses style default: 2.2 giant, 0.28 others) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillars pillars` | `4` | number of vertical frame pillars (3 to 6) |
| `-progress fraction` | `0.35` | sand elapsed fraction from 0 (upper bulb full) to 1 (lower bulb full) |
| `-sand-color color` |  | sand material base color in #RRGGBB hex (default depends on style) |
| `-style style` | `brass` | hourglass style: brass, wood, gothic, giant, or modern |

## kiln meshclock

Generate procedural grandfather, street, wall, mantel, and alarm clock GLBs with poseable 3D hands.

```sh
kiln meshclock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-case-color color` |  | case material color in #RRGGBB hex (default depends on style) |
| `-dial-color color` | `#f5eedc` | dial face color in #RRGGBB hex |
| `-hand-color color` | `#c89d4c` | hands and brass hardware color in #RRGGBB hex |
| `-height height` |  | overall height in meters (0 uses style default: 2.15 grandfather, 3.2 street, 0.42 wall, 0.28 mantel, 0.16 alarm) |
| `-hour value` | `10` | clock hour hand value in 0..12 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate dial face (defaults to true for street) |
| `-minute value` | `10` | clock minute hand value in 0..60 |
| `-o file` |  | output GLB file (required) |
| `-style style` | `grandfather` | clock style: grandfather, street, wall, mantel, or alarm |

## kiln meshbell

Generate procedural acoustic bell, belfry, bonsho, ship, handbell, and desk call bell GLBs.

```sh
kiln meshbell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell-color color` |  | bell bronze/brass base color in #RRGGBB hex (default depends on style) |
| `-frame` | `true` | include timber belfry/pavilion support frame for church and temple styles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | bell mouth outer radius in meters (0 uses style default: 0.45 church/temple, 0.16 ship, 0.06 handbell/desk) |
| `-style style` | `church` | bell prop style: church, temple, ship, handbell, or desk |
| `-swing angle` |  | bell swing tilt angle in degrees (-45 to 45) |
| `-wood-color color` | `#5c3d24` | timber yoke, frame, and handle base color in #RRGGBB hex |

## kiln meshtelescope

Generate grounded procedural telescope, spyglass, viewfinder, and sensor scope GLBs.

```sh
kiln meshtelescope [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elevation angle` | `28` | tube pitch aim angle in degrees (-20..75) |
| `-extend factor` | `0.85` | telescoping drawtube extension factor (0..1) |
| `-height height` |  | overall instrument height in meters (0 uses style default: 1.5 tripod/pedestal, 0.45 spyglass length) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lens-color color` |  | optical glass lens color in #RRGGBB hex (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-stand-color color` |  | tripod/stand/grip base color in #RRGGBB hex (default depends on style) |
| `-style style` | `brass` | telescope style: brass, spyglass, observatory, viewfinder, or scifi |
| `-tube-color color` |  | optical tube base color in #RRGGBB hex (default depends on style) |

## kiln meshscarecrow

Generate grounded scarecrow, training dummy, armor stand, and archery target GLBs.

```sh
kiln meshscarecrow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent material base color in #RRGGBB hex (default depends on style) |
| `-cloth-color color` |  | cloth or straw material base color in #RRGGBB hex (default depends on style) |
| `-glow` |  | illuminate carved jack-o'-lantern eyes and mouth (default true for pumpkin) |
| `-hat` | `true` | add wide-brimmed pointed hat (default true for farm and pumpkin) |
| `-height height` | `1.9` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic seed for organic lean and straw variation |
| `-style style` | `farm` | prop style: farm, pumpkin, dummy, armorstand, or archery |
| `-wood-color color` | `#6b4c32` | timber material base color in #RRGGBB hex |

## kiln meshswing

Generate procedural park swing sets, garden porch swings, tire swings, seesaws, and playground slides.

```sh
kiln meshswing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color color` |  | optional frame material color override in #RRGGBB hex |
| `-height height` | `2.4` | overall frame height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seat-color color` |  | optional seat, plank, tire, or chute color override in #RRGGBB hex |
| `-seats seats` | `2` | number of suspended swing seats on park style (1..4) |
| `-style style` | `park` | playground prop style: park, porch, tire, seesaw, slide |
| `-swing-angle angle` |  | seat swing or seesaw tilt angle in degrees (-45..45) |
| `-width width` | `3.4` | overall frame width along X in meters (> 0) |

## kiln meshphonebooth

Generate grounded streetscape phone booths (british, retro, japanese, police, cyberpunk) with glass and lighting.

```sh
kiln meshphonebooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | frame/body base color in #RRGGBB hex (empty uses style default) |
| `-door-angle angle` |  | front door opening angle in degrees (0..110) |
| `-glass-color color` |  | translucent glass color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | emissive lamp/sign color in #RRGGBB hex (empty uses style default) |
| `-height height` | `2.4` | overall booth height in meters |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate interior ceiling lamp, top header sign, and beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `british` | phone booth style: british, retro, japanese, police, or cyberpunk |

## kiln meshglobe

Generate grounded antique desk/floor globes, armillary spheres, orreries, and holo-planet GLBs.

```sh
kiln meshglobe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-globe-color color` |  | globe sphere base color in #RRGGBB hex (default depends on style) |
| `-glow` |  | illuminate emissive planet/sun material (defaults true for holo and orrery) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | metal ring/hardware base color in #RRGGBB hex (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | globe sphere radius in meters (0 uses style default: 0.16 desk/armillary, 0.28 floor/orrery/holo) |
| `-stand-color color` |  | stand/pedestal base color in #RRGGBB hex (default depends on style) |
| `-style style` | `desk` | globe prop style: desk, floor, armillary, orrery, or holo |
| `-tilt tilt` | `23.5` | axial tilt in degrees (0..45) |

## kiln meshbeehive

Generate procedural Langstroth, woven skep, wild, hollow-log, and garden bee hotel GLBs.

```sh
kiln meshbeehive [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | hive body base color in #RRGGBB hex (empty uses style default) |
| `-boxes boxes` | `2` | number of stacked hive super boxes on langstroth (1..4) |
| `-honey` | `true` | include glossy golden dripping honey accents around entrance and base |
| `-honey-color color` |  | dripping honey accent color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof, lid, stand, or branch base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-style style` | `langstroth` | beehive style: langstroth, skep, wild, log, or hotel |

## kiln meshdesk

Generate procedural executive, scholar, school, computer, and sci-fi console desk GLBs.

```sh
kiln meshdesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | leather blotter, tray, or emissive screen color in #RRGGBB hex (empty uses style default) |
| `-body-color color` |  | desk body wood/alloy color in #RRGGBB hex (empty uses style default) |
| `-depth depth` | `0.78` | overall desk depth in meters (0.4..2.0) |
| `-drawers` | `true` | include side drawer pedestals or under-desk drawers with metallic pulls |
| `-height height` | `0.76` | overall desktop height in meters (0.45..1.3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-monitors` |  | include glowing display screens (defaults to true for computer and console unless set) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `executive` | desk style: executive, scholar, school, computer, or console |
| `-trim-color color` |  | frame/leg/pull metallic color in #RRGGBB hex (empty uses style default) |
| `-width width` | `1.5` | overall desk width in meters (0.6..4.0) |

## kiln meshcabinet

Generate procedural wardrobe, locker, filing cabinet, apothecary chest, and cupboard GLBs.

```sh
kiln meshcabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | override body wood/steel color in #RRGGBB hex |
| `-depth depth` |  | override overall depth in meters (0 uses style default, else 0.05..50) |
| `-handle-color color` |  | override metallic handles/hinges color in #RRGGBB hex |
| `-height height` |  | override overall height in meters (0 uses style default, else 0.05..50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | door swing angle in degrees (0..120), or drawer pull-out on filing/apothecary |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `wardrobe` | cabinet style: wardrobe, locker, filing, apothecary, or cupboard |
| `-trim-color color` |  | override trim/molding/countertop color in #RRGGBB hex |
| `-width width` |  | override overall width in meters (0 uses style default, else 0.05..50) |

## kiln meshsofa

Generate procedural modern, chesterfield, sectional, loveseat, and daybed sofa GLBs.

```sh
kiln meshsofa [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.9` | overall sofa depth in meters (0.6..2.5) |
| `-fabric-color color` |  | upholstery base color in #RRGGBB hex (empty uses style default) |
| `-height height` | `0.85` | overall sofa height in meters (0.55..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-color color` |  | leg/trim base color in #RRGGBB hex (empty uses style default) |
| `-length length` | `2.1` | overall sofa length in meters (1.0..5.0) |
| `-o file` |  | output GLB file (required) |
| `-pillow-color color` |  | throw pillow accent color in #RRGGBB hex (empty uses style default) |
| `-pillows pillows` | `2` | number of angled accent throw pillows (0..4) |
| `-seats seats` | `3` | number of cushion seats divisions (2..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cushion and pillow angle variation |
| `-style style` | `modern` | sofa style: modern, chesterfield, sectional, loveseat, or daybed |

## kiln meshbirdhouse

Generate procedural cottage birdhouse, dovecote, feeder, birdbath, and gourd nestbox GLBs.

```sh
kiln meshbirdhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body/basin base color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall height in meters (0 uses style default; else 0.15..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-post` | `true` | mount cottage, feeder, or gourd atop a tall grounded wooden garden post |
| `-post-color color` |  | post/pedestal/perch base color in #RRGGBB hex (empty uses style default) |
| `-roof-color color` |  | roof/cap/trim base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic variation |
| `-style style` | `cottage` | birdhouse style: cottage, dovecote, feeder, birdbath, or gourd |

## kiln meshcurtain

Generate pleated drapes, tieback velvet curtains, theater stage curtains, Venetian blinds, and sheer curtains.

```sh
kiln meshcurtain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cloth-color color` | `#8b2332` | cloth or slat material color in #RRGGBB hex |
| `-folds pleats` | `7` | vertical cloth pleats per panel (3..16) |
| `-height height` | `2.4` | curtain drop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | curtain parting or slat tilt fraction in \[0, 1\] |
| `-rod` | `true` | include top curtain rod, wall brackets, and finial endcaps |
| `-rod-color color` | `#3b342d` | rod and hardware material color in #RRGGBB hex |
| `-seed seed` | `42` | deterministic seed for organic pleat variation |
| `-style style` | `drapes` | curtain style: drapes, tieback, stage, blinds, or sheer |
| `-trim-color color` | `#d4af37` | finial, tieback, and trim material color in #RRGGBB hex |
| `-width width` | `2` | window opening width in meters (> 0) |
| `-wind strength` | `0.25` | outward cloth breeze billow strength in \[0, 1\] |

## kiln meshkitchen

Generate procedural kitchen counter, stove, fridge, island, and tavern bar GLBs.

```sh
kiln meshkitchen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#d8d2c5` | cabinet or enamel body base color in #RRGGBB hex |
| `-depth depth` |  | unit depth in meters (0 uses style default) |
| `-height height` |  | unit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#c8cfd6` | hardware and metal base color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `counter` | kitchen prop style: counter, stove, fridge, island, or bar |
| `-top-color color` | `#8c6239` | countertop or ledge base color in #RRGGBB hex |
| `-width width` |  | unit width in meters (0 uses style default) |

## kiln meshbathtub

Generate procedural Victorian clawfoot, Japanese hinoki ofuro, modern freestanding, medieval wooden stave, and Roman marble bathtub GLBs.

```sh
kiln meshbathtub [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-faucet` | `true` | include metallic faucet spout and valve handles |
| `-height height` | `0.62` | tub rim height along Y in meters (0.30..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.65` | outer tub length along X in meters (0.60..4.0) |
| `-metal-color color` |  | faucet, feet, hoops, and drain metal color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-style style` | `clawfoot` | bathtub style: clawfoot, hinoki, modern, wooden, or roman |
| `-tub-color color` |  | tub body base color in #RRGGBB hex (empty uses style default) |
| `-water` |  | fill the tub interior with a glossy translucent bathwater surface |
| `-water-color color` |  | bathwater surface color in #RRGGBB hex (empty uses style default) |
| `-width width` | `0.78` | outer tub width along Z in meters (0.45..3.0) |

## kiln meshdoghouse

Generate procedural backyard wooden doghouse, cottage kennel, chicken coop, rabbit hutch, and modern pet pavilion GLBs.

```sh
kiln meshdoghouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bowl` | `true` | include a pet food/water bowl near the front entrance |
| `-depth depth` |  | structure depth in meters (0 uses style default; otherwise 0.3..6.0) |
| `-height height` |  | structure height in meters (0 uses style default; otherwise 0.3..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle plank variation |
| `-style style` | `classic` | shelter style: classic, cottage, coop, hutch, or modern |
| `-trim-color color` |  | trim/frame base color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | wall base color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | structure width in meters (0 uses style default; otherwise 0.3..6.0) |

## kiln meshfurnace

Generate procedural survival stone smelter, brick kiln, blast furnace, crucible, or dwarven furnace GLB stations.

```sh
kiln meshfurnace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` | `#6f6a63` | primary stone, brick, or steel body sRGB #RRGGBB color |
| `-fire-color #RRGGBB` | `#ff5a14` | glowing molten core and embers sRGB #RRGGBB color |
| `-height height` | `2.2` | overall furnace height in metres (\[0.5, 12.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing emissive molten core and coals inside the firebox |
| `-metal-color #RRGGBB` | `#34383f` | iron trim, bands, pipes, and grate sRGB #RRGGBB color |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.75` | base furnace radius in metres (\[0.2, 5.0\]) |
| `-seed seed` | `1` | deterministic RNG seed for organic stone, brick, and coal variation |
| `-style style` | `stone` | furnace style: stone, kiln, blast, crucible, or dwarven |

## kiln meshfireplace

Generate procedural stone hearths, Victorian mantels, cast-iron wood stoves, blacksmith forges, and modern fireplaces.

```sh
kiln meshfireplace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include upper tapered chimney breast, smoke hood, or stovepipe flue |
| `-fire-color color` |  | emissive fire/ember color in #RRGGBB hex (empty uses style default) |
| `-height height` | `2.4` | overall chimney/surround height in meters (> 0; auto-scaled compact for stove when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing fire logs/coals and flame core inside the firebox |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, coal, and flame variation |
| `-stone-color color` |  | stone/body material base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `stone` | fireplace style: stone, victorian, stove, forge, or modern |
| `-trim-color color` |  | mantel/trim material base color in #RRGGBB hex (empty uses style default) |
| `-width width` | `1.8` | overall fireplace width in meters (> 0; auto-scaled compact for stove when unset) |

## kiln meshdrone

Generate procedural quadcopter, hover orb, cargo hexacopter, combat gun-drone and stealth wing UAVs as GLB.

```sh
kiln meshdrone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow` | `true` | enable emissive glow on camera scanner eyes and navigation LEDs |
| `-glow-color #RRGGBB` |  | optional #RRGGBB sRGB override for emissive sensor eyes and navigation LEDs |
| `-hull-color #RRGGBB` |  | optional #RRGGBB sRGB override for the painted composite hull material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-rotor-angle degrees` |  | propeller blade rotation degrees for baking spinning frames |
| `-seed seed` | `1` | deterministic RNG seed for subtle mechanical variation |
| `-span metres` | `0.75` | overall wing or rotor-tip span in metres (0.15..12) |
| `-style style` | `quad` | drone style: quad, orb, hex, combat, wing |
| `-trim-color #RRGGBB` |  | optional #RRGGBB sRGB override for carbon/metal arms, rotors and hardware |

## kiln meshturret

Generate procedural automated sentry, gatling minigun, missile launcher, laser beam, and Tesla coil defense turrets.

```sh
kiln meshturret [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow` | `true` | illuminate emissive sensor eye, laser core, and Tesla discharge orb |
| `-glow-color color` |  | emissive sensor and energy core color in #RRGGBB hex (default: style preset) |
| `-height height` | `1.65` | overall turret height in meters (0.40..12) |
| `-hull-color color` |  | armored hull color in #RRGGBB hex (default: style preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | gunmetal barrel and mechanical color in #RRGGBB hex (default: style preset) |
| `-o file` |  | output GLB file (required) |
| `-pitch degrees` | `5` | weapon barrel vertical aim degrees (-30..60) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variations |
| `-style style` | `sentry` | turret style: sentry, gatling, missile, laser, or tesla |
| `-yaw degrees` |  | turret head horizontal aim degrees (-180..180) |

## kiln meshsolar

Generate procedural base-building solar panel array, sun-tracking pedestal, rooftop rack, portable camp charger, and spacecraft solar wing GLBs.

```sh
kiln meshsolar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color color` |  | concrete/steel/hull base color in #RRGGBB hex (empty uses style default) |
| `-cell-color color` |  | photovoltaic silicon cell color in #RRGGBB hex (empty uses style default) |
| `-frame-color color` |  | aluminum/frame rail color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-panels modules` | `3` | number of side-by-side panel modules (1..6) |
| `-style style` | `array` | solar generator style: array, tracker, rooftop, portable, or wing |
| `-tilt angle` | `30` | panel pitch tilt angle in degrees (0..75) |
| `-yaw rotation` |  | azimuth rotation in degrees for tracker style (-180..180) |

## kiln meshradar

Generate procedural parabolic satellite dish, military surveillance radar, naval scanner, rooftop dish, and deep-space radio telescope GLBs.

```sh
kiln meshradar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | feed-horn, trim, and counterweight accent color in #RRGGBB hex (empty uses style default) |
| `-base-color color` |  | pedestal or pier base color in #RRGGBB hex (empty uses style default) |
| `-dish-color color` |  | dish or scanner base color in #RRGGBB hex (empty uses style default) |
| `-elevation angle` | `35` | dish pitch tilt angle in degrees (0..85) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius meters` |  | dish radius or scanner half-width in meters (0 uses style default: dish/military 1.5, naval 0.85, rooftop 0.45, observatory 4.0) |
| `-style style` | `dish` | radar style: dish, military, naval, rooftop, or observatory |
| `-yaw angle` |  | azimuth rotation angle in degrees (-180..180) |

## kiln meshairship

Generate procedural steampunk zeppelin, sky-galleon, hot-air balloon, blimp or hover carrier GLB.

```sh
kiln meshairship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow` |  | illuminate cabin windows, billboards, burner flame or thrusters (defaults true for blimp/carrier) |
| `-gondola-color #RRGGBB` | `#6b442a` | gondola, wooden hull or chassis sRGB #RRGGBB colour |
| `-hull-color #RRGGBB` | `#d6cab4` | envelope or primary hull sRGB #RRGGBB colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `14` | overall ship length in metres (or total height, default 12.0, for balloon) |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `zeppelin` | airship style: zeppelin, skygalleon, balloon, blimp, carrier |
| `-trim-color #RRGGBB` | `#c89a3e` | brass trim, stripes and accent sRGB #RRGGBB colour |

## kiln meshrobot

Generate procedural sci-fi helper bots, bipedal combat mechs, 6-wheeled rovers, retro tin robots and steampunk automatons as GLB.

```sh
kiln meshrobot [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | chassis/armor sRGB #RRGGBB color (empty uses style default) |
| `-glow` | `true` | illuminate visor eyes, chest core and status LEDs with emissive PBR |
| `-glow-color #RRGGBB` |  | emissive visor/eye sRGB #RRGGBB color (empty uses style default) |
| `-height meters` |  | overall robot height in meters (0 uses style default: 1.2 helper/retro, 2.4 mech, 0.9 rover, 1.8 automaton) |
| `-joint-color #RRGGBB` |  | joints/limbs sRGB #RRGGBB color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for subtle pose and proportion variation |
| `-style style` | `helper` | robot style: helper, mech, rover, retro, automaton |

## kiln meshhelicopter

Generate procedural utility, gunship, civilian, cargo, and VTOL helicopter GLBs.

```sh
kiln meshhelicopter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color color` |  | cockpit canopy PBR base color in #RRGGBB hex |
| `-glow` | `true` | illuminate navigation strobes and VTOL thruster cores |
| `-hull-color color` |  | fuselage hull PBR base color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `10.5` | overall fuselage length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rotor-angle angle` |  | main rotor spin angle in degrees |
| `-style style` | `utility` | helicopter style: utility, gunship, civilian, cargo, or vtol |
| `-trim-color color` |  | rotors and landing gear PBR base color in #RRGGBB hex |

## kiln meshforge

Generate procedural RPG blacksmith crafting station GLBs (grindstone, quench, weaponrack, tanning, alchemy).

```sh
kiln meshforge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | style accent color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | forged hardware base color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | overall size scale multiplier (0.5..2.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry and placement variation |
| `-stocked` | `true` | populate station with props (blades, glowing flasks, resting tongs/ingots, tools) |
| `-style style` | `grindstone` | station style: grindstone, quench, weaponrack, tanning, or alchemy |
| `-wood-color color` |  | timber base color in #RRGGBB hex (empty uses style default) |

## kiln meshsubmarine

Generate procedural research, naval, nautilus, bathyscaphe, and sci-fi submarine GLBs.

```sh
kiln meshsubmarine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color color` |  | viewport glass color in #RRGGBB hex (empty uses style default) |
| `-hull-color color` |  | hull material color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters (0 uses style default: 5.5 for research/scifi, 18 for naval/nautilus, 4 for bathyscaphe) |
| `-lit` | `true` | illuminate front floodlights and viewport glow |
| `-o file` |  | output GLB file (required) |
| `-style style` | `research` | submarine style: research, naval, nautilus, bathyscaphe, or scifi |
| `-trim-color color` |  | trim and hardware color in #RRGGBB hex (empty uses style default) |

## kiln meshchariot

Generate procedural Roman war chariot, Victorian carriage, stagecoach, snow sled, and rickshaw GLBs.

```sh
kiln meshchariot [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body wood/lacquer base color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall body length in meters (0 uses realistic default per style, otherwise 0.8..12.0) |
| `-o file` |  | output GLB file (required) |
| `-scythes` |  | add bronze hub scythe blades to roman chariot wheels |
| `-seed seed` | `1` | deterministic PRNG seed for subtle vehicle variation |
| `-spokes count` | `10` | wheel spoke count (6..16) |
| `-style style` | `roman` | vehicle style: roman, carriage, stagecoach, sled, or rickshaw |
| `-trim-color color` |  | bronze/gilded/iron trim color in #RRGGBB hex (empty uses style default) |
| `-wheel-color color` |  | spoked wheel/runner base color in #RRGGBB hex (empty uses style default) |

## kiln meshship

Generate procedural pirate galleon, caravel, freighter, patrol boat or sci-fi starfighter GLB.

```sh
kiln meshship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow` |  | illuminate cabin lanterns, bridge windows or ion thrusters (defaults true for starfighter) |
| `-hull-color #RRGGBB` |  | hull sRGB #RRGGBB colour (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall ship length in metres (0 uses style default: 18m galleon/freighter, 12m caravel/patrol, 10m starfighter) |
| `-o .glb` |  | output .glb file (required) |
| `-sail-color #RRGGBB` |  | sail or wing accent sRGB #RRGGBB colour (empty uses style default) |
| `-sails` | `true` | include billowing canvas sails on masts (defaults true for galleon/caravel) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `galleon` | ship style: galleon, caravel, freighter, patrol, starfighter |
| `-trim-color #RRGGBB` |  | trim, mast or thruster sRGB #RRGGBB colour (empty uses style default) |

## kiln meshantenna

Generate procedural rooftop Yagi, cellular, military, broadcast, and sci-fi antenna GLBs.

```sh
kiln meshantenna [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elements int` | `6` | number of Yagi cross-rods, sector panels, radials, dipole bays, or emitter rings (3..12) |
| `-glow-color color` |  | beacon/signal light material color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall antenna mast height in meters (0 uses style default: 3.5 yagi/military, 10.0 cell/broadcast, 6.0 scifi; range 0.8..60.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate top aviation/signal beacon light |
| `-mast-color color` |  | mast/structure material base color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-panel-color color` |  | panel/radome material base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `yagi` | antenna style: yagi, cell, military, broadcast, or scifi |

## kiln meshwaterwheel

Generate procedural medieval overshot, undershot, bamboo noria, steampunk turbine, and paddleboat waterwheel GLBs.

```sh
kiln meshwaterwheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | wheel rotation angle in degrees around the Z axle |
| `-buckets buckets` | `16` | number of buckets or paddles around the rim (8..32) |
| `-flume` |  | add overhead wooden/iron water flume chute with glossy flowing water stream |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | forged/cast iron base color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `1.8` | outer wheel radius in meters (0.4..8.0) |
| `-stand` |  | add grounded A-frame axle support stand resting on Y=0 (otherwise axle is centered at origin) |
| `-style style` | `overshot` | waterwheel style: overshot, undershot, noria, steampunk, or paddleboat |
| `-width width` | `0.7` | wheel face width in meters (0.15..4.0) |
| `-wood-color color` |  | timber/bamboo base color in #RRGGBB hex (empty uses style default) |

## kiln meshgazebo

Generate procedural Victorian park gazebo, East-Asian tea pavilion, classical stone rotunda, wooden garden pergola, and park bandstand GLBs.

```sh
kiln meshgazebo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | structure base color in #RRGGBB hex (empty uses style default) |
| `-floor-color color` |  | floor deck base color in #RRGGBB hex (empty uses style default) |
| `-height height` | `4.2` | total structure height to roof peak in meters (1.8..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `2.4` | outer pavilion radius in meters (0.8..12.0) |
| `-railings` | `true` | include perimeter balustrade railings with an open front entry |
| `-roof-color color` |  | roof/canopy base color in #RRGGBB hex (empty uses style default) |
| `-sides sides` |  | polygonal column sides (4..12; 0 uses style default: 8 for victorian/rotunda/bandstand, 6 for pavilion, 4 for pergola) |
| `-style style` | `victorian` | gazebo style: victorian, pavilion, rotunda, pergola, or bandstand |

## kiln meshbarn

Generate a procedural gambrel barn, grain silo, horse stable, hay shed, or staddle-stone granary GLB.

```sh
kiln meshbarn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional footprint depth in metres (0 uses style default) |
| `-height metres` |  | optional ridge or overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color #RRGGBB` |  | optional roof sRGB #RRGGBB material colour override |
| `-seed seed` | `1` | deterministic seed for subtle architectural variation |
| `-silo` |  | attach a side cylindrical grain silo next to a gambrel barn |
| `-style style` | `gambrel` | building style: gambrel, silo, stable, shed, or granary |
| `-trim-color #RRGGBB` |  | optional trim/timber sRGB #RRGGBB material colour override |
| `-wall-color #RRGGBB` |  | optional wall sRGB #RRGGBB material colour override |
| `-width metres` |  | optional footprint width in metres (0 uses style default) |

## kiln meshgreenhouse

Generate a procedural garden greenhouse, Victorian conservatory, geodesic biodome, hoop tunnel, or lean-to sunroom GLB.

```sh
kiln meshgreenhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional brick/stone/alloy base sRGB #RRGGBB material colour override |
| `-beds` | `true` | add interior raised wooden/concrete soil planter beds |
| `-depth metres` | `6` | overall structure depth along Z in metres (> 0) |
| `-frame-color #RRGGBB` |  | optional frame/mullion sRGB #RRGGBB material colour override |
| `-glass-color #RRGGBB` |  | optional glass/canopy sRGB #RRGGBB material colour override |
| `-height metres` | `3.2` | overall structure height along Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-style style` | `garden` | greenhouse style: garden, victorian, biodome, hoop, or leanto |
| `-width metres` | `4.2` | overall structure width along X in metres (> 0) |

## kiln meshcabin

Generate a procedural log cabin, alpine A-frame chalet, Tudor cottage, desert adobe house, or Nordic longhouse GLB.

```sh
kiln meshcabin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | add a stone/brick chimney stack or stove flue rising past the roof eaves |
| `-depth metres` | `6.5` | footprint depth along Z in metres in \[2.4, 40.0\] |
| `-height metres` | `4.5` | peak roof height above Y=0 in metres in \[2.2, 20.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm interior window glass panes for night scenes |
| `-o file` |  | output GLB file (required) |
| `-roof-color #RRGGBB` |  | base sRGB #RRGGBB colour for roof shingles/slates/parapet (empty uses style default) |
| `-seed seed` | `1` | deterministic seed for subtle architectural variation |
| `-style style` | `log` | building style: log, aframe, cottage, adobe, or longhouse |
| `-wall-color #RRGGBB` |  | base sRGB #RRGGBB colour for primary walls (empty uses style default) |
| `-width metres` | `5.5` | footprint width along X in metres in \[2.4, 30.0\] |
| `-window-color #RRGGBB` |  | base sRGB #RRGGBB colour for window glass panes (empty uses style default) |

## kiln meshpyramid

Generate procedural Egyptian pyramids, Mayan temples, ziggurats, ruined tombs and sci-fi monoliths.

```sh
kiln meshpyramid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | capstone and emissive accent hex color (#RRGGBB); defaults to style palette |
| `-base metres` | `16` | base footprint width in metres |
| `-capstone` | `true` | include golden pyramidion or levitating apex capstone |
| `-glow` |  | illuminate apex capstone and edge energy channels (defaults true for scifi) |
| `-height metres` | `11` | overall monument height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for ruined block wear and rubble |
| `-stone-color color` |  | primary stone or obsidian hex color (#RRGGBB); defaults to style palette |
| `-style style` | `egyptian` | pyramid preset style: egyptian, mayan, ziggurat, ruined, scifi |
| `-tiers int` | `6` | number of stepped terrace courses (3..12) |
| `-trim-color color` |  | trim, balustrade and cornice hex color (#RRGGBB); defaults to style palette |

## kiln meshpagoda

Generate procedural Japanese pagoda, Chinese octagonal tower, castle keep, stone stupa, and belltower GLBs.

```sh
kiln meshpagoda [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | total spire height in meters (1.0..80.0; 0 uses style default: 16.0, or 3.6 for stone) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm glowing shoji paper window panels on each tier |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof tile base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `japanese` | pagoda style: japanese, chinese, castle, stone, or belltower |
| `-tiers tiers` |  | stacked roof tiers (2..7; 0 uses style default: 5 japanese/chinese, 3 castle/stone, 2 belltower) |
| `-trim-color color` |  | pillar/railing/ridge trim color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | wall/plaster base color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | base footprint width in meters (0.5..40.0; 0 uses style default: 6.0, or 1.6 for stone) |

## kiln meshgatehouse

Generate a procedural multi-material castle, drawbridge, palisade, eastern, or sci-fi gatehouse GLB.

```sh
kiln meshgatehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-gate-color #RRGGBB` |  | optional portcullis/drawbridge/door sRGB #RRGGBB colour override |
| `-height metres` | `8.5` | tower parapet height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.5` | gate/portcullis/drawbridge opening factor in \[0, 1\] (0 = sealed shut, 1 = fully open) |
| `-seed seed` |  | deterministic stone/timber variation seed (0 = canonical) |
| `-style style` | `castle` | gatehouse style: castle, drawbridge, palisade, eastern, or scifi |
| `-trim-color #RRGGBB` |  | optional iron/roof/accent trim sRGB #RRGGBB colour override |
| `-wall-color #RRGGBB` |  | optional masonry/log/pylon wall sRGB #RRGGBB colour override |
| `-width metres` | `10` | overall gatehouse span in metres (> 0) |

## kiln meshvent

Generate procedural HVAC duct, rooftop exhaust fan, AC unit, wall louver, and turbine air shaft GLBs.

```sh
kiln meshvent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#9aa4ad` | casing material color in #RRGGBB hex |
| `-fan-angle angle` |  | impeller blade rotation angle in degrees |
| `-grille` | `true` | include front slatted vent grille cover on duct |
| `-height height` |  | unit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | unit length in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-style style` | `duct` | vent style: duct, rooftop, acunit, louver, or turbine |
| `-trim-color color` | `#383e45` | trim and impeller material color in #RRGGBB hex |
| `-width width` |  | unit width in meters (0 uses style default) |

## kiln meshbalcony

Generate modular iron, stone, modern, fireescape, and medieval balcony GLBs.

```sh
kiln meshbalcony [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-corbels` | `true` | include underside wall-support corbels, struts, or knee-braces |
| `-deck-color color` | `#b8b0a2` | deck slab material color in #RRGGBB hex |
| `-depth depth` | `1.1` | balcony depth projection from wall in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` | `#26282b` | railing material color in #RRGGBB hex |
| `-rail-height height` | `1.05` | railing height above deck floor in meters (> 0) |
| `-style style` | `iron` | balcony style: iron, stone, modern, fireescape, or medieval |
| `-width width` | `2.6` | balcony width in meters (> 0) |

## kiln meshstage

Generate procedural concert stage, boxing ring, medieval dais, theater podium, and DJ booth GLBs.

```sh
kiln meshstage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` |  | stage deck/mat color in #RRGGBB hex (empty uses style default) |
| `-depth depth` |  | stage footprint depth in meters (0 uses style default) |
| `-glow-color color` |  | emissive spotlight/neon/accent color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | truss or canopy height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate stage spotlights, neon arches, and LED strips |
| `-o file` |  | output GLB file (required) |
| `-style style` | `concert` | stage style: concert, ring, medieval, podium, or dj |
| `-truss-color color` |  | truss/frame/post color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | stage footprint width in meters (0 uses style default) |

## kiln meshtrack

Generate procedural modular railway track, minecart rail, tramway, buffer stop, and monorail guideway GLBs.

```sh
kiln meshtrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ballast` | `true` | include trapezoidal gravel ballast embankment bed (default true for railroad/bumper, false for others) |
| `-ballast-color color` |  | ballast/slab base color in #RRGGBB hex (empty uses style default) |
| `-curve angle` |  | horizontal bend arc angle in degrees (-90..90) |
| `-gauge gauge` |  | rail gauge spacing in meters (0 uses style default: 1.435 standard, 0.75 minecart, 0.85 monorail) |
| `-glow` | `true` | include emissive alignment guide strips on monorail guideway (default true for monorail, false for others) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6` | track segment arc length in meters (1.0..40.0) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` |  | steel rail base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `railroad` | track style: railroad, minecart, tram, bumper, or monorail |
| `-tie-color color` |  | sleeper/tie or beam base color in #RRGGBB hex (empty uses style default) |

## kiln meshtunnel

Generate procedural modular timber mineshaft, brick sewer, metro tube, highway road, and sci-fi corridor tunnel GLBs.

```sh
kiln meshtunnel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow-color color` |  | emissive light fixture color in #RRGGBB hex (empty uses style default) |
| `-height height` | `3.2` | tunnel interior height along Y in meters (1.8..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6` | tunnel module length along Z in meters (1.0..40.0) |
| `-lit` | `true` | include glowing emissive ceiling or wall light fixtures |
| `-o file` |  | output GLB file (required) |
| `-rib-color color` |  | structural rib/timber/steel color in #RRGGBB hex (empty uses style default) |
| `-ribs ribs` | `4` | number of structural arch or timber support ribs along length (2..12) |
| `-style style` | `mine` | tunnel style: mine, sewer, metro, highway, or scifi |
| `-wall-color color` |  | primary wall/vault base color in #RRGGBB hex (empty uses style default) |
| `-width width` | `3.6` | tunnel interior width along X in meters (1.5..20.0) |

## kiln meshgenerator

Generate a procedural diesel, portable, transformer, steam dynamo, or sci-fi fusion power generator GLB.

```sh
kiln meshgenerator [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional sRGB #RRGGBB override for the painted housing/engine/armor material |
| `-frame-color #RRGGBB` |  | optional sRGB #RRGGBB override for the structural frame/skid/muffler material |
| `-glow-color #RRGGBB` |  | optional sRGB #RRGGBB override for the emissive indicator/worklight/core material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate status LEDs, floodlights, firebox, or fusion energy core |
| `-o file` |  | output GLB file (required) |
| `-scale float` | `1` | overall uniform scale multiplier in \[0.5, 2.0\] |
| `-style string` | `diesel` | generator style: diesel, portable, transformer, steam, or fusion |

## kiln mesharena

Generate a procedural multi-material combat arena GLB (colosseum, bossring, tournament, pit, scifi).

```sh
kiln mesharena [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional trim/canopy/grate/glow sRGB #RRGGBB colour override |
| `-floor-color #RRGGBB` |  | optional combat floor sRGB #RRGGBB colour override |
| `-gates int` | `2` | number of arena entry archways around the perimeter (1..4) |
| `-glow` |  | enable emissive glow on neon rings and floodlights (defaults to true for scifi) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `10` | inner combat floor radius in metres (> 0) |
| `-seed seed` |  | deterministic RNG seed for bossring pillar breakage |
| `-style style` | `colosseum` | arena style: colosseum, bossring, tournament, pit, or scifi |
| `-tiers int` | `5` | number of stepped spectator seating rows (2..10) |
| `-wall-color #RRGGBB` |  | optional bleachers/wall sRGB #RRGGBB colour override |

## kiln meshkiosk

Generate procedural street-vendor kiosks and food stalls (yatai, newsstand, ticket, foodcart, cyberpunk) with awnings, glowing signs/lanterns, and optional customer stools.

```sh
kiln meshkiosk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awning-color #RRGGBB` |  | awning, noren, umbrella, or shutter sRGB #RRGGBB base color (empty uses style default) |
| `-body-color #RRGGBB` |  | booth body sRGB #RRGGBB base color (empty uses style default) |
| `-depth depth` |  | kiosk depth in metres (0 uses style default) |
| `-glow-color #RRGGBB` |  | emissive lantern, marquee, or neon sRGB #RRGGBB base color (empty uses style default) |
| `-height height` |  | kiosk height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate paper lanterns, interior bulb, backlit ads, or neon marquee signs |
| `-o file` |  | output GLB file (required) |
| `-stools` | `true` | add front customer stools along the counter (defaults true for yatai and cyberpunk, false for others unless set) |
| `-style style` | `yatai` | kiosk style: yatai, newsstand, ticket, foodcart, or cyberpunk |
| `-width width` |  | kiosk width in metres (0 uses style default) |

## kiln meshrocket

Generate a procedural multi-material rocket, booster, lander, or missile GLB (retro, orbital, booster, lander, missile).

```sh
kiln meshrocket [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fins int` |  | number of radial fins or landing legs (0 = style default: 3 retro, 4 orbital/booster/lander/missile; otherwise 3..6) |
| `-glow-color #RRGGBB` |  | optional thruster exhaust and viewport emissive sRGB #RRGGBB colour override |
| `-height metres` |  | overall rocket height in metres (0 = style default: 12 retro/booster, 24 orbital, 6.5 lander, 8 missile) |
| `-hull-color #RRGGBB` |  | optional primary fuselage sRGB #RRGGBB colour override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | add glowing emissive thruster exhaust and viewport/porthole glow |
| `-o file` |  | output GLB file (required) |
| `-style style` | `retro` | rocket style: retro, orbital, booster, lander, or missile |
| `-trim-color #RRGGBB` |  | optional fins, foil, or landing-leg sRGB #RRGGBB colour override |

## kiln meshcar

Generate a procedural stylized low-poly vehicle GLB (sedan, sports, suv, police, hovercar).

```sh
kiln meshcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional painted car body sRGB #RRGGBB colour override |
| `-glass-color #RRGGBB` |  | optional tinted cabin glass sRGB #RRGGBB colour override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall vehicle length in metres (0 = realistic ~4.4m style default) |
| `-lit` | `true` | illuminate headlights, taillights, and police lightbar or hover thrusters |
| `-o file` |  | output GLB file (required) |
| `-style style` | `sedan` | vehicle style: sedan, sports, suv, police, or hovercar |
| `-wheel-color #RRGGBB` |  | optional rubber tire sRGB #RRGGBB colour override |

## kiln meshplane

Generate a procedural WWI biplane, WWII prop fighter, supersonic jet, bush seaplane, or commercial airliner GLB.

```sh
kiln meshplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color #RRGGBB` |  | optional sRGB #RRGGBB override for cockpit canopy and windows |
| `-hull-color #RRGGBB` |  | optional sRGB #RRGGBB override for fuselage and wing paint |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate wingtip navigation lights and jet afterburner exhaust glow |
| `-o file` |  | output GLB file (required) |
| `-style string` | `biplane` | aircraft style: biplane, fighter, jet, seaplane, or airliner |
| `-trim-color #RRGGBB` |  | optional sRGB #RRGGBB override for stripes, struts, and trim accents |
| `-wingspan metres` |  | wing tip-to-tip span in metres (0 uses style default: 9.5m biplane/fighter, 12.5m jet/seaplane, 24m airliner) |

## kiln meshtruck

Generate procedural commercial and utility trucks (pickup, semi, dump, military, fire) as multi-material PBR GLB.

```sh
kiln meshtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bed-angle angle` |  | dump bed tilt angle in degrees in \[0, 45\] (used by dump style) |
| `-body-color #RRGGBB` |  | painted cab/body material sRGB #RRGGBB base color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall truck length in metres (0 uses style default: 5.4m pickup, 7.2m semi/dump/military, 8.5m fire) |
| `-lit` | `true` | illuminate headlights, taillights, and fire-truck emergency lightbar |
| `-o file` |  | output GLB file (required) |
| `-style style` | `pickup` | truck style: pickup, semi, dump, military, or fire |
| `-trim-color #RRGGBB` |  | chrome/steel trim material sRGB #RRGGBB base color (empty uses style default) |
| `-wheel-color #RRGGBB` |  | rubber tire material sRGB #RRGGBB base color (empty uses default dark rubber) |

## kiln meshtrain

Generate procedural rail vehicles (steam, boxcar, metro, bullet, tram) with multi-material PBR carbody, bogies, wheels, and optional glowing lights.

```sh
kiln meshtrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | primary carbody sRGB #RRGGBB color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | car length in metres (0 uses style default around 11.0m) |
| `-lit` | `true` | illuminate front headlamp and passenger cabin windows |
| `-o file` |  | output GLB file (required) |
| `-style style` | `steam` | rail vehicle style: steam, boxcar, metro, bullet, or tram |
| `-trim-color #RRGGBB` |  | trim, brass, or livery stripe sRGB #RRGGBB color (empty uses style default) |
| `-wheel-color #RRGGBB` |  | bogie, wheel, and underframe sRGB #RRGGBB color (empty uses style default) |

## kiln meshbus

Generate procedural buses (city, doubledecker, school, coach, shuttle) with multi-material PBR and lit headlights/marquee.

```sh
kiln meshbus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | painted body material sRGB #RRGGBB base color (empty = style default) |
| `-glass-color #RRGGBB` |  | tinted glass material sRGB #RRGGBB base color (empty = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | vehicle length in metres (0 = style default: 11.0 city/coach, 10.0 doubledecker/school, 5.5 shuttle) |
| `-lit` | `true` | illuminate headlights, taillights, and destination marquee |
| `-o file` |  | output GLB file (required) |
| `-style style` | `city` | bus style: city, doubledecker, school, coach, or shuttle |
| `-trim-color #RRGGBB` |  | trim/bumper/rub-rail material sRGB #RRGGBB base color (empty = style default) |

## kiln meshufo

Generate procedural flying saucer, alien scout craft, tripod walker, abduction disk, and mothership GLBs (saucer, scout, abductor, tripod, mothership).

```sh
kiln meshufo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#2d333d` | dark mechanical trim, vents, and strut color in #RRGGBB hex |
| `-beam-height height` | `4.5` | abduction tractor-beam cone height in meters (>= 0) |
| `-dome-color color` | `#3a6b8c` | glossy tinted cupola dome color in #RRGGBB hex |
| `-dome-radius radius` | `1.25` | upper cupola dome radius in meters (> 0) |
| `-glow-color color` | `#48ff9c` | emissive rim lights, visor, tractor beam, and reactor color in #RRGGBB hex |
| `-height height` | `1.35` | overall craft body height in meters (> 0) |
| `-hull-color color` | `#b6c0cc` | brushed metallic alien alloy hull color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-count count` | `3` | number of landing pods, tripod legs, or hangar bays count (2..8) |
| `-lights-count lights` | `12` | number of rim viewport lights (0..64) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `saucer` | UFO preset: saucer, scout, abductor, tripod, or mothership |
| `-radius radius` | `3.2` | outer hull radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `32` | radial lathe segments (8..64) |

## kiln meshbike

Generate procedural bicycle, sportbike, chopper, scooter, and cyberpunk light-cycle GLBs (bicycle, sport, chopper, scooter, lightcycle).

```sh
kiln meshbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | add front wire basket on bicycle or rear delivery box on scooter |
| `-frame-color color` | `#c82b24` | painted frame or fairing color in #RRGGBB hex |
| `-glow-color color` | `#38e8ff` | headlight and neon rim glow color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 uses realistic style default, else 0.4..10.0) |
| `-lit` | `true` | illuminate headlight, taillight, and lightcycle neon wheel rims |
| `-o file` |  | output GLB file (required) |
| `-style style` | `bicycle` | vehicle style: bicycle, sport, chopper, scooter, or lightcycle |
| `-trim-color color` | `#cfd5dc` | chrome rim, fork, and exhaust color in #RRGGBB hex |

## kiln meshcrater

Generate procedural impact crater and caldera terrain-feature GLBs (lunar, meteor, bomb, caldera, alien).

```sh
kiln meshcrater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | ejecta boulder/meteorite/crystal color in #RRGGBB hex (empty = preset default) |
| `-central-peak factor` | `0.35` | central rebound peak factor in \[0, 1\] |
| `-depth depth` | `1.2` | crater basin depth in meters (> 0) |
| `-ejecta boulders` | `18` | number of scattered ejecta boulders or shards (0..200) |
| `-floor-color color` |  | crater floor/puddle/glow color in #RRGGBB hex (empty = preset default) |
| `-ground-color color` |  | outer terrain/regolith color in #RRGGBB hex (empty = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise roughness` | `0.25` | procedural terrain roughness amplitude in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `lunar` | crater preset: lunar, meteor, bomb, caldera, or alien |
| `-radius radius` | `4` | crater rim radius in meters (> 0) |
| `-rim-color color` |  | fractured inner rock/rim color in #RRGGBB hex (empty = preset default) |
| `-rim-height height` | `0.55` | raised rim height in meters (>= 0) |
| `-rings rings` | `24` | radial terrain rings (8..96) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `48` | angular terrain segments (12..128) |

## kiln meshsatellite

Generate procedural orbital satellite, space telescope, CubeSat, weather drum, and deep-space relay GLBs (comms, telescope, cubesat, relay, weather).

```sh
kiln meshsatellite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#2ad8ff` | emissive beacon and sensor lens color in #RRGGBB hex |
| `-body-length length` | `1.8` | main bus length in meters (> 0) |
| `-body-radius radius` | `0.85` | main bus radius in meters (> 0) |
| `-deploy-angle angle` |  | solar wing or door deployment angle in degrees (-90..90) |
| `-dish-radius radius` | `0.75` | primary parabolic dish or sensor radius in meters (> 0) |
| `-foil-color color` | `#d4a234` | gold MLI thermal foil color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#b8c0c8` | brushed aluminum and structural metal color in #RRGGBB hex |
| `-metallic metallic` | `0.78` | base structural metal metallic factor (0.0..1.0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `comms` | satellite preset: comms, telescope, cubesat, relay, or weather |
| `-roughness roughness` | `0.36` | base structural metal roughness (0.04..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna and hardware variation |
| `-segments segments` | `24` | radial curvature segments (8..64) |
| `-solar-color color` | `#182d5a` | photovoltaic solar panel color in #RRGGBB hex |
| `-wing-span span` | `6.4` | overall solar wing or radiator span in meters (> 0) |

## kiln meshvolcano

Generate procedural volcano terrain GLBs (stratovolcano, active, shield, island, obsidian).

```sh
kiln meshvolcano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ash-color color` | `#4a4648` | volcanic ash and scree color in #RRGGBB hex |
| `-base-radius radius` | `20` | outer base radius in meters (> 0) |
| `-crater-depth depth` | `2.8` | summit crater depth in meters (>= 0 and \< height) |
| `-crater-radius radius` | `3.6` | summit crater radius in meters (> 0 and \< base-radius) |
| `-height height` | `12` | summit peak height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lava-color color` | `#ff4d12` | emissive molten lava color in #RRGGBB hex |
| `-lava-flows flows` | `4` | number of radial lava flows or fissures (0..16) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `stratovolcano` | volcano preset: stratovolcano, active, shield, island, or obsidian |
| `-rings rings` | `28` | radial terrain rings (6..128) |
| `-rock-color color` | `#2b292c` | dark basalt rock color in #RRGGBB hex |
| `-roughness-amp amplitude` | `0.65` | procedural terrain roughness amplitude in meters (>= 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `48` | angular segments around the cone (12..128) |
| `-water-color color` | `#144a66` | ocean water ring color in #RRGGBB hex (island preset) |

## kiln meshwaterfall

Generate procedural cliff, tiered, cave, frozen, and arcane waterfall environment GLBs.

```sh
kiln meshwaterfall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.5` | overall front-to-back depth in meters (> 0) |
| `-foam-amount amount` | `0.7` | splash mist and foam amount (0..1) |
| `-foam-color color` | `#e6f2f8` | aerated splash foam and mist color in #RRGGBB hex |
| `-height height` | `6` | overall waterfall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss-color color` | `#3f6b3a` | moss, snow, or arcane rune trim color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pool-radius radius` | `2` | lower plunge pool radius in meters (> 0) |
| `-preset preset` | `cliff` | waterfall preset: cliff, tiered, cave, frozen, or arcane |
| `-rock-color color` | `#464b50` | wet cliff and boulder rock color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for rock and water variation |
| `-segments segments` | `20` | subdivision and radial segments (8..64) |
| `-tiers count` | `3` | cascade step count for tiered waterfalls (1..8) |
| `-water-color color` | `#2c7da0` | flowing water, ice, or mana color in #RRGGBB hex |
| `-width width` | `4.5` | overall cliff and cascade width in meters (> 0) |

## kiln meshcolumns

Generate procedural classical colonnade, ruined portico, gothic cloister, Egyptian hypostyle, and sci-fi pillar array GLBs.

```sh
kiln meshcolumns [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent band, rubble, or emissive light strip color in #RRGGBB hex (empty uses preset default) |
| `-column-height height` | `4.2` | column order height in meters (> 0) |
| `-column-radius radius` | `0.34` | column shaft base radius in meters (> 0) |
| `-count N` | `4` | number of columns in the row N (2..16) |
| `-damage damage` |  | weathering and fracture damage intensity (0..1) |
| `-floor-color color` |  | stylobate, paving, or deck plating color in #RRGGBB hex (empty uses preset default) |
| `-flutes flutes` | `16` | vertical shaft flutes (0 to disable, or 6..32) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `colonnade` | architectural preset: colonnade, ruined, cloister, hypostyle, or scifi |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | radial lathe segments (8..64) |
| `-spacing spacing` | `2.4` | center-to-center column spacing in meters (> 0) |
| `-stone-color color` |  | main shaft stone, marble, or alloy color in #RRGGBB hex (empty uses preset default) |
| `-trim-color color` |  | plinth, capital, entablature, and arch trim color in #RRGGBB hex (empty uses preset default) |

## kiln meshcastle

Generate procedural medieval, fairytale, ruined, kasbah, and dread fortress castle GLBs.

```sh
kiln meshcastle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banner-color color` |  | override banner or dread slit glow color in #RRGGBB hex (empty uses preset palette) |
| `-battlements` | `true` | add crenelated battlements or spikes along parapets |
| `-depth depth` | `18` | outer curtain wall depth along Z in meters (> 0) |
| `-gate-color color` |  | override timber or iron gate color in #RRGGBB hex (empty uses preset palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-height height` | `12` | central keep height in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | castle preset: medieval, fairytale, ruined, kasbah, or dread |
| `-roof-color color` |  | override roof tile or spire color in #RRGGBB hex (empty uses preset palette) |
| `-seed seed` | `1` | deterministic PRNG seed for rubble, banners, and tower variation |
| `-segments segments` | `16` | radial segments for cylindrical towers, domes, and spires (8..64) |
| `-stone-color color` |  | override main masonry color in #RRGGBB hex (empty uses preset palette) |
| `-tower-radius radius` | `2` | corner watchtower base radius in meters (> 0) |
| `-towers towers` | `4` | number of perimeter towers (0..8) |
| `-trim-color color` |  | override trim and molding color in #RRGGBB hex (empty uses preset palette) |
| `-wall-height height` | `5.5` | curtain wall height in meters (> 0) |
| `-width width` | `18` | outer curtain wall width along X in meters (> 0) |

## kiln meshlighthouse

Generate procedural lighthouse landmark GLBs (coastal, stone, harbor, pharos, scifi).

```sh
kiln meshlighthouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-radius radius` | `3.2` | tower base radius in meters (> 0) |
| `-gallery-radius radius` | `2.4` | cantilevered gallery deck radius in meters (> 0) |
| `-height height` | `24` | overall lighthouse height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#ffdf7a` | emissive beacon and lantern color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `coastal` | lighthouse preset: coastal, stone, harbor, pharos, or scifi |
| `-roof-color color` | `#2d5c4e` | roof, cupola, and ironwork color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for architectural variation |
| `-segments segments` | `24` | radial tower segments (8..64) |
| `-stone-color color` | `#787670` | foundation plinth and stone annex color in #RRGGBB hex |
| `-stripe-color color` | `#c42820` | stripe and trim band color in #RRGGBB hex |
| `-stripes count` | `5` | alternating horizontal stripe count (0..24) |
| `-top-radius radius` | `1.8` | tower top radius in meters (> 0) |
| `-tower-color color` | `#e8e6e0` | main tower masonry/metal color in #RRGGBB hex |

## kiln meshobelisk

Generate procedural obelisk, runic monolith, sci-fi alien monolith, ruined monument, and arcane pylon GLBs.

```sh
kiln meshobelisk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-width width` | `1.1` | shaft base width in meters (> 0) |
| `-cap-color color` |  | pyramidion/metal trim color in #RRGGBB hex (default: preset palette) |
| `-damage damage` |  | weathering and fracture damage factor (0..1) |
| `-glow-color color` |  | emissive rune/energy conduit color in #RRGGBB hex (default: preset palette) |
| `-height height` | `6` | overall monument height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pedestal-color color` |  | stepped pedestal/altar base color in #RRGGBB hex (default: preset palette) |
| `-pedestal-height height` | `0.95` | stepped pedestal/altar height in meters (>= 0) |
| `-preset preset` | `egyptian` | obelisk preset: egyptian, runic, scifi, ruined, or pylon |
| `-pyramidion-ratio ratio` | `0.14` | capstone pyramidion height ratio of total height (0.05..0.40) |
| `-rune-bands bands` | `4` | number of carved rune or relief bands along the shaft (0..16) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, rubble, and glyph variation |
| `-stone-color color` |  | main shaft stone/obsidian color in #RRGGBB hex (default: preset palette) |
| `-top-width width` | `0.68` | shaft top width in meters (> 0 and \<= base-width) |

## kiln meshreactor

Generate procedural sci-fi and arcane reactor core GLBs (tokamak, warp, fission, arcane, compact).

```sh
kiln meshreactor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-coils count` | `12` | radial magnet coils, rods, claws, or radiator fins count (4..32) |
| `-core-color color` | `#28d8ff` | emissive plasma, warp, or crystal core color in #RRGGBB hex |
| `-hazard-color color` | `#e6a818` | hazard collar and accent trim color in #RRGGBB hex |
| `-height height` | `3.2` | overall reactor height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#5a6572` | armored chassis color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pipes count` | `6` | coolant manifold pipes, conduits, or siphons count (2..16) |
| `-preset preset` | `tokamak` | reactor preset: tokamak, warp, fission, arcane, or compact |
| `-radius radius` | `1.6` | base horizontal radius in meters (> 0) |
| `-rings rings` | `5` | containment, energy, gimbal, or fuel-cell rings (2..16) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `24` | radial lathe and torus segments (8..64) |
| `-trim-color color` | `#b8783e` | copper/brass coils and coolant pipes color in #RRGGBB hex |

## kiln meshcryopod

Generate procedural sci-fi cryopod, stasis tube, hypersleep chamber, medtank, specimen vat, and drop-pod cryo-capsule GLBs.

```sh
kiln meshcryopod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#f0a824` | warning trim and console accent color in #RRGGBB hex |
| `-chassis-color color` | `#4a5562` | armored alloy shell color in #RRGGBB hex |
| `-fluid-color color` | `#2be4ff` | emissive cryo-fluid and interior glow color in #RRGGBB hex |
| `-glass-color color` | `#8cd4e8` | tinted glass canopy color in #RRGGBB hex |
| `-height height` | `2.35` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.2` | horizontal chamber length in meters (> 0, used by hypersleep) |
| `-lid-open factor` |  | canopy or hatch opening factor in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-pipe-count int` | `4` | number of coolant hoses, neural cables, or thruster vents (0..12) |
| `-preset preset` | `stasis` | cryopod preset: stasis, hypersleep, medtank, specimen, or capsule |
| `-radius radius` | `0.55` | chamber radius / half-width in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bubbles, hoses, and bio-core variation |
| `-segments segments` | `24` | radial subdivision segments (8..64) |

## kiln meshpier

Generate procedural waterfront pier, boardwalk, wharf, boathouse dock, and stone breakwater GLBs (fishing, boardwalk, wharf, boathouse, stone).

```sh
kiln meshpier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `5` | number of structural piling/support bays (2..24) |
| `-deck-height height` | `1.4` | deck surface height above waterline Y=0 in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern-count int` | `2` | number of lanterns, streetlamps, or marker lamps (0..16) |
| `-length length` | `12` | overall pier length in meters (> 0) |
| `-light-color color` |  | emissive lantern, globe, or beacon color in #RRGGBB hex (empty uses preset default) |
| `-metal-color color` |  | iron bollards, cleats, railings, and steel hardware color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-piling-color color` |  | wet lower pilings, braces, or base foundation color in #RRGGBB hex (empty uses preset default) |
| `-piling-depth depth` | `2` | piling or foundation depth below waterline Y=0 in meters (>= 0) |
| `-preset preset` | `fishing` | pier preset: fishing, boardwalk, wharf, boathouse, or stone |
| `-rope-color color` |  | mooring rope, trim, hazard striping, or roof accent color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, piling, and masonry variation |
| `-segments segments` | `12` | radial segments for pilings, bollards, lamps, and beacons (6..48) |
| `-width width` | `3.6` | pier deck width in meters (> 0) |
| `-wood-color color` |  | primary deck, timber, concrete, or stone color in #RRGGBB hex (empty uses preset default) |

## kiln meshaqueduct

Generate procedural Roman stone, ruined, timber flume, industrial steel, and arcane mana aqueduct GLBs.

```sh
kiln meshaqueduct [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bay-span span` | `4.5` | center-to-center bay span in meters (> 0) |
| `-bays bays` | `4` | number of arch or trestle bays (1..16) |
| `-damage intensity` |  | weathering and collapse intensity (0..1) |
| `-height height` | `9` | overall aqueduct height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss-color color` |  | moss, rubble, concrete, or crystal accent color in #RRGGBB hex (defaults to preset palette) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `roman` | aqueduct preset: roman, ruined, flume, industrial, or arcane |
| `-seed seed` | `1` | deterministic PRNG seed for rubble, moss, and wave variation |
| `-segments segments` | `16` | arch and pipe curve segments (6..48) |
| `-stone-color color` |  | main masonry, timber, or steel color in #RRGGBB hex (defaults to preset palette) |
| `-tiers tiers` | `2` | number of arcade or bracing tiers (1..3) |
| `-trim-color color` |  | voussoir, cornice, catwalk, or bronze trim color in #RRGGBB hex (defaults to preset palette) |
| `-water-color color` |  | flowing water or mana stream color in #RRGGBB hex (defaults to preset palette) |
| `-water-level fraction` | `0.72` | channel water or mana fill fraction (0..1; 0 for dry) |
| `-width width` | `2.2` | aqueduct deck width in meters (> 0) |

## kiln meshcanal

Generate procedural modular canal environment GLBs (venetian, amsterdam, lock, japanese, scifi).

```sh
kiln meshcanal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bollards` | `true` | include canal-side bollards, mooring poles, railings, winches, or lanterns |
| `-bridge` | `true` | include spanning arched footbridge, lock service gantry, or overhead pipe conduits |
| `-channel-width width` | `4.8` | inner water channel width in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `12` | canal segment length along Z in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `venetian` | canal preset: venetian, amsterdam, lock, japanese, or scifi |
| `-quay-color color` |  | quay walkway color in #RRGGBB hex (empty uses preset default) |
| `-quay-width width` | `2.4` | walkway width on each canal bank in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, cobble, and wave variation |
| `-segments segments` | `16` | arch, cylinder, and water mesh segments (6..64) |
| `-trim-color color` |  | railing, bollard, bridge, or accent color in #RRGGBB hex (empty uses preset default) |
| `-wall-color color` |  | embankment wall color in #RRGGBB hex (empty uses preset default) |
| `-wall-height height` | `2.2` | embankment wall height from bed to quay in meters (> 0) |
| `-water-color color` |  | canal water or glowing coolant color in #RRGGBB hex (empty uses preset default) |
| `-water-level ratio` | `0.55` | normalized water fill ratio relative to wall-height (0.10..0.95) |

## kiln meshstadium

Generate procedural sports stadium and arena landmark GLBs (football, baseball, athletics, dome, scifi).

```sh
kiln meshstadium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` | `#9ea4ad` | concrete and steel structure color in #RRGGBB hex |
| `-height height` | `32` | overall architectural height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `160` | overall stadium length along X in meters (> 0) |
| `-light-color color` | `#fff4d6` | emissive floodlight, scoreboard, and neon color in #RRGGBB hex |
| `-light-towers count` | `4` | floodlight tower / pylon count (0..8) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `football` | stadium preset: football, baseball, athletics, dome, or scifi |
| `-roof-color color` | `#dde3ea` | roof canopy and dome shell color in #RRGGBB hex |
| `-roof-cover fraction` | `0.65` | roof canopy coverage fraction (0..1) |
| `-seat-color color` | `#1e5aa8` | tiered grandstand seating color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-segments segments` | `48` | circumferential tessellation segments (16..96) |
| `-tiers tiers` | `2` | grandstand seating tiers (1..4) |
| `-turf-color color` | `#2d7a36` | pitch and field turf color in #RRGGBB hex |
| `-width width` | `130` | overall stadium width along Z in meters (> 0) |

## kiln meshtank

Generate procedural armored tank and IFV vehicle GLBs (mbt, ww2, heavy, hover, ifv).

```sh
kiln meshtank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive optics, headlights, and hover-vent color in #RRGGBB hex (empty uses preset default) |
| `-armor-color color` |  | hull and turret armor color in #RRGGBB hex (empty uses preset default) |
| `-barrel-length length` | `4.8` | main cannon length in meters (> 0) |
| `-barrel-pitch angle` | `3` | cannon elevation angle in degrees (-15..45) |
| `-gun-color color` | `#3d4147` | cannon barrel and mechanical hardware color in #RRGGBB hex |
| `-height height` | `2.4` | overall hull-and-turret height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6.8` | hull length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `mbt` | tank preset: mbt, ww2, heavy, hover, or ifv |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `16` | radial segments for wheels, barrels, and domes (8..48) |
| `-track-color color` | `#26282a` | tread, road-wheel, and thruster-cowling color in #RRGGBB hex |
| `-turret-yaw angle` |  | turret rotation angle in degrees |
| `-wheel-count wheels` | `6` | road wheels per side (3..10) |
| `-width width` | `3.6` | overall width in meters (> 0) |

## kiln meshdam

Generate procedural hydroelectric arch, gravity spillway, stone weir, timber crib, and sci-fi hydro-barrier dam GLBs.

```sh
kiln meshdam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` |  | dam wall concrete/stone/timber color in #RRGGBB hex (default depends on preset) |
| `-curvature ratio` | `0.32` | horizontal arch bow ratio (0..1) |
| `-foam-color color` |  | aerated foam or sci-fi emissive accent color in #RRGGBB hex (default depends on preset) |
| `-height height` | `22` | dam wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `arch` | dam preset: arch, gravity, weir, timber, or scifi |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | span/curve tessellation segments (8..64) |
| `-spillways bays` | `3` | number of spillway chutes or sluice bays (1..12) |
| `-steel-color color` |  | sluice gate, railing, and hardware color in #RRGGBB hex (default depends on preset) |
| `-thickness thickness` | `6` | dam crest/wall thickness in meters (> 0) |
| `-water-color color` |  | reservoir and spillway water color in #RRGGBB hex (default depends on preset) |
| `-water-level level` | `0.78` | normalized reservoir level relative to dam height (0.10..0.98) |
| `-width width` | `48` | dam span width in meters (> 0) |

## kiln meshcolosseum

Generate procedural Roman colosseum, ruined arena, Greek theater, tournament tilt-ring, and sci-fi holo-stadium GLBs.

```sh
kiln meshcolosseum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | imperial box, banner, bronze, or neon color in #RRGGBB hex (default depends on preset) |
| `-bays bays` | `28` | radial arcade bays around the perimeter (8..64) |
| `-damage factor` | `0.45` | ruined collapse and rubble factor (0..1) |
| `-height height` | `16` | overall outer wall or roof height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `roman` | colosseum preset: roman, ruined, greek, tournament, or scifi |
| `-radius-x radius` | `28` | outer semi-major radius along X in meters (> 0) |
| `-radius-z radius` | `22` | outer semi-minor radius along Z in meters (> 0) |
| `-sand-color color` |  | arena floor sand/orchestra/energy color in #RRGGBB hex (default depends on preset) |
| `-seat-rows rows` | `10` | interior stepped seating rows (3..24) |
| `-seed seed` | `1` | deterministic variation seed |
| `-stone-color color` |  | outer facade travertine/marble/armor color in #RRGGBB hex (default depends on preset) |
| `-tiers tiers` | `3` | stacked facade tiers (1..5) |
| `-trim-color color` |  | interior seating stone/timber/deck color in #RRGGBB hex (default depends on preset) |

## kiln meshobservatory

Generate procedural astronomical observatory landmark GLBs (modern, victorian, radio, arcane, scifi).

```sh
kiln meshobservatory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | railing, trim, and holographic accent color override in #RRGGBB hex |
| `-base-height height` | `5.5` | base drum or tower height in meters (> 0) |
| `-dome-color color` |  | dome shell or dish color override in #RRGGBB hex |
| `-dome-radius radius` | `4.2` | dome, radio dish, or armillary radius in meters (> 0) |
| `-dome-yaw degrees` | `25` | dome or dish azimuth rotation degrees in \[-360, 360\] |
| `-glass-color color` |  | lens, window, and sensor core color override in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | telescope, truss, and hardware color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `modern` | observatory preset: modern, victorian, radio, arcane, or scifi |
| `-radius radius` | `4.5` | base building radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural variation |
| `-segments segments` | `28` | radial segments (8..64) |
| `-slit-open fraction` | `0.75` | dome shutter slit opening fraction in \[0, 1\] |
| `-telescope-pitch degrees` | `38` | telescope, dish, or emitter elevation degrees in \[0, 85\] |
| `-wall-color color` |  | wall/drum base color override in #RRGGBB hex |

## kiln meshhovercraft

Generate procedural amphibious hovercraft and repulsor skiff GLBs (military, rescue, swamp, ferry, scifi).

```sh
kiln meshhovercraft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim stripe and emissive accent color in #RRGGBB hex (default depends on preset) |
| `-fan-count fans` |  | number of rear propulsion fans or thrusters (1..4, 0 uses preset default) |
| `-glass-color color` |  | tinted cabin glass color in #RRGGBB hex (default depends on preset) |
| `-height height` |  | overall height in meters (0 uses preset default) |
| `-hull-color color` |  | painted hull and superstructure color in #RRGGBB hex (default depends on preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall length in meters (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `military` | hovercraft preset: military, rescue, swamp, ferry, or scifi |
| `-seed seed` | `1` | deterministic PRNG seed for hardware variation |
| `-segments segments` | `24` | radial segments for shrouds and skirt (8..64) |
| `-skirt-color color` |  | pleated rubber skirt color in #RRGGBB hex (default depends on preset) |
| `-skirt-height height` |  | air-cushion skirt height in meters (0 uses preset default) |
| `-width width` |  | overall width in meters (0 uses preset default) |

## kiln meshmech

Generate procedural battle-mech, scout walker, exo-loader, spider-mech, and siege walker GLBs (assault, scout, loader, spider, siege).

```sh
kiln meshmech [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | hazard and insignia trim color in #RRGGBB hex (empty uses preset default) |
| `-arm-length factor` | `1` | arm and weapon-mount length scale factor (0.4..2.5) |
| `-armor-color color` |  | painted armored hull color in #RRGGBB hex (empty uses preset default) |
| `-frame-color color` |  | dark gunmetal frame and barrel color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall mech height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-length factor` | `1` | leg length scale factor (0.4..2.5) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `assault` | mech preset: assault, scout, loader, spider, or siege |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical variation |
| `-segments segments` | `16` | radial segments for cylindrical joints, barrels, and domes (8..48) |
| `-torso-width factor` | `1` | torso width scale factor (0.4..2.5) |
| `-torso-yaw degrees` |  | upper torso or turret yaw degrees around +Y |
| `-visor-color color` |  | cockpit canopy and sensor optic color in #RRGGBB hex (empty uses preset default) |
| `-weapon-scale factor` | `1` | weapon size scale factor (0.3..2.5) |

## kiln meshviaduct

Generate procedural modular viaduct and elevated guideway GLBs (railway, highway, truss, ruined, maglev).

```sh
kiln meshviaduct [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive lamp or maglev track color in #RRGGBB hex (preset default if empty) |
| `-curve-angle angle` |  | total horizontal curve angle in degrees (-120..120) |
| `-damage intensity` |  | weathering and fracture intensity (0..1) |
| `-deck-color color` |  | asphalt, ballast, or composite deck color in #RRGGBB hex (preset default if empty) |
| `-deck-width width` | `8` | deck width in meters (> 0) |
| `-height height` | `16` | viaduct deck height above ground in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | steel rails, trusses, guardrails, and poles color in #RRGGBB hex (preset default if empty) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `railway` | viaduct preset: railway, highway, truss, ruined, or maglev |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `16` | arch and curve tessellation segments (6..48) |
| `-span-length meters` | `14` | length of each span in meters (> 0) |
| `-spans spans` | `3` | number of modular spans (1..12) |
| `-stone-color color` |  | masonry or concrete structure color in #RRGGBB hex (preset default if empty) |

## kiln meshtrebuchet

Generate procedural medieval and fantasy trebuchet siege engine GLBs (counterweight, warwolf, traction, rampart, arcane).

```sh
kiln meshtrebuchet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle degrees` | `25` | throwing arm pose degrees \[-45, 75\] |
| `-height height` | `4.8` | overall frame height in meters \[1.5, 40\] |
| `-iron-color color` |  | forged iron or gilded bronze hardware color in #RRGGBB hex (default depends on preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `5.6` | overall chassis length in meters \[1.5, 40\] |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `counterweight` | trebuchet preset: counterweight, warwolf, traction, rampart, or arcane |
| `-rope-color color` |  | hemp rope sling and cordage color in #RRGGBB hex (default depends on preset) |
| `-seed seed` | `1` | deterministic PRNG seed for stone faceting and detail variation |
| `-segments segments` | `16` | radial segments for wheels, axles, ropes, and projectiles \[6, 48\] |
| `-stone-color color` |  | stone boulder or arcane crystal color in #RRGGBB hex (default depends on preset) |
| `-wheel-radius radius` | `0.55` | transport wheel radius in meters \[0.15, 2.5\] |
| `-width width` | `2.8` | overall frame width in meters \[0.8, 25\] |
| `-wood-color color` |  | timber frame and beam color in #RRGGBB hex (default depends on preset) |

## kiln meshfortress

Generate procedural Vauban star-fort, coastal sea-fort, timber stockade, dwarven stronghold, and sci-fi shield citadel GLBs.

```sh
kiln meshfortress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive brazier, shield-emitter, beacon, or banner color in #RRGGBB hex (default depends on preset) |
| `-bastion-depth depth` | `4.5` | outward bastion projection depth in meters (> 0) |
| `-bastions bastions` | `5` | number of corner bastions or casemate bays (3..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `starfort` | fortress preset: starfort, seafort, stockade, stronghold, or scifi |
| `-radius radius` | `18` | main perimeter radius in meters (> 0) |
| `-roof-color color` |  | roof, turret, and gate color in #RRGGBB hex (default depends on preset) |
| `-seed seed` | `1` | deterministic variation seed |
| `-segments segments` | `16` | radial segments for cylindrical towers, walls, and spires (6..64) |
| `-towers` | `true` | add corner watchtowers, bartizans, or perimeter turret pylons |
| `-trim-color color` |  | rampart deck, courtyard, and trim color in #RRGGBB hex (default depends on preset) |
| `-wall-color color` |  | wall masonry/concrete/timber/alloy color in #RRGGBB hex (default depends on preset) |
| `-wall-height height` | `6` | curtain wall height in meters (> 0) |

## kiln meshcathedral

Generate procedural cathedral and abbey landmark GLBs (gothic, romanesque, byzantine, ruined, sanctum).

```sh
kiln meshcathedral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `6` | number of nave structural bays (2..12) |
| `-buttresses` | `true` | add lateral flying buttresses or wall pilasters |
| `-glass-color color` |  | stained-glass window color in #RRGGBB hex (empty uses preset palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `42` | overall nave length in meters (> 0) |
| `-nave-height height` | `16` | main nave wall height in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `gothic` | cathedral preset: gothic, romanesque, byzantine, ruined, or sanctum |
| `-roof-color color` |  | pitched roof and spire color in #RRGGBB hex (empty uses preset palette) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, rubble, and detail variation |
| `-segments segments` | `16` | radial curve segments for arches, domes, and rose windows (8..48) |
| `-spire-height height` | `38` | tallest spire or dome finial height in meters (>= nave-height) |
| `-stone-color color` |  | masonry stone color in #RRGGBB hex (empty uses preset palette) |
| `-trim-color color` |  | timber door and iron finial color in #RRGGBB hex (empty uses preset palette) |
| `-width width` | `22` | nave and aisle width in meters (> 0) |

## kiln meshfactory

Generate procedural industrial factory landmark GLBs (brick, foundry, assembly, chemical, steampunk).

```sh
kiln meshfactory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | optional emissive furnace glow or beacon color override in #RRGGBB hex |
| `-bays bays` | `5` | structural facade/roof bays along the length (2..12) |
| `-glass-color color` |  | optional skylight and window glazing color override in #RRGGBB hex |
| `-height height` | `9` | main hall wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | main hall length along X in meters (> 0) |
| `-metal-color color` |  | optional steel, pipe, trim, or brass color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `brick` | factory preset: brick, foundry, assembly, chemical, or steampunk |
| `-roof-color color` |  | optional roof or dome color override in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `16` | radial segments for stacks, tanks, pipes, gears, and domes (8..48) |
| `-stack-height height` | `22` | smokestack or column height in meters (> 0) |
| `-stacks int` | `2` | number of smokestacks, exhaust towers, or distillation columns (0..8) |
| `-wall-color color` |  | optional main hall wall color override in #RRGGBB hex |
| `-width width` | `14` | main hall width along Z in meters (> 0) |

## kiln meshshrine

Generate procedural Shinto, wayside, waypoint, forest, and oasis shrine GLBs.

```sh
kiln meshshrine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.6` | overall shrine depth in meters (> 0) |
| `-glow-color color` | `#ffb84d` | emissive lantern, candle, or crystal color in #RRGGBB hex |
| `-height height` | `3.4` | overall shrine height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern-count count` | `2` | flanking lantern, obelisk, or brazier count (0..6) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `shinto` | shrine preset: shinto, wayside, waypoint, forest, or oasis |
| `-roof-color color` | `#3e464f` | roof tile, slate, copper, or moss color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic variation |
| `-segments segments` | `16` | radial cylinder and lathe segments (6..64) |
| `-steps steps` | `3` | foundation or pathway steps count (0..8) |
| `-stone-color color` | `#9a968e` | carved stone or sandstone color in #RRGGBB hex |
| `-width width` | `3.2` | overall shrine width in meters (> 0) |
| `-wood-color color` | `#b83224` | timber, ironwork, or gilded trim color in #RRGGBB hex |

## kiln meshtemple

Generate procedural Greek, Mayan, Egyptian, East Asian, and ruined temple landmark GLBs.

```sh
kiln meshtemple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | altar, brazier, or ornamental accent color in #RRGGBB hex (preset default if empty) |
| `-columns-x N` | `6` | column count across width N (2..16) |
| `-columns-z N` | `10` | column count along length N (2..24) |
| `-damage damage` |  | weathering and ruin damage factor in \[0, 1\] |
| `-height height` | `8` | overall temple height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `16` | temple length along Z in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `greek` | temple preset: greek, mayan, egyptian, asian, or ruined |
| `-roof-color color` |  | roof tile or cap color in #RRGGBB hex (preset default if empty) |
| `-seed seed` | `1` | deterministic PRNG seed for ruin and overgrowth placement |
| `-segments segments` | `16` | radial segments for columns and round details (6..48) |
| `-steps N` | `3` | platform or terrace step count N (1..12) |
| `-stone-color color` |  | masonry stone color in #RRGGBB hex (preset default if empty) |
| `-trim-color color` |  | bronze, gold, lacquer, or moss trim color in #RRGGBB hex (preset default if empty) |
| `-width width` | `10` | temple width along X in meters (> 0) |

## kiln meshhangar

Generate procedural aircraft hangar, military bunker shelter, commercial jet bay, starship dock, and vintage airfield hangar GLBs.

```sh
kiln meshhangar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-door-color color` |  | hangar door color in #RRGGBB hex (default depends on preset) |
| `-door-open fraction` | `0.55` | hangar door opening fraction in \[0, 1\] |
| `-floor-color color` |  | tarmac or landing deck color in #RRGGBB hex (default depends on preset) |
| `-height height` | `9.5` | hangar ridge height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | hangar bay length along Z in meters (> 0) |
| `-light-color color` |  | emissive apron light and window color in #RRGGBB hex (default depends on preset) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `arched` | hangar preset: arched, military, commercial, starship, or vintage |
| `-ribs ribs` | `6` | number of structural arch or truss ribs (3..16) |
| `-seed seed` | `1` | deterministic variation seed |
| `-segments segments` | `16` | arch curve tessellation segments (6..48) |
| `-shell-color color` |  | hangar shell color in #RRGGBB hex (default depends on preset) |
| `-trim-color color` |  | structural rib, guide line, and trim color in #RRGGBB hex (default depends on preset) |
| `-width width` | `20` | hangar span width along X in meters (> 0) |

## kiln meshhelipad

Generate procedural helipad and VTOL landing pad GLBs (rooftop, offshore, hospital, military, scifi).

```sh
kiln meshhelipad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` | `#4c5259` | landing deck surface color in #RRGGBB hex |
| `-deck-height height` | `1.8` | landing deck elevation height above ground in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#28e070` | emissive perimeter beacon and hologram color in #RRGGBB hex |
| `-light-count count` | `8` | perimeter beacon count (0..64) |
| `-marking-color color` | `#e6b81c` | painted H-marking and aiming circle color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `rooftop` | helipad preset: rooftop, offshore, hospital, military, or scifi |
| `-radius radius` | `7.5` | landing pad outer radius in meters (> 0) |
| `-safety-net` | `true` | add perimeter safety net frame, railings, sandbag wall, or blast deflectors |
| `-seed seed` | `1` | deterministic PRNG seed for wind direction and prop variation |
| `-segments segments` | `24` | radial segments for circular curves and poles (6..64) |
| `-steel-color color` | `#606a73` | structural steel truss and frame color in #RRGGBB hex |
| `-windsock` | `true` | add windsock pole or atmospheric sensor mast |

## kiln meshwarehouse

Generate procedural industrial logistics, brick harbor, Quonset, sawtooth, and sci-fi cargo warehouse GLBs.

```sh
kiln meshwarehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | bollard, skylight, and status light color in #RRGGBB hex (defaults to preset palette) |
| `-dock-bays bays` | `3` | number of loading or freight bays (1..12) |
| `-door-color color` |  | bay door and shutter color in #RRGGBB hex (defaults to preset palette) |
| `-door-open fraction` |  | bay door open fraction (0..1) |
| `-height height` | `7` | main wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | building length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `logistics` | warehouse preset: logistics, brick, quonset, sawtooth, or scifi |
| `-roof-color color` |  | roof and rooftop unit color in #RRGGBB hex (defaults to preset palette) |
| `-roof-pitch angle` | `22` | roof pitch angle in degrees (5..60) |
| `-seed seed` | `1` | deterministic PRNG seed for rooftop and hardware layout variation |
| `-segments segments` | `24` | curved and cylindrical segments (8..64) |
| `-trim-color color` |  | dock, structural steel, and trim color in #RRGGBB hex (defaults to preset palette) |
| `-wall-color color` |  | exterior wall color in #RRGGBB hex (defaults to preset palette) |
| `-width width` | `14` | building width along Z in meters (> 0) |

## kiln meshrefinery

Generate procedural industrial refinery GLBs (petrochem, offshore, scifi, smelter, rusted).

```sh
kiln meshrefinery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | safety rail and accent color in #RRGGBB hex (empty uses preset default) |
| `-flame-color color` |  | emissive flare, plasma, or beacon color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `28` | overall X footprint length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pipe-color color` |  | manifold piping color in #RRGGBB hex (empty uses preset default) |
| `-pipe-count pipes` | `5` | number of parallel manifold pipes (1..12) |
| `-preset preset` | `petrochem` | refinery preset: petrochem, offshore, scifi, smelter, or rusted |
| `-seed seed` | `1` | deterministic PRNG seed for layout and detail variation |
| `-segments segments` | `20` | radial curve segments (8..64) |
| `-steel-color color` |  | structural steel color in #RRGGBB hex (empty uses preset default) |
| `-tank-color color` |  | storage tank color in #RRGGBB hex (empty uses preset default) |
| `-tanks tanks` | `3` | number of storage tanks or silos (1..8) |
| `-tower-height height` | `24` | tallest tower or flare stack height in meters (> 0) |
| `-towers towers` | `3` | number of cracking or scrubber towers (1..8) |
| `-width width` | `18` | overall Z footprint width in meters (> 0) |

## kiln meshpowerplant

Generate procedural power plant landmark GLBs (nuclear, thermal, geothermal, solar, fusion).

```sh
kiln meshpowerplant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` |  | concrete or brick base color in #RRGGBB hex (default depends on preset) |
| `-glow-color color` |  | emissive beacon, solar receiver, or plasma color in #RRGGBB hex (default depends on preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `84` | station footprint length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `nuclear` | power plant preset: nuclear, thermal, geothermal, solar, or fusion |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `28` | radial lathe segments for towers, domes, and stacks (12..64) |
| `-stacks stacks` | `2` | number of exhaust stacks, fan cells offset, or switchyard pylons (1..4) |
| `-steel-color color` |  | industrial steel cladding and pipe color in #RRGGBB hex (default depends on preset) |
| `-tower-height height` | `48` | primary tower or stack height in meters (> 0) |
| `-towers towers` | `2` | number of primary cooling towers, drums, tanks, or plasma conduits (1..4) |
| `-trim-color color` |  | structural trim, louver, and mirror color in #RRGGBB hex (default depends on preset) |
| `-warning-color color` |  | aviation warning stripe and insulator color in #RRGGBB hex (default depends on preset) |
| `-width width` | `56` | station footprint width along Z in meters (> 0) |

## kiln meshgraveyard

Generate procedural graveyard environment diorama GLBs (gothic, medieval, haunted, japanese, memorial).

```sh
kiln meshgraveyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `12` | plot depth along Z in meters (4..60) |
| `-fence` | `true` | include perimeter wall or wrought-iron fence |
| `-gate` | `true` | include front entrance gate or archway |
| `-glow-color color` |  | emissive lantern and brazier glow color in #RRGGBB hex (default per preset) |
| `-graves graves` | `12` | number of graves or headstone plots (2..64) |
| `-ground-color color` |  | earth, turf, or gravel ground color in #RRGGBB hex (default per preset) |
| `-iron-color color` |  | wrought-iron fence, gate, and hardware color in #RRGGBB hex (default per preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leaning factor` | `0.35` | headstone weathering tilt factor (0..1) |
| `-moss-color color` |  | moss and turf accent color in #RRGGBB hex (default per preset) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `gothic` | graveyard preset: gothic, medieval, haunted, japanese, or memorial |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `12` | radial and curve segments (6..32) |
| `-stone-color color` |  | headstone and monument stone color in #RRGGBB hex (default per preset) |
| `-width width` | `12` | plot width along X in meters (4..60) |

## kiln meshspaceport

Generate procedural sci-fi spaceport landmark GLBs (terminal, frontier, military, orbital, lunar).

```sh
kiln meshspaceport [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include emissive approach chevrons, floodlights, holo guide rings, and warning beacons |
| `-blast-shields` | `true` | include blast deflectors, pit baffles, trenches, bumper shields, or regolith berms |
| `-concrete-color color` |  | landing pad concrete/regolith color in #RRGGBB hex (empty uses preset default) |
| `-glow-color color` |  | emissive beacon and approach light color in #RRGGBB hex (empty uses preset default) |
| `-hull-color color` |  | terminal/hull plating color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pad-height height` | `1.2` | landing pad elevation height in meters (> 0) |
| `-preset preset` | `terminal` | spaceport preset: terminal, frontier, military, orbital, or lunar |
| `-radius radius` | `12` | landing pad or docking bay radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and hardware variation |
| `-segments segments` | `24` | radial segments for cylindrical and dome geometry (8..64) |
| `-tower-height height` | `14` | control spire, gantry, or comms tower height in meters (> 0) |
| `-trim-color color` |  | blast deflector and steel truss color in #RRGGBB hex (empty uses preset default) |

## kiln meshdungeon

Generate procedural modular RPG dungeon room and corridor GLBs (corridor, hall, prison, flooded, obsidian).

```sh
kiln meshdungeon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `3` | architectural structural bays along length (1..12) |
| `-floor-color color` | `#434240` | flagstone or basalt floor color in #RRGGBB hex |
| `-glow-color color` | `#ff7420` | emissive torch flame and lava channel color in #RRGGBB hex |
| `-height height` | `4` | vaulted ceiling apex height in meters (> 0) |
| `-iron-color color` | `#2a2d32` | forged iron bars, sconces, and hardware color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8` | room or corridor length along Z in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pillars` | `true` | add structural pilasters, stone pillars, or basalt columns |
| `-preset preset` | `corridor` | dungeon preset: corridor, hall, prison, flooded, or obsidian |
| `-seed seed` | `1` | deterministic PRNG seed for stone and prop variation |
| `-segments segments` | `12` | arch and radial curve segments (6..48) |
| `-stone-color color` | `#5c5a57` | dungeon stone block and arch color in #RRGGBB hex |
| `-torches` | `true` | add wall-mounted iron torch sconces or hanging braziers |
| `-water-color color` | `#24423b` | glossy murky water basin color in #RRGGBB hex |
| `-width width` | `4.4` | room or corridor width along X in meters (> 0) |

## kiln meshmausoleum

Generate procedural mausoleum and crypt landmark GLBs (classical, gothic, egyptian, rotunda, ruined).

```sh
kiln meshmausoleum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim, gold, moss, or plinth color in #RRGGBB hex (preset default when empty) |
| `-columns columns` | `4` | portico or colonnade columns count (2..16) |
| `-depth depth` | `7.2` | overall footprint depth in meters (> 0) |
| `-door-open fraction` |  | crypt door opening fraction (0..1) |
| `-glow-color color` |  | emissive interior or stained-glass color in #RRGGBB hex (preset default when empty) |
| `-height height` | `5.4` | overall landmark height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | crypt door and ironwork color in #RRGGBB hex (preset default when empty) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `classical` | mausoleum preset: classical, gothic, egyptian, rotunda, or ruined |
| `-roof-color color` |  | roof or dome color in #RRGGBB hex (preset default when empty) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and variation |
| `-segments segments` | `16` | radial and arch curve segments (6..48) |
| `-steps steps` | `3` | stepped plinth steps count (1..8) |
| `-stone-color color` |  | primary masonry color in #RRGGBB hex (preset default when empty) |
| `-width width` | `5.6` | overall footprint width in meters (> 0) |

## kiln meshsewer

Generate procedural modular sewer tunnel and chamber GLBs (victorian, culvert, junction, industrial, catacomb).

```sh
kiln meshsewer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel-width width` | `1.8` | central drainage channel width in meters (>= 0, \< 0.85\*width) |
| `-grates` | `true` | include barred iron grates, portcullis, and floor drainage grates |
| `-height height` | `3.8` | interior crown height along Y in meters (>= 1.8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamps` | `true` | include emissive cage lamps, fluorescent fixtures, or wall torches |
| `-length length` | `8` | tunnel or chamber length along Z in meters (>= 1.5) |
| `-light-color color` |  | emissive lamp or torch color in #RRGGBB hex (empty uses preset default) |
| `-metal-color color` |  | rusted iron pipe, ladder, and grate color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `victorian` | sewer preset: victorian, culvert, junction, industrial, or catacomb |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and prop variation |
| `-segments segments` | `20` | arch and pipe curve tessellation segments (8..64) |
| `-walkway-color color` |  | damp stone or grated walkway color in #RRGGBB hex (empty uses preset default) |
| `-wall-color color` |  | brick, concrete, or stone vault color in #RRGGBB hex (empty uses preset default) |
| `-water-color color` |  | murky sewer water color in #RRGGBB hex (empty uses preset default) |
| `-water-level ratio` | `0.55` | effluent water fill ratio in \[0, 1\] (0 omits water) |
| `-width width` | `4.8` | interior width along X in meters (>= 1.8) |

## kiln meshcatwalk

Generate procedural modular industrial and sci-fi catwalk GLBs (straight, junction, suspended, refinery, scifi).

```sh
kiln meshcatwalk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#28d8ff` | emissive strip light and warning beacon color in #RRGGBB hex |
| `-bays bays` | `3` | number of structural span bays (1..16) |
| `-deck-height elevation` | `3` | walkway deck elevation above ground in meters (> 0) |
| `-grate-color color` | `#262b31` | anti-slip grating deck color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` |  | add a caged vertical steel access ladder |
| `-length length` | `4` | catwalk span length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `straight` | catwalk preset: straight, junction, suspended, refinery, or scifi |
| `-rail-color color` | `#e2b422` | safety handrail, kickplate, and balustrade color in #RRGGBB hex |
| `-rail-height height` | `1.1` | safety handrail height above deck in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware orientation variation |
| `-segments segments` | `12` | radial tube segments for handrails, rods, and beacons (6..32) |
| `-stairs` |  | add a descending steel access stair flight |
| `-steel-color color` | `#4c5560` | structural steel I-beam and column color in #RRGGBB hex |
| `-width width` | `1.4` | walkway deck width in meters (> 0) |

## kiln meshmonastery

Generate procedural monastery landmark GLBs (abbey, tibetan, zen, meteora, ruined).

```sh
kiln meshmonastery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | courtyard, moss, bell, and finial accent color in #RRGGBB hex (default: preset palette) |
| `-bays bays` | `5` | architectural bays or arches per facade (2..10) |
| `-depth depth` | `18` | compound footprint depth in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `abbey` | monastery preset: abbey, tibetan, zen, meteora, or ruined |
| `-roof-color color` |  | roof tile, slate, or gold color in #RRGGBB hex (default: preset palette) |
| `-roof-pitch degrees` | `32` | roof pitch degrees (10..60) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and silhouette variation |
| `-segments segments` | `16` | radial segments for columns, domes, lanterns, and crags (8..48) |
| `-tower-height height` | `14.5` | bell tower, sanctuary, or dome height in meters (> 0) |
| `-trim-color color` |  | stone trim, cornice, or crag color in #RRGGBB hex (default: preset palette) |
| `-wall-color color` |  | primary masonry or whitewash wall color in #RRGGBB hex (default: preset palette) |
| `-wall-height height` | `4.6` | main cloister or hall height in meters (> 0) |
| `-width width` | `18` | compound footprint width in meters (> 0) |
| `-wood-color color` |  | carved timber balcony, door, and column color in #RRGGBB hex (default: preset palette) |

## kiln meshmosque

Generate procedural mosque landmark GLBs (ottoman, persian, moorish, mughal, sahel).

```sh
kiln meshmosque [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `16` | prayer hall depth in meters (> 0) |
| `-dome-color color` |  | dome or roof color in #RRGGBB hex (preset default when empty) |
| `-dome-radius radius` | `4.8` | central dome radius in meters (> 0) |
| `-gold-color color` |  | gilded brass finial and lantern color in #RRGGBB hex (preset default when empty) |
| `-hall-height height` | `8.5` | prayer hall wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-minaret-height height` | `22` | minaret tower height in meters (> 0) |
| `-minarets towers` | `4` | number of minaret towers (0..4) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `ottoman` | architectural preset: ottoman, persian, moorish, mughal, or sahel |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-segments segments` | `20` | radial mesh segments (8..48) |
| `-tile-color color` |  | glazed tile or inlay accent color in #RRGGBB hex (preset default when empty) |
| `-trim-color color` |  | carved timber and arch trim color in #RRGGBB hex (preset default when empty) |
| `-wall-color color` |  | wall masonry/marble/adobe color in #RRGGBB hex (preset default when empty) |
| `-width width` | `16` | prayer hall width in meters (> 0) |

## kiln meshairfield

Generate procedural airfield runway, ATC tower, and airstrip environment GLBs (modern, ww2, desert, carrier, bush).

```sh
kiln meshairfield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asphalt-color color` | `#2d3138` | runway deck color in #RRGGBB hex |
| `-glass-color color` | `#4a7c9b` | tinted control-cab glass color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#ffaa33` | emissive runway edge and strobe light color in #RRGGBB hex |
| `-light-pairs pairs` | `6` | number of runway edge light pairs (0..24) |
| `-marking-color color` | `#e8e6de` | painted runway markings color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `modern` | airfield preset: modern, ww2, desert, carrier, or bush |
| `-runway-length length` | `36` | runway strip length in meters (> 0) |
| `-runway-width width` | `10` | runway strip width in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle environment variation |
| `-segments segments` | `16` | radial segments for cylindrical and domed geometry (8..48) |
| `-tower-color color` | `#9aa0a8` | ATC tower and structure color in #RRGGBB hex |
| `-tower-height height` | `9.5` | control tower or main mast height in meters (> 0) |
| `-windsock` | `true` | include windsock mast and segmented fabric cone |

## kiln meshcrypt

Generate procedural vaulted stone crypt, royal tomb, ossuary, pharaoh burial chamber, and barrow GLBs.

```sh
kiln meshcrypt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candles` | `true` | include emissive candle clusters, soul-flame braziers, or mist orbs |
| `-glow-color color` |  | emissive flame, soul-fire, or mist color in #RRGGBB hex (default: preset palette) |
| `-gold-color color` |  | gilded ornament, urn, and trim color in #RRGGBB hex (default: preset palette) |
| `-height height` | `4.6` | chamber height along Y in meters (1.5..40) |
| `-iron-color color` |  | wrought-iron gate, brazier, and chain color in #RRGGBB hex (default: preset palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `9` | chamber length along Z in meters (1.5..40) |
| `-niches niches` | `3` | burial wall niches per side (0..8) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `catacomb` | crypt preset: catacomb, royal, ossuary, pharaoh, or barrow |
| `-sarcophagus` | `true` | include central sarcophagus, knight tomb, or altar centerpiece |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and prop variation |
| `-segments segments` | `16` | arch and column radial segments (6..48) |
| `-stone-color color` |  | primary stone vault and wall color in #RRGGBB hex (default: preset palette) |
| `-trim-color color` |  | carved marble, sandstone, and sarcophagus color in #RRGGBB hex (default: preset palette) |
| `-width width` | `6` | chamber width along X in meters (1.5..40) |

## kiln meshjetty

Generate procedural coastal jetty and breakwater GLBs (breakwater, marsh, tetrapod, tropical, pontoon).

```sh
kiln meshjetty [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armor-count int` | `24` | number of armor boulders, tetrapods, bents, or flotation drums (0..200) |
| `-concrete-color color` | `#9e9b93` | concrete mole, promenade, and tetrapod color in #RRGGBB hex |
| `-height height` | `2.2` | deck height above waterline/seabed in meters (0.5..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns int` | `4` | number of beacon, lantern, or power-pedestal light fixtures (0..40) |
| `-length length` | `18` | overall jetty length in meters (4..120) |
| `-light-color color` | `#ffb95a` | emissive beacon and resort lantern color in #RRGGBB hex |
| `-metal-color color` | `#4b5358` | rusted iron and steel hardware color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `breakwater` | jetty preset: breakwater, marsh, tetrapod, tropical, or pontoon |
| `-seed seed` | `1` | deterministic PRNG seed for rock, plank, and layout variation |
| `-segments segments` | `12` | radial segments for pilings, boulders, tetrapods, and drums (6..32) |
| `-stone-color color` | `#7c7d78` | granite riprap boulder and footing color in #RRGGBB hex |
| `-width width` | `3.6` | walkway deck width in meters (1..24) |
| `-wood-color color` | `#8b623f` | weathered timber, teak, and thatch color in #RRGGBB hex |

## kiln meshlaunchsite

Generate procedural rocket launchsite megastructure GLBs (orbital, silo, seaplatform, massdriver, retro).

```sh
kiln meshlaunchsite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` | `#8a8d91` | reinforced concrete pad and bunker color in #RRGGBB hex |
| `-door-open fraction` | `0.45` | blast door slide, swing-arm retraction, or sled fraction (0..1) |
| `-glow-color color` | `#38d8ff` | emissive beacon, floodlight, and accelerator coil color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-masts masts` | `4` | number of perimeter lightning or floodlight masts (0..12) |
| `-o file` |  | output GLB file (required) |
| `-pad-radius radius` | `18` | overall launchpad base radius in meters (> 0) |
| `-preset preset` | `orbital` | launchsite preset: orbital, silo, seaplatform, massdriver, or retro |
| `-seed seed` | `1` | deterministic PRNG seed for layout variation |
| `-segments segments` | `20` | radial cylinder and sphere segments (8..64) |
| `-steel-color color` | `#b83a2b` | painted steel tower, truss, and blast-door color in #RRGGBB hex |
| `-swing-arms coils` | `4` | number of umbilical swing arms, service platforms, or accelerator coils (0..12) |
| `-tank-color color` | `#e6e9ec` | cryogenic tank, dome, and crew walkway color in #RRGGBB hex |
| `-tower-height height` | `32` | umbilical tower, crane, or railgun ramp height in meters (> 0) |
| `-warning-color color` | `#e8a820` | hazard bollard, stripe, and clamp color in #RRGGBB hex |

## kiln meshtavern

Generate procedural fantasy tavern, Viking mead hall, frontier saloon, pirate rum-inn, and Japanese izakaya GLBs.

```sh
kiln meshtavern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include stone chimney stack, smoke louver, or exhaust flue |
| `-glass-color color` |  | window/lantern glass color in #RRGGBB hex (empty = preset default) |
| `-glow-color color` |  | emissive window/lantern glow color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | wall height to eaves in meters (0 = preset default; 2.4..16) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | building length along X in meters (0 = preset default; 4..32) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | tavern preset: medieval, nordic, saloon, pirate, or izakaya |
| `-roof-color color` |  | roof shingle/tile color in #RRGGBB hex (empty = preset default) |
| `-roof-pitch degrees` |  | roof slope degrees (0 = preset default; 15..65) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and timber variation |
| `-segments segments` | `16` | radial segments for barrels, lanterns, and pilings (8..48) |
| `-sign` | `true` | include hanging tavern sign, saloon fascia, or noren signage |
| `-stories stories` |  | number of stories (0 = preset default; 1..3) |
| `-timber-color color` |  | timber framing color in #RRGGBB hex (empty = preset default) |
| `-wall-color color` |  | wall material color in #RRGGBB hex (empty = preset default) |
| `-width width` |  | building width along Z in meters (0 = preset default; 3.5..24) |

## kiln meshferriswheel

Generate procedural carnival, observation, vintage Victorian, abandoned Pripyat, and cyberpunk neon Ferris wheel GLBs.

```sh
kiln meshferriswheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` |  | boarding deck, stairs, and foundation color in #RRGGBB hex (empty uses preset default) |
| `-frame-color color` |  | support A-frame or pylon color in #RRGGBB hex (empty uses preset default) |
| `-gondola-color color` |  | primary gondola or capsule color in #RRGGBB hex (empty uses preset default) |
| `-gondolas gondolas` |  | number of passenger gondolas or capsules (0 uses preset default; otherwise 4..48) |
| `-hub-height height` |  | wheel hub axle height above ground in meters (0 uses preset default; otherwise >= radius+1.5 and \<= 100.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | marquee bulb, starburst, or neon LED color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `carnival` | Ferris wheel preset: carnival, observation, vintage, abandoned, or cyberpunk |
| `-radius radius` |  | outer wheel radius in meters (0 uses preset default; otherwise 3.0..80.0) |
| `-rim-color color` |  | wheel rim and spoke color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and variation |
| `-segments segments` | `14` | tubular and curved radial segments (8..32) |
| `-spokes spokes` |  | number of radial spokes per wheel face (0 uses preset default; otherwise 4..48) |
| `-wheel-angle angle` |  | initial wheel rotation angle in degrees (gondolas stay gravity-aligned) |

## kiln meshcinema

Generate procedural urban cinema and movie theater GLBs (artdeco, drivein, multiplex, indie, cyberpunk).

```sh
kiln meshcinema [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-height height` | `6.5` | vertical neon blade sign height in meters (>= 0) |
| `-depth depth` | `12` | building or lot depth in meters (> 0) |
| `-glass-color color` |  | tinted lobby and atrium glass color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `10` | main facade or screen height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-marquee-color color` |  | marquee or canopy color in #RRGGBB hex (empty uses preset default) |
| `-marquee-depth depth` | `2.6` | cantilevered marquee or canopy depth in meters (> 0) |
| `-neon-color color` |  | emissive neon, bulb, and screen color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-posters count` | `4` | number of movie poster lightboxes or speaker pairs count (0..12) |
| `-preset preset` | `artdeco` | cinema preset: artdeco, drivein, multiplex, indie, or cyberpunk |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-segments segments` | `16` | curved atrium, LED wall, and cylindrical segments (6..48) |
| `-trim-color color` |  | architectural trim and frame color in #RRGGBB hex (empty uses preset default) |
| `-wall-color color` |  | facade wall color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `14` | building or screen width in meters (> 0) |

## kiln meshcircus

Generate procedural circus tent and pavilion GLB landmarks (bigtop, twinpole, royal, haunted, bazaar).

```sh
kiln meshcircus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-guy-ropes` | `true` | add perimeter guy-ropes and ground stakes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | emissive carnival bulb or lantern color in #RRGGBB hex (default per preset) |
| `-o file` |  | output GLB file (required) |
| `-peak-height height` | `8.5` | roof peak height in meters (> wall-height) |
| `-pole-color color` |  | timber or metal pole and stake color in #RRGGBB hex (default per preset) |
| `-poles poles` | `12` | perimeter support poles count (4..32) |
| `-preset preset` | `bigtop` | tent preset: bigtop, twinpole, royal, haunted, or bazaar |
| `-radius radius` | `6` | tent base radius in meters (> 0) |
| `-rope-color color` |  | guy-rope, braid, and hardware color in #RRGGBB hex (default per preset) |
| `-seed seed` | `1` | deterministic PRNG seed for flag, lantern, and lean variation |
| `-segments segments` | `32` | radial and roof curve segments (8..64) |
| `-stripe-a-color color` |  | primary canvas stripe color in #RRGGBB hex (default per preset) |
| `-stripe-b-color color` |  | secondary canvas stripe color in #RRGGBB hex (default per preset) |
| `-stripes stripes` | `16` | alternating fabric stripes around perimeter (4..64) |
| `-wall-height height` | `3.2` | side wall eave height in meters (> 0) |

## kiln meshlibrary

Generate procedural Beaux-Arts, Gothic, arcane, modern, and Victorian reading-room library GLBs.

```sh
kiln meshlibrary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | lamp/rune/banker-shade emissive accent color in #RRGGBB hex (empty uses preset default) |
| `-columns columns` | `6` | portico/colonnade/buttress/gallery columns count (2..16) |
| `-glass-color color` |  | window/curtain-glass/skylight color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `10.5` | overall main wall height in meters (> 0; defaults to preset size when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | overall X-axis length in meters (> 0; defaults to preset size when unset) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `classical` | library preset: classical, gothic, arcane, modern, or readingroom |
| `-roof-color color` |  | copper/slate roof and dome base color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural and book-row variation |
| `-segments segments` | `20` | radial segments for domes, columns, arches, and lamps (8..64) |
| `-shelves shelves` | `5` | bookshelf tiers or timber louver density shelves (2..12) |
| `-steps steps` | `6` | entry staircase or terrace steps count (1..20) |
| `-stone-color color` |  | limestone/concrete/masonry base color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `16` | overall Z-axis width in meters (> 0; defaults to preset size when unset) |
| `-wood-color color` |  | oak/mahogany/timber base color in #RRGGBB hex (empty uses preset default) |

## kiln meshbank

Generate procedural bank building and vault chamber GLBs (classical, frontier, artdeco, vault, cyberpunk).

```sh
kiln meshbank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive ticker/status or boardwalk accent color in #RRGGBB hex (empty uses preset default) |
| `-columns count` | `6` | column, fin, or vault locking-bolt count (2..16; uses preset default when unset) |
| `-depth depth` | `12` | overall building depth in meters (> 0; uses preset default when unset) |
| `-glass-color color` |  | tinted window and atrium glass color in #RRGGBB hex (empty uses preset default) |
| `-gold-color color` |  | gilded brass trim and medallion color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `10.5` | overall building height in meters (> 0; uses preset default when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | brushed steel/bronze/tin hardware color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `classical` | bank preset: classical, frontier, artdeco, vault, or cyberpunk |
| `-seed seed` | `1` | deterministic PRNG seed for architectural detail variation |
| `-segments segments` | `24` | radial curve segments for columns, arches, and vault door (8..64) |
| `-steps steps` | `5` | entry stair steps (1..12; uses preset default when unset) |
| `-stone-color color` |  | stone/brick/concrete structure color in #RRGGBB hex (empty uses preset default) |
| `-vault-open fraction` |  | vault door swing fraction in \[0, 1\] (0=closed, 1=open) |
| `-width width` | `16` | overall building width in meters (> 0; uses preset default when unset) |

## kiln meshfirestation

Generate procedural urban brick, modern municipal, rural volunteer, airport ARFF, and Victorian fire station GLBs.

```sh
kiln meshfirestation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `2` | number of apparatus bays (1..6; uses preset default when unset) |
| `-depth depth` | `12` | overall building depth in meters (> 0; uses preset default when unset) |
| `-door-color color` |  | apparatus bay door and accent color in #RRGGBB hex (empty uses preset default) |
| `-door-open fraction` | `0.25` | apparatus bay door open fraction (0..1) |
| `-height height` | `8.2` | main building body height in meters (> 0; uses preset default when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | emissive bay beacon and light color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `brick` | fire station preset: brick, modern, rural, airport, or victorian |
| `-roof-color color` |  | roof and apron color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural detail variation |
| `-segments segments` | `16` | curve and radial detail segments (6..48) |
| `-tower-height height` | `14.5` | hose/training/watch tower or siren pole height in meters (>= 0; uses preset default when unset) |
| `-trim-color color` |  | stone, terracotta, or steel trim color in #RRGGBB hex (empty uses preset default) |
| `-wall-color color` |  | exterior wall material color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `14` | overall building width in meters (> 0; uses preset default when unset) |

## kiln meshbazaar

Generate procedural bazaar and market-street GLB environment kits (souk, medieval, nightmarket, moroccan, cyberpunk).

```sh
kiln meshbazaar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awning-a-color color` |  | primary awning/canopy color in #RRGGBB hex (empty uses preset default) |
| `-awning-b-color color` |  | secondary awning/accent color in #RRGGBB hex (empty uses preset default) |
| `-awnings` | `true` | include overhead draped canopies, pitched awnings, or rain canopies |
| `-height height` | `4.2` | overall arcade/canopy height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | include emissive hanging lanterns or neon signboards |
| `-length length` | `12` | bazaar street length in meters (> 0) |
| `-light-color color` |  | emissive lantern/neon glow color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `souk` | bazaar preset: souk, medieval, nightmarket, moroccan, or cyberpunk |
| `-seed seed` | `1` | deterministic PRNG seed for stall prop and canopy variation |
| `-segments segments` | `12` | arch, curve, and cylindrical segments (6..32) |
| `-stalls bays` | `4` | number of merchant stall bays per side (1..12) |
| `-wall-color color` |  | wall/paving base color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `6.4` | overall bazaar width in meters (> 0) |
| `-wood-color color` |  | timber/crate base color in #RRGGBB hex (empty uses preset default) |

## kiln meshprison

Generate procedural prison compound, cellblock, Alcatraz, sheriff jail, and sci-fi detention GLBs.

```sh
kiln meshprison [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells cells` | `6` | number of prison cells per row or bay (1..24) |
| `-concrete-color color` | `#8b8d89` | concrete, stone, or timber wall color in #RRGGBB hex |
| `-glass-color color` | `#2d4a5c` | watchtower and booth glazing color in #RRGGBB hex |
| `-height height` | `8.5` | overall structure height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | overall compound or building length along X in meters (> 0) |
| `-light-color color` | `#ffcf70` | emissive searchlight, lamp, or laser-grid color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `compound` | prison preset: compound, cellblock, alcatraz, sheriff, or scifi |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-segments segments` | `16` | radial segments for cylindrical and curved elements (6..48) |
| `-steel-color color` | `#32373d` | forged steel bars, catwalk, and gate color in #RRGGBB hex |
| `-tiers tiers` | `2` | number of stacked cellblock tiers (1..4) |
| `-towers towers` | `4` | number of guard watchtowers or security towers (0..8) |
| `-width width` | `18` | overall compound or building width along Z in meters (> 0) |
| `-wire-color color` | `#8c949c` | razor-wire, trim, and hardware color in #RRGGBB hex |

## kiln meshsmith

Generate procedural blacksmith smithy workshop GLBs (medieval, dwarven, japanese, frontier, arcane).

```sh
kiln meshsmith [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney-height height` | `5.4` | forge chimney height in meters (> 0) |
| `-glow-color color` |  | emissive coals, magma, or arcane rune color in #RRGGBB hex (preset default if empty) |
| `-height height` | `3` | wall eave height in meters (> 0) |
| `-iron-color color` |  | forged iron or bronze hardware color in #RRGGBB hex (preset default if empty) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6.4` | workshop length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-porch` | `true` | include front forging porch, veranda, or hitching yard |
| `-preset preset` | `medieval` | smithy preset: medieval, dwarven, japanese, frontier, or arcane |
| `-roof-color color` |  | slate, shingle, or tile roof color in #RRGGBB hex (preset default if empty) |
| `-roof-pitch angle` | `32` | roof slope angle in degrees (5..65) |
| `-seed seed` | `1` | deterministic PRNG seed for coals, crystals, and prop placement |
| `-segments segments` | `16` | radial segments for barrels, wheels, stumps, and rings (8..64) |
| `-stone-color color` |  | stone, basalt, brick, or clay hearth color in #RRGGBB hex (preset default if empty) |
| `-width width` | `4.6` | workshop width along Z in meters (> 0) |
| `-wood-color color` |  | timber framing, planks, and stump color in #RRGGBB hex (preset default if empty) |

## kiln meshhospital

Generate procedural hospital and medical facility civic building GLBs (modern, historic, field, asylum, scifi).

```sh
kiln meshhospital [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include ER ambulance canopy, entrance portico, or triage awning |
| `-cross-color color` |  | medical cross emblem color in #RRGGBB hex (empty uses preset default) |
| `-depth depth` | `18` | building depth in meters (> 0) |
| `-glass-color color` |  | window and atrium glass color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `16` | main building height in meters (> 0) |
| `-helipad` | `true` | include rooftop helipad or med-drone landing pad |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | emissive canopy light and beacon color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `modern` | hospital preset: modern, historic, field, asylum, or scifi |
| `-roof-color color` |  | roof, trim, and HVAC steel color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for roof and facade variation |
| `-segments segments` | `16` | radial and curve segments (8..48) |
| `-stories stories` | `4` | number of building stories (1..12) |
| `-wall-color color` |  | wall facade color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `24` | building width in meters (> 0) |

## kiln meshmuseum

Generate procedural museum building and gallery interior GLBs (pyramid, classical, spiral, victorian, gallery).

```sh
kiln meshmuseum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#d9b24c` | gilded ornament, artifact, and gallery spotlight color in #RRGGBB hex |
| `-banner-color color` | `#9e2a2b` | exhibition banner, velvet rope, and canvas color in #RRGGBB hex |
| `-banners count` | `4` | hanging exhibition banner or wall-art count (0..16) |
| `-columns count` | `8` | portico column or structural bay count (2..24) |
| `-glass-color color` | `#8eb8cc` | glazed pyramid, skylight, pool, and vitrine glass color in #RRGGBB hex |
| `-height height` | `16` | overall height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `36` | overall footprint length along X in meters (> 0) |
| `-metal-color color` | `#5b6268` | structural steel, bronze mullion, dome, and frame color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pedestals count` | `6` | artifact display or courtyard sculpture pedestal count (0..16) |
| `-preset preset` | `pyramid` | museum preset: pyramid, classical, spiral, victorian, or gallery |
| `-seed seed` | `1` | deterministic PRNG seed for artifact and ornament variation |
| `-segments segments` | `24` | radial curve segments for domes, spirals, and columns (8..64) |
| `-stone-color color` | `#ded6c6` | stone, marble, concrete, or terracotta wall color in #RRGGBB hex |
| `-width width` | `28` | overall footprint width along Z in meters (> 0) |

## kiln meshbakery

Generate procedural bakery shopfront building GLBs (parisian, medieval, victorian, pizzeria, modern).

```sh
kiln meshbakery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awning-a-color color` |  | primary awning stripe color in #RRGGBB hex (empty uses preset default) |
| `-awning-b-color color` |  | secondary awning stripe color in #RRGGBB hex (empty uses preset default) |
| `-awning-depth depth` | `1.15` | shopfront awning or canopy projection depth in meters (>= 0) |
| `-chimney` | `true` | include bakehouse chimney or oven exhaust flue |
| `-depth depth` | `4.8` | building footprint depth in meters (> 0) |
| `-glass-color color` |  | display window glass tint color in #RRGGBB hex (empty uses preset default) |
| `-glow-color color` |  | warm interior display and pendant light emissive color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `4.2` | main wall/eave height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `parisian` | bakery preset: parisian, medieval, victorian, pizzeria, or modern |
| `-roof-color color` |  | roof slate/shingle/tile color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for pastry, firewood, and table variation |
| `-segments segments` | `16` | radial and curve tessellation segments (6..48) |
| `-tables tables` | `2` | number of outdoor sidewalk bistro tables (0..6) |
| `-wall-color color` |  | masonry/stucco wall color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `6.4` | building frontage width in meters (> 0) |

## kiln meshcourthouse

Generate procedural civic courthouse and courtroom diorama GLBs (classical, colonial, artdeco, victorian, courtroom).

```sh
kiln meshcourthouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clock-color color` |  | gilded clock face, bronze door, or brass railing color in #RRGGBB hex (empty uses preset default) |
| `-columns columns` | `6` | portico columns or facade bays count (2..12) |
| `-glass-color color` |  | tinted arched window or interior lamp color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `10.5` | main building wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | footprint length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `classical` | courthouse preset: classical, colonial, artdeco, victorian, or courtroom |
| `-roof-color color` |  | copper dome, slate roof, or floor/ceiling color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for clock hands and detail variation |
| `-segments segments` | `16` | radial segments for columns, domes, arches, and turrets (8..48) |
| `-steps steps` | `7` | grand entrance staircase steps (1..16) |
| `-stone-color color` |  | primary stone, brick, or mahogany color in #RRGGBB hex (empty uses preset default) |
| `-tower-height height` | `11` | clock tower or belfry height above roof in meters (>= 0) |
| `-trim-color color` |  | quoins, columns, cornice, or wood trim color in #RRGGBB hex (empty uses preset default) |
| `-width width` | `16` | footprint width along Z in meters (> 0) |

## kiln meshpostoffice

Generate procedural post office civic building GLBs (classical, village, frontier, british, modern).

```sh
kiln meshpostoffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | mailbox, fascia, and signage accent color in #RRGGBB hex (default depends on preset) |
| `-columns columns` | `4` | number of portico/porch columns or facade piers (2..8) |
| `-depth depth` |  | building footprint depth in meters (0 uses preset default) |
| `-flagpole` | `true` | include rooftop/plaza flagpole or telegraph insulator mast |
| `-glass-color color` |  | lit window and glazing color in #RRGGBB hex (default depends on preset) |
| `-height height` |  | building total height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mailboxes mailboxes` | `2` | number of curbside/sidewalk mailboxes or pillar boxes (0..4) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `classical` | post office preset: classical, village, frontier, british, or modern |
| `-roof-color color` |  | roof slate/metal/shingle color in #RRGGBB hex (default depends on preset) |
| `-seed seed` | `1` | deterministic variation seed |
| `-segments segments` | `16` | radial segments for columns, domes, and pillar boxes (8..48) |
| `-steps steps` | `4` | number of front entrance steps (1..8) |
| `-trim-color color` |  | cornice, column, and trim color in #RRGGBB hex (default depends on preset) |
| `-wall-color color` |  | wall masonry/timber color in #RRGGBB hex (default depends on preset) |
| `-width width` |  | building footprint width in meters (0 uses preset default) |

## kiln meshtheater

Generate procedural theater landmark GLBs (opera, globe, proscenium, broadway, concert).

```sh
kiln meshtheater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns columns` | `6` | number of facade columns or structural bays (2..16) |
| `-curtain-color color` | `#8e1b26` | velvet curtain and seating color in #RRGGBB hex |
| `-curtain-open fraction` | `0.55` | stage curtain opening fraction in \[0, 1\] |
| `-gold-color color` | `#d4a843` | gilded bronze trim, arch, and marquee color in #RRGGBB hex |
| `-height height` | `16` | overall theater height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | overall theater length along Z in meters (> 0) |
| `-light-color color` | `#ffd98a` | emissive footlight, marquee, and foyer color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `opera` | theater preset: opera, globe, proscenium, broadway, or concert |
| `-roof-color color` | `#4d8c78` | copper dome, thatch, deck, or plaza color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for architectural variation |
| `-segments segments` | `20` | curve, dome, and column segments (8..64) |
| `-stone-color color` | `#dfd5c3` | primary stone, plaster, brick, or shell color in #RRGGBB hex |
| `-tiers tiers` | `3` | number of gallery, balcony, or shell tiers (1..6) |
| `-width width` | `18` | overall theater width along X in meters (> 0) |

## kiln meshinn

Generate procedural roadside inn, ryokan, chalet, caravanserai, and retro motel GLBs.

```sh
kiln meshinn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include masonry chimney, bath vent, windcatcher, or rooftop HVAC stack |
| `-glass-color color` |  | window glazing color in #RRGGBB hex (defaults to preset palette) |
| `-glow-color color` |  | emissive window/lantern/neon color in #RRGGBB hex (defaults to preset palette) |
| `-height height` | `8.5` | overall building height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `14` | overall building footprint length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `coaching` | inn preset: coaching, ryokan, chalet, caravanserai, or motel |
| `-roof-color color` |  | roof tile/slate/shingle color in #RRGGBB hex (defaults to preset palette) |
| `-rooms rooms` | `4` | guest rooms / window bays per main facade (2..8) |
| `-seed seed` | `1` | deterministic PRNG seed for lit room patterns and subtle variation |
| `-segments segments` | `16` | radial segments for arches, columns, and lanterns (6..48) |
| `-sign` | `true` | include hanging inn lantern sign, paper lanterns, portal braziers, or neon motel pylon |
| `-stories stories` | `2` | number of stories (1..4) |
| `-wall-color color` |  | wall masonry/plaster/stucco color in #RRGGBB hex (defaults to preset palette) |
| `-width width` | `10` | overall building footprint width along Z in meters (> 0) |
| `-wood-color color` |  | timber/balcony/trim color in #RRGGBB hex (defaults to preset palette) |

## kiln meshapothecary

Generate procedural RPG apothecary shop and alchemy atelier GLBs (medieval, victorian, witch, herbalist, alchemist).

```sh
kiln meshapothecary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include stone or brick chimney stack |
| `-depth depth` | `5.2` | building depth in meters (> 0) |
| `-glass-color color` | `#8ec8d8` | display window, dome, and flask glass color in #RRGGBB hex |
| `-glow-color color` | `#44e8a8` | emissive potion, carboy, and alembic elixir color in #RRGGBB hex |
| `-height height` | `5.6` | wall/eave height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | apothecary preset: medieval, victorian, witch, herbalist, or alchemist |
| `-roof-color color` | `#3f4852` | slate, shingle, tile, or copper roof color in #RRGGBB hex |
| `-roof-pitch pitch` | `38` | roof pitch angle in degrees (10..70) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and framing variation |
| `-segments segments` | `16` | radial segments for flasks, domes, and curved props (8..48) |
| `-stories stories` | `2` | number of stories (1..4) |
| `-vials vials` | `8` | number of display potion vials (0..24) |
| `-wall-color color` | `#d4c8b2` | stone, plaster, or masonry wall color in #RRGGBB hex |
| `-width width` | `6.4` | building width in meters (> 0) |
| `-wood-color color` | `#4a3222` | timber framing, door, and herb-box color in #RRGGBB hex |

## kiln meshpolicestation

Generate procedural police precinct, modern HQ, Japanese koban, county sheriff, and cyberpunk precinct bunker GLBs.

```sh
kiln meshpolicestation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antenna-height height` |  | rooftop radio tower or mast height in meters (0 uses preset default) |
| `-blue-color color` |  | iconic glowing blue police globe and signage color in #RRGGBB hex (empty uses preset default) |
| `-bollards bollards` | `6` | number of front security bollards (0..24) |
| `-depth depth` |  | building footprint depth in meters (0 uses preset default) |
| `-glass-color color` |  | tinted office and booth window glass color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | main building roof height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | secondary beacon, red koban globe, or warm window glow color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `precinct` | police station preset: precinct, modern, koban, sheriff, or cyberpunk |
| `-seed seed` | `1` | deterministic variation seed for lit windows, rooftop units, and hardware |
| `-segments segments` | `16` | radial segments for globes, arches, bollards, and masts (8..48) |
| `-stories stories` |  | number of building stories (0 uses preset default, 1..12) |
| `-trim-color color` |  | limestone, timber, or architectural trim color in #RRGGBB hex (empty uses preset default) |
| `-wall-color color` |  | primary masonry, concrete, or armor wall color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | building footprint width in meters (0 uses preset default) |

## kiln meshcarnival

Generate procedural carnival booth, ticket kiosk, high-striker, funhouse arch, and midway arcade GLBs.

```sh
kiln meshcarnival [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `3` | midway arcade bays or shelf divisions (1..8) |
| `-bulbs bulbs` | `16` | emissive marquee bulbs count (0..64) |
| `-depth depth` | `2.2` | overall prop depth in meters (> 0) |
| `-gold color` | `#d4a238` | brass bell, finial, and trim color in #RRGGBB hex |
| `-height height` | `3.4` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light color` | `#ffcf60` | emissive marquee bulb and neon sign color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `booth` | carnival preset: booth, ticket, striker, funhouse, or midway |
| `-seed seed` | `1` | deterministic PRNG seed for prize and prop variation |
| `-segments segments` | `16` | radial lathe and arch segments (6..48) |
| `-stripe-a color` | `#d62828` | primary stripe and curtain color in #RRGGBB hex |
| `-stripe-b color` | `#f7f1e1` | secondary stripe and panel color in #RRGGBB hex |
| `-stripes stripes` | `8` | awning and panel stripes count (2..32) |
| `-width width` | `3.2` | overall prop width in meters (> 0) |
| `-wood color` | `#6d4528` | painted timber booth and counter color in #RRGGBB hex |

## kiln meshcarousel

Generate procedural Victorian, Venetian, haunted, playground, and steampunk carousel GLBs.

```sh
kiln meshcarousel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy-a color` |  | primary canopy stripe color in #RRGGBB hex (preset default if omitted) |
| `-canopy-b color` |  | secondary canopy stripe color in #RRGGBB hex (preset default if omitted) |
| `-gold color` |  | brass hardware, poles, and trim color in #RRGGBB hex (preset default if omitted) |
| `-height height` | `5.4` | overall carousel height in meters (0.5..40, preset-tuned if omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light color` |  | emissive marquee bulb and lamp color in #RRGGBB hex (preset default if omitted) |
| `-mounts count` | `8` | mounts per ring count (2..32, preset-tuned if omitted) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `victorian` | carousel preset: victorian, venetian, haunted, playground, or steampunk |
| `-radius radius` | `4.2` | turntable outer radius in meters (0.8..30, preset-tuned if omitted) |
| `-rings rings` | `2` | concentric mount rings (1..3, preset-tuned if omitted) |
| `-roof-pitch pitch` | `0.42` | canopy roof pitch ratio (0.05..1.5, preset-tuned if omitted) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | radial mesh segments (12..64) |
| `-spin-angle degrees` |  | turntable rotation degrees |
| `-wood color` |  | wooden deck and mount color in #RRGGBB hex (preset default if omitted) |

## kiln meshforklift

Generate procedural industrial forklift GLBs (warehouse, reach, terrain, container, pallet).

```sh
kiln meshforklift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fork-height elevation` |  | fork carriage elevation in meters (0 uses preset default) |
| `-fork-spread spacing` |  | center-to-center fork spacing in meters (0 uses preset default) |
| `-height height` |  | overall cab/ROPS height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall chassis length in meters (0 uses preset default) |
| `-light-color color` |  | emissive beacon and floodlight color in #RRGGBB hex (empty uses preset default) |
| `-mast-height height` |  | vertical lifting mast height in meters (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted chassis/counterweight color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `warehouse` | forklift preset: warehouse, reach, terrain, container, or pallet |
| `-seat-color color` |  | operator seat and grip color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware variation |
| `-segments segments` | `20` | radial segments for tires and cylinders (8..64) |
| `-steel-color color` |  | forged steel mast/cage/forks color in #RRGGBB hex (empty uses preset default) |
| `-tilt-angle degrees` | `-2` | mast tilt degrees (-20..20, negative tilts back) |
| `-tire-color color` |  | rubber tire color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | overall vehicle width in meters (0 uses preset default) |

## kiln meshwatertower

Generate procedural rooftop, municipal, brick, railway, and spheroid water tower GLBs.

```sh
kiln meshwatertower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bands bands` |  | tension hoop, seam ring, or stringcourse bands (0 uses preset default, 0..24) |
| `-beacon-color color` |  | emissive aviation warning beacon or lantern color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include access ladder and safety cage/brackets |
| `-legs legs` |  | support legs, buttresses, or pedestal flutes (0 uses preset default, 3..16) |
| `-o file` |  | output GLB file (required) |
| `-pipe-color color` |  | riser pipe, hoops, catwalk, ladder, and spout color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `rooftop` | water tower preset: rooftop, municipal, brick, railway, spheroid |
| `-roof-color color` |  | conical roof, copper spire, or accent color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `24` | radial lathe segments (8..64) |
| `-steel-color color` |  | support structure, trestle, shaft, or pedestal color in #RRGGBB hex (empty uses preset default) |
| `-tank-color color` |  | tank stave/steel/brick color in #RRGGBB hex (empty uses preset default) |
| `-tank-height height` |  | tank body height in meters (0 uses preset default) |
| `-tank-radius radius` |  | tank radius in meters (0 uses preset default) |
| `-tower-height height` |  | support structure height under the tank in meters (0 uses preset default) |

## kiln meshexcavator

Generate procedural tracked crawler, urban mini, open-pit mining, demolition breaker, and wheeled municipal excavator GLBs.

```sh
kiln meshexcavator [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boom-angle degrees` | `42` | boom elevation degrees (-15..85; omit for preset default) |
| `-bucket-angle degrees` | `-45` | bucket/breaker curl relative to stick in degrees (-140..60; omit for preset default) |
| `-cab-yaw degrees` |  | upper house turret yaw in degrees (-360..360) |
| `-glass-color #RRGGBB` |  | tinted cab glass sRGB #RRGGBB color (empty uses preset default) |
| `-height meters` |  | cab/house height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length meters` |  | undercarriage length in meters (0 uses preset default) |
| `-light-color #RRGGBB` |  | emissive beacon/work-light sRGB #RRGGBB color (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color #RRGGBB` |  | painted body/boom sRGB #RRGGBB color (empty uses preset default) |
| `-preset preset` | `crawler` | excavator preset: crawler, mini, mining, demolition, wheeled |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware detail |
| `-segments segments` | `16` | radial segments for cylinders, wheels and beacons (6..48) |
| `-steel-color #RRGGBB` |  | chrome piston rods/teeth/rims sRGB #RRGGBB color (empty uses preset default) |
| `-stick-angle degrees` | `-68` | stick pitch relative to boom in degrees (-150..30; omit for preset default) |
| `-track-color #RRGGBB` |  | tracks/tires/undercarriage sRGB #RRGGBB color (empty uses preset default) |
| `-width meters` |  | undercarriage width in meters (0 uses preset default) |

## kiln meshbulldozer

Generate procedural heavy bulldozer GLBs (crawler, mining, military, wheeled, wasteland).

```sh
kiln meshbulldozer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-height height` |  | front dozer blade height in meters (0 uses preset default) |
| `-blade-lift offset` |  | front dozer blade vertical lift offset in meters (0..3) |
| `-blade-width width` |  | front dozer blade width in meters (0 uses preset default) |
| `-glass-color #RRGGBB` |  | tinted cab glass #RRGGBB color (empty uses preset default) |
| `-height height` |  | overall height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | chassis length in meters (0 uses preset default) |
| `-light-color #RRGGBB` |  | emissive work floodlights and amber beacon #RRGGBB color (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color #RRGGBB` |  | painted hull and cab #RRGGBB color (empty uses preset default) |
| `-preset preset` | `crawler` | bulldozer preset: crawler, mining, military, wheeled, wasteland |
| `-ripper` | `true` | attach rear hydraulic ripper assembly |
| `-seed seed` | `1` | deterministic RNG seed |
| `-segments segments` | `16` | radial segments for rollers, cylinders, and tires (8..48) |
| `-steel-color #RRGGBB` |  | forged steel blade, push arms, and ripper #RRGGBB color (empty uses preset default) |
| `-track-color #RRGGBB` |  | tracks/tires #RRGGBB color (empty uses preset default) |
| `-width width` |  | chassis width in meters (0 uses preset default) |

## kiln meshrollercoaster

Generate procedural roller-coaster track, trestle, and train landmark GLBs (loop, wooden, corkscrew, minetrain, cyberpunk).

```sh
kiln meshrollercoaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-car-color #RRGGBB` |  | coaster train car #RRGGBB color (empty uses preset default) |
| `-cars cars` | `4` | number of coaster train cars (0..12) |
| `-footer-color #RRGGBB` |  | concrete footer or rock pier #RRGGBB color (empty uses preset default) |
| `-height height` | `14` | track crest or loop elevation height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `36` | overall track span length in meters (> 0) |
| `-light-color #RRGGBB` |  | emissive headlight or neon LED #RRGGBB color (empty uses preset default) |
| `-loop-radius radius` | `6.5` | vertical loop or corkscrew helix radius in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `loop` | coaster preset: loop, wooden, corkscrew, minetrain, or cyberpunk |
| `-rail-color #RRGGBB` |  | running rails and spine #RRGGBB color (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `96` | track spline subdivision segments (24..256) |
| `-support-color #RRGGBB` |  | support columns or wooden trestle #RRGGBB color (empty uses preset default) |
| `-supports count` | `8` | number of support bents or columns count (2..32) |
| `-track-width width` | `1.25` | running rail gauge width in meters (> 0) |

## kiln meshoilrig

Generate procedural offshore oil platform, pumpjack, semi-submersible, jack-up, and ocean fortress rig GLBs.

```sh
kiln meshoilrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` |  | concrete or anti-slip deck color in #RRGGBB hex (empty uses preset default) |
| `-deck-height meters` |  | main deck elevation above Y=0 in meters (0 uses preset default) |
| `-derrick-height meters` |  | derrick or superstructure height above main deck in meters (0 uses preset default) |
| `-flame-color color` |  | emissive flare flame and beacon color in #RRGGBB hex (empty uses preset default) |
| `-flare` | `true` | include angled flare boom or vent stack with emissive gas flame |
| `-helipad` | `true` | include cantilevered octagonal helipad with safety-yellow H marking |
| `-hull-color color` |  | hull, pontoon, quarters, and tank color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-legs count` |  | support leg or column count (0 uses preset default, or 3..8) |
| `-length meters` |  | platform length along X in meters (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `offshore` | oil rig preset: offshore, pumpjack, semisub, jackup, fortress |
| `-seed seed` | `1` | deterministic PRNG seed for crane, armor, and flame variation |
| `-segments segments` | `12` | radial segments for cylindrical legs, silos, and flames (6..32) |
| `-steel-color color` |  | structural steel jacket and derrick color in #RRGGBB hex (empty uses preset default) |
| `-warning-color color` |  | safety-yellow cranes, railings, and markings color in #RRGGBB hex (empty uses preset default) |
| `-width meters` |  | platform width along Z in meters (0 uses preset default) |

## kiln meshpolicecar

Generate procedural police vehicle GLBs (cruiser, suv, swat, pursuit, spinner).

```sh
kiln meshpolicecar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antennas antennas` | `2` | number of trunk/roof whip antennas (0..6) |
| `-blue-light-color color` |  | emissive blue emergency light color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall vehicle height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `cruiser` | vehicle preset: cruiser, suv, swat, pursuit, or spinner |
| `-primary-color color` |  | primary body paint color in #RRGGBB hex (empty uses preset default) |
| `-push-bar` | `true` | add front steel push-bumper ram bar |
| `-red-light-color color` |  | emissive red emergency light color in #RRGGBB hex (empty uses preset default) |
| `-secondary-color color` |  | contrasting door/roof panel color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial segments for wheels, pods, and lights (8..64) |
| `-tire-color color` |  | rubber tire and pad color in #RRGGBB hex (empty uses preset default) |
| `-trim-color color` |  | steel push-bar, rim, and hardware color in #RRGGBB hex (empty uses preset default) |
| `-wheel-radius radius` |  | wheel or hover-pod radius in meters (0 uses preset default) |
| `-width width` |  | overall vehicle width in meters (0 uses preset default) |

## kiln meshambulance

Generate procedural emergency ambulance GLBs (box, van, military, vintage, cyberpunk).

```sh
kiln meshambulance [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cross-color color` |  | medical cross emblem PBR base color in #RRGGBB hex |
| `-door-open fraction` |  | rear door or ramp open fraction in \[0, 1\] |
| `-height height` | `2.9` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6.8` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emergency lightbar and strobe emissive color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body paint PBR base color in #RRGGBB hex |
| `-preset preset` | `box` | ambulance preset: box, van, military, vintage, or cyberpunk |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `20` | radial segments for wheels, beacons, and thrusters (8..64) |
| `-stripe-color color` |  | accent stripe or panel PBR base color in #RRGGBB hex |
| `-tire-color color` |  | rubber tire and underbody PBR base color in #RRGGBB hex |
| `-wheel-radius radius` | `0.44` | wheel or thruster radius in meters (> 0) |
| `-width width` | `2.4` | overall vehicle width in meters (> 0) |

## kiln meshtaxi

Generate procedural urban taxi GLBs (nyc, london, tokyo, tuktuk, hovercab).

```sh
kiln meshtaxi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-checkered` | `true` | include side checkered beltline or roofline accent trim |
| `-chrome-color color` |  | chrome bumper, grille, and rim color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall vehicle height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 uses preset default) |
| `-light-color color` |  | emissive roof sign and accent light color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body paint color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `nyc` | taxi preset: nyc, london, tokyo, tuktuk, or hovercab |
| `-roof-sign` | `true` | include illuminated rooftop TAXI / FOR HIRE / lantern / holo-beacon sign |
| `-seed seed` | `1` | deterministic PRNG seed for subtle vehicle detail variation |
| `-segments segments` | `18` | radial segments for wheels, lamps, and pods (8..48) |
| `-tire-color color` |  | tire rubber color in #RRGGBB hex (empty uses preset default) |
| `-trim-color color` |  | trim and checkered dark color in #RRGGBB hex (empty uses preset default) |
| `-wheel-radius radius` |  | wheel or hover-pod radius in meters (0 uses preset default) |
| `-width width` |  | overall vehicle width in meters (0 uses preset default) |

## kiln meshfiretruck

Generate procedural aerial-ladder, pumper, airport ARFF, wildland brush, and vintage fire truck GLBs.

```sh
kiln meshfiretruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chrome-color color` |  | chrome grille, bumper, and ladder color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall cab/body height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder-angle degrees` | `22` | aerial ladder or turret elevation degrees (0..80) |
| `-ladder-extend extension` | `0.35` | aerial ladder or turret boom extension factor (0..1) |
| `-ladder-yaw degrees` |  | turntable or turret yaw degrees (-180..180) |
| `-length length` |  | overall vehicle length in meters (0 uses preset default) |
| `-light-color color` |  | emissive emergency lightbar color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | cab and body paint color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `ladder` | fire truck preset: ladder, pumper, airport, brush, or vintage |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and hardware variation |
| `-segments segments` | `20` | radial segments for wheels, cylinders, and bells (8..48) |
| `-stripe-color color` |  | reflective stripe or brass accent color in #RRGGBB hex (empty uses preset default) |
| `-tire-color color` |  | matte rubber tire color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | overall vehicle width in meters (0 uses preset default) |

## kiln meshharvester

Generate procedural grain combine, corn-head, forestry, desert spice crawler, and sci-fi planetary harvester GLBs.

```sh
kiln meshharvester [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auger-angle angle` | `25` | unloading auger or crane boom swing angle in degrees |
| `-glass-color color` |  | tinted operator cab glass color in #RRGGBB hex |
| `-header-color color` |  | header, reel, and accent trim color in #RRGGBB hex |
| `-header-width width` | `7.2` | front header, intake scoop, or boom span width in meters (> 0) |
| `-height height` | `3.9` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8.8` | overall vehicle body length in meters (> 0) |
| `-light-color color` |  | emissive work floodlight and amber beacon color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | primary painted body and hopper color in #RRGGBB hex |
| `-preset preset` | `combine` | harvester preset: combine, corn, forestry, spice, or scifi |
| `-reel-angle angle` |  | pickup reel or intake drum rotation angle in degrees |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical detail variation |
| `-segments segments` | `18` | radial mesh segments for wheels, drums, and pipes (8..64) |
| `-steel-color color` |  | cutter bar, auger chute, and hydraulic steel color in #RRGGBB hex |
| `-tire-color color` |  | lugged rubber tire and crawler track color in #RRGGBB hex |
| `-width width` | `3.4` | chassis body width in meters (> 0) |

## kiln meshtractor

Generate procedural agricultural tractor GLBs (farm, vintage, articulated, tracked, loader).

```sh
kiln meshtractor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cab` | `true` | include enclosed glazed operator cab (false uses open ROPS station) |
| `-front-wheel-radius radius` |  | front tire or track pod radius in meters (0 uses preset default) |
| `-glass-color color` |  | cab glass tint color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall tractor height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall tractor length in meters (0 uses preset default) |
| `-light-color color` |  | emissive work light color in #RRGGBB hex (empty uses preset default) |
| `-loader-lift lift` | `0.25` | front loader arm lift fraction in \[0, 1\] for loader preset |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body paint color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `farm` | tractor preset: farm, vintage, articulated, tracked, or loader |
| `-rear-wheel-radius radius` |  | rear tire or track pod radius in meters (0 uses preset default) |
| `-rim-color color` |  | wheel rim and grille color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for tread and detail variation |
| `-segments segments` | `24` | radial wheel and cylinder segments (8..64) |
| `-tire-color color` |  | rubber tire and chassis color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | overall tractor width in meters (0 uses preset default) |

## kiln meshsnowplow

Generate procedural winter snowplow and snow-clearing vehicle GLBs (highway, snowcat, blower, pickup, arctic).

```sh
kiln meshsnowplow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-angle angle` | `15` | blade yaw or chute angle in degrees (-45..45) |
| `-blade-color color` |  | snowplow blade or auger color in #RRGGBB hex (empty = preset default) |
| `-blade-lift lift` |  | front blade lift height in meters (0..1.2) |
| `-blade-width width` |  | front plow blade or auger width in meters (0 = preset default) |
| `-glass-color color` |  | tinted cab glass color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | overall vehicle height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 = preset default) |
| `-light-color color` |  | emissive strobe and headlight color in #RRGGBB hex (empty = preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted cab and hopper color in #RRGGBB hex (empty = preset default) |
| `-preset preset` | `highway` | vehicle preset: highway, snowcat, blower, pickup, or arctic |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-segments segments` | `18` | radial segments for wheels, rollers, and beacons (8..48) |
| `-steel-color color` |  | chassis and hydraulic steel color in #RRGGBB hex (empty = preset default) |
| `-tire-color color` |  | tires and grouser tracks color in #RRGGBB hex (empty = preset default) |
| `-width width` |  | overall vehicle width in meters (0 = preset default) |

## kiln meshgarbage

Generate procedural municipal garbage truck, recycling truck, street sweeper, and roll-off hauler GLBs (rearloader, frontloader, recycling, sweeper, rolloff).

```sh
kiln meshgarbage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle angle` | `15` | compactor blade, fork arm, grabber, or brush angle in degrees (-30..120) |
| `-body-color color` |  | painted compactor body or skip-bin PBR base color in #RRGGBB hex (empty uses preset default) |
| `-cab-color color` |  | painted cab PBR base color in #RRGGBB hex (empty uses preset default) |
| `-glass-color color` |  | tinted cab glass PBR base color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `3.3` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8.4` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emissive roof beacon and work-light color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `rearloader` | vehicle preset: rearloader, frontloader, recycling, sweeper, or rolloff |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-segments segments` | `18` | radial segments for wheels, cylinders, and beacons (8..64) |
| `-steel-color color` |  | dark steel chassis, hydraulics, and rails PBR base color in #RRGGBB hex (empty uses preset default) |
| `-tailgate-angle angle` |  | rear hopper tailgate or roll-off tilt angle in degrees (0..75) |
| `-tire-color color` |  | heavy rubber tire PBR base color in #RRGGBB hex (empty uses preset default) |
| `-wheel-radius radius` | `0.52` | truck wheel outer radius in meters (> 0) |
| `-width width` | `2.5` | overall vehicle width in meters (> 0) |

## kiln meshminingrig

Generate procedural mining rig GLBs (bucketwheel, headframe, drillrig, scifi, stampmill) with multi-material PBR.

```sh
kiln meshminingrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | safety handrail and trim color in #RRGGBB hex (empty = preset default) |
| `-boom-angle degrees` | `14` | boom, backstay, mast, or ore chute elevation degrees (-30..75) |
| `-buckets count` |  | digging buckets, pulley spokes, drill cutters, ore pods, or stamps count (0 = preset default, 4..32) |
| `-glow-color color` |  | emissive work floodlights, beacons, or plasma beam color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | overall rig height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall rig length in meters (0 = preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted superstructure, body, or shed color in #RRGGBB hex (empty = preset default) |
| `-preset preset` | `bucketwheel` | mining rig preset: bucketwheel, headframe, drillrig, scifi, or stampmill |
| `-seed seed` | `1` | deterministic PRNG seed for phase and detail variation |
| `-segments segments` | `16` | radial cylinder and wheel tessellation segments (6..48) |
| `-steel-color color` |  | structural steel or timber truss color in #RRGGBB hex (empty = preset default) |
| `-track-color color` |  | forged-steel buckets, tracks, cables, or stamps color in #RRGGBB hex (empty = preset default) |
| `-wheel-radius radius` |  | bucket wheel, sheave pulley, drill head, plasma collar, or flywheel radius in meters (0 = preset default) |
| `-width width` |  | overall rig width in meters (0 = preset default) |

## kiln meshdrill

Generate procedural tunnel-boring machine, mole drill tank, pillar drill press, handheld power drill, and steampunk boring auger GLBs (tbm, mole, press, handheld, steampunk).

```sh
kiln meshdrill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bit-twist turns` | `2.5` | helical twist turns along the drill bit or auger (0.5..8.0) |
| `-brass-color color` | `#c89238` | brass/copper fittings and gauge color in #RRGGBB hex |
| `-flutes count` | `4` | helical flute or cutter spoke count (2..12) |
| `-height height` |  | overall height in meters (0 selects preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall length in meters (0 selects preset default) |
| `-light-color color` |  | emissive work light or furnace color in #RRGGBB hex (empty selects preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted body/housing color in #RRGGBB hex (empty selects preset default) |
| `-preset preset` | `tbm` | drill preset: tbm, mole, press, handheld, or steampunk |
| `-radius radius` |  | base radius in meters (0 selects preset default) |
| `-rubber-color color` | `#1c1e22` | matte rubber grip and track color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for hardware orientation variation |
| `-segments segments` | `24` | radial mesh segments (8..64) |
| `-steel-color color` | `#c8d0d8` | hardened-steel drill bit and cutter color in #RRGGBB hex |

## kiln meshyacht

Generate procedural superyacht, sport cruiser, sailing sloop, classic mahogany runabout, and catamaran yacht GLBs.

```sh
kiln meshyacht [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | underwater light, pool, and accent color in #RRGGBB hex (empty uses preset default) |
| `-beam beam` |  | hull beam width in meters (0 uses preset default) |
| `-deck-color color` |  | teak or mahogany deck color in #RRGGBB hex (empty uses preset default) |
| `-decks decks` |  | number of superstructure decks (1..5; 0 uses preset default) |
| `-glass-color color` |  | cabin window and windscreen color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | hull and cabin height in meters (0 uses preset default) |
| `-hull-color color` |  | sculpted hull color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall yacht length in meters (0 uses preset default) |
| `-mast-height height` |  | mast or radar tower height in meters (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `superyacht` | yacht preset: superyacht, sport, sailing, runabout, or catamaran |
| `-sails` |  | include billowing mainsail and jib sails (defaults true for sailing and catamaran) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | hull and curve segments (8..64) |
| `-trim-color color` |  | chrome railing, mast, and hardware color in #RRGGBB hex (empty uses preset default) |

## kiln meshwagon

Generate procedural Conestoga covered, merchant, Romani vardo, prisoner cage, and alchemist peddler wagon GLBs.

```sh
kiln meshwagon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim, crate, barrel, and panel accent color in #RRGGBB hex (empty uses preset default) |
| `-canvas-color color` |  | canvas canopy, awning, or curtain color in #RRGGBB hex (empty uses preset default) |
| `-cargo` | `true` | include preset cargo, lanterns, barrels, chains, and potion props |
| `-height height` |  | overall wagon height in meters (0 uses preset default, otherwise 1.0..4.5) |
| `-hoops count` |  | canopy hoop, rib, or bay count (0 uses preset default, otherwise 3..12) |
| `-iron-color color` |  | forged iron tire, bar, and hardware color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | wagon bed length in meters (0 uses preset default, otherwise 1.5..8.0) |
| `-light-color color` |  | emissive lantern, window, and potion color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `covered` | wagon preset: covered, merchant, vardo, prisoner, or peddler |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and prop variation |
| `-segments segments` | `16` | radial cylinder and arch segments (8..48) |
| `-spokes wheel` |  | spokes per wheel (0 uses preset default, otherwise 6..20) |
| `-wheel-radius radius` |  | rear spoked wheel radius in meters (0 uses preset default, otherwise 0.25..1.2) |
| `-width width` |  | wagon bed width in meters (0 uses preset default, otherwise 0.8..3.5) |
| `-wood-color color` |  | timber bed and wheel color in #RRGGBB hex (empty uses preset default) |

## kiln meshstagecoach

Generate procedural Wild West stagecoach, royal carriage, gothic hearse, armored escort, and mail coach GLBs.

```sh
kiln meshstagecoach [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | coach cabin color in #RRGGBB hex (empty uses preset default) |
| `-front-wheel-radius radius` |  | front wheel radius in meters (0 uses preset default, otherwise 0.25..1.50) |
| `-glass-color color` |  | tinted carriage window glass color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall coach height in meters (0 uses preset default, otherwise 1.6..5.0) |
| `-iron-color color` |  | forged iron tire, spring, and rack color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | mount brass/iron carriage lanterns with emissive glow |
| `-length length` |  | overall coach length in meters (0 uses preset default, otherwise 2.0..12.0) |
| `-light-color color` |  | emissive carriage lantern glow color in #RRGGBB hex (empty uses preset default) |
| `-luggage` | `true` | include strapped rooftop trunks or rear cargo coffers |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `western` | coach preset: western, royal, gothic, armored, or mail |
| `-rear-wheel-radius radius` |  | rear wheel radius in meters (0 uses preset default, otherwise 0.25..1.50) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and luggage variation |
| `-segments segments` | `20` | radial segments for wheels, hubs, and arches (8..48) |
| `-spokes count` |  | wheel spoke count (0 uses preset default, otherwise 6..24) |
| `-trim-color color` |  | gold/brass trim and molding color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | overall coach width in meters (0 uses preset default, otherwise 1.2..4.5) |
| `-wood-color color` |  | spoked wheel and chassis wood color in #RRGGBB hex (empty uses preset default) |

## kiln meshquadbike

Generate procedural off-road ATV quadbike GLBs (utility, sport, military, amphibious, scifi).

```sh
kiln meshquadbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color color` |  | chassis and rack frame color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `1.18` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.15` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emissive light color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | bodywork paint color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `utility` | quadbike preset: utility, sport, military, amphibious, or scifi |
| `-racks` | `true` | include cargo racks, ammo crate, bed rails, or rear battery pack |
| `-seat-color color` |  | saddle seat color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle tread variation |
| `-segments segments` | `16` | radial segments for wheels and tubes (8..48) |
| `-steer-angle angle` |  | front wheel and handlebar steering angle in degrees (-35..35) |
| `-tire-color color` |  | rubber tire color in #RRGGBB hex (empty uses preset default) |
| `-wheel-radius radius` | `0.31` | outer wheel radius in meters (> 0) |
| `-width width` | `1.18` | overall vehicle width in meters (> 0) |

## kiln meshsnowmobile

Generate procedural snowmobile and polar hover-sled GLBs (sport, rescue, military, vintage, scifi).

```sh
kiln meshsnowmobile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color color` |  | tinted windscreen color in #RRGGBB hex (default from preset) |
| `-height height` | `1.22` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.85` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emissive headlight, taillight, beacon, and vent color in #RRGGBB hex (default from preset) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | nose cowl and body panel color in #RRGGBB hex (default from preset) |
| `-preset preset` | `sport` | snowmobile preset: sport, rescue, military, vintage, or scifi |
| `-seat-color color` |  | contoured saddle seat color in #RRGGBB hex (default from preset) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail variation |
| `-segments segments` | `16` | curve and cylinder tessellation segments (8..48) |
| `-ski-length length` | `1.05` | front steering ski length in meters (> 0) |
| `-steer-angle angle` |  | front ski and handlebar steering angle in degrees (-35..35) |
| `-track-color color` |  | rubber drive track, ski, and grip color in #RRGGBB hex (default from preset) |
| `-track-length length` | `1.65` | rear caterpillar drive track length in meters (> 0) |
| `-tunnel-color color` |  | aluminum tunnel, suspension strut, and hardware color in #RRGGBB hex (default from preset) |
| `-width width` | `1.18` | overall ski-stance width in meters (> 0) |

## kiln meshjetski

Generate procedural racing, standup, rescue, touring, and hydrofoil personal watercraft GLBs.

```sh
kiln meshjetski [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | racing stripe and sponson accent color in #RRGGBB hex (empty uses preset default) |
| `-deck-color color` |  | upper deck and cowl color in #RRGGBB hex (empty uses preset default) |
| `-height height` |  | overall craft height in meters (0 uses preset default) |
| `-hull-color color` |  | lower hull fiberglass/carbon color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `racing` | watercraft preset: racing, standup, rescue, touring, or hydrofoil |
| `-seat-color color` |  | matte saddle seat and rubber footwell color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hull variation |
| `-segments segments` | `20` | longitudinal hull and tube tessellation segments (8..64) |
| `-sponsons` | `true` | add contoured side hull stabilizer sponsons |
| `-steer-angle angle` |  | handlebar and jet-nozzle steering angle in degrees (-40..40) |
| `-trim-color color` |  | metallic jet-nozzle, handlebar, and hardware color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | maximum beam width in meters (0 uses preset default) |

## kiln meshgondola

Generate procedural Alpine cable-car gondola, Venetian canal boat, sky-tram, vintage ropeway car, and sci-fi sky-pod GLBs.

```sh
kiln meshgondola [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | optional emissive cabin lamp, bow lantern, or nav-strip color in #RRGGBB hex |
| `-body-color color` |  | optional painted cabin or lacquered hull color in #RRGGBB hex |
| `-cable-length cable-length` |  | optional overhead haul-rope or guideway cable-length in meters (0 uses preset default) |
| `-glass-color color` |  | optional tinted panoramic glass color in #RRGGBB hex |
| `-hanger-height hanger-height` |  | optional suspension hanger-height above cabin roof in meters (0 uses preset default) |
| `-height height` |  | optional hull or cabin height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | optional hull or cabin length in meters (0 uses preset default) |
| `-metal-color color` |  | optional brushed steel hanger, ferro, or carriage color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `alpine` | gondola preset: alpine, venetian, tramway, vintage, or scifi |
| `-seats seats` |  | optional passenger seats count (0 uses preset default, otherwise 2..32) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle silhouette variation |
| `-segments segments` | `20` | radial and hull curve segments (8..64) |
| `-trim-color color` |  | optional trim, upholstery, or beltline color in #RRGGBB hex |
| `-width width` |  | optional hull or cabin width in meters (0 uses preset default) |

## kiln meshkayak

Generate procedural kayak and double-bladed paddle GLBs (touring, whitewater, tandem, inuit, fishing).

```sh
kiln meshkayak [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cockpits cockpits` |  | number of cockpits in \[1, 2\] (0 uses preset default) |
| `-deck-color color` |  | upper deck color in #RRGGBB hex (empty uses preset default) |
| `-depth depth` |  | hull depth in meters in \[0.18, 0.70\] (0 uses preset default) |
| `-hull-color color` |  | lower hull color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters in \[1.5, 8.0\] (0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-paddle` | `true` | include resting double-bladed paddle on deck |
| `-paddle-color color` |  | double-bladed paddle color in #RRGGBB hex (empty uses preset default) |
| `-preset preset` | `touring` | kayak preset: touring, whitewater, tandem, inuit, or fishing |
| `-rocker rocker` | `-1` | bow and stern rocker upturn factor in \[0.0, 0.50\] (\< 0 uses preset default) |
| `-seat-color color` |  | seat pan and backrest color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle rigging and paddle variation |
| `-segments segments` | `24` | hull cross-section segments (8..64) |
| `-trim-color color` |  | coaming, hatches, rigging, and hardware color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | hull beam width in meters in \[0.40, 1.50\] (0 uses preset default) |

## kiln meshsleigh

Generate procedural winter sleigh GLBs (holiday, troika, dogsled, bobsled, icequeen).

```sh
kiln meshsleigh [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body lacquer/wood/fiberglass/crystal color in #RRGGBB hex (empty uses preset default) |
| `-cargo` | `true` | include rear cargo bay items (gift sack & boxes, trunk, supply bag, gear, or crystal chest) |
| `-height height` |  | overall sleigh height in meters (0 uses preset default, otherwise 0.45..2.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | include twin carriage lanterns, trail lamps, marker lights, or frost lanterns |
| `-length length` |  | overall sleigh length in meters (0 uses preset default, otherwise 1.2..6.0) |
| `-light-color color` |  | lantern glow and rune emissive color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `holiday` | sleigh preset: holiday, troika, dogsled, bobsled, or icequeen |
| `-runner-color color` |  | runner blade and stanchion color in #RRGGBB hex (empty uses preset default) |
| `-runner-curl curl` | `1` | front runner upturn and scroll curl factor (0.0..1.5) |
| `-seat-color color` |  | velvet/fur/canvas/foam seat color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variation |
| `-segments segments` | `20` | curve and radial tessellation segments (8..48) |
| `-trim-color color` |  | gold/brass/lashing/silver trim color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | overall sleigh width in meters (0 uses preset default, otherwise 0.5..2.6) |

## kiln meshglider

Generate procedural sailplane, hang glider, RPG wind paraglider, Da Vinci ornithopter, or sci-fi exo-glider GLBs.

```sh
kiln meshglider [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent stripe, trim, ribbon, or brass color in #RRGGBB hex (empty uses preset default) |
| `-dihedral degrees` | `4` | wing dihedral angle in degrees (-20..40) |
| `-frame-color color` |  | structural frame, spar, or wood color in #RRGGBB hex (empty uses preset default) |
| `-glass-color color` |  | tinted canopy or visor glass color in #RRGGBB hex (empty uses preset default) |
| `-glow-color color` |  | emissive sci-fi plasma wing and thruster color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length meters` |  | overall length in meters (0 uses preset default, otherwise 0.3..25.0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `sailplane` | glider preset: sailplane, hangglider, rpg, davinci, or scifi |
| `-seed seed` | `1` | deterministic PRNG seed for subtle aerodynamic and cloth variation |
| `-segments segments` | `20` | radial and airfoil subdivision segments (8..64) |
| `-sweep-angle degrees` | `12` | wing sweep angle in degrees (-15..55) |
| `-wing-color color` |  | primary wing or armor color in #RRGGBB hex (empty uses preset default) |
| `-winglets` | `true` | add upturned winglets, tip fins, or wingtip flourishes |
| `-wingspan meters` |  | overall wingspan in meters (0 uses preset default, otherwise 0.5..40.0) |

## kiln meshzeppelin

Generate procedural rigid zeppelin and dirigible airship GLBs (transatlantic, military, steampunk, cyberpunk, dreadnought).

```sh
kiln meshzeppelin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engines nacelles` | `4` | number of outboard or underslung engine nacelles (0..8) |
| `-fin-span fin span` | `6.4` | tail stabilizer fin span in meters (> 0) |
| `-gondola-color #RRGGBB` |  | optional gondola or superstructure #RRGGBB hex color override |
| `-hull-color #RRGGBB` |  | optional dirigible envelope #RRGGBB hex color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `48` | overall airship length in meters (> 0) |
| `-light-color #RRGGBB` |  | optional emissive cabin window, searchlight, or holo #RRGGBB hex color override |
| `-metal-color #RRGGBB` |  | optional metallic nacelle, propeller, or brass #RRGGBB hex color override |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `transatlantic` | zeppelin preset: transatlantic, military, steampunk, cyberpunk, or dreadnought |
| `-prop-angle angle` | `22` | propeller blade rotation angle in degrees |
| `-radius radius` | `6.8` | maximum hull radius in meters (> 0) |
| `-ribs ribs` | `14` | number of structural hull ribs (4..48) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `24` | radial hull segments (8..64) |
| `-stripe-color #RRGGBB` |  | optional stripe or camouflage #RRGGBB hex color override |

## kiln meshskateboard

Generate procedural skateboard, longboard, retro cruiser, electric mountainboard, and hoverboard GLBs.

```sh
kiln meshskateboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | bushing, stripe, motor, or neon trim color in #RRGGBB hex (empty uses preset default) |
| `-deck-color color` |  | deck underside/body color in #RRGGBB hex (empty uses preset default) |
| `-grip-color color` |  | griptape or footpad color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kick-angle angle` |  | kicktail angle in degrees (0..45; 0 uses preset default) |
| `-length length` |  | deck length in meters (0.30..2.50; 0 uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `street` | board preset: street, longboard, retro, electric, or hoverboard |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-segments segments` | `20` | radial and curve tessellation segments (8..64) |
| `-thickness thickness` |  | deck thickness in meters (0.005..0.08; 0 uses preset default) |
| `-truck-color color` |  | truck, hardware, or thruster housing color in #RRGGBB hex (empty uses preset default) |
| `-truck-height height` |  | truck or thruster height in meters (0.02..0.20; 0 uses preset default) |
| `-wheel-color color` |  | wheel urethane, tire, or repulsor glow color in #RRGGBB hex (empty uses preset default) |
| `-wheel-radius radius` |  | wheel radius in meters (0.012..0.15; 0 uses preset default) |
| `-width width` |  | deck width in meters (0.10..0.60; 0 uses preset default) |

## kiln meshcanoe

Generate procedural multi-material canoe GLBs (birchbark, cedar, outrigger, dugout, aluminum) with paddles.

```sh
kiln meshcanoe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam beam` | `0.88` | maximum hull beam (width) in meters (> 0) |
| `-depth depth` | `0.36` | amidships hull depth in meters (> 0) |
| `-gunwale-color #RRGGBB` |  | optional gunwale and thwart sRGB #RRGGBB color override |
| `-hull-color #RRGGBB` |  | optional hull sRGB #RRGGBB color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `4.8` | overall hull length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-paddle-color #RRGGBB` |  | optional paddle and lashing sRGB #RRGGBB color override |
| `-paddles paddles` | `2` | number of resting wooden paddles (0..4) |
| `-preset preset` | `birchbark` | canoe preset: birchbark, cedar, outrigger, dugout, or aluminum |
| `-rib-color #RRGGBB` |  | optional interior rib sRGB #RRGGBB color override |
| `-rocker rocker` | `0.1` | bow and stern keel rocker lift in meters (>= 0) |
| `-sail` | `true` | include Polynesian crab-claw sail on outrigger preset |
| `-seat-color #RRGGBB` |  | optional seat and sail sRGB #RRGGBB color override |
| `-seats seats` | `2` | number of bench seats (0..4) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-segments segments` | `24` | longitudinal hull segments (8..64) |

## kiln meshraft

Generate procedural survival, river, tactical, emergency, and bamboo raft GLBs (castaway, whitewater, zodiac, liferaft, bamboo).

```sh
kiln meshraft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional crate/oar/motor accent sRGB #RRGGBB color override |
| `-cargo` | `true` | include cargo props, paddles, steering oars, or outboard motor |
| `-hull-color #RRGGBB` |  | optional hull log/tube sRGB #RRGGBB color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3.6` | overall raft length in meters (> 0) |
| `-light-color #RRGGBB` |  | optional emissive rescue strobe/lantern sRGB #RRGGBB color override |
| `-log-count count` | `7` | number of hull logs, bamboo culms, or deck slats count (3..16) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `castaway` | raft preset: castaway, whitewater, zodiac, liferaft, or bamboo |
| `-rope-color #RRGGBB` |  | optional rope lashing/grab-line sRGB #RRGGBB color override |
| `-sail` | `true` | include mast/sail, weather canopy, bow dodger, or deck shelter |
| `-sail-color #RRGGBB` |  | optional sailcloth/canopy/deck sRGB #RRGGBB color override |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-segments segments` | `16` | radial and curve tessellation segments (8..64) |
| `-tube-radius radius` | `0.22` | log or inflatable pontoon tube radius in meters (> 0) |
| `-width width` | `2.2` | overall raft beam width in meters (> 0) |

## kiln meshblimp

Generate procedural blimp aerial prop GLBs (stadium, patrol, barrage, tour, survey).

```sh
kiln meshblimp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fin-span span` | `4.6` | tail stabilizer fin span in meters (> 0) |
| `-gondola-color color` |  | gondola and fairing color in #RRGGBB hex (default per preset) |
| `-hull-color color` |  | envelope fabric color in #RRGGBB hex (default per preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-sign` | `true` | enable glowing side LED banner and navigation/telemetry beacons |
| `-length length` | `24` | overall envelope length in meters (> 0) |
| `-light-color color` |  | emissive LED banner and beacon color in #RRGGBB hex (default per preset) |
| `-metal-color color` |  | propellers, struts, and hardware color in #RRGGBB hex (default per preset) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `stadium` | blimp preset: stadium, patrol, barrage, tour, or survey |
| `-prop-angle angle` |  | propeller or fan rotation angle in degrees |
| `-radius radius` | `4.2` | maximum envelope radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variation |
| `-segments segments` | `24` | radial envelope segments (8..64) |
| `-stripe-color color` |  | livery stripe and tail fin color in #RRGGBB hex (default per preset) |

## kiln meshscooter

Generate procedural urban scooter GLBs (vespa, electric, delivery, trike, cyberpunk).

```sh
kiln meshscooter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cargo-box` |  | mount a painted rear insulated cargo box (always included on delivery preset) |
| `-chrome-color color` |  | chrome bezel, mirror, rack, and fork color in #RRGGBB hex (default: preset palette) |
| `-height height` | `1.12` | overall scooter height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.78` | overall scooter length in meters (> 0) |
| `-light-color color` |  | emissive headlamp, LED dash, and rim glow color in #RRGGBB hex (default: preset palette) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body fairing/stem color in #RRGGBB hex (default: preset palette) |
| `-preset preset` | `vespa` | scooter preset: vespa, electric, delivery, trike, or cyberpunk |
| `-seat-color color` |  | leather saddle seat and trim color in #RRGGBB hex (default: preset palette) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial mesh segments (8..64) |
| `-steer-angle degrees` |  | front steering turn degrees (-45..45) |
| `-tire-color color` |  | matte rubber tire and grip color in #RRGGBB hex (default: preset palette) |
| `-wheel-radius radius` | `0.21` | wheel outer radius in meters (> 0) |
| `-width width` | `0.68` | overall handlebar/body width in meters (> 0) |

## kiln meshsled

Generate procedural winter snow sled GLBs (flyer, toboggan, skeleton, snowracer, pulk).

```sh
kiln meshsled [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#b82924` | painted knees, cushion, bumpers, or cargo color in #RRGGBB hex |
| `-cargo` | `true` | include pull rope, cushion, saddle bumpers, brake, or strapped expedition cargo |
| `-curl-radius radius` | `0.12` | front runner or nose curl radius in meters (> 0) |
| `-height height` | `0.24` | overall sled height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.35` | overall sled length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `flyer` | sled preset: flyer, toboggan, skeleton, snowracer, or pulk |
| `-rope-color color` | `#b89c6f` | hemp pull rope, straps, and grip color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic and cargo variation |
| `-segments segments` | `16` | curve and tube subdivision segments (6..48) |
| `-slats slats` | `5` | deck or planking slats count (3..12) |
| `-steel-color color` | `#c8cfd6` | steel runners, frame, and hardware color in #RRGGBB hex |
| `-width width` | `0.54` | overall sled width in meters (> 0) |
| `-wood-color color` | `#c68b4a` | varnished wood slats, deck, or hull color in #RRGGBB hex |

## kiln meshcarriage

Generate procedural historical and fantasy carriage GLBs (landau, hansom, fairytale, imperial, noble).

```sh
kiln meshcarriage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | lacquered/painted coach body color in #RRGGBB hex (empty uses preset default) |
| `-front-wheel-radius radius` |  | front spoked wheel radius in meters (0 uses preset default, otherwise 0.20..1.40) |
| `-height height` |  | overall carriage height in meters (0 uses preset default, otherwise 1.0..6.0) |
| `-hood-open open` | `0.35` | folding hood, apron door, or blind open amount (0..1) |
| `-iron-color color` |  | forged iron wheel rim, axle, and spring color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | include brass carriage lanterns with emissive glow |
| `-length length` |  | overall carriage length in meters (0 uses preset default, otherwise 1.2..10.0) |
| `-light-color color` |  | emissive lantern and crystal window color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `landau` | carriage preset: landau, hansom, fairytale, imperial, or noble |
| `-rear-wheel-radius radius` |  | rear spoked wheel radius in meters (0 uses preset default, otherwise 0.25..1.60) |
| `-seat-color color` |  | tufted velvet upholstery and leather hood color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and hardware variation |
| `-segments segments` | `16` | radial curve segments (8..48) |
| `-spokes count` | `12` | spokes per wheel count (6..24) |
| `-trim-color color` |  | gilded brass trim and finial color in #RRGGBB hex (empty uses preset default) |
| `-width width` |  | overall track width in meters (0 uses preset default, otherwise 0.8..5.0) |
| `-wood-color color` |  | wooden wheel spoke, shaft, and roof color in #RRGGBB hex (empty uses preset default) |

## kiln meshdrumkit

Generate procedural acoustic, heavy-metal, jazz, electronic, and taiko drum kit GLBs.

```sh
kiln meshdrumkit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bass-radius radius` |  | bass or main drum radius in meters (0 uses preset default) |
| `-chrome-color color` |  | chrome hardware, rack, or trestle color in #RRGGBB hex (empty uses preset default) |
| `-cymbal-color color` |  | spun-bronze cymbal or brass color in #RRGGBB hex (empty uses preset default) |
| `-cymbals cymbals` |  | number of cymbals including hi-hat (0 uses preset default, 1..8) |
| `-head-color color` |  | drumhead, mesh, or hide color in #RRGGBB hex (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `rock` | drum kit preset: rock, metal, jazz, electronic, or taiko |
| `-scale scale` | `1` | overall kit scale multiplier (> 0) |
| `-seat-color color` |  | throne leather, rope, or accent color in #RRGGBB hex (empty uses preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and stick variation |
| `-segments segments` | `24` | radial segments for drum shells and cymbals (8..48) |
| `-shell-color color` |  | drum shell or barrel color in #RRGGBB hex (empty uses preset default) |
| `-throne` | `true` | include cushioned drummer throne or performer stool |
| `-toms toms` |  | number of toms or secondary drums (0 uses preset default, 1..8) |

## kiln meshguitar

Generate procedural electric, acoustic, flyingv, bass guitar, and medieval lute GLBs.

```sh
kiln meshguitar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional #RRGGBB hex override for the guitar body or soundboard |
| `-body-depth depth` |  | body depth in meters (0 uses preset default, 0.015..0.50) |
| `-body-width width` |  | body width in meters (0 uses preset default, 0.12..1.20) |
| `-chrome-color #RRGGBB` |  | optional #RRGGBB hex override for pickups, bridge, tuners, and frets |
| `-frets frets` |  | number of frets (0 uses preset default, 8..28) |
| `-guard-color #RRGGBB` |  | optional #RRGGBB hex override for the pickguard, fretboard, or rosette |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall instrument length in meters (0 uses preset default, 0.35..3.00) |
| `-neck-color #RRGGBB` |  | optional #RRGGBB hex override for the neck, headstock, or lute bowl |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `electric` | instrument preset: electric, acoustic, flyingv, bass, or lute |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `24` | curve and radial resolution segments (8..64) |
| `-stand` | `true` | include a grounded display stand (tubular A-frame or wooden lute cradle) |
| `-string-color #RRGGBB` |  | optional #RRGGBB hex override for strings and A-frame stand tubing |
| `-strings strings` |  | number of strings (0 uses preset default, 4..12) |

## kiln meshgramophone

Generate procedural antique gramophone and phonograph GLBs (victorian, cylinder, victrola, portable, steampunk).

```sh
kiln meshgramophone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-height height` | `0.18` | plinth or cabinet height in meters (> 0) |
| `-base-width width` | `0.36` | plinth or cabinet width in meters (> 0) |
| `-brass-color color` | `#d4a63a` | horn, tonearm, crank, and hardware color in #RRGGBB hex |
| `-crank-angle angle` | `35` | side wind-up crank angle in degrees |
| `-felt-color color` | `#1d5e3a` | turntable felt mat and acoustic cloth color in #RRGGBB hex |
| `-horn-flutes flutes` | `8` | number of morning-glory horn flutes (0..24) |
| `-horn-length length` | `0.48` | acoustic horn length in meters (> 0) |
| `-horn-radius radius` | `0.22` | acoustic horn bell mouth radius in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-label-color color` | `#b82028` | record center paper label and emblem color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `victorian` | gramophone preset: victorian, cylinder, victrola, portable, or steampunk |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-segments segments` | `24` | radial lathe and cylinder segments (8..64) |
| `-vinyl-color color` | `#141418` | 78-RPM shellac record or wax cylinder color in #RRGGBB hex |
| `-wood-color color` | `#5c2e16` | plinth wood or suitcase leatherette color in #RRGGBB hex |

## kiln meshserverrack

Generate procedural datacenter, network, retro tape mainframe, tactical, and quantum AI server rack GLBs.

```sh
kiln meshserverrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables` | `true` | include patch cables, conduits, or liquid-coolant tubes |
| `-chassis-color #RRGGBB` |  | optional #RRGGBB override for cabinet/frame steel material |
| `-depth depth` |  | cabinet depth in meters (0 uses preset default) |
| `-door-open angle` |  | front door opening angle in degrees \[0, 135\] |
| `-glass-color #RRGGBB` |  | optional #RRGGBB override for tinted glass door/window material |
| `-height height` |  | cabinet height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-a-color #RRGGBB` |  | optional #RRGGBB override for primary emissive status LEDs / coolant tubes |
| `-led-b-color #RRGGBB` |  | optional #RRGGBB override for secondary emissive status LEDs |
| `-metal-color #RRGGBB` |  | optional #RRGGBB override for brushed aluminum faceplates and hardware |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `datacenter` | server rack preset: datacenter, network, retro, tactical, or quantum |
| `-seed seed` | `1` | deterministic PRNG seed for blade layout, LEDs, and cables |
| `-segments segments` | `14` | radial segments for cylinders, reels, and cables (6..48) |
| `-units count` |  | rack unit count U in \[4, 48\] (0 uses preset default) |
| `-width width` |  | cabinet width in meters (0 uses preset default) |

## kiln meshjukebox

Generate procedural jukebox hero prop GLBs (wurlitzer, chrome, wallbox, cyberpunk, steampunk).

```sh
kiln meshjukebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buttons buttons` |  | selection bank push-buttons (4..40, 0 = preset default) |
| `-chrome-color color` |  | mirror chrome or brass trim color in #RRGGBB hex (empty = preset default) |
| `-depth depth` |  | cabinet depth in meters (0 = preset default) |
| `-grille-color color` |  | speaker grille cloth or baffle color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | overall prop height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-neon-a-color color` |  | primary emissive neon color in #RRGGBB hex (empty = preset default) |
| `-neon-b-color color` |  | secondary emissive neon or title backlight color in #RRGGBB hex (empty = preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `wurlitzer` | jukebox preset: wurlitzer, chrome, wallbox, cyberpunk, or steampunk |
| `-records records` |  | visible vinyl records, pages, bars, or gears (1..24, 0 = preset default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical and light variation |
| `-segments segments` | `20` | radial arch and dome segments (8..64) |
| `-width width` |  | cabinet width in meters (0 = preset default) |
| `-wood-color color` |  | cabinet wood, paint, or chassis color in #RRGGBB hex (empty = preset default) |

## kiln meshpiano

Generate procedural concert grand, saloon upright, Baroque harpsichord, Rhodes electric, and synth workstation piano GLBs.

```sh
kiln meshpiano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include matching tufted bench or wooden swivel stool |
| `-black-key-color color` |  | ebony black key color in #RRGGBB hex |
| `-body-color color` |  | piano case color in #RRGGBB hex (empty uses preset default) |
| `-brass-color color` |  | brass harp, pedal, hinge, or chrome hardware color in #RRGGBB hex |
| `-felt-color color` |  | soundboard felt, bench cushion, or emissive synth LCD color in #RRGGBB hex |
| `-height height` |  | closed case height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | front-to-back case length in meters (0 uses preset default) |
| `-lid-angle angle` | `35` | propped lid opening angle in degrees (0..75) |
| `-o file` |  | output GLB file (required) |
| `-octaves octaves` |  | keyboard octaves (2..8, 0 uses preset default) |
| `-preset preset` | `grand` | piano preset: grand, upright, harpsichord, electric, or synth |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | curve and lathe segments (8..64) |
| `-white-key-color color` |  | ivory white key color in #RRGGBB hex |
| `-width width` |  | left-to-right case width in meters (0 uses preset default) |

## kiln meshmicroscope

Generate procedural multi-material laboratory microscope GLBs (lab, antique, stereo, electron, scifi).

```sh
kiln meshmicroscope [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle angle` |  | stand arm / viewing head tilt angle in degrees (-35..35) |
| `-body-color #RRGGBB` |  | optional primary frame sRGB #RRGGBB color override |
| `-glass-color #RRGGBB` |  | optional optical lenses and glass slide sRGB #RRGGBB color override |
| `-height height` |  | base prop height in meters before -scale (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color #RRGGBB` |  | optional emissive illuminator, monitor, or hologram sRGB #RRGGBB color override |
| `-metal-color #RRGGBB` |  | optional chrome/brass barrels and knobs sRGB #RRGGBB color override |
| `-o file` |  | output GLB file (required) |
| `-objectives int` |  | number of objective barrels on turret/array (0 = preset default; otherwise 1..6) |
| `-preset preset` | `lab` | microscope preset: lab, antique, stereo, electron, or scifi |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial lathe/cylinder segments (8..64) |
| `-slide` | `true` | include glass specimen slide, cover slip, and spring clips |
| `-stage-color #RRGGBB` |  | optional matte specimen stage and trim sRGB #RRGGBB color override |

## kiln meshcamera

Generate procedural 35mm SLR, twin-reel cinema, CCTV surveillance, bellows field, and cinema rig camera GLBs.

```sh
kiln meshcamera [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | camera body or wood color in #RRGGBB hex; defaults to preset palette |
| `-chrome-color color` |  | chrome, brass, or metal hardware color in #RRGGBB hex; defaults to preset palette |
| `-glass-color color` |  | optical lens glass color in #RRGGBB hex; defaults to preset palette |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leather-color color` |  | leatherette, bellows, or grip color in #RRGGBB hex; defaults to preset palette |
| `-led-color color` |  | emissive recording/IR LED or monitor color in #RRGGBB hex; defaults to preset palette |
| `-lens-length length` | `1` | lens barrel length multiplier (0.3..3.0) |
| `-lens-radius radius` | `1` | lens barrel radius multiplier (0.5..2.0) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `slr` | camera preset: slr, cinema, cctv, bellows, or rig |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `24` | radial cylinder and lens segments (8..64) |
| `-tilt angle` |  | camera head pitch angle in degrees (-60..60) |
| `-tripod` |  | mount camera on a 3-leg tripod stand (defaults true for cinema and bellows) |

## kiln meshconsole

Generate procedural control console GLBs (bridge, nuclear, studio, radar, retro).

```sh
kiln meshconsole [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buttons buttons` | `24` | number of backlit buttons, keys, or EQ buttons (0..96) |
| `-chassis-color color` |  | console chassis/desk color in #RRGGBB hex (defaults to preset palette) |
| `-depth depth` | `0.9` | overall console depth in meters (> 0) |
| `-faders faders` | `8` | number of faders, throttle levers, switches, or faders (0..32) |
| `-height height` | `1.15` | overall console height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-a-color color` |  | primary emissive indicator/SCRAM color in #RRGGBB hex |
| `-led-b-color color` |  | secondary emissive indicator/status color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `bridge` | console preset: bridge, nuclear, studio, radar, or retro |
| `-screen-color color` |  | emissive display, CRT, or gauge backlight color in #RRGGBB hex |
| `-screens screens` | `2` | number of monitors, radar scopes, or dial/VU screens (0..6) |
| `-seed seed` | `1` | deterministic PRNG seed for control and indicator variation |
| `-segments segments` | `16` | radial curvature segments (8..64) |
| `-trim-color color` |  | brushed metal trim, bezel, and hardware color in #RRGGBB hex |
| `-width width` | `1.8` | overall console width in meters (> 0) |

## kiln meshprojector

Generate procedural cinema, carousel, digital, magic-lantern, and holographic projector GLBs.

```sh
kiln meshprojector [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam-length length` | `0.65` | volumetric projection beam length in meters (0..5, 0 disables beam) |
| `-body-color #RRGGBB` |  | optional housing body sRGB #RRGGBB color override |
| `-glass-color #RRGGBB` |  | optional optical lens glass sRGB #RRGGBB color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lens-length length` | `0.14` | optical lens barrel length in meters (0.03..0.60) |
| `-light-color #RRGGBB` |  | optional emissive lamp and beam sRGB #RRGGBB color override |
| `-metal-color #RRGGBB` |  | optional metallic hardware/brass sRGB #RRGGBB color override |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `cinema` | projector preset: cinema, carousel, digital, magiclantern, or holo |
| `-reel-color #RRGGBB` |  | optional film reel/tray/fin sRGB #RRGGBB color override |
| `-reel-radius radius` | `0.16` | film reel or slide tray radius in meters (0.04..0.50) |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for film fill, slide, and holo variation |
| `-segments segments` | `24` | radial segments for cylindrical optics and reels (8..64) |
| `-tilt-angle degrees` |  | head pitch tilt degrees (-45..45, positive pitches upward) |

## kiln meshtelevision

Generate procedural television and CCTV monitor stack GLBs (vintage, crt80s, oled, spaceage, stack).

```sh
kiln meshtelevision [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antenna` | `true` | add rabbit-ear / dipole television antenna |
| `-bezel-color color` |  | override bezel, controls, and cable color in #RRGGBB hex |
| `-cabinet-color color` |  | override main cabinet color in #RRGGBB hex |
| `-chrome-color color` |  | override chrome, brass, and aluminum hardware color in #RRGGBB hex |
| `-depth depth` |  | override overall depth in meters (0 uses preset default, else 0.05..20) |
| `-glow-color color` |  | override emissive screen glow color in #RRGGBB hex |
| `-height height` |  | override overall height in meters (0 uses preset default, else 0.05..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-legs` | `true` | add splayed legs, pedestal stand, rubber feet, or rack base |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `vintage` | television preset: vintage, crt80s, oled, spaceage, or stack |
| `-screen-color color` |  | override dark screen glass color in #RRGGBB hex |
| `-screen-on` | `true` | enable glowing emissive screen phosphor and power indicator |
| `-seed seed` | `1` | deterministic PRNG seed for dial, antenna, and stack variation |
| `-segments segments` | `16` | curved screen, dial, and cylinder tessellation segments (8..48) |
| `-width width` |  | override overall width in meters (0 uses preset default, else 0.05..20) |

## kiln meshchemistry

Generate procedural chemistry lab distillation glassware, alchemist retort, mad-scientist Tesla fluid, test-tube rack, and bioreactor GLBs.

```sh
kiln meshchemistry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flame-color color` |  | burner flame, coals, plasma arc, or readout color in #RRGGBB hex (preset default if empty) |
| `-flasks count` | `2` | auxiliary flasks or reagent vessels count (1..6) |
| `-fluid-a-color color` |  | primary chemical reagent A color in #RRGGBB hex (preset default if empty) |
| `-fluid-b-color color` |  | secondary chemical reagent B color in #RRGGBB hex (preset default if empty) |
| `-glass-color color` |  | borosilicate laboratory glass color in #RRGGBB hex (preset default if empty) |
| `-height height` | `0.56` | overall apparatus height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `distillation` | apparatus preset: distillation, alchemist, madlab, rack, or bioreactor |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for fluid levels and spark variation |
| `-segments segments` | `20` | radial lathe segments (8..64) |
| `-stand-color color` |  | stand, tray, rack, or chassis color in #RRGGBB hex (preset default if empty) |
| `-tubes count` | `6` | test tubes, condenser coil turns, or feed tubes count (2..16) |
| `-width width` | `0.78` | bench footprint width in meters (> 0) |

## kiln meshradio

Generate a procedural vintage cathedral, boombox, military, Bakelite, or ham radio GLB.

```sh
kiln meshradio [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional sRGB #RRGGBB override for knobs, handset, and trim accents |
| `-antenna-length length` |  | whip antenna length in metres (0 uses preset default) |
| `-body-color #RRGGBB` |  | optional sRGB #RRGGBB override for radio cabinet casing |
| `-chrome-color #RRGGBB` |  | optional sRGB #RRGGBB override for chrome trims, louvers, and antenna |
| `-depth depth` |  | cabinet depth in metres (0 uses preset default) |
| `-dial-color #RRGGBB` |  | optional sRGB #RRGGBB override for backlit frequency dial and VU meters |
| `-dial-glow intensity` | `1` | emissive backlit dial and meter intensity (0..4, 0 disables glow) |
| `-grille-color #RRGGBB` |  | optional sRGB #RRGGBB override for speaker cloth and perforated grille |
| `-height height` |  | cabinet height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knobs knobs` |  | number of rotary tuning knobs (0 uses preset default, 1..12) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `cathedral` | radio preset: cathedral, boombox, military, bakelite, or ham |
| `-seed seed` | `1` | deterministic PRNG seed for dial needles, knobs, and switch states |
| `-segments segments` | `20` | radial curve segments (8..64) |
| `-width width` |  | cabinet width in metres (0 uses preset default) |

## kiln meshorgan

Generate procedural pipe and console organ GLBs (cathedral, hammond, baroque, haunted, theater).

```sh
kiln meshorgan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include a matching grounded organ bench in front of the console |
| `-depth depth` |  | overall organ depth in meters (0 = preset default) |
| `-glow-color color` |  | optional emissive lamp/candle/tab color override in #RRGGBB hex |
| `-gold-color color` |  | optional gilded trim/hardware color override in #RRGGBB hex |
| `-height height` |  | overall organ height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key-color color` |  | optional ivory key/candle color override in #RRGGBB hex |
| `-manuals manuals` |  | number of keyboard manuals (0 = preset default, or 1..5) |
| `-o file` |  | output GLB file (required) |
| `-pipe-color color` |  | optional organ pipe/metal color override in #RRGGBB hex |
| `-pipe-count pipes` |  | number of facade organ pipes or drawbars (0 = preset default, or 5..96) |
| `-preset preset` | `cathedral` | organ preset: cathedral, hammond, baroque, haunted, or theater |
| `-seed seed` | `1` | deterministic PRNG seed for drawstop, drawbar, and candle variation |
| `-segments segments` | `16` | radial segments for cylindrical pipes, turned legs, and finials (6..48) |
| `-width width` |  | overall organ width in meters (0 = preset default) |
| `-wood-color color` |  | optional organ case wood color override in #RRGGBB hex |

## kiln meshsupercomputer

Generate procedural supercomputer centerpiece GLBs (cray, quantum, exascale, aicore, nasa).

```sh
kiln meshsupercomputer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#b8252a` | glossy trim panel and armor color in #RRGGBB hex |
| `-bench-color color` | `#3a2c26` | leather bench and console pad color in #RRGGBB hex |
| `-cables cables` | `16` | number of coaxial cables, cooling hoses, or data conduits (0..48) |
| `-chassis-color color` | `#232830` | anodized chassis and frame color in #RRGGBB hex |
| `-columns columns` | `12` | number of cabinet columns or rack bays (4..24) |
| `-glow-color color` | `#2ef2ff` | emissive LED, coolant, and AI core color in #RRGGBB hex |
| `-gold-color color` | `#d4a63a` | polished gold/copper stage and busbar color in #RRGGBB hex |
| `-height height` | `2.15` | overall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `cray` | supercomputer preset: cray, quantum, exascale, aicore, or nasa |
| `-radius radius` | `1.35` | footprint radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for status light and cable variation |
| `-segments segments` | `24` | radial segments (8..64) |
| `-stages stages` | `5` | number of thermal stages, blade tiers, or lattice rings (2..10) |

## kiln meshsaxophone

Generate procedural saxophone musical prop GLBs (alto, tenor, baritone, soprano, stage).

```sh
kiln meshsaxophone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell-radius multiplier` | `1` | acoustic bell flare radius multiplier (> 0) |
| `-brass-color color` | `#d8aa38` | lacquered brass or gold keywork color in #RRGGBB hex |
| `-cork-color color` | `#c69862` | neck cork and cane reed color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keys` | `true` | include mother-of-pearl key cups, rod linkages, and bell key guards |
| `-mouthpiece-color color` | `#16161a` | ebonite mouthpiece and rubber pad color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pearl-color color` | `#f2efe6` | iridescent mother-of-pearl key inlay color in #RRGGBB hex |
| `-preset preset` | `alto` | saxophone preset: alto, tenor, baritone, soprano, or stage |
| `-scale multiplier` | `1` | overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial tube segments (8..64) |
| `-stand` | `true` | include folding tubular tripod saxophone stand |
| `-stand-color color` | `#222428` | tubular steel tripod stand color in #RRGGBB hex |

## kiln meshharp

Generate procedural harp and lyre GLBs (concert, celtic, lyre, elven, laser).

```sh
kiln meshharp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall prop depth in meters (0 = preset default) |
| `-glow-color color` |  | emissive glow color in #RRGGBB hex (empty = preset default) |
| `-gold-color color` |  | gilded/trim material color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | overall prop height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pedals pedals` | `-1` | number of foot pedals (-1 = preset default: 7 for concert, 0 for others; 0..9) |
| `-preset preset` | `concert` | harp preset: concert, celtic, lyre, elven, or laser |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `16` | radial and curve segments (6..64) |
| `-soundboard-color color` |  | soundboard material color in #RRGGBB hex (empty = preset default) |
| `-string-color color` |  | string material color in #RRGGBB hex (empty = preset default) |
| `-strings strings` |  | number of strings (0 = preset default; 4..64) |
| `-width width` |  | overall prop width in meters (0 = preset default) |
| `-wood-color color` |  | frame/wood material color in #RRGGBB hex (empty = preset default) |

## kiln meshtrumpet

Generate procedural brass trumpet, herald fanfare trumpet, cavalry bugle, French horn, and flugelhorn GLBs (jazz, herald, bugle, frenchhorn, flugelhorn).

```sh
kiln meshtrumpet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banner` | `true` | attach hanging embroidered heraldic banner on herald preset |
| `-banner-color color` | `#9e1b24` | heraldic cloth banner color in #RRGGBB hex |
| `-bell-radius radius` | `0.062` | flared acoustic bell rim radius in meters (> 0) |
| `-brass-color color` | `#d8a638` | polished golden brass tubing and bell color in #RRGGBB hex |
| `-cord-color color` | `#b2222c` | braided cavalry bugle cord and tassel color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `0.48` | nominal instrument length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pearl-color color` | `#f2efe8` | mother-of-pearl valve button inlay color in #RRGGBB hex |
| `-preset preset` | `jazz` | trumpet preset: jazz, herald, bugle, frenchhorn, or flugelhorn |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and cloth variation |
| `-segments segments` | `20` | radial tube and lathe segments (8..64) |
| `-silver-color color` | `#d8dce2` | silver-plated body, chrome slide, and mouthpiece color in #RRGGBB hex |
| `-valves valves` | `3` | number of piston or rotary valves (0..4) |

## kiln meshmainframe

Generate procedural retro and sci-fi mainframe computer bank GLBs (ibm360, bunker, vaulttec, pdp, cyberpunk).

```sh
kiln meshmainframe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | secondary panel, door, and console color in #RRGGBB hex (empty uses preset default) |
| `-bays bays` | `3` | number of cabinet bays (1..8) |
| `-chassis-color color` |  | painted steel cabinet color in #RRGGBB hex (empty uses preset default) |
| `-depth depth` | `1.05` | overall mainframe depth in meters (> 0) |
| `-glass-color color` |  | tinted glass window, CRT, and tube color in #RRGGBB hex (empty uses preset default) |
| `-height height` | `2.05` | overall mainframe height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-a-color color` |  | primary emissive LED, CRT trace, or conduit color in #RRGGBB hex (empty uses preset default) |
| `-led-b-color color` |  | secondary emissive status lamp or filament color in #RRGGBB hex (empty uses preset default) |
| `-lights lights` | `16` | status indicator lights per register row (0..64) |
| `-metal-color color` |  | brushed metal trim, hub, and hardware color in #RRGGBB hex (empty uses preset default) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `ibm360` | mainframe preset: ibm360, bunker, vaulttec, pdp, or cyberpunk |
| `-reels reels` | `2` | magnetic tape reels per tape bay (0..8) |
| `-seed seed` | `1` | deterministic PRNG seed for lamp states and reel angles |
| `-segments segments` | `20` | radial segments for tape reels, dials, and tubes (8..64) |
| `-width width` | `2.8` | overall mainframe bank width in meters (> 0) |

## kiln meshpinball

Generate procedural pinball machine and tabletop bagatelle GLBs (arcade, retro, scifi, horror, tabletop).

```sh
kiln meshpinball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bumpers bumpers` | `3` | number of playfield pop bumpers or tabletop pockets (1..8) |
| `-cabinet-color color` |  | cabinet and backbox color in #RRGGBB hex (empty = preset default) |
| `-chrome-color color` |  | chrome legs, rails, plunger, and pinball color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | overall machine height in meters (0 uses preset default, else 0.10..3.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | cabinet length along Z in meters (0 uses preset default, else 0.30..3.00) |
| `-neon-a color` |  | primary emissive translight and bumper color in #RRGGBB hex (empty = preset default) |
| `-neon-b color` |  | secondary emissive score display and accent color in #RRGGBB hex (empty = preset default) |
| `-o file` |  | output GLB file (required) |
| `-playfield-color color` |  | playfield deck color in #RRGGBB hex (empty = preset default) |
| `-playfield-slope degrees` |  | playfield incline degrees (0 uses preset default, else 2.0..20.0) |
| `-preset preset` | `arcade` | pinball preset: arcade, retro, scifi, horror, or tabletop |
| `-ramps ramps` | `1` | number of elevated playfield ramps (0..3) |
| `-seed seed` | `1` | deterministic PRNG seed for playfield layout variation |
| `-segments segments` | `16` | radial segments for curved parts (8..48) |
| `-width width` |  | cabinet width along X in meters (0 uses preset default, else 0.20..2.00) |

## kiln meshpooltable

Generate procedural billiard, pool, snooker, barbox, and carom table GLBs (classic, snooker, barbox, modern, carom).

```sh
kiln meshpooltable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls` | `true` | include billiard, snooker, or carom balls on the baize |
| `-brass-color color` |  | brass/chrome casting and hardware color in #RRGGBB hex (empty = preset default) |
| `-cue-color color` |  | wooden cue shaft and rack color in #RRGGBB hex (empty = preset default) |
| `-cues` | `true` | include resting wooden pool cues and chalk cube |
| `-felt-color color` |  | baize playing cloth color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | overall table height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall table length in meters (0 = preset default) |
| `-o file` |  | output GLB file (required) |
| `-pocket-color color` |  | leather drop pocket and bumper color in #RRGGBB hex (empty = preset default) |
| `-preset preset` | `classic` | table preset: classic, snooker, barbox, modern, or carom |
| `-rack` | `true` | include wooden triangle ball rack |
| `-seed seed` | `1` | deterministic PRNG seed for ball and cue placement variation |
| `-segments segments` | `16` | radial lathe and sphere segments (8..48) |
| `-width width` |  | overall table width in meters (0 = preset default) |
| `-wood-color color` |  | table frame, rail, and leg color in #RRGGBB hex (empty = preset default) |

## kiln meshslotmachine

Generate procedural casino slot machine and pachinko arcade GLBs (vegas, modern, antique, pachinko, cyberpunk).

```sh
kiln meshslotmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cabinet-color color` |  | cabinet body color in #RRGGBB hex (default per preset) |
| `-chrome-color color` |  | chrome, brass, or metal trim color in #RRGGBB hex (default per preset) |
| `-depth depth` | `0.56` | cabinet depth in meters (> 0) |
| `-height height` | `1.72` | overall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lever-angle angle` | `22` | side pull-lever or launch knob angle in degrees (-15..75) |
| `-neon-a color` |  | primary emissive marquee/trim color in #RRGGBB hex (default per preset) |
| `-neon-b color` |  | secondary emissive button/accent color in #RRGGBB hex (default per preset) |
| `-o file` |  | output GLB file (required) |
| `-preset preset` | `vegas` | slot machine preset: vegas, modern, antique, pachinko, or cyberpunk |
| `-reel-color color` |  | reel drum or playfield color in #RRGGBB hex (default per preset) |
| `-reels reels` | `3` | number of spinning symbol reels (1..5) |
| `-seed seed` | `1` | deterministic PRNG seed for reel phase and detail variation |
| `-segments segments` | `20` | radial segments for curved parts (8..64) |
| `-stool` |  | include a padded swivel casino stool in front of the cabinet |
| `-width width` | `0.62` | cabinet width in meters (> 0) |

## kiln meshchessboard

Generate procedural Staunton, parlor table, marble, holo, and medieval chessboard and chess set GLBs.

```sh
kiln meshchessboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-board-size float` | `0.48` | playing grid width or circular diameter in meters (> 0) |
| `-clock` | `true` | add an analog dual-dial chess clock or holo turn timer |
| `-dark-piece-color color` |  | dark chess pieces color in #RRGGBB hex (empty = preset default) |
| `-dark-square-color color` |  | dark square color in #RRGGBB hex (empty = preset default) |
| `-frame-color color` |  | board frame or pedestal color in #RRGGBB hex (empty = preset default) |
| `-height height` |  | board or table surface height in meters (0 = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-piece-color color` |  | light chess pieces color in #RRGGBB hex (empty = preset default) |
| `-light-square-color color` |  | light square color in #RRGGBB hex (empty = preset default) |
| `-o file` |  | output GLB file (required) |
| `-piece-scale scale` | `1` | chess piece size scale multiplier (> 0) |
| `-pieces` | `true` | populate the board with all 32 sculpted chess pieces |
| `-preset preset` | `staunton` | chessboard preset: staunton, table, marble, holo, or medieval |
| `-seed seed` | `1` | deterministic PRNG seed for subtle piece placement variation |
| `-segments segments` | `16` | radial lathe segments (8..64) |

## kiln meshbowling

Generate procedural bowling alley lane, pinset, ball rack, and skittles GLBs (lane, cosmic, pinset, ballrack, skittles).

```sh
kiln meshbowling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ball-color color` | `#1b4fd8` | primary bowling ball color in #RRGGBB hex |
| `-balls balls` | `4` | number of bowling balls (0..12) |
| `-gutter-color color` | `#1e2026` | gutter, pinsetter hood, and hardware color in #RRGGBB hex |
| `-gutters` | `true` | include recessed side gutters and outer capping rails |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `14` | lane or prop length in meters (> 0) |
| `-neon-color color` | `#00e5ff` | emissive scoreboard and cosmic neon color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pin-color color` | `#f2efe8` | bowling pin body color in #RRGGBB hex |
| `-pins pins` | `10` | number of bowling pins in the rack (0..10) |
| `-preset preset` | `lane` | bowling preset: lane, cosmic, pinset, ballrack, or skittles |
| `-seed seed` | `1` | deterministic PRNG seed for pin, ball, and palette variation |
| `-segments segments` | `16` | radial lathe and sphere segments (8..64) |
| `-stripe-color color` | `#cc2229` | pin neck stripe, arrow inlay, and vinyl trim color in #RRGGBB hex |
| `-width width` | `1.6` | lane or prop width in meters (> 0) |
| `-wood-color color` | `#d8a45c` | maple or oak wood deck color in #RRGGBB hex |

## kiln meshroulette

Generate procedural casino roulette table and spinning wheel GLBs (casino, wheel, saloon, modern, scifi).

```sh
kiln meshroulette [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-black-color color` | `#181a1e` | black wheel pocket and bumper rail color in #RRGGBB hex |
| `-brass-color color` | `#d4a842` | turret, frets, and hardware color in #RRGGBB hex |
| `-chips stacks` | `12` | number of casino chip stacks on the betting layout (0..48) |
| `-felt-color color` | `#0f6b3a` | betting baize felt color in #RRGGBB hex |
| `-green-color color` | `#148844` | zero pocket and green chip color in #RRGGBB hex |
| `-height height` | `0.9` | overall table or wheel height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.45` | overall table length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pockets pockets` | `37` | number of wheel pockets (12..48; 37 European, 38 American) |
| `-preset preset` | `casino` | roulette preset: casino, wheel, saloon, modern, or scifi |
| `-red-color color` | `#b81d24` | red wheel pocket and chip color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for chip stacks and ball placement |
| `-segments segments` | `32` | radial lathe segments (8..64) |
| `-spin-angle angle` |  | wheel rotor spin angle in degrees |
| `-wheel-radius radius` | `0.42` | roulette wheel bowl outer radius in meters (> 0) |
| `-width width` | `1.25` | overall table width in meters (> 0) |
| `-wood-color color` | `#5a2414` | table wood, lacquer, or alloy color in #RRGGBB hex |

## kiln meshgym

Generate procedural gym and fitness equipment GLBs (powerrack, cable, dumbbells, calisthenics, cardio).

```sh
kiln meshgym [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#d62828` | accent trim, J-hooks, and LED console tint color in #RRGGBB hex |
| `-bench` | `true` | include adjustable leather-padded weight bench where applicable |
| `-chrome-color color` | `#d4d8de` | brushed/knurled chrome bar and handle color in #RRGGBB hex |
| `-depth depth` | `1.55` | reference equipment depth in meters (> 0) |
| `-frame-color color` | `#1e2126` | powder-coated steel frame color in #RRGGBB hex |
| `-height height` | `2.2` | reference equipment height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pad-color color` | `#242024` | stitched leather bench and saddle color in #RRGGBB hex |
| `-plates int` | `3` | weight plate pairs, stack density, or dumbbell rack fill (0..8) |
| `-preset preset` | `powerrack` | gym equipment preset: powerrack, cable, dumbbells, calisthenics, or cardio |
| `-rubber-color color` | `#181a1e` | matte rubber plates, mat, and belt color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle angle and hardware variation |
| `-segments segments` | `20` | radial subdivision segments (8..64) |
| `-width width` | `1.45` | reference equipment width in meters (> 0) |

## kiln meshboxing

Generate procedural boxing ring, MMA octagon cage, and gym bag GLBs (ring, octagon, gymbag, vintage, cyber).

```sh
kiln meshboxing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blue-color color` | `#1f4ea8` | blue corner pad, speed bag, or cyan beam color in #RRGGBB hex |
| `-canvas-color color` | `#d8d4c8` | taut canvas mat or combat deck color in #RRGGBB hex |
| `-deck-height elevation` | `1` | platform deck elevation in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#8c96a2` | brushed steel posts, turnbuckles, cage, and chains color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-post-height height` | `1.45` | corner post or cage height above deck in meters (> 0) |
| `-preset preset` | `ring` | arena preset: ring, octagon, gymbag, vintage, or cyber |
| `-red-color color` | `#c82428` | red corner pad, leather bag, or magenta beam color in #RRGGBB hex |
| `-ropes count` | `4` | horizontal perimeter rope count (2..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-segments segments` | `16` | radial mesh segments (6..48) |
| `-size width` | `6.1` | ring or arena width in meters (> 0) |
| `-skirt-color color` | `#1b2a4a` | platform apron skirt or timber base color in #RRGGBB hex |
| `-stairs` | `true` | include entry stairs or conditioning step box |
| `-stools` | `true` | include corner fighter stools and ringside bell |
| `-white-color color` | `#eceae4` | neutral corner pad, rope, or strap color in #RRGGBB hex |

## kiln meshbasketball

Generate procedural NBA arena hoop, streetball gooseneck hoop, portable driveway hoop, indoor half-court, and Pop-A-Shot arcade basketball GLBs.

```sh
kiln meshbasketball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backboard-height height` | `1.07` | backboard height in meters (> 0) |
| `-backboard-width width` | `1.83` | backboard width in meters (> 0) |
| `-ball` | `true` | include ribbed leather basketball(s) with black seams |
| `-ball-color color` |  | pebbled leather basketball color in #RRGGBB hex (default: preset palette) |
| `-glass-color color` |  | tempered glass, acrylic, or backboard panel color in #RRGGBB hex (default: preset palette) |
| `-height height` | `3.05` | rim height above floor in meters (> 0; scales arcade unit proportionally) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net-color color` |  | braided nylon or metallic chain net color in #RRGGBB hex (default: preset palette) |
| `-o file` |  | output GLB file (required) |
| `-pad-color color` |  | protective foam padding, ballast base, or ramp color in #RRGGBB hex (default: preset palette) |
| `-post-color color` |  | steel stanchion, gooseneck, or frame color in #RRGGBB hex (default: preset palette) |
| `-preset preset` | `arena` | basketball prop preset: arena, streetball, driveway, court, or arcade |
| `-rim-color color` |  | breakaway steel rim color in #RRGGBB hex (default: preset palette) |
| `-rim-radius radius` | `0.229` | breakaway steel rim radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ball placement and clock variation |
| `-segments segments` | `20` | radial mesh segments for poles, rims, and basketballs (8..48) |
| `-shot-clock` | `true` | include glowing LED 24-second shot clock or arcade scoreboard |

## kiln meshviolin

Generate procedural concert violin, viola, cello, double bass, baroque, and electric string instrument GLBs.

```sh
kiln meshviolin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bow` | `true` | include horsehair bow resting beside the instrument |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `violin` | instrument preset: violin, viola, cello, doublebass, baroque, or electric |
| `-scale scale` | `1` | uniform scale factor (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wood/peg/bow variation |
| `-stand` |  | include collapsible instrument stand |
| `-strings strings` | `4` | number of strings (4 or 5) |
| `-varnish finish` | `amber` | varnish finish: amber, crimson, ebony, natural, or sunburst |

## kiln meshsoccer

Generate procedural soccer goal, net, corner flags, dugout shelter, and ball prop GLBs (regulation, futsal, street, training, dugout, beach).

```sh
kiln meshsoccer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `1` | number of paneled soccer balls placed around the goal (0..12) |
| `-cones` |  | include agility training cones (enabled by default for training preset) |
| `-depth depth` |  | rear stanchion and net depth in meters (0 uses preset default) |
| `-flags` |  | include corner flags (enabled by default for dugout preset) |
| `-goal-height height` |  | goal crossbar height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net` | `true` | include braided net or cage mesh geometry |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `regulation` | soccer prop preset: regulation, futsal, street, training, dugout, or beach |
| `-seed seed` | `1` | deterministic PRNG seed for ball, cone, and net variation |
| `-width width` |  | goal mouth width in meters (0 uses preset default) |

## kiln meshbaseball

Generate procedural baseball backstop, dugout, batting cage, mound, bat rack, and stadium backstop GLBs.

```sh
kiln meshbaseball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `12` | number of stitched leather balls to place (0..64) |
| `-bats bats` | `6` | number of ash wood bats to place (0..24) |
| `-bench` | `true` | include a wooden team dugout bench |
| `-depth depth` | `3.5` | overall prop depth in meters (> 0) |
| `-fence-height height` | `4` | backstop, cage, dugout, or netting height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `backstop` | baseball prop preset: backstop, dugout, battingcage, mound, batrack, or stadium |
| `-seed seed` | `1` | deterministic PRNG seed for bat, ball, and prop placement |
| `-width width` | `6` | overall prop width in meters (> 0) |

## kiln meshfootball

Generate procedural American football goalpost, college upright, down-marker chain set, blocking sled, endzone, and rugby post GLBs.

```sh
kiln meshfootball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls int` |  | number of footballs to include (0..24; endzone preset defaults to 3) |
| `-crossbar height` |  | crossbar height above ground in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pads pads` | `5` | number of blocking sled pads for sled preset (1..8) |
| `-preset preset` | `goalpost` | football prop preset: goalpost, college, downmarker, sled, endzone, or rugby |
| `-pylons` |  | include weighted orange endzone corner pylons (enabled by default for college and endzone) |
| `-seed seed` | `1` | deterministic PRNG seed for wind ribbons, down number, and ball placement |
| `-upright height` |  | upright height above crossbar in meters (0 uses preset default) |
| `-width width` |  | crossbar, chain span, or sled width in meters (0 uses preset default) |

## kiln meshhockey

Generate procedural ice and street hockey goal, dasher boards, penalty box, pond, street, and crease prop GLBs.

```sh
kiln meshhockey [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.12` | goal cage or booth depth in meters (> 0) |
| `-glass` | `true` | include clear plexiglass shielding for boards and penaltybox |
| `-goal-height height` | `1.22` | goal cage or dasher board height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net` | `true` | include woven nylon goal net mesh |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `goal` | hockey preset: goal, boards, penaltybox, pond, street, or crease |
| `-pucks pucks` | `3` | number of vulcanized rubber pucks to scatter (0..24) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and snow variation |
| `-sticks sticks` | `2` | number of hockey sticks to place (0..12) |
| `-width width` | `1.83` | goal, board section, or booth width in meters (> 0) |

## kiln meshgolf

Generate procedural golf course putting green, golf cart, club bag, tee box, driving range bay, and minigolf obstacle GLBs.

```sh
kiln meshgolf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `3` | number of golf balls placed on green, tee, or tray (0..24) |
| `-bunker` | `true` | include sand bunker rim or sand hazard detail |
| `-clubs clubs` | `10` | number of clubs loaded in golf bags (1..14) |
| `-color theme` | `classic` | color theme: classic, resort, pro, or retro |
| `-flag-height height` | `2.15` | flagstick height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `green` | golf prop preset: green, cart, bag, teebox, range, or minigolf |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for contour, ball, and prop variation |

## kiln meshwrestling

Generate procedural pro-wrestling ring, steel cage, lucha hex ring, entrance ramp, and Olympic mat GLBs.

```sh
kiln meshwrestling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chairs chairs` |  | number of ringside folding chairs (0..16; indie defaults to 6 if unset) |
| `-deck-height height` | `1` | elevated ring deck height above Y=0 in meters (0.2..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pro` | wrestling arena preset: pro, cage, hex, indie, ramp, or mat |
| `-ropes tiers` | `3` | number of tensioned rope tiers (3 or 4) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-size float` | `6` | ring width or mat diameter in meters (2.0..20.0) |
| `-steps` | `true` | include diamond-plate steel corner steps |
| `-table` |  | include ringside announcer table with monitors |

## kiln meshtennis

Generate procedural tennis court net, umpire chair, ball machine, and racket/ball prop GLBs (court, umpire, ballmachine, racketset, clay, grass).

```sh
kiln meshtennis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `12` | number of optic-yellow tennis balls to scatter (0..200) |
| `-benches` |  | include court-side player benches (enabled by default on clay and grass presets) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net-height height` | `1.07` | net post height in meters (0.4..3.0) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `court` | tennis asset preset: court, umpire, ballmachine, racketset, clay, or grass |
| `-seed seed` | `1` | deterministic PRNG seed for scattered balls and prop placement |
| `-surface surface` | `hard` | court surface palette: hard, clay, grass, or indoor |
| `-umpire` |  | include an elevated umpire chair beside the net |
| `-width width` | `10.97` | court doubles width in meters (2..30) |

## kiln meshbarbell

Generate procedural Olympic barbell, lifting platform, dumbbell rack, kettlebell rack, plate tree, and EZ-curl stand GLBs.

```sh
kiln meshbarbell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bumper style` | `competition` | plate style: competition, black, iron, or chrome |
| `-chalk` |  | include a freestanding chalk bowl stand |
| `-dumbbells pairs` | `5` | number of graduated hex dumbbell pairs for dumbbellrack (1..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kettlebells kettlebells` | `6` | number of graduated cast-iron kettlebells for kettlebell preset (1..16) |
| `-out file` |  | output GLB file (required) |
| `-plates plates` | `3` | number of bumper/iron plates per side (1..6) |
| `-preset preset` | `olympic` | gym prop preset: olympic, platform, dumbbellrack, kettlebell, platetree, or curlbar |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle placement variation |

## kiln meshdartboard

Generate procedural pub dartboard cabinet, tournament bristle board, electronic arcade dart machine, and stuck darts GLBs.

```sh
kiln meshdartboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-darts darts` | `3` | number of darts embedded in the board (0..9) |
| `-doors angle` | `125` | cabinet door open angle in degrees (0..170) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `cabinet` | dartboard preset: cabinet, tournament, electronic, pubwall, target, or stand |
| `-scale scale` | `1` | uniform model scale factor (0.1..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for dart placement and surface variation |
| `-surround` | `true` | include foam catch ring and LED halo surround |
| `-wood wood` | `oak` | cabinet and frame wood finish: oak, walnut, mahogany, or painted |

## kiln meshtreadmill

Generate procedural commercial treadmill, curved runner, folding treadmill, VR treadmill, rower, and elliptical GLBs.

```sh
kiln meshtreadmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bottle` |  | include sport water bottle and draped gym towel accent |
| `-console` | `true` | include display console and telemetry screen |
| `-finish finish` | `charcoal` | frame finish: charcoal, silver, red, or cyber |
| `-incline degrees` |  | deck incline angle in degrees (0..15) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `commercial` | cardio machine preset: commercial, curved, folding, vr, rower, or elliptical |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical variations |

## kiln meshfoosball

Generate procedural foosball table GLBs (tournament, pub, modern, retro, outdoor, mini).

```sh
kiln meshfoosball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | cabinet finish: wood, black, chrome, or arcade (empty uses preset default) |
| `-glass` |  | include tempered glass top cover (enabled by default for pub unless -glass=false) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `tournament` | foosball table preset: tournament, pub, modern, retro, outdoor, or mini |
| `-rods rods` |  | number of steel player rods: 4, 6, or 8 (0 uses preset default: 4 for mini, 8 otherwise) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-score-a score` |  | Team A abacus score beads on scored side (0..10) |
| `-score-b score` |  | Team B abacus score beads on scored side (0..10) |
| `-seed seed` | `1` | deterministic PRNG seed for rod poses and ball placement |

## kiln meshpingpong

Generate procedural table-tennis (ping-pong) table, net, paddles, balls, and scoreboard GLBs (tournament, recroom, outdoor, folded, arena, mini).

```sh
kiln meshpingpong [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls int` | `3` | number of ping-pong balls placed on the table (0..12) |
| `-color color` |  | tabletop surface color: blue, green, charcoal, or concrete (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-paddles int` | `2` | number of paddles placed on the table (0..4) |
| `-preset preset` | `tournament` | table preset: tournament, recroom, outdoor, folded, arena, or mini |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-scoreboard` |  | include a flip scoreboard prop beside the table |
| `-seed seed` | `1` | deterministic PRNG seed for paddle and ball placement |

## kiln meshskee

Generate procedural arcade skee-ball alley cabinet GLBs (classic, neon, vintage, double, compact, carnival).

```sh
kiln meshskee [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `5` | number of skee-balls in return chute and ramp (0..9) |
| `-cage` | `true` | include protective target wire or acrylic cage |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | lane length in meters (0 uses preset default, or in \[1.5, 6.0\]) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | skee-ball preset: classic, neon, vintage, double, compact, or carnival |
| `-scale scale` | `1` | uniform mesh scale factor in \[0.05, 20\] |
| `-seed seed` | `1` | deterministic PRNG seed for ball placement and score display |
| `-theme theme` |  | material palette theme: boardwalk, neon, vintage, or carnival (empty uses preset default) |
| `-tickets` | `true` | include front ticket dispenser and coin box |

## kiln meshairhockey

Generate procedural arcade air-hockey table prop GLBs (arcade, neon, home, fourplayer, retro, mini).

```sh
kiln meshairhockey [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arch` | `true` | include overhead LED scoreboard gantry arch |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `arcade` | table preset: arcade, neon, home, fourplayer, retro, or mini |
| `-pucks int` | `1` | number of pucks on the rink (1..4) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for striker, puck, and score variation |
| `-strikers int` | `2` | number of mallets/strikers on the rink (2 or 4) |
| `-theme theme` |  | material color theme: classic, neon, retro, or ice (default depends on preset) |

## kiln meshtrampoline

Generate procedural backyard, Olympic, park, rebounder, water, and octagonal trampoline GLBs.

```sh
kiln meshtrampoline [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include access ladder or boarding step |
| `-net` | `true` | include safety enclosure net and poles |
| `-out file` |  | output GLB file (required) |
| `-pad-color color` | `blue` | vinyl spring pad color: blue, green, red, black, or yellow |
| `-preset preset` | `backyard` | trampoline preset: backyard, olympic, park, rebounder, water, or octagon |
| `-radius radius` |  | mat/frame radius in meters (0 uses preset default, valid range 0.35..8.0) |
| `-seed seed` | `1` | deterministic PRNG seed for spring phase and weave variation |
| `-springs springs` |  | visible radial springs count (0 uses preset default, valid range 8..120) |

## kiln meshclimbingwall

Generate procedural indoor bouldering, overhang lead, speed, tower, cave, and playground climbing wall GLBs.

```sh
kiln meshclimbingwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-holds holds` | `48` | number of climbing holds (0..400) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-overhang degrees` | `15` | overhang tilt angle in degrees (0..45; defaults to preset angle when omitted) |
| `-pads` | `true` | include floor crash pads |
| `-preset preset` | `bouldering` | climbing wall preset: bouldering, overhang, tower, speed, cave, or playground |
| `-rope` |  | include top-rope and anchor hardware (defaults on for overhang, tower, speed, and playground) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, hold, and volume variation |
| `-volumes volumes` | `5` | number of geometric climbing volumes (0..32) |
| `-wall-height height` |  | wall height in meters (0 uses preset default) |
| `-width width` |  | wall width in meters (0 uses preset default) |

## kiln meshdivingboard

Generate procedural diving board, platform tower, starting block, lifeguard chair, and waterpark jump GLBs (springboard, tower, backyard, startingblock, lifeguard, waterpark).

```sh
kiln meshdivingboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fulcrum` | `true` | include adjustable fulcrum wheel or track-start wedge adjuster |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` |  | primary structural material: concrete, steel, fiberglass, or wood (empty uses preset default) |
| `-out file` |  | output GLB file (required) |
| `-platform-height height` |  | platform or board elevation height in meters (0 uses preset default) |
| `-preset preset` | `springboard` | diving prop preset: springboard, tower, backyard, startingblock, lifeguard, or waterpark |
| `-rails` | `true` | include safety handrails and guardrails |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-tiers tiers` | `3` | number of diving platform tiers for tower preset (1..3) |

## kiln meshscoreboard

Generate procedural stadium, arena jumbotron, baseball, gym, esports, and tabletop scoreboard GLBs.

```sh
kiln meshscoreboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-away score` | `17` | away team score displayed on LED/flip panels (0..99) |
| `-board-height height` |  | scoreboard cabinet height in meters (0 uses preset default) |
| `-home score` | `24` | home team score displayed on LED/flip panels (0..99) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `stadium` | scoreboard preset: stadium, jumbotron, baseball, gym, esports, or tabletop |
| `-seed seed` | `1` | deterministic PRNG seed for clock time, innings, and indicator variation |
| `-theme theme` | `classic` | color theme: classic, modern, retro, or esports |
| `-truss` | `true` | include structural steel support truss, pylons, or rigging frame |
| `-width width` |  | scoreboard cabinet width in meters (0 uses preset default) |

## kiln meshbleachers

Generate procedural modular bleachers, grandstands, gym seating, bucket terraces, and press-box stand GLBs.

```sh
kiln meshbleachers [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aisle` | `true` | include center stair aisle with non-slip treads and handrail |
| `-color color` |  | primary seating/accent color: aluminum, wood, blue, red, or green (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8` | overall bleacher length along X in meters (2..60) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `aluminum` | bleacher preset: aluminum, grandstand, gym, bucket, wood, or pressbox |
| `-rails` | `true` | include rear and side safety guardrails |
| `-roof` |  | include overhead shade roof canopy |
| `-rows rows` | `5` | number of seating rows (3..12) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |

## kiln meshpodium

Generate procedural winners podium, trophy plinth, press lectern, and ceremony stage GLBs (olympic, motorsport, lectern, esports, award, marble).

```sh
kiln meshpodium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backdrop` |  | include sponsor or ceremony backdrop wall (preset default applies if omitted) |
| `-finish finish` |  | material finish: classic, racing, wood, esports, or marble (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mics int` |  | number of gooseneck microphones (0..3; lectern defaults to 2 if omitted) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `olympic` | podium preset: olympic, motorsport, lectern, esports, award, or marble |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for procedural detail variation |
| `-trophy` | `true` | include championship trophy cup (preset default applies if omitted) |

## kiln meshpunchingbag

Generate procedural boxing heavy bag, speed-bag platform, freestanding dummy, double-end bag, gym rack, and wooden Muk Yan Jong GLBs.

```sh
kiln meshpunchingbag [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bags int` | `3` | number of hanging heavy bags for rack preset (1..4) |
| `-chains` | `true` | include steel suspension chains and swivel links |
| `-color color` | `black` | leather and finish color: black, red, leather, or vintage |
| `-gloves` | `true` | include a pair of hanging or resting boxing gloves |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `heavy` | training prop preset: heavy, speedbag, freestanding, doubleend, rack, or wooden |
| `-scale factor` | `1` | uniform scale factor in \[0.05, 20\] |
| `-seed seed` | `1` | deterministic PRNG seed for creasing, chain twist, and stance variation |

## kiln meshsnowboard

Generate procedural alpine snowboard, bindings, lodge rack, grind rail, and winter boots GLBs (freestyle, powder, alpine, rack, rail, boots).

```sh
kiln meshsnowboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bindings` | `true` | include highback strap bindings (or plate bindings for alpine) |
| `-boards boards` | `4` | number of upright boards for the rack preset (2..6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `freestyle` | snowboard preset: freestyle, powder, alpine, rack, rail, or boots |
| `-scale scale` | `1` | uniform scale multiplier in \[0.1, 10.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for rack colorway and prop placement variation |
| `-stance stance` | `duck` | binding stance: regular, goofy, or duck |
| `-theme theme` | `alpine` | colorway theme: alpine, neon, wood, stealth, or retro |

## kiln meshsurfboard

Generate procedural surfboard, longboard, swallowtail fish, paddleboard (SUP), windsurfer, and beach rack GLBs.

```sh
kiln meshsurfboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boards boards` | `4` | number of upright boards for the rack preset (2..6) |
| `-fins fins` | `3` | number of skeg fins (1, 2, 3, or 4; preset default used when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `shortboard` | surfboard preset: shortboard, longboard, fish, sup, windsurf, or rack |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for board and prop variation |
| `-stand` |  | include an upright wooden display stand |
| `-stripe stripe` | `classic` | board color and stripe theme: classic, tropical, wood, neon, or vintage |

## kiln mesharchery

Generate procedural archery target, tripod easel, bow rack, quiver, kyudo mato, and training range GLBs (medieval, olympic, range, kyudo, quiver, strawbale).

```sh
kiln mesharchery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrows arrows` | `5` | number of embedded arrows in target (0..12) |
| `-bows bows` | `2` | number of bows on rack or stand (0..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | archery preset: medieval, olympic, range, kyudo, quiver, or strawbale |
| `-quiver` | `true` | include standing leather quiver filled with arrows |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for arrow dispersion and wood variation |
| `-theme theme` |  | material theme: medieval, olympic, woodland, or kyudo (empty uses preset default) |

## kiln meshski

Generate procedural alpine skis, vintage wooden skis, chairlift carrier, ski rack, slalom gate, and jump ramp GLBs.

```sh
kiln meshski [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pairs pairs` | `3` | number of ski pairs in rack preset (1..5) |
| `-poles` | `true` | include ski poles, twin slalom gate poles, or jump guide flags |
| `-preset preset` | `alpine` | ski prop preset: alpine, vintage, chairlift, rack, slalom, or jumpramp |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seats seats` | `4` | number of seats in chairlift preset (2..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-theme theme` | `alpine` | color theme: racing, alpine, vintage, or neon |

## kiln meshkatana

Generate procedural Japanese katana, daisho stand, nodachi, tanto, cyberpunk thermal blade, and naginata GLBs.

```sh
kiln meshkatana [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curve factor` | `1` | blade sori curvature factor (0..2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `katana` | weapon preset: katana, daisho, nodachi, tanto, cyber, or naginata |
| `-saya` | `true` | include lacquered saya scabbard or blade sheath |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for blade and cord details |
| `-stand` |  | include horizontal katanakake display stand (default true for daisho) |
| `-tsuba shape` | `round` | tsuba handguard shape: round, square, floral, or tactical |
| `-wrap wrap` | `black` | tsuka silk ito wrap: black, crimson, indigo, white, or cyber |

## kiln meshhalberd

Generate procedural medieval halberd, poleaxe, bardiche, glaive, guandao, and ceremonial guard polearm GLBs.

```sh
kiln meshhalberd [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `steel` | metal finish: steel, darkiron, gilded, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.2` | total polearm length in meters (> 0) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `swiss` | polearm preset: swiss, poleaxe, bardiche, glaive, guandao, or ceremonial |
| `-rack` |  | include vertical armory display stand |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle forging and drape variation |
| `-tassel` | `true` | include cloth tassel/pennant below the head |

## kiln meshmace

Generate procedural medieval flanged mace, morningstar, paladin mace, war-maul, royal scepter, and studded war club GLBs.

```sh
kiln meshmace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `steel` | metal finish: steel, darkiron, gold, bronze, or weathered |
| `-flanges N` | `6` | number of flanges, spike columns, or stud rows N (4..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `flanged` | mace preset: flanged, morningstar, paladin, maul, scepter, or club |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle craft variation |
| `-spikes` | `true` | include crown or head thrusting spikes |
| `-stand` |  | include oak weapon display plinth |

## kiln meshcrossbow

Generate procedural medieval arbalest, repeating chu-ko-nu, tactical compound, pistol, gothic, and mounted crossbow GLBs.

```sh
kiln meshcrossbow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bolt` | `true` | include a loaded bolt on the flight rail |
| `-drawn` |  | draw the bowstring back to the latch (false = braced rest pose) |
| `-finish finish` |  | material finish: medieval, tactical, gothic, or hunter (default: preset-matched) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `arbalest` | crossbow preset: arbalest, repeating, tactical, pistol, gothic, or mounted |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-scope` |  | mount an optical scope or aperture sight on the upper rail |
| `-seed seed` | `42` | deterministic PRNG seed for subtle prop variation |

## kiln meshflail

Generate procedural medieval war flail, triple-headed flail, two-handed grain flail, gothic censer flail, meteor hammer, and armory display GLBs.

```sh
kiln meshflail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `iron` | metal finish: iron, steel, gilded, or weathered |
| `-heads heads` | `1` | number of chained heads (1..3; defaults per preset when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-links links` | `8` | chain links per head (4..14; defaults per preset when unset) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `knight` | flail preset: knight, triple, twohand, gothic, meteor, or display |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for forged detail variation |
| `-spikes spikes` | `14` | forged spikes per head (6..24; defaults per preset when unset) |

## kiln meshdagger

Generate procedural RPG/stealth dagger, stiletto, kris, kukri, kunai, and ritual athame GLBs.

```sh
kiln meshdagger [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count int` | `1` | number of daggers in a fanned set (1..3, suited for kunai) |
| `-finish finish` | `steel` | material finish: steel, obsidian, silver, gilded, or arcane |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `rondel` | dagger preset: rondel, stiletto, kris, kukri, kunai, or ritual |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle silhouette and rune variation |
| `-sheath` |  | include a fitted leather and metal scabbard beside the blade |
| `-stand` |  | include a tabletop dagger display stand |

## kiln meshscythe

Generate procedural scythe, war-scythe, bone reaper, kama sickle, and altar display GLBs (reaper, farm, warscythe, bone, kama, display).

```sh
kiln meshscythe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-len length` |  | blade sweep length in meters (0 uses preset default) |
| `-finish finish` |  | blade and trim finish: steel, rusted, obsidian, bone, or arcane (empty uses preset default) |
| `-glow` |  | include emissive blade edge and rune highlight |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `reaper` | scythe preset: reaper, farm, warscythe, bone, kama, or display |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic and cloth variation |
| `-wraps` | `true` | include cloth or leather shaft wrappings |

## kiln meshwarhammer

Generate procedural medieval, dwarven, Nordic, colossal, paladin, and rack-mounted warhammer GLBs.

```sh
kiln meshwarhammer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `steel` | metal finish: steel, darkiron, dwarven, gilded, or obsidian |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | haft length in meters (0 = preset default; otherwise in \[0.3, 3.0\]) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | warhammer preset: medieval, dwarven, nordic, colossal, paladin, or stand |
| `-runes` | `true` | include metallic and emissive rune inlays |
| `-scale multiplier` | `1` | uniform scale multiplier in \[0.1, 10.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for forging and rune variation |
| `-spikes` | `true` | include crown, beak, and striking-face spikes |

## kiln meshgreatsword

Generate procedural two-handed greatsword, claymore, zweihander, colossal, flamberge, runeblade, and stone-pedestal hero sword GLBs.

```sh
kiln meshgreatsword [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-len length` |  | blade length in meters (0 uses preset default) |
| `-finish finish` | `steel` | metal and grip finish: steel, darkiron, gilded, weathered, or arcane |
| `-fuller` | `true` | include recessed central fuller or rune channel |
| `-glow` |  | include emissive rune and edge accents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `claymore` | greatsword preset: claymore, zweihander, colossal, flamberge, runeblade, or pedestal |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for forged wear, runes, and stone pedestal detail |

## kiln meshflintlock

Generate procedural flintlock weapon GLBs (pistol, blunderbuss, musket, dueling, double, steampunk).

```sh
kiln meshflintlock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bayonet` |  | attach triangular socket bayonet |
| `-finish finish` | `brass` | metal fittings finish: brass, silver, iron, weathered, or gilded |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pistol` | flintlock preset: pistol, blunderbuss, musket, dueling, double, or steampunk |
| `-ramrod` | `true` | include under-barrel wooden ramrod |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wood, flint, and wear variation |
| `-stand` |  | include tabletop display stand |

## kiln meshrevolver

Generate procedural revolver prop GLBs (western, snubnose, magnum, topbreak, tactical, holster).

```sh
kiln meshrevolver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barrel-len multiplier` | `1` | barrel length multiplier (0.5..2.0) |
| `-cartridges cartridges` |  | loose brass cartridges placed beside revolver (0..12) |
| `-chambers chambers` | `6` | cylinder chambers count: 5, 6, or 8 |
| `-finish finish` | `blued` | metal finish: blued, chrome, brass, tactical, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `western` | revolver preset: western, snubnose, magnum, topbreak, tactical, or holster |
| `-scale scale` | `1` | uniform mesh scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cartridge layout and variation |

## kiln meshrifle

Generate procedural tactical rifle, sniper, lever-action, bullpup, sci-fi pulse rifle, and armory rack GLBs.

```sh
kiln meshrifle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bipod` |  | include folding front bipod (default true for sniper, false otherwise) |
| `-finish finish` |  | surface finish: tactical, tan, wood, arctic, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `carbine` | weapon preset: carbine, sniper, lever, bullpup, scifi, or rack |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-scope` |  | include telescopic or red-dot optic (default depends on preset) |
| `-seed seed` | `1` | deterministic PRNG seed for variation |
| `-suppressor` |  | attach cylindrical muzzle suppressor (default true for sniper, false otherwise) |

## kiln meshgrenade

Generate procedural hand grenade, frag, smoke, flashbang, stick, and sci-fi EMP grenade prop GLBs (pineapple, frag, smoke, flashbang, stick, scifi).

```sh
kiln meshgrenade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count int` | `1` | number of grenades arranged in a cluster or tray (1..6) |
| `-crate` |  | include an open wooden/metal ordnance box holding the grenades |
| `-finish finish` |  | surface finish: olive, tan, black, smoke, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pin` | `true` | include safety pull ring and cotter pin assembly |
| `-preset preset` | `pineapple` | grenade preset: pineapple, frag, smoke, flashbang, stick, or scifi |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cluster yaw and placement variation |

## kiln meshtorpedo

Generate procedural submarine torpedo, stowage rack, triple-tube deck launcher, and sci-fi photon torpedo GLBs (ww2, modern, rack, launcher, mini, photon).

```sh
kiln meshtorpedo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cradle` | `true` | include wheeled loading dolly or magnetic cradle |
| `-finish finish` |  | surface finish: naval, olive, black, brass, or scifi (empty uses preset default) |
| `-fins fins` | `4` | number of stabilizer fins (4 or 6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `ww2` | torpedo preset: ww2, modern, rack, launcher, mini, or photon |
| `-scale scale` | `1` | uniform world scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and banding variation |

## kiln meshmine

Generate procedural tactical, naval, and sci-fi hazard mine prop GLBs (naval, antitank, claymore, bouncing, proximity, space).

```sh
kiln meshmine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armed` | `true` | include emissive armed sensor LED, dome, laser, or energy core bands |
| `-chain` | `true` | include mooring chain and seabed anchor weight for naval mine |
| `-finish finish` |  | surface finish: olive, rusted, naval, tactical, or scifi (empty uses preset default) |
| `-horns horns` | `10` | number of contact horns for naval and space mines (6..18) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `naval` | mine preset: naval, antitank, claymore, bouncing, proximity, or space |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |

## kiln meshshotgun

Generate procedural shotgun weapon prop GLBs (pump, double, sawedoff, tactical, drum, scifi).

```sh
kiln meshshotgun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: wood, tactical, weathered, chrome, or scifi (empty uses preset default) |
| `-heatshield` |  | include perforated barrel heat-shield (auto-enabled on tactical unless explicitly false) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pump` | shotgun preset: pump, double, sawedoff, tactical, drum, or scifi |
| `-saddle` |  | include side receiver shell holder (auto-enabled on tactical unless explicitly false) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for loose shell placement and weathering |
| `-shells shells` | `4` | number of loose 12-gauge shells beside the shotgun (0..12) |

## kiln meshbomb

Generate procedural bomb and explosive objective prop GLBs (cartoon, aerial, c4, dynamite, depthcharge, scifi).

```sh
kiln meshbomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | casing material finish: iron, olive, tactical, red, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `cartoon` | bomb preset: cartoon, aerial, c4, dynamite, depthcharge, or scifi |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for fuse curl, spark rays, and wiring variation |
| `-spark` | `true` | include lit spark or emissive armed LED/countdown readout |
| `-stand` | `true` | include ordnance cradle or wheeled dolly |
| `-sticks sticks` | `7` | number of dynamite sticks for the dynamite preset (3..9) |

## kiln meshlootbox

Generate procedural supply-drop crates, sci-fi rarity loot pods, battle-royale air-drops, tactical weapon cases, and relic lockbox GLBs.

```sh
kiln meshlootbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` |  | attach a vertical signal antenna and strobe beacon |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` |  | hinge lid open at an angle revealing interior tray and loot |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `scifi` | lootbox preset: scifi, airdrop, weaponcase, legendary, cyber, or open |
| `-rarity tier` | `rare` | rarity emissive tier: common, rare, epic, legendary, or mythic |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail variation |

## kiln meshammobox

Generate procedural military ammo can, artillery crate, belted LMG box, open resupply box, sci-fi energy pack, and stacked pallet GLBs.

```sh
kiln meshammobox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: olive, tan, wood, black, or scifi (default: preset finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` |  | open lid or hatch to reveal internal ammo |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `can` | ammo box preset: can, crate, open, belted, scifi, or stack |
| `-rounds int` | `12` | number of visible brass cartridges or energy cells (0..24) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |

## kiln meshmedkit

Generate procedural health-pickup medkit prop GLBs (classic, military, scifi, open, aed, wallstation).

```sh
kiln meshmedkit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | case color theme: white, red, olive, yellow, or scifi (empty uses preset default) |
| `-emblem emblem` | `cross` | medical emblem relief: cross, caduceus, heart, or plus |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` |  | open lid or cabinet door with interior medical supplies (defaults true for -preset open) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | medkit preset: classic, military, scifi, open, aed, or wallstation |
| `-scale scale` | `1` | uniform scale factor (0.1..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for interior supply and detail variation |

## kiln meshmissile

Generate procedural guided missile, SAM launcher, cruise missile, silo ballistic missile, rocket pod, and sci-fi torpedo GLBs.

```sh
kiln meshmissile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bands` | `true` | include yellow and red ordnance identification bands |
| `-dolly` | `true` | include wheeled munitions dolly, launcher base, or stand |
| `-finish finish` |  | fuselage finish: white, olive, stealth, arctic, or scifi (empty uses preset default) |
| `-fins fins` | `4` | stabilizer fins count: 4 or 6 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `airtoair` | ordnance preset: airtoair, sam, cruise, silo, pod, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle layout variation |

## kiln meshbackpack

Generate procedural game-ready backpack prop GLBs (tactical, adventurer, hiking, school, scifi, courier).

```sh
kiln meshbackpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bedroll` |  | include rolled sleeping pad/bedroll on top (default true for adventurer and hiking) |
| `-color color` |  | pack color palette: olive, tan, leather, navy, red, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pouches pouches` | `2` | number of external pouches (1..4) |
| `-preset preset` | `tactical` | backpack preset: tactical, adventurer, hiking, school, scifi, or courier |
| `-scale scale` | `1` | uniform scale multiplier (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic prop variation |

## kiln meshgrapple

Generate procedural grappling hook and grapple launcher prop GLBs (medieval, launcher, ninja, steampunk, scifi, boarding).

```sh
kiln meshgrapple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deployed` | `true` | open/spread grapple prongs (false folds prongs compactly) |
| `-finish finish` |  | material finish: iron, tactical, brass, scifi, or weathered (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | grapple preset: medieval, launcher, ninja, steampunk, scifi, or boarding |
| `-prongs int` |  | number of grapple flukes/prongs (3..5; 0 uses preset default) |
| `-rope` | `true` | include coiled climbing rope or tether cable |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle coil and craft variation |

## kiln meshhoverboard

Generate procedural sci-fi hoverboard and inductive charging dock GLBs (retro, cyber, racer, industrial, minimal, dock).

```sh
kiln meshhoverboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dock` |  | include inductive charging pad base |
| `-fins` |  | include rear aerodynamic stabilizer fins |
| `-glow` | `true` | include emissive repulsor rings and neon trim |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `cyber` | hoverboard preset: retro, cyber, racer, industrial, minimal, or dock |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail placement |
| `-theme theme` |  | color theme: retro, cyber, racer, stealth, or arctic (empty uses preset default) |

## kiln meshgasmask

Generate procedural tactical, vintage GP-5, industrial, plague-doctor, sci-fi, and display-stand gas mask GLBs.

```sh
kiln meshgasmask [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-filters canisters` | `2` | number of filter canisters: 1 or 2 (default 1 for vintage, 2 for others) |
| `-hose` |  | include corrugated breathing hose (default true for vintage, false for others) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `tactical` | gas mask preset: tactical, vintage, industrial, plague, scifi, or stand |
| `-scale factor` | `1` | uniform scale factor (> 0, \<= 100) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware variation |
| `-tint tint` | `smoke` | eye lens tint: clear, amber, smoke, green, or cyber |

## kiln meshjetpack

Generate procedural jetpack, rocket-belt, flight-pack, and hangar rack GLBs (scifi, retro, bounty, winged, steampunk, rack).

```sh
kiln meshjetpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: chrome, tactical, bounty, brass, or arctic (empty uses preset default) |
| `-glow` | `true` | include emissive thruster core and status strips |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `scifi` | jetpack preset: scifi, retro, bounty, winged, steampunk, or rack |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for surface detail variation |
| `-wings` |  | include deployable stabilizer wings |

## kiln meshorrery

Generate procedural clockwork brass orrery, armillary sphere, holographic star-map, and arcane celestial prop GLBs.

```sh
kiln meshorrery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface material finish: brass, bronze, gold, holo, or arcane (default: preset-matched) |
| `-glow` | `true` | enable emissive sun, astral crystal, or hologram core glow |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-planets planets` | `6` | number of orbiting planets (3..8) |
| `-preset preset` | `clockwork` | orrery preset: clockwork, armillary, holo, arcane, desk, or grand |
| `-rings rings` | `3` | number of concentric celestial rings (2..5) |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for orbital phases and inclinations |

## kiln meshcompass

Generate procedural nautical, binnacle, lensatic, arcane, sundial, and chart compass prop GLBs.

```sh
kiln meshcompass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: brass, aged, olive, silver, or arcane (default: preset finish) |
| `-heading degrees` |  | magnetic needle bearing degrees (0..360) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` | `true` | open hinged lid, hood shutter, gnomon, or astrolabe rings |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pocket` | compass preset: pocket, binnacle, lensatic, arcane, sundial, or chart |
| `-scale scale` | `1` | uniform scale multiplier (0.01..100) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |

## kiln meshwalkietalkie

Generate procedural tactical, retro CB, military manpack, firefighter, sci-fi, and dual-charger walkie-talkie GLBs.

```sh
kiln meshwalkietalkie [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antenna multiplier` | `1` | antenna length multiplier (0.5..2.0) |
| `-clip` | `true` | include belt clip, backpack bracket, or shoulder speaker-mic |
| `-color color` |  | housing color scheme: black, olive, yellow, retro, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `tactical` | walkie-talkie preset: tactical, retro, manpack, firefighter, scifi, or charger |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-screen` | `true` | enable backlit LCD display and glowing status LEDs |
| `-seed seed` | `1` | deterministic PRNG seed for antenna flex and control variation |

## kiln meshsextant

Generate procedural nautical sextant, octant, cased, stand, steampunk, and modern survey sextant GLBs.

```sh
kiln meshsextant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `25` | index arm reading angle in degrees (0..60) |
| `-finish finish` |  | material finish: brass, aged, ebony, black, or gold (default: preset finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `brass` | sextant preset: brass, octant, cased, stand, steampunk, or modern |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail variation |
| `-shades` | `true` | include hinged colored sun-filter shades |

## kiln meshastrolabe

Generate procedural medieval brass planispheric, mariner, spherical, arcane, pedestal, and monumental astrolabe GLBs.

```sh
kiln meshastrolabe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `brass` | metal finish: brass, bronze, gold, silver, or arcane |
| `-glow` |  | include emissive star and rune crystal accents (defaults true for arcane) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `planispheric` | astrolabe preset: planispheric, mariner, spherical, arcane, pedestal, or monument |
| `-rings rings` | `3` | concentric gimbal rings for spherical and arcane presets (2..5) |
| `-rotation angle` | `35` | alidade and rete rotation angle in degrees (0..360) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed for star pointers and ring orientations |

## kiln meshsundial

Generate procedural sundial prop GLBs (garden, armillary, roman, ancient, plaza, puzzle).

```sh
kiln meshsundial [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `stone` | material finish: stone, marble, verdigris, bronze, or sandstone |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-latitude angle` | `45` | gnomon inclination angle in degrees (15..65) |
| `-moss` |  | include weathered moss trim on plinth and pedestal |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `garden` | sundial preset: garden, armillary, roman, ancient, plaza, or puzzle |
| `-scale scale` | `1` | overall uniform scale multiplier (0.1..20) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and puzzle ring variation |
| `-steps steps` | `2` | number of plinth steps (1..3) |

## kiln meshperiscope

Generate procedural submarine, mast, trench, tank, steampunk, and sci-fi periscope prop GLBs.

```sh
kiln meshperiscope [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: steel, naval, olive, brass, or scifi (empty uses preset default) |
| `-handles` | `true` | include fold-out grips, handlebars, or elevation wheels |
| `-height height` |  | override mast or column height in meters (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `submarine` | periscope preset: submarine, mast, trench, tank, steampunk, or scifi |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle fixture and angle variation |

## kiln meshabacus

Generate procedural historical, school, and merchant counting abacus prop GLBs (suanpan, soroban, school, russian, roman, merchant).

```sh
kiln meshabacus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns count` | `13` | number of bead rods or slots count (7..15) |
| `-finish finish` |  | material finish: rosewood, bamboo, rainbow, bronze, or ebony (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `suanpan` | abacus preset: suanpan, soroban, school, russian, roman, or merchant |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle bead and prop placement variation |
| `-stand` |  | mount the abacus on an angled desk display easel or plinth |
| `-value number` | `12345` | deterministic non-negative number displayed by bead positions |

## kiln meshworkbench

Generate procedural crafting workbench prop GLBs (garage, carpenter, weapon, electronics, alchemist, scifi).

```sh
kiln meshworkbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: garage, oak, industrial, weathered, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pegboard` | `true` | include vertical tool pegboard, hutch, or gantry with overhead light |
| `-preset preset` | `garage` | workbench preset: garage, carpenter, weapon, electronics, alchemist, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop placement variation |
| `-tools` | `true` | populate desktop and backpanel with hand tools and station props |
| `-vise` | `true` | include cast-iron, wooden, or pneumatic bench vise |

## kiln meshradiotower

Generate procedural open-world radio broadcast, cellular monopole, guyed mast, military comms, rooftop relay, and sci-fi uplink tower GLBs.

```sh
kiln meshradiotower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` | `true` | include emissive aviation obstruction or holographic warning beacon |
| `-dishes int` | `2` | number of microwave dish drums or transceivers (0..6) |
| `-finish finish` |  | surface finish: aviation, galvanized, rusted, olive, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `lattice` | tower preset: lattice, cell, guyed, military, rooftop, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna azimuths and detail variation |
| `-shelter` | `true` | include base equipment shelter, generator housing, or comms cabinet |
| `-tower-height height` |  | tower height in meters (0 uses preset default; 3.0..120.0) |

## kiln meshnvg

Generate procedural tactical night-vision goggles (quad GPNVG-18, dual PVS-31, mono PVS-14, stealth tri-lens, helmet rig, and cased kit) GLBs.

```sh
kiln meshnvg [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color palette` | `black` | colorway palette: black, tan, olive, stealth, or arctic |
| `-flipped` |  | stow NVGs in flipped-up position instead of deployed |
| `-glow` | `true` | enable emissive phosphor-green or white-phosphor objective lens glow |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `quad` | NVG preset: quad, dual, mono, stealth, helmet, or cased |
| `-scale scale` | `1` | uniform scale multiplier in \[0.1, 20\] |
| `-seed seed` | `1` | deterministic PRNG seed for cable, fastener, and detail variation |

## kiln meshdrillpress

Generate procedural drill press and milling machine GLB props (floor, bench, radial, mill, vintage, scifi).

```sh
kiln meshdrillpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body paint color: gray, green, blue, red, rusted, or scifi (empty uses preset default) |
| `-guard` | `true` | include flip-down transparent acrylic chuck safety shield |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `floor` | drill press preset: floor, bench, radial, mill, vintage, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for handle angle and workshop detail variation |
| `-vise` | `true` | include drill press vise and metal workpiece block on the worktable |

## kiln meshsawmill

Generate procedural sawmill, bandsaw, table saw, log deck, and vintage headrig GLB props (frontier, bandsaw, tablesaw, shed, logdeck, vintage).

```sh
kiln meshsawmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `frontier` | material finish: frontier, industrial, weathered, or modern |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-logs logs` | `3` | number of bark-covered timber logs (1..6) |
| `-out file` |  | output GLB file (required) |
| `-planks` | `true` | include neatly stacked sawn lumber planks |
| `-preset preset` | `frontier` | sawmill preset: frontier, bandsaw, tablesaw, shed, logdeck, or vintage |
| `-roof` |  | include open-sided timber shed canopy roof |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for log and lumber variation |

## kiln meshconveyor

Generate procedural industrial conveyor belt GLBs (straight, curve, incline, mining, scanner, scifi).

```sh
kiln meshconveyor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color palette` | `industrial` | finish palette: industrial, yellow, blue, rusted, or scifi |
| `-crates crates` | `2` | number of cargo crates riding on the belt (0..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `4` | conveyor length in meters (> 0) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `straight` | conveyor preset: straight, curve, incline, mining, scanner, or scifi |
| `-rails` | `true` | include side guide rails |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and detail placement |
| `-width width` | `1` | belt width in meters (> 0) |

## kiln meshlathe

Generate procedural industrial engine, CNC, vintage, woodworking, benchtop, and sci-fi lathe GLBs.

```sh
kiln meshlathe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `industrial` | finish color scheme: industrial, green, blue, rusted, or scifi |
| `-guard` | `true` | include chuck or splash safety guard |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `engine` | lathe preset: engine, cnc, vintage, wood, bench, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for carriage, chuck, and workpiece variation |
| `-workpiece` | `true` | include mounted metal or wood workpiece in chuck |

## kiln meshwelder

Generate procedural welding cart, oxy-acetylene trolley, robotic arm, spot welder, portable inverter, and plasma rig GLBs.

```sh
kiln meshwelder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables` | `true` | include coiled torch, hose, and ground clamp cables |
| `-color color` |  | body paint color theme: blue, red, yellow, industrial, or scifi (default per preset) |
| `-helmet` | `true` | include a welding hood/helmet resting on the unit |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `mig` | welder preset: mig, oxy, robot, spot, portable, or plasma |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for pose and cable variation |

## kiln meshsilo

Generate procedural farm grain silo, concrete elevator, hopper bin, chemical tank, and missile silo GLBs (grain, concrete, hopper, chemical, missile, weathered).

```sh
kiln meshsilo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auger` | `true` | include external grain auger, discharge chute, or pipe manifold |
| `-finish finish` |  | wall surface finish: galvanized, concrete, rusted, white, or industrial (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include caged side access ladder, stairs, and roof rails |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `grain` | silo preset: grain, concrete, hopper, chemical, missile, or weathered |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and structural detail variation |
| `-towers towers` | `1` | number of linked silo towers (1..3; concrete defaults to 2 unless set) |

## kiln meshboiler

Generate procedural industrial steam boiler, basement horror furnace, steampunk pressure tank, marine boiler, and hot-water tank GLBs.

```sh
kiln meshboiler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: iron, rusted, copper, industrial, or green (empty uses preset default) |
| `-gauges` | `true` | include brass pressure dial gauges |
| `-glow` | `true` | include glowing firebox embers behind grate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pipes` | `true` | include outlet steam pipe manifold and red handwheel valves |
| `-preset preset` | `industrial` | boiler preset: industrial, basement, steampunk, marine, tank, or dual |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed for rivet, pipe, and wear variation |

## kiln meshcompressor

Generate a procedural garage, vertical, pancake, towable, rotary-screw, or twin-stack air compressor GLB.

```sh
kiln meshcompressor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | tank/body finish color: red, yellow, blue, industrial, or rusted (empty uses preset default) |
| `-gauges` | `true` | include twin pressure dial gauges and regulator manifold |
| `-hose` | `true` | include coiled pneumatic air hose and handheld blowgun |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `garage` | compressor preset: garage, vertical, pancake, towable, screw, or twinstack |
| `-scale float` | `1` | overall uniform scale multiplier in \[0.25, 4.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hose and detail variation |

## kiln meshlift

Generate procedural hydraulic scissor lift, two-post car lift, freight cage, pallet jack, engine hoist, and sci-fi grav-lift GLBs.

```sh
kiln meshlift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `yellow` | painted steel color scheme: yellow, blue, red, orange, or scifi |
| `-elevation extension` | `0.35` | normalized lift extension height (0.0..1.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `scissor` | lift preset: scissor, carlift, freight, palletjack, enginehoist, or scifi |
| `-rails` | `true` | include safety guardrails and protective barriers |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical detail variation |

## kiln meshvalve

Generate procedural industrial pipe gate-valve, refinery manifold, brass bulkhead valve, ball valve, wellhead tree, and puzzle console GLBs (gate, manifold, brass, ball, christmas, puzzle).

```sh
kiln meshvalve [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | handwheel and finish color: red, yellow, blue, brass, or rusted (empty uses preset default) |
| `-flanges` | `true` | include bolted pipe mating flanges |
| `-gauge` | `true` | include brass dial pressure gauge |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `gate` | valve preset: gate, manifold, brass, ball, christmas, or puzzle |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bolt rotation, gauge needles, and detail variation |
| `-spokes spokes` | `5` | number of handwheel spokes (4..6) |

## kiln meshpress

Generate procedural hydraulic, shop, printing, wine, stamping, and sci-fi press GLBs.

```sh
kiln meshpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | frame finish color: red, gray, yellow, wood, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `hydraulic` | press preset: hydraulic, shop, printing, wine, stamping, or scifi |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical and material detail variation |
| `-stroke fraction` | `0.25` | ram extension fraction (0..1) |
| `-workpiece` | `true` | include workpiece under the ram (billet, bearing, parchment, grapes, blank, or ingot) |

## kiln meshpump

Generate procedural industrial, oilfield, gas-station, village hand-pump, dewatering, and sci-fi pump GLBs (gas, pumpjack, centrifugal, handpump, dewatering, scifi).

```sh
kiln meshpump [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | housing color scheme: red, yellow, blue, rusted, green, or scifi (empty uses preset default) |
| `-gauges` | `true` | include pressure or flow dials and readouts |
| `-hose` | `true` | include fuel, suction, or transfer hose and nozzle |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `gas` | pump preset: gas, pumpjack, centrifugal, handpump, dewatering, or scifi |
| `-scale scale` | `1` | uniform mesh scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical and weathering variation |

## kiln meshfoundry

Generate procedural industrial foundry ladle, smelter, ingot casting bench, electric-arc furnace, dwarven magma basin, and crucible GLBs.

```sh
kiln meshfoundry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `iron` | surface finish: iron, rusted, brick, dwarven, or industrial |
| `-ingots ingots` | `4` | number of stacked cast metal ingots (0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-molten` | `true` | include glowing molten metal pool and pour stream |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `ladle` | foundry preset: ladle, smelter, ingot, arc, dwarven, or crucible |
| `-scale scale` | `1` | uniform world scale multiplier (0.05..100) |
| `-seed seed` | `1` | deterministic PRNG seed for brick, charcoal, and ingot variation |

## kiln meshkiln

Generate procedural pottery, brick oven, studio, anagama, and industrial rotary kiln GLBs.

```sh
kiln meshkiln [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney multiplier` | `1` | chimney height multiplier (0.5..2.0) |
| `-finish finish` | `brick` | surface finish: brick, clay, stone, steel, or weathered |
| `-glow` | `true` | include glowing firemouth coals, embers, or burner glow |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pots int` | `4` | number of terracotta ceramic vessels or amphorae beside kiln (0..8) |
| `-preset preset` | `beehive` | kiln preset: beehive, bottle, studio, anagama, brickoven, or rotary |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for pottery, ember, and masonry variation |

## kiln meshcrusher

Generate procedural quarry jaw-crusher, scrapyard shredder, trommel screen, stamp mill, mobile crusher, and sci-fi ore-refiner GLBs.

```sh
kiln meshcrusher [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-catwalk` | `true` | include steel operator service platform and guardrail |
| `-color palette` |  | finish palette: yellow, blue, rusted, industrial, or scifi (default: preset palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ore` | `true` | include crushed rock and ore chunks in hopper and chute |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `jaw` | crusher preset: jaw, shredder, trommel, stamp, mobile, or scifi |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for rock and detail variation |

## kiln meshhopper

Generate procedural industrial bulk-material hopper and chute GLBs (ore, forklift, grain, concrete, rail, scifi).

```sh
kiln meshhopper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | primary hopper finish color: yellow, blue, rusted, galvanized, or scifi (empty uses preset default) |
| `-fill` | `true` | include bulk ore, gravel, or grain fill mound inside hopper |
| `-grate` | `true` | include top steel grizzly screening grate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include maintenance access ladder and handrails |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `ore` | hopper preset: ore, forklift, grain, concrete, rail, or scifi |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ore chunks, fill mound, and surface variation |

## kiln meshbrazier

Generate procedural dungeon and temple fire brazier prop GLBs (tripod, temple, hanging, gothic, roman, wall).

```sh
kiln meshbrazier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: iron, bronze, stone, gilded, or rusted (empty uses preset default) |
| `-flame-color color` | `fire` | flame and ember color: fire, arcane, fel, or frost |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing ember bed and stylized flame mesh |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `tripod` | brazier preset: tripod, temple, hanging, gothic, roman, or wall |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for coal and flame variation |

## kiln meshcandelabra

Generate procedural candelabra, floor candlestand, gothic sconce, menorah, and melted-wax candle cluster GLBs.

```sh
kiln meshcandelabra [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms arms` | `5` | number of candle arms (3, 5, or 7) |
| `-drips` | `true` | include melted wax drip ridges |
| `-finish finish` | `brass` | metal finish: brass, silver, iron, gilded, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive teardrop candle flames |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `table` | candelabra preset: table, floor, gothic, wall, menorah, or melted |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for candle height and wax drip variation |

## kiln meshspellbook

Generate procedural fantasy RPG arcane spellbook and grimoire prop GLBs (lectern, closed, floating, chained, stack, altar).

```sh
kiln meshspellbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `crimson` | dyed leather cover color: crimson, indigo, emerald, obsidian, or leather |
| `-glow` | `true` | include glowing arcane sigil and gem accents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` | `true` | open fanned pages instead of clasped closed cover (defaults per preset when omitted) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `lectern` | spellbook preset: lectern, closed, floating, chained, stack, or altar |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for page flutter, stack rotation, and rune variation |

## kiln meshrunestone

Generate procedural RPG waystone, Nordic runestone, shattered arcane pillar, Celtic druid stone, obsidian stele, and shrine GLBs.

```sh
kiln meshrunestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `granite` | stone surface finish: granite, mossy, obsidian, sandstone, or marble |
| `-glow` | `true` | include emissive carved rune channels, arcane core, and shrine flames |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss` | `true` | include mossy caps and base accents |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `nordic` | runestone preset: nordic, waystone, shattered, celtic, obsidian, or shrine |
| `-rune-color color` | `cyan` | emissive rune color: cyan, gold, crimson, emerald, or violet |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, boulders, and glyph variation |

## kiln meshtrafficlight

Generate procedural urban traffic signal mast-arm, pedestrian crosswalk, European post, railroad crossing, racing gantry, and cyberpunk pylon GLBs.

```sh
kiln meshtrafficlight [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-len length` | `5.5` | cantilever mast-arm, gate, or gantry span length in meters (1.0..15.0) |
| `-color color` |  | housing/finish color scheme: yellow, black, galvanized, green, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-ped` | `true` | include lower pedestrian crosswalk signal box and push-button where applicable |
| `-preset preset` | `mastarm` | signal preset: mastarm, pedestrian, european, railroad, racing, or cyber |
| `-scale scale` | `1` | uniform output scale multiplier (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and detail variation |
| `-state state` | `green` | active lamp state: red, yellow, green, or off |

## kiln meshcrystalball

Generate procedural fortune-teller crystal ball, wizard pedestal, arcane conduit, and tarot centerpiece GLBs.

```sh
kiln meshcrystalball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `violet` | arcane glow and crystal tint color: violet, cyan, emerald, amber, or crimson |
| `-finish finish` |  | stand material finish: brass, silver, iron, gold, or stone (default: preset finish) |
| `-glow` | `true` | include emissive inner swirling arcane core and rune accents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `oracle` | crystal ball preset: oracle, pedestal, fortune, gothic, conduit, or tripod |
| `-rings` |  | include floating concentric brass astrolabe rings (enabled by default for pedestal) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for nebula swirls, card scatter, and wax drips |

## kiln meshparkingmeter

Generate procedural sidewalk parking meter, dual-head meter, pay kiosk, EV charger, and barrier gate GLBs (classic, double, kiosk, ev, barrier, retro).

```sh
kiln meshparkingmeter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `silver` | housing finish color: silver, gray, yellow, blue, or rusted |
| `-expired` | `true` | show red expired flag/warning instead of green active indicator |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | parking meter preset: classic, double, kiosk, ev, barrier, or retro |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and finish variation |
| `-solar` |  | include top angled solar cell panel |

## kiln meshbollard

Generate procedural urban, chained, harbor mooring, architectural light, hydraulic anti-ram, and Victorian cast-iron bollard GLBs.

```sh
kiln meshbollard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain` |  | connect adjacent bollards with sagging catenary iron chain (default true for chain preset) |
| `-color color` |  | post finish color: yellow, black, steel, rusted, or bronze (empty uses preset default) |
| `-count int` | `1` | number of bollards in a row (1..5; chain preset defaults to 3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include emissive LED collar or diffuser head (default true for light and hydraulic presets) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `urban` | bollard preset: urban, chain, harbor, light, hydraulic, or victorian |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and rope variation |
| `-spacing spacing` | `1.6` | center-to-center spacing in meters between bollards (> 0) |

## kiln meshweathervane

Generate procedural rooftop weathervane, anemometer, and barn cupola GLBs (rooster, dragon, ship, anemometer, cupola, witch).

```sh
kiln meshweathervane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cardinals` | `true` | include N/E/S/W compass crossbars |
| `-finish finish` |  | metal finish: copper, verdigris, iron, brass, or steel (preset default if omitted) |
| `-heading degrees` |  | wind pointer azimuth in degrees (0..360) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `rooster` | weathervane preset: rooster, dragon, ship, anemometer, cupola, or witch |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic variation seed |

## kiln meshmonolith

Generate procedural alien monolith, precursor pylon, Stonehenge ring, brutalist spire, eldritch shrine, and portal landmark GLBs.

```sh
kiln meshmonolith [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | primary material color: obsidian, granite, sandstone, basalt, or titanium (default: preset) |
| `-floating` |  | levitate upper segments and orbiting rock shards |
| `-glow` | `true` | include glowing alien or arcane energy fissures and conduits |
| `-height height` | `6` | monolith height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `alien` | monolith preset: alien, precursor, stonehenge, brutalist, eldritch, or portal |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for crater, shard, and fracture variation |

## kiln meshgargoyle

Generate procedural gothic stone gargoyle statue, waterspout grotesque, winged sentinel, gatepost guardian, awakened boss, and corbel bust GLBs.

```sh
kiln meshgargoyle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `limestone` | stone/metal finish: limestone, granite, mossy, obsidian, or bronze |
| `-glow` |  | include glowing sentinel eyes and rune accents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss` |  | include weathered moss caps on plinth and shoulders |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `perched` | gargoyle preset: perched, waterspout, winged, guardian, awakened, or bust |
| `-scale float` | `1` | uniform scale multiplier (0.1..20) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and organic variation |
| `-wingspan float` | `1` | wing spread multiplier (0.6..1.8) |

## kiln meshcatacombs

Generate procedural underground catacombs corridor, ossuary wall, crossroad vault, sarcophagus alcove, staircase, and collapsed tunnel GLBs.

```sh
kiln meshcatacombs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alcoves` | `true` | populate side wall burial niches with skulls, bones, urns, and candles |
| `-bays bays` | `2` | number of repeating tunnel or wall bays (1..5) |
| `-finish finish` | `limestone` | stone material finish: limestone, damp, sandstone, basalt, or mossy |
| `-gate` |  | include wrought-iron portcullis bar gate (enabled by default for sarcophagus) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include lit wall torches and vigil candles with emissive flames |
| `-out .glb` |  | output .glb file (required) |
| `-preset preset` | `corridor` | catacombs preset: corridor, ossuary, crossroad, sarcophagus, stairs, or collapsed |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, bone, and rubble variation |

## kiln meshpillory

Generate procedural medieval pillory, ankle stocks, double pillory, dais platform, dungeon manacle post, and weathered pillory GLBs.

```sh
kiln meshpillory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: oak, darkwood, weathered, or iron (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` |  | raise hinged top yoke open (defaults to true for weathered preset) |
| `-out file` |  | output GLB file (required) |
| `-padlock` | `true` | include forged iron padlock and chain |
| `-preset preset` | `standing` | pillory preset: standing, stocks, double, platform, dungeon, or weathered |
| `-scale factor` | `1` | uniform scale factor (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, hardware, and weathering variation |

## kiln meshwindturbine

Generate procedural wind turbine, offshore monopile, vertical Darrieus, prairie farm windmill, micro off-grid, and sci-fi ducted energy spire GLBs.

```sh
kiln meshwindturbine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | rotor spin angle in degrees (0..360) |
| `-beacon` | `true` | include emissive red aviation warning light on nacelle |
| `-blades blades` | `3` | number of rotor blades (2..6) |
| `-finish finish` |  | surface finish: white, offshore, weathered, galvanized, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `modern` | wind turbine preset: modern, offshore, vertical, prairie, micro, or scifi |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and weathering variation |

## kiln meshguillotine

Generate procedural historical town-square guillotine and gothic dungeon drop-blade trap GLBs (classic, scaffold, dungeon, compact, halifax, weathered).

```sh
kiln meshguillotine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` | `true` | include woven wicker catch basket (default follows preset when unset) |
| `-blade-pos position` | `0.85` | blade drop position along guide rails (0.0=rested at lunette, 1.0=raised to crossbeam) |
| `-finish finish` |  | material finish: oak, darkwood, iron, or weathered (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | guillotine preset: classic, scaffold, dungeon, compact, halifax, or weathered |
| `-scaffold` | `true` | include raised wooden platform and stairs (default follows preset when unset) |
| `-scale scale` | `1` | uniform prop scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for plank jitter and weathering variation |

## kiln meshstreetlamp

Generate procedural urban streetlamp and highway light-pole GLBs (victorian, highway, boulevard, modern, stadium, cyber).

```sh
kiln meshstreetlamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms arms` | `1` | number of luminaire arms (1 or 2; boulevard defaults to 2 when omitted) |
| `-banner` |  | include vertical street banner flag bracket |
| `-finish finish` |  | metal finish: black, galvanized, bronze, rusted, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing bulb or diffuser lens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `victorian` | streetlamp preset: victorian, highway, boulevard, modern, stadium, or cyber |
| `-scale factor` | `1` | uniform scale factor (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |

## kiln meshclocktower

Generate procedural European town-square clock tower landmark GLBs (victorian, medieval, campanile, steampunk, modern, ruined).

```sh
kiln meshclocktower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell` | `true` | include visible bronze belfry bell |
| `-finish finish` |  | surface finish: limestone, brick, medieval, steampunk, granite (empty uses preset default) |
| `-hour position` | `10` | hour hand position (0..11) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit warm illumination on the clock faces |
| `-minute position` | `10` | minute hand position (0..59) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `victorian` | clock tower preset: victorian, medieval, campanile, steampunk, modern, ruined |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and weathering variation |

## kiln meshwatchtower

Generate procedural outpost watchtower GLBs (wooden, firelookout, military, medieval, prison, scifi).

```sh
kiln meshwatchtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: wood, stone, olive, concrete, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `wooden` | watchtower preset: wooden, firelookout, military, medieval, prison, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-spotlight` | `true` | include roof/rail searchlight, hanging lantern, or signal brazier |
| `-stairs` | `true` | include access ladder or switchback stairs |
| `-tower-height height` |  | support structure height in meters (0 uses preset default) |

## kiln meshwatermill

Generate procedural medieval riverside watermill building landmark GLBs (medieval, stone, frontier, japanese, ruined, dual).

```sh
kiln meshwatermill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish palette override: medieval, stone, frontier, japanese, or mossy (empty uses preset default) |
| `-flume` | `true` | include elevated wooden water flume chute |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | watermill preset: medieval, stone, frontier, japanese, ruined, or dual |
| `-sacks` | `true` | include stacked grain/flour sacks and millstone by entrance |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and prop variation |
| `-wheel-angle degrees` |  | waterwheel rotation angle in degrees (0..360) |

## kiln meshbelltower

Generate procedural church belfry, mission bell-wall, temple shoro, campanile, Orthodox, and ruined bell tower GLBs.

```sh
kiln meshbelltower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bells bells` | `1` | number of cast-bronze bells (1..4) |
| `-finish finish` |  | tower structure finish: limestone, brick, stucco, cedar, mossy (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `gothic` | bell tower preset: gothic, mission, japanese, campanile, orthodox, ruined |
| `-scale scale` | `1` | uniform model scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and weathering variation |
| `-spire` | `true` | include tall spire, cupola, or cross finial |

## kiln meshsubstation

Generate procedural high-voltage electrical substation, transformer, switchgear, padmount, and Tesla relay GLBs.

```sh
kiln meshsubstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fence` |  | include perimeter chain-link security fence |
| `-finish finish` | `industrial` | surface finish: industrial, green, galvanized, rusted, scifi |
| `-glow` | `true` | include glowing status and arc indicators |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `yard` | substation preset: yard, transformer, switchgear, padmount, tesla, fenced |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and wire variation |
| `-wires` | `true` | include overhead catenary busbar cables |

## kiln meshpowerline

Generate procedural powerline pylon, utility pole, urban pole, H-frame, catenary span, and storm-damaged pole GLBs.

```sh
kiln meshpowerline [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | structure material finish: galvanized, wood, concrete, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pylon` | powerline preset: pylon, woodpole, urban, hframe, span, or damaged |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and cable variation |
| `-tower-height height` |  | tower or pole height in meters (0 uses preset default) |
| `-transformer` | `true` | include pole-mounted transformer drum or control box |
| `-wires` | `true` | include sagging catenary conductor cables |

## kiln meshstreetcar

Generate procedural streetcar and urban tram GLBs (vintage, euro, modern, doubledecker, cyber, wrecked).

```sh
kiln meshstreetcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body color scheme override: crimson, yellow, blue, green, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include glowing headlights and warm interior window glow |
| `-out file` |  | output GLB file (required) |
| `-pantograph` | `true` | include roof overhead pantograph or trolley pole |
| `-preset preset` | `vintage` | streetcar preset: vintage, euro, modern, doubledecker, cyber, or wrecked |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-tracks` |  | include cobblestone/asphalt embedded steel tram rails beneath |

## kiln meshsolartower

Generate procedural concentrated solar power tower, heliostat field, colony solar mast, parabolic trough, sun-beacon, and ruined solar spire GLBs.

```sh
kiln meshsolartower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `concrete` | architectural surface finish: concrete, steel, mars, rusted, or scifi |
| `-glow` | `true` | include emissive superheated thermal receiver crown |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mirrors panels` | `12` | number of heliostat mirror panels (4..16) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `csp` | solar tower preset: csp, heliostat, colony, parabolic, beacon, or ruined |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for panel and damage variation |

## kiln meshsatellitedish

Generate procedural radio telescope, military radar, rooftop satellite dish, comms array, radome, and sci-fi uplink GLBs.

```sh
kiln meshsatellitedish [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-azimuth degrees` |  | dish azimuth yaw rotation in degrees (0..360) |
| `-beacon` | `true` | include red aviation/status warning beacon |
| `-elevation degrees` | `45` | dish elevation tilt angle in degrees (15..85) |
| `-finish finish` |  | surface finish: white, olive, galvanized, rusted, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `telescope` | dish preset: telescope, military, rooftop, array, radome, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic variation seed |

## kiln meshanchor

Generate procedural ship anchor GLBs (admiralty, stockless, grapnel, shipwreck, monument, danforth).

```sh
kiln meshanchor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain` | `true` | include heavy forged iron anchor chain draped at base |
| `-finish finish` |  | metal finish: iron, rusted, brass, galvanized, or barnacle (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `admiralty` | anchor preset: admiralty, stockless, grapnel, shipwreck, monument, or danforth |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for chain drape and weathering detail |
| `-stock` | `true` | include wooden/iron cross-stock bar |

## kiln meshbuoy

Generate procedural maritime navigation sea buoy GLBs (channel, weather, mooring, spar, racing, scifi).

```sh
kiln meshbuoy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell` | `true` | include suspended bronze fog bell |
| `-color color` |  | primary hull color: red, green, yellow, orange, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive flashing navigation lantern |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `channel` | buoy preset: channel, weather, mooring, spar, racing, or scifi |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and hardware variation |

## kiln meshfountainplaza

Generate procedural civic town-square fountain plaza GLBs with tiered fountains, radial paving, curved benches, lamps, and planters.

```sh
kiln meshfountainplaza [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-benches benches` | `4` | number of curved perimeter benches (0..6) |
| `-finish finish` |  | stone finish override: limestone, marble, terracotta, granite, or mossy (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamps lamps` | `4` | number of perimeter lamps (0..6) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `european` | plaza preset: european, courtyard, modern, fantasy, garden, or ruined |
| `-scale scale` | `1` | uniform plaza scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for paving, foliage, and weathering variation |
| `-water` | `true` | include reflective water pool and arcing splash jets |

## kiln meshshipwheel

Generate procedural sailing-ship helm wheel, double warship station, brass yacht wheel, telegraph console, wall wheel, and airship helm GLBs.

```sh
kiln meshshipwheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | wheel rotation angle in degrees (0..360) |
| `-binnacle` |  | include a brass compass binnacle pedestal ahead of the wheel |
| `-finish finish` |  | material finish: mahogany, oak, weathered, brass, or steampunk (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `galleon` | ship wheel preset: galleon, double, brass, telegraph, wall, or airship |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-spokes spokes` |  | number of turned wheel spokes: 6, 8, or 10 (0 uses preset default) |

## kiln meshtreasurepile

Generate procedural dragon gold hoard, pirate treasure cave pile, bullion stack, relic cluster, and cursed treasure mound GLBs.

```sh
kiln meshtreasurepile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chalices chalices` | `3` | number of golden chalices or goblets (0..6) |
| `-chest` |  | include a half-buried open treasure chest |
| `-gems gemstones` | `12` | number of faceted gemstones (4..24) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `hoard` | treasure pile preset: hoard, pirate, bullion, relics, small, or cursed |
| `-radius radius` |  | mound spread radius in meters (0 selects preset default) |
| `-scale scale` | `1` | uniform output scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for scatter and prop placement |

## kiln meshthrone

Generate procedural royal, darklord, stone, baroque, ice, and scifi throne GLBs.

```sh
kiln meshthrone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-braziers` |  | include flanking fire braziers/pillars (default true for stone) |
| `-canopy` |  | include tall draped throne canopy/backdrop (default true for baroque) |
| `-color color` |  | theme color: crimson, royal, obsidian, gold, or ice (empty uses preset default) |
| `-dais` | `true` | include stepped carpeted dais platform |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `royal` | throne preset: royal, darklord, stone, baroque, ice, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for sculptural detail variation |

## kiln mesharmoryrack

Generate procedural armory weapon rack, armor stand, tactical gun locker, samurai dojo stand, heraldic wall plaque, and sci-fi armory bay GLBs (medieval, armorstand, tactical, samurai, wall, scifi).

```sh
kiln mesharmoryrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | rack material finish: oak, iron, tactical, lacquer, or scifi (empty selects preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | armory rack preset: medieval, armorstand, tactical, samurai, wall, or scifi |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weapon and accessory variation |
| `-shields` | `true` | include shields, helmets, or secondary armor gear on the rack |
| `-slots slots` | `5` | number of weapon display slots (3..8) |

## kiln meshroyalbed

Generate procedural four-poster royal canopy, Baroque, gothic, Oriental, noble, and dais bed GLBs.

```sh
kiln meshroyalbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | fabric palette color: crimson, royal, emerald, ivory, or gothic (empty uses preset default) |
| `-curtains` | `true` | include tied-back corner canopy drapes (defaults false for noble unless set) |
| `-dais` |  | elevate bed on a 2-step carpeted chamber dais (defaults true for preset dais) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pillows pillows` | `4` | number of plump pillows and bolsters (2..6) |
| `-preset preset` | `fourposter` | royal bed preset: fourposter, baroque, gothic, oriental, noble, or dais |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic drape and cushion variation |

## kiln meshbanquet

Generate a procedural medieval great-hall banquet table setpiece GLB (royal, viking, tavern, gothic, outdoor, round).

```sh
kiln meshbanquet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candles` | `true` | include lit table candelabras |
| `-cloth` | `true` | include draped table runner or tablecloth |
| `-feast` | `true` | populate table with platters, goblets, tankards, and bread |
| `-finish finish` |  | material finish: royal, oak, viking, gothic, or rustic (empty selects preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `royal` | banquet preset: royal, viking, tavern, gothic, outdoor, or round |
| `-scale scale` | `1` | uniform scale factor (> 0, \<= 10) |
| `-seats int` | `8` | number of place settings (4..12) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and cloth variation |

## kiln meshdivingbell

Generate procedural deep-sea diving bell, bathysphere, offshore saturation bell, Victorian copper bell, Art-Deco pod, wrecked bell, and gantry cradle GLBs.

```sh
kiln meshdivingbell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cage` |  | include protective tubular bumper frame (defaults true for bathysphere, saturation, wrecked, gantry) |
| `-finish finish` |  | hull material finish: yellow, iron, copper, artdeco, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive interior cabin glow and exterior dive floodlights |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `bathysphere` | diving bell preset: bathysphere, saturation, victorian, artdeco, wrecked, or gantry |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-tanks` |  | include external breathing-gas cylinder rack (defaults true for saturation) |

## kiln meshharborcrane

Generate procedural container-port STS gantry, RTG yard, shipyard jib, medieval wooden treadwheel, stiff-leg derrick, and sci-fi harbor crane GLBs.

```sh
kiln meshharborcrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boom-angle factor` | `0.5` | boom elevation or trolley offset factor in \[0, 1\] |
| `-color color` |  | structural color theme: red, blue, yellow, green, rusted, or scifi (empty uses preset default) |
| `-container` | `true` | include suspended cargo container or crate on spreader |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `gantry` | harbor crane preset: gantry, rtg, jib, wooden, derrick, or scifi |
| `-scale scale` | `1` | uniform model scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and detail variation |

## kiln meshspyglass

Generate procedural nautical spyglass, field binoculars, lookout pedestal, and steampunk scope GLBs (pirate, stand, binoculars, lookout, steampunk, cased).

```sh
kiln meshspyglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-draws tubes` | `4` | number of telescoping brass draw tubes (2..4) |
| `-extend factor` | `0.75` | telescoping draw extension factor (0..1) |
| `-finish finish` | `brass` | metal finish: brass, aged, chrome, black, or steampunk |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pirate` | spyglass preset: pirate, stand, binoculars, lookout, steampunk, or cased |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle ornament variation |

## kiln meshlifering

Generate procedural maritime lifebuoy ring, pier rescue cabinet, dock post, vintage liner, poolside station, and ship-rail cradle GLBs.

```sh
kiln meshlifering [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color scheme` |  | lifebuoy color scheme: orange, red, white, yellow, or vintage (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-post` |  | include pier mounting post or stand (defaults true for cabinet, post, and pool) |
| `-preset preset` | `ring` | lifebuoy preset: ring, cabinet, post, vintage, pool, or shiprail |
| `-rope` | `true` | include looped grab rope and coiled throw line |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |

## kiln meshgunpowder

Generate procedural explosive gunpowder keg, barrel stack, open powder keg, horn flask, naval magazine, and blasting detonator GLBs.

```sh
kiln meshgunpowder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `red` | barrel finish color: red, oak, charred, yellow, or naval |
| `-hoops hoops` | `4` | number of metal barrel hoops (4 or 6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include lit glowing spark at the fuse tip |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `keg` | gunpowder prop preset: keg, stack, open, horn, magazine, or blasting |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |

## kiln meshcannonball

Generate procedural cannonball stacks, shot-garland racks, chain-shot, siege mortar bombs, and heated hot-shot cradles.

```sh
kiln meshcannonball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `iron` | ordnance surface finish: iron, rusted, bronze, or hotshot |
| `-frame` | `true` | include oak shot-garland retaining frame, chocks, or hearth pad |
| `-glow` |  | enable glowing red-hot heated shot emissive finish |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers layers` | `3` | number of stack layers or ordnance count (2..4) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pyramid` | ordnance preset: pyramid, triangular, chainshot, rack, mortar, or hotshot |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cast-iron pitting and placement jitter |

## kiln meshbathyscaphe

Generate procedural deep-ocean research submersible, bathyscaphe, ROV, solo explorer, steampunk, and sci-fi mini-sub GLBs.

```sh
kiln meshbathyscaphe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms` | `true` | include articulated robotic manipulator claws |
| `-color palette` |  | hull color palette: yellow, orange, white, navy, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include emissive front LED/halogen floodlight array |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `research` | submersible preset: research, trieste, rov, solo, steampunk, or scifi |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed |
| `-skids` | `true` | include protective bottom landing skids |

## kiln meshwheelchair

Generate procedural hospital, vintage, electric, sports, abandoned, and sci-fi wheelchair GLBs.

```sh
kiln meshwheelchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | frame material finish: chrome, black, wood, rusted, or scifi (empty uses preset default) |
| `-footrests` | `true` | include hinged front footrest plates |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `hospital` | wheelchair preset: hospital, vintage, electric, sports, abandoned, or scifi |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-spokes spokes` | `12` | number of radial wheel spokes (8..20) |

## kiln meshmri

Generate procedural hospital MRI, CT scanner, open-bore scanner, surgical C-arm, and sci-fi med-scanner GLBs.

```sh
kiln meshmri [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-console` |  | include adjacent technician diagnostic monitor cart |
| `-finish finish` |  | surface finish: clinical, blue, gray, weathered, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive bore LED ring and console screens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `mri` | scanner preset: mri, ct, open, carm, scifi, or abandoned |
| `-scale scale` | `1` | uniform model scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-table-pos float` | `0.35` | patient table slide extension into bore (0.0..1.0) |

## kiln meshgurney

Generate procedural hospital gurney, ambulance cot, ICU bed, morgue table, abandoned gurney, and sci-fi medbay biobed GLBs.

```sh
kiln meshgurney [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: hospital, chrome, orange, rusted, or scifi (empty uses preset default) |
| `-incline angle` | `15` | backrest tilt angle in degrees (0..60) |
| `-iv` | `true` | include attached corner IV drip pole and hanging saline bag |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `er` | gurney preset: er, ambulance, icu, morgue, abandoned, or scifi |
| `-rails` | `true` | raise chrome or molded side safety guardrails |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for caster swivel and cloth/wear variation |

## kiln meshoperatingtable

Generate procedural surgical operating table, overhead lamp, and Mayo tray GLBs (modern, vintage, dental, cyber, field, abandoned).

```sh
kiln meshoperatingtable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: steel, clinical, vintage, rusted, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include articulated overhead surgical shadowless lamp |
| `-lit` | `true` | enable emissive overhead surgical lamp pods and displays |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `modern` | table preset: modern, vintage, dental, cyber, field, or abandoned |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for instrument and wear variation |
| `-tray` | `true` | include wheeled stainless-steel Mayo surgical instrument stand |

## kiln meshdistillery

Generate procedural multi-material distillery, moonshine still, brewery vat, and alchemist alembic GLBs (copper, moonshine, brewery, alchemist, column, cellar).

```sh
kiln meshdistillery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barrels barrels` | `1` | number of oak aging or condenser barrels (0..4) |
| `-finish finish` |  | metal and patina finish: copper, aged, steel, brass, or alchemy (empty uses preset default) |
| `-glow` | `true` | include glowing firebox embers or glowing alchemy distillate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `copper` | distillery preset: copper, moonshine, brewery, alchemist, column, or cellar |
| `-scale float` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and stone variation |

## kiln meshespresso

Generate procedural espresso machine and cafe coffee station GLB props (commercial, vintage, barista, home, diner, scifi).

```sh
kiln meshespresso [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | chassis finish color: chrome, red, black, brass, or teal (empty uses preset default) |
| `-cups cups` | `4` | number of stacked porcelain cups on warmer or counter (0..8) |
| `-grinder` |  | include adjacent bean-hopper burr grinder |
| `-groups groups` | `2` | number of brew groups or warming stations (1..3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `commercial` | espresso prop preset: commercial, vintage, barista, home, diner, or scifi |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cup placement and bean pile variation |

## kiln meshbeertap

Generate procedural pub draft-beer tap tower, kegerator, cask pump, tavern keg, and cyberpunk bar dispenser GLBs (tbar, bridge, kegerator, cask, tavern, cyber).

```sh
kiln meshbeertap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | metallic finish: brass, chrome, copper, black, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit glowing tap medallions and neon accents |
| `-out file` |  | output GLB file (required) |
| `-pints int` | `2` | number of foaming pint glasses or wooden tankards on drip tray (0..4) |
| `-preset preset` | `tbar` | beer tap preset: tbar, bridge, kegerator, cask, tavern, or cyber |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for handle profiles, foam variation, and pint placement |
| `-taps faucets` | `4` | number of draft faucets (2..6) |

## kiln meshwinerack

Generate procedural wine-rack, cellar unit, iron cage, barrel bar, wine cooler, and countertop rack GLBs.

```sh
kiln meshwinerack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `5` | number of bottle columns (3..8) |
| `-fill bottles` | `0.85` | fraction of slots stocked with wine bottles (0.2..1.0) |
| `-finish finish` |  | frame finish: oak, walnut, iron, steel, or weathered (empty uses preset default) |
| `-glasses` | `true` | include stemmed wine glasses where supported |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `cellar` | wine rack preset: cellar, diamond, iron, barrel, cooler, or counter |
| `-rows tiers` | `4` | number of bottle tiers (2..6) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle placement and bottle variation |

## kiln meshcentrifuge

Generate procedural laboratory, industrial, aerospace, and sci-fi centrifuge GLBs (bench, floor, industrial, aerospace, vintage, scifi).

```sh
kiln meshcentrifuge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: clinical, steel, industrial, vintage, or scifi (empty uses preset default) |
| `-glow` | `true` | enable backlit LED display, indicator lights, and glowing sample vials |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` |  | open lid, door, hatch, or canopy revealing rotor and sample tubes |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `bench` | centrifuge preset: bench, floor, industrial, aerospace, vintage, or scifi |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for rotor angle and sample variation |
| `-tubes 4..12` | `8` | number of sample vials in rotor (4..12) |

## kiln meshincubator

Generate procedural bio-lab, sci-fi specimen, hatchery, neonatal, farm, and breached incubator GLBs.

```sh
kiln meshincubator [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | material color theme: cyan, green, amber, clinical, or wood (empty uses preset default) |
| `-eggs eggs` | `4` | number of eggs for hatchery and farm presets (1..6) |
| `-glow` | `true` | include emissive nutrient fluid, heat lamp, or LED telemetry readout |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `specimen` | incubator preset: specimen, lab, hatchery, neonatal, farm, or broken |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bubbles, egg tilt, and shard variation |

## kiln meshfume

Generate procedural laboratory fume hood, cleanroom glovebox, biosafety cabinet, and industrial exhaust hood GLBs.

```sh
kiln meshfume [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: clinical, gray, steel, weathered, or scifi (empty uses preset default) |
| `-glassware` | `true` | populate interior workdeck with flasks, beakers, and reagent bottles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include lit interior fluorescent, UV, or containment task light |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `hood` | containment preset: hood, glovebox, biosafety, industrial, scifi, or abandoned |
| `-sash height` | `0.35` | vertical glass sash open height in 0.0..1.0 |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for glassware placement and detail variation |

## kiln meshxray

Generate procedural hospital, airport-security, dental, and vintage X-ray prop GLBs (radiology, lightbox, mobile, airport, dental, vintage).

```sh
kiln meshxray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-films film` | `2` | number of radiograph film sheets on lightbox (1..4) |
| `-finish finish` | `clinical` | surface finish palette: clinical, gray, chrome, airport, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing lightbox, collimator lamp, and monitor screens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `radiology` | X-ray prop preset: radiology, lightbox, mobile, airport, dental, or vintage |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |

## kiln meshtorii

Generate procedural Japanese Shinto Torii gate landmark GLBs (myojin, shinmei, ryobu, stone, corridor, ruined).

```sh
kiln meshtorii [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count gates` | `1` | number of sequential gates (1..6; corridor defaults to 5) |
| `-finish finish` |  | material finish: vermilion, cedar, stone, mossy, or dark (default: preset finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` |  | include flanking stone toro lanterns (stone defaults to true unless set) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `myojin` | torii preset: myojin, shinmei, ryobu, stone, corridor, or ruined |
| `-rope` | `true` | include braided shimenawa rope and white paper shide (shinmei defaults to false unless set) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and organic variation |

## kiln meshivstand

Generate procedural hospital IV drip stand, ICU infusion tower, blood-transfusion pole, field tripod, vintage, and sci-fi bio-infusion GLBs.

```sh
kiln meshivstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bags count` | `2` | hanging IV drip bags or bottles count (1..4; defaults to preset count if omitted) |
| `-finish finish` |  | surface finish: chrome, clinical, olive, rusted, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive pump LCD screens and glowing scifi vials |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `hospital` | IV stand preset: hospital, icu, blood, field, vintage, or scifi |
| `-pumps count` | `1` | pole-mounted digital infusion pumps count (0..3; defaults to preset count if omitted) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle bag and tubing variation |

## kiln meshgong

Generate procedural East-Asian temple, dojo, symphonic, gamelan, tabletop, and war gong GLBs.

```sh
kiln meshgong [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boss` | `true` | raise a hammered central dome boss (false for flat tam-tam face) |
| `-finish finish` | `bronze` | gong metal finish: bronze, gold, aged, lacquer, or iron |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mallet` | `true` | include padded felt and wood striking mallet |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `temple` | gong preset: temple, dojo, symphonic, gamelan, tabletop, or war |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hammered surface and cord variation |
| `-tassels` | `true` | include hanging crimson silk frame tassels |

## kiln meshtaiko

Generate procedural Japanese Taiko drum GLBs (odaiko, nagado, shime, war, ensemble, festival).

```sh
kiln meshtaiko [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `keyaki` | barrel wood finish: keyaki, crimson, black, aged, or festival |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `odaiko` | taiko drum preset: odaiko, nagado, shime, war, ensemble, or festival |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-sticks` | `true` | include paired wooden bachi drumsticks |
| `-studs studs` | `24` | brass rim studs count per row (16..40) |

## kiln meshkotatsu

Generate procedural Japanese kotatsu heated table setpieces (classic, ryokan, modern, round, summer, hearth).

```sh
kiln meshkotatsu [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | fabric color theme: indigo, crimson, plaid, cream, or matcha (empty uses preset default) |
| `-cushions cushions` | `4` | number of zabuton floor cushions or zaisu chairs (0..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | kotatsu preset: classic, ryokan, modern, round, summer, or hearth |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and fabric variation |
| `-tatami` | `true` | include woven tatami floor mat base with brocade border |
| `-tea` | `true` | include teapot, teacups, and mikan tangerine bowl (or preset tabletop props) |

## kiln meshshoji

Generate procedural Japanese shoji screen, folding byobu, yukimi-shoji, moon-window, fusuma, and torn dojo partition GLBs.

```sh
kiln meshshoji [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `cedar` | wood and trim finish: cedar, darkwood, lacquer, bamboo, or aged |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable warm backlit translucent paper glow |
| `-open open` | `0.25` | sliding door open fraction or folding zigzag angle factor (0..1) |
| `-out file` |  | output GLB file (required) |
| `-panels panels` | `4` | number of screen panels (2..6) |
| `-preset preset` | `sliding` | shoji preset: sliding, folding, yukimi, moon, fusuma, or torn |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for grain and damage variation |

## kiln meshlawnmower

Generate procedural lawnmower prop GLBs (push, riding, zeroturn, reel, robot, electric).

```sh
kiln meshlawnmower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bag` | `true` | include rear grass-catcher bag attachment |
| `-color color` |  | body paint color: red, green, yellow, orange, or blue (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `push` | lawnmower preset: push, riding, zeroturn, reel, robot, or electric |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for tire tread and fabric variation |

## kiln meshgrill

Generate procedural backyard barbecue grill prop GLBs (kettle, gas, smoker, park, hibachi, brick).

```sh
kiln meshgrill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body finish color: black, red, steel, green, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing charcoal embers |
| `-open` |  | open the grill lid or swing the grate to reveal coals |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `kettle` | grill preset: kettle, gas, smoker, park, hibachi, or brick |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for coal, food, and brick variation |
| `-tools` | `true` | include hanging spatula/tongs and propane tank where applicable |

## kiln meshwheelbarrow

Generate procedural construction steel, medieval wooden, dual-wheel garden, mining ore, concrete, and tipped wheelbarrow GLBs.

```sh
kiln meshwheelbarrow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | tray finish color: blue, red, yellow, wood, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-load load` |  | tray load fill: none, dirt, bricks, ore, logs, or concrete (empty uses preset default) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `steel` | wheelbarrow preset: steel, medieval, garden, mining, concrete, or tipped |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-shovel` |  | include leaning spade/shovel resting in tray (defaults true for concrete and garden) |

## kiln meshpicnic

Generate procedural park picnic table, patio umbrella table, concrete rest-stop table, octagon beer-garden bench, steel park table, and meadow blanket picnic setpiece GLBs.

```sh
kiln meshpicnic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | include woven wicker picnic basket and tableware props (enabled by default for blanket preset) |
| `-cloth` |  | include draped red-and-white checkered picnic cloth |
| `-finish finish` |  | surface finish: cedar, weathered, concrete, green, or painted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `wood` | picnic preset: wood, umbrella, concrete, octagon, blanket, or steel |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, umbrella, and prop variation |
| `-umbrella` |  | include tall octagonal patio sun umbrella (enabled by default for umbrella preset) |

## kiln meshhenhouse

Generate procedural farm chicken coop, poultry run, red barn coop, tractor, medieval dovecote, and modern garden coop GLBs.

```sh
kiln meshhenhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-eggs` | `true` | include straw nesting box with eggs and feed trough |
| `-finish finish` |  | material finish: wood, redbarn, cedar, weathered, or white (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `coop` | henhouse preset: coop, run, redbarn, tractor, medieval, or modern |
| `-ramp` | `true` | include a cleated wooden chicken ramp |
| `-run` |  | attach an enclosed wire-mesh poultry run |
| `-scale scale` | `1` | uniform scale multiplier (> 0 and \<= 20) |
| `-seed seed` | `1` | deterministic PRNG seed for straw, egg, and plank variation |

## kiln meshhaybale

Generate procedural hay bale, barn stack, haystack, silage, and harvest cluster GLBs (round, rectangular, stack, haystack, silage, wagon).

```sh
kiln meshhaybale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count count` | `1` | number of bales in stack/cluster count (1..9; defaults per preset when omitted) |
| `-finish finish` |  | straw/wrap finish: golden, dry, weathered, silage, or autumn (empty uses preset default) |
| `-fork` |  | include leaning wooden pitchfork with forged iron tines (default true for stack) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `round` | hay bale preset: round, rectangular, stack, haystack, silage, or wagon |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic straw, lump, and placement variation |
| `-twine` | `true` | include sisal baling twine wraps or wrap bands |

## kiln meshpagodalantern

Generate procedural Japanese stone and bronze garden lantern (Toro) GLBs (kasuga, yukimi, oribe, bronze, pagoda, mossy).

```sh
kiln meshpagodalantern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: granite, mossy, sandstone, bronze, or basalt (default: preset finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm glowing fire-chamber lantern core |
| `-moss` |  | include weathered moss caps on eaves and plinth |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `kasuga` | lantern preset: kasuga, yukimi, oribe, bronze, pagoda, or mossy |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed for weathering and moss placement |
| `-tiers tiers` | `3` | number of roof tiers for pagoda preset (1..3) |

## kiln meshbamboofence

Generate procedural Japanese garden and tropical bamboo fence GLBs (kenninji, yotsume, gate, palisade, corner, roof).

```sh
kiln meshbamboofence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fence-height height` |  | fence height in meters (0 uses preset default, otherwise 0.5..5.0) |
| `-finish finish` | `aged` | bamboo finish palette: fresh, aged, charred, golden, or mossy |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots` | `true` | include decorative black palm-twine lashing knots |
| `-length length` |  | fence panel length in meters (0 uses preset default, otherwise 0.6..12.0) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `kenninji` | bamboo fence preset: kenninji, yotsume, gate, palisade, corner, or roof |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for culm node and height variation |

## kiln meshsleepingbag

Generate procedural survival sleeping bag and bedroll GLBs (mummy, rectangular, rolled, cot, frontier, shelter).

```sh
kiln meshsleepingbag [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | outer shell color: orange, olive, blue, red, tan, or plaid (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` | `true` | fold back top flap revealing inner lining |
| `-out file` |  | output GLB file (required) |
| `-pad` | `true` | include foam sleeping pad or tarp beneath |
| `-pillow` | `true` | include camp pillow or frontier pillow log |
| `-preset preset` | `mummy` | sleeping bag preset: mummy, rectangular, rolled, cot, frontier, or shelter |
| `-scale scale` | `1` | uniform mesh scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for baffle and fold variation |

## kiln meshatm

Generate procedural urban bank ATM, store kiosk, walk-up bay, drive-up pedestal, heist-damaged ATM, and cyberpunk credit terminal GLBs.

```sh
kiln meshatm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` |  | include protective top rain hood/canopy (defaults true for walkup and driveup unless explicitly set) |
| `-color color` |  | cabinet color scheme: navy, silver, black, green, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing screen, header marquee, and card-slot LED |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `bank` | ATM preset: bank, store, walkup, cyber, heist, or driveup |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for heist debris, wires, and subtle detail variation |

## kiln meshshoppingcart

Generate procedural shopping cart, nested corral, warehouse flatbed, survivor loot cart, and grocery basket GLBs (classic, nested, flatbed, survivor, basket, full).

```sh
kiln meshshoppingcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `red` | plastic accent and finish color: red, blue, green, yellow, or rusted |
| `-count int` | `4` | number of interlocked carts for nested preset or stacked baskets (2..5) |
| `-items` |  | populate cart or basket with grocery or scavenged items |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | shopping cart preset: classic, nested, flatbed, survivor, basket, or full |
| `-scale scale` | `1` | uniform world scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for caster angles and item placement |

## kiln meshcooler

Generate procedural insulated ice-chest cooler prop GLBs (classic, rotomolded, vintage, jug, wheeled, cryo).

```sh
kiln meshcooler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | shell color override: red, blue, tan, orange, mint, or white (empty uses preset default) |
| `-drinks int` | `4` | number of beverage cans or bottles nestled in ice (0..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open` |  | open lid to reveal interior ice bed and drinks |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | cooler preset: classic, rotomolded, vintage, jug, wheeled, or cryo |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ice and drink placement |

## kiln meshturnstile

Generate procedural subway, speedgate, full-height, vintage, stadium, and cyber turnstile GLBs.

```sh
kiln meshturnstile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | cabinet housing finish: steel, dark, brass, yellow, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanes lanes` | `1` | number of side-by-side passage lanes (1..4) |
| `-lit` | `true` | include emissive green/red lane status arrows and contactless card pad glow |
| `-open` |  | retract speedgate wings / cyber barriers and show green go status |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `subway` | turnstile preset: subway, speedgate, fullheight, vintage, stadium, or cyber |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle rotor angle and detail variation |

## kiln meshcashregister

Generate procedural cash register and retail POS terminal GLBs (antique, retro, pos, cafe, open, scifi).

```sh
kiln meshcashregister [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | optional chassis surface finish: brass, beige, black, chrome, or scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the display screen, price flags, or holographic emitter |
| `-open` |  | slide the cash drawer open to reveal compartments, banknotes, and coins |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `antique` | cash register preset: antique, retro, pos, cafe, open, or scifi |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-scanner` |  | include a countertop handheld barcode scanner and card terminal |
| `-seed seed` | `1` | deterministic PRNG seed for bill stacks, coins, and receipt variation |

## kiln meshguardbooth

Generate procedural guard booth, checkpoint, sentry box, tollbooth, and barrier gate GLBs (military, parking, sentry, toll, industrial, scifi).

```sh
kiln meshguardbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: olive, white, wood, industrial, or scifi (empty uses preset default) |
| `-gate` | `true` | include adjacent striped drop-arm barrier gate (defaults false for sentry unless set) |
| `-gate-open` |  | raise barrier gate arm into open position |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive interior desk light, warning beacon, and status strips |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `military` | guard booth preset: military, parking, sentry, toll, industrial, or scifi |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle procedural variation |

## kiln meshmetaldetector

Generate procedural security metal detector arch, body scanner, handheld wand, mine-sweeper, and sci-fi checkpoint GLBs.

```sh
kiln meshmetaldetector [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alarm` |  | show red alert LEDs instead of green clear status |
| `-finish finish` |  | housing finish palette: gray, black, white, olive, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive status bars, scan curtains, and LCD screen |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `arch` | detector preset: arch, bodyscanner, handheld, minesweeper, checkpoint, or scifi |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and sensor angle variation |
| `-tray` | `true` | include adjacent security bin tray table or field gear tray |

## kiln meshpitstop

Generate procedural motorsport pit-stop gantry, pit-wall stand, paddock garage, fuel rig, start/finish arch, and tire barrier GLBs.

```sh
kiln meshpitstop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive pit-release LED lights and telemetry screens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `gantry` | pit-stop preset: gantry, pitwall, garage, fuelrig, startarch, or tires |
| `-scale scale` | `1` | uniform world scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-team color` | `red` | team livery color: red, blue, silver, yellow, or green |
| `-tires tires` | `4` | number of stacked slick racing tires (2..8) |

## kiln meshdisplaycase

Generate procedural museum, jewelry, trophy, bakery, broken heist, and sci-fi display case GLBs.

```sh
kiln meshdisplaycase [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-artifact artifact` |  | optional exhibit artifact override: diamond, crown, vase, trophies, or pastries |
| `-finish finish` |  | optional pedestal/frame finish override: marble, walnut, brass, steel, or scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include interior spotlight, LED strip, alarm laser, or holographic emitter |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `museum` | display case preset: museum, jewelry, trophy, bakery, broken, or scifi |
| `-scale factor` | `1` | uniform scale factor (0.05..25) |
| `-seed seed` | `1` | deterministic PRNG seed for shard, trophy, and pastry placement |

## kiln meshwashingmachine

Generate procedural washing machine and laundromat prop GLBs (frontload, laundromat, stacked, topload, vintage, abandoned).

```sh
kiln meshwashingmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | include plastic laundry basket and detergent jug prop |
| `-color color` |  | cabinet finish color: white, silver, black, mint, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing LED cycle timer display |
| `-open` |  | open porthole door or top lid to reveal stainless inner drum |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `frontload` | washing machine preset: frontload, laundromat, stacked, topload, vintage, or abandoned |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |

## kiln meshfridge

Generate procedural refrigerator and beverage cooler GLBs (retro, modern, store, commercial, mini, abandoned).

```sh
kiln meshfridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | exterior finish color: steel, mint, red, cream, black, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include interior lighting, backlit marquee, or digital display glow |
| `-open` |  | swing door open to reveal interior shelves and stocked drinks/food |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `retro` | refrigerator preset: retro, modern, store, commercial, mini, or abandoned |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for stocked items and weathering variation |

## kiln meshoven

Generate procedural kitchen range, wood-fired pizza oven, commercial stove, vintage cookstove, bakery deck oven, and retro stove GLBs.

```sh
kiln meshoven [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body finish color: steel, black, brick, cream, or red (empty uses preset default) |
| `-cookware` | `true` | include cookware (pot, skillet, kettle, loaves, or pizza peel) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm interior oven glow or pizza hearth flames |
| `-open` |  | hinge oven door ajar revealing interior wire racks |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `range` | oven preset: range, pizza, commercial, vintage, bakery, or retro |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |

## kiln meshmannequin

Generate procedural fashion, tailor, artist, crash-test, horror, and cyber mannequin GLBs.

```sh
kiln meshmannequin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: white, linen, wood, yellow, chrome, or weathered (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-pose pose` |  | mannequin pose: neutral, contrapposto, action, or seated (empty uses preset default) |
| `-preset preset` | `fashion` | mannequin preset: fashion, tailor, artist, crashtest, horror, or cyber |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for pose, crack, and detail variation |
| `-stand` | `true` | include circular glass/wood display plinth or tripod pedestal |

## kiln meshcheckout

Generate procedural supermarket checkout lanes, self-checkout kiosks, convenience counters, fast-food registers, and cyber RFID portals.

```sh
kiln meshcheckout [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `blue` | counter color theme: blue, red, green, gray, or cyber |
| `-items` | `true` | populate conveyor belt and shelves with groceries, candy, snacks, or trays |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit lane-number lantern, status beacon, and glowing POS screens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `supermarket` | checkout preset: supermarket, selfcheckout, convenience, express, fastfood, or cyber |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for grocery item layout and variation |

## kiln meshclawmachine

Generate procedural arcade claw crane and UFO catcher cabinet GLBs (arcade, ufo, pastel, retro, mini, cyber).

```sh
kiln meshclawmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-claw-drop extension` | `0.35` | claw cable drop extension (0.0..1.0) |
| `-color theme` |  | cabinet color theme: red, pink, blue, yellow, or cyber (empty = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit marquee and interior LED corner strips |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `arcade` | claw machine preset: arcade, ufo, pastel, retro, mini, or cyber |
| `-prizes int` | `10` | number of plush toys and prize capsules piled inside (4..18) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prize layout and claw position |

## kiln meshfoodtruck

Generate procedural urban street-food truck GLBs (taco, coffee, ramen, icecream, burger, cyber).

```sh
kiln meshfoodtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | optional body paint color: yellow, red, mint, pink, white, or cyber |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm lit serving window, headlights, lanterns, and menu sign |
| `-open` | `true` | open side serving hatch and fold-down counter |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `taco` | food truck preset: taco, coffee, ramen, icecream, burger, or cyber |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and signage variation |
| `-sign` | `true` | include sidewalk A-frame chalkboard menu and roof marquee |

## kiln meshdinerbooth

Generate procedural retro diner, curved lounge, cafe, fast-food, noir, and cyber booth setpiece GLBs.

```sh
kiln meshdinerbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | upholstery color override: red, teal, burgundy, tan, black, or cyber (empty = preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include warm tabletop, wall, or neon booth lamp |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `retro` | booth preset: retro, curved, cafe, fastfood, noir, or cyber |
| `-props` | `true` | populate tabletop with napkin dispenser, condiments, mugs, or wallbox |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for tabletop prop placement variation |

## kiln meshphotobooth

Generate procedural photo booth, purikura, passport kiosk, vintage boardwalk, selfie ring-light, and cyberpunk holo-booth GLBs.

```sh
kiln meshphotobooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | palette color override: red, cream, pink, blue, wood, or cyber (empty uses preset default) |
| `-curtain fraction` | `0.25` | curtain pulled-open fraction (0.0 closed .. 1.0 open) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit marquee, interior flash diffuser, and illuminated screens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `classic` | photo booth preset: classic, purikura, passport, vintage, selfie, or cyber |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for curtain ripple and photo strip variation |

## kiln meshlocker

Generate procedural school, gym, station, military, parcel, and horror locker bank GLBs.

```sh
kiln meshlocker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `4` | number of side-by-side locker bays (2..6) |
| `-bench` |  | include wooden locker-room bench in front |
| `-color color` |  | locker finish color: blue, gray, red, green, olive, or rusted (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-open-bay 0..6` |  | 1-based index of locker door swung open (0..6, 0 = all closed) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `school` | locker preset: school, gym, station, military, parcel, or horror |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware, prop, and wear variation |

## kiln meshgachapon

Generate procedural Japanese gachapon capsule-toy dispenser and gumball machine GLBs (bank, single, gumball, triple, mini, cyber).

```sh
kiln meshgachapon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-capsules capsules` | `14` | visible prize capsules or gumballs per hopper (6..24) |
| `-color color` |  | cabinet color theme: white, red, yellow, pink, blue, or cyber (empty uses preset default) |
| `-cols columns` | `3` | side-by-side gacha columns (1..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `bank` | dispenser preset: bank, single, gumball, triple, mini, or cyber |
| `-scale multiplier` | `1` | uniform scale multiplier (0.05..20) |
| `-seed seed` | `1` | deterministic PRNG seed for capsule packing and dial variation |

## kiln meshpopcorn

Generate procedural vintage popcorn carts, cinema poppers, cotton-candy carts, and striped popcorn bucket GLBs (cart, cinema, tabletop, cottoncandy, fairground, buckets).

```sh
kiln meshpopcorn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buckets int` | `2` | number of striped popcorn boxes or cones on side tray (0..5) |
| `-color color` | `red` | enamel paint color theme: red, black, gold, pink, or blue |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm interior heating lamp and backlit marquee glow |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `cart` | popcorn prop preset: cart, cinema, tabletop, cottoncandy, fairground, or buckets |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for popcorn mound and prop variation |

## kiln meshhotdogcart

Generate procedural NYC hot-dog, pretzel, ice-cream, coffee, boardwalk, and taco vendor cart GLBs.

```sh
kiln meshhotdogcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | umbrella and accent color theme: nyc, red, yellow, pink, or green (empty uses preset default) |
| `-condiments` | `true` | include ketchup/mustard bottles, napkin box, and beverage cooler |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `nyc` | vendor cart preset: nyc, pretzel, icecream, coffee, boardwalk, or taco |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-umbrella` | `true` | include tall striped octagonal vendor umbrella or canopy |

## kiln meshwatercooler

Generate procedural water cooler, drinking fountain, bottle-filler station, vintage crock, and spare jug rack GLBs (office, fountain, bottlefiller, modern, vintage, rack).

```sh
kiln meshwatercooler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | cabinet color scheme: white, black, steel, or beige (empty uses preset default) |
| `-cups` | `true` | include side paper-cup dispenser tube and wastebasket |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level level` | `0.72` | water fill level inside translucent jug (0.2..0.95) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `office` | water cooler preset: office, fountain, bottlefiller, modern, vintage, or rack |
| `-scale scale` | `1` | uniform model scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bubbles and prop micro-variation |

## kiln meshcubicle

Generate procedural modular corporate office cubicle workstation GLBs (standard, quad, retro, modern, callcenter, security).

```sh
kiln meshcubicle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chair` | `true` | include ergonomic rolling office chair |
| `-color color` | `gray` | acoustic fabric partition color: gray, blue, beige, charcoal, or green |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive computer screens, task lights, and badge readers |
| `-monitors monitors` | `2` | number of computer monitors per workstation (1..3) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `standard` | cubicle preset: standard, quad, retro, modern, callcenter, or security |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop, binder, and sticky note variation |

## kiln meshwhiteboard

Generate procedural whiteboard, corkboard, chalkboard, heist board, flipchart, and smartboard GLBs (rolling, detective, chalkboard, heist, flipchart, smartboard).

```sh
kiln meshwhiteboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | frame finish: aluminum, oak, black, cork, or scifi (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-markers` | `true` | include tray markers, chalk, styluses, and eraser |
| `-notes notes` | `6` | number of sticky notes or pinned clue cards (0..16) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `rolling` | board preset: rolling, detective, chalkboard, heist, flipchart, or smartboard |
| `-scale multiplier` | `1` | overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for note layout and prop variation |
| `-strings` | `true` | include red conspiracy string web for detective and heist presets |

## kiln meshsynth

Generate procedural synthesizer, modular wall cabinet, stage keyboard rig, keytar, groovebox, and cyber console GLBs.

```sh
kiln meshsynth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables` | `true` | include draping modular patch cables |
| `-finish finish` | `walnut` | chassis and cheek finish: walnut, black, silver, retro, or cyber |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive LEDs, step pads, and oscilloscope display |
| `-octaves octaves` | `3` | keyboard octaves (2..5) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `analog` | synthesizer preset: analog, modular, stage, keytar, groovebox, or cyber |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for knob angles, LEDs, and cable routing |
| `-stand` | `true` | include X-frame/Z-frame keyboard stand and sustain pedal |

## kiln meshspeakerstack

Generate procedural guitar amp full-stack, concert PA line-array, reggae sound system, studio monitor, stage wedge, and boombox GLBs.

```sh
kiln meshspeakerstack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cabs cabinets` | `2` | number of stacked speaker cabinets or units (1..4) |
| `-color color` | `black` | cabinet finish color: black, tweed, red, wood, or chrome |
| `-grille` | `true` | include protective mesh grilles (false exposes woofer cones) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing power, status, and clip LEDs |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `guitar` | speaker stack preset: guitar, festival, reggae, studio, wedge, or boombox |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cable routing and subtle prop variation |

## kiln meshdjbooth

Generate procedural nightclub, vinyl, festival, lounge, portable, and cyberpunk DJ booth GLBs.

```sh
kiln meshdjbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `neon` | lighting and finish color theme: neon, cyan, magenta, amber, or wood |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-laptop` | `true` | include angled DJ laptop stand and headphones |
| `-lit` | `true` | include emissive LED facade, jog rings, and mixer meters |
| `-monitors` | `true` | include flanking booth monitor speakers |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `club` | DJ booth preset: club, vinyl, festival, lounge, portable, or cyber |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for meter bars, sleeves, and detail variation |

## kiln meshtypewriter

Generate procedural vintage mechanical and electric typewriter prop GLBs (classic, portable, noir, electric, brass, weathered).

```sh
kiln meshtypewriter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-carriage offset` |  | horizontal carriage slide offset (-1.0..1.0) |
| `-color color` |  | body finish color: black, mint, red, cream, brass, or weathered (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-paper` | `true` | include fed paper sheet curling out of the platen roller |
| `-preset preset` | `classic` | typewriter preset: classic, portable, noir, electric, brass, or weathered |
| `-ribbon` |  | include adjacent spare ink-ribbon tin |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |

## kiln meshmixingboard

Generate procedural studio, live FOH, broadcast, compact, DMX lighting, and vintage mixing console GLBs.

```sh
kiln meshmixingboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels strips` |  | number of channel strips (0 uses preset default, else 8..24) |
| `-finish finish` |  | surface finish: studio, black, vintage, broadcast, or cyber (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit VU meter bridge, glowing LED level ladders, and touchscreens |
| `-out .glb` |  | output .glb file path (required) |
| `-preset preset` | `studio` | console preset: studio, live, broadcast, compact, lighting, or vintage |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for fader, knob, and LED meter variation |
| `-stand` | `true` | include floor console pedestal legs or flight-case stand |

## kiln meshrecordplayer

Generate procedural vinyl turntable, stereo console, suitcase, DJ deck, audiophile rig, and record crate GLBs.

```sh
kiln meshrecordplayer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cover` | `true` | include hinged clear tinted acrylic dust cover (or suitcase speaker lid) |
| `-cover-open` |  | prop the hinged dust cover open at 45 degrees |
| `-finish finish` |  | body and cabinet finish: walnut, black, silver, teal, or red (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `hifi` | record player preset: hifi, console, suitcase, dj, audiophile, or crate |
| `-records int` | `8` | number of upright vinyl LP sleeves in console or crate (0..12) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for vinyl sleeve order, colors, and subtle variation |

## kiln meshsewingmachine

Generate procedural vintage Singer treadle, tabletop, modern electric, industrial Juki, tailor table, and serger sewing machine GLBs.

```sh
kiln meshsewingmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cloth` | `true` | include draped fabric swatch feeding under the presser foot |
| `-finish finish` |  | surface finish: blackgold, white, mint, industrial, or weathered (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `treadle` | sewing machine preset: treadle, vintage, modern, industrial, tailor, or serger |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cloth drape and prop variation |
| `-spools spools` | `2` | number of colorful thread spools or cones (1..6) |

## kiln meshtapereel

Generate procedural vintage reel-to-reel tape recorder, mainframe tape drive, wiretap Nagra, and mastering console GLBs.

```sh
kiln meshtapereel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing amber VU meters and transport status lamps |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `studio` | tape reel preset: studio, computer, wiretap, mastering, desktop, or scifi |
| `-reels finish` | `silver` | metallic reel finish: silver, gold, black, or red |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for reel angles, tape balance, and meter needles |
| `-stand` | `true` | include rolling studio trolley, cabinet pedestal, or field cradle |

## kiln meshspotlight

Generate procedural cinema spotlight, DMX moving-head, searchlight, worklight, follow-spot, and PAR-can rig GLBs.

```sh
kiln meshspotlight [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barndoors` | `true` | include 4 hinged barn-door light flaps |
| `-color color` |  | housing finish color: black, silver, yellow, olive, or chrome (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include bright emissive lens and subtle volumetric light cone stub |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `studio` | spotlight preset: studio, movinghead, searchlight, worklight, followspot, or parcan |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cable, shutter, and accent variation |
| `-tilt angle` | `15` | lamp pitch angle in degrees (-45..75) |

## kiln meshpotterywheel

Generate procedural pottery wheel and ceramicist workshop GLBs (studio, kickwheel, japanese, workshop, tabletop, ancient).

```sh
kiln meshpotterywheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `studio` | wheel frame material finish: studio, oak, cedar, stone, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `studio` | pottery wheel preset: studio, kickwheel, japanese, workshop, tabletop, or ancient |
| `-scale scale` | `1` | uniform model scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ceramic and prop variation |
| `-stool` | `true` | include potter's stool and water bucket accessories |
| `-vessel vessel` | `vase` | wet clay vessel on the wheelhead: vase, bowl, amphora, teapot, or none |

## kiln meshgrindstone

Generate procedural blacksmith grindstone and sharpening wheel GLBs (medieval, handcrank, seated, electric, dwarven, millstone).

```sh
kiln meshgrindstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: oak, weathered, iron, dwarven, or industrial (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `medieval` | grindstone preset: medieval, handcrank, seated, electric, dwarven, or millstone |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for surface wear and prop variation |
| `-treadle` | `true` | include foot-treadle pedal and crank linkage |
| `-trough` | `true` | include water-cooling wooden/iron trough or quenching basin |
| `-weapon` | `true` | include leaning sword, axe, or dagger awaiting sharpening |

## kiln meshloom

Generate procedural weaving loom GLBs (floor, tapestry, viking, industrial, tabletop, workshop).

```sh
kiln meshloom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include weaver's wooden bench and yarn basket |
| `-cloth-color color` | `crimson` | woven cloth color: crimson, indigo, emerald, ochre, or linen |
| `-finish finish` | `oak` | loom frame material finish: oak, walnut, weathered, or iron |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `floor` | loom preset: floor, tapestry, viking, industrial, tabletop, or workshop |
| `-scale scale` | `1` | uniform output scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle handcrafted variation |

## kiln meshmicstand

Generate procedural stage, studio, broadcast, overhead, and boxing microphone stand GLBs.

```sh
kiln meshmicstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cable` | `true` | include coiled XLR microphone cable at base |
| `-finish finish` | `chrome` | hardware finish: chrome, black, gold, brass, or retro |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-popfilter` |  | include gooseneck circular mesh pop filter |
| `-preset preset` | `vintage` | microphone stand preset: vintage, boom, studio, broadcast, overhead, or boxing |
| `-scale scale` | `1` | uniform scale factor (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cable and angle variation |

## kiln meshrover

Generate procedural planetary Mars/lunar exploration rover, pressurized buggy, and mining rover GLBs (science, buggy, mining).

```sh
kiln meshrover [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3` | overall rover chassis depth in meters (> 0) |
| `-height height` | `2.1` | overall rover height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for surface detail and ore variation |
| `-segments segments` | `18` | radial wheel and cylinder segments (8..48) |
| `-style style` | `science` | rover style: science, buggy, or mining |
| `-width width` | `2.2` | overall rover track width in meters (> 0) |

## kiln meshwarpcore

Generate procedural starship warp-core column, singularity, tokamak, quantum, industrial, and critical reactor GLBs.

```sh
kiln meshwarpcore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | plasma glow color: cyan, blue, amber, crimson, violet, or emerald (empty uses preset default) |
| `-finish finish` |  | armor hull finish: titanium, dark, white, copper, or industrial (empty uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable bright emissive plasma column, reaction chamber, and console screens |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `column` | warp core preset: column, singularity, tokamak, quantum, industrial, or critical |
| `-rings rings` | `6` | number of magnetic constrictor coil rings (4..10) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and conduit variation |

## kiln meshholotable

Generate procedural sci-fi bridge and war-room holographic projection table GLBs.

```sh
kiln meshholotable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `titanium` | console chassis finish: titanium, dark, white, military, or gold |
| `-holo-color color` | `cyan` | hologram emission color: cyan, amber, emerald, crimson, or violet |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing holographic projection and illuminated perimeter UI pads |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `planet` | holo-table preset: planet, tactical, fleet, city, relic, or off |
| `-rings` | `true` | include floating orbital or grid calibration rings |
| `-scale scale` | `1` | uniform scale factor (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for projection layout and cable variation |

## kiln meshteleporter

Generate procedural sci-fi teleporter pad, transporter chamber, ring-gate arch, Tesla platform, alien plinth, and booth GLBs.

```sh
kiln meshteleporter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | include bright glowing energy rings and beam or portal field |
| `-color color` | `cyan` | energy glow color: cyan, amber, violet, emerald, or crimson |
| `-finish finish` | `titanium` | hull surface finish: titanium, white, dark, brass, or obsidian (tesla defaults to brass, alien defaults to obsidian) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `pad` | teleporter preset: pad, chamber, arch, tesla, alien, or pod |
| `-pylons pylons` | `3` | number of outer emitter pylons (3..6) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cable routing, chevron offset, and crystal variation |

## kiln meshairlock

Generate procedural sci-fi bulkhead airlock, iris hatch, decon chamber, vault blast door, submarine hatch, and breached airlock GLBs.

```sh
kiln meshairlock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `titanium` | armor surface finish: titanium, white, industrial, olive, or rusted |
| `-hazard` | `true` | include yellow/black caution threshold stripes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-locked` |  | set red locked status LEDs instead of green open status LEDs |
| `-open fraction` |  | door leaf opening fraction (0.0..1.0) |
| `-out file` |  | output GLB file (required) |
| `-preset preset` | `bulkhead` | airlock preset: bulkhead, iris, chamber, vault, submarine, or breached |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, bolt, and breach variation |

## kiln meshshieldgen

Generate procedural sci-fi energy shield generator GLBs (dome, pylon, portable, relay).

```sh
kiln meshshieldgen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | energize emissive plasma core, emitter strips, and status beacons |
| `-armor-color color` | `#3d4650` | gunmetal armor chassis color in #RRGGBB hex |
| `-coil-color color` | `#c4783e` | copper induction coil color in #RRGGBB hex |
| `-coils coils` |  | emitter/accelerator coils count (0 uses style default; range 2..12) |
| `-core-color color` | `#24dcff` | emissive energy field core color in #RRGGBB hex |
| `-depth depth` |  | overall Z depth in meters (0 uses style default) |
| `-fins fins` |  | radiator or projector fins count (0 uses style default; range 3..8) |
| `-height height` |  | overall Y height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gimbal angle and conduit variation |
| `-style style` | `dome` | generator style: dome, pylon, portable, or relay |
| `-width width` |  | overall X width in meters (0 uses style default) |

## kiln meshmininglaser

Generate procedural sci-fi mining laser drill rig, tripod beam cutter, and orbital turret extractor GLBs.

```sh
kiln meshmininglaser [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam` |  | include active emissive mining laser beam core |
| `-beam-color color` | `orange` | emissive lens and beam color: orange, cyan, amber, or violet |
| `-depth depth` |  | overall assembly depth in meters (0 = style default) |
| `-elevation degrees` | `12` | emitter barrel elevation degrees (-25..65) |
| `-height height` |  | overall assembly height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, bolt, and fin variation |
| `-segments segments` | `16` | radial cylinder and lens tessellation segments (8..48) |
| `-style style` | `rig` | mining laser style: rig, tripod, or turret |
| `-width width` |  | overall assembly width in meters (0 = style default) |
| `-yaw degrees` |  | gimbal or turret azimuth degrees (-180..180) |

## kiln meshspacesuit

Generate procedural EVA spacesuit display stand, airlock suit locker, and heavy planetary exosuit GLBs (eva, locker, heavy).

```sh
kiln meshspacesuit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent accent` | `orange` | mission stripe accent palette: orange, blue, red, or gold |
| `-depth depth` | `1` | base or locker bay depth in meters (0.5..4.0) |
| `-height height` | `2.1` | overall rig height in meters (1.2..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hose routing and locker detail |
| `-segments segments` | `20` | radial subdivision segments (8..48) |
| `-style style` | `eva` | spacesuit style: eva, locker, or heavy |
| `-visor-open` |  | raise the gold EVA sun visor shield |
| `-width width` | `1.2` | base or locker bay width in meters (0.6..4.0) |

## kiln meshlander

Generate procedural planetary orbital descent lander GLBs (lunar, cargo, colony).

```sh
kiln meshlander [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.8` | overall lander footprint depth in meters (1.5..24.0) |
| `-height height` | `5.6` | overall lander height in meters (1.5..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-legs legs` |  | number of landing legs (0 for style default: lunar 4, cargo 4, colony 6; or 3..8) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull greebles, cargo layout, and antenna orientation |
| `-segments segments` | `20` | radial geometry segments (8..64) |
| `-style style` | `lunar` | lander style: lunar, cargo, or colony |
| `-width width` | `4.8` | overall lander footprint width in meters (1.5..24.0) |

## kiln meshcommandchair

Generate procedural sci-fi bridge captain's chair, admiral command dais throne, and armored tactical combat seat GLBs.

```sh
kiln meshcommandchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-console` | `true` | include armrest control consoles, tactical tablet, or joystick pods |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.5..4.0) |
| `-glow` | `true` | enable emissive console keys, displays, and status trim |
| `-height height` |  | target overall height in meters (0 uses style default; 0.6..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for control layout variation |
| `-style style` | `captain` | command chair style: captain, admiral, or tactical |
| `-swivel angle` |  | upper seat yaw angle in degrees (-180..180) |
| `-width width` |  | target overall width in meters (0 uses style default; 0.5..4.0) |

## kiln meshmedpod

Generate procedural sci-fi medical healing pod, nano-surgery bay, and field trauma med-bed GLBs.

```sh
kiln meshmedpod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy-open factor` | `0.25` | canopy dome or scanner arch opening factor in \[0, 1\] |
| `-depth depth` | `2.35` | overall pod depth / bed length in meters (1.2..5.0) |
| `-height height` | `1.85` | overall pod height in meters (0.9..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for robotic arm, hose, and monitor variation |
| `-segments segments` | `20` | radial subdivision segments (8..64) |
| `-style style` | `autopod` | medical pod style: autopod, surgery, or field |
| `-width width` | `1.35` | overall pod width in meters (0.6..4.0) |

## kiln meshturretgun

Generate procedural automated sentry turret, twin autocannon emplacement, and plasma defense turret GLBs.

```sh
kiln meshturretgun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.35` | overall footprint depth in meters (0.25..20) |
| `-height height` | `1.45` | overall turret height in meters (0.25..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pitch angle` | `5` | weapon elevation angle in degrees (-25..55) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical variation |
| `-style style` | `sentry` | turret style: sentry, autocannon, or plasma |
| `-width width` | `1.1` | overall footprint width in meters (0.25..20) |
| `-yaw angle` |  | turret head horizontal aim angle in degrees (-180..180) |

## kiln meshspacepod

Generate procedural sci-fi escape pod, orbital drop pod, and re-entry capsule GLBs (escape, droppod, capsule).

```sh
kiln meshspacepod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.4` | pod hull depth in meters (0.8..12.0) |
| `-hatch-open opening` |  | hatch or blast-door opening fraction (0..1) |
| `-height height` | `3.4` | pod overall height in meters (1.2..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull panel and tile variation |
| `-segments segments` | `24` | radial hull segments (8..64) |
| `-style style` | `escape` | space pod style: escape, droppod, or capsule |
| `-thrusters clusters` | `4` | number of retro-thruster pods or RCS clusters (0..8) |
| `-width width` | `2.4` | pod hull width in meters (0.8..12.0) |

## kiln meshcryotube

Generate procedural sci-fi cryosleep tube, colony hibernation rack, and laboratory specimen cryo-chamber GLBs.

```sh
kiln meshcryotube [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth along Z in metres (0 uses style default) |
| `-glow` | `true` | enable emissive ice-blue displays, status LEDs, and bioluminescent core glow |
| `-height metres` |  | optional overall height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open canopy lid, extend a cryo-drawer, or raise the specimen flange |
| `-seed seed` | `1` | deterministic PRNG seed for subtle valve and berth detail variation |
| `-style style` | `sleeper` | cryotube style: sleeper, rack, or specimen |
| `-tiers tiers` | `2` | stacked berth tiers for rack style (1..3) |
| `-width metres` |  | optional overall width along X in metres (0 uses style default) |

## kiln meshcockpit

Generate procedural sci-fi cockpit GLBs (fighter, mech, shuttle).

```sh
kiln meshcockpit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include armored canopy coaming, roll cage, or overhead switch panel |
| `-depth depth` |  | cockpit interior depth in meters (0 = style default, or 1.0..6.0) |
| `-height height` |  | cockpit interior height in meters (0 = style default, or 1.0..4.5) |
| `-hud palette` | `cyan` | HUD and screen emissive palette: cyan, green, or amber |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for switch and indicator variation |
| `-style style` | `fighter` | cockpit style: fighter, mech, or shuttle |
| `-width width` |  | cockpit interior width in meters (0 = style default, or 0.8..6.0) |

## kiln meshrailgun

Generate procedural sci-fi electromagnetic railgun GLBs (rifle, naval turret, tripod railcannon).

```sh
kiln meshrailgun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-charge intensity` | `1` | emissive cyan charge strip intensity (0..2.0) |
| `-coils coils` |  | number of electromagnetic accelerator coils along the rails (2..24; 0 uses style default) |
| `-depth length` |  | overall length along the barrel axis in meters (0 uses style default) |
| `-elevation angle` |  | barrel elevation pitch angle in degrees (-15..60; defaults to style angle when omitted) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for greeble and panel variation |
| `-style style` | `rifle` | railgun style: rifle, naval, or tripod |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln meshhangardoor

Generate procedural starship armored hangar blast gate, sliding iris bay door, and forcefield launch bay gate GLBs.

```sh
kiln meshhangardoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include warning beacons, alignment lights, and deck guidance strips |
| `-depth depth` | `2.2` | bulkhead frame depth in meters (0.6..10.0) |
| `-height height` | `8` | overall portal frame height in meters (2.5..36.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door opening fraction in \[0, 1\] (0 = sealed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for panel and hardware variation |
| `-style style` | `blast` | hangar door style: blast, iris, or forcefield |
| `-width width` | `12` | overall portal frame width in meters (3.0..48.0) |

## kiln meshdropcrate

Generate procedural orbital supply drop crates, tactical airdrop pallets, and medical relief drop containers as GLBs (orbital, airdrop, medical).

```sh
kiln meshdropcrate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` | `true` | include locator beacon strobe, smoke flare, or signal mast |
| `-depth depth` | `1` | crate body depth along Z in meters (> 0) |
| `-harness` | `true` | include parachute harness, D-rings, or retro-thruster ring |
| `-height height` | `1.1` | crate body height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid-open factor` |  | hatch or lid opening factor in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, bolt, and trim variation |
| `-style style` | `orbital` | drop crate style: orbital, airdrop, or medical |
| `-width width` | `1.2` | crate body width along X in meters (> 0) |

## kiln meshbiolab

Generate procedural sci-fi xenobiology lab workstation, specimen containment chamber, and DNA sequencer GLBs (bench, chamber, sequencer).

```sh
kiln meshbiolab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall station depth in meters (0 uses style default) |
| `-glass` | `true` | include transparent containment glass or glovebox hood |
| `-height height` |  | overall station height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-monitors` | `true` | include angled analysis monitors or telemetry screen |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for specimen and detail variation |
| `-style style` | `bench` | biolab station style: bench, chamber, or sequencer |
| `-vials vials` | `6` | number of specimen vials or reagent canisters (0..12) |
| `-width width` |  | overall station width in meters (0 uses style default) |

## kiln meshhydroponics

Generate procedural sci-fi hydroponics grow pod, aeroponic tower, and Mars bio-dome planter GLBs (rack, tower, pod).

```sh
kiln meshhydroponics [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bay depth in meters (0 uses style default) |
| `-glass` | `true` | include translucent glass enclosure or mist chamber panels |
| `-height height` |  | overall bay height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive grow LED bars, halos, and climate display |
| `-o file` |  | output GLB file (required) |
| `-plants` | `true` | include procedural leafy crop clusters and sprouts |
| `-seed seed` | `1` | deterministic PRNG seed for foliage and detail variation |
| `-style style` | `rack` | hydroponics style: rack, tower, or pod |
| `-tiers tiers` |  | number of vertical grow tiers (1..6, 0 uses style default) |
| `-width width` |  | overall bay width in meters (0 uses style default) |

## kiln meshcommtower

Generate procedural sci-fi planetary relay comm tower, military tactical uplink mast, and deep-space subspace array GLBs (relay, tactical, subspace).

```sh
kiln meshcommtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | base footprint depth in meters (0 uses style default) |
| `-dishes int` |  | number of primary dishes, phased panels, or gyroscopic emitter rings (0 uses style default, 1..6) |
| `-height height` |  | total tower height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna azimuth and detail variation |
| `-style style` | `relay` | comm tower style: relay, tactical, or subspace |
| `-width width` |  | base footprint width in meters (0 uses style default) |

## kiln meshreactorroom

Generate procedural sci-fi reactor room GLBs (fusion, tokamak, fission).

```sh
kiln meshreactorroom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-catwalks` | `true` | include elevated grated catwalks, guardrails, and monitoring console |
| `-depth depth` | `12` | chamber interior depth in meters (6.0..40.0) |
| `-height height` | `8` | chamber interior height in meters (4.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rings count` | `6` | containment rings, toroidal coils, or fuel-rod rows count (3..16) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and console variation |
| `-style style` | `fusion` | reactor room style: fusion, tokamak, or fission |
| `-width width` | `12` | chamber interior width in meters (6.0..40.0) |

## kiln meshsolarpod

Generate procedural sci-fi solar power pod, orbital photovoltaic wing, and sun-tracker array GLBs.

```sh
kiln meshsolarpod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deploy ratio` | `1` | wing deployment ratio in \[0, 1\] (0=stowed, 1=deployed) |
| `-depth depth` | `2.2` | overall footprint depth in meters (> 0) |
| `-height height` | `2.8` | overall deployed height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-panels panels` | `4` | photovoltaic panels per wing or petals for tracker (2..8; style default when omitted) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and status variation |
| `-style style` | `outpost` | solar pod style: outpost, orbital, or tracker |
| `-tilt tilt` | `28` | solar array elevation tilt angle in degrees (-60..60) |
| `-width width` | `3.6` | overall deployed width in meters (> 0) |

## kiln meshpowercore

Generate procedural sci-fi fusion power core column, starship capacitor bank, and portable field generator GLBs.

```sh
kiln meshpowercore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells cells` |  | number of energy cells or magnetic pinch rings (0 uses style default, else 2..12) |
| `-core-color color` | `cyan` | emissive plasma color: cyan, amber, or green |
| `-depth depth` |  | overall unit depth in meters (0 uses style default) |
| `-height height` |  | overall unit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `column` | power core style: column, capacitor, or portable |
| `-width width` |  | overall unit width in meters (0 uses style default) |

## kiln meshioncannon

Generate procedural planetary defense ion cannon dome, orbital heavy particle battery, and siege plasma cannon GLBs.

```sh
kiln meshioncannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-azimuth angle` |  | turret yaw rotation angle in degrees (-360..360) |
| `-coils coils` | `5` | number of accelerator energy coils along barrel (2..12) |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default) |
| `-elevation angle` | `42` | barrel elevation pitch angle in degrees (0..85; defaults to style angle when omitted) |
| `-height height` |  | overall installation height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detailing |
| `-style style` | `planetary` | ion cannon style: planetary, orbital, or siege |
| `-width width` |  | overall footprint width in meters (0 uses style default) |

## kiln meshhologram

Generate procedural sci-fi hologram projector pedestal, cyberpunk holo-kiosk, and tactical star-map emitter GLBs.

```sh
kiln meshhologram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | emit active holographic projection geometry and light cone |
| `-color color` | `cyan` | holographic emitter color theme: cyan, magenta, amber, emerald, or crimson |
| `-depth depth` | `1.8` | overall footprint depth in meters (> 0) |
| `-height height` | `2.6` | overall projector and projection height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rings rings` | `3` | number of orbital or holographic rings (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for orbital, shutter, and panel variation |
| `-segments segments` | `24` | radial curve segments (12..64) |
| `-style style` | `pedestal` | hologram projector style: pedestal, kiosk, or starmap |
| `-width width` | `1.8` | overall footprint width in meters (> 0) |

## kiln meshforcefield

Generate procedural sci-fi energy barrier gate, tactical deployable cover, and security laser grid doorway GLBs (gate, cover, lasergrid).

```sh
kiln meshforcefield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | generate glowing energy barrier field or security laser beams |
| `-depth depth` |  | base or frame depth in meters (0 uses style default) |
| `-energy-color #RRGGBB` |  | optional energy field or laser #RRGGBB hex color override |
| `-frame-color #RRGGBB` |  | optional armor frame #RRGGBB hex color override |
| `-height height` |  | overall barrier height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel and emitter micro-detail |
| `-style style` | `gate` | forcefield style: gate, cover, or lasergrid |
| `-width width` |  | overall barrier width in meters (0 uses style default) |

## kiln meshlasercannon

Generate procedural sci-fi quad turbolaser battery, orbital anti-ship beam turret, and heavy tripod laser cannon GLBs.

```sh
kiln meshlasercannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0.40..30; 0 uses style default) |
| `-glow` | `true` | illuminate emissive focusing lenses, muzzle cores, and power indicators |
| `-height height` |  | overall height in meters (0.40..20; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lens-color color` |  | emissive lens color: red, green, or cyan (default: style preset) |
| `-o file` |  | output GLB file (required) |
| `-pitch degrees` | `12` | barrel elevation degrees (-20..75) |
| `-seed seed` | `1` | deterministic PRNG seed for hull greeble and detail variation |
| `-style style` | `quad` | laser cannon style: quad, orbital, or tripod |
| `-width width` |  | overall width in meters (0.40..25; 0 uses style default) |
| `-yaw degrees` |  | turret azimuth degrees (-180..180) |

## kiln meshplasmacell

Generate procedural sci-fi plasma energy cell, fusion battery pack, and industrial plasma fuel drum GLBs (canister, battery, drum).

```sh
kiln meshplasmacell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-charge charge` | `0.85` | energy charge level in \[0, 1\] for plasma fill and indicator bars |
| `-depth depth` |  | overall depth in meters (0 uses style default; > 0 overrides) |
| `-height height` |  | overall height in meters (0 uses style default; > 0 overrides) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plasma color` | `cyan` | emissive plasma core color: cyan, green, magenta, amber, or blue |
| `-ribs count` | `4` | protective armor rib, cooling fin, or strut count (2..12) |
| `-seed seed` | `1` | deterministic PRNG seed for plasma filament, valve, and bolt variation |
| `-segments segments` | `24` | radial subdivision segments (8..64) |
| `-style style` | `canister` | cell style: canister, battery, or drum |
| `-width width` |  | overall width in meters (0 uses style default; > 0 overrides) |

## kiln meshdatadisk

Generate procedural sci-fi optical data disk, cyberpunk datapad, and encrypted holocron storage GLBs.

```sh
kiln meshdatadisk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth in meters (0 uses style default) |
| `-dock` | `true` | include reader dock, charging cradle, or pedestal dock |
| `-glow color` | `cyan` | emissive data color: cyan, amber, violet, emerald, or crimson |
| `-height meters` |  | target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for circuit, LED, and sector variation |
| `-style style` | `disk` | data storage style: disk, datapad, or holocron |
| `-width meters` |  | target width in meters (0 uses style default) |

## kiln meshdronepad

Generate procedural autonomous drone landing pad, clamshell nest hangar, and cargo drone helipad GLBs (charging, nest, cargo).

```sh
kiln meshdronepad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | pad footprint depth along Z in meters (> 0; defaults per style when unset) |
| `-height height` | `0.32` | base deck or housing height along Y in meters (> 0; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | enable emissive approach guide LEDs and status beacons |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.35` | clamshell roof door open fraction for nest style (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for sensor heading and detail variation |
| `-style style` | `charging` | drone pad style: charging, nest, or cargo |
| `-width width` | `3.2` | pad footprint width along X in meters (> 0; defaults per style when unset) |

## kiln meshstarfighter

Generate procedural sci-fi space interceptor, twin-engine heavy bomber, and stealth delta-wing recon starfighter GLBs.

```sh
kiln meshstarfighter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | fuselage depth along Z in meters (0 uses style default) |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-livery livery` | `vanguard` | squadron paint livery: vanguard, obsidian, cobalt, or desert |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull greeble and detail variation |
| `-skids` |  | extend retractable landing skids underneath the hull |
| `-style style` | `interceptor` | starfighter style: interceptor, bomber, or recon |
| `-width width` |  | wingspan width along X in meters (0 uses style default) |

## kiln meshhovercar

Generate procedural cyberpunk spinner, sleek sci-fi hover sedan, and utility hover truck GLBs.

```sh
kiln meshhovercar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` |  | overall vehicle length in meters (0 = style default; otherwise in \[2.5, 12.0\]) |
| `-height height` |  | overall vehicle height in meters (0 = style default; otherwise in \[0.8, 4.5\]) |
| `-hover clearance` |  | underside hover clearance in meters in \[0.0, 2.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and cargo variation |
| `-style style` | `spinner` | hovercar style: spinner, sedan, or truck |
| `-width width` |  | overall vehicle width in meters (0 = style default; otherwise in \[1.2, 6.0\]) |

## kiln meshdropship

Generate procedural sci-fi troop transport, VTOL gunship, and heavy cargo lifter dropship GLBs.

```sh
kiln meshdropship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall fuselage length depth in meters (0 = style default; otherwise in \[5.0, 80.0\]) |
| `-glow` | `true` | illuminate thruster nozzles, nav strobes, and floodlights |
| `-height height` |  | overall hull height in meters (0 = style default; otherwise in \[2.0, 30.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ramp-open` |  | lower rear boarding ramp or deploy underbelly cargo clamps |
| `-seed seed` | `1` | deterministic PRNG seed for hull panels, antennas, and greebles |
| `-style style` | `troop` | dropship style: troop, gunship, or cargo |
| `-vtol-angle angle` |  | VTOL thruster pod pitch angle in degrees in \[-90, 90\] |
| `-width width` |  | overall wingspan width in meters (0 = style default; otherwise in \[4.0, 60.0\]) |

## kiln meshcyberbike

Generate procedural cyberpunk neon street superbike, hubless lightcycle, and armored nomad hoverbike GLBs.

```sh
kiln meshcyberbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` |  | overall vehicle length in meters (0 uses style default; else in \[1.2, 6.0\]) |
| `-height height` |  | overall vehicle height in meters (0 uses style default; else in \[0.6, 3.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kickstand` | `true` | include side kickstand (street/lightcycle) or landing skids (hover) |
| `-lit` | `true` | illuminate neon rim rings, chassis light strips, headlights, and thrusters |
| `-neon theme` |  | neon accent theme: cyan, magenta, red, amber, or lime (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel bolts, vents, and trim variation |
| `-style style` | `street` | cyberbike style: street, lightcycle, or hover |
| `-width width` |  | overall vehicle width in meters (0 uses style default; else in \[0.4, 3.0\]) |

## kiln meshvrmachine

Generate procedural cyberpunk neural-dive VR pod chair, omnidirectional VR treadmill rig, and 6-DOF arcade motion simulator cockpit GLBs.

```sh
kiln meshvrmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cable routing and surface detail variation |
| `-style style` | `chair` | VR rig style: chair, treadmill, or simulator |
| `-theme theme` | `obsidian` | cyberpunk color theme: obsidian, ivory, or arcade |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln meshcyberdesk

Generate procedural cyberpunk hacker desk, security surveillance console, and netrunner holo-workstation GLBs.

```sh
kiln meshcyberdesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent color` |  | primary emissive accent color in #RRGGBB hex (empty uses style default) |
| `-cables` | `true` | include braided power/data cables and conduit bundles |
| `-depth depth` | `0.85` | overall desk depth in meters (0.5..2.0) |
| `-glow` | `true` | include RGB underglow strips and emissive accents |
| `-height height` | `0.76` | desktop surface height in meters (0.60..1.20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-monitors monitors` |  | number of display monitors or holo-panes (0 uses style default, max 8) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for screen tilt, cable routing, and prop variation |
| `-style style` | `hacker` | workstation style: hacker, security, or netrunner |
| `-width width` | `1.8` | overall desk width in meters (1.0..4.0) |

## kiln meshneonpanel

Generate procedural cyberpunk vertical kanji-style neon signboards, rooftop neon arrow marquees, and alleyway tube-neon light wall GLBs.

```sh
kiln meshneonpanel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | panel housing depth in meters (0 uses style default: 0.34 vertical, 0.42 marquee, 0.48 wall) |
| `-height height` |  | panel height in meters (0 uses style default: 3.40 vertical, 1.35 marquee, 2.80 wall) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for glyph layout, tube accents, and cabling variation |
| `-style style` | `vertical` | neon panel style: vertical, marquee, or wall |
| `-width width` |  | panel width in meters (0 uses style default: 0.90 vertical, 3.20 marquee, 4.40 wall) |

## kiln mesharcadecab

Generate procedural arcade cabinet GLBs (upright, candy, racer).

```sh
kiln mesharcadecab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cabinet depth along Z in meters (0 uses style default, else 0.40..2.80) |
| `-height height` |  | overall cabinet height along Y in meters (0 uses style default, else 0.80..2.60) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-players count` | `2` | player station count (1 or 2; single- or twin-seat for racer) |
| `-seed seed` | `1` | deterministic PRNG seed for accent hues and screen/button variation |
| `-stool` | `true` | include matching cushioned arcade stool(s) for candy cabinets |
| `-style style` | `upright` | arcade cabinet style: upright, candy, or racer |
| `-width width` |  | cabinet width along X in meters (0 uses style default, else 0.40..2.60) |

## kiln meshexosuit

Generate procedural sci-fi exosuit and power-armor rig GLBs (loader, combat, frame).

```sh
kiln meshexosuit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical pose variation |
| `-segments segments` | `16` | radial segments for tubes, pistons, and actuators (8..32) |
| `-style style` | `loader` | exosuit style: loader, combat, or frame |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln meshgravitywell

Generate procedural sci-fi artificial gravity generator core, anti-grav lift pad, and singularity containment well GLBs (core, lift, singularity).

```sh
kiln meshgravitywell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | include emissive graviton rings, lift beam column, and containment energy halo |
| `-depth depth` |  | overall Z-axis depth in meters (0 uses style default) |
| `-field-color color` |  | emissive graviton color: violet, cyan, amber, or #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall Y-axis height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pylons pylons` | `4` | number of radial stabilizer pylons, guardrail posts, or warning bollards (3..8) |
| `-rings rings` | `3` | number of gimbal, chevron field, or orbital rings (2..6) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `core` | gravity well style: core, lift, or singularity |
| `-width width` |  | overall X-axis width in meters (0 uses style default) |

## kiln meshplasmagun

Generate procedural sci-fi infantry plasma rifle, alien plasma pistol, and heavy squad plasma cannon GLBs.

```sh
kiln meshplasmagun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-energy color` |  | plasma energy color: cyan, green, or magenta (empty uses style default) |
| `-finish finish` |  | hull surface finish: slate, white, stealth, or alien (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-optic` |  | include top reflex optic or targeting pod (default true for rifle, false otherwise) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for variation |
| `-style style` | `rifle` | weapon style: rifle, pistol, or cannon |

## kiln meshsubmarinedock

Generate procedural submarine pen drydock, deep-sea submersible moonpool, and harbor U-boat berth GLBs (pen, moonpool, berth).

```sh
kiln meshsubmarinedock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crane` | `true` | include overhead bridge crane, A-frame launch davits, or dockside jib crane |
| `-depth depth` |  | overall dock bay depth in meters (0 uses style default) |
| `-height height` |  | dock wall or gantry height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include emissive dock floodlights, moonpool glow, and navigation beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crane carriage and deck prop placement |
| `-style style` | `pen` | submarine dock style: pen, moonpool, or berth |
| `-width width` |  | overall dock bay width in meters (0 uses style default) |

## kiln meshmechhead

Generate procedural giant mecha armored head, sensor pod turret, and cybernetic titan helm GLBs.

```sh
kiln meshmechhead [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall head depth in meters (0 uses style default) |
| `-height height` |  | overall head height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `20` | curved surface segments (8..48) |
| `-style style` | `gundam` | mecha head style: gundam, cyclops, or titan |
| `-width width` |  | overall head width in meters (0 uses style default) |

## kiln meshmechleg

Generate procedural giant mech leg assembly GLBs (chicken, heavy, spider).

```sh
kiln meshmechleg [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armor` | `true` | include outer chamfered armor plates, kneecap shields, and thigh shrouds |
| `-depth meters` |  | optional target depth along Z in meters (0 uses style default) |
| `-finish finish` |  | armor paint finish: olive, gunmetal, desert, arctic, or industrial (empty uses style default) |
| `-height meters` |  | optional target height along Y in meters (0 uses style default) |
| `-hydraulics` | `true` | include hydraulic shock pistons and rubber cable conduits |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical bolt phase and conduit variation |
| `-segments segments` | `16` | radial segments for cylindrical drums, pistons, and cables (8..32) |
| `-side side` | `right` | leg side: right or left (mirrors geometry across X) |
| `-style style` | `chicken` | mech leg style: chicken (reverse-joint), heavy (assault walker), or spider (quadruped strut) |
| `-width meters` |  | optional target width along X in meters (0 uses style default) |

## kiln meshdragonstatue

Generate procedural fantasy dragon statue, imperial bronze dragon pillar, and heraldic dragon bust GLBs (guardian, imperial, bust).

```sh
kiln meshdragonstatue [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | target Z depth in metres (0 preserves style proportion) |
| `-glow` | `true` | include emissive ruby/jade eyes and glowing pearl orb |
| `-height metres` | `3.2` | total monument height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plinth` | `true` | include carved pedestal plinth or heraldic shield base |
| `-seed seed` | `1` | deterministic PRNG seed for horn curl, tail coil, and wing pitch variation |
| `-style style` | `guardian` | monument style: guardian, imperial, or bust |
| `-width metres` |  | target X width in metres (0 preserves style proportion) |

## kiln meshportalgate

Generate procedural fantasy portal gate GLBs (arcane, demonic, waygate).

```sh
kiln meshportalgate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | include swirling translucent emissive portal vortex membrane |
| `-chevrons int` | `7` | number of glowing rune keystones or crystals around the arch (3..12) |
| `-depth depth` | `3.2` | overall dais depth in meters (> 0) |
| `-height height` | `6.4` | overall gate height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, shards, and crystal variation |
| `-steps` | `true` | include stepped dais or plinth base |
| `-style style` | `arcane` | portal gate style: arcane, demonic, or waygate |
| `-width width` | `5.6` | overall gate width in meters (> 0) |

## kiln meshmagicmirror

Generate procedural fantasy magic mirror GLBs (gilded, gothic, tabletop).

```sh
kiln meshmagicmirror [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.48` | overall mirror depth in meters (> 0; auto-adjusted per style when unset) |
| `-glow` | `true` | include emissive arcane scrying shimmer, cabochon gems, runes, or candle flames |
| `-height height` | `2.35` | overall mirror height in meters (> 0; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for arcane ripple, filigree, and tilt variation |
| `-style style` | `gilded` | magic mirror style: gilded, gothic, or tabletop |
| `-width width` | `1.1` | overall mirror width in meters (> 0; auto-adjusted per style when unset) |

## kiln meshwarbanner

Generate procedural medieval heraldic war standard, tribal trophy totem banner, and samurai sashimono battle flag GLBs.

```sh
kiln meshwarbanner [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.55` | base stand depth in meters (0.25..2.0) |
| `-height height` | `3` | total standard height in meters (1.5..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cloth ripples, battle wear, and trophy variation |
| `-style style` | `heraldic` | war banner style: heraldic, tribal, or samurai |
| `-width width` | `1.1` | overall banner or crossbar width in meters (0.4..3.0) |
| `-wind intensity` | `0.45` | cloth billow and wave intensity (0.0..1.0) |

## kiln meshbatteringram

Generate procedural medieval siege battering ram GLBs (covered, open, or war).

```sh
kiln meshbatteringram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `5.6` | overall ram depth in meters \[2.0, 24.0\] |
| `-height height` | `3.2` | overall canopy or frame height in meters \[1.2, 14.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for timber wear, bolts, and ember variation |
| `-style style` | `covered` | battering ram style: covered, open, or war |
| `-swing degrees` |  | ram beam swing degrees \[-25, 25\] (negative pullback, positive strike) |
| `-width width` | `2.4` | overall carriage width in meters \[1.0, 12.0\] |

## kiln meshalchemystand

Generate procedural RPG fantasy alchemy workbench, glass alembic distillation rack, and apothecary potion shelf GLBs.

```sh
kiln meshalchemystand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.8` | stand depth in meters (0.4..2.0) |
| `-height height` | `0.9` | worktop or counter height in meters (0.5..2.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flask placement, liquid levels, and prop variation |
| `-style style` | `workbench` | alchemy stand style: workbench, distiller, or apothecary |
| `-width width` | `1.6` | stand width in meters (0.6..4.0) |

## kiln meshsiegetower

Generate procedural medieval siege tower GLBs (belfry, ironclad, helepolis).

```sh
kiln meshsiegetower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banners` | `true` | include flanking war banners on the parapet |
| `-depth depth` | `5.4` | base chassis depth in meters \[2.8, 16.0\] |
| `-drawbridge degrees` | `32` | front drawbridge drop degrees \[0, 95\] (0=raised, 90=horizontal) |
| `-floors floors` | `3` | number of interior assault floors \[2, 6\] |
| `-height height` | `11.5` | overall tower height in meters \[5.0, 28.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rawhide` | `true` | include wet rawhide fire-shield or defensive side plating |
| `-seed seed` | `1` | deterministic PRNG seed for plank, rivet, and banner variation |
| `-style style` | `belfry` | siege tower style: belfry, ironclad, or helepolis |
| `-wheels side` | `2` | wheels per side: 2 or 3 (4 or 6 wheels total) |
| `-width width` | `4.8` | base chassis width in meters \[2.4, 14.0\] |

## kiln meshskullthrone

Generate procedural dark-fantasy skull and boss-room throne GLBs (bone, warlord, lich).

```sh
kiln meshskullthrone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-braziers` | `true` | include flanking soul-fire braziers or frost-flame sconces |
| `-dais` | `true` | include stepped stone/obsidian dais base underneath the throne |
| `-depth metres` | `2.4` | overall throne depth in metres (0.8..12.0) |
| `-glow` | `true` | enable emissive glow on flames, runes and skull eyes |
| `-height metres` | `3.4` | overall throne height in metres (1.2..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for skull, blade and crystal variation |
| `-style style` | `bone` | throne style: bone, warlord, or lich |
| `-width metres` | `2.6` | overall throne width in metres (0.8..12.0) |

## kiln meshrunealtar

Generate procedural RPG rune altar GLBs (enchanting, druidic, obsidian).

```sh
kiln meshrunealtar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | altar footprint depth in meters (0 uses style default) |
| `-glow intensity` | `1` | emissive rune and crystal intensity multiplier (>= 0) |
| `-height height` |  | overall altar height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillars int` |  | number of surrounding pillars, monoliths, or braziers (2..8; 0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `enchanting` | altar style: enchanting, druidic, or obsidian |
| `-width width` |  | altar footprint width in meters (0 uses style default) |

## kiln meshcrystallamp

Generate procedural fantasy crystal lamp GLBs (elven streetlamp, dwarven sconce pillar, wizard's desk lantern).

```sh
kiln meshcrystallamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth in metres (0 uses style default) |
| `-height metres` |  | optional overall height in metres (0 uses style default: 3.4m elven, 1.55m dwarven, 0.48m lantern) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the crystal core with emissive glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crystal facet and ornament variation |
| `-style style` | `elven` | crystal lamp style: elven, dwarven, or lantern |
| `-width metres` |  | optional overall width in metres (0 uses style default) |

## kiln meshgolempedestal

Generate procedural fantasy golem pedestal, clockwork automaton cradle, and arcane construct dais GLBs (stone, clockwork, arcane).

```sh
kiln meshgolempedestal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awakened` | `true` | enable glowing rune/power core emission and active construct posture |
| `-depth depth` | `3.2` | overall pedestal depth in meters (> 0) |
| `-height height` | `3.8` | overall construct and pedestal height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillars pillars` | `4` | flanking ward-stone pillars, restraint arms, or obelisk anchor pillars (0..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weathered stone, gear, and rune variation |
| `-style style` | `stone` | pedestal style: stone, clockwork, or arcane |
| `-tiers tiers` | `3` | stepped plinth or concentric ring tiers count (1..6) |
| `-width width` | `3.2` | overall pedestal width in meters (> 0) |

## kiln meshportalring

Generate procedural sci-fi jumpgate, steampunk astrolabe, and floating crystal ring portal GLBs.

```sh
kiln meshportalring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aperture` | `true` | include translucent glowing warp or energy aperture membrane |
| `-depth depth` | `2.4` | portal base and ring depth in meters (> 0, \<= 200) |
| `-height height` | `6.4` | overall portal height in meters (> 0, \<= 200) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `48` | radial ring segments (16..96) |
| `-style style` | `jumpgate` | portal ring style: jumpgate, astrolabe, or crystal |
| `-width width` | `6` | overall portal span width in meters (> 0, \<= 200) |

## kiln meshmanaforge

Generate procedural fantasy mana forge GLBs (arcane, dwarven, crystal).

```sh
kiln meshmanaforge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | overall forge depth along Z in meters (0.8..12.0) |
| `-height height` | `3` | overall forge height along Y in meters (1.0..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crystal facets, rune accents, and prop variation |
| `-style style` | `arcane` | forge style: arcane, dwarven, or crystal |
| `-width width` | `2.6` | overall forge width along X in meters (0.8..12.0) |

## kiln meshspellcircle

Generate procedural fantasy arcane ritual summoning circle, celestial runic floor seal, and candle sigil GLBs (arcane, summoning, celestial).

```sh
kiln meshspellcircle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3` | overall circle depth in metres (> 0) |
| `-glow` | `true` | enable emissive glow on runes, crystals, flames, and core sigils |
| `-height metres` | `0.85` | overall height of raised ritual props in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-props` | `true` | include perimeter ritual props (crystal pedestals, candle clusters, or obelisk markers) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, crystal, and candle variation |
| `-style style` | `arcane` | spell circle style: arcane, summoning, or celestial |
| `-width metres` | `3` | overall circle width in metres (> 0) |

## kiln meshwizarddesk

Generate procedural fantasy archmage study writing desk, astrologer's scroll table, and dark enchanter's lectern desk GLBs.

```sh
kiln meshwizarddesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall desk depth in meters (0 = style default) |
| `-glow` | `true` | enable emissive crystal orb, rune inlay, soul-gem, and candlelight glow |
| `-height height` |  | desktop working height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include tabletop arcane props (tomes, scrolls, orb, instruments, candles) |
| `-seed seed` | `1` | deterministic PRNG seed for prop jitter, book stacks, and scroll angles |
| `-style style` | `archmage` | desk style: archmage, astrologer, or enchanter |
| `-width width` |  | overall desk width in meters (0 = style default) |

## kiln meshtavernbar

Generate procedural RPG tavern bar counter GLBs (medieval innkeeper counter, Western saloon bar, and pirate dockside rum bar).

```sh
kiln meshtavernbar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backbar` | `true` | include back bottle shelf, mirrored cabinet, or canopy rack |
| `-depth depth` | `0.75` | counter depth along Z in meters (0.45..1.5) |
| `-height height` | `1.08` | counter height along Y in meters (0.8..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-l-shape` |  | add an L-shaped side return wing to the bar counter |
| `-lanterns` | `true` | include hanging or mounted lanterns with warm emissive glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle, tankard, and prop placement |
| `-stools int` | `3` | number of front barstools (0..8) |
| `-style style` | `medieval` | tavern bar style: medieval, saloon, or pirate |
| `-width width` | `3.2` | counter width along X in meters (1.6..8.0) |

## kiln meshmimicchest

Generate procedural RPG mimic monster treasure chest GLBs (classic, ironbound, eldritch).

```sh
kiln meshmimicchest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.72` | overall chest depth in meters (0.2..20) |
| `-height height` | `0.78` | overall closed chest height in meters (0.2..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mouth ratio` | `0.68` | jaw openness ratio (0..1; 0 closed disguise, 1 wide lunging maw) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fangs, coins, eyes, and tentacles |
| `-style style` | `classic` | mimic chest style: classic, ironbound, or eldritch |
| `-width width` | `1.1` | overall chest width in meters (0.2..20) |

## kiln meshpendulumtrap

Generate procedural dungeon swinging pendulum trap GLBs (axe, scythe, flail).

```sh
kiln meshpendulumtrap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | overall trap corridor depth in meters (> 0) |
| `-height height` | `4.4` | overall trap structure height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and detail variation |
| `-style style` | `axe` | pendulum trap style: axe, scythe, or flail |
| `-swing degrees` | `22` | pendulum swing pose degrees (-75..75) |
| `-width width` | `3.6` | overall corridor archway span width in meters (> 0) |

## kiln meshportcullis

Generate procedural castle, dungeon, and fortress iron portcullis gatehouse GLBs.

```sh
kiln meshportcullis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.3` | stone wall depth in meters (0.5..6) |
| `-height height` | `4.4` | overall archway height in meters (2.2..16) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.25` | portcullis grate lift factor in \[0, 1\] (0 = sealed, 1 = raised) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and iron variation |
| `-style style` | `castle` | portcullis style: castle, dungeon, or fortress |
| `-width width` | `3.6` | overall archway width in meters (1.5..16) |

## kiln meshdrawbridge

Generate a procedural medieval castle, counterweight bascule, or dungeon chain-lift drawbridge GLB.

```sh
kiln meshdrawbridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | bridge lift angle in degrees in \[0, 90\] (0 = lowered, 90 = closed) |
| `-depth metres` | `5` | drawbridge deck span length in metres (> 0) |
| `-height metres` | `6.5` | gatehouse or frame height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `-1` | optional normalized opening factor in \[0, 1\] (1 = lowered, 0 = closed; overrides -angle) |
| `-seed seed` | `1` | deterministic PRNG seed for stone and timber variation |
| `-style style` | `castle` | drawbridge style: castle, bascule, or dungeon |
| `-width metres` | `6` | overall gatehouse/bridgehead width in metres (> 0) |

## kiln mesharmorstand

Generate procedural medieval knight plate, samurai yoroi, and viking armor display stand GLBs.

```sh
kiln mesharmorstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crest` | `true` | include helmet plume, crescent maedate, or brow crest ornament |
| `-depth metres` | `0.62` | overall stand depth in metres (0.25..4.0) |
| `-height metres` | `1.85` | overall stand height in metres (0.60..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle trim and strap variation |
| `-style style` | `knight` | armor stand style: knight, samurai, or viking |
| `-weapon` | `true` | include mounted display weapon (longsword, katana, or bearded axe) |
| `-width metres` | `0.78` | overall stand width in metres (0.25..4.0) |

## kiln meshspikewall

Generate procedural dungeon spike floor trap, crushing spiked corridor wall, and medieval cheval-de-frise barricade GLBs.

```sh
kiln meshspikewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` |  | spike grid columns or stakes per tier (0 uses style default) |
| `-depth depth` |  | overall depth along Z in meters (0 uses style default) |
| `-extend factor` | `1` | spike extension or deployment factor in \[0, 1\] |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rows rows` |  | spike grid rows or stake tiers (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, spike, and ballast variation |
| `-style style` | `floor` | spike trap or barrier style: floor, crusher, or barricade |
| `-width width` |  | overall width along X in meters (0 uses style default) |

## kiln meshbeerbarrel

Generate procedural tavern ale keg, stacked wine cask cellar rack, and pirate rum barrel cluster GLBs (keg, rack, cluster).

```sh
kiln meshbeerbarrel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth along Z in meters (0 = style default; 0.3..6.0) |
| `-height height` |  | overall height along Y in meters (0 = style default; 0.3..6.0) |
| `-hoops hoops` | `4` | forged iron hoops per barrel (2..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include tavern and dockside accent props (bucket, mug, chocks, rope, crate, bottle, lantern) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop placement variation |
| `-segments segments` | `24` | radial segments for barrel staves and hoops (12..48) |
| `-style style` | `keg` | barrel composition style: keg, rack, or cluster |
| `-width width` |  | overall width along X in meters (0 = style default; 0.3..6.0) |

## kiln meshdungeoncell

Generate procedural medieval stone dungeon cell, hanging iron gibbet cage, and sci-fi detention cell GLBs.

```sh
kiln meshdungeoncell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3` | cell depth in meters (> 0) |
| `-height height` | `3` | cell height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` |  | door open fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for stone and prop variation |
| `-style style` | `medieval` | cell style: medieval, cage, or scifi |
| `-width width` | `3.2` | cell width in meters (> 0) |

## kiln meshdarttrap

Generate procedural dungeon wall dart, arrow-slit volley, and mechanical sawblade trap GLBs (temple, arrow, saw).

```sh
kiln meshdarttrap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armed` | `true` | include protruding poison darts, loaded steel bolts, or extended spinning sawblade |
| `-depth depth` | `1.2` | overall trap depth including floor trigger or blade track in meters (0.4..5.0) |
| `-glow` | `true` | illuminate glowing poison tips and warning/runic indicator accents |
| `-height height` | `2` | wall block height in meters (0.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry relief and dart stagger variation |
| `-style style` | `temple` | trap style: temple, arrow, or saw |
| `-trigger` | `true` | include floor pressure plate, tripwire assembly, or extended blade floor track |
| `-width width` | `1.6` | wall trap width in meters (0.6..6.0) |

## kiln meshwaystone

Generate procedural open-world RPG fast-travel runic waystone, ancient ley-line monolith, and roadside Celtic marker stone GLBs.

```sh
kiln meshwaystone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | enable awakened glowing runes and crystals (false for dormant weathered stone) |
| `-depth depth` | `2.4` | overall footprint depth in meters (0.5..10.0) |
| `-height height` | `3.6` | overall monument height in meters (1.0..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stone weathering, boulders, and crystal variation |
| `-style style` | `waystone` | waystone style: waystone, leyline, or celtic |
| `-width width` | `2.4` | overall footprint width in meters (0.5..10.0) |

## kiln meshstocks

Generate procedural medieval wooden foot stocks, double stocks, covered village stocks, and standing pillory GLBs.

```sh
kiln meshstocks [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include wooden prisoner bench behind the stocks |
| `-depth depth` |  | overall depth in meters (0 uses style default; 0.5..3.5) |
| `-height height` |  | overall height in meters (0 uses style default; 0.7..3.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | upper hinged board opening fraction (0.0 closed .. 1.0 raised) |
| `-plinth` | `true` | include stepped cobblestone plinth or timber platform base |
| `-seed seed` | `1` | deterministic PRNG seed for timber, cobblestone, and shingle variation |
| `-style style` | `foot` | stocks style: foot, double, covered, or pillory |
| `-width width` |  | overall width in meters (0 uses style default; 0.6..4.0) |

## kiln meshbonfire

Generate procedural 3D game-checkpoint bonfire, signal beacon pyre, and campfire tripod GLBs (souls, beacon, camp).

```sh
kiln meshbonfire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.6` | overall footprint depth in metres (\[0.4, 10.0\]) |
| `-height height` | `1.8` | overall vertical height scale in metres (\[0.4, 10.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing emissive embers and sculpted flame tongues (false for cold ash) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, bone, log, and flame variation |
| `-style style` | `souls` | bonfire style: souls, beacon, or camp |
| `-width width` | `1.6` | overall footprint width in metres (\[0.4, 10.0\]) |

## kiln meshtrapdoor

Generate procedural floor trapdoor and escape hatch GLBs (cellar, pit, bunker).

```sh
kiln meshtrapdoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | outer frame depth in meters (> 0) |
| `-height height` | `0.55` | curb and shaft height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door opening fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and plank variation |
| `-style style` | `cellar` | trapdoor style: cellar, pit, or bunker |
| `-width width` | `1.2` | outer frame width in meters (> 0) |

## kiln meshironmaiden

Generate procedural gothic iron maiden, spiked reliquary coffin, and crypt standing sarcophagus GLBs.

```sh
kiln meshironmaiden [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chains` | `true` | include padlock hasp, draped iron chains, or candle sconces |
| `-depth depth` | `0.78` | overall front-to-back depth in meters (0.35..2.5) |
| `-height height` | `2.25` | overall upright height in meters (1.0..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.35` | twin door open fraction (0.0 closed .. 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, spike, chain, and candle variation |
| `-spikes` | `true` | include internal forged spikes lining door interiors and chamber |
| `-style style` | `gothic` | sarcophagus style: gothic, reliquary, or crypt |
| `-width width` | `0.95` | overall shoulder width in meters (0.4..3.0) |

## kiln meshbountyboard

Generate procedural RPG quest notice board, sheriff wanted board, and cyberpunk bounty terminal GLBs (medieval, western, cyberpunk).

```sh
kiln meshbountyboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | board depth in meters (0 uses style default) |
| `-height height` |  | board height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate hanging lantern, oil lamp, or neon holographic displays |
| `-notices notices` | `7` | number of posted quest notices, wanted posters, or holo contracts (0..16) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for poster layout and detail variation |
| `-style style` | `medieval` | board style: medieval, western, or cyberpunk |
| `-width width` |  | board width in meters (0 uses style default) |

## kiln meshsmithy

Generate procedural medieval blacksmith forge, field armorer anvil station, and dwarven great forge GLBs (village, field, dwarven).

```sh
kiln meshsmithy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `2.2` | overall station depth in metres (> 0) |
| `-height metres` | `2.6` | overall station height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on hot forge coals and molten crucible |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for coal, stone, and prop variation |
| `-style style` | `village` | smithy style: village, field, or dwarven |
| `-width metres` | `3.2` | overall station width in metres (> 0) |

## kiln meshigloo

Generate procedural arctic snow-block igloo, glacial ice dome, and sci-fi polar outpost geodesic igloo GLBs.

```sh
kiln meshigloo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-courses courses` | `7` | number of snow-block or panel courses (4..14) |
| `-depth meters` | `5.4` | overall footprint depth including entry tunnel along Z in meters in \[2.5, 25.0\] |
| `-height meters` | `2.5` | dome crown height above Y=0 in meters in \[1.4, 14.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm interior hearth, lantern, or porthole glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for block jitter, snowdrifts, and icicles |
| `-style style` | `snow` | igloo style: snow, ice, or outpost |
| `-width meters` | `4` | dome diameter along X in meters in \[2.0, 20.0\] |

## kiln meshyurt

Generate procedural nomadic yurt dwellings, warlord command pavilions, and nordic turf-roof huts.

```sh
kiln meshyurt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banners` | `true` | include flanking banner poles or decorative entrance pennants |
| `-chimney` | `true` | include protruding stovepipe chimney and rain cap |
| `-depth depth` | `5.4` | footprint depth along Z in meters (> 0) |
| `-height height` | `3.4` | overall roof height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ropes` | `true` | include tensioned belly ropes, guy-lines, and ground stakes |
| `-seed seed` | `1` | deterministic PRNG seed for organic cloth, stone, and prop variation |
| `-segments segments` | `24` | radial wall and roof tessellation segments (12..48) |
| `-style style` | `steppe` | yurt style: steppe, warlord, or nordic |
| `-width width` | `5.4` | footprint width along X in meters (> 0) |

## kiln meshguildsign

Generate procedural medieval hanging guild and shop sign GLBs (tavern, smithy, apothecary).

```sh
kiln meshguildsign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | bracket projection depth in meters (0 uses style default) |
| `-height height` |  | assembly height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate hanging lantern, forge ember, or glowing potion emblem |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle handmade variation |
| `-style style` | `tavern` | guild sign style: tavern, smithy, or apothecary |
| `-width width` |  | signboard width in meters (0 uses style default) |

## kiln meshtiki

Generate procedural tropical island carved tiki idol statue, bamboo tiki torch stand, and beachfront tiki hut bar GLBs.

```sh
kiln meshtiki [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall target depth in meters (0 uses style default) |
| `-height height` |  | overall target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing fire-bowl eyes, torch flame, or cabana string bulbs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for carving and detail variation |
| `-style style` | `idol` | tiki prop style: idol, torch, or bar |
| `-width width` |  | overall target width in meters (0 uses style default) |

## kiln meshtotem

Generate procedural 3D carved totem pole and shamanic spirit ward GLBs (cedar, shaman, stone).

```sh
kiln meshtotem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.8` | base pole depth in meters (> 0) |
| `-height height` | `4.2` | overall totem height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for carving and ornament variation |
| `-style style` | `cedar` | totem style: cedar, shaman, or stone |
| `-tiers tiers` | `3` | number of stacked carved guardian tiers (2..5) |
| `-width width` | `0.8` | base pole width in meters (> 0) |
| `-wings` | `true` | include crowning wings, horns, or ceremonial headdress |

## kiln meshwellhead

Generate procedural industrial oil/gas Christmas-tree wellhead, geothermal steam wellhead, and mine shaft headframe GLBs.

```sh
kiln meshwellhead [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cage` | `true` | include protective crash cage, service stairs, or shaft grate |
| `-depth depth` | `2.6` | overall footprint depth in meters (> 0) |
| `-height height` | `3.4` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for valve, bolt, and detail variation |
| `-style style` | `oil` | wellhead style: oil, geothermal, or mineshaft |
| `-width width` | `2.6` | overall footprint width in meters (> 0) |

## kiln meshbilliard

Generate procedural billiard and snooker table prop GLBs (pub, snooker, modern).

```sh
kiln meshbilliard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls` | `true` | include racked billiard or snooker balls and cue ball on the felt |
| `-cues` | `true` | include resting wooden cue sticks, chalk cube, and snooker rest |
| `-depth depth` |  | overall table depth along Z in meters (0 = style default) |
| `-height height` |  | overall table height along Y in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rack` | `true` | include triangle ball rack |
| `-seed seed` | `1` | deterministic PRNG seed for subtle ball and cue placement variation |
| `-style style` | `pub` | billiard table style: pub, snooker, or modern |
| `-width width` |  | overall table width along X in meters (0 = style default) |

## kiln meshkennel

Generate procedural wooden hound doghouse, medieval castle hunting kennel stall, and military K9 chainlink enclosure GLBs (doghouse, medieval, military).

```sh
kiln meshkennel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bowls` | `true` | include food/water bowls, feed trough, or water bucket props |
| `-depth depth` |  | kennel depth in meters (0 uses style default; otherwise 0.5..8.0) |
| `-height height` |  | kennel height in meters (0 uses style default; otherwise 0.5..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, shingle, and straw variation |
| `-style style` | `doghouse` | kennel style: doghouse, medieval, or military |
| `-width width` |  | kennel width in meters (0 uses style default; otherwise 0.5..8.0) |

## kiln meshdice

Generate procedural tabletop RPG polyhedral dice sets, casino craps dice with shaker cup, and tavern bone dice GLBs.

```sh
kiln meshdice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 = style default) |
| `-height height` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for dice orientation and scatter |
| `-segments segments` | `24` | radial segments for cups, chips, coins, and pips (8..48) |
| `-style style` | `rpg` | dice set style: rpg, casino, or tavern |
| `-tray` | `true` | include tray, shaker cup, chips, or tavern cup and coins |
| `-width width` |  | target overall width in meters (0 = style default) |

## kiln meshnoticeboard

Generate procedural public noticeboard and shrine ema-rack GLBs (village, trailhead, shrine).

```sh
kiln meshnoticeboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall roof/shelter depth in meters (0 uses style default; 0.35..2.5) |
| `-glass` | `true` | include translucent glass front pane on village and trailhead cases |
| `-height height` |  | overall structure height in meters (0 uses style default; 1.4..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate overhead reading lamp or shrine eaves lantern |
| `-notices notices` |  | number of pinned notices or hanging ema plaques (0 uses style default; 0..60) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flyer/plaque placement and shake variation |
| `-style style` | `village` | noticeboard style: village, trailhead, or shrine |
| `-width width` |  | overall board width in meters (0 uses style default; 0.8..5.0) |

## kiln meshsunclock

Generate procedural monumental sun-clock GLBs (celestial, aztec, equatorial).

```sh
kiln meshsunclock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.2` | overall monument depth in metres (> 0) |
| `-height metres` | `3.6` | overall monument height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-latitude angle` | `42` | polar gnomon / dial inclination angle in degrees (15..70) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic PRNG seed for relief and ornament variation |
| `-style style` | `celestial` | sun-clock style: celestial, aztec, or equatorial |
| `-width metres` | `3.2` | overall monument width in metres (> 0) |

## kiln meshfirepit

Generate procedural 3D fire pit and hearth prop GLBs (stone, viking, modern).

```sh
kiln meshfirepit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall pit depth in meters (0 uses style default) |
| `-height height` |  | pit rim height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing ember bed and sculpted flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, log, rock, and flame variation |
| `-style style` | `stone` | fire pit style: stone, viking, or modern |
| `-width width` |  | overall pit width in meters (0 uses style default) |

## kiln meshcampstove

Generate a procedural suitcase dual-burner, backpacking canister, or tent wood-burning camp stove GLB.

```sh
kiln meshcampstove [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cookware` | `true` | include style-matched cookware (percolator/skillet, titanium mug, or cast-iron kettle) |
| `-depth depth` |  | overall stove depth in metres (0 uses style default; range \[0.08, 3.0\]) |
| `-height height` |  | overall stove height in metres (0 uses style default; range \[0.08, 3.5\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing burner flames or firebox wood embers |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flame, ember, and cookware detail variation |
| `-style style` | `suitcase` | camp stove style: suitcase, canister, or woodstove |
| `-width width` |  | overall stove width in metres (0 uses style default; range \[0.08, 3.0\]) |

## kiln meshguardtower

Generate procedural perimeter guard tower GLBs (military concrete & steel watchtower, frontier timber fort watchtower, or sci-fi laser-turret perimeter tower).

```sh
kiln meshguardtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | tower footprint depth in meters (1.5..12.0) |
| `-height height` | `8.5` | overall tower height in meters (4.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-searchlight` | `true` | include swivel searchlight, hanging lantern, or illumination pods |
| `-seed seed` | `1` | deterministic PRNG seed for detail variation |
| `-style style` | `military` | guard tower style: military, frontier, or scifi |
| `-width width` | `3.2` | tower footprint width in meters (1.5..12.0) |

## kiln meshwaterfountain

Generate a procedural drinking fountain or garden water basin GLB (park, wall, or tsukubai).

```sh
kiln meshwaterfountain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth in meters (0 uses style default; range \[0.2, 4.0\]) |
| `-dogbowl` | `true` | include lower cast-iron pet drinking bowl on park style |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.2, 3.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier in \[0.2, 5.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, pebble, and bamboo variation |
| `-style style` | `park` | fountain style: park (fluted cast-iron pedestal), wall (dual-height stainless bubbler), or tsukubai (Japanese granite & bamboo basin) |
| `-water` | `true` | include translucent water surface and pouring/bubbler stream |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.2, 4.0\]) |

## kiln meshlanternpost

Generate procedural medieval timber crossroads, Victorian gaslight, and fantasy elven twin-arm lantern post GLBs.

```sh
kiln meshlanternpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in metres (0 preserves style proportion) |
| `-height height` |  | overall post height in metres (0 uses style default: 3.2 timber, 3.6 victorian, 3.8 elven) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the candle flame, gas mantle, or elven crystal core |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic detail variation |
| `-style style` | `timber` | lantern post style: timber, victorian, or elven |
| `-width width` |  | overall lateral width in metres (0 preserves style proportion) |

## kiln meshhammock

Generate procedural hammock prop GLBs (stand, pirate, camp).

```sh
kiln meshhammock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `1.25` | overall footprint width along Z in metres (0.6..2.8) |
| `-height metres` | `1.45` | overall support height along Y in metres (0.8..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillow` | `true` | include bolster pillow (stand), rolled blanket (pirate), or sleeping pad (camp) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cloth drape and prop variation |
| `-style style` | `stand` | hammock style: stand, pirate, or camp |
| `-width metres` | `3.2` | overall span length along X in metres (1.6..6.0) |

## kiln meshmaildrop

Generate procedural urban street postbox and mail-drop prop GLBs (pillar, street, japanese).

```sh
kiln meshmaildrop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall prop depth in meters (0 uses style default; 0.15..6.0) |
| `-height height` |  | overall prop height in meters (0 uses style default; 0.15..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | mail chute or slot flap opening angle in degrees (0..65) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `pillar` | postbox style: pillar, street, or japanese |
| `-width width` |  | overall prop width in meters (0 uses style default; 0.15..6.0) |

## kiln meshoutpost

Generate procedural sci-fi habitat, military checkpoint bunker, and arctic research outpost GLBs.

```sh
kiln meshoutpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.5` | outpost footprint depth in meters (> 0) |
| `-height height` | `3.2` | outpost hull height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `scifi` | outpost style: scifi, military, or arctic |
| `-width width` | `6` | outpost footprint width in meters (> 0) |

## kiln meshsentrybox

Generate procedural 3D sentry box and guard post GLBs (royal palace wooden box, military checkpoint kiosk, medieval stone bartizan turret).

```sh
kiln meshsentrybox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | footprint depth in metres (0 uses style default) |
| `-detail` | `true` | include architectural ornaments and accessories (crest, barrier post, corbel brackets) |
| `-height height` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate lantern, warning beacon, or iron wall torch |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `royal` | sentry box style: royal, military, or stone |
| `-width width` |  | footprint width in metres (0 uses style default) |

## kiln meshropebridge

Generate procedural suspension rope bridge GLBs (jungle, himalayan, dungeon).

```sh
kiln meshropebridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damaged` |  | include broken, missing, or tilted planks and snapped suspenders |
| `-depth depth` | `1.8` | walkable deck depth along Z in meters (0.6..8) |
| `-height height` | `3.2` | anchor tower or pylon height in meters (1.2..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-sag factor` | `0.35` | catenary droop factor (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for plank jitter, damage, and flag wave |
| `-style style` | `jungle` | bridge style: jungle, himalayan, or dungeon |
| `-width width` | `12` | bridge span width along X in meters (2..60) |

## kiln meshwatchpost

Generate procedural open-world watchpost and lookout checkpoint GLBs (lookout, tollgate, scrap).

```sh
kiln meshwatchpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall footprint depth along Z in metres in \[2.0, 24.0\] (0 uses style default) |
| `-height metres` |  | overall structure height above Y=0 in metres in \[3.0, 28.0\] (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate cab lamp, tollgate lantern, or scrap spotlight glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and prop placement variation |
| `-style style` | `lookout` | watchpost style: lookout, tollgate, or scrap |
| `-width metres` |  | overall footprint width along X in metres in \[2.0, 24.0\] (0 uses style default) |

## kiln meshpergola

Generate procedural garden pergola and trellis arbor GLBs (garden, wisteria, modern).

```sh
kiln meshpergola [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | pergola span depth along Z in meters (1.5..12.0) |
| `-height height` | `2.8` | pergola beam height in meters (2.0..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include hanging bistro string bulbs, lanterns, or recessed LED strip |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for foliage, blossom clusters, and variation |
| `-style style` | `garden` | pergola style: garden, wisteria, or modern |
| `-vines` | `true` | include draped vines, wisteria blossoms, or planter foliage |
| `-width width` | `3.8` | pergola span width along X in meters (1.5..12.0) |

## kiln meshbirdbath

Generate procedural garden birdbath prop GLBs (classical, bronze, tiered).

```sh
kiln meshbirdbath [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.62` | overall basin depth in meters (0.20..3.00) |
| `-height height` | `0.88` | overall birdbath height in meters (0.30..3.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-style style` | `classical` | birdbath style: classical, bronze, or tiered |
| `-water` | `true` | include translucent rippled water disc in the basin |
| `-width width` | `0.62` | overall basin width in meters (0.20..3.00) |

## kiln meshruinedwall

Generate procedural ruined wall modular kit GLBs (castle, concrete, temple).

```sh
kiln meshruinedwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage factor` | `0.55` | breach and crumble intensity factor (0.0..1.0) |
| `-depth depth` | `0.7` | wall depth (thickness) along Z in meters (0.25..4.0) |
| `-height height` | `3.6` | intact wall height along Y in meters (1.2..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fracture profile, rubble, and foliage variation |
| `-style style` | `castle` | ruined wall style: castle, concrete, or temple |
| `-width width` | `6` | wall section width along X in meters (1.5..30.0) |

## kiln meshruinedpillar

Generate procedural broken classical fluted marble column, shattered dungeon ashlar pier, and Egyptian temple column stump GLBs.

```sh
kiln meshruinedpillar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-break ratio` | `0.58` | fracture height ratio along the shaft (0..1) |
| `-depth depth` | `1.2` | plinth base depth in meters (> 0) |
| `-flutes flutes` | `16` | shaft flutes count for classical columns (0 or 6..32) |
| `-height height` | `3.8` | intact reference column height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fracture profile, fallen drums, and rubble |
| `-style style` | `classical` | ruined pillar style: classical, dungeon, or egyptian |
| `-width width` | `1.2` | plinth base width in meters (> 0) |

## kiln meshcairn

Generate procedural mountain trail stacked rock cairn, Inuit inukshuk landmark, and Nordic burial mound cairn GLBs (trail, inukshuk, burial).

```sh
kiln meshcairn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | footprint depth along Z in meters (0 uses style default) |
| `-glow` |  | enable subtle emissive carved rune accents |
| `-height height` |  | overall landmark height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss factor` | `0.45` | moss and lichen coverage factor in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rock displacement, stacking jitter, and scatter |
| `-style style` | `trail` | cairn style: trail, inukshuk, or burial |
| `-width width` |  | footprint width along X in meters (0 uses style default) |

## kiln meshdolmen

Generate procedural Neolithic portal dolmen, Stonehenge trilithon, and covered stone barrow GLBs.

```sh
kiln meshdolmen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curbstones count` | `10` | surrounding curb boulder or cobble ring count (0..24) |
| `-depth depth` | `3` | overall monument depth in meters (> 0) |
| `-height height` | `2.6` | overall monument height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lichen` | `true` | include weathered lichen stone accents |
| `-moss` | `true` | include mossy turf pads, crevice moss, and overgrowth |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rock weathering and boulder placement |
| `-style style` | `portal` | dolmen style: portal, trilithon, or barrow |
| `-width width` | `3.6` | overall monument width in meters (> 0) |

## kiln meshstonearch

Generate procedural monumental stone archway GLBs (roman, gothic, canyon).

```sh
kiln meshstonearch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | front-to-back arch depth in meters (0.5..20) |
| `-height height` | `6.2` | overall arch height in meters (2..40) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, moss, and rock strata |
| `-style style` | `roman` | stone arch style: roman, gothic, or canyon |
| `-width width` | `5.6` | overall arch width in meters (1.5..40) |

## kiln meshcryptgate

Generate a procedural Gothic cemetery wrought-iron crypt gate, catacomb mausoleum door, or Victorian estate gate GLB.

```sh
kiln meshcryptgate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `1.6` | gate structure depth in metres (> 0) |
| `-height metres` | `4.6` | overall gate height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | twin gate leaf opening factor in \[0, 1\] (0 = closed, 1 = swung open) |
| `-seed seed` | `1` | deterministic weathering and detail seed |
| `-style style` | `cemetery` | crypt gate style: cemetery, mausoleum, or iron |
| `-width metres` | `4.8` | overall gate span in metres (> 0) |

## kiln meshcathedralarch

Generate procedural Gothic cathedral nave bay, rose window portal, and cloister arcade arch GLBs.

```sh
kiln meshcathedralarch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.8` | bay depth along Z in meters (> 0) |
| `-height height` | `9` | overall arch height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing stained-glass backlight and emissive candlelight |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and stained-glass variation |
| `-segments segments` | `24` | arch and tracery curve segments (8..64) |
| `-stone stone` | `limestone` | primary masonry stone: limestone, sandstone, slate, or marble |
| `-style style` | `nave` | cathedral arch style: nave, rose, or cloister |
| `-width width` | `6` | bay span width along X in meters (> 0) |

## kiln meshstonehenge

Generate procedural Neolithic stone circle henge, Highland standing-stone ring, and arcane ley-line solstice circle GLBs.

```sh
kiln meshstonehenge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `24` | overall henge diameter along Z in metres (> 0) |
| `-height metres` | `5.5` | tallest monolith or trilithon height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-ruined ratio` | `0.35` | weathering and toppled stone ratio in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for stone irregularity, lichen, and fallen slabs |
| `-style style` | `classic` | stone circle style: classic, highland, or arcane |
| `-width metres` | `24` | overall henge diameter along X in metres (> 0) |

## kiln mesharchbridge

Generate procedural pedestrian arch bridge GLBs (medieval stone humpback, japanese taiko-bashi, venetian marble canal footbridge).

```sh
kiln mesharchbridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `3.2` | bridge walkway breadth along Z in meters (1.2..10) |
| `-height meters` | `3.2` | arch crown height in meters (1.2..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamps` | `true` | include bridgehead lanterns or canal lamp posts with emissive glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `medieval` | arch bridge style: medieval, japanese, or venetian |
| `-width meters` | `10` | bridge span length along X in meters (4..30) |

## kiln meshweatherstation

Generate procedural meteorological weather station GLBs (stevenson, alpine, planetary).

```sh
kiln meshweatherstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` | `true` | include emissive status beacon and telemetry indicator LEDs |
| `-depth metres` |  | overall station footprint depth in metres (0 = style default) |
| `-heading degrees` | `35` | wind vane and sensor head azimuth in degrees |
| `-height metres` |  | total station mast height in metres (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `stevenson` | weather station style: stevenson, alpine, or planetary |
| `-width metres` |  | overall station footprint width in metres (0 = style default) |

## kiln meshbeehivebox

Generate procedural farmyard Langstroth apiary beehive, medieval woven straw skep, and rustic Kenyan top-bar beehive GLBs.

```sh
kiln meshbeehivebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | optional target overall depth in meters (0 uses style default, otherwise 0.15..10) |
| `-finish finish` | `cream` | painted wood finish: cream, sage, honey, or weathered |
| `-height height` |  | optional target overall height in meters (0 uses style default, otherwise 0.15..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include companion apiary props (brass smoker or terracotta honey pot) |
| `-seed seed` | `1` | deterministic PRNG seed for organic straw, wood, and prop variation |
| `-style style` | `langstroth` | beehive style: langstroth, skep, or topbar |
| `-tiers boxes` | `3` | number of stacked brood and honey super boxes on langstroth (2..4) |
| `-width width` |  | optional target overall width in meters (0 uses style default, otherwise 0.15..10) |

## kiln meshtrellis

Generate procedural garden rose-vine trellis arch, vineyard grape trellis row, and cedar planter wall trellis GLBs.

```sh
kiln meshtrellis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall trellis depth in meters (0 uses style default; 0.2..10.0) |
| `-height height` |  | overall trellis height in meters (0 uses style default; 0.8..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for vine, leaf, and bloom variation |
| `-style style` | `arch` | trellis style: arch, vineyard, or wall |
| `-vines` | `true` | include climbing woody vines, foliage clusters, and roses or grape clusters |
| `-width width` |  | overall trellis width in meters (0 uses style default; 0.4..20.0) |

## kiln meshmenhir

Generate procedural Celtic standing menhir, Viking runic boundary stone, and overgrown forest spirit stone GLBs.

```sh
kiln meshmenhir [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | main menhir base depth in meters (> 0) |
| `-glow` | `true` | enable mystical runic and sigil illumination |
| `-height height` | `3.6` | main menhir height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for faceting, boulders, lichen, and roots |
| `-style style` | `celtic` | menhir style: celtic, runic, or forest |
| `-width width` | `1.2` | main menhir base width in meters (> 0) |

## kiln meshraisedbed

Generate procedural raised garden planter bed GLBs (cedar vegetable bed, corrugated-steel herb bed, cold-frame planter).

```sh
kiln meshraisedbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.1` | bed depth along Z in meters (0.5..3.0) |
| `-height height` | `0.55` | planter wall height in meters (0.25..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plants` | `true` | include crops, herbs, seedlings, plant-marker stakes, and garden props |
| `-seed seed` | `1` | deterministic PRNG seed for soil, foliage, and prop variation |
| `-style style` | `cedar` | planter bed style: cedar, corrugated, or coldframe |
| `-width width` | `2` | bed width along X in meters (0.6..6.0) |

## kiln meshboathouse

Generate procedural lakeside timber boathouse, Nordic fjord naust, and coastal harbor slipway boathouse GLBs.

```sh
kiln meshboathouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `8.5` | boathouse shed depth along Z in metres in \[4.5, 22.0\] |
| `-height metres` | `4.8` | boathouse peak height above deck in metres in \[2.8, 10.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate dock lantern, beacon lamp, and interior windows with emissive glow |
| `-o file` |  | output GLB file (required) |
| `-piling-height metres` | `1.6` | dock piling height from Y=0 to deck level in metres in \[0.5, 4.5\] |
| `-seed seed` | `1` | deterministic PRNG seed for plank, shingle, and prop variation |
| `-style style` | `lakeside` | boathouse style: lakeside, nordic, or harbor |
| `-width metres` | `6` | boathouse shed width along X in metres in \[3.5, 16.0\] |

## kiln meshcrabtrap

Generate procedural harbor fishing trap prop GLBs (lobster, kingcrab, creel).

```sh
kiln meshcrabtrap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buoy` | `true` | include painted marker buoy or inflatable fender resting on the trap |
| `-depth metres` |  | trap depth along Z in metres (0 uses style default) |
| `-height metres` |  | trap body height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rope` | `true` | include coiled hemp haul line and bridle harness |
| `-seed seed` | `1` | deterministic PRNG seed for slat, rope, and ballast variation |
| `-style style` | `lobster` | trap style: lobster, kingcrab, or creel |
| `-width metres` |  | trap width along X in metres (0 uses style default) |

## kiln meshfishrack

Generate procedural coastal fish drying rack, fishmonger ice market stall, and wooden fishing-rod dock stand GLBs (drying, market, rods).

```sh
kiln meshfishrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count count` |  | fish per spar, market display fish per row, or fishing rod count (0 uses style default, max 32) |
| `-depth depth` |  | overall rack or stall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include companion props (barrel, salt bucket, brass scale, tackle box, landing net, bait bucket) |
| `-seed seed` | `1` | deterministic PRNG seed for organic placement variation |
| `-style style` | `drying` | fish rack style: drying (Nordic stockfish A-frame), market (harbor ice stall), or rods (pier rod stand) |
| `-width width` |  | overall rack or stall width in meters (0 uses style default) |

## kiln meshfloatingdock

Generate procedural floating dock, barrel raft pontoon, and lakeside swim platform GLBs (marina, barrel, swim).

```sh
kiln meshfloatingdock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cleats cleats` | `-1` | number of mooring cleats or corner rope posts (-1 uses style default; 0..12) |
| `-depth depth` |  | dock depth along Z in meters (0 uses style default; 1.5..24.0) |
| `-height height` |  | dock deck height above float base in meters (0 uses style default; 0.25..1.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on shore-power beacon, oil lantern, or solar corner light |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include style-specific deck props (pedestal, crate/lantern, swim ladder & diving board) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, drum, and prop variation |
| `-style style` | `marina` | floating dock style: marina, barrel, or swim |
| `-width width` |  | dock width along X in meters (0 uses style default; 1.5..16.0) |

## kiln meshboattrailer

Generate procedural marina boat-trailer GLBs (bunk, tandem, jetski).

```sh
kiln meshboattrailer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall trailer depth (length) in meters (0 uses style default) |
| `-guides` |  | include twin rear guide-on posts (defaults true for tandem) |
| `-height height` |  | winch-tower / guide-post height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for minor hardware pose variation |
| `-spare` |  | include tongue-mounted spare wheel and bracket (defaults true for tandem) |
| `-style style` | `bunk` | boat trailer style: bunk, tandem, or jetski |
| `-width width` |  | overall trailer width in meters (0 uses style default) |

## kiln meshseawall

Generate procedural coastal seawall, stone quay, and tetrapod breakwater GLBs (concrete, quay, tetrapod).

```sh
kiln meshseawall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armor int` | `10` | number of wave-dissipating tetrapod armor units for tetrapod style (0..40) |
| `-depth depth` | `4` | embankment depth from seaward toe to promenade back in meters (1.5..20) |
| `-height height` | `3.6` | seawall height from base to promenade coping in meters (1.5..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include maintenance ladder (concrete) or stone access stairs (quay) |
| `-o file` |  | output GLB file (required) |
| `-railing` | `true` | include promenade safety handrail and mooring bollard |
| `-seed seed` | `1` | deterministic PRNG seed for block, boulder, and tetrapod variation |
| `-style style` | `concrete` | seawall style: concrete, quay, or tetrapod |
| `-width width` | `8` | section width along shoreline in meters (2..40) |

## kiln meshdrydock

Generate procedural naval graving drydock basin, timber slipway, and sci-fi orbital drydock cradle GLBs.

```sh
kiln meshdrydock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blocks blocks` | `9` | number of keel blocks, slipway sleepers, or orbital lattice ribs (3..32) |
| `-depth depth` | `36` | overall drydock depth (length along Z) in meters (12..120) |
| `-gate` | `true` | include sea-gate caisson, winch house, or forward docking collar |
| `-height height` | `10` | overall drydock height in meters (4..40) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and articulation variation |
| `-style style` | `graving` | drydock style: graving, slipway, orbital |
| `-width width` | `18` | overall drydock width in meters (6..60) |

## kiln meshbuoybell

Generate procedural maritime channel bell buoy, harbor fog-gong buoy, and offshore weather spar buoy GLBs.

```sh
kiln meshbuoybell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | hull marine enamel color: red, green, yellow (empty uses style default) |
| `-depth meters` | `2.6` | hull Z footprint in meters (0.8..12.0) |
| `-height meters` | `5.2` | overall buoy height in meters (1.5..18.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing LED navigation beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weathering and clapper variation |
| `-style style` | `bell` | buoy style: bell, gong, weather |
| `-width meters` | `2.6` | hull X footprint in meters (0.8..12.0) |

## kiln meshfishingpier

Generate procedural coastal fishing pier jetty, boardwalk bait-shack pier head, and rustic lake fishing dock GLBs.

```sh
kiln meshfishingpier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall pier depth along water in meters (0 uses style default) |
| `-height height` |  | deck elevation height above base Y=0 in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include dock lamp post, overhead string lights, or hanging oil lantern |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include fishing props (bait bench, lifebuoy, rope, crates, telescope, or rowboat) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for plank weathering and prop placement |
| `-style style` | `coastal` | fishing pier style: coastal, boardwalk, or lake |
| `-width width` |  | overall pier deck width in meters (0 uses style default) |

## kiln meshlightship

Generate procedural coast-guard lightship, harbor tugboat, and coastal research vessel GLBs.

```sh
kiln meshlightship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall vessel length/depth in meters (0 uses style default) |
| `-height height` |  | overall vessel height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive Fresnel beacon, navigation lights, and glowing cabin windows |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle deck and mast variation |
| `-style style` | `lightship` | vessel style: lightship, tugboat, or research |
| `-width width` |  | hull beam width in meters (0 uses style default) |

## kiln meshdockcrane

Generate procedural port and harbor dock crane GLBs (gantry, jib, treadwheel).

```sh
kiln meshdockcrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include emissive aviation beacons and work floodlights |
| `-boom-angle angle` |  | boom or jib elevation angle in degrees (-10..70, 0 uses style default) |
| `-cargo` | `true` | include suspended cargo (shipping container, pallet, or barrel) |
| `-depth depth` |  | target crane depth in meters along Z (0 uses style default) |
| `-height height` |  | target crane height in meters along Y (0 uses style default) |
| `-hoist fraction` | `0.45` | cargo hoist drop fraction below boom (0.1..0.9) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and cargo variation |
| `-style style` | `gantry` | dock crane style: gantry, jib, treadwheel |
| `-trolley fraction` | `0.62` | trolley position along boom fraction (0.1..0.95) |
| `-width width` |  | target crane width in meters along X (0 uses style default) |

## kiln meshpiergate

Generate procedural harbor marina security pier gates, Victorian boardwalk archways, and coastal customs checkpoints.

```sh
kiln meshpiergate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall gate depth along Z in meters (0 uses style default) |
| `-height height` |  | overall gate height along +Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | gate or barrier opening fraction in \[0, 1\] (0 closed, 1 fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weathering and hardware variation |
| `-style style` | `marina` | pier gate style: marina, boardwalk, or customs |
| `-width width` |  | overall gate width along X in meters (0 uses style default) |

## kiln meshcomposter

Generate procedural farmyard compost bin, rotating drum tumbler, and three-bay composting station GLBs (cedar, tumbler, bay).

```sh
kiln meshcomposter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall composter depth in metres (0 uses style default) |
| `-height metres` |  | overall composter height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-open amount` | `0.45` | lid or hatch opening amount (0.0 closed to 1.0 fully open) |
| `-props` | `true` | include farmyard props (pitchfork, drip tray, sifter screen, and bucket) |
| `-seed seed` | `1` | deterministic PRNG seed for compost mound, straw, and leaf variation |
| `-style style` | `cedar` | composter style: cedar, tumbler, or bay |
| `-width metres` |  | overall composter width in metres (0 uses style default) |

## kiln meshlighthousebeacon

Generate procedural Fresnel lighthouse lantern assembly, harbor breakwater steel beacon tower, and coastal stone fire-brazier beacon GLBs.

```sh
kiln meshlighthousebeacon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon-color color` |  | signal light / marine livery color: amber, red, green, white (empty uses style default) |
| `-depth depth` |  | overall Z depth in metres (0 uses style default; else in \[0.5, 50\]) |
| `-height height` |  | overall Y height in metres (0 uses style default; else in \[0.5, 50\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing Fresnel lamp, navigation beacon, or fire-brazier flame |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, boulder, and flame variation |
| `-style style` | `fresnel` | coastal beacon style: fresnel, breakwater, firebeacon |
| `-width width` |  | overall X width in metres (0 uses style default; else in \[0.5, 50\]) |

## kiln meshnetshed

Generate procedural coastal fisherman's net shed, wharf gear shack, and stilt drying hut GLBs (english, shack, stilt).

```sh
kiln meshnetshed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | footprint depth in meters (0 uses style default; 1.5..16) |
| `-height height` |  | overall building height in meters (0 uses style default; 2.0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include warm emissive harbor lantern or porch bulb |
| `-nets` | `true` | include draped or hanging fishing nets with floats |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include coastal gear props (fish boxes, oars, coiled rope, buoys, workbench, ladder) |
| `-seed seed` | `1` | deterministic PRNG seed for siding, net, and prop variation |
| `-style style` | `english` | net shed style: english, shack, or stilt |
| `-width width` |  | footprint width in meters (0 uses style default; 1.5..12) |

## kiln meshairshipdock

Generate procedural airship mooring dock and sky-port tower GLBs (steampunk, fantasy, dieselpunk).

```sh
kiln meshairshipdock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include glowing approach beacons or hanging sky-lanterns |
| `-depth depth` |  | overall gangway or pier depth in meters (0 uses style default) |
| `-gangway` | `true` | include extendable boarding gangway bridge or ramp |
| `-height height` |  | mooring mast or tower height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and wind variation |
| `-style style` | `steampunk` | airship dock style: steampunk, fantasy, or dieselpunk |
| `-width width` |  | overall dock base or pier width in meters (0 uses style default) |

## kiln meshsteamengine

Generate procedural Victorian stationary mill steam engine, wheeled traction engine, and steampunk dynamo turbine GLBs.

```sh
kiln meshsteamengine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | optional overall depth along Z in meters (0 uses style default) |
| `-flywheel-angle angle` |  | flywheel and crank rotation angle in degrees |
| `-glow` | `true` | include emissive firebox embers or dynamo arc-lamp glow |
| `-height height` |  | optional overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rivet, coal, and pipe variation |
| `-style style` | `mill` | steam engine style: mill, traction, or dynamo |
| `-width width` |  | optional overall width along X in meters (0 uses style default) |

## kiln meshclockworkgear

Generate procedural steampunk clockwork gearwork GLBs (train, escapement, planetary).

```sh
kiln meshclockworkgear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.72` | overall assembly depth in meters (> 0) |
| `-height height` | `1.85` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gear phasing and detail variation |
| `-style style` | `train` | clockwork style: train, escapement, or planetary |
| `-width width` | `2.4` | overall assembly width in meters (> 0) |

## kiln meshbrasspipe

Generate procedural steampunk brass steam manifold, boiler pipework, and pneumatic tube station GLBs (manifold, boiler, pneumatic).

```sh
kiln meshbrasspipe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | overall assembly depth in meters (> 0) |
| `-gauges` | `true` | include circular dial pressure gauges |
| `-height height` | `2.2` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pipes int` | `3` | number of primary pipe runs or tube bays (2..6) |
| `-seed seed` | `1` | deterministic PRNG seed for gauge needles, valve rotations, and bolt detail |
| `-segments segments` | `18` | radial pipe segments (8..48) |
| `-style style` | `manifold` | pipework style: manifold, boiler, or pneumatic |
| `-valves` | `true` | include crimson spoked shutoff valve handwheels |
| `-width width` | `2.4` | overall assembly width in meters (> 0) |

## kiln meshphonograph

Generate procedural antique phonograph GLBs (gramophone, cylinder, victrola).

```sh
kiln meshphonograph [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall prop depth in meters (> 0; 0 uses style default) |
| `-height height` |  | overall prop height in meters (> 0; 0 uses style default) |
| `-horn-angle angle` |  | acoustic horn azimuth angle in degrees |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid-angle angle` | `65` | cabinet lid opening angle in degrees for victrola (0..105) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fine detail variation |
| `-segments segments` | `24` | radial curve segments (8..48) |
| `-style style` | `gramophone` | phonograph style: gramophone, cylinder, or victrola |
| `-width width` |  | overall prop width in meters (> 0; 0 uses style default) |

## kiln meshgrainmill

Generate procedural medieval millstone, rotary quern, and cast-iron roller grain mill GLBs.

```sh
kiln meshgrainmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default; range 0.4..6.0) |
| `-height height` |  | overall height in meters (0 uses style default; range 0.4..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include canvas flour sacks, wooden scoop, grain bowl, and spilled flour dust |
| `-seed seed` | `1` | deterministic PRNG seed for flour sack posture and prop placement variation |
| `-style style` | `millstone` | grain mill style: millstone, quern, or roller |
| `-width width` |  | overall footprint width in meters (0 uses style default; range 0.4..6.0) |

## kiln meshbutterchurn

Generate procedural farmhouse dairy butter churn GLBs (dasher, barrel, tabletop).

```sh
kiln meshbutterchurn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall target depth in metres (0 uses style default) |
| `-finish finish` |  | wood and metal finish: oak, aged, cedar, or painted (empty uses style default) |
| `-height metres` |  | overall target height in metres (0 uses style default) |
| `-hoops hoops` | `4` | number of metal barrel hoops (2..6) for dasher and barrel styles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include companion dairy props (milk pail, butter dish, catch bucket, or butter board) |
| `-seed seed` | `1` | deterministic PRNG seed for stave variation and companion prop placement |
| `-style style` | `dasher` | butter churn style: dasher, barrel, or tabletop |
| `-width metres` |  | overall target width in metres (0 uses style default) |

## kiln meshcheesepress

Generate procedural farmhouse cheese press and aging cheese-wheel rack GLBs (screw, lever, rack).

```sh
kiln meshcheesepress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0.20..3.0; 0 uses style default) |
| `-height height` |  | overall height in meters (0.30..3.5; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and prop placement variation |
| `-style style` | `screw` | cheese press style: screw, lever, or rack |
| `-width width` |  | overall width in meters (0.25..4.0; 0 uses style default) |

## kiln meshwinepress

Generate procedural medieval vineyard wine press, lever-beam press, and Roman olive-oil press GLBs (basket, beam, olive).

```sh
kiln meshwinepress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth along Z in meters (0 = style default; 0.4..8.0) |
| `-height height` |  | target overall height along Y in meters (0 = style default; 0.4..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press ratio` | `0.45` | screw/beam compression ratio (0.0 = raised, 1.0 = fully pressed) |
| `-props` | `true` | include catch bucket, wicker grape basket, or terracotta amphora props |
| `-seed seed` | `1` | deterministic PRNG seed for grape, stave, and prop placement variation |
| `-style style` | `basket` | press style: basket (vineyard stave basket), beam (monastery lever-beam), or olive (Roman stone basin) |
| `-width width` |  | target overall width along X in meters (0 = style default; 0.4..8.0) |

## kiln meshstable

Generate procedural RPG horse stable GLBs (medieval timber stalls, western livery porch, and manor stone stable).

```sh
kiln meshstable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional footprint depth in metres (0 uses style default) |
| `-height metres` |  | optional overall ridge height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include stable props (hay mangers, trough/barrel, saddle, pitchfork, wheel, horseshoe, lanterns) |
| `-seed seed` | `1` | deterministic PRNG seed for gate angles, straw scatter, and weathering variation |
| `-stalls stalls` |  | number of horse stalls (1..5; 0 uses style default) |
| `-style style` | `medieval` | stable style: medieval, western, or manor |
| `-width metres` |  | optional footprint width in metres (0 uses style default) |

## kiln meshhitchingpost

Generate procedural hitching post prop GLBs (western saloon rail and water trough, victorian cast-iron horse-head post, and medieval tavern tether post).

```sh
kiln meshhitchingpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default; 0.30..4.00) |
| `-height height` |  | main post/rail height in meters (0 uses style default; 0.50..3.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern` |  | include wrought-iron bracket and hanging emissive lantern (default true for tavern) |
| `-o file` |  | output GLB file (required) |
| `-reins` | `true` | include draped coiled braided hemp/leather tether reins |
| `-seed seed` | `1` | deterministic PRNG seed for weathered timber, stone, and rope variation |
| `-style style` | `western` | hitching post style: western, victorian, or tavern |
| `-trough` |  | include iron-banded wooden horse watering trough with translucent water (default true for western) |
| `-width width` |  | overall prop width in meters (0 uses style default; 0.30..6.00) |

## kiln meshciderpress

Generate procedural orchard apple cider press GLBs (twintub, rack, tabletop).

```sh
kiln meshciderpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apples` | `true` | include orchard apple basket, hopper apples, and cider vessel props |
| `-depth metres` |  | overall depth in metres (0 uses style default) |
| `-height metres` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic prop variation |
| `-style style` | `twintub` | cider press style: twintub, rack, or tabletop |
| `-width metres` |  | overall width in metres (0 uses style default) |

## kiln meshdovecote

Generate procedural medieval stone manor dovecote tower, English timber post pigeon house, and fantasy messenger-raven rookery turret GLBs.

```sh
kiln meshdovecote [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-birds` | `true` | include perched dove or raven silhouettes on ledges and roost bars |
| `-depth depth` |  | overall Z depth in meters (0 uses style default; else 0.3..30.0) |
| `-height height` |  | overall Y height in meters (0 uses style default; else 0.5..40.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and perch placement |
| `-style style` | `stone` | dovecote style: stone, post, or rookery |
| `-width width` |  | overall X width in meters (0 uses style default; else 0.3..30.0) |

## kiln meshrootcellar

Generate procedural root cellar and subterranean vault entrance GLBs (mound, storm, vault) with articulated doors.

```sh
kiln meshrootcellar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall cellar entrance depth in meters (0 uses style default; range 0.5..24.0) |
| `-height height` |  | overall cellar entrance height in meters (0 uses style default; range 0.5..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern` | `true` | include hanging or wall-mounted emissive lantern |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door opening fraction in \[0, 1\] (0 closed, 1 fully open) |
| `-props` | `true` | include exterior dressing props (harvest crate, padlock hasp, wine cask, or moss) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, earth mound, and prop variation |
| `-style style` | `mound` | root cellar style: mound, storm, or vault |
| `-width width` |  | overall cellar entrance width in meters (0 uses style default; range 0.5..24.0) |

## kiln meshroastspit

Generate procedural medieval tavern roasting spit, wilderness campfire spit, and Viking cauldron-and-spit GLBs.

```sh
kiln meshroastspit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | firepit depth in meters (0 uses style default, range \[0.5, 5.0\]) |
| `-height height` |  | frame height in meters (0 uses style default, range \[0.5, 4.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing emissive embers and sculpted flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, log, coal, and flame variation |
| `-style style` | `tavern` | roasting spit style: tavern, camp, or viking |
| `-width width` |  | overall spit frame width in meters (0 uses style default, range \[0.6, 6.0\]) |

## kiln meshgranary

Generate procedural agricultural granary storehouse GLBs (staddle, takayuka, corncrib).

```sh
kiln meshgranary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional footprint depth in metres (0 uses style default) |
| `-height metres` |  | optional overall ridge height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include exterior grain sacks, rice bales, or corn crates |
| `-roof string` |  | optional roof covering override: thatch, tile, or metal (empty uses style default) |
| `-scale scale` | `1` | uniform output scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and prop variation |
| `-style style` | `staddle` | granary style: staddle, takayuka, or corncrib |
| `-width metres` |  | optional footprint width in metres (0 uses style default) |

## kiln meshsmokehouse

Generate procedural 3D smokehouse and BBQ barrel smoker GLBs (timber, stone, barrel).

```sh
kiln meshsmokehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default) |
| `-height height` |  | overall structure height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing firebox embers |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.25` | door or lid open fraction (0.0 closed to 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for wood, stone, and meat placement variation |
| `-style style` | `timber` | smokehouse style: timber, stone, or barrel |
| `-width width` |  | overall footprint width in meters (0 uses style default) |

## kiln meshhearth

Generate procedural medieval hearth and fireplace GLBs (tavern, bakery, greathall).

```sh
kiln meshhearth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hearth depth in meters (0 = style default, or 0.5..4.0) |
| `-height height` |  | overall hearth height in meters (0 = style default, or 1.2..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing coals, embers, and stylized flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, fire, and prop variation |
| `-style style` | `tavern` | hearth style: tavern, bakery, or greathall |
| `-width width` |  | overall hearth width in meters (0 = style default, or 0.8..8.0) |

## kiln meshicebox

Generate procedural vintage icebox cabinet, general-store dairy cooler, and roadside ice merchandiser GLBs.

```sh
kiln meshicebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | cabinet depth in metres (0 uses style default) |
| `-height metres` |  | cabinet height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door or lid opening fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for interior and prop variation |
| `-style style` | `antique` | icebox style: antique, store, or merchandiser |
| `-width metres` |  | cabinet width in metres (0 uses style default) |

## kiln meshhorsewagon

Generate procedural medieval farm hay wagon, frontier buckboard cargo wagon, and royal enclosed town carriage GLBs.

```sh
kiln meshhorsewagon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cargo` | `true` | include style-specific cargo, crates, hay bales, luggage, and lamps |
| `-depth depth` |  | wagon body depth in meters (0 uses style default, otherwise 1.5..6.0) |
| `-height height` |  | overall wagon height in meters (0 uses style default, otherwise 1.0..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm emissive glow on hanging lanterns and brass coach lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and spoke variation |
| `-spokes wheel` |  | spokes per wheel (0 uses style default, otherwise 6..20) |
| `-steer angle` |  | front axle steering angle in degrees (-35..35) |
| `-style style` | `haywagon` | wagon style: haywagon, buckboard, or carriage |
| `-width width` |  | wagon body width in meters (0 uses style default, otherwise 0.8..3.2) |

## kiln meshwoodstove

Generate procedural antique potbelly woodstove, homestead cookstove range, and Nordic modern glass-door woodstove GLBs.

```sh
kiln meshwoodstove [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall stove depth in meters (0 uses style default) |
| `-height height` |  | overall stove height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate firebox with glowing embers and flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for firewood and ember variation |
| `-style style` | `potbelly` | woodstove style: potbelly, range, or nordic |
| `-width width` |  | overall stove width in meters (0 uses style default) |

## kiln meshraingauge

Generate procedural weather and garden rain-gauge prop GLBs (garden, tipping, farm).

```sh
kiln meshraingauge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.36` | overall footprint depth in meters (0.1..5.0) |
| `-height height` | `1.25` | total prop height in meters (0.25..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `garden` | rain gauge style: garden, tipping, or farm |
| `-water-level fraction` | `0.42` | rainfall fill fraction inside the measuring cylinder (0..1) |
| `-width width` | `0.36` | overall footprint width in meters (0.1..5.0) |

## kiln meshlevelcrossing

Generate procedural railway level-crossing gate and crossbuck flasher GLBs (american, japanese, rural).

```sh
kiln meshlevelcrossing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | foundation or sleeper apron depth in meters (0.4..4.0) |
| `-height height` | `4` | signal mast height in meters (2.0..7.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive red signal lamps and amber indicator lights |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | barrier arm lift factor in \[0, 1\] (0=lowered, 1=raised) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and surface variation |
| `-style style` | `american` | level crossing style: american, japanese, or rural |
| `-width width` | `4.5` | barrier arm span width in meters (1.8..12.0) |

## kiln meshcorral

Generate a procedural Old West split-rail horse corral, rodeo chute-gate arena pen, or medieval livestock paddock GLB.

```sh
kiln meshcorral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `6` | enclosure depth along Z in metres (> 0) |
| `-height metres` | `1.5` | fence rail height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | gate swing opening factor in \[0, 1\] (0 = closed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, hay, and hurdle variation |
| `-style style` | `western` | corral style: western, rodeo, or medieval |
| `-width metres` | `8` | enclosure width along X in metres (> 0) |

## kiln meshsewingloom

Generate procedural textile loom and sewing frame GLBs (quilt, silk, tapestry).

```sh
kiln meshsewingloom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall frame depth in meters (0 uses style default: 0.82 quilt, 1.45 silk, 0.78 tapestry) |
| `-height height` |  | overall frame height in meters (0 uses style default: 1.08 quilt, 1.22 silk, 1.95 tapestry) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include craft accessories (spools, pincushion, shears, shuttles, seat cushion, or bobbin rack) |
| `-seed seed` | `1` | deterministic PRNG seed for textile pattern and prop placement variation |
| `-style style` | `quilt` | loom or frame style: quilt, silk, or tapestry |
| `-tilt factor` | `0.35` | frame tilt or warp-angle factor in \[0, 1\] |
| `-width width` |  | overall frame width in meters (0 uses style default: 1.40 quilt, 1.15 silk, 1.38 tapestry) |

## kiln meshrailswitch

Generate procedural railroad harp switch stands, mine-cart track lever switches, and motorized track point boxes.

```sh
kiln meshrailswitch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | target overall depth along Z in metres (0 uses style default) |
| `-height metres` |  | target overall height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and surface variation |
| `-style style` | `harp` | switch stand style: harp, minecart, or motor |
| `-thrown` |  | pose lever, throw rod, target vane, and signal lamp in the thrown/diverging position |
| `-width metres` |  | target overall width along X in metres (0 uses style default) |

## kiln meshtrainbuffer

Generate procedural European steel rail buffer stop, heavy hydraulic terminal bumper, and wooden timber bump-post GLBs.

```sh
kiln meshtrainbuffer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.4` | track bed depth in meters along Z (1.6..8.0) |
| `-gauge gauge` | `1.435` | rail gauge spacing in meters (0.6..2.2; standard 1.435) |
| `-height height` | `1.25` | buffer stop height in meters above track bed (0.7..2.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include emissive red end-of-track marker lamp and stop sign |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for ballast and weathering variation |
| `-style style` | `steel` | buffer stop style: steel, hydraulic, or timber |
| `-width width` | `2.6` | track bed and sleeper width in meters (1.4..5.0) |

## kiln meshwatercrane

Generate procedural steam-railway trackside water column crane and booster tank GLBs (column, american, depot).

```sh
kiln meshwatercrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | spout reach and footprint depth in meters (> 0) |
| `-height height` | `4.8` | overall crane or tank height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive coal brazier embers or top signal lantern |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hose sway and detail variation |
| `-style style` | `column` | water crane style: column, american, or depot |
| `-swing angle` |  | spout arm swivel angle in degrees around vertical axis |
| `-width width` | `2.2` | base footprint width in meters (> 0) |

## kiln meshnewsstand

Generate procedural urban sidewalk newsstand kiosk GLBs (nyc, parisian, tokyo) with magazine racks, newspapers, backlit signs, and coolers.

```sh
kiln meshnewsstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | kiosk depth in metres (0 uses style default) |
| `-height height` |  | kiosk height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate backlit sign boxes, header marquees, and interior lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for magazine, newspaper, and prop variation |
| `-style style` | `nyc` | newsstand style: nyc, parisian, or tokyo |
| `-width width` |  | kiosk width in metres (0 uses style default) |

## kiln meshcoaltower

Generate procedural railroad concrete coaling tower, timber trestle coal stage, and mine coal tipple GLBs.

```sh
kiln meshcoaltower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chutes` | `true` | include counterweighted coal-delivery chutes or discharge hoppers |
| `-coal` | `true` | include heaped coal bunker fill and spilled ground coal piles |
| `-depth depth` |  | overall target depth along Z in meters (0 uses style default) |
| `-height height` |  | overall target height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include caged steel access ladder, catwalk, or timber stairs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for coal heap and structural detail variation |
| `-style style` | `concrete` | coaling tower style: concrete, timber, or tipple |
| `-width width` |  | overall target width along X in meters (0 uses style default) |

## kiln meshsubwaygate

Generate procedural subway fare gate and turnstile bank GLBs (metro, nyc, cyber).

```sh
kiln meshsubwaygate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cabinet depth along passage direction in meters (0 uses style default) |
| `-height height` |  | overall gate height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanes lanes` | `2` | number of passage lanes (1..8) |
| `-lit` | `true` | illuminate emissive lane indicators, card readers, and holographic barriers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | barrier wing or turnstile arm open fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for lane indicator and rotor variation |
| `-style style` | `metro` | fare gate style: metro, nyc, or cyber |
| `-width width` |  | overall bank width in meters (0 uses style default for lane count) |

## kiln meshsignalsbox

Generate procedural railway signal box and interlocking tower GLBs (victorian, industrial, alpine).

```sh
kiln meshsignalsbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.8` | main cabin footprint depth along Z in metres (> 0) |
| `-height metres` | `6.2` | operating floor eave height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing warm interior cabin windows |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for lever positions and trim variation |
| `-style style` | `victorian` | signal box style: victorian, industrial, or alpine |
| `-width metres` | `5.6` | main cabin footprint width along X in metres (> 0) |

## kiln meshticketmachine

Generate procedural transit ticket kiosk, Japanese JR rail fare vending machine, and vintage ticket dispenser GLBs (metro, japanese, vintage).

```sh
kiln meshticketmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead glare canopy, backlit route-map lightboard, or domed glass crown |
| `-depth depth` |  | overall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for screen UI, ticket roll, and detail variation |
| `-segments segments` | `24` | radial segments for curved parts (8..64) |
| `-style style` | `metro` | ticket machine style: metro, japanese, or vintage |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln meshfruitstand

Generate procedural street-market fruit stand and produce cart GLBs (market, bazaar, nightmarket).

```sh
kiln meshfruitstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead striped canvas, woven awning, or tarpaulin canopy |
| `-depth depth` |  | overall stall depth in meters (0 uses style default) |
| `-height height` |  | overall canopy height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate bare string bulbs under the canopy |
| `-o file` |  | output GLB file (required) |
| `-produce` | `true` | populate bins, baskets, and crates with procedural fruit piles |
| `-props` | `true` | include hanging brass scale, chalkboard sign, spice sacks, or vinyl banner |
| `-seed seed` | `1` | deterministic PRNG seed for produce piles and crate placement |
| `-style style` | `market` | fruit stand style: market, bazaar, or nightmarket |
| `-width width` |  | overall stall width in meters (0 uses style default) |

## kiln meshflowerstall

Generate procedural street-market florist stall GLBs (cart, stand, booth).

```sh
kiln meshflowerstall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead striped canvas awning or roof canopy |
| `-depth depth` |  | overall stall depth in meters (0 uses style default) |
| `-flowers` | `true` | populate tiers with flower buckets, terracotta pots, and bouquets |
| `-height height` |  | overall stall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flower arrangement and bouquet variation |
| `-style style` | `cart` | florist stall style: cart, stand, or booth |
| `-width width` |  | overall stall width in meters (0 uses style default) |

## kiln meshicecreamcart

Generate procedural ice-cream pushcart, Italian gelato cart, and vintage ice-cream tricycle GLBs.

```sh
kiln meshicecreamcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cart body depth in meters (0 uses style default, otherwise 0.4..2.0) |
| `-flavors tubs` | `4` | number of gelato or ice-cream flavor tubs (3..6) |
| `-height height` |  | countertop height in meters (0 uses style default, otherwise 0.6..1.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open` |  | prop freezer lid open to showcase ice-cream tubs |
| `-palette palette` |  | enamel palette: pastel, mint, vintage, or cream (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for scoop swirl and cone variation |
| `-style style` | `pushcart` | cart style: pushcart, gelato, or tricycle |
| `-umbrella` | `true` | include striped sun umbrella or scalloped canopy |
| `-width width` |  | cart body width in meters (0 uses style default, otherwise 0.5..2.5) |

## kiln meshstreetvendor

Generate procedural 3D street-food vendor cart GLB assets (yatai ramen cart, cyberpunk neon noodle kiosk, Parisian crepe/coffee cart).

```sh
kiln meshstreetvendor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cart depth in metres (0 uses style default) |
| `-height height` |  | cart height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate chochin paper lanterns, cyberpunk neon sign bars, or cafe string bulbs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and detail variation |
| `-stools` | `true` | include front customer barstools (defaults true for yatai and cyberpunk, false for crepe unless explicitly set) |
| `-style style` | `yatai` | street vendor cart style: yatai, cyberpunk, or crepe |
| `-width width` |  | cart width in metres (0 uses style default) |

## kiln meshticketbooth

Generate procedural carnival ticket booth, Art-Deco cinema box office, and theme-park admission kiosk GLBs.

```sh
kiln meshticketbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | overall booth depth in meters (> 0) |
| `-height height` | `3.4` | overall booth height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing marquee bulbs, neon accents, and interior lamp |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for interior and prop variation |
| `-style style` | `carnival` | booth style: carnival, cinema, or park |
| `-width width` | `1.8` | overall booth width in meters (> 0) |

## kiln meshfortunebox

Generate procedural fortune-teller automaton booth, Shinto omikuji box, and steampunk oracle cabinet GLBs.

```sh
kiln meshfortunebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall cabinet depth in meters (0 uses style default) |
| `-height height` |  | overall cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing crystal ball, marquee bulbs, and shrine lantern lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for slip, drapery, and clockwork variation |
| `-style style` | `automaton` | fortune cabinet style: automaton, omikuji, or oracle |
| `-width width` |  | overall cabinet width in meters (0 uses style default) |

## kiln meshstrengthtester

Generate procedural carnival high-striker, arcade boxing punch-bag, and vintage grip-strength tester GLBs (highstriker, boxing, grip).

```sh
kiln meshstrengthtester [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive carnival marquee bulbs, arcade LED score display, and dial backlight |
| `-o file` |  | output GLB file (required) |
| `-score score` | `0.72` | normalized score reading in \[0, 1\] positioning the sliding puck, LED gauge, or dial needle |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `highstriker` | strength-tester style: highstriker, boxing, or grip |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln meshbumpercar

Generate procedural carnival bumper car and dodgem GLBs (retro, neon, vintage).

```sh
kiln meshbumpercar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body color theme override: red, turquoise, yellow, cyan, magenta, emerald, cream, or cobalt |
| `-depth depth` |  | overall car depth (length) in meters (0 uses style default) |
| `-height height` |  | body height in meters excluding trolley pole (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate headlights, taillights, and neon LED strips |
| `-o file` |  | output GLB file (required) |
| `-pole` | `true` | include rear flexible steel ceiling-grid trolley power pole |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `retro` | bumper car style: retro, neon, or vintage |
| `-width width` |  | overall car width in meters (0 uses style default) |

## kiln meshcircustent

Generate procedural circus big-top, medieval tournament pavilion, and carnival sideshow tent GLBs.

```sh
kiln meshcircustent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `10` | tent footprint depth in meters (> 0; defaults per style when unset) |
| `-height height` | `8.5` | overall tent height to finial tip in meters (> 0; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm emissive marquee archway and string bulbs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for pennant flutter, rope sag, and prop variation |
| `-stripes stripes` | `16` | alternating canvas stripes count (6..36; defaults per style when unset) |
| `-style style` | `bigtop` | tent style: bigtop, pavilion, sideshow |
| `-width width` | `14` | tent footprint width in meters (> 0; defaults per style when unset) |

## kiln meshbandstand

Generate procedural park music bandstand, acoustic concert bandshell, and seaside promenade pavilion GLBs (victorian, shell, seaside).

```sh
kiln meshbandstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `8` | overall bandstand depth in meters (> 0) |
| `-height height` | `6.5` | overall bandstand height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm chandelier, stage footlights, and festoon concert lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-sides sides` | `8` | number of polygon sides for victorian or seaside pavilion (6..12) |
| `-steps steps` | `4` | number of front entry steps (2..8) |
| `-style style` | `victorian` | bandstand style: victorian, shell, or seaside |
| `-width width` | `8` | overall bandstand width in meters (> 0) |

## kiln meshshootinggallery

Generate procedural carnival midway shooting-gallery booth, Wild-West target range, and tactical indoor firing-lane GLBs.

```sh
kiln meshshootinggallery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | overall gallery depth in meters (1.2..10.0) |
| `-height height` | `2.9` | overall gallery height in meters (1.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive marquee bulbs, lanterns, and range spotlights |
| `-o file` |  | output GLB file (required) |
| `-rifles rifles` | `2` | number of gallery rifles or shooting bench stations (0..6) |
| `-seed seed` | `1` | deterministic PRNG seed for target and prop placement |
| `-style style` | `carnival` | shooting gallery style: carnival, western, or tactical |
| `-targets targets` | `6` | number of targets per track or rail (2..16) |
| `-width width` | `3.8` | overall gallery width in meters (1.5..12.0) |

## kiln meshdunktank

Generate procedural fairground dunk-tank booth GLBs (carnival, medieval, boardwalk).

```sh
kiln meshdunktank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2` | overall tank and booth depth in meters (1.0..6.0) |
| `-dropped` |  | pose the hinged drop-seat bench in its dropped position |
| `-height height` | `2.8` | overall booth height in meters (1.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for water ripples and prop placement |
| `-style style` | `carnival` | dunk tank style: carnival, medieval, or boardwalk |
| `-width width` | `3.2` | overall booth width in meters (1.5..8.0) |

## kiln meshcottoncandy

Generate procedural carnival cotton-candy cart, fairground candy-floss stall, and tabletop spun-sugar machine GLBs.

```sh
kiln meshcottoncandy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include pastel-striped canopy awning or marquee roof overhang |
| `-cones cones` | `6` | number of display cotton-candy cones or hanging bags (0..12) |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm emissive marquee bulbs and power indicator lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for spun-sugar fluff variation |
| `-style style` | `cart` | cotton-candy style: cart, stall, or tabletop |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln meshpuppetstage

Generate procedural street puppet theater booth, marionette proscenium stage, and kamishibai story theater GLBs.

```sh
kiln meshpuppetstage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curtain fraction` | `0.65` | curtain draw or folding door opening fraction in \[0, 1\] |
| `-depth depth` |  | theater footprint depth in meters (0 uses style default) |
| `-height height` |  | overall theater height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate stage footlight bulbs or storyteller lantern |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include puppet clapping sticks, marionette cross-bars, or hyoshigi clappers |
| `-seed seed` | `1` | deterministic PRNG seed for drapery and prop variation |
| `-style style` | `punch` | puppet theater style: punch, marionette, or kamishibai |
| `-width width` |  | theater footprint width in meters (0 uses style default) |

## kiln meshtheaterseat

Generate procedural cinema, gilded opera-house, and VIP recliner theater seating row GLBs.

```sh
kiln meshtheaterseat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | row footprint depth in meters (0 uses style default; 0.45..1.80) |
| `-folded` |  | fold flip-up seats upright (cinema/opera) or stow recliner footrests upright (recliner) |
| `-height height` |  | overall backrest height in meters (0 uses style default; 0.70..1.80) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seats seats` | `3` | number of seats in the row (1..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle upholstery and plaque variation |
| `-style style` | `cinema` | seating style: cinema, opera, or recliner |
| `-width width` |  | per-seat center-to-center width in meters (0 uses style default; 0.40..1.50) |

## kiln meshclapperboard

Generate procedural cinema slate clapperboard, digital timecode LED slate, vintage studio slate, and director stand GLBs.

```sh
kiln meshclapperboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth thickness` | `0.022` | board thickness in meters (0.008..0.080) |
| `-height height` | `0.26` | total slate height in meters (0.12..1.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.35` | clapper stick opening fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for timecode digits and prop placement |
| `-stand` | `true` | include tabletop display easel or studio stand and chalk/marker |
| `-style style` | `classic` | clapperboard style: classic, timecode, vintage, or director |
| `-width width` | `0.3` | slate board width in meters (0.15..1.20) |

## kiln meshstagecurtain

Generate procedural theater proscenium velvet stage curtain arch and footlights GLB.

```sh
kiln meshstagecurtain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | stage deck and apron depth in meters (0.8..20) |
| `-height height` | `5.4` | overall proscenium arch height in meters (2..30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate footlights and proscenium bulbs with warm emissive glow |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.45` | curtain parting open fraction in \[0, 1\] |
| `-pleats pleats` | `18` | vertical drapery pleats per curtain panel (4..48) |
| `-seed seed` | `1` | deterministic PRNG seed for drapery fold variation |
| `-style style` | `opera` | proscenium style: opera, cinema, or vaudeville |
| `-width width` | `8` | overall proscenium width in meters (2..40) |

## kiln meshballooncart

Generate procedural carnival, park, and festival helium balloon vendor cart GLBs.

```sh
kiln meshballooncart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balloons count` | `18` | floating balloon count (1 to 64) |
| `-depth depth` | `0.85` | cart depth in meters (0.4 to 3.0) |
| `-height height` | `2.2` | canopy height in meters (1.2 to 5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing marquee sign lights and illuminated LED balloons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for balloon placement and tilt |
| `-style style` | `carnival` | cart style: carnival, park, or festival |
| `-width width` | `1.4` | cart width in meters (0.5 to 4.0) |

## kiln meshboommic

Generate procedural film-set studio boom microphone stand, field recordist rig, and sound mixer cart GLBs.

```sh
kiln meshboommic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `18` | boom pole elevation angle in degrees \[-35, 70\] |
| `-depth depth` |  | base or cart depth in meters (0 uses style default) |
| `-height height` |  | stand column or cart height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive backlit VU meters, LCD display, and tally LEDs |
| `-o file` |  | output GLB file (required) |
| `-reach reach` |  | telescoping boom extension reach in meters (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for windscreen fuzz, cable coil, and fader positions |
| `-style style` | `studio` | boom mic rig style: studio, field, or soundcart |
| `-width width` |  | base or cart width in meters (0 uses style default) |

## kiln meshroundhouse

Generate procedural steam railway brick roundhouse, frontier timber engine house, and industrial diesel locomotive shed GLBs.

```sh
kiln meshroundhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `3` | number of locomotive stall bays (1 to 5) |
| `-depth depth` | `14` | stall bay radial depth in meters (6 to 40) |
| `-height height` | `7.2` | main eave wall height in meters (4 to 20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm doorway lantern and clerestory illumination |
| `-o file` |  | output GLB file (required) |
| `-open` |  | swing or roll stall doors open |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `brick` | roundhouse style: brick, timber, or industrial |
| `-width width` | `5.4` | single stall bay front width in meters (3 to 12) |

## kiln meshplatformbench

Generate procedural train station double-sided cast-iron & oak platform bench and canopy GLBs (victorian, canopy, modern).

```sh
kiln meshplatformbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `1.15` | double-sided footprint depth along Z in meters (0.7..2.2) |
| `-height meters` |  | overall structure height along Y in meters (0 uses style default; otherwise 0.9..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing overhead lamp, canopy lantern, or backlit timetable light |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle slat and hardware variation |
| `-slats slats` | `5` | number of slats per seat and per backrest (3..10) |
| `-style style` | `victorian` | platform bench style: victorian, canopy, or modern |
| `-width meters` | `2.4` | bench length along X in meters (1.2..6.0) |

## kiln mesholivepress

Generate procedural ancient Mediterranean stone mill and screw olive-oil press GLBs (roman, millstone, courtyard).

```sh
kiln mesholivepress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.6` | overall footprint depth in meters (0.5..20.0) |
| `-height height` | `2.2` | overall structure height in meters (0.5..20.0) |
| `-jars jars` | `2` | number of terracotta amphorae or oil collection jars (0..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press progress` | `0.5` | screw compression, lever angle, or millstone sweep progress (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic placement and detail variation |
| `-style style` | `roman` | olive press style: roman, millstone, or courtyard |
| `-width width` | `2.6` | overall footprint width in meters (0.5..20.0) |

## kiln meshpaddock

Generate procedural horse ranch paddock shelter, equestrian jump hurdle, and pasture hay feeder GLBs.

```sh
kiln meshpaddock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.6` | overall paddock section depth in meters (1.2..24.0) |
| `-gate` |  | swing the paddock entry gate open |
| `-height height` | `2.8` | overall shelter or roof height in meters (1.2..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rails rails` | `3` | number of horizontal fence rails (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, hay, and foliage variation |
| `-style style` | `shelter` | paddock style: shelter, jump, or feeder |
| `-width width` | `4.8` | overall paddock section width in meters (1.2..24.0) |

## kiln meshglassblower

Generate procedural artisan glassblowing glory-hole furnace, marver bench, and blowpipe rack GLBs (studio, venetian, bench).

```sh
kiln meshglassblower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target footprint depth in meters (0 uses style default; otherwise 0.4..12.0) |
| `-height height` |  | target overall height in meters (0 uses style default; otherwise 0.4..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing molten furnace chamber and hot glass gathers |
| `-o file` |  | output GLB file (required) |
| `-pipes count` | `3` | number of steel blowpipes on rack/rest count (0..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle vessel and prop variation |
| `-style style` | `studio` | glassblowing station style: studio, venetian, or bench |
| `-width width` |  | target footprint width in meters (0 uses style default; otherwise 0.4..12.0) |

## kiln meshgrandfatherclock

Generate procedural longcase pendulum grandfather clock GLBs with chime weights and moonphase dial (colonial, gothic, modern).

```sh
kiln meshgrandfatherclock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.34` | cabinet depth in meters (0.15..1.5) |
| `-height height` | `2.15` | overall height in meters (0.8..5.0) |
| `-hour hour` | `10` | clock hour hand position (0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm backlit dial and interior cabinet glow |
| `-minute minute` | `10` | clock minute hand position (0..60) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weight heights and moonphase angle |
| `-style style` | `colonial` | grandfather clock style: colonial, gothic, or modern |
| `-swing swing` | `0.25` | pendulum swing deflection (-1..1) |
| `-width width` | `0.56` | cabinet width in meters (0.25..2.0) |

## kiln meshpotterykiln

Generate procedural pottery kiln GLBs (beehive brick bottle kiln, anagama wood-fired tunnel kiln, electric studio kiln).

```sh
kiln meshpotterykiln [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall kiln depth in meters (0 uses style default; 0.2..30.0) |
| `-height height` |  | overall kiln height in meters (0 uses style default; 0.2..30.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing firebox embers, heat coils, and pyrometer readout |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open kiln door or lid to reveal interior shelves and ceramic vessels |
| `-seed seed` | `1` | deterministic PRNG seed for pottery and firewood variation |
| `-style style` | `beehive` | kiln style: beehive, anagama, or electric |
| `-width width` |  | overall kiln width in meters (0 uses style default; 0.2..30.0) |

## kiln meshbirdcage

Generate procedural birdcage and aviary prop GLBs (victorian, bamboo, aviary).

```sh
kiln meshbirdcage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bars bars` |  | vertical cage bars count (0 uses style default) |
| `-height height` |  | total height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open the cage door or raise the sliding gate |
| `-radius radius` |  | cage radius in meters (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle procedural variation |
| `-style style` | `victorian` | birdcage style: victorian, bamboo, or aviary |

## kiln meshgreenhousebench

Generate procedural botanical greenhouse potting and seedling bench GLBs (potting, nursery, victorian).

```sh
kiln meshgreenhousebench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | bench depth in meters (0.4..2.0) |
| `-height height` | `0.85` | work surface height in meters (0.5..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include overhead LED grow-light bar with warm illumination |
| `-o file` |  | output GLB file (required) |
| `-pots int` | `6` | number of clay pots or planters (0..24) |
| `-seed seed` | `1` | deterministic PRNG seed for pot, foliage, and prop variation |
| `-style style` | `potting` | greenhouse bench style: potting, nursery, or victorian |
| `-width width` | `1.6` | bench width in meters (0.6..4.0) |

## kiln meshsunbed

Generate procedural beach resort and poolside sun lounger, cushion, and side table GLBs (teak, resort, cabana).

```sh
kiln meshsunbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.05` | lounger depth / length in meters (> 0) |
| `-height height` | `0.34` | seat frame height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-recline angle` | `32` | backrest recline angle in degrees (0..75) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-style style` | `teak` | sunbed style: teak, resort, or cabana |
| `-towel` | `true` | include draped striped beach towel and chilled side drink prop |
| `-width width` | `0.78` | lounger width in meters (> 0) |

## kiln meshseedcabinet

Generate procedural apothecary, botanical, and general-store seed & herb specimen cabinet GLBs.

```sh
kiln meshseedcabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` |  | drawer or bin columns (0 uses style default) |
| `-depth depth` |  | cabinet depth in meters (0 uses style default) |
| `-height height` |  | cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` | `3` | number of drawers pulled partly open |
| `-rows rows` |  | drawer rows (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for drawer and prop variation |
| `-style style` | `apothecary` | cabinet style: apothecary, botanical, or generalstore |
| `-width width` |  | cabinet width in meters (0 uses style default) |

## kiln meshdisplayrack

Generate procedural retail display rack GLBs (spinner, gondola, boutique).

```sh
kiln meshdisplayrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | rack depth in meters (0 uses style default; otherwise 0.25..5.0) |
| `-height height` |  | rack height in meters (0 uses style default; otherwise 0.25..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable backlit header sign and under-shelf or spotlight illumination |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for merchandise layout and color variation |
| `-stocked` | `true` | populate rack with colorful merchandise items |
| `-style style` | `spinner` | display rack style: spinner, gondola, or boutique |
| `-tiers tiers` | `4` | number of shelf or pocket tiers (2..8) |
| `-width width` |  | rack width in meters (0 uses style default; otherwise 0.25..5.0) |

## kiln meshbeekeeping

Generate procedural beekeeping apiary, Langstroth hive, straw skep, and harvest table GLBs.

```sh
kiln meshbeekeeping [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.9` | assembly depth in meters (> 0) |
| `-height height` | `1.25` | reference assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open` |  | prop hive lid open to reveal golden honeycomb frames |
| `-seed seed` | `1` | deterministic PRNG seed for prop and color variation |
| `-style style` | `apiary` | beekeeping style: apiary, skep, or harvest |
| `-supers boxes` | `2` | number of stacked hive super boxes (1..5) |
| `-width width` | `1.6` | assembly width in meters (> 0) |

## kiln meshboilermachine

Generate procedural industrial and steampunk riveted iron steam boiler GLBs with pressure gauges, valves, and furnace piping (horizontal, vertical, steampunk).

```sh
kiln meshboilermachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target overall depth in meters (0 = style default) |
| `-height meters` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing firebox coal grate and backlit pressure gauges |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for coal bed, gauge needles, and valve angles |
| `-style style` | `horizontal` | boiler style: horizontal, vertical, or steampunk |
| `-valves int` | `3` | number of handwheel valve assemblies (0..8) |
| `-width meters` |  | target overall width in meters (0 = style default) |

## kiln meshforgehearth

Generate procedural blacksmith forge hearth, leather bellows, and quench barrel GLBs (medieval, dwarven, portable).

```sh
kiln meshforgehearth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bellows` | `true` | include side bellows or centrifugal blower assembly |
| `-depth depth` | `1.2` | hearth body depth in meters (0.5..4.5) |
| `-height height` | `2.8` | total chimney height in meters (1.0..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing forge coals and red-hot steel blade blank |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and coal variation |
| `-style style` | `medieval` | forge hearth style: medieval, dwarven, or portable |
| `-width width` | `1.8` | hearth body width in meters (0.6..6.0) |

## kiln meshpipeorgan

Generate procedural cathedral, baroque, and haunted-manor pipe organ GLBs with multi-tier flue pipes, console manuals, drawstops, and pedalboard.

```sh
kiln meshpipeorgan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.2` | overall organ case depth in meters (0.5..30) |
| `-height height` | `6.4` | overall organ case height in meters (0.5..30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm glowing music-desk lamps and candelabra sconces |
| `-manuals manuals` | `3` | number of stacked keyboard manuals (1..4) |
| `-o file` |  | output GLB file (required) |
| `-pipes pipes` | `35` | number of facade flue pipes (9..81) |
| `-seed seed` | `1` | deterministic PRNG seed for drawstop registration and pipe variation |
| `-style style` | `cathedral` | organ style: cathedral, baroque, or manor |
| `-width width` | `4.8` | overall organ case width in meters (0.5..30) |

## kiln meshprintingpress

Generate procedural printing press GLBs (gutenberg wooden screw press, albion iron hand press, rotary newspaper press).

```sh
kiln meshprintingpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | overall press depth along Z in meters (> 0) |
| `-height height` | `2.1` | overall press height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press phase` | `0.25` | platen/lever stroke or cylinder cycle phase (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for sheet jitter and type layout |
| `-sheets sheets` | `12` | number of stacked printed broadsheet sheets (0..64) |
| `-style style` | `gutenberg` | printing press style: gutenberg, albion, or rotary |
| `-width width` | `1.4` | overall press width along X in meters (> 0) |

## kiln meshharpsichord

Generate procedural Baroque wing-shaped harpsichord GLBs (french, flemish, spinet) with propped lid, manuals, strings, and bench.

```sh
kiln meshharpsichord [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include matching upholstered player's bench |
| `-depth depth` |  | overall case depth from keyboard to tail in meters (0 uses style default) |
| `-height height` |  | closed case rim height above floor in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manuals manuals` | `2` | number of keyboard manuals (1 or 2) |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.72` | hinged lid prop open fraction in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for ornamental and finish variation |
| `-style style` | `french` | harpsichord style: french, flemish, or spinet |
| `-width width` |  | keyboard-end case width in meters (0 uses style default) |

## kiln meshbowlinglane

Generate procedural bowling alley lane, ball return, pin deck, and pinsetter masking unit GLBs (retro, cosmic, vintage).

```sh
kiln meshbowlinglane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `4` | number of bowling balls on the return rack (0..8) |
| `-depth depth` | `8.5` | lane section depth from approach to pinsetter back wall in meters (> 0) |
| `-height height` | `2.4` | overhead masking unit and scoring console height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable backlit masking unit, neon gutter strips, foul light, and scoring monitor glow |
| `-o file` |  | output GLB file (required) |
| `-pins pins` | `10` | number of standing ten-pin bowling pins in triangle rack (0..10) |
| `-seed seed` | `1` | deterministic PRNG seed for bowling ball colors and subtle pin placement variation |
| `-style style` | `retro` | bowling alley style: retro, cosmic, or vintage |
| `-width width` | `2` | total lane bay width including gutters and ball return in meters (> 0) |

## kiln meshbasketballhoop

Generate procedural basketball hoop GLBs (street gooseneck park goal, pro acrylic arena stanchion, and portable driveway hoop).

```sh
kiln meshbasketballhoop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | stanchion and overhang depth in meters (> 0) |
| `-height height` | `3.05` | rim height above ground in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red LED shot-clock and backboard buzzer border |
| `-net` | `true` | include hanging woven nylon or metallic chain-link net |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for net sway and detail variation |
| `-style style` | `street` | hoop style: street, arena, or driveway |
| `-width width` | `1.83` | backboard reference width in meters (> 0) |

## kiln meshbookbindery

Generate procedural artisan bookbinding standing press, sewing frame, guillotine cutter, and leather-bound folio GLBs (press, sewing, workshop).

```sh
kiln meshbookbindery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-books books` | `5` | number of stacked/clamped books or parchment signatures (1..24) |
| `-depth depth` | `0.72` | workbench depth in meters (0.35..2.5) |
| `-height height` | `0.84` | workbench tabletop height in meters (0.35..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press amount` | `0.65` | screw/platen compression amount (0.0 open .. 1.0 compressed) |
| `-seed seed` | `1` | deterministic PRNG seed for folio stacking and tool micro-variation |
| `-style style` | `press` | bookbindery style: press, sewing, or workshop |
| `-width width` | `1.25` | workbench width in meters (0.45..4.0) |

## kiln meshboxingring

Generate procedural boxing ring GLBs with corner posts, turnbuckles, tension ropes, canvas mat, steps, stools, and bell (championship, gym, vintage).

```sh
kiln meshboxingring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | outer platform depth in meters (0 uses style default; 3.0..12.0) |
| `-height height` |  | canvas platform height in meters (0 uses style default; 0.25..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ropes strands` | `4` | number of tension rope strands per side (2..5) |
| `-seed seed` | `1` | deterministic PRNG seed for canvas ripple, skirt pleats, and prop placement |
| `-steps` | `true` | include corner entry stairs |
| `-stools` | `true` | include corner fighter stools, bucket, and brass ringside bell |
| `-style style` | `championship` | boxing ring style: championship, gym, or vintage |
| `-width width` |  | outer platform width in meters (0 uses style default; 3.0..12.0) |

## kiln meshskatepark

Generate procedural modular skatepark obstacle GLBs (quarterpipe, funbox, plaza).

```sh
kiln meshskatepark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | overall obstacle depth along Z in meters (> 0) |
| `-height height` | `1.2` | overall obstacle height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | include galvanized steel grind rails and safety guardrails |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `16` | curve smoothness segments for transitions and round steel pipes (6..48) |
| `-style style` | `quarterpipe` | skatepark obstacle style: quarterpipe, funbox, or plaza |
| `-width width` | `3.6` | overall obstacle width along X in meters (> 0) |

## kiln meshlifeguardchair

Generate procedural beachfront timber lifeguard chair, poolside stainless stand, and baywatch observation tower GLBs.

```sh
kiln meshlifeguardchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (> 0; 0 uses style default) |
| `-gear` | `true` | include hanging life-ring and rescue buoy or paddleboard |
| `-height height` |  | reference chair or tower height in meters (> 0; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gear angle and flag wave variation |
| `-style style` | `beach` | lifeguard chair style: beach, pool, or tower |
| `-umbrella` | `true` | include sun umbrella or shade canopy |
| `-width width` |  | overall chair or deck width in meters (> 0; 0 uses style default) |

## kiln meshsurfboardrack

Generate procedural surfboard display rack GLBs (shack, bamboo, horizontal).

```sh
kiln meshsurfboardrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boards count` | `4` | surfboard count held in rack (1..8) |
| `-depth depth` | `0.78` | overall rack depth in meters (0.35..3.0) |
| `-height height` | `1.95` | overall rack height in meters (0.9..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for board colors, lengths, and subtle variation |
| `-style style` | `shack` | rack style: shack, bamboo, or horizontal |
| `-width width` | `1.85` | overall rack width in meters (0.6..6.0) |

## kiln meshweightbench

Generate procedural gym weight bench, incline FID bench, and power cage GLBs with barbells and weight plates.

```sh
kiln meshweightbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bench or cage depth in meters (0 uses style default) |
| `-height height` |  | overall upright or frame height in meters (0 uses style default) |
| `-incline incline` |  | backrest incline angle in degrees (0..75; defaults to 35 for incline style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plates plates` | `3` | weight plates per side of the barbell (0..5) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop orientation variation |
| `-style style` | `olympic` | bench style: olympic, incline, or cage |
| `-width width` |  | overall frame width in meters (0 uses style default) |

## kiln meshkayakrack

Generate procedural lakeside kayak and canoe storage rack GLBs with hulls, paddles, and life-vest hooks (lakeside, marina, canoe).

```sh
kiln meshkayakrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.1` | overall rack depth in meters (> 0) |
| `-height height` | `2.1` | overall rack height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-paddles` | `true` | include leaning kayak or canoe paddles |
| `-seed seed` | `1` | deterministic PRNG seed for hull palette and prop variation |
| `-style style` | `lakeside` | kayak rack style: lakeside, marina, or canoe |
| `-tiers tiers` | `3` | number of vertical storage tiers (1..4) |
| `-width width` | `2.4` | overall rack width in meters (> 0) |

## kiln meshgolfcart

Generate procedural electric golf cart, utility maintenance buggy, and 4-seater resort shuttle GLBs.

```sh
kiln meshgolfcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall cart depth (length) in meters (0 uses style default) |
| `-height height` |  | overall cart height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, and utility roof beacon |
| `-o file` |  | output GLB file (required) |
| `-roof` | `true` | include canopy roof, struts, and split windshield |
| `-seed seed` | `1` | deterministic PRNG seed for club angles and minor wear variation |
| `-style style` | `course` | golf cart style: course, utility, or shuttle |
| `-width width` |  | overall cart width in meters (0 uses style default) |

## kiln meshclimbingframe

Generate procedural playground climbing frame GLBs (dome, monkeybars, tower).

```sh
kiln meshclimbingframe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | overall footprint depth in meters (> 0) |
| `-height height` | `2.2` | overall structure height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rungs rungs` | `8` | number of ladder, monkey-bar, or climbing-net rungs (3..24) |
| `-seed seed` | `1` | deterministic PRNG seed for color and hold placement variation |
| `-style style` | `dome` | climbing frame style: dome, monkeybars, or tower |
| `-width width` | `3.2` | overall footprint width in meters (> 0) |

## kiln meshslideset

Generate procedural playground and poolside slide GLBs (classic, spiral, water).

```sh
kiln meshslideset [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.8` | overall slide footprint depth in meters (> 0) |
| `-height height` | `2.6` | overall slide height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for color and structural variation |
| `-steps steps` | `7` | number of ladder or stair steps (3..20) |
| `-style style` | `classic` | slide style: classic, spiral, or water |
| `-waves waves` | `2` | chute wave undulations or spiral coil waves (1..8) |
| `-width width` | `1.6` | overall slide footprint width in meters (> 0) |

## kiln meshswingframe

Generate procedural playground steel A-frame swing set, garden timber porch swing arbor, and rustic tire-swing stand GLBs (park, porch, tire).

```sh
kiln meshswingframe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2` | overall A-frame base depth in meters (> 0) |
| `-height height` | `2.5` | overall frame height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seats seats` | `2` | number of swing seats for park style (1..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `park` | swing frame style: park, porch, or tire |
| `-swing angle` |  | swing deflection angle in degrees (-30..30) |
| `-width width` | `3.2` | overall frame span width in meters (> 0) |

## kiln meshhotairballoon

Generate procedural vintage striped, Montgolfier ornamental, and steampunk explorer hot-air balloon GLBs.

```sh
kiln meshhotairballoon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `10` | overall envelope depth along Z in meters (> 0) |
| `-gores gores` | `16` | vertical envelope gores count (8..24) |
| `-height height` | `15` | overall balloon height from gondola skids to crown in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing propane burner flame jet and warm throat illumination |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sandbag sway and trim variation |
| `-style style` | `classic` | balloon style: classic, montgolfier, or steampunk |
| `-width width` | `10` | overall envelope width along X in meters (> 0) |

## kiln meshclockworkorrery

Generate procedural Renaissance and steampunk brass mechanical planetary orrery GLBs (grand, armillary, arcane).

```sh
kiln meshclockworkorrery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | overall orrery depth in meters (> 0) |
| `-height height` | `1.45` | overall orrery height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the central solar sphere and arcane accents |
| `-o file` |  | output GLB file (required) |
| `-phase angle` |  | orbital phase angle in degrees |
| `-planets bodies` | `6` | number of orbiting planetary bodies (3..8) |
| `-seed seed` | `1` | deterministic PRNG seed for orbital spacing and gear orientation |
| `-style style` | `grand` | orrery style: grand, armillary, or arcane |
| `-width width` | `1.2` | overall orrery width in meters (> 0) |

## kiln meshobservatorydome

Generate procedural astronomical observatory slit dome, telescope, and tower GLBs (classic, modern, steampunk).

```sh
kiln meshobservatorydome [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `8` | overall observatory footprint depth in meters (> 0) |
| `-elev elevation` | `42` | telescope elevation angle in degrees (15..75) |
| `-height height` | `10` | overall observatory height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing interior observatory console, windows, and warning beacon |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.65` | dome slit shutter opening fraction (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and weathering variation |
| `-style style` | `classic` | observatory style: classic, modern, or steampunk |
| `-width width` | `8` | overall observatory footprint width in meters (> 0) |

## kiln meshseismograph

Generate procedural vintage rotating-drum seismograph, glass-cased observatory barograph, and field geophone station GLBs.

```sh
kiln meshseismograph [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall assembly depth in meters (0 = style default) |
| `-height height` |  | overall assembly height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive calibration lamp, status LEDs, or digital waveform display |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for seismogram waveform phase and detail variation |
| `-style style` | `vintage` | seismograph style: vintage, cased, or field |
| `-tremor amplitude` | `0.35` | seismic tremor amplitude (0.0..1.0) controlling stylus deflection and waveform spikes |
| `-width width` |  | overall assembly width in meters (0 = style default) |

## kiln meshmerrygoround

Generate procedural playground steel roundabout, inclusive seated spinner, and vintage park mini-carousel platform GLBs.

```sh
kiln meshmerrygoround [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bars count` | `6` | radial handrail or grab pole count (3..8) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.6..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | circular deck radius in meters (0 uses style default; 0.6..5.0) |
| `-seed seed` | `1` | deterministic PRNG seed for pie-slice color & detail variation |
| `-spin angle` |  | spinning deck rotation angle in degrees (-360..360) |
| `-style style` | `classic` | merry-go-round style: classic, seated, or fairground |

## kiln meshfishingboat

Generate procedural commercial fishing trawler, lobster boat, and wooden rowing dory GLBs.

```sh
kiln meshfishingboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length depth in meters (0 uses style default; 1.5..40.0) |
| `-gear` | `true` | include deck fishing gear (crates, net reel/traps, buoys, and ropes) |
| `-height height` |  | overall mast/cabin height in meters (0 uses style default; 0.5..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing wheelhouse windows, deck lamps, and navigation mast lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck gear layout and minor variations |
| `-style style` | `trawler` | fishing boat style: trawler, lobster, or dory |
| `-width width` |  | overall beam width in meters (0 uses style default; 1.0..20.0) |

## kiln meshseesaw

Generate procedural playground classic plank teeter-totter, spring-mounted rocker seesaw, and 4-seat quad park seesaw GLBs.

```sh
kiln meshseesaw [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.3..4.0) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.4..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for color and detail variation |
| `-style style` | `classic` | seesaw style: classic, spring, or quad |
| `-tilt angle` | `10` | beam tilt angle in degrees (-20..20) |
| `-width width` |  | target overall width along beam axis in meters (0 uses style default; 1.0..8.0) |

## kiln meshcatamaran

Generate procedural sailing catamaran GLBs (beach, cruiser, polynesian).

```sh
kiln meshcatamaran [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length depth in meters (0 uses style default; or 2.0..60.0) |
| `-height height` |  | overall mast height in meters (0 uses style default; or 1.5..45.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rudders angle` |  | twin rudder steering angle in degrees (-30..30) |
| `-sails` | `true` | hoist full mainsail and jib (false for bare mast and spars) |
| `-seed seed` | `1` | deterministic PRNG seed for sail stripes, rigging, and deck details |
| `-style style` | `beach` | catamaran style: beach, cruiser, or polynesian |
| `-width width` |  | overall beam width in meters (0 uses style default; or 1.0..40.0) |

## kiln meshcampchair

Generate procedural folding canvas camp chair, wooden director's chair, and Adirondack firepit chair GLBs.

```sh
kiln meshcampchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.15..3.0) |
| `-folded` |  | generate collapsed stowed transport state instead of deployed |
| `-height height` |  | target overall height in meters (0 uses style default; 0.4..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mug` | `true` | include enamel camp mug in cupholder or on armrest |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fabric and enamel color variation |
| `-style style` | `folding` | camp chair style: folding, director, or adirondack |
| `-width width` |  | target overall width in meters (0 uses style default; 0.15..3.0) |

## kiln meshplanetarium

Generate procedural Zeiss twin-sphere planetarium projector, single-ball optical starball, and sci-fi holodome star-projector GLBs.

```sh
kiln meshplanetarium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.4` | overall footprint depth in meters (0.40..20) |
| `-height height` | `3.2` | overall projector height in meters (0.40..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing optical star-projector apertures and console displays |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical variation |
| `-style style` | `zeiss` | planetarium projector style: zeiss, compact, or scifi |
| `-tilt tilt` | `35` | latitude gimbal tilt angle in degrees (0..90) |
| `-width width` | `2.4` | overall footprint width in meters (0.40..20) |

## kiln meshsandbox

Generate procedural playground timber sandbox, shaded canopy sandpit, and pirate-boat sandbox GLBs.

```sh
kiln meshsandbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead striped canvas sun-shade canopy |
| `-depth depth` | `2.1` | overall sandbox depth in meters (0.80..12) |
| `-height height` | `1.85` | overall canopy or mast height in meters (0.25..6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sand mounds and toy placement |
| `-style style` | `canopy` | sandbox style: canopy, octagon, or boat |
| `-toys` | `true` | include sculpted sandcastle, plastic bucket, shovel, rake, and dump truck |
| `-width width` | `2.1` | overall sandbox width in meters (0.80..12) |

## kiln meshhydroplane

Generate procedural twin-float bush seaplane, racing hydroplane boat, and amphibious flying boat GLBs (floatplane, racer, flyingboat).

```sh
kiln meshhydroplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `7.8` | overall fuselage or hull depth in meters (1.5..40.0) |
| `-height height` | `2.9` | overall aircraft height in meters (0.8..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate wingtip navigation lights and nose landing lamp |
| `-o file` |  | output GLB file (required) |
| `-prop angle` |  | propeller blade rotation angle in degrees |
| `-seed seed` | `1` | deterministic PRNG seed for panel and livery variation |
| `-style style` | `floatplane` | hydroplane style: floatplane, racer, or flyingboat |
| `-width width` | `9.6` | overall wingspan or beam width in meters (1.5..40.0) |

## kiln meshsubmersible

Generate procedural deep-sea research submersible, vintage bathysphere, and ROV exploration pod GLBs (research, bathysphere, rover).

```sh
kiln meshsubmersible [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms` | `true` | deploy twin articulated hydraulic manipulator arms |
| `-depth depth` | `4.6` | overall hull length depth in meters (1.2..16.0) |
| `-height height` | `2.4` | overall hull height in meters (1.0..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing underwater LED floodlights and interior cabin glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and arm pose variation |
| `-style style` | `research` | submersible style: research, bathysphere, or rover |
| `-width width` | `2.6` | overall hull beam width in meters (1.0..12.0) |

## kiln meshbiplane

Generate procedural biplane aircraft GLBs (fighter, stunt, duster).

```sh
kiln meshbiplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | fuselage length depth in meters (0 = style default, or 3.5..14.0) |
| `-height height` |  | overall height in meters (0 = style default, or 1.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-prop degrees` | `22` | propeller rotation degrees |
| `-seed seed` | `1` | deterministic PRNG seed for livery and detail variation |
| `-style style` | `fighter` | biplane style: fighter, stunt, or duster |
| `-width width` |  | wingspan width in meters (0 = style default, or 4.0..18.0) |

## kiln meshairboat

Generate procedural Everglades swamp fan-propeller airboat, search-and-rescue patrol airboat, and bayou tour airboat GLBs.

```sh
kiln meshairboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `5.6` | overall hull length in meters (3.2..12.0) |
| `-height height` | `2.4` | overall height to fan cage or canopy top in meters (1.6..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bow LED floodlights and roof strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-rudders angle` |  | twin air-rudder steering angle in degrees (-30..30) |
| `-seed seed` | `1` | deterministic PRNG seed for propeller phase and deck variation |
| `-style style` | `swamp` | airboat style: swamp, rescue, or tour |
| `-width width` | `2.5` | hull beam width in meters (1.4..6.0) |

## kiln meshspeedboat

Generate procedural speedboat GLBs (runabout, racer, patrol).

```sh
kiln meshspeedboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull depth length in meters (0 = style default, or 3.0..16.0) |
| `-engines count` |  | transom outboard/stern drive count (0 = style default, or 1..3) |
| `-height height` |  | overall speedboat height in meters (0 = style default, or 0.9..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bow navigation lights, helm gauges, and patrol strobe |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and instrument variation |
| `-style style` | `runabout` | speedboat style: runabout, racer, or patrol |
| `-width width` |  | hull beam width in meters (0 = style default, or 1.2..5.0) |

## kiln meshlifeboat

Generate procedural SOLAS enclosed lifeboats, classic clinker wooden ocean-liner lifeboats, and inflatable rescue rafts as GLBs (solas, wooden, raft).

```sh
kiln meshlifeboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chocks` | `true` | include steel or timber deck support cradle chocks |
| `-depth depth` |  | hull length depth along Z in meters (0 uses style default) |
| `-height height` |  | overall vessel height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing top SOS distress strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull, rope, and detail variation |
| `-style style` | `solas` | lifeboat style: solas, wooden, or raft |
| `-width width` |  | hull beam width along X in meters (0 uses style default) |

## kiln meshzeppelinhangar

Generate procedural zeppelin airship hangar GLBs (airdock, barn, steampunk).

```sh
kiln meshzeppelinhangar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `72` | overall hangar bay depth in meters (24.0..260.0) |
| `-height height` | `26` | overall hangar arch or ridge height in meters (10.0..80.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing rooftop aviation warning beacons and warm interior bay lights |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | hangar door opening fraction in \[0.0, 1.0\] (0 = sealed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for structural bay and fixture variation |
| `-style style` | `airdock` | zeppelin hangar style: airdock, barn, or steampunk |
| `-width width` | `36` | overall hangar span width in meters (14.0..120.0) |

## kiln meshdumptruck

Generate procedural heavy construction dump truck, open-pit mining haul truck, and articulated off-road dumper GLBs.

```sh
kiln meshdumptruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck depth (length) in meters (0 uses style default) |
| `-height height` |  | overall truck height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive headlights, taillights, and amber roof warning beacon |
| `-loaded` |  | include mounded gravel or ore cargo fill inside the dump bed |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo mound and surface variation |
| `-style style` | `construction` | dump truck style: construction, mining, or articulated |
| `-tip tip` |  | hydraulic dump-bed tip ratio (0.0 flat to 1.0 full dump) |
| `-width width` |  | overall truck width in meters (0 uses style default) |

## kiln meshcementmixer

Generate procedural concrete mixer truck, portable construction-site drum mixer, and towable trailer mortar mixer GLBs.

```sh
kiln meshcementmixer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chute angle` |  | rear discharge chute swing angle in degrees (-45..45) |
| `-depth depth` |  | overall mixer depth (length) in meters (0 uses style default) |
| `-height height` |  | overall mixer height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit glowing headlights, taillights, and amber roof strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for paint and detail variation |
| `-spin angle` |  | mixing drum rotation angle in degrees |
| `-style style` | `truck` | cement mixer style: truck, portable, or trailer |
| `-width width` |  | overall mixer width in meters (0 uses style default) |

## kiln meshcranetruck

Generate procedural mobile hydraulic crane truck, utility bucket cherry-picker truck, and heavy wrecker tow crane GLBs (mobile, utility, wrecker).

```sh
kiln meshcranetruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck depth (length) in meters (0 uses style default) |
| `-elev angle` | `38` | boom elevation angle in degrees (10..75) |
| `-height height` |  | overall cab/chassis reference height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights and amber warning beacons |
| `-o file` |  | output GLB file (required) |
| `-outriggers` | `true` | extend stabilizing outrigger legs and ground pads |
| `-seed seed` | `1` | deterministic PRNG seed for panel and wheel micro-detail |
| `-slew angle` |  | turret slewing angle in degrees (-180..180) |
| `-style style` | `mobile` | crane truck style: mobile, utility, or wrecker |
| `-width width` |  | overall chassis width in meters (0 uses style default) |

## kiln meshroadroller

Generate procedural vibratory compactor road roller, tandem double-drum roller, and Victorian steamroller GLBs.

```sh
kiln meshroadroller [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target length/depth in meters (0 uses style default) |
| `-height meters` |  | target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing work floodlights and amber warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bolts, tread lugs, and trim variation |
| `-steer angle` |  | articulated steering angle in degrees (-30 to 30) |
| `-style style` | `compactor` | road roller style: compactor, tandem, or steamroller |
| `-width meters` |  | target width in meters (0 uses style default) |

## kiln meshcombine

Generate procedural agricultural grain combine harvester, corn-head harvester, and tracked hillside combine GLBs.

```sh
kiln meshcombine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auger` |  | swing the side grain unloading auger pipe outward |
| `-depth depth` |  | overall depth along Z in meters (0 uses style default) |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate cab roof work floodlights and amber warning beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for grain mound and detail variation |
| `-style style` | `grain` | combine harvester style: grain, corn, or tracked |
| `-width width` |  | overall width along X in meters (0 uses style default) |

## kiln meshplow

Generate procedural moldboard walking plow, tractor furrow plow, and hydraulic V-blade snowplow GLBs.

```sh
kiln meshplow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | blade or vee sweep angle in degrees in \[-30, 30\] |
| `-blades count` | `3` | furrow bottom count for tractor style in \[2, 5\] |
| `-depth depth` |  | overall depth in meters (0 = style default; otherwise in \[0.6, 12.0\]) |
| `-height height` |  | overall height in meters (0 = style default; otherwise in \[0.4, 4.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and detail variation |
| `-style style` | `moldboard` | plow style: moldboard, tractor, or snowplow |
| `-width width` |  | overall width in meters (0 = style default; otherwise in \[0.4, 8.0\]) |

## kiln meshschoolbus

Generate procedural yellow conventional, flat-nose transit, and short school bus GLBs.

```sh
kiln meshschoolbus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall vehicle length depth in meters (0 = style default; otherwise in \[3.5, 22.0\]) |
| `-height height` |  | overall roof height in meters (0 = style default; otherwise in \[2.0, 6.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, taillights, and flashing red/amber roof warning lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for window sash offsets, roof vents, and trim details |
| `-stop` |  | swing out driver-side octagonal STOP sign arm and front yellow crossing gate arm |
| `-style style` | `classic` | school bus style: classic, transit, or short |
| `-width width` |  | overall body width in meters (0 = style default; otherwise in \[1.6, 6.0\]) |

## kiln meshcitybus

Generate procedural low-floor municipal transit bus, London double-decker bus, and intercity highway coach GLBs.

```sh
kiln meshcitybus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` |  | overall bus length in meters (0 uses style default; else in \[6.0, 20.0\]) |
| `-doors` |  | slide or fold curbside passenger doors open |
| `-height height` |  | overall bus height in meters (0 uses style default; else in \[2.2, 6.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, rear brake lights, and amber LED route destination board |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for route LED matrix, vents, and trim details |
| `-style style` | `transit` | city bus style: transit, doubledecker, or coach |
| `-width width` |  | overall bus width in meters (0 uses style default; else in \[1.8, 4.0\]) |

## kiln meshgarbagetruck

Generate procedural municipal garbage truck GLBs (rearloader, frontloader, sideloader).

```sh
kiln meshgarbagetruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` |  | deploy/lift rear hopper blade, front forks, or side grabber arm |
| `-depth length` |  | truck length along Z in meters (0 uses style default: 9.20 rearloader, 9.80 frontloader, 8.60 sideloader) |
| `-height height` |  | truck height in meters (0 uses style default: 3.35 rearloader, 3.65 frontloader, 3.25 sideloader) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and amber roof strobe beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for trim, beacon, and equipment detail variation |
| `-style style` | `rearloader` | garbage truck style: rearloader, frontloader, or sideloader |
| `-width width` |  | truck width in meters (0 uses style default: 2.55 rearloader, 2.60 frontloader, 2.50 sideloader) |

## kiln meshtowtruck

Generate procedural flatbed rollback car-carrier, hook-and-chain A-frame wrecker, and wheel-lift repo tow truck GLBs (rollback, wrecker, wheellift).

```sh
kiln meshtowtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deploy deployment` |  | bed tilt, boom lift, or wheel-lift stinger deployment fraction in \[0, 1\] |
| `-depth depth` |  | overall Z-axis depth in meters (0 uses style default) |
| `-height height` |  | overall Y-axis height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, and rooftop amber LED lightbar |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `rollback` | tow truck style: rollback, wrecker, or wheellift |
| `-width width` |  | overall X-axis width in meters (0 uses style default) |

## kiln meshicecreamtruck

Generate procedural neighborhood musical ice-cream van, vintage gelato step-van, and boardwalk soft-serve truck GLBs (retro, gelato, beach).

```sh
kiln meshicecreamtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck body depth (length) in meters (0 uses style default) |
| `-height height` |  | overall truck body height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing roof sign, serving counter lights, and headlights |
| `-o file` |  | output GLB file (required) |
| `-open` | `true` | deploy striped awning, flip-down serving counter, and open serving window |
| `-seed seed` | `1` | deterministic PRNG seed for menu tiles and counter props |
| `-style style` | `retro` | ice-cream truck style: retro, gelato, or beach |
| `-width width` |  | overall truck body width in meters (0 uses style default) |

## kiln meshmailtruck

Generate procedural Grumman LLV postal mail truck, European royal-post panel van, and vintage parcel delivery van GLBs.

```sh
kiln meshmailtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | vehicle body length/depth in meters (0 uses style default) |
| `-height height` |  | vehicle total height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing headlights, red taillights, and amber roof beacon |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open curbside sliding door and rear cargo door to reveal mail trays and parcels |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and parcel layout |
| `-style style` | `llv` | mail truck style: llv, royal, or vintage |
| `-width width` |  | vehicle body width in meters (0 uses style default) |

## kiln meshdeliveryvan

Generate procedural commercial delivery van GLBs (courier, box, camper).

```sh
kiln meshdeliveryvan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | optional target depth along Z in meters (0 uses style default) |
| `-height meters` |  | optional target height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing LED headlights, taillights, and roof clearance marker lights |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open rear barn doors, sliding side door, awning, or hydraulic liftgate to expose cargo |
| `-seed seed` | `1` | deterministic PRNG seed for parcel stack layout and wheel tread phase |
| `-style style` | `courier` | delivery van style: courier (high-roof parcel van), box (cutaway freight box), or camper (overland conversion) |
| `-width meters` |  | optional target width along X in meters (0 uses style default) |

## kiln meshfireengine

Generate procedural fire engine GLBs (ladder, pumper, crash).

```sh
kiln meshfireengine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `10.2` | overall vehicle depth (length) in meters (> 0; auto-adjusted per style when unset) |
| `-elev angle` | `25` | aerial ladder or foam monitor elevation angle in degrees (0 to 70) |
| `-height height` | `3.65` | overall vehicle height in meters (> 0; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, and red/white emergency lightbar |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for turntable yaw, locker slat, and hose pack variation |
| `-style style` | `ladder` | fire engine style: ladder, pumper, or crash |
| `-width width` | `2.6` | overall vehicle width in meters (> 0; auto-adjusted per style when unset) |

## kiln meshboxtruck

Generate procedural commercial moving box truck, refrigerated reefer truck, and armored cash-transport truck GLBs.

```sh
kiln meshboxtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `8.2` | overall truck length along Z in meters (4.8..12.0) |
| `-height height` | `3.45` | overall truck height in meters (2.4..4.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive headlights, taillights, and roof clearance markers |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open rear cargo doors, deploy hydraulic liftgate/ramp, and populate interior cargo |
| `-seed seed` | `1` | deterministic PRNG seed for cargo arrangement and detail variation |
| `-style style` | `moving` | box truck style: moving, reefer, or armored |
| `-width width` | `2.5` | overall truck body width in meters (1.8..3.6) |

## kiln meshambulancevan

Generate procedural modular box EMS ambulance, European high-roof paramedic van, and 4x4 military field ambulance GLBs.

```sh
kiln meshambulancevan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `6.4` | overall bumper-to-bumper depth in meters (4.2..9.5) |
| `-height height` | `2.85` | overall roof height in meters (2.0..4.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive headlights, emergency roof lightbar, and perimeter scene flashers |
| `-o file` |  | output GLB file (required) |
| `-open` |  | open rear twin medical bay doors to expose interior stretcher cot |
| `-seed seed` | `1` | deterministic PRNG seed for antenna angle, wheel rotation, and equipment variation |
| `-style style` | `modular` | ambulance style: modular, euro, or field |
| `-width width` | `2.35` | overall body width in meters (1.6..3.6) |

## kiln meshsubwaytrain

Generate procedural stainless-steel urban subway metro car, commuter railcar, and retro elevated train car GLBs.

```sh
kiln meshsubwaytrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `18` | carbody length along Z in meters (8.0..28.0) |
| `-height height` | `3.65` | overall car height from rail tread to roof top in meters (2.8..5.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing headlights, red tail markers, amber LED headsign, and warm cabin strip |
| `-o file` |  | output GLB file (required) |
| `-open` |  | slide passenger doors open to reveal interior seats and grab poles |
| `-seed seed` | `1` | deterministic PRNG seed for underbody and rooftop detail variation |
| `-style style` | `metro` | subway car style: metro, commuter, or retro |
| `-width width` | `2.95` | carbody width in meters (2.0..4.5) |

## kiln meshzamboni

Generate procedural ice resurfacer Zamboni GLBs (arena, compact, vintage).

```sh
kiln meshzamboni [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall resurfacer depth in meters (0 uses style default) |
| `-dump fraction` |  | front snow-hopper dump tilt fraction in \[0, 1\] |
| `-height height` |  | overall resurfacer height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, work lamps, and amber rotating warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `arena` | resurfacer style: arena, compact, or vintage |
| `-width width` |  | overall resurfacer width in meters (0 uses style default) |

## kiln meshsnowcat

Generate procedural tracked snowcat GLBs (groomer, polar, quadtrack).

```sh
kiln meshsnowcat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade` | `true` | include front hydraulic snow-grooming plow blade |
| `-depth depth` | `5.2` | chassis depth (length) in meters \[3.0, 12.0\] |
| `-height height` | `2.9` | overall vehicle height in meters \[1.8, 6.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit glow on cab roof floodlights, headlights, and amber beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and detail variation |
| `-style style` | `groomer` | snowcat style: groomer, polar, or quadtrack |
| `-width width` | `3.8` | overall track-to-track width in meters \[2.0, 8.0\] |

## kiln meshcablecar

Generate procedural cable car GLBs (San Francisco street cable car, alpine aerial tramway cabin, hillside funicular railcar).

```sh
kiln meshcablecar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth in metres (0 uses style default) |
| `-height metres` |  | optional overall height in metres (0 uses style default: 3.15m street, 6.2m aerial, 3.65m funicular) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights and warm interior cabin lights |
| `-o file` |  | output GLB file (required) |
| `-open` |  | slide cabin doors open |
| `-seed seed` | `1` | deterministic PRNG seed for livery, trim, and detail variation |
| `-style style` | `street` | cable car style: street, aerial, or funicular |
| `-width metres` |  | optional overall width in metres (0 uses style default) |

## kiln meshreachstacker

Generate procedural seaport container reach stacker, timber log-handler stacker, and steel-mill coil handler GLBs (container, timber, coil).

```sh
kiln meshreachstacker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `11.4` | overall vehicle depth (length) in meters (> 0) |
| `-elev angle` | `24` | telescoping boom elevation angle in degrees (5..60) |
| `-height height` | `4.6` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing boom work floodlights, headlights, and amber warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tire tread phase and subtle industrial detail variation |
| `-style style` | `container` | reach stacker style: container, timber, or coil |
| `-width width` | `4.2` | overall vehicle width in meters (> 0) |

## kiln meshmonorail

Generate procedural monorail train car and elevated guideway GLBs (straddle, retro, suspended).

```sh
kiln meshmonorail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `15` | overall monorail car and guideway depth (length) in meters (> 0) |
| `-height height` | `5.6` | overall monorail and guideway height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing LED nose headlights, tail strip, accent strips, and warm cabin interior glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle roof pod and guideway detail variation |
| `-style style` | `straddle` | monorail style: straddle, retro, or suspended |
| `-track` | `true` | include elevated concrete or steel guideway beam segment and support piers |
| `-width width` | `3.2` | overall monorail width in meters (> 0) |

## kiln meshchairlift

Generate procedural alpine ski-resort chairlift carrier GLBs (quad, bubble, vintage) with hanger arm, cable grip, restraint bar, and ski footrests.

```sh
kiln meshchairlift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bar` | `true` | lower safety restraint bar and ski footrests (false raises bar for boarding) |
| `-depth depth` | `1.25` | carrier seat and frame depth in meters (> 0, \<= 100) |
| `-height height` | `3.4` | overall carrier height to cable grip in meters (> 0, \<= 100) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seats seats` | `4` | number of passenger seats (2..6) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `quad` | chairlift style: quad, bubble, or vintage |
| `-width width` | `2.4` | overall seat bench width in meters (> 0, \<= 100) |

## kiln meshgondolalift

Generate procedural aerial gondola lift cabin GLBs (alpine, egg, urban).

```sh
kiln meshgondolalift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2` | overall cabin depth along Z in meters (0.8..8.0) |
| `-height height` | `4.4` | overall cabin and hanger height along Y in meters (1.5..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate interior dome light and exterior marker LEDs |
| `-o file` |  | output GLB file (required) |
| `-open` |  | slide bi-parting cabin doors open |
| `-seed seed` | `1` | deterministic PRNG seed for interior strap and detail variation |
| `-style style` | `alpine` | gondola cabin style: alpine, egg, or urban |
| `-width width` | `2.2` | overall cabin width along X in meters (0.8..8.0) |

## kiln meshtramcar

Generate procedural electric street tramcar GLBs with roof pantographs, bogies, doors, and destination headsigns (modern, lisbon, doubledeck).

```sh
kiln meshtramcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `13.5` | overall tramcar length along the track in metres (> 0) |
| `-height metres` | `3.85` | overall tramcar height including roof pantograph in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, LED destination headsign, and cabin interior glow |
| `-o .glb` |  | output .glb file (required) |
| `-open` |  | slide or fold passenger doors open to expose boarding steps and cabin interior |
| `-seed seed` | `1` | deterministic PRNG seed for livery and equipment variation |
| `-style style` | `modern` | tramcar style: modern, lisbon, or doubledeck |
| `-width metres` | `2.45` | overall tramcar width in metres (> 0) |

## kiln meshpirateship

Generate procedural Golden-Age pirate galleon, Caribbean brigantine raider, and haunted ghost-ship frigate GLBs.

```sh
kiln meshpirateship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull depth (stern-to-bow length) in meters (0 = style default) |
| `-height height` |  | overall mast height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing stern lanterns and captain's cabin windows |
| `-o file` |  | output GLB file (required) |
| `-sails` | `true` | hoist billowing full square and jib sails (false = bare masts and yards) |
| `-seed seed` | `1` | deterministic PRNG seed for sail billow, tears, and prop variation |
| `-style style` | `galleon` | ship style: galleon, brigantine, or ghost |
| `-width width` |  | hull beam width in meters (0 = style default) |

## kiln meshvikingboat

Generate procedural Nordic clinker-built Viking drakkar longship, knarr cargo vessel, and karve coastal raider GLBs.

```sh
kiln meshvikingboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length (depth) in meters (0 = style default) |
| `-height height` |  | midships hull freeboard height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-oars` | `true` | deploy rowing oars through side oarports |
| `-sails` | `true` | hoist billowing striped square sail (false furls sail on yard) |
| `-seed seed` | `1` | deterministic PRNG seed for shield patterns, sail ripple, and cargo jitter |
| `-shields shields` | `-1` | round Viking shields per side (0..14; -1 = style default) |
| `-style style` | `drakkar` | Viking vessel style: drakkar, knarr, or karve |
| `-width width` |  | overall hull beam width in meters (0 = style default) |

## kiln meshtugboat

Generate procedural tugboat and river pushboat GLBs (harbor, steam, pushboat).

```sh
kiln meshtugboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `13.5` | overall hull length (depth) in meters (3..100) |
| `-fenders` | `true` | include bow rubber pudding bumper and hanging side tire fenders |
| `-height height` | `6.8` | overall vessel height in meters (1.8..50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bridge searchlight, wheelhouse interior, and navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fender wear, towline coils, and deck gear |
| `-style style` | `harbor` | tugboat style: harbor, steam, or pushboat |
| `-width width` | `4.6` | hull beam width in meters (1.5..40) |

## kiln meshferryboat

Generate procedural car ferry, high-speed commuter catamaran, and heritage harbor ferry GLBs.

```sh
kiln meshferryboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `26` | hull overall depth (length) in meters (8..96) |
| `-height height` | `8.4` | overall vessel height in meters (3..32) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing cabin windows, bridge panels, deck lamps, and navigation mast lights |
| `-o file` |  | output GLB file (required) |
| `-ramp` | `true` | include lower bow/stern hinged vehicle or boarding loading ramp |
| `-seed seed` | `1` | deterministic PRNG seed for deck furniture and detail variation |
| `-style style` | `carferry` | ferry style: carferry, commuter, or heritage |
| `-width width` | `9.6` | hull beam width in meters (3.5..36) |

## kiln meshcontainership

Generate procedural container freighter, coastal feeder, and bulk carrier ship GLBs (panamax, feeder, bulk).

```sh
kiln meshcontainership [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `180` | overall ship length depth in meters (> 0) |
| `-height height` | `42` | overall vessel height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing bridge windows, deck floodlights, and navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for container color and stack variation |
| `-stacks tiers` | `3` | ISO container stack height tiers (0..5) |
| `-style style` | `panamax` | freighter style: panamax, feeder, or bulk |
| `-width width` | `32` | hull beam width in meters (> 0) |

## kiln meshsailboat

Generate procedural Bermudan cruising sloop, two-masted ocean ketch yacht, and gaff-rigged wooden cutter sailboat GLBs (sloop, ketch, cutter).

```sh
kiln meshsailboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall length depth along Z in meters (0 = style default; 0.5..50.0) |
| `-height height` |  | overall masthead height along Y in meters (0 = style default; 0.5..50.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing warm cabin portlights and red/green bow navigation lights |
| `-o file` |  | output GLB file (required) |
| `-sails` | `true` | hoist billowing full sails (false leaves bare masts, booms, and rigging) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle sail billow and helm variation |
| `-style style` | `sloop` | sailboat style: sloop, ketch, or cutter |
| `-width width` |  | overall beam width along X in meters (0 = style default; 0.5..50.0) |

## kiln meshgantrycrane

Generate procedural seaport ship-to-shore, yard RTG, and factory overhead rail gantry crane GLBs.

```sh
kiln meshgantrycrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `14` | track wheelbase depth in meters (4.0..60.0) |
| `-height height` | `28` | overall crane height in meters (5.0..90.0) |
| `-hoist drop` | `0.35` | spreader or hook drop fraction (0.0 raised .. 1.0 lowered) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red apex aviation warning beacons and downward floodlights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-style style` | `seaport` | gantry crane style: seaport, rtg, or factory |
| `-trolley position` | `0.5` | trolley horizontal position along boom or bridge (0.0..1.0) |
| `-width width` | `18` | portal span width in meters (4.0..80.0) |

## kiln meshartillery

Generate procedural field howitzer, naval deck cannon, and siege mortar artillery GLBs (howitzer, naval, mortar).

```sh
kiln meshartillery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `5.8` | overall gun depth/length in metres (> 0) |
| `-elev angle` | `18` | barrel elevation angle in degrees (0..65) |
| `-height metres` | `2.1` | overall artillery height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rivet, bolt, and shell stack variation |
| `-shells` | `true` | include stacked brass artillery shell casings beside carriage |
| `-style style` | `howitzer` | artillery style: howitzer, naval, or mortar |
| `-width metres` | `2.4` | overall carriage width in metres (> 0) |

## kiln meshhalftrack

Generate procedural WWII armored half-track vehicle GLBs (transport, recon, antiair).

```sh
kiln meshhalftrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | vehicle depth in meters (0 uses style default) |
| `-height height` |  | vehicle height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate shielded blackout headlights and rear convoy taillights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `transport` | half-track style: transport, recon, or antiair |
| `-turret angle` |  | pintle or AA turret yaw angle in degrees (-180..180) |
| `-width width` |  | vehicle width in meters (0 uses style default) |

## kiln meshbackhoe

Generate procedural construction backhoe loader, compact mini trencher tractor, and heavy quarry wheel-loader backhoe GLBs (standard, compact, heavy).

```sh
kiln meshbackhoe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `6.2` | overall machine length in metres (> 0) |
| `-dig factor` | `0.35` | rear backhoe arm extension and front loader bucket lift factor in \[0, 1\] |
| `-height metres` | `3.2` | overall machine height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on cab roof work floodlights, headlights, and amber warning beacon |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for backhoe swing, hydraulic hose, and wheel hub variation |
| `-style style` | `standard` | backhoe style: standard, compact, or heavy |
| `-width metres` | `2.4` | overall machine width in metres (> 0) |

## kiln meshloggingtruck

Generate procedural Pacific-Northwest heavy timber semi-truck, grapple loader, and articulated log-forwarder GLBs.

```sh
kiln meshloggingtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `11.5` | overall vehicle length along Z in meters in \[5.0, 22.0\] |
| `-height meters` | `3.8` | overall crown height above Y=0 in meters in \[2.4, 7.5\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, taillights, and roof amber clearance beacons |
| `-logs logs` | `10` | number of stacked timber logs (0..18) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for log taper, bark ridges, and length stagger |
| `-style style` | `semi` | logging truck style: semi, grapple, or forwarder |
| `-width meters` | `2.6` | overall truck width along X in meters in \[1.8, 5.0\] |

## kiln meshtanktruck

Generate procedural stainless fuel tanker semi-truck, airport jet-fuel refueler bowser, and municipal water-spray tanker truck GLBs.

```sh
kiln meshtanktruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `10.8` | overall truck length in meters (> 0) |
| `-hatches hatches` | `4` | number of top tank dome hatches (2..5) |
| `-height height` | `3.6` | overall truck height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and amber warning beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical detail variation |
| `-style style` | `fuel` | tank truck style: fuel, aviation, or water |
| `-width width` | `2.6` | overall truck width in meters (> 0) |

## kiln meshradarvan

Generate procedural mobile satellite broadcast news van, Doppler weather radar truck, and military EW telemetry command truck GLBs (news, weather, military).

```sh
kiln meshradarvan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-azimuth azimuth` | `25` | radar dish azimuth rotation in degrees (-180..180) |
| `-depth depth` | `6.4` | overall vehicle depth (length) in meters (> 0) |
| `-elev elevation` | `30` | radar dish elevation tilt in degrees (0..75) |
| `-height height` | `3.6` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, amber roof beacons, mast obstruction light, and dish transceiver LEDs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna, louver, and equipment detail variation |
| `-style style` | `news` | radar van style: news, weather, or military |
| `-width width` | `2.3` | overall vehicle width in meters (> 0) |

## kiln meshstreetsweeper

Generate procedural municipal street sweeper truck, compact sidewalk vacuum sweeper, and airport runway jet-blower sweeper GLBs.

```sh
kiln meshstreetsweeper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brushes` | `true` | deploy rotary gutter brushes outward in sweeping position |
| `-depth depth` | `6.4` | overall vehicle depth (length) in meters (> 0) |
| `-height height` | `2.9` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and amber roof strobe |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for brush bristle and trim variation |
| `-style style` | `municipal` | sweeper style: municipal, compact, or runway |
| `-width width` | `2.5` | overall vehicle width in meters (> 0) |

## kiln mesharmoredcar

Generate procedural armored car GLBs (8x8 recon APC, 4x4 turreted scout car, and urban tactical SWAT carrier).

```sh
kiln mesharmoredcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `6.8` | overall vehicle length along Z in meters (> 0) |
| `-height height` | `2.8` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and tactical roof strobe/lightbar |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `recon` | armored car style: recon, scout, or swat |
| `-turret angle` |  | roof turret yaw angle in degrees (-180..180) |
| `-width width` | `2.7` | overall vehicle width in meters (> 0) |

## kiln meshgrader

Generate procedural 6-wheel motor grader GLBs (road, mining, snow) with arched gooseneck beam, rotating moldboard blade, rear ripper, and panoramic cab.

```sh
kiln meshgrader [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade angle` | `22` | center moldboard blade yaw angle in degrees (-45..45) |
| `-depth depth` | `9.2` | overall vehicle depth (length) in meters (> 0) |
| `-height height` | `3.4` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, cab floodlights, and amber roof warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tire lug, bolt, and detail variation |
| `-style style` | `road` | grader style: road, mining, or snow |
| `-width width` | `3.6` | overall footprint width in meters (> 0) |

## kiln meshskidsteer

Generate procedural compact jobsite skid-steer bucket loader, tracked pallet-fork loader, and hydraulic breaker skid-steer GLBs.

```sh
kiln meshskidsteer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | overall nominal depth in meters (> 0) |
| `-height height` | `2.05` | overall nominal cab height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift factor` |  | loader arm elevation factor in \[0, 1\] |
| `-lit` | `true` | illuminate front/rear LED work lamps and amber roof beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tread, bolt, and detail variation |
| `-style style` | `bucket` | skid-steer style: bucket, tracked, or breaker |
| `-width width` | `1.75` | overall nominal width in meters (> 0) |

## kiln meshcarcarrier

Generate procedural double-deck auto-transport car carriers, enclosed motorsport race-car haulers, and low-loader equipment carriers.

```sh
kiln meshcarcarrier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 = style default) |
| `-height height` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing headlights, taillights, and amber clearance lights |
| `-o file` |  | output GLB file (required) |
| `-ramp` |  | deploy rear hydraulic loading ramps down to ground |
| `-seed seed` | `1` | deterministic PRNG seed for livery and tie-down variation |
| `-style style` | `doubledeck` | carrier style: doubledeck, motorsport, or lowboy |
| `-width width` |  | target overall width in meters (0 = style default) |

## kiln meshmissiletruck

Generate procedural 8x8 mobile missile launcher truck GLBs (mlrs, sam, scifi).

```sh
kiln meshmissiletruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `9.6` | nominal chassis length in metres (> 0) |
| `-elev angle` | `28` | launcher pod elevation angle in degrees (0..75) |
| `-height metres` | `3.4` | nominal stowed height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, warning beacons, and targeting LEDs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic PRNG seed for stowage and detail variation |
| `-slew angle` |  | launcher turntable yaw angle in degrees (-90..90) |
| `-style style` | `mlrs` | missile truck style: mlrs, sam, or scifi |
| `-width metres` | `3` | nominal chassis width in metres (> 0) |

## kiln meshflatbedtruck

Generate a procedural commercial utility, heavy highway semi, or rural farm flatbed truck GLB.

```sh
kiln meshflatbedtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck depth (length) in metres (0 uses style default; range \[3.0, 22.0\]) |
| `-height height` |  | overall truck height in metres (0 uses style default; range \[1.5, 6.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing headlights, taillights, and amber roof/side clearance markers |
| `-loaded` | `true` | populate the flatbed deck with strapped cargo (pallets/crates, lumber/I-beams, or hay bales) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo stack and detail variation |
| `-style style` | `utility` | flatbed truck style: utility, semi, or farm |
| `-width width` |  | overall truck width in metres (0 uses style default; range \[1.2, 6.0\]) |

## kiln meshhumvee

Generate procedural military armored 4x4 HMMWV Humvee GLBs (up-armored gun-truck with roof turret, slant-back recon fastback, or open-bed cargo troop carrier).

```sh
kiln meshhumvee [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.65` | vehicle overall depth in meters (3.2..7.5) |
| `-height height` | `1.88` | vehicle cabin roof height in meters (1.3..3.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate headlights, blackout taillights, and roof convoy beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for detail variation |
| `-style style` | `guntruck` | humvee style: guntruck, slantback, or cargo |
| `-turret degrees` |  | roof gunner turret yaw degrees (-180..180) |
| `-width width` | `2.16` | vehicle body width in meters (1.4..3.6) |

## kiln meshdronequad

Generate a procedural multirotor drone GLB (cinema quadcopter, tactical recon UAV, or cargo delivery hexacopter).

```sh
kiln meshdronequad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth in meters (0 uses style default; range \[0.15, 5.0\]) |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.10, 3.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate arm-tip red/green navigation LEDs and status beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rotor phase offsets and detail variation |
| `-spin degrees` |  | propeller blade rotation phase degrees |
| `-style style` | `cinema` | drone style: cinema (4-arm heavy-lift gimbal quadcopter), recon (shrouded tactical scouting UAV), or cargo (6-arm parcel delivery hexacopter) |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.15, 5.0\]) |

## kiln meshjeep

Generate a procedural off-road jeep GLB (military Willys, lifted trail 4x4, or safari canopy).

```sh
kiln meshjeep [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target length/depth in meters (0 uses style default; range \[1.5, 10.0\]) |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.8, 5.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing twin round headlamps, off-road lightbar, and red taillights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for wheel rotation and detail variation |
| `-style style` | `military` | jeep style: military (WWII Willys MB), trail (lifted 4x4 Wrangler), or safari (open-air wildlife canopy) |
| `-top` | `true` | include canvas canopy roof or roll-cage soft top |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.8, 6.0\]) |

## kiln meshbulldozertrack

Generate a procedural tracked bulldozer GLB (mining, forestry, or armored).

```sh
kiln meshbulldozertrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth/length in meters (0 uses style default; range \[0.5, 30.0\]) |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.5, 20.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift ratio` | `0.25` | blade lift and rear ripper drop ratio in \[0.0, 1.0\] |
| `-lit` | `true` | enable glowing cab work floodlights and amber roof warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for track shoe and surface micro-variation |
| `-style style` | `mining` | bulldozer style: mining (high-drive heavy crawler with U-blade & 3-shank ripper), forestry (brush-guard sweeps, root-rake blade & towing winch), or armored (military bar-armor cage & track skirts) |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.5, 30.0\]) |

## kiln meshforklifttruck

Generate procedural forklift truck GLBs (warehouse, reach, telehandler).

```sh
kiln meshforklifttruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.1` | overall vehicle length along Z in metres (1.8..6.5) |
| `-height metres` | `2.25` | overall overhead guard or mast height along Y in metres (1.6..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift ratio` | `0.15` | fork carriage or telescopic boom elevation ratio (0.0..1.0) |
| `-lit` | `true` | enable glowing LED mast work lights, amber warning beacon, and safety spotter |
| `-o file` |  | output GLB file (required) |
| `-pallet` | `true` | place a weathered wooden shipping pallet and strapped crate on the forks |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cargo and detail variation |
| `-style style` | `warehouse` | forklift style: warehouse, reach, or telehandler |
| `-width metres` | `1.25` | overall chassis width along X in metres (0.8..3.2) |

## kiln meshgyrocopter

Generate procedural open-cockpit sport autogyro, enclosed tandem touring gyroplane, and scrapyard gyrocopter GLBs.

```sh
kiln meshgyrocopter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall longitudinal depth in metres (0 preserves style proportion) |
| `-height height` |  | overall aircraft height in metres (0 uses style default: 2.7 sport, 2.8 enclosed, 2.6 scrap) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate nose landing headlight and tail/mast anti-collision strobes |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-spin angle` |  | overhead main rotor and rear pusher propeller phase angle in degrees |
| `-style style` | `sport` | gyrocopter style: sport, enclosed, or scrap |
| `-width width` |  | overall lateral width in metres (0 preserves style proportion) |

## kiln meshgliderplane

Generate procedural 3D glider aircraft GLBs (modern fiberglass competition sailplane, vintage 1930s wooden primary glider, ultralight hang-glider trike).

```sh
kiln meshgliderplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank angle` |  | wing bank roll angle in degrees (-15..15) |
| `-depth length` |  | fuselage length in metres (0 uses style default) |
| `-height height` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `sailplane` | glider style: sailplane, vintage, or trike |
| `-width width` |  | wingspan width in metres (0 uses style default) |

## kiln meshtractorfarm

Generate procedural modern row-crop, vintage open-station, and articulated prairie farm tractor GLBs.

```sh
kiln meshtractorfarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.6` | tractor overall depth in meters (> 0) |
| `-height height` | `3.1` | tractor overall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate headlights, cab roof floodlights, and amber warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-steer angle` |  | front wheel or articulated pivot steering angle in degrees (-30 to 30) |
| `-style style` | `modern` | tractor style: modern, vintage, or articulated |
| `-width width` | `2.55` | tractor overall width in meters (> 0) |

## kiln meshatv

Generate procedural 4x4 utility quad bike ATV, motocross sport quad, and tactical recon 4-wheeler GLBs.

```sh
kiln meshatv [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth (length) in metres (0 preserves style proportion) |
| `-height height` |  | overall height in metres (0 uses style default: 1.28 utility, 1.12 sport, 1.72 tactical) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate twin front LED headlights and rear brake taillight |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle tread and detail variation |
| `-steer steering` |  | front wheel and handlebar steering angle in degrees (-30..30) |
| `-style style` | `utility` | ATV style: utility, sport, or tactical |
| `-width width` |  | overall lateral width in metres (0 preserves style proportion) |

## kiln meshjetskiboat

Generate procedural personal watercraft GLBs (sport jet ski, coast-guard rescue water-scooter, touring wave runner).

```sh
kiln meshjetskiboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall hull length along Z in metres in \[1.6, 6.0\] (0 uses style default) |
| `-height metres` |  | overall height above Y=0 in metres in \[0.6, 2.8\] (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate navigation lights, dash display, and rescue strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for trim and accessory placement variation |
| `-steer degrees` |  | handlebar and jet-nozzle turn angle in degrees in \[-25, 25\] |
| `-style style` | `sport` | watercraft style: sport, rescue, or touring |
| `-width metres` |  | overall beam width along X in metres in \[0.6, 3.0\] (0 uses style default) |

## kiln meshhovercraftboat

Generate procedural amphibious air-cushion hovercraft GLBs (patrol, military, ferry).

```sh
kiln meshhovercraftboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall hull length along Z in metres in \[3.0, 48.0\] (0 uses style default) |
| `-height metres` |  | overall craft height above Y=0 in metres in \[1.5, 16.0\] (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate spotlight, navigation, and strobe lights |
| `-o file` |  | output GLB file (required) |
| `-rudder degrees` |  | vertical steering rudder deflection in degrees in \[-30, 30\] |
| `-seed seed` | `1` | deterministic PRNG seed for rotor phase and detail variation |
| `-style style` | `patrol` | hovercraft style: patrol, military, or ferry |
| `-width metres` |  | overall beam width along X in metres in \[2.0, 28.0\] (0 uses style default) |

## kiln meshcanoecraft

Generate procedural wilderness canoe watercraft GLBs (birchbark, cedar, aluminum).

```sh
kiln meshcanoecraft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.8` | canoe hull length (depth) along Z in meters (2.4..8.0) |
| `-height height` | `0.58` | canoe hull side height in meters (0.30..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-paddles` | `true` | include two carved wooden paddles resting inside the hull |
| `-seed seed` | `1` | deterministic PRNG seed for paddle placement and seam variation |
| `-style style` | `birchbark` | canoe style: birchbark, cedar, or aluminum |
| `-width width` | `0.9` | canoe beam width along X in meters (0.55..1.8) |

## kiln meshkayakboat

Generate procedural kayak watercraft GLBs (touring, whitewater, fishing) with stowed double-bladed paddle.

```sh
kiln meshkayakboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | kayak hull length depth along Z in meters (1.50..7.50; 0 uses style default) |
| `-height height` |  | kayak hull height along Y in meters (0.22..0.90; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-paddle` | `true` | include double-bladed feathered paddle stowed on deck |
| `-seed seed` | `1` | deterministic PRNG seed for rigging and stow variation |
| `-style style` | `touring` | kayak style: touring, whitewater, or fishing |
| `-width width` |  | kayak hull beam width along X in meters (0.40..1.80; 0 uses style default) |

## kiln meshrowboatcraft

Generate procedural wooden rowboat GLBs: clinker harbor dinghy, flat-bottomed river skiff, and ornate swan-prow fantasy shallop with paired oars (dinghy, skiff, shallop).

```sh
kiln meshrowboatcraft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull depth (length) along Z in meters (0 uses style default) |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-oars` | `true` | include paired wooden oars with leather collars in oarlocks |
| `-seed seed` | `1` | deterministic PRNG seed for plank variation, rope coil, and accessory placement |
| `-style style` | `dinghy` | rowboat style: dinghy, skiff, or shallop |
| `-width width` |  | overall beam width along X in meters (0 uses style default) |

## kiln meshsailboatcraft

Generate procedural sailing craft GLBs (sloop, cutter, outrigger).

```sh
kiln meshsailboatcraft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `8.5` | overall hull length along Z in meters (2..60) |
| `-height meters` | `9.6` | overall masthead height in meters (2..60) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.75` | sail wind-billow/fill factor (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for sail ripple, rigging, and deck details |
| `-style style` | `sloop` | sailing craft style: sloop, cutter, or outrigger |
| `-width meters` | `2.8` | overall beam/width in meters (0.8..25) |

## kiln meshicebreaker

Generate a procedural polar research icebreaker, nuclear Arctic heavy icebreaker, or coast-guard ice cutter GLB.

```sh
kiln meshicebreaker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `96` | overall hull length in metres (> 0) |
| `-height metres` | `32` | overall vessel height from keel to masthead in metres (> 0) |
| `-helipad` | `true` | include aft helicopter deck with markings and safety netting |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate bridge windows, searchlights, and mast navigation beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic detail variation seed |
| `-style style` | `research` | icebreaker style: research, nuclear, or cutter |
| `-width metres` | `20` | hull beam width in metres (> 0) |

## kiln meshpontoonboat

Generate a procedural twin-pontoon boat GLB (leisure lake cruiser, utility river work barge, or fishing pontoon deck boat).

```sh
kiln meshpontoonboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include folding bimini top canopy |
| `-depth metres` | `6.8` | overall hull length in metres (> 0) |
| `-height metres` | `2.4` | overall height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate navigation, docking, helm, and deck courtesy lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic detail and prop layout seed |
| `-style style` | `leisure` | pontoon boat style: leisure, utility, or fishing |
| `-width metres` | `2.6` | overall beam width in metres (> 0) |

## kiln meshcargoship

Generate procedural commercial freighter vessel GLBs: stacked container ship, bulk grain/ore carrier, and crude oil tanker.

```sh
kiln meshcargoship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `96` | overall hull length along Z in metres (> 0) |
| `-height metres` | `28` | overall vessel height from keel to mast top in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate bridge windows, deck floodlights, and mast navigation beacons |
| `-load density` | `0.8` | cargo fill density in \[0, 1\] for container stacks or deck load |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo arrangement and color variation |
| `-style style` | `container` | cargo freighter style: container, bulk, or tanker |
| `-width metres` | `22` | hull beam width along X in metres (> 0) |

## kiln meshlongship

Generate procedural Norse Viking longship GLBs: dragon-prow drakkar war ship, wide trading knarr, and sleek raiding snekkja.

```sh
kiln meshlongship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `18` | hull overall length along Z in metres (> 0) |
| `-height metres` | `11.5` | overall mast height along Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-sail factor` | `0.8` | square wool sail deploy and billow factor in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for plank, shield, cargo, and sail variation |
| `-shields` | `true` | mount painted round bossed shields along port and starboard gunwale rails |
| `-style style` | `drakkar` | Viking ship style: drakkar, knarr, or snekkja |
| `-width metres` | `4.2` | hull beam width along X in metres (> 0) |

## kiln meshgalleon

Generate procedural Age-of-Sail tall ship galleon GLBs (pirate, royal, treasure).

```sh
kiln meshgalleon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall ship length in metres (0 = style default) |
| `-height metres` |  | overall ship mast height in metres (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive stern cabin gallery windows and ornate stern lanterns |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.8` | sail billow and deploy factor in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `pirate` | galleon style: pirate, royal, or treasure |
| `-width metres` |  | overall ship beam and yardarm width in metres (0 = style default) |

## kiln meshjunkship

Generate procedural East-Asian imperial merchant junk, river trading junk, and coastal pirate war junk GLBs with bamboo-battened lug sails.

```sh
kiln meshjunkship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `15` | hull overall depth (length) in meters (> 0) |
| `-height height` | `12.5` | overall vessel and mast height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate hanging red paper and silk stern and cabin lanterns |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.8` | battened lug-sail billow and deploy factor in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for cargo, rigging, and wind wave variation |
| `-style style` | `merchant` | junk vessel style: merchant, river, or war |
| `-width width` | `4.8` | hull beam width in meters (> 0) |

## kiln meshtrawler

Generate procedural North Atlantic stern trawler, Gulf shrimp outrigger boat, and weathered wooden coastal trawler GLBs.

```sh
kiln meshtrawler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-booms factor` | `0.7` | outrigger or derrick boom deployment factor in \[0.0, 1.0\] |
| `-depth metres` | `14.5` | trawler overall length along Z in metres in \[6.5, 36.0\] |
| `-height metres` | `6.2` | trawler overall height from keel to masthead in metres in \[3.2, 16.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate wheelhouse windows, deck floodlights, and mast navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck crates, fenders, and buoy variation |
| `-style style` | `stern` | trawler style: stern, shrimp, or wooden |
| `-width metres` | `5.4` | trawler hull beam width along X in metres in \[2.5, 14.0\] |

## kiln meshsteamship

Generate procedural vintage steamship GLBs (riverboat, paddle, launch).

```sh
kiln meshsteamship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length depth along Z in meters (0 uses style default; 4.0..60.0) |
| `-height height` |  | overall vessel height to funnel crown in meters (0 uses style default; 1.8..28.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on cabin windows, portholes, bow searchlight, and brass deck lanterns |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull, deck, and prop detail variation |
| `-spin angle` |  | paddlewheel or propeller rotation angle in degrees |
| `-style style` | `riverboat` | steamship style: riverboat, paddle, or launch |
| `-width width` |  | hull beam width along X in meters (0 uses style default; 1.5..24.0) |

## kiln meshgondolaboat

Generate procedural Venetian canal gondola GLBs (classic, felze, festival).

```sh
kiln meshgondolaboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull depth (length) in meters (0 uses style default) |
| `-height height` |  | overall gondola height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate ornate bow brass lantern and festival lamps with emissive glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, tuft, and tassel micro-variation |
| `-style style` | `classic` | Venetian gondola style: classic, felze, or festival |
| `-width width` |  | overall hull beam width in meters (0 uses style default) |

## kiln meshdestroyer

Generate procedural stealth guided-missile destroyer, WWII twin-funnel fleet destroyer, and sci-fi railgun corvette GLBs.

```sh
kiln meshdestroyer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `84` | overall hull length depth along Z in meters (20..240) |
| `-height height` | `20` | overall warship height from keel to mast top in meters (6..60) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bridge windows, mast navigation lights, and deck floodlights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for radar orientation and deck detail variation |
| `-style style` | `stealth` | destroyer style: stealth, ww2, corvette |
| `-turret angle` |  | main bow turret yaw angle in degrees (-60..60) |
| `-width width` | `14` | overall hull beam width in meters (4..40) |

## kiln meshhouseboat

Generate procedural floating houseboat GLBs (canal, bayou, modern).

```sh
kiln meshhouseboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `12` | overall hull length depth in meters (5..32) |
| `-height height` | `3.8` | overall houseboat height in meters (2.2..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit warm glowing cabin windows and porch lanterns |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, foliage, and prop variation |
| `-style style` | `canal` | houseboat style: canal, bayou, or modern |
| `-width width` | `4.6` | overall hull beam width in meters (2.4..14) |

## kiln meshcatapultsiege

Generate procedural medieval siege catapult GLBs (Roman torsion onager, iron-banded mangonel, and fire-pot incendiary launcher).

```sh
kiln meshcatapultsiege [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm factor` | `0.35` | throwing arm cocked-to-fired elevation factor (0.0..1.0) |
| `-depth depth` |  | overall chassis depth in meters (0 uses style default) |
| `-height height` |  | upright A-frame height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing incendiary fire-pot and brazier embers |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, boulder, and detail variation |
| `-style style` | `onager` | siege catapult style: onager, mangonel, or firepot |
| `-width width` |  | overall chassis width in meters (0 uses style default) |

## kiln meshdhowsail

Generate procedural Arabian Gulf and Indian Ocean lateen dhow sailboat GLBs (sambuk, jalboot, baghlah).

```sh
kiln meshdhowsail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `13.5` | hull length along Z in meters (5.0..45.0) |
| `-height meters` | `11.5` | overall rig height in meters (3.5..35.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on the brass stern cabin lantern |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.8` | lateen sail deploy and billow factor (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and rigging variation |
| `-style style` | `sambuk` | dhow style: sambuk, jalboot, baghlah |
| `-width meters` | `4.2` | hull beam width in meters (1.5..14.0) |

## kiln meshyachtboat

Generate procedural luxury superyacht, sleek sport express cruiser, and expedition explorer motor yacht GLBs.

```sh
kiln meshyachtboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `28` | overall yacht length along Z in meters (10.0..110.0) |
| `-height meters` | `10.5` | overall yacht height from keel to masthead in meters (3.5..32.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm interior saloon windows, underwater/deck strip LEDs, and mast navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck, lounge, and fitting variation |
| `-style style` | `superyacht` | motor yacht style: superyacht, express, explorer |
| `-width meters` | `7.6` | hull beam width along X in meters (3.0..24.0) |

## kiln meshcannonfield

Generate procedural Napoleonic field cannon, naval broadside carronade, and fortress siege gun GLBs.

```sh
kiln meshcannonfield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ammo` | `true` | include stacked pyramid of cast-iron cannonballs and sponge-rammer rod beside carriage |
| `-depth depth` |  | overall depth in meters (0 uses natural style depth) |
| `-elev degrees` | `5` | barrel elevation degrees in \[-5, 25\] |
| `-height height` |  | overall height in meters (0 uses natural style height) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wood and shot variation |
| `-style style` | `field` | artillery style: field, naval, or fortress |
| `-width width` |  | overall width in meters (0 uses natural style width) |

## kiln meshtorchwall

Generate procedural RPG dungeon wall torch sconce GLBs (dungeon, gothic, dwarven).

```sh
kiln meshtorchwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target sconce depth in meters along Z (0 uses style default) |
| `-height height` |  | target sconce height in meters along Y (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing multi-layer sculpted flame and hot ember core |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flame, ember, and forging variation |
| `-style style` | `dungeon` | wall torch sconce style: dungeon, gothic, dwarven |
| `-width width` |  | target sconce width in meters along X (0 uses style default) |

## kiln meshchandeliers

Generate procedural hanging ceiling chandeliers (medieval wrought-iron wheel, Baroque crystal palace, and rustic antler lodge).

```sh
kiln meshchandeliers [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candles int` | `8` | number of candle holders around the main tier (4..16) |
| `-depth depth` |  | overall chandelier depth along Z in meters (0 = style default) |
| `-height height` |  | overall chandelier height along +Y in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | add glowing teardrop flames above candle wicks |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for candle heights, wax drips, and organic variation |
| `-style style` | `iron` | chandelier style: iron, crystal, or antler |
| `-width width` |  | overall chandelier width along X in meters (0 = style default) |

## kiln meshbookcase

Generate procedural towering wizard library bookcase, Victorian mahogany glass-front bookcase, and rustic dungeon/tavern bookshelf GLBs.

```sh
kiln meshbookcase [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bookcase depth in meters (0 = style default) |
| `-fill density` | `0.8` | shelf book and curio density in \[0.0, 1.0\] |
| `-height height` |  | overall bookcase height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for books, leans, scrolls, and curios |
| `-shelves tiers` | `5` | number of horizontal shelf tiers in \[3, 7\] |
| `-style style` | `wizard` | bookcase style: wizard, victorian, or rustic |
| `-width width` |  | overall bookcase width in meters (0 = style default) |

## kiln meshpotionrack

Generate procedural RPG alchemy potion rack GLBs (apothecary counter rack, arcane brass carousel, witch's gnarled shelf).

```sh
kiln meshpotionrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall rack depth in meters (0 = style default) |
| `-fill density` | `0.85` | bottle fill density in \[0.0, 1.0\] |
| `-height height` |  | overall rack height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing luminescent potion liquids (ruby, emerald, mana-blue, amber) and candle flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle placement, shapes, colors, and prop variation |
| `-style style` | `apothecary` | rack style: apothecary, arcane, or witch |
| `-width width` |  | overall rack width in meters (0 = style default) |

## kiln meshanvilforge

Generate procedural blacksmith anvil crafting station GLBs (London-pattern oak-stump anvil, Dwarven runic stone-plinth anvil, and camp field anvil).

```sh
kiln meshanvilforge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall Z depth in metres (0 uses style default; else in \[0.2, 20\]) |
| `-height height` |  | overall Y height in metres (0 uses style default; else in \[0.2, 20\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red-hot forged steel billet and forge ember accents |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bark, coal, and surface variation |
| `-style style` | `blacksmith` | anvil forge station style: blacksmith, dwarven, camp |
| `-tools` | `true` | include blacksmith cross-peen hammer, iron tongs, and forged steel billet on the anvil face |
| `-width width` |  | overall X width in metres (0 uses style default; else in \[0.2, 20\]) |

## kiln meshalchemyvat

Generate procedural steampunk alchemist distillation vat, sci-fi bio-specimen stasis tank, and arcane mana-crystal containment cylinder GLBs.

```sh
kiln meshalchemyvat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall vat depth in meters (0 = style default) |
| `-fill level` | `0.8` | internal liquid level fraction in \[0.0, 1.0\] |
| `-height height` |  | overall vat height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing luminescent liquid, bubbles, core, and status gauges |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bubble positions and detail variation |
| `-style style` | `alchemist` | vat style: alchemist, biotank, or arcane |
| `-width width` |  | overall vat width in meters (0 = style default) |

## kiln meshmortar

Generate procedural tactical infantry, medieval siege bombard, and sci-fi plasma mortar GLBs (infantry, siege, plasma).

```sh
kiln meshmortar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ammo` | `true` | include stacked ammunition (finned mortar shells in crate, iron/stone bombs, or energy canisters) |
| `-depth depth` |  | footprint depth in meters (0 uses style default; 0.4..6) |
| `-elev elevation` | `60` | high-angle mortar barrel elevation in degrees (40..80) |
| `-height height` |  | barrel assembly height in meters (0 uses style default; 0.5..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing plasma coils, targeting optics, or slow-match brazier ember |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for shell, crate, and detail variation |
| `-style style` | `infantry` | mortar style: infantry, siege, or plasma |
| `-width width` |  | footprint width in meters (0 uses style default; 0.4..6) |

## kiln meshgrandfather

Generate procedural tall-case grandfather clock GLBs (Georgian mahogany, Gothic mansion, and steampunk observatory).

```sh
kiln meshgrandfather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall clock plinth depth in meters (0 = style default) |
| `-height height` |  | overall clock height in meters (0 = style default) |
| `-hour hours` | `10.15` | clock hand time position in hours (0.0..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable softly backlit moonphase, clock dial, and vacuum tube glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for chime weight stagger and mechanical details |
| `-style style` | `georgian` | clock style: georgian, gothic, or steampunk |
| `-swing degrees` | `8` | pendulum swing angle in degrees (-15..15) |
| `-width width` |  | overall clock plinth width in meters (0 = style default) |

## kiln meshsarcophagus

Generate procedural Egyptian, Gothic, and Nordic tomb sarcophagus GLBs.

```sh
kiln meshsarcophagus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default; range 0.4..6.0) |
| `-height height` |  | overall height in meters (0 uses style default; range 0.4..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | lid slide and skew ajar factor (0.0 closed to 1.0 open) |
| `-seed seed` | `1` | deterministic PRNG seed for flanking props and carving variation |
| `-style style` | `egyptian` | sarcophagus style: egyptian, gothic, or nordic |
| `-width width` |  | overall footprint width in meters (0 uses style default; range 0.4..6.0) |

## kiln meshcoffin

Generate procedural gothic and crypt coffin GLBs (vampire, pine, cursed).

```sh
kiln meshcoffin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall target depth in metres (0 uses style default) |
| `-height metres` |  | overall target height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.3` | lid ajar/open factor in \[0.0, 1.0\] (0 closed, 1 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for plank and detail variation |
| `-style style` | `vampire` | coffin style: vampire, pine, or cursed |
| `-width metres` |  | overall target width in metres (0 uses style default) |

## kiln meshtreasurechest

Generate procedural RPG pirate, royal, and boss treasure chest GLBs with overflowing gold, chalices, and gems.

```sh
kiln meshtreasurechest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | chest body depth in meters (0 uses style default; range 0.3..10.0) |
| `-height height` |  | closed chest height in meters (0 uses style default; range 0.3..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on arcane gemstones and boss runes |
| `-o file` |  | output GLB file (required) |
| `-open ratio` | `0.7` | hinged lid opening ratio (0.0 closed .. 1.0 wide open at 95 deg) |
| `-seed seed` | `1` | deterministic PRNG seed for coin stacks, chalices, and gems |
| `-style style` | `pirate` | treasure chest style: pirate, royal, or boss |
| `-width width` |  | chest body width in meters (0 uses style default; range 0.3..10.0) |

## kiln meshsphinx

Generate procedural ancient desert sphinx monument GLBs (great, guardian, ruined).

```sh
kiln meshsphinx [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0.8..80.0; 0 uses style default) |
| `-height height` |  | overall height in meters (0.5..40.0; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing temple brazier bowls and guardian eyes (false = extinguished) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, sandbank, and rubble variation |
| `-style style` | `great` | sphinx monument style: great, guardian, or ruined |
| `-width width` |  | overall width in meters (0.5..40.0; 0 uses style default) |

## kiln meshziggurat

Generate procedural stepped temple ziggurat GLBs (mesopotamian mudbrick ziggurat, mayan jungle stone pyramid, and dark obsidian arcane ritual ziggurat).

```sh
kiln meshziggurat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | base footprint depth in meters (0 uses style default; 6.0..80.0) |
| `-height height` |  | stepped pyramid height in meters excluding roof-comb/spire (0 uses style default; 4.0..50.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing summit sanctuary braziers and arcane portal runes |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, moss, and masonry variation |
| `-style style` | `mesopotamian` | ziggurat style: mesopotamian, mayan, or obsidian |
| `-tiers tiers` | `4` | number of stepped pyramid tiers (3..7) |
| `-width width` |  | base footprint width in meters (0 uses style default; 6.0..80.0) |

## kiln meshpylonscifi

Generate procedural sci-fi energy pylon GLBs (alien floating crystal power pylon, industrial shield relay tower, and cyberpunk high-voltage conduit pillar).

```sh
kiln meshpylonscifi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall Z depth in meters (0 uses style default; 0.60..8.00) |
| `-height height` |  | overall Y height in meters (0 uses style default; 1.20..14.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | energize glowing energy core crystal, plasma coils, and neon status strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and orbital variation |
| `-style style` | `alien` | pylon style: alien, relay, or cyber |
| `-width width` |  | overall X width in meters (0 uses style default; 0.60..8.00) |

## kiln meshradararray

Generate procedural military phased-array, deep-space telemetry, and air-search radar tower GLBs (phased, telemetry, airsearch).

```sh
kiln meshradararray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall depth in metres (0 uses style default) |
| `-height metres` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate aviation warning beacons and control-room telemetry strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `phased` | radar installation style: phased, telemetry, or airsearch |
| `-width metres` |  | overall width in metres (0 uses style default) |
| `-yaw degrees` | `25` | antenna azimuth rotation in degrees (-180..180) |

## kiln meshcraneboom

Generate procedural heavy industrial lifting crane GLBs (tower, mobile, gantry).

```sh
kiln meshcraneboom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall depth in metres along Z (0 uses style default) |
| `-height metres` |  | overall height in metres along Y (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate cab interior, boom floodlights, and red aviation mast beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for trolley, hoist, and rigging variation |
| `-style style` | `tower` | industrial crane style: tower, mobile, or gantry |
| `-width metres` |  | overall width in metres along X (0 uses style default) |
| `-yaw angle` | `20` | boom slewing angle in degrees (-180..180) |

## kiln meshobeliskrune

Generate procedural runic obelisk monolith GLBs (egyptian, arcane, cursed).

```sh
kiln meshobeliskrune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall obelisk depth in meters (0 = style default, or 0.8..10.0) |
| `-height height` |  | overall obelisk height in meters (0 = style default, or 2.0..20.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing carved rune inscriptions, braziers, and levitating energy core |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rune glyphs, fractures, and ornament variation |
| `-style style` | `egyptian` | obelisk style: egyptian, arcane, or cursed |
| `-width width` |  | overall obelisk width in meters (0 = style default, or 0.8..10.0) |

## kiln meshorganpipe

Generate procedural cathedral, gothic, and steam-calliope pipe organ GLBs.

```sh
kiln meshorganpipe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include organist bench and radiating wooden pedalboard in front of console |
| `-depth depth` |  | overall organ depth in meters (0 = style default, or 0.8..6.0) |
| `-height height` |  | overall organ height in meters (0 = style default, or 2.2..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing music-desk candelabra, brass lamps, or steam-gauge lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stop pulls, candle heights, and detail variation |
| `-style style` | `cathedral` | organ style: cathedral, gothic, or calliope |
| `-width width` |  | overall organ width in meters (0 = style default, or 1.5..12.0) |

## kiln meshgrandpiano

Generate procedural concert, salon baby, and antique Victorian grand piano GLBs with articulated lid and pianist bench.

```sh
kiln meshgrandpiano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include tufted pianist bench in front of keyboard |
| `-depth metres` |  | piano length from keybed to tail in metres (0 uses style default) |
| `-height metres` |  | closed piano height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid fraction` | `0.75` | hinged lid prop fraction in \[0, 1\] (0=closed, 1=45 deg full stick) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sheet music and micro variation |
| `-style style` | `concert` | grand piano style: concert, salon, or antique |
| `-width metres` |  | piano body width in metres (0 uses style default) |

## kiln meshportico

Generate procedural classical temple and civic entrance portico facades (Doric, Corinthian, and ruined sandstone).

```sh
kiln meshportico [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns count` | `6` | front colonnade column count (4..8) |
| `-depth depth` | `5.6` | overall portico depth along Z in meters (> 0) |
| `-height height` | `7.8` | overall portico height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, ruin collapse, and detail variation |
| `-style style` | `doric` | portico style: doric, corinthian, or ruined |
| `-width width` | `12` | overall portico width along X in meters (> 0) |

## kiln meshbellstand

Generate a procedural Japanese bonsho temple bell pavilion, medieval timber belfry frame, or nautical brass ship-bell stanchion GLB.

```sh
kiln meshbellstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `2.4` | stand depth along Z in metres (> 0) |
| `-height metres` | `3.2` | stand height along Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for patina, timber, and detail variation |
| `-style style` | `bonsho` | bell stand style: bonsho, belfry, or nautical |
| `-swing degrees` |  | bell or striker swing degrees in \[-25, 25\] |
| `-width metres` | `2.4` | stand width along X in metres (> 0) |

## kiln meshgargoyleperch

Generate procedural gothic stone gargoyle perches, dragon-chimera parapet waterspouts, and mossy abbey statues.

```sh
kiln meshgargoyleperch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | target overall depth along Z in metres (0 uses style default) |
| `-height metres` |  | target overall height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable eerie glowing eye sockets and perched corbel lantern glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, moss, and stone variation |
| `-style style` | `horned` | gargoyle perch style: horned, chimera, or mossy |
| `-width metres` |  | target overall width along X in metres (0 uses style default) |
| `-wings factor` | `0.65` | wing spread opening factor from 0.0 (folded) to 1.0 (wide open) |

## kiln meshpulpit

Generate procedural cathedral oak pulpit, gothic stone lectern pulpit, and mahogany courtroom rostrum GLBs.

```sh
kiln meshpulpit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-book` | `true` | include open illuminated manuscript or tome resting on the reading desk |
| `-depth depth` |  | overall pulpit depth in meters (0 uses style default) |
| `-height height` |  | overall pulpit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include flanking brass reading lamps or wax candle sconces |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic ornament and candle variation |
| `-style style` | `cathedral` | pulpit style: cathedral, gothic, or rostrum |
| `-width width` |  | overall pulpit width in meters (0 uses style default) |

## kiln meshmahjong

Generate procedural mahjong parlor table GLBs (classic, automatic, teahouse).

```sh
kiln meshmahjong [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `0.94` | table top depth along Z in metres (> 0) |
| `-height metres` | `0.76` | table perimeter rail height above Y=0 in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing digital dice console and score displays on automatic style |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mid-game tile layout, discards, and drawer offsets |
| `-style style` | `classic` | mahjong table style: classic, automatic, or teahouse |
| `-tiles` | `true` | include 4 stacked tile walls, player hands, central discards, wind cube, and dice |
| `-width metres` | `0.94` | table top width along X in metres (> 0) |

## kiln meshconfessional

Generate procedural cathedral confessional booth GLBs (gothic, baroque, abbey).

```sh
kiln meshconfessional [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the sanctuary status lamp above the center bay |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.25` | central priest-bay door opening fraction (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for drapery folds and detail variation |
| `-style style` | `gothic` | confessional booth style: gothic, baroque, or abbey |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln meshpokertable

Generate procedural casino Texas Hold'em oval, Western saloon octagonal, and VIP high-roller poker table GLBs.

```sh
kiln meshpokertable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chips` | `true` | include clay poker chip stacks, dealer button, card shoe, and dealt playing cards |
| `-depth depth` |  | overall table depth in meters (0 = style default) |
| `-height height` |  | table rail height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing recessed under-rail LED strip (casino/vip) or kerosene lamp flame (saloon) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for chip stacks, pot scatter, and card angles |
| `-style style` | `casino` | poker table style: casino, saloon, or vip |
| `-width width` |  | overall table width in meters (0 = style default) |

## kiln meshdrumwar

Generate procedural Japanese odaiko war drum, tribal hide battle drum, and Napoleonic military parade drum GLBs.

```sh
kiln meshdrumwar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | overall drum assembly depth in meters (> 0) |
| `-height height` | `1.8` | overall drum assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and detail variation |
| `-sticks` | `true` | include pair of drumsticks or mallets on stand or drumhead |
| `-style style` | `odaiko` | drum style: odaiko, tribal, or parade |
| `-width width` | `1.4` | overall drum assembly width in meters (> 0) |

## kiln meshaltarstone

Generate procedural druid standing-stone altar, gothic marble cathedral high altar, and obsidian ritual altar GLBs.

```sh
kiln meshaltarstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall altar depth in meters (0 uses style default) |
| `-height height` |  | overall altar height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing ritual runes, candle flames, and brazier embers |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rock weathering, moss, and rune variation |
| `-style style` | `druid` | altar style: druid, cathedral, or obsidian |
| `-width width` |  | overall altar width in meters (0 uses style default) |

## kiln meshgoatable

Generate procedural East-Asian Go/Weiqi board tables (floor goban, scholar courtyard table, and tournament table).

```sh
kiln meshgoatable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.95` | overall footprint depth along Z in meters (> 0) |
| `-height height` | `0.36` | board or tabletop height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mid-game stone layout and subtle placement variation |
| `-stones` | `true` | include mid-game black & white biconvex Go stones and stone bowls |
| `-style style` | `goban` | Go table style: goban, scholar, or tournament |
| `-width width` | `1.1` | overall footprint width along X in meters (> 0) |

## kiln meshdiningtable

Generate procedural medieval trestle, Victorian mahogany, and rustic tavern dining table GLBs (medieval, victorian, tavern).

```sh
kiln meshdiningtable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | tabletop depth in meters (0 uses style default) |
| `-height height` |  | tabletop height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing emissive candle flames on centerpiece candelabra |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle plank and prop variation |
| `-settings` | `true` | include table place settings, plates, goblets/tankards, platters, and centerpiece candelabra |
| `-style style` | `medieval` | dining table style: medieval, victorian, or tavern |
| `-width width` |  | tabletop width in meters (0 uses style default) |

## kiln meshwarhorn

Generate procedural Norse curved ox-horn, gilded royal signal horn, and monumental Dwarven runic warhorn GLBs.

```sh
kiln meshwarhorn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall horn and cradle depth in meters (0 = style default) |
| `-height height` |  | overall assembly height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for surface variation, rivets, and drapery |
| `-stand` | `true` | include carved timber, mahogany, or runic stone display cradle stand |
| `-style style` | `norse` | warhorn style: norse, royal, or dwarven |
| `-width width` |  | overall horn span width in meters (0 = style default) |

## kiln meshcraps

Generate procedural casino & speakeasy craps dice table GLBs with chip rails, bumper walls, and dice props (vegas, speakeasy, brass).

```sh
kiln meshcraps [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.5` | overall craps table depth in meters (> 0) |
| `-height height` | `1.06` | overall craps table rail height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include red casino dice, stickman curved rattan dice-hook, ON/OFF puck, and stacked player rail chips |
| `-seed seed` | `1` | deterministic PRNG seed for dice placement and chip stacks |
| `-style style` | `vegas` | craps table style: vegas, speakeasy, or brass |
| `-width width` | `3.6` | overall craps table width (length) in meters (> 0) |

## kiln meshthronechair

Generate procedural gilded royal velvet, forged-iron warlord, and Dwarven granite-and-bronze throne GLBs.

```sh
kiln meshthronechair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dais` | `true` | mount throne atop a stepped carpet-draped royal dais platform |
| `-depth depth` |  | overall throne depth in meters (0 uses style default) |
| `-height height` |  | overall throne height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for ornamental variation |
| `-style style` | `royal` | throne style: royal, iron, or dwarven |
| `-width width` |  | overall throne width in meters (0 uses style default) |

## kiln meshshogitable

Generate procedural Japanese shogi board tables (traditional floor shogiban, shogun castle lacquer set, and modern parlor club table) as GLBs.

```sh
kiln meshshogitable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.44` | overall footprint depth in meters (> 0; defaults per style when unset) |
| `-height height` | `0.28` | board playing surface height in meters (> 0; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pieces` | `true` | include 9x9 mid-game tapered pentagonal wooden shogi pieces on board and captured pieces on komadai stands |
| `-seed seed` | `1` | deterministic PRNG seed for subtle piece placement and prop variation |
| `-style style` | `traditional` | shogi table style: traditional, castle, club |
| `-width width` | `0.86` | overall footprint width in meters (> 0; defaults per style when unset) |

## kiln meshdais

Generate procedural ceremonial throne, arcane ritual, and sci-fi command dais GLBs (royal, arcane, scifi).

```sh
kiln meshdais [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `6` | overall dais depth in meters (> 0) |
| `-height height` | `1.8` | overall dais height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate corner braziers, arcane floor runes, or sci-fi holo-ring strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-steps tiers` | `3` | number of platform step tiers (2..5) |
| `-style style` | `royal` | dais style: royal, arcane, or scifi |
| `-width width` | `6` | overall dais width in meters (> 0) |

## kiln meshoctagonring

Generate procedural MMA octagon fight cage, underground chain-link fight pit, and cyberpunk energy-barrier combat octagon GLBs.

```sh
kiln meshoctagonring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive broadcast LEDs, underground floodlights, or cyber neon barriers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | fighter entry gate door swing fraction in \[0.0, 1.0\] (0.0 closed, 1.0 open) |
| `-seed seed` | `1` | deterministic PRNG seed for ringside prop placement variation |
| `-style style` | `mma` | combat octagon style: mma, underground, or cyber |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln meshwrestlingring

Generate procedural pro wrestling, championship boxing, and Lucha Libre arena ring GLBs.

```sh
kiln meshwrestlingring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | ring platform depth in meters (0 uses style default) |
| `-height height` |  | overall corner post height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate LED corner ring posts and apron broadcast strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for skirt pleat and detail variation |
| `-style style` | `pro` | ring style: pro, boxing, or lucha |
| `-width width` |  | ring platform width in meters (0 uses style default) |

## kiln meshgoalpost

Generate procedural stadium soccer goal, American football uprights, and ice hockey goal cage GLBs.

```sh
kiln meshgoalpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ball` | `true` | include sport-appropriate soccer ball, football, or hockey puck near goal mouth |
| `-depth depth` |  | goal net or gooseneck depth in meters (0 uses style default; 0.5..5.0) |
| `-height height` |  | overall goal or upright height in meters (0 uses style default; 0.8..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle net, ribbon, and ball variation |
| `-style style` | `soccer` | goalpost style: soccer, football, or hockey |
| `-width width` |  | goal mouth or upright width in meters (0 uses style default; 1.0..12.0) |

## kiln meshhoopball

Generate procedural pro arena hydraulic glass-backboard, urban street-park gooseneck, and classic school-yard fan-backboard basketball hoop GLBs.

```sh
kiln meshhoopball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ball` | `true` | include a pebbled orange basketball resting beside the base |
| `-depth depth` |  | stanchion reach depth in meters (0 uses style default) |
| `-height height` |  | overall hoop height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate red LED shot-clock digits and backboard perimeter buzzer strip on arena |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for net drape and basketball placement |
| `-style style` | `arena` | basketball hoop style: arena, street, or yard |
| `-width width` |  | backboard width in meters (0 uses style default) |

## kiln meshskatebowl

Generate procedural skatepark vert half-pipe, poured concrete bowl, and street funbox GLBs.

```sh
kiln meshskatebowl [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-board` | `true` | include a detailed skateboard resting on the deck or flat bottom |
| `-depth depth` | `10` | obstacle longitudinal depth in meters (3 to 30) |
| `-height height` | `2.4` | ramp lip or structure height in meters (0.6 to 6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for board placement and accent variation |
| `-style style` | `halfpipe` | skatepark obstacle style: halfpipe, concrete, or funbox |
| `-width width` | `6` | obstacle lateral width in meters (2 to 24) |

## kiln meshtennisnet

Generate procedural championship tennis net, urban park chain-link net, and beach volleyball court net GLBs.

```sh
kiln meshtennisnet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | assembly footprint depth in meters (0 uses style default) |
| `-height height` |  | net post height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include court props (umpire high chair, tennis rackets/balls, or beach volleyball) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-style style` | `championship` | court net style: championship, park, or volleyball |
| `-width width` |  | net post-to-post span width in meters (0 uses style default) |

## kiln meshdeform

Deform a model with a closed low-poly cage bound by mean value coordinates (Blender Mesh Deform modifier).

```sh
kiln meshdeform [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim` |  | bake the -cage file's glTF clip into one morph target per frame and a weights clip, instead of -deformed |
| `-bind method` | `mvc` | binding method: mvc (mean value coordinates) |
| `-cage file` |  | closed cage file (model or scene) at rest, the shape the target binds to (required) |
| `-clip name` |  | cage clip name to bake with -anim (default the first) |
| `-deformed file` |  | deformed cage file: the -cage mesh with its vertices moved, same parts, vertex counts and triangles |
| `-fps rate` | `30` | sample rate of the -anim bake in frames per second (1-240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-meshdeform.glb); -anim writes .glb, .fbx, .usda or .usdz |
| `-strength factor` | `1` | blend factor in \[0, 1\] between the input and the full deformation |
| `-vgroup channel` |  | limit the deformation by a per-vertex weight channel: joint:\<name> (that joint's skin weights) or color:r\|g\|b\|a (a COLOR\_0 channel) |

## kiln meshcache

Apply a PC2 or MDD vertex cache to a model as Blender's Mesh Cache modifier does, as morph targets and a weights clip or one evaluated frame, or export a model's animation to PC2 or MDD.

```sh
kiln meshcache [flags] apply|export <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache .pc2\|.mdd` |  | apply: the .pc2\|.mdd cache file to read |
| `-clip name` |  | apply: name of the baked clip (default meshcache); export: embedded clip name to sample (default the first) |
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
| `-o file` |  | apply: output file .glb (default out/\<name>-meshcache.glb); export: the .pc2 or .mdd file to write (required) |
| `-play-mode mode` | `scene` | apply: mode scene keys a clip over the cache, custom bakes the frame -eval-frame into the mesh |
| `-space space` | `object` | space of the cache positions: object (each mesh's node space) or world (against the rest-pose transforms) |
| `-up-axis axis` | `y` | the cache's up axis, which maps to Kiln's y |

## kiln meshdugout

Generate procedural stadium baseball dugouts, curved soccer team shelters, and chain-link park softball dugouts.

```sh
kiln meshdugout [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.2` | shelter depth along Z in meters (1.2 to 5) |
| `-gear` | `true` | include team gear (bats, helmets, water cooler / bottles, tactical board, equipment bag) |
| `-height height` | `2.5` | overall roof height along +Y in meters (1.8 to 4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gear placement and detail variation |
| `-style style` | `baseball` | dugout style: baseball, soccer, or park |
| `-width width` | `6` | shelter span width along X in meters (2.4 to 18) |

## kiln meshskirack

Generate procedural alpine ski and snowboard rack GLBs (lodge chalet, resort steel corral, vintage backcountry).

```sh
kiln meshskirack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall rack depth in meters (0 uses style default) |
| `-fill fraction` | `0.8` | rack slot occupancy fraction of skis, snowboards, and poles (0.0..1.0) |
| `-height height` |  | overall rack height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for equipment layout, colors, and lean angles |
| `-style style` | `lodge` | ski rack style: lodge, resort, or vintage |
| `-width width` |  | overall rack width in meters (0 uses style default) |

## kiln meshbunkbed

Generate procedural barracks, cabin, and sci-fi crew bunk bed prop GLBs (barracks, cabin, scifi).

```sh
kiln meshbunkbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bedding` | `true` | include mattresses, folded blankets, and pillows on both tiers |
| `-depth meters` | `1.05` | overall bunk bed depth along Z in meters (0.75..1.8) |
| `-height meters` | `1.9` | overall bunk bed height along Y in meters (1.4..3.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing reading sconces or sci-fi cabin LED strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle bedding and prop variation |
| `-style style` | `barracks` | bunk bed style: barracks, cabin, or scifi |
| `-width meters` | `2.05` | overall bunk bed length along X in meters (1.4..3.2) |

## kiln meshcanopybed

Generate procedural four-poster canopy bed GLBs (royal, gothic, tropical).

```sh
kiln meshcanopybed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target footprint depth in meters (0 uses style default; otherwise 0.5..10.0) |
| `-drapes` | `true` | include tied-back corner canopy curtains and top valance |
| `-height height` |  | target overall height in meters (0 uses style default; otherwise 0.5..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle fabric fold and pillow variation |
| `-style style` | `royal` | canopy bed style: royal, gothic, or tropical |
| `-width width` |  | target footprint width in meters (0 uses style default; otherwise 0.5..10.0) |

## kiln meshwardrobe

Generate procedural antique armoire, Victorian mirrored wardrobe, and tactical gear locker GLBs (armoire, victorian, locker).

```sh
kiln meshwardrobe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; otherwise 0.3..4.0) |
| `-height height` |  | target overall height in meters (0 uses style default; otherwise 0.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.25` | hinged double-door opening fraction (0.0 closed .. 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for interior garment and prop variation |
| `-style style` | `armoire` | wardrobe style: armoire, victorian, or locker |
| `-width width` |  | target overall width in meters (0 uses style default; otherwise 0.4..6.0) |

## kiln meshkitchenisland

Generate procedural kitchen and commercial chef prep island GLBs (modern, farmhouse, chef).

```sh
kiln meshkitchenisland [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1` | island depth in meters (0.65..1.8) |
| `-height height` | `0.92` | countertop height in meters (0.75..1.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include cutting board, knife block, fruit bowl, copper pots, and barstools |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and cookware variation |
| `-style style` | `modern` | kitchen island style: modern, farmhouse, or chef |
| `-width width` | `2.2` | island width in meters (1.2..4.5) |

## kiln meshvanity

Generate procedural Victorian boudoir, Hollywood backstage, and Art-Deco dressing vanity table GLBs.

```sh
kiln meshvanity [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | vanity desk depth in meters (0 uses style default) |
| `-height height` |  | total vanity height including mirror in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing perimeter makeup bulbs or table lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tabletop prop placement variation |
| `-stool` | `true` | include matching cushioned vanity stool tucked in front |
| `-style style` | `victorian` | vanity style: victorian, backstage, or artdeco |
| `-width width` |  | vanity desk width in meters (0 uses style default) |

## kiln meshbarcounter

Generate procedural pub, saloon, and neon nightclub bar counters with footrails, taps, bottles, and barstools.

```sh
kiln meshbarcounter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | counter assembly depth along Z in meters (> 0) |
| `-height height` | `1.12` | countertop height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing under-bar LED strips, tap medallions, and signage |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle, glass, and stool placement variation |
| `-stools int` | `3` | number of barstools lined up along the front rail (0..5) |
| `-style style` | `pub` | bar counter style: pub, saloon, or neon |
| `-width width` | `3.6` | counter width along X in meters (> 0) |

## kiln meshchimneystack

Generate procedural architectural chimney stack and industrial factory smokestack GLBs (victorian, factory, stone).

```sh
kiln meshchimneystack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target overall depth in meters (0 = style default) |
| `-height meters` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red aviation warning beacons on factory or hearth ember glow on stone |
| `-o file` |  | output GLB file (required) |
| `-pots int` | `3` | number of terracotta chimney pots on victorian style (1..4) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry relief, cobbles, and weathering |
| `-style style` | `victorian` | chimney style: victorian, factory, or stone |
| `-width meters` |  | target overall width in meters (0 = style default) |

## kiln meshrockingchair

Generate procedural Appalachian porch rocker, Victorian velvet parlor rocker, and woven wicker conservatory rocking chair GLBs.

```sh
kiln meshrockingchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blanket` | `true` | include draped throw blanket folded over backrest or armrest |
| `-depth depth` |  | overall rocking chair depth in meters (0 uses style default) |
| `-height height` |  | overall rocking chair height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for wood, weave, and drape variation |
| `-style style` | `porch` | rocking chair style: porch, victorian, or wicker |
| `-tilt degrees` |  | rocking pitch angle in degrees (-12 to 12, positive tilts backward) |
| `-width width` |  | overall rocking chair width in meters (0 uses style default) |

## kiln meshshowerstall

Generate procedural walk-in shower stall GLBs (modern, locker, vintage) with tiled walls, drain pan, plumbing, niche, and glass door or curtain.

```sh
kiln meshshowerstall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall stall depth in meters (0 uses style default) |
| `-height height` |  | enclosure wall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.25` | glass door swing or curtain pull-back open factor in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for tile and finish variation |
| `-style style` | `modern` | shower stall style: modern, locker, or vintage |
| `-width width` |  | overall stall width in meters (0 uses style default) |

## kiln meshdiningchair

Generate procedural dining chair GLBs (carved medieval oak banquet chair, steam-bent Parisian bistro chair, and Scandinavian walnut wishbone chair).

```sh
kiln meshdiningchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cushion` | `true` | include tied or upholstered seat pad cushion |
| `-depth depth` | `0.52` | chair seat reference depth in meters (> 0) |
| `-height height` | `0.94` | overall chair height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic variation |
| `-style style` | `medieval` | chair style: medieval, bistro, or modern |
| `-width width` | `0.5` | chair seat reference width in meters (> 0) |

## kiln meshchaiselounge

Generate procedural chaise lounge furniture GLBs (victorian, modern, resort) with sculpted cushions, style frames, and optional bolster pillow.

```sh
kiln meshchaiselounge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall head-to-foot depth in meters (0 uses style default) |
| `-height height` |  | overall backrest height above floor in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillow` | `true` | include cylindrical bolster pillow or headrest cushion at head end |
| `-seed seed` | `1` | deterministic PRNG seed for upholstery and finish variation |
| `-style style` | `victorian` | chaise lounge style: victorian, modern, or resort |
| `-width width` |  | overall seat width in meters (0 uses style default) |

## kiln mesharmchair

Generate procedural wingback club, mid-century molded-plywood lounge, and medieval castle velvet armchair GLBs with optional matching ottoman.

```sh
kiln mesharmchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.92` | armchair seat-to-back depth in meters (> 0) |
| `-height height` | `1.06` | armchair backrest height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ottoman` | `true` | include matching footstool ottoman positioned in front of the armchair |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cushion loft and tuft variation |
| `-style style` | `wingback` | armchair style: wingback, lounge, or castle |
| `-width width` | `0.9` | armchair overall width in meters (> 0) |

## kiln meshweaponlocker

Generate procedural tactical, sci-fi, and police armory weapon locker GLBs (military, scifi, police).

```sh
kiln meshweaponlocker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.62` | cabinet depth in meters (0.38..1.60) |
| `-height height` | `2.05` | cabinet height in meters (1.20..3.20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing internal rack LEDs and keypad status indicators |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.65` | hinged double door opening fraction (0.0 closed .. 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for weapon and gear micro-variation |
| `-style style` | `military` | weapon locker style: military, scifi, or police |
| `-width width` | `1.2` | cabinet width in meters (0.60..3.00) |

## kiln meshammocrate

Generate procedural olive-drab wooden military ammo crate, rugged polymer pelican tactical case, and sci-fi armored plasma ordnance pod GLBs.

```sh
kiln meshammocrate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | crate body depth in meters (0 uses style default) |
| `-height height` |  | closed crate height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing status lock LEDs and plasma charge canisters on scifi style |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.65` | hinged lid opening fraction in \[0, 1\] (0 closed, 1 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for interior ordnance and surface variation |
| `-style style` | `wood` | ammo crate style: wood, tactical, or scifi |
| `-width width` |  | crate body width in meters (0 uses style default) |

## kiln meshcryochamber

Generate procedural sci-fi cryosleep stasis pod, deep-space sleeper coffin, and industrial bio-cryo tank GLBs (vertical, horizontal, industrial).

```sh
kiln meshcryochamber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | chamber depth in meters (0 uses style default; 0.50..4.00) |
| `-height height` |  | chamber height in meters (0 uses style default; 0.60..4.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing ice-blue stasis interior lights, frost rings, and vitals telemetry screen |
| `-o file` |  | output GLB file (required) |
| `-open opening` |  | frosted-glass canopy hatch opening factor (0.0 closed .. 1.0 open) |
| `-seed seed` | `1` | deterministic PRNG seed for telemetry readouts, hose sag, and gauge angles |
| `-style style` | `vertical` | cryo chamber style: vertical, horizontal, or industrial |
| `-width width` |  | chamber width in meters (0 uses style default; 0.50..4.50) |

## kiln meshmedcabinet

Generate procedural first-aid, sci-fi bio-gel, and vintage hospital medical cabinet GLBs.

```sh
kiln meshmedcabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cabinet depth in meters (0 uses style default) |
| `-height height` |  | cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing status cross, bio-gel light, or diagnostic screen |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.45` | hinged door opening fraction in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for interior supply placement |
| `-style style` | `firstaid` | cabinet style: firstaid, scifi, or vintage |
| `-width width` |  | cabinet width in meters (0 uses style default) |

## kiln meshconsoledesk

Generate procedural command-center console desk GLBs (bridge, bunker, security).

```sh
kiln meshconsoledesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.05` | overall console desk depth along Z in meters (> 0) |
| `-height height` | `1.38` | overall console desk height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing telemetry screens, illuminated tactical buttons, and warning lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `bridge` | console desk style: bridge, bunker, or security |
| `-width width` | `2.4` | overall console desk width along X in meters (> 0) |

## kiln meshradarconsole

Generate procedural tactical radar operator console GLBs (naval CIC PPI, ATC dual-scope desk, sci-fi tactical scanner).

```sh
kiln meshradarconsole [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blips blips` | `6` | number of glowing radar target blips (0..24) |
| `-depth depth` |  | overall console depth in meters (0 uses style default) |
| `-height height` |  | overall console height in meters (0 uses style default) |
| `-hood` | `true` | include anti-glare radar scope hood |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: navy, charcoal, olive, titanium, or ivory (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-rack` | `true` | include side equipment rack and cooling vents |
| `-seed seed` | `1` | deterministic PRNG seed for blip placement, LED states, and toggle positions |
| `-style style` | `naval` | console style: naval, atc, or scifi |
| `-sweep angle` | `42` | radar sweep beam angle in degrees (0..360) |
| `-width width` |  | overall console width in meters (0 uses style default) |

## kiln meshtorpedorack

Generate procedural submarine torpedo storage rack, loading cradle, and photon torpedo magazine bay GLBs (wwii, modern, scifi).

```sh
kiln meshtorpedorack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clamps` | `true` | include hinged cradle retaining clamps, bolts, and saddle liners |
| `-height height` |  | overall rack height in meters (0 uses style/tier default) |
| `-hoist` | `true` | include overhead hoist rail, trolley, winch drum, and lifting slings |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall rack length in meters (0 uses style default) |
| `-loading state` | `stowed` | loading state: stowed, loading, or ready |
| `-material preset` | `auto` | material preset: auto, naval-steel, olive-drab, weathered-iron, stealth-grey, or titanium-holo |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical variation |
| `-slots slots` | `2` | number of horizontal torpedo slots per tier (1..4) |
| `-style style` | `wwii` | torpedo rack style: wwii, modern, or scifi |
| `-tiers tiers` | `2` | number of vertical storage tiers (1..4) |
| `-torpedoes torpedoes` | `-1` | number of loaded torpedoes (-1 fills all slots, 0..tiers\*slots) |
| `-width width` |  | overall rack bay width in meters (0 uses style/slot default) |

## kiln meshsonarstation

Generate procedural submarine hydrophone sonar console, bathymetry cartography desk, and abyssal sensor station GLBs.

```sh
kiln meshsonarstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall station depth in meters (0 uses style default) |
| `-headphones` | `true` | include acoustic headphones hung on a side hook with coiled cord |
| `-height height` |  | overall station height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive waterfall spectrogram, bearing dial, and frequency indicators |
| `-material preset` | `naval` | material preset: naval, vintage, titanium, or weathered |
| `-out file` |  | output GLB file (required) |
| `-recorder mode` | `auto` | secondary display mode: auto, stripchart, or monitors |
| `-seed seed` | `1` | deterministic PRNG seed for spectrogram traces, bearing angle, and switch positions |
| `-style style` | `submarine` | station style: submarine, bathymetry, or abyssal |
| `-width width` |  | overall station width in meters (0 uses style default) |

## kiln meshdeskoffice

Generate procedural executive mahogany, modern standing dual-monitor, and retro noir detective office desk GLBs.

```sh
kiln meshdeskoffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clutter clutter` | `true` | include desktop clutter props (books, folders, phone, mug, keyboard/mouse) |
| `-depth depth` |  | desk depth in meters (0 uses style default) |
| `-drawers drawers` | `3` | pedestal drawers per side for executive/detective (1..4) |
| `-height height` |  | desk surface height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp lamp` | `true` | include banker or desk lamp (defaults to false for standing) |
| `-material preset` |  | material preset: mahogany, walnut, oak, modern-white, or noir-steel (default depends on style) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop placement variation |
| `-style style` | `executive` | desk style: executive, standing, or detective |
| `-width width` |  | desk width in meters (0 uses style default) |

## kiln meshfilecabinet

Generate procedural office and archive filing cabinet GLBs with open drawers, hanging folders, label frames, and locks (steel, library, vault).

```sh
kiln meshfilecabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.64` | overall cabinet depth in meters (> 0) |
| `-drawers drawer` | `4` | number of vertical drawer rows (1..6) |
| `-height height` | `1.32` | overall cabinet height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: enamel, charcoal, oak, walnut, or armored (empty uses style default) |
| `-open drawer` | `0.45` | pull-out fraction for the open drawer (0.0..0.85) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for folder and card tab variation |
| `-style style` | `steel` | cabinet style: steel, library, or vault |
| `-width width` | `0.48` | overall cabinet width in meters (> 0) |

## kiln meshcoffeetable

Generate procedural living-room coffee table GLBs (modern glass & walnut, rustic iron-banded trunk, Japanese low kotatsu).

```sh
kiln meshcoffeetable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | table depth in meters (0 uses style default) |
| `-drawer` | `true` | include under-top storage drawer (modern), brass trunk clasps (rustic), or under-table heater unit (kotatsu) |
| `-height height` |  | tabletop height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` |  | hardwood material preset: walnut, oak, cherry, cedar, or ebony (default depends on style) |
| `-out file` |  | output GLB file (required) |
| `-props` | `true` | include tabletop props (stacked art books, ceramic tray, and mug) |
| `-seed seed` | `1` | deterministic PRNG seed for tabletop prop placement and subtle variation |
| `-shelf` | `true` | include lower slatted shelf (modern), base rail plinth (rustic), or quilted futon skirt (kotatsu) |
| `-style style` | `modern` | coffee table style: modern, rustic, or kotatsu |
| `-width width` |  | table width in meters (0 uses style default) |

## kiln meshstasisvat

Generate procedural bio-containment stasis vat and cloning tube GLBs (biopod, cloning, hazmat).

```sh
kiln meshstasisvat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.4` | overall footprint depth in meters (> 0) |
| `-height height` | `2.6` | overall chamber height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing bio-status monitor, fluid backlight, and status LEDs |
| `-material material` | `clinical` | surface material preset: clinical, biohazard, xenotech, or weathered |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for internal bubbles and specimen silhouette variation |
| `-style style` | `cloning` | stasis vat style: biopod, cloning, or hazmat |
| `-width width` | `1.4` | overall footprint width in meters (> 0) |

## kiln meshprinteroffice

Generate procedural office copier, wide-format blueprint plotter, and retro dot-matrix printer GLBs.

```sh
kiln meshprinteroffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall printer depth in meters (0 uses style default) |
| `-height height` |  | overall printer height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing LCD control panel and status indicator LEDs |
| `-material preset` |  | material preset: office, charcoal, beige, industrial, or cleanroom (empty uses style default) |
| `-open` |  | articulate scanner lid or print-zone hood open and extend paper trays |
| `-out file` |  | output GLB file (required) |
| `-paper` | `true` | include stacked paper trays, rolled blueprint media, or fanfold continuous paper |
| `-seed seed` | `1` | deterministic PRNG seed for printhead position and paper sheet variation |
| `-style style` | `copier` | printer style: copier, plotter, or dotmatrix |
| `-width width` |  | overall printer width in meters (0 uses style default) |

## kiln meshserverblade

Generate procedural data center blade server rack, liquid-cooled AI GPU supercomputer, and retro mainframe tape-drive cabinet GLBs.

```sh
kiln meshserverblade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades slots` | `12` | number of horizontal blade/node slots (4..24) |
| `-depth depth` | `1.1` | overall cabinet depth along Z in meters (> 0) |
| `-height height` | `2.1` | overall cabinet height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive status and activity LED arrays |
| `-material material` | `obsidian` | surface material preset: obsidian, titanium, cleanroom, or retro |
| `-open` |  | swing the front perforated mesh/glass door open to expose interior bays |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for LED activity patterns, cable routing, and tape reel angles |
| `-style style` | `enterprise` | cabinet style: enterprise, liquid, or mainframe |
| `-width width` | `0.8` | overall cabinet width along X in meters (> 0) |

## kiln meshairlockdoor

Generate procedural pressurized starship airlock, submarine wheel-dogged bulkhead, and bunker blast vault door GLBs.

```sh
kiln meshairlockdoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | overall bulkhead frame depth along Z in meters (> 0) |
| `-height height` | `2.8` | overall assembly height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing status indicator, keypad display, and hazard beacon |
| `-material material` | `steel` | surface material preset: steel, titanium, naval, weathered, or ceramic |
| `-open fraction` |  | door leaf opening fraction (0.0..1.0) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bolt, conduit, and detail variation |
| `-style style` | `starship` | airlock door style: starship, submarine, or bunker |
| `-width width` | `2.6` | overall assembly width along X in meters (> 0) |

## kiln meshgeneratorpod

Generate procedural field and portable power generator pod GLBs (diesel, fusion, portable).

```sh
kiln meshgeneratorpod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.95` | overall generator pod depth in meters (> 0) |
| `-height height` | `1.25` | overall generator pod height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate status LEDs, backlit gauges, and fusion containment coils |
| `-material preset` |  | material preset: olive, desert, safety, scifi, or weathered (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for control switch, gauge, and hardware variation |
| `-style style` | `diesel` | generator pod style: diesel, fusion, or portable |
| `-width width` | `1.6` | overall generator pod width in meters (> 0) |

## kiln meshmissilepod

Generate procedural tactical missile launcher pod GLBs (sam, rocket, vls).

```sh
kiln meshmissilepod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `4` | missile tube grid columns (1..6) |
| `-depth depth` | `2.6` | overall launcher footprint depth in meters (> 0) |
| `-elev angle` | `32` | launcher elevation angle in degrees (0..85) |
| `-height height` | `2.4` | overall launcher height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing targeting optic and launch-ready status LEDs |
| `-material preset` | `olive` | armor finish preset: olive, desert, gunmetal, arctic, or scifi |
| `-out file` |  | output GLB file (required) |
| `-rows rows` | `2` | missile tube grid rows (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for warhead stagger and rivet detail |
| `-style style` | `sam` | launcher style: sam, rocket, or vls |
| `-width width` | `2.2` | overall launcher footprint width in meters (> 0) |

## kiln meshflakcannon

Generate procedural anti-aircraft flak cannon and point-defense turret GLBs (wwii, naval, scifi).

```sh
kiln meshflakcannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-elev angle` | `35` | barrel elevation angle in degrees (-10..85) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` | `auto` | surface material preset: auto, feldgrau, olive, navalgray, desert, arctic, stealth, or orbital |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bolt, conduit, and ammo-detail variation |
| `-style style` | `wwii` | flak cannon style: wwii, naval, or scifi |
| `-width width` |  | target overall width in meters (0 uses style default) |
| `-yaw yaw` |  | turret traverse yaw in degrees (-360..360) |

## kiln meshartillerygun

Generate procedural field artillery howitzer, WWII anti-tank gun with sloped shield, and sci-fi railgun siege cannon GLBs.

```sh
kiln meshartillerygun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elev angle` | `15` | barrel elevation angle in degrees (-5..70) |
| `-height height` |  | target overall height in meters (0 uses style default; 1.0..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | target overall length in meters (0 uses style default; 2.5..16.0) |
| `-material preset` |  | material preset: olive, desert, german\_gray, winter, scifi\_dark, or scifi\_white (default: style preset) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-style style` | `howitzer` | artillery style: howitzer, wwii, or railgun |
| `-width width` |  | target overall width in meters (0 uses style default; 1.2..8.0) |

## kiln meshbarricadewall

Generate procedural concrete Jersey/T-wall barrier, stacked sandbag trench barricade, and sci-fi energy/ballistic riot shield wall GLBs.

```sh
kiln meshbarricadewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage damage` | `0.2` | battle damage and wear level in \[0.0, 1.0\] |
| `-depth depth` |  | overall wall depth in meters (0 uses style default; 0.3..6.0) |
| `-height height` |  | overall wall height in meters (0 uses style default; 0.5..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing energy barrier field, perimeter beacons, or field lights |
| `-material material` |  | surface material preset: weathered, desert, urban, military, or tactical (default: style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for damage, sandbag stacking, and variations |
| `-struts` | `true` | include deployable rear stabilizing struts / outriggers |
| `-style style` | `concrete` | barricade wall style: concrete, sandbag, or scifi |
| `-toprail string` |  | top rail attachment: wire, chevron, or none (default: style default) |
| `-viewport` | `true` | include recessed firing slit / viewing viewport embrasure |
| `-width width` |  | overall wall width in meters (0 uses style default; 0.8..12.0) |

## kiln meshfieldtent

Generate procedural military command tent, inflatable field hospital shelter, and war-camp pavilion GLBs.

```sh
kiln meshfieldtent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters including guy-lines (0 uses style default; 1.8..32.0) |
| `-height height` |  | overall height in meters including chimney/finial (0 uses style default; 1.6..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `auto` | canopy material preset: auto, olive, tan, white, crimson, royal, or weathered |
| `-open` | `true` | roll back entrance flaps to open the tent doorway |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cloth sag, stake tilt, and banner wave |
| `-style style` | `military` | field tent style: military, medical, or pavilion |
| `-width width` |  | overall footprint width in meters including guy-lines (0 uses style default; 1.8..24.0) |

## kiln meshsnipernest

Generate procedural tactical sniper hide and overwatch nest GLBs (urban, forest, desert).

```sh
kiln meshsnipernest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-camo-net` | `true` | include draped camouflage netting canopy and support poles |
| `-depth depth` |  | overall nest depth in meters (0 uses style default; 1.4..12.0) |
| `-height height` |  | overall nest height in meters (0 uses style default; 0.8..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: urban, woodland, arid, winter, or night (default: style preset) |
| `-out file` |  | output GLB file (required) |
| `-props` | `true` | include shooting mat, tripod spotting scope, ammo box, and radio pack props |
| `-seed seed` | `1` | deterministic PRNG seed for cover and prop variation |
| `-style style` | `urban` | sniper nest style: urban, forest, or desert |
| `-width width` |  | overall nest width in meters (0 uses style default; 1.2..10.0) |

## kiln meshcontrolpanel

Generate procedural wall-mounted industrial switchgear, sci-fi starship door-lock terminal, and nuclear analog meter control panel GLBs.

```sh
kiln meshcontrolpanel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.06..1.00) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.25..2.80) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive display screen, status LEDs, and indicator lamps |
| `-material material` | `steel` | enclosure material preset: steel, enamel, titanium, weathered, or hazard |
| `-open angle` |  | hinged service cover door opening angle in degrees (0..135) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for dial readings, switch angles, and indicator variation |
| `-style style` | `industrial` | panel style: industrial, scifi, or nuclear |
| `-width width` |  | target overall width in meters (0 uses style default; 0.20..2.50) |

## kiln meshturbinejet

Generate procedural aircraft and sci-fi jet turbine engine GLBs (turbofan, fighter, plasma).

```sh
kiln meshturbinejet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades count` | `18` | compressor fan blade count (6..48) |
| `-diameter diameter` |  | nacelle outer diameter in meters (0 uses style default; or 0.4..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | engine length in meters (0 uses style default; or 1.0..18.0) |
| `-lit` |  | enable glowing afterburner or plasma exhaust core |
| `-material preset` | `default` | material preset: default, airline, stealth, titanium, weathered, or scifi |
| `-mount structure` | `pylon` | mounting structure: pylon or stand |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plumbing, fasteners, and trim variation |
| `-style style` | `turbofan` | engine style: turbofan, fighter, or plasma |

## kiln meshsolararray

Generate procedural ground-mount tracking solar farm, deployable orbital gold-foil wing, and off-grid camp solar array GLBs (ground, orbital, camp).

```sh
kiln meshsolararray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | overall array depth in meters (0.4..25.0) |
| `-height height` | `2.8` | overall installation height in meters (0.3..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate inverter charge-status and telemetry LEDs |
| `-material preset` |  | material preset: monocrystalline, polycrystalline, orbital-gold, or tactical-matte (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cell variation and cable routing |
| `-style style` | `ground` | solar array style: ground, orbital, or camp |
| `-tilt tilt` | `32` | panel elevation tilt angle in degrees (-85..85) |
| `-width width` | `4.8` | overall array width in meters (0.6..40.0) |

## kiln meshforkliftprop

Generate procedural warehouse electric, rough-terrain yard, and sci-fi zero-G cargo exoloader forklift GLBs (warehouse, yard, scifi).

```sh
kiln meshforkliftprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall canopy/mast height in meters (0 uses style default, else 1.4..5.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall forklift length in meters (0 uses style default, else 1.4..7.0) |
| `-lift elevation` | `0.15` | normalized fork carriage elevation (0.0..1.0) |
| `-lit` | `true` | enable emissive amber strobe beacon and work headlights |
| `-material preset` |  | body finish preset: safety-yellow, industrial-orange, military-olive, steel-grey, or scifi-white (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tire tread and hardware variation |
| `-style style` | `warehouse` | forklift style: warehouse, yard, or scifi |
| `-width width` |  | overall chassis width in meters (0 uses style default, else 0.7..4.0) |

## kiln meshhoverbike

Generate procedural sci-fi and cyberpunk hoverbike speeder GLBs (cyberpunk, recon, wasteland).

```sh
kiln meshhoverbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall speeder height in meters (0 uses style default; else in \[0.6, 2.2\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall speeder length in meters (0 uses style default; else in \[1.8, 6.0\]) |
| `-lit` | `true` | enable glowing plasma vents, anti-grav repulsor rings, headlights, and HUD |
| `-material preset` |  | material preset: carbon, desert, rust, chrome, matte, or neon (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, vent, and greeble variation |
| `-skids` | `true` | deploy retractable landing skids (false retracts skids into underbelly) |
| `-style style` | `cyberpunk` | hoverbike style: cyberpunk, recon, or wasteland |
| `-width width` |  | overall speeder width in meters (0 uses style default; else in \[0.6, 2.5\]) |

## kiln meshdrillrig

Generate procedural mining and deep-core drill rig GLBs (core, quarry, asteroid).

```sh
kiln meshdrillrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.4` | overall rig chassis depth in meters (1.5..20.0) |
| `-height height` | `6.2` | derrick mast height in meters (2.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing warning beacon, work lamps, and plasma/console emissives |
| `-material preset` |  | material preset: industrial, weathered, military, or scifi (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and auger rotation variation |
| `-style style` | `core` | drill rig style: core, quarry, or asteroid |
| `-width width` | `3.2` | overall rig footprint width in meters (1.2..16.0) |

## kiln meshtankturret

Generate procedural armored tank turret and heavy gun emplacement GLBs (mbt, wwii, scifi).

```sh
kiln meshtankturret [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elev elevation` | `5` | main cannon barrel elevation in degrees (-15..45) |
| `-height height` |  | turret hull height in meters (0 = style default, or 0.6..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | turret hull length in meters (0 = style default, or 2.0..10.0) |
| `-lit` | `true` | enable glowing targeting laser, optic reticles, and sci-fi gauss coils |
| `-material preset` | `auto` | armor paint preset: auto, olive, desert, winter, urban, steel, or stealth |
| `-open fraction` |  | commander cupola hatch opening fraction (0.0..1.0) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `mbt` | turret style: mbt, wwii, or scifi |
| `-width width` |  | turret hull width in meters (0 = style default, or 1.5..8.0) |

## kiln meshanalysis

Run Blender's Mesh Analysis on each mesh part: overhang, wall thickness, self-intersections, quad distortion and sharp edges, with an optional heatmap preview.

```sh
kiln meshanalysis [flags] <input.glb>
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
| `-o png` |  | write a heatmap preview png of one analysis, flagged faces blue (mild) to red (worst), the rest grey |
| `-overhang-max degrees` | `45` | and at most this many degrees |
| `-overhang-min degrees` |  | flag faces whose normal is at least this many degrees from the axis |
| `-sharp-max degrees` | `180` | and at most this many degrees |
| `-sharp-min degrees` | `90` | flag edges whose faces meet at least this many degrees apart |
| `-show analysis` |  | analysis the preview colours (default the first one run; needs -o) |
| `-size WxH` | `640x360` | preview size WxH (needs -o) |
| `-thickness-max metres` | `0.1` | and at most this thick, in metres |
| `-thickness-min metres` |  | flag walls at least this thick, in metres |
| `-thickness-samples N` | `1` | thickness rays cast per face, N in \[1, 64\]; the thinnest wins |

## kiln meshmechlegs

Generate procedural bipedal and quadruped mech lower-chassis walker legs GLBs (reverse, biped, quad).

```sh
kiln meshmechlegs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall stance depth in meters (0 uses style default; otherwise 0.5..40.0) |
| `-height height` |  | overall mech legs height to turret ring in meters (0 uses style default; otherwise 0.5..40.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing servo status rings and chassis warning indicators |
| `-material preset` |  | armor material preset: military, industrial, desert, arctic, stealth, or crimson (default depends on style) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for armor panel and conduit variation |
| `-stride stride` |  | walking stride pose offset in \[0.0, 1.0\] (0 = neutral stance, 1 = full stride) |
| `-style style` | `reverse` | mech legs style: reverse, biped, or quad |
| `-width width` |  | overall stance width in meters (0 uses style default; otherwise 0.5..40.0) |

## kiln meshcargotruck

Generate procedural military 6x6 canvas-canopy trucks, commercial box-van delivery trucks, and sci-fi armored logistics haulers as GLBs (military, boxvan, scifi).

```sh
kiln meshcargotruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axles axles` |  | number of axles: 2 (4-wheel) or 3 (6-wheel); 0 uses style default |
| `-height height` |  | overall truck height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall truck length along Z in meters (0 uses style default) |
| `-lit` | `true` | enable emissive headlights, clearance markers, and taillights |
| `-material preset` |  | material preset: olive, desert, arctic, white, express, titanium, or hazard (empty uses style default) |
| `-o string` |  | alias for -out |
| `-open` |  | open hinged tailgate, rear cargo doors, or armored loading ramp |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for canopy, tread, and cargo variation |
| `-style style` | `military` | truck style: military, boxvan, or scifi |
| `-width width` |  | overall truck width along X in meters (0 uses style default) |

## kiln meshbridgearch

Generate procedural modular stone viaduct, riveted steel truss, and Japanese timber taiko-bashi arch bridge GLBs.

```sh
kiln meshbridgearch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arches count` |  | arch span count (1..6; 0 uses style default) |
| `-height height` |  | bridge height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall bridge length along X in meters (0 uses style default) |
| `-lit` |  | add bridge lanterns with warm emissive glow |
| `-material preset` |  | material preset: granite, sandstone, weathered, riveted, rusted, vermilion, or cedar (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, plank, and weathering variation |
| `-style style` | `stone` | bridge style: stone, steel, or timber |
| `-width width` |  | roadway width along Z in meters (0 uses style default) |

## kiln meshcargoplane

Generate procedural tactical military, bush, and dropship cargo aircraft GLBs (military, bush, dropship).

```sh
kiln meshcargoplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall tail-tip height in meters (0 = style default, or 3.5..20.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall fuselage length in meters (0 = style default, or 10.0..60.0) |
| `-lit` | `true` | enable glowing cockpit avionics, cargo bay lights, and navigation strobes |
| `-material material` | `auto` | livery material preset: auto, olive, arctic, desert, stealth, or civilian |
| `-open fraction` | `0.35` | rear loading ramp lowering fraction in \[0.0, 1.0\] (0 = sealed, 1 = lowered) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rotor phase and cargo variation |
| `-style style` | `military` | cargo aircraft style: military, bush, or dropship |
| `-wingspan wingspan` |  | overall wingspan in meters (0 = style default, or 12.0..70.0) |

## kiln meshsilobunker

Generate procedural missile silo and underground bunker hatch GLBs (icbm, pillbox, orbital).

```sh
kiln meshsilobunker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall apron depth in meters (0 uses style default; 6.0..80.0) |
| `-height height` |  | superstructure height in meters (0 uses style default; 2.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive perimeter warning strobe lights and interior shaft illumination |
| `-material preset` | `concrete` | material preset: concrete, weathered, olive, arctic, or titanium |
| `-open fraction` | `0.35` | blast door opening fraction in \[0.0, 1.0\] (0 = sealed, 1 = fully open) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, bollard, and hardware variation |
| `-style style` | `icbm` | silo bunker style: icbm, pillbox, or orbital |
| `-width width` |  | overall apron width in meters (0 uses style default; 6.0..60.0) |

## kiln meshfueltanker

Generate procedural highway fuel tanker semi-trailer, military airfield aviation-fuel bowser, and sci-fi cryo-propellant sphere hauler GLBs.

```sh
kiln meshfueltanker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall tanker height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall tanker length in meters (0 uses style default) |
| `-lit` |  | enable emissive marker, clearance, tail, and hazard warning lights |
| `-material preset` | `auto` | tank shell material preset: auto, stainless, painted, olive, cryo, or weathered |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for valve, gauge, and hardware variation |
| `-style style` | `highway` | fuel tanker style: highway, airfield, or cryo |
| `-width width` |  | overall tanker width in meters (0 uses style default) |

## kiln meshcranetower

Generate procedural construction and shipyard tower crane GLBs (hammerhead, luffing, gantry).

```sh
kiln meshcranetower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | mast or portal height in meters (0 uses style default; 12..120) |
| `-jib length` |  | main jib or boom length in meters (0 uses style default; 12..100) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red aviation obstruction lights and cab floodlights |
| `-material preset` | `yellow` | paint preset: yellow, red, blue, orange, or weathered |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural micro-detail |
| `-style style` | `hammerhead` | tower crane style: hammerhead, luffing, or gantry |
| `-trolley fraction` | `0.55` | trolley position fraction along jib in \[0.0, 1.0\] |
| `-width width` |  | mast section or gantry rail span width in meters (0 uses style default; 1.2..48) |
| `-yaw angle` |  | jib slew rotation angle in degrees (-180..180) |

## kiln meshhelipadprop

Generate procedural helipad and VTOL landing deck platform GLBs (rooftop, military, scifi).

```sh
kiln meshhelipadprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-diameter diameter` | `16` | landing deck outer diameter in meters (8.0..36.0) |
| `-height height` | `2.4` | elevated deck height above ground in meters (0.25..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing perimeter touchdown beacons and mast obstruction lights |
| `-material preset` | `auto` | deck material preset: auto, concrete, steel, marston, or composite |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for equipment layout and windsock heading |
| `-shape shape` | `octagon` | landing deck planform shape: octagon or circle |
| `-style style` | `rooftop` | helipad style: rooftop, military, or scifi |
| `-width width` |  | optional lateral deck width override in meters (0 = match diameter; 8.0..36.0) |

## kiln meshlaunchramp

Generate procedural vehicle launch ramp GLBs (stunt, motocross, scifi).

```sh
kiln meshlaunchramp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curve factor` | `0.55` | ramp profile concavity factor in \[0.0, 1.0\] (0 = straight wedge, 1 = steep kicker) |
| `-guardrails` | `true` | include side safety guardrails and chevron guide strips |
| `-height height` |  | takeoff lip height in meters (0 uses style default; 1.0..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall ramp length in meters (0 uses style default; 4.0..40.0) |
| `-lit` | `true` | enable glowing directional boost chevrons and edge runway lights |
| `-material preset` |  | material preset: steel, timber, alloy, weathered, or neon (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and surface detail variation |
| `-style style` | `stunt` | launch ramp style: stunt, motocross, or scifi |
| `-width width` |  | overall ramp deck width in meters (0 uses style default; 2.0..20.0) |

## kiln meshshipanchor

Generate procedural nautical and naval ship anchor GLBs (admiralty, stockless, grapnel).

```sh
kiln meshshipanchor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain` | `true` | include heavy coiled stud-link anchor chain attached to the shackle ring |
| `-depth meters` |  | target depth in meters (0 uses style default) |
| `-height meters` |  | target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | metal material preset: iron, naval\_steel, bronze, rusted, or galvanized (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for chain lay and barnacle clustering |
| `-style style` | `admiralty` | anchor style: admiralty, stockless, or grapnel |
| `-wear wear` | `0.25` | corroded barnacle and patina wear intensity in \[0.0, 1.0\] |
| `-width meters` |  | target width in meters (0 uses style default) |

## kiln meshbuoymarker

Generate procedural maritime navigation, offshore weather sensor, and naval mooring buoy GLBs (channel, weather, mooring).

```sh
kiln meshbuoymarker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-diameter diameter` |  | float hull diameter in meters (0 uses style default; 0.8..8.0) |
| `-height height` |  | overall buoy height in meters (0 uses style default; 1.5..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing top Fresnel navigation beacon lantern |
| `-material preset` |  | material preset: port-red, starboard-green, hazard-yellow, naval-grey, or weathered-steel (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rivet, weathering, and sensor orientation variation |
| `-style style` | `channel` | buoy style: channel, weather, or mooring |

## kiln meshlighthouseprop

Generate procedural coastal lighthouse tower and beacon GLBs (coastal, skeletal, scifi).

```sh
kiln meshlighthouseprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-radius radius` | `3.2` | foundation plinth radius in meters (1.2..12.0) |
| `-height height` | `22` | overall tower height in meters (8.0..80.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the rotating Fresnel lens or laser beacon core |
| `-material preset` |  | material preset: classic, weathered, iron, titanium, or granite (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for lens angle and detail variation |
| `-style style` | `coastal` | lighthouse style: coastal, skeletal, or scifi |

## kiln meshteleporterpad

Generate procedural sci-fi and arcane teleporter pad GLBs (starship, quantum, arcane).

```sh
kiln meshteleporterpad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-diameter diameter` | `4.4` | overall platform diameter in meters (2.0..14.0) |
| `-height height` | `3.6` | overall pylon or arch height in meters (1.6..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing teleportation disc, emitter rings, conduits, and focus nodes |
| `-material material` | `default` | surface material preset: default, titanium, obsidian, brass, marble, or rust |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, rune, and crystal variation |
| `-style style` | `starship` | teleporter pad style: starship, quantum, or arcane |

## kiln meshhologramtable

Generate procedural sci-fi tactical war-room hologram table GLBs.

```sh
kiln meshhologramtable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall table depth in meters (0 = style default; otherwise in \[1.2, 6.0\]) |
| `-height height` |  | overall table height in meters (0 = style default; otherwise in \[0.7, 2.5\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | project floating translucent holographic display and illuminate emitter accents |
| `-material material` |  | chassis material preset: titanium, obsidian, military, cyber, or brass (empty = style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for holographic projection and panel layout |
| `-style style` | `starmap` | hologram table style: starmap, terrain, or citygrid |
| `-width width` |  | overall table width in meters (0 = style default; otherwise in \[1.2, 6.0\]) |

## kiln meshreactorcore

Generate procedural sci-fi warp core, toroidal tokamak fusion chamber, and heavy-water fission reactor GLBs.

```sh
kiln meshreactorcore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-catwalk` | `true` | include circular service catwalk with safety railings and access ladder |
| `-coils count` |  | magnetic containment coil ring count (0 = style default; otherwise in \[3, 16\]) |
| `-diameter diameter` |  | overall reactor diameter in meters (0 = style default; otherwise in \[2.0, 24.0\]) |
| `-height height` |  | overall reactor height in meters (0 = style default; otherwise in \[2.5, 32.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing plasma/Cherenkov energy core and radiation status beacons |
| `-material preset` | `titanium` | material preset: titanium, industrial, copper, ceramic, or weathered |
| `-out file` |  | output GLB file (required) |
| `-pipes count` |  | heavy coolant manifold pipe count (0 = style default; otherwise in \[2, 12\]) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, valve, and hardware variation |
| `-style style` | `warp` | reactor core style: warp, tokamak, or fission |

## kiln meshgantrybridge

Generate procedural industrial overhead catwalk, highway truss sign gantry, and sci-fi hangar boarding gantry bridge GLBs (catwalk, highway, hangar).

```sh
kiln meshgantrybridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | clearance height to deck underside in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable overhead floodlight pods, sign illuminators, and warning beacons |
| `-material preset` | `galvanized` | steel surface preset: galvanized, weathered, painted, or titanium |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sign layouts, conduit runs, and fixture details |
| `-span span` |  | bridge clear span along X in meters (0 uses style default) |
| `-style style` | `catwalk` | gantry bridge style: catwalk, highway, or hangar |
| `-width width` |  | bridge deck width along Z in meters (0 uses style default) |

## kiln meshpatrolboat

Generate procedural tactical riverine gunboat, coast guard interceptor RIB, and stealth hydrofoil patrol cutter GLBs (gunboat, coastguard, stealth).

```sh
kiln meshpatrolboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam beam` |  | overall hull beam width in meters (0 = style default, or 1.8..8.5) |
| `-height height` |  | overall vessel height in meters (0 = style default, or 1.8..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters (0 = style default, or 5.0..28.0) |
| `-lit` | `true` | enable glowing searchlight, port/starboard navigation lights, masthead beacon, and console glow |
| `-material material` |  | hull finish material preset: naval, coastguard, stealth, olive, or arctic (empty = style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck hardware, antennas, and equipment variation |
| `-style style` | `gunboat` | patrol boat style: gunboat, coastguard, or stealth |

## kiln meshsubmarinehull

Generate procedural naval and research submarine exterior hull GLBs (nuclear, wwii, research).

```sh
kiln meshsubmarinehull [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam beam` |  | overall X-axis hull beam in meters (0 uses style default) |
| `-cradle` | `true` | include drydock timber-and-steel keel cradle blocks supporting the hull |
| `-height height` |  | overall Y-axis height in meters including sail and cradle (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall Z-axis hull length in meters (0 uses style default) |
| `-lit` | `true` | enable emissive port/starboard navigation lights, masthead beacon, and floodlights |
| `-material preset` |  | material preset: stealth, kriegsmarine, yellow, weathered, or arctic (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mast, hatch, and vent layout variation |
| `-style style` | `nuclear` | submarine style: nuclear, wwii, or research |

## kiln meshspaceprobe

Generate procedural deep-space satellite and planetary reconnaissance probe GLBs (voyager, orbiter, recon).

```sh
kiln meshspaceprobe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-diameter diameter` |  | primary dish or spherical hull diameter in meters (0 uses style default) |
| `-height height` |  | overall spacecraft height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing telemetry beacons, optical sensor rings, and propulsion accents |
| `-material material` | `nasa` | surface material preset: nasa, stealth, scientific, or weathered |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for MLI foil facets and micro-details |
| `-span span` |  | overall wing or boom span in meters (0 uses style default) |
| `-style style` | `voyager` | space probe style: voyager, orbiter, or recon |

## kiln meshfuelpump

Generate procedural gas station fuel pump and EV charger GLBs (retro, modern, ev).

```sh
kiln meshfuelpump [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base` | `true` | include concrete protective island curb base and safety bollards |
| `-depth meters` |  | optional target depth along Z in meters (0 uses style default) |
| `-height meters` |  | optional target height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing backlit price/charge readout display, grade buttons, and marquee crown globe |
| `-material preset` |  | material finish preset: enamel, industrial, cyber, weathered, or clean (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hose drape variation and readout accents |
| `-style style` | `retro` | fuel pump style: retro (1950s chrome glass-globe), modern (multi-grade digital dispenser), or ev (sci-fi EV/hydrogen fast charger) |
| `-width meters` |  | optional target width along X in meters (0 uses style default) |

## kiln meshfirehydrant

Generate procedural urban street fire hydrant & standpipe GLBs (american, european, industrial).

```sh
kiln meshfirehydrant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bollards` |  | include protective sidewalk steel bollard guards flanking the hydrant |
| `-chains` | `true` | include hanging brass retention chains attached to nozzle caps |
| `-height height` | `0.88` | overall hydrant height in meters (0.40..2.50; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | paint/material preset: red, yellow, green, blue, castiron, or weathered (empty uses style default) |
| `-out file` |  | output GLB file (required) |
| `-radius radius` | `0.11` | main barrel radius in meters (0.05..0.35; auto-adjusted per style when unset) |
| `-seed seed` | `1` | deterministic PRNG seed for chain sag, bolt rotation, and rib variation |
| `-style style` | `american` | fire hydrant style: american, european, or industrial |

## kiln meshstreetbench

Generate procedural urban park, architectural plaza, and transit street bench GLBs (park, plaza, transit).

```sh
kiln meshstreetbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armrests` | `true` | include end armrests and center anti-vandalism armrest divider |
| `-depth depth` | `0.68` | overall bench depth along Z in meters (0.40..1.20; auto-adjusted per style when unset) |
| `-finish finish` | `classic` | material finish preset: classic, weathered, modern, or municipal |
| `-height height` | `0.86` | overall bench height along Y in meters (0.42..1.30; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.85` | overall bench length along X in meters (1.0..4.0; auto-adjusted per style when unset) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle slat and hardware variation |
| `-slats slats` | `5` | number of contoured seat and backrest slats per zone (3..9) |
| `-style style` | `park` | street bench style: park, plaza, or transit |

## kiln meshroadbarrier

Generate procedural water-filled plastic traffic barrier, striped A-frame sawhorse roadblock, and automatic boom-arm checkpoint gate GLBs.

```sh
kiln meshroadbarrier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.55` | base footprint depth along Z in meters (0.25..1.5) |
| `-height height` | `1.05` | barrier height along Y in meters (0.6..2.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2` | overall barrier length along X in meters (0.8..6.0) |
| `-lit` |  | enable emissive top amber warning beacon lights and checkpoint status LEDs |
| `-material preset` | `standard` | material preset: standard, weathered, highvis, or tactical |
| `-open fraction` |  | boom-arm lift fraction for boomgate (0..1; 0=closed, 1=raised) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cap orientation, beacon phase, and hardware variation |
| `-style style` | `plastic` | barrier style: plastic, sawhorse, or boomgate |

## kiln meshtrafficcone

Generate procedural highway traffic cone, roadwork bollard drum, and airport runway safety cone GLBs.

```sh
kiln meshtrafficcone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base shape` |  | weighted base shape: square or octagonal (default: style default) |
| `-base-width width` | `0.38` | weighted base footprint width in meters (0.24..0.85) |
| `-height height` | `0.75` | overall cone or drum height in meters (0.35..1.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive flashing amber LED topper or runway strobe beacon |
| `-material preset` |  | material preset: orange, lime, blue, weathered, or aviation (default: style default) |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-alignment variation |
| `-stack int` | `1` | number of nested cones for cone style (1..5) |
| `-style style` | `cone` | traffic cone style: cone, drum, or runway |

## kiln meshcryopodrack

Generate procedural multi-bay sci-fi cryo-storage rack and colony sleeper wall bank GLBs (wallbank, carousel, colony).

```sh
kiln meshcryopodrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `4` | number of cryo-pod bays (2..6) |
| `-depth depth` | `2.4` | overall rack depth in meters (1.0..8.0) |
| `-height height` | `2.8` | overall rack height in meters (1.4..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing biometric status strips and cryo-chamber frost lights |
| `-material preset` | `starship` | material preset: starship, industrial, colony, or derelict |
| `-open fraction` | `0.35` | cryo-drawer pod extension or canopy opening fraction in \[0.0, 1.0\] |
| `-out file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for active bay selection, gauge needles, and conduit variation |
| `-style style` | `wallbank` | cryo-rack style: wallbank, carousel, or colony |
| `-width width` | `3.6` | overall rack width in meters (1.4..12.0) |

## kiln meshnoise

Displace GLB surface vertices with deterministic 3D procedural noise (fbm, ridged, voronoi, turbulence) without tearing UV seams.

```sh
kiln meshnoise [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amp metres` | `0.05` | displacement amplitude in metres (>= 0) |
| `-axis axis` | `normal` | displacement axis: normal, x, y, z or radial |
| `-freq frequency` | `2` | spatial frequency of the 3D noise field (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-octaves count` | `4` | fractal octave count (1-8) |
| `-pin-bottom` |  | keep minY vertices flush on the ground with a smooth height ramp |
| `-pin-margin fraction` | `0.15` | normalized bottom height fraction (0.01-0.50) for -pin-bottom ramp |
| `-recalc-normals` | `true` | recompute smooth normals and glTF tangents after displacement |
| `-seed seed` | `1` | deterministic noise seed |
| `-type type` | `fbm` | procedural 3D noise type: fbm, ridged, voronoi or turbulence |
