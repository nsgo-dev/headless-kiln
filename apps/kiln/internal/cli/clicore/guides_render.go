package clicore

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// lookGroups are the flags kiln render and kiln frames share, by what they change.
var lookGroups = []clikit.FlagGroup{
	{Title: "Camera", Flags: "camera cam-pos look-at focal-length sensor sensor-fit ortho-scale shift frame-object panorama stereo ipd convergence dof-focus dof-range dof-blur"},
	{Title: "Lighting", Flags: "studio studio-preset studio-rotate hdri hdri-strength hdri-rotate sky sky-preset sky-sun sun-elevation sun-azimuth sun-at geo probes lookdev-balls light-groups"},
	{Title: "Shadows", Flags: "shadow-res shadow-catcher shadow-catcher-opacity fog-shadow-samples transmissive-shadows"},
	{Title: "Background", Flags: "studio-floor paper bg-color bg-image transparent"},
	{Title: "Path tracing", Flags: "renderer spp bounces denoise denoise-filter denoise-albedo adaptive caustics clamp-radiance subsurface-walk subsurface-anisotropy seed"},
	{Title: "Shading", Flags: "matcap cavity cavity-strength depth-range target-td td-tex-size variant"},
	{Title: "Lines and overlays", Flags: "wireframe wireframe-color wireframe-quads freestyle freestyle-width freestyle-color bounds colliders skeleton gizmos grid guides guide-style passepartout stamp"},
	{Title: "Colour", Flags: "exposure tonemap look gamma lift gain saturation lut"},
	{Title: "Post effects", Flags: "bloom bloom-threshold bloom-radius glare glare-threshold glare-intensity glare-size glare-streaks glare-angle vignette sharpen chromatic-aberration"},
	{Title: "Passes", Flags: "passes mist-start mist-depth mist-falloff format"},
	{Title: "Objects", Flags: "isolate hide holdout"},
	{Title: "Animation", Flags: "anim t frame fps loop motion-blur shutter motion-path onion-skin"},
	{Title: "Quality and speed", Flags: "ss msaa fxaa fast device region workers"},
	{Title: "Input", Flags: "param asset-root no-cache"},
}

// lookCommon are the usual flags kiln render and kiln frames share.
var lookCommon = []string{
	"size: image size in pixels, N or WxH",
	"view: side to look from, framed to fit: front, back, right, left, top, bottom, iso or dimetric",
	"orbit: camera at azimuth,elevation in degrees (azimuth 0 is the front), such as 30,20",
	"studio: light it with a studio rig instead of the scene's own lights",
	"shading: lit, clay, matcap, anime, unlit, normal, depth, uv, weights, id and more",
}

// renderGuides are the guides of the commands that show a model or scene.
var renderGuides = map[string]*clikit.Guide{
	"render": {
		About: "Render a scene, a source file or a model to one PNG; a model stands on a studio floor under studio lights, framed to fit. For several sides at once use kiln views",
		Examples: []string{
			"kiln render goblin.glb -orbit 30,15 -size 800 -o goblin.png",
			"kiln render level.scene.yaml -size 1280x720 -o level.png",
			"kiln render ring.glb -renderer pathtrace -spp 256 -denoise -hdri studio.hdr -o ring.png  # offline quality",
			"kiln render level.scene.yaml -renderer pathtrace -spp 16 -size 720x480 -denoise -o light.png  # the same light in seconds, to set lamps by",
			"kiln render level.scene.yaml -anim intro.cutscene.yaml -t 1.5 -o at-1.5s.png",
			"kiln render hero.glb -anim wave -t 0.7 -o wave.png  # a moment of the model's own clip",
		},
		Common: append([]string{"o"}, append(lookCommon,
			"transparent: leave the background out",
			"wireframe: draw the triangle edges over the image",
			"renderer: raster, or pathtrace for offline quality with -spp samples",
			"json",
		)...),
		Groups: append(slices.Clone(lookGroups), clikit.FlagGroup{Title: "Several cameras", Flags: "all-cameras"}),
	},
	"frames": {
		About: "Render an animation to numbered PNG frames with a contact sheet: a scene's -anim cutscene, or one of a model's own clips with -clip",
		Examples: []string{
			"kiln frames hero.glb -clip walk -size 480 -gif -o out/walk",
			"kiln frames level.scene.yaml -anim intro.cutscene.yaml -mp4 -o out/intro",
			"kiln frames hero.glb -clip walk -only 1,8,16 -o out/poses   # a few frames to look at",
		},
		Common: append([]string{
			"o",
			"clip: the model's own clip to play, by name or index",
			"anim: the *.cutscene.yaml to play over the scene",
			"fps: frames per second",
			"only: just these frames, such as 1,8,16",
			"range: just the frames A:B",
			"gif: also write an animated GIF",
			"mp4: also write an MP4, with ffmpeg",
		}, append(lookCommon, "json")...),
		Groups: append(slices.Clone(lookGroups), clikit.FlagGroup{Title: "Sheet", Flags: "sheet"}),
	},
	"views": {
		About: "Render one labelled sheet of a scene or model from several sides: front, right, back, left, top and iso",
		Examples: []string{
			"kiln views goblin.glb -o goblin-views.png",
			"kiln views goblin.sculpt.yaml -draft -o draft.png                    # after each edit",
			"kiln views goblin.sculpt.yaml -size 320 -views front,right,iso -shading clay -o clay.png",
		},
		Common: []string{
			"o",
			"draft: build the file coarsely and draw it in seconds, for the edit loop",
			"ref: set it beside the pictures of this *.reference.yaml and print where it differs",
			"size: size of each tile in pixels",
			"views: the sides to show: front, back, right, left, top, bottom, iso",
			"cols: tiles in a row",
			"clip: show moments of these clips of the model, a row for each view of a clip",
			"shading: lit, clay, matcap, normal, uv, id and more",
			"wireframe: draw the triangle edges",
			"studio: light it with a studio rig",
			"target: frame this object id alone",
			"tiles-dir: also write each view to its own PNG here",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Animation", Flags: "moments anim t frame fps loop"},
			{Title: "Look", Flags: "cavity matcap wireframe-color camera hide isolate"},
			{Title: "Quality and speed", Flags: "ss msaa fxaa fast device shadow-res fog-shadow-samples probes"},
			{Title: "Input", Flags: "param asset-root no-cache"},
		},
	},
	"review": {
		About: "Build a model and look at it in one go: one .glb of one or more files, textured and checked, and one sheet with a large picture, four sides, close-ups and clips, with what is measurably wrong and how to fix it",
		Examples: []string{
			"kiln review tree.sculpt.yaml hut.cad.yaml -o look.png -at door -at 0,1.2,0.3,0.15   # while you work: sculpts are drafts",
			"kiln review tree.sculpt.yaml hut.cad.yaml -glb scene.glb -o look.png   # to hand in: built in full, which takes several times as long",
			"kiln review lamp.cad.yaml -glb lamp.glb -o look.png -at shade",
			"kiln review hero-rig.glb -o look.png                      # its clips too, where their poses differ most",
			"kiln review hero-rig.glb -o look.png -at 'clip=walk t=0.3 on=knee' -at 'clip=attack t=40% on=right hand'",
		},
		Common: []string{
			"o", "glb: write the model here; a failed build leaves the older one",
			"at: show this part, material, file or place x,y,z,radius from close by; repeat it",
			"as: say what a material is, such as body=brushed", "wear: how used it looks, 0 to 1", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Building", Flags: "texture skip maps ground param no-cache asset-root"},
			{Title: "Comparing", Flags: "source"},
			{Title: "Animation", Flags: "anim t frame fps loop"},
			{Title: "Picture", Flags: "size camera ss msaa fxaa device shadow-res fog-shadow-samples"},
		},
	},
	"turntable": {
		Examples: []string{
			"kiln turntable goblin.glb -gif -o out/goblin",
			"kiln turntable goblin.glb -frames 48 -size 720 -mp4 -o out/goblin",
			"kiln turntable vase.glb -renderer pathtrace -paper '#d8cdbd' -frames 48 -size 600 -gif -o out/vase",
		},
		Common: []string{
			"o", "frames: views in a full turn", "size: frame size in pixels",
			"gif: also write a looping GIF", "mp4: also write an MP4, with ffmpeg", "fps",
			"elevation: camera height angle in degrees", "renderer: pathtrace films it as in a photo studio", "paper: colour of the studio floor", "studio: light it with a studio rig",
			"shading: lit, clay, matcap, normal, uv, id and more", "transparent: leave the background out", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Framing", Flags: "target fit margin fov lights hide isolate"},
			{Title: "Look", Flags: "studio-preset studio-floor wireframe wireframe-color variant dof-focus dof-range dof-blur"},
			{Title: "Path tracing", Flags: "spp bounces denoise seed"},
			{Title: "Quality and speed", Flags: "ss msaa fxaa device shadow-res fog-shadow-samples probes"},
			{Title: "Files", Flags: "sheet format param asset-root no-cache"},
		},
	},
	"sprite": {
		About: "Bake a 3D scene or model, still or animated, into a transparent sprite sheet seen from several directions, with an engine-ready JSON atlas",
		Examples: []string{
			"kiln sprite hero.glb -clip walk -dirs 8 -size 96 -o hero-walk.png",
			"kiln sprite crate.glb -dirs 1 -size 32 -pixel-art -palette 16 -outline '#201820' -o crate.png",
			"kiln sprite tree.glb -projection isometric -dirs 4 -size 128 -trim -o tree.png",
		},
		Common: []string{
			"o", "clip: the model's own clip to bake, by name", "anim: the *.cutscene.yaml to bake",
			"dirs: evenly spaced directions: 1, 2, 4, 8 or 16", "size: cell size in pixels", "fps", "elevation: camera height angle in degrees",
			"projection: isometric or dimetric camera angle",
			"pixel-art: shrink a larger render to hard pixels", "palette: with -pixel-art, a number of colours or a palette",
			"trim: crop each frame to its opaque pixels", "studio: light it with a studio rig", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Companion maps", Flags: "normal-map depth-map mask-map emission-map motion-vectors motion-range"},
			{Title: "Pixel art", Flags: "filter oversample dither outline"},
			{Title: "Framing", Flags: "fit margin ppm ortho fov start-angle mirror target subjects isolate hide"},
			{Title: "Atlas", Flags: "atlas-format loop hitboxes points pow2"},
			{Title: "Impostors and cutouts", Flags: "impostor impostor-mode cutout"},
			{Title: "Render", Flags: "shading ss msaa transparent device workers"},
		},
	},
	"inspect": {
		About: "Report what a scene or model holds: counts, bounds, camera, lights and clips, with its findings; on request also its joints, topology, distances, sections and wall thickness",
		Examples: []string{
			"kiln inspect goblin.glb",
			"kiln inspect hero.glb -skins                              # joints and clips, for animation",
			"kiln inspect level.scene.yaml -nodes -json                # one record per object",
			"kiln inspect bracket.cad.yaml -measure plate,boss",
		},
		Common: []string{
			"nodes: one record per object: transform, bounds, triangles, place on screen",
			"skins: one record per skin: its joints and their names",
			"topology: check holes, normals, poles and slivers",
			"measure: distance between two objects, idA,idB",
			"contacts: which objects touch, intersect or nearly do",
			"section: cut the model at a plane, such as y=0.2, and report its outline",
			"thickness: wall thickness of each object",
			"features: planes, bores and bosses with their sizes",
			"anim: also report every frame of this *.cutscene.yaml",
			"json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Measuring", Flags: "min-wall near-gap section-svg pick isolate hide"},
			{Title: "Printing", Flags: "print print-up print-volume print-overhang print-bridge print-min-hole print-min-pin print-heatmap min-clearance"},
			{Title: "Animation", Flags: "t frame fps loop track"},
			{Title: "Camera", Flags: "camera cam-pos look-at orbit view focal-length size"},
			{Title: "Rendering", Flags: "render ss msaa fxaa device shadow-res fog-shadow-samples"},
			{Title: "Input", Flags: "param seed asset-root no-cache"},
		},
	},
}
