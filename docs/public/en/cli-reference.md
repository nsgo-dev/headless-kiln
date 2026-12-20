---
title: Command reference
description: Every kiln command but the mesh and texture families, with its usage line and flags, generated from the command table.
group: Reference
order: 50
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

The commands of `kiln`, with their usage lines and flags, generated from the command table so they always match `kiln help`. The hundreds named `mesh…` and `tex…`, mostly procedural generators, are on [Mesh commands](cli-reference-mesh.md) and [Texture commands](cli-reference-texture.md); this page holds the rest.

For every command, flags may come before or after the scene file (`kiln check scene.yaml -json`), and `--` ends the flags. Exit codes: 0 for success or help, 1 when the command fails or reports an error-severity diagnostic, 2 when it is called wrongly. With `-json`, stdout carries exactly one JSON document, also on failure. [Authoring scenes](authoring.md) explains the files these commands read and every diagnostic code they report.

## kiln init

Scaffold a game asset project: a ready-to-render character, prop or scene template with materials (and looping animations for character), a sculpt template (\*.sculpt.yaml), a skinned template (a boned sculpt, its scene and a walk cutscene posing its joints), a cad template (\*.cad.yaml), or an assembly template (\*.assembly.yaml) of a sculpt and a CAD part.

```sh
kiln init [flags] [dir]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-force` |  | overwrite existing files in the target directory |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-template template` | `character` | project template: character (rigged character + idle & walk loops), prop (grounded hard-surface prop), scene (multi-camera game diorama), sculpt (SDF organic creature template), skinned (boned sculpt with a scene and a walk cutscene: build rig.glb with kiln sculpt rig.sculpt.yaml -o rig.glb, then check -anim walk.cutscene.yaml), cad (parametric polyhedral hard-surface template) or assembly (sculpt body and CAD part with procedural PBR materials, for kiln assemble) |

## kiln score

Score a character's face against its concept's front view: face decals, iris sharpness, a clean blink, VRM presets bound and where the eyes and mouth sit.

```sh
kiln score [flags] <character.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concept image` |  | the concept's front view image the face is scored against (required) |
| `-device device` | `auto` | render device, as kiln render takes it |
| `-dir dir` |  | keep the renders the score is measured on in this dir |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | write the score to this JSON file, such as review/score.json |
| `-vrm file` |  | count the VRM presets bound in this .vrm file, the character's export, rather than the shapes the model carries |

## kiln render

Render the scene, posed at -t or -frame when -anim is given, or a model file under studio lights, to one PNG.

```sh
kiln render [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-adaptive float` |  | relative RGB standard error target (0 disables, up to 1, earliest stop at 24 samples, -spp sets the cap, needs -renderer pathtrace) |
| `-all-cameras` |  | render every camera in the scene in one pass into directory -o (default out/\<scene name>-cameras); excludes -camera and -view |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg-color #rrggbb` |  | composite the render (with sky IBL preserved) over a solid #rrggbb backdrop colour; excludes -transparent and -bg-image |
| `-bg-image file` |  | composite the render (with sky IBL preserved) over a resized PNG/JPEG backplate file; excludes -transparent and -bg-color |
| `-bloom intensity` |  | fog-glow bloom intensity on bright highlights (non-negative; 0 disables) |
| `-bloom-radius radius` | `12` | Gaussian blur radius in pixels for -bloom (positive, default 12; needs -bloom) |
| `-bloom-threshold threshold` | `0.8` | linear luminance threshold for -bloom (non-negative, default 0.8; needs -bloom) |
| `-bounces N` | `3` | path tracer indirect bounces N (0-64; needs -renderer pathtrace) |
| `-bounds` |  | overlay world-space AABB wireframes around every visible drawable object |
| `-cam-pos x,y,z` |  | free camera world position x,y,z in metres aimed at -look-at or the scene center, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera, -view and -orbit |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-cavity` |  | enable Blender Workbench screen-space cavity shading (brightens convex ridges, darkens concave valleys; applies to lit, clay and matcap shading) |
| `-cavity-strength factor` | `1` | screen-space cavity shading intensity factor (positive; needs -cavity) |
| `-chromatic-aberration px` |  | radial red/blue chromatic aberration shift in px at frame corners (non-negative; 0 disables) |
| `-clamp-radiance max` |  | clamp linear HDR path-traced pixel luminance to max before denoising and tone-mapping to suppress fireflies (0 disables; needs -renderer pathtrace) |
| `-colliders` |  | overlay the colliders NSGo Game builds from the models' collision nodes (-col, -colonly, -boxcolonly and the like, as kiln mesh -collision writes), green for solid ones and amber for triggers, darker where the model hides them |
| `-convergence metres` |  | stereo convergence distance in metres (0 keeps parallel eyes; needs -stereo) |
| `-denoise` |  | apply a deterministic edge-stopping A-Trous wavelet denoiser guided by geometry buffers (needs -renderer pathtrace) |
| `-denoise-albedo` | `true` | demodulate surface albedo before A-Trous denoising and remodulate afterward to preserve crisp texture detail (default true; needs -denoise) |
| `-depth-range near,far` |  | linear view-depth range near,far (0 \< near \< far) for -shading depth |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-dof-blur px` |  | depth of field maximum blur radius in output px (positive) |
| `-dof-focus id` |  | depth-of-field focus for any camera, including a free one: an object id tracked every frame, or a view distance in metres; any -dof flag keeps the active scene camera's other dof values, else focus 5, range 2, blur 6 |
| `-dof-range metres` |  | depth of field half-width metres either side of the focus over which the blur ramps to its maximum (positive) |
| `-exposure EV` |  | color management exposure compensation in stops EV (overrides scene exposure; 0 EV = 1.0x, +1 EV = 2.0x) |
| `-fast` |  | use the multi-core CPU fast high-poly preview rasterizer instead of the full software GPU pipeline (supports lit, anime, clay, matcap, normal, silhouette, unlit and depth shading) |
| `-focal-length mm` |  | override perspective camera lens focal length in mm (35mm full-frame equivalent, e.g. 24 wide, 50 standard, 85 portrait) |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-format format` | `png` | output image format: png (8-bit sRGB), png16 (16-bit tone-mapped PNG), hdr (linear Radiance .hdr) or exr (linear half-float OpenEXR .exr) |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame n` |  | pose at 1-based frame n of -anim, at t=(n-1)/fps; excludes -t |
| `-frame-object id` |  | auto-frame the camera tightly around object id and its descendants (like Blender Numpad .) |
| `-freestyle` |  | composite Blender Freestyle-style edge-detected ink lines (silhouettes, object/material boundaries, and surface creases) over the render |
| `-freestyle-color #rrggbb` |  | hex #rrggbb ink colour for -freestyle lines (default #12141a; needs -freestyle) |
| `-freestyle-width pixels` | `1.5` | anti-aliased ink line width in pixels for -freestyle (default 1.5; needs -freestyle) |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-gain r,g,b` |  | Blender Color Balance highlight gain RGB r,g,b (default 1,1,1) |
| `-gamma gamma` |  | display gamma override (positive, e.g. 2.2; 0 uses exact sRGB OETF or scene value) |
| `-geo lat,lon` |  | observer lat,lon in degrees, north and east positive, for -sun-at |
| `-gizmos` |  | overlay wireframe gizmos for scene lights (sun/point/spot/area) and non-active cameras |
| `-grid` |  | overlay a depth-tested 1 m floor grid on y=0 with RGB world origin axes (X red, Y green, Z blue) |
| `-guide-style styles` |  | comma-separated composition guide styles: thirds, golden, diagonals, center, safe, passepartout or all (implies -guides) |
| `-guides` |  | overlay composition guides: rule-of-thirds lines, center crosshair, and action/title safe frames |
| `-hdri .hdr` |  | override the scene sky and IBL with an equirectangular .hdr or \`.exr\` \`file\` |
| `-hdri-rotate degrees` |  | rotate the -hdri sky and IBL around world Y in degrees (needs -hdri) |
| `-hdri-strength float` | `1` | IBL intensity multiplier for -hdri (non-negative, default 1; needs -hdri) |
| `-hide ids` |  | comma-separated object ids (and descendants) to hide from rendering |
| `-holdout ids` |  | comma-separated object ids (and descendants) rendered as Blender-style holdout mattes: they still occlude what is behind them but cut an anti-aliased hole in the beauty image and its alpha (needs -transparent, -bg-color or -bg-image) |
| `-ipd metres` | `0.065` | interocular distance in metres between left and right stereo cameras (default 0.065; needs -stereo) |
| `-isolate ids` |  | comma-separated object ids to isolate (render only these objects and descendants, keeping lights and cameras) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift r,g,b` |  | Blender Color Balance shadow lift RGB r,g,b (default 1,1,1; >1 lifts shadows, \<1 deepens) |
| `-light-groups` |  | split direct lighting (diffuse and GGX specular) into separate per-light output images (\<stem>\_light\_\<name>.png or .exr) and record lightGroups in -json |
| `-look look` |  | color management contrast look: none, punchy, high-contrast, medium-high or low-contrast |
| `-look-at x,y,z` |  | aim the camera at world point x,y,z in metres; -orbit circles it |
| `-lookdev-balls` |  | composite Blender-style lookdev calibration spheres (chrome mirror and 18% middle-grey matte) and a 6-chip Color Checker strip into the bottom-right corner |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-lut .cube` |  | apply a 3D .cube LUT \`file\` with trilinear interpolation |
| `-matcap preset` |  | MatCap preset (clay, pearl, chrome, normal) or PNG/JPEG sphere-map image file for -shading matcap |
| `-mist-depth metres` |  | depth range in metres over which the mist AOV pass ramps from 0 to 1 (0 auto-fits to camera/scene bounds) |
| `-mist-falloff curve` | `quadratic` | mist AOV pass falloff curve: quadratic (default) or linear |
| `-mist-start metres` |  | camera distance in metres where the mist AOV pass starts (0 auto-fits to scene bounds) |
| `-motion-blur N` | `1` | sub-frame motion-blur samples N per frame (1-64, 1 disables motion blur; needs -anim). CPU time grows linearly with N; small frames render up to 4 sub-frames in parallel, so their wall-clock time grows more slowly |
| `-motion-path ids` |  | comma-separated object ids whose animated world-space path is drawn over the rendered image (needs -anim) |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o file` |  | output PNG file (default out/\<scene name>.png), or output directory when -all-cameras is set |
| `-onion-skin N` |  | composite N previous frames (blue-cyan) and \`N\` next frames (green-orange) behind the current frame with exponential opacity falloff (0 disables; needs -anim) |
| `-orbit az,el[,dist]` |  | free orbit camera az,el\[,dist\] in degrees (azimuth 0=+Z, elevation -89..89, optional radius metres) circling -look-at, else the centre of the scene or -frame-object, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera and -view |
| `-panorama mode` |  | panoramic projection mode: equirect renders a 360x180 equirectangular image from 6 cube faces of ceil(W/pi) px (needs 2:1 -size) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-passepartout opacity` | `0.5` | dimmed outer border opacity in \[0, 1\] outside the action-safe frame (default 0.5 when passepartout is enabled; implies -guides) |
| `-passes passes` |  | comma-separated AOV passes to write in one run (beauty, unlit, depth, normal, id, ao, position, uv, material-id, mist, roughness, metallic, emission, albedo, diffuse, specular, velocity/motion, cryptomatte, variance, or all); writes \<out>.\<pass>.png or packs all passes as named channels into one file when -format exr, and records idMap/materialIDMap/cryptomatteManifest when id/material-id/cryptomatte are included |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto (bake at authored pose, cached by scene hash) or off |
| `-region X,Y,W,H` |  | crop render to sub-rectangle X,Y,W,H in output pixels (0 \<= X,Y; W,H > 0; inside -size), matching full-frame projection and shadows |
| `-renderer backend` | `raster` | renderer backend: raster (software GPU) or pathtrace (offline path tracer with optional GPU traversal. Explicit -device gpu also batches supported direct lighting and shadows on hardware) |
| `-saturation multiplier` | `1` | color saturation multiplier (non-negative, default 1; 0 grayscale, >1 more vivid) |
| `-seed seed` | `1` | path tracer deterministic random seed (positive), and the seed of a \*.sculpt.yaml or \*.assembly.yaml input's rand, randint and jitter calls; with the raster renderer, only the latter |
| `-shading mode` | `lit` | shading mode: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv (UV checker), matcap, ao, weights (skin weights, a colour per joint), texel-density (px/m heatmap) or overdraw (per-pixel triangle coverage heatmap) |
| `-shadow-catcher` |  | composite an invisible ground plane at the scene's bottom that catches directional and contact shadows as dark alpha over transparent backgrounds (needs -transparent, -bg-color or -bg-image) |
| `-shadow-catcher-opacity float` | `0.65` | maximum shadow alpha in (0, 1\] for -shadow-catcher (default 0.65; needs -shadow-catcher) |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-sharpen strength` |  | unsharp-mask sharpen strength in \[0, 1\] (0 disables) |
| `-shutter F` | `0.5` | shutter open fraction F of one frame interval (0 \< F \<= 1; needs -anim) |
| `-size WxH` | `960x540` | output size WxH. On -device cpu, NSGo's software GPU uses every core and a frame costs as much for its triangles as for its pixels: 16,000 triangles at 480x270 take a few seconds, 540,000 about a minute |
| `-skeleton` |  | overlay X-ray armature bones and joint diamonds for skinned rigs (or parent-child rig links) |
| `-sky model` |  | override the scene sky and IBL with a procedural physical sky model: nishita (Cycles Rayleigh + Mie + ozone atmosphere); excludes -hdri |
| `-sky-preset preset` |  | Nishita physical sky preset: noon, golden-hour, sunset, overcast or twilight (implies -sky nishita) |
| `-sky-sun` | `true` | add a matching directional sun light for -sky nishita (default true; needs -sky nishita or -sky-preset) |
| `-spp N` | `64` | path tracer samples per pixel N (1-65536; needs -renderer pathtrace) |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu |
| `-stamp` |  | burn a metadata strip (scene, size, frame/time, camera, shading) into the bottom of the frame |
| `-stereo mode` |  | stereoscopic 3D mode: sbs (side-by-side 2WxH), tb (top-bottom Wx2H) or anaglyph (red-cyan WxH) |
| `-studio` |  | override scene lighting with a calibrated 3-point studio lookdev rig (warm key, cool fill, back rim) and neutral backdrop |
| `-studio-preset preset` |  | studio lighting preset: 3-point, rembrandt, rim, product, outdoor, dramatic or flat (implies -studio) |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees (needs -studio or -studio-preset) |
| `-sun-at YYYY-MM-DDThh:mm±hh:mm` |  | place the sun at a local date and time with its UTC offset, YYYY-MM-DDThh:mm±hh:mm (or Z), seen from -geo; north is -Z and east +X; excludes -sun-elevation and -sun-azimuth |
| `-sun-azimuth degrees` | `135` | sun azimuth angle in degrees (0..360, default 135; needs -sky nishita or -sky-preset) |
| `-sun-elevation degrees` | `25` | sun elevation angle in degrees (-5..90, default 25; needs -sky nishita or -sky-preset) |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-target-td px/m` | `512` | target texel density in px/m for -shading texel-density (default 512; needs -shading texel-density) |
| `-td-tex-size px` | `1024` | fallback texture size in px for untextured materials in -shading texel-density (default 1024; needs -shading texel-density) |
| `-tonemap curve` |  | color management view transform curve: none, reinhard, aces, neutral, agx or falsecolor (exposure heatmap) |
| `-transparent` |  | write the background as alpha 0 while preserving lighting; pathtrace renders two passes and requires PNG and a solid sky or inactive sky IBL |
| `-variant name` |  | draw a model file with the materials of its KHR\_materials\_variants variant name, as kiln inspect lists them |
| `-view preset` |  | standard Blender-style viewpoint preset auto-framed to the scene (or -frame-object): front, back, right, left, top, bottom (orthographic) or iso (3/4 perspective); excludes -camera |
| `-vignette amount` |  | smooth radial edge darkening amount in \[0, 1\] (0 disables) |
| `-wireframe` |  | overlay depth-tested 1 px triangle edges on top of the output image (independent of -ss) |
| `-wireframe-color #rrggbb` |  | hex #rrggbb colour for -wireframe edges (default #141820; needs -wireframe) |
| `-wireframe-quads` |  | hide paired interior diagonals of coplanar/low-dihedral quads in -wireframe overlay (like Blender Optimal Display; needs -wireframe) |

## kiln frames

Render the frames of -anim, a timeline cutscene at -fps, to frame-%06d.png, with manifest.json, a contact sheet and optionally a GIF and an MP4.

```sh
kiln frames [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-adaptive float` |  | relative RGB standard error target (0 disables, up to 1, earliest stop at 24 samples, -spp sets the cap, needs -renderer pathtrace) |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg-color #rrggbb` |  | composite the render (with sky IBL preserved) over a solid #rrggbb backdrop colour; excludes -transparent and -bg-image |
| `-bg-image file` |  | composite the render (with sky IBL preserved) over a resized PNG/JPEG backplate file; excludes -transparent and -bg-color |
| `-bloom intensity` |  | fog-glow bloom intensity on bright highlights (non-negative; 0 disables) |
| `-bloom-radius radius` | `12` | Gaussian blur radius in pixels for -bloom (positive, default 12; needs -bloom) |
| `-bloom-threshold threshold` | `0.8` | linear luminance threshold for -bloom (non-negative, default 0.8; needs -bloom) |
| `-bounces N` | `3` | path tracer indirect bounces N (0-64; needs -renderer pathtrace) |
| `-bounds` |  | overlay world-space AABB wireframes around every visible drawable object |
| `-cam-pos x,y,z` |  | free camera world position x,y,z in metres aimed at -look-at or the scene center, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera, -view and -orbit |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-cavity` |  | enable Blender Workbench screen-space cavity shading (brightens convex ridges, darkens concave valleys; applies to lit, clay and matcap shading) |
| `-cavity-strength factor` | `1` | screen-space cavity shading intensity factor (positive; needs -cavity) |
| `-chromatic-aberration px` |  | radial red/blue chromatic aberration shift in px at frame corners (non-negative; 0 disables) |
| `-clamp-radiance max` |  | clamp linear HDR path-traced pixel luminance to max before denoising and tone-mapping to suppress fireflies (0 disables; needs -renderer pathtrace) |
| `-colliders` |  | overlay the colliders NSGo Game builds from the models' collision nodes (-col, -colonly, -boxcolonly and the like, as kiln mesh -collision writes), green for solid ones and amber for triggers, darker where the model hides them |
| `-convergence metres` |  | stereo convergence distance in metres (0 keeps parallel eyes; needs -stereo) |
| `-denoise` |  | apply a deterministic edge-stopping A-Trous wavelet denoiser guided by geometry buffers (needs -renderer pathtrace) |
| `-denoise-albedo` | `true` | demodulate surface albedo before A-Trous denoising and remodulate afterward to preserve crisp texture detail (default true; needs -denoise) |
| `-depth-range near,far` |  | linear view-depth range near,far (0 \< near \< far) for -shading depth |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-dof-blur px` |  | depth of field maximum blur radius in output px (positive) |
| `-dof-focus id` |  | depth-of-field focus for any camera, including a free one: an object id tracked every frame, or a view distance in metres; any -dof flag keeps the active scene camera's other dof values, else focus 5, range 2, blur 6 |
| `-dof-range metres` |  | depth of field half-width metres either side of the focus over which the blur ramps to its maximum (positive) |
| `-exposure EV` |  | color management exposure compensation in stops EV (overrides scene exposure; 0 EV = 1.0x, +1 EV = 2.0x) |
| `-fast` |  | use the multi-core CPU fast high-poly preview rasterizer instead of the full software GPU pipeline (supports lit, anime, clay, matcap, normal, silhouette, unlit and depth shading) |
| `-focal-length mm` |  | override perspective camera lens focal length in mm (35mm full-frame equivalent, e.g. 24 wide, 50 standard, 85 portrait) |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-format format` | `png` | output image format: png (8-bit sRGB), png16 (16-bit tone-mapped PNG), hdr (linear Radiance .hdr) or exr (linear half-float OpenEXR .exr) |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame-object id` |  | auto-frame the camera tightly around object id and its descendants (like Blender Numpad .) |
| `-freestyle` |  | composite Blender Freestyle-style edge-detected ink lines (silhouettes, object/material boundaries, and surface creases) over the render |
| `-freestyle-color #rrggbb` |  | hex #rrggbb ink colour for -freestyle lines (default #12141a; needs -freestyle) |
| `-freestyle-width pixels` | `1.5` | anti-aliased ink line width in pixels for -freestyle (default 1.5; needs -freestyle) |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-gain r,g,b` |  | Blender Color Balance highlight gain RGB r,g,b (default 1,1,1) |
| `-gamma gamma` |  | display gamma override (positive, e.g. 2.2; 0 uses exact sRGB OETF or scene value) |
| `-geo lat,lon` |  | observer lat,lon in degrees, north and east positive, for -sun-at |
| `-gif` |  | also write anim.gif from the rendered frames |
| `-gizmos` |  | overlay wireframe gizmos for scene lights (sun/point/spot/area) and non-active cameras |
| `-grid` |  | overlay a depth-tested 1 m floor grid on y=0 with RGB world origin axes (X red, Y green, Z blue) |
| `-guide-style styles` |  | comma-separated composition guide styles: thirds, golden, diagonals, center, safe, passepartout or all (implies -guides) |
| `-guides` |  | overlay composition guides: rule-of-thirds lines, center crosshair, and action/title safe frames |
| `-hdri .hdr` |  | override the scene sky and IBL with an equirectangular .hdr or \`.exr\` \`file\` |
| `-hdri-rotate degrees` |  | rotate the -hdri sky and IBL around world Y in degrees (needs -hdri) |
| `-hdri-strength float` | `1` | IBL intensity multiplier for -hdri (non-negative, default 1; needs -hdri) |
| `-hide ids` |  | comma-separated object ids (and descendants) to hide from rendering |
| `-holdout ids` |  | comma-separated object ids (and descendants) rendered as Blender-style holdout mattes: they still occlude what is behind them but cut an anti-aliased hole in the beauty image and its alpha (needs -transparent, -bg-color or -bg-image) |
| `-ipd metres` | `0.065` | interocular distance in metres between left and right stereo cameras (default 0.065; needs -stereo) |
| `-isolate ids` |  | comma-separated object ids to isolate (render only these objects and descendants, keeping lights and cameras) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift r,g,b` |  | Blender Color Balance shadow lift RGB r,g,b (default 1,1,1; >1 lifts shadows, \<1 deepens) |
| `-light-groups` |  | split direct lighting (diffuse and GGX specular) into separate per-light output images (\<stem>\_light\_\<name>.png or .exr) and record lightGroups in -json |
| `-look look` |  | color management contrast look: none, punchy, high-contrast, medium-high or low-contrast |
| `-look-at x,y,z` |  | aim the camera at world point x,y,z in metres; -orbit circles it |
| `-lookdev-balls` |  | composite Blender-style lookdev calibration spheres (chrome mirror and 18% middle-grey matte) and a 6-chip Color Checker strip into the bottom-right corner |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-lut .cube` |  | apply a 3D .cube LUT \`file\` with trilinear interpolation |
| `-matcap preset` |  | MatCap preset (clay, pearl, chrome, normal) or PNG/JPEG sphere-map image file for -shading matcap |
| `-mist-depth metres` |  | depth range in metres over which the mist AOV pass ramps from 0 to 1 (0 auto-fits to camera/scene bounds) |
| `-mist-falloff curve` | `quadratic` | mist AOV pass falloff curve: quadratic (default) or linear |
| `-mist-start metres` |  | camera distance in metres where the mist AOV pass starts (0 auto-fits to scene bounds) |
| `-motion-blur N` | `1` | sub-frame motion-blur samples N per frame (1-64, 1 disables motion blur; needs -anim). CPU time grows linearly with N; small frames render up to 4 sub-frames in parallel, so their wall-clock time grows more slowly |
| `-motion-path ids` |  | comma-separated object ids whose animated world-space path is drawn over the rendered image (needs -anim) |
| `-mp4` |  | also write anim.mp4 with ffmpeg, which must be on PATH; the frames must be consecutive |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-o dir` |  | output dir (default out/\<scene name>) |
| `-onion-skin N` |  | composite N previous frames (blue-cyan) and \`N\` next frames (green-orange) behind the current frame with exponential opacity falloff (0 disables; needs -anim) |
| `-only list` |  | render only the frames in this comma-separated list, such as 1,7,13, under their own numbers |
| `-orbit az,el[,dist]` |  | free orbit camera az,el\[,dist\] in degrees (azimuth 0=+Z, elevation -89..89, optional radius metres) circling -look-at, else the centre of the scene or -frame-object, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera and -view |
| `-panorama mode` |  | panoramic projection mode: equirect renders a 360x180 equirectangular image from 6 cube faces of ceil(W/pi) px (needs 2:1 -size) |
| `-passepartout opacity` | `0.5` | dimmed outer border opacity in \[0, 1\] outside the action-safe frame (default 0.5 when passepartout is enabled; implies -guides) |
| `-passes passes` |  | comma-separated AOV passes to write in one run (beauty, unlit, depth, normal, id, ao, position, uv, material-id, mist, roughness, metallic, emission, albedo, diffuse, specular, velocity/motion, cryptomatte, variance, or all); writes \<out>.\<pass>.png or packs all passes as named channels into one file when -format exr, and records idMap/materialIDMap/cryptomatteManifest when id/material-id/cryptomatte are included |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto (bake at authored pose, cached by scene hash) or off |
| `-range A:B` |  | render frames A:B only, 1-based and inclusive |
| `-region X,Y,W,H` |  | crop render to sub-rectangle X,Y,W,H in output pixels (0 \<= X,Y; W,H > 0; inside -size), matching full-frame projection and shadows |
| `-renderer backend` | `raster` | renderer backend: raster (software GPU) or pathtrace (offline path tracer with optional GPU traversal. Explicit -device gpu also batches supported direct lighting and shadows on hardware) |
| `-saturation multiplier` | `1` | color saturation multiplier (non-negative, default 1; 0 grayscale, >1 more vivid) |
| `-seed seed` | `1` | path tracer deterministic random seed (positive; needs -renderer pathtrace) |
| `-shading mode` | `lit` | shading mode: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv (UV checker), matcap, ao, weights (skin weights, a colour per joint), texel-density (px/m heatmap) or overdraw (per-pixel triangle coverage heatmap) |
| `-shadow-catcher` |  | composite an invisible ground plane at the scene's bottom that catches directional and contact shadows as dark alpha over transparent backgrounds (needs -transparent, -bg-color or -bg-image) |
| `-shadow-catcher-opacity float` | `0.65` | maximum shadow alpha in (0, 1\] for -shadow-catcher (default 0.65; needs -shadow-catcher) |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-sharpen strength` |  | unsharp-mask sharpen strength in \[0, 1\] (0 disables) |
| `-sheet` | `true` | write contact.png, every rendered frame in a grid labelled with its number |
| `-shutter F` | `0.5` | shutter open fraction F of one frame interval (0 \< F \<= 1; needs -anim) |
| `-size WxH` | `960x540` | output size WxH. On -device cpu, NSGo's software GPU uses every core and a frame costs as much for its triangles as for its pixels: 16,000 triangles at 480x270 take a few seconds, 540,000 about a minute |
| `-skeleton` |  | overlay X-ray armature bones and joint diamonds for skinned rigs (or parent-child rig links) |
| `-sky model` |  | override the scene sky and IBL with a procedural physical sky model: nishita (Cycles Rayleigh + Mie + ozone atmosphere); excludes -hdri |
| `-sky-preset preset` |  | Nishita physical sky preset: noon, golden-hour, sunset, overcast or twilight (implies -sky nishita) |
| `-sky-sun` | `true` | add a matching directional sun light for -sky nishita (default true; needs -sky nishita or -sky-preset) |
| `-spp N` | `64` | path tracer samples per pixel N (1-65536; needs -renderer pathtrace) |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu |
| `-stamp` |  | burn a metadata strip (scene, size, frame/time, camera, shading) into the bottom of the frame |
| `-stereo mode` |  | stereoscopic 3D mode: sbs (side-by-side 2WxH), tb (top-bottom Wx2H) or anaglyph (red-cyan WxH) |
| `-studio` |  | override scene lighting with a calibrated 3-point studio lookdev rig (warm key, cool fill, back rim) and neutral backdrop |
| `-studio-preset preset` |  | studio lighting preset: 3-point, rembrandt, rim, product, outdoor, dramatic or flat (implies -studio) |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees (needs -studio or -studio-preset) |
| `-sun-at YYYY-MM-DDThh:mm±hh:mm` |  | place the sun at a local date and time with its UTC offset, YYYY-MM-DDThh:mm±hh:mm (or Z), seen from -geo; north is -Z and east +X; excludes -sun-elevation and -sun-azimuth |
| `-sun-azimuth degrees` | `135` | sun azimuth angle in degrees (0..360, default 135; needs -sky nishita or -sky-preset) |
| `-sun-elevation degrees` | `25` | sun elevation angle in degrees (-5..90, default 25; needs -sky nishita or -sky-preset) |
| `-target-td px/m` | `512` | target texel density in px/m for -shading texel-density (default 512; needs -shading texel-density) |
| `-td-tex-size px` | `1024` | fallback texture size in px for untextured materials in -shading texel-density (default 1024; needs -shading texel-density) |
| `-tonemap curve` |  | color management view transform curve: none, reinhard, aces, neutral, agx or falsecolor (exposure heatmap) |
| `-transparent` |  | write the background as alpha 0 while preserving lighting; pathtrace renders two passes and requires PNG and a solid sky or inactive sky IBL |
| `-view preset` |  | standard Blender-style viewpoint preset auto-framed to the scene (or -frame-object): front, back, right, left, top, bottom (orthographic) or iso (3/4 perspective); excludes -camera |
| `-vignette amount` |  | smooth radial edge darkening amount in \[0, 1\] (0 disables) |
| `-wireframe` |  | overlay depth-tested 1 px triangle edges on top of the output image (independent of -ss) |
| `-wireframe-color #rrggbb` |  | hex #rrggbb colour for -wireframe edges (default #141820; needs -wireframe) |
| `-wireframe-quads` |  | hide paired interior diagonals of coplanar/low-dihedral quads in -wireframe overlay (like Blender Optimal Display; needs -wireframe) |
| `-workers N` |  | frames rendered at once N, each on its own copy of the scene in memory (0 = GOMAXPROCS, at most 8, for frames of at most 500000 supersampled pixels; 1 renders them one after another); the frames are the same for every N. Scenes whose frames depend on the ones before (smoke domains), -renderer pathtrace, -fast and -panorama render one after another |

## kiln storyboard

Render a storyboard of -anim, a timeline cutscene: one captioned panel per shot, split at its camera cuts or, under a single camera, into even beats, laid out in a grid PNG, with an optional GIF animatic holding each panel for its shot and the shot list in -json.

```sh
kiln storyboard [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-animatic file` |  | also write a GIF animatic to file, holding each panel for its shot's length |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-beats N` | `6` | when one camera holds the whole cutscene, split it into N even panels |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-cols N` | `3` | panels in each row of the sheet, N |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-every N` |  | when one camera holds the whole cutscene, a panel every N frames instead of -beats |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-o file` |  | storyboard sheet PNG file (default out/\<scene name>-storyboard.png) |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `480x270` | size WxH of each panel |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu |

## kiln views

Render a labelled multi-angle turnaround sheet (front, right, back, left, top, iso).

```sh
kiln views [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-cols N` | `3` | number of grid columns N in the sheet |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-dir directory` |  | optional directory to also save each individual \<view>.png tile |
| `-fast` |  | use the multi-core CPU fast high-poly preview rasterizer instead of the full software GPU pipeline |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame n` |  | pose at 1-based frame n of -anim, at t=(n-1)/fps; excludes -t |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-matcap preset` |  | MatCap preset (clay, pearl, chrome, normal) or PNG/JPEG sphere-map image file for -shading matcap |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o file` |  | output labelled sheet PNG file (default out/\<scene name>-views.png) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto or off |
| `-shading mode` | `lit` | shading mode: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `320x240` | size WxH of each view tile; the sheet is -cols tiles wide and as many rows as the views need, with 2 px between tiles, and its labels grow with the tiles |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu |
| `-studio` |  | override scene lighting with a calibrated 3-point studio lookdev rig |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-views string` | `front,right,back,left,top,iso` | comma-separated viewpoints to render (front, back, right, left, top, bottom, iso) |
| `-wireframe` |  | overlay depth-tested 1 px triangle edges on each view |
| `-wireframe-color #rrggbb` |  | hex #rrggbb colour for -wireframe edges (default #141820; needs -wireframe) |

## kiln turntable

Orbit a camera 360 degrees around the scene (or -target) to numbered frames, sheet, GIF or MP4.

```sh
kiln turntable [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-dof-blur px` |  | depth of field maximum blur radius in output px (positive) |
| `-dof-focus id` |  | depth-of-field focus for any camera, including a free one: an object id tracked every frame, or a view distance in metres; any -dof flag keeps the active scene camera's other dof values, else focus 5, range 2, blur 6 |
| `-dof-range metres` |  | depth of field half-width metres either side of the focus over which the blur ramps to its maximum (positive) |
| `-elevation degrees` | `20` | camera elevation angle in degrees (-85 to 85) |
| `-fit sphere` | `sphere` | what the framing keeps in view at every angle: sphere, the bounding sphere, or box, the corners of the bounding box, which fills more of the frame with a tall, flat or long model |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8) |
| `-format format` | `png` | output image format: png, png16, hdr or exr |
| `-fov degrees` | `40` | camera vertical field of view in degrees (10 to 120); the camera moves to keep the framing, so it changes only the perspective |
| `-fps N` | `12` | playback frames per second N for GIF/MP4 (1-240) |
| `-frames N` | `24` | number of evenly spaced 360-degree orbit frames N (2-360) |
| `-fxaa mode` | `auto` | FXAA post-process mode: auto, on or off |
| `-gif` |  | also write a seamlessly looping anim.gif |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights mode` | `auto` | mode of the lights while the camera orbits: world keeps them fixed, camera turns them with the camera so every side is lit as the first frame lights the front, auto is camera when the orbited objects have a skinned or toon-shaded part and world otherwise |
| `-margin M` | `1.15` | camera distance as a multiple M of the distance at which -fit just fits (0.5 to 4): 1 touches the frame edges, below 1 crops |
| `-mp4` |  | also write anim.mp4 with ffmpeg, which must be on PATH |
| `-msaa N` |  | multisample count N, 1 or 4 (0 follows the scene) |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o dir` |  | output dir (default out/\<scene name>-turntable) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto or off |
| `-shading mode` | `lit` | shading mode: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights |
| `-shadow-res texels` |  | directional and spot shadow-map resolution in texels (0 is 512) |
| `-sheet` | `true` | write contact.png with every turntable frame labelled by number |
| `-size WxH` | `480x270` | output size WxH |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio` |  | override scene lighting with a calibrated 3-point studio lookdev rig |
| `-target id` |  | optional object id (and descendants) to orbit instead of the scene's subject: every visible object except planes, such as a floor, ground, wall or backdrop, unless the scene holds nothing else |
| `-transparent` |  | write background as alpha 0 in RGBA PNG (excludes -gif and -mp4) |
| `-variant name` |  | draw a model file with the materials of its KHR\_materials\_variants variant name, as kiln inspect lists them |
| `-wireframe` |  | overlay depth-tested 1 px triangle edges on each frame |
| `-wireframe-color #rrggbb` |  | hex #rrggbb colour for -wireframe edges (default #141820; needs -wireframe) |

## kiln showcase

Render a multi-panel game asset presentation and technical spec sheet.

```sh
kiln showcase [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg-color #rrggbb` | `#1c2028` | hex #rrggbb studio backdrop colour for the hero and studio panels |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame n` |  | pose at 1-based frame n of -anim, at t=(n-1)/fps; excludes -t |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-look look` | `none` | contrast look for the hero panel: none, punchy, high-contrast, medium-high or low-contrast |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-matcap preset` | `pearl` | MatCap preset (pearl, clay, chrome, normal) or PNG/JPEG sphere-map file for the lookdev panel |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o file` |  | output presentation sheet PNG file (default out/\<scene name>-showcase.png) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto or off |
| `-shadow-catcher-opacity float` | `0.65` | maximum shadow alpha in (0, 1\] for the hero ground shadow catcher |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `1280x720` | output showcase sheet size WxH (default 1280x720, min 160x90) |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu |
| `-studio-preset preset` | `3-point` | studio lighting preset: 3-point, rembrandt, rim, product, outdoor, dramatic or flat |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-target-texel-density px/m` | `512` | target texel density in px/m for the texel-density panel |
| `-title title` |  | optional header title stamped on the hero panel (defaults to the asset filename) |
| `-uv-panel mode` | `texel-density` | UV check panel mode: texel-density or uv |

## kiln camtrack

Generate a cinematic Follow-Path + Track-To camera cutscene (\*.cutscene.yaml).

```sh
kiln camtrack [flags] [scene.yaml | model]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle-deg degrees` | `360` | orbit sweep angle in degrees (orbit preset) |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-camera id` |  | camera track id (defaults to the scene's active camera or main\_camera) |
| `-duration seconds` | `4` | cutscene duration in seconds |
| `-ease curve` | `quad-in-out` | Blender easing curve (e.g. linear, sine-in-out, quad-in-out, cubic-out, expo-in-out, back-out) |
| `-elevation degrees` | `18` | camera elevation angle in degrees (-85 to 85) |
| `-focal-mm mm` |  | key the lens as a focal length in mm on a 36x24 mm sensor instead of -fov (the cutscene's focalLength) |
| `-focus-target id` |  | object id the camera keeps in focus, written to the lens sidecar \<stem>.lens.yaml beside -o, since NSGo Game cutscenes have no focus field; export -cameras reads it |
| `-fov degrees` | `45` | vertical field of view in degrees (1 to 179) |
| `-fps frames` | `24` | keyframe sampling rate in frames per second (1-240) |
| `-fstop number` |  | lens aperture as an f-number, written to the lens sidecar beside -o; export -cameras reads it |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | make the camera motion repeat seamlessly (t=duration matches t=0) |
| `-o file` |  | output timeline cutscene file (\*.cutscene.yaml, required) |
| `-points x,y,z;...` |  | semicolon-separated 3D Catmull-Rom control points x,y,z;... (flythrough preset) |
| `-preset name` | `orbit` | camera rig preset name: orbit, dolly, crane, flythrough, handheld, zoom-reveal |
| `-radius r` |  | camera distance r from target (0 auto-frames from scene/model bounds) |
| `-seed seed` |  | deterministic seed for handheld breathing and camera shake Perlin noise |
| `-shake units` |  | Perlin camera shake amplitude in world units (0 disables shake except handheld default) |
| `-start-angle degrees` |  | starting azimuth angle in degrees around +Y (0=+Z, 90=+X) |
| `-target x,y,z` |  | explicit 3D look-at point x,y,z (defaults to scene/model world bounds center) |

## kiln sprite

Bake 3D scenes (static or animated) into a multi-direction transparent spritesheet PNG and an engine-ready JSON atlas for 2D/2.5D games.

```sh
kiln sprite [flags] [<scene.yaml>]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene (\*.cutscene.yaml) to bake every frame of per direction: one file, or repeat as name=file to put several clips in one atlas, their frames and tags named \<name>\_\<direction> |
| `-atlas-format format` | `texturepacker` | atlas JSON format: texturepacker (TexturePacker JSON Hash with Aseprite meta.frameTags per clip and direction and meta.slices for -points), which NSGo Game's sprite.LoadAtlas and most engines read, or kiln (every frame with its subject, clip, direction, points and boxes) |
| `-cutout view` |  | cut a rigged character into a 2D cutout skeleton seen from the view side (facing right) or front: each bone's part (the triangles it weighs most) drawn alone in the rest pose and packed on \<out>.png, the bones at their joints projected orthographically, and every glTF clip of the model projected onto them (rotations by their twist about the view axis), written as a Spine 4 skeleton (\<out>.spine.json and \<out>.atlas) and an NSGo Game rig (\<out>.skel.yaml with the TexturePacker atlas \<out>.json); the rest pose fits -size (default 512x512 here) less -margin, or -ppm sets the scale, and -fps sets how often clips are keyed |
| `-depth-map` |  | bake a pixel-aligned companion linear depth-map spritesheet (\<out>\_depth.png) with alpha matching the beauty sprite and record depthAtlas in the atlas JSON |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-dirs N` | `8` | number of evenly spaced azimuth directions N (1, 2, 4, 8 or 16) |
| `-dither` |  | ordered (4x4 Bayer) dithering when mapping to -palette |
| `-elevation degrees` | `30` | camera elevation angle in degrees (-85 to 89) |
| `-emission-map` |  | bake a pixel-aligned companion spritesheet of the emission pass (\<out>\_emission.png): each pixel's emissive colour (glTF emissiveFactor times emissiveTexture) as sRGB clipped at 1, black where nothing glows, with alpha matching the beauty sprite, and record emissionAtlas in the atlas JSON |
| `-filter filter` | `area` | -pixel-art downsample filter: area (mean of each NxN block) or nearest (its centre pixel) |
| `-fit` | `true` | frame each subject tightly: one scale for all its directions and frames, the largest at which its posed vertices fit each cell less -margin, with the ground anchor at the same pixel of every cell (orthographic only; -fit=false frames its bounding sphere) |
| `-fov degrees` | `35` | perspective camera vertical FOV in degrees (used when -ortho=false) |
| `-fps N` | `12` | frames per second N of -anim (1-240) |
| `-hide ids` |  | comma-separated object ids to hide |
| `-hitboxes ids` |  | comma-separated object ids whose projected bounding box every frame records (rectangles in frame shapes, in this order) |
| `-impostor N` |  | bake an NxN octahedral impostor grid (2-32) tightly fitted to the bounding sphere instead of azimuth -dirs |
| `-impostor-mode mode` | `hemi` | octahedral mapping mode for -impostor: hemi (upper hemisphere) or full (full unit sphere) |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | mark every clip as looping in the atlas JSON, or with -loop=name,... only those clips; the others play once |
| `-margin N` | `1` | -fit: pixels N kept clear around the subject on every side of a cell |
| `-mask-map` |  | bake a pixel-aligned companion mask spritesheet (\<out>\_mask.png) packing R = metallic, G = roughness, B = material id (the index + 1 of the material among those of its scene file, 0 where nothing is drawn, at most 255) and A = the beauty sprite's alpha, and record maskAtlas and maskChannels in the atlas JSON |
| `-mirror` |  | render only the directions left of the front and record those right of it as flipX frames that reuse the mirrored pixels; for subjects symmetric left to right |
| `-motion-range string` | `auto` | per-frame offset, as a fraction of the cell, at the edge of the -motion-vectors encoding (> 0), or auto for the smallest that holds every offset |
| `-motion-vectors` |  | -anim: also bake \<out>\_motion.png of each pixel's screen-space motion to the next frame of its clip (from the last frame of a looping clip to its first), encoded as kiln smokesim's: R and G = 0.5 + offset right and down per frame / (2 \* -motion-range); a -mirror frame shares its source's vectors, so negate R where it is drawn flipped |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-normal-map` |  | bake a pixel-aligned companion camera-space normal-map spritesheet (\<out>\_normal.png) with alpha matching the beauty sprite and record normalAtlas in the atlas JSON |
| `-o file` |  | output spritesheet PNG file (default out/\<scene name>-sprite.png, or out/subjects-sprite.png without a scene); writes sibling .json atlas |
| `-ortho` | `true` | use orthographic projection for uniform isometric/top-down sprite scale (false uses perspective -fov) |
| `-outline #rrggbb` |  | -pixel-art 1px outline colour #rrggbb drawn around each sprite's opaque pixels |
| `-oversample N` | `4` | internal render factor N (1-8) of -pixel-art |
| `-palette N` |  | -pixel-art palette: a colour count N (2-256) chosen by median cut over the whole sheet, or a fixed palette file (.hex, one RRGGBB per line, GIMP .gpl, JASC .pal, or .png of its colours) |
| `-pixel-art` |  | pixel-art sprites: render each cell -oversample times larger, shrink it with -filter, and make every pixel fully opaque or fully transparent; enables -palette, -dither and -outline |
| `-points names` |  | comma-separated object ids or bone names projected into every frame as named points (meta.slices in the TexturePacker atlas, which sprite.LoadAtlas reads as Frame.Point) |
| `-pot` |  | round the sheet's width and height up to powers of two |
| `-ppm N` |  | -fit scale for every subject: pixels per metre N, or shared for the largest at which every subject fits (default each subject's own) |
| `-shading mode` | `lit` | shading mode: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights |
| `-size WxH` | `64x64` | per-frame sprite cell size WxH |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-start-angle degrees` |  | azimuth angle in degrees of direction 0 (0 = +Z front) |
| `-studio` |  | override scene lighting with a calibrated 3-point studio lookdev rig (one rig for subjects from different scene files) |
| `-subjects subjects` |  | comma-separated subjects to pack into one atlas, each framed alone under the same cameras and named by its id: object ids of the scene, or scene and model files (named by file name; the scene argument is then optional) |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-transparent` | `true` | write background as alpha 0 in the spritesheet PNG |
| `-trim` |  | crop each frame to its opaque pixels and pack the frames in rows; the atlas gives each frame's place in its cell as trim |
| `-workers N` |  | cells rendered at once N, each on its own copy of the scene in memory (0 = GOMAXPROCS, at most 8; 1 renders them one after another); the sheet is the same for every N |

## kiln animimpostor

Bake a skinned model's glTF clips into animated impostor flipbook atlases (albedo, normal, depth) over yaw or octahedral views, with a card mesh, an NSGo Game scene and the JSON a game shader picks views and frames by.

```sh
kiln animimpostor [flags] <rig.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutoff cutoff` | `0.5` | card material's alpha mask cutoff (0-1) |
| `-clips names` |  | comma-separated embedded glTF clip names to bake, in atlas order (default every clip) |
| `-depth` |  | bake a linear depth atlas (depth.png) through the bounds sphere, for parallax and depth-offset blending |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-elevation degrees` |  | yaw views' elevation in degrees (-85 to 85) |
| `-fps rate` |  | sample every clip at rate frames per second instead of -frames (0 uses -frames) |
| `-frames N` | `8` | frames N per clip (1-256), spread over the clip and stopping a step short of a looping clip's end |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ktx2` |  | also write every atlas page as a UASTC KTX2 texture with mipmaps |
| `-layout layout` | `yaw` | view layout: yaw (-views cameras around the vertical axis at -elevation, for upright characters on an axial card), hemi (an N x N upper-hemisphere octahedral grid) or octa (an N x N full-sphere octahedral grid) |
| `-loop names` | `auto` | which clips loop: auto (those whose last pose, root travel aside, matches the first), all, none, or comma-separated clip names |
| `-margin N` | `1` | pixels N kept clear around the character in every cell |
| `-max-atlas pixels` | `4096` | largest atlas page edge in pixels (16-16384); frames that do not fit go on more pages, the layers of a texture array |
| `-mesh mesh` | `quad` | card mesh written as impostor.glb: quad (one card facing +Z), cross (two crossed cards) or none; the pivot is at the origin |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-normal` | `true` | bake a camera-space normal atlas (normal.png) with the albedo's alpha |
| `-o directory` |  | output directory (default out/\<name>-animimpostor) |
| `-root-motion mode` | `in-place` | root travel mode: in-place keeps the root's X and Z at rest in every cell and writes each frame's travel to the JSON, keep leaves it in the cells |
| `-root-node name` |  | root node name whose travel is root motion (default the one kiln animrootmotion picks: the highest node with a translation channel, root before hips) |
| `-scene` | `true` | write impostor.scene.yaml, an NSGo Game scene with one card per clip drawn by the animated WGSL shader (shaders/kiln\_anim\_impostor.wgsl through impostor.material.yaml), each card's tint its playhead; needs a -mesh |
| `-scene-sprites` |  | write the scene with sprite3d flipbooks of each clip's front view from strips/ instead, which play by themselves without a game setting their playhead |
| `-shader targets` |  | comma-separated runtime animated impostor shader targets to write, with the bake's views, framing, pages and clips filled in: unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader); each plays a clip and time set per instance |
| `-shader-blend` | `true` | blend the two nearest yaw views in the shaders instead of picking the nearest (hemi and octa grids always blend three) |
| `-shader-out directory` |  | output directory for -shader files (default \<-o>/shaders) |
| `-shading mode` | `lit` | albedo shading mode: lit, or unlit for base colour only; any kiln render -shading |
| `-size WxH` | `64x128` | cell size WxH in pixels (default 64x128 for yaw, 64x64 for hemi and octa) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio` |  | light the bake with a calibrated 3-point studio rig instead of the scene's lights |
| `-views N` | `8` | yaw view count N (1-64), or the hemi or octa grid's N (2-32) |

## kiln icon

Bake tightly-framed 2D RPG/inventory item icons with optional outline, drop shadow and rarity frames, one per item of an NSGo Game inventory catalog, or a game's achievement and trophy icons.

```sh
kiln icon [flags] <file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | dir> | -catalog <items.yaml> | -achievement <manifest>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-achievement file` |  | achievement manifest file (YAML or JSON, keys in kiln spec achievements): draw each achievement's unlocked and locked icons at -platform's sizes into -out-dir, with achievements.json listing them; -rarity is the default rarity |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-catalog file` |  | NSGo Game inventory item catalog file: bake one icon per item into -out-dir, the directory the game's asset: URIs name, at its icon's asset: path or icons/\<id>.png |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-drop-shadow` |  | add a soft offset drop shadow behind the item |
| `-format format` |  | achievement icon format, png or jpg (steam and generic only; default png) |
| `-fov degrees` | `35` | vertical field of view in degrees (10-90) |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-glyph` |  | draw a padlock badge on locked achievement icons |
| `-locked look` | `gray` | locked achievement look: gray (no colour, darker), dim (a little colour, darker still) or silhouette (the item's shape in near black) |
| `-model-map file` |  | YAML file mapping item ids to model or scene paths, relative to the file, that replace -models' lookup for those items |
| `-models directory` |  | directory of the catalog's models, each named \<id>.glb, .gltf, .obj, .fbx, .vox, .sculpt.yaml, .cad.yaml, .assembly.yaml or .scene.yaml, the first found in that order (default the catalog's directory) |
| `-msaa N` |  | multisample count N, 0 (scene default), 1 or 4 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o file` |  | output icon PNG file for single-file mode (default out/\<name>-icon.png) |
| `-out-dir directory` |  | output directory for batch mode (or single-file mode without -o) |
| `-outline pixels` |  | silhouette ink outline thickness in pixels (0-32, 0 disables) |
| `-outline-color #rrggbb` | `#000000` | hex #rrggbb silhouette outline colour |
| `-pad float` | `0.12` | fractional margin on each side of the framed item (0 to 0.45) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pitch degrees` | `20` | camera elevation angle in degrees (-89 to 89) |
| `-platform preset` | `steam` | achievement store preset: steam (256x256, \<id>\_ACHIEVED and \<id>\_UNACHIEVED), xbox (1920x1080 PNG), playstation (240x240 PNG) or generic (256, 128 and 64) |
| `-rarity tier` | `none` | optional RPG rarity backdrop and rounded border tier: none, common, uncommon, rare, epic or legendary |
| `-rewrite file` |  | also write the catalog to file, which may be the catalog itself, with each baked item's empty icon set to its asset: URI |
| `-roll degrees` |  | camera roll angle in degrees around the view axis (e.g. 35 for diagonal weapons) |
| `-sheet file` |  | also write a contact sheet PNG file of every achievement, unlocked beside locked, at the first size |
| `-size pixels` | `256` | square icon width and height in pixels (16-4096) |
| `-sizes sizes` |  | comma-separated achievement icon sizes, each N or WxH, replacing -platform's; more than one adds \_\<W>x\<H> to the names |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio-preset preset` | `product` | studio lighting preset: product, 3-point, rembrandt, rim, outdoor, dramatic or flat |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-trim` | `true` | auto-crop empty alpha margin and scale/center the item inside (1 - 2\*pad) of the canvas |
| `-yaw degrees` | `35` | camera azimuth angle in degrees around world Y |

## kiln appicon

Render an app icon set from a model: the shared 1024 PNG, a macOS tile and .icns, watchOS, Windows, Linux, Android adaptive layers with monochrome and legacy bitmaps, Apple TV brand assets, and the nsgo.yaml icon section naming them.

```sh
kiln appicon [flags] <file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg spec` | `#f4f6f8,#d5dbe3` | background spec: none, a #rrggbb colour, #top,#bottom for a vertical gradient, or a PNG or JPEG image cropped to cover; layers a platform needs opaque take white under none |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-fov degrees` | `35` | vertical field of view in degrees (10-90) |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-msaa N` |  | multisample count N, 0 (scene default), 1 or 4 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o directory` |  | output directory (default out/\<name>-appicon) |
| `-outline pixels` |  | silhouette ink outline thickness in pixels at 1024 (0-32, 0 disables) |
| `-outline-color #rrggbb` | `#000000` | hex #rrggbb silhouette outline colour |
| `-pad float` |  | fractional margin on each side between the subject and every output's safe area (0 to 0.45) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pitch degrees` | `20` | camera elevation angle in degrees (-89 to 89) |
| `-preview sheet` |  | also write a PNG contact sheet of every output, the Android safe zone and the circle, squircle, rounded square and teardrop masks |
| `-render-size pixels` | `1024` | edge in pixels of the square render every output is scaled from (256-4096) |
| `-roll degrees` |  | camera roll angle in degrees around the view axis |
| `-shadow` |  | add kiln icon's soft offset drop shadow behind the subject (never on the monochrome layer) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio-preset preset` | `product` | studio lighting preset: product, 3-point, rembrandt, rim, outdoor, dramatic or flat |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-yaml file` |  | write the nsgo.yaml icon section to file, with paths relative to its directory, instead of printing it |
| `-yaw degrees` | `35` | camera azimuth angle in degrees around world Y |

## kiln storeart

Render store capsule art: Steam's header, small, main and vertical capsules, page background, library capsule, hero and logo, Steam Community trading cards, profile backgrounds, emoticons, badges and icons, itch.io's cover and Google Play's feature graphic, at their exact sizes with the logo inside each safe area, a manifest and store rule warnings.

```sh
kiln storeart [flags] <file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg spec` | `scene` | background spec: scene (the scene's own environment, rendered from each framing camera), a #rrggbb colour, #top,#bottom for a vertical gradient, or a PNG or JPEG image cropped to cover, behind the subject lit by -studio-preset |
| `-cards N` | `5` | trading cards N (5-15) for -stores steam-community, each from a camera turned further around the subject |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-font file` |  | TrueType or OpenType file for -title (default Go Bold) |
| `-fov degrees` | `35` | vertical field of view in degrees (10-90) |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-logo string` |  | the game's logo, a PNG with a transparent background (or a JPEG), trimmed to its visible pixels |
| `-msaa N` |  | multisample count N, 0 (scene default), 1 or 4 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o directory` |  | output directory (default out/\<name>-storeart) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pitch degrees` | `12` | camera elevation angle in degrees (-89 to 89) |
| `-preview sheet` |  | also write a PNG sheet of every asset with its safe area outlined |
| `-scale fraction` | `1` | key art render resolution as a fraction (0.05-1) of what the largest asset needs; outputs keep their exact sizes |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-stores stores` | `steam,itch,play` | comma-separated stores to render: steam, steam-community (Steam's trading cards, profile backgrounds, emoticons, badges and app and shortcut icons), itch and play |
| `-studio-preset preset` |  | studio lighting preset (product, 3-point, rembrandt, rim, outdoor, dramatic or flat); default product with a colour or image -bg, and the scene's own lights with -bg scene |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-target id` |  | object id (and descendants) to frame as the subject instead of the whole scene; a scene with a ground or sky needs it |
| `-title text` |  | draw the logo from this text when there is no -logo |
| `-title-color #rrggbb` | `#ffffff` | hex #rrggbb fill of the -title letters |
| `-title-outline #rrggbb` | `#14181f` | hex #rrggbb edge around the -title letters |
| `-yaw degrees` | `30` | camera azimuth angle in degrees around world Y |

## kiln sky

Generate a Cycles-style Nishita physical atmosphere equirectangular skybox (.hdr, .exr or .png).

```sh
kiln sky [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-air-density multiplier` | `1` | Rayleigh air molecule density multiplier (0..10) |
| `-altitude metres` |  | observer altitude above sea level in metres (0..60000) |
| `-dust-density multiplier` | `1` | Mie aerosol and dust density multiplier (0..10) |
| `-exposure EV` |  | exposure compensation in EV stops for .png tone-mapping |
| `-geo lat,lon` |  | observer lat,lon in degrees, north and east positive, for -sun-at |
| `-ground-albedo r,g,b` |  | below-horizon diffuse ground bounce RGB r,g,b in \[0,1\] (default 0.18,0.16,0.14) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output equirectangular skybox file (.hdr, .exr or .png; required) |
| `-ozone-density multiplier` | `1` | stratospheric ozone absorption density multiplier (0..10) |
| `-preset preset` |  | sky atmosphere preset: noon, golden-hour, sunset, overcast or twilight (explicit sun/atmosphere flags override) |
| `-size WxH` | `512x256` | output skybox size WxH (default 512x256) |
| `-sun-at YYYY-MM-DDThh:mm±hh:mm` |  | place the sun at a local date and time with its UTC offset, YYYY-MM-DDThh:mm±hh:mm (or Z), seen from -geo; north is -Z and east +X; excludes -sun-elevation and -sun-azimuth |
| `-sun-azimuth degrees` | `135` | sun azimuth angle in degrees (0..360; 0=+X, 90=+Z) |
| `-sun-disc` | `true` | render the visible solar disc with limb darkening |
| `-sun-elevation degrees` | `25` | sun elevation angle above the horizon in degrees (-5..90) |
| `-sun-intensity scale` | `1` | direct solar disc and sun intensity scale (non-negative) |
| `-sun-size degrees` | `0.545` | angular diameter of the solar disc in degrees (default 0.545) |
| `-tonemap curve` | `aces` | tone-mapping curve for .png output: none, reinhard, aces, neutral, agx or falsecolor |

## kiln mood

Apply a calibrated game-environment atmosphere, lighting and look preset to a scene YAML.

```sh
kiln mood [flags] [scene.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fog multiplier` | `1` | fog strength multiplier (>= 0; 0 disables fog) |
| `-intensity multiplier` | `1` | light and ambient intensity multiplier (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list available atmosphere presets and exit |
| `-o file` |  | output scene YAML file (default out/\<name>-\<preset>.scene.yaml; '-' writes YAML to stdout; may be the input path for atomic in-place rewrite) |
| `-post level` | `none` | post-processing level: none keeps the scene's own, preset writes the preset's calibrated profile (colour grade LUT, glow, vignette, lens), subtle and strong scale it (none, subtle, preset, strong) |
| `-preset preset` |  | atmosphere preset: dungeon, forest, desert, cyberpunk, snow, sunset, horror |

## kiln ibl

Bake PBR IBL assets: L2 SH9 irradiance, diffuse irradiance map, GGX prefiltered specular mips and BRDF LUT.

```sh
kiln ibl [flags] [env.hdr|.exr]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brdf-lut file` |  | output 2D split-sum GGX BRDF integration LUT file (.png or .exr) |
| `-exposure EV` |  | exposure compensation in EV stops for .png tone-mapping |
| `-irradiance file` |  | output diffuse irradiance equirectangular map file (.hdr, .exr or .png) |
| `-irradiance-size WxH` | `64x32` | diffuse irradiance map size WxH (default 64x32) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lut-size pixels` | `128` | width and height in pixels for -brdf-lut (16-1024) |
| `-mips levels` | `5` | number of GGX prefilter roughness mip levels (1-10) |
| `-prefilter-dir directory` |  | output directory for GGX prefiltered specular roughness mip chain (mip\_0..mip\_N) |
| `-prefilter-format format` | `hdr` | image format for prefiltered mips in -prefilter-dir: hdr, exr or png |
| `-prefilter-size WxH` | `128x64` | base (mip 0) resolution WxH for -prefilter-dir (default 128x64) |
| `-samples samples` | `64` | Hammersley GGX importance samples per texel for prefilter and BRDF LUT (1-4096) |
| `-sky-preset preset` |  | generate a Nishita physical sky preset (noon, golden-hour, sunset, overcast or twilight) instead of reading an environment file |
| `-sky-size WxH` | `256x128` | equirectangular resolution WxH when generating a sky via -sky-preset (default 256x128) |
| `-tonemap curve` | `aces` | tone-mapping curve for .png irradiance/prefilter outputs: none, reinhard, aces, neutral, agx or falsecolor |

## kiln probes

Place a 3D GI light-probe grid over a level and bake deterministic L2 SH9 irradiance (.json and optional debug .glb); with -reflection, also place and bake reflection probes into scene data.

```sh
kiln probes [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bounces int` | `1` | indirect diffuse GI bounce count (0=sky+emissive, 1=direct lit albedo bounce, >=2=multi-bounce radiosity) |
| `-box-projection` |  | parallax-correct cells placement reflections against their cell box (rooms placement always does) |
| `-cell metres` | `8` | reflection probe cell edge in metres for cells placement |
| `-debug-glb .glb` |  | export a visual debug .glb placing SH9-tinted spheres at every probe location |
| `-floor-offset metres` |  | snap probes to this height in metres above walkable floors (0 disables floor snapping) |
| `-format format` | `hdr` | reflection cubemap format: hdr (Radiance 6x1 strip the scene's reflectionProbe names; NSGo Game prefilters it on load) or ktx2 (RGBA16F cube of the prefiltered mips) |
| `-grid nx,ny,nz` |  | explicit probe grid counts nx,ny,nz (overrides -spacing) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max x,y,z` |  | explicit maximum world-space volume corner x,y,z (defaults to scene bounds) |
| `-min x,y,z` |  | explicit minimum world-space volume corner x,y,z (defaults to scene bounds) |
| `-o file` |  | output engine-ready probe grid JSON file; with -reflection, the directory of the baked cubemaps and light probe data |
| `-probe-radius metres` |  | debug sphere radius in metres for -debug-glb (0 auto-scales from spacing) |
| `-prune-inside` | `true` | prune probes buried inside solid walls or beneath terrain |
| `-reflection placement` |  | also place and bake reflection probes: placement rooms (one per kiln portal room), cells (a -cell grid over the level, skipping cells without geometry) or auto (rooms with -rooms-from, else cells) |
| `-rooms-from file` |  | kiln portal -o graph file whose rooms place the reflection probes (rooms without it builds the graph with kiln portal's defaults) |
| `-samples int` | `64` | deterministic Fibonacci-sphere rays traced per probe |
| `-size texels` | `128` | reflection cubemap face edge in texels, 1 to 1024 |
| `-sky-preset preset` |  | Nishita physical sky preset (noon, golden-hour, sunset, overcast or twilight) for sky rays and sun bounce |
| `-spacing metres` | `2` | 3D probe grid spacing in metres |
| `-write-scene` |  | add a reflectionProbe object per baked probe and the light probe grid as lightProbeGrid data to the scene file, replacing the objects an earlier run added |

## kiln material

Render a standalone Blender-style shader ball preview of a \*.material.yaml file or procedural PBR preset under calibrated 3-point studio lighting, or export a model's materials as engine-native assets.

```sh
kiln material [flags] [file.material.yaml | -export engines model.glb]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-adaptive float` |  | relative RGB standard error target (0 disables, up to 1, earliest stop at 24 samples, -spp sets the cap, needs -renderer pathtrace) |
| `-bounces N` | `3` | path tracer indirect bounces N (0-64; needs -renderer pathtrace) |
| `-color #rrggbb` |  | optional hex base color override #rrggbb (needs -preset) |
| `-crevice-grime float` | `-1` | optional crevice grime intensity in \[0, 1\] (needs -preset) |
| `-denoise` |  | apply edge-stopping denoiser (needs -renderer pathtrace) |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-edge-wear float` | `-1` | optional edge wear intensity in \[0, 1\] (needs -preset) |
| `-export engines` |  | export the materials of a .glb as native assets for the engines unity-urp, unity-hdrp, godot, unreal, mtlx, nsgo (comma-separated) instead of rendering a preview |
| `-exposure EV` |  | color management exposure compensation in stops EV |
| `-height-depth metres` | `0.02` | -export nsgo -height-map: relief depth in metres, black to white, which each material's heightMap.scale converts to texture repeats by the material's texel scale on the model |
| `-height-map glob=file` |  | -export nsgo: parallax height maps by material name, glob=file pairs such as 'Brick\*=bricks\_height.png' (PNG or JPEG, red white at the surface and black deepest, as kiln's tex\* commands write them), written as the NSGo Game materials' heightMap |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-mtlx-shader shader` | `openpbr` | MaterialX surface shader of -export mtlx: openpbr or standard\_surface |
| `-o file` |  | output PNG file (default out/\<material name>-preview.png) |
| `-out-dir directory` |  | output directory for -export: textures/, one directory per engine and materials.json (default out/\<model>-materials) |
| `-preset preset` |  | procedural PBR surface preset to synthesize and preview instead of a \*.material.yaml file (brushed-metal, painted-metal, leather, wood, fabric, stone, brick, tiles, planks, cobblestone, metal-plate, stylized-flat, stylized-toon) |
| `-renderer backend` | `raster` | renderer backend: raster or pathtrace (offline path tracer with optional GPU traversal. Explicit -device gpu also batches supported direct lighting and shadows on hardware) |
| `-root dir` |  | project root dir for resolving textures inside the material file (default auto-detected) |
| `-scale multiplier` | `1` | procedural pattern frequency multiplier (> 0; needs -preset) |
| `-seed seed` |  | procedural texture random seed (needs -preset) |
| `-shading-map glob=role` |  | -export: character shading roles by material name, glob=role pairs such as 'Body\*=skin,Eye\*=eye,Lash\*=hair,Teeth=none' (roles skin, eye, hair or none; ahead of extras.kiln\_shading and the roles names imply) |
| `-shape shape` | `sphere` | preview geometry shape: sphere, box, torus, cylinder, capsule or plane |
| `-size WxH` | `480x480` | output preview size WxH |
| `-spp N` | `64` | path tracer samples per pixel N (1-65536; needs -renderer pathtrace) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-tex-size N\|WxH` | `512` | procedural texture size N\|WxH in texels, each side a power of two in 64..4096 (needs -preset) |
| `-tonemap curve` |  | color management view transform curve: none, reinhard, aces, neutral, agx or falsecolor |
| `-toon` |  | -export: write toon materials of kiln's engine toon shaders (as kiln shader -engine writes them) for unity-urp, godot, unreal, nsgo, binding each material's base colour, texture and toon look, instead of the engines' lit materials |
| `-toon-pack dir` |  | -export -toon: kiln shader -type pack output dir whose toon ramp, rim LUT and parameters the toon materials use (default: the default pack's) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in, keeping their textures/ and unity-\* subfolders (default Assets/Kiln/\<model>) |
| `-unitypackage file` |  | -export unity-urp or unity-hdrp: also pack the Unity materials and the textures they sample, each with its .meta, into this .unitypackage file |

## kiln matops

Audit, deduplicate, edit and assign GLB material slots and join rigid parts sharing a material to reduce draw calls.

```sh
kiln matops [flags] list <model.glb> | merge <model.glb> | edit <model.glb> | assign <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha mode` |  | edit: alpha mode: opaque, mask or blend |
| `-basecolor-tex file` |  | edit: PNG or JPEG base color texture file to embed |
| `-color #rrggbb` |  | edit: sRGB base color override #rrggbb or \`#rrggbbaa\` |
| `-double-sided flag` |  | edit: double-sided shading flag: true or false |
| `-emissive #rrggbb` |  | edit: sRGB emissive color override #rrggbb |
| `-emissive-intensity multiplier` | `-1` | edit: emissive intensity multiplier (>= 0) |
| `-join-parts` |  | merge: concatenate compatible static rigid parts sharing a material to reduce draw calls |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match name` |  | edit: material slot name or glob pattern (such as "\*" or "Steel\_\*") |
| `-material *.material.yaml` |  | assign: \*.material.yaml file or existing material slot name |
| `-metallic [0, 1]` | `-1` | edit: metalness override in \[0, 1\] |
| `-normal-tex file` |  | edit: PNG or JPEG tangent-space normal map file to embed |
| `-o file` |  | output GLB file for merge, edit or assign |
| `-orm-tex file` |  | edit: PNG or JPEG ORM (occlusion/roughness/metallic) texture file to embed |
| `-part name` |  | assign: part or node name or glob pattern (such as "Armor\_\*") |
| `-rename name` |  | edit: new name for matched material slot |
| `-roughness [0, 1]` | `-1` | edit: perceptual roughness override in \[0, 1\] |
| `-tol tolerance` | `0.01` | merge: per-channel PBR parameter tolerance (>= 0) |

## kiln parts

List, split by part/material/island, merge and filter GLB model parts.

```sh
kiln parts [flags] list <model.glb> | split <model.glb> | merge <a.glb> <b.glb> [...] | filter <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-by mode` | `part` | split: separation mode: part, material or island |
| `-center-pivot mode` | `none` | split: recenter each split piece's origin (mode: none, bottom or center) |
| `-drop globs` |  | filter: comma-separated part name globs to drop (such as "\*\_Collider,\*\_Helper") |
| `-join-same-material` |  | merge: deduplicate identical materials and join compatible rigid parts sharing a material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep globs` |  | filter: comma-separated part name globs to keep (such as "Head\*,Torso\*") |
| `-o file` |  | merge, filter: output GLB file |
| `-out-dir directory` |  | split: output directory for separated .glb files (default out/\<name>-parts) |

## kiln atlas

Combine multiple GLB materials into a single packed PBR texture atlas and merge static parts into one draw call.

```sh
kiln atlas [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas-dir directory` |  | optional directory to also write standalone basecolor.png, normal.png and orm.png atlas images (and emissive.png, opacity.png with -maps) |
| `-join-parts` | `true` | merge compatible static un-animated rigid parts into a single draw call |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-skins` |  | with -join-parts, also merge skinned parts that share a skeleton, keeping their joints, weights and skin |
| `-maps maps` |  | extra atlas maps beyond basecolor, normal and orm: +emissive,opacity (the leading + is optional) |
| `-margin pixels` | `4` | edge-padding dilation gutter in pixels around each packed tile (>= 0) |
| `-mode mode` | `remap` | mode: remap copies one unit square of each material into its own tile; rebake unwraps a fresh UV0 over every part and bakes each texel through the original UVs and sampler, so tiling materials repeat instead of smearing (power-of-two -size from 64) |
| `-o file` |  | output GLB file (defaults to out/\<model>-atlas.glb) |
| `-size pixels` | `1024` | square atlas resolution in pixels (16-8192) |

## kiln batch

Run a YAML queue of render jobs (multiple cameras, viewpoints, shading modes, lighting overrides or poses), reusing loaded scenes across jobs, and build jobs that build sculpt, assembly or CAD variants over params and seeds side by side and list them in a manifest.

```sh
kiln batch [flags] <jobs.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-continue` |  | continue running remaining jobs after a job fails |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-workers N` |  | build N variants of consecutive build jobs side by side (0: min(GOMAXPROCS, 8)); outputs and the manifest are the same for any N |

## kiln pipeline

Build a YAML pipeline of kiln steps incrementally, rerunning only the steps whose command, inputs or kiln build changed or whose outputs are missing, keyed by content in a manifest beside the file, or print the order its steps run in.

```sh
kiln pipeline [flags] build <file.pipeline.yaml> | graph <file.pipeline.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dry-run` |  | build: print which steps would run and why, running none |
| `-force` |  | build: rerun every selected step, up to date or not |
| `-j N` | `1` | build: run up to N independent steps at once |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-only steps` |  | build: run only these comma-separated steps and the steps they depend on |

## kiln plan

Check a project's NSGo Game asset work plan (assets.plan.yaml) against its files, reporting picked or imported targets that are missing, missing placeholders, targets whose extension or content is not of the item's kind, duplicate targets, imported targets no scene reaches and kiln generator lines naming a command or flag kiln lacks; or fulfil it, running each planned or placeholder item's kiln generator line to write its target and marking it picked, and never running a generator that is not kiln's or a kiln command that reaches a paid or network service.

```sh
kiln plan [flags] [dir | assets.plan.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-batch id` |  | check or fulfil only the batch with this id |
| `-check` |  | check the plan against the project's files |
| `-dry-run` |  | with -fulfil, list the kiln commands that would run, running none and leaving the plan as it is |
| `-fulfil` |  | run the kiln generator line of every planned or placeholder item, mark the items whose target it wrote picked and write the plan back |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |

## kiln bake

Bake global illumination (lightmaps and light probes) for static objects into a \*.lightmaps.yaml sidecar beside the scene.

```sh
kiln bake [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bounces N` | `2` | indirect light bounces N (0 for direct static light only) |
| `-denoise filter` | `atrous` | post-bake denoise filter: atrous, bilateral or none |
| `-directional` |  | also bake companion L1 SH directional lightmap atlases |
| `-format format` | `rgbm` | lightmap atlas format: rgbm or hdr |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-no-probes` |  | skip baking a LightProbeGrid for dynamic objects |
| `-out file` |  | output \*.lightmaps.yaml sidecar file relative to the scene directory (defaults to scene lightmaps: or \<scene>.lightmaps.yaml) |
| `-padding texels` | `2` | chart gutter padding in texels |
| `-res texels` | `512` | lightmap atlas resolution in texels |
| `-samples N` | `64` | path-tracing samples per texel N |
| `-seed seed` | `1` | deterministic path-tracer RNG seed |
| `-texels-per-unit N` | `8` | lightmap texels per world unit N |

## kiln bakemaps

Bake high-poly geometry and materials (or a -low mesh's own surface, with bevelled edges) onto a low-poly mesh as tangent-space/object/world/bent normal, AO, cavity, curvature, thickness, height, position, material-id, basecolor, packed ORM, emissive, opacity, combined, diffuse-light and shadow PBR maps embedded in .glb.

```sh
kiln bakemaps [flags] [high-poly-file]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aa N` | `1` | anti-aliasing samples per texel N (1, 2 or 4) |
| `-ao-distance metres` |  | maximum ambient occlusion ray length in metres (0 auto-computes 15% of diagonal) |
| `-ao-samples N` | `32` | deterministic hemisphere ray samples per texel N for ambient occlusion (1..256) |
| `-bake-to-vcolor map` |  | optional baked map (ao, curvature, thickness, or combined) to sample onto the low-poly mesh's COLOR\_0 vertex colors |
| `-bevel-radius metres` |  | round the hard edges of the baked surface in the normal maps within this many metres, like Blender's Bevel shader node (0 off); with -low and no high-poly input, the low-poly mesh bakes against itself |
| `-bevel-samples N` | `64` | fixed-pattern bevel rays per texel N (8..256; needs -bevel-radius) |
| `-bevel-sharp-angle degrees` |  | bevel only edges whose faces meet at more than this many degrees (0 rounds every edge; needs -bevel-radius) |
| `-bit-depth N` | `8` | standalone map PNG bit depth N (8 or 16; 16 writes 16-bit PNGs to -maps-dir) |
| `-cage file` |  | optional custom cage mesh file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml or \*.sculpt.yaml) with matching -low topology for skew-free ray projection |
| `-cage-offset metres` |  | outward ray origin offset along smoothed low-poly normals in metres (0 auto-computes 2% of high-poly bounding-box diagonal) |
| `-crevice-grime float` | `-1` | optional AO/cavity crevice grime intensity in \[0, 1\] (needs -material-preset) |
| `-decimate ratio` |  | QEM decimation target triangle ratio in (0, 1) when auto-generating the low-poly mesh (excludes -target-tris and -low) |
| `-edge-wear float` | `-1` | optional curvature-driven edge wear intensity in \[0, 1\] (needs -material-preset) |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-id-mode mode` | `material` | what each flat colour of the material-id map stands for: mode material, part (high-poly object) or island (high-poly UV island) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lod-layout layout` | `auto` | layout of a .glb -lods chain: msft lists each node's coarser levels as MSFT\_lod alternates the scene does not draw, which NSGo Game switches on every node; siblings keeps each level as a \<node>\_LOD\<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft; face decals switch with the body they lie on under msft, and NSGo Game draws their finest level |
| `-lods ratios` |  | comma-separated, decreasing triangle ratios in (0, 1\] (e.g. 1.0,0.5,0.25) of a LOD chain: one .glb holding every level as \<node>\_LOD\<n> nodes (see -lod-layout) that share the baked atlas, with a \<file>.import.yaml giving NSGo Game the screen-ratio thresholds |
| `-low file` |  | explicit low-poly target mesh file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml or \*.sculpt.yaml); omitted auto-decimates and unwraps the high-poly input |
| `-maps maps` | `normal,ao,orm,basecolor` | comma-separated PBR maps to bake: normal, object-normal, world-normal, bent-normal, ao, cavity, curvature, thickness, height, position, material-id (id), basecolor, orm, emissive, opacity, combined, diffuse-light, shadow, or all (the default adds emissive and opacity when a high-poly material gives off light or draws alpha) |
| `-maps-dir directory` |  | optional directory to also write standalone PNG files for every baked map |
| `-margin pixels` | `4` | UV island dilation bleed radius in pixels (0..64) |
| `-margin-type type` | `extend` | how margin texels are filled: type extend (grow each island from its border) or adjacent (sample the face across a UV seam in 3D, like Blender's Adjacent Faces) |
| `-match-by-name` |  | match low-poly parts to high-poly parts by base name (stripping \_low/\_high/\_lp/\_hp suffixes) to prevent cross-part ray bleeding |
| `-material-color #rrggbb` |  | optional hex base color override #rrggbb (needs -material-preset) |
| `-material-preset preset` |  | optional procedural PBR preset to synthesize onto the baked AO, curvature and normal maps (brushed-metal, painted-metal, leather, wood, fabric, stone, brick, tiles, planks, cobblestone, metal-plate, stylized-flat, stylized-toon) |
| `-material-scale multiplier` | `1` | procedural pattern frequency multiplier (> 0; needs -material-preset) |
| `-material-seed seed` |  | procedural material random seed (needs -material-preset) |
| `-max-ray-dist metres` |  | maximum inward ray distance beyond the low-poly surface in metres (0 auto-computes from cage offset and diagonal) |
| `-normal-format convention` | `opengl` | green-channel convention of the tangent-space normal and bent-normal PNGs in -maps-dir: opengl (+Y, Blender, Unity, Godot) or directx (-Y, Unreal, CryEngine); the .glb keeps the OpenGL map glTF requires |
| `-o file` |  | output baked .glb file (default out/\<name>-baked.glb, or out/\<name>-baked-lods/\<name>.glb with -lods); with -lods also a directory for \<name>.glb |
| `-preview file` |  | optional studio PBR preview PNG file rendered from the baked low-poly mesh |
| `-protect regions` |  | with the auto low-poly mesh, semicolon-separated regions whose detail decimation keeps finer, each a preset or x,y,z,radius in metres in world coordinates after -repair, -subdivide, -mirror, -smooth, -taper, -twist and -bend have moved the geometry, optionally followed by :weight above 1 (default 3), the factor the region's quadric error is stretched by. Presets: head, a sphere around the top of an upright character; and, from the humanoid landmarks kiln rig fits (a character standing along +Y, facing +Z or -Z), face, hands (both, wrist to fingertips) and character (head, face and hands). E.g. character, head:4;0,0.9,0.1,0.15 |
| `-set-size name=size` |  | comma-separated name=size texel sizes of texture sets (material names or UDIM tiles, e.g. body=2048,hair=1024 or 1001=2048) overriding -size; needs -sets |
| `-sets mode` |  | bake one texture set per low-poly mode: material (one per material) or udim (one per UDIM tile, its UVs moved into 0..1), each with its own \<set>\_\<map> maps and a low-poly material keeping the alpha mode and sidedness of the high-poly materials it samples |
| `-size N` | `1024` | baked texture atlas size N in texels (power of two in 64..4096) |
| `-target-tris N` |  | QEM decimation target triangle count N when auto-generating the low-poly mesh (default 4000 when high-poly exceeds 4000 tris; excludes -decimate and -low) |
| `-thickness-distance metres` |  | maximum inward ray length in metres for thickness maps (0 auto-computes 50% of diagonal) |
| `-tile axes` |  | bake a tileable texture wrapping texture axes x (U), y (V) or xy: the high-poly geometry repeats across the wrapped edges onto a flat plane, -low or one facing +Y over -tile-bounds |
| `-tile-bounds minX,minZ,maxX,maxZ` |  | with -tile and no -low, the tile rectangle minX,minZ,maxX,maxZ in metres (default the high-poly X/Z bounds); the plane sits halfway up the high-poly |
| `-unwrap-uv` |  | generate non-overlapping packed UV charts on an explicit -low mesh |

## kiln cage

Generate a topology-exact smooth-normal baking cage mesh (optionally auto-fitted to enclose a high-poly mesh) for kiln bakemaps -cage.

```sh
kiln cage [flags] <low-poly-file>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-high file` |  | optional high-poly mesh file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml or \*.sculpt.yaml) to auto-fit the cage envelope around |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output cage mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-cage.glb) |
| `-offset metres` |  | base outward extrusion distance along averaged smooth normals in metres (0 defaults to 2% of diagonal without -high, or local auto-fit with -high) |
| `-padding metres` | `0.005` | extra outward safety margin in metres added when auto-fitting to -high |
| `-smooth passes` | `2` | envelope-preserving Laplacian smoothing passes on the per-vertex offset field (0 disables) |

## kiln vat

Bake skinned, morph or rigid-body clips into a Vertex Animation Texture (VAT) bundle (per-vertex, per-piece or per-bone PNG/EXR textures, a static rest-pose GLB with lookup UVs or skin weights, and shader metadata JSON with the decoding math).

```sh
kiln vat [flags] <rig.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bit-depth N` | `16` | VAT PNG channel bit depth N (16 for NRGBA64 or 8 for NRGBA) |
| `-clip name` |  | embedded glTF animation clip name to bake (defaults to the first embedded clip) |
| `-clips names` |  | comma-separated embedded clip names to stack by rows into one texture, listed in vat.json's clip table (excludes -clip) |
| `-delta` |  | encode per-vertex position deltas (posed - rest) instead of absolute posed positions |
| `-format format` |  | texture format: png8, png16, exr-half or exr-float (default png16, or png8 with -bit-depth 8 or -nsgo; bones mode takes exr-half or exr-float, default exr-float) |
| `-fps fps` | `30` | sampling frame rate in fps (1-240) |
| `-frames N` |  | explicit sampled frame count N spanning the clip duration (0 derives N from duration \* fps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-width pixels` | `4096` | maximum VAT texture width in pixels before wrapping vertices onto multiple rows per frame (1-16384) |
| `-mode mode` | `soft` | bake mode: soft writes one texel per vertex (pos and norm textures); rigid writes one texel per rigid piece (pos and rot textures), for rigidbody, fracture or destruct output and node animation; bones writes three texels per bone (a bones texture of skinning matrices) and keeps the mesh's joints and weights, for GPU crowds |
| `-nsgo` |  | also write an NSGo Game player into the bundle's nsgo directory: kiln\_vat.wgsl, a \<name>.material.yaml binding the textures and vat.json's constants, \<name>.glb (the rest-pose mesh as one primitive in texel order), and beside vat.json a \<name>.scene.yaml drawing it; soft mode only, and png8, the default with it, since NSGo Game reads textures at 8 bits |
| `-nsgo-time seconds` |  | playback time in seconds the -nsgo material starts at (its vat\_time param, which a game sets each frame), so kiln render shows that pose |
| `-object id` |  | optional object id (and descendants) to bake instead of the whole scene |
| `-out-dir directory` |  | output directory for the textures, mesh.glb and vat.json (default out/\<name>-vat) |

## kiln project

Paint concept images onto a model's UV atlas, orthographic views or perspective ones through their solved camera: register each view to the model's silhouette, blend the views by facing, fill what none sees, and write a textured .glb with its base colour and coverage maps.

```sh
kiln project [flags] <model> [<file.reference.yaml>]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-delight S` |  | divide the lighting a generator baked into the model's own colour out of it before it fills, by a fit of its brightness to the surface's facing and ambient occlusion per colour region; alone full strength, or -delight=S from 0 to 1; needs -fill original or texture |
| `-face-density F` | `1` | texel density F of the face and eyes over the rest of the atlas (0.25..8), unwrapping the model; needs -parts |
| `-face-eyes` |  | with -face-texture, redraw the front view's eyes into it as art, their lash lines, irises and highlights drawn with edges as sharp as the texture, which is painted at twice its density for them |
| `-face-texture` |  | paint the face into a texture of its own at twice the views' pixel density, written as \<name>-face-basecolor.png, so the eyes, lashes, brows and mouth keep every pixel of the concept; the face is the face and eyes parts with -parts, else the front of the head; excludes -face-density |
| `-feather pixels` | `4` | pixels in from a subject's outline over which its view's weight fades in |
| `-fill mode` | `diffuse` | mode for what the surface no view sees takes: diffuse (the seen colours spread over the mesh), original (the model's own colour at each vertex, such as a sculpt's painted colours) or texture (the model's own texture at each texel, through the UVs it had, such as a generated model's) |
| `-fill-weight W` |  | weight W of the fill against a view's facing weight, 1 head-on: views take over entirely by twice it (0 means 0.15 with -fill texture, else 0.01) |
| `-flatten S` |  | flatten the shading painted into the images, and into the model's own colour that -fill original or texture keeps, with an edge-preserving filter; alone full strength, or -flatten=S from 0 to 1 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-match` | `true` | with -fill texture, move each colour region of the generator's texture towards the views' colours where they paint it, so the two meet without patches; -match=false keeps it |
| `-max-angle degrees` | `78` | largest angle in degrees between the surface and a view that it still paints, fading over the last 12 |
| `-max-rotate degrees` | `4` | registration's turn bound in degrees |
| `-max-scale s` | `0.15` | registration's scale bound s: the scale stays within \[1/(1+s), 1+s\] |
| `-mirror` |  | the subject is mirror-symmetric across x = 0: a right or left view also paints the other side, flipped, when that side has no view of its own |
| `-o file` |  | output textured .glb file (default out/\<model name>-projected.glb); the base colour and coverage maps are written beside it as \<name>-basecolor.png and \<name>-coverage.png |
| `-parts` |  | split a character into hair, skin, face, eyes and cloth parts with a material each, paint each part only from the pixels of a view that show that part, fitted on their own, mend hair and skin colour painted across the hair line, and write \<name>-parts.png |
| `-posterize N` |  | quantise the baked atlas to N colours (2..64), a flat toon palette; 0 keeps it |
| `-register mode` | `similarity` | mode of fitting each view to the model's silhouette before painting: similarity (scale, turn and move), translate, or none |
| `-sharpness k` | `4` | power k of each view's facing weight (normal · view)^k; higher keeps each view to the surface that faces it |
| `-size N` | `1024` | atlas width and height N in texels (a power of two kiln bakemaps accepts) |
| `-uv mode` | `auto` | mode for the UVs painted over: auto (the model's when they fit one atlas, else unwrap), keep, or unwrap (every part into one tightly packed atlas) |
| `-view VIEW=IMAGE` |  | a concept image as VIEW=IMAGE (front, back, right, left, top or bottom), placed so its subject's height matches the model's; repeatable, instead of a reference file |

## kiln assets

Search free model, material and HDRI libraries, download an asset with its licence and hashes, fetch its preview, and manage the API keys some libraries need.

```sh
kiln assets [flags] search <words...> | get <source>:<id> | thumb <source>:<id> | sources | setup | key set|list|remove [source]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-format format` | `glb` | model format: glb converts the download through kiln's model loader, gltf keeps the source's own files |
| `-include-nc-nd` |  | also search and download NonCommercial and NoDerivatives licences, which forbid commercial use or modified copies |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-license families` |  | search only these comma-separated licence families: cc0, public-domain, cc-by, cc-by-sa, cc-by-nd, cc-by-nc, cc-by-nc-sa, cc-by-nc-nd (default the first four) |
| `-limit N` | `10` | search results N to list, 1-100 |
| `-max-mb MiB` | `512` | largest download in MiB, also for what archives expand to |
| `-no-open` |  | key set: never offer to open the key page |
| `-o dir` |  | get: asset dir (default assets/\<source>-\<id>); thumb: PNG file (default out/\<source>-\<id>.png) |
| `-open` |  | key set: open the key page in the browser without asking |
| `-refresh` |  | ignore cached search and metadata responses (cached for 24 hours under \<user cache dir>/kiln/assets) |
| `-res resolution` | `1k` | texture and HDRI resolution: 1k, 2k or 4k |
| `-source source` | `all` | search source: polyhaven, ambientcg, sketchfab, polypizza, smithsonian, nasa, objaverse, fuel, or all: every source that needs no key and those whose key is set |
| `-type type` |  | search only this asset type: model, material or hdri |

## kiln gen

Generate concept images and character turnarounds with an OpenAI-compatible images API and 3D models with Tencent Hunyuan 3D, cached so a rerun never pays twice, each file with a provenance sidecar.

```sh
kiln gen [flags] image <prompt...|file.character.yaml> | turnaround <file.character.yaml|prompt...> | model <front.png|views dir> | keys set|list|remove|base <provider> [url]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-background background` |  | image background: transparent, opaque or auto; left to the model when empty |
| `-base-url URL` |  | provider base URL, overriding KILN\_OPENAI\_BASE\_URL / KILN\_HUNYUAN\_BASE\_URL and kiln gen keys base |
| `-dry-run` |  | print the requests without sending them or reading a key |
| `-faces count` |  | model: target face count, 3000-1500000 (0 is the provider's default) |
| `-force` |  | send the request again even when the output or the cache already holds its result |
| `-format format` | `GLB` | model: result format the provider exports and kiln downloads; GLB is what kiln import and kiln rig read |
| `-front file` |  | turnaround: existing front image file to draw the other views from instead of generating one |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-model model` |  | provider model: an image model such as gpt-image-2 (the default), or hy-3d-3.1 (the default), hy-3d-3.0 or hy-3d-express for model |
| `-no-open` |  | keys set: never offer to open the key page |
| `-o string` |  | image: PNG file (default out/gen/\<prompt hash>.png); turnaround: directory of \<view>.png (default out/\<name>-views); model: .glb file (default \<views dir>.glb or \<front>.glb) |
| `-open` |  | keys set: open the key page in the browser without asking |
| `-pbr` | `true` | model: ask for PBR materials |
| `-poll duration` | `10s` | model: how often to poll the job (duration) |
| `-quality quality` |  | image quality: low, medium, high or auto (default the character's image.quality, else high) |
| `-ref file` |  | reference image file to edit from (/v1/images/edits) instead of generating from the prompt alone; repeatable |
| `-size WxH` |  | image WxH, such as 1024x1536, or auto (default the character's image.size, else 1024x1536) |
| `-timeout duration` | `30m0s` | give up after this duration; a submitted model job is resumed by the next run |
| `-view type=url\|file` |  | model: extra view type=url\|file for Hunyuan's multi\_view\_images (back, left, right, top, bottom, left\_front or right\_front); a local file is published with KILN\_GEN\_UPLOAD\_CMD; repeatable |
| `-views views` |  | turnaround: comma-separated views to draw: front, back, left, right, left\_front, right\_front (default the character's views, else front,back,left,right) |

## kiln tripo

Generate 3D models with Tripo from a prompt, an image or multiview images, cached and with a provenance sidecar like kiln gen, fetch a task by id, show the balance, and sign in by browser or with a pasted key.

```sh
kiln tripo [flags] text <prompt...> | image <file|url> | multiview <front> <left|-> [<back|-> [<right|->]] | task <task_id> | balance | login | logout
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto-size` |  | scale the model to real-world size in metres (auto\_size) |
| `-autofix` |  | image: let Tripo enhance a low-quality image first (enable\_image\_autofix) |
| `-base-url URL` |  | API base URL, overriding KILN\_TRIPO\_BASE\_URL, kiln gen keys base and the region's |
| `-dry-run` |  | print the create request without uploading, sending it or reading a key |
| `-face-limit count` |  | maximum face count (face\_limit), within the model's documented range; 0 leaves it to Tripo |
| `-force` |  | create a new task even when the output or the cache already holds this request's result |
| `-geometry-quality quality` |  | H series geometry quality: standard or detailed |
| `-image-seed int` |  | text: seed of the image Tripo draws from the prompt first (image\_seed) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key` |  | login: read a key from the terminal or stdin instead of signing in in the browser |
| `-model model` | `v3.1-20260211` | Tripo model: H series v3.1-20260211 or v3.0-20250812, or P series P2-20260801 or P1-20260311, which have clean low-poly topology |
| `-negative string` |  | text: what the model should not show, at most 255 characters (negative\_prompt) |
| `-no-wait` |  | login: print the sign-in link and code and return; the next kiln tripo login finishes it |
| `-o string` |  | text, image, multiview: .glb file (default out/tripo/\<operation>-\<request hash>.glb); task: where to write the task's model |
| `-pbr` | `true` | generate PBR material maps |
| `-poll duration` | `2s` | how often to poll the task at first (duration); kiln backs off to 15s while it does not change |
| `-quad` |  | quad mesh; an H series quad mesh comes as FBX, which kiln writes with the .fbx extension and does not load back |
| `-region region` |  | Tripo region the key belongs to: ov (international, openapi.tripo3d.ai) or cn (China mainland, openapi.tripo3d.com); default KILN\_TRIPO\_REGION, TRIPO\_REGION, the region stored at login, else ov |
| `-seed int` |  | geometry seed (model\_seed): the same seed and input give the same mesh |
| `-smart-low-poly` |  | H series: hand-crafted style low-poly topology (smart\_low\_poly) |
| `-texture` | `true` | generate textures; -texture=false gives bare geometry and turns PBR off |
| `-texture-quality quality` |  | texture quality: fast, standard, detailed or extreme (8K, billed extra); Tripo's default is standard |
| `-texture-seed int` |  | texture seed (texture\_seed) |
| `-timeout duration` | `10m0s` | stop waiting after this duration; the task stays at Tripo, and a rerun or kiln tripo task fetches it without paying again |
| `-wait` |  | task: wait until the task ends |

## kiln character

Turn a \*.character.yaml into a game character: generate its turnaround and 3D model or take existing ones, then decimate, texture, give a toon look, rig, add expressions and clips, export glb, vrm and a USD-ready glb, and render a turntable and review sheets, skipping each step whose output is current.

```sh
kiln character [flags] <file.character.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-dry-run` |  | print the plan and the requests it would send, without sending them or reading a key |
| `-force` |  | redo every step, taking the views and the model from the cache when their requests are unchanged |
| `-frames N` | `36` | turntable frames N |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mp4` | `true` | write the turntable as anim.mp4 when ffmpeg is on PATH, else as anim.gif |
| `-o dir` |  | output dir (default out/\<name>) |
| `-poll duration` | `10s` | how often to poll the model job (duration) |
| `-regenerate` |  | redo every step and pay again for the views and the model, ignoring the cache |
| `-size WxH` | `720x960` | turntable and review frame size WxH |
| `-ss N` | `2` | supersampling factor N (1-3) of the turntable and review frames, which also use 4x multisampling; on -device cpu 2 makes a 720x960 frame take about a minute and a half, so lower it there to save time |
| `-timeout duration` | `1h0m0s` | give up after this duration; a rerun resumes a submitted model job |
| `-until step` |  | stop after the step named: views, model, mesh, texture, toon, rig, expressions, clips, export, scene, turntable, review |
| `-view type=url` |  | extra view type=url for the model step, as kiln gen model -view; repeatable |
| `-views views` |  | comma-separated views to draw, overriding the character's views |

## kiln import

Import an external 3D model (.glb, .gltf, .obj, .stl, or .fbx, USD .usda/.usdz, Collada .dae, MagicaVoxel .vox, .ply mesh or Quake/Valve 220 .map level converted to a .glb beside it) into a ready-to-render NSGo Game \*.scene.yaml with an auto-framed camera, lighting and a fading floor, for its own materials or, with -look toon, cel shading; a .map's entities become objects that kiln export -o \<file>.map writes back.

```sh
kiln import [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center` | `true` | center the imported model horizontally at X=0, Z=0 (default false for a .map, whose origin places its level) |
| `-floor` | `true` | add a ground plane under the imported model, wide enough for kiln turntable and fading out before its edge, with its material in \<scene stem>.floor.material.yaml (default false for a .map, which has floors of its own) |
| `-ground` | `true` | place the bottom of the imported model at Y=0 (default false for a .map) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-look look` |  | look of the lights, backdrop and materials: pbr renders the model's own materials under a physically based rig, and is refused for a model whose materials carry toon looks; toon lights it for toon shading and, unless every material of the model carries a toon look of its own (as kiln mesh -toon writes), lays \<scene stem>.toon.material.yaml (two cel bands with a lavender shadow colour, an outline and a soft rim) over its textures with materialOverlay (default toon for a model whose materials carry toon looks, else pbr) |
| `-map-scale metres` | `0.03125` | metres one unit of a .map spans; the default, 1/32, stands Quake's 56-unit player 1.75 m tall and TrenchBroom's 16-unit grid at half a metre, as func\_godot imports them |
| `-normalize-size metres` |  | uniformly scale the model so its largest dimension equals metres (0 keeps native size) |
| `-o file` |  | output scene YAML file (default \<model dir>/\<model stem>.scene.yaml) |
| `-preview file` |  | optional preview PNG file to render immediately after import |
| `-size WxH` | `480x360` | preview PNG size WxH (used with -preview) |
| `-unit unit` |  | length unit the model is in: m, cm, mm or in (default mm for .stl, which carries no unit, and m for the others; an .fbx, USD or Collada file states its own) |
| `-up axis` |  | the model's up axis, y or z, turned to the scene's +Y (default z for .stl, as slicers and CAD tools write it, and y for the others; an .fbx, USD or Collada file states its own) |

## kiln osm

Import an OpenStreetMap XML or Overpass JSON file as a city scene: buildings extruded with their heights and roofs, a road network with junctions and a lane graph, railway splines, water, parks and land use, optionally draped over an elevation grid, with OpenStreetMap's attribution beside every file.

```sh
kiln osm [flags] <map.osm|map.json>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-heightmap file` |  | elevation grid file (SRTM .hgt, Esri .asc or GeoTIFF) to drape the map over: one in degrees is placed by its corner, one in metres centred on the origin |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lane-width metres` | `3.5` | lane width in metres for roads that tag no width |
| `-level-height metres` | `3` | height of one storey in metres, for building:levels, building:min\_level and roof:levels |
| `-levels N` | `2` | storeys N of a building that tags no height or levels |
| `-o file` |  | output scene file ending in .scene.yaml (default \<map dir>/\<map stem>.scene.yaml); the models, lane graph and splines are written beside it as \<scene stem>.\<part>.glb, .lanes.json and .paths.scene.yaml |
| `-origin lat,lon` |  | lat,lon in degrees at the scene's origin (default the middle of the file's bounds, or of its nodes) |

## kiln convert

Convert a model to one .glb with its textures embedded: a binary .fbx (Mixamo, asset-store and DCC exports) with its hierarchy, materials, skins, blend shapes and animation stacks turned Y-up in metres, a USD .usda or .usdz stage with its composed layers, references, meshes and UsdPreviewSurface materials, a Collada .dae with its node hierarchy, common-profile materials, skins and node animations, a MagicaVoxel .vox greedy-meshed with its scene graph and materials, a .ply mesh with its vertex colours, normals and UVs, a Quake or Valve 220 .map (TrenchBroom) with a node per brush entity, its lights and an empty node per other point entity, reporting what each leaves out, or any other model kiln import reads.

```sh
kiln convert [flags] <model.fbx|.usda|.usdz|.dae|.vox|.ply|.map|.gltf|.obj|.stl|.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map-scale metres` | `0.03125` | metres one unit of a .map spans; the default, 1/32, stands Quake's 56-unit player 1.75 m tall and TrenchBroom's 16-unit grid at half a metre, as func\_godot imports them |
| `-o file` |  | output .glb file (default \<input dir>/\<input stem>.glb) |
| `-voxel-colors string` | `vertex` | how a .vox carries its palette: vertex colours, or texture, a 16x16 palette texture its faces' UVs point into |
| `-voxel-pivot string` | `bottom-center` | where a .vox's voxels sit: bottom-center stands them on the origin, center centres them on it, origin keeps MagicaVoxel's |
| `-voxel-size metres` | `0.1` | edge of one voxel of a .vox in metres |

## kiln remesh

Rebuild a triangle mesh as a clean watertight uniform-density surface via voxel or sharp SDF remeshing.

```sh
kiln remesh [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-remeshed.glb) |
| `-project-details` |  | re-project vertex normals and vertex colours (when present) from the original mesh onto the remeshed topology |
| `-resolution cells` | `64` | voxel grid resolution cells along the longest axis (12-1024); excludes -voxel-size |
| `-sharp` |  | preserve sharp creases and corners via dual-contouring QEF placement and split normals |
| `-smooth N` | `2` | Taubin volume-preserving smoothing iterations N (0-50) |
| `-target-tris N` |  | optional post-remesh QEM decimation target triangle budget N (0 disables) |
| `-unwrap-uv` |  | generate clean non-overlapping UV charts after remeshing |
| `-voxel-size metres` |  | target voxel cell size in metres (overrides -resolution when > 0) |

## kiln sdfbake

Bake a mesh into a 3D signed distance field volume texture for VFX collision, distance-field AO and raymarching.

```sh
kiln sdfbake [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-format encoding` | `slices-png` | volume encoding: slices-png, raw16, raw-float, nsgo; slices-png is one 16-bit grayscale atlas of the Z slices, nsgo an NSGo Game particles3d emitter with the volume as its sdf collider |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-narrow-band metres` |  | clamp distances to ±metres around the surface and spend the 16-bit range on that band (0 keeps the full distance) |
| `-o directory` |  | output directory for the volume and sdf.json (default out/\<name>-sdf) |
| `-padding voxels` | `2` | margin in voxels between the mesh bounds and each face of the volume |
| `-resolution N` | `64` | voxel count N along the longest axis, padding included (8-256); voxels are cubes |

## kiln optimize

Optimize mesh triangle order for GPU vertex cache (Forsyth), overdraw and vertex-fetch locality, stripping degenerates and reporting ACMR/ATVR.

```sh
kiln optimize [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache-size N` | `16` | FIFO post-transform vertex cache size N for ACMR/ATVR reporting (1-128) |
| `-dedup` |  | merge vertices whose position, normal, tangent, UV, color, skin and morph deltas match exactly before reordering |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-optimized.glb) |
| `-overdraw factor` |  | after cache ordering, draw triangle clusters outside-in to cut pixel overdraw, letting ACMR grow by up to factor (1-3, typically 1.05; 0 disables) |

## kiln lodgen

Generate a calibrated, GPU-optimized game-engine LOD chain with surface deviation error and screen-size transition thresholds.

```sh
kiln lodgen [flags] <model.glb|.gltf|.obj|.stl|.fbx|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao-attr attribute` | `COLOR_0` | -vertex-ao target attribute: COLOR\_0 multiplies into existing vertex colors or creates them; another name (COLOR\_1 and up, or a leading underscore such as \_AO) writes a VEC4 attribute and keeps COLOR\_0 |
| `-ao-distance length` |  | -vertex-ao ray length in metres (0 = a quarter of LOD0's bounding diagonal) |
| `-ao-samples N` | `32` | -vertex-ao hemisphere rays per vertex N (1-4096) |
| `-ao-source source` | `lod0` | -vertex-ao source: lod0 bakes LOD0 once and gives each coarser vertex the AO of the closest point on LOD0; self bakes every level's vertices against LOD0's geometry as the occluder |
| `-bone-lod spec` |  | skeleton LOD spec level:groups;...: the joints each coarser level drops from its skin, such as 2:fingers,face,twist;3:helpers; a group is fingers, face, twist, helpers or a glob on joint names such as \*\_twist\*, and a level also drops what finer levels drop; a dropped joint's weights move to its nearest kept ancestor |
| `-bone-lod-min-weight weight` |  | drop from each coarser level's skin the joints whose largest influence on that level is below weight (0 keeps them), folding their weights into their nearest kept ancestor |
| `-cache-size N` | `16` | FIFO post-transform vertex cache size N for ACMR/ATVR reporting (1-128) |
| `-cloud-error fraction` | `0.03` | distance a triangle may lie from its -far-lod cloud card, as a fraction of the bounding diagonal (above 0, at most 0.5) |
| `-cloud-planes N` | `16` | most cards N of -far-lod cloud (1-256) |
| `-far-lod layout` |  | append a billboard card as the far LOD level, baked as kiln billboard -mode bakes it: layout cross (2 crossed quads), tri (3 star-crossed quads), quad (1 card) or cloud (a billboard cloud of cards fitted to the model's surfaces), with an alpha-cutout material |
| `-far-screen fraction` | `0.02` | screen-height fraction below which the -far-lod card replaces the coarsest decimated level; must be below that level's screenSize |
| `-far-size pixels` | `512` | -far-lod card atlas width in pixels (16-4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material-lod spec` |  | material LOD spec level\[:size\],...: from the first level named on, bake each decimated level's materials into one material with one atlas set (base color, normal, and ORM and emissive where LOD0 has them), rebaked from LOD0's surface so the normal atlas keeps the relief the decimation lost, such as 2 or 2:1024,3:512; a level's atlas is the power-of-two width it names (64-4096), else half the previous level's, 1024 for the first |
| `-max-error bound` |  | optional QEM simplification error bound (0 disables) |
| `-o file` |  | combined multi-LOD output file ending in .glb containing \<name>\_LOD0, \<name>\_LOD1, ... |
| `-out-dir directory` |  | output directory for per-level \<stem>\_LOD\<n>.glb files and lods.json manifest (default out/\<stem>-lods when -o is unset) |
| `-pixel-error pixels` | `1.5` | screen-space geometric error pixels at 1080p used to calibrate screenSize thresholds |
| `-pixel-pop N` |  | set each level's screenSize from rendered pops instead of surface deviation: render it against the level before it, clay-shaded on the CPU, from -pixel-views turntable views at -pixel-steps screen sizes, and switch at the largest size where fewer than N pixels change at 1080p (0 disables) |
| `-pixel-steps N` | `7` | -pixel-pop screen sizes N measured, spaced evenly in log scale from 1/64 of the screen height to all of it (2-16) |
| `-pixel-views N` | `3` | -pixel-pop turntable views N (1-16) |
| `-preset name` | `prop` | LOD ratio preset name (hero, prop, foliage or mobile); ignored when -ratios is set |
| `-ratios ratios` |  | explicit comma-separated decreasing triangle ratios in (0, 1\], such as 1.0,0.5,0.25,0.1 |
| `-vertex-ao` |  | bake ambient occlusion into every geometry level's vertices, consistent across the chain so the shading does not pop where levels switch |
| `-visible-eyes heights` | `1.7` | with -visible-from playbounds or navmesh, the comma-separated eye heights in metres above the floor viewpoints stand at |
| `-visible-from source` |  | remove from the model, before LOD0 and so from every level, the triangles no viewpoint of source sees, rendering a triangle-ID cube map from each on the CPU (repeatable, a triangle is kept when any source keeps it): cameras (the scene's cameras at rest), playbounds (the floors kiln playbounds finds the player reaches from the largest walkable region), navmesh or navmesh:\<file.json> (every floor of the navigation mesh kiln navmesh builds or wrote), both sampled every -visible-spacing at -visible-eyes; x,y,z;x,y,z;... or a file of points (JSON \[\[x,y,z\],...\] or one x,y,z per line); or ground or ground:\<y>, a plane no viewpoint goes below (default the model's lowest point), which removes the faces turned down at or below it |
| `-visible-grow rings` |  | with -visible-from, also keep the triangles within rings of shared corners of a kept one (0-16), so faces seen only between viewpoints or pixels do not open holes |
| `-visible-min-pixels pixels` | `1` | with -visible-from, the pixels a triangle must cover from one viewpoint to stay; a triangle smaller than a pixel counts one where its centre is not hidden |
| `-visible-res pixels` | `256` | with -visible-from, the side in pixels of each cube face a viewpoint renders (1-2048) |
| `-visible-spacing metres` | `2` | with -visible-from playbounds or navmesh, the grid metres between viewpoints on the floors |

## kiln partition

Partition a level into 2D (XZ) or 3D (XYZ) spatial grid chunks with Forsyth vertex-cache optimization and a chunks.json streaming manifest, or with -engine nsgo into an NSGo Game level streamed by World Partition cells.

```sh
kiln partition [flags] <level.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-budget size` |  | -engine nsgo: warn of a cell whose models need more than this estimated GPU size, such as 48MiB |
| `-chunk-size length` | `16` | world-space edge length of each spatial grid cell |
| `-engine engine` | `kiln` | engine: kiln (chunk\_\*.glb files and chunks.json) or nsgo (the scene as an NSGo Game level, as kiln export -level nsgo -partition writes it, with -chunk-size as the cell size, in -out-dir, default out/\<name>-partition) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `2d` | spatial grid mode: 2d (XZ) or 3d (XYZ) |
| `-out-dir directory` |  | output directory for chunk\_\*.glb files and chunks.json (default out/\<name>-chunks) |
| `-stream options` |  | -engine nsgo: comma-separated streaming options after the cell size, as -partition of kiln export -level nsgo takes them: load=N,unload=N,far=\<size>\|0,farload=N,farunload=N,max=N,always=group:\<g>\|id:\<glob>\|layer:\<layer>,source=\<x>:\<z> |

## kiln collision

Fit physics colliders or a ragdoll rig (per-bone colliders, mass distribution and anatomical joint limits) to a model.

```sh
kiln collision [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-export engines` |  | write physics assets of the -ragdoll fit for the engines unreal, unity, godot, nsgo (comma-separated): a sidecar and script building the engine's ragdoll for Unreal, Unity and Godot, an NSGo Game scene of bodies and joints for nsgo |
| `-glb .glb` |  | optional .glb \`file\` to write with fitted ragdoll bone colliders embedded as collision-only nodes |
| `-json` |  | write a JSON report to stdout |
| `-mass kg` | `70` | total character mass in kg for \`-ragdoll\` segment mass distribution |
| `-mode mode` |  | collider mode for \`.glb\` export: hull, box, capsule, decompose\[:N\] or bones\[:capsule\|box\] |
| `-o file` |  | output file (\`\*.ragdoll.yaml\` with \`-ragdoll\`, or \`.glb\` with \`-mode\`) |
| `-out-dir directory` |  | output directory for -export |
| `-ragdoll` |  | generate per-bone ragdoll colliders, mass distribution and anatomical joint limits for a rigged character |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<model name>) |
| `-unitypackage file` |  | -export unity: also pack the Unity sidecar and its editor script, in an Editor folder, into this .unitypackage file |

## kiln navmesh

Extract a walkable navigation mesh (slope, headroom, connected regions, convex polygons, area types and costs, agent-radius erosion) and export its pathfinding graph, overlay .glb or Godot, Unity, Unreal and NSGo Game navigation.

```sh
kiln navmesh [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | minimum vertical headroom clearance in metres (0 disables headroom raycasts) |
| `-agent-radius metres` |  | erode the walkable area by the agent radius in metres away from walls, drops and unwalkable areas (0 keeps the boundary) |
| `-area-cost pairs` |  | area=cost pairs overriding the cost per metre (walk 1, road 0.8, rough 1.5, water 3, hazard 5, new areas 1), such as 'road=0.5,hazard=5' (implies -areas) |
| `-area-map pairs` |  | glob=area pairs separated by commas, such as 'Road\*=road,Lava\*=hazard,Pond\*=unwalkable', matched against material names ignoring case; they win over surfaces, and a new name adds an area (implies -areas) |
| `-areas` |  | tag each polygon with an area from its material's kiln surfacetype tag, else its name: walk, road (concrete, gravel), rough (sand, snow), hazard (ice), unwalkable (water); paths weigh each metre by its area's cost |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-engine engines` |  | engines, separated by commas, to write navigation for: godot (\<stem>.navmesh.tres NavigationMesh, with areas a .tscn of one NavigationRegion3D per area), unity (JSON and an editor script that bakes NavMeshData with the areas), unreal (JSON and a Python script placing NavModifierVolumes with NavArea classes; needs areas) or nsgo (\<stem>.navmesh.yaml as navbake3d.Parse reads it, steps as off-mesh links, a \<stem>.navmesh.scene.yaml naming it, and with areas \<stem>.navmesh.areas.json of NavArea ids and costs) |
| `-glb .glb` |  | export a translucent visual walkable NavMesh .glb lifted by 0.02 m |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-max-step metres` | `0.4` | maximum vertical step height between adjacent walkable ledges in metres |
| `-min-area m2` | `0.5` | minimum connected walkable region area in m2; smaller islands are pruned |
| `-no-merge` |  | keep raw walkable triangles instead of merging coplanar faces into convex polygons |
| `-o file` |  | output navigation polygon and adjacency graph JSON file |
| `-out-dir directory` |  | directory for the -engine files (default: the -o file's directory) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o or input name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity navigation and its editor script into this .unitypackage file |

## kiln navcollide

Merge a level's static geometry into one simplified collision trimesh for physics and navmesh baking.

```sh
kiln navcollide [flags] <level.scene.yaml|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | agent height in metres; no gap is bridged under less headroom |
| `-agent-radius metres` | `0.4` | agent radius in metres; -close-gaps bridges gaps narrower than twice it |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-close-gaps` |  | bridge gaps in the walkable floor narrower than 2 x -agent-radius |
| `-drop-smaller-than metres` | `0.3` | drop every connected piece whose bounds are under this many metres on all three axes (0 keeps all) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error metres` | `0.05` | how far in metres simplification may move walkable surfaces; the rest may move twice as far |
| `-max-slope degrees` | `45` | steepest walkable slope in degrees from up |
| `-max-step metres` | `0.4` | tallest step in metres an agent climbs; no gap is bridged where a surface already lies within it |
| `-o path` |  | output .glb path (default \<input>.collision.glb beside the input) |
| `-write-scene` |  | add the collision mesh to the scene as one invisible object with a static body3d and a trimesh collider3d, replacing the one an earlier run added |

## kiln playbounds

Seal a level's playable area with invisible blocking volumes where a player walks or jumps off it, place a kill-Z plane under the lowest floor and report walkable regions a player falls into but cannot leave.

```sh
kiln playbounds [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | player height in metres for the navigation mesh's headroom |
| `-agent-radius metres` | `0.4` | player radius in metres: the built navigation mesh is eroded by it, and openings narrower than twice it stay unsealed |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-glb .glb` |  | write a copy of the level to this .glb with the blocking volumes as collision-only box nodes (\<name>-boxcolonly) |
| `-height metres` | `4` | height in metres of the blocking volumes above the floor edge |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-jump-distance metres` | `3.5` | longest jump in metres across a gap between floors |
| `-jump-height metres` | `1.2` | how high in metres a player's feet rise in a jump; a barrier lower than it plus a step leaks |
| `-kill-margin metres` | `5` | distance in metres from the lowest walkable floor down to the kill-Z plane |
| `-max-drop metres` | `20` | deepest fall in metres a player survives; a drop further down leaks like one into the void |
| `-max-slope degrees` | `45` | steepest walkable slope in degrees from up (0-89.9) |
| `-max-step metres` | `0.4` | tallest step in metres a player walks up |
| `-min-area m2` | `0.5` | smallest walkable region in m2; smaller islands are pruned |
| `-navmesh file` |  | navigation mesh JSON file from kiln navmesh -o to use instead of building one |
| `-o file` |  | output report JSON file |
| `-spacing metres` | `0.25` | distance in metres between the probes along the walkable boundary |
| `-start x,y,z` |  | player start x,y,z on the floor (default: the largest walkable region) |
| `-thickness metres` | `0.5` | thickness in metres of the blocking volumes outward from the edge, also how far they reach below it |
| `-write-scene` |  | add the blocking volumes to the scene as one invisible object with a static body3d and a collider3d of boxes, replacing the one an earlier run added |

## kiln vcams

Place NSGo Game virtual cameras over a level as Cinemachine's per-room virtual cameras, confiners and trigger zones and Unreal's camera volumes do: split it into zones (zone objects, walkable regions or a grid), give each a vcam whose view fits the zone's walkable bounds, a confiner box keeping it there and a vcam\_trigger volume activating it with a blend, warn of zones the camera cannot fit, tied triggers and zones no trigger reaches, and walk a target through NSGo Game's vcam system.

```sh
kiln vcams [flags] <level.scene.yaml|.glb|.gltf|.obj|.stl|.tmx|.tmj|.ldtk>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-blend seconds` | `0.6` | seconds each vcam blends in over (0 cuts) |
| `-blend-curve style` | `ease_in_out` | blend style: cut, linear, smooth, ease\_in, ease\_out, ease\_in\_out |
| `-cell size` |  | grid cell size, or width,depth (width,height in 2D), in metres or pixels (default twice the widest camera view) |
| `-damping rate` | `6` | follow smoothing rate per second (0 snaps) |
| `-dead-zone fraction` | `0.1` | 2D drag margin each side as a fraction of the view, 0 to 0.5 |
| `-distance metres` | `10` | 3D follow distance in metres of a zone whose view fits |
| `-fov degrees` | `40` | 3D vertical field of view in degrees |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level name` |  | the LDtk project's level name to read (default the first) |
| `-max-zoom zoom` | `2` | 2D most zoom a small zone may get to fit its view |
| `-min-distance metres` | `3` | 3D closest follow distance in metres a small zone may get to fit its view |
| `-o file` |  | the scene file to write: the input scene with the cameras added, or for a model or map a new scene of it with them (default \<input>.vcams.scene.yaml) |
| `-offset x,y,z` |  | target offset x,y,z the camera aims at (default 0,1,0 in 3D, 0,0,0 in 2D) |
| `-pitch degrees` | `60` | 3D degrees the camera looks down at the target from; more than half -fov |
| `-preview file` |  | write a top-down PNG file of the floor with each zone, its trigger dashed, its confiner and the walk's target and camera paths |
| `-priority priority` | `100` | trigger priority of the largest zone; each smaller zone gets one more, so a room inside a hall wins |
| `-sample metres` | `0.5` | 3D spacing in metres of the floor samples |
| `-solid names` |  | 2D comma-separated names of tiles that are not floor, as kiln spawnwaves -solid takes them |
| `-split zones` | `auto` | how the level becomes zones: auto (zone objects, else walkable regions when there are several, else a grid), zones, regions or grid |
| `-tag id` | `player` | body tag, group or object id the triggers react to (empty for any body) |
| `-target id` | `player` | object id the cameras follow; when the scene has none, an empty one is added for the game's player |
| `-trigger-height metres` | `2.5` | 3D height in metres a trigger reaches above the zone's highest floor |
| `-view WxH` |  | 2D viewport WxH in pixels (default 320x180) |
| `-walkable names` |  | 2D comma-separated names of the only floor tiles, as kiln spawnwaves -walkable takes them (default every tile that is not solid) |
| `-write-scene` |  | add the cameras to the input scene itself, replacing the ones an earlier run added |
| `-yaw degrees` |  | 3D degrees about +Y of the side the camera stands on (0 toward +Z) |
| `-zone-groups groups` | `camera_zone,vcam_zone,room,zone` | comma-separated groups marking zone objects in a scene, or names, types or layers of Tiled and LDtk objects; a scene zone's scale is its box |
| `-zoom zoom` | `1` | 2D zoom of a zone whose view fits |

## kiln decals

Dress a level with projected decals by rules, as Unreal DecalActors, Unity URP DecalProjectors and Godot Decal nodes are placed: grime at wall bases, densest in concave corners, cracks on walls, puddles at low points of near-flat floors, leaks under overhangs and pipes, and scorch, blood or bullet holes at -impact points, keeping clear of keep-out boxes; textures come from kiln decalgen and procedural masks, one PNG per decal, and the decals are written as NSGo Game decal objects, Godot Decal nodes, or Unity and Unreal sidecars with editor scripts.

```sh
kiln decals [flags] <level.scene.yaml|.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-base-height metres` | `0.6` | how high in metres above the floor a wall's base, where grime goes, reaches |
| `-density multiplier` | `1` | a multiplier of every rule's decals per square metre of the surface it accepts, or rule=n,... decals per square metre for each rule named |
| `-engine engines` | `nsgo` | comma-separated engines to write: nsgo (the scene), godot (a .tscn of Decal nodes), unity (a DecalProjector sidecar and editor script), unreal (a DecalActor sidecar and Python script), or all |
| `-impact points` |  | impact points x,y,z\[,x,y,z...\] that each get a mark on the surface nearest them |
| `-impact-reach metres` | `2` | how far in metres an impact point may be from its surface |
| `-impact-type mark` | `scorch` | the mark impacts leave: scorch, blood, bullet-hole |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-out boxes` |  | boxes minx,miny,minz,maxx,maxy,maxz that no sampled decal reaches into, several separated by ; |
| `-keep-out-groups groups` | `decal_keepout` | comma-separated scene object groups whose boxes (an object's scale about its origin) are keep-outs too |
| `-layers mask` |  | render layer mask of the surfaces the decals project onto (0 for every layer) |
| `-max n` | `64` | most decals, n, each rule places |
| `-max-slope degrees` | `6` | steepest floor in degrees a puddle lies on |
| `-o file` |  | the NSGo Game scene file to write: the input scene with the decals added, or for a model a new scene of it with them (default \<input>.decals.scene.yaml); the textures go in \<input>\_decals/ beside it and the other engines' files take its name |
| `-overhang metres` | `2.5` | how high in metres above a floor an overhang may be for a leak under it |
| `-rules rules` | `grime,cracks,puddles,leaks` | comma-separated sampling rules: grime, cracks, puddles, leaks |
| `-seed seed` | `1` | random seed; the same level, flags and seed give the same decals |
| `-size ranges` |  | rule=min:max,... decal width ranges in metres (defaults grime 0.8:1.6, cracks 0.4:0.9, puddles 0.7:1.5, leaks 0.3:0.6, impacts 0.6:1) |
| `-texture-size pixels` | `256` | decal texture size in pixels |

## kiln footprint

Compute NSGo Game grid placement footprints for buildings, props and sprites, as city-builder and farm-game asset editors do: the cells each covers from its top-down ground silhouette or a sprite's alpha on a square or hex lattice, with a pivot, the rotations its shape needs and a road its doors must reach, merged into a placement footprint document with a preview.

```sh
kiln footprint [flags] <model.glb|scene.yaml|sprite.png>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-adjacent tags` |  | comma-separated tags each of which some cell next to the footprint must have, such as road |
| `-align string` | `center` | where the model's origin falls on a square grid: center of a cell, where pkg/placement stands an object, or corner, for a model an even number of cells across centred on its origin |
| `-cell units` | `1` | distance between neighbouring cell centres in world units: a square's side or a hexagon's width across its flats |
| `-coverage fraction` | `0.5` | fraction of a cell's area the ground silhouette must cover to cover the cell |
| `-door-tag tag` | `road` | adjacent tag a model with a door asks of the cells next to it; empty adds none |
| `-doors globs` | `door,door_*,door.*,door-*,entrance*,socket_door*,socket_entrance*` | comma-separated node name globs, matched case-insensitively, that mark a door or entrance; empty finds none |
| `-fill-holes` | `true` | cover the inside of a closed outline, such as walls standing on no floor |
| `-forbids tags` |  | comma-separated tags no covered cell may have, such as water |
| `-height-min height` |  | count only the geometry within this height of the model's lowest point as ground contact, so a roof overhang or a balcony blocks no cell (default 0, the whole model) |
| `-hex orientation` | `pointy` | hex orientation: pointy (rows of cells along X, a tilemap's stagger axis y) or flat (columns along Z, stagger axis x) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lattice lattice` | `square` | cell lattice: square or hex (axial q, r as NSGo Game's pkg/placement and tilemap use them) |
| `-name name` |  | footprint name of the one input (default each input's file name without its extensions) |
| `-o file` |  | placement footprint document file (.yaml) to write, merged into the one already there: footprints of other names are kept and those of the same name replaced (default: print the document) |
| `-pivot cell` | `origin` | pivot cell the footprint is placed at and turns about: origin (the cell under the model's origin, a sprite's bottom centre), center or bottom-center (of the covered cells) |
| `-preview file` |  | write a PNG file of each footprint's cells over its top-down silhouette, with door cells and the pivot marked |
| `-preview-cell pixels` | `24` | preview pixels per cell |
| `-requires tags` |  | comma-separated tags every covered cell must have, such as soil |
| `-rotations rotations` | `auto` | allowed rotations: auto (those the shape and its doors need: a shape equal under a turn skips it), all, none, or turns such as 0,1 (quarter turns on square, sixth turns on hex) |
| `-sprite` |  | inputs are PNG sprites: a pixel at least half opaque covers its cell |
| `-sprite-base rows` |  | count only the bottom rows of sprite pixels, the base of a side or three-quarter view sprite (default 0, every row) |
| `-sprite-cell pixels` | `16` | sprite pixels per cell |
| `-tags file` |  | YAML file mapping footprint names to more requires, forbids and adjacent tags, such as 'barn: {forbids: \[water\]}' |

## kiln vehiclerig

Split a vehicle's wheels into hub-pivoted nodes or bones named for Unreal, Unity or NSGo, and write a vehicle3d config.

```sh
kiln vehiclerig [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-config path` |  | also write a vehicle3d config to this .vehicle.yaml path |
| `-convention naming` |  | node and bone naming: unreal (wheel\_front\_left), unity (Wheel\_FL with a WheelCollider\_FL anchor at each hub) or nsgo (front-left, matching -config) |
| `-drive wheels` | `rwd` | driven wheels in the config: fwd, rwd or awd |
| `-forward axis` |  | axis the vehicle faces: +z, -z, +x or -x (default the longer horizontal extent, positive) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output .glb path (default \<input>.rig.glb beside the input) |
| `-skeleton` |  | write one mesh skinned to a Root bone with a bone per wheel at its hub (unreal) |
| `-wheels mapping` | `auto` | wheel mapping: auto finds the wheels as round shells resting on the ground; CODE=node pairs such as FL=tire\_a,FR=tire\_b,RL=tire\_c,RR=tire\_d (axles F, R, M or M1, M2, ...; sides L, R) name them |

## kiln stack

Run a Blender-style ordered YAML modifier stack with procedural vertex-group masks and export to .glb, .obj, .stl, .3mf, .step, .fbx or USD.

```sh
kiln stack [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-stacked.glb) |
| `-stack file` |  | modifier stack YAML file (\*.modifiers.yaml) defining vertexGroups and ordered modifiers |

## kiln pivot

Set model origin/pivot, bake transforms, normalize scale/units and convert game-engine axes.

```sh
kiln pivot [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apply-transforms` |  | bake every drawable node's world transform into mesh vertices and reset node TRS to identity (always enabled, except that a skinned or animated .glb written as .glb keeps its nodes, bones and clips) |
| `-cursor x,y,z` |  | world-space point x,y,z moved to (0, 0, 0) when -origin cursor is set |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fit-height metres` |  | scale uniformly so total Y height equals target metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-pivot.glb) |
| `-offset x,y,z` |  | explicit translation x,y,z applied after -origin |
| `-origin mode` | `bottom-center` | origin mode moved to world (0, 0, 0): bottom-center, center, centroid, top-center, front-bottom, back-bottom, min-corner, keep or cursor |
| `-rotate-y degrees` |  | rotate mesh around the Y axis by degrees (e.g. 180 to flip -Z/+Z forward) |
| `-scale factor` | `1` | uniform scale multiplier factor (> 0) |
| `-snap-grid step` |  | quantize vertex coordinates to the nearest multiple of step (metres, > 0) and recompute normals |
| `-units mode` | `m` | unit conversion mode: m, cm-to-m, mm-to-m, in-to-m or ft-to-m |
| `-z-up-to-y-up` |  | convert raw Z-up Blender/CAD coordinates (x, y, z) to glTF Y-up (x, z, -y) |

## kiln transfer

Transfer vertex normals, UV0 coordinates, vertex colours or skin weights from a source mesh or bounding ellipsoid onto a target mesh.

```sh
kiln transfer [flags] <target.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attrs attributes` | `normals` | comma-separated attributes to transfer: normals, uv, colors, skin (the source's skeleton binding, skin weights and clips) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-from file` |  | source mesh or scene file (.glb, .gltf, .obj, .stl or \*.scene.yaml) to sample attributes from |
| `-from-bounds` |  | alias for -from-sphere |
| `-from-sphere` |  | transfer smooth radial normals from the target mesh's own bounding ellipsoid instead of a source file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mapping mapping` | `nearest-face-interpolated` | skin vertex mapping: nearest (nearest vertex), nearest-face-interpolated or projected (ray along the normal) |
| `-max-dist metres` |  | maximum world-space search distance in metres (0 unlimited); unmatched skin vertices keep the target's weights on shared joints, else the nearest source vertices' |
| `-mix factor` | `1` | blend factor in \[0, 1\] (0 keeps target attributes, 1 replaces with transferred values) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-transferred.glb) |
| `-smooth passes` |  | skin weight smoothing passes over the target's topology |

## kiln garment

Sew a garment from a \*.pattern.yaml's 2D panels round a skinned body, drape it with position-based dynamics, and write it skinned to the body's skeleton with the pattern as its UVs.

```sh
kiln garment [flags] <file.pattern.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body file` |  | skinned body file (.glb, .gltf or \*.scene.yaml) to sew round, facing +Z, Y up; its skeleton's humanoid joint names place the panels (required) |
| `-edge length` | `2.5` | target triangle edge length in centimetres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-steps steps` | `600` | at most this many simulation steps in all; the drape stops sooner once the cloth is still |
| `-merge` |  | write the body into the output with the garment |
| `-o .glb` |  | output .glb (default out/\<pattern>.glb) |
| `-sew-steps steps` | `120` | simulation steps (60 a second) the seams take to close before they weld |
| `-texel-density pixels` | `10` | texture pixels per centimetre of cloth, which scales the pattern into UVs |
| `-texture-size pixels` | `2048` | width in pixels of the square texture -texel-density is measured on |
| `-thickness metres` | `0.004` | clearance in metres the cloth keeps from the body |

## kiln vcolor

Bake geometric fields (AO, curvature, height, slope, position, normal, solid), the material's base colour or a random value per loose part into COLOR\_0 vertex colours with RGBA channel packing.

```sh
kiln vcolor [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a field` |  | field to pack into the alpha channel of COLOR\_0 (one of -bake's; basecolor gives its own channel, random one value per loose part) |
| `-ao-distance metres` |  | maximum world-space ray distance for ao in metres (0 unlimited) |
| `-b field` |  | field to pack into the blue channel of COLOR\_0 (one of -bake's; basecolor gives its own channel, random one value per loose part) |
| `-bake field` |  | single field to bake into RGB (ao, curvature, dirty, height, slope, position, normal, random, solid or solid:#rrggbb\[aa\]) or RGBA (basecolor, which then clears the material's base colour factor and texture); excludes -r/-g/-b/-a |
| `-color #rrggbb` |  | uniform #rrggbb or \`#rrggbbaa\` hex colour for solid mode (default #ffffff) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-g field` |  | field to pack into the green channel of COLOR\_0 (one of -bake's; basecolor gives its own channel, random one value per loose part) |
| `-invert` |  | invert RGB channels (1 - c) after baking and smoothing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels min,max` |  | remap contrast range as min,max (for example 0.2,0.8) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-vcolor.glb) |
| `-r field` |  | field to pack into the red channel of COLOR\_0 (one of -bake's; basecolor gives its own channel, random one value per loose part) |
| `-samples N` | `32` | hemisphere ray count N per vertex for ao baking (16-128) |
| `-seed seed` |  | seed of the random field's per-island values |
| `-smooth iterations` |  | Laplacian vertex colour smoothing iterations across mesh neighbours |

## kiln csg

Run exact watertight polyhedral boolean (union, subtract, intersect) and edge bevel operations on arbitrary triangle meshes.

```sh
kiln csg [flags] <base.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel-angle degrees` | `30` | minimum dihedral angle in degrees for sharp-edge bevel selection |
| `-bevel-segments N` | `1` | bevel profile segments N (1 = flat chamfer, >= 2 = circular fillet) |
| `-bevel-width metres` |  | edge bevel offset width in metres (required for -op bevel; optional post-boolean bevel) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-\<op>.glb) |
| `-op operation` |  | CSG operation: union, subtract, intersect or bevel |
| `-repair` | `true` | automatically weld, orient and close non-watertight input meshes before CSG |
| `-tool file` |  | tool mesh file (.glb, .gltf, .obj or .stl) for union, subtract or intersect |

## kiln fracture

Fracture a watertight 3D mesh into game-ready Voronoi shards with per-shard rigid-body origins.

```sh
kiln fracture [flags] <input.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density kg/m^3` | `1000` | material density in kg/m^3 used to compute each shard's mass (> 0) |
| `-explode metres` |  | outward visual preview offset in metres (>= 0) from the mesh center |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-impact x,y,z` |  | optional impact point x,y,z in metres to cluster smaller shards around |
| `-impact-bias float` | `0.7` | clustering strength in \[0, 1\] around -impact (used when -impact is set) |
| `-inner-color #rrggbb` | `#c4b9a8` | sRGB hex #rrggbb color for newly created interior cut faces (material fracture\_inner) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin metres` |  | gap between adjacent shards in metres (>= 0) so rigid bodies do not interpenetrate on spawn |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-fracture.glb) |
| `-pieces N` | `8` | number of Voronoi fracture shards N (>= 1) |
| `-repair` | `true` | automatically weld, orient and close non-watertight input meshes before fracturing |
| `-seed seed` | `1` | deterministic RNG seed for Voronoi point placement |

## kiln chip

Cut chipped and worn edges into a game prop's geometry: seeded stone chunks, wood splinters or metal nicks and dents along its convex edges, watertight, with UVs, a damage mask attribute and a triangle budget.

```sh
kiln chip [flags] <prop.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount share` | `0.5` | share in \[0, 1\] of the eligible edge length the chips cover |
| `-angle degrees` | `40` | ridge turning angle in degrees (0-180) at and above which an edge is chipped: the dihedral angle of a sharp edge, or the turn of a rounded one across a chip's width |
| `-chip-color colour` | `auto` | colour of the surface chips reveal, in a \<material>\_chip copy of each material: auto (the preset's fresh stone, wood or bare metal), #rrggbb, or none to keep the source material |
| `-depth share` | `0.5` | how deep a chip bites as a share of its size, in \[0.05, 1\] |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-grain direction` | `auto` | wood grain direction splinters run along: auto (along each edge), x, y or z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask name` |  | limit chips to part of the surface: material:name\[\|name...\], attr:\_NAME (a FLOAT vertex attribute), color (COLOR\_0 luminance) or texture:file.png (sampled through TEXCOORD\_0) |
| `-mask-attr name` | `_DAMAGE` | FLOAT vertex attribute name written 1 on chip faces and 0 elsewhere, for dirt in the chips |
| `-max-tris budget` |  | triangle budget of the result, met by dropping the lowest-priority chips (0 for none) |
| `-noise-freq frequency` |  | spatial frequency in cycles per metre of the noise that clusters chips along the edges (default 3 over the bounds' diagonal) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-chip.glb) |
| `-preset preset` | `stone` | damage preset: stone (angular chunks), wood (splinters along the grain) or metal (bevelled nicks and dents) |
| `-protect faces` | `bottom` | comma-separated faces chips stay off so props still sit flat: bottom, top, +x, -x, +y, -y, +z, -z (faces within 30 degrees of the axis), material:name, or none |
| `-roughness share` | `0.5` | how irregular each chip's outline is, a share in \[0, 1\] |
| `-seed seed` | `1` | deterministic seed for chip placement and shapes |
| `-size min,max` | `auto` | chip size range min,max in metres, or auto (2.5% to 8% of the bounds' diagonal) |

## kiln sculpt

Generate a watertight organic 3D mesh, optionally skinned to bones, from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj, .stl, .3mf, .step, .fbx or USD.

```sh
kiln sculpt [flags] <file.sculpt.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao-map size` | `auto` | bake deterministic SDF ambient occlusion into an occlusion map (or into the R channel of -orm-map) of size texels: auto (512, or up to 2048 while the UV charts do not fit, for a .glb or USD sculpt that sets aoRadius, aoStrength or aoDarken, or when -orm-map bakes), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps) |
| `-ao-radius metres` |  | override SDF ambient-occlusion marching radius in metres (0 uses the file's aoRadius or an automatic radius from the sculpt's size) |
| `-ao-strength strength` | `-1` | override glTF occlusionTexture strength in \[0, 1\] (-1 uses the file's aoStrength or 1) |
| `-center` |  | center sculpted geometry at X=0, Z=0 (and Y=0 unless -ground) |
| `-color-texture size` | `auto` | bake the blended colours into a base-colour texture of size texels, sampling the sculpt per texel so colour edges stay crisp: auto (512, or up to 2048 while the UV charts do not fit, only when a baked AO or ORM map darkens the colours with aoDarken), off (keep them as vertex colours), or a power of two from 64 to 4096 (forces -unwrap-uv; bakes only when the colours differ) |
| `-decimate ratio` |  | optional QEM decimation target triangle ratio in (0, 1), instead of the file's triangles (excludes -target-tris) |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-ground` |  | shift sculpted geometry vertically so minY == 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map layer: normal` | `auto` | bake the surface detail the mesh does not hold, the layer: normal detail layers and any finer than the grid, into a tangent-space normal map of \`size\` texels: auto (1024, or 2048 when the UV charts do not fit or 1024 gives a normal layer fewer than 2 texels across its finest octave, for a .glb, .fbx or USD sculpt with a normal detail layer), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with -color-texture) |
| `-normalize-size metres` |  | uniformly scale sculpted geometry so its largest dimension equals metres |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>.glb) |
| `-orm-map size` | `auto` | bake a packed occlusion/roughness/metallic (ORM) map of size texels, blending per-material roughness and metallic smoothly across colorBlend with optional curvature modulation: auto (512, or up to 2048 while the UV charts do not fit, for a .glb or USD sculpt that sets curvatureRoughness), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pose name` |  | apply the pose name from the file's poses, which replaces the pos and rot of the frames it lists |
| `-preview file` |  | optional studio MatCap/clay preview PNG file to render immediately |
| `-preview-by owner` |  | colour the -preview by the owner of each vertex, primitive, group, material or bone, from a fixed palette, and write a legend next to it, its name ending .legend.json in place of .png, naming each colour with its source line, vertex share and place in the image |
| `-preview-shape name` |  | draw the -preview with the shape name from the file's shapes at full weight; the file still writes every shape at weight 0 |
| `-resolution resolution` |  | override voxel grid resolution along the longest axis (12-1024; 0 uses file value or 48) |
| `-seed N` |  | replace a \*.sculpt.yaml or \*.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with N |
| `-size WxH` | `480x480` | preview PNG size WxH (used with -preview) |
| `-smooth N` | `2` | post-extraction Taubin smoothing iterations N (0-50) of the main surface; a separate group's shells take the group's smooth |
| `-target-tris N` |  | optional QEM decimation target triangle count N, overriding the file's triangles (excludes -decimate) |
| `-unwrap-uv` |  | generate non-overlapping planar UV charts on the sculpted mesh |
| `-view preset` |  | look at the -preview from the preset front, back, right (or side), left, top, bottom (orthographic) or iso, or from az,el in degrees (azimuth 0 = +Z, 90 = +X; elevation -89 to 89), instead of the studio camera at 32,22 |

## kiln shape

Inspect, check against the ARKit or viseme set, mix, blend, bake, split, mirror, prune, rename, normalize and author pose-space corrective morph targets (shape keys) on a GLB, join deformed copies as shapes, transfer shapes across topologies, propagate body sliders to outfits, save a pose as a shape, bake a pose library into the ARKit or viseme set and store morph deltas as sparse, optionally quantized, accessors.

```sh
kiln shape [flags] list|check|mix|blend|split|mirror|prune|rename|normalize|corrective|join|transfer|propagate|from-pose|from-poses|compress <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add` |  | blend: add -factor times -blend-from's offset to -target instead of interpolating toward it |
| `-anim name` |  | corrective: embedded glTF animation clip name or animation YAML \`file\` to pose the rig |
| `-bake` |  | mix: bake blended morph deltas into the base mesh instead of adding a new morph target |
| `-bind-max-dist metres` |  | transfer, propagate: leave model vertices farther than this many metres from the source unbound and unmoved (0 binds all) |
| `-blend-from name` |  | blend: morph target name blended into -target (Blender's Blend from Shape) |
| `-clip clip` |  | from-pose: embedded glTF animation clip to pose the rig with |
| `-drop names` |  | prune: comma-separated morph target names to remove |
| `-drop-bones` |  | from-poses: remove from the skin the posed joints the shapes fully replace, folding their weights into their parent joint, so morphs alone drive the face |
| `-factor factor` | `1` | blend: blend factor; how far -target moves toward -blend-from, or with -add how much of it is added (negative pushes away) |
| `-falloff metres` |  | split: half-width in metres of the smooth midline falloff band around X=0 (0 for a hard cut) |
| `-fps N` | `30` | corrective: frames per second N for -frame |
| `-frame frame` |  | corrective: 1-based animation frame at -fps to pose the rig (excludes -t) |
| `-from file` |  | join: deformed copy file of the model to join as a shape; repeatable |
| `-joint name=rx,ry,rz` |  | corrective: extra local Euler XYZ rotation name=rx,ry,rz in degrees applied to a joint; repeatable |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map mappings` |  | rename: comma-separated old=new target name mappings; from-poses: YAML file of set name: pose name entries for poses named differently from the set |
| `-match mode` | `index` | join: vertex correspondence mode: index (same parts and vertex order) or position (nearest source vertex within -tolerance) |
| `-max-delta metres` |  | normalize: clamp each vertex delta magnitude to at most metres |
| `-mode mode` | `cosine` | split: midline falloff curve mode: cosine or linear |
| `-name name` |  | mix, mirror, corrective, from-pose: output morph target name (from-pose default \<clip>\_\<time>) |
| `-names names` |  | join: comma-separated morph target names, one per -from (default each file's name); propagate: comma-separated name patterns, path.Match globs, of the body's morph targets to carry (default body\_\*) |
| `-normal-tolerance lengths` | `0.01` | compress: the same for normal and tangent deltas, in unit lengths |
| `-normals` |  | join: also write NORMAL deltas |
| `-o file` |  | output GLB file (default out/\<name>-\<op>.glb) |
| `-o-dir directory` | `out` | propagate: directory the outfits are written to, each as \<name>.glb |
| `-poses source` |  | from-poses: pose source: a pose library directory of \*.pose.yaml files named after their poses, or an embedded clip\[@marker,...\] whose markers name the poses (without markers, its key times name the set's shapes in order) |
| `-quantize type` | `float` | compress: smallest type deltas may take: float, int16 or int8 (KHR\_mesh\_quantization normalized integers, used where their rounding stays within the tolerance) |
| `-relative-to [clip@]seconds` |  | from-pose: \[clip@\]seconds of the pose the shape is relative to (default the rest pose; clip defaults to -clip) |
| `-scale factor` | `1` | normalize: multiply morph target deltas by factor |
| `-sculpt file` |  | corrective: sculpted target mesh file (.glb, .gltf, .obj or .stl) in posed world space |
| `-set set` | `arkit` | check, from-poses: shape set the names must match: arkit (ARKit's 52 blend shapes) or visemes (the 15 Oculus viseme\_ shapes) |
| `-shapes names` |  | transfer: comma-separated source morph target names (default all) |
| `-source file` |  | transfer: source mesh file whose morph targets are carried onto the model across topologies |
| `-strict` |  | from-poses: fail when a member of -set gets no shape |
| `-suffix-l name` | `_L` | split: suffix for the +X (left) morph target name |
| `-suffix-r name` | `_R` | split: suffix for the -X (right) morph target name |
| `-t seconds` |  | corrective: animation time in seconds to pose the rig (excludes -frame) |
| `-target name` |  | split, mirror: source morph target name; blend: morph target to change; normalize: optional comma-separated target names (empty affects all) |
| `-threshold metres` |  | prune: remove morph targets whose max vertex delta is \<= metres |
| `-time seconds` |  | from-pose: pose time in seconds on -clip |
| `-to models` |  | propagate: comma-separated outfit models (.glb, .gltf, .obj, .stl or \*.scene.yaml) at the body's rest pose that receive the body's morph targets |
| `-tolerance metres` | `0.0001` | join -match position: farthest a model vertex may lie from its source vertex; compress: most a decoded position delta may differ from the source, so shorter deltas are dropped, in metres |
| `-weights name=weight` |  | mix: comma-separated name=weight pairs to blend (e.g. smile=0.6,browUp=0.4) |

## kiln morph

Generate procedural facial expression and prop/vehicle damage glTF morph targets (blendshapes), inspect or audit morph target deltas, and bake wrinkle maps from the strain each target puts on the skin.

```sh
kiln morph [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-audit` |  | audit morph targets for finite deltas, affected vertices and bounding-box delta sanity |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list morph targets with affected vertex counts, max/mean displacement and delta bounds |
| `-normals` | `true` | compute rotated NORMAL deltas alongside POSITION deltas |
| `-o file` |  | output GLB file when generating targets (default out/\<name>-morph.glb) |
| `-pack pack` |  | preset morph target pack: facial (blink\_l,blink\_r,jaw\_open,smile,frown,brow\_up,brow\_down,mouth\_o) or damage (dent,bend,crushed,bulge,twist) |
| `-seed seed` | `1` | deterministic random seed for procedural damage targets |
| `-strength multiplier` | `1` | displacement strength multiplier (> 0) |
| `-targets names` |  | comma-separated morph target names to generate (facial and/or damage targets) |
| `-wrinkle file` |  | bake wrinkle maps into this driver table file (.json), beside it \<name>\_mask0.png and \<name>\_mask1.png (RGBA: forehead, brow, crowsFeet\_l, crowsFeet\_r; nasolabial\_l, nasolabial\_r, nose, neck) and \<name>\_normal.png, with each target's region weights and every clip's region weights per key |
| `-wrinkle-normal` | `true` | also bake the procedural wrinkle normal map, furrows across each compression |
| `-wrinkle-period units` | `0.025` | furrow spacing of the wrinkle normal map in UV units |
| `-wrinkle-size size` | `512` | wrinkle texture size in texels |
| `-wrinkle-targets patterns` |  | comma-separated glob patterns of the morph targets the wrinkle maps follow (default all) |
| `-wrinkle-threshold compression` | `0.02` | compression (1 minus the smallest principal stretch) below which skin counts as relaxed |

## kiln cad

Build a watertight parametric polyhedral hard-surface assembly from a \*.cad.yaml file and export to .glb, .obj, .stl, .3mf, .step, .fbx or USD.

```sh
kiln cad [flags] <file.cad.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao-distance metres` |  | maximum vertex occlusion ray length in metres (0 uses 8% of the diagonal) |
| `-ao-triangles N` |  | refine vertex occlusion up to N total GLB triangles without smoothing the shape (0 off) |
| `-center` |  | center assembly at X=0, Z=0 (and Y=0 unless -ground) |
| `-collision shape` |  | add game collision to the .glb as collision-only nodes NSGo Game's glTF loader reads: shape hull (one convex hull), box (an oriented box), capsule, decompose\[:N\] (an approximate convex decomposition into at most N hulls, default 32, at most 64), or bones\[:capsule\|box\] (for a skinned model, a hitbox per bone fitted to the vertices whose largest weight is that bone's, as a child of the joint named \<bone>-capsulecolonly or \<bone>-boxcolonly); every hull keeps at most 256 corners |
| `-critique` |  | emit craftsmanship warnings for intersecting parts, near-gaps and thin walls |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-ground` |  | shift assembly vertically so minY == 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>.glb) |
| `-palette-atlas` |  | pack opaque CAD parts into one .glb primitive with shared colour and metallic-roughness swatches, replacing part nodes and overlapping same-colour UV charts; refuses alpha, emission, transmission, coat, sheen and subsurface |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-preview file` |  | optional studio MatCap/clay preview PNG file to render immediately |
| `-size WxH` | `480x480` | preview PNG size WxH (used with -preview) |
| `-unwrap-uv` |  | generate non-overlapping UV charts on the exported mesh, planar or unfolded flat per part, whichever gives its least-resolved triangles more texels; .glb, .obj, .fbx, .usda and .usdz output always has them |
| `-uv-size texels` | `1024` | scale the UV charts to fill the UV square and keep 8 texels between them for a texture of texels per side, a power of two from 64 to 4096, whatever the size of the model; .stl, .3mf and .step output needs -unwrap-uv |
| `-vertex-ao strength` |  | bake ambient occlusion into linear COLOR\_0 on a palette atlas, with strength from 0 (off) to 1 |

## kiln assemble

Compile and combine organic \*.sculpt.yaml parts (with skins), hard-surface \*.cad.yaml parts and procedural PBR materials into a standard .glb and/or \*.scene.yaml, or into .obj, .stl, .3mf, .step, .fbx or USD.

```sh
kiln assemble [flags] <file.assembly.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-exclude ids` |  | comma-separated part ids to omit from exported drawables while keeping them as fit/skin references |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output combined mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>.glb) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-preview file` |  | optional studio PBR preview PNG file |
| `-scene file` |  | optional standard NSGo Game \*.scene.yaml file referencing the exported .glb (needs a .glb -o) |
| `-seed N` |  | replace a \*.sculpt.yaml or \*.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with N |

## kiln kitbash

Combine modular 3D parts from a \*.kitbash.yaml spec into single or batch variants.

```sh
kiln kitbash [flags] <spec.kitbash.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count N` | `1` | number N of modular variants to generate (>= 1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merge-materials` |  | deduplicate matching materials and join compatible static rigid parts to reduce draw calls |
| `-o .glb` |  | output .glb file for single-variant export (default out/\<name>.glb when -count is 1) |
| `-out-dir directory` |  | output directory for batch variants (variant\_000.glb, variant\_001.glb, ...) |
| `-palette palette` |  | force a named palette from the spec instead of weighted random selection |
| `-seed seed` | `1` | deterministic PRNG seed |

## kiln scatter

Distribute instanced meshes across a surface with Poisson-disk sampling.

```sh
kiln scatter [flags] <surface>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apply` |  | with -engine nsgo, also write \<name>.scene.yaml: the baked terrain with the placement applied by NSGo Game, to compare with kiln's own scatter |
| `-count N` |  | target number N of placed instances (defaults to 100 when neither -count nor -density is set) |
| `-density pts/m^2` |  | target instance density in pts/m^2 of eligible surface area (excludes -count) |
| `-density-attr attribute` |  | scale density per point by a surface attribute in \[0, 1\]: color:\<r\|g\|b\|a> (COLOR\_0), weight:\<joint> (skin weight) or texture:\<r\|g\|b\|a> (-density-texture through TEXCOORD\_0) |
| `-density-texture file` |  | density mask image file sampled by -density-attr texture:\<channel> |
| `-density-threshold t` |  | drop points whose -density-attr factor is below t in \[0, 1\] |
| `-engine engine` |  | write the layers for an engine instead of baking them: nsgo writes -o \<name>.placement.yaml, an NSGo Game procedural placement the game re-runs per streamed cell, beside a prototype .glb per instance and the surface baked to a terrain |
| `-heightmap-res samples` | `257` | with -engine nsgo, heightmap samples along the longer side of the surface |
| `-include-surface` |  | include the base surface mesh in the exported .glb |
| `-instance file` |  | instance mesh files (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml, \*.sculpt.yaml), comma-separated or repeatable |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-height metres` |  | maximum surface Y elevation in metres |
| `-max-slope degrees` | `90` | maximum surface slope from +Y in degrees (0-180) |
| `-min-dist metres` |  | Poisson-disk minimum spacing in metres between placed instances |
| `-min-height metres` |  | minimum surface Y elevation in metres |
| `-normal-align float` |  | blend instance up-axis from world +Y (0) to surface normal (1) |
| `-o .glb` |  | output .glb file (required unless -points-only) |
| `-points-only` |  | compute and report placed transforms without exporting a .glb |
| `-rules file` |  | place the ordered layers, dependencies and keep-out zones of a rules file (.yaml) instead of the per-layer flags |
| `-scale-range min,max` | `1,1` | uniform random scale min,max (e.g. 0.8,1.3) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-sink metres` |  | embed each instance into the surface by metres along its negative aligned up-axis |
| `-tilt-max degrees` |  | maximum random pitch/roll tilt jitter in degrees (0-180) |
| `-weights weights` |  | comma-separated non-negative selection weights matching -instance (default: uniform) |
| `-yaw-random` | `true` | random yaw rotation (0-360 deg) around the aligned up-axis |

## kiln settle

Drop and settle rigid-body prop piles onto a ground mesh or flat floor.

```sh
kiln settle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count N` | `16` | number N of rigid-body prop instances to drop |
| `-drop-height metres` | `2` | initial drop clearance in metres above the ground surface |
| `-friction coefficient` | `0.6` | Coulomb friction coefficient (>= 0) |
| `-ground file` |  | optional ground/terrain file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml, \*.sculpt.yaml); defaults to a flat Y=0 floor |
| `-include-ground` |  | include the ground mesh in the exported .glb |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required unless -points-only) |
| `-points-only` |  | simulate and report settled transforms without exporting a .glb |
| `-prop file` |  | prop mesh files (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml, \*.sculpt.yaml), comma-separated or repeatable |
| `-random-rot` | `true` | randomize initial 3D orientation of each spawned prop |
| `-restitution e` | `0.15` | bounce restitution e in \[0, 1\] |
| `-scale-range min,max` | `1,1` | uniform random scale min,max (e.g. 0.7,1.3) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-spread metres` | `1.5` | horizontal spawn disk radius in metres |
| `-steps steps` | `120` | maximum rigid-body simulation steps (stops early when max velocity \< 1e-3) |
| `-weights weights` |  | comma-separated non-negative selection weights matching -prop (default: uniform) |

## kiln curve

Sweep a bevel profile or deform/array a 3D mesh along a spline curve.

```sh
kiln curve [flags] [curve.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-array-count N` |  | repeat the mesh N times along the curve, overriding -array-fit-curve (with -deform) |
| `-array-fit-curve` |  | repeat the mesh along the curve to fill its arc length (with -deform) |
| `-array-gap metres` |  | spacing gap in metres between tiled instances along the curve (with -deform) |
| `-caps` | `true` | cap the start and end of closed profiles on open curves |
| `-closed` |  | close the curve into a seamless loop |
| `-color #rrggbb` | `#b8b8b8` | material base sRGB #rrggbb color |
| `-deform .glb` |  | deform an input .glb/\`.gltf\`/\`.obj\`/\`.stl\` mesh along the curve instead of sweeping a profile |
| `-deform-axis axis` | `z` | source mesh forward axis mapped along curve arc length: x, y or z (with -deform) |
| `-deform-offset offset` |  | starting arc-length offset in metres along the curve (with -deform) |
| `-double-sided` |  | mark the material double-sided (defaults to true for -profile ribbon) |
| `-endpoint` |  | clamp an open NURBS curve to reach its first and last control points (with -spline nurbs) |
| `-from-mesh model` |  | sweep the profile along chains of edges of a .glb, .gltf, .obj or .stl model or scene instead of -points; each chain splits at junctions and becomes its own open or closed curve, polyline unless -spline is given |
| `-from-mesh-angle degrees` | `30` | crease angle in degrees for -from-mesh-edges sharp |
| `-from-mesh-edges mode` | `boundary` | edges to chain with -from-mesh, by mode: boundary (open rims) or sharp (rims plus creases of at least -from-mesh-angle) |
| `-height metres` | `0.1` | cross-section height in metres for -profile rect |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-order order` | `4` | NURBS order 2-6, one more than the degree (with -spline nurbs) |
| `-points x,y,z` |  | semicolon-separated x,y,z control points (e.g. "0,0,0;1,0.5,0;2,0,0") |
| `-profile profile` | `circle` | bevel cross-section profile: circle, rect, ribbon or custom |
| `-profile-segments N` | `12` | radial segments N for -profile circle |
| `-radius metres` | `0.05` | tube radius in metres for -profile circle |
| `-rigid-instances` |  | place rigid unbent instances oriented along the curve tangent instead of bending vertices (with -deform) |
| `-sag metres` |  | catenary gravity droop in metres along -Y between control points |
| `-save-curves dir` |  | also write each chained path as a curve YAML into dir (with -from-mesh) |
| `-segments N` | `16` | subdivisions N per control-point span |
| `-spline type` | `catmull-rom` | spline interpolation type: catmull-rom, bezier, polyline or nurbs |
| `-stretch-to-fit` |  | stretch the deformed mesh or tiled array to span the full curve arc length (with -deform) |
| `-taper factor` | `1` | end profile scale factor linearly interpolated from 1 at start to factor at end |
| `-taper-curve t,scale` |  | semicolon-separated t,scale keys of a smooth taper curve over normalized arc length, multiplying -taper and point radius (e.g. "0,0.2;0.3,1;1,0") |
| `-twist degrees` |  | total axial twist in degrees from start to end of the curve |
| `-uv-scale repeats` | `1` | V texture tiling repeats per metre of cumulative arc length |
| `-vertex-color-t` |  | write normalized arc-length t in \[0,1\] to vertex color R (and profile u to G) |
| `-width metres` | `0.2` | cross-section width in metres for -profile rect or ribbon |

## kiln skinmesh

Generate a watertight organic mesh and optional armature from a branching node/edge graph.

```sh
kiln skinmesh [flags] [spec.skin.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend factor` | `0.55` | smooth-union blend factor relative to edge radius (>= 0; 0 for sharp union) |
| `-color #rrggbb` | `#b8b3ad` | material base sRGB #rrggbb color |
| `-edges spec` |  | inline edge graph spec as "x,y,z\[:r\|rx,ry\] -> x,y,z\[:r\|rx,ry\]; ..." (alternative to spec.skin.yaml) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic 0..1` |  | material metallic 0..1 |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `0.08` | default node radius in metres for -edges endpoints that omit :r |
| `-resolution N` | `48` | voxel extraction resolution N along the longest axis (12-1024) |
| `-rig` |  | build a matching glTF armature from the node graph (BFS tree) and bind skin weights |
| `-root id` |  | root node id for the -rig skeleton tree (defaults to node marked root, "root", or first node) |
| `-roughness 0..1` | `0.55` | material roughness 0..1 |
| `-smooth N` |  | Taubin volume-preserving smoothing passes N (>= 0) |
| `-subdivide N` |  | Loop subdivision levels N (0-3) |

## kiln haircard

Generate real-time game hair-card strips from style presets or guide curves, or concentric fur-shell layers.

```sh
kiln haircard [flags] [input.glb]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas png` |  | hair-card atlas png (from texhaircard) embedded as the alpha-masked base colour, tinted by -color when set (-mode cards) |
| `-atlas-tiles N` |  | map each strand's U onto one of N equal atlas tiles, matching texhaircard -tiles (0-16, -mode cards) |
| `-child-mode mode` | `interpolated` | child mode: interpolated (blend the nearest guides on the surface) or simple (scatter around each guide) (-children) |
| `-child-radius metres` |  | root scatter radius in metres for simple children or a single guide (0 scales with head size, -children) |
| `-children N` |  | child strands N grown from the guides (0-1024; 0 puts one card on each guide, -guides) |
| `-clump factor` |  | clump factor in \[-1, 1\]: pull child tips toward their nearest guide, or spread them when negative (-children) |
| `-color #rrggbb` |  | material base sRGB #rrggbb color (defaults to #3b2618 for cards; preserves source material for fur-shells) |
| `-curl factor` |  | helical wave curl amplitude factor (>= 0; omit for style default, -mode cards) |
| `-gravity factor` |  | gravity droop strength factor (omit for style default, -mode cards) |
| `-gravity-droop metres` |  | downward Y droop in metres at the outermost fur shell, scaling with h^2 (-mode fur-shells) |
| `-groom file` |  | also write the cards' centrelines as an Alembic groom file .abc for Unreal's groom importer: one linear curve per card with the card's width at each point and a root UV projected about the head's centre, and with -children the guides as guide curves; Y up in metres, so import it at scale 100 (-mode cards) |
| `-guides file` |  | guide curves YAML file (guides: a list of kiln curve documents, each drawn root to tip) to grow cards along instead of a -style preset (-mode cards) |
| `-head file` |  | custom head mesh file (.glb/.gltf/.obj/.stl) to conform hair-card roots and drape over (-mode cards) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kink metres` |  | kink curl radius in metres around each child's axis (-children) |
| `-kink-freq turns` |  | kink curl turns along a child (0 uses 2, -kink) |
| `-layers N` | `8` | concentric shell layer count N (2-64, -mode fur-shells) |
| `-length metres` |  | strand length in metres for -mode cards (0 uses style default), or outer fur offset in \`metres\` for -mode fur-shells (0 uses 0.04) |
| `-length-random fraction` |  | random child shortening fraction in \[0, 1\] (-children) |
| `-mode mode` | `cards` | generation mode: cards or fur-shells |
| `-o .glb` |  | output .glb file (required), with the shader masks in the \_HAIR\_MASK VEC3 attribute instead of COLOR\_0 |
| `-roughness metres` |  | seeded per-child waviness at the tip in metres (-children) |
| `-seed seed` | `42` | deterministic RNG seed (-mode cards) |
| `-segments N` | `8` | lengthwise subdivisions N per hair-card strand (2-64, -mode cards) |
| `-strands N` | `32` | number of hair-card strands N (1-1024, -mode cards) |
| `-style preset` | `bob` | hairstyle preset for -mode cards: bob, long, spiky, ponytail or mohawk |
| `-width metres` |  | hair-card ribbon width in metres (0 scales with head size and style, -mode cards) |

## kiln terrain

Generate procedural or heightmap terrain with hydraulic erosion and game splatmap export.

```sh
kiln terrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-collider shape` |  | with -export nsgo, also write a scene whose terrain object has a collider3d of this shape: heightfield |
| `-erode N` |  | deterministic hydraulic erosion water droplets N (0-1000000) |
| `-erode-radius cells` | `3` | Gaussian hydraulic erosion brush radius in cells (1-16) |
| `-export format` |  | also export the terrain for an engine terrain system into -out-dir: format nsgo, unity, unreal |
| `-falloff shape` |  | edge falloff shape to base height replacing the preset's (island has a radial coast): none, radial, square |
| `-falloff-width fraction` | `0.35` | -falloff ramp width as a fraction (0-1\] of the half-extent |
| `-flatten x,z,radius[,height]` |  | level gameplay pads x,z,radius\[,height\] in metres, separated by ';' (no height = mean elevation inside the pad) |
| `-flatten-blend metres` | `4` | smoothstep blend ring width in metres (>= 0) around each -flatten pad |
| `-foliage preset` |  | with -export nsgo, add NSGo Game foliage layers to the terrain file, each with a density map from its splat layers and erosion maps: a preset (temperate, desert, alpine) or a rules file (see kiln spec foliagerules); also writes a scene placing the terrain |
| `-foliage-budget N` | `100000` | warn when -foliage places more than N instances at full density, counted with NSGo Game's own scatter |
| `-height metres` | `16` | maximum terrain elevation in metres (> 0) |
| `-height-out .png` |  | optional output 16-bit grayscale heightmap .png |
| `-heightmap file` |  | external heightmap file: 8/16-bit grayscale .png, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr (overrides -preset) |
| `-heightmap-res C` |  | samples C or \`CxR\` of a -heightmap .r16, .raw or .r32 file that is not square |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layer-array` |  | with -export, also write the layers' albedo, normal and ORM as texture array sheets (see kiln texarray), slice i for weight channel i; needs -layer-biome or -layer-rules with at most 4 layers |
| `-layer-biome preset` |  | export layers from this kiln splat biome preset instead of grass, rock, sand and snow: alpine, desert, volcanic, coastal, forest |
| `-layer-rules [name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:map>t\|:map<t...]` |  | export layers from kiln splat rules, up to 8 (see kiln splat -rules), which may test this terrain's erosion maps: \[name=\]minAlt-maxAlt:minSlope-maxSlope\[:concavity\[:weight\]\]\[:map>t\|:map\<t...\] |
| `-maps names` |  | also write erosion data maps as 16-bit grayscale PNGs at heightmap resolution: comma-separated names from flow, wear, deposition, talus, or all (flow, wear and deposition need -erode, talus -thermal) |
| `-maps-out prefix` |  | path prefix for -maps files, written as \<prefix>.\<map>.png (default: -o without .glb, else \<out-dir>/terrain) |
| `-noise basis` |  | noise basis replacing the preset's primary noise: fbm, ridged, hybrid, hetero, voronoi |
| `-o .glb` |  | output .glb terrain file (required unless -export is set) |
| `-octaves N` | `6` | noise octave count N (1-12) |
| `-out-dir directory` |  | output directory for -export files |
| `-preset preset` | `mountains` | procedural terrain preset: mountains, hills, canyon, island, dunes, plateau |
| `-res N` | `128` | grid vertex resolution N or \`NxN\` (2-1024 per axis) |
| `-scale scale` | `1` | procedural noise frequency scale (> 0) |
| `-seed seed` |  | deterministic integer seed for noise and hydraulic erosion |
| `-size W` | `64` | world footprint W or \`WxD\` in metres (e.g. 64 or 64x32) |
| `-skirt metres` |  | vertical border skirt wall depth in metres (>= 0) to hide chunk seams |
| `-splatmap .png` |  | optional output RGBA splatmap .png (R=grass, G=rock, B=sand, A=snow) |
| `-talus degrees` | `35` | steepest stable slope in degrees for -thermal (5-85) |
| `-terraces N` |  | strata step count N (0-64) replacing the preset's (canyon 6, others 0) |
| `-thermal N` |  | thermal erosion passes N (0-500) that slump slopes steeper than -talus into scree |
| `-uv-scale factor` | `1` | UV0 scale factor across the terrain (> 0; 1 maps \[0,1\] 1:1 to splatmap) |
| `-warp amount` |  | domain warp amount (0-4) replacing the preset's (mountains 0.32, hills 0.2, others 0) |
| `-weightmaps` |  | with -export nsgo, write one grayscale weight map per layer instead of RGBA splat maps |

## kiln splat

Generate 4- or 8-layer terrain splatmaps from heightmaps and bake height-lerp PBR composite textures.

```sh
kiln splat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bake` |  | also bake height-lerp albedo.png, normal.png and orm.png when generating a splatmap from -heightmap |
| `-biome preset` | `alpine` | built-in biome preset for splatmap rules and procedural PBR layers: alpine, desert, volcanic, coastal, forest |
| `-contrast N` | `0.2` | height-lerp blend sharpness N (0.01-1.00; lower is sharper, 1.0 approaches linear) |
| `-height-scale scale` | `16` | vertical elevation scale (> 0) for heightmap slope, concavity and macro normal derivation |
| `-heightmap file` |  | input heightmap file to generate a normalized RGBA splatmap (and optional macro normals for baking): 8/16-bit grayscale .png, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr, whose relief over its cell size sets -height-scale unless given |
| `-heightmap-res C` |  | samples C or \`CxR\` of a -heightmap .r16, .raw or .r32 file that is not square |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layer-size pixels` | `128` | procedural biome PBR tile resolution in pixels (16-1024) |
| `-layers albedo=...;height=...;orm=...;normal=...` |  | optional comma-separated custom PBR layers (up to 8: R/G/B/A of splatmap.png, then of splatmap1.png): a directory with albedo/height/normal/orm PNGs, albedo=...;height=...;orm=...;normal=..., \`albedo;height;orm\[;normal\]\`, or a single albedo image |
| `-maps map=file.png` |  | data maps that -rules conditions test, as comma-separated map=file.png pairs the size of -heightmap, such as the flow and deposition maps of kiln terrain -maps |
| `-noise N` | `0.15` | organic multi-octave fBM edge breakup strength N (0.00-1.00) |
| `-normal-strength multiplier` | `1` | tangent-space normal slope multiplier (>= 0) |
| `-out-dir directory` |  | output directory for splatmap.png, splatmap1.png (5-8 layers), albedo.png, normal.png, orm.png and splat.json (required) |
| `-rules [name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:map>t\|:map<t...]` |  | optional comma-separated overrides for up to 8 splatmap layer rules (rules 5-8 add splatmap1.png), each optionally ending in conditions on -maps data maps (flow, wear, deposition, talus, latitude; deposit is short for deposition) with a threshold in (0, 1): \[name=\]minAlt-maxAlt:minSlope-maxSlope\[:concavity\[:weight\]\]\[:map>t\|:map\<t...\] |
| `-seed seed` | `42` | deterministic integer seed for edge breakup noise and procedural biome layers |
| `-splatmap .png` |  | input RGBA splatmap .png to bake height-lerp PBR composite textures (albedo, normal, ORM); give two comma-separated files for 5-8 layers |
| `-tiling factor` | `4` | material layer UV repeat factor (> 0) across the terrain |

## kiln road

Generate a terrain-conforming spline road, path or river and carve terrain corridors.

```sh
kiln road [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-width metres` | `2` | smoothstep shoulder blend width in metres for terrain carving (>= 0) |
| `-carve-depth metres` |  | vertical carve depth in metres below road centerline (defaults to 0 for road/path, 0.8 for river) |
| `-carve-out .glb` |  | optional output .glb for the carved/flattened terrain mesh (requires -terrain) |
| `-closed` |  | close the spline into a seamless loop |
| `-color #rrggbb` |  | optional base sRGB #rrggbb color override (defaults per mode) |
| `-curb-height metres` | `0.12` | raised curb height in metres (>= 0; defaults to 0.12 for road, 0 for path/river) |
| `-include-terrain -o` |  | output both carved terrain and road together in -o (requires -terrain) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift metres` | `0.03` | vertical lift above terrain in metres to prevent Z-fighting |
| `-mode mode` | `road` | cross-section mode: road, path, river |
| `-o .glb` |  | output .glb file (required), with the cross-section mask (R centre to edge, G curb and shoulder, A edge fade) in the \_ROAD\_MASK VEC4 attribute instead of COLOR\_0 |
| `-points x,z` |  | semicolon-separated 2D x,z or 3D \`x,y,z\` Catmull-Rom control points (required) |
| `-roughness roughness` |  | optional material roughness override in \[0,1\] (defaults per mode) |
| `-segments N` |  | uniform arc-length segments N (0 auto-spaces every 0.5 m) |
| `-shoulder metres` | `0.6` | shoulder width per side in metres (>= 0; defaults per mode) |
| `-smooth-grade iterations` | `4` | longitudinal elevation smoothing iterations for driveable grades (>= 0) |
| `-terrain .glb` |  | optional input terrain .glb/\`.gltf\`/\`.obj\`/\`.stl\` mesh for vertical projection and carving |
| `-uv-scale scale` | `1` | V texture tiling scale multiplier along arcLength/width (> 0) |
| `-width metres` | `4` | main road, path or river surface width in metres (> 0) |

## kiln roadnet

Generate a road network with T, X and Y junctions, roundabouts, a terrain carve and a lane graph.

```sh
kiln roadnet [flags] [network.yaml | network.json]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-width metres` | `2` | carve blend width in metres beyond the roads and junctions (>= 0) |
| `-carve-out .glb` |  | optional output .glb for the terrain carved under the whole network (requires -terrain) |
| `-color #rrggbb` |  | road base sRGB #rrggbb color |
| `-crosswalks` |  | paint a zebra crosswalk across every arm of every junction |
| `-curb-height metres` | `0.12` | raised curb height in metres (>= 0) |
| `-fillet metres` | `4` | curb return radius in metres at junction corners and roundabout entries |
| `-include-terrain` |  | put the carved terrain into -o with the network (requires -terrain) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lane-graph .json` |  | optional output .json lane graph: lane centre lines per direction and the connections through each junction |
| `-lane-width metres` | `3.5` | lane width in metres |
| `-lanes N` | `1` | lanes per direction N, unless the network file or an edge sets them |
| `-lift metres` | `0.03` | vertical lift above terrain in metres |
| `-o .glb` |  | output .glb file (required), with the cross-section mask (R centre to edge, G curb and shoulder, A edge fade) in the \_ROAD\_MASK VEC4 attribute instead of COLOR\_0 |
| `-points x,z` |  | a spline's semicolon-separated x,z or \`x,y,z\` control points, as kiln road reads them; repeat for each road, and roads are joined where they meet |
| `-roughness roughness` | `0.85` | road material roughness in \[0,1\] |
| `-roundabouts` |  | make every junction of three or more roads a roundabout |
| `-shoulder metres` | `0.6` | shoulder width per side in metres (>= 0) |
| `-smooth-grade iterations` | `4` | longitudinal elevation smoothing iterations (>= 0) |
| `-snap metres` | `1` | with -points, join spline ends and crossings closer than metres |
| `-stop-lines` |  | paint a stop line across the lanes arriving at every junction |
| `-terrain .glb` |  | optional terrain .glb/\`.gltf\`/\`.obj\`/\`.stl\` mesh the network follows and carves |
| `-u-turns` |  | allow U-turns at every node in the lane graph |
| `-uv-scale scale` | `1` | V texture tiling scale along arcLength/width (> 0) |

## kiln pathexport

Export curves, roads, lane graphs, racing lines, patrol routes, camera rails and scene marker chains as Godot Path3D, Unity Splines, Unreal spline and NSGo Game path3d files, or with -2d points, curves and Tiled polylines as Godot Path2D and NSGo Game path2d files.

```sh
kiln pathexport [flags] [curve.yaml | waypoints.json | lanes.json | patrol.json | cam.cutscene.yaml | scene.yaml | model | map.tmx]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-2d` |  | write 2D paths, x right and y down in pixels as Tiled, Godot 2D and NSGo Game 2D scenes use them, from -points x,y, a \*.curve.yaml drawn at z 0 or the polyline and polygon objects of a Tiled map (-from tiled) |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-closed` |  | close a curve, road, scene or camtrack path, or a -2d -points path, into a loop |
| `-engine engines` | `godot,unity,unreal,nsgo` | comma-separated engines: godot (\<name>.paths.tscn of Path3D nodes), unity (\<name>.paths.unity.json and .cs building Splines package containers), unreal (\<name>.paths.unreal.json and .py placing spline actors) or nsgo (\<name>.paths.scene.yaml of path3d objects); with -2d godot (\<name>.paths2d.tscn of Path2D nodes) or nsgo (\<name>.paths2d.scene.yaml of path2d objects) (default all the mode's engines) |
| `-follow-mode mode` | `loop` | with -follow-speed, the mode the follower runs in: loop, pingpong, once (round and round, back and forth, or once to the end) |
| `-follow-rotate` |  | with -follow-speed, turn the follower to face along the path |
| `-follow-speed speed` |  | with -2d, put a follower on each path moving at this speed in pixels per second: an NSGo Game path\_follow2d child, or a Godot PathFollow2D with a built-in script |
| `-from kind` |  | source kind: curve, road, roadnet, track, patrol, camtrack, scene, tiled (default from the file: \*.curve.yaml, kiln track -waypoints, kiln roadnet -lane-graph or kiln patrol -o JSON, \*.cutscene.yaml, a scene or model, or a Tiled .tmx or .tmj map; curve with -points alone) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-markers names` |  | with -from scene, the comma-separated node names the path runs through in order; a name with \* or ? matches nodes, in natural name order |
| `-name name` |  | output file and single-path name (default the input's stem, or path) |
| `-objects names` |  | with -from tiled, the comma-separated object names to export; a name with \* or ? matches objects (default every polyline and polygon object) |
| `-out-dir directory` |  | output directory (required) |
| `-points x,y,z` |  | semicolon-separated x,y,z control points of a curve, or x,z or x,y,z of a road, or with -2d x,y in pixels with y down, instead of a file |
| `-spline kind` | `catmull-rom` | with -from scene or camtrack, or -2d -points or -from tiled, the kind: catmull-rom through the points or polyline between them (default polyline for -from tiled) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity paths and their editor script into this .unitypackage file |
| `-width metres` |  | path width in metres at points whose source has none (a road's default is kiln road's) |

## kiln water

Generate Gerstner ocean/water mesh and seamless wave normal, caustics and flow maps.

```sh
kiln water [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplitude metres` |  | wave vertical amplitude in metres (0 uses preset default) |
| `-caustics-out .png` |  | optional output seamless tileable Voronoi-ridge caustics .png |
| `-choppiness choppiness` |  | horizontal Gerstner crest choppiness (0 uses preset default) |
| `-flow-mode mode` | `river` | 2D flow-map mode: river, vortex, radial, turbulent |
| `-flowmap-out .png` |  | optional output 2D flow-map .png (R=flowX\*0.5+0.5, G=flowY\*0.5+0.5, B=speed) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-out .png` |  | optional output seamless tileable tangent-space wave normal .png |
| `-o .glb` |  | optional output .glb Gerstner water mesh file, with the wave mask (R height, G foam and crest, B slope) in the \_WAVE\_MASK VEC4 attribute instead of COLOR\_0 |
| `-preset preset` | `ocean` | wave spectrum preset: calm, ocean, choppy, stylized |
| `-res N` | `128` | mesh grid vertex resolution N or \`NxN\` (2-1024 per axis) |
| `-seed seed` |  | deterministic integer seed for wave directions, phases and maps |
| `-size W` | `64` | world footprint W or \`WxD\` in metres (e.g. 64 or 64x32) |
| `-tex-size pixels` | `512` | baked texture width and height in pixels (16-4096) |
| `-time seconds` |  | wave simulation time in seconds |
| `-uv-scale factor` | `1` | UV0 repeat factor across the water mesh (> 0) |

## kiln tree

Generate a procedural game tree with bark tubes, canopy-normal leaf cards and wind weights.

```sh
kiln tree [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bark-color #rrggbb` |  | bark material base sRGB #rrggbb color (empty uses preset default) |
| `-branches N` |  | primary child branch count N (1-64; 0 uses preset default) |
| `-gnarl factor` |  | branch curvature and organic jitter factor (>= 0; omit for preset default) |
| `-height metres` |  | target tree height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leaf-color #rrggbb` |  | foliage material base sRGB #rrggbb color (empty uses preset default) |
| `-leaf-density multiplier` |  | foliage leaf-card density multiplier (>= 0, 0 strips leaves; omit for preset default) |
| `-leaf-size metres` |  | leaf card size in metres (0 scales with preset and height) |
| `-levels N` |  | branching recursion depth N (1-4; 0 uses preset default) |
| `-o .glb` |  | output .glb file (required) |
| `-preset preset` | `oak` | tree species preset: oak, pine, birch, dead or bush |
| `-seed seed` | `42` | deterministic RNG seed |
| `-trunk-radius metres` |  | base trunk radius in metres (0 scales with preset and height) |

## kiln grass

Generate procedural game grass, wheat, fern, wildflower or moss clumps with wind weights.

```sh
kiln grass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades N` |  | blade, stalk, frond or leaf count N (3-256; 0 uses preset default, 18 for tuft) |
| `-color #rrggbb` |  | foliage material base sRGB #rrggbb color (empty uses preset default) |
| `-droop factor` |  | blade arch and gravity droop factor (>= 0; omit for preset default) |
| `-flower-color #rrggbb` |  | blossom material base sRGB #rrggbb color for the flower preset (empty uses preset default) |
| `-height metres` |  | clump height in metres (0 uses preset default, 0.45 for tuft) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required for single-preset export) |
| `-out-dir directory` |  | output directory for -preset kit batch export |
| `-preset preset` | `tuft` | groundcover preset: tuft, wheat, fern, flower, moss, or kit (all 5 presets) |
| `-radius metres` |  | clump footprint radius in metres (0 uses preset default, 0.25 for tuft) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-width metres` |  | blade or frond width in metres (0 scales with preset and height) |

## kiln rock

Generate procedural game boulders, cliffs, crystals, asteroids, pebbles and slabs.

```sh
kiln rock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #rrggbb` |  | material base sRGB #rrggbb color (empty uses preset default) |
| `-count N` | `1` | number of rock variations N to batch-generate into -out-dir (1-256) |
| `-facets N` |  | Voronoi planar fracture facet count N (0-64; omit for preset default) |
| `-flat-bottom` | `true` | flatten the base so the rock sits solidly on terrain (defaults false for asteroid unless set) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss-vcolor` | `true` | bake COLOR\_0 vertex colors (R=upward moss/snow slope, G=crevice AO, B=height, A=1) |
| `-o .glb` |  | output .glb file (required unless -out-dir is set) |
| `-out-dir directory` |  | output directory for batch rock variations (rock\_000.glb, ...) |
| `-preset preset` | `boulder` | rock preset: boulder, cliff, crystal, asteroid, pebble, slab |
| `-roughness-geo amplitude` |  | FBM/ridged geometric roughness amplitude (0-1.5; omit for preset default) |
| `-scale sx,sy,sz` |  | non-uniform proportions sx,sy,sz or uniform \`s\` (omit for preset default) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-strata strength` |  | horizontal geological strata ledge strength (0-2.0; omit for preset default) |
| `-subdiv N` | `3` | geodesic icosphere subdivision level N (2-5) |

## kiln arch

Generate grid-snapped modular game architecture pieces or a full 10-piece level kit.

```sh
kiln arch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-door-height metres` |  | doorway or archway opening height in metres (0 uses default) |
| `-door-width metres` |  | doorway or archway opening width in metres (0 uses default) |
| `-floor-color #rrggbb` | `#9e988e` | floor and roof material base sRGB #rrggbb color |
| `-grid metres` | `2` | modular grid cell width in metres |
| `-height metres` | `3` | story wall and stair height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-no-trim` |  | omit baseboard, crown, frame, stringer and fascia trim moldings |
| `-o .glb` |  | output .glb file (required for single-piece export) |
| `-out-dir directory` |  | output directory for -piece kit batch export |
| `-piece piece` | `wall` | architectural piece: wall, wall-door, wall-window, corner, floor, stairs, pillar, archway, roof-gable, fence, or kit (all 10 pieces) |
| `-roof-pitch degrees` | `35` | gable roof pitch angle in degrees (5-75) |
| `-segments N` | `12` | radial segment count N for archway curve and pillar shaft (4-64) |
| `-sill-height metres` |  | window sill height above floor in metres (0 uses default) |
| `-steps N` | `12` | stair step count N (2-64) |
| `-thickness metres` | `0.25` | wall and floor slab thickness in metres |
| `-trim-color #rrggbb` | `#8c7d6b` | trim material base sRGB #rrggbb color |
| `-wall-color #rrggbb` | `#d4cfc5` | wall material base sRGB #rrggbb color |
| `-window-height metres` |  | window opening height in metres (0 uses default) |
| `-window-width metres` |  | window opening width in metres (0 uses default) |

## kiln building

Generate procedural multi-story game buildings or street-aligned city blocks.

```sh
kiln building [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-block NxM` | `0x0` | city block grid NxM (e.g. 3x2) of varied seeded buildings; 0x0 generates a single building |
| `-depth metres` | `6` | building footprint depth along Z in metres |
| `-facade-color #rrggbb` |  | facade material base sRGB #rrggbb color (empty uses style default) |
| `-floor-height metres` | `3.2` | height per story in metres |
| `-floors N` | `4` | number of stories N (1-12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (single building or combined city block) |
| `-out-dir directory` |  | output directory for individual building \`.glb\` files in -block mode |
| `-roof type` |  | roof type: flat, gable, hip, or spire (empty uses the style default) |
| `-roof-color #rrggbb` |  | roof material base sRGB #rrggbb color (empty uses style default) |
| `-seed seed` | `1` | deterministic RNG seed for facade, lighting, and block variations |
| `-spacing metres` | `2` | street/alley spacing between buildings in -block mode in metres |
| `-style style` | `modern` | building style: medieval, modern, scifi, warehouse, tower, or mixed (with -block) |
| `-trim-color #rrggbb` |  | trim material base sRGB #rrggbb color (empty uses style default) |
| `-width metres` | `8` | building footprint width along X in metres |

## kiln floorplan

Generate a walkable multi-storey building interior and its room graph from a footprint.

```sh
kiln floorplan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-corridor-width metres` | `1.5` | smallest clear corridor width in metres |
| `-depth metres` |  | preset footprint depth along Z in metres (0 uses 8 for rect, 14 otherwise) |
| `-door-height metres` | `2.1` | doorway height in metres |
| `-door-width metres` | `0.9` | doorway width in metres |
| `-engine engine` |  | also write the level for this engine beside -o: nsgo, an NSGo Game \<stem>.scene.yaml that keeps it editable as CSG, each storey and the roof a combiner with a collider whose box primitives are the walls, slabs and trim and whose subtract boxes are the doorways and windows, with its \<stem>.\<material>.material.yaml files and the stairs and furniture in \<stem>.props.glb |
| `-floor-height metres` | `3.2` | floor-to-floor height in metres |
| `-floors N` | `2` | number of storeys N (1-12) |
| `-footprint shape` | `rect` | footprint shape (rect, l, u, t) sized by -width and -depth, or corners "x,z x,z ..." in metres with axis-aligned edges on a 0.5 m grid |
| `-furnish` |  | furnish rooms by type: living, bed, kitchen, office and storage |
| `-graph JSON` |  | room graph JSON file (empty writes \<out>.rooms.json) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-room metres` | `2.4` | smallest clear room width and depth in metres |
| `-o .glb` |  | output .glb file |
| `-seed seed` | `1` | deterministic seed for the room layout, lit windows and furniture |
| `-style style` | `modern` | facade, stairs and furniture style: medieval, modern, scifi, warehouse, tower |
| `-wall-thickness metres` | `0.15` | interior wall thickness in metres |
| `-width metres` |  | preset footprint width along X in metres (0 uses 12 for rect, 16 for l, 18 for u and t) |

## kiln interiormap

Bake fake-interior room atlases and tag building windows with a room per window for an interior-mapping shader.

```sh
kiln interiormap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas .png` |  | bake the room atlas to this .png, rooms across and variants down, with its grid in a .json beside it |
| `-cell pixels` | `256` | room image width and height in pixels (16-1024) |
| `-depth float` | `1` | room depth over its width (0.1-4), which the shader's room depth must match; the back wall fills 1/(1+2\*depth) of a cell |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-engine files` |  | engine files to write beside -o, needing -atlas: nsgo (\<name>.scene.yaml, an NSGo Game scene of \<name>.shell.glb and of \<name>.windows.glb drawn through \<name>.interior.material.yaml and kiln\_interior.wgsl) |
| `-facade model` |  | building model or scene (such as kiln building output) whose glass faces become interior windows |
| `-glass names` | `glass,emissive` | comma-separated glass material names whose outward vertical faces are windows |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit-ratio 0-1` | `0.35` | share of windows given a lit variant, 0-1, for night |
| `-min-window metres` | `0.3` | smallest window width and height in metres; smaller glass stays glass |
| `-o .glb` |  | tagged facade output .glb, with the windows in an "interior" material |
| `-preview .png` |  | render the tagged facade with its rooms to this .png (needs -atlas and -facade) |
| `-preview-size WxH` | `640x480` | preview WxH in pixels |
| `-rooms rooms` | `4` | number of furnished rooms, the atlas columns (1-16) |
| `-seed seed` | `1` | seed for the rooms and for which window shows which room |
| `-style style` | `modern` | furniture style: medieval, modern, scifi, tavern |
| `-variants modifiers` | `unlit,lit,lit+curtains,lit+occupied` | comma-separated atlas rows, each '+'-joined modifiers: lit or unlit, curtains or blinds, occupied or empty, warm or cool (with lit) |

## kiln dungeon

Generate a procedural BSP or ASCII tilemap-to-3D game dungeon level.

```sh
kiln dungeon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ceiling` |  | generate ceiling slabs over walkable cells |
| `-ceiling-color #rrggbb` | `#4e4a45` | ceiling material base sRGB #rrggbb color |
| `-floor-color #rrggbb` | `#6f6a63` | floor material base sRGB #rrggbb color |
| `-grid metres` | `2` | grid cell size in metres |
| `-height metres` | `3` | wall height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map file` |  | ASCII 2D tilemap file (# wall, . floor, D door, P pillar, S stairs, C chest, L light, @ player); omits procedural BSP generation |
| `-o .glb` |  | output .glb file (required) |
| `-rooms N` | `6` | target room count N for procedural BSP generation (1-64) |
| `-scene-out .scene.yaml` |  | optional .scene.yaml file referencing the exported \`.glb\` with point lights at every L marker |
| `-seed seed` | `1` | deterministic RNG seed for procedural generation |
| `-size WxD` | `20x20` | procedural dungeon grid dimensions WxD in cells (9x9 to 128x128) |
| `-trim-color #rrggbb` | `#595047` | trim material base sRGB #rrggbb color |
| `-wall-color #rrggbb` | `#8d867b` | wall material base sRGB #rrggbb color |
| `-wall-thickness metres` | `0.3` | wall slab and doorway thickness in metres |

## kiln world

Generate a metroidvania or Zelda-like world of connected rooms, as lock-and-key and cyclic dungeon generators (Dormans, Unexplored) do: NSGo Game's progression graph with keys and abilities before their locks and loops within a zone, rooms of one to two by two screens on a grid with doors on their shared walls, each room's tiles planned by kiln tilemap's generators in its zone's theme, and a solver proving every key and room is reachable, written as an NSGo Game room map and minimap, a Tiled world of per-room maps and an LDtk world, with an overview PNG.

```sh
kiln world [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attempts number` | `16` | number of worlds to try, 1..1000, each from the seed and its attempt number, until one lays out and solves |
| `-cell WxH` | `20x12` | screen cell WxH in tiles, 8x6..64x64; a room is one to two by two cells |
| `-items names` |  | comma-separated names of the keys in lock order, which also sets -keys (default double-jump, dash, red-key, ... as many as -keys) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keys number` | `3` | number of locked doors on the critical path, 0..12 and at most -rooms minus 2, each opened by a key or ability found in an earlier zone |
| `-loops number` | `1` | number of extra doors, 0..8, closing cycles within a zone, so the world is not a tree |
| `-o dir` | `out/world` | output dir for world.rooms.yaml and world.worldmap.yaml, and with -tileset world.world, rooms/\<room>.tmj and world.ldtk |
| `-preview file` |  | also write an overview PNG file of the rooms, doors, locks and keys in their colours and the critical path |
| `-preview-scale pixels` | `4` | overview pixels per tile, 1..64; with -tileset the tiles are drawn sampled down |
| `-room-templates file` |  | also write the rooms as an NSGo Game room templates file (.yaml, as procgen.ParseRoomTemplates reads), so a game lays out new dungeons of them with procgen.GenerateRooms: a template per room with its tiles inline (# solid, . open), its role and theme as tags and a door socket where each of its doors opens |
| `-rooms number` | `12` | number of rooms, 2..64: about half on the critical path from the start to the goal, the rest on branches |
| `-seed seed` | `1` | random seed; the same flags and seed write the same bytes |
| `-tileset file` |  | a tileset file to paint each room with, as kiln tilemap -tileset reads: the .json kiln tileset writes beside its sheet or a Tiled .tsx, of square blob or wang-edge tiles; it adds the Tiled world, a Tiled map per room and the LDtk project |

## kiln wfc

Lay out a level from a modular kit by wave function collapse: one tile, piece or nothing per grid cell, neighbours meeting only as the kit's tile sockets, its connectors or an example level allow, with pinned cells, per-piece weights and turns, the same level for the same seed, and the contradicting cells reported when there is none; writes a scene kiln export -level takes, or an NSGo Game grid map with its mesh library.

```sh
kiln wfc [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-border string` | `any` | what lies past the grid's X and Z edges: any (faces there are free) or empty (only faces that may meet nothing face out); below and above the grid stay free |
| `-budget int` | `1000` | how many choices the search may take back before it gives up and reports the contradiction |
| `-connectors` |  | place the kit's pieces by their connectors even when kit.json lists tiles, as for a kit that lists none |
| `-example scene` |  | learn adjacency from an example level scene placing the kit's pieces on its grid, instead of from the kit's tiles or connectors |
| `-fixed x,y,z=piece[@rot]` |  | pin a cell before the search, x,y,z=piece\[@rot\] in cells from 0 with rot 0, 90, 180 or 270 (any turn when left out) or piece empty, naming a tile when the kit's tiles lay out the level; repeatable |
| `-format format` | `scene` | the format to write: scene (one object per piece, placing the kit's own files) or gridmap (an NSGo Game \<name>.gridmap.yaml of cells and boxes at the 24 orientations, the \<name>.meshlib.glb mesh library it names, and a scene placing it) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kit directory` |  | modular kit: a directory holding kit.json, as kiln modular writes it, or the kit.json file |
| `-o scene` |  | output level scene; with -format scene in or above the kit's directory, since a scene names its models by path from its own directory (default \<kit dir>-level.scene.yaml beside the kit's directory) |
| `-rotations piece=rot/rot` |  | comma-separated piece=rot/rot turns a tile or piece may take, such as floor=0,wall=0/90 (default all four); not with -example, whose turns are those it places |
| `-rules file` |  | also write the adjacency as an NSGo Game WFC rule set file (.yaml, as procgen.ParseRules reads), so a game lays out new levels of the kit with procgen.WFC: a tile per tile or piece at each turn and the empty cell, named as -fixed names them (piece@rot or empty) and weighted as here, those of weight 0 left out, paired left and right along +X and up and down along +Z; a level one storey high only, since NSGo Game's rules are 2D, and without pins or a border, which procgen.WFC does not take |
| `-seed seed` | `1` | random seed; the same kit, flags and seed give the same level |
| `-size WxHxD` | `8x1x8` | grid in cells, WxHxD: W along X, H storeys up Y, D along Z; a cell is the kit's grid by its wallHeight |
| `-weights piece=weight` |  | comma-separated piece=weight draw weights of tiles or pieces relative to the rest (default each tile's kit.json weight, 1 per piece by connectors, or how often the example places it); 0 leaves one out unless pinned; the name empty weighs empty cells |

## kiln bridge

Generate procedural game bridges and elevated walkways or a full 4-style kit.

```sh
kiln bridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arch-rise metres` |  | arch vault rise in metres for stone-arch bridges (0 uses automatic rise) |
| `-arches N` | `1` | arch bay count N for stone-arch bridges (1-5) |
| `-deck-color #rrggbb` |  | deck material base sRGB #rrggbb color override (empty uses style default) |
| `-height metres` | `2.5` | pier depth below deck (or tower height for suspension) in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `10` | bridge span length along Z in metres |
| `-metal-color #rrggbb` |  | metal material base sRGB #rrggbb color override (empty uses style default) |
| `-o .glb` |  | output .glb file (required for single-style export) |
| `-out-dir directory` |  | output directory for -style kit batch export |
| `-railing-color #rrggbb` |  | railing material base sRGB #rrggbb color override (empty uses style default) |
| `-sag metres` | `0.6` | mid-span catenary sag in metres for suspension bridges |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-structure-color #rrggbb` |  | structure material base sRGB #rrggbb color override (empty uses style default) |
| `-style style` | `stone-arch` | bridge style: stone-arch, suspension, timber, catwalk, or kit (all 4 styles) |
| `-width metres` | `3` | bridge deck width along X in metres |

## kiln prop

Generate procedural game level-dressing props or a full 8-prop kit.

```sh
kiln prop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive-color #rrggbb` | `#ffaa33` | emissive material base sRGB #rrggbb color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #rrggbb` | `#4a4f55` | metal material base sRGB #rrggbb color |
| `-o .glb` |  | output .glb file (required for single-prop export) |
| `-out-dir directory` |  | output directory for -type kit batch export |
| `-scale factor` | `1` | uniform scale factor applied to the prop |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-stone-color #rrggbb` | `#9a968c` | stone material base sRGB #rrggbb color |
| `-type type` | `crate` | prop type: crate, barrel, chest, table, bench, lantern, signpost, column-ruin, or kit (all 8 props) |
| `-wood-color #rrggbb` | `#8b5a2b` | wood material base sRGB #rrggbb color |

## kiln weapon

Generate procedural RPG/action game weapons or a full 8-weapon kit.

```sh
kiln weapon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive-color #rrggbb` | `#44ccff` | emissive crystal material base sRGB #rrggbb color |
| `-grip-color #rrggbb` | `#4a2e1b` | grip and leather material base sRGB #rrggbb color |
| `-guard-color #rrggbb` | `#c49a45` | guard and trim material base sRGB #rrggbb color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #rrggbb` | `#b8c0c8` | metal material base sRGB #rrggbb color |
| `-o .glb` |  | output .glb file (required for single-weapon export) |
| `-out-dir directory` |  | output directory for -type kit batch export |
| `-scale factor` | `1` | uniform scale factor applied to the weapon |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `sword` | weapon type: sword, axe, spear, shield, staff, bow, hammer, dagger, or kit (all 8 weapons) |
| `-wood-color #rrggbb` | `#7a4f2a` | wood shaft and limb material base sRGB #rrggbb color |

## kiln vehicle

Generate procedural hard-surface game vehicles or a full 5-vehicle kit.

```sh
kiln vehicle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #rrggbb` | `#d96b27` | accent material base sRGB #rrggbb color |
| `-emissive-color #rrggbb` | `#33ddff` | emissive material base sRGB #rrggbb color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required for single-vehicle export) |
| `-out-dir directory` |  | output directory for -type kit batch export |
| `-primary-color #rrggbb` | `#4a6480` | hull material base sRGB #rrggbb color |
| `-scale factor` | `1` | uniform scale factor applied to the vehicle |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `spaceship` | vehicle type: spaceship, rover, boat, cart, drone, or kit (all 5 vehicles) |

## kiln decal

Project a surface-conforming mesh decal onto a curved 3D mesh.

```sh
kiln decal [flags] <target>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #rrggbb` |  | sRGB decal base color #rrggbb or \`#rrggbbaa\` |
| `-decal-only` |  | export only the conformed decal mesh without the target mesh |
| `-depth metres` |  | maximum distance in metres from the hit plane before clipping overhang (0 = auto max(w,h)) |
| `-depth-layer layer` |  | write the decal material's glTF extras.depthLayer, the coplanar draw layer (-16 to 16) NSGo Game draws it on over the target's 0, beside -offset (0 writes none) |
| `-dir dx,dy,dz` |  | projection direction dx,dy,dz (default: auto-aimed from -pos toward target center) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` | `decal` | node and material name for the decal part |
| `-normal` |  | align projection direction to the negated target surface normal at the center hit point |
| `-o .glb` |  | output .glb file (required) |
| `-offset metres` | `0.002` | surface lift along the interpolated target normal in metres to prevent Z-fighting |
| `-pos x,y,z` |  | projector origin x,y,z in world metres (default: in front of target +Z) |
| `-rot degrees` |  | roll angle in degrees counter-clockwise around the projection axis |
| `-size w,h` | `0.5,0.5` | decal dimensions w,h in metres (or single \`s\` for square) |
| `-subdiv N` | `16` | grid subdivision N producing an NxN quad grid (1-256) |
| `-texture file` |  | PNG or JPEG decal sticker texture file (uses alpha blend) |

## kiln decalgen

Generate procedural PBR game decals and packed decal sheets (albedo, normal, ORM).

```sh
kiln decalgen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #rrggbb` |  | optional sRGB hex tint #rrggbb or \`#rgb\` (defaults to each decal's palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-strength multiplier` | `3` | tangent-space normal slope multiplier (> 0) |
| `-out-dir directory` |  | output directory for albedo.png, normal.png, orm.png (and atlas.json for sheets) (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `256` | per-decal square resolution in pixels (32-2048) |
| `-type type` | `sheet` | decal type: sheet (4x2 atlas of all 8), a single type (crack, bullet-hole, scorch, vent, grate, rivets, warning, rune), or a comma-separated list |

## kiln vfx

Generate real-time game VFX primitive meshes (slash, shockwave, beam, vortex, aura).

```sh
kiln vfx [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arc-deg degrees` | `160` | slash sweep angle in degrees in (0, 360\] |
| `-color #rrggbb` | `#44ddff` | sRGB material base and emissive color #rrggbb or \`#rrggbbaa\` |
| `-crossed` |  | build beam as a classic 2-card crossed X-beam instead of a tube |
| `-emissive multiplier` | `2` | emissive intensity multiplier (>= 0) |
| `-height metres` |  | dome lift for shockwave (default 0) or funnel height for vortex (default 2.5) in metres |
| `-hemi` |  | build aura as a ground hemisphere dome (y >= 0) instead of a full sphere shell |
| `-jagged amplitude` |  | lightning displacement amplitude in metres along the beam spine |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | beam length in metres along +Z (default 3.0) |
| `-name name` |  | node and material name (defaults to vfx\_\<type>) |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` |  | primary radius in metres (slash/shockwave/aura default 1.0, beam default 0.15) |
| `-radius-bottom metres` |  | vortex bottom radius in metres (default 0.25) |
| `-radius-top metres` |  | vortex top radius in metres (default 1.0) |
| `-rings N` |  | secondary rings N (vortex default 24, aura 16, tubular beam radial sides 12) |
| `-seed seed` | `1` | deterministic PRNG seed for jagged beam lightning displacement |
| `-segments N` |  | primary subdivisions N (slash/vortex/aura default 32, shockwave 48, beam 24) |
| `-taper factor` | `1` | slash tip taper factor in \[0, 1\] (1 tapers both ends to sharp points) |
| `-twist-deg degrees` | `360` | vortex spiral twist angle in degrees from bottom to top |
| `-type type` |  | VFX primitive type: slash, shockwave, beam, vortex or aura (required) |
| `-width metres` |  | blade or ring radial width in metres (slash default 0.35, shockwave default 0.3) |

## kiln vectorfield

Bake a 3D vector field for GPU particles from curl noise, vortices, attractors and wind deflected around a mesh, as Unreal .fga, Unity VFX Graph .vf, an NSGo Game particles3d emitter, raw or slice-atlas volumes.

```sh
kiln vectorfield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attractor cx,cy,cz,speed,radius` |  | attractor cx,cy,cz,speed,radius: pulls toward the centre at speed m/s at radius metres, less nearer and farther; repeatable |
| `-bounds minX,minY,minZ,maxX,maxY,maxZ` |  | box minX,minY,minZ,maxX,maxY,maxZ in metres (default the mesh's bounds grown by a quarter of its longest side and the falloff, else -1,-1,-1,1,1,1) |
| `-curl speed` |  | curl noise speed in m/s, divergence-free; 0 leaves it out |
| `-curl-scale metres` | `0.5` | size in metres of the coarsest curl noise cell |
| `-falloff metres` |  | distance in metres over which the mesh's deflection fades (default a fifth of the mesh's longest side) |
| `-format outputs` | `fga,vf,slices-png` | comma-separated outputs: fga, vf, slices-png, raw-half, raw-float, nsgo |
| `-from-smokesim directory` |  | bake the velocity of a kiln smokesim -volume directory (its first frame) or of one of its velocity files, at its own grid and bounds, instead of sampling sources |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mesh file` |  | obstacle file (.glb, .gltf, .obj, .stl or scene): the field flows around it, tangent at its surface and unchanged beyond -falloff, zero inside |
| `-normalize` |  | scale the field so its largest speed is -strength |
| `-o directory` |  | output directory (default out/vectorfield, or out/\<mesh>-vectorfield) |
| `-octaves octaves` | `3` | curl noise octaves (1-8), each half the size and speed of the last |
| `-preview axis` | `y` | middle slice drawn to preview.png with speed and arrows, across axis x, y or z, or none |
| `-repulsor cx,cy,cz,speed,radius` |  | repulsor cx,cy,cz,speed,radius: an attractor pushing away; repeatable |
| `-resolution N` | `32` | cells N along the longest side of the box (the others in proportion), or X,Y,Z; at most 256 a side |
| `-seed seed` | `1` | curl noise seed |
| `-strength factor` | `1` | factor multiplying the whole field, or with -normalize its largest speed |
| `-tightness rate` | `4` | rate in 1/s at which the nsgo output's particles take up the field's velocity: its attractor strength and drag |
| `-vortex cx,cy,cz,ax,ay,az,speed,radius` |  | vortex cx,cy,cz,ax,ay,az,speed,radius: counterclockwise about the axis seen from its tip, speed m/s at radius metres from it; repeatable |
| `-wind x,y,z` | `0,0,0` | uniform base velocity x,y,z in m/s |

## kiln pcache

Bake a VFX point cache from a model's surface, volume or vertices, with normals, vertex colours, UVs and base colour, as a Unity VFX Graph .pcache or as EXR/PNG point textures with a JSON sidecar.

```sh
kiln pcache [flags] <model|scene>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attrs attributes` | `position,normal` | comma-separated attributes to write: position (required), normal, color (interpolated linear vertex colour), uv, albedo (linear base colour factor times the base colour texture at the uv) |
| `-encoding encoding` | `binary` | encoding of a .pcache: binary (little-endian float32) or ascii |
| `-format format` |  | format: pcache, exr (float32 point textures) or png (16-bit point textures over each attribute's range) (default from -o's extension, else pcache) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode string` | `surface` | where points go: surface (area-weighted on the triangles), volume (inside the closed mesh, taking the nearest surface point's other attributes) or vertex (on each vertex) |
| `-o file` |  | output file: a .pcache, or for -format exr\|png the position texture, with \<stem>.\<attribute>.\<ext> textures and the \<stem>.json sidecar beside it |
| `-points points` | `4096` | exact number of points, at most 4194304 (1048576 with -uniform); in vertex mode 0 keeps every vertex and fewer keeps a seeded subset (default 4096, and every vertex in vertex mode) |
| `-preview file` |  | also write a PNG file of the mesh beside its points from the same view |
| `-seed seed` | `1` | seed of every random draw; the same seed writes the same bytes |
| `-uniform` |  | relax surface and volume points into blue noise (Poisson-disk-like spacing) by weighted sample elimination from five times as many candidates |

## kiln flipbook

Generate procedural animated game VFX flipbook sprite sheets and companion normal maps.

```sh
kiln flipbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-size pixels` | `128` | square cell resolution in pixels (16-1024) |
| `-color #rrggbb` |  | optional sRGB hex tint #rrggbb or \`#rgb\` (defaults to effect palette, e.g. #ff6622 for fire) |
| `-effect effect` | `fire` | procedural VFX effect: fire, smoke, explosion, ripple, magic-ring, sparks, caustics |
| `-fps N` | `24` | playback frame rate N recorded in metadata (1-240) |
| `-grid CxR` | `4x4` | flipbook frame grid CxR (e.g. 4x4, 8x4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | seamlessly loop animation across frames (defaults to true for fire/smoke/ripple/magic-ring/caustics, false for explosion/sparks) |
| `-normal-out .png` |  | optional output companion tangent-space normal-map flipbook .png |
| `-normal-strength multiplier` | `2.5` | tangent slope multiplier for -normal-out (> 0) |
| `-o .png` |  | output RGBA sprite sheet .png file (required) |
| `-seed seed` |  | deterministic integer seed for procedural turbulence and particles |

## kiln strokes

Render Grease Pencil-style 2D stroke animation (\*.strokes.yaml) into a flipbook sheet, frames, SVG, Lottie, an NSGo Game scene and an onion-skin sheet.

```sh
kiln strokes [flags] [<file.strokes.yaml>]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas-format format` | `texturepacker` | atlas JSON format: texturepacker (JSON Hash with an Aseprite frame tag, which NSGo Game's sprite.LoadAtlas reads) or kiln |
| `-cols int` |  | sheet columns; frames fill rows from the top left (default ceil(sqrt(frames))) |
| `-emit .strokes.yaml` |  | write the -preset as an editable .strokes.yaml file |
| `-frames-dir directory` |  | also write every frame as frame\_NNNN.png in directory |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lottie .json` |  | also write the animation as a Lottie (bodymovin) .json of vector shape layers: strokes, fills, tweens and Build as trim paths, at the file's size and fps |
| `-nsgo .scene.yaml` |  | also write the last frame as an NSGo Game 2D scene .scene.yaml of vectors in file pixels: a layer per layer, and per stroke a polygon2d of its fill and a line2d of its line, its pressure as the width curve and its strength and vertex colours as a gradient |
| `-o .png` |  | output flipbook sheet .png; the atlas JSON and NSGo Game import sidecar are written beside it |
| `-onion .png` |  | also write an onion-skin contact sheet .png, each frame over ghosts of its neighbours |
| `-onion-count int` | `2` | frames ghosted before and after each frame on the -onion sheet (1-8) |
| `-preset preset` |  | start from a built-in preset instead of a file: slash, impact, speedlines |
| `-scale float` | `1` | output pixels per file pixel (0.0625-16) |
| `-seed seed` |  | -preset variation seed |
| `-spec` |  | print the \*.strokes.yaml language reference and exit |
| `-svg-dir directory` |  | also write every frame as frame\_NNNN.svg in directory |

## kiln cardfit

Fit tight convex polygons (4, 6 or 8 vertices) around the opaque pixels of sprite and flipbook frames, or re-cut the quad cards of a foliage, hair-card or billboard GLB, to cut alpha overdraw.

```sh
kiln cardfit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dilate pixels` | `1px` | grow the opaque area by this many pixels (0-64) before fitting, so filtering and mipmaps keep their edge texels |
| `-engine sidecar` |  | sheet only: also write an engine sidecar beside -o: unreal (Python setting up a SubUV Animation asset; needs -grid), unity (JSON and KilnCardfit.cs for Sprite.OverrideGeometry), godot (a .tscn of Polygon2D), texturepacker (polygon JSON Hash) or nsgo (an NSGo Game .scene.yaml of polygon2d cards in a grid, with the sheet copied beside it) |
| `-frames file` |  | sprite atlas JSON file listing the frames: TexturePacker JSON Hash or Array, as kiln sprite writes, or Kiln's atlas format |
| `-grid CxR` |  | sheet grid CxR of equal frames, named \<image>\_\<index> row by row as Unity's grid slicing names them (default the whole image as one frame) |
| `-in PNG` |  | input sprite sheet or flipbook PNG, or a model \`.glb\`/\`.gltf\` of quad cards (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output cutout file: JSON for a sheet (default out/\<image>-cutout.json), GLB for a model (default out/\<model>-cardfit.glb) |
| `-per-frame` |  | fit one polygon per frame (the default) |
| `-threshold fraction` | `0.02` | alpha fraction (0-1) a pixel must exceed to count as opaque |
| `-union` |  | fit one polygon around the opaque pixels of every frame, for engines that use one shape for a whole sheet |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o file name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity cutout and KilnCardfit.cs into this .unitypackage file |
| `-verts vertices` | `8` | most polygon vertices: 4, 6 or 8 (Unreal's SubUV cutouts take 4 or 8) |

## kiln noise

Generate seamless tileable procedural game shader noise textures and 4-channel RGBA masks.

```sh
kiln noise [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bit-depth N` | `8` | PNG bit depth N: 8 or 16 |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 (> 0) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .png` |  | output .png file (required) |
| `-octaves N` | `4` | octave count N for multi-octave patterns (1-8) |
| `-pack-rgba fbm,voronoi,ridged,curl` |  | pack 4 seamless noise patterns into R,G,B,A of one RGBA PNG, e.g. fbm,voronoi,ridged,curl |
| `-scale N` | `8` | integer tiling frequency N for exact seamless wrap (1-256) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture resolution in pixels (8-4096) |
| `-type pattern` | `fbm` | seamless tileable noise pattern: perlin, fbm, ridged, voronoi, voronoi-edge, worley-fbm, curl, blue-noise, checker, radial-gradient, vignette, caustics, marble, wood-rings |

## kiln draw

Write a dimensioned SVG engineering drawing of a part or assembly: third-angle front, top and right views with hidden lines dashed, overall dimensions, bore and boss callouts with their positions, and a title block.

```sh
kiln draw [flags] <file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | scene.yaml | model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-hide ids` |  | comma-separated object ids to leave out |
| `-iso` |  | add an isometric view, visible edges only |
| `-isolate ids` |  | comma-separated object ids to draw alone |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | name in the title block (default: the file's name) |
| `-o file` |  | output SVG file (default out/\<name>.svg) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-units units` |  | drawing units: mm, cm, in or m (default: a CAD file's declared units, else m) |

## kiln export

Export a 3D scene (and one or more timeline cutscenes as named glTF clips, or a posed frame) to .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz, or one clip to an Alembic .abc geometry cache, or its convex meshes as the brushes of a Valve 220 .map TrenchBroom opens, or a scene or model as a Minecraft Bedrock .geo.json entity of cubes with its texture, animations and Blockbench .bbmodel, or as a Unity, Unreal, Godot or NSGo Game level of its prototypes.

```sh
kiln export [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim spec` |  | timeline cutscene spec (\[name=\]file.cutscene.yaml); repeatable or comma-separated to embed multiple named animation clips into one .glb or .fbx (one animation stack each; a .usda or .usdz writes the one -clip names), or single clip posed via -t/-frame |
| `-bbmodel` |  | with a .geo.json output, also write \<stem>.bbmodel, a Blockbench project in its Bedrock entity format with the texture and animations embedded |
| `-box-uv` |  | with a .geo.json output, lay cubes out in Bedrock's box UV, the skin layout, instead of per-face UVs, which leave out faces other cubes cover |
| `-cameras` |  | write each camera track of the -anim cutscenes into a .fbx, .usda or .usdz as a camera with its animated transform and lens (focal length, film gate, clipping, focus distance, and f-stop in USD), for Unreal Sequencer or Unity Timeline; focus and f-stop come from the cutscene's lens sidecar (\<stem>.lens.yaml, written by camtrack) or the point the camera looks at |
| `-cell-budget size` |  | -partition: warn of a cell whose models need more than this estimated GPU size, such as 48MiB |
| `-clip name` |  | name of the clip, from -anim or the models, that a .usda or .usdz writes as time samples, or of the model clip an .abc samples (default the first) |
| `-cube-size units` | `1` | with a .geo.json output, the edge in Bedrock units (1/16 block) of the cubes a surface that is not an axis-aligned box is approximated with, voxelized in its bone and merged greedily into larger boxes (0.0625-64) |
| `-data-layers rules` |  | -level nsgo: comma-separated rules layer=matcher:value\[:state\] putting level objects, with their children, into NSGo Game data layers that a game unloads, loads or activates at run time: the matcher group:\<group>, id:\<object ID glob> or layer:\<scene layer>, the state unloaded, loaded, active (the default) or editor (editor-only), as in night=group:night,destroyed=id:ruin\_\*:unloaded |
| `-decompose` |  | with a .map output, split a mesh that is not one closed convex solid into convex brushes by voxel-guided convex decomposition (kiln collision -mode decompose), which approximates its shape; without it such a mesh is an error |
| `-deform-only` |  | strip the bones no vertex is weighted to (control, IK target, pole and helper bones) from a .glb, .fbx, .usda or .usdz, reparenting what they held and baking every clip so the rest keep their world motion |
| `-events-curves files` |  | -events-sidecar: comma-separated rootmotion -curve files whose velocity, speed and yaw-rate curves go with their clips as float curves |
| `-events-sidecar unity` |  | also write the clips' events beside a .glb or .fbx for an engine's importer, as clip events -export does: unity (\<stem>.events.unity.yaml), unreal (\<stem>.events.unreal.json and .py) or godot (\<stem>.events.tres) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-focus-target id` |  | -cameras or -sequence: object id every camera keeps in focus, over the lens sidecar's focus target and the cutscene's look-at point |
| `-fps N` | `30` | cutscene sampling rate N in frames per second (1-240; needs -anim, except for an .abc, which samples a model clip at it too) |
| `-frame frame` |  | 1-based pose frame before exporting static geometry (needs single -anim; excludes -t) |
| `-identifier identifier` |  | with a .geo.json output, the geometry's identifier, geometry.\<name> in lower case letters, digits, underscores and dots (default geometry.\<stem>); animations are named animation.\<name>.\<clip> |
| `-import-sidecar engines` |  | also write the .glb or .fbx's import settings, each clip's loop and root motion and a humanoid's avatar, as clip import-settings does, for comma-separated engines: unity (\<stem>.import.unity.yaml, a ModelImporter fragment for the model's .meta), unreal (\<stem>.import.unreal.json and the editor .py that applies it, and for a humanoid or quadruped rig \<stem>.ikrig.unreal.json and the editor .py that builds its IK Rig and IK Retargeter), godot (the model's .import, and \<stem>.import.gd when a ground root bone carries travel) or nsgo (the model's NSGo Game import sidecar); nsgo needs a .glb |
| `-instance-threshold N` | `8` | -level unreal: draw a prototype placed more than N times from one Hierarchical Instanced Static Mesh component |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-bones names` |  | comma-separated bone names -deform-only keeps although nothing is weighted to them, such as sockets |
| `-ktx2-mips` | `true` | with -texture-format ktx2, write a full mip chain into each image |
| `-level engines` |  | write the scene as an engine level in -out-dir instead of one file: each distinct prototype once as a .glb, with its import settings when it has animation clips or a skin, placed by comma-separated engines: unity (\<name>.unity.json and the editor script \<name>.unity.cs), unreal (\<name>.unreal.json and \<name>.unreal.py), godot (\<name>.tscn), nsgo (\<name>.scene.yaml) or usd (\<name>.level.usda referencing a \<prototype>.usda layer of each prototype, instanceable where it is placed more than once) |
| `-map-scale metres` | `0.03125` | metres one unit of a .map spans; the default, 1/32, stands Quake's 56-unit player 1.75 m tall and TrenchBroom's 16-unit grid at half a metre, as func\_godot imports them |
| `-max-texture pixels` |  | downscale every texture the .glb embeds so its longer side is at most pixels (16-16384), renormalising normal maps (0 keeps sizes) |
| `-meshopt` |  | compress a .glb's geometry, skin and animation buffers with EXT\_meshopt\_compression after every other pass, which the file then lists as required: float data exactly, -quantize normals and tangents with its octahedral filter and -quantize-anim rotations with its quaternion filter |
| `-meshopt-khr` |  | as -meshopt with KHR\_meshopt\_compression, its ratified successor, whose newer attribute codec compresses more and whose color filter takes -quantize colours, but which fewer readers support |
| `-model-clips mode` | `keep` | mode for the glTF animations the scene's models carry: keep writes them into a .glb or .fbx, one into a .usda or .usdz, or each into a .geo.json's \<stem>.animation.json, drop leaves them out |
| `-mtlx-shader shader` | `openpbr` | MaterialX surface shader of -usd-material materialx or both: openpbr or standard\_surface |
| `-o file` |  | output file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda, .usdz, .abc, .map or .geo.json (default out/\<scene name>.glb); an .abc is an Alembic geometry cache of one clip, the -anim cutscene or else the -clip model clip, sampled at -fps into an Xform and a PolyMesh for each mesh part, Y up in metres; a .map is a Valve 220 map of the scene's convex meshes as brushes, textured with their materials' names and UVs, and the objects whose properties carry a classname, as kiln import writes a .map's entities, as entities; a .geo.json is a Minecraft Bedrock entity geometry of a scene or a model file (.glb, .gltf, .fbx, .obj, ...): a bone per node, axis-aligned boxes as cubes and other surfaces as voxel cubes or poly meshes, X mirrored, with \<stem>.png and the model's clips as \<stem>.animation.json beside it |
| `-only ids` |  | comma-separated object ids (and descendants) to export (selection only) |
| `-out-dir directory` |  | -level: output directory (default out/\<scene name>-level) |
| `-partition spec` |  | -level nsgo: stream the level as NSGo Game World Partition cells: spec \<cellSize>\[,load=N\]\[,unload=N\]\[,far=\<size>\|0\]\[,farload=N\]\[,farunload=N\]\[,max=N\]\[,always=group:\<g>\|id:\<glob>\|layer:\<layer>\]\[,source=\<x>:\<z>\] writes the scene's partition block on the XZ plane with a coarse far grid (four cells by default, 0 for none) for kiln hlod proxies and objects larger than a cell, pins each top-level object to a grid or alwaysLoaded (always= matches, directional lights, objects placed nowhere and objects larger than every cell), reports each cell's objects and estimated GPU memory, and draws \<name>.partition.png around source= or the level's middle |
| `-poly-mesh` |  | with a .geo.json output, write surfaces that are not axis-aligned boxes as Bedrock poly meshes (format 1.16.0) instead of cubes |
| `-quantize` |  | store a .glb's vertex data as KHR\_mesh\_quantization integers: positions int16, dequantized by the transform of the static, childless nodes drawing them (skinned, morphing and animated meshes keep float positions), normals and tangents int8, texture coordinates and colours uint16, and morph target deltas within \[-1, 1\] int16 positions and int8 normals and tangents |
| `-quantize-anim` |  | store a .glb's animation rotation keys as normalized int16 quaternions and morph weight keys as normalized 16-bit integers (core glTF, no extension); translation, scale and cubic-spline rotation keys stay float |
| `-sequence godot` |  | also write the -anim cutscene beside a .glb or .fbx as an engine cinematic of its cameras (transform, lens and focus keyed at -fps), camera cuts, the objects its tracks drive and its signal markers: godot (\<stem>.sequence.tscn, a scene with an AnimationPlayer), unity (\<stem>.sequence.anim, an AnimationClip, with .unity.json and an editor script building it) or unreal (\<stem>.sequence.unreal.json and the .py that builds a Level Sequence) |
| `-specular-aa` |  | with -texture-format ktx2, raise the roughness of each metallic-roughness image's mips by the variance of its material's normal map (Toksvig), so shiny normal-mapped surfaces stop shimmering at a distance; materials whose two textures use different UVs or share an image with other uses are reported and left alone |
| `-t seconds` |  | pose time in seconds before exporting static geometry (needs single -anim; excludes -frame) |
| `-texture-format format` | `keep` | format of the .glb's textures: keep; png; jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at quality 90 and keeps normal maps and images with alpha PNG; or ktx2, which writes every PNG and JPEG map as Basis Universal UASTC behind a required KHR\_texture\_basisu, sRGB for base colour and emissive and linear for data maps, each side rounded to a multiple of 4 (UASTC is the only codec: NSGo Game's encoder cannot write ETC1S, and the extension allows no BC, ETC2 or ASTC) |
| `-unit unit` |  | length unit of an .stl, .obj, .3mf, .step or .fbx output: m, cm, mm or in (default mm for .stl and .3mf, m for .obj, .step and .fbx) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<scene name>) |
| `-unitypackage file` |  | -level unity: also pack the prototypes, their import settings and the Unity level into this .unitypackage file, each asset with a .meta, for Assets > Import Package |
| `-up axis` |  | up axis of an .stl or .obj output: y or z (default z for .stl, as slicers expect, and y for .obj) |
| `-usd-layers parts` |  | comma-separated parts of a .usda or .usdz written to sublayers of their own beside it, which its root layer lists: geometry and materials, and with -level usd also placements; each prototype's layer splits the same way |
| `-usd-material mode` | `preview` | mode of a .usda or .usdz's materials: preview binds UsdPreviewSurface, materialx a MaterialX network in the mtlx render context, both binds the two, the preview surface staying the fallback of renderers without MaterialX |
| `-usd-variants` |  | write the KHR\_materials\_variants of the scene's .glb and .gltf models into a .usda or .usdz as the materialVariant variant set, each variant binding the materials it switches, and the LOD chains of rigid meshes, \<node>\_LOD\<n> nodes or MSFT\_lod alternates, as the lod variant set |

## kiln retarget

Transfer motion, clip events and named morph targets from glTF or motion from BVH onto another rig, by humanoid role or a direct bone map.

```sh
kiln retarget [flags] -from <clips.glb|.gltf|.fbx|.usda|.usdz|.dae|.bvh> -to <rig.glb> -o <out.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bone-map map` |  | direct source-to-target bone map for any skeleton, instead of humanoid roles: comma-separated src=dst pairs with base..tip=base..tip for chains of any length, or a YAML or JSON file of the same pairs, such as a kiln retargetmap -target -map file |
| `-clip names` |  | comma-separated source clip names (default every named clip); for a .bvh, the name its motion is written as (default the file's stem) |
| `-fps second` | `30` | keyframes per second of the written clips |
| `-from file` |  | source model file (.glb, .gltf, .fbx, .usda, .usdz or .dae, such as a Mixamo download) whose animations to carry over, or a .bvh motion capture |
| `-from-map file` | `auto` | source bone map: auto, or a boneMap YAML file |
| `-hand-target target` | `source-relative` | with -ik hands, the target the hands keep hold of: source-relative moves the left hand to where the source's left hand is in its right hand's space, prop=\<joint> moves each hand not carrying the prop joint, which both models must have, to where the source's hand is in its space |
| `-ik passes` |  | contact passes to run after retargeting with rigik's two-bone solver, comma-separated: feet pins each foot through the source's contacts to where the source foot stands, scaled by the hip scale; hands keeps the source's hand relationship given by -hand-target |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-contacts` |  | with -ik feet, write each foot contact's onset as a footstep\_l or footstep\_r clip event, unless the clip has one within 50 ms |
| `-map file` | `auto` | target bone map: auto, or a boneMap YAML file mapping humanoid roles to the target's bones |
| `-no-root-scale` |  | move the root as far as the source's does instead of scaling its travel by the ratio of rest root heights |
| `-o file` |  | output file (.glb): the target with the retargeted clips added (default \<target stem>.retargeted.glb) |
| `-to file` |  | target rigged model file (.glb) |

## kiln clip

Bake facial expressions or an Apple ARKit face capture recorded with Live Link Face, generate a quadruped rig's walk, trot, canter, transverse or rotary gallop with planted paws and a footstep event per paw, or its idle, a serpent's undulation, a hexapod's tripod or a spider's tetrapod or wave gait with planted feet, a bird's flap, glide or hop, or their idles, generate a humanoid rig's walk or run with footstep events, its idle, idle\_alt, crouch, sit, talk, sleep or patrol\_look with planted feet, its attacks, jump, hit reactions (a hit, stagger, knockdown, getup and stun, from the front, back, left or right), cast, dodge, block, strafe\_l, strafe\_r, death, interact, climb, wave, cheer, guard\_salute or pickup\_ground with gameplay clip events, its vault, mantle, ledge\_hang or shimmy over an obstacle of a given height and depth with root motion, hands IK-planted on the top edge and hand and foot contact events, one clip per height from kiln navlink's links, its locomotion transitions (turns in place, starts and stops between standing and a walk or run, and plant-and-turn pivots) with footsteps, wrists, eyes, jaw and blink keyed along on a full VRM skeleton, mirror, reverse, retime or loop a clip, crossfade two clips with their events, layer clips with NLA replace/additive blending and bone masks, apply F-Curve modifiers (stepped holds, fractal noise, smoothing, rotation limits, RDP keyframe decimation, quaternion flip filter, cycles and time envelopes), build pose-to-pose keyframe clips with Blender easing curves, evaluate and bake Blender-style bone constraints (copy, limit, track, stretch to, child of, transformation, follow path, clamp to, pivot, shrinkwrap, floor and two-bone IK), extract root motion or convert clips in-place, remap timing with non-uniform speed curves and hitstop holds, build a Motion Matching pose/trajectory feature database or search lowest-cost transition frames between clips, inspect or edit clip gameplay events and auto-detect footsteps, write each clip's loop and root motion and a humanoid's avatar into Unity, Unreal, Godot or NSGo Game import settings, synthesize 2D locomotion blend-space clips from 2-4 weighted input clips, solve an aim offset's grid of yaw and pitch additive poses with its engine blend space, bake its hair and skirt springs into a clip, move forearms, hands and shins that pass into the body back out of it with two-bone IK, correct a clip toward physics (ballistic flights, held angular momentum, balance over the support polygon and planted contacts) against a mass model fitted to the skin, or play an NSGo Game animation graph with its machine events and morph weights, as a named glTF animation a cutscene's gltfClip plays, with the hair and skirt chains' swing simulated into it.

```sh
kiln clip [flags] quadruped|creature|walk|run|idle|idle_alt|attack|attack1|attack2|jump|hit|stagger|knockdown|getup|stun|cast|crouch|dodge|block|strafe_l|strafe_r|death|interact|climb|sit|wave|cheer|talk|sleep|patrol_look|guard_salute|pickup_ground|vault|mantle|ledge_hang|shimmy|turn|start|stop|pivot|mirror|reverse|retime|loop|join|layer|mix|curve|tween|constrain|rootmotion|speedcurve|database|search|events|import-settings|blend2d|aimoffset|springs|graph|face|depenetrate|physics <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add t:name[:payload]` |  | events: comma-separated t:name\[:payload\] events to insert, t in seconds or frames at -fps with an f suffix, e.g. 0.25:hit\_start,12f:hit\_end:heavy |
| `-add-ref first` | `first` | layer, mix (-mode add, subtract, combine): reference pose the overlay is measured against, first (overlay frame 0) or rest (rig rest pose); combine defaults to rest |
| `-anchor hips` | `hips` | join or loop: align hips, a planted foot (left or right), or auto-detect support. For join, velocity blends horizontal hip velocities. A travelling loop can adjust the supporting leg from its preceding swing |
| `-angle degrees` | `90` | turn, pivot: comma-separated degrees to turn, positive to the character's left, up to 180 either way, one clip each named by side and angle (turn\_l90, turn\_r180, pivot\_walk\_l90) |
| `-arm-swing degrees` |  | walk, run, and the gait of start, stop and pivot: degrees the arms swing either side of hanging (default 18 walking, 32 running) |
| `-at seconds` |  | search: query time in seconds within -from |
| `-auto-footsteps` |  | events: detect left/right foot plant onsets and insert footstep\_l and footstep\_r events |
| `-bake-yaw` |  | rootmotion: strip or extract Y-axis yaw rotation along with horizontal XZ translation |
| `-blend seconds` |  | loop or join: seconds to ease into the first pose or overlap with the next clip (default a quarter of the shorter length); depenetrate: whole frames to ease each correction in and out over (default 3); physics: whole frames each correction eases in and out over (default 6) |
| `-bounce metres` |  | walk, run, and the gait of start, stop and pivot: metres the hips rise and fall either side of their mean (default 0.02 leg lengths walking, 0.04 running); quadruped: the body's (default 0.012 leg lengths walking to 0.055 galloping); creature: the body's, a hop's crouch |
| `-cadence steps` |  | walk, run, and the gait of start, stop and pivot: steps per minute (default 110 walking and 165 running for 0.9 m legs, scaling with the square root of leg length) |
| `-chain names` |  | aimoffset: comma-separated bone names that turn, from the torso to the aim bone, then any followers such as an upper arm holding a weapon, which take the whole turn (default the humanoid's spine, chest, upper chest, neck and head) |
| `-clear` |  | events: remove all existing events before applying -add or -auto-footsteps |
| `-clip name` |  | mirror, reverse, retime, loop, join, layer, mix, curve, constrain, rootmotion, speedcurve: the rig's clip name to edit |
| `-clips names` | `all` | database: comma-separated clip names to index, or all; depenetrate, physics: clip names to correct, or all; blend2d: weighted \`clip:weight\` pairs (2-4 clips), e.g. walk\_fwd:0.5,walk\_left:0.5 |
| `-constraints file` |  | constrain: declarative YAML file listing bone constraints evaluated each frame |
| `-curve string` |  | speedcurve: time-remapping preset: ease-in, ease-out, ease-in-out, hitstop or custom |
| `-curves files` |  | events -export: comma-separated rootmotion -curve files whose velocity, speed and yaw-rate curves go with their clips as float curves |
| `-cycle-count int` |  | curve (-cycles): total number of cycles to emit (default 2, range 1..100) |
| `-cycles N` |  | walk, run: N cycles of two steps (default 1); quadruped: N gait cycles, one footfall of each paw (default 1); creature: N wavelengths, steps of every leg, wingbeats or hops (default 1); curve: F-Curve cycle mode, repeat, repeat-offset or mirrored |
| `-db file` |  | search: optional pre-built Motion Matching database JSON file from clip database |
| `-dir front` | `front` | hit, stagger, knockdown: the side the blow comes from, front, back, left or right, which the body recoils, stumbles or falls away from; getup: the -dir of the knockdown it rises from, back getting up from lying on the face and the others from lying on the back |
| `-distance metres` |  | jump, dodge: metres forward the motion travels (default 0.8 leg lengths jumping, 0.9 dodging); stagger, knockdown: metres the blow carries the body away from it (default 0.55 leg lengths staggering, 0.45 knocked down); shimmy: metres along the ledge one hand-over-hand move takes (default 0.3 leg lengths) |
| `-duration seconds` | `4` | idle, quadruped and creature -gait idle: seconds, holding two breaths and one weight shift; creature -gait glide: seconds; idle\_alt, stun, crouch, sit, talk, sleep, patrol\_look: loop seconds; attack, attack1, attack2, hit, stagger, knockdown, getup, cast, dodge, block, strafe\_l, strafe\_r, death, interact, climb, wave, cheer, guard\_salute, pickup\_ground, vault, mantle, ledge\_hang, shimmy: seconds (scaled with the square root of leg length); jump: seconds in all, the ground phases stretched around the flight; graph: seconds the graph plays |
| `-ease-in seconds` |  | layer, mix: overlay ease-in duration in seconds |
| `-ease-out seconds` |  | layer, mix: overlay ease-out duration in seconds |
| `-engine engines` |  | import-settings: comma-separated engines: unity (\<stem>.import.unity.yaml, a ModelImporter fragment for the model's .meta), unreal (\<stem>.import.unreal.json and the editor .py that applies it, and for a humanoid or quadruped rig \<stem>.ikrig.unreal.json and the editor .py that builds its IK Rig and IK Retargeter), godot (the model's .import, and \<stem>.import.gd when a ground root bone carries travel) or nsgo (the model's NSGo Game import sidecar); aimoffset: the one engine the clips and blend space are written for: nsgo (default, \<stem>.aimoffset.animgraph.yaml), unreal (\<stem>.aimoffset.py, building an Aim Offset), unity (\<stem>.aimoffset.unity.yaml, an additive layer's 2D Freeform Cartesian blend tree) or godot (\<stem>.aimoffset.tres, an AnimationNodeBlendSpace2D) |
| `-envelope t0:w0,t1:w1,...` |  | curve: piecewise-linear time envelope t0:w0,t1:w1,... scaling pose deltas from rest pose |
| `-export unity` |  | events: write the clips' events for an engine's importer to -o instead of editing them: unity (a ModelImporter clipAnimations fragment for the model's .meta), unreal (a sidecar JSON and the editor Python script that applies it) or godot (an AnimationLibrary .tres); every clip, or the -clip one |
| `-expressions file` |  | bake morph.\<name> tracks from an animation YAML file over the output, or alone with clip face |
| `-feet joints` |  | events: comma-separated foot joints -auto-footsteps tracks, any nodes, marking each where it is lowest and nearly still horizontally (default: the rig's left and right feet) |
| `-fix-flips` |  | curve, rootmotion: unwrap 180/360-degree quaternion hemisphere flips across consecutive frames |
| `-flat-feet` |  | walk, run, and the gait of start, stop and pivot: keep each foot flat for its whole contact instead of rolling it heel to toe |
| `-foot-roll degrees` |  | walk, run, and the gait of start, stop and pivot: degrees the heel rises as the foot peels off its toe, after striking with its heel and rolling flat (default 30 walking, 40 running; the heel strike is half of it walking and a quarter running) |
| `-fps N` | `30` | keyframes N per second; a cycle or idle is rounded to whole frames of it so it loops on a frame |
| `-from name` |  | search: source clip name to transition out of; turn, start: the standing pose, idle (default) or idle\_alt; stop: the gait it stops from, walk (default) or run |
| `-from-navlink file` |  | vault, mantle: a links file kiln navlink -o wrote; one clip for each -height-bucket its vault links (vault) or climb-up links (mantle) fall in, named by kind and height in centimetres (vault\_100cm), instead of -obstacle-height |
| `-gait gait` | `walk` | pivot: the gait it changes direction in, walk or run; quadruped: walk, trot, canter, gallop (transverse, as a horse's), rotary\_gallop (as a dog's), idle, or auto, the gait for -travel-speed; creature: a serpent's undulate, a hexapod's tripod, a spider's tetrapod, either's wave, a bird's flap, glide or hop, or idle (default the first the body has) |
| `-graph file` |  | graph: the NSGo Game animation graph file (\*.animgraph.yaml) to play on the rig, whose clips, masks and parameters are checked against it |
| `-gravity acceleration` | `9.81` | physics: the downward acceleration in m/s^2 a flight's centre of mass falls with |
| `-ground id` |  | walk, run: visible support mesh id in -ground-scene, incompatible with -in-place; physics: the ground's height in metres, which no foot or hand passes below (default where the feet stand at rest) |
| `-ground-scene file` |  | walk, run: rest terrain scene file in rig coordinates, with -ground |
| `-height metres` |  | jump: metres the hips rise above where they leave the ground (default 0.35 leg lengths), setting the time in the air |
| `-height-bucket metres` | `0.1` | vault, mantle -from-navlink: metres the links' heights are rounded to a multiple of, one clip per multiple |
| `-hitstop-at 0..1` | `0.5` | speedcurve (-curve hitstop): normalized source time in 0..1 where the hitstop hold occurs |
| `-hitstop-hold seconds` | `0.15` | speedcurve (-curve hitstop): hitstop freeze duration in seconds |
| `-ikrig-target asset` |  | import-settings -engine unreal: the target IK Rig asset the IK Retargeter maps a humanoid or quadruped onto (default /Game/Characters/Mannequins/Rigs/IK\_Mannequin, the UE5 mannequin's, for a humanoid; a quadruped gets no retargeter without one) |
| `-in-place` |  | walk, run, strafe\_l, strafe\_r, quadruped, creature: keep the hips over the origin, the planted feet sliding back, for sprites and engines that move the character themselves; jump, dodge, stagger, knockdown: stay at the origin |
| `-influence time:value,...` |  | layer, mix: animated layer influence, time:value,... keys (or ;-separated) in output seconds and 0..1, linear between keys and held outside them, in place of -weight, -ease-in and -ease-out |
| `-intensity factor` | `1` | attack, attack1, attack2, jump, hit, stagger, stun, cast, crouch, dodge, block, strafe\_l, strafe\_r, death, interact, climb, sit, wave, cheer, talk, sleep, patrol\_look, guard\_salute, pickup\_ground: factor scaling how far the body moves from standing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-land both` | `both` | jump: both feet land together, or one, the -side foot first and the other a few frames later |
| `-limit-rot minX,maxX,minY,maxY,minZ,maxZ` |  | curve: clamp masked bones' Euler XYZ angles to minX,maxX,minY,maxY,minZ,maxZ degrees |
| `-list` |  | events: inspect existing clip events without writing an output .glb |
| `-livelink file` |  | face: an Apple ARKit face capture file (.csv) as Unreal's Live Link Face app records it, keying each blend shape column onto the morph target of that name and the head and eye yaw, pitch and roll (radians) onto the Head, LeftEye and RightEye joints |
| `-livelink-fps rate` | `60` | face: the rate the -livelink recording was made at, which its timecodes' frame field counts |
| `-map file` | `auto` | bone map: auto, or a boneMap YAML file mapping humanoid roles to the rig's bones (quadruped: NSGo Game's quadruped roles and Tail chain, with profile: quadruped; creature: the bird, serpent, hexapod or spider profile kiln rig -map-out writes) |
| `-margin metres` | `0.01` | depenetrate: clearance in metres each forearm, hand and shin keeps from the capsules fitted around the body's rest skin |
| `-mask names` |  | layer, mix, curve: bone mask preset (upper\_body, lower\_body, arms, head, spine, all) or comma-separated bone names |
| `-mask-children` | `true` | layer, mix, curve: expand explicit bones in -mask to their hierarchy descendants |
| `-mass kg` |  | physics: the character's total mass in kg, shared among the segments as kiln collision -ragdoll shares it (default 70, or the -ragdoll file's) |
| `-match seconds` |  | join: search up to seconds into the next clip for the closest pose and motion, trimming earlier keys and events |
| `-mode replace` | `replace` | layer, mix: Blender NLA blend mode, replace, add, combine (location adds, scale multiplies, rotation post-multiplies: additive layers), subtract or multiply; rootmotion: \`in-place\` or extract |
| `-name name` |  | name of the written clip, replacing one of that name (default the operation's name for a generated clip, the -state or graph for graph, else the edited clip's) |
| `-next name` |  | join: second clip name on the same rig |
| `-noise amplitude` |  | curve: deterministic fractal noise amplitude (degrees for rotation, scaled metres for root/translating bones) |
| `-noise-freq Hz` | `2` | curve: fractal noise frequency in Hz |
| `-noise-seed seed` |  | curve: deterministic noise seed |
| `-o file` |  | output file (.glb): the rig with the clip added, which may be the input (default \<input stem>.clips.glb) |
| `-obstacle-depth metres` |  | vault, mantle, ledge\_hang, shimmy: metres the obstacle's top reaches along +Z from its near edge (default 0.4 leg lengths vaulting, 1 mantling, 0.5 hanging) |
| `-obstacle-height metres` |  | vault, mantle, ledge\_hang, shimmy: metres from the ground to the obstacle's top edge (default 1 leg length vaulting, 1.2 mantling, 2.3 hanging, or the least the hanging feet clear the ground at) |
| `-offset seconds` |  | layer, mix: overlay start time in seconds |
| `-only corrections` |  | physics: comma-separated corrections to make, of ballistic, momentum, balance, smooth and contacts (default all) |
| `-overlay name` |  | layer, mix: overlay clip name layered onto -clip |
| `-pitch min:max:step` | `-60:60:30` | aimoffset: the grid's pitch angles, min:max:step degrees or one angle, positive looking up |
| `-platform-anim file` |  | walk, run: timeline cutscene file carrying the rig with the rigid motion of -ground |
| `-points u:s` |  | speedcurve (-curve custom): comma-separated u:s control points from 0 to 1, e.g. 0:0,0.3:0.6,0.5:0.65,1:1 |
| `-ragdoll file` |  | physics: a \*.ragdoll.yaml file from kiln collision -ragdoll whose bodies and masses are the segments (default fitted to the rest skin) |
| `-ref name` | `idle` | aimoffset: reference pose the grid turns and its clips add to, a clip name with an optional @seconds, or rest |
| `-remove names` |  | events: comma-separated event names to remove |
| `-repeat repeats` | `1` | layer, mix: number of consecutive overlay repeats |
| `-root-bone name` | `Root` | rootmotion (-mode extract): target skeleton root bone name (created above hips if absent) |
| `-rule rule` |  | constrain: inline bone constraint rule (repeatable), e.g. floor:LeftFoot:0.02 or copy\_rotation:Weapon:RightHand:1.0 |
| `-set name=value` |  | graph: give a parameter a value, name=value, repeatable: a number, from:to for a float ramped over -duration (a sweep across a blend space), true or false for a bool, or the seconds at which a trigger fires |
| `-shape-map column=target,...` |  | face: morph targets the -livelink columns drive where the mesh does not use ARKit's names, column=target,... or a YAML or JSON file mapping columns to targets |
| `-shift seconds` |  | events: shift existing event timestamps by seconds, clamped to \[0, duration\] |
| `-side left` |  | attack, attack1, attack2, dodge, block, interact, wave, guard\_salute, pickup\_ground: left or right (default right, left for attack2's overhead chop); shimmy: the way it moves along the ledge (default right); quadruped: the leading side of a canter or gallop, whose fore paw lands last (default right); jump -land one: the foot that lands first (default right) |
| `-simplify tolerance` |  | curve: Ramer-Douglas-Peucker keyframe decimation tolerance (degrees for rotation, units for translation/scale/morph) |
| `-smooth iterations` |  | curve, face: Gaussian smoothing iterations over sampled channels (face: over every resampled -livelink column) |
| `-smooth-window frames` | `5` | curve, face: Gaussian smoothing kernel width in frames |
| `-spec file` |  | tween: declarative keyframe YAML file listing timed poses, inline bone transforms, morph weights, Blender easing curves and clip events |
| `-speed factor` | `1` | retime: playback rate factor; 2 plays twice as fast in half the time |
| `-spring-loop auto` | `auto` | -springs bake: auto, yes or no: whether the clip is a cycle, whose springs are played over until they swing the same way each time so it still loops; auto takes walk, run, idle, idle\_alt, stun, crouch, strafe\_l, strafe\_r, climb, sit, talk, sleep, patrol\_look and loop as cycles, the one-shot actions not, and other clips by whether their last pose is their first |
| `-springs bake` | `bake` | the springs of the rig's VRMC\_springBone setup, which kiln rig -chains writes for its hair and skirt chains: bake simulates their swing over the clip and keys it in, colliding with the legs, hips, head, neck and chest; live keys only the skirt helpers' following of the thighs and leaves the chains to an engine's springs; off leaves them as the clip keys them |
| `-stairs` |  | walk, run: fit footfalls to level treads and clear risers on -ground |
| `-state name` |  | graph: start every machine layer that has the state name in it, instead of at its entry |
| `-step N` |  | curve: quantize sampling to N-frame holds with STEP interpolation |
| `-step-height metres` |  | walk, run, and the gait of start, stop and pivot: metres a swinging foot lifts (default 0.08 leg lengths walking, 0.22 running); quadruped: metres a paw lifts (default 0.1 leg lengths walking to 0.2 galloping); creature: metres a hexapod's or spider's foot lifts (default 0.25 leg reaches) or a bird's hop rises (default 0.3 leg lengths) |
| `-steps steps` | `auto` | turn, pivot: steps the turn takes, at least 2, or auto, two for each quarter turn or part of one |
| `-strength value` |  | physics: how strongly the corrections apply, one value in 0..1 for all or name=value pairs such as balance=0.5,smooth=0 (default 1) |
| `-stride metres` |  | walk, run, and the gait of start, stop and pivot: metres one foot travels per cycle (default 1.3 leg lengths walking, 1.9 running); quadruped: metres the body travels per cycle (default 2.3 leg lengths times the gait's Froude number to the power 0.3); creature: metres per cycle, a serpent's wavelength (default 0.6 body lengths) |
| `-sway metres` |  | idle, and the idle turn, start, stop and pivot stand in: metres the hips shift side to side (default 0.025 leg lengths) |
| `-sync-group name` |  | events -export -sync-markers: the sync group name the clips blend in phase in, such as locomotion |
| `-sync-markers` |  | events -export: detect each clip's foot plants as -auto-footsteps does and write them as foot\_plant\_l and foot\_plant\_r sync markers with their phase in the gait cycle, the left plant at 0: Unreal AnimSequence sync markers, Unity AnimationEvents carrying the phase as the float parameter, Godot Animation metadata |
| `-to name` | `all` | search: target clip name, comma-separated names, or all; start: the gait it sets off into, walk (default) or run; stop: the standing pose, idle (default) or idle\_alt |
| `-top frames` | `5` | search: number of lowest-cost transition frames to return |
| `-travel-speed m/s` |  | walk, run, and the gait of start, stop and pivot: target ground speed in m/s before in-place removal, instead of -stride; optionally set -cadence; quadruped: the speed, which -gait auto picks the gait for; creature: the speed (default from the body length, leg reach or wingspan) |
| `-trim start,end` |  | retime: start,end seconds of the clip to keep (default all of it); face: seconds of the -livelink recording to keep, from its first frame |
| `-weight 0..1` | `1` | layer, mix: layer influence in 0..1 |
| `-weights shares` |  | aimoffset: comma-separated shares of the turn for the aim bones, normalised, one per aim bone, the -chain bones after them following (default equal shares for the leading bones each of which descends from the one before) |
| `-yaw min:max:step` | `-90:90:45` | aimoffset: the grid's yaw angles, min:max:step degrees or one angle, positive turning to the character's left |

## kiln cloth-separate

Move one cloth grid clear of other sheets at rest and write a new scene.

```sh
kiln cloth-separate [flags] <file.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-along string` | `auto` | world direction: auto, x, -x, y, -y, z or -z |
| `-gap metres` |  | minimum projected clearance in metres; zero uses the sum of each pair's particle radii |
| `-json` |  | write a JSON report to stdout |
| `-o file.scene.yaml` |  | new file.scene.yaml next to the input |
| `-object id` |  | cloth object id to move with its pins |

## kiln clothsim

Simulate draped cloth and wind-blown flags or banners with PBD.

```sh
kiln clothsim [flags] [input]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-animate` |  | bake frames as morph-target keyframe animation with a glTF weights channel |
| `-collide file` |  | optional collision obstacle mesh file (.glb, .gltf, .obj or .stl) |
| `-color #rrggbb` |  | double-sided PBR base color #rrggbb (empty uses preset default or input material) |
| `-damping damping` | `0.04` | per-frame velocity damping in \[0.01, 0.5\] |
| `-floor-y Y` |  | optional horizontal floor plane Y coordinate in metres |
| `-fluid-density density` |  | density in kg/l of fluid inside (positive, weighing the bottom down) or outside (negative, buoyancy) for a hydrostatic pressure gradient |
| `-fps fps` | `24` | simulation and animation fps (1-120) |
| `-frames frames` |  | simulation frames (0 uses 60 static or 24 with -animate; max 600) |
| `-gravity gravity` | `-9.81` | vertical gravity acceleration in m/s^2 |
| `-internal-spring-max-diversion degrees` | `45` | cone half-angle in degrees \[0, 90) by which internal spring rays may stray from the inward normal |
| `-internal-spring-max-length length` |  | longest internal spring length in metres (0 is unlimited) |
| `-internal-springs` |  | tie each vertex to the opposite side of a closed mesh along its inward normal, as Blender's Internal Springs |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | smoothly blend the last 25% of frames into frame 0 for a seamless loop (needs -animate) |
| `-o .glb` |  | output .glb file (required) |
| `-pin mode` |  | pinned vertices mode: top, left, right, corners, top-corners, none (empty uses preset default) |
| `-preset preset` |  | built-in cloth sheet preset: flag, banner, drape, curtain (default flag when no input mesh is given) |
| `-pressure pressure` |  | uniform internal air pressure of a closed mesh, positive inflates; any pressure flag turns pressure on, which also holds the rest (or -target-volume) volume |
| `-pressure-factor factor` | `1` | Blender's pressure\_factor, the same factor as -pressure-scale under its Python name |
| `-pressure-scale factor` | `1` | Blender's Pressure Scale factor (>= 0) on the volume term and -pressure |
| `-pressure-vgroup channel` |  | weight the pressure per vertex of the input mesh by a channel: joint:\<name> (that joint's skin weights) or color:r\|g\|b\|a (a COLOR\_0 channel) |
| `-res NX,NY` | `24,24` | grid subdivisions NX,NY (2-256 per axis) for built-in presets |
| `-seed seed` |  | deterministic integer seed for wind Perlin turbulence |
| `-self-collision` |  | keep the cloth from passing through itself with vertex-face and edge-edge contacts, as Blender's Self Collisions |
| `-self-distance metres` | `0.015` | Blender's Self Collision Distance: metres \[0.001, 1\] the cloth keeps between its own layers |
| `-self-friction factor` | `5` | Blender's Self Collision Friction factor in \[0, 80\] |
| `-self-impulse-clamp speed` |  | Blender's Impulse Clamping: the largest separation speed in m/s one self contact may add (0 is off) |
| `-self-vgroup channel` |  | leave input-mesh vertices with a positive weight in a channel out of self collision: joint:\<name> or color:r\|g\|b\|a |
| `-shrink-min factor` |  | Blender's Shrinking Factor: springs rest at 1 - factor of their modelled length, in \[-1, 1) |
| `-size W,H` |  | cloth sheet W,H in metres for built-in presets (empty uses preset default) |
| `-stiffness stiffness` | `0.9` | PBD constraint stiffness in \[0, 1\] |
| `-substeps substeps` | `4` | PBD solver substeps per frame (1-64) |
| `-target-volume volume` |  | volume in cubic metres the pressure holds (0 is the rest volume) |
| `-tear-max n` |  | at most n springs break per frame, for stable tears (0 is unlimited; needs -tear-threshold) |
| `-tear-threshold ratio` |  | stretch ratio (> 1) past which a spring breaks; the mesh splits along edges whose spring broke (0 is off) |
| `-thickness thickness` | `0.01` | collision surface offset thickness in metres (>= 0) |
| `-turbulence turbulence` | `0.3` | Perlin wind turbulence intensity (>= 0, relative to wind speed) |
| `-wind vx,vy,vz` | `0,0,0` | wind velocity vector vx,vy,vz in m/s |

## kiln rig

Fit a humanoid skeleton named for NSGo Game's humanoid roles, or a quadruped, bird, serpent, hexapod or spider one, to an unskinned mesh and weight it by geodesic voxel binding, or transfer, smooth, mirror, clean, limit and normalize skin weights, so kiln retarget and gltfClip animate it.

```sh
kiln rig [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body` |  | replace a humanoid's body with the parts design's template body once rigged: a quad ring loft with the full VRM humanoid skeleton below the face (UpperChest, fifteen finger bones a hand and the toes), its skin a flat colour; the model's skin it replaces goes, its clothing stays as shells weighted to the body near it, and the body's faces under the clothing go. The model needs the toon parts kiln mesh -toon names |
| `-body-back file` |  | with -body, fit the body's visible skin to the concept's back view, image file, too; -body-front and -body-back go together |
| `-body-front file` |  | with -body, fit the body's visible skin to the concept's front view, image file, as the model stands in it |
| `-body-hands hands` | `model` | with -body-keep-surface, hands model keeps the model's own hands, and template replaces its bare hands from the wrist on with the template body's, their fingers apart on their own bones, welded to the model's wrist and painted from its texture where its hand lay |
| `-body-keep-surface` |  | with -body, keep the model's own textured skin and clothing: the fitted body lends them its skeleton (UpperChest, fingers, toes) and weights, the skin taking them where it lies on the body, and adds no surface of its own; not with -outfit or -cloth-from |
| `-body-overlay prefix` |  | with -body-front, also write the visible skin's comparison with the concept's to prefix-front.png and -back.png: grey where both show skin, red where only the model does, blue where only the concept does |
| `-chains kinds` |  | add secondary bone kinds to a humanoid, comma-separated, where the mesh has them hanging loose: hair (chains Hair\<k>\_0 to \_2 under Head down the hair every eighth of the way round the head but the face, k eighths of a turn from the front toward the character's left, the locks either side of the face only where kiln mesh -toon named the face and skin parts, and Hair9\_0 to \_2 up a lock standing out from the top, such as an ahoge) and skirt (chains Skirt\<n>\_0 to \_2 down a skirt or dress all round, each under a helper Skirt\<n>\_root under Hips that kiln clip turns to follow the thighs; -outfit skirt supplies missing sectors from the fitted tiers), for spring tracks to swing; the output carries them as the VRMC\_springBone springs kiln clip bakes and kiln vrm exports, kept out of the head, chest and legs by colliders |
| `-clean-weights threshold` |  | drop bone influences strictly below threshold (0-1) while preserving each vertex's strongest influence, then renormalize to 1.0 |
| `-cloth-from mode` |  | with -body, mode mesh rebuilds the model's own clothing as clean cel clothing: shards dropped, its shading smoothed and the texture redrawn in flat colours with clean trim lines; not with -outfit |
| `-compact-fingers` |  | with -body, add only one joint per finger, keeping existing joints |
| `-compact-hair` |  | with hair chains, fit up to five side and back chains without separate cheek or crown chains |
| `-compact-skirt` |  | with skirt chains, fit four diagonal sectors instead of eight |
| `-face-bones kinds` |  | add face bone kinds to a humanoid's own head, comma-separated, rigging it or on a model already rigged with Hips and Head: eyes (LeftEye and RightEye at the centres of loose, roughly spherical eyeballs in the front of the head, +Z toward the pupil, each eyeball and the parts lying on it bound wholly to its eye; skipped on a head with its eyes fused into it), jaw (Jaw at the jaw hinge behind and above the mouth's corners, taking Head's weight below the mouth line, fading at the corners and a little under the chin) and lids (LeftUpperEyelid to RightLowerEyelid at the eye centres, taking the skin hugging each eyeball above and below it; needs eyes). What the head does not show is skipped with a rig-face-bone-skipped warning; kiln vrm maps Jaw and the eyes to its humanoid and aims the eyes by bone, and kiln rigik -look-at turns them |
| `-front axis` | `+z` | axis the character faces in the loaded model: +x, -x, +y, -y, +z or -z; the output faces +Z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-landmark name=x,y,z` |  | place a landmark at name=x,y,z metres in the loaded model's frame instead of where the fit finds it: a humanoid's crotch, armpit.L/R, hips, spine, chest, neck, head, headTop, clavicle, shoulder, elbow, wrist, handTip, hip, knee, ankle or toe, a quadruped's pelvis, spine, chest, neck, head, nose, tailBase, tail1, tail2, tailTip, scapula, shoulder, elbow, wrist, frontPaw, frontToe, hip, knee, hock, hindPaw or hindToe, limbs with .L or .R (the character's left and right); repeatable |
| `-levels-bones bones` |  | the bones, comma-separated, that -levels-weights changes, keeping their new weights while the other unlocked bones take up the rest (default every unlocked bone) |
| `-levels-weights offset,gain` |  | run Blender's Levels on the skin weights, offset,gain: each influence of a -levels-bones bone becomes weight\*gain + offset, clamped to \[0, 1\], on the vertices it already influences, before the other weight tools run |
| `-limit-weights N` |  | keep at most N bone influences per vertex (1-4; 4 for glTF/game engines) and renormalize the remaining weights to 1.0 |
| `-lock-weights bones` |  | keep the skin weights of these bones, comma-separated, as Blender's vertex group locks do: -levels-weights, -smooth-weights, -clean-weights, -limit-weights and -normalize-weights leave them as they are and share only the rest among the other bones (-mirror-weights still rewrites them), and -json counts in lockConflicts the vertices where that could not hold |
| `-map-out file` |  | also write the fitted bones' roles as a boneMap YAML file, which the -map flags of kiln clip and kiln retarget take: NSGo Game's humanoid or quadruped profile, or for the other templates a custom profile named for the template whose roles are its bones |
| `-mirror-dir direction` | `+to-` | mirror direction for -mirror-weights: +to- copies from positive to negative side, -to+ from negative to positive |
| `-mirror-tolerance distance` | `1e-05` | with -mirror-weights, the distance in metres within which a mirrored position matches a source vertex, and the half-width of the centre line |
| `-mirror-weights axis` |  | symmetrize skin weights across axis (x, y or z), as Blender's Symmetrize with X-Mirror: each target vertex copies the source vertex at its mirrored rest position, else the nearest point of the source surface, with L/R bones swapped (humanoid roles, .L/.R, \_L/\_R, Left/Right); centre-line vertices average each bone with its partner, and -json lists the vertices without an exact mirror |
| `-mouth-line y=<h>` | `auto` | with -face-bones jaw, the mouth line: auto finds the lips' open seam or the fold between them on the lower face, or y=\<h> gives its height in metres in the output's frame |
| `-normalize-weights` |  | ensure every skinned vertex's weights sum strictly to 1.0, assigning zero-weight vertices to joint 0 |
| `-o file` |  | output file (.glb) (default out/\<name>-rigged.glb) |
| `-orient axes` | `world` | joint rest axes: world keeps the world axes; bone turns each joint's +Y along its bone with +Z to the front, as a sculpt's orient: bone |
| `-outfit pieces` |  | experimental, opt-in: with -body, build the outfit from the garment library's pieces, comma-separated, fitted to the body and, with -body-front, the concept, in place of the model's clothing: boots, bracelet, brooch, buttons, skirt, bow, blouse, sailor-collar, sash; generated keeps the model's clothing that lies away from every piece built. The body's faces under the opaque pieces go; the skirt hangs from the Skirt chains, the boots, cuffs, buttons, brooch, bow and bracelet each wholly from one bone. With -body-overlay, the outfit's comparison with the concept's clothing goes to prefix-outfit-front.png and -back.png |
| `-outfit-fit mode` |  | with -outfit, mode mesh fits the pieces to the model's own clothing before it goes: each takes the clothing's volume, hems, folds and sizes, and keeps its own clean mesh, UVs and flat colours |
| `-preview file` |  | also render the skin weights to PNG file: each vertex in the colour of its bones, blended by weight, the colours listed with the bones in -json, so a joint that pulls on the wrong part shows |
| `-segments N` | `8` | with -template serpent, the spine bones N from the neck to the tail's base (3-32) |
| `-size WxH` | `480x480` | -preview size WxH |
| `-smooth-factor factor` | `0.5` | blend factor (0-1) per iteration for -smooth-weights |
| `-smooth-weights iterations` |  | run iterations passes of Laplacian smoothing on vertex skin weights across mesh neighbors, keeping the top 4 influences normalized to 1.0 |
| `-template template` | `humanoid` | skeleton template to fit: humanoid, standing in a T-, A- or I-pose; quadruped, standing on four legs; bird, standing on two legs with its wings spread or folded; serpent, lying along its length; hexapod or spider, standing on six or eight legs splayed from its body; each facing the -front axis |
| `-transfer-weights source.glb` |  | transfer skeleton and vertex skin weights from a rigged source.glb (.glb, .gltf, .fbx, .usda, .usdz or .dae) onto the input mesh by nearest-surface barycentric interpolation, skipping auto-rigging |
| `-up axis` | `+y` | axis the character stands along in the loaded model, after its format's own frame (an .stl is read Z-up): +x, -x, +y, -y, +z or -z; the output stands along +Y |
| `-view preset` |  | look at the -preview from the preset front, back, right (or side), left, top, bottom (orthographic) or iso, or from az,el in degrees, instead of the studio camera at 32,22 |
| `-voxels N` | `160` | voxels N along the character's height that the fit and the weights work at (48-256) |

## kiln pose

Bake an animated/rigged pose snapshot to a static .glb, save and apply \*.pose.yaml pose library assets, rename or inspect skeleton bones, and edit rig armatures (add-bone, delete-bone, reparent, symmetrize, align-roll, rescale with clips).

```sh
kiln pose [flags] [bake]|save|apply|rename|bones|add-bone|delete-bone|reparent|symmetrize|align-roll|rescale <rig.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim string` |  | save: alias for -clip, naming the glTF clip to sample |
| `-as-clip clip` |  | apply: write the pose as a named 1-second hold glTF animation clip instead of modifying rest nodes; excludes -bake-rest |
| `-axis +y` | `+y` | align-roll: local bone primary axis aligned to head->tail (+y or \`+z\`) |
| `-bake-rest` |  | apply: bake the pose into the model's rest pose, deforming skinned meshes, recomputing inverse bind matrices and keeping clips playing as before; excludes -as-clip |
| `-blend factor` | `1` | apply: blend factor from rest pose (0) to target pose (1) |
| `-bone name` |  | reparent: bone name to re-parent |
| `-center-xz` |  | bake: center baked static mesh horizontally around X=0, Z=0 |
| `-clip name` |  | bake/save: glTF clip name to sample (bake defaults to first clip or rest pose; save defaults to rest pose) |
| `-dir +to-` | `+to-` | symmetrize: mirror direction across X=0 (+to- or \`-to+\`) |
| `-fps N` | `12` | bake/save: frame rate N used with -frame (1-240) |
| `-frame frame` |  | bake: 0-based frame at frame/fps (overrides -time when >= 0); save: 1-based \`frame\` at (frame-1)/fps (excludes -t) |
| `-ground` |  | bake: snap baked static mesh minY to y=0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map old=new` |  | rename: comma-separated old=new bone rename pairs (repeatable; overrides -preset) |
| `-mask names` |  | apply: comma-separated bone names or presets (upper\_body, lower\_body, arms, legs, head, spine, left, right, all) |
| `-mask-children` | `true` | apply: expand explicit bone names in -mask to their hierarchy descendants |
| `-mirror` |  | apply: flip the pose left-to-right across the YZ plane (X=0) and swap L/R bone pairs |
| `-name name` |  | save: pose name; add-bone: new bone/socket \`name\`; delete-bone: bone \`name\` to remove |
| `-o file` |  | output file (bake: \<stem>.static.glb; save: \<stem>.pose.yaml; apply: \<stem>.posed.glb; rename: \<stem>.renamed.glb; armature edits: \<stem>.edited.glb; rescale: \<stem>.rescaled.glb) |
| `-parent name` |  | add-bone: parent bone name (defaults to skeleton root); reparent: new parent bone \`name\` |
| `-pos x,y,z` |  | add-bone: local translation x,y,z relative to -parent (default 0,0,0) |
| `-pose file` |  | apply: input \*.pose.yaml file to apply |
| `-preset preset` |  | rename: built-in bone naming preset (mixamo-to-vrm or vrm-to-unity) |
| `-ratio float` | `-1` | bake: normalized clip progress in \[0, 1\] (overrides -time when set) |
| `-recalc-tangents` | `true` | bake: recompute vertex tangents for triangle primitives with normals and UV0 |
| `-rot rx,ry,rz` |  | add-bone: local Euler XYZ rotation rx,ry,rz in degrees relative to -parent (default 0,0,0) |
| `-scale factor` |  | rescale: uniform factor for the model, its armature and clips (0.01 turns a centimetre rig into metres) |
| `-t seconds` |  | save: sample time in seconds within -clip; excludes -frame |
| `-time seconds` |  | bake: sample time in seconds clamped to \[0, clipDuration\] |

## kiln grip

Pose a humanoid's fingers as a \*.pose.yaml hand pose: curl them round a held prop (a .glb, put in the palm by its socket\_grip node, or a node of the rig) until they touch it, or set a preset (fist, relaxed, point, pinch, pistol, rifle\_foregrip, sword, torch); optionally hold the pose over a clip as an override layer.

```sh
kiln grip [flags] <rig.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip clip` |  | also hold the hand pose over the rig's clip, replacing its finger curves, and write the rig to -glb |
| `-glb file` |  | output file (.glb) of -clip (default \<stem>.grip.glb) |
| `-hand hand` | `right` | the hand to pose: left, right, or both (presets only) |
| `-in-place` |  | keep a prop .glb where it is instead of putting its socket\_grip node in the palm |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-curl factor` | `1` | scale each finger joint's range of curl by factor (0-2\] |
| `-name name` |  | the pose's name (default the preset, or grip) |
| `-o file` |  | output file (.pose.yaml) (default \<stem>.\<preset or grip>-\<hand>.pose.yaml) |
| `-preset name` |  | a hand shape without a prop, by name: fist, relaxed, point, pinch, pistol, rifle\_foregrip, sword, torch |
| `-prop prop` |  | the held prop: a .glb file, put in the palm by its socket\_grip node or else kept in the rig's model space, or the name of a node of the rig |
| `-skin metres` | `0.002` | the gap in metres the fingers stop at from the prop |

## kiln vrm

Export a humanoid kiln rig rigged as a VRM 1.0 avatar: its bones, the expressions its morph targets drive, springs from its hair and skirt chains and MToon materials, in a T-pose.

```sh
kiln vrm [flags] <rigged.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-author author` |  | an author of the avatar for its meta, repeatable; required |
| `-avatar-permission who` | `onlyAuthor` | who may act as the avatar: who is onlyAuthor, onlySeparatelyLicensedPerson or everyone |
| `-commercial use` | `personalNonProfit` | commercial use the avatar allows: use is personalNonProfit, personalProfit or corporation |
| `-copyright text` |  | copyright text for the meta |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-modification rights` | `prohibited` | rights to modify it: prohibited, allowModification or allowModificationRedistribution |
| `-name name` |  | the avatar's name in its meta (default the file's name) |
| `-o file` |  | output file (.vrm) (default out/\<name>.vrm) |
| `-other-license url` |  | url of a licence the avatar is also under, such as the terms of the service that generated it |
| `-pose pose` | `t` | rest pose: t turns the arms out level and bakes that in, as VRM 1.0 asks of a humanoid; rest keeps the rig's own |
| `-redistribute` |  | allow others to redistribute the avatar |
| `-version version` |  | the avatar's version in its meta |

## kiln ugc

Check a model against Roblox's avatar, accessory and layered clothing specifications or VRChat's avatar rules and Performance Ranks, and with -fix write an export with what can be fixed safely fixed: R15 joints and attachments, studs, viseme names, T-pose, merged materials and smaller textures.

```sh
kiln ugc [flags] <model.glb|.gltf|.fbx|.obj|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attachment attachment` |  | roblox accessory and clothing: the attachment it fits to, such as HatAttachment or BodyFrontAttachment |
| `-fit platform` |  | vrchat: the platform, pc or mobile, whose rank -rank names and -fix downscales textures toward (default pc) |
| `-fix` |  | repair what can be fixed safely and write the export to -o |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `avatar` | kind of asset: avatar, or for roblox accessory (rigid) or clothing (layered) |
| `-o file` |  | export file with -fix: .glb for roblox, .fbx or .glb for vrchat (default out/\<name>-\<platform>.glb or .fbx) |
| `-platform platform` |  | target platform: roblox or vrchat (required) |
| `-rank rank` |  | vrchat: the performance rank to reach on -fit: excellent, good, medium or poor (default good) |

## kiln viewmodel

Build a first-person shooter's viewmodel from a rigged humanoid facing +Z, or from template arms: the arms cut off and capped, re-rooted under a camera bone at the eye, a weapon socket on the right hand with a left-hand IK target and an optional weapon, and idle, walk, aim-down-sights and reload clips.

```sh
kiln viewmodel [flags] [<model.glb>]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ads-distance metres` | `0.25` | how far in front of the eye the sight sits when aiming, in metres |
| `-cut fraction` | `0.35` | how far along the upper arm (or, with -shoulders, the clavicle) to cut, as a fraction from its joint toward the next |
| `-eye x,y,z` |  | the camera bone's position as x,y,z metres in the model's frame (default between the eye bones, else 8 cm above and 9 cm in front of the head joint) |
| `-fov degrees` | `54` | the vertical field of view hint in degrees the viewmodel camera renders at, written to its glTF camera |
| `-fps rate` | `30` | clip sample rate |
| `-grip node` | `socket_foregrip` | the weapon's node the left hand's IK holds |
| `-hip x,y,z` |  | where the weapon socket sits when held at the hip, x,y,z metres in camera space (+X right, +Y up, -Z forward; default 0.12,-0.11,-0.28) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb) (default out/\<name>-viewmodel.glb, or out/viewmodel.glb for the template arms) |
| `-reload` |  | add a placeholder reload clip: the weapon tilts and the left hand drops to the magazine and back, with mag\_out and mag\_in events |
| `-shoulders` |  | keep the clavicles as a shoulder stub and cut across them instead of across the upper arms |
| `-sight x,y,z` |  | the sight point the ads clips put on the camera's forward axis, x,y,z metres in socket space (+Z along the barrel, +Y up; default the weapon's socket\_sight node, else 0,0.07,0.04) |
| `-weapon file` |  | attach the weapon file (.glb) at the socket, its socket\_grip node in the right hand and +Z along the barrel; its socket\_sight node sets the sight and the -grip node the left hand's grip |

## kiln uv

Project, unwrap, stitch, weld, rectify, align, snap to pixels, fix overlaps, pack, transform, UDIM-pack, manage UV0/UV1 lightmap channels and audit 2D UVs (Smart UV Project, LSCM conformal and ABF angle-based unwrap, Follow Active Quads, Minimize Stretch, seam Stitch, Merge by Distance, Align x/y/auto, Snap to Pixels, island rectify and axis alignment, overlap detection and auto-repack, mipmap margin bleed audit, box/cylinder/sphere/unfold, texel-density and UDIM packing, transforms/flip/normalize, non-overlapping lightmap UV2 generation, channel copy/swap/drop, coverage, lightmap readiness and stretch heatmap).

```sh
kiln uv [flags] <scene.yaml|model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-islands` |  | rotate each UV island around its centroid to align its minimum-area oriented bounding box to U/V axes |
| `-align-uv axis` |  | flatten the selected UVs onto one line through their centre: axis x, y or auto (Blender's Align) |
| `-angle-limit degrees` | `66` | face angle limit in degrees (0-90) for -project smart and -project lscm |
| `-audit-uv2` |  | audit TEXCOORD\_1 (UV2s) lightmap readiness (shorthand for -channel 1) |
| `-axis axis` | `y` | symmetry axis (x, y or z) for -project cylinder and -project sphere |
| `-blend factor` |  | factor (0-1) blending the original UVs back in after -minimize-stretch |
| `-channel 0` |  | UV channel to audit and render (0 = TEXCOORD\_0, \`1\` = TEXCOORD\_1) |
| `-copy-uv src:dst` |  | copy UV channel src:dst (0:1 or 1:0) |
| `-drop-uv2` |  | strip TEXCOORD\_1 (UV2s) from meshes to save VRAM |
| `-edge-length-mode mode` | `length-average` | grid spacing mode for -project follow-quads: even, length or length-average |
| `-fix-overlaps` |  | detect cross-island UV triangle overlaps and repack colliding islands into non-overlapping \[0,1\]^2 space with -margin padding |
| `-flip-u` |  | mirror UVs horizontally around u=0.5 (u' = 1 - u) |
| `-flip-v` |  | mirror UVs vertically around v=0.5 (v' = 1 - v) |
| `-generate-uv2` |  | generate non-overlapping \[0,1\]^2 lightmap UVs in TEXCOORD\_1 (UV2s), preserving TEXCOORD\_0 (UVs) intact |
| `-heatmap mode` | `coverage` | UV PNG visualization mode: coverage or stretch |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-iterations sweeps` | `100` | relaxation sweeps for -minimize-stretch (1-10000) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin margin` | `4` | pixel margin between packed UV islands and atlas border (0-256) |
| `-margin-audit` |  | audit minimum pixel gutter between distinct UV islands and from the \[0,1\]^2 border against -min-gutter-px at -tex-size |
| `-merge-overlapping` |  | with -pack, keep UV islands that overlap stacked by packing them as one (Blender's Merge Overlapping), for mirrored or repeated parts sharing texels |
| `-min-gutter-px pixels` | `4` | minimum required mipmap bleed margin in pixels for -margin-audit |
| `-minimize-stretch` |  | relax UV islands to lower L2 texture stretch (Blender's Minimize Stretch), keeping each island's area and centre |
| `-no-rotate` |  | lock UV island orientation during packing |
| `-normalize-uv` |  | fit all UVs tightly into \[0,1\]^2 preserving aspect ratio (respects -margin and -uv-size) |
| `-o file` |  | output UV layout PNG or UV-modified GLB file (default out/\<name>-uv.png, or out/\<name>-uv.glb when modifying UVs) |
| `-object id` |  | optional object id (and descendants) to inspect or modify instead of the whole scene |
| `-pack` |  | repack UV islands into \[0,1\]^2 with uniform world-scale texel density |
| `-pin-boundary` |  | keep island boundary vertices in place during -minimize-stretch |
| `-pin-material materials` |  | with -pack, keep the UV islands of these comma-separated materials in place and pack the rest around them |
| `-pin-object ids` |  | with -pack, keep the UV islands of these comma-separated object ids (and descendants) in place and pack the rest around them |
| `-pixel-round mode` | `center` | where -snap-pixels lands UVs: mode center or corner |
| `-project mode` |  | UV projection/unwrap mode: smart, box, cylinder, sphere, unfold, lscm, abf (Blender's Angle Based unwrap) or follow-quads (Follow Active Quads) |
| `-rectify` |  | straighten UV island boundaries to axis-aligned rectangles and relax interior UVs |
| `-seams mode` | `auto` | seam cutting mode for -project lscm, abf and the triangles follow-quads leaves out of quads: auto, sharp or symmetry |
| `-size pixels` | `512` | square output PNG image size in pixels (64-4096) |
| `-snap-pixels w[,h]` |  | round the selected UVs to the texel grid of a w\[,h\] pixel texture (Blender's Snap to Pixels) |
| `-stitch` |  | join UV islands along shared 3D seam edges, rotating and moving the smaller island of each pair onto the larger (Blender's Stitch with Snap Islands) |
| `-stretch` |  | render stretch heatmap PNG (shorthand for -heatmap stretch) |
| `-swap-uv` |  | swap UV0 (TEXCOORD\_0) and UV1 (TEXCOORD\_1) and regenerate tangents for the new UV0 |
| `-tex-size pixels` | `1024` | texture size in pixels (64-8192) for -margin-audit |
| `-texel-density px/m` |  | target texel density in px/m for packing (0 maximizes atlas fill) |
| `-udim N` |  | pack UV islands across N UDIM tiles (1001, 1002, ...) balanced by island area |
| `-udim-by-material` |  | pack UV islands into one UDIM tile per material (1001, 1002, ...) |
| `-udim-tile tile` |  | with -pack, pack into UDIM tile 1001-1100 instead of 1001 |
| `-uv-offset du,dv` |  | translate UVs by du,dv |
| `-uv-rotate degrees` |  | rotate UVs counter-clockwise around (0.5, 0.5) by degrees |
| `-uv-scale sx[,sy]` |  | scale UVs around (0.5, 0.5) by sx\[,sy\] |
| `-uv-select umin,vmin,umax,vmax` |  | limit -stitch, -weld-uv, -align-uv and -snap-pixels to UVs inside the box umin,vmin,umax,vmax (default all) |
| `-uv-size pixels` | `1024` | target atlas size in pixels (64-4096) for packing and texel density calculation |
| `-uv2-angle degrees` | `66` | face angle limit in degrees (0-90) for -generate-uv2 Smart UV charting |
| `-uv2-margin margin` | `4` | pixel margin between packed lightmap UV2 charts and atlas border (0-256) |
| `-uv2-size pixels` | `1024` | target lightmap atlas size in pixels (64-4096) for -generate-uv2 and UV2 auditing |
| `-weld-uv distance` | `-1` | merge UVs within distance in UV space to their average (Blender's Merge by Distance; 0 is a no-op) |

## kiln trim

Map modular mesh faces onto named trim-sheet UV bands with world-scale U tiling, hotspot face islands onto the trim-sheet rects that best fit their aspect and texel density, and render labeled trim-sheet layout guides.

```sh
kiln trim [flags] map|hotspot <model.glb|scene.yaml> -sheet <file.trim.yaml> | guide <file.trim.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-islands source` | `planar` | hotspot: island source: planar (faces grouped by normal and connectivity) or uv (the existing UV islands, moved whole) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin texels` | `-1` | hotspot: texels kept clear inside every rect edge; negative uses each strip's padding, else the sheet's |
| `-o file` |  | output GLB file for map (default out/\<name>-trim.glb) and hotspot (default out/\<name>-hotspot.glb) or PNG \`file\` for guide (default out/\<name>-trim-guide.png) |
| `-object id` |  | map, hotspot: optional object id (and descendants) to map instead of the whole scene |
| `-sheet file` |  | map, hotspot: declarative trim-sheet spec file (\*.trim.yaml) |
| `-size pixels` | `1024` | guide: square output PNG image size in pixels (64-4096) |
| `-tags tags` |  | hotspot: comma-separated rect tags; only rects carrying one of them take islands |

## kiln scopes

Measure image exposure, luminance distribution, highlight/black clipping, saturation and dynamic range, optionally writing a visual scope chart PNG (histogram, waveform, parade, vectorscope or all).

```sh
kiln scopes [flags] <image.png|.exr|.hdr>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `histogram` | visual scope chart mode: histogram, waveform, parade, vectorscope or all |
| `-o file` |  | optional visual scope chart PNG file |

## kiln diff

Compare two PNG renders pixel-by-pixel (metrics, diff bounding box and optional visual diff).

```sh
kiln diff [flags] <a.png> <b.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fail-on-diff` |  | exit 1 when any pixel differs beyond -threshold |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | optional output PNG file for a labelled A \| B \| DIFF visual comparison image |
| `-threshold N` |  | per-channel tolerance N (0-255): pixels within N on every channel count as identical |

## kiln reference

Turn a concept image or turnaround sheet into reference masks and a \*.reference.yaml for compare and fit: key out the background, split the views, and scale them to a stated real height; or, with -perspective, solve a photo's camera from vanishing lines or point correspondences.

```sh
kiln reference [flags] <image.png | image.jpg | file.reference.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg auto` | `auto` | how the background is keyed: auto (alpha when any pixel is not opaque, else the top-left pixel's colour), alpha, corner (the top-left pixel's colour), or a '#rrggbb' colour |
| `-height metres` |  | the subject's real height in metres, measured as the tallest front, back, right or left view's subject (required without -perspective) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lines AXIS=X1,Y1,X2,Y2[,X1,Y1,X2,Y2...]` |  | with -perspective on an image, segments along a world axis as AXIS=X1,Y1,X2,Y2\[,X1,Y1,X2,Y2...\] in pixels, each drawn towards the axis's positive end; repeatable, two or more segments along each of two or three axes |
| `-o file` |  | output reference file (default out/\<image name>.reference.yaml, or with -perspective the reference file itself); each view's mask is written beside it as \<name>-\<view>.png |
| `-origin X,Y` |  | with -perspective and -lines, the pixel X,Y the world origin appears at; default the principal point |
| `-overlay file` |  | with -perspective on an image, also write the image to this PNG file with the solved camera's ground grid and x, y, z axes drawn over it, and the measurements in yellow, to check the solve by eye |
| `-perspective` |  | solve the perspective camera of a photo or drawing from -lines or -point measurements, or of every perspective view of a \*.reference.yaml from its solve measurements, and write it into the reference and as a scene camera |
| `-point X,Y=PX,PY,PZ` |  | with -perspective on an image, a correspondence X,Y=PX,PY,PZ: the pixel that shows a model point in metres; repeatable, at least 6 not all on one plane, instead of -lines |
| `-principal X,Y` |  | with -perspective, the principal point X,Y in pixels; default solved from three axes' lines, else the image's centre |
| `-rect VIEW=X,Y,W,H` |  | a view's rectangle in the image, as VIEW=X,Y,W,H in pixels from the top-left corner, instead of finding it; repeatable, for every view or none |
| `-scale AXIS=X1,Y1,X2,Y2,METRES` |  | with -perspective and -lines, a known length AXIS=X1,Y1,X2,Y2,METRES between two pixels on that axis's line through the origin; without it the camera stands 10 m from the origin |
| `-scene file` |  | with -perspective, the scene file the solved cameras are written to (default \<reference name>.camera.yaml beside the reference) |
| `-tol int` | `32` | largest difference (0-255) from the background colour on every channel that a pixel may have and still be background, when keying by colour |
| `-views views` | `front` | the views the image shows, comma-separated, left to right: front, back, right, left, top or bottom |

## kiln compare

Compare a model's silhouettes with reference images, orthographic at the reference's own scale or through its solved perspective camera: IoU, extents and over/under regions attributed to parts.

```sh
kiln compare [flags] <scene.yaml | file.sculpt.yaml | file.cad.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map> [file.reference.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output overlay sheet PNG file (default out/\<input name>-compare.png) |
| `-param name=value` |  | set a \*.cad.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-ref-back file` |  | direct back-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-bottom file` |  | direct bottom-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-front file` |  | direct front-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-height metres` |  | optional physical model height in metres to pin scale for direct -ref-\* images |
| `-ref-left file` |  | direct left-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-right file` |  | direct right-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-side file` |  | alias for -ref-right: direct side-view orthographic reference PNG/JPEG file |
| `-ref-top file` |  | direct top-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-suggest` |  | for a sculpt, derive the kiln fit -vary flags that can close the regions: each region's primitive's position and size along the region's direction, with a DELTA of 1.5 times its depth |
| `-target id` |  | compare only this object or part id and its descendants (scenes, CAD, assemblies and models); use it when a scene has a ground or backdrop |

## kiln fit

Fit chosen numbers of a sculpt or CAD file to the silhouettes of reference images by a deterministic bounded search, and write them back into a copy of the file.

```sh
kiln fit [flags] <file.sculpt.yaml | file.cad.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto` |  | for a sculpt, also vary what kiln compare -suggest derives from the regions where the silhouettes disagree, besides any -vary |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-evals evaluations` | `400` | most evaluations (1-20000) the search may make, its only bound besides convergence |
| `-o file` |  | output file (default out/\<name>.fit.sculpt.yaml or out/\<name>.fit.cad.yaml); it may be the input, which is then rewritten |
| `-ref file` |  | reference file (\*.reference.yaml) whose views the model is fitted to (alternative to direct -ref-\* flags) |
| `-ref-back file` |  | direct back-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-bottom file` |  | direct bottom-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-front file` |  | direct front-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-height metres` |  | optional physical model height in metres to pin scale for direct -ref-\* images |
| `-ref-left file` |  | direct left-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-right file` |  | direct right-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-ref-side file` |  | alias for -ref-right: direct side-view orthographic reference PNG/JPEG file |
| `-ref-top file` |  | direct top-view orthographic reference PNG/JPEG file (alternative to \*.reference.yaml) |
| `-size pixels` | `128` | longest side in pixels (32-512) of the masks the search compares; the reference is downsampled to it |
| `-vary PATH:DELTA` |  | number to fit, as PATH:DELTA: a sculpt field path (primitives\[3\].pos:0.05) or CAD parameter/field (params.width:10, width:10, parts\[0\].height:5); repeatable, at most 64 numbers in all, and at least one unless -auto is given (sculpts) |

## kiln lineup

Check a cast's silhouette readability, as Team Fortress 2 and Overwatch art reviews do: render each character's silhouette from a gameplay view at the same on-screen height on the CPU, align them by the feet, and fail pairs whose silhouette IoU or radial outline distance makes them too alike, and with -backdrop figures whose value contrast against the background is too low, with a contact sheet of the silhouettes and their similarity matrix and JUnit or SARIF reports for CI.

```sh
kiln lineup [flags] <character.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map|.sculpt.yaml|.cad.yaml|.assembly.yaml|.scene.yaml>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backdrop colour` |  | check each figure's value against a background: a colour #rrggbb or a PNG or JPEG image stretched behind the figure |
| `-height-px pixels` | `128` | pixels tall each figure is on screen, 16-1024; 128 is a character at mid range in a 1080p third-person view |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-iou share` | `0.85` | a pair whose aligned silhouettes' IoU is at least this share is too alike |
| `-min-contrast ratio` | `3` | with -backdrop, the least WCAG contrast ratio between a figure's mean luminance and the backdrop's behind it; 3 is WCAG 1.4.11's for graphics |
| `-min-distance distance` | `0.02` | a pair whose radial outline profiles differ by at most this distance, in silhouette heights, is too alike |
| `-o file` |  | output contact sheet PNG file of the aligned silhouettes and their IoU matrix (default out/lineup.png) |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-view view` | `front` | gameplay view the figures are seen from, orthographic, facing +Z: front, three-quarter (45 degrees around and 15 down), side (from +X) or iso (45 around and 35.26 down) |

## kiln inspect

Report the built scene's counts, bounds, camera, lights, islands and, with -anim, its animation over every frame, with every diagnostic, and measure clearances, sections and wall thickness of a scene or model; CPU only unless -render.

```sh
kiln inspect [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cam-pos x,y,z` |  | free camera world position x,y,z in metres; excludes -camera, -view and -orbit |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-contacts` |  | classify every pair of objects as INTERSECTING, CONTACT (within 0.0001 m), NEAR\_GAP (within -near-gap) or DISJOINT, with the exact clearance between their meshes and the nearest points |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-features` |  | recognise each object's planar regions, cylindrical bores and bosses (axis, diameter, depth, through or blind), mirror symmetry planes, Euler characteristic, genus and bounds, in the file's declared units |
| `-focal-length mm` |  | override perspective camera lens focal length in mm (35mm full-frame equivalent) |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame n` |  | pose at 1-based frame n of -anim, at t=(n-1)/fps; excludes -t |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-hide ids` |  | comma-separated object ids to hide during inspection |
| `-isolate ids` |  | comma-separated object ids to isolate during inspection |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-look-at x,y,z` |  | aim the camera at world point x,y,z in metres; -orbit circles it |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-measure idA,idB` |  | two comma-separated object idA,idB whose closest world-space surface distance is measured |
| `-min-clearance length` |  | with -print, the gap separate parts printed in place need, a length in metres or with a unit such as 0.4mm, instead of the process's |
| `-min-wall length` |  | count each object's wall thickness samples thinner than length, in metres or with a unit such as 0.8mm; implies -thickness |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-near-gap length` | `0.002` | largest clearance -contacts reports as NEAR\_GAP, a length in metres or with a unit such as 2mm |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-nodes` |  | add one record per object: world transform, bounds, triangles and where it lands on screen |
| `-orbit az,el[,dist]` |  | free orbit camera az,el\[,dist\] in degrees circling -look-at, else the scene centre, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera and -view |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pick x,y[;x2,y2...]` |  | semicolon-separated screen pixel coordinates x,y\[;x2,y2...\] in -size to raycast against exact mesh triangles |
| `-print process` |  | check 3D printability for the process fdm, sla or sls: watertightness, support area, bridges, walls, holes, pins, part clearances and build volume, with the orientation that needs the least support |
| `-print-bridge length` |  | with -print, the longest flat span printed between two supports without support, a length in metres or with a unit such as 10mm, instead of the process's |
| `-print-heatmap file` |  | with -print, render the model at its print orientation from above and below to a PNG file, coloured by what each face needs: red support, orange too-long bridge, blue thin wall, magenta thin pin, cyan small hole |
| `-print-min-hole length` |  | with -print, the narrowest hole that stays open, a length in metres or with a unit such as 2mm, instead of the process's |
| `-print-min-pin length` |  | with -print, the thinnest pin that prints, a length in metres or with a unit such as 2mm, instead of the process's |
| `-print-overhang degrees` |  | with -print, the steepest degrees from vertical a downward face prints at without support, instead of the process's |
| `-print-up side` | `+y` | with -print, the side of the model that faces up the build direction: +y, -y, +x, -x, +z, -z, a 45-degree tilt such as +x+y, or auto for the one needing the least support |
| `-print-volume x,y,z` |  | with -print, the build volume x,y,z in metres, y up the build direction, instead of the process's |
| `-render` |  | also render one frame at -size and -ss: adds the render stats, each node's visibleAfterRender and the empty-render check. It costs as much as kiln render |
| `-section axis=value` |  | cut the model with the axis-aligned plane axis=value (for example y=0.2) and report its closed loops with their area, perimeter and bounds |
| `-section-svg file` |  | also draw the -section loops to an SVG file |
| `-seed N` |  | replace a \*.sculpt.yaml or \*.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with N |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `960x540` | output size WxH. On -device cpu, NSGo's software GPU uses every core and a frame costs as much for its triangles as for its pixels: 16,000 triangles at 480x270 take a few seconds, 540,000 about a minute |
| `-skins` |  | add one record per skin: its joints with their glTF names, the ids a cutscene names them by, parents, rest positions and weight shares, its parts, vertices, most influences per vertex and weight problems |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-thickness` |  | measure each object's wall thickness by inward ray casts from its surface: minimum, 5th percentile and median |
| `-topology` |  | audit world-space mesh topology, game-mesh health (quad pairing, poles, slivers, ACMR) and 3D-printability per object (surface area, signed volume, boundary edges, non-manifold edges, watertightness, inverted winding, connected shells) |
| `-track ids` |  | comma-separated object ids whose world position is reported at every frame of -anim |
| `-view preset` |  | standard viewpoint preset (front, back, right, left, top, bottom or iso) instead of the scene camera; excludes -camera |

## kiln check

Check the scene and the -anim cutscene on the CPU (schema, lint, build, framing, animation sweep over every frame), a model's build findings, clearances, walls and budget, or an animation graph against its model, and print the findings; with several files or a directory, check each and report them together; exit 1 on any error.

```sh
kiln check [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map | file.animgraph.yaml | directory>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-anim-contacts` |  | with -anim, pose every frame and warn on objects that intersect though apart at rest, dip under y=0, slide while planted on it, or jump between frames, and on skin that collapses around a twisted joint or passes through itself, and on cloth3d folds that cross themselves at simulation ticks between or on output frames |
| `-anim-ground string` |  | with -anim-contacts, measure foot sliding and penetration against the upper surface of a static scene mesh by object ID |
| `-anim-penetration` |  | on a rigged .glb, sample every clip at 30 fps and warn where a forearm, hand or shin comes within -margin of capsules fitted around the rest skin of the hips, spine, chest, neck, head and thighs |
| `-anim-platform string` |  | with -anim-contacts, measure sliding and penetration relative to a moving rigid mesh by object ID |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-budget preset` |  | game-asset budget preset: mobile (5k tris, 10k verts, 2 mats, 8 draw calls, 64 bones, 1024 texels, 4 MiB textures), desktop (30k, 60k, 8, 32, 128, 2048, 32 MiB) or hero (100k, 200k, 16, 64, 256, 4096, 128 MiB); each also requires UVs and checks -pbr-ranges |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-collider-tolerance metres` |  | how far, in metres, a model's collision node may reach past its visual mesh before a collider-overshoots warning (0: 5% of the model's longest side) |
| `-coplanar` |  | also report coplanar-overlap z-fighting between a scene's objects; a model is always checked |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lightmap-res N` |  | hold a model's meshes, or a scene's lightmap-static objects, to a lightmap of N texels per side (8-4096) in TEXCOORD\_1: gutters, charts sharing texels, charts outside \[0,1\] and charts under a texel (0 disables) |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-margin metres` | `0.01` | with -anim-penetration, the clearance in metres a limb keeps from the body |
| `-max-bones N` |  | fail if total skin bone count exceeds N (overrides -budget) |
| `-max-draw-calls N` |  | fail if visible mesh parts, one draw call each, exceed N (overrides -budget) |
| `-max-materials N` |  | fail if distinct material count exceeds N (overrides -budget) |
| `-max-texel-spread ratio` |  | fail if the highest texel density of a textured part is more than ratio times the lowest |
| `-max-texture-mb MiB` |  | fail if the textures' estimated GPU memory, block-compressed (BC7 or ASTC 4x4, a byte per texel) with full mip chains, exceeds MiB (overrides -budget) |
| `-max-texture-size texels` |  | fail if a texture's longer side exceeds texels (overrides -budget) |
| `-max-tris N` |  | fail if visible triangle count exceeds N (overrides -budget) |
| `-max-verts N` |  | fail if visible vertex count, after UV and normal seams split vertices, exceeds N (overrides -budget) |
| `-min-clearance length` |  | fail on objects whose meshes intersect, or are closer than length without touching, in metres or with a unit such as 0.5mm |
| `-min-gutter-px texels` | `2` | with -lightmap-res, the fewest texels no chart samples bilinearly between two charts |
| `-min-wall length` |  | fail on objects with a wall thinner than length, in metres or with a unit such as 0.8mm, measured by inward ray casts |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-palette file` |  | fail on colours a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml writes that are not in this .hex file, in place of the file's own palette key |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pbr-ranges` |  | warn on materials whose mean base colour is outside the PBR albedo range (sRGB 30 to 240) or whose metalness is mostly neither 0 nor 1 |
| `-print process` |  | check 3D printability for the process fdm, sla or sls: watertightness, support area, bridges, walls, holes, pins, part clearances and build volume, with the orientation that needs the least support |
| `-print-bridge length` |  | with -print, the longest flat span printed between two supports without support, a length in metres or with a unit such as 10mm, instead of the process's |
| `-print-heatmap file` |  | with -print, render the model at its print orientation from above and below to a PNG file, coloured by what each face needs: red support, orange too-long bridge, blue thin wall, magenta thin pin, cyan small hole |
| `-print-min-hole length` |  | with -print, the narrowest hole that stays open, a length in metres or with a unit such as 2mm, instead of the process's |
| `-print-min-pin length` |  | with -print, the thinnest pin that prints, a length in metres or with a unit such as 2mm, instead of the process's |
| `-print-overhang degrees` |  | with -print, the steepest degrees from vertical a downward face prints at without support, instead of the process's |
| `-print-up side` | `+y` | with -print, the side of the model that faces up the build direction: +y, -y, +x, -x, +z, -z, a 45-degree tilt such as +x+y, or auto for the one needing the least support |
| `-print-volume x,y,z` |  | with -print, the build volume x,y,z in metres, y up the build direction, instead of the process's |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-require-grounded` |  | fail if asset bottom minY deviates from y=0 by more than 0.01 m |
| `-require-uv` |  | fail if any visible mesh part lacks UV coordinates |
| `-require-watertight` |  | fail if any visible mesh is non-watertight or has inverted winding |
| `-seed N` |  | replace a \*.sculpt.yaml or \*.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with N |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `960x540` | viewport WxH the framing checks measure against, such as the size you will render at; nothing is rendered |

## kiln gltfcheck

Validate glTF 2.0 files strictly against the specification and the ratified extensions Kiln writes, reporting the Khronos glTF-Validator's issue codes and report shape; exit 1 on any error.

```sh
kiln gltfcheck [flags] <file.glb | file.gltf>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ignore codes` |  | comma-separated issue codes to leave out of the report and the exit status |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-severity severity` | `hint` | report issues up to this severity: error, warning, info or hint |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |

## kiln flashcheck

Check animated content for photosensitive seizure risk, as the Harding FPA and PEAT do: the general flash and red flash tests of WCAG 2.3.1 on a PNG sequence, a GIF, a flipbook sheet or a scene's -anim rendered as kiln frames renders it, failing any second with more than three flashes over a quarter of the frame or of a 10 degree field, and the regular high-contrast stripe patterns of ITU-R BT.1702 over as much, with a luminance and flash strip and JUnit or SARIF reports for CI.

```sh
kiln flashcheck [flags] <frames-dir|frame.png...|anim.gif|sheet.png|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file that animates the scene argument, rendered as kiln frames renders it |
| `-area share` | `0.25` | area limit: the share of the frame (or of a 10 degree field with -viewing desktop) that may flash more than three times a second, in (0, 1\] |
| `-bg RRGGBB` | `000000` | RRGGBB colour transparent pixels show over |
| `-camera id` |  | with -anim, render through the camera with this id |
| `-device device` |  | with -anim, the render device kiln frames takes: cpu, gpu or auto |
| `-fps N` |  | frames per second N of PNG frames, a sheet or -anim (default the manifest.json beside kiln frames' output, else 30; a GIF keeps its delays) |
| `-frames N` |  | with -grid, use the first N cells only (default all) |
| `-grid CxR` |  | read the one PNG as a flipbook sheet of CxR equal cells, left to right and top to bottom |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | the animation repeats, so flashes across the seam count (default a GIF's own loop setting, or the manifest's) |
| `-patterns` | `true` | test for regular high-contrast stripe patterns over -area that do not flow smoothly in one direction (-patterns=false skips) |
| `-plot file` |  | write a PNG file strip of each frame's colour, mean luminance, flashing area and failing windows |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-size WxH` |  | with -anim, render size WxH (default 320x180) |
| `-viewing preset` | `tv` | preset -area is a share of: tv, the whole frame as ITU-R BT.1702 measures a screen, or desktop, any 10 degree field, a third of the frame across as WCAG's 341x256 of 1024x768 |

## kiln assetgraph

Map a project's asset dependency graph from its scenes, kiln sidecars, glTF files and pipelines, and report unused files, missing references, unfetched Git LFS files, textures and materials stored twice and the size of every folder and root, as JSON or Graphviz DOT, or write and check NSGo Game's asset groups manifest.

```sh
kiln assetgraph [flags] [dir]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dot file` |  | also write the graph as Graphviz DOT to file |
| `-group-label label=pattern` |  | with -groups, label every group holding a file label=pattern matches: kind:\<kind>, a folder ending in /, or a path.Match pattern; repeatable |
| `-group-max size` |  | with -groups or -groups-check, fail when a group holds more than size bytes, such as 2MiB |
| `-groups file` |  | write NSGo Game's asset groups manifest (assets-groups.v1) to file: a group per root, a shared group per set of roots sharing files, each labelled with the roots that load it; paths are relative to the directory |
| `-groups-check file` |  | check the asset groups manifest file against the graph instead of writing one |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lfs` |  | fail (exit 1) when a file something references is a Git LFS pointer whose content was not fetched |
| `-platform platform` |  | with -groups or -groups-check, lay out resources/ in packages as game release does for the mini game platform (wechat or douyin) and fail on its package limits and the export preset's caps |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-root file` |  | file or path.Match pattern, relative to the directory, that reachability starts from; repeatable (default every scene, cutscene and game.yaml) |
| `-strict` |  | fail (exit 1) when a reference names a missing file |

## kiln preflight

Validate a 3D model against game-engine budgets and optionally auto-fix issues.

```sh
kiln preflight [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fix` |  | repair auto-fixable issues (transforms, duplicate materials, skin weights, missing UV0) and write the fixed model to -o |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file when -fix is set (default out/\<name>-preflight.glb) |
| `-profile profile` | `nsgo` | target engine budget profile: mobile, web, vr, nsgo, desktop, console or hero |

## kiln budgetfit

Reduce a GLB until it fits each platform's budget, least visual damage first, and report every step.

```sh
kiln budgetfit [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-budget file` |  | YAML file mapping profile names to limits (maxTriangles, maxDrawCalls, maxMaterials, maxBones, maxInfluences, maxTextureDim, maxFileMB, maxVramMB) that override a platform profile's, or define a new profile whose other limits are unchecked |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-passes passes` | `4` | most passes through the reduction steps per profile |
| `-out-dir directory` |  | directory for \<stem>.\<profile>.glb and its \<stem>.\<profile>.json report |
| `-profile profiles` |  | comma-separated platform profiles to fit: mobile, web, vr, nsgo, desktop, console or hero, or a profile the -budget file defines |
| `-quality-atlases files` |  | comma-separated full-scale sprite atlas files (.json or .png) whose \<stem>@\<scale>x.png variants set each preset's atlas\_scale by texture memory, as NSGo Game's assets.WithAtlasScale loads them |
| `-quality-config file` |  | also write an NSGo Game quality configuration (pkg/quality) to this YAML file: low, medium and high presets measured against the -quality-tiers profiles' budgets and device rules that start each -profile platform at the preset it fits |
| `-quality-particles files` |  | comma-separated NSGo Game 3D particle files (\*.particles3d.yaml, or \*.effect.yaml whose emitters3d gate on minQuality) whose particle counts set each preset's particle\_scale by triangles |
| `-quality-shadow-passes passes` | `1` | shadow map passes that draw every part again when a preset turns shadows on: 1 for one directional map, the cascade count for a cascaded one, 0 when nothing casts shadows |
| `-quality-tiers tiers` |  | tiers low=\<profile>,medium=\<profile>,high=\<profile>: the -profile each preset must fit (default: the profiles from the tightest budget to the loosest, the middle one for medium) |

## kiln preview

Show a model or scene in the kiln-preview desktop window, reusing the running window or launching kiln-preview.

```sh
kiln preview [flags] <path>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml) that animates the asset in the window |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-new-window` |  | launch another kiln-preview window instead of reusing the running one |

## kiln mcp

Serve check, inspect, build, render, views and compare as Model Context Protocol tools, and each format's spec and schema as resources, over stdin and stdout, running each call as its own kiln process.

```sh
kiln mcp
```

No flags.

## kiln schema

Write the JSON Schema of an authoring format to stdout: NSGo Game's scene (the default), material, animation or cutscene files, or kiln's \*.cad.yaml, \*.sculpt.yaml, \*.assembly.yaml, \*.reference.yaml, \*.texture.yaml or kiln batch files.

```sh
kiln schema [cad|sculpt|assembly|reference|texture|character|batch|strokes|localize|scatter|soundscape|curve|skin|kitbash|trim|pose|ragdoll|lattice|hooks|rigidbody|joints|soundmap|tween|rbf|ikchain|drivers|matanim|roadnet|hairguides|texlayer|surfacetype|namelint|budgetfit|captions|statesmap|skeleton2d|spriteshape|tilemap3d|palette|cuekit|foliagerules|scene|material|animation|cutscene|pattern|landmarks]
```

No flags.

## kiln spec

Print a compact language reference of an authoring format, generated from its parser's tables: every key, type, default and unit, and an example; without a format, list the formats.

```sh
kiln spec [cad|sculpt|assembly|reference|texture|character|batch|strokes|localize|scatter|soundscape|curve|skin|kitbash|trim|pose|ragdoll|lattice|hooks|rigidbody|joints|soundmap|tween|rbf|ikchain|drivers|matanim|roadnet|hairguides|texlayer|surfacetype|namelint|budgetfit|captions|statesmap|skeleton2d|spriteshape|tilemap3d|palette|cuekit|foliagerules|scene|material|animation|cutscene|pattern|landmarks]
```

No flags.

## kiln billboard

Bake octahedral impostor atlases (albedo, normal, depth and JSON) or cross-card far-LOD billboard GLB meshes.

```sh
kiln billboard [flags] <file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutoff cutoff` | `0.5` | alpha mask cutoff in \[0, 1\] for generated billboard/impostor GLB materials |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-atlas-size pixels` | `1024` | target atlas width in pixels (16-4096); for -mode cloud the largest atlas edge |
| `-cloud-error fraction` | `0.03` | distance a triangle may lie from its -mode cloud card, as a fraction of the bounding diagonal (above 0, at most 0.5) |
| `-cloud-planes N` | `16` | most cards N of -mode cloud (1-256); triangles no card takes within the budget are left out and counted in the JSON |
| `-depth` | `true` | bake a pixel-aligned linear normalized depth atlas (depth.png) in -mode octahedral |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-grid N` | `8` | octahedral grid resolution N (2-32, produces NxN views) for -mode octahedral |
| `-hemi` | `true` | bake upper-hemisphere octahedral directions (ground-based props/trees); set -hemi=false for full-sphere assets |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mesh .glb` |  | optional single-quad impostor card .glb file to write in -mode octahedral, sized to the bounding sphere; -shader wgsl writes \<-o>/card.glb when this is unset or outside the NSGo Game project |
| `-mode mode` | `octahedral` | far-LOD bake mode: octahedral (NxN octahedral impostor atlas), cross (2 crossed quads = 4 tris), tri (3 star-crossed quads = 6 tris), quad (1 card = 2 tris) or cloud (a billboard cloud: cards fitted to the model's surfaces, one quad each) |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-normal-space space` | `tangent` | normal atlas coordinate space for -mode octahedral: tangent (camera/tangent space) or world (world space) |
| `-normals` | `true` | bake a pixel-aligned normal atlas (normal.png in octahedral mode, or \<stem>\_normal.png + embedded NormalTexture in the card modes) |
| `-o directory` |  | output directory for -mode octahedral (default out/\<name>-impostor) or output \`.glb\` file for -mode cross\|tri\|quad\|cloud (default out/\<name>-billboard.glb) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-shader targets` |  | comma-separated runtime impostor shader targets to write for -mode octahedral, with the bake's constants filled in: unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader, with the impostor.material.yaml drawing the card through it and an impostor.scene.yaml switching from the model to the card with distance) |
| `-shader-out directory` |  | output directory for -shader files (default \<-o>/shaders) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio` |  | override scene lighting with a studio lighting rig |
| `-studio-preset preset` | `product` | studio lighting preset when -studio is enabled |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-unlit` |  | mark generated billboard/impostor GLB materials as unlit |

## kiln fence

Generate procedural perimeter fences, walls, and railings with corners and gates.

```sh
kiln fence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-circle radius` |  | circular closed perimeter radius in metres centered at origin |
| `-closed -points` |  | close a -points polyline loop back to the first vertex |
| `-damage amount` |  | weathering and missing/tilted element amount in \[0, 1\] |
| `-gate-at fraction` | `-1` | carve a gate opening at normalized perimeter fraction in \[0, 1\] (-1 disables) |
| `-gate-width metres` | `2` | clear gate opening width in metres (>= 0.4, used with -gate-at) |
| `-height metres` | `1.8` | fence or wall height in metres (>= 0.3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-points x,z` |  | semicolon-separated 2D x,z or 3D \`x,y,z\` polyline path points |
| `-rect W,D` |  | rectangular closed perimeter W,D in metres centered at origin |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-segment-len metres` | `2` | target post/pillar spacing in metres (>= 0.4) |
| `-style style` | `wooden-fence` | fence style: stone-wall, wooden-fence, iron-railing, chainlink, palisade, scifi-barrier, hedge |
| `-thickness metres` | `0.25` | wall or post thickness in metres (>= 0.04) |

## kiln seam

Weld close seams, clean degenerates/duplicates, fill boundary holes, recalculate outward winding and compute Blender-style face-weighted normals.

```sh
kiln seam [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | run full game-mesh cleanup: weld, clean, fill-holes, recalc-normals and weighted-normals |
| `-clean` |  | remove zero-area/sliver triangles, duplicate faces and unreferenced loose vertices |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fill-holes` |  | detect open boundary edge loops up to -max-hole-edges and cap them via ear-clipping or centroid fan |
| `-hard-angle degrees` | `45` | dihedral angle threshold in degrees (0-180) above which -weighted-normals splits sharp edges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-uv-seams` |  | with -weld, preserve UV seam boundaries by only merging vertices whose UVs also match |
| `-max-hole-edges N` | `32` | maximum boundary edge count N for a hole loop to be filled by -fill-holes |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-repaired.glb) |
| `-recalc-normals` |  | propagate consistent winding per connected shell and flip closed shells to point strictly outward |
| `-weight-mode mode` | `area` | face weighting mode for -weighted-normals: area, angle or combined |
| `-weight-power f` | `1` | exponent f (> 0) applied to face weights for -weighted-normals; higher values favor large flat faces |
| `-weighted-normals` |  | compute Blender-style face-weighted vertex normals with sharp-edge splitting above -hard-angle |
| `-weld eps` | `-1` | weld vertices within eps (metres) using spatial hashing (0 welds exact duplicates; negative disables unless -all is set) |

## kiln cave

Generate a volumetric SDF Marching Cubes 3D cave, cavern, mineshaft, lava tube or ice grotto.

```sh
kiln cave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-branches N` | `1` | number of side branch tunnels N (0-8) |
| `-height metres` | `4` | nominal passage height in metres (2.2-30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `24` | cave spine length in metres (4-200) |
| `-o .glb` |  | output .glb file (required) |
| `-roughness strength` | `0.35` | 3D fBM rock wall displacement strength (0-1.5; omit for style default) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-stalactites N` | `12` | count of ceiling stalactites and floor stalagmites N (0-200) |
| `-style style` | `tunnel` | cave style: tunnel, cavern, mineshaft, lava-tube, ice-grotto |
| `-voxel-size metres` | `0.4` | Marching Cubes voxel resolution in metres (0.1-2.0) |
| `-width metres` | `5` | nominal passage width in metres (2-40) |

## kiln socket

Inspect, add, remove, auto-place and validate attachment socket empty nodes in a GLB model.

```sh
kiln socket [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add name[:parent][:x,y,z[:rx,ry,rz]]` |  | insert or update a named socket empty node as name\[:parent\]\[:x,y,z\[:rx,ry,rz\]\] (positions in metres, rotations in XYZ degrees); repeatable |
| `-auto preset` |  | auto-place standard game-engine hardpoints for preset: character, weapon, vehicle, prop |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list all empty/socket nodes with their parent bone/node, local TRS and world position/forward/up vectors |
| `-manifest file` |  | export an engine-ready JSON socket manifest to file |
| `-o .glb` |  | output .glb \`file\` (default out/\<name>-sockets.glb when modifying sockets) |
| `-remove name` |  | remove the named socket empty node name; repeatable |
| `-validate` |  | validate socket empty nodes for duplicate names, non-unit scale, non-normalized rotation and unreachable nodes |

## kiln interact

Find where a character sits, leans, grabs and climbs on a prop and write them as socket anchors with JSON and engine sidecars or NSGo Game smart object slots.

```sh
kiln interact [flags] <prop.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine engines` |  | engines, separated by commas, to write \<model>.interact.\<engine>.json sidecars for in their axes and units: unity, unreal (with a script that adds the anchors as static mesh sockets), godot, or nsgo for an NSGo Game prefab scene \<model>.interact.scene.yaml with a smart\_object slot per anchor |
| `-height metres` | `1.8` | character height in metres the anchors are checked against; seat, hip, reach and clearance heights scale with it |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o model.glb` |  | output model.glb (default out/\<name>-interact.glb), with \<name>.interact.json beside it |
| `-out-dir directory` |  | directory for the engine sidecars (default: the output model's directory) |

## kiln instancer

Batch repeated scene prototypes or procedural scatter points into GPU instanced draw batches, binary instance buffers, and EXT\_mesh\_gpu\_instancing GLB.

```sh
kiln instancer [flags] [scene.yaml|model.glb]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-area W,D` | `20,20` | procedural XZ scatter area W,D in metres centered at the origin |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bin` |  | pack instance transforms into little-endian float32 instances.bin referenced by instances.json |
| `-cell-size length` | `16` | 2D (XZ) spatial cell edge length in metres (0 disables spatial subdivision) |
| `-cluster clusters` |  | number of spatial clusters for procedural scatter instancing (0 for uniform) |
| `-count N` | `100` | target instance count N for procedural scatter instancing |
| `-gltf .glb` |  | output .glb file using the EXT\_mesh\_gpu\_instancing extension |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `trs` | instance transform layout: trs (10 float32s) or mat4 (16 float32s column-major) |
| `-min-dist metres` |  | Poisson-disk minimum spacing in metres between procedural instances |
| `-o .json` |  | output manifest .json file (excludes -out-dir) |
| `-out-dir directory` |  | output directory for instances.json and optional instances.bin (default out/\<name>-instances) |
| `-prototype file` |  | prototype mesh file (.glb, .gltf, .obj, .stl, \*.cad.yaml, \*.sculpt.yaml) for procedural scatter instancing |
| `-scale-range min,max` | `1,1` | uniform random scale min,max (e.g. 0.8,1.3) |
| `-seed seed` | `1` | deterministic PRNG seed for procedural scatter instancing |
| `-yaw-random` |  | apply random yaw rotation (0-360 deg) around +Y to procedural instances |

## kiln foliage

Bake foliage wind vertex colors (COLOR\_0), leaf island pivots (TEXCOORD\_1) and spherical canopy normals.

```sh
kiln foliage [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bake-pivot` |  | encode each connected leaf island's pivot position into TEXCOORD\_1 |
| `-bend-power p` | `1` | radial trunk-to-tip branch bend exponent p for COLOR\_0.G (G = r^p) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-blend factor` | `0.75` | blend weight factor (0-1) for -spherical-normals |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-foliage.glb) |
| `-pivot-mode mode` | `xz` | TEXCOORD\_1 pivot encoding mode: xz (normalized local XZ) or height-radius |
| `-pivot-painter` |  | write Pivot Painter 2 textures (\<out>-pivot-pos.exr, \<out>-xvector.exr) for the trunk/branch/leaf hierarchy and each vertex's element texel in TEXCOORD\_1; .glb only |
| `-seed seed` |  | deterministic seed for per-island phase offsets in COLOR\_0.B |
| `-spherical-normals` |  | blend vertex normals toward outward radial normals from the canopy center |
| `-sway-power p` | `2` | vertical root-to-canopy sway exponent p for COLOR\_0.R (R = h^p) |

## kiln hitbox

Generate combat hurtbox/hitbox capsule, sphere and OBB volumes for characters, weapons and props.

```sh
kiln hitbox [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mesh .glb` |  | optional translucent color-coded debug visualization .glb \`file\` (red=critical/hitbox, green=torso, yellow=limbs) |
| `-o file` |  | output combat hitbox manifest JSON file (e.g. hitboxes.json) |
| `-padding metres` |  | uniform inflate/deflate margin in metres |
| `-preset preset` | `humanoid` | combat volume preset: humanoid (rigged bones or anatomical fallback), weapon (blade/head sweep + impact box excluding grip) or prop (tight OBB/capsule) |

## kiln cable

Generate procedural hanging catenary cables, powerlines, chains, ropes, pipes and bunting.

```sh
kiln cable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchors x,y,z` | `0,4,0;8,4,0` | semicolon-separated x,y,z anchor points for one or more spans |
| `-count N` | `1` | parallel bundled strand count N (1-16) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `0.025` | wire, rope, pipe or chain cross-section radius in metres |
| `-sag metres` | `0.8` | catenary mid-span droop in metres (0 for taut) |
| `-seed seed` | `1` | deterministic RNG seed for bundle phase variations |
| `-segments N` | `32` | catenary subdivision segments N per span (2-512) |
| `-style style` | `cable` | cable style: cable, powerline, chain, rope, pipe, or bunting |
| `-wind metres` |  | lateral wind sway displacement at mid-span in metres |

## kiln biome

Compose a complete procedural game biome level (.scene.yaml + GLB asset bundle).

```sh
kiln biome [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome preset` | `alpine` | biome preset: alpine, desert, swamp, volcanic, coastal, ruins |
| `-density multiplier` | `1` | prop and foliage placement density multiplier (0.1-4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` | `./biome` | output directory for biome.scene.yaml, biome.json and GLB assets |
| `-seed seed` | `42` | deterministic RNG seed |
| `-size metres` | `64` | terrain extent in metres (16-512) |

## kiln minimap

Bake an orthographic top-down game minimap, elevation contour map, walkable mask and world-to-pixel HUD metadata.

```sh
kiln minimap [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-contour-interval metres` | `1` | elevation spacing between iso-contour lines in metres for topo style (0 auto-scales) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-meta file` |  | optional world-to-pixel and pixel-to-world affine transform metadata JSON file |
| `-o file` |  | output styled minimap PNG file (default out/\<name>-minimap.png when no other output is set) |
| `-padding float` | `0.05` | fractional margin on each side of the framed level (0-0.45) |
| `-size pixels` | `512` | square output width and height in pixels (16-4096) |
| `-style style` | `tactical` | minimap visual style: tactical, topo, radar or height |
| `-walkable-mask file` |  | optional binary walkable floor vs impassable wall/void mask PNG file |

## kiln heatmap

Draw playtest heatmaps of death, idle or pickup events from a CSV or JSON Lines log over a level's minimap, with per-type layers, session paths and a JSON list of the hotspots.

```sh
kiln heatmap [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml|minimap.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-axes axes` | `x,y,z` | source axes giving Kiln's X, Y and Z, each x, y or z with an optional sign; x,z,-y reads a right-handed Z-up export such as Blender's |
| `-cell metres` |  | bin events into square cells of this size in metres, aligned to the minimap's origin, instead of the Gaussian kernel |
| `-events file` |  | playtest event log file, CSV with a header or JSON Lines, with x, y, z and optional type, session and t per row (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers string` | `combined` | combined draws every type on one image with a hue each, per-type writes one image per type |
| `-legend` | `true` | add a legend strip below the map; the map's pixels keep the minimap's coordinates either way |
| `-meta file` |  | the minimap's world-to-pixel metadata JSON file from kiln minimap -meta, required when the input is a minimap image |
| `-normalize string` | `per-type` | colour scale: per-type scales each type by its own peak, global by the peak of all types |
| `-o file` |  | output PNG file (default out/\<name>-heatmap.png); with -layers per-type each type writes \<file stem>-\<type>.png |
| `-padding float` | `0.05` | minimap margin when the input is a level, as kiln minimap -padding |
| `-paths` |  | draw each session's trajectory through its events in t order, from every row with a session and a t |
| `-radius metres` |  | Gaussian kernel standard deviation in metres (0 picks 1/64 of the map's width) |
| `-ramp ramps` |  | comma-separated texgradientmap ramps given to the types in turn: thermal, fire, ice, toxic, gold, sunset, terrain (default thermal for one type, else fire,ice,toxic,gold,sunset,thermal) |
| `-scale factor` | `1` | multiply event positions by this factor after -axes, such as 0.01 for centimetres |
| `-size pixels` | `512` | minimap width and height in pixels when the input is a level, as kiln minimap -size |
| `-style style` | `tactical` | minimap style when the input is a level, as kiln minimap -style |
| `-summary file` |  | write the hotspot summary JSON to file |
| `-top int` | `10` | hotspots listed per type |
| `-type types` |  | comma-separated event types to draw, in legend order (default every type, sorted) |

## kiln fantasymap

Generate an illustrated fantasy world map, as Azgaar's Fantasy Map Generator and Wonderdraft do: continents from kiln terrain's generators or a heightmap, rivers draining to the sea, biomes, kingdoms with dashed borders and named settlements, drawn as parchment, atlas or ink with coastline ripples, mountain and tree glyphs, a compass rose and a scale bar, with the kingdoms, settlements and rivers as JSON and optional data layers and an NSGo Game worldmap file.

```sh
kiln fantasymap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-from file` |  | heightmap file to draw instead of generating one: a 8- or 16-bit PNG, such as kiln terrain's, or an elevation grid kiln terrain -heightmap reads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kingdoms number` | `6` | number of kingdoms, each grown from a capital (1..24) |
| `-layers dir` |  | dir to also write land.png, biome.png, region.png (16-bit kingdom ID + 1), height.png and labels.png aligned with the map |
| `-o file` | `fantasymap.png` | output PNG file |
| `-sea share` | `0.55` | share of the map under water, which sets the sea level |
| `-seed seed` | `1` | random seed; the same flags and seed write the same bytes |
| `-size WxH` | `1536x1024` | image size WxH in pixels; with -from and no -size, the heightmap's aspect at 1536 pixels across its longer side |
| `-style style` | `parchment` | drawing style: parchment, atlas, ink |
| `-towns number` | `24` | number of towns and villages besides the capitals (0..400) |
| `-worldmap file` |  | also write the settlements as an NSGo Game worldmap YAML file: one room and marker per settlement |

## kiln trimpack

Generate horizontally tileable procedural PBR trim-sheet maps and UV band manifest for kiln trim.

```sh
kiln trimpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bit-depth N` | `16` | height.png bit depth N: 8 or 16 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-strength multiplier` | `3` | tangent-space normal slope multiplier (> 0) |
| `-out-dir directory` |  | output directory for albedo.png, normal.png, orm.png, height.png and trimsheet.json (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `1024` | square texture resolution in pixels (64-4096) |
| `-style style` | `scifi` | trim-sheet preset style: scifi, medieval, industrial, wood |
| `-width meters` | `1` | world-space U=1 width in meters recorded in trimsheet.json for kiln trim (> 0) |

## kiln stairs

Generate procedural game stairs, spiral staircases, ramps, ladders and landings.

```sh
kiln stairs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bottom-landing metres` |  | optional bottom landing depth in metres |
| `-collision .glb` |  | optional output .glb path for simplified smooth-slope collision proxy mesh |
| `-height metres` | `3` | total floor-to-floor rise in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | horizontal run length in metres for ramps (0 uses ~12 degree accessible slope) |
| `-o .glb` |  | output .glb file |
| `-radius radius` | `1.5` | outer radius in metres for spiral stairs |
| `-railing-height metres` | `1` | handrail height above tread or landing surface in metres |
| `-railings mode` | `both` | railing placement mode: both, left, right, or none |
| `-step-depth metres` | `0.28` | tread run depth in metres |
| `-step-height metres` | `0.18` | maximum riser height in metres for character-controller step-up compliance |
| `-style style` | `stone` | material style: stone, wood, metal, scifi, or concrete |
| `-tilt degrees` |  | tilt angle from vertical in degrees for ladders (0-25) |
| `-top-landing metres` |  | optional top landing depth in metres |
| `-turn direction` | `right` | turn direction for l-shaped, u-shaped, and spiral stairs: left or right |
| `-turns revolutions` | `1` | number of full 360-degree revolutions for spiral stairs |
| `-type type` | `straight` | traversal type: straight, l-shaped, u-shaped, spiral, ramp, or ladder |
| `-width metres` | `1.5` | flight, ramp, or ladder width in metres (0.55m default for ladders unless set) |

## kiln armor

Generate socket-aligned modular RPG armor and equipment pieces.

```sh
kiln armor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material style` | `steel` | PBR material style: iron, steel, gold, obsidian, leather, or scifi-composite |
| `-o .glb` |  | output .glb file (required) |
| `-ornate level` | `0.5` | ornateness level in \[0, 1\] controlling crests, trim, and rivets |
| `-piece piece` | `helmet` | armor piece: helmet, pauldron, chestplate, gauntlet, greaves, shield, cape, or backpack |
| `-scale factor` | `1` | uniform scale factor applied to the armor piece |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-side side` |  | attachment side: left, right, or pair for paired pieces (pauldron, gauntlet, greaves) and left or right for shield; defaults to left for sided pieces |

## kiln spline

Extrude architectural and terrain cross-section profiles along a 3D Catmull-Rom spline.

```sh
kiln spline [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank degrees` |  | maximum curvature-based roll banking in degrees |
| `-cap` | `true` | add flat UV-mapped start and end caps when open |
| `-closed` |  | close the spline into a seamless loop without end caps |
| `-height metres` |  | cross-section height in metres (0 uses profile default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z Catmull-Rom spline control points (required) |
| `-profile profile` | `curb` | cross-section profile: curb, guardrail, track, pipe, trench, arch-tunnel, molding, custom |
| `-profile-points x,y` |  | semicolon-separated 2D x,y cross-section points for -profile custom |
| `-subdiv N` | `16` | Catmull-Rom samples N per control-point span |
| `-uv-scale scale` | `1` | world-meter arc-length UV tiling scale |
| `-width metres` |  | cross-section width in metres (0 uses profile default) |

## kiln destruct

Generate a game-ready destructible prop kit (intact.glb, COM-centered Voronoi fractured.glb and destruct.json).

```sh
kiln destruct [flags] <prop.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchor spec` |  | static chunks as spec: ground (touching the plane under the prop), y\<h (reaching below height h) or node=\<name> (overlapping a node of the input); children inherit it |
| `-bond-strength force` | `auto` | bond break force: auto (the preset's breakThreshold x 10 kPa per square metre of shared face) or a fixed force in newtons |
| `-chunks N` | `12` | number of Voronoi fracture chunks N (>= 1) |
| `-connectivity` |  | record each chunk's neighbours at its level by shared cut-face area, with the bond's area, centroid and strength |
| `-damage-thresholds thresholds` |  | per-level damage thresholds d1,d2,... for Unreal's Geometry Collection |
| `-explode-preview metres` |  | optional outward exploded-view spacing in metres (>= 0) for inspection |
| `-export engines` |  | write import files for the engines unreal, unity, godot, nsgo (comma-separated) |
| `-impact x,y,z` |  | optional impact point x,y,z in metres to cluster finer shards and orient explosion directions |
| `-inner-color #rrggbb` |  | optional sRGB hex #rrggbb color for interior cut faces (defaults to material preset) |
| `-inner-roughness float` |  | optional PBR roughness in \[0, 1\] for interior cut faces (defaults to material preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level-pieces pieces` |  | Voronoi pieces per level n1,n2,... (default -chunks for level 1, 4 below it) |
| `-levels N` |  | fracture hierarchy depth N in \[1, 4\]: each level fractures every chunk of the level above, recording level and parent per chunk |
| `-material preset` | `wood` | material physics preset: wood, stone, glass, metal, ceramic, concrete |
| `-out-dir directory` |  | output directory for intact.glb, fractured.glb and destruct.json (default out/\<name>-destruct) |
| `-radial-bias float` | `0.7` | clustering strength in \[0, 1\] concentrating finer shards near -impact |
| `-seed seed` | `1` | deterministic RNG seed for Voronoi chunk placement |

## kiln damage

Make progressive damage stages of a model (dents, scorch and crack decals, missing pieces) with a health swap manifest and engine sidecars.

```sh
kiln damage [flags] <prop.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chunks N` | `12` | Voronoi cells N of the partial fracture |
| `-decal-size metres` | `auto` | decal width: auto (25% of the bounds' diagonal) or metres |
| `-decal-styles styles` | `scorch,crack` | texdamage styles the decals cycle through: bullet, scorch, crack, slash, splatter |
| `-decals N` | `8` | scorch and crack decals on the last stage N in \[0, 64\]; earlier stages carry a share |
| `-dent metres` | `auto` | dent depth on the last stage: auto (1.2% of the bounds' diagonal) or metres (0 for none) |
| `-dent-freq frequency` |  | spatial frequency of the dent noise (default 3 over the bounds' diagonal) |
| `-export engines` |  | write swap sidecars for the engines unity, unreal, godot (comma-separated) |
| `-holes string` | `cap` | finish the holes of missing pieces: cap (close with cut faces) or keep (leave open) |
| `-impact x,y,z` |  | point x,y,z damage spreads from (default a seeded point on the upper surface) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `wood` | destruct preset for the cut faces and the debris mass: wood, stone, glass, metal, ceramic, concrete |
| `-missing share` | `0.25` | share in \[0, 1) of the cells gone on the last stage; 0 keeps every piece |
| `-missing-from stage` |  | first stage index with missing pieces (default the last two stages) |
| `-names names` |  | stage names n1,n2,... naming each stage's .glb (default intact,scuffed,damaged,wrecked for 4 stages) |
| `-out-dir directory` |  | output directory (default out/\<name>-damage) |
| `-seed seed` | `1` | deterministic seed for decals, impact point, fracture and noise |
| `-stages N` | `4` | number of stages N in \[2, 16\], intact first |
| `-tex-size size` | `1024` | stamped base color texture size in \[16, 4096\] |
| `-thresholds h1,h2,...` |  | health h1,h2,... in \[0, 1\] at or below which each stage shows, falling strictly from 1 (default evenly spaced) |

## kiln crowd

Generate deterministic NPC and prop crowd variants with material/palette shifts, grounded proportion jitter, optional node toggling and a shared-rig crowd.json manifest.

```sh
kiln crowd [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count N` | `8` | number N of deterministic variants to generate (>= 1) |
| `-height-range min,max` | `0.92,1.08` | uniform height scale min,max (feet stay grounded at y=0) |
| `-hue-jitter degrees` | `18` | max +/- HSV hue shift in degrees (0-180) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-materials names` |  | comma-separated material names or globs to keep untouched (such as "skin,eyes") |
| `-metal-jitter delta` | `0.05` | max +/- PBR metallic delta (0-1) |
| `-optional-chance p` | `0.5` | probability p (0-1) that each matched optional node subtree is kept |
| `-optional-nodes names` |  | comma-separated optional node names or globs to toggle per variant (such as "hat,cape,backpack") |
| `-out-dir directory` |  | output directory for variant\_000.glb.. and crowd.json (default out/\<name>-crowd) |
| `-palette palette` |  | named faction palette (medieval\|scifi\|cyberpunk\|military\|civilian\|autumn\|desert) |
| `-rough-jitter delta` | `0.1` | max +/- PBR roughness delta (0-1) |
| `-sat-jitter delta` | `0.12` | max +/- HSV saturation delta (0-1) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-val-jitter delta` | `0.12` | max +/- HSV value delta (0-1) |
| `-width-range min,max` | `0.94,1.06` | width/bulk XZ scale min,max |

## kiln lightbake

Bake direct directional sun shadows and hemisphere sky/ground AO lightmap textures onto UV2.

```sh
kiln lightbake [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao file` |  | optional standalone grayscale ambient occlusion PNG file |
| `-ao-radius units` |  | maximum AO ray distance in units (0 auto-computes 50% of scene bounding-box diagonal) |
| `-ao-samples N` | `32` | cosine-weighted hemisphere AO/sky ray samples per texel N (0..256; 0 disables AO/hemisphere bounce) |
| `-auto-uv2` |  | generate non-overlapping UV2 (TEXCOORD\_1) lightmap charts before baking |
| `-dilate pixels` | `4` | UV chart edge dilation radius in pixels (0..64) |
| `-direct file` |  | optional standalone direct sun shadow map PNG file |
| `-fix-leaks` |  | move the samples of texels inside geometry out to the nearest outside face, or fill them from valid neighbours (implies -leaks) |
| `-glb file` |  | also write the model with its UV2 (TEXCOORD\_1) set and the lightmap embedded on every material as MOZ\_lightmap to GLB file |
| `-ground-color #rrggbb` | `#3b352e` | lower hemisphere ground bounce sRGB color #rrggbb |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leak-distance units` |  | ray length in world units within which a back face makes a texel's sample inside geometry (0 picks 10% of the scene diagonal) |
| `-leak-overlay file` |  | write the lightmap with each texel's leak finding drawn over it to PNG file (implies -leaks) |
| `-leaks` |  | report texels sampling inside geometry, texels straddling occluders, overlapping charts and under-sampled charts |
| `-linear` |  | write linear HDR-clamped RGB instead of sRGB-encoded PNG |
| `-o file` |  | output lightmap PNG file (default out/\<name>-lightmap.png) |
| `-samples N` | `16` | jittered shadow ray samples per texel N (1..256) |
| `-seed seed` | `1` | deterministic RNG seed for shadow and hemisphere sampling |
| `-size pixels` | `512` | square lightmap resolution in pixels (16..4096) |
| `-sky-color #rrggbb` | `#8eb4e6` | upper hemisphere sky sRGB color #rrggbb |
| `-stitch-seams` |  | blend the texels along UV seams of smooth surfaces so both sides light alike, then dilate the gutters again |
| `-sun-angle degrees` | `2` | sun disc angular radius in degrees for soft shadow penumbras (0..45) |
| `-sun-color #rrggbb` | `#fff6e5` | direct sun light sRGB color #rrggbb |
| `-sun-dir x,y,z` | `0.4,0.85,0.35` | world-space direction vector pointing toward the sun x,y,z |
| `-sun-intensity scale` | `1.2` | direct directional sun intensity scale (>= 0) |
| `-texels-per-unit N` |  | target lightmap texel density N for the under-sampled chart check (0 uses the area-weighted median of the charts) |

## kiln portal

Generate a conservative occlusion culling proxy mesh, room visibility cells, doorway portals and a PVS matrix.

```sh
kiln portal [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` | `0.5` | voxelization cell edge size in metres |
| `-debug-mesh .glb` |  | export translucent color-coded room AABBs and glowing portal quads .glb \`file\` |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-portal-width metres` | `4` | maximum doorway/portal opening width in metres |
| `-min-portal-width metres` | `0.6` | minimum doorway/portal opening width in metres |
| `-o file` |  | output room zones, doorway portals and PVS matrix JSON file |
| `-occluder .glb` |  | export greedy-meshed conservative occluder proxy .glb \`file\` |
| `-shrink metres` | `0.05` | conservative inward erosion margin for the occluder proxy in metres |

## kiln occluder

Fit a conservative occluder inside each large object: an inscribed box, a clipped inner hull or a voxel mesh.

```sh
kiln occluder [flags] <model.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` |  | voxel edge in metres for box and voxel modes (0 uses 1/32 of the object's largest side for box and 1/16 for voxel) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-size metres` | `2` | largest extent in metres below which an object gets no occluder |
| `-mode shape` | `box` | occluder shape: box (largest box inside the object, in its own axes), inner-hull (convex hull shrunk inward and cut back to the inside) or voxel (greedy-meshed interior voxels) |
| `-o path` |  | for a model, the path of the .glb written with the occluder as a child node; for a scene, the directory of the per-object occluder .glb files of inner-hull and voxel modes |
| `-shrink metres` | `0.05` | clearance in metres kept between the occluder and the object's surface |
| `-write-scene` |  | declare each occluder in the scene file: occluder {mode: box} on the object, or a child \<id>\_occluder drawing its -o model with occluder {mode: model} |

## kiln waterbody

Generate procedural game river, waterfall or pond mesh with flow and foam data.

```sh
kiln waterbody [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank-width metres` | `1.2` | river bank width per side in metres for -with-bed (>= 0) |
| `-depth metres` | `1.5` | water channel, pool or pond depth in metres (> 0) |
| `-drop-curve ratio` | `0.35` | waterfall forward plunge throw ratio ratio in (0, 4\] |
| `-flowmap .png` |  | optional output top-down 2D RG flowmap + B foam .png texture |
| `-height metres` | `8` | waterfall drop height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required unless -flowmap is set), with the shader mask (R foam, G depth, B flow speed, A edge fade) in the \_WATER\_MASK VEC4 attribute instead of COLOR\_0 |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z or 2D \`x,z\` spline points for river (optional; defaults to a meandering river) |
| `-pool-radius metres` |  | waterfall splash pool radius in metres (0 auto-scales from width) |
| `-radius metres` | `8` | pond radius in metres (> 0) |
| `-roughness [0,1]` | `0.35` | pond shoreline irregularity in \[0,1\] |
| `-seed seed` |  | deterministic integer seed for shoreline noise and ripples |
| `-subdiv N` | `32` | mesh subdivision resolution N (4-256) |
| `-type type` | `river` | waterbody type: river, waterfall, pond |
| `-width metres` | `4` | river or waterfall surface width in metres (> 0) |
| `-with-bed` |  | include sunken riverbed/bank channel or shoreline basin mesh |

## kiln clothbake

Bake deterministic wind-cloth simulation into morph-target animation GLB, Vertex Animation Texture (VAT) bundle or Alembic geometry cache.

```sh
kiln clothbake [flags] <cloth.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damping damping` | `0.04` | per-frame velocity damping in \[0, 0.99\] |
| `-format format` | `morph` | export format: morph, vat, or abc, an Alembic geometry cache sampled from the morph bake's clip at -fps |
| `-fps fps` | `24` | simulation and playback fps (1-120) |
| `-frames frames` | `24` | captured animation frames (2-600) |
| `-gravity gravity` | `-9.81` | vertical gravity acceleration in m/s^2 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | cross-fade tail frames smoothly into frame 0 for a seamless cycle |
| `-o file` |  | output file: the .glb -format morph writes (required unless -out-dir is set), or the .abc -format abc writes (required) |
| `-out-dir directory` |  | output directory for -format vat bundle (vat\_pos.png, vat\_norm.png, clothbake.json and base .glb) |
| `-pin mode` | `auto` | vertex pinning mode: auto, vcolor, top, bottom, left, right, corners (auto uses COLOR\_0.R==0 pins when present, else top) |
| `-seed seed` |  | deterministic integer seed for wind turbulence |
| `-stiffness stiffness` | `0.9` | PBD constraint stiffness in \[0, 1\] |
| `-turbulence turbulence` | `0.3` | Perlin wind turbulence intensity (>= 0) |
| `-warmup frames` | `24` | pre-capture settle frames (0-600) |
| `-wind vx,vy,vz` | `2,0,0` | wind velocity vector vx,vy,vz in m/s |

## kiln clothmask

Derive engine cloth masks (MaxDistance from anchor joints, backstop against a body) as vertex attributes, with a Unity and Unreal sidecar, for runtime cloth.

```sh
kiln clothmask [flags] <garment.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchor-joints joints` |  | comma-separated joints (such as Spine2,Hips) whose vertices are pinned: MaxDistance 0 where their summed skin weight reaches 0.5 |
| `-backstop model` |  | body model (a closed mesh at rest) for the backstop channel and -pin-below |
| `-backstop-offset metres` | `0.01` | metres the backstop keeps the cloth off the body |
| `-engine engine` | `both` | engine the -sidecar describes: unity, unreal or both |
| `-falloff curve` | `linear` | curve of the rise from the pinned region: linear or smooth |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` | `0.15` | MaxDistance metres at the vertex farthest along the garment from the pinned region |
| `-o .glb` |  | output .glb file (default out/\<name>-clothmask.glb) |
| `-out-attr attribute` | `_CLOTH_MAXDIST` | underscore-prefixed vertex attribute for the MaxDistance mask |
| `-pack-vcolor channels` |  | also pack masks into COLOR\_0 channels, such as r=maxdist,g=backstop, divided by -max-dist and clamped to \[0, 1\] |
| `-pin-below metres` | `0.02` | with -backstop, also pin vertices within metres of the body or inside it |
| `-sidecar .json` |  | write the per-engine mask description to this .json file (and, for Unreal, an editor script beside it) |

## kiln sign

Generate procedural game signage, banners, billboards and wayfinding props.

```sh
kiln sign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #rrggbb` |  | display background sRGB #rrggbb color (default per sign type) |
| `-depth-layer layer` |  | write the sign\_display material's glTF extras.depthLayer, the coplanar draw layer (-16 to 16) NSGo Game draws the display face on over the board's 0, beside its few-millimetre lift (0 writes none) |
| `-emissive strength` |  | emissive strength for the sign display face (neon-sign and holo-kiosk default to 2.0 when unset) |
| `-engine engine` |  | also write the sign for an engine: nsgo writes \<stem>.scene.yaml beside -o, an NSGo Game prefab drawing the .glb with a blank display face and the -text as a label3d child on each face, centred on the box the text would be baked in, its size fitted to that box, and in -fg-color through the object's selfModulate, so a game can change or translate it |
| `-fg-color #rrggbb` |  | display foreground/text sRGB #rrggbb color (default per sign type) |
| `-font file` |  | with -engine nsgo, the .ttf, .otf, or SDF .json or .fnt font file inside the NSGo Game project that the label3d draws in (default Go Regular) |
| `-height height` |  | sign display height in meters (0 uses sign-type default) |
| `-icon icon` | `none` | emblem icon: none, arrow-left, arrow-right, arrow-up, skull, sword, shield, potion, star, or hazard |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-text text` |  | display text rendered onto the sign face (with -engine nsgo, drawn over it as a label3d) |
| `-type type` | `road-sign` | sign type: road-sign, tavern-sign, neon-sign, war-banner, notice-board, holo-kiosk, or milestone |
| `-width width` |  | sign display width in meters (0 uses sign-type default) |

## kiln localize

Bake localized variants of a sign or text-bearing texture from CSV, gettext or XLIFF string tables.

```sh
kiln localize [flags] <file.localize.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a11y` |  | check each baked variant's text for readability: WCAG 1.4.3 contrast against the pixels under the glyphs (4.5:1, or 3:1 for large text), the same contrast under simulated protanopia, deuteranopia and tritanopia, and the x-height (cap height without lowercase) against -a11y-min-px; findings are errors |
| `-a11y-heatmap` |  | with -a11y, also write \<locale>/\<name>.a11y.png: the texture in grey with each run red for low contrast, orange for low contrast under a colour vision deficiency, purple when too small and green when readable |
| `-a11y-min-px pixels` | `9` | with -a11y, smallest x-height or cap height in display pixels; the default is half of Xbox Accessibility Guideline 101's 18 px text body height at 1080p on PC |
| `-a11y-scale pixels` | `1` | with -a11y, display pixels one texture pixel covers where the text is seen, for the size and large-text measures |
| `-font file` |  | primary font file, or an embedded Go font (regular, bold, italic, bolditalic, mono, monobold), replacing the recipe's |
| `-font-chars characters` | ` 0123456789` | with -font-sidecar, characters added to the strings' own, such as digits a game formats into placeholders |
| `-font-fallback file` |  | fallback font file for runes the fonts before it lack, after the recipe's; repeatable |
| `-font-padding pixels` |  | with -font-sidecar, transparent gap in pixels around each glyph to write into the sidecar (default keep the sidecar's or the font target's) |
| `-font-sidecar font` |  | point the NSGo Game import sidecar of the game's .ttf or .otf font (\<font>.import.yaml) at \<font>.chars.txt, written beside it with every character the string tables use in the locales baked, or in the comma-separated locales after \<font>=, so the game's build bakes only those glyphs; the sidecar keeps its other keys; repeatable |
| `-font-size pixels` |  | with -font-sidecar, glyph size in pixels to write into the sidecar, 1 to 2048 (default keep the sidecar's or the font target's) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-locales locales` |  | comma-separated locales to bake, replacing the recipe's (default every locale of the tables) |
| `-manifest` |  | also write NSGo Game's localized asset manifest, \<dir>/assets.yaml or the file -manifest=\<file> names: each baked texture and model under its logical name, its path without the locale folder, mapped to its file per locale, plus a reload group named after the recipe; an existing file is merged, keeping what Kiln did not write |
| `-manifest-base locale` |  | with -manifest, base locale the others fall back to (default the manifest's base\_locale, else the first locale baked) |
| `-manifest-dir directory` |  | with -manifest, also list the files under directory that sit in a folder named after a locale, such as vo/\<locale>/intro.wav as vo/intro.wav, in a reload group named after the directory; repeatable |
| `-manifest-root directory` |  | with -manifest, directory the manifest's names and paths are relative to, the root of the files the game reads (default the manifest's directory) |
| `-o directory` |  | output directory: \<locale>/\<name>.png (and .glb for a sign) and localize.json (required) |
| `-overflow rule` |  | rule for every box whose text does not fit: fail or warn, replacing the recipe's |
| `-pseudo mode` |  | pseudo-localize the source strings into one more locale, written as a string table beside the manifest and baked to check overflow and glyphs before translation: mode accented or rtl (accented letters, padding and brackets; rtl also overrides every word right to left) |
| `-pseudo-expand ratio` | `0.35` | ratio a long -pseudo string grows by before its brackets; strings of 70 runes or fewer grow more, up to 3 times it at 10 or fewer; 0 adds only the brackets |
| `-pseudo-from locale` |  | source locale -pseudo rewrites (default the first locale of the string tables) |
| `-pseudo-locale locale` |  | locale of the -pseudo strings (default qps-ploc, or qps-plocm for rtl) |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-spec` |  | print the \*.localize.yaml language reference and exit |
| `-strings file` |  | string table file (.csv, .po, .xlf or .xliff) merged after the recipe's; repeatable |

## kiln emitter

Generate game particle emitter definitions, baked preview VFX meshes and Godot, Unity and NSGo Game particle systems.

```sh
kiln emitter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count count` |  | maximum live particle count (> 0; 0 uses preset default) |
| `-engine engines` |  | comma-separated engines to write the emitter for beside -o: godot (\<stem>.particles.tscn, a GPUParticles3D with its ParticleProcessMaterial), unity (\<stem>.particles.unity.json and the editor script \<stem>.particles.unity.cs, which builds a ParticleSystem prefab) or nsgo (\<stem>.particles3d.yaml, NSGo Game's particles3d file) |
| `-gravity gravity` |  | vertical gravity acceleration in m/s^2 (negative falls, positive rises; defaults to preset gravity) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lifetime lifetime` |  | mean particle lifetime in seconds (> 0; 0 uses preset default) |
| `-mesh .glb` |  | optional output baked particle cloud preview .glb file |
| `-name name` |  | emitter definition and preview node name (defaults to emitter\_\<preset>) |
| `-o .json` |  | output engine-neutral particle emitter .json file (required) |
| `-preset preset` | `sparks` | VFX emitter preset: sparks, fire, smoke, rain, snow, magic-aura, muzzle-flash, portal-vortex |
| `-rate rate` |  | continuous emission rate in particles/sec (>= 0; defaults to preset rate) |
| `-scale scale` | `1` | spatial and particle size scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic integer PRNG seed |
| `-shape shape` |  | optional emitter shape override: point, cone, sphere, ring, box |
| `-speed speed` |  | mean initial launch speed in metres/sec (>= 0; defaults to preset speed) |
| `-spread spread` |  | emission cone spread angle in degrees in \[0, 360\] (defaults to preset spread) |
| `-time seconds` |  | snapshot simulation time in seconds (>= 0; defaults to preset-calibrated peak time) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o file name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity settings and editor script into this .unitypackage file |

## kiln retargetmap

Detect humanoid skeleton naming conventions, rename rigs across engines (Mixamo, Unreal, Unity, Rigify, VRM) and build source-to-target retarget maps.

```sh
kiln retargetmap [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-ik-bones` |  | with -to unreal, add the mannequin's unskinned IK bones under the skeleton root (ik\_foot\_root > ik\_foot\_l, ik\_foot\_r; ik\_hand\_root > ik\_hand\_gun > ik\_hand\_l, ik\_hand\_r), inserting a root joint above the hips when there is none, and bake their tracks to follow the feet and hands, ik\_hand\_gun the right hand, in every clip |
| `-bonemap file` |  | write the model's humanoid roles as an NSGo Game bone map file (.bonemap.yaml), which a cutscene's sourceBoneMap and boneMap name to retarget a gltfClip between skeletons: the renamed model's with -to, else the input's |
| `-inspect` |  | detect the skeleton's naming convention and map its joints to the 22 canonical humanoid slots and optional fingers (default when neither -to nor -target is given) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map file` |  | write the canonical bone map or source-to-target pair map JSON to file |
| `-o file` |  | output file (.glb) for -to rename (default \<stem>.\<convention>.glb) |
| `-target file` |  | target rigged model file (.glb, .gltf, .fbx, .usda, .usdz, .dae, ...) to compute a direct source-to-target retarget pair map and bone-length scale ratios |
| `-to convention` |  | rename mapped skeleton joints to target engine convention: mixamo, unreal, unity, rigify or vrm |

## kiln lighting

Build a calibrated studio light rig and exposure report for a GLB asset or scene YAML.

```sh
kiln lighting [flags] [model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map | scene.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-azimuth degrees` |  | rotate the entire light rig around the subject in degrees |
| `-contrast ratio` |  | key:fill contrast ratio (e.g. 2.0, 4.0, 8.0; 0 uses the style default) |
| `-elevation degrees` |  | offset light elevation angles in degrees |
| `-fill-kelvin Kelvin` | `7500` | fill light color temperature in Kelvin (1000-40000) |
| `-intensity multiplier` | `1` | overall rig intensity multiplier (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key-kelvin Kelvin` | `5600` | key light color temperature in Kelvin (1000-40000) |
| `-list` |  | list available studio light-rig styles and exit |
| `-o file` |  | output scene YAML file (default \<dir>/\<stem>-\<style>.scene.yaml for assets, out/\<stem>-\<style>.scene.yaml for scenes; '-' writes YAML to stdout) |
| `-rim-kelvin Kelvin` | `6500` | rim light color temperature in Kelvin (1000-40000) |
| `-style style` | `three-point` | studio light-rig style: three-point, rembrandt, product, silhouette, outdoor-sun, cyber-dual |

## kiln fur

Groom game fur over a model or scene object: shell layers with alpha-tested strand masks as a .glb, or an NSGo Game strand fur object with the shells as its distant LOD.

```sh
kiln fur [flags] <model.glb|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-budget triangles` | `100000` | triangles the shells may take before warning fur-over-budget |
| `-comb x,y,z` | `0,0,0` | the x,y,z direction the fur is combed in: the tips lean along the surface that way, by its length (up to 2) as a share of -length |
| `-density strands` | `5` | strands per square centimetre |
| `-density-map file` |  | density mask: a PNG or JPEG file sampled at the UVs, or vertex.r, vertex.g, vertex.b or vertex.a for a vertex colour channel; dark thins the strands out |
| `-format format` | `glb` | format: glb for the shells alone, or nsgo for an NSGo Game scene whose object carries strand fur near the camera and the shells beyond -lod-distance |
| `-gravity share` |  | how far the tips bend down -Y, as a share of -length, 0-1 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `0.03` | fur length in metres |
| `-length-map file` |  | length mask file or vertex channel, as -density-map: dark shortens the fur |
| `-length-variation share` | `0.2` | largest random share a strand is shortened by, 0-1 |
| `-lod-distance metres` | `10` | camera distance in metres where -format nsgo switches from strands to shells; 0 writes the strand object alone |
| `-o file` |  | output file: the shell .glb (default out/\<name>-fur.glb), or for -format nsgo a .scene.yaml with the models beside it (default out/\<name>-fur.scene.yaml for a model, \<name>-fur.scene.yaml beside a scene) |
| `-object id` |  | scene object id to groom, for a scene input |
| `-root-color #rrggbb` | `#3b2a1a` | sRGB #rrggbb colour at the roots |
| `-seed seed` | `1` | strand seed |
| `-shells count` | `16` | shell layer count over the base, 8-32 |
| `-tex-size pixels` | `256` | strand mask pixels across, a power of two 64-1024, a strand every 8 |
| `-tip-color #rrggbb` | `#c8a070` | sRGB #rrggbb colour at the tips |
| `-tip-width metres` |  | strand tip width in metres, 0 for pointed tips |
| `-width metres` |  | strand root width in metres (default 0.8 of the distance between strands) |

## kiln furniture

Generate procedural game interior furniture pieces across medieval, modern, scifi, and tavern styles.

```sh
kiln furniture [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `table` | furniture piece: table, chair, bed, bookshelf, desk, cabinet, couch, lamp, or rug |
| `-scale factor` | `1` | uniform scale factor applied to the furniture piece |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval` | visual style: medieval, modern, scifi, or tavern |

## kiln modular

Generate grid-snapped 8-piece modular level kits with snap manifests or validate existing kits.

```sh
kiln modular [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grid metres` | `4` | modular grid cell size in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for the 8-piece .glb kit and kit.json snap manifest |
| `-theme theme` | `scifi` | modular kit theme: scifi, dungeon, industrial, castle, office |
| `-tolerance metres` | `0.01` | maximum allowed grid overhang, pivot offset or height deviation in metres for -validate |
| `-validate directory` |  | validate an existing modular kit directory or .glb file against -grid and -tolerance |
| `-wall-height metres` | `3` | wall and pillar height in metres |

## kiln skinbind

Auto-fit a humanoid or spine skeleton (or copy one from -rig) and bind smooth heat-diffusion or distance skin weights into a skinned .glb.

```sh
kiln skinbind [flags] <model.glb|.gltf|.obj|.stl|.usda|.usdz|.dae>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones N` | `5` | bone count N for -skeleton spine (1-256) |
| `-falloff f` | `2.5` | weight falloff exponent f (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-influences N` | `4` | maximum bone influences per vertex N (1-4) |
| `-method method` | `heat` | skin-weight solver method: heat (Laplacian mesh-graph heat diffusion), distance (smooth inverse-distance envelope) or bone-heat (Blender's automatic weights: heat from the bones each vertex sees, diffused by solving over the cotangent Laplacian; a vertex that sees none takes its nearest bones, counted as noVisibleBone) |
| `-o .glb` |  | output skinned .glb \`file\` (default out/\<name>-skinned.glb) |
| `-rig .glb` |  | copy the skeleton hierarchy from an existing rigged .glb, \`.gltf\`, \`.usda\`, \`.usdz\` or \`.dae\` \`file\` and bind the input mesh to it |
| `-skeleton preset` | `humanoid` | skeleton preset to fit when -rig is unset: humanoid (19-bone humanoid fitted to the mesh bounding box) or spine (multi-bone chain along the mesh's primary axis) |
| `-smooth-iters N` | `6` | Laplacian mesh-graph heat-diffusion passes N (>= 0) |

## kiln shader

Generate stylized NPR shader lookup textures (toon ramps, MatCaps, TAM hatch packs, rim LUTs) and the engine toon shaders that read them.

```sh
kiln shader [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-2d` |  | enable 2D skin/SSS curvature vertical axis on toon-ramp with warm shadow-terminator shift |
| `-bands N` | `3` | toon-ramp cel band count N (2-8) |
| `-engine engines` |  | pack: also write toon shaders that read the pack for the engines godot, unity-urp, unreal, nsgo (comma-separated), each in \<out-dir>/\<engine> |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit-color #rrggbb` | `#f5efe6` | toon-ramp lit hex #rrggbb |
| `-mid-color #rrggbb` | `#8a799e` | toon-ramp midtone hex #rrggbb |
| `-o .png` |  | output .png file for single-texture modes (toon-ramp, matcap, hatch packed tam.png, rim-lut) |
| `-out-dir directory` |  | output directory for pack (toon\_ramp.png, matcap.png, tam.png, rim\_lut.png, shader\_pack.json) or hatch (hatch\_0..3.png + tam.png) |
| `-outline-color #rrggbb` | `#1a1426` | pack: toon shader outline hex #rrggbb (kiln\_outline\_color in shader\_pack.json) |
| `-outline-width pixels` | `2` | pack: toon shader outline width in pixels at the render target's height, 0-64 (kiln\_outline\_width) |
| `-pattern pattern` | `crosshatch` | seamless TAM hatch pattern: crosshatch, halftone, stipple, woodcut |
| `-power N` | `3` | Fresnel rim exponent N (> 0) |
| `-preset preset` | `clay` | matcap preset: clay, anime-skin, chrome, jade, gold, rim-cyber, velvet, sketch |
| `-rim-color #rrggbb` | `#88ddff` | rim-lut highlight hex #rrggbb |
| `-scale N` | `8` | integer tiling frequency N for hatch patterns (1-64) |
| `-seed seed` | `1` | deterministic integer seed for hatch patterns |
| `-shadow-color #rrggbb` | `#2d2444` | toon-ramp shadow hex #rrggbb |
| `-size N` |  | optional texture size N or \`WxH\` (defaults: 256x16 toon-ramp, 256x256 2D toon-ramp, 512 matcap, 256 hatch/rim-lut) |
| `-softness 0..1` | `0.08` | band / rim transition softness 0..1 (0 = crisp step) |
| `-specular-color #rrggbb` |  | optional toon-ramp specular highlight hex #rrggbb (defaults to #ffffff for 4+ bands) |
| `-threshold 0..1` | `0.5` | stylized rim-light cutoff 0..1 (0 = smooth Fresnel) |
| `-type mode` | `pack` | shader LUT mode: toon-ramp, matcap, hatch, rim-lut, pack |

## kiln terraintile

Split heightmap or procedural terrain into seamless NxM streaming tiles with stitched boundary normals, LOD chains and skirts.

```sh
kiln terraintile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-falloff shape` |  | edge falloff shape to base height replacing the preset's (island has a radial coast): none, radial, square |
| `-falloff-width fraction` | `0.35` | -falloff ramp width as a fraction (0-1\] of the half-extent |
| `-height metres` | `24` | maximum terrain elevation in metres (> 0) |
| `-heightmap file` |  | external heightmap file: 8/16-bit grayscale .png, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr (overrides procedural generation) |
| `-heightmap-res C` |  | samples C or \`CxR\` of a -heightmap .r16, .raw or .r32 file that is not square |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lods N` | `3` | halving-resolution LOD count per tile N (1-6) |
| `-noise basis` |  | noise basis replacing the preset's primary noise: fbm, ridged, hybrid, hetero, voronoi |
| `-octaves N` | `6` | procedural noise octave count N (1-12) |
| `-out-dir directory` | `out/terrain-tiles` | output directory for tile\_\*.glb files and tiles.json |
| `-preset preset` | `mountains` | procedural terrain preset: mountains, hills, canyon, island, dunes, plateau |
| `-roughness roughness` | `0.5` | procedural surface roughness (fBm persistence) in \[0, 1\] |
| `-scale scale` | `1` | procedural noise frequency scale (> 0) |
| `-scene .scene.yaml` |  | optional output NSGo Game version-4 .scene.yaml assembling all LOD0 tiles in world space |
| `-seed seed` |  | deterministic integer seed for procedural terrain |
| `-size W` | `128` | world footprint W or \`WxD\` in metres (e.g. 128 or 256x128) |
| `-skirt metres` | `1.5` | downward boundary skirt depth in metres (>= 0; 0 disables skirts) |
| `-terraces N` |  | strata step count N (0-64) replacing the preset's (canyon 6, others 0) |
| `-tile-res N` | `32` | grid cells per tile per axis at LOD0 N (2-256) |
| `-tiles N` | `2x2` | tile grid dimensions N or \`NxM\` (1-32 per axis) |
| `-warp amount` |  | domain warp amount (0-4) replacing the preset's (mountains 0.32, hills 0.2, others 0) |

## kiln vfxtrail

Generate game weapon-slash, projectile ribbon trail, and shockwave VFX meshes.

```sh
kiln vfxtrail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | arc sweep angle in degrees in (0, 360\] (slash-arc default 150, claw-swipe 135, shockwave-ring 360) |
| `-blades int` |  | blade count for claw-swipe (default 3) or speed-line fins for thrust-cone (default 4) |
| `-emissive multiplier` | `2.5` | emissive intensity multiplier (>= 0) |
| `-head-color #rrggbb` | `#66eeff` | sRGB leading-edge color #rrggbb (alpha 1) |
| `-height metres` |  | rise, thrust length, blade spread, or skirt height in metres |
| `-inner-radius metres` |  | inner ribbon or cone radius in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-outer-radius metres` |  | outer ribbon or cone radius in metres |
| `-points x,y,z;...` |  | semicolon-separated x,y,z;... spline waypoints for projectile-ribbon (defaults to a parabolic arc) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments N` |  | sweep subdivisions N (slash-arc/projectile-ribbon/claw-swipe default 32, spin-vortex 64, thrust-cone 24, shockwave-ring 48) |
| `-tail-color #rrggbb` | `#1144ff` | sRGB trailing-tail color #rrggbb (alpha 0) |
| `-tilt degrees` |  | pitch tilt angle around X in degrees |
| `-turns float` |  | helical turns for spin-vortex (default 1.5) |
| `-twist degrees` |  | helical ribbon twist angle along the sweep in degrees |
| `-type type` |  | trail VFX type: slash-arc, spin-vortex, thrust-cone, projectile-ribbon, claw-swipe or shockwave-ring (required) |
| `-with-texture` |  | embed procedural streak/alpha-gradient PNG textures in the GLB |

## kiln track

Generate a procedural banked racetrack, speedway or circuit with kerbs, barriers, gantry and AI waypoints.

```sh
kiln track [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank degrees` | `12` | maximum corner banking angle in degrees (0-45) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `gp` | circuit layout: oval, gp, figure8, rally, kart, custom |
| `-o .glb` |  | output .glb file (required) |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z control points for -layout custom (at least 3 points) |
| `-samples samples` |  | uniform arc-length loop samples (0 chooses automatically) |
| `-scale scale` | `1` | uniform circuit scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `asphalt` | surface theme: asphalt, dirt, futuristic |
| `-waypoints .json` |  | optional output .json file for dense AI racing-line and checkpoint waypoints |
| `-width metres` | `12` | drivable track surface width in metres (default 12.0) |

## kiln pickup

Generate procedural RPG and shooter game pickups, collectibles and loot containers.

```sh
kiln pickup [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive multiplier` | `2.5` | emissive glow intensity multiplier (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-open fraction` |  | lid opening fraction in \[0, 1\] for treasure-chest |
| `-pivot mode` | `bottom` | origin mode: bottom (rests flush on Y=0) or center (geometric center at origin for hovering/spinning) |
| `-rarity tier` | `common` | rarity tier tuning trim metal and emissive glow: common, uncommon, rare, epic, or legendary |
| `-scale factor` | `1` | uniform scale factor applied to the pickup |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `health-potion` | pickup type: health-potion, mana-potion, coin-stack, gem-crystal, ammo-crate, medkit, keycard, treasure-chest, or orb-relic |

## kiln proxy

Bake multi-convex hull (V-HACD) or compound box/capsule physics colliders for concave meshes.

```sh
kiln proxy [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concavity (hullVolume - voxelVolume) / hullVolume` | `0.05` | stop splitting a part when (hullVolume - voxelVolume) / hullVolume drops below \`threshold\` (0-1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | optional output collider manifest JSON file (e.g. colliders.json) |
| `-max-hull-verts N` | `64` | maximum vertices per convex hull N (4-256, 64 for PhysX/Jolt/Bullet compliance) |
| `-max-hulls N` | `8` | maximum number of compound colliders N (1-64) |
| `-mode mode` | `vhacd` | collider decomposition mode: vhacd (recursive BSP/voxel-PCA convex hulls), boxes (compound oriented boxes) or capsules (compound capsules/spheres) |
| `-o .glb` |  | output multi-node collider .glb \`file\` (e.g. colliders.glb) |
| `-prefix prefix` | `UCX` | node name prefix for exported colliders (e.g. UCX -> UCX\_\<base>\_00) |
| `-resolution N` | `32` | voxel grid resolution N along the longest bounding axis (8-128) |

## kiln skybox

Bake seamless 6-face game cubemaps and 2:1 equirectangular procedural skyboxes.

```sh
kiln skybox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clouds amount` | `0.45` | cloud or mist coverage amount in \[0, 1\] (overrides preset default) |
| `-face-size pixels` | `512` | cubemap face resolution in pixels (16-4096); equirectangular output is 2\*N x N |
| `-format format` | `cubemap` | output format: cubemap, equirect, both |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for cubemap faces, equirectangular PNG and metadata (required) |
| `-preset preset` | `day` | skybox preset: day, sunset, night-stars, nebula, overcast, alien-ring, dungeon-void |
| `-seed seed` | `1` | deterministic integer seed |
| `-stars amount` |  | starfield or ember intensity amount in \[0, 1\] (overrides preset default) |
| `-sun-azimuth degrees` | `45` | sun/moon azimuth angle in degrees (0=+X, 90=+Z; overrides preset default) |
| `-sun-elevation degrees` | `36` | sun/moon elevation angle in degrees (-90..90; overrides preset default) |

## kiln animgraph

Audit animation clip sets for skeleton compatibility, loop continuity and root-motion parity, and export a game animation state machine as Kiln JSON or an NSGo Game animgraph, with an optional Mermaid state diagram.

```sh
kiln animgraph [flags] [<clips-dir|clip.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map> ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-format format` | `json` | output format: json (Kiln's engine-neutral state machine) or nsgo (an NSGo Game animgraph resource over -rig) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop-tol rad/m` | `0.05` | maximum allowed start-vs-end pose delta (rad/m) for cyclic clips |
| `-mermaid file` |  | optional output file (.mmd) for a Mermaid stateDiagram-v2 visualization |
| `-modifiers kinds` |  | comma-separated post-animation modifier kinds for -format nsgo, filled in from the rig's humanoid bones: foot (foot placement), ik (arm and leg IK chains with the rig's ragdoll joint limits), lookat (the head) and springs (the rig's VRMC\_springBone chains) |
| `-o file` |  | output file for the exported animation state machine: .json, or for -format nsgo .animgraph.yaml (default \<rig>.animgraph.yaml beside the rig) |
| `-rig file` |  | the rigged model file whose clips an -format nsgo graph plays, by name; without clip inputs its own clips are the clip set |
| `-strict` |  | exit non-zero if validation errors exist |
| `-template template` | `full` | state machine template: full, locomotion or combat |

## kiln decalstamp

Project 3D world-space decals directly onto a mesh's UV texture maps.

```sh
kiln decalstamp [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backface-cutoff degrees` | `75` | maximum surface normal angle from -dir in degrees (0..180) |
| `-base file` |  | optional base albedo PNG file (defaults to the GLB's embedded baseColor texture or baseColorFactor) |
| `-blend mode` | `over` | compositing blend mode (over, multiply, or add) |
| `-color #rrggbb` |  | optional sRGB hex tint #rrggbb for -preset |
| `-decal file` |  | custom RGBA decal PNG file to project |
| `-depth metres` | `1` | projection box depth thickness in world metres (> 0) |
| `-dilate pixels` | `2` | UV gutter dilation radius in pixels (0..64) |
| `-dir x,y,z` | `0,0,-1` | projection ray direction x,y,z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stamped albedo PNG file (default out/\<name>-decalstamp.png) |
| `-opacity 0..1` | `1` | decal opacity multiplier 0..1 |
| `-origin x,y,z` |  | 3D world-space projector center x,y,z (default: mesh front surface center) |
| `-out-glb .glb` |  | optional output .glb file with the stamped texture embedded |
| `-out-normal file` |  | optional output stamped tangent-space normal PNG file |
| `-out-orm file` |  | optional output stamped ORM PNG file |
| `-preset preset` |  | procedural decal preset (crack, bullet-hole, scorch, vent, grate, rivets, warning, rune) |
| `-roll degrees` |  | in-plane rotation in degrees counter-clockwise around the view axis |
| `-seed seed` | `1` | deterministic integer seed for -preset |
| `-size metres` | `0.5` | projector width and height in world metres (> 0) |
| `-stamp spec` |  | repeatable stamp spec as semicolon-separated key=value pairs (decal, preset, origin, dir, up, size, depth, roll, opacity, backface-cutoff, blend, seed, color); omitted keys inherit top-level flags |
| `-tex-size pixels` | `1024` | square output UV texture resolution in pixels (16..4096) |
| `-up x,y,z` | `0,1,0` | projector up hint vector x,y,z |

## kiln lens

Generate 3D color-grading LUTs (.cube, 2D strip PNG, Hald-CLUT PNG) and grade PNG images.

```sh
kiln lens [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apply file` |  | apply the generated 3D LUT via trilinear interpolation to input PNG file and write graded PNG to -o |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 pivot (>= 0) |
| `-exposure EV` |  | exposure adjustment in EV stops (-10..10) |
| `-format format` | `strip` | LUT output format: strip, cube, hald, all |
| `-gain r,g,b` | `1,1,1` | highlight gain RGB multiplier r,g,b (>= 0 per channel) |
| `-gamma r,g,b` | `1,1,1` | midtone gamma RGB r,g,b (> 0 per channel) |
| `-hald-level level` | `8` | Hald-CLUT level (2-16; image size is level^3 x level^3, e.g. 4=64x64, 8=512x512) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift r,g,b` | `0,0,0` | shadow lift RGB offset r,g,b (-1..1 per channel) |
| `-list` |  | list available color-grading presets and exit |
| `-lut-size N` | `32` | 3D LUT lattice size N per axis (2-65; strip is (N\*N)xN, cube has N^3 entries) |
| `-o file` |  | output file (.png for strip, hald or -apply; .cube for cube) |
| `-out-dir directory` |  | output directory for -format all (writes \<preset>.cube, \<preset>\_strip.png, \<preset>\_hald.png) |
| `-preset preset` | `neutral` | color-grading preset: neutral, filmic, cyberpunk, horror, noir, warm-sunset, cold-arctic, vibrant-anime, sepia-retro, night-vision |
| `-saturation multiplier` | `1` | Rec.709 saturation multiplier (>= 0; 0 = monochrome) |
| `-temperature -1..1` |  | white-balance temperature shift -1..1 (negative = cool, positive = warm) |
| `-tint -1..1` |  | white-balance tint shift -1..1 (negative = green, positive = magenta) |
| `-title string` |  | optional TITLE header written to .cube output (defaults to "Kiln \<preset>") |

## kiln patrol

Analyze level tactical AI features (low/high cover, vantage points, choke points, patrol waypoint loops) and export JSON, a debug .glb or an NSGo Game scene.

```sh
kiln patrol [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | minimum vertical headroom clearance in metres (0 disables headroom check) |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` | `0.5` | walkable floor sampling cell size in metres |
| `-debug-mesh .glb` |  | export color-coded 3D tactical debug .glb (blue=low-cover, cyan=high-cover, gold=vantage, red=choke, green=patrol) |
| `-engine engine` |  | engine to write the cover points and patrol loops for: nsgo writes the NSGo Game scene \<level>.patrol.scene.yaml beside -o (default out/) with cover\_point objects, a path3d loop and a path\_agent guard per patrol route, and a navregion2d over the level |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-max-step metres` | `0.4` | maximum vertical step height between adjacent walkable cells in metres |
| `-o file` |  | output engine-ready tactical AI manifest JSON file |
| `-waypoint-spacing metres` | `3` | target spacing between patrol graph waypoints in metres |

## kiln spawns

Place team spawn, respawn, pickup and objective socket markers on any level by navmesh reachability, cover, spacing, enemy sightlines and per-team path balance, with a JSON report, Godot, Unity and Unreal sidecars and an NSGo Game scene of grouped marker objects and trigger3d pickup and objective volumes.

```sh
kiln spawns [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | minimum headroom over a marker in metres |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-candidate-spacing metres` | `2` | spacing of the candidate positions on the walkable graph in metres |
| `-cell-size metres` | `0.5` | walkable floor sampling cell size in metres |
| `-engine engines` |  | comma-separated engines to write marker files for beside -o: godot (\<stem>.spawns.tscn of Marker3D nodes), unity (\<stem>.spawns.unity.json and .cs placing GameObjects), unreal (\<stem>.spawns.unreal.json and .py placing Player Start and Target Point actors) or nsgo (\<input>.spawns.scene.yaml beside the input: the input scene, or a new scene of the model, with a grouped object per marker and trigger3d cylinders on pickups and objectives) |
| `-eye-height metres` | `1.6` | height above the floor of the sightlines between enemy spawns, in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `45` | maximum walkable slope from +Y in degrees (0-89.9) |
| `-max-step metres` | `0.4` | maximum step height between walkable cells in metres |
| `-min-spacing metres` | `4` | least distance between any two markers in metres |
| `-o .glb` |  | output .glb with the markers as socket empty nodes (default out/\<name>-spawns.glb) |
| `-objectives N` | `1` | objective markers N, the first at the level's walkable centre |
| `-pickups N` | `6` | pickup slots N along the main routes |
| `-preview file` |  | write a top-down PNG file of the walkable floor with spawns and respawns in team colours, pickups and objectives |
| `-report file` |  | placement report JSON file (default \<-o stem>.spawns.json) |
| `-respawns N` | `2` | respawn points per team N, nearer the objectives than the spawns |
| `-seed seed` | `1` | placement seed; the same level, flags and seed give the same markers |
| `-spawns N` | `4` | initial spawn points per team N |
| `-teams teams` | `2` | number of teams (1-8) |
| `-tolerance fraction` | `0.1` | largest accepted spread of the teams' mean spawn path distance to the objectives, as a fraction of the largest |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o file name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity markers and their editor script into this .unitypackage file |
| `-write-scene` |  | -engine nsgo: add the markers to the input scene itself, replacing the ones an earlier run added (implies -engine nsgo) |

## kiln bush

Generate procedural game shrubs, berry bushes, ferns, ivy walls, hanging vines or desert cacti.

```sh
kiln bush [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density multiplier` | `1` | foliage and stem density multiplier (0.1-4.0) |
| `-height metres` |  | target height or vine drop in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-season season` | `summer` | foliage palette season: spring, summer, autumn or winter |
| `-seed seed` | `42` | deterministic RNG seed |
| `-type type` | `shrub` | species type: shrub, berry-bush, fern-cluster, ivy-wall, hanging-vine or desert-cactus |
| `-width metres` |  | target spread width in metres (0 uses type default) |

## kiln turret

Generate procedural articulated game turrets and defense emplacements with yaw/pitch/muzzle glTF hierarchy.

```sh
kiln turret [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-pitch degrees` |  | preview pitch aiming angle in degrees applied to turret\_pitch (positive pitches upward) |
| `-scale factor` | `1` | uniform scale factor applied to the turret |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `military` | faction material theme: military, scifi, industrial, alien, stealth |
| `-type type` | `gun-turret` | turret type: gun-turret, missile-pod, radar-dish, shield-generator, laser-pylon, flak-cannon |
| `-yaw degrees` |  | preview yaw aiming angle in degrees applied to turret\_yaw around +Y |

## kiln lodpack

Package a game-engine asset shipping bundle with repaired LODs, physics collider, 2D icon and asset.json manifest.

```sh
kiln lodpack [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-budget profile` | `indie` | target engine budget profile: mobile, indie or aaa |
| `-collider mode` | `vhacd` | physics collider mode: vhacd, boxes, capsules or none |
| `-icon-size pixels` | `256` | square icon width and height in pixels for icon.png (16-4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lods N` | `3` | number of LOD levels N to generate (1-8); ignored when -ratios is set |
| `-max-hulls N` | `4` | maximum number of compound physics colliders N (1-64) |
| `-name name` |  | logical asset name recorded in asset.json and collider node prefixes (default input file stem) |
| `-out-dir directory` |  | output bundle directory for mesh\_lod\*.glb, collider.glb, icon.png and asset.json (default out/\<name>-bundle) |
| `-ratios ratios` |  | explicit comma-separated decreasing triangle ratios in (0, 1\], such as 1.0,0.5,0.25 |
| `-repair` | `true` | run mesh hygiene (seam welding, degenerate/duplicate removal, hole filling, outward normals and face-weighted normals) before LOD generation |
| `-skip-icon` |  | omit rendering icon.png |

## kiln ruins

Generate procedural ancient ruins, broken pillars, arches, obelisks, altars, stone circles and braziers.

```sh
kiln ruins [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage amount` | `0.45` | ruin breakage, missing blocks, tilt and rubble amount (0..1) |
| `-era theme` | `medieval` | material/era theme: greek, medieval, desert, obsidian, jungle |
| `-height metres` |  | monument base height in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss strength` | `0.5` | baked COLOR\_0 upward-facing moss strength (0..1; R=moss, G=ground dirt, B=edge wear, A=cavity AO) |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `broken-pillar` | ruin type: broken-pillar, ruined-arch, obelisk, altar, stone-circle, collapsed-wall, brazier |

## kiln camera

Build a calibrated game-genre camera rig, frustum and controller manifest for a GLB asset or scene YAML.

```sh
kiln camera [flags] [model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map | scene.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aspect ratio` | `1.7777777777777777` | viewport ratio width/height (default 16/9) |
| `-distance metres` |  | override camera boom/framing distance in metres (0 auto-frames from target bounds) |
| `-fov degrees` |  | override vertical field of view in degrees (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list available game-genre camera presets and exit |
| `-o file` |  | output scene YAML file (default \<dir>/\<stem>-\<preset>.scene.yaml for assets, out/\<stem>-\<preset>.scene.yaml for scenes; '-' writes YAML to stdout) |
| `-pitch degrees` |  | override camera elevation angle in degrees (positive looks down, negative looks up) |
| `-preset preset` | `third-person` | game-genre camera preset: third-person, first-person, isometric, top-down, side-scroller, dialogue-ots, boss-arena, racing-chase |
| `-shoulder metres` |  | override horizontal right-shoulder offset in metres |
| `-spec file` |  | optional engine-ready camera controller manifest JSON file (position, target, FOV, clamps, damping, frustum corners, screen-fill) |
| `-yaw degrees` |  | override camera azimuth angle around +Y in degrees |

## kiln creature

Generate procedural stylized game monsters and creature base meshes.

```sh
kiln creature [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `forest` | elemental color palette: forest, fire, ice, shadow, poison, arcane, or bone |
| `-scale factor` | `1` | uniform scale factor applied to the creature |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-spikiness level` | `0.4` | spikiness level in \[0, 1\] controlling horns, dorsal spikes, and armored plates |
| `-type archetype` | `quadruped` | creature archetype: quadruped, spider, slime, golem, wyvern, mimic, skeleton-minion, or floating-eye |

## kiln surfacetype

Tag each material with a physical surface type (metal, wood, grass...) for footsteps, impacts and friction, pass it to collision nodes and write engine physics materials.

```sh
kiln surfacetype [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | directory the -scene's paths are relative to (default: the scene's directory) |
| `-auto` |  | infer each material's surface from its name words and Kiln preset names, then from PBR values (metallic near 1 is metal, transmission glass); unknown materials get default with a warning |
| `-engine engines` |  | engines, separated by commas, to write physics materials for: unreal (\<model>\_surfaces.py), unity (.physicMaterial assets), godot (PhysicsMaterial .tres) or nsgo (.physics.yaml), each with a \<model>\_surfaces.json mapping |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map pairs` |  | glob=surface pairs separated by commas, such as 'Metal\_\*=metal,Wood\_\*=wood', matched against material names ignoring case; they win over -auto |
| `-o model.glb` |  | output model.glb |
| `-out-dir directory` |  | directory for the engine files, one subdirectory per engine (default: the output model's directory) |
| `-scene file` |  | with -engine nsgo, a scene file whose objects placing the model get the model's dominant surface as their body3d physicsMaterial, rewritten in place |
| `-types file` |  | YAML file mapping surface names to friction, staticFriction, restitution, density (kg/m³), frictionCombine, bounceCombine (average, min, max or multiply) and keywords, overriding or adding to the built-in set |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<output model name>) |
| `-unitypackage file` |  | -engine unity: also pack the .physicMaterial assets and the surfaces mapping into this .unitypackage file |

## kiln physprop

Compute each body's mass, centre of mass and inertia, author hinge, slider and fixed joints, float bodies on buoyancy pontoons and write them as KHR\_physics\_rigid\_bodies with Unity, Unreal, Godot and NSGo Game files.

```sh
kiln physprop [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bodies globs` |  | globs on node names, separated by commas, of the dynamic bodies (default: the jointed nodes when there are joints, else every top-most node that draws a mesh) |
| `-buoyancy` |  | float each body upright in still water: its waterline, draft and freeboard, centre of buoyancy, metacentric heights for roll and pitch and buoyancy pontoons, added under it in the .glb and listed in the sidecars |
| `-density kg/m³` | `1000` | density in kg/m³ of geometry whose material has no kiln surfacetype tag; tagged materials take their surface's density |
| `-engine engines` |  | engines, separated by commas, to write \<model>.physprop.\<engine>.json for in their axes and units: unity (with an editor script adding Rigidbody and joint components), unreal (with a script adding mass overrides and PhysicsConstraint actors), godot (with a .tscn of RigidBody3D and joint nodes) or nsgo (an NSGo Game prefab \<model>.physprop.scene.yaml of body3d, collider3d, joint3d and, with -buoyancy, trigger3d water, with its .physics.yaml materials, instead of a sidecar) |
| `-fluid-density kg/m³` | `1000` | water density in kg/m³ for -buoyancy: 1000 fresh, 1025 sea |
| `-joint spec` |  | repeatable joint spec type:node\[,key=value...\], node a glob, with type hinge, slider or fixed and keys to (the node it holds to; default the world), axis (auto finds a hinge on the node's bounding-box edge, else x,y,z in model space; default 0,1,0 for a hinge and 0,0,1 for a slider), pivot (x,y,z), limits (min,max in degrees or metres), motor (velocity,maxForce\[,damping\]), spring (stiffness,damping\[,target\]), break (force\[,torque\] in N and N\*m, past which nsgo and unity break the joint) and name |
| `-joints file` |  | YAML or JSON file with a joints list of mappings with the -joint keys plus type and node |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mass glob=kg` |  | glob=kg pairs separated by commas, such as 'Door=25,Lid\*=4', that set the total mass of matching bodies, scaling their density |
| `-o model.glb` |  | output model.glb (default out/\<name>-physprop.glb), with \<name>.physprop.json beside it |
| `-out-dir directory` |  | directory for the engine files (default: the output model's directory) |
| `-pontoons int` |  | buoyancy sample points per body for -buoyancy, at most 64 (default 0: 4 to 8 from the waterplane's length over width) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<output model name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity sidecar and its editor script, in an Editor folder, into this .unitypackage file |

## kiln acoustics

Prepare a level for game audio: an acoustic mesh with Steam Audio materials, rooms with their RT60, reverb zones and doorway portals for Steam Audio, Wwise, Godot, Unity and Unreal, and NSGo Game sound zones in the level scene.

```sh
kiln acoustics [flags] <level.scene.yaml|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-buses file` |  | -engine nsgo: check the zones' send buses against this kiln audiopack -buses file and level the sends against its reverbs |
| `-cell-size metres` | `0.5` | voxel edge in metres the rooms and doorways are found at |
| `-drop-smaller-than metres` | `0.3` | leave out of the acoustic mesh every connected piece whose bounds are under this many metres on all three axes (0 keeps all) |
| `-engine engines` |  | engines, separated by commas, to write files for: steamaudio (the mesh as OBJ and its materials' absorption, scattering and transmission), wwise (AkRoom and AkPortal placements with reverb aux bus suggestions), godot (Area3D reverb zones and their audio bus layout), unity (AudioReverbZone settings and an editor script adding them), unreal (ReverbEffect and AudioVolume settings and a script placing them) or nsgo (an NSGo Game soundZone per room added to the scene, sending to the reverb buses of kiln audiopack -buses -acoustics, and a top-down picture of them) |
| `-ir directory` |  | also write a convolution reverb impulse response WAV per room, \<level>.\<room>.ir.wav, to this directory: the direct sound, image-source early reflections off the room's walls and a late tail decaying at the room's RT60 in each band; the engine files and the JSON name them |
| `-ir-bits bits` | `24` | -ir WAV bits per sample, 16 or 24 |
| `-ir-channels channels` | `2` | -ir channels: 1 for mono or 2 for stereo with decorrelated tails |
| `-ir-order order` | `10` | highest reflection order of -ir's image sources, 0 to 30 |
| `-ir-rate rate` | `48000` | -ir sample rate in Hz, 32000 to 192000 |
| `-ir-seconds seconds` |  | -ir length in seconds, up to 30 (default 1.5 times the room's longest band RT60, 0.1 to 10 s) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-listener-speed m/s` | `1.4` | -engine nsgo: the walking speed in m/s a zone's fade is the time to cross its doorway at |
| `-material-map glob=preset` |  | glob=preset pairs separated by commas, such as 'Wall\*=plaster,Rug\*=carpet', that give the materials whose names match an acoustic preset (generic, brick, concrete, ceramic, gravel, carpet, glass, plaster, wood, metal, rock), ahead of their surface type |
| `-max-error metres` | `0.1` | how far in metres simplifying the acoustic mesh may move a surface |
| `-max-portal-width metres` | `4` | widest doorway in metres; a wider opening joins two spaces into one room |
| `-min-portal-width metres` | `0.6` | narrowest doorway in metres |
| `-out-dir directory` | `out` | output directory for \<level>.acoustics.json, the acoustic mesh \<level>.acoustics.glb, the debug model \<level>.acoustics-debug.glb and the engine files |
| `-seed seed` | `1` | -ir noise seed; the same seed writes the same bytes |
| `-send-distance metres` |  | -engine nsgo: the source distance in metres whose diffuse to direct energy ratio each zone's reverbSend reproduces (default the distance at which the most reverberant room's send reaches 1) |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<level name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity reverb zones and their editor script into this .unitypackage file |

## kiln soundscape

Place a level's ambient sound emitters: a looping bed per acoustic room sized to the room, and point emitters on water, fire, lamps, machinery and foliage found by object name, material and surface type, held apart by a minimum spacing.

```sh
kiln soundscape [flags] <level.scene.yaml|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` | `0.5` | voxel edge in metres the rooms are found at, as in kiln acoustics |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-portal-width metres` | `4` | widest doorway in metres; a wider opening joins two spaces into one room |
| `-min-portal-width metres` | `0.6` | narrowest doorway in metres |
| `-print-rules` |  | print the built-in rules as YAML and exit |
| `-rules file` |  | rules YAML file mapping object name globs, material name globs and surface types to sounds with their falloff, volume and spacing, and room sizes to beds, in place of the built-in rules -print-rules prints |
| `-write-scene` |  | add the emitters to the scene as NSGo Game sound emitters under one object tagged kiln-soundscape, replacing the ones an earlier run added |

## kiln camp

Generate procedural RPG & survival campsite, outpost, and field props across medieval, frontier, military, and nomad styles.

```sh
kiln camp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing emissive campfire and ember beds |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `tent` | campsite piece: tent, campfire, cooking-pot, bedroll, woodpile, watchtower, barricade, well, or campsite |
| `-scale factor` | `1` | uniform scale factor applied to the campsite prop |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval` | visual style: medieval, frontier, military, or nomad |

## kiln lip

Bake procedural lip-sync viseme morph-target and jaw animation from dialogue text, timed cues or a voice-over recording into a GLB.

```sh
kiln lip [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-audio wav` |  | voice-over wav (16-bit PCM) to time the visemes from: heuristic analysis of level, zero crossings and band energies that opens and closes the mouth with the voice and rests it in silence; add -text for the viseme order |
| `-auto-morph` |  | generate facial morph targets (kiln morph -pack facial) if the mesh has none |
| `-blink-interval blinks` | `3.2` | seconds between natural periodic eye blinks |
| `-clip-name name` | `lipsync` | glTF animation clip name |
| `-cues cues` |  | explicit timed viseme cues (e.g. 0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL), or a .json file of them as -export-cues or -timeline writes |
| `-export-cues file` |  | also write the timed viseme cues to a JSON file that -cues reads back |
| `-fps N` | `30` | animation sample rate N in frames per second (1-240) |
| `-intensity multiplier` | `1` | viseme morph weight scale multiplier (> 0) |
| `-jaw mode` | `auto` | turn the rig's jaw joint (Jaw, jaw, FACIAL\_C\_Jaw or any naming kiln retargetmap maps) with the visemes: mode auto (when the rig has one), on (require one) or off |
| `-jaw-axis axis` | `auto` | the jaw joint's local axis to turn about: x, y or z, or auto for the one whose rotation moves the chin down; the direction is always the one that opens the mouth |
| `-jaw-max degrees` | `18` | the jaw's widest opening in degrees, on an open vowel (at most 45); left unset, it is halved when viseme shapes open the mouth too |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lang language` | `en` | language -text and -subtitles are read in: en (English spelling rules), ja (kana or Hepburn romaji; give kanji a reading as 漢字{かんじ}), ko (Hangul) or zh (pinyin with tone numbers, marks or none; give Hanzi a reading as 你好{ni3 hao3}) |
| `-no-blinks` |  | disable periodic eye blink keyframes |
| `-o file` |  | output animated GLB file (default out/\<name>-lip.glb) |
| `-set set` | `auto` | morph target set to drive: auto (any known naming), visemes (the Oculus viseme\_ shapes) or arkit (ARKit blend shapes) |
| `-smooth seconds` | `0.05` | with -audio, co-articulation window in seconds: the shortest a viseme holds and how long each change blends |
| `-srt file` |  | also write the dialogue as SubRip subtitles to file, a cue per phrase timed from the visemes and split at pauses |
| `-subtitle-fill` |  | with -subtitles, stretch each line over its whole cue however slow that makes it, for cues spotted as the slots a dub must fill |
| `-subtitles file` |  | timed dialogue file (.srt or .vtt): each cue's text, read in -lang, is spoken from the cue's start, compressed to end with a shorter cue and stretched by at most 1.2x for a longer one, the mouth resting for the rest (mutually exclusive with -text, -cues and -audio) |
| `-text text` |  | dialogue text converted to timed visemes, read in -lang (mutually exclusive with -cues); with -audio it gives the viseme order and the recording times it |
| `-timeline file` |  | optional output JSON file with viseme cues and per-target weight curves |
| `-vtt file` |  | also write the dialogue as WebVTT subtitles to file, a cue per phrase timed from the visemes and split at pauses |
| `-wpm minute` | `150` | speaking rate in words per minute for -text and -subtitles; ja, ko and zh are timed by syllables at 3, 2.4 and 2 per word, 7.5 morae and 6 and 5 syllables a second at 150 |

## kiln navlink

Extract Recast/Unity/Unreal off-mesh AI traversal links (jump-gap, drop-down, vault, climb-up) with an optional debug arc .glb, and write them as NSGo Game nav\_link objects, Godot NavigationLink3D nodes, Unity NavMeshLinks or Unreal NavLinkProxies.

```sh
kiln navlink [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | agent standing headroom clearance in metres |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` | `0.5` | walkable surface sampling cell size in metres |
| `-debug-mesh .glb` |  | export color-coded 3D parabolic arc ribbons and endpoint markers .glb \`file\` |
| `-engine engines` |  | engines, separated by commas, to write the links for: nsgo (\<stem>.navlinks.scene.yaml of nav\_link objects, placing the level for game navmesh to bake with them), godot (\<stem>.navlinks.tscn of NavigationLink3D nodes), unity (JSON and an editor script adding NavMeshLink components) or unreal (JSON and a Python script spawning NavLinkProxy actors) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-climb metres` | `2.5` | maximum vertical climb-up / mantle height in metres |
| `-max-drop metres` | `4` | maximum one-way drop-down height in metres |
| `-max-jump-dist metres` | `3.5` | maximum horizontal jump-gap distance in metres |
| `-max-jump-height metres` | `1.2` | maximum vertical elevation delta for a jump-gap in metres |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-min-spacing metres` | `1.5` | minimum spacing in metres between deduplicated parallel links of the same type |
| `-o file` |  | output off-mesh navigation link table JSON file |
| `-out-dir directory` |  | directory for the -engine files (default: the -o file's directory, else the input's) |
| `-snap-radius metres` | `1` | how far in metres an engine may move a link endpoint onto its navigation mesh, which keeps an agent radius back from the ledges the endpoints stand on |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o or input name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity links and their editor script into this .unitypackage file |
| `-write-scene` |  | add the links to the input scene itself as nav\_link objects, replacing the ones an earlier run added |

## kiln caustic

Bake seamless tileable, time-looping caustics and water normal-map flipbook sheets.

```sh
kiln caustic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `4` | flipbook grid columns (1-16) |
| `-dispersion strength` | `0.2` | RGB chromatic dispersion strength for underwater prism edges (0-1) |
| `-fps N` | `24` | playback frame rate N recorded in caustics.json (1-240) |
| `-frame-size pixels` | `128` | square frame resolution in pixels (16-1024) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-strength multiplier` | `2.5` | tangent-space normal slope multiplier for water\_normal.png (> 0) |
| `-out-dir directory` |  | output directory for caustics.png, water\_normal.png, caustics.json and optional water\_height.png (required) |
| `-rows rows` | `4` | flipbook grid rows (1-16) |
| `-scale multiplier` | `1` | integer spatial tiling frequency multiplier (1-16) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `pool` | caustic and wave style: pool, ocean, magic, lava |
| `-with-height` |  | also write grayscale wave height/foam flipbook water\_height.png |

## kiln trap

Generate procedural articulated game dungeon traps and interactive mechanisms.

```sh
kiln trap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armed state` | `0.5` | mechanism preview state in \[0, 1\] driving the movable glTF node transform |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the trap |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `dungeon` | material theme: dungeon, temple, scifi, or industrial |
| `-type type` | `spike-trap` | trap type: spike-trap, pendulum-axe, pressure-plate, portcullis, lever-switch, dart-wall, flame-grate, or spinning-blade |

## kiln weather

Generate procedural game weather volume and atmospheric VFX meshes.

```sh
kiln weather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #rrggbb` |  | sRGB tint color #rrggbb (defaults per type) |
| `-density multiplier` | `1` | density multiplier (> 0) |
| `-emissive multiplier` |  | emissive intensity multiplier (>= 0, defaults per type) |
| `-height metres` |  | weather volume height in metres (defaults per type) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` |  | weather volume radius in metres (defaults per type) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-type type` |  | weather VFX type: rain-sheets, snow-drift, sandstorm-dust, falling-leaves, ash-embers, lightning-bolt, fog-cards or god-rays (required) |
| `-wind-tilt degrees` |  | wind or shaft tilt angle in degrees in \[-75, 75\] (defaults per type) |
| `-with-texture` |  | embed procedural alpha streak/flake/ray PNG texture in the GLB |

## kiln deform

Apply direct Blender-style SimpleDeform and Displace modifiers (bend, taper, twist, inflate, spherify, wave, noise) with recomputed normals and tangents.

```sh
kiln deform [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplitude amplitude` | `0.1` | displacement amplitude in metres for wave and noise |
| `-angle degrees` |  | angle in degrees for bend (default 45) and twist (default 90) |
| `-axis axis` | `y` | primary deformation axis: x, y or z |
| `-crease-angle degrees` | `45` | dihedral angle threshold in degrees (0-180) for recomputing smooth/creased vertex normals |
| `-factor factor` |  | strength factor for taper (default 0.5; >0 narrows top, \<0 flares), inflate (default 0.1) and spherify (default 1.0 in \[0, 1\]) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-frequency frequency` | `1` | spatial frequency in cycles per metre for wave and noise |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-grounded` |  | re-seat the deformed mesh's minimum Y back to its original floor height |
| `-limits min,max` | `0,1` | normalized min,max span in \[0, 1\] along -axis to restrict deformation |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-\<op>.glb) |
| `-op operation` |  | deformation operation: bend, taper, twist, inflate, spherify, wave or noise (required) |
| `-phase radians` |  | phase offset in radians for wave |
| `-radius radius` |  | target sphere radius in metres for spherify (0 uses the mesh bounding sphere radius) |
| `-seed seed` | `1` | deterministic RNG seed for noise |

## kiln mirror

Mirror and bisect-symmetrize a mesh across an axis plane with centerline seam welding, or audit bilateral vertex symmetry.

```sh
kiln mirror [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-audit` |  | audit bilateral vertex symmetry across the plane without writing an output mesh; exits 1 when symmetry fails -tol |
| `-axis axis` | `x` | symmetry plane normal axis: x, y or z |
| `-bisect` |  | clip the mesh along the symmetry plane before mirroring, discarding the opposite half and splitting crossing triangles |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-flip-u` |  | flip mirrored UV.u coordinate as 1 - u |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mirror-groups` | `true` | bind the mirrored copy of skinned parts to the opposite-side bones (humanoid roles, .L/.R, \_L/\_R, Left/Right), as the Mirror modifier's Vertex Groups option; unset, copies mirrored across X are rebound, true rebinds on every axis and false keeps the original side's bones |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-mirrored.glb) |
| `-plane-offset offset` |  | symmetry plane offset along -axis in metres |
| `-side side` | `+` | kept side of the symmetry plane when bisecting: + or - |
| `-snap` |  | Snap to Symmetry instead of mirroring: move each vertex on the far side of -side onto the exact mirror of the nearest kept-side vertex within -tol, and vertices within -tol of the plane onto it, keeping topology and every other attribute |
| `-tol tolerance` | `0.001` | maximum vertex pairing asymmetry tolerance in metres for -audit and -snap |
| `-uv-offset-u offset` |  | add offset to mirrored UV.u (e.g. 1.0 for UDIM/offset layouts) |
| `-weld-eps eps` | `0.0001` | weld centerline seam vertices within eps metres (negative disables centerline welding) |

## kiln dock

Generate procedural waterline-aligned piers, docks, lighthouses, harbor cranes, buoys and seawall bollards.

```sh
kiln dock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-height metres` | `1.2` | deck elevation above waterline Y=0 in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `8` | structure length along Z (or tower/boom reference) in metres |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the generated asset |
| `-seed seed` | `1` | deterministic RNG seed for plank and prop variations |
| `-theme theme` | `wooden` | material theme: wooden, industrial, medieval, coastal |
| `-type type` | `pier` | waterfront asset type: pier, dock-l, boathouse, lighthouse, crane, buoy, bollard-row |
| `-water-depth metres` | `2.5` | piling/foundation submersion depth below waterline Y=0 in metres |
| `-width metres` | `3.2` | structure width along X (or base diameter reference) in metres |

## kiln train

Generate procedural rail rolling stock and mining carts with articulated bogies, wheel axles and coupler sockets.

```sh
kiln train [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cargo mode` | `ore` | cargo load mode for minecart and flatcar: ore, coal, gems, empty |
| `-gauge meters` |  | track gauge in meters (0 = auto: 0.6m narrow mining gauge for minecart, 1.435m standard gauge for others) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the rail vehicle |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `industrial` | material theme: industrial, vintage, scifi, rusty |
| `-type type` | `locomotive` | rail vehicle type: minecart, locomotive, boxcar, flatcar, tram, monorail |

## kiln shrine

Generate procedural fantasy RPG wayshrines, magic portals, healing fountains, runestones and floating islands.

```sh
kiln shrine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alignment palette` | `arcane` | magical alignment palette: arcane, holy, nature, fire, void, frost |
| `-emissive multiplier` | `2.8` | emissive glow intensity multiplier (>= 0; 0 disables rune and crystal glow) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `wayshrine` | shrine type: wayshrine, portal-gate, crystal-pylon, healing-fountain, runestone, summoning-circle, floating-island |

## kiln street

Generate procedural urban street furniture and city props across modern, vintage, cyberpunk, and industrial themes.

```sh
kiln street [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive lamps, screens, signals, and glowing collars |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `streetlight` | street piece: streetlight, traffic-light, fire-hydrant, bench, trash-bin, bus-stop, mailbox, bollard, vending-machine, or phone-booth |
| `-scale factor` | `1` | uniform scale factor applied to the street prop |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `modern` | visual theme: modern, vintage, cyberpunk, or industrial |

## kiln array

Duplicate a mesh in linear, radial, grid or spiral arrays with relative/constant offsets, incremental or Object Offset rotation/scale, seeded jitter, UV offset, seam welding or separate nodes.

```sh
kiln array [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align` | `true` | rotate each copy around -axis to face outward/tangent in radial and spiral modes |
| `-axis axis` | `y` | primary rotation/helix axis (x, y or z) for radial and spiral modes |
| `-count N` | `3` | number of copies N (>= 1) for linear, radial and spiral modes |
| `-end-cap file` |  | linear mode: mesh or scene file placed one step after the last copy, in its own coordinates |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fit-length metres` |  | linear mode: make as many copies as fit metres from the first copy's origin to the last, replacing -count (Blender Fit Length) |
| `-grid nx,ny,nz` | `2,1,2` | 2D/3D lattice counts nx,ny,nz for grid mode |
| `-height metres` | `1` | total axial displacement in metres for spiral mode |
| `-jitter metres` |  | seeded random per-copy translation amplitude in metres (>= 0); grid mode jitters only the axes it spans |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merge eps` |  | weld touching seam vertices between adjacent copies within eps metres (> 0, ignored with -separate-nodes) |
| `-mode mode` | `linear` | array mode: linear, radial, grid or spiral |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-array.glb) |
| `-offset dx,dy,dz` |  | constant translation step dx,dy,dz in metres for linear and grid modes |
| `-offset-mode mode` | `independent` | linear mode: independent keeps copies on a line and turns each in place; object composes each copy's transform with the -offset/-relative, -rot-step and -scale-step step, so copies curl along an arc or spiral (Blender Object Offset) |
| `-radius metres` |  | radial distance in metres from -axis for radial and spiral modes |
| `-relative rx,ry,rz` |  | bounding-box-relative translation step rx,ry,rz for linear and grid modes (default 1,0,0 for linear and 1,1,1 for grid when neither -offset nor -relative is set) |
| `-rot-jitter rx,ry,rz` |  | seeded random per-copy Euler rotation amplitude rx,ry,rz in degrees (>= 0) |
| `-rot-step rx,ry,rz` |  | incremental Euler rotation rx,ry,rz in degrees applied per step |
| `-scale-jitter f` |  | seeded random per-copy uniform scale amplitude f in \[0, 1): each copy scales by a factor in \[1-f, 1+f\] |
| `-scale-step sx,sy,sz` |  | incremental scale multiplier sx,sy,sz applied per step (default 1,1,1) |
| `-seed seed` | `1` | deterministic PRNG seed for -jitter, -rot-jitter and -scale-jitter |
| `-separate-nodes` |  | export each copy as a named glTF node (copy\_000, copy\_001, ...) instead of merging into one mesh |
| `-start-cap file` |  | linear mode: mesh or scene file placed one step before the first copy, in its own coordinates |
| `-sweep degrees` | `360` | total angular sweep in degrees for radial mode (360 distributes copies evenly around a full circle; partial arcs span \[0, sweep\]) |
| `-turns revolutions` | `1` | number of full 360-degree revolutions for spiral mode |
| `-uv-offset du,dv` |  | per-copy UV shift du,dv added to TEXCOORD\_0 |

## kiln fontatlas

Bake a font into an alpha, SDF, MSDF or MTSDF glyph atlas, or a pixel font sheet into a bitmap font, with BMFont and msdf-atlas-gen layouts.

```sh
kiln fontatlas [flags] <font.ttf|.otf> | -image <sheet.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-baseline row` | `-1` | with -image, the row glyphs stand on, from 0 at the top of their cell (default the row most glyphs end on) |
| `-cell WxH` |  | with -image, cut the sheet into cells of WxH pixels |
| `-charset string` |  | characters: comma-separated presets (ascii, kana, latin1), code points and ranges such as 32-126 or U+3000-U+303F (default ascii unless -charset-file is set); with -image, in the order of the sheet's cells |
| `-charset-file file` |  | UTF-8 text file whose characters join the charset, with -image in the order they appear, line breaks left out |
| `-em-size pixels` | `32` | glyph scale in pixels per em |
| `-grid CxR` |  | with -image, split the sheet into CxR columns and rows of cells |
| `-image PNG` |  | build a bitmap font from this hand-drawn glyph sheet PNG instead of a font file, copying its pixels |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-label-color colour` | `#ffffff` | with -label-style, the text colour (CSS) |
| `-label-style file` |  | also write an NSGo Game label style file \<name>.labelstyle.yaml naming the atlas's font family at its baked size, checked by loading the font back through NSGo Game |
| `-letter-spacing pixels` | `1` | with -image, pixels added to each glyph's width for its advance |
| `-margin pixels` |  | with -grid or -cell, pixels around the cells |
| `-max-size pixels` | `2048` | maximum atlas width and height in pixels (16-8192) |
| `-monospace` |  | with -image, advance every glyph as far as the widest, narrower ones centred |
| `-name name` |  | base name of the output files (default: the font file's name) |
| `-out-dir directory` |  | output directory for \<name>.png, \<name>.fnt and \<name>.json (required) |
| `-padding pixels` | `1` | empty pixels between packed glyphs |
| `-pow2` |  | round the atlas up to power-of-two sides |
| `-preview text` |  | also write \<name>\_preview.png, this text drawn from the atlas at four times the em size |
| `-px-range pixels` | `4` | distance field range in pixels, across both sides of the outline; the shader needs it |
| `-separator #rrggbb` |  | with -image, the guide #rrggbb colour: without -grid or -cell the cells lie between its full rows and columns (default the top-left pixel's colour, or transparent gaps when that pixel is transparent); with them, background cleared from the cells |
| `-space-width pixels` | `-1` | with -image, the space's advance in pixels (default half the widest glyph, rounded up, plus -letter-spacing; the common advance with -monospace) |
| `-spacing pixels` |  | with -grid or -cell, pixels between cells |
| `-type type` | `msdf` | atlas type: alpha (coverage bitmap), sdf, msdf or mtsdf (msdf with the true SDF in alpha); with -image, pixel (hard-edged, the default) or alpha (soft edges kept) |

## kiln cloud

Generate procedural stylized and volumetric game sky cloud meshes.

```sh
kiln cloud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-detail level` | `2` | mesh subdivision level (1-4) |
| `-height metres` |  | target cloud height in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mood mood` |  | lighting palette mood: day, sunset, storm or alien (defaults to storm for storm-anvil, day otherwise) |
| `-normal-blend weight` | `0.75` | blend weight toward outward spherical canopy normals (0-1) |
| `-o .glb` |  | output .glb file (required), with the cloud mask (R sun-lit height, G thickness, B phase, A edge fade) in the \_CLOUD\_MASK VEC4 attribute instead of COLOR\_0, which alpha-blended parts keep as white with the edge fade in alpha |
| `-puff-count int` |  | number of cloud lobes or ribbons (1-96, 0 uses type default) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-storm-glow` |  | add internal emissive lightning glow veins (for storm-anvil thunderheads) |
| `-type type` | `cumulus` | cloud type: cumulus, cirrus, storm-anvil, stylized-puff, floating-ring or cloud-bank |
| `-width metres` |  | target cloud width or ring diameter in metres (0 uses type default) |

## kiln bevel

Apply Blender-style hard-surface edge or vertex bevel, shell solidify and face-weighted normals.

```sh
kiln bevel [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-affect target` | `edges` | bevel target: edges, or vertices to cut corners back by -width along their edges (Blender's Vertices affect; rounds flat panel corners with -segments > 1) |
| `-angle degrees` | `30` | dihedral angle threshold in degrees (0-180) above which sharp manifold edges are beveled |
| `-clamp-overlap` | `true` | clamp bevel width per part so beveled edges never self-intersect on short edges |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fill-rim` | `true` | with -solidify, stitch open boundary loops with UV-mapped rim quads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-beveled.glb) |
| `-offset f` | `-1` | solidify offset bias f in \[-1, 1\] (-1 inward, 0 centered, 1 outward) |
| `-segments N` | `1` | bevel profile segments N (1-4: 1 flat chamfer, 2-4 rounded circular arc) |
| `-solidify metres` |  | shell solidify thickness in metres (0 disables; > 0 thickens open sheets into closed solid volumes before beveling) |
| `-weighted-normals` | `true` | apply Blender-style face-weighted vertex normals so large flat faces stay exact while bevels shade smoothly |
| `-width metres` | `0.02` | bevel offset width in metres (0 disables edge beveling) |

## kiln subdiv

Subdivide meshes with Loop, Catmull-Clark or Simple subdivision, crease-angle preservation and optional Taubin volume-preserving smoothing.

```sh
kiln subdiv [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crease-angle degrees` | `180` | dihedral angle threshold in degrees (0-180) above which edges are marked as sharp creases; 180 smooths all edges |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `1` | subdivision levels (1-4) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-subdiv.glb) |
| `-scheme scheme` | `loop` | subdivision scheme: loop (smooth triangles with crease rules), catmull (quad reconstruction + Catmull-Clark) or simple (exact 1-to-4 midpoint split) |
| `-smooth iterations` |  | optional post-subdivision Taubin volume-preserving smoothing iterations (>= 0) |

## kiln fortress

Generate procedural medieval castle keeps, gatehouses, towers, curtain walls, barbicans and walled citadels.

```sh
kiln fortress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `fortress` | fortress piece: keep, gatehouse, corner-tower, curtain-wall, barbican, fortress |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size metres` |  | primary footprint or citadel span in metres (0 uses piece default) |
| `-theme theme` | `stone` | material theme: stone, sandstone, obsidian, snow |
| `-tower-height metres` |  | tower or keep height in metres (0 uses piece default) |
| `-wall-height metres` |  | curtain wall rampart height in metres (0 uses default) |

## kiln space

Generate procedural sci-fi space stations, orbital props, jump-gates, asteroids and spacecraft interiors.

```sh
kiln space [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive multiplier` | `1` | emissive intensity multiplier (0 disables glow and asteroid ore veins) |
| `-faction theme` | `federation` | faction hull theme: federation, industrial, empire, alien |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the asset |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `station-ring` | space asset type: station-ring, hangar-bay, satellite, solar-array, asteroid, jump-gate, cryo-pod, command-bridge |

## kiln animbake

Compress and optimize skeletal and morph animations in a .glb via uniform resampling, Douglas-Peucker/SLERP keyframe decimation, and static-track pruning.

```sh
kiln animbake [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip names` |  | optional comma-separated clip names to compress (default all clips) |
| `-drop-rest` |  | drop constant tracks whose value matches the node's rest pose within tolerance |
| `-fps Hz` |  | optional target uniform sample rate in Hz (e.g. 30 or 24); 0 keeps original timestamps |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), which may be the input (default \<input stem>.baked.glb) |
| `-pos-tol metres` | `0.001` | maximum translation error in metres for Douglas-Peucker keyframe decimation |
| `-quantize` |  | then store rotation keys as normalized int16 quaternions and morph weight keys as normalized 16-bit integers (core glTF, no extension); translation, scale and cubic-spline rotation keys stay float |
| `-rot-tol degrees` | `0.25` | maximum rotation error in degrees for SLERP Douglas-Peucker keyframe decimation |
| `-scale-tol tolerance` | `0.001` | maximum scale error tolerance for Douglas-Peucker keyframe decimation |
| `-strip-static` | `true` | collapse constant tracks down to a single 1-frame keyframe |
| `-weight-tol tolerance` | `0.002` | maximum morph weight error tolerance for Douglas-Peucker keyframe decimation |

## kiln boolean

Run a Blender-style two-mesh boolean modifier (difference, union, intersect) with cutter placement, cut-face material transfer, auto-UV and creased outward normals.

```sh
kiln boolean [flags] <base.glb> <cutter.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto-uv` | `true` | generate world-scale triplanar UVs on cut faces (and faces without UVs) |
| `-cut-color #RRGGBB` |  | sRGB hex color #RRGGBB for the cut-face material |
| `-cut-material name` |  | material slot name assigned to faces originating from the cutter surface |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `45` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<base>-\<op>.glb) |
| `-offset x,y,z` |  | cutter translation x,y,z in metres before applying the boolean |
| `-op operation` | `difference` | boolean operation: difference, union or intersect |
| `-recalc-normals` | `true` | recompute creased outward normals and glTF tangents on the result |
| `-repair` | `true` | automatically weld, orient and close non-watertight input meshes before boolean |
| `-rot rx,ry,rz` |  | cutter Euler rotation rx,ry,rz in degrees before applying the boolean |
| `-scale sx,sy,sz` |  | cutter scale sx,sy,sz or uniform float \`s\` before applying the boolean |
| `-uv-scale units/metre` | `1` | world-scale triplanar UV tiling factor in units/metre for -auto-uv |

## kiln matlib

Inspect, apply or swatch physically calibrated game PBR material presets on GLB assets.

```sh
kiln matlib [flags] [input.glb]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apply preset` |  | apply calibrated PBR preset to \<input.glb> (gold, silver, copper, bronze, iron, brushed-steel, chrome, titanium, rusted-iron, oak-wood, dark-walnut, stone, granite, marble, clay, leather, cloth, rubber, plastic-gloss, plastic-matte, clear-glass, frosted-glass, neon-cyan, neon-magenta, hologram, lava-glow, skin, eye, hair) |
| `-category category` |  | list: filter presets by category: metals, natural, scifi or character |
| `-emissive-scale multiplier` | `1` | apply/swatch: emissive intensity multiplier (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list physically calibrated PBR material presets and exit |
| `-o file` |  | output GLB file for -apply or -swatch |
| `-roughness-delta delta` |  | apply/swatch: additive roughness offset delta clamped to \[0, 1\] |
| `-slot name-or-index` |  | apply: target material slot name-or-index (default updates all slots) |
| `-swatch preset` |  | generate a lookdev shader-ball swatch GLB for preset |
| `-tint #RRGGBB` |  | apply/swatch: sRGB hex base color multiplier #RRGGBB or \`#RRGGBBAA\` |

## kiln rigik

Post-process humanoid animations with two-bone leg IK foot-locking, floor penetration clamping and head/torso look-at aim-IK.

```sh
kiln rigik [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-frames frames` | `3` | Hermite ease-in/out blend width in frames around each foot-lock window |
| `-clamp-floor` | `true` | clamp both feet at or above -floor-y on every frame |
| `-clip name` |  | animation clip name to post-process (default the first clip in the model) |
| `-floor-y metres` |  | floor plane Y coordinate in metres |
| `-fps N` | `30` | sample rate in frames per second N (1-240) |
| `-height-thresh metres` | `0.08` | maximum foot height above -floor-y in metres to detect stance contact |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-feet` | `true` | detect stance contact windows and pin feet with analytical two-bone leg IK to eliminate foot sliding |
| `-look-at x,y,z` |  | world-space x,y,z target point for head (70%) and neck/chest (30%) aim-IK within ±65 deg yaw and ±40 deg pitch, then the eye joints (LeftEye, RightEye, as kiln rig -face-bones eyes adds) within ±30 deg yaw and ±25 deg pitch |
| `-look-weight 0..1` | `0.8` | look-at aim-IK blend weight in 0..1 |
| `-name name` |  | output clip name, replacing any clip with that name (default the source clip's name) |
| `-o file` |  | output file (.glb) preserving meshes, skins, UVs and materials (default \<stem>.rigik.glb) |
| `-speed-thresh m/s` | `0.35` | maximum foot speed in m/s to detect stance contact |

## kiln glbopt

Optimize a GLB for game production: merge draw calls by PBR material, deduplicate vertices, strip degenerates/attributes and optimize vertex cache.

```sh
kiln glbopt [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache-opt` | `true` | reorder triangle indices (Forsyth LRU) and compact vertices in first-use order for GPU vertex cache locality |
| `-dedup-verts` | `true` | weld duplicate vertices whose position, normal, UV0, UV1 and color all match within epsilon |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ktx2-mips` | `true` | with -texture-format ktx2, write a full mip chain into each image |
| `-max-draw-calls n` |  | fail if optimized draw calls exceed n (0 disables) |
| `-max-joints n` |  | split skinned meshes so each skin, and so each draw's joint palette, has at most n joints, one node per palette on the shared skeleton (0 disables) |
| `-max-kb f` |  | fail if optimized GLB size exceeds f KB (0 disables) |
| `-max-texture pixels` |  | downscale every texture the .glb embeds so its longer side is at most pixels (16-16384), renormalising normal maps (0 keeps sizes) |
| `-max-verts n` | `65535` | split each primitive with more than n vertices into primitives of the same mesh within n, so every primitive takes 16-bit indices for WebGL1 and mobile GPUs and half the index memory (0 keeps primitives whole) |
| `-merge-by-material` | `true` | deduplicate identical PBR materials and merge compatible static primitives sharing a material into one draw call |
| `-meshopt` |  | compress the output's geometry, skin and animation buffers with EXT\_meshopt\_compression after every other pass, exactly for float data, which the file then lists as required, so its readers must decode it |
| `-meshopt-khr` |  | as -meshopt with KHR\_meshopt\_compression, its ratified successor, whose newer attribute codec compresses more but which fewer readers support |
| `-o file` |  | output GLB file (default out/\<name>-optimized.glb) |
| `-pos-eps metres` | `1e-05` | spatial position epsilon in metres for -dedup-verts |
| `-specular-aa` |  | with -texture-format ktx2, raise the roughness of each metallic-roughness image's mips by the variance of its material's normal map (Toksvig), so shiny normal-mapped surfaces stop shimmering at a distance; materials whose two textures use different UVs or share an image with other uses are reported and left alone |
| `-strip-colors` |  | strip vertex color attributes (COLOR\_0) |
| `-strip-degen` | `true` | remove zero-area and index-degenerate triangles and unreferenced vertices |
| `-strip-tangents` |  | strip vertex tangent attributes (TANGENT) |
| `-strip-uv2` |  | strip secondary UV channel (TEXCOORD\_1) |
| `-texture-format format` | `keep` | format of the .glb's textures: keep; png; jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at quality 90 and keeps normal maps and images with alpha PNG; or ktx2, which writes every PNG and JPEG map as Basis Universal UASTC behind a required KHR\_texture\_basisu, sRGB for base colour and emissive and linear for data maps, each side rounded to a multiple of 4 (UASTC is the only codec: NSGo Game's encoder cannot write ETC1S, and the extension allows no BC, ETC2 or ASTC) |

## kiln lowpoly

Convert a mesh into stylized flat-shaded low-poly game art with QEM decimation, facet jitter and baked per-face COLOR\_0 vertex colors.

```sh
kiln lowpoly [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-var strength` | `0.08` | per-face lightness and warmth variation strength in \[0, 1\] baked into COLOR\_0 |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-flat-shade` | `true` | split shared vertices per triangle and assign exact geometric face normals |
| `-gradient-bottom #RRGGBB` |  | optional #RRGGBB vertical gradient color at the bottom of the model |
| `-gradient-top #RRGGBB` |  | optional #RRGGBB vertical gradient color at the top of the model |
| `-jitter factor` |  | organic vertex perturbation factor scaled by local edge length (boundary and y=0 vertices stay pinned) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-lowpoly.glb) |
| `-palette-tint #RRGGBB` |  | optional #RRGGBB palette tint multiplied into baked face colors |
| `-ratio ratio` | `0.25` | triangle retention ratio in (0, 1\] when -target-tris is not set |
| `-roughness roughness` | `0.85` | matte stylized PBR roughness in \[0, 1\] |
| `-seed seed` | `1` | deterministic RNG seed for facet jitter and per-face color variation |
| `-target-tris N` |  | target triangle budget N (>0 overrides -ratio) |

## kiln voxelize

Convert a 3D mesh into greedy-meshed voxel art, a MagicaVoxel .vox or an NSGo Game voxel world with sampled colors, palette quantization and optional corner AO.

```sh
kiln voxelize [flags] <model.glb|.gltf|.obj|.stl|.vox>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-baked-ao` |  | bake 4-neighbor corner ambient occlusion into COLOR\_0 to darken concave voxel creases |
| `-chunk-size N` | `16` | a .voxel.yaml world's chunk edge in blocks N, a power of two from 4 to 64 |
| `-greedy` | `true` | merge coplanar adjacent visible voxel faces of matching color into maximal rectangular quads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material-by color` | `color` | how a .voxel.yaml world's blocks share a materialId: color gives each block its own, kind one per MagicaVoxel material type (diffuse 1, metal 2, glass 3, emit 4) |
| `-materials dir` |  | dir for a .voxel.yaml world's NSGo material files, \<materialId>.material.yaml each (default \<world>.materials beside the world) |
| `-nonsolid #rrggbb` |  | comma-separated #rrggbb colours whose .voxel.yaml blocks are nonSolid, out of collision and default raycasts |
| `-o file` |  | output file: voxel art .glb, a MagicaVoxel .vox of the voxels and a palette of at most 255 colours, or an NSGo Game voxel world .voxel.yaml with one block type per colour (default out/\<name>-voxel.glb) |
| `-palette N` |  | quantize voxel colors into at most N palette entries via median-cut + k-means (0 preserves exact colors, max 256) |
| `-res N` | `32` | voxel grid resolution N along the longest bounding axis (2-256) |
| `-solid` | `true` | flood-fill enclosed interior voxels so solid models have zero hollow backfaces |
| `-voxel-size units` |  | a .voxel.yaml world's block edge in world units (default a mesh's voxel cell in metres, 1 for a .vox) |

## kiln udim

Pack multi-tile UDIM UV layouts (1001..100N) by material or island area, audit UDIM integer boundary crossings, collapse a single tile or split multi-UDIM geometry into per-tile meshes.

```sh
kiln udim [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-audit` |  | audit TEXCOORD\_0 UVs for UDIM tile occupancy, coverage and integer boundary crossings (exits non-zero when crossings exist) |
| `-collapse-tile tile` |  | extract a single UDIM tile (e.g. 1001, 1002) and normalize its UVs back into \[0,1\]^2 |
| `-equalize-td` |  | equalize texel density across all UDIM tiles during -pack |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin margin` | `0.01` | UV-space margin in \[0, 0.25) between packed islands and UDIM tile borders |
| `-max-tiles tiles` | `4` | maximum number of UDIM tiles (1-100) for -pack |
| `-o file` |  | output GLB file when modifying geometry or UVs (default out/\<name>-udim.glb) |
| `-pack` |  | auto-assign and pack TEXCOORD\_0 UV islands into UDIM tiles (1001..100N) |
| `-split-by mode` | `auto` | island grouping mode for -pack: material, island or auto |
| `-split-meshes` |  | split multi-UDIM geometry into one mesh and material per UDIM tile with UVs normalized to \[0,1\]^2 |

## kiln arena

Generate a procedural boss-fight or symmetric PvP combat arena (.glb + gameplay sockets + optional .scene.yaml).

```sh
kiln arena [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cover 0..1` | `0.5` | tactical cover density 0..1 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `18` | arena playable radius in metres (8-64) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with mood lighting and overview camera |
| `-seed seed` | `1` | deterministic RNG seed |
| `-spawns N` | `4` | symmetric spawn point count N (2-16) |
| `-type layout` | `colosseum` | arena layout: colosseum, courtyard, temple-ring, scifi-deck, lava-pit, rooftop |

## kiln ecosystem

Scatter a multi-layer procedural ecosystem onto a terrain mesh (.scene.yaml + GPU manifest).

```sh
kiln ecosystem [flags] <terrain.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density multiplier` | `1` | placement density multiplier (0.1-5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-instances instances` | `500` | maximum total scattered instances across all layers (1-50000) |
| `-out-dir directory` | `./ecosystem` | output directory for ecosystem.scene.yaml, ecosystem.json and prototype GLBs |
| `-preset preset` | `temperate-forest` | ecological preset: temperate-forest, alpine-meadow, arid-scrub, swamp-marsh, boreal-taiga, tropical-jungle |
| `-seed seed` | `42` | deterministic RNG seed |
| `-water-level metres` |  | waterline Y elevation in metres; excludes submerged terrain below this height |

## kiln shrinkwrap

Wrap a source mesh onto a target surface using a Blender-style Shrinkwrap modifier (nearest, project, outside, inside) with BVH acceleration, offset, blend and normal transfer.

```sh
kiln shrinkwrap [flags] <source.glb> <target.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis direction` | `normal` | raycast direction for -mode project: +x, -x, +y, -y, +z, -z or normal |
| `-blend factor` | `1` | blend factor in \[0, 1\] between original and wrapped positions (1 = full conform) |
| `-both-sides` |  | in -mode project, cast rays in both +axis and -axis directions and keep the nearest hit |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `45` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` |  | maximum snap or projection distance in metres (0 = unlimited) |
| `-mode mode` | `nearest` | wrap mode: nearest, project, outside or inside |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<source>-shrinkwrap.glb) |
| `-offset metres` | `0.002` | surface standoff distance in metres along the target normal (positive = outward) |
| `-recalc-normals` |  | recompute smooth/creased normals and tangents after wrapping |
| `-transfer-normals` |  | blend/copy target surface normals at hit points onto wrapped vertices |

## kiln wrap

Wrap a rigged template onto a scan, sculpt or generated mesh, as R3DS Wrap does: align it by landmark pairs or principal axes, fit it with non-rigid ICP from stiff to loose and project it onto the target, keeping the template's topology, UVs, skin weights, morph targets and skeleton, whose joints and inverse bind matrices are re-fitted to the new shape.

```sh
kiln wrap [flags] <template.glb> <target.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align mode` | `auto` | rigid and scale alignment mode: auto (landmarks when three or more pairs fix a rotation, else pca), landmarks, pca (principal axes, then iterated closest points) or none |
| `-auto-landmarks kind` | `none` | add landmark pairs found on both meshes: kind none or humanoid (the joint landmarks kiln rig's fit detects on a humanoid standing along +Y facing +Z) |
| `-bake-size N` | `1024` | baked texture size N in texels for -bake-texture (power of two in 64..4096) |
| `-bake-texture` |  | bake the target's base colour onto the template's UVs, as kiln bakemaps -maps basecolor does |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-landmarks file` |  | \*.landmarks.yaml file of template and target point pairs that must meet (kiln spec landmarks) |
| `-max-angle degrees` | `60` | reject a correspondence whose normals differ by more than this many degrees |
| `-max-dist metres` |  | reject a correspondence farther than this many metres (0 sets the limit from the fit's own spread) |
| `-o file` |  | output .glb file (default out/\<template>-wrap.glb) |
| `-project factor` | `1` | how far the final pass moves the fitted surface onto the target, a factor from 0 (none) to 1 |
| `-smooth N` | `3` | smoothing passes N the final projection spreads its move over, so the template's triangles keep their shape (0-100) |
| `-steps N` | `8` | stiffness steps N between -stiffness's start and end (1-64) |
| `-stiffness start,end` | `40,0.5` | start,end of the non-rigid fit's stiffness schedule, stiff to loose; lower ends follow finer detail |

## kiln wire

Convert mesh edges into 3D wireframe struts, trusses and cages.

```sh
kiln wire [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#b8c4d0` | wireframe material sRGB hex colour #RRGGBB |
| `-emissive f` |  | wireframe emissive intensity multiplier f (>= 0) scaled by -color for glowing hologram wireframes |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-joints` | `true` | place spherical joint hubs at every vertex where struts meet so angled junctions have no gaps |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic f` | `0.6` | wireframe material PBR metallic factor f in \[0, 1\] |
| `-min-angle degrees` |  | optional crease angle filter in degrees (0-180): only turn edges sharper than this angle into struts |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-wire.glb) |
| `-replace` | `true` | replace the original surface with the 3D wireframe; false keeps the surface underneath with a distinct wireframe material slot |
| `-roughness f` | `0.35` | wireframe material PBR roughness factor f in \[0, 1\] |
| `-sides N` | `6` | cross-section side count N (3-32: 4 square beams, 6 hexagonal struts, 8 smooth pipes) |
| `-skip-diagonals` | `true` | reconstruct coplanar quads and skip internal coplanar quad diagonals |
| `-thickness metres` | `0.015` | strut cross-section radius in metres (> 0) |

## kiln pathplace

Place level assets evenly along a 3D Catmull-Rom spline with tangent alignment, side offsets, and scene/manifest output.

```sh
kiln pathplace [flags] <asset.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-tangent` | `true` | orient asset yaw along the horizontal curve tangent |
| `-closed` |  | close the spline into a seamless loop |
| `-count N` |  | exact number N of evenly spaced placement stations along the spline (excludes -spacing) |
| `-face-inward` |  | rotate left/right side assets to face toward the spline centerline |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest .json` |  | optional .json file to export engine-ready instance TRS list |
| `-o .scene.yaml` |  | output .scene.yaml file (required) |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z Catmull-Rom spline control points (required) |
| `-pos-jitter +/-metres` |  | uniform random XZ position jitter range +/-metres |
| `-scale-range min,max` | `1,1` | uniform random scale min,max (e.g. 0.9,1.15) |
| `-scene-in .scene.yaml` |  | existing .scene.yaml file to append placed instances into without losing existing objects |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-side mode` | `center` | lateral placement mode: center, left, right, both, alternate |
| `-side-offset metres` | `2.5` | perpendicular distance in metres from the spline centerline when -side is not center |
| `-spacing metres` | `4` | exact arc-length distance in metres between placement stations (excludes -count) |
| `-yaw-jitter +/-deg` |  | uniform random yaw jitter range +/-deg |
| `-yaw-offset degrees` |  | constant additional yaw in degrees applied to every instance |

## kiln daylight

Generate 24-hour solar ephemeris, sky, fog and exposure keyframe curves and optional time-of-day scene snapshots.

```sh
kiln daylight [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome biome` | `temperate` | atmospheric biome: temperate, desert, arctic, tropical, alien |
| `-day-of-year N` | `172` | ordinal day of the year N (1-365; 172 is summer solstice) |
| `-format format` | `kiln` | curve file format: kiln (keyframe JSON) or nsgo (NSGo Game daynight.v1 YAML gradient) |
| `-hour hour` | `12` | single local solar hour (0-24) to evaluate instead of a full cycle |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lat degrees` | `35` | observer latitude in degrees (-90 to 90) |
| `-list` |  | list available daylight biomes and exit |
| `-o file` |  | output curve file (default out/daynight.json, or out/daynight.yaml for -format nsgo, when no scene output or -json is set; '-' writes the curve to stdout) |
| `-scene-in file` |  | input scene YAML file to stamp with time-of-day sun, moon, sky, fog and exposure |
| `-scene-out file` |  | output scene YAML file for a single time-of-day snapshot (requires -scene-in) |
| `-scenes-dir directory` |  | output directory for multi-hour tod\_XXh.scene.yaml snapshots (requires -scene-in) |
| `-steps N` | `24` | number of evenly spaced keyframes N across 0-24h (1-1440) |

## kiln rootmotion

Extract root motion, convert clips to in-place loops, bake a velocity and yaw rate back onto an in-place clip, or write per-frame XZ velocity and yaw-rate curves from an animated .glb.

```sh
kiln rootmotion [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | animation clip name to process (default the first clip in the model) |
| `-curve file` |  | optional output file (.json) for the per-frame velocity and yaw-rate curve manifest |
| `-fps Hz` |  | optional uniform sample rate in Hz (0 keeps original keyframes, max 240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-xz` | `true` | strip or extract horizontal XZ travel |
| `-lock-y` |  | strip or extract vertical Y travel (default false preserves natural walk bounce) |
| `-lock-yaw` |  | strip or extract Y-axis yaw heading rotation |
| `-match-curves curves` |  | comma-separated distance-matching curves the -curve manifest and -json add to each sample, for engines to match a transition by: distance-to-stop (the hips' ground travel before they come to rest, for stops), distance-from-start (their travel so far, for starts) and remaining-turn (the degrees they still turn, for turns and pivots) |
| `-mode mode` | `inplace` | processing mode: inplace (strip travel), extract (transfer to Root bone), bake (add -velocity and -yaw-rate travel back), or curve (read-only analysis) |
| `-o file` |  | output file (.glb) for inplace, extract and bake modes (default \<stem>.inplace.glb, \<stem>.rootmotion.glb or \<stem>.baked.glb) |
| `-root-bone name` |  | source hips or root bone name (default auto-detected via rig bone map) |
| `-target-root name` | `Root` | ground-level root bone name created or reused in -mode extract; -mode bake moves it when it is an ancestor of the hips, otherwise the hips |
| `-velocity x,y,z` |  | bake: world travel x,y,z in m/s added to the clip, turning with -yaw-rate |
| `-yaw-rate degrees` |  | bake: heading turn in degrees per second added around the hips' starting ground point |

## kiln scaffold

Generate procedural industrial factory, refinery, scaffolding, pipeline, and machinery props.

```sh
kiln scaffold [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path showcasing the asset |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-tiers N` | `2` | vertical tier count N for multi-tier presets (1-8) |
| `-type preset` | `scaffolding` | industrial asset preset: scaffolding, storage-tank, generator, conveyor, pipe-rack, silo, pallet-stack, control-panel |
| `-weathered factor` | `0.35` | rust/grime weathering factor in \[0, 1\] |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln island

Generate a procedural coastal island or archipelago (.glb + optional .scene.yaml).

```sh
kiln island [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-foliage density` | `0.5` | dry-land foliage and rock scatter density in \[0, 1\] |
| `-height metres` | `16` | peak elevation in metres (1-200) |
| `-islets count` | `2` | satellite islet count around the main island (0-8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `45` | main island radius in metres (8-500) |
| `-resolution N` | `64` | grid cells per axis N (clamped 16-160) |
| `-scene .scene.yaml` |  | optional companion NSGo Game v4 .scene.yaml path with scattered foliage, rocks and coastal lighting |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type preset` | `tropical` | island preset: tropical, volcanic, nordic, atoll, rocky-crag |

## kiln stall

Generate procedural medieval/fantasy marketplace stalls, merchant carts, and bazaar props.

```sh
kiln stall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override stall or bazaar depth in metres (0 uses preset default) |
| `-goods 0..1` | `0.7` | goods fullness 0..1 for crates, bottles, rugs, and props |
| `-height metres` |  | override stall or bazaar height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `warm` | color palette: warm, royal, desert, rustic, emerald |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with golden-hour market lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `produce-stall` | marketplace preset: produce-stall, weapon-stall, potion-stall, fabric-stall, merchant-cart, barrel-cluster, bazaar-tent, market-square |
| `-width metres` |  | override stall or bazaar width in metres (0 uses preset default) |

## kiln graveyard

Generate procedural gothic graveyard props, tombstones, crypts, iron fences, dead trees and cemetery plots.

```sh
kiln graveyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with moonlit foggy gothic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `headstone` | graveyard preset: headstone, obelisk, crypt, iron-fence, cemetery-gate, stone-coffin, dead-tree, cemetery-plot |
| `-weathered amount` | `0.5` | weathering, moss tint, tilt and stone roughness amount (0..1) |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln mine

Generate procedural underground mine shafts, portals, ore veins and mining machinery props (.glb + optional .scene.yaml).

```sh
kiln mine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | depth override in metres (omit for preset default) |
| `-height metres` |  | height override in metres (omit for preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-ore variant` | `gold` | ore mineral variant: gold, iron, crystal, coal, mithril |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with underground lantern lighting and camera framing |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type preset` | `mine-portal` | mine preset: mine-portal, timber-frame, ore-vein, mine-hoist, ore-cart-dump, rail-switch, explosive-crate, mine-chamber |
| `-width metres` |  | width override in metres (omit for preset default) |

## kiln ship

Generate procedural ships, boats and naval vessels (.glb + optional open-sea .scene.yaml).

```sh
kiln ship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall hull length in metres (0 uses the preset default: 24 galleon, 16 longship, 9 fishing-boat, 18 cargo-barge, 15 patrol-gunboat, 4.2 rowboat) |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `classic` | hull, trim and sail color palette: classic, pirate, royal, nordic, naval |
| `-sails state` | `full` | sail deployment state on sailing vessels: full, furled, none |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with open-sea lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `galleon` | vessel type: galleon, longship, fishing-boat, cargo-barge, patrol-gunboat, rowboat |
| `-waterline` |  | align the hull waterline to Y=0 so the vessel floats on a Y=0 sea plane (false grounds the keel at Y=0) |

## kiln sewer

Generate procedural modular underground sewer tunnels, culverts, sluice gates, grates, pipes and cisterns.

```sh
kiln sewer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (0 uses preset default) |
| `-height metres` |  | optional height override in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with underground sewer lighting and framing |
| `-seed seed` | `1` | deterministic RNG seed |
| `-style style` | `brick` | masonry/concrete PBR style: brick, concrete, ancient-stone |
| `-type preset` | `tunnel-straight` | modular sewer preset: tunnel-straight, tunnel-corner, tunnel-junction, sluice-gate, drain-grate, pipe-cluster, manhole-shaft, sewer-cistern |
| `-water mode` | `murky` | drainage liquid mode: murky, slime, dry |
| `-width metres` |  | optional width override in metres (0 uses preset default) |

## kiln mech

Generate procedural articulated combat mechs and sci-fi walkers (.glb + articulated joints + optional .scene.yaml).

```sh
kiln mech [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height metres` |  | optional overall height override in metres (0 uses class default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `military` | armor/frame/visor palette: military, desert, arctic, hazard, crimson, obsidian |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with dramatic hangar lighting and hero low-angle framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type class` | `assault` | mech class: scout, assault, siege, industrial, spider-walker, sentinel |
| `-weapons loadout` | `standard` | weapon loadout: standard, heavy, melee, unarmed |

## kiln spring

Bake damped spring-bone secondary motion (hair, tails, capes, chains, ears, antennas) onto an animated .glb.

```sh
kiln spring [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones patterns` |  | comma-separated bone patterns (names, substrings, or globs like Tail,Hair\_\*; default auto-detects secondary-motion chains) |
| `-clip name` |  | animation clip name to bake (default the first clip in the model) |
| `-damping 0..1` | `0.25` | velocity damping drag in 0..1 |
| `-fps N` | `30` | bake sample rate in frames per second N (1-240) |
| `-gravity m/s^2` | `-9.81` | vertical gravity acceleration along world Y in m/s^2 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` | `true` | run a 1-cycle warm-up pre-roll and close residual seam so cyclic animations loop cleanly |
| `-max-angle degrees` | `45` | maximum angular swing deflection from rest direction in degrees (0-180) |
| `-o file` |  | output file (.glb) with baked spring-bone rotation keyframes (default \<stem>.spring.glb) |
| `-preset preset` |  | physics preset: hair, tail, cape, chain, antenna, stiff (explicit flags override preset values) |
| `-stiffness 0..1` | `0.35` | spring restoring stiffness in 0..1 |
| `-substeps N` | `4` | fixed physics substeps per frame N (1-64) |
| `-wind x,y,z` |  | optional constant world-space wind acceleration x,y,z in m/s^2 |

## kiln perf

Profile static scene or GLB performance metrics (triangles, draw calls, VRAM, bones, lights) against platform budgets, or a kiln partition level's streamed memory along a player path.

```sh
kiln perf [flags] <scene.yaml|asset.glb|chunks.json>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-eye-height height` | `1.7` | chunks.json: camera height above each path point |
| `-format format` |  | chunks.json: GPU texture format bc7, bc1, astc4, astc6 or rgba8 (default astc4 for mobile and vr, bc7 otherwise) |
| `-fov degrees` | `60` | chunks.json: vertical field of view in degrees |
| `-from x,y,z` |  | chunks.json: navmesh path start x,y,z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-bones count` |  | override maximum bone count per rig (0 uses preset) |
| `-max-draws count` |  | override maximum draw call count (0 uses preset) |
| `-max-tris count` |  | override maximum instanced triangle count (0 uses preset) |
| `-max-vram-mb MB` |  | override maximum VRAM budget in MB (0 uses preset) |
| `-navmesh file` |  | chunks.json: kiln navmesh -o JSON file to walk the shortest path on from -from to -to |
| `-o file` |  | write the full JSON performance report to file |
| `-path file` |  | chunks.json: player path JSON file, an array of \[x,y,z\] points or an object with points or waypoints (default: each chunk's floor centre) |
| `-radius radius` |  | chunks.json: load radius; a chunk is resident while its bounds are this close to the player, in XZ for 2d partitions (0 uses the chunk size) |
| `-resolution WxH` | `1920x1080` | chunks.json: screen WxH the required mips are computed for |
| `-step distance` |  | chunks.json: distance between samples along the path (0 is a quarter of the chunk size) |
| `-strict` |  | return a non-zero exit code when any budget is exceeded |
| `-target preset` | `desktop` | target platform budget preset: mobile, web, vr, console or desktop |
| `-to x,y,z` |  | chunks.json: navmesh path end x,y,z |
| `-top N` | `5` | number of top offenders to list per category N |

## kiln tavern

Generate procedural medieval tavern and inn interior assets (bar counters, hearths, feast tables, wine racks, chandeliers, booths, keg stands, and tavern hall dioramas).

```sh
kiln tavern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clutter density` | `0.7` | prop clutter density in \[0, 1\] (tankards, bottles, candles, plates, casks) |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with warm hearth and candlelight framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `rustic` | material and wood style: rustic, noble, nordic, coastal |
| `-type preset` | `bar-counter` | tavern interior preset: bar-counter, hearth-fireplace, feast-table, wine-rack, wheel-chandelier, tavern-booth, keg-stand, tavern-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln crystal

Generate procedural fantasy crystal clusters, geodes, runestones, magic portals and arcane props.

```sh
kiln crystal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `amethyst` | mineral and arcane color: amethyst, azure, emerald, crimson, amber, frost, void |
| `-glow intensity` | `1.2` | emissive glow intensity (0..3; 0 disables crystal core, rune, and vortex glow) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with moody arcane cavern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-shards spires` | `7` | number of crystal spires or orbiting shards (1..64) |
| `-type preset` | `cluster` | crystal or arcane prop preset: cluster, geode, runestone, magic-portal, floating-obelisk, mana-lantern, ley-pylon |

## kiln siege

Generate procedural medieval/fantasy siege engines and war machines.

```sh
kiln siege [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `oak` | material palette: oak, ironclad, royal, burnt |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with dramatic battlefield lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-state state` | `armed` | mechanical combat state: armed, fired, resting |
| `-type preset` | `catapult` | siege engine preset: catapult, trebuchet, battering-ram, siege-tower, ballista, mantlet-shield, cannon-battery |

## kiln cyber

Generate procedural cyberpunk neon billboards, vending kiosks, HVAC units, holo terminals, barricades, rooftop dishes, noodle bars and neon alleys.

```sh
kiln cyber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-glow multiplier` | `1.8` | emissive strength multiplier for neon tubes and holograms (0..4) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-neon palette` | `duo` | emissive neon accent palette: cyan, magenta, amber, lime, crimson, duo |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with dark neon-night cyber lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `neon-billboard` | cyberpunk asset preset: neon-billboard, vending-kiosk, hvac-unit, holo-terminal, cyber-barricade, rooftop-dish, noodle-bar, neon-alley |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln rigcheck

Audit game-engine rig/skinning integrity and optionally auto-repair vertex weights.

```sh
kiln rigcheck [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fix` |  | repair vertex skin weights and write the fixed .glb to -o |
| `-humanoid` |  | warn when core humanoid bones are missing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-bones N` | `128` | maximum allowed bone count N (e.g. 64 for mobile, 128 for desktop) |
| `-o file` |  | output file (.glb) when -fix is set |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-strict` |  | exit non-zero when rig status is fail (for CI gating) |
| `-tolerance tolerance` | `0.001` | vertex weight sum normalization tolerance |

## kiln temple

Generate procedural ancient temples, step pyramids, colonnades, sanctum altars, torii gates, pagodas and pylon gates.

```sh
kiln temple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override temple depth in metres (0 uses preset default) |
| `-height metres` |  | override temple height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with golden-hour sunlit monumental lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `sandstone` | stone/timber/trim material style: sandstone, marble, jade-stone, crimson-wood, obsidian |
| `-tiers count` | `4` | number of terraces on step-pyramid or stories on pagoda count (1..12) |
| `-type preset` | `step-pyramid` | temple architecture preset: step-pyramid, colonnade, sanctum-altar, torii-gate, pagoda, pylon-gate, temple-courtyard |
| `-weathered amount` | `0.3` | moss tint, age darkening and stone roughness variation amount (0..1) |
| `-width metres` |  | override temple width in metres (0 uses preset default) |

## kiln solidify

Thicken open or thin surface meshes into watertight 3D shells (Blender Solidify modifier).

```sh
kiln solidify [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-even` | `true` | Blender Even Thickness mode: scale corner displacement by 1/max(cos(theta), 0.25) to preserve uniform wall thickness |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-flip-normals` |  | invert output triangle winding and recomputed outward normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `simple` | Blender Solidify mode: simple offsets each vertex along its averaged normal; complex splits vertices where three or more faces meet, solving each wedge's offset planes so every face keeps the thickness and the shell stays closed (implies -even) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-solidify.glb) |
| `-offset f` | `-1` | shell placement bias f in \[-1, 1\] (-1 extrudes inward, 0 centers equally, +1 extrudes outward) |
| `-only-rim` |  | emit only the boundary rim strip (omits outer and inner shells) |
| `-rim` | `true` | stitch open boundary half-edges between the outer and inner shells with UV-mapped rim quads |
| `-thickness metres` | `0.02` | shell wall thickness in metres (must be > 0) |

## kiln smooth

Smooth meshes with Blender-style Taubin, Laplacian, or HC volume-preserving filters, or sharpen their detail, without shrinking silhouettes or cracking UV seams.

```sh
kiln smooth [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha weight` | `0.1` | original-position anchor weight in \[0, 1\] for -mode hc |
| `-axes xyz` | `xyz` | subset of xyz axes to allow vertex movement along (e.g. y for terrain height smoothing) |
| `-beta weight` | `0.5` | volume push-back weight in \[0, 1\] for -mode hc |
| `-factor factor` | `0.5` | smoothing strength factor in \[0, 1\] |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `60` | crease angle threshold in degrees (0-180) when recalculating normals |
| `-iterations iterations` | `5` | smoothing iterations (1-200) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode algorithm` | `taubin` | smoothing algorithm: taubin (volume-preserving lambda/mu), laplacian (cotangent-weighted), hc (Vollmer-Mencl-Muller corrective smooth), or sharpen (the inverse: exaggerate detail away from a Taubin low-pass by -factor) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-smooth.glb) |
| `-pin-boundaries` | `true` | lock open mesh boundary vertices so tile borders and hems stay exact |
| `-preserve-volume` |  | apply global post-pass volume restoration scaling around centroid for closed shells |
| `-recalc-normals` | `true` | recompute smooth/hard-angle unit normals and glTF tangents after smoothing |

## kiln displace

Displace mesh vertices with procedural 3D noise (fbm, ridged, voronoi, wave, cellular) or a PNG heightmap texture while keeping UV seams watertight.

```sh
kiln displace [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-direction direction` | `normal` | displacement direction: normal, x, y, z or radial |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `60` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-midlevel value` | `0.5` | neutral height value in \[0, 1\] producing zero displacement (\< carves inward, > pushes outward) |
| `-noise mode` | `fbm` | procedural 3D noise mode: fbm, ridged, voronoi, wave or cellular |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-displace.glb) |
| `-octaves count` | `4` | octave count for procedural 3D noise (1-16) |
| `-pin-boundaries` |  | keep open mesh boundary edges fixed at their original positions |
| `-recalc-normals` | `true` | recompute unit normals and glTF tangents after displacement |
| `-scale frequency` | `2` | spatial frequency for procedural 3D noise (> 0) |
| `-seed seed` | `1` | deterministic seed for procedural 3D noise |
| `-strength metres` | `0.1` | displacement amplitude in metres |
| `-texture file` |  | external PNG heightmap file sampled in UV space (TEXCOORD\_0, Rec.709 luminance); mutually exclusive with -noise |
| `-uv-scale scale` | `1` | UV tiling scale for -texture heightmap sampling (> 0) |

## kiln farm

Generate procedural rural farm, barn, windmill, well, scarecrow, haystack, farm cart, crop plot, and farmstead diorama assets.

```sh
kiln farm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crop crop` | `wheat` | crop variety for crop-plot, farm-cart, and farmstead crop: wheat, pumpkin, cabbage |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with sunny golden countryside lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `classic` | architectural and seasonal material style: classic, medieval, nordic, autumn |
| `-type preset` | `barn` | rural farm preset: barn, windmill, well, scarecrow, haystack, farm-cart, crop-plot, farmstead |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln vcol

Bake Blender-style vertex colors and game-shader masks (height, ao, slope, wind, curvature, island) into glTF COLOR\_0 with single-channel packing.

```sh
kiln vcol [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bottom-color #rrggbb` |  | optional #rrggbb tint at min Y for -mode height |
| `-channel channel` | `rgba` | target COLOR\_0 channel: rgba, r, g, b or a |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 (>= 0) |
| `-invert` |  | invert baked values (1 - v) after contrast |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `height` | baking mode: height, ao, slope, wind, curvature or island |
| `-o .glb` |  | required output .glb path |
| `-radius distance` |  | maximum AO ray distance in metres (0 = auto 20% of mesh diagonal) |
| `-samples count` | `16` | hemisphere ray count per vertex for -mode ao |
| `-slope-softness softness` | `0.5` | transition softness (> 0) for -mode slope |
| `-slope-threshold threshold` | `0.5` | normal.Y threshold in \[-1, 1\] for -mode slope |
| `-top-color #rrggbb` |  | optional #rrggbb tint at max Y for -mode height |

## kiln lab

Generate procedural sci-fi research lab equipment, cryo-pods, server racks and bio-containment kits.

```sh
kiln lab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-glow intensity` | `1.5` | emissive glow intensity (0..3) for bio-fluid, holograms and status LEDs |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with cool clinical sci-fi lab lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `clean-white` | lab material and lighting theme: clean-white, clinical-teal, dark-ops, amber-hazard, bio-green |
| `-type preset` | `cryo-pod` | sci-fi lab asset preset: cryo-pod, server-rack, bio-tank, holo-table, med-bay, lab-bench, containment-door, research-bay |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln loot

Generate procedural RPG dungeon interactive loot props and clutter (chests, mimics, alchemy tables, bookshelves, weapon racks, braziers, cages, and treasure vaults).

```sh
kiln loot [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with moody torchlit dungeon framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-state state` | `open` | interactive prop state: closed, open, looted |
| `-tier tier` | `rare` | rarity tier controlling metal trim and arcane glow: common, rare, epic, legendary |
| `-type preset` | `treasure-chest` | dungeon loot preset: treasure-chest, mimic-chest, alchemy-table, bookshelf, weapon-rack, brazier, iron-cage, treasure-vault |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln planar

Dissolve coplanar interior edges and collinear boundary vertices (Blender Planar Decimate).

```sh
kiln planar [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `5` | maximum dihedral angle in degrees (0-180) between coplanar triangles |
| `-collinear-angle degrees` | `1` | maximum boundary turning angle in degrees (0-180) for dissolving collinear boundary vertices |
| `-delimit-uv` | `true` | preserve UV seams and non-linear UV boundaries across planar regions |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-planar.glb) |
| `-recalc-normals` |  | recompute area-weighted vertex normals after planar decimation |

## kiln uvchecker

Generate Blender-style UV test grid, color grid, radial and coordinate gradient textures.

```sh
kiln uvchecker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-labels` | `true` | draw crisp alphanumeric tile coordinate labels (A1, B1, ...) in color-grid and uv-grid |
| `-o .png` |  | output .png file (required) |
| `-size pixels` | `1024` | square PNG width and height in pixels (64-4096) |
| `-subtiles N` | `4` | fine sub-checker divisions per macro tile N (1-8) |
| `-tiles N` | `8` | macro grid tiles per axis N (2-32) |
| `-type style` | `color-grid` | UV diagnostic grid style: color-grid, uv-grid, radial, gradient |

## kiln screw

Generate Blender-style lathe rotational surfaces and helical screw coils from 2D profiles or presets.

```sh
kiln screw [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `360` | sweep angle per iteration in degrees (> 0; supports partial arcs like 180 or 270) |
| `-axis axis` | `y` | revolution axis: y, x, or z |
| `-cap-ends` | `true` | cap open top/bottom rings at r > 0 and partial-angle or helical end faces |
| `-color #RRGGBB` |  | optional sRGB hex material tint #RRGGBB overriding the preset material colour |
| `-hard-angle degrees` | `45` | profile corner crease angle threshold in degrees (0-180) when -smooth-normals is enabled |
| `-iterations turns` | `1` | number of revolution turns (clamped 1-32; defaults to 4 for spring-coil) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic f` |  | optional PBR metallic factor f in \[0, 1\] overriding the preset material |
| `-o .glb` |  | output .glb file (required) |
| `-preset preset` | `chalice` | built-in lathe/helical profile preset (ignored when -profile is set): chalice, amphora, pillar, bottle, cannon, chess-pawn, nozzle, lamp-post, spring-coil |
| `-profile r,y` |  | custom semicolon-separated 2D r,y profile points in metres (e.g. "0.5,0;0.3,0.5;0.4,1.0") |
| `-roughness f` |  | optional PBR roughness factor f in \[0, 1\] overriding the preset material |
| `-screw metres` |  | axial translation per turn in metres for helical coils/threads (defaults to 0.35 for spring-coil) |
| `-smooth-normals` | `true` | smooth radial and profile normals with crease preservation at sharp profile corners |
| `-steps N` | `24` | angular segments N per turn (clamped 3-128) |

## kiln normalxfer

Transfer or generate custom split vertex normals from a source proxy mesh (nearest-surface, nearest-vertex) or stylized foliage projection (radial, hemisphere) with tangent recalculation.

```sh
kiln normalxfer [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend factor` | `1` | spherical blend factor in \[0, 1\] between original and transferred normals (1 = full transfer) |
| `-center x,y,z` |  | optional x,y,z center override for radial or hemisphere mode (defaults to bounding-box center, or bottom-center for hemisphere) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` |  | maximum distance in metres from the source proxy beyond which vertices keep their original normals (0 = unlimited) |
| `-mode mode` |  | normal transfer mode: nearest-surface, nearest-vertex, radial or hemisphere (default nearest-surface with -source, else radial) |
| `-o file` |  | required output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz |
| `-recalc-tangents` | `true` | recompute glTF tangents so normal maps align with the new custom normals |
| `-source file` |  | source proxy mesh file for nearest-surface or nearest-vertex normal transfer |
| `-up-bias bias` | `0.35` | upward +Y bias for hemisphere foliage shading mode |

## kiln merge

Join two or more GLB assets into one optimized GLB with optional row/grid layout, PBR material deduplication, and draw-call batching by material.

```sh
kiln merge [flags] <a.glb> <b.glb> [more.glb...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center` |  | center the final combined mesh X and Z around 0 |
| `-dedup-materials` | `true` | deduplicate identical PBR materials (including embedded texture bytes) across inputs |
| `-ground` |  | snap the final combined mesh minY to y=0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `origin` | placement layout: origin (keep world coords), row (+X lineup at y=0), or grid (square XZ grid at y=0) |
| `-merge-by-material` | `true` | merge compatible primitives sharing the same material into one draw call |
| `-o file` |  | output combined GLB file (required, must end with .glb) |
| `-spacing metres` | `0.5` | gap in metres between bounding boxes for row and grid layouts (>= 0) |

## kiln desert

Generate procedural desert oasis pool, nomad tent, sandstone arch, date palm, obelisk, caravan camp, cactus cluster, and desert diorama assets.

```sh
kiln desert [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome biome` | `sahara` | desert material biome: sahara, red-rock, dunes-gold, moonlit |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with sun-baked desert lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `oasis-pool` | desert environment preset: oasis-pool, nomad-tent, sandstone-arch, date-palm, desert-obelisk, caravan-camp, cactus-cluster, desert-diorama |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln arctic

Generate procedural arctic outpost, igloo, iceberg, glacier arch, polar cabin, dog sled, snow pine, and ice crystal assets.

```sh
kiln arctic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `daylight` | polar lighting and material palette: daylight, aurora, blizzard, twilight |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with crisp polar or aurora lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-snow amount` | `0.7` | snowdrift coverage and thickness amount (0..1) |
| `-type preset` | `igloo` | arctic environment preset: igloo, iceberg, glacier-arch, polar-cabin, dog-sled, snow-pine, ice-crystal, arctic-outpost |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln matswap

Inspect, override or reskin PBR material slots in a GLB with presets or direct parameter flags.

```sh
kiln matswap [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha [0, 1]` | `1` | base color alpha override in \[0, 1\] |
| `-alpha-mode mode` |  | glTF alpha mode: opaque, mask or blend |
| `-color #RRGGBB` |  | base color RGB override #RRGGBB or \`RRGGBB\` |
| `-double-sided flag` |  | double-sided shading flag: true or false |
| `-emissive #RRGGBB` |  | emissive color RGB override #RRGGBB or \`RRGGBB\` |
| `-emissive-strength multiplier` | `1` | emissive intensity multiplier (>= 0, default 1.0 when -emissive is set) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list every material slot's PBR parameters and exit (no -o required) |
| `-metallic [0, 1]` |  | metallic factor override in \[0, 1\] |
| `-o file` |  | output GLB file (required unless -list is set) |
| `-preset preset` |  | built-in PBR skin preset: gold, chrome, obsidian, hologram, clay, damaged, frozen, molten |
| `-roughness [0, 1]` |  | roughness factor override in \[0, 1\] |
| `-slot selector` | `*` | target material slot selector: \*, exact name, substring/glob or index list (e.g. 0,2) |
| `-strip-textures` |  | remove baseColorTexture from targeted slots so color overrides show cleanly |
| `-tint #RRGGBB` |  | non-destructive base color tint multiplier #RRGGBB or \`RRGGBB\` |
| `-variant name` |  | add a KHR\_materials\_variants name to the one output GLB, repeatable: the -slot and override flags after it, up to the next -variant, make its materials from copies of the slots they pick, and the flags before the first -variant change the base materials |

## kiln swamp

Generate procedural bayou props, bald cypress trees, stilt shacks, boardwalks, glowing mushrooms and bog dioramas.

```sh
kiln swamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mood mood` | `murky` | atmosphere mood: murky, biolum, misty, toxic |
| `-moss density` | `0.7` | moss draping and overgrowth density (0..1) |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with foggy bayou lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `cypress-tree` | swamp preset: cypress-tree, stilt-shack, boardwalk, glow-mushroom, mossy-log, swamp-skiff, bog-ruin, bayou-diorama |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln split

Separate a GLB mesh into individual GLB parts by loose shells, material slots, primitives, or face sets grown from normals.

```sh
kiln split [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `30` | largest dihedral angle in degrees (0-180) between faces of one face set, for -by normals |
| `-by mode` | `loose` | separation mode: loose, material, primitive, or normals (face sets bounded by creases sharper than -angle) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-tris count` | `1` | minimum triangle count to keep a split part |
| `-out-dir directory` |  | output directory for split GLB files and manifest.json (default out/\<name>-split) |
| `-prefix prefix` |  | filename prefix for emitted GLB parts (default input basename) |
| `-recenter` |  | shift each part pivot to its own bottom-center (X/Z=0, minY=0) and record originalOffset |

## kiln animclip

Inspect, split, trim, retime, reverse, and rename animation clips in a .glb.

```sh
kiln animclip [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name to edit (default the first clip) |
| `-end seconds` |  | trim end time in seconds (default clip end) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-source` |  | keep the original unsliced clip alongside newly split sub-clips |
| `-list` |  | list animation clips (index, name, duration, channels, keyframes) without writing output |
| `-o file` |  | output file (.glb), required unless -list is set |
| `-rename name` |  | new name for the target animation clip |
| `-reverse` |  | mirror keyframe timestamps and reverse keyframe order |
| `-speed multiplier` | `1` | playback speed multiplier (> 0; 2.0 halves duration, 0.5 doubles duration) |
| `-split name:start-end` |  | comma-separated name:start-end clip ranges in seconds (e.g. idle:0-1.5,walk:1.5-2.5,attack:2.5-3.4) |
| `-start seconds` |  | trim start time in seconds |

## kiln lightmapuv

Generate strictly non-overlapping, gutter-padded, texel-proportional TEXCOORD\_1 (UV2) lightmap coordinates while keeping TEXCOORD\_0 untouched.

```sh
kiln lightmapuv [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `66` | normal angle threshold in degrees in (0, 90) for planar chart partitioning |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin texels` | `4` | bilinear gutter in texels at -resolution that no chart samples between any two charts, as kiln meshuvcheck -min-gutter-px measures it (>= 0) |
| `-o file` |  | output GLB file (required, must end with .glb) |
| `-overwrite` | `true` | overwrite existing TEXCOORD\_1 coordinates (set false to skip primitives that already have TEXCOORD\_1) |
| `-resolution pixels` | `1024` | target lightmap atlas pixels per side (8-16384) |

## kiln volcano

Generate procedural volcanic, lava, basalt column and obsidian biome props.

```sh
kiln volcano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-glow intensity` | `2` | emissive glow intensity for molten lava and ember veins (0..4) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `magma` | volcanic emissive and rock palette: magma, sulfur, blue-fire, ash |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with dramatic volcanic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `basalt-columns` | volcanic biome prop preset: basalt-columns, lava-pool, obsidian-spire, magma-fissure, caldera-vent, lava-bridge, volcano-diorama |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln wnormals

Compute Blender-style face-weighted vertex normals for hard-surface mid-poly shading.

```sh
kiln wnormals [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-coplanar-angle degrees` | `1` | angle threshold in degrees (0-90) for grouping coplanar triangles into logical planar faces |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-sharp` | `true` | split smooth normal fans across sharp edges exceeding -sharp-angle |
| `-mode mode` | `face-area` | weighting mode: face-area, corner-angle, or area-angle |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-wnormals.glb) |
| `-recalc-tangents` | `true` | recompute glTF tangents after updating vertex normals |
| `-sharp-angle degrees` | `60` | dihedral angle threshold in degrees (0-180) preserved as sharp when -keep-sharp is set |
| `-threshold threshold` | `0.01` | relative weight threshold in \[0, 1\] below which two face weights are treated as equal |
| `-weight weight` | `50` | face-area dominance weight (1-100: 50 strong bias, 100 near-exclusive dominant face) |

## kiln cast

Project or morph meshes toward a sphere, cylinder, or cuboid with Blender-style factor, radius, limit-radius, and axis controls.

```sh
kiln cast [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes xyz` | `xyz` | subset of xyz axes to allow vertex deformation along |
| `-axis axis` | `y` | cylinder axis for -shape cylinder: x, y, or z |
| `-center x,y,z` |  | optional x,y,z cast center override in metres (default mesh bounding-box center) |
| `-factor factor` | `0.5` | blend factor toward target shape (supports negative and >1 overshoot values) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `60` | crease angle threshold in degrees (0-180) when recalculating normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limit-radius metres` |  | maximum distance from center in metres for vertices to be affected (0 = unlimited) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-cast.glb) |
| `-radius radius` |  | target shape radius or cuboid half-extent in metres (0 = auto mean vertex distance from center) |
| `-recalc-normals` | `true` | recompute smooth/hard-angle unit normals and glTF tangents after deformation |
| `-shape shape` | `sphere` | target cast shape: sphere, cylinder, or cuboid |

## kiln coral

Generate procedural underwater coral reef, kelp forest, anemone, sea arch, sunken anchor, abyssal vent, and reef diorama assets.

```sh
kiln coral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-glow intensity` | `1` | bioluminescent anemone and abyssal vent glow intensity (0..3; 0 disables emissive glow) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with underwater blue-teal lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `staghorn-coral` | underwater reef prop preset: staghorn-coral, brain-coral, kelp-forest, anemone, sea-arch, sunken-anchor, abyssal-vent, reef-diorama |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |
| `-zone zone` | `tropical` | underwater biome zone: tropical, kelp-cold, abyssal, bleached |

## kiln wave

Deform meshes with a Blender-style Wave modifier (radial ripples, linear swells, or steepened Gerstner ocean waves) while keeping UV seams watertight.

```sh
kiln wave [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplitude metres` | `0.15` | peak wave height in metres |
| `-axis axis` | `y` | displacement axis: y, x, z or normal |
| `-damping rate` |  | exponential distance decay rate (>= 0, exp(-damping\*d)) |
| `-dir direction` | `+x` | travel direction for linear and gerstner modes (+x, -x, z, -z, xz or x,y,z) |
| `-dir-angle angle` |  | travel angle in degrees within the plane perpendicular to -axis (overrides -dir) |
| `-falloff-radius radius` |  | smoothstep cutoff radius in metres (>= 0, 0 = unlimited) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `60` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `radial` | wave propagation mode: radial, linear or gerstner |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-wave.glb) |
| `-origin x,y,z` |  | optional wave source x,y,z in metres (default mesh bounding-box center) |
| `-phase radians` |  | phase offset in radians for stepping wave frames |
| `-pin-boundaries` |  | keep open mesh boundary edges fixed at their original positions |
| `-recalc-normals` | `true` | recompute unit normals and glTF tangents after deformation |
| `-steepness steepness` | `0.5` | horizontal crest-pinching steepness in \[0, 1\] for -mode gerstner |
| `-wavelength metres` | `2` | distance between consecutive crests in metres (> 0) |

## kiln triplanar

Project distortion-free world-scale triplanar (Blender Cube/Box) UVs onto a mesh.

```sh
kiln triplanar [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel channel` |  | target UV channel: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize` |  | remap projected UVs into \[0, 1\] while preserving aspect ratio |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-triplanar.glb) |
| `-offset u,v` | `0,0` | UV offset as u,v |
| `-recalc-tangents` | `true` | regenerate glTF tangents so normal maps align with projected UVs |
| `-rotate degrees` |  | UV rotation in degrees |
| `-tile-size metres` | `1` | world-space metres per 0..1 UV tile (must be > 0) |

## kiln animmerge

Combine animation clips from multiple .glb files onto a single base rigged .glb.

```sh
kiln animmerge [flags] <base.glb> <anim1.glb> [anim2.glb...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | source animation .glb file to merge onto the base skeleton (repeatable; alternative to positional animation arguments) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-base-clips` | `true` | keep animations already present in the base .glb (false replaces them with merged clips) |
| `-o file` |  | output file (.glb), required |
| `-rename-from-file` |  | name single-clip source files after their filename stem |

## kiln arcade

Generate procedural retro arcade cabinets, pinball tables, jukeboxes, claw machines, vending machines, diner booths, CRT stacks and arcade rooms.

```sh
kiln arcade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-glow multiplier` | `1.6` | emissive strength multiplier for marquees, CRT screens and neon tubes (0..3) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with moody neon arcade lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `synthwave` | cabinet and neon color theme: synthwave, classic-80s, pastel-diner, cyber-gold |
| `-type preset` | `arcade-cabinet` | retro arcade prop preset: arcade-cabinet, pinball-table, jukebox, claw-machine, vending-machine, diner-booth, crt-stack, arcade-room |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln extrude

Extrude and bevel 2D polygon contours, game-art emblem presets or sprites into 3D meshes.

```sh
kiln extrude [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutoff f` | `0.5` | with -image, the alpha f in (0, 1\] at or above which a pixel is solid, also the material's cutout |
| `-axis axis` | `z` | extrusion axis: z (upright emblem) or y (flat floor tile/coin) |
| `-bevel metres` | `0.02` | front and back chamfer/bevel inset and height in metres (>= 0); with -image, smooth style only and 0 unless set |
| `-bevel-steps N` | `2` | quarter-circle bevel profile steps N when -bevel > 0 (clamped 1-8) |
| `-color #RRGGBB` | `#d9a441` | sRGB hex material colour #RRGGBB; with -image, multiplies the sprite (white unless set) |
| `-depth metres` | `0.2` | extrusion thickness in metres (> 0); with -image, one pixel unless set |
| `-emissive #RRGGBB` |  | optional sRGB hex emissive colour #RRGGBB |
| `-ground` | `true` | snap minimum Y coordinate to y = 0 |
| `-image image` |  | extrude a sprite image (PNG) into a textured item mesh instead of a contour; -preset, -points, -teeth, -scale and -ground do not apply |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic f` | `0.7` | PBR metallic factor f in \[0, 1\]; with -image, 0 unless set |
| `-o .glb` |  | output .glb file (required) |
| `-pivot pivot` | `center` | with -image, the pivot placed on the origin: center or bottom of the opaque pixels, or x,y fractions of the image from its top left, y down |
| `-pixel-size metres` | `0.0625` | with -image, the edge of one pixel in metres |
| `-points x,y` |  | custom semicolon-separated closed 2D polygon x,y coordinates in metres (e.g. "0,0;1,0;1,1;0,1") |
| `-preset preset` | `star` | built-in 2D emblem/prop preset (ignored when -points is set): star, shield, gear, heart, bolt, arrow, crown, key, hex-tile, cross |
| `-roughness f` | `0.3` | PBR roughness factor f in \[0, 1\]; with -image, 0.8 unless set |
| `-scale s` | `1` | uniform 2D contour scale factor s (> 0) |
| `-size metres` |  | with -image, the image's longer side in metres, instead of -pixel-size |
| `-style style` | `pixel` | with -image, style: pixel (a column per opaque pixel, merged) or smooth (the traced outline, optionally bevelled) |
| `-teeth N` | `12` | gear tooth count N for -preset gear (clamped 4-48) |
| `-tolerance pixels` | `1` | with -image -style smooth, the farthest in pixels the simplified outline may stray from the traced one |

## kiln edgesplit

Split sharp edges exceeding a dihedral angle threshold (and optional UV seams) into per-smoothing-group normals and glTF tangents.

```sh
kiln edgesplit [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `30` | dihedral crease angle threshold in degrees (0-180); edges sharper than this are split |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-edgesplit.glb) |
| `-recalc-tangents` | `true` | recompute glTF tangents after splitting and smooth-group normal calculation |
| `-reweld` | `true` | group spatially coincident vertices before classifying edges so already-split meshes can re-smooth below -angle |
| `-split-uv-seams` |  | also split edges where UV coordinates are discontinuous across adjacent triangles |

## kiln dojo

Generate procedural East Asian dojo pavilions, arched bridges, stone lanterns, bamboo fences, zen gardens, katana stands and cherry blossom trees.

```sh
kiln dojo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with serene seasonal lighting |
| `-season palette` | `spring` | seasonal palette: spring, autumn, winter, night |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `dojo-hall` | dojo preset: dojo-hall, arched-bridge, stone-lantern, bamboo-fence, zen-garden, katana-stand, cherry-tree, dojo-courtyard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln starship

Generate procedural sci-fi starships, dropships, drones, landing pads and spaceport hangar bays.

```sh
kiln starship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-faction livery` | `vanguard` | faction hull and emissive livery: vanguard, crimson, industrial, stealth, white-ops |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-landed` | `true` | deploy landing gear/skids grounded at y=0 (false retracts gear for in-flight spawns) |
| `-length metres` |  | optional overall length override in metres (0 uses preset default) |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion NSGo Game v4 .scene.yaml path with orbital/hangar lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `starfighter` | starship preset: starfighter, dropship, freighter, recon-drone, escape-pod, landing-pad, fuel-tug, hangar-bay |

## kiln bend

Deform meshes with a Blender Simple Deform modifier (bend, twist, taper, or stretch) with axis limits, axis locks, and normal recomputation.

```sh
kiln bend [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `45` | total bend or twist angle in degrees (used by bend and twist) |
| `-axis axis` | `y` | primary deformation axis: y, x or z |
| `-factor factor` | `0.5` | deformation factor (used by taper and stretch) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-hard-angle degrees` | `60` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limits min,max` | `0,1` | normalized min,max span in \[0, 1\] along -axis to clamp deformation |
| `-lock-x` |  | lock X-axis scaling during taper and stretch |
| `-lock-y` |  | lock Y-axis scaling during taper and stretch |
| `-lock-z` |  | lock Z-axis scaling during taper and stretch |
| `-mode mode` | `bend` | Simple Deform mode: bend, twist, taper or stretch |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-bend.glb) |
| `-recalc-normals` | `true` | recompute unit normals and glTF tangents after deformation |

## kiln animmirror

Mirror rigged animation clips across a symmetry plane with automatic L/R bone channel swapping.

```sh
kiln animmirror [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `x` | mirror plane normal axis: x (YZ plane), y (XZ plane), or z (XY plane) |
| `-clip name` |  | target animation clip name to mirror (default all clips) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-original` |  | keep the original clip(s) alongside the mirrored clip(s) in the output .glb |
| `-name name` |  | explicit output name for the mirrored clip (default keeps source name, or \<clip>\_mirrored with -keep-original) |
| `-o file` |  | output file (.glb), required |

## kiln blendshape

Pack deformed variant meshes as named glTF morph targets (Blender Join as Shapes), inspect targets, or bake weighted blendshapes into base geometry.

```sh
kiln blendshape [flags] <base.glb> [shape1.glb...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add name=path.glb` |  | pack a deformed variant mesh as a named morph target name=path.glb; repeatable |
| `-bake name=weight,...` |  | bake weighted morph targets into base mesh geometry (name=weight,..., e.g. damaged=0.75,bent=0.5) |
| `-include-normals` | `true` | store NORMAL deltas alongside POSITION deltas when packing morph targets |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-existing` | `true` | preserve morph targets already present on the base model when packing |
| `-list` |  | list every mesh's morph targets, default weights, and max vertex displacements |
| `-o file` |  | output GLB file ending in .glb (default out/\<name>-blendshape.glb or out/\<name>-baked.glb) |
| `-scale scale` | `1` | delta amplitude scale multiplier applied when packing morph targets |
| `-strip-targets` | `true` | remove morph targets from the output mesh after baking with -bake |

## kiln uvfix

Transform, flip-V, tile, rotate, swap, or unit-square normalize UV coordinates on a mesh.

```sh
kiln uvfix [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel channel` |  | target UV channel: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1) |
| `-clamp` |  | clamp all target UVs into \[0, 1\] |
| `-copy-to-uv2` |  | copy transformed TEXCOORD\_0 into TEXCOORD\_1 |
| `-flip-u` |  | mirror U coordinates (u' = 1 - u) |
| `-flip-v` |  | mirror V coordinates (v' = 1 - v) for OpenGL/DirectX/glTF/OBJ conversion |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin inset` |  | uniform border inset in \[0, 0.5) used with -normalize |
| `-normalize` |  | uniformly remap UV bounds into \[margin, 1-margin\] preserving aspect ratio |
| `-o file` |  | output GLB file (required, must end with .glb) |
| `-offset du,dv` | `0,0` | UV translation as du,dv |
| `-pivot u,v` |  | explicit u,v pivot for -scale and -rotate (default 0,0 for scale and 0.5,0.5 for rotate) |
| `-recalc-tangents` | `true` | recompute glTF tangents whenever TEXCOORD\_0 is modified |
| `-rotate degrees` |  | UV rotation in degrees counter-clockwise around pivot (default pivot 0.5,0.5) |
| `-scale s` | `1,1` | UV scale as s or \`su,sv\` around pivot (default pivot 0,0) |
| `-swap-channels` |  | swap TEXCOORD\_0 and TEXCOORD\_1 on every mesh primitive |

## kiln swatch

Bake a multi-material GLB into a single-draw-call color-palette atlas with remapped swatch UVs.

```sh
kiln swatch [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-size pixels` | `8` | width and height in pixels of each swatch cell in the baked palette (>= 1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output single-draw-call GLB file (required, must end with .glb) |
| `-pack-pbr` | `true` | bake a metallicRoughness palette texture (G=roughness, B=metallic) alongside baseColor |
| `-palette-out file` |  | optional output PNG file for the baked baseColor color-palette texture |

## kiln morphanim

Generate procedural or keyframed glTF morph target weight animations on a .glb.

```sh
kiln morphanim [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amp amplitude` | `1` | peak morph weight amplitude (0..1) |
| `-clip clip` | `morph_anim` | name of the generated animation clip |
| `-curve type` | `breathe` | weight curve type: pulse, breathe, blink, talk, ramp, or keys |
| `-cycles cycles` | `1` | number of curve cycles over the clip duration |
| `-duration seconds` | `2` | clip duration in seconds |
| `-fps samples/sec` | `30` | keyframe sampling rate in samples/sec |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keys t:w` |  | comma-separated t:w keyframes for -curve keys (e.g. 0:0,0.5:1,1.0:0) |
| `-o file` |  | output file (.glb), required |
| `-replace` |  | replace an existing animation with the same clip name instead of appending |
| `-target name` |  | morph target name (from mesh.extras.targetNames) or 0-based index (default target 0) |

## kiln posebake

Bake an animated, skinned, or morphed .glb at a target pose time or frame into a static .glb mesh.

```sh
kiln posebake [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | animation clip name to evaluate (default first animation, or bind/rest pose if none) |
| `-fps rate` | `30` | frames per second rate used with -frame (> 0) |
| `-frame index` | `-1` | 0-based frame index evaluated at frame/fps (>= 0); mutually exclusive with -time |
| `-ground` |  | translate the baked static mesh vertically so its minimum Y sits at 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output static file (.glb), required |
| `-recalc-normals` |  | recompute smooth area-weighted vertex normals from baked triangle positions |
| `-time seconds` |  | sample time in seconds (>= 0); mutually exclusive with -frame |

## kiln islands

Decompose a GLB into connected geometric shells, filter debris, or export loose parts.

```sh
kiln islands [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-each` |  | recenter XZ to 0 and ground minY=0 for each shell exported to -out-dir |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-largest-only` |  | keep only the single largest passing shell by triangle count |
| `-min-size meters` |  | drop shells whose bounding-box diagonal is less than meters |
| `-min-tris N` | `1` | drop shells with fewer than N triangles |
| `-o file` |  | output file (.glb) containing all kept shells merged together |
| `-out-dir directory` |  | output directory for individual island\_XX.glb files and islands.json |
| `-weld-tol meters` | `1e-05` | spatial vertex welding tolerance in meters to keep split UV/normal seams connected |

## kiln planet

Generate a procedural cube-sphere planet of LOD tiles with an ocean, biome splatmaps and a scene.

```sh
kiln planet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atmosphere preset` |  | write Nishita sky parameters from a kiln render -sky-preset preset (noon, golden-hour, sunset, overcast or twilight) into the scene and manifest, the atmosphere scaled to the planet |
| `-frequency features` | `1.6` | noise features per planet radius; higher makes more, smaller continents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level level` | `1` | quadtree level: 2^level tiles along each cube face edge (0-4) |
| `-lods count` | `3` | LOD count per tile, each half the resolution of the last (1-6) |
| `-max-elevation metres` | `60` | height of the highest peaks above -radius in metres |
| `-noise basis` | `fbm` | relief basis: fbm, or ridged for fBm continents with ridged mountain ranges |
| `-ocean share` | `0.6` | share of the surface under the sea (0-0.95; 0 for no ocean) |
| `-octaves count` | `6` | noise octave count (1-12) |
| `-out-dir directory` | `out/planet` | output directory for planet.scene.yaml, planet.json, preview.glb, preview.png, ocean.glb and tiles/ |
| `-preview-size pixels` | `256` | width in pixels of the equirectangular biome preview map preview.png; its height is half |
| `-radius metres` | `1000` | distance from the centre to the deepest ocean floor in metres |
| `-roughness gain` | `0.5` | fBm gain in \[0, 1\]: how much each finer octave adds |
| `-rules [name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:latitude>t\|:latitude<t]` |  | comma-separated overrides of the biome layers seabed, sand, grass, desert, rock, snow and ice in kiln splat -rules grammar, where altitude is the fraction of -max-elevation and the only data map is latitude, 0 at the equator to 1 at the poles: \[name=\]minAlt-maxAlt:minSlope-maxSlope\[:concavity\[:weight\]\]\[:latitude>t\|:latitude\<t\] |
| `-sea-level fraction` | `0.4` | sea level as a fraction of -max-elevation above -radius (above 0, at most 0.8) |
| `-seed seed` |  | deterministic seed of the relief |
| `-skirt metres` |  | skirt depth in metres hiding cracks between tiles at different LODs (0 sizes it from the widest crack the LOD chain opens) |
| `-tile-res cells` | `32` | LOD0 cells along each tile edge, a power of two (4-128) |

## kiln planetarium

Generate procedural planetarium, space-museum and rocket-launch prop assets.

```sh
kiln planetarium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched observatory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `apollo-retro` | material and lighting style: apollo-retro, deep-cosmos, modern-white, brass-orrery |
| `-type preset` | `star-projector` | planetarium prop preset: star-projector, dome-seating, rocket-gantry, lunar-lander, satellite-dish, mission-desk, planet-mobile, space-exhibit |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln glbbudget

Audit GLB file size, VRAM, draw calls and rigging against game platform budgets.

```sh
kiln glbbudget [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-bones count` |  | override maximum skin joint count (0 uses profile) |
| `-max-draw-calls count` |  | override maximum draw call count (0 uses profile) |
| `-max-file-mb MB` |  | override maximum GLB file size in MB (0 uses profile) |
| `-max-influences count` |  | override maximum bone influences per vertex count (0 uses profile) |
| `-max-materials count` |  | override maximum material count (0 uses profile) |
| `-max-tex-dim pixels` |  | override maximum texture dimension in pixels (0 uses profile) |
| `-max-tris count` |  | override maximum triangle count (0 uses profile) |
| `-max-vram-mb MB` |  | override maximum total VRAM budget in MB (0 uses profile) |
| `-profile profile` | `web` | target platform budget profile: mobile, web, vr, nsgo, desktop, console or hero |
| `-strict` |  | return a non-zero exit code when any budget limit is exceeded |

## kiln outpost

Generate procedural sci-fi planetary outpost, habitat dome and Mars rover prop assets.

```sh
kiln outpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched planetary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `nasa-white` | material and lighting style: nasa-white, mars-ochre, lunar-titanium, cyber-frontier |
| `-type preset` | `hab-dome` | planetary outpost prop preset: hab-dome, airlock-module, mars-rover, hydro-pod, comms-array, solar-wing, cargo-pod, planetary-base |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln outline3d

Generate a watertight cel-shaded inverted-hull 3D outline shell around a mesh.

```sh
kiln outline3d [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `#111114` | outline ink hex color (#RRGGBB) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-shell-only` |  | output only the inverted outline shell without the original mesh |
| `-thickness metres` | `0.015` | outward outline shell inflation in metres (> 0) |
| `-weld-tol metres` | `1e-05` | spatial weld tolerance in metres for smooth corner normal averaging (> 0) |

## kiln bookstore

Generate procedural vintage bookstore, coffee-roastery and antique shop prop assets (book islands, espresso bars, antique curio cabinets, reading nooks, vinyl racks, cash counters, ladder shelving and cozy bookshop vignettes).

```sh
kiln bookstore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with bookshop window light and brass lamp lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `london-walnut` | interior material style: london-walnut, parisian-cream, nordic-birch, midnight-cafe |
| `-type preset` | `book-island` | bookstore preset: book-island, espresso-bar, antique-curio, reading-nook, vinyl-rack, cash-counter, ladder-shelving, cozy-bookshop |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln animprop

Attach a looping procedural glTF node animation preset onto a static .glb prop.

```sh
kiln animprop [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amp amplitude` |  | preset amplitude (meters for bob/spin-bob/orbit, scale delta for pulse, degrees for pendulum; \<=0 uses preset default) |
| `-axis axis` | `y` | rotation axis (x, y, or z) for spin, spin-bob, and pendulum |
| `-clip clip` |  | animation clip name (defaults to -type) |
| `-duration seconds` | `2` | loop duration in seconds |
| `-fps samples/sec` | `30` | keyframe sampling rate in samples/sec (2..120) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-node name` |  | target node name or 0-based index (defaults to root scene node(s) or node 0) |
| `-o file` |  | output file (.glb), required |
| `-replace` |  | replace an existing animation with the same clip name instead of appending |
| `-turns revolutions` | `1` | full revolutions per loop for spin, spin-bob, and orbit |
| `-type preset` | `spin-bob` | prop animation preset: spin, bob, spin-bob, pulse, pendulum, or orbit |

## kiln shipyard

Generate procedural drydock shipyard, hull-cradle and naval repair yard prop assets (keel cradles, ship rib frames, drydock gates, gantry winches, rope walks, pitch cauldrons, sail loft tables and shipyard bay vignettes).

```sh
kiln shipyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with maritime sky and pitch furnace lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `age-of-sail` | maritime material style: age-of-sail, victorian-iron, nordic-tar, industrial-dock |
| `-type preset` | `keel-cradle` | drydock shipyard preset: keel-cradle, ship-rib-frame, drydock-gate, gantry-winch, rope-walk, pitch-cauldron, sail-loft-table, shipyard-bay |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln colosseum

Generate procedural Classical Roman Forum, Aqueduct and Colosseum prop assets (arcade bays, Corinthian columns, triumphal arches, chariots, mosaic plinths, marble rostra, aqueduct bays and Roman forum vignettes).

```sh
kiln colosseum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with Mediterranean sky and Roman brazier lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `imperial-marble` | atmospheric material style: imperial-marble, travertine-sun, bronze-senate, ruined-pompeii |
| `-type preset` | `roman-arch` | Roman architecture/prop preset: roman-arch, corinthian-column, triumphal-arch, chariot-prop, mosaic-plinth, marble-rostra, aqueduct-bay, roman-forum |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln datacenter

Generate procedural server farm, quantum core and cyber-vault prop assets.

```sh
kiln datacenter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched vault lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `cyber-cyan` | material and lighting style: cyber-cyan, enterprise-dark, cleanroom-silver, breach-crimson |
| `-type preset` | `server-aisle` | datacenter prop preset: server-aisle, quantum-core, cooling-chiller, cable-bridge, biometric-gate, holo-terminal, battery-bank, datacenter-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln explode

Separate mesh islands or primitives into an exploded view for cage-free AO/normal baking and assembly inspection.

```sh
kiln explode [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis mode` | `radial` | explosion direction mode: radial, x, y or z |
| `-by mode` | `islands` | part partitioning mode: islands or primitives |
| `-factor multiplier` | `0.5` | explosion distance multiplier (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-uniform` |  | displace every part by a uniform distance (factor \* globalDiag \* 0.5) |
| `-weld-tol metres` | `1e-05` | spatial weld tolerance in metres for island adjacency (> 0) |

## kiln police

Generate procedural police precinct, detective office and evidence room prop assets.

```sh
kiln police [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `detective-desk` | police precinct prop kind: detective-desk, evidence-board, mugshot-wall, holding-bench, dispatch-radio, locker-evidence, barricade-horse, precinct-bullpen |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln worksite

Generate procedural construction site, scaffolding and heavy-machinery prop assets.

```sh
kiln worksite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `crane-base` | construction worksite prop kind: crane-base, cement-mixer, rebar-pallet, traffic-cones, porta-cabin, pipe-trench, scaffold-frame, worksite-yard |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln normdetail

Tile and blend a tangent-space micro-detail normal map onto a base normal map.

```sh
kiln normdetail [flags] <base.png> <detail.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx-base` |  | flip base normal green channel for DirectX (-Y) |
| `-directx-detail` |  | flip detail normal green channel for DirectX (-Y) |
| `-directx-out` |  | flip output normal green channel for DirectX (-Y) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask file` |  | optional grayscale mask image file modulating detail strength |
| `-mode mode` | `rnm` | normal blend mode (rnm, whiteout, udn or linear) |
| `-o file` |  | output combined tangent-space normal map PNG file (required) |
| `-offset-x offset` |  | horizontal detail UV offset |
| `-offset-y offset` |  | vertical detail UV offset |
| `-scale scale` | `4` | uniform detail UV tiling scale (> 0) |
| `-scale-x scale` |  | horizontal detail UV tiling scale (> 0; defaults to -scale) |
| `-scale-y scale` |  | vertical detail UV tiling scale (> 0; defaults to -scale) |
| `-strength strength` | `1` | detail normal perturbation strength (>= 0) |

## kiln animconcat

Chain multiple animation clips into a single montage with smooth crossfade transitions.

```sh
kiln animconcat [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-sec seconds` | `0.15` | crossfade overlap duration in seconds between consecutive clips (0 for hard cut) |
| `-clips names` |  | comma-separated ordered names of 2 or more clips to concatenate (repeats allowed), required |
| `-fps rate` | `30` | uniform output sample rate in frames per second |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` | `montage` | output montage clip name |
| `-o file` |  | output file (.glb), required |
| `-replace` |  | replace existing animations with only the generated montage clip |

## kiln viking

Generate procedural Norse Viking longhouse, mead hall and runestone prop assets.

```sh
kiln viking [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `dragon-prow` | Viking prop kind: dragon-prow, mead-table, runestone, shield-rack, hearth-pit, timber-gate, war-banner, longhouse-hall |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln skatepark

Generate procedural urban skatepark, half-pipe and street-sport prop assets.

```sh
kiln skatepark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses kind default) |
| `-height metres` |  | override prop height in metres (0 uses kind default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `half-pipe` | skatepark prop kind: half-pipe, quarter-ramp, grind-rail, funbox-ledge, bowl-corner, graffiti-wall, bleacher-bench, skate-plaza |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-width metres` |  | override prop width in metres (0 uses kind default) |

## kiln submarine

Generate procedural submarine control room, torpedo bay and naval bridge prop assets.

```sh
kiln submarine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched naval interior lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `cold-war-steel` | material and lighting style: cold-war-steel, diesel-brass, stealth-black, red-alert |
| `-type preset` | `periscope-station` | submarine prop preset: periscope-station, helm-console, torpedo-rack, bulkhead-hatch, sonar-desk, bunk-bay, ballast-manifold, sub-bridge |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln magicshop

Generate procedural fantasy magic shop, enchanting table and relic bazaar prop assets.

```sh
kiln magicshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched arcane lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `arcane-violet` | material and lighting style: arcane-violet, gilded-ivory, eldritch-emerald, crimson-occult |
| `-type preset` | `enchant-altar` | magic shop prop preset: enchant-altar, wand-display, crystal-orb-stand, scroll-counter, floating-candles, rune-portal, spellbook-case, arcane-emporium |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln ranger

Generate procedural national-park fire-lookout tower and wilderness ranger prop assets.

```sh
kiln ranger [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched wilderness lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `cascade-cedar` | material and lighting style: cascade-cedar, sierra-pine, autumn-ridge, snowy-timber |
| `-type preset` | `lookout-tower` | ranger prop preset: lookout-tower, ranger-cabin, trailhead-kiosk, fire-ring, canoe-rack, bear-locker, picnic-shelter, ranger-outpost |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln observatory

Generate procedural astronomical observatory, brass telescope dome and star-chart study prop assets.

```sh
kiln observatory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched observatory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `victorian-brass` | material and lighting style: victorian-brass, royal-greenwich, modern-titanium, arcane-astral |
| `-type preset` | `refractor-scope` | observatory prop preset: refractor-scope, orrery-stand, dome-arch, star-chart-desk, celestial-globe, lens-cabinet, astrolabe-pedestal, observatory-rotunda |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln shogun

Generate procedural feudal Japanese castle keep, tenshu and samurai armory prop assets.

```sh
kiln shogun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched castle lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `edo-lacquer` | material and lighting style: edo-lacquer, kyoto-gold, obsidian-clan, crimson-ashigaru |
| `-type preset` | `armor-display` | shogun prop preset: armor-display, katana-rack, shoji-screen, war-drum, banner-stand, castle-gate, tatami-dais, shogun-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln courtroom

Generate procedural classic courtroom, judge bench and jury box prop assets.

```sh
kiln courtroom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched courtroom lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `federal-mahogany` | material and lighting style: federal-mahogany, bailey-oak, modern-walnut, marble-senate |
| `-type preset` | `judge-bench` | courtroom prop preset: judge-bench, witness-stand, jury-box, counsel-table, gallery-pew, gavel-lectern, scales-seal, courtroom-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln vtxcolor

Paint procedural vertex color attributes (height, radial, slope, noise, solid, checker) into glTF COLOR\_0 for game shaders, wind weights and blend masks.

```sh
kiln vtxcolor [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis name` | `y` | axis name for height, radial and slope modes: x, y or z |
| `-blend mode` | `replace` | blend mode against existing COLOR\_0: replace, multiply, add or lerp |
| `-channel channel` | `rgba` | target COLOR\_0 channel: rgba, rgb, r, g, b or a |
| `-color-a color` | `#000000` | hex color at mask t=0 (#RGB, #RGBA, #RRGGBB or #RRGGBBAA) |
| `-color-b color` | `#ffffff` | hex color at mask t=1 (#RGB, #RGBA, #RRGGBB or #RRGGBBAA) |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 (>= 0) |
| `-invert` |  | invert mask values (1 - t) before power and contrast |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `height` | procedural mask mode: height, radial, slope, noise, solid or checker |
| `-o file` |  | output GLB file (required) |
| `-opacity opacity` | `1` | blend opacity in \[0, 1\] |
| `-power exponent` | `1` | gamma curve exponent (> 0) applied to the mask |
| `-scale scale` | `1` | spatial frequency scale (> 0) for noise and checker modes |
| `-seed seed` | `1` | deterministic seed for -mode noise |

## kiln animtrim

Trim static lead-in/tail dead air or crop animation clips to an exact time range.

```sh
kiln animtrim [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto` |  | automatically trim static lead-in and tail dead air (default true when neither -start nor -end is set) |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-end seconds` | `-1` | explicit crop end time in seconds (negative means clip duration) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-offset` |  | preserve original keyframe timestamps instead of rebasing to t=0 |
| `-o file` |  | output file (.glb), required |
| `-pad seconds` |  | safety padding in seconds kept on each side when auto-trimming |
| `-pos-eps meters` | `0.0001` | translation deviation threshold in meters for auto-trim |
| `-rot-eps degrees` | `0.1` | rotation deviation threshold in degrees for auto-trim |
| `-scale-eps threshold` | `0.0001` | scale and morph-weight deviation threshold for auto-trim |
| `-start seconds` |  | explicit crop start time in seconds |

## kiln sanctuary

Generate procedural ancient jungle ruin sanctuary, idol altar and mossy stele prop assets.

```sh
kiln sanctuary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched jungle ruin lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `mayan-jade` | material and lighting style: mayan-jade, angkor-moss, obsidian-sun, sunken-coral |
| `-type preset` | `idol-altar` | sanctuary prop preset: idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais, jungle-sanctuary |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animscale

Scale animation translation, rotation amplitude, scale deviation, and morph weights in a GLB.

```sh
kiln animscale [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-around-rest` |  | scale translation displacement around each node's rest translation |
| `-clamp-weights` |  | clamp scaled morph-target weights to \[0, 1\] |
| `-clip name` |  | target animation clip name (empty processes all clips) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-node name` |  | filter target nodes by case-insensitive substring or exact name |
| `-o file` |  | output file (.glb), required |
| `-pos-scale factor` | `1` | translation track scale factor (>= 0; 1.0 leaves unchanged) |
| `-rot-scale factor` | `1` | geodesic rotation amplitude factor around rest pose (>= 0; 0 freezes at rest) |
| `-scale-amp factor` | `1` | scale-channel deviation factor around rest scale (>= 0) |
| `-weight-scale factor` | `1` | morph-target weight factor (>= 0) |

## kiln trainstation

Generate procedural vintage train station, departure board, ticket booth and platform prop assets (split-flap departure boards, arched ticket booths, station clocks, oak benches, brass luggage trolleys, canopy bays, signal semaphores and station concourse vignettes).

```sh
kiln trainstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with concourse skylight and platform globe lantern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `grand-central` | architectural material style: grand-central, victorian-iron, nordic-timber, metro-deco |
| `-type preset` | `departure-board` | trainstation preset: departure-board, ticket-booth, station-clock, platform-bench, luggage-trolley, canopy-bay, signal-semaphore, station-concourse |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln lighthouse

Generate procedural coastal lighthouse, Fresnel lens lantern room and foghorn station prop assets.

```sh
kiln lighthouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched coastal lighthouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `maine-striped` | material and lighting style: maine-striped, atlantic-stone, nordic-red, storm-weathered |
| `-type preset` | `beacon-tower` | lighthouse prop preset: beacon-tower, fresnel-lantern, foghorn-shed, keeper-desk, lifeboat-davit, mooring-bollard, channel-buoy, coastal-station |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln pharmacy

Generate procedural vintage apothecary and pharmacy cabinet, counter and glass jar display prop assets.

```sh
kiln pharmacy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched apothecary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `victorian-walnut` | material and lighting style: victorian-walnut, edwardian-cream, emerald-chemist, modern-dispensary |
| `-type preset` | `apothecary-chest` | pharmacy prop preset: apothecary-chest, dispensary-counter, mortar-station, tincture-shelf, balance-scale, herb-drying-rack, glass-vitrine, vintage-pharmacy |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animrename

Batch-rename glTF animation clips and skeleton bone/node names (Mixamo/Blender prefix stripper and clip mapper).

```sh
kiln animrename [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-clip-prefix prefix` |  | prepend prefix to all animation clip names |
| `-clip-map old=new` |  | comma-separated old=new exact clip rename pairs (e.g. 'Take 001=idle,Armature\|Run=run') |
| `-dedup` | `true` | disambiguate duplicate clip names by appending \_2, \_3, ... (when false, duplicates fail) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lowercase-clips` |  | normalize clip names to lowercase snake/kebab-safe names |
| `-node-replace old=new` |  | comma-separated old=new substring replacement pairs for node/bone names (e.g. '.L=\_l,.R=\_r') |
| `-o file` |  | output file (.glb), required |
| `-strip-clip-prefix prefix` |  | strip prefix from matching animation clip names (e.g. 'Armature\|' or 'mixamo.com\|') |
| `-strip-node-prefix prefix` |  | strip prefix from matching node/bone names (e.g. 'mixamorig:' or 'ValveBiped.Bip01\_') |

## kiln cyberbar

Generate procedural cyberpunk noodle stall, neon-synth bar and rain-alley kiosk prop assets.

```sh
kiln cyberbar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched rain-alley neon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `neo-tokyo` | material and lighting style: neo-tokyo, magenta-rain, acid-chrome, amber-noir |
| `-type preset` | `noodle-kiosk` | cyberbar prop preset: noodle-kiosk, synth-bar-counter, neon-sign-rig, holo-vending, chrome-barstool, steam-vent-unit, alley-booth, cyber-alley-bar |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln hangar

Generate procedural aviation hangar, maintenance bay, tow tractor and runway-support prop assets.

```sh
kiln hangar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched hangar lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `airbase-olive` | material and lighting style: airbase-olive, civil-white, carrier-gray, scifi-alloy |
| `-type preset` | `truss-bay` | hangar prop preset: truss-bay, boarding-stairs, tow-tug, engine-stand, gpu-cart, tool-chest, fuel-bowser, hangar-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln spaceport

Generate procedural sci-fi spaceport terminal, landing pad, cryo-cargo and customs prop assets.

```sh
kiln spaceport [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched orbital port lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `orbital-white` | material and lighting style: orbital-white, frontier-rust, syndicate-noir, solaris-gold |
| `-type preset` | `landing-beacon` | spaceport prop preset: landing-beacon, cryo-container, customs-gate, boarding-gantry, fuel-pylon, flight-kiosk, cargo-hoverbed, spaceport-pad |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animreverse

Reverse animation clips in time or build seamless 2x ping-pong loops in a GLB.

```sh
kiln animreverse [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-append` |  | keep original clips intact and append the reversed or ping-pong clip(s) |
| `-clip name` |  | target animation clip name (empty processes all clips) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | output clip name when targeting a single clip (default preserves name or adds \_reverse/\_pingpong with -append) |
| `-o file` |  | output file (.glb), required |
| `-pingpong` |  | append the reversed clip onto the forward clip without duplicating the turnaround keyframe for a 2x seamless loop |

## kiln catacomb

Generate procedural underground catacomb, ossuary alcove, sarcophagus and torch brazier prop assets.

```sh
kiln catacomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched subterranean catacomb lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `paris-limestone` | material and lighting style: paris-limestone, gothic-slate, cursed-obsidian, damp-moss |
| `-type preset` | `sarcophagus` | catacomb prop preset: sarcophagus, ossuary-alcove, crypt-gate, iron-brazier, ribbed-vault-bay, reliquary-pedestal, candle-shrine, catacomb-chamber |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln foundry

Generate procedural industrial iron foundry, molten crucible, drop-hammer press and ingot mold prop assets.

```sh
kiln foundry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched foundry lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `bessemer-soot` | material and lighting style: bessemer-soot, rust-mill, dwarven-bronze, modern-arc |
| `-type preset` | `blast-furnace` | foundry prop preset: blast-furnace, molten-crucible, drop-hammer, ingot-mold-table, slag-cart, quench-tank, overhead-ladle, iron-foundry |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln botanical

Generate procedural Victorian botanical conservatory, palm planter, koi fountain and glass gazebo prop assets.

```sh
kiln botanical [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched conservatory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `kew-white` | material and lighting style: kew-white, verdigris-iron, terracotta-sun, twilight-glass |
| `-type preset` | `glass-gazebo` | botanical prop preset: glass-gazebo, koi-fountain, palm-planter, iron-trellis, orchid-terrarium, wrought-bench, watering-cart, botanical-pavilion |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln brewery

Generate procedural craft brewery, copper mash-tun, fermenter tank and taproom bar prop assets.

```sh
kiln brewery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched brewhouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `copper-heritage` | material and lighting style: copper-heritage, steel-microbrew, bavarian-oak, industrial-loft |
| `-type preset` | `mash-tun` | brewery prop preset: mash-tun, fermenter-tank, taproom-bar, oak-barrel-rack, keg-pallet, bottling-table, grain-hopper, craft-brewery |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animoffset

Phase-shift and time-offset cyclic animation clips with exact periodic wrap-around.

```sh
kiln animoffset [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-append` |  | keep original clips and append shifted clip(s) instead of replacing in place |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-count N` | `1` | number of evenly staggered phase-offset variants N (>= 1; names \<orig>\_p1..\_pN when > 1) |
| `-fps fps` | `30` | uniform resampling fps (0 preserves keyframe density) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | output clip name (or base name when -count > 1; requires a single target clip) |
| `-o file` |  | output file (.glb), required |
| `-phase [0,1)` |  | normalized cyclic phase offset in \[0,1) (wrapped modulo 1; excludes -shift-sec) |
| `-shift-sec seconds` |  | cyclic time offset in seconds (wrapped modulo clip duration; excludes -phase) |

## kiln postoffice

Generate procedural vintage post office, brass P.O. box wall, sorting desk and mail-drop prop assets.

```sh
kiln postoffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched post office lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `federal-brass` | material and lighting style: federal-brass, royal-crimson, parisian-cream, nordic-oak |
| `-type preset` | `pobox-wall` | post office prop preset: pobox-wall, teller-window, sorting-rack, pillar-mailbox, parcel-scale, mail-cart, writing-desk, post-office-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln excavation

Generate procedural archaeological dig site, fossil grid, shade canopy, sifting screen and field tent prop assets.

```sh
kiln excavation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched dig site lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `sahara-sand` | material and lighting style: sahara-sand, badlands-ochre, jungle-clay, tundra-shale |
| `-type preset` | `grid-trench` | excavation prop preset: grid-trench, sifting-screen, field-tent, artifact-table, shade-canopy, crate-stack, floodlight-tripod, dig-site |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln laundromat

Generate procedural retro coin laundromat, front-load washer, folding table and neon sign prop assets.

```sh
kiln laundromat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched laundromat lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `retro-mint` | material and lighting style: retro-mint, brooklyn-chrome, pastel-peach, midnight-neon |
| `-type preset` | `washer-bank` | laundromat prop preset: washer-bank, dryer-stack, folding-table, laundry-cart, detergent-vending, change-machine, waiting-bench, coin-laundromat |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln vineyard

Generate procedural Mediterranean vineyard, grape trellis, wine-press courtyard and stone terrace prop assets.

```sh
kiln vineyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched Mediterranean vineyard lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `tuscan-sun` | material and lighting style: tuscan-sun, bordeaux-stone, napa-cedar, autumn-harvest |
| `-type preset` | `grape-trellis` | vineyard prop preset: grape-trellis, wine-press, terrace-pergola, harvest-cart, stone-wall-gate, amphora-rack, tasting-table, tuscan-vineyard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animdecimate

Decimate animation keyframes within per-channel or skeleton-space error bounds.

```sh
kiln animdecimate [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bone-tol pattern=meters` |  | object-space tolerance overrides as comma-separated pattern=meters pairs, case-insensitive globs where the first match wins, such as 'Head=0.0003,\*Finger\*=0.002' |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-collapse-constant` |  | collapse constant channels down to 1 keyframe instead of 2 endpoint keyframes |
| `-error-space space` | `local` | error space: local bounds each channel by -pos-tol, -rot-tol-deg and -scale-tol; object bounds translation, rotation and scale keys by how far they move virtual vertices around each joint and its descendants, keeping -weight-tol for morph weights (quantize afterwards with export -quantize-anim) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-pos-tol meters` | `0.001` | maximum translation Euclidean error in meters |
| `-report` |  | print per clip the keys, estimated animation bytes and largest object-space error with its bone |
| `-rot-tol-deg degrees` | `0.25` | maximum rotation geodesic angular error in degrees |
| `-scale-tol tolerance` | `0.001` | maximum scale Euclidean error tolerance |
| `-shell meters` | `0.03` | object-space distance in meters of the virtual vertices from each joint |
| `-tol meters` | `0.0005` | object-space vertex error tolerance in meters for bones -bone-tol does not match |
| `-weight-tol tolerance` | `0.001` | maximum morph-weight per-target absolute error tolerance |

## kiln barbershop

Generate procedural classic barbershop, chrome swivel chair, striped pole and mirror station prop assets.

```sh
kiln barbershop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched parlor lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `brooklyn-crimson` | material and lighting style: brooklyn-crimson, vintage-mint, london-walnut, noir-chrome |
| `-type preset` | `barber-chair` | barbershop prop preset: barber-chair, barber-pole, mirror-station, towel-warmer, waiting-sofa, shampoo-basin, coat-rack, classic-barbershop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln teahouse

Generate procedural traditional Japanese teahouse, engawa veranda, stone lantern and chashitsu prop assets.

```sh
kiln teahouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched teahouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `kyoto-cedar` | material and lighting style: kyoto-cedar, autumn-maple, moss-granite, snow-hinoki |
| `-type preset` | `tea-table` | teahouse prop preset: tea-table, stone-lantern, bamboo-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge, zen-teahouse |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln broadcast

Generate procedural retro radio and TV broadcast studio, mixing console, boom mic and on-air booth prop assets.

```sh
kiln broadcast [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched broadcast studio lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `analog-walnut` | material and lighting style: analog-walnut, newsroom-steel, pirate-radio, neon-synth |
| `-type preset` | `mixing-console` | broadcast studio prop preset: mixing-console, boom-mic-desk, reel-to-reel, studio-camera, on-air-sign, acoustic-panel, monitor-wall, broadcast-booth |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animpose

Extract a single animation pose as a static pose clip or baked rest pose.

```sh
kiln animpose [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-append` | `true` | keep existing clips and append pose clip in clip mode (false replaces clips) |
| `-clip name` |  | source animation clip name (clip 0 when omitted) |
| `-duration seconds` | `0.033333` | static pose clip duration in seconds in clip mode (1 frame at 30fps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `clip` | output mode: clip or rest |
| `-name name` |  | output clip name in clip mode (default \<clip>\_pose) |
| `-o file` |  | output file (.glb), required |
| `-phase [0,1]` |  | normalized sample phase in \[0,1\] (e.g. 0.5 for mid-pose; excludes -time) |
| `-strip-anims` |  | strip all animations when baking rest pose in rest mode |
| `-time seconds` |  | sample instant in seconds (clamped to \[0, duration\]; excludes -phase) |

## kiln bank

Generate procedural grand bank vault, steel vault door, teller cage, safety-deposit wall and gold bullion cart prop assets.

```sh
kiln bank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched bank vault lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `gilded-marble` | material and lighting style: gilded-marble, federal-steel, art-deco-brass, modern-obsidian |
| `-type preset` | `vault-door` | bank prop preset: vault-door, teller-cage, deposit-box-wall, bullion-cart, check-desk, stanchion-rope, security-console, grand-bank-vault |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln watchmaker

Generate procedural horology, clockwork pendulum, gear lathe and watchmaker workshop prop assets.

```sh
kiln watchmaker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched watchmaker lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `geneva-brass` | material and lighting style: geneva-brass, blackforest-walnut, steampunk-copper, modern-steel |
| `-type preset` | `horology-bench` | watchmaker prop preset: horology-bench, grandfather-clock, gear-lathe, pendulum-wall, parts-cabinet, watch-display-case, orrery-clock, watchmaker-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln quarry

Generate procedural stone quarry, derrick crane, cut-block cart, rock crusher and cliff prop assets.

```sh
kiln quarry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched quarry lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `carrara-marble` | material and lighting style: carrara-marble, granite-gray, sandstone-red, basalt-dark |
| `-type preset` | `derrick-crane` | quarry prop preset: derrick-crane, stone-block-stack, rail-ore-cart, rock-crusher, blasting-shed, quarry-ledge, chisel-bench, stone-quarry |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln printshop

Generate procedural vintage printshop, letterpress machine, type-case cabinet and ink bench prop assets.

```sh
kiln printshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched vintage printshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `gutenberg-iron` | material and lighting style: gutenberg-iron, victorian-press, fleet-street, artisan-oak |
| `-type preset` | `letterpress-machine` | printshop prop preset: letterpress-machine, type-cabinet, ink-bench, paper-guillotine, drying-rack, bookbind-press, broadsheet-stack, vintage-printshop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln glassworks

Generate procedural artisan glassblowing studio, glory-hole furnace, marver bench and stained-glass prop assets.

```sh
kiln glassworks [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched hotshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `murano-amber` | material and lighting style: murano-amber, bohemian-cobalt, venetian-brick, modern-hotshop |
| `-type preset` | `glory-furnace` | glassworks prop preset: glory-furnace, marver-table, gaffer-bench, annealing-kiln, blowpipe-rack, stained-glass-frame, vase-pedestal, glassworks-studio |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln auction

Generate procedural fine-art auction house, velvet pedestal, rostrum, bid paddle and spotlight arch prop assets.

```sh
kiln auction [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched gallery lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `london-crimson` | material and lighting style: london-crimson, paris-ivory, geneva-noir, gilded-emerald |
| `-type preset` | `auction-rostrum` | auction prop preset: auction-rostrum, velvet-pedestal, easel-frame, bidder-seating, phone-bid-desk, catalog-stand, spotlight-arch, auction-saleroom |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln chalet

Generate procedural alpine mountain chalet, stone hearth, antler chandelier and ski-lodge prop assets.

```sh
kiln chalet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched alpine lodge lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `swiss-pine` | material and lighting style: swiss-pine, tyrol-oak, nordic-birch, glacier-slate |
| `-type preset` | `stone-hearth` | chalet prop preset: stone-hearth, timber-dining-table, antler-chandelier, ski-boot-bench, firewood-rack, lodge-sofa, cuckoo-clock-wall, alpine-chalet |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln floristry

Generate procedural boutique flower shop, tiered bloom stand, glass floral cooler and wrapping counter prop assets.

```sh
kiln floristry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched boutique floral lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `parisian-pastel` | material and lighting style: parisian-pastel, provence-sage, terracotta-bloom, midnight-orchid |
| `-type preset` | `bloom-stand` | floristry prop preset: bloom-stand, floral-cooler, wrapping-counter, flower-cart, potting-bench, ribbon-rack, arch-trellis, florist-boutique |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln pottery

Generate procedural ceramic pottery studio, kick-wheel, drying shelves, ceramic kiln and glaze station prop assets.

```sh
kiln pottery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched ceramic pottery studio lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `terracotta-warm` | material and lighting style: terracotta-warm, kyoto-celadon, cobalt-porcelain, stoneware-ash |
| `-type preset` | `potter-wheel` | pottery prop preset: potter-wheel, ceramic-kiln, drying-rack, wedging-table, glaze-buckets, amphora-display, slab-roller, pottery-studio |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln boxing

Generate procedural retro boxing gym, canvas ring, heavy bag rack, speed-bag stand and locker bench prop assets.

```sh
kiln boxing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched boxing arena lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `brooklyn-grit` | material and lighting style: brooklyn-grit, championship-gold, crimson-club, neon-fight |
| `-type preset` | `boxing-ring` | boxing gym prop preset: boxing-ring, heavy-bag-rack, speed-bag-stand, round-bell-desk, corner-stool, glove-shelf, ring-lights-rig, boxing-gym |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln recordshop

Generate procedural vinyl record shop, listening booth, crate bin and turntable counter prop assets.

```sh
kiln recordshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched record shop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `indie-birch` | material and lighting style: indie-birch, shibuya-vinyl, punk-brick, hifi-walnut |
| `-type preset` | `vinyl-bin` | recordshop prop preset: vinyl-bin, listening-station, dj-counter, speaker-stack, cassette-wall, turntable-stand, poster-rack, record-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animfilter

Filter animation tracks by node mask, hierarchy subtree, and property path.

```sh
kiln animfilter [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-allow-empty` |  | allow producing a 0-channel filtered clip |
| `-append` |  | keep original clip(s) and append filtered clip(s) |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-exclude patterns` |  | comma-separated case-insensitive glob patterns (\*, ?) for target node names to remove |
| `-exclude-descendants` |  | exclude descendants of nodes matching -exclude |
| `-include patterns` |  | comma-separated case-insensitive glob patterns (\*, ?) for target node names to keep |
| `-include-descendants` |  | include descendants of nodes matching -include |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | output clip name (single-clip mode; default \<clip>\_filtered with -append) |
| `-o file` |  | output file (.glb), required |
| `-paths paths` | `translation,rotation,scale,weights` | comma-separated target paths to keep: translation,rotation,scale,weights |

## kiln tailor

Generate procedural bespoke tailor shop, dress mannequin, fabric bolt rack and sewing table prop assets.

```sh
kiln tailor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched tailor atelier lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `savile-row` | material and lighting style: savile-row, parisian-couture, milan-velvet, vintage-linen |
| `-type preset` | `dress-mannequin` | tailor prop preset: dress-mannequin, cutting-table, fabric-bolt-rack, sewing-machine-desk, tri-fold-mirror, fitting-podium, garment-rack, tailor-atelier |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln newsstand

Generate procedural city street newsstand, magazine kiosk, phone booth and metro entrance prop assets.

```sh
kiln newsstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched city street lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `manhattan-green` | material and lighting style: manhattan-green, paris-morris, london-red, tokyo-neon |
| `-type preset` | `corner-newsstand` | newsstand prop preset: corner-newsstand, magazine-rack, phone-booth, newspaper-box, metro-kiosk-sign, sidewalk-bench, poster-column, city-street-corner |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln vetclinic

Generate procedural veterinary clinic, exam table, kennel bank, X-ray lightbox and supply cart prop assets.

```sh
kiln vetclinic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched vetclinic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `clinical-teal` | material and lighting style: clinical-teal, warm-birch, modern-steel, pastel-mint |
| `-type preset` | `exam-table` | vetclinic prop preset: exam-table, kennel-bank, xray-lightbox, supply-cart, pet-scale, reception-desk, grooming-tub, vet-exam-room |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln carpenter

Generate procedural master carpenter woodshop, joiner's workbench, band saw, lumber rack and hand-plane wall prop assets.

```sh
kiln carpenter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched woodshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `heritage-maple` | material and lighting style: heritage-maple, walnut-luthier, industrial-teal, nordic-spruce |
| `-type preset` | `joiner-workbench` | carpenter prop preset: joiner-workbench, band-saw, lumber-rack, tool-pegboard, wood-lathe, sawhorse-pair, dust-collector, carpenter-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animstat

Inspect animation clips, motion range, loop closure, and CI/CD budgets in a GLB.

```sh
kiln animstat [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | inspect a single animation clip name (all clips when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop-pos-tol metres` | `0.001` | maximum translation loop-closure error in metres |
| `-loop-rot-tol degrees` | `1` | maximum rotation loop-closure error in degrees |
| `-max-clips N` |  | fail if inspected clip count exceeds N (0 disables) |
| `-max-duration seconds` |  | fail if any inspected clip duration exceeds seconds (0 disables) |
| `-max-keyframes N` |  | fail if any inspected clip total keyframes exceeds N (0 disables) |
| `-require-loop` |  | fail if any inspected clip is not loop-closed within tolerances |

## kiln jazzclub

Generate procedural underground jazz club, grand piano stage, velvet booths, brass mic and speakeasy bar prop assets.

```sh
kiln jazzclub [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched moody jazz club lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `blue-note-indigo` | material and lighting style: blue-note-indigo, harlem-amber, velvet-crimson, noir-brass |
| `-type preset` | `grand-piano` | jazz club prop preset: grand-piano, upright-bass-stand, drum-kit-riser, vintage-mic-stand, velvet-booth, cocktail-table, speakeasy-bar, jazz-club-stage |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln newsroom

Generate procedural retro newspaper newsroom, typewriter desk, light-table, teletype and corkboard prop assets.

```sh
kiln newsroom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched newsroom lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `manhattan-oak` | material and lighting style: manhattan-oak, noir-steel, fleet-brass, midcentury-teal |
| `-type preset` | `reporter-desk` | newsroom prop preset: reporter-desk, layout-light-table, teletype-unit, archive-file-bank, story-corkboard, editor-podium, coffee-cart, editorial-newsroom |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animcopy

Select, reorder, exclude, rename, or clone animation clips in a glTF/GLB library.

```sh
kiln animcopy [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clips names` |  | comma-separated ordered clip names to keep, optionally renaming via src=dst (e.g. 'idle,walk=loco\_walk,run') |
| `-clone src=dst` |  | comma-separated src=dst pairs to duplicate clips under new names (appended after kept clips) |
| `-dedup` |  | disambiguate duplicate output clip names by appending \_2, \_3, ... (when false, duplicates fail) |
| `-exclude names` |  | comma-separated clip names to drop |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-sort` |  | sort resulting clips alphabetically by output name |

## kiln boathouse

Generate procedural lakeside rowing boathouse, racing scull rack, timber pier, oar wall and mooring hoist prop assets.

```sh
kiln boathouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched lakeside boathouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `oxford-cedar` | material and lighting style: oxford-cedar, new-england-white, nordic-pine, regatta-navy |
| `-type preset` | `scull-rack` | boathouse prop preset: scull-rack, oar-wall, timber-pier, boat-hoist, rowboat-cradle, life-ring-post, regatta-bench, lake-boathouse |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln toyshop

Generate procedural vintage wooden toyshop, rocking horse, train display table and dollhouse prop assets.

```sh
kiln toyshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched vintage toyshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `nuremberg-oak` | material and lighting style: nuremberg-oak, pastel-nursery, crimson-holiday, nordic-birch |
| `-type preset` | `rocking-horse` | toyshop prop preset: rocking-horse, train-display-table, dollhouse-cabinet, toy-soldier-shelf, toymaker-bench, block-tower-bin, carousel-musicbox, vintage-toyshop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln clocktower

Generate procedural steampunk clocktower belfry, brass gearworks, bell yoke and clockface prop assets.

```sh
kiln clocktower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched clocktower lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `westminster-brass` | material and lighting style: westminster-brass, gothic-iron, steampunk-copper, prague-astronomical |
| `-type preset` | `clockface-dial` | clocktower prop preset: clockface-dial, gear-train-frame, belfry-bell-yoke, pendulum-shaft, escapement-wheel, catwalk-bridge, chime-console, clocktower-belfry |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln patisserie

Generate procedural Parisian patisserie, glass pastry vitrine, macaron tower, chocolate fountain and marble cafe counter prop assets.

```sh
kiln patisserie [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched Parisian patisserie lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `paris-pistachio` | material and lighting style: paris-pistachio, rose-macaron, belgian-cocoa, gilded-ivory |
| `-type preset` | `pastry-vitrine` | patisserie prop preset: pastry-vitrine, macaron-tower, chocolate-fountain, marble-cafe-counter, bistro-table-set, cake-pedestal, bread-rack, parisian-patisserie |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln dentist

Generate procedural dental clinic, articulated dental chair, overhead lamp, instrument tray and sterilizer cabinet prop assets.

```sh
kiln dentist [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched dental clinic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `modern-mint` | material and lighting style: modern-mint, retro-cream, clinical-sky, noir-vintage |
| `-type preset` | `dental-chair` | dentist prop preset: dental-chair, instrument-delivery, overhead-lamp, sterilizer-cabinet, xray-arm, doctor-stool, rinse-sink-unit, dental-operatory |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln caravan

Generate procedural Silk-Road desert caravan camp, silk pavilion tent, spice cart, rug loom and brass brazier prop assets.

```sh
kiln caravan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched desert caravan lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `samarkand-crimson` | material and lighting style: samarkand-crimson, sahara-indigo, saffron-gold, obsidian-night |
| `-type preset` | `silk-pavilion` | caravan prop preset: silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan, caravan-camp |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animsmooth

Smooth glTF/GLB animation curves with Gaussian, moving-average, or Laplacian filtering.

```sh
kiln animsmooth [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels paths` | `all` | comma-separated paths to smooth: translation, rotation, scale, weights, or all |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-iterations passes` | `1` | number of smoothing passes (1-20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-ends` | `true` | keep first and last keyframes unmodified |
| `-loop` |  | wrap neighbor sampling circularly for cyclic animations |
| `-method kernel` | `gaussian` | smoothing kernel: gaussian, box, or laplacian |
| `-o file` |  | output file (.glb), required |
| `-sigma value` | `1` | Gaussian standard deviation value > 0 (used with -method gaussian) |
| `-strength factor` | `1` | blend factor in (0, 1\] between original and smoothed keyframes |
| `-window size` | `5` | odd smoothing window size >= 3 (e.g. 3, 5, 7, 9) |

## kiln watermill

Generate procedural medieval timber watermill, paddle wheel, millstone hopper, sluice gate, water flume, flour sack pallet, grain hoist, and mill gearbox assets.

```sh
kiln watermill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with riverside daylight lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `cotswold-oak` | regional material style: cotswold-oak, alpine-spruce, mossy-granite, black-forest |
| `-type preset` | `paddle-wheel` | medieval watermill preset: paddle-wheel, millstone-hopper, sluice-gate, water-flume, flour-sack-pallet, grain-hoist, mill-gearbox, timber-watermill |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln sushi

Generate procedural Japanese Edo/Omakase sushi bar, neta showcase, conveyor belt, sake shelf and izakaya prop assets.

```sh
kiln sushi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched izakaya lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `edomae-hinoki` | material and lighting style: edomae-hinoki, kyoto-lacquer, neon-shinjuku, modern-slate |
| `-type preset` | `hinoki-counter` | sushi bar prop preset: hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, tatami-booth, lantern-rack, sushi-izakaya |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln tollbooth

Generate procedural highway toll plaza, boom barrier, booth cabin and speed gantry prop assets.

```sh
kiln tollbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched highway plaza lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `interstate-concrete` | material and lighting style: interstate-concrete, european-autoroute, retro-turnpike, border-security |
| `-type preset` | `booth-cabin` | tollbooth prop preset: booth-cabin, boom-barrier, toll-canopy, payment-kiosk, jersey-island, speed-gantry, warning-bollard, toll-plaza |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln armory

Generate procedural medieval royal armory, halberd rack, armor mannequin, shield wall and crossbow bench prop assets.

```sh
kiln armory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched armory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `royal-steel` | material and lighting style: royal-steel, gilded-paladin, dark-iron, bronze-legion |
| `-type preset` | `halberd-rack` | armory prop preset: halberd-rack, armor-mannequin, shield-wall, crossbow-bench, sword-stand, banner-pole, munitions-chest, royal-armory |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln butcher

Generate procedural old-world butcher & delicatessen shop, chopping block, deli counter and brass scale prop assets.

```sh
kiln butcher [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched butcher shop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `victorian-tile` | material and lighting style: victorian-tile, parisian-marble, rustic-timber, modern-steel |
| `-type preset` | `chopping-block` | butcher prop preset: chopping-block, deli-counter, cleaver-rack, brass-scale, sausage-rail, cold-locker, tile-sink, butcher-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animsnap

Snap animation keyframes onto a frame grid and optionally switch samplers to stepped hold.

```sh
kiln animsnap [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels channels` | `all` | comma-separated target channels: all, translation, rotation, scale, weights |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-dedup` | `true` | collapse duplicate keyframes that land on the same snapped timestamp |
| `-fps rate` | `30` | target frame-grid rate in Hz (1..240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `nearest` | timestamp rounding mode: nearest, floor, or ceil |
| `-o file` |  | output file (.glb), required |
| `-step frame` | `1` | snap to every N-th frame (1..12; 1=on 1s, 2=on 2s, 3=on 3s) |
| `-stepped` |  | switch snapped sampler interpolation to glTF STEP (constant hold) |

## kiln oilrig

Generate procedural offshore oil rig derrick tower, pipe manifold, mud pump skid, offshore crane, flare stack, lifeboat davit, steel catwalk, and drilling deck assets.

```sh
kiln oilrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with marine atmospheric lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `north-sea-rust` | offshore industrial material style: north-sea-rust, gulf-yellow, arctic-slate, cyber-offshore |
| `-type preset` | `derrick-tower` | offshore oil rig preset: derrick-tower, pipe-manifold, mud-pump-skid, offshore-crane, flare-stack, lifeboat-davit, steel-catwalk, oilrig-deck |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln distillery

Generate procedural craft whisky and moonshine copper-still distillery, mash tun, barrel rick, worm condenser, spirit safe, bottling line, tasting bar, and stillhouse hall assets.

```sh
kiln distillery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with stillhouse lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `highland-copper` | regional material style: highland-copper, kentucky-bourbon, victorian-gin, backwoods-tin |
| `-type preset` | `copper-still` | craft distillery preset: copper-still, mash-tun, barrel-rick, worm-condenser, spirit-safe, bottling-line, tasting-bar, stillhouse-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln helipad

Generate procedural rooftop and military helipad, windsock, fuel bowser and beacon prop assets.

```sh
kiln helipad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched rooftop helipad lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `rooftop-civil` | material and lighting style: rooftop-civil, hospital-medevac, military-olive, offshore-deck |
| `-type preset` | `landing-deck` | helipad prop preset: landing-deck, windsock-mast, fuel-bowser, foam-cannon, beacon-array, control-kiosk, safety-net-rail, rooftop-helipad |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln tannery

Generate procedural medieval leatherworking & hide tannery craft-yard prop assets.

```sh
kiln tannery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched tannery yard lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval-oak` | material and lighting style: medieval-oak, nordic-birch, frontier-pine, guild-walnut |
| `-type preset` | `hide-frame` | tannery prop preset: hide-frame, soaking-vat, fleshing-beam, leather-rack, stitching-horse, bark-barrel, drying-line, tannery-yard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln apiary

Generate procedural pastoral beekeeping & honey-farm beehive, straw skep, honey extractor and stall prop assets.

```sh
kiln apiary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched pastoral apiary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `meadow-pastel` | material and lighting style: meadow-pastel, natural-cedar, cottage-white, alpine-larch |
| `-type preset` | `langstroth-hive` | apiary prop preset: langstroth-hive, straw-skep, honey-extractor, comb-frame-rack, smoker-bench, pollinator-bed, honey-stall, meadow-apiary |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln solarfarm

Generate procedural photovoltaic solar-array and battery-storage microgrid prop assets.

```sh
kiln solarfarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched solar farm lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `desert-utility` | material and lighting style: desert-utility, alpine-bifacial, cyber-grid, orbital-gold |
| `-type preset` | `solar-tracker` | solarfarm prop preset: solar-tracker, battery-bank, inverter-skid, heliostat-mirror, combiner-box, solar-carport, pyranometer-post, solarfarm-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln snow

Lay a closed shell of snow, moss, sand or ash on the surfaces of a model or scene that face the sky, tapering at its edges and hanging a lip over them.

```sh
kiln snow [flags] <model.glb|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `45` | largest angle in degrees between a receiving surface's normal and the cover direction, below 90 |
| `-color color` |  | base color as sRGB #RRGGBB instead of the material's |
| `-coverage share` | `1` | share of the receiving surface covered, 0-1; below 1 noise leaves bare patches |
| `-dir direction` | `0,1,0` | cover direction the receiving surfaces face, x,y,z or an axis such as y or -z |
| `-edge length` |  | shell edge length in metres, independent of the source's tessellation (default from -thickness, -lip and the model's size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lip metres` | `0.02` | how far in metres the cover hangs over the edges it lies on |
| `-material preset` | `snow` | material preset: snow, moss, sand, ash |
| `-noise amount` | `0.35` | amount the depth varies, 0-1 |
| `-noise-scale metres` | `0.5` | size in metres of the depth noise's features; bare patches are twice as large |
| `-o file` |  | output file: for a model, the .glb with the shell added (default out/\<name>-\<material>.glb); for a scene, a new .scene.yaml beside it (default \<name>-\<material>.scene.yaml), with each object's shell in \<scene name>.\<object>.glb beside it, drawn as its child \<object>\_\<material>, or its sibling where it is scaled unevenly |
| `-only` |  | for a model, write the shell alone instead of the model with it |
| `-rays rays` | `8` | sky rays each sample casts in a cone around the cover direction, 1-64 |
| `-seed seed` | `1` | seed of the sky rays and the noise |
| `-sky share` | `0.5` | share of sky rays that must escape for a surface to receive, 0-1; the depth scales with the share |
| `-thickness metres` |  | cover depth in metres where fully exposed (default the material's: snow 0.05, moss 0.015, sand 0.03, ash 0.01) |

## kiln windfarm

Generate procedural wind turbine, substation transformer, met-mast and windfarm prop assets.

```sh
kiln windfarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched windfarm lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `nordic-white` | material and lighting style: nordic-white, offshore-yellow, desert-sand, industrial-slate |
| `-type preset` | `wind-turbine` | windfarm prop preset: wind-turbine, transformer-pad, met-mast, blade-cradle, switchgear-box, turbine-base, warning-signpost, windfarm-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln dyehouse

Generate procedural historical textile dyehouse & silk-dyeing courtyard, dye vat, drying rack and indigo cauldron prop assets.

```sh
kiln dyehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched dyehouse courtyard lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `fez-terracotta` | material and lighting style: fez-terracotta, kyoto-indigo, venetian-crimson, saffron-bazaar |
| `-type preset` | `dye-vat` | dyehouse prop preset: dye-vat, drying-rack, indigo-cauldron, fabric-bolt-shelf, pigment-bench, cloth-wringer, dye-jar-rack, dyehouse-yard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animstagger

Stagger glTF/GLB bone-chain or node animation tracks by incremental delay or cyclic phase shift.

```sh
kiln animstagger [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels paths` | `all` | comma-separated paths to stagger: translation, rotation, scale, weights, or all |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask substrings` |  | comma-separated case-insensitive substrings filtering target node names |
| `-o file` |  | output file (.glb), required |
| `-order mode` | `hierarchy` | node ordering mode: hierarchy, name, or index |
| `-reverse` |  | reverse the selected node ordering (e.g. tip-to-base wave) |
| `-step seconds` | `0.05` | time delay increment per depth/order step in seconds (positive or negative) |
| `-wrap mode` | `loop` | boundary wrap mode: loop (cyclic within duration) or shift (extend duration) |

## kiln lumberyard

Generate procedural industrial timber and logging lumberyard log crib, plank rack, gantry hoist, sawdust hopper, lumber pallet, sawbuck horse, tally shed, and yard bay assets.

```sh
kiln lumberyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with lumberyard daylight lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `pacific-cedar` | regional timber and steel material style: pacific-cedar, nordic-pine, redwood-mill, industrial-steel |
| `-type preset` | `log-crib` | industrial lumberyard preset: log-crib, plank-rack, gantry-hoist, sawdust-hopper, lumber-pallet, sawbuck-horse, tally-shed, lumberyard-bay |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln animextract

Extract a clip or bone/channel subset into a standalone (optionally skeleton-only) GLB.

```sh
kiln animextract [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels paths` | `all` | comma-separated property paths to keep: translation, rotation, scale, weights, or all |
| `-clip clip` |  | named animation clip to extract (default extracts all clips) |
| `-invert-mask` |  | exclude nodes matching -mask instead of keeping them |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask substrings` |  | comma-separated case-insensitive substrings matching target node names (e.g. 'Spine,Arm,Hand,Head') |
| `-o file` |  | output file (.glb), required |
| `-rename name` |  | new name for the extracted clip (valid when extracting a single clip) |
| `-strip-meshes` |  | strip meshes, materials, textures, and images while preserving nodes, skins, and animations |
| `-zero-start` |  | shift extracted clip timestamps so the earliest keyframe starts at t=0.0 |

## kiln animshift

Shift spatial animation keyframe values (translation, rotation bias, scale) on matching nodes.

```sh
kiln animshift [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask substrings` |  | comma-separated case-insensitive node substrings (all nodes when omitted) |
| `-o file` |  | output file (.glb), required |
| `-rotate-order order` | `pre` | rotation composition order: pre (parent/world) or post (local) |
| `-rx degrees` |  | XYZ Euler X rotation bias in degrees |
| `-ry degrees` |  | XYZ Euler Y rotation bias in degrees |
| `-rz degrees` |  | XYZ Euler Z rotation bias in degrees |
| `-scale-translation` |  | also multiply translation keyframes by scale before adding translation offset |
| `-sx factor` | `1` | multiplicative X scale factor (> 0) |
| `-sy factor` | `1` | multiplicative Y scale factor (> 0) |
| `-sz factor` | `1` | multiplicative Z scale factor (> 0) |
| `-tx offset` |  | additive X translation offset in meters |
| `-ty offset` |  | additive Y translation offset in meters |
| `-tz offset` |  | additive Z translation offset in meters |

## kiln animclamp

Clamp glTF/GLB animation translations, bone rotation angles, scales, and morph weights within limits.

```sh
kiln animclamp [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clamp-weights` |  | clamp morph target weights to \[0, 1\] |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask substrings` |  | comma-separated case-insensitive substrings filtering target node names |
| `-max-rot degrees` |  | maximum bone rotation angle from identity in degrees (> 0) |
| `-max-scale bound` |  | maximum scale component bound (> 0) |
| `-max-x bound` |  | maximum translation X bound |
| `-max-y bound` |  | maximum translation Y bound |
| `-max-z bound` |  | maximum translation Z bound |
| `-min-scale bound` |  | minimum scale component bound (> 0) |
| `-min-x bound` |  | minimum translation X bound |
| `-min-y bound` |  | minimum translation Y bound (e.g. 0 to clamp feet above the floor) |
| `-min-z bound` |  | minimum translation Z bound |
| `-o file` |  | output file (.glb), required |

## kiln animdedup

Remove redundant constant holds and collinear intermediate keyframes from glTF animations.

```sh
kiln animdedup [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels channels` | `all` | comma-separated target channels: all, translation, rotation, scale, weights |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-drop-static` |  | drop constant channels whose value matches the node rest pose |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-pos-tol meters` | `0.0001` | maximum translation Euclidean error in meters (>= 0) |
| `-rot-tol degrees` | `0.05` | maximum rotation SLERP angular error in degrees (>= 0) |
| `-scale-tol error` | `0.0001` | maximum scale component error (>= 0) |
| `-weight-tol error` | `0.0001` | maximum morph target weight error (>= 0) |

## kiln animcrop

Trim and extract a \[start, end\] time-range sub-clip from GLB animations with exact linear/SLERP boundary sampling.

```sh
kiln animcrop [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name or 0-based index (all clips when omitted) |
| `-drop-others` |  | drop all other animation clips when -clip is specified |
| `-end seconds` | `-1` | crop window end time in seconds (> -start, or -1 for clip end duration) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-rebase-zero` | `true` | subtract -start from cropped timestamps so the sub-clip starts at t=0 |
| `-rename name` |  | new name for the cropped clip (valid when targeting a single clip) |
| `-start seconds` |  | crop window start time in seconds (>= 0) |

## kiln animinfo

Inspect GLB animation clips, bone channels, keyframes, FPS, loop continuity, and CI budget gates.

```sh
kiln animinfo [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | inspect a single animation clip by name or index (all clips when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-duration seconds` |  | fail if any inspected clip duration exceeds seconds (0 disables) |
| `-max-keyframes N` |  | fail if total keyframes across inspected clips exceeds N (0 disables) |
| `-require-clips` |  | fail if the GLB contains no animation clips |
| `-require-loop` |  | fail if any inspected clip is not loopable within 1e-3 tolerance |

## kiln animloopfix

Close start/end pose seams in glTF/GLB animation clips via tail cross-fade, symmetric midpoint blending, or snapping.

```sh
kiln animloopfix [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend fraction` | `0.15` | blend window fraction of clip duration in (0, 0.5\] |
| `-clip name` |  | target animation clip name or 0-based index (all clips when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-root-translation` |  | skip loop-closing on root node translation channels |
| `-mode mode` | `tail` | loop-closing mode: tail, symmetric, or snap |
| `-o file` |  | output file (.glb), required |
| `-root-node name` |  | root node name for -keep-root-translation (auto-detects root nodes when omitted) |

## kiln animrootmotion

Extract root-motion translation trajectories and speed metrics from glTF animations and optionally bake clips in-place.

```sh
kiln animrootmotion [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axes axes` | `xz` | translation axes to extract and lock: xz, xyz, x, or z |
| `-clip name` |  | target animation clip name or 0-based index (all clips when omitted) |
| `-curve file` |  | optional JSON file path to write extracted root-motion trajectory samples |
| `-in-place` | `true` | lock extracted root axes to frame 0 in the output .glb while preserving unlocked axes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required when -in-place is true |
| `-root-node name` |  | root or hips bone name (auto-selects highest-hierarchy animated node with translation when omitted) |

## kiln warpwin

Author motion-warping windows (Unreal Motion Warping, Unity MatchTarget) for vault, climb and attack clips from -window spans or contact and lunge detection, measuring each window's root-motion delta and target offset and writing them to glTF extras, a JSON sidecar and Unity or Unreal shaped JSON.

```sh
kiln warpwin [flags] <anim.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto contact` |  | detect windows: contact (a vault, climb or mantle: up to each moment hands or feet plant on a raised surface while the body travels on) or lunge (an attack's burst of root speed before impact), comma-separated for both |
| `-clip name` |  | animation clip name or 0-based index (every clip when listing; required with -window or -auto on a file of several clips) |
| `-effector joint` |  | -window and -auto lunge: the joint whose position at a window's end is its target offset, such as the striking hand (default: the root itself) |
| `-effectors joints` |  | -auto contact: comma-separated joints that can plant (default: the rig's hands and feet) |
| `-engine unity` |  | also write unity (MotionWarpBegin and MotionWarpEnd AnimationEvents with Animator.MatchTarget arguments) or unreal (AnimNotifyState\_MotionWarping notify states) shaped JSON beside -sidecar or -o as \<stem>.warp.\<engine>.json, comma-separated for both |
| `-fps rate` | `60` | sampling rate of the clip, and of f-suffixed -window times |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lunge-speed speed` | `1.5` | -auto lunge: the least peak ground speed of the root, in m/s |
| `-min-height meters` | `0.3` | -auto contact: how far a plant must be above the lowest point the effectors reach, in meters, to count as on a raised surface |
| `-o file` |  | write a copy of the input with the windows in the clip's glTF extras.motion\_warp to this file (.glb) |
| `-plot file` |  | draw the clip's root trajectory from above, authored and warped toward each -target, with the windows highlighted, to this file (.png) |
| `-root-node name` |  | root or hips node name whose motion is root motion (default: the highest animated node with a translation channel, preferring root, then hips or pelvis) |
| `-sidecar file` |  | write every clip's windows to this JSON file |
| `-target name:x,y,z[,yaw]` |  | -plot: a warp target name:x,y,z\[,yaw\] in the clip's space, meters and degrees, repeatable; each draws one warped playback |
| `-window name:start:end[:mode]` |  | a warp window name:start:end\[:mode\], repeatable: times in seconds or frames at -fps with an f suffix; mode is translation, rotation, both (default), scale-xy (ground plane only) or scale-z (height only), joined with + such as scale-xy+rotation |

## kiln animquatfix

Repair non-unit or invalid rotation quaternions and fix antipodal sign-flip spins in GLB animations.

```sh
kiln animquatfix [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canonical-start` |  | flip the first keyframe when w \< 0 before propagating continuity |
| `-clip name` |  | target animation clip name or 0-based index (all clips when omitted) |
| `-continuity` | `true` | enforce shortest-arc hemisphere continuity across consecutive keyframes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize` | `true` | normalize rotation quaternions to unit length and repair zero/NaN quaternions |
| `-o file` |  | output file (.glb), required |

## kiln animspeedscale

Scale playback speed or retime GLB animation clips to an exact target duration.

```sh
kiln animspeedscale [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name or 0-based index (default all clips) |
| `-duration seconds` |  | exact target clip duration in seconds (> 0; overrides -speed) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-rebase-zero` |  | shift each processed clip's start time to 0.0 before scaling |
| `-reverse` |  | reverse keyframe playback order and mirror timestamps |
| `-speed multiplier` | `1` | playback speed multiplier (> 0; 2.0 halves duration, 0.5 doubles duration) |

## kiln animmirrorx

Mirror GLB skeletal animations across the X plane with automatic Left/Right bone pairing.

```sh
kiln animmirrorx [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-append` |  | append mirrored clip(s) alongside the original clip(s) instead of replacing them |
| `-clip name` |  | target animation clip name or 0-based index (default all clips) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-rename name` |  | new clip name when mirroring a single clip |
| `-suffix suffix` |  | optional suffix appended to each mirrored clip name (e.g. \_mirrored) |
| `-swap-lr` | `true` | swap animation channel targets between matched Left/Right bone pairs |

## kiln animdrop

Remove or filter animation clips in a .glb and compact orphaned binary buffers.

```sh
kiln animdrop [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | remove every animation clip from the .glb; excludes -drop and -keep |
| `-drop patterns` |  | comma-separated clip patterns (names, 0-based indices, or globs) to remove; excludes -keep and -all |
| `-drop-empty` |  | remove any animation clip with 0 channels or 0 duration |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep patterns` |  | comma-separated clip patterns (names, 0-based indices, or globs) to keep; excludes -drop and -all |
| `-o file` |  | output file (.glb), required |

## kiln animresample

Bake and resample glTF animation tracks onto a uniform game framerate.

```sh
kiln animresample [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name or 0-based index (default all clips) |
| `-fps fps` | `30` | target uniform sampling rate in fps (1..240) |
| `-include-end` | `true` | append exact clip endTime as final keyframe when duration is not a multiple of 1/fps |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-step` |  | preserve STEP interpolation channels untouched instead of resampling to LINEAR |
| `-o file` |  | output file (.glb), required |

## kiln loopcut

Insert evenly spaced edge loops across a quad edge ring picked by a point or a plane (Blender Loop Cut and Slide).

```sh
kiln loopcut [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-at coordinate` |  | world coordinate of the -axis plane |
| `-axis axis` |  | cut every ring with an edge crossing the plane axis = -at: x, y or z |
| `-cuts int` | `1` | evenly spaced loops to insert per ring (1-256) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-near x,y,z` |  | cut the ring of the quad edge closest to this world x,y,z point |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-loopcut.glb) |
| `-offset-sharp distance` |  | instead of picking a ring, insert holding loops this distance in world units from every sharp quad edge, on both sides, so subdiv keeps the edges crisp (Blender Offset Edge Loops) |
| `-seams` |  | with -offset-sharp, also hold UV seams and open boundaries, where materials meet |
| `-sharp-angle degrees` | `30` | with -offset-sharp, dihedral angle in degrees (above 0, up to 180) past which an edge is sharp |
| `-slide [-1, 1]` |  | slide the loops along the ring edges in \[-1, 1\]; positive moves toward +axis with -axis, or toward the larger end of the picked edge's dominant axis with -near |
| `-smoothness factor` |  | bend new vertices off the straight edges along the surface curvature by this factor (0 keeps them on the edges) |

## kiln lattice

Deform a model with a fitted u,v,w control-point lattice (Blender Lattice modifier).

```sh
kiln lattice [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | preset long axis: x, y or z |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-group substrings` |  | deform only objects whose object or node name contains one of these comma-separated substrings; the lattice fits them alone |
| `-interp interpolation` | `bspline` | interpolation between control points: linear, cardinal, catmull-rom or bspline |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-lattice.glb) |
| `-points i,j,k:dx,dy,dz;...` |  | control point offsets in metres as i,j,k:dx,dy,dz;..., added to the preset |
| `-points-file file` |  | JSON file with an array of {"i","j","k","offset":\[dx,dy,dz\]} control point offsets |
| `-preset displacement` | `none` | procedural control-point displacement: none, bulge, pinch, taper or twist |
| `-res u,v,w` | `2,2,2` | control points along x,y,z as u,v,w, each 1-64 |
| `-strength strength` | `0.5` | preset strength in \[-10, 10\]; for twist, the far end's turn in half turns |

## kiln unsubdiv

Reverse grid-like subdivision by dissolving checkerboard quad-grid vertices (Blender Un-Subdivide Decimate).

```sh
kiln unsubdiv [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-iterations n` | `1` | subdivision levels n to reverse (1-10); one equals two of Blender's Un-Subdivide iterations |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-unsubdiv.glb) |

## kiln quadify

Join adjacent triangles into quads, best-shaped first (Blender Tris to Quads).

```sh
kiln quadify [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-face-angle degrees` | `40` | maximum angle in degrees (0-180) between the normals of two triangles that join; 180 disables the check |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-materials` |  | do not join triangles with different materials |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-quadify.obj); .obj writes quad faces, other formats keep the paired triangles next to each other |
| `-seams` |  | do not join across seams: edges whose vertices are split, or that cross parts |
| `-shape-angle degrees` | `40` | maximum deviation in degrees (0-180) of each quad corner from a right angle; 180 disables the check |
| `-sharp` |  | do not join across sharp edges, where the vertex normals differ |
| `-uvs` |  | do not join across edges whose UVs differ |
| `-vcols` |  | do not join across edges whose vertex colours differ |

## kiln fcurve

Stack Blender Graph Editor F-curve modifiers (stepped, noise, cycles, generator) on glTF animation channels and bake them, or write keyed curves as NSGo Game curve resources.

```sh
kiln fcurve [flags] <input.glb> | -export nsgo -key <curve>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | animation clip name to modify (all clips when omitted) |
| `-end seconds` |  | extend the bake to this time in seconds so cycles repeat past the clip's end |
| `-export engine` |  | write the -key curves for this engine instead of editing a .glb: nsgo, an NSGo Game curve resource \<name>.curve.yaml in -o per curve, its linear, constant, bezier and shared easing segments and a trailing endless cycles key for key, the rest baked at -fps |
| `-fps rate` |  | bake rate in frames per second, which also sets the frame unit of step, scale and offset (0 infers it from the clip's keys, else 30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key curve` |  | with -export, a keyed scalar curve (repeatable): '\<name> = \<t>:\<value>\[@\<ease>\]; ... \[\| \<modifier>\]...', as matanim's -key with a file name for the target, e.g. 'jump = 0:0; 0.3:1@bezier; 1:0 \| cycles'; -mod modifiers follow each curve's own |
| `-mod spec` |  | modifier spec kind\[:key=value,...\], repeatable and applied top to bottom: stepped:step=2,offset=0; noise:scale=1,strength=1,phase=1,offset=0,depth=0; cycles:mode=repeat\|offset\|mirror (or before=,after= with none),count=0; generator:c0=0,c1=1,...,c9,additive=false,index (frame-number polynomial; coefficients given replace the default y=frame); every kind also takes influence=1 and a start=,end= frame range with blendin=,blendout= |
| `-node glob` | `*` | node name glob selecting the channels to modify |
| `-o file` |  | output file (.glb), or with -export the directory the curve files go in, required |
| `-path paths` | `all` | comma-separated channel paths: translation, rotation, scale, weights or all |
| `-seed seed` |  | noise seed |

## kiln driver

Bake Blender-style drivers and RBF pose drivers into a .glb clip: drive morph weights or node channels from expressions over other channels or from target poses of joints.

```sh
kiln driver [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bake` | `true` | bake the drivers into the clip; -bake=false with -export only stores them, and needs no clip |
| `-clip clip` |  | animation clip to sample and write (defaults to the first) |
| `-driver driver` |  | inline driver (repeatable, evaluated after the -drivers file), e.g. 'Body/morph:fix = clamp(bend / radians(90), 0, 1); bend = rotation\_diff:UpperArm,Forearm' |
| `-drivers file` |  | YAML or JSON file listing drivers (without it or -driver, the drivers the input stores in extras.kiln\_drivers), evaluated in order each frame: {target: {node, channel, rotationMode}, type: scripted\|average\|sum\|min\|max, expression, variables: \[{name, type: single\_prop\|transform\|rotation\_diff\|distance, node, channel, nodes, space: world\|local, rotationMode}\]}; channels are loc\_x..loc\_z, rot\_x..rot\_z (radians), scale\_x..scale\_z and morph:\<target>, and transform reads rot\_w with rotationMode quaternion or swing and twist with swing\_twist\_x..z |
| `-export` |  | also store the drivers in each target node's extras.kiln\_drivers for an engine to evaluate at runtime, replacing stored drivers of the same target and keeping the others |
| `-export-json file` |  | also write the exported drivers to this JSON sidecar file (implies -export) |
| `-fps rate` |  | sample at this rate instead of the clip's key times (0 uses its key times) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-rbf file` |  | YAML or JSON file of RBF pose drivers, evaluated before the drivers each frame: {rbf: \[{name, sources: \[joint\], distance: quaternion\|swing\|twist, twistAxis: auto\|x\|y\|z, radius (degrees, 0 is the mean pose distance), normalize, regularization, outputs: \[\<node>/\<channel>\], poses: \[{name, clip, time, rotations: {joint: \[x, y, z\] degrees}, quaternions: {joint: \[x, y, z, w\]}, values: \[one per output\]}\]}\]}; -export stores them in the first source's extras.kiln\_rbf |
| `-rbf-json file` |  | write the RBF drivers' solver data (poses, Gaussian kernel coefficients and Unreal Pose Driver settings) to this JSON file |
| `-unreal file` |  | write an Unreal Editor Python file that makes a PoseAsset of each RBF driver's poses clip, which this also adds to the output |

## kiln dirtyvc

Blender-style Dirty Vertex Colors: a concavity mask from vertex normals and neighbour directions, welded across UV seams, into COLOR\_0, a named attribute or a UV-baked PNG.

```sh
kiln dirtyvc [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attr name` |  | write the mask as this FLOAT vertex attribute name (leading underscore, e.g. \_DIRT) and keep COLOR\_0 |
| `-bake png` |  | also bake the mask through UV0 into this grayscale png |
| `-blur-iterations passes` | `1` | blur passes over mesh edges (0-40) |
| `-blur-strength weight` | `1` | weight of the neighbours in each blur pass (0.01-1) |
| `-clean-angle degrees` | `180` | degrees at and above which a ridge is fully clean (0-180) |
| `-dirt-angle degrees` |  | degrees at and below which a crevice is fully dirty (0-180, below -clean-angle) |
| `-dirt-only` |  | keep only the dirt: everything at or above the midpoint becomes white |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `replace` | combine mode with existing COLOR\_0: replace or multiply |
| `-normalize` | `true` | stretch the mask to the mesh's own darkest and lightest vertex instead of the dirt and clean angles |
| `-o file` |  | output GLB file (required) |
| `-size pixels` | `1024` | bake pixels per side (8-8192) |

## kiln ocean

Bake a Blender Ocean-style Tessendorf FFT ocean into tileable, loopable displacement, normal and foam map sequences and a displaced grid .glb.

```sh
kiln ocean [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-choppiness factor` | `1` | horizontal crest-sharpening factor (>= 0) |
| `-damping fraction` | `0.5` | fraction in \[0, 1\] removed from waves travelling against the wind |
| `-depth metres` | `200` | water depth in metres, slowing long waves in shallow water |
| `-disp-range metres` |  | displacement encoding range in metres (0 = largest offset across the baked frames) |
| `-displacement mode` | `xyz` | displacement map mode: xyz (RGB = x, height, z) or height (grayscale) |
| `-fetch km` | `120` | JONSWAP wind fetch in km |
| `-foam-coverage threshold` | `0.75` | Jacobian threshold below which foam starts (0 = only where waves fold) |
| `-fps rate` | `24` | map sequence frame rate |
| `-frames frames` | `1` | number of map frames to bake (1-10000) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | quantize wave frequencies so the sequence repeats seamlessly after -loop-period |
| `-loop-period seconds` |  | -loop repeat period in seconds (default frames/fps, so frame N equals frame 0) |
| `-maps maps` | `displacement,normal,foam` | comma-separated maps to bake: displacement, normal, foam |
| `-mesh .glb` |  | optional displaced grid .glb at -time |
| `-out-dir directory` |  | output directory for \<map>\_NNNN.png sequences and ocean.json |
| `-resolution size` | `64` | FFT grid and map size per side, a power of two (8-1024) |
| `-seed seed` |  | deterministic integer seed |
| `-sharpen-peak gamma` | `3.3` | JONSWAP peak enhancement gamma in \[1, 7\] |
| `-size factor` | `1` | horizontal scale factor of the surface, leaving wave height unchanged |
| `-smallest-wave metres` | `0.01` | wavelength in metres below which waves are suppressed |
| `-spatial-size metres` | `50` | simulated tile width in metres; sets the longest wave |
| `-spectrum spectrum` | `phillips` | wave spectrum: phillips, pierson-moskowitz, jonswap |
| `-time seconds` |  | simulation time of the first frame and of -mesh in seconds |
| `-wave-alignment exponent` |  | exponent aligning waves to the wind direction (0 = all directions) |
| `-wave-direction degrees` |  | wind direction in degrees from +x toward +z |
| `-wave-scale factor` | `1` | wave height factor |
| `-wind-velocity m/s` | `30` | wind speed in m/s (0 gives flat water) |

## kiln softbody

Bake a Blender-style soft body (jelly, slimes, bouncy props, flesh jiggle) that follows the model's clip into a morph-target GLB or VAT bundle.

```sh
kiln softbody [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bending stiffness` | `0.5` | bending spring stiffness across neighbouring triangles, in \[0, 1\] |
| `-clip clip` |  | embedded animation clip the goal follows (default the first clip; a model without clips keeps a static goal) |
| `-damping damping` | `0.5` | edge spring damping in \[0, 1\] |
| `-drop height` |  | drop the model from this height in metres onto the ground at frame 0 |
| `-field spec` |  | Blender force field spec type\[:key=value,...\], repeatable: type force, wind, vortex, turbulence, drag, harmonic; keys shape (point, plane), origin=x,y,z, direction=x,y,z (the axis, default +y), strength (N on 1 kg; positive force repels), noise, seed, size (turbulence), linear and quadratic (drag), damping (harmonic), falloff (none, sphere, tube), power, minDistance, maxDistance; pushes every free point, divided by -mass |
| `-format format` | `morph` | export format: morph, vat (vat writes clothbake's bundle layout) |
| `-fps fps` | `24` | simulation and playback fps (1-120) |
| `-frames frames` |  | baked frames (0 covers the clip, or 48 for a static model; max 600) |
| `-friction friction` | `0.5` | media (air) friction slowing every point, in \[0, 50\] |
| `-goal weight` | `0.7` | uniform goal weight in \[0, 1\]; 1 follows the input exactly, 0 is free |
| `-goal-damping damping` | `0.2` | goal spring damping toward the goal's velocity in \[0, 1\] |
| `-goal-gradient axis` |  | goal weights rising along an axis: x, y or z, signed (+y pins the top, -y the bottom) |
| `-goal-max weight` | `1` | goal weight that a painted or gradient weight of 1 maps to |
| `-goal-min weight` |  | goal weight that a painted or gradient weight of 0 maps to |
| `-goal-stiffness stiffness` | `0.5` | goal spring stiffness in \[0, 1\] |
| `-goal-vcolor channel` |  | read goal weights from a COLOR\_0 channel: r, g, b or a |
| `-gravity gravity` | `-9.81` | vertical gravity acceleration in m/s^2 |
| `-ground y` | `auto` | ground plane y: a height in metres, auto (the lowest goal point) or none |
| `-ground-friction friction` | `0.5` | ground contact friction in \[0, 1\] |
| `-impulse vx,vy,vz` | `0,0,0` | initial velocity vx,vy,vz in m/s given to every free point |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mass kg` | `1` | mass of each point in kg |
| `-o .glb` |  | output .glb file (required for -format morph unless -out-dir is set) |
| `-out-dir directory` |  | output directory for -format vat (vat\_pos.png, vat\_norm.png, softbody.json and base .glb) |
| `-pull stiffness` | `0.5` | edge spring stiffness when stretched, in \[0, 1\] |
| `-push stiffness` | `0.5` | edge spring stiffness when compressed, in \[0, 1\] |
| `-substeps steps` | `8` | fixed solver steps per frame (1-64) |

## kiln rigidbody

Simulate a Blender-style rigid body world and bake every active body's motion into an animation clip.

```sh
kiln rigidbody [flags] <scene.yaml|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angular-damping fraction` | `0.1` | default fraction of angular velocity lost per second, in \[0, 1\] |
| `-angular-velocity x,y,z` | `0,0,0` | default initial angular velocity x,y,z in rad/s |
| `-bodies file` |  | YAML or JSON file of per-node rules: a bodies list of {match: \<glob on node names>, type, shape, mass, friction, bounciness, linearDamping, angularDamping, velocity, angularVelocity, animated, deactivation, collections, surface}, later rules winning over earlier ones and over the flags, and a constraints list of {a, b: \<globs>, type, pivot, axis, angle, distance, linear, angular, springs, velocity, angularVelocity, maxImpulse, maxAngularImpulse, breakable, threshold, disableCollisions} |
| `-bounciness e` |  | default restitution e in \[0, 1\]; a contact uses the larger of both bodies' |
| `-clip name` | `rigidbody` | name of the baked clip |
| `-collections collections` | `1` | default collision collections, comma-separated numbers from 1 to 20: two bodies collide only when they share one, as Blender's Collision Collections; the -ground plane collides with all |
| `-connect type` |  | link every pair of touching active bodies, such as kiln fracture shards, with a constraint of this type: fixed, point, hinge, slider, piston, generic, generic\_spring, motor (Blender's Connect) |
| `-connect-pattern pattern` | `all` | -connect pattern: all links every touching pair, nearest only the shortest links that still join each touching cluster |
| `-connect-threshold impulse` | `10` | breaking impulse in N\*s of each -connect link per substep; 0 makes them unbreakable |
| `-connect-tolerance metres` | `0.01` | widest gap in metres between two colliders that -connect still treats as touching |
| `-contact-events` |  | add a contact clip event each time two bodies, one of them active, begin touching, for impact sounds and debris: the surface pair as payload (Unity's string), the approach speed as its float, and the bodies, surface types, speed, impulse, point and normal as data; a passive mesh body makes none |
| `-contact-max-per-frame N` | `8` | -contact-events: most new events N a frame keeps, the fastest; 0 keeps all |
| `-contact-min-speed speed` | `0.5` | -contact-events: slowest approach speed in m/s along the contact normal that makes an event |
| `-contact-window seconds` | `0.1` | -contact-events: seconds within which a pair's next contact begin folds into its last event instead of making another |
| `-deactivation` | `true` | let resting bodies fall asleep (Blender's Enable Deactivation) |
| `-decimate tolerance` |  | drop keys a linear blend reproduces within this translation tolerance in metres (0 keeps every frame) |
| `-decimate-rot degrees` | `0.25` | rotation tolerance in degrees for -decimate |
| `-events-sidecar unity` |  | also write the output's clip events for an engine's importer, as clip events -export does: unity (\<stem>.events.unity.yaml), unreal (\<stem>.events.unreal.json and .py) or godot (\<stem>.events.tres) |
| `-explode x,y,z` |  | explosion centre x,y,z in metres: each active body gets -force away from it at frame 0 |
| `-field spec` |  | Blender force field spec type\[:key=value,...\], repeatable: type force, wind, vortex, turbulence, drag, harmonic; keys shape (point, plane), origin=x,y,z, direction=x,y,z (the axis, default +y), strength (N on 1 kg; positive force repels), noise, seed, size (turbulence), linear and quadratic (drag), damping (harmonic), falloff (none, sphere, tube), power, minDistance, maxDistance; pushes every active body at its centre of mass, and a -bodies file takes the same keys in a fields list |
| `-force N*s` |  | explosion impulse in N\*s, divided by the squared distance beyond 1 m (needs -explode) |
| `-fps rate` | `24` | frame rate of the baked clip, in frames per second |
| `-frames N` | `250` | frames N to simulate; the clip keys frames 0 to N |
| `-friction coefficient` | `0.5` | default Coulomb friction coefficient (>= 0); a contact uses the geometric mean of both bodies' |
| `-gravity x,y,z` | `0,-9.81,0` | world gravity x,y,z in m/s^2 |
| `-ground` |  | add an invisible static ground plane at -ground-y |
| `-ground-surface name` | `default` | -contact-events: surface type name of the -ground plane; a body's comes from a bodies rule's surface or its materials' kiln surfacetype tags |
| `-ground-y metres` |  | height of the -ground plane in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear-damping fraction` | `0.04` | default fraction of linear velocity lost per second, in \[0, 1\] |
| `-mass kg` | `1` | default mass in kg (> 0) |
| `-o file` |  | output file (.glb): the input with the baked clip added (default out/\<name>-rigidbody.glb) |
| `-shape shape` | `convex` | default collision shape fitted in each node's frame: box, sphere, capsule, convex, compound (one convex hull per drawing child, as Blender's Compound Parent) or mesh (passive only) |
| `-solver-iterations N` | `10` | constraint solver iterations N per substep |
| `-source-clip name` |  | input clip name that animated passive bodies follow (default the first) |
| `-substeps N` | `10` | simulation substeps N per frame |
| `-type type` | `active` | default body type: active (simulated and keyed), passive (a collider, static or animated) or none (left out) |
| `-velocity x,y,z` | `0,0,0` | default initial velocity x,y,z in m/s |

## kiln vweight

Run Blender's Vertex Weight Edit, Mix or Proximity modifier on a joint's skin weights or a COLOR\_0 channel, renormalizing skins to at most 4 influences.

```sh
kiln vweight [flags] <edit|mix|proximity> <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-threshold t` |  | edit: add vertices outside -group whose new weight reaches t |
| `-curve points` |  | control points x:y,... in \[0, 1\] for -falloff curve, a monotone cubic as kiln texcurves uses |
| `-default weight` |  | edit and mix: weight of vertices outside -group |
| `-default-b weight` |  | mix: weight of vertices outside -group-b |
| `-falloff mapping` |  | edit and proximity: mapping linear, sharp, smooth, root, sphere, random, step or curve (default linear) |
| `-group channel` |  | channel to modify: joint:\<name> (that joint's skin weights), color:r\|g\|b\|a (a COLOR\_0 channel); for mix, group A |
| `-group-b channel` |  | mix: channel B, also group:\<name> from -groups |
| `-groups file` |  | modifier stack file (\*.modifiers.yaml) whose vertexGroups group:\<name> channels read |
| `-invert` |  | edit and proximity: invert the mapped weight (1 - w) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask channel` |  | channel whose weight scales the effect per vertex: joint:, color: or group:\<name> |
| `-mask-factor factor` | `1` | global influence factor in \[0, 1\] |
| `-max-dist distance` | `1` | proximity: distance mapped to weight 1; below -min-dist, weights fall with distance |
| `-max-influences N` | `4` | most joints N (1-4) a rewritten skin vertex keeps, pruning the smallest |
| `-min-dist distance` |  | proximity: distance mapped to weight 0 |
| `-mix-mode mode` |  | mix: mode set, add, subtract, multiply, divide, difference, average, min or max (default set) |
| `-mix-set set` |  | mix: vertices set to affect: all, a, b, or (A or B) or and (A and B) (default and) |
| `-mode origin` |  | proximity: measure to the target's origin: object, or its geometry: geometry (default object) |
| `-nearest elements` |  | proximity -mode geometry: target elements vertex, edge and face, comma-separated (default vertex) |
| `-normalize` |  | remap the affected weights so they span \[0, 1\] |
| `-o .glb` |  | output .glb file (default out/\<name>-vweight.glb) |
| `-remove-threshold t` |  | edit: remove members whose new weight falls below t |
| `-seed seed` |  | seed of -falloff random |
| `-target node` |  | proximity: node to measure distance to; its own meshes are left alone |

## kiln bbone

Split Blender-style bendy bones (B-Bones) into real segment joints with redistributed weights and retargeted clips.

```sh
kiln bbone [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones names` |  | comma-separated skin joint names or glob patterns to split (required) |
| `-ease-in factor` | `1` | head handle length factor; 0 gives a straight start |
| `-ease-out factor` | `1` | tail handle length factor; 0 gives a straight end |
| `-fps rate` | `30` | clip sample rate between source keys (0 keeps the source key times) |
| `-handle mode` | `auto` | handle mode: auto (connected parent and child), absolute (parent and child, connected or not) or tangent (their directions) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb, default out/\<name>-bbone.glb) |
| `-roll-in degrees` |  | head twist in degrees, added on top of the rest pose |
| `-roll-out degrees` |  | tail twist in degrees, added on top of the rest pose |
| `-scale-in scale` | `1` | head thickness scale, added on top of the rest pose |
| `-scale-out scale` | `1` | tail thickness scale, added on top of the rest pose |
| `-segments N` | `4` | B-Bone segments N (2-32); each bone gets N+1 joints from head to tail |

## kiln boids

Bake a Blender-style boid flock (separate, flock, goal, avoid, avoid\_collision, follow\_leader, average\_speed rules) into a glTF animation with one node per boid.

```sh
kiln boids [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent file` |  | boid model file (.glb, .gltf, .obj, .stl, \*.cad.yaml, \*.sculpt.yaml), facing -forward with +Y up; required |
| `-agent-clip name` |  | agent animation name each boid loops from a random phase, such as a flap cycle (default: the agent's first clip) |
| `-air-min-speed fraction` |  | minimum flight speed as a fraction of -max-speed |
| `-avg-speed fraction` | `0.5` | average\_speed rule speed as a fraction of -max-speed |
| `-avoid points` |  | avoid rule predators: points x,y,z or -world node names, separated by ; |
| `-avoid-radius metres` | `6` | avoid rule fear radius around each predator in metres |
| `-banking factor` | `1` | roll into turns factor (1 banks like a coordinated turn, 0 stays level) |
| `-count N` | `24` | number of boids N |
| `-decimate metres` |  | drop keyframes within this translation error in metres (0 keeps every frame) |
| `-decimate-rot degrees` | `0.5` | rotation error in degrees allowed when -decimate is set |
| `-eval mode` | `fuzzy` | rule evaluation mode: fuzzy (first rule that changes course decides), random (one rule picked by weight) or average (weighted mean) |
| `-field spec` |  | Blender force field spec type\[:key=value,...\], repeatable: type force, wind, vortex, turbulence, drag, harmonic; keys shape (point, plane), origin=x,y,z, direction=x,y,z (the axis, default +y), strength (N on 1 kg; positive force repels), noise, seed, size (turbulence), linear and quadratic (drag), damping (harmonic), falloff (none, sphere, tube), power, minDistance, maxDistance; accelerates every boid after its brain steers, still capped at -max-speed |
| `-flock-radius metres` | `4` | flock rule neighbourhood radius in metres |
| `-forward axis` | `+z` | agent forward axis: +z, -z, +x or -x |
| `-fps second` | `24` | frames per second |
| `-frames frames` | `120` | number of baked frames |
| `-fuzziness threshold` | `0.5` | fuzzy mode threshold: a rule decides when its wanted velocity differs by more than this times the current speed |
| `-goal x,y,z` |  | goal rule target: a point x,y,z, a path x,y,z;x,y,z;... travelled over the clip, or a -world node name |
| `-height metres` |  | clearance in metres kept above the -world surface below each boid |
| `-include-world` |  | write the -world mesh into the output .glb |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leader-distance metres` | `1.5` | follow\_leader distance in metres behind the boid ahead (boid 0 leads) |
| `-level amount` |  | average\_speed rule amount in \[0, 1\] that levels the flight |
| `-look-ahead seconds` | `1` | avoid\_collision look-ahead in seconds |
| `-max-acc fraction` | `0.5` | maximum speed change per second as a fraction of -max-speed |
| `-max-ang-acc fraction` | `0.5` | maximum turn rate as a fraction of 180 degrees per second (Blender's Max Angular Velocity) |
| `-max-speed m/s` | `10` | maximum flight speed in m/s |
| `-o .glb` |  | output .glb file (required) |
| `-pitch factor` | `1` | nose follows climb and dive factor in \[0, 1\] |
| `-report file` |  | output JSON report file (default: \<out>.boids.json) |
| `-rules rules` | `avoid_collision,separate,flock` | ordered boid brain rules with optional weights, such as separate:1.5,flock,goal:0.5 (separate, flock, goal, avoid, avoid\_collision, follow\_leader, average\_speed) |
| `-scale scale` | `1` | uniform boid scale |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-separation metres` |  | separate rule personal space radius in metres (0: three body radii) |
| `-spawn x,y,z` | `0,2,0` | spawn box centre x,y,z |
| `-spawn-size w,h,d` | `6,2,6` | spawn box size w,h,d |
| `-substeps steps` | `2` | fixed simulation steps per frame |
| `-wander amount` | `0.1` | average\_speed rule random heading change amount |
| `-world file` |  | optional scene, terrain or collider file the boids avoid, cannot fly through and keep -height above |

## kiln quadremesh

Retopologize a mesh into quad-dominant faces along a smooth cross field (Blender QuadriFlow remesh).

```sh
kiln quadremesh [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-edge-length length` |  | target quad edge length in world units, instead of -faces |
| `-faces count` | `5000` | target count of output faces over all parts (6-1000000) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-quadremesh.obj); .obj writes quad faces, other formats keep each quad's two triangles next to each other |
| `-preserve-boundary` | `true` | align the quads to open boundaries and keep vertices on them |
| `-preserve-sharp` |  | align the quads to sharp edges and keep vertices on them |
| `-seed seed` |  | random seed of the initial fields; the same seed gives the same mesh |
| `-sharp-angle degrees` | `30` | dihedral angle in degrees (0-180, exclusive) above which an edge is sharp |
| `-smooth passes` | `2` | relaxation passes after extraction, each reprojected onto the input (0-100) |

## kiln dynpaint

Bake brushes moving over a canvas into paint, wetness, displacement or simulated water-wave maps or vertex data (Blender Dynamic Paint).

```sh
kiln dynpaint [flags] -canvas <ground.glb> (-brush <brush.glb> | -brush-node <glob> | -path <x,y,z;...>)
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brush file` |  | brush model or scene file, moved by its glTF animation |
| `-brush-mode mode` | `proximity` | mode: volume paints inside the brush (a -radius sphere for -path), proximity also within -radius of it |
| `-brush-node glob` |  | node name glob picking the brush meshes (nodes or their ancestors), from -brush or, without it, out of the canvas file |
| `-canvas file` |  | canvas model or scene file to paint, taken at its rest pose (required) |
| `-clip name` |  | glTF animation name that moves the brush (default the first) |
| `-color colour` | `#000000` | paint colour #rrggbb |
| `-dilate pixels` | `4` | UV gutter pixels the image maps bleed into |
| `-dissolve seconds` |  | seconds a full value takes to fade away (0 never fades) |
| `-dry seconds` |  | seconds a fully wet point takes to dry (wetmap; 0 never dries) |
| `-falloff falloff` | `smooth` | proximity falloff over -radius: smooth, constant or ramp |
| `-final` |  | write only the last frame's image map |
| `-format format` | `image` | output format: image (PNG maps through the canvas UVs) or vertex (COLOR\_0, or moved vertices for displace) |
| `-fps rate` | `30` | rate in frames per second (1-240) |
| `-frames count` |  | frame count to simulate (0 = the brush clip's length, or one second) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop frames` |  | cross-fade this many frames simulated past the last into the first, so the waves sequence loops seamlessly |
| `-max-depth metres` | `0.05` | deepest displacement in metres (displace); for waves how deep a full-strength brush pushes the water, and the height maps' +- range |
| `-o file` |  | vertex output file ending in .glb (default out/\<canvas>-dynpaint.glb) |
| `-out-dir directory` |  | image map directory (default out/\<canvas>-dynpaint) |
| `-path x,y,z;x,y,z;...` |  | point brush route x,y,z;x,y,z;... in world metres, travelled at constant speed from the first frame to the last |
| `-radius metres` | `0.25` | proximity distance, and a -path brush's sphere radius, in metres |
| `-sheet` |  | also pack the waves height and normal frames into flipbook sheets with a UV manifest |
| `-size pixels` | `1024` | image map size in pixels (8-8192) |
| `-spline` |  | route -path on a Catmull-Rom spline through its points |
| `-strength strength` | `1` | brush strength per step (0-10); above 1 saturates the falloff edge sooner |
| `-substeps steps` | `-1` | brush steps between frames (0-64; -1 keeps each step's travel within half the radius) |
| `-surface type` | `paint` | canvas type: paint (colour and alpha), wetmap, displace or waves (a simulated water height field, as height and normal maps or a morph-target clip) |
| `-wave-clamp metres` |  | deepest brush reach in metres the waves feel (0 no clamp) |
| `-wave-damping share` | `0.04` | share of wave velocity lost per 1/24 s of wave time (0-1) |
| `-wave-factor factor` | `1` | brush wave factor (-2 to 2; negative pulls the water up) |
| `-wave-smoothness limit` | `1` | limit on wave steepness, higher is smoother (0 off, up to 10) |
| `-wave-speed speed` | `1` | waves speed, relative to the canvas size (0-10\] |
| `-wave-spring strength` | `0.2` | strength pulling the water back to rest (0-1) |
| `-wave-timescale factor` | `1` | wave time per second of the bake, as a factor (0-3\] |
| `-wave-type type` | `change` | brush wave type: change (moving brushes push), depth (an obstacle held at the brush depth), force (sets velocity) or reflect (a wall) |
| `-wrap` |  | link opposite edges of the UV grid so the waves maps tile (waves, -format image) |

## kiln text3d

Build extruded, bevelled 3D text from a font as a mesh (Blender Text object).

```sh
kiln text3d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align string` | `left` | horizontal alignment of each line on X = 0: left, center, right, justify; justify stretches the word gaps of every line but the last to the widest |
| `-bevel-depth metres` |  | metres the bevel rounds the edges out and the caps forward |
| `-bevel-resolution segments` | `4` | extra bevel profile segments, 0-32; 0 is a straight chamfer |
| `-char-spacing factor` | `1` | advance factor of every character |
| `-color #rrggbb` | `#e8e8e8` | sRGB #rrggbb of the front and back faces |
| `-extrude depth` | `0.1` | depth in metres the text extends each way along Z, so it is twice this thick |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fill string` | `both` | which caps to close: both, front, back, none |
| `-font file` | `regular` | TrueType or OpenType font file, or an embedded Go font: regular, bold, italic, bolditalic, mono, monobold |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-spacing factor` | `1` | line height factor |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/text3d.glb) |
| `-offset metres` |  | metres every outline grows, or shrinks when negative |
| `-resolution segments` | `12` | straight segments per curve of an outline, 1-64 |
| `-side-color #rrggbb` | `#8c8c8c` | sRGB #rrggbb of the extruded and bevelled sides |
| `-size size` | `1` | em size in metres |
| `-text text` |  | UTF-8 text to build, with \\n for a line break and \\\\ for a backslash (required) |
| `-valign string` | `baseline` | vertical alignment on Y = 0: baseline (of the first line), top, center or bottom |
| `-word-spacing factor` | `1` | advance factor of whitespace |

## kiln surfacedeform

Blender-style Surface Deform: bind a mesh to a target surface at rest and follow the target's deformation, as moved geometry, same-named morph targets for each of the target's, or per-frame morph targets for a target clip.

```sh
kiln surfacedeform [flags] <mesh.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bind-max-dist metres` |  | leave vertices farther than this many metres from the target unbound and unmoved (0 binds all) |
| `-clip clip` |  | embedded glTF clip of the target to bake into one morph target per frame and a same-named clip playing them |
| `-falloff power` | `4` | interpolation falloff power: higher binds each vertex more tightly to its nearest faces (> 0) |
| `-fps rate` | `30` | sampling rate in frames per second for -clip |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-morphs` |  | write a same-named morph target onto the mesh for every morph target of the target |
| `-o file` |  | output GLB file (default out/\<name>-surfacedeform.glb) |
| `-strength factor` | `1` | displacement factor: 0 keeps the mesh, 1 follows the target |
| `-target file` |  | target mesh file in its rest state (.glb, .gltf, .obj, .stl or \*.scene.yaml), required |
| `-target-deformed file` |  | deformed target file with the rest target's parts and vertex counts; the mesh's geometry follows it |

## kiln ikchain

Bake Blender-style Inverse Kinematics constraints on bone chains of any length (tails, tentacles, arms, legs) into a .glb clip.

```sh
kiln ikchain [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip clip` |  | animation clip to sample and write (defaults to the first) |
| `-fps second` | `30` | samples per second added to the clip's key times (0 to 240; 0 samples at key times only), also the rate of -new-clip |
| `-frames count` |  | sample count of a -new-clip clip |
| `-ik constraint` |  | inline IK constraint (repeatable, solved after the -iks file), e.g. 'tip=Hand; chain=3; target=Ball; pole=Elbow; limit=Forearm x:0,150'; a target or pole is a node, x,y,z or t:x,y,z\|t:x,y,z, influence a number or t:v,t:v |
| `-iks file` |  | YAML or JSON file listing IK constraints, solved in order each frame: {name, tip, chain (0 = to the root), useTail, target and pole (a node, \[x, y, z\] or {path: \[{time, point}\]}), poleAngle (degrees), iterations, tolerance, weight, rotationWeight, stretch, influence (a number or \[{time, value}\]), bones: {\<bone or \*>: {stiffness: {x, y, z}, lock: \[x, y, z\], limit: {x: \[min, max\]} (degrees from rest), stretch}}} |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-new-clip name` |  | create a clip of this name from the rest pose instead, with -frames samples at -fps |
| `-o file` |  | output file (.glb), required |

## kiln soundbake

Bake a .wav's band-passed loudness envelope onto node channels or morph weights, as Blender's Sound to Samples, for audio-reactive props and equalizer bars.

```sh
kiln soundbake [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accumulate` |  | sum the envelope's rises so the value only grows |
| `-additive` |  | with -accumulate, also follow the envelope's falls, as Blender's Additive |
| `-attack seconds` | `0.005` | envelope rise time in seconds to 90% of a step |
| `-bands N` | `1` | split -low-freq..-high-freq into N log-spaced bands (1-64), band i driving the i-th node, in name order, of each target's glob |
| `-clip clip` | `sound` | animation clip to key, rewritten in place when the model has it (keeping its other channels), else appended |
| `-end second` |  | last second of the sound to bake (0 bakes to its end) |
| `-fps rate` | `30` | key rate per second (1-240) |
| `-high-freq Hz` | `100000` | low-pass cutoff in Hz (at or above half the sample rate keeps the highs) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-low-freq Hz` |  | high-pass cutoff in Hz (0 keeps the lows) |
| `-map rule` |  | rule keying one target with its own range (repeatable), e.g. 'target=Speaker/scale.y, min=1, max=1.3' |
| `-maps file` |  | YAML or JSON file listing {target, min, max}, read before -map and -target |
| `-max value` | `1` | value -target writes for a full-scale envelope |
| `-min value` |  | value -target writes for silence |
| `-normalize` |  | scale each band so its loudest key reaches 1 |
| `-o file` |  | output file (.glb), required |
| `-release seconds` | `0.2` | envelope fall time in seconds to 10% after a step |
| `-sound file` |  | 16-bit PCM file (.wav), required; stereo is mixed to mono |
| `-square` |  | gate the envelope to 0 or 1 at -square-threshold, keyed with step interpolation |
| `-square-threshold level` | `0.1` | level at which -square switches on |
| `-start second` |  | first second of the sound to bake; keys start at clip time 0 |
| `-target target` |  | target channel driven from -min to -max (repeatable): \<node>/translation.x\|y\|z, \<node>/rotation.x\|y\|z (degrees composed onto the rotation), \<node>/scale.x\|y\|z or \<node>/morph:\<name>; a node glob such as 'Bar\*' drives every match |
| `-threshold amplitude` |  | amplitude below which the input counts as silence |

## kiln audiobake

Analyse a .wav's loudness, beat onsets and low, mid and high bands and bake one of them onto node channels, morph weights or emissive strength, for speakers, music-reactive props and pulsing VFX; or export the beat times, a rhythm-game tempo map (NSGo Game beat map or osu! timing points), note markers and a click track.

```sh
kiln audiobake [flags] [input.glb]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attack seconds` | `0.01` | envelope and band rise time in seconds to 90% of a step |
| `-beatmap file` |  | write the tempo map to file: an NSGo Game rhythm beat map (YAML) with beat 0 on the first downbeat, a tempo per segment and the meter, or with -format osu the \[TimingPoints\] section of an osu! beatmap |
| `-beats-out file` |  | write the onsets as JSON to file: {bpm, beats: \[{time, frame, strength}\]}; with no input model, only analyse |
| `-click file` |  | write the track at half level with a metronome click on every beat, higher on downbeats, to file (.wav), to check the grid by ear |
| `-clip clip` | `audio` | animation clip to key, rewritten in place when the model has it (keeping its other node channels), else appended |
| `-format format` | `beatmap` | format of -beatmap: beatmap (NSGo Game pkg/rhythm) or osu |
| `-fps rate` | `30` | key rate per second (1-240), also the frame numbers in -beats-out |
| `-gain factor` | `1` | factor on the signal before it is clamped to 0..1 and mapped onto -min..-max |
| `-high-hz Hz` | `4000` | Hz where the mid band ends and the high band starts |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-low-hz Hz` | `250` | Hz where the low band ends and the mid band starts |
| `-max value` | `1` | value written where the signal times -gain reaches 1 |
| `-max-bpm bpm` | `200` | fastest tempo in bpm the beat grid searches for; narrow the range when a track reads at double or half its tempo |
| `-min value` |  | value written for silence |
| `-min-bpm bpm` | `60` | slowest tempo in bpm the beat grid searches for |
| `-min-gap seconds` | `0.08` | shortest time in seconds between two onsets |
| `-note-strength fraction` | `0.3` | weakest onset, as a fraction of the strongest, that gets a note |
| `-notes file` |  | write a note marker on every onset at least -note-strength strong to file as JSON: {offsetMs, quantize, notes: \[{time, beat, bar, inBar, strength}\]} |
| `-o file` |  | output file (.glb), required with an input model |
| `-onset-threshold fraction` | `0.1` | how far the spectral flux must rise above its local mean to count as an onset, as a fraction of its peak; raise it to keep only strong beats |
| `-quantize grid` |  | snap -notes to a grid of 1/4, 1/8 or 1/16 notes, a beat being a quarter note |
| `-release seconds` | `0.15` | envelope and band fall time, and onset pulse length, in seconds to 10% |
| `-signal signal` | `envelope` | signal to key: envelope (RMS loudness), onset (a pulse on each beat onset, falling over -release), low, mid or high (band amplitude); each is 1 at its loudest |
| `-sound file` |  | 16-bit PCM file (.wav), required; stereo is mixed to mono |
| `-target target` |  | target keyed from -min to -max (repeatable): \<node>/translation.x\|y\|z, \<node>/rotation.x\|y\|z (degrees composed onto the rotation), \<node>/scale.x\|y\|z, \<node>/morph:\<name>, a node glob such as 'Bar\*' driving every match, or a single-value pointer such as material:\<name>.emissiveStrength or light:\<node>.intensity |
| `-tempo-changes` |  | measure the tempo in 6 s windows and start a new tempo segment where it changes and holds for two windows; by default the track has one tempo |

## kiln audiopack

Prepare game audio as Wwise and FMOD do on import: normalize to a BS.1770 loudness under a true-peak ceiling, trim silence at zero crossings, crossfade loops written as smpl loop points, downmix, resample and dither to 16 bits, and pack clips into a WAV audio sprite with Howler.js, Phaser and Kiln JSON.

```sh
kiln audiopack [flags] <file.wav|dir>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-acoustics report` |  | with -buses, add the auxiliary reverb buses the sound zones of kiln acoustics -engine nsgo send to, from this kiln acoustics report (\<level>.acoustics.json): one fully wet reverb bus, reverb, when the rooms share a room class, else reverb\_small, reverb\_medium and reverb\_large, each fitted to its largest room's RT60 |
| `-acoustics-room room` |  | instead of a bus per room class, add one reverb bus, reverb, fitted to this room of -acoustics |
| `-buses file` |  | also write the audio section of an NSGo Game game.yaml to this file (.yaml): a bus per group of clips (music, effects, voice, ambience, ui, from their folder or file name prefix) with a volume that sets the groups at fixed levels from their measured loudness, music and ambience ducked under voice, and the bus of each clip's .sound.yaml in -o |
| `-captions` |  | write an NSGo Game \<name>.sound.yaml with an accessibility caption beside each clip in -o, updating only the caption of one already there, and the caption text as the string table captions.en.yaml |
| `-captions-derive` | `true` | derive a caption from the file name for a clip the table and its .sound.yaml do not caption; false leaves it uncaptioned and reported |
| `-captions-merge file` |  | also add the caption text to this kiln localize string table file (.csv) under the en column, creating it if needed; table captions replace a string, derived ones only fill a missing one |
| `-captions-root dir` | `.` | project root dir the .sound.yaml variant paths are relative to |
| `-captions-table file` |  | caption text, kind, minInterval and key by clip name or glob, from this file (.csv, .yaml or .json; kiln spec captions); other clips get captions derived from their names |
| `-captions-wpm words` | `160` | reading rate in words per minute for the caption-too-long check (BBC Subtitle Guidelines: 160 to 180) |
| `-gap duration` | `250ms` | duration of silence between clips in -sprite |
| `-import-sidecar engines` |  | comma-separated engines to write import settings for beside each WAV written: nsgo (\<file>.wav.import.yaml, NSGo Game's audio section with the file's rate, channels and smpl loop, wav as the format of a looping file so its target keeps the loop, and the measured sample peak as peakDB when the command set the level) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop spec` |  | make each clip loop by spec: crossfade:\<duration> folds that much of the tail into the head with an equal-power crossfade, auto picks the length; the loop end is a zero crossing with the head's slope |
| `-lufs loudness` |  | normalize to this integrated loudness in LUFS (ITU-R BS.1770-4, EBU R128), such as -16 for mobile or -23 for broadcast |
| `-mono` |  | mix stereo clips down to mono |
| `-o dir` |  | output dir for the processed clips, one \<name>.wav each; -o or -sprite is required |
| `-preroll duration` | `10ms` | duration kept before the first frame above -trim |
| `-rate rate` |  | resample to this sample rate in Hz with a band-limited windowed-sinc filter (0 keeps each clip's) |
| `-sprite file` |  | also concatenate the processed clips into this audio sprite file (.wav), with \<name>.json, \<name>.howler.json and \<name>.phaser.json beside it |
| `-trim level` |  | trim leading and trailing silence below this level, such as -60dB, cutting at zero crossings |
| `-true-peak dBTP` |  | true-peak ceiling in dBTP (4x oversampled); a limiter acts only where the gain alone would pass it (default -1 with -lufs, none without) |

## kiln sfx

Synthesize retro game sound effects as sfxr does (pickup, laser, explosion, powerup, hit, jump, blip, random), with seeded variants and their NSGo Game sound cue, an optional audio sprite and loudness normalization, writing each WAV with a params file that renders it again byte for byte.

```sh
kiln sfx [flags] <preset|params.json> | mutate <params.json>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bits bits` | `16` | bits per sample, 8 or 16, both dithered with TPDF dither (default the params file's, else 16) |
| `-cue` | `true` | with -variants above 1, also write \<name>.sound.yaml, an NSGo Game sound cue playing the variants at random without repeats, with the preset's pitch and volume jitter and voice limit, naming them from the project root, the nearest directory at or above -o holding game.yaml |
| `-gap duration` | `250ms` | duration of silence between sounds in -sprite |
| `-import-sidecar engines` |  | comma-separated engines to write import settings for beside each WAV written: nsgo (\<file>.wav.import.yaml, NSGo Game's audio section with the file's rate, channels and smpl loop, wav as the format of a looping file so its target keeps the loop, and the measured sample peak as peakDB when the command set the level); the level is set with -lufs or a params file's lufs |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lufs loudness` |  | normalize each sound to this integrated loudness in LUFS under a -1 dBTP true-peak ceiling, as kiln audiopack does (default the params file's, else none) |
| `-mutate amount` | `0.05` | how far a mutation moves each parameter it changes, up to this amount either way (sfxr's 0.05), for mutate and -variants |
| `-name name` |  | base name of the files (default the preset as typed, the params file's name, or \<params>-mutant for mutate) |
| `-o dir` | `.` | output dir for \<name>.wav and its \<name>.json params file |
| `-rate rate` | `44100` | sample rate in Hz; sfxr synthesizes at 44100 and other rates are resampled with a band-limited filter (default the params file's, else 44100) |
| `-seed seed` | `1` | seed of the preset, random and mutate draws and of the variants; the same seed writes the same bytes |
| `-spatial near,far` |  | give the -cue a 3D falloff: full volume within the first of these near,far distances, falling inversely to silence at the second |
| `-sprite file` |  | also pack the sounds into this audio sprite file (.wav), with \<name>.json, \<name>.howler.json and \<name>.phaser.json beside it, as kiln audiopack -sprite does |
| `-variants N` | `1` | write N sounds, \<name>-1 to \<name>-N with the numbers zero-padded to one width: the first is the sound itself and the rest are seeded mutations of it |

## kiln enginesound

Synthesize a set of seamless vehicle engine loops at RPM steps for runtime crossfading, as FMOD and Wwise engine designers and REV-style loop sets do: firing pulses with per-cylinder jitter through exhaust resonances, with intake and mechanical noise, each loop a whole number of engine cycles, written as 16-bit WAVs with loop points and a YAML manifest of each loop's RPM and the crossfade ranges between neighbours.

```sh
kiln enginesound [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crossfade share` | `0.5` | share of each pitch interval between neighbouring steps that they crossfade over (0..1) |
| `-cylinders count` |  | cylinder count (pole pairs for electric); 0 keeps the preset's, another count fires evenly |
| `-idle-rpm rpm` |  | lowest step's rpm; 0 keeps the preset's |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-load load` | `on` | load of the loops: on (throttle open), off (coasting, with afterfire pops) or both |
| `-loop-ms ms` | `2000` | length each loop aims at in ms, rounded to whole engine cycles |
| `-max-rpm rpm` |  | highest step's rpm; 0 keeps the preset's |
| `-name prefix` |  | file name prefix of the loops and manifest; empty uses the preset's name |
| `-out dir` | `.` | output dir for the loops and \<name>.engine.yaml |
| `-preset name` | `inline4` | engine name: inline4, v8, motorbike, electric, prop-plane |
| `-rate Hz` | `44100` | sample rate in Hz |
| `-seed seed` | `1` | random seed; the same flags and seed write the same bytes |
| `-steps number` | `8` | number of RPM steps from idle to max, spaced by equal pitch ratios |

## kiln babble

Synthesize non-verbal character voices for dialogue text, as the voice blips and syllable babble of indie and retro dialogue boxes do: a short blip per revealed character or a vowel-formant syllable per vowel group with consonant bursts, the same word always sounding the same, with punctuation pauses and a question's rising end, timed to NSGo Game's typewriter; writes a 16-bit WAV per line or one audio sprite, and a cue JSON per line of each glyph's reveal time and each sound's start and end.

```sh
kiln babble [flags] [lines.txt | subtitles.srt | subtitles.vtt]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cast file` |  | cast file (YAML) mapping speaker names, given as "Name: text" line prefixes, to voices |
| `-every n` | `1` | in blip mode, blip on every nth voiced character |
| `-formant scale` |  | vowel formant scale: above 1 a smaller, brighter head, below 1 a larger, darker one; 0 keeps the voice's |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lufs LUFS` | `-18` | integrated loudness each line is normalized to, in LUFS, under a -1 dBTP ceiling; 0 keeps the synthesized level |
| `-mode mode` |  | speech mode: blip (a blip per character) or syllable (a vowel-formant syllable per vowel group); empty uses the voice's |
| `-name prefix` |  | file name prefix; empty uses the input file's name, or babble for -text |
| `-o dir` | `.` | output dir |
| `-pauses pauses` | `default` | punctuation pauses: default (NSGo Game's text.DefaultPunctuationPause) or none |
| `-pitch Hz` |  | fundamental Hz letters vary around; 0 keeps the voice's |
| `-pitch-var semitones` | `-1` | semitones up or down a letter or syllable moves the pitch; -1 keeps the voice's |
| `-rate Hz` | `44100` | sample rate in Hz |
| `-seed seed` | `1` | random seed of the letters' pitches and the noise; the same input, flags and seed write the same bytes |
| `-speed characters` | `30` | typewriter reveal rate in characters per second |
| `-sprite` |  | write one audio sprite \<name>.wav with its offsets in \<name>.json, .howler.json and .phaser.json instead of a WAV per line |
| `-text line` |  | a dialogue line to voice, instead of a file |
| `-voice preset` | `squeak` | voice preset: squeak, chirp, mumble, robot, deep, whisper |
| `-wave wave` |  | oscillator wave: sine, square, triangle, saw, noise; empty keeps the voice's |

## kiln music

Compose and render original, seeded, loopable game music in a retro chip style for jams, prototypes and placeholder tracks, as BeepBox and FamiTracker channel music does: a chord progression from a functional grammar per mood, a bass line on the roots, a lead melody of chord and passing tones in an A A' B A form, an arpeggio and drums, on two pulse channels, a triangle, a noise channel and an optional wave channel; writes a 16-bit WAV whose smpl loop starts after an optional intro with release tails wrapped into the loop's start, or split intro and loop files, per-channel stems, an NSGo Game beat map of the grid and a MIDI file; -adaptive writes intensity levels of one piece as layered looping stems, victory, danger and discovery stingers in its key and an NSGo Game music resource switching between them on the bar or beat, as FMOD and Wwise interactive music does.

```sh
kiln music [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-adaptive` |  | write intensity levels of one piece sharing its key, tempo, chords and bar grid, each a looping clip of layered stems, the victory, danger and discovery stingers in its key, and \<name>.music.yaml, an NSGo Game music resource switching between them on the grid; no intro |
| `-asset-dir path` |  | -adaptive: the slash-separated path of -o under the game's project root, which the music resource's clip paths start with; empty when -o is the root |
| `-bars bars` | `16` | bars of 4/4 in the loop, a multiple of 4 for its A A' B A sections |
| `-bpm bpm` |  | tempo in bpm, 40..300; 0 uses the mood's |
| `-import-sidecar engines` |  | comma-separated engines to write import settings for beside each WAV written: nsgo (\<file>.wav.import.yaml, NSGo Game's audio section with the file's rate, channels and smpl loop, wav as the format of a looping file so its target keeps the loop, and the measured sample peak as peakDB when the command set the level); the level is set unless -lufs is 0 |
| `-intro-bars bars` |  | bars of intro played once before the loop; its last bar leads into the loop as the loop's last bar does |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key note` |  | tonic note, such as C, F# or Bb; empty uses the mood's |
| `-levels names` | `calm,tense,combat` | -adaptive: comma-separated level names, 2 to 6, lowest intensity first; the last plays the full arrangement |
| `-lufs LUFS` | `-16` | integrated loudness of the mix in LUFS, -60..-5, under a -1 dBTP ceiling; 0 keeps the synthesized level |
| `-midi` |  | also write the notes as a type 1 MIDI file \<name>.mid, or with -adaptive one per level, \<name>-\<level>.mid |
| `-mood mood` | `heroic` | mood preset picking the tempo, key, scale, progression style and instrumentation: heroic, calm, tense, dungeon, boss, title |
| `-name prefix` |  | file name prefix; empty uses the mood's name |
| `-o dir` | `.` | output dir |
| `-rate Hz` | `44100` | sample rate in Hz |
| `-scale scale` |  | scale: major, minor, dorian, phrygian, lydian, mixolydian, harmonic-minor; empty uses the mood's |
| `-seed seed` | `1` | random seed of the progression, melody and variations; the same flags and seed write the same bytes |
| `-split` |  | write the intro and the loop as \<name>-intro.wav and \<name>-loop.wav instead of one WAV looping after the intro |
| `-stems dir` |  | also write each channel's stem to dir as \<name>-\<channel>.wav, sample-aligned with the mix and at its gain |
| `-sync point` | `bar` | -adaptive: the point a level transition waits for, bar or beat |
| `-wave` |  | add a wave channel playing the chords' thirds and fifths |

## kiln bullets

Author, preview and check bullet-hell patterns for shoot 'em ups and survivor-likes, as BulletML, the Danmakufu previewer and the BulletPro editor do: write ring, spiral, aimed, flower, wave and spray presets as NSGo Game pattern YAML, step them with NSGo Game's own bullet runtime, draw a time-lapse GIF with trails, a strip of fixed times, a clearance heatmap and glowing orb, needle and star bullet sprites, and report the bullets on screen against a budget, the largest gap the player's hitbox fits in and undodgeable windows, with JUnit or SARIF reports for CI.

```sh
kiln bullets [flags] [patterns.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | first bullet's direction in degrees clockwise from +X, 90 down the screen; aimed and spray turn away from the player by it (default the preset's) |
| `-area WxH` | `384x448` | play area WxH in points, y down |
| `-arms int` |  | a spiral's arms, a flower's petals or a wave's streams (default the preset's) |
| `-budget bullets` |  | most bullets that may be on screen at once; 0 checks none |
| `-burst shots` |  | an aimed volley's shots, 80ms apart (default 3) |
| `-cell size` | `2` | clearance grid cell size in points |
| `-count int` |  | bullets a shot: a ring's, an aimed fan's or a spray's, or a flower's bullets a bloom (default the preset's) |
| `-duration duration` | `4s` | how long the preset fires and the check runs |
| `-emitter X,Y` |  | emitter position X,Y (default the top quarter's centre) |
| `-fps second` | `60` | simulation steps a second |
| `-frame frame` |  | atlas frame the bullets draw with: orb, needle, star, or a name of the game's atlas (default the preset's) |
| `-heatmap PNG` |  | write a PNG of the clearance at the tightest moment of the first undodgeable window, or of the whole run |
| `-hitbox points` | `3` | player hit radius in points |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | with -preset, the pattern's name, or the stem of its numbered patterns (default the preset) |
| `-near radius` |  | check only the disc of this radius in points around -player; 0 checks the whole area |
| `-o file` |  | with -preset, the pattern file to write (default \<name>.bullets.yaml) |
| `-pattern name` |  | with a pattern file, check only the pattern of this name |
| `-period time` |  | the time a wave takes to sweep there and back (default 1.2s) |
| `-player X,Y` |  | player position X,Y, which aimed patterns aim at and -near is around (default centred, 85% down) |
| `-player-speed points` | `150` | player speed in points a second that dodging may need; 0 checks only that a safe spot exists |
| `-preset preset` |  | write a pattern from a preset: ring, spiral, aimed, flower, wave, spray |
| `-preview GIF` |  | write a time-lapse GIF with trails |
| `-radius points` |  | bullet hit radius in points (default the preset's) |
| `-rate shots` |  | shots (aimed: volleys) a second (default the preset's) |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-scale float` | `1` | pixels a point of -preview, -strip and -heatmap |
| `-seed seed` | `1` | random seed of the first pattern's emitter, the i-th pattern's being seed+i; the same input, flags and seed write the same bytes |
| `-speed speed` |  | bullet speed in points a second (default the preset's) |
| `-spin degrees` |  | degrees each shot turns more than the one before (default the preset's) |
| `-spread degrees` |  | an aimed fan's or a spray's arc, or a wave's sweep, in degrees (default the preset's) |
| `-sprites dir` |  | write the bullet sprites the patterns' frames use, at the sizes their radii need, and a TexturePacker atlas bullets.png and bullets.json, to dir |
| `-strip PNG` |  | write a PNG strip of frames at -strip-times |
| `-strip-times seconds` |  | comma-separated seconds of the strip's frames (default four evenly spaced) |

## kiln matchset

Draw the tile art of a match-3 game in NSGo Game's match3 terms, as Candy Crush-style art packs and Match-3 Kit generators do: a piece per colour with its own silhouette, line, area and colour-bomb specials, bring-down items, jelly, ice, chain and crate blockers at each hit-point stage, pop and hint animations, in flat or pixel style, packed into a TexturePacker atlas sprite.LoadAtlas reads with frames named as level layouts name the pieces; check the colours stay apart under protanopia, deuteranopia and tritanopia with NSGo Game's a11y simulation; play-test a level with match3.Simulate for its win rate and moves left against difficulty bounds; and draw a sample board, with JUnit or SARIF reports for CI.

```sh
kiln matchset [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-colors int` | `6` | piece colours, 3 to 8, taken in order from red, orange, yellow, green, blue, purple, pink, white, each with its own silhouette (default the level's) |
| `-columns row` |  | frames a row of the sheet (default a square grid) |
| `-hint-frames frames` | `8` | frames of each piece's hint (selected) pulse, which loops; 0 draws none |
| `-hint-ms milliseconds` | `70` | milliseconds each hint frame shows |
| `-hp stages` | `3` | hit-point stages drawn of each blocker kind, 1 to 9, more where the level's blockers start higher |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level file` |  | match3 level YAML file to draw the colours of, play-test and preview |
| `-max-win rate` | `0.95` | with -level, the highest win rate (0 to 1) before matchset-level-too-easy |
| `-min-win rate` | `0.2` | with -level, the lowest win rate (0 to 1) before matchset-level-too-hard |
| `-o dir` | `matchset` | dir to write the sheet matchset.png and its TexturePacker atlas matchset.json to |
| `-palette colours` |  | comma-separated colours #rrggbb or name=#rrggbb in place of the built-in ones, one per colour, each keeping its colour's silhouette |
| `-policy string` | `goal` | with -level, how the simulated player picks a swap: best, goal, random (match3's PolicyGoalFirst, PolicyBestScore and PolicyRandom) |
| `-pop-frames frames` | `6` | frames of each piece's pop (clear) animation, which plays once; 0 draws none |
| `-pop-ms milliseconds` | `40` | milliseconds each pop frame shows |
| `-preview PNG` |  | write a PNG of a board drawn with the set, the level's or a sample 8x8 one, with the hint's two pieces mid-pulse |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-seed seed` | `1` | random seed of the play-test and the preview board's fill; the same flags and seed write the same bytes |
| `-size pixels` | `64` | frame width and height in pixels, 16 to 256 |
| `-style style` | `flat` | drawing style: flat (antialiased, shaded, glossy) or pixel (hard-edged pixel art on a grid a quarter of -size) |
| `-threshold float` | `40` | smallest a11y.ColorDistance (sRGB, 0 to 441) two colours may have after a11y.Simulate under normal vision, protanopia, deuteranopia or tritanopia; closer pairs are matchset-colors-confusable |
| `-trials int` | `100` | with -level, playthroughs to simulate |

## kiln palettecheck

Check a game's gameplay colour sets for colour-blind players, as Xbox Accessibility Guidelines 102 and 103, Color Oracle and Coblis do: every pair of a distinct set (team colours, rarity tiers, gem colours, a map legend) stays a CIEDE2000 difference apart, and every foreground of a contrast set keeps its WCAG ratio on its background, under normal vision and NSGo Game's simulated protanopia, deuteranopia and tritanopia (and achromatopsia), suggesting the nearest colours that pass, with a swatch sheet, a fixed palette file and JUnit or SARIF reports for CI.

```sh
kiln palettecheck [flags] [file.palette.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-colors colours` |  | check one distinct set of comma-separated colours, #rrggbb or name=#rrggbb, in place of a file |
| `-fix file` |  | write the palette with every suggested colour in place to this .palette.yaml file |
| `-image file` |  | check the most frequent colours of a PNG or JPEG file as one distinct set, in place of a file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-k colours` | `8` | with -image, how many colours to take, 2 to 32: pixels at least half opaque grouped by the top 5 bits of each channel |
| `-min-delta-e difference` | `10` | smallest CIEDE2000 difference two colours of a distinct set may have under any vision, for sets that set no minDeltaE; about 1 is the smallest difference noticed side by side |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-severity strength` | `1` | strength of each simulated deficiency, in (0, 1\]: 1 is dichromacy, less an anomalous trichromacy |
| `-swatch file` |  | write a PNG file of each set's swatches under each vision, failing ones outlined in red, the suggested fixes beside them |
| `-visions visions` |  | comma-separated visions to check: normal, protanopia, deuteranopia, tritanopia, achromatopsia, or all (default all but achromatopsia) |

## kiln rumble

Derive controller rumble and haptic patterns from sound effects, as Core Haptics export tools, Nice Vibrations and Wwise motion do: the heavy and light motors follow the sound's low and high band envelopes with pulses at its transients, written as NSGo Game rumble steps (JSON and Go), Apple AHAP or Nice Vibrations .haptic, with a preview plot.

```sh
kiln rumble [flags] <file.wav|dir|sfx.json|sprite.json>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crossover Hz` | `150` | Hz splitting the low band, which drives the heavy motor, from the high band, which drives the light motor |
| `-format format` | `nsgo` | pattern format: nsgo (NSGo Game rumble steps, {version: 1, steps: \[{low, high, ms}\]}, as proposed in nsgo-dev/nsgo-game#4139), ahap (Apple Core Haptics) or unity (Nice Vibrations .haptic) |
| `-gain factor` | `1` | factor on every strength after the envelope is normalized to the clip's peak; strengths stay within 0..1 |
| `-gamma exponent` | `1` | exponent on the normalized envelope; below 1 lifts quiet tails, above 1 keeps only the loud part |
| `-go file` |  | also write every clip's steps as \[\]input.RumbleStep variables for Haptics.PlayPattern to this Go file |
| `-go-package name` | `rumble` | package name of the -go file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-ms ms` | `10000` | longest pattern in ms; the rest of a longer sound is left out (0 for no limit) |
| `-o dir` | `.` | output dir for each clip's pattern, \<name>.rumble.json, \<name>.ahap or \<name>.haptic by -format |
| `-preview file` |  | plot the waveform, both motors and the transients to this file (.png); with several clips, \<file>-\<name>.png each |
| `-step-ms ms` | `50` | step length in ms; the motors change at most once a step (NSGo Game's 50 ms mobile pulse interval) |
| `-threshold strength` | `0.05` | turn a motor off below this strength (0..1) |

## kiln buildmod

Apply a Blender-style Build modifier: faces or islands appear (or disappear) one by one, as a per-face build-time attribute for dissolve shaders and/or a baked morph-target clip.

```sh
kiln buildmod [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim` |  | bake the build into morph targets and a weights clip that plays without custom shaders |
| `-attr channel` |  | write each face's 0..1 build time to channel uv1 (TEXCOORD\_1.x) or alpha (COLOR\_0 alpha) for a dissolve shader |
| `-axis axis` | `y` | axis order sweep axis: x, y or z, signed (-y sweeps top to bottom) |
| `-clip name` | `build` | baked animation name |
| `-drop-height metres` | `1` | height in metres -grow drop slides pieces in from |
| `-fps fps` | `24` | clip fps that converts frames to seconds |
| `-from x,y,z` |  | distance order origin x,y,z in world space (default the model's bounds centre) |
| `-grow mode` | `collapse` | how -anim hides an unbuilt piece: mode collapse (faces to their centroids), scale (pieces from zero) or drop (pieces raised by -drop-height) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length frames` | `100` | build span in frames |
| `-max-targets targets` | `32` | most morph targets -anim writes, each a slice of the build order (1-256) |
| `-o .glb` |  | output .glb file (default out/\<name>-build.glb) |
| `-order order` | `index` | build order: index, random, distance (from -from) or axis (along -axis) |
| `-per unit` | `face` | build unit: face, or island to build each connected piece at once |
| `-randomize` |  | shuffle the order with -seed, as -order random |
| `-reverse` |  | remove the pieces over the span instead, last built first |
| `-seed seed` |  | random order seed |
| `-start frame` |  | first frame of the build |

## kiln laplacian

Blender-style Laplacian Deform: pin anchor regions, move handle regions, and let the rest follow while keeping its surface detail (cotangent Laplacian with as-rigid-as-possible rotation iterations).

```sh
kiln laplacian [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchor region` |  | pinned region: a -groups vertex group name, box:minx,miny,minz..maxx,maxy,maxz or sphere:x,y,z,r (repeatable; required) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-groups file` |  | YAML file whose vertexGroups (the \*.modifiers.yaml format of kiln stack) name regions for -anchor and -handle |
| `-handle region` |  | moved region, in the same forms as -anchor (repeatable; required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-laplacian.glb) |
| `-repeat iterations` | `1` | rotation-estimation iterations after the first solve (0-50); more keeps detail better under rotation |
| `-rotate axis,deg` |  | rotate the handle about its centroid by axis,deg: x, y or z, or ax,ay,az, then degrees |
| `-scale s` |  | scale the handle about its centroid by s or sx,sy,sz |
| `-translate x,y,z` |  | move the handle by x,y,z world units |

## kiln bvh

Export a skinned model's clip as Blender-style BVH motion capture for mocap and retargeting tools.

```sh
kiln bvh [flags] <model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae|.vox|.ply|.map>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | animation clip name or index to write (default the model's only clip) |
| `-end seconds` |  | last frame's time in seconds (default the clip's end) |
| `-fps rate` | `30` | sampling rate in frames per second (1-240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.bvh, default out/\<name>-\<clip>.bvh) |
| `-root name` |  | skin joint name the hierarchy starts at (default the skin's skeleton root) |
| `-root-transform-only` |  | give position channels to the root only, so the other joints keep their rest offsets |
| `-rotate-mode order` | `ZXY` | rotation channel order as the CHANNELS lines list it: native (Blender's ZYX for quaternion bones), XYZ, XZY, YXZ, YZX, ZXY or ZYX |
| `-scale factor` | `1` | global factor on every length, on top of -unit |
| `-start seconds` |  | first frame's time in seconds |
| `-unit unit` | `m` | length unit of offsets and positions: m, cm, mm or in |

## kiln corrective

Run Blender's Corrective Smooth (delta mush) on a skinned model to undo candy-wrapper and elbow collapse: freeze one pose into a static mesh, or bake a whole clip into per-frame morph targets that keep the skin.

```sh
kiln corrective [flags] <rig.glb|.gltf|.usda|.usdz|.dae>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | bake every frame of -clip into morph targets driven by a weights channel, keeping the skin, instead of freezing one pose |
| `-clip name` |  | embedded glTF clip name to pose from or, with -all, to bake (default the first clip, or the rest pose when there is none) |
| `-factor factor` | `0.5` | smoothing factor in \[0, 1\] |
| `-fps rate` | `12` | frame rate (1-240) for -frame and for the frames -all samples |
| `-frame frame` |  | 0-based pose frame at frame/fps within -clip; excludes -time |
| `-invert-vgroup` |  | invert the -vgroup weights |
| `-iterations iterations` | `5` | smoothing iterations (0-200), Blender's Repeat |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name prefix` | `corrective` | -all: morph target name prefix; targets are \<prefix>.\<clip>.\<frame> |
| `-o .glb` |  | output .glb (default out/\<name>-corrective.glb) |
| `-only-smooth` |  | output the smoothed deformation without restoring rest detail |
| `-pin-boundary` |  | keep open boundary vertices from smoothing |
| `-pose file` |  | \*.pose.yaml file (from kiln pose save) to pose the rig with instead of -clip |
| `-rest source` | `original` | rest source the detail is measured on: original (mesh positions) or bind (skinned at the rig's rest pose) |
| `-scale multiplier` | `1` | multiplier of the restored rest detail, compensating for scale |
| `-smooth type` | `simple` | smooth type: simple or length-weight |
| `-time seconds` |  | pose time in seconds within -clip; excludes -frame |
| `-vgroup channel` |  | limit the effect per vertex by a channel: joint:\<name> (its skin weight) or color:r\|g\|b\|a |

## kiln splineik

Bake a Blender-style Spline IK constraint, a bone chain (tail, tentacle, rope, snake, cable) following a curve, into a .glb clip.

```sh
kiln splineik [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain joint` |  | tip joint of the chain, Blender's owner bone; its tail ends the chain |
| `-clip clip` |  | animation clip to sample and write (defaults to the first) |
| `-count N` |  | bones in the chain from the tip towards the root, Blender's chain count (N, 0 = to the root joint) |
| `-curve file` |  | world-space curve file in kiln curve's YAML (points with pos, tilt, radius and handles, spline, closed, sag, twist) |
| `-even` |  | space the joints evenly instead of by bone length |
| `-fit mode` | `curve` | mode: curve scales the chain to span the whole curve, chain keeps its length |
| `-fps second` | `30` | samples per second added to the clip's key times (0 to 240; 0 samples at key times only), also the rate of -new-clip |
| `-frames count` |  | sample count of a -new-clip clip |
| `-hooks nodes` |  | comma-separated nodes, one per curve point, whose positions in the clip move the points as Blender's hooks do; alone they make the points |
| `-influence number` | `1` | blend over the clip's pose, a number in \[0, 1\] or t:v,t:v keys |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-new-clip name` |  | create a clip of this name from the rest pose instead, with -frames samples at -fps |
| `-o file` |  | output file (.glb), required |
| `-points points` |  | world-space curve control points as x,y,z;x,y,z;..., instead of -curve |
| `-radius factors` |  | per-point radius factors, comma-separated, for -use-curve-radius |
| `-spline type` |  | curve interpolation type: catmull-rom (default), bezier or polyline |
| `-twist degrees` |  | per-point tilt in degrees, comma-separated, rolling the bones about the curve |
| `-use-curve-radius` |  | scale the bones' X and Z by the curve's point radius |
| `-xz-scale mode` | `none` | bone X and Z scale mode: none (rest), bone-original (the clip's), inverse or volume-preserve of the Y stretch |
| `-y-scale mode` | `fit` | bone Y scale mode: fit stretches each bone to its joints, none keeps the rest scale, bone-original the clip's |

## kiln normaledit

Run Blender's Normal Edit modifier: radial (ellipsoid around a center) or directional (toward a target) custom normals, mixed with the existing ones by factor, angle limit and vertex group.

```sh
kiln normaledit [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center x,y,z` |  | world-space x,y,z point used as -target's origin would be |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-invert-vgroup` |  | use 1 - the -vgroup weight |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix mode` | `copy` | how new normals combine with the existing ones: mode copy, add, subtract or multiply |
| `-mix-factor factor` | `1` | blend factor in \[0, 1\] from the existing normals (0) to the mixed ones (1) |
| `-mix-limit degrees` | `180` | largest angle in degrees (0-180) a normal may turn; 180 does not limit |
| `-mode mode` | `radial` | mode: radial (away from a center) or directional (toward -target or -center) |
| `-no-polynors` |  | lock polygon normals: keep the triangles' winding and flip normals that face away from their faces, instead of flipping triangles |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-normaledit.glb) |
| `-offset x,y,z` |  | x,y,z in each object's space: radial center without -target or -center, and the start of -parallel directions (default 0,0,0) |
| `-parallel` |  | directional: make every normal the direction from -offset to the target |
| `-size x,y,z` |  | radial ellipsoid half extents x,y,z in object space (default half the object's bounding box) |
| `-target node` |  | node whose origin is the radial center or directional target; its own meshes are left alone |
| `-vgroup channel` |  | channel scaling -mix-factor per vertex: joint:\<name> (skin weight) or color:r\|g\|b\|a (COLOR\_0 channel) |

## kiln hook

Blender-style Hook modifier: vertices of a group, or within a radius, follow a controller node or joint from its rest transform with falloff, as a deformed mesh or per-frame morph targets for a clip.

```sh
kiln hook [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center x,y,z` |  | falloff center x,y,z in world metres (default the controller's rest origin) |
| `-clip clip` |  | embedded glTF clip moving the controllers: bake one morph target per frame into it |
| `-falloff shape` | `none` | falloff shape from the center to -radius: none, linear, smooth, sphere, root, inverse-square, sharp or constant |
| `-fps rate` | `30` | -clip sampling rate in frames per second, added to the clip's key times |
| `-groups file` |  | modifier stack file (\*.modifiers.yaml) whose vertexGroups group:\<name> reads |
| `-hook node[:group]` |  | hook node\[:group\] (repeatable): a controller node or joint, and the vertex group it moves, joint:\<name>, color:r\|g\|b\|a or group:\<name> (default every vertex) |
| `-hooks file` |  | YAML or JSON file listing hooks, applied before -hook: \[{node, group, falloff, radius, strength, center, uniform, move, rotate, scale}\]; unset keys take the flags |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-move x,y,z` |  | without -clip: move the controller by x,y,z world metres from its rest |
| `-o .glb` |  | output .glb file (default out/\<name>-hook.glb) |
| `-object node` |  | deform only the meshes under this node |
| `-radius distance` |  | falloff distance beyond which vertices stay put, in the mesh's own units (world metres with -uniform) |
| `-rotate x,y,z` |  | without -clip: turn the controller by x,y,z XYZ Euler degrees about its origin |
| `-scale x,y,z` |  | without -clip: scale the controller by x,y,z about its origin |
| `-strength factor` | `1` | hook factor in \[0, 1\] |
| `-uniform` |  | measure falloff in world space, unaffected by the mesh's own scale |

## kiln ragdoll

Simulate a rigged character as a ragdoll of per-bone rigid bodies and joint limits and bake its fall into a skeletal clip.

```sh
kiln ragdoll [flags] <rigged.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-in seconds` |  | crossfade from -from-clip, which keeps playing, into the simulation over this many seconds |
| `-clip-name name` | `ragdoll` | name of the baked clip |
| `-colliders file` |  | scene or model file whose geometry the ragdoll collides with, held still |
| `-duration seconds` | `3` | seconds to simulate |
| `-fps rate` | `30` | key rate of the baked clip, per second |
| `-from-clip name` |  | start from the pose and velocities of the clip name at -from-time (a death fall from a run) instead of standing still in the rest pose |
| `-from-time seconds` |  | time in seconds into -from-clip to start from |
| `-ground y` |  | add a static floor whose top is at this height y in metres |
| `-impulse bone:x,y,z` |  | hit bone:x,y,z: an impulse in N\*s at the centre of the bone's body at the first frame (repeatable) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-motor strength` |  | powered ragdoll strength in \[0, 1\]: each joint pulls toward the -from-clip pose (the rest pose without one); 0 is limp |
| `-o file` |  | output file (.glb): the input with the baked clip added (default out/\<name>-ragdoll.glb) |
| `-rig file` |  | ragdoll file (\*.ragdoll.yaml) from kiln collision -ragdoll; without it one is fitted to the model's skin for a 70 kg character |
| `-seed seed` |  | nonzero seed of a small random spin on every body, so a balanced pose topples |
| `-substeps N` | `10` | simulation substeps N per key |

## kiln liquidsim

Simulate a Blender-style Mantaflow liquid domain with FLIP and bake its surface into a flipbook GLB.

```sh
kiln liquidsim [flags] <scene.yaml|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-domain glob` | `domain*` | glob naming the one node whose bounds are the closed simulation box (Blender's Domain) |
| `-fps rate` | `24` | frame rate of the simulation and clip (1-240) |
| `-frames N` | `48` | baked frames N, frame 0 the initial state (1-1000) |
| `-gravity x,y,z` | `0,-9.81,0` | gravity x,y,z in m/s^2 |
| `-inflow glob` | `inflow*` | glob naming nodes that keep emitting liquid (Blender's Inflow flow) |
| `-inflow-frames N` |  | stop the inflows after N frames (0 keeps them on) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-liquid glob` | `liquid*` | glob naming nodes whose volume is liquid at frame 0 (Blender's Geometry flow) |
| `-mesh-scale factor` | `2` | surface grid upres factor over the simulation grid (1-4) |
| `-mesh-smoothing passes` | `1` | smoothing passes over the surface field (0-8) |
| `-o file` |  | output file (.glb): one node per frame and a STEP scale clip that shows them in turn (default out/\<name>-liquid.glb) |
| `-obstacle glob` | `*` | glob naming the static collider nodes among the rest (Blender's Effector); other nodes are ignored |
| `-particle-radius cells` | `0.6` | surface radius of each particle in cells (0.25-4) |
| `-particles dir` |  | also write each frame's particles to dir as binary PLY point clouds with velocities |
| `-resolution N` | `32` | simulation cells N along the domain's longest side (8-128) |
| `-seed seed` |  | seed of the particle sampling jitter |
| `-velocity x,y,z` | `0,0,0` | initial velocity x,y,z in m/s of liquid and inflow volumes |
| `-viscosity m^2/s` |  | kinematic viscosity in m^2/s (water 1e-6, honey about 2e-3) |

## kiln matanim

Key material, light and camera properties into a .glb clip as Blender's glTF exporter does, with KHR\_animation\_pointer and KHR\_texture\_transform.

```sh
kiln matanim [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | clip name to write into, created when the file has none by that name (default the spec's clip, else matanim) |
| `-end seconds` |  | bake curves to this time in seconds, so cycles and noise run past the last key |
| `-fps rate` |  | bake rate for curves with eases or modifiers glTF cannot carry, also the frame unit of modifier parameters (0 uses the spec's, else 30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key curve` |  | keyed curve (repeatable, after the -spec curves): '\<target> = \<t>:\<value>\[@\<ease>\]; ... \[\| \<modifier>\]...', a vector's components separated by commas, e.g. 'material:Rune.emissiveStrength = 0:1; 0.5:6@sine-in-out; 1:1 \| cycles'. Targets are material:\<name>.\<property> (emissiveFactor, emissiveStrength, baseColorFactor, metallicFactor, roughnessFactor, alphaCutoff, or \<texture>.offset\|scale\|rotation of baseColorTexture, metallicRoughnessTexture, normalTexture, occlusionTexture, emissiveTexture), light:\<node>.\<property> (intensity, color, range, spot.innerConeAngle, spot.outerConeAngle) and camera:\<node>.\<property> (yfov, znear, zfar, xmag, ymag), in glTF units (radians for angles); #N names a material or node by index. Eases are linear (default), constant, bezier (Blender's auto-clamped) or an easing such as sine-in-out; modifiers are fcurve's stepped, noise, cycles and generator |
| `-o file` |  | output file (.glb), required |
| `-seed seed` |  | noise seed |
| `-spec file` |  | YAML file: {clip, fps, curves: \[{target, keys: \[{t, value, ease}\], modifiers: \[...\]}\]}, or a bare list of curves |

## kiln vbake

Blender-style bake of a scene's lights and sky (combined, diffuse, direct, indirect, AO or shadow) into vertex colors, COLOR\_0 or a named attribute, leaving materials as they are.

```sh
kiln vbake [flags] <scene.yaml|model>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-albedo` |  | diffuse, direct, indirect: multiply by the surface's diffuse albedo (Cycles' Color toggle); off bakes pure light for -mode multiply |
| `-attr name` |  | write the bake as this VEC4 vertex attribute name (COLOR\_1 and up, or a leading underscore) and keep COLOR\_0 |
| `-bounces bounces` | `2` | diffuse bounces of indirect light (0-16) |
| `-distance length` |  | ao: ray length in scene units (0 = a quarter of the scene's bounding diagonal) |
| `-exclude patterns` |  | comma-separated object id patterns (\*, ?) to leave unbaked |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `replace` | combine mode with existing COLOR\_0: replace, multiply (lightmap over painted albedo) or add |
| `-o file` |  | output GLB file (required) |
| `-objects patterns` |  | comma-separated object id patterns (\*, ?) to bake; every visible object still shadows and bounces light (default all) |
| `-samples N` | `64` | hemisphere rays per vertex N (1-4096) |
| `-seed seed` | `1` | deterministic sampling seed |
| `-subdivide-max-edge length` |  | first split baked edges longer than this length in scene units so lighting resolves (0 = off) |
| `-type type` | `combined` | bake type: combined (lit albedo plus emission), diffuse (direct plus indirect light), direct, indirect, ao or shadow |

## kiln dqs

Skin a model by dual quaternions, Blender's Armature modifier with Preserve Volume, so twisted and bent joints keep their volume: freeze one pose into a static mesh, or bake a whole clip's difference from linear blend skinning into per-frame morph targets that keep the skin.

```sh
kiln dqs [flags] <rig.glb|.gltf|.usda|.usdz|.dae>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all` |  | bake each frame of -clip's difference from linear blend skinning into morph targets driven by a weights channel, keeping the skin, instead of freezing one pose |
| `-clip name` |  | embedded glTF clip name to pose from or, with -all, to bake (default the first clip, or the rest pose when there is none) |
| `-fps rate` | `12` | frame rate (1-240) for -frame and for the frames -all samples |
| `-frame frame` |  | 0-based pose frame at frame/fps within -clip; excludes -time |
| `-invert-vgroup` |  | invert the -vgroup weights |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix amount` | `1` | amount in \[0, 1\] from linear blend (0) to dual quaternion skinning (1); Blender has no such control |
| `-name prefix` | `dqs` | -all: morph target name prefix; targets are \<prefix>.\<clip>.\<frame> |
| `-o .glb` |  | output .glb (default out/\<name>-dqs.glb) |
| `-pose file` |  | \*.pose.yaml file (from kiln pose save) to pose the rig with instead of -clip |
| `-time seconds` |  | pose time in seconds within -clip; excludes -frame |
| `-vgroup channel` |  | limit the effect per vertex by a channel: joint:\<name> (its skin weight) or color:r\|g\|b\|a |

## kiln animbreakdown

Insert a breakdown key between two poses, or push, relax, blend to neighbour or ease keys against the poses around them (Blender's pose sliding tools).

```sh
kiln animbreakdown [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels paths` | `all` | comma-separated paths to edit: translation, rotation, scale, weights, or all |
| `-clip name` |  | animation clip name to edit (required when the GLB has more than one clip) |
| `-factor value` | `0.5` | slider value: breakdown \[0,1\] from previous to next key; push \[0,1) and relax \[0,1\], where push undoes relax by the same factor; neighbor and ease \[-1,1\], negative leans left or eases out |
| `-from seconds` |  | first seconds of the key range to edit, inclusive (with -to) |
| `-joints names` |  | comma-separated node names to edit (all nodes when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `breakdown` | mode: breakdown (insert or replace the key at -time), push, relax, neighbor or ease |
| `-o file` |  | output file (.glb), required |
| `-time seconds` |  | edit the key at this time in seconds (excludes -from/-to; required by breakdown) |
| `-to seconds` |  | last seconds of the key range to edit, inclusive (with -from) |

## kiln gridfill

Fill open boundary loops with quad grids (Blender Grid Fill: span, offset).

```sh
kiln gridfill [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop index` | `-1` | fill only open boundary loop index in detection order (-1 = every loop) |
| `-o file` |  | output GLB file (required) |
| `-offset N` |  | rotate the first grid corner by N loop vertices |
| `-span N` |  | grid columns N; rows are loop vertices/2 - N (0 = fit the loop's corners) |

## kiln warp

Blender-style Warp modifier: move vertices by the transform from a from point or node to a to point or node, with rotation, scale, falloff within a radius, strength and an optional vertex group, as a deformed mesh or per-frame morph targets for a clip.

```sh
kiln warp [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip clip` |  | embedded glTF clip moving the from or to node: bake one morph target per frame into it |
| `-falloff shape` | `none` | falloff shape from the from origin to -radius: none, linear, smooth, sphere, root, inverse-square, sharp or constant |
| `-fps rate` | `30` | -clip sampling rate in frames per second, added to the clip's key times |
| `-from x,y,z` |  | from frame: a world point x,y,z or a node name whose world transform is used |
| `-group group` |  | vertex group weighting the warp: joint:\<name>, color:r\|g\|b\|a or group:\<name> (default every vertex) |
| `-groups file` |  | modifier stack file (\*.modifiers.yaml) whose vertexGroups group:\<name> reads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode blend` | `offset` | blend of partly weighted vertices: offset moves them straight toward the warped position, transform interpolates the transform (Blender's Preserve Volume) |
| `-o .glb` |  | output .glb file (default out/\<name>-warp.glb) |
| `-object node` |  | warp only the meshes under this node |
| `-radius distance` |  | falloff distance in world metres beyond which vertices stay put |
| `-rotate x,y,z` |  | turn the to frame by x,y,z XYZ Euler degrees |
| `-scale x,y,z` |  | scale the to frame by x,y,z |
| `-strength factor` | `1` | warp factor; negative warps by the inverse rotation and scale |
| `-to x,y,z` |  | to frame: a world point x,y,z or a node name whose world transform is used |

## kiln smokesim

Simulate Blender-style smoke and fire (Mantaflow gas domain) and bake it into a flipbook sprite sheet with an atlas, normals, motion vectors and six-way lightmaps.

```sh
kiln smokesim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-absorption float` | `12` | extinction per metre of one unit of density (> 0) |
| `-atlas-format format` | `texturepacker` | atlas JSON format: texturepacker (JSON Hash with an Aseprite frame tag, which NSGo Game's sprite.LoadAtlas reads) or kiln |
| `-boundary walls` | `open` | domain walls: open (gas leaves through every side) or closed |
| `-buoyancy-density float` | `1` | upward force of smoke density (Blender's Buoyancy Density; negative sinks) |
| `-buoyancy-heat float` | `1` | upward force of heat (Blender's Buoyancy Heat; negative sinks) |
| `-burn float` | `0.75` | fuel burnt per second (Blender's Reaction Speed, >= 0) |
| `-burst seconds` |  | stop emitting after this many seconds; 0 emits throughout |
| `-cell-size pixels` | `128` | frame size in pixels along its longer side (8-1024); the other follows the domain's aspect |
| `-cols int` | `8` | sheet columns; frames fill rows from the top left |
| `-density float` | `1` | smoke density the emitter sets (>= 0) |
| `-dissipation float` |  | rate per second at which smoke fades (>= 0) |
| `-domain x,y,z` | `1,2,1` | domain size x,y,z in metres; y is up and the emitter sits on its floor |
| `-emitter shape` | `sphere` | emitter shape: sphere, box, plane or mesh:\<file.glb\|.gltf\|.obj\|.stl> |
| `-emitter-pos x,y,z` |  | emitter centre x,y,z in metres, x and z from the domain's centre, y from its floor (default 0,0.1\*height,0) |
| `-emitter-size size` |  | emitter size in metres, one value or x,y,z: a sphere's diameter, a box's extent, a plane's width and depth, or a mesh's longest side (default a quarter of the narrower floor side) |
| `-emitter-vel x,y,z` | `0,0,0` | emitter initial velocity x,y,z in m/s |
| `-engine engine` |  | also write the gas for an engine beside -o: nsgo (\<stem>.scene.yaml, an NSGo Game scene whose smokeDomain object runs the simulation live, its source rate calibrated by running it, with a report of the settings it carries approximately or not at all) |
| `-flame-ignition float` | `1.5` | heat at a flame's edge (Blender's Flame Ignition) |
| `-flame-intensity float` | `5` | flame glow per metre (>= 0) |
| `-flame-max-temp float` | `3` | heat at a flame's core (Blender's Flame Maximum) |
| `-flame-rate float` | `1` | fuel a fire emitter sets (Blender's Flame Rate, >= 0) |
| `-flame-smoke float` | `1` | smoke given off by burning fuel (Blender's Flame Smoke, >= 0) |
| `-fog-fit` |  | with -engine nsgo, also fit a fogVolume (box, ellipsoid or cylinder, whichever fits best) to the simulated density by least squares and add it to the scene hidden, a static haze for distant or low-end views |
| `-fog-frame N` | `mean` | density -fog-fit fits: mean (averaged over every frame), last, or a sheet frame N from 0 |
| `-fps int` | `24` | frame rate; the simulation steps 1/fps/substeps seconds at a time, fps\*substeps at most 240 |
| `-frames int` | `32` | frames to bake (1-1024) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light x,y,z` | `-1,1.5,1` | direction x,y,z toward the directional light |
| `-loop` |  | simulate -loop-frames more frames and crossfade them into the first, so the sheet loops |
| `-loop-frames int` |  | frames crossfaded by -loop (default a quarter of -frames) |
| `-motion-range float` | `0.1` | per-frame offset, as a fraction of the frame, at the edge of the motion encoding (> 0) |
| `-motion-vectors` |  | also write a \_motion.png sheet of screen-space motion, R and G = 0.5 + offset right and down per frame / (2 \* -motion-range) |
| `-normals` |  | also write a \_normal.png sheet of view-space normals from the density gradient |
| `-o .png` |  | output sprite sheet .png; the atlas JSON, import sidecar and any \_normal.png and \_motion.png are written beside it (required) |
| `-pressure-iters int` | `64` | red-black Gauss-Seidel pressure iterations per step (1-128) |
| `-res int` | `64` | simulation cells along the domain's longest side (8-128) |
| `-seed seed` |  | turbulence noise seed |
| `-self-shadow` | `true` | shadow the smoke by its own density |
| `-sixway` |  | also write six-way lightmaps for Unity VFX Graph's Six-way Smoke Lit and Unreal: \_sixway\_positive.png (light from the right, top and back, opacity in A) and \_sixway\_negative.png (left, bottom and front, flame emission in A), self-shadowed from each side, with a \_sixway.json of the channels and engine setup |
| `-smoke-color #rrggbb` | `#b3b3b3` | smoke albedo #rrggbb |
| `-substeps int` | `1` | simulation steps per frame |
| `-temperature float` | `1` | heat the emitter sets (Blender's Temperature Difference) |
| `-turbulence float` | `0.3` | seeded noise added to the emitter's velocity in m/s (>= 0) |
| `-type type` | `smoke` | flow type: smoke, fire, or both (Blender's Fire + Smoke) |
| `-view view` | `front` | orthographic view: front (along -z), side (along -x) or top (down -y) |
| `-volume directory` |  | also write every frame's density, temperature and, for fire, flame as 3D grids into directory, with a volume.json of their bounds, ranges and engine axes |
| `-volume-every N` | `1` | write a volume every N frames of the sheet, from the first |
| `-volume-format encodings` | `slices-png` | comma-separated volume encodings: slices-png, raw-half, raw-float; slices-png is one 16-bit atlas of the Z slices per channel and frame, in sdfbake's layout |
| `-volume-res N` |  | box-filter the volumes down to N cells along the domain's longest side (default the simulation's) |
| `-volume-velocity` |  | also write the velocity at cell centres in m/s, which kiln vectorfield -from-smokesim reads |
| `-vorticity float` | `0.2` | vorticity confinement strength (>= 0) |
| `-warmup int` |  | frames simulated before the first baked one |

## kiln beautify

Flip the diagonals of nearly flat triangle pairs to raise their minimum angle, keeping vertices, seams and triangle count (Blender Beautify Faces).

```sh
kiln beautify [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `5` | largest angle in degrees (0-180) between the two triangles of a pair, before and after the flip, that may flip |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-beautify.glb) |
| `-shortest-diagonal` |  | prefer the shorter diagonal instead of the larger minimum angle (Blender Rotate Edge, Shortest Diagonal) |

## kiln realize

Realize EXT\_mesh\_gpu\_instancing GPU instances into one node per instance (Blender Realize Instances) so Kiln and other loaders draw every copy.

```sh
kiln realize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output .glb file (default out/\<name>-realized.glb) |

## kiln animpropagate

Copy the pose of selected joints at one time onto later keys of a clip (Blender's Propagate Pose), or clear keys to the rest pose (Clear Transforms).

```sh
kiln animpropagate [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-at times` |  | mode keys: comma-separated key times in seconds, like Blender's selected keyframes or markers |
| `-channels paths` | `all` | comma-separated paths to edit: translation, rotation, scale, weights, or all |
| `-clip name` |  | animation clip name to edit (required when the GLB has more than one clip) |
| `-joints names` |  | comma-separated node names to edit (all nodes when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode string` | `held` | keys to edit after -time: held (the next key and the keys after it holding its value), next, last, before-end (all but the last), to (up to -to) or keys (the keys at -at) |
| `-o file` |  | output file (.glb), required |
| `-rest` |  | write the joints' rest transform and default morph weights instead of the pose at -time, on the key at -time and the selected keys |
| `-time seconds` |  | source pose time in seconds; its key is inserted when missing so the pose holds there too (optional only for -rest -mode keys) |
| `-to seconds` |  | mode to: last key time in seconds, inclusive |

## kiln maskextract

Extract a masked region of a sculpt as a new mesh, smoothing its border and solidifying it into a closed shell (Blender Mask Extract).

```sh
kiln maskextract [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-invert` |  | extract the unmasked region instead (1 - w) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask channel` |  | mask channel: joint:\<name> (that joint's skin weights), color:r\|g\|b\|a (a COLOR\_0 channel, such as one kiln vcolor baked from curvature or AO), box:minx,miny,minz..maxx,maxy,maxz or sphere:x,y,z,r in world units (required) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-maskextract.glb) |
| `-offset f` | `1` | shell placement f in \[-1, 1\]: +1 over the source surface, -1 under it, 0 centred |
| `-smooth passes` | `4` | relaxation passes (0-100) along the extracted border, removing the staircase the mesh edges leave |
| `-thickness metres` | `0.03` | shell thickness in metres; 0 keeps the region as an open surface |
| `-threshold value` | `0.5` | mask value in \[0, 1\] every vertex of a face must reach for the face to be extracted |

## kiln enginenames

Rename a GLB's collision meshes and sockets to a game engine's import naming convention: Unreal's UCX\_, UBX\_, USP\_ and UCP\_ collision meshes and SOCKET\_ sockets, or the -convcolonly, -boxcolonly, -spherecolonly and -capsulecolonly suffixes Godot and NSGo Game read.

```sh
kiln enginenames [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset name` |  | unreal: render mesh name every collision mesh is named after (UCX\_\<name>\_NN), the static mesh's name when Unreal combines the file's meshes into one (default each collider's own base name) |
| `-engine convention` |  | target naming convention: unreal or godot (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (default out/\<name>-\<engine>.glb) |

## kiln namelint

Lint the asset names in .glb files against a game engine's naming convention (Unreal's SM\_, SK\_, SKEL\_, AS\_, M\_ and T\_ prefixes with texture suffixes, Unity PascalCase, Godot snake\_case, or NSGo Game's addressable node names), including texture suffixes against how the materials sample each texture, and with -fix write renamed copies; exit 1 on any error.

```sh
kiln namelint [flags] <model.glb | directory>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine convention` |  | naming convention: unreal, unity, godot, nsgo (required) |
| `-fix` |  | write a copy of each file with its names fixed to -o; only names (and the uris of images beside the file) change |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | with -fix, the output .glb for one input file, else a directory the files keep their paths under (required with -fix) |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-rules file` |  | YAML file overriding the engine's rules: maxLength, invalidChars, nodeInvalidChars, kinds.\<kind>.prefixes, extraPrefixes and case, textureSuffixes.\<role>, and remove |
| `-strict` |  | report warnings as errors, so any finding exits 1 |

## kiln mask

Run Blender's Mask modifier: keep only the faces weighted to a joint, a set of bones (and their children), a vertex color channel or a bit of a bitmask attribute such as kiln hidemask's \_HIDE, or with -invert remove them, for dismemberment pieces, modular body parts and hiding skin under clothes.

```sh
kiln mask [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attr attribute` |  | Attribute mode: underscore-prefixed FLOAT bitmask vertex attribute, such as the \_HIDE kiln hidemask writes (.glb input only) |
| `-bit bits` |  | -attr: comma-separated bits, a vertex belonging when it carries any of them, such as the outfits' bits in the hidemask sidecar (default 0) |
| `-bones names` |  | Armature mode: comma-separated joint names; a vertex belongs when its weight on any of them passes -threshold |
| `-children` |  | -bones: also select every joint under a listed bone |
| `-group channel` |  | Vertex Group mode channel: joint:\<name> (that joint's skin weight) or color:r\|g\|b\|a (a COLOR\_0 channel) |
| `-invert` |  | keep the faces that do not belong instead |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (default out/\<name>-mask.glb) |
| `-threshold weight` |  | weight in \[0, 1) a vertex must exceed to belong |

## kiln dismember

Cut a skinned character into severable limb pieces at chosen joints: split the skin where each limb's weights take over, cap both sides with a domed stump in its own material, keep each piece on its own node skinned to the same skeleton with hidden caps, and write a manifest of the nodes to toggle, the limb's bones and suggested physics, plus optional standalone pieces re-rooted at the cut.

```sh
kiln dismember [flags] <rigged.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cap-color colour` | `#e3988f` | flat base colour of the stump caps, #rrggbb |
| `-cap-material name` | `stump_flesh` | material name of the stump caps |
| `-cuts names` |  | comma-separated joint names to cut at, such as upperarm\_l,forearm\_r,thigh\_l,neck, or auto for the neck, upper arms, forearms, thighs and shins of the rig's humanoid mapping |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
| `-dome height` | `0.15` | cap dome height as a share of the cut's mean radius, in \[-1, 1\]; negative indents the caps |
| `-focus joint` |  | -preview: frame the stump of this cut joint up close |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | manifest file (.json) of the cuts, also written into the output's extras (default the output with .dismember.json) |
| `-mass mass` | `70` | character mass in kg the suggested physics divides among the pieces |
| `-o .glb` |  | output .glb: the body with each piece on a node of its own and the caps hidden (default out/\<name>-dismember.glb) |
| `-pieces dir` |  | also write each severed limb as a standalone .glb in dir, re-rooted at its cut joint, for spawning as a physics prop |
| `-preview file` |  | also render the character with its limbs severed to PNG file, each piece pulled away from its stump |
| `-sever joints` |  | -preview: comma-separated cut joints shown severed (default every cut) |
| `-size WxH` | `640x480` | -preview size WxH |
| `-spread share` | `0.18` | -preview: how far severed pieces are pulled away, as a share of the character's height |

## kiln hidemask

Compute which body faces each outfit covers in every sampled pose and write them as a per-outfit bitmask vertex attribute (and optionally a COLOR\_0 channel and a sidecar) that kiln mask -attr removes, so skin never pokes through clothes.

```sh
kiln hidemask [flags] <body.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode test` | `faces` | test: faces (corners and centroid along each face normal) or vertices (each vertex along its smoothed normal; a face is hidden when all three corners are) |
| `-o .glb` |  | output .glb file (default out/\<name>-hidemask.glb) |
| `-offset metres` | `0.005` | least gap in metres between the body and the garment along the body normal for a point to count as covered |
| `-out-attr attribute` | `_HIDE` | underscore-prefixed vertex attribute for the bitmask, a FLOAT holding bit N where every face around the vertex is hidden under outfit N |
| `-outfit models` |  | comma-separated outfit models sharing the body's skeleton by joint name, required; outfit N sets bit N |
| `-poses poses` | `rest` | sampled poses: rest, all (rest and every clip of the body) or clip=\<name>; a face stays unless covered in every one |
| `-reach metres` | `0.1` | farthest the garment may lie along the body normal, in metres, and still cover a point |
| `-samples frames` | `8` | frames sampled evenly across each clip, both ends included |
| `-sidecar .json` |  | write the hidden face indices per outfit and part, and the kiln mask call for each, to this .json file |
| `-vcolor-channel channel` |  | also write the single outfit's bit as 1 or 0 into this COLOR\_0 channel: r, g, b or a |

## kiln knife

Project closed outlines along an axis and cut them into the faces as edges, optionally punching holes or keeping only the cut piece (Blender Knife Project).

```sh
kiln knife [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis string` | `+z` | side the outlines are seen from: +x, -x, +y, -y, +z or -z |
| `-circle u,v,radius[,segments]` |  | circular outline u,v,radius\[,segments\] (16 segments by default); repeatable |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep string` | `all` | faces to keep: all (just cut), outside (punch holes) or inside (keep the cut piece) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-knife.glb) |
| `-outline u,v;u,v;...` |  | closed outline u,v;u,v;... in the plane across -axis, in the other two axes in x, y, z order (y,z for x; x,z for y; x,y for z); repeat for more loops, a loop inside another cuts an island |
| `-through` |  | cut every face under the outlines, not only the faces turned toward -axis (Blender Cut Through) |

## kiln helperbone

Add joint-angle helper bones that take a share of a joint's rotation, weighted near the joint and baked into every clip, so elbows, knees and wrists keep their volume in game engines.

```sh
kiln helperbone [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones names` |  | comma-separated skin joint names or glob patterns whose head is the joint to help, such as the forearm for the elbow (required) |
| `-fps rate` | `30` | clip sample rate between source keys (0 keeps the source key times) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb, default out/\<name>-helper.glb) |
| `-push metres` |  | metres the helper moves towards the outside of a 90-degree bend, keeping an elbow or knee's volume |
| `-radius metres` |  | weight falloff distance from the joint in metres (0 is half the bone's length) |
| `-ratio share` | `0.5` | share of the bone's rotation the helper follows, from its parent (0) to the bone (1) |
| `-weight share` | `0.5` | largest share of a vertex's weight on the bone and its parent that moves to the helper, at the joint |

## kiln simbones

Convert vertex animation, such as a clothbake, softbody or meshcache morph-target bake, into a skinned mesh driven by N fitted rigid bones (skinning decomposition, as Houdini's Skinning Converter and Dem Bones) for engines that play skeletons but not vertex animation.

```sh
kiln simbones [flags] <animated.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones N` | `16` | joints N to fit (1-256, at most the vertex count); more follow finer motion |
| `-clip name` |  | embedded clip name to convert (default the first) |
| `-fps fps` | `30` | sampling and keyframe rate in fps (1-240) |
| `-frames N` |  | sampled frame count N spanning the clip (0 derives it from duration \* fps) |
| `-influences N` | `4` | most joints N moving one vertex (1-4); 1 is rigid pieces, as fracture chunks |
| `-iterations passes` | `4` | weight and joint refinement passes (1-50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb (default out/\<name>-simbones.glb) |
| `-object id` |  | object id (and descendants) to convert instead of the whole scene |

## kiln hlod

Cluster a level's static props per grid cell into one proxy mesh with one atlas material each, drawn at a distance in their place.

```sh
kiln hlod [flags] <level.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell metres` | `64` | edge in metres of the XZ grid cells level 1 clusters by; each object falls in the cell of its bounds centre |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `1` | HLOD levels: 1, or 2 to also cluster the level 1 proxies of each 2x2 block of cells |
| `-max-tris budget` |  | triangle budget of each proxy (0 keeps merge mode's joined triangles and remesh mode's extraction) |
| `-mode mode` | `merge` | proxy mode: merge joins the cell's objects, decimates them to -max-tris and rebakes their materials into one atlas; remesh voxel-remeshes them as one surface, unwraps it and bakes colour and normals from them |
| `-o directory` |  | output directory for the proxy .glb files (default out/\<name>-hlod) |
| `-screen fraction` | `0.05` | screen-height fraction a proxy's bounding sphere covers where it replaces its objects, for the first perspective camera's field of view or 60 degrees |
| `-tex-size pixels` | `2048` | width and height in pixels of each proxy's textures, a power of two from 64 to 4096 |
| `-visible-eyes heights` | `1.7` | with -visible-from playbounds or navmesh, the comma-separated eye heights in metres above the floor viewpoints stand at |
| `-visible-from source` |  | remove from each proxy the triangles no viewpoint of source sees, rendering a triangle-ID cube map from each on the CPU (repeatable, a triangle is kept when any source keeps it): cameras (the scene's cameras at rest), playbounds (the floors kiln playbounds finds the player reaches from the largest walkable region), navmesh or navmesh:\<file.json> (every floor of the navigation mesh kiln navmesh builds or wrote), both sampled every -visible-spacing at -visible-eyes; x,y,z;x,y,z;... or a file of points (JSON \[\[x,y,z\],...\] or one x,y,z per line); or ground or ground:\<y>, a plane no viewpoint goes below (default the model's lowest point), which removes the faces turned down at or below it |
| `-visible-grow rings` |  | with -visible-from, also keep the triangles within rings of shared corners of a kept one (0-16), so faces seen only between viewpoints or pixels do not open holes |
| `-visible-min-pixels pixels` | `1` | with -visible-from, the pixels a triangle must cover from one viewpoint to stay; a triangle smaller than a pixel counts one where its centre is not hidden |
| `-visible-res pixels` | `256` | with -visible-from, the side in pixels of each cube face a viewpoint renders (1-2048) |
| `-visible-spacing metres` | `2` | with -visible-from playbounds or navmesh, the grid metres between viewpoints on the floors |
| `-write-scene` |  | add to the scene one object per proxy drawing its .glb, and give each object it replaces the visibility range that hands it over, replacing what an earlier run wrote |

## kiln tileset

Render a 2D autotile sheet (blob 47, Wang corner or edge 16) from a 3D kit's center, edge, outer and inner pieces, with Godot 4 and Tiled terrain files and an NSGo Game tileset of traced collision, terrain and navigation.

```sh
kiln tileset [flags] <kit dir>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell metres` | `1` | the kit's cell edge in metres: each piece covers -cell/2..cell/2 in X and Z around its origin, its floor at y = 0 |
| `-columns int` |  | tiles per sheet row (default 8 for blob, 4 for the Wang layouts) |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-frames N` | `8` | N frames (2-64) of every tile drawn from an animated piece, one whose file has a glTF clip (the first; it moves nodes, not skins or morph targets), sampled evenly over the longest clip with each looping over its own: the first frame in the tile's cell, the others in cells after the layout's and the variants', which the -nsgo file plays as the tile's animation; 0 renders every piece at rest |
| `-godot file` |  | also write a Godot 4 TileSet file (.tres) with terrain peering bits |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `blob` | autotile layout: blob (47 tiles matching sides and corners), wang-corner (16 tiles matching corners) or wang-edge (16 tiles matching sides) |
| `-msaa N` |  | multisample count N, 0 (scene default), 1 or 4 |
| `-nsgo file` |  | also write a version 2 NSGo Game YAML tileset file (.tileset.yaml) naming the sheet by its path from the project (the nearest directory above holding game.yaml): each tile's collision polygons traced from its alpha on physics layer collision and as its default shapes, a blob or cardinal terrain NSGo Game's ApplyAutotile places as kiln tilemap does (none for wang-corner, which NSGo Game cannot autotile), navigation polygons on layer walk for -view top, a surface custom data layer of -terrain, the -frames of every animated tile as its animation, and the -weight of the open-terrain tile and each center variant, which stay out of the terrain since it holds one tile per neighbourhood |
| `-o file` |  | output sheet PNG file (default out/\<kit>-tileset.png); the tile metadata is written beside it as .json |
| `-one-way` |  | make the ledge tiles, one tile thick with the terrain on neither their north nor south side, one-way platforms for a side-view game in the -nsgo and -tiled files; blob and wang-edge layouts |
| `-size WxH` |  | cell WxH in pixels (default 32x32 for top, 64x64 for iso); top needs a square cell, iso a width divisible by 4 and a height of at least half the width |
| `-ss N` | `2` | supersampling factor N (1-3); it smooths edges without letting the transparent background into a tile's border pixels |
| `-studio-preset preset` | `outdoor` | studio lighting preset, the same for every tile: product, 3-point, rembrandt, rim, outdoor, dramatic or flat |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-terrain name` | `ground` | terrain name in the Godot and Tiled files |
| `-tiled file` |  | also write a Tiled tileset file (.tsx) with a wangset and each tile's collision polygons, traced from its alpha, as Tiled's collision editor saves them |
| `-view view` | `top` | camera view: top (orthographic, straight down, north up) or iso (2:1 isometric from the south-east, the floor diamond along the bottom of each cell) |
| `-weight name=W` |  | relative weight name=W (W 0 or more, default 1) in the -nsgo file of a center variant, a center-\<name> piece beside the base pieces that renders as a tile of its own after the layout's, or of center, the layout's tile of open terrain; repeat for each, such as -weight center=4 -weight center-flowers=1 |

## kiln clothproxy

Build a low-resolution, evenly triangulated cloth simulation mesh for a garment, skinned and masked, with a sidecar binding every garment vertex to it, for Chaos Cloth, Unity Cloth and XPBD solvers.

```sh
kiln clothproxy [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchor-joints joints` |  | comma-separated joints (such as Spine2,Hips) whose proxy vertices are pinned: MaxDistance 0 where their summed skin weight reaches 0.5 |
| `-backstop model` |  | body model (a closed mesh at rest) for the backstop and -pin-below, or self for the model's other meshes |
| `-backstop-offset metres` | `0.01` | metres the backstop keeps the cloth off the body |
| `-bind-warn metres` | `0.01` | garment vertices farther than metres from the proxy count as outside it |
| `-binding .json` |  | binding sidecar .json file (default beside -o, \<name>.binding.json) |
| `-edge metres` |  | target proxy edge length in metres (default: the longest edge -max-verts allows) |
| `-falloff curve` | `linear` | curve of the rise from the pinned region: linear or smooth |
| `-garment name` |  | garment name: a mesh node (all its primitives) or a material (the primitives drawing with it); empty takes the model's only mesh |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` | `0.15` | MaxDistance metres at the proxy vertex farthest along the garment from the pinned region |
| `-max-verts budget` | `400` | proxy vertex budget, which lengthens the edges until it holds; beside -edge it applies only when set |
| `-o .glb` |  | output .glb file: the model with the proxy added (default out/\<name>-clothproxy.glb) |
| `-pin-below metres` | `0.02` | with -backstop, also pin proxy vertices within metres of the body or inside it |

## kiln tintmask

Bake channel-packed RGBA tint masks for runtime recolouring (team colours, dyes, customization) from material slots, named parts, vertex colour IDs or an ID map, with a greyscale tintable base, a palette preset file, Unity, Unreal and Godot material snippets and NSGo Game WGSL materials.

```sh
kiln tintmask [flags] <model>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a regions` |  | comma-separated detail-channel regions: material or node names (globs), or #rrggbb ID colours with -source vcolor or idmap |
| `-b regions` |  | comma-separated accent-channel regions: material or node names (globs), or #rrggbb ID colours with -source vcolor or idmap |
| `-g regions` |  | comma-separated secondary-channel regions: material or node names (globs), or #rrggbb ID colours with -source vcolor or idmap |
| `-id-map image` |  | ID map image over the model's UVs (needs -source idmap); its anti-aliased borders stay soft in the masks |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin texels` | `4` | how many texels (0..64) the regions grow into the UV padding, so mips do not bleed across seams |
| `-none colours` |  | comma-separated #rrggbb ID colours that belong to no channel, such as an ID map's background, so borders towards them stay soft |
| `-o directory` |  | output directory (default out/\<model>-tint) |
| `-preset palette` |  | named palette name=#rrggbb,... giving the r, g, b and a colours in order (an empty entry keeps the default); repeatable |
| `-preview file` |  | optional PNG file showing the original model, then the tinted model with the default palette and each preset, side by side, rendered on the CPU |
| `-r regions` |  | comma-separated primary-channel regions: material or node names (globs), or #rrggbb ID colours with -source vcolor or idmap |
| `-size N` | `1024` | mask and base texture size N (power of two in 64..4096) |
| `-source source` | `material` | region source: material, part, vcolor, idmap; with no channel given, material and part fill r, g, b and a with the first four regions |
| `-tolerance units` | `0.1` | how far an ID colour may sit from a listed colour, or the blend of two, in sRGB units over the RGB cube |
| `-variants` |  | also write each palette's recoloured base colour, \<model>\_\<preset>\_basecolor.png, for materials without a tint mask such as NSGo Game's built-in PBR one |

## kiln parallax

Build 2D parallax background layers for side-scrollers from a 3D scene's depth bands or a painted backdrop and a depth image, with scroll factors, haze, wrapping tiles, Godot, Unity, Unreal and NSGo Game setups and a scrolling preview.

```sh
kiln parallax [flags] [<file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bands distances` |  | comma-separated camera distances between bands, nearest first, instead of -layers and -spacing; the outer edges stay the nearest and farthest depth |
| `-bleed pixels` | `16` | for -image, pixels each layer extends its colours under nearer layers, so scrolling uncovers no holes; the farthest layer fills them all |
| `-depth image` |  | depth or layer mask image for -image, brighter nearer, resampled to the backdrop's size |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-distance distance` |  | camera distance from the scene's centre (0 fits every object's height at its own distance) |
| `-far distance` | `100` | camera distance -depth black maps to |
| `-fov degrees` | `30` | vertical field of view in degrees for -projection perspective |
| `-haze amount` | `0.5` | atmospheric tint amount of the farthest layer in \[0, 1\]; nearer layers get less, by exponential extinction |
| `-haze-color colour` | `#b4c8dc` | haze and preview background colour as #rrggbb |
| `-image PNG` |  | painted backdrop PNG to slice instead of rendering a scene; needs -depth |
| `-invert-depth` |  | read -depth as brighter farther |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers N` | `4` | N depth bands, one layer each (1-16) |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-near distance` | `10` | camera distance -depth white maps to |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o directory` |  | output directory (default out/\<name>-parallax) |
| `-overlap fraction` | `0.125` | -tile blend overlap as a fraction of the width in (0, 0.45\] |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-plane distance` |  | camera distance of the gameplay plane, which scrolls at factor 1 (0 is the nearest geometry, or for -image the nearest pixel) |
| `-ppu unit` | `100` | Unity pixels per unit for parallax-unity.json |
| `-preview-steps count` | `4` | count of camera positions in preview.png, panning one layer width (0 skips it) |
| `-projection projection` | `perspective` | camera projection: perspective or ortho; scroll factors assume a panning perspective camera at the same place either way |
| `-res-path directory` |  | Godot directory holding the layer PNGs, as parallax.tscn references them (default res://\<output directory name>) |
| `-size WxH` | `1024x512` | layer size WxH in pixels |
| `-spacing spacing` | `inverse` | band spacing: inverse (even steps of scroll factor) or linear (even steps of depth) |
| `-split mode` | `object` | how scene geometry joins a band, by mode: object (each object whole, in the band of its bounds' centre) or depth (the camera's clip planes cut geometry at band edges, for terrain and other meshes that span bands) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-tile mode` | `blend` | horizontal wrap mode: blend (crossfade an overlap strip across the seam so each layer repeats every W pixels) or none |
| `-view side` | `front` | side the camera looks from: front, back, left or right |

## kiln gsplat

Report, crop, clean, reorient, recentre and decimate a 3D Gaussian splat cloud (INRIA .ply or antimatter15 .splat), write it back as either, or turn it into a vertex-coloured .glb mesh.

```sh
kiln gsplat [flags] <splats.ply|.splat>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center` |  | move the per-axis median of the splat centres to the origin, last |
| `-crop minX,minY,minZ,maxX,maxY,maxZ` |  | keep splats whose centres lie in the box minX,minY,minZ,maxX,maxY,maxZ, in the frame -up gives and before -center |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-scale factor` |  | drop splats whose largest axis exceeds this factor times the median splat's (0 keeps all) |
| `-mesh file.glb` |  | also turn the cleaned cloud into a closed, vertex-coloured mesh file.glb by marching cubes over the splats' summed density |
| `-mesh-iso level` | `0.5` | summed opacity level the -mesh surface is drawn at; lower it to close gaps, raise it to shed haze |
| `-mesh-res cells` | `128` | density grid cells along the cloud's longest side for -mesh, 16 to 384 |
| `-min-opacity value` |  | drop splats of opacity below this value, 0 to 1 |
| `-o file` |  | write the cleaned cloud to this file: .ply (INRIA layout, every spherical harmonic kept) or .splat (antimatter15, base colour only) |
| `-outliers deviations` |  | drop isolated splats whose mean distance to their 8 nearest neighbours is more than this many standard deviations above the cloud's mean (0 keeps all; 2 is typical) |
| `-target splats` |  | decimate to at most this many splats, keeping those of greatest opacity times volume (0 keeps all) |
| `-up axis` |  | the cloud's up axis, turned to +Y with its splats and spherical harmonics: y, -y (COLMAP and most 3DGS captures), z, -z, x or -x |

## kiln framedata

Write combat frame data of attack clips: startup, active and recovery frames, invulnerability, per-frame hitboxes and reach, as Unity, Unreal, Godot and NSGo Game tables.

```sh
kiln framedata [flags] <rig.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blockstun frames` |  | -engine nsgo: blockstun frames of every hitbox |
| `-bone node` |  | sweep a sphere of -radius at this bone's or socket's node origin instead of hitbox volumes |
| `-clip name` |  | the clip name to read (default: every clip with hit\_start/hit\_end, hit or iframe\_start/iframe\_end events) |
| `-damage N` |  | -engine nsgo: damage N of every hitbox |
| `-debug .glb` |  | write the swept per-frame hitboxes and each move's reach bounds to this .glb |
| `-engine engines` |  | comma-separated engines to write tables for: unity (\<o stem>.unity.json, for JsonUtility into a ScriptableObject), unreal (\<o stem>.unreal.csv DataTable and its KilnFrameData.h row struct), godot (\<o stem>.tres Resource) or nsgo (\<o stem less .framedata>.frames.yaml, NSGo Game framedata with side-view hit and hurt boxes) |
| `-facing axis` | `+z` | -engine nsgo: the glTF axis the rig faces along, +z, -z, +x or -x; boxes are projected across the rig onto it and up, the fighter facing right |
| `-fps rate` | `60` | frame rate frames are counted at, 1 to 240 |
| `-hit-active seconds` | `0.05` | seconds a lone hit event, as kiln clip attack writes, stays active in a clip with no hit\_start/hit\_end |
| `-hitboxes file` |  | kiln hitbox manifest file (hitboxes.json) whose volumes the moves sweep (default: the model's humanoid volumes, as kiln hitbox makes them) |
| `-hitstun frames` |  | -engine nsgo: hitstun frames of every hitbox |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knockback-x points` |  | -engine nsgo: knockback of every hitbox away from the attacker in points per frame |
| `-knockback-y points` |  | -engine nsgo: knockback of every hitbox downward in points per frame (negative lifts) |
| `-o file` |  | frame data JSON file in glTF axes (default: \<rig>.framedata.json); engine tables are written beside it |
| `-radius metres` | `0.1` | -bone sphere radius in metres |
| `-scale points` |  | -engine nsgo: box points per metre (default: the -sprite atlas's fit pixelsPerMetre, else 100) |
| `-sprite file` |  | kiln sprite atlas file (-atlas-format kiln) whose clips of the same name get each frame's phase and invulnerability and the clip's windows in its frames, rewritten in place |
| `-volume names` |  | comma-separated hitbox volume names to sweep (default: the hitbox-role volumes, or else the hand, forearm or upper arm on the side the hit event's payload names, right unless left) |

## kiln smear

Bake smear frames into a fast clip: on frames where a limb or weapon moves faster than a threshold, stretch its trailing side back along its path or trail it with fading ghost copies, as per-frame morph targets the clip's weights play in any engine and kiln sprite.

```sh
kiln smear [flags] <rig.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones names` |  | comma-separated bone or node names whose vertices may smear, with their descendants (default every vertex) |
| `-clip clip` |  | embedded glTF clip to smear (default the model's only clip) |
| `-fps rate` | `30` | frame rate velocities are measured and smear targets baked at, 1 to 240; match the sprite sheet's or the game's animation rate |
| `-ghost-opacity opacity` | `0.5` | -style ghosts: opacity of the nearest copy, in (0, 1\]; each further copy fades by 1/-ghosts of it |
| `-ghosts copies` | `3` | -style ghosts: number of copies, 1 to 8, spread evenly over -length |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length frames` | `2` | how far back a full smear reaches, in frames of -fps (above 0, at most 16) |
| `-max-targets n` |  | keep at most n smear morph targets, the strongest, dropping the frames that would play the others (default 0, no limit) |
| `-o .glb` |  | output .glb file (default out/\<name>-smear.glb) |
| `-style style` | `stretch` | smear style: stretch pulls the trailing side of fast vertices back along their path; ghosts trails fast triangles with fading translucent copies of where they were |
| `-threshold speed` | `2` | speed in metres per second above which a vertex smears; the smear is full at twice it |

## kiln spriteslice

Slice an irregular sprite sheet into frames by its opaque regions, keying out a solid background, and write its atlas.

```sh
kiln spriteslice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas-format format` | `texturepacker` | atlas JSON format: texturepacker (TexturePacker JSON Hash with an Aseprite meta.frameTags tag per clip), which NSGo Game's sprite.LoadAtlas and most engines read, or kiln |
| `-clips names` |  | comma-separated clip names for the rows, top to bottom (implies -rows-as-clips) |
| `-fps N` | `12` | frames per second N the clips play at (1-240) |
| `-in file` |  | sprite sheet image file, PNG or JPEG (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key key` | `auto` | background key: auto (the sheet's alpha when any pixel is not opaque, else the colour of its corners), alpha, green, blue, magenta, black, white or #rrggbb |
| `-loop` |  | mark every clip as looping, or with -loop=name,... only those clips; the others play once |
| `-merge-gap pixels` | `3` | merge parts whose bounding boxes are fewer than this many empty pixels apart, such as a detached weapon tip or particle and its figure (0 merges only overlapping boxes) |
| `-min-area pixels` | `16` | fewest opaque pixels a part needs to be a frame; smaller parts join a frame within -merge-gap or are dropped as specks |
| `-o file` |  | output atlas JSON file (required) |
| `-overlay file` |  | write a PNG file of the sheet with each frame outlined in its row's colour and its anchor marked, to check the slicing |
| `-pivot anchor` | `bottom-center` | frame anchor: bottom-center (under the middle of each frame's lowest pixels), centroid (alpha-weighted), or baseline (bottom-center's x on the lowest pixel row of the frame's row, so a jump keeps its height) |
| `-rows-as-clips` |  | make each row of frames a clip, named row1, row2, ... unless -clips names them |
| `-sheet file` |  | write the cleaned sheet, keyed and holding only the frames' pixels, to this PNG file and name it in the atlas (default \<atlas>.png when the background is keyed by colour, else the atlas names -in) |
| `-threshold fraction` | `0.02` | alpha fraction (0-1) a pixel must exceed to belong to a frame |
| `-tolerance distance` | `0.15` | colour key distance (0-1) within which a pixel is background, as kiln texchroma's |

## kiln spritestack

Slice a model into the top-down layers of a stacked sprite (pseudo-3D drawn layer by layer, bottom to top) with a sidecar, a Godot 4 scene and a GameMaker draw snippet.

```sh
kiln spritestack [flags] <model.glb|scene.yaml|model.vox>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns N` |  | layers per sheet row N (0 lays every layer in one strip) |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate, stage included |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layer-height metres` |  | height of a layer in metres instead of -layers |
| `-layers N` |  | N layers the model's height is cut into (1-1024; default one pixel's size each) |
| `-o file` |  | output layer sheet PNG file (default out/\<name>-stack.png); writes the sidecar \<out>.json, the Godot script \<out>.gd and scene \<out>.tscn beside it |
| `-ppm N` |  | pixels per metre N instead of -size |
| `-preview` |  | also draw the stack at each -preview-angles as a game draws it, side by side, into \<out>-preview.png |
| `-preview-angles degrees` | `0,45,90,135,180,225,270,315` | comma-separated degrees -preview turns the stack to, clockwise on screen |
| `-preview-scale pixels` | `4` | screen pixels per layer pixel in -preview (1-16) |
| `-res-path directory` | `res://` | Godot directory the sheet and script sit in, as the scene references them |
| `-size pixels` | `32` | layer width in pixels along the model's longer horizontal side (1-1024) |
| `-step pixels` | `1` | pixels each layer is drawn above the one below, recorded in the sidecar and drawn by the Godot script, the GameMaker snippet and -preview |
| `-target id` |  | optional object id (and descendants) to slice instead of the scene's subject: every visible object except flat ones, such as a floor, ground, wall or backdrop, unless the scene holds nothing else |
| `-vox file` |  | also write the sliced voxels, one per layer pixel, as a MagicaVoxel .vox file of at most 255 colours |
| `-vox-scale N` | `1` | scale N of a .vox file: a whole number makes each voxel NxNxN pixels, 1/N (or 0.5, 0.25 ...) samples every NxNxN block's middle voxel |

## kiln spritephysics

Trace 2D physics collision shapes from a sprite's alpha: outlines with holes, simplified and cut into convex pieces, for Godot, Unity, Phaser (Matter.js), Box2D and NSGo Game, and bake a top-down level image's NSGo Game navmesh.

```sh
kiln spritephysics [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas file` |  | atlas JSON file of the sheet (kiln sprite's kiln or texturepacker, kiln spriteslice's, kiln texatlas's json, phaser or unity); each frame is traced alone |
| `-body type` | `dynamic` | body type for Godot's root node, Box2D's and NSGo Game's bodies and Phaser's isStatic: dynamic, static or kinematic |
| `-convex` |  | give Godot and Unity convex pieces instead of outlines (Phaser and Box2D always take pieces; Godot takes them for islands with holes) |
| `-dilate pixels` |  | grow the solid pixels by this many pixels (0-64) before tracing |
| `-engine files` |  | comma-separated engine files to write beside -o: godot (.tscn of CollisionPolygon2D), unity (.unity.json and KilnSpritePhysics.cs for the Custom Physics Shape), phaser (PhysicsEditor's Matter.js JSON), box2d (RUBE JSON) and nsgo (an NSGo Game atlas, .nsgo.json, whose frames carry the pieces as shapes, and a .scene.yaml with a body2d and a collider2d of shape sprite per frame) |
| `-in file` |  | sprite or sprite sheet PNG file with alpha (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-verts vertices` |  | most vertices per outline, outweighing -tolerance (0 no cap) |
| `-min-area pixels` | `4` | drop islands and holes smaller than this many square pixels |
| `-name name` |  | name of the Godot scene's body node and the NSGo Game scene (default: -in's file name without extension) |
| `-nav-radius pixels` |  | agent radius in pixels (0-4096) -navmesh keeps paths from the walls and the image's edge |
| `-navmesh file` |  | bake a 2D navigation mesh of a top-down level drawn in -in into an NSGo Game navmesh file (.yaml, as navbake.Parse reads): the image's transparent pixels are walkable and its convex pieces walls, shrunk by -nav-radius and cut into convex polygons; not with -atlas |
| `-o file` |  | output shapes JSON file (default out/\<image>-physics.json); engine files go beside it |
| `-overlay file` |  | write a PNG file of the image with the pieces, outlines, holes and pivots drawn over it |
| `-piece-verts vertices` | `8` | most vertices per convex piece (3-8, the limit of Box2D and NSGo Game) |
| `-pivot pivot` | `auto` | pivot the Godot and Box2D coordinates start from: auto (the atlas's pivot, else the sprite's centre) or x,y fractions of the untrimmed sprite from its top left, y down |
| `-ppu metre` | `100` | pixels per Box2D metre |
| `-threshold fraction` | `0.5` | alpha fraction (0-1) a pixel must exceed to be solid |
| `-tolerance pixels` | `1` | farthest pixels a simplified outline may stray from the traced one |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<-o file name>) |
| `-unitypackage file` |  | -engine unity: also pack the Unity shapes and KilnSpritePhysics.cs into this .unitypackage file |

## kiln spriteshatter

Break a sprite into Voronoi shards for 2D destruction, spread evenly, gathered around an impact point or cut radially like glass, each a trimmed PNG with its offset, pivot, convex collider pieces, area-based mass and outward impulse, packed into an atlas with a JSON sidecar and, with -engine nsgo, an NSGo Game atlas and a 2D scene of the shards flying apart.

```sh
kiln spriteshatter [flags] <sprite.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine files` |  | also write engine files to the output folder: nsgo (shatter.nsgo.json, an NSGo Game atlas of the shards with their pieces as frame shapes, and shatter.scene.yaml, a 2D scene of the shards where they lie on the sprite as dynamic bodies flying apart) |
| `-impact x,y` |  | gather seeds around this point, x,y pixels from the top left, so shards are small there, and fling shards away from it (default: they fly from the centre) |
| `-impact-bias share` | `0.7` | share of seeds (0-1) drawn towards -impact |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mass mass` | `1` | the whole sprite's mass, shared between the shards by area |
| `-min-area pixels` | `16` | merge shards of fewer opaque pixels into a neighbour |
| `-o folder` |  | output folder for shards/\*.png, atlas.png and shatter.json (default \<sprite>-shatter) |
| `-pieces shards` | `12` | most shards (1-512): one Voronoi seed each, fewer once empty cells drop and small ones merge |
| `-preview file` |  | write a PNG file of the shards pushed outwards with their collider outlines |
| `-radial` |  | cut like cracked glass instead: rings of spokes around -impact (or the centre) |
| `-seed seed` |  | random seed of the seeds' placement; the same seed gives the same shards |
| `-speed pixels` | `120` | with -engine, the pixels per second a shard of the mean mass flies off at; every shard gets the same momentum along its impulse, so lighter ones fly faster |
| `-threshold fraction` | `0.5` | alpha fraction (0-1) a pixel must exceed to be inside a collider |
| `-tolerance pixels` | `1` | farthest pixels a collider's outline may stray from the traced one |

## kiln spriteframes

Turn a run of frames from a video model, a screen capture or a render, as PNG frames or an animated GIF, into a game-ready sprite flipbook, as Aseprite's sequence import, After Effects' Keylight and video-to-sprite pipelines do: key out a green or solid backdrop with despill, pick the smoothest loop, anchor the subject so it does not jitter, trim, scale with nearest-neighbour sampling and merge repeated frames, then pack a timed atlas for NSGo Game, Phaser, Godot and other engines, with a GIF preview, an .aseprite file and loop seam, key residue and anchor drift warnings.

```sh
kiln spriteframes [flags] <frames-dir|frame.png...|'glob'|anim.gif>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchor mode` | `bottom-center` | hold the subject's bounding box in place across frames: mode bottom-center (feet planted), center or none |
| `-aseprite file` |  | write the flipbook as an Aseprite file (.aseprite or .ase) with its times and a tag |
| `-dedupe` |  | merge identical consecutive frames into one frame shown for their total time |
| `-despill strength` | `1` | strength (0-1) taking the key's colour out of the pixels within 2 of the matte's edge, which become the subject's colour nearby and as transparent as their share of the key |
| `-format format` | `phaser` | atlas metadata format, as kiln texatlas takes it: phaser (TexturePacker JSON Hash with frame tags, which NSGo Game's sprite.LoadAtlas plays), godot, json, unity, libgdx, spine, starling, cocos2d or nsgo; phaser, godot and json carry the frame times |
| `-fps rate` |  | frame rate replacing the source's timing (default a GIF's delays, else a manifest.json's fps, else 12) |
| `-gif GIF` |  | write a preview GIF with the frame times over a checkerboard, enlarged to at least 128 pixels high |
| `-height pixels` |  | scale the frames to this many pixels high with nearest-neighbour sampling |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key color` | `auto` | backdrop color to key out: auto (median of every frame's border, skipped when it is already transparent), none, green, blue, magenta, black, white or #rrggbb |
| `-loop loop` | `auto` | loop: auto (the most alike start and end frames), none (every frame, played once) or start:end (frames start to end-1, from 0) |
| `-max-loop frames` |  | most frames an automatic loop keeps (0 no limit) |
| `-max-size pixels` | `2048` | maximum atlas width and height in pixels |
| `-min-loop frames` |  | fewest frames an automatic loop keeps (default a quarter of the frames, at least 2) |
| `-name name` | `flipbook` | base name of the atlas files, its frames (\<name>\_000 on) and its animation |
| `-o directory` |  | output directory for \<name>.png and its metadata (required) |
| `-pad pixels` | `2` | transparent pixels between packed frames |
| `-pow2` |  | round the atlas's width and height up to powers of two, for engines or GPUs that need them; by default it is the tightest rectangle that holds the frames |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-scale factor` |  | scale the frames by this factor with nearest-neighbour sampling |
| `-softness fraction` | `0.1` | width of the alpha ramp above -tolerance, as a fraction (0-1) of 255 |
| `-tolerance fraction` | `0.25` | RGB distance from the key, as a fraction (0-1) of 255, at or below which pixels become transparent |
| `-trim` | `true` | crop every frame to the union of their opaque bounding boxes |

## kiln rig2d

Rig a 2D sprite for mesh deformation: a triangle mesh per part from its alpha, bones from a skeleton file or guessed from the silhouette, and bone-heat weights, as Spine weighted meshes, a Godot Skeleton2D with Polygon2Ds, Unity 2D Animation sprites and NSGo Game skeletal meshes, optionally with procedural idle, walk, run, jump, attack, hit and death clips.

```sh
kiln rig2d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bounce pixels` |  | -clips: the hips' rise and fall per walk or run step, peak to peak, in pixels (0: the gait's) |
| `-clips clips` |  | comma-separated procedural clips to key, from idle, walk, run, jump, attack, hit, death, into the spine and nsgo files; bone roles come from the skeleton file's roles, else bone names and the hierarchy |
| `-engine files` | `spine,godot` | comma-separated engine files, all on the \<name>.png atlas page: spine (\<name>.spine.json and its \<name>.atlas), godot (\<name>.tscn) unity (\<name>.unity.json and KilnRig2D.cs, which sets the sprites, bones and weighted meshes through the 2D Animation package) and nsgo (the NSGo Game rig \<name>.skel.yaml and its TexturePacker atlas \<name>.json) |
| `-exaggeration scale` | `1` | -clips: scale (0-3) of how far poses move from standing: leans, swings, crouches, squash and stretch, the jump's height |
| `-facing right` | `right` | -clips: the way the character faces in its art, right or left |
| `-fps per second` | `30` | -clips: keys per second |
| `-frame frame` |  | Aseprite frame whose layers are the parts |
| `-groups mode` | `parts` | -in .psd/.ora: what each top-level layer group becomes, a mode: parts (one sprite merged from its layers), skins (a skin whose layers are sprites named \<skin>/\<layer>) or flatten (every layer its own sprite) |
| `-hidden mode` | `skip` | -in .psd/.ora: what to do with hidden layers and groups, a mode: skip them, or keep them as if they were shown |
| `-in file` |  | character sprite file: a PNG with alpha (one part), an Aseprite file whose visible layers are the parts, bottom to top, or a Photoshop .psd or OpenRaster .ora file whose layers are the parts as kiln psd makes them (required) |
| `-influences bones` | `4` | most bones moving a vertex (1-4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-area pixels` | `4` | drop islands, with a warning, and holes smaller than this many square pixels |
| `-min-weight weight` | `0.01` | drop influences under this weight before normalizing |
| `-name name` |  | name of the files and of the Godot scene's root (default: -in's file name without extension) |
| `-o directory` |  | output directory (default out/\<name>-rig2d) |
| `-preview file` |  | write a PNG file of the parts with the mesh tinted by bone weights and the bones drawn over it |
| `-sheet` |  | -clips: also render each clip's keys into a sprite strip \<name>-\<clip>.png with its TexturePacker atlas \<name>-\<clip>.json |
| `-skeleton file` |  | skeleton YAML file: bones with name, parent and head and tail in pixels from the top left, y down, and optionally parts limiting each part's bones; without it a one-part sprite's skeleton is guessed from its silhouette and written as \<name>.skeleton.yaml |
| `-spacing pixels` |  | pixels between interior vertices and the longest outline edge (0: a sixteenth of the part's longer side, at least 4) |
| `-speed multiplier` | `1` | -clips: how fast the clips play, a multiplier of a walk's or run's cadence and a one-shot's timing |
| `-stride pixels` |  | -clips: pixels the body travels per walk or run cycle of two steps (0: 1.1 leg lengths walking, 1.6 running) |
| `-threshold fraction` | `0.5` | alpha fraction (0-1) a pixel must exceed to be inside a mesh |
| `-tolerance pixels` | `2` | farthest pixels a mesh outline may stray from the traced one |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<name>) |
| `-unitypackage file` |  | -engine unity: also pack the atlas page, the Unity sidecar and KilnRig2D.cs into this .unitypackage file |

## kiln spriteshape

Build 2D spline terrain from a \*.spriteshape.yaml: a world-tiled fill, edge sprites picked by normal angle and tiled along each segment, corner sprites and colliders, as a CPU preview, an NSGo Game scene, a Godot 4 scene and a Unity editor script.

```sh
kiln spriteshape [flags] <file.spriteshape.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-background colour` |  | preview background colour, #rrggbb (default transparent) |
| `-engine files` | `nsgo,godot` | comma-separated engine files: nsgo (\<name>.scene.yaml, polygon2d objects and segment colliders), godot (\<name>.tscn, Polygon2Ds and a StaticBody2D) and unity (\<name>.spriteshape.json and KilnSpriteShape.cs, which builds the meshes and a PolygonCollider2D or EdgeCollider2D into a prefab) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | name of the files and of the scenes' roots (default: the file's name without .spriteshape.yaml) |
| `-o directory` |  | output directory (default out/\<name>-spriteshape); the sprites are copied into it so every engine file names them beside itself |
| `-preview file` |  | preview PNG file (default \<o>/\<name>.preview.png) |
| `-scale pixel` | `1` | preview pixels per sprite pixel |
| `-show-collider` |  | draw the collision outlines over the preview |
| `-unity-root folder` |  | -unitypackage: project folder the assets go in (default Assets/Kiln/\<name>) |
| `-unitypackage file` |  | -engine unity: also pack the sprites, the sidecar and KilnSpriteShape.cs into this .unitypackage file |

## kiln aseprite

Pack an Aseprite file's frames, tags and slices into a sprite atlas, or write a sprite atlas back as an Aseprite file.

```sh
kiln aseprite [flags] import <file.aseprite> | export <atlas.json>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas-format format` | `texturepacker` | import: atlas JSON format: texturepacker (TexturePacker JSON Hash with Aseprite's meta.frameTags, slices and layers), which NSGo Game's sprite.LoadAtlas and most engines read, or kiln |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers names` | `visible` | import: layers to draw: visible (as Aseprite shows the file), all (hidden ones too), or comma-separated layer and group names |
| `-o file` |  | import: atlas JSON file (default \<file>.json); export: .aseprite file (default \<atlas>.aseprite) |
| `-pivot anchor` | `0.5,1` | import: every frame's anchor as x,y fractions of the canvas from its top left, y down |
| `-pot` |  | import: round the sheet's sides up to powers of two |
| `-scene file` |  | import: also write an NSGo Game 2D scene file (\<name>.scene.yaml) with one object whose sprite shows the atlas and whose animator component plays the -states machine from its entry state; the scene, the atlas and the state machine must be in one project |
| `-sheet file` |  | import: sheet PNG file to write (default \<atlas>.png); export: sheet to read (default the image the atlas names) |
| `-split-layers` |  | import: pack each drawn layer's frames on their own, named \<file>\_\<layer>\_\<NNNN>, instead of one composite per frame |
| `-states file` |  | import: also write an NSGo Game 2D animation state machine file (\<name>.states.yaml) with one state per tag, mapped by its name to a role such as idle, walk, run, jump, fall, land, attack, hurt, die, crouch, dash or climb, and gameplay transitions between them, and each tag's clip as \<name>\_\<tag>.animation.yaml beside it |
| `-states-map file` |  | import: a \*.statesmap.yaml file overriding -states' tag roles, entry, loops and speed thresholds (kiln spec statesmap) |
| `-states-sim` |  | import: play a scripted run of walking, running, jumping, attacking, damage, crouching, dashing, climbing and death through the -states machine headless, and report the states it visits and any it cannot leave |
| `-trim` | `true` | import: crop each frame to its opaque pixels and pack the frames, keeping their place in the canvas |

## kiln psd

Import a layered Photoshop .psd or OpenRaster .ora file (Krita, GIMP) as trimmed sprites keeping their place on the canvas, packed into an atlas, with groups as parts or skins and a kiln rig2d skeleton of the parts.

```sh
kiln psd [flags] <file.psd|file.ora>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas file` |  | atlas metadata file (default -o with the extension -format writes) |
| `-extrude pixels` | `1` | pixels of each sprite's edge repeated around it |
| `-format format` | `json` | atlas metadata format, as kiln texatlas writes it: json, phaser, godot, unity, libgdx, spine, starling, cocos2d, nsgo |
| `-groups mode` | `parts` | what each top-level layer group becomes, a mode: parts (one sprite merged from its layers), skins (a skin whose layers are sprites named \<skin>/\<layer>) or flatten (every layer its own sprite) |
| `-hidden mode` | `skip` | what to do with hidden layers and groups, a mode: skip them, or keep them as if they were shown |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `2048` | largest sheet side in pixels (16-8192) |
| `-o file` |  | sheet PNG file (default \<file>.png) |
| `-pad pixels` | `2` | transparent pixels between sprites on the sheet |
| `-pow2` | `true` | round the sheet's sides up to powers of two |
| `-rig2d file` |  | also write a kiln rig2d skeleton file (.skeleton.yaml) of the parts in draw order, each on a bone from its centre, which kiln rig2d -in \<file> -skeleton reads |

## kiln rotsprite

Rotate pixel art by any angle with RotSprite, as Aseprite does, keeping its palette and hard edges, into one image or a sheet of direction frames with a JSON file of each frame's angle and rectangle.

```sh
kiln rotsprite [flags] <in.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | turn by degrees, counter-clockwise on screen; negative turns clockwise |
| `-angles angles` |  | write a sheet of frames at these angles instead: start:stop:step with the stop left out (0:360:22.5 is 16 directions), or a list such as 0,45,90 |
| `-columns int` |  | frames per row of the -angles sheet (default all in one row) |
| `-crop` |  | keep the image's own size, cutting off what turns beyond it, instead of growing the canvas to fit |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-meta file` |  | the -angles sheet's JSON file of each frame's angle and rectangle (default -o with .json) |
| `-o file` |  | output PNG file (default \<in>-rotsprite.png) |
| `-pivot x,y` |  | centre of rotation as x,y pixels from the top left corner of the image (default its centre, w/2,h/2) |
| `-tolerance int` |  | how far apart, per channel (0-255), two opaque colours may be and still match when the sprite is enlarged; 0 matches exactly |

## kiln colorcycle

Animate pixel art by cycling ranges of its palette, as GrafX2, Aseprite and Mark Ferrari's water and fire do, into a sprite sheet with its atlas JSON or a GIF, and with -runtime into index and palette textures and WGSL and Godot shaders that cycle on the GPU.

```sh
kiln colorcycle [flags] <image.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend` |  | move each range smoothly, mixing every colour between the two it lies between, as in Mark Ferrari's demos, instead of a whole index at a time |
| `-columns int` |  | frames per row of the sheet (default all in one row) |
| `-format format` | `kiln` | atlas JSON format: kiln, or texturepacker (JSON Hash with a frame tag, which NSGo Game's sprite.LoadAtlas and most engines read) |
| `-fps rate` | `12` | frame rate in frames per second (1-240) |
| `-frames frames` |  | write this many frames (default one loop: until every range is back at its start) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-frames frames` | `256` | the most frames a loop may take before it is cut short with a warning (up to 1024) |
| `-meta file` |  | the sheet's atlas JSON file (default -o with .json) |
| `-o file` |  | output file: a .png sprite sheet with its atlas JSON, or an animated .gif (default \<image>-colorcycle.png, or none with -runtime) |
| `-palette file` |  | map the image's colours to this palette file (.hex, .gpl, .pal or .png), as kiln sprite -pixel-art -palette does; needed for an image that is not indexed |
| `-range indices` |  | cycle the palette indices start:end\[:rate\[:dir\]\] at rate steps per second (default 10), dir fwd, rev or pingpong (default fwd); repeat for more ranges, which must not overlap |
| `-runtime directory` |  | also write to this directory the palette and index textures, an NSGo Game WGSL material and a Godot shader that cycle on the GPU, and a JSON file listing them |
| `-seconds seconds` |  | write this many seconds of frames at -fps instead of -frames |

## kiln pixellint

Lint pixel-art sprites for off-palette colours, orphan pixels, jaggies, doubles, mixels, anti-aliased edges and banding, with an overlay marking each and JUnit or SARIF reports for CI.

```sh
kiln pixellint [flags] <sprite.png|atlas.json|dir>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell WxH` |  | split each PNG into a grid of WxH pixel frames, leaving out clear ones (an atlas .json lists its frames itself) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-colors int` | `32` | without -palette, the most distinct colours a sprite may have; 0 for no limit |
| `-overlay file` |  | write a PNG file of the one input enlarged, each flagged pixel outlined in its rule's colour |
| `-palette file` |  | allowed colours: a palette file, .hex (one RRGGBB per line, as Lospec exports), GIMP .gpl, JASC .pal, or a .png of its colours |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-rules rules` | `all` | comma-separated rules to run: palette, orphans, jaggies, doubles, mixels, aa-edges, banding, or all |
| `-scale N` | `auto` | size N of one art pixel in image pixels, or auto to detect it from the run lengths |
| `-strict` |  | exit non-zero on warnings too, not only on errors |
| `-zoom factor` |  | -overlay enlargement factor (default the largest of 2 to 16 that keeps it within 512 pixels) |

## kiln jumpcheck

Prove which exits and pickups of a 2D platformer level the player reaches before playtesting, as jump-arc and reachability gizmos do in platformer level editors: a search over the level that steps NSGo Game's platformer controller with the game's config through walks, runs, jumps of every height, coyote time, air jumps, dashes, wall jumps and drops through one-way platforms, reporting unreachable targets, one-way traps and softlocks by tile, with an overlay of the reachable tiles and jump arcs and JUnit or SARIF reports for CI.

```sh
kiln jumpcheck [flags] <level.tmx|.tmj|.ldtk>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body WxH` |  | the player's collision box WxH in pixels (default three quarters of a tile wide and seven eighths tall) |
| `-budget N` | `20000000` | simulate at most N controller steps; past it, what the search did not reach is reported as a warning |
| `-controller file` |  | the game's platformer controller config file, version 1 YAML as NSGo Game's platformer.ParseConfig reads it (default NSGo Game's DefaultConfig) |
| `-exit-types names` | `exit,goal,finish,stairs` | comma-separated object names or types that are exits |
| `-exits x,y;x,y` |  | more exits to reach, as tiles x,y;x,y |
| `-hazard names` |  | comma-separated names that make tiles kill on touch, as -solid takes them (default hazard, hazards, spike, spikes and kill) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level name` |  | the LDtk project's level name to check (default the first) |
| `-oneway names` |  | comma-separated names that make tiles one-way platforms, as -solid takes them (default oneway, one-way, one\_way and platform, with NSGo Game's one-way flags) |
| `-overlay file` |  | write a PNG file of the level with the reachable tiles tinted, the jump arcs that first reached each place, traps, softlocks and each target marked |
| `-rate steps` | `60` | fixed steps a second the game steps its controller at, 1-1000 |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-solid names` |  | comma-separated names that make tiles solid: a tile or IntGrid layer, layer=value of an IntGrid layer, a tile class or LDtk enum tag, a true boolean tile property, or an object's name, type or layer (default solid, with the solid flags NSGo Game's loaders read) |
| `-start x,y` |  | the start tile x,y, columns from the left and rows from the top (default the first player, spawn or start object) |
| `-target-types names` | `pickup,coin,key,chest,gem,collectible,item` | comma-separated object names or types that are pickups to reach |
| `-targets x,y;x,y` |  | more pickups to reach, as tiles x,y;x,y |
| `-zoom tile` |  | -overlay pixels a tile (default the most from 2 to 16 that keeps it within 1024 pixels) |

## kiln spawnwaves

Write a starter enemy wave schedule for a tower defence, survivors-like or arena level as an NSGo Game spawn file (\*.spawn.yaml), as wave editors in tower defence kits do: spawn points at the map's entrances, door objects or open border, paths along its corridors from each entrance to the goal, waves that ramp up and unlock the enemies in turn with clear modes and rewards, and endless difficulty curves, then a headless run of NSGo Game's spawn director reporting spawns per wave and second, peak live enemies against maxLive and unused entrances, with a preview of the map.

```sh
kiln spawnwaves [flags] <level.tmx|.tmj|.ldtk>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count enemies` |  | enemies in the first wave (default the preset's: td 8, survivors 4, arena 6) |
| `-enemies names` | `grunt=3,runner=2,brute=1` | comma-separated enemy names, weakest first, each with an optional =weight; later waves unlock later enemies |
| `-entrance-types names` | `spawn,spawner,enemy_spawn,entrance,door,gate` | comma-separated object names or types that are entrances; with none on the map, each run of walkable border tiles is one |
| `-goal x,y` |  | the goal tile x,y, columns from the left and rows from the top (default the first goal object; td without one takes the walkable tile nearest the middle) |
| `-goal-types names` | `goal,base,core` | comma-separated object names or types that are the goal enemies walk to |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level name` |  | the LDtk project's level name to read (default the first) |
| `-lifetime seconds` | `8` | seconds an enemy off a path lives in the run |
| `-max-live int` |  | most enemies alive at once, the schedule's maxLive (default the preset's: td 60, survivors 200, arena 40) |
| `-o file` |  | the spawn schedule file to write (default the level's path with .spawn.yaml) |
| `-preset kind` | `td` | starter schedule kind: td (waves that wait for the last to clear and walk paths to the goal, then endless curves), survivors (a horde beyond the screen's edge from the start and timed elite waves) or arena (waves out of every door that wait for the room to clear, then endless curves) |
| `-preview file` |  | write a PNG file of the map with the entrances, the goal, each path and the run's spawns drawn |
| `-ramp float` | `-1` | share more enemies each wave than the one before, such as 0.25 (default the preset's) |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-seed seed` | `1` | random seed for the waves' enemy picks and the simulated director; the same input, flags and seed write the same bytes |
| `-sim-seconds seconds` | `300` | seconds of the headless run the report comes from |
| `-solid names` |  | comma-separated names that block enemies, as kiln jumpcheck -solid takes them (default solid, with the solid flags NSGo Game's loaders read) |
| `-speed tiles` | `2` | tiles a second enemies walk a path in the run; one dies on reaching its end |
| `-walkable names` |  | comma-separated names of the road enemies walk, as -solid takes them; when none is given and no tile matches path, road, lane or walkable, every tile that is not solid is walkable |
| `-waves waves` |  | how many waves (default the preset's: td 10, survivors 10, arena 8) |
| `-zoom tile` |  | -preview pixels a tile (default the most from 2 to 16 that keeps it within 1024 pixels) |

## kiln cues

Write an NSGo Game cue file (\*.cues.yaml) that maps gameplay events such as hit, pickup or death to presentation with no code, as Unreal's GameplayCue notifies and Unity's Feel feedbacks do: kiln emitter particles converted to NSGo Game's 2D emitter, kiln sfx sounds rendered beside their params, camera shakes, sprite flashes in kiln texspritetint's colours and animation states, from a \*.cuekit.yaml manifest or the action preset pack, with every flash run through kiln flashcheck's photosensitivity analysis, every shake held to a comfort limit on NSGo Game's own cue runner, and a contact sheet.

```sh
kiln cues [flags] [manifest.cuekit.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-shake units` | `12` | comfort limit: the largest camera offset in world units a shake may reach on NSGo Game's cue runner |
| `-max-shake-time duration` | `500ms` | comfort limit: the longest duration a shake may last |
| `-o file` |  | the cue file to write, with particles/ and sounds/ beside it (default the manifest's path with .cues.yaml, or \<preset>.cues.yaml) |
| `-preset pack` |  | preset pack to write without a manifest: action (hit, crit, heal, pickup, death and levelup) |
| `-preview file` |  | write a PNG file contact sheet: each cue's particles, flash and shake curve |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-root dir` |  | the game's asset root dir, which the cue file's paths are relative to and which must hold -o (default -o's directory) |

## kiln cropset

Draw a farming game's crop art as Stardew Valley-style crop sheets do: each crop's growth stages from seed and sprout through growing to ripe with its produce showing, a browned, drooping withered frame, and tilled, watered and untilled soil tiles, as pixel art or flat shapes in a 3/4 view, packed into a TexturePacker atlas sprite.LoadAtlas reads with frames \<crop>\_\<stage> and soil\_\<state>; with the crops as NSGo Game farming.CropKind values in a JSON data file and a Go file, one stage a frame up to ripe.

```sh
kiln cropset [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns row` |  | frames a row of the sheet (default one crop a row) |
| `-crops crops` | `wheat,carrot,tomato,corn,pumpkin,strawberry` | comma-separated built-in crops to draw, in order |
| `-days days` |  | watered days a stage takes, farming.CropKind.DaysPerStage, for every crop (default each crop's own) |
| `-growing stages` | `2` | growing stages between sprout and ripe, 1 to 6; each crop has this plus three farming stages (seed, sprout, ripe) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o dir` | `cropset` | dir to write the sheet cropset.png, its TexturePacker atlas cropset.json, the crop data crops.json and the Go file crops.go to |
| `-package package` | `crops` | Go package name of crops.go |
| `-scale times` | `1` | times each art pixel is enlarged, 1 to 8 |
| `-seed seed` | `1` | random seed of the leaves' jitter and the soil's speckles; the same flags and seed write the same bytes |
| `-size pixels` | `32` | frame side in art pixels, a multiple of 4 from 16 to 128 |
| `-style style` | `pixel` | drawing style: pixel (hard-edged, banded shading, dark outline, enlarged by -scale without smoothing) or flat (antialiased, smooth shading) |

## kiln uikit

Draw a game UI skin (buttons, panels, sliders, checkboxes, toggles, progress bars, scrollbars, tabs, tooltips and text fields in their states) as 9-slice sprites in one atlas, with Godot, Unity, Unreal and NSGo Game theme files.

```sh
kiln uikit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engine files` | `godot,unity,unreal,nsgo` | comma-separated engine files to write: godot (Theme .tres), unity (sprite .meta), unreal (Slate brushes and import script), nsgo (theme and nine-slice images); empty for none |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | file name of the atlas and theme files (default: the style) |
| `-out-dir directory` | `out/uikit` | output directory |
| `-palette colours` |  | colours for the roles accent, surface, text, trim, in that order: comma-separated #RRGGBB, or a .hex or .png palette file; roles left out take the style's |
| `-scale scales` | `1` | comma-separated pixel scales from 1 to 8, an atlas each, such as 1,2 |
| `-states states` |  | comma-separated states (default all): normal, hover, pressed, disabled, focused; a part with no states, such as a panel, is always drawn |
| `-style style` | `flat` | visual style: flat, bevel, fantasy, scifi |
| `-unity-root folder` |  | -unitypackage: project folder the atlases go in (default Assets/Kiln/\<name>) |
| `-unitypackage file` |  | -engine unity: also pack the atlases with their sprite .meta into this .unitypackage file |
| `-widgets widgets` |  | comma-separated widgets (default all): button, panel, slider, checkbox, toggle, progress, scrollbar, tab, tooltip, textfield |

## kiln prompts

Draw keyboard, mouse and gamepad input prompt glyphs in one style (flat, outline or 3d) into a packed atlas PNG with a JSON file of each sprite's rectangle and an NSGo Game glyph set naming them by input token.

```sh
kiln prompts [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg colour` | `2b303b` | key and button colour, #rrggbb or #rrggbbaa |
| `-devices groups` | `keyboard,mouse,gamepad` | device groups to draw: keyboard, mouse, gamepad |
| `-fg colour` | `f5f6f8` | glyph and label colour, #rrggbb or #rrggbbaa |
| `-font file` |  | TrueType or OpenType file for the labels (default Go Bold) |
| `-glyphs file` |  | NSGo Game glyph-set YAML file (default -o with .glyphs.yaml) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-meta file` |  | JSON file of every sprite's rectangle (default -o with .json) |
| `-o file` | `prompts.png` | atlas PNG file |
| `-outline colour` |  | border colour (default the glyph colour for outline, a darker -bg otherwise) |
| `-pressed` |  | add a pressed variant of every sprite, named \<name>\_pressed |
| `-size pixels` | `64` | height of a key or button in pixels (12-256); wide keys, bumpers and triggers scale with it |
| `-split dir` |  | also write every sprite as its own PNG into this dir |
| `-style style` | `flat` | style: flat, outline, 3d (3d adds a bevel and a shadow) |
| `-tokens tokens` |  | keep only these input tokens or sprite names, such as space,KeyW,left,south,gamepad\_xbox\_a |

## kiln touchkit

Draw a mobile game's on-screen touch controls, as Unity's On-Screen Stick and Button, Godot's TouchScreenButton and Unreal's Touch Interface give them: stick bases and knobs, d-pads, action buttons with letters or icons and a pause button, idle and pressed, packed into one atlas per scale, with the NSGo Game touch layout (\*.touch.yaml) that places them, checked by placing it with NSGo Game's TouchControls for touch targets under 44 points, overlapping controls and controls outside the safe area, and a preview of the screen.

```sh
kiln touchkit [flags] [layout.touch.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent colour` | `#3fa9f5` | pressed colour, #rrggbb or #rrggbbaa |
| `-bg colour` | `#1b1f27` | body colour, #rrggbb or #rrggbbaa |
| `-controls controls` |  | comma-separated controls instead of -preset, each stick, dpad, button or pause with :id and, on a button, =glyph (one to three letters or an icon: arrowUp, arrowDown, arrowLeft, arrowRight, pause, attack, dash, fire, shield, interact), such as stick:move,button:jump=A,button:fire=fire,pause |
| `-fg colour` | `#f5f6f8` | glyph and rim colour, #rrggbb or #rrggbbaa |
| `-idle-after duration` | `4s` | how long the controls stay opaque after the last touch before fading, the layout's idleAfter; 0 never fades them |
| `-idle-alpha opacity` | `0.35` | opacity from 0 to 1 the idle controls fade to, the layout's idleAlpha |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-scale float` | `1.5` | most the layout grows on a screen larger than -reference, such as a tablet's, the layout's maxScale; 0 leaves it uncapped |
| `-mirrored` |  | write the layout mirrored, every control swapped between left and right, for left-handed play |
| `-name name` |  | base name of the files (default the preset, or the layout's name) |
| `-out-dir directory` | `touchkit` | directory to write the layout, atlases and preview into |
| `-preset layout` | `action` | starter layout: twin-stick (a move stick and an aim stick), platformer (a d-pad, jump and attack) or action (a move stick and four lettered buttons) |
| `-preview-scale pixels` | `2` | preview pixels a point, from 1 to 4 |
| `-reference WxH` | `844x390` | reference screen WxH in points that the layout's sizes and offsets are written for, a landscape phone's by default |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-safe insets` | `47,0,47,21` | safe-area insets in points, one for every edge or left,top,right,bottom, that the controls are checked inside on the reference screen (default a notched phone's in landscape) |
| `-scale scales` | `1,2,3` | comma-separated atlas scales, pixels a point, from 1 to 4 |
| `-screen WxH` |  | preview screen WxH in points, placed as NSGo Game places the layout on it (default -reference) |
| `-style style` | `glass` | style: glass, solid, outline |

## kiln cursor

Make a PC game's mouse cursor set at several scales with hotspots, from built-in arrow, hand, grab, crosshair, attack, text, busy and resize shapes in one style, a PNG or a rendered model: PNGs with a JSON sidecar, Windows .cur and animated .ani files and an NSGo Go file of core.CustomCursor values.

```sh
kiln cursor [flags] [image.png | file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg colour` | `ffffff` | body colour, #rrggbb or #rrggbbaa |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-fg colour` | `16181d` | detail colour, #rrggbb or #rrggbbaa |
| `-fov degrees` | `35` | model camera vertical field of view in degrees (10-90) |
| `-frames frames` | `8` | frames of the animated busy cursor (2-32) |
| `-go-package name` |  | package name of the NSGo Go file (default from the output directory) |
| `-hotspot x,y` |  | hotspot x,y in pixels at 1x (default the shape's point, such as the arrow tip or the crosshair centre, and 0,0 for an image or model); needs a single cursor |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name name` |  | cursor name for an image or model (default the file name) |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o directory` |  | output directory (default out/cursors, or out/\<name>-cursor for an image or model) |
| `-outline colour` |  | border colour, also a model's silhouette outline (default -fg) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pitch degrees` | `20` | model camera elevation angle in degrees (-89 to 89) |
| `-preview sheet` |  | also write a PNG contact sheet of every cursor at every scale with its hotspot marked |
| `-rate jiffies` | `6` | time each busy frame shows, in jiffies of 1/60 s (1-600) |
| `-render-size pixels` | `256` | edge in pixels of a model's square render, scaled down to every scale (64-1024) |
| `-roll degrees` |  | model camera roll angle in degrees around the view axis |
| `-scales scales` | `1,2,3` | comma-separated rising integer scales, 1 among them, each at most 256 pixels |
| `-shapes cursors` |  | comma-separated built-in cursors to draw (default all): arrow, pointer, grab, grabbing, crosshair, attack, interact, text, busy, forbidden, resize-ew, resize-ns, resize-nwse, resize-nesw, move |
| `-size pixels` | `32` | cursor edge at 1x in pixels (16-128) |
| `-studio-preset preset` | `product` | model studio lighting preset: product, 3-point, rembrandt, rim, outdoor, dramatic or flat |
| `-style style` | `flat` | built-in cursor style: flat, outline, 3d (3d adds a bevel and a shadow; for a model it adds a drop shadow) |
| `-target id` |  | optional object id (and descendants) of a model to frame instead of the whole scene |
| `-yaw degrees` | `35` | model camera azimuth angle in degrees around world Y |

## kiln cardface

Draw a card game's faces from its NSGo Game card set through a \*.cardface.yaml layout: a frame coloured by a field, art from images or rendered models, a title, cost and stat badges and rules text that wraps and shrinks to fit, and a card back, as PNGs named by card id, with an optional packed atlas and print sheets with bleed and crop marks.

```sh
kiln cardface [flags] <cards.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas` |  | also pack every face and the back into atlas.png with metadata naming each card id's rectangle |
| `-atlas-format format` | `json` | atlas metadata format: json, phaser, godot, unity, libgdx, spine, starling, cocos2d, nsgo |
| `-atlas-max-size pixels` | `4096` | largest atlas width and height in pixels |
| `-bleed length` | `3mm` | print bleed length beyond the trim, mm, cm, in or pt |
| `-cards ids` |  | comma-separated card ids to draw (default every card) |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-dpi resolution` | `300` | print sheet resolution, recorded in each PNG |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout file` |  | card layout file (\*.cardface.yaml; default the built-in layout, see -spec) |
| `-locale locale` |  | locale of the string tables (default the layout's, else the tables' first) |
| `-o directory` |  | output directory for \<id>.png per card and back.png (default out/\<deck>-cards) |
| `-paper paper` | `a4` | print paper: a3, a4, letter |
| `-print` |  | also write print-\<n>.png pages of faces with bleed and crop marks, and print-back-\<n>.png pages mirrored for long-edge duplex |
| `-spec` |  | print the \*.cardface.yaml language reference and exit |
| `-strings file` |  | string table file (.csv, .po, .xlf) translating card names, after the layout's; repeatable |

## kiln portrait

Draw a rigged character's expression portraits, neutral, smile, angry, sad, surprised and blink or your own morph weights and head and eye turns, all through one camera framed on the head, bust or whole model, into a packed atlas with its JSON sidecar, an NSGo Game visual novel cast file and a contact sheet; a \*.portrait.yaml puts several characters in one atlas and cast.

```sh
kiln portrait [flags] <model.glb | scene.yaml | file.sculpt.yaml | file.assembly.yaml | cast.portrait.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bg #rrggbb` |  | fill the background with this #rrggbb instead of leaving it transparent |
| `-color colour` |  | cast name plate CSS colour, such as #e06c75 |
| `-default expression` |  | cast default expression (default the first) |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-expressions presets` |  | comma-separated expression presets (neutral, smile, angry, sad, surprised, blink, relaxed, wink; default neutral,smile,angry,sad,surprised,blink), or a \*.portrait.yaml whose expressions set morph weights and head and eye turns |
| `-fov degrees` | `30` | vertical field of view in degrees (10-90) |
| `-framing string` | `bust` | what the camera holds, measured from the rig's Head joint and the vertices it carries: bust, head, full |
| `-head-bone name` | `Head` | name of the head joint |
| `-id id` |  | cast id of the character, which names its frames \<id>/\<expression> (default the file name) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-name text` |  | cast name plate text (default the id) |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o directory` |  | output directory of portraits.png, portraits.json (TexturePacker JSON hash, which sprite.LoadAtlas reads) and cast.yaml (default out/\<id>-portrait, or out/\<name>-portraits for a \*.portrait.yaml) |
| `-outline pixels` |  | silhouette ink outline thickness in pixels (0-32) |
| `-outline-color #rrggbb` | `#000000` | hex #rrggbb outline colour |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pitch degrees` |  | camera elevation in degrees (-89 to 89) |
| `-preview sheet` |  | also write a PNG contact sheet of every expression labelled with its frame name |
| `-shadow` |  | add kiln icon's soft offset drop shadow behind the character |
| `-size pixels` | `256` | square portrait edge in pixels (32-2048) |
| `-slot slot` |  | cast stage slot the portrait enters: left, center or right |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio-preset preset` | `3-point` | studio lighting preset every portrait shares: product, 3-point, rembrandt, rim, outdoor, dramatic or flat |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-toon` |  | cel-shade with the anime look of kiln views -shading anime instead of lit shading |
| `-yaw degrees` |  | camera azimuth in degrees around world Y, 0 facing a character that faces +Z |

## kiln tilemap

Lay out a 2D tile map (BSP dungeon, cave, ASCII map or wave function collapse) with a kiln tileset's blob or Wang autotile rules on an orthogonal, isometric, staggered or hexagonal grid, with collision shapes and light occluders, as a Tiled map, an LDtk project, a Godot 4 scene and an NSGo Game scene, with an NSGo Game navmesh shrunk by an agent radius.

```sh
kiln tilemap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chest-item id` |  | the item id a chest's -events map event gives once; required when the map has a chest |
| `-chunks N` |  | split an orthogonal map into chunks of N tiles a side, a power of two from 2 to 256, for NSGo Game's tilemap chunk streaming, as Tiled's infinite maps and .world files and LDtk's multi-level worlds split a large map: the scene (-o) keeps its collision and decor layers and leaves its tiles to \<scene>.chunks/\<layer>/chunk\_\<x>\_\<y>.yaml, one DirChunkStore of NSGo Game's chunk YAML per tile layer, and the Tiled map (-tmx) becomes a .world of the same name placing \<map>.chunks/\<map>\_\<x>\_\<y> per chunk and \<map>\_objects with the object groups whole; the last chunks of a map they do not divide overhang it with empty cells (the scene's) or are cut at its edge (Tiled's), and chunks without a tile are left out, since the stream loads a missing chunk empty; the LDtk project, Godot scene and navmesh stay whole |
| `-events` |  | make the -o scene's chests, stairs and doors NSGo Game map events (map\_event components) in place of plain decor points: a chest an action page giving -chest-item and setting its self switch opened, then an action page once it is on; stairs a touch page transferring the player to -stairs-to; a door a touch page setting its self switch open, then a touch page once it is on; needs the decor layer |
| `-flip` |  | also place every tile flipped and turned wherever that fits, for variety or to fill in a tileset that draws only some neighbourhoods; lit tiles then show their light from other sides, and iso and hex tiles only mirror left to right |
| `-gen plan` |  | terrain plan: bsp (rooms and corridors, as kiln dungeon), cave (kiln cave cut at walking height), ascii (-map) or wfc (wave function collapse over the neighbourhoods the tileset draws, so every ground cell has a tile; up to 65536 cells); default bsp, or ascii with -map |
| `-godot file` |  | write a Godot 4.3+ scene file (.tscn) of TileMapLayer nodes, a StaticBody2D of collision shapes and Marker2D decor |
| `-godot-tileset file` |  | the Godot TileSet file (.tres) kiln tileset -godot wrote for the sheet (default: the tileset file with .tres, when it exists); a map that is not orthogonal, or has -occluders, instead gets a TileSet of its own grid written beside the scene, with the scene's name and .tres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers layers` | `ground,decor` | comma-separated layers: ground (tiles on the open cells), walls (tiles on the solid cells) and decor (the plan's markers) |
| `-ldtk file` |  | write an LDtk project file (.ldtk) of one level: a Tiles layer per tile layer, a collision IntGrid layer marking the solid cells (on half tiles for a wang-corner tileset) in place of the collision shapes, and a decor Entities layer of the markers, naming the sheet by path from the project; orthogonal maps of square tiles without -flip only, since LDtk has no other grids and does not turn tiles, and without occluders, since it has no polygons |
| `-ldtk-rules` |  | write -ldtk's tile layers as LDtk auto-layers of the collision IntGrid layer, each with a rule group of one rule per neighbourhood the tileset draws, so painting walls on the IntGrid in LDtk retiles the map, and with the tiles the rules place baked in, so LDtk shows the map at once and NSGo Game, which reads only baked tiles, draws it; open cells are the IntGrid's empty ones, and a cell past the level's edge counts as the terrain beside it, as kiln tilemap tiles the edge; blob and wang-edge tilesets only, since a wang-corner tileset's terrain is at its tiles' corners |
| `-map file` |  | ASCII map file in kiln dungeon's characters for -gen ascii: # wall, . floor, space void, and D door, P pillar (solid), S stairs, C chest, L light and @ player, which also mark the decor layer |
| `-nav` |  | add a NavigationRegion2D over the open cells to the Godot scene |
| `-nav-radius pixels` |  | agent radius in pixels (0-4096) -navmesh keeps paths from the walls and the map's edge |
| `-navmesh file` |  | bake a 2D navigation mesh of the open cells into an NSGo Game navmesh file (.yaml, as navbake.Parse reads), as Godot's NavigationPolygon bake does: shrunk by -nav-radius and cut into convex polygons, the door markers' cells tagged with area door and flags walk and door; on every grid |
| `-navmesh-preview file` |  | write a PNG file of the map's cells with the -navmesh polygons and the longest path from the player start (or the first polygon) drawn over them |
| `-o file` |  | write an NSGo Game scene file (.scene.yaml) and its version 2 YAML tileset beside it (.tileset.yaml), orthogonal maps only: the tileset carries each tile's collision polygons traced from the sheet's alpha on physics layer collision, a terrain NSGo Game's ApplyAutotile places as kiln does (blob and wang-edge tilesets), navigation polygons on layer walk when the map has no walls layer, and the surface custom data; the scene adds an occluder2d of shape tilemap over the walls layer and a light2d per light marker; default out/tilemap.scene.yaml when no other output is named, or out/tilemap.tmx for another grid |
| `-occluders` |  | give every walls tile a light occluder, the outline of its opaque pixels as kiln spritephysics traces it: an OccluderPolygon2D on the Godot TileSet's occlusion layer (the ground layer casting none) and an "occluders" object group of polygons in the Tiled map; needs the walls layer |
| `-one-way` |  | make the -o tileset's ledge tiles, one tile thick with the terrain on neither their north nor south side, one-way platforms for a side-view game; blob and wang-edge tilesets |
| `-orientation grid` |  | map grid: orthogonal (square tiles), isometric or staggered (iso tiles) or hexagonal (hex tiles), in Tiled's terms; default the one the tileset's tiles fit, isometric for iso tiles. A staggered or hexagonal map's plan cell is the map cell of the same column and row |
| `-rooms N` | `6` | N rooms of a bsp plan, 1-64 |
| `-rules file` |  | write the adjacency -gen wfc lays out by as an NSGo Game WFC rule set file (.yaml, as procgen.ParseRules reads), so a game lays out new ground layers of the tileset with procgen.WFC, each cell of its grid one cell of the layer: a tile per tile that fits a neighbourhood (flipped and turned ones too with -flip), named as the -o scene's tile layer rows place it (local ID and flips h, v, d), and . for an empty cell, every other tile walkable, tiles of one neighbourhood sharing its weight; with any -gen, orthogonal maps only, since NSGo Game's rules pair cells left and right or up and down, and without -gen wfc's solid border, which procgen.WFC does not pin |
| `-seed seed` | `1` | random seed for the plan and for picking among tiles that fit a cell equally well |
| `-size WxH` | `48x32` | map WxH in tiles, up to 1024 a side (bsp up to 128, less one for wang-corner tilesets); -gen ascii takes the map's size |
| `-stagger-axis axis` |  | axis a staggered or hexagonal map shifts: y shifts every other row sideways, x every other column down (default y, or the axis the hexagons need: y for pointy tops, x for flat) |
| `-stagger-index odd` | `odd` | which rows or columns a staggered or hexagonal map shifts: odd or even |
| `-stairs-to scene[@x,y]` |  | where the stairs' -events map event transfers the player, scene\[@x,y\]: a scene path, optionally with the tile cell (column and row from the top left) the player lands on, or @x,y alone for a cell on the same map; required when the map has stairs |
| `-style style` | `tunnel` | cave style of a cave plan: tunnel, cavern, mineshaft, lava-tube, ice-grotto |
| `-tileset file` |  | the tileset file: the .json kiln tileset writes beside its sheet (top-down or -view iso), a Tiled .tsx with a wangset (kiln tileset -tiled), or .json metadata of layout hex whose tiles' masks name the sides, clockwise from north-east ("hex": "pointy") or north ("flat"), that border the terrain |
| `-tmx file` |  | write a Tiled map file of the map's orientation with tile layers and collision, occluder and decor object groups, as XML (.tmx) or, named .tmj or .json, Tiled's JSON map format; it names a .tsx tileset, else embeds the sheet. A scene's tilemap.source reads .tmx and .tmj |

## kiln tilemap3d

Turn a Tiled (.tmx, .tmj) or LDtk (.ldtk) tile map into a 3D level: extruded textured blocks, ramps, cross and billboard sprites and modular kit pieces by a \*.tilemap3d.yaml mapping, merged into chunked .glb models with box or mesh colliders and the map's objects as scene nodes, written as an NSGo Game scene, its kit pieces optionally as an NSGo Game grid map.

```sh
kiln tilemap3d [flags] <map.tmx | map.tmj | map.ldtk>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-format format` | `scene` | the format kit pieces are placed in: scene (an object each) or gridmap (one NSGo Game grid map, \<name>\_chunks/kit.gridmap.yaml, of cells and boxes at the 24 orientations, naming the kit.meshlib.glb mesh library beside it) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level identifier` |  | LDtk level identifier to build, overriding the mapping file's level (default the first) |
| `-mapping file` |  | the file (\*.tilemap3d.yaml, see kiln spec tilemap3d) mapping layers, tiles and objects to 3D content (default \<map>.tilemap3d.yaml beside the map) |
| `-o file` |  | output scene file (\*.scene.yaml); its models and textures go in \<name>\_chunks/ beside it (required) |

## kiln skill

Print the agent skill (SKILL.md) that teaches the Kiln workflow end to end: author or import, check, review, match concept pictures, bake, rig, animate, export and present.

```sh
kiln skill
```

No flags.

## kiln airport

Generate procedural airport terminal, hangar, and airfield prop assets.

```sh
kiln airport [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with airfield lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `intl-modern` | architectural and lighting style: intl-modern, regional-retro, military-airbase, night-tarmac |
| `-type preset` | `control-tower` | airport or airfield prop preset: control-tower, baggage-carousel, check-in-desk, boarding-gate, radar-dish, runway-lights, hangar-bay, terminal-concourse |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln alchemist

Generate procedural fantasy alchemist workshop, apothecary and potion-lab props.

```sh
kiln alchemist [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with atmospheric arcane workshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `arcane-emerald` | alchemist style: arcane-emerald, crimson-elixir, amber-apothecary, shadow-occult |
| `-type preset` | `alembic-table` | alchemist preset: alembic-table, potion-shelf, herb-rack, mortar-pedestal, crystal-crucible, grimoire-desk, elixir-barrel, alchemist-study |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln animadd

Extract an additive animation delta clip or layer one onto a base clip.

```sh
kiln animadd [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-clip name` |  | additive delta clip name to layer in apply mode |
| `-base-clip name` |  | target clip in extract mode or base locomotion clip name in apply mode (defaults to animation 0) |
| `-fps rate` | `30` | uniform sample rate in frames per second for the baked output clip |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask-prefix prefixes` |  | comma-separated bone/node name prefixes that receive the additive layer in apply mode |
| `-mode mode` | `extract` | additive mode: extract or apply |
| `-name name` |  | output clip name (defaults to \<base>\_additive or \<base>\_plus\_\<add>) |
| `-o file` |  | output file (.glb), required |
| `-ref-clip name` |  | reference pose clip name in extract mode (defaults to -base-clip at -ref-time) |
| `-ref-time seconds` |  | reference pose sample time in seconds within -ref-clip (extract mode) |
| `-replace` |  | replace an existing animation clip with the same output name if present |
| `-weight weight` | `1` | additive layer weight in 0..2 (apply mode) |

## kiln animaudit

Inspect animation clips, keyframe budgets, constant tracks, quaternion health, loop seams, and bone coverage in a .glb.

```sh
kiln animaudit [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-check-loop` |  | warn when start/end loop seam exceeds 0.01 m or 2.0 deg |
| `-clip name` |  | target animation clip name to audit (default all clips) |
| `-constant-tol tolerance` | `1e-05` | value tolerance for detecting constant/redundant channels |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-keys threshold` | `1000` | per-channel keyframe budget threshold before warning |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-strict` |  | exit non-zero when the audit fails (for CI gating) |

## kiln animblend

Blend two animation clips via smooth crossfade transition or masked pose-layer mix.

```sh
kiln animblend [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-sec seconds` | `0.3` | crossfade overlap duration in seconds (crossfade mode) |
| `-clip-a name` |  | first animation clip name (defaults to animation 0) |
| `-clip-b name` |  | second animation clip name (defaults to animation 1) |
| `-fps rate` | `30` | uniform sample rate in frames per second for the baked output clip |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask-prefix prefixes` |  | comma-separated bone/node name prefixes that receive clip B in mix mode (non-matching nodes keep 100% clip A) |
| `-mode mode` | `crossfade` | blend mode: crossfade or mix |
| `-name name` |  | output clip name (defaults to \<clipA>\_to\_\<clipB> for crossfade or \<clipA>\_mix\_\<clipB> for mix) |
| `-o file` |  | output file (.glb), required |
| `-replace` |  | replace an existing animation clip with the same output name if present |
| `-weight weight` | `0.5` | clip B blend weight in 0..1 (mix mode) |

## kiln animloop

Close animation loop seams smoothly across a tail blend window and optionally repeat cycles.

```sh
kiln animloop [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend-pct fraction` | `0.2` | tail blend window fraction of clip duration in \[0.05, 0.5\] |
| `-check` |  | audit loop seam error without writing an output .glb |
| `-clip name` |  | target animation clip name (default first clip) |
| `-cycles cycles` | `1` | number of seamless loop cycles to emit (>= 1) |
| `-fps rate` |  | optional uniform resample rate in frames per second (0 keeps original keyframes) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required unless -check is set |

## kiln animphase

Cyclically phase-shift a looping animation clip or generate staggered-phase crowd variants in a .glb.

```sh
kiln animphase [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name (default the first clip) |
| `-fps rate` | `30` | resampling frame rate in frames per second for cyclic evaluation (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-phase shift` |  | normalized cyclic phase shift in \[0, 1) wrapped modulo 1 (excludes -shift-sec) |
| `-shift-sec seconds` |  | cyclic phase shift in seconds wrapped modulo clip duration (excludes -phase) |
| `-variants N` |  | append N (>= 2) evenly staggered-phase variant clips named \<clip>\_p0..\<clip>\_p(N-1) |

## kiln animresamp

Resample glTF animation clips to a uniform frame rate and simplify keyframes with error-bounded RDP decimation.

```sh
kiln animresamp [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name to resample (default all clips) |
| `-fps Hz` |  | uniform resample frame rate in Hz (> 0 resamples at 1/fps keeping exact first and last timestamps; 0 keeps original timestamps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-pos-tol meters` | `0.001` | maximum translation error in meters for curve simplification |
| `-rot-tol-deg degrees` | `0.25` | maximum rotation error in degrees for curve simplification |
| `-scale-tol delta` | `0.001` | maximum scale error delta for curve simplification |
| `-simplify` | `true` | apply error-bounded Ramer-Douglas-Peucker curve simplification after optional resampling |
| `-weight-tol delta` | `0.002` | maximum morph weight error delta for curve simplification |

## kiln animspeed

Retime, speed-scale, reverse, zero-start, and lock root translation on animation clips in a .glb.

```sh
kiln animspeed [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name to process (default all clips) |
| `-duration seconds` |  | exact target clip duration in seconds (> 0; excludes non-1.0 -speed) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-root-xz` |  | lock root node X and Z translation across all keyframes to its first keyframe |
| `-lock-root-y` |  | lock root node Y translation across all keyframes to its first keyframe |
| `-o file` |  | output file (.glb), required |
| `-reverse` |  | reverse keyframe order and mirror timestamps |
| `-root name` |  | explicit root node name for root translation locking (default auto-detect skin root joint or top-most animated translation node) |
| `-speed multiplier` | `1` | playback speed multiplier (> 0; 2.0 halves duration, 0.5 doubles duration; excludes -duration) |
| `-zero-start` | `true` | shift the earliest timestamp of each processed clip to 0.0 |

## kiln animsplit

Split a monolithic glTF animation timeline into multiple named clips with exact boundary interpolation.

```sh
kiln animsplit [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | source animation clip name to split (default the first clip) |
| `-fps Hz` | `30` | frame rate in Hz used to convert -frames ranges to seconds |
| `-frames name:start-end` |  | comma-separated name:start-end frame ranges converted using -fps (e.g. idle:0-36,walk:36-60); excludes -ranges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-source` |  | keep the original monolithic clip alongside the newly split clips |
| `-marker-names names` |  | comma-separated marker names (start) or clip names (pairs) -markers cuts at, each required; other events move with their clip (default every marker) |
| `-markers convention` |  | split at the source clip's markers (its clip events) by convention: start (each marker starts a clip named after it, running to the next marker or the end) or pairs (\<name>\_start and \<name>\_end bound clip \<name>, gaps skipped); excludes -ranges and -frames |
| `-o file` |  | output file (.glb), required |
| `-ranges name:start-end` |  | comma-separated name:start-end clip ranges in seconds (e.g. idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8); excludes -frames |
| `-zero-start` | `true` | shift each split clip's timestamps to start at 0.0 seconds |

## kiln animstrip

Strip animation tracks, filter clips, collapse constant channels, and normalize rotation quaternions in a .glb.

```sh
kiln animstrip [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-collapse-constant` | `true` | collapse channels whose keyframes stay within -constant-tol of key 0 to two endpoint keyframes |
| `-constant-tol epsilon` | `1e-05` | per-component tolerance epsilon for -collapse-constant |
| `-drop-clips names` |  | comma-separated blocklist of animation clip names to remove; excludes -keep-clips |
| `-drop-scale` |  | strip all scale channels from kept clips |
| `-drop-translation` |  | strip all translation channels from kept clips |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-clips names` |  | comma-separated allowlist of animation clip names to keep; excludes -drop-clips |
| `-normalize-quats` | `true` | normalize all rotation quaternion keyframes to unit length 1.0 |
| `-o file` |  | output file (.glb), required |

## kiln animtraj

Extract world-space bone trajectories, velocities, and ground-contact events from an animated .glb.

```sh
kiln animtraj [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name to evaluate (default first animation) |
| `-contact-height threshold` | `0.08` | Y threshold in meters at or below which a tracked node is considered in ground contact |
| `-contact-speed speed` | `0.35` | maximum linear speed in m/s for ground-contact detection |
| `-format format` | `json` | file export format used with -o (json or csv) |
| `-fps rate` | `30` | sampling rate in frames per second (1-240) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-nodes names` |  | comma-separated node names to track (default all animated or skin joint nodes) |
| `-o file` |  | optional output file path for trajectory export (.json or .csv) |

## kiln aquarium

Generate procedural aquarium, marine-lab, and underwater exhibit props (glass tunnel, coral tank, touch pool, jellyfish tank, dive bell, observation deck, filtration unit, and aquarium hall).

```sh
kiln aquarium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with oceanic gallery lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `deep-ocean` | aquarium material style: deep-ocean, tropical-reef, bioluminescent, brass-nautilus |
| `-type preset` | `glass-tunnel` | aquarium exhibit preset: glass-tunnel, coral-tank, touch-pool, jellyfish-tank, dive-bell, observation-deck, filtration-unit, aquarium-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln bakery

Generate procedural bakery and kitchen interior prop assets (brick ovens, prep counters, bread racks, cauldron hearths, spice shelves, butcher blocks, pastry cases and bakery vignettes).

```sh
kiln bakery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with warm hearth lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `rustic-stone` | material and finish style: rustic-stone, parisian-cafe, cottage-oak, modern-bistro |
| `-type preset` | `brick-oven` | bakery interior preset: brick-oven, prep-counter, bread-rack, cauldron-hearth, spice-shelf, butcher-block, pastry-case, bakery-interior |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln bathhouse

Generate procedural hot-spring onsen and traditional bathhouse props (steaming pools, bamboo fences, hinoki tubs, wash stations, lantern posts, stone basins, waterfall rocks and onsen courtyards).

```sh
kiln bathhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with thermal mist lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `hinoki-natural` | material and atmosphere style: hinoki-natural, snow-onsen, roman-marble, twilight-lantern |
| `-type preset` | `steaming-pool` | bathhouse preset: steaming-pool, bamboo-fence, hinoki-tub, wash-station, lantern-post, stone-basin, waterfall-rock, onsen-courtyard |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln bazaar

Generate procedural desert oasis bazaar, souk and caravan market props (spice stalls, carpet looms, brass lamp stands, caravan tents, oasis fountains, amphora clusters, tea lounges and grand bazaars).

```sh
kiln bazaar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with desert souk lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `marrakech-spice` | material and atmosphere style: marrakech-spice, persian-cobalt, silk-gold, twilight-souk |
| `-type preset` | `spice-stall` | bazaar preset: spice-stall, carpet-loom, brass-lamp-stand, caravan-tent, oasis-fountain, amphora-cluster, tea-lounge, grand-bazaar |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln bisect

Slice a mesh along an axis or arbitrary 3D plane, keeping inner, outer, or both halves with optional watertight cross-section capping.

```sh
kiln bisect [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fill` | `true` | cap newly created cross-section boundary loops on the cutting plane |
| `-gap distance` |  | separation distance in metres along the plane normal between halves when -keep both |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep side` | `inner` | kept side of the plane: inner (d \<= 0), outer (d >= 0), or both |
| `-normal nx,ny,nz` |  | arbitrary 3D nx,ny,nz cutting plane normal vector (normalized automatically) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-bisected.glb) |
| `-offset offset` |  | plane offset along the plane normal in metres (used when -point is unset and -ratio \< 0) |
| `-plane axis` | `y` | shorthand cutting plane normal axis: x, y, or z |
| `-point x,y,z` |  | arbitrary 3D x,y,z point on the cutting plane in metres |
| `-ratio [0..1]` | `-1` | normalized cut position in \[0..1\] along the mesh's projected bounds (\< 0 disables and uses -offset) |
| `-recalc-tangents` | `true` | recompute glTF tangents after slicing and capping |

## kiln bowling

Generate procedural retro bowling alley and lounge props (bowling lanes, pin racks, ball returns, scoring desks, shoe counters, neon lane signs, lounge sofas and complete bowling alleys).

```sh
kiln bowling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with retro neon alley lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `retro-70s` | material and lighting style: retro-70s, cosmic-neon, classic-wood, dive-alley |
| `-type preset` | `bowling-lane` | bowling prop preset: bowling-lane, pin-rack, ball-return, scoring-desk, shoe-counter, neon-lane-sign, lounge-sofa, bowling-alley |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln bunker

Generate procedural underground fallout bunker and military command vault prop assets (blast doors, airlock hatches, comms consoles, supply racks, diesel generators, bunk alcoves, vent scrubbers and command bunker vignettes).

```sh
kiln bunker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with underground vault and warning beacon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `coldwar-olive` | material and lighting style: coldwar-olive, vault-cobalt, concrete-rust, red-alert |
| `-type preset` | `blast-door` | underground bunker preset: blast-door, airlock-hatch, comms-console, supply-rack, generator-unit, bunk-alcove, vent-duct, command-bunker |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln canyon

Generate procedural red-rock canyon formations, mesas, hoodoos, arches and frontier props.

```sh
kiln canyon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with desert canyon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `sedona-red` | rock strata and lighting style: sedona-red, utah-ochre, mars-rust, moonlit-slate |
| `-type preset` | `mesa-butte` | canyon or frontier prop preset: mesa-butte, hoodoo-spire, canyon-arch, slot-wall, dry-gulch, water-tower, mine-trestle, canyon-diorama |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln cap

Fill open mesh holes and cap boundary edge loops into watertight solids (Blender Fill Holes).

```sh
kiln cap [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-edges N` |  | fill only boundary loops with at most N edges (0 = unlimited) |
| `-mode string` | `earclip` | cap triangulation mode: earclip (Newell-plane ear-clipping, handles concave loops) or fan (centroid triangle fan) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-capped.glb) |
| `-recalc-tangents` |  | regenerate glTF tangents on parts after capping |

## kiln carnival

Generate procedural carnival carousels, ferris wheels, ticket booths, game tents, prize wheels, popcorn carts, string lights and fairground plazas.

```sh
kiln carnival [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with fairground dusk, summer, neon or haunted lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `classic-red` | material style: classic-red, pastel-summer, neon-night, haunted-faded |
| `-type preset` | `carousel` | carnival preset: carousel, ferris-wheel, ticket-booth, game-tent, prize-wheel, popcorn-cart, string-lights, fairground-plaza |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln casino

Generate procedural casino roulette tables, blackjack tables, slot machines, poker tables, chip cages, neon arches, bar stool sets and casino floors.

```sh
kiln casino [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with casino lounge lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `vegas-gold` | material and lighting style: vegas-gold, monte-carlo, cyber-neon, vintage-noir |
| `-type preset` | `roulette-table` | casino prop preset: roulette-table, blackjack-table, slot-machine, poker-table, chip-cage, neon-arch, bar-stool-set, casino-floor |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln castle

Generate procedural castle throne room and banquet hall interior props (royal thrones, banquet tables, heraldic banners, iron chandeliers, armor stands, great hearths, war tables and throne halls).

```sh
kiln castle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with torchlit hall lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `royal-crimson` | castle material style: royal-crimson, obsidian-dark, golden-sun, frost-citadel |
| `-type preset` | `royal-throne` | castle interior preset: royal-throne, banquet-table, heraldic-banner, iron-chandelier, armor-stand, great-hearth, war-table, throne-hall |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln circus

Generate procedural vintage big-top circus tents, arena rings, trapeze rigs, cannon props, performer wagons, pedestals, spotlights and circus grounds.

```sh
kiln circus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with carnival arena lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `vintage-scarlet` | visual style: vintage-scarlet, royal-gold, midnight-troupe, faded-creepy |
| `-type preset` | `big-top-tent` | circus preset: big-top-tent, circus-ring, trapeze-rig, cannon-prop, wagon-caravan, performer-pedestal, spotlight-stand, circus-ground |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln clinic

Generate procedural hospital beds, IV stands, vital monitors, medicine cabinets, operating lamps, exam tables, wheelchairs and med-bay vignettes.

```sh
kiln clinic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with clinical lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `sterile-white` | clinic material style: sterile-white, vintage-ward, scifi-medbay, abandoned-clinic |
| `-type preset` | `hospital-bed` | hospital/clinic prop preset: hospital-bed, iv-stand, vital-monitor, med-cabinet, operating-lamp, exam-table, wheelchair, med-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln collider

Fit lightweight game-engine physics collider primitives (aabb, obb, sphere, capsule, multi-box) to a mesh.

```sh
kiln collider [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-json-out .json` |  | optional engine-ready collider descriptor .json output file |
| `-margin metres` |  | outward inflation margin in metres (>= 0) |
| `-max-boxes N` | `8` | maximum number of boxes N for multi-box decomposition (>= 1) |
| `-o .glb` |  | optional visual collider preview .glb output file |
| `-segments segments` | `16` | radial tessellation segments for sphere and capsule preview meshes (>= 4) |
| `-shape shape` | `aabb` | collider shape: aabb, obb, sphere, capsule, multi-box |

## kiln dilate

Extend UV island colors into empty margins (Blender bake padding and alpha bleed).

```sh
kiln dilate [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold 0..254` |  | alpha threshold 0..254 for alpha mode (pixels with A > threshold are foreground) |
| `-bg color` | `#000000` | background gutter hex color (#RRGGBB) for color mode |
| `-bg-tolerance tolerance` | `8` | RGB distance tolerance from -bg for color mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-alpha` | `true` | preserve original background alpha on dilated pixels (defaults to true in alpha mode, false in color and mask modes) |
| `-margin pixels` | `16` | dilation margin in pixels (0 fills the entire image) |
| `-mask file` |  | foreground mask PNG file for mask mode (luminance > 0.5 is foreground) |
| `-method method` | `diffusion` | color propagation method: diffusion (8-neighbor weighted) or nearest (Jump Flooding Voronoi) |
| `-mode mode` | `alpha` | foreground detection mode: alpha, color or mask |
| `-o file` |  | output PNG file (required) |
| `-wrap` |  | wrap coordinates toroidally across texture edges for seamless tiling |

## kiln diner

Generate procedural 1950s retro diner, cafe and roadside eatery props (booths, chrome counters, jukeboxes, neon signs, milkshake bars, menu boards, patio tables and retro diners).

```sh
kiln diner [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with retro diner neon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `cherry-50s` | material style: cherry-50s, mint-pastel, neon-midnight, wasteland-rust |
| `-type preset` | `diner-booth` | retro diner preset: diner-booth, chrome-counter, jukebox, neon-sign, milkshake-bar, menu-board, patio-table, retro-diner |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln factory

Generate procedural assembly-line factory props: conveyor belts, 6-axis robot arms, stamping presses, pallet jacks, overhead gantries, safety barriers, control booths and assembly lines.

```sh
kiln factory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with industrial high-bay lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `safety-yellow` | visual style: safety-yellow, robotics-orange, cleanroom-white, rust-foundry |
| `-type preset` | `conveyor-belt` | factory preset: conveyor-belt, robot-arm, stamping-press, pallet-jack, overhead-gantry, safety-barrier, control-booth, assembly-line |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln firestation

Generate procedural fire station, emergency and rescue prop assets (fire hydrants, hose reels, alarm boxes, fire pole bays, gear lockers, rescue racks, dispatch consoles and firehouse bay vignettes).

```sh
kiln firestation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with firehouse lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `classic-red` | firehouse architectural style: classic-red, brick-heritage, modern-steel, night-alert |
| `-type preset` | `fire-hydrant` | fire station prop preset: fire-hydrant, hose-reel, alarm-box, fire-pole-bay, gear-locker, rescue-rack, dispatch-console, firehouse-bay |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln fitscale

Calibrate real-world scale, bounding-box fit, axis orientation, grounding and centering of a GLB asset.

```sh
kiln fitscale [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-xz` | `true` | translate X and Z so centerX and centerZ equal 0 |
| `-center-y` |  | translate Y so centerY equals 0 (mutually exclusive with -ground) |
| `-depth metres` |  | uniformly scale so resulting Z depth equals metres (> 0) |
| `-fit metres` |  | uniformly scale so max(X, Y, Z) extent equals metres (> 0) |
| `-fit-box W,H,D` |  | fit inside target W,H,D bounding box in metres (uniform unless -stretch is set) |
| `-ground` | `true` | translate Y so minY equals 0 (mutually exclusive with -center-y) |
| `-height metres` |  | uniformly scale so resulting Y height equals metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` |  | explicit uniform scale factor when no target dimension is set (> 0; 0 defaults to 1.0) |
| `-stretch` |  | allow non-uniform per-axis scaling with -fit-box |
| `-width metres` |  | uniformly scale so resulting X width equals metres (> 0) |
| `-yaw degrees` |  | rotate around the Y axis by degrees before measuring and scaling |
| `-zup-to-yup` |  | rotate -90 degrees around X to convert Blender/CAD Z-up to glTF Y-up before measuring and scaling |

## kiln forge

Generate procedural medieval blacksmith forge, anvil, and armory workshop assets (stone hearths, anvil blocks, quench troughs, grindstones, bellows, workbenches, armor stands, and smithy dioramas).

```sh
kiln forge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | toggle glowing embers and white-hot steel billet (false for cold unlit forge) |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with warm forge-fire lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval` | masonry and metal style: medieval, dwarven, nordic, imperial |
| `-type preset` | `stone-hearth` | blacksmith workshop preset: stone-hearth, anvil-block, quench-trough, grindstone, bellows, workbench, armor-stand, smithy-shop |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gasstation

Generate procedural roadside gas-station fuel pumps, canopy bays, tire stacks, hydraulic lifts, tool chests, price pylons, oil drum racks and service stations.

```sh
kiln gasstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with highway forecourt lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `route66-retro` | visual style: route66-retro, modern-highway, neon-midnight, wasteland-rust |
| `-type preset` | `fuel-pump` | gasstation preset: fuel-pump, canopy-bay, tire-stack, hydraulic-lift, tool-chest, price-pylon, oil-drum-rack, service-station |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln glbtex

Unpack embedded GLB textures to image files with manifest.json, or pack modified textures back into a GLB.

```sh
kiln glbtex [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dir directory` |  | texture directory (output directory for unpack, defaults to \<stem>\_textures; input directory for pack, required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `unpack` | operation mode: unpack or pack |
| `-o file` |  | output GLB file (required for -mode pack) |

## kiln greenhouse

Generate procedural botanical greenhouse and conservatory prop assets (glass-house, potting-bench, terrarium-dome, planter-bed, hanging-baskets, watering-station, trellis-arbor, and conservatory).

```sh
kiln greenhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with botanical lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `victorian-iron` | botanical material style: victorian-iron, cottage-cedar, botanical-white, hydro-scifi |
| `-type preset` | `glass-house` | botanical greenhouse preset: glass-house, potting-bench, terrarium-dome, planter-bed, hanging-baskets, watering-station, trellis-arbor, conservatory |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gym

Generate procedural boxing rings, squat racks, treadmills, dumbbell racks, punching bags, bench presses, locker banks and fitness studio vignettes.

```sh
kiln gym [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched gym lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `oldschool-boxing` | visual style: oldschool-boxing, modern-chrome, neon-crossfit, underground-iron |
| `-type preset` | `boxing-ring` | gym preset: boxing-ring, squat-rack, treadmill, dumbbell-rack, punching-bag, bench-press, locker-bank, fitness-studio |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln harbor

Generate procedural coastal lighthouse, cliff beacon and maritime navigation assets (lighthouse towers, foghorn sheds, bell buoys, sea walls, lifeboat davits, harbor cranes, anchor monuments and coastal headlands).

```sh
kiln harbor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion NSGo Game v4 .scene.yaml path with coastal lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural coastal variations |
| `-style style` | `new-england` | coastal material style: new-england, nordic-stone, weathered-iron, storm-beacon |
| `-type preset` | `lighthouse-tower` | harbor preset: lighthouse-tower, foghorn-shed, buoy-bell, sea-wall, lifeboat-davit, harbor-crane, anchor-monument, coastal-headland |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln heightbake

Bake tangent-space normal, horizon AO and curvature maps from a heightmap image.

```sh
kiln heightbake [flags] <heightmap-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao-radius pixels` | `8` | horizon ray-march radius in pixels for ambient occlusion (1..32) |
| `-ao-strength intensity` | `1.5` | ambient occlusion intensity (0..4) |
| `-curvature-strength multiplier` | `4` | discrete Laplacian curvature multiplier (0.1..16) |
| `-directx` |  | invert green channel for DirectX -Y normal convention |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for normal.png, ao.png, curvature.png and heightbake.json (required) |
| `-strength multiplier` | `4` | normal gradient multiplier (0.1..32) |
| `-tile` | `true` | wrap coordinates toroidally so seamless heightmaps stay tileable across borders |

## kiln heightmap

Convert an 8-bit or 16-bit PNG heightmap into a 3D terrain or relief mesh with optional albedo texture, edge skirts or solid slab base.

```sh
kiln heightmap [flags] <height.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-albedo .png` |  | optional albedo .png texture embedded as the glTF material's baseColorTexture |
| `-color #RRGGBB` |  | optional sRGB hex fallback material colour #RRGGBB when -albedo is omitted (default #a8a298) |
| `-depth metres` | `20` | terrain extent along Z in metres (> 0) |
| `-height metres` | `5` | peak elevation in metres for luminance 1.0 (> 0) |
| `-invert` |  | invert normalized height values (1 - h) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-resolution N` | `64` | subdivided grid cells N per axis (clamped 4-256) |
| `-roughness f` | `0.85` | PBR roughness factor f in \[0, 1\] |
| `-skirt metres` |  | downward vertical border skirt depth in metres (>= 0; mutually exclusive with -solid-base) |
| `-smooth N` |  | Laplacian heightfield smoothing passes N before mesh emission (clamped 0-10) |
| `-solid-base metres` |  | watertight relief slab base depth below y = 0 in metres (>= 0; mutually exclusive with -skirt) |
| `-width metres` | `20` | terrain extent along X in metres (> 0) |

## kiln hull

Generate tight low-poly physics collision hulls (convex, multi-box, box, capsule or sphere) with game-engine naming and manifest.

```sh
kiln hull [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | optional output engine-ready collider manifest JSON file (e.g. colliders.json) |
| `-margin metres` |  | physics skin margin in metres (>= 0) inflating colliders outward |
| `-max-boxes N` | `16` | maximum number of axis-aligned boxes N for boxes mode (1-256) |
| `-mode mode` | `convex` | collider mode: convex (exact 3D QuickHull), boxes (greedy-merged voxel multi-box decomposition), box (single AABB), capsule (tight dominant-axis capsule) or sphere (tight bounding sphere) |
| `-name name` | `collider` | base name for exported glTF collider nodes (e.g. UCX\_\<name>\_00, UBX\_\<name>\_00, UCP\_\<name>\_00, USP\_\<name>\_00) |
| `-o .glb` |  | output multi-node collider .glb \`file\` (default out/\<name>-hull.glb) |
| `-per-part` |  | generate separate colliders per disconnected mesh part |
| `-resolution N` | `12` | voxel grid resolution N along the longest axis for boxes mode (2-64) |

## kiln inset

Inset individual triangle faces toward their centroids with optional normal depth extrusion or open wireframe rims.

```sh
kiln inset [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | offset of inner face along its geometric normal in metres (positive = raised panel, negative = recessed cavity) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material index` | `-1` | optional material index (>= 0) to inset; -1 insets all primitives |
| `-o .glb` |  | output .glb file (required) |
| `-open-inner` |  | omit the inner triangle to leave a hollow polygonal rim/lattice frame |
| `-recalc-tangents` | `true` | recompute glTF tangents after inset |
| `-thickness f` | `0.2` | inset factor f in \[0.02, 0.95\] interpolating each triangle vertex toward its centroid |

## kiln izakaya

Generate procedural Japanese izakaya, ramen yatai, sushi counters, noren arches, chochin lantern clusters, sake barrel walls, vending machines and tatami booths.

```sh
kiln izakaya [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with night alleyway lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `shinjuku-night` | material and lighting style: shinjuku-night, kyoto-cedar, neon-alley, rainy-noir |
| `-type preset` | `ramen-yatai` | izakaya preset: ramen-yatai, sushi-counter, noren-arch, lantern-cluster, sake-wall, vending-machine, tatami-booth, izakaya-alley |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln jungle

Generate procedural Mesoamerican jungle temple, overgrown ziggurat and ancient relic prop assets (step ziggurats, jaguar statues, vine pillars, sun altars, rope bridges, stone totems, cenote pools and jungle sanctum vignettes).

```sh
kiln jungle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with jungle canopy sky and temple brazier lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `mossy-mayan` | atmospheric material style: mossy-mayan, golden-eldorado, obsidian-aztec, twilight-jade |
| `-type preset` | `step-ziggurat` | jungle temple preset: step-ziggurat, jaguar-statue, vine-pillar, sun-altar, rope-bridge, stone-totem, cenote-pool, jungle-sanctum |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln library

Generate procedural fantasy library bookcases, brass orreries, refracting telescopes, scholar desks, grimoire lecterns, globe stands, scroll racks and observatory studies.

```sh
kiln library [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with warm candlelit/starlit study lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `mahogany` | material style: mahogany, arcane, royal-ivory, gothic |
| `-type preset` | `grand-bookcase` | library preset: grand-bookcase, orrery, telescope, scholar-desk, lectern, globe-stand, scroll-rack, observatory-study |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln mall

Generate procedural shopping mall, atrium and retail storefront prop assets (glass kiosks, mannequin displays, checkout lanes, atrium fountains, directory totems, food-court tables, planter benches and mall concourse vignettes).

```sh
kiln mall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with mall atrium skylight and accent lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `modern-terrazzo` | mall material style: retro-80s-neon, modern-terrazzo, luxury-brass, abandoned-mall |
| `-type preset` | `glass-kiosk` | shopping mall preset: glass-kiosk, mannequin-display, checkout-lane, atrium-fountain, directory-totem, foodcourt-table, planter-bench, mall-concourse |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln manifold

Audit mesh topology for manifoldness and watertightness, and optionally repair degenerate and duplicate triangles.

```sh
kiln manifold [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-area m^2` | `1e-10` | degenerate triangle area threshold in m^2 |
| `-o file` |  | optional repaired output GLB file |
| `-repair` |  | strip degenerate and duplicate triangles and NaN/Inf vertices when writing -o |
| `-strict` |  | exit non-zero if the mesh is not both watertight and manifold |
| `-weld-tol metres` | `1e-05` | spatial quantization tolerance in metres for stitching split-normal and UV-seam vertices |

## kiln marina

Generate procedural coastal marina, yacht pier and fishing village prop assets (fishing trawlers, wooden piers, fish stalls, lobster traps, net racks, fuel docks, boathouses and marina cove vignettes).

```sh
kiln marina [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with coastal sky and pier lantern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `new-england-cedar` | regional material style: new-england-cedar, mediterranean-white, nordic-red, foggy-harbor |
| `-type preset` | `fishing-trawler` | coastal marina preset: fishing-trawler, wooden-pier, fish-stall, lobster-traps, net-rack, fuel-dock, boathouse, marina-cove |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln masksplit

Split a GLB mesh's triangles into procedural slope and height PBR material slots using a biome preset.

```sh
kiln masksplit [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-high-pct ratio` | `0.72` | normalized elevation ratio in \[0, 1\] above which gentle faces get high/peak material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-low-pct ratio` | `0.2` | normalized elevation ratio in \[0, 1\] below which gentle faces get low/waterline material |
| `-o .glb` |  | output .glb file (required) |
| `-overhang-angle degrees` | `105` | angle threshold in degrees from vertical up Y+ above which underside faces get overhang material (0-180) |
| `-preset preset` | `alpine` | biome PBR material preset (alpine, desert, volcanic, coastal, mossy-ruin) |
| `-steep-angle degrees` | `35` | slope threshold in degrees from vertical up Y+ above which faces get cliff/rock material (0-180) |

## kiln mataudit

Audit GLB materials for real-time game issues and optionally auto-fix.

```sh
kiln mataudit [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clamp-roughness floor` |  | minimum roughness floor in \[0, 1\] (e.g. 0.04) applied when writing -o |
| `-dedupe` |  | merge identical materials and remap primitive indices when writing -o |
| `-fix-opaque-blend` |  | convert BLEND materials with alpha >= 0.999 and no baseColorTexture to OPAQUE when writing -o |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-materials count` | `16` | maximum material slot count before warning |
| `-o file` |  | optional output GLB file; when set, writes the fixed GLB |
| `-prune-unused` |  | remove unreferenced materials and remap indices when writing -o |
| `-report format` |  | also write the findings as a CI report in format junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged |
| `-report-out file` |  | with -report, the file to write the report to (default stdout, where the command's own output then goes to stderr) |
| `-strict` |  | exit non-zero if any warning or error issue is reported |

## kiln mipchain

Generate a mipmap chain with linear-light sRGB, normal-map renormalization and alpha-coverage preservation.

```sh
kiln mipchain [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutoff cutoff` |  | alpha-test cutoff in \[0, 1\] (> 0 scales lower-mip alpha to preserve mip-0 coverage) |
| `-colorspace space` | `srgb` | color space: srgb (linear-light), linear (data maps) or normal (renormalized XYZ) |
| `-filter filter` | `box` | downsampling filter: box, bilinear or lanczos |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-levels levels` |  | maximum mip levels to generate (0 generates full chain down to -min-size) |
| `-min-size pixels` | `1` | minimum mip dimension in pixels (>= 1) |
| `-out-dir directory` |  | output directory for mip\_00.png, ..., mipchain.json (required) |
| `-strip file` |  | optional PNG file for a horizontal contact sheet of all mip levels |

## kiln monastery

Generate procedural medieval cloister arches, stained windows, pipe organs, nave pews, bell towers, altar shrines, scriptorium desks and cloister courtyards.

```sh
kiln monastery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with cloister and sanctuary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `gothic-limestone` | visual style: gothic-limestone, abbey-sandstone, candlelit-crypt, ruined-moss |
| `-type preset` | `cloister-arch` | monastery preset: cloister-arch, stained-window, pipe-organ, pew-row, bell-tower, altar-shrine, scriptorium-desk, cloister-courtyard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln museum

Generate procedural museum, art gallery, and exhibition hall prop assets (pedestal cases, framed paintings, velvet stanchions, fossil skeletons, marble busts, info plaques, gallery benches and exhibition halls).

```sh
kiln museum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with gallery lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `classical-marble` | curatorial material style: classical-marble, modern-minimal, egyptian-gold, nocturne-heist |
| `-type preset` | `pedestal-case` | museum prop preset: pedestal-case, framed-painting, velvet-stanchion, fossil-skeleton, marble-bust, info-plaque, gallery-bench, exhibition-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln office

Generate procedural modern office workstations, cubicle pods, conference tables, filing cabinets, water coolers, whiteboards, server cabinets and office floors.

```sh
kiln office [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with office lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `corporate-gray` | office material style: corporate-gray, startup-wood, minimal-white, night-ops |
| `-type preset` | `workstation` | modern office prop preset: workstation, cubicle-pod, conference-table, filing-cabinet, water-cooler, whiteboard, server-cabinet, office-floor |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln orchard

Generate procedural medieval orchard fruit trees, beehive stands, cider presses, harvest crates, stone wells, wicker baskets, wheelbarrows and orchard groves.

```sh
kiln orchard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with pastoral orchard sunlight |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `autumn-apple` | visual style: autumn-apple, spring-blossom, citrus-mediterranean, golden-harvest |
| `-type preset` | `fruit-tree` | orchard preset: fruit-tree, beehive-stand, cider-press, harvest-crates, stone-well, wicker-baskets, wheelbarrow, orchard-grove |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln orm

Pack or unpack game-engine PBR channel maps (glTF ORM, Unity HDRP/URP, MRAO, albedo-alpha, custom).

```sh
kiln orm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a expr` |  | alpha channel expr for -preset custom: path, inv:\<path> or constant 0..1 |
| `-albedo file` |  | albedo RGB PNG file (albedo-alpha preset) |
| `-alpha file` |  | alpha grayscale PNG file (albedo-alpha preset) |
| `-ao file` |  | ambient occlusion grayscale PNG file |
| `-b expr` |  | blue channel expr for -preset custom: path, inv:\<path> or constant 0..1 |
| `-detail file` |  | detail mask grayscale PNG file (unity-hdrp B channel) |
| `-emit-roughness` |  | also write roughness.png (inverted smoothness) when unpacking unity-hdrp or unity-urp |
| `-g expr` |  | green channel expr for -preset custom: path, inv:\<path> or constant 0..1 |
| `-height file` |  | height grayscale PNG file (fallback for unity-hdrp B channel when -detail is unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic file` |  | metallic grayscale PNG file |
| `-o file` |  | output packed RGBA PNG file (pack mode) |
| `-out-dir directory` |  | output directory for unpacked PNG maps (unpack mode) |
| `-preset preset` | `gltf` | packing preset: gltf, unity-hdrp, unity-urp, mrao, albedo-alpha or custom |
| `-r expr` |  | red channel expr for -preset custom: path, inv:\<path> or constant 0..1 |
| `-roughness file` |  | roughness grayscale PNG file (auto-inverted to smoothness for unity-hdrp/unity-urp) |
| `-size WxH` |  | target output WxH or square \`N\` in pixels (defaults to largest input map) |
| `-smoothness file` |  | smoothness grayscale PNG file (auto-inverted to roughness for gltf/mrao) |
| `-unpack file` |  | packed RGBA PNG file to split into individual maps (unpack mode) |

## kiln pagoda

Generate procedural East-Asian pagodas, stone lanterns, bamboo fountains, tea pavilions, moon bridges, zen gardens and incense censers.

```sh
kiln pagoda [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with tranquil style-matched lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `vermilion-classic` | material and lighting style: vermilion-classic, cedar-zen, autumn-gold, mist-jade |
| `-type preset` | `tiered-pagoda` | pagoda or zen garden preset: tiered-pagoda, stone-lantern, bamboo-fountain, tea-pavilion, moon-bridge, zen-garden, incense-censer, zen-courtyard |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln pbrtex

Generate strictly 2D-seamless procedural PBR texture sets (albedo, normal, roughness, metallic, ao, height, orm).

```sh
kiln pbrtex [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | use DirectX (-Y-up) normal map convention instead of OpenGL (+Y-up) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for the 7 PNG maps (required) |
| `-preset preset` | `brick` | material preset: brick, cobblestone, wood-planks, metal-plate, tiles, concrete, bark, sand-ripples, fabric-weave or hex-scifi |
| `-scale count` | `4` | integer pattern repeat count (1-16) preserving exact 2D periodicity |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size pixels` | `512` | square texture pixels (64-2048) |
| `-tint #RRGGBB` |  | optional hex RGB albedo tint multiplier (#RRGGBB or \`#RGB\`) |
| `-wear amount` | `0.3` | weathering, grime and edge-wear amount (0..1) |

## kiln powerplant

Generate procedural industrial power plant, electrical substation and energy facility props (cooling towers, transformer banks, turbine generators, pylon towers, control panels, pipe manifolds, solar arrays and substation yards).

```sh
kiln powerplant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with industrial lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `industrial-steel` | material and atmosphere style: industrial-steel, soviet-concrete, clean-solar, reactor-alert |
| `-type preset` | `cooling-tower` | powerplant preset: cooling-tower, transformer-bank, turbine-generator, pylon-tower, control-panel, pipe-manifold, solar-array, substation-yard |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln prison

Generate procedural prison cell bars, bunk cots, guard towers, interrogation tables, security gates, cafeteria benches, searchlight posts and cellblock wings.

```sh
kiln prison [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with detention lighting and camera framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `concrete-modern` | material style: concrete-modern, iron-vintage, scifi-detention, rust-abandoned |
| `-type preset` | `cell-bars` | prison preset: cell-bars, bunk-cot, guard-tower, interrogation-table, security-gate, cafeteria-bench, searchlight-post, cellblock-wing |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln pyramid

Generate procedural Ancient Egyptian pyramids, obelisks, sarcophagi, Anubis statues, lotus pillars, canopic altars, hieroglyph steles and tomb chambers.

```sh
kiln pyramid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with desert sun or tomb chamber lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `sandstone-sun` | visual style: sandstone-sun, royal-lapis, obsidian-curse, alabaster-temple |
| `-type preset` | `stepped-pyramid` | pyramid preset: stepped-pyramid, granite-obelisk, sarcophagus, anubis-statue, lotus-pillar, canopic-altar, hieroglyph-stele, tomb-chamber |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln sawmill

Generate procedural band sawmill, log pile, lumber cart, timber crane, wood splitter, planks stack, sawdust hopper, and sawmill yard assets.

```sh
kiln sawmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with forest-clearing sunlight and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `pacific-pine` | timber and industrial material style: pacific-pine, redwood-rust, nordic-birch, industrial-steel |
| `-type preset` | `band-sawmill` | sawmill and lumberyard preset: band-sawmill, log-pile, lumber-cart, timber-crane, wood-splitter, planks-stack, sawdust-hopper, sawmill-yard |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln school

Generate procedural classroom, lecture hall and campus interior props (student desks, chalkboards, lecterns, lockers, science benches, bookshelves, campus benches and classrooms).

```sh
kiln school [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with classroom and campus lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `japanese-highschool` | visual style: japanese-highschool, classic-ivy, modern-campus, abandoned-school |
| `-type preset` | `student-desk` | school preset: student-desk, chalkboard, teacher-lectern, locker-row, science-bench, bookshelf-unit, campus-bench, classroom-interior |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln ski

Generate procedural ski lift towers, gondola cabins, ski racks, chalet hearths, snow cannons, trail signposts, timber decks and alpine station vignettes.

```sh
kiln ski [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with style-matched alpine lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `swiss-timber` | visual style: swiss-timber, modern-alpine, retro-80s, night-powder |
| `-type preset` | `lift-tower` | ski resort preset: lift-tower, gondola-cabin, ski-rack, chalet-hearth, snow-cannon, trail-signpost, timber-deck, alpine-station |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln skinprune

Limit per-vertex bone influences, clean tiny skin weights, quantize and re-normalize a GLB.

```sh
kiln skinprune [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-influences N` | `4` | maximum active bone influences per vertex N (1..4) |
| `-o file` |  | output file (.glb) |
| `-quantize N` |  | quantize weights to integer steps of 1/N (0 disables, e.g. 255 for 8-bit) |
| `-threshold threshold` | `0.01` | drop weights below threshold while keeping the strongest bone |
| `-weight-format format` | `float` | WEIGHTS\_0 storage format: float, or normalized u8 or u16 summing exactly to 255 or 65535 per vertex, which also narrows JOINTS\_0 to u8 when joint indices fit |

## kiln snap

Snap two or more GLB assets together with exact bounding-box contact along +Y (stack), +X/+Z (row), grid, or radial circle.

```sh
kiln snap [flags] <a.glb> <b.glb> [c.glb ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align alignment` | `center` | cross-axis alignment: center, min, or max |
| `-center-xz` | `true` | center the final combined scene XZ around the origin |
| `-cols columns` |  | grid columns for -layout grid (0 = auto ceil(sqrt(N))) |
| `-gap metres` |  | spacing in metres between consecutive bounding boxes (>= 0) |
| `-ground` | `true` | keep the final combined scene grounded at minY = 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `stack-y` | arrangement layout: stack-y (+Y vertical stack), row-x (+X lineup), row-z (+Z lineup), grid (XZ catalog sheet), or circle (radial ring) |
| `-o file` |  | output combined GLB file (required, must end with .glb) |
| `-radius radius` |  | ring radius in metres for -layout circle (0 = auto from item width and count) |

## kiln stable

Generate procedural medieval horse stalls, hay carts, water troughs, saddle racks, hitching posts, corral fences, feed barns and ranch courtyards.

```sh
kiln stable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with pastoral ranch lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval-oak` | visual style: medieval-oak, frontier-red, royal-stone, weathered-ranch |
| `-type preset` | `horse-stall` | stable preset: horse-stall, hay-cart, water-trough, saddle-rack, hitching-post, corral-fence, feed-barn, ranch-courtyard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln stadium

Generate procedural sports stadium props: soccer goals, basketball hoops, bleachers, scoreboards, floodlight towers, dugouts, trophy podiums and mini stadiums.

```sh
kiln stadium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `classic` | team color and lighting palette: classic, championship, night-neon, retro |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with stadium floodlight/daylight lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-tiers rows` | `5` | seating rows for bleachers and mini-stadium (2..12) |
| `-type preset` | `soccer-goal` | sports stadium prop preset: soccer-goal, basketball-hoop, bleachers, scoreboard, floodlight-tower, dugout, trophy-podium, mini-stadium |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln subway

Generate procedural metro / subway station and underground transit prop assets (turnstiles, ticket kiosks, platform benches, tile pillars, route signs, subway cars, escalator banks, and station platform vignettes).

```sh
kiln subway [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with underground transit lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `nyc-tile` | station architectural style: nyc-tile, tokyo-modern, london-retro, abandoned-rust |
| `-type preset` | `turnstile` | metro / subway prop preset: turnstile, ticket-kiosk, platform-bench, tile-pillar, route-sign, subway-car, escalator-bank, station-platform |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln symmetrize

Clip a GLB mesh along a symmetry plane, mirror the kept half with reversed winding and reflected normals, and weld seam vertices into a watertight symmetrical mesh.

```sh
kiln symmetrize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dir direction` | `x-to-neg-x` | symmetry direction: x-to-neg-x, neg-x-to-x, y-to-neg-y, neg-y-to-y, z-to-neg-z or neg-z-to-z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mirror-groups` | `true` | bind the mirrored copy of skinned parts to the opposite-side bones (humanoid roles, .L/.R, \_L/\_R, Left/Right), as the Mirror modifier's Vertex Groups option; unset, copies mirrored across X are rebound, true rebinds on every axis and false keeps the original side's bones |
| `-mirror-uv` |  | flip UVs as u = 1 - u on the mirrored half (default false shares overlapping UV space) |
| `-o file` |  | output GLB file (required) |
| `-offset offset` |  | symmetry plane offset along the chosen axis in metres |
| `-recalc-tangents` | `true` | recompute glTF tangents after symmetrizing |
| `-weld-tol tolerance` | `0.0001` | seam snapping and welding tolerance in metres (>= 0) |

## kiln theater

Generate procedural proscenium stages, velvet seats, spotlight rigs, Art Deco ticket marquees, orchestra stands, 35mm film projectors, stage curtains and grand auditoriums.

```sh
kiln theater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with opera, Art Deco, noir or concert lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `opera-crimson` | material style: opera-crimson, art-deco-gold, indie-noir, concert-neon |
| `-type preset` | `proscenium-stage` | theater preset: proscenium-stage, velvet-seats, spotlight-rig, ticket-marquee, orchestra-stand, projector-booth, velvet-curtain, grand-auditorium |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln topo

Apply Blender Edit Mode mesh topology and shading operations (subdivide, poke, flat, smooth, flip).

```sh
kiln topo [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels count` | `1` | subdivision level count (1-4, used by subdivide) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (default out/\<name>-topo.glb) |
| `-op op` | `subdivide` | topology or shading op: subdivide, poke, flat, smooth or flip |
| `-poke-offset metres` |  | outward centroid offset in metres along each face normal (used by poke) |
| `-recalc-tangents` | `true` | recompute glTF tangents after topology or normal updates |

## kiln trimtex

Generate horizontally-seamless procedural PBR trim-sheet texture sets and UV band layout.

```sh
kiln trimtex [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | flip normal map green channel for DirectX/Unreal (-Y up) instead of OpenGL (+Y up) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for PBR maps and trimsheet.json (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture resolution in pixels (64..2048) |
| `-theme theme` | `scifi-panel` | trim-sheet theme: scifi-panel, medieval-stone, industrial-metal, ornate-wood, cyber-trim |
| `-wear amount` | `0.3` | edge wear, grime, and roughness variation amount (0..1) |

## kiln truss

Convert mesh edges into structural truss struts, cages and joint nodes.

```sh
kiln truss [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#3a4048` | strut material sRGB hex colour #RRGGBB |
| `-feature-angle degrees` |  | dihedral angle threshold in degrees (0-180); when > 0, skips interior edges between faces flatter than this angle |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-original` |  | retain the original solid mesh underneath the generated truss frame |
| `-metallic f` | `0.75` | strut material PBR metallic factor f in \[0, 1\] |
| `-node-scale f` | `1.25` | joint node radius multiplier f relative to -radius (0.5-3.0) |
| `-nodes` | `true` | place spherical/octahedral joint connector nodes at vertices incident to kept edges |
| `-o .glb` |  | output .glb file path (required) |
| `-radius metres` | `0.025` | strut cylinder radius in metres (> 0) |
| `-roughness f` | `0.35` | strut material PBR roughness factor f in \[0, 1\] |
| `-sides N` | `6` | radial segments N per strut (3-12) |

## kiln unwrap

Project Blender-style cylindrical, spherical, or planar UVs with automatic seam-crossing unwrapping.

```sh
kiln unwrap [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `y` | projection axis: y, x, or z |
| `-channel channel` |  | target UV channel: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1) |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cylinder` | UV projection mode: cylinder, sphere, or planar |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz (required) |
| `-recalc-tangents` | `true` | regenerate glTF tangents when -channel is 0 |
| `-seam-angle degrees` |  | seam azimuth rotation around -axis in degrees (cylinder/sphere) |
| `-tile u,v` | `1,1` | UV repeat multiplier as u,v or single float |
| `-tile-size metres` |  | world-space metres per 1.0 UV tile for cylinder V and planar U/V (0 normalizes to \[0, 1\]) |

## kiln uvxform

Translate, scale/tile, rotate, flip, normalize or clamp UV coordinates on a GLB with optional material filtering.

```sh
kiln uvxform [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel channel` |  | UV channel to transform: 0 (TEXCOORD\_0) or 1 (TEXCOORD\_1) |
| `-clamp` |  | clamp output UV coordinates into \[0, 1\] after transforms |
| `-flip-u` |  | mirror U coordinates around -pivot (2\*pivotU - u) |
| `-flip-v` |  | mirror V coordinates around -pivot (2\*pivotV - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material index` | `-1` | restrict transform to primitives with this material index (-1 transforms all primitives) |
| `-normalize` |  | remap UV bounding box into \[0, 1\] before applying transforms |
| `-o file` |  | output GLB file (required, must end with .glb) |
| `-offset u,v` | `0,0` | UV translation as u,v |
| `-pivot u,v` | `0.5,0.5` | UV pivot u,v for -flip-u, -flip-v, -scale and -rotate |
| `-recalc-tangents` | `true` | recompute glTF tangents on transformed primitives when -channel is 0 |
| `-rotate degrees` |  | counter-clockwise UV rotation in degrees around -pivot |
| `-scale su,sv` | `1,1` | UV scale/tiling as su,sv or uniform \`s\` around -pivot |

## kiln vtxbake

Bake procedural vertex color masks (ao, curvature, height, slope, island or 4-channel pack) into glTF COLOR\_0.

```sh
kiln vtxbake [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 (0.1-4.0) |
| `-invert` |  | invert baked channel values (1 - v) after contrast |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ao` | vertex bake mode: ao, curvature, height, slope, island or pack (R=AO G=Curvature B=Height A=Slope) |
| `-o .glb` |  | required output .glb path |
| `-radius distance` |  | maximum AO ray distance in metres (0 = auto 0.25 \* bounding diagonal) |
| `-samples count` | `16` | hemisphere ray count per vertex for ao/pack (4-64) |
| `-seed seed` | `1` | deterministic seed for -mode island colors |

## kiln weld

Weld coincident vertices by distance while preserving hard-edge normals and UV seams.

```sh
kiln weld [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dist meters` | `0.0001` | spatial merge threshold in meters (>0) |
| `-ignore-uv` |  | weld vertices across UV seams regardless of -uv-tol |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `all` | Blender Weld mode: all merges every vertex pair within -dist, connected merges only the ends of edges shorter than -dist so touching shells stay apart |
| `-normal-deg degrees` | `30` | maximum normal angle difference in degrees (0-180; 180 ignores normals) |
| `-o file` |  | output GLB file (required) |
| `-recalc-normals` |  | recompute area-weighted smooth normals after welding |
| `-recalc-tangents` | `true` | recompute glTF tangents after welding |
| `-uv-tol <0` | `0.0001` | maximum UV distance to allow welding (\<0 ignores UVs) |

## kiln windmill

Generate procedural windmill, waterwheel mill, grain silo, millstone press, flour wagon, wooden sluice, hay crane, and mill homestead assets.

```sh
kiln windmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with pastoral golden-hour lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `dutch-brick` | architectural material style: dutch-brick, alpine-timber, stone-medieval, weathered-frontier |
| `-type preset` | `dutch-windmill` | rural grain-mill preset: dutch-windmill, waterwheel-mill, grain-silo, millstone-press, flour-wagon, wooden-sluice, hay-crane, mill-homestead |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln winery

Generate procedural vineyard, winery and stone cellar props (cask racks, grape presses, vine rows, tasting bars, bottle vaults, copper stills, cellar arches and complete wine cellars).

```sh
kiln winery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with warm cellar lantern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `tuscan-stone` | material style: tuscan-stone, bordeaux-oak, napa-modern, aged-crypt |
| `-type preset` | `cask-rack` | winery preset: cask-rack, grape-press, vine-row, tasting-bar, bottle-vault, copper-still, cellar-arch, winery-cellar |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln help

Show the commands, or one command's flags.

```sh
kiln help [command]
```

No flags.
