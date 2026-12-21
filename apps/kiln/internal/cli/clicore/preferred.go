package clicore

import (
	"fmt"
	"strings"
)

// Duplicate is a mesh command that does the job of another one, the command agents should run instead. Both stay in the table, since the duplicate may still have a flag the preferred command lacks.
type Duplicate struct {
	// Name is the command that duplicates another.
	Name string
	// Preferred is the command to run instead of Name.
	Preferred string
	// Why says what Preferred does that Name does not and, when Name keeps something of its own, when to use Name: a clause that follows "Prefer kiln <Preferred>: ".
	Why string
}

// Duplicates are the mesh commands that do the job of another, each named once. A preferred command never duplicates another, so following a pointer always ends at the command to run. Two commands of one name and different subjects, such as the bakery interior props of kiln bakery and the shopfront buildings of kiln meshbakery, are not duplicates, nor are the commands that run several operations in one pass (mesh, stack, deform, topo, seam, uv). The table covers operations on a model, not generators: two generators of one subject, such as kiln stairs and kiln meshstairs or kiln terrain and kiln meshterrain, build different styles with different options, so neither does the job of the other. Image commands are out of scope too: kiln diff and kiln texdiff both compare two images, but neither is a mesh command.
var Duplicates = []Duplicate{
	{"meshsubdiv", "subdiv", "it adds Catmull-Clark, crease angles and Taubin smoothing, reads any model or scene and writes every mesh format; use meshsubdiv only to pin open boundaries"},
	{"meshwireframe", "wire", "it sets the strut material, reads any model or scene and writes every mesh format; use meshwireframe only for struts on the open boundary edges alone"},
	{"truss", "wire", "it adds glowing struts, reads any model or scene and writes every mesh format; use truss only to size its joint nodes apart from the struts"},
	{"meshremesh", "remesh", "it rebuilds a clean watertight surface of even density, optionally keeping sharp features, meeting a triangle budget, unwrapping UVs and reprojecting detail, and reads any model or scene; use meshremesh only to even out edge lengths on the original surface while keeping its open borders"},
	{"meshweld", "weld", "it keeps hard-edge normals and UV seams by default and recomputes tangents; meshweld does the same weld with other defaults"},
	{"meshrepair", "meshclean", "it also drops empty primitives and unused materials and names its own output; use meshrepair only to replace NaN or zero normals"},
	{"meshcap", "cap", "it can recompute tangents, reads any model or scene and writes every mesh format; use meshcap only to flip the caps' winding"},
	{"meshmirror", "mirror", "it also bisects, snaps to symmetry, audits symmetry and welds the centre seam, reads any model or scene and writes every mesh format; use meshmirror only to mirror across several axes at once or flip V"},
	{"meshsymmetry", "mirror", "mirror -bisect clips and mirrors one half with the same seam weld and UV options, reads any model or scene and writes every mesh format"},
	{"symmetrize", "mirror", "mirror -bisect clips and mirrors one half with the same seam weld and UV options, reads any model or scene and writes every mesh format"},
	{"meshslice", "bisect", "it also cuts through a point or at a fraction of the bounds, reads any model or scene and writes every mesh format"},
	{"meshcut", "bisect", "it also cuts through a point, reads any model or scene and writes every mesh format"},
	{"meshbend", "bend", "it runs Blender's Simple Deform with axis locks and crease-aware normals, reads any model or scene and writes every mesh format; use meshbend only to choose the axis the mesh curves toward"},
	{"meshtaper", "bend", "bend -mode taper runs Blender's Simple Deform taper, reads any model or scene and writes every mesh format; use meshtaper only for its falloff curves"},
	{"meshtwist", "bend", "bend -mode twist runs Blender's Simple Deform twist, reads any model or scene and writes every mesh format; use meshtwist only for its progression curves"},
	{"meshspherize", "cast", "it adds a limit radius and an explicit centre, reads any model or scene and writes every mesh format; use meshspherize only to centre on the vertex centroid"},
	{"meshwave", "wave", "it adds Gerstner waves and damping, reads any model or scene and writes every mesh format; use meshwave only for crossed waves"},
	{"meshdisplace", "displace", "it displaces by a heightmap or procedural noise, reads any model or scene and writes every mesh format; use meshdisplace only to sample one channel of the heightmap or clamp its UVs"},
	{"meshnoise", "displace", "displace -noise has fbm, ridged, voronoi, wave and cellular noise, reads any model or scene and writes every mesh format; use meshnoise only for turbulence or to keep the base on the ground"},
	{"meshlattice", "lattice", "it fits a lattice of any resolution with per-point offsets, presets and interpolation, reads any model or scene and writes every mesh format; use meshlattice only for its eight-corner cage scales and stylized presets"},
	{"meshsolidify", "solidify", "it adds Blender's complex mode and rim-only output, reads any model or scene and writes every mesh format"},
	{"mesharray", "array", "it adds spiral arrays, end caps, fitting to a length, seam merging, rotation and scale jitter and UV steps, reads any model or scene and writes every mesh format"},
	{"meshscrew", "screw", "it adds crease-aware smooth normals; use meshscrew only for its own profile presets or to scale the result"},
	{"meshshrinkwrap", "shrinkwrap", "it adds Blender's project, outside and inside modes, normal transfer and a distance limit, and writes every mesh format; use meshshrinkwrap only to drape onto a terrain heightmap"},
	{"meshbevel", "bevel", "it adds rounded segments, vertex bevels, solidify and face-weighted normals, reads any model or scene and writes every mesh format"},
	{"meshdecal", "decal", "it takes a texture, aims itself at the target, aligns to the surface normal and sets NSGo Game's decal draw layer; use meshdecal only to skip faces steeper than a maximum angle"},
	{"meshscatter", "scatter", "it adds density maps and textures, placement rules, several weighted instances and engine export"},
	{"meshmerge", "merge", "it deduplicates materials with their textures and lays the inputs out in a row or grid; use meshmerge only to weld duplicate vertices or recompute normals"},
	{"meshsplit", "split", "it also splits into face sets bounded by creases and writes a manifest.json"},
	{"explode", "meshexplode", "it also separates single faces and keeps the central part still; use explode only to set the weld tolerance that joins islands"},
	{"outline3d", "meshoutline", "it names the outline material, scales the thickness by the model's size and skips hidden nodes; use outline3d only to set the weld tolerance for smoothed corners"},
	{"meshcage", "cage", "it reads any model or scene, fits to a high-poly mesh in any of those formats and writes every mesh format; use meshcage only to clamp the push per vertex"},
	{"meshcollider", "hull", "it adds multi-box decomposition, per-part colliders and an engine manifest, and reads glTF, OBJ and STL; use meshcollider only for a cylinder, to choose the capsule's axis or to set the tessellation"},
	{"collider", "hull", "it also builds exact convex hulls, writes every collider as a mesh with engine names, splits colliders per part and reads glTF, OBJ and STL; use collider only for an oriented bounding box"},
	{"meshlod", "lodgen", "it calibrates each level's screen size from its surface deviation or rendered pops, optimizes every level for the GPU, adds ratio presets, an error bound, a far billboard level, material and bone LODs and a combined output, and reads any model or scene; use meshlod only to lock open borders so modular tiles do not crack or to set a per-level triangle floor"},
	{"meshoptimize", "optimize", "it adds outside-in overdraw ordering, reads any model or scene and writes every mesh format"},
	{"meshpivot", "pivot", "it adds unit and axis conversion, a fit height and grid snapping, reads any model or scene and writes every mesh format; use meshpivot only to put the origin at the bounding box's max corner"},
	{"meshcenter", "pivot", "it moves the origin to the bottom, centre, top or centroid, scales to a height, reads any model or scene and writes every mesh format; use meshcenter only to fit the size along X, Z or the longest axis"},
	{"meshscale", "meshtransform", "it bakes scale, rotation, translation, axis and unit conversion in one pass; use meshscale only to scale about the centre or bottom, or to convert from feet or to millimetres"},
	{"meshrot", "meshtransform", "it bakes rotation, scale, translation, axis and unit conversion in one pass; use meshrot only to rotate about the centre or bottom or for its cardinal presets"},
	{"meshnavmesh", "navmesh", "it erodes by the agent radius, marks area types and costs, exports to game engines and reads any model or scene; use meshnavmesh only to colour the overlay or limit it to a height band"},
	{"meshrelax", "smooth", "it adds HC smoothing, volume restoration and sharpening, reads any model or scene and writes every mesh format"},
	{"meshcrease", "edgesplit", "it rewelds meshes that are already split, splits UV seams on request, reads any model or scene and writes every mesh format; use meshcrease only to choose how faces weight the smoothed normals"},
	{"normalxfer", "transfer", "it also transfers UVs, vertex colours and skin weights and reads a scene as the source; use normalxfer only for hemisphere foliage normals"},
	{"skinprune", "meshskinfix", "it also repairs out-of-range joints, gives unweighted vertices a fallback joint and sorts influences; use skinprune only to quantize weights or store them as 8- or 16-bit integers"},
	{"meshskincheck", "rigcheck", "it also repairs weights, checks humanoid bones, reads every model format and writes JUnit or SARIF reports; use meshskincheck only to fail a model without a skin"},
	{"meshlightmap", "lightmapuv", "it keeps the gutter kiln meshuvcheck measures and can keep lightmap UVs a primitive already has; use meshlightmap only to write lightmap UVs into TEXCOORD_0"},
	{"meshuvproject", "triplanar", "it projects box UVs at world scale onto either UV channel with an offset and rotation, and writes every mesh format; for planar, cylindrical or spherical UVs run kiln unwrap"},
	{"uvxform", "uvfix", "it also copies UVs to TEXCOORD_1, swaps channels and normalizes inside a margin; use uvxform only to transform the primitives of one material"},
	{"meshuvtransform", "uvfix", "it also clamps, copies UVs to TEXCOORD_1 and swaps channels"},
	{"vcol", "vcolor", "it bakes more fields, packs one into each RGBA channel and reads any model or scene; use vcol only for -mode wind or a two-colour height tint"},
	{"vtxbake", "vcolor", "it bakes the same fields and more, packs any of them into each RGBA channel and reads any model or scene"},
	{"meshcolorbake", "vcolor", "it bakes the same fields and more, packs them into the RGBA channels and reads any model or scene; use meshcolorbake only to tint a field between two colours"},
	{"csg", "boolean", "it runs the same exact boolean kernel and adds cutter placement and cut-face materials and UVs; use csg only to bevel edges"},
	{"meshpipe", "curve", "curve -profile circle sweeps the same tube along Catmull-Rom, Bezier or NURBS curves with taper and twist; use meshpipe only for its path presets"},
	{"meshmatassign", "matswap", "it also lists slots, picks them by name, glob or index, applies presets and tints, and writes material variants; use meshmatassign only to rename materials or create one where there is none"},
	{"meshvoxel", "voxelize", "it greedy-meshes, bakes AO, writes NSGo Game voxel worlds and palettes and reads any model; use meshvoxel only to keep each source material on its blocks and in a .vox"},
}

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
