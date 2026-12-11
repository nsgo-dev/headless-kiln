# Sculpt pipeline

`kiln sculpt` turns a declarative SDF/metaball `*.sculpt.yaml` file into a watertight, optionally skinned and texture-baked mesh. The pipeline keeps evaluation deterministic and ensures opt-in features do not alter outputs of files that omit them.

## Compilation order

`CompileSculpt` resolves authoring constructs into a flat `SculptField` before any voxel sampling occurs:

1. Local `frames` compile into world similarity transforms with any active `-pose` applied.
2. `repeat` directives expand in place inside their primitive's frame (copies along a curve take its arc length and rotation-minimising frames, `sculpt_along.go`), then compose with the frame transform; `strands` and `locks` expand the same way, one tube per strand interpolated across the guides (`sculpt_strands.go`) or per lock laid over its scalp (`sculpt_locks.go`), and `jitter` perturbs each copy by a splitmix hash of the seeds and copy index rather than a random stream, so editing one copy never shifts another's; diagnostics identify copies as `primitives[i]#j`.
3. `snap` anchors resolve in file order against the field built by prior primitives (ignoring surface detail layers via `noDetail`), so each snapped primitive becomes part of the target for later ones.
4. Blend `groups` fold their members into a group field that joins the main fold once at its first member, while `op: paint` primitives stay out of the distance fold entirely.

## Sparse extraction and shells

- `Polygonize` evaluates only 8-voxel bricks whose interval bounds (`sculptGrid`) do not exclude the surface, retaining only primitives (and swept `tube` sub-segments) that can affect each brick.
- Bricks are visited in whole-grid sweep order so extracted meshes match full-grid evaluation byte for byte while time and memory scale with surface area.
- Groups marked `surface: separate` are extracted on their own grids (`BuildSculptShellScene`), in parallel with the main surface but budgeted in serial order so meshes and errors match a serial run, then smoothed and decimated independently so thin layered parts never weld; `shareTriangles` splits the `triangles` budget among the surfaces by area.
- A `blend` shell's fold is the fused sculpt's, cut by a hard intersection to where its group's field is within the group's `k` (and inside its grid), so it carries the fused fillet and its cut meets the main solid tangentially where the fillet ends; `sdfOf`, `bound` and `boundIn` apply the cut and never drop the group from a kept list.
- Every vertex keeps its surface tag so painting, baking and skinning query the matching field.
- Pruning needs every distance to change by at most 1 per metre. A `gather` warps the point before measuring a tube, so its distance is scaled by the warp's worst slope and its bounds widen by its reach; a wrapped `panel` measures in (around, along, out) coordinates that can overstate the distance, so pruning bounds it below by the distance to its box and to the shell its meridian sweeps, which its value never falls under. A crescent tube's bend and a gather scale their distances by their worst slope the same way. A `conform` panel reads the solid before it from a grid sampled once at compile time over its box, rather than evaluating that solid per sample; the grid's trilinear reading can change by √3 per metre, so its distance is scaled for that too, and it is bounded by the box of the cells its sheet can reach. Scaling keeps the gathered tube's own surface but not the units its blends see: `k`, `colorBlend` and skin bands against it act on the scaled distance and widen by the inverse of the scale. A wrapped panel's overstated distance can also carry snap's sphere tracer past it, so snapping onto one is approximate.

## Sharp features, detail layers and texture baking

- Cells within 1.5 voxels of a `sharp` primitive place their vertex by QEF dual contouring (`sculpt_sharp.go`), splitting quads along the crease and splitting normals per side after the closed-mesh check. One vertex per cell keeps topology manifold.
- Surface `detail` layers (at document, group or primitive level) use deterministic float64 Perlin noise and 3D cellular fields clamped to `[-1, 1]`. Interval bounds widen by layer amplitudes so sparse brick pruning remains exact.
- `BakeSculptColors`, `BakeSculptNormals` and `BakeSculptPBR` share one UV atlas and `dilateAtlas` chart padding. All sample the field per texel (with brick candidate lists shared across parallel rows) so colour edges, normal detail, SDF ambient occlusion, Laplacian curvature and packed ORM (`MetallicRoughnessTexture` + shared `OcclusionTexture`) stay crisp on decimated and skinned meshes.
- `PaintSculpt` splits by material, since a material can differ in more than the maps that bake (emissive, alpha, sidedness, and roughness and metallic when no ORM map bakes); `MergeSculptMaterials` then rejoins the parts the bakes left with identical materials, before skinning, shapes and ownership read the final parts. Rejoining concatenates the parts without welding their seams, so the triangles drawn and the pixels rendered are unchanged.
- `AnalyzeSculptOwners` maps each final vertex to its shaping primitive and connected shell so diagnostics (`sculpt-fragment`, `sculpt-primitive-buried`, `sculpt-thin-feature`) and `-preview-by` point directly to authored lines.

## Reference silhouettes and fitting

- `ReferenceCamera` fixes orthographic framing strictly by the reference's scale and anchor rather than fitting the model, keeping proportion errors visible.
- `SculptField.Silhouette` traces exact first-hit depth per pixel using hierarchical tile and depth-slab interval pruning with parallel disjoint tile writes, which both `kiln compare` and `kiln fit` share. Leaves are sampled every half voxel; where detail makes the field steeper than 1, `SculptField.Lipschitz` bounds its slope from the layers (amplitude, scale, octaves, lacunarity, gain, flow, region, `sharpWith` seams) and the tracer halves each stretch that bound cannot rule a crossing out of, down to a quarter of the half voxel over the bound, so narrow crests are not stepped over.

## Shape keys

- `CompileSculptShapes` compiles one field per shape from a copy of the document with the shape's primitive edits applied and its frame entries laid over the pose, so snaps, repeats and mirrors follow the change.
- `MorphSculpt` runs after every mesh modifier, paint split and skin, on the vertices the file will hold, rather than carrying target attributes through extraction and QEM: projecting the final vertices keeps targets aligned whatever smoothing, decimation, shells or material splits did. Each vertex is carried by the moved primitives' rigid motions, blended by shape weight over a band at least as wide as their travel, then Newton-projected onto the shape's surface; the target is the difference of the two surface points, exactly zero where the shape does not reach.
- `MorphSculpt` attaches the targets to the drawable with `Drawable.SetMorphTargets`, so NSGo Game's exporter writes them and the in-engine drawable poses through `morph.<name>` like an imported model.
