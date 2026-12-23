package clicore

import (
	"fmt"
	"strings"
)

// Duplicate is a mesh or texture command that does the job of another one, the command agents should run instead. Both stay in the table, since the duplicate may still have a flag the preferred command lacks.
type Duplicate struct {
	// Name is the command that duplicates another.
	Name string
	// Preferred is the command to run instead of Name.
	Preferred string
	// Why says what Preferred does that Name does not and, when Name keeps something of its own, when to use Name: a clause that follows "Prefer kiln <Preferred>: ".
	Why string
}

// Duplicates are the mesh and texture commands that do the job of another, each named once. A preferred command never duplicates another, so following a pointer always ends at the command to run. Two commands of one name and different subjects, such as the bakery interior props of kiln bakery and the shopfront buildings of kiln meshbakery, are not duplicates, nor are the commands that run several operations in one pass (mesh, stack, seam, uv). Two generators of one subject are duplicates when they build the same kind of thing with styles of the same or synonymous names, or the styles of one are a subset of the other's, and the one is merged into the other as values that write the same bytes; generators of one subject that build different things are not duplicates. Every duplicate kiln had has been merged into MergedCommands, so the table is empty until a new one is found.
var Duplicates = []Duplicate{}

// Merged is a command that did the job of another and was removed once that command had all it did; running it, asking for its help or naming it in a pipeline step or plan fails with what to run instead.
type Merged struct {
	// Name is the removed command.
	Name string
	// Into is the command that took over its job.
	Into string
	// How says how to get what Name did from Into: a clause that follows "kiln <Name> was merged into kiln <Into>: ", such as "run it with the same flags".
	How string
}

// MergedCommands are the removed commands, each named once, each merged into a command that still exists.
var MergedCommands = []Merged{
	{"meshtangents", "meshtangent", "run it with the same flags; -angle-weight=false is -weight area"},
	{"meshsubdiv", "subdiv", "run it with the same flags; -mode is -scheme"},
	{"meshremesh", "remesh", "run it with -mode isotropic; -smooth is -relax"},
	{"meshsolidify", "solidify", "run it with the same flags; -fill-rim is -rim, and -thickness defaults to 0.02 instead of 0.05"},
	{"meshscrew", "screw", "run it with the same flags and -preset vase, its default; its bottle and nozzle presets are wine-bottle and ribbed-nozzle"},
	{"mesharray", "array", "-ox, -oy and -oz are -offset x,y,z, -rx, -ry and -rz are -relative x,y,z, -arc is -sweep, -align-tangent is -align, -step-rot-y is -rot-step 0,y,0, -step-scale is -scale-step s,s,s, -cols and -rows are -grid cols,1,rows, and -radius defaults to 0 instead of 2"},
	{"meshbevel", "bevel", "run it with the same flags and -flat-normals for its default flat shading, or with -weighted-normals=false for -smooth-normals; -width defaults to 0.02 instead of 0.05"},
	{"meshwireframe", "wire", "run it with -skip-diagonals=false to keep every edge as it did; -radius is -thickness, -crease is -min-angle and -hubs is -joints, and -boundary-only and -replace keep their names"},
	{"truss", "wire", "run it with -skip-diagonals=false to keep every edge as it did; -radius is -thickness, -feature-angle is -min-angle, -nodes is -joints, -node-scale is -joint-scale and -keep-original is -replace=false"},
	{"meshcap", "cap", "run it with -mode fan for its default; -max-sides is -max-edges, -method is -mode and -flip keeps its name"},
	{"meshcrease", "edgesplit", "run it with -recalc-tangents=false for its default; -preserve-uv-seams=false is -weld-uv-seams, -recompute-tangents is -recalc-tangents and -weight keeps its name"},
	{"csg", "boolean", "pass -tool as the second argument; -op subtract keeps its name, and -op bevel or -bevel-width is kiln bevel with -width, -segments and -angle"},
	{"meshspherize", "cast", "run it with -factor 1 and the same -shape, -radius, -axis, -axes and -center; -recompute-normals is -recalc-normals"},
	{"meshwave", "wave", "run it with -wavelength 1 and the same -mode, -axis and -amplitude; -wave-axis is -dir, -phase P in cycles is -phase 2*pi*P in radians, -falloff is -falloff-radius and -pin-borders is -pin-boundaries"},
	{"meshdisplace", "displace", "run it with -texture for its -map; -pin-borders is -pin-boundaries, -recompute-normals is -recalc-normals, and -channel, -wrap, -strength, -midlevel, -uv-scale and -direction keep their names"},
	{"meshnoise", "displace", "run it with the default -midlevel 0.5; -type is -noise, -axis is -direction, -freq is -scale, -amp A is -strength 2A, and -octaves, -seed, -pin-bottom, -pin-margin and -recalc-normals keep their names, though its noise patterns differ"},
	{"meshrelax", "smooth", "run it with the same -iterations, -factor, -axes and -pin-boundaries; -method is -mode, -method laplacian is -mode laplacian -weight uniform and -recompute-normals is -recalc-normals"},
	{"meshbend", "bend", "run it with -axis x -angle 90; -limit-min A -limit-max B is -limits A,B, -recompute-normals is -recalc-normals, -bend-axis keeps its name but defaults to x rather than z with -axis y, and the arc holds the part below the lower limit still rather than centring on the span"},
	{"meshtaper", "bend", "run it with -mode taper; -curve keeps its name, -limit-min A -limit-max B is -limits A,B, -lock-axis x is -lock-x and -recompute-normals is -recalc-normals"},
	{"meshtwist", "bend", "run it with -mode twist -angle 90, negating -angle with -axis y; -curve ease-in is -curve quadratic, -center=false is -pivot origin, -limit-min A -limit-max B is -limits A,B and -recompute-normals is -recalc-normals"},
	{"meshlattice", "lattice", "run it with -interp linear and the same -preset, -strength and cage flags, adding -strength 1 when it had none; -preset custom is -preset none and -smooth is -interp smooth"},
	{"meshshrinkwrap", "shrinkwrap", "pass its -target or -heightmap file as the second argument; -method is -mode, -method project -axis y is -mode project -axis +y -both-sides, -strength is -blend, its default -recompute-normals is -recalc-normals, -offset defaults to 0.002 rather than 0, and -terrain-size, -terrain-height, -heightmap-res and -preserve-height keep their names"},
	{"uvxform", "uvfix", "uvfix pivots on 0.5,0.5 as it did; -flip-u and -flip-v are a negative -scale factor on that axis, as it flipped around the pivot before scaling, -normalize is a first pass of kiln uvfix -normalize -keep-aspect=false, and -material, -clamp and -recalc-tangents keep their names"},
	{"meshuvtransform", "uvfix", "uvfix pivots on 0.5,0.5 as it did; -scale-u and -scale-v are -scale u,v, -offset-u and -offset-v are -offset u,v, -pivot-u and -pivot-v are -pivot u,v, -flip-u and -flip-v negate that axis's -offset as it flipped after offsetting, -normalize, -margin and -keep-aspect keep their names, and -recompute-tangents is -recalc-tangents, which defaults to true instead of false"},
	{"meshuvproject", "triplanar", "run its box mode with -local -outward and -tile-size 1/scale, as -scale counted tiles per metre; -normalize is -normalize -keep-aspect=false over the whole model instead of each primitive, -recompute-tangents is -recalc-tangents, and its planar, cylindrical and spherical modes are kiln unwrap -mode planar, cylinder or sphere with -axis and -tile-size 1/scale"},
	{"meshlightmap", "lightmapuv", "run it with -resolution 512, its default; -uv-channel is -channel, -pad-pixels is -margin, and -angle keeps its name but must be below 90"},
	{"meshmatassign", "matswap", "add -create to make a material for a model that has none, as it did; -match is -slot, which prefers an exact name before a substring, -double-sided takes true or false, and -rename, -alpha, -alpha-cutoff and the other material flags keep their names"},
	{"vcol", "vcolor", "-mode is -bake, and -mode wind is -r height -g radial -b random and -mode island is -bake random; -channel r is -r with the field, -contrast c is -levels 0.5-0.5/c,0.5+0.5/c, -slope-threshold t with -slope-softness s is -bake slope -levels t,t+s, -bottom-color and -top-color are -ramp, and -radius is -ao-distance, which defaults to unlimited instead of a fifth of the diagonal, with -samples at least 16"},
	{"vtxbake", "vcolor", "-mode is -bake, and -mode pack is -r ao -g curvature -b height -a slope and -mode island is -bake random with -seed; -contrast c is -levels 0.5-0.5/c,0.5+0.5/c, and -radius is -ao-distance, which defaults to unlimited instead of a quarter of the diagonal, with -samples at least 16"},
	{"meshcolorbake", "vcolor", "-mode is -bake and -contrast is -gamma; -color-a and -color-b are -ramp, which it defaulted to #1E293B,#FFFFFF, -mix and -invert keep their names, and -radius is -ao-distance, which defaults to unlimited instead of half the diagonal"},
	{"vtxcolor", "vcolor", "-mode height, radial, slope, noise and checker are -bake with the same name, -axis, -scale and -contrast keep their names and -seed 1 is its default, and -mode solid is -bake solid:<-color-b>; -color-a A -color-b B is -ramp A,B, its default black to white being no -ramp, -power is -gamma and -opacity is -mix, -blend replace, multiply and add keep their names and lerp is replace; -channel r, g, b or a is -r, -g, -b or -a with the field in place of -bake, and -invert comes after -gamma and -contrast instead of before them"},
	{"meshvcolor", "vcolor", "-mode solid is -bake solid:<-color-a>, -mode gradient is -bake height -ramp <-color-a>,<-color-b>, so -ramp '#ffffff,#000000' for its default, with -axis and with -power as -gamma, -mode material-id is -bake material-id and -mode invert is -invert alone; -blend replace is replace at -mix 1, lerp is replace with -mix, multiply and add keep their names, -channels picks channels as -r, -g, -b and -a do with a grey field each, -mode radial is -bake radial, which measures from the -axis line through the centre rather than from the centre point, and vcolor takes hex colours as written where meshvcolor converted them from sRGB"},
	{"normalxfer", "transfer", "-source is -from and -blend is -mix; -mode nearest-vertex is -mapping nearest, -mode radial is kiln normaledit -size 1,1,1 -center bounds and -mode hemisphere is kiln normaledit -mode hemisphere, where -blend is -mix-factor, -center and -up-bias keep their names and triangles whose new normals face away from them are turned, and transfer always recalculates tangents"},
	{"meshdecal", "decal", "-origin is -pos, -width and -height are -size w,h, -roll is -rot, -material is -name and -include-surface=false, its default, is -decal-only; -max-angle defaulted to 80 instead of no limit, and decal conforms a -subdiv grid where it clipped triangles to a box"},
	{"meshlod", "lodgen", "run it with -ratios 1,0.5,0.25,0.12 -pin-boundaries -min-tris 4 for its defaults; -out-dir and -prefix keep their names, -manifest is the lods.json lodgen writes in -out-dir, and lodgen keeps interpolated normals instead of -recompute-normals"},
	{"meshoptimize", "optimize", "run it with -dedup -cache-size 32 -tune-cache for its defaults; -cache, -fetch and -cache-size keep their names"},
	{"meshnavmesh", "navmesh", "pass its -o file as -debug-mesh and run it with -agent-height 0 -min-area 0 -no-merge for its defaults; -y-offset is -debug-lift, -color is -debug-color, -material is -debug-material, and -max-slope, -min-y and -max-y keep their names"},
	{"meshcollider", "hull", "run it with -mode for its -shape, -shape hull being -mode convex, and -axis y for its capsule and cylinder default; -margin, -segments and -axis keep their names, and -name N names the node UCX_N_00 rather than N"},
	{"collider", "hull", "run it with -mode box for its default -shape aabb, -mode obb for obb and -mode boxes -max-boxes 8 for multi-box; -json-out is -manifest, -margin and -segments keep their names, and hull always writes the collider GLB"},
	{"meshcage", "cage", "run it with -offset 0.02 for its default -push; -push is -offset, -margin is -padding, -smooth-passes is -smooth, -max-push is -max-offset, -high and -relative keep their names, and cage always writes smooth extrusion normals in place of -recompute-normals"},
	{"outline3d", "meshoutline", "run it with -thickness 0.015 -color '#111114' -material outline_hull for its defaults; -thickness, -color, -shell-only and -weld-tol keep their names"},
	{"meshvoxel", "voxelize", "run it with -keep-materials -resolution 16 for its defaults; -resolution, -voxel-size, -solid and -bevel keep their names, and -keep-materials=false is voxelize's own sampled colours, without -bevel"},
	{"meshscatter", "scatter", "pass -surface as the argument and -prop as -instance, adding -count 32 -scale-range 0.8,1.2 for its defaults; -min-y and -max-y are -min-height and -max-height, -align-normal is -normal-align, -random-yaw is -yaw-random, -scale-min A -scale-max B is -scale-range A,B, and -sink S, which moved along the surface normal, is -sink -S along the instance's up axis"},
	{"meshpipe", "curve", "run it with -radius 0.1 -segments 8 -color '#7a8490' -metallic 0.35 -roughness 0.45 -material pipe for its defaults, adding -preset l-bend when it had no -points; -preset keeps its name, -sides is -profile-segments, -steps is -segments, -smooth=false is -spline polyline, -cap is -caps, -uv-tile-v is -uv-scale and -end-radius E is -taper E/R for -radius R"},
	{"meshmirror", "mirror", "-axes is -axis, which takes several axes such as xz, and -plane is -plane-offset; -clip -merge-threshold d is -weld-tol d, which also welds the seam, and without -clip pass -weld-tol -1; -flip-u and -flip-v keep their names, -recompute-normals is -recalc-normals, and -world mirrors in world space as meshmirror did"},
	{"meshsymmetry", "mirror", "run mirror -bisect: -direction +x-to--x is -axis x -side + and -x-to-+x is -side -, -offset is -plane-offset, -weld is -weld-tol, -mirror-uv is -flip-u, -shift-uv is -uv-offset-u, -recompute-normals is -recalc-normals, and -world cuts and mirrors in world space as meshsymmetry did"},
	{"symmetrize", "mirror", "run mirror -bisect -recalc-tangents: -dir x-to-neg-x is -axis x -side + and neg-x-to-x is -side -, -offset is -plane-offset, -weld-tol keeps its name, -mirror-uv is -flip-u, and -world cuts and mirrors in world space as symmetrize did"},
	{"meshslice", "bisect", "-axis is -plane, -cap is -fill, -keep above, meshslice's default, is -keep outer and below is -keep inner, -normal, -offset and -gap keep their names and -recompute-normals is -recalc-normals; bisect also recomputes tangents unless -recalc-tangents=false"},
	{"meshcut", "bisect", "-axis is -plane, -offset f with the default -relative is -ratio f and with -relative=false is -offset f, so meshcut's default cut is -ratio 0.5 -keep both; -keep pos is -keep outer and neg is inner, -cap is -fill, and -normal and -gap keep their names"},
	{"meshsplit", "split", "-mode is -by, where submesh is primitive, and -out-dir, -prefix, -recenter and -min-tris keep their names; split also writes a manifest.json"},
	{"meshmerge", "merge", "-batch-by-material=false is -merge-by-material=false, -recenter is -ground -center, -spacing d is -layout row -spacing d, which also grounds each input and centres it on Z, -dedup-verts keeps its name and -recompute-normals is -recalc-normals"},
	{"meshweld", "weld", "meshweld's defaults are weld -weld-tol 0.001 -normal-deg 180 -recalc-tangents=false; -distance is -weld-tol, -uv-threshold is -uv-tol, -respect-uvs=false is -ignore-uv, -respect-normals -normal-angle a is -normal-deg a, -drop-degenerates=false is -keep-degenerates, -recompute-normals is -recalc-normals, and -mode keeps its name"},
	{"meshrepair", "meshclean", "meshrepair's defaults are meshclean -normal-angle 180 -fix-normals -drop-empty=false -strip-unused-materials=false; -preserve-uv-seams=false is -ignore-seams, -area-eps is -min-area, -drop-degenerate is -remove-degenerate, -drop-duplicate-tris is -remove-duplicates, -compact-unused is -remove-loose, and -weld, -fix-winding and -fix-normals keep their names"},
	{"explode", "meshexplode", "explode's defaults are meshexplode -proportional; -by islands is -group loose and primitives is -group submesh, -factor f is -distance f with -proportional, -axis radial is -mode radial and x, y or z is -mode axis -axis x, y or z, -uniform drops -proportional and sets -distance to the push in metres, and -weld-tol keeps its name"},
	{"meshscale", "meshtransform", "run it with the same -scale and -pivot; -unit is -units, and -sx, -sy and -sz are -scale sx,sy,sz with the -scale factor on any axis they leave out"},
	{"meshrot", "meshtransform", "run it with the same -pivot; -preset is -axis-convert, which takes the same presets and applies them before the Euler angles as it did, and -rx, -ry and -rz are -rotate rx,ry,rz"},
	{"meshpivot", "pivot", "-preset is -origin, except that its front-bottom (the +Z side) is -origin back-bottom and its back-bottom is -origin front-bottom; -preset custom -x X -y Y -z Z is -origin cursor -cursor X,Y,Z, -preset center -centroid is -origin centroid, which weighs faces by area instead of averaging vertices, and -offset-x, -offset-y and -offset-z are -offset x,y,z"},
	{"meshcenter", "pivot", "run it with -origin-y bottom for its default -anchor; -anchor is -origin-y, -mode bounds, centroid and keep are -origin center, centroid and keep, the centroid weighs faces by area instead of averaging vertices, -fit-size and -fit-axis keep their names, and -offset-x, -offset-y and -offset-z are -offset x,y,z"},
	{"meshskincheck", "rigcheck", "run it with -strict to fail on errors as it did; -max-joints N is -max-bones N, which defaults to 128 instead of no limit, -tolerance keeps its name, a model without a skin always fails as with -require-skin, and weight defects always fail, as -strict-weights=false no longer lets them pass"},
	{"skinprune", "meshskinfix", "-threshold is -prune, which defaults to 0.001 instead of 0.01 and is at most 0.5, and -max-influences, -quantize and -weight-format keep their names"},
	{"texquant", "texquantize", "run it with the same flags, as it was only renamed"},
	{"texposter", "texquantize", "run it with -palette levels -strength 0.35 for its defaults; -palette custom -colors L is -palette L, -dither-strength is -strength, -alpha-cut c is -binary-alpha -alpha-threshold 255*c, and -levels, -pixel-size, -dither and its palettes keep their names, though colors match by texquantize's weighted RGB distance and ordered dither on a palette spreads by its size"},
	{"texdither", "texquantize", "run it with -palette levels -levels 4 -dither floyd -serpentine for its defaults; -method is -dither, where floyd-steinberg is floyd, -palette uniform is -palette levels, and -levels, -strength, -serpentine, -alpha-dither and its other palettes keep their names, though colors match by texquantize's weighted RGB distance"},
	{"texsplat", "splat", "pass the heightmap as -heightmap and keep -o; -preset is -biome, -strength is -height-scale, -wrap and -seed keep their names, -noise keeps its name but defaults to 0.15, -sand-height, -snow-height and -rock-slope become the altitude and slope ranges of -rules, such as -rules rock=0-1:0.35-1,grass=0.25-0.72:0-0.35,sand=0-0.25:0-0.35,snow=0.72-1:0-0.35 for its R, G, B and A, and -blend has no equivalent; splat orders each biome's layers its own way, alpine being meadow, cliff_rock, scree and snow, and blends them by height, so its maps differ"},
	{"texsplatmap", "splat", "pass -in as -heightmap and -out as -o; -height-scale, -noise, -seed and -wrap keep their names, -noise defaulting to 0.15 and -seed to 42, -sand-max, -snow-min and -rock-slope become the ranges of -rules, such as -rules sand=0-0.25:0-0.38,grass=0.25-0.78:0-0.38,rock=0-1:0.38-1,snow=0.78-1:0-0.38 for its defaults, and -blend has no equivalent; splat blends layers by height, so its maps differ"},
	{"texseam", "texseamless", "run it with the same flags, as it was only renamed"},
	{"texwrap", "texseamless", "run it with the same argument and -o; -feather is -overlap, which takes 0.05 to 0.5, -mode offset, -shift-x, -shift-y, -px-x and -px-y keep their names, -unroll=false is -center-seam, and -mode mirror -expand is -mode mirror -double-size; texseamless's blend weights differ slightly and it also writes JPEG"},
	{"texrough", "texroughness", "run it with the same flags, as it was only renamed"},
	{"texbrick", "gen tex brickwall", "run it with -bond node, which takes its flags and, when they are unset, its defaults; -size N is -width N -height N, -color-1 and -color-2 are -color1 and -color2, and -mode, -cols, -rows, -offset, -offset-freq, -squash, -squash-freq, -mortar, -mortar-smooth, -bias, -mortar-color, -wear and -seed keep their names"},
	{"texcobble", "gen tex cobblestone", "run it with -preset granite, its default, or another of its presets, which take its patterns cobble, flagstone, sett and ashlar and, when unset, its defaults; -mortar is -gap, and -pattern, -scale, -moss, -heightmap, -width, -height and -seed keep their names"},
	{"texcobblewet", "gen tex cobblestreet", "run it with -style rain, its default, or -style puddle or mossy, which keep its size and repeat ranges; -o, -size, -repeat, -tint, -wear and -seed keep their names, and the report's output is the albedo path instead of the directory"},
	{"textile", "gen tex ceramic", "run it with -preset white-subway, its default, or another of its presets, which take its layouts subway, square, hex, checker and moroccan as -pattern and, when unset, its defaults; -tile-color is -color1, and -pattern, -cols, -rows, -grout, -bevel, -variation, -grout-color, -heightmap, -width, -height and -seed keep their names"},
	{"texworley", "gen tex voronoi", "-out is -o, -mode is -feature with f2-f1 as crackle and edge as distance-to-edge, -cells is -scale, -jitter is -randomness, and -width, -height, -metric, -octaves, -smoothness, -invert and -seed keep their names; add -normalize for its stretch to the full range, and the size defaults to 512 instead of 256, so its cell patterns differ"},
	{"texwaternormal", "gen tex water", "run it with -preset ocean -width 256 -height 256 for its defaults, as the water size defaults to 512; -size N is -width N -height N, -flip-y is -directx, and -preset, -waves, -strength, -wind-angle, -phase and -seed keep their names and defaults, so its normal maps are identical"},
	{"meshgoalpost", "gen mesh soccer", "-style soccer is kiln gen mesh soccer, whose default regulation preset is a full-size goal, -style football is kiln gen mesh football -preset goalpost and -style hockey is kiln gen mesh hockey -preset goal; each sport's generator builds its own goal, so the models are not the same as before"},
	{"texfoliage", "gen tex foliagecard", "run it with -season summer for its defaults; -type is -kind, -alpha-mask is -mode mask, and -season, -density, -width, -height and -seed keep their names and defaults, so its cards are identical"},
	{"texradial", "gen tex spark", "run it with -shape glow for its default; -shape ring is -shape glow-ring while glow, starburst, vortex and halo keep their names, -inner is -core-color, -outer is -color, -rays is -arms, -alpha=false is -opaque-bg, and -width, -height, -falloff, -radius, -thickness, -twist, -noise and -seed keep their names and defaults, so its sprites are identical"},
	{"texcircuit", "gen tex circuitry", "run it with -preset pcb-green for its default; -bg, -trace and -pad are -bg-color, -trace-color and -pad-color, -heightmap is -mode height, and -width, -height, -grid, -density, -trace-width, -chips, -glow and -seed keep their names and defaults, so its textures are identical"},
	{"texcircuitboard", "gen tex circuitgold", "run it with -style motherboard for its default; -style cyber is -style cyberboard while vintage keeps its name, and -o, -size, -repeat, -tint, -wear and -seed keep their names and defaults, so its maps and their file names are identical"},
	{"trimtex", "trimpack", "-theme is -style, whose weathered styles scifi-panel, medieval-stone, industrial-metal, ornate-wood and cyber-trim are its five themes, and -size defaults to 1024 instead of 512 and is at most 2048 for them; -wear, -directx, -seed and -out-dir keep their names, -wear is refused by the plain styles, height.png is 16-bit unless -bit-depth 8, and trimsheet.json lists the bands as strips, with v0 and v1 for vMin and vMax and each band's material as its description, beside the trimsheet.trim.yaml kiln trim map -sheet reads"},
	{"diff", "texdiff", "run it with -tolerance 0 -compare-alpha for its defaults, as diff compared every channel including alpha with no tolerance; -threshold is -tolerance, -fail-on-diff keeps its name, -o writes its labelled A | B | DIFF image with -visual panel rather than texdiff's default heatmap, and the bounding box of the changed pixels is diffBBox in the -json report"},
	{"texchan", "texchannel", "run it with the same flags, as it was only renamed"},
	{"texinvert", "texchannel", "run it with -invert-channels rgb for its default; -channels is -invert-channels, -preset normal-y is -invert-channels g or -flip-y, rough-to-gloss, gloss-to-rough and rgb are -invert-channels rgb, alpha is -invert-channels a and rgba is -invert-channels rgba, -swizzle and -linear keep their names, -invert-channels names output channels where -channels named source channels under a -swizzle, and -renormalize-normal is -renormalize, which normalizes a normal pointing below the surface instead of rebuilding its Z"},
	{"texcurv", "texcurvature", "run it with the same flags, as it was only renamed"},
	{"texflowmap", "gen tex flow", "pass -out as -o and run it with -size 256 for its default; -encode-speed is -blue-speed, -scale is rounded to a whole number, -mode swirl is -mode vortex -spiral 0.23 -turbulence 0, radial is -mode radial -turbulence 0, -flip-y is -directx, and -mode, -octaves, -strength, -angle, -turbulence and -seed keep their names, though texflow's curl, swirl and wave patterns differ"},
	{"texblur2d", "texblur", "run it with -premultiply -preserve-alpha=false -radius 3 for its defaults, passing the input as the argument and -out as -o; -mode motion is -mode directional with half its -radius and the same -samples, -mode zoom and spin, -samples, -strength, -center-x, -center-y, -angle, -iterations and -wrap keep their names"},
	{"texbilateral", "texblur", "run it with -mode bilateral -radius 3 -sigma-space 2 -wrap for its defaults; -radius is the window's half-width once -sigma-space is set, -sigma-space, -iterations and -preserve-alpha keep their names, and -sigma-color s is about -sigma-color s/1.73, as texblur averages the colour distance over the three channels"},
	{"texsharpen", "texblur", "run it with -mode unsharp -wrap for its defaults; -mode highpass and laplacian, -amount, -luma-only and -threshold keep their names, though the threshold compares luma detail instead of each channel's, and -radius R is -radius R/2, the Gaussian sigma, instead of the window"},
	{"texpad", "dilate", "pass -in as the argument and -out as -o, adding -keep-alpha=false for its default -preserve-alpha=false; -pixels is -margin, -mode dilate is -method diffusion, which weighs diagonal neighbours 0.7071, -mode voronoi is -method nearest, and -alpha-threshold and -wrap keep their names"},
	{"texbleed", "dilate", "run it with -margin 0 for its default -radius 0, which floods the whole gutter; -radius is -margin, -alpha-cutoff is -alpha-threshold, -preserve-alpha is -keep-alpha and -tile is -wrap"},
	{"mipchain", "texmip", "pass the input as -in and add -wrap=false -manifest DIR/mipchain.json for its clamped borders and manifest; -colorspace srgb is the default, linear is -srgb=false and normal is -normal-map, -alpha-cutoff is -alpha-cutout, -out-dir, -filter, -min-size, -max-levels and -strip keep their names, levels are named mip_0.png rather than mip_00.png, and the manifest is texmip's report"},
	{"animspeedscale", "animspeed", "run it with the same -speed, -duration, -clip and -reverse; -rebase-zero is -zero-start, which animspeed turns on by default, and -zero-start=false scales from the clip's first key where animspeedscale scaled from 0, the same for a clip that starts at 0, and -duration now excludes -speed instead of overriding it"},
	{"animresamp", "animbake", "run it with the same flags; -rot-tol-deg is -rot-tol, -simplify=false is kiln animresample -fps, and animbake collapses a constant track to one key unless -strip-static=false keeps its two end keys as animresamp did"},
	{"animdedup", "animbake", "-pos-tol 0.0001 -rot-tol 0.05 -scale-tol 0.0001 -weight-tol 0.0001 matches its defaults, -drop-static is -drop-rest and -channels keeps its name"},
	{"animdecimate", "animbake", "run it with the same flags; -rot-tol-deg is -rot-tol and -weight-tol defaults to 0.002 instead of 0.001, -error-space, -shell, -tol and -bone-tol keep their names, -error-space object always prints the per-clip report -report asked for, animbake collapses a constant track to one key unless -strip-static=false, which was animdecimate's default without -collapse-constant, and in -error-space local it samples CUBICSPLINE tracks as LINEAR"},
	{"animmirrorx", "animmirror", "run it with the same -clip, -suffix and -swap-lr; -rename is -name and -append keeps its name, and it mirrored across X, animmirror's default -axis x"},
	{"animrootmotion", "rootmotion", "-in-place, its default, is -mode inplace, rootmotion's default, and -in-place=false is -mode curve; -root-node is -root-bone, -axes xyz is -lock-y, -axes x is -lock-xz=false -lock-x and -axes z is -lock-xz=false -lock-z, it took every clip, as rootmotion does without -clip, -o defaults to <stem>.inplace.glb, the root is found from the rig's bone map before the highest animated node, and -curve writes rootmotion's curve manifest"},
	{"animinfo", "animstat", "run it with the same -clip, -require-clips, -max-duration and -require-loop; -max-keyframes, a total over the clips, is -max-total-keyframes, as animstat's -max-keyframes limits each clip, -require-loop holds translation to -loop-pos-tol (0.001 m) and rotation to -loop-rot-tol (1 degree) where animinfo held every channel to 0.001, and the JSON names its fields startSec, endSec, durationSec and estimatedFPS instead of startTime, endTime, duration and estimatedFps"},
	{"animcrop", "animtrim", "run it with the same -start, -end, -clip and -drop-others; -rename is -name, -rebase-zero=false is -keep-offset, and -start or -end turns off animtrim's automatic dead-air trim, so the crop is exact as before"},
	{"animphase", "animoffset", "run it with -clip 0 for its default clip, as animoffset takes every clip; -phase, -shift-sec and -fps keep their names, and -variants N is -count N -append, whose clips are named <clip>_p1 to <clip>_pN instead of <clip>_p0 to <clip>_p(N-1)"},
	{"animloopfix", "animloop", "animloop takes every clip without -clip, as it did; -mode tail, symmetric and snap keep their names next to animloop's default -mode offset, -blend is -blend-pct, which defaults to 0.2 instead of 0.15 and is at least 0.05, and -keep-root-translation and -root-node keep their names"},
	{"posebake", "pose", "run kiln pose bake with the same flags; -fps takes whole frames per second and defaults to 12 instead of 30, so -frame N needs -fps 30 for the same pose, -frame wins over -time instead of excluding it, -o defaults to <stem>.static.glb, and the JSON puts the report under bake"},
	{"animdrop", "animcopy", "-keep is -clips, -drop is -exclude and -all is -exclude '*', which take names, 0-based indices and globs, -drop-empty keeps its name, -clips writes clips in the order it lists them, and the report counts clips instead of bytes and accessors"},
	{"animextract", "animfilter", "-mask a,b is -include '*a*,*b*' and -invert-mask is -exclude with the same patterns, -channels is -paths, which also takes all, -rename is -name, -clip alone is -clip with -drop-others, -zero-start and -strip-meshes keep their names, and a clip left without channels fails unless -allow-empty keeps it empty, where animextract dropped it"},
	{"deform", "bend", "-op bend, taper and twist are -mode bend, taper and twist with the same -axis and -limits, taper's -factor f being -factor -f, so its default is -factor -0.5, and twist needing -angle 90 for its default; -op inflate is kiln meshinflate -even=false -recompute-normals -amount f for its -factor f, which defaulted to 0.1; -op spherify is kiln cast -factor 1 with the same -factor and -radius, though cast's automatic -radius is the mean vertex distance instead of the bounding-sphere radius; -op wave is kiln wave -mode linear -dir <axis> -axis y (x for -axis y) -amplitude 0.1 -wavelength 1/f for its -frequency f, -phase -p for its -phase p and -origin at the mesh's lowest point along the axis; -op noise is kiln displace -strength 2a -scale f for its -amplitude a and -frequency f, though its noise pattern differs; all of them take -limits, the four other commands with -limit-axis for -axis, and -keep-grounded, -crease-angle is -hard-angle, which defaults to 60 instead of 45 and which meshinflate lacks, as it smooths every edge, and -o defaults to out/<name>-<command>.glb instead of out/<name>-<op>.glb, except that meshinflate requires it"},
	{"meshshear", "bend", "run it with -mode shear -pivot min for its default; -axis, -shear-axis and -factor keep their names, -angle, when set, replaces -factor with its tangent as a non-zero -angle did, -pivot center and origin keep their names, -limit-min A -limit-max B is -limits A,B, -recompute-normals is -recalc-normals, which keeps edges sharper than -hard-angle (60 degrees) creased where meshshear smoothed every edge, and -o defaults to out/<name>-bend.glb instead of being required"},
	{"heightmap", "gen mesh grid", "pass the heightmap as -heightmap and run it with -width 20 -depth 20 -height-scale 5 -segs-x 64 -segs-z 64 for its defaults; -height is -height-scale, -resolution N is -segs-x N -segs-z N, -smooth, -invert, -solid-base, -albedo, -color and -roughness keep their names, -skirt keeps its name but drops to a flat foot -skirt below -base-y instead of hanging -skirt under each edge vertex, its colour defaults to #889977 instead of #a8a298 and its material is named terrain instead of heightmap_terrain, and the grid's normals and triangle diagonals differ slightly"},
	{"meshuvpack", "uv", "run kiln uv -pack with the same -o; -uv-channel 1 is -channel 1, which packs TEXCOORD_1 alone, -copy-from-uv0 is -copy-uv 0:1, which copies UV0 over UV1 on every part instead of only where it is missing, -normalize-scale=false is -keep-scale and -rotate=false is -no-rotate, and -margin m in UV units is -margin m times -uv-size in pixels, so its default 0.01 is -margin 10 at the default -uv-size 1024 where uv defaults to 4; uv packs by a skyline at the densest fit and turns each island to its smallest bounding rectangle, so its layout differs"},
	{"meshwall", "arch", "-style solid, doorway, window, archway and corner are -piece wall, wall-door, wall-window, archway and corner, -width is -grid, -color is -wall-color, -opening-width and -opening-height are -door-width and -door-height for a doorway or archway and -window-width and -window-height for a window, and -height, -thickness, -sill-height, -trim-color and -uv-scale keep their names; add -no-trim for its default, as arch adds trim unless told not to, and -grid 4 -thickness 0.3 -sill-height 1 for its other defaults, as arch defaults to a 2 m grid, 0.25 m walls and a 0.9 m sill, with 1 m openings where it opened 1.2 m doors and 1.4 m windows"},
	{"topo", "subdiv", "-op subdivide is kiln subdiv -scheme simple -recalc-normals=false and -op poke is -scheme poke -recalc-normals=false, with -levels and -poke-offset keeping their names, though subdiv leaves hidden parts and LODs as they are; -op flat is kiln meshnormal -mode flat, -op smooth is kiln meshnormal -mode weighted -weight-power 1 and -op flip is kiln meshflip -mode flip, which need -o and read and write .glb only; tangents are always recalculated, as -recalc-tangents=false has no equivalent"},
	{"meshnormalize", "meshclean", "meshnormalize's defaults are meshclean -fix-nan -fix-normals -fix-tangents -weld-tol 0 -remove-duplicates=false -remove-loose=false -fix-winding=false -strip-unused-materials=false -drop-empty=false; -fix-nan, -fix-normals and -fix-tangents keep their names, -drop-degenerates is -remove-degenerate, -area-eps is -min-area, -normalize-weights is kiln meshskinfix -prune 0 and -clamp-uvs is kiln uvfix -clamp"},
	{"fracture", "destruct", "run it with -out-dir DIR -format EXT for -o DIR/NAME.EXT, as the shards go to fractured.EXT next to intact.EXT and destruct.json; -pieces is -chunks, which defaults to 12 instead of 8, -impact-bias is -radial-bias and -explode is -explode-preview, which spreads the chunks from -impact or the centre of mass instead of the mesh centre; -seed, -impact, -margin, -repair, -inner-color and -fbx-smoothing keep their names, but -inner-color defaults to the -material preset's (wood) instead of #c4b9a8, the outer faces take the preset's colour instead of grey, -density defaults to the preset's 650 kg/m^3 instead of 1000, the cut faces' material is destruct_inner instead of fracture_inner, and the JSON is destruct's"},
	{"clothbake", "clothsim", "run it with -animate, which -format vat and abc, -simbones and -body turn on by themselves, and with -pin auto -wind 2,0,0 -warmup 24 for its defaults, as clothsim defaults to -pin top for an input mesh, no wind and no warm-up; -format morph is -format glb, -format vat writes kiln vat's soft bundle (textures, mesh.glb and vat.json) into -out-dir instead of vat_pos.png, vat_norm.png and clothbake.json, -damping takes [0.01, 0.5] instead of [0, 0.99], and -frames, -fps, -turbulence, -stiffness, -gravity, -seed, -loop, -o, -simbones, -body, -clip, -pin-joint and -thickness keep their names and defaults; clothsim's solver moves the cloth differently, so the frames differ"},
	{"meshuvcopy", "uvfix", "-mode copy -from a -to b is -copy-uv a:b, so its default is -copy-uv 0:1, -mode swap is -swap-uv=a:b and -mode move is -move-uv a:b, -only-missing and -match keep their names and -o is still required; they edit only the .glb's TEXCOORD attributes as meshuvcopy did, except -copy-uv 0:1 and -swap-uv without -only-missing or -match, which rewrite the model with TEXCOORD_0's tangents recomputed as uvfix's transforms do"},
	{"preflight", "check", "run kiln check -budget <profile> on the model, -budget nsgo for preflight's default -profile: it reports each failed check as an error and each warning as a warning, with the score out of 100 as budgetScore, and its limits come from the same platform table; -fix -o <fixed.glb> repairs and writes the model as preflight -fix did, and needs -o"},
	{"glbbudget", "check", "run kiln check -budget <profile>, -budget web for glbbudget's default -profile, with the same -max-tris, -max-draw-calls, -max-materials, -max-influences, -max-file-mb and -max-vram-mb, -max-tex-dim as -max-texture-size and -max-bones as -max-skin-joints, which counts each skin's joints as glbbudget did, where check's -max-bones counts the whole rig; it exits 1 on any limit exceeded, as -strict did, and -budget also caps vertices, requires UVs and runs the platform's game-readiness checks"},
	{"texresize", "glbopt", "run kiln glbopt -textures-only -max-texture 1024 for its defaults; -max-size is -max-texture, -format is -texture-format, -pow2 keeps its name and -jpeg-quality keeps its name but defaults to 90 rather than 85, and -json reports the images under textures; glbopt resizes with Catmull-Rom rather than a box filter, so resized maps differ, and -texture-format jpeg keeps normal maps PNG"},
	{"heightbake", "texheightbake", "run it with the same flags, as it was only renamed; it writes the same normal.png, ao.png, curvature.png and heightbake.json"},
	{"vfxtrail", "vfx", "run it with the same -type, as slash-arc, spin-vortex, thrust-cone, projectile-ribbon, claw-swipe and shockwave-ring are vfx types; -angle is -arc-deg and -twist is -twist-deg, which keep the trail types' defaults when unset, and -inner-radius, -outer-radius, -tilt, -turns, -height, -blades, -points, -segments, -head-color, -tail-color, -emissive, -with-texture and -seed keep their names"},
	{"meshambulancevan", "gen mesh ambulance", "run it with -preset modular, its default, or with -preset euro or field for its other styles, each with its own defaults for the flags left unset; -style is -preset, -depth is -length, and -width, -height, -open, -lit and -seed keep their names"},
	{"meshatv", "gen mesh quadbike", "run it with -preset ranch for its default utility style, -preset motocross for sport and -preset tactical for tactical, each with its own defaults for the flags left unset; -style is -preset, -depth is -length, -steer is -steer-angle, and -width, -height, -lit and -seed keep their names"},
	{"meshfireengine", "gen mesh firetruck", "run it with -preset turntable for its default ladder style, -preset deck-gun for pumper and -preset crash for crash, each with its own defaults for the flags left unset; -style is -preset, -depth is -length, -elev is -ladder-angle, and -width, -height, -lit and -seed keep their names"},
	{"meshgarbagetruck", "gen mesh garbage", "run it with -preset rear-compactor for its default rearloader style, -preset front-dumpster for frontloader and -preset sideloader for sideloader, each with its own defaults for the flags left unset; -style is -preset, -depth is -length, and -width, -height, -active, -lit and -seed keep their names"},
	{"meshforklifttruck", "gen mesh forklift", "run it with -preset counterbalance for its default warehouse style, -preset high-bay for reach and -preset telehandler for telehandler, each with its own defaults for the flags left unset; -style is -preset, -depth is -length, and -width, -height, -lift, -pallet, -lit and -seed keep their names"},
	{"meshforkliftprop", "gen mesh forklift", "run it with -preset electric for its default warehouse style, -preset yard for yard and -preset scifi for scifi, each with its own defaults for the flags left unset; -style is -preset, and -width, -length, -height, -lift, -material, -lit and -seed keep their names"},
	{"meshdronequad", "gen mesh drone", "run it with -style cinema, its default, or with -style recon or cargo, whose names it kept; -spin is -rotor-angle, -lit is -glow, and -width, -depth, -height and -seed keep their names and defaults"},
	{"meshgliderplane", "gen mesh glider", "run it with -preset competition for its default sailplane style, -preset vintage for vintage and -preset trike for trike, each with its own defaults for the flags left unset; -style is -preset, -width is -wingspan, -depth is -length, and -height, -bank and -seed keep their names"},
	{"meshgondola", "gen mesh gondolalift", "run it with -style red-alpine for its default alpine preset or -style tramway, vintage or scifi for those cable cars, and run kiln gen mesh gondolaboat -style venetian for its Venetian canal boat, each with its own defaults for the flags left unset; -preset is -style, on gondolalift -length is -width and -width is -depth while -height is still the cabin's height without the hanger, on gondolaboat -length is -depth, and -hanger-height, -cable-length, -seats, -segments, the color flags and -seed keep their names, though gondolaboat drops -hanger-height and -cable-length, which venetian never read"},
	{"meshtractorfarm", "gen mesh tractor", "run it with -preset modern, its default, -preset open-station for vintage and -preset prairie for articulated, each with its own defaults for the flags left unset; -style is -preset, -depth is -length, and -width, -height, -steer, -lit and -seed keep their names"},
	{"meshcanoecraft", "gen mesh canoe", "run it with -preset wilderness-birchbark, its default, or wilderness-cedar or wilderness-aluminum for -style cedar and aluminum; -width is -beam, -depth is -length and -height is -depth, which keep its ranges and defaults with these presets, -paddles=false is -paddles 0 and -paddles=true is -paddles 2, and -seed keeps its name"},
}

// MergedInto returns the entry of MergedCommands for the command name, if name was merged into another command.
func MergedInto(name string) (Merged, bool) {
	for _, m := range MergedCommands {
		if m.Name == name {
			return m, true
		}
	}
	return Merged{}, false
}

// MergedMessage says that the command name was merged into another and how to run that one instead, or returns "" when name was not merged.
func MergedMessage(name string) string {
	m, ok := MergedInto(name)
	if !ok {
		return ""
	}
	return fmt.Sprintf("kiln %s was merged into kiln %s: %s", m.Name, m.Into, m.How)
}

// DuplicateOf returns the entry of Duplicates for the command name, if name duplicates another command.
func DuplicateOf(name string) (Duplicate, bool) {
	for _, d := range Duplicates {
		if d.Name == name {
			return d, true
		}
	}
	return Duplicate{}, false
}

// DuplicatedBy returns, in the order of Duplicates, the commands that duplicate the command name, which is preferred over all of them.
func DuplicatedBy(name string) []string {
	var names []string
	for _, d := range Duplicates {
		if d.Preferred == name {
			names = append(names, d.Name)
		}
	}
	return names
}

// PreferenceNote returns the paragraph kiln help shows after the summary of the command name: which command to run instead, or which commands it is preferred over; "" for a command of neither kind.
func PreferenceNote(name string) string {
	if d, ok := DuplicateOf(name); ok {
		return fmt.Sprintf("Prefer kiln %s: %s.", d.Preferred, d.Why)
	}
	if names := DuplicatedBy(name); len(names) > 0 {
		return "Preferred over " + JoinCommands(names, "kiln ", "") + "."
	}
	return ""
}

// PreferenceHint returns what the kiln help listing adds after the summary of the command name: the command to run instead, or "" when name duplicates none.
func PreferenceHint(name string) string {
	if d, ok := DuplicateOf(name); ok {
		return " (prefer kiln " + d.Preferred + ")"
	}
	return ""
}

// JoinCommands joins names as an English list, each between before and after, such as "kiln a, kiln b and kiln c".
func JoinCommands(names []string, before, after string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = before + n + after
	}
	if len(quoted) == 1 {
		return quoted[0]
	}
	return strings.Join(quoted[:len(quoted)-1], ", ") + " and " + quoted[len(quoted)-1]
}
