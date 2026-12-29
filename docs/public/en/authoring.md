---
title: Authoring scenes
description: The files kiln reads, the conventions they follow, how motion combines, what kiln promises about pixels and every diagnostic it reports.
group: Guides
order: 20
---

kiln reads four kinds of text file: an NSGo Game scene file (`*.scene.yaml`), which says what exists and where; an optional NSGo Game timeline cutscene (`*.cutscene.yaml`) with the animation files it plays, which say how it moves; kiln's own sculpt file (`*.sculpt.yaml`), which `kiln sculpt` turns into an organic mesh; and kiln's own reference file (`*.reference.yaml`), which places reference images for `kiln compare` and `kiln fit`. This guide covers the conventions they follow, the order kiln combines motion in, what kiln promises about pixels, and every diagnostic it reports. [The command reference](cli-reference.md) lists the commands and flags.

Every YAML file in this guide is a complete file that a test runs through `kiln check` (a sculpt file through `kiln sculpt`, a reference file through its strict parser), and every output block is what `kiln check` prints for it.

## The loop

Work from cheap to expensive. `check` and `inspect` run on the CPU without rendering and take well under a second; a render costs as much for the triangles it draws as for its pixels, so at 480x270 the demo pelican (16,000 triangles) takes a few seconds and a scene of sculpted meshes totalling 540,000 triangles about a minute: give a sculpt a `triangles` budget before rendering it often.

```sh
kiln check   pedal.scene.yaml -anim pedal.cutscene.yaml -loop
kiln inspect pedal.scene.yaml -anim pedal.cutscene.yaml -loop -track ankle,pedal_r_foot -json
kiln render  pedal.scene.yaml -anim pedal.cutscene.yaml -loop -frame 7 -motion-path ankle,pedal_r_foot -size 480x270
kiln frames  pedal.scene.yaml -anim pedal.cutscene.yaml -loop -only 1,7,13,19 -size 480x270
kiln frames  pedal.scene.yaml -anim pedal.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

1. `check` loads the scene (schema, parse, lint, build), loads the cutscene and its animation files against the built scene, poses every frame, and prints one line per finding: `file:line:col: severity code: message; fix: ...`. It exits 1 on any error. When the cutscene or an animation file has errors, the framing findings (`floating-part`, `outside-view` and the like) are left out, since the parts are not where the animation puts them; fix the animation and run it again. `-anim-contacts` adds checks of the geometry at every frame: objects that are apart at rest but intersect, a part dipping under `y = 0`, a planted vertex sliding along it, a jump between two frames, skin pinched around a joint twisted about its length, and skin passing through itself or a garment over it; each is a warning with its frames.
2. `inspect -json` reports what was built: counts, bounds, the camera, lights, baked lightmaps, islands of touching parts, and with `-anim` the IK reach and seam of the animation; `-track` adds the world position of the listed objects at every frame, `-nodes` a record per object.
3. `render -motion-path` draws the world-space trajectory of the listed objects over one frame (per-frame ticks, per-second labels, current-frame ring) to check arcs, spacing and easing in a single render.
4. `frames -only` renders a few key frames and a contact sheet (`contact.png`) to look at before paying for the whole clip.
5. `frames -gif` renders every frame, the GIF and `manifest.json`.

A sculpt has a loop of its own: `kiln sculpt creature.sculpt.yaml -preview creature.png -preview-by primitive -json` builds the mesh, reports every finding on the line of the primitive it is about, lists in `owners` the share of the mesh's vertices each primitive owns (the primitive that shapes the surface there: a cut owns the face it cuts, and a paint, which shapes nothing, owns none whatever it colours or binds), and colours the preview by the primitive owning each vertex, with `creature.legend.json` naming each colour's primitive, line, vertex share and centroid in the image, so a lump or a stray piece in the picture leads straight to its line. `-preview-by group`, `material` and `bone` colour by blend group, by the material each surface takes and by the bone that most weights it. Give the primitives a `name` and every report prints it after the index. `-view` turns the preview to a part the studio camera hides: `front`, `back`, `right` (or `side`), `left`, `top` and `bottom` are orthographic, `iso` a 3/4 perspective, and `az,el` orbits the studio camera to that azimuth and elevation in degrees (azimuth 0 looks from +Z, 90 from +X); the legend records the view, and its centroids are in that image.

A model built to match drawings has its own step before any of these: `kiln compare model.sculpt.yaml model.reference.yaml` (or a scene with `-target`) measures its silhouettes against the drawings at their own scale, and its regions name the primitive or object to move and by how much, and for a sculpt `kiln fit` then moves the numbers you name until the silhouettes match; see [Reference comparison](#reference-comparison) and [Fitting to references](#fitting-to-references).

Before a `.glb` or `.gltf` leaves for an engine or a store, `kiln gltfcheck model.glb` holds it to the glTF 2.0 specification and the ratified extensions Kiln writes. It checks the GLB container, the JSON schema, extension declarations, references, buffer and view bounds, strides and alignment, attribute formats, accessor `min`/`max`, sparse data, indices, NaN and Inf values, unit normals and tangents, skin weights and joints, animation keys and quaternions, node transforms, cameras, lights, image signatures and unused objects. Each finding carries the Khronos glTF-Validator's issue code, severity and JSON pointer, and `-json` writes the validator's report shape, so its tooling and documentation apply. It exits 1 on any error; `-max-severity warning` hides infos and hints, and `-ignore CODE,...` leaves codes out of the report and the exit status. Extensions it does not validate, such as `EXT_lightmap`, are reported as `UNSUPPORTED_EXTENSION` infos.

### CI reports

The commands that check something, such as `check`, `gltfcheck`, `namelint`, `mataudit`, `rigcheck`, `assetgraph`, `palettecheck`, `localize` and `plan`, take `-report junit` or `-report sarif`, which their help lists, to write their findings as a CI report, so a pipeline can gate asset pull requests: JUnit XML for Jenkins, GitLab and test-report actions, SARIF 2.1.0 for GitHub code scanning. The report goes to stdout, moving the command's own output to stderr, or with `-report-out <file>` to that file, beside the usual output or `-json`. The exit status is the command's own, so `-strict` still decides it for the audits.

- JUnit has one testcase per checked file and rule, named by the code: an error fails it with one `<failure>` listing every error, and warnings and infos go in its `<system-out>`. A file without findings is one passing testcase named after the command.
- SARIF lists each code as a rule, linking to this guide's [Diagnostic codes](#diagnostic-codes) or the glTF-Validator's issue list, and each finding as an `error`, `warning` or `note` result. URIs are percent-encoded; findings name the node, mesh, material, clip or sprite frame they are about as logical locations, and a finding without a line, such as one inside a `.glb`, sits on line 1. A `pixellint` finding's region is its first pixel: `startLine` is y + 1 and `startColumn` x + 1. A `jumpcheck` finding names its tile, such as `tiles[3,2]`, as a logical location.
- The same findings give the same bytes: findings are sorted, a report holds no timestamps, and paths under the working directory are written relative to it.

Run the checks from the repository root so the paths match the checkout:

<!-- kiln: .github/workflows/assets.yml -->
```yaml
name: assets
on: pull_request
jobs:
  check:
    runs-on: ubuntu-latest
    permissions:
      security-events: write
    steps:
      - uses: actions/checkout@v4
      - uses: actions/checkout@v4
        with:
          repository: nsgo-dev/headless-kiln
          path: .kiln
      - uses: actions/setup-go@v5
        with:
          go-version-file: .kiln/apps/kiln/go.mod
      - run: cd .kiln/apps/kiln && go install ./cmd/kiln
      - run: kiln gltfcheck -report sarif -report-out gltfcheck.sarif assets/*.glb
      - if: always()
        uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: gltfcheck.sarif
          category: kiln-gltfcheck
```

### Unfetched Git LFS files

A checkout without `git lfs pull` (an `actions/checkout` without `lfs: true`, say) holds a small pointer text file in place of each model, image or sound Git LFS tracks. Every command that reads one names it instead of failing to decode it, and exits 1: `kiln render: assets/hero.glb is a Git LFS pointer, content not fetched (oid sha256:4d7a214614ab, 482113 bytes); fix: git lfs pull --include assets/hero.glb`. The path after `--include` is from the root of the work tree. `kiln assetgraph -lfs` checks a whole project before anything renders: it lists every pointer with the files and roots that reference it and fails on the referenced ones (`lfs-pointer`; see [Project asset graph](#project-asset-graph)). Kiln checks every input itself, since most of them go through its own decoders rather than NSGo Game's, and gives the `--include` path that fetches only that file.

### Flash safety check

`kiln flashcheck` checks animation for flashing that can trigger photosensitive seizures, as the Harding FPA and the Trace Center's PEAT do for broadcast and the Xbox Accessibility Guidelines (XAG 118). It runs the general flash and red flash tests of WCAG 2.2 [success criterion 2.3.1](https://www.w3.org/WAI/WCAG22/Understanding/three-flashes-or-below-threshold.html), with the thresholds of its [glossary](https://www.w3.org/TR/WCAG22/#dfn-general-flash-and-red-flash-thresholds), and the regular pattern test of [ITU-R BT.1702](https://www.itu.int/rec/R-REC-BT.1702) and [XAG 118](https://learn.microsoft.com/en-us/gaming/accessibility/xbox-accessibility-guidelines/118), and exits 1 when any second or frame fails. The analysis is NSGo Game's (`pkg/a11y/flash`), the same one `gametest.Photosensitivity` and `game check flashes` run, so a frame sequence passes or fails here as it does in a game's own tests.

```sh
kiln flashcheck out/hero-cast/ -plot hero-cast-flash.png
kiln flashcheck muzzle.png -grid 4x4 -fps 30 -loop -viewing desktop
kiln flashcheck hud-alert.gif -json
kiln flashcheck hero.scene.yaml -anim hero-cast.cutscene.yaml -report junit -report-out flash.xml
```

- Inputs are a directory of PNG frames, such as `kiln frames`' output (its `manifest.json` gives the frame rate and loop), PNG files or a quoted glob, a GIF with its own delays (under 2/100 s plays as 1/10 s, as browsers play it) and loop setting, a flipbook sheet read with `-grid CxR` (`-frames N` uses the first N cells), or a scene with `-anim`, rendered at `-size` (default 320x180) exactly as `kiln frames` renders it. PNG frames and sheets play at `-fps` (default 30). Transparent pixels show over `-bg` (default black).
- Frames are box-averaged in linear light to at most 160 cells across; a cell's relative luminance follows WCAG's sRGB definition. Its luminance over time is split into transitions between adjacent peaks and valleys at least 0.1 apart, and a transition counts as half a general flash when its darker state is below 0.80. A cell's colour moving more than 0.2 in CIE 1976 u'v' to or from a saturated red (R/(R+G+B) of 0.8 or more, on linear values) counts as half a red flash; black takes the white point's chromaticity.
- Every one-second window from each frame on fails when the cells with seven transitions or more (more than three flashes) cover more than `-area` (default 0.25): of the whole frame with `-viewing tv`, the default, as ITU-R BT.1702 measures a screen, or of any 10 degree field with `-viewing desktop`, a third of the frame across and down, WCAG's 341x256 pixels of 1024x768. Fine patterns that even out within a cell, such as a pixel checkerboard, do not flash.
- The pattern test, which `-patterns=false` skips, follows BT.1702's measurement guidance, the same as Ofcom's: a regular pattern is more than five light-dark pairs of stripes, or rows of elements such as a checkerboard's, whose bars differ in relative luminance by 0.1 or more with the darker below 0.80, the flash thresholds. Each row and column of a frame, box-averaged to at most 320 samples across, is split into peaks and valleys as a cell's luminance is over time; a run of 12 or more whose light-dark periods each stay within 1.5 times the one before is a pattern, and a stripe may be one sample wide, as in NSGo Game's analyser.
- A frame fails when its patterns cover more than `-area` of the frame or field. BT.1702 allows stationary stripes 40% and changing ones 25%, but XAG 118 fails any pattern over about 20%, so Kiln holds stationary and changing patterns alike to `-area`. Patterns that flow smoothly in one direction are exempt as BT.1702 exempts them: each 32-sample tile is matched against the frames before and after, unmoved and shifted under half the stripes' period, and a tile drifting the same way both times is left out. A stripe moving half its period a frame or more cannot be told from one reversing and is judged, as is a tile that mixes a drifting pattern with a still one.
- `-loop` plays the frames again after the last, so flashes and pattern motion across the seam count; windows are then reported within one play.
- `-json` lists each test's worst second or frame and each run of failing windows with its kind (`general`, `red` or `pattern`), first and last frame (1-based), start and end time, most flashes a second or a pattern's stripe pairs and `stationary` or `changing` motion, and its area. `-report` writes one `general-flash`, `red-flash` or `pattern` finding per run.
- `-plot` draws a strip with a column per frame: its mean colour, its mean relative luminance as a white line over the flashing area of the second starting there (general orange, red red) and a blue tick at its pattern area, guides at 0.80 and the area limit, and a band green where the frame passes, orange, red or crimson where a failing flash window covers it and blue where only its pattern fails.
- Results are the same on every run; the analysis is sequential and the JSON is rounded to four decimals.

### Silhouette lineup

`kiln lineup` checks that a cast reads by shape alone, the silhouette test Team Fortress 2 and Overwatch put their heroes through: players must tell characters apart in black at gameplay distance. It renders each character's silhouette on the CPU from one gameplay view at the same on-screen height, aligns them by the feet, measures every pair, and exits 1 when a pair is too alike or, with `-backdrop`, a figure does not stand out from the background by value.

```sh
kiln lineup scout.glb soldier.glb heavy.glb medic.glb -o out/cast.png
kiln lineup -view three-quarter -height-px 96 cast/*.sculpt.yaml -json
kiln lineup -backdrop level-dusk.png hero.assembly.yaml enemy.glb -report sarif -report-out lineup.sarif
```

- Characters are any model `kiln render` takes, a model file, sculpt, CAD part or assembly, or a scene, which is drawn whole, so pass the character rather than a staged scene with a ground. Each is drawn through the object-ID silhouette `kiln compare` uses, with an orthographic camera facing +Z: `-view front` (the default), `three-quarter` (45 degrees around, 15 down), `side` (from +X) or `iso` (45 around, 35.26 down). `-height-px` (default 128, a character at mid range in a 1080p third-person view) sets how tall the figure is on screen; smaller is harsher, as at a distance.
- Each silhouette is cropped and scaled to exactly `-height-px` tall, so a character and the same model 2% larger match, and placed with its feet, the mean column of its lowest tenth of rows, on the centre column of one shared canvas.
- A pair is too alike when the aligned silhouettes' intersection over union reaches `-max-iou` (default 0.85), or when their outlines' radial profiles differ by no more than `-min-distance` (default 0.02). The profile is the distance from the silhouette's centroid to its farthest pixel along 64 directions, clockwise from straight up, in silhouette heights; the distance is the mean difference over the directions. It does not change with size or position, and catches outlines that agree while the IoU is lowered by a thin limb a pixel off.
- `-backdrop` takes a colour `#rrggbb` or a PNG or JPEG stretched behind each figure. A figure's value is the mean WCAG relative luminance of its unlit colours, the backdrop's the mean behind its silhouette, and a contrast ratio under `-min-contrast` (default 3, WCAG 1.4.11's for graphics) fails.
- The contact sheet (`-o`, default `out/lineup.png`) shows the aligned silhouettes side by side, numbered, framed red when in a pair too alike and underlined orange when low in contrast, filled with the figure's mean colour over the backdrop with `-backdrop`, and below them the IoU matrix in percent from blue at 0 to red at 1, too-alike cells outlined.
- `-json` lists each figure's width, area and, with `-backdrop`, its luminance, the backdrop's and the contrast, and each pair's `iou`, `distance` and `tooAlike`. `-report` writes a `silhouette-too-alike` finding on the first character of each pair, naming the second, and a `low-value-contrast` finding per figure. The models' info notes are left out; their warnings and errors stay.
- Results are the same on every run of one architecture; the JSON is rounded to four decimals.

### Duplicate mesh commands

Some mesh, texture and animation operations used to have two or more commands, often a plain name and a `mesh…` name such as `subdiv` and `meshsubdiv`, a short and a long `tex…` name such as `texquant` and `texquantize`, or two `anim…` names such as `animtrim` and `animcrop`. Each was merged into the command in the left column, which does the job of the commands beside it; most mesh commands there read more model formats and scenes, and write more mesh formats, than the ones they replaced, and each one's usage line and `-o` help name its own. A removed command fails, as a command, a `kiln help` topic or a pipeline or plan step, with the flags that do its job on the command that replaced it. Commands of one name and different subjects, such as the interior props of `gen kit bakery` and the shopfronts of `gen mesh bakery`, were never duplicates. Two generators of one subject are duplicates when they build the same kind of thing with styles of the same or synonymous names, or the styles of one are a subset of the other's; the one is merged into the other as values of its style selector that write the same bytes. Generators of one subject that build different things are not duplicates. The procedural generators, once commands of their own such as `meshbackhoe`, `texlinen` and `tavern`, run as `kiln gen mesh backhoe`, `kiln gen tex linen` and `kiln gen kit tavern`, and their old names fail the same way, naming the generator to run. A texture generator writes one image, for which `-o` must end in `.png`, or a set of PBR maps, for which `-o dir` is a folder of `albedo.png`, `normal.png`, `roughness.png`, `ao.png`, `height.png` and what else the kind has, and `-o x.png` is the albedo with `x_normal.png` and the others beside it.

Two operations were merged into `matswap` and fail the same way: `matops list` is `matswap -list`, and `matops edit` is `matswap -slot <name>` with the same parameters as flags. `meshdouble -mode material` is `matswap -double-sided true`.

| Run | Instead of |
| --- | --- |
| `subdiv` | `meshsubdiv` and `topo` |
| `wire` | `meshwireframe` and `truss` |
| `remesh` | `meshremesh` |
| `weld` | `meshweld` |
| `meshclean` | `meshrepair`, `meshnormalize` and `seam` |
| `wnormals` | `meshnormal` |
| `cap` | `meshcap` |
| `mirror` | `meshmirror`, `meshsymmetry` and `symmetrize` |
| `bisect` | `meshslice` and `meshcut` |
| `bend` | `meshbend`, `meshtaper`, `meshtwist`, `deform` and `meshshear` |
| `cast` | `meshspherize` |
| `wave` | `meshwave` |
| `displace` | `meshdisplace` and `meshnoise` |
| `lattice` | `meshlattice` |
| `solidify` | `meshsolidify` |
| `array` | `mesharray` and `meshinst` |
| `gen mesh screw` | `meshscrew` |
| `shrinkwrap` | `meshshrinkwrap` |
| `bevel` | `meshbevel` |
| `decal` | `meshdecal` |
| `scatter` | `meshscatter` |
| `merge` | `meshmerge` and `snap` |
| `split` | `meshsplit` and `islands` |
| `meshexplode` | `explode` |
| `meshoutline` | `outline3d` |
| `cage` | `meshcage` |
| `hull` | `meshcollider`, `collider` and `proxy` |
| `optimize` | `meshoptimize` |
| `lodgen` | `meshlod` |
| `pivot` | `meshpivot`, `meshcenter`, `fitscale`, `meshscale`, `meshrot` and `meshtransform` |
| `navmesh` | `meshnavmesh` |
| `smooth` | `meshrelax` |
| `edgesplit` | `meshcrease` |
| `transfer` | `normalxfer` |
| `shape` | `blendshape` |
| `meshtangent` | `meshtangents` |
| `meshskinfix` | `skinprune` |
| `rigcheck` | `meshskincheck` |
| `lightmapuv` | `meshlightmap` |
| `triplanar` | `meshuvproject` |
| `uvfix` | `uvxform`, `meshuvtransform`, `meshuvcopy` and `meshuvtile` |
| `meshquantize` | `meshalign` |
| `vcolor` | `vcol`, `vtxbake`, `meshcolorbake`, `vtxcolor`, `meshvcolor` and `dirtyvc` |
| `boolean` | `csg` |
| `curve` | `meshpipe` and `spline` |
| `matswap` | `meshmatassign` |
| `voxelize` | `meshvoxel` |
| `gen mesh grid` | `heightmap` |
| `gen mesh soccer` | `meshgoalpost` |
| `uv` | `meshuvpack` |
| `gen kit arch` | `meshwall` |
| `texquantize` | `texquant`, `texposter` and `texdither` |
| `splat` | `texsplat` and `texsplatmap` |
| `texseamless` | `texseam` and `texwrap` |
| `texroughness` | `texrough` |
| `texcrop` | `textrim` and `texbounds` |
| `texsheet` | `texcontactsheet` |
| `textransform` | `texflip` |
| `texoutline` | `texoutline2d` and `texshadow` |
| `gen tex voronoi` | `texworley` |
| `gen tex brickwall` | `texbrick` |
| `gen tex cobblestone` | `texcobble`, `texcobblestreet`, `texcobblewet` and `texwetcobble` |
| `gen tex ceramic` | `textile` and `texceramicgrid` |
| `gen tex water` | `texwaternormal` |
| `gen tex foliagecard` | `texfoliage` |
| `gen tex spark` | `texradial` |
| `gen tex circuitry` | `texcircuit`, `texcircuitgold` and `texcircuitboard` |
| `gen mesh ambulance` | `meshambulancevan` |
| `gen mesh quadbike` | `meshatv` |
| `gen mesh firetruck` | `meshfireengine` |
| `gen mesh garbage` | `meshgarbagetruck` |
| `gen mesh forklift` | `meshforklifttruck` and `meshforkliftprop` |
| `gen mesh drone` | `meshdronequad` |
| `gen mesh glider` | `meshgliderplane` |
| `gen mesh gondolalift` | `meshgondola` |
| `gen mesh tractor` | `meshtractorfarm` |
| `gen mesh welder` | `meshweldingcart` |
| `gen mesh catapult` | `meshcatapultsiege` |
| `gen mesh harborcrane` | `meshdockcrane` |
| `gen mesh cannon` | `meshartillery`, `meshartillerygun` and `meshcannonfield` |
| `gen mesh anvil` | `meshanvilforge` |
| `gen mesh blacksmithforge` | `meshforgehearth` and `meshsmithy` |
| `gen mesh craftstation` | `meshforge` |
| `gen mesh dhow` | `meshdhowsail` |
| `gen mesh fumehood` | `meshfume` |
| `gen mesh goboard` | `meshgoatable` |
| `gen mesh signalbox` | `meshsignalsbox` |
| `gen mesh wardrum` | `meshdrumwar` |
| `gen mesh chandelier` | `meshchandeliers` |
| `gen mesh mechlegs` | `meshmechleg` |
| `gen mesh grandfatherclock` | `meshgrandfather` |
| `gen mesh gargoyle` | `meshgargoyleperch` |
| `gen mesh altar` | `meshaltarstone` and `meshrunealtar` |
| `gen mesh stasis` | `meshcryochamber`, `meshstasisvat`, `meshcryotube` and `meshcryopod` |
| `gen mesh arcade` | `mesharcadebox` and `mesharcadecab` |
| `gen mesh airlock` | `meshairlockdoor` |
| `gen mesh atm` | `meshatmkiosk` |
| `gen mesh helipad` | `meshhelipadprop` |
| `gen kit lighthouse` | `harbor` |
| `gen tex acoustic` | `texacousticfoam` and `texacoustictile` |
| `gen tex quilt` | `texleatherquilt` and `texquiltedleather` |
| `gen tex tatami` | `textatamiweave` |
| `gen tex knit` | `texknitwool` |
| `gen tex parquet` | `texparquetwood` |
| `gen tex roof` | `texroofing`, `texslateroof` and `texterracottaroof` |
| `gen tex scale` | `texscales` and `texscalesarmor` |
| `gen tex wood` | `texwoodgrain` and `texwoodplank` |
| `gen tex warning` | `texstripes` |
| `gen tex trimpack` | `trimtex` |
| `gen mesh stairs` | `meshstairs` |
| `gen mesh mech` | `meshmech` |
| `gen tex noise` | `texnoise` and `texperlin` |
| `gen tex flipbook` | `texflipbook` |
| `gen tex sky` | `skybox` and `texnebula` |
| `terrain` | `meshterrain` |
| `texdiff` | `diff` |
| `texchannel` | `texchan` and `texinvert` |
| `texcurvature` | `texcurv` |
| `texheightbake` | `heightbake` |
| `gen tex flow` | `texflowmap` |
| `gen mesh canoe` | `meshcanoecraft` |
| `gen mesh kayak` | `meshkayakboat` |
| `gen mesh hovercraft` | `meshhovercraftboat` |
| `gen mesh jetski` | `meshjetskiboat` |
| `gen mesh sailboat` | `meshsailboatcraft` |
| `gen mesh boat` | `meshrowboatcraft` |
| `gen mesh submarine` | `meshsubmarinehull`, `meshsubmersible` and `meshbathyscaphe` |
| `gen mesh buoy` | `meshbuoymarker` and `meshbuoybell` |
| `gen mesh anchor` | `meshshipanchor` |
| `gen mesh generator` | `meshgeneratorpod` |
| `gen mesh serverrack` | `meshserverblade` |
| `gen mesh satellitedish` | `meshradiodish` |
| `gen mesh reactorcore` | `meshreactor` and `meshwarpcore` |
| `gen mesh solararray` | `meshsolar` and `meshsolarpod` |
| `gen mesh holotable` | `meshhologramtable` |
| `gen mesh teleporter` | `meshteleporterpad` |
| `gen mesh mailbox` | `meshmaildrop` and `meshpostboxprop` |
| `gen mesh organ` | `meshpipeorgan` and `meshorganpipe` |
| `gen mesh kiln` | `meshpotterykiln` |
| `gen mesh phonebooth` | `meshpayphonebooth` |
| `gen mesh jukebox` | `meshjukeboxprop` |
| `gen mesh shoppingcart` | `meshshopcart` |
| `gen mesh swing` | `meshswingframe` |
| `gen mesh guardbooth` | `meshguardshack` and `meshsentrybox` |
| `gen mesh tree` | `meshtree` |
| `gen mesh rock` | `meshrock` |
| `gen mesh fence` | `meshfence` |
| `gen mesh sign` | `meshsign` |
| `gen mesh turret` | `meshturret`, `meshturretgun` and `meshlaserturret` |
| `gen mesh train` | `meshtrain` |
| `gen tex diamond` | `texcheckerplate` and `texcheckplate` |
| `gen tex carbonfiber` | `texcarbonweave` and `texcarbon` |
| `gen tex corrugated` | `texcorrugatedtin` and `texcorrugatedrust` |
| `gen tex chainlink` | `texchainlinkfence` |
| `gen tex metalplate` | `texmetal` |
| `gen tex scifi` | `texpanel` |
| `gen tex perforatedmetal` | `texperforatedsteel` |
| `gen tex rustysteel` | `texrustplate` |
| `gen tex mossyrock` | `texmossrock` and `texmossystone` |
| `gen tex terracotta` | `texterracottatile` |
| `gen tex stucco` | `texstuccowall` |
| `gen tex terrazzo` | `texterrazzotile` |
| `gen tex cork` | `texcorkboard` |
| `gen tex copper` | `texcopperpatina` and `texpatina` |
| `gen tex asphalt` | `texasphaltstripe`, `texcrackedasphalt` and `texwetasphalt` |
| `gen tex basalt` | `texbasaltcolumn` |
| `gen tex lava` | `texlavaflow` |
| `gen tex shingle` | `texwoodshingles` |
| `gen tex canvas` | `texcanvasfabric` |
| `gen tex denim` | `texdenimtwill` and `texdenimfabric` |
| `gen tex granite` | `texgranitepolish` |
| `gen tex louver` | `texventlouver` |
| `gen tex knurl` | `texknurling` |
| `gen tex mud` | `texmuddyground` |
| `gen tex leather` | `texleatherstitch` |
| `gen tex carpet` | `texcarpetpersian` |
| `gen tex bark` | `texbarkpine`, `texbarkbirch`, `texmossybark`, `texbirch` and `texpinebark` |
| `gen tex honeycomb` | `texcarbonhoneycomb` and `texhexmesh` |
| `gen tex marble` | `texmarbleslab` and `texmarblevein` |
| `gen tex concrete` | `texagedconcrete`, `texwetconcrete` and `texconcreteform` |
| `gen tex plaster` | `texdamagedplaster` and `texplastercrack` |
| `gen tex slate` | `texslatefloor` and `texslatecliff` |
| `gen tex sandstone` | `texsandstonewall` |
| `gen tex sand` | `texsanddunes` and `texsanddune` |
| `gen tex snow` | `texsnowtrack` and `texsnowdrift` |
| `gen tex bamboo` | `texbamboomat` |
| `gen tex rattan` | `texwovenrattan` |
| `gen tex burlap` | `texwovenburlap` |
| `gen tex velvet` | `texfabricvelvet` |
| `gen tex ice` | `texiceglacier`, `texicecrack` and `texglacier` |
| `gen tex crackedmud` | `texmudcrack` |
| `gen tex gravel` | `texgravelroad` |
| `gen tex herringbone` | `texbrickherringbone` and `textweedwool` |
| `gen tex rubbermat` | `texrubbergrid` and `texribbedrubber` |
| `gen tex linen` | `texlinenweave` |
| `gen tex dirt` | `texdryearth` and `texredclay` |
| `gen tex wallpaper` | `texpaperwall` |
| `gen tex stainedglass` | `texmosaicglass` |
| `gen tex decal` | `texdamage` |
| `gen tex gradient` | `texramp` |
| `gen tex shader` | `texmatcap` |
| `texpack` | `orm` and `texormpack` |
| `texblur` | `texblur2d`, `texbilateral`, `texsharpen`, `texfilter` and `texdetail` |
| `texsrgb` | `texgamma` |
| `texlut` | `texhald` and `lens` |
| `texcolorgrade` | `texgrade` |
| `texwarp` | `texswirl` |
| `texnormalblend` | `normdetail` |
| `texture` | `pbrtex` and `texbake` |
| `gen tex uvgrid` | `uvchecker` |
| `dilate` | `texpad` and `texbleed` |
| `texmip` | `mipchain` |
| `glbopt` | `texresize` |
| `animspeed` | `animspeedscale` |
| `animcompress` | `animbake`, `animdecimate`, `animdedup` and `animresamp` |
| `facescore` | `score` |
| `slopemat` | `masksplit` |
| `animmirror` | `animmirrorx` and `clip mirror` |
| `rootmotion` | `animrootmotion` and `clip rootmotion` |
| `animstat` | `animinfo` and `animaudit` |
| `animtrim` | `animcrop` and `animclip` |
| `animoffset` | `animphase` |
| `animloop` | `animloopfix` and `clip loop` |
| `pose` | `posebake` |
| `animcopy` | `animdrop` |
| `animfilter` | `animextract` and `animstrip` |
| `clip` | `animblend` |
| `audiobake` | `soundbake` |
| `destruct` | `fracture` |
| `clothsim` | `clothbake` |
| `check` | `preflight` and `glbbudget` |
| `gen mesh vfx` | `vfxtrail` |
| `gen mesh hydrant` | `meshfirehydrant` |
| `gen mesh gramophone` | `meshphonograph` |
| `gen mesh centrifuge` | `meshlabcentrifuge` |
| `gen mesh orrery` | `meshclockworkorrery` |
| `gen mesh longship` | `meshvikingboat` |
| `gen mesh basketball` | `meshbasketballhoop` and `meshhoopball` |
| `gen mesh pooltable` | `meshbilliard` |
| `gen mesh wrestling` | `meshwrestlingring` |
| `gen mesh boxing` | `meshboxingring` and `meshoctagonring` |
| `gen mesh bowling` | `meshbowlinglane` |
| `gen mesh pinball` | `meshpinballprop` |
| `gen mesh busstop` | `meshbusstopprop` |
| `gen mesh beehive` | `meshbeehivebox` and `meshbeekeeping` |
| `gen mesh compressor` | `meshaircompressor` |
| `gen mesh throne` | `meshthronechair` |
| `gen mesh yacht` | `meshyachtboat` |
| `gen mesh bus` | `meshcitybus` |
| `gen mesh harvester` | `meshcombine` |
| `gen mesh turnstile` | `meshticketgate` and `meshsubwaygate` |
| `gen mesh cargoship` | `meshcontainership` |
| `gen mesh obelisk` | `meshobeliskrune` |
| `gen mesh lathe` | `meshcnclathe` |
| `gen mesh lighthouse` | `meshlighthouseprop` |
| `gen mesh chest` | `meshtreasurechest` |
| `gen mesh bookshelf` | `meshbookcase` |
| `gen mesh galleon` | `meshpirateship` |
| `gen mesh wagon` | `meshchuckwagon` |
| `gen mesh bench` | `meshstreetbench` |
| `gen mesh doghouse` | `meshkennel` |
| `gen mesh fireplace` | `meshhearth` |
| `gen mesh fishingboat` | `meshtrawler` |
| `gen mesh console` | `meshconsoledesk` |
| `gen mesh runestone` | `meshwaystone` and `meshmenhir` |
| `gen mesh torch` | `meshtorchwall` |
| `gen mesh vending` | `meshvendingdrink` |
| `gen mesh press` | `meshpressbrake` |
| `gen mesh flag` | `meshwarbanner` |
| `gen mesh book` | `meshspellbook` |
| `gen mesh ammobox` | `meshammocrate` |
| `gen mesh supplydrop` | `meshdropcrate` |
| `gen mesh piano` | `meshgrandpiano` |
| `gen mesh arch` | `meshstonearch` |
| `gen mesh boiler` | `meshboilermachine` |
| `gen mesh canopybed` | `meshroyalbed` |
| `gen mesh kiosk` | `meshstreetvendor` |
| `gen mesh portal` | `meshportalring` and `meshportalgate` |
| `gen mesh tent` | `meshfieldtent` |
| `gen mesh pier` | `meshfishingpier` and `meshdock` |
| `gen mesh circus` | `meshcircustent` |
| `gen mesh pillory` | `meshstocks` |
| `gen mesh bulldozer` | `meshbulldozertrack` |
| `gen mesh conveyor` | `meshconveyorsort` and `meshbaggagebelt` |
| `gen mesh barricade` | `meshbarricadewall` |
| `gen mesh loom` | `meshsewingloom` |
| `gen mesh crane` | `meshcraneboom`, `meshcranetower` and `meshgantrycrane` |
| `gen mesh gurney` | `meshmedbaybed` |
| `gen mesh carousel` | `meshmerrygoround` |
| `gen mesh pyramid` | `meshziggurat` |
| `gen mesh watchtower` | `meshguardtower` and `meshwatchpost` |
| `gen mesh observatory` | `meshobservatorydome` |
| `gen mesh skatepark` | `meshskatebowl` |
| `gen mesh desk` | `meshdeskoffice` |
| `gen mesh hammer` | `meshwarhammer` |
| `gen mesh bell` | `meshbellstand` |
| `gen mesh pillar` | `meshruinedpillar` |
| `gen mesh streetcar` | `meshtramcar` |
| `gen mesh tavernbar` | `meshbarcounter` |
| `gen mesh bridge` | `mesharchbridge`, `meshfootbridge` and `meshbridgearch` |
| `gen mesh banquet` | `meshdiningtable` |
| `gen mesh tanktruck` | `meshfueltanker` |
| `gen mesh streetlamp` | `meshlamp` |
| `gen mesh noticeboard` | `meshbountyboard` |
| `gen kit jungle` | `sanctuary` |
| `gen kit sawmill` | `lumberyard` |
| `gen kit izakaya` | `sushi` |
| `gen kit bazaar` | `caravan` |
| `gen kit pagoda` | `teahouse` |
| `gen kit cyber` | `cyberbar` |
| `gen kit winery` | `vineyard` |
| `gen kit windmill` | `watermill` |
| `gen kit industrial` | `scaffold` |
| `gen kit forum` | `colosseum` |
| `inspect` | `meshinfo` and `manifold` |
| `clothseparate` | `cloth-separate` |
| `texatlas` | `psd` |
| `parts` | `meshsubmesh` |
| `road` | `meshroad` |

## Scene files

By default, 3D scene assets resolve from the directory containing the scene. For a scene under `game/scenes/` that names `assets/tree.glb` under `game/`, use `kiln render game/scenes/town.scene.yaml -asset-root game`. The project directory must contain the scene. The same flag works with `check`, `inspect`, `frames`, `views` and `turntable`. Automatic lightmap sidecars stay beside the scene.

A scene is NSGo Game's scene format, version 4, unchanged: `kiln schema` prints its JSON Schema. A scene that passes `kiln check` also loads in NSGo Game.

<!-- kiln: pedal.scene.yaml -->
```yaml
version: 4
name: Pedal
layers:
  - name: main
    objects:
      - id: cam
        x: 1.2
        "y": 0.9
        posZ: 1.6
        rotX: -0.25
        rotY: 0.6
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 3
        rotX: -0.9
        rotY: 0.4
        light:
          kind: directional
          shadows: true
      - id: ground
        scaleX: 1.5
        scaleZ: 1.5
        mesh: plane
      # The stand: a post holding the axle, and a post with a seat holding the hip.
      - id: axle_post
        "y": 0.1925
        posZ: -0.03
        scaleX: 0.03
        scaleY: 0.385
        scaleZ: 0.02
        mesh: box
      - id: axle
        "y": 0.4
        rotX: 1.5708
        csg: {op: union}
        children:
          - id: axle_shape
            csg: {shape: cylinder, radius: 0.015, height: 0.08, segments: 12}
      - id: seat_post
        x: -0.3
        "y": 0.5
        posZ: 0.1
        scaleX: 0.03
        scaleY: 1
        scaleZ: 0.03
        mesh: box
      - id: seat
        x: -0.175
        "y": 1
        posZ: 0.1
        scaleX: 0.28
        scaleY: 0.03
        scaleZ: 0.06
        mesh: box
      # The crank is an unscaled pivot; its arm and pedals are scaled leaves or further pivots.
      - id: crank
        "y": 0.4
        children:
          - id: crank_arm
            scaleX: 0.34
            scaleY: 0.02
            scaleZ: 0.02
            mesh: box
            material: materials/red.material.yaml
          - id: pedal_l
            x: -0.15
            posZ: -0.1
            children:
              - id: spindle_l
                posZ: 0.05
                scaleX: 0.015
                scaleY: 0.015
                scaleZ: 0.1
                mesh: box
              - id: pedal_l_box
                scaleX: 0.08
                scaleY: 0.02
                scaleZ: 0.04
                mesh: box
          - id: pedal_r
            x: 0.15
            posZ: 0.1
            children:
              - id: spindle_r
                posZ: -0.05
                scaleX: 0.015
                scaleY: 0.015
                scaleZ: 0.1
                mesh: box
              - id: pedal_r_box
                scaleX: 0.08
                scaleY: 0.02
                scaleZ: 0.04
                mesh: box
              - id: pedal_r_foot
                "y": 0.02
      # A leg: unscaled joints hip -> knee -> ankle, each bone a scaled leaf turned along it.
      - id: hip
        x: -0.05
        "y": 1
        posZ: 0.1
        children:
          - id: thigh
            x: 0.05
            "y": -0.19
            rotZ: 0.2573
            scaleX: 0.04
            scaleY: 0.393
            scaleZ: 0.04
            mesh: box
          - id: knee
            x: 0.1
            "y": -0.38
            children:
              - id: shin
                x: -0.05
                "y": -0.19
                rotZ: -0.2573
                scaleX: 0.035
                scaleY: 0.393
                scaleZ: 0.035
                mesh: box
              - id: ankle
                x: -0.1
                "y": -0.38
```

A material is a file of its own, named by its path from the scene's directory:

<!-- kiln: materials/red.material.yaml -->
```yaml
type: material
version: 1
name: Red
baseColor: '#c8323c'
roughness: 0.4
```

An object without `material` draws in a plain default material. `kiln spec material` lists every material key, such as `transmission`, `ior` and `clearcoat`, and which of them the path tracer draws.

### Units and axes

- Lengths are metres, +Y is up.
- STL carries no unit, and slicers and CAD tools write and read it in millimetres with +Z up, so kiln does too: `import`, `mesh`, `render`, `inspect` and the other commands that take a model file read an `.stl` that way, and `.stl` outputs are written that way. OBJ and glTF are metres with +Y up. `-unit` and `-up` on `import`, `export` and `mesh` override this for a file that differs. A `model:` an object of a scene file names is read as it is, with no conversion, so place an `.stl` there with `rotX: -1.5707963` and a scale of 0.001, as `kiln import` writes it.
- An `.obj` output writes a material library (`.mtl`) beside it, named after it, with each material's base colour, emission, opacity, roughness and metalness and its base colour map as a PNG; `-json` lists them under `sidecars`. Materials are named after their material files, and those of a `.glb` keep their names.
- A position is `x`, `"y"` and `posZ`. Scene files write `"y"` quoted, as NSGo Game's own files do, so YAML 1.1 readers do not take it for a boolean. `z` is the 2D draw order, a whole number, and does not move a 3D object (`z-is-draw-order`).
- Rotations are **radians**: `rotX`, `rotY` and `rotZ` about fixed axes, applied X first, then Y, then Z (the rotation Rz·Ry·Rx). `rotation` is the 2D rotation and does nothing in 3D (`rotation-is-2d`). A rotation over a full turn is almost always degrees written by mistake (`radians-expected`). The one angle a scene writes in degrees is a CSG polygon's `spinDegrees`.
- Cameras and lights look down their local -Z. An unrotated camera looks towards -Z with +Y up; `rotX: -0.25` tilts it down, `rotY: 0.6` turns it to the left.
- `mesh:` names a built-in primitive (`box`, `sphere`, `plane`, `capsule`, `cylinder`) of unit size: scale the object to size it.

### FBX models

A scene's `model:` loads glTF, OBJ and STL, so kiln reads an `.fbx`, such as a Mixamo download, an asset-store pack or a DCC handoff, by converting it to a `.glb`: `kiln convert hero.fbx -o hero.glb` writes one, and `render`, `rig`, `retarget -from`, `bvh`, `vrm`, `mesh` and the other commands that take a model file convert an `.fbx` input in memory, except those that write a scene drawing it: `import` writes `hero.fbx.glb` beside the model, and `lighting` and `camera` beside the scene they write, reported as `converted`. `-json` reports what the file holds under `fbx` and lists what it left out under `dropped`.

- Only binary FBX 7.x is read; an ASCII file is refused, so re-export it as binary.
- The file's own axes and `UnitScaleFactor` are turned to metres with +Y up, right-handed, so `-unit` and `-up` do not apply.
- Transforms keep pre- and post-rotation, rotation order and rotation and scaling pivots and offsets. An `InheritType` other than the default, which glTF cannot express, and the per-axis spherical rotation order are reported.
- Polygons of any size are triangulated, and normals, UVs and vertex colours are read in every mapping and reference mode, keeping two UV sets, those the material's maps name first, and one colour set. Polygons pick their material per polygon.
- Lambert and Phong materials become PBR as Blender's importer approximates them: base colour is `DiffuseColor` × `DiffuseFactor` and its map, roughness is 1 − √`ShininessExponent` / 10 (1 for Lambert), metallic is `ReflectionFactor` where `ReflectionColor` is not black, alpha is `Opacity` or 1 − `TransparencyFactor`, and the normal, emissive and diffuse maps are kept, each at the UV set its texture's `UVSet` names, scaled, turned and moved by its `Scaling`, `Rotation` and `Translation`. Bump maps, other slots and further UV sets are reported. Textures are read from the file's embedded content or from their file name, relative to the `.fbx` and then by base name beside it.
- A skin keeps each vertex's four strongest influences, renormalized, and reports vertices that had more or none. Blend shapes become morph targets; in-between shapes are reported and their full shape kept.
- Each animation stack becomes one clip of its first layer, sampled at its keys or, for cubic and stepped keys, at the file's frame rate. `DeformPercent` curves drive the morph weights; extra layers and tangent weights are reported.
- An `.fbx` output writes a map on the second UV set, or with a transform of its own, with its texture's `UVSet`, `Scaling`, `Rotation` and `Translation`. Blender's FBX importer does not follow them, so take such a model to Blender as `.glb` or USD.

### USD and Collada models

The commands that take a model file read a USD stage (`.usda`, or a `.usdz` package whose first layer is `.usda`) and a Collada 1.4 or 1.5 `.dae` as they read an `.fbx`, and `kiln convert set.usdz -o set.glb` writes the `.glb`; `import`, `lighting` and `camera` write `set.usdz.glb` as they do for an `.fbx`. `-json` reports what the file holds under `usd` or `collada` and lists what it left out under `dropped`.

- Binary `.usdc` crate layers are refused as not supported yet; save the stage as `.usda`.
- `metersPerUnit` and `upAxis`, or Collada's `asset/unit` and `up_axis`, are turned to metres with +Y up, so `-unit` and `-up` do not apply.
- USD sublayers, references and payloads to `.usda` files by relative path and the selected variants are composed; inherits and specializes arcs, `!resetXformStack!`, instancers and non-mesh gprims are reported and left out.
- Polygons of any size are triangulated by ear clipping. USD normals, texture coordinates and `displayColor` are read in every interpolation, indexed or not, with up to two UV primvars, those the materials read first; `GeomSubset` material bindings split a mesh into parts, and a `leftHanded` mesh is rewound.
- USD materials read `UsdPreviewSurface`: diffuse colour, metallic, roughness, emissive colour, opacity and its threshold, and normal and occlusion maps through `UsdUVTexture`, its scale, bias and wrap modes, the UV primvar it reads and a `UsdTransform2d`. The specular workflow, clearcoat and displacement are reported.
- Collada's `lambert`, `phong` and `blinn` become PBR with metallic 0, base colour from `diffuse` and its texture, alpha from `transparent` and `transparency`, and roughness (2 / (shininess + 2))^¼ (1 for Lambert or a black specular); `constant` becomes unlit and a bump map in an FCOLLADA, OpenCOLLADA or MAX3D extra a normal map. Each map is read at the `TEXCOORD` set its `bind_vertex_input` gives, of which a mesh keeps two, through Maya's repeat, offset and `rotateUV` where its texture has them. Images are read relative to the `.dae`, then by base name beside it.
- Collada skins keep each vertex's four strongest joints with the bind shape baked into the mesh, morph controllers, `NORMALIZED` or `RELATIVE` and alone or under a skin, become morph targets at their `MORPH_WEIGHT` values, and node animations of `matrix`, `translate`, `rotate` and `scale` and of morph weights become clips, one per `animation_clip` or one for the whole file, sampled at their keys.
- UsdSkel skeletons become glTF skins: joints under the `Skeleton` prim at their rest transforms, each mesh's `skel:joints` order and four strongest influences of any `elementSize`, and `skel:geomBindTransform` baked into the mesh. Blend shapes, sparse or dense, become morph targets at the animation's weights; in-between shapes are reported. A mesh bound rigidly to one joint no animation moves, as Kiln writes a mesh with blend shapes and no skin, stays a rigid mesh.
- `SkelAnimation`s and time-sampled transform ops become one clip, `animation`, keyed at the union of their time codes and timed by the stage's `timeCodesPerSecond`.
- A `.dae` output, from `kiln export` or any command whose `-o` takes a mesh file, is Collada 1.4.1 in metres with Y up that kiln reads back to the same scene: node matrices, one common-profile effect per material (base colour, opacity, emission, roughness as a Blinn shininess, unlit and double-sided) with its base colour, emissive and normal maps written as PNGs beside it and read at their own UV sets and transforms, skins, `NORMALIZED` morph controllers and every clip as an `animation_clip` of node matrices and morph weights. The other maps are reported with `export-attribute-dropped`.

### 3MF packages

The commands that take a model file read a 3MF `.3mf` package as they read an `.fbx`, and `kiln convert part.3mf -o part.glb` writes the `.glb`; `-json` reports it under `threeMF`. Each build item becomes a root node at its transform, named after its object, components child nodes at theirs, and objects in other model files of the package, which the Production extension names by path, are followed. The model's unit and Z up are turned to metres with +Y up, so `-unit` and `-up` do not apply. Triangles take the base material their own properties or their object's name, as a material of its display colour, alpha blending below 255; colour groups, textures and other property groups, and extensions kiln does not know that the package requires, are reported under `dropped`. Normals are generated with a 60 degree crease.

### Blender files

The commands that take a model file read a Blender `.blend` file, without Blender, as they read an `.fbx`, and `kiln convert scene.blend -o scene.glb` writes the `.glb`; `-json` reports it under `blend`. Files Blender 2.93 and later saved read, gzip- or zstd-compressed or not, up to 200 times their compressed size, or 256 MB when that is more; what is damaged in one is left out and reported, or the file is refused. A geometry node whose settings make more than 2,097,152 points or other elements, a modifier or curve that grows to more than 4,194,304, a bevel of more than 5,000 segments, a volume of more than 16,777,216 voxels, a Boolean whose cuts go through more than 8,388,608 face corners and a Repeat zone or filter of more than 100,000 iterations are left out and reported, as are cached frames outside their cache's range. A scene or action that names a frame outside Blender's -1,048,574 to 1,048,574 is read as ending there; clips of more than 16,777,216 transforms, a mesh that changes its topology over more than 65,536 frames, morph targets of more than 33,554,432 offsets and weights and an unbaked simulation of more than 100,000 steps are left out and reported. Each scene, a background set among them, becomes a glTF scene of its own with its objects as nodes in their hierarchy, each node named after its object and its mesh after the object's data, the active scene the default one, turned to +Y up as Blender's glTF exporter writes them, so `-unit` and `-up` do not apply; `-json` names the scenes under `blend.scenes` when there are several. A file that draws nothing, such as one of cameras, lights and empties alone or a factory template with an empty Grease Pencil object, converts to a GLB of those nodes as Blender's exporter writes it, while `import` and the commands that take it as a model refuse it. Like the exporter, kiln keeps hidden objects and those of excluded collections, and leaves out the `glTF_not_exported` collection; `-json` reports under `render_hidden` the objects and collections hidden in renders, such as boolean cutters and Rigify widgets, which the exporter keeps unless its Renderable Objects option is on; `-evaluate render` draws none of them. With `-extras`, custom properties go into glTF `extras` as the exporter's Custom Properties option writes them: an object's on its nodes, mesh data's on its mesh beside `targetNames`, and those of materials, cameras, lights, bones, actions and scenes on the glTF materials, cameras, lights, joints, animations and scenes made from them, an ID a property points to written as its name and type, and bytes and Cycles' settings left out.

- Meshes are triangulated with one part per material slot and shaded with Blender's own corner normals, sharp edges and faces, auto smooth and custom normals included (a fan of corners for which Blender has no custom normal frame, its first edge along its own normal or its faces' normals cancelling out, gets unit normals, which glTF requires, where Blender shades it with zero or short ones); every UV map is kept, the render one as `TEXCOORD_0`, which the materials are baked over, and the others after it in their order (Blender's exporter writes them in their order and points textures at the render one); every colour attribute is kept too, as Blender's exporter keeps them, the one a material reads, or the render one of a mesh without materials, as `COLOR_0` and the others after it from `COLOR_1`, the render one first, over a white `COLOR_0` where the material reads none, so the materials draw as they do without them.
- Every object becomes a node under its name, parent and transform, as Blender's exporter writes it, so an empty, a speaker or a light probe stays a plain node a game can find by name, such as an attachment point under a bone, animated by its actions, one that hangs from a bone keyed below the bone's joint. An object a lattice parents with the Lattice parent type is deformed by it as by a Lattice modifier ahead of its own, evaluated again over the frames only where the lattice moves or the object's mesh changes, since Blender carries the deformation along with an object that alone moves, and one parented to a curve with Path Animation moves along the path at the curve's animated path time, turned by Follow and scaled by Radius, which is baked into the clips of an object whose action, or whose parent's, animates it and reported otherwise.
- Materials come from their shader node trees, evaluated as Cycles renders them: what does not vary over the surface becomes glTF factors, and the rest is baked over the render UV map into base colour, alpha, metallic-roughness, tangent-space normal, emission, coat, sheen and transmission maps. Mix Shader and Add Shader blend the Principled BSDFs, emission, transparency and other BSDFs they mix, and coat, sheen, transmission, IOR, specular, anisotropy, thin film and subsurface go to glTF's KHR material extensions. Image textures, packed in the file or found by their relative `//` paths, that reach a map unchanged are written into the `.glb` as they are (PNG and JPEG; other formats as PNG) rather than baked. Images are read from PNG, JPEG, JPEG 2000, BMP, TIFF, WebP, TGA, DDS (its first level), Photoshop documents (their merged composite, opaque, as Blender reads it), Radiance HDR and OpenEXR files (scanline or tiled, in any compression, the first part of a multipart one), DPX (8, 10, 12 and 16-bit luma, RGB and RGBA, packed or filled, its codes as stored whatever transfer it names, as Blender reads them), Cineon (10-bit, its printing densities turned to light as Blender turns them), SGI IRIS (8 and 16-bit, verbatim or run-length encoded) and AVIF (8, 10 and 12-bit, its first frame); other formats are reported and drawn magenta, as Cycles draws a missing image. Maps are baked at the size of the material's largest image, or 1024 pixels, unless `-bake-size` sets it. One map holds one surface, so where faces share texels of the render UV map, lying over each other or in other repeats of its square, and the material gives them different values, as one coloured by height does, the object and the share of the map are reported as `uv_overlap`. Where no face covers a texel of the UV square, as with UVs all outside it, the material keeps its factors alone, which is reported. Objects share a material as they do in Blender; one that reads the mesh, such as its positions, is baked for each object, and the objects it comes out the same for share it. A material whose images all pass through one constant Mapping of the render UV map keeps them as they are, with the Mapping as `KHR_texture_transform`, as Blender's exporter writes it; one that mixes transforms is baked larger, up to 4096 pixels, so a repeated texture keeps its texels, and what is lost beyond that is reported as `texture_resolution`. In a material that names the UV map of an image, each image is kept as it is on its own UV map and through its own constant Mapping, as `texCoord` and `KHR_texture_transform`, beside maps baked over the render UV map; an image on a third UV map, counted with the render one first, is baked, and so is a normal map that a Mapping mirrors or that lies on the second UV map under anisotropic highlights. Procedural textures, Blackbody, Wavelength and the geometry inputs (Geometry, Object Info, Tangent, Wireframe) evaluate as Cycles evaluates them, and Ambient Occlusion and Bevel trace rays against the object's own surface. The Sheen, Translucent and Subsurface Scattering BSDFs become glTF's sheen, diffuse transmission and subsurface, a volume's absorption becomes KHR_materials_volume with the mesh's thinnest extent as its thickness, and Toon, Hair, Principled Hair, EEVEE's Specular, Holdout and Ray Portal are drawn as the nearest lobe or as transparency and reported. A material's displacement bumps its normal, or with the Displacement Only or Displacement and Bump method moves the mesh's vertices as Cycles does before it renders. A node kiln does not evaluate as Cycles does, such as a Fresnel read at normal incidence or an Ambient Occlusion node that other objects would occlude, is reported under `dropped`; the Light Path node gives what it gives a Cycles bake, a camera ray of length one at depth zero, with a report, and Camera Data, Raycast and Script nodes are reported by name. A constant base colour above 1, as an RGB node, a Blackbody or a Light Falloff can give, is clamped to [0, 1] as glTF requires and Blender's exporter clamps it, and reported under `dropped`. The Occlusion input of a group node named `glTF Material Output`, or `glTF Settings` in older files, becomes the occlusion texture as Blender's exporter reads it, with a Mix with white before it as its strength: the image itself where its red is the occlusion, as in a packed occlusion, roughness and metalness image, which then serves both maps, else baked into the red of the metallic-roughness map. A material without a node tree takes its viewport display colour. A material that culls back faces is single-sided, with `kiln_raster_culling` set in its `extras`; `-renderer pathtrace` still shades its back faces, as Cycles does. A Principled BSDF whose alpha passes a Round node, or Greater Than or Less Than against a constant (with or without a following 1 - x), as Blender 4.2 and later clip alpha, is cut out with glTF's alpha mask at that cutoff, as Blender's glTF exporter finds it, with the alpha before the clip in its map.
- Image textures can also be UDIM tiles, image sequences or images Blender generates. A material that samples a UDIM image becomes one material per tile its faces lie in, named `<material>.<tile>` as Blender's exporter names them, each face's UVs moved into the unit square by the tile its centre lies in. A sequence shows the frame its Image Texture node's frame settings pick at the scene's current frame, reported when the frame changes over the scene's range, as glTF has no animated textures. Blank, UV grid and colour grid images are drawn at their size as Blender draws them, a colour grid without the letters in its squares, which is reported. Colours are converted from the image's colour space (sRGB, Non-Color, linear and gamma-encoded Rec.709, Rec.2020, Display P3, Adobe RGB, ACEScg, ACES2065-1 and CIE XYZ), and alpha is read straight, premultiplied, channel-packed or ignored as Cycles reads it; a log or view space such as AgX Log is read as sRGB and reported, a movie draws magenta as Cycles draws an image it cannot load and is reported, and so is a file whose working colour space is not Linear Rec.709.
- An armature modifier becomes a skin on the armature's bones in rest pose, one per armature that every mesh it deforms shares, the skinned mesh's node keeping the object's name and parent with no transform of its own as Blender's exporter writes it, each vertex weighed as the modifier sets: by its deforming vertex groups, by the bones' envelopes, or by its groups where it has any and by the envelopes elsewhere, a bone set to multiply scaling its group by its envelope; each vertex keeps its four strongest bones. An armature no mesh deforms keeps its bones as joints, with a skin of its own named after it as Blender's exporter writes it, so its clips still move them. Several Armature modifiers on one mesh become one skin over all their armatures' joints, which matches Blender where each vertex is weighed by one modifier; a vertex two modifiers weigh follows the first, and a second modifier naming the same armature is applied once, both reported. A deform modifier after the Armature modifier, which Blender runs on the posed mesh, is reported, the skin being the rest mesh it deforms as Blender's glTF exporter writes it; with `-pose current` the mesh is posed and then run through the modifiers after it as Blender shows it, written unskinned so clips do not move it, unless it has shape keys or modifiers that change over time. A B-Bone deforms through a joint per segment end, hung from the armature and posed and keyed along its curve as Blender bends it (its segments, handles, curve, ease, roll and scale in and out, rest and posed), with each vertex's weight shared between the segment ends either side as Blender's Straight vertex mapping shares it; a Curved mapping and a roll read from a sheared handle bone are reported. Preserve Volume, Multi Modifier and the modifier's own vertex group are reported, and shape keys become morph targets at their values, each the offset from the key it is relative to, scaled by its vertex group, as Blender's viewport plays it (Blender's exporter writes the offset from the basis and leaves the group out, which moves a relative or masked key away from what the artist sees), with the normal deltas of each key's own shape (its sharp edges and custom normals as the mesh's) as Blender's exporter writes them, absolute ones at the weights their keyed, driven or saved evaluation time gives them by each key's interpolation; an object parented to a bone follows its joint unskinned, as Blender's exporter writes it even with an Armature modifier, and one parented to the armature's deform without an Armature modifier stays unskinned under the armature, though Blender's viewport deforms it.
- Each action an object, armature or shape keys play, as the active action or from an NLA track, becomes a clip named after it, sampled at every whole frame of its range, a start or end between frames truncated toward zero, as the exporter's Actions mode samples it, with the bones it does not key in rest pose, and a translation, rotation or scale whose keys are all CONSTANT, that holds one value throughout, or that a bone's action does not key, written as a STEP channel as Blender writes it; an action that keys an armature and shape keys through two slots is one clip, while an ID that plays one action through two slots of its kind, actively and in an NLA track or in two tracks, makes a clip of the second named after the action and the slot (`Walk-Alt`), and a shape key clip plays over the shape keys' NLA tracks, as the exporter samples them. When the scene holds one armature and it has animation data, every other action of the file whose object slot keys bones, such as a move library kept by fake users, is a clip of the armature as well, each further slot of it that keys bones a clip named the same way, as the exporter's Export all Armature Actions option, on by default, makes it; the actions no object plays that this leaves out are reported, as the exporter leaves them out too. An object whose action keys its render visibility (`hide_render`) is scaled to zero in the clip at the frames it is hidden, which is reported: Blender's exporter writes no visibility, the object shrinks or grows over the frame it changes on, and its children shrink with it, where Blender still renders them. An armature in Rest Position, as the file saved it or as its data's action keys the switch, has every bone at rest in the clip at those frames, as the exporter samples it; a bone whose keys interpolate moves to and from rest over the frame before the switch, which is reported, while a STEP channel switches at the frame as Blender does.
- Actions on lights, cameras and materials become KHR_animation_pointer channels in the clip named after the action, sampled at the same frames: a light's power or strength and exposure as its intensity, its colour, a spot's size and blend as its cone angles, and a camera's focal length or field of view and sensor as its vertical field of view and its clip start and end. They are in the units kiln writes the still light and camera in, so where Blender's exporter keys a light's intensity in other units than its still light and a spot's blend as the inner cone angle, kiln's channels start from the still values; other keyed light and camera properties are reported. A material's node tree is evaluated at each frame with the socket values its action keys on its own nodes, such as a Principled BSDF's inputs or a Value node, and the colour ramp stops, curve points and Math, Mix and Map Range clamp switches it keys, and its base colour and alpha, metallic, roughness and emission, and its IOR, transmission, coat and roughness, sheen colour and roughness, specular level and tint (as Blender's exporter splits them into the specular factor and colour), anisotropy and its rotation (in radians, where Blender's exporter keys the rotation in turns), and thin film thickness and IOR on the glTF material extensions, are written to every glTF material kiln makes of it where they stand for the whole surface, a material whose alpha changes blending; a material without nodes animates its viewport colour, metallic and roughness. A change a baked map carries, or one to a value kiln writes no animatable glTF property for, such as subsurface, is reported.
- `-json` lists the clips the active actions make as `activeClips`, and `import` writes `<name>.cutscene.yaml` beside the scene, which loops each of them on the model from the start, or with `-look blend` plays the scene's frame range once, so `kiln frames -anim` plays what Blender plays; a scene file has no field for a model's starting clip.
- `-pose current` on `convert` and `import` poses bones, objects and shape keys as Blender shows the scene at the frame it was saved on, reported as `frame`: the active action over the strip each NLA track plays there, muted tracks left out, then the drivers. Strips and the active action blend as Blender blends them, by mode (replace, add, subtract, multiply or combine) and influence, with their blend in and out and animated influence and time. An armature in Rest Position at that frame keeps its bones, their constraints and what hangs from them at rest, as Blender does. The default, `rest`, takes objects and shape keys at frame 0 and leaves the bones in rest pose, as the exporter does. These are reported, and left out:
  - an active action that extrapolates by Hold Forward or Nothing;
  - Filter and Python F-curve modifiers;
  - actions and drivers on meshes, armatures and the world.
- `-evaluate render` on `convert` and `import` evaluates the file with the settings Blender renders with rather than the viewport's, the default, which Blender's exporter takes: each modifier on or off as it is in renders, the Subdivision Surface and Multiresolution modifiers at their render levels, Screw at its render steps, Ocean at its render resolution, curves, surfaces and texts at their render resolutions where set and metaballs at theirs, the Geometry Nodes Is Viewport node off, and the objects and collections disabled in renders, an empty instancing such a collection among them, drawing nothing while they still deform, cut or feed the objects that use them. Hair is drawn with all its strands at its render steps in either mode.
- F-curve modifiers other than Filter and Python, including Noise with its current and its legacy noise and Smooth (Gaussian), are evaluated as Blender evaluates them, a Cycles or Smooth modifier only at the top of its curve's stack, where Blender applies it. A muted curve or driver has no effect. Drivers of transforms, pose bones and shape key values, of a light's power, exposure, colour and spot cone, a camera's focal length, sensor and clip range, a material's own node sockets and a nodeless material's viewport colour, metallic and roughness are evaluated with every variable type and the simple expressions Blender runs without Python; a Python expression beyond them is reported and its property keeps its value. Clips leave out what drivers set, but for the influence of the constraints they bake, which is reported.
- Object and bone constraints are evaluated in stack order after the animation and drivers, each at its animated or driven influence, in the posed scene and at every frame of each clip that moves their owner or an object they read, by its own action, its parents or other constraints: Copy Location, Rotation, Scale and Transforms, the Limit constraints, Limit Distance, Maintain Volume, Transformation, Child Of, Floor, Pivot, Damped Track, Locked Track, Track To, Stretch To, Action, Armature (bone envelopes included; Preserve Volume blends as dual quaternions), Shrinkwrap, Geometry Attribute, Follow Path along the curve's animated path time, Clamp To, Spline IK, these three along the curve as its hooks and the other modifiers that move its control points deform it, Transform Cache (an Alembic archive beside the .blend), and Follow Track, Camera Solver and Object Solver from the movie clip's tracks and solved motion, in every owner and target space. IK follows Blender's standard solver through its chain count, Use Tail, pole target, rotation, weights, iterations, influence and the bones' stretch, stiffness, locked axes and IK limits; an IK step that reaches several limits at once, a bone locked on all three axes that stretches, the iTaSC solver, chains that branch apart after sharing bones from the same root, bones posed with uneven scales, Shrinkwrap's distance along a smooth surface, its projection above the surface, a Spline IK chain longer than its curve, Preserve Volume under a scaled armature object and Follow Track's undistorted position are approximated; each is reported. Transform Cache, the tracking constraints and Follow Path along an animated path move their owner over time by themselves, which is baked only into the clips of an owner an action animates and reported otherwise. A connected bone's head stays on its parent's tail.
- Cameras keep their field of view fitted to the render size, and sun, point and spot lights their colour and their power in glTF's units, scaled by the emission of the light's node tree, which Blender's exporter leaves out; an IES profile or a Light Falloff node is reported, and area lights are left out, as glTF has none.
- The scene's world, its Background, Environment Texture and Sky Texture nodes and what feeds them, is baked as Cycles renders it into `scene.glb.world.hdr`, an equirectangular Radiance HDR image in the layout a scene file's `hdr` sky reads, which `convert` and `import` write beside the `.glb`; Environment Textures read Radiance HDR and OpenEXR images as well.
- `import` stages a `.blend` file with a world, camera, light, light probe or speaker as Cycles renders it, its default `-look blend`, where the file places it and at its unit scale, without centring it or adding kiln's floor, camera or lights: the world is the scene's `hdr` sky, a uniform world volume exponential fog of its density, or the mist pass, when the view layer renders it, linear fog; the view transform (AgX, Standard, Khronos PBR Neutral, and Filmic drawn as AgX), exposure and gamma become tonemapping, exposure and the gamma adjustment; cameras keep their lens, sensor fit, shift, clipping and depth of field, the focus object read as its distance; lights keep their temperature, exposure, spot blend, sun angle, area shape and shadow toggle, with their radius and area spread, and with light and shadow linking as `lightMask` and `shadowMask` over render layers that the model object's `nodeMasks` put its nodes on; sphere light probes become reflection probes, an ellipsoid influence a sphere, with their clipping distances, and volume probes probe grids; and speakers become sound emitters with their volume, distances, distance model, attenuation and cone, held at their maximum distance's volume beyond it, each sound, packed or beside the file, written beside the scene with a `.sound.yaml` resource carrying its pitch. Objects that are holdouts, their own or their collection's in the view layer, shadow catchers or hidden from camera, diffuse, glossy, transmission or shadow rays draw the model as an object per root node, which takes those settings as `holdout`, `shadowCatcher`, `rayVisibility` and `castShadow: off`, unless the scene is animated without rigid bodies, as a split model plays no cutscene. The scene's `render` settings keep the render size, pixel aspect, frame rate and frame range, which `-json` also reports with the unit scale under `blend.render`, and `-json` reports what has no place in a scene file, such as a look, plane probes, panoramic cameras, aperture blades, area light shadows, motion blur, Freestyle, the compositor, video sequencer strips, Indirect Only collections and lights' ray visibility, under `dropped`.
- An empty instancing a collection carries copies of the collection's objects, and a mesh instancing its children on its vertices or faces carries a copy of each on every vertex or face, turned to the vertex normals or scaled by the faces as Blender places them; copies are unskinned and still, and an instancing mesh Blender hides in renders keeps its node without drawing. An object parented to one vertex or three, or relatively to a bone, sits where Blender places it.
- Mirror, array, weld (all mode), edge split, displace and triangulate modifiers, the simple deform, cast, smooth, corrective smooth (from the original or bound rest positions), Laplacian smooth, curve (along the target curve as its own hooks and other modifiers that move its control points deform it), shrinkwrap, hook, lattice (after the lattice object's own hooks, armature by vertex groups and other deform modifiers) and warp deform modifiers, mesh deform (a dynamic bind following the modifiers before it), surface deform and Laplacian deform from their bind data (unbound, they leave the mesh as Blender does), hooks and warps aimed at bones and their custom falloff curves, the normal edit, weighted normal, vertex weight edit, mix and proximity, mask, data transfer, UV project and UV warp modifiers, the wave, build, mesh cache (PC2 and MDD files beside the `.blend`), mesh sequence cache (Alembic) and ocean modifiers at frame 0, as the exporter evaluates them, or with `-pose current` at the frame the file was saved on, the screw and wireframe modifiers, a Dynamic Paint canvas's vertex surfaces baked to disk at the scene's frame, painting colours and wetness into the byte colour attributes per corner and weights into the vertex group its outputs name and displacing vertices by their depth or wave height, a brush or image sequence surface leaving the mesh as it is, the solidify modifier in Simple mode with its Angle Clamp and in Complex mode with its Fixed, Even and Constraints thickness, the decimate modifier in its Collapse, Un-Subdivide and Planar modes, the collision and surface modifiers, which leave the mesh as it is, the bevel modifier on edges with any width type and the Superellipse or a custom profile and Sharp, Patch and Arc miters, by angle, by bevel weight, by vertex group or all of them, with Mark Seam, Mark Sharp and Harden Normals, or on vertices in one segment or a power of two with any width type, by bevel weight, by vertex group or all of them, Clamp Overlap narrowing every width by one factor as Blender's does, at convex and concave corners of up to eight bevelled edges, each filled with Blender's patch in any number of segments, across faces split by edges that are not bevelled, along which bevels of different widths slide as Loop Slide has them, the subdivision surface modifier at its viewport levels, the multiresolution modifier at its viewport level with the displacement sculpted into the file, the boolean modifier with every solver cut as Exact, the vertex and corner values each solver gives, and its object or collection operands taken with their own modifiers, the remesh modifier in Voxel, Blocks, Smooth and Sharp modes with Sharpness and Remove Disconnected, the skin modifier from each part's root vertex, the particle instance modifier, copying the mesh onto the particles a baked emitter shows at that frame, and the Smooth by Angle node group that Shade Auto Smooth adds, on in the viewport, are evaluated in stack order as Blender evaluates them, carrying UVs, colours, weights and shape keys along (on a curve or surface object, its hooks, and the deform modifiers before the last hook or set to Apply on Spline that come before its first other modifier, move its control points before it is tessellated, its automatic and vector handles placed again from them, as its bevel and taper objects' and the curve a text follows do theirs), before the armature modifier skins the result as the exporter does when it applies modifiers; displacements, waves, warps and vertex weight masks may sample procedural textures and image textures of images in any format materials read, 8-bit, 16-bit or float (OpenEXR, with its alpha and negative values, and Radiance HDR, beyond 0 and 1 unclamped) in any colour space materials convert, packed, generated or beside the `.blend`, the frame of an image sequence that the texture's image settings show at the scene's frame, and tiled (UDIM) images by the tile the coordinates fall in, a file that is not there sampling as zero, as in Blender, and reported, while a random falloff, a randomized build and the ocean's waves, and so its foam, draw their own numbers rather than Blender's and a screw's Calc Order may wind faces the other way round, a solidify's Angle Clamp on strongly warped quads and its Complex Constraints thickness where a vertex's faces meet at a shallow angle may place vertices up to a few hundredths of a unit from Blender's, a triangulate modifier's Beauty n-gons whose diagonal flips chain may list their triangles in another order than Blender's, a decimate's collapses match Blender's on triangles whose errors never tie, while on quads and between equal errors they keep Blender's triangle count but may pick their own edges, places and quads, a Planar decimate may break ties between equal angles its own way, and an Un-Subdivide of a mesh that was not subdivided into quads may take the other half of its vertices from Blender's, or none where it has no quads, a skin joins the rings nearest a vertex on three or more edges by their convex hull, after merging corners of different rings that come within the rings' mean radius of each other, as at most branches of four or more edges, its triangles paired into quads under the symmetry axes and relaxed by branch smoothing, which places Blender's vertices but may cut a flat quad of the hull along its other diagonal, moving the corners branch smoothing moves, may merge a pair of corners Blender keeps apart at the merging distance next to a smaller branch vertex, and has fewer vertices than Blender's where rings overlap, for edges less than about 35 degrees apart, a voxel remesh may place a vertex up to a fifth of a voxel from Blender's, near sharp edges of a mesh not lined up with the grid up to half a voxel, a voxel remesh with Adaptivity merges its faces as Blender does but leaves at the mean of their voxels the vertices of the few triangles Blender relaxes for facing the wrong way, up to a voxel from Blender's, and where kiln's distances differ from Blender's a block of voxels near the Adaptivity bound may merge in one and not the other, a Sharp remesh of a mesh with a vertex on a line of the octree's grid, such as the poles of a sphere centred on it, may move the vertices around it up to four tenths of a cell, and a remesh of a mesh that is open or intersects itself fills it differently, subdivision and multiresolution levels above the modifier's Quality take the exact limit surface where Blender's patches approximate it (off by under 1% of a face's size at the default Quality 3, more at lower ones), a boolean orders vertices and faces its own way and may split a face around a hole along other edges than Blender's, a bound Laplacian deform may turn the detail differently at a vertex whose edges tie for lying nearest its tangent plane, such as a corner on a single triangle, where Blender's choice follows its rounding, simple subdivision on the limit surface stays flat inside triangles and n-gons, where Blender's bulges by about 1%, and where a bevelled edge ends or a corner of three or more lies on a UV seam or the border of an open mesh, the faces that close it may take another face's material, UVs and attributes than Blender's, the values at faces so thin that they hang on rounding may be another's, and the UVs, colours and point values inside the patches of a vertex bevel or a miter in more than one segment may differ from Blender's by about a hundredth, a bevel whose values may differ so being reported with what may differ; a setting kiln does not evaluate, such as a Planar decimate's All Boundaries where it would dissolve a face away, a Dynamic Paint vertex surface not baked to disk, a solidify's Complex mode on edges of more than two faces, faces wound against their neighbours, vertices shared by separate fans of faces or edges shorter than its Merge Threshold, and its Round and Flat boundaries, Convex bevel weight and Angle Clamp there, a shrinkwrap's target normal projection of a vertex that no target normal passes through or that lies nearer the target's open edges than the point one does, a Laplacian deform of a mesh with a part holding no anchor, a texture of another image format or a 16-bit or float one in a log or view colour space, a UV projection through a panoramic camera, a USD cache, ocean spray, a boolean of a mesh that is not closed or intersects itself, a custom profile at a corner of three or more bevelled edges in more than one segment, a miter patch of a number of segments other than a power of two or of the square profile, an outer Arc miter of two segments whose arms differ, miters among edges of different widths that would slide a vertex to different places, Harden Normals where two bevels meet among smooth faces, a corner patch of the square profile in an even number of segments except at a corner of three edges of equal widths, bevelled edges of different widths within 2 degrees of a line, a point between two bevelled edges that falls at the very edge of a face, faces back to back about a vertex as at the rim of a sheet with edges that are not bevelled between them, a bevel of two or more segments that ends beside a face that turns back at the vertex on an edge not square to it or beside an edge that runs along it within 2 degrees, a corner patch of a bevelled edge that meets two in line in nearly the same plane, of two edges almost but not quite in line or of a bevelled edge whose faces are folded back onto each other, Percent or Absolute widths that differ at the two ends of an edge that meets another bevelled edge, a bevelled edge in line with one that is not bevelled between two bevels, a bevel without Loop Slide whose widths disagree, a skinned part without a root vertex, particle instances on unborn or dead particles, along paths, on hair or child particles or picked at random by Amount, or an explode after a particle system, which moves each face with the particle emitted from it from that particle's state at birth, neither of which the file keeps, leaves that modifier out with a report. An object that a Boolean, an Array, a shrinkwrap, a mesh or surface deform, a data transfer, a vertex weight proximity or Geometry Nodes read is read as Blender shows it at the frame, its shape keys mixed and its Armature modifiers applied, except that a modifier after the Armature modifier that becomes a mesh's skin, other than a mesh deform, reads it with that armature in rest pose, since the skin then moves what it adds, an object parented to one of the armature's bones with that bone, while an object a constraint holds to a bone and one a bone carries and the armature deforms too, are reported as approximate; the vertices such a Boolean makes at its cut are skinned by the surface they lie on, as Blender shows them where the armature moves all it cuts alike, and are reported as approximate elsewhere, since Blender cuts the posed mesh; one that preserves volume or is a multi-modifier deforms it linearly there and is reported.
- Geometry Nodes modifiers are evaluated by kiln's own node evaluator, written from Blender's manual and its observed output: node groups nested to any depth with their interface defaults, panels and implicit position, normal, index and ID inputs, the modifier's inputs as values or attributes, fields evaluated on each mesh domain with Blender's domain interpolation and implicit conversions, the Position, Normal, Index, ID and Named Attribute inputs, every function node (math on integers, booleans, rotations and matrices, Compare, Random Value, Hash Value and the constant inputs) and the shader nodes geometry nodes share with materials (Math, Vector Math, Mix, Map Range, Clamp, the colour ramp and curves and the procedural textures), closures, bundles and the Enable Output node, and the geometry basics: the Switch, Index Switch and Menu Switch nodes, the Scene Time, Is Viewport, Edge and Face smoothness, Material Index and Radius inputs, Store, Capture, Remove and Rename Attribute, Transfer Attributes (which lists the names it transfers in an order of its own), Domain Size, Set Position, Set ID, Set Material Index, Set Point Radius, Set Shade Smooth, Set Geometry Name (the attribute and setter nodes reaching into the geometry instances place unless they change the instances themselves, as Set Position, Set ID and Store Named Attribute on the instance domain do), Join Geometry, Separate Components, Transform Geometry and Points, the mesh primitives (Mesh Line, Grid, Circle, Cube, Cylinder, Cone, UV Sphere and Ico Sphere, with their UV maps and cap and side selections) and Bounding Box, Delete and Separate Geometry on meshes, point clouds, instances and curves, and Set Material, Replace Material, Material Selection and the Material input, whose materials the mesh then draws with, and instancing: Instance on Points, Realize Instances, Translate, Rotate and Scale Instances, Set Instance Transform, Instances to Points, Geometry to Instance, the instance transform, rotation, scale, bounds and reference inputs, and Object Info, Collection Info, Self Object and the Object and Collection inputs, which read other objects after their own modifiers: a mesh, surface or metaball object as it draws, a curve or text object as Blender reads it, its splines as curves unless it has a 2D fill, an extrusion or a bevel, which make a mesh of it, a Curves object as its curves and a point cloud as its points, while a volume object is reported and left out, repeat zones, nested and around node groups, For Each Geometry Element zones over each domain of meshes, point clouds, curves and instances, and the mesh topology nodes: Corners of Vertex, Face and Edge, Edges of Vertex and Corner, Face of Corner, Vertex of Corner, Offset Corner in Face, Edge Angle, Edge Neighbors, Edge Vertices, Face Area, Is Face Planar, Face Neighbors, Vertex Neighbors and Mesh Island, the field statistics Accumulate Field, Evaluate at Index, Evaluate on Domain, Field Average, Field Variance, Field Min & Max, Attribute Statistic and Sample Index, and Blur Attribute, Face Group Boundaries, Edges to Face Groups, Shortest Edge Paths, Edge Paths to Selection and Index of Nearest, which picks the lowest index among equally near points, the mesh operations Flip Faces, Split Edges, Scale Elements, Triangulate (whose Beauty n-gon triangles can come in another order than Blender's where flips of their diagonals chain), Extrude Mesh in each mode, Dual Mesh, Convex Hull (its vertices and faces in another order than Blender's, and points within float rounding of a hull face or edge kept or left out by kiln's own arithmetic), Mesh Boolean (cut as the boolean modifier cuts, with the values and material slots each solver gives and its Intersecting Edges, on closed meshes that do not intersect themselves), Mesh Bevel (on edges, as the bevel modifier bevels them, with each edge's four offsets and its four selection outputs and the attributes the modifier carries, each new point copying the point it is made from, but not its miters or custom profile), Subdivide Mesh and Subdivision Surface with its creases, limit surface and UV and boundary smoothing (a 2D vector smoothed with UV Smooth All can differ from Blender's on an n-gon at a non-manifold vertex, and a byte colour inside an n-gon by one step below the first level), Mesh to Points, Distribute Points on Faces in Random and Poisson Disk mode, point for point as Blender scatters them, with their ids, normals, rotations and the attributes Blender carries to them (a normal within about 3e-4 radians of straight up or down, but not exactly so, can give a rotation a half turn about the normal from Blender's), Points to Vertices, Duplicate Elements, Split to Instances, Sort Elements, Set Mesh Normal (sharpness, free and tangent space normals, the last kept in each corner's fan as Blender keeps them, within four steps of its 16-bit numbers, with the edges that split fans marked sharp), UV Tangent (MikkTSpace in the Exact method; on flat-shaded faces far from flat, and in the Fast method on quads far from flat or for a UV field that varies only by vertex, Blender gives other tangents), Pack UV Islands (each island's bounding box, with Blender's margin, placed largest first, so islands land where Blender puts them only where its layout has no ties, and Rotate turning an island only by 90 degrees), UV Unwrap in the Angle Based and Conformal methods (islands cut along Seam and the selection's edges and laid out by kiln's own ABF++ and LSCM solvers, so their shapes come within a few degrees of Blender's, packed as Pack UV Islands packs them, a closed island without seams left at zero as Blender leaves it, and Minimum Stretch reported), Cluster by Connected and Cluster by Distance, Merge by Distance on meshes in each mode and Merge Points (points exactly the distance apart merged or not by arithmetic of Blender's own, and Merge by Distance on point clouds reported, since Blender groups their points in a spatial order of its own), the samplers Geometry Proximity, Sample Nearest, Sample Nearest Surface, Raycast and Sample UV Surface, which pick the lowest index among equally near elements and treat a UV inside two triangles as covered by neither, the curve primitives (Curve Line, Circle, Arc, Bezier Segment, Quadrilateral, Quadratic Bezier, Spiral and Star, with their other outputs), Curve to Mesh with or without a profile curve, with Scale and Fill Caps, also in instances, keeping only meshes and instances and replacing a mesh only where there are curves, Curve to Points in each mode with its tangents, normals and rotations, Sample Curve, Reverse, Resample, Subdivide, Trim and Fillet Curve, Points to Curves, Mesh to Curve and Edge Paths to Curves, Curve of Point, Points of Curve and Offset Point in Curve, the Normal input on curves with Blender's minimum twist, Z up and free normals and the tilt, Set Curve Normal, Set Spline Type between every pair of curve types, Set Handle Type and Set Handle Positions with Blender's automatic, vector and aligned handles, the Spline Parameter, Spline Length, Curve Length, Tangent, Endpoint and Handle Type Selection, Spline Resolution, Spline Cyclic, Curve Tilt and Handle Positions inputs, and Set Curve Radius, Set Curve Tilt, Set Spline Cyclic, Set Spline Resolution, Set NURBS Order and Set NURBS Weight, Grease Pencil, read through Object Info from a Grease Pencil object's visible layers at the scene's frame, with Curves to Grease Pencil, Grease Pencil to Curves, Merge Layers, Named Layer Selection and Set Grease Pencil Color, Depth and Softness, Interpolate Curves, growing a curve from each point along the nearest guide curves of its group, turned by the up vectors, Deform Curves on Surface, moving each curve of a Curves object rigidly with the triangle of its surface UV from the surface's rest position to its shape keys and armature pose at the scene's frame (its armature by vertex groups only, after its other modifiers), and leaving the curves of a surface without Add Rest Position or of a mesh object's modifier, Fill Curve, filling the curves of each group by either fill rule with Blender's triangles in an order of kiln's own, or with N-gons, an area with holes split into faces as Blender splits it, String to Curves, laying text out as a text object does in a font the file packs or links, chosen by the Font input or a socket's font, or without one in Go Regular in place of Blender's built-in font, with a warning that its glyphs and widths differ, with each character an instance and its line, word and pivot point, the text a truncating box leaves out and the text Scale To Fit shrinks into its box, and the string nodes: String, Special Characters, Value to String, String to Value, Format String, String Length, Slice, Reverse, Find, Match, Replace and Trim String, Set String Case, Split String, Join Strings and Tag Filter, and lists: Field to List, Closure to List, List Length, Get List Item, Filter List and Sort List, lists of geometry among them, and function nodes run item by item on lists, and the volume nodes Volume Cube, Get and Store Named Grid, Grid Info, Grid to Points, Sample Grid, Sample Grid Index, Set Grid Background, Set Grid Transform, Field to Grid with the Voxel Index input, Cube Grid Topology, Grid Gradient, Divergence, Curl and Laplacian, Voxelize Grid, Clip Grid, Prune Grid, Dilate and Erode Grid, Grid Mean and Grid Median, Grid to Mesh and Volume to Mesh (without Adaptivity, their vertices placed within a fraction of a voxel of Blender's), Mesh to Volume and Mesh to Density Grid, Mesh to SDF Grid (with Blender's active voxels and distances, but for rare voxels where a wide band or solids that cut through each other put it on another triangle), Points to SDF Grid, Points to Volume and SDF Grid Boolean (of grids that share a transform and background), SDF Grid Offset, Mean, Median, Laplacian, Mean Curvature and Fillet (of SDF grids only, as in Blender, with the narrow band rebuilt after each pass), Distribute Points in Grid and in Volume, Grid Advect (of grids whose voxels are cubes along their axes), grids wired into function nodes such as Math, Map Range, Vector Math and Compare (grid math, over the union of the grids' active voxels when they share a transform), on sparse grids laid out as Blender's are, Import VDB (of the float, integer, boolean and float vector grids of an OpenVDB file beside the `.blend`, through NSGo Game's reader, an active tile read as its voxels), and simulation zones and Bake nodes, which read their bakes, packed in the `.blend` or on disk beside it, and otherwise step a simulation from the scene's start frame one frame at a time, each step with the inputs, objects and mesh of its own frame, and the Import PLY, Import OBJ, Import STL, Import CSV and Import Text nodes, which read files beside the `.blend` (normals a PLY file gives are not kept), and the Image, Image Info and Image Texture nodes, which sample images packed in the `.blend` or beside it in any format materials read, OpenEXR and Radiance HDR images with their float values, image sequences among them and tiled (UDIM) images by their first tile, as Blender samples them, a file that is not there sampling as zero, as in Blender, and reported, with every interpolation and extension, Get Geometry Component, Get Attribute Names and Get and Set Geometry Bundle, whose bundles Join Geometry joins and realized instances keep, the scene nodes Active Camera, Camera Info (from the camera's saved settings, fitted to the render size), Collection Children and Bone Info (from the pose its actions and drivers give, on armatures without bone constraints), and the tool, viewport and gizmo nodes, which give what a modifier gives them (zero values and empty geometry), at the scene's frame, an XPBD Solver only through its simulation's bake, and Sample Sound Frequencies not at all, with a report; the group's outputs are stored as attributes on the domains their sockets name, in the instanced geometry too. The instances a modifier leaves become child nodes of its object named `<object>.instance.<n>`, drawing the instanced mesh or object, unskinned, with a mesh whose transform shears drawn sheared in place, its points a point cloud as a point cloud object draws, and its curves are left out with a report, as Blender's glTF exporter leaves them out, as is the Grease Pencil it makes, which kiln draws only from a Grease Pencil object's own data. A group with a node kiln does not evaluate leaves its modifier out with a report naming the node, and a group without a geometry output, which Blender evaluates to an empty mesh, is reported and the mesh kept.
- Curve and NURBS surface objects become the meshes Blender evaluates for them, their shape keys at their saved values (animated ones reported) and, with the CDT fill solver, their 2D fills by the curve's fill rule, outlines that cross split into areas as Blender splits them, and so do text objects, laid out from their fonts, packed in the file or found by their `//` paths, with their sizes, spacings, alignments, text box, styles, materials and the curve they follow; Blender's built-in font is replaced by Go Regular, reported, as is a text box's scale to fit, which is left out.
- Edge creases, bevel weights and sharp marks go to the edge marks sidecar `scene.glb.edgemarks.json` that `kiln subdiv`, `kiln bevel` and `kiln edgesplit` read, and UV seams to `scene.glb.seams.json`, an edges file for `kiln uv -seams edges:<file>`; `convert` and `import` write both beside the `.glb`, and the three commands read a `.blend` input's own marks. Vertex creases and bevel weights, which the sidecar has no place for, are reported.
- Attributes whose names start with an underscore become glTF vertex attributes named in upper case, as Blender's exporter writes them with its Attributes option on: face and point values on each corner, booleans and integers as floats, byte colours as normalized shorts and 4x4 matrices as MAT4. Face sets become `_FACE_SETS`, a bitmask with bit n-1 for face set n that `kiln mask -attr _FACE_SETS -bit` selects by, and the sculpt mask `_SCULPT_MASK`. Edge, string and 2D integer attributes are reported.
- glTF holds no infinite or not-a-number value, which Geometry Nodes make easily: a point or a curve with one in its position is left out, and one in an attribute, a UV map or a colour is written as 0, as Blender's exporter writes it in a mesh's own attribute. Each is reported with its object and count. A mesh whose positions or normals overflow over the frames, as an unbaked simulation that diverges makes them, holds the last frame before that, reported with the first frame that does; one without an earlier frame gets 0 for the coordinates glTF cannot hold.
- Metaballs become the surface Blender polygonizes at their viewport resolution, each family of objects named alike but for a numeric suffix (`Blob`, `Blob.001`) as one mesh on the object whose name sorts first.
- Point cloud objects, which Blender's exporter writes as empty nodes, become glTF POINTS primitives with each point's radius as `_RADIUS`, the colour attribute the material reads (else the first) as `COLOR_0`, and every other attribute but strings named in upper case with a leading underscore, reported under `points`. NSGo Game draws each point flat, at its radius; `-point-cloud spheres` on `convert` and `import` makes each point a sphere of its radius instead, as Cycles renders it, 80 triangles, drawn with the object's material and carrying the same attributes. Point cloud modifiers are left out.
- Grease Pencil objects, which Blender's exporter leaves out, become a node per key of each visible layer, placed by the layer's transform, below the node of the object or the joint of the bone the layer is parented to so it follows their animation, and shown at the scene's first frame, or the saved one with `-pose current`, the other keys scaled to nothing; when a layer changes drawing within the frame range, the active clip `<object> drawings` swaps the keys' nodes at their frames as the timeline does. Strokes become 8-sided tubes of each point's radius and fills flat polygons, coloured per vertex with the material's stroke or fill colour mixed with the point's vertex colour or the stroke's fill colour and faded by the point, fill and layer opacities. Before that the layer's tint is mixed into the vertex and fill colours and its radius offset added to the radii, and then the object's Thickness, Opacity, Tint, Hue/Saturation, Offset, Mirror, Array, Subdivide, Simplify, Smooth, Length, Multiple Strokes, Envelope, Dot Dash, Build, Lattice, Hook, Armature, Shrinkwrap, Outline and Noise modifiers change the strokes as Blender's do, Noise with Blender's own noise in position, thickness, strength and UV rotation, drawn as it is at the frame imported when its Step mode changes it with the frame, which is reported, Outline drawing the outline the scene camera's orientation sees, limited to the layers, layer groups, passes and materials they name, and the deforming ones weighted by the vertex group they name; other Grease Pencil modifiers are left out and reported, and so are random offsets and lengths, Smooth's Keep Shape, bone envelopes, the other modifiers' vertex groups and custom curves. Vertex Weight Proximity and Vertex Weight Angle set the weights the modifiers after them read, Angle's Z axis left out and reported; texture Mapping changes only texture coordinates, which kiln does not draw, and Shrinkwrap's smoothing after wrapping is left out and reported. Length grows strokes straight on rather than along their curvature and leaves cyclic strokes as they are, and Envelope's Deform mode approximates Blender's envelope for strokes out of a plane, all reported. Build draws the strokes as they are at the frame imported and is not animated, which is reported, and Time Offset modifiers, Chain mode included, change the key each layer shows, in the pose and in the clip; Build's Additive mode builds only the strokes the key before lacks and its drawing speed timing grows strokes as their recorded times say; drawing speed timing for shrinking, vanishing or concurrent builds and a second Time Offset on a layer are left out and reported. Line Art draws on its target layer, keyed or not, the contours, creases, material borders, marked and loose edges, light contours and intersections of its source collection, object or scene as its camera sees them, hidden as far as its occlusion levels allow by every mesh of the scene, each face by its material's occlusion effectiveness (a face of effectiveness 0 still hides the lines where faces cross, casts no shadow and leaves the contours to its neighbours), and filtered by its material and intersection masks, though Blender may split the lines into strokes differently; it reads the meshes before their own modifiers, and that, shadows and the depth Blender gives the points nearest an orthographic camera are reported. Legacy Grease Pencil objects, saved by Blender 4.2 and earlier, are read as Blender 5.2 converts them: each frame a key, each point's radius its pressure times the stroke's thickness over 2000, a material's hidden stroke or fill colour made transparent, a layer's tint applied as a Tint modifier and the thickness scale as a Thickness modifier after the object's other modifiers, and a layer's thickness change left out as the conversion leaves it out, with a report; their legacy modifiers are left out and reported. The tubes, which Blender draws as flat ribbons facing the view, are reported, and so are animated layer properties such as opacity, layer masks and blend modes, holdout materials, whose strokes and fills are left out, and visual effects, each by name, textured and gradient styles and dot and square strokes.
- Curves objects (hair curves), which Blender's exporter also writes as empty nodes, become one glTF LINES primitive each, through the points Blender evaluates their curves to at each curve's resolution, Bézier and NURBS ones among them, a cyclic curve closed, with the radius as `_RADIUS`, point attributes interpolated as Blender interpolates them, curve attributes given to each point of their curve, and the colour attribute the material reads (else the first) as `COLOR_0`, reported under `curves`. Their Geometry Nodes modifiers are evaluated first, as a mesh object's are, starting from the curves and their attributes; the curves they leave are drawn so, and a mesh or points they make are drawn by child nodes named `<object>.mesh` and `<object>.points`, and instances as a mesh object's are. NURBS curves of custom knots and the curves' materials are left out with a report.
- Hair particle systems, which Blender's exporter leaves out, become a node `<object>.<system>` below their emitter with one glTF LINES primitive through the points Blender draws each hair through at the system's render steps, on its cardinal or B-spline interpolation, reported under `curves`. Edited hair rendered as an object or a collection becomes copies of it in a node `<object>.<system>` at the scene's root, as emitter particles do, each at its hair's root, its Y axis along the hair, scaled by the particle size times the hair's length. Only hair edited in Particle Edit mode is stored in the file: unedited hair, which Blender grows anew from its random distribution, and hair on a mesh that modifiers before its particle system change are left out with a report, child hairs and hair dynamics are reported with the parent hairs drawn at rest, and the hair's material is left out.
- Emitter particle systems become a node `<object>.<system>` below their emitter holding the particles alive at each frame their point cache holds, at the places and rotations it holds there, which the clip `simulation` plays: halos as a child `<object>.<system> <frame>` per cached frame shown in turn, and copies keyed to each frame's place, scaled to nothing while their particle is unborn or dead; the scene as posed shows the posed frame. Particles rendering halos are drawn as glTF points or, with `-point-cloud spheres`, spheres, each particle's size as `_RADIUS`, reported under `points`. Particles rendering an object or a collection become copies of it in a node `<object>.<system>` at the scene's root, as Blender places them in the world, turned by the particle's rotation and scaled by its size, and by the object's world rotation, scale and location where the system's Object Rotation, Object Scale and Global Coordinates take them; a collection gives its objects to the particles in turn, by their counts when it uses them, or whole around its instance offset. No particle has been emitted at the default rest pose's frame 0, so the scene shows none until the clip plays, and `-pose current` shows the frame the file was saved on. A hidden frame's glTF points still draw at one point at the emitter's origin, since points cannot be scaled away. Particles rendered as lines or paths, caches that cannot be read, the unborn and dead particles Blender can show, random lifetimes and sizes and random picks from a collection, which the file does not keep, are reported. An emitter whose Show Emitter is off draws no mesh of its own, as Blender renders it.
- Volume objects, which Blender's exporter leaves out, become fog volumes of the scene file, each filled with its density grid: the one in the OpenVDB file it reads beside the `.blend`, packed in it, or of a numbered sequence at the scene's frame in each of Blender's sequence modes, or the one its Mesh to Volume modifier makes, moved by its Volume Displace modifiers as Blender moves it. Its first material's Volume output gives the fog volume's density, colour, emission and anisotropy, a Principled Volume's density scaling the grid as Cycles reads it; a volume without a material takes Cycles' default volume. A fog volume fades every colour at one rate, so a volume that takes out some colours faster than others fades them all at their mean, and one whose shader varies through it takes the default, each with a report. A mesh object's Volume to Mesh modifier meshes the named grid of its source volume, by voxel amount or size, at the modifier's threshold, voxel resolution and adaptivity, as Blender does.
- Baked Cloth and Soft Body simulations are read from their point caches, held in the file or as the `.bphys` files Blender writes into `blendcache_<file name>` beside it: the mesh is where Blender shows it at the posed frame, and each cached frame becomes a morph target that the clip `simulation` keys at the frame's time, listed under `activeClips`. Frames a cache skips are blended linearly, as are frames it holds that cannot be read, such as a file cut short, which are listed with their numbers, an animated object's cache is taken into its space at the posed frame, and an unbaked simulation is left out, each reported under `dropped`.
- A baked liquid domain's mesh cache, `.bobj.gz` or OBJ files in its cache directory, becomes a child of the domain's node for each cached frame, named `<domain> <frame>`, and one for the domain's own mesh, `<domain> domain`, which Blender shows at frames the cache does not hold; a frame whose file cannot be read is left out and listed with its number; the clip `simulation` shows one at a time and the others are scaled to nothing. Gas domains, whose smoke is a volume cache glTF has no place for, adaptive domains and liquid domains without a mesh cache keep their mesh and are reported.
- A mesh whose modifier stack changes over time, through a Wave, Mesh Cache or Mesh Sequence Cache modifier, Geometry Nodes that read the Scene Time or hold a simulation zone or Bake node, a number, boolean or enum property of a modifier, such as a Wave's height, a Hook's strength or a Displace's direction, that its action keys or a driver sets and kiln's evaluation of the modifier reads, a modifier its action or a driver turns on and off, an input of a Geometry Nodes modifier its action keys or a driver sets, the mesh's own vertex positions, UV maps, colour attributes or other generic attributes, such as its edge creases, that its mesh's action keys (as AnimAll keys them), or a modifier that reads an object, such as a Hook, Lattice, Curve or Warp, when that object, its parent or the mesh itself moves by its actions, drivers or constraints, one that reads another object's mesh, such as a Boolean, Array or Shrinkwrap, when that mesh's own data is keyed or driven, or Geometry Nodes that read objects, through the modifier's inputs, Object, Collection or Bone Info nodes or node groups, when what they use of them changes: where an object is, relative to the mesh in the Relative space, or the geometry its own keyed data, shape keys, modifiers and armature make (one read in the Original space for its geometry alone may move without a change), becomes a morph target per frame of the scene's range, its modifiers evaluated with the scene as Blender poses it at that frame, drivers, parents, constraints and the bones a Hook or Warp follows included, which the clip `simulation` keys at the frame's time, the base mesh taking its modifier properties, its own keyed data and everything its modifiers read, bones posed, at the posed frame, as Blender's exporter does, rather than as the file saves them; the targets also offset the UV sets and `COLOR_0` where the stack changes them, vertices split on their values at every frame; a stack that comes out the same at every frame adds nothing, one that moves a mesh without faces, whose loose edges and vertices kiln leaves out as Blender's exporter does by default, is reported under `dropped`, and an animated or driven modifier property the bake does not follow, such as one kiln's evaluation does not read, is reported under `dropped` by its path, as are the mesh's other keyed or driven properties, a curve's data animation but its path time and a driver on an armature's Pose Position. A stack that changes the vertex count, how the vertices are connected, in whatever order it lists them, or a face of more than four corners so far that the posed frame's triangles would fold over in it, as a Build modifier and often a Boolean with a moving operand do, instead hangs a child per frame below the object's node, named `<object> <frame>`, and one for the posed frame, `<object> posed`, which the clip `simulation` shows one at a time as it does a liquid's frames; those of a mesh with shape keys or an Armature modifier are written in the shape and pose of their frame, without morph targets or a skin, which is reported for a rigged one.
- A rigid body world with a baked cache moves its active bodies as the cache does, in the posed scene and at each cached frame of the clip `simulation`, a body the cache holds as not a number from some frame on, where Blender's simulation blew up, holding its last finite pose from there and reported; without one, `import` gives each body at the model's roots a `body3d` (passive bodies static, animated ones kinematic, damping converted to NSGo Game's coefficient) and a `collider3d` sized by the object's bounding box about its origin (a convex hull, a `trimesh` for a mesh shape, or a compound of its parts' shapes), splits the model into an object per root node, sets the scene's `physics3d` gravity to the rigid body world's, scaled with the model, and turns each constraint into a `joint3d` object at the constraint's transform: fixed, point as `ball`, hinge about its Z, slider along its X, and piston, generic, generic spring and motor as `sixDof`. Margins, collision collections, breaking thresholds, springs, motor impulses, the time scale and the solver itself are approximated or left out, each reported under `dropped`.
- `kiln rigidbody` given a `.blend` file without `-bodies` bakes its rigid body world with kiln's own solver: each body and constraint becomes a rule of the bodies file, its frame rate, frame range, substeps, solver iterations and gravity stand for the flags not given, and other objects are left out. Cylinders, cones and moving mesh shapes are hulled, a generic constraint's limits are taken along the world's axes, and each approximation is a `blend-rigid-body` warning.
- A `.blend` file's force fields, force, wind, vortex, turbulence, drag and harmonic, act in `kiln rigidbody` weighed by its rigid body world's effector weights (gravity too), and in `kiln softbody` given no `-field`, weighed by its soft body's. Other field types are left out, Surface and Line shapes act from the field's origin, cone falloff is a sphere, one-sided fields act on both sides and collision objects are left out, each a warning. `kiln softbody` given a `.blend` file simulates only its objects with a Soft Body modifier, as Blender does, and fails when it has none.
- `kiln liquidsim` given a `.blend` file and none of `-domain`, `-liquid`, `-inflow` and `-obstacle` takes its Fluid modifiers: the liquid domain, Geometry and Inflow liquid flows and collision effectors, with the domain's resolution, frame range, viscosity and gravity and the flows' initial velocity standing for the flags not given. Outflows, guides, gas domains and force fields are left out with `blend-liquid` warnings. `kiln clothsim` and `kiln smokesim` take no `.blend` scene; `import` plays a baked cloth from its point cache instead.
- Data linked from other `.blend` files is read from them by their `//` paths, libraries linked in turn and library overrides included; a library that cannot be read is reported, and what it links left out.
- Files a `.blend` links rather than packs (images, fonts, sounds, libraries, caches) are read by their relative `//` paths, also from folders above its own such as `//../textures/`, else by name beside it: only regular files are read, one is used only if it decodes as the kind it is linked as, and an absolute path leads to no other folder.
- Other modifiers, other geometry nodes, other objects that are not meshes and animated properties other than transforms and shape key values are left out, each reported under `dropped` with its object; export glTF from Blender to keep them.

### Alembic caches

The commands that take a model file read an Ogawa Alembic `.abc`, as Houdini, Blender, Maya and Kiln's own exports write it, the same way, and `kiln convert sim.abc -o sim.glb` writes the `.glb`; `import`, `lighting` and `camera` write `sim.abc.glb`. `-json` reports the samples and rate under `alembic` and lists what was left out under `dropped`. HDF5 archives are refused; re-export them as Ogawa.

- Alembic carries no unit, so positions are read as metres with +Y up, Kiln's own frame; `import -unit cm` or `-up z` places a cache written in other units or axes.
- Each Xform becomes a node, its translate, rotate, scale and matrix operations composed, and an Xform that does not inherit its parent's transform is made relative to it. PolyMesh and SubD objects (a SubD as its control cage) are triangulated by ear clipping with the default material, keeping normals and texture coordinates at any scope, indexed or not, and splitting a vertex whose corners differ. Curves, cameras and other schemas, and a mesh's arbitrary parameters, are left out.
- A cache whose points move becomes one morph target per sample after the first, keyed one at a time by a clip named `animation` at the samples' times, so it plays the cache exactly at each sample and blends linearly between them; animated Xforms key the same clip. `kiln vat sim.abc` bakes that clip into a vertex animation texture. Every changing property must share one sample count and time sampling, a mesh must keep its topology, and a cache is read up to 16384 samples, 2^27 values of geometry once its shared samples and indexed values are expanded, and 2^25 morph-target values (each moving point, and each moving normal, per sample after the first, plus a weight per sample for each target).

### MagicaVoxel models

`kiln convert crate.vox -o crate.glb` turns a MagicaVoxel `.vox` into a game-ready mesh, and the commands that take a model file read a `.vox` the same way as an `.fbx`, with the default options. `-json` reports the counts under `vox` and what was left out under `dropped`.

- Faces between filled voxels are culled, except against glass of another colour, and coplanar faces of one palette colour merge into rectangles, so a solid box of any size is 12 triangles.
- `-voxel-size` sets metres per voxel (0.1 by default), `-voxel-pivot` stands the voxels on the origin (`bottom-center`), centres them (`center`) or keeps MagicaVoxel's origin, and `-voxel-colors texture` writes a 16x16 nearest-sampled palette texture instead of vertex colours.
- Every transform of the scene graph becomes a node with its first frame's rotation and translation, Z up turned to Y up; mirroring rotations are folded into the meshes. Hidden nodes and layers, later animation frames and render settings are left out.
- Palette colours without a material, or with a diffuse one, share one rough material. Metal, glass and emissive `MATL` entries each get a PBR material: metallic and roughness, transmission and index of refraction, or an emissive colour scaled by emission and power.

`kiln voxelize model.glb -o model.vox` writes its voxels as a `.vox` instead of a mesh, and `kiln spritestack -vox stack.vox` writes the slices beside the layer sheet; `-json` reports the file under `vox`.

- Kiln's Y up becomes MagicaVoxel's Z up and Kiln's +Z its -Y, the inverse of reading, so a written file reads back into the same voxels.
- Up to 255 colours are kept exactly. More are quantised by a weighted median cut refined by k-means, and `paletteError` gives the mean and largest distance from a voxel's colour to its palette entry, in sRGB units of 0 to 255.
- A grid longer than 256 voxels along an axis is split into models of at most 256, each placed by its own transform so they line up as one.
- By default `voxelize` samples colours only, as its mesh does, and fills interior voxels with the colour of the nearest surface. With `-keep-materials` it keeps each source material's base colour, and emissive, transmissive and metallic materials become emissive, glass and metal `MATL` entries, quantised apart from the plain colours.

### NSGo Game voxel worlds

`kiln voxelize model.glb -o world.voxel.yaml` writes the voxels as an NSGo Game voxel world, the version 1 `pkg/voxel` document that `voxel.LoadYAML` reads, and `kiln voxelize crate.vox -o crate.voxel.yaml` writes a MagicaVoxel model voxel for voxel without voxelizing a mesh. `-json` reports the world under `world`: its size in blocks, chunks, runs and block types.

- Kiln's axes are NSGo Game's, right-handed with Y up, and a `.vox` is turned from Z up as `kiln convert` turns it, so MagicaVoxel's -Y faces +Z. The grid's minimum corner is block (0, 0, 0).
- `-chunk-size` sets the chunk edge (16 by default) and `-voxel-size` a block's edge in world units: a mesh's voxel cell by default, so the world keeps the model's size, and 1 for a `.vox`.
- Every colour a voxel uses is one block type, numbered in palette order and named by its `MATL` `_name` or `color_<rrggbb>`. Glass is `transparent`, with a `lightOpacity` of 15 × (1 − `_trans`), an emitter's `_emit` × (1 + `_flux`) sets its `emissive` light level out of 15, and `-nonsolid '#rrggbb,...'` takes blocks of those colours out of collision.
- Each block has its own `materialId` by default; `-material-by kind` gives one per MagicaVoxel material type: diffuse 1, metal 2, glass 3 and emit 4.

Each block carries its colour (`color`), which NSGo Game multiplies into the chunk mesh's vertex colours, and each `materialId` gets an NSGo resource material file, `<world>.materials/<materialId>.material.yaml` beside the world (`-materials` picks another directory), white, with its blocks' metal, glass or emission settings; by kind, the settings and emission colour are the mean of the kind's voxels. The world's `materials` list names each file relative to the world, so `voxel.LoadFS` checks they exist, and a game draws each submesh of a chunk mesh with the material file its `materialId` names:

```go
world, doc, err := voxel.LoadFS(os.DirFS("."), "crate.voxel.yaml")
paths := map[uint32]string{}
for _, m := range doc.Materials {
	paths[m.ID] = voxel.ResolveMaterialPath("crate.voxel.yaml", m.Path)
}
materials := resource.NewLibrary(os.DirFS("."))
mesh := voxel.NewMesher().MeshChunk(world, voxel.ChunkCoord{}, voxel.MeshOptions{})
for _, sm := range mesh.SubMeshes {
	mat, err := resource.LoadAs[*resource.Material](materials, paths[sm.MaterialID])
	// Draw mesh.Mesh.Indices[sm.FirstIndex:sm.FirstIndex+sm.IndexCount] in mat.Color() times mesh.Colors, lit by mat.EmissiveColor().
}
```

### PLY meshes and Gaussian splats

The commands that take a model file read a Stanford `.ply` mesh, ASCII or binary, as they read an `.fbx`, and `kiln convert scan.ply -o scan.glb` writes the `.glb`. Faces are fanned into triangles, and normals, vertex colours (as sRGB) and `s`/`t` or `u`/`v` coordinates are kept; a file without normals is smooth-shaded with a 60 degree crease. Coordinates are read as metres with Y up, so `kiln import` takes `-unit` and `-up` for scans in other frames. A `.ply` without faces is a point cloud and is refused.

A `.ply` output is one mesh of every visible object in world space, binary little endian, or ASCII with `kiln export -ply-ascii`, in metres with Y up unless `-unit` and `-up` say otherwise. It keeps normals, `s`/`t` coordinates and 8-bit sRGB vertex colours with each material's base colour multiplied in, and kiln reads it back to the same vertices; skins are written at their rest pose and materials are left out.

`kiln gsplat` works on 3D Gaussian splat captures: the INRIA `.ply` that 3DGS training writes, with its spherical harmonics, and antimatter15's 32-byte `.splat`, which keeps only the base colour. It reports the cloud and, in this order, turns it upright (`-up`, rotating the spherical harmonics with it), crops it to a box, drops floaters that are faint (`-min-opacity`), stretched (`-max-scale`) or far from their neighbours (`-outliers`), decimates it to `-target` splats by opacity times volume and recentres it (`-center`). `-o` writes the result as either format; `-mesh` turns it into a closed, vertex-coloured `.glb` by marching cubes over the splats' summed opacity, at `-mesh-res` cells along the longest side, so clean the floaters first.

```sh
kiln gsplat capture.ply -up=-y -min-opacity 0.05 -outliers 2 -target 500000 -center -o capture-clean.splat -mesh capture.glb
```

### Quake maps and TrenchBroom

Kiln reads and writes the brush `.map` files of TrenchBroom, the Quake compilers and the engines' importers (func_godot, Qodot and Unity's), so a level blocked out in one opens in the other. `kiln convert e1m1.map` writes a `.glb`, the commands that take a model file read a `.map` as they read an `.fbx`, and `kiln import e1m1.map` writes a scene whose objects carry each entity's properties, which `kiln export e1m1.scene.yaml -o e1m1.map` writes back.

- Classic Quake faces and Valve 220's explicit texture axes are both read; maps are always written in Valve 220, which TrenchBroom opens in any game configuration. Quake 3 patches and brush primitives are skipped and reported, and a malformed file fails with its line number.
- One unit is `-map-scale` metres, 1/32 by default, and Quake's Z up is turned to Y up. `import` keeps the level's origin and adds no floor unless `-center`, `-ground` or `-floor` asks for them.
- Each brush is the intersection of its planes, drawn as flat convex faces with one material per texture name. A texture's image is read from `textures/<name>.png` or `.jpg` beside the map; without one its faces get a flat colour picked from the name, and its UVs assume 64 texels. Tool textures such as `clip`, `trigger` and `hint` draw translucent.
- `worldspawn` and every brush entity, such as `func_door`, are nodes of their own with a child per brush. Point entities are empty nodes facing their `angle`: in the scene, `info_player_start` and its kin are in the `kiln_spawn` group, deathmatch starts `kiln_respawn`, items and weapons `kiln_pickup` and CTF flags `kiln_objective`, as `kiln spawns` names its markers, and other classes `kiln_marker`. `light` entities become point lights whose brightness 300 is intensity 1 and whose range is their brightness in units; `light_spot`, `_cone` and lights aimed at a `target` become spot lights and `light_environment` a directional one.
- Exporting writes each convex closed mesh as a brush, its planes through its corners and its texture axes fitted to its UVs, so a box, cylinder or imported brush keeps its shape and texturing. A mesh that is not one convex solid is refused rather than approximated, since a brush that differs from the mesh would silently change the level; `-decompose` splits it with `kiln collision`'s convex decomposition when an approximation will do. Flat meshes, such as a floor plane, are skipped and reported.

### Minecraft Bedrock and Blockbench

`kiln export figure.glb -o out/figure.geo.json -bbmodel` writes a blocky entity for a Bedrock add-on from a model file or a scene: `figure.geo.json` (`minecraft:geometry`), the `figure.png` atlas its UVs address, `figure.animation.json` with the model's clips, and with `-bbmodel` a Blockbench project of the same model with the texture and clips embedded.

- Every node that draws or deforms something is a bone with its pivot and rest rotation, and a skinned triangle goes to the joint its corners weigh most, since Bedrock bones are rigid.
- Within a bone, a closed axis-aligned box becomes one cube, a box wrapping another by an even margin becomes the inner cube inflated by it, as a skin's hat layer does, and every other surface is voxelized at `-cube-size` units (a 16th of a block, 1 by default) on a lattice shared by all bones and merged greedily into cubes, or with `-poly-mesh` written as a poly mesh. Turn a part's box to its bone's axes to keep it one cube.
- Each face is baked from the source's base colour, vertex colours and texture at one texel per unit (per voxel for voxel cubes). Per-face UVs leave out faces other cubes cover; `-box-uv` writes the skin layout instead.
- A Bedrock entity faces north (-Z), as the player's face is its head's north face, so the model's front at +Z becomes the entity's front and its left at +X the entity's left, west in Blockbench and +X in the files, whose X is Blockbench's mirrored: they carry glTF's X as it is and Z negated, and a turn of the head to the model's left stays one to the entity's left.
- Clips are keyed at their own key times with linear keys: bone rotation added to the rest rotation, position relative to the parent and scale relative to rest. A clip whose last pose is its first loops.

### Cameras

A scene renders through its `current: true` camera, or the first camera in document order when none is current. `-camera <id>` on `render`, `frames`, `inspect` and `check`, and `camera` in a `kiln batch` job, pick another one by id. Besides the scene's camera objects, a model's glTF camera nodes are cameras too, named `<object>/<node name>`, or `<object>/#<index>` by glTF node index when the name is empty, starts with `#`, contains `/` or is shared by another camera node of the model. A model camera follows its node, so `frames -camera rig/shot -anim take.cutscene.yaml` with an animation track that plays a `gltfClip` on `rig` renders each frame from where that clip has moved the camera. `render -all-cameras` renders every camera, model cameras included, and an unknown id is a `camera-unknown` error that lists the ids there are.

`render` and `frames` adjust whichever camera they render through, as Blender's camera settings do:

```sh
kiln render level.scene.yaml -view isometric -ortho-scale 8 -size 512x512 -transparent
kiln render hero.scene.yaml -orbit 30,10 -focal-length 35 -sensor 23.5x15.6 -shift 0,0.15
```

- `-view isometric` and `-view dimetric` are orthographic views from 45 degrees around: true isometric at 35.264 degrees down, where the three axes foreshorten equally and a cube shows as a regular hexagon, and the 2:1 dimetric of pixel art at 30 degrees down, where the ground axes rise one pixel every two (26.565 degrees). `-view iso` stays the three-quarter perspective preset.
- `-ortho-scale S` makes the view S metres across the frame's longer side, so a metre is exactly longer-side/S pixels; a perspective camera becomes orthographic, looking the same way from the same place. With `-view isometric -ortho-scale 8 -size 512x512` a metre is 64 pixels.
- `-sensor WxH` (millimetres) and `-sensor-fit auto|horizontal|vertical` say what `-focal-length` is measured against; `auto`, the default, lays the sensor's width along the frame's longer side, as Blender does. Without them `-focal-length` is the 35 mm equivalent on the 24 mm frame height.
- `-shift x,y` moves the image without changing its perspective, by fractions of the frame's longer side: positive x moves the frame right and the subject left, positive y moves it up. It keeps verticals vertical in architecture shots and frames a subject off centre. `-panorama` refuses `-shift`, `-sensor`, `-sensor-fit` and `-ortho-scale`.

### HDR glare

`-glare fog|streaks|starburst|ghosts` on `render` and `frames` adds glare to the linear HDR frame before tone mapping, from the light above `-glare-threshold` (scene-linear luminance, default 1.0, the brightest value a display shows without tone mapping). Only the excess over the threshold glares, so a frame with nothing above it is unchanged, and lights, emissive surfaces and specular highlights brighter than white bloom while a white wall does not.

```sh
kiln render neon.scene.yaml -glare fog -glare-intensity 0.8 -glare-size 24
kiln render pickup.scene.yaml -glare starburst -glare-streaks 3 -glare-angle 15 -format exr
```

- `fog` is a soft halo `-glare-size` pixels in radius, `streaks` draws `-glare-streaks` straight rays `-glare-size` pixels long from `-glare-angle`, `starburst` as many rays again at half length between them, and `ghosts` blurred, tinted copies of the highlights mirrored and scaled about the frame centre, as a lens flare does.
- `-glare-intensity` (default 0.5, at most 1000) scales the glare light. Fog spreads a pixel's excess light around it without adding to it.
- The frame renders through the 16-bit float target whatever `-format`, so a `-format png` image with `-glare` is tone-mapped on the CPU as `png16` is; `hdr` and `exr` carry the glare in their linear light. `-bloom` is the older display-referred bloom on the 8-bit image, and the scene's own `environment.glow` still draws.
- Glare reads only the rendered region, so near the edges of a `-region` crop it differs from the full frame. It needs the raster renderer with lit, clay or unlit shading, and is refused with `-fast`, `-renderer pathtrace`, `-panorama`, `-bg-color` and `-bg-image`; with `-transparent` it draws only where the scene covers the frame, so the halo beyond an object's edge needs an opaque background, such as a colour sky.

### Day-night cycles

`kiln daylight` works out the sun's path for a latitude and day of the year and the sky, fog, ambient and exposure that go with it, as 24-hour keyframe curves (`out/daynight.json`) or as time-of-day scene snapshots (`-scene-in` with `-scene-out` or `-scenes-dir`). `-format nsgo` writes the curves as NSGo Game's day-night gradient instead, a `daynight.v1` file that `gametime.ParseDayNight` loads and `DayNight.SampleClock` plays:

```sh
kiln daylight -format nsgo -lat 35 -day-of-year 172 -biome temperate -o assets/daynight.yaml -json
```

- `sunDirection` is the way the sun's rays travel in NSGo Game's world axes, +X east, +Y up and -Z north, so it points up while the sun is below the horizon. `sunColor` and `intensity` are the sun's colour and strength, zero once it is 2 degrees below the horizon. The moon is the second directional light, `moonDirection`, `moonIntensity` and the biome's `moonColor`, which the first stop keys for the whole day.
- `ambient` is the sky's ambient colour, the zenith blended toward the horizon as the snapshots' `ambientColor` is, with an alpha for the darkness overlay of `lights2d`' default `Overlay` mode: 0 once the ambient fill reaches the biome's daytime level, about 0.8 at night for `temperate`. `ambientIntensity` is the 3D ambient fill.
- `exposure`, `fogColor`, `fogDensity`, `skyZenith` and `skyHorizon` are the snapshots' exposure, exponential fog and gradient sky, which `gametime/daynight3d` applies to the scene; its fog must be `exp` to follow them, as the snapshots' is. Stars and the sky's ground colour stay in the JSON curves and snapshots.
- Stops are added where NSGo Game's own interpolation strays furthest from Kiln's curves until it stays within 1 degree of sun and moon direction, 0.01 per sRGB channel of colour and alpha, 0.0002 of fog density and 1% of the day's peak intensities and exposure. They gather around sunrise and sunset and thin out at noon and night, about 70 for the defaults, with a pair either side of the moment the moon's light switches on. `-json` reports the stop count, the tolerances and the largest error, sampled every 3.6 seconds, under `gradient`.
- `-steps` and `-hour` still pick the JSON keyframes and snapshots; the gradient always covers the whole day.

### Atmosphere moods and post-processing

`kiln mood -preset <name>` (`-list` names them) rewrites a scene's sky, ambient and image-based light, fog, tone mapping, exposure and colour look and replaces its standalone directional lights with the preset's key, fill and rim, keeping everything else. `-post` adds the preset's post-processing profile, the look a Unity Volume profile or an Unreal post-process volume pairs with an atmosphere:

```sh
kiln mood level.scene.yaml -preset horror -post preset -o level-horror.scene.yaml -json
```

- `none`, the default, leaves the scene's glow, lens and screen effects as they are. `preset` writes the profile as calibrated, and `subtle` and `strong` give it half or one and a half times the effect.
- A profile sets only some of these: saturation and contrast on top of the preset's look, a split-tone colour grade, glow, a vignette, film grain, chromatic aberration and barrel distortion. `horror` drains the colour and adds a tight vignette, heavy grain, fringing and barrel distortion; `sunset` warms the highlights, turns the shadows violet and adds a soft wide bloom; `cyberpunk` puts cyan highlights over magenta shadows with strong bloom.
- Anything a profile does not set stays as the scene had it. `-json` lists the fields it wrote under `report.postFields`.
- The colour grade is a 17-point `.cube` LUT written beside the output scene as `<output name>.grade.cube` and named in `environment.adjustments.lut`, so a profile with a grade needs `-o <file>` rather than `-o -`. `horror` has no grade.
- The vignette goes in `environment.screenEffects` and replaces any vignette already there, including one in `environment.lens`. Grain, chromatic aberration and distortion go in `environment.lens`, which `kiln render` and `kiln frames` draw; NSGo Game's own `scenemodel.RenderImage` leaves `Environment.LensChain` to the game's render loop, so the vignette stays a screen effect that every renderer draws.

### Pivots, joints and scaled leaves

Anything that turns is an **unscaled empty object** at the point it turns about: a pivot. Its geometry hangs below it on **leaf** children that carry the scale. In the scene above, `crank` is a pivot at the axle holding the scaled leaf `crank_arm` and the pivots `pedal_l` and `pedal_r`; `hip` and `knee` are joints, and `thigh` and `shin` are leaves placed halfway along each bone and turned along it.

A non-uniform scale on an object with children shears the children's rotations, so their world transforms are no longer exact (`scaled-parent`). IK needs exact transforms: NSGo Game's ik track refuses an upper joint that does not scale every axis alike (`scaled-joint`). A spin pivot should sit on the centre of what it turns, or the part wobbles (`pivot-off-axis`, which suggests the offset to move it by).

Parts should touch. kiln groups the drawn parts that touch into islands, measuring the gap between their convex hulls (bounds for a flat part or one whose hull needs more than 256 corners), and an island that touches neither the ground nor anything resting on it is reported with the move that would make it touch (`floating-part`): the spindles in the scene above exist so the pedals are connected to the crank arm.

### CSG

Every object with `mesh:` or a CSG shape is its own drawable; booleans are only for real cuts, such as a hole or a hollow. A CSG primitive can stand on its own, with its transform, material and `csg: {shape: ...}` on one object; a one-child union combiner, as `axle` in the scene above uses, builds the same solid. A `cylinder` or `cone` takes an optional `topRadius` for a tapered tube or a frustum. The rules around combiners:

- A combiner's children are combined in order; the first child's `op` is ignored, so a combiner whose first child subtracts does not subtract anything (`csg-first-op-ignored`). Put the solid first and the cutters after it.
- A union of parts that do not touch costs a boolean and merges separate parts into one mesh (`csg-disjoint-union`): make them separate objects under an empty parent.
- An object is a CSG node, a `mesh:` primitive or a model, never two of them: the scene format refuses `csg` together with `mesh`, `model`, `gridMap` or `terrain` (`parse`).
- A polygon must be a simple outline, and one revolved with `mode: spin` needs every point at x ≥ 0; the scene format refuses others with the point's line (`parse`). A clockwise polygon is reversed for you (`polygon-winding`).
- Round shapes take `segments` and `rings`; a boolean over many triangles can exceed the CSG complexity limit (`csg-failed`), so keep segment counts modest.
- Nest combiners to keep cuts local. `kiln gen kit floorplan -engine nsgo` writes each storey as a root combiner with `collision: true` whose first child combines the wall boxes and then subtracts the doorway and window boxes, followed by its slab and trim combiners, so the cuts never reach the floor or the window frames (see [Walkable interiors](interiors.md#walkable-interiors)).

### Extruding and insetting face regions

`kiln meshextrude` and `kiln inset` edit an imported model's faces one triangle at a time unless given `-faces`, a face selector, or `-region`. A selector picks faces by what they are rather than by index, as a CAD file's `faces:` does: `normal:x,y,z[,angle]` (normals within `angle` degrees of the direction, 30 by default), `material:N`, `joint:<name>[@min]` or `color:r|g|b|a[@min]` (faces whose mean corner weight in that vertex group channel, named as `kiln mask -vgroup` names it, is at least `min`, 0.5 by default), `box:x0,y0,z0,x1,y1,z1` and `sphere:x,y,z,r` (faces whose centre lies inside), `connected:x,y,z[,angle]` (the faces reached from the face nearest the point across edges whose faces meet within `angle` degrees, Blender's Select Linked Flat Faces) and `all`. Terms join with `&` (both) and `|` (either), `&` binding tighter, and `!` inverts a term; positions are world metres. Faces are welded by position across parts, so a seam where an imported mesh splits its vertices for UVs or hard edges does not split a region.

With `-region`, each edge-connected patch of selected faces moves as one piece: `meshextrude -distance` lifts it along its average normal and stands walls only along its outline, so a 3 by 3 patch on a closed box gains 12 wall quads and stays watertight, and `inset -width` moves the outline inward along the surface by that many metres, corners mitred, joining it to the original outline with one ring of faces while `-depth` raises or sinks the patch and `-open-inner` leaves a hole. Without `-region` each selected triangle is extruded or inset on its own, as Blender's Individual Faces. A patch whose normals cancel, such as every face of a box, moves each vertex along its own normal instead. Only the outline moves inward, so a `-width` wider than the faces along it, or a depth that takes a closed selection through itself, is refused rather than turning faces inside out. Moved faces keep their UVs, colours and skin weights; walls and rings take their corners' attributes with flat normals, tangents are regenerated, and morph targets carry over, each new vertex taking the deltas of the corner it came from; a part or detail level with no selected face is left as it was. `-faces` replaces `-select`, `-min-dot`, `-ratio`, `-inset`, `-jitter` and `-seed` on `meshextrude` and `-thickness` and `-recalc-tangents` on `inset`, which refuse the combination; `-json` reports `facesSelected`, `regions` and `boundaryEdges`, and a warning names anything the written file leaves out, such as coarser detail levels.

```sh
kiln meshextrude slab.glb -region -faces "normal:0,1,0&box:-0.75,-0.1,-0.75,0.75,0.1,0.75" -distance 0.6 -o boss.glb
kiln inset boss.glb -region -faces "normal:0,1,0&box:-0.75,0.5,-0.75,0.75,0.7,0.75" -width 0.15 -depth -0.15 -o pocket.glb
```

### Gameplay markers

`kiln spawns level.glb -teams 2 -spawns 4 -pickups 6 -engine godot,unity,unreal -o out/level.glb` places team spawns, respawns, pickups and objectives on any level, a scene file or a model, and writes them into the `.glb` as socket empty nodes (`socket_spawn_t0_00`, `socket_respawn_t1_00`, `socket_pickup_00`, `socket_objective_00`) beside a JSON report and, per engine, Godot `Marker3D` nodes, Unity GameObjects or Unreal Player Start and Target Point actors.

- Markers stand on the level's floor: the lowest connected walkable surface with at least a quarter as many candidate positions as the largest, so the tops of solid walls and roofs, walkable as they are, never take spawns. Every marker is a node of the walkable graph `kiln patrol` builds and has a path on the `kiln navmesh` mesh to the level's centre.
- The first objective takes the middle of the floor's longest walk and more spread over its central half, preferring vantage points; none stands in a doorway or corridor neck when the room beside it will do. Each team gets a base far out at the same walking distance from the objectives as the others, and its spawns go where that distance matches, in cover and off choke points, at least `-min-spacing` from every other marker and out of sight of the other teams' spawns at `-eye-height`. Respawns sit a fifth nearer the objectives. Pickups go on the walks from every spawn to every objective and between the bases, away from the spawns and then from each other.
- A spawn out of sight wins only within half of `-tolerance` of the balanced distance. Where no such candidate is left, as across an open arena, a spawn still goes down, each sightline costing as much as 2 m off the balanced distance; the report counts `enemySightlines` and its notes name each spawn that is in view. A team whose share of the floor runs out of spaced candidates gets fewer markers, also in the notes.
- `checks.balanceSpread` is the spread of the teams' mean spawn walking distance to the objectives, held to `-tolerance`.
- A rerun, or a level from `kiln gen kit arena`, has its spawn, respawn, pickup and objective sockets replaced rather than added to; other sockets, such as `socket_boss`, stay. The same level, flags and `-seed` always give the same markers.
- `-engine nsgo` writes `<input>.spawns.scene.yaml` beside the input, the input scene or a new Y-up scene of the model, with one object per marker at its floor point facing along `rotY`, named after its socket without `socket_` (`spawn_t0_00`). Its groups are `kiln_spawns`, its kind, `team_<n>` and `<kind>_team_<n>` (`spawn_team_0`, `respawn_team_1`) and for pickups `pickup_<kind>` (`pickup_health`), so a game finds them with `InGroup` or `FindByTag`. Pickups carry a `trigger3d` cylinder 0.75 m in radius and 1.5 m tall, objectives one 2 m by 3 m, standing on the floor and emitting `enter` when a body walks in. NSGo Game has no spawn point, pickup or objective component, so spawns and respawns are empty objects and the kinds live only in the groups; the JSON lists this in `nsgoNotes`. Enemy waves stay in `kiln spawnwaves`' `*.spawn.yaml`.
- `-write-scene` adds the objects to the input scene itself, replacing those in `kiln_spawns` from an earlier run, and `-preview top.png` draws the floor from above with spawns as discs and respawns as rings in team colours, each with its facing, and the pickup and objective trigger cylinders.

### Levels from a modular kit

`kiln wfc` lays out a level from a modular kit by wave function collapse, as Houdini's WFC or Unity's Tessera do: each cell of a `-size` grid (the kit's `grid` along X and Z, its `wallHeight` per storey up Y) holds one tile or piece, turned by a quarter turn about Y, or nothing. The output is a scene placing the kit's own `.glb` files, so `kiln export -level` turns it into an engine level.

```sh
kiln modular -theme castle -out-dir out/kit
kiln wfc -kit out/kit -size 12x1x12 -seed 7 -border empty -fixed 0,0,5=wall_door@90 -o out/keep.scene.yaml
kiln export out/keep.scene.yaml -level unity,godot -out-dir out/keep
```

- A `kiln modular` kit lists tiles in `kit.json`, and they lay out rooms: rectangles of floor closed by walls, windows and doors, with inner corners where walls turn. A tile is a floor and what stands on it, such as the wall along the cell's -Z edge, because the kit's walls stand on their own cell's centre line and a floor in the next cell would stop half a cell short of them. Sockets on each face say what crosses it, so a floor meets only floor or the inner side of a wall, and the outer side of a wall meets empty cells or another room's wall. With more than one storey, each repeats the walls below it and doors stand on the ground storey; the kit has no stairs between them.
- `-fixed`, `-weights` and `-rotations` name tiles, which take the name of the piece they hold besides the floor. Each tile's `weight` in `kit.json` is relative to the empty cell's 1; `-weights empty=20` leaves more space between rooms.
- A kit without tiles, such as one written before them, or `-connectors`, places single pieces where they carry the same connectors at the same places on the faces they share, so a face with none meets only faces with none, the empty cell's among them; the stock pieces then make wall outlines without floors. A connector counts on the face its normal points out of when it lies on that face. `-example level.scene.yaml`, a scene placing the kit's pieces on its grid, instead allows exactly the neighbours it shows, the space around it counting as empty, and draws each piece and turn as often as it appears there.
- `-weights` sets how often a tile or piece is drawn relative to the others, `empty` included, and 0 leaves it out unless pinned; `-rotations wall=0/90` limits its turns. `-fixed x,y,z=wall_door@rot` pins a cell, such as an entrance and an exit; without `@rot` any turn will do. `-border empty` lets only faces that may meet nothing face out past the X and Z edges, so rooms close inside the grid.
- The search takes the cell with the least weighted entropy, draws one of its options and propagates what that rules out, taking back its latest choice when a cell is left with nothing. The same kit, flags and `-seed` always give the same level. When no layout exists, or none turns up within `-budget` choices taken back, nothing is written and the JSON's `contradictions` list the cells left with nothing, their pins and what each neighbour could still hold.
- A scene names its models by path from its own directory, so `-o` must be in or above the kit's directory.
- `-format gridmap` writes the level as Godot's GridMap does, for NSGo Game's `world3d.GridMap`: `<name>.gridmap.yaml` places mesh library items in cells, with a box over each run of identical cells, each turned by one of the 24 orientations (0 to 3 are the quarter turns about +Y); `<name>.meshlib.glb` is the mesh library, one top node per tile or piece whose child nodes place its pieces, each piece's meshes and materials written once; and `<name>.scene.yaml` places the grid map with `gridMap`. A cell is the kit's `grid` by its `wallHeight`, and the grid map's `origin` sits half a cell back, so each tile stands where the scene output stands it. The mesh library holds every tile or piece of the kit, so `-o` may be anywhere, and a game paints more cells with `world3d.GridMap.SetCell`.

```sh
kiln wfc -kit out/kit -size 12x1x12 -seed 7 -border empty -format gridmap -o out/keep.scene.yaml
```

- `-rules keep.rules.yaml` also writes the adjacency as an NSGo Game WFC rule set, which `procgen.ParseRules` reads, so a game lays out new levels of the kit with `procgen.WFC`: one tile per tile or piece at each turn, named as `-fixed` names it (`wall_door@90`, `empty`) and weighted as `-weights` weighs it, those of weight 0 left out. A grid cell `(x, y)` is the level's cell `(x, 0, y)`: left and right pairs run along +X and up and down pairs along +Z. NSGo Game's rules are 2D, so `-rules` needs a `-size` one storey high, and `procgen.WFC` takes neither pins nor a border ([nsgo-game#4246](https://github.com/nsgo-dev/nsgo-game/issues/4246)), so a game's levels can run rooms off their edges where `-border empty` closes them.

### Levels from a tile map

`kiln tilemap3d map.tmj -o level.scene.yaml` builds a Tiled or LDtk tile map into a 3D level by a `*.tilemap3d.yaml` mapping: extruded blocks, ramps, sprites and kit pieces merged into chunked models with colliders, and the map's objects as nodes with their custom fields; `-format gridmap` places the kit pieces as one NSGo Game grid map instead of an object each. See [3D levels from tile maps](tilemap3d.md).

### Navigation meshes

`kiln navmesh level.glb -areas -area-cost road=0.5 -agent-radius 0.3 -engine godot,unity,unreal,nsgo -o out/level.json` builds the walkable mesh with area types and writes it for each engine.

- An area comes from the surface `kiln surfacetype` tagged a material with, or, untagged, the surface its name reads as: concrete and gravel are `road` (cost 0.8), sand and snow `rough` (1.5), ice `hazard` (5), water `unwalkable` and everything else `walk` (1). Water is left out because a water plane usually lies over a bed an agent would otherwise cross on top of; `-area-map 'Water*=water'` makes it a `water` area (3) to wade through. `-area-map` globs on material names win over surfaces, and a name of their own adds an area.
- A cost multiplies each metre walked in the area, so a path takes a longer road over a shorter field once the road is cheap enough. Polygons never span two areas; the report's `materials` says which area each material took and why.
- `-agent-radius` keeps every polygon that far from walls, drops and left-out areas, splitting polygons around corners and doorways. A passage narrower than twice the radius closes, and the regions on either side become separate.
- Godot gets a `NavigationMesh` resource of every polygon and, with areas, a scene of one `NavigationRegion3D` per area whose `travel_cost` is its cost. Unity gets a menu command that bakes `NavMeshData` from the polygons with each area in its navigation areas. Unreal, which bakes its own mesh, gets a script placing a `NavModifierVolume` box over each non-walk polygon and left-out surface, with a `NavArea` Blueprint per area; a box fits a rectangular patch exactly and spills past the corners of other shapes. Engine costs are scaled so the cheapest area costs 1, as Unity requires.
- NSGo Game gets `<stem>.navmesh.yaml`, the navigation mesh file `navbake3d.Parse` reads, with one mesh for the `default` agent; a scene names it in `navMesh`, as `<stem>.navmesh.scene.yaml` does by its path from `-out-dir`. Each polygon is a fan of triangles carrying its area's NavArea id (walk 0, road 1, rough 3, water 4, hazard 6, others from 10), the file's `areas` name each id and give its cost, and a step between ledges becomes a two-way off-mesh link, since NSGo Game joins polygons only along shared edges. `File.NavMeshSet` builds the mesh with its areas and searches with the costs, and gives them to every agent it makes without a filter of its own; for a scene's `path_agent` components a game sets `BuiltScene.NavMesh3D` from `Mesh.NavMesh()` and `BuiltScene.NavFilter3D` from `File.NavFilter()`, so they follow the costs too, an agent's own `areaCosts` replacing the file's. An agent radius or step of 0 is written as 0; an agent height or slope of 0 is recorded as a small positive one, which NSGo Game requires, and reported as `navmesh-nsgo`.
- Without the area and radius flags the mesh is the plain walkable one.

### Off-mesh links

`kiln navlink level.scene.yaml -o out/level.navlinks.json -engine nsgo,godot,unity,unreal` finds the jumps across gaps, drops off ledges, vaults over low walls and climbs onto ledges an agent can take, and writes them for each engine; `-debug-mesh` draws them as arcs coloured by kind (green jump, blue drop, yellow vault, magenta climb).

- Every engine gets the same area and cost for a kind. NSGo Game takes the area ids, Unity the area names and Godot the navigation layers in this table, and Unreal a `NavArea_Kiln_<area>` Blueprint whose Default Cost is the base cost:

| Kind | Area | NSGo Game area, flags | Godot layer | Base cost |
| --- | --- | --- | --- | --- |
| `jump-gap` | `jump` | 7 (`NavAreaJump`), `NavFlagJump` | 2 | 1.5 |
| `drop-down` | `drop` | 10, `NavFlagJump` | 3 | 1 |
| `vault` | `vault` | 11, `NavFlagClimb` | 4 | 1.4 |
| `climb-up` | `climb` | 8 (`NavAreaClimb`), `NavFlagClimb` | 5 | 2 |

- A link's own cost multiplier, which grows with its length or height, is Godot's `travel_cost` and Unity's `costModifier`, and NSGo Game's `cost` is that multiplier times the link's length. Unreal costs links by area alone, so its links cost their kind's base cost. Jump and vault links go both ways; drops and climbs one way.
- `nsgo` writes `<stem>.navlinks.scene.yaml`: a `level` object drawing the input model or instancing the input scene (OBJ and STL inputs are left out, since `game navmesh` reads only glTF), and a `navlinks` object with one child per link standing at its start whose `nav_link` reaches to its end, its `userData` the kind and `linkID` the link's id. `game navmesh` bakes the level and its links into one mesh, whose agents take the links. The scene names the level by path from its own directory, so keep `-out-dir` in or above the level's directory. `-write-scene` instead adds the `navlinks` object to the input scene, replacing an earlier run's.
- `godot` writes `<stem>.navlinks.tscn` of `NavigationLink3D` nodes; an agent takes the kinds whose layers its `navigation_layers` include. `unity` writes JSON and a menu command adding a `NavMeshLink` (AI Navigation package) per link, with the areas in its navigation areas; `-unitypackage` packs them. `unreal` writes JSON and a script spawning a `NavLinkProxy` per link with one point link from its start to its end.
- `-snap-radius` (default 1 m) is how far NSGo Game and Unreal may move an endpoint onto the baked mesh, which keeps an agent radius back from the ledge the endpoint stands on; Godot uses its map's link connection radius, also 1 m by default.

### Playable bounds

`kiln playbounds level.scene.yaml -jump-height 1.2 -agent-radius 0.4 -write-scene -o out/bounds.json` seals a level as Unreal's blocking volumes and kill-Z do: invisible boxes where a player could leave the level, a kill-Z plane under the lowest walkable floor, and the walkable regions a player falls into but never leaves.

- Probes every `-spacing` along the edge of the navigation mesh, built with `-agent-radius` or read from `-navmesh`, find what lies beyond it: a wall taller than `-jump-height` plus a step, a drop or climb onto another floor, or a way out. A player walks off where nothing stands at the edge, and jumps over a lower barrier. Either way they leave when they land on the void, on ground outside the navigation mesh or more than `-max-drop` down.
- A box `-height` tall and `-thickness` deep stands outward from each way out. Openings narrower than the player stay open, as do pits and obstacles the floor surrounds, which the kill-Z plane `-kill-margin` under the lowest floor catches.
- Regions connect through `kiln navlink`'s jumps, drops, vaults and climbs, and through the drops and climbs the probes find. A region the player reaches from `-start`, or from the largest region, but cannot return from is `stuck` and warned about; one never reached is `unreachable`.
- `-write-scene` adds the boxes as one invisible object with a static `body3d` and a `collider3d` of box `shapes`, tagged `kiln-playbounds` and replaced on a rerun. `-glb` copies the level with each box as a `-boxcolonly` collision-only node.

### Virtual cameras

`kiln vcams` places NSGo Game virtual cameras over a level as Unity Cinemachine's per-room virtual cameras, CinemachineConfiner and trigger zones and Unreal's camera volumes do: a zone per room, each with a `vcam` that follows the player, a confiner keeping its view inside the room, and a `vcam_trigger` volume that hands the view over with a blend when the player walks in.

```sh
kiln vcams level.scene.yaml -preview vcams.png
kiln vcams level.scene.yaml -write-scene -pitch 55 -distance 12 -blend 0.4
kiln vcams level.glb -split grid -cell 24,16 -o level.vcams.scene.yaml
kiln vcams maps/castle.tmx -view 320x180 -max-zoom 2 -json
```

- It reads a 3D scene or a level model, whose floor is its navigation mesh without erosion sampled every `-sample` metres, or a Tiled map or LDtk project (`-level`), whose floor is the tiles that are not solid as `kiln spawnwaves` sorts them with `-solid` and `-walkable`. A 2D scene is refused, since its floor is its map; give the map instead.
- `-split auto` takes zone objects when there are any: in a scene, objects in a group `-zone-groups` names (`camera_zone`, `vcam_zone`, `room`, `zone`), each the box its scale makes; in a map, objects with such a name, type or layer. Without them it takes each walkable region when there are several, and otherwise a grid of `-cell` cells, by default twice the widest view. A zone's walkable bounds are its floor's.
- In 3D each zone's `vcam` is an `orbit` camera on `-target` looking down at `-pitch` from the `-yaw` side, aiming `-offset` above it with `-fov`, at `-distance` when the view on the floor fits the walkable bounds, otherwise as close as fits down to `-min-distance`. Its `confiner` is a hidden box object holding the camera where its view stays inside the bounds on a flat floor, as NSGo Game's confiner clamps the camera's position. In 2D it is a `follow2d` rig with a `-dead-zone` margin a side, zoomed from `-zoom` up to `-max-zoom` until the `-view` fits, and its `confiner` is a hidden box object the size of the zone's view bounds, which NSGo Game keeps the whole view inside, cut to the scene's camera bounds that keep every view inside the map.
- Each zone's trigger object carries a box `trigger3d` or `trigger2d` over its area, from just under its floor to `-trigger-height` above it in 3D, and a `vcam_trigger` raising its vcam for bodies tagged `-tag`. The largest zone's trigger has `-priority` and each smaller one one more, so a room inside a hall wins; each vcam blends in over `-blend` seconds with `-blend-curve`, and follows with `-damping`.
- The output is the input scene with the cameras added, or for a model or map a new scene of it, at `-o` (default `<input>.vcams.scene.yaml`); `-write-scene` adds them to the input scene itself. Every object is tagged `kiln-vcams` and replaced on a rerun, and when no object is `-target`, an empty one is added for the game's player. The same input and flags write the same bytes.
- The written scene is parsed and its cameras built by NSGo Game, and a kinematic body then walks from zone to zone along the floor's shortest routes through NSGo Game's physics and vcam system; the report lists the active camera's switches and the settled steps where the camera left its confiner. `-preview` draws the floor, each zone tinted with its trigger dashed and its confiner solid, the walk white and the camera's path yellow.
- `vcam-zone-too-small` warns of a zone smaller than its closest view, `vcam-trigger-tie` of overlapping triggers of equal priority, the scene's own included, and `vcam-zone-unreached` of a zone whose trigger wins over none of the floor.

### Grid placement footprints

`kiln footprint` computes the footprints NSGo Game's `pkg/placement` places buildings, props and sprites with, as a city-builder's asset editor or a farm game's grid placement does: the cells each covers, its pivot, the rotations its shape needs and the tags its cells and neighbours must have.

```sh
kiln footprint barn.glb farmhouse.glb -o footprints.yaml -forbids water -preview footprints.png
kiln footprint tower.glb -lattice hex -hex flat -cell 2 -height-min 0.5 -rotations all -o hex.yaml
kiln footprint -sprite -sprite-cell 16 -sprite-base 32 sprites/well.png sprites/shed.png -o farm.yaml -requires soil
```

- A model or scene is seen from above with X as placement's column (q on the hex lattice) and Z as its row (r), as `gridmapterrain` lays cells, `-cell` apart. A cell is covered when the silhouette covers at least `-coverage` (0.5) of its area. Faces seen edge-on cover nothing but close outlines, and `-fill-holes` (on) covers the inside of walls that stand on no floor. `-height-min` counts only what lies within that height of the model's lowest point, so a roof overhang or a balcony covers no cell.
- Square cells centre on the model's origin, where placement stands an object, and `-align corner` puts the origin on a corner instead, for a model an even number of cells across. Hex cells are axial, `-hex pointy` (rows along X, a tilemap staggered on y) or `flat`.
- `-pivot origin` (the default) is the cell under the model's origin; `center` and `bottom-center` (of the front row, largest Z) take a covered cell. A pivot on no covered cell widens the mask to hold it, with `footprint-pivot-outside` info. `-json` gives `originOffset`, where the origin lies from the pivot cell's centre.
- `-rotations auto` keeps a rotation only when its turned shape and door fronts differ, up to a shift, from every earlier one's: a square needs none, a rectangle 0 and 1, an L all four. `all`, `none` or a list such as `0,2` sets them.
- `-requires`, `-forbids` and `-adjacent` apply to every footprint; `-tags` adds lists per footprint from YAML such as `barn: {forbids: [water]}`.
- Nodes `-doors` names (by default `door`, `door_*`, `entrance*` and the `socket_door*` and `socket_entrance*` sockets `kiln socket` adds) are doors: `-json` gives the covered cell nearest each and the free cell next to it nearest the door moved a quarter cell along its +Z, relative to the pivot. Each front is an entrance of the footprint (`entrances`, by mask cell) whose own cell must have `-door-tag` (`road`), so placement refuses a building turned with its back to the road even when a road runs along another side; with an empty `-door-tag` the entrances ask nothing and only mark the cells, which `placement.Grid.Entrances` turns with a placed building.
- `-sprite` reads PNGs, where a pixel at least half opaque counts, with cells `-sprite-cell` pixels across from the left edge and rows ending at the bottom; `-sprite-base` counts only the bottom rows of pixels, the base of a side or three-quarter view sprite. Its origin is the bottom centre.
- `-o` merges into the document already there, keeping other footprints and replacing those of the same names, sorted by name and validated by placement; without `-o` the document is printed. A run with an error writes none. Errors are `footprint-empty` and `footprint-too-large` (over placement's 64 cells across), and a door with no free cell next to it warns `footprint-door-enclosed`.
- `-preview` draws each footprint's cells in green over the silhouette, overhangs left out by `-height-min` faint, each door's cell outlined and the cell in front filled in orange, and the pivot as a magenta dot.

### RTS and fog grids

`kiln rtsmap` samples a level into the NSGo Game `rts.Map` an RTS or tactics game runs on: walkable and buildable cells, cliff levels and ramps, start and resource locations and the cells that block vision, from the same geometry the game renders.

```sh
kiln rtsmap arena.glb -o out/maps
kiln rtsmap arena.scene.yaml -terrain "ground,plateau*" -cell 2 -navmesh out/arena.navmesh.json -o out/maps -name arena
```

- The level is seen from above with X as the column and Z as the row, `-cell` wide, on a grid aligned to multiples of `-cell` around the level and its markers. Each cell casts `-samples` by `-samples` vertical rays: the ground is the lowest upward face a ray meets, and anything between `-obstacle-height` and `-agent-height` above it is an obstacle, so a crate or a wall blocks its cells and a closed tree canopy or bridge does not. An upward face with no downward face under it, such as a bridge deck modelled as one quad, counts as solid down to the ground and blocks its cells. Faces close to vertical, such as a fence modelled as one quad, are clipped to each cell so no ray has to hit them; one lying on a cell boundary blocks the cell behind it, the side its normal points away from. A grid stays within 2^20 cells and 2^24 rays, and 127 cliff levels; raise `-level-height` for ground that rises more.
- `-terrain` names the objects that are the ground: their highest upward face is the ground and every other object stands on it, so a plateau built as a box becomes a cliff level instead of an obstacle.
- Ground steeper than `-walk-slope` (40°) is a cliff, as is a rise between neighbouring rays taller than `-step` and steeper than `-walk-slope`; the cliff is the cell on the higher side. Walkable ground steeper than `-build-slope` (12°) is not buildable, and stairs are walkable but not buildable. Each cell's cliff level is its mean ground height above the lowest cell's in `-level-height` steps.
- An obstacle reaching `-blocker-height` above the ground blocks vision. `-navmesh` takes a `kiln navmesh -o` file and keeps a cell walkable only when its centre lies on the navigation mesh.
- Nodes `-starts` names (`start`, `start_*`, `player_start*` and the like) are start locations and those `-resources` names (`resource`, `resource_*` and the like) resource locations; a matching node's children are not searched. A start in a cell that is not walkable warns `rtsmap-start-blocked`.
- `-o` gets `<name>.rts.yaml`, an NSGo Game `rts.Map` a game reads with `rts.ParseMap`: `cellSize` and `origin` from the grid, with world X and Z as the map's x and y; each cell walkable, buildable, vision blocker or cliff; its cliff level, at most 127; start locations and resource sites (of kind `resource`) at their markers, a repeated name taking a suffix `_2`, `_3` and so on. A walkable cell next to a walkable cell one level away is a ramp, since `Map.Grid()` moves between levels only through ramps; walkable neighbours more than one level apart cannot be crossed and warn `rtsmap-steep-step`. `Map.Grid()` drives flow fields and crowds, and `Map.Fog()`, `CanBuildRect` and `PlacementTerrain` the rest. The ground height of level 0 and the height of a level, which `rts.Map` has no field for, are `baseHeight` and `levelHeight` in the `-json` report.
- `-tiled` also writes `<name>.tmj`, an NSGo Game Tiled map with one tile per cell in world units, for a game that builds its own `pathfind.Grid` from `FlagsAt(col, row)&tilemap.TileSolid == 0`: the `pathing` layer's tile flags are blocked (`tilemap.TileSolid`), buildable (`1<<2`), vision blocker (`1<<3`), cliff (`1<<4`) and obstacle (`1<<5`), also as bool tile properties; the `levels` layer's tiles have an int `level` property; the `markers` object layer has a point per marker with `col`, `row` and `height`; and the map's `cell`, `origin_x`, `origin_z`, `base_height` and `level_height` properties hold what Tiled leaves out, its `Origin` to be set from `origin_x` and `origin_z`.
- `<name>.fog.json` is the `fog.Fog` snapshot the map's `Map.Fog()` gives, which `json.Unmarshal` reads back. `<name>.minimap.png` draws the grid `-minimap-cell` pixels a cell, at most 2^26 pixels in all, row 0 at the top: ground brighter on each higher level and yellowed where unbuildable, cliffs brown, obstacles grey, vision blockers dark, a line where the level changes, each start a disc in its player's colour and each resource a gold one.
- Output is deterministic; there is no GPU path.

### Playtest heatmaps

`kiln heatmap level.glb -events playtest.csv -type death,idle -radius 1.5 -paths -summary out/heat.json -o out/heat.png` draws where players died, idled or picked things up over the level's `kiln minimap`, as Unity Analytics and GameAnalytics heatmaps do. A game records the log with NSGo Game's `sessionstats.EventLog`, whose JSON Lines it reads as they are, or writes one of its own.

```csv
x,y,z,type,session,t
12.4,0,-3.1,death,p07,184.2
6.0,0,8.5,idle,p07,96.0
```

- The log is CSV with a header row or JSON Lines of objects. Each row has `x`, `y` and `z` in Kiln world metres (Y up; on the minimap +X points right and +Z down) and optionally `type` (default `event`), `session` and `t`; other columns and keys are ignored, and CSV lines starting with `#` are comments. `-axes` names the source axis behind Kiln's X, Y and Z: `x,z,-y` reads a right-handed Z-up export such as Blender's and `x,z,y` Unreal's, whose centimetres `-scale 0.01` turns into metres. A malformed row fails the run with an error at its file and line, so no event goes uncounted.
- The input is a level or scene, whose minimap is baked with `-size`, `-padding` and `-style` as `kiln minimap` bakes it by default, or an existing minimap image with its `-meta` file, which is drawn on without baking it again. Either way each event lands on the pixel the minimap's `worldToPixel` gives it, and the legend strip goes below the map so the map's pixels keep their coordinates.
- `-radius` spreads each event as a Gaussian of that standard deviation in metres, cut off at three and renormalized so every event on the map adds exactly one; `-cell` counts events in square cells aligned to the minimap's origin instead. `-normalize per-type` colours each type against its own peak and `global` against the highest peak of all types.
- `-layers combined` draws every type on one image, each through its own `kiln texgradientmap` ramp (fire, ice, toxic and so on, or `-ramp`), and `per-type` writes `<out>-<type>.png` for each, in `thermal`. `-paths` draws each session's trajectory through all its rows that have a `t`, whatever their type.
- `-summary` and `-json` list each type's events, those off the map, its peak in events per square metre and its `-top` hotspots: separated peaks with their world position, the mean height of the events near them, their minimap pixel and how many events lie within twice the radius or in the cell. Output is deterministic; there is no GPU path.

### Culling what the player never sees

`kiln mesh level.scene.yaml -visible-from playbounds -o out/level.glb` removes the triangles no place the player reaches shows: the backs of buildings at a level's edge, the insides of sealed rooms, roofs above every eye and undersides. `kiln hlod` and `kiln lodgen` take the same flags and cull each proxy, or the model before LOD0, so their triangle budgets go to what is seen.

- Each viewpoint renders a cube map of triangle IDs on the CPU, `-visible-res` pixels a face, and a triangle stays when it covers `-visible-min-pixels` of one from any viewpoint; one smaller than a pixel counts one where its centre is not hidden. A face hides what lies behind it unless its material is blended, cut out or transmissive, and the back of a single-sided face neither shows nor hides.
- `playbounds` stands on the floors `kiln playbounds` finds the player reaches from the largest region, so a room without a way in is never seen from; `navmesh` stands on every floor. Both sample every `-visible-spacing` metres at each of `-visible-eyes`. `cameras` takes the scene's cameras at rest, and points come inline or from a file. `ground:<y>` removes the faces turned down at or below the plane.
- Viewpoints and pixels are samples, so a face seen only between them can go; `-visible-grow 1` also keeps the ring of triangles around everything kept.
- `-json` reports the viewpoints, the kept and removed triangles and the removed area in square metres, under `cleanup.visible` for `kiln mesh`, `visible` for `kiln lodgen` and each `kiln hlod` cell. When no viewpoint sees anything, the model stays as it was (`visible-none-seen`).
- Removing faces opens the surface, so cull a final mesh rather than one that is rigged next, and add an animated camera's path as points, since only rest poses count.

### Level acoustics

`kiln acoustics level.scene.yaml -engine steamaudio,wwise,godot,unity,unreal,nsgo -out-dir out/audio` prepares a level for game audio middleware: an acoustic mesh with per-band materials, each room's volume, surfaces and reverberation time, a reverb zone per room and a portal per doorway.

- The acoustic mesh is the level's static geometry, chosen as `kiln navcollide` chooses it, with pieces under `-drop-smaller-than` dropped and the rest simplified within `-max-error`. Each triangle keeps one material.
- Materials take the absorption (low below 800 Hz, mid to 8 kHz, high above), scattering and transmission of [Steam Audio's built-in materials](https://github.com/ValveSoftware/steam-audio/tree/master/unity/src/project/SteamAudioUnity/Assets/Plugins/SteamAudio/Resources/Materials). The preset comes from the material's `kiln surfacetype` surface, or the surface its name reads as. Brick and plaster come from name words, and `-material-map` globs override everything. Steam Audio has no soil, snow or water material, so loose ground counts as gravel, snow as carpet, and water and ice as ceramic. These are generic values for an approximate result, not measurements of your assets.
- Rooms and doorways come from the same voxel analysis as `kiln portal`. Every piece of surface facing a room adds its area and absorption to that room. The volume is what the surfaces and doorways enclose. A doorway counts as an opening that absorbs all sound reaching it. RT60 uses Sabine's formula (0.161 V/A), or Eyring's when the mean mid-band absorption is 0.2 or more. Air absorption is not included, so large rooms come out long in the high band.
- Rooms exist only where geometry closes off the air. An outdoor or roofless level has no rooms. So does a building whose only way out is an open door: its air connects to the outside. A doorway is an opening between `-min-portal-width` and `-max-portal-width` wide inside a wall that spans a voxel column. Thick walls always qualify. A paper-thin partition that falls exactly on a voxel boundary at `-cell-size` produces no doorway, and its rooms merge into one. Each portal's size is measured in the doorway's plane.
- Reverb zones are each room's bounding box. A room that is not a box, such as an L shape, spills into its neighbours' boxes. Every engine position is in its importer's axes, as in `kiln navmesh`.
- `steamaudio` writes the mesh as OBJ, one group per material, plus a JSON of the materials using the field names of Steam Audio's material assets. In the engine you import the mesh (the OBJ or `<level>.acoustics.glb`), add Steam Audio Geometry, create a Steam Audio Material from each JSON entry and assign it by name. Kiln writes no plugin assets, and Steam Audio's own simulation does the rest.
- `wwise` writes AkRoom boxes and AkPortal volumes (front room = the room the normal points into), each room's RT60, its mid-band decay and high/mid ratio, a transmission loss of 1 minus its walls' mean transmission, and a suggested aux bus by RT60. You create those aux busses with a RoomVerb in the Wwise project, then place the rooms and portals through the Unity or Unreal integration.
- `godot` writes an `Area3D` reverb zone per room and an `AudioBusLayout` with one reverb bus per room. Godot's reverb is Freeverb, which has no RT60 setting. `room_size` is set to the comb feedback that decays 60 dB in the room's mid RT60. That feedback only spans about 0.6 to 10.7 s, so shorter rooms get `room_size` 0. `damping` is set to the high/mid RT60 ratio because in Godot's code damping raises the low-pass corner. Load the layout as the project's bus layout.
- `unity` writes `AudioReverbZone` settings and an editor menu command that adds them. Unity's zones are spheres: inside the box's inscribed sphere the reverb is full, and it fades out to the sphere around the box. `unreal` writes a script that makes a `ReverbEffect` per room and places an `AudioVolume` that applies it. Unity and Unreal get decay time, HF ratio, the first reflection after the room's shortest crossing and the late reverb after its mean free path. Portals carry no data in Godot, Unity or Unreal, since none of them have portals.
- `nsgo` adds an NSGo Game `soundZone` per room to the level scene itself, as Wwise's AkRoom, Unity's `AudioReverbZone` and Godot's `Area3D` reverb bus do. Each zone is the room's box grown over its doorways, so neighbouring zones overlap in every doorway and a listener walking through never falls between them. The zones are the children of one object tagged `kiln-acoustics`, which a rerun replaces. `-engine nsgo` also writes `<level>.soundzones.png`, a top-down picture of the zones.
  - `bus` is `effects` in every zone, and the scene's `soundZoneDefaultBus` is `effects` too, as Wwise's outdoors room is the default. NSGo Game's `SoundScene3D.Update` drives a zone's sends from the zone's own `bus` and fades every bus but the default to 0 outside all zones, so sounds stay audible, dry, outside the rooms. A scene whose `soundZoneDefaultBus` is another bus fails the run.
  - `sendBus` is the reverb bus of the room's class, which `kiln audiopack -buses -acoustics` writes from the same report. If all the rooms are in one class (small up to 0.5 s mid RT60, medium up to 1.2 s, large beyond), it is `reverb`. Otherwise it is `reverb_small`, `reverb_medium` or `reverb_large`.
  - `reverbSend` sets how much of a sound's level at the listener goes to the reverb. It makes that bus's fully wet reverb return the energy of Sabine's diffuse field, 16π r² RT60 / (0.161 V), relative to the direct sound of a source `-send-distance` metres away. The reverb's energy is measured by running NSGo Game's reverb on an impulse. By default the distance is the one at which the most reverberant room's send reaches 1, so the rooms keep their physical ratios. Beyond 1 a send is clamped and `sendClamped` is set.
  - `fade` is the time to walk through a doorway, its depth (two `-cell-size` voxels) at `-listener-speed` (1.4 m/s). A room without a doorway switches at once. NSGo Game crossfades over the fade of the zone being entered. `priority` lets the smaller room win where zones overlap.
  - `-buses audio.yaml` checks the zones against an `audiopack -buses` file and levels the sends against its reverbs. The sends reach only a `SoftwareMixer` set as the scene's `Software`, with the file applied by `ConfigureSoftwareMixer`, since `sound.Mixer` has no sends. The JSON's `soundZones` lists every zone, the reverb buses and the send distance.
  - The checks are `acoustics-zone-overlap`, `acoustics-send-bus-undefined` and `acoustics-rt60-range`. `acoustics-zone-overlap` reports two room zones that overlap beyond a doorway margin with different sends. `acoustics-send-bus-undefined` reports a send bus the `-buses` file lacks or gives no reverb. `acoustics-rt60-range` reports a room whose RT60 the reverb cannot reach.
- `-ir out/ir` also writes a convolution reverb impulse response per room, `<level>.<room>.ir.wav`, to load into a convolution reverb such as Unreal's or Wwise Convolution Reverb. It starts with the direct sound. Early reflections follow from image sources in the room's box up to `-ir-order` (default 10), each filtered by the materials and doorways on the walls it bounces off. From the mixing time, the arrival of the first reflection above that order, a noise tail takes over whose low, mid and high bands decay at the room's RT60. The tail starts at the level the image sources' density predicts. The source and listener sit at fixed points in the box, apart and off its centre. The file is stereo with decorrelated tails (`-ir-channels 1` for mono), 24-bit at 48 kHz (`-ir-bits 16`, `-ir-rate`), normalized to a -1 dBFS peak and lasts 1.5 times the longest band RT60, at most 10 s (`-ir-seconds`). `-seed` changes the noise; the same flags write the same bytes. The JSON's `ir` on each room gives the file, the walls' absorption and the RT60 measured back from the WAV by Schroeder integration (T20 of the late tail in octaves at 250 Hz, 2.5 kHz and 11 kHz), to compare with the room's `rt60`. The engine files name each room's file relative to `-out-dir`: Wwise and Unity JSON as `impulseResponse`, Godot as `kiln_impulse_response` metadata (Godot has no convolution reverb), and the Unreal script imports it as a sound wave `IR_<volume>` to make a Convolution Reverb submix effect's Impulse Response asset from. In NSGo Game a bus plays it through a `convolution: {ir: <path from the project root>, wet: 1}` effect in `game.yaml`'s `audio.buses`. The image sources treat a room that is not a box, such as an L shape, as its bounding box.
- `<level>.acoustics-debug.glb` shows each room's box coloured by mid RT60 (blue 0.2 s, green about 1 s, red 5 s or more) and the portals in magenta over the acoustic mesh. `<level>.acoustics.json` has the full analysis. The engine scripts have not been run in an editor by Kiln's tests, so check the result in the engine.

### Ambient soundscapes

`kiln soundscape level.scene.yaml -write-scene` places a level's ambient sound emitters as Unreal's ambient sound actors and Wwise's room tones are placed: a looping bed in every room and point emitters on the sources the level's names and materials reveal.

- Rooms are `kiln acoustics`' rooms, found with the same `-cell-size`, `-min-portal-width` and `-max-portal-width`. Each room's bed sits at the centre of its air, picks its sound by the room's volume, plays at full volume within half the room's narrower horizontal extent and fades out `margin` beyond its corners. A level with no enclosed rooms gets one `outdoor` bed over all its geometry instead.
- Point sources come from rules. Each rule matches object ids or names (`objects` globs), material names (`materials` globs) or `kiln surfacetype` surfaces (`surfaces`, read from the material's name when it has no tag). A triangle or an empty object such as a torch light goes to the first rule that matches it. The built-in rules find water, fire, lamps, machinery and foliage. `-print-rules` prints them as a starting point for a `-rules` file, whose keys `kiln spec soundscape` lists.
- A rule's emitters stay at least its `spacing` apart, so a river gets one every few metres and two torches on one wall share an emitter. Each emitter sits at the area-weighted centre of the sources nearest to it, unless that would break the spacing, and lists those sources. `max` keeps a rule's largest emitters, such as on a lawn, and warns about the rest.
- `-write-scene` writes every emitter as an autoplaying, looping NSGo Game `sound` emitter, with `near`, `far`, `volume` and `bus` from the rule. The emitters are the children of one object tagged `kiln-soundscape`, which a rerun replaces. Each emitter carries a `soundscape-<category>` group and its kind, rule and room as properties. Sound paths are those the rules name. Kiln writes no audio, so add the `.sound.yaml` files or point the rules at your own.

### Game audio prep

`kiln audiopack` conditions sound effects and music as Wwise and FMOD do on import, and packs them into audio sprites as the `audiosprite` tool does for web and mobile games. It takes `.wav` and `.ogg` files or directories of them and writes 16-bit WAV.

```sh
kiln audiopack sfx/ -lufs -16 -true-peak -1 -trim -60dB -mono -rate 44100 -o out/sfx
kiln audiopack ambience/rain.wav -loop crossfade:50ms -lufs -20 -o out/loops
kiln audiopack out/sfx out/loops/rain.wav -sprite web/sfx.wav -gap 0.25s -json
kiln audiopack raw/sfx -lufs -16 -o audio/sfx -captions -captions-table sfx.captions.csv -captions-merge strings.csv
kiln audiopack raw/music raw/sfx raw/vo -lufs -16 -o audio -captions -buses audio.yaml -acoustics out/level.acoustics.json
```

- Steps run in a fixed order: `-mono` mixes stereo to the mean of both channels, `-rate` resamples, `-trim` cuts silence, `-loop` makes the loop, `-lufs` sets the gain, and the result is dithered to 16 bits. Clips that no step changes, such as finished clips given only `-sprite`, are copied sample for sample.
- `-lufs` measures integrated loudness as ITU-R BS.1770-4 and EBU R128 do: K-weighted, in 400 ms blocks overlapping by 75%, gated at -70 LUFS and 10 LU below the ungated level. A clip shorter than 400 ms is measured as one block. The gain moves that loudness to the target. `-true-peak` (default -1 with `-lufs`) caps the peak measured at 4x oversampling. Where the gain alone would pass it, a look-ahead limiter (5 ms attack, 80 ms release) takes the peaks down. More gain then makes up the loudness the limiter took. The report's `limited`, `limiterReductionDB` and `notes` show when this happened.
- `-trim -60dB` removes the leading and trailing frames below that level on every channel and keeps `-preroll` (10 ms) before the first loud frame. Each cut then moves, within 10 ms, to the nearest zero crossing of the channel sum, so a clip starts and ends near zero without a click. `trimmedStartMs` and `trimmedEndMs` report the cuts.
- `-loop crossfade:50ms` folds the last 50 ms into the first with an equal-power crossfade, so the loop covers the whole clip. The loop end is a zero crossing whose slope matches the head's, chosen within 10 ms of where the crossfade begins by how closely the audio after it matches the head. `-loop auto` picks the crossfade length (an eighth of the clip, within 10 to 250 ms). It also chooses the end within one crossfade length by correlation with the head. The loop points go into the WAV's `smpl` chunk and into the report's `loop`. Its seam values give the jump at the loop point before and after, measured as how far the samples around the seam are from a straight-line continuation. `seamTypicalDB` gives the same measure across the whole clip for comparison. Without `-loop`, an input's own `smpl` loop is kept, moved by the trim and scaled by the rate.
- `-rate` uses a polyphase Kaiser-windowed sinc filter, cut off at 93% of the lower Nyquist frequency so nothing above it aliases. Dither is triangular (TPDF), 1 LSB peak, seeded from the clip's name, so output is identical across runs and does not depend on which other clips are processed.
- `-sprite web/sfx.wav` concatenates the processed clips, in argument order with each directory's files sorted by name, with `-gap` of digital silence between them. Beside the sprite it writes `sfx.howler.json`, options for `new Howl(...)`, and `sfx.phaser.json` for Phaser 3's `load.audioSprite`. It also writes `sfx.json`, Kiln's manifest with exact frame offsets and each clip's loop points. Every clip must have the same sample rate and channel count, so pass `-rate` and `-mono` when they differ. Howler and Phaser loop only whole clips, which is what `-loop` produces. A partial loop kept from an input appears only in `sfx.json`.
- `-captions` writes the sound-effect captions that accessibility guidelines such as Xbox Accessibility Guideline 104 ask for. Beside each clip in `-o` it writes an NSGo Game `<name>.sound.yaml` whose `caption` holds a string table `key`, a `kind` (`sfx`, `important`, `music` or `chatter`) and a `minInterval` that keeps a repeated sound from flooding the captions. Its variant is the clip's path relative to `-captions-root` (the current directory). Of a `.sound.yaml` already there, only the `caption` changes, and a caption a writer put in it is kept. The English text goes into `captions.en.yaml`, an NSGo Game l10n string table.
- Captions come from `-captions-table`, a CSV or YAML file mapping clip names or globs to `text`, and optionally `kind`, `minInterval` and `key` (`kiln spec captions`). An exact name wins over globs, and the first matching glob over later ones. Without a `key`, the key is `captions.` and the text as a slug, so variants with one text share a translation and a repeat interval.
- A clip the table misses gets a derived caption unless `-captions-derive=false` is set, and each is reported as `caption-derived` for a writer to review. Keywords in the file name pick the text (`footstep_03` gives `[footsteps]`, `door_creak` gives `[door creaks]`), and otherwise the name's words are put in brackets. A rule's kind is used, or `important` for a one-shot of at most 2 s and at least -12 LUFS, or `sfx`. `minInterval` is the loop's length (at least 1 s) for a loop, and otherwise twice the clip's length within 0.5 to 3 s.
- `-captions-merge strings.csv` adds the text to a `kiln localize` CSV string table under `en`, so captions translate like other strings. Table captions replace the text there. A derived caption only fills a missing string and takes a writer's text when there is one. A `.po` or XLIFF table cannot be merged, since rewriting those would lose what they hold beyond keys and strings.
- The checks are `caption-missing`, `caption-derived`, `caption-too-long`, `caption-loop-interval`, `caption-duplicate-key` and `caption-unused`. `caption-too-long` reads at `-captions-wpm` words per minute. The default of 160 is the low end of the BBC Subtitle Guidelines' 160 to 180. A loop has no reading limit.
- NSGo Game captions every play of a `.sound.yaml` it makes: animation clip sound keys, scene sound emitters and the cues `Sound.LoadCue` builds. The game loads `captions.en.yaml` with `Catalog.LoadYAML` and calls `a11y.BindSoundCaptions` to show them.
- `-buses audio.yaml` lays out mixer buses as FMOD and Wwise mixer buses and Unity AudioMixer groups do. It writes the `audio` section of an NSGo Game `game.yaml`, which `File.ConfigureMixer` applies: a bus's `volume`, its `effects` and the `duck` rules. NSGo Game's standalone `busLayout` resource holds only effect chains and leaves volumes to the player, so Kiln does not write one. Replace `game.yaml`'s `audio` section with the file's. Kiln checks it with NSGo Game's own `game.yaml` parser before writing it.
- Each clip's group comes from a word of its folder or the folder above, the nearer first, or else from the first word of its file name. `music`, `mus`, `bgm`, `ost`, `score`, `stinger` and `jingle` give `music`. `sfx`, `fx`, `se`, `effects` and `foley` give `effects`, the bus NSGo Game plays a `.sound.yaml` without a `bus` on. `voice`, `vo`, `vox`, `dialogue`, `dialog`, `dlg`, `speech`, `bark` and `narration` give `voice`. `ambience`, `ambient`, `amb`, `atmos` and `roomtone` give `ambience`, and `ui`, `gui`, `hud`, `menu` and `frontend` give `ui`. So `raw/vo/intro.wav` and `raw/vo_intro.wav` are both voice, and `sfx/amb_rain.wav` stays an effect. The report's `bus` and `busRule` give each clip's bus and why.
- A bus's volume, a linear gain, places its group at a fixed level under voice: effects at -3 LU, UI at -6, music at -8 and ambience at -12. A group's loudness is the median of its clips' loudness after processing, leaving out silent clips. The bus that needs the most gain gets 1, since NSGo Game volumes stop at 1, and the rest are lowered from there. The player's own volume settings still win at runtime.
- When there is a voice bus, music is ducked under it by 9 dB (`amount: 0.645`) and ambience by 6 dB (`amount: 0.499`), with a 200 ms attack and an 800 ms release.
- `-acoustics` reads a `kiln acoustics` report and adds the auxiliary reverb buses that the sound zones of `kiln acoustics -engine nsgo` send to. If all rooms are in one class, there is one bus, `reverb`, NSGo Game's default send bus. Otherwise there is one bus per room class, `reverb_small`, `reverb_medium` and `reverb_large`, each fitted to its largest room. `-acoustics-room` instead fits one `reverb` bus to the room it names. Each bus's reverb is fully wet (`wet: 1`), so the bus returns only reverb, and the zones' sends set how much. The effects bus gets no reverb of its own. The fit runs at 48 kHz, the `SoftwareMixer`'s rate. `roomSize` makes the reverb's comb filters fall 60 dB in the room's mid-band RT60, and `damping` in its high-band RT60 above 8 kHz, using NSGo Game's own Freeverb constants. The reverb spans about 0.6 to 10.7 s. A room outside that range, or one losing its highs faster than full damping, is clamped and reported. The report's `reverbs` give each bus's rooms and `fit.decay`, the low, mid and high band decay of the written parameters.
- With `-o`, `-buses` sets the `bus` of each clip's `<name>.sound.yaml` there, the one `-captions` writes or one already in `-o`, and keeps its other keys.
- NSGo Game's buses are flat mixer groups under the master volume, with no sub-buses, so a game wanting FMOD's group hierarchy has to scale its buses in code.
- The checks are `audio-bus-unassigned` for a clip in no group, `audio-bus-spread` for a group spanning more than 6 LU, which one volume cannot even out, and `audio-bus-no-duck` for a voice bus with no music or ambience to duck. `audio-bus-effect-range` reports a reverb bus parameter clamped to the runtime's range.
- `-import-sidecar nsgo` writes each WAV's NSGo Game import sidecar with its rate, channels, loop and level ([Game import sidecars](#game-import-sidecars)).
- Input is WAV, 8, 16, 24 or 32-bit PCM or 32 or 64-bit float, or Ogg Vorbis, which NSGo Game decodes; MP3 is not read. A clip of more than two channels is folded down to stereo first (to mono with `-mono`), 5.1 and 7.1 with the ITU-R BS.775 gains and scaled back if the fold would clip, as NSGo Game folds an Ogg Vorbis file, and loudness is measured on the fold.

### Retro sound effects

`kiln sfx` synthesizes pickup, laser, explosion, powerup, hit, jump and blip sounds as sfxr, bfxr and jsfxr do for game jams and prototypes. The synthesizer is a port of DrPetter's sfxr (MIT). Every WAV gets a params file beside it that renders the same bytes again.

```sh
kiln sfx laser -seed 7 -variants 5 -o sfx
kiln sfx coin -variants 4 -lufs -16 -sprite web/coins.wav -o sfx
kiln sfx sfx/laser-3.json -bits 8 -rate 22050 -o sfx/retro
kiln sfx mutate sfx/laser-3.json -mutate 0.1 -o sfx
```

- The presets are sfxr's buttons: `pickup` (or `coin`), `laser` (`shoot`), `explosion`, `powerup`, `hit` (`hurt`), `jump`, `blip` (`select`) and `random`. Each one draws its parameters from `-seed` (default 1), so the same seed writes the same bytes.
- `-variants 5` writes `laser-1` to `laser-5`. The first is the preset's draw itself and the rest are mutations of it, each seeded by `-seed` and its number. A mutation moves each parameter, with even odds, by up to `-mutate` (sfxr's 0.05) either way. It leaves the wave, minimum frequency and volume alone, and keeps the start above the minimum frequency. `mutate <params.json>` writes one mutation of a sound, named `<params>-mutant`.
- A params file holds the sample rate, bit depth, the `-lufs` target if any, and every synthesizer parameter, each a slider value of 0 to 1 or -1 to 1. These are the wave (`square`, `sawtooth`, `sine` or `noise`), the envelope (`attack`, `sustain`, `punch`, `decay`), the pitch (`frequency`, `minFrequency`, `slide`, `deltaSlide`), vibrato, arpeggio, duty and duty sweep, repeat, phaser, low-pass with resonance and sweep, high-pass with sweep, `volume` and `noiseSeed`. Unknown or missing keys are errors. Edit a file and render it, or pass `-rate`, `-bits` or `-lufs` to override its output settings.
- Sound is synthesized at 44.1 kHz with 8x supersampling. `-rate` resamples it with `kiln audiopack`'s band-limited filter, and `-lufs` normalizes it as `kiln audiopack -lufs` does, under a -1 dBTP true-peak ceiling. The result is dithered to 16 bits. With `-bits 8` it is dithered again to unsigned 8-bit PCM. The dither is seeded from the sound's noise seed.
- With more than one variant, `<name>.sound.yaml` beside them is an NSGo Game sound cue: one sound a game plays by name, picking an equally weighted variant at random each time but never the last one (`mode: randomNoRepeat`), at a random pitch (playback rate) and volume (linear gain) from the preset's ranges. `hit` varies most, like footsteps (pitch 0.92 to 1.08, volume 0.8 to 1); `explosion` is noise, so a wide pitch spread (0.9 to 1.1) reads as a different blast; `laser` sits between; the tonal `pickup`, `jump` and `powerup` vary by 2 to 4 percent; and the menu `blip` by 1 percent at full volume. The preset also sets how many plays may sound at once, from 2 for `jump`, `powerup` and `blip` up to 6 for `hit` and `laser`. The cue's `limit` holds that number across all its variants, as NSGo Game counts it. Variant paths are relative to the project root, the nearest directory at or above `-o` holding `game.yaml`, else `-o` itself, which the run notes. `-spatial 1,25` adds a 3D falloff, full volume within 1 unit and inverse falloff to silence at 25. `-cue=false` skips the file. A rerun rewrites it, so keep hand edits such as a `bus` or `caption` in a copy.
- `-sprite web/coins.wav` packs the sounds, with `-gap` of silence between them, into one WAV with the Howler.js, Phaser and Kiln JSON that `kiln audiopack -sprite` writes.
- `-json` reports each file's duration, start pitch, sample peak, true peak, loudness and params path.
- `-import-sidecar nsgo` writes each WAV's NSGo Game import sidecar, as `kiln audiopack` does ([Game import sidecars](#game-import-sidecars)).

### Rumble and haptics from sound

`kiln rumble` derives controller rumble and phone haptics from sound effects, as Core Haptics export tools such as Haptrix, Nice Vibrations and Wwise motion do, so a hit or explosion rumbles the way it sounds without keying it by hand.

```sh
kiln rumble sfx/explosion.wav -preview out/explosion.png -o rumble
kiln rumble sfx/ -go game/rumble/patterns.go -go-package rumble -o rumble
kiln rumble web/sfx.json -format ahap -o ios/Haptics
kiln rumble sfx/hit.json -format unity -gain 0.8 -gamma 0.7 -o Assets/Haptics
```

- Input is a WAV, a directory of them (in name order), a `kiln sfx` params file, rendered as `kiln sfx` renders it, or the `<sprite>.json` manifest of `kiln audiopack -sprite` or `kiln sfx -sprite`, split into its clips. A sprite WAV met in a directory is split the same way when its manifest sits beside it.
- The sound is mixed to mono and split at `-crossover` (150 Hz) by fourth-order Linkwitz-Riley filters. The low band drives the heavy motor and the high band the light one. Each band's envelope is the RMS over 10 ms, a point a millisecond, with a 2 ms attack and 40 ms release. Each band is normalized to its own peak, or to 12 dB below the louder band's peak when it is quieter than that, so a minor band stays minor. A strength is then raised to `-gamma`, multiplied by `-gain`, capped at 1 and turned off below `-threshold` (0.05).
- A transient is where the 5 ms level at least doubles the mean of the 30 ms before it, at least 50 ms after the previous one. Its strength is the peak in the next 10 ms and its sharpness the high band's share of the level there.
- Steps are `-step-ms` (50) long, NSGo Game's mobile pulse interval, and hold each motor's mean strength over the step, or its peak in a step with a transient so a click is not averaged away. Strengths are rounded to 0.01 and equal neighbours merge. The steps cover the whole sound, pauses included, up to `-max-ms` (10000). A silent sound gets no steps, and one pause as long as the sound in the NSGo Game pattern, which needs a step.
- `-format nsgo` (the default) writes `<name>.rumble.yaml`, an NSGo Game rumble pattern, `version: 1` and `steps: [{low, high, ms}]`, which `input.LoadRumblePatternFS` reads for `Haptics.PlayPattern`. NSGo Game plays at most a minute, so a longer pattern fails the run. `-go patterns.go` also writes every clip's steps as an `[]input.RumbleStep` variable, `<Name>Rumble`, to pass to `Haptics.PlayPattern(ExplosionRumble...)` without loading a file.
- `-format ahap` writes `<name>.ahap` for Apple Core Haptics. Each transient is a `HapticTransient` event. Each run of non-silent steps is a `HapticContinuous` event of intensity 1 and sharpness 0, with `HapticIntensityControl` and `HapticSharpnessControl` parameter curves through the steps. Curves are split every 16 control points.
- `-format unity` writes `<name>.haptic`, the Nice Vibrations (Lofelt) v1 format. The amplitude envelope follows the steps, each transient is an emphasis, and the frequency envelope is the high band's share.
- `-preview out.png` plots the waveform, each motor's steps under its continuous curve, and the transients. With several clips it writes `out-<name>.png` for each.
- Output is the same bytes on every run. `-json` reports each clip's length, step and transient counts and motor peaks.

### Rhythm game beat maps

`kiln audiobake -beatmap` exports a track's tempo map, as FMOD Studio and Wwise export one and as osu! and Beat Saber charting tools time a song. The map is an NSGo Game `pkg/rhythm` beat map: beat 0 on the first downbeat, a tempo per segment and the meter.

```sh
kiln audiobake -sound song.wav -beatmap out/song.beatmap.yaml -click out/song-click.wav
kiln audiobake -sound song.wav -beatmap out/song.beatmap.yaml -tempo-changes -notes out/song.notes.json -quantize 1/8 -json
kiln audiobake -sound song.wav -beatmap out/song.beatmap.yaml -chart out/song-easy.chart.yaml -quantize 1/8
kiln audiobake -sound song.wav -beatmap out/song.osu.txt -format osu
```

- The onsets are those of [animation from music](#animation-from-music). The tempo is the strongest autocorrelation of the smoothed spectral flux between `-min-bpm` (60) and `-max-bpm` (200), and the phase is the one that puts the most flux on the grid. Each onset then moves onto its attack, and a least-squares fit to the attacks sets the tempo and phase, so the beats of clean hits land within a millisecond. Narrow the range for a track that reads at double or half its tempo.
- The loudness just after each beat decides 3 or 4 beats to a bar and which beat starts a bar, when the downbeats are at least 20% louder than the other beats. Otherwise the map is 4/4 from the first beat and the report warns. Beats before the first downbeat, a pickup, are negative, and `firstBeat` in `-json` says where the music starts.
- `-tempo-changes` measures the tempo in 6 s windows 1.5 s apart. A new segment starts where the tempo changes by more than 3% and holds for two windows, on the beat of the old tempo where the two grids meet. Gradual tempo changes and meter changes are not detected.
- `-json` reports each segment's first beat, tempo and start, its `confidence`, the share of its onset strength within an eighth of a beat (at most 50 ms) of the grid, and how many of its beats an onset hits.
- `-notes` writes a marker on each onset at least `-note-strength` (0.3) of the strongest, with its time, beat, bar and beat in the bar. `-quantize 1/8` snaps them to eighth notes, a beat being a quarter note, and markers that snap together merge. Beat maps hold no notes, so the markers are a file of their own.
- `-chart out/song-easy.chart.yaml` also writes the markers as an NSGo Game `pkg/rhythm` chart naming the `-beatmap`, which must sit in the chart's directory or below it: a tap in lane 0 on each marker's beat, `id` and `name` from the file name (`song-easy`) and `level` 1, for a charter to spread over lanes and rename. A pickup's markers before beat 0 are left out with a warning, since a chart starts at beat 0.
- `-format osu` writes only the `[TimingPoints]` section of an osu! beatmap (file format v14): an uninherited point per tempo at a whole millisecond, with the meter, the default sample set and full volume. Paste it into the `.osu` file.
- `-click` writes the track at half level with a click on every beat, higher on downbeats, as a 16-bit WAV to check the grid by ear. Every output is the same bytes on every run.

### Engine loops by RPM

`kiln enginesound` synthesizes a vehicle's engine as a set of seamless loops at RPM steps, as the engine designers of FMOD and Wwise and REV-style loop sets do, so a game crossfades them by RPM instead of pitching one recording across the whole range.

```sh
kiln enginesound -style v8 -steps 8 -load both -o audio/engine
kiln enginesound -style motorbike -idle-rpm 1400 -max-rpm 10500 -seed 3 -o audio/bike
kiln enginesound -style inline4 -cylinders 6 -name inline6 -loop-ms 3000 -json -o audio/inline6
```

- The styles are `inline4`, `v8` (cross-plane, firing 1-8-4-3-6-5-7-2), `motorbike` (a 90-degree V-twin firing at 0 and 270 degrees), `electric` (a four-pole-pair motor with gear whine) and `prop-plane` (a nine-cylinder radial turning a three-blade propeller at half speed). `-cylinders` sets the count, the pole pairs for `electric`, and fires a count other than the preset's evenly. `-idle-rpm` and `-max-rpm` override the range.
- The `-steps` (8) RPM steps run from idle to max at equal pitch ratios, rounded to whole RPM. A four-stroke engine fires at rpm/60 x cylinders/2. Each loop aims at `-loop-ms` (2000) and holds a whole number of engine cycles in a whole number of samples, so it is built at an RPM a fraction away from its step, which the manifest records.
- Each firing is a combustion pulse with per-cylinder gain and random timing and strength. The pulses pass through the exhaust's resonances and a low-pass that opens with RPM, under band-limited intake noise and mechanical ticks that breathe with each firing. `-load on` (the default) is the open throttle, `off` the coasting engine with weaker, darker pulses and afterfire pops, and `both` writes the two sets.
- Every part is rendered and filtered around a circle of the loop's length, so the end flows into the start. Each loop starts at a rising zero crossing and carries a WAV `smpl` loop over all of its frames.
- One gain normalizes the whole set to a -1 dBFS peak, so the loops keep their relative loudness. The same flags and `-seed` write the same bytes.
- Output is 16-bit mono WAV at `-rate` (44100), `<name>-<load>-<rpm>.wav` with the RPM zero-padded to five digits, `<name>.engine.yaml` and `<name>.soundblend.yaml`. `-name` defaults to the style.
- The manifest is Kiln's own. It lists the engine, then each loop's file, load, step and exact RPM, frames, cycles, firings and firing frequency. It gives the RPM range each loop plays over with the playback rates at its ends, and the `crossfades` between neighbours of one load. Each crossfade spans the middle `-crossfade` (0.5) of the two steps' pitch interval around its geometric mean, with an equal-power curve.
- `<name>.soundblend.yaml` is the NSGo Game sound blend that `resource.ParseKilnEngine` makes of the manifest, for `sound.Mixer.Blend`: the off-load loops as its first set and the on-load loops as its second, so the crossfade parameter is the throttle, each loop at its exact RPM with pitch on. Its sources are relative to the project root, the nearest directory at or above `-o` holding `game.yaml`, else `-o` itself, which the run notes.
- A game plays each loop at rate rpm/<loop rpm>, as the blend does. NSGo's `Playback.SetRate` takes 0.5 to 2, and the command notes any loop whose range needs more; add steps for those.
- `-json` reports the manifest's contents and its path.

### Character voice babble

`kiln babble` gives dialogue a voice without voice actors, as the per-character blips and syllable babble of indie and retro dialogue boxes do: it synthesizes non-verbal speech for each line, timed to the reveal of NSGo Game's typewriter, and writes a cue file a game reveals the text by.

```sh
kiln babble -text "Hello there! Is this thing on?" -voice squeak -o audio/vo
kiln babble scene.txt -cast cast.yaml -o audio/vo
kiln babble intro.srt -voice robot -speed 24 -sprite -name intro -o audio/vo
```

<!-- kiln: cast.yaml -->
```yaml
speakers:
  Aiko: {voice: squeak, pitch: 720}
  Old Guard: {voice: deep, speed: 20}
  Unit 7: {voice: robot, mode: syllable, pitchVar: 7}
```

- The input is `-text`, a text file of one line per non-empty line, `.srt` or `.vtt` subtitles, or a `.yarn` dialogue script, whose spoken lines are voiced in source order through every branch while its choice options stay silent and `{expr}` interpolations are voiced as written. Lines may carry NSGo Game rich text markup such as `[b]`, `[pause=0.4]` and `[icon=coin]`.
- The voices are `squeak` (a high sine blip), `chirp` (a rising triangle chirp), `mumble` (soft syllables), `robot` (a buzzing square on whole semitones), `deep` (a low saw) and `whisper` (noise through vowel formants). `-pitch` (Hz), `-pitch-var` (semitones), `-formant` (a vowel formant scale, above 1 for a smaller head), `-wave` (`sine`, `square`, `triangle`, `saw` or `noise`) and `-mode` override the chosen voice.
- `-mode blip` plays a short blip per letter, digit or symbol, or on every `-every`-th one. `-mode syllable` splits words into syllables by vowel groups: one consonant between two starts the next syllable (ba-na-na), the first of two or more ends the one before (hel-lo), a final silent e joins its syllable (make), and a kana or hanzi is a syllable of its own. Each syllable sounds the formants of its vowel, after a plosive, sibilant or fricative noise burst for its first consonant.
- A letter or syllable's pitch and blip vowel come from its text and `-seed` alone, so the same word sounds the same wherever it appears. The last sound before `?` rises, before `!` rises a little louder, and before `.` falls.
- The typewriter reveals `-speed` (30) characters per second, with the pauses of `text.DefaultPunctuationPause` after `.`, `!`, `?`, `,`, `;` and `:` unless `-pauses none`. A sound starts as its first glyph appears and ends before the next one starts.
- In a cast file each speaker names a `voice` and may override `wave`, `mode`, `pitch`, `pitchVar`, `formant`, `speed` and `every`. A line starting with a cast speaker's `Name: ` is spoken in that voice without the prefix; other lines use the flags' voice.
- A subtitle's line reveals from its start, faster than `-speed` when that would not finish by the subtitle's end, and the cue records the subtitle's times.
- Each line is normalized to `-lufs` (-18, or 0 to keep the synthesized level) under a -1 dBTP ceiling and written as a 16-bit mono WAV at `-rate` (44100), `<name>-001.wav` and on, beside `<name>-001.cue.json`. `-sprite` writes one `<name>.wav` instead with `kiln audiopack`'s sprite offsets in `<name>.json`, `.howler.json` and `.phaser.json`. `-name` defaults to the input file's name, or `babble` for `-text`. The same input, flags and `-seed` write the same bytes.
- A cue lists the voice, the speed and pauses, the audio (with `spriteStart` in a sprite), every glyph's `index`, `text`, `reveal` time and the `blip` it starts, and every sound's glyphs, `start`, `end`, pitch and vowel, in seconds from the line's start. A `text.Typewriter` at the cue's `speed` with `DefaultPunctuationPause` reveals the same glyphs at the same times, and its `OnReveal` glyph indices are the cue's, so a game can either play the line's audio as the typewriter starts or reveal each glyph at its cue time.
- `-json` reports each line's files, voice, speed, glyph and sound counts, length and loudness.

### Chiptune game music

`kiln music` composes original, seeded, loopable game music in a retro chip style, as BeepBox songs and FamiTracker channel music sound, for jams, prototypes and placeholder tracks. Nothing is sampled or copied from existing songs: every note comes from a small rule set and `-seed`.

```sh
kiln music -mood heroic -o audio/music
kiln music -mood dungeon -bars 32 -intro-bars 2 -wave -midi -stems audio/stems -o audio/music
kiln music -mood boss -key G -scale harmonic-minor -bpm 180 -intro-bars 1 -split -name final -o audio/music
kiln music -adaptive -mood dungeon -levels explore,alert,fight -sync beat -asset-dir audio/music -o audio/music
```

- `-mood` picks the tempo, key, scale, progression style and instrumentation: `heroic` (D major, 144 bpm), `calm` (F major, 92), `tense` (E minor, 152), `dungeon` (A phrygian, 100), `boss` (C harmonic minor, 172) and `title` (C major, 120). `-key` (C, F#, Bb and so on), `-scale` (`major`, `minor`, `dorian`, `phrygian`, `lydian`, `mixolydian` or `harmonic-minor`) and `-bpm` override it.
- The loop is `-bars` (16) bars of 4/4, a multiple of 4, in four sections A A' B A. The progression is one chord a bar of diatonic triads from a grammar of tonic, predominant and dominant functions weighted by the mood; the A sections share their chords and the last one ends on a dominant that leads back to the loop's tonic start.
- The lead (pulse 1) plays chord tones on beats 1 and 3 and stepwise passing tones between them, all in the scale. A' repeats A with a new end, B is a new motif higher up, and the last A repeats the first. Pulse 2 arpeggiates the chord, the triangle plays the mood's bass pattern on the roots, the noise channel plays kick, snare and hat hits made by `kiln sfx`'s synthesizer with fills closing B and the loop, and `-wave` adds a wave channel holding the chords' thirds and fifths.
- `-intro-bars` plays bars of the tonic chord once before the loop, ending on a copy of the loop's last bar. Release tails of the loop's last bar wrap into its start, so the loop's end flows into its start, and the intro into the loop, without a click. Without an intro the very first play starts with those tails.
- The mix is normalized to `-lufs` (-16, or 0 to keep the synthesized level) under a -1 dBTP ceiling and written as a 16-bit mono WAV at `-rate` (44100), `<name>.wav` with a `smpl` loop from the loop's start to the file's end. NSGo Game's `Music.PlayAuthoredLoop` plays that loop from the file, and `-json` reports its start in seconds for `Music.PlayLooped`. `-split` writes `<name>-intro.wav` and `<name>-loop.wav` for `Music.PlayWithIntro` instead.
- `-stems dir` writes each channel as `<name>-pulse1.wav`, `-pulse2`, `-triangle`, `-noise` and `-wave`, sample-aligned with the mix and at its gain, so they sum to it.
- `<name>.beatmap.yaml` is an NSGo Game `pkg/rhythm` beat map of the grid, beat 0 at the file's start, for rhythm games and beat-synced effects. `-midi` writes `<name>.mid`, a type 1 MIDI file with a track per channel, the drums on channel 10 and `loopStart` and `loopEnd` markers, to edit the melody in a DAW.
- `-name` defaults to the mood's name. The same flags and `-seed` write the same bytes.
- `-import-sidecar nsgo` writes each WAV's NSGo Game import sidecar with its `smpl` loop as `loop` and `format: wav`, so a game audio target keeps the loop ([Game import sidecars](#game-import-sidecars)).
- `-json` reports the key, scale, tempo, chords per bar with their numerals and functions, sections with their sample frames, the loop point, the channels, the loudness and the files.

`-adaptive` writes intensity levels of one piece and stingers, with an NSGo Game music resource that switches between them, as FMOD and Wwise interactive music does:

- `-levels` (`calm,tense,combat`) names 2 to 6 levels, lowest first. Every level plays the same chords and melody in the same key, tempo and bar grid, and the highest is the song `-wave` writes. Lower levels play fewer channels, less densely: the wave pad plays at every level; below the middle the bass plays half notes and the lead only its notes on the beat; the arpeggio enters a quarter of the way up at half its rate; the drums go from a kick on each downbeat to the mood's groove without fills, then the full kit.
- Each level is `-bars` bars with no intro, written as stems `<name>-<level>-<channel>.wav`. A stem two levels play alike is written once, under the lower level's name, and both levels list it.
- The stingers are `<name>-victory.wav` (two bars landing on the tonic), `<name>-danger.wav` (one bar over the dominant) and `<name>-discovery.wav` (a bar's tonic arpeggio), in the piece's key and tempo, whole bars long and silent by their end.
- `<name>.music.yaml` is a `type: music` resource. Its clips are the levels, looping and listing their stems, and the stingers, each with the level `next` plays after it: the lowest after victory and discovery, the highest after danger. Its transitions are the rules `InteractiveMusic.SwitchTo` looks up: up a level on the next `-sync` point (`bar` or `beat`) with a beat's fade out, to the highest level through `via: danger` so it starts the bar after the stinger; down a level on the next point with a bar's fade out and a beat's fade in; from any clip to a level on the next point; from any clip to a stinger on the next beat. Every level starts from its top: NSGo Game's `enter: sameBar` would continue the phrase, but it starts a clip entered partway on an engine frame rather than on the sample every stem shares. Its `stingers` list every stinger again for `InteractiveMusic.Stinger`, which plays one over the music on the next beat, where `SwitchTo` replaces the music with it. Clip paths are file names under `-asset-dir`, the path of `-o` from the project root.
- NSGo Game's interactive music loops a clip's whole file and reads no loop point from the resource or the WAV, so each level file is exactly its loop, with a `smpl` loop over the whole file and its last bar's release tails wrapped into its start. `-intro-bars`, `-split` and `-stems` do not combine with `-adaptive`.
- `InteractiveMusic` starts stems and transitions on their exact sample only when each file fits `audio.SoundLimits`, 5 seconds by default; otherwise it falls back to `audio.Player` on the nearest engine frame. Raise `MaxDuration` above a level's length, which `-json` reports as `seconds`, and `MaxDecodedBytes` to hold every file.
- One gain puts the highest level at `-lufs` and applies to every file, so the levels keep their relative loudness; it is lowered when a level or stinger would pass -1 dBTP, and no limiter touches the files. The tempo is rounded to the `float32` the resource stores, so the files' bars are the runtime's. `-midi` writes `<name>-<level>.mid` per level, and `-json` adds the levels, their stems, the stingers and the frames in a bar.

### Scattering by rules

`kiln scatter terrain.glb -rules forest.rules.yaml -seed 7 -o out/forest.glb` places several layers of props in one pass, each kept clear of roads, buildings, areas and the layers placed before it.

<!-- kiln: forest.rules.yaml -->
```yaml
keepOut:                      # every layer
  - mesh: road.glb            # a kiln road output, or any model
    distance: 1.5
  - navmesh: level.nav.json   # a kiln navmesh -areas output
    areas: [unwalkable]       # the water and other surfaces it left out
layers:
  - name: trees
    assets: [oak.glb, birch.glb]
    weights: [3, 1]
    density: 0.02
    minDist: 4
    maxSlope: 30
    footprint: 0.6            # trunk radius at scale 1
    scale: [0.8, 1.2]
    keepOut:
      - node: house*
        distance: 3
  - name: rocks
    assets: [rock.glb]
    count: 40
    minSlope: 25
    near:
      - layer: trees
        distance: 4
  - name: grass
    assets: [grass.glb]
    density: 2
    densityAttr: color:g
    keepOut:
      - layer: trees
        distance: 0.8
      - spline: [[-20, 5], [0, 8], [20, 4]]
        width: 2
      - polygon: [[4, 4], [9, 4], [9, 9], [4, 9]]
```

- A layer takes the per-layer flags of `kiln scatter` as keys: `count` or `density`, `minDist`, `minSlope` and `maxSlope`, `minHeight` and `maxHeight`, `scale` as `[min, max]`, `yawRandom`, `tiltMax`, `normalAlign`, `sink`, and `densityAttr` with `densityTexture` and `densityThreshold`. Its `assets` are picked by `weights`; paths are relative to the rules file. `kiln spec scatter` lists every key.
- A zone is one of `layer` (an earlier layer's instances, each grown by its `footprint` times its scale), `node` (a glob on the surface's object names), `spline` (control points `[x, z]` or `[x, y, z]` read as `kiln road -points` reads them, `width` wide, `closed` for a loop), `mesh`, `navmesh` (the polygons of `areas`, `unwalkable` for the surfaces it left out, or every polygon) or `polygon`. `distance` grows it in metres.
- Zones are measured top-down in XZ. A point inside a `keepOut` zone is dropped, and a layer with `near` zones places only inside one of them. `density` counts only the area the zones leave open.
- Layers are placed in order, so a zone names only an earlier layer, and `minDist` spaces points within a layer. Each layer's random sequence comes from `-seed` and its name, so adding or editing a later layer leaves the earlier ones where they were.
- The `.glb` holds every layer's instances, one shared mesh per asset file; `-json` gives each point its `layer` and each layer its stats, with `allowedArea` the eligible area its zones leave open.

### Scattering as an NSGo Game placement

`kiln scatter terrain.glb -rules forest.rules.yaml -seed 7 -engine nsgo -apply -o out/forest.placement.yaml` writes the layers as an NSGo Game procedural placement instead of baked instances, which the game re-runs on its terrain and per streamed cell (`procgen.Placement.PointsForCell`, `sceneformat.RunPlacementForCell`), as Unreal PCG does. The per-layer flags work too, as one layer named `scatter`.

- Each layer becomes a `surface` sampler (`minDistance` from `minDist`, else `density`), then `slope`, `height`, a `subtract` of its keep-out zones, `distanceTo` filters for `layer` zones and a `density` filter when needed; the last step is named after the layer and carries `rotation` (`yawRandom`), `scale`, `tilt` as `[0, tiltMax]`, `heightOffset` as `[-sink, -sink]`, `alignToNormal` (`normalAlign`) and the weighted `spawn`. NSGo Game lowers a point straight down by `heightOffset`, where kiln sinks it along its up axis, so with `normalAlign` a sunk object sits slightly uphill of kiln's.
- Zones are written exactly as circles and polygons: a grown polygon or mesh adds a rectangle along and a circle at each end of its outline edges, and a spline a rectangle and end circles per segment. A `layer` zone keeps `footprint` times the layer's largest scale plus `distance`.
- The surface is baked top-down to `<name>.terrain.yaml` and `<name>.height.png` (`-heightmap-res`, 257 samples along its longer side). Each asset becomes `<name>.<asset>.glb`, which the placement spawns by file name. `densityAttr` is baked into `<name>.<layer>.density.png`, and samples off the surface into `<name>.coverage.density.png`; each `density` filter names its file, which NSGo Game loads beside the placement (`sceneformat.ResolvePlacementDensityMaps`), so the game passes no maps in.
- `count` and `density` are calibrated: kiln scatters the rules itself, and each layer's density, or the share a Poisson layer's density filter keeps, is tuned until NSGo Game places as many points on this terrain.
- `near` zones other than layers have no equivalent and are dropped; `-json` and the summary list every dropped or approximated option. Each layer's `streaming` says whether its streamed cells together hold the whole-world points, by NSGo Game's rules: every layer kiln writes does, Poisson spacing and `distanceTo` included, since only `count`, `shape` and foliage samplers and the filters reading them sample each cell on its own.
- `-apply` writes `<name>.scene.yaml`, the terrain with the placement applied by `sceneformat.ApplyPlacement`, to compare with the `.glb` kiln bakes from the same rules.

### Road networks

`kiln roadnet town.roadnet.yaml -terrain hills.glb -include-terrain -lane-graph out/town.lanes.json -o out/town.glb` builds a network's roads, the junctions between them and the lanes traffic drives in one pass (`kiln spec roadnet` lists a network file's keys).

<!-- kiln: town.roadnet.yaml -->
```yaml
defaults: {lanes: 1, filletRadius: 4, crosswalks: true, stopLines: true}
nodes:
  - {id: square, pos: [0, 0]}
  - {id: circus, pos: [80, 0], junction: roundabout}
  - {id: west, pos: [-50, 0]}
  - {id: north, pos: [0, -50]}
  - {id: south, pos: [0, 50]}
  - {id: east, pos: [140, 10]}
  - {id: harbour, pos: [80, 60], uTurns: true}
edges:
  - {from: square, to: circus, lanes: 2}
  - {from: west, to: square}
  - {from: north, to: square, points: [[5, -25]]}   # control points between the nodes
  - {from: square, to: south}
  - {from: circus, to: east}
  - {from: circus, to: harbour}
```

- Where three or more edges meet, the node is a junction, `t`, `x`, `y` or `multi` by the angles of its arms, with curb returns rounded by `filletRadius`; `junction: roundabout` (or `-roundabouts` for all of them) makes a ring around a central island with flared entries, sized from its widest arm unless `radius` and `island` say. Two edges make a bend and one a dead end.
- Each edge is a `kiln road` ribbon that stops where its junction's curbs end and levels out to the junction's height before it, so a junction is flat and shares every vertex of its arms' last cross-sections. A junction's surface carries each arm's UVs on toward its neighbours, so markings painted along U run into it; a roundabout's ring takes UVs around itself. Crosswalks and stop lines are their own material.
- Road surfaces from `kiln road` and `kiln roadnet` carry their cross-section mask for a road shader in the four-float `_ROAD_MASK` vertex attribute rather than `COLOR_0`, so viewers show the material's own colour: R runs from 1 at the centre to 0 at the edge, G marks the curb and shoulder, and A fades the outer edge.
- `-points`, given once per road instead of a file, joins the splines: ends closer than `-snap` meet, an end landing on another spline makes a T and two crossing splines make an X.
- `-terrain` sets the network on the ground, and `-carve-out` or `-include-terrain` flatten the terrain under all of it in one carve, so neighbouring roads never carve against each other.
- The lane graph keeps to the right and circles roundabouts anticlockwise seen from above. Each lane runs between its junctions in its own direction, and each connection through a junction names its turn, `left`, `straight`, `right` or `u`: right turns leave from the outermost lane, left turns from the innermost, and every lane arriving at a junction has a way on. U-turns are only where `uTurns` or `-u-turns` allows them, and lanes end at dead ends that do not.

### Engine splines

`kiln pathexport out/town.lanes.json -out-dir out/engine` turns a path Kiln made into the spline each engine edits, a Godot 4 `Path3D`, a Unity Splines container, an Unreal `SplineComponent` and an NSGo Game `path3d`, so rails, ziplines, racing lines, camera rails and patrol routes go on being edited in the engine.

- It reads a `*.curve.yaml` or `-points` as `kiln curve` does (`kiln spec curve` lists a curve file's keys), `-from road -points` as `kiln road` does, `kiln roadnet -lane-graph` (each lane and junction connection a path), `kiln gen mesh racetrack -waypoints` or `kiln raceline -waypoints`, `kiln patrol -o` (each route), a `kiln camtrack` cutscene (each camera track's positions) or the nodes of a scene or model that `-markers` names, a list in order or a pattern such as `rail_*` in natural name order.
- Shapes are exact where the source is cubic: Catmull-Rom spans, centripetal as `kiln curve` and `kiln road` draw them, become Bezier handles, Bezier curves keep theirs, and polylines and patrol routes are straight. A NURBS curve or one with `sag` becomes a Catmull-Rom spline through its samples; more `segments` follow it closer.
- Roll comes from each point's up: a curve's tilt and twist as `kiln curve` sweeps it, a track's banking, a marker's +Y. Each engine measures roll its own way, so Godot's tilts are taken from the parallel transport frame it bakes, NSGo Game's from world up at each segment's start, Unity gets a knot rotation and Unreal an up vector.
- Godot and NSGo Game share Kiln's axes; Unity mirrors X, and Unreal swaps Y and Z and counts centimetres, as their glTF importers place models, so a path lines up with a model exported beside it.
- Width, scale, look-at targets and data such as a track's `speedFraction`, `checkpoint` and `bank`, a camera's `time` and `fov`, or a marker's numeric properties (`width` and `scale` set those) ride along per point: Godot metadata arrays, Unity `SplineData` by knot, the `pointData` property in NSGo Game, and the Unreal JSON in spline point order. A path's attributes, such as a lane's `edge` or a connection's `turn`, become Godot metadata, NSGo Game properties and Unreal actor tags.
- Godot 4.3's `Curve3D` cannot close, so a loop repeats its first point. The Unity script needs the Splines package 2.3 or later.
- `-2d` writes 2D paths for moving platforms, enemy patrols and bullet rails instead: Godot `Path2D` nodes in `<name>.paths2d.tscn` and NSGo Game `path2d` objects in `<name>.paths2d.scene.yaml`, in pixels with y down, which Tiled, Godot and NSGo Game share. It reads `-points x,y;...`, a `*.curve.yaml` drawn at z 0, or the polyline and polygon objects of a Tiled `.tmx` or `.tmj` map, `kiln pathexport level.tmx -2d -objects 'lift*'`, placed by the object's position, rotation and layer offset and named after it, with its properties, layer, type and id as attributes. Tiled paths stay straight unless `-spline catmull-rom`; polygons loop. Isometric maps are refused, since their objects are not in screen pixels. Unity and Unreal have no 2D path to write.
- `-follow-speed 60` puts a follower on each 2D path, a `path_follow2d` child in NSGo Game and a `PathFollow2D` with a small built-in script in Godot, running `-follow-mode loop`, `pingpong` or `once`, turned along the path with `-follow-rotate`.

### Racing lines

`kiln raceline` drives a closed track the way a racing AI should: the minimum-curvature line within the track's width, the fastest speed profile a car's grip, acceleration and brakes allow along it, the lap time, and checkpoint gates square across the track, with the lap written as an NSGo Game `vehicle3d` ghost.

```sh
kiln raceline -layout gp -o out/gp.raceline.json -ghost out/gp.ghost.yaml -preview out/gp.png
kiln raceline out/circuit.waypoints.json -car kart.car.yaml -margin 1.2 -o out/circuit.raceline.json -waypoints out/circuit.line.json
kiln pathexport out/circuit.line.json -engine godot,nsgo -out-dir out/engine
```

- The track is a `kiln gen mesh racetrack -waypoints` file, or a `kiln gen mesh racetrack` layout built from the same `-layout`, `-points`, `-scale`, `-width` and `-bank`, so the line matches the track mesh made with those flags. The centreline is resampled every `-spacing` metres.
- The line keeps `-margin` from both edges and has the least bending energy, the integral of its squared curvature across the road surface: it swings wide into a corner, clips the apex and runs out wide again. It is solved exactly on the discrete line, by Levenberg-Marquardt steps that are each a box-constrained quadratic program, then solved again with stations laid along the line itself, so a corner tighter than the track is wide does not bunch them at its apex. `-json` compares the line's peak and bending energy with the centreline's. Where the track is no wider than twice the margin the line keeps to the centreline, and `raceline-narrow` says how much of the lap that is.
- Each station's speed limit is the fastest its tyres hold the car through the line's curve with `-friction`, with banking toward the turn adding grip and a crest taking it away, capped at `-max-speed`. The profile then runs forward at up to `-accel` and backward at up to `-brake`, each shrunk by the grip cornering is using at the slower end of each stretch (a friction ellipse), so no station is faster than its limit and no stretch accelerates or brakes harder than the limits. The lap time follows.
- `-car` reads an NSGo Game `vehicle3d` car file: its wheels' mean friction, engine and brake force over its mass, its top speed, its half width as the margin and its centre of mass above the ground at rest as the ghost's ride height. Flags given beside it win. Without it, the defaults are `vehicle3d.ReferenceConfig`'s.
- `-checkpoints` gates are evenly spaced along the centreline, the first on the start/finish line, each across the full track width, `-gate-height` high and `-gate-depth` deep. Each carries the box centre, half extents and rotation `vehicle3d.AddCheckpointAt` needs, its local +X across the track and -Z in the direction of travel as `vehicle3d` cars face, with where and when the line passes through it. The line must cross the gates in order, each at least `-gate-depth` after the one before; gates packed so close that the line cutting a corner meets them out of order fail with what to lower. `-track` writes the gates and the racing line, each station a waypoint at its speed, as a `vehicle3d` track file, which `vehicle3d.NewRaceFromTrack` turns into the turned box triggers and a race; a game that builds its own takes each gate to `vehicle3d.AddCheckpointAt` and passes the gates to `vehicle3d.NewRace` in order.
- `-ghost` writes the lap with `vehicle3d.EncodeGhost`, kept only when `vehicle3d.ParseGhost` reads it back: the chassis pose every `-interval` steps at `-rate` steps a second, raised `-ride-height` above the road, ending on the finish line at the lap time in whole steps, in at most `vehicle3d.MaxGhostFrames` frames.
- `-waypoints` writes the line in `kiln gen mesh racetrack -waypoints`' format, each point's width the road centred on it (twice its distance to the nearer edge, so a track read back from the file stays on the real road), its speed as a fraction of the top speed and the gates' points as checkpoints (gates the line crosses between the same two points share one, and `checkpointCount` counts the points), so `kiln pathexport` turns it into an engine spline. `-preview` draws the track from above with the line coloured from blue where slow to red where fast, the gates in white and the start/finish line in green.

### Cities from OpenStreetMap

`kiln osm` turns an OpenStreetMap file into a city scene, as Blender's Blosm, Houdini's OSM Import and CityEngine do: an `.osm` file as the OSM website, JOSM or osmium export it, or the JSON Overpass returns for `[out:json]`. It reads only the file you give it and fetches nothing; convert a `.pbf` extract with `osmium cat` first.

```sh
kiln osm block.osm -o out/block.scene.yaml
kiln osm valley.json -heightmap N46E007.hgt -origin 46.5,7.5 -o out/valley.scene.yaml -json
```

- Buildings and `building:part`s rise from their footprints, holes such as courtyards included, to `height`, or `building:levels` storeys of `-level-height` (`-levels` when untagged), from `min_height` or `building:min_level`. A `gabled`, `hipped`, `pyramidal` or `skillion` roof is `kiln gen mesh roof`'s on a footprint of four corners that fills most of its rectangle, its ridge along the longer side unless `roof:orientation=across`; other shapes and footprints get a flat roof, counted in `flatRoofs`. An outline with parts inside is left to the parts.
- Roads vehicles drive on become one `kiln roadnet` network, with `lanes` split between the directions and `width` the carriageway, so nodes two roads share become T, X and Y junctions. Junctions closer than the network can fit merge, and a road it still cannot fit, such as one leaving another at a few degrees, is left out with roadnet's reason. Footways, paths and tunnels are left out; bridges and `layer`s are laid at ground level and counted. The lane graph treats one-way roads as two-way.
- Railways become `path3d` splines in `<stem>.paths.scene.yaml`, as `kiln pathexport` writes them, with their tags as attributes, and a ballast strip in the scene. Water, parks and land use are flat regions; multipolygons join their rings from as many ways as OSM splits them into.
- Coordinates go onto the plane tangent to the WGS 84 ellipsoid at `-origin`, by default the middle of the file's bounds: x east, -z north, in metres, exact to millimetres a few kilometres out. The plane leaves out the Earth's curvature, whose ground falls 8 cm below it 1 km away and 2 m at 5 km, so a map wider than a few kilometres bends away from its scene; one wider than 500 km is refused.
- `-heightmap` reads an elevation grid as `kiln terrain` does: an SRTM tile, a geographic `.asc` or a GeoTIFF in degrees is placed by latitude and longitude, a grid in metres centred on the origin. The terrain becomes the ground model, y = 0 at the origin's elevation; buildings stand on the lowest ground under them, water lies level with the lowest ground on its shore, the ground under it sunk below, and the rest follows it.
- The scene draws `<stem>.ground.glb`, `.landuse.glb`, `.water.glb`, `.roads.glb`, `.railways.glb` and `.buildings.glb`, one node per feature named after it (`building_w123` for way 123, `water_r45` for relation 45), beside `<stem>.lanes.json`. The same file gives the same bytes.
- OpenStreetMap data is © OpenStreetMap contributors under the ODbL, so every file gets an import sidecar crediting them, as `kiln assets` credits a library's models, which `game credits` lists. A game shipping the result must show the attribution.
- With `-json`, `report` holds the origin, the extent, the features drawn per category, the road network's statistics and every feature left out with its reason; `unmapped` counts tagged ways and relations no category takes, by key.

### Blending props into the ground

`kiln meshdirtskirt` lays a thin skirt on the ground around where a rock, wall or prop meets it, opaque at the object and fading to nothing `-width` metres out, so an alpha-blended dirt or grass material hides the hard line where the object enters the terrain.

```sh
kiln meshdirtskirt rock.glb -ground terrain.glb -width 0.5 -segments 4 -o out/rock-skirt.glb
kiln meshdirtskirt camp.scene.yaml -ground hills -uv world -o out/camp-skirt.glb
```

- The footprint is the object cut `-contact` metres above the ground, so a model must already stand on or in the ground (`kiln meshground` puts it there); one that does not gets no skirt and a `skirt-no-contact` warning, and nothing is written.
- The skirt grows out from the footprint by distance, so concave corners, courtyards and objects standing close together meet along the line halfway between them instead of overlapping, and one object's footprint covering another's (a rock pile, flush wall modules) leaves the hidden contact line without a skirt.
- Every vertex sits `-lift` above the ground straight below it, on the `-ground` mesh, a scene's ground object (a mesh or a heightmap terrain) or the plane at `-y`, and a triangle that a terrain ridge would poke through between its vertices is raised over it. Parts past the edge of the ground are left out with a `skirt-off-ground` warning.
- The fade is the `COLOR_0` alpha, which glTF multiplies into the base colour, on an alpha-blended material, so a dirt texture swapped in keeps it. `-uv strip` runs u along the contact line and v across the skirt, both in metres, each closed ring stretched to a whole number of metres so a texture tiling every metre meets itself at the seam; `-uv world` maps world X and Z instead, for materials that should line up with the terrain's own.
- A `.glb` input comes back with a `dirt_skirt` node added; `-only`, and any scene, writes the skirt alone in world space, to place as an object at the origin.

### Snow, moss and sand cover

`kiln snow` lays a closed shell of snow on what faces the sky, as Blender's Real Snow and Houdini's snow buildup do: a table top gets a rounded cushion hanging a little over its edges, while its legs, the floor under it and a crate under a roof stay bare. `-material` picks snow, moss, sand or ash, each with its own colour, roughness and depth.

```sh
kiln snow bench.glb -o out/bench-snow.glb
kiln snow yard.scene.yaml -material moss -coverage 0.7
```

- A surface receives when its normal is within `-angle` of `-dir` (up by default, `-x` for moss on a north face), nothing lies above it along `-dir`, and at least `-sky` of `-rays` jittered rays in a cone around `-dir` escape; the depth scales with that share, so the cover thins near walls.
- The shell is sampled every `-edge` metres across `-dir` whatever the source's tessellation, its depth is `-thickness` varied by `-noise`, it falls to nothing at the rim along a rounded profile and reaches `-lip` metres past an edge it lies on. Its bottom sits a little under the surface, so no gap shows. `-coverage` below 1 leaves bare patches. The same input and `-seed` give the same bytes.
- A model comes back with a `snow` (or `moss`, ...) node added, or the shell alone with `-only`. A scene's objects shade each other; each covered object's shell is written beside a new scene, which draws it as the object's child `<object>_snow`, or its sibling where the object is a CSG primitive or is scaled unevenly. Objects that already have one are skipped.
- The JSON reports the receiving and facing areas, the share of the facing area hidden from the sky, the shell's triangles and its greatest depth, for the whole input and each scene object.
- The cover is a height field along `-dir`: it lies on the first surface each column meets, so a ledge under an overhang that the sky still reaches from the side gets none.

### Projected decals

`kiln decals` dresses a level with projected decals by rules, as level artists place Unreal DecalActors, Unity URP DecalProjectors and Godot Decal nodes: grime along wall bases, cracks on walls, puddles on floors, leaks under pipes and overhangs, and marks where shots or blasts hit.

```sh
kiln decals room.scene.yaml -impact 0.6,1.3,-2.9,1.2,0.05,0.8
kiln decals level.glb -engine all -density 2 -size cracks=0.3:0.6 -seed 7
kiln decals level.scene.yaml -rules grime,puddles -keep-out -1,0,-1,1,2,1 -impact-type blood -impact 0,1,-3
```

- It reads a 3D scene or a level model. A surface is a floor when its normal points within 45 degrees of up, a wall within 17 degrees of level and an overhang when it faces down. A wall's floor is the floor under it that reaches at least half a metre out, so a pipe's top is none.
- `grime` lies on a wall's base, its bottom on the floor and its top under 1.5 times `-base-height`; its chance grows with the vertex AO `kiln vcolor` bakes, so a concave corner gathers the most, and the report counts the grime in corners. `cracks` land on walls 0.4 to 2.6 m above their floor at any roll. `puddles` lie where the floor is within `-max-slope` of level under their whole footprint and not above the floor around them, likelier at low points. `leaks` stain the floor under an overhang up to `-overhang` above it and streak a wall down from an overhang up to 1.5 m above.
- Each rule estimates the area it accepts and asks for its density per square metre of it: `-density` multiplies the defaults (grime 0.5, cracks 0.08, puddles 0.06, leaks 0.6) or sets rules by name, `-size` sets a rule's width range, and `-max` caps each rule. Decals of a rule keep apart, sampled decals keep out of `-keep-out` boxes and the boxes of scene objects in `-keep-out-groups`, and each `-impact` point gets an `-impact-type` mark on the surface nearest it whatever the keep-outs. The same level, flags and `-seed` place the same decals.
- Every decal is a box centred on its surface point, facing along the surface normal, and lands only where the first surface its projection meets is the one under its centre, so nothing hides it.
- Textures go in `<input>_decals/` beside the output, one PNG per decal variant, as Godot's Decal node takes a whole texture and no atlas rectangle: cracks, scorches and bullet holes are cells of a `kiln gen tex decalgen` sheet with their normal maps, and grime, puddles, drips, streaks and blood are procedural masks.
- `-engine nsgo` writes the input scene, or a new scene of the model, with the decals under an empty `kiln_decals` object tagged `kiln-decals` and replaced on a rerun, at `-o` (default `<input>.decals.scene.yaml`); each is a `decal` object of its texture, normal map, size and `-layers`, and the written scene is built by NSGo Game, so `kiln render` shows them. Each fades on turned surfaces from 60 to 85 degrees, as Unity's projectors do. `godot` writes a `.tscn` of Decal nodes with normal, upper and lower fades, `unity` a sidecar and `KilnDecalsImporter.cs`, which places URP DecalProjectors with angle fades under Tools > Kiln > Place Decals, and `unreal` a sidecar and `kiln_decals_unreal.py`, which imports the textures, makes deferred decal materials and spawns DecalActors.
- `decal-rule-empty` notes a rule that found too little surface for a decal, and `decal-impact-no-surface` warns of an impact point with no surface within `-impact-reach`.

### Shaped spot lights

A scene spot light's `projector` names an sRGB cookie texture it projects across its cone, so window light, blinds and real fixture photometry reach `kiln render` on `cpu` and `gpu` as they reach NSGo Game. `kiln gen tex cookie` and `kiln texies` write that texture and, given `-scene` and `-light`, set it on the spot light, or the point light for a cubemap, of that id in place:

```sh
kiln gen tex cookie -style blinds -o textures/blinds.png -scene room.scene.yaml -light window_spot
kiln texies downlight.ies -out-dir textures -outputs spot,preview -scene room.scene.yaml -light downlight
```

- The scene is rewritten with two-space indents and nested sequences indented under their key; comments and flow-style mappings are kept, but a scene written in another layout is re-indented throughout.
- The cookie must lie under the scene's directory, or under `-asset-root` when the scene loads its files from a project directory, and `projector` stores its slash-separated path from there.
- `texies` draws its spot cookie for the half angle `-spot-angle` gives, or the profile's cutoff, and sets the light's `outerCone` to it and `innerCone` one degree inside, so the floor follows the profile's falloff rather than the cone's.
- NSGo Game turns a projector with the light's own frame: the cookie's right edge points along the light's local +X and its top along its local +Y, so a straight-down light shows a `gen tex cookie` cookie with its right edge toward +X and its top toward -Z, and turning the light about its own axis turns the cookie with it. `texies` draws the profile's horizontal angle 0 along the light's local +X and 90 along its local +Y (world +X and -Z for a light pitched straight down, as its preview draws them), and reports the angle at the cookie's right edge as `spotRoll`, which is therefore 0.
- A point light takes a cubemap cookie in one image, which NSGo Game turns with the light: `gen tex cookie -kind point` with `-layout hcross`, `vcross` or `strip`, or `texies` with the `cube` output, attaches it when `-light` names a point light, its faces along the light's local axes, so a `texies` cube points the profile's nadir along the light's local -Y. `-linear` cookies are refused because projectors load as sRGB.
- `-renderer pathtrace` and lightmap bakes project the cookie as the rasterizer does; `-fast` previews ignore projectors.

### Coplanar overlays and depth layers

An overlay drawn in the plane of the surface under it, such as a decal, a sign face or a coplanar trim, z-fights: the depth test picks between the two pixel by pixel and the overlay flickers. `kiln check` warns of it (`coplanar-overlap`) on every model, and with `-coplanar` between a scene's objects, which often sink into one another along a shared face plane on purpose. `kiln decal` and `kiln gen mesh sign` lift their overlays off the surface, and `-depth-layer` also tags the overlay's material with the glTF `extras.depthLayer` NSGo Game reads (`gltf.Material.DepthLayer`, `scenemodel.Material.DepthLayer`), so a renderer that honours it draws the overlay on top by depth bias whatever the camera distance:

```sh
kiln decal crate.glb -o crate-decal.glb -texture logo.png -depth-layer 1
kiln gen mesh sign -type tavern-sign -text INN -o inn.glb -depth-layer 1
```

- A layer is from -16 to 16; higher draws over lower, and an untagged material is 0. Without the flag nothing is written, and the lift (`kiln decal -offset`, default 2 mm) applies either way.
- NSGo Game reads the layer into `scenemodel.Material.DepthLayer` too, so `kiln render` and NSGo Game scenes that load the model draw the overlay over the surface by depth bias; renderers that ignore the extra still rely on the lift.

### Sign text as an NSGo Game label

`kiln gen mesh sign` bakes `-text` into the display texture, so the text is fixed once the model ships. `-engine nsgo` keeps it editable: the `.glb` gets a blank face (the icon keeps its place) and `<stem>.scene.yaml` beside it is a prefab of the model with a `label3d` child per display face that a game can retranslate or change:

```sh
kiln gen mesh sign -type tavern-sign -text $'RUSTY\nANCHOR' -icon potion -engine nsgo -o game/props/inn.glb
```

- Each label is centred on the box the baked text would fill, 4 mm in front of the face, and sized so its glyphs fill that box as the baked text does, measured with the font NSGo Game builds for it. `-font` names a `.ttf`, `.otf` or SDF `.json` or `.fnt` file inside the project (default Go Regular), and paths are from the project root (the nearest `game.yaml`, else the scene's folder).
- The text colour is `-fg-color`, written as the label object's `selfModulate`, since `label3d` has no colour of its own. The text keeps its case, where the bitmap font bakes capitals only. Lines break only at newlines in `-text`, as in the baked texture. The label is sized by its glyphs' ink to match the baked text and has no `width` or `fit`. Text whose ink fills the box lays out taller than the box, line height included, so `fit: shrink` over the text box would shrink even the text it was sized for. A longer translation needs a smaller `size`, its own line breaks, or `width` and `fit: shrink` set by the game.
- The label draws unlit and has no depth layer, outline or drop shadow from the sign, so neon and holo text does not glow, and on `war-banner` it is flat, in front of the billowing cloth. NSGo Game builds a label's glyphs for its text when the scene is built, so text with new characters needs the label built again, and `label3d` text is a literal string, not a localization key.

### Terrain from elevation data

`kiln terrain` and `kiln terraintile` build terrain from real elevation data as well as from grayscale images, and `kiln gen mesh grid` and `kiln splat` read the same files through `-heightmap`, as `kiln shrinkwrap` does through its target argument.

```sh
kiln terrain -heightmap N46E007.hgt -resolution 1024 -o out/alps.glb -json
kiln terrain -heightmap survey.asc -resolution 513 -engine unity -out-dir out/unity
kiln terraintile -heightmap valley.tif -tiles 4 -out-dir out/valley
```

- SRTM `.hgt`, Esri ASCII `.asc`, GeoTIFF `.tif` (one band of integer or float samples in strips or tiles, uncompressed, LZW or Deflate), float `.r32` and single-channel `.exr` hold heights in metres. The lowest sample sits at y = 0 and the relief becomes the terrain's height unless `-height` rescales it, and the cell size times the samples becomes the footprint unless `-size` is given. Nothing is reprojected: degrees become metres on a sphere at the grid's centre latitude, which an SRTM tile takes from its name.
- `.r16` and `.raw` are 16-bit RAW as `-engine unreal` and `-engine unity` write them, Unity's with X mirrored, so an exported terrain reads back unchanged. Like a PNG, and like a TIFF without GeoTIFF tags that has several bands or unsigned 8- or 16-bit samples, which is read as an image, they span 0 to `-height`; a RAW that is not square needs `-heightmap-res CxR`.
- Voids (SRTM's -32768, `NODATA_value`, `GDAL_NODATA`, NaN) are filled from their neighbours, from the edge of the void inward. With `-json`, `heightmapSource` reports the format, size, lowest and highest elevation, cell size and filled voids.
- `-resolution` still sets the mesh's vertices, so a larger grid is sampled bilinearly.
- `kiln gen mesh grid` and `kiln shrinkwrap` map heights in metres the same way: the lowest sample at `-base-y` or y = 0, the relief as `-height-scale` or `-terrain-height`, and the footprint, centred on the origin, as `-width` and `-depth` or `-terrain-size`, each unless given. `kiln splat` sets `-height-scale` to the relief over the cell size, so its slope rules see the real slopes; a grid without a cell size keeps `-height-scale` as for a PNG.

### Erosion maps

`kiln terrain -maps` writes where erosion shaped the terrain, as Gaea's Erosion2 Flow, Wear and Deposits outputs and World Machine's flow, wear and deposition channels do, so wet sediment, gully rock and scree can be painted where the water and debris actually went rather than guessed from slope and altitude.

```sh
kiln terrain -style mountains -erode 60000 -thermal 40 -maps all -height-out out/valley.height.png -o out/valley.glb -json
kiln terrain -style mountains -erode 60000 -engine nsgo -out-dir out/valley -layer-rules 'meadow=0-0.6:0-0.4:flow<0.4,silt=0-0.5:0-0.3:deposit>0.15'
kiln splat -heightmap out/valley.height.png -maps flow=out/valley.flow.png,deposition=out/valley.deposition.png -rules 'meadow=0-0.6:0-0.4:flow<0.4,silt=0-0.5:0-0.3:deposit>0.15' -out-dir out/splat
```

- `flow` is the water the hydraulic droplets carried over each cell, so it concentrates along valley lines; `wear` and `deposition` are the material they removed and laid down, and `talus` the material `-thermal` moved off or onto each cell, on slopes steeper than `-talus` and at their feet. `flow`, `wear` and `deposition` need `-erode`, `talus` needs `-thermal`.
- Each map is a 16-bit grayscale PNG on the heightmap's grid, `<prefix>.<map>.png` with the prefix from `-maps-out`, else `-o` without `.glb`. Flow spans orders of magnitude between hillsides and rivers, so it is log-normalized; the others are linear in metres. With `-json`, `maps` records each file's normalization, its raw maximum and unit, mean and coverage.
- A splat rule may end in conditions on these maps, `map>t` or `map<t` with 0 < t < 1, softened by the rule's falloff like its altitude and slope bands. `-layer-rules` tests the terrain's own maps without writing them; `kiln splat` reads them back with `-maps`, and the same maps give the same splatmap.
- `kiln terraintile` does not erode, so it has no erosion maps.

### Terrain foliage

`kiln terrain -engine nsgo -foliage` scatters vegetation and rocks over the exported terrain, as Unity Terrain's trees and details and Unreal's Procedural Foliage Spawner do. It writes them as NSGo Game foliage layers in the terrain file, which NSGo Game scatters and draws with the terrain wherever a scene places it.

```sh
kiln terrain -style mountains -erode 60000 -engine nsgo -out-dir out/valley -foliage alpine -json
kiln terrain -erode 60000 -engine nsgo -out-dir out/valley -foliage valley.foliagerules.yaml -foliage-budget 50000
kiln render out/valley/terrain.scene.yaml -cam-pos 60,40,60 -o out/valley.png
```

- `-foliage` takes a preset (`temperate`, `desert` or `alpine`, five layers each) or a rules file whose keys `kiln spec foliagerules` lists. Each layer names its mesh, its density in instances per m² or its spacing, its slope and altitude limits, its scale range and its draw distance.
- A mesh `tree:<preset>`, `grass:<preset>` or `rock:<preset>` is built with `kiln gen mesh tree`, `kiln gen mesh grass` or `kiln gen mesh rock` and written beside the terrain once, however many layers use it. Any other mesh is a model path from `-out-dir`, the project root that the terrain file's paths are relative to, or an NSGo Game primitive.
- A layer's density map, `<name>.<layer>.density.png` on the heightmap's grid, is the summed weight of the export layers its `splat` names, times its `maps` conditions on the erosion maps (`flow<0.4`, softened like a `-layer-rules` condition). NSGo Game keeps a candidate where a uniform draw falls below the map, then drops it outside the layer's slope and height limits. Altitude is the fraction of `-height`, which the terrain file holds in metres. Presets name the splat layers of both the terrain's own splatmap and the `-layer-biome` of the same climate.
- `instances` lists hand-placed landmarks at world X and Z, which stand on the terrain whatever the seed. A layer without `seed` takes one from `-seed` and its name.
- The export also writes `<name>.scene.yaml`, which places the terrain. With `-json`, `foliage` reports each layer's mesh, density map, mean density and the instances NSGo Game's own scatter places at full density.
- It warns `foliage-density-empty` for a layer whose density map is 0 everywhere, and `foliage-over-budget` when a layer passes its own `budget` or all of them pass `-foliage-budget` (100000). It fails with `foliage-mesh-unresolved` for a mesh NSGo Game cannot load from `-out-dir`.

### Planets

`kiln gen kit planet` builds a whole planet as Blender's planet add-ons, Houdini's planet HDAs and Unity's or Godot's planetary terrain plugins do: a cube whose six faces are split into quadtree tiles and bent onto a sphere, each tile a chain of LOD meshes, with an ocean shell, biome splatmaps and a scene that places it all.

```sh
kiln gen kit planet -seed 3 -noise ridged -ocean 0.6 -out-dir out/planet -json
kiln gen kit planet -radius 5000 -max-elevation 250 -level 2 -lods 4 -atmosphere golden-hour -out-dir out/moon
kiln render out/planet/planet.scene.yaml -device cpu -o out/planet.png
```

- Faces are bent by the spherified cube mapping, which keeps every cell within about 1.3 times the area of the others where normalizing the cube would leave 5 times. Vertices on shared edges come out bit-identical from both tiles at the same LOD, across face seams too.
- Each tile's LODs halve its resolution and keep every other vertex. A skirt hangs from every tile edge toward the centre, by default 1.5 times as deep as the widest gap any pairing of LODs opens along an edge, so neighbours at different LODs never show a crack. `planet.json` lists each tile's bounds, neighbours and LODs with their geometric error and the screen size to switch at, as `kiln terraintile` does.
- Relief is seeded 3D noise on the unit sphere, so it has no seams or pole pinches. The sea level is set so `-ocean` of the surface lies under it, measured on directions spread evenly over the sphere, and every surface point stays between `-radius` and `-radius` plus `-max-elevation`.
- Biomes use `kiln splat -rules`: altitude is the fraction of `-max-elevation`, and latitude, 0 at the equator and 1 at the poles, is the one data map (`ice=0.4-1:0-0.8:0:2:latitude>0.82`). Each tile carries the weights in its vertices (`_SPLAT`, then `_SPLAT1` past four layers) and in `tiles/<tile>_splat<N>.png`, and its vertex colours blend the layers' preview colours; `preview.png` maps the whole planet.
- `preview.glb` merges every tile's coarsest LOD and the ocean into one model.
- `-atmosphere` records a Nishita sky preset, its atmosphere scaled to the planet, on the scene's `atmosphere` object and in `planet.json`, for renders from the surface (`kiln render -sky-preset`) and for engines. The scene seen from space keeps a dark sky: NSGo Game's physical sky takes a planet's size and atmosphere (`sky.atmosphere`), but as a background seen from one altitude it cannot wrap the planet's own geometry.
- Planets are not eroded: droplet erosion runs on one flat grid, and eroding six faces apart would tear their seams.

### Fantasy world maps

`kiln fantasymap` draws an illustrated world map for an RPG or strategy game, as Azgaar's Fantasy Map Generator and Wonderdraft do, and hands the game its kingdoms, settlements and rivers as data.

```sh
kiln fantasymap -seed 7 -o out/world.png -json
kiln fantasymap -seed 7 -style atlas -kingdoms 8 -towns 40 -layers out/world-layers -worldmap out/world.worldmap.yaml -o out/atlas.png
kiln fantasymap -from out/valley.height.png -sea 0.4 -style ink -o out/valley-map.png
```

- The land comes from `kiln terrain`'s generators: its hills style for the continents, sinking into the sea along a ragged margin inside the frame, ridged by its mountains style and worn by its droplet erosion. `-from` draws a heightmap instead, any file `kiln terrain -heightmap` reads, at its own aspect unless `-size` is given. The sea level is set so `-sea` of the map lies under water.
- Every depression is filled so each land cell drains strictly downhill, and basins the fill raises deeply become lakes that drain through their outlet. Rivers follow the drainage from where enough rain has gathered to the sea, a lake, or the river they join, widening with their flow from a hairline at the source.
- Biomes come from height, moisture (noise, nearness to water and a wetter west) and temperature (cold in the north and on high ground). Mountain and hill glyphs stand on the highest tenth and the next sixth of the land; forests, taiga, rainforest, swamps and deserts get trees, tufts and dunes, all drawn back to front so nearer glyphs overlap.
- Each of the `-kingdoms` grows from a capital on habitable land by least cost, slowed by slopes, mountains, rivers and most by the sea, so borders follow ranges and rivers and every land cell, islands included, belongs to one. `-towns` more settlements go on the most habitable land, by rivers and coasts, kept apart; names come from syllables of a culture each kingdom draws from its climate.
- Labels go where they overlap no other label, settlement, the compass rose or the scale bar: kingdom names first, then capitals, towns and villages, then the open seas. A label with no free place is left out and counted in the notes.
- `-style parchment` inks sepia on aged paper, `atlas` colours the kingdoms over a blue sea with a graticule, and `ink` draws black pen on white. The same flags and seed write the same bytes.
- `-json` lists the kingdoms (name, colour, capital, share of the land), the settlements (name, kind, pixel position, kingdom, coastal or riverside, label box), the rivers (points from source to mouth, flow, where they end), the named seas and the biomes, in image pixels with y down. `-layers` writes `land.png`, `biome.png` in the biome colours the JSON lists, `region.png` with each land pixel's kingdom ID plus one in 16 bits, `height.png` and `labels.png`, all aligned with the map.
- `-worldmap` writes the settlements as an NSGo Game `worldmap` file: a room and a marker of the settlement's kind per settlement in the `world` area, so the game can reveal towns as they are discovered over the drawn map. The format holds only rectangular rooms, so the coasts, borders and rivers stay in the image and the JSON.

### Streaming budget

`kiln perf out/level-chunks/chunks.json -radius 32 -target mobile` reads the chunks `kiln partition` wrote and reports, at each player position, the memory resident at once: the meshes and textures of every chunk within the load radius, each mesh and image counted once however many chunks carry a copy, against the target's VRAM budget or `-max-vram-mb`. `-strict` fails when any position is over.

- Positions are each chunk's floor centre, points every `-step` along `-path` (a JSON array of points, or an object with `points` or `waypoints`), or the shortest walk on a `kiln navmesh -o` mesh from `-from` to `-to`.
- Each texture needs only the mip whose texels are no smaller than a screen pixel at `-resolution` and `-fov`, seen from `-eye-height` above the position at its nearest surface using it, so distant chunks hold low mips. The report gives both that streamed total and the full-resolution total, and the textures and mips at the worst position.
- Sizes are the block-compressed footprints of `kiln texaudit`, in `-format` or the format `kiln texsettings` gives the target's platforms by default: ASTC 4x4 for `mobile` and `vr`, BC7 otherwise. A part without UVs keeps its textures at full resolution.

### Quality tiers

`kiln budgetfit -quality-config` turns the platform budgets into an NSGo Game quality configuration (`pkg/quality`, read by `quality.ParseConfig`), as Unity's Quality Settings and Unreal's Scalability groups and Device Profiles do: low, medium and high presets measured on the fitted models, and device rules that start each `-profile` platform at the preset it fits.

```sh
kiln budgetfit hero.glb -profile mobile,web,desktop -out-dir out/fit -quality-config out/quality.yaml
kiln budgetfit hero.glb -profile mobile,web,desktop -out-dir out/fit -quality-config out/quality.yaml -quality-atlases assets/hud.json -quality-particles assets/sparks.particles3d.yaml,assets/explosion.effect.yaml
kiln budgetfit hero.glb -profile mobile,nsgo,desktop -out-dir out/fit -quality-config out/quality.yaml -quality-tiers low=mobile,medium=nsgo,high=desktop -quality-shadow-passes 3
```

- Each preset is fitted to one profile's budget and that profile's fitted model: `-quality-tiers`, or by default the tightest budget for low, the loosest for high and the middle one for medium. A preset's cost is the model's VRAM, triangles and draw calls, the atlases' texture memory, two triangles a particle and a draw call an emitter, as NSGo Game's renderer draws them.
- `atlas_scale` is the largest scale whose atlases fit the VRAM budget beside the model. The atlases are full-scale `-quality-atlases` files and the `<stem>@<scale>x.png` variants beside them that NSGo Game's `assets.WithAtlasScale` loads for a scale below 1, each counted as the RGBA8 image it uploads; an atlas without a variant of that scale counts at full size, as NSGo Game falls back to it. `kiln texatlas -scales 1,0.5,0.25` writes the full atlas under its plain name and its variants beside it; an atlas whose name carries `@<scale>x` is refused, since NSGo Game resolves no variant of a name that already carries a scale.
- `shadows` stay on while drawing every part again in each of `-quality-shadow-passes` shadow passes (1 by default, the cascade count for a cascaded map) leaves the triangles for NSGo Game's default particle share at that level, within the draw calls and triangles.
- `particle_scale` is the largest scale, in hundredths, at which `Preset.Particles` of each emitter's live cap fits the triangles left. The emitters are `-quality-particles` 3D emitter files and the `emitters3d` of effect files, which count only at the levels their `minQuality` lets them play; an unset `maxParticles` counts as 256, NSGo Game's default.
- `resolution_scale`, `effects`, `bloom`, `ssr` and `auto_exposure` are NSGo Game's `quality.DefaultPreset` values, since Kiln's budgets measure no fill rate or post-processing. A lower preset never takes a larger scale or shadows the one above it lacks.
- Each `-profile` platform lands on the most capable preset its own model fits, and the report says what each preset above it exceeds. `web` writes rules for browsers on phones, tablets and desktops, placed first; `mobile` for phones and tablets; `desktop` for desktops. NSGo names no VR headset, console or other profile, so those start where `quality.Classify` places them.
- A platform even the low preset exceeds is `quality-no-preset-fits` and starts at low; a preset over its own profile's budget at its cheapest is `quality-preset-over-budget`. Neither changes the exit code; both name what no preset scales, the model's own draw calls and triangles or emitters that always play.

## Animation

kiln animates a scene with NSGo Game's timeline cutscenes (`*.cutscene.yaml`, version 2, `kind: timeline`) and the animation resources they play (`*.animation.yaml`): the same files an NSGo Game project plays at run time, read by NSGo Game's own parsers and posed by its timeline player. A file NSGo Game does not accept is an error with its line (`anim-parse`, `keys-invalid`). Lengths are durations such as `2s` or `500ms` in the cutscene and seconds in an animation file; angles are **radians**, as in the scene.

<!-- kiln: pedal.cutscene.yaml scene=pedal.scene.yaml flags=-loop -->
```yaml
version: 2
kind: timeline
scene: pedal.scene.yaml
length: 2s
tracks:
  - id: pedalling
    kind: animation
    target: crank
    clips:
      - {start: 0s, duration: 2s, animation: pedalling.animation.yaml}
  - id: bob
    kind: animation
    target: hip
    clips:
      - {start: 0s, duration: 2s, animation: bob.animation.yaml}
  - id: leg
    kind: ik
    upper: hip
    lower: knee
    end: ankle
    clips:
      - {start: 0s, duration: 2s, target: pedal_r_foot, pole: [0.6, 0.8, 0.1]}
```

<!-- kiln: pedalling.animation.yaml -->
```yaml
type: animation
version: 1
length: 2
tracks:
  # Two turns of the crank, -4π radians, in 2 s; each pedal turns back as much, so it stays level.
  - property: rotZ
    keys: [{time: 0, value: 0}, {time: 2, value: -12.566371}]
  - target: pedal_l
    property: rotZ
    keys: [{time: 0, value: 0}, {time: 2, value: 12.566371}]
  - target: pedal_r
    property: rotZ
    keys: [{time: 0, value: 0}, {time: 2, value: 12.566371}]
```

<!-- kiln: bob.animation.yaml -->
```yaml
type: animation
version: 1
length: 1
loop: true
tracks:
  - property: "y"
    keys: [{time: 0, value: 1, interp: sine_in_out}, {time: 0.5, value: 1.01, interp: sine_in_out}, {time: 1, value: 1}]
```

- `length` is the clip. `-fps` (12 unless given) sets the frame rate: the clip has round(length × fps) frames, and frame n (1 to frames, as in `frame-000001.png`) is posed at t = (n-1)/fps, computed from the whole number n.
- `-loop` says the clip repeats, so the pose at t = length must equal the pose at t = 0; the last frame is not a copy of the first, and the length must be a whole number of frames. kiln then checks the seam (`loop-seam`) and the GIF repeats.
- `scene` names the scene file from the cutscene's directory, or from a directory above it, as in an NSGo Game project whose paths start at its root; the `animation` paths start from the same directory. A cutscene whose `scene` does not name the scene being rendered still plays, with a warning (`anim-scene-mismatch`).
- An `animation` track plays its clips' animation files (or `gltfClip` names on a glTF model) on `target`, and an animation track that names its own `target` moves that object instead. Keys are the values of the scene file's transform fields (`x`, `y`, `posZ`, `rotX`, `rotY`, `rotZ`, `scaleX`, `scaleY`, `scaleZ`) or 3D property paths (`light.*`, `camera.*`, `material.*`, `morph.*`), not offsets from them, with `time`, `value` and `interp` (`linear`, `step`, `smooth`, `bezier`, `sine_in_out` and the other easings). A spin is a linear rotation over whole turns. An animation with `loop: true` repeats inside a longer clip, so it must end where it starts, or for a rotation a whole number of turns from it (`cycle-seam`). A track's `extrapolate` (`linear`, `cycle`, `cycleOffset`, `pingPong`) continues past its last key only up to the animation's `length`; a clip that plays it longer holds from there (`extrapolate-held`), so set `length` to the time the clip plays.
- An `ik` track solves a two-bone chain (`upper`, `lower`, `end`) or a multi-joint `chain`: each clip aims the end joint at its `target` object or `targetPos` world point. For two-bone IK, the knee bends towards `pole`, a world point; put it in the plane of the leg, in front of the knee, so the knee cannot flip. It stays put while the character moves, so a leg that walks past it flips, and `ik-flip` says so. `easeIn` and `easeOut` blend the solve in and out; kiln measures a two-bone chain only where its clip holds at full weight.
- `actor` (`move3d`), `activation`, `aim`, `splineik`, `copy`, `driver`, `parent`, `spring`, `stretch` and `ragdoll` tracks play as in NSGo Game. 2D actions are refused (`anim-rejected`). Without a companion [animation graph](#animation-graphs), a `state` clip or a `move3d` clip's `state` plays the model's uniquely matching glTF animation once from the start of the clip. A missing or ambiguous name, a nonzero crossfade or an explicit animation track on the same actor leaves the state to the game and reports `anim-unsupported`. The move still plays. For graph transitions see [Animation graphs](#animation-graphs). A `simulation` track replays the scene’s `body3d` and `collider3d` components with the engine’s default physics settings, and reports `anim-unsupported` if it finds no dynamic rigid bodies; `sound` and `music` clips are not heard, but a `source` file that does not exist is `missing-asset`.
- A scene object's `cloth3d` component runs from its rest mesh at t = 0. Set `width`, `height`, `cols` and `rows` for the sheet. For a hanging curtain, rotate it by 1.5707963 radians around X and set `pins: [topLeft, topRight]` and `wind: [0, 0, 3]`. Set `selfContact: true` to separate non-neighbor particles on one sheet. Start with `particleRadius` near half the vertex spacing, such as `0.0625` for a 1 m × 1.5 m sheet with 8 columns and 12 rows. For fast folds, set `sweptSelfContact: true` to check particle paths within each solver substep. If triangles cross between particles, set `meshSelfContact: true` in Kiln or Preview. It includes swept particles and checks moving vertices against faces and edges against edges. All three modes default to off. Mesh contact costs more and cannot untangle existing overlaps or resolve persistent coplanar sliding. For multiple sheets, set `contactGroup: layers` on each sheet that should collide. Each named group enables mesh contact and uses the highest rate, substep count and iteration count of its members. Each sheet keeps its wind, pins and collision masks. Simulation runs independently of output FPS. Seeking backwards replays from rest. Skinned garment meshes continue to follow their bones.
- `particles3d` emitters play from t = 0: a scene emitter with `autostart: true`, replayed at 60 Hz to the pose time (one without autostart never emits, `particles-idle`), and a `control` track's `particles3d` clip, an emitter of its own placed on the clip's `target`. An emitter holds no particles at t = 0, so render a scene of particles with `-anim` and a later `-t`.
- A `camera` track (`shot`, `move`, `orbit`, `dolly` and `useCamera`) takes over the view once its first clip starts, as NSGo Game's timeline player places it: the latest clip to have started holds the view, kept at its last pose after it ends until another clip starts, a later camera track wins over an earlier one, and `blendOut` blends from that shot into the scene's current camera over the end of the cutscene. Before the first camera clip starts, kiln renders through the scene's current camera, or the one `-camera` picks. `render -json`, `inspect -json` (in `camera`) and each frame of `manifest.json` name the camera track a frame was framed through as `cameraTrack`; while a camera track holds the view, `inspect`'s `camera` has no `object`.
- `export -cameras` writes each camera track into a `.fbx`, `.usda` or `.usdz` as a camera of its own, keyed at `-fps` with its transform, focal length, film gate, clipping and focus, for Unreal Sequencer or Unity Timeline. The focal length is the one that gives the track's field of view on its sensor (36 × 24 mm unless a clip with `focalLength` names another) fitted to the 16:9 frame, so clips keyed by `fov` export a lens too. NSGo Game's cutscenes have no focus or aperture field, so those live in a lens sidecar beside the cutscene, `<stem>.lens.yaml`, which `camtrack -focus-target` and `-fstop` write (`version: 1`, `cameras: {<track id>: {focusTarget: <object id>, fstop: 2.8}}`); without one, the camera focuses on the point its clip looks at, and `export -focus-target` overrides both. The `.fbx` has no f-stop, since FBX cameras have no such property.
- `export -sequence godot|unity|unreal` writes the one `-anim` cutscene beside a `.glb` or `.fbx` as that engine's cinematic: each perspective camera track keyed at `-fps` (transform, field of view or focal length, clipping, focus as `-cameras` finds it), the camera cuts, which run from the first clip of a track that is not a `shake` until a later track in the file starts, the scene objects each track drives, and the signal markers. It samples each camera track on its own as `-cameras` does, so a `move` clip without `fromPos` starts from the scene's camera rather than the previous track's pose, and a shake on another track is left out. Godot gets `<stem>.sequence.tscn`, a scene that instances the model and plays the cameras, cuts (`Camera3D.current`), the model's own clip and a method track calling each marker by name on the root, which needs a script with those methods; Godot's non-physical camera has no focus distance, so it is keyed into `metadata/focus_distance`. Unity gets `<stem>.sequence.anim`, an AnimationClip that needs no package, keying the cameras, `Camera.enabled` at each cut and an AnimationEvent per marker that calls the method of its name on the root, with `<stem>.sequence.unity.json` and an editor script, Tools > Kiln > Build Sequence, that creates the cameras and an Animator Controller and places the model playing its clip; focus distance and aperture take effect in HDRP with Unity 2022.2 or later. A Timeline asset would need the Timeline package's script GUIDs written by hand, so a team that wants one builds it from the clip and the JSON. Unreal gets `<stem>.sequence.unreal.json` in centimetres and Unreal's axes and an editor script, run with `py <stem>.sequence.unreal.py /Game/<folder>`, that builds a Level Sequence through the Sequencer scripting API: spawnable CineCameraActors with filmback, focal length, manual focus and aperture, a Camera Cut track, a possessable binding for each level actor labelled after a driven object, and a marked frame per marker, since Event track endpoints are Director Blueprint functions a script cannot author. Every engine expects the model at the origin, unrotated, imported with its default axis conversion; the object animation itself plays from the model's clip.
- `export -o out.abc`, of a scene or a model file, and `clothsim -format abc` write an Alembic geometry cache for Houdini, Blender, Maya or Unreal: one clip, the `-anim` cutscene or a model clip, sampled at `-fps`, with an Xform and a constant-topology PolyMesh for each mesh part whose positions match a `meshcache export` `.pc2` of the same clip and `-space`, each mesh in its node's space under the node's world matrix (`object`, the default) or in world space (`world`). `haircard -groom out.abc` writes the cards' centrelines and widths as an Unreal groom; its `groom_*` attribute layout is inferred from open-source groom writers, since Epic's specification could not be checked. Kiln writes metres, so Unreal imports both at scale 100. Every archive Kiln writes reads back as it was written (see Alembic caches).

### Storyboards and animatics

`kiln storyboard` boards a cutscene for previs review: one rendered panel per shot, captioned with its number, camera, frames and times, in a grid PNG, and with `-animatic` a GIF that holds each panel for its shot's length.

```sh
kiln storyboard examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 320x180 -animatic out/pelican-animatic.gif
kiln storyboard chase.scene.yaml -anim chase.cutscene.yaml -cols 4 -json > shots.json
```

- A shot runs from one camera cut to the next. The view is held as [camera tracks](#animation) hold it when frames render: a cut is a frame where a later camera track takes over, or where a `shot`, `useCamera` or `hold` clip starts and places the camera anew; `move`, `orbit`, `dolly` and `shake` clips continue the shot before them. Frames before the first camera clip are a shot of the scene's camera.
- A shot is named after the camera of its `useCamera` clip, else its clip's `label`, else its track's `id` or `name`; the scene camera's shot after its object id.
- When one camera holds the whole cutscene, as in the pelican example, the shot is split into `-beats` even panels (6 by default) or a panel every `-every` frames.
- Each panel is the shot's middle frame at `-size` (480x270 by default), rendered as `kiln frames` renders it; the sheet is `-cols` panels wide (3 by default) and is written to `-o`, `out/<scene name>-storyboard.png` by default.
- The animatic shows each shot for its frames at `-fps`, rounded on the running total so it lasts as long as the cutscene, and loops with `-loop`.
- `-json` lists the shots: `index`, `start` and `end` frames, the `frame` shown, `startSeconds`, `endSeconds`, `seconds`, `camera` and `track`, with `split` saying whether the panels are `cuts`, `beats` or `every`.

### Posing a glTF model's joints

The joints of a skinned `.glb` are nodes of the model, not scene objects, so a track names them by node path: `<object>/<node name>`, where `<object>` is the object with `model:`, or `<object>/#<index>` by glTF node index when the name is empty, starts with `#`, contains `/`, or is shared by several nodes. Every field of a track or clip that names an object takes them, such as a `parent` clip's `parent` (to hold a prop in a hand), an `aim` or `copy` clip's `target` and a spring's `colliders`, as does an animation file's `target` and `inspect -track`. `kiln inspect -skins` lists each skin's joints with the id to use, its parent joint, its rest position and the share of the skin's weight it carries.

This arm is skinned by envelope to three joint objects, and `kiln export arm.scene.yaml -o arm.glb` writes it as a glTF skin whose joints are the nodes `shoulder`, `elbow` and `wrist`:

<!-- kiln: arm.scene.yaml export=arm.glb -->
```yaml
version: 4
name: Arm
layers:
  - name: arm
    objects:
      - id: cam
        "y": 0.8
        posZ: 4
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: shoulder
        "y": 0.1
        children:
          - id: elbow
            "y": 0.5
            children:
              - id: wrist
                "y": 0.5
      - id: sleeve
        "y": 0.6
        mesh: capsule
        skin:
          joints: [shoulder, elbow, wrist]
```

A scene places the model as `puppet`, and a cutscene bends its joints toward a goal with an `ik` track and turns the wrist with an animation clip:

<!-- kiln: puppet.scene.yaml -->
```yaml
version: 4
name: Puppet
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.8
        posZ: 4
        camera:
          fov: 45
          current: true
      - id: key
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: puppet
        model: arm.glb
      - id: goal
        x: 0.6
        "y": 0.7
```

<!-- kiln: reach.cutscene.yaml scene=puppet.scene.yaml -->
```yaml
version: 2
kind: timeline
scene: puppet.scene.yaml
length: 1s
tracks:
  - id: reach
    kind: ik
    upper: puppet/shoulder
    lower: puppet/elbow
    end: puppet/wrist
    clips:
      - {start: 0s, duration: 1s, easeIn: 500ms, target: goal, pole: [0, 0.6, 1]}
  - id: twist
    kind: animation
    target: puppet/wrist
    clips:
      - {start: 0s, duration: 1s, animation: twist.animation.yaml}
```

<!-- kiln: twist.animation.yaml -->
```yaml
type: animation
version: 1
length: 1
tracks:
  - property: rotY
    keys: [{time: 0, value: 0}, {time: 1, value: 0.5}]
```

kiln renders, checks, inspects and exports the pose, and the skinned sleeve's bounds follow the joints. NSGo Game's timeline player and `game check` resolve node paths the same way, so the cutscene plays in the game as it does in kiln, a `spring` track included, whose player walks from its tip up to its root through the model's joints.

<!-- kiln: output inspect puppet.scene.yaml -skins -->
```text
scene: 4 objects, 1 drawables, 2048 triangles, 1 lights, 2 cameras
bounds: [-0.5, -0.4, -0.5] to [0.5, 1.6, 0.5]
asset: 2048 triangles, 1122 vertices, 1 materials, 1 draw calls, 3 bones, 0 morphs, 0 textures
  materials: material_0
camera: view at [0, 0.8, 4] looking [0, 0, -1]
light: key directional
islands: 1, 0 not grounded
skin puppet "sleeve": 3 joints, 1 parts, 1122 vertices, up to 3 influences per vertex, 0 invalid weights, 0 with influences past the fourth dropped
  joint 0 puppet/shoulder: parent -1, rest [0, 0.1, 0], 759 vertices, weight share 0.4992
  joint 1 puppet/elbow: parent 0, rest [0, 0.6, 0], 759 vertices, weight share 0.3257
  joint 2 puppet/wrist: parent 1, rest [0, 1.1, 0], 462 vertices, weight share 0.1752
```

### Rigging a mesh

`kiln rig` fits a humanoid, quadruped, bird, serpent, hexapod or spider skeleton to an unskinned mesh, such as a generated or scanned character or a sculpt written as an `.obj`, and weights the mesh to it, so `kiln retarget` and `gltfClip` animate it:

```sh
kiln rig goblin.obj -o goblin-rigged.glb -preview goblin-weights.png
kiln retarget -from knight.gltf -to goblin-rigged.glb -o goblin-walk.glb
kiln rig wolf.obj -template quadruped -o wolf-rigged.glb
kiln rig viper.obj -template serpent -segments 12 -map-out viper.bonemap.yaml -o viper-rigged.glb
```

`-outfit` is experimental and opt-in: with `-body`, it swaps a generated model's clothing for garments from a piece library fitted to the template body and the concept views. The pieces are clean cel geometry but not yet as full as the generated clothing, and they intersect the body more in motion, so `kiln rig` and `kiln character` keep the generated clothing unless `-outfit` or `parts.outfit` asks for the library. `-outfit-fit mesh` fits the pieces to the generated clothing they replace, keeping its volume with the library's clean geometry; it still intersects the body more than the generated clothing in motion. `-cloth-from mesh`, with `-body` and instead of `-outfit`, keeps the generated clothing's design and weights but rebuilds it as clean cel clothing: shards dropped, its shading smoothed, the texture redrawn in the concept's flat colours with its light trim lines and a drawn wave border on the skirt's band, the collar's stripes drawn along its edge, the outermost skirt layer drawn sheer, and the boots, bracelet, brooch, buttons and back bow swapped for library pieces fitted to it.

Use `-body -compact-fingers` when the target limits skin joints. Kiln keeps the thumb metacarpal and the other fingers’ proximal joints, merging each finger’s weights there. Each finger can still move as a unit. Existing joints stay intact. A standard 52-joint template with eight four-joint skirt chains drops from 84 to 64 joints. Other chains can raise the count. Verify the exported file with `kiln check dressed.glb -max-bones 64`.

For a full outfit under a 64-joint limit, use `kiln rig parts.glb -body -outfit skirt -chains hair,skirt -compact-fingers -compact-skirt -compact-hair -o dressed.glb`. The four diagonal skirt chains use 16 joints. Up to five side and back hair chains use 15 joints. With the 32-joint compact template that totals at most 63 joints. The skirt has less local motion and the cheek and crown locks have no independent chains. Each compact flag is optional. A replacement skirt uses its own fitted hem for binding. Include `generated` in the outfit to retain original clothing and its existing chains where possible.

When the limit is per draw rather than per rig, as NSGo Game's 128-joint skin palette and the bone limits of mobile renderers, Unity and Unreal are, split the draws instead of removing joints: `kiln glbopt dressed.glb -max-joints 64 -o split.glb` gives every skinned draw a skin of at most 64 joints, each on its own node beside the source (`body`, `body_1`, ...) with the same transform, the same joints and inverse bind matrices, so the model poses and animates as before. Vertices on a palette border are duplicated, morph targets are split with them, and materials and attributes stay. `kiln check split.glb -max-skin-joints 64` then passes, while `kiln check -max-bones` still counts the whole rig.

For a moving skirt, run `kiln rig parts.glb -body -outfit skirt -chains skirt -o dressed.glb` on a humanoid with a toon skin part. When original clothing is retained, Kiln keeps its chains and fills missing sectors from the new skirt’s waist, middle and hem. Each added sector costs four joints including a thigh-following helper. Check the target’s bone budget. Bake the motion with `kiln clip run dressed.glb -o run.glb`, or use `-springs live` for a player that simulates VRMC spring bones. The fitted tiers share chains and follow the legs. They do not simulate collisions between individual folds.

A humanoid should stand in a T-, A- or I-pose with its arms clear of its body below the armpits, along +Y facing +Z with its left toward +X; `-up` and `-front` name the axes a model stands along and faces when it does not, such as `-up +z -front -y` for a Blender export, and the output is turned to the canonical frame. The fit voxelises the mesh (`-voxels` along its height), so holes, overlapping shells, stray parts and non-manifold edges do not stop it, and finds the crotch, armpits, neck, head top, shoulders, elbows, wrists, knees and ankles from its cross-sections and the paths through its limbs; an arm hanging at the side has its shoulder found at the top of the arm rather than at the armpit, and one whose hand rests on the hip or the thigh is followed on along its forearm to the hand, whose wrist and tip are then reported as estimated. The bones carry the humanoid role names `kiln retarget` maps by, from `Hips` to `RightFoot`, plus `LeftShoulder` and `RightShoulder` clavicles, which retargeting leaves at rest; the head turns about the skull base, above the jaw line, so the whole face turns with it. Clothing is not taken for limbs: an arm is followed only where it leaves the torso at the shoulder, so a wide skirt is not mistaken for one, and a skirt or dress rides `Hips`, so a raised knee passes through it rather than tearing its layers apart. `-chains hair,skirt` adds chains of three joints all round the skirt and down the hair in every eighth of the way round the head that it hangs in, so a bob's sides and back swing apart, plus one up a lock standing out from the top of the head, such as an ahoge (`Skirt<n>_0` to `_2` under `Hips`, `Hair<k>_0` to `_2` under `Head`, k counting eighths from the front toward the character's left, and `Hair9` for the lock), for `kiln clip` springs or spring tracks to swing. The face stands out of the skull as hair does and cannot be told from the locks lying against its cheeks by shape alone, so the face's eighth never gets a chain and the eighths either side of it, the locks framing the face, get theirs only when the model marks its skin, as `kiln mesh -toon` does by naming its parts `face` and `skin`; marked skin is never weighted to a hair chain, so the face turns with the head however the locks swing. Hair need hang only a little below the head's pivot for a chain once the hair at the back hangs well below it, and as far as that otherwise, so a bald head's ears and jowls get none; each skirt chain hangs from a helper joint, `Skirt<n>_root`, at its root's place, which carries the skirt's top where it blends into the chain and which no spring turns, for `kiln clip` to key as a game rig's skirt helper bones are keyed; left unkeyed, it moves with `Hips`. The `.glb` also carries them as `VRMC_springBone` springs, the one setup `kiln clip` bakes, `kiln vrm` exports and NSGo Game and VRM runtimes simulate as they load the model (see [Generating and editing clips](#generating-and-editing-clips) for how it is tuned); `-json` reports them as `springBones`, and `kiln mesh` keeps them through its edits. Each vertex is weighted to at most four bones by distance through the inside of the mesh, not through the air, so an arm resting against the body or two touching legs do not pull on each other; parts that stand off the body by no more than two voxels, 1.25% of its height at the default `-voxels`, as a lay figure's segments do at its joints, are joined to it first, and parts no bone passes through, such as a floating hat, are weighted by straight-line distance. A shoe or boot is rigid: below the ankle it follows the foot alone and above it the shin, blending over a short band at the ankle, so a planted foot under a bending knee keeps its sole on the ground. Where smoothing leaves hair and the skin of the nape sharing weight, the lesser share moves onto `Head`, so the hair's swing drags the neck less. A rigid part a hand holds, such as a bow or a sword fused into a generated mesh, is one the surface joins to the body only at the hand and that runs on past the hand and stands off the body, unlike a flap of a garment the hand touches, or a separate part the hand closes round that touches the body nowhere else; it is kept out of the arm's fit and bound wholly to the hand's joint, so it moves without bending, and `-json` lists each as `props`.

`-template quadruped` fits an animal standing on four legs with its head toward +Z: a spine of `Hips`, `Spine`, `Chest`, `Neck` and `Head` along the path through the body from the tail tip to the nose, a tail of `Tail1` to `Tail3`, front legs of shoulder blade, upper and lower leg, foot and toe (`FrontLeftShoulder` to `FrontLeftToe`) and hind legs of upper and lower leg, foot and toe (`HindLeftUpperLeg` to `HindLeftToe`). The legs are found standing apart on the ground and the joints placed along each leg's centre at shares of its height. The bones are named for NSGo Game's quadruped profile roles, with the tail as its `Tail` chain, so a game's quadruped bone map guesses them all; `kiln retarget` maps humanoid roles, so it carries humanoid motion onto the spine alone unless a `-bone-map` pairs the bones directly, and `kiln clip quadruped` animates it as it is.

`-template bird`, `serpent`, `hexapod` and `spider` fit creatures that spread, sprawl or lie wider than they stand tall, so their voxels count along the longest extent. A bird, hexapod or spider is split into its trunk, the solid a ball of half its depth fits through, and the limbs leaving it, each followed along its medial path. A bird's two limbs on the ground are digitigrade legs (`LeftUpperLeg` inside the body, `LeftLowerLeg`, `LeftFoot`, `LeftToe`), one reaching out to each side a wing (`LeftWingUpper`, `LeftWingLower`, `LeftWingHand` and two primaries, `LeftWingPrimary1` to the tip and `LeftWingPrimary2` to the trailing corner), and the largest forward and back the neck (`Neck1` to `Neck3`, `Head`) and a tail fan (`Tail` with `TailFeather`, `TailFeatherLeft` and `TailFeatherRight`), on `Hips`, `Spine` and `Chest`; a wing folded against the body is laid along its side with a warning. A hexapod or spider needs six or eight limbs on the ground, half each side, numbered in pairs from the front, each of three bones (`Left1UpperLeg`, `Left1LowerLeg`, `Left1Foot`) bent at its sharpest bends, off `Thorax` with `Head` and `Abdomen` split at the narrowings of the body. A serpent lies along its length: `-segments` spine bones (`Spine1`, the root, at the neck, to `SpineN`) share its medial axis between the neck and the base of a tapering tail, with `Tail`, `Head` and a `Jaw` under it; the head is the thicker end, or the one toward +Z. Coils that touch fuse in the voxels, so rig a serpent laid out straight or in open curves. These bones have no NSGo Game profile, so `-map-out` writes a bone map with a custom profile named for the template, its roles the bones themselves, for the `-map` of the commands that take one; it writes the humanoid or quadruped profile for those templates.

`-face-bones eyes,jaw,lids,brows,cheeks,lips` adds face bones fitted to the character's own head, for rigs that move the face by bones rather than blend shapes, such as mobile, VRM and Unity Humanoid avatars; it rigs the mesh or takes a model already rigged with `Hips` and `Head`. `LeftEye` and `RightEye` go at the centres of loose, roughly spherical eyeballs in the front of the head, looking out through the iris or the eyeball's lesser material, and each eyeball, with what lies on it, follows its eye alone. A head whose eyes are fused into its surface has no eyeball to find, so its eyes are skipped rather than guessed. `Jaw` goes at the hinge behind and above the mouth's corners and takes `Head`'s weight below the mouth line, softening into the cheeks past the corners and leaving the neck below a small band under the chin; the line is the lips' open seam or the fold between closed lips, or `-mouth-line y=<h>`, which places the lips and cheeks too. `lids` adds an upper and a lower lid joint per eye, pivoting at its centre, where skin hugs the eyeball above and below it. `brows` adds `LeftInnerBrow`, `LeftOuterBrow`, `RightInnerBrow` and `RightOuterBrow` over the eyes and `cheeks` adds `LeftCheek` and `RightCheek` below and outside them toward the mouth line, placed from the eyeballs or, on a head without loose ones, by a head's usual proportions (`from` in the report says which); `lips` adds `UpperLip` and `LowerLip` either side of the mouth line, the lower one under `Jaw` so it opens with the jaw, and `LeftLipCorner` and `RightLipCorner` at its ends. Each of these takes a soft region of the face's front on its own side of the face and of the mouth line, sharing `Head`'s and `Jaw`'s weight there, so a Left joint's weights mirror its Right partner's; on a coarse head a region may hold no vertex, which its `vertices` reports as 0. A kind the head does not show, such as lips with no mouth line, is reported as `rig-face-bone-skipped` and listed with the reason in `-json`'s `faceBones`. `kiln rigik -look-at` turns the eyes after the head, and `kiln clip import-settings` maps the jaw and eyes to the Unity avatar.s optional slots.

`-face-shapes arkit,visemes` adds ARKit's 52 blend shapes and the 15 visemes to the rigged character in the same run, as [`kiln mesh -add-shapes`](#preset-face-shapes) generates them, on a model it rigs or one already rigged; it looks for the face on +Z, the side kiln rig turns a character to face, or on a model that came skinned on the side `-front` names, `+z` or `-z` for one facing away, such as a VRM 0.x avatar, or without `-front` the side its skeleton faces, `+z` when it does not tell, and reports the shapes under `shapes` and their landmarks under `face`. The shapes ride the skin, so face capture and lip sync drive them while the bones pose the head.

```sh
kiln rig hero.obj -face-bones eyes,jaw,lids,brows,cheeks,lips -face-shapes arkit,visemes -o out/hero-face.glb -json
```

What the mesh does not show, such as arms fused to the torso or a robe hiding the legs, is placed from body proportions with a `rig-landmark-estimated` warning; a mesh that seems to face backwards is `rig-orientation-suspect`. `-preview` renders the weights, each bone in a colour listed with the bones in `-json` and blended where bones share a vertex, so a joint that pulls on the wrong part shows; `kiln render -shading weights` draws any skinned model the same way, posed. Move joints that are off with `-landmark name=x,y,z`, in the loaded model's frame and repeatable: a humanoid's crotch or armpit refits the joints found from it, any other landmark moves only itself. A mesh that is already skinned is refused; rig its rest pose written with `kiln mesh -o <file>.obj` instead.

The output's skin is checked as `kiln check` checks any skin in a scene: vertices with no weight (`skin-vertex-unweighted`), vertices weighted to joints far apart in the hierarchy such as a hand and a foot (`skin-weight-bleed`), and joints outside the mesh they bend (`skin-joint-outside`).

### Wrapping a template onto a scan

`kiln wrap` fits a rigged template onto another mesh of the same kind of shape, such as a scan or a generated body, and keeps the template's topology, UVs, skin weights, skeleton and morph targets, so the result takes the template's clips and texture layout with the target's shape:

```sh
kiln wrap base.glb scan.glb -o fitted.glb -json
kiln wrap base.glb scan.glb -landmarks scan.landmarks.yaml -auto-landmarks humanoid -bake-texture -o fitted.glb
```

- The template is first aligned to the target by its landmarks with a similarity transform, or without any by their principal axes followed by ICP; `-align` picks one. It is then deformed by optimal-step non-rigid ICP, stiff at first and looser at each of `-steps` steps between the two values of `-stiffness`, and finally projected onto the target with smoothing (`-project`, `-smooth`).
- A match is dropped when the normals differ by more than `-max-angle` degrees, when it is farther than `-max-dist`, or when it falls on the edge of a hole in the target, so holes and open scans do not pull the surface in.
- A `*.landmarks.yaml` pairs points of the two meshes, each a `vertex` index or a `point` in the model's frame (`kiln spec landmarks`). `-auto-landmarks humanoid` adds the humanoid joints `kiln rig` finds in both meshes, with a weight that fades during the fit.
- The joints are moved with the surface around them, keeping their rotations, and the inverse bind matrices are recomputed, so the rest pose draws the fitted mesh and clips play on it; translation keys of the template's clips move with their joints. Morph targets follow the deformation, and normals and tangents turn with the surface. LODs are dropped.
- `-bake-texture` bakes the target's base colour onto the template's UVs, as `kiln bakemaps -maps basecolor` does.
- `-json` reports the landmark errors, the mean and maximum distance to the target both ways, flipped and degenerate triangles, the distribution of edge-length ratios and how far each joint moved. The output is the same on every run.

The fit follows the surface, not the pose: a target whose arms or legs are posed far from the template's rest, or which lacks a part the template has, such as hands, is fitted poorly there, so pose the template or the target close to each other first.

### Dismembering a character

`kiln dismember` cuts a skinned character into limb pieces a game can sever at run time, as Unreal and Unity sever setups and Blender cut workflows prepare limb loss:

```sh
kiln dismember goblin-rigged.glb -cuts auto -pieces out/limbs -o out/goblin-dismember.glb
kiln dismember knight.glb -cuts upperarm_l,forearm_r,thigh_l,neck -preview out/severed.png -device cpu
kiln dismember knight.glb -cuts upperarm_l -preview out/stump.png -focus upperarm_l -device cpu
```

- `-cuts` names the joints to cut at, or `auto` for the neck, upper arms, forearms, thighs and shins of the rig's humanoid mapping, as `kiln retarget` reads it. A cut under another one, such as a forearm under an upper arm, splits that piece again.
- Each triangle goes whole to the region whose joints weigh most on its corners, with the boundary's sawtooth filed down, so the body and the pieces hold every original triangle exactly once. Each boundary loop is closed on both sides by a cap in the `stump_flesh` material (`-cap-material`, `-cap-color`), domed by `-dome` of its radius, with UVs mapping the disc onto the unit square, the bone at its centre. A loop that is not star-shaped is closed flat instead.
- The output keeps the body on its nodes and puts each cut's piece, stump and cap on nodes of their own named `<joint>_piece`, `<joint>_stump` and `<joint>_cap`, all skinned to the same skeleton, so clips still play. Caps keep the weights of the seam they close. The stumps and caps start hidden through `KHR_node_visibility`, which NSGo Game reads, and each node's role is in its `extras`.
- The manifest, written beside the output as `<name>.dismember.json` (`-manifest`) and into the root's `extras` under `kiln:dismember`, lists per cut the nodes to `hide` (the piece and cap, and those of the cuts under it) and `show` (the stump), the `bones` of the severed limb for its ragdoll, the joint's `rest` transform, and the suggested `physics`: its mass and share of `-mass`, and the bodies of a ragdoll fitted as `kiln collision -ragdoll` fits one.
- `-pieces` writes each limb as a standalone `.glb` to spawn as a physics prop: the piece with the pieces under it and its cap, re-rooted at the cut joint, which sits at the origin. Its vertices keep only their weights on the limb's joints, renormalised, so a vertex weighted to none goes wholly to the root; morph targets are left out.
- `-preview` renders the character with the cuts severed (`-sever` picks some), each piece pulled away from its stump by `-spread` of the character's height; `-focus` frames one stump up close with its piece out of the way.
- A cut whose piece weighs little on its own joints, or that no triangle weighs most on, is `dismember-weak-boundary`; a boundary across edges more than two faces share is `dismember-non-manifold`; one that does not close into a loop is left uncapped as `dismember-cap-open`.

### Exporting a VRM avatar

`kiln vrm` writes a rigged humanoid as a VRM 1.0 avatar for VRChat-style and VTuber apps: `VRMC_vrm` with the humanoid bone map, its expressions and meta, the rig's own `VRMC_springBone`, the springs its clips were baked with, and every material as `VRMC_materials_mtoon`, toon-shaded with a thin outline.

```sh
kiln rig girl.glb -chains hair,skirt -o out/girl-rigged.glb
kiln mesh out/girl-rigged.glb -add-shapes vrm -o out/girl-face.glb
kiln vrm out/girl-face.glb -author "Ada" -o out/girl.vrm -json
```

- The arms are turned out level and that pose baked in, as VRM asks of a humanoid's rest, the clavicles taking part of the raise; `-json` reports the angle as `turned`. Blend skinning stretches a mesh where its weights change sharply, and when more than 0.1% of the triangles stretch past three times their length, which is a torn sleeve rather than an armpit, `vrm-pose-torn` names the joint they hang on. `-pose rest` keeps the rig's own pose, with a `vrm-not-t-pose` warning when it leaves an arm more than 10 degrees off the X axis.
- Expressions bind to the targets named after VRM's presets (`blink`, `happy`, `aa`, `lookUp` ...), else to the ARKit and viseme names `-add-shapes arkit,visemes` writes; presets with neither are listed as `missing` with an `export-attribute-dropped` warning.
- `-author` is required, and the licence is VRM 1.0's, restrictive until `-avatar-permission`, `-commercial`, `-redistribute` and `-modification` widen it; a generated model's service terms go in `-other-license`.
- A model with no `Hips` to `Head` skin, such as an unrigged or quadruped one, is refused with `vrm-unsupported`. `Jaw`, `LeftEye` and `RightEye` joints, which `kiln rig -face-bones` adds, map to the humanoid's `jaw` and eyes, and with eye joints the `lookAt` turns them (`type: bone`); without them, gaze is by expression.

`kiln import avatar.vrm` reads a VRM 0.x or 1.0 avatar, such as a VRoid Studio export, into a scene drawn from `avatar.vrm.glb` beside it, which `kiln vrm` writes back as a VRM 1.0 with its expressions and springs; `kiln convert avatar.vrm` writes the same model as `avatar.glb`:

```sh
kiln import avatar.vrm -json
kiln vrm avatar.vrm.glb -author "Ada" -o out/avatar.vrm
```

- The human bones' nodes take the role names `kiln rig` gives (`J_Bip_C_Hips` becomes `Hips`, a VRM 0.x `leftThumbProximal` becomes `LeftThumbMetacarpal`), so `kiln clip`, `kiln retarget` and `kiln vrm` find them; `-json` gives each bone's old name under `vrm.bones`.
- Each expression is baked into a morph target named for it on every mesh it moves, the weighted sum of the targets it binds, VRM 0.x presets under VRM 1.0's names (`joy` becomes `happy`, `a` becomes `aa`, `blink_l` becomes `blinkLeft`); `kiln vrm` binds the presets and the custom expressions to those targets and keeps their `isBinary` and override settings. Node weights and weight animations of those meshes hold the added targets at 0. Material colour and texture transform binds, which a morph target cannot hold, VRM 0.x's MToon settings, and the first-person and look-at settings and the meta, which `kiln vrm` writes anew, are listed under `vrm.dropped` with an `export-attribute-dropped` warning. The meta stays in the `.glb`, but `kiln vrm` takes its name, authors and licence terms from its own flags, so pass the original avatar's there.
- A VRM 1.0 avatar keeps its `VRMC_springBone`. A VRM 0.x avatar, which faces -Z, is turned to face +Z, and its `secondaryAnimation` becomes a `VRMC_springBone` setup: each collider group's spheres are colliders, and each bone group's root bones a spring per branch below them, the first child continuing a chain and any other starting one, with the group's stiffness, gravity, drag, hit radius and colliders. `kiln clip` bakes them and `kiln vrm` writes them back; `vrm.springs` and `vrm.colliders` count them. A VRM 0.x avatar with animations, or with Draco or meshopt compressed geometry, is refused rather than turned only in part; convert it to VRM 1.0 or decompress it first.
- The `.glb` is checked as `kiln gltfcheck` checks it, and a VRM whose glTF is damaged is refused with the first error and its place. Errors that loaders read past, such as an emission above 1, normals that are not unit vectors or a PNG declared a JPEG, are kept and listed under `vrm.dropped`.

`kiln ugc` checks a model against the published rules of a UGC platform and reports each rule's status, value and limit with the page it comes from, and with `-fix` writes an export with what can be fixed without guessing fixed. For `-platform roblox` an avatar's joints become the R15 rig under `Root` and `HumanoidRootNode` (Kiln's `Neck` becomes `Head`, the base of the neck, and joints R15 has no part for fold into the part above them), the 19 `_Att` attachment meshes are added on their parts, textures shrink to 2048 px and lengths are written in studs, which the asset's extras record; splitting the body into `_Geo` meshes and modelling cages are left to the artist and reported. `-kind accessory` and `-kind clothing` check a rigid or layered accessory against `-attachment`, clothing's `_InnerCage` and `_OuterCage` included. For `-platform vrchat` the report ranks the avatar on PC and mobile by each stat a model file carries, the worst stat setting the rank, and checks its humanoid bones, pose, eye bones and the 15 `vrc.v_` visemes; the fix turns the arms into a T-pose, renames `viseme_` shapes, merges identical materials and shrinks textures toward `-rank` on `-fit`, and writes FBX by default. Rules whose reading of a page kiln had to assume carry an `unconfirmed` note in `-json`.

```sh
kiln ugc out/girl-rigged.glb -platform roblox -fix -o out/girl-roblox.glb -json
kiln ugc out/girl-face.glb -platform vrchat -fit mobile -rank poor -fix -o out/girl-vrchat.fbx
```

### Retargeting clips

`kiln retarget` carries the clips of one humanoid model onto another rig and writes them into a copy of the target as named glTF animations, so a `gltfClip` plays them there:

```sh
kiln retarget -from knight.gltf -clip Walk -to human.glb -o human-walk.glb
```

Bones pair up by humanoid role (`Hips`, `Spine`, `LeftUpperArm` and so on), guessed from Mixamo names (`mixamorig:LeftArm`, `mixamorig:LeftUpLeg`), game-style ones (`pelvis`, `thigh_l`, `shin_l`, `forearm_r`, as in `kiln init -template skinned`) or side-suffixed ones (`Hand.R`), or read from a `boneMap` file passed with `-map` for the target and `-from-map` for the source. Each target bone turns as its source bone turns, after a rest correction that points it where the source bone points at rest, so a T-pose rig takes an A-pose rig's motion and the arms come down. When both rigs map `Hips`, the hips also travel as the source's do, scaled by the ratio of rest hip heights; without it, as on an upper-body rig, the other roles still carry over with no root motion. Target bones without a role keep their rest pose. A rig's bones are the joints of all its skins, so a body and garments sharing joints retarget as one; two skins giving one bone name to different nodes, or a bone map naming one bone for two roles, is an error. Both rigs are taken to stand on Y = 0 facing the same way. A target role the source does not map is a `retarget-unmapped` warning; source bones a clip moves that map to no role, or to one the target lacks, are listed in `dropped` and a `retarget-dropped-channel` warning, since their motion is lost; and a clip of the same name already in the target is replaced.

A `boneMap` file may name the quadruped profile or a custom one instead, as `kiln rig -map-out` writes for its templates; the other map, given or guessed for that profile, must name it too, its roles pair up likewise and chains both maps name, such as `Tail`, spread over each other. Rigs without such maps, such as creatures, tails and wings, pair their bones directly with `-bone-map`, inline or as a YAML or JSON file of the same pairs, such as the pair map `kiln retargetmap -target -pair-map` writes:

```sh
kiln retarget -from dog.glb -to wolf.glb -bone-map 'pelvis=Hips,spine=Spine,fl_upper=FrontThighL,tail1..tail3=T1..T5'
```

Each pair turns as the humanoid roles do, with the rest correction aiming each bone at its nearest paired descendant. A `base..tip=base..tip` pair spreads a chain's rotation over a target chain of any length by share of rest length, the tip turning as the source tip does. The shallowest paired source bone is the root: it travels as the hips do, unless the clip moves one of its ancestors, whose travel would otherwise tear the target root from its resting parent. Unpaired target bones keep their rest pose, and moved source bones the map leaves out are a `retarget-dropped-channel` warning. `-no-root-scale` moves the root as far as the source's moves, with or without a bone map.

glTF clip events keep their original times, payloads and data. Animated shapes match by exact target name, independent of slot order. When several animated source nodes share a shape, only a unique node-name match resolves it. Unnamed, ambiguous and unmatched shapes keep the destination defaults. Each clip's JSON report includes nonzero `events` and `morphTargets` counts.

A Biovision `.bvh` motion capture of up to 24 hours is a source too, carried over as one clip named by `-clip` or else the file's stem:

```sh
kiln retarget -from capture.bvh -clip walk -to rig.glb -o rig.glb
```

Its skeleton rests unturned at its offsets, usually a T-pose, with its lowest joint or end site on Y = 0, so the hip height ratio also converts the capture's units; rotation channels compose in their listed order and position channels set a joint's translation, as Blender reads them.

Rotations carry over but contacts do not: a target with longer legs at the same hip height takes longer strides than its hips travel, and longer forearms pull a two-handed grip apart. `-ik feet,hands` repairs both with `kiln rigik`'s two-bone solver:

```sh
kiln retarget -from walk.glb -to giant.glb -o giant-walk.glb -ik feet -keep-contacts -json
```

Feet find the source's contacts as `kiln clip events -auto-footsteps` does and stay, easing in and out over three frames, where the source foot stands scaled by the hip scale; on a clip walked in place the contact moves with the treadmill, and on a clip that loops a contact runs on over the seam, so the loop stays closed. `-keep-contacts` writes each contact's onset as a `footstep_l` or `footstep_r` event. Hands keep the left hand where the source holds it in the right hand's space, or with `-hand-target prop=<joint>`, a joint both models have, each hand not carrying the prop where the source holds it on the prop. Each clip's report gives `feetIK`, with the largest slide over one contact before and after, and `handsIK`, with the largest distance from a moved hand to its goal before and after.

Retargeting, `kiln animmirror` and body-shape morphs can leave a forearm or hand inside the torso or a shin in the other thigh. `kiln check rig.glb -anim-penetration` samples every clip at 30 fps against capsules fitted around the rest skin of the hips, spine, chest, neck, head and thighs, and warns with `anim-penetration` on the frames where a forearm, hand or shin comes within `-margin` (1 cm) of one; a pair that close at rest is not measured. `kiln clip depenetrate rig.glb -clips all -o fixed.glb` pushes the hand, or the knee of a crossed leg, out of the body on those frames, solves the limb with two-bone IK in the plane it already bends in, keeps a moved knee's foot where it was, and eases in and out over `-blend` frames (3); every other frame, curve and clip is left as it was.

`kiln clip physics rig.glb -clips all -o physical.glb -json` corrects clips toward physics against a mass model fitted to the rest skin as `kiln collision -ragdoll` fits it (`-mass`, 70 kg, or the bodies of a `-ragdoll` file). Feet and hands are planted where they rest on the ground (`-ground`, by default where the feet stand at rest) or as `takeoff` and `land` events say, and every frame with none planted is a flight. Five corrections, chosen with `-only` and weighted with `-strength`, run in order: `ballistic` moves the hips so the centre of mass follows the parabola under `-gravity` (9.81) through its takeoff and landing; `momentum` turns the body about its centre of mass so its angular momentum holds through a flight; `balance` shifts the hips over the stance frames, turning the spine back against them up to 12 degrees, until the zero-moment point stays inside the convex hull of the planted soles; `smooth` keeps that shift slow; and `contacts` solves planted feet and hands back to where the source put them, with two-bone IK, and none below the ground. Each correction eases in and out over `-blend` frames (6), and takeoff and landing frames are left as they were. A clip that is already physical is written unchanged. The report lists each clip's stance and flight phases, the fitted gravity, apex and drift of every flight, and the centre of mass's distance from its parabola, the zero-moment point's distance outside the support, the angular momentum drift, foot slide and penetration before and after, with the largest root offset and turn and the correction on each frame.

For Unreal, `kiln retargetmap rig.glb -to unreal -add-ik-bones` also adds the mannequin's IK bones, `ik_foot_root` with `ik_foot_l` and `ik_foot_r`, and `ik_hand_root` with `ik_hand_gun` and its `ik_hand_l` and `ik_hand_r`, as unweighted joints under the skeleton root, which it inserts as `root` above the pelvis when there is none, and bakes tracks into every clip that keep them on the feet and hands, `ik_hand_gun` on the right hand, so Unreal's IK and weapon setups find them.

To retarget in NSGo Game at load time instead of baking a copy, `kiln retargetmap -map-out` writes a rig's roles as an NSGo Game bone map (`type: boneMap`, profile `humanoid`), read back with NSGo Game's decoder before it is written; with `-to` it names the renamed model's bones. A cutscene clip then plays a clip of another skeleton with `{gltfClip: Walk, gltfSource: knight.gltf, sourceBoneMap: knight.bonemap.yaml, boneMap: human.bonemap.yaml}`:

```sh
kiln retargetmap knight.gltf -map-out knight.bonemap.yaml
kiln retargetmap human.glb -map-out human.bonemap.yaml
```

`Chest` is the topmost spine bone the neck and arms hang from (`upper_chest` when the rig has one, as `anim3d.GuessBoneMap` picks it); the shoulders, toes, fingers, jaw and eyes take NSGo Game's optional humanoid roles (`LeftShoulder`, `LeftToes`, `LeftThumbProximal` to `RightLittleDistal`, `Jaw`, `LeftEye`). `-json` lists the core humanoid roles, those outside `anim3d.HumanoidOptionalBones`, that the map leaves out in `boneMapMissingRoles`; NSGo Game keeps those bones at rest.

### Generating and editing clips

`kiln clip` writes a walk, run, idle, attack or jump into a humanoid rig as a named glTF animation, and the `anim*` commands edit the clips of any model, so walks and mocap need no hand keying:

```sh
kiln clip walk rig.glb -o rig.glb
kiln clip run rig.glb -o rig.glb -in-place -name run_in_place
kiln clip attack rig.glb -side left -o rig.glb
kiln animmirror rig.glb -clip walk -append -name walk_mirrored -o rig.glb
kiln animconcat rig.glb -clips walk,run_in_place -anchor hips -blend-sec 0.2 -name walk_to_run -o rig.glb
```

The hit reactions take `-dir front|back|left|right`, the side the blow comes from. `hit` recoils away from it and returns to standing; any blow but one from the front also steps out and back to keep balance. `stagger` stumbles two or three steps away and travels `-distance` metres as root motion. `knockdown` falls the same way and lies on its back, or on its face after a blow from behind, writing `fall_impact` when it lands. `getup` with the same `-dir` starts on the knockdown's last frame, shifted back by its travel, and stands up. `stun` is a dazed loop. Each landing foot writes a `footstep` event, and `-in-place` keeps a stagger or knockdown at the origin:

```sh
kiln clip knockdown rig.glb -dir left -o rig.glb
kiln clip getup rig.glb -dir left -o rig.glb
```

Use `-travel-speed 1.45` instead of `-stride` to match 1.45 metres per second. Kiln chooses a cadence unless you supply `-cadence`, rounds the cycle to whole frames and adjusts stride to keep the requested speed. With `-in-place`, move the character at that speed in the game.

For a travelling walk or run on a smooth ramp, use `kiln clip walk rig.glb -ground-scene route.scene.yaml -ground ramp -cycles 3 -o uphill.glb`. Align the mesh at rest with the rig's origin and +Z travel direction. Extend it past both ends of the route to support the entire stride. Kiln samples the topmost surface beneath the hips and each foot, tilts each sole along and across the route and preserves heel strike and toe-off. Missing samples or a route that would lift an ankle above the hip stop the bake. Both terrain modes exclude `-in-place`. Check the result in the same scene with `check -anim-contacts -anim-ground ramp`.

For a straight flight of level treads, use `kiln clip walk rig.glb -ground-scene route.scene.yaml -ground flight -stairs -stride 0.8 -cycles 2 -o climb.glb`. Use one mesh for the flight. Set the stride to twice the tread depth for one step per tread. Kiln shifts each landing by up to 24% of the stride to fit the shoe, plans swing clearance over the risers and interpolates hip height between supports. Leave room for the trailing foot at the start and the next landing at the end. If no tread fits, adjust the route or stride. Check the baked mesh, especially for soft shoes or heavily blended ankle weights.

For a moving deck, use `kiln clip walk rig.glb -ground-scene ferry.scene.yaml -ground deck -platform-anim ferry.cutscene.yaml -o ride.glb`. The timeline must cover the gait, including its last key. Keep the deck visible and rigid. It may translate, turn or tilt, including through a parent, while the rig walks or runs over the rest surface. Stride and speed are relative to the deck. Play the baked character at the world origin alongside the deck animation. Parenting it to the moving deck would apply the motion twice.

An explicit bone map takes priority over VRM 1.0 humanoid roles. Without a map, Kiln infers missing roles from joint names. Bones pair up by humanoid role as for `kiln retarget`. A gait needs `Hips` and each leg's `UpperLeg`, `LowerLeg` and `Foot`, and turns the spine, chest, neck, head and arms where the rig has them; the rig faces +Z with its left on +X and stands on Y = 0. Two-bone IK rolls each foot over its contact: it lands on its heel pitched toe up, rolls flat, and peels off its toe at a `-foot-roll` pitch, every point of its sole touching down where it lies with the foot flat, so the foot neither slides nor dips below the ground; then its lift peaks early in the swing, as the heel kicks up, and it reaches its next heel strike. The sole is the lower outline of the skin weighted to the foot, and the roll is held to lifting the heel or toe a person's 0.12 leg lengths, so an oversized boot rolls less. `-flat-feet` instead holds the ankle still with the foot at its rest orientation for the whole contact, as clips before the roll did. while the hips carry the body a stride per cycle, bob, sway and turn, the chest counters them and the arms swing opposite the legs; `-in-place` holds the hips over the origin and lets the planted feet slide back, for sprites and engines that move the character. `-stride`, `-cadence`, `-step-height`, `-bounce` and `-arm-swing` default to values scaled by leg length, the hips sit as low as the longest reach needs so the knees never lock, and a stride the legs cannot reach is an error. An arm held out more than 55 degrees from hanging, as in a T-pose, is lowered first. A cycle starts at the left foot's contact and is rounded to whole frames of `-fps`, so its last pose is its first one stride on; `-cycles` repeats it. An idle holds both feet down through two breaths and one weight shift over `-duration`. An attack swings the `-side` arm out and back at shoulder height behind a turned chest, sweeps it forward and across into the hit as the weight drives forward, and settles back to standing with the feet planted; a jump crouches, pushes off on its toes, flies a ballistic arc under 9.81 m/s² for whole frames that reach `-height` and land `-distance` ahead (`-in-place` jumps straight up), and absorbs the landing, on both feet or, with `-land one`, on the `-side` foot first and the other a few frames later. `-intensity` scales how far either moves from standing, and their `-duration` defaults scale with leg length. Both write clip events into the animation's `extras`, which NSGo Game's `anim3d.ClipFromGLTF` attaches to the clip: `hit` with the side as payload, and `takeoff` and `land`, each on a frame; a one-footed `land` names its foot. Walks and runs emit `footstep` on the first grounded frame of each step with `left` or `right` as payload. The first left strike belongs to frame zero and the closing frame does not repeat it. The report gives the clip's `duration`, the parameters used, its `events`, `hipDrop` and `plantError`, the largest distance between a planted foot's contact and its plant point.

`kiln clip quadruped` gives a rig carrying NSGo Game's quadruped roles, such as `kiln rig -template quadruped` fits, a `-gait` of `walk` (lateral sequence), `trot` (diagonal pairs), `canter`, `gallop` (transverse, as a horse's), `rotary_gallop` (as a dog's) or `idle`:

```sh
kiln clip quadruped wolf-rigged.glb -gait trot -in-place -o wolf-rigged.glb
kiln clip quadruped wolf-rigged.glb -gait auto -travel-speed 4 -name run -o wolf-rigged.glb
```

Speed and stride scale with the leg length by the Froude number, the stride after Alexander's 2.3·h·Fr^0.3; `-gait auto` picks the gait an animal uses at `-travel-speed`. Every gait starts at its first footfall, so gaits at the same speed blend in step. Two-bone IK holds each paw where it lands for the gait's duty factor; the shoulder blades swing with the forelegs, the back flexes and extends, the neck nods against the body and the tail follows through. Each landing writes a `footstep` event whose payload names the paw (`front_left`, `hind_right`). `-side left` makes a canter or gallop lead on the left. The body sits as low as its legs need to reach every plant, reported as `hipDrop`. Bone names are guessed for the quadruped profile, or a `-map` boneMap with `profile: quadruped` names them; the rig faces from its hind legs toward its forelegs and stands up along +Y.

`kiln clip creature` animates the rigs `kiln rig -template serpent`, `hexapod`, `spider` and `bird` fit, reading the body plan from the bone names or from the profile of the `-map` file that `-map-out` wrote:

```sh
kiln clip creature snake-rigged.glb -o snake-rigged.glb
kiln clip creature spider-rigged.glb -gait tetrapod -map spider.bonemap.yaml -in-place -o spider-rigged.glb
```

A serpent's `undulate` sends a wave down the spine as fast as the body moves forward, so each point of the body follows the path the head traces, the swing widening toward the tail; `-stride` is the wavelength, and the report gives the tail's `amplitude` and the `slip`, the farthest any spine joint strays from the head's path. A hexapod's `tripod` steps its left front, right middle and left hind legs against the other three, a spider's `tetrapod` its legs in two diagonal sets of four, and either's `wave` one leg at a time from the hind legs forward; feet are planted by two-bone IK as a quadruped's paws are, and each landing writes a `footstep` naming the leg (`left_1` at the front). A bird's `flap` sweeps the wings down spread and up folded, at a rate that falls with the wingspan, and writes a `wingbeat` event at each downstroke; `glide` holds them out with small corrections over `-duration`, and `hop` springs on both feet. Every body also has an `idle`.

`kiln frames` renders a model's own clip under studio lights, as in `kiln frames knight.glb -clip walk -gif`. A cutscene plays the clip with `gltfClip: walk` on the model's object for the reported duration, so `check -anim -anim-contacts` verifies it and `export -anim` and `sprite -anim` bake it. The ankles hold still to float precision; skin blended between foot and shin, as a sculpt's `skinBlend` makes it, still lets planted vertices shift a millimetre or two as the shin turns.

On stairs, slopes and bridges, use `kiln check level.scene.yaml -anim walk.cutscene.yaml -anim-contacts -anim-ground deck`. The named object must draw the same stationary mesh for the entire clip. Kiln compares each vertex to the highest triangle directly under its XZ coordinates, measures penetration vertically and tracks horizontal drift. Holes and points outside the mesh have no support. For stacked levels select a separate mesh for the walked surface. For a rigid moving support, replace `-anim-ground deck` with `-anim-platform deck`. Kiln measures sliding and penetration in the platform's rest frame and reports penetration points in world space. Omitting both flags keeps the infinite plane at `y = 0`.

`kiln animmirror` swaps each bone's keys with its counterpart's, reflected through the YZ plane, paired by side markers in bone names (`Left`/`Right`, `_l`/`_r`, `.L`/`.R`) and then by role, and the left and right morph weights with them. It needs a rig symmetric about X = 0 whose left and right bones have mirrored axes; when they do not, it warns, and `-from-rest` turns each bone from its rest pose as its counterpart turns from its own instead. `kiln animloop -mode stride` closes a rig's clip into a cycle, easing the last `-blend-sec` seconds into the first pose with the speeds matched, and keeps the hips' travel as root motion when they move more than a quarter of their height. On a travelling loop, `-anchor auto` adjusts the supporting leg from its preceding swing (which can start before the blend) to prevent sliding at the seam. It falls back to the default hips alignment when support is ambiguous, unreachable or already steady. Use `-anchor left` or `-anchor right` to require a specific planted foot. Both rewrite the clip in place: `animmirror -append` adds the result beside it, and `kiln animcopy -clone walk=walk_cycle` makes a copy to loop. They keep the clip's events: a mirror swaps the side a name, payload or data string names (`left`/`right`, `l`/`r` as a whole word, as in `hit_l` or `footL`), and a loop keeps those within the clip.

`kiln animreverse` plays a clip backwards, `kiln animspeed` changes its `-speed` or `-duration` and `kiln animtrim` keeps its `-start` to `-end` span. They work on the clip's own keys instead of sampling it: STEP holds, LINEAR turns and cubic tangents stay as they were, and a cut through a cubic position, scale or weight curve keeps the value and slope there. A cut between cubic rotation keys is sampled at 60 frames per second, because inserting a normalized quaternion would change the curve. Events move with the keys. Add `-append -name <new clip>` to `animreverse` or `animspeed` to keep the source clip, and `-replace` to overwrite an earlier result. On a rig with springs, bake them into the result again with `kiln clip springs -clip <new clip>`.

Commands that take `-clip`, `-clips` or another clip of the model accept its name or its 0-based index in the file, the order `kiln animstat` lists. In a scene of several models the index counts through their clips in object ID order. A clip named like a number is found by its name first.

`kiln animconcat` crossfades clips into the one named `-name`. By default, `-anchor travel`, it starts each clip where a travelling clip before it has carried the rig, so a walk joined to a run goes on instead of sliding back. The other anchors line up a humanoid rig's whole pose, `-anchor hips` first among them. With these the overlap defaults to a quarter of the shorter clip. Set `-blend-sec` in seconds to cover at least two frame intervals at `-fps` and at most the shorter clip. The second clip starts at the first duration minus the overlap. Kiln aligns the horizontal positions of the hips at the midpoint (use `-map` if it cannot identify `Hips`), preserves vertical motion and eases each joint between poses. Both event tracks survive the overlap, including simultaneous events. For starts, stops and direction changes, `-anchor velocity` blends horizontal hip displacement over each output interval. The incoming clip continues from the integrated position, which may differ from midpoint alignment. This mode does not lock either foot. Use `-anchor auto` to detect a single shared support foot. Kiln samples the first and last 80 ms of the overlap on the outgoing and incoming clips respectively, capped at half the overlap. Each ankle must stay within 3.5% of the rest hip-to-ankle height of its rest elevation and move at most 2.5% of that height to qualify. If both or neither qualify, or a leg chain is incomplete, the join uses hips. For an automatic foot anchor between steady travel and rest, Kiln eases the hips through the available stride while preserving both ankle paths. If either leg cannot reach its targets, Kiln keeps the original foot alignment throughout. The JSON report names each segment's `anchor`. This assumes upright rigs with a standing rest pose and motion recorded relative to a level floor.

To find a better phase, add `-match 0.6` to one of these anchors to search the first 0.6 seconds of the incoming clip. Kiln compares joint positions, rotations and motion at five points across the overlap for each candidate at the output frame rate, including the search boundary. The earliest equal match wins. The JSON report gives a nonzero cut as the segment's `from`. Earlier keys and events are trimmed, an event on the cut is kept, and the remaining events shift with the clip. Leave the flag off to keep the entire incoming clip. With `-anchor auto`, support detection runs after matching.

`kiln clip layer rig.glb -clip walk -overlay wave -mask upper_body` plays one clip over another: `-weight 0.5` mixes the two evenly, `-hold` keeps the last pose of an overlay shorter than the clip and `-repeat 0` loops it. `kiln animadd` writes a clip's difference from a pose as a clip of its own, which `-mode add -add-ref delta` layers over any other.

When one foot stays planted across the transition, pass `-anchor left` or `-anchor right` to match that foot at the two ends of the overlap instead of matching hips. The support foot follows the path between those contacts and the other leg uses two-bone IK to step into the new stance. This takes a mapped support foot and an opposite leg chain. Check the result with `kiln check -anim-contacts` when strides differ.

- Locomotion transitions for a game's state machine: `kiln clip turn rig.glb -angle 90,180,-90,-180` turns in place in steps (`turn_l90`, `turn_r180`), `kiln clip start rig.glb -to run` sets off from the idle into the run's first frame and `kiln clip stop rig.glb -from run` brakes from it to the idle, both feet planted, and `kiln clip pivot rig.glb -gait walk -angle 180` plants and turns while moving. Give them the gait flags you gave the walk or run so they meet it. `kiln rootmotion -match-curves distance-to-stop,distance-from-start,remaining-turn -curve m.json` adds the curves an engine's distance matching reads, which `clip events -curves` and `export -events-curves` carry into the sidecars.

- Traversal clips for a parkour or climbing system: `vault` plants both hands on an obstacle's near edge and tucks the legs over it, `mantle` climbs onto a ledge and stands on it (a step-up with the hands on the edge up to a little above hip height, `variant: low`, above that a jump to the edge with the feet on the wall and a pull into support, `variant: high`), `ledge_hang` jumps from below a ledge to hang from its edge, and `shimmy` moves one hand over hand along it from `ledge_hang`'s last pose, so the two chain. The obstacle is a box across X whose near face the report gives as `obstacleFront` metres ahead of the rig's origin, `-obstacle-height` above the ground and `-obstacle-depth` deep; keep the clip's hips motion as root motion, since it carries the body over or onto the obstacle. Two-bone IK holds the hand joints on the top edge, the feet stay out of the box, and `hand_plant`, `hand_release`, `foot_plant` and `foot_release` events with a `left` or `right` payload mark each contact for an engine's IK to snap to the real geometry. `-from-navlink` reads [`kiln navlink`](cli-reference.md#kiln-navlink)'s links and writes one clip per `-height-bucket` of their heights, vault links as `vault_<cm>cm` and climb-up links as `mantle_<cm>cm`, leaving out with a warning any height the rig cannot reach:

```sh
kiln clip vault rig.glb -obstacle-height 0.9 -obstacle-depth 0.3 -o rig.glb
kiln clip mantle rig.glb -obstacle-height 1.6 -name mantle_high -o rig.glb
kiln clip shimmy rig.glb -side left -o rig.glb
kiln clip vault rig.glb -from-navlink level.navlinks.json -height-bucket 0.25 -o rig.glb
```

- Swimming, crawling and holding loops: `swim` lies the body just below the surface `-water-height` metres up and strokes `-stroke freestyle` (alternate arms, a body roll, a flutter kick and a breath) or `breaststroke` (a symmetric pull, whip kick and glide), writing a `stroke` event per pull; `tread` floats upright with the chin at the surface, sculling and kicking in place. `crawl` goes on hands and knees and `prone` on the belly and forearms, IK holding each planted hand, forearm and knee still on the ground and marking it with `hand_plant`, `forearm_plant` and `knee_plant` events. `carry` walks with both hands on the sides of a box held before the belly, `push` leans in with the palms flat on an object's face at chest height, and `pull` leans back holding it and steps backward; `-load 0` to `1` leans further and shortens and slows the steps, and each foot writes a `footstep`. All but `tread` travel as root motion, or stay at the origin with `-in-place`, and take `-cycles`, `-stride` and `-travel-speed`:

```sh
kiln clip swim rig.glb -stroke breaststroke -water-height 1.2 -o rig.glb
kiln clip crawl rig.glb -travel-speed 0.3 -o rig.glb
kiln clip push rig.glb -load 0.8 -in-place -o rig.glb
```

`kiln clip pair <kind> -rig-a a.glb -rig-b b.glb` generates a paired animation, two characters acting together as a game's sync attack or interaction does: `handshake`, `high_five`, `hug`, `takedown` (A shoves B's chest and B plays the knockdown), `throw` (A grips B's collar and pulls it over its hip into a sideways knockdown) or `lift` (A raises B by the waist, B's hands on A's shoulders). It writes one clip per character, `<kind>_a` into `-o` and `<kind>_b` into `-o-b` (the same file when the rigs are the same), of the same length on the same frames, with two-bone IK holding each hand on the point it touches within a centimetre. B stands facing A at the distance the pair needs: as far as the hands reach comfortably, never nearer than the bodies' skin clears, scaled for rigs of different heights. The shared events (`contact`, `grab`, `impact`, `throw`, `lift`, `land`, `release`, `fall_impact`) fall on the same frame in both clips, each with its own footsteps. The report and `<-o stem>.pair.json` give the sync offset, the transform from A's root to B's root at frame 0, which places B in the scene; NSGo Game has no paired-animation API, so a game reads it from that file and plays both clips from the same time.

```sh
kiln clip pair hug -rig-a hero.glb -rig-b friend.glb -o hero.glb -o-b friend.glb
kiln clip pair takedown -rig-a guard.glb -duration 2 -json
```

`kiln clip events` works like Blender's timeline markers for any `.glb` clip: it lists, adds (`-add 0.42:footstep_l,33f:hit:heavy`, a time in seconds or in frames at `-fps`) and removes events, stored as `extras.events` entries (`{"time": seconds, "name", "payload"}`) that NSGo Game fires as clip events. An edit of the clip itself rewrites only its extras and leaves its keys as they were; with another `-name` it writes a resampled copy. `-auto-footsteps -feet a,b` marks each plant of any joints at the first frame the joint is near its lowest point and nearly still horizontally, measured against the ground's own speed so walks in place and travelling walks both work. `animtrim`, `animspeed`, `animreverse` and `animconcat` move events with the keys and drop the ones they cut away. Other `anim*` edits do not retime events.

Engines read events from their own import settings, not from glTF extras or `.fbx`. `kiln clip events -engine unity|unreal|godot` writes them for one, and `kiln export -events-sidecar` writes them beside an exported `.glb` or `.fbx` as `<stem>.events.unity.yaml`, `.events.unreal.json` or `.events.tres`. Unity gets the `clipAnimations` of a ModelImporter, to merge into the model's `.meta`, with event times as fractions of the clip, the payload as the string parameter and `data.float` and `data.int` as the numeric ones; it lists every clip, because Unity imports only the clips listed there. Unreal gets each sequence's notifies, on the track `data.track` names or `Events`, and an editor script beside the JSON that applies them after import, each event firing a Blueprint AnimNotify of its name, and replaces them when run again after a reimport. Godot gets an AnimationLibrary whose method track calls each event by name on the AnimationPlayer's root node, passing the payload and data. `-curves` (`-events-curves` for `export`) adds the velocity, ground speed and yaw rate of `kiln rootmotion -curve` files as float curves: Unity import curves, which an Animator reads as parameters of the same names, Unreal float curves, and Godot value tracks into the root's metadata.

`-sync-markers` adds each clip's foot plants, found as `-auto-footsteps` finds them (`-feet` and `-map` apply), as `foot_plant_l` and `foot_plant_r` sync markers with their phase in the gait cycle, the left plant at 0, so a walk, run and strafe blend with their feet in step; `-sync-group locomotion` names the group they share. A clip holds as many cycles as either foot plants, and a clip whose feet never lift, such as an idle, gets none. Unreal gets AnimSequence sync markers on the track `Sync`, which the editor script adds and replaces on a rerun; put the sequence players in the named sync group in the Animation Blueprint, since Unreal keeps the group on the player rather than the asset. Unity, which has no sync markers and matches clips by normalized time, gets an event per marker with the phase as its float parameter and the group as its string one. Godot gets the Animation's `sync_group`, `sync_period` and `sync_markers` metadata, for a script that aligns playback with `get_meta`.

`kiln framedata rig.glb -fps 60 -engine unity,unreal,godot` reads a fighting game's frame data from the clips' events: `hit_start` to `hit_end` is active and `iframe_start` to `iframe_end` invulnerable (`kiln clip events -add 0.3:hit_start,0.5:hit_end`), and a clip with only the `hit` event `kiln clip attack` writes is active for `-hit-active` seconds from it. A frame belongs to a window when its time falls inside it, so startup is the frames before the first active one and recovery those after the last. On every active frame it poses the hitbox, the volumes of a `-hitboxes` manifest from `kiln hitbox` (by default the model's own humanoid volumes: the hitbox-role ones, or the struck side's hand, forearm or upper arm) or a sphere at a `-bone` or socket, and reports the reach of the swept arc from the root's ground point at frame 0: the farthest across the ground and along +Z, the height range and the bounds. The JSON is in glTF axes; the engine tables are in each engine's axes and units as its glTF importer brings the model in: a Unity JSON for `JsonUtility` into a ScriptableObject, an Unreal DataTable CSV with its `KilnFrameData.h` row struct, and a Godot Resource whose `moves` metadata holds the tables. `-debug sweep.glb` draws the per-frame boxes, yellow to red, and the reach bounds. `-sprite atlas.json` writes each frame's `phase` and `invulnerable` and the clip's windows, counted in the sheet's own frames, into a `kiln sprite -atlas-format kiln` atlas of the same clip.

`-engine nsgo` writes `<rig>.frames.yaml` in NSGo Game's `framedata` format, which its `Parse` reads and a `framedata.World` steps: each clip is a move `length` frames long at `-fps` (set it to the game's fixed step rate), numbered from 1, so Kiln's startup of 18 is NSGo's first active frame 19. Each hitbox volume is a `hit` box on the frames it was posed on, one hit group per active window, and every hurtbox-role volume of the manifest is a `hurt` box on every frame outside the invulnerable windows; consecutive frames of one volume with the same rectangle share a box. The boxes are 2D: each shape is projected across the rig onto the plane of its facing axis (`-facing`, `+z` as Kiln's rigs face) and up, and its rectangle is the tight bounds of the projected sphere, capsule or box, in points from the root's ground point at frame 0 at `-scale` points per metre, X along the facing and Y down, the fighter facing right. A `-sprite` atlas sets the scale to its `pixelsPerMetre` and names each move's `animation` after its clip's first direction; bake that sheet as a side view facing right (`kiln sprite -dirs 1 -elevation 0 -start-angle 270 -atlas-format kiln` for a rig facing `+z`). Its pivot is the ground centre of the posed bounds rather than the root, so a move that leans far forward draws a little ahead of its boxes. `-damage`, `-hitstun`, `-blockstun`, `-knockback-x` and `-knockback-y` go on every hitbox; cancels are left to the game. A `-bone` sphere has no hurtbox volumes, so its moves carry only their hitboxes.

`kiln smear rig.glb -clip attack -fps 12 -threshold 3` draws smear frames into a fast clip, so a swing reads at a low frame rate and in a sprite sheet. It samples the clip at `-fps` and smears each vertex moving faster than `-threshold` metres per second, fully at twice that speed; `-joints arm_r,sword` limits it to what those nodes and their descendants weigh. `-style stretch`, the default, pulls the side of a fast vertex facing away from its motion back along its own path, up to `-length` frames, so a limb elongates into the arc it swept. `-style ghosts` trails the fast triangles with `-ghosts` translucent copies of where they were over the last `-length` frames, each fainter than the one before, on a node of its own whose triangles collapse to points when the smear is off. Both are morph targets that the clip's weights turn on for the frame they belong to, so Unity, Unreal, Godot and `kiln sprite` play them as they play any blend shape, with no shader. A frame whose smear is a scaled copy of an earlier frame's, as along a straight run or a steady spin, plays that frame's target at a lower weight instead of adding its own, and a drawable carries only the targets that move it; `-max-targets N` keeps the N strongest targets and lists the frames whose smear it drops under `dropped`. The first frame never smears, since a velocity needs the frame before it; bake at the rate the game or sheet plays the clip, since a smear held between two baked frames fades out over the gap.

`kiln clip import-settings <model.glb> -engine unity,unreal,godot,nsgo`, and `kiln export -import-sidecar` for an exported `.glb` or `.fbx`, write how each engine should import the model's clips, so a walk loops and a one-shot does not without setting either by hand. A clip loops when `kiln rootmotion`'s analysis finds its last pose is its first, travel and heading aside (or, with no hips to follow, when its loop seam closes within 0.01 m and 2 degrees); a clip whose last pose only happens to match its first, such as an attack that returns to standing, reads as a loop, so set that one in the engine. Root motion an engine should not carry is baked into the pose: none on the ground for an in-place clip, no climb when the clip ends at its starting height, no turn when it keeps its heading. Unity gets one ModelImporter fragment, `<stem>.import.unity.yaml`, with each clip's events as `clip events -engine` writes them plus `loopTime`, `loopBlend` (Loop Pose) and the bake flags `loopBlendOrientation`, `loopBlendPositionY` and `loopBlendPositionXZ`, measured from the original root; for a humanoid retargetmap maps, a Human avatar whose `humanDescription` names Unity's humanoid bones and lists the rest skeleton. Unreal gets the events sidecar's JSON with each sequence's `loop`, `enable_root_motion`, `root_motion_root_lock`, `force_root_lock` and `interpolation`, which the same editor script sets; Unreal moves the capsule by the skeleton's root bone, so root motion is enabled only for clips that key the ground root `kiln rootmotion -mode extract` makes. For a humanoid or quadruped rig, Unreal also gets `<stem>.ikrig.unreal.json` and the editor script `<stem>.ikrig.unreal.py` (5.3 or later), run like the events script after importing the model as a Skeletal Mesh: it builds an IK Rig with the hips as retarget root, a Full Body IK solver with goals on the hands and feet, and retarget chains (Spine, Neck, Head, the clavicles, LeftArm, RightArm, LeftLeg, RightLeg, fingers the rig has, a quadruped's legs and Tail, and Root for a ground root) named as the UE5 mannequin's IK Rig names its own, then an IK Retargeter onto `-ikrig-target` (for a humanoid by default `/Game/Characters/Mannequins/Rigs/IK_Mannequin`) with the chains mapped by name, and when the model's rest pose holds its arms more than 5 degrees off the target's (an A-pose against a T-pose) a source retarget pose that turns them to match. Unreal ships no quadruped rig, so a quadruped gets a retargeter only with `-ikrig-target`. Godot gets the model's own `.import`, merged into when Godot has written one, with each clip's `settings/loop_mode`, and with a ground root a post-import script, `<stem>.import.gd`, that points the AnimationPlayer's `root_motion_track` at it. NSGo Game gets each clip's `loop` in the model's import sidecar; it has no root motion setting, so an in-place clip stays the way to keep a character from drifting.

- `kiln meshboundsfix model.glb -anim all -engine godot,unreal,unity -o out.glb` samples every clip, skins and morph targets posed, and writes culling bounds that hold every pose, so an engine culling by the bind pose no longer drops a character mid-swing or mid-jump at the screen edge: per clip and combined in glTF extras (`kiln_bounds`, the POSITION min and max staying the bind pose's), a Godot post-import script setting `custom_aabb`, an Unreal script setting the Skeletal Mesh's bounds extensions, and a Unity sidecar with an editor script setting `SkinnedMeshRenderer.localBounds`.

`kiln clip aimoffset rig.glb -yaw -90:90:45 -pitch -60:60:30 -ref idle` builds an aim offset for a shooter or turret: for each yaw and pitch it turns `-chain` (by default a humanoid's spine up to its head) in the reference pose, each bone taking its `-weights` share, so the last bone looks that far further left (positive yaw) and up, and writes the pose as the one-frame clip `aim_y<yaw>_p<pitch>`. Bones listed after the weighted ones, such as `RightUpperArm`, take the whole turn, so a held weapon points where the head looks. The clips and their blend space are written for one `-engine`. For `nsgo`, each clip is the additive delta `kiln animadd` encodes, and `<stem>.aimoffset.animgraph.yaml` plays them in a 2D blend space on an additive layer over the reference clip, driven by `aim_yaw` and `aim_pitch` in degrees; Kiln loads it with NSGo Game and reports how far it aims off at the samples. Between samples the blend space's gradient-band weights leave the aim within a few degrees. Engines that subtract a reference themselves get whole poses instead: Unreal a `.py` that makes each a mesh-space additive on `aim_ref` and creates an Aim Offset, whose samples must be checked by hand because Unreal's Python cannot rebuild a blend space's triangulation; Unity an additive layer's 2D Freeform Cartesian blend tree, its clips keying the reference first, as Unity's additive layers subtract a clip's first frame; and Godot an `AnimationNodeBlendSpace2D` for the add input of an `AnimationNodeAdd2` over the reference, in an `AnimationTree` with `deterministic` on.

Every clip operation simulates a rig's hair and skirt chains over the clip and keys their swing into it (`-springs bake`, the default), so a clip plays with secondary motion wherever a `gltfClip` plays it; `kiln clip springs rig.glb -clip walk` bakes them into a clip already there, such as a retargeted one. The setup is the rig's `VRMC_springBone`, which `kiln rig -chains` fits and `kiln vrm` exports, and NSGo Game simulates as kiln does, so its clips and the live springs swing alike; other VRM runtimes integrate the same settings their own way, so the avatar's hair and skirt may swing differently there. A rig with chains but no setup keeps its chains still with a warning to rig it again, and one whose setup an older `kiln rig` wrote, which the setup's `extras.kilnSprings` version tells, is baked with that setup and a warning; `kiln character` rigs a work dir again when the version changes. Hair is stiffer than a skirt, so locks lying side by side do not swing through each other, and damped more, so it settles sooner, each stiffer at the root than the tip and scaled to the character's height, the skirt held off capsules on the thighs, shins and pelvis and the hair off a sphere on the skull and capsules on the neck and chest, each as thick as the skin around its bone but clear of every chain at rest, so a still pose stays still. Each skirt chain's helper also turns by a share of the thighs' forward or backward swing, so a raised knee lifts the skirt rather than passing straight through it; a chain in front takes half of a forward swing, one at the side a quarter and one behind none, the other way round for a backward swing, each thigh's more on its own side, and no chain turns far from its neighbours, so the layers between them do not shear; a larger share would clear the knees further but fan a layered skirt's frills apart, and each chain's swing is blended with its neighbours', so the skirt and the hair move as one piece rather than scissoring. A rig with no helpers, rigged before they were added, has its chains' roots turned instead, which only an engine whose springs pull toward the animated pose, as NSGo Game's do, keeps. A walk, run, idle or loop is a cycle (`-spring-loop` overrides the guess): it is simulated in the frame travelling with the hips, so a steady speed drags nothing behind, and played over until its springs repeat, so its last pose is still its first; an attack or jump settles from its first pose. `-springs live` keys only the helpers' share of the thighs and leaves the swing to an engine running the written `VRMC_springBone`, such as a VRM runtime or an NSGo Game graph's `springBones` modifier with `fromGLTF: true`; a baked clip already holds the swing, so play it without running the springs too, or they swing it twice. `-springs off` keys none of it. The report's `springs` gives the chains and colliders, the warm-up simulated, the loop `seam` left before it was closed and the largest `swing`.

`kiln grip` poses a humanoid's fingers into a hand pose, a `*.pose.yaml` (keys in `kiln spec pose`) of the finger joints' rotations that `kiln pose apply` and `-as-clip` take:

```sh
kiln grip rig.glb -preset sword -hand both
kiln grip rig.glb -prop sword.glb -hand right -clip idle
```

A preset (`fist`, `relaxed`, `point`, `pinch`, `pistol`, `rifle_foregrip`, `sword`, `torch`) needs no prop; `fist` and `relaxed` are the hands the generated clips close and hang. With `-prop`, each finger curls joint by joint until its skin comes within `-skin` of the prop, so it wraps a handle of any thickness; a prop `.glb` with a `socket_grip` node, as `kiln socket -auto weapon` adds, goes into the palm by that node (its +Y from the little finger to the index, +Z toward the knuckles, reported as `placement` to attach it there in the game), and without one, or with `-in-place`, stays where it is in the rig's model space, as does a node of the rig named instead. The grip is solved at rest; the pose is the fingers' rotations relative to the hand, so it holds wherever a clip moves the hand. `-clip` replaces that clip's finger curves with a hold of the pose and writes the rig to `-glb`, an override layer over the body's motion.

`kiln grip` adds nothing to the rig. `kiln socket -attach` hangs the weapon itself, or a shield, hat or other model, from a bone or a socket, so it follows the character in every clip:

```sh
kiln clip attack hero.glb -o hero.glb
kiln socket hero.glb -attach sword.glb:RightHand -attach shield.glb:socket_back -o armed.glb
kiln grip armed.glb -prop sword -clip attack -glb armed-grip.glb
kiln frames armed-grip.glb -clip attack -sheet -o frames
```

- The character's skins, clips, morph targets, LODs and extras are not rewritten, and the model keeps its size, materials and textures.
- A hand bone takes the model's `socket_grip` node, or its origin when it has none, with the node's +Y toward the index finger and its +Z toward the knuckles: in the palm of a hand with finger bones, where `kiln grip -prop` puts it, and through the middle of a hand without them.
- A socket takes that point at its own place and axes; add one with `-add` in the same run to hang a scabbard or a hat where you want it. The model goes beside the socket, under the same bone, since NSGo Game draws nothing below a socket. Any other bone takes the point at its origin.
- The model hangs under a node named after its file, `sword`, or `sword_mount` when the file has a node of that name. When the character already has one of its node names, all of them get that name as a prefix, so two of the same sword stay apart (`socket_sword_2_tip`).
- A model with a skin or clips of its own keeps them: its joints move with the hand, and its clips are added after the character's and play apart from them.

### Motion-warping windows

`kiln warpwin` authors the windows of a vault, climb, mantle or attack clip that a game bends at runtime so the move hits a target in the world, as Unreal's Motion Warping and Unity's `Animator.MatchTarget` do. Inside a window the root motion is scaled and turned so that a named warp target lands on the point the game sets; outside it, the clip plays as authored.

```sh
kiln clip vault rig.glb -o vault.glb
kiln warpwin vault.glb -auto contact -o vault.glb -sidecar vault.warp.json -engine nsgo,unity,unreal
kiln warpwin attack.glb -auto lunge -effector RightHand -sidecar attack.warp.json
kiln warpwin climb.glb -window ledge:0.2:0.9:translation -window face:12f:0.9:rotation -o climb.glb
kiln warpwin vault.glb -plot vault.png -target contact:-0.6,1,2.8 -target contact:0.4,1,1.5,20
```

- `-window name:start:end[:mode]` adds a window, with times in seconds or frames at `-fps` (default 60). The mode is `translation`, `rotation`, `both` (the default), `scale-xy` for the ground plane only or `scale-z` for height only, joined with `+` as in `scale-xy+rotation`.
- `-auto contact` finds each phase in which hands or feet (`-effectors`, by default the rig's) plant on a surface at least `-min-height` (0.3 m) above the lowest point they reach, staying still while the body travels on. Its window runs from the previous phase, or the clip's start, to the plant. `-auto lunge` finds an attack's burst of root speed before impact, at least `-lunge-speed` (1.5 m/s) and 1.5 times the clip's median speed. It warps the ground plane and yaw and leaves height as authored.
- Each window gets its root delta: translation in meters in the root's frame at the window's start (+x left, +y up, +z forward) and yaw in degrees, counterclockwise from above. It also gets its target offset, the warp target's position relative to the root at the window's end. For a contact, the target is the mean plant point. For `-window` and lunge windows it is the `-effector` joint, or the root when none is given.
- Windows must lie inside the clip and end after they start. Windows that overlap in time must not warp the same component, and a window that warps translation needs root motion in the components it warps. A violation is an error.
- `-o` writes the windows to the clip's glTF `extras.motion_warp`, next to the `events` that NSGo Game reads: `{"version": 1, "root": "Hips", "windows": [{"target", "start", "end", "warp": ["xy", "z", "yaw"], "source", "effectors", "root_delta": {"translation", "yaw_degrees"}, "target_offset"}]}`. Run without `-window` or `-auto` to list a file's windows. `-sidecar` writes every clip's windows as `{"format": "kiln-motion-warp", "version": 1, "model", "clips": [{"name", "duration", "root", "windows"}]}`.
- `-engine unity` writes `<stem>.warp.unity.json` beside `-sidecar` or `-o`. Each window becomes a `MotionWarpBegin` and `MotionWarpEnd` AnimationEvent carrying the target name, plus the `Animator.MatchTarget` arguments with `AvatarTarget.Root`, the normalized times and the weight mask. `-engine unreal` writes `AnimNotifyState_MotionWarping` notify states with a skew-warp modifier, its offset in centimeters with +x forward. Unreal cannot warp height alone, so a `scale-z` window becomes a full translation warp there.
- `-engine nsgo` writes `<stem>.warp.nsgo.json`, an NSGo Game events sidecar (`anim3d.LoadEventsSidecar`) in which each window is a ranged `motion_warp` event over its span, with the target name as its payload and `warp` and `target_offset` in its data. The game builds an `anim3d.MotionWarp` from the event's `Span()` and moves the character with `anim3d.WarpRootMotion`.
- Other engines implement the algorithm of `WarpStep` in `apps/kiln/internal/anim/animwarp`, Kiln's reference and the one `anim3d.WarpRootMotion` runs. Each frame inside a window, the turn still needed to face the target's yaw, and the gap between where the authored motion would leave the target offset and the target, are spread over the rest of the window in proportion to the authored motion of the frame. The last frame closes the gap, so the target lands exactly at any distance or heading.
- `-plot vault.png` draws the root's path from above: authored, with its windows in amber, and warped toward each `-target name:x,y,z[,yaw]`, given in the clip's space in meters and degrees.

### Animation graphs

For an actor named `hero` in `take.cutscene.yaml`, save `take.hero.animgraph.yaml` beside the timeline to bind a graph to the actor's scene model. A `state` or `move3d` state command selects that state in each matching machine layer at its start, with the authored `crossfade`. The graph continues through gaps, using its parameter defaults and automatic transitions. An explicit animation track takes precedence. Graph playback samples at least 60 Hz, including command times, for deterministic seeking and export. Split a take exceeding four million node samples. Actors with nested IDs cannot use this filename convention.

An NSGo Game animation graph (`*.animgraph.yaml`: layers of state machines, blend spaces, one-shots and masks over a model's clips) is what a game plays at run time. `kiln check hero.animgraph.yaml` validates it with NSGo Game's own loader, as `game check` does: the schema, then every clip, mask bone, parameter, condition and modifier against the model `model` names, from the graph's directory or a directory above it such as the project root. Findings are on their lines (`anim-parse`); a model that cannot be found is `missing-asset`.

`kiln animgraph -format nsgo -rig hero.glb` writes the `-template` (`full`, `locomotion` or `combat`) as such a graph, `hero.animgraph.yaml` beside the rig or `-o`, the way a Unity Animator Controller or a Godot AnimationTree is set up. With no clip inputs the rig's own clips are the clip set; otherwise the inputs' clips are bound to the rig's by name. The `base` layer is a state machine that starts in `locomotion`, a `blend1d` on `speed` (`blend2d` on `strafe` and `speed` when there are strafe clips), or `idle`, and moves to `crouch` (`crouching`), `climb` (`climbing`), `fall` or else `jump` (`airborne`, true off the ground, as NSGo Game parameters start false) and back, crossfading over the template's blend times, and to `death` (`dead`) for good. NSGo Game transitions have no exit time, so the trigger actions that return at one in the template are one-shot layers above it, in priority order: `interact`, the `jump` take-off and `land` when the rig also has a fall clip, `cast` (only without an attack clip), the attack, `dodge` and `hit`, each fading in and out over its blend times. `block` is a looping layer whose weight is the float `blocking`; it and the `cast` and `interact` one-shots are masked to the branch from the spine up. `idle_alt` is a base state entered at the end of an idle cycle at rest, through an `exitTime` transition. The `attack1` to `attack2` combo is left out with a warning, since it needs both attacks as base states rather than the one-shot layer that keeps attacks above blocking and casting. Kiln loads the written graph with NSGo Game against the rig, and reports clips the rig lacks (`missing-clip`) and conditions on parameters the graph does not declare (`undefined-param`) as errors, which leave the graph unwritten, and as warnings declared parameters nothing reads, states other than the entry and `death` with no condition out of them, and input clips the graph does not play.

`-modifiers` adds the graph's post-animation modifiers for a humanoid rig, its bones found as `kiln retarget` finds them, applied in this order whatever order they are listed in: `foot` is a `footPlacement` on both legs from the hips, each foot's height its ankle's rest height over y = 0; `ik` is a `chainIK` from each shoulder to the hand and hip to the foot (`leftHandIK`, `rightHandIK`, `leftFootIK`, `rightFootIK`), solved by CCD within the joint limits of the ragdoll `kiln collision -ragdoll` fits to the rig's skin, measured from the rest pose: a cone of its widest swing at the shoulder or hip, and at the elbow or knee a hinge through its flexion range that bends the forearm forward and the shin back; `lookat` is a `lookAt` on the head, aiming its rest-pose +Z, within its ragdoll joint's twist (yaw) and narrower swing (pitch); and `springs` loads the rig's `VRMC_springBone` chains, which `kiln rig -chains` writes. They do nothing until the game gives them a target: `Graph.SetFootPlacementRay` for the ground, `SetModifierTarget` on a hand, foot or the head; spring bones need only time. A kind the rig has no bones or spring setup for is an error and leaves the graph unwritten; a rig without a skin to fit a ragdoll to gets IK and look-at without limits, with a `no-joint-limits` warning.

```sh
kiln animgraph -format nsgo -rig hero.glb -modifiers foot,ik,lookat,springs
```

`kiln clip graph` plays a graph on a rig and bakes its joint poses, blended morph weights and machine events into a named clip, so the usual cutscene tools preview a state or a blend space before the game runs:

```sh
kiln clip graph rig.glb -graph hero.animgraph.yaml -set speed=0:6 -duration 4 -name sweep -o rig.glb
kiln clip graph rig.glb -graph hero.animgraph.yaml -state jump -duration 1 -o rig.glb
```

A single full-weight, unmasked clip without transitions, time scaling nodes or time seeking keeps authored curves at a constant positive state speed. STEP holds can repeat across loops. LINEAR and CUBICSPLINE channels fall back to samples when the edit crosses a loop seam, except for a cubic that ends exactly on a matching loop endpoint. Very short loops also fall back to sampling if expanding a STEP channel would exceed 16,777,216 scalar values.

Each machine layer starts at its entry, or at `-state` in every layer that has it. `-set` gives a parameter a number, a `from:to` ramp over `-duration` (a sweep across a blend space), `true` or `false`, or for a trigger the second it fires; transitions then follow as in the game, and the report lists the states each layer played. The clip and JSON report preserve each event the state machines fire, including its payload and data, at the output frame that received it. Simultaneous events retain layer order. Modifiers (look-at, IK, foot placement, spring bones) need the game's targets and rays, so they are not applied. A cutscene's `gltfClip: sweep` plays the clip, so `frames` renders it and `check -anim -anim-contacts` reports feet that slide at the blend weights where the walk and run do not line up.

### Composition order

Every frame starts from the rest pose the scene file gives, so a frame never depends on the frames before it, and `-only` or `-range` render the same pixels as the whole clip. At each t the timeline player sets the actor tracks, then the animation tracks, then the activation tracks; it then solves the ik tracks in file order, turning the upper and lower joints from wherever the other tracks left them, and last places the cutscene camera. A rotation is Rz·Ry·Rx of `rotX`, `rotY` and `rotZ`, as in the scene file; a property no track keys keeps its rest value. To orbit a camera, turn an empty parent of it, or use a camera track's `orbit`.

## Sculpt files

A sculpt file (`*.sculpt.yaml`) is kiln's own format, not an NSGo Game file: `kiln sculpt` blends signed-distance primitives into one smooth organic surface and writes it as a watertight `.glb`, `.obj` or `.stl` mesh, which a scene file can then load with `model:`. `kiln init -template sculpt` writes a starting creature that shows the structure a game asset needs: scales as [surface detail](#surface-detail), horns with [crisp edges](#crisp-edges), a frill of [separate shells](#separate-shells) and material edges set by `colorBlend`, each explained by a comment.

<!-- kiln: blob.sculpt.yaml -->
```yaml
version: 1
name: blob
resolution: 48
smoothness: 0.08
mirror: x
color: '#6e8c78'
primitives:
  - shape: ellipsoid
    pos: [0, 0.5, 0]
    radii: [0.3, 0.4, 0.25]
  - shape: capsule
    a: [0.2, 0.6, 0]
    b: [0.45, 0.35, 0.05]
    radius: 0.07
    radiusB: 0.05
  - shape: torus
    pos: [0, 0.95, 0]
    radius: 0.12
    tubeRadius: 0.03
    rot: [0.3, 0, 0]
    k: 0.04
  - shape: sphere
    op: subtract
    pos: [0.09, 0.7, 0.23]
    radius: 0.04
    k: 0.02
```

Lengths are metres, +Y is up, and positions are in the mesh's own space.

| Key | Meaning |
| --- | --- |
| `version` | Required; `1`. |
| `name` | The mesh and object name; the file name without `.sculpt.yaml` when absent. |
| `resolution` | Voxels along the longest side of the sampled box, 12 to 1024, 48 when absent; `-resolution` overrides it. Detail smaller than about two voxels is lost, and `kiln sculpt` warns `sculpt-thin-feature` about every primitive that thin. Only the parts of the box the surface can pass through are sampled, so time and memory grow with the surface's area rather than the box's volume: the surface has about four times as many triangles each time the resolution doubles. `triangles` decimates only after the whole surface is extracted, so it bounds the file written, not the time or memory: `kiln sculpt` peaks at about 1 GB per million sampled triangles (`-json` reports them as `sampledTriangles`), and a resolution whose surface would sample more than 8 million is an error on this line naming a resolution that fits. A sphere filling its box samples about 7 million at 1024; a busier surface reaches the limit at a lower resolution. `-device gpu` or `auto` samples the field and places the vertices with compute shaders on the GPU, several times faster at high resolutions, and its vertices stay within float32 rounding of the default `cpu`; panels, custom `sdf` primitives and deforms still sample on the CPU. |
| `triangles` | Optional triangle budget: `kiln sculpt` decimates the extracted surface to this many triangles with QEM, which keeps the most triangles where the surface curves most, before the colours, materials and bone weights are evaluated on the final vertices. `-target-tris` overrides it and `-decimate` replaces it. |
| `smoothness` | The blend radius k in metres every primitive uses unless it sets its own `k`; 0 (the default) joins shapes with hard edges. |
| `colorBlend` | The radius in metres over which colours and materials blend between primitives, independent of their `k`, for every primitive that sets no `colorBlend` of its own; 0 gives crisp colour edges. When absent, each primitive's colour blends over its `k`. It moves no surface and changes no bone weight. |
| `mirror` | `x`, `y` or `z`: every primitive also exists reflected across the plane through the origin normal to that axis, and the mesh comes out exactly symmetric. |
| `color`, `roughness`, `metallic` | The document's material, which primitives without a `material` use: an sRGB `'#rrggbb'` (light grey when absent), and 0 to 1 (0.55 and 0 when absent). |
| `aoRadius`, `aoStrength`, `aoDarken`, `curvatureRoughness` | Optional SDF ambient-occlusion and ORM bake controls: `aoRadius` (positive metres, automatic when absent), `aoStrength` (0 to 1, 1 when absent), `aoDarken` (0 to 1, darkens baked base colour in occluded crevices), and `curvatureRoughness` (−1 to 1, shifts baked roughness by SDF curvature — positive makes convex edges smoother and concave crevices rougher). Setting `aoRadius`, `aoStrength` or `aoDarken` enables `-ao-map auto`; setting `curvatureRoughness` enables `-orm-map auto`. |
| `materials` | Optional named materials, each a `name` and its own `color`, `roughness`, `metallic`, `aoDarken` and `curvatureRoughness`; a key it leaves out falls back to the document's. The name `default` is reserved for the document's material. |
| `bones` | Optional skeleton, each bone a `name`, a `head` and a `tail` (where the joint sits and where the bone points), a `parent` naming a bone listed before it (a root without), a `frame` whose coordinates `head` and `tail` are written in (sculpt space without), and an `orient`. At most 128 bones; see [Rigging a sculpt](#rigging-a-sculpt). |
| `skinBlend` | The radius in metres over which bone weights blend between primitives, independent of their `k`; the larger of `smoothness` and two voxels when absent. |
| `groups` | Optional blend groups, each a `name`, an `op` (`union`, the default, `subtract` or `intersect`), a `k` (the document's `smoothness` when absent) and a `colorBlend`, which say how the group as a whole joins the sculpt, a `frame` for the members that set none, and a `detail` that moves its whole surface ([Surface detail](#surface-detail)); primitives join one with `group`. A union group can instead be a surface of its own with `surface: separate` (`fused`, the default, folds it into the sculpt's surface), as one shell of the whole group or, with `shells: member`, one shell per member, sampled at its own `resolution` (12 to 1024, the document's when absent) and smoothed by its own `smooth` (0 to 50 Taubin iterations, 0 when absent), and with `blend: true` joining the body with the fused group's fillet. At most 256; see [Blend groups](#blend-groups) and [Separate shells](#separate-shells). |
| `frames` | Optional local coordinate systems, each a `name`, a `parent` naming a frame listed before it, a `pos`, a `rot` and a uniform `scale`, that primitives, groups and bones are written in with `frame`. At most 256; see [Frames and poses](#frames-and-poses). |
| `poses` | Optional named poses, each a map of frame names to the `rot` and `pos` that replace the frame's own while `kiln sculpt -pose <name>` builds the mesh. |
| `shapes` | Optional shape keys, each a named change to frames and primitives that a `.glb`, `.fbx`, `.dae` or USD output carries as a morph target. At most 64; see [Shape keys](#shape-keys). |
| `profiles` | Optional named tube profiles, each a `name` and any of `radius`, `width`, `twist`, `section` and `edge`, that a tube written with `from` takes with `profile`; one named `leaf`, `quill`, `horn` or `blade` replaces the built-in profile of that name. At most 256; see [Tubes and ribbons](#tubes-and-ribbons). |
| `detail` | Optional document-level surface detail layers (at most 4) that move the whole sculpt's folded surface in sculpt space; see [Surface detail](#surface-detail). |
| `primitives` | The shapes, combined in order into one solid. |

Each primitive has a `shape` and the keys that shape reads:

| `shape` | Keys |
| --- | --- |
| `sphere` | `pos`, `radius` |
| `ellipsoid` | `pos`, `radii` (half-axes along x, y and z) |
| `capsule` | `a` and `b` (the segment's ends), `radius` at `a`, and `radiusB` at `b` for a tapered capsule (`radius` when absent) |
| `box` | `pos`, `size` (full dimensions), `round` (the bevel radius added around it, 0 when absent) |
| `torus` | `pos`, `radius` (centre of the tube, in the XZ plane before any `rot`), `tubeRadius` |
| `tube` | `points`, 2 to 256, each a `pos` the centre line passes through, a `radius`, a `width` (0 when absent), a `twist` in radians (0 when absent) and an optional `frame` the point is written in; or instead `from`, then `to` or `dir` and `length`, with `radius`, `width` and `twist` as numbers or `[t, value]` keys, `bend`, `segments` and `profile`; `section`, `edge`, `up` and `closed` are optional; see [Tubes and ribbons](#tubes-and-ribbons) |

- `name` is an optional identifier for the primitive, made of letters, digits, `_`, `.` and `-` and unique in the file. Diagnostics and `-json` print it after the primitive's path, `primitives[3](wing.l)`, and a repeat's copy j is `name#j`, `primitives[3]#2(wing.l#2)`; a diagnostic's `field` stays the bare path. A primitive without a name is labelled in diagnostics and `-preview-by` legends by its group's name, else its frame's, and its shape, `primitives[2](crest.ellipsoid)`, `primitives[4](head.sphere)` or `primitives[0](sphere)` (characters a name cannot hold become `_`), so a message still says what it is about; `-json`'s `field` keys print only real names.
- `op` is `union` (the default), `subtract`, `intersect` or `paint`. The primitives fold into the solid in file order, so the first must be a union: it starts the solid, and kiln refuses a first `subtract`, `intersect` or `paint`. A `paint` colours the surface inside its shape without moving it; see [Paint](#paint).
- `k` blends this primitive into the solid over k metres instead of `smoothness`. A smooth union also swells the surface by up to k/4 where shapes meet, and a smooth subtract rounds the cut's rim.
- `sharp: true` keeps the primitive's creases and corners crisp. It does not change `k`, so a crisp join needs `k: 0` on the primitive; see [Crisp edges](#crisp-edges).
- `sharpWith: [names]` joins the primitive with a hard, crisp seam to the primitives it names, written before it in the same blend group or both outside groups, while its other joins keep its `k`; see [Crisp edges](#crisp-edges).
- `colorBlend` blends this primitive's colour and material into the solid over that many metres instead of the document's `colorBlend`, or its `k` when neither is set. Like `k` for the shape, it sets the band of this primitive's colour edge against the primitives before it, so the edge between two primitives follows the later one's `colorBlend`. The first primitive's has no edge to apply to, and neither has a subtract or intersect that does not paint, so `kiln sculpt` warns `sculpt-color-blend-ignored` about either; to make every edge around a body crisp, set the document's `colorBlend` or the one on each primitive that meets it.
- `rot: [x, y, z]` turns the primitive by these angles in radians about the X, Y and Z axes, applied in that order about fixed axes (Rz·Ry·Rx), the way a scene object's `rotX`, `rotY` and `rotZ` turn it. An ellipsoid, box or torus turns about its `pos`, a capsule about the midpoint of `a` and `b` and a tube about the centroid of its points, its `up` turning with them; a sphere is the same whatever its `rot`, and accepts the key so a shape can change without dropping it. A rotation keeps every distance, so a rotated primitive blends, cuts, paints and weighs bones exactly as an unrotated one does, and the sampled box grows to hold its rotated extents.
- `mirror: false` keeps one primitive off the document's mirror. A primitive and its reflection join with a hard union, so a shape centred on the plane keeps its size. The reflection is reflected with its rotation, so across `mirror: x` its angles about Y and Z change sign: an arm tilted up and forward on one side is tilted up and forward on the other. So a primitive centred on the plane and turned about either other axis (Y or Z for `mirror: x`) joins its reflection as a cross of two copies tilted opposite ways; give a centred head, beak or tail that tilts sideways or turns `mirror: false`. A turn about the mirror axis alone, such as a nod about X for `mirror: x`, keeps a centred primitive whole.
- `material` names one of `materials` for this primitive (or `default`, the document's material, the same as leaving it out), and `color` overrides the colour of its material for this primitive alone. A subtract or intersect paints the surface it cuts only when it sets one of them; without, the cut keeps the colour of what it cuts into.
- `group` names the blend group the primitive folds into: its `op` and `k` then blend it with the group's members before it, and the group's own `op` and `k` blend the group into the sculpt.
- `snap` places the primitive at a set distance from the solid the primitives before it built; see [Snapping to the surface](#snapping-to-the-surface).
- `frame` names the frame the primitive is written in, so its positions, directions and lengths are that frame's, its group's `frame` when absent, and sculpt space without either; see [Frames and poses](#frames-and-poses).
- `detail` moves the primitive's surface by noise or stripes, the small forms a smooth blend lacks; see [Surface detail](#surface-detail).
- `bone` names the bone the primitive's surface follows, and `mirrorBone`, on a mirrored primitive only, the bone its reflection follows (`bone` when absent), such as `arm.L` and `arm.R`.

Colours blend across each primitive's `colorBlend`, which is its `k` unless the file sets one: where a primitive meets the primitives before it their colours mix over its band, and away from any blend each primitive keeps its own. So an edge follows the later primitive's `colorBlend`, and the first primitive's changes nothing. A `colorBlend` narrower than `k` keeps a smooth shape join with a crisp colour edge, for markings, beaks, eyes, stripes and spots, and a wider one spreads a soft gradient over a hard join, for blush or dusting; it changes neither the surface nor the bone weights. When the primitives' colours differ, the mesh carries them as per-vertex colours (glTF `COLOR_0`) and every material's base colour is white, since glTF multiplies the two. A vertex colour is the field's colour at the vertex, and a triangle interpolates its corners' colours, so a colour edge is only as sharp as the triangles it crosses: after `triangles` or `-decimate` leaves large triangles, it smears across them. With `-color-texture` and a size, a power of two from 64 to 4096, the colours are baked instead into one base-colour texture every material samples, over UVs unwrapped before the mesh is split by material, and the `.glb` carries no `COLOR_0`. Each texel takes the colour the field gives at its own point on the final surface, so a colour edge in the texture is as crisp as `colorBlend` and the texel size allow wherever the vertices fell; a crisp colour edge on a decimated sculpt needs `-color-texture`. When the primitives use more than one material, each triangle goes to the material that owns most of the surface at its centre over the same `colorBlend` weights, so the roughness and metallic change along triangle edges in the middle of the band whatever the texture, and the `.glb` holds one primitive per material, in the order of `materials` after the document's own, named `<name>_<material>`. Materials that draw alike once their maps are baked into the shared atlas, as every material does when the colour, ORM and normal maps all bake, share one primitive, named after the first of them, or `<name>` when all of them merge, so a fully baked sculpt costs one draw call. Colours and materials are evaluated after `-smooth`, `-decimate` and the other modifiers, on the final vertices, and `-json` reports `materials` (each with its triangle count) and `vertexColors`, and, with a texture, `colorTexture` with its `size`, the `coverage` of its texels by triangles and `sampling: field`. The UV charts are packed to fill that texture with 8 texels between them, so every chart keeps texels of its own; when the charts do not fit the size, `kiln sculpt` reports a `sculpt-color-texture-size` error and writes nothing, and `auto` tries 1024 and 2048 before it gives up. When every primitive has the same colour there is nothing to bake: a size still unwraps the UVs, and `kiln sculpt` reports a `sculpt-color-texture-skipped` info. An `.obj` or `.stl` keeps neither and is written as one watertight mesh, which `kiln sculpt` reports as an `export-attribute-dropped` warning.

<!-- kiln: beetle.sculpt.yaml -->
```yaml
version: 1
name: beetle
resolution: 32
smoothness: 0.1
mirror: x
color: '#e0b090'
roughness: 0.6
materials:
  - name: shell
    color: '#2b2b30'
    roughness: 0.25
    metallic: 0.6
  - name: skin
primitives:
  - shape: sphere
    pos: [0, 0.35, 0.45]
    radius: 0.25
    material: skin
  - shape: ellipsoid
    pos: [0, 0.35, -0.1]
    radii: [0.35, 0.28, 0.45]
    material: shell
  - shape: capsule
    a: [0.3, 0.25, 0]
    b: [0.6, 0, 0]
    radius: 0.06
    color: '#c03020'
```

The head and shell blend from skin to dark shell across the 0.1 m band, and the legs are red in the document's material, so the `.glb` has three primitives: `beetle_default` (the legs), `beetle_shell` and `beetle_skin`.

A bird's head joins its beak and eyes over smooth 4 cm unions, while `colorBlend: 0` keeps every colour edge crisp and the beak's own 3 mm softens its base a little:

<!-- kiln: chick.sculpt.yaml flags=-color-texture,512,-target-tris,4000 -->
```yaml
version: 1
name: chick
resolution: 96
smoothness: 0.04
colorBlend: 0
mirror: x
color: '#f2efe6'
primitives:
  - shape: sphere
    pos: [0, 0.3, 0]
    radius: 0.2
  - shape: tube
    color: '#e8a020'
    colorBlend: 0.003
    points:
      - pos: [0, 0.3, 0.15]
        radius: 0.05
      - pos: [0, 0.27, 0.32]
        radius: 0.01
  - shape: sphere
    pos: [0.08, 0.37, 0.15]
    radius: 0.04
    color: '#101010'
```

Decimated to 4,000 triangles, its vertex colours would smear the beak's yellow and the eyes' black over the triangles around them; the 512-texel texture keeps the edges where the field puts them.

### Crisp edges

Surface Nets puts one vertex in every voxel the surface crosses and pulls it toward the nearest surface, and each vertex gets one smooth normal, so even where the field is crisp, at a `k: 0` join, a `round: 0` box or a hard cut, edges come out slightly chamfered and shade as if rounded; `-smooth` then rounds them further. `sharp: true` on a primitive keeps the creases and corners the field gives it:

<!-- kiln: plate.sculpt.yaml -->
```yaml
version: 1
name: plate
resolution: 64
smoothness: 0.02
primitives:
  - shape: box
    size: [0.4, 0.05, 0.3]
    round: 0.003
    sharp: true
  - shape: capsule
    op: subtract
    a: [0.1, -0.1, 0]
    b: [0.1, 0.1, 0]
    radius: 0.04
    k: 0
    sharp: true
```

- `sharp` does not change `k`: a sharp primitive joins the solid over its own `k`, or the document's `smoothness` when it sets none, so the hole above sets `k: 0` and its rims stay crisp although the document's `smoothness` is 0.02. A sharp primitive with a `k` above 0 has a smooth join, which `sharp` leaves smooth, and a later primitive joins it over its own `k`, so a smooth primitive that meets a sharp one rounds that join.
- A box keeps `round` as its edge radius. `round: 0` is a knife edge. A `round` narrower than a voxel, such as the 3 mm above at this resolution, is too narrow for the grid to hold as a bevel: the vertex on such an edge goes onto the round where the faces' planes would meet, within a tenth of a voxel of the surface, so the edge comes out as a crisp crease on the bevel rather than a bevel, and never as a knife edge standing proud of it. A `round` wider than about two voxels is a rounded edge rather than a crease, and one in between may come out either way.
- Only the cells within 1.5 voxels of the primitive's own surface change, so a file without `sharp` gives the same mesh as before. In those cells the vertex goes where the surface's tangent planes meet (dual contouring): on the crease, or on the corner where three faces meet. Its normals then split along every edge whose two faces meet at more than 30 degrees, one normal per side, so a crease shades as a crease. Flat and smoothly curved parts of a sharp primitive come out as without it.
- `-smooth` keeps the creases and corners where they are and smooths around them, and decimation (`triangles`, `-target-tris`, `-lods`) keeps the split normals as seams. Splitting copies the vertices along each crease, so the mesh is closed once welded by position, which is how `topology` in `-json` counts it; an `.obj` lists the copies as separate `v` lines.
- A sharp primitive in a `surface: separate` group keeps its creases on its own shell: the shell's grid places those vertices at its own voxel, the group's `smooth` keeps them as `-smooth` does, and only the shell's own members crease it, so a sharp primitive of the main solid or of another shell never changes it. `featureVertices` counts every surface, a reflected shell's mirror image included.
- `-json` reports `featureVertices`: how many vertices came out on a crease or corner, before decimation. When none near a sharp primitive did, `kiln sculpt` reports `sculpt-sharp-unused` on its `sharp` line: it joins the solid with a `k` above 0, its surface meets nothing at an angle and has no edge the resolution resolves, a later primitive or group with a `k` above 0 rounds it, or a box `round` wider than about two voxels makes its edges round.
- Quads near a crease split along the diagonal that turns no triangle against the surface, and a crease vertex slides along the crease to stay in its own voxel, so a hard cut such as the hole above folds no triangle over. The grid still decides what a sculpt can hold. A blade or slot thinner than a voxel needs a higher resolution, as `sculpt-thin-feature` warns, and a corner or tip that pokes less than a voxel past the samples around it is cut off. Where two creases pass within a voxel of each other, or a crease turns within one, a triangle can still fold over; a higher resolution separates them.
- A `paint` refuses `sharp`, since it never moves the surface.
- A lens tube with `edge: 0` has a knife rim, which `sharp: true` keeps as a crease along the whole rim, as it does a box's edges at `round: 0`.

`k: 0` with `sharp` hardens every join the primitive makes. To harden only some, name them in `sharpWith`: the primitive joins the solid over its `k` as usual, except that the radius fades to 0 where the solid it joins is the surface of one it names, over a band of `k` beside it, and only the cells within 1.5 voxels of both its surface and theirs are creased, so its own edges and its other joins stay as they were (add `sharp: true` to crease its own edges as well). Here a bolt head sits on a plate with a crisp seam, while its join with the boss beside it stays a smooth fillet:

<!-- kiln: bolt.sculpt.yaml -->
```yaml
version: 1
name: bolt
resolution: 96
smoothness: 0.02
primitives:
  - name: plate
    shape: box
    size: [0.4, 0.04, 0.3]
  - name: boss
    shape: capsule
    a: [0.1, 0.02, -0.1]
    b: [0.1, 0.02, 0.1]
    radius: 0.03
    k: 0
  - shape: box
    pos: [0.05, 0.035, 0]
    size: [0.08, 0.03, 0.08]
    round: 0.004
    sharpWith: [plate]
```

- A name names every copy of a repeated primitive. The primitive it names must be written before it, since a primitive joins only the solid the primitives before it built, so the seam is set on the later of the two; and in the same fold, both outside groups or both in one group, since a group joins the sculpt as a whole over the group's own `k`.
- `snap`, `kiln compare` and `kiln fit` read the seam as the mesh has it. When no vertex along the seam comes out on a crease, `kiln sculpt` reports `sculpt-sharp-unused` on the `sharpWith` line.

`apps/kiln/examples/sculpt/hard-surface.sculpt.yaml` builds a machined bracket this way.

### Paint

A primitive with `op: paint` colours the surface inside its shape and changes nothing else: it never enters the distance fold, so a file with paints gives exactly the same vertices and triangles as without them. Use it for markings, blush, breeding plumage, countershading, stripes and dirt, where adding a colour shape that sits inside the body would swell the surface wherever it comes within its `k`. Here the breast and a mirrored cheek patch are painted onto the body without a bump:

<!-- kiln: robin.sculpt.yaml -->
```yaml
version: 1
name: robin
resolution: 48
smoothness: 0.05
mirror: x
color: '#7a6250'
primitives:
  - shape: ellipsoid
    pos: [0, 0.35, 0]
    radii: [0.2, 0.2, 0.26]
    mirror: false
  - shape: sphere
    pos: [0, 0.6, 0.16]
    radius: 0.13
    mirror: false
  - shape: ellipsoid
    op: paint
    pos: [0, 0.4, 0.2]
    radii: [0.16, 0.18, 0.1]
    mirror: false
    colorBlend: 0.04
    color: '#d8602a'
  - shape: sphere
    op: paint
    pos: [0.1, 0.6, 0.24]
    radius: 0.04
    colorBlend: 0.02
    color: '#f0e0d0'
```

- A paint takes any shape, with `rot`, `mirror` and a tube's points as usual, and must set `color` or `material` (or both). It may set `colorBlend` and `bone`; `k` and `group` are errors, since it moves no surface and folds into no group.
- Its colour is all of it where its shape is at least half its `colorBlend` inside, none where it is at least that far outside, and a smooth ramp between, half where the shape's surface crosses the sculpt's. Its `colorBlend` defaults to the document's, then 0, which paints exactly the surface inside the shape.
- Paints apply in file order like any other primitive: a later paint covers an earlier one, and a union after a paint colours the surface it owns as usual.
- A paint with a `material` splits the mesh like any other primitive, each triangle going to the material that owns most of its centre.
- With `bone`, the painted surface follows that bone, over the wider of its `colorBlend` and `skinBlend`; without one, the paint leaves the bone weights as they are.
- `-json` reports `paints`, each paint's index in `primitives` and its `field` path with the final `vertices` it colours, and `kiln sculpt` warns `sculpt-paint-unused` about a paint that colours none: its shape misses the surface, or lies inside the solid deeper than half its `colorBlend`.

### Blend groups

Each primitive blends with everything before it over its own `k`, so a small `k` that keeps a feather from melting into a body also makes neighbouring feathers read as separate lumps. A blend group folds its members into a field of their own, which then joins the sculpt with the group's own `op` and `k`: the parts of a group flow into each other softly while the group meets the rest with a crisp seam, or the reverse. On the left the crest is a group whose fins blend over 3 cm and meet the head with `k: 0`; on the right the same fins, ungrouped, each blend into the head too and melt into it. The two heads stand apart, which `kiln sculpt` reports as a `sculpt-fragment`:

<!-- kiln: crest.sculpt.yaml expect=sculpt-fragment -->
```yaml
version: 1
name: crest
resolution: 128
smoothness: 0.03
color: '#6e8c78'
groups:
  - name: crest
    k: 0
primitives:
  - shape: sphere
    pos: [-0.4, 0.3, 0]
    radius: 0.25
  - {shape: ellipsoid, pos: [-0.4, 0.55, -0.08], radii: [0.025, 0.12, 0.07], rot: [-0.5, 0, 0], group: crest}
  - {shape: ellipsoid, pos: [-0.4, 0.55, 0.02], radii: [0.025, 0.12, 0.07], rot: [-0.2, 0, 0], group: crest}
  - {shape: ellipsoid, pos: [-0.4, 0.53, 0.12], radii: [0.025, 0.1, 0.06], rot: [0.2, 0, 0], group: crest}
  - shape: sphere
    pos: [0.4, 0.3, 0]
    radius: 0.25
  - {shape: ellipsoid, pos: [0.4, 0.55, -0.08], radii: [0.025, 0.12, 0.07], rot: [-0.5, 0, 0]}
  - {shape: ellipsoid, pos: [0.4, 0.55, 0.02], radii: [0.025, 0.12, 0.07], rot: [-0.2, 0, 0]}
  - {shape: ellipsoid, pos: [0.4, 0.53, 0.12], radii: [0.025, 0.1, 0.06], rot: [0.2, 0, 0]}
```

- A group's members fold in file order into the group's field with their own `op` and `k`, the first starting it, so the first member must be a union. The group's field then enters the sculpt's fold once, at the position of its first member, by the group's `op` over its `k`; the members after the first change nothing where they stand in the file. Members need not be next to each other in the file. Blend groups do not nest; frames do, so a group of parts can still sit in a frame inside another frame (see [Frames and poses](#frames-and-poses)).
- A primitive outside every group blends exactly as without groups, so a file without groups gives the same mesh as before.
- A mirrored member joins its reflection with a hard union before it enters the group, so mirrored left and right parts can share one group, or a primitive with `mirror: false` on each side can have a group each.
- A `subtract` group carves several primitives as one cut, such as a mouth of a few spheres, and an `intersect` group trims by their union. Inside such a group a member paints and weighs bones only when it sets `color` or `material` (or `bone`), as a cut does, and a cut that paints takes its members' own colours. Where a member that does not paint (or weigh) is the surface, the cut keeps the colour (and bone) of what it cuts, whatever the members' order, and a member that paints fades into it over that member's `colorBlend`.
- Colours and bone weights blend the same way: the members share the group's surface by their own `colorBlend` (or `k` for bones), and the group shares the sculpt's over its `colorBlend` (or `k`, widened to `skinBlend`, for bones). A group bound to one bone hands all of its share to that bone.
- A group no primitive joins changes nothing, and `kiln sculpt` warns `sculpt-empty-group` on it.

#### Separate shells

A sculpt is one field with one surface, so parts closer than about two voxels weld into one slab however small their `k`: stacked feathers, scales, armour plates, layered cloth, leaves and petals melt together, and raising the resolution of the whole sculpt to keep them apart costs far more than they need. A group with `surface: separate` leaves the sculpt's fold and is polygonized as a closed surface of its own, over its own bounds at its own `resolution`, so overlapping parts stay distinct surfaces, the way they are modelled by hand. On the left three overlapping vanes in a fused group weld into one slab; on the right the same vanes, each its own shell, stay three:

<!-- kiln: vanes.sculpt.yaml -->
```yaml
version: 1
name: vanes
resolution: 128
smoothness: 0.01
color: '#d8d0c0'
groups:
  - name: fused
  - name: layered
    surface: separate
    shells: member
primitives:
  - shape: tube
    group: fused
    up: [0, 1, 0]
    points:
      - {pos: [-0.2, 0, 0], radius: 0.006, width: 0.04}
      - {pos: [-0.2, 0, 0.3], radius: 0.004, width: 0.03}
    repeat: {count: 3, offset: [0.03, 0.014, 0]}
  - shape: tube
    group: layered
    up: [0, 1, 0]
    points:
      - {pos: [0.12, 0, 0], radius: 0.006, width: 0.04}
      - {pos: [0.12, 0, 0.3], radius: 0.004, width: 0.03}
    repeat: {count: 3, offset: [0.03, 0.014, 0]}
```

- When a part of a fused union group, such as a fin, a quill or a thin plate, is too thin for the sculpt's grid, the fix of its `sculpt-thin-feature` warning (and of a `sculpt-fragment` it leaves) also offers `surface: separate` on the group with the group `resolution` that samples it in two voxels of the group's own bounds, which costs far less than raising the whole sculpt's `resolution`.
- `blend: true` keeps a separate group's join with the main solid as the fused group makes it, a fillet over the group's `k`, while the group is meshed at its own `resolution`: a region that needs finer triangles than the body, such as wings or a face, flows into it without the hard line a separate shell otherwise cuts through it. The shell is the fused surface where the group's field is within `k`, closed inside the main solid, so its edge lies on the body where the fillet ends and the main surface takes over; colours and bone weights blend into the body there as in the fused group, and a later primitive that cuts the body cuts the shell too. With `k: 0` it is the plain shell.
- `shells: group`, the default, makes one shell of the group's own field, its members folded with their own `op` and `k` as in any group, so a feather built of a vane and a shaft is one surface. `shells: member` makes one of each member, after its mirror and each copy of its `repeat`, so every member must be a union.
- A shell samples `resolution` voxels along the longest side of its own bounds (with `shells: member`, each member's), so a 15 cm feather at `resolution: 128` samples about 1.4 mm, whatever the size of the sculpt; `sculpt-thin-feature` measures its primitives against that voxel. A mirrored shell that lies on one side of the mirror plane is sampled there and reflected, so its voxel follows the one side.
- The shells are appended to the main surface in group order and then member order, and a group's `k` and `colorBlend` have nothing to join, since the group is not part of the sculpt's surface. Its members' colours, materials and bones still blend among themselves, a paint whose shape reaches a shell paints it in file order as it would the fused group (a paint declared before the group's first member is painted over by the group, a later one paints over it), and the sculpt's other primitives do not: a feather keeps its own colour and bone right down into the body it is stuck into. A snap reaches a separate group only with `to: <group>`, and a primitive in one can snap onto the main solid.
- `-smooth` smooths only the main surface, and a shell only by its group's `smooth`. The `triangles` budget (and `-target-tris`) is shared by the surfaces in proportion to their areas, so every surface ends up about as finely meshed as the others whatever grid it was sampled at, and many small shells sampled finely do not leave the main surface only a sliver of the budget: a surface whose share is at least the triangles it sampled keeps them all and its leftover goes to the others, and no surface is cut below 32 triangles, so a sculpt of many tiny shells can come out slightly over its budget. `-decimate` keeps the same fraction of every surface. Each surface is decimated on its own, so no two ever weld. The 8 million sampled-triangle limit counts them all, and the surfaces take it in order, main solid first: a shell that runs over what the ones before it left is an error on its group's `resolution` naming the 8 million, what each earlier surface took and a resolution that fits what is left, and raising `triangles` does not help, since it decimates only after extraction. The mesh still has one part per material, and each shell is a closed surface of its own, so the mesh stays watertight.
- `-json` reports each shell under `shells` with its `group`, the `member` it is made of with `shells: member`, its `resolution` and `voxel`, the `sampledTriangles` and `triangles` it has and its `area` in square metres, and the main surface's own `sampledTriangles`, `triangles` and `area` under `mainSurface`, and `kiln sculpt` warns `sculpt-shell-empty` on a group (or member) whose shell extracts no surface. A `subtract` or `intersect` group cannot be separate: it cuts the sculpt's surface.

### Frames and poses

A limb, a jaw, a wing, a fork, a wheel or a lid is a sub-assembly that sits at an angle somewhere on the body and hinges about one point. A frame is a coordinate system for writing such a part: a primitive, group or bone with `frame` is written in the frame's coordinates, and the frame places it, so changing the lean of a neck or the bend of a knee changes one frame instead of every number below it. Frames nest under a `parent`, and `poses` turn or move them by name. Here the upper arm hangs from a shoulder frame, the forearm from an elbow frame under it, and the hand from a hand frame under that, each bone and primitive written along its own +X:

<!-- kiln: limb.sculpt.yaml flags=-pose,bent -->
```yaml
version: 1
name: limb
resolution: 64
smoothness: 0.03
color: '#c8a080'
frames:
  - name: shoulder
    pos: [0.18, 0.62, 0]
    rot: [0, 0, -1.1]
  - name: elbow
    parent: shoulder
    pos: [0.28, 0, 0]
  - name: hand
    parent: elbow
    pos: [0.24, 0, 0]
poses:
  bent:
    elbow: {rot: [0, -1.3, 0]}
  wave:
    shoulder: {rot: [0, 0, 0.9]}
    elbow: {rot: [0, 0, 1.2]}
bones:
  - {name: chest, head: [0, 0.3, 0], tail: [0, 0.7, 0]}
  - {name: upperArm, parent: chest, frame: shoulder, head: [0, 0, 0], tail: [0.28, 0, 0]}
  - {name: forearm, parent: upperArm, frame: elbow, head: [0, 0, 0], tail: [0.24, 0, 0]}
primitives:
  - {shape: ellipsoid, pos: [0, 0.45, 0], radii: [0.16, 0.25, 0.12], bone: chest}
  - {shape: capsule, frame: shoulder, a: [0, 0, 0], b: [0.28, 0, 0], radius: 0.05, radiusB: 0.04, bone: upperArm}
  - {shape: capsule, frame: elbow, a: [0, 0, 0], b: [0.24, 0, 0], radius: 0.04, radiusB: 0.03, bone: forearm}
  - {shape: ellipsoid, frame: hand, pos: [0.04, 0, 0], radii: [0.05, 0.025, 0.04], bone: forearm}
```

`kiln sculpt limb.sculpt.yaml` builds the arm hanging out and down; `-pose bent` turns the elbow 1.3 rad forward, moving the forearm, the hand and the forearm bone with it and nothing else, and `-pose wave` raises the arm and lifts the forearm.

`frames` is a list, at most 256, of mappings of these keys; only `name` is required:

| Key | Meaning |
| --- | --- |
| `name` | The frame's name, unique; `default` is reserved. |
| `parent` | A frame listed before this one that it sits in; sculpt space when absent. |
| `pos` | `[x, y, z]` of the frame's origin in its parent's coordinates, 0 when absent. |
| `rot` | `[x, y, z]` in radians the frame turns by about its origin, in the order a primitive's `rot` uses (Rz · Ry · Rx), 0 when absent. |
| `x`, `lookAt` | Instead of `rot`: the direction, in the parent's coordinates, the frame's +X points along, or a point in the parent's coordinates it points at from `pos`. |
| `up` | With `x` or `lookAt`: the direction the frame's +Y leans towards, made perpendicular to +X; when absent, whichever of +Y, +Z and +X is least parallel to +X, in that order on a tie. |
| `scale` | The frame's uniform scale, positive, 1 when absent. |

- A frame's world transform is its parent's, then `pos`, then `rot`, then `scale`: a point p in the frame is at parent(pos + R · scale · p).
- A part is usually easier to aim than to turn by angles: `x: [0.3, 1, 0.1]` lays a limb written along +X along that direction, `lookAt: [0, 1.4, 0.6]` aims a neck or an eye at a point, and `up` sets which way the part's +Y faces about that axis, its roll. The frame's axes are +X, then `up` with its part along +X taken out, then their cross product, so a frame with `x` and `up` is the frame of the `rot` that turns +X and +Y onto them. `x` or `lookAt` together with a `rot` other than 0, both `x` and `lookAt`, `up` without either, a zero `x` or `up`, an `up` parallel to +X, and a `lookAt` at the frame's own `pos` are errors.
- Every position and direction of a framed primitive is read in its frame: `pos`, `a`, `b`, a tube's points and `up`, a snap's `dir`, and a repeat's `offset`, `pivot` and `rot`. The primitive's own `rot` turns it first, about the same point as without a frame, and the frame turns it after. A tube without `up` takes its default orientation in its frame, so it turns with the frame instead of flipping.
- Every length is multiplied by the scale of the frame and its parents: `radius`, `radiusB`, `radii`, `size`, `round`, `tubeRadius`, each tube point's `radius` and `width`, and a tube's `length`, `bend`, `radius` and `width` when it is written with `from`. `k`, `colorBlend`, `skinBlend`, `smoothness` and a snap's `gap` and `reach` are blend and search distances in sculpt metres and are not scaled.
- A repeat makes its copies in the frame, and the frame then places them; a snap runs after both, against the solid in sculpt space; and the document's `mirror` reflects the result. So a framed primitive blends, cuts, paints, snaps and mirrors exactly as the same primitive written out in sculpt coordinates would, and one frame per side with `mirror: false` on each side's parts works as well as `mirror` on the frame-bound parts.
- A group's `frame` places the members that set no `frame` of their own; a member's own `frame` wins.
- A bone's `head` and `tail` are read in its `frame`, so the skeleton moves with the parts it binds and a pose cannot leave a bone behind.
- A tube point may name a `frame` of its own, so one tube can run from a part in one frame to a part in another, and posing either frame moves that end and bends the tube between instead of tearing the tube off the part. Here the neck starts on the body in sculpt space, passes through a point in sculpt space and ends in the head's frame; `-pose look` moves and turns the head, and the neck follows it:

<!-- kiln: neck.sculpt.yaml flags=-pose,look -->
```yaml
version: 1
name: neck
resolution: 64
smoothness: 0.03
color: '#c8a080'
frames:
  - {name: head, pos: [0, 0.75, 0.15]}
poses:
  look:
    head: {pos: [0.15, 0.68, 0.2], rot: [0, 0.6, 0.3]}
primitives:
  - {shape: ellipsoid, pos: [0, 0.35, 0], radii: [0.18, 0.22, 0.25]}
  - {shape: sphere, frame: head, pos: [0, 0, 0], radius: 0.1}
  - shape: tube
    points:
      - {pos: [0, 0.45, 0.08], radius: 0.07}
      - {pos: [0, 0.6, 0.11], radius: 0.055}
      - {pos: [0, -0.04, -0.02], radius: 0.05, frame: head}
```

A point with `frame` is placed by that frame alone, its `pos` read in the frame and its `radius` and `width` multiplied by the frame's scale; a point without one is placed as the tube is, by the tube's `frame`, its group's, or sculpt space. The spline then runs through the placed points as through any others, and the tube's `up` stays in the tube's own frame. A tube whose points name frames cannot have `rot` or `repeat`, which would turn or copy points of different frames as one, and two consecutive points that their frames place together are an error, as two written together are.
- `poses` maps each pose name to frame names, each with a `rot`, a `pos` or both that replace that frame's values (or, instead of `rot`, an `x` or `lookAt` with an optional `up`, which replace the frame's orientation however the frame gives it; a frame with `lookAt` whose pose moves only its `pos` keeps aiming at its point) while `kiln sculpt -pose <name>` builds the mesh; a frame the pose does not list keeps its own, and a pose sets values rather than adding to them. Without `-pose` the frames' own values apply. A pose is a different mesh, built from scratch; to animate a skinned sculpt, pose its bones in a cutscene instead.
- `-json` reports `frames`, each with its `name`, `parent` and `world` transform in sculpt space as a column-major 4×4 matrix with the pose applied, and `pose`, the name `-pose` gave. `snaps` and every diagnostic stay in sculpt space.
- A file without frames, and frames bound to nothing, give exactly the mesh they gave before.

### Tubes and ribbons

A `tube` sweeps a cross-section along a smooth curve through its `points`, so one primitive makes a limb, a neck, a tail or a toe that bends and tapers, or, with a `width`, a flat bill, feather, leaf, fin or ear, without chaining capsules or flattening ellipsoids.

<!-- kiln: tentacle.sculpt.yaml -->
```yaml
version: 1
name: tentacle
resolution: 128
smoothness: 0.03
color: '#8a5a9c'
materials:
  - name: leaf
    color: '#5f9a3c'
    roughness: 0.7
primitives:
  - shape: tube
    points:
      - {pos: [0, 0, 0], radius: 0.07}
      - {pos: [0.12, 0.25, 0], radius: 0.055}
      - {pos: [-0.08, 0.5, 0.04], radius: 0.04, twist: 0.4}
      - {pos: [0.06, 0.75, 0], radius: 0.022}
      - {pos: [0.2, 0.86, -0.02], radius: 0.006}
  - shape: tube
    material: leaf
    up: [0, 1, 0]
    k: 0.02
    points:
      - {pos: [0.1, 0.3, 0.02], radius: 0.012}
      - {pos: [0.25, 0.36, 0.04], radius: 0.01, width: 0.05}
      - {pos: [0.42, 0.37, 0.02], radius: 0.008, width: 0.035, twist: 0.3}
      - {pos: [0.55, 0.33, 0], radius: 0.005, width: 0}
```

- The centre line is a centripetal Catmull-Rom spline through every point, which neither overshoots into loops nor forms cusps where points crowd together; an open tube leaves its first and last point heading straight on from its neighbour. `radius`, `width` and `twist` change smoothly from point to point without overshooting, so a radius tapering to 0 never dips below it.
- Where the radius changes, each straight piece is a round cone, the convex hull of the balls at its ends, so a tapering tube stays smooth through its joints, and a two-point round tube is that round cone (a `capsule` with a `radiusB` is instead swept by a disc whose radius changes along it, which a joint between two tapered capsules shows as a ridge).
- The cross-section is a flat segment `width` long on either side of the centre line, rounded by `radius`: a `width` of 0 is a round tube, and a larger one a ribbon `2 × radius` thick with rounded edges, which keeps that thickness right out to its edge where a flattened ellipsoid would thin to nothing. The ribbon's flat faces face along `up` at the first point (when absent, whichever of +Y, +Z and +X is least parallel to the curve there, in that order on a tie); from there its orientation follows the curve without spinning about it, and `twist` turns it about the curve on top.
- `closed: true` joins the last point back to the first in a smooth loop, for rings and loops of at least 3 points, with no twist jump at the join.
- A tube is one primitive: `op`, `k`, `material`, `color`, `bone`, `mirror` and `rot` apply to all of it, so it blends into the solid in one piece with no bulges or creases between segments, and a bone bends all of it. `kiln sculpt` divides the curve into straight pieces, one for every 2° the curve turns and 5° it twists, and more where the radius or width curves, at most 128 between two points and 65,536 across the sculpt's tubes.
- `sculpt-thin-feature` measures a tube at its thickest point, so a ribbon is as thin as twice its largest `radius`. An open tube that tapers to an end thinner than two voxels, like both tubes above, is reported as an info rather than a warning, since a tip is meant to be fine: the grid rounds it off a little short. Where the taper instead leaves crumbs beside the tip, as the leaf below does at resolution 160, each crumb is a `sculpt-fragment` warning whose fix names the resolution that keeps the tube whole there, and the tip's info becomes a warning with that fix.

#### Tubes from a line

Most blade-like parts (a leaf, petal, feather, fin, ear, horn, claw, tooth or bill) are a straight or gently curved line with a thickness that swells and tapers along it. Instead of listing points, write the line and the profile: `from`, then `to` or `dir` with `length`, and kiln places the points itself. Here a leaf, a petal from a profile the file declares and a horn are one line each:

<!-- kiln: sprig.sculpt.yaml expect=sculpt-fragment,sculpt-thin-feature -->
```yaml
version: 1
name: sprig
resolution: 160
smoothness: 0.015
color: '#8a6a4a'
materials:
  - name: leaf
    color: '#5f9a3c'
    roughness: 0.7
  - name: horn
    color: '#d8ccb0'
profiles:
  - {name: petal, radius: [[0, 0.02], [0.6, 0.04], [1, 0.01]], width: [[0, 0.02], [0.6, 0.3], [1, 0]], section: lens, edge: 0.3}
primitives:
  - {shape: sphere, pos: [0, 0.1, 0], radius: 0.1}
  - {shape: tube, from: [0.05, 0.15, 0], to: [0.32, 0.3, 0], bend: [0, 0.08, 0], profile: leaf, up: [0, 1, 0], material: leaf}
  - {shape: tube, from: [-0.05, 0.15, 0], to: [-0.25, 0.32, 0.05], profile: petal, up: [0, 1, 0], twist: [[0, 0], [1, 0.6]], material: leaf}
  - {shape: tube, from: [0, 0.17, 0.04], dir: [0, 1, 0.3], length: 0.25, bend: [0, 0, -0.12], profile: horn, material: horn}
```

| Key | Meaning |
| --- | --- |
| `from` | Where the tube starts. A tube has `points` or `from`, not both. |
| `to`, or `dir` and `length` | Where it ends, or the direction it leaves in and its length in metres along it. |
| `bend` | Moves the tip by this offset, less its part along the line, with the curve between bending as t²: `[0, 0.08, 0]` arches the leaf up 8 cm at its tip. |
| `segments` | How many points kiln places along the curve, evenly by length, 3 to 64, 8 when absent. They only shape the centre line, the usual smooth spline through them, so raise it for a longer bend; the profile's keys are kept wherever they fall. |
| `radius`, `width`, `twist` | A number, the same all along, or `[t, value]` keys, t from 0 at `from` to 1 at the tip in increasing order, interpolated without overshoot and held flat beyond the first and last key. `radius` is the half-thickness and is required, unless the profile gives it; `width` and `twist` are 0 when absent. The tube is cut into straight pieces at every key and as finely between as the curve turns, so a narrow neck or a sharp peak keeps its value. |
| `profile` | A profile's name: the tube takes the profile's `radius`, `width`, `twist`, `section` and `edge` for each of them it leaves out. A profile's `radius` and `width` are fractions of the tube's length, so one profile fits a 3 cm claw and a 30 cm horn; the tube's own are metres. |

Everything else about the tube then works as on one written with `points`: `up`, `rot`, `frame`, `mirror`, `snap` (moving every generated point), `repeat`, `bone` and the rest.

The built-in profiles are these `profiles` entries, which a file can replace by declaring one of the same name:

<!-- kiln: builtin-profiles.yaml -->
```yaml
profiles:
  - {name: leaf, section: lens, edge: 0.15, radius: [[0, 0.008], [0.35, 0.02], [1, 0.002]], width: [[0, 0.01], [0.35, 0.2], [1, 0]]}
  - {name: quill, section: lens, edge: 0.2, radius: [[0, 0.012], [1, 0.004]], width: [[0, 0.02], [0.2, 0.07], [0.75, 0.06], [1, 0]]}
  - {name: horn, radius: [[0, 0.14], [0.5, 0.08], [1, 0.008]]}
  - {name: blade, section: lens, edge: 0.05, radius: [[0, 0.03], [0.8, 0.025], [1, 0.004]], width: [[0, 0.06], [0.8, 0.07], [1, 0]]}
```

#### Cross-sections

`section` sets the shape across any tube, written with `points` or `from`:

| `section` | Across the tube |
| --- | --- |
| `stadium` (default) | The flat segment `width` long on either side of the centre line, rounded by `radius`: round at `width` 0, and a ribbon `2 × radius` thick right out to its rounded edge, which reads as a strap or a sausage. The ends are round. |
| `lens` | Biconvex: `radius + width` wide on either side and `radius` thick on either side at the centre, thinning along two arcs to a rim `edge × radius` thick on either side. A leaf, feather, fin, blade or bill keeps a crisp silhouette with a soft body, at any resolution that holds its rim. |
| `ellipse` | `radius + width` wide and `radius` thick on either side, for a flattened limb, a tail or a body segment. |

`edge` (0 to 1, 0.2 when absent) is how thick the lens rim stays as a fraction of the radius; it also rounds an ellipse's outline by that much, and the flat ends of a lens or ellipse tube, which end straight across where a stadium ends in a ball. A stadium has no `edge`. `sculpt-thin-feature` measures a lens at its centre thickness and reports a rim thinner than two voxels as an info: the grid keeps it, but blunter than written.

### Snapping to the surface

A smooth union swells the surface where shapes meet and an ellipsoid's distance is only approximate, so working out by hand where a blended body's surface is lands parts slightly inside it, where they sink, or slightly off it, where they float as stubs. `snap` asks kiln instead: it moves a primitive, or each point of a tube, to `gap` metres from the solid the primitives before it built. Here a row of three feathers lies along the flank of a body blended from two ellipsoids, each feather's six points snapped 6 mm off the surface so its 6 mm-thick underside rests on it, following the swell of the chest, and set close enough together that the curve between them stays within 1.5 mm of that gap:

<!-- kiln: wing.sculpt.yaml -->
```yaml
version: 1
name: wing
resolution: 160
smoothness: 0.06
mirror: x
color: '#b8a888'
materials:
  - name: feather
    color: '#5a4a3a'
    roughness: 0.7
primitives:
  - shape: ellipsoid
    pos: [0, 0.4, 0]
    radii: [0.16, 0.18, 0.3]
  - shape: ellipsoid
    pos: [0, 0.48, 0.16]
    radii: [0.13, 0.14, 0.14]
  - shape: tube
    material: feather
    k: 0
    up: [1, 0, 0]
    snap: {gap: 0.006, dir: [1, 0, 0]}
    points:
      - {pos: [0.2, 0.52, 0.12], radius: 0.006, width: 0.01}
      - {pos: [0.2, 0.51, 0.06], radius: 0.006, width: 0.02}
      - {pos: [0.2, 0.5, -0.01], radius: 0.006, width: 0.03}
      - {pos: [0.2, 0.49, -0.07], radius: 0.006, width: 0.03}
      - {pos: [0.2, 0.47, -0.14], radius: 0.006, width: 0.015}
      - {pos: [0.2, 0.45, -0.2], radius: 0.006}
  - shape: tube
    material: feather
    k: 0
    up: [1, 0, 0]
    snap: {gap: 0.006, dir: [1, 0, 0]}
    points:
      - {pos: [0.2, 0.45, 0.1], radius: 0.006, width: 0.01}
      - {pos: [0.2, 0.45, 0.04], radius: 0.006, width: 0.02}
      - {pos: [0.2, 0.44, -0.03], radius: 0.006, width: 0.03}
      - {pos: [0.2, 0.42, -0.09], radius: 0.006, width: 0.03}
      - {pos: [0.2, 0.41, -0.16], radius: 0.006, width: 0.015}
      - {pos: [0.2, 0.39, -0.22], radius: 0.006}
  - shape: tube
    material: feather
    k: 0
    up: [1, 0, 0]
    snap: {gap: 0.006, dir: [1, 0, 0]}
    points:
      - {pos: [0.2, 0.38, 0.08], radius: 0.006, width: 0.01}
      - {pos: [0.2, 0.38, 0.02], radius: 0.006, width: 0.02}
      - {pos: [0.2, 0.37, -0.03], radius: 0.006, width: 0.03}
      - {pos: [0.2, 0.36, -0.09], radius: 0.006, width: 0.03}
      - {pos: [0.2, 0.35, -0.14], radius: 0.006, width: 0.015}
      - {pos: [0.2, 0.33, -0.2], radius: 0.006}
```

`snap` is a mapping of these keys, all optional:

| Key | Meaning |
| --- | --- |
| `gap` | The distance in metres from the surface to put the anchor at, 0 when absent: positive outside, negative inside. |
| `dir` | A direction to move along, any length. Without it the anchor moves to the closest point at the gap. |
| `mode` | `onto` (the default) moves the anchor to the gap from either side, along `dir` the nearer way (`+dir` on a tie); `outside` moves only an anchor closer than the gap (or inside), out along `+dir`, and leaves the rest where they are; `inside` moves only an anchor farther than the gap, in along `+dir`. Without `dir`, `outside` and `inside` move such an anchor to the closest point at the gap. |
| `to` | A blend group: the target is that group's own field, folded over its members before this primitive, instead of the whole solid. |
| `reach` | How far the anchor may move, in metres; the diagonal of the target's bounds when absent. |

- The anchor is a sphere's, ellipsoid's, box's or torus's `pos`, a capsule's `a` (its `b` moves by the same offset, so the capsule keeps its length and direction), or every point of a tube. A point's own `snap` overrides its tube's, `snap: false` on a point keeps it exactly where it is written, and a point can snap when its tube does not.
- The target is the solid the primitives before this one in the file build, folded exactly as the sculpt folds them, smooth-union swell, cuts and approximate ellipsoid distance included, with paints left out. A group counts once its first member is before this primitive, with the members before it. So a snapped primitive is itself part of the target of later snaps, and the first primitive cannot snap.
- Only the anchors snap. A tube's curve between two snapped points is not projected onto the surface, so across a convex surface it cuts inside the gap, and can sink into the target, and across a concave one it floats off; the farther apart the points and the tighter the surface curves, the more. Space a tube's points more closely where the target curves sharply, as the feathers above do with a point every 6 to 7 cm.
- `rot` turns the primitive first, about the point it turns about as written (a tube's centroid, a capsule's midpoint, any other shape's `pos`); the snap then moves the turned shape.
- The document's mirror reflects the snapped primitive as it does any other, and the reflection is not snapped again. Give the target and the snapped primitive the same mirror, as above, so the reflection lands on the target's reflection.
- Without `dir` the anchor takes Newton steps along the field's gradient (a central difference over 1e-5 m), at most 32, until it is within 1e-6 m of the gap; if those do not get there within `reach`, it searches along the gradient at the start instead. With `dir` it steps along the line by 0.9 of its distance from the gap (at least 0.1 mm) and then halves the step 48 times around the crossing, so a thin part of the target narrower than its step can be stepped over. All of it is float64 with fixed steps, independent of `resolution`.
- A snap that finds no point at the gap within `reach` is an error on its line, naming the anchor and the closest it came; point `dir` at the surface or raise `reach`.
- `-json` reports `snaps`, each anchor's field path (such as `primitives[2].points[1].pos`), the `pos` it was snapped to in sculpt space, before `-center`, `-ground` or `-normalize-size` move the mesh, and how far it `moved`, so a scene can place things against the same surface.

### Repeating a primitive

Feathers, scales, spines, teeth, toes, petals, pickets and spokes are rows of near-identical parts whose angle, length and colour change a step at a time. `repeat` writes that row from one primitive: `count` copies, the first exactly as written and each next one stepped further towards the full `offset`, `rot`, `scale` and `color`, so the copies are graded and fanned instead of identical and evenly spaced. Here five ribbon feathers fan through 1.2 rad about their shared root, each shorter than the one before down to 0.7 of the first and fading from the body's white to grey:

<!-- kiln: tailfan.sculpt.yaml -->
```yaml
version: 1
name: tailfan
resolution: 128
smoothness: 0.03
color: '#f2f0ea'
primitives:
  - shape: ellipsoid
    pos: [0, 0.3, 0]
    radii: [0.12, 0.12, 0.2]
  - shape: tube
    k: 0.01
    up: [0, 1, 0]
    repeat: {count: 5, rot: [0, 1.2, 0], pivot: [0, 0.32, -0.15], scale: 0.7, color: '#707070'}
    points:
      - {pos: [0, 0.32, -0.15], radius: 0.012, width: 0.015}
      - {pos: [0.085, 0.34, -0.274], radius: 0.01, width: 0.04}
      - {pos: [0.169, 0.36, -0.398], radius: 0.009, width: 0.03}
      - {pos: [0.209, 0.37, -0.455], radius: 0.004}
```

`repeat` is a mapping of these keys; only `count` is required:

| Key | Meaning |
| --- | --- |
| `count` | How many copies, 2 to 256. |
| `offset` | `[x, y, z]` in metres the last copy moves by, 0 when absent, or keys (below). |
| `rot` | `[x, y, z]` in radians the last copy turns by about `pivot`, in the order `rot` uses (Rz · Ry · Rx), 0 when absent, or keys. |
| `scale` | The last copy's uniform scale about `pivot`, positive, 1 when absent, or keys. |
| `pivot` | The point the copies scale and turn about; when absent, the point the primitive's own `rot` turns it about (a capsule's midpoint, a tube's centroid, any other shape's `pos`). |
| `color` | `'#rrggbb'` the last copy takes, or keys; when absent every copy keeps the primitive's colour. |
| `ease` | How the steps are spaced: `linear` (the default), `in` (t²), `out` (1 − (1 − t)²) or `inOut` (2t² up to one half, then 1 − 2(1 − t)²). |
| `along`, `t`, `align`, `closed` | Place the copies along a curve instead; see [Along a curve](#along-a-curve). |
| `alternate` | Changes every n-th copy, such as every other spoke or every second scale of a staggered row; see below. |

- Copy j of N has t = ease(j / (N − 1)), from exactly 0 for the first to exactly 1 for the last. It is the primitive, turned first by its own `rot`, then scaled by lerp(1, `scale`, t) about `pivot`, turned by t · `rot` about `pivot` and moved by t · `offset`.
- `offset`, `rot`, `scale` and `color` can instead be keys, a list of `[t, value]` pairs at increasing t from 0 to 1: copy j takes the value at its own t, interpolated linearly between the keys around it and held at the first or last key's value beyond them. A key is the copy's whole value, not a fraction of an end value: `scale: [[0, 0.6], [0.5, 1.2], [1, 0.6]]` makes the middle copies the largest, `offset: [[0, [0, 0, 0]], [0.5, [0.3, 0, 0]], [1, [0.3, 0.2, 0]]]` steps the copies along X and then up, and `color: [[0, '#202020'], [1, '#e0e0e0']]` gives each copy the colour at its t, mixed in linear space, whatever the primitive's own colour. A repeat written with end values gives exactly the copies it gave before keys existed.
- `alternate` is a mapping of `every`, `first`, `offset`, `rot`, `scale` and `color`, which change copies `first`, `first` + `every`, `first` + 2 · `every` and so on: `every` is 2 to `count`, 2 when absent, and `first` a copy's index, `every` − 1 when absent, so `every: 2` changes the odd copies and `every: 3` the third, sixth and so on. Its `offset` and `rot` apply after the copy's own, about the same point, its `scale` multiplies the copy's, and its `color` replaces the copy's colour. `alternate: {offset: [0, 0.01, 0]}` lifts every second copy of a row by a centimetre, and `alternate: {scale: 1.4, color: '#c03020'}` makes every other spoke thicker and red.
- Every length scales with the copy (`radius`, `radiusB`, `radii`, `size`, `round`, `tubeRadius`, and each tube point's `radius` and `width`), every position moves with it (`pos`, `a`, `b`, the tube's points), and a tube's `up` turns with it. A tube without `up` keeps the first copy's default orientation, turned, so a fan of ribbons does not flip as it turns past an axis.
- With `color`, copy j's colour is the primitive's (its own `color`, else its material's) mixed with the end colour by t in linear space, as colours blend everywhere else; the first copy has exactly the start colour and the last exactly the end colour. A cut or paint with a repeat `color` paints, as one with its own `color` does.
- Every copy takes the primitive's `op`, `k`, `colorBlend`, `material`, `group`, `bone`, `mirrorBone`, `mirror` and `snap`, and the copies stand in the file where the primitive does, in order. So they fold, blend, join a group, cut, paint and snap exactly as the same primitives written out by hand would: copy j blends with copies 0 to j − 1 like any later primitive, and with `snap` each copy snaps on its own, onto the solid built before it, the earlier copies included.
- All of it is float64, each copy computed from its own index; `jitter` adds a hash of the seeds and that index, never a random draw.
- Every copy counts towards the limits, such as the 65,536 straight pieces of a sculpt's tubes, and a sculpt may have at most 4,096 primitives once its repeats are expanded.
- A copy is named `primitives[i]#j` in diagnostics and `-json` (`snaps`, `paints`, `owners`), followed by `(name#j)` when the primitive has a `name`, such as `primitives[1]#4.pos` for the last copy's snapped anchor, and placed on the authored key's line, or on the `repeat` line for the copy as a whole: `sculpt-thin-feature` warns about each copy that `scale` takes below two voxels by its own name. The rounded-tip info of a repeated tube, like the feathers above, is reported once, for the first copy with such a tip. A repeated primitive's `colorBlend` is warned about by `sculpt-color-blend-ignored` only when it changes no copy: copy #0 of a repeated first primitive or first group member starts the solid, but the later copies have an edge that blends over it.

#### Along a curve

Spines down a back, scales along a tail, teeth round a jaw, buttons down a coat and spokes round a hub follow a curve rather than a straight step. `along` places the copies along a curve at even steps of its length, and with `align: tangent`, the default, turns each copy as the curve turns. Here nine spines run along the caterpillar's body tube, largest in the middle, and every other one leans to the side and turns yellow:

<!-- kiln: caterpillar.sculpt.yaml -->
```yaml
version: 1
name: caterpillar
resolution: 128
smoothness: 0.02
color: '#6f9a40'
primitives:
  - shape: tube
    name: body
    points:
      - {pos: [0, 0.08, -0.3], radius: 0.05}
      - {pos: [0, 0.11, -0.1], radius: 0.07}
      - {pos: [0, 0.09, 0.1], radius: 0.07}
      - {pos: [0, 0.12, 0.3], radius: 0.05}
  - shape: capsule
    a: [0, 0.04, 0]
    b: [0, 0.16, -0.03]
    radius: 0.016
    radiusB: 0.008
    k: 0.01
    repeat:
      count: 9
      along: body
      t: [0.1, 0.9]
      scale: [[0, 0.7], [0.5, 1.3], [1, 0.7]]
      alternate: {rot: [0, 0, 0.5], color: '#e0c040'}
```

| Key | Meaning |
| --- | --- |
| `along` | The curve: a tube's `name`, whose centre line it follows as the tube's own `rot` and `frame` place it, or a list of 2 to 256 `[x, y, z]` points it runs through, in the primitive's frame. Either is a centripetal Catmull-Rom spline through its points, as a tube's centre line is. |
| `t` | `[from, to]`, the stretch of the curve the copies cover, as fractions of its length from 0 at its first point to 1 at its end; `[0, 1]` when absent. `from` may be larger than `to` to run backwards. |
| `align` | `tangent` (the default) turns each copy with the curve's rotation-minimising frame, the frame a tube's ribbon follows; `none` only moves it. |
| `closed` | With listed points, `true` joins the last point back to the first in a smooth loop, of at least 3 points; a named tube is closed or open by its own `closed`. |

- Write the primitive about the origin, as it should sit at its point on the curve with the first copy's orientation: copy j is carried from the origin to its own point and, with `align: tangent`, turned as the curve turns from the first copy's point to its own. The spines above stand on the body because each is written from 4 cm over its point on the centre line, inside the body, to 16 cm over it.
- The copies sit at fractions `from` + (`to` − `from`) · ease(j / (N − 1)) of the curve's length, the first exactly at `from` and the last at `to`. On a closed curve whose `t` covers the whole loop they step by 1 / N instead, so the last does not land on the first.
- `offset`, `rot`, `scale` and `alternate` apply about the origin before the curve places the copy, in the first copy's orientation, so they turn with the curve too: the alternate spines above lean sideways from the body wherever it bends. A repeat along a curve has no `pivot`.
- A named tube may come before or after the primitive in the file and sit in any frame or group, but must not repeat or snap. Its `width`, `twist` and `up` do not change the curve.

### Character detail

Hair, collars and frills need hundreds of thin, slightly different parts. Locks, strands, panels, gathers and trims author them in a few lines, and material keys make them read as cloth and hair. Here a bob of crescent locks is laid over the scalp, a band drapes round the neck with a rolled, striped edge, and two gathered tiers of a half-transparent veil turn slightly apart:

<!-- kiln: tuft.sculpt.yaml -->
```yaml
version: 1
name: tuft
resolution: 100
smoothness: 0.02
color: '#f2d6c4'
materials:
  - {name: hair, color: '#7fb8d8'}
  - {name: collar, color: '#3a7fc0', doubleSided: true}
  - {name: veil, color: '#ffffff', alpha: 0.5}
groups:
  - {name: hair, surface: separate, resolution: 192, k: 0}
primitives:
  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.1}
  - {shape: capsule, a: [0, 0.22, 0], b: [0, 0.05, 0], radius: 0.05}
  - shape: tube
    group: hair
    material: hair
    section: crescent
    edge: 0.4
    radius: [[0, 0.006], [1, 0.002]]
    width: [[0, 0.008], [0.5, 0.025], [1, 0.002]]
    gradient: [[0, '#4f88b8'], [1, '#c8ecf8']]
    locks: {pos: [0, 0.3, 0], radii: [0.1, 0.1, 0.1], around: [0.8, 5.48], count: 10, length: [0.2, 0.24], lift: 0.005, flare: 0.15, flick: 0.02, sway: [0.01, 1], seed: 1}
  - shape: panel
    material: collar
    k: 0
    thickness: 0.01
    conform: 0.001
    roll: 0.004
    trim: {width: 0.006, inset: 0.012, color: '#ffffff'}
    wrap: [[0.05, 0.2], [0.1, 0.17], [0.13, 0.12]]
    outline: [[-0.15, 0], [0.15, 0], [0.15, 0.09, 0.02], [-0.15, 0.09, 0.02]]
  - shape: tube
    material: veil
    k: 0
    closed: true
    up: [0, 0, 1]
    gather: {count: 10, depth: 0.008, flare: 0.01}
    trim: {width: 0.006, color: '#3a7fc0'}
    points:
      - {pos: [0, 0.08, 0.06], radius: 0.005, width: 0.02}
      - {pos: [0.06, 0.08, 0], radius: 0.005, width: 0.02}
      - {pos: [0, 0.08, -0.06], radius: 0.005, width: 0.02}
      - {pos: [-0.06, 0.08, 0], radius: 0.005, width: 0.02}
    repeat: {count: 2, offset: [0, -0.03, 0], scale: 1.15, jitter: {rot: [0, 0.2, 0], seed: 4}}
```

| Key | Meaning |
| --- | --- |
| `locks` | On a tube, replaces its points with `count` locks laid over the scalp ellipsoid `pos`, `radii`: each runs from near `crown` (the scalp's top) over the scalp `lift` m above it towards its azimuth, spread across `around` (radians about +Y from +Z), then hangs `flare` radians out from the vertical until it is its seeded `length` [min, max] m long. `sway: [m, waves]` swings it sideways in an S growing to the tip and `flick` m turns its last 40% out (in when negative). The tube's `radius`, `width` and `twist` run root to tip; write layers (crown, fringe, sides, back) as separate tubes over slightly different scalps. |
| `section: crescent` | A stadium bent across its width so its edges curl `edge` times the half-width towards -`up`: a lock cupping the head, its tips rounded. Locks take the scalp's outward normal as `up`. |
| `strands` | On a tube, replaces its points with `count` (2 to 256) tubes interpolated across the sheet the `guides` (2 to 64 curves, root first) span, looping when `closed`. `clumps` gathers neighbours into that many clumps, whose tips `clump` (0.6) pulls to the clump's centre; `length` is each strand's seeded fraction of its guide's length; `flyaway: [fraction, m]` throws that fraction of strands off by up to m at the tip; `jitter` m offsets every strand, growing to the tip. Each strand or lock is its own copy, `primitives[i]#j`. |
| `gradient` | On a tube, `[[t, '#rrggbb'], ...]`: the colour along it from 0 at its first point to 1 at its end, blended linearly; a point's `color` sets one key instead. On strands and locks, root to tip. |
| `bones` | On a tube, `[[t, bone], ...]`: the surface's weight moves smoothly from bone to bone along it, so a strand or a tail bends with a chain; a point's `bone` sets one key instead. Not on a mirrored tube. |
| `gather` | On a ribbon tube, moves the ribbon along its normal by f^`falloff` · (`flare` + `depth` · sin(2π · `count` · t + `phase`)), f rising from 0 at the edge against cross(tangent, `up`) to 1 at the other: the waves die out at the gathered edge and open towards the free one, which `flare` turns out like a hem. A closed tube needs a whole `count`. The gathered distance is scaled down to stay smooth, so blends with it reach further than their `k`; give it `k: 0` or a separate surface. Few deep waves on tiers that widen down the skirt cascade; per-point `width`s that dip at the sides make a handkerchief hem. |
| `trim` | On a ribbon tube or panel, colours the band `width` m wide starting `inset` m in from the edge: a tube's free edge (the gather's), or a panel's outline, as a hem band or a collar's stripes. |
| `jitter` | In a repeat, `offset`, `rot`, `scale` and `length` (a tube or capsule's, from its first point or `a`) vary each copy by up to ± that much, hashed from the file's `seed`, the jitter's `seed` and the copy's index. |
| `panel` | A shape: the `outline` polygon of `[u, v]` corners, or `[u, v, r]` to round one by r, `thickness` thick. Without `wrap` it lies in XY; with `wrap`, a list of `[r, y]` points, v runs down that meridian and u round the Y axis at its radius, from +Z, so a flat cut becomes a collar, sleeve or skirt panel; `aspect` below 1 flattens its depth. An outline wider than the circumference closes into a seamless band. |
| `conform` | On a panel, lays the sheet that many metres off the solid the primitives before it built, wherever that solid lies within 0.3 times the wrap's largest radius of it: the wrap only places the outline, and the collar, sash or cuff drapes over the body's own shape. Keep it under half the thickness, or give the panel a `k`, so the sheet sinks into the body instead of trapping slivers of air along its rim. |
| `roll` | On a panel, rolls its rim outwards into a bead of that radius, a folded or piped edge. |

- Material `alpha` below 1 writes a blended material, `doubleSided` draws both faces, `unlit` ignores lights, and `emissive` with `emissiveStrength` makes it glow; painting and baking keep the alpha. `clearcoat` lacquers paint, `sheen` gives feathers and felt their soft rim and `subsurface` lets skin and wax scatter light, as the material file keys of the same names do; CAD materials take them too. For solid scattering, set `radius` above 0. The GLB stores the radius in metres as both thickness and attenuation distance in `KHR_materials_volume`. Omit it for thin scattering. Toon shading, outlines and rim light are not exported to `.glb`, so a sculpt has no keys for them.
- Give locks, strands and frills `k: 0`, or a separate group, so they do not melt into each other, and a resolution that holds their thickness: two voxels at least. A separate group with `shells: member` keeps every lock its own shell, so overlapping locks stay distinct.
- An anime head is a recipe rather than a shape: a cranium ellipsoid, a narrower jaw ellipsoid blended in front and below it, a small sphere for the pointed chin, cheek ellipsoids and a tiny nose ellipsoid, all with a small `k` so the face front stays flat. Paint the eyes onto it with layered `op: paint` ellipsoids (white, iris, a darker top and lighter bottom for the iris gradient, pupil, `unlit` highlights) under a thick paint tube for the upper lash line, and bake them with `-color-texture 4096` so their edges stay crisp. [`examples/sculpt/anime-figure.sculpt.yaml`](../../../apps/kiln/examples/sculpt/anime-figure.sculpt.yaml) builds a whole figure this way.
- `kiln fit` varies a panel's `pos`, `rot`, `thickness`, `conform`, `roll`, `wrap[k][c]` and `outline[k][c]`, and a tube's `locks.pos`, `locks.radii`, `locks.length`, `locks.lift`, `locks.flare`, `locks.flick`, `locks.sway` and `gather.depth`; `-auto` suggests the locks' scalp, lift and lengths and the last point of a panel's wrap, so a skirt's flare and length and the hair's volume fit to concept views.

### Surface detail

Smooth blends give a soft clay surface. `detail` adds the small forms on top of it: pores, scales, bark, hammered metal, rock cracks, wrinkles, creases, ribs and grooves. Each entry is one layer, a pattern n between -1 and 1 that moves the surface along its normal by `amplitude` × n, out where n is positive. The document, each group and each primitive carries at most 4 layers. Here a stone gets a lumpy fbm surface and, around one spot, sharp ridged cracks:

<!-- kiln: stone.sculpt.yaml -->
```yaml
version: 1
name: stone
resolution: 160
color: '#8a8378'
primitives:
  - shape: ellipsoid
    pos: [0, 0.2, 0]
    radii: [0.3, 0.2, 0.25]
    detail:
      - type: fbm
        amplitude: 0.012
        scale: 0.12
        seed: 4
      - type: ridged
        amplitude: 0.006
        scale: 0.05
        octaves: 2
        region:
          shape: sphere
          pos: [0.15, 0.1, 0.1]
          radius: 0.12
        falloff: 0.04
```

| Key | Meaning |
| --- | --- |
| `type` | `fbm`: smooth gradient noise summed over octaves, for lumps, pores and bark. `ridged`: 1 − 2·abs(fbm), sharp crests between soft hollows, for creases, wrinkles and cracks. `voronoi`: 3D cellular Worley F1 bumps (`1 − 2·min(1, F1)`), for scales, cobbles and (with `invert: true`) pores. `cracks`: 3D cellular Worley edge cracks (`2·min(1, 2·(F2 − F1)) − 1`), recessed along cell borders, for rock cracks and (with `invert: true`) raised veins. `stripes`: sin(2π · p·`dir` / `scale`), for ribs, grooves and fabric folds. |
| `amplitude` | How far the surface moves, in metres, positive and at most `scale` / 2; more would fold the surface over itself. |
| `scale` | The feature size in metres: one noise or cellular cell, or one stripe period. Mutually exclusive with `frequency`. |
| `frequency` | Alternative to `scale`: cycles per metre (`scale` = 1 / `frequency`), positive. |
| `octaves` | Multi-octave types (`fbm`, `ridged`, `voronoi`, `cracks`) only: 1 to 6 (3 when absent for `fbm`/`ridged`, 1 for `voronoi`/`cracks`). |
| `lacunarity` | Multi-octave types only: frequency multiplier per octave, > 1 (2 when absent). |
| `gain` | Multi-octave types only: amplitude multiplier per octave, in (0, 1] (0.5 when absent). |
| `seed` | An integer (0 when absent) that picks another pattern of the same kind. |
| `dir` | `stripes` only, and required there unless `flow` is set: `[x, y, z]`, the direction the stripes change along. |
| `flow` | Optional: the direction field the pattern follows, one of `{tube: true}` (a tube primitive's own centre line), `{axis: [x, y, z]}` (one direction) or `{toward: [x, y, z]}` (the direction toward a point). Noise and cellular patterns stretch along it, and stripes change along it, so they become bands across it. See below. |
| `stretch` | With `flow`, for `fbm`, `ridged`, `voronoi` and `cracks`: how many times longer the pattern is along the flow than across it, 1 to 16 (4 when absent). |
| `ridge` | Optional boolean: sharpens `fbm` into `ridged`, `stripes` into sharp folded creases (`1 − 2·abs(sin)`), and `voronoi` into `cracks`. |
| `invert` | Optional boolean: negates the pattern so raised bumps or ridges become recessed pores, cracks or grooves. |
| `layer` | `mesh` (the default, or `both`): the sampled surface moves and normal-map bakes see it too. `normal`: the mesh stays as it is and only the baked normal map carries the layer; see below. |
| `region` | Optional: a `sphere`, `ellipsoid`, `capsule` or `box` with the keys that shape takes as a primitive (`pos`, `radius`, `radii`, `size`, `round`, `a`, `b`, `radiusB`, `rot`). The layer is full inside it and fades out across `falloff`. |
| `falloff` | With `region` only: the width in metres of the region's edge, `scale` when absent. |

A pattern without `flow` is the same in every direction, which reads as clay, stone or bark. Feather barbs, scale rows, wood grain and the plates down a tail run one way across a surface; `flow` gives them that way:

- `{tube: true}` follows the centre line of the tube the layer is on, round every bend: the pattern's coordinates are the length along the centre line and the offset from it in the tube's own cross-section frame, so rings of `stripes` stay square to the tube and stretched noise runs along it. A point is measured from the sub-segment nearest it, so on the inside of a tight bend the pattern can jump a little where the nearest sub-segment changes.
- `{axis: [x, y, z]}` is one direction in the frame the layer is evaluated in: the primitive's own axes after `rot`, or the group's frame.
- `{toward: [x, y, z]}` runs out from a point written like a region's `pos`, relative to the primitive's centre or in the group's frame: `stripes` become rings about it and stretched noise rays from it. Across the flow the pattern has its `scale` at the point's distance from the centre (at least `scale`), and grows or shrinks in proportion nearer or farther, so place the point at or beyond the surface rather than at the centre.

The pattern is stretched in space, so on the surface it is stretched along the flow's direction within the surface; where the flow runs straight into the surface rather than along it, the pattern there is the same in every direction. Here a tail carries scale plates that stretch along it and a row of grooves across it:

<!-- kiln: tail.sculpt.yaml -->
```yaml
version: 1
name: tail
resolution: 128
color: '#5f7a4a'
primitives:
  - shape: tube
    from: [0, 0.1, 0]
    to: [0.6, 0.1, 0]
    bend: [0, 0.12, 0]
    radius: [[0, 0.06], [1, 0.015]]
    detail:
      - type: cracks
        amplitude: 0.004
        scale: 0.03
        flow: {tube: true}
        stretch: 1.6
      - type: stripes
        amplitude: 0.002
        scale: 0.06
        flow: {tube: true}
```

- A primitive's detail lives in the primitive's own frame: the pattern, `dir` and `region` are measured from its `pos` (a capsule's midpoint, a tube's centroid) along its own axes after `rot`, so the detail moves and turns with it, and `kiln fit` moving it does not make the pattern swim. A mirrored primitive and its reflection take the detail once, after they are joined, with the pattern of the primitive's own side reflected onto the other, so the mesh stays exactly symmetric; a primitive centred on the plane gets one pattern reflected at the plane, which leaves the same faint crease on the plane as a group's detail. Each copy of a `repeat` carries the detail moved, turned and scaled with it, its `amplitude` and `scale` included, with its `seed` raised by the copy's index so no two copies look the same.
- A group's detail moves the group's whole blended surface, in sculpt space, or in the group's `frame` when it sets one, so a pose that turns the members carries the pattern with them; with the document's `mirror` its pattern is reflected at the plane, which leaves a faint crease on the plane where the pattern meets its reflection.
- Document-level `detail` moves the whole sculpt's folded surface in sculpt space (reflected across the document's `mirror` plane when set), expanding the sampled grid and every separate shell's grid by its amplitude.
- In a `surface: separate` group the detail moves the shell's surface: the shell's grid grows to hold it, and `sculpt-detail-undersampled` measures a layer against the shell's own voxel and names the group's `resolution`.
- Detail is part of the surface, so it is bounded exactly: the sampled box grows by the amplitudes, colours and bone weights follow the moved surface, and `kiln compare` and `kiln fit` see it. `snap` targets the surface without detail, so a snapped part sits within the target's amplitude of the surface the mesh draws.
- The grid has to sample the pattern: a mesh layer needs at least 4 voxels across its `scale` and 2 across its finest octave (`scale` / `lacunarity`^(`octaves` − 1)), and `kiln sculpt` warns `sculpt-detail-undersampled` on a layer that has fewer, naming the resolution that samples it. Detail adds a few noise evaluations per sample for each layer near the surface, so the stone above takes about as long as without it.

Detail finer than the mesh should hold, such as pores, fine wrinkles or scales on a game asset with a triangle budget, belongs in a normal map. With `-normal-map` (`auto` by default), `kiln sculpt` bakes one into a `.glb`, `.fbx`, `.dae` or USD file: over the same unwrapped UVs as `-color-texture`, each texel looks along the mesh normal, out to a cage on either side, for the surface the field gives with every layer, `layer: normal` included (a separate shell's texels search that shell's own surface, so a shell lying close to another surface never takes its normals), and stores that surface's normal in the tangent frame the `.glb`'s `TANGENT` gives the vertex, the frame NSGo Game and other glTF viewers shade the map with. So the map also restores mesh detail that `triangles` or `-decimate` took off the mesh. Here the lumps are meshed, while the ridged wrinkles exist only in the 512-texel map of a 3,000-triangle mesh, which gives their finest octave about 2.6 texels:

<!-- kiln: pebble.sculpt.yaml flags=-normal-map,512 -->
```yaml
version: 1
name: pebble
resolution: 96
triangles: 3000
color: '#8a8378'
primitives:
  - shape: ellipsoid
    pos: [0, 0.2, 0]
    radii: [0.3, 0.2, 0.25]
    detail:
      - type: fbm
        amplitude: 0.012
        scale: 0.12
        seed: 4
      - type: ridged
        layer: normal
        amplitude: 0.004
        scale: 0.03
```

- `-normal-map auto` bakes a 1024-texel map, or 2048 when the UV charts do not fit or when 1024 would give a normal layer fewer than 2 texels across its finest octave, whenever the sculpt has a `layer: normal` layer and writes a `.glb`, `.fbx`, `.dae` or USD file; a sculpt with mesh layers only is not baked. A size, a power of two from 64 to 4096, bakes at that size whatever the layers, and `off` bakes nothing. When the colours are baked too, both textures share one atlas and one size: an explicit size on either flag sets it, and two different explicit sizes are a usage error.
- `-json` reports `normalMap` with its `size`, the `coverage` of its texels by triangles, the `cage` in metres each texel searched to, and the `misses`: texels whose search found no surface, which take the normal of the nearest surface point instead. More than 1% of misses is a `sculpt-normal-map-miss` warning, usually a part decimated so far that its mesh no longer lies near its surface. A normal layer that is not baked, with `-normal-map off` or an `.obj` or `.stl` output, is a `sculpt-detail-unbaked` warning.
- A texel samples the pattern once, so a normal layer needs about 2 texels across its finest octave on the surface; finer detail aliases into noise. Every chart gets the same texels per metre, so a small part, such as an eye or a claw, gets few texels in all, and a fine layer on it needs a large map. `-json` reports each normal layer in `normalMap.layers`: its `path`, the wavelength of its `finest` octave in metres and the `texels` across it, measured on the triangles the layer moves (those within the primitive's or group's `k`, or two voxels, of its own surface, inside its `region`). A layer with fewer than 2 is a `sculpt-normal-map-coarse` warning on its line, whose fix names the map size that would carry it, or says that none up to 4096 does.
- `kiln sculpt -preview`, `-shading matcap` and `-shading clay` draw the map, so the preview shows the baked detail; `-shading ao` does not.
- A boned sculpt is baked at its rest pose; NSGo Game skins the map's tangents with the normals, so the detail follows the pose.

### Baking AO and ORM maps

`kiln sculpt` can also bake deterministic SDF **Ambient Occlusion** (`-ao-map`) and packed **ORM** (`-orm-map`: R = occlusion, G = roughness, B = metallic) maps onto the same shared UV atlas and size as `-color-texture` and `-normal-map`:

- `-ao-map auto|off|<size>` marches the detailed SDF (including `layer: normal` detail layers and respecting `surface: separate` shells) along the surface normal and four 45° hemisphere directions at each covered texel, dilating charts by 4 texels to prevent seam bleeding. `auto` (the default) bakes at 512 texels (up to 2048 if the UV charts need more room, or matching another explicit map size) whenever the sculpt declares `aoRadius`, `aoStrength` or `aoDarken` or when `-orm-map` bakes; sculpts without those settings write the same bytes as before. `-ao-radius` and `-ao-strength` override the document's `aoRadius` and `aoStrength`.
- `-orm-map auto|off|<size>` bakes a linear `metallicRoughnessTexture` per texel, smoothly blending per-material `roughness` and `metallic` across each primitive's `colorBlend` band (eliminating triangle-edge material seams on decimated meshes) and evaluating 6-point SDF Laplacian curvature for `curvatureRoughness` modulation. Unless `-ao-map off` is given, AO is packed into the ORM image's R channel and both `occlusionTexture` and `metallicRoughnessTexture` reference that single embedded PNG. `auto` bakes whenever `curvatureRoughness` is set.
- When `aoDarken > 0` and AO is baked, `-color-texture auto` automatically bakes a base-colour texture with linear crevice darkening applied before sRGB encoding.
- `-json` reports `aoMap` (`size`, `coverage`, `radius`, `strength`, `meanAO`, `minAO`, `packedInORM`) and `ormMap` (`size`, `coverage`, `meanRoughness`, `meanMetallic`, `meanCurvature`, `hasAO`). All explicit map sizes across `-color-texture`, `-normal-map`, `-ao-map` and `-orm-map` must agree, and a `.glb` or USD output keeps both maps, while a sculpt with AO/ORM settings written to `.fbx`, which has no slot for them, `.obj` or `.stl` bakes neither and reports `export-attribute-dropped`.

### Shape keys

Bake a standalone facial clip with `kiln clip face head.glb -expressions face.animation.yaml -name smile -o talking.glb`. No skeleton is needed. To combine it with motion, pass the same `-expressions` file to a clip operation such as `kiln clip idle hero.glb -expressions face.animation.yaml -o idle.glb`.

<!-- kiln: face.animation.yaml -->
```yaml
type: animation
version: 1
length: 1
tracks:
  - property: morph.blink
    keys: [{time: 0, value: 0}, {time: 0.36, value: 0}, {time: 0.43, value: 1}, {time: 0.54, value: 0}]
  - property: morph.jawOpen
    keys: [{time: 0, value: 0}, {time: 0.25, value: 0.7}, {time: 0.6, value: 0}]
```

Use numeric morph tracks only. An optional `target` selects a glTF node by name. Otherwise a track applies to every mesh node with that shape. Kiln samples the file in seconds at the output frame rate, looping it when `loop: true` or holding the last key. A body clip keeps its own duration and unkeyed shapes. Mirror swaps recognized left and right shape names, loop eases back to the first weights, and join blends toward the next clip’s weights or the model defaults. Spring baking preserves the shape tracks.

A performance captured with Apple ARKit, as Unreal's Live Link Face app records it to CSV, becomes a clip with `kiln clip face hero.glb -livelink take.csv -o hero.glb`. Each blend shape column keys the morph target of the same name (`JawOpen` also finds ARKit's `jawOpen`); `-shape-map EyeBlinkLeft=Blink_L` names the target where the mesh uses its own names, and the columns that match nothing are listed in the output. The head and eye yaw, pitch and roll turn the `Head`, `LeftEye` and `RightEye` joints, those `kiln rig -face-bones` adds, about the model's up, side and forward axes, the eyes within the head. The take is resampled at `-fps`; `-trim start,end` keeps part of it and `-smooth` evens out sensor jitter. `-livelink-fps` (default 60) is the rate the timecodes' frame field counts.

A blink, a smile or an open jaw that an animation dials in by weight is a shape: a named change to the sculpt's frames and primitives, which `kiln sculpt` writes into the `.glb` as a morph target of the same name, at weight 0. Here the lids grow down over the eyes and the jaw frame turns open:

<!-- kiln: face.sculpt.yaml -->
```yaml
version: 1
name: face
resolution: 64
smoothness: 0.02
color: '#d9b89c'
mirror: x
frames:
  - {name: jaw, pos: [0, 0.03, 0.02]}
primitives:
  - {name: head, shape: ellipsoid, pos: [0, 0.1, 0], radii: [0.1, 0.12, 0.11]}
  - {name: eye, shape: sphere, pos: [0.04, 0.13, 0.09], radius: 0.022, color: '#f4f4f0', k: 0.004}
  - {name: lid, shape: ellipsoid, pos: [0.04, 0.145, 0.088], rot: [-0.5, 0, 0], radii: [0.028, 0.012, 0.026], k: 0.004}
  - {name: chin, shape: ellipsoid, frame: jaw, pos: [0, -0.01, 0.06], radii: [0.06, 0.03, 0.045]}
shapes:
  - name: blink
    primitives:
      lid: {radii: [0.028, 0.03, 0.026], move: [0, -0.01, 0.003]}
  - name: jawOpen
    frames:
      jaw: {rot: [0.25, 0, 0]}
```

| Key | Meaning |
| --- | --- |
| `name` | The morph target's name, made of letters, digits, `_`, `.` and `-` and unique among the shapes; required. |
| `frames` | Frame names mapped to the `pos` and `rot` (or `x`, `up` and `lookAt`) that replace the frame's own, applied over any `-pose` as a pose's entries are over the frame. |
| `primitives` | Primitive `name`s mapped to the change: `move` is added to the primitive's `pos`, a capsule's `a` and `b`, or a tube's points, `from` and `to` or strand `guides`, in the coordinates the primitive is written in; any of `pos`, `rot`, `radius`, `radiusB`, `tubeRadius`, `radii`, `size`, `round`, `a`, `b` and `k` that shape the primitive's surface replace its own (a tube takes `move`, `rot` and `k`, a panel `move`, `pos`, `rot` and `k`). |

The mesh is built once, from the sculpt as written; the shapes never change its vertices, only add targets to them. For each shape kiln compiles the sculpt with the shape applied, so snaps, mirrors and frames follow the change, and carries every final vertex onto that surface: first with the primitives the shape moves or turns, blended by how much each shapes the surface at the vertex over a band at least as wide as the farthest the primitive travels, then onto the shape's surface by Newton steps along its gradient. The offset is the change between the vertex's places on the two surfaces, so smoothing, decimation and the split by material carry over, the normal turns with the surface, and a vertex the shape does not reach keeps an offset of exactly 0. glTF applies morph targets before skinning, so a shape and a bone pose combine.

- A shape moves and reshapes what is there. One that adds or removes a piece, or opens or closes a hole, cannot be followed by the same vertices, and one that pushes a part through another folds the surface; `sculpt-shape-unmatched` and `sculpt-shape-self-intersect` report them, and `sculpt-shape-no-effect` a shape that moves nothing, such as one changing a buried primitive or moving a snapped one, which snaps back.
- A mirrored primitive changes on both sides; a wink needs `mirror: false` and a primitive for each eye.
- `-json` lists under `shapes` each shape's `vertices` moved and `maxMove`, and `-preview-shape <name>` draws the preview with that shape at full weight, framed as at rest.
- A `.glb`, `.fbx`, `.dae` or USD output of `kiln sculpt` carries the morph targets, as does a `kiln assemble` `.glb`, `.fbx`, `.dae` or USD output with the sculpt as a part; other outputs leave the shapes out with `sculpt-shape-dropped`.
- `kiln mesh` keeps a model's morph targets: `-decimate`, `-target-tris`, `-subdivide`, `-unwrap-uv` and every `-lods` level give each new vertex the offsets of the closest point of the surface they were measured on, and `-normalize-size`, `-center` and `-ground` scale them with the mesh. `-repair`, `-mirror`, `-smooth`, `-taper`, `-twist` and `-bend` would move vertices away from that surface, so they are refused on a part with targets (`mesh-modifier-unsupported`).
- A shape without a name or named twice, one that changes nothing, names a frame or primitive the sculpt lacks, changes a paint primitive or a key the primitive's shape does not read, and a change the sculpt cannot compile (named as the shape's) are each an error on the line at fault.

#### Preset face shapes

`kiln mesh -add-shapes visemes,arkit` adds the standard lip-sync and face-capture sets to a head, sculpted or imported, so a runtime that drives those names finds them: `visemes` the 15 Oculus visemes (`viseme_sil`, `viseme_PP` ... `viseme_U`) and `arkit` ARKit's 52 blend shapes (`eyeBlinkLeft` ... `tongueOut`), Left being the face's own left. `kiln morph -pack facial` writes eight of the ARKit shapes, or pairs of them, as `blink_l`, `blink_r`, `jaw_open`, `smile`, `frown`, `brow_up`, `brow_down` and `mouth_o` on the face found the same way, scaled by `-strength`, for a model that needs only those.

```sh
kiln mesh head.glb -add-shapes visemes,arkit -o out/head-face.glb -json
```

The model must stand Y up and face +Z or -Z. kiln slices it to find the head (above the neck, when there is one, past a lock or pompom shorter than a sixteenth of the model standing off the crown), takes the side whose profile has a nose as the front, the chin where that profile falls back toward the neck and the lips at the deepest notch of the profile below the nose that dips under it on both sides, so the hollow under an overhanging nose is not taken for them, and places eyes and brows by a head's usual proportions. `-json` reports them under `face`, with `measured` listing the landmarks read off the surface rather than placed by proportion. Where the eyes are painted on the face, in its texture or vertex colours, and the profile puts its eyes elsewhere, as bangs and a full bob mislead it, the painted eyes and mouth place the face instead (`measured` lists `eyes`), and `face.painted` reports them with a `shape-painted-face` warning: these sets move only the surface under painted features, so add `vrm` to close and open them. On a skinned character with a head bone, by NSGo Game's humanoid roles or a usual name, the skeleton's toes or left and right bones tell which side is the front, and a face that would lie off the vertices the bone carries, as on a body with no neck, is looked for on those vertices alone, which are then all the shapes move; `face.headBone` names the bone. When the face is still likely misplaced, `face.doubt` and a `shape-off-head` warning say why, and a `shape-deltas` warning names the shapes that move nothing. Each ARKit shape moves soft regions around those landmarks by a fixed share of the face's height, a Left shape the face's own left alone and the mirror image of its Right partner, `jawOpen` turns everything below the lips about a hinge below the ears, and each viseme is a mix of ARKit shapes; `viseme_sil`, the rest pose, moves nothing.

- The shapes are approximations to start a face rig from, not a finished one: check them at full weight against the landmarks before shipping, and expect an artist pass on a hero face. A blink presses the region above the lid line down instead of sliding a lid over the eye, the eye-look shapes shift the eye's surface (a separate eyeball mesh is moved, not turned), and `tongueOut` only pushes the lower lip, since a head rarely has a tongue to move. A head without a mouth opening stretches over `jawOpen` rather than parting its lips.
- Landmarks that miss, on a stylized head without a nose or a model lying down, misplace every shape; turn the model upright first, and read `face` to see where kiln put them.
- The `.glb` stores, per target, only the vertices it moves; `kiln shape compress` shrinks it further (see below), and decimating first or adding only the set you use shrinks it most.

A face rigged with bones rather than shapes bakes into the same names with `kiln shape from-poses`, one shape per pose, each exactly what `kiln shape from-pose` bakes for it. The poses come from a pose library directory (`kiln pose save` files, each named after its file) or an embedded clip whose markers name them; names match the set as `kiln shape check` matches them, and a `-map` file of `set name: pose name` entries covers the rest. Members with no pose are reported, and fail the command with `-strict`. `-drop-bones` then takes the posed face joints out of the skin, folding their weights into their parent, when the shapes stand in for them fully, so face capture and lip sync drive the face by morphs alone; a joint that also holds a vertex no pose moves stays.

```sh
kiln shape from-poses rig.glb -poses poses/ -set arkit -map face-map.yaml -drop-bones -o out/rig-arkit.glb
```

`kiln shape compress` readies a `.glb`'s morph targets, from any tool, for shipping. Each target keeps only the vertices whose delta is longer than `-tolerance` (metres, default 0.1 mm) or, for normals and tangents, `-normal-tolerance`, as a glTF sparse accessor, or densely where that is smaller; `-quantize int16` or `int8` stores them as `KHR_mesh_quantization` integers where the rounding stays within those tolerances. Those integers decode to at most 1 m with no per-target scale, so larger deltas stay float. A target that moves nothing stays, empty, so weights and clips keep their order, and the rest of the file is left as it was. `-json` reports per target the vertices moved, the bytes before and after and the largest error. `kiln export -quantize` stores deltas as integers too, for every vertex.

```sh
kiln shape compress head.glb -quantize int16 -o out/head-small.glb -json
```

A scene sets a weight with `morphWeights` on the object, and a cutscene keys it as `morph.<name>`:

<!-- kiln: face.scene.yaml -->
```yaml
version: 4
name: Face
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.13
        posZ: 0.42
        camera:
          fov: 30
          current: true
      - id: key
        "y": 2
        posZ: 2
        rotX: -0.7
        light:
          kind: directional
      - id: face
        model: face.glb
        morphWeights: {jawOpen: 0.3}
```

<!-- kiln: blink.animation.yaml -->
```yaml
type: animation
version: 1
length: 0.4
tracks:
  - property: morph.blink
    keys: [{time: 0, value: 0}, {time: 0.15, value: 1}, {time: 0.4, value: 0}]
```

<!-- kiln: blink.cutscene.yaml scene=face.scene.yaml -->
```yaml
version: 2
kind: timeline
scene: face.scene.yaml
length: 400ms
tracks:
  - id: blink
    kind: animation
    target: face
    clips:
      - {start: 0s, duration: 400ms, animation: blink.animation.yaml}
```

`-add-shapes vrm` adds VRM's 17 expressions to a character whose face is painted rather than modelled, on its texture as image-to-3D models paint anime faces or in its vertex colours as a sculpt's `op: paint` does: kiln renders the head from the front, finds the skin, the eyes and the mouth on it, and reports them under `face.painted`. The expressions move a `FaceDecals` mesh riding `Head`, never the face: patches of the painted irises and brows, which the look shapes, `surprised` and the brows of `angry`, `sad` and `happy` slide over the face; eyelids shaded from the skin above the eye to the skin below it that close over the painted eye and its lashes, not over hair painted beside it or the ear, with a tapered lash stroke, straight for `blink` and arched for `happy`; and a cover over the painted mouth with a small smile stroke at rest, which the mouth shapes open into a drawn mouth. The decal is laid on the face's surface, risen over modelled lashes, and drawn from a texture sized to the face (`face.painted.decalTexture`) that blends over it and shades as the face does, with the roughness and metalness under each texel and the face's own toon look, in the `.glb` and the `.vrm`. Given with `vrm`, the `arkit` and `visemes` sets move the decal too, along with the face under it, so `eyeBlinkLeft`, the eye looks, the brows, `jawOpen` and the mouth shapes and visemes close the same lids and open the same mouth for an app driven by face tracking or lip sync. The model must be rigged, since the head is found from its `Head` and `Neck` joints, and a head with no skin-coloured front is refused.

`-face-parts <front.png>` replaces such a face instead of covering it, from the concept's front view: kiln reads the eyes, lashes, brows, mouth and blush off the image as shapes, lays the image over the model's head, and builds a `FaceParts` mesh in its place, a head template measured from the model's face, tucked under its hair, with eyelids closing over eyeballs, a lip seam and a nose, and the eye whites, irises, lash strips, brows and mouth drawn again on a sharp atlas as meshes over it. It adds `Jaw`, `RightEye` and `LeftEye` joints under `Head`, whose eyes the VRM's `lookAt` turns, removes the model's face triangles under the template and the hair's around the eyes that carry painted face, and the `-add-shapes` sets move the parts alone: lids that close over the eyes, which sink as they shut, a mouth that opens into its cavity, and brows; `vrm` also adds `neutral`. It needs `-add-shapes`, a rigged model and its front view; `-face-blush=false` leaves the cheeks unpainted. The report's `faceParts` gives the scale the image was laid at, the eyes' and mouth's places and what was removed.

`-hair-parts <back.png>` goes on to replace the model's hair, from the front view and this back view: kiln reads the hair off both views, sweeps a shell over the head template as wide as the views' hair, and hangs an anime clump down it to each tip along the hair's lower edge outside the fringe, forked into strands that wave and curl to points toward their ends, over a darker cap that stops inside the template's painted hair over the forehead, so no hard edge crosses it, with locks reaching round under the chin where the views show them. The fringe is swept instead: parted on the side where the front view shows more forehead, its strands fan from the parting diagonally across the forehead into points of varying length at the far brow and temple, two sweep over the crown down the parting's side, leaving the forehead there bare, a couple of thin ones fall between the eyes, and a lock hangs down the far temple over the ear; a curled strand stands up from the crown as an ahoge. The clumps carry a cel hair texture, flat with a darker under-face, lit by the toon shader's strand highlight that moves with the view, the front view's hairpin is kept as a gem and pearls on the head, and the model's own hair, now under the clumps, is removed, along with what the model leaves pressed to the neck when it stands on a template body. A model of several materials, such as a rigged character whose hood or collar is a material of its own, loses from its other parts only the triangles there coloured like its hair, so its clothes keep their shape; a generated model's one material, or the four parts `-toon` splits it into, loses everything the clumps now cover. Each clump, or a few neighbours past the joint budget, gets a three-joint chain `Hair<n>_0` to `_2` under `Head`, and the VRMC_springBone setup gives them colliders measured inside the head template and the body, so they never touch them at rest; the side locks and fringe are stiffer. It needs `-face-parts`, views whose hair the front view's registration places over the head template, which views that do not match the model miss with a `hair-views-mismatch` error, and a rig without hair chains; `-hair-kinds` builds only some kinds. `-hair-from mesh` rebuilds the model's own hair instead of reading it off the views: it drops the skin and hairpin colours spilt onto it, its islands and what hangs below the views' hair, smooths it into the hair's body, sweeps a clump from each lock's end up its shortest path to the crown, removes only the model's hair and what stands outside the scalp above the chin, and reports `meshFrontIoU` and `meshBackIoU`, how much the result and the model's hair overlap. The report's `hairParts` gives the tips, the clumps hung from them and all the clumps by kind, the chains and joints, and how much the hair seen from in front and behind overlaps each view's hair, drawn beside the output as `-hair-front.png` and `-hair-back.png`.

#### Lip sync from a voice-over

`kiln lip -audio` keys those viseme shapes from a recorded line, so the mouth opens and closes with the voice and rests in silence. `-text` supplies the line's words: their visemes keep the text's order and the recording only times them, a forced alignment, which is the reliable mode. Without it kiln recognizes the visemes from the audio alone, picking the likeliest sequence over every 10 ms of it.

```sh
kiln lip face.glb -audio line.wav -text "Welcome to the tavern." -set visemes -export-cues out/line-cues.json -o out/face-line.glb
```

- The analysis is a set of rules, not a trained speech recognizer: fricatives by their hiss, plosives by a closure (silence or the low hum of a voiced stop) and the burst that releases it, vowels by their first two formants and r by a lowered third, found by linear prediction. On a synthesized reference line with known phone timing, spoken by low and high voices at 16 to 48 kHz, `-text` puts every viseme boundary within 60 ms of the truth and half of them within 25 ms; without it speech starts and stops within 30 ms and a pause between words stays silent, but only about 60 to 70% of the line shows the right shape, as m reads as n and r is often missed. Hand-correct a hero line by editing the exported cues and baking them with `-cues out/line-cues.json`.
- `-smooth` is the shortest a viseme holds and how long each change blends, centred on the boundary; raise it for a calmer mouth.
- `-set` picks which shapes to drive when a face carries both the Oculus visemes and ARKit's set.
- A rig with a jaw joint, such as the `Jaw` that [`kiln rig -face-bones jaw`](#rigging-a-mesh) fits or any jaw [`kiln retargetmap`](cli-reference.md#kiln-retargetmap) maps, talks without mouth shapes: `-jaw auto` (the default) turns it in the same clip, from the same co-articulated viseme weights as the shapes, so the two peak together. An open vowel (`aa`) opens it to `-jaw-max` degrees (18), `oh` to 0.7 of that, `ou` and `ee` to 0.45, `ih` and most consonants to 0.15 to 0.4, and silence, m/b/p and f/v shut it. Beside viseme shapes, which already open the lips, the default opening is halved to 9 degrees. It turns about the joint's local axis that lowers the chin, which `-jaw-axis` can name; a clip of the same name that already turns the jaw is refused unless `-jaw on` replaces it, and `-jaw off` leaves the jaw alone.

#### Localized dialogue and subtitles

`-lang` reads `-text` (and `-subtitles`) in Japanese (`ja`), Korean (`ko`) or Mandarin pinyin (`zh`) instead of by English spelling rules, so localized voice-over gets its own mouth shapes. Japanese takes kana or Hepburn romaji, Korean takes Hangul, split into its jamo, and Mandarin takes pinyin with tone numbers, tone marks or neither, its syllables split where they run together. Kanji, hanja and Hanzi have no reading in the rules: a reading in braces after them replaces them, as in `漢字{かんじ}` or `你好{ni3 hao3}`. Without one, Japanese and Korean skip the characters and report `lip-unread-text`, while pinyin lines refuse them, since nothing else in the line is speakable.

```sh
kiln lip face.glb -lang ja -subtitles line-ja.vtt -set visemes -o out/face-line-ja.glb
kiln lip face.glb -lang zh -text "你好{ni3 hao3}, huan1ying2!" -srt out/line-zh.srt -o out/face-line-zh.glb
```

- Japanese, Korean and Mandarin are timed by the syllable, a mora, a Hangul block or a pinyin syllable each, so `ni3 hao3` and `ni3hao3` speak alike. `-wpm` still sets the pace: at 3, 2.4 and 2 syllables a word, the default 150 is 7.5 morae, 6 and 5 syllables a second.
- `-subtitles` takes a `.srt` or `.vtt` file in place of `-text`: each line is spoken from its cue's start, compressed to close the mouth on the end of a shorter cue and stretched by at most 1.2 times for a longer one, the mouth resting for the rest of the cue and between cues. `-subtitle-fill` stretches every line over its whole cue, for spotting lists that give the slot a dub fills. Cues must not overlap, and a cue with nothing speakable, such as `♪`, is skipped.
- `-srt` and `-vtt` write the dialogue back as subtitles from whatever timed it, `-text`, `-audio` with `-text`, or `-subtitles`: a cue per phrase, from its first viseme to the next pause of at least 0.3 seconds, so sentences split and commas do not. Visemes with no words, from `-cues` without them or `-audio` alone, have nothing to write.

#### Animation from music

`kiln audiobake` keys a speaker cone, a music-reactive prop or a pulsing glow from a track. It analyses the `.wav` once and keys one `-signal`: `envelope`, the RMS loudness; `onset`, a pulse of 1 on the frame of each beat onset that falls to 10% over `-release`; or `low`, `mid` and `high`, the amplitude below `-low-hz` (250), up to `-high-hz` (4000) and above it. Each signal is 1 at its loudest in the track; `-gain` scales it before it is clamped to 0..1 and mapped onto `-min..-max`.

```sh
kiln audiobake speaker.glb -sound track.wav -signal low -target Cone/translation.z -min 0 -max 0.02 -o out/speaker.glb
kiln audiobake rune.glb -sound track.wav -signal onset -target material:Rune.emissiveStrength -min 1 -max 8 -beats-out out/beats.json -o out/rune.glb
```

- Targets are node transforms and morph weights, plus single-value material, light and camera properties written as `KHR_animation_pointer` channels as [`kiln matanim`](cli-reference.md#kiln-matanim) writes them. Keying node targets into a clip the model already has drops that clip's pointer channels, and the report warns of each.
- Onsets are peaks of the rectified spectral flux above its mean over 0.1 s either side by `-onset-threshold` of the track's strongest, at least `-min-gap` apart; they land within about 12 ms of a hit. `-beats-out` writes them with their frame at `-fps` and the tempo from their median spacing; with no model, `kiln audiobake -sound track.wav -beats-out beats.json` only analyses. [Rhythm game beat maps](#rhythm-game-beat-maps) fit a beat grid to them.
- `-signal band` reproduces Blender's Sound to Samples, the amplitude between `-low-hz` and `-high-hz` with 1 at full scale, and drives a bank of equalizer bars: `-bands 8 -target 'Bar*/scale.y'` gives each node a band of its own. `-square`, `-accumulate`, `-normalize` and one range per target in `-map` go with it.

#### Body sliders

`kiln mesh -add-shapes body` adds character-creator sliders to a skinned humanoid, a `.glb` or `.gltf` whose bones [`kiln retargetmap`](cli-reference.md#kiln-retargetmap) maps: `body_weight`, `body_muscle`, `body_chest`, `body_hips`, `body_waist` and `body_belly` change girth, `body_height_torso`, `body_shoulders`, `body_arm_length` and `body_leg_length` change bone lengths. Each target is the slider's far end at weight 1 and its near end at -1. A vertex moves by its skin weights on the bones a slider names (`bodyShapes.sliders[].region` in `-json`), so hands, feet, the head and every other bone's skin stay put; girth scales each bone's cross-section about its line, and a mirrored vertex moves as its mirror image does, even where the weights are slightly lopsided.

```sh
kiln mesh body.glb -add-shapes body -body-offsets out/body-offsets.json -o out/body-sliders.glb
kiln shape propagate out/body-sliders.glb -to shirt.glb,pants.glb -o-dir out/outfits -json
```

- The four length sliders need bone offsets: an engine adds each joint's `translation` (in its parent's space) to its rest local translation, scaled by the slider's weight, while the morph target plays at that weight, and leaves the inverse bind matrices alone. The morph target alone carries only the stretch inside each bone, so without the offsets the hands, head or upper body do not move with it. `body_leg_length` lifts the hips by what the legs gain, keeping the feet on the floor.
- `kiln shape propagate` carries the body's morph targets matching `-names` (default `body_*`) onto each `-to` outfit, binding every outfit vertex to the body as `kiln surfacedeform` does and following the length sliders' bone offsets, which it works out from the body's skeleton. It writes each outfit under its own name in `-o-dir` and reports, per slider at weight 1, how deep outfit vertices that clear the body at rest sink into it (`penetration`), beside how deep the outfit already sits at rest (`rest`).
- Outfits bind to the body's surface, so a garment far from the body, such as a cape, follows the nearest skin rather than the bones; give it `-bind-max-dist` to leave it to its skin weights.

#### Shapes from a deformed copy

A model that is not a sculpt, such as an imported mesh, a CAD part or a whole `kiln assemble` output, takes a shape from a copy of itself deformed elsewhere: by `kiln mesh -bend`, `-twist` or `-taper`, or posed in another tool and written with the same vertices. `kiln mesh -add-shape name=file`, repeatable, adds a morph target that moves each vertex to where the copy holds it at rest, before the other modifiers, so decimation and `-lods` carry it:

```sh
kiln mesh visor.glb -bend x:30 -o out/visor-open.glb
kiln mesh visor.glb -add-shape open=out/visor-open.glb -lods 1,0.5 -o out/visor
```

- The copy must hold the model's visible meshes, parts and vertices in the same order; offsets are taken at rest in world space and brought into each part's own space, its skin's bind space when skinned, so the target works under any pose. A drawable the copy leaves in place gets no target.
- `-json` lists under `shapes` each target's `vertices` moved and `maxMove`. A copy with other vertices, one that moves nothing or a name the model already has is a usage error, as is an output other than `.glb`.
- Deform the model before any shapes are added: a deformer is refused on a part with targets.

#### Corrective drivers in engines

`kiln driver` bakes a driver, such as the elbow angle that dials in a corrective from `kiln shape corrective`, into one clip. `-store` also stores the driver in the target node's `extras.kiln_drivers`, so an engine drives the shape on poses no clip holds: IK, ragdolls, blends and procedural motion. `-bake=false` only stores it and needs no clip, and `-store-json` writes the same document beside the model. Run with neither `-drivers` (`kiln spec drivers` lists its keys) nor `-driver`, `kiln driver` bakes the drivers the model stores; a stored driver is replaced by a new one that writes the same property, and Kiln's other commands keep node extras.

```sh
kiln shape corrective arm.glb -sculpt elbow-fix.glb -clip bend -t 1 -name elbow_fix -o arm-fix.glb
kiln driver arm-fix.glb -bake=false -store-json drivers.json -o arm-rig.glb \
  -driver 'Body/morph:elbow_fix = clamp((bend - radians(20)) / radians(70), 0, 1); bend = rotation_diff:UpperArm,Forearm'
```

```json
{"version": 1, "drivers": [{
  "order": 0, "node": {"index": 3, "name": "Body"}, "channel": "morph:elbow_fix", "path": "weights", "index": 0,
  "type": "scripted", "expression": "clamp((bend - radians(20)) / radians(70), 0, 1)",
  "program": ["$bend", 20, "radians/1", "-", 70, "radians/1", "/", 0, 1, "clamp/3"],
  "variables": [{"name": "bend", "type": "rotation_diff", "nodes": [{"index": 1, "name": "UpperArm"}, {"index": 2, "name": "Forearm"}], "rest": 0}],
  "rest": 0}]}
```

A node ref's `index` holds while the node at that index still has its `name`; otherwise find the node by name. `rest` is the value at the rest pose, a check for an implementation. Every frame, after the animation has posed the local translations, rotations, scales and morph weights and before skinning, evaluate all drivers of the scene in ascending `order`, each writing its target before the next one reads:

- `single_prop` reads the node's local `translation` or `scale` component `index` (0..2 for x..z), its morph weight `index` (`path` `weights`), or for `rotation` Euler angle `index` of its local rotation in order `xyz`.
- `transform` reads the same in `space` `local` or `world`, the world transform being the parent chain's TRS product split into translation, rotation and per-axis scale (columns normalised, all three scales negated when the determinant is negative). Rotation is read by `rotationMode`: an Euler order; `quaternion`, component `index` of (x, y, z, w), the local rotation as stored and the world one with w ≥ 0; or `swing_twist_<a>`: with q negated when w < 0, the twist about axis a is `2·atan2(q_a, w)`, and another axis b reads `2·asin(clamp(s_b, −1, 1))` of the swing s = q·t⁻¹, t being (q_a, w) normalised as a rotation about a.
- `rotation_diff` is the angle between the two nodes' world rotations, `2·atan2(|d.xyz|, |d.w|)` for d = q₁⁻¹·q₂, in [0, π].
- `distance` is the length between the two nodes' translations, local or world by `space`.
- Euler angles of order "ijk" compose as q = q_k(e_k)·q_j(e_j)·q_i(e_i), so i applies first. From the rotation matrix m (row, column), with s = 1 when j follows i in x, y, z, x and −1 otherwise: e_j = atan2(−s·m[k][i], hypot(m[i][i], m[j][i])), and while that hypot exceeds 1e−9, e_i = atan2(s·m[k][j], m[k][k]) and e_k = atan2(s·m[j][i], m[i][i]), else e_i = atan2(−s·m[j][k], m[j][j]) and e_k = 0.

`average`, `sum`, `min` and `max` combine the variables. A `scripted` driver runs `program` on a stack: a number pushes itself, `$name` pushes the variable, `+ - * / ^` and `%` (C `fmod`) pop b, then a, and push a op b, `neg` negates the top, and `f/n` pops n arguments, the first popped being the last, and pushes f. The functions are `sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2`, `sqrt`, `abs`, `floor`, `ceil`, `round` (half away from zero), `pow`, `hypot`, `min`, `max`, `clamp(x, lo, hi)`, `radians` and `deg`, both degrees to radians, and `degrees` and `rad`, both radians to degrees. `expression` is the same formula in Kiln's syntax, where unary minus binds tighter than `^`. Kiln stops at a division or modulo by zero, a square root of a negative, an `asin` or `acos` outside [−1, 1] or a non-finite value; keep the previous value there.

The value is written unclamped: to morph weight `index` for `weights`, to component `index` for `translation` and `scale`, and for `rotation` to Euler angle `index` in `rotationMode` of the node's local rotation, decomposed as above and composed back, of the two decompositions (e and its mirror e_i + π, π − e_j, e_k + π) taking the one whose angles, shifted by whole turns, lie nearest the previous frame's, and e itself on the first frame.

#### RBF pose drivers

A shoulder's correctives depend on where the arm points, not on one angle, so an expression over one rotation channel cannot hold them. An RBF pose driver lists target poses of its source joints and what its outputs add at each, morph weights or a helper bone's channels, and interpolates between them with a Gaussian kernel: at a target it gives exactly that target's values, between targets it blends them, and far from all of them it adds nothing. `-rbf` reads the drivers from a file kept beside the model (`kiln spec rbf` lists its keys):

<!-- kiln: arm.rbf.yaml -->
```yaml
rbf:
  - name: shoulder_l
    sources: [upper_arm_l]
    distance: swing        # quaternion (default), swing or twist
    radius: 50             # degrees; 0 is the mean distance between the poses
    outputs: [Body/morph:shoulder_up, Body/morph:shoulder_fwd, shoulder_helper_l/loc_y]
    poses:
      - {name: up, rotations: {upper_arm_l: [0, 0, 90]}, values: [1, 0, 0.02]}
      - {name: forward, clip: reach, time: 1, values: [0, 1, 0]}
```

```sh
kiln driver hero.glb -rbf arm.rbf.yaml -clip walk -store -rbf-json shoulder.json -unreal hero.rbf.py -o hero-rig.glb
```

- A pose takes its sources' rotations relative to rest from `clip` at `time`, then from `rotations`, XYZ Euler degrees, or `quaternions`; sources it does not set stay at rest. Kiln adds a pose named `rest` with zero values unless one sits at rest already.
- Outputs use `kiln driver`'s channels, `rot_*` as XYZ Euler radians, and add to the animated value, so a helper's values are offsets from its pose. RBF drivers run each frame before the expression drivers, which can read what they wrote.
- `twistAxis` (default `auto`, the local axis nearest the direction to the source's first child) is the bone axis `swing` and `twist` measure about. `normalize` scales the pose weights down to sum to 1 wherever they sum above 1. `regularization` (default 1e−10) is added to the kernel matrix's diagonal, keeping close poses solvable; `-json` reports each driver's `targetError` at its targets, which a larger regularization or a wide radius over close poses raises.
- `-store` stores the drivers in their first source joint's `extras.kiln_rbf`, replacing a stored one of the same name, and a run with no driver flags bakes them. `-rbf-json` writes the same document.

For each solver the document holds `sources` (node and `twistAxis`), `distance`, `kernel` (`gaussian`), `radius` in degrees, `normalize`, `outputs` (node, `channel`, `path` and `index` as in `kiln_drivers`), `poses` (each source's `rotations` relative to rest as x, y, z, w, the same as XYZ `euler` degrees, and `values`) and `coefficients`. Each frame an engine measures d_i, the root sum square over the sources of the angle between the source's rotation relative to rest, q = rest⁻¹·local, and pose i's: for `quaternion` `2·atan2(|e.xyz|, |e.w|)` with e = a⁻¹·b, for `swing` the angle between the twist axis rotated by each, for `twist` the difference of their twists (as in `swing_twist_<a>` above) wrapped to [−π, π]. With k_i = exp(−(d_i / radius)²), pose j weighs w_j = Σ_i coefficients[j][i]·k_i, divided by Σ w where `normalize` is set and that sum is above 1, and each output adds Σ_j w_j·values_j[output] to its value.

`unreal` holds the same solver in the terms of Unreal's Pose Driver node: source bones, `Rotation` drive source, `Interpolative` Gaussian solver, distance method, twist axis, radius and normalize method. `-unreal` also adds a clip `rbf_<name>_poses` to the output, stepping through the poses one frame apart at 30 frames per second, and writes an Unreal Editor Python script that makes a PoseAsset of that clip once the model is imported with its animations; Python cannot add AnimGraph nodes, so add the Pose Driver node by hand, choose the PoseAsset, click Copy All From Pose Asset and copy the settings the script logs. Unreal's kernel width may not match Kiln's, so compare the node against the baked clip and tune its radius.

### Rigging a sculpt

With `bones`, `kiln sculpt` writes a skinned `.glb`: a joint node per bone, named by the bone, under the mesh's root, and a glTF skin binding every vertex to at most four bones.

<!-- kiln: leg.sculpt.yaml -->
```yaml
version: 1
name: leg
resolution: 32
smoothness: 0.04
skinBlend: 0.08
color: '#c8a080'
bones:
  - name: hip
    head: [0, 1.0, 0]
    tail: [0, 0.55, 0]
  - name: knee
    parent: hip
    head: [0, 0.55, 0]
    tail: [0, 0.1, 0]
  - name: ankle
    parent: knee
    head: [0, 0.1, 0]
    tail: [0, 0.0, 0.15]
primitives:
  - shape: capsule
    a: [0, 1.0, 0]
    b: [0, 0.55, 0]
    radius: 0.09
    radiusB: 0.07
    bone: hip
  - shape: capsule
    a: [0, 0.55, 0]
    b: [0, 0.1, 0]
    radius: 0.07
    radiusB: 0.05
    bone: knee
  - shape: ellipsoid
    pos: [0, 0.05, 0.06]
    radii: [0.06, 0.05, 0.12]
    bone: ankle
```

A vertex's weights follow the same blend as its colour: each primitive's share of the surface goes to its bone, a `subtract` or `intersect` with a `bone` owning the surface it cuts (a mouth bound to a jaw) whether or not it sets `color` or `material`, and a cut without one leaving the weights of what it cuts, so the thigh follows `hip` alone and the knee blends `hip` into `knee` across the band. The band is `skinBlend` wide wherever that is wider than the primitives' `k`, so a hard joint still bends smoothly without changing the surface. The share of a primitive without a `bone` is spread over the bones nearest it, by distance to each bone's segment from `head` to `tail`, mostly to bones within four `skinBlend` of the vertex and smoothly to the rest by inverse-square distance, and a sculpt whose primitives bind no bone is weighted that way throughout. Each vertex keeps its four strongest bones. Weights and joints are evaluated after the modifiers, so `-center`, `-ground` and `-normalize-size` move the joints with the vertices, and `-json` reports `bones`, each with the vertices it influences, and `maxInfluences`; the skin checks of `kiln inspect -skins` run on the result, and an `.obj` or `.stl` keeps only the rest pose.

A joint's rest axes are the sculpt's, so `rotX` on a bone lying along X twists the arm about its length. With `orient: bone` the joint's +Y runs along the bone and its +Z faces the front (+Z, or +Y for a bone along Z), so a positive `rotX` swings any limb forward and `rotZ` swings it sideways, whichever way it points; the mesh, the weights and the rest pose stay the same, and `kiln retarget` takes either.

A scene loads the file with `model:`, and a cutscene poses the bones by their node paths, `<object>/<bone>`, as it poses any glTF model's joints:

<!-- kiln: runner.scene.yaml -->
```yaml
version: 4
name: Runner
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.6
        posZ: 3
        camera:
          fov: 45
          current: true
      - id: key
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: hero
        model: leg.glb
      - id: ball
        "y": 0.35
        posZ: 0.45
```

<!-- kiln: kick.cutscene.yaml scene=runner.scene.yaml -->
```yaml
version: 2
kind: timeline
scene: runner.scene.yaml
length: 1s
tracks:
  - id: kick
    kind: ik
    upper: hero/hip
    lower: hero/knee
    end: hero/ankle
    clips:
      - {start: 0s, duration: 1s, easeIn: 500ms, target: ball, pole: [0, 0.6, -1]}
```

The ankle reaches the ball, as `kiln inspect runner.scene.yaml -anim kick.cutscene.yaml -track hero/ankle` shows. `kiln init -template skinned` writes a boned figure with its scene and a walk cutscene that swings one leg and solves the other by `ik`; build `rig.glb` with `kiln sculpt rig.sculpt.yaml -o rig.glb` before checking or rendering it. NSGo Game draws a skinned part's vertex colours, so a boned sculpt whose primitives' colours differ keeps them in kiln and in the game while a cutscene bends it; `-color-texture` with a size bakes them into a texture instead, for crisp colour edges on a decimated mesh.

`kiln sculpt` decodes the file strictly: an unknown or misspelt key, a value of the wrong type, a version other than 1, a number that is not finite, a `color` that is not `'#rrggbb'`, a `roughness` or `metallic` outside 0 to 1, a material without a name, named `default` or declared twice, a `material` no entry of `materials` names, a tube with fewer than 2 or more than 256 points, two consecutive points (or a closed tube's last and first) within 1e-6 m of each other, a negative `radius` or `width`, every `radius` and `width` 0, an `up` of zero length or along the curve at its first point (the fix names a perpendicular), `closed` with fewer than 3 points, `pos`, `radius`, `radiusB`, `tubeRadius`, `radii`, `size`, `round`, `a` or `b` on a tube, `points`, `up` or `closed` on any other shape, tubes needing more than 65,536 straight pieces, a bone without a name, declared twice, named with `/` or `#` or like the mesh or its root node `main`, with its tail at its head or a `parent` not listed before it, more than 128 bones, a `bone` or `mirrorBone` no bone names (or any `bone` without `bones`), a `mirrorBone` on a primitive that is not mirrored, a `skinBlend` that is not positive, a `colorBlend` that is negative, a `resolution` outside 12 to 1024 or one whose surface would sample more than 8 million triangles, a negative `triangles`, a group without a name or declared twice, a group `op` other than `union`, `subtract` or `intersect`, a group `k` or `colorBlend` that is negative or not finite, a group `surface` other than `fused` or `separate`, `surface: separate` on a `subtract` or `intersect` group, a group `shells`, `resolution`, `smooth` or `blend` without `surface: separate`, a `shells` other than `group` or `member`, a group `resolution` outside 12 to 1024, a group `smooth` outside 0 to 50, a member of a `shells: member` group that is not a union, a first primitive outside separate groups that is not a union (or a group holding it whose `op` is not), a snap to the main solid before any primitive outside separate groups, more than 256 groups, a `group` no entry of `groups` names, a group whose first member is not a union, a group holding the first primitive whose `op` is not a union, a `k`, a `group` or `sharp` on a paint primitive, a paint primitive with neither `color` nor `material`, a `snap` key other than `gap`, `dir`, `mode`, `to` and `reach` or written twice (merge keys `<<` resolve as anywhere else in the file), a `snap` that is neither such a mapping nor `false` on a tube point, `snap: false` on a primitive, a snap `mode` other than `onto`, `outside` or `inside`, a zero-length `dir`, a `reach` that is not positive, a snap on the first primitive, a `to` no entry of `groups` names or naming a group with no member before the snapping primitive, a snap that finds no surface within its reach, two consecutive tube points snapped together, a `repeat` key other than `count`, `offset`, `rot`, `scale`, `pivot`, `color`, `ease`, `along`, `t`, `align`, `closed`, `alternate` and `jitter`, a repeat `count` outside 2 to 256 (or absent), a repeat `scale` that is not positive, an `ease` other than `linear`, `in`, `out` and `inOut`, repeat keys whose t is outside 0 to 1 or not increasing, an `along` that names no primitive, names one that is not a tube or a tube that repeats or snaps, or lists fewer than 2 or more than 256 points or two consecutive points together, `t`, `align` or `closed` without `along`, a `t` outside 0 to 1 or with both ends equal, an `align` other than `tangent` and `none`, `closed` with a named tube or fewer than 3 points, a `pivot` with `along`, an `alternate` key other than `every`, `first`, `offset`, `rot`, `scale` and `color`, an `every` outside 2 to the count, a `first` that is not a copy's index, more than 4,096 primitives once repeats are expanded, a frame without a name, named `default` or declared twice, a frame `parent` not listed before it, a frame `scale` that is not positive, a frame or pose entry whose `rot` and `x` or `lookAt` both set its orientation, with both `x` and `lookAt`, or with `up` but neither, a zero `x` or `up`, an `up` parallel to the frame's +X, a `lookAt` at the frame's own `pos`, more than 256 frames, a `frame` on a primitive, group or bone that no frame names, a pose naming a frame no frame names, a tube point's `frame` no frame names, `rot` or `repeat` on a tube whose points name frames, a `-pose` the file's `poses` do not name (the message lists them), the [character detail](#character-detail) keys out of their ranges, `strands` with a tube's `points`, `from`, `to`, `snap`, `rot` or `closed`, a panel with `radius`, `size`, `a` or `b`, `aspect` without `wrap` or a corner radius longer than half its edges, `strands`, `gather`, `gradient` or `bones` on anything but a tube, a fractional gather `count` on a closed tube, `gradient` or `bones` with the points' own `color` or `bone`, `bones` on a mirrored tube, and a first primitive that is not a union are each an error diagnostic on the line at fault, and nothing is written. After extracting the surface it applies `-smooth` (2 Taubin iterations unless given) and the optional `-decimate`, `-target-tris` (or the file's `triangles`), `-unwrap-uv`, `-center`, `-ground` and `-normalize-size`, and reports the mesh's topology, with `-json` also reporting the `resolution`, the `voxel` edge in metres, the `sampledTriangles` the surface had before decimation (every surface's together, with each separate shell's own grid and triangles under `shells`) and, with a sharp primitive, the `featureVertices` placed on its creases and corners across every surface; `-color-texture` with a size, or `auto` when `aoDarken` darkens the colours, also unwraps the UVs, packed for the texture.

The topology `kiln sculpt` reports, like `kiln inspect -topology`, counts the mesh's `shells`, its pieces connected through vertices welded by position, and lists them in `shellList`, largest first, each with its `triangles`, `bounds` and `centroid`: a mesh can be watertight and still be several pieces. On the final mesh `kiln sculpt` then finds the primitive owning each vertex, the one with the largest share of the shape weights (the weights bones follow), and reports them under `owners`, each primitive (each copy of a repeated one) with its `field`, `name`, `line`, `vertices` and `vertexShare`. Every piece of the main solid but the largest is a `sculpt-fragment` warning on the line of the primitive owning its centroid, giving its size and its gap to the largest piece, with a fix naming the resolution or thickness that keeps it joined, or how far to move the primitive; the two pieces a mirrored primitive leaves, mirror images of each other, are one warning that says so, and a piece of a mirrored primitive without its image names the side it is on; the shells of `surface: separate` groups are meant to stand apart and are not counted. A `sculpt-thin-feature` warning stays a warning only for a primitive that owns a fragment or no vertex, and becomes an info for one that came out whole, and a union primitive owning no vertex is a `sculpt-primitive-buried` info.

### Brush strokes on an existing mesh

`kiln sculpt` builds a shape from scratch. To fix part of a generated, scanned or imported mesh, such as a deeper eye socket, a raised ridge or a flattened base, `kiln meshsculpt` drags a brush along strokes on the mesh itself:

```sh
kiln meshsculpt head.glb -brush draw -stroke "0.03,1.62,0.08; 0.05,1.63,0.07" -radius 0.015 -strength 0.3 -symmetry x -front-faces -o out/head.glb
kiln meshsculpt rock.glb -brush flatten -stroke "0,0.02,0 0.3,0.02,0.1" -radius 0.2 -o out/rock.glb
kiln meshsculpt horn.glb -brush grab -stroke "0,1.8,0.1 0,2.1,0.2" -radius 0.08 -remesh 1.5 -o out/horn.glb
```

- A `-stroke` is a world-space polyline (`kiln inspect` prints the model's bounds) whose points may set their own radius and strength as `x,y,z,radius,strength`; repeat `-stroke` for more strokes. Stamps fall every `-spacing` of the radius, weighted from the centre out by the `-falloff` curve, and a stamp centre within its radius of the surface moves onto it. All strokes together may place at most 100,000 stamps, each `-symmetry` mirror copy counting as one.
- `draw` raises along the area normal, `clay` builds up to a plane above the area, `inflate` pushes along each vertex's own normal, `crease` cuts a groove and pinches it sharp, `flatten` pulls toward the area's plane, `smooth` relaxes toward the neighbours' mean, `pinch` pulls toward the stroke and `grab` drags what lies under the stroke's first point to its last; `-invert` reverses all but `smooth` and `grab`.
- `-strength` is how far a whole stroke moves the surface, as a fraction of the radius or of the way to the brush's target, however densely it is stamped; a one-point stroke stamps once at full strength.
- `-symmetry x` mirrors every stamp across the plane x = 0, and where a stamp and its mirror image overlap, as on a nose or spine on the plane, they blend into one stamp's effect instead of adding up; `-front-faces` leaves the far side of a thin part alone and `-connected` leaves separate pieces inside the radius alone.
- Vertices welded by position move together, so UV seams, hard edges and material boundaries never open; normals are recomputed only where the surface changed, keeping their hard edges and staying shared across smooth boundaries between parts, and tangents are regenerated. `-remesh 1.5` splits every edge a stroke stretches past 1.5 times the input's local edge length, so pulled-out areas keep their detail and the mesh stays manifold; `-max-tris` caps the growth.
- Node transforms are baked into the vertices and LODs are dropped, so rebuild them with `kiln mesh -lods`; a model with morph targets is refused, as is `-remesh` on a skinned part. The output is deterministic.

### Garments from sewing patterns

`kiln garment shirt.pattern.yaml -body body.glb -o out/shirt.glb` sews a garment the way a tailor does: a `*.pattern.yaml` (keys in `kiln spec pattern`, schema in `kiln schema pattern`) lists flat panels as 2D outlines in centimetres, straight, arced (`through`) or Bézier (`controls`) between points, and the seams that join runs of their edges. Each panel starts on an arrangement surface round the body (`front`, `back`, `left`, `right`, `left-arm`, `right-arm`, `left-leg`, `right-leg`), fitted to the body's skin from its humanoid joint names, at `offset` and `distance` from it. `examples/garments/` holds a T-shirt and an A-line skirt.

<!-- kiln: tube-top.pattern.yaml -->
```yaml
version: 1
name: tube-top
panels:
  - name: front
    placement: {surface: front, offset: [0, -4]}
    outline: [{at: [-15, -25]}, {at: [15, -25]}, {at: [15, 0]}, {at: [-15, 0]}]
  - name: back
    placement: {surface: back, offset: [0, -4]}
    outline: [{at: [-15, -25]}, {at: [15, -25]}, {at: [15, 0]}, {at: [-15, 0]}]
seams:
  - {a: {panel: front, edges: [1]}, b: {panel: back, edges: [3], reverse: true}}
  - {a: {panel: front, edges: [3]}, b: {panel: back, edges: [1], reverse: true}}
```

- Each panel is meshed at about `-edge` centimetres, with the two sides of every seam resampled to the same count, and simulated with position-based dynamics: stretch, shear and bend resist as the panel's `fabric` (`cotton`, `denim`, `silk`, `leather`) and `grain` say, the seams pull shut without gravity for `-sew-steps` steps and weld, and then the cloth falls onto the body, keeping `-thickness` from its skin, until it is still or `-max-steps` runs out. `folds` rest the cloth creased along a line and `pins` hold points where they are once the seams weld.
- The output is skinned to the body's skeleton, its weights carried from the nearest body face, so it animates with the body; `-merge` writes the body into the same file. A panel's UVs are its pattern coordinates, packed as one island per panel and scaled by `-texel-density` pixels per centimetre on a `-tex-size` texture, so a print drawn on the pattern lands on the cloth.
- The run is deterministic, and `-json` reports the panels, seams, vertices, `sewGap` (the widest gap the welds closed), `maxSeamGap` after welding, `maxPenetration` into the body, `maxStretch` (the longest edge over its pattern length) and the steps it took.

### Cloth on an animated body

`kiln clothsim skirt.glb -body walk.glb -clip walk -pin top -o out/skirt-walk.glb` simulates cloth against a character playing a clip, so a skirt, cape or sleeve swings with the walk instead of following its skin weights rigidly. `-body` is a skinned model whose embedded clip `-clip` (default the first) drives it; the cloth is authored round the body's rest pose, as `kiln garment` writes it.

- The body is posed at every frame of the clip at `-fps`, both ends included, and the simulation keeps one morph target, VAT row or Alembic sample per frame. The morph clip `cloth_sim` keys them at the body's frame times, its last at the clip's end even when the clip is not a whole number of frames long, so it lasts exactly as long as the body's clip and plays beside it on the same timeline. A VAT and an Alembic cache play at a uniform rate: the VAT spreads its rows evenly over the clip, and Alembic samples at `-fps`, its last sample holding the cloth at the clip's end. `-frames` does not apply, and a clip needing more than 600 frames asks for a lower `-fps`; `-warmup` frames move the body from its rest pose to the clip's first frame while the cloth settles.
- The cloth collides with capsules fitted to the bones: one from each joint to each child joint, or along a leaf joint's direction to its farthest skin vertex, wide enough to enclose every skin vertex that bone weighs most. The free vertices keep `-thickness` metres outside them, so slim limbs get a little extra room where the skin is not round.
- Pinned vertices (`-pin`, including painted `vcolor` pins) follow a joint rigidly: `-pin-joint` names it, and by default each follows the heaviest joint of the body's nearest skin vertex. `-loop` cross-fades only the free vertices.
- `-simbones N` converts the morph animation into a skinned mesh of N fitted bones, as `kiln simbones` does, for engines that play skeletons but not vertex animation.
- `-json` adds a `body` report: the clip, its duration, the joints and capsules, the joints the pins follow, `maxPenetration`, the deepest a free vertex sits inside a capsule at a captured frame, and `skinOutside`, the farthest blended skinning carries the posed skin past its capsules at any frame; keep `-thickness` above it for the cloth to clear the skin.

### Params, seeds and variants

A sculpt or assembly file can name its numbers under `params:` and write any number as an expression of them, so one file yields a family of models. A param is a number or an expression of `seed` and the params before it; any number in the file can then be an expression too, in a string where it holds a comma inside a `[...]` list. Expressions take CAD's operators and functions plus `rand(lo, hi)`, a number in `[lo, hi)`, `randint(lo, hi)`, a whole number in `[lo, hi]`, and `jitter(x, amount)`, `x` moved by up to `amount` either way. Their values follow from `seed` (0 unless set) and the field they are written in, with list items named by their `name` or `id`, so inserting or editing other lines never moves them, and they are the same on every architecture.

<!-- kiln: rock.sculpt.yaml -->
```yaml
version: 1
resolution: 32
seed: 3
params:
  size: 0.2
  squash: rand(0.5, 0.9)
primitives:
  - {name: body, shape: ellipsoid, pos: [0, size * squash, 0], radii: [size, size * squash, size]}
  - {name: chip, shape: sphere, op: subtract, pos: ['jitter(0, size / 2)', size * squash * 2, 0], radius: size / 2}
```

`-param name=value` replaces a param on `kiln sculpt`, `assemble`, `check`, `inspect`, `render`, `views`, `draw` and `turntable`, and `-seed N` the seed on `kiln sculpt`, `assemble`, `check` and `inspect`; `kiln render`'s `-seed`, also the path tracer's, seeds a sculpt or assembly input too. A name the file does not declare is an error. `kiln sculpt -json` and `kiln assemble -json` report the `params` and `seed` the model was built with. An assembly's `params` and `seed` work the same way: a part's `params` set its `cad` or `sculpt` file's params, possibly from the assembly's own, and an assembly that sets a seed builds every sculpt part with it.

A build job in a `kiln batch` file builds variants of one file. Its `matrix` gives each param a list of values and `seeds` a list or a range `a..b`; every combination of the matrix's values (names in sorted order, the first outermost) is built with each seed, side by side on `-workers` workers, and `params` and `seed` fix the rest. Each output is named by its variant, such as `out/rock_size0.15_seed1.glb`, unless `o` places `{name}`, `{variant}`, `{seed}`, `{i}` or a param itself, and two variants writing one file stop the batch before it starts. `flags` passes the build command more flags. The batch then writes `out/<batch file name>.variants.json` (or `buildManifest`), listing every output in job and variant order with the params, seed and content hash it was built with; the same batch file writes the same files and manifest, whatever the number of workers. `kiln spec batch` lists every key of render and build jobs.

<!-- kiln: rocks.batch.yaml -->
```yaml
jobs:
  - name: rock
    build: rock.sculpt.yaml
    seeds: 1..20
    matrix: {size: [0.15, 0.25]}
    flags: [-resolution, '24']
```

### Incremental pipelines

A pipeline file names steps, each a kiln command with its `args`, the files it reads (`inputs`, which may be globs) and the files or directories it writes (`outputs`, inside the file's directory). Every path is relative to the pipeline file. A step runs after the steps listed in its `deps` and after any step that writes one of its inputs. `kiln pipeline build` reruns a step only when its command, args, the content of an input or the kiln build changed, or when an output is missing or was edited, so a step whose upstream rerun wrote the same bytes is skipped. Declare every file a step reads, or a change to it goes unseen. `kiln spec pipeline` lists the keys.

<!-- kiln: assets.pipeline.yaml -->
```yaml
steps:
  rock:
    command: sculpt
    args: [rock.sculpt.yaml, -o, out/rock.glb]
    inputs: [rock.sculpt.yaml]
    outputs: [out/rock.glb]
  lods:
    command: lodgen
    args: [out/rock.glb, -preset, prop, -o, out/rock_lods.glb]
    inputs: [out/rock.glb]
    outputs: [out/rock_lods.glb]
```

```sh
kiln pipeline build assets.pipeline.yaml -dry-run
kiln pipeline build assets.pipeline.yaml -j 4 -json
kiln pipeline graph assets.pipeline.yaml
```

What each step last built is kept in `.kiln-pipeline/<file name>.json` beside the pipeline: per step, a key over the kiln build, the command and args, and the hash and path of every input, and the hashes of its outputs. The build writes it after every step, and drops the entry of a step that fails, then stops starting steps. From the pipeline's directory, steps run inside the one kiln process; from elsewhere, each runs as a kiln process started there. `-dry-run` reports what would run and why (`new`, `forced`, `kiln-changed`, `args-changed`, `input-changed`, `output-missing`, `output-changed`, `upstream-reruns`), and `-only` builds the named steps and what they depend on.

`kiln check` takes several files or a directory, whose scene and model files it checks one by one, printing every finding and a total, or with `-json` one report with each file's outcome; it exits 1 when any file has an error.

### Project asset graph

`kiln assetgraph` maps which files of a project use which: NSGo Game's reference scanner reads the scenes, materials, cutscenes and other engine files, and kiln adds the strings naming files in its own formats, the buffers and images a `.glb` keeps outside itself, pipeline steps (an output depends on its inputs), [link files](#linked-assets) (an output depends on its link file, and the link file on the model it links), sidecars (`<file>.import.yaml`, `<file>.gen.yaml`, `<scene>.lightmaps.yaml`, `kiln-asset.yaml`) and the `*.sculpt.yaml`, `*.cad.yaml`, `*.assembly.yaml` or `*.character.yaml` beside a model of the same name. A path in a scene or material is found from the referring file's folder or the nearest folder above it that has it, which covers both kiln's scene folder and NSGo Game's project root.

```sh
kiln assetgraph mygame
kiln assetgraph mygame -root 'levels/*.scene.yaml' -dot out/assets.dot -json
kiln assetgraph mygame -strict
kiln assetgraph mygame -lfs -report sarif -report-out assetgraph.sarif
```

Files no root reaches are unused; the roots are every scene, cutscene, `game.yaml` and Go file with `//go:embed` unless `-root` names others. A reference to a file that is not there is `missing-asset`, with the pipeline step or kiln source that would build it when there is one, and fails the run with `-strict`. A file that is an unfetched Git LFS pointer is listed under `lfsPointers` with its oid, size, the files that reference it and the roots that reach it, and is never decoded; it is an `lfs-pointer` warning, and with `-lfs` an error when anything references it. Textures stored twice are found by decoded pixels, across image files and the images `.glb` files embed; materials by their parameters, glTF materials compared as `kiln mataudit` compares them with each texture standing for its pixels, and NSGo Game material files without their names. The report also sums each folder and everything each root reaches. Asset names a 2D scene's resolver looks up, such as a sprite's `atlas`, are names rather than paths, so their files show as unused unless a root reaches them another way.

`-groups <file>` writes NSGo Game's asset groups manifest (`assets-groups.v1`, read by `assets.ParseGroups`) from the graph, as Unity Addressables groups a project: each root gets a group named after it that holds the files only it loads, and the files two or more roots load go into one `shared-<hash>` group per set of roots sharing them. A root stops at the other roots it reaches, such as a scene it instances, which keep their own groups. Each group is labelled with every root that loads any of its files, so loading the groups that carry a root's label loads everything that root needs, and `-group-label label=pattern` adds a label to every group holding a matching file: `kind:<kind>` matches a file's kind, `ui/` everything under a folder, anything else is a `path.Match` pattern. Includes are the files' literal paths relative to the directory, so write the manifest into the folder you scan, such as `kiln assetgraph mygame/assets -groups mygame/assets/groups.yaml`. Sidecars, kiln sources and pipelines only build or configure files, and Go files are compiled, so none of them is grouped. A game registers the groups with `assets.Manager.LoadGroupsFile`, each file at its address `asset:<path>`, and loads every group carrying a label with `LoadLabel`; `game assets` checks the manifest against the built assets.

```sh
kiln assetgraph mygame -groups mygame/groups.yaml -group-label ui=ui/ -group-max 2MiB
kiln assetgraph mygame -groups-check mygame/groups.yaml -platform wechat
```

`-groups-check <file>` reads a manifest instead, resolves its globs against the asset files and reports the same findings, which is how hand-edited groups are kept honest: a file no group holds (`asset-ungrouped`, an error when a root loads it, a warning when nothing reaches it), a file two groups select (`asset-in-two-groups`) and, with `-group-max`, a group past the limit (`group-too-large`). `-platform wechat` or `-platform douyin` also lays `resources/` out as `game release` does for that mini game target: NSGo Game's delivery groups are the top-level folders of `resources/`, filtered by and placed with the first `minigame` export preset of `game.yaml` that builds the target, and the packages must stay within the preset's `delivery.caps` and the limits `nsgo build` checks (WeChat: main package 4 MiB, all packages 30 MiB; Douyin: main 4 MiB, each subpackage and the whole game 20 MiB), or the run fails with `subpackage-too-large`; a delivery NSGo Game or NSGo would refuse is `subpackage-invalid`. The packages count resources alone, and the game's code adds to the main and total sizes.

### Linked assets

A link file, `<name>.link.yaml`, places one instance of a shared `.glb` with overrides of its own, as Blender's library overrides do: a `variant` of the model's `KHR_materials_variants`, `materials` overrides that pick slots and set parameters as `kiln matswap` does, default `morphs` weights by target name and a `transform` that moves, turns and scales the whole model (`kiln spec link`). `kiln link` builds each into `<name>.glb` beside it, which scenes place as any other model. Every build starts again from the source, so a change to the shared model reaches every instance while each keeps its overrides.

<!-- kiln: props/crate_blue.link.yaml -->
```yaml
version: 1
source: crate.glb
variant: rusty
materials:
  - {slot: Paint, color: '#2e4a9e', roughness: 0.7}
morphs: {lid_open: 0.3}
transform: {rot: [0, 1.57, 0], scale: [1.5, 1.5, 1.5]}
```

```sh
kiln link props
kiln link props/crate_blue.link.yaml -dry-run -json
kiln link props -force
```

A directory argument builds every link file under it. Each output records in `asset.extras.kilnLink` the hashes of the overrides and of the source it was built from, and `kiln link` rebuilds only a link whose output is missing or unstamped (`output-missing`, `output-unstamped`), whose overrides or source changed (`link-changed`, `source-changed`) or that an older kiln built differently (`kiln-changed`). Reformatting a link file or editing its comments rebuilds nothing, and the same files build the same bytes. A link may link another link's output, which is built first; links in a loop, or a link whose output would be its own source, are `link-cycle` errors. `-dry-run` checks every link and reports what would build and why, `upstream-rebuilds` for a link whose source another link would rewrite, and `-force` rebuilds them all, as an output edited by hand needs. A variant, slot or morph target the source lacks is a `link-override` error whose fix lists what it has, and a missing source is `missing-asset`. The source must be a `.glb` that embeds its buffers and images. `kiln assetgraph` follows an output to its link file and the link file to its source, so the graph shows every instance of a model; neither is grouped, since a game loads only the outputs.

### Asset work plans

NSGo Game's `assets.plan.yaml` at a project's root is its queue of asset work: batches, each under one spend approval, of items naming a `kind` (`image`, `texture`, `sound`, `music`, `model`, `animation` or `tileset`), a project-relative `target`, a `priority`, an optional `placeholder`, a `status` (`planned` when absent, then `placeholder`, `generating`, `picked` or `imported`) and a `generator`, the command line that makes the target, starting with the tool that runs it: `kiln`, `editor <server>` or `plugin <id>`. `kiln plan -check` reads it with NSGo Game's own parser and checks it against the project's files; `kiln plan -fulfil` runs the generators that are kiln command lines.

<!-- kiln: assets.plan.yaml -->
```yaml
version: 1
batches:
  - id: audio
    approval: approved-by-ana
    assets:
      - id: coin
        kind: sound
        target: sfx/pickup.wav
        priority: high
        generator: kiln sfx pickup -o sfx
      - id: crate
        kind: texture
        target: tex/crate.png
        priority: normal
        placeholder: tex/crate-placeholder.png
        status: placeholder
        generator: kiln gen tex wood -pattern planks
        maxRetries: 1
```

```sh
kiln plan -check mygame
kiln plan -fulfil mygame -dry-run
kiln plan -fulfil mygame -batch audio -json
```

`-check` reports a `picked` or `imported` item whose target is missing (`plan-target-missing`), a placeholder that is missing (`plan-placeholder-missing`), a target whose name does not end as its kind's files do or whose content starts with another format's signature than its extension's (`plan-kind-mismatch`), a target two items share (`plan-duplicate-target`), an `imported` target no scene, cutscene, `game.yaml` or embedding Go file reaches as `kiln assetgraph` maps them (`plan-target-unused`, a warning), and a kiln generator line naming a command kiln lacks, one that cannot run on its own or a flag the command lacks (`plan-generator-unknown`) or writing somewhere other than the target (`plan-generator-output`). NSGo Game's parser refuses a generator line that starts with another tool or holds unquoted shell syntax, as a `schema` error.

`-fulfil` takes the `planned` and `placeholder` items of every approved batch, or of `-batch`'s, whose generator starts with `kiln`, runs each in turn from the project's directory, adding `-o <target>` when the command's `-o` names a file and the line sets none, and marks an item whose target it wrote `picked`; a command whose `-o` names a folder, such as `kiln sfx`, must write into the target's folder. It leaves a batch whose `approvalState` is `pending` or `rejected` alone, and updates the items it ran in the plan with NSGo Game's `UpdateAssetsPlanItem`, which keeps the file's comments and layout. It never runs a generator that is not a kiln command, nor `kiln gen image`, `turnaround`, `model` or `keys`, `kiln tripo`, `kiln character` or `kiln assets`, which reach paid or network services; `kiln gen mesh <kind>` and `kiln gen tex <kind>` run locally, so it runs them. An item's `attempts` count its generator's runs across runs of `-fulfil`, which makes the attempts left of `1 + maxRetries`; when they all fail, `fallbackReason` records why the placeholder ships, the run fails with `plan-fulfil-failed`, and later runs skip the item until its `attempts` are lowered. `-dry-run` lists the commands that would run.

## CAD files

A CAD file (`*.cad.yaml`) declares a parametric, watertight polyhedral hard-surface assembly compiled by `kiln cad` into multi-part `.glb`, `.obj`, `.stl`, `.3mf`, `.step`, `.usda` or `.usdz` (use `kiln init -template cad` for a starter). Unlike voxel SDF sculpts, CAD solids keep exact double-precision polygonal faces, sharp crease edges, and deterministic manifold topology.

<!-- kiln: bracket.cad.yaml -->
```yaml
version: 1
name: bracket
units: mm
params:
  w: 80
  d: 50
  thick: 8
  boss_r: 14
materials:
  steel:
    color: '#8e99a4'
    roughness: 0.35
    metallic: 0.85
  brass:
    color: '#c9a24b'
    roughness: 0.3
    metallic: 0.9
parts:
  - name: base
    material: steel
    primitive: box
    size: [w, thick, d]
    align:
      y: {anchor: min, to: 0}
  - name: hub
    material: brass
    primitive: pipe
    outerRadius: boss_r
    innerRadius: boss_r / 2
    height: 14
    on: base
    align:
      target: base
      x: center
      z: center
```

- `units` defaults to `m` and accepts `mm`, `cm` or `in`, converted cleanly to metres on export.
- Kiln works +Y up, +Z front, +X right, as glTF does. `up: z` reads the file +Z up, as most CAD tools and Blender write it: every point, size, axis, rotation and selector bound keeps its meaning there (top and bottom are ±Z, front is -Y), and the result is stood up for export. Reports such as `contacts`, `kiln inspect` and drawings measure the exported, +Y-up solid.
- `.stl`, `.3mf` and `.step` are written Z-up, as slicers and CAD tools expect. `.3mf` and `.step` are in the declared unit (a 3MF of an `m` file is in millimetres); `.stl` and `.obj`, which declare none, are always in millimetres and metres, as kiln reads them back, with one named object or product per part and its base colour. `.usda` and `.usdz` are metres with Y up, as glTF is. A STEP file nests its parts as an assembly, placing each part and `kiln assemble` instance by its rotation and translation. A STEP part is a B-rep solid: faces of a cylinder, cone, sphere or torus, including holes and bosses cut by one, are written on that exact surface bounded by lines, circles and ellipses, coplanar triangles merge into planar faces with holes, and anything else, such as fillets, lofts, sweeps, gears, threads, intersecting curved faces or a non-uniformly scaled primitive, stays faceted. Cylindrical bores and bosses of meshes without CAD history, such as imported files and sculpts, are recognised from their facets. A part that is not closed and manifold is refused with `export-not-solid`.
- Numeric fields accept arithmetic expressions over `params` (`+`, `-`, `*`, `/`, `%`, `^`, parentheses, `pi`, `tau`, `e`, `sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2`, `sqrt`, `abs`, `floor`, `ceil`, `round`, `pow`, `min`, `max`, `deg`, `rad`, `clamp`, `hypot`).
- `-param name=value` on `kiln cad`, `inspect`, `check`, `draw`, `compare`, `render`, `views` and `turntable`, `params:` on an assembly's `cad` part and `params` in a `kiln batch` build job replace a top-level param's value, in the file's `units`, before the params computed from it, so one file builds at several sizes without editing it. A name the file does not declare is an error.
- Primitives and builders: `box`, `cylinder`, `cone`, `sphere`, `torus`, `pipe`, `extrude2d` (2D `profile` with optional inner `holes`), `revolve` (2D `[r, h]` profile around the up axis, auto-closing at `r=0`), `loft` (3D `sections`), `sweep` (2D `profile`, or `radius` for a circle, along a 3D `path` with rotation-minimizing frame, `endScale` and `twist`/`twistDeg`), `gear` (involute spur gear with optional `boreRadius`), `thread` (a plain helical screw thread from `radius`, `pitch` and `turns`, or with `size` an ISO 68-1 metric thread: `size: 8` in `mm` is M8, with the ISO 261 coarse `pitch`, `length` defaulting to twice the size, `hand: left`, ends chamfered to the minor diameter unless `chamfer: false`, and `internal: true` for the tool that taps a hole through a part `length` thick, countersunk at both faces), `text` (one line of the embedded Go fonts, `font` `regular`, `bold`, `italic`, `bolditalic`, `mono` or `monobold`, `size` the em height, extruded `depth` up and readable from above, placed by `textAlign` and centred on half the cap height; subtract it to engrave), and `mesh` (a `.stl`, `.obj`, `.glb` or `.gltf` `file`, relative to the CAD file, read in its format's own units and up axis as `kiln import` reads it and kept at its coordinates, so a downloaded part can be drilled or cut; it must be a closed outward manifold, and `repair: true` first welds it, drops degenerate and duplicate triangles, orients it outward and fills its holes, as `kiln mesh -repair` does). Primitives stand along the up axis; `axis: x|y|z` lays a cylinder, cone, pipe or thread along another, its ends then `cap` faces (`rim` on a pipe) rather than top and bottom.
- A 2D `profile` (and each of `holes`) is a list of `[x, y]` points, where `{arc: [x, y], radius: r}` draws the short arc from the previous point (counter-clockwise, or `cw: true`), `{arc: [x, y], through: [x, y]}` the arc through a third point, and `{fillet: r}` rounds the previous point's corner between two straight edges. It can instead be one shape centred on `center`: `{rect: [w, h], radius: r}` with rounded corners, `{circle: r}` or `{slot: [length, r]}` along x. Arcs are cut into `segments` pieces per full turn (48), and a revolve closes a shape onto itself.
- A sweep `path` is a list of points or an arc: `arc: r` or `ellipse: [rx, ry]` around `center` in `plane` `xy`, `xz` or `yz`, from `start`/`startDeg` (0 along the plane's first axis, turning toward its second) through `angle`/`angleDeg` (a full turn by default, which closes the sweep into a ring) in `segments` pieces.
- For a hanging cable, `path: [[-3,4,0],[3,4,0]]` with `sag: 0.55` lowers the midpoint by 0.55 file units along negative up. A positive drop samples a parabola in 24 spans between two horizontally separated endpoints. Use `endScale` for taper, since `pathScales` needs an explicit path.
- For a shaped sweep, `profileAxis` points the profile’s X axis along a vector projected onto the initial cross-section plane. Use `pathScales: [[0.2, 0.1], [1, 0.3], [0.02, 0.01]]` instead of `endScale` for a blade that widens, then tapers. Give one positive pair per path point after consecutive duplicates and the repeated closing point are removed. These are local X and Y multipliers, including on closed paths.
- For static game props, `kiln cad -palette-atlas` replaces separate part nodes with one GLB primitive and two textures. Each unique opaque base colour and metallic-roughness combination occupies a padded swatch. UVs within a swatch can overlap. Add `-vertex-ao 0.7` to darken sheltered vertices in linear `COLOR_0` without changing the swatches. Kiln traces 48 rays per vertex up to 8% of the model diagonal. Use `-ao-distance 0.4` to limit the ray length to 40 cm. On broad surfaces, `-ao-triangles 4000` lets Kiln sample edge midpoints and face centres and subdivide where the interpolated shadow misses detail. The cap includes the original triangles. A lower cap than the input count is an error. With refinement enabled, the JSON vertex and triangle totals describe the exported mesh and the part reports describe the original solids. Keep the default when parts need independent animation or paintable UVs.
- For textured or multi-part `.glb` assemblies that keep per-part nodes and UVs, `kiln cad -bake-ao` traces deterministic hemisphere occlusion rays against the full assembly per UV texel and writes a crevice occlusion map per part (`-ao-size` 64..4096, default 512; `-ao-samples` 1..256, default 32; `-ao-distance`, default 15% of the model diagonal; `-ao-strength`, default 1). On materials with `materials.<name>.texture`, the baked crevice AO multiplies into the procedural ORM red channel while preserving base colour, normal, roughness and metallic maps; on untextured materials, it attaches an occlusion texture without changing scalar roughness or metallic factors. Both bakes trace on the CPU, bit-exact per GOARCH; `-device gpu` or `auto` traces their rays on the hardware GPU through the `bakemaps` traversal, as `kiln vcolor -device` does for `ao` fields.
- Rotations use `rot` in radians (matching Kiln scenes) or `rotDeg` in degrees (mutually exclusive). `mirror` accepts an axis (`x`, `y`, `z`), axis list or `[bool, bool, bool]` and flips face winding automatically.
- `on` seats a part flush against an earlier part's face (`top`, `bottom`, `left`, `right`, `front`, `back`, with optional `offset`); `align` aligns `min`/`center`/`max` on `x`/`y`/`z` to a target part or constant.
- `templates` define reusable parameterized part groups instantiated with `use` and `with`; `pattern` expands `linear` (`count`, `step`, `center`), `grid` (`count: [nx, ny, nz]` copies `step` apart on each axis, `center`), `points` (one copy moved by each offset in `points`) or `radial` (`count`, `axis`, `radius`, `startAngle`/`startAngleDeg`, `angle`/`angleDeg`, `rotate`) arrays.
- Sequential hard-surface modifiers and manifold CSG booleans run in a part's `ops:` pipeline (local part space, before `rot`/`move`/`on`/`align`/`pattern`) using semantic selectors instead of vertex/edge indices. `frame: world` on an op places the part first, so that op and every later one, tools included, work where the part ends up (the parent's space, world for a top-level part), before `pattern` repeats it:
  - Edge selectors: `all`, `sharp` (tagged crease or dihedral angle >= `minAngleDeg`), `vertical`, `horizontal`, `top_rim` and `bottom_rim` (every edge of a top or bottom face, hole rims included), `outer_rim` (top and bottom edges of the outer walls, never a hole's), or a list/mapping with `axis`, `material`, `tag`, `region` (`min`/`max`/`minX`..`maxZ`), and `invert`. An edge between coplanar faces is never bevelled.
  - Face selectors: `all`, `top`, `bottom`, `sides`, `rim`, `cap`, `planar`, `front`, `back`, `left`, `right`, `inner`, `outer`, or a list/mapping with `axis`, `normal`, `material`, `tag`, `region`, and `invert`.
  - Modifiers: `bevel` (`edges`, `width`, `segments`, `clamp`; a rounded bevel along a curved seam whose per-edge corners would not close, such as the one a boolean leaves between two cylinders, rolls a ball of radius `width` along it instead), `shell`/`solidify` (`thickness`, `openTop`, `openFaces`, `innerMaterial`), `inset` (`faces`, `amount`, `depth`, `material`, `sideMaterial`), `extrude` (`faces`, `distance`, `scale`, `material`, `sideMaterial`), crease-aware Catmull-Clark `subsurf` (`levels` 1..4, `crease`, `smooth`), `remesh` (`resolution` voxels along the longest side, 64 by default), which rebuilds a closed part as an even smooth triangle surface with the sculpt mesher, rounding edges finer than a voxel, `draft` (tilts vertical `faces`, `sides` by default, by `angle`/`angleDeg` about the `neutral` height, the part's bottom by default; a positive angle narrows the part upward and widens holes selected with `inner`, as a mould pulled along +Y needs) and `hull` (the convex hull of the part and any `part:`/`parts:` tools, such as two bosses joined into a link, with every input vertex it needs as a corner).
  - Manifold booleans: `union`, `subtract`, and `intersect` with inline `part:` or `parts:` (including `pattern:` arrays such as bolt-hole rings batched in a single BVH pass, with `self` available for `on`/`align`). `clearance: e` grows every tool by `e` first (negative shrinks it), for a fit tolerance. The walls a `subtract` cuts are `inner` faces, and coplanar faces come back joined into convex polygons, so selectors and later modifiers see one face per flat region.
- `kiln cad`'s `.glb` and `.obj` output, like an assembly's `cad` part without a `material` and a full-quality `pkg/kiln` build, carries packed, non-overlapping UV charts for a 1024-texel texture (`-uv-size` picks another, which the charts must fit; without it they grow up to 4096 texels to fit), so a texture or material remap applies without another step and `check -require-uv` passes. Each part takes whichever of two layouts leaves its least-resolved triangles more texels: planar charts, or its smooth regions unfolded flat triangle by triangle, which gives a cylinder, cone or fillet one chart at one texel density and a sphere or torus a few compact charts within 5% of it, where planar charts vary it by up to a fifth. CAD materials sample no textures, so the UVs do not change how the model renders.
- `kiln cad -json` reports pairwise assembly `contacts` (`INTERSECTING`, `CONTACT`, `NEAR_GAP`, `DISJOINT`) with exact 3D `clearance` and per-part `craftsmanship` (inward ray-sampled `wallThickness` and mid-plane cross-section area/loops); pass `-critique` to emit warning diagnostics for overlaps, near-gaps, and thin walls. Its lengths, areas and volumes are metres to 6 significant digits whatever the file's `units`, while diagnostics give lengths in those units.
- `kiln inspect -features` recognises each part's planar faces, cylindrical bores and bosses (through or blind), mirror symmetry planes and genus in the file's `units`, and `kiln draw` turns the part into a dimensioned third-angle SVG drawing in those units. Recognition needs at least 8 `segments` on a cylinder.

A mug written +Z up, its handle a circle swept along half an ellipse and its feet a grid placed in the world frame:

<!-- kiln: mug.cad.yaml -->
```yaml
version: 1
up: z
parts:
  - name: mug
    primitive: cylinder
    radius: 0.6
    height: 1.4
    move: [0, 0, 0.7]
    ops:
      - op: union
        part: {primitive: sweep, radius: 0.08, segments: 12, path: {ellipse: [0.42, 0.35], center: [0.55, 0, 0], plane: xz, startDeg: -90, angleDeg: 180, segments: 16}}
      - op: subtract
        part: {primitive: cylinder, radius: 0.48, height: 1.4, move: [0, 0, 0.14]}
      - op: union
        frame: world
        part: {primitive: cylinder, radius: 0.08, height: 0.1, move: [0, 0, 0.02], pattern: {kind: grid, count: [2, 2, 1], step: [0.6, 0.6, 0], center: true}}
```

### Fit and manufacturability

`kiln inspect` and `kiln check` measure the built geometry of a scene, sculpt, CAD model, assembly or imported `.glb`, `.gltf`, `.obj` or `.stl` model without rendering, at the pose being inspected:

```sh
kiln inspect bracket.cad.yaml -measure base,hub -contacts -section y=0.004 -section-svg out/bracket.svg -thickness -json
kiln check   bracket.cad.yaml -min-clearance 0.5mm -min-wall 2mm
```

- `-measure a,b` is the exact distance between the two objects' meshes, with the nearest point on each; meshes that overlap, including one wholly inside the other, report `intersecting` and `penetration`, how deep the deepest vertex of either lies in the other. Volumes count only for closed meshes; an open mesh such as a ground plane intersects only where surfaces cross.
- `-contacts` classifies every pair of objects as `kiln cad` does, with `-near-gap` setting the `NEAR_GAP` limit.
- `-section axis=value` cuts the model with an axis-aligned plane and lists its closed loops by object, holes with negative area; `-section-svg` draws them.
- `-thickness` casts rays inward along vertex normals, split at creases, and from face centres, and gives each object's thinnest wall with its location, 5th percentile and median. Rays that escape an open mesh are skipped, and on a coarse mesh corner rays inflate the median, so judge walls by `min` and `p05`.
- `check` on a model also reports what its build command would: `kiln cad`'s critique and parts that leak once exported, and `kiln sculpt`'s findings, measured on the surface before its smoothing and `triangles` budget. A model that fails to load is reported on the model file, and a glTF missing a file it references names that file.
- `check` on a model that passes ends with a line of what it checked and which checks a game asset needs were not asked for, each with its flag, such as `ok; checked: loading, zero-area triangles, non-finite vertices, z-fighting; not checked: holes (-require-whole-watertight), missing UVs (-require-uv), a platform's budget (-budget)`. `-json` lists the same as `checked` and `notChecked`, and over several files groups the models by it under `models`. `kiln check -h` has the other checks, such as those for 3D printing, lightmaps and clearances. A scene gets no such line.
- `render`, `views` and `turntable` take a model file in place of a scene, lit by the `-studio` rig unless the model brings lights and, for `render`, seen from the 3/4 camera of `-preview`. They and `check -budget` (with `-max-tris`, `-require-uv` and the other asset limits) see a `*.cad.yaml`, `*.sculpt.yaml` or `*.assembly.yaml` as the `.glb` its build command writes, so the triangles, UVs and bones are those of the shipped file. That build is kept in `<user cache dir>/kiln/builds` and reused while the kiln binary, the `-param` and `-seed` flags and the bytes of the file and of every file it references stay the same; `-no-cache` builds afresh, and `-json` says whether it did as `buildCache`: `hit`, `miss` or `off`. `kiln.Check` with `Budget`, and `kiln.Build` and `kiln.LoadAsset`, build a sculpt or assembly the same way, decimated, baked and merged as shipped.
- `inspect -json` reports what `check -budget` measures as `scene.asset`: the visible triangles, vertices, materials, draw calls (one per mesh part), bones and morph targets, each texture with its size and the material slots that sample it, their GPU memory estimated as RGBA8 and as 4x4 block compression (BC7 or ASTC, a byte per texel), both with full mip chains, and each textured part's texel density in texels per metre with `texelSpread`, the densest part over the sparsest. `-max-verts`, `-max-draw-calls`, `-max-texture-size`, `-max-texture-mb` (block-compressed) and `-max-texel-spread` limit them; `-pbr-ranges`, which every `-budget` preset turns on, warns on a material whose mean base colour lies outside sRGB 30 to 240 or whose metalness is mostly neither 0 nor 1.
- `check -budget <platform>` holds one asset to a platform's per-asset budget, from the table `kiln budgetfit -profile` fits to: `mobile`, `web`, `vr`, `nsgo`, `desktop`, `console` or `hero`. It sets the platform's triangles, draw calls, materials, joints per skin and texture size, caps vertices at twice the triangles, requires UVs and turns on `-pbr-ranges`; a model is also held to its `.glb`'s file size, GPU memory (geometry and mipmapped RGBA8 textures) and four bone influences per vertex (`-max-file-mb`, `-max-vram-mb`, `-max-influences`), measured on the file or on the `.glb` another model exports as. On a model the preset adds the platform's game-readiness checks, duplicate materials, unapplied transforms, UV0 outside `[0,1]`, topology and vertex-cache ACMR, and skin weights, and reports a score out of 100 (`budgetScore`) over them and the budget limits, a pass scoring 1 and a warning 0.6. `-fix -o fixed.glb` bakes unapplied transforms, merges duplicate materials (and, over the draw-call budget, compatible rigid parts), limits and normalizes skin weights and projects missing UV0, writes the model and checks the repaired one. `kiln perf -target` holds a whole scene to a scene budget instead.
- `check -min-clearance` fails on intersecting objects and on gaps under the limit, and `check -min-wall` on thinner walls, each on the line of the object, CAD part, assembly part or nearest sculpt primitive to change. Touching objects pass, as deliberate contact. Length flags take metres or a unit after the number (`0.8mm`), and a CAD file's findings give lengths in its `units`. An imported model has no lines, so its findings name the file and the glTF node.
- `check -lightmap-res N` holds lightmap UVs (`TEXCOORD_1`) to an N-texel lightmap: every mesh of a model, or the `lightmap: {static: true}` objects of a scene. Two charts must leave `-min-gutter-px` texels (default 2) between the texels either samples bilinearly, which takes a UV gap one to three texels wider, so `kiln lightmapuv -margin 4` is the smallest margin that always passes the default. The `lightmap-uv-gutter` fix gives the smallest power-of-two resolution that leaves that gutter. `kiln meshuvcheck -lightmap-res` reports the same per mesh, with `-min-chart-px` and `-require-texel-snap` (Unreal Engine's texel grid: 1/(N-2) with one padding texel a side).

`-print fdm|sla|sls` checks the model for 3D printing, each visible object a separately printed part, with +Y up the build direction unless `-print-up` names the side to put up, or `auto`:

```sh
kiln check   bracket.cad.yaml -print fdm -print-up auto
kiln inspect bracket.cad.yaml -print fdm -print-heatmap out/bracket-print.png -json
```

| Process | Wall | Pin | Hole | Overhang from vertical | Bridge | Clearance | Build volume (x, y up, z) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `fdm` (0.4 mm nozzle) | 0.8 mm | 2 mm | 2 mm | 45° | 10 mm | 0.4 mm | 250 x 220 x 210 mm |
| `sla` | 0.5 mm | 0.5 mm | 0.5 mm | 45° | none | 0.5 mm | 145 x 185 x 145 mm |
| `sls` | 0.7 mm | 0.8 mm | 1.5 mm | no support | none | 0.3 mm | 165 x 300 x 165 mm |

- These are typical design-guide limits for a common machine of each kind; `-min-wall`, `-min-clearance`, `-print-overhang`, `-print-bridge`, `-print-min-hole`, `-print-min-pin` and `-print-volume` replace them for a particular printer.
- Watertightness is the topology check of `kiln cad`. Support area is the area of downward faces leaning past the overhang limit, projected on the plate, leaving out faces on the plate and flat undersides whose every line ends on walls going down within the bridge span. Walls and clearances are `-thickness` and `-min-clearance` held to the process's limits. A hole or pin is a gap or a solid narrow in two directions, so slots and fins count as walls.
- Automatic orientation tries the six axes and the twelve 45° tilts between them, and picks the one that fits the build volume, then needs the least support, then is lowest, the earlier in that list on ties. `inspect -json` lists every candidate under `print.orientations` and gives the rotation from the model as authored to the chosen one.
- `check` makes an error of an open mesh, a too-small hole, a too-thin pin or wall, a clearance under the limit and a model larger than the build volume, and a warning of supports and too-long bridges, whose fix names the orientation that needs less support.
- `-print-heatmap` renders the model at its print orientation from above and below, red where it needs support, orange on too-long bridges, blue on thin walls, magenta on thin pins and cyan in small holes.

### Game collision

`-collision` on `kiln mesh` and `kiln cad` fits colliders to the visible meshes and writes them into the `.glb` as collision-only nodes with the Godot-style names NSGo Game's glTF loader reads (`gltf.ParseNodeCollider`), so `physics3d.BuildGLTFColliders` builds them without a sidecar:

```sh
kiln cad  cup.cad.yaml -collision decompose -o out/cup.glb
kiln render out/cup.glb -colliders -o out/cup-colliders.png
kiln check out/cup.glb
```

| Mode | Node | Fit |
| --- | --- | --- |
| `hull` | `<name>-convcolonly` | One convex hull of every vertex. |
| `box` | `<name>-boxcolonly` | The smallest of the world-aligned, principal-axis and face-aligned boxes. |
| `capsule` | `<name>-capsulecolonly` | Along the box's longest side, the smallest circle round the section, long enough that the ends stay inside the caps. |
| `decompose[:N]` | `<name>-convcolonly.001` ... | Up to `N` convex pieces (32 by default, at most 64). |
| `bones[:capsule\|box]` | `<bone>-capsulecolonly` or `<bone>-boxcolonly` | For a skinned model, as `capsule` or `box` round the rest positions of the vertices whose largest skin weight is the bone's, one per bone. |

- `decompose` voxelizes the mesh and splits it with axis-aligned planes, worst piece first, at the plane that leaves the least empty space in the two hulls (of planes about as good, one across the piece's longest side, so a ring is cut into arcs rather than stacked into thinner rings), until no piece wastes more than 1% of the mesh's volume; touching pieces whose joint hull would stay under that are merged back. Each piece is the exact hull of the mesh clipped to its box, so a convex part stays one piece and the bracket above two. The result is the same on every run of one `GOARCH`.
- A hull keeps at most 256 corners, `physics3d.MaxHullVertices`, chosen farthest first.
- Box and capsule nodes carry their centre and turn in the node's translation and rotation, which is how the loader fits a body to them; convex nodes are in model space.
- `bones` hitboxes, for `kiln rig` output or a sculpt with bones, are children of their joints, so a hit is named after the bone it struck and a tool that moves the joints carries them along. NSGo Game reads them at the rest pose, as one compound body for the model. A bone whose vertices span no volume gets none, listed in `-json` under `collision.skippedBones`; a model without a skin is a usage error.
- NSGo Game makes a static convex hull of each convex node, and a scene object with the model and a `body3d` but no `collider3d` takes all the nodes as its shape, a compound when there are several, so a decomposed cup falls and holds what is dropped into it as one dynamic body. `body3d.modelColliders: false` gives the object NSGo Game's default box instead.
- `render -colliders` draws every collider node's edges, green, or amber for a trigger, dimmed where the model hides them. The nodes are never drawn otherwise, so a file renders as it did without them.
- `check` on a model with collider nodes voxelizes the mesh and the colliders at 96 cells along the longest side and reports how much of the mesh they cover, the volume they add outside it and how far they reach past it. A collider wholly outside the mesh is an error, one reaching past it by more than `-collider-tolerance` (5% of the longest side unless set) a warning, and covering less than 95% of the mesh a warning. Colliders are measured at the rest pose.

The cup above, 0.084 m³ of wall round a hollow: one hull adds 2.6 times its volume, 8 pieces about 70%, 16 pieces 15 to 20% and the default 32, which stops at about 20, under 10%, none of it more than 5 mm from the wall. Rounding differs between architectures, so the pieces and these figures do too, by a few points.

### Choosing UV seams

`kiln uv -project smart|lscm|abf|follow-quads -seams <sources>` says where the unwrap may cut, as marking seams in Blender before unwrapping does. The list is comma-separated and combines one angle mode with any of the other sources:

```sh
kiln uv hero.glb -project lscm -seams keep,material -o out/hero-uv.glb -json
kiln uv hero.glb -project abf -seams sharp,vgroup:Spine,edges:seams.json -o out/hero-uv.glb
```

| Source | Cuts |
| --- | --- |
| `auto`, `sharp`, `symmetry` | By angle, for `lscm`, `abf` and follow-quads' leftover triangles: creases past `-angle-limit` (`auto` and `sharp`), or the X = 0 plane and the front/back silhouette (`symmetry`). `auto` is the default. |
| `material` | Where triangles of different materials meet. Each object's parts unwrap as one surface, so parts sharing a material join into one island where they touch. |
| `vgroup:<name>` | Round a vertex group: between triangles whose three vertices weigh at least 0.5 and those that do not. `<name>` is a joint (also `joint:<name>`), `color:r\|g\|b\|a` (a `COLOR_0` channel) or a vertex attribute starting with `_`. |
| `edges:<file>` | The edges a file lists, each as two vertex indices of a part or two world-space positions in metres, matched within 0.1% of the part's size. Two vertices that share no edge are joined by the shortest path along the mesh's edges. |
| `keep` | Where the input already cuts: vertices at one position with different UVs, so an unwrap keeps the seams a model came with. |

An edges file is JSON, an array of edges or an object with an `edges` array, or text with one edge per line, `i j` or `x1 y1 z1 x2 y2 z2`, `#` starting a comment:

```json
{"edges": [[12, 13], [[0, 1.2, 0.1], [0, 1.6, 0.1]]]}
```

- A list without an angle mode cuts only at its sources. Charts that are still closed or ring-shaped are then opened as usual, so a sphere with no seams still unwraps.
- `smart` keeps its own angle clustering and reads only `material`, `vgroup`, `edges` and `keep`. Follow Active Quads does not grow a quad grid across a seam. Other projections reject the explicit sources.
- A vertex group that no unwrapped part has, and an edges entry that matches no connected pair of vertices, are usage errors, so a mistyped seam never goes missing silently. `-json` reports the explicit cuts as `seamEdges`.

### Edge creases, bevel weights and sharp edges

`kiln edgemark` sets Blender's three edge marks on chosen edges, so subdivision, bevel and shading follow the edges you pick rather than an angle. It writes the model with a sidecar beside it, `<model>.edgemarks.json`, which `kiln subdiv`, `kiln bevel` and `kiln edgesplit` read from beside their input and write beside their output:

```sh
kiln edgemark crate.glb -select angle:80-100 -crease 1 -o out/crate.glb
kiln edgemark out/crate.glb -select edges:lid.txt -bevel-weight 0.5 -sharp -o out/crate.glb
kiln subdiv out/crate.glb -scheme catmull -levels 2 -o out/crate-sub.glb
kiln bevel out/crate.glb -weights -width 0.02 -segments 2 -o out/crate-bevel.glb
kiln edgesplit out/crate-sub.glb -angle 180 -o out/crate-shaded.glb
```

`-select` takes the sources `kiln uv -seams` does, comma-separated and combined: `edges:<file>`, `material`, `vgroup:<name>`, `seam` (where the UVs are already cut, `-seams keep`) and `angle:<min>[-<max>]`, the dihedral angle in degrees between an edge's faces, 0 flat and 90 a box's edge. Each run sets only the marks it is given (`-sharp=false` or a value of 0 clears one) and keeps the other edges' marks from the input's sidecar.

| Mark | Read by | Effect |
| --- | --- | --- |
| `-crease c` | `subdiv` | 1 keeps the edge sharp through every level of Catmull-Clark or Loop, so a fully creased cube stays a cube; values between blend each level's smooth and crease rules by the same amount at every level, so 0.5 lands halfway; this is not Blender's sharpness, which counts down each level, so a partial crease shapes the surface differently there. Creases join `-crease-angle`'s. |
| `-bevel-weight w` | `bevel -weights` | Only weighted edges are bevelled, each `-width` times its weight wide, whatever `-angle` says. Where a bevelled edge ends among unbevelled ones, or edges of different widths meet, the faces around the corner are split and the gap filled, so the mesh stays closed. A weighted edge whose faces lie within 1 degree of flat, or that is not between exactly two faces, is left as it is and counted in `-json` as `unbeveledWeightedEdges`. |
| `-sharp` | `edgesplit` | The normals split along the edge whatever `-angle` says, as Blender's Mark Sharp does. |

The sidecar names each edge by its two ends in world space, so the marks survive the renumbering and splitting every mesh command does, and any output format:

```json
{"version": 1, "edges": [{"a": [-0.5, 0.5, 0.5], "b": [0.5, 0.5, 0.5], "crease": 1, "bevelWeight": 0.5, "sharp": true}]}
```

- An end matches a vertex within 0.01% of the part's size. `subdiv` hands each mark to both halves of its edge, `edgesplit` keeps every mark, and `bevel` keeps the marks of edges whose ends it leaves in place. Every command keeps marks no visible part has, such as a hidden part's, as they are.
- `-edge-marks <file>` reads another sidecar and `-edge-marks none` none; a command that read none writes none. `-json` reports `markedEdges`, the input edges the marks matched.
- A vertex group no part has, an edges entry that matches no connected pair of vertices and a selection that picks no edge are usage errors.

### Lightmap seams and light leaks

`kiln lightbake` bakes the sun and sky its flags set, never a scene's own lights, and ambient occlusion into one lightmap over the meshes' `TEXCOORD_1`. Three flags clean up what bakes of game levels leave behind, as Unity's Stitch Seams and backface tolerance, Bakery's seam fixer and leak checks and Unreal Engine's lightmap density view do:

```sh
kiln lightbake level.glb -size 512 -stitch-seams -fix-leaks -leak-overlay out/level-leaks.png -o out/level-lightmap.png -json
```

- `-stitch-seams` finds the edges a smooth surface is cut along into two charts (the same positions in 3D, split vertices included, with vertex normals within about 25 degrees), samples points along each edge in both charts and solves the texels those lookups read by least squares, so both sides return the same lighting, then dilates the gutters again. It matches the texels as written, sRGB-encoded unless `-linear`, since that is the space an 8-bit texture filters in. `-json` gives the seam `edges` and the largest and RMS luminance difference along them before and after.
- `-leaks` checks every texel: one whose hemisphere rays meet back faces more than 10% of the time within `-leak-distance` (10% of the scene's diagonal unless set) samples inside geometry, such as a floor under a wall standing through it; one whose footprint reaches an occluder its chart carries on past straddles it; two charts covering one texel overlap; and a chart below half of `-texels-per-unit` (the area-weighted median of the charts unless set) is under-sampled. `-json` reports them per mesh part and chart under `leaks`.
- `-fix-leaks` moves the sample of each texel inside geometry along its surface out past the nearest back face before shading it, or, when no outside face is near, fills it from the valid texels around it. `-leak-overlay` draws the findings over the lightmap: overlapping magenta, inside red, fixed green, straddling orange, under-sampled blue and stitched seams cyan. Both imply `-leaks`.
- Texels inside geometry, straddling texels and under-sampled charts are warnings (`lightmap-leak`, `lightmap-straddle`, `lightmap-undersampled`); overlapping charts are a `lightmap-uv-overlap` error, so the command exits 1.

`-glb out/level-lit.glb` also writes the model with the UV2 set the bake used and the lightmap embedded, every material pointing at it on `TEXCOORD_1` at intensity 1 through `MOZ_lightmap`, the Mozilla Hubs extension that NSGo Game reads (as it does `EXT_lightmap`), with an `encoding` hint of `srgb`, or `linear` under `-linear`. NSGo Game's scene loader then draws the model with its baked light. Without `-auto-uv2`, every visible mesh must already carry `TEXCOORD_1`. `kiln gltfcheck` reports the extension as `UNSUPPORTED_EXTENSION` and the lightmap texture it alone references as `UNUSED_OBJECT`, both infos.

### Baking high-poly detail to low-poly PBR maps

`kiln bakemaps` projects any high-poly mesh (`*.cad.yaml`, `*.sculpt.yaml`, `*.scene.yaml`, `.glb`, `.gltf`, `.obj`, or `.stl`) onto a low-poly target mesh via a BVH-accelerated cage ray tracer, embedding the baked PBR textures into a `.glb` that keeps the input's skeleton and clips:

```sh
kiln bakemaps bracket.cad.yaml -target-tris 2000 -size 1024 -o out/bracket-baked.glb -json
kiln bakemaps high.glb -low low.glb -maps all -maps-dir out/maps -aa 2 -lods 1.0,0.5,0.25 -o out/lods
```

- Omitting `-low` merges the high-poly assembly at its rest pose, runs QEM decimation (`-target-tris` or `-decimate`, defaulting to 4,000 triangles when the input exceeds 4,000), and packs non-overlapping UV charts for `-size` (power of two `64..4096`, default `1024`); the map is square, unlike `kiln texture -size WxH`, because Kiln packs the charts for a square atlas and a wide map would stretch every texel. A skinned input's skin moves onto the merged mesh, each vertex taking the joint weights of the nearest skinned high-poly triangle as an assembly's `transferSkinFrom` does, so the output keeps the joints, inverse bind matrices and the model's clips; an input with more than one skin fails with `bake-skin-transfer-failed`. Supplying `-low` preserves its hierarchy, skin and clips; add `-unwrap-uv` if it has no UVs.
- Cage rays extrude outward along smoothed welded low-poly normals (`-cage-offset`, default 2% of diagonal) and shoot inward up to `-max-ray-dist` with closest-point fallback, `-aa 1|2|4` supersampling, and a `-margin` of 4 texels around each UV chart, grown from the chart's border or, with `-margin-type adjacent`, taken across UV seams from the face next to it in 3D so filtered and mipmapped seams match.
- `-maps` selects comma-separated maps (default `normal,ao,orm,basecolor`, or `all`): `normal` (glTF `+Y` tangent-space), `object-normal`, `ao` (deterministic cosine-weighted hemisphere ray-traced occlusion with `-ao-samples` and `-ao-distance`), `curvature` (dihedral convexity/concavity centered at 0.5), `height` (signed projection distance normalized to `[0, 1]`), `id` (one flat colour per high-poly material, or per object or UV island with `-id-mode part|island`), `basecolor` (high-poly materials, base-color textures, and `COLOR_0` in sRGB), `orm` (packed R=AO, G=Roughness, B=Metallic shared across `occlusionTexture` and `metallicRoughnessTexture`), `emissive` (the low-poly emissive texture, with emission brighter than 1 carried by its factor) and `opacity` (base color alpha, also written into the base color map's alpha with the high-poly alpha mode). The default adds `emissive` and `opacity` when a high-poly material gives off light or draws alpha.
- High-poly materials are read as the renderer draws them: normal maps bend the projected normals, occlusion maps darken AO, triplanar materials sample by box projection, textures wrap and filter by their samplers, and KTX2 textures decode from their base level. Whatever the maps cannot carry (clearcoat, transmission, custom shaders, add, multiply or screen blending, front-face culling, morph targets, an undecodable KTX2 texture, or an input `-maps` leaves out) is a `bake-input-ignored` warning, and UV charts covering under 30% of the atlas are a `bake-uv-coverage-low` warning.
- `-tile x|y|xy` bakes a tileable texture, the environment-art tile or trim strip workflow: the target is a flat plane, either `-low` (one plane with affine UVs, one UV repeat per tile) or a quad facing `+Y` halfway up the high-poly over `-tile-bounds minX,minZ,maxX,maxZ` (default the high-poly X/Z bounds). The high-poly repeats every tile along the wrapped axes, so detail overhanging one edge bakes onto the opposite edge, rays and AO see the neighbouring tiles, and the wrapped edges of every map join; the cage and inward distances default to the high-poly's reach above and below the plane.
- `-bevel-radius` rounds hard edges in the normal maps without a high-poly bevel, as Blender's Bevel shader node does: each texel averages the face normals a fixed pattern of `-bevel-samples` rays finds within the radius, and `-bevel-sharp-angle` leaves edges flatter than that angle alone. The bevel bends the projected high-poly normal, so it adds to a high-poly bake; with `-low` and no high-poly input, the low-poly mesh bakes against itself.
- `-sets material|udim` bakes a game character's separate texture sets instead of one atlas: one per low-poly material, or one per UDIM tile `kiln uv -udim` or `-udim-by-material` laid out, with that tile's UVs moved into the unit square and a part spanning tiles split per tile, keeping its morph targets and cutting its coarser LOD levels by the same tiles. Each set bakes only its own triangles, writes `<set>_<map>.png` to `-maps-dir`, and gets one low-poly material whose alpha mode and sidedness come from the high-poly materials its texels sample, so blended hair leaves an opaque body opaque; `-set-size body=2048,hair=1024` sizes sets apart from `-size`, and `-json` lists each set's `size`, `alphaMode`, coverage and `mapFiles` under `sets`. With `-lods`, every level draws each part with its set's material and shares the maps baked from level 0.
- `-device` picks where the rays are traced: `cpu` (the default, since the maps ship as game assets) is bit-exact within one `GOARCH`, `gpu` uses the machine's GPU and fails without one, and `auto` takes the GPU when there is one. On the GPU every hit is checked again in double precision on the CPU, which also breaks ties between overlapping or duplicated triangles, so the maps match the CPU's except where single precision makes the GPU miss the closest triangle of a ray grazing it or its edge, and take the one behind it or none: under 0.1% of covered texels, an AO, cavity or thickness texel by about one ray's share. `-preview` renders on the CPU either way.
- `-maps-dir` writes standalone PNGs per baked map, `-lods` writes a decimated LOD chain into one `.glb` sharing the baked atlas ([Game import sidecars](#game-import-sidecars)), and `-preview` renders a studio-lit PBR preview PNG. `-json` reports `highTriangles`, `lowTriangles`, `size`, `maps`, `uvCoverage`, `rayHitRate`, `misses`, `cageOffset`, `maxRayDist`, `lods`, `device` and `deviceFallback`, and output file paths.

### Multiresolution displacement layers

`kiln multires` keeps a high-poly model's detail as a displacement layer over a clean low-poly cage, so one source gives every subdivision level, vector displacement maps and, through `kiln bakemaps`, normal maps that agree:

```sh
kiln multires cage.glb -target sculpt.glb -levels 4 -save out/hero.multires.json -o out/hero.glb -vdm out/hero-vdm.exr -json
kiln multires cage.glb -layer out/hero.multires.json -level 2 -o out/hero-level2.glb
kiln multires cage.glb -from-vdm out/hero-vdm.exr -level 4 -o out/hero-from-map.glb
```

- Each level is one round of Loop subdivision of the displaced level below, as `kiln mesh -subdivide` runs it, plus one offset per vertex, so a level holds only the detail the levels below cannot; level 0 is the cage. `-target` takes anything `kiln bakemaps` reads, sculpts included, and every vertex of a level is projected onto it along its normal with the bake's cage ray: the first front-facing hit from `-cage-offset` outside, searching inward up to `-max-ray-dist`, else the closest point. Both default, per level, to twice the farthest any vertex of that level lies from the target. A level below the finest that brings two vertices within 4e-5 of each other, as when missed rays snap them to the same closest point, is refused, since subdividing would weld them and the levels above would no longer follow the cage's topology.
- `-save` writes the layer as JSON (`format: kiln-multires`, `version: 1`): per visible cage part, its object, vertex and triangle counts and a topology hash, and per level the offset of each welded vertex as base64 little-endian float32 values along its tangent, bitangent and normal (`frame: edge-tangent`, the area-weighted normal and the first edge leaving the vertex made orthogonal to it). `-layer` rebuilds any level byte for byte from the same cage and follows a cage posed or edited without changing its topology; another topology fails, and skinned cages and cages with morph targets are refused.
- `-vdm` bakes the level as a 32-bit float OpenEXR over the cage's UVs, `-vdm-size` texels square; UVs outside 0 to 1 or UV triangles that overlap, mirrored halves or parts sharing one square, are refused, since the map holds one vector per texel: each texel holds the offset from the cage subdivided `-level` times without displacement to the level's surface, interpolated across the UV triangle and grown 4 texels past each chart, whose texels have alpha 1. With `-vdm-space tangent`, the default, R, G and B run along the subdivided cage's MikkTSpace tangent, its bitangent signed by the tangent's handedness, and its normal; with `object` they are the part's own axes. `-from-vdm` displaces the subdivided cage by such a map as a renderer does, moving the vertices split along a UV seam by the mean of their samples so the surface stays closed.
- `-json` reports, per captured level, its welded `vertices`, `triangles`, `rayHits`, `misses` and `maxDisplacement`, `meanError` and `maxError` from its vertices to the target, and `meanTargetError` and `maxTargetError` from the target's triangles to the level, which shrink as the levels resolve the detail; for `-vdm` it reports the map's `coverage` and `meanRoundTripError` and `maxRoundTripError`, how far the cage displaced by the map lands from the level. Every output depends only on the inputs.

### Surface types

`kiln surfacetype` tags each material of a `.glb` with the physical surface engines look up for footsteps, impact effects, decals and friction, in `extras.kiln_surface`.

```sh
kiln surfacetype props.glb -auto -map 'Trim_*=metal' -engine unreal,unity,godot,nsgo -o out/props.glb
```

- The built-in set is `default`, `concrete`, `metal`, `wood`, `dirt`, `grass`, `sand`, `gravel`, `water`, `glass`, `fabric`, `flesh`, `plastic`, `rubber`, `snow`, `ice`, `stone` and `tile`, each with friction, static friction, restitution, density and combine modes; `-types` changes them or adds surfaces with their own keywords (`kiln spec surfacetype` lists a types file's keys).
- `-auto` reads a Kiln preset name in the material name (`brushed-steel`, `oak-wood`), then its words (`Metal_Rail` is metal), then, with low confidence, PBR values: transmission is glass, metallic near 1 metal. What none of them identify is `default`, with a warning. `-map` globs win over all of it, and a tag already in the file is kept.
- Collision nodes take the surface of the render node they were built from: `Crate-convcolonly` and `UCX_Crate_00` that of `Crate`, a drawn collider its own, and one matching no node the model's dominant surface, by triangles. Nodes NSGo Game reads as colliders also get the surface's name, friction and restitution in `extras.collider`, which NSGo Game gives each node's part of a body.
- `-engine unreal` writes an editor script that creates `PhysicalMaterial` assets and assigns them to the imported materials and to the static meshes with `UCX_` collision. Unreal reads surface type names from project settings, so the `SurfaceType` lines at the top of the script go into `DefaultEngine.ini` by hand; each surface keeps its place in the set, so models processed apart agree.
- `-engine unity` writes `.physicMaterial` assets, `godot` `PhysicsMaterial` resources and `nsgo` `*.physics.yaml` files, each with `<model>_surfaces.json` naming every material's and collider's surface. `-scene` sets the model's dominant surface as the `physicsMaterial` of the `body3d` of each object that places it, for the parts of the body that do not come from those nodes.

### Interaction anchors

`kiln interact` reads a prop's triangles for where a character uses it, the smart-object slots game AI walks to, and writes each as a `socket_<kind>_<n>` empty node that `kiln socket` lists, with `<model>.interact.json` beside the model.

```sh
kiln interact bench.glb -height 1.8 -engine unity,unreal,godot -o out/bench.glb
```

- Kinds are `sit` (upward faces 0.38 to 0.55 m up with headroom and leg room, facing away from a backrest; a backless seat seats both long sides), `lean` (a wall unbroken from knee to hip height), `grab` (a handle or lever: a small separate mesh island standing out from a larger body) and `ladder_bottom` and `ladder_top` (three or more evenly stacked rungs; the exit stands on a floor past the top rung when there is one). Each records the `clip` kind to play there (`sit`, `interact`, `climb`), so a `kiln clip` of that kind lines up with it.
- A node's position is the character's root on the floor and its +Z the way the character faces; `contact` is the point on the prop it touches. Every height and clearance scales with `-height`, which the sidecar records, so a prop checked for a child and an adult gives two sets.
- A rerun replaces the anchors of an earlier run and keeps every other socket. Handles fused into the body's mesh are not found, since only their islands set them apart.
- `-engine` writes `<model>.interact.<engine>.json` in each engine's axes and units. Unity and Godot import the empty nodes themselves; Unreal's static mesh import drops them, so `unreal` also writes a script that adds the anchors as static mesh sockets tagged with their kind.
- `-engine nsgo` writes the NSGo Game prefab scene `<model>.interact.scene.yaml`: the model as one object whose `smart_object` component has a slot per anchor, named like its socket, with the kind as its `behavior`, a tag such as `interact.sit` or `interact.ladder.top`, and `params` holding the `clip`, the `contact` point, a sit's `seatHeight` and a grab's or ladder's `handIK` target. Slots are in glTF's Y-up axes: `offset` is X and the height Y, `offsetZ` is Z, `facing` the angle from +X toward +Z, and `contact` and `handIK` are glTF (x, y, z). A 3D game reads them with `sceneformat.ExtractSmartObjects3D` or registers them on a `smart3d.SmartObjects` with `sceneformat.PopulateSmartObjects3D`, which place every slot at its world position and facing wherever the prop is placed; `sceneformat.ExtractSmartObjects` is for 2D scenes.

### Cover and patrol routes

`kiln patrol` finds a level's low and high cover, vantage and choke points and guard patrol loops on its walkable floor, written as JSON with `-o` and as a colour-coded `.glb` with `-debug-mesh`.

```sh
kiln patrol level.glb -o out/level.tactical.json -engine nsgo
```

- `-engine nsgo` writes the NSGo Game 3D scene `<level>.patrol.scene.yaml` beside `-o`, in glTF axes: a `cover_point` object per cover point (`height` `half` or `full`, `facingX` and `facingY` the X and Z of the direction toward the obstacle, `tags` `cover.low` or `cover.high` plus `peek.left`, `peek.right`, `vantage` within 2 m of a vantage point and `choke` within a choke point's width), a `path3d` object per patrol route, closed for a loop, and a `path_agent` guard at its first point that follows it at 1.5 m/s, looping a closed one. The scene's `navMesh` names `<level>.patrol.navmesh.yaml` beside it, the level's navigation mesh as `kiln navmesh -engine nsgo` writes it for the patrol's `-max-slope`, `-agent-height` and `-max-step`, which the game loads into `BuiltScene.NavMesh3D` for the guards to walk.
- As NSGo Game's AI does, the scene's AI objects stand on the ground plane: their `x` and `y` are glTF X and Z, so `ai.TacticalQuery` over `sceneformat.ExtractCoverPoints` answers which cover faces a threat, and a game walks a guard round its loop with `PathAgentMoveTo` to each point's X and Z. The nav region is only the bounds, which keeps a guard on its line-of-sight loop but lets it cut through walls elsewhere; bake a navigation mesh for free movement.

### Cover and patrol routes

`kiln patrol` finds a level's low and high cover, vantage and choke points and guard patrol loops on its walkable floor, written as JSON with `-o` and as a colour-coded `.glb` with `-debug-mesh`.

```sh
kiln patrol level.glb -o out/level.tactical.json
```

- The walkable floor is where an agent can stand: floor sealed inside a wall or pillar is left out, as is a surface off the main floor too narrow for an agent (under about 0.9 m across) such as a wall or pillar top, so cover stands on the floor beside a wall and faces it. A platform reached by steps within `-max-step` joins the floor, and a wider one out of reach, such as a balcony, stays for vantage points.

### Damage states

`kiln damage` turns one intact model into the models a game swaps through as it takes damage, each a whole `.glb` named after its stage, with `damage.json` giving the health at or below which each one shows.

```sh
kiln damage crate.glb -stages 4 -missing 0.25 -engine unity,unreal,godot -out-dir out/crate-damage
```

- Every stage keeps the earlier ones' damage and adds to it: dents deepen (`-dent`, metres on the last stage), scorch and crack decals, the `scorch-halo` and `crack` types of `kiln gen tex decal`, spread (`-decals` on the last stage), and from `-missing-from` (the last two stages by default) pieces of a partial Voronoi fracture, the cells of `kiln destruct`, go missing nearest the `-impact` point first, `-missing` the share gone on the last. The first stage is the input as it was, and a seed gives the same files every run.
- Materials and UVs stay: decals are stamped into a base color texture per material, cuts interpolate every vertex attribute, and holes are closed with the cut faces in a `damage_inner` material (`-holes cap`, coloured by the `-material` preset) or left open (`-holes keep`). A model that encloses no volume, such as one of flat cards, or whose solids cannot be cut is cut by cells of its bounding box with its holes left open, and the output warns.
- Decals need UVs that stay in [0, 1] and do not overlap, since a texel stamped once shows wherever the UVs repeat it; a material without such UVs is left without decals and warned about, so unwrap it first with `kiln uv -project smart`. Dents move vertices, so a model of a few large faces needs `kiln subdiv -scheme simple` before they show.
- Each stage records its dent, decal coverage, the chunks gone by then and the `debris` that goes at it, with mass and centre, where a game spawns falling pieces when it swaps the model in. `-engine` writes `<name>.damage.<engine>.json` with those in the engine's axes and units; for Unreal also a script that imports every stage as a Static Mesh tagged with its stage and health.

### Edge chips

`kiln chip` cuts worn and chipped edges into a model's geometry: it finds the convex edges sharper than `-angle` degrees and subtracts seeded cutters along them with Kiln's CSG, so the damage shows in silhouette and needs no texture.

```sh
kiln chip crate.glb -preset wood -amount 0.6 -protect bottom -max-tris 6000 -seed 3 -o out/crate-chipped.glb
```

- `-preset` picks the cutter: `stone` breaks off angular chunks, `wood` splinters long slivers along the grain (`-grain x|y|z`, `auto` along each edge), `metal` nicks the paint with bevelled notches and leaves shallow dents that keep it. `-amount` is the share of the edge length that gets chipped, `-size` the chip size range in metres (`auto` scales it to the model), `-depth` how deep chips bite relative to their size, `-roughness` how jagged they are and `-noise-freq` how they cluster.
- Only edges turning by `-angle` or more are chipped, rounded and bevelled ones included, and sharper corners get more chips. `-mask` limits them to materials (`material:Paint|Trim`), a custom vertex attribute (`attr:_WEAR`), the vertex colours' luminance (`color`) or a grayscale texture over the first UVs (`texture:wear.png`); `-protect` keeps faces facing a direction (`bottom` by default, `top`, `±x`, `±y`, `±z`), faces of a material (`material:Base`), or `none` free of cuts, so a prop still stands flat.
- Untouched faces keep their UVs, normals, tangents, colours and materials. Chip faces take UVs projected along the face they cut into, kept inside that face's UV island, and go into a `<material>_chip` material tinted toward the fresh colour underneath (`-chip-color #rrggbb` sets it, `none` keeps the face's own material). Every vertex carries the `-mask-attr` attribute (`_DAMAGE`), 1 on chip faces and 0 elsewhere, for a shader to dirty them.
- A drawable that closes a solid stays watertight; open, non-manifold or inward-wound ones are skipped with the reason. Skinned and morphed models are refused, and LODs are dropped, since their triangles no longer match: rebuild them with `kiln lodgen`. `-max-tris` drops the lowest-priority chips until the result fits, and `-json` reports the chips, their shapes, the triangles before and after and whether the result is still watertight.

### Physics props

`kiln physprop` gives a prop's moving parts their runtime physics: each body's mass, centre of mass and inertia, and the hinges, sliders and fixed joints that hold doors, lids, drawers, drawbridges and signs to their frames, written into the `.glb` as [`KHR_physics_rigid_bodies`](https://github.com/KhronosGroup/glTF/pull/2424) with `<model>.physprop.json` beside it.

```sh
kiln physprop gate.glb -joint hinge:Door,to=Frame,axis=auto,limits=0,110 -mass Door=25 -engine unity,unreal,godot,nsgo -o out/gate.glb
```

- Mass is volume times density: a material tagged by `kiln surfacetype` weighs its surface's density, the rest `-density`, and `-mass` sets a body's total instead. Parts that each close a solid weigh apart; open geometry falls back to its convex hull, with a warning.
- The bodies are the jointed nodes, or with no joints every top-most node that draws a mesh; `-bodies` names them. A joint's `to` node that is no body becomes a static mesh collider, and no `to` holds the body to the world.
- `axis=auto` reads a hinge from the node's bounding box: an upright slab at least as tall as wide is a door, hinged on the vertical edge away from its handle; a wider one is a sign hanging from its top edge; a flat one is a lid or trapdoor hinged on its back (-Z) edge. Positive angles open it, toward +Z or upward, and `confidence` is low for a door with no handle to tell its sides apart.
- Each joint adds `<joint>_frame` and `<joint>_attach` nodes at the pivot with their X axis along the joint; colliders use their node's mesh, as a convex hull for bodies, so `KHR_implicit_shapes` is not needed. A model that already has the extension is refused.
- `-engine unity` writes an editor script adding `Rigidbody`, `HingeJoint`, `ConfigurableJoint` and `FixedJoint` components, `unreal` a script setting mass overrides and placing `PhysicsConstraintActor`s, and `godot` a `.tscn` of `RigidBody3D` and joint nodes that move the imported nodes. Each sidecar's `manual` lists what its engine cannot take.
- `-engine nsgo` writes `<model>.physprop.scene.yaml`, an NSGo Game prefab, instead of a sidecar: each body is an object drawing its node (`modelNode`) with a dynamic `body3d` of its mass and its surface's `<surface>.physics.yaml` physics material, colliding as its meshes' convex hulls or as its `kiln collision` nodes; each static node is a static `trimesh`; and each joint a `joint3d` at its pivot, its limits in radians and its motor and spring as joint3d's motor and drive, anchoring its body to the world or to a static node it then stops colliding with. Each body carries kiln's centre of mass and principal inertia, and each physics material its static friction and combine modes. The prefab names the model and materials from its own directory, which NSGo Game reads from the project root, so keep it there.
- With `-buoyancy` it adds a `trigger3d` water volume under each body, its surface at the body's waterline, with the `-fluid-density` and a fluid drag of 2 per second that settles it. `-json`'s `nsgo.notes` lists each value the prefab only approximates or drops: a body's other surfaces; a motor's gain; and the pontoons and metacentric heights, since NSGo Game's water lifts a body at its centre of mass by the share of its bounds under water, with the waterline when that moves where the body floats.
- A joint's `break=force[,torque]` (N and N·m) breaks it past that reaction: NSGo Game and Unity apply it, and the Unreal and Godot sidecars' `manual` say how to.
- `-buoyancy` floats each body upright in still water of `-fluid-density` (1000 fresh, 1025 sea): the waterline where the water it displaces weighs its mass, its draft and freeboard, or that it sinks, the centre of buoyancy and the metacentric height (GM) for rolling about the waterplane's long axis and pitching about its short one, stable when both are positive. A ship's heel and trim are left out: it floats as modelled.
- Its `-pontoons` (4 to 8 by the waterplane's length over width by default) split the hull below the waterline into a grid, each at its cell's centre of buoyancy with that cell's share of the force, as Unreal Water's `BuoyancyComponent` pontoons and Unity float points take them. They are added under the body in the `.glb` as `<body>_pontoon<n>` nodes with their radius in their extras and listed in every sidecar; the engine files leave applying them to the engine's water, as `manual` says.

### Flags as NSGo Game cloth

`kiln gen mesh flag -style banner -engine nsgo -o out/banner.glb` also writes `out/banner.cloth.scene.yaml`, an NSGo Game scene that draws the `.glb` as object `flag` and simulates its cloth node as a `cloth3d` mesh cloth (`mesh: flag/flag_cloth`), so a banner's fork, a standard's point and a pennant's triangle move as their own shape. The `.glb` gets a `_MAX_DISTANCE` vertex attribute on the cloth, 0 along the edge it hangs from, which the cloth reads as `maxDistanceAttribute` to pin that edge.

- A flagpole flag or pennant is pinned along its hoist and flies out from the pole in air moving at 3 + 9 × `-wave` m/s along +X with a quarter of that across its face; a banner, tapestry or standard is pinned along its rod and blown through its face (+Z) at 10 × `-wave` m/s, so at `-wave 0` it hangs still. The cloth takes the wind with `drag: 1` and `lift: 0.3` and gusts of up to half the wind's speed per axis from a fixed `seed`, so it keeps fluttering and two runs move alike.
- Mass is the cloth's area times 0.2 kg/m² for flags and pennants, 0.35 for banners and standards and 0.8 for tapestries, whose bending compliance is also lower (0.02, 0.01 and 0.004). Damping rises with the cloth's weight, from 0.05 per second for flags and pennants through 0.1 for banners and 0.2 for standards to 0.3 for tapestries, and gusts come at 1.5 Hz for flags and pennants, 1 Hz for banners and standards and 0.5 Hz for tapestries.
- The cloth starts from the `.glb`'s rest shape, and its bending holds the `-wave` ripple and droop as the cloth's natural folds; `-json`'s `nsgo.notes` says so.

### Impact events

`kiln rigidbody -contact-events` adds a `contact` event to the baked clip each time an active body strikes another body or the ground, so a baked collapse plays its impact sounds and debris effects on cue.

```sh
kiln rigidbody shards.glb -ground -ground-surface concrete -contact-events -events-sidecar unity -o out/collapse.glb
```

- An event's payload is the surface pair (`wood|concrete`) and its float the approach speed in m/s, the two things a sound bank picks by, and Unity receives those two. Its data adds both bodies, the impulse, the contact point and the normal for Unreal, Godot and `kiln clip events`.
- A body's surface is a bodies rule's `surface` (`kiln spec rigidbody` lists a bodies file's keys), else the `kiln surfacetype` tag most of its triangles carry, else `default`.
- Only begins at `-contact-min-speed` or faster count, so bodies resting or settling stay quiet. A pair's begins within `-contact-window` of its last one fold into that event, which keeps the hardest speed, so a rattling or bouncing shard fires once. A frame keeps its fastest `-contact-max-per-frame` new events. The `-json` report lists every event with what each rule left out.

### Game import sidecars

Kiln writes NSGo Game's import sidecar (`<file>.import.yaml`) beside the files a game imports, through NSGo Game's `importsettings`, keeping what is already in it.

- `kiln mesh -lods` and `kiln bakemaps -lods` write one `.glb` holding every level; the levels share one copy of the materials and textures. The sidecar gives each level a `minScreenRatio`, a share of the viewport height, NSGo Game's defaults for that many levels, and a later run with as many levels keeps thresholds edited there. The ratios must decrease. `-json` reports `importSidecar`, `lodNodes` and each level's `triangles`, `keptTriangles`, `deviation` and `minScreenRatio`.
- `kiln lodgen` shares each level's triangles among the model's parts by error: every part is decimated to the same distance from its source, the smallest that meets the level's ratio, so hundreds of small studs give up theirs before the four legs of a stand lose their thickness; a level where one ratio for every part lies clearly closer to the source keeps that instead. Parts are split by material, so a thin piece merged into the material of a dense one competes with it inside one part.
- `kiln lodgen -material-lod 2:1024` gives every level from LOD2 on one material drawing one atlas set (base color and normal, plus ORM and emissive where LOD0 has them), baked from LOD0's surface onto the level's own unwrap as `kiln atlas -mode rebake` bakes, so a distant level draws one material and its normal atlas keeps the relief the decimation removed. Each later level's atlas is half as wide unless the spec names it, as in `2:1024,3:256`. `-json` and `lods.json` report each level's `materials`, `textures` and `textureBytes` (uncompressed RGBA8 with mips). The merged levels draw opaque, so start them past any level where cut-out or blended materials still show.
- `kiln lodgen -pixel-pop 40` sets each level's `screenSize` from how much it visibly pops instead of from its surface deviation, as Simplygon's pixel-error screen sizes do. It renders each level against the one before it, clay-shaded on the CPU, from `-pixel-views` turntable views (3) at `-pixel-steps` screen sizes (7, from 1/64 of a 1080-pixel screen to all of it), and the level switches at the largest size where fewer than 40 pixels change in every view, always below the level before it. `-json` and `lods.json` keep the deviation's size as `deviationScreenSize` beside the measured `pixelScreenSize` and the changed pixels at each size (`pixelErrors`); `pixelLimited` marks a level that pops more even at the smallest size.
- `-lod-layout msft` makes the coarser levels [`MSFT_lod`](https://github.com/KhronosGroup/glTF/tree/main/extensions/2.0/Vendor/MSFT_lod) alternates kept out of the scene, with `extras.MSFT_screencoverage` holding the thresholds, so importers without LOD support draw the finest level alone. NSGo Game reads it on every node, switching at the sidecar's thresholds. `-lod-layout siblings` leaves each level in the scene as a `<node>_LOD<n>` node, which NSGo Game pairs on every node and other importers draw stacked. Face decals and face parts are never decimated, `keptTriangles` counting them, and every level shares their one mesh; they become children of the body's levels under `MSFT_lod`, so they switch with it, and NSGo Game draws them over every level of the body. The default, `auto`, writes `MSFT_lod`. A node whose name is missing or shared with another keeps one level (`lod-skipped`).
- `-lod-shapes N` keeps morph targets on the N finest levels only, except on face decals and face parts, which keep theirs on every level, so a painted face blinks and speaks at any distance while the body's jaw stays still.
- A coarser level that would draw nothing, such as a part folded away until a shape the level no longer carries opens it, is left out, and the node draws nothing from that level on.
- `.obj`, `.stl`, `.3mf`, `.step`, `.usda` and `.usdz` outputs of `kiln mesh -lods`, which the engine does not load as levels, are one file per level, with `lods.json` naming each relative to itself.
- `kiln sprite` gives an untrimmed sheet `image.slice` for its rendered cells and `image.pivot` with each one's ground anchor; `-pixel-art` also sets `image.filter: nearest`.
- `kiln assets get` credits every file it downloads ([Licences](assets.md#licences)).
- `kiln audiopack`, `kiln sfx` and `kiln music` with `-import-sidecar nsgo` give every WAV they write, sprites, stems and stingers included, the audio section as NSGo Game decodes the file: its `rate` and `channels`, the `smpl` loop as `loop` in its own sample frames, and `format: wav` for a looping file, since a game audio target refuses to convert a loop to AAC or MP3, which carry none. When the command set the level (`-lufs`, or `audiopack -true-peak`), `peakDB` is the file's sample peak, rounded down to 0.001 dB, so the target normalizing to it keeps Kiln's loudness. Kiln measures integrated LUFS, K-weighted and gated, which no fixed offset turns into the plain RMS that `rmsDB` means, so it never writes `rmsDB` and clears one already there when it writes `peakDB`. A rerun replaces these fields and keeps the rest of the sidecar, such as a `bitrate` or a credit.
- `kiln texsettings` sets each texture of a `.glb` up by the material slots that sample it: base color and emissive import as sRGB color, normal maps as linear normal maps, every other map as linear data, and a texture a blended or masked material samples keeps its alpha (`-targets desktop=bc1` becomes `bc3` for it). Embedded textures are unpacked to `<model>_textures` first, as `kiln glbtex` does. A texture sampled in two roles is reported as a conflict and set up as color when one role is color, as NSGo Game's model packer encodes it.
- `-engine nsgo` writes the image section of the sidecar, with each target's formats under `image.targets` for its platforms. `-engine unity`, `unreal` and `godot` write `<tex>.meta` (keeping the guid of one already there), `<model>_texsettings.py` for the editor's Python console, and `<tex>.import`. Unity and Godot take BC5 or RGTC for normal maps; NSGo Game has no such format. Unreal and Godot cannot vary the size per platform, and the notes in the output say what each engine leaves out. `-preview` encodes every texture in every target format with NSGo Game's KTX2 encoder and reports the PSNR of the result.
- Terrain splat layers and decal or prop variants that one material picks between belong in a 2D texture array, whose slices mip separately and so never bleed as an atlas does. `kiln texarray -in 'layer*.png' -o layers.png -engine unity,godot` stacks same-size layers, in the order given, into the sliced sheet both engines cut into slices row by row (`-layout columns`, `rows` or `grid`), and writes a `.meta` with Texture Shape 2D Array and its columns and rows and a `.import` for Godot's `Texture2DArray` importer; `-engine unreal` writes a script that builds a `Texture2DArray` from the imported layer textures, and `kiln texsettings -shape array:4x2` sets up a sheet made elsewhere. NSGo Game has no texture arrays, so `.ktx2` output is refused and its sidecar imports the sheet as one texture. `kiln terrain -engine ... -layer-array` adds the biome layers' albedo, normal and ORM sheets, slice i for weight channel i.
- `kiln texmip -role color|normal|mask|data -dds tex.dds -o tex.ktx2` writes the mip chain block-compressed for a game engine: on `-target desktop` color as sRGB BC7, normal maps as BC5, single-channel masks as BC4 and other data as linear BC7, in DDS (DX10 header except for linear BC1 and BC3) or KTX2; on `-target mobile` ASTC 4x4, EAC RG11 and EAC R11, in KTX2 only. `-format` picks any of BC1, BC3, BC4, BC5, BC7, ETC2, ETC2 RGBA, EAC R11, EAC RG11 and ASTC 4x4 instead, and the report gives each level's PSNR per stored channel against the uncompressed level, with `minPSNR` the worst channel of the first. The BC7 and ASTC encoders are NSGo Game's single-mode ones (BC7 mode 6, one ASTC partition), which suit smooth color better than unrelated channels that vary in different directions.
- Shiny normal-mapped surfaces shimmer at a distance because mip levels average the bumps flat. `kiln texmip -in orm.png -roughness-from-normal normal.png -o orm.ktx2` raises each level's roughness by the variance of the normal map under it (Toksvig's estimate added to GGX α², leaving mip 0 alone), `kiln export -texture-format ktx2 -specular-aa` does it for every material whose metallic-roughness and normal maps share UVs, and `kiln texsettings -specular-aa` turns on Godot's and Unreal's import-time equivalents instead.
- `kiln material -engine unity-urp,unity-hdrp,godot,unreal model.glb` writes each glTF material as the engine's own asset, so nothing a glTF importer drops (packed masks, clear coat, alpha clipping, emission) has to be rebuilt by hand: a URP Lit, Complex Lit or Unlit and an HDRP Lit or Unlit `.mat` referencing its textures by the guids of the `.meta` files `texsettings` writes, a Godot `StandardMaterial3D` `.tres`, and an Unreal editor script that imports the textures and creates Material Instances of the glTF importer's own parents. Textures land in `textures/`, with the maps each engine reads from other channels (Unity's metallic-smoothness and mask maps, clear coat and thickness maps) packed beside them, and `materials.json` records which asset uses which file. The notes in the output list what an engine cannot express, such as transmission in URP or a clear coat normal map; texture transforms are not applied.
- A `.usda` or `.usdz` names each `Material` prim, with the map files and `GeomSubset` that follow it, after its glTF material: characters a prim name cannot hold become `_`, a leading digit gains a `_`, and repeated names take `_1`, `_2`, ... in material order. Unnamed materials are `material_<n>`.
- For renderers that read MaterialX, such as Houdini and Omniverse, `material -engine mtlx` writes each material as `mtlx/<material>.mtlx`, and `kiln export -usd-material materialx` (or `both`, which keeps the UsdPreviewSurface as the fallback) writes the same network into a `.usda` or `.usdz`. `-mtlx-shader` picks OpenPBR, the default, or Autodesk Standard Surface.
- `material -engine nsgo` writes each material as an NSGo Game material file, `nsgo/<material>.material.yaml`, for what a game draws beyond the `.glb`, such as a toon look or a per-object override: the factors, emissive strength, alpha mode and cutoff, double-sidedness, unlit, clear coat, transmission, IOR, sheen, anisotropy and diffuse transmission (as subsurface), with the base colour, normal, emission, clear coat, transmission, sheen and an occlusion-roughness-metallic map (packed into `textures/` when the occlusion is apart or below full strength), each map clamping or repeating as its glTF sampler does, and a toon look in the extras as `shading: toon` with its bands, threshold, shadow colour, highlight, rim and rim colour, face shadow map and outline, so the file draws as Kiln draws the model; with `-toon` the other materials take the toon pack's bands and outline. glTF has no height slot, so `-height-map 'Brick*=bricks_height.png'` gives materials by name a parallax height map (a PNG or JPEG, white at the surface, such as `kiln texture`'s `height`), written as `heightMap` with its depth, `-height-depth` metres (default 0.02), in the texture repeats NSGo Game measures it in, from the metres a repeat spans on the model, and one march layer per texel of that depth; NSGo Game draws no parallax on toon, unlit or transmissive materials, so those go without it. Texture paths start at the project root, the nearest directory above `-out-dir` holding `game.yaml`, else `-out-dir` itself. A model's import settings map each of its glTF materials to a file with `model.materials`; a scene object uses one with `material:`, which replaces every material of its model, or with `materialOverlay: true` lays the file's shading, toon, outline and rim over the model's own materials. The notes list what the file cannot hold: a clear coat normal map, an anisotropy map, a specular lobe, volume, a toon look's ramp, maps on another UV set, textures that transform differently and mirrored repeats.
- Skin, eyes and hair need shading models glTF has no field for. A material's role comes from `-shading-map 'Body*=skin,Eye*=eye,Lash*=hair,Teeth=none'`, then an `extras.kiln_shading` tag (which `kiln matswap -library skin|eye|hair` writes), then a role word in its name (`skin`, `eye`, `iris`, `cornea`, `hair`, `brow`, `lash`, ...; hair before eye, so `Eye_Lash` is hair), then diffuse transmission through a volume, which reads as skin. Skin becomes an HDRP Lit subsurface material with a diffusion profile asset beside it, an Unreal Subsurface Profile, Godot subsurface scattering in skin mode and MaterialX subsurface, scattering each channel as far as its volume's attenuation says or as far as human skin does (Jensen et al. 2001: 3.67, 1.37 and 0.68 mm); eyes take HDRP's Eye graph, Unreal's Eye shading model and a cornea coat (IOR 1.376) elsewhere; hair takes HDRP's Hair graph with Marschner's highlight shifts, Unreal's Hair shading model, Godot anisotropy and MaterialX anisotropy with fuzz. URP has none of these. The notes say what is left by hand, such as adding the diffusion profile to HDRP's Diffusion Profile List and Godot's global scattering scale. Materials without a role export as before.
- `kiln export -level unity,unreal,godot,nsgo scene.yaml -out-dir lvl/` writes a scene as an engine level: each distinct prototype (a model, node or mesh, or a primitive, with its material) once as a `.glb` at its origin, with its import settings only when it has animation clips or a skin (a static prop's hold nothing the engines' defaults lack), and per engine what places it with the scene's groups, lights and colliders: a Godot `.tscn` instancing the `.glb` files, an NSGo Game scene, and for Unity and Unreal a placement JSON with an editor script (Unity's under Tools > Kiln > Build Level) that builds the level in the open scene, Unreal drawing a prototype placed more than `-instance-threshold` times (8) from one Hierarchical Instanced Static Mesh component and filing groups as Outliner folders. An object's `particles3d` emitter goes along as `kiln emitter -engine` writes one (see [Particle emitters in engines](#particle-emitters-in-engines)): a `<object>.particles.tscn` instanced under its node in Godot, a prefab Tools > Kiln > Build Particles builds and Build Level then places in Unity, and the emitter file itself on the object in NSGo Game, with its base colour texture as `<object>.particles.png`; Unreal and USD carry none. The report lists what each engine leaves out, such as an area light in Godot. `-level usd` writes `<name>.level.usda`, which pulls each prototype's own `<prototype>.usda` in by reference, instanceable where the prototype is placed more than once, so a USD stage shares one copy of its geometry; it carries no lights or colliders.
- `-data-layers night=group:night:loaded,ruins=layer:ruins:unloaded` on `export -level nsgo` puts level objects into NSGo Game data layers, the groups a game unloads, loads or activates at run time with `BuiltScene.SetDataLayer`, as Unreal's World Partition data layers or Godot's toggled groups switch night props, a quest stage or a destroyed town. Each comma-separated rule is `layer=matcher:value[:state]`: `group:<group>` takes the objects in that group, `id:<glob>` the objects whose level ID (the scene's ID with characters other than letters, digits, `_` and `-` replaced by `_`) matches a glob such as `ruin_*`, and `layer:<scene layer>` the top-level objects of that layer. The state is `unloaded` (not instanced), `loaded` (instanced but neither drawn nor simulated), `active` (the default) or `editor`, an editor-only layer NSGo Game's partitioned builds leave out; several rules may fill one layer, but not with different states. An object joins with its subtree, so a child under an object already in the layer is not listed again. The scene's own `dataLayers` and memberships go along, and a rule may not name one of them. A rule that matches nothing is `level-data-layer-empty`, and an object a rule puts in a second layer, where it exists only while both allow it, is `level-data-layer-overlap`; the report lists each layer's state and objects. NSGo Game's 3D scene builder honours the layers too and switches them with `Built.SetDataLayer`.
- `-partition 64,load=2,unload=3,far=256,max=200,always=group:managers` on `export -level nsgo` streams the level as NSGo Game World Partition cells, as Unreal's World Partition and Unity's scene streaming do: it writes the scene's `partition` block on the XZ plane, with `load` and `unload` radii in cells (1 and load+1 by default; unload must exceed load, so a player on a cell edge does not load and unload a cell every frame), a coarse `far` grid (four cells by default, `far=0` for none, with its own `farload` and `farunload`) and `maxObjectsPerCell` from `max`. Each top-level object, with its subtree, gets `grid: far` or `alwaysLoaded`: an object an `always=` option names (`group:<group>`, `id:<glob>` or `layer:<layer>`, repeatable), a directional light, an object with nothing placed in the world (a gameplay manager) and an object whose XZ bounds exceed the far cell stay loaded; a `kiln hlod` proxy and an object larger than a default cell go in the far grid; the rest stream in the default grid. The cells are the ones NSGo Game's own partitioner makes when `game release` runs, so the report lists each cell's objects and the estimated GPU memory of its distinct models (the geometry and mipmapped texture sizes `kiln check -max-vram-mb` holds a model to), what stays loaded, and the peak with one source at any cell; a cell over `max` is `level-partition-cell-objects` and one over `-cell-budget 48MiB` is `level-partition-cell-budget`. `<name>.partition.png` draws the level from above with the cell grid, each cell's object count and the cells loaded (green), kept to the unload radius (amber) and loaded in the far grid (blue) around `source=<x>:<z>`, or the level's middle. `kiln partition -engine nsgo -chunk-size 64 -stream load=2,far=256 scene.yaml` writes the same level into `out/<name>-partition`. NSGo Game sizes each model object by the geometry its model draws when it partitions the scene, as game release does, so the reported cells are the ones the game streams.
- `-unitypackage out/yard.unitypackage` on `export -level unity`, `material -engine unity-urp|unity-hdrp`, `uikit`, `surfacetype`, `physprop`, `rig2d`, `pathexport`, `texsettings`, `texarray`, `spritephysics`, `cardfit`, `spawns`, `navmesh`, `acoustics`, `emitter` and `meshboundsfix -anim` with `-engine unity`, and `collision -ragdoll -engine unity`, also packs the Unity files into one package for Assets > Import Package, under `-unity-root` (default `Assets/Kiln/<name>`) in the folders they were written to; an editor script without an `#if UNITY_EDITOR` guard goes in an `Editor` folder, which Unity leaves out of player builds. An asset keeps the guid of the `.meta` Kiln wrote beside it, so the materials still find their textures; the others get a guid derived from their project path, so importing a re-export updates them in place, and a `.meta` naming Unity's importer for the extension (a `.glb` none, so the installed glTF importer takes it). The loose files are written as before, and two runs write the same bytes.
- `kiln export -usd-variants` composes a `.usda` or `.usdz` instead of flattening it. The `KHR_materials_variants` of the scene's models, as `kiln matswap -variant` writes them, become the root prim's `materialVariant` variant set: a `default` variant binds the model's own materials and each variant binds its materials on the faces it switches, which then carry no binding outside the set, where it would be the stronger opinion. Rigid meshes with LOD chains, `<node>_LOD<n>` nodes or `MSFT_lod` alternates, are defined only inside a `lod` variant set (`LOD0` the finest), so both sets select independently on a referencing prim. `-usd-layers geometry,materials` splits the stage into sublayers beside it, `<stem>.geometry.usda` and `<stem>.materials.usda`, each defining its prims once under an `over` of the root; with `-level usd` it also splits each prototype's layer, and `placements` moves the level's placements into `<name>.level.placements.usda`. Without these flags the output is unchanged.

- `kiln cardfit` cuts alpha overdraw: for a sheet (`-grid` or `-frames`) it fits each frame, or with `-union` all of them, a convex polygon of at most `-verts` 4, 6 or 8 vertices around the dilated opaque pixels, never larger than the trimmed rectangle unless dilation needs it, and `-engine` adds a TexturePacker polygon sheet, a Godot `Polygon2D` scene, an NSGo Game scene of `polygon2d` cards in a grid (points about each frame's untrimmed centre, `uv` in pixels of the sheet, which is copied beside the scene), a Unity `Sprite.OverrideGeometry` script, or an Unreal script that sets up a SubUV Animation asset with the same grid, vertex count and threshold, from which Unreal computes its own cutout. For a `.glb` it re-cuts each alpha-tested or blended quad card to the polygon of its UV rectangle, keeping every texel where it was, and reports the cards' area before and after.

### Toon shaders in engines

`kiln import -look toon` previews NSGo Game's cel shading; `kiln gen tex shader -type pack -o toon/ -engine godot,unity-urp,unreal,nsgo` writes shaders that draw it in those engines from the pack's `toon_ramp.png` and `rim_lut.png`, one directory per engine. N·L is remapped so the band edges fall where NSGo Game puts them and read from the ramp, a shadow map's edge is softened as NSGo Game softens it, and the highlight is stepped the same way. The rim comes from the rim LUT rather than NSGo Game's fixed white rim, and the outline is NSGo Game's inverted hull, `-outline-width` pixels wide at the render target's height. Every engine names the material parameters as `shader_pack.json`'s `parameters` does (`kiln_bands`, `kiln_threshold`, `kiln_outline_width`, ...), so values carry across engines unchanged.

- Godot 4: `kiln_toon.gdshader` bands each light in `light()`, every directional light as the key light, and `kiln_toon.tres` is a ready material with `kiln_toon_outline.gdshader` as its next pass.
- Unity URP 14 and later: `KilnToon.shader` (`Kiln/Toon`) bands the main light and adds the additional lights above the ramp's shadow colour, with the outline, shadow caster and depth passes in the same shader; create the material in the editor and assign the two textures.
- Unreal Engine 5: `kiln_toon.py` builds `M_KilnToon` and `M_KilnToonOutline` from Custom expressions. A material graph cannot read the scene's lights, so `M_KilnToon` is Unlit and shades one key light from `kiln_light_direction`, `kiln_light_color` and `kiln_ambient_color`, which the scene's light has to drive, without shadows. Unreal usually draws outlines in post-process from depth and normals; here the outline is the inverted hull, drawn as the mesh's Overlay Material.
- NSGo Game: `kiln_toon.wgsl` is a custom WGSL material shader, and `kiln_toon`, `kiln_matcap` and `kiln_hatch.material.yaml` draw it in its three styles, `kiln_style` 0, 1 and 2: the toon shading above, the pack's `matcap.png` read at the view-space normal, and hatching that blends the four tones of `tam.png` by the light reaching the surface, tiled `kiln_hatch_tiling` times across the UVs. The materials name the shader and the textures from the project root, the nearest directory at or above the pack holding `game.yaml`. NSGo Game gives a custom shader the scene's lit colour but not its lights' directions, which the toon ramp steps ([nsgo-game#4242](https://github.com/nsgo-dev/nsgo-game/issues/4242)), so it shades one key light from `kiln_light_direction` (world space), `kiln_light_color` and `kiln_ambient_color`, without shadows; it draws one pass, so there is no outline, and `kiln_white.png` stands in for `kiln_base_texture` until you point it at a base colour map.

`kiln material -engine godot,unity-urp,unreal,nsgo -toon model.glb` writes each glTF material as a material of these shaders, with its base colour, base colour texture and alpha cutoff, and the bands, edge, specular, rim and outline of a toon look in its extras (as `kiln mesh -toon` writes them). `-toon-pack dir` takes the ramp, rim LUT and parameters from a pack, otherwise the default pack's are used. All materials share one ramp, so a look's own shadow colour is not drawn, and blended or double-sided materials come out opaque and one-sided; the notes list each case. The `nsgo` target writes NSGo Game toon materials instead, which draw the bands, shadow colour and outline themselves but no ramp colours or rim LUT: NSGo Game's rim is a white ring round the whole silhouette whatever the light, so a material without a look gets the rim strength that draws closest to the pack's rim on a lit sphere, next to none (0.01) for the default pack's thin lit-side line.

### Shader masks in engines

glTF viewers and engines multiply `COLOR_0` into the base colour, so generators that bake a mask for a game shader write it to an underscore-prefixed four-float vertex attribute instead, which loaders that do not know it ignore; `-json` names it in `stats.maskAttribute`. LODs and subdivided copies of these meshes keep the mask.

- `kiln gen mesh waterbody` writes `_WATER_MASK` on every part: R foam, G depth from 0 shallow to 1 deep, B flow speed and A edge fade on the water, and R 0, G depth below the surface, B wetness and A 1 on the riverbed or basin. The flow direction stays in `TEXCOORD_1`.
- `kiln gen mesh water` writes `_WAVE_MASK`: R the height across the mesh from 0 to 1, G the Jacobian foam and crest mask, B the slope and A 1.
- `kiln gen mesh cloud` writes `_CLOUD_MASK`: R the sun-lit height from 0 at the underside to 1 at the top, G the core-to-rim thickness, B the per-lobe phase and A the soft edge fade. Alpha-blended parts, cirrus ribbons and the storm glow, also keep a white `COLOR_0` whose alpha is that fade, so their edges stay soft in any viewer.
- Wind, cloth-pin and moss masks stay in `COLOR_0`, where foliage and cloth shaders read them, so generators write them only on request and otherwise come out in their material colours. `-wind-colors` writes the wind weights of `kiln gen mesh tree`, `grass`, `bush`, `billboard`, `flag` and `cable` (R sway, 0 at the anchors to 1 mid-span, G the position along the span and B the phase), of the cloth of `kiln gen mesh sign -type war-banner`, and, in blue alone, the drift phase of `kiln gen mesh weather -type snow-drift` and `falling-leaves`. `-moss-vcolor` writes the moss, crevice and height mask of `kiln gen mesh rock` and the moss, dirt, wear and occlusion mask of `kiln gen kit ruins`, whose `-moss` sets its strength.
- `kiln gen mesh armor -piece cape -wind-colors` writes the cape's pin weight, 0 at the shoulders to 1 at the hem, in R, G and B, which `kiln clothsim cape.glb -pin vcolor` reads; a cape made without it needs another `-pin` mode. `kiln foliage` and `kiln vcolor -r height -g radial -b random` write wind weights onto any model.

### Game fur

`kiln fur` grooms fur over a model, or with `-object` over one object of a scene, as games draw it: shell fur, the stack of alpha-tested layers Viva Piñata, Ghost of Tsushima and the Unity and Unreal shell fur assets use, and NSGo Game's strand fur from the same grooming.

```sh
kiln fur critter.glb -o out/critter-fur.glb -shells 24 -length 0.04 -density 4 -gravity 0.3 -comb 0,0,0.5
kiln fur critter.glb -format nsgo -o game/critter.scene.yaml -length 0.04 -density 4 -lod-distance 8
kiln fur zoo.scene.yaml -object cat -format nsgo -length-map cat-length.png -density-map vertex.r
```

- The `.glb` holds the base, opaque in `-root-color`, and `-shells` (1-64, default 16) copies of the mesh pushed out along its welded smooth normals up to `-length` metres, each bending further along `-comb` (its part along the surface, its length the lean as a share of `-length`) and down by `-gravity` with the square of its height. Each shell has its own `MASK` material, double-sided, coloured from `-root-color` to `-tip-color` and darkened toward the roots, over its own strand mask: one strand a cell, `-tex-size` (256) pixels with a strand every 8, seeded by `-seed` and tiling seamlessly. Every strand tapers from `-width` (0.8 of the distance between strands) to `-tip-width` and stops at its own height, shortened by up to `-length-variation`, so outer shells show fewer, thinner strands. The masks repeat over the UVs `-density` strands per square centimetre apart; a model without UVs is projected onto a sphere, which seams where U wraps. They carry no mips, which would average the thin strands under the cutoff and leave distant fur bald. `-hair-mask` also writes each vertex's shell height h (0 at the base, 1 at the outer shell), taper 1-h and root occlusion 0.25+0.75h in a `_HAIR_MASK` attribute for a custom shell shader.
- `-density-map` and `-length-map` take a PNG or JPEG sampled at the UVs, or a vertex colour channel such as `vertex.r`; dark is sparse or short. Length scales each vertex's shells; density goes into the shells' `COLOR_0` alpha, with each strand's alpha its rank against it and the cutoff 0.1.
- `-json` reports the triangles, the base's plus each shell's, against `-budget` (100000), warning `fur-over-budget` over it, and each mask's `coverage`.
- `-format nsgo` writes a scene whose object carries the model with a `fur` of `-density` times its area strands (at most NSGo Game's 200000, warning `fur-count-clamped`), the same length, widths, colours, seed and `-comb` (in the object's space), and `-gravity` as `droop`. The object ends at `-lod-distance` (10 m) and a `_fur_shells` object, the shells `.glb` whose base stands in for the mesh, begins there, each fading over a tenth of it; `-lod-distance 0` writes the strands alone. A scene object's shells are its child, groomed in its space, in a new scene beside the input (default `<name>-fur.scene.yaml`). Strand fur reads its masks from one image channel at a path from the project root or from a linear vertex channel, not as Kiln reads them, so `-density-map` and `-length-map` warn `fur-unmapped` there.

### Pivot Painter textures

`kiln foliage tree.glb -pivot-painter` writes Unreal Pivot Painter 2 data so a wind shader can bend a tree hierarchy by hierarchy: `tree-foliage-pivot-pos.exr`, `tree-foliage-xvector.exr` and, in the `.glb`, each vertex's element in `TEXCOORD_1` (Unreal's UV1). It needs a `.glb` output and replaces `-bake-pivot`, which uses the same channel.

- An element is one connected piece of the mesh. Pieces whose lowest point is the model's lowest point are roots; every other piece hangs from the piece whose surface it comes nearest, and on a tie from the deeper one, so a leaf touching both trunk and branch belongs to the branch. The tree has at most four levels; a piece that would sit deeper hangs from the nearest piece on the first three.
- A root's pivot is the centre of its lowest vertices; any other piece's pivot is the centre of its vertices nearest its parent: a branch's base, a leaf's stem edge. The X axis is the piece's longest principal axis, pointing away from the pivot, and the extent is how far the piece reaches along it.
- Element `i` owns texel `(i mod W, floor(i / W))`, row 0 at the top, in a `W x H` texture with `W = ceil(sqrt(N))` and `H = ceil(N / W)`. Its vertices carry that texel's centre, `((x + 0.5) / W, (y + 0.5) / H)`, so `i = floor(u W) + floor(v H) W`.
- Both textures are 16-bit half-float EXR in the model's space (metres, Y up), not converted to Unreal's centimetres and Z up. The pivot texture holds the pivot in RGB and the parent index in A, Int-as-float: the half whose bit pattern is `parent + 1024`, which Pivot Painter 2's `UnpackIntegerAsFloat` reads back. A root names itself as its parent. The X-vector texture holds the unit X axis in RGB and the extent, in metres, in A.
- `-json` reports `pivotPainter` with the texture `width` and `height`, the `maxDepth`, and each element's `parent`, `depth`, `pivot`, `xAxis` and `extent`.

### Signed distance field volumes

`kiln sdfbake model.glb -resolution 64 -narrow-band 0.1 -o out/model-sdf` bakes a mesh into a 3D signed distance field for Niagara and VFX Graph collision, distance-field AO and raymarching, the output of Blender's Mesh to Volume or Unity's SDF Bake Tool. `sdf.json` beside the volume gives its bounds, voxel size, resolution, axis order and the encoding, `distance = value * scale + offset` in metres.

- Voxels are cubes: `-resolution` counts them along the longest axis, `-padding` of them (default 2) included on each side, and the shorter axes get as many as their span needs. Values sit at voxel centres, negative inside.
- The sign is the generalized winding number, so a mesh with holes, open seams or overlapping shells still reads inside as inside, where ray parity would flip whole regions.
- `-format slices-png` (the default) writes the Z slices as one 16-bit grayscale atlas, the single texture Unity imports as a 3D texture (Texture Shape 3D, columns and rows) and Unreal turns into a volume texture from its tile size; slice `k` is tile `(k mod columns, k / columns)` from the top-left, Y runs up inside a tile, and Z grows to fill the last row. `raw16` and `raw-float` write a dense little-endian array, X fastest.
- The 16-bit encodings spend their range on `±narrow-band`, or on the volume's diagonal without one; `unormScale` replaces `scale` for a texture sampled as 0 to 1.
- `-format nsgo` writes `sdf.particles3d.yaml`, an NSGo Game particles3d emitter whose `sdf` collider holds the float distances, with NSGo Game's own encoder and read back by its strict parser. NSGo Game samples nodes, so the grid runs from the first voxel centre to the last, half a voxel inside `sdf.json`'s bounds, in the mesh's own space; the collider's `position`, `rotation` and `scale` place it in the emitter's. The default emitter drops particles under gravity onto the mesh from above; copy its `colliders` entry into your own emitter.

### Particle emitters in engines

`kiln emitter -style sparks -engine godot,unity,nsgo -o out/sparks.json` also writes the emitter as each engine's own particle system beside the JSON, so an effect tuned against Kiln's preview ships without being rebuilt by hand:

- `godot`: `sparks.particles.tscn`, a `GPUParticles3D` with a `ParticleProcessMaterial`, its size and colour over life as a `CurveTexture` and `GradientTexture1D`, drawing a `QuadMesh` with an unshaded material, flipbook frames included when the emitter has a texture sheet. A burst beside a rate is a one-shot child named `Burst`.
- `unity`: `sparks.particles.unity.json` and the editor script `sparks.particles.unity.cs`; Tools > Kiln > Build Particles > sparks builds a `ParticleSystem` prefab and its material in that folder, on URP's Particles/Unlit shader when the project has it and the legacy particle shaders otherwise. `-unitypackage` packs both.
- `nsgo`: `sparks.particles3d.yaml`, NSGo Game's own emitter file for a scene object's `particles3d`. Kiln's emitter JSON is a different, engine-neutral description, so this is a conversion too.

Engines draw particles their own way, so the mappings are close rather than exact, and every one that is not is a note in the `engines` part of the result: Kiln's drag is a share of the speed per second, which becomes Godot's damping at the mean initial speed and Unity's Limit Velocity drag; its turbulence becomes each engine's noise, set by eye; its swirl becomes Godot's tangential acceleration and Unity's orbital velocity about Y; a velocity-stretched streak keeps the length it has at the mean speed; Unity's cone fans directions by where a particle starts on the base; NSGo Game's file holds no glow or tall billboards. The emissive strength makes additive particles' colours HDR in Godot and the URP material's base colour in Unity. With no texture the quads draw as solid squares until a particle texture is set. Unreal is left out: a Niagara system is a stack of emitter modules that Unreal's editor Python cannot set.

### Point caches

`kiln pcache` bakes the points a particle system spawns from, as Unity VFX Graph's Point Cache Bake Tool and Houdini's point attribute textures do. It writes a `.pcache` for VFX Graph's Point Cache operator, or point textures and a JSON sidecar for engines that read textures, such as a Godot or NSGo Game particle shader.

```sh
kiln pcache statue.glb -points 8192 -attrs position,normal,albedo -o fx/statue.pcache
kiln pcache rock.glb -mode volume -uniform -points 4096 -o fx/rock.exr -preview fx/rock.png
kiln pcache ship.glb -mode vertex -attrs position,normal,color -encoding ascii -o fx/ship.pcache
```

- `-mode surface` (the default) places points on the triangles weighted by area. `-mode volume` places them inside the closed mesh by rejection sampling against its winding number, so a mesh with small holes still works, and gives each point the normal, colour, UV and albedo of the nearest surface point. `-mode vertex` places one point on each vertex a triangle uses, and `-points` then picks a seeded subset. A vertex split along a UV seam or hard edge appears once per split.
- `-uniform` spreads surface and volume points out like Poisson-disk samples. It draws five times as many candidates and removes the most crowded until `-points` remain, by Yuksel's weighted sample elimination.
- `-points` is exact. The same input, flags and `-seed` write the same bytes on one architecture.
- `-attrs` picks from `position` (required), `normal`, `color` (the interpolated vertex colour, white without one), `uv` (the first UV set) and `albedo` (the base colour factor times the base colour texture at the uv). Colours are linear and positions are world metres in Kiln's Y-up frame.
- A `.pcache` has Unity's header: `pcache`, a `comment`, `format binary 1.0` or, with `-encoding ascii`, `format ascii 1.0`, `elements N`, one `property float` line per component (`position.x`, `normal.x`, `color.r`, `uv.x`, `albedo.r` and so on) and `end_header`. Binary values are little-endian float32.
- `-o fx/rock.exr` or `-format exr` writes float32 RGBA textures, and `.png` writes 16-bit PNGs. The position texture is the `-o` file. Each other attribute gets `rock.<attribute>.exr` beside it, and `rock.json` gives the count, width, height, pixel order and bounds. Point `i` is at pixel `(i mod width, i div width)`, the texture is the smallest square that fits the points, and padding pixels are all zero. Every texture's entry decodes channel `k` as `texel * scale[k] + offset[k]`. PNG positions and UVs span their bounds and normals map from -1..1.
- `-preview fx/rock.png` draws the mesh beside its points from the same view.
- An NSGo Game `particles3d` emitter reads a `.pcache` as a `points` shape's `pointCache`, with its normals, colours and UVs, and a `mesh` shape's `meshPath` emits from the model itself.

### Baked particles

`kiln particlebake` runs a `kiln emitter` definition forward in time, as Blender bakes a particle system to a cache, and writes what it did for engines that play particles back rather than simulate them:

```sh
kiln emitter -style rain -o fx/rain.json
kiln particlebake fx/rain.json -ground 0 -sphere 0,1.2,0,0.9 -collider awning.glb -bounce 0.2 -out-dir fx/rain-bake -trails fx/rain-trails.png
```

- The bake steps `-substeps` (4) times per recorded frame at `-fps` (30) for `-duration`, by default the emitter's duration, plus its longest lifetime when it does not loop. The burst spawns at t = 0 and the rate for the whole bake, or only within the duration when the emitter does not loop; a spawn while `maxParticles` are alive is dropped. Each particle draws its lifetime, start point, cone direction, speed and size from the emitter's seed (or `-seed`) and its id, then moves under the emitter's gravity, drag, turbulence and swirl, with its size and colour over life. The same input and flags write the same bytes on one architecture.
- Colliders are a ground plane facing +Y at `-ground`, `-sphere x,y,z,radius` (repeatable) and the visible triangles of a static `-collider` model in world space. Spheres and the collider are tested along each step, so a fast particle stops on them rather than passing through, and a particle that hits one spends the rest of the step moving off it, so it slides down a slope or round a sphere. A contact keeps `-bounce` of the speed into the collider and, with `-friction` as a Coulomb coefficient, loses at most `-friction` times the change in that speed from its speed along the collider, so a sliding particle slows by the same amount whatever `-fps` and `-substeps` are; with `-kill-on-hit` a contact ends the particle instead. A bake whose frames times its possible live particles exceed 4,000,000 is refused. The ground is resolved last, so no particle ends a step below it.
- `points.json` is the points cache sequence: `format` `kiln-particle-cache`, `version` 1, the `stats` (frames, fps, spawned, dropped, died of age, killed on hit, alive at the end, contacts, bounds), `particles` with every spawned particle's `id`, `spawn`, `lifetime`, `end` time, `cause` (`age`, `hit` or `alive`) and `hits`, and per frame its `time`, `count` and flat arrays `id`, `position` and `velocity` (three values a particle), `size` (metres), `age` (seconds) and `color` (four, sRGB colour with linear alpha), in spawn order and rounded to six decimals.
- The VAT gives every particle a slot, reused once the slot has been empty for two frames, so interpolating between frames shrinks one particle and grows the next in place. `vat_pos.png` holds a slot's centre over `vat.json`'s bounds in RGB and its size over `maxSize` in alpha (0 is an empty slot), `vat_color.png` its colour, both 16-bit with slot `s` of frame `f` at texel `(s mod texWidth, f * rowsPerFrame + s div texWidth)`. `vat_mesh.glb` has one unit quad a slot whose `TEXCOORD_1` is its frame 0 texel; `vat.json`'s `decode` spells out the shader, which billboards each quad at its centre and size.
- `particles.glb` is one node a slot instancing a single shared octahedron of unit diameter, in the colour the particles have at mid-life, with one clip, `particles`, keying each node's translation and scale (its size, 0 while empty) every frame. A glTF node cannot animate its own colour, so per-particle colour is in the cache and the VAT only.
- `-trails` draws a contact sheet of eight evenly spaced frames from the front, each particle a dot with a fading trail through its previous eight frames, over the ground, the spheres and the collider's edges, with a bar along the bottom for the frame's time.

### Vector fields

`kiln vectorfield -curl 1 -vortex 0,0,0,0,1,0,2,0.5 -mesh rock.glb -wind 1,0,0 -o out/swirl` bakes a 3D velocity field for GPU particles, the field Niagara's Vector Field module and VFX Graph's Vector Field Force block sample. Sources add up, in metres and m/s in Kiln's Y-up frame; `field.json` beside the files gives the box, cell size, largest speed and, per file, its engine frame, resolution, bounds and encoding.

- `-curl` is seeded 3D curl noise, divergence-free, so particles swirl without bunching up or thinning out. `-vortex` turns counterclockwise about its axis seen from the tip, `-attractor` pulls toward a point and `-repulsor` pushes away; each reaches its speed at its radius and fades beyond it.
- `-mesh` deflects the summed field around a model: the component into the surface is removed at the surface and fades in over `-falloff`, so particles slide along it, and the field is zero inside. The distance is `kiln sdfbake`'s, exact and signed by winding number.
- Values sit at cell centres, X varying fastest. `fga` is Unreal's ASCII vector field in its left-handed Z-up frame (glTF Y and Z swapped, as Unreal's glTF importer does) with bounds and velocities in centimetres. `vf` is VFX Graph's binary field in Unity's frame (X mirrored); it carries no bounds, so set the block's field transform from `field.json`. `slices-png` is one 16-bit RGB atlas of the Z slices in `kiln sdfbake`'s layout, and `raw-half` and `raw-float` are dense RGB arrays, all in Kiln's frame.
- `nsgo` writes `field.particles3d.yaml`, an NSGo Game particles3d emitter whose `vectorField` attractor is the field, with NSGo Game's own encoder and read back by its strict parser. NSGo Game samples nodes, so the field's box runs from the first cell centre to the last, half a cell inside `-bounds`, and the velocities are unchanged. Its attractor is tight: particles take up the field's velocity with a time constant of 1/`-tightness` seconds (default 4 per second) and keep their velocity outside the box. The default emitter spawns at rest throughout the box and lives as long as the fastest flow takes to cross it; the file lists the vectors inline, about 75 bytes a cell.
- `-from-smokesim` bakes a simulated flow instead of sources: the velocity `kiln smokesim -volume-velocity` wrote, on the simulation's own grid and bounds, so particles ride the same smoke the flipbook shows.
- `-normalize` scales the field so its largest speed is `-strength`, for engines that set the speed with an intensity. `preview.png` draws the middle slice with speed and arrows.

`kiln smokesim -volume out/vol` also keeps the simulation as 3D grids for volumetric rendering (Unreal's Heterogeneous Volumes, Unity's Texture3D, a raymarched material): density, temperature and, for fire, the glowing flame, every `-volume-every` frames, box-filtered to `-volume-res` cells along the longest side. `volume.json` gives the box, each channel's range and the engine axes, and the encodings match `kiln vectorfield`'s, so `slices-png` loads as a flipbook texture of Z slices. A loop crossfades the volumes as it does the images.

`kiln smokesim -sixway -o out/smoke.png` also bakes the flipbook as six-way lightmaps, the relightable smoke Unity VFX Graph's Six-way Smoke Lit output shades and Unreal materials read in the same packing: the gas lit from each of six sides with its own shadow, so the engine relights it from any direction at runtime. The two maps share the sheet's layout, and `out/smoke_sixway.json` records the channels, the light directions in Kiln's frame and each engine's settings.

- `_sixway_positive.png` holds the light from the right, top and back in RGB and the sheet's alpha in A; `_sixway_negative.png` the light from the left, bottom and front in RGB and, for fire, the flame's glow in A. Right and top run across and up the frame, back points away from the camera (a light behind the smoke) and front toward it: +X, +Y and +Z of Unity's and Unreal's view space for a sprite facing the camera.
- RGB is sRGB, straight rather than premultiplied, without ambient light or the smoke's colour, which the engine adds; emission indexes a colour gradient and is 0 for smoke.
- Unity: import both with sRGB on and BC7, then use an Output Particle Lit Quad with Material Type Six-way Smoke Lit, Orient Face Camera Plane, UV Mode Flipbook at the sheet's columns and rows and Blend Mode Alpha, with Emissive Mode Single Channel for fire.
- Unreal: import both with sRGB on and BC7; a translucent material samples them at the same SubUV coordinates, takes the direction toward the light into view space as `L` and lights with `dot(positive.rgb, max(L, 0)) + dot(negative.rgb, max(-L, 0))`, with opacity `positive.a`.

`kiln smokesim -engine nsgo -fog-fit -o out/smoke.png` also writes `out/smoke.scene.yaml`, an NSGo Game scene that runs the same gas live: a `smokeDomain` object of the simulation's size and cells, on the domain's floor at the origin, fed by an emitter object, both in the `kiln-smoke-live` group. Instance it into a level or copy its objects.

- Resolution, step rate, boundary, buoyancy, vorticity, dissipation, the smoke's colour and its absorption (the domain's `density`) carry over as they are. So does `-pressure-iters`, as the domain's `pressureIterations`. The source is a `replace` source, holding its cells at a density as Kiln's emitter does, but at another point in the step, so Kiln runs the domain on NSGo Game's own `scenemodel` and calibrates the source's `density` until its smoke over the baked frames matches the flipbook's (`massRatio` in `-json`).
- NSGo Game's fire is temperature alone, since its fuel burns at a fixed rate into heat it adds where Kiln's flame heats towards `-flame-max-temp`: temperatures are scaled so `-flame-max-temp` is the top of the emission ramp, the ramp is Kiln's flame colour, the flame burns out by `cooling` in `-flame-rate`/`-burn` seconds, and the fire's `intensity` is calibrated so its glow matches the flipbook's.
- `-json`'s `nsgo.unmapped` and the text output list every setting carried approximately or dropped, such as `-turbulence`, `-warmup`, `-loop` and a mesh or plane emitter, which becomes a box. The scene adds no light; the game's first directional light lights the smoke.
- `-fog-fit` adds `smoke_fog` in the `kiln-smoke-fog` group, hidden: a `fogVolume` box, ellipsoid or cylinder, whichever fits the density of `-fog-frame` (the mean over the frames by default, `last` or a frame number) best, with its density, `heightFalloff` and `edgeFade` fitted by least squares and the smoke's colour. Show it and hide the live group for a static haze at a distance or on low-end devices; `nsgo.fog.shapeErrors` gives each shape's relative error.

`kiln smokesim -device gpu -turbulence 0 -o out/smoke.png` steps the gas on the GPU, with every cell within 1e-5 of its peak of the default `-device cpu`, which stays the one whose sheet is the same on every machine. Kiln still emits and renders on the CPU, so it reads the grids back every step: that makes it 1.3 to 2 times faster on an Apple M1 Max, but slower at `-resolution 128` on a discrete AMD Radeon RX 6900 XT. Fire, `-motion-vectors`, `-emitter-vel` and `-turbulence` above 0 run on the CPU only: `gpu` refuses them and `auto` falls back, saying why in `deviceFallback`.

### Cloud noise volumes

`kiln gen tex volume -o out/clouds -weather out/clouds/weather.png` writes the textures of a Nubis-style volumetric cloud renderer, as in Horizon Zero Dawn and the Unity and Unreal cloud setups built on it: a 128³ RGBA shape volume with Perlin-Worley in R and Worley fBm of rising frequency in G, B and A, a 32³ RGB detail volume of Worley fBm, and a 128² curl noise texture that distorts the detail. `volume.json` beside them gives each channel's noise, cells per octave and seed, the encoding, and how Unity and Unreal import the file.

- Every noise tiles on all three axes, since each octave's lattice wraps a whole number of cells across the volume, so sample it with wrap addressing at any scale. `-frequency` is the first octave's cells across the longest side, and each further octave of `-octaves` doubles them at half the weight; octaves finer than two voxels a cell are left out rather than aliased.
- `-type perlin-worley`, `worley` or `perlin` writes one volume of `-channels` channels, channel `c` at `-frequency`·2^c; `-type curl` writes divergence-free curl noise velocity, `[-1, 1]` per component, as a volume or, with `-resolution WxHx1`, a 2D texture.
- `slices-png` is a 16-bit atlas of the Z slices in `kiln sdfbake`'s layout, gridded so columns × rows equals the depth wherever it can be, since Unity and Unreal read that many slices; `raw-half` and `raw-float` interleave the channels per voxel, X fastest.
- `-weather` adds a tileable 2D weather map: coverage in R and cloud type in G, 0 stratus to 1 cumulus.

### Generated characters

An image-to-3D generator hands back one fused shell of half a million triangles with 4096-pixel maps, unwrapped into hundreds of small UV charts. Decimation cannot close a seam that ends inside a chart, so many such cuts stop it above a small budget (`lod-target-missed`); `-free-seams` decimates across the seams and gives each new triangle the UVs of the chart under it, so the levels keep the generator's textures without a rebake, at the cost of a little stretching along seams. A `.glb` `-lods` chain does this by itself for each part the seams hold more than 10% past its share of a level that misses its target, and marks the level `freeSeams` in `-json`; `-keep-seams` keeps every level's seams, and `-toon`, which decimates a model's parts as one surface, never frees them. `-protect` keeps the face, hair and hands finer than the clothes: `head` needs nothing but an upright model, while `face`, `hands` and `character` fit the landmarks `kiln rig` finds and so need a humanoid standing along +Y, facing +Z or -Z as its feet show, or taken to face +Z when a floor-length dress hides them. `-cleanup` drops the debris generators leave before any of it spends budget, keeping the back faces of two-sided sheets; `hidden` also drops faces buried where the surface runs into itself, which opens the shell, so it suits a final mesh rather than one that is decimated or rigged next. `-max-texture 2048 -texture-format jpeg` shrinks the embedded maps, keeping normal maps lossless and unit length. `-texture-format ktx2` instead writes every map as Basis Universal UASTC behind a required `KHR_texture_basisu`, for engines that upload it to the GPU compressed; `kiln glbopt` takes the same flags.

```sh
kiln mesh hero.glb -cleanup duplicates,islands,enclosed -protect character -free-seams -lods 30000,15000,5000 -report-out out/hero-lods.png -o out/hero
```

`-json` gives each level its `target`, and its `deviation` from the source both ways, sampled at points of each surface, so `max` is an estimate the true largest distance can only exceed; `-report` lays the source and every level side by side from the front, the side and at the head. A level below what the textures can stretch to is better baked: `kiln bakemaps -target-tris 5000 -protect character` unwraps the decimated mesh anew and bakes the source's maps onto it. `kiln import -look toon` then stages it as a cel-shaded game character: a toon material laid over its textures with `materialOverlay`, lights at the lower intensity toon bands need, and a floor that fades out before its edge. `kiln turntable` turns the lights with the camera for skinned and toon-shaded models, so the back is lit as the front was.

One material cannot give skin a warm shadow and hair a cool one, and NSGo Game lays one material file over a whole model, so `kiln mesh -toon` splits the generator's single material into `face`, `skin`, `hair` and `cloth`, each with its own look, before the same pass decimates. The decimation and `-lods` treat the four parts as the one surface they came from, keeping the borders between them, so `-protect head` still keeps the face and hair finer than the clothes, and the parts meet without gaps; a budget preset allowing fewer than four materials, such as `mobile`, cannot pass. A model of several materials, as a rigged or modelled character comes, is already parted by them, so `-toon` keeps each whole as one part: the part a word of its name says (`hair`, `face` or `eye`, `skin` or `body`, or a garment's, such as `hood`, `shirt` or `skirt`, with `skin` counting only beside no other), or else the part most of its surface reads as by the split below; `-json` reports each under `toon.materials` with what decided it, and a material less than three quarters of whose surface reads as its part gets a `toon-material-unsure` warning. It finds the head as the skin near the top of the model, the chin and neck where that skin narrows, an accessory such as a brooch as skin-toned surface much more saturated than the face, and the eyes and brows a generator paints onto the face as the surface that lies on the face rather than in front of or behind it. Then it:

- turns the face's normals toward an ellipsoid around the head (`-toon-face`), so cel bands cross the face as they would cross a ball, without nose and cheek shadows, and the inverted-hull outline stops tracing the nose and lips; the face also loses its normal map, and since the lips' groove no longer shades, it is inked into the face's base colour as the mouth line;
- gives the hair an angel ring (`-toon-ring`), a toon highlight across the strands that rings the crown and slides along the hair as the view and light move; MToon has no such highlight, so VRM renderers draw the hair without it;
- with `-toon-lines`, paints ink along the clothes' creases;
- keeps hair opaque and gives each part's outline its own hue, deeper and darker.
- delights the base colour (`-toon-flat`): within each colour region of a part, the shading the generator painted in is divided out against the region's lit colour, so the cel bands come only from the shader while stripes, trims, a gem or painted eyes keep their contrast, and the plain area of each region takes one colour; hair also loses its painted sheen, as the angel ring's highlight stands in for it. That suits the light a generator bakes into its own texture, not concept views projected over it, which `kiln project -flatten` already delit and whose highlights and gradients are the design's: `-toon-flat-keep` leaves such parts as painted, and `kiln character` keeps every part the character shows; the parts lose their metal-roughness and normal maps, which toon shading does not read;
- marks an outline width in the skin's, face's and hair's vertex colour alpha, which NSGo Game draws as `outline.widthVertexChannel`: wider under the chin, thinner toward the hair's ends and none on lashes, brows or about the painted eyes and mouth, where the hull of the lids and lips would otherwise draw lines across the face; a later step thins the skin's, as the template hands do along their weld and between their fingers;
- shades the face from a threshold map of the light's angle about the head (`-toon-face-shadow`, NSGo Game's `toon.faceShadow` on the `Head` joint) instead of its normals, so its shadow sweeps across it in one line as the light turns. NSGo Game reads the map mirrored in U for a light on the left, which assumes a face unwrapped symmetrically; a generated face is packed wherever its charts fit, with its cheeks in the body's atlas, so the face moves into a texture twice as wide whose left half holds its colours texel for texel and whose map's right half holds each texel's threshold for a light on the left. The face decals take a map read from the face's beneath them, so they fall into shadow with it, and a later `-face-parts` gives its head template's skin a map of its own, its skin texture likewise twice as wide, drawn from the template's head facing straight ahead. The template's eyes, brows and mouth still shade with N·L.

Each material carries its look in its `extras.kilnToon` (`toon` and `outline` blocks in a material file's terms) and as `VRMC_materials_mtoon`, so VRM tools draw the same shade colour, toony step, rim and outline; the look also names a shade ramp and a rim colour, which NSGo Game does not draw yet, so they hold only in MToon renderers, and the outline mask is baked into MToon's `outlineWidthMultiplyTexture` too. The face shadow map rides in the face's `occlusionTexture` at strength 0, which a PBR renderer draws as no occlusion. The export stores the toon parts' base colour images at PNG's best compression and their mask-only vertex colours as bytes. `kiln render`, `turntable` and `views` draw the looks of a model's materials when the object names no material file, `kiln import` stages such a model for toon shading without an overlay and refuses `-look pbr`, whose rig would blow the looks out, and every later `.glb` Kiln writes keeps each look on the material that draws it, even when two characters' materials share a name. For a scene drawn all in toon shading the `-studio` rig keeps its back rim at about a quarter of its PBR intensity, and the looks take their shadow colour's share from the key light alone, so the rim and fill add nothing where they do not reach and skin keeps its painted colour instead of clipping to a flat pink. NSGo Game's own loader does not read the looks yet, so outside Kiln they hold only in MToon renderers. `-toon-debug` paints the parts flat colours to check the split; a part with morph targets or levels of detail is refused, so run `-toon` before adding expressions and with `-lods`, not after.

### Procedural PBR textures

`kiln texture` synthesizes a deterministic, seamlessly tileable set of maps (sRGB `basecolor`, glTF `+Y` tangent-space `normal`, linear `orm` with `R=AO`, `G=Roughness`, `B=Metallic`, a 16-bit `height` and, when the surface gives off light, an sRGB `emissive`) and a `*.material.yaml` that references them, or applies them onto a model `.glb`. The surface is a built-in `-preset` or a `*.texture.yaml` layer stack:

```sh
kiln texture -preset brick -size 512 -o out/brick -json
kiln texture wall.texture.yaml -o out/wall -preview out/wall.png
kiln texture -preset brushed-metal bracket.cad.yaml -tile-size 0.25 -o out/bracket-brushed.glb -json
kiln texture -preset stone -size 1024x256 -tile-size 2 -triplanar -o out/stone-trim
kiln texture -from photo.jpg -size 1024 -o out/photo -tile-preview out/photo-tiled.png -json
kiln texture kit.texture.yaml beam.cad.yaml -strip rail -o out/beam.glb
kiln material -preset cobblestone -o out/cobblestone.png
kiln bakemaps bracket.cad.yaml -material-preset painted-metal -size 512 -o out/bracket-weathered.glb
```

- Presets: realistic `brushed-metal`, `painted-metal`, `leather`, `wood`, `fabric`, `concrete`, `bark`, `sand-ripples` and `stone`; level-kit `brick`, `tiles`, `planks`, `cobblestone`, `metal-plate` and `hex-scifi`; and stylized `stylized-flat` (flat colour shaded by curvature and cavity) and `stylized-toon` (banded colour). `-color`, `-wear-color`, `-grime-color`, `-roughness min,max`, `-metallic`, `-bump`, `-scale`, `-seed`, `-edge-wear` and `-crevice-grime` adjust them, the last two wearing the ridges and soiling the hollows of the tile's own height where no `-ao` or `-curvature` says where; a layer stack takes only the size, seed, scale, wear, grime and bump flags, the rest being written in the file.
- Material library: `clay-brick`, `slate-cobble`, `nailed-planks`, `mossy-bark`, `formed-concrete`, `asphalt`, `steel-panel`, `rust`, `linen`, `desert-sand`, `snow`, `mud`, `marble`, `ceramic-tile`, `scifi-hull` and `grass-ground` are more `-preset` values, which `-list` describes. They take `-size` (any side from 16 to 4096), a whole `-scale` up to 16, `-bump`, `-wear` and `-seed`, not the colour, mask and `-bake-3d` flags, and only `kiln texture` has them.
- Baked masks (`-ao`, `-curvature`, `-normal`, `-basecolor`, or one-pass `kiln bakemaps -material-preset`) add curvature-driven edge wear, AO and cavity grime and Reoriented Normal Mapping onto the baked normal map, for presets and stacks alike.
- `-size` is `N` or `WxH`, each side a power of two up to 4096. On a non-square texture the patterns repeat proportionally more often along the longer side, so cells stay square and the maps still tile on both axes.
- On a model, `-tile-size` (1 m by default) is the width one repeat covers: every triangle is box-projected onto the axis plane it faces most, in metres, replacing the model's UVs, so a 3 m wall and a 5 cm bolt show the pattern at the same scale and it runs on across parts and edges. `-tile-size 0` stretches one repeat over the model's UVs, packing charts first when it has none, which baked masks need and select by themselves. `-triplanar` writes `uv: {triplanar: true, scale}` into the material, so NSGo Game projects the maps in object space at that scale on any mesh, UVs or not; glTF has no such projection, so a `.glb` always carries projected UVs.
- `-from` turns a photo or generated image into a set: it is centre-cropped and resampled to `-size` (each side rounded down to a power of two by default), and each half fades into a wrapped copy of the image over `-seam-blend` of its width, which hides the seam while keeping the image's contrast; height is its high-passed luminance, so lighting gradients do not become slopes, and normal, roughness (`-roughness`, 0.55 to 0.9 by default) and AO follow from it. `-json` reports the seam before and after as the mean colour step across the wrapped edges against the mean step inside, so 1 is invisible, and `-tile-preview` writes the base colour tiled 3x3 to look for one.
- A `palette` key, a `.hex` file of `RRGGBB` lines relative to the texture file, or `-palette`, locks the stack, its strips' files and `-color`, `-wear-color` and `-grime-color` to those colours: any other is a `palette-color` error naming the nearest one, and nothing is written. CAD, sculpt and assembly files take the same key, which `kiln check`, `kiln cad`, `kiln sculpt`, `kiln assemble` and `pkg/kiln` builds all enforce, so an off-palette colour fails the build as it fails the check; `kiln check -palette` holds a file to another palette. Preset colours, which no file writes, are not checked.

A layer stack starts from the file's `color`, `roughness`, `metallic` and `emissive` and applies its layers in order. Each layer's `pattern` gives a field from 0 to 1 over the tile (`noise`, `fbm`, `voronoi`, `bricks`, `tiles`, `planks`, `hexes`, `stripes`, `gradient`, `scratches`, `weave`, or the `sum` or `product` of earlier layers), which `levels`, `pow`, `steps` and `invert` reshape. A channel given one value is painted where the field is high; a list is a ramp the field selects from, so `color: ['#6e2d20', '#a8543a']` shades each brick by its random `cell` value. `height` adds the field times its amount, and the normal map is derived from the summed height. `mask` scales a layer's coverage by another layer's field, or by `height`, `slope`, `curvature` or `cavity`, maps of the height the layers above it built, so dirt can settle in the mortar after the bricks are laid:

<!-- kiln: wall.texture.yaml -->
```yaml
version: 1
size: 128
color: '#8a3b2a'
occlusion: 0.6
layers:
  - {name: brick, pattern: bricks, period: [4, 8], jitter: 0.2, height: 1}
  - {pattern: bricks, period: [4, 8], output: cell, color: ['#6e2d20', '#a8543a'], roughness: [0.75, 0.85]}
  - {pattern: bricks, period: [4, 8], output: mask, invert: true, color: '#b8b0a0', roughness: 0.95}
  - {name: grit, pattern: fbm, period: 16, height: 0.1, color: '#000000', blend: multiply, opacity: 0.3}
  - {pattern: sum, of: [cavity], levels: [0.2, 0.6], mask: grit, color: '#3a3026', opacity: 0.6}
```

- `occlusion` darkens the hollows of the final height in the ORM map's AO; `tone` names the layer whose field shades a `-basecolor` input.
- Every pattern repeats a whole number of times across the tile, so the maps tile at every size, and the same file, size, seed and scale give the same bytes within one `GOARCH`. `kiln spec texture` lists every pattern with its parameters and defaults.
- The material references every map but the height map: NSGo Game materials take no height or parallax map, so `height` reaches a render only through the normal map, and the PNG is for displacement elsewhere.

A trim sheet lists `strips` in place of layers: each strip, a preset or a `*.texture.yaml` relative to the sheet, is synthesized as wide as the sheet and as tall as its `height`, tiling across its width, and the strips stack from the top to the sheet's full height, so one material serves a whole kit:

<!-- kiln: kit.texture.yaml -->
```yaml
version: 1
size: 256
strips:
  - {name: bricks, height: 128, preset: brick}
  - {name: wall, height: 64, texture: wall.texture.yaml, scale: 2}
  - {name: plate, height: 64, preset: metal-plate}
```

- `kiln texture <sheet> <model> -strip <name>`, or an assembly material's `strip`, maps the model's faces onto one strip: each face's height spans the strip once and its length repeats it at the strip's own aspect, so a skirting board and a beam both show the whole strip without stretching. `-json` reports every strip's texel rows and `v` range for mapping in other tools.
- `-size` sets only a sheet's width; a strip takes no colour, mask or wear flags, which belong in its own texture file.

#### Texture graphs

A `graph` in place of `layers` wires the same fields as a node graph: `nodes` name fields in any order (each `node` is a pattern kind with that pattern's keys, and `of` may name any node that does not lead back to itself), `paint` lists the painting steps in order, each reading one node as its `field` with the channel, `mask`, `blend` and `opacity` keys of a layer, and `height` names the node the normal map is derived from. A graph that wires the layer stack's fields bakes the same bytes, so the wall above is also:

<!-- kiln: wall-graph.texture.yaml -->
```yaml
version: 1
size: 128
color: '#8a3b2a'
occlusion: 0.6
graph:
  nodes:
    - {name: dirt, node: cavity, of: [relief], levels: [0.2, 0.6]}
    - {name: relief, node: sum, of: [brick, gritHeight], weights: [1, 0.3]}
    - {name: gritHeight, node: sum, of: [grit], weights: [0.1]}
    - {name: brick, node: bricks, period: [4, 8], jitter: 0.2}
    - {name: cell, node: bricks, period: [4, 8], output: cell}
    - {name: mortar, node: bricks, period: [4, 8], output: mask, invert: true}
    - {name: grit, node: fbm, period: 16}
  paint:
    - {field: cell, color: ['#6e2d20', '#a8543a'], roughness: [0.75, 0.85]}
    - {field: mortar, color: '#b8b0a0', roughness: 0.95}
    - {field: grit, color: '#000000', blend: multiply, opacity: 0.3}
    - {field: dirt, mask: grit, color: '#3a3026', opacity: 0.6}
  height: relief
```

- `height`, `slope`, `curvature` and `cavity` nodes read the map of the one node in their `of`, so a graph chooses which field the dirt settles on where a stack always reads the height above it.
- Vector nodes carry a 3D vector: `uv`, `position` and `normal` (in `space: object` or `world`), a constant `vector` with a `value`, `combine` of three fields, and `vmath` with an `op` of `add`, `subtract`, `multiply`, `divide`, `cross`, `scale` (by `factor`), `normalize` and `abs`, or `dot`, `length` and `distance`, which give fields. `separate` takes one component (`output: x`, `y` or `z`), and a pattern's `vector` names the vector it reads in place of the tile's UV.
- `noise3d`, `fbm3d` and `voronoi3d` sample a vector, the object-space position by default, at `frequency` cells per unit (scaled by `-scale`), so a pattern runs on across a model's seams and edges without any UVs.
- A graph that reads `position` or `normal`, or samples in 3D without a vector, has no flat tile: `kiln texture <graph> -bake-3d <model.glb>` bakes it onto the model's UV atlas, where derived maps and `occlusion` do not apply.
- `-mtlx <file>` writes the graph as a procedural MaterialX 1.39 document an engine evaluates itself, on `-mtlx-shader openpbr` (the default) or `standard_surface`, and validates it first. It exports the vector nodes, the 3D samplers, `sum`, `product`, linear ramps and the `mix`, `multiply`, `add`, `screen`, `darken`, `lighten` and `difference` blends; a 2D tile pattern, derived map, HSV or brightness-contrast step, or any other ramp or blend is an error naming the node. MaterialX noise is its own, so the document matches the bake in structure, not texel for texel:

```sh
kiln texture rust.texture.yaml -bake-3d crate.glb -size 1024 -o out/crate
kiln texture rust.texture.yaml -mtlx out/rust.mtlx -mtlx-shader standard_surface
```

#### Layering texture sets

A `*.texture.yaml` paints procedural fields. To layer existing texture sets, such as `kiln assets` downloads or `kiln texture` output, the way a Blender Mix Shader chain layers Principled BSDFs that read image textures, use `kiln texlayer`. It bakes the stack into the same glTF set, adding `height.png`, plus a `*.material.yaml` (`kiln spec texlayer` lists the stack file's keys):

<!-- kiln: plate.texlayer.yaml -->
```yaml
version: 1
name: painted-plate
base: {colorMap: maps/albedo.png, ormMap: maps/orm.png, normalMap: maps/normal.png, heightMap: maps/height.png}
layers:
  - {name: paint, material: {color: '#2f5d3a', roughness: 0.55}, normal: rnm}
  - name: edge wear
    material: {colorMap: maps/albedo.png, ormMap: maps/orm.png}
    normal: rnm
    mask: {from: curvature, radius: 2, breakup: {scale: 6, seed: 2, amount: 0.7}, ramp: [0.03, 0.15], interp: smooth}
  - {name: dirt, material: {color: '#3b2c1e', roughness: 0.95}, blend: multiply, normal: rnm, mask: {from: ao, invert: true, ramp: [0.15, 0.5]}}
```

- Every layer is a full surface: base colour, alpha, roughness, metallic and emission, each a constant or a map; `normalStrength` acts like the Normal Map node's Strength, and `bump` like the Bump node fed that normal. `tile` repeats a layer's maps.
- A mask's `curvature` (convex, like Pointiness), `cavity`, `ao` and `height` are read from the stack below the layer, so wear follows the bumps and dents of the layers it covers. The mask is inverted first, then multiplied by `breakup` noise, then passed through the two-stop `ramp`.
- `heightBlend` mixes by height, as `kiln texheightblend` does. `normal: mix` replaces the normals below with the layer's own, which is flat when it has no map; `rnm` lays the layer's normals over them. A layer that sets no height keeps the relief below it.
- `alphaMode` (`opaque`, `cutout`, `hash` or `blend`), `alphaCutoff` and `doubleSided` are written to the material. `-masks` writes each layer's final mix factor, and `-json` reports each layer's coverage.

### Pseudo-localization

`kiln spec localize` lists the keys of a `*.localize.yaml` recipe. `kiln localize -pseudo` checks a sign or texture's text boxes before anything is translated: it rewrites the source strings into a pseudo locale, writes that locale as a string table beside `localize.json` in the format of the first table (`qps-ploc.csv`, `.po` or `.xlf`), and bakes it with the same overflow and glyph checks as a real locale.

```sh
kiln localize shop.localize.yaml -o out/loc -pseudo accented
kiln localize shop.localize.yaml -o out/loc -pseudo rtl -locales en,de -overflow warn
```

- `accented` (locale `qps-ploc`) swaps letters for accented look-alikes, pads with words and brackets the string, so a clipped label loses a bracket and a font without accents reports `localize-missing-glyph`. Long strings grow by `-pseudo-expand` (0.35); a string of 10 runes or fewer grows three times that, as short labels do in translation.
- `rtl` (locale `qps-plocm`) also wraps every word in a right-to-left override and starts the string with a right-to-left mark, so the box lays it out right to left, aligned and wrapped as Arabic or Hebrew would be.
- Printf verbs (`%s`, `%1$d`, `%%`), `{0}`, `{name}` and ICU arguments (the messages inside `plural` and `select` are rewritten, `#` kept), `${name}`, `{{name}}`, markup tags, character references and literal `\n`-style escapes are kept byte for byte.
- Only the pseudo locale is baked unless `-locales` names others; `-pseudo-from` picks the source locale, by default the first of the tables.

### Readability check

`kiln localize -a11y` checks every text run (one per box) of every baked variant for text that is hard to read, so a translation that shrinks to fit or lands on a busier part of the image is caught before it ships:

```sh
kiln localize shop.localize.yaml -o out/loc -a11y -a11y-heatmap
kiln localize shop.localize.yaml -o out/loc -a11y -a11y-scale 1.5 -report sarif -report-out a11y.sarif
```

- Contrast is the WCAG 2.x ratio (success criterion 1.4.3) between the box's colour and each colour under the glyphs' pixels that are at least half covered, before the text is painted: the image, earlier boxes and a sign's drop shadow included, with transparent pixels over black. The worst pixel counts, not the mean. Below 4.5:1 is `localize-low-contrast`, or below 3:1 for large text: an em of 24 display pixels (18 points) or more, or 18.67 (14 points) when every glyph's font is bold.
- The same ratio is measured again after simulating protanopia, deuteranopia and tritanopia with NSGo Game's `a11y.Simulate`; a run that passes for normal vision but fails for one of them is `localize-low-contrast-cvd`, which names the vision and the ratio.
- The x-height of the font most of the run's glyphs come from, or its cap height when the text has no lowercase letters (as in Han, kana or all-caps text), is measured in display pixels: texture pixels times `-a11y-scale` (1), how many screen pixels a texture pixel covers where it is seen. Below `-a11y-min-px` (9) is `localize-text-too-small`. The default is half of the 18 px minimum text body height, ascender to descender, that Xbox Accessibility Guideline 101 sets at 1080p on PC, since a text face's x-height is about half its body height; console text at 1080p asks for 26 px, so 13.
- Each finding is an error naming the locale, the variant's texture and the run, and fails the command after everything is written; `-json` and `localize.json` give every run's measures under `a11y`. `-a11y-heatmap` writes `<locale>/<name>.a11y.png`, the texture in grey with each run red for low contrast, orange for low contrast under a colour vision deficiency, purple when too small and green when readable. `-report junit` or `sarif` writes every diagnostic of the bake for CI.

### Localized asset manifest

`kiln localize -manifest` also writes the baked variants into an [NSGo Game localized asset manifest](https://github.com/nsgo-dev/nsgo-game/blob/main/docs/public/en/l10n.md#asset-manifests), the file an `l10n.AssetCatalog` loads to pick each locale's texture, model or voice line and to reload only the groups a language switch changes, as Unity Localization's asset tables and Unreal's asset localization do. `-manifest-dir` adds folders of per-locale files that already exist:

```sh
kiln localize shop.localize.yaml -o out/loc -manifest
kiln localize signs/shop.localize.yaml -o game/loc/shop -manifest=game/assets.yaml -manifest-dir game/vo -manifest-dir game/audio
```

<!-- kiln: game/assets.yaml -->
```yaml
version: 1
base_locale: en
assets:
  loc/shop/shop.png:
    en: loc/shop/en/shop.png
    ja: loc/shop/ja/shop.png
  vo/intro.wav:
    en: vo/en/intro.wav
    ja: vo/ja/intro.wav
groups:
  shop:
    - loc/shop/shop.png
  vo:
    - vo/intro.wav
```

- `-manifest` alone writes `assets.yaml` in `-o`; `-manifest=<file>` names it. Names and paths are relative to `-manifest-root`, by default the manifest's directory: the root of the `fs.FS` the game reads, and the project root when `game.yaml` lists the manifest under `l10n.assetManifests` for `go tool game check`. `-o` and every `-manifest-dir` must lie inside it.
- A baked texture (and a sign's `.glb`) is listed under its path without the locale folder, in a reload group named after the recipe. Under a `-manifest-dir`, each file with a folder named after a locale in its path, such as `vo/ja/boss/taunt.wav`, is listed under its path without that folder (`vo/boss/taunt.wav`), in a group named after the directory; other files are skipped. Locales are those baked, or with `-pseudo` and no `-locales` those of the tables; the pseudo locale is left out, and each is written as a normalized BCP-47 tag (`pt_BR` as `pt-BR`), so one that is not a tag, such as `sr@latin`, is a usage error.
- `base_locale` is `-manifest-base`, else the manifest's own, else the first locale baked.
- An existing manifest is merged: Kiln replaces the paths of the variants it writes and adds the group members, keeps every other asset, variant and group, and drops a variant under `-o`'s locale folders or a `-manifest-dir` whose file is gone, with the asset when it has no variant left. The file is checked with `l10n.ValidateAssetManifest` and written in NSGo Game's canonical form, so a rerun with the same files leaves it byte for byte.
- An asset Kiln wrote that has a base-locale variant but none for some locales is `localize-asset-missing`, a warning, since those locales fall back to the base; one with no base-locale variant is `localize-asset-orphan`, a note. `-json` gives the manifest's path, root, base locale, locales, counts of assets written and kept, and the dropped, missing and orphan assets under `assetManifest`.

### Font import sidecar

`kiln localize -font-sidecar <font>` sets up the game's own runtime font, the `.ttf` or `.otf` an NSGo Game font target bakes into a bitmap font, so the build bakes only the glyphs the string tables use. That matters most for Chinese, Japanese and Korean, where a full font holds tens of thousands of glyphs and the game shows a few hundred:

```sh
kiln localize shop.localize.yaml -o game/loc/shop -font-sidecar game/fonts/NotoSansSC.otf=zh-Hans -font-sidecar game/fonts/Inter.ttf=en,de
```

<!-- kiln: game/fonts/NotoSansSC.otf.import.yaml -->
```yaml
version: 1
font:
  charsFile: fonts/NotoSansSC.otf.chars.txt
```

- Kiln writes `<font>.chars.txt` beside the font: every character of every string the tables hold in the locales after `=`, by default the locales baked without the pseudo locale, plus `-font-chars` (the space and digits, which a game formats into placeholders; `-font-chars ""` adds none). Each string loses its `{placeholders}`, rich-text markup and control characters first, as NSGo Game's `charsFrom` collection does.
- It points the font block of `<font>.import.yaml` at that file with `charsFile`, a path from the project root, the nearest directory above the font holding `game.yaml`. The tables are not named in `charsFrom`, since NSGo Game collects characters only from its own YAML or JSON string tables, data tables and scenes, not from `.csv`, `.po` or XLIFF. `-font-size` and `-font-padding` replace the sidecar's size and padding; every other key, such as `chars` or a `credit`, is kept, and NSGo Game merges `chars` with the file.
- Characters the font has no glyph for, which NSGo Game leaves out of the baked font, are one `localize-missing-glyph` warning per font. `-json` gives each font's sidecar, characters file, locales, character count and missing glyphs under `fontSidecars`.

### Hybrid organic and hard-surface assembly

`kiln assemble` compiles and combines organic `*.sculpt.yaml` parts (preserving skeletons and glTF skins), hard-surface `*.cad.yaml` parts, standard 3D models, and procedural PBR materials declared in a `*.assembly.yaml` recipe into a single self-contained `.glb` and optional standard NSGo Game `*.scene.yaml`:

```sh
kiln assemble hero.assembly.yaml -o out/hero.glb -scene out/hero.scene.yaml -json
```

- `materials:` declares reusable procedural PBR materials, each a `preset` or a `texture:` path to a `*.texture.yaml` layer stack or trim sheet (with `strip` naming the strip its parts map onto), with `size`, `seed`, `scale`, `wearColor`, `grimeColor`, `bump`, `edgeWear`, `creviceGrime` and, for a preset, `color`, `roughness` and `metallic`; parts may reference a declared material name or any built-in preset directly. A part's material is projected at `tileSize` metres per repeat (1 by default) in the part's own space, as `kiln texture -tile-size` does; `tileSize: 0` stretches it over the part's UV atlas, packed at `texSize` when the part has no UVs.
- `parts:` lists ordered entries with `id`, one source (`sculpt`, `cad`, or `model`), optional `pos`, `rot` (Euler radians), `scale`, `material`, `bakePBR`, `texSize`, `params` (a `cad` or `sculpt` part's param values, so one bolt file can be placed at two lengths; see [Params, seeds and variants](#params-seeds-and-variants)), and `attachTo` to parent hard-surface CAD or model parts directly under a skeleton bone or node introduced by an earlier part.
- `autoRig` rigs and skins a part at build time as `kiln rig` does, its `template`, `up`, `front`, `voxels`, `orient` and `landmarks` taking that command's flags of the same names, so a later part can take its skin with `transferSkinFrom` or hang from one of its joints with `attachTo`; what the fit guessed is reported on the part's line.
- A `sculpt` part is built as `kiln sculpt` builds the file, to its `triangles` budget with its baked maps, skin and shapes, so the assembly needs no prebuilt `.glb`. Its `build` mapping sets `kiln sculpt`'s flags of the same names (`resolution`, `smooth`, `decimate`, `targetTris`, `colorTexture`, `normalMap`, `aoMap`, `ormMap`, `aoRadius`, `aoStrength`, `pose`); `bakePBR` bakes every map at `texSize`, and a procedural `material` replaces the sculpt's own maps. `examples/goblin` builds its body this way.
- Identical materials are written once across the whole `.glb`, under the name the first part using one gives it: a CAD or sculpt material keeps the name its file declares, with a `.001` suffix when another file declares a different material under the same name. Each `cad` part is drawn as one mesh on its part node with one primitive per material, so a part costs one draw call per material rather than one per sub-part; a sub-part keeps its own node when it moves, carries a skin, morph targets or children, or a later part attaches to it, and `mergeByMaterial: false` keeps every sub-part node, for scenes that animate or pick them.
- `shapes` adds morph targets to a part in its own coordinates before it joins the assembly: an entry `preset: visemes` or `preset: arkit` generates that set on the part's face as [`kiln mesh -add-shapes`](#preset-face-shapes) does, and an entry with a `name` and `regions` is one target moving every point within each region's `radius` of its `center` by its `move`, in full at the centre and fading smoothly to nothing at the radius, regions adding where they overlap. A sculpt part's own shapes come first.
- `-scene` writes a standard NSGo Game `version: 4` `*.scene.yaml` referencing the exported `.glb` so the hybrid asset loads directly in `kiln check`, `kiln render`, `pkg/kiln`, and NSGo Game without forking the scene format.

### Modifier stacks

`kiln stack crate.glb -stack crate.modifiers.yaml -o out/crate.glb` runs an ordered list of modifiers on a model or scene and writes the result once, as Blender's modifier stack and geometry nodes do, without the intermediate files of running the commands one by one:

<!-- kiln: crate.modifiers.yaml -->
```yaml
vertexGroups:
  lid: {type: height, minY: 0.7, maxY: 1}
modifiers:
  - type: boolean
    boolean: {cutter: handle.glb, op: difference, offset: [0, 0.3, 0.5]}
  - type: bevel
    bevel: {width: 0.01, segments: 2}
  - type: catmull_clark
    catmullClark: {levels: 1, creaseAngle: 40}
  - type: attribute
    attribute: {name: edges, op: curvature}
  - type: attribute
    mask: lid
    attribute: {name: wear, op: math, math: multiply, a: edges, b: 0.5}
  - type: displace
    mask: attr:wear
    strength: 0.004
    scale: 30
```

- `boolean`, `bevel`, `remesh`, `wireframe`, `catmull_clark` and `scatter` run the engines of `kiln boolean`, `kiln bevel`, `kiln remesh`, `kiln wire`, `kiln subdiv -scheme catmull` and `kiln scatter`. Each takes its command's flags in camelCase in a block named after the step (`catmullClark` for `catmull_clark`), with the same defaults, so a step writes exactly what its command writes, though `remesh` takes every `kiln remesh` mode but `isotropic`; vectors such as `offset` are lists. `cutter`, `instances` and `densityTexture` are relative to the stack file, and `scatter` takes the per-layer flags, its instances replacing the mesh unless `includeSurface: true`.
- An `attribute` step stores one number per vertex of every visible part under its `name`: `set` a `value`; `read` a `source` channel (`joint:<name>`, `color:r|g|b|a` or `group:<name>`, as `kiln vweight` names them); `math` with `add`, `subtract`, `multiply`, `divide`, `min`, `max` or `power` of `a` and `b`, or `invert`, `abs` or `clamp` of `a`, each a number or an attribute's name, and a result past the float range is an error; `curvature` or `ao` (`samples`, `aoDistance`) as `kiln vcolor` bakes them; `noise` (`kind` `fbm`, `voronoi` or `wave`, `scale` and `seed`) from 0 to 1; or `distance` to the node `target`, 0 at `minDist` and 1 at `maxDist` (1), with `mode` and `nearest` as `kiln vweight proximity` takes them.
- A `uv_warp` step moves every UV map's coordinates as Blender's UV Warp modifier does: about `center` ([0.5, 0.5]) by `offset`, turned by `degrees` and scaled by `scale`, then by the transform from the `from` to the `to` frame, each a point or a node (`fromNode`, `toNode`), with the frame axes `axisU` and `axisV` (x and y) read as U and V; a part without UVs is left as it is.
- `mask: attr:<name>` makes a later deformer, `displace`, `shrinkwrap`, `smooth`, `lattice`, `warp`, `uv_warp` or `attribute` step act by the attribute, clamped to [0, 1], as a vertex group does; an `attribute` step's own mask blends its new values over the attribute's old ones, 0 where it had none.
- A step that changes a part's vertices, such as `subdivide`, `mirror`, `decimate` or an engine step, leaves the attributes captured before it unusable on that part, and a later step that reads one stops with an error, so capture attributes after the topology is final.
- `-json` reports each step's vertex and triangle counts and an `attribute` step's minimum, maximum and mean. A stack's output is the same on every run of one `GOARCH`.

## Reference comparison

A reference file (`*.reference.yaml`) is kiln's own format, like a sculpt file: it ties reference images to the model's space, orthographic views such as a concept sheet's front and side by their scale and anchor, and photos or drawings in perspective by the camera they were seen through, so `kiln compare` can show where a model departs from them in metres rather than by eye.

<!-- kiln: blob.reference.yaml -->
```yaml
version: 1
views:
  - view: front
    image: refs/blob-sheet.png
    rect: [0, 0, 512, 512]
    metresPerPixel: 0.0025
    anchor:
      pixel: [256, 480]
      point: [0, 0, 0]
  - view: right
    image: refs/blob-sheet.png
    rect: [512, 0, 512, 512]
    metresPerPixel: 0.0025
    anchor:
      pixel: [256, 480]
    background: '#f4f1ea'
```

```sh
kiln compare blob.sculpt.yaml blob.reference.yaml -json
kiln compare bracket.cad.yaml -ref-front front.png -ref-side side.png -json
kiln compare model.glb -ref-front front.png -ref-height 1.8 -o out/model-compare.png
kiln compare bike.scene.yaml bike.reference.yaml -target pelican -o out/pelican-compare.png
```

`kiln compare` accepts `*.scene.yaml`, `*.sculpt.yaml`, `*.cad.yaml`, `*.assembly.yaml` and standalone 3D models (`.glb`, `.gltf`, `.obj`, `.stl`). Instead of authoring a `*.reference.yaml`, you can pass raw orthographic reference images directly with `-ref-front`, `-ref-right` (or `-ref-side`), `-ref-left`, `-ref-back`, `-ref-top` and `-ref-bottom`, plus optional `-ref-height <metres>` to pin physical scale; when `-ref-height` is omitted, scale and grounding anchor are derived deterministically from the model's bounds and each reference mask's foreground bounds.

Each entry of `views` is one orthographic view: `view` is `front`, `back`, `right`, `left`, `top` or `bottom`, each at most once; `image` is a PNG or JPEG, relative to the reference file; `color` is an optional PNG or JPEG of the view in colour, the size of its rectangle and aligned with it, that `kiln project` paints from; `rect` is an optional `[x, y, w, h]` sub-rectangle of it in pixels (the whole image by default), at most 2048 px a side, so one sheet can hold several views, each with its own scale; `metresPerPixel` is the world size of one pixel; `anchor.pixel` is where `anchor.point` (a scene point, or a sculpt-space point; the origin by default) falls in the rectangle, in pixels from its top-left corner, counting pixel edges, so `[256, 480]` is the corner shared by four pixels; and `background` is the colour around the subject in an image without alpha, the rectangle's top-left pixel by default. The point's component along the view axis is ignored. A sheet whose views are drawn at different scales needs each view's own `rect` and `metresPerPixel`.

A `perspective` view, of which there may be several, has no single scale, so it takes a `camera` instead of `metresPerPixel` and `anchor`: its `position`, its `rotation` (rotX, rotY and rotZ in radians, applied as a scene object's, of a camera looking down its local -Z), its vertical `fov` in degrees and its `principalPoint` in rectangle pixels (the centre by default), with square pixels and the rectangle as its frame. Its `solve` holds the measurements [`kiln reference -perspective`](#matching-a-perspective-camera) solves the camera from. `iso`, the studio's preset three-quarter view, is refused, since it is not the camera any image was drawn through.

The framing is explicit only. The view shows `w * metresPerPixel` by `h * metresPerPixel` metres around the anchor, and nothing is fitted to the model's bounds, as `-view` and `kiln views` do: a model 10% too tall shows 10% too tall instead of being scaled back into the frame. The image's axes in each view are:

| View | Image right | Image up |
| --- | --- | --- |
| `front` | +x | +y |
| `back` | -x | +y |
| `right` | -z | +y |
| `left` | +z | +y |
| `top` | +x | -z |
| `bottom` | +x | +z |

The reference's silhouette is its pixels with alpha of at least 128 when any pixel of the rectangle is not opaque. Otherwise it is everything a flood fill from the rectangle's border, over pixels within 32 of `background` on every channel, does not reach, so the inside of a closed outline counts as solid while an outline with a gap lets the fill leak inside. The model's silhouette is exact and single-sampled: a scene through the object-ID pass, every visible object included (so pass `-target <id>` when the scene has a ground or a backdrop, which would otherwise fill the frame); a sculpt through its field itself, in sculpt space, before smoothing, which can differ from the exported mesh by up to about one voxel. Each ray is sampled at least every half voxel near the surface, as the mesh is; where `detail` makes the field steeper, a crest can be narrower than that for the same height, so the tracer also halves each stretch it cannot rule a crossing out of by the detail's bound on that steepness (its Lipschitz bound, from the layers' amplitudes, scales, octaves, flows and regions), down to a quarter of that bound's share of the half voxel. A sculpt without detail is sampled as before; one with detail takes up to about half as long again. A sculpt exported with `-center`, `-ground` or `-normalize-size` has other coordinates than its sculpt space, so compare the scene that places the `.glb` instead. The model is compared at its rest pose.

For each view `kiln compare` reports, in metres and square metres along the world axes, keyed by axis:

- `iou`: the shared pixels over the pixels of either silhouette.
- `area`: the reference's and the model's, and the model's `delta` from the reference in m² and in percent.
- `extent`: the reference's and the model's `[min, max]` on the view's two axes.
- `edges`: how far the model reaches past the reference in each direction, such as `"+y": 0.12` when it is 12 cm too tall at the top and `"-x": -0.01` when it stops 1 cm short on the left.
- `size`: the model's extent over the reference's on each axis, and `centroidDelta` the model's centroid minus the reference's.
- `regions`: the connected places where the silhouettes disagree, at most 16, largest first (`regionsOmitted` counts the rest): `over` where the model sticks out past the reference and `under` where it falls short of it, each with its `area`, its `depth` (the farthest its pixels are from the other silhouette), its `centroid`, its `pixel` (its deepest pixel, where the overlay prints its `id`), its `direction` (the unit vector from the nearest pixel of the other silhouette to the deepest: where the model sticks out, or where it must grow), and its `part`. A region less than 2 pixels deep is edge noise, such as a thick outline stroke, and is left out of the list, though it still counts in `iou` and `area`. When either silhouette is empty there is no edge to measure from, so no region is listed.

`part` is read at a model pixel: the deepest pixel of an over region, and the model pixel nearest the deepest pixel of an under region. In a scene, CAD assembly, hybrid assembly or standalone glTF model it is the `object` (scene object id, CAD part name, assembly part id or glTF node name; or `ambiguous` when two scene ids hash to one colour) and the surface `point`; in a sculpt it is the surface `point` and the two `primitives` whose own distance there is smallest, each with its `path` (`primitives[i]`, or `primitives[i]#j` for a repeat's copy), the `line` it is written on, whether its `mirrored` reflection is the nearer, and that `distance`. It is the nearest surface, not a cause: a gap in a smooth blend may belong to a neighbour, which is why two primitives are listed. When a sculpt mirrors on one of the view's axes, `part` also gives the `side` of the plane its point is on (`"+x"` or `"-x"`), and two regions of the same kind whose centroids mirror each other within 2 pixels and whose areas are within a fifth of each other are mirror images: each gives the other's `id` as `mirror`, and the smaller takes the larger's attribution reflected, the same primitives with `mirrored` flipped, so both halves of a symmetric mismatch name the primitive written in the file. A pair whose larger region names a primitive with `mirror: false` keeps its own attributions. Scenes, CAD models, assemblies and assets have no mirror plane to pair across, so their regions are attributed one by one.

For a sculpt, `-suggest` turns the regions into `kiln fit` flags: `suggest.vary` lists `PATH:DELTA` for the position and size of each region's first primitive, and of its second when that is within a pixel as near, along the world axes the region's `direction` runs on (those it has a share of at least 0.3 of): a sphere's or torus's `pos` and `radius`, an ellipsoid's `pos` and `radii`, a box's `pos` and `size`, a capsule's `a`, `b`, `radius` and `radiusB`, and a tube's `points[*].pos` and `points[*].radius`, with every component of a vector when the primitive is written in a frame or, for `radii` and `size`, turned by `rot`. A repeat's copy stands for its primitive. The DELTA is 1.5 times the region's `depth`, at least 2 pixels, rounded up to 0.1 mm, twice that for a box's full `size`, and a number several regions name keeps the largest. A number `kiln fit` would refuse, such as a `pos` the file leaves out or an anchor a snap moves, is listed in `suggest.skipped` with `kiln fit`'s reason, as is everything past 64 numbers; the text output ends with the `kiln fit` command line, with `-ref` or the same direct `-ref-*` flags. Only a sculpt's regions name primitives with numbers to move, so `-suggest` on a scene, CAD model, assembly or asset is a usage error; fit a CAD model's `params` by name.

The overlay sheet, `out/<input name>-compare.png` unless `-o` says otherwise, has one tile per view at the rectangle's size, labelled with the view and its IoU: the reference in grey, the pixels both share darker grey, the model's overshoot red, its shortfall blue, a dark 1 px outline round the model, and each listed region's id at its deepest pixel. The command exits 1 only on errors; the metrics are not judged against a threshold.

### Making a reference from a concept sheet

`kiln reference` writes a reference file, and the masks it points at, from a concept image or a turnaround sheet with the views side by side:

```sh
kiln reference robot-sheet.png -height 1.8 -views front,right,back -o refs/robot.reference.yaml
kiln reference robot-sheet.jpg -height 1.8 -views front,top -rect front=0,0,600,900 -rect top=600,0,600,900 -bg '#f4f1ea' -tolerance 24
```

It keys the background out the way `kiln compare` does: `-bg auto`, the default, by alpha when any pixel is not opaque and otherwise by colour, a flood fill from the border over pixels within `-tolerance` (32 by default) of the top-left pixel on every channel, so the inside of a closed outline stays solid; `alpha` and `corner` force one or the other, and `'#rrggbb'` names the background colour. Without `-rect` it finds the views as the runs of columns holding subject, separated by at least one empty column, left to right in `-views` order, leaving out runs with under 1% of the subject's pixels, and fails naming the runs it found when their number is not the views'; give every view a `-rect` (`VIEW=X,Y,W,H` in pixels) for a sheet laid out otherwise or with labels between the figures. In each view, parts of the subject with under 0.5% of its largest part's pixels, such as a label's letters, are dropped. `-height` is the subject's real height in metres, measured on the tallest front, back, right or left view, and sets one `metresPerPixel` for every view, as a turnaround sheet is drawn at one scale. Each view's anchor is the bottom centre of its subject for a side view and the centre for `top` and `bottom`, at the origin, so the model is expected to stand on y = 0 centred on its axis; move a view's `anchor.point` where it is not. It writes each view's mask, the subject opaque on transparent pixels cropped to the view with 8 pixels round it, as `<name>-<view>.png` beside the reference file (`out/<image name>.reference.yaml` unless `-o` says otherwise), which `kiln compare` and `kiln fit` key by alpha. Beside each mask it writes the view in colour, its background transparent, as `<name>-<view>-color.png`, which the view's `color` points at for `kiln project`. `-json` reports the keying, the scale, and for each view its `rect` in the image, its mask's size, the subject's `box`, the `anchor`, its `coverage` of the mask and the `droppedPixels`.

### Matching a perspective camera

A photo, or concept art drawn in perspective, is compared through the camera that saw it. `kiln reference -perspective` matches that camera to measurements of the image, as fSpy and Blender's camera solve do, and writes it into a reference:

```sh
kiln reference -perspective chair.png -lines x=412,380,720,431,398,120,701,210 -lines z=412,380,188,446,398,120,170,196 -origin 412,380 -scale x=412,380,720,431,1.2 -o refs/chair.reference.yaml
kiln reference -perspective chair.png -point 412,380=0,0,0 -point 720,431=1.2,0,0 -point 188,446=0,0,0.8 -point 398,120=0,0.9,0 -point 701,210=1.2,0.9,0 -point 170,196=0,0.9,0.8 -o refs/chair.reference.yaml
kiln reference -perspective refs/chair.reference.yaml -json
```

- `-lines AXIS=X1,Y1,X2,Y2[,...]` gives segments along a world axis of the model, such as a box's edges, each drawn from the axis's negative end towards its positive one, which tells the axis's direction. Two or more along each of two axes give their vanishing points, the focal length that makes those perpendicular, and the rotation (Guillou et al. 2000). Lines along all three axes also give the principal point, the orthocentre of the three vanishing points; otherwise it is `-principal`, or the image's centre. `-origin` is the pixel the world origin is at (the principal point by default), and `-scale AXIS=X1,Y1,X2,Y2,METRES` is two pixels on that axis's line through the origin and their distance. Without a scale the camera stands 10 m from the origin and the report says `scaled: false`, so a comparison judges only the shape. Lines that are parallel in the image have no vanishing point and are an error: a view that keeps an axis parallel to the image needs lines along the other two.
- Six or more `-point X,Y=PX,PY,PZ`, pixels and the model points they show in metres, solve the camera by the normalized direct linear transform, then refine its focal length, rotation and position to the least squared reprojection error, the principal point held at `-principal` or the image's centre. Points that all lie on one plane do not fix a camera and are an error.
- Given a `*.reference.yaml`, it solves each `perspective` view's `solve`, written as the flags are, in the view rectangle's pixels, and sets each `camera` in the file, keeping its comments.

From an image it writes the subject keyed out as a sheet's views are, as `<name>-perspective.png` and `<name>-perspective-color.png`, beside the reference (`out/<image name>.reference.yaml` unless `-o` says otherwise). It also writes `<name>.camera.yaml` (or `-scene`), an NSGo Game scene with one camera object per view, which renders the view when rendered at the image's size. `-json` reports each view's camera, with its `position`, `rotation`, `quaternion`, `fov` and `fovX` in degrees, `focalPixels`, `focalLength` in millimetres on a 36 mm wide sensor of the image's `aspect`, `principalPoint` and lens shift, and the `vanishing` points; and its `residuals` in pixels, each segment's distance from the line through its vanishing point, each scale point's from its axis and each correspondence's reprojection error, with their `rms` and `max`. `-overlay <png>` also draws the solved camera's ground grid and x, y and z axes, red, green and blue, over the image, with the measurements in yellow: a grid off the floor or an axis off its edges shows a solve to check.

`kiln compare`, `kiln fit` and `kiln project` then see the model through that camera. The view's report says `projection: perspective`, and its lengths are measured at the origin's depth, `metresPerPixel` being the world size of a pixel there, so they hold exactly only on the plane through the origin facing the camera.

### Painting concept art onto a model

`kiln project` paints concept images, orthographic views or perspective ones through their camera, onto a model's UV atlas, the way a texture artist projects a turnaround sheet, and writes a `.glb` sampling the baked base colour, with `<name>-basecolor.png` and the coverage map `<name>-coverage.png` beside it:

```sh
kiln project character.glb refs/character.reference.yaml -size 2048 -o out/character.glb -json
kiln project goblin.sculpt.yaml -view front=front.png -view left=side.png -mirror -o out/goblin.glb
kiln project character.glb -view front=front.png -view back=back.png -flatten -posterize 24
kiln project hero.glb -view front=front.png -view back=back.png -uv unwrap -fill texture -delight -parts -face-density 3 -o out/hero.glb
```

- The model is any file `kiln bakemaps` reads, or a `*.assembly.yaml`, built as `kiln assemble` writes it; a sculpt, alone or as a part, is built as `kiln sculpt` writes it, without its colour texture. The views come from a reference file, painting from each view's `color` image (the rectangle of `image` when it has none) inside the subject `image` keys, or from `-view VIEW=IMAGE` flags, keyed as `kiln compare` keys `-ref-*` images and placed so the subject's height is the model's, standing on its bottom centre. `-mirror` paints the side a symmetric subject's right or left view does not show from that view flipped.
- Concept art is never an exact projection, so each view is first registered to the model's silhouette: `-register similarity` (the default) scales it within `-max-scale`, turns it within `-max-rotate` degrees and moves it at most a fifth of its size to maximise their IoU, `translate` only moves it and `none` keeps the placement. `-json` reports each view's `iouBefore`, `iouAfter`, `scale`, `rotation` and `offset` in pixels, and an IoU under 0.75 after it is a `project-registration` warning.
- Each texel's surface point takes the colour of every view that sees it: in front of the camera, not hidden by other surface along the view, inside the subject. A view's weight is (normal · view)^`-sharpness`, fading out over the 12 degrees before `-max-angle` and over `-feather` pixels inside the subject's outline, so views meet without seams and background never bleeds in. What no view sees is filled by spreading the seen colours over the welded mesh and relaxing them, so an unseen side takes the colours round it rather than a flat mean, or with `-fill original` keeps the model's own colour there (its base colour, vertex colours and base colour texture, such as a sculpt's painted colours); weakly seen texels lean towards the fill. `seen`, `partial` and `unseen` split the surface's texels (green, yellow and red on the coverage map), and more than a quarter unseen is a `project-unseen` warning.
- `-uv auto` paints over the model's own UVs when every part has them inside the unit square without overlapping, keeping its other maps; otherwise, or with `-uv unwrap`, every part is unwrapped and all their charts are packed into one atlas by area, each turned to its smallest bounding rectangle and packed in either orientation with 4 texels between charts. The parts' normal, ORM, occlusion and emissive maps, such as a sculpt's baked detail, are resampled into shared atlases over the new UVs; the maps of a triplanar material and every other kind of map, such as clear coat, transmission, sheen, height or detail maps, are dropped, on either UV set, and a `bake-input-ignored` warning names each one. Cutout and blended parts keep their own base colour's alpha in the atlas and hide nothing behind them from the views. `-size` takes the sizes `kiln bakemaps` does.
- `-flatten[=S]` evens out the shading painted into the images, and into the model's own colour that `-fill original` or `texture` fills with, by an edge-preserving filter that stays within each chart, at strength S from 0 to 1. `-posterize N` quantises the atlas to N colours chosen by k-means in Oklab, listed in `palette`, for flat toon looks.
- `-fill texture` is for a generated model reduced by `kiln mesh`: it fills from the model's own base colour texture read through its source UVs at every texel, so a re-unwrapped atlas keeps the generator's detail, and gives that texture a weight of 0.15 (`-fill-weight`): it takes over at grazing angles, where concept art smears, and hands over entirely to a view whose facing weight passes twice that, so a well-seen texel, and the face and eyes at most 0.01, keep the concept's colour. Its colour regions are moved towards the views' colours where they paint them, so the two meet without patches (`-match=false` keeps them). `-delight[=S]` divides out the lighting a generator bakes into its texture: per colour region, grouped by chromaticity so shading does not split a material, it fits the log brightness to the surface normal and ambient occlusion and removes that fit at strength S towards the median facing, lifting shadows and darkening baked highlights, keeping the hue, reported in `delight`.
- `-parts` splits a character into hair, skin, face, eyes and cloth parts, each with its own material, from the head and face [`kiln mesh -add-shapes`](#preset-face-shapes) finds and the colours of the crown and cheeks; hair colour a generator painted onto the jaw and neck becomes skin, while a lock standing off the skull beside or in front of the face stays hair. Each view then paints the hair, skin and cloth only from its own pixels of that part, each part registered on its own (`parts` in each view's report), and, with `-fill texture`, hair and skin colour that crossed the hair line in the generator's texture is mended. It writes `<name>-parts.png`, and refuses a skinned or morphed model, whose split would break its weights. `-face-density F` gives the face and eyes F times the texel density of the rest of the atlas, unwrapping the model, so it excludes `-uv keep`.
- `-face-texture` paints the face into a texture of its own, `<name>-face-basecolor.png`: a generated model's atlas gives the head few texels, so the eyes, lashes and brows blur. The face is the face and eyes parts with `-parts`, else the surface about the eyes, brows and mouth found painted in the atlas, which takes a material of its own; it is unwrapped afresh at twice the finest view's pixel density, from the views as drawn rather than flattened, and the atlas stays as it was. `kiln character` uses it unless the parts' own face replaces the model's.
- `-face-eyes` adds to the face texture the front view's eyes redrawn as resolution-independent art: a concept gives an anime eye a few dozen pixels, so even at twice its density a close-up shows its lash line, iris rim and highlights soft. Where the concept's eye crosses from one of those to its surroundings the edge is drawn as a curve anti-aliased over the texel, each side in its own colours, while the iris's gradient, the pupil and everything without a clear edge stay as painted, so the eye keeps the concept's design; the face texture doubles its density for them. An eye that does not read as one is left as projected, with a warning. `kiln character` uses it with `-face-texture`.
- An unseen region is only as good as the views around it: give a back view for a character's back, and with only a front and back keep a textured model's sides and top with `-fill original`.

### Fitting to references

`kiln fit` turns what `kiln compare` measures into numbers: it moves the numbers of a sculpt (`*.sculpt.yaml`) or parametric CAD file (`*.cad.yaml`) that you name, each within a range you give, until the model's silhouettes match the reference images as closely as they can, and writes them back into a copy of the file. It accepts either `-ref <file.reference.yaml>` or the same direct `-ref-front`/`-ref-side`/etc. flags (with optional `-ref-height`) as `kiln compare`, framing each view once before the search starts so the search cannot shrink or move the frame to score better.

```sh
kiln fit blob.sculpt.yaml -ref blob.reference.yaml -vary 'primitives[0].pos:0.05' -vary 'primitives[2].points[*].radius:0.01' -json
kiln fit blob.sculpt.yaml -ref blob.reference.yaml -vary 'primitives[1].rot[2]:10' -o blob.sculpt.yaml
kiln fit housing.cad.yaml -ref-front front.png -ref-side side.png -ref-height 0.12 -vary 'params.width:20' -vary 'height:15' -json
```

For `*.cad.yaml`, each `-vary PATH:DELTA` targets a plain numeric parameter under `params:` (`params.width:20` or shorthand `width:20`) or a direct numeric part field (`parts[0].height:10`, `parts[body].size[0]:10`, `parts[body].move:5`), with `DELTA` in the CAD document's declared `units` (or degrees for rotation/angle fields). Expression-only values are refused with line-accurate errors; expressions that reference fitted `params.*` stay intact and re-evaluate automatically during search and after splicing. Output defaults to `out/<name>.fit.cad.yaml`.

For a sculpt, `-auto` adds the flags `kiln compare -suggest` derives from the same references, less the numbers a `-vary` already names, which keep their own range, so `kiln fit blob.sculpt.yaml -ref blob.reference.yaml -auto` needs no paths at all; the report's `auto` lists the flags it added and the numbers it skipped, and with nothing to vary it fails rather than writing the file unchanged. A CAD model's parameters are not attributed to regions, so `-auto` is a usage error there. Each `-vary PATH:DELTA` names numbers by the field paths diagnostics use, and the most each may move from its value in the file: metres, or degrees for `rot`, whose values the file keeps in radians. `primitives[3].pos` is all three components and `primitives[3].pos[1]` one; `[*]` is every index of a list, such as `primitives[12].points[*].radius`. The numbers kiln fit varies are those that shape a primitive's surface: `pos`, `radius`, `radiusB`, `tubeRadius`, `radii`, `size`, `round`, `a`, `b`, `rot` and `k`, each only on a shape that uses it, and a tube point's `pos`, `radius` and `width`. Everything else is a usage error that names this list, as are a repeat's copy (`primitives[i]#j`, which the repeat derives), a paint primitive, an anchor surface snapping moves (a snapped primitive's `pos`, a snapped capsule's `a`, a snapped tube point's `pos`), which the snap would put back, a key the file does not write (write it out at its current value first), a number that is not a bare integer or decimal written in place (quoted, tagged, or reached through an alias or a `<<` merge key), a number named twice, more than 64 numbers in all, a `DELTA` that is not positive, `-size` outside 32 to 512 and `-max-evals` outside 1 to 20,000. A length or size that must stay positive is kept at 0.1 mm or more.

The search compares masks at most `-size` pixels (128 by default) on their longest side: each view's rectangle shrinks by the smallest whole factor that fits, a block of the reference counting as silhouette when half of it is. The cost of a view is every model pixel outside the reference weighted by its distance from the reference, plus every reference pixel the model misses weighted by its distance from the model, over the reference's area, so it keeps falling while a part that misses the reference altogether moves toward it, where IoU stays flat; the views count equally. The search is a compass search: it visits the numbers in `-vary` order and tries each one's step up, then down, keeping the first that lowers the cost; after a sweep that keeps none it halves every step. Steps start at half of `DELTA` and stop below half a pixel for lengths, or the turn that moves the model's extent by half a pixel for `rot` (at least 0.05°), or when `-max-evals` evaluations (400 by default) are spent; there is no time limit and no randomness, so the same files give the same result on every machine of one architecture. A sculpt evaluation traces its silhouettes on every core, and a CAD evaluation rasterises its triangles on one core; the result does not depend on how many cores there are. The values the search moved are then rounded to 0.1 mm (0.0001 rad for `rot`) and scored again, so the reported result is what the written file gives; a number it never moved keeps its exact value and text, and when rounding loses the whole gain every number keeps its own. After each sweep it writes a line such as `kiln fit: sweep 7  evals 182/400  cost 0.0412  iou 0.873  max step 0.0025 m` to stderr, the IoU being the views' mean at the search's resolution, so stdout keeps only the result, one JSON document with `-json`.

The output, `out/<name>.fit.sculpt.yaml` unless `-o` names another file or the input itself, is the input with only the fitted numbers' bytes changed: comments, key order, flow or block style and a generated JSON layout stay as they were. The report gives the evaluations used and `evalsPerSecond`, the rate the search made them at, which tells how long a larger `-max-evals` or `-size` would take on the same machine, `converged` and `stopReason` (`converged` or `budget`), the cost before and after, and for each view its cost and its IoU before and after, the IoU measured at the reference's own resolution exactly as `kiln compare` measures it. `params` is the patch: each number's `path`, the `line` and `column` it is written at, its `unit`, its value `before` and `after`, the change, its range `lo` to `hi`, `atBound` and `unobserved`. A sculpt a script generates gets regenerated, so apply the patch to the script rather than keeping only the rewritten file.

Silhouettes leave a lot unsaid, so fit narrowly:

- Fit what the views see. A depth along the only view's axis changes no silhouette (`fit-param-unobserved`), and a part hidden behind another in every view cannot be told apart. Give each number a view that shows it.
- Vary a few parts at a time, the ones `kiln compare`'s regions point at, with small ranges. Many coupled numbers, such as a tube point's position against its radius, can match the outline with a lumpy shape; a narrow `DELTA` keeps the search near what you meant.
- A number that ends on the edge of its range (`fit-param-at-bound`) wanted to go further: widen its `DELTA` only after checking the reference's scale and anchor, since a wrong `metresPerPixel` pulls every size the same way.
- Render the result and compare again: the cost measures outlines, not whether the shape reads right.

The loop is author, `kiln compare`, `kiln fit` with narrow ranges on the parts the regions name, then render and compare again.

## 2D scenes

A scene file with no 3D content, no `environment` and no object with a `camera`, `light`, `mesh`, `model`, `gridMap`, `terrain`, `csg`, `path3d`, `posZ`, 3D rotation or `scaleZ`, that draws sprites, particles or a tilemap or sets `virtualWidth` and `virtualHeight`, is a 2D scene, as NSGo Game decides it; every scene before version 4 is one. `kiln render`, `frames`, `inspect` and `check` take it, with `-size`, `-ss`, `-anim`, `-fps`, `-loop`, `-t`, `-frame`, `-transparent`, `-json`, `-o` and, for `frames`, `-range`, `-only`, `-gif`, `-mp4` and `-sheet`; the 3D flags and the other commands refuse it with a usage error. [The hop example](../../../apps/kiln/examples/hop/README.md) is a complete one.

- Kiln builds it with NSGo Game's `sceneformat.Build` and draws it with `BuiltScene.Draw` into NSGo Game's software canvas rasterizer. The virtual viewport (`virtualWidth` x `virtualHeight`, from the top left, through the scene's `camera`) is scaled uniformly to fit `-size` and centred; the rest is `backgroundColor`, or kiln's clear colour when the scene has none. Sprites are sampled nearest, so pixel art stays crisp at a whole-number scale.
- A sprite's `atlas` names a TexturePacker (JSON Hash or Array) or Aseprite JSON atlas without its `.json`, by its base name or its path from the project root, and the atlas's `meta.image` names its PNG relative to the JSON. The project root is the nearest directory above the scene holding a `game.yaml`, else the scene's own directory. `kiln sprite` writes an atlas a 2D scene can name.
- The cutscene plays 2D tracks: camera clips `hold`, `pan` and `follow`, actor clips `walk`, `drop`, `patrol` and `state`, animation clips keying 2D properties such as `sprite.frame`, activation, driver and control tracks. A 3D action is `anim-rejected` and a target the scene lacks is `anim-node-missing`, each on its line.
- The scene's findings are its schema, parse and build: an atlas the project lacks is `missing-asset` on the sprite's `atlas`, a frame the atlas lacks is `build-failed` on its `frame`, and the object is left out so the rest still builds. A frame in which every pixel is the background is `empty-render`. The 3D lints and the framing, IK and seam checks do not apply.
- `inspect` reports the virtual size, the counts of objects and sprites, each layer, the 2D camera at the pose, `-track` positions (`x`, `y`) at every frame and, with `-render`, the frame's pixel hash.

### Sprite sheets

`kiln sprite` bakes 3D scenes into one sheet and atlas for a 2D game, and `kiln.BakeSprite` does the same from Go. The default atlas is TexturePacker's JSON Hash with Aseprite frame tags and slices, which NSGo Game's `sprite.LoadAtlas` reads; `-atlas-format kiln` lists every frame with its subject, clip, direction, points and boxes for tools of your own, and `sprite.LoadAtlas` does not read it.

```sh
kiln sprite hero.scene.yaml -anim idle=idle.cutscene.yaml -anim walk=walk.cutscene.yaml -loop=walk \
  -dirs 8 -mirror -points hand_r,muzzle -hitboxes body -size 64x64
kiln sprite props.scene.yaml -subjects sword,shield,potion -dirs 1 -ppm shared -size 32x32
```

- Repeating `-anim name=file` puts several clips in one atlas. Frames are named `<clip>_<direction>_<NNNN>` and each clip and direction is a tag `<clip>_<direction>`, played for `1/-fps` a frame; `-loop` loops every clip, `-loop=walk,run` only those, and the others play once. Every clip of a subject shares its scale and anchor.
- `-clip walk` bakes a model file's own clip in place of `-anim`, by name or index as `kiln frames -clip` plays it, and repeating it puts several in one atlas under their names: `kiln sprite hero.glb -clip idle -clip walk -loop=walk`. A model with clips and neither flag is baked at rest with a `sprite-clip-unplayed` warning.
- `-subjects` packs object ids of the scene, each framed alone, or scene and model files, named by file, under the same cameras. A subject's frames are named by its id, with the direction when `-dirs` is above 1 and the clip and frame number when animated. Each is fitted to its cell unless `-ppm` fixes the pixels per metre or `-ppm shared` takes the largest scale at which every subject fits, so props keep their relative size. Subjects from different scene files keep their own lights; `-studio` gives them one rig.
- `-points` projects objects or bones into every frame as named points, which `sprite.Frame.Point` returns in pixels of the untrimmed cell. `-hitboxes` records each listed object's projected bounding box as a rectangle in the frame's `shapes`, in the order listed.
- `-mirror` renders the directions from the front round to the back and records the others as frames with `flipX` that reuse the mirrored pixels, for subjects symmetric left to right. `sprite.LoadAtlas` gives them `FlipX`, so a sprite draws them mirrored with their pivot, points and shapes, which the atlas records as those of the picture it reuses. `-start-angle` must put every direction's mirror image among the directions.
- `-motion-vectors` bakes `<out>_motion.png`, each pixel's exact screen-space motion to the next frame, encoded as `kiln smokesim`'s (R and G = 0.5 + the offset as a fraction of the cell / (2 × `motionRange`)), so one Niagara or VFX Graph material blends the frames of both; `kiln texmotionvec` estimates one by optical flow for a sheet with no scene behind it.
- `-normal-map`, `-depth-map`, `-emission-map` and `-mask-map` bake companion sheets, `<out>_normal.png`, `_depth.png`, `_emission.png` and `_mask.png`, rendered from the same cameras and packed into the same trimmed rectangles, with the beauty sheet's alpha, and the atlas names them (`normalAtlas`, `depthAtlas`, `emissionAtlas`, `maskAtlas`). The emission sheet is `kiln render -passes emission`, each surface's emissive colour in sRGB clipped at 1 and black where nothing glows, for a bloom or glow layer; the mask packs R = metallic, G = roughness and B = material id (1 + the material's index in its scene file, 0 where nothing is drawn), which `maskChannels` records, for a Unity URP 2D `_MaskTex` secondary texture or a shader of your own. Neither is engine-specific: NSGo Game's `lights2d` takes no emission or mask input, so a game draws them itself.
- A model whose clip `kiln smear` baked at the sheet's `-fps` draws its smear frames, stretched limbs or ghost copies, in the frames they belong to.
- The atlas records what rendered it, `device`, `deviceBackend`, `deviceAdapter` and `goarch` (in `meta` of a TexturePacker atlas). `sprite` defaults to `-device cpu`, so a sheet is the same on every machine of an architecture; `-device gpu` or `auto` is faster, but its pixels depend on the GPU and driver.
- `-projection isometric` or `dimetric` sets `-elevation` to a true isometric (35.264 degrees) or a 2:1 dimetric (30 degrees) view, the angles of `kiln render -view isometric` and `dimetric`, so sprites match tiles drawn the same way; with `-start-angle 45` a subject's ground edges along X and Z line up with the tiles. It needs `-ortho`.
- `-cutout side|front` turns a rigged character into a cutout ("paper doll") for skeletal 2D animation instead of a sheet of whole frames: `kiln sprite -cutout side hero.glb` writes `hero-cutout.png`, a Spine 4 skeleton (`.spine.json` with `.atlas`) and an NSGo Game `skeletal` rig (`.skel.yaml` with the TexturePacker `.json` its frames come from). Each joint that weighs most on some triangles gets a part, those triangles drawn alone in the rest pose; a seam therefore follows the triangles, and a part may show holes where a nearer part covers it. Bones sit at the joints projected orthographically, pivots at the joints, and slots draw from the farthest part. Every glTF clip of the model becomes an animation keyed `-fps` times a second: translations follow the projected joints, rotations the twist of each joint about the view axis, so a turn out of the picture's plane foreshortens a limb without turning its picture.

### Animated impostors

`kiln animimpostor` bakes a skinned model's glTF clips into flipbook atlases for crowds and distant characters, which a game draws on one card instead of the skinned mesh: every view of every frame, with a normal atlas and, with `-depth`, a depth atlas for parallax or depth-offset blending.

```sh
kiln animimpostor hero.glb -clips idle,walk -views 8 -frames 8 -size 64x128 -o out/hero-crowd
kiln animimpostor hero.glb -layout hemi -views 6 -fps 10 -size 64x64 -ktx2
kiln animimpostor hero.glb -clips walk -views 8 -depth -shader unity-hlsl,godot,wgsl -shader-out out/shaders
```

- `-layout yaw` renders `-views` cameras around the vertical axis at `-elevation`, for upright characters on a card that turns about Y; `hemi` and `octa` render an N x N octahedral grid over the upper hemisphere or the whole sphere, decoded as `kiln billboard -mode octahedral` decodes it.
- One framing serves every view and frame, so the character neither rescales nor swims; the pivot, the root's rest position at the lowest foot, sits at the same pixel of every cell.
- `-root-motion in-place` (the default) keeps the root's X and Z at rest in every cell and writes each frame's travel from the clip's start to `rootMotion` in `impostor.json`, with `cycleMotion` and `speed` per clip; `keep` leaves the travel in the pictures. The root is the highest animated node with a translation channel, preferring one named root, then hips or pelvis, or `-root-node`.
- A frame is a block of one cell per view; blocks fill each page row by row, and frames past `-max-atlas` go on more pages of the same size, the layers of a texture array. A cell's texture coordinates are `frames[f].uvOffset + views[v].uvOffset + uv * cell.uvScale` on page `frames[f].page`.
- `impostor.glb` is a card, `-mesh quad` or `cross`, with the pivot at its origin, showing the front view's first frame through an alpha-masked material.
- `-shader unity-hlsl,unreal-hlsl,godot,wgsl` writes runtime shaders into `<-o>/shaders` or `-shader-out`, generated with `kiln billboard`'s templates, so they share its constants and engine axes. Each picks the nearest yaw view, or blends the two nearest with `-shader-blend` (the default), or blends three grid views through the octahedral mapping. It plays clip `Clip` at `TimeOffset + Speed × Time` seconds, the frame `floor(t × fps)` wrapping or holding by the clip's `loop`, and samples the cell's page, relit from the normal atlas and offset by depth. Unity takes the three from a `MaterialPropertyBlock` or instanced properties, Unreal from `PerInstanceCustomData` 0 to 2 or Custom Primitive Data, and Godot from `instance uniform`s on its own `TIME`.
- `impostor.scene.yaml` draws one card per clip with `shaders/kiln_anim_impostor.wgsl` through `impostor.material.yaml` and needs a `-mesh`. Each card plays at the scene time, its clip picked by `kiln_clip` in its `shaderParams`, where `kiln_time_offset` and `kiln_speed` stagger it. The WGSL binds each page as its own texture, at most 16 across the albedo, normal and depth atlases.
- `-scene-sprites` writes the scene as `sprite3d` flipbooks instead: `impostor.sprites.png` holds every frame from each view direction, and each clip plays its `range` of frames from the `directions` the camera sees it from.
- `animimpostor` defaults to `-device cpu`, so the atlases are the same on every machine of an architecture.

### Slicing a drawn sprite sheet

`kiln spriteslice` finds the frames of a sheet made elsewhere, by an artist, a store or `kiln gen image`, by their opaque regions rather than a grid, as Unity's automatic slicing does, and writes an atlas that `sprite.LoadAtlas`, `kiln texspritelight -atlas` and engines read.

```sh
kiln spriteslice -in hero-gen.png -o sprites/hero.json -clips idle,walk,attack -loop=idle,walk -pivot baseline -overlay check.png
kiln spriteslice -in props.png -o sprites/props.json -min-area 64 -merge-gap 6
```

- `-key auto` keeps the sheet's alpha when any pixel is not opaque, and otherwise keys out the colour of its corners as `kiln texchroma` does. A colour key clears every pixel near that colour, inside a figure too, so generate on a backdrop the art does not use. The keyed sheet, holding only the frames' pixels, is written as the atlas's name with `.png` (or `-sheet`), and the atlas names it.
- A frame is an 8-connected region of pixels above `-threshold` alpha. Regions whose boxes are fewer than `-merge-gap` pixels apart merge, so a detached sword tip or spark stays with its figure; a region smaller than `-min-area` only joins a frame within that gap and is dropped otherwise, so a speck never bridges two frames.
- Frames are read in rows, top to bottom, each left to right; a frame joins a row when it shares at least half the height of the shorter. `-rows-as-clips` or `-clips` makes each row a clip, an Aseprite frame tag played at `-fps`.
- Every frame stays where it is on the sheet, listed as trimmed from one cell all frames share, with its anchor on the cell's pivot. `bottom-center` anchors each frame under the middle of its lowest pixels, which a weapon held out does not move; `baseline` lowers that anchor to the bottom of the frame's row, so a jump keeps its height above the ground; `centroid` takes the alpha-weighted centre, for effects.
- `-overlay` writes the sheet with each frame's box in its row's colour and its anchor marked, to check the slicing before importing it.

### Rotating pixel art

`kiln rotsprite` rotates pixel art by any angle with RotSprite, the method Aseprite uses. It adds no blur, as bilinear filtering does, and fewer jaggies than nearest-neighbour. Every output pixel is a colour of the input or transparent.

```sh
kiln rotsprite ship.png -angle 30 -o ship-30.png
kiln rotsprite ship.png -angles 0:360:22.5 -cols 8 -o sprites/ship-dirs.png
kiln rotsprite sword.png -angles 0,45,90,135 -pivot 3,28 -crop -o sprites/swing.png
```

- The sprite is enlarged 8 times with three passes of Scale2x, rotated with nearest-neighbour sampling, and shrunk back with one sample per 8x8 block. The sample's place in the block is chosen once per rotation, as the place where most blocks show their commonest colour, so one-pixel lines and outlines keep their width. Multiples of 90 degrees move pixels exactly, and 360 degrees returns the input.
- Positive angles turn counter-clockwise on screen. `-pivot x,y` sets the centre of rotation in pixels from the image's top left corner; the default is its centre, `w/2,h/2`.
- The canvas grows to hold the rotated sprite unless `-crop` keeps the input's size. Fully transparent pixels count as one colour, and partly transparent pixels are kept as colours of their own, never blended.
- `-angles` takes `start:stop:step`, with the stop left out, or a list. It writes a sheet with one cell per angle, `-cols` to a row, every cell the same size with the pivot at the same place. A JSON file beside it (`-meta`, default the sheet's name with `.json`) lists each frame's angle and rectangle, the cell's pivot, and where the cell lies on the input's canvas.
- `-tolerance` lets opaque colours that differ by up to that much per channel match while enlarging, for art with near-duplicate shades. Inputs are limited to 512x512 pixels.

### Colour cycling

`kiln colorcycle` animates one indexed picture by cycling ranges of its palette, as Deluxe Paint, GrafX2 and Aseprite do and as Mark Ferrari's water and fire scenes do. Pixels keep their palette index and only the colours move, so falling water, flowing lava and shimmer cost one image.

```sh
kiln colorcycle cave.png -range 4:9:10 -range 10:15:4 -range 18:21:3:rev -o sprites/cave.png
kiln colorcycle cave.png -range 4:9:10 -range 10:15:4:pingpong -blend -o cave.gif
kiln colorcycle cave-rgb.png -palette cave.hex -range 4:9:10 -runtime gpu/
```

- `-range start:end[:rate[:dir]]` cycles indices `start` to `end` at `rate` steps per second (default 10, up to three decimals). `fwd`, the default, moves each colour to the next index, `rev` to the previous one, and `pingpong` forward by one less than the range's length and back. Repeat `-range` for more ranges; they must not overlap, and indices outside them never change.
- An indexed PNG keeps its own palette. Any other image, or an indexed one with `-palette`, has each colour mapped to the nearest colour of a `.hex`, `.gpl`, `.pal` or `.png` palette, as `kiln sprite -pixel-art -palette` does, the earlier colour on a tie; pixels less than half opaque get one transparent entry added after the palette. Give an indexed PNG when the palette repeats a colour in different ranges.
- `-blend` moves ranges smoothly: each colour is mixed between the two colours it lies between, so it never leaves its neighbours' span. Without it colours move a whole index at a time.
- By default the command writes one loop at `-fps` (default 12): the frames after which every range is back at its start, the least common multiple of their periods. A loop longer than `-max-frames` (default 256) is cut short with a `loop-seam` warning, as are `-frames` or `-seconds` that are not a whole number of loops.
- `-o` ending in `.png` writes the frames as a sheet, `-cols` to a row (default one row), with an atlas JSON beside it (`-meta`; `-format texturepacker` for NSGo Game's `sprite.LoadAtlas`) listing each frame's rectangle and duration. Ending in `.gif`, it writes a looping GIF whose frames keep the picture's indices with a palette each, so no colour is approximated; a GIF has one transparent colour, so palette colours less than half opaque show as transparent.
- `-runtime <dir>` also writes, or without `-o` only writes, what cycles the picture on the GPU: `<name>-index.png`, whose red channel is each pixel's palette index, `<name>-palette.png`, the palette as one row, `<name>.colorcycle.wgsl`, an NSGo Game custom material taking the two textures as `cycle_index` and `cycle_palette` and cycling at the scene time × `cycle_speed` + `cycle_offset` seconds, float params a scene object can set in `shaderParams`, `<name>.colorcycle.gdshader`, a Godot 4 `canvas_item` shader for a `Sprite2D` showing the index texture, and `<name>.colorcycle.json` listing them with the ranges. Load both textures as linear data without mipmaps; the shaders read them texel by texel.
- Output depends only on the picture, the palette and the flags: positions are exact fractions and blends integer arithmetic. Images are limited to 1024x1024 pixels and runs to 1024 frames.

### Pixel art lint

`kiln pixellint` checks pixel-art sprites for the mistakes pixel artists look for by eye. It reads a PNG, a sprite sheet's atlas JSON (`kiln sprite`'s, `kiln rotsprite -angles`' or any with `image` and `frames` of `x`, `y`, `w` and `h`), or a directory of PNGs at any depth, and lints each sprite on its own.

```sh
kiln pixellint hero.png -palette endesga-32.hex -overlay hero-lint.png
kiln pixellint sprites/ -max-colors 16 -strict
kiln pixellint sheet.png -cell 32x32 -rules orphans,jaggies,doubles -report sarif -report-out pixellint.sarif
```

| Rule | Severity | Flags |
| --- | --- | --- |
| `palette` | error | Colours outside `-palette`, or past `-max-colors` (32) without one: the rarest colours' pixels. |
| `orphans` | warning | Single visible pixels whose colour matches none of their 8 neighbours. |
| `jaggies` | warning | Steps of the outline of the pixels at least half opaque that break their staircase's rhythm, such as 1-2-1-3: a step longer or shorter than both neighbours, unless it alternates with them by one pixel as a straight line does. |
| `doubles` | warning | The corner pixel of an L in a 1-pixel line, whose two neighbours already touch diagonally. Square corners are kept. |
| `mixels` | error | Pixels off the art pixel grid, and sprites upscaled by a factor that is not a whole number. |
| `aa-edges` | warning | Semi-transparent pixels beside clear ones, and outline pixels that blend the outline colour into the fill. |
| `banding` | warning | A band of one to four pixels of a shade between a darker and a lighter one that keeps its width along a stair-step for three rows or more. |

- `-scale auto` finds the art pixel size as the largest scale dividing the run-length GCD of most rows and columns, and the grid's offset from the runs' starts; `-scale N` gives it. The other rules then see one sample per art pixel, so a 2x orphan is one issue. At 1x, colour changes one or two pixels apart in a regular rhythm reveal a non-whole-number upscale.
- `-palette` reads `.hex` as Lospec exports it, GIMP `.gpl`, JASC `.pal` or a `.png` of the colours, as `kiln sprite -pixel-art -palette` does.
- Errors fail the run, and `-strict` fails warnings too. A rule reports at most 100 issues per sprite and counts the rest; `-json` lists each issue's rule, severity, first pixel, pixel count and up to 64 of its pixels in image coordinates.
- `-overlay` draws one input enlarged by `-zoom` with nearest-neighbour sampling over a checkerboard, and outlines each flagged art pixel in its rule's colour: palette magenta, orphans red, jaggies orange, doubles yellow, mixels cyan, aa-edges blue and banding green.

### Stacked sprites

`kiln spritestack` cuts a model into the layers of a stacked sprite, the pseudo-3D of SpriteStack.io and of GameMaker, Godot and Unity top-down games: the game draws a model's top-down cross-sections from the bottom up, each turned by the object's angle about the same pivot and a pixel above the one below, so turning one angle turns a solid-looking object without a sheet per direction.

```sh
kiln spritestack tower.cad.yaml -size 48 -preview
kiln spritestack car.glb -ppm 32 -layer-height 0.05 -cols 16 -res-path res://props
kiln spritestack beach.scene.yaml -target pelican -size 48
kiln spritestack crate.vox -vox-scale 2 -step 2
```

- Each layer is a slice of the model's height seen from above, its front (+Z) at the bottom of the image, coloured from the model's materials, vertex colours and base colour textures at the surface nearest each filled pixel; empty space is transparent. A pixel inside a closed part (one material of one object) takes its colour from that part's surface or an open surface on it, never another closed part's, so where parts meet or overlap neither speckles the other.
- `-size` is the width in pixels of the model's longer horizontal side, `-ppm` pixels per metre instead. Layers are one pixel thick unless `-layers` cuts the height into that many or `-layer-height` sets their thickness.
- A closed part is solid inside, even where an open surface crosses it; an open surface fills only the pixels its faces cross, and a vertical sheet thinner than a pixel does not show from above.
- A scene is sliced without its stage, the objects flat along an axis such as a ground plane, floor, wall or backdrop, which the result lists as `skipped`, unless the stage is all there is. As in `kiln sprite`, `-target` slices one object and its children, `-isolate` the objects named, stage included, and `-hide` leaves objects out.
- A `.vox` file is sliced voxel for voxel: one voxel layer is one image layer and one voxel one pixel in its exact palette colour, and the resolution flags are refused. `-vox-scale 2` makes each voxel 2x2x2 pixels and `-vox-scale 1/2` keeps the middle voxel of each 2x2x2 block, so colours stay exact either way.
- The sheet `<out>.png` lays the layers bottom first, left to right, in one strip or `-cols` to a row. `<out>.json` gives the layer count and size, the order, each layer's rectangle and drawing offset (`-step` pixels up per layer), the pivot (the layer's centre) and the scale, with how to draw it in `manual`: a GameMaker Draw event loop and how to use the Godot files. `<out>.gd` and `<out>.tscn` are a Godot 4 `Node2D` that draws the stack; its `angle` turns it, while the node's own rotation would turn the step off the vertical.
- `-preview` writes `<out>-preview.png`, the stack drawn as a game draws it at each of `-preview-angles`, through NSGo Game's software canvas, `-preview-scale` screen pixels to a layer pixel. Nothing renders on a GPU, so every file is the same on every run on one architecture.

### Aseprite files

`kiln aseprite import` reads an `.ase` or `.aseprite` file without Aseprite installed and writes the atlas and sheet Aseprite's own sprite sheet export would, which `sprite.LoadAtlas`, `kiln spritephysics`, `kiln texspritelight -atlas` and engines read; `kiln aseprite export` writes any sprite atlas back as an `.aseprite` file a pixel artist can open, so a sheet goes back and forth between Kiln and Aseprite.

```sh
kiln aseprite import hero.aseprite -o sprites/hero.json -layers visible
kiln aseprite import hero.aseprite -o sprites/hero-parts.json -split-layers -layers body,arm
kiln aseprite import hero.aseprite -o sprites/hero.json -states anim/hero.states.yaml -states-sim
kiln sprite hero.scene.yaml -anim walk=walk.cutscene.yaml -size 64x64 -o out/hero.png
kiln aseprite export out/hero.json -o hero.aseprite
```

- Every frame is flattened as Aseprite draws it: back to front in layer order adjusted by each cel's z-index, at each layer's blend mode and its opacity times the cel's, with groups composited on their own when the file says so, all 19 blend modes following Aseprite's new blenders. Indexed pixels take their palette colour, the transparent index clear except on the background layer; grayscale becomes grey. Reference layers are never drawn.
- `-layers visible` draws what Aseprite shows, `all` the hidden layers too, and names draw only those layers and the layers inside those groups. `-split-layers` packs each drawn layer's frames on their own, named `<file>_<layer>_<NNNN>`, with every tag repeated as `<tag>_<layer>`.
- Frames keep their own durations; tags keep their direction (forward, reverse, ping-pong and ping-pong reverse), repeat count, colour and user data text, and a tag that does not say how often it repeats loops. Slices keep every key, 9-slice centre and pivot, which `sprite.LoadAtlas` turns into insets and named points; layers are listed in `meta.layers`. User data properties are kept in an exported file but not in the atlas.
- Raw, compressed and linked cels are read, and tilemap cels from a tileset kept in the file, flips included; a tileset in an external file is refused by name.
- `-states <name>.states.yaml` also writes the NSGo Game 2D animation state machine the tags make, as Unity's Aseprite Importer builds an Animator Controller, and each tag's clip beside it as `<name>_<tag>.animation.yaml`, played as `animclip.FromAsepriteTag` plays the tag. Each tag becomes a state of its name, its clip referenced from the nearest directory up with a `game.yaml`, `nsgo.yaml` or `go.mod`, as `game check` resolves it.
- A tag's name, ignoring case, spaces, `-` and `_`, gives its state a role: idle, walk, run, jump (also jump start), fall, land, attack (attack1 to attackN chain as a combo on each `attack` press), hurt (also hit), die (also death), crouch, dash and climb. The roles get the parameters NSGo Game's `animclip.InputDriver` feeds (`move.x`, `velocity.y`, `on_floor`, and the `jump`, `attack` and `hurt` triggers) plus `dead`, `crouch`, `dash` and `climb` for the game to set, declaring only those a transition reads.
- idle, walk and run switch on `|move.x|` above 0.1 and 0.6; jump falls once `velocity.y > 0` and lands on `on_floor`; attack, hurt, dash and land return when their clip ends, to fall in the air or to the state for the current speed; any state goes to hurt on `hurt` and to die on `dead`, which nothing leaves. A tag that loops in Aseprite plays once in a role that must end, and other tags keep their repeat count and direction.
- `-scene <name>.scene.yaml` also writes an NSGo Game 2D scene as large as the canvas with one object, named after the file, whose sprite shows the entry state's first frame from the atlas, drawn about each frame's `-pivot`, and whose built-in `animator` component plays the state machine from its entry. The atlas is named by its path from the project, so `-scene` needs a `texturepacker` atlas `.json` in the same project as the scene and the state machine, outside the directories NSGo Game skips. The game builds the scene, calls `animclip.NewAnimator` for the object and drives it with parameters or the `animator.setState` and `animator.trigger` handlers.
- A tag whose name matches no role, or a role another tag took, becomes a state without automatic transitions. `-states-map` names a `*.statesmap.yaml` (`kiln spec statesmap`) that sets roles, the entry, loops and the thresholds by exact tag name. `-states-sim` plays a scripted run of walking, running, a jump, a double attack, damage, crouching, a dash, a climb and death through the machine, headless, and reports the states it visits; `-json` lists the states, parameters, transitions and unmapped tags.
- Export rebuilds each frame's untrimmed cell, mirroring `-mirror` frames, as a cel of one layer trimmed to its opaque pixels, links a frame whose picture repeats an earlier one, and gives a sprite of at most 256 colours its palette. Tags are the atlas's own, or one per clip and direction as `kiln sprite` tags them, played once unless the clip loops; `-points` become one-pixel slices pivoted on their pixel and `-hitboxes` slices of their bounds.

### Photoshop and OpenRaster files

`kiln texatlas` imports a layered Photoshop `.psd` or OpenRaster `.ora` file (Krita, GIMP, MyPaint) without either program installed, as Unity's 2D PSD Importer and Spine's PhotoshopToSpine do: each shown pixel layer becomes a sprite trimmed to its opaque pixels that keeps its place on the canvas, packed onto one sheet, beside other sprites or alone. `kiln rig2d -in` reads the same files.

```sh
kiln texatlas hero.psd -out-dir sprites -name hero -layer-names -atlas-format phaser -rig2d sprites/hero.skeleton.yaml
kiln rig2d -in hero.psd -skeleton sprites/hero.skeleton.yaml -engine spine,godot -o rigs/hero
kiln texatlas hero.psd icons/ -out-dir out -groups flatten
```

- `.psd` files are read in RGB or grayscale at 8 or 16 bits per channel (16-bit samples rounded to 8), with raw, PackBits and ZIP channels, Unicode layer names and group markers; other colour modes, 32-bit and `.psb` files are refused by name. A file without layers gives one sprite of its merged composite, named after the file. In `.ora` files stacks are groups, and a stack's offset moves its layers.
- A layer's opacity, a `.psd` layer's fill opacity and its groups' opacities multiply into its alpha, and colours stay non-premultiplied. Blend modes, layer effects, masks and clipping are not applied, adjustment and fill layers are skipped, and smart objects and text layers keep the pixels Photoshop rendered for them; each gives a warning naming the layer.
- `-groups parts`, the default, merges each top-level group into one sprite named after it; `skins` makes each a skin whose layers are sprites named `<skin>/<layer>`; `flatten` makes every layer its own sprite. `-hidden skip` leaves hidden layers and groups out and `keep` imports them as if shown. A name already taken becomes the layer's group path joined by `_`.
- Layer-name tags follow PhotoshopToSpine: `[ignore]` leaves a layer or group out, `[merge]` merges a group into one sprite whatever `-groups` says, and `[skin]` makes a group a skin. Every bracketed tag is stripped from the name; the others give a warning.
- `-json` reports each sprite's sheet frame and, under `documents`, its layer path and canvas rectangle, the layers skipped and why, and the warnings. `-rig2d` writes a skeleton file for `kiln rig2d`: a root bone at the bottom centre of the canvas and, in draw order, a bone per part from the centre of its pixels up to their top, the only bone moving it. `kiln rig2d` rigs the sprites outside skins and the topmost skin's, with the same `-groups` and `-hidden`. A sprite is named `<file>/<sprite>`, or `<sprite>` alone with `-layer-names`.

### Texture atlases

`kiln texatlas` packs loose sprites, icons and VFX frames into MaxRects atlases with each engine's metadata, as TexturePacker does: `json` (kiln's own), `phaser` (TexturePacker's JSON Hash), `godot`, `unity`, `libgdx`, `spine`, `starling` (Sparrow XML), `cocos2d` (plist format 3) and `nsgo` (the JSON NSGo Game's `sprite.LoadAtlas` loads).

```sh
kiln texatlas icons/ -out-dir out -name hud -atlas-format phaser -rotate -alias
kiln texatlas fx/ -out-dir out -name fx -atlas-format libgdx -multipack -max-size 1024 -scales 1,0.5
```

- `-rotate` turns a sprite 90° where that packs tighter, in the direction the format's runtime turns it back: clockwise for json, phaser, starling and cocos2d, counter-clockwise for libgdx and spine. Godot's AtlasTexture, Unity's sprite rects and NSGo Game's `sprite.LoadAtlas` cannot describe a turned sprite, so godot, unity and nsgo refuse it. Kiln's own readers (`texspritelight`, `spritephysics`, `aseprite`, NSGo Game's `sprite.LoadAtlas`) process frames as stored and refuse rotated atlases too.
- `-multipack` starts a new page whenever the rest no longer fit `-max-size`, each page `<name>-<n>.png`; libgdx, spine and godot list every page in one file, the other formats write one file per page.
- `nsgo` is TexturePacker's JSON Array: each frame's `filename`, rectangle, trim offset and untrimmed size, a pivot at the centre of the untrimmed picture (where `sprite.NewSprite` puts the origin, as unity's pivot) and `meta.scale`, which `sprite.LoadAtlas` divides by so every variant measures in 1x points. A `sprite.Atlas` holds one image, so each `-multipack` page is an atlas of its own, and `-polygon` is refused.
- `-alias` stores sprites whose trimmed pixels are identical once; every name keeps its own trim and points at the shared rectangle, and cocos2d lists an alias trimmed alike in its sprite's `aliases`.
- `-scales` packs each scale as its own variant from sprites resampled with premultiplied area averaging, scale 1 under the plain `<name>` and the others as `<name>@<scale>x`, the names NSGo Game's `assets.WithAtlasScale` looks for, so each variant trims and packs at its own resolution and Phaser's `meta.scale` records it.
- `-polygon` packs sprites by outline instead of rectangle, as TexturePacker's Polygon algorithm does, so a diagonal blade or a ring's empty corners leave room for neighbours. Each outline holds every pixel above `-threshold` grown by `-dilate`, as `kiln cardfit` counts them, holes filled, in at most `-polygon-verts` vertices on pixel corners, concave where the budget allows. Sprites go bottom-left first onto an occupancy raster of one bit per sheet pixel, at 0°, 90°, 180° or 270° with `-rotate`; outlines grown by `-extrude` stay `-pad` pixels apart while their rectangles may overlap. When the rectangle packer's sheet is no larger, texatlas keeps it and says so, and the report gives both areas.
- A `-polygon` atlas carries each sprite's mesh, vertices in its untrimmed source, verticesUV on the sheet and triangles, in json, phaser (TexturePacker's fields), unity (for `Sprite.OverrideGeometry`) and cocos2d (format 3's polygon strings); the other formats have no meshes and refuse it. Only the mesh says which pixels are a sprite's, and a 180° or 270° turn is carried by the mesh alone (kiln's json adds `rotation`): readers that use only the rectangle read the atlas but draw neighbours' pixels. NSGo Game's `sprite.LoadAtlas` reads the mesh and draws only its triangles.

### Sprite collision shapes

`kiln spritephysics` gives a sprite the collision shapes a 2D physics engine needs, as CodeAndWeb's PhysicsEditor does: it outlines the opaque pixels, holes and separate islands included, simplifies the outlines and cuts them into convex pieces, and writes them for Godot, Unity, Phaser, Box2D and NSGo Game.

```sh
kiln spritephysics -in crate.png -engine godot,box2d -ppu 32 -overlay check.png
kiln spritephysics -in hero.png -atlas hero.json -tolerance 1.5 -engine unity,phaser
kiln spritephysics -in hero.png -atlas hero.json -engine nsgo -o game/sprites/hero.json
```

- A pixel is solid above `-threshold` alpha, after `-dilate` grows the solid area; outlines run through the midpoints between solid and empty pixel centres (marching squares), so a diagonal touch joins two pixels as kiln's other masks do. Islands and holes under `-min-area` square pixels are dropped.
- `-tolerance` is the farthest a simplified outline may stray from the traced one (Douglas–Peucker); `-max-verts` caps each outline and wins over the tolerance. Outlines that would cross after simplifying get vertices back until they do not, so pieces never come from a self-intersecting outline.
- Pieces come from triangulating each island with its holes and merging triangles while the result stays convex and within `-piece-verts` (8, Box2D's limit). They never overlap and cover the island exactly, though they are not the fewest possible.
- With `-atlas` (kiln sprite's, kiln spriteslice's, kiln texatlas's or TexturePacker's JSON, without rotated frames), every frame is traced alone and its shapes are placed in the untrimmed frame. The shapes JSON (`-o`) holds every frame's outlines, holes and pieces in pixels of that frame from its top left, y down.
- Each engine gets its own axes: Godot a `.tscn` whose body holds a `CollisionPolygon2D` per outline (pieces for islands with holes, which its solid build mode cannot take, or for all with `-convex`), in pixels from the pivot, y down, the frames after the first disabled for an AnimationPlayer to switch; Unity a `.unity.json` and `KilnSpritePhysics.cs`, an editor script that sets the paths as each sprite's Custom Physics Shape through the Sprite Editor's data provider (package `com.unity.2d.sprite`; holes are paths of their own); Phaser PhysicsEditor's Matter.js JSON for `this.matter.add.sprite(x, y, key, frame, { shape })`, in pixels from the frame's top left, which Phaser positions by the centre of mass; Box2D a RUBE scene with a body per frame, in metres (`-ppu` pixels each) from the pivot, y up, counter-clockwise.
- NSGo Game gets `<name>.nsgo.json`, a TexturePacker atlas `sprite.LoadAtlas` reads, whose frames carry their pieces as `shapes` (pixels of the untrimmed frame, y down, clockwise; NSGo Game's polygons hold 8 vertices, as `-piece-verts` does) and whose `meta.image` is the sheet's path from it, so keep both in the game's project; and `<name>.scene.yaml`, a 2D scene with an object per frame that has shapes, side by side, its sprite that frame of atlas `<name>.nsgo` at the pivot, a `body2d` of `-body` and a `collider2d` of shape `sprite`, which builds a part per piece and follows the frame. Every body kind collides on every piece, so a concave sprite keeps its outline.
- The pivot is the atlas's, or the frame's centre (where a centred Sprite2D draws), unless `-pivot x,y` gives fractions of the untrimmed frame from its top left.
- `-navmesh` bakes a top-down level drawn in one image (no `-atlas`) into the navmesh `kiln tilemap -navmesh` writes: the transparent pixels, holes included, are the floor and the convex pieces the walls, shrunk by `-nav-radius` pixels from them and the image's edge, with the same islands diagnostics.

### Shattering sprites

`kiln spriteshatter` breaks a sprite into Voronoi shards for breakable crates, glass and enemies, as Unity's Sprite Shatter assets and Houdini's 2D fracture do. Each shard is a trimmed PNG with its collider, mass and the direction it flies.

```sh
kiln spriteshatter crate.png -pieces 16 -seed 3 -o out/crate-shards -preview check.png
kiln spriteshatter enemy.png -pieces 24 -impact 40,22 -min-area 24
kiln spriteshatter window.png -pieces 30 -radial -impact 64,48
kiln spriteshatter crate.png -pieces 10 -impact 12,10 -engine nsgo -speed 150 -o game/crate-shards
```

- Seeds land on opaque pixels, spread evenly or, with `-impact x,y`, `-impact-bias` of them drawn towards that point as `kiln destruct -radial-bias` does in 3D, so shards are small there. `-radial` lays them out instead in rings of spokes around the impact point (or the centre), so the cuts run out from it and around it as in cracked glass. One `-seed` always gives the same shards.
- Each opaque pixel (alpha above 0) goes to the nearest seed, so the shards cover the sprite exactly and never share a pixel. Cells without an opaque pixel are dropped, and shards of fewer than `-min-area` pixels merge into the neighbour they share the longest border with, so `-pieces` is the most shards you get.
- Colliders are the convex pieces of the outline `kiln spritephysics` traces (`-threshold`, `-tolerance`), cut by each shard's Voronoi cells and trimmed to its rectangle: a shard concave in the sprite's outline gets several pieces of at most 8 vertices, and no two shards' colliders overlap.
- The output folder holds `shards/<name>.png`, `atlas.png` with every shard packed, and `shatter.json`. For each shard it gives the rectangle on the sprite (`x`, `y` is where its image goes to rebuild the sprite), the atlas `frame`, the `pivot` at its centre of mass (in pixels of the sprite, and as `pivotNorm` fractions of its rectangle), collider `pieces` in pixels from the pivot (y down, clockwise), `area` and `mass` (`-mass` shared by area), and `impulse`, the unit direction from the impact point (or the centre) to the pivot.
- `-preview` draws the shards pushed outwards with their collider outlines and the impact point as a magenta cross.
- `-engine nsgo` also writes `shatter.nsgo.json`, an NSGo Game atlas of `atlas.png` whose frames carry each shard's pieces as shapes, and `shatter.scene.yaml`, a 2D scene the sprite's size with each shard where it lies on the sprite, so at rest they rebuild it. Each is a dynamic `body2d` of its `mass` with a `collider2d` of shape `sprite`, starting at `velocity`: every shard gets the same momentum along its `impulse`, `momentum` in `shatter.json`, so that a shard of the mean mass flies at `-speed` pixels per second (default 120) and lighter ones faster. The scene sets no gravity or floor; the game's project gives the gravity. A shard without pieces is a plain sprite.

### Sprite flipbooks from frames

`kiln spriteframes` turns a run of frames from a video model, a screen capture or a render into a game-ready flipbook, as Aseprite's sequence import, After Effects' Keylight and video-to-sprite pipelines do. Keying, loop choice, anchoring and nearest-neighbour scaling are NSGo Game's `pkg/tooling/spriteframes`.

```sh
kiln spriteframes renders/walk -o out/walk -name walk -height 48 -gif walk.gif
kiln spriteframes 'capture/frame-*.png' -o out -key '#2bd14a' -tolerance 0.3 -fps 24 -dedupe -atlas-format godot
kiln spriteframes idle.gif -o out -loop none -anchor center -aseprite idle.aseprite -report sarif -report-out frames.sarif
```

- Inputs are PNG frames (files, directories or quoted globs, played in natural order of their names, so `frame-2` comes before `frame-10`) or one animated GIF. Animated PNGs are refused, since only their first frame would be read ([nsgo#5145](https://github.com/nsgo-dev/nsgo/issues/5145)); convert them to frames or a GIF first.
- `-key auto` (the default) takes the median colour of every frame's border, and keys nothing when the border is already transparent; `-key` also takes `none`, `green`, `blue`, `magenta`, `black`, `white` or `#rrggbb`. Pixels within `-tolerance` (0.25) of it, as a fraction of an RGB distance of 255, turn transparent, with an alpha ramp `-softness` (0.1) wide above it. Within 2 pixels of the matte's edge, `-despill` (1) takes the backdrop back out of anti-aliased pixels, through NSGo Game's `ChromaKey`: each is read as a mix of the key and the colour of the nearest opaque pixel further in, keeps that colour and turns as transparent as its share of the key; a pixel no such colour explains, such as in a tuft of hair too thin to have an inside, has the key's channel pulled down to the mean of the other two. Lower values blend towards the raw key. Fully transparent pixels lose their colour, so filtering in an engine bleeds none in. Each pixel is keyed alone, so holes between an arm and the body clear too.
- `-loop auto` keeps the start and end frames that look most alike, at least `-min-loop` (a quarter of the frames) and at most `-max-loop` frames long, dropping the end frame that repeats the start; `start:end` keeps frames start to end-1, numbered from 0, and `none` keeps them all and plays once. The seam score is the change from the loop's last frame back to its first, and the ratio compares it with the source's own step from that frame to the next (or the loop's median step when it ends the source).
- `-anchor bottom-center` (the default) places every frame's opaque bounding box at the bottom centre of a cell as large as the largest box, so the feet stay planted; `center` centres it and `none` keeps the frames where they are. `-trim` (on) then crops every frame to the union of their boxes, and `-height` or `-scale` resizes them with nearest-neighbour sampling, which keeps pixel art's hard edges.
- Frame times are `-fps`, else the GIF's delays, else the `manifest.json` fps beside the frames, else 12 frames a second, rounded to milliseconds on a running total so the loop keeps its length. `-dedupe` merges identical consecutive frames into one that shows for their total time.
- `-o` gets `<name>.png`, packed with `kiln texatlas`'s MaxRects packer into the tightest rectangle it finds, or power-of-two sides with `-pow2` for engines and GPUs that need them (each frame trimmed with its offset kept, identical frames stored once, `-pad` 2 and `-max-size`), and its metadata in `-format`: `phaser` (the default, TexturePacker's JSON Hash with each frame's `duration` and `pivot` and an Aseprite frame tag that NSGo Game's `sprite.LoadAtlas` plays as an animation, looping unless the tag repeats once), `godot` (`SpriteFrames` with relative durations and speed), `json` (Kiln's own, with each sprite's duration and pivot), or `unity`, `libgdx`, `spine`, `starling`, `cocos2d` or `nsgo`, which hold the frames but not their times. Frames are named `<name>_000` on.
- `-gif` writes a preview with the frame times over a grey checkerboard, enlarged by a whole factor to at least 128 pixels high, and `-aseprite` an `.aseprite` file with one layer, the frame times and a tag.
- Warnings, which `-report junit` or `sarif` writes for CI: `spriteframes-loop-seam` when the loop's jump back is more than twice the source's own step there, `spriteframes-key-residue` when the pixels within 2 of a frame's edge, partly transparent ones included, that keep the key's tint (its channel leading the other two by more than 8) number more than 2% of the edge's pixels, and `spriteframes-anchor-drift` when the subject's centre of mass still wanders more than a tenth of the cell's width (at least 2 pixels) after anchoring, as when a weapon or an effect widens its box, or its box moves that far with `-anchor none`.
- `-json` reports the frame counts before and after, the key colour and residue, the loop range and seam, the anchor pivot, drift and each frame's box and shift, the trim box, the cell and output sizes, and each frame's source frames and duration.

### Sprites as 3D items

`kiln extrude -image` turns a sprite into a held item or pickup, as Blockbench's Generate from image and Minecraft's item models do: a closed mesh textured with the sprite itself, cut out at `-alpha-cutoff` (glTF alphaMode MASK) and single-sided.

```sh
kiln extrude -image sword.png -o sword.glb
kiln extrude -image sword.png -style smooth -tolerance 0.5 -depth 0.12 -bevel 0.03 -pivot bottom -o sword-smooth.glb
```

- `-style pixel` keeps every pixel square: the solid pixels merge into rectangles front and back, sampled nearest, and each run of edge walls takes the colour of the pixels it borders. Faces gain the corners of their neighbours, so every edge meets another; pixels touching only at a corner share their corner edges four ways.
- `-style smooth` extrudes the outline `kiln spritephysics` traces, holes and islands included, simplified within `-tolerance` pixels, with an optional quarter-circle `-bevel` that shrinks where the outline is too thin for it. Its texture has the sprite's colours bled a few pixels outward, so the simplified edge and the bevel never show the background.
- A pixel is `-pixel-size` metres (a sixteenth by default, Minecraft's), or `-size` sets the image's longer side; the depth is one pixel unless `-depth` is set. `-pivot` puts the centre or bottom of the opaque pixels, or `x,y` fractions of the image, on the origin, and `-axis y` lays the item flat.

### App icons

`kiln appicon` renders an app's icon for every platform from a model, framed, lit, outlined and shadowed as `kiln icon` does, and prints the `icon:` section of NSGo's `nsgo.yaml` that names the files.

```sh
kiln appicon chest.glb -o assets/icons -bg '#2d6cdf,#163a7a' -outline 10 -shadow -yaml icon.yaml -preview sheet.png
```

| Key | File | Size and layout |
| --- | --- | --- |
| `png` | `icon.png` | 1024, the subject within the middle 80% so iOS and launcher corners never cut it; opaque unless `-bg none`. |
| `apple` | `AppIcon.icns`, `macos.png` | 16 to 1024 PNG entries of the macOS grid's 824 px rounded tile on transparency. |
| `watchos` | `watchos.png` | 1024 opaque, the subject within the middle 80% of the watch's circle. |
| `windows` | `windows.png` | 256, the subject alone on transparency. |
| `linux` | `linux.png` | 512, the macOS tile. |
| `android.foreground` | `android/foreground.png` | 432 (108 dp at xxxhdpi) on transparency, the subject's bounding box inside the 264 px (66 dp) safe circle. |
| `android.background` | `android/background.png` | 432, the `-bg` fill. |
| `android.monochrome` | `android/monochrome.png` | 432, the foreground's silhouette in white for themed icons, without the shadow. |
| `android.png` | `android/legacy.png` | 192, the layers' 72 dp viewport in a circle, for launchers without adaptive icons. |
| `tvos` | `AppIconTV.brandassets` | Xcode's brand assets: the 400×240 and 1280×768 icons as a subject layer over a background layer, and the 1920×720 and 2320×720 top shelf images. |

- `-bg` is `none`, a `#rrggbb` colour, `#top,#bottom` for a vertical gradient, or a PNG or JPEG cropped to cover. Layers a platform needs opaque (watchOS, the Android background, the Apple TV back layer) are white under `none`.
- `-pad` adds a margin, as a fraction of each output's safe area, around the subject with its outline and shadow. `-outline` is in pixels at 1024 and scales with each output. The camera takes `kiln icon`'s `-yaw`, `-pitch`, `-roll`, `-fov` and studio flags, and `-render-size` sets the one render every file is scaled from.
- The section is printed, or written with `-yaml file` with paths relative to that file's directory, for pasting into `nsgo.yaml`. Every path is a PNG, `.icns` or `.brandassets` folder NSGo reads as it is; Kiln writes no Icon Composer `.icon` or Windows `.ico`, which NSGo builds from the PNGs itself.
- `-preview` draws a contact sheet: each output, the Android foreground with its viewport and safe circle, and the layers cut by the circle, squircle, rounded square and teardrop masks launchers use.

### Store capsule art

`kiln storeart` renders the marketing images Steam, itch.io and Google Play require, and with `-stores steam-community` Steam's Community items and client icons, from a scene or model and a logo: each asset at its exact size, the subject reframed inside the asset's safe area, the logo where the asset expects it, and `storeart.json` listing every file, its size, the store field it is for, its safe area and where the subject and logo landed.

```sh
kiln storeart meadow.scene.yaml -target hero -logo logo.png -o store -preview sheet.png
kiln storeart chest.glb -title "Chest Quest" -bg '#2d6cdf,#163a7a' -stores steam,itch
kiln storeart chest.glb -title "Chest Quest" -bg '#1d2638,#0b0e14' -stores steam-community -cards 8
```

| Key | Size | Layout and rules |
| --- | --- | --- |
| `steam.header_capsule` | 920×430 | Logo left, subject right. No text beyond the game's title. |
| `steam.small_capsule` | 462×174 | The logo nearly fills it over dimmed art; Steam shows it as small as 120×45. |
| `steam.main_capsule` | 1232×706 | Logo bottom left, subject right. |
| `steam.vertical_capsule` | 748×896 | Logo top, subject below. |
| `steam.page_background` | 1438×810 | Dimmed ambient art, no logo. |
| `steam.library_capsule` | 600×900 | Subject top, logo bottom; no text but the logo. |
| `steam.library_hero` | 3840×1240 | No logo and no text at all; the subject stays in Steam's centred 860×380 safe area. |
| `steam.library_logo` | 1280×720 | The logo alone on transparency, 1280 wide or 720 tall. |
| `itch.cover` | 630×500 | itch.io's 315:250 cover; subject top, logo bottom. |
| `play.feature_graphic` | 1024×500 | 24-bit PNG without alpha; logo left, subject right of centre. |
| `steam-community.app_icon` | 184×184 | JPG, the subject on the background; Steam's compact library and chat icon. |
| `steam-community.shortcut_icon` | 256×256 | `.ico` holding 256, 48, 32 and 16, the subject on transparency. |
| `steam-community.card_logo` | 206×44 | The logo alone on transparency, legible on black and on white. |
| `steam-community.card_NN_small` | 206×184 | PNG card art; the subject stays clear of the title and frame Steam overlays. |
| `steam-community.card_NN_large` | 1920×1080 | JPG under 350 KB, from the same camera as the small card. |
| `steam-community.profile_background_N` | 1920×1080 | Three JPGs under 350 KB, dimmed, no logo, sides and bottom faded to black. |
| `steam-community.emoticon_N_small`, `_large` | 18×18, 54×54 | Five emoticons, the subject cropped tight on transparency. |
| `steam-community.badge_level_N`, `badge_foil` | 80×80 | Levels 1 to 5 in bronze, silver, gold, platinum and diamond frames with a pip per level, and a rainbow foil frame with sparkles. |

- The sizes and rules come from Steamworks' [store graphical assets](https://partner.steamgames.com/doc/store/assets/standard), [library assets](https://partner.steamgames.com/doc/store/assets/libraryassets), [graphical asset rules](https://partner.steamgames.com/doc/store/assets/rules), [Community items](https://partner.steamgames.com/doc/marketing/tradingcards) and [community and client icons](https://partner.steamgames.com/doc/store/assets/community), itch.io's [cover image guidance](https://itch.io/docs/creators/getting-started) and Google Play's [preview assets](https://support.google.com/googleplay/android-developer/answer/9866151). Steam names a safe area only for the library hero and Google Play leaves its feature graphic's cutoff zones unmeasured, so elsewhere Kiln keeps content 5% from each edge, 10% on the feature graphic, and off the top 20% and bottom 16% of a small card where Steam draws the title and frame; the manifest's `safeSource` says whose rule each safe area is.
- Kiln renders the key art three times, wide, tall and square, each from a camera that frames `-target` (or the whole scene) at `-yaw`, `-pitch` and `-fov`, and cuts every asset from the render of its aspect. `-bg scene` (the default) keeps the scene's environment and lights; a colour, `#top,#bottom` gradient or image puts the subject alone, lit by `-studio-preset`, in front of it. A scene with a ground or sky needs `-target`, since the subject is what each asset fits into its box. `-scale` lowers the render resolution for drafts.
- `-cards` (5 to 15, default 5) sets the number of trading cards. Card N, emoticon N and profile background N share a camera turned (N-1)/`-cards` of a full circle from `-yaw`, with the lights turning along, so each card shows another side of the subject; the icons and badges use `-yaw`'s camera.
- `-logo` is a PNG trimmed to its visible pixels; `-title` draws the logo from text with `-font` (Go Bold by default), `-title-color` and `-title-outline`. Logos on art get a soft shadow.
- Broken store rules are `store-art-rule` warnings, such as a capsule without a logo, a logo image without transparency for the library logo, an 18×18 emoticon whose subject covers under 20% of it or blends into Steam's #1B1B1B backdrop, a card logo that fades into black or white, a JPG over 350 KB, a bright or unfaded profile background, or two badge levels that look the same; a logo or subject outside its safe area, or a small capsule logo that does not nearly fill it, is `store-art-safe-area`. Both are in the `-json` diagnostics and the manifest's `warnings`.
- `-preview` draws every asset on one sheet with its safe area outlined, enlarging small icons by whole factors so their pixels show as Steam shows them. Output is bit-exact for the same flags with `-device cpu`, the default.

### Store screenshots

`kiln storeshots` lays captured game frames out as App Store and Google Play screenshot sets: each frame under a caption and optional subtitle, in a plain device bezel Kiln draws or bare, over a colour, gradient or image, at the exact size of every device class asked for, with `storeshots.json` listing each set's files per store, class, orientation and locale.

```sh
kiln storeshots captures/ -captions shots.yaml -o store/shots -preview sheet.png
kiln storeshots meadow.scene.yaml -cameras intro,battle,shop -captions shots.yaml -targets iphone-6.9,play-phone
kiln storeshots captures/ -captions shots.yaml -strings captions.csv -locales en,ja,de -orientation both
```

<!-- kiln: shots.yaml -->
```yaml
background: "#1d2638,#0b0e14"
color: "#ffffff"
subtitleColor: "#c9d1e0"
shots:
  - id: build
    caption: Build your kingdom
    subtitle: Over 200 hand-made levels
  - id: raid
    caption: Raid dungeons with friends
    background: "#3a1c4a"
  - id: trade
    caption: Trade at the market
    device: false
```

| Class | Store | Portrait size | Bezel |
| --- | --- | --- | --- |
| `iphone-6.9` | App Store | 1320×2868 | phone |
| `iphone-6.5` | App Store | 1242×2688 | phone |
| `ipad-13` | App Store | 2064×2752 | tablet |
| `play-phone` | Google Play | 1080×1920 | phone |
| `play-tablet-7` | Google Play | 1440×2560 | tablet |
| `play-tablet-10` | Google Play | 1800×3200 | tablet |

- Frames are PNG or JPEG files, and a directory's in name order; with a scene or model instead, `-cameras` lists the camera objects to render, one frame each at `-frame-size`, on `-device cpu` by default. The captions file lists one shot per frame, in order; without it the frames get no caption.
- `-targets` picks classes, or `appstore` and `play` for all of a store's. `-orientation auto` takes the first frame's orientation; `portrait`, `landscape` or `both` choose, and landscape swaps each size. Files go to `<store>/<class>-<orientation>/01.png` and on, under `<locale>/` with `-strings`.
- The sizes come from App Store Connect's [screenshot specifications](https://developer.apple.com/help/app-store-connect/reference/screenshot-specifications), which also accept 1290×2796 and 1260×2736 for 6.9", 1284×2778 for 6.5" and 2048×2732 for 13" iPads, and Google Play's [preview assets](https://support.google.com/googleplay/android-developer/answer/9866151), which take 320 to 3840 px a side and at most 2:1, 16:9 or 9:16 on tablets and 1080 to 7680 px on 10-inch tablets; Kiln writes 9:16 for Play. Every file is a PNG without alpha, which both stores require.
- App Store Connect takes 1 to 10 screenshots per display size and locale, and Google Play up to 8 per device type with at least 2 on phones; Kiln holds tablet sets to 2 as well. A count outside those is a `store-shots-rule` error reported before anything is rendered or written, or without `-targets` a warning, and only the other store's sets are written; a Play file over 8 MB is one too.
- The caption band is the top 19% of the safe area (24% in landscape), inside a margin of 6% of the short side, and the device or frame is fitted below it, keeping the frame's aspect. The caption shrinks from 8% to 3.2% of the short side and wraps over up to three lines, the subtitle from 4.6% to 2.4% over two; text that still does not fit is drawn at the smallest size, cut to its box, and is a `localize-overflow` error. The manifest records each caption's size and bounds and the frame's.
- `-strings` takes `kiln localize`'s CSV, gettext and XLIFF tables, with keys `<id>.caption` and `<id>.subtitle`; each locale, or each of `-locales`, gets every set. A string a locale lacks falls back to the captions file's text with a `localize-missing-string` warning, and runes no font has are `localize-missing-glyph` warnings: add `-font-fallback`. `-font` is the caption font, Go Bold by default.
- `-preview` draws every screenshot on one contact sheet with its text margin outlined. Output is bit-exact for the same inputs and flags.

### 2D skeletal rigs

`kiln rig2d` rigs a 2D character for mesh deformation, as Spine's weighted meshes, Godot's Skeleton2D with Polygon2D, Unity's 2D Animation and NSGo Game's skeletal meshes do: a triangle mesh per part traced from its alpha, a bone hierarchy and per-vertex bone weights, written for each engine on one atlas page.

```sh
kiln rig2d -in hero.png -preview hero-rig.png
kiln rig2d -in hero.aseprite -skeleton hero.skeleton.yaml -engine spine,godot,unity,nsgo -o rigs/hero
kiln rig2d -in hero.aseprite -skeleton hero.skeleton.yaml -engine spine,nsgo -clips walk,run,jump,attack -sheet -json
```

- A PNG is one part; an Aseprite file gives a part per visible layer of `-frame`, back to front, and a `.psd` or `.ora` file the parts `kiln texatlas` makes of it, each its own slot and Polygon2D. Every part's outline is traced and simplified as `kiln spritephysics` does (`-threshold`, `-min-area`, `-tolerance`), its long edges split and a triangular lattice of interior vertices laid every `-spacing` pixels, then triangulated with the outlines as constraints (constrained Delaunay on a 1/64-pixel grid with exact predicates), so the same input always gives the same mesh. Each island of a part, such as a hand drawn apart from its arm, is a region of the mesh with its own outline and weights; islands under `-min-area` are left out with a warning.
- The skeleton file (`kiln spec skeleton2d` lists its keys) lists `bones`, each with a `name`, a `parent` (none for the one root) and `head` and `tail` points in pixels from the canvas's top left, y down; `parts`, keyed by part name, may limit a part to some `bones` and name its slot's `bone`, otherwise the bone carrying most of its weight. Without `-skeleton`, a one-part sprite's skeleton is guessed from its silhouette's medial axis and written as `<name>.skeleton.yaml` to edit and rerun: bumps shorter than the silhouette is thick are dropped, and limbs are cut where they bend and into fifths of its size, with the root at the point nearest its centroid.
- Weights are bone heat (Baran and Popović 2007): each bone's weight diffuses along the mesh from the vertices that see it as their nearest bone without leaving the part, so weight does not leak across gaps between an arm and the body. Each vertex keeps its `-influences` heaviest bones (at most 4) above `-min-weight`, normalized.
- The skeleton's origin is the root bone's head. Spine gets `<name>.spine.json` (4.x, y up) with a weighted mesh attachment per slot and `<name>.atlas`; a Spine mesh has a single hull, so a part's second and later regions get slots of their own after it, `<part>-2` and on, on the same bone and region of the atlas. Godot gets `<name>.tscn`, with the Bone2D rests set to the setup pose and one Polygon2D per part holding every region, its first region's outline first and the other vertices counted as internal, which only the editor's outline uses; Unity `<name>.unity.json` and `KilnRig2D.cs`, an editor script that makes each part a sprite of the page pivoted at the origin and sets its bones and weighted mesh, every region's outline among its edges, through the 2D Animation package's data providers, after which a SpriteSkin's Create Bones builds the transforms. NSGo Game gets `<name>.skel.yaml`, a skeletal rig with one weighted mesh attachment per part, and `<name>.json`, the TexturePacker atlas its frames name. `-preview` draws the parts with the mesh tinted by bone weights and the bones over it.
- `-clips idle,walk,run,jump,attack,hit,death` keys procedural clips into the Spine and NSGo Game files, the 2D counterpart of `kiln clip walk`: the walk and run reuse its gait (stride and cadence scaled by leg length) with two-bone IK legs whose planted heel and toe stay put while the ground moves at the result's `groundSpeed`, the loops end on their first pose, the jump has anticipation, takeoff stretch, airborne and landing squash, and one-shots carry `footstep`, `takeoff`, `land`, `hit` and `fall` events. Bone roles come from the skeleton file's `roles` (`pelvis: hips`, bone to role), else from bone names (Spine, DragonBones, Blender `.L`, `L_` and `Left` prefixes) and the hierarchy; `hair`, `cape` and `tail` chains follow on damped springs. `-facing`, `-speed`, `-stride`, `-bounce` and `-exaggeration` tune them, `-sheet` renders each into `<name>-<clip>.png` with its TexturePacker atlas, and `-json` reports every clip's duration, loop, events and phases. Godot and Unity files keep the setup pose only; NSGo Game events carry no payload, so its footsteps lose their `left` or `right`.
- There is no Lottie export: Lottie has no skinning for the weighted meshes.

### Tilesets

`kiln tileset` renders a 2D autotile sheet from a modular kit's four base pieces, so one kit gives the 47-tile blob set (`-layout blob`) or the 16-tile Wang corner or edge set, top-down or 2:1 isometric, with a Godot 4 TileSet (`-godot`) and a Tiled wangset (`-tiled`) that paint it.

```sh
kiln tileset cliffs/ -view iso -size 64x48 -godot godot/cliffs.tres -tiled maps/cliffs.tsx
```

- The kit directory holds `center`, `edge`, `outer` and `inner`, each a `.glb` or any model file kiln builds. Each covers one cell centred on its origin, floor at y = 0, with the terrain's border to the north (-Z): `edge` along the north side, `outer` the convex corner along north and east, `inner` the concave notch at the north-east corner. Files named `center-<name>` beside them, such as `center-flowers.glb`, are variants of `center`: each renders as a whole tile of open terrain after the layout's tiles.
- A piece from a `.glb` or `.gltf` with a clip animates. `-frames` (default 8) samples the first clip of every animated piece evenly over the longest of them, each looping over its own, and every tile drawn from an animated piece renders that many frames: the first in its own cell, the rest in cells after the layout's tiles and the variants, listed in the `.json` as the tile's `frames`, each shown for `frameMs`. The clip moves nodes; skinned and morph-target motion stays at rest. `-frames 0` renders every piece at rest.
- Every tile is four quarters, each a quarter of one piece turned in steps of 90°, never mirrored, chosen by the two sides and the corner that bound it, as RPG Maker's autotiles are. A Wang corner tile takes its quarters from the pieces centred on its corners. A piece's faces on cell sides where the terrain carries on are dropped, so a kit built from closed blocks shows no walls between tiles.
- Every tile renders through the same orthographic camera and lights, and an isometric tile keeps its floor diamond along the bottom of the cell, which the Godot and Tiled files account for. The `.json` beside the sheet lists each tile's cell, mask, Tiled wangid, coverage and the pieces it was built from.
- `-tiled` gives every tile its collision polygons, the outlines of its opaque islands as `kiln spritephysics` traces them, holes filled and snapped to the tile's border, as an object group the way Tiled's collision editor saves it, which NSGo Game's Tiled loader reads into `Tileset.Shapes`. `-nsgo` writes a version 2 NSGo Game `*.tileset.yaml` naming the sheet by its path from the project: the same polygons, once, on physics layer `collision`, which `tileshape.Options{PhysicsLayer: "collision"}` builds into slopes, outlines and static bodies and an `occluder2d` of shape `tilemap` with `physicsLayer: collision` casts shadows from; a terrain of `-terrain` whose tiles list their neighbours, so `Tilemap.ApplyAutotile` (or `ApplyTerrain`) picks the tile kiln's autotiler picks, in `blob` mode for the blob set and `cardinal` for Wang edge, or `corner` for Wang corner, which puts a corner inside the terrain when the four cells around it hold its tiles, and in edge mode `extend`, which counts the cells past a map's edge as the terrain as kiln does; for `-view top` every island of each tile as a navigation polygon on layer `walk`; and a `surface` custom data layer whose value is `-terrain`. `-one-way` makes the ledges, tiles one tile thick with no terrain north or south of them, one-way platforms in both files: `oneWay` on the physics layer, and a `oneWay` property in Tiled. An animated tile's `animation` plays its frames, each for `frameMs`, as `Tilemap.Update` advances them on one clock per tileset, so every cell showing the tile stays in step; its frame tiles carry no shapes and no terrain, since NSGo Game collides and autotiles by the tile a cell holds. Each center variant gets its `name` and a `weight` (`-weight center-flowers=0.5`, and `center` weighs the layout's open-terrain tile; 1 each by default) and stays out of the terrain, which maps each neighbour set to one tile and refuses a second tile listing the same neighbours (`pkg/tilemap/tileset_doc.go:1076` in NSGo Game v0.7.0); for the same reason a mask the layout draws twice joins the terrain once. NSGo Game reads `weight` into `Tileset.TileProbabilities`, but neither `ApplyAutotile` nor its editor's random brush uses it, so a game picks among the variants itself. The Godot and Tiled files list the layout's tiles only, without animations or variants.

### UI skins

`kiln uikit` draws a game UI skin, every widget part in each of its states as a 9-slice sprite, packs it into one atlas per `-scale` and writes the theme files that put it on an engine's controls.

```sh
kiln uikit -style fantasy -scale 1,2 -out-dir assets/ui
kiln uikit -style scifi -palette ff8a00,14161c -widgets button,panel,progress -states normal,hover,pressed -engine godot,nsgo
```

- The styles are `flat` (rounded, quiet outlines), `bevel` (raised, with a lip the pressed state sinks into), `fantasy` (gold rims and corner studs) and `scifi` (chamfered, glowing, with corner brackets). `-palette` sets the roles accent (buttons, fills, focus), surface (panels), text and trim (outlines and metal); roles left out keep the style's, and text on the accent is white wherever that reads.
- Sprites are drawn from distances to rounded and chamfered boxes at each scale, so a `@2x` atlas is sharp rather than upscaled. Every effect fades out within the sprite's border, leaving the middle one flat colour, so a sprite stretched by its borders is the box drawn at that size.
- A sprite has one name in every file: widget, part and state, such as `slider_thumb_hover`. A part with no states, such as a panel, is always drawn; checkboxes, toggles and slider thumbs are icons, used at their own size. `*_focusring` sprites hold only the focus ring, for engines that draw focus over the current state.
- `<name>.json` is TexturePacker JSON (Array) with each sprite's insets as an Aseprite nine-slice, which NSGo Game's `sprite.LoadAtlas` reads into `Atlas.Slices`; `meta.sprites` adds each sprite's padding (shadow and ring room past the widget), text padding and text colour. `<name>-preview.png` lays the kit out as a settings screen.
- Godot gets a Theme (`.theme.tres`) whose expand margins keep the control's rectangle on the widget's body; Unity a sprite `.meta` per atlas for Image type Sliced, keeping the guid of an earlier one; Unreal one PNG per sprite with Slate brush margins and a script that creates SlateBrushAssets; NSGo Game one PNG per sprite with nine-slice import sidecars and a theme naming them from the project root (the directory with `game.yaml`). Godot has no hover pictures for check boxes, slider grabbers or line edits. The NSGo Game theme pictures sliders, progress fills and scrollbars through their theme parts, checkboxes and radio buttons through the `toggle` type and switches through its `switch` variation.
- There is no Lottie export: the states are separate sprites with no transitions between them, and their shading (gloss, soft shadows, bevels lit along the outline, inner glow) is drawn from distance fields that Lottie's fills cannot reproduce.

`kiln uiscreens` writes starter NSGo Game screens (`*.screen.yaml`) that draw with a kiln uikit theme: a title menu with a logo slot, a pause menu, a settings menu and a HUD.

```sh
kiln uiscreens -out-dir assets/ui
kiln uiscreens -theme assets/ui/scifi.theme.yaml -orientation portrait -screens title,hud -out-dir assets/ui/portrait
```

- `-theme` names a theme `kiln uikit -engine nsgo` wrote; without it the flat kit's theme and images are written into `-out-dir`. Every screen names the theme by its path from the project root (the directory with `game.yaml`), and BuildScreen loads it through `ScreenBuildOptions.Themes`.
- The design canvas is 640x360 for `-orientation landscape` and 360x640 for `portrait`; `-design-width` scales it, the height staying 16:9 or 9:16. Controls are anchored to the screen's edges or centre inside the safe area, so a notched phone moves them clear of its notch and home indicator, and every button, slider and toggle is at least 44 points tall with a matching `touchHitSize`.
- Every control has a `focusOrder`, which BuildScreen chains into the gamepad's up and down: the title's Start, Continue, Settings and Quit; the pause menu's Resume, Settings and Quit to Title; and the settings' Back, master, music and effects volume sliders, fullscreen and vsync switches and a language radio group.
- Text sits on plates, the theme's panel picture as a nine-slice `image` node with a body filled with the picture's middle colour, so `go tool game check` measures its contrast against the colour it is drawn on. The HUD has health and energy bars, a score, a pause button and a `minimap` slot; the title's `logo` slot holds the game's name until a logo is mounted.
- `uiscreens.en.strings.yaml` holds every text key in English. `uiscreens.json` lists, per screen, each button's action for `ScreenBuildOptions.OnClick` (`open:<screen>`, `back`, or the game's own, such as `start`), each slider's and toggle's setting for `OnChange` and `OnToggle`, the game values nodes `bind` (`player.health`, `save.available`), the slots and the focus order.
- The command runs NSGo Game's `gamewidget.CheckScreen` on each screen and lists what it finds under `issues`. `<screen>-preview.png` is drawn by NSGo Game's own widgets and software rasterizer over grey standing in for the game, with the first control focused; its text is a 5x7 bitmap font at every size, so large text sits off centre there but not in the game.
- Sliders and radio buttons draw with the theme's parts, and the switches with its `switch` variation when the theme has one, as a kiln uikit theme does.

### Input prompts

`kiln prompts` draws the button prompts a HUD shows, such as "Press [A] to jump", for the keyboard, the mouse and gamepads, all in one style, and packs them into one atlas.

```sh
kiln prompts -style 3d -size 64 -pressed -o ui/prompts.png
kiln prompts -style outline -fg ffd166 -devices keyboard,mouse -split ui/prompts -o ui/prompts-kbm.png
kiln prompts -tokens space,e,south,west,start -font fonts/Inter-Bold.ttf -o ui/hud-prompts.png
```

- The keyboard has letters, digits, F1 to F12, the arrows, Space, Enter, Shift, Ctrl, Alt, Tab, Esc and Backspace, the named keys widened to fit their labels. The mouse has its left, right and middle buttons, the wheel turned up and down, and a moving mouse.
- Gamepads have face buttons as a diamond of dots marking south, east, west or north, as letters (A, B, X and Y) and as shapes (cross, circle, square and triangle), plus the d-pad's directions, both sticks pressed in and pushed each way, bumpers and triggers, start, back and home.
- Every glyph is a generic shape or letter in the colours `-fg`, `-bg-color` and `-outline` set: no platform logos, no brand marks and no console's button colours. Check a platform holder's own rules before shipping prompts for its console.
- `-style flat` fills each cap, `outline` draws only its border, and `3d` adds a bevel, a lip and a shadow. `-pressed` adds `<name>_pressed` sprites: a flat cap darkens, an outline cap fills, and a 3d cap sinks onto its lip. Labels use Go Bold unless `-font` names a TrueType or OpenType file.
- The JSON file beside the atlas (`-meta`) lists every sprite's rectangle; sprites that draw the same pixels, such as one family's L1 and another's, share one rectangle and name it in `aliasOf`. `-split` also writes each sprite as its own PNG.
- The glyph-set YAML (`-glyphs`, default the atlas's name with `.glyphs.yaml`) is what NSGo Game's `input.ParseGlyphSet` reads and `PromptTable.SetGlyphSet` installs, so `PromptForBindings` shows the sprite of an action's current binding. Keys are listed both by name (`space`, `w`) and by physical code (`Space`, `KeyW`), mouse buttons as `left`, `right` and `middle`, and gamepad buttons by NSGo Game's names (`south`, `left_shoulder`, `dpad_up`) under the `gamepad`, `xbox`, `playstation` and `nintendo` families. Sprites are named after the icons of `input.DefaultPromptTable`, such as `key_space`, `gamepad_xbox_a` and `gamepad_ps_cross`.
- The wheel, the moving mouse, a whole d-pad and stick directions get entries such as `wheel_up`, `dpad` and `left_stick_up` that a game looks up with `GlyphSet.Lookup`, since NSGo Game binds no such inputs. Pressed sprites are in the atlas only, as a glyph-set entry holds one icon.
- `-devices` picks keyboard, mouse and gamepad, and `-tokens` keeps only the entries for some input tokens or sprite names.

### Fighting-game move lists

`kiln movelist` turns a fighting game's move list, written in the numpad notation fighting-game wikis and frame data sites use, into an NSGo Game `fighting.MoveSet` that `fighting.NewRecognizer` runs, and draws the command list a pause menu shows. `kiln spec movelist` lists the file's keys.

```sh
kiln movelist ryu.movelist.yaml -style 3d -size 40
kiln movelist ryu.movelist.yaml -framedata ryu.framedata.json -report sarif -report-out movelist.sarif
kiln movelist moves.txt -o fighter.moves.yaml -sheet ui/commands.png -title Ryu
```

<!-- kiln: ryu.movelist.yaml -->
```yaml
version: 1
name: Ryu
buttons:                  # optional: labels in bit order, the action each is read from and its colour
  - {label: P}
  - {label: K}
  - {label: HS, action: heavy, color: "#e04a32"}
defaults: {window: 6, buffer: 8, charge: 45, chargeGrace: 6, pressWindow: 2, gap: 20}
moves:
  - {name: Jab, input: 5P}
  - {name: Shoryuken, input: 623P, priority: 40, clip: dragon_punch}
  - {name: Hadoken, input: 236P}
  - {name: Shinku Hadoken, input: 41236HS}
  - {name: Sonic Boom, input: "[4]6P", charge: 40}
  - {name: Forward Dash, input: "66"}
  - {name: Throw, input: P+K}
combos:
  - {name: Jab Fireball, sequence: [Jab, 236P], gap: 16}
```

- Directions are numpad digits for a fighter facing right: 6 forward, 4 back, 2 down, 8 up, 5 neutral, 1, 3, 7 and 9 the diagonals. NSGo Game's recognizer mirrors them for a fighter facing left (`fighting.FaceLeft`), so one move set serves both sides. A motion's entries match on distinct, increasing steps within its window, as `fighting.Move.Motion` does.
- An input is an optional charge, a motion and buttons. `(23)` is one entry any of whose directions counts. A direction written twice in a row is a double tap: `66` becomes `6, 5, 6`, since holding 6 would satisfy `6, 6`. `[4]6P` holds back (1, 4 or 7) for `charge` steps, then forward and P; `[2]` holds 1, 2 or 3, `[6]` and `[8]` likewise, and a diagonal or several digits hold exactly those. `P+K` is a chord pressed within `pressWindow` steps and `P/K` either button.
- Labels are letters and `_`; each is read from the action `action` names, or the label in lower case. Without `buttons`, the labels the inputs use become the buttons in order of first use, at most 32.
- Timing is in steps (frames at the game's fixed rate). A motion of n entries gets a window of `window` × (n − 1) steps, so 236 gets 12; the button may come `buffer` steps after a motion of two or more entries, while a one-direction move such as `2K` needs the direction held as the button is pressed. A move may set `window` (its whole window), `buffer`, `charge`, `chargeGrace`, `pressWindow` and `priority`.
- Priority decides which of the moves finished on one step a game performs: 10 per motion entry (a lone 5 counts nothing), 5 for a charge, 1 for a button and 10 for each further chord button, so 41236HS beats 236P, which beats 6P and 5P, and P+K beats P. Equal priorities keep the list's order: list a dragon punch before a fireball, or give it a priority, since 6236 holds both. Two moves with the same input and timing are `movelist-shadowed`.
- A combo lists moves by name or by their exact input; each must be the move performed (the highest priority) within `gap` steps of the one before, as `fighting.Combo` chains them.
- A `.txt` list holds `name = input` lines and `name = move > move` combos, `#` starting a comment, with the default timing.
- `-o` (`<list>.moves.yaml`) is written with `fighting.Encode` and parsed back with `fighting.Parse` before it is kept. `-sheet` (`<list>.movelist.png`) draws each move's name and its input as arrows and buttons, a charge in brackets, and combos joined by `>`, with `kiln prompts`' shapes in its `-style` at `-size` pixels a glyph; buttons take pink, blue, green, red, orange, purple, teal and olive in order unless `buttons` sets a colour. The same file and flags draw the same bytes.
- `-framedata` reads the JSON `kiln framedata` writes and matches each move's `clip` (its name by default) to a clip, ignoring case and treating spaces and dashes as `_`: a move with no clip is `movelist-no-framedata`, a clip no move plays `movelist-framedata-unused`, and `-json` adds each matched move's startup, active and recovery frames. `-report junit|sarif` writes the findings for CI.

### Loot tables

`kiln loottable` writes a game's drop tables as an NSGo Game loot document (`*.loot.yaml`, read by `loot.Parse` and rolled by `loot.Roller`) from rarity tiers and target drop rates, and rolls it on NSGo Game's own `loot.Roller` to show that the rates and pity rules do what the table says. `kiln spec loottable` lists the file's keys.

```sh
kiln loottable dungeon.loottable.yaml -items dungeon.items.yaml
kiln loottable dungeon.loottable.yaml -simulate 100000 -seed 7 -chart chest-drops.png -json
kiln loottable gacha.loottable.yaml -simulate 1000000 -table banner -report sarif -report-out loot.sarif
```

<!-- kiln: dungeon.loottable.yaml -->
```yaml
version: 1
tables:
  - name: chest
    rolls: {min: 1, max: 2}
    guaranteed:
      - item: gold
        count: {min: 5, max: 25}
    entries:
      - {table: common-loot, percent: 60}
      - {table: rare-loot, percent: 9.5}
      - {item: crown, rarity: legendary, percent: 0.5}
      - {nothing: true, percent: 30}
    pity:
      - {name: crown, item: crown, softFrom: 60, softStep: 0.5, guaranteeAt: 80}
  - name: common-loot
    entries:
      - {item: potion, weight: 3, count: {min: 1, max: 3}}
      - {item: arrow, weight: 1, count: 10}
  - name: rare-loot
    entries:
      - {item: gold-ring, rarity: rare, percent: 70}
      - {item: dragon-scale, rarity: epic, percent: 30}
```

- Tables, `rolls`, `guaranteed`, `count` ranges, nested `table` entries, `nothing` entries and `pity` rules are NSGo Game's, written as its loot documentation describes. A table's entries give either a `weight` each or a `percent` each; percentages must add up to 100 and become integer weights in the same ratios, exactly when every percentage has at most 6 decimals (60, 9.5, 0.5 and 30 become 120, 19, 1 and 60) and rounded at 6 decimals by largest remainder otherwise. `-json` lists each entry's percentage, weight and resulting chance, and each table's rounding error in percentage points.
- `rarity` is common, uncommon, rare, epic or legendary, coloured grey, green, blue, purple and orange; `rarities` replaces them with a list of `{name, color}`, rarest last. An entry without one takes its table's `rarity`, and then the first tier. An item keeps one rarity in every table.
- `-items` names an NSGo Game inventory catalog, and every item of the tables must be one of its IDs. `-o` (`<file>.loot.yaml`) is written with `loot.Encode` and kept only when `loot.Parse` reads it back unchanged.
- `-simulate N` rolls every table with weighted entries N times as single picks, then the `-table` (the first table no other names) N times whole, on streams of `random.NewStreams(-seed)`, so one seed always prints the same report. Each entry's share of its table's picks is checked against its expected rate with pity applied, solved exactly from the pity counters' Markov chain, and each item's drops and quantity per roll against the rates multiplied through nested tables, rolls and counts. Every check carries a 95% interval; one in twenty lands outside by chance, so a `loottable-rate-outside` warning that persists across seeds means a conversion or a rule is wrong. Each pity rule reports how often it forced a pick and the longest wait for its target, and a hard rule whose target waits past `guaranteeAt` is `loottable-pity-limit`. Players starting from fresh pity counters roll the table until the rarest tier drops, for the mean rolls to the first legendary.
- `-chart` draws the expected and observed drops per roll of each rarity tier, the expected bar outlined with its interval and the observed bar solid, each tier on its own scale so the rarest stays readable.

### Touch controls

`kiln touchkit` draws a mobile game's on-screen controls, as Unity's On-Screen Stick and Button, Godot's TouchScreenButton and Unreal's Touch Interface give them, packs them into one atlas per scale, and writes the NSGo Game touch layout (`*.touch.yaml`, read by `input.ParseTouchLayout` and built by `input.NewTouchControls`) that places them.

```sh
kiln touchkit -layout action -out-dir assets/touch
kiln touchkit -layout platformer -style solid -accent ff8a00 -mirrored -name platformer-left
kiln touchkit -controls stick:move,button:fire=fire,button:reload=R,pause -safe 59,0,59,21 -json
kiln touchkit controls.touch.yaml -scale 2,3 -screen 667x375 -out-dir assets/touch
```

- `-layout twin-stick` is a move stick and an aim stick, `platformer` a d-pad with jump (`arrowUp`) and attack buttons, and `action` a move stick with A, B, X and Y buttons; every starter layout adds a pause button at the top right. `-controls` lists them instead, each `stick`, `dpad`, `button` or `pause` with `:id` and, on a button, `=glyph`: one to three letters or digits, or an icon, `arrowUp`, `arrowDown`, `arrowLeft`, `arrowRight`, `pause`, `attack`, `dash`, `fire`, `shield` or `interact`. A stick's or d-pad's axes are `<id>_x` and `<id>_y`, a d-pad's actions `<id>_up`, `<id>_down`, `<id>_left` and `<id>_right`, and a button's action is its id.
- The first stick or d-pad goes at the bottom left and a second at the bottom right; otherwise the buttons do, one large, two staggered, or three or four in a diamond in the order south, east, west and north. Sizes and offsets are written for `-reference` (844x390, a landscape phone), following its shorter side, and every control is at least 44 points across. `-mirrored` writes the layout swapped left for right for left-handed play, and `-idle-after`, `-idle-alpha` and `-max-scale` set the layout's fade and growth on large screens.
- The arrows are icons NSGo Game registers, so the layout names them in `icon`. Kiln's other icons are written as text NSGo Game draws instead (`II`, `ATK`, `DASH`, `FIRE`, `DEF`, `USE`), since `input.NewTouchControls` refuses an icon the game has not registered with `input.RegisterTouchIcon`; read back, that text draws the icon again.
- A layout file as the argument draws its controls and checks it instead of writing a new one: a button's `text` draws as letters and its `icon` as that icon. A kind no NSGo Game package registers, or an icon it does not, is `touchkit-unregistered`; a control of such a kind gets no sprites, and an icon Kiln does not draw shows no glyph.
- Every control has `<id>_idle` and `<id>_pressed`; a stick's are its base, sized to its knob travel (`radius`, or half its size's smaller side), with `<id>_knob_idle` and `<id>_knob_pressed` at the knob size NSGo Game's `DefaultVirtualStyle` draws, and a d-pad has `<id>_up_pressed`, `<id>_down_pressed`, `<id>_left_pressed` and `<id>_right_pressed`, plus the four diagonals with `ways: 8`. Round buttons and d-pads are drawn at their size's smaller side, rectangular buttons at their size. Sprites are drawn from distances to discs, rounded boxes and kiln prompts' glyph shapes at each `-scale`, as kiln uikit draws, in `-style` `glass` (translucent, the default), `solid` or `outline`, with `-fg`, `-bg-color` and `-accent` (pressed).
- `<name>.png` and `<name>.json` (`<name>@2x` and on at other scales) are TexturePacker JSON (Array), which NSGo Game's `sprite.LoadAtlas` reads in points at every scale. The layout's `atlas` names the sharpest of them and each control's `skin` its regions (`idle`, `pressed`, `knobIdle`, `knobPressed`, `up` to `right`), so a game that loads the atlas and hands its regions to `TouchControls.SetSkinRegions` draws the kit with `TouchControls.Draw`. An 8-way d-pad's skin has no directions, since `TouchControls` draws a diagonal as two of them over each other; `meta.controls` names every control's regions by role, the diagonals (`upLeft` to `downRight`) included, for a game that draws them itself at `TouchControls.Controls` frames, reading `Button(id).Pressed`, `Stick(id).BasePosition` and `KnobPosition`, and `DPad(id).Direction`, with `TouchControls.DrawNodes` for the accessibility nodes.
- The layout is placed on the reference screen inside `-safe` (`47,0,47,21` by default, a notched phone in landscape) by `input.NewTouchControls` itself. A control under 44 points across at the reference size, or a fixed stick whose `radius` stays under it once placed, is a `touchkit-small-target` error; one the inset screen shrinks under 44 points, which NSGo Game then grows past its drawn size, a warning. Hit areas that cut into each other are `touchkit-overlap`, and a control written past the safe area, which NSGo Game pins inside it, `touchkit-outside-safe`.
- `<name>-preview.png` places the controls on `-screen` (default `-reference`) as NSGo Game would, idle above and pressed below, at `-preview-scale` pixels a point. `-json` adds every control's placed frame and hit area, its regions and every sprite.

### Font atlases

`kiln fontatlas` bakes a TrueType or OpenType font into one glyph atlas for game UI text, or with `-image` turns a hand-drawn pixel font sheet into a bitmap font. Either way it writes `<name>.png`, the AngelCode BMFont text file `<name>.fnt` that NSGo Game's `text.LoadBMFontImage` and most engines read, and the msdf-atlas-gen layout `<name>.json`; `-preview` draws a line of text with the result.

```sh
kiln fontatlas fonts/Inter.ttf -type msdf -em-size 48 -charset ascii,latin1 -out-dir ui/fonts -preview "Score 1200"
kiln fontatlas -image art/pixel-font.png -grid 16x6 -charset ascii -out-dir ui/fonts -preview "PRESS START"
kiln fontatlas -image art/love-font.png -charset-file art/love-font.txt -monospace -out-dir ui/fonts
```

- A font file is baked as `-type` `alpha` (coverage), `sdf`, `msdf` (the default) or `mtsdf` (MSDF with the true distance in alpha) at `-em-size` pixels per em, with `-px-range` pixels of distance field, and keeps the font's pair kerning.
- `-image` reads the sheet's cells left to right and top to bottom and gives them the characters of `-charset` and then `-charset-file` in the order listed, ranges ascending and line breaks left out, so a file holding the sheet's rows line by line names its cells; the default is ascii, space first. A character listed twice is refused.
- `-grid CxR` splits the sheet into columns and rows, and `-cell WxH` cuts cells of that size, both with `-spacing` pixels between cells and `-margin` around them. Without either the cells are detected: when the top-left pixel is not transparent its colour, or `-separator #rrggbb`, is a guide colour, and the cells are the runs between its full rows and columns, as LÖVE's image fonts and many sprite font sheets draw them; otherwise the cells are the runs between fully transparent rows and columns, which have no cell for the space and split a glyph such as `"` that has a transparent column inside. With fixed cells `-separator` names a background colour to clear.
- Each glyph is its cell's pixels trimmed to the ink, copied exactly with no filtering or resampling; the guide colour becomes transparent. It advances its width plus `-letter-spacing` (1); `-monospace` advances every glyph as far as the widest and centres narrower ones.
- The baseline is the row of the cell glyphs stand on, from 0 at its top: `-baseline`, or by default the row most glyphs end on, the lower on a tie, one for all fixed cells and one per detected row. The line height runs from the top of the cells to the bottom of the lowest one, so descenders such as a comma's tail fit.
- The space advances `-space-width` pixels, by default half the widest glyph rounded up plus `-letter-spacing`, or the common advance with `-monospace`; a space whose cell holds pixels advances like any glyph. A font always gets a space, even when the charset leaves it out.
- `-type pixel` (the default with `-image`) writes an unsmoothed font and reports pixels that are neither opaque nor transparent as `fontatlas-soft-alpha`; `-type alpha` keeps soft edges. Every channel of an image font holds the sheet's colours, so a coloured or outlined pixel font draws as drawn. `-em-size`, `-px-range` and the distance field types are for font files and are refused with `-image`.
- A cell for a character with no pixels is `fontatlas-empty-cell`, ink in the spacing or margin around a fixed cell is `fontatlas-cell-overflow`, and a charset longer or shorter than the sheet's cells is `fontatlas-glyph-count`, an error when the cells were detected, since every later glyph would then be the wrong one.

### NSGo Game curves, gradients and label styles

Three commands also write the NSGo Game resource files a game loads directly, as Godot's `Curve` and `Gradient` resources and Unity's `AnimationCurve` and `Gradient` assets carry them. NSGo Game parses each file back before it is written, and the report measures NSGo Game's own evaluation against kiln's.

```sh
kiln fcurve -engine nsgo -key 'jump=0:0;0.3:1@bezier;0.6:0.2@back-out;1:0|cycles:mode=mirror' -key 'shake=0:0;1:0|noise:strength=0.2,scale=8' -o game/curves
kiln gen tex gradient -lut -type radial -exponent 2.2 -smooth -o glow.png -gradient game/glow.gradient.yaml
kiln fontatlas fonts/Inter.ttf -em-size 32 -out-dir game/fonts -label-style game/hud.labelstyle.yaml -label-color gold
```

- `kiln fcurve -engine nsgo` takes no `.glb`: each `-key` is a scalar curve in `matanim`'s `-key` syntax with a file name for its target, written as `<name>.curve.yaml` in `-o`, and `-mod` modifiers follow each curve's own. Linear and constant segments, bezier segments (their auto-clamped handles become NSGo Game Bezier handles a third of the span long, so the two agree exactly) and the easings NSGo Game shares (sine, quad, cubic, quart, quint, expo, circ, back, bounce and elastic, but not `elastic-in-out`) map key for key, and a trailing `cycles` at full influence becomes `extrapolate` `cycle`, `cycleOffset` or `pingPong`, or `extrapolateBefore` and `extrapolateAfter` when its sides differ, with its `count` as `cyclesBefore` and `cyclesAfter`. A side without cycles is `constant` when no other modifier is stacked below it.
- Anything else is baked at `-fps` (30): an `elastic-in-out` segment on its own, and any other modifier stack (NSGo Game's curve noise is its own, not Blender's noise modifier) over the whole curve from its first key to its last or `-end`, as keys whose Bezier handles follow kiln's slopes on each side, or as step keys under `stepped`. `-json` lists each curve's keys, `extrapolate`, what was baked and `maxError`, the largest difference over 2001 samples, past the ends where extrapolation carries the curve; a baked curve holds its last value after the bake, and a repeat that jumps back is a straight line across the frame it falls in.
- `kiln gen tex gradient -lut -gradient` writes the ramp's stops as `<name>.gradient.yaml`. Both mix the stored sRGB channels linearly, so a plain ramp maps stop for stop, two stops at one position included; `-exponent` other than 1 or `-smooth` bends the mix, so each span is split into straight pieces within one 8-bit level, and the report gives the stop count and the largest channel difference over 4096 offsets. Checker and grid textures have no ramp to write.
- `kiln fontatlas -label-style` writes `<name>.labelstyle.yaml` naming the atlas's family, as its `.fnt` face, at the size it was baked at, so a label draws it one atlas pixel to a point, in `-label-color` (white). kiln then loads the font from the written `.png` and `.fnt` with NSGo Game's `text.LoadBMFontImage`, requires its face and size to be the style's, and reports the line height and base it read, which the style keeps by leaving `lineHeight` and `letterSpacing` unset, and the width NSGo Game lays out the `-preview` text (or the atlas's first glyphs) at. The game registers the font under that family, or draws the bitmap font with the style's `Effects()`; kiln bakes no outline or shadow, so the style sets none.
- Where the value jumps, the two disagree for one instant, which the measurements skip: on a constant segment's end or a cycle boundary NSGo Game takes the earlier value and kiln the later, and on a gradient's hard edge the other way round.

### Mouse cursors

`kiln cursor` makes a PC game's cursor set: every cursor at 1x, 2x and 3x with its hotspot, as PNGs, Windows cursor files and a Go file an NSGo app imports.

```sh
kiln cursor -style 3d -o assets/cursors -preview cursors-sheet.png
kiln cursor -shapes arrow,pointer,attack,busy -style outline -fg ffd166 -bg-color 1b1f27 -size 24 -scales 1,2
kiln cursor sword.glb -name attack -hotspot 2,2 -o assets/cursors-sword
kiln cursor gem.png -hotspot 16,16 -scales 1,2
```

- With no file, it draws the built-in `arrow`, `pointer` (a pointing hand), `grab`, `grabbing`, `crosshair`, `attack` (a sword), `interact` (an arrow with a badge), `text` (an I-beam), `busy` (an animated spinner), `forbidden`, `resize-ew`, `resize-ns`, `resize-nwse`, `resize-nesw` and `move`; `-shapes` picks some. They are drawn as `kiln prompts` draws its glyphs: `-style flat` fills the body in `-bg-color`, `outline` leaves it hollow inside a `-fg` border, and `3d` adds a bevel, a base and a shadow, with details in `-fg` and the border in `-outline` (default `-fg`).
- A PNG is fitted into the square, centred, and a model is rendered and framed as `kiln icon` does (`-yaw`, `-pitch`, `-fov`, `-render-size` and the studio flags), with a silhouette outline one pixel wide at 1x and, in the `3d` style, a drop shadow.
- `-size` is the edge at 1x (32 by default) and `-scales` the integer scales, 1 among them and each at most 256 pixels. `-hotspot x,y` is in pixels at 1x and scales with each image; built-in cursors default to their point, such as the arrow's tip, the fingertip, the sword's tip or a crosshair's centre, and a PNG or model to `0,0`.
- The output directory holds `<name>.png` and `<name>@<k>x.png` for each scale, `<name>.cur` with one entry per scale and its hotspot, and `cursors.json`, which lists every cursor's files and its hotspot at each scale. `.cur` entries are 32-bit bitmaps with alpha and an AND mask, which every Windows version and cursor loader reads, rather than the PNG entries only Windows Vista and later accept.
- The busy cursor has `-frames` frames (8 by default), `busy-<i>.png` after the first, and `busy.ani`, an animated Windows cursor showing each frame for `-rate` sixtieths of a second (6, a tenth of a second, by default).
- `cursors.go` embeds the PNGs and declares each cursor as an NSGo `*core.CustomCursor` with its 1x `Image`, its 2x `Image2x`, its hotspot in points and the named cursor to fall back on; the package is named after the directory unless `-go-package` names it. Set one on a view with `core.Style{CursorImage: cursors.Pointer}`. NSGo's custom cursors have no 3x image and do not animate ([nsgo#5126](https://github.com/nsgo-dev/nsgo/issues/5126)), so the busy cursor also gets `BusyFrames` and `BusyFrameTime` for the app to swap on a timer.
- Godot takes a cursor with `Input.set_custom_mouse_cursor(load("res://cursors/pointer.png"), Input.CURSOR_POINTING_HAND, Vector2(11, 1))` and Unity with `Cursor.SetCursor(pointer, new Vector2(11, 1), CursorMode.Auto)`, the hotspot read from `cursors.json` for the scale loaded.
- `-preview` draws a contact sheet at true size, a row per scale, with each hotspot marked by a red cross.

### Achievement and trophy icons

`kiln icon -achievement` draws a game's achievement icons, an unlocked and a locked icon per achievement at a store's sizes, from a YAML or JSON manifest (`kiln spec achievements` lists its keys). Each entry has an `id`, which names its files, a `name`, and one of `model`, `scene` or `image` (2D art framed as it is), with optional `rarity`, `frame` (`none`, `square`, `round` or `circle`) and `bg` colour. `hidden: true` marks a secret achievement.

```sh
kiln icon -achievement game.achievements.yaml -platform steam -out-dir out/steam -sheet out/achievements.png
kiln icon -achievement game.achievements.yaml -platform generic -sizes 128,64 -locked silhouette -lock-glyph -format jpg
```

- Models and scenes render with `kiln icon`'s camera, studio lighting, outline and drop shadow flags, framed on a backdrop in the rarity's colours, `bg`'s, or a neutral slate. `-rarity` gives entries without a rarity theirs, and `-outline` is in pixels at the largest size.
- `-locked gray` (the default) keeps no colour and 60% of the luma, `dim` keeps 30% of each pixel's saturation at 42% brightness, and `silhouette` draws the item's shape in near black over a gray backdrop. `-lock-glyph` adds a padlock badge that Kiln draws itself.
- A hidden achievement's locked icon is one gray placeholder with a question mark, the same for every hidden achievement in a frame shape, so it gives nothing away. A hidden entry without art uses it unlocked too.
- `-sizes` replaces the preset's sizes, each `N` or `WxH`; with more than one size every name ends in `_<W>x<H>`. `-format` picks PNG or JPEG where the store takes both, and JPEG icons are flattened onto black.
- The output directory gets `achievements.json`, listing each id's files with their variant, size and pixel hash and whether they are the placeholder. `-sheet` also writes a contact sheet with each achievement unlocked beside locked. Rendering defaults to `-device cpu`, so a manifest gives the same bytes on every run within one `GOARCH`.

| Preset | Sizes | Format | Unlocked / locked files | Source |
| --- | --- | --- | --- | --- |
| `steam` | 256x256, square, at least 64x64 | PNG, or JPG | `<id>_ACHIEVED`, `<id>_UNACHIEVED` | Steamworks [Step by Step: Achievements](https://partner.steamgames.com/doc/features/achievements/ach_guide): square 256x256 PNG recommended, JPG accepted, as small as 64x64; bulk-uploaded icons named by API name with `_ACHIEVED` or `_UNACHIEVED` are matched automatically |
| `xbox` | 1920x1080 | PNG | `<id>`, `<id>_locked` | Partner Center [achievement configuration](https://learn.microsoft.com/en-us/gaming/gdk/docs/services/player-data/achievements/event-based/config/live-achievements-eb-portal) and [`xbox xbl achievement-image`](https://learn.microsoft.com/en-us/gaming/gdk/docs/tools/xbox-cli/commands/xbl/achievement-image): one 1920x1080 PNG of at most 20 MiB per achievement. The store takes only the unlocked image; the locked one is for the game's own UI |
| `playstation` | 240x240 | PNG | `<id>`, `<id>_locked` | Sony publishes trophy requirements only in its partner portal; 240x240 is the size of the icons in PS4 trophy packs. Check the portal and use `-sizes` if it differs |
| `generic` | 256, 128 and 64 | PNG, or JPG | `<id>_unlocked_<W>x<H>`, `<id>_locked_<W>x<H>` | Kiln's own, for in-game UI |

### Inventory item icons

`kiln icon -catalog` bakes one icon per item of an NSGo Game inventory item catalog (`pkg/inventory`, version 1 or 2). Items name no model, so each item's model is `<id>.glb` in `-models` (the catalog's directory by default), or `.gltf`, `.obj`, `.fbx`, `.vox`, `.sculpt.yaml`, `.cad.yaml`, `.assembly.yaml` or `.scene.yaml`, the first found in that order. `-model-map` names a YAML file of `<id>: <path>` lines, relative to the file, for models named otherwise.

```sh
kiln icon -catalog items.yaml -models models -out-dir resources -size 128 -outline 2
kiln icon -catalog items.yaml -model-map items.models.yaml -out-dir resources -rewrite items.yaml
```

- `-out-dir` is the directory the game's `asset:` URIs name, its resources directory. An item whose `icon` is an `asset:` path to a `.png` gets its icon there; an item without one gets `icons/<id>.png`. Any other icon, such as a URL, keeps its value, warns `icon-catalog-uri` and gets `icons/<id>.png`.
- An item with no model gets no icon, warns `icon-model-missing` at its line, and is listed under `missing` in `-json`. Items that share an icon path share its model too, which is baked once; two models for one path is an error.
- `-rewrite` writes the catalog, comments kept, with each baked item's missing `icon` set to its `asset:` URI, and may be the catalog itself. The camera, lighting, outline, shadow and rarity flags apply to every item, and rendering defaults to `-device cpu`, so a catalog gives the same bytes on every run within one `GOARCH`.

### Ability and status-effect icons

`kiln abilityicons` draws a game's ability and status-effect icons from a YAML spec, as action bars and buff rows show them, and writes them as NSGo Game data (`pkg/ability` and `pkg/stats`, both experimental in NSGo Game 0.7): an ability set whose abilities find their icons by ID, and the statuses as stats effects. `kiln spec abilityicons` lists the spec's keys.

```sh
kiln abilityicons hud.abilityicons.yaml -o art -name hud
kiln abilityicons hud.abilityicons.yaml -size 32 -frame hex -cooldown 0.25 -icons
```

<!-- kiln: hud.abilityicons.yaml -->
```yaml
abilities:
  - id: fireball
    element: fire
    glyph: flame
    action: cast
    costs: [{resource: mana, amount: 20}]
    cooldown: 6s
    effects: [{effect: burn, to: target}]
statuses:
  - {id: burn, kind: debuff, element: fire, glyph: flame, duration: 6s, maxStacks: 5, stacks: 3, remaining: 0.4}
```

- An ability is an NSGo Game version 2 `ability.Def` in its own YAML fields (`costs`, `cooldown`, `charges`, `recharge`, `castTime`, `tags`, `requires`, `blockedBy`, `effects`, `cues`, `params` and the rest), checked by `ability.Validate`, plus `element` and `glyph`. IDs are a letter then letters, digits, `_` and `-`, unique across abilities and statuses.
- `glyph` is `sword`, `shield`, `flame`, `frost`, `bolt`, `heal`, `poison`, `haste`, `slow`, `stun` or `shield-break`; `element` (`physical` by default) is `fire`, `frost`, `lightning`, `nature`, `poison`, `holy`, `arcane` or `shadow` and colours the backdrop and the glyph. The glyph goes through `kiln icon`'s outline and drop shadow and onto `kiln icon -achievement`'s bevelled backdrop, in a `-frame` of `round`, `square` (rounded corners) or `hex`.
- Each ability gets a ready frame named by its ID, `<id>.disabled` in gray, `<id>.cooldown` with the part still cooling down darkened, `-cooldown` (0.6) of a turn ending at twelve o'clock, when it has a cooldown or a recharge, and `<id>.noresource` tinted blue when it has costs.
- A status (`kind` `buff` or `debuff`) gets one frame named by its ID: a green or red border that is also its duration ring, bright over the `remaining` fraction (1) of a turn from twelve o'clock and dim after, and a badge with `stacks` when it is above 1. It is written as a stats effect of that name, timed for `duration` in `-step-rate` (60) steps a second, rounded up, or infinite without one, tagged `element.<element>`, granting `status.<kind>.<id>` and stacking to `maxStacks`. The effects change no stats, since the spec names none; a game adds their modifiers.
- The files go to `-o` under `-name`: `<name>.png`, one row per ability's states and the statuses after (`-cols` packs a plain grid), `<name>.json`, a TexturePacker atlas `sprite.LoadAtlas` reads, `<name>.abilities.yaml`, written with `ability.Encode` with each ability's `element.<element>` tag added, and `<name>.stats.yaml`, written with `stats.Encode`. Both are parsed back before they are written. `-icons` also writes each frame to `<name>/<frame>.png`.
- NSGo Game's `ability.Def` has no icon field, so the atlas frame named by the ability's ID is its icon. It draws in pure Go, the same bytes for the same spec and flags on one architecture.

### Visual novel portraits

`kiln portrait` draws a speaking character's expression portraits, as Ren'Py side images or Live2D and VRoid expression exports are used, into one packed atlas and an NSGo Game visual novel cast file whose expressions name its frames.

```sh
kiln portrait aiko.glb -id aiko -name Aiko -color '#e06c75' -slot left -o out/aiko -preview out/aiko-sheet.png
kiln portrait aiko.glb -expressions faces.portrait.yaml -framing head -toon -outline 2 -bg-color '#1b1f27'
kiln portrait cast.portrait.yaml -size 384 -ss 2 -o assets/portraits
```

- The model must be rigged: the framing is measured in head heights, from its `Head` joint (`-head-bone` names another) to the top of the vertices the head carries, so hair falling past the chin does not loosen it, and every expression of a character is drawn through that one camera, fitted to the framing's box at rest, so a game swapping expressions sees no jitter. `-framing bust` (the default) holds the head and shoulders, `head` the head alone and `full` the whole model; `-yaw`, `-pitch` and `-fov` turn and widen the camera.
- `-expressions` picks presets, `neutral`, `smile`, `angry`, `sad`, `surprised` and `blink` by default, also `relaxed` and `wink`. Each binds to the model's VRM expression of that name (`happy` for smile), else the ARKit shapes `kiln vrm` mixes for it, else the facial pack of `kiln morph -pack facial`, one family per expression; `-json` reports which under `family`.
- A `*.portrait.yaml` (`kiln spec portrait`) gives expressions of its own, each a `preset`, morph `weights` over it and an optional `head` and `eyes` turn in degrees: the head turns the `Head` joint, the eyes `LeftEye` and `RightEye` where `kiln rig -face-bones` added them, else VRM's look expressions or ARKit's `eyeLook` shapes. Passed as the argument, its `characters` each name a `model` with their cast `id`, `name`, `color`, `slot` and `default` expression, and all of them share one atlas and cast.
- The output directory holds `portraits.png`, trimmed frames named `<id>/<expression>` that keep their place in the untrimmed square portrait; `portraits.json`, its TexturePacker JSON that `sprite.LoadAtlas` reads; and `cast.yaml`, written by `vn.EncodeCast`, which `vn.ParseCast` and `Cast.CheckFrames` load with that atlas as a `vn.Style`'s portraits. The cast is checked with vn's own rules before anything renders.
- Every portrait shares one studio light rig (`-studio-preset 3-point` by default). The background is transparent unless `-bg-color` fills it; `-outline` and `-shadow` add `kiln icon`'s ink outline and drop shadow, and `-toon` draws the anime look of `kiln views -shading anime`. `-preview` writes a contact sheet, a row per character, each portrait labelled with its frame.
- `-json` reports each character's camera and the head's box in the portrait, and each expression's weights, frame, pixel hash and where the `Head` joint projects, the same for every expression. Rendering defaults to `-device cpu`, so a run gives the same bytes every time within one `GOARCH`.

### Card faces

`kiln cardface` draws a card game's faces from its NSGo Game card set, the YAML `deck.ParseCardSet` reads, so the art comes straight from the data, as nanDECK, Squib and Component.Studio merge a spreadsheet into a template. A `*.cardface.yaml` layout (`kiln spec cardface` lists its keys) places the frame, the art and the text boxes; without `-layout` a built-in one draws a frame by rarity, `art/<id>.png` beside the deck, the name, a cost badge, the type and the rules.

<!-- kiln: cards.cardface.yaml -->
```yaml
version: 1
size: [250, 350]
strings: [names.csv]
frame:
  by: rarity
  colors: {common: '#4a7bb7', rare: '#c9962b'}
art: {rect: [18, 56, 214, 136], path: 'art/{id}.png'}
boxes:
  - {name: title, text: '{name}', rect: [54, 14, 180, 34], font: bold, size: [10, 20], maxLines: 1}
  - {name: cost, text: '{cost}', rect: [8, 8, 42, 42], shape: circle, fill: '#1d3557', stroke: frame, color: '#ffffff', font: bold}
  - {name: damage, text: '{effects.damage.amount}', rect: [8, 300, 40, 40], shape: circle, fill: '#9b2226', color: '#ffffff'}
  - {name: rules, text: '{rules}', rect: [26, 212, 198, 84], size: [8, 16]}
back: {text: STARTER, font: bold}
cards:
  defend: {art: art/shield.cad.yaml, rules: 'Gain 5 Block. Retain.'}
```

```sh
kiln cardface cards/starter.yaml -layout cards.cardface.yaml -o out/cards -atlas
kiln cardface cards/starter.yaml -layout cards.cardface.yaml -o out/print -print -bleed 3mm -dpi 300 -paper a4
```

- A template writes `{field}`, or `{field|upper}`, `|lower` or `|title`: the card's `id`, `name`, `cost`, `type`, `rarity`, `target`, `keywords`, `upgrade`, `rules`, `flavor`, any `effects.<op>.<arg>` of its first effect with that operation, any `attrs.<name>` of the card set's attributes, or a field the layout's `cards` sets for some cards. A box whose text comes out empty is left out, so a damage badge shows only on cards that deal damage.
- `rules` is the card set's `text`, its `{amount}`-style placeholders filled from the effects, or else is written from the effects: "Deal 6 damage.", "Gain 5 Block.", "Draw 2 cards.", "Apply 2 Vulnerable.", then the keywords. `flavor` is the card set's `flavor`; a `text` or `flavor` that is a key in the string tables shows its translation. The card set's `art`, relative to the card set's directory, replaces the layout's art path. A card's fields in the layout's `cards` replace all of these.
- `name` is looked up in the layout's `strings` and `-strings` tables (`.csv`, `.po` or `.xlf`, as `kiln localize` reads them) for `-locale`, so a set that names its cards by keys such as `card.strike` shows their translations; a key a table lacks is a `cardface-missing-string` warning and shows as written.
- The frame takes its colour from `frame.colors` by the value of the `frame.by` field, such as rarity, type, or a faction set in `cards`; `frame` as a box's `fill`, `stroke` or `color` is that colour.
- Each box wraps its text at spaces and shrinks it in half-pixel steps from the largest `size` to the smallest until it fits, as `kiln localize` does. Text that does not fit at the smallest is `cardface-overflow`, an error unless the box or file says `overflow: warn`, located at the box in the layout (at the card in the deck with the built-in layout).
- Art is a PNG or JPEG filling `art.rect` by `fit` (`cover` crops, `contain` letterboxes), or a `.glb`, `*.scene.yaml` or Kiln model file rendered as `kiln icon` frames it, on `-device cpu` by default. A card with no art file shows a cross and is a `cardface-art-missing` warning.
- The output directory gets `<id>.png` per card and `back.png`. `-atlas` packs them into `atlas.png` with metadata in `-atlas-format`, `json` by default, naming each card id's rectangle. `-cards` draws only some ids.
- `-print` lays the faces on `-paper` (`a4`, `a3` or `letter`) at `-dpi`, drawn again at that resolution with square corners and extended by `-bleed` past the layout's `trim` (63x88 mm by default), with crop marks at every trim line in a 10 mm margin, as `print-<n>.png`; the backs go on `print-back-<n>.png` with the columns mirrored for long-edge duplex. The pages record their DPI. With 3 mm of bleed, poker cards fit two by two on A4; `-bleed 0` fits three by three.

### Card tables

`kiln cardtable` lays out the table a card game is played on as an NSGo Game board file, the `cards.BoardDoc` that `cards.ParseBoardDoc` and `cards.LoadBoard` read, and draws a playmat with every slot at the rectangle the board holds. `-preset` lays out `solitaire` (Klondike: stock, a waste showing three cards, four foundations of 13 and seven tableau columns), `duel` (two players, each with a hand, a graveyard, a field of `-field` cells and a deck, the second player's side turned half a turn), `tabletop` (a draw pile, discard and market in the middle and a hand and play row for each of one to four `-players`, half of them across the table) or `poker` (a deck, five community cells and a muck, and two hole cards for each of two to nine seats on an ellipse, mirrored left to right). A zone list lays out your own table instead:

<!-- kiln: market.cardtable.yaml -->
```yaml
version: 1
card_size: [125, 175]
table_size: [1000, 640]
zones:
  - {id: draw-pile, kind: deck, rect: [40, 228]}
  - {id: discard, kind: pile, rect: [193, 228], accepts: [red, black]}
  - {id: market, kind: row, rect: [360, 228], cards: 4, deal: 3, grab: none}
  - {id: p1.hand, kind: hand, player: 1, rect: [200, 425]}
  - {id: p2.hand, kind: hand, player: 2, rect: [200, 10], hidden: true}
```

```sh
kiln cardtable -style duel -o out/duel
kiln cardface cards/starter.yaml -o out/cards
kiln cardtable -style poker -players 8 -with-cards out/cards -o out/poker
kiln cardtable market.cardtable.yaml -card-size 100x140 -table-size 1100x700 -o out/market
```

- A zone's `kind` picks its slot's layout, sized for `cards` cards of `-card-size`: `deck` a Stack stepping down and right, grabbed from the top and dealt face down; `pile` a Stack, spread to the right when it shows several cards; `column` a Stack whose cards all show, as a tableau; `hand` a Fan with room for its end cards' tilt and sag; `row` a Grid of `columns` cells, its capacity its cells. `rect` is `[x, y]`, or `[x, y, w, h]` no smaller than that, in board units, which are playmat pixels.
- `accepts`, `capacity` and `grab` (`any`, `top` or `none`) go into the board file as the slot's rules. `label`, `player`, `deal`, `down` and `hidden` are Kiln's: the playmat writes the label (by default the id without its `p<n>.` prefix), tints each player's area, and the preview deals `deal` cards, the first `down` of them, and all of a `hidden` zone's, face down. A board file holds only slots, so a game reads ownership from the `p<n>.` ids.
- Zones may not overlap or leave the table; a style on a `-table-size` too small for it says the size it needs. Without `-table-size` a style takes the smallest table that holds it and a zone list its `table_size`, else its zones' extent with the same margin on every side; `-card-size` defaults to `kiln cardface`'s 250x350 face, so its images fill the slots exactly.
- The output directory gets `board.yaml`, written by `cards.EncodeBoardDoc` and checked by parsing and loading it back, `table.cardtable.yaml`, the zone list with every default filled in, which lays out the same table again, and `playmat.png`: felt in `-felt` with a soft light and grain, the players' areas, each zone's outline and its card-sized slots at the poses the slot's layout gives. `-with-cards` takes a `kiln cardface` output directory and writes `preview.png`, adding its faces in name order and `back.png` for face-down cards to the board with `Board.Add` and drawing them in `Board.DrawOrder` at their poses.
- Everything is drawn on the CPU, so a run writes the same bytes every time within one `GOARCH`; `-json` reports every slot's rectangle, layout and rules, the players' areas and the images' pixel hashes.

### Tile maps

`kiln tilemap` paints a level with a tileset `kiln tileset` rendered: it lays out a plan of open and solid cells, picks each cell's tile from its neighbours by the tileset's blob or Wang rules, and writes a Tiled map (`-tmx`), an LDtk project (`-ldtk`), a Godot 4.3+ scene (`-godot`) and an NSGo Game scene (`-o`).

```sh
kiln tilemap -tileset tiles/ground.json -gen bsp -size 64x48 -seed 7 -layers ground,walls,decor -tmx maps/level.tmx -ldtk maps/level.ldtk -godot godot/level.tscn -nav -o level.scene.yaml
kiln tilemap -tileset tiles/cliffs.json -orientation staggered -gen wfc -size 24x48 -layers ground,walls -occluders -tmx maps/cliffs.tmx -godot godot/cliffs.tscn
kiln tilemap -tileset tiles/ground.json -map maps/rooms.txt -navmesh maps/rooms.navmesh.yaml -nav-radius 6 -navmesh-preview out/rooms-nav.png
kiln tilemap -tileset tiles/ground.json -gen cave -size 512x512 -layers ground,walls -chunks 32 -o caves.scene.yaml -tmx maps/caves.tmx
```

- `-gen bsp` and `-gen ascii` (`-map`) are `kiln gen kit dungeon`'s room-and-corridor layout and ASCII map; `-gen cave` is `kiln gen mesh cave` cut at walking height and scaled to fit, so stalagmites show as rock. The map's border counts as more of the same terrain, so ground running off the edge gets no rim.
- `-gen wfc` collapses a plan with `kiln wfc`'s solver from the neighbourhoods the tileset draws: neighbouring cells only where what their tiles show of the terrain agrees, so every ground cell has a tile even when the tileset leaves some neighbourhoods out. Its terrain stays inside a solid rim one cell wide, and the plan holds at most 65536 cells.
- `-rules ground.rules.yaml` writes that adjacency as an NSGo Game WFC rule set, which `procgen.ParseRules` reads, so a game lays out new ground layers with `procgen.WFC`, whatever `-gen` laid out this map. Each tile is named as the `-o` scene's tile layer rows place it, the local ID in its YAML tileset followed by any flips (`12`, `3hd`), and `.` is an empty cell, so a game writes the solved grid's tile names into a tile layer's rows. Tiles that fit the same neighbourhood share its weight, and every tile but `.` is walkable, so `procgen.WFC` keeps the ground in one piece unless the game sets `AllowDisconnected`. Only orthogonal maps qualify, since the rules pair cells left and right or up and down, and `procgen.WFC` takes no pins ([nsgo-game#4246](https://github.com/nsgo-dev/nsgo-game/issues/4246)), so the solid rim is the game's to keep.
- Square tiles lay out orthogonal maps, iso tiles (`kiln tileset -view iso`) isometric maps, by default, or staggered ones, and hexagons hexagonal maps, each named as Tiled names them. `-stagger-axis y` shifts every other row and suits pointy-topped hexagons, `x` every other column and flat-topped ones; `-stagger-index` picks the odd or even rows. On a staggered or hexagonal map a plan cell is the map cell of the same column and row, and a tile follows the neighbours its sides and corners touch there. Wang corner tilesets sit on orthogonal and isometric maps only.
- A hexagon tileset is `.json` metadata like `kiln tileset`'s with `"layout": "hex"`, `"hex": "pointy"` or `"flat"`, and each tile's mask setting bit k for the k-th side, clockwise from north-east (pointy) or north (flat), that borders the terrain.
- A Wang corner tile sits between four plan cells, so its map is one tile smaller each way than the plan, and its collision follows the terrain at each tile's corners in half-tile steps.
- `ground` paints the open cells and `walls` the solid ones with the same tileset; `decor` lists the ASCII map's doors, pillars, stairs, chests, lights and player start as points. Collision always comes along, covering the solid cells exactly: rectangles on an orthogonal map, parallelograms of diamonds on an isometric or staggered one, and one polygon per run of hexagons along a row or column.
- Where several tiles fit a cell, `-seed` picks among them. `-flip` also lets every tile stand flipped or turned wherever that fits, which fills in a tileset that draws only some neighbourhoods; a lit 3D tile then shows its light from another side. Iso and hex tiles only mirror left to right, which keeps their floor at the bottom. Cells no tile fits stay empty and are counted in the JSON report.
- `-occluders` gives every walls tile a light occluder, the outline of its largest opaque island as `kiln spritephysics` traces it: an `OccluderPolygon2D` on the Godot TileSet's occlusion layer, in Godot 4.3's one polygon per tile, and an `occluders` group of polygons in the Tiled map. The Godot ground layer casts no shadows, since the floor may use the walls' tiles.
- `-tmx` writes Tiled's XML format, or its JSON map format when the file is named `.tmj` or `.json`, with the same content either way; a scene's `tilemap.source` loads `.tmx` and `.tmj` but not `.json`. The Tiled map names the `.tsx` when `-tileset` is one and embeds the sheet otherwise; on an isometric map its objects sit in Tiled's unprojected object space. The Godot scene of an orthogonal map paints with the TileSet `kiln tileset -godot` wrote (`-godot-tileset`, by default the tileset's name with `.tres`); any other map, or one with `-occluders`, gets its own TileSet beside the scene, whose `tile_shape`, `tile_layout` and `tile_offset_axis` place each cell where Tiled does. `-nav` adds a navigation region over the open cells.
- `-ldtk` writes an LDtk 1.5 project of one level naming the sheet by its path from the project: a Tiles layer per tile layer, a `decor` Entities layer with one tile-sized entity per marker, named by its kind, and a `collision` IntGrid layer whose value 1, `wall`, marks the solid cells, on half tiles for a Wang corner tileset. LDtk has no collision or occluder polygons, so that grid stands for the collision, which covers the same cells, and occluders stay in the Tiled map and the Godot TileSet. LDtk lays levels out on square grids of square tiles and flips tiles but never turns them, so other maps and `-flip` are refused.
- `-ldtk-rules` makes the LDtk project's tile layers auto-layers of its `collision` IntGrid layer, so painting walls on that grid in LDtk retiles the map. Each holds a rule group named after it with one 3x3 rule per neighbourhood the tileset draws, picking among the tiles drawn for it, that checks the four sides and, for a blob tileset, each corner whose two sides are the terrain; the open cells are the grid's empty ones, and a cell past the level's edge reads as the terrain, which tiles the edge as `kiln tilemap` does. The project also carries the tiles the rules place, each cell keeping the tile `kiln tilemap` picked, so LDtk shows the map before it reruns the rules and NSGo Game, which draws only those baked tiles, renders the same map as the Tiled one. A Wang corner tileset matches terrain at its tiles' corners, which a grid of the tiles' own cells cannot hold, so only blob and Wang edge tilesets have rules.
- The NSGo Game scene writes a YAML tileset beside itself, and both name the sheet by its path from the scene's project root, so the sheet must sit inside that project. Its inline tile grid takes the map's orientation, stagger and hexagon side, in a version 4 scene for an isometric, staggered or hexagonal map, so every map loads without the Tiled one. Its collision shapes, occluders and markers lie where NSGo Game's `tilemap.Tilemap` puts the cells, with an isometric map moved right by the grid's `offsetX` so it starts at x 0, as Tiled draws it; the collision shapes are boxes on an orthogonal map and polygons on the others. The tileset is version 2, with what `kiln tileset -nsgo` writes traced from the sheet: collision polygons on physics layer `collision`, the terrain NSGo Game repaints as kiln does, edge cells included (with `ApplyAutotile` or `ApplyTerrain` for blob and Wang edge tilesets; a Wang corner map holds its terrain on the tiles' corners, so a game reads them with `TerrainCorner` and paints them with `ApplyTerrainCorners`, since `ApplyAutotile` takes the corners from the cells around them and would repaint a wall one plan cell thick as floor), every island of a square tile as navigation polygons, the `surface` custom data and, with `-one-way`, one-way ledges. The walls place the same tiles on the solid cells, so a game bakes navigation from the ground alone with `navbake.FromTilemapLayersOptions(m, navbake.TilemapLayersOptions{MapLayers: []string{"ground"}})`, and collides with the walls through `tileshape.Options{LayerNames: []string{"walls"}, PhysicsLayer: "collision"}`. With the walls layer the scene's `map` layer holds an `occluder2d` of shape `tilemap` casting the walls tiles' shapes on physics layer `collision`, and every light marker of the decor layer is a warm `light2d` point light four tiles across.
- `-events` makes the scene's chests, stairs and doors NSGo Game map events, `map_event` components NSGo Game's scene runtime plays, in place of plain decor points; it needs the decor layer and `-o`. A chest is an `action` page that gives `-chest-item` and sets its self switch `opened`, then an `action` page with no commands once the switch is on; stairs are a `touch` page that transfers the player to `-stairs-to scene[@x,y]`, a scene path with an optional tile cell, or `@x,y` for a cell on the same map; a door is a `touch` page that sets its self switch `open`, then a `touch` page with no commands, so a game swaps the door's graphic on `map_event.page_changed`. A map with a chest needs `-chest-item` and one with stairs `-stairs-to`. The decor points have no sprite, so the pages set none; a game that gives the chest a sprite adds the opened frame to its second page. The Tiled, LDtk and Godot files keep the plain points.
- `-navmesh` bakes a 2D navigation mesh as Godot's NavigationPolygon bake does, in NSGo Game's own versioned YAML, which `navbake.Parse` reads and `Mesh.NavMesh` turns into the `pathfind.NavMesh` a game searches. NSGo Game's `navbake` shrinks the open cells by `-nav-radius` pixels, from the walls and the map's edge, and cuts them into convex polygons, on every grid. A door marker's cells become polygons of area `door` with flags walk and door, which a game closes with `SetPolygonFlags`; a plan has no jumps or drops, so the mesh has no off-mesh links. A walkable area split into islands no edge joins, such as a pocket no opening reaches or a corridor narrower than the agent, reports `navmesh-islands`, and a radius that leaves nothing `navmesh-empty`. `-navmesh-preview` draws the cells with the polygons over them, coloured by island with the doors in orange, and the longest path from the player start.
- `-chunks N` splits a large map into chunks of `N` tiles a side for NSGo Game's tilemap chunk streaming, as Tiled's infinite maps and `.world` files and LDtk's multi-level worlds split one; `N` is a power of two from 2 to 256, as NSGo Game's chunks are. The scene (`-o`) keeps its YAML tileset and its collision and decor layers, and its tiles go to `<scene>.chunks/<layer>/chunk_<x>_<y>.yaml`, one directory of NSGo Game's chunk YAML per tile layer, which its grid names with `chunks: {dir, size}`, so NSGo Game loads and unloads them as the scene's view moves, with no game code, in any orientation; the stream needs no index. The Tiled map (`-tmx`) of an orthogonal map becomes a `.world` of its name placing `<map>.chunks/<map>_<x>_<y>.tmx` per chunk and `<map>_objects.tmx`, which Tiled opens as one map and NSGo Game's `LoadTiledWorld` streams as levels. The stream carries tiles only, so collision shapes, occluders, markers and the navmesh stay whole, in the scene's layers, the objects map and the navmesh file, and no shape is cut at a chunk's edge. The last chunks of a map `N` does not divide overhang it with empty cells in the scene's chunks and are cut at its edge in the Tiled world. A chunk with no tile on any layer is left out of both, since the stream loads a chunk its store does not hold as an empty one, and reported as `tilemap-chunk-empty`; a rerun removes the chunk files it no longer writes. The LDtk project and the Godot scene stay whole.

### Metroidvania worlds

`kiln world` generates a world of connected rooms with a lock-and-key progression for a metroidvania or a Zelda-like dungeon, as Dormans' mission graphs and Unexplored's cyclic generation do, and writes it in the files NSGo Game, Tiled and LDtk read.

```sh
kiln world -seed 7 -rooms 16 -keys 3 -loops 2 -o out/world -preview out/world.png -json
kiln world -seed 7 -items double-jump,dash,boss-key -tileset tiles/ground.json -cell 24x14 -o level/world -preview out/world-tiles.png -preview-scale 8
```

- The progression graph is NSGo Game's `procgen.GenerateGraph`: a critical path from the start to the goal holding about half the `-rooms`, branches for the rest, `-keys` locked doors along the critical path, each with its key in a branch of an earlier zone, and `-loops` extra doors closing cycles within a zone. A zone is the rooms behind the same number of locks; when no branch of a zone has room for its key the graph adds a room and the branches shrink to make up for it, so the world can end up a room or two off the count asked for, which the notes say. `-items` names the keys in lock order, by default double-jump, dash, red-key and so on.
- Each room is one to two by two screen cells of `-cell` tiles (20x12 by default), the start one cell and the goal, a boss room, as large as fits. A search places every room beside the rooms it connects to without overlapping another, and every door sits in the middle of a cell along the wall two rooms share, three tiles wide, so rooms need no corridors. An attempt that finds no layout, or whose world does not solve, is followed by the next, from the seed and the attempt number, up to `-attempts`.
- A room's tiles come from `kiln tilemap`'s generators in its zone's theme: caverns, ruins, mines, lava, ice and crypt in zone order, the ruins and the crypt as rooms and corridors (`-gen bsp`), the others as caves. A wall rings each room, every door cuts its opening and a corridor two tiles wide to the room's middle, and open tiles those corridors do not reach are filled, so a door's opening lies on the same world tiles in both rooms and no tile is cut off. A key lies on the open tile farthest from the door its room is entered by; the start and the goal are each room's middle.
- A solver then walks the world from the start with an inventory, entering every area of open tiles it can reach through open doors and doors whose key it holds and picking up the keys there until nothing new turns up. A world it cannot finish is never written: `world-key-unreachable` names a key behind its own lock or past one the walk never opens, `world-room-unreachable` a room it never enters, and `world-door-blocked` a door walled up on either side or a room whose doors, key or markers lie in separate areas, each with the room as its object and its index in the room map as its field. `-json` lists the walk's order of keys.
- `-o` gets `world.rooms.yaml`, an NSGo Game room map whose rooms bound the camera with a slide between them, and `world.worldmap.yaml`, a map definition for the minimap with the doors as links and markers for the start, the goal, each key and each lock, labelled by the key.
- `-tileset` (square blob or wang-edge tiles, as `kiln tilemap -tileset` reads) also paints every room with ground and walls layers and writes it as a Tiled JSON map, `rooms/<room>.tmj`, with collision and a `decor` group of `start`, `goal`, `key`, `lock` and `door` points, a key or lock named by its key and a door by the room it leads to; `world.world` places those maps for Tiled's world view and NSGo Game's `tilemap.LoadTiledWorld`, and `world.ldtk` holds every room as a level of a Free LDtk world, which NSGo Game's `rooms.FromLDtk` reads back as rooms.
- `-room-templates rooms.templates.yaml` also writes the rooms as NSGo Game room templates, which `procgen.ParseRoomTemplates` reads, so a game lays out new dungeons of them with `procgen.GenerateRooms`: one template per room with its ID, its tiles inline (`#` solid, `.` open), its role and theme as tags, which `GenerateRooms` matches to its graph's start, goal and key rooms, and a socket three tiles wide on its side where each of its doors opens. The templates keep their turn, and the room's painted tiles are its `rooms/<room>.tmj` under the same ID.
- `-preview` draws the world at `-preview-scale` pixels per tile: each room in its zone's colours, or with `-tileset` its tiles sampled down and tinted toward them, outlined with the doorways open, the critical path as a white line through the doors, each locked door as a bar and each key as a disc in the key's colour, the start as a green disc and the goal as a gold square. `-json` lists the rooms (cells, pixel rectangle, role, zone, depth and theme), the doors, the locks with the rooms on either side, the keys and the critical path, in world pixels with y down; the same flags and seed write the same bytes.

### Platformer reachability

`kiln jumpcheck` proves which exits and pickups of a 2D platformer level the player can reach before anyone playtests it, as the jump-arc and reachability gizmos of platformer level editors do. Instead of drawing arcs from formulas, it steps NSGo Game's `platformer.Controller` with the game's own config against the level's tiles, so coyote time, variable jump height, air jumps, dashes, wall slides and wall jumps behave as the game runs them.

```sh
kiln jumpcheck maps/level.tmx -controller player.platformer.yaml -overlay level-reach.png
kiln jumpcheck world.ldtk -level Level_3 -body 10x14 -json
kiln jumpcheck maps/level.tmx -hazard lava,spikes -exits 58,4 -report sarif -report-out jumpcheck.sarif
```

- It reads a Tiled map (`.tmx`, `.tmj`) or an LDtk project's level (`-level`, default the first), such as `kiln tilemap` writes. A tile is solid or one-way by the flags NSGo Game's loaders give it (a Tiled tile's `solid` or `oneWay` property, an LDtk IntGrid layer named `solid`, `wall`, `ground` or `collision`, or `oneway` or `platform`), and by names: `-solid`, `-oneway` and `-hazard` each take a list that replaces their default (`solid`; `oneway`, `one-way`, `one_way`, `platform`; `hazard`, `hazards`, `spike`, `spikes`, `kill`) and matches a tile or IntGrid layer, `layer=value` of an IntGrid layer, a tile's Tiled class or LDtk enum tag, a tile's boolean property that is true, or an object's name, type or layer, whose shape covers the tiles whose middles it holds. A hazard wins over solid, and solid over one-way. `kiln tilemap`'s map is solid where its `collision` objects are; add one-way platforms and hazards to it in Tiled as tiles with a property or class, or as objects typed `oneway` or `hazard`.
- The player starts at `-start x,y` (tiles from the top left) or the first object named or typed `player`, `spawn` or `start`, falling from rest to the ground. Exits are objects named or typed as `-exit-types` lists (`exit`, `goal`, `finish`, `stairs`) and the `-exits` tiles; pickups as `-target-types` lists (`pickup`, `coin`, `key`, `chest`, `gem`, `collectible`, `item`) and the `-targets` tiles, given as `x,y;x,y`.
- `-controller` is the game's controller config as `platformer.ParseConfig` reads it, by default `platformer.DefaultConfig`; `-rate` is the fixed steps a second the game steps it at (60), and `-body` the player's box in pixels, by default three quarters of a tile wide and seven eighths tall. The level's sides are walls; its top is open, and falling out of the bottom or touching a hazard kills.
- The search is breadth-first over places: tiles to stand on, and with wall jumps, walls to cling to. Landing and touching a wall give back every air jump and dash, so a place needs no more state than its tile. From each place it plays out walking a tile, standing and running jumps at each tile of a run-up, jumps off an edge and on every step of coyote time after it, walking off, dropping through a one-way platform and dashing, each jump held for a short hop, a third, two thirds or its whole rise, with the stick held forward, let go or pulled back after the top; a full jump branches into air jumps and dashes at its top and once on the way down, and from a wall into wall jumps, slides and letting go. A tile the player's box touches alive on any move is reachable, and a target is reached when the box touches its tile. Dashes go every way the controller's `dash_directions` allows, and dropping through uses its `drop_through` input, so a controller with `drop_through: none` never drops.
- Findings, each on its tile as `tiles[x,y]`: an exit or pickup no move reaches (`jump-unreachable`); a one-way trap, a group of places other than the start's that the player can enter but never leave and from which no exit is touched (`jump-trap`, an error when the level has exits and a warning otherwise); and a softlock, a group of places with no path to an exit that is not itself a trap, such as the room above a pit it can only drop into (`jump-softlock`). A start inside a wall or over a bottomless pit is `jump-start-invalid`.
- `-budget` caps the controller steps simulated (20 million, a few seconds); past it the search stops with `jump-budget-exhausted`, reports what it did not reach as warnings and leaves traps and softlocks out, since an unexplored place would look like one.
- `-overlay` draws the level at `-zoom` pixels a tile: reachable tiles green, solid grey, one-way platforms a bar along their top, hazards red spikes, traps orange and softlocks purple, the jump arc that first reached each place yellow, the start a blue square and each target a ring, green when reached and red with a cross when not. `-json` adds the places, moves and steps counted, each target, and each trap and softlock with its tiles.
- Results are the same on every run of one architecture. Moves start each place from rest in the middle of its tile or at the middle of its wall, and a frame-perfect search makes jump buffering change nothing, so a target counts as reachable when some frame-perfect play reaches it; airborne branching skips states within 2 pixels and 8 pixels a second of one it branched from.

### Enemy wave schedules

`kiln spawnwaves` writes a starter enemy wave schedule for a tower defence, survivors-like or arena level as an NSGo Game spawn file (`*.spawn.yaml`, read by `spawn.Parse` and stepped by `spawn.Director`), as the wave editors of tower defence kits do, and runs it headlessly to report what it spawns.

```sh
kiln spawnwaves maps/td.tmx -enemies grunt=3,runner=2,brute=1 -preview td-waves.png
kiln spawnwaves world.ldtk -level Arena -preset arena -waves 12 -json
kiln spawnwaves maps/field.tmj -preset survivors -max-live 300 -sim-seconds 600 -o field.spawn.yaml
```

- It reads a Tiled map (`.tmx`, `.tmj`) or an LDtk project's level (`-level`), such as `kiln tilemap` and `kiln world` write; the map must be orthogonal. Tiles block enemies as `kiln jumpcheck -solid` sorts them. When a tile matches `-walkable` (by default a layer or class named `path`, `road`, `lane` or `walkable`), only those tiles are walkable, as on a tower defence map whose road is its own layer; otherwise every tile that is not solid is.
- Entrances are the objects named or typed as `-entrance-types` lists (`spawn`, `spawner`, `enemy_spawn`, `entrance`, `door`, `gate`), such as `kiln world`'s and `kiln tilemap`'s doors, named after the object or its type and number (`door-2`); with none, each run of walkable tiles along the border is one, at its middle tile, named `edge-n-1`, `edge-e-1`, `edge-s-1` and `edge-w-1` onward. An object on a blocked tile moves to the first walkable tile within 3. The goal is `-goal x,y` (tiles from the top left) or the first object named or typed as `-goal-types` lists (`goal`, `base`, `core`). Each entrance is a named point at its tile's middle in pixels, Y down, as NSGo Game's `Tilemap.TileToWorld` places it.
- `-preset td` lays each entrance's shortest walkable path to the goal with NSGo Game's grid A* and keeps its corners with `pathfind.SmoothGridPath`, holding a body nearly a tile wide to the corridors, so `kind: path` walks them; its waves are `allDead`, each after an 8-second build break, with `gold:N` rewards. `-preset arena` sends each `allDead` wave out of every door at once after 3 seconds, with `score:N` rewards. `-preset survivors` streams a horde from the start beyond the view's edge (`rectEdge`), its live cap and enemy mix rising keyframe by keyframe and the heaviest enemy budgeted, with a timed elite wave every 45 seconds at the entrances, or around the player when the map has none.
- Each wave holds `-count` enemies the first time and `-ramp` more each wave after, shared among the entrances, with the remainder taking turns, and spawns them a little faster each wave. `-enemies` lists the kinds weakest first with optional weights; the first wave fields only the first, later waves unlock the rest in order and pick by weight with `-seed`, and survivors' elite waves bring the strongest unlocked. td and arena end with one endless curve from a pause after a run's waves clear, its spawns taking turns at the entrances (`names` with `pick: cycle`), while each wave gives every entrance a group of its own, with its own pick of enemy. The same map, flags and seed write the same bytes.
- The run steps `spawn.Director` 20 times a second for `-sim-seconds` (300) around the map as the view, aiming rings at the goal or the map's middle: an enemy on a path dies on reaching its end at `-speed` tiles a second (2), and any other after `-lifetime` seconds (8). The report gives each wave's spawns, start, clear and peak, each curve's spawns, the spawns of every second, the peak live count against `maxLive`, and how many came out of each entrance; a second run with no cap measures `spawn-over-maxlive`, and an entrance nothing came out of is `spawn-unused-entrance`. An unreachable goal (`spawn-unreachable-goal`), a goal off the road or no entrance writes no schedule.
- `-preview` draws the map at `-zoom` pixels a tile: walkable tiles green, blocked grey, the tiles each path walks darker with its waypoints joined in yellow, each entrance a coloured square, the goal a blue ring, and the run's spawns a red ring around each entrance and red dots elsewhere. NSGo Game's director places a `path` spawn at the path's first point and hands the game its waypoints in `Spawn.Path` to walk.

### Gameplay cues

`kiln cues` gathers Kiln-made presentation into one NSGo Game cue file (`*.cues.yaml`, read by `cues.Parse` and played by `cuefx.Runner`), as Unreal's GameplayCue notifies and Unity's Feel feedbacks do, so gameplay events such as a hit, a pickup or a death fire their particles, sound, camera shake, sprite flash and animation state with no code.

```sh
kiln cues -style action -o game/fx/action.cues.yaml -root game -preview cues.png
kiln cues game.cuekit.yaml -json
kiln cues game.cuekit.yaml -max-shake 8 -report sarif -report-out cues.sarif
```

A `*.cuekit.yaml` manifest (`kiln spec cuekit`) maps each cue tag to its sources, relative to the manifest; `preset: action` starts from the action pack and its own cues replace the pack's cues of the same tag:

<!-- kiln: game.cuekit.yaml -->
```yaml
version: 1
preset: action
events: [cue.hit, cue.block, cue.status.burning]
cues:
  - tag: cue.hit
    particles: {preset: sparks, scale: 0.5, attach: chest}
    sound: {preset: hit, seed: 4}
    shake: {preset: light}
    flash: {preset: hit-flash, rate: 4, coverage: 0.2}
    animation: hurt
  - tag: cue.status.burning
    whileActive: true
    particles: {file: fx/burning.json}
    sound: {file: sfx/burning.ogg, loop: true}
```

- `-style action` (or `preset: action`) writes `cue.hit`, `cue.crit`, `cue.heal`, `cue.pickup`, `cue.death` and `cue.levelup`, each a one-shot with an emitter, a sound and, where they fit, a shake, a flash and an animation state (`hurt`, `death`, `celebrate`).
- Particles are a `kiln emitter` style with its `seed` and `scale`, or a file: a `kiln emitter` `.json` is converted, and an NSGo Game `.particles.yaml` or an `.effect.yaml` with inline emitters is copied. The conversion views Kiln's 3D emitter from the front as NSGo Game's 2D emitter: `unitsPerMetre` (32) world units a metre with Y down, drag as damping at the mean speed, the mean size in frames of `spriteSize` (8) world units, and notes in `-json` on what 2D leaves out (turbulence, streaks, additive blending). A one-shot fires its initial burst and emits its rate for `emit` (300ms), the particles' `duration` in the cue file. `attach` and `offset` place it on the target.
- Sounds are a `kiln sfx` preset with its `seed`, or a file: a `kiln sfx` params `.json` is rendered, `lufs` normalizes either, and the params file is written beside each WAV so `kiln sfx` renders it again; an audio clip is copied. `loop` keeps a while-active cue's sound playing.
- Shakes are `light`, `medium` or `heavy` (2, 4 and 8 world units over 120, 220 and 400 ms), or an `amplitude` and `duration`. Flashes take the colour of a `kiln texspritetint` preset (`hit-flash`, `poison`, `frozen`, `burn`, `gold`, `ghost`, `shadow`), so a baked tint and the runtime flash agree, or a `color` and `duration`.
- Generated files go to `particles/<tag>.particles.yaml` and `sounds/<tag>.wav` beside `-o`, and a source file already under `-root` (default `-o`'s directory, the game's asset root) is named where it lies. Every path in the cue file is relative to `-root`, as the `fs.FS` given to `cuefx.Config` resolves it. After writing, Kiln reads the file back with `cues.Parse` and fires every cue on a `cuefx.Runner` over `-root`, so each particle file loads and each sound exists. The same manifest writes the same bytes.
- Every flash is fired on a `cuefx.Runner` `rate` times a second (1) for 3 seconds at 60 Hz, its `FlashState` drawn over `coverage` of the screen (all of it) on `background` (`#000000`), and the frames go through `kiln flashcheck`'s general and red flash tests; one that breaks the threshold is `cue-flash-hazard` and no file is written. Every shake is stepped on the runner's own `ShakeOffset` at 240 Hz; a peak over `-max-shake` (12 world units) or a duration over `-max-shake-time` (500ms) is `cue-shake-strong`. A source that is missing or unreadable is `cue-missing-source`, and a tag in `events` with no cue, or a cue with no part, is `cue-unmapped-tag`.
- `-preview` draws a contact sheet with a row per cue: its parts, its particles at the frame they light most as the runner spawns them, its target sprite at the flash's start and halfway, and its shake's X and Y offsets against the comfort limit.

### Parallax backgrounds

`kiln parallax` turns a 3D scene into the layers of a side-scroller's parallax background: it renders the scene from the side in camera-distance bands, each a transparent PNG that wraps horizontally, tinted toward `-haze-color` more the farther it is, with the scroll factor that keeps it moving with its content. `-image` and `-depth` cut a painted backdrop into the same kind of set by a depth or layer mask image instead.

```sh
kiln parallax valley.scene.yaml -layers 3 -size 1024x512 -o godot/parallax
kiln parallax -image backdrop.png -depth backdrop-depth.png -near 10 -far 200 -o godot/parallax
```

- A layer's scroll factor is the gameplay plane's distance (`-plane`, by default the nearest geometry or depth pixel) over the layer's mean distance, the alpha-weighted harmonic mean of its pixels' depths: a pinhole camera panning past a surface at depth d moves it on screen in proportion to 1/d, so the mean of 1/d, not of d, keeps the layer with its content. `-spacing inverse` puts the band edges at even steps of 1/d, so neighbouring layers differ by even steps of scroll factor.
- `-split object`, the default for a `.scene.yaml`, draws each object whole in the band of its bounds' centre, so trees and rocks are never cut; `-split depth`, the default for a model file, cuts geometry at the band edges with the camera's clip planes, for terrain and other meshes that span bands. Shadows an object casts on another band's objects are lost either way.
- `-tile blend` renders each layer wider than `-size` and crossfades the extra columns over the first ones, so the right edge runs into the left: any scene wraps, at the price of a soft overlap strip where both ends show. Rendering a scene built to repeat would wrap without that strip, but only a scene authored periodic, and in perspective only at one depth.
- With `-image`, each layer also bleeds its colours `-bleed` pixels under the nearer layers, and the farthest fills every hole, so scrolling never uncovers empty pixels.
- The output directory holds `layer-N.png` (0 nearest), `parallax.json` with each layer's band, mean depth, scroll factor, haze and coverage, `parallax.tscn`, a Godot 4.3 scene of `Parallax2D` nodes with `scroll_scale` and `repeat_size`, `parallax-unity.json` and `KilnParallax.cs` for Unity, `parallax-unreal.md` for Paper2D, `parallax.scene.yaml` and a `layer-N.nsgo.json` atlas per layer for NSGo Game, and `preview.png`, the layers composited at their scroll factors as the camera pans one layer width.
- `parallax.scene.yaml` is an NSGo Game 2D scene one layer in size, with a world layer per band, farthest drawn first, each scrolling at its factor as `parallaxX` and `parallaxY` and, with `-tile blend`, repeating every layer width with `repeatX`. Its camera rests at the origin, where every layer shows its PNG as it is, centred; moving the camera by d moves a layer by its factor times d, so `kiln render` of the scene with another `camera.x` shows the scroll.

### Sprite lighting maps

`kiln texspritelight` gives a hand-drawn sprite the maps 2D lights need, as Laigter and SpriteIlluminator do: it raises each pixel by its distance to the alpha edge, so the sprite reads as a bevelled relief, and derives a normal map, specular, roughness, ambient occlusion and, on request, a parallax height map from that height field.

```sh
kiln texspritelight -in hero.png -atlas hero.json -out-dir lit -bevel 6 -profile round -relief 3
kiln texspritelight -in crate.png -height-mask crate-planks.png -engine unreal -maps normal,ao,height -out-dir lit
```

- `-profile` shapes the bevel: `round` is a quarter circle, steep at the edge, `linear` a chamfer, `flat-top` a soft S-curve, and `pillow` swells over the whole sprite like a cushion. Past the bevel the sprite is a flat plateau; `-depth` sets how high it rises as a fraction of `-bevel`.
- `-relief` adds the drawing's own detail: luminance finer than `-relief-radius`, so flat colour stays flat and only strokes and texture emboss. `-height-mask` adds a painted height on top (negative `-mask-strength` carves), for seams and panels the colours do not show.
- With `-atlas` (kiln sprite's or kiln texatlas's JSON, or TexturePacker's, without rotated frames), every frame is processed alone and its border counts as the sprite's edge, so no frame's height, blur or occlusion reaches its neighbours. Rotated frames are refused.
- Occlusion is measured above each pixel's tangent plane, so a convex bevel stays unoccluded and only creases darken; specular follows brightness and dims in creases, where roughness rises. The maps are deterministic.
- Normals are OpenGL (green up), which Unity and Godot read; `-engine unreal` or `-directx` writes DirectX (green down) for Unreal, and `-engine nsgo` green down for NSGo Game, whose `lights2d` takes y down the screen.

`-preview` shows the sprite lit as NSGo Game shades it at run time, as SpriteIlluminator, Laigter and SpriteLamp show theirs: each frame is `lights2d.ShadeNormalMap`'s output, the CPU path `NormalSprite` draws whenever shadows are cast or shaders are missing, and the lighting model its GPU shader computes otherwise.

```sh
kiln texspritelight -in hero.png -engine nsgo -out-dir lit -preview lit/hero_preview.png -preview-gif lit/hero_orbit.gif
kiln texspritelight -in hero.png -engine nsgo -out-dir lit -preview lit/shadow.png -light-z 24 -ambient '#202030' -occluder -14,8,6,20
```

- The sheet holds the point light at `-preview-frames` positions around the sprite (8 by default, counter-clockwise from the right, labelled in degrees), then `ambient` alone and `dir`, a directional light from the top left. `-preview-gif` animates the orbit at four times as many positions.
- `-light-color`, `-light-z` (the light's `Height`, 32 by default as for `NewNormalSprite`), `-light-radius` (2.5 times the sprite's longer side by default) and `-ambient` set up the lights; each `-occluder x,y,w,h`, in the sprite's pixels and free to reach past it, is a `lights2d.RectOccluder` every light casts shadows from.
- With `-atlas` the preview lights the first frame. It shades the green-down normals `lights2d` decodes whatever `-engine` writes, and reports `spritelight-green-up` when the map on disk is green up.
- The preview adds `lights2d`'s Blinn-Phong highlight from the specular map as written, its RGB scaled by its gloss alpha, at `lights2d.DefaultShininess`, as a `NormalSprite` with that `SpecularMap` shades it; the roughness, AO and height maps are for other engines, and the preview leaves them out.
- A sprite whose normals barely lean, such as one with a shallow `-depth`, reports `spritelight-flat-normals`, since lights will shade it almost evenly.

Plugging the maps into an engine:

- **Unity 2D (URP):** in the Sprite Editor's Secondary Textures add `_NormalMap` (import `<name>_normal.png` as Normal map) and `_MaskTex` (`<name>_ao.png`, whose red channel gates the lights of the blend style masked by R); the Sprite-Lit-Default material reads both, and each Light 2D needs Normal Maps enabled.
- **Godot 4:** give the Sprite2D a CanvasTexture with the sprite as Diffuse, `<name>_normal.png` as Normal and `<name>_specular.png` as Specular (RGB intensity, alpha shininess); Light2D nodes then light it.
- **Unreal Paper2D:** add the normal map to the sprite's Additional Source Textures and sample it in a lit sprite material with a Sprite Texture Sampler's additional slot into Normal, imported with Normalmap compression; write it with `-engine unreal`, or tick Flip Green Channel on the texture.

### Stroke animation

`kiln strokes` is Blender's Grease Pencil for hand-drawn effects such as slash trails, impact frames and speed lines. A `*.strokes.yaml` file holds layers of keyframes, each a drawing of pressure-sensitive strokes held until the layer's next keyframe; `kiln spec strokes` prints the format, and a preset is a complete file to start from.

```sh
kiln strokes -preset slash -seed 4 -emit slash.strokes.yaml -o slash.png -onion slash-onion.png
kiln strokes slash.strokes.yaml -scale 0.5 -o slash.png -svg-dir svg -lottie slash.json -nsgo slash.scene.yaml
```

- A point is `[x, y, pressure, strength]` in pixels from the top left: pressure scales the stroke's `thickness` and strength is its alpha. Lines are round-jointed with `round` or `flat` caps, and `material: fill` or `both` fills the polygon the points close.
- A layer with `interpolate: true` tweens each stroke toward the same stroke of the next keyframe when their point counts match; the others hold.
- Modifiers run in order on every frame, as Grease Pencil's do: `build` draws strokes on, erases them or fades them over `length` frames after each keyframe (or after `startFrame`, so tweens do not restart it); `noise` wobbles them and changes every `step` frames, like drawings on twos; `time` loops, reverses or ping-pongs the keyframes a layer shows.
- Bones bend cut-out and line-art characters as Grease Pencil's armature does. The file's `armature` lists `bones` in rest pose, each from `head` to `tail` and following its `parent`, and `poses` on the file's frames turn them clockwise by `rotation` degrees about the head, move the head by `location` in the parent's axes and stretch them by `scale`, each bone easing between the keys that name it. A layer's `armature` modifier, listed first, moves every point by the bones weighted on it: the point's own `weights`, else all on its stroke's `bone`, else automatically by distance, 1 / (1 + d²)² for a point d pixels from each bone at rest, so bones blend only near their joints. A `time` modifier changes the drawings a layer shows but not the pose, and without an `end` the file runs to its last drawing or pose.

<!-- kiln: arm.strokes.yaml -->
```yaml
version: 1
width: 128
height: 64
armature:
  bones:
    - {name: upper, head: [16, 56], tail: [64, 56]}
    - {name: fore, parent: upper, head: [64, 56], tail: [104, 56]}
  poses:
    - {frame: 1, easing: ease-in-out, bones: {fore: {}}}
    - {frame: 12, bones: {fore: {rotation: -90}}}
layers:
  - name: arm
    modifiers: [{type: armature}]
    frames:
      - frame: 1
        strokes:
          - {thickness: 6, points: [[16, 56], [40, 56], [56, 56], [64, 56], [72, 56], [88, 56], [104, 56]]}
          - {thickness: 3, bone: fore, points: [[100, 50], [108, 56], [100, 62]]}
```

- Frames render in pure Go, the same on every machine of an architecture, into `kiln smokesim`'s flipbook layout and atlas. SVG frames approximate per-point strength by each stroke's mean.
- `-lottie` writes the animation as vectors for lottie-web, lottie-android, lottie-ios and the engines' Lottie players: each keyframe is a shape layer, tweens are eased path, width and colour keys, strokes bent by moving bones are keyed at every frame, and `build` becomes trim paths that draw strokes on or erase them, and opacity for `fade`. A Lottie stroke has one width, so each stroke is as wide as its thickness at its mean pressure and as opaque as its mean strength. Lottie cannot express noise that changes or `time`, so a layer with them is written frame by frame as still shapes, which the result's `lottieNotes` name, as it does the subtract and divide blends written as difference and color dodge.
- `-nsgo` writes the last frame as an NSGo Game 2D scene of vectors at the file's size, a scene layer per layer: each fill is a `polygon2d` and each line a `line2d` drawn after it, whose `widthCurve` puts each point's pressure at its fraction of the line's length so it tapers as the raster does, and whose `gradient` carries strength and vertex colours. Lines have round joints and round or flat caps, cyclic strokes are closed, and a stroke of one point is a round `polygon2d` dot. NSGo Game 2D layers have no blend modes and apply a layer's opacity to each object rather than the layer as a whole, so blends are written as regular and opacity as the layer's, which the result's `nsgoNotes` name; translucent strokes darken where their triangles or other strokes overlap, and a self-crossing fill is triangulated as drawn rather than by the nonzero rule. The scene is a still: the flipbook and `-lottie` carry the animation.

### Bullet patterns

`kiln bullets` authors, previews and checks the bullet patterns of shoot 'em ups and survivor-likes, as BulletML, the Danmakufu script previewer and the BulletPro editor do, in NSGo Game's own pattern format (`pkg/bullets`), so the file it writes is the file a game loads with `bullets.Parse`.

```sh
kiln bullets -style spiral -arms 4 -spin 9 -o boss.bullets.yaml -preview spiral.gif -strip spiral.png -sprites sprites
kiln bullets boss.bullets.yaml -hitbox 2.5 -player-speed 120 -budget 400 -heatmap tight.png
kiln bullets boss.bullets.yaml -pattern spiral -near 40 -report sarif -report-out bullets.sarif
```

- `-style` writes `ring` (a ring each shot, turned by `-spin`), `spiral` (`-arms` arms turning by `-spin` a shot), `aimed` (a fan of `-count` bullets across `-spread` degrees at the player, `-burst` shots 80ms apart a volley), `flower` (`-count` bullets a bloom flying at the speeds of a rose curve of `-arms` petals), `wave` (`-arms` streams sweeping `-spread` degrees there and back every `-period`) and `spray` (an aimed fan with seeded random angle and speed). `-speed`, `-rate` (shots a second), `-angle`, `-radius`, `-frame` and `-duration` apply to all; each preset refuses the flags it does not read. The file goes to `-o`, by default `<name>.bullets.yaml`.
- A flower is one ring whose `speedCurve` follows the rose curve over a petal, its `-count` rounded up to whole petals, and a wave one ring whose `sweep` turns it there and back every `sweepPeriod`.
- Every pattern runs for `-duration` (4s) in NSGo Game's own runtime: one `bullets.Emitter` a pattern at `-emitter`, aimed at `-player`, firing into one `bullets.Field` bounded by `-area` (384x448 points, y down), stepped `-fps` (60) times a second, field first. The i-th pattern's emitter is seeded with `-seed` plus i, so the same file, flags and seed give the same bullets.
- Each step counts the bullets on screen and measures their clearance on a grid of `-cell` (2) points: the largest disc inside the area that touches no bullet's hit circle, within about 0.71 cells. Where a `-hitbox` (3) fits nowhere, in the area or within `-near` points of the player, is `bullets-undodgeable`; where it fits only farther from every spot safe a step before than the player moves at `-player-speed` (150 points a second; 0 skips this) is `bullets-out-of-reach`, which names the speed it would need. More than `-budget` bullets on screen is `bullets-over-budget`. Each finding is an error on the line of the pattern with the most bullets there, with its frames; `-report junit` or `sarif` writes them for CI.
- `-preview` writes a GIF at 25 frames a second with fading trails, `-strip` a PNG of the frames at `-strip-times` (four evenly spaced by default) and `-heatmap` the clearance at the tightest step of the first undodgeable window, or of the run: red where the hitbox does not fit, amber to teal as the room grows, the largest gap ringed. `-scale` sets their pixels a point.
- `-sprites` writes each frame the patterns use, `orb`, `needle` (pointing along +X, for `faceHeading`) or `star`, sized four hit radii, as straight-alpha PNGs fading to clear at the border, bright enough to draw additively, with a TexturePacker atlas `bullets.png` and `bullets.json` that `sprite.LoadAtlas` reads. Previews draw with these sprites in Kiln, since NSGo Game's `Field.Draw` needs a canvas.
- `-json` reports the patterns with their lines and seeds, the peak count, the tightest gap, the windows and a timeline of each tenth of a second.

### Farming crop art

`kiln cropset` draws a farming game's crop art as Stardew Valley-style crop sheets do, with the crops as NSGo Game's `farming.CropKind`: each crop's growth stages, a withered frame and the soil tiles it grows on.

```sh
kiln cropset -scale 4 -o farm
kiln cropset -crops tomato,corn,pumpkin -growing 4 -days 2 -style flat -size 64 -package farmart -o farm
```

- `-crops` (all) picks built-in crops in order: `wheat`, `carrot`, `tomato`, `corn`, `pumpkin` and `strawberry`. Each is drawn in a 3/4 view at `seed`, `sprout`, `growing1` to `growing<N>` (`-growing`, 2; 1 to 6) and `ripe`, growing taller with more leaves each stage; the last growing stage of tomato, corn, pumpkin and strawberry flowers, and ripe shows the produce: wheat ears, a carrot's orange shoulder, tomatoes, a corn cob, a pumpkin, strawberries. `withered` droops the ripe plant and browns it.
- Soil tiles are `soil_tilled` (dry furrows), `soil_watered` (darker, wet furrows) and `soil_untilled`, opaque and seamless.
- `-style pixel` draws hard-edged pixel art at `-size` (32) pixels with banded shading and a dark outline, enlarged `-scale` (1) times without smoothing; `flat` draws antialiased shapes at the full size. The leaves' jitter and the soil's speckles come from `-seed`; it draws in pure Go, the same bytes for the same flags and seed on one architecture.
- `-o` (`cropset`) gets `cropset.png`, one crop a row by default (`-cols`), and `cropset.json`, a TexturePacker atlas `sprite.LoadAtlas` reads with frames `<crop>_<stage>` and `soil_<state>`, crop frames pivoted where the plant meets the ground.
- `cropset.crops.yaml` is NSGo Game's crops document, which `farming.LoadCropsFS` reads and `game check` validates: each crop's `id`, `stages`, `daysPerStage`, its `frames` by `farming.Crop.Stage` and its `witheredFrame`. `crops.json` adds what that document has no field for, the atlas, its image, the soil frames and each crop's `produce` colour, beside each crop written with `CropKind`'s own field names `ID`, `Stages` and `DaysPerStage`, its `frames` and its `withered` frame. `Stages` is the frame count from seed to ripe, ripe being the last stage `Crop.WateredDay` reaches; `DaysPerStage` is each crop's own (wheat, carrot and strawberry 1, tomato and corn 2, pumpkin 3) or `-days`. `crops.go`, in package `-package` (`crops`), declares the same as `farming.CropKind` values with `Frames`, `Withered`, the soil frames and `Frame(farming.Crop)`.
- 3D crop models are not drawn: the sprites are 2D shapes, not renders of `kiln gen kit farm`'s meshes.

### Match-3 tile art

`kiln matchset` draws the tile art of a match-3 game in NSGo Game's own terms (`pkg/match3`), as Candy Crush-style art packs and Match-3 Kit generators do, checks that its colours stay apart for colour-blind players and play-tests a level with match3's own simulator.

```sh
kiln matchset -colors 6 -style flat -o art -preview board.png
kiln matchset -level level1.yaml -trials 200 -min-win 0.3 -max-win 0.8 -o art -preview level1.png
kiln matchset -colors 3 -palette ruby=d01c3a,jade=1fa35b,gold=f2c230 -threshold 50 -report sarif -report-out colors.sarif
```

- `-colors` (6; 3 to 8) takes red, orange, yellow, green, blue, purple, pink and white in order, each with its own silhouette: circle, square, star, triangle, diamond, hexagon, heart and crescent, so the set reads without colour. With `-level` the colours are the level's, a name of a built-in colour taking its hue and silhouette. `-palette` replaces the hues, one `rrggbb` or `name=rrggbb` a colour (the `#` optional); each keeps its silhouette.
- Every frame is named as match3 level layouts name the piece, so a game maps board cells to frames 1:1: `<color>`, `<color>:line_h` and `<color>:line_v` (striped), `<color>:area` (wrapped), `special:color` (the colourless colour bomb) and `item` (a bring-down item). Blockers are `<kind>:<hp>`: `jelly` (an underlay, drawn under the piece), `ice` and `chain` (drawn over it) and `crate` (in its place), each at hit points 1 to `-hp` (3), or the level's highest, with that many pips; higher hit points use the last stage.
- Each piece also has a `<piece>:pop` animation of `-pop-frames` (6) frames of `-pop-ms` (40) that squashes, swells, fades and throws sparkles and plays once, and a looping `<piece>:hint` pulse of `-hint-frames` (8) frames of `-hint-ms` (70) that brightens and haloes it; frames are `<animation>:<n>`.
- `-style flat` is antialiased and glossy; `pixel` is hard-edged pixel art on a grid a quarter of `-size` (64) with an outline and banded shading. It draws in pure Go, the same bytes for the same flags and seed on one architecture.
- The frames go to `-o` (`matchset`) as `matchset.png`, a grid `-cols` wide with a 2-pixel gutter, and `matchset.json`, a TexturePacker atlas whose Aseprite frame tags `sprite.LoadAtlas` turns into the animations.
- The colours are compared pairwise after `a11y.Simulate` under normal vision, protanopia, deuteranopia and tritanopia with `a11y.ColorDistance` (sRGB, 0 to 441). A pair closer than `-threshold` (40) is a `matchset-colors-confusable` warning naming the vision and the silhouettes that still tell them apart. The built-in colours stay at least 46 apart; the first six at least 55.
- `-level` plays the level `-trials` (100) times with `match3.Simulate` from `-seed`, the player picking swaps by `-policy`: `goal` (the move that advances the goals most), `best` (the highest-scoring move, as `Board.Hint` picks) or `random`. It reports the win rate, the moves left in won trials, the moves used and the mean goal progress; a win rate under `-min-win` (0.2) is `matchset-level-too-hard` and over `-max-win` (0.95) `matchset-level-too-easy`, errors at the level's `moves` line. match3's simulation reports progress over all goals only, not each goal's.
- `-preview` draws the level's board, or a sample 8x8 board with every special and blocker, filled from `-seed`, with the hint's two pieces mid-pulse. A special match3's default rules do not define, which a layout may still name, has no frame and is left out and listed.
- `-json` reports the colours with their silhouettes, every still frame with its `match3.Piece` or blocker kind and hit points, the animations, the closest pair under each vision and the play-test.

### Merge-game item art

`kiln mergeset` draws the item art of a merge-2 game, as Merge Mansion and Travel Town play it, in NSGo Game's own terms (`pkg/mergegame`, experimental in NSGo Game 0.7): per chain a ladder of tiers whose icons grow with each merge, a generator per chain that drops its low tiers, and the chains and generators YAML the game loads.

```sh
kiln mergeset -chains plant,coin,gem -tiers 5 -o art -preview board.png
kiln mergeset -chains herb=plant:6,coin:4,star -gen-levels 3 -charges 8 -recharge 90s -extras order,crate -name garden -o data
kiln mergeset -chains gem:8 -style pixel -size 32 -gen-levels 0 -o gems
```

- `-chains` (`plant,coin,gem`) lists `id[=theme][:tiers]` entries. The themes are `plant` (seed to garden), `coin` (copper to hoard), `gem` (shard to treasure), `potion` (drop to fountain) and `star` (spark to cosmos); another id draws in one with `=theme`. A chain has `-tiers` (5) tiers, 2 to 8, since mergegame needs at least two.
- Each tier's icon is larger than the one below, with an inner ring from tier 2, companions behind it from tier 3, glints from tier 4, a crown from tier 5 and a glow on the top tier, its colour ramping along the theme. A tier's sell value is the theme's base times 2^tier-1, so a merge always pays more than the two items it took.
- A chain's generator is a mergegame chain of its own, `<chain>_gen`, whose `-gen-levels` (2; 0 for none, else 2 to 4) levels merge up like any item, since mergegame generators are board items. Level k drops the chain's tiers 1 to k, below the top, each half as likely as the one under it, spends `-energy` (1) a tap and holds k times `-charges` (12), regaining one every `-recharge` (2m).
- Frames are named by mergegame tier ID, so a game binds an item to its art by its tier: `<chain>_<tier>` from 1 and `<chain>_gen_<level>`. NSGo Game's `Tier` has no icon field. `-extras` adds `order`, an order board's card with three slots, and `crate`, a crate for unopened cells.
- The files go to `-o` (`mergeset`) under `-name` (`mergeset`): `<name>.png`, a grid `-cols` wide with a 2-pixel gutter, `<name>.json`, a TexturePacker atlas `sprite.LoadAtlas` reads, `<name>.merge.yaml`, which `mergegame.Parse` reads, and `<name>.generators.yaml`, which `mergegame.ParseGenerators` reads and `Generators.Check` holds to the chains. Both are written with mergegame's own encoders.
- `-style` and `-size` work as in `kiln matchset`. It draws in pure Go, the same bytes for the same flags and seed on one architecture.
- `-preview` places each chain's level-1 generator in the middle row of a board and taps each up to 4 times in turn with mergegame's `Board.Tap`, which picks the drops from `-seed`; with the `crate` extra the corners are locked and drawn as crates.
- `-json` reports each chain with its tiers' IDs, names and values, each generator with its charges and outputs, and the files written.

### Colour-blind palette check

`kiln palettecheck` checks a game's gameplay colour sets for colour-blind players, as Xbox Accessibility Guidelines 102 and 103, Color Oracle and Coblis do, and suggests the nearest colours that pass. A `*.palette.yaml` file (`kiln spec palette`) names its sets: a `distinct` set lists colours every pair of which must stay apart, such as team colours, rarity tiers, gem colours or a map legend; a `contrast` set lists `fg` on `bg` pairs, such as text or icons on their fills.

```sh
kiln palettecheck game.palette.yaml -swatch palette.png -fix fixed.palette.yaml
kiln palettecheck -colors red=d62728,green=2ca02c,blue=1f77b4 -visions all -severity 0.6
kiln palettecheck -image legend.png -k 6 -report sarif -report-out palette.sarif
```

- Every set is checked under normal vision and NSGo Game's simulated protanopia, deuteranopia and tritanopia (`a11y.Simulate`, or `a11y.SimulateAt` below a `-severity` of 1, for anomalous trichromacy). `-visions all` adds achromatopsia, which `a11y` simulates as `kiln texcolorblind` does, with Rec. 709 luminance in linear RGB.
- A distinct set's pairs are compared in CIEDE2000 (Sharma, Wu and Dalal's implementation, held to their published test data), as `a11y.DeltaE2000` does, since sRGB distance is not what people see. A pair closer than the set's `minDeltaE`, or `-min-delta-e` (10), under any vision is `palette-confusable`. About 1 is the smallest difference noticed side by side; Okabe and Ito's colour-blind-safe palette keeps at least 11.1 under the three dichromacies, while Tableau 10's red and green fall to 4.8 under deuteranopia.
- A contrast pair's WCAG ratio, `fg`'s alpha composited over `bg`, must reach its `ratio`, by default 4.5:1, or 3:1 with `large` for large text and icons (WCAG 1.4.3 and 1.4.11), under every vision; below it is `palette-low-contrast`.
- Each finding suggests a colour. For a distinct set the colour in the most too-close pairs, the later one on a tie, moves to the nearest colour in CIEDE2000, searching lightness, chroma and hue, that clears every other colour under every vision; for a contrast pair `a11y.EnsureContrast` moves `fg` in lightness, keeping its hue and alpha, until the ratio holds under every vision. `-fix` writes the palette with them in place, names kept. Where none is found the finding says so: tell those colours apart by shape, icon or pattern as well, as Guideline 103 asks.
- `-colors` checks one distinct set given inline and `-image` the `-k` (8) most frequent colours of a PNG or JPEG, pixels at least half opaque grouped by the top 5 bits of each channel.
- `-swatch` draws each set's swatches under each vision, too-close or too-low ones outlined in red and the set as fixed beside it, changed swatches outlined in green. Findings are errors on the line of the colour to change, so the command exits 1; `-json` adds each distinct set's closest pair under each vision and each pair's ratios, and `-report junit` or `sarif` writes them for CI.

## Common mistakes

This scene has five of them:

<!-- kiln: mistakes.scene.yaml expect=z-is-draw-order,radians-expected,scaled-parent,csg-first-op-ignored,csg-disjoint-union -->
```yaml
version: 4
name: Mistakes
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 3
        rotX: -0.3
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 3
        rotX: -0.9
        light:
          kind: directional
      - id: ground
        scaleX: 3
        scaleZ: 3
        mesh: plane
      - id: crate
        "y": 0.25
        z: 1
        rotY: 45
        scaleX: 0.5
        scaleY: 0.5
        scaleZ: 0.5
        mesh: box
      - id: table
        x: -0.8
        "y": 0.2
        scaleX: 2
        scaleY: 0.4
        mesh: box
        children:
          - id: lamp
            "y": 0.75
            mesh: sphere
      - id: nut
        x: 0.9
        "y": 0.1
        csg: {op: union}
        children:
          - id: nut_hole
            csg: {shape: cylinder, radius: 0.02, height: 0.3, op: subtract}
          - id: nut_body
            csg: {shape: cylinder, radius: 0.05, height: 0.2, segments: 6}
      - id: pair
        x: 0.6
        "y": 0.1
        posZ: 0.8
        csg: {op: union}
        children:
          - id: pair_a
            x: -0.3
            csg: {shape: box, size: [0.2, 0.2, 0.2]}
          - id: pair_b
            x: 0.3
            csg: {shape: box, size: [0.2, 0.2, 0.2]}
```

<!-- kiln: output check mistakes.scene.yaml -->
```text
mistakes.scene.yaml:24:9: warning z-is-draw-order: z: 1 is the 2D draw order, not a position; it does not move a 3D object; fix: posZ: 1
mistakes.scene.yaml:25:9: warning radians-expected: rotY: 45 is more than a full turn; scene rotations are radians; fix: rotY: 0.7854 (45 degrees in radians)
mistakes.scene.yaml:33:9: warning scaled-parent: non-uniform scale (2, 0.4, 1) on an object with children shears their rotations, so their world transforms are inexact; fix: keep parents and joints unscaled: move the scale to a leaf child that holds the geometry
mistakes.scene.yaml:46:63: warning csg-first-op-ignored: op: subtract on the first part of combiner "nut" is ignored: the first part is the solid the others combine with; fix: put the solid to cut from first and give this part's op to a later part, or remove the op
mistakes.scene.yaml:53:9: warning csg-disjoint-union: union "pair" joins 2 parts that do not touch, which costs a boolean and merges separate parts into one mesh; fix: make each part its own object under an empty parent, and keep csg unions for parts that overlap
```

Warnings do not fail `check`; errors do. In this cutscene the crank turns a little short of two turns, and the pole sits at the crank axle, inside the circle the foot draws:

<!-- kiln: slips.cutscene.yaml scene=pedal.scene.yaml flags=-loop expect=loop-seam,ik-flip -->
```yaml
version: 2
kind: timeline
scene: pedal.scene.yaml
length: 2s
tracks:
  - id: pedalling
    kind: animation
    target: crank
    clips:
      - {start: 0s, duration: 2s, animation: slips.animation.yaml}
  - id: leg
    kind: ik
    upper: hip
    lower: knee
    end: ankle
    clips:
      - {start: 0s, duration: 2s, target: pedal_r_foot, pole: [0, 0.4, 0.1]}
```

<!-- kiln: slips.animation.yaml -->
```yaml
type: animation
version: 1
length: 2
tracks:
  - property: rotZ
    keys: [{time: 0, value: 0}, {time: 2, value: -12.2}]
```

<!-- kiln: output check pedal.scene.yaml -anim slips.cutscene.yaml -loop -->
```text
pedal.scene.yaml:21:11: info coarse-shadow: one shadow-map texel is 0.0049 m, more than a quarter of "spindle_l" (0.015 m across), so its shadow will be blocky or missing; fix: pass -shadow-res 1024 (0.0024 m per texel), or set light.shadow.maxDistance to shadow only what is near the camera, or shrink the scene's extent, usually the ground: the 512 px shadow map spans 2.5 m
slips.cutscene.yaml:10:35: warning loop-seam: "crank" does not end the loop where frame 1 starts: at t=2 s it is turned 21° from t=0 [frames 1,24]; fix: make each track of slips.animation.yaml that keys "crank" end where it starts (its value at t=2 s of the cutscene equal to its value at t=0), or loop the animation with a length that divides 2 s
slips.cutscene.yaml:11:5: warning loop-seam: "hip" does not end the loop where frame 1 starts: at t=2 s it is turned 5.95° from t=0 [frames 1,24]; fix: ik "leg" follows its goal and its upper joint; loop the tracks that move them so they return to their frame-1 pose at t=2 s
slips.cutscene.yaml:11:5: warning loop-seam: "knee" does not end the loop where frame 1 starts: at t=2 s it is turned 12.1° from t=0 [frames 1,24]; fix: ik "leg" follows its goal and its upper joint; loop the tracks that move them so they return to their frame-1 pose at t=2 s
slips.cutscene.yaml:17:57: warning ik-flip: ik "leg": the knee flips to the other side of the leg 4 times [frames 5,11,17,23]; fix: move the pole farther out on the side the knee should bend to, so it never crosses the line from the upper joint to the goal
```

A misspelt id is an error, and an animation with errors is not swept:

<!-- kiln: typo.cutscene.yaml scene=pedal.scene.yaml expect=anim-node-missing -->
```yaml
version: 2
kind: timeline
scene: pedal.scene.yaml
length: 2s
tracks:
  - id: pedalling
    kind: animation
    target: crnak
    clips:
      - {start: 0s, duration: 2s, animation: pedalling.animation.yaml}
```

<!-- kiln: output check pedal.scene.yaml -anim typo.cutscene.yaml -->
```text
pedal.scene.yaml:21:11: info coarse-shadow: one shadow-map texel is 0.0049 m, more than a quarter of "spindle_l" (0.015 m across), so its shadow will be blocky or missing; fix: pass -shadow-res 1024 (0.0024 m per texel), or set light.shadow.maxDistance to shadow only what is near the camera, or shrink the scene's extent, usually the ground: the 512 px shadow map spans 2.5 m
typo.cutscene.yaml:8:5: error anim-node-missing: no object "crnak" in the scene; fix: the nearest id is "crank"
```

The `[frames 5,11,17,23]` part lists the frames a finding holds for, merged into ranges such as `3-4,15-16`. The hip and the knee miss the seam only because the crank does; fixing the crank's animation fixes theirs. With `-json` the same findings are objects with `severity`, `code`, `stage`, `file`, `line`, `column`, `field` (the path in the file, such as `tracks[2].clips[0].pole`), `object`, `frames`, `message`, `fix` and, for `floating-part` and `pivot-off-axis`, `suggest: {object, posDelta}`, the move that fixes it.

In a sculpt file, every group is fused unless it says otherwise: parts closer than about two voxels of the sculpt's grid weld into one slab however small their `k`, so a stack of thin feathers or plates reads as one lumpy mass. Make them a group with `surface: separate`, and `shells: member` when each part should stay a surface of its own (see [Separate shells](#separate-shells)).

## Rendering limits

kiln renders with no window, on the machine's GPU or on NSGo's software GPU (or through NSGo Game's offline path tracer with `-renderer pathtrace`). A few things follow from the raster renderer it draws through:

- `-device cpu|gpu|auto` picks the device of `render`, `frames`, `views`, `inspect -render`, `sprite`, `turntable`, `material` and `batch`. `cpu` is NSGo's software GPU, whose pixels are exact within one architecture. `gpu` renders on the machine's GPU through NSGo's headless hardware renderer (Metal on macOS, Direct3D 11 on Windows, OpenGL through EGL on Linux), and fails when the machine has none; `auto` uses the GPU when there is one and the software GPU otherwise. `auto` is the default, except for `sprite` and `batch`, which produce shipped assets and default to `cpu`. GPU pixels are close to the software GPU's (a few pixels on triangle edges differ) but depend on the GPU and its driver. A run renders every frame, pass, sub-frame and batch job on one device, which the JSON output and `manifest.json` record as `device`, `deviceBackend`, `deviceAdapter` and, when a `gpu` or `auto` run renders on the CPU, `deviceFallback`. These render on the CPU whatever `-device` says, giving that reason: `-shading face-orientation`, `uv`, `matcap`, `ao` and `weights`, `-fast` and 2D scenes. `-device gpu` says so on stderr; `auto` only records it. On the GPU, `frames` and `sprite` render on one copy of the scene unless `-workers` asks for more. `kiln preview` takes `-device` too.

- The directional shadow map is 512 px unless you pass `-shadow-res`, and spans the bounds of everything drawn, so a large ground makes every shadow coarse (`coarse-shadow`, whose fix names the resolution that would be fine). Keep the ground just large enough for the shot, or set the light's `shadow.maxDistance` so the map covers only what is within that distance of the camera.
- Up to 1 directional light, 1 point light and 4 spot lights with `shadows: true` cast shadows (`extra-shadow-light`).
- A material `blend` other than `lighter`, `multiply` or `screen` draws as alpha blending in 3D, which `unrendered-field` reports. Decals with their normal maps, `label3d` and `sprite3d`, material `vertexColors` on CSG parts, `environment.autoExposure`, 3D particles, procedural and physical skies, bloom (`environment.glow`), SSAO, SSR, depth of field (`camera.dof`), lens effects (`environment.lens`, drawn on the 8-bit output after supersampling, with film grain that moves with the frame number) and screen effects, light fade, spot projectors, and `shadow.bias` / `normalBias` / `opacity` / `maxDistance` / `softness` / `cascades` are all rendered. Auto exposure converges on each frame on its own, so frames of a sequence do not adapt from one another; `-format hdr` and `exr` write the scene's linear light before any exposure.
- glTF models containing content the renderer skips (skins whose joints fall outside `modelNode`, `KHR_lights_punctual` lights when `modelLights` is not true, or extensions NSGo Game ignores, such as `KHR_materials_specular`) are reported as `model-dropped-content`.
- For smoother edges render with `-msaa 4`, which costs about 15% more than one sample, or follow the scene's `environment.antialiasing` (`msaa2x` and `msaa4x` give 4 samples, as the software GPU has no 2x). `-fxaa auto|on|off` (default `auto`, following `environment.antialiasing: fxaa`) runs a fast CPU FXAA pass on the final output image and stacks with `-msaa` and `-ss`. `-ss 2` or `-ss 3` renders N times larger in each direction and averages each N×N block, which also smooths shading detail inside triangles, at N² the cost. Scenes with local fog volumes, smoke domains, SSR or depth of field render with one sample: `-msaa 4` is then an error, and `msaa4x` in the scene falls back to one sample.
- Local fog volumes sample the directional shadow map along each ray for light shafts; `-fog-shadow-samples` (0–8, default 4; 0 disables shadow sampling) controls quality.
- `-transparent` writes RGBA PNGs with the background (sky and clear color) at alpha 0 while keeping sky IBL lighting on surfaces; it is refused with `-gif`, `-mp4`, and scenes with fog volumes or smoke domains.
- `-format png16` renders into a linear `RGBA16Float` offscreen target and writes 16-bit tone-mapped PNGs to avoid 8-bit banding on smooth gradients; `-format hdr` writes unclamped scene-referred Radiance `.hdr` (including 360° panoramas and path-traced renders) and `-format exr` writes unclamped half-float RGBA OpenEXR `.exr` (preserving alpha under `-transparent`).
- `-region X,Y,W,H` crops rendering to a sub-rectangle of `-size` with identical full-frame projection, LOD and shadows (like Blender's Render Region).
- `-passes beauty,unlit,depth,normal,id|all` renders multiple AOV passes in one run on a shared session (`<out>.<pass>.png`), writing an `idMap` (`#rrggbb` to object id) whenever `id` is included; `-depth-range near,far` controls linear depth contrast.
- `-shading anime` renders PNG previews with cel shading for skinned parts, gouache for scenery and a luminous finish for emissive parts. Set `properties: {animeKind: gouache_foliage}` on an object or its parent to override the choice. Accepted values are `gouache_arch`, `gouache_ground`, `gouache_foliage`, `cel_subject` and `luminous`. Adjust brightness with `-exposure`. The CPU preview uses its own display transform and supports directional shadows and point lighting. Use `-ss 2` without `-fast` for smoother edges.
- `-shading lit|anime|clay|unlit|depth|normal|id` selects shading (`clay` applies a neutral matte grey override material while keeping lights and shadows); `-wireframe` (with optional `-wireframe-color #rrggbb`) overlays depth-tested 1 px triangle edges independent of `-ss`; `-renderer pathtrace` renders through NSGo Game's offline path tracer with `-spp`, `-bounces` and `-seed`. With `-device gpu`, the GPU traces primary rays, bounces and light visibility against the scene BVH. With up to 32 lights and half-float targets, the GPU combines the direct light and shadow calculations for metallic-roughness, clearcoat, anisotropic highlights, sheen, thin and wrapped subsurface scattering, and reflections on transmissive surfaces with custom IOR. For normal maps, the GPU evaluates direct and mirrored reflections and the contributions of internal reflections. The CPU samples lights and internal paths, reads textures and continues paths including refraction. Mixed area and punctual lights can require additional batches to preserve the random sample order. Half-float lighting can change pixels slightly. JSON reports completed GPU batches as `gpuReadbacks` and direct light samples completed on the GPU as `gpuLightSamples` when nonzero. UV and triplanar shadows for cutout and blended materials support vertex alpha, nearest and bilinear filtering, and repeat, mirror and clamp addressing. Triplanar shadows use object-space positions and normals, including on meshes without UVs. Blended shadows use the same random threshold as the CPU for each ray and triangle. Uncertain opacity comparisons fall back to the CPU for the affected shading point. `-device auto` path-traces on the CPU and says why in `deviceFallback`: NSGo Game's GPU path still shades every ray on one CPU core and waits for the GPU after each batch of rays, which makes it slower than `-device cpu` on every scene measured. The GPU path requires fragment storage buffers; without them `gpu` reports an error.
- For path-traced renders, frames and material previews, `-adaptive 0.03 -spp 96` uses 96 samples per pixel at most. Batch jobs accept `adaptive: 0.03`. Each linear RGB channel must meet the relative standard error target at two consecutive checks, starting at 16 samples and repeating every eight. The earliest stop is 24. The target ranges from 0 to 1. Zero keeps the default fixed sampling. The estimate can miss rare highlights, so compare against a fixed render for critical shots. Adaptive JSON results record `adaptiveError` and `samplesTraced`, with per-frame counts in the frames manifest. Counts include both eyes, motion subframes and both background passes for transparent PNGs. The second pass reuses the first pass’s sample counts to preserve alpha edges.
- `-denoise` filters a path-traced render, frame or material preview, guided by the position, normal and object of each pixel. With `-device cpu` it filters on the CPU, with the same pixels on every run; with `gpu`, or `auto` where there is a GPU with compute shaders, it filters on the GPU, about eight times faster, with pixels within a fraction of a percent of the CPU's. The JSON output and `manifest.json` record where it ran as `denoiseDevice`. It fits the light across each surface as a linear function of position and normal, so soft shadows, contact darkening and light falloff keep their shape. `kiln render` and `kiln frames` also take `-denoise-filter atrous`, the older and blurrier wavelet filter, and `-denoise-albedo` (on by default), which divides out the surface colour before filtering so textures stay sharp.
- By default the path tracer treats glass as opaque to shadow rays, so a glass ball casts a dark shadow. In `kiln render` and `kiln frames`, `-transmissive-shadows` lets shadow rays through transmissive surfaces, tinted by their colour and Fresnel reflection, so the shadow takes the glass's colour. `-caustics` also traces photons from point, spot and directional lights through glass and smooth mirrors onto diffuse surfaces, so a glass ball focuses a bright spot into its shadow; it turns on `-transmissive-shadows` unless that flag is set, uses NSGo Game's default budget of 100,000 photons, and gives the same pixels on every run with the same `-seed`. Area lights, emissive surfaces and the sky cast no caustics. JSON results and the frames manifest record `caustics` and `transmissiveShadows`.
- By default the path tracer lights a material's `subsurface` as the rasterizer does, wrapping light a little past the lit side. `-subsurface-walk` instead traces light as a random walk inside each closed, single-sided mesh whose material has a subsurface `amount` and `radius`, scattering over a mean free path of `radius` times the subsurface `color`, so light passes through ears, leaves and candles lit from behind. `-subsurface-anisotropy g` (between -1 and 1, default 0) sets how the light scatters at each step: positive onward, as in skin and wax, negative back. The walk gives the same pixels on every run with the same `-seed`, and JSON results and the frames manifest record `subsurfaceWalk` and `subsurfaceAnisotropy`.
- `-fast` switches `kiln render`, `kiln frames`, `kiln views` and the `-preview` output of `kiln sculpt`, `kiln cad`, `kiln bakemaps` and `kiln assemble` to Kiln's pure-Go multi-core tile preview rasterizer (skipping software GPU setup, shadow maps and probe baking). It supports `lit`, `clay`, `matcap` (`-matcap clay|pearl|chrome|normal`), `normal`, `silhouette`, `unlit` and `depth` shading, tangent-space normal maps (left out where they are read at another UV set than the base colour), skinned meshes, `-transparent`, perspective/orthographic cameras and a lightweight screen-space cavity accent so 200k–1M triangle models preview rapidly during iterative modeling loops while staying bit-identical within one `GOARCH`.
- `-view front|back|right|left|top|bottom|iso|isometric|dimetric` and `-frame-object <id>` auto-frame Blender-style viewpoints without editing the scene camera: the six axis views and true `isometric` and `dimetric` are orthographic, `iso` is a three-quarter perspective; `kiln views` writes a labelled multi-angle turnaround sheet, `kiln turntable` orbits 360° into frames/sheet/GIF/MP4 without a cutscene, `kiln inspect -pick` / `-measure` raycast screen pixels and measure closest surface distances, and `kiln texdiff` compares two PNGs with metrics and a visual diff.
- `-motion-blur N` (1–64) and `-shutter F` (`(0, 1]`, default 0.5) average N sub-frame poses per frame around the frame time; each sub-frame is a full render, so CPU time grows with N, but frames up to 0.5 megapixels (output size times `-ss` squared) render up to four sub-frames at once on copies of the scene, with the same pixels; `-panorama equirect` renders 6 90° cube faces of `ceil(W/pi)` px into a 2:1 equirectangular image (perspective cameras only).
- Unbaked `reflectionProbe` and `lightProbeGrid` objects are baked automatically at the authored pose when `-probes auto` (default) is active and cached under `<user cache dir>/kiln/probes` by content hash (`-probes off` skips baking). To ship probes as scene data instead, `kiln probes <scene.yaml> -reflection auto -o <dir> -write-scene` places a reflection probe per `kiln portal` room (`-rooms-from`) or per `-cell` column with geometry, writes their cubemaps and the SH9 grid as `lightProbeGrid` data to `<dir>`, and declares them in the scene, replacing the objects an earlier run added. Static lightmaps are baked offline with `kiln bake <scene.yaml>`, writing `<scene>.lightmaps.yaml` beside the scene, which `render`, `frames`, `inspect` and `check` load automatically; it bakes on the CPU, bit-exact per GOARCH, unless `-device gpu` or `auto` path-traces it with native ray queries on the hardware GPU, many times faster on large bakes. `kiln export <scene.yaml> -o <out.glb>` exports a built scene (and optional `-anim` cutscene sampled at `-fps`) to a binary glTF 2.0 file.
- A render where nothing was drawn is an error (`empty-render`), so a camera pointed at nothing is not mistaken for a dark scene. A lit or clay render of a scene with nothing to light it warns `no-lights`, as `check` does, unless `-studio` lights it, and one that drew something but came out black or a single colour warns `blank-render`.

## Determinism

- With `-device cpu`, the same scene, cutscene and animation files, time, `-fps`, `-size`, `-ss`, `-msaa`, `-fxaa`, `-fog-shadow-samples`, `-format`, `-transparent`, `-shading`, `-panorama`, `-motion-blur`/`-shutter`, `-motion-path`, `-probes` and `-renderer`/`-seed` give exactly the same pixels on every machine of one architecture (Go's GOARCH, such as `amd64` or `arm64`). `manifest.json` records `goarch`, the render settings and each frame's `pixelSha256`, a hash of the RGBA pixels (or big-endian RGBA64 pixels for `-format png16`) rather than of the PNG bytes, along with the inputs: the scene and the cutscene (`anim`) with their SHA-256 sums, every animation file the cutscene plays (`animFiles`, each a `file` and its `sha256`), and `fps`, `length` (seconds) and `loop`.
- Across architectures some pixels differ slightly, because arm64 fuses multiply-adds that amd64 rounds separately. Poses are numbers kiln and NSGo Game compute in software and agree within 1e-4 on every architecture; kiln's tests hold poses to that, and hold renders to small images compared with a tolerance (each channel within 3, at most 0.5% of pixels off).
- `kiln sprite` and `kiln frames` render cells and frames several at once on copies of the scene and commit them in order, so `-workers` never changes the output; scenes with smoke domains, whose frames depend on the frames before, render one after another. Every frame picks its LOD levels and visibility ranges from its own camera, without the hysteresis a game applies from frame to frame, so a frame is the same whether rendered alone, in a sequence or out of order.
- A GIF made from the same frames is the same bytes: one palette for the whole clip, chosen deterministically, with no dithering.
- A 2D scene's pixels come from NSGo Game's canvas rasterizer, which samples sprites nearest; they are exact within one architecture, and the hop example's golden is compared with the same tolerance.
- `kiln sprite -pixel-art` shrinks, thresholds alpha, picks the median-cut palette, dithers and outlines with integer arithmetic only, so the same rendered cells give the same sprite sheet everywhere; across architectures the cells themselves can differ in a few edge pixels, which the alpha threshold turns into whole pixels.

## Diagnostic codes

The stage says which step found the problem: `schema`, `parse`, `lint` and `build` load the scene, `scene` measures the built scene at the pose being checked, `anim` loads the cutscene and its animation files against the built scene, `sweep` poses every frame, `bake` bakes static lightmaps and probes, `mesh` runs `kiln mesh`'s modifiers and `kiln rig`'s fit, `export` writes a mesh file, `render` draws, `compare` compares a model with a reference file, and `fit` fits a sculpt to one.

| Code | Stage | Severity | Meaning |
| --- | --- | --- | --- |
| `schema` | schema | warning or error | The file does not match the scene schema. An error when the file also fails to parse, otherwise a warning. |
| `parse` | parse | error | The scene format rejects the file; the message says what it expected. |
| `radians-expected` | lint | warning | A rotation is over a full turn: probably degrees. The fix gives the radians. |
| `z-is-draw-order` | lint | warning | `z` is set on a 3D object; the position is `posZ`. |
| `rotation-is-2d` | lint | warning | `rotation` is set on a 3D object; use `rotX`, `rotY` and `rotZ`. |
| `csg-first-op-ignored` | lint | warning | A combiner's first child has an op other than union, which is ignored. |
| `csg-disjoint-union` | lint | warning | A union joins parts that do not touch. |
| `polygon-winding` | lint | info | A polygon is clockwise; it is reversed when built. |
| `scaled-parent` | lint | warning | A non-uniform scale on an object with children. |
| `unrendered-field` | lint | info | A valid field the renderer does not draw. |
| `extra-shadow-light` | lint | warning | More shadowed lights of a kind than the renderer supports (1 directional, 1 point, 4 spot). |
| `particles-idle` | lint | warning | A `particles3d` emitter without `autostart`: only game code starts one, so kiln never draws it. |
| `camera-unknown` | scene | error | `-camera` names no camera: neither a camera object nor a model's glTF camera node. The message lists the camera ids. |
| `boolean-surface-dropped` | mesh | warning | `kiln boolean` left out surfaces of the base that enclose no volume, such as flat cards, because they meet the cutter, or `kiln destruct` left such surfaces out of the kit. The fix is `kiln solidify` for a thickness, or `kiln remesh` for one closed mesh. |
| `destruct-parts-overlap` | mesh | warning | `kiln destruct` could not fracture a prop's overlapping parts as one solid and fractured them one by one, so the chunks' volume and mass count each overlap twice. The fix is `kiln remesh` for one closed mesh first. |
| `chip-none` | mesh | warning | `kiln chip` found nothing to chip, so the output has the input's shape; the message names a part that was skipped because it is no closed solid. The fix is `kiln meshclean` or `kiln remesh` for such a part, else a smaller `-size`, a higher `-amount` or `-protect none`. |
| `build-failed` | build | error | Building an object failed; it is left out and the rest is built. |
| `csg-failed` | build | error | A CSG boolean failed, on invalid input or over the complexity limit. |
| `missing-asset` | build or anim or inspect | error or warning | A material, model or animation file does not exist, or, as a warning, a cutscene's sound or music `source` or any file a project references in `kiln assetgraph` (an error with `-strict`). |
| `lfs-pointer` | inspect | error or warning | A file in `kiln assetgraph` is a Git LFS pointer whose content was not fetched: an error with `-lfs` when anything references it, otherwise a warning. Fix it with the `git lfs pull --include` the fix names. |
| `asset-ungrouped` | inspect | error or warning | `kiln assetgraph -groups` or `-groups-check`: no asset group holds a file, an error when a root loads it, a warning when no root reaches it. |
| `asset-in-two-groups` | inspect | error | `kiln assetgraph -groups-check`: the globs of two or more asset groups select the same file. |
| `group-too-large` | inspect | error | `kiln assetgraph -group-max`: an asset group holds more bytes than the limit. |
| `subpackage-too-large` | inspect | error | `kiln assetgraph -platform`: a mini game package is past the export preset's delivery caps or the platform's main, subpackage or total limit. |
| `subpackage-invalid` | inspect | error | `kiln assetgraph -platform`: NSGo Game or NSGo would refuse the export preset's delivery, such as a group it does not have or a subpackage name NSGo refuses. |
| `object-skipped` | build | info | An object left out of the build because of the error before it. |
| `model-dropped-content` | build | info or warning | A glTF model contains content the renderer ignores (such as a skin with joints outside `modelNode`, `KHR_lights_punctual` lights without `modelLights: true`, or an extension NSGo Game ignores, which `kiln mesh` and `kiln export` also drop). |
| `model-material-converted` | build | info | A glTF model's materials were converted to metallic-roughness from another material model, such as `KHR_materials_pbrSpecularGlossiness`, so they approximate the original look. |
| `link-override` | build | error | `kiln link`: an override names a variant, material slot or morph target the source does not have, or sets what its slots cannot take; the fix lists what the source has. |
| `link-cycle` | build | error | `kiln link`: links whose sources are one another's outputs, so none of them can be built first, or a link whose output is its own source. |
| `no-camera` | scene | error | The scene has no camera. |
| `no-lights` | scene | warning | The scene declares no light, no `environment` section and no baked lighting. |
| `outside-view` | scene | error | Nothing of an object is in the camera's view. |
| `behind-camera` | scene | warning | Part of an object is behind the camera. |
| `too-small` | scene | warning | An object covers under 16 pixels. |
| `camera-inside` | scene | warning | The camera is inside an object. |
| `floating-part` | scene | warning | Parts that touch neither the ground nor anything resting on it; comes with `suggest`. |
| `coarse-shadow` | scene | info | A shadow-map texel is larger than a quarter of the smallest shadow caster, named `"object"/node` when it is one part of a model. |
| `skin-weights-invalid` | scene | error | A skin's vertex weights are broken: negative, not finite, not summing to 1 (within 0.001), on a joint past the skin's joints, or a skinned glTF primitive whose `JOINTS_0` or `WEIGHTS_0` does not give every vertex an entry, which NSGo Game then draws rigid. Weights of a glTF skin are read from the file, before NSGo Game normalises them, and summed over every `JOINTS_n`/`WEIGHTS_n` set. A vertex with no weight at all is `skin-vertex-unweighted` instead. |
| `skin-vertex-unweighted` | scene | error | Vertices of a skin have no weight on any joint, so NSGo Game binds each wholly to the first joint it lists and they do not follow the bones around them. |
| `skin-influences-dropped` | scene | warning | A glTF skin gives vertices more than four influences across its `JOINTS_n`/`WEIGHTS_n` sets. NSGo Game keeps each vertex's four largest and renormalises them, so kiln and the game draw those vertices without the rest; the message gives the largest share of a vertex's weight dropped and names the joints that carry only dropped weight. |
| `skin-joint-unweighted` | scene | info | Joints of a skin carry no vertex weight in any set, listed by the id a cutscene names them by; end effectors and helper joints are fine. |
| `skin-weight-bleed` | scene | warning | At least 0.5% of a skin's vertices are weighted 0.1 or more to two joints three or more bones apart in its hierarchy, such as a forearm and the spine, so moving one drags the other's part of the mesh; with the pair most often at fault. |
| `skin-joint-outside` | scene | warning | Weighted joints of a skin sit outside the mesh they deform at bind pose, by more than 2% of its largest extent, so the mesh around them shears instead of bending. |
| `anim-parse` | anim | error | NSGo Game does not accept the cutscene, an animation file or an animation graph (also a clip, mask bone, parameter or condition its model lacks): an unknown key, a wrong type, a missing or out-of-range value; or the cutscene plays a video, or names an animation outside its directory. |
| `anim-scene-mismatch` | anim | warning | The cutscene's `scene` does not name the scene being rendered; the fix gives the path that does. |
| `anim-node-missing` | anim or sweep | error | No object has this id, or a node-path id names no built node of the model (a missing or shared name, an index out of range, a node outside `modelNode`); the fix names the nearest id and, for a model, its joints, and for a misspelt model object in a node path, the nearest node path. In the sweep stage the id came from `-track`. |
| `anim-bad-prop` | anim | error | An animation file keys a property the 3D timeline player does not animate (not one of the nine transform fields or `light.*`, `camera.*`, `material.*`, `morph.*`), or keys one with frames or unsupported colour keys. |
| `keys-invalid` | anim | error | An animation file's keys are invalid, such as times out of order. |
| `ik-chain-broken` | anim | error | `lower` is not a child of `upper`, `end` is not a child of `lower`, or a bone has no length. |
| `ik-target-in-chain` | anim | error | The IK target moves with the chain it is the target of. |
| `scaled-joint` | anim | error | An ik track's upper joint has a non-uniform scale. |
| `anim-rejected` | anim | error | NSGo Game's timeline player refuses a track, such as a 2D action or a `useCamera` target that is not a camera; the message is the player's. |
| `anim-unsupported` | anim | warning or error | A clip that needs what only game code supplies: a `state` clip or a `move3d` clip's `state` (warning; the clip changes nothing else), or a `simulation` track, which needs a physics world (error). |
| `pivot-off-axis` | anim | warning | An object an animation spins (one rotation keyed over at least a full turn) is off the centre of what it turns, so it wobbles; comes with `suggest`. A spin its parents cancel, such as a pedal kept level against its crank, does not wobble and is not reported. |
| `retarget-unmapped` | anim | warning | `kiln retarget`: a humanoid role maps to a target bone but not to a source bone, so that bone keeps its rest pose. |
| `retarget-dropped-channel` | anim | warning | `kiln retarget`: the source clips move bones that map to no humanoid role or to one the target lacks, so their motion is not carried over. |
| `ik-unreachable` | sweep | warning | Frames where the target is out of the chain's reach, with the largest overshoot. |
| `ik-near-limit` | sweep | warning | Frames where the chain is within 2% of its reach of fully stretched or fully folded. |
| `ik-flip` | sweep | warning | Frames where the knee changes side. |
| `ik-error` | sweep | warning | Frames where the end is more than 1 mm from its goal after every ik track is solved. |
| `loop-seam` | sweep | warning | With `-loop`, an object's pose at t = length differs from t = 0, or the camera the view is rendered through at t = length (the cutscene's or the scene's) is not where frame 1's is. Also from `kiln spring` given `-loop`, when the clip does not bring the bones the chains hang from back upright, as a fall does not: they are then baked once through and end where the swing leaves them. |
| `cycle-seam` | sweep | warning | A track of a looping animation does not end where it starts, so its value jumps each time the animation repeats inside its clip. |
| `extrapolate-held` | sweep | warning | A clip plays an animation past its `length` without looping, so a track's `extrapolate` stops there and the value holds. |
| `anim-intersect` | sweep | warning | With `-anim-contacts`, two objects whose meshes are apart at rest intersect in some frames, with the deepest point; an object and one under it are not compared. |
| `anim-below-ground` | sweep | warning | With `-anim-contacts`, an object on or above the ground at rest dips more than 1 mm under it, with the deepest point. |
| `anim-slide` | sweep | warning | With `-anim-contacts`, a vertex within 5 mm of the ground drifts more than 1 cm along it before it lifts, as a sliding foot. |
| `anim-pop` | sweep | warning | With `-anim-contacts`, an object moves (a quarter of its size or more) or turns (30° or more) between two frames over 4 times as far as in the frames around them. |
| `anim-penetration` | sweep | warning | With `-anim-penetration` on a rigged `.glb`, a forearm, hand or shin comes within `-margin` of a capsule fitted around the rest skin of the hips, spine, chest, neck, head or the other thigh in some frames of a clip, with the deepest frame and the smallest gap, negative inside. `kiln clip depenetrate` moves the limb out. |
| `skin-collapse` | sweep | warning | With `-anim-contacts`, the skin weighted between a joint and its parent shrinks under 40% of its rest cross-section, the candy-wrapper pinch of a joint turned far about its length (about 120° for a sculpted elbow). |
| `cloth-intersect` | sweep | warning | With `-anim-contacts`, two visible `cloth3d` sheets cross at an output frame or a simulation tick, including the initial pose. In `animContacts.clothPairIntersections`, each `peakCrossings` pair indexes the draw triangles of `object` and `other`, respectively. Touching and coplanar sheets do not count. Adjust initial placement, pins or motion. For an initial overlap, use `kiln clothseparate input.scene.yaml -object banner -o clear.scene.yaml` to translate the selected rest grid and its pins away from every other sheet. Automatic placement chooses the shortest tested translation along face, edge and edge-cross-product axes. Use `-along y` to force upward motion. Clearance defaults to the sum of particle radii per pair, or supply `-gap` in metres. The new file must be a sibling of the input. Check the animation again after moving the pins. For mutual contact, assign the same nonempty `contactGroup` to both sheets. |
| `cloth-self-intersect` | sweep | warning | With `-anim-contacts`, nonadjacent triangles in a simulated `cloth3d` grid cross. Kiln also samples cloth simulation ticks between output frames. Each frame range includes the intervals from those frames up to the next frame or clip end, exclusive. The `animContacts.clothIntersections` report identifies the object, ranges, peak triangle pair count, first peak frame, `maxTimeSeconds` and a world-space point. At that peak, `peakCrossings` lists up to 16 pairs of zero-based triangle indices in the cloth draw mesh and their world-space points, ordered by index. The total includes all pairs. Touching surfaces do not count. Check `selfContact` and `particleRadius`, try `sweptSelfContact` for fast folds, or enable `meshSelfContact` for triangle crossings and increase `substeps` for tight folds. |
| `skin-self-intersect` | sweep | warning | With `-anim-contacts`, the triangles of a skinned object that one joint weighs most cross those of a joint that is not it, its parent or its child, or two parts of the object such as a garment and the body under it cross, though they do not at rest; with the joints and a crossing point. |
| `empty-render` | render | error | Nothing was drawn. |
| `blank-render` | render | warning | A lit or clay render drew something but came out nearly black (99% of its opaque pixels at most 8 of 255) or a single colour. |
| `probes-baked` | render | info | Unbaked reflection probes or light probe grids were baked (or loaded from cache) before rendering. |
| `probe-bake-failed` | render | warning | Baking an unbaked reflection probe or light probe grid failed; that probe renders unbaked. |
| `panorama-ortho` | scene | error | `-panorama equirect` cannot render through an orthographic camera. |
| `panorama-fov-ignored` | scene | warning | The camera sets `fov`, which `-panorama equirect` ignores. |
| `dof-dropped` | render | warning | The scene camera sets `dof`, which a free camera (`-orbit`, `-cam-pos`, `-view` or `-frame-object`) renders without unless `-dof-focus`, `-dof-range` or `-dof-blur` sets it. |
| `bake-no-static` | bake | error | `kiln bake` found no visible object with `lightmap: {static: true}`. |
| `bake-failed` | bake | error | `kiln bake` failed to bake the scene's lightmaps or light probes. |
| `bake-input-ignored` | bake | warning | `kiln bakemaps` leaves out a high-poly input: a material feature no baked map carries (clearcoat, transmission, IOR, custom shader, unlit or toon shading, outline, rim, backlight, anisotropy, sheen, subsurface, add, multiply or screen blending, front-face culling, lightmap), morph targets, a KTX2 texture it cannot decode, emission or alpha that an explicit `-maps` omits, or a skin a `-low` without one cannot keep. `project`, `decalstamp`, `tintmask`, `cardfit`, `transfer`, `texel` and `-toon` drop a map whose texture coordinates no longer fit in the UV sets beside those of the base colour, and `atlas` one read at another UV set than the base colour. Or `kiln lightbake` leaves out the lights of its input scene, which `kiln bake` and `kiln vbake` bake. |
| `bake-uv-coverage-low` | bake | warning | The low-poly UV charts cover under 30% of the `kiln bakemaps` atlas, so most texels are wasted; the fix names a `-size` or triangle target, or `-unwrap-uv` for a `-low` mesh. |
| `bake-skin-transfer-failed` | bake | error | `kiln bakemaps` without `-low` cannot move the skinned input's skin onto the merged mesh, such as when the input deforms with more than one skin; nothing is written. |
| `tint-part-no-uv` | bake | warning | `kiln tintmask` leaves out a visible part without UVs, which no mask texel can reach. |
| `tint-region-overlap` | bake | warning | The UVs of two different `kiln tintmask` regions overlap, so the shared texels take the later one's channel. |
| `tint-color-unmatched` | bake | warning | Covered texels or vertices of a `kiln tintmask` ID source match no listed colour, or blend of two, within `-tolerance`, and stay untinted. |
| `tint-base-clipped` | bake | warning | Over 1% of the tinted texels are brighter than their region's mean colour, so the tintable base clips them to white and the default palette returns them darker. |
| `project-unseen` | bake | warning | No `kiln project` view sees more than a quarter of the model's surface, so its colour there comes only from the fill; the coverage map shows it in red. The fix is a view facing it, a larger `-max-angle`, or `-fill original` to keep the model's own colour there. |
| `project-registration` | bake | warning | A `kiln project` view's subject overlaps the model's silhouette by under 0.75 IoU after registration, so its colours land off their surface: the art is drawn in another pose or proportions, or the view is misplaced. |
| `budget-exceeded` | scene | error | Visible triangles, vertices, materials, draw calls, skin bones, the joints of a skin, a texture's size or the textures' memory exceeded the game asset budget (`-budget`, `-max-tris`, `-max-verts`, `-max-materials`, `-max-draw-calls`, `-max-bones`, `-max-skin-joints`, `-max-texture-size`, `-max-texture-mb`), or a model's `.glb` exceeded its file size, GPU memory or bone influences per vertex (`-max-file-mb`, `-max-vram-mb`, `-max-influences`). |
| `texel-density-spread` | scene | error | The densest textured part has more than `-max-texel-spread` times the texels per metre of the sparsest, which the message names. |
| `lightmap-uv-missing` | scene | error | With `-lightmap-res`, a model's mesh has no `TEXCOORD_1`; a warning for a scene's `lightmap: {static: true}` object, which `kiln bake` unwraps itself. |
| `lightmap-uv-gutter` | scene | error | With `-lightmap-res`, the bilinear footprints of two lightmap charts are fewer than `-min-gutter-px` texels apart, so they bleed into each other; the fix names the smallest power-of-two resolution that separates them. |
| `lightmap-uv-overlap` | scene or bake | error | With `-lightmap-res`, or in `kiln lightbake -leaks`, two lightmap charts write the same texel. |
| `lightmap-uv-outside` | scene | error | With `-lightmap-res`, a lightmap chart reaches outside `[0,1]`. |
| `lightmap-uv-small-chart` | scene | warning | With `-lightmap-res`, a lightmap chart's bounding box is narrower than a texel. |
| `lightmap-leak` | bake | warning | `kiln lightbake -leaks` found texels whose sample sits inside or behind geometry, left unfixed without `-fix-leaks`. |
| `lightmap-straddle` | bake | warning | `kiln lightbake -leaks` found texels whose footprint crosses an occluder their chart passes under. |
| `lightmap-undersampled` | bake | warning | `kiln lightbake -leaks` found a chart below half the target lightmap texel density. |
| `pbr-albedo-range` | scene | warning | A material's mean base colour is darker than sRGB 30 or brighter than 240 (`-pbr-ranges`, on in every `-budget` preset). |
| `pbr-metallic-range` | scene | warning | Over a quarter of a material's surface has metalness between 0.1 and 0.9 (`-pbr-ranges`). |
| `pbr-duplicate-emissive` | scene | warning | A material's emissive texture duplicates its base colour texture with a non-zero emissive factor, blowing out PBR highlights (`-pbr-ranges`). |
| `asset-missing-uv` | scene | error | A visible mesh part lacks UV coordinates when `-require-uv` or `-budget` is active. |
| `asset-not-watertight` | scene | error | A visible mesh has open boundary edges, non-manifold edges or inverted winding when `-require-watertight` is active, or all visible meshes welded together do when `-require-whole-watertight` is. |
| `asset-not-grounded` | scene | error | The scene's world bottom `minY` deviates from `y = 0` by more than `0.01 m` when `-require-grounded` is active. |
| `asset-duplicate-materials` | scene | warning | On a model with a `-budget` preset, material slots are identical; `-fix` merges them. |
| `asset-unapplied-transform` | scene | error or warning | On a model with a `-budget` preset, a rigid part's node mirrors it (an error, as its winding inverts) or scales it; `-fix` bakes the transform into the vertices. |
| `asset-uv-bounds` | scene | error or warning | On a model with a `-budget` preset, UV0 triangles have no area (an error past a tenth of them) or reach outside `[0,1]`. With `-require-unit-uv`, any vertex outside `[0,1]` is an error. |
| `asset-topology` | scene | error or warning | On a model with a `-budget` preset, a part of the mesh has non-manifold edges (an error), sliver triangles, or an average cache miss ratio (ACMR) over 1.5 vertices per triangle. Edges where closed shells or parts only touch, such as the planks of a crate, are not counted; with `-no-nonmanifold`, all meshes are welded together and those are an error too. Triangles without area and vertices that are not finite are a warning on a finished model such as a `.glb`, and an error with `-no-degenerate`. |
| `asset-skin-weights` | scene | error or warning | On a model with a `-budget` preset, skinned vertices weigh out-of-range joints, have no weight, weights that do not sum to 1 or more influences than the platform allows (errors), or name one joint twice (a warning); `-fix` limits and normalizes them. |
| `palette-color` | lint | error | A colour a sculpt, CAD, assembly or texture file writes is not in its `palette` or `-palette` file; the fix names the palette's nearest colour. |
| `parts-intersect` | scene | error | With `-min-clearance` or `-print`, two objects' closed meshes overlap; the message gives how deep and the fix how far to move the later one. |
| `clearance-too-small` | scene | error | With `-min-clearance` or `-print`, two objects are closer than the limit without touching; the fix gives the move that opens the gap. |
| `wall-too-thin` | scene | error | With `-min-wall` or `-print`, an object has a wall thinner than the limit; the message gives where. |
| `print-not-watertight` | scene | error | With `-print`, an object has open, non-manifold or inconsistently wound edges, so a slicer cannot tell its inside from its outside. |
| `print-needs-support` | scene | warning | With `-print`, an object has downward faces leaning past the process's overhang limit; the message gives the support area and the largest area, the fix a better orientation when there is one. |
| `print-bridge-too-long` | scene | warning | With `-print`, a flat underside spans walls farther apart than the process bridges. |
| `print-hole-too-small` | scene | error | With `-print`, an object has a hole narrower than the process keeps open. |
| `print-pin-too-thin` | scene | error | With `-print`, an object has a pin thinner than the process prints. |
| `print-too-large` | scene | error | With `-print`, the model is larger than the build volume at its print orientation; the fix gives an orientation that fits or the scale that does. |
| `collider-misses-mesh` | scene | error | A collider node of a model lies wholly outside its visible mesh, so it collides where nothing is drawn. |
| `collider-overshoots` | scene | warning | A collider reaches past the visible mesh by more than `-collider-tolerance`; the message gives how far and how much of it lies outside. |
| `collider-coverage-low` | scene | warning | A model's colliders cover less than 95% of its visible mesh's volume, so things pass through the rest. |
| `coplanar-overlap` | scene | warning | On a model, or a scene with `-coplanar`, triangles of two different drawn primitives (another material, mesh or object) lie in one plane, within 0.01% of the geometry's bounding-box diagonal (1 µm to 8 mm), face the same way (faces turned apart are taken for two solids touching) and overlap, so they z-fight; with the area, a point in the overlap, and the fix: lift the later one or give its material a higher glTF `extras.depthLayer`. Pairs whose materials already carry different depth layers are not reported. |
| `name-missing` | lint | warning | `kiln namelint` found an asset (mesh, skeleton, clip, material or texture) without a name under a rule set that names that kind, so the engine names it on import; `-fix` names it after its node, texture or file. |
| `name-invalid-char` | lint | error or warning | An asset name holds a character the engine forbids in one (Unreal's object name characters, or those Windows forbids in file names for Unity and Godot), an error; or, as a warning, a node name holds one Godot reserves for node paths. |
| `name-too-long` | lint | error | An asset name is longer than the rule set's `maxLength` (64 by default, Kiln's cap rather than an engine's, keeping content paths inside Windows' 260-character limit). |
| `name-duplicate` | lint | error | Two assets of one kind share a name without regard to case, so they collide on import, or two joints share one, which a skeleton cannot hold. |
| `name-prefix` | lint | warning | An asset name lacks its kind's prefix, such as Unreal's `SM_` for a static mesh, or carries another kind's, such as `SM_` on a skinned mesh, which takes `SK_`. |
| `name-case` | lint | warning | The part of an asset name between prefix and texture suffix is not the rule set's case: PascalCase for `unity`, snake_case for `godot`. |
| `name-texture-suffix` | lint | warning | A texture has no suffix for how the materials sample it (`_D`, `_N`, `_ORM`, `_AO`, `_E` for `unreal`), or the suffix of another map in the same colour space. |
| `name-texture-color-space` | lint | error | A texture's suffix names a map of the other colour space than the materials sample it in, such as `_N` on a base colour map, so an importer that sets sRGB or linear by suffix decodes it wrongly. |
| `name-node-path` | lint | warning | Under `-engine nsgo`, a node has no name, a name starting with `#` or holding `/`, or one several nodes share, so a cutscene track can address it only by index. |
| `mesh-modifier-unsupported` | mesh | error | `kiln mesh` refused a modifier that would lose data an object carries: `-repair` or `-mirror` on a skinned part (repair gives its new vertices no joints, and the joints have no left/right map), `-unwrap-uv` on a part whose material samples texture maps through its UVs, `-repair` or a deformer (`-mirror`, `-smooth`, `-taper`, `-twist`, `-bend`) on a part with morph targets, which it would leave behind, any modifier on a part whose skin does not give every vertex its joints and weights, or a deformer on a skinned vertex whose rest joint matrix is singular; also `kiln mesh -unwrap-uv` or `kiln cad` UV charts that do not fit `-uv-size`. Nothing is written; the fix names the flag to drop or the size to raise. |
| `sculpt-color-texture-size` | export | error | `kiln sculpt -color-texture` or `-normal-map` was given a size, or `auto` reached 2048, too small for the sculpt's UV charts with 8 texels between them, so neighbouring charts would sample each other's colours or normals; nothing is written. The fix is a larger `-color-texture` or `-normal-map`, or `-decimate` or `-target-tris` to cut the number of charts. |
| `sculpt-thin-feature` | build | warning or info | A sculpt primitive is thinner than two voxels of the sampled grid (its smallest diameter, a tapered capsule's at its thicker end, a box's smallest side with its bevel, a torus's tube, or twice a tube's largest radius), so the surface stays closed but the primitive comes out thinner than written, in pieces or not at all, and a cut that thin may not cut. The fix names the resolution that samples it, or how thick it must be at resolution 1024. An info when only an open tube's tapered end or lens rim is that thin, unless that tube owns a `sculpt-fragment`, and, once the surface is extracted, when the primitive came out in one piece (it owns vertices and no `sculpt-fragment`). |
| `sculpt-color-blend-ignored` | build | warning | A sculpt primitive sets a `colorBlend` that has no colour edge to apply to, so the colours are the same without it: the first primitive's (an edge blends over the `colorBlend` of the later primitive that meets it) or a blend group's first member's, a group's that holds the first primitive, or that of a subtract or intersect, primitive or group, that sets neither `color` nor `material` and so keeps the colour of what it cuts. The fix is the `colorBlend` of the primitives that meet it, or the document's, or a `color` or `material` on the cut. |
| `sculpt-fragment` | build | warning | A piece of a sculpt's main solid does not connect to its largest piece, so the mesh is several pieces: a part that does not reach the body, or a thin part or connection the grid broke. It is placed on the line of the primitive owning the piece's centroid and gives the piece's size and gap; the fix names the resolution or thickness that keeps it whole, or how far to move the primitive, or a `surface: separate` group for a part meant to stand apart. |
| `sculpt-primitive-buried` | build | info | A sculpt union primitive owns no vertex of the final mesh: it lies inside other primitives, is cut away or extracted nothing. Nothing to fix when it only fills the inside. |
| `sculpt-paint-unused` | build | warning | A sculpt's paint primitive (`op: paint`) colours no vertex of the final mesh: its shape misses the surface, or lies wholly inside the solid deeper than half its `colorBlend`. The fix is to move or grow the shape so it crosses the surface, or to widen its `colorBlend`. |
| `sculpt-shell-empty` | build | warning | A shell of a sculpt's separate group (`surface: separate`) extracts no surface, so the mesh has nothing of it: its cuts remove its members entirely. The warning is on the group's line, or the member's with `shells: member`. The fix is to check the group's cuts, or drop the group. |
| `sculpt-sharp-unused` | build | info | A sculpt primitive sets `sharp: true`, but no vertex near its surface came out on a crease or corner, so `sharp` changes nothing: it joins the solid with a `k` above 0 (its own, or the document's `smoothness` when it sets none), its surface meets nothing at an angle and has no edge the resolution resolves, a later primitive or group with a `k` above 0 rounds it, or a box `round` wider than about two voxels makes its edges round. The fix is `k: 0` on the primitive for a crisp join, a smaller `round`, a higher resolution, or dropping `sharp` where the shape is meant to be smooth. |
| `sculpt-detail-undersampled` | build | warning | A sculpt's detail layer is finer than the grid samples: its `scale` spans fewer than 4 voxels, or its finest octave fewer than 2, so the mesh aliases it into blotches or loses it. The fix names the resolution that samples it, or a larger `scale`. |
| `sculpt-detail-unbaked` | export | warning | A sculpt has `layer: normal` detail layers, but `-normal-map off` or an `.obj` or `.stl` output baked no normal map, so the output shows none of them. The fix is a `.glb` with `-normal-map auto` or a size, or `layer: mesh`. |
| `sculpt-shape-no-effect` | build | warning | A shape's morph target moves no vertex of the mesh by more than a hundredth of a voxel: it changes a primitive whose surface does not show, a buried or cut-away one, or moves a snapped primitive, which snaps back. |
| `sculpt-shape-unmatched` | build | warning | Some vertices found no surface of a shape near where its moving primitives carry them, so its target leaves them off that surface: the shape adds, removes, splits or joins pieces, which the same vertices cannot follow. |
| `sculpt-shape-self-intersect` | build | warning | A shape at full weight makes triangle pairs of the mesh cross that do not cross at rest, folding the surface where a part is pushed through another; the message counts them and gives a point where two cross. |
| `sculpt-shape-dropped` | export | warning | A sculpt's shapes are left out: the output, of `kiln sculpt` or of an assembly it is a part of, is not a `.glb`, `.fbx`, `.dae` or USD file, the formats that keep morph targets. |
| `shape-blend-skipped` | mesh | warning | `kiln shape blend` left the target unchanged on some meshes because they have no shape of the source name; the message names them. |
| `shape-deltas` | inspect | error or warning | `kiln shape check` found a morph target with a delta that is not finite (an error), or one that moves no vertex or reaches farther than the model's bounds are long, or a model without morph targets; or `kiln morph`, `kiln mesh -add-shapes` or `kiln rig -face-shapes` made a target that moves no vertex, as on a head with too few. |
| `shape-set-missing` | inspect | error or warning | `kiln shape check` found shapes of the named set (ARKit or visemes) missing from the file, or `kiln shape from-poses` had no pose that moves the mesh for them, a warning unless `-strict`; the message lists them. |
| `shape-pose-unused` | mesh | warning | Poses given to `kiln shape from-poses` name no shape of the set even after case, separator and side folding; the fix is to rename them or map them with `-map`. |
| `shape-no-offsets` | mesh | warning | `kiln shape propagate` found no humanoid skeleton on the body to work out the bone offsets of its `kiln mesh -add-shapes body` length sliders, so the outfits follow those sliders' morph targets alone and drift from the body where the offsets move it. |
| `shape-off-head` | mesh or inspect | warning | `kiln mesh -add-shapes`, `kiln rig -face-shapes` or `kiln morph` found a face that is likely misplaced, off the vertices the head bone carries or on a character facing along X, or `kiln shape check` found shapes of the set that move mostly vertices the head bone does not carry, which it names. |
| `shape-painted-face` | mesh | warning | `kiln mesh -add-shapes arkit` or `visemes`, given without `vrm`, or `kiln rig -face-shapes`, found the face's eyes and mouth painted on it, as a sculpt's paint or a generated texture puts them, and moved only the surface under them, which closes and opens the painted features only as far as the mesh moves; the fix adds `vrm`, whose lids and mouth these sets close and open too. |
| `hair-views-mismatch` | mesh | error | `kiln mesh -hair-parts` found none of the views' hair, placed on the model by the front view's registration to its head, at the heights of the head template's scalp, as views that do not match the model place it, or none of it thick enough to follow; the message gives the registration's IoU and where the hair and the scalp lie, and the fix asks for views that match the model or `-hair-from mesh`. |
| `toon-material-unsure` | mesh | warning | `kiln mesh -toon` kept a material of a model of several whole as the part most of its surface reads as, but less than three quarters of it does, and no word of its name says which part it draws; the fix names the material for what it draws. |
| `shape-set-misnamed` | inspect | error | `kiln shape check` found morph targets that match the set only under another name; the fix gives the `kiln shape rename -map` that renames them. |
| `sculpt-normal-map-coarse` | export | warning | The normal map `kiln sculpt` baked spans a `layer: normal` detail layer's finest octave with fewer than 2 texels on the surface the layer moves, so the map aliases it into noise; a small part gets few texels, as every chart gets the same texels per metre. The fix names the `-normal-map` size that carries it, or is a coarser layer or a mesh layer. |
| `sculpt-normal-map-miss` | export | warning | More than 1% of the texels of the normal map `kiln sculpt` baked found no surface along the mesh normal within the cage, so they show the nearest surface's normal, which can be the wrong side of a thin part. The fix is to decimate less or raise the resolution, so the mesh stays near the surface. |
| `sculpt-empty-group` | build | warning | A sculpt declares a blend group no primitive joins with `group`, so the group changes nothing. The fix is `group: <name>` on the primitives that belong to it, or dropping the group. |
| `sculpt-color-texture-skipped` | export | info | `kiln sculpt -color-texture` was given a size for a sculpt whose primitives all have one colour, so it baked no texture: the material's base colour carries the colour. The UVs are still unwrapped. |
| `export-attribute-dropped` | export | warning or info | The output file cannot carry something the meshes have: an `.stl` writes no materials, an `.obj` only what its `.mtl` takes (no map but the base colour map), and a `.3mf` or `.step` only their base colours, so each drops the other material maps, as well as skins (the rest pose is written) and vertex colours; an `.fbx` keeps skins and vertex colours and of the maps only base colour, normal, emissive and roughness, a `.dae` those but roughness, a `.ply` keeps vertex colours with the base colour baked in and drops every map and skins, a `.usda` or `.usdz` drops the maps its `-usd-material` mode has no input for, such as clear coat and sheen maps in `preview`, and maps with no decoded image, such as KTX2 textures, and a `.glb` drops what NSGo Game's exporter reports it skipped of the meshes and their materials, such as a KTX2-only texture or a custom shader. `kiln import` and `kiln convert` of a `.vrm` warn of what the converted model cannot carry: an expression's material colour and texture transform binds, VRM 0.x's MToon settings, and the first-person, look-at and meta settings, which `kiln vrm` writes anew. `kiln export` also lists, as one info per kind, the lights and other scene objects a `.glb` has no place for; `kiln mesh` writes the visible meshes only and does not. |
| `export-anim-dropped` | export | warning | A `.glb` clip keys node translation, rotation and scale and morph target weights only, so `kiln export` or `kiln mesh` leaves out what else a clip animates: a cutscene's activation, actor state, dialogue, sound, music, particle and custom tracks, `material.*`, `alpha`, `light.*` and `camera.*` keys, driver tracks on other properties and a changing camera field of view or projection, and a model clip whose nodes `-center`, `-ground` or `-normalize-size` bake into the vertices. |
| `meshopt-unused` | export | warning | The extension of `-meshopt` or `-meshopt-khr` would add at least as many bytes as it saves, so `kiln glbopt` or `kiln export` writes the file without it |
| `mirror-bones-unpaired` | mesh | warning | `kiln mirror` found no left/right joint pair in a skin, by humanoid role or by a `.L`/`.R`, `_L`/`_R` or `Left`/`Right` name, so the mirrored half of its mesh stays bound to the original side's bones and moves with them. |
| `lod-target-missed` | mesh | warning | `kiln lodgen`, `kiln lodpack`, `kiln meshdecimate`, `kiln lowpoly`, `kiln meshshadow`, `kiln bakemaps` without `-low`, or `kiln mesh` with `-decimate`, `-target-tris` or `-lods`, kept more than 10% above the triangles asked: decimation leaves every separate piece at least 4 triangles, keeps the sharp turns of open borders and cannot close UV seams that end inside a chart, and `kiln meshdecimate` locks open borders unless `-pin-boundaries=false`. `ratioReached` in the `-json` of a LOD chain is the ratio it stopped at. |
| `lod-thin-part` | mesh | warning | A `kiln lodgen` or `kiln lodpack` level keeps less than half of a part's thickness over 15% or more of its surface, by more than `-pixel-error` pixels (1.5 in `kiln lodpack`) at the size the level switches in, such as a chair whose legs became blades. `thinParts` in `-json` lists each part with the share of its surface; give the level more triangles, or end the chain before it. |
| `lod-levels-close` | mesh | warning | Two coarser levels of a `kiln lodgen` or `kiln lodpack` chain switch in within 15% of each other, so the finer one is hardly ever drawn and costs memory for nothing: drop one, or set their ratios further apart. |
| `lod-skipped` | mesh | warning | `-lods` left a node at one level: it has no name or shares it with another node, a coarser level decimated one of its parts away, or a node already has its `_LOD<n>` name. `glbopt` and `atlas`: a coarser level of the input is left out since it is skinned to other joints than the finest one or in another bind pose, or its morph targets are since their number differs. |
| `parts-unmatched` | export | warning | A `-keep` or `-drop` pattern of `kiln parts filter` matches no part name, material name or part number, so it filters nothing; `kiln parts list` prints all three. |
| `visible-none-seen` | mesh | warning | `-visible-from` sees no triangle of the model, so it keeps them all: the viewpoints are in another space than the model, inside a wall, or see only back faces. |
| `visible-all-seen` | mesh | warning | `-visible-from` sees every triangle of the model, so it removes none. |
| `skirt-no-contact` | mesh | warning | `kiln meshdirtskirt` found no object within `-contact` of the ground, so it wrote nothing: the object floats, is buried whole, or the ground is not the one it stands on. |
| `skirt-off-ground` | mesh | warning | Some of the skirt `kiln meshdirtskirt` built lies past the edge of the `-ground` mesh or terrain; those vertices and their triangles are left out. |
| `rig-fit-failed` | mesh | error | `kiln rig` cannot fit the skeleton: the mesh is already skinned, has no arms or legs it can find and no `-landmark` for them, or two landmarks coincide; nothing is written. |
| `rig-landmark-estimated` | mesh | warning | `kiln rig` or an assembly's `autoRig` placed landmarks the mesh does not show, such as arms fused to the torso, from body proportions, or a quadruped's left and right hips or shoulders came out unlike each other. |
| `rig-face-bone-skipped` | mesh | warning | `kiln rig -face-bones` left out a kind of face bone the head does not show, such as eyes on a head with no loose eyeballs or a jaw or lips with no mouth line found. |
| `no-foot-contact` | anim | warning | `kiln rigik -lock-feet` found no frame of the clip with a foot planted, so it held none; the message says how low or how slowly each foot came. |
| `rig-orientation-suspect` | mesh | warning | `kiln rig` or an assembly's `autoRig` found the feet pointing backwards, so the model seems not to face `-front`. |
| `vrm-pose-torn` | export | warning | `kiln vrm`'s T-pose stretched more than 0.1% of the model's triangles past three times their length, most often where a sleeve's weights change sharply at the shoulder, and the stretched mesh became the avatar's rest pose; with the joint the torn triangles hang on. |
| `vrm-not-t-pose` | export | warning | `kiln vrm -pose rest` kept an upper or lower arm more than 10 degrees off the X axis, so the avatar's rest is not the T-pose VRM 1.0 requires and runtimes retargeting onto a T-pose hold the arms off by that much. |
| `vrm-unsupported` | export | error | `kiln vrm` cannot write the model as a VRM: it has no humanoid skin with a joint for every bone VRM requires, its arms cannot be turned to a T-pose, or a meta field is missing; nothing is written. |
| `export-not-solid` | export | error or warning | An object is not a closed, consistently wound manifold solid; the message counts its open, non-manifold and inconsistently wound edges and inside-out shells and gives the first edges in world metres. A `.step` is refused, since a STEP solid must be closed, and a `.3mf` is written with a warning, since a slicer has to repair it. |
| `reference-invalid` | compare | error | `kiln compare` refused a reference file's view: an unknown view or `iso`, a view listed twice, no views, an image that is missing or cannot be decoded, a `metresPerPixel` that is not positive, a `rect` that is not four values, reaches outside the image or is more than 2048 px a side (an image without `rect` too), an `anchor.pixel` that is not two values or an `anchor.point` not three, or a `background` that is not `'#rrggbb'`; or, for `kiln project`, a `color` image that cannot be read or is not the rectangle's size. Nothing is compared. |
| `reference-mask` | compare | warning | A reference view's silhouette covers less than 0.5% or more than 95% of its rectangle: the background was probably not told apart from the subject (a wrong `background`, or an outline with a gap the fill leaked through). The fix is an alpha channel, the right `background`, or a closed outline. |
| `reference-clipped` | compare | warning | The model reaches the edge of a view's rectangle, so its area and extent there are cut off, or none of it falls inside the rectangle, so nothing was compared (usually an anchor outside the rectangle or `metresPerPixel` in the wrong unit). The fix is a wider `rect` or a larger `metresPerPixel`, a corrected anchor or scale, or `-target` for a scene with a ground or backdrop. |
| `fit-param-at-bound` | fit | warning | `kiln fit` left a number on the edge of the range its `-vary` DELTA allows, so the best fit may lie beyond it. The fix is a wider DELTA, after checking the reference's scale and anchor. |
| `fit-param-unobserved` | fit | warning | No step `kiln fit` tried on a number changed any view's silhouette, so it kept its value: no view constrains it, such as a depth along the only view's axis, or a part hidden behind others. The fix is a view that sees it, or leaving it out of `-vary`. |
| `fit-no-improvement` | fit | warning | No change within the `-vary` ranges lowered the silhouette cost, so the output has the input's numbers. The fix is to vary the parts `kiln compare`'s regions name, or to check the reference's scale and anchor. |
| `cad-expr` | cad | error | An arithmetic expression in a `*.cad.yaml` file failed to parse or evaluate (unknown parameter or function, division by zero, or non-finite result). |
| `cad-ref` | cad | error | A `*.cad.yaml` file referenced an unknown `material`, `template`, or `on`/`align` target part (targets must be declared earlier in the same scope), or exceeded the template recursion limit. |
| `cad-geometry` | cad | error | A `*.cad.yaml` primitive, builder, transform, or pattern received invalid dimensions or parameters (such as non-positive size, inner radius >= outer radius, or too few profile points), or an op or primitive left a part that passes through itself, which bounds no solid even when watertight. A `shell` wall thicker than the part fails this way; its fix gives the thickest wall that builds. |
| `cad-non-manifold` | cad | error | A `*.cad.yaml` part is not a closed manifold over vertices welded by position (boundary edges, non-manifold edges, or inconsistent half-edge orientation). The diagnostic points at the op that broke it, or at the part when its primitive, its `mesh` file (even after `repair`, which cannot split an edge shared by three faces or close a flat sheet) or the exported mesh is open; `watertight` in `-json` is then false. |
| `cad-no-effect` | cad | warning | A `*.cad.yaml` op changed nothing: a `subtract` or `intersect` tool does not reach the part (tools sit in the part's local space), a `subtract` only touches it, a `bevel` selector matches no edge, or a `draft` selector no face. The fix names the tool or selector to move or widen. |
| `cad-bevel-clamped` | cad | warning | A `bevel` with `clamp` (the default) applied a narrower width than asked, so two corners of an edge would not meet or a face fold. The message gives both widths; the fix is the applied width or less, or fewer short edges. |
| `lip-unread-text` | anim | warning | `kiln lip -lang ja` or `ko` met characters it has no reading for, kanji, hanja or another script, and left them out of the visemes. The fix is a reading in braces after them, such as `漢字{かんじ}`. |
| `localize-overflow` | build | error or warning | A `kiln localize` box's text, or a `kiln storeshots` caption or subtitle, does not fit at its minimum size: a word wider than the box, more lines than `maxLines`, or lines taller than the box. It is a warning when the box's `overflow` is `warn`. The fix is a larger box, a smaller minimum size, more lines or a shorter translation. |
| `localize-missing-string` | build | error or warning | A `kiln localize` string table has no text for a box's key in a locale, or only a fuzzy or empty one; the box is left blank. It is a warning for a `kiln storeshots` caption, which falls back to the captions file's text. |
| `localize-missing-glyph` | build | error or warning | No font of the `kiln localize` or `kiln storeshots` chain has some runes of a locale's text, named with their scripts; they are left out. The fix is a `-font-fallback` that covers that script. It is a warning for a `-font-sidecar` font lacking characters its strings use, which NSGo Game leaves out of the baked font; the fix is a font that covers them. |
| `localize-low-contrast` | build | error | `kiln localize -a11y`: a run's colour against the worst pixel under its glyphs is below WCAG's 4.5:1, or 3:1 for large text. The fix is a darker or lighter text colour or background, or an outline. |
| `localize-low-contrast-cvd` | build | error | `kiln localize -a11y`: a run's contrast passes for normal vision but falls below the minimum under simulated protanopia, deuteranopia or tritanopia. The fix is to separate text and background by lightness, not only by hue. |
| `localize-text-too-small` | build | error | `kiln localize -a11y`: a run's x-height, or cap height without lowercase letters, is below `-a11y-min-px` display pixels at `-a11y-scale`. The fix is a larger minimum size or box, or a shorter translation. |
| `localize-asset-missing` | build | warning | `kiln localize -manifest`: an asset Kiln wrote into the asset manifest has a base-locale variant but none for some locales, which fall back to the base locale. The fix is the missing locale's file beside the others. |
| `localize-asset-orphan` | build | info | `kiln localize -manifest`: an asset Kiln wrote into the asset manifest has variants only for locales other than the base, so other locales resolve nothing. The fix is the base locale's file, or removing a left-over one. |
| `cardface-overflow` | build | error or warning | A `kiln cardface` box's text does not fit at its minimum size on one card: a word wider than the box, more lines than `maxLines`, or lines taller than the box. It is a warning when the box's `overflow` is `warn`. The fix is a larger box, a smaller minimum size or a shorter text. |
| `cardface-art-missing` | build | warning | A `kiln cardface` card's art file, or the back's image, does not exist, or its model drew nothing; the art region shows a cross. |
| `cardface-missing-string` | build | warning | A `kiln cardface` string table has no text for a card's name in the locale; the card shows the name as the deck writes it. |
| `cardface-missing-glyph` | build | error | No font of a `kiln cardface` box has some runes of its text, named with their scripts; they are left out. The fix is a `fallback` font that covers them. |
| `cardface-unknown-card` | parse | warning | A `kiln cardface` layout's `cards` names an id the deck does not have. |
| `dismember-weak-boundary` | mesh | error or warning | A `kiln dismember` cut has no clear weight boundary: no triangle weighs most on the joint and the joints under it (an error, and the cut has no piece), the piece weighs less than 0.75 on its joints on average, so the cut line is a guess, or the piece touches no other part of the skin. The fix is a joint the skin is weighted to, or sharper weights around it. |
| `dismember-non-manifold` | mesh | warning | A `kiln dismember` cut crosses edges or vertices where more than two faces meet, which its boundary loop leaves out. The fix is `kiln mesh -repair` before cutting. |
| `dismember-cap-open` | mesh | warning | A `kiln dismember` boundary does not close into a loop, as along a hole or an open edge, or closes around no area, and is left uncapped; or a cap folds over itself. The fix is closing the holes along the cut or cutting at another joint. |
| `fontatlas-empty-cell` | build | warning | A `kiln fontatlas -image` cell for a character holds no pixels, so the font leaves the character out. The fix is drawing the glyph or taking the character out of the charset. |
| `fontatlas-glyph-count` | build | error or warning | The charset of `kiln fontatlas -image` has more or fewer characters than the sheet has cells with pixels, so some characters have no cell or some cells no character. An error when the cells were detected, as the glyphs after a missing or extra cell are then all wrong, otherwise a warning. The fix is listing the sheet's characters in its order, or correcting `-grid`, `-cell`, `-spacing` and `-margin`. |
| `fontatlas-cell-overflow` | build | warning | Pixels of a `kiln fontatlas -image` sheet lie in the spacing or margin outside a fixed cell, so a glyph probably spills over its border and is cut off. The fix is keeping glyphs inside their cells, or the layout flags that match the sheet. |
| `fontatlas-soft-alpha` | build | warning | A `kiln fontatlas -image -type pixel` glyph has pixels neither opaque nor transparent, which an unsmoothed pixel font shows as faint dots. The fix is `-type alpha` for a sheet with soft edges, or redrawing those pixels. |
| `world-layout-failed` | build | error | No attempt of `kiln world` placed every room beside the rooms it connects to without overlapping another. The fix is more `-attempts`, or fewer `-loops` or `-rooms`. |
| `world-door-blocked` | build | error | A `kiln world` door's opening is walled up on either side, or a room's doors, key or markers lie in areas of open tiles that do not join, so part of the room is cut off. |
| `world-key-unreachable` | build | error | The `kiln world` solver's walk from the start never reaches a key before its lock: it lies behind its own lock or past a lock the walk never opens. |
| `world-room-unreachable` | build | error | The `kiln world` solver's walk never enters a room, or the start is inside a wall; the message names the locks the walk stopped at. |
| `jump-unreachable` | inspect | error or warning | `kiln jumpcheck` found no move of the player, stepped with the game's controller from the start, that touches an exit's or pickup's tile; a warning when the search ran out of `-budget`. The fix is a lower ledge, a narrower gap or a platform on the way, or the controller config the game really uses. |
| `jump-trap` | inspect | error or warning | `kiln jumpcheck` found places the player can get into from the start but never leave, and from which no exit is reached, such as a pit deeper than a jump: an error when the level has exits, else a warning. The fix is a way out within jump height, or a hazard on the way in so the player respawns. |
| `jump-softlock` | inspect | error | `kiln jumpcheck` found places the player reaches from the start with no path to any exit, though they lead on into a trap. The fix is connecting them to an exit, or a hazard on the way in. |
| `jump-start-invalid` | inspect | error | The player's box at the `kiln jumpcheck` start overlaps a solid or hazard tile, or falls from it out of the level or onto a hazard without landing. The fix is a spawn on an open tile above ground, or another `-start`. |
| `jump-budget-exhausted` | inspect | warning | `kiln jumpcheck` simulated `-budget` controller steps before exploring every place, so what it did not reach may still be reachable, and it left traps and softlocks out. The fix is a larger `-budget`. |
| `bullets-undodgeable` | sweep | error | `kiln bullets`: during the frames given, the player's hitbox fits nowhere in the area checked. The fix is wider gaps: fewer bullets or shots, or faster bullets. |
| `bullets-out-of-reach` | sweep | error | `kiln bullets`: during the frames given, the only safe spots are farther than the player moves in a step at `-player-speed`; the message gives the speed needed. |
| `bullets-over-budget` | sweep | error | `kiln bullets`: more bullets are on screen than `-budget` allows during the frames given. |
| `spawn-no-entrance` | inspect | error | `kiln spawnwaves` found no object named or typed as `-entrance-types` lists and no walkable tile on the map's border, so a td or arena schedule has nowhere for enemies to come in. The fix is spawn or door objects, or an opening in the map's edge. |
| `spawn-entrance-blocked` | inspect | warning | A `kiln spawnwaves` entrance object stands where no walkable tile lies within 3 tiles, so nothing spawns there. The fix is moving it onto the road. |
| `spawn-no-goal` | inspect | error or warning | `kiln spawnwaves`: a warning when a td map has no goal object, so paths lead to the walkable tile nearest the middle; an error when the goal object or `-goal` is not on a walkable tile. The fix is a goal object or a `-goal` on the road. |
| `spawn-unreachable-goal` | inspect | error | No walkable path leads from a `kiln spawnwaves` td entrance to the goal, so no schedule is written. The fix is opening the road between them. |
| `spawn-over-maxlive` | sweep | warning | In `kiln spawnwaves`' run with no live cap, more enemies from waves are alive at once than `maxLive`, so the director holds spawns back and the waves last longer than written. The fix is a higher `-max-live`, or a lower `-count` or `-ramp`. |
| `spawn-unused-entrance` | sweep | warning | No enemy came out of a `kiln spawnwaves` entrance during the run. The fix is a longer `-sim-seconds`, or more waves or enemies. |
| `touchkit-small-target` | inspect | error or warning | A `kiln touchkit` control takes touches under 44 points across: an error at the reference size, or for a fixed stick whose `radius` stays under it once placed inside `-safe`; a warning when the inset screen shrinks it under 44 points and NSGo Game grows it past its drawn size. The fix is a larger `size` or `radius`. |
| `touchkit-overlap` | inspect | warning | Two `kiln touchkit` controls' hit areas, as NSGo Game places them, cut into each other, so a finger there reaches only one of them. The fix is moving them apart or making them smaller. |
| `touchkit-outside-safe` | inspect | warning | A `kiln touchkit` control's anchor and offset put it past the `-safe` area, or it is larger than the area, so NSGo Game pins it inside away from where it is written. The fix is moving it toward its anchor or making it smaller. |
| `touchkit-unregistered` | inspect | warning | A `kiln touchkit` layout names a control kind or a button icon NSGo Game does not register, so `input.NewTouchControls` refuses it unless the game registers it first. A control of such a kind gets no sprites. The fix is a registered kind or icon, or registering it in the game. |
| `vcam-zone-too-small` | inspect | warning | A `kiln vcams` zone's walkable bounds are smaller than what its camera shows at `-min-distance` (3D) or `-max-zoom` (2D), so its confiner cannot keep the view inside the zone. The fix is merging or enlarging the zone, or a closer or narrower camera. |
| `vcam-trigger-tie` | inspect | warning | Two `vcam_trigger` volumes overlap with the same priority, so where both hold the player NSGo Game's director keeps the vcam listed first in the scene, not the one entered last. The fix is a higher priority on one, or triggers that meet without overlapping. |
| `vcam-zone-unreached` | inspect | warning | A `kiln vcams` zone's trigger covers no walkable floor, or triggers of higher priority cover all of it, so its camera never activates. The fix is moving the zone over the floor, or lowering the triggers that hide it. |
| `decal-rule-empty` | inspect | info | A `kiln decals` rule found so little of the surface it looks for, such as near-flat floor for puddles, that its density asks for no decal. The fix is a higher `-density` for it, or dropping it from `-rules`. |
| `decal-impact-no-surface` | inspect | warning | A `kiln decals` `-impact` point has no surface within `-impact-reach`, or its mark would overlap an earlier one, so it leaves none. The fix is moving the point onto a wall or floor, or a larger `-impact-reach`. |
| `cue-missing-source` | inspect | error | A `kiln cues` particle or sound file is not there, or is not a `kiln emitter` definition, a `kiln sfx` params file, or an NSGo Game emitter or effect Kiln can use, so no cue file is written. The fix is writing the source first, or the path, which is relative to the manifest. |
| `cue-unmapped-tag` | inspect | warning or error | A tag in a `kiln cues` manifest's `events` has no cue, or a cue has no part, so the game shows nothing for it; an error when no cue is left to write. The fix is a cue with at least one part. |
| `cue-flash-hazard` | sweep | error | A `kiln cues` flash, fired at its `rate` over its `coverage`, flashes more than three times a second over more than a quarter of the screen in `kiln flashcheck`'s analysis, which can trigger photosensitive seizures, so no cue file is written. The fix is a shorter flash, less contrast with the background, or a rate of 3 or less. |
| `cue-shake-strong` | sweep | warning | A `kiln cues` shake moves NSGo Game's camera further than `-max-shake` or lasts longer than `-max-shake-time`, which can make players motion sick. The fix is a smaller or shorter shake, or a setting that scales shakes down. |
| `aseprite-states-unmapped-tag` | anim | info | A tag of `kiln aseprite import -states` plays no role, because its name matches none or another tag took its role, so its state has no automatic transitions. The fix is a role in the `-states-map` file, or `SetState` from game code. |
| `aseprite-states-no-idle` | anim | warning | No tag of `kiln aseprite import -states` plays idle, so the machine starts in the slowest ground state or the first tag and nothing returns to rest. The fix is a tag named idle, or an entry in the `-states-map` file. |
| `aseprite-states-one-shot` | anim | info | A tag loops in Aseprite but plays a role that leaves when its clip ends, such as land, attack or hurt, so `kiln aseprite import -states` plays it once in its state. The fix is a repeat count in Aseprite, or `loop` in the `-states-map` file. |
| `aseprite-states-stuck` | anim | warning | The `kiln aseprite import -states-sim` run entered a state and never left it: its clip ends with no transition taken, or a one-shot role loops. The fix is playing the tag once, or a way out in the written file. |
| `caption-missing` | inspect | warning | `kiln audiopack -captions` gave a sound no caption: no `-captions-table` entry or `.sound.yaml` caption names it, and `-captions-derive=false` is set or its file name holds no word. Players who cannot hear it miss it. The fix is a table entry. |
| `caption-derived` | inspect | info | `kiln audiopack -captions` made a sound's caption up from its file name and loudness. A writer should review the text and move it into `-captions-table`. |
| `caption-too-long` | inspect | warning | A one-shot sound's caption takes longer to read at `-captions-wpm` than the sound lasts, or than one second for a shorter sound. The fix is fewer words. |
| `caption-loop-interval` | inspect | warning | A looping sound's caption has no `minInterval`, so each restart captions it again. The fix is a `minInterval` of at least the loop's length. |
| `caption-duplicate-key` | inspect | error | Two sounds give one caption key two texts, which one string table cannot hold. The fix is another key for one of them, or the same text. |
| `audio-bus-unassigned` | inspect | warning | `kiln audiopack -buses` found no group for a clip in its folder or the folder above it, nor in the first word of its file name, so the clip gets no bus. NSGo Game plays a sound resource without a bus on `effects`. The fix is a folder named for the group, or a name prefix such as `mus_` or `vo_`. |
| `audio-bus-spread` | inspect | warning | The clips of one `kiln audiopack -buses` group differ in loudness by more than 6 LU, so one bus volume leaves the loudest and quietest more than 3 LU off the group's level. The fix is `-lufs`, or moving the outliers to a group of their own. |
| `audio-bus-no-duck` | inspect | warning | `kiln audiopack -buses` wrote a voice bus but no music or ambience bus to duck under it. The fix is packing the music and ambience with the voice, or adding `audio.duck` rules for the game's own buses. |
| `audio-bus-effect-range` | inspect | warning | The room `kiln audiopack -acoustics` fits a reverb bus to decays faster or slower than NSGo Game's reverb can, about 0.6 to 10.7 s, or loses its highs faster than full damping allows. The parameter is clamped to its range. The fix is accepting it, since the sound zones' sends level the reverb to the room's energy, or a `lowPass` after a reverb that is too bright. |
| `acoustics-zone-overlap` | inspect | warning | Two `kiln acoustics -engine nsgo` room zones overlap by more than a doorway margin and send differently, so where both hold the listener the smaller room's send plays. This happens with a room that is not a box, such as an L shape. The fix is a doorway that splits the room into boxes, or accepting the other room's reverb there. |
| `acoustics-send-bus-undefined` | inspect | error | A sound zone sends to a reverb bus that the `-buses` file does not define or gives no reverb. NSGo Game's `SoftwareMixer` then adds the send back unprocessed, so the room's sounds get louder instead of reverberant. The fix is writing the file with `kiln audiopack -buses -acoustics` from the same report, without `-acoustics-room`. |
| `acoustics-rt60-range` | inspect | warning | A room's RT60 is outside what NSGo Game's reverb can fit: its mid band is shorter than about 0.6 s or longer than about 10.7 s, or it loses its highs faster than full damping allows. Its zone's reverb rings differently from the room. The fix is accepting it, since the send still levels the reverb to the room's energy, or a `lowPass` after the reverb on its bus. |
| `level-data-layer-empty` | export | warning | A `kiln export -level nsgo -data-layers` rule matched no level object, so its data layer gets nothing from it; the message names the rule. The fix is the group, ID glob or scene layer the objects really have, or dropping the rule. |
| `level-data-layer-overlap` | export | warning | A `-data-layers` rule put an object, with its subtree, in a second data layer, so it exists only while every one of its layers allows it; the message names the layers. The fix is narrower rules, or a `parent` chain in the scene's own `dataLayers` when one layer should hold the other. |
| `level-partition-cell-objects` | export | warning | A cell of a `-partition` level holds more objects, children included, than its grid's `max`, so loading it costs a frame more than the budget allows; the message names the grid and cell. The fix is a smaller cell size or a higher `max`. |
| `level-partition-cell-budget` | export | warning | The distinct models of a `-partition` level's cell need more estimated GPU memory than `-cell-budget`; the message gives the cell, the bytes and the models. The fix is a smaller cell size, lighter models (`kiln budgetfit`) or a higher budget. |
| `caption-unused` | inspect | warning | A `-captions-table` entry matches no packed sound. The fix is the name or glob, or removing the entry. |
| `matchset-colors-confusable` | inspect | warning | Two `kiln matchset` colours are closer than `-threshold` after NSGo Game's simulation of a colour vision; the message says which vision and whether their silhouettes still tell them apart. The fix is a lighter, darker or bluer colour in `-palette`. |
| `matchset-level-too-hard` | inspect | error | `kiln matchset -level` won fewer of its simulated playthroughs than `-min-win`. The fix is more moves or time, lower targets, or fewer colours or blockers. |
| `matchset-level-too-easy` | inspect | error | `kiln matchset -level` won more of its simulated playthroughs than `-max-win`; the message gives the moves the wins had left. The fix is fewer moves or time, higher targets, or more colours or blockers. |
| `sprite-clip-unplayed` | anim | warning | `kiln sprite` baked a model at rest although it has clips. The fix is `-clip` with the clip to bake. |
| `spriteframes-loop-seam` | inspect | warning | `kiln spriteframes`: the loop's jump from its last frame back to its first changes the picture more than twice as much as the source's own step there, so the loop visibly snaps. The fix is a source that returns to its first pose, other `-min-loop` and `-max-loop` bounds, or `-loop none`. |
| `spriteframes-key-residue` | inspect | warning | `kiln spriteframes`: the pixels within 2 of a frame's edge, partly transparent ones included, that keep the key colour's tint after keying number more than 2% of the edge's pixels, which shows as a fringe. The fix is a higher `-despill`, `-tolerance` or `-softness`, or the exact `-key` colour. |
| `spriteframes-anchor-drift` | inspect | warning | `kiln spriteframes`: the subject's centre of mass still wanders more than a tenth of the cell's width after `-anchor`, or its bounding box moves that far with `-anchor none`, so it jitters in place. |
| `palette-confusable` | inspect | error | Two colours of a `kiln palettecheck` distinct set are closer in CIEDE2000 than its minimum under the visions the message names. The fix is the colour it suggests, which `-fix` writes, or a shape or pattern that tells them apart as well. |
| `palette-low-contrast` | inspect | error | A `kiln palettecheck` contrast pair's WCAG ratio is below its target under the visions the message names. The fix is the foreground it suggests, which `-fix` writes, or another background. |
| `movelist-no-framedata` | lint | warning | A `kiln movelist -framedata` move matches no clip of the frame data report. Set the move's `clip` to the clip it plays, or add hit events to that clip and rerun `kiln framedata`. |
| `movelist-framedata-unused` | lint | warning | A clip of the `kiln movelist -framedata` report is played by no move of the list. Add the move, or set `clip` on the move that plays it. |
| `movelist-shadowed` | lint | warning | A `kiln movelist` move has the same input and timing as an earlier move of at least its priority, so NSGo Game's recognizer always ranks that one first and a game never performs this one. Give it its own input, or a higher priority. |
| `loottable-item-unknown` | lint | error | A `kiln loottable` entry names an item the `-items` inventory catalog does not define. Fix the item ID, or add the item to the catalog. |
| `loottable-weight` | lint | error | A `kiln loottable` table mixes `weight` and `percent` entries, leaves an entry without either, gives a percentage outside (0, 100] or too small for an integer weight, or its percentages do not add up to 100. A `nothing` entry can take up the rest. |
| `loottable-rarity` | lint | error | A `kiln loottable` entry or table names a rarity tier the file does not have, an item has two rarities, or a `rarities` tier is unnamed, repeated or has no `#rrggbb` colour. |
| `loottable-rate-outside` | inspect | warning | An entry's share of picks, an item's drops or quantity per roll, or a pity rule's forced share in `kiln loottable -simulate` lies outside its 95% interval. One check in twenty does so by chance; rerun with another `-seed` or more rolls, and a miss that persists means a weight conversion or a pity rule does not do what the table says. |
| `loottable-pity-limit` | inspect | error | A hard pity rule's target took more picks than `guaranteeAt` in `kiln loottable -simulate`, beyond the one extra pick per other hard rule of the table that forcing the same pick allows. |
| `raceline-narrow` | inspect | warning | `kiln raceline` found stations where the track is no wider than twice `-margin`, so the line keeps to the centreline there. The fix is a wider track, or a margin no larger than the car's half width. |
| `footprint-empty` | inspect | error | `kiln footprint`: no cell is covered by `-coverage` or more of its area, as for a model with no triangles, one thinner than a cell, or one `-height-min` cuts away. The fix is a smaller `-coverage` or `-cell`, or a larger `-height-min`. |
| `footprint-too-large` | inspect | error | `kiln footprint`: the mask would be more than 64 cells across, placement's `MaxMaskSize`. The fix is a larger `-cell`, splitting the model, or checking its scale. |
| `footprint-pivot-outside` | inspect | info | `kiln footprint`: the pivot cell is not covered, so the mask was widened to hold it, as when the model's origin lies off its base. The fix is moving the origin onto the base, or `-pivot center` or `bottom-center`. |
| `footprint-door-enclosed` | inspect | warning | `kiln footprint`: a door's cell has covered cells on every side, so no cell lies in front of it. The fix is moving the door node to the building's outer wall. |
| `rtsmap-start-blocked` | inspect | warning | `kiln rtsmap`: a start location lies in a cell that is not walkable, under an obstacle, on a cliff or off the navigation mesh. The fix is moving the marker onto open ground, or a larger `-obstacle-height` or `-walk-slope` when the cell should be walkable. |
| `rtsmap-steep-step` | export | warning | `kiln rtsmap`: neighbouring walkable cells lie more than one cliff level apart, which the `rts.Map` cannot cross, as it ramps only between neighbouring levels. The fix is a larger `-level-height`, or a smaller `-walk-slope` or `-step` so the rise becomes a cliff. |
| `spritelight-flat-normals` | bake | info | `kiln texspritelight`: fewer than 2% of the sprite's pixels have a normal leaning more than 10°, so 2D lights shade it almost evenly and it looks unlit. The fix is a larger `-bevel` or `-depth`, `-profile pillow`, `-relief`, or a `-height-mask`. |
| `spritelight-green-up` | bake | info | `kiln texspritelight -preview` shaded the green-down normals NSGo Game's `lights2d` decodes, but `-engine` wrote the normal map green up, so `lights2d` would light it from the opposite side vertically. The fix is `-engine nsgo` for NSGo Game. |
| `icon-model-missing` | build | warning | A `kiln icon -catalog` item has no `<id>` model in `-models` and no `-model-map` entry, so it gets no icon. The fix is adding the model or mapping the item to it. |
| `icon-catalog-uri` | build | warning | A `kiln icon -catalog` item's `icon` is not an `asset:` path to a `.png` file inside the game's resources, so its icon is written to `icons/<id>.png`, which the catalog does not name. The fix is an `asset:` `.png` path, or removing the icon so `-rewrite` sets it. |
| `navmesh-empty` | bake | error | `kiln tilemap` or `kiln spritephysics` `-navmesh`: `-nav-radius` leaves no walkable area, since every open space is narrower than twice it. The fix is a smaller radius. |
| `navmesh-islands` | bake | warning | The `-navmesh` walkable area splits into islands no polygon edge joins, so an agent on one never reaches the others; the message gives the largest one's share and where the others lie. The fix is widening the gaps narrower than twice `-nav-radius`, a smaller radius, or off-mesh links in the game. |
| `navmesh-nsgo` | export | warning or info | `kiln navmesh -engine nsgo` wrote something differently from kiln's mesh: an agent height or slope of 0 recorded as a small positive one (warning), degenerate polygons left out (warning), polygons over 12 corners split, or steps as off-mesh links (info). The fix, for a warning, is a positive `-agent-height` or `-max-slope`. |
| `tilemap-chunk-empty` | export | info | `kiln tilemap -chunks`: chunks with no tile on any layer were not written and are left out of the Tiled world, since NSGo Game's chunk stream loads a missing chunk as an empty one; the message counts them and names the first eight. Nothing needs fixing when the area is meant to be empty. |
| `quality-no-preset-fits` | inspect | warning | `kiln budgetfit -quality-config`: a `-profile` platform's fitted model, atlases and emitters exceed its budget even under the low preset, so its device rules start it at low over budget. The fix is fitting the low preset to that profile with `-quality-tiers`, or cutting what no preset scales: the model's draw calls and triangles, or emitters that play at low. |
| `quality-preset-over-budget` | inspect | warning | `kiln budgetfit -quality-config`: a preset exceeds the budget of the profile it was fitted to even at its smallest atlas variant, particle scale and without shadows; the message names the budgets. The fix is a smaller atlas variant, fewer emitters at that level, a smaller model, or a looser profile for the tier. |
| `plan-target-missing` | lint | error | A `kiln plan` item is `picked` or `imported` but its `target` does not exist. The fix is to write the file, or set `status` back to `planned` and run `kiln plan -fulfil`. |
| `plan-placeholder-missing` | lint | error | A `kiln plan` item's `placeholder` does not exist. The fix is to write the placeholder or remove `placeholder`. |
| `plan-kind-mismatch` | lint | error | A `kiln plan` item's `target` does not end as files of its `kind` do, such as a `model` ending in `.png`, or its content starts with another format's signature than its extension's. The fix is the right extension or `kind`, or regenerating the file. |
| `plan-target-unused` | lint | warning | A `kiln plan` item is `imported` but no root `kiln assetgraph` finds reaches its `target`. The fix is to reference it from a scene or resource, or keep it `picked` until one does. |
| `plan-duplicate-target` | lint | error | Two `kiln plan` items share a `target`; the message names the first. The fix is a target of each item's own. |
| `plan-generator-unknown` | lint | error | A `kiln plan` item's `generator` starts with `kiln` but names a command kiln lacks, one that cannot run on its own or a flag the command lacks. The fix is a line `kiln help` accepts. |
| `plan-generator-output` | lint | error or warning | A `kiln plan` item's kiln `generator` sets `-o` to a file other than its `target`, or to a folder other than the target's; a warning when the command has no `-o` and the line does not name the target. The fix is `-o` naming the target, or dropping `-o` so `kiln plan -fulfil` adds it. |
| `plan-fulfil-failed` | build | error | `kiln plan -fulfil` ran an item's generator until its `attempts` reached `1 + maxRetries` and it failed or did not write the target; its `fallbackReason` now says why and later runs skip it. The fix is the generator line or its inputs, then lowering `attempts`. |
| `fur-over-budget` | mesh | warning | `kiln fur`: the base and shells take more triangles than `-budget`, each shell a full copy of the mesh. The fix is fewer `-shells`, a decimated model, or a larger `-budget`. |
| `fur-count-clamped` | mesh | warning | `kiln fur -format nsgo`: `-density` over the model's area asks for more strands than NSGo Game's 200000, so the strand fur is sparser than the shells. The fix is a lower `-density`, or a smaller `-lod-distance` so the shells take over sooner. |
| `fur-unmapped` | mesh | warning | `kiln fur -format nsgo`: NSGo Game's strand fur reads density and length masks other than Kiln does, so `-density-map` and `-length-map` show only on the shells. The fix is `-format glb` for the shells alone, or leaving the masks out so the strands and shells match. |
| `parallax-layer-empty` | render | warning | `kiln parallax`: a layer shows nothing, as when `-split object` puts every object whole into the bands of their centres. The fix is `-split depth`, fewer `-layers` or `-bands` between the objects. |
| `parallax-layer-faster` | render | warning | `kiln parallax`: a layer scrolls faster than a nearer one, since an object drawn whole reaches nearer than its band. The fix is `-split depth` or `-bands` that keep the object apart. |
| `swatch-texture-flattened` | mesh | warning | `kiln swatch`: a material has maps of more than one colour, which its swatch reduces to their averages or leaves out. The fix is `kiln atlas`, which keeps textures. |
| `store-art-rule` | export | warning | A `kiln storeart` asset breaks a rule of its store an image can show: a Steam capsule without the logo, a logo or text on the library hero, a library logo with no logo or an opaque one, alpha on Google Play's feature graphic, or a Steam Community item that is too large, bright or unfaded, an emoticon that does not read at 18 px, a card logo illegible on black or white, or badge levels that look alike. The fix is `-logo` or `-title`, a logo PNG with a transparent background, or a chunkier, brighter `-target`. |
| `store-art-safe-area` | export | warning | A `kiln storeart` asset's logo or subject leaves its safe area, the small capsule's logo does not nearly fill it, or the library logo is neither 1280 wide nor 720 tall. The fix is a logo closer to the asset's shape, or a tighter `-target`. |
| `store-shots-rule` | export | error or warning | A `kiln storeshots` set breaks a store limit, a warning when the default `-targets` leave that store's set out: fewer or more shots than App Store Connect's 1 to 10 per display size or Google Play's 2 to 8 per device type, or a Play file over 8 MB. The fix is another number of frames, leaving the class out of `-targets`, or a calmer background. |
