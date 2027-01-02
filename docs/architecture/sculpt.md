# Sculpt pipeline

`kiln sculpt` turns a declarative SDF/metaball `*.sculpt.yaml` file into a watertight, optionally skinned and texture-baked mesh. The pipeline keeps evaluation deterministic and ensures opt-in features do not alter outputs of files that omit them.

## Compilation order

`CompileSculpt` resolves authoring constructs into a flat `SculptField` before any voxel sampling occurs:

1. Local `frames` compile into world similarity transforms with any active `-pose` applied.
2. `repeat` directives expand in place inside their primitive's frame, then compose with the frame transform; `strands` and `locks` expand the same way, one tube per strand or lock. Diagnostics identify copies as `primitives[i]#j`.
   - `jitter` perturbs each copy by a hash of the seeds and copy index rather than a random stream, so editing one copy never shifts another's.
3. `snap` anchors resolve in file order against the field built by prior primitives (ignoring surface detail layers via `noDetail`), so each snapped primitive becomes part of the target for later ones.
4. A `cover` lays its plates over a solid only the prims before it make, so it stays one entry of the expanded list until the compile loop reaches it: `coverBodies` reads its bodies there and `LayCover` splices the plates in its place, checking the primitive limit then. `coverFuse` joins the swells of a body to it and seats the plates on the fillets of its neighbours; `CoverPlan.Over` keeps its choice for the shapes.
   - Rays map each body's surface to azimuth and fraction of the way over it (a tube's from its centre line), rows are lines of equal fraction, and a plate is a primitive of its own with a `RepeatXform`, so everything after sees it as a copy.
   - A plate without a `bone` takes its body's, or rides a tube's bone chain as one rigid piece (`PlateRide`). A body across the mirror plane is covered whole, unmirrored; one of a mirrored pair is covered once and reflected.
5. A band, beard or layer (`scenelay`) is one primitive whose distance reads the solid `on` names: `layBodyOf` folds that from the prims before it, as a cover's body, without detail. A layer's, and the ground a repeat's `on` plants copies on, is the whole surface those parts belong to (`groundOf`). `Relay` lays it over another copy of the prims, such as `SmoothTubes` makes. Each sample reads that solid up to six times, so `coverSolid.divide` gives it cubes that list the tube sub-segments deciding it there, and `Layer.Under` answers far samples without it.
   - A layer's height is the solid's distance over its slope, corrected once at the foot of the point, since an ellipsoid's or cone's distance is an estimate. `Interval` allows for what is left of that.
   - Without a `bone` it takes the weights of the solid under each point (`boneUnder`).
   - Stitches and strands are no geometry: `SurfaceShader` adds their colour and slope to the maps (`fineAt`), and `HasLooks` asks for those.
   - An ornament (`Inlay`) is a layer as well: its distance is the larger of its wearer's and a motif's (`scenemotif.Pattern`) at the point's place along the band (`Band.Course`), which counts by angle about the band's axis, or by the lobes of the body under it. A painted band becomes its own inlay; any other wearer gets a paint inserted after it.
   - Lobes (`scenemotif.Lobes`) deepen a body's distance by its angle and scale it by their worst slope, so pruning holds. `LayRibs` runs in the compile loop like a cover, tracing the grooves of the body already compiled.
   - A garment (`scenelay.Garment`) is a layer whose height, edge depth and filling are fields on a lattice about the body, sampled once at compile time, so a sample never reads the body. `scenetailor.Complete` gives it the group and material it leaves out, `Order` moves it after the last part of the body, and `Fit` sorts the parts by name into trunk, limbs and head. The styles are one table in `garment_cut.go`; buttons and ornaments follow it as paints (`garmentCarries`).
   - A hand is replaced before the compile loop by the tubes `scenelay.Hand` lays out (`scenehand.Expand`), and the paint of its nails. Its group carries `Hand`, the fillet `joinHand` gives it with an arm of its own material, and a share of the triangles `HandShare` times its area's.
6. An eye (`scenelay.Eye`) is one primitive too. `sceneeyes.Complete` first gives a lens the group, material and `blink` shape it leaves out; `eyePrim` then fits it to the nearest solid before it, as a height field over the plane it faces.
   - Its colour is a drawing evaluated at each texel (`EyeArt.At`), on a reflection with the light's side swapped.
   - A lens skips the grid, smoothing and decimation: `Eye.Mesh` lays rings along its outline and lid line (`SculptPiece.Fixed`), and a shape moves those vertices by their place on the eye (`Lens.Morph`).
7. Feathers (`scenefeather` places them, `sceneplume` lays them) are one primitive a wing, fan, plume or plumage: a layer whose surface is a mesh of vanes, which skips the grid as a lens does. `FitFeathers` lays them within the budget before the other surfaces share the rest, and the bake asks each vane for its normal (`Plumage.Normal`), which has all the relief the mesh leaves out. `FeathersUnder` compiles a plumage after the wings that hide it. They lie on the solid the body is blended into, and `CoverBody.Beside` leaves each part those of its own half of a join.
   - Vanes lie closer than a field of distances tells apart, so a bake takes each texel's point and normal from their mesh (`AtlasBake.ShadingAt`); distance, colour and relief come from the nearest triangle (`raytree`).
   - `Plumage.Ground` is the root of a feather, so a whole feather takes the bones found there.
   - `Plumage.Lie` tells coats where a texel lies on its feather, which no occlusion resolves: in among the others (`Point.Nest`) or along the free edge (`Point.Rim`).
8. Blend `groups` fold their members into a group field that joins the main fold once at its first member, while `op: paint` primitives stay out of the distance fold entirely.
9. `layPaints` then moves each paint onto the nearest solid or shell, a line as a tube through the points it was moved to, so vertex colours, bakes and warnings see the same paint.

## Sparse extraction and shells

- `Polygonize` evaluates only 8-voxel bricks whose interval bounds (`sculptGrid`) do not exclude the surface, retaining only primitives (and swept `tube` sub-segments) that can affect each brick.
- Bricks are visited in whole-grid sweep order so extracted meshes match full-grid evaluation byte for byte while time and memory scale with surface area.
- Groups marked `surface: separate` are extracted on their own grids, then smoothed and decimated independently so thin layered parts never weld; `shareTriangles` splits the `triangles` budget among the surfaces by the size of their pieces (`ShareWeight`).
  - They extract in parallel with the main surface but are budgeted in serial order, so meshes and errors match a serial run.
- Mirrored halves of a shell that almost touch share one grid, at the voxel one half alone would get.
- A `blend` shell's fold is the fused sculpt's, cut to where its group's field is within the group's `k`, so it carries the fused fillet and meets the main solid tangentially where the fillet ends.
- Every vertex keeps its surface tag so painting, baking and skinning query the matching field.
  - `SculptOwnership.PartNames` names each connected solid by its group and primitives into `asset.extras.kilnParts` (`autorig.PartNames`), with its box in shares of the model's, so the names outlive edits that renumber vertices; `kiln rig` reads them.
- `-device gpu|auto` hands each field a `SculptGPU` (`sculpt_gpu.go`): one compute shader samples the requested corners of 8³ pages in float32, another runs a cell's two Newton steps and gradient normal, and the CPU still sweeps bricks, builds the topology and places the vertices of sharp cells by QEF.
  - The shaders fold every primitive kind and its lobes, tube section, group, mirror, clip and detail layer; a band folds the solid under it from that solid's own entries, by a second shader compiled only for sculpts with bands; a brick whose kept primitives include another part laid over a solid, a `conform` panel, custom `sdf`, `pairs` blend or deformed group, or a field with a deform, samples on the CPU, which stays the bit-exact `-device cpu` reference.
  - Detail noise hashes its lattice with the CPU's 64-bit SplitMix64 on pairs of `u32`, so both devices draw the same pattern.
  - The nearest of two segments that share a point is picked by how far along each the point projects (`gains`), since their distances differ by less than float32 rounding there.
  - A field, or a noise lattice, that reaches too far from its origin for float32 stays on the CPU (`sculptGPUMaxVoxels`, `sculptGPUMaxCells`).
  - Dispatches grow and shrink to stay under half a second, since Windows resets a GPU held for two.
  - `sculpt_gpu_test.go`, `sculpt_gpu_points_test.go` and `sculpt_gpu_fuzz_test.go`, on random sculpts, hold the GPU's field within 1e-3 voxel and its vertices within 0.01 voxel of the CPU's; they skip without a GPU.
- Pruning needs every distance to change by at most 1 per metre, so primitives that warp space keep that bound:
  - A `gather` and a crescent tube's bend scale their distance by their worst slope and widen their bounds by their reach; `k`, `colorBlend` and skin bands against them therefore act on the scaled distance.
  - A wrapped `panel` can overstate its distance, so pruning bounds it below by its box and the shell its meridian sweeps; snapping onto one is approximate.
  - A `conform` panel reads the solid before it from a grid sampled once at compile time, scaled for the grid's trilinear slope of √3 and bounded by the cells its sheet can reach.

## Sharp features, detail layers and texture baking

- Cells within 1.5 voxels of a `sharp` primitive place their vertex by QEF dual contouring (`sculpt_sharp.go`), splitting quads along the crease and splitting normals per side after the closed-mesh check. One vertex per cell keeps topology manifold.
- Surface `detail` layers (at document, group or primitive level) use deterministic float64 Perlin noise and 3D cellular fields clamped to `[-1, 1]`. Interval bounds widen by layer amplitudes so sparse brick pruning remains exact.
- `BakeSculptColors`, `BakeSculptNormals` and `BakeSculptPBR` share one UV atlas and its chart padding, and sample the field per texel, so colour edges, normal detail, occlusion, curvature and packed ORM stay crisp on decimated and skinned meshes.
- A bake takes its normals from tubes divided finer than the mesh's (`SmoothTubes`), whose straight pieces would show as ribs.
- A build that bakes AO or ORM makes every map in one `BakeSculptPBR` pass, so each texel's surface point (`AtlasBake.Texel`) is found once; each function alone gives the same bytes.
- A build leaves its decimated surfaces and, baked on the CPU, each texel's hit, normal, AO and curvature in the build cache (`SculptOptions.Kept`). `sculptkeep.Shape` names them by the whole document but its looks (`looks`, `#rrggbb` strings, `op: paint` primitives) and by every surface's grid, so an edit of colours, materials or paints extracts and measures nothing again. A new field of `SculptDoc` is part of the name until `looks` lists it.
- `normalBaker.Search` skips the samples whose sign a nearby one already fixes, given `SculptField.SlopeIn`'s bound of the slope in the brick. A new shape, section or detail needs a bound there that holds everywhere, or `+Inf`, which samples every step; `TestSlopeInBounds` checks it.
- A material's `surface` (`scenelook`) is a pure function of a texel's object-space point, normal, curvature and exposure that returns colour, roughness, metallic and relief together, so the maps agree; `see` fades what is finer than a texel, `CompiledPrim.Grain` and `Rows` give the frame of a pattern that runs along or round its primitive, and `BlendGround` gives the materials under a paint that only tints. `scenepiece` gives each plate of a cover a frame of its own for the pattern, and the distance to the next plate beside it for the joint and the slope into it; coats stay in the sculpt's space, so moss grows over a joint. `HasLooks` is the only switch: a sculpt without surfaces or covers takes the old path and gives the same bytes.
- A coat's hollows and the occlusion map of a sculpt with separate surfaces come from rays against the built triangles of all of them (`scenehollow`), since a texel's own field knows only its surface; what one surface does to itself stays with the field.
- Patina and rust (`scenelook/process.go`) read a film of water that `scenewater` runs once over the whole model's triangles, cut into patches of one size so that meshing, pieces and unwrapping do not show. CAD coats use the same coats and water through `scenesurface.Coat`.
- Gradients and glows (`SculptRamp`, `CompiledGlow`) are functions of a point, fitted to their wearer by `FitRamps` once paints lie. Every colour goes through `primColorAt`, and the light through `blendLightAt`, where `BlendLight` leaves out the paints light shines through. Parts split along triangles cannot carry a light that runs, so `HasGradients` switches `BakeSculptLightCtx` and the gloss map on; a sculpt without them takes the old path and gives the same bytes.
- `growSculptFur` adds the `fur` coats (`internal/character/furcoat`) last, on the painted and skinned mesh, so nothing before it sees them. `wearNamedFur` gives a material named fur, before anything reads the materials, the short fur of `furcoat.Short`, which flows away from the nose over the mesh (`coarse.flow`). A coat is one part: its texture's alpha is the height each strand reaches, and each shell's vertex alpha scales it so that the one cutoff of the material passes only strands that reach that shell. `lit` is the only shade baked into a coat: what the other strands keep off a hair, less what they throw back in its colour; a path tracer adds the shells' own, so bake no more. A strand that lies down steps sideways from shell to shell, so `comb` turns the unfolded pieces to lie one way and the pattern draws its slices that much longer. `faceLines` finds the thin paints of a face (`Cover.Line`), round which the coat is the plain surface. `furcoat.Shells` knows a coat again by its material's name and those alphas; whatever fits, decimates or measures a mesh takes coats off first (`Undress`, `Levels`) or lets them follow the skin (`Follow`). A decimation (`ApplyMeshModifiersProtected`) drops whole shells.
- `PaintSculpt` splits by material, since materials can differ in more than the maps that bake; `MergeSculptMaterials` then rejoins identical parts before skinning, shapes and ownership read them.
  - Rejoining concatenates parts without welding their seams, so the triangles drawn and the pixels rendered are unchanged.
- `holdWalls` measures, at compile time, the wall each cut leaves of the solid before its run of consecutive cuts (`measureWall`), samples a surface with thin ones finer and has the fold add a sheet of two and a half voxels along what is still too thin (`internal/scene/sculpt/scenewall`). Each cut has its own sheet against that solid, clipped by the other cuts, so the field stays continuous where cuts meet. The GPU leaves such cuts to the CPU.
- `AnalyzeSculptOwners` maps each final vertex to its shaping primitive and connected shell so diagnostics (`sculpt-fragment`, `sculpt-primitive-buried`, `sculpt-cut-unused`, `sculpt-thin-feature`) and `-preview-by` point directly to authored lines.

## Reference silhouettes and fitting

- `ReferenceCamera` fixes orthographic framing strictly by the reference's scale and anchor rather than fitting the model, keeping proportion errors visible.
- `SculptField.Silhouette` traces exact first-hit depth per pixel with hierarchical tile and depth-slab interval pruning, shared by `kiln compare` and `kiln fit`.
  - Leaves are sampled every half voxel; where detail makes the field steeper than 1, `SculptField.Lipschitz` bounds its slope and the tracer subdivides stretches that bound cannot clear, so narrow crests are not stepped over.

## Shape keys

- `CompileSculptShapes` compiles one field per shape from a copy of the document with the shape's primitive edits applied and its frame entries laid over the pose, so snaps, repeats and mirrors follow the change. A cover there lays its plates by the base field's `CoverPlans`, since both fields need the same primitives.
- `MorphSculpt` runs after every mesh modifier, paint split and skin, on the vertices the file will hold, so targets stay aligned whatever smoothing, decimation, shells or material splits did.
  - Each vertex follows the moved primitives' rigid motions, blended by shape weight, then is projected onto the shape's surface; the target is exactly zero where the shape does not reach.
- `MorphSculpt` attaches the targets to the drawable with `Drawable.SetMorphTargets`, so NSGo Game's exporter writes them and the in-engine drawable poses through `morph.<name>` like an imported model.
