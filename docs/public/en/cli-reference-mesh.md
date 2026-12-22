---
title: Mesh commands
description: The kiln mesh commands, the tools that edit, inspect and repair meshes, with their usage lines and flags, generated from the command table.
group: Reference
order: 51
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every `kiln mesh…` command, with its usage line and flags: the tools that edit, inspect and repair meshes. The procedural mesh generators are on [Mesh generators](cli-reference-gen-mesh.md), and the [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.

## kiln mesh

Run geometry modifiers (repair, weld, Loop subdivision, mirror, Taubin smoothing, taper, twist, bend, lattice, cast, wave, shear, stretch, displace, shrinkwrap, solidify, array, QEM decimation, LOD chains, auto-UV unwrap, edge-split, weighted-normal, center, ground, normalize-size) and export to .glb, which keeps skins, vertex colours and PBR maps, or .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD, which warn about what they drop.

```sh
kiln mesh [flags] <scene.yaml|model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-shape name=file` |  | add a morph target name=file (repeatable) that moves each vertex to where file, the model deformed with the same meshes and vertices (such as a kiln mesh -bend output or a posed copy from another tool), holds it at rest, before the other modifiers, so decimation and -lods carry it; needs a .glb, .fbx, .dae, .usda or .usdz output |
| `-add-shapes sets` |  | add preset morph target sets, comma-separated: visemes (the 15 Oculus viseme\_ shapes) and arkit (ARKit's 52 blend shapes), generated procedurally on the face found on the model's head (Y up, facing +Z or -Z), and body (character-creator sliders body\_weight, body\_muscle, body\_height\_torso, body\_chest, body\_hips, body\_waist, body\_shoulders, body\_arm\_length, body\_leg\_length and body\_belly) generated from the skin weights of a rigged humanoid model file whose bones kiln retargetmap maps, the length sliders with bone offsets in -json and -body-offsets; after any -add-shape and before the other modifiers; approximations for an artist to refine; needs a .glb, .fbx, .dae, .usda or .usdz output |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-seams` |  | with a .glb -lods chain, keep every level's UV seams even when they hold a level well past its target; without it, such a level is decimated across them as -free-seams does, and the level's freeSeams in the JSON says so |
| `-ktx2-mips` | `true` | with -texture-format ktx2, write a full mip chain into each image |
| `-lattice file` |  | apply a 3D FFD lattice grid from YAML file (dims, interp: linear\|bernstein, points or sparse offsets) mapped onto the mesh's world bounds |
| `-lod-layout layout` | `auto` | layout of a .glb -lods chain: msft lists each node's coarser levels as MSFT\_lod alternates the scene does not draw, which NSGo Game switches on every node; siblings keeps each level as a \<node>\_LOD\<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft; face decals switch with the body they lie on under msft, and NSGo Game draws their finest level |
| `-lod-shapes N` |  | keep morph targets on the N finest levels of -lods only, so a face's expressions, which only show up close, do not multiply the file by the level count; face decals keep theirs on every level, so a painted face still blinks and speaks at a distance (0 keeps them on every level) |
| `-lods levels` |  | comma-separated levels of a LOD chain, finest first, each a triangle ratio in (0, 1\] or a whole triangle count above 1 for the whole model (e.g. 1.0,0.5,0.25,0.1 or 30000,15000,5000): a .glb holds every level as \<node>\_LOD\<n> nodes (see -lod-layout) sharing one copy of the textures, with a \<file>.import.yaml giving NSGo Game the screen-ratio thresholds; other formats write a file per level and lods.json; excludes -decimate and -target-tris |
| `-max-error metres` |  | maximum object-space geometric error in metres during decimation (0 unlimited) |
| `-max-texture pixels` |  | downscale every texture the .glb embeds so its longer side is at most pixels (16-16384), renormalising normal maps (0 keeps sizes) |
| `-min-island share` | `0.01` | with -cleanup islands, the share of its object's bounding box diagonal, in (0, 1), under which a shell other than the largest is an island |
| `-mirror axis` |  | mirror across the plane through the origin normal to axis (x, y or z): keeps the side holding most of the geometry, cuts it at the plane, drops faces lying in the plane and welds the seam, interpolating vertex colours, UVs, normals and tangents at the cut; refused on skinned parts, whose joints have no left/right map |
| `-model-clips mode` | `keep` | mode for the glTF animations the models carry: keep writes them into a .glb, drop leaves them out |
| `-normalize-height metres` |  | uniformly scale geometry so its height (Y extent) equals metres, however wide its arms or props reach (excludes -normalize-size) |
| `-normalize-size metres` |  | uniformly scale geometry so its largest dimension equals metres |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda or .usdz (default out/\<name>-processed.glb, or out/\<name>-lods/\<name>.glb with -lods); with -lods also a directory for \<name>.glb |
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
| `-specular-aa` |  | with -texture-format ktx2, raise the roughness of each metallic-roughness image's mips by the variance of its material's normal map (Toksvig), so shiny normal-mapped surfaces stop shimmering at a distance; materials whose two textures use different UVs or share an image with other uses are reported and left alone |
| `-stretch axis:factor` |  | apply volume-preserving squash-and-stretch along axis:factor (factor > -1; e.g. y:0.4 elongates Y and narrows X/Z) |
| `-subdivide N` |  | Loop subdivision levels N (1-3) |
| `-taper axis:factor` |  | linearly taper cross-section along axis:factor (e.g. y:-0.4 narrows top to 60%, y:0.5 flares top to 150%) |
| `-target-tris N` |  | QEM decimation target triangle count N per mesh part (excludes -decimate and -lods) |
| `-texture-format format` | `keep` | format of the .glb's textures: keep; png; jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at quality 90 and keeps normal maps and images with alpha PNG; or ktx2, which writes every PNG and JPEG map as Basis Universal UASTC behind a required KHR\_texture\_basisu, sRGB for base colour and emissive and linear for data maps, each side rounded to a multiple of 4 (UASTC is the only codec: NSGo Game's encoder cannot write ETC1S, and the extension allows no BC, ETC2 or ASTC) |
| `-toon` |  | before decimation, split a generated character's one material into face, skin, hair and cloth by its texture colours and the head found at the top of the model, each with a toon look of its own (warm skin shadows, cool hair and cloth shadows, outlines in the part's own hue) in the material's extras and as VRMC\_materials\_mtoon, which kiln render and import read; the look carries a shade ramp, a rim colour and, on the skin, face and hair, an outline width mask in the vertex colours' alpha, thicker under the chin, thinner at hair tips and none on lashes or about the painted eyes and mouth; the parts draw a delit albedo (-toon-flat) without metal-roughness or normal maps, which the .glb leaves out; hair is opaque; needs a .glb output; the decimation and -lods treat the parts as one surface, so -target-tris counts the whole model and -protect weights it as before |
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
| `-visible-from source` |  | remove the triangles no viewpoint of source sees, rendering a triangle-ID cube map from each on the CPU (repeatable, a triangle is kept when any source keeps it): cameras (the scene's cameras at rest), playbounds (the floors kiln playbounds finds the player reaches from the largest walkable region), navmesh or navmesh:\<file.json> (every floor of the navigation mesh kiln navmesh builds or wrote), both sampled every -visible-spacing at -visible-eyes; x,y,z;x,y,z;... or a file of points (JSON \[\[x,y,z\],...\] or one x,y,z per line); or ground or ground:\<y>, a plane no viewpoint goes below (default the model's lowest point), which removes the faces turned down at or below it |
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
| `-fix-normals` |  | replace missing, NaN, Inf and near-zero normals with smooth face normals and normalize the rest |
| `-fix-winding` | `true` | flip closed inside-out mesh shells (negative signed volume) and recompute their normals and tangents |
| `-ignore-seams` |  | weld vertices within -weld distance even across hard edges and UV seams |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-area m^2` | `1e-10` | minimum triangle area in m^2 kept by -remove-degenerate |
| `-normal-angle degrees` | `30` | normal angle threshold in degrees (0-180) preserving hard edges during -weld |
| `-o file` |  | output GLB file (default out/\<name>-cleaned.glb) |
| `-recalc-normals` |  | recompute unit vertex normals and glTF tangents on all primitives |
| `-remove-degenerate` | `true` | remove repeated-index and near-zero-area triangles, and exact duplicate triangles unless -remove-duplicates=false |
| `-remove-duplicates` | `true` | remove exact duplicate triangles sharing an unordered vertex triple, such as the back face of a double-sided sheet (default: as -remove-degenerate) |
| `-remove-loose` | `true` | remove unreferenced loose vertices and compact vertex buffers |
| `-strip-unused-materials` | `true` | drop materials not referenced by any remaining primitive and compact material indices |
| `-uv-eps float` | `0.0001` | UV seam threshold for -weld |
| `-weld metres` | `1e-05` | spatial vertex weld distance in metres (0 disables) |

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

## kiln meshextrude

Extrude GLB mesh faces along normals, one by one with optional inset tapering and greeble jitter or as regions picked by a face selector.

```sh
kiln meshextrude [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distance metres` | `0.1` | base extrusion distance in metres along each face normal (non-zero; positive protrudes, negative recesses) |
| `-faces selector` |  | face selector (all, normal:x,y,z\[,angle\], material:N, group:joint:\<name>\[@min\], group:color:r\|g\|b\|a\[@min\], box:x0,y0,z0,x1,y1,z1, sphere:x,y,z,r, connected:x,y,z\[,angle\]; join with \| for union and & for intersection, prefix ! to invert); replaces -select, -min-dot, -ratio, -inset, -jitter and -seed, which it refuses |
| `-inset 0..0.95` |  | cap taper factor toward face centroid in 0..0.95 (0 straight prism, 0.5 frustum, 0.95 sharp spike) |
| `-jitter 0..1` |  | seeded height variation factor in 0..1 (distance \* (1 + uniform(-jitter, +jitter))) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-dot 0..1` | `0.5` | world-Y normal alignment threshold in 0..1 for up/down selection |
| `-o file` |  | output GLB file (required) |
| `-ratio 0.01..1.0` | `0.5` | fraction of triangles extruded in 0.01..1.0 when -select random |
| `-region` |  | extrude each connected patch of selected faces as one region along its average normal, with walls only along its outline (implies -faces all when -faces is not set) |
| `-seed seed` | `1` | deterministic RNG seed for -select random and -jitter |
| `-select filter` | `all` | face filter: all, up, down, sides, or random |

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

## kiln meshdirtskirt

Blend a placed object into the ground with a terrain-hugging dirt skirt that fades out from where they meet.

```sh
kiln meshdirtskirt [flags] <model.glb|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#5c4a37` | skirt material base color as sRGB #RRGGBB |
| `-contact height` | `0.02` | height above the ground the object is cut at to find where it meets it |
| `-ground file` |  | ground model file, or for a scene the id of its ground object (a mesh or heightmap terrain); a flat plane at -y when empty |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift metres` | `0.005` | metres the skirt floats above the ground to avoid z-fighting |
| `-o file` |  | output GLB file (required) |
| `-only` |  | write the skirt alone instead of the model with the skirt added (always so for a scene) |
| `-segments rows` | `4` | rows across the skirt; columns along it are -width/-segments apart |
| `-uv mapping` | `strip` | UV mapping: strip (u along the contact line, v across, in metres) or world (world X and Z in metres) |
| `-width metres` | `0.5` | how far the skirt reaches out from the contact line, in metres |
| `-y height` |  | flat ground height in metres when there is no -ground |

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

## kiln meshtangent

Compute MikkTSpace vertex tangents with bitangent handedness for normal-mapped GLB assets.

```sh
kiln meshtangent [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-handedness` |  | negate tangent handedness w (+1 \<-> -1) for opposite bitangent sign conventions |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-overwrite` | `true` | recompute tangents on submeshes that already have them (false keeps the input's tangents) |
| `-recompute-normals` |  | recompute smooth angle-weighted vertex normals before tangent generation |
| `-uv-channel channel` |  | UV attribute channel to derive tangents from (0 or 1) |
| `-weight mode` | `angle` | triangle tangent weighting mode: angle (MikkTSpace), area, or uniform |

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

## kiln meshuvcheck

Validate GLB UV maps for out-of-bounds islands, flipped winding, degenerate faces, overlaps, coverage, and texel density.

```sh
kiln meshuvcheck [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-check-overlaps` | `true` | detect strictly interior-overlapping UV triangle pairs |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lightmap-res N` |  | measure each mesh's UVs as a lightmap of N texels per side (8-4096): gutters, overlaps, small charts, charts outside \[0,1\] and the smallest resolution that keeps -min-gutter-px; -uv-channel defaults to 1 (0 disables) |
| `-min-chart-px texels` | `1` | with -lightmap-res, fail if a chart's bounding box is narrower than texels |
| `-min-coverage fraction` |  | fail if UV coverage ratio is below this fraction in \[0, 1\] (0 disables) |
| `-min-gutter-px texels` | `2` | with -lightmap-res, fail if fewer than texels that no chart samples bilinearly separate two charts |
| `-no-degenerate` |  | fail if any UV triangles have near-zero area |
| `-no-flipped` |  | fail if any UV triangles have negative signed area |
| `-no-overlaps` |  | fail if any overlapping UV triangle pairs are detected |
| `-require-texel-snap` |  | with -lightmap-res, fail if a chart's bounds are off Unreal Engine's lightmap texel grid (spacing 1/(N-2), one padding texel per side) |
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
| `-axis-convert preset` | `none` | coordinate-system or cardinal-turn preset applied before -scale and -rotate: none, z-up-to-y-up, y-up-to-z-up, flip-z, flip-front (180 degrees about Y), quarter-y (+90) or neg-quarter-y (-90) |
| `-ground` |  | shift Y after transforming so the minimum Y bound sits at 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pivot point` | `origin` | point the units, axis conversion, scale and rotation keep fixed: origin, or the center or bottom-center of the bounding box before the transform |
| `-rotate rx,ry,rz` | `0,0,0` | XYZ Euler rotation rx,ry,rz in degrees |
| `-scale s` | `1,1,1` | uniform s or per-axis sx,sy,sz scale (non-zero on all axes) |
| `-translate x,y,z` | `0,0,0` | translation x,y,z applied after scale and rotation |
| `-units preset` | `none` | physical unit preset: none, cm-to-m, mm-to-m, m-to-cm, m-to-mm, inch-to-m or ft-to-m |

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
| `-weld-tol metres` | `1e-05` | spatial weld tolerance in metres joining coincident vertices before smooth normals are averaged, so corners stay closed (> 0) |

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
| `-random-yaw` |  | add deterministic random Y rotation in \[0, 360) degrees |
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
| `-color-a #RRGGBB` | `#ffffff` | primary #RRGGBB or #RRGGBBAA sRGB hex color |
| `-color-b #RRGGBB` | `#000000` | secondary #RRGGBB or #RRGGBBAA sRGB hex color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor for multiply, add or lerp (0.0..1.0) |
| `-mode mode` | `solid` | paint mode: solid, gradient, radial, material-id or invert |
| `-o file` |  | output GLB file (required) |
| `-power exponent` | `1` | gradient curve exponent (> 0) |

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
| `-proportional` |  | scale radial push proportionally to initial distance from assembly center; with -mode axis, move each loose part or submesh by -distance times its centre's offset along -axis instead of spacing them evenly |
| `-weld-tol metres` | `1e-05` | grid spacing in metres to which -group loose rounds vertex positions, joining triangles whose vertices land on one grid point into one part (> 0) |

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
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fps rate` | `30` | sample rate of the -anim bake in frames per second (1-240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda or .usdz (default out/\<name>-meshdeform.glb); -anim writes .glb, .fbx, .dae, .usda or .usdz |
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
| `-max-triangles N` |  | cap on the triangles -remesh may grow the model to (N; 0 means four times the input); the JSON says remeshCapped when it stops there |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `0.05` | brush radius in metres for points that give none (> 0) |
| `-remesh ratio` |  | split every edge a stroke stretches beyond this ratio of the input's local edge length (in (1, 10\]; 0 keeps the topology), so drawn-out areas keep their detail; refused on skinned parts |
| `-spacing fraction` | `0.25` | distance between stamps along a stroke as a fraction of the radius in (0, 1\]; a stroke applies about its strength wherever it passes, however densely it is stamped |
| `-strength strength` |  | brush strength for points that give none (> 0): how far a stroke moves the surface as a fraction of the radius for draw, inflate and crease's depth, clay's height, the fraction of the way to the target for flatten, smooth and pinch, and of the drag for grab; at most 1 for clay, crease, flatten, smooth and pinch (default 0.5, 1 for grab) |
| `-stroke polyline` |  | world-space polyline of x,y,z points separated by semicolons or spaces, each optionally x,y,z,radius or x,y,z,radius,strength (repeatable; required); a stamp centre within its radius of the surface moves onto the nearest point of it, and one farther off does nothing |
| `-symmetry axes` |  | mirror every stamp across the world planes through the origin normal to these axes: any of x, y and z |

## kiln meshcache

Apply a PC2 or MDD vertex cache to a model as Blender's Mesh Cache modifier does, as morph targets and a weights clip or one evaluated frame, or export a model's animation to PC2, MDD or an Alembic geometry cache.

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
| `-forward-axis axis` | `-z` | the cache's forward axis (x, y, z, -x, -y, -z), which maps to Kiln's -z; y with -up-axis z reads Blender object space; an .abc keeps Kiln's axes |
| `-fps N` | `30` | frames per second N of the applied clip or the exported samples (1-240) |
| `-frame-scale scale` | `1` | apply: cache frames per scene frame, the scale scene frame f reads cache frame scale\*f - frame-start at |
| `-frame-start frame` |  | apply: scene frame the cache's frame 0 plays at (scene play mode) |
| `-interpolation mode` | `linear` | apply: mode none reads the nearest cache frame, linear blends the two around it |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | apply: output file .glb (default out/\<name>-meshcache.glb); export: the .pc2, .mdd or .abc file to write (required); an .abc holds an Xform and a PolyMesh with normals and texture coordinates for each mesh part, Y up in metres |
| `-play-mode mode` | `scene` | apply: mode scene keys a clip over the cache, custom bakes the frame -eval-frame into the mesh |
| `-space space` | `object` | space of the cache positions: object (each mesh's node space) or world (against the rest-pose transforms) |
| `-up-axis axis` | `y` | the cache's up axis, which maps to Kiln's y |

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
