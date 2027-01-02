package clicore

import (
	"maps"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// Guides are what -h shows of the commands whose full help is too long to read for one job, by command: examples of the usual use, the flags people use and the other flags by group. TestGuides holds each example to the command's own flags and each flag to one place. A command without one lists its flags one line each.
var Guides = mergeGuides(authorGuides, renderGuides, modelGuides, animGuides)

func mergeGuides(sets ...map[string]*clikit.Guide) map[string]*clikit.Guide {
	out := map[string]*clikit.Guide{}
	for _, s := range sets {
		maps.Copy(out, s)
	}
	return out
}

// authorGuides are the guides of the commands that build and check models from files.
var authorGuides = map[string]*clikit.Guide{
	"sculpt": {
		Examples: []string{
			"kiln check goblin.sculpt.yaml                              # findings first, nothing written",
			"kiln sculpt goblin.sculpt.yaml -o goblin.glb -preview goblin.png",
			"kiln sculpt goblin.sculpt.yaml -target-tris 20000 -normal-map auto -color-texture auto -o goblin.glb  # game mesh with baked maps",
		},
		Common: []string{
			"o",
			"preview: also render the model to this PNG file",
			"view: side the -preview shows: front, back, right, left, top, iso, or az,el in degrees",
			"size: -preview size in pixels",
			"resolution: voxels along the longest side, instead of the file's (12-1024); lower for a quick look",
			"target-tris: decimate to N triangles, instead of the file's budget",
			"normal-map: bake the surface detail into a normal map: auto, off or the size in texels",
			"color-texture: bake the colours into a texture: auto, off or the size in texels",
			"param: set one of the file's params, name=value (repeatable)",
			"pose: apply a pose of the file",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Mesh", Flags: "decimate smooth unwrap-uv center ground normalize-size fbx-smoothing"},
			{Title: "Baked maps", Flags: "orm-map ao-map ao-radius ao-strength"},
			{Title: "Preview", Flags: "preview-by preview-shape fast"},
			{Title: "Build", Flags: "draft device seed no-cache"},
		},
	},
	"cad": {
		About: "Build a watertight hard-surface part or assembly from a *.cad.yaml file (kiln spec cad) to .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD",
		Examples: []string{
			"kiln cad bracket.cad.yaml -o bracket.glb -preview bracket.png",
			"kiln cad bracket.cad.yaml -param w=120 -o bracket.stl      # one of the file's params",
			"kiln cad bracket.cad.yaml -critique                        # parts that intersect, thin walls",
		},
		Common: []string{
			"o",
			"preview: also render the part to this PNG file",
			"size: -preview size in pixels",
			"param: set one of the file's params, name=value (repeatable)",
			"critique",
			"unwrap-uv: make UV charts, for textures and lightmaps",
			"ground: put its lowest point at y = 0",
			"center: put its middle at x = 0, z = 0",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Ambient occlusion", Flags: "bake-ao ao-size ao-samples ao-distance ao-strength vertex-ao ao-triangles"},
			{Title: "Output", Flags: "parts palette-atlas uv-size collision fbx-smoothing"},
			{Title: "Run", Flags: "device fast"},
		},
	},
	"check": {
		About: "Check a scene and its -anim cutscene, a model, a source file or an animation graph, and print what is wrong with it; exit 1 on an error. Files and directories may be mixed",
		Examples: []string{
			"kiln check goblin.sculpt.yaml",
			"kiln check goblin.glb -budget mobile -require-whole-watertight -require-uv",
			"kiln check level.scene.yaml -anim intro.cutscene.yaml",
			"kiln check goblin.glb -budget mobile -fix -o goblin.fixed.glb",
		},
		Common: []string{
			"budget: hold a model to a platform's limits: mobile, web, vr, nsgo, desktop, console or hero",
			"max-tris: fail above N visible triangles",
			"require-whole-watertight: fail unless the meshes close into one solid",
			"require-uv: fail if a mesh has no UVs",
			"require-grounded: fail unless its lowest point is at y = 0",
			"no-nonmanifold: fail if more than two triangles share an edge",
			"pbr-ranges: warn on colours and metalness no real material has",
			"min-wall: fail on walls thinner than a length, such as 1.2mm",
			"print: check 3D printing by fdm, sla or sls",
			"anim: also check every frame of this *.cutscene.yaml",
			"fix: with -budget, write a repaired model to -o",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Mesh and UVs", Flags: "no-degenerate require-watertight require-unit-uv lightmap-res min-gutter-px coplanar min-clearance collider-tolerance"},
			{Title: "Budget limits", Flags: "max-verts max-materials max-draw-calls max-bones max-skin-joints max-influences max-file-mb max-texture-mb max-vram-mb max-texture-size max-texel-spread"},
			{Title: "Printing", Flags: "print-up print-volume print-overhang print-bridge print-min-hole print-min-pin print-heatmap"},
			{Title: "Animation", Flags: "anim-contacts anim-ground anim-platform anim-penetration margin fps loop"},
			{Title: "Source files", Flags: "param seed palette no-cache"},
			{Title: "Scene view", Flags: "camera size shadow-res asset-root"},
			{Title: "Reports", Flags: "o report report-out"},
		},
	},
	"texture": {
		About: "Give a model textures, or make a tileable PBR material (base colour, normal, packed ORM, height and a *.material.yaml) from a preset, a photo or a *.texture.yaml",
		Examples: []string{
			"kiln texture -auto prop.glb -o prop.textured.glb          # wood, metal, cloth and other maps for its flat materials",
			"kiln texture -auto -wear 0.4 prop.glb -o used.glb         # and bare edges, dirt in the crevices",
			"kiln texture -preset rust -size 1024 -o out/rust          # kiln texture -list lists the presets",
			"kiln texture bricks.texture.yaml -o out/bricks -preview bricks.png",
			"kiln texture -from photo.jpg -o out/cobble                # tileable maps from an image",
		},
		Common: []string{
			"auto: give each flat-coloured material of the model maps that fit its name and colour",
			"preset: the surface to make, of -list",
			"list",
			"from: make the maps from this photo or image",
			"o: output directory of the maps, or the .glb with a model",
			"size",
			"scale: how many times finer the pattern is",
			"color: base colour instead of the preset's",
			"wear: how used a model looks with -auto, or how weathered a -preset, 0 to 1",
			"tile-size: metres one repeat covers",
			"preview: also render the material to this PNG file",
			"seed",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Parts of a model, with -auto", Flags: "only skip as grain strict strength"},
			{Title: "Look", Flags: "roughness metallic bump wear-color grime-color edge-wear crevice-grime"},
			{Title: "3D bake on a model", Flags: "bake-3d apply-to smart-material margin ao curvature normal basecolor"},
			{Title: "Output", Flags: "name maps-dir tile-preview triplanar mtlx mtlx-shader"},
			{Title: "Sources", Flags: "strip palette seam-blend"},
		},
	},
	"terrain": {
		Examples: []string{
			"kiln terrain -style mountains -size 256 -height 60 -resolution 256 -erode 80000 -o mountains.glb",
			"kiln terrain -heightmap island.png -size 512 -height 80 -o island.glb",
			"kiln terrain -style hills -size 256x256 -engine nsgo -out-dir out/hills",
		},
		Common: []string{
			"o: output .glb terrain file",
			"style: mountains, hills, canyon, island, dunes, plateau, ridges, crater and more", "size", "height", "resolution", "seed",
			"erode: water droplets of hydraulic erosion, such as 80000",
			"heightmap: make the terrain from this .png, .r16, .raw or .r32 file",
			"flatten: level a pad x,z,radius[,height] in metres for a building (repeatable)",
			"engine: export for an engine's terrain system into -out-dir: nsgo, unity or unreal",
			"out-dir", "splatmap", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Shape", Flags: "scale octaves noise warp terraces falloff falloff-width flatten-blend skirt skirt-flat"},
			{Title: "Erosion", Flags: "erode-radius thermal talus"},
			{Title: "Maps", Flags: "height-out heightmap-res maps maps-out vertex-colors uv-scale weightmaps"},
			{Title: "Engine layers", Flags: "layer-biome layer-rules layer-array collider foliage foliage-budget"},
		},
	},
	"import": {
		About: "Turn a model file from another tool into a scene ready to render, with a camera and lights, and a .glb beside it. For the .glb alone use kiln convert",
		Examples: []string{
			"kiln import chair.fbx -ground -preview chair.png",
			"kiln import part.stl -unit mm -up z -o part.scene.yaml",
			"kiln import character.blend -pose rest",
		},
		Common: []string{
			"o", "preview: also render the scene to this PNG file", "size: -preview size in pixels",
			"unit", "up: the model's up axis, y or z", "ground: put its lowest point at y = 0", "center", "normalize-size: scale its longest side to this many metres",
			"floor", "look: pbr, toon, or blend to stage a .blend file's own scene", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Blender files", Flags: "pose evaluate bake-size extras point-cloud"},
			{Title: "Quake maps", Flags: "map-scale"},
		},
	},
	"tilemap": {
		About: "Lay out a 2D tile map with the autotile rules of a kiln tileset, with collision and light occluders, as an NSGo Game scene, a Tiled map, an LDtk project or a Godot scene",
		Examples: []string{
			"kiln tilemap -tileset cave.json -gen bsp -size 64x48 -seed 3 -o dungeon.scene.yaml",
			"kiln tilemap -tileset cave.json -gen ascii -map room.txt -tmx room.tmx",
		},
		Common: []string{
			"tileset: the .json kiln tileset wrote beside its sheet",
			"gen: how to lay out the map: bsp rooms and corridors, cave, ascii or wfc",
			"map: with -gen ascii, the map: # wall, . floor",
			"size: size in tiles", "seed", "rooms",
			"o: NSGo Game scene to write", "tmx: Tiled map to write", "ldtk: LDtk project to write", "godot: Godot scene to write",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Layout", Flags: "layers style flip rules orientation stagger-axis stagger-index chunks"},
			{Title: "Navigation", Flags: "navmesh navmesh-preview nav-radius nav"},
			{Title: "Gameplay", Flags: "events chest-item stairs-to one-way occluders"},
			{Title: "Engines", Flags: "godot-tileset ldtk-rules"},
		},
	},
}
