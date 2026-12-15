# Command reference

<!-- Code generated from kiln's command table by `go test ./internal/cli -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every command of `kiln`, with its usage line and flags, generated from the command table so it always matches `kiln help`. Flags may come before or after the scene file (`kiln check scene.yaml -json`), and `--` ends the flags. Exit codes: 0 for success or help, 1 when the command fails or reports an error-severity diagnostic, 2 when it is called wrongly. With `-json`, stdout carries exactly one JSON document, also on failure. [Authoring scenes for kiln](authoring.md) explains the files these commands read and every diagnostic code they report.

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
kiln render [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>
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
| `-gizmos` |  | overlay wireframe gizmos for scene lights (sun/point/spot/area) and non-active cameras |
| `-grid` |  | overlay a depth-tested 1 m floor grid on y=0 with RGB world origin axes (X red, Y green, Z blue) |
| `-guide-style styles` |  | comma-separated composition guide styles: thirds, golden, diagonals, center, safe, passepartout or all (implies -guides) |
| `-guides` |  | overlay composition guides: rule-of-thirds lines, center crosshair, and action/title safe frames |
| `-hdri .hdr` |  | override the scene sky and IBL with an equirectangular .hdr or \`.exr\` \`file\` |
| `-hdri-rotate degrees` |  | rotate the -hdri sky and IBL around world Y in degrees (needs -hdri) |
| `-hdri-strength float` | `1` | IBL intensity multiplier for -hdri (non-negative, default 1; needs -hdri) |
| `-hide ids` |  | comma-separated object ids (and descendants) to hide from rendering |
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
| `-sun-azimuth degrees` | `135` | sun azimuth angle in degrees (0..360, default 135; needs -sky nishita or -sky-preset) |
| `-sun-elevation degrees` | `25` | sun elevation angle in degrees (-5..90, default 25; needs -sky nishita or -sky-preset) |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-target-td px/m` | `512` | target texel density in px/m for -shading texel-density (default 512; needs -shading texel-density) |
| `-td-tex-size px` | `1024` | fallback texture size in px for untextured materials in -shading texel-density (default 1024; needs -shading texel-density) |
| `-tonemap curve` |  | color management view transform curve: none, reinhard, aces, neutral, agx or falsecolor (exposure heatmap) |
| `-transparent` |  | write the background as alpha 0 while preserving lighting; pathtrace renders two passes and requires PNG and a solid sky or inactive sky IBL |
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
| `-gif` |  | also write anim.gif from the rendered frames |
| `-gizmos` |  | overlay wireframe gizmos for scene lights (sun/point/spot/area) and non-active cameras |
| `-grid` |  | overlay a depth-tested 1 m floor grid on y=0 with RGB world origin axes (X red, Y green, Z blue) |
| `-guide-style styles` |  | comma-separated composition guide styles: thirds, golden, diagonals, center, safe, passepartout or all (implies -guides) |
| `-guides` |  | overlay composition guides: rule-of-thirds lines, center crosshair, and action/title safe frames |
| `-hdri .hdr` |  | override the scene sky and IBL with an equirectangular .hdr or \`.exr\` \`file\` |
| `-hdri-rotate degrees` |  | rotate the -hdri sky and IBL around world Y in degrees (needs -hdri) |
| `-hdri-strength float` | `1` | IBL intensity multiplier for -hdri (non-negative, default 1; needs -hdri) |
| `-hide ids` |  | comma-separated object ids (and descendants) to hide from rendering |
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

## kiln views

Render a labelled multi-angle turnaround sheet (front, right, back, left, top, iso).

```sh
kiln views [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>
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
kiln turntable [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-device device` | `auto` | render device: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device |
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
| `-wireframe` |  | overlay depth-tested 1 px triangle edges on each frame |
| `-wireframe-color #rrggbb` |  | hex #rrggbb colour for -wireframe edges (default #141820; needs -wireframe) |

## kiln showcase

Render a multi-panel game asset presentation and technical spec sheet.

```sh
kiln showcase [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>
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
| `-fov degrees` | `45` | vertical field of view in degrees (1 to 179) |
| `-fps frames` | `24` | keyframe sampling rate in frames per second (1-240) |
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
| `-depth-map` |  | bake a pixel-aligned companion linear depth-map spritesheet (\<out>\_depth.png) with alpha matching the beauty sprite and record depthAtlas in the atlas JSON |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-dirs N` | `8` | number of evenly spaced azimuth directions N (1, 2, 4, 8 or 16) |
| `-dither` |  | ordered (4x4 Bayer) dithering when mapping to -palette |
| `-elevation degrees` | `30` | camera elevation angle in degrees (-85 to 89) |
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
| `-mirror` |  | render only the directions left of the front and record those right of it as flipX frames that reuse the mirrored pixels; for subjects symmetric left to right |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-normal-map` |  | bake a pixel-aligned companion camera-space normal-map spritesheet (\<out>\_normal.png) with alpha matching the beauty sprite and record normalAtlas in the atlas JSON |
| `-o file` |  | output spritesheet PNG file (default out/\<scene name>-sprite.png, or out/subjects-sprite.png without a scene); writes sibling .json atlas |
| `-ortho` | `true` | use orthographic projection for uniform isometric/top-down sprite scale (false uses perspective -fov) |
| `-outline #rrggbb` |  | -pixel-art 1px outline colour #rrggbb drawn around each sprite's opaque pixels |
| `-oversample N` | `4` | internal render factor N (1-8) of -pixel-art |
| `-palette N` |  | -pixel-art palette: a colour count N (2-256) chosen by median cut over the whole sheet, or a fixed palette file (.hex, one RRGGBB per line, or .png of its colours) |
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

## kiln icon

Bake tightly-framed 2D RPG/inventory item icons with optional outline, drop shadow and rarity frames.

```sh
kiln icon [flags] <file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | dir>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-drop-shadow` |  | add a soft offset drop shadow behind the item |
| `-fov degrees` | `35` | vertical field of view in degrees (10-90) |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-msaa N` |  | multisample count N, 0 (scene default), 1 or 4 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-o file` |  | output icon PNG file for single-file mode (default out/\<name>-icon.png) |
| `-out-dir directory` |  | output directory for batch mode (or single-file mode without -o) |
| `-outline pixels` |  | silhouette ink outline thickness in pixels (0-32, 0 disables) |
| `-outline-color #rrggbb` | `#000000` | hex #rrggbb silhouette outline colour |
| `-pad float` | `0.12` | fractional margin on each side of the framed item (0 to 0.45) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-pitch degrees` | `20` | camera elevation angle in degrees (-89 to 89) |
| `-rarity tier` | `none` | optional RPG rarity backdrop and rounded border tier: none, common, uncommon, rare, epic or legendary |
| `-roll degrees` |  | camera roll angle in degrees around the view axis (e.g. 35 for diagonal weapons) |
| `-size pixels` | `256` | square icon width and height in pixels (16-4096) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-studio-preset preset` | `product` | studio lighting preset: product, 3-point, rembrandt, rim, outdoor, dramatic or flat |
| `-studio-rotate degrees` |  | rotate the studio lighting rig around world Y in degrees |
| `-target id` |  | optional object id (and descendants) to frame instead of the whole scene |
| `-trim` | `true` | auto-crop empty alpha margin and scale/center the item inside (1 - 2\*pad) of the canvas |
| `-yaw degrees` | `35` | camera azimuth angle in degrees around world Y |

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
| `-ground-albedo r,g,b` |  | below-horizon diffuse ground bounce RGB r,g,b in \[0,1\] (default 0.18,0.16,0.14) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output equirectangular skybox file (.hdr, .exr or .png; required) |
| `-ozone-density multiplier` | `1` | stratospheric ozone absorption density multiplier (0..10) |
| `-preset preset` |  | sky atmosphere preset: noon, golden-hour, sunset, overcast or twilight (explicit sun/atmosphere flags override) |
| `-size WxH` | `512x256` | output skybox size WxH (default 512x256) |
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

Place a 3D GI light-probe grid over a level and bake deterministic L2 SH9 irradiance (.json and optional debug .glb).

```sh
kiln probes [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-bounces int` | `1` | indirect diffuse GI bounce count (0=sky+emissive, 1=direct lit albedo bounce, >=2=multi-bounce radiosity) |
| `-debug-glb .glb` |  | export a visual debug .glb placing SH9-tinted spheres at every probe location |
| `-floor-offset metres` |  | snap probes to this height in metres above walkable floors (0 disables floor snapping) |
| `-grid nx,ny,nz` |  | explicit probe grid counts nx,ny,nz (overrides -spacing) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max x,y,z` |  | explicit maximum world-space volume corner x,y,z (defaults to scene bounds) |
| `-min x,y,z` |  | explicit minimum world-space volume corner x,y,z (defaults to scene bounds) |
| `-o file` |  | output engine-ready probe grid JSON file |
| `-probe-radius metres` |  | debug sphere radius in metres for -debug-glb (0 auto-scales from spacing) |
| `-prune-inside` | `true` | prune probes buried inside solid walls or beneath terrain |
| `-samples int` | `64` | deterministic Fibonacci-sphere rays traced per probe |
| `-sky-preset preset` |  | Nishita physical sky preset (noon, golden-hour, sunset, overcast or twilight) for sky rays and sun bounce |
| `-spacing metres` | `2` | 3D probe grid spacing in metres |

## kiln material

Render a standalone Blender-style shader ball preview of a \*.material.yaml file or procedural PBR preset under calibrated 3-point studio lighting.

```sh
kiln material [flags] [file.material.yaml]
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
| `-exposure EV` |  | color management exposure compensation in stops EV |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-o file` |  | output PNG file (default out/\<material name>-preview.png) |
| `-preset preset` |  | procedural PBR surface preset to synthesize and preview instead of a \*.material.yaml file (brushed-metal, painted-metal, leather, wood, fabric, stone, brick, tiles, planks, cobblestone, metal-plate, stylized-flat, stylized-toon) |
| `-renderer backend` | `raster` | renderer backend: raster or pathtrace (offline path tracer with optional GPU traversal. Explicit -device gpu also batches supported direct lighting and shadows on hardware) |
| `-root dir` |  | project root dir for resolving textures inside the material file (default auto-detected) |
| `-scale multiplier` | `1` | procedural pattern frequency multiplier (> 0; needs -preset) |
| `-seed seed` |  | procedural texture random seed (needs -preset) |
| `-shape shape` | `sphere` | preview geometry shape: sphere, box, torus, cylinder, capsule or plane |
| `-size WxH` | `480x480` | output preview size WxH |
| `-spp N` | `64` | path tracer samples per pixel N (1-65536; needs -renderer pathtrace) |
| `-ss N` | `1` | supersampling factor N (1-3) |
| `-tex-size N\|WxH` | `512` | procedural texture size N\|WxH in texels, each side a power of two in 64..4096 (needs -preset) |
| `-tonemap curve` |  | color management view transform curve: none, reinhard, aces, neutral, agx or falsecolor |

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
| `-atlas-dir directory` |  | optional directory to also write standalone basecolor.png, normal.png and orm.png atlas images |
| `-join-parts` | `true` | merge compatible static un-animated rigid parts into a single draw call |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin pixels` | `4` | edge-padding dilation gutter in pixels around each packed tile (>= 0) |
| `-o file` |  | output GLB file (defaults to out/\<model>-atlas.glb) |
| `-size pixels` | `1024` | square atlas resolution in pixels (16-8192) |

## kiln texture

Synthesize deterministic, tileable procedural PBR maps (BaseColor, Normal, packed ORM, Height and Emissive) and a \*.material.yaml from a -preset or a \*.texture.yaml layer stack, or apply them onto a 3D model .glb.

```sh
kiln texture [flags] [file.texture.yaml] [model-file]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao file` |  | optional input baked AO PNG file |
| `-apply-to file` |  | optional output .glb file with the -bake-3d smart material or 3D texture applied directly onto a copy of the model |
| `-bake-3d model` |  | bake a seamless 3D object-space UV atlas for this 3D model (.glb, .gltf, .obj, .cad.yaml) using -smart-material, a \*.texture.yaml, or -preset (default -size 1024) |
| `-basecolor file` |  | optional input baked basecolor PNG file |
| `-bump float` | `-1` | optional micro-normal bump strength override (>= 0) |
| `-color #rrggbb` |  | optional hex base color override #rrggbb for a -preset |
| `-crevice-grime float` | `-1` | optional AO/cavity crevice grime intensity in \[0, 1\] |
| `-curvature file` |  | optional input baked curvature PNG file |
| `-edge-wear float` | `-1` | optional curvature-driven edge wear intensity in \[0, 1\] |
| `-from image` |  | make the maps from a photo or generated image (PNG or JPEG) instead of a preset: centre-cropped and resampled to -size (default each side rounded down to a power of two), blended with wrapped copies so it tiles, with height, normal, roughness (-roughness, default 0.55,0.9) and AO derived from its high-passed luminance |
| `-grime-color #rrggbb` |  | optional hex crevice grime color override #rrggbb |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-maps-dir directory` |  | optional directory to also save standalone PNG maps and \*.material.yaml when exporting a .glb |
| `-margin texels` | `4` | UV island dilation border in texels (0..64) for -bake-3d |
| `-metallic float` | `-1` | optional base metallic factor override in \[0, 1\] for a -preset |
| `-name name` |  | base output name for map files and material (default preset name or model stem) |
| `-normal file` |  | optional input baked tangent-space normal PNG file (blended via RNM) |
| `-o dir` |  | output dir for PNG maps + \*.material.yaml (default out/\<name>), or output .glb \`file\` when a model input is given |
| `-palette file` |  | fail on any colour the \*.texture.yaml, its strips' files or -color, -wear-color and -grime-color give that is not in this .hex file, in place of the texture file's palette key |
| `-preset preset` | `brushed-metal` | procedural surface preset used without a \*.texture.yaml: brushed-metal, painted-metal, leather, wood, fabric, stone, brick, tiles, planks, cobblestone, metal-plate, stylized-flat, stylized-toon |
| `-preview file` |  | optional studio PBR preview PNG file |
| `-roughness min,max` |  | optional roughness min,max range override in \[0, 1\] for a -preset |
| `-scale multiplier` | `1` | procedural pattern frequency multiplier (> 0) |
| `-seam-blend fraction` | `0.5` | with -from, the fraction of each half of the texture over which the wrapped copy fades in toward the edges (0 keeps the image's own edges) |
| `-seed seed` |  | deterministic random seed |
| `-size N\|WxH` | `512` | texture size N\|WxH in texels, each side a power of two in 64..4096 (a \*.texture.yaml's size when not given) |
| `-smart-material preset` |  | built-in 3D smart material preset for -bake-3d: worn-metal, mossy-stone, snowy-rock, muddy-prop |
| `-strip strip` |  | map the model's faces onto this strip of a \*.texture.yaml trim sheet: each face's height spans the strip once and its length repeats it at the strip's aspect, in place of -tile-size |
| `-tile-preview file` |  | also write the base colour tiled 3x3 to this PNG file, at most 1536 px a side, to show any seam |
| `-tile-size metres` | `1` | metres one repeat covers across the texture's width: a model gets world-scale box-projected UVs, and with -triplanar the \*.material.yaml repeats at that scale; 0 stretches one repeat over the model's UV atlas, as the baked -ao, -curvature, -normal and -basecolor inputs need |
| `-triplanar` |  | write uv: {triplanar: true, scale} into the \*.material.yaml so NSGo Game projects the maps in object space at -tile-size instead of reading mesh UVs |
| `-wear-color #rrggbb` |  | optional hex secondary/wear color override #rrggbb |

## kiln texpack

Pack PBR texture channels (ORM/RMA/Unity Mask/Albedo+Alpha), convert DirectX/OpenGL normal maps and dilate alpha seams.

```sh
kiln texpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a source` |  | alpha channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 (defaults to 1.0) |
| `-albedo file` |  | albedo image file for -preset albedo-alpha |
| `-alpha source` |  | alpha/opacity source for -preset albedo-alpha (defaults to 1.0) |
| `-ao source` |  | ambient occlusion source for -preset (defaults to 1.0) |
| `-b source` |  | blue channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-detail source` |  | detail mask source for -preset unity-mask (defaults to 1.0) |
| `-dilate N` |  | extend non-transparent island RGB outward by N pixels into transparent background to prevent mipmap seams |
| `-flip-y` |  | invert green channel to convert between DirectX (-Y) and OpenGL/glTF (+Y) normal maps |
| `-g source` |  | green channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-in file` |  | input image file for standalone -dilate, -size or -pot processing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic source` |  | metallic source for -preset (defaults to 0.0) |
| `-normal file` |  | input normal map file to convert (excludes channel packing flags and -preset) |
| `-normal-strength factor` | `1` | scale normal XY tangent slope by factor (>= 0) and re-normalize; 0 flattens to (0,0,1) |
| `-o file` |  | output PNG file (required) |
| `-pot` |  | round output width and height up to the next power of two |
| `-preset preset` |  | PBR channel packing preset: orm (R=AO, G=Roughness, B=Metallic), rma (R=Roughness, G=Metallic, B=AO), unity-mask (R=Metallic, G=AO, B=Detail, A=~Roughness) or albedo-alpha (RGB=Albedo, A=Alpha) |
| `-r source` |  | red channel source: \<file>\[:r\|g\|b\|a\|luma\], optional ~ prefix to invert, or constant 0..1 |
| `-renormalize` |  | re-normalize every normal pixel to unit length 1.0 |
| `-roughness source` |  | roughness source for -preset (defaults to 1.0) |
| `-size WxH` |  | output size WxH (defaults to the largest input image size) |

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

Bake high-poly geometry and materials onto a low-poly mesh as tangent-space/object/world/bent normal, AO, cavity, curvature, thickness, height, position, material-id, basecolor, packed ORM, emissive, opacity, combined, diffuse-light and shadow PBR maps embedded in .glb.

```sh
kiln bakemaps [flags] <high-poly-file>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aa N` | `1` | anti-aliasing samples per texel N (1, 2 or 4) |
| `-ao-distance metres` |  | maximum ambient occlusion ray length in metres (0 auto-computes 15% of diagonal) |
| `-ao-samples N` | `32` | deterministic hemisphere ray samples per texel N for ambient occlusion (1..256) |
| `-bake-to-vcolor map` |  | optional baked map (ao, curvature, thickness, or combined) to sample onto the low-poly mesh's COLOR\_0 vertex colors |
| `-bit-depth N` | `8` | standalone map PNG bit depth N (8 or 16; 16 writes 16-bit PNGs to -maps-dir) |
| `-cage file` |  | optional custom cage mesh file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml or \*.sculpt.yaml) with matching -low topology for skew-free ray projection |
| `-cage-offset metres` |  | outward ray origin offset along smoothed low-poly normals in metres (0 auto-computes 2% of high-poly bounding-box diagonal) |
| `-crevice-grime float` | `-1` | optional AO/cavity crevice grime intensity in \[0, 1\] (needs -material-preset) |
| `-decimate ratio` |  | QEM decimation target triangle ratio in (0, 1) when auto-generating the low-poly mesh (excludes -target-tris and -low) |
| `-edge-wear float` | `-1` | optional curvature-driven edge wear intensity in \[0, 1\] (needs -material-preset) |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lod-layout layout` | `auto` | layout of a .glb -lods chain: msft lists each node's coarser levels as MSFT\_lod alternates the scene does not draw, which NSGo Game, reading the import sidecar instead, switches for the file's first drawable node only; siblings keeps each level as a \<node>\_LOD\<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft unless that leaves NSGo Game drawing a node's real coarser levels at its finest level, and siblings then; face decals switch with the body they lie on under msft, and NSGo Game draws their finest level |
| `-lods ratios` |  | comma-separated, decreasing triangle ratios in (0, 1\] (e.g. 1.0,0.5,0.25) of a LOD chain: one .glb holding every level as \<node>\_LOD\<n> nodes (see -lod-layout) that share the baked atlas, with a \<file>.import.yaml giving NSGo Game the screen-ratio thresholds |
| `-low file` |  | explicit low-poly target mesh file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml or \*.sculpt.yaml); omitted auto-decimates and unwraps the high-poly input |
| `-maps maps` | `normal,ao,orm,basecolor` | comma-separated PBR maps to bake: normal, object-normal, world-normal, bent-normal, ao, cavity, curvature, thickness, height, position, material-id (id), basecolor, orm, emissive, opacity, combined, diffuse-light, shadow, or all (the default adds emissive and opacity when a high-poly material gives off light or draws alpha) |
| `-maps-dir directory` |  | optional directory to also write standalone PNG files for every baked map |
| `-margin pixels` | `4` | UV island dilation bleed radius in pixels (0..64) |
| `-match-by-name` |  | match low-poly parts to high-poly parts by base name (stripping \_low/\_high/\_lp/\_hp suffixes) to prevent cross-part ray bleeding |
| `-material-color #rrggbb` |  | optional hex base color override #rrggbb (needs -material-preset) |
| `-material-preset preset` |  | optional procedural PBR preset to synthesize onto the baked AO, curvature and normal maps (brushed-metal, painted-metal, leather, wood, fabric, stone, brick, tiles, planks, cobblestone, metal-plate, stylized-flat, stylized-toon) |
| `-material-scale multiplier` | `1` | procedural pattern frequency multiplier (> 0; needs -material-preset) |
| `-material-seed seed` |  | procedural material random seed (needs -material-preset) |
| `-max-ray-dist metres` |  | maximum inward ray distance beyond the low-poly surface in metres (0 auto-computes from cage offset and diagonal) |
| `-o file` |  | output baked .glb file (default out/\<name>-baked.glb, or out/\<name>-baked-lods/\<name>.glb with -lods); with -lods also a directory for \<name>.glb |
| `-preview file` |  | optional studio PBR preview PNG file rendered from the baked low-poly mesh |
| `-protect regions` |  | with the auto low-poly mesh, semicolon-separated regions whose detail decimation keeps finer, each a preset or x,y,z,radius in metres in world coordinates after -repair, -subdivide, -mirror, -smooth, -taper, -twist and -bend have moved the geometry, optionally followed by :weight above 1 (default 3), the factor the region's quadric error is stretched by. Presets: head, a sphere around the top of an upright character; and, from the humanoid landmarks kiln rig fits (a character standing along +Y, facing +Z or -Z), face, hands (both, wrist to fingertips) and character (head, face and hands). E.g. character, head:4;0,0.9,0.1,0.15 |
| `-size N` | `1024` | baked texture atlas size N in texels (power of two in 64..4096) |
| `-target-tris N` |  | QEM decimation target triangle count N when auto-generating the low-poly mesh (default 4000 when high-poly exceeds 4000 tris; excludes -decimate and -low) |
| `-thickness-distance metres` |  | maximum inward ray length in metres for thickness maps (0 auto-computes 50% of diagonal) |
| `-unwrap-uv` |  | generate non-overlapping packed UV charts on an explicit -low mesh |

## kiln cage

Generate a topology-exact smooth-normal baking cage mesh (optionally auto-fitted to enclose a high-poly mesh) for kiln bakemaps -cage.

```sh
kiln cage [flags] <low-poly-file>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-high file` |  | optional high-poly mesh file (.glb, .gltf, .obj, .stl, \*.scene.yaml, \*.cad.yaml or \*.sculpt.yaml) to auto-fit the cage envelope around |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output cage mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-cage.glb) |
| `-offset metres` |  | base outward extrusion distance along averaged smooth normals in metres (0 defaults to 2% of diagonal without -high, or local auto-fit with -high) |
| `-padding metres` | `0.005` | extra outward safety margin in metres added when auto-fitting to -high |
| `-smooth passes` | `2` | envelope-preserving Laplacian smoothing passes on the per-vertex offset field (0 disables) |

## kiln vat

Bake a skinned or morph-animated clip into a Vertex Animation Texture (VAT) bundle (position/normal PNGs, static rest-pose GLB with UV2 lookup coordinates, and shader metadata JSON).

```sh
kiln vat [flags] <rig.glb|.gltf|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bit-depth N` | `16` | VAT PNG channel bit depth N (16 for NRGBA64 or 8 for NRGBA) |
| `-clip name` |  | embedded glTF animation clip name to bake (defaults to the first embedded clip) |
| `-delta` |  | encode per-vertex position deltas (posed - rest) instead of absolute posed positions |
| `-fps fps` | `30` | sampling frame rate in fps (1-240) |
| `-frames N` |  | explicit sampled frame count N spanning the clip duration (0 derives N from duration \* fps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-width pixels` | `4096` | maximum VAT texture width in pixels before wrapping vertices onto multiple rows per frame (1-16384) |
| `-object id` |  | optional object id (and descendants) to bake instead of the whole scene |
| `-out-dir directory` |  | output directory for pos.png, norm.png, mesh.glb and vat.json (default out/\<name>-vat) |

## kiln project

Paint orthographic concept images onto a model's UV atlas: register each view to the model's silhouette, blend the views by facing, fill what none sees, and write a textured .glb with its base colour and coverage maps.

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

Import an external 3D model (.glb, .gltf, .obj or .stl) into a ready-to-render NSGo Game \*.scene.yaml with an auto-framed camera, lighting and a fading floor, for its own materials or, with -look toon, cel shading.

```sh
kiln import [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center` | `true` | center the imported model horizontally at X=0, Z=0 |
| `-floor` | `true` | add a ground plane under the imported model, wide enough for kiln turntable and fading out before its edge, with its material in \<scene stem>.floor.material.yaml |
| `-ground` | `true` | place the bottom of the imported model at Y=0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-look look` |  | look of the lights, backdrop and materials: pbr renders the model's own materials under a physically based rig, and is refused for a model whose materials carry toon looks; toon lights it for toon shading and, unless every material of the model carries a toon look of its own (as kiln mesh -toon writes), lays \<scene stem>.toon.material.yaml (two cel bands with a lavender shadow colour, an outline and a soft rim) over its textures with materialOverlay (default toon for a model whose materials carry toon looks, else pbr) |
| `-normalize-size metres` |  | uniformly scale the model so its largest dimension equals metres (0 keeps native size) |
| `-o file` |  | output scene YAML file (default \<model dir>/\<model stem>.scene.yaml) |
| `-preview file` |  | optional preview PNG file to render immediately after import |
| `-size WxH` | `480x360` | preview PNG size WxH (used with -preview) |
| `-unit unit` |  | length unit the model is in: m, cm, mm or in (default mm for .stl, which carries no unit, and m for the others) |
| `-up axis` |  | the model's up axis, y or z, turned to the scene's +Y (default z for .stl, as slicers and CAD tools write it, and y for the others) |

## kiln mesh

Run geometry modifiers (repair, weld, Loop subdivision, mirror, Taubin smoothing, taper, twist, bend, lattice, cast, wave, shear, stretch, displace, shrinkwrap, solidify, array, QEM decimation, LOD chains, auto-UV unwrap, edge-split, weighted-normal, center, ground, normalize-size) and export to .glb, which keeps skins, vertex colours and PBR maps, or .obj, .stl, .3mf or .step, which warn about what they drop.

```sh
kiln mesh [flags] <scene.yaml|model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add-shape name=file` |  | add a morph target name=file (repeatable) that moves each vertex to where file, the model deformed with the same meshes and vertices (such as a kiln mesh -bend output or a posed copy from another tool), holds it at rest, before the other modifiers, so decimation and -lods carry it; needs a .glb output |
| `-add-shapes sets` |  | add preset morph target sets, comma-separated: visemes (the 15 Oculus viseme\_ shapes) and arkit (ARKit's 52 blend shapes), generated procedurally on the face found on the model's head (Y up, facing +Z or -Z), after any -add-shape and before the other modifiers; approximations for an artist to refine; needs a .glb output |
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
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-processed.glb, or out/\<name>-lods/\<name>.glb with -lods); with -lods also a directory for \<name>.glb |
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
| `-unit unit` |  | length unit of an .stl, .obj, .3mf or .step output: m, cm, mm or in (default mm for .stl and .3mf, m for .obj and .step) |
| `-unwrap-uv` |  | generate non-overlapping planar UV charts and replace UVs/UV2s; refused on parts whose material samples texture maps through UVs |
| `-up axis` |  | up axis of an .stl or .obj output: y or z (default z for .stl, as slicers expect, and y for .obj) |
| `-uv-size texels` | `1024` | with -unwrap-uv, scale the UV charts to fill the UV square and keep 8 texels between them for a texture of texels per side, a power of two from 64 to 4096, whatever the size of the model |
| `-wave height:width[:speed[:offset]]` |  | apply sine-wave displacement along +Y height:width\[:speed\[:offset\]\] (height and width in metres, width > 0; default speed 1, offset 0) |
| `-wave-axis axis` | `radial` | with -wave, wave travel axis: radial, x, y or z |
| `-weighted-normal` |  | recompute vertex normals weighted by face area and/or corner angle within each smoothing group |
| `-weighted-normal-mode mode` | `area` | weighting mode for -weighted-normal: area, angle or area-angle |
| `-weld distance` |  | merge vertices within distance (metres) without hole filling or reorientation, remapping indices and dropping degenerate triangles |

## kiln remesh

Rebuild a triangle mesh as a clean watertight uniform-density surface via voxel or sharp SDF remeshing.

```sh
kiln remesh [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-remeshed.glb) |
| `-project-details` |  | re-project vertex normals and vertex colours (when present) from the original mesh onto the remeshed topology |
| `-resolution cells` | `64` | voxel grid resolution cells along the longest axis (12-1024); excludes -voxel-size |
| `-sharp` |  | preserve sharp creases and corners via dual-contouring QEF placement and split normals |
| `-smooth N` | `2` | Taubin volume-preserving smoothing iterations N (0-50) |
| `-target-tris N` |  | optional post-remesh QEM decimation target triangle budget N (0 disables) |
| `-unwrap-uv` |  | generate clean non-overlapping UV charts after remeshing |
| `-voxel-size metres` |  | target voxel cell size in metres (overrides -resolution when > 0) |

## kiln optimize

Optimize mesh triangle order for GPU vertex cache (Forsyth) and vertex-fetch locality, stripping degenerates and reporting ACMR/ATVR.

```sh
kiln optimize [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache-size N` | `16` | FIFO post-transform vertex cache size N for ACMR/ATVR reporting (1-128) |
| `-dedup` |  | merge vertices whose position, normal, tangent, UV, color, skin and morph deltas match exactly before reordering |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-optimized.glb) |

## kiln lodgen

Generate a calibrated, GPU-optimized game-engine LOD chain with surface deviation error and screen-size transition thresholds.

```sh
kiln lodgen [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cache-size N` | `16` | FIFO post-transform vertex cache size N for ACMR/ATVR reporting (1-128) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error bound` |  | optional QEM simplification error bound (0 disables) |
| `-o file` |  | combined multi-LOD output file ending in .glb containing \<name>\_LOD0, \<name>\_LOD1, ... |
| `-out-dir directory` |  | output directory for per-level \<stem>\_LOD\<n>.glb files and lods.json manifest (default out/\<stem>-lods when -o is unset) |
| `-pixel-error pixels` | `1.5` | screen-space geometric error pixels at 1080p used to calibrate screenSize thresholds |
| `-preset name` | `prop` | LOD ratio preset name (hero, prop, foliage or mobile); ignored when -ratios is set |
| `-ratios ratios` |  | explicit comma-separated decreasing triangle ratios in (0, 1\], such as 1.0,0.5,0.25,0.1 |

## kiln partition

Partition a level into 2D (XZ) or 3D (XYZ) spatial grid chunks with Forsyth vertex-cache optimization and a chunks.json streaming manifest.

```sh
kiln partition [flags] <level.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chunk-size length` | `16` | world-space edge length of each spatial grid cell |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `2d` | spatial grid mode: 2d (XZ) or 3d (XYZ) |
| `-out-dir directory` |  | output directory for chunk\_\*.glb files and chunks.json (default out/\<name>-chunks) |

## kiln collision

Fit physics colliders or a ragdoll rig (per-bone colliders, mass distribution and anatomical joint limits) to a model.

```sh
kiln collision [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glb .glb` |  | optional .glb \`file\` to write with fitted ragdoll bone colliders embedded as collision-only nodes |
| `-json` |  | write a JSON report to stdout |
| `-mass kg` | `70` | total character mass in kg for \`-ragdoll\` segment mass distribution |
| `-mode mode` |  | collider mode for \`.glb\` export: hull, box, capsule, decompose\[:N\] or bones\[:capsule\|box\] |
| `-o file` |  | output file (\`\*.ragdoll.yaml\` with \`-ragdoll\`, or \`.glb\` with \`-mode\`) |
| `-ragdoll` |  | generate per-bone ragdoll colliders, mass distribution and anatomical joint limits for a rigged character |

## kiln navmesh

Extract a walkable navigation mesh (slope, headroom, connected regions, convex polygons) and export its pathfinding graph or overlay .glb.

```sh
kiln navmesh [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | minimum vertical headroom clearance in metres (0 disables headroom raycasts) |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-glb .glb` |  | export a translucent visual walkable NavMesh .glb lifted by 0.02 m |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-max-step metres` | `0.4` | maximum vertical step height between adjacent walkable ledges in metres |
| `-min-area m2` | `0.5` | minimum connected walkable region area in m2; smaller islands are pruned |
| `-no-merge` |  | keep raw walkable triangles instead of merging coplanar faces into convex polygons |
| `-o file` |  | output navigation polygon and adjacency graph JSON file |

## kiln stack

Run a Blender-style ordered YAML modifier stack with procedural vertex-group masks and export to .glb, .obj, .stl, .3mf or .step.

```sh
kiln stack [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-stacked.glb) |
| `-stack file` |  | modifier stack YAML file (\*.modifiers.yaml) defining vertexGroups and ordered modifiers |

## kiln pivot

Set model origin/pivot, bake transforms, normalize scale/units and convert game-engine axes.

```sh
kiln pivot [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apply-transforms` |  | bake every drawable node's world transform into mesh vertices and reset node TRS to identity (always enabled) |
| `-cursor x,y,z` |  | world-space point x,y,z moved to (0, 0, 0) when -origin cursor is set |
| `-fit-height metres` |  | scale uniformly so total Y height equals target metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-pivot.glb) |
| `-offset x,y,z` |  | explicit translation x,y,z applied after -origin |
| `-origin mode` | `bottom-center` | origin mode moved to world (0, 0, 0): bottom-center, center, centroid, top-center, front-bottom, back-bottom, min-corner, keep or cursor |
| `-rotate-y degrees` |  | rotate mesh around the Y axis by degrees (e.g. 180 to flip -Z/+Z forward) |
| `-scale factor` | `1` | uniform scale multiplier factor (> 0) |
| `-snap-grid step` |  | quantize vertex coordinates to the nearest multiple of step (metres, > 0) and recompute normals |
| `-units mode` | `m` | unit conversion mode: m, cm-to-m, mm-to-m, in-to-m or ft-to-m |
| `-z-up-to-y-up` |  | convert raw Z-up Blender/CAD coordinates (x, y, z) to glTF Y-up (x, z, -y) |

## kiln transfer

Transfer vertex normals, UV0 coordinates or vertex colours from a source mesh or bounding ellipsoid onto a target mesh.

```sh
kiln transfer [flags] <target.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-attrs attributes` | `normals` | comma-separated attributes to transfer: normals, uv, colors |
| `-from file` |  | source mesh or scene file (.glb, .gltf, .obj, .stl or \*.scene.yaml) to sample attributes from |
| `-from-bounds` |  | alias for -from-sphere |
| `-from-sphere` |  | transfer smooth radial normals from the target mesh's own bounding ellipsoid instead of a source file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` |  | maximum world-space search distance in metres (0 unlimited) |
| `-mix factor` | `1` | blend factor in \[0, 1\] (0 keeps target attributes, 1 replaces with transferred values) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-transferred.glb) |

## kiln vcolor

Bake geometric fields (AO, curvature, height, slope, position, normal, solid) into COLOR\_0 vertex colours with RGBA channel packing.

```sh
kiln vcolor [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a field` |  | geometric field to pack into the alpha channel of COLOR\_0 |
| `-ao-distance metres` |  | maximum world-space ray distance for ao in metres (0 unlimited) |
| `-b field` |  | geometric field to pack into the blue channel of COLOR\_0 |
| `-bake field` |  | single geometric field to bake into RGB (ao, curvature, dirty, height, slope, position, normal, solid or solid:#rrggbb\[aa\]); excludes -r/-g/-b/-a |
| `-color #rrggbb` |  | uniform #rrggbb or \`#rrggbbaa\` hex colour for solid mode (default #ffffff) |
| `-g field` |  | geometric field to pack into the green channel of COLOR\_0 |
| `-invert` |  | invert RGB channels (1 - c) after baking and smoothing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels min,max` |  | remap contrast range as min,max (for example 0.2,0.8) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-vcolor.glb) |
| `-r field` |  | geometric field to pack into the red channel of COLOR\_0 |
| `-samples N` | `32` | hemisphere ray count N per vertex for ao baking (16-128) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-\<op>.glb) |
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
| `-impact x,y,z` |  | optional impact point x,y,z in metres to cluster smaller shards around |
| `-impact-bias float` | `0.7` | clustering strength in \[0, 1\] around -impact (used when -impact is set) |
| `-inner-color #rrggbb` | `#c4b9a8` | sRGB hex #rrggbb color for newly created interior cut faces (material fracture\_inner) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin metres` |  | gap between adjacent shards in metres (>= 0) so rigid bodies do not interpenetrate on spawn |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-fracture.glb) |
| `-pieces N` | `8` | number of Voronoi fracture shards N (>= 1) |
| `-repair` | `true` | automatically weld, orient and close non-watertight input meshes before fracturing |
| `-seed seed` | `1` | deterministic RNG seed for Voronoi point placement |

## kiln sculpt

Generate a watertight organic 3D mesh, optionally skinned to bones, from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj, .stl, .3mf or .step.

```sh
kiln sculpt [flags] <file.sculpt.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao-map size` | `auto` | bake deterministic SDF ambient occlusion into an occlusion map (or into the R channel of -orm-map) of size texels: auto (512, or up to 2048 while the UV charts do not fit, for a .glb sculpt that sets aoRadius, aoStrength or aoDarken, or when -orm-map bakes), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps) |
| `-ao-radius metres` |  | override SDF ambient-occlusion marching radius in metres (0 uses the file's aoRadius or an automatic radius from the sculpt's size) |
| `-ao-strength strength` | `-1` | override glTF occlusionTexture strength in \[0, 1\] (-1 uses the file's aoStrength or 1) |
| `-center` |  | center sculpted geometry at X=0, Z=0 (and Y=0 unless -ground) |
| `-color-texture size` | `auto` | bake the blended colours into a base-colour texture of size texels, sampling the sculpt per texel so colour edges stay crisp: auto (512, or up to 2048 while the UV charts do not fit, only when a baked AO or ORM map darkens the colours with aoDarken), off (keep them as vertex colours), or a power of two from 64 to 4096 (forces -unwrap-uv; bakes only when the colours differ) |
| `-decimate ratio` |  | optional QEM decimation target triangle ratio in (0, 1), instead of the file's triangles (excludes -target-tris) |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-ground` |  | shift sculpted geometry vertically so minY == 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map layer: normal` | `auto` | bake the surface detail the mesh does not hold, the layer: normal detail layers and any finer than the grid, into a tangent-space normal map of \`size\` texels: auto (1024, or 2048 when the UV charts do not fit or 1024 gives a normal layer fewer than 2 texels across its finest octave, for a .glb sculpt with a normal detail layer), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with -color-texture) |
| `-normalize-size metres` |  | uniformly scale sculpted geometry so its largest dimension equals metres |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>.glb) |
| `-orm-map size` | `auto` | bake a packed occlusion/roughness/metallic (ORM) map of size texels, blending per-material roughness and metallic smoothly across colorBlend with optional curvature modulation: auto (512, or up to 2048 while the UV charts do not fit, for a .glb sculpt that sets curvatureRoughness), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps) |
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

Inspect, mix, bake, split, mirror, prune, rename, normalize and author pose-space corrective morph targets (shape keys) on a GLB.

```sh
kiln shape [flags] list|mix|split|mirror|prune|rename|normalize|corrective <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim name` |  | corrective: embedded glTF animation clip name or animation YAML \`file\` to pose the rig |
| `-bake` |  | mix: bake blended morph deltas into the base mesh instead of adding a new morph target |
| `-drop names` |  | prune: comma-separated morph target names to remove |
| `-falloff metres` |  | split: half-width in metres of the smooth midline falloff band around X=0 (0 for a hard cut) |
| `-fps N` | `30` | corrective: frames per second N for -frame |
| `-frame frame` |  | corrective: 1-based animation frame at -fps to pose the rig (excludes -t) |
| `-joint name=rx,ry,rz` |  | corrective: extra local Euler XYZ rotation name=rx,ry,rz in degrees applied to a joint; repeatable |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map old=new` |  | rename: comma-separated old=new target name mappings |
| `-max-delta metres` |  | normalize: clamp each vertex delta magnitude to at most metres |
| `-mode mode` | `cosine` | split: midline falloff curve mode: cosine or linear |
| `-name name` |  | mix, mirror, corrective: output morph target name |
| `-o file` |  | output GLB file (default out/\<name>-\<op>.glb) |
| `-scale factor` | `1` | normalize: multiply morph target deltas by factor |
| `-sculpt file` |  | corrective: sculpted target mesh file (.glb, .gltf, .obj or .stl) in posed world space |
| `-suffix-l name` | `_L` | split: suffix for the +X (left) morph target name |
| `-suffix-r name` | `_R` | split: suffix for the -X (right) morph target name |
| `-t seconds` |  | corrective: animation time in seconds to pose the rig (excludes -frame) |
| `-target name` |  | split, mirror: source morph target name; normalize: optional comma-separated target names (empty affects all) |
| `-threshold metres` |  | prune: remove morph targets whose max vertex delta is \<= metres |
| `-weights name=weight` |  | mix: comma-separated name=weight pairs to blend (e.g. smile=0.6,browUp=0.4) |

## kiln morph

Generate procedural facial expression and prop/vehicle damage glTF morph targets (blendshapes), and inspect or audit morph target deltas.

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

## kiln cad

Build a watertight parametric polyhedral hard-surface assembly from a \*.cad.yaml file and export to .glb, .obj, .stl, .3mf or .step.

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
| `-ground` |  | shift assembly vertically so minY == 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>.glb) |
| `-palette-atlas` |  | pack opaque CAD parts into one .glb primitive with shared colour and metallic-roughness swatches, replacing part nodes and overlapping same-colour UV charts; refuses alpha, emission, transmission, coat, sheen and subsurface |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
| `-preview file` |  | optional studio MatCap/clay preview PNG file to render immediately |
| `-size WxH` | `480x480` | preview PNG size WxH (used with -preview) |
| `-unwrap-uv` |  | generate non-overlapping UV charts on the exported mesh, planar or unfolded flat per part, whichever gives its least-resolved triangles more texels; .glb and .obj output always has them |
| `-uv-size texels` | `1024` | scale the UV charts to fill the UV square and keep 8 texels between them for a texture of texels per side, a power of two from 64 to 4096, whatever the size of the model; .stl, .3mf and .step output needs -unwrap-uv |
| `-vertex-ao strength` |  | bake ambient occlusion into linear COLOR\_0 on a palette atlas, with strength from 0 (off) to 1 |

## kiln assemble

Compile and combine organic \*.sculpt.yaml parts (with skins), hard-surface \*.cad.yaml parts and procedural PBR materials into a standard .glb and/or \*.scene.yaml, or into .obj, .stl, .3mf or .step.

```sh
kiln assemble [flags] <file.assembly.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-exclude ids` |  | comma-separated part ids to omit from exported drawables while keeping them as fit/skin references |
| `-fast` |  | use the multi-core CPU fast preview rasterizer for -preview |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output combined mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>.glb) |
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
| `-count N` |  | target number N of placed instances (defaults to 100 when neither -count nor -density is set) |
| `-density pts/m^2` |  | target instance density in pts/m^2 of eligible surface area (excludes -count) |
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
| `-height metres` | `0.1` | cross-section height in metres for -profile rect |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-points x,y,z` |  | semicolon-separated x,y,z control points (e.g. "0,0,0;1,0.5,0;2,0,0") |
| `-profile profile` | `circle` | bevel cross-section profile: circle, rect, ribbon or custom |
| `-profile-segments N` | `12` | radial segments N for -profile circle |
| `-radius metres` | `0.05` | tube radius in metres for -profile circle |
| `-rigid-instances` |  | place rigid unbent instances oriented along the curve tangent instead of bending vertices (with -deform) |
| `-sag metres` |  | catenary gravity droop in metres along -Y between control points |
| `-segments N` | `16` | subdivisions N per control-point span |
| `-spline type` | `catmull-rom` | spline interpolation type: catmull-rom, bezier or polyline |
| `-stretch-to-fit` |  | stretch the deformed mesh or tiled array to span the full curve arc length (with -deform) |
| `-taper factor` | `1` | end profile scale factor linearly interpolated from 1 at start to factor at end |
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

Generate real-time game hair-card strips or concentric fur-shell layers.

```sh
kiln haircard [flags] [input.glb]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #rrggbb` |  | material base sRGB #rrggbb color (defaults to #3b2618 for cards; preserves source material for fur-shells) |
| `-curl factor` |  | helical wave curl amplitude factor (>= 0; omit for style default, -mode cards) |
| `-gravity factor` |  | gravity droop strength factor (omit for style default, -mode cards) |
| `-gravity-droop metres` |  | downward Y droop in metres at the outermost fur shell, scaling with h^2 (-mode fur-shells) |
| `-head file` |  | custom head mesh file (.glb/.gltf/.obj/.stl) to conform hair-card roots and drape over (-mode cards) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers N` | `8` | concentric shell layer count N (2-64, -mode fur-shells) |
| `-length metres` |  | strand length in metres for -mode cards (0 uses style default), or outer fur offset in \`metres\` for -mode fur-shells (0 uses 0.04) |
| `-mode mode` | `cards` | generation mode: cards or fur-shells |
| `-o .glb` |  | output .glb file (required) |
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
| `-erode N` |  | deterministic hydraulic erosion water droplets N (0-1000000) |
| `-erode-radius cells` | `3` | Gaussian hydraulic erosion brush radius in cells (1-16) |
| `-height metres` | `16` | maximum terrain elevation in metres (> 0) |
| `-height-out .png` |  | optional output 16-bit grayscale heightmap .png |
| `-heightmap .png` |  | external 8-bit or 16-bit grayscale heightmap .png file (overrides -preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb terrain file (required) |
| `-octaves N` | `6` | noise octave count N (1-12) |
| `-preset preset` | `mountains` | procedural terrain preset: mountains, hills, canyon, island, dunes, plateau |
| `-res N` | `128` | grid vertex resolution N or \`NxN\` (2-1024 per axis) |
| `-scale scale` | `1` | procedural noise frequency scale (> 0) |
| `-seed seed` |  | deterministic integer seed for noise and hydraulic erosion |
| `-size W` | `64` | world footprint W or \`WxD\` in metres (e.g. 64 or 64x32) |
| `-skirt metres` |  | vertical border skirt wall depth in metres (>= 0) to hide chunk seams |
| `-splatmap .png` |  | optional output RGBA splatmap .png (R=grass, G=rock, B=sand, A=snow) |
| `-uv-scale factor` | `1` | UV0 scale factor across the terrain (> 0; 1 maps \[0,1\] 1:1 to splatmap) |

## kiln splat

Generate 4-channel terrain splatmaps from heightmaps and bake height-lerp PBR composite textures.

```sh
kiln splat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bake` |  | also bake height-lerp albedo.png, normal.png and orm.png when generating a splatmap from -heightmap |
| `-biome preset` | `alpine` | built-in biome preset for splatmap rules and procedural PBR layers: alpine, desert, volcanic, coastal, forest |
| `-contrast N` | `0.2` | height-lerp blend sharpness N (0.01-1.00; lower is sharper, 1.0 approaches linear) |
| `-height-scale scale` | `16` | vertical elevation scale (> 0) for heightmap slope, concavity and macro normal derivation |
| `-heightmap .png` |  | input 8-bit or 16-bit grayscale heightmap .png to generate a normalized RGBA splatmap (and optional macro normals for baking) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layer-size pixels` | `128` | procedural biome PBR tile resolution in pixels (16-1024) |
| `-layers albedo=...;height=...;orm=...;normal=...` |  | optional comma-separated custom PBR layers (up to 4, R/G/B/A): a directory with albedo/height/normal/orm PNGs, albedo=...;height=...;orm=...;normal=..., \`albedo;height;orm\[;normal\]\`, or a single albedo image |
| `-noise N` | `0.15` | organic multi-octave fBM edge breakup strength N (0.00-1.00) |
| `-normal-strength multiplier` | `1` | tangent-space normal slope multiplier (>= 0) |
| `-out-dir directory` |  | output directory for splatmap.png, albedo.png, normal.png, orm.png and splat.json (required) |
| `-rules [name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]]` |  | optional comma-separated overrides for up to 4 splatmap layer rules: \[name=\]minAlt-maxAlt:minSlope-maxSlope\[:concavity\[:weight\]\] |
| `-seed seed` | `42` | deterministic integer seed for edge breakup noise and procedural biome layers |
| `-splatmap .png` |  | input 4-channel RGBA splatmap .png to bake height-lerp PBR composite textures (albedo, normal, ORM) |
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
| `-o .glb` |  | output .glb file (required) |
| `-points x,z` |  | semicolon-separated 2D x,z or 3D \`x,y,z\` Catmull-Rom control points (required) |
| `-roughness roughness` |  | optional material roughness override in \[0,1\] (defaults per mode) |
| `-segments N` |  | uniform arc-length segments N (0 auto-spaces every 0.5 m) |
| `-shoulder metres` | `0.6` | shoulder width per side in metres (>= 0; defaults per mode) |
| `-smooth-grade iterations` | `4` | longitudinal elevation smoothing iterations for driveable grades (>= 0) |
| `-terrain .glb` |  | optional input terrain .glb/\`.gltf\`/\`.obj\`/\`.stl\` mesh for vertical projection and carving |
| `-uv-scale scale` | `1` | V texture tiling scale multiplier along arcLength/width (> 0) |
| `-width metres` | `4` | main road, path or river surface width in metres (> 0) |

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
| `-o .glb` |  | optional output .glb Gerstner water mesh file |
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

Export a 3D scene (and one or more timeline cutscenes as named glTF clips, or a posed frame) to .glb, .obj, .stl, .3mf or .step.

```sh
kiln export [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim spec` |  | timeline cutscene spec (\[name=\]file.cutscene.yaml); repeatable or comma-separated to embed multiple named animation clips into one .glb, or single clip posed via -t/-frame |
| `-fps N` | `30` | cutscene sampling rate N in frames per second (1-240; needs -anim) |
| `-frame frame` |  | 1-based pose frame before exporting static geometry (needs single -anim; excludes -t) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-texture pixels` |  | downscale every texture the .glb embeds so its longer side is at most pixels (16-16384), renormalising normal maps (0 keeps sizes) |
| `-model-clips mode` | `keep` | mode for the glTF animations the scene's models carry: keep writes them into a .glb, drop leaves them out |
| `-o file` |  | output file ending in .glb, .obj, .stl, .3mf or .step (default out/\<scene name>.glb) |
| `-only ids` |  | comma-separated object ids (and descendants) to export (selection only) |
| `-t seconds` |  | pose time in seconds before exporting static geometry (needs single -anim; excludes -frame) |
| `-texture-format format` | `keep` | format of the .glb's textures: keep, png, or jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at quality 90 and keeps normal maps and images with alpha PNG |
| `-unit unit` |  | length unit of an .stl, .obj, .3mf or .step output: m, cm, mm or in (default mm for .stl and .3mf, m for .obj and .step) |
| `-up axis` |  | up axis of an .stl or .obj output: y or z (default z for .stl, as slicers expect, and y for .obj) |

## kiln retarget

Transfer humanoid motion, clip events and named morph targets from glTF or motion from BVH onto another humanoid rig.

```sh
kiln retarget [flags] -from <clips.glb|.gltf|.bvh> -to <rig.glb> -o <out.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip names` |  | comma-separated source clip names (default every named clip); for a .bvh, the name its motion is written as (default the file's stem) |
| `-fps second` | `30` | keyframes per second of the written clips |
| `-from file` |  | source model file (.glb or .gltf) whose animations to carry over, or a .bvh motion capture |
| `-from-map file` | `auto` | source bone map: auto, or a boneMap YAML file |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map file` | `auto` | target bone map: auto, or a boneMap YAML file mapping humanoid roles to the target's bones |
| `-o file` |  | output file (.glb): the target with the retargeted clips added (default \<target stem>.retargeted.glb) |
| `-to file` |  | target rigged model file (.glb) |

## kiln clip

Bake facial expressions, generate a humanoid rig's walk or run with footstep events, its idle, idle\_alt, crouch, sit, talk, sleep or patrol\_look with planted feet, its attacks, jump, hit reaction, cast, dodge, block, strafe\_l, strafe\_r, death, interact, climb, wave, cheer, guard\_salute or pickup\_ground with gameplay clip events, its fingers, wrists, eyes, jaw and blink keyed along on a full VRM skeleton, mirror, reverse, retime or loop a clip, crossfade two clips with their events, layer clips with NLA replace/additive blending and bone masks, apply F-Curve modifiers (stepped holds, fractal noise, smoothing, rotation limits, RDP keyframe decimation, quaternion flip filter, cycles and time envelopes), build pose-to-pose keyframe clips with Blender easing curves, evaluate and bake bone constraints (copy location/rotation/scale, limit rotation, damped track, track to, floor, two-bone IK), extract root motion or convert clips in-place, remap timing with non-uniform speed curves and hitstop holds, build a Motion Matching pose/trajectory feature database or search lowest-cost transition frames between clips, inspect or edit clip gameplay events and auto-detect footsteps, synthesize 2D locomotion blend-space clips from 2-4 weighted input clips, bake its hair and skirt springs into a clip, or play an NSGo Game animation graph with its machine events and morph weights, as a named glTF animation a cutscene's gltfClip plays, with the hair and skirt chains' swing simulated into it.

```sh
kiln clip [flags] walk|run|idle|idle_alt|attack|attack1|attack2|jump|hit|cast|crouch|dodge|block|strafe_l|strafe_r|death|interact|climb|sit|wave|cheer|talk|sleep|patrol_look|guard_salute|pickup_ground|mirror|reverse|retime|loop|join|layer|mix|curve|tween|constrain|rootmotion|speedcurve|database|search|events|blend2d|springs|graph|face <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-add t:name[:payload]` |  | events: comma-separated t:name\[:payload\] events to insert, e.g. 0.25:hit\_start,0.40:hit\_end |
| `-add-ref first` | `first` | layer, mix (-mode add): additive delta reference pose, first (overlay frame 0) or rest (rig rest pose) |
| `-anchor hips` | `hips` | join or loop: align hips, a planted foot (left or right), or auto-detect support. For join, velocity blends horizontal hip velocities. A travelling loop can adjust the supporting leg from its preceding swing |
| `-arm-swing degrees` |  | walk, run: degrees the arms swing either side of hanging (default 18 walking, 32 running) |
| `-at seconds` |  | search: query time in seconds within -from |
| `-auto-footsteps` |  | events: detect left/right foot plant onsets and insert footstep\_l and footstep\_r events |
| `-bake-yaw` |  | rootmotion: strip or extract Y-axis yaw rotation along with horizontal XZ translation |
| `-blend seconds` |  | loop or join: seconds to ease into the first pose or overlap with the next clip (default a quarter of the shorter length) |
| `-bounce metres` |  | walk, run: metres the hips rise and fall either side of their mean (default 0.02 leg lengths walking, 0.04 running) |
| `-cadence steps` |  | walk, run: steps per minute (default 110 walking and 165 running for 0.9 m legs, scaling with the square root of leg length) |
| `-clear` |  | events: remove all existing events before applying -add or -auto-footsteps |
| `-clip name` |  | mirror, reverse, retime, loop, join, layer, mix, curve, constrain, rootmotion, speedcurve: the rig's clip name to edit |
| `-clips names` | `all` | database: comma-separated clip names to index, or all; blend2d: weighted \`clip:weight\` pairs (2-4 clips), e.g. walk\_fwd:0.5,walk\_left:0.5 |
| `-constraints file` |  | constrain: declarative YAML file listing bone constraints evaluated each frame |
| `-curve string` |  | speedcurve: time-remapping preset: ease-in, ease-out, ease-in-out, hitstop or custom |
| `-cycle-count int` |  | curve (-cycles): total number of cycles to emit (default 2, range 1..100) |
| `-cycles N` |  | walk, run: N cycles of two steps (default 1); curve: F-Curve cycle mode, repeat, repeat-offset or mirrored |
| `-db file` |  | search: optional pre-built Motion Matching database JSON file from clip database |
| `-distance metres` |  | jump, dodge: metres forward the motion travels (default 0.8 leg lengths jumping, 0.9 dodging) |
| `-duration seconds` | `4` | idle: seconds, holding two breaths and one weight shift; idle\_alt, crouch, sit, talk, sleep, patrol\_look: loop seconds; attack, attack1, attack2, hit, cast, dodge, block, strafe\_l, strafe\_r, death, interact, climb, wave, cheer, guard\_salute, pickup\_ground: seconds (scaled with the square root of leg length); jump: seconds in all, the ground phases stretched around the flight; graph: seconds the graph plays |
| `-ease-in seconds` |  | layer, mix: overlay ease-in duration in seconds |
| `-ease-out seconds` |  | layer, mix: overlay ease-out duration in seconds |
| `-envelope t0:w0,t1:w1,...` |  | curve: piecewise-linear time envelope t0:w0,t1:w1,... scaling pose deltas from rest pose |
| `-expressions file` |  | bake morph.\<name> tracks from an animation YAML file over the output, or alone with clip face |
| `-fix-flips` |  | curve, rootmotion: unwrap 180/360-degree quaternion hemisphere flips across consecutive frames |
| `-flat-feet` |  | walk, run: keep each foot flat for its whole contact instead of rolling it heel to toe |
| `-foot-roll degrees` |  | walk, run: degrees the heel rises as the foot peels off its toe, after striking with its heel and rolling flat (default 30 walking, 40 running; the heel strike is half of it walking and a quarter running) |
| `-fps N` | `30` | keyframes N per second; a cycle or idle is rounded to whole frames of it so it loops on a frame |
| `-from name` |  | search: source clip name to transition out of |
| `-graph file` |  | graph: the NSGo Game animation graph file (\*.animgraph.yaml) to play on the rig, whose clips, masks and parameters are checked against it |
| `-ground id` |  | walk, run: visible support mesh id in -ground-scene, incompatible with -in-place |
| `-ground-scene file` |  | walk, run: rest terrain scene file in rig coordinates, with -ground |
| `-height metres` |  | jump: metres the hips rise above where they leave the ground (default 0.35 leg lengths), setting the time in the air |
| `-hitstop-at 0..1` | `0.5` | speedcurve (-curve hitstop): normalized source time in 0..1 where the hitstop hold occurs |
| `-hitstop-hold seconds` | `0.15` | speedcurve (-curve hitstop): hitstop freeze duration in seconds |
| `-in-place` |  | walk, run, strafe\_l, strafe\_r: keep the hips over the origin, the planted feet sliding back, for sprites and engines that move the character themselves; jump, dodge: stay at the origin |
| `-intensity factor` | `1` | attack, attack1, attack2, jump, hit, cast, crouch, dodge, block, strafe\_l, strafe\_r, death, interact, climb, sit, wave, cheer, talk, sleep, patrol\_look, guard\_salute, pickup\_ground: factor scaling how far the body moves from standing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-land both` | `both` | jump: both feet land together, or one, the -side foot first and the other a few frames later |
| `-limit-rot minX,maxX,minY,maxY,minZ,maxZ` |  | curve: clamp masked bones' Euler XYZ angles to minX,maxX,minY,maxY,minZ,maxZ degrees |
| `-list` |  | events: inspect existing clip events without writing an output .glb |
| `-map file` | `auto` | bone map: auto, or a boneMap YAML file mapping humanoid roles to the rig's bones |
| `-mask names` |  | layer, mix, curve: bone mask preset (upper\_body, lower\_body, arms, head, spine, all) or comma-separated bone names |
| `-mask-children` | `true` | layer, mix, curve: expand explicit bones in -mask to their hierarchy descendants |
| `-match seconds` |  | join: search up to seconds into the next clip for the closest pose and motion, trimming earlier keys and events |
| `-mode replace` | `replace` | layer, mix: blend mode, replace or add; rootmotion: \`in-place\` or extract |
| `-name name` |  | name of the written clip, replacing one of that name (default the operation's name for a generated clip, the -state or graph for graph, else the edited clip's) |
| `-next name` |  | join: second clip name on the same rig |
| `-noise amplitude` |  | curve: deterministic fractal noise amplitude (degrees for rotation, scaled metres for root/translating bones) |
| `-noise-freq Hz` | `2` | curve: fractal noise frequency in Hz |
| `-noise-seed seed` |  | curve: deterministic noise seed |
| `-o file` |  | output file (.glb): the rig with the clip added, which may be the input (default \<input stem>.clips.glb) |
| `-offset seconds` |  | layer, mix: overlay start time in seconds |
| `-overlay name` |  | layer, mix: overlay clip name layered onto -clip |
| `-platform-anim file` |  | walk, run: timeline cutscene file carrying the rig with the rigid motion of -ground |
| `-points u:s` |  | speedcurve (-curve custom): comma-separated u:s control points from 0 to 1, e.g. 0:0,0.3:0.6,0.5:0.65,1:1 |
| `-remove names` |  | events: comma-separated event names to remove |
| `-repeat repeats` | `1` | layer, mix: number of consecutive overlay repeats |
| `-root-bone name` | `Root` | rootmotion (-mode extract): target skeleton root bone name (created above hips if absent) |
| `-rule rule` |  | constrain: inline bone constraint rule (repeatable), e.g. floor:LeftFoot:0.02 or copy\_rotation:Weapon:RightHand:1.0 |
| `-set name=value` |  | graph: give a parameter a value, name=value, repeatable: a number, from:to for a float ramped over -duration (a sweep across a blend space), true or false for a bool, or the seconds at which a trigger fires |
| `-shift seconds` |  | events: shift existing event timestamps by seconds, clamped to \[0, duration\] |
| `-side left` |  | attack, attack1, attack2, dodge, block, interact, wave, guard\_salute, pickup\_ground: left or right (default right, left for attack2's overhead chop); jump -land one: the foot that lands first (default right) |
| `-simplify tolerance` |  | curve: Ramer-Douglas-Peucker keyframe decimation tolerance (degrees for rotation, units for translation/scale/morph) |
| `-smooth iterations` |  | curve: Gaussian smoothing iterations over sampled channels |
| `-smooth-window frames` | `5` | curve: Gaussian smoothing kernel width in frames |
| `-spec file` |  | tween: declarative keyframe YAML file listing timed poses, inline bone transforms, morph weights, Blender easing curves and clip events |
| `-speed factor` | `1` | retime: playback rate factor; 2 plays twice as fast in half the time |
| `-spring-loop auto` | `auto` | -springs bake: auto, yes or no: whether the clip is a cycle, whose springs are played over until they swing the same way each time so it still loops; auto takes walk, run, idle, idle\_alt, crouch, strafe\_l, strafe\_r, climb, sit, talk, sleep, patrol\_look and loop as cycles, the one-shot actions not, and other clips by whether their last pose is their first |
| `-springs bake` | `bake` | the springs of the rig's VRMC\_springBone setup, which kiln rig -chains writes for its hair and skirt chains: bake simulates their swing over the clip and keys it in, colliding with the legs, hips, head, neck and chest; live keys only the skirt helpers' following of the thighs and leaves the chains to an engine's springs; off leaves them as the clip keys them |
| `-stairs` |  | walk, run: fit footfalls to level treads and clear risers on -ground |
| `-state name` |  | graph: start every machine layer that has the state name in it, instead of at its entry |
| `-step N` |  | curve: quantize sampling to N-frame holds with STEP interpolation |
| `-step-height metres` |  | walk, run: metres a swinging foot lifts (default 0.08 leg lengths walking, 0.22 running) |
| `-stride metres` |  | walk, run: metres one foot travels per cycle (default 1.3 leg lengths walking, 1.9 running) |
| `-sway metres` |  | idle: metres the hips shift side to side (default 0.025 leg lengths) |
| `-to name` | `all` | search: target clip name, comma-separated names, or all |
| `-top frames` | `5` | search: number of lowest-cost transition frames to return |
| `-travel-speed m/s` |  | walk, run: target ground speed in m/s before in-place removal, instead of -stride; optionally set -cadence |
| `-trim start,end` |  | retime: start,end seconds of the clip to keep (default all of it) |
| `-weight 0..1` | `1` | layer, mix: layer influence in 0..1 |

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
| `-fps fps` | `24` | simulation and animation fps (1-120) |
| `-frames frames` |  | simulation frames (0 uses 60 static or 24 with -animate; max 600) |
| `-gravity gravity` | `-9.81` | vertical gravity acceleration in m/s^2 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | smoothly blend the last 25% of frames into frame 0 for a seamless loop (needs -animate) |
| `-o .glb` |  | output .glb file (required) |
| `-pin mode` |  | pinned vertices mode: top, left, right, corners, top-corners, none (empty uses preset default) |
| `-preset preset` |  | built-in cloth sheet preset: flag, banner, drape, curtain (default flag when no input mesh is given) |
| `-res NX,NY` | `24,24` | grid subdivisions NX,NY (2-256 per axis) for built-in presets |
| `-seed seed` |  | deterministic integer seed for wind Perlin turbulence |
| `-size W,H` |  | cloth sheet W,H in metres for built-in presets (empty uses preset default) |
| `-stiffness stiffness` | `0.9` | PBD constraint stiffness in \[0, 1\] |
| `-substeps substeps` | `4` | PBD solver substeps per frame (1-64) |
| `-thickness thickness` | `0.01` | collision surface offset thickness in metres (>= 0) |
| `-turbulence turbulence` | `0.3` | Perlin wind turbulence intensity (>= 0, relative to wind speed) |
| `-wind vx,vy,vz` | `0,0,0` | wind velocity vector vx,vy,vz in m/s |

## kiln rig

Fit a humanoid skeleton named for NSGo Game's humanoid roles, or a quadruped one, to an unskinned mesh and weight it by geodesic voxel binding, or transfer, smooth, mirror, clean, limit and normalize skin weights, so kiln retarget and gltfClip animate it.

```sh
kiln rig [flags] <model.glb|.gltf|.obj|.stl>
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
| `-front axis` | `+z` | axis the character faces in the loaded model: +x, -x, +y, -y, +z or -z; the output faces +Z |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-landmark name=x,y,z` |  | place a landmark at name=x,y,z metres in the loaded model's frame instead of where the fit finds it: a humanoid's crotch, armpit.L/R, hips, spine, chest, neck, head, headTop, clavicle, shoulder, elbow, wrist, handTip, hip, knee, ankle or toe, a quadruped's pelvis, spine, chest, neck, head, nose, tailBase, tail1, tail2, tailTip, scapula, shoulder, elbow, wrist, frontPaw, frontToe, hip, knee, hock, hindPaw or hindToe, limbs with .L or .R (the character's left and right); repeatable |
| `-limit-weights N` |  | keep at most N bone influences per vertex (1-4; 4 for glTF/game engines) and renormalize the remaining weights to 1.0 |
| `-mirror-dir direction` | `+to-` | mirror direction for -mirror-weights: +to- copies from positive to negative side, -to+ from negative to positive |
| `-mirror-weights axis` |  | symmetrize skin weights across axis (x, y or z) by matching mirrored rest positions and swapping L/R bone pairs (.L/.R, \_L/\_R, Left/Right) |
| `-normalize-weights` |  | ensure every skinned vertex's weights sum strictly to 1.0, assigning zero-weight vertices to joint 0 |
| `-o file` |  | output file (.glb) (default out/\<name>-rigged.glb) |
| `-orient axes` | `world` | joint rest axes: world keeps the world axes; bone turns each joint's +Y along its bone with +Z to the front, as a sculpt's orient: bone |
| `-outfit pieces` |  | experimental, opt-in: with -body, build the outfit from the garment library's pieces, comma-separated, fitted to the body and, with -body-front, the concept, in place of the model's clothing: boots, bracelet, brooch, buttons, skirt, bow, blouse, sailor-collar, sash; generated keeps the model's clothing that lies away from every piece built. The body's faces under the opaque pieces go; the skirt hangs from the Skirt chains, the boots, cuffs, buttons, brooch, bow and bracelet each wholly from one bone. With -body-overlay, the outfit's comparison with the concept's clothing goes to prefix-outfit-front.png and -back.png |
| `-outfit-fit mode` |  | with -outfit, mode mesh fits the pieces to the model's own clothing before it goes: each takes the clothing's volume, hems, folds and sizes, and keeps its own clean mesh, UVs and flat colours |
| `-preview file` |  | also render the skin weights to PNG file: each vertex in the colour of its bones, blended by weight, the colours listed with the bones in -json, so a joint that pulls on the wrong part shows |
| `-size WxH` | `480x480` | -preview size WxH |
| `-smooth-factor factor` | `0.5` | blend factor (0-1) per iteration for -smooth-weights |
| `-smooth-weights iterations` |  | run iterations passes of Laplacian smoothing on vertex skin weights across mesh neighbors, keeping the top 4 influences normalized to 1.0 |
| `-template template` | `humanoid` | skeleton template to fit: humanoid, standing in a T-, A- or I-pose, or quadruped, standing on four legs and facing the -front axis |
| `-transfer-weights source.glb` |  | transfer skeleton and vertex skin weights from a rigged source.glb (.glb or .gltf) onto the input mesh by nearest-surface barycentric interpolation, skipping auto-rigging |
| `-up axis` | `+y` | axis the character stands along in the loaded model, after its format's own frame (an .stl is read Z-up): +x, -x, +y, -y, +z or -z; the output stands along +Y |
| `-view preset` |  | look at the -preview from the preset front, back, right (or side), left, top, bottom (orthographic) or iso, or from az,el in degrees, instead of the studio camera at 32,22 |
| `-voxels N` | `160` | voxels N along the character's height that the fit and the weights work at (48-256) |

## kiln pose

Bake an animated/rigged pose snapshot to a static .glb, save and apply \*.pose.yaml pose library assets, rename or inspect skeleton bones, and edit rig armatures (add-bone, delete-bone, reparent, symmetrize, align-roll).

```sh
kiln pose [flags] [bake]|save|apply|rename|bones|add-bone|delete-bone|reparent|symmetrize|align-roll <rig.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim string` |  | save: alias for -clip, naming the glTF clip to sample |
| `-as-clip clip` |  | apply: write the pose as a named 1-second hold glTF animation clip instead of modifying rest nodes; excludes -bake-rest |
| `-axis +y` | `+y` | align-roll: local bone primary axis aligned to head->tail (+y or \`+z\`) |
| `-bake-rest` |  | apply: bake the pose into the model's rest pose, deforming skinned meshes and recomputing inverse bind matrices; excludes -as-clip |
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
| `-o file` |  | output file (bake: \<stem>.static.glb; save: \<stem>.pose.yaml; apply: \<stem>.posed.glb; rename: \<stem>.renamed.glb; armature edits: \<stem>.edited.glb) |
| `-parent name` |  | add-bone: parent bone name (defaults to skeleton root); reparent: new parent bone \`name\` |
| `-pos x,y,z` |  | add-bone: local translation x,y,z relative to -parent (default 0,0,0) |
| `-pose file` |  | apply: input \*.pose.yaml file to apply |
| `-preset preset` |  | rename: built-in bone naming preset (mixamo-to-vrm or vrm-to-unity) |
| `-ratio float` | `-1` | bake: normalized clip progress in \[0, 1\] (overrides -time when set) |
| `-recalc-tangents` | `true` | bake: recompute vertex tangents for triangle primitives with normals and UV0 |
| `-rot rx,ry,rz` |  | add-bone: local Euler XYZ rotation rx,ry,rz in degrees relative to -parent (default 0,0,0) |
| `-t seconds` |  | save: sample time in seconds within -clip; excludes -frame |
| `-time seconds` |  | bake: sample time in seconds clamped to \[0, clipDuration\] |

## kiln vrm

Export a humanoid kiln rig rigged as a VRM 1.0 avatar: its bones, the expressions its morph targets drive, springs from its hair and skirt chains and MToon materials, in a T-pose.

```sh
kiln vrm [flags] <rigged.glb>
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

## kiln uv

Project, unwrap, rectify, align, fix overlaps, pack, transform, UDIM-pack, manage UV0/UV1 lightmap channels and audit 2D UVs (Smart UV Project, LSCM conformal unwrap, island rectify and axis alignment, overlap detection and auto-repack, mipmap margin bleed audit, box/cylinder/sphere/unfold, texel-density and UDIM packing, transforms/flip/normalize, non-overlapping lightmap UV2 generation, channel copy/swap/drop, coverage, lightmap readiness and stretch heatmap).

```sh
kiln uv [flags] <scene.yaml|model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align-islands` |  | rotate each UV island around its centroid to align its minimum-area oriented bounding box to U/V axes |
| `-angle-limit degrees` | `66` | face angle limit in degrees (0-90) for -project smart and -project lscm |
| `-audit-uv2` |  | audit TEXCOORD\_1 (UV2s) lightmap readiness (shorthand for -channel 1) |
| `-axis axis` | `y` | symmetry axis (x, y or z) for -project cylinder and -project sphere |
| `-channel 0` |  | UV channel to audit and render (0 = TEXCOORD\_0, \`1\` = TEXCOORD\_1) |
| `-copy-uv src:dst` |  | copy UV channel src:dst (0:1 or 1:0) |
| `-drop-uv2` |  | strip TEXCOORD\_1 (UV2s) from meshes to save VRAM |
| `-fix-overlaps` |  | detect cross-island UV triangle overlaps and repack colliding islands into non-overlapping \[0,1\]^2 space with -margin padding |
| `-flip-u` |  | mirror UVs horizontally around u=0.5 (u' = 1 - u) |
| `-flip-v` |  | mirror UVs vertically around v=0.5 (v' = 1 - v) |
| `-generate-uv2` |  | generate non-overlapping \[0,1\]^2 lightmap UVs in TEXCOORD\_1 (UV2s), preserving TEXCOORD\_0 (UVs) intact |
| `-heatmap mode` | `coverage` | UV PNG visualization mode: coverage or stretch |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin margin` | `4` | pixel margin between packed UV islands and atlas border (0-256) |
| `-margin-audit` |  | audit minimum pixel gutter between distinct UV islands and from the \[0,1\]^2 border against -min-gutter-px at -tex-size |
| `-min-gutter-px pixels` | `4` | minimum required mipmap bleed margin in pixels for -margin-audit |
| `-no-rotate` |  | lock UV island orientation during packing |
| `-normalize-uv` |  | fit all UVs tightly into \[0,1\]^2 preserving aspect ratio (respects -margin and -uv-size) |
| `-o file` |  | output UV layout PNG or UV-modified GLB file (default out/\<name>-uv.png, or out/\<name>-uv.glb when modifying UVs) |
| `-object id` |  | optional object id (and descendants) to inspect or modify instead of the whole scene |
| `-pack` |  | repack UV islands into \[0,1\]^2 with uniform world-scale texel density |
| `-project mode` |  | UV projection/unwrap mode: smart, box, cylinder, sphere, unfold or lscm |
| `-rectify` |  | straighten UV island boundaries to axis-aligned rectangles and relax interior UVs |
| `-seams mode` | `auto` | seam cutting mode for -project lscm: auto, sharp or symmetry |
| `-size pixels` | `512` | square output PNG image size in pixels (64-4096) |
| `-stretch` |  | render stretch heatmap PNG (shorthand for -heatmap stretch) |
| `-swap-uv` |  | swap UV0 (TEXCOORD\_0) and UV1 (TEXCOORD\_1) and regenerate tangents for the new UV0 |
| `-tex-size pixels` | `1024` | texture size in pixels (64-8192) for -margin-audit |
| `-texel-density px/m` |  | target texel density in px/m for packing (0 maximizes atlas fill) |
| `-udim N` |  | pack UV islands across N UDIM tiles (1001, 1002, ...) balanced by island area |
| `-udim-by-material` |  | pack UV islands into one UDIM tile per material (1001, 1002, ...) |
| `-uv-offset du,dv` |  | translate UVs by du,dv |
| `-uv-rotate degrees` |  | rotate UVs counter-clockwise around (0.5, 0.5) by degrees |
| `-uv-scale sx[,sy]` |  | scale UVs around (0.5, 0.5) by sx\[,sy\] |
| `-uv-size pixels` | `1024` | target atlas size in pixels (64-4096) for packing and texel density calculation |
| `-uv2-angle degrees` | `66` | face angle limit in degrees (0-90) for -generate-uv2 Smart UV charting |
| `-uv2-margin margin` | `4` | pixel margin between packed lightmap UV2 charts and atlas border (0-256) |
| `-uv2-size pixels` | `1024` | target lightmap atlas size in pixels (64-4096) for -generate-uv2 and UV2 auditing |

## kiln trim

Map modular mesh faces onto named trim-sheet UV bands with world-scale U tiling, and render labeled trim-sheet layout guides.

```sh
kiln trim [flags] map <model.glb|scene.yaml> -sheet <file.trim.yaml> | guide <file.trim.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file for map (default out/\<name>-trim.glb) or PNG \`file\` for guide (default out/\<name>-trim-guide.png) |
| `-object id` |  | map: optional object id (and descendants) to map instead of the whole scene |
| `-sheet file` |  | map: declarative trim-sheet spec file (\*.trim.yaml) |
| `-size pixels` | `1024` | guide: square output PNG image size in pixels (64-4096) |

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

Turn a concept image or turnaround sheet into reference masks and a \*.reference.yaml for compare and fit: key out the background, split the views, and scale them to a stated real height.

```sh
kiln reference [flags] <image.png | image.jpg>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg auto` | `auto` | how the background is keyed: auto (alpha when any pixel is not opaque, else the top-left pixel's colour), alpha, corner (the top-left pixel's colour), or a '#rrggbb' colour |
| `-height metres` |  | the subject's real height in metres, measured as the tallest front, back, right or left view's subject (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output reference file (default out/\<image name>.reference.yaml); each view's mask is written beside it as \<name>-\<view>.png |
| `-rect VIEW=X,Y,W,H` |  | a view's rectangle in the image, as VIEW=X,Y,W,H in pixels from the top-left corner, instead of finding it; repeatable, for every view or none |
| `-tol int` | `32` | largest difference (0-255) from the background colour on every channel that a pixel may have and still be background, when keying by colour |
| `-views views` | `front` | the views the image shows, comma-separated, left to right: front, back, right, left, top or bottom |

## kiln compare

Compare a model's silhouettes with orthographic reference images at the reference's own scale: IoU, extents and over/under regions attributed to parts.

```sh
kiln compare [flags] <scene.yaml | file.sculpt.yaml | file.cad.yaml | file.assembly.yaml | model.glb|.obj|.stl> [file.reference.yaml]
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

## kiln inspect

Report the built scene's counts, bounds, camera, lights, islands and, with -anim, its animation over every frame, with every diagnostic, and measure clearances, sections and wall thickness of a scene or model; CPU only unless -render.

```sh
kiln inspect [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>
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
kiln check [flags] <scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl | file.animgraph.yaml | directory>...
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-anim-contacts` |  | with -anim, pose every frame and warn on objects that intersect though apart at rest, dip under y=0, slide while planted on it, or jump between frames, and on skin that collapses around a twisted joint or passes through itself, and on cloth3d folds that cross themselves at simulation ticks between or on output frames |
| `-anim-ground string` |  | with -anim-contacts, measure foot sliding and penetration against the upper surface of a static scene mesh by object ID |
| `-anim-platform string` |  | with -anim-contacts, measure sliding and penetration relative to a moving rigid mesh by object ID |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-budget preset` |  | game-asset budget preset: mobile (5k tris, 10k verts, 2 mats, 8 draw calls, 64 bones, 1024 texels, 4 MiB textures), desktop (30k, 60k, 8, 32, 128, 2048, 32 MiB) or hero (100k, 200k, 16, 64, 256, 4096, 128 MiB); each also requires UVs and checks -pbr-ranges |
| `-camera id` |  | render through the camera with this id instead of the scene's current camera: a camera object, or a glTF camera node of a model as \<object>/\<node name> or \<object>/#\<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts |
| `-collider-tolerance metres` |  | how far, in metres, a model's collision node may reach past its visual mesh before a collider-overshoots warning (0: 5% of the model's longest side) |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-max-bones N` |  | fail if total skin bone count exceeds N (overrides -budget) |
| `-max-draw-calls N` |  | fail if visible mesh parts, one draw call each, exceed N (overrides -budget) |
| `-max-materials N` |  | fail if distinct material count exceeds N (overrides -budget) |
| `-max-texel-spread ratio` |  | fail if the highest texel density of a textured part is more than ratio times the lowest |
| `-max-texture-mb MiB` |  | fail if the textures' estimated GPU memory, block-compressed (BC7 or ASTC 4x4, a byte per texel) with full mip chains, exceeds MiB (overrides -budget) |
| `-max-texture-size texels` |  | fail if a texture's longer side exceeds texels (overrides -budget) |
| `-max-tris N` |  | fail if visible triangle count exceeds N (overrides -budget) |
| `-max-verts N` |  | fail if visible vertex count, after UV and normal seams split vertices, exceeds N (overrides -budget) |
| `-min-clearance length` |  | fail on objects whose meshes intersect, or are closer than length without touching, in metres or with a unit such as 0.5mm |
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
| `-require-grounded` |  | fail if asset bottom minY deviates from y=0 by more than 0.01 m |
| `-require-uv` |  | fail if any visible mesh part lacks UV coordinates |
| `-require-watertight` |  | fail if any visible mesh is non-watertight or has inverted winding |
| `-seed N` |  | replace a \*.sculpt.yaml or \*.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with N |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `960x540` | viewport WxH the framing checks measure against, such as the size you will render at; nothing is rendered |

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
| `-profile profile` | `nsgo` | target engine budget profile: mobile, desktop, vr, web or nsgo |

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
kiln schema [cad|sculpt|assembly|reference|texture|character|batch|scene|material|animation|cutscene]
```

No flags.

## kiln spec

Print a compact language reference of an authoring format, generated from its parser's tables: every key, type, default and unit, and an example; without a format, list the formats.

```sh
kiln spec [cad|sculpt|assembly|reference|texture|character|batch|scene|material|animation|cutscene]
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
| `-atlas-size pixels` | `1024` | target atlas width in pixels (16-4096) |
| `-depth` | `true` | bake a pixel-aligned linear normalized depth atlas (depth.png) in -mode octahedral |
| `-device device` | `cpu` | render device: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device |
| `-grid N` | `8` | octahedral grid resolution N (2-32, produces NxN views) for -mode octahedral |
| `-hemi` | `true` | bake upper-hemisphere octahedral directions (ground-based props/trees); set -hemi=false for full-sphere assets |
| `-hide ids` |  | comma-separated object ids to hide |
| `-isolate ids` |  | comma-separated object ids to isolate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mesh .glb` |  | optional single-quad impostor card .glb file to write in -mode octahedral, sized to the bounding sphere |
| `-mode mode` | `octahedral` | far-LOD bake mode: octahedral (NxN octahedral impostor atlas), cross (2 crossed quads = 4 tris), tri (3 star-crossed quads = 6 tris) or quad (1 card = 2 tris) |
| `-msaa N` | `4` | multisample count N, 1 or 4 |
| `-no-cache` |  | build a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary |
| `-normal-space space` | `tangent` | normal atlas coordinate space for -mode octahedral: tangent (camera/tangent space) or world (world space) |
| `-normals` | `true` | bake a pixel-aligned normal atlas (normal.png in octahedral mode, or \<stem>\_normal.png + embedded NormalTexture in cross-card modes) |
| `-o directory` |  | output directory for -mode octahedral (default out/\<name>-impostor) or output \`.glb\` file for -mode cross\|tri\|quad (default out/\<name>-billboard.glb) |
| `-param name=value` |  | set a \*.cad.yaml, \*.sculpt.yaml or \*.assembly.yaml file's top-level param to name=value, in the file's units; repeatable |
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
| `-fill-holes` |  | detect open boundary edge loops up to -max-hole-edges and cap them via ear-clipping or centroid fan |
| `-hard-angle degrees` | `45` | dihedral angle threshold in degrees (0-180) above which -weighted-normals splits sharp edges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-uv-seams` |  | with -weld, preserve UV seam boundaries by only merging vertices whose UVs also match |
| `-max-hole-edges N` | `32` | maximum boundary edge count N for a hole loop to be filled by -fill-holes |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-repaired.glb) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-blend factor` | `0.75` | blend weight factor (0-1) for -spherical-normals |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-foliage.glb) |
| `-pivot-mode mode` | `xz` | TEXCOORD\_1 pivot encoding mode: xz (normalized local XZ) or height-radius |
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
| `-chunks N` | `12` | number of Voronoi fracture chunks N (>= 1) |
| `-explode-preview metres` |  | optional outward exploded-view spacing in metres (>= 0) for inspection |
| `-impact x,y,z` |  | optional impact point x,y,z in metres to cluster finer shards and orient explosion directions |
| `-inner-color #rrggbb` |  | optional sRGB hex #rrggbb color for interior cut faces (defaults to material preset) |
| `-inner-roughness float` |  | optional PBR roughness in \[0, 1\] for interior cut faces (defaults to material preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `wood` | material physics preset: wood, stone, glass, metal, ceramic, concrete |
| `-out-dir directory` |  | output directory for intact.glb, fractured.glb and destruct.json (default out/\<name>-destruct) |
| `-radial-bias float` | `0.7` | clustering strength in \[0, 1\] concentrating finer shards near -impact |
| `-seed seed` | `1` | deterministic RNG seed for Voronoi chunk placement |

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
| `-ground-color #rrggbb` | `#3b352e` | lower hemisphere ground bounce sRGB color #rrggbb |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | write linear HDR-clamped RGB instead of sRGB-encoded PNG |
| `-o file` |  | output lightmap PNG file (default out/\<name>-lightmap.png) |
| `-samples N` | `16` | jittered shadow ray samples per texel N (1..256) |
| `-seed seed` | `1` | deterministic RNG seed for shadow and hemisphere sampling |
| `-size pixels` | `512` | square lightmap resolution in pixels (16..4096) |
| `-sky-color #rrggbb` | `#8eb4e6` | upper hemisphere sky sRGB color #rrggbb |
| `-sun-angle degrees` | `2` | sun disc angular radius in degrees for soft shadow penumbras (0..45) |
| `-sun-color #rrggbb` | `#fff6e5` | direct sun light sRGB color #rrggbb |
| `-sun-dir x,y,z` | `0.4,0.85,0.35` | world-space direction vector pointing toward the sun x,y,z |
| `-sun-intensity scale` | `1.2` | direct directional sun intensity scale (>= 0) |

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
| `-o .glb` |  | output .glb file (required unless -flowmap is set) |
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

Bake deterministic wind-cloth simulation into morph-target animation GLB or Vertex Animation Texture (VAT) bundle.

```sh
kiln clothbake [flags] <cloth.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damping damping` | `0.04` | per-frame velocity damping in \[0, 0.99\] |
| `-format format` | `morph` | export format: morph, vat |
| `-fps fps` | `24` | simulation and playback fps (1-120) |
| `-frames frames` | `24` | captured animation frames (2-600) |
| `-gravity gravity` | `-9.81` | vertical gravity acceleration in m/s^2 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | cross-fade tail frames smoothly into frame 0 for a seamless cycle |
| `-o .glb` |  | output .glb file (required for -format morph unless -out-dir is set) |
| `-out-dir directory` |  | output directory for -format vat bundle (vat\_pos.png, vat\_norm.png, clothbake.json and base .glb) |
| `-pin mode` | `auto` | vertex pinning mode: auto, vcolor, top, bottom, left, right, corners (auto uses COLOR\_0.R==0 pins when present, else top) |
| `-seed seed` |  | deterministic integer seed for wind turbulence |
| `-stiffness stiffness` | `0.9` | PBD constraint stiffness in \[0, 1\] |
| `-turbulence turbulence` | `0.3` | Perlin wind turbulence intensity (>= 0) |
| `-warmup frames` | `24` | pre-capture settle frames (0-600) |
| `-wind vx,vy,vz` | `2,0,0` | wind velocity vector vx,vy,vz in m/s |

## kiln sign

Generate procedural game signage, banners, billboards and wayfinding props.

```sh
kiln sign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #rrggbb` |  | display background sRGB #rrggbb color (default per sign type) |
| `-emissive strength` |  | emissive strength for the sign display face (neon-sign and holo-kiosk default to 2.0 when unset) |
| `-fg-color #rrggbb` |  | display foreground/text sRGB #rrggbb color (default per sign type) |
| `-height height` |  | sign display height in meters (0 uses sign-type default) |
| `-icon icon` | `none` | emblem icon: none, arrow-left, arrow-right, arrow-up, skull, sword, shield, potion, star, or hazard |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-text text` |  | display text rendered onto the sign face |
| `-type type` | `road-sign` | sign type: road-sign, tavern-sign, neon-sign, war-banner, notice-board, holo-kiosk, or milestone |
| `-width width` |  | sign display width in meters (0 uses sign-type default) |

## kiln emitter

Generate game particle emitter definitions and baked preview VFX meshes.

```sh
kiln emitter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count count` |  | maximum live particle count (> 0; 0 uses preset default) |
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

## kiln retargetmap

Detect humanoid skeleton naming conventions, rename rigs across engines (Mixamo, Unreal, Unity, Rigify, VRM) and build source-to-target retarget maps.

```sh
kiln retargetmap [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-inspect` |  | detect the skeleton's naming convention and map its joints to the 22 canonical humanoid slots and optional fingers (default when neither -to nor -target is given) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map file` |  | write the canonical bone map or source-to-target pair map JSON to file |
| `-o file` |  | output file (.glb) for -to rename (default \<stem>.\<convention>.glb) |
| `-target file` |  | target rigged file (.glb or .gltf) to compute a direct source-to-target retarget pair map and bone-length scale ratios |
| `-to convention` |  | rename mapped skeleton joints to target engine convention: mixamo, unreal, unity, rigify or vrm |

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

## kiln lighting

Build a calibrated studio light rig and exposure report for a GLB asset or scene YAML.

```sh
kiln lighting [flags] [asset.glb | scene.yaml]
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
kiln skinbind [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bones N` | `5` | bone count N for -skeleton spine (1-256) |
| `-falloff f` | `2.5` | weight falloff exponent f (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-influences N` | `4` | maximum bone influences per vertex N (1-4) |
| `-method method` | `heat` | skin-weight solver method: heat (Laplacian mesh-graph heat diffusion) or distance (smooth inverse-distance envelope) |
| `-o .glb` |  | output skinned .glb \`file\` (default out/\<name>-skinned.glb) |
| `-rig .glb` |  | copy the skeleton hierarchy from an existing rigged .glb or \`.gltf\` \`file\` and bind the input mesh to it |
| `-skeleton preset` | `humanoid` | skeleton preset to fit when -rig is unset: humanoid (19-bone humanoid fitted to the mesh bounding box) or spine (multi-bone chain along the mesh's primary axis) |
| `-smooth-iters N` | `6` | Laplacian mesh-graph heat-diffusion passes N (>= 0) |

## kiln shader

Generate stylized NPR shader lookup textures (toon ramps, MatCaps, TAM hatch packs, rim LUTs).

```sh
kiln shader [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-2d` |  | enable 2D skin/SSS curvature vertical axis on toon-ramp with warm shadow-terminator shift |
| `-bands N` | `3` | toon-ramp cel band count N (2-8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit-color #rrggbb` | `#f5efe6` | toon-ramp lit hex #rrggbb |
| `-mid-color #rrggbb` | `#8a799e` | toon-ramp midtone hex #rrggbb |
| `-o .png` |  | output .png file for single-texture modes (toon-ramp, matcap, hatch packed tam.png, rim-lut) |
| `-out-dir directory` |  | output directory for pack (toon\_ramp.png, matcap.png, tam.png, rim\_lut.png, shader\_pack.json) or hatch (hatch\_0..3.png + tam.png) |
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
| `-height metres` | `24` | maximum terrain elevation in metres (> 0) |
| `-heightmap .png` |  | external 8-bit or 16-bit grayscale heightmap .png file (overrides procedural generation) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lods N` | `3` | halving-resolution LOD count per tile N (1-6) |
| `-octaves N` | `6` | procedural noise octave count N (1-12) |
| `-out-dir directory` | `out/terrain-tiles` | output directory for tile\_\*.glb files and tiles.json |
| `-preset preset` | `mountains` | procedural terrain preset: mountains, hills, canyon, island, dunes, plateau |
| `-roughness roughness` | `0.5` | procedural surface roughness (fBm persistence) in \[0, 1\] |
| `-scale scale` | `1` | procedural noise frequency scale (> 0) |
| `-scene .scene.yaml` |  | optional output NSGo Game version-4 .scene.yaml assembling all LOD0 tiles in world space |
| `-seed seed` |  | deterministic integer seed for procedural terrain |
| `-size W` | `128` | world footprint W or \`WxD\` in metres (e.g. 128 or 256x128) |
| `-skirt metres` | `1.5` | downward boundary skirt depth in metres (>= 0; 0 disables skirts) |
| `-tile-res N` | `32` | grid cells per tile per axis at LOD0 N (2-256) |
| `-tiles N` | `2x2` | tile grid dimensions N or \`NxM\` (1-32 per axis) |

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

Audit animation clip sets for skeleton compatibility, loop continuity and root-motion parity, and export a game animation state machine JSON and optional Mermaid state diagram.

```sh
kiln animgraph [flags] <clips-dir|clip.glb> [clip2.glb ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop-tol rad/m` | `0.05` | maximum allowed start-vs-end pose delta (rad/m) for cyclic clips |
| `-mermaid file` |  | optional output file (.mmd) for a Mermaid stateDiagram-v2 visualization |
| `-o file` |  | optional output file (.json) for the exported animation state machine |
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

## kiln texbake

Bake seamless tileable procedural PBR material maps (albedo, normal, ORM, height) from the built-in library.

```sh
kiln texbake [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list all built-in procedural PBR materials and exit |
| `-material preset` | `brick` | PBR material preset: brick, cobblestone, wood-planks, bark, concrete, asphalt, metal-plate, rust, fabric, sand, snow, mud, marble, ceramic-tile, scifi-hull, grass-ground |
| `-normal-strength multiplier` | `2.5` | tangent-space normal slope multiplier (> 0) |
| `-out-dir directory` |  | output directory for albedo.png, normal.png, orm.png, height.png and material.json (required unless -list) |
| `-scale count` | `1` | integer tiling repeat count (1-16) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture resolution in pixels (16-4096) |
| `-wear amount` |  | weathering, grime and roughness boost amount (0-1) |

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

Analyze level tactical AI features (low/high cover, vantage points, choke points, patrol waypoint loops) and export JSON or debug .glb.

```sh
kiln patrol [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | minimum vertical headroom clearance in metres (0 disables headroom check) |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` | `0.5` | walkable floor sampling cell size in metres |
| `-debug-mesh .glb` |  | export color-coded 3D tactical debug .glb (blue=low-cover, cyan=high-cover, gold=vantage, red=choke, green=patrol) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-max-step metres` | `0.4` | maximum vertical step height between adjacent walkable cells in metres |
| `-o file` |  | output engine-ready tactical AI manifest JSON file |
| `-waypoint-spacing metres` | `3` | target spacing between patrol graph waypoints in metres |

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
kiln camera [flags] [asset.glb | scene.yaml]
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

## kiln texaudit

Audit texture VRAM budgets, power-of-2 sizes and wasted alpha, and batch downscale.

```sh
kiln texaudit [flags] <dir|image.png|image.jpg|model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-budget-mb MB` |  | maximum total VRAM budget in MB for -format (0 disables budget check) |
| `-fix` |  | downscale oversized or non-power-of-2 textures and write results to -out-dir |
| `-format format` | `bc7` | target GPU compression format for budget check: bc7, bc1, astc4, astc6 or rgba8 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `2048` | maximum allowed texture width or height in pixels |
| `-mipmaps` | `true` | include mipmap chain (~1.333x) in VRAM estimates |
| `-out-dir directory` |  | output directory for -fix (required with -fix) |
| `-pow2` |  | snap non-power-of-2 dimensions to the nearest power of two \<= -max-size when -fix is set |
| `-strict` |  | fail if any texture has non-power-of-2 dimensions or exceeds -max-size |
| `-strip-alpha` |  | strip fully opaque alpha channels to 24-bit RGB PNG when -fix is set |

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

Bake procedural lip-sync viseme morph-target animation from dialogue text or timed cues into a GLB.

```sh
kiln lip [flags] <model.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto-morph` |  | generate facial morph targets (kiln morph -pack facial) if the mesh has none |
| `-blink-interval blinks` | `3.2` | seconds between natural periodic eye blinks |
| `-clip-name name` | `lipsync` | glTF animation clip name |
| `-cues cues` |  | explicit timed viseme cues (e.g. 0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL) |
| `-fps N` | `30` | animation sample rate N in frames per second (1-240) |
| `-intensity multiplier` | `1` | viseme morph weight scale multiplier (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-no-blinks` |  | disable periodic eye blink keyframes |
| `-o file` |  | output animated GLB file (default out/\<name>-lip.glb) |
| `-text text` |  | English dialogue text converted to timed visemes (mutually exclusive with -cues) |
| `-timeline file` |  | optional output JSON file with viseme cues and per-target weight curves |
| `-wpm minute` | `150` | speaking rate in words per minute for -text |

## kiln navlink

Extract Recast/Unity/Unreal off-mesh AI traversal links (jump-gap, drop-down, vault, climb-up) and optional debug arc .glb.

```sh
kiln navlink [flags] <level.glb|.gltf|.obj|.stl|.scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-agent-height metres` | `1.8` | agent standing headroom clearance in metres |
| `-asset-root directory` |  | resolve 3D scene assets from project directory (defaults to the scene directory) |
| `-cell-size metres` | `0.5` | walkable surface sampling cell size in metres |
| `-debug-mesh .glb` |  | export color-coded 3D parabolic arc ribbons and endpoint markers .glb \`file\` |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-climb metres` | `2.5` | maximum vertical climb-up / mantle height in metres |
| `-max-drop metres` | `4` | maximum one-way drop-down height in metres |
| `-max-jump-dist metres` | `3.5` | maximum horizontal jump-gap distance in metres |
| `-max-jump-height metres` | `1.2` | maximum vertical elevation delta for a jump-gap in metres |
| `-max-slope degrees` | `45` | maximum walkable slope angle from +Y in degrees (0-89.9) |
| `-min-spacing metres` | `1.5` | minimum spacing in metres between deduplicated parallel links of the same type |
| `-o file` |  | output off-mesh navigation link table JSON file |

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
| `-frequency frequency` | `1` | spatial frequency in cycles per metre for wave and noise |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-grounded` |  | re-seat the deformed mesh's minimum Y back to its original floor height |
| `-limits min,max` | `0,1` | normalized min,max span in \[0, 1\] along -axis to restrict deformation |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-\<op>.glb) |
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
| `-flip-u` |  | flip mirrored UV.u coordinate as 1 - u |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-mirrored.glb) |
| `-plane-offset offset` |  | symmetry plane offset along -axis in metres |
| `-side side` | `+` | kept side of the symmetry plane when bisecting: + or - |
| `-tol tolerance` | `0.001` | maximum vertex pairing asymmetry tolerance in metres for -audit |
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

Duplicate a mesh in linear, radial, grid or spiral arrays with relative/constant offsets, incremental rotation/scale, UV offset, seam welding or separate nodes.

```sh
kiln array [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align` | `true` | rotate each copy around -axis to face outward/tangent in radial and spiral modes |
| `-axis axis` | `y` | primary rotation/helix axis (x, y or z) for radial and spiral modes |
| `-count N` | `3` | number of copies N (>= 1) for linear, radial and spiral modes |
| `-grid nx,ny,nz` | `2,1,2` | 2D/3D lattice counts nx,ny,nz for grid mode |
| `-height metres` | `1` | total axial displacement in metres for spiral mode |
| `-jitter metres` |  | random translation jitter amplitude in metres (>= 0) for grid mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merge eps` |  | weld touching seam vertices between adjacent copies within eps metres (> 0, ignored with -separate-nodes) |
| `-mode mode` | `linear` | array mode: linear, radial, grid or spiral |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-array.glb) |
| `-offset dx,dy,dz` |  | constant translation step dx,dy,dz in metres for linear and grid modes |
| `-radius metres` |  | radial distance in metres from -axis for radial and spiral modes |
| `-relative rx,ry,rz` |  | bounding-box-relative translation step rx,ry,rz for linear and grid modes (default 1,0,0 for linear and 1,1,1 for grid when neither -offset nor -relative is set) |
| `-rot-step rx,ry,rz` |  | incremental Euler rotation rx,ry,rz in degrees applied per step |
| `-scale-step sx,sy,sz` |  | incremental scale multiplier sx,sy,sz applied per step (default 1,1,1) |
| `-seed seed` | `1` | deterministic PRNG seed for grid -jitter |
| `-separate-nodes` |  | export each copy as a named glTF node (copy\_000, copy\_001, ...) instead of merging into one mesh |
| `-sweep degrees` | `360` | total angular sweep in degrees for radial mode (360 distributes copies evenly around a full circle; partial arcs span \[0, sweep\]) |
| `-turns revolutions` | `1` | number of full 360-degree revolutions for spiral mode |
| `-uv-offset du,dv` |  | per-copy UV shift du,dv added to TEXCOORD\_0 |

## kiln texatlas

Pack 2D sprites, icons and VFX frames into a MaxRects texture atlas with multi-engine metadata.

```sh
kiln texatlas [flags] <dir-or-png...>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-extrude pixels` | `1` | outer edge bleed extrusion in pixels around each sprite (>= 0) |
| `-format format` | `json` | metadata format: json, phaser, godot or unity |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `2048` | maximum atlas width and height in pixels (16-8192) |
| `-name name` | `atlas` | base name for output files (\<name>.png and \<name>.json or \<name>.tres) |
| `-out-dir directory` |  | output directory for the packed atlas PNG and metadata file (required) |
| `-pad pixels` | `2` | transparent padding gutter in pixels between packed sprites (>= 0) |
| `-pow2` | `true` | round atlas width and height up to minimal power of two |
| `-trim` | `true` | auto-trim transparent alpha borders while preserving original pivot offsets |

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
| `-o .glb` |  | output .glb file (required) |
| `-puff-count int` |  | number of cloud lobes or ribbons (1-96, 0 uses type default) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-storm-glow` |  | add internal emissive lightning glow veins (for storm-anvil thunderheads) |
| `-type type` | `cumulus` | cloud type: cumulus, cirrus, storm-anvil, stylized-puff, floating-ring or cloud-bank |
| `-width metres` |  | target cloud width or ring diameter in metres (0 uses type default) |

## kiln bevel

Apply Blender-style hard-surface edge bevel, shell solidify and face-weighted normals.

```sh
kiln bevel [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `30` | dihedral angle threshold in degrees (0-180) above which sharp manifold edges are beveled |
| `-clamp-overlap` | `true` | clamp bevel width per part so beveled edges never self-intersect on short edges |
| `-fill-rim` | `true` | with -solidify, stitch open boundary loops with UV-mapped rim quads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-beveled.glb) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `1` | subdivision levels (1-4) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-subdiv.glb) |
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
| `-hard-angle degrees` | `45` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<base>-\<op>.glb) |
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
| `-apply preset` |  | apply calibrated PBR preset to \<input.glb> (gold, silver, copper, bronze, iron, brushed-steel, chrome, titanium, rusted-iron, oak-wood, dark-walnut, stone, granite, marble, clay, leather, cloth, rubber, plastic-gloss, plastic-matte, clear-glass, frosted-glass, neon-cyan, neon-magenta, hologram, lava-glow) |
| `-category category` |  | list: filter presets by category: metals, natural or scifi |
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
| `-look-at x,y,z` |  | world-space x,y,z target point for head (70%) and neck/chest (30%) aim-IK within ±65 deg yaw and ±40 deg pitch |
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
| `-max-draw-calls n` |  | fail if optimized draw calls exceed n (0 disables) |
| `-max-kb f` |  | fail if optimized GLB size exceeds f KB (0 disables) |
| `-merge-by-material` | `true` | deduplicate identical PBR materials and merge compatible static primitives sharing a material into one draw call |
| `-o file` |  | output GLB file (default out/\<name>-optimized.glb) |
| `-pos-eps metres` | `1e-05` | spatial position epsilon in metres for -dedup-verts |
| `-strip-colors` |  | strip vertex color attributes (COLOR\_0) |
| `-strip-degen` | `true` | remove zero-area and index-degenerate triangles and unreferenced vertices |
| `-strip-tangents` |  | strip vertex tangent attributes (TANGENT) |
| `-strip-uv2` |  | strip secondary UV channel (TEXCOORD\_1) |

## kiln lowpoly

Convert a mesh into stylized flat-shaded low-poly game art with QEM decimation, facet jitter and baked per-face COLOR\_0 vertex colors.

```sh
kiln lowpoly [flags] <input.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-var strength` | `0.08` | per-face lightness and warmth variation strength in \[0, 1\] baked into COLOR\_0 |
| `-flat-shade` | `true` | split shared vertices per triangle and assign exact geometric face normals |
| `-gradient-bottom #RRGGBB` |  | optional #RRGGBB vertical gradient color at the bottom of the model |
| `-gradient-top #RRGGBB` |  | optional #RRGGBB vertical gradient color at the top of the model |
| `-jitter factor` |  | organic vertex perturbation factor scaled by local edge length (boundary and y=0 vertices stay pinned) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-lowpoly.glb) |
| `-palette-tint #RRGGBB` |  | optional #RRGGBB palette tint multiplied into baked face colors |
| `-ratio ratio` | `0.25` | triangle retention ratio in (0, 1\] when -target-tris is not set |
| `-roughness roughness` | `0.85` | matte stylized PBR roughness in \[0, 1\] |
| `-seed seed` | `1` | deterministic RNG seed for facet jitter and per-face color variation |
| `-target-tris N` |  | target triangle budget N (>0 overrides -ratio) |

## kiln voxelize

Convert a 3D mesh into greedy-meshed voxel art with sampled colors, palette quantization and optional corner AO.

```sh
kiln voxelize [flags] <model.glb|.gltf|.obj|.stl>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-baked-ao` |  | bake 4-neighbor corner ambient occlusion into COLOR\_0 to darken concave voxel creases |
| `-greedy` | `true` | merge coplanar adjacent visible voxel faces of matching color into maximal rectangular quads |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output voxel art .glb \`file\` (default out/\<name>-voxel.glb) |
| `-palette N` |  | quantize voxel colors into at most N palette entries via median-cut + k-means (0 preserves exact colors, max 256) |
| `-res N` | `32` | voxel grid resolution N along the longest bounding axis (2-256) |
| `-solid` | `true` | flood-fill enclosed interior voxels so solid models have zero hollow backfaces |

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
| `-hard-angle degrees` | `45` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` |  | maximum snap or projection distance in metres (0 = unlimited) |
| `-mode mode` | `nearest` | wrap mode: nearest, project, outside or inside |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<source>-shrinkwrap.glb) |
| `-offset metres` | `0.002` | surface standoff distance in metres along the target normal (positive = outward) |
| `-recalc-normals` |  | recompute smooth/creased normals and tangents after wrapping |
| `-transfer-normals` |  | blend/copy target surface normals at hit points onto wrapped vertices |

## kiln wire

Convert mesh edges into 3D wireframe struts, trusses and cages.

```sh
kiln wire [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#b8c4d0` | wireframe material sRGB hex colour #RRGGBB |
| `-emissive f` |  | wireframe emissive intensity multiplier f (>= 0) scaled by -color for glowing hologram wireframes |
| `-joints` | `true` | place spherical joint hubs at every vertex where struts meet so angled junctions have no gaps |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic f` | `0.6` | wireframe material PBR metallic factor f in \[0, 1\] |
| `-min-angle degrees` |  | optional crease angle filter in degrees (0-180): only turn edges sharper than this angle into struts |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-wire.glb) |
| `-replace` | `true` | replace the original surface with the 3D wireframe; false keeps the surface underneath with a distinct wireframe material slot |
| `-roughness f` | `0.35` | wireframe material PBR roughness factor f in \[0, 1\] |
| `-sides N` | `6` | cross-section side count N (3-32: 4 square beams, 6 hexagonal struts, 8 smooth pipes) |
| `-skip-diagonals` | `true` | reconstruct coplanar quads and skip internal coplanar quad diagonals |
| `-thickness metres` | `0.015` | strut cross-section radius in metres (> 0) |

## kiln texfilter

Post-process and convert PBR texture maps (normal, curvature, AO, seamless, blur, sharpen, roughness, desaturate).

```sh
kiln texfilter [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `1` | desaturation amount for desaturate (0..1) |
| `-blend-width fraction` | `0.2` | border cross-blend fraction for seamless-blend (0.05..0.45) |
| `-directx` |  | use DirectX (-Y-up) normal map convention instead of OpenGL (+Y-up) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG file (required) |
| `-op operation` |  | filter operation (required): height-to-normal, normal-to-curvature, normal-invert-y, ao-from-height, seamless-blend, sharpen, blur, roughness-invert or desaturate |
| `-radius pixels` |  | filter radius in pixels (defaults: 1.0 for normal-to-curvature and sharpen; 2.0 for blur; 8.0 for ao-from-height) |
| `-strength strength` |  | effect strength (defaults: 2.0 for height-to-normal; 1.0 for normal-to-curvature, ao-from-height and sharpen) |
| `-wrap` |  | wrap texture coordinates periodically across borders for seamless tiling |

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
| `-hour hour` | `12` | single local solar hour (0-24) to evaluate instead of a full cycle |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lat degrees` | `35` | observer latitude in degrees (-90 to 90) |
| `-list` |  | list available daylight biomes and exit |
| `-o file` |  | output keyframe curve JSON file (default out/daynight.json when no scene output or -json is set; '-' writes curve JSON to stdout) |
| `-scene-in file` |  | input scene YAML file to stamp with time-of-day sun, moon, sky, fog and exposure |
| `-scene-out file` |  | output scene YAML file for a single time-of-day snapshot (requires -scene-in) |
| `-scenes-dir directory` |  | output directory for multi-hour tod\_XXh.scene.yaml snapshots (requires -scene-in) |
| `-steps N` | `24` | number of evenly spaced keyframes N across 0-24h (1-1440) |

## kiln rootmotion

Extract root motion, convert clips to in-place loops, or bake per-frame XZ velocity and yaw-rate curves from an animated .glb.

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
| `-mode mode` | `inplace` | processing mode: inplace (strip travel), extract (transfer to Root bone), or curve (read-only analysis) |
| `-o file` |  | output file (.glb) for inplace and extract modes (default \<stem>.inplace.glb or \<stem>.rootmotion.glb) |
| `-root-bone name` |  | source hips or root bone name (default auto-detected via rig bone map) |
| `-target-root name` | `Root` | ground-level root bone name created or reused in -mode extract |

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

Profile static scene or GLB performance metrics (triangles, draw calls, VRAM, bones, lights) against platform budgets.

```sh
kiln perf [flags] <scene.yaml|asset.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-bones count` |  | override maximum bone count per rig (0 uses preset) |
| `-max-draws count` |  | override maximum draw call count (0 uses preset) |
| `-max-tris count` |  | override maximum instanced triangle count (0 uses preset) |
| `-max-vram-mb MB` |  | override maximum VRAM budget in MB (0 uses preset) |
| `-o file` |  | write the full JSON performance report to file |
| `-strict` |  | return a non-zero exit code when any budget is exceeded |
| `-target preset` | `desktop` | target platform budget preset: mobile, web, vr, console or desktop |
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
kiln rigcheck [flags] <input.glb|.gltf>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fix` |  | repair vertex skin weights and write the fixed .glb to -o |
| `-humanoid` |  | warn when core humanoid bones are missing |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-bones N` | `128` | maximum allowed bone count N (e.g. 64 for mobile, 128 for desktop) |
| `-o file` |  | output file (.glb) when -fix is set |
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

## kiln texel

Audit, equalize, or scale UV island texel density (px/m) to a target resolution.

```sh
kiln texel [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `check` | texel density mode: check, equalize or set |
| `-o file` |  | output GLB file for -mode equalize or set (default out/\<name>-texel.glb) |
| `-repack` |  | with -mode equalize or set, translate scaled islands into a non-overlapping shelf layout without changing their texel density |
| `-strict` |  | in -mode check with -target > 0, exit non-zero if any non-degenerate island is outside -tolerance |
| `-target px/m` |  | target texel density in px/m (required for -mode set and -strict) |
| `-tex-size pixels` | `1024` | reference texture pixels per side (e.g. 512, 1024, 2048, 4096) |
| `-tolerance tolerance` | `0.2` | relative tolerance in \[0, 1) around -target (default 0.2 = ±20%) |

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

## kiln solidify

Thicken open or thin surface meshes into watertight 3D shells (Blender Solidify modifier).

```sh
kiln solidify [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-even` | `true` | Blender Even Thickness mode: scale corner displacement by 1/max(cos(theta), 0.25) to preserve uniform wall thickness |
| `-flip-normals` |  | invert output triangle winding and recomputed outward normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-solidify.glb) |
| `-offset f` | `-1` | shell placement bias f in \[-1, 1\] (-1 extrudes inward, 0 centers equally, +1 extrudes outward) |
| `-only-rim` |  | emit only the boundary rim strip (omits outer and inner shells) |
| `-rim` | `true` | stitch open boundary half-edges between the outer and inner shells with UV-mapped rim quads |
| `-thickness metres` | `0.02` | shell wall thickness in metres (must be > 0) |

## kiln smooth

Smooth meshes with Blender-style Taubin, Laplacian, or HC volume-preserving filters without shrinking silhouettes or cracking UV seams.

```sh
kiln smooth [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha weight` | `0.1` | original-position anchor weight in \[0, 1\] for -mode hc |
| `-axes xyz` | `xyz` | subset of xyz axes to allow vertex movement along (e.g. y for terrain height smoothing) |
| `-beta weight` | `0.5` | volume push-back weight in \[0, 1\] for -mode hc |
| `-factor factor` | `0.5` | smoothing strength factor in \[0, 1\] |
| `-hard-angle degrees` | `60` | crease angle threshold in degrees (0-180) when recalculating normals |
| `-iterations iterations` | `5` | smoothing iterations (1-200) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode algorithm` | `taubin` | smoothing algorithm: taubin (volume-preserving lambda/mu), laplacian (cotangent-weighted), or hc (Vollmer-Mencl-Muller corrective smooth) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-smooth.glb) |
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
| `-hard-angle degrees` | `60` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-midlevel value` | `0.5` | neutral height value in \[0, 1\] producing zero displacement (\< carves inward, > pushes outward) |
| `-noise mode` | `fbm` | procedural 3D noise mode: fbm, ridged, voronoi, wave or cellular |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-displace.glb) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-planar.glb) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-dist metres` |  | maximum distance in metres from the source proxy beyond which vertices keep their original normals (0 = unlimited) |
| `-mode mode` |  | normal transfer mode: nearest-surface, nearest-vertex, radial or hemisphere (default nearest-surface with -source, else radial) |
| `-o file` |  | required output mesh file ending in .glb, .obj, .stl, .3mf or .step |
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

Separate a GLB mesh into individual GLB parts by loose shells, material slots, or primitives.

```sh
kiln split [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-by mode` | `loose` | separation mode: loose, material, or primitive |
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
| `-margin pixels` | `4` | gutter padding in pixels between charts and along the \[0,1\] border (>= 0) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-sharp` | `true` | split smooth normal fans across sharp edges exceeding -sharp-angle |
| `-mode mode` | `face-area` | weighting mode: face-area, corner-angle, or area-angle |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-wnormals.glb) |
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
| `-hard-angle degrees` | `60` | crease angle threshold in degrees (0-180) when recalculating normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limit-radius metres` |  | maximum distance from center in metres for vertices to be affected (0 = unlimited) |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-cast.glb) |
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
| `-hard-angle degrees` | `60` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `radial` | wave propagation mode: radial, linear or gerstner |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-wave.glb) |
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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize` |  | remap projected UVs into \[0, 1\] while preserving aspect ratio |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-triplanar.glb) |
| `-offset u,v` | `0,0` | UV offset as u,v |
| `-recalc-tangents` | `true` | regenerate glTF tangents so normal maps align with projected UVs |
| `-rotate degrees` |  | UV rotation in degrees |
| `-tile-size metres` | `1` | world-space metres per 0..1 UV tile (must be > 0) |

## kiln texresize

Downscale and optimize embedded PNG/JPEG textures in a GLB and repack its binary buffer.

```sh
kiln texresize [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-format format` | `keep` | output image format: keep, auto, png or jpeg |
| `-jpeg-quality quality` | `85` | JPEG encoding quality in \[1, 100\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-size pixels` | `1024` | maximum texture width or height in pixels (>= 1) |
| `-o file` |  | output GLB file (required) |
| `-pow2` |  | snap resized texture dimensions down to powers of two |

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

Extrude and bevel 2D polygon contours or game-art emblem presets into 3D meshes.

```sh
kiln extrude [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axis axis` | `z` | extrusion axis: z (upright emblem) or y (flat floor tile/coin) |
| `-bevel metres` | `0.02` | front and back chamfer/bevel inset and height in metres (>= 0) |
| `-bevel-steps N` | `2` | quarter-circle bevel profile steps N when -bevel > 0 (clamped 1-8) |
| `-color #RRGGBB` | `#d9a441` | sRGB hex material colour #RRGGBB |
| `-depth metres` | `0.2` | extrusion thickness in metres (> 0) |
| `-emissive #RRGGBB` |  | optional sRGB hex emissive colour #RRGGBB |
| `-ground` | `true` | snap minimum Y coordinate to y = 0 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic f` | `0.7` | PBR metallic factor f in \[0, 1\] |
| `-o .glb` |  | output .glb file (required) |
| `-points x,y` |  | custom semicolon-separated closed 2D polygon x,y coordinates in metres (e.g. "0,0;1,0;1,1;0,1") |
| `-preset preset` | `star` | built-in 2D emblem/prop preset (ignored when -points is set): star, shield, gear, heart, bolt, arrow, crown, key, hex-tile, cross |
| `-roughness f` | `0.3` | PBR roughness factor f in \[0, 1\] |
| `-scale s` | `1` | uniform 2D contour scale factor s (> 0) |
| `-teeth N` | `12` | gear tooth count N for -preset gear (clamped 4-48) |

## kiln edgesplit

Split sharp edges exceeding a dihedral angle threshold (and optional UV seams) into per-smoothing-group normals and glTF tangents.

```sh
kiln edgesplit [flags] <model.glb|.gltf|.obj|.stl|scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `30` | dihedral crease angle threshold in degrees (0-180); edges sharper than this are split |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-edgesplit.glb) |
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
| `-hard-angle degrees` | `60` | dihedral crease angle threshold in degrees (0-180) for -recalc-normals |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-limits min,max` | `0,1` | normalized min,max span in \[0, 1\] along -axis to clamp deformation |
| `-lock-x` |  | lock X-axis scaling during taper and stretch |
| `-lock-y` |  | lock Y-axis scaling during taper and stretch |
| `-lock-z` |  | lock Z-axis scaling during taper and stretch |
| `-mode mode` | `bend` | Simple Deform mode: bend, twist, taper or stretch |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .3mf or .step (default out/\<name>-bend.glb) |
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

## kiln texblur

Blur or sharpen PBR textures with Gaussian, box, bilateral, directional or unsharp filters.

```sh
kiln texblur [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount strength` | `1` | sharpening strength for unsharp mode (0..5.0) |
| `-angle degrees` |  | motion blur direction in degrees for directional mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `gaussian` | blur mode (gaussian, box, bilateral, directional or unsharp) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified |
| `-radius pixels` | `2` | filter radius in pixels (0.5..64) |
| `-sigma-color value` | `0.15` | range sigma value for bilateral mode (0.01..1.0) |
| `-threshold threshold` |  | luma threshold for unsharp mode (0..1) |
| `-tile` |  | wrap coordinates toroidally so seamless textures stay tileable across borders |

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

## kiln texdiff

Compare two PNG or JPEG images with regression metrics and visual diff output.

```sh
kiln texdiff [flags] <image-a> <image-b>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplify factor` | `8` | visual error amplification factor (1..64) |
| `-compare-alpha` |  | include the alpha channel in metrics and mismatch detection |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-mismatch-pct P` | `0.5` | maximum mismatched pixel percentage P (0..100) for pass |
| `-min-psnr dB` |  | minimum PSNR in dB for pass (0 disables) |
| `-o file` |  | optional output PNG file for the visual diff image |
| `-strict` |  | exit non-zero when the comparison fails thresholds |
| `-tol N` | `3` | per-channel mismatch tolerance N (0..255) |
| `-visual mode` | `heatmap` | visual diff mode (heatmap, abs, overlay or side-by-side) |

## kiln textransform

Crop, pad, tile, rotate, flip or toroidally offset PNG or JPEG textures.

```sh
kiln textransform [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crop x,y,w,h` |  | crop rectangle x,y,w,h in pixels |
| `-flip-h` |  | flip image horizontally |
| `-flip-v` |  | flip image vertically |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-offset dx,dy` |  | toroidal offset roll dx,dy in pixels (negative allowed) |
| `-pad l,t,r,b` |  | canvas padding l,t,r,b or uniform \`N\` in pixels (>= 0) |
| `-pad-mode mode` | `transparent` | pad fill mode (transparent, clamp, #RRGGBB or #RRGGBBAA) |
| `-rotate degrees` |  | clockwise rotation degrees (0, 90, 180 or 270) |
| `-tile NxM` | `1x1` | tile repeat NxM (each 1..16) |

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
| `-max-materials count` |  | override maximum material count (0 uses profile) |
| `-max-tex-dim pixels` |  | override maximum texture dimension in pixels (0 uses profile) |
| `-max-tris count` |  | override maximum triangle count (0 uses profile) |
| `-max-vram-mb MB` |  | override maximum total VRAM budget in MB (0 uses profile) |
| `-profile profile` | `web` | target platform budget profile: mobile, web, desktop or hero |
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

## kiln texcomic

Stylize textures with cel-shaded posterization, Sobel ink contours and rotated halftone dots.

```sh
kiln texcomic [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-edge-strength strength` | `0.85` | dark-ink Sobel contour blend strength (0..1) |
| `-edge-threshold cutoff` | `0.2` | Sobel gradient magnitude cutoff (0.05..0.95) |
| `-halftone-angle degrees` | `45` | halftone screen rotation in degrees |
| `-halftone-size pixels` | `6` | Ben-Day halftone cell pitch in pixels (0 disables, or 2..32) |
| `-halftone-strength strength` | `0.35` | halftone dot overlay strength (0..1) |
| `-ink-color #RRGGBB` | `#101014` | ink contour and halftone dot #RRGGBB color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels channel` | `5` | posterization tone bands per channel (2..16) |
| `-o file` |  | output PNG or JPEG file (required) |
| `-preserve-alpha` | `true` | keep the original alpha channel unmodified |
| `-saturation multiplier` | `1.15` | comic color pop saturation multiplier (0..2.5) |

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

## kiln texpattern

Generate 2D-seamless procedural geometric pattern and tile mask textures with optional heightmap output.

```sh
kiln texpattern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#d8dce2` | primary tile #RRGGBB hex color |
| `-color-b #RRGGBB` | `#9aa5b4` | secondary alternating tile #RRGGBB hex color |
| `-grout fraction` | `0.08` | mortar or border thickness fraction (0..0.4) |
| `-grout-color #RRGGBB` | `#2b3038` | grout or background #RRGGBB hex color |
| `-height height` | `256` | output texture height in pixels (16..2048) |
| `-height-out file` |  | optional grayscale heightmap PNG file for bump or normal baking |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output pattern PNG file (required) |
| `-scale count` | `4` | integer periodic repeat count (1..32) |
| `-seed seed` | `1` | deterministic seed for per-tile tonal variation |
| `-type type` | `hex` | geometric pattern type (hex, brick, herringbone, chevron, scales, diamond, weave, polka) |
| `-variation amount` |  | per-tile tonal variation amount (0..0.5) |
| `-width width` | `256` | output texture width in pixels (16..2048) |

## kiln texweather

Composite procedural weathering (rust, moss, grime, dust or scratches) onto a game texture.

```sh
kiln texweather [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.5` | weathering amount (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `rust` | weathering mode (rust, moss, grime, dust or scratches) |
| `-o file` |  | output weathered PNG or JPEG file |
| `-scale scale` | `1` | procedural pattern frequency scale (>0) |
| `-seed seed` | `1` | deterministic noise seed |
| `-tile` | `true` | enable seamless periodic wrapping for tileable game textures |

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

## kiln texvoronoi

Generate 2D-seamless procedural Voronoi and cellular textures modeled after Blender's Voronoi Texture node.

```sh
kiln texvoronoi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#000000` | low-value #RRGGBB hex tint for grayscale modes |
| `-color-b #RRGGBB` | `#ffffff` | high-value #RRGGBB hex tint for grayscale modes |
| `-exponent exponent` | `2` | Minkowski distance exponent (0.25..16) |
| `-feature feature` | `f1` | Voronoi feature (f1, f2, smooth-f1, distance-to-edge, cell-color, crackle) |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metric metric` | `euclidean` | distance metric (euclidean, manhattan, chebyshev, minkowski) |
| `-o file` |  | output Voronoi PNG file (required) |
| `-randomness amount` | `1` | cell point jitter amount (0..1) |
| `-scale frequency` | `8` | integer periodic cell grid frequency (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-smoothness radius` | `0.25` | polynomial smoothing radius for smooth-f1 (0..1) |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |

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

## kiln texwave

Generate 2D-seamless procedural wave textures (wood grain, marble veins, sand dunes, ripples).

```sh
kiln texwave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a color` | `#000000` | low-value hex color (#RRGGBB) |
| `-color-b color` | `#ffffff` | high-value hex color (#RRGGBB) |
| `-detail octaves` | `3` | distortion fBM octaves (1..8) |
| `-detail-roughness roughness` | `0.5` | distortion octave roughness (0..1) |
| `-detail-scale multiplier` | `2` | integer distortion frequency multiplier (1..16) |
| `-direction axis` | `x` | wave orientation axis (x, y, diagonal) |
| `-distortion amount` | `4` | periodic fBM phase warp amount (0..32) |
| `-height pixels` | `512` | output height in pixels (16..2048) |
| `-invert` |  | invert output values (1 - x) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output wave PNG file (required) |
| `-phase offset` |  | wave phase offset in radians |
| `-profile profile` | `sin` | periodic wave profile (sin, saw, triangle) |
| `-scale frequency` | `6` | integer periodic wave frequency (1..64) |
| `-seed seed` | `1` | deterministic RNG seed for distortion |
| `-size N\|WxH` |  | shorthand output size N\|WxH in pixels (16..2048; overridden by -width/-height) |
| `-type type` | `bands` | wave type (bands, rings) |
| `-width pixels` | `512` | output width in pixels (16..2048) |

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

## kiln texmagic

Generate 2D-seamless iridescent interference, oil-slick, and arcane-energy textures modeled after Blender's Magic Texture node.

```sh
kiln texmagic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` | `#000000` | low-value #RRGGBB hex tint for duotone mode |
| `-color-b #RRGGBB` | `#ffffff` | high-value #RRGGBB hex tint for duotone mode |
| `-depth depth` | `2` | trigonometric cascade depth (0..10) |
| `-distortion distortion` | `1` | trigonometric cascade distortion (0..100) |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, fac, iridescent, duotone) |
| `-o file` |  | output Magic texture PNG file (required) |
| `-scale frequency` | `4` | integer periodic torus frequency (1..128) |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |
| `-z-slice offset` |  | phase offset along the Z slice |

## kiln texbrick

Generate 2D-seamless procedural brick, ashlar masonry, height, and mortar textures modeled after Blender's Brick Texture node.

```sh
kiln texbrick [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias bias` |  | per-brick color bias toward -color-1 or -color-2 (-1..1) |
| `-color-1 #RRGGBB` | `#a64b32` | primary brick #RRGGBB hex color |
| `-color-2 #RRGGBB` | `#6e2c1b` | secondary brick #RRGGBB hex color |
| `-cols columns` | `6` | integer brick columns across X (1..128) |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, height, mortar, id) |
| `-mortar thickness` | `0.04` | mortar joint thickness relative to cell (0..0.45) |
| `-mortar-color #RRGGBB` | `#b8b2a6` | mortar joint #RRGGBB hex color |
| `-mortar-smooth falloff` | `0.2` | mortar bevel smoothstep falloff (0..1) |
| `-o file` |  | output brick texture PNG file (required) |
| `-offset offset` | `0.5` | running bond row stagger offset (0..1) |
| `-offset-freq N` | `2` | apply row stagger every N rows (1..64) |
| `-rows rows` | `12` | integer brick rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-squash multiplier` | `1` | horizontal brick width multiplier on squash rows (0.1..16) |
| `-squash-freq N` | `2` | apply horizontal squash every N rows (1..64) |
| `-wear amount` | `0.15` | periodic micro-grain and edge roughness amount (0..1) |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |

## kiln texgradient

Generate procedural gradient and multi-stop color ramp textures modeled after Blender's Gradient Texture node.

```sh
kiln texgradient [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-from-fac` |  | write gradient factor into the alpha channel for transparent particle masks |
| `-angle degrees` |  | rotation degrees around gradient center |
| `-center-x x` | `0.5` | normalized center x coordinate (0..1) |
| `-center-y y` | `0.5` | normalized center y coordinate (0..1) |
| `-dither` |  | apply ordered 4x4 Bayer dithering to reduce 8-bit banding |
| `-height height` |  | output texture height in pixels (1..4096; defaults to -size) |
| `-invert` |  | invert gradient factor (1 - fac) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output gradient PNG file (required) |
| `-repeat mode` | `clamp` | coordinate wrap mode (clamp, repeat, pingpong) |
| `-scale scale` | `1` | gradient coordinate scale (0.001..1000) |
| `-size pixels` | `512` | square texture pixels (1..4096) when -width or -height is unset |
| `-stops #RRGGBB` | `#000000,#ffffff` | comma-separated #RRGGBB, \`#RRGGBBAA\`, or \`pos:#RRGGBB\` color ramp stops |
| `-type type` | `linear` | gradient type (linear, quadratic, easing, diagonal, spherical, quadratic-sphere, radial, diamond) |
| `-width width` |  | output texture width in pixels (1..4096; defaults to -size) |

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

## kiln texao

Bake a Horizon-Based Ambient Occlusion (HBAO) or inverted cavity map from a grayscale heightmap.

```sh
kiln texao [flags] <heightmap-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias threshold` | `0.05` | minimum horizon elevation threshold to avoid self-shadowing (0..0.9) |
| `-dirs directions` | `16` | number of equally-spaced 2D ray directions (4..32) |
| `-gamma gamma` | `1` | output contrast gamma (>0) |
| `-height-scale scale` | `8` | vertical relief scale in pixels (>0) |
| `-invert` |  | output inverted cavity mask where deep crevices are bright white |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output grayscale RGBA PNG or JPEG file |
| `-radius radius` | `12` | horizon ray-march radius in pixels (1..64) |
| `-strength strength` | `1` | occlusion strength multiplier (>=0) |
| `-tile` | `true` | enable periodic toroidal wrapping for tileable game heightmaps |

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

## kiln texchecker

Generate 2D-seamless procedural checkerboard, diamond-tile, octagonal floor, and nested UV-test textures modeled after Blender's Checker Texture node.

```sh
kiln texchecker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-1 #RRGGBB` | `#e8e4dc` | primary tile #RRGGBB hex color |
| `-color-2 #RRGGBB` | `#2b2e33` | secondary tile #RRGGBB hex color |
| `-cols columns` | `8` | even checker columns across X (2..256) |
| `-grout width` |  | recessed tile grout seam width relative to cell (0..0.25) |
| `-grout-color #RRGGBB` | `#555555` | recessed grout seam #RRGGBB hex color |
| `-height height` |  | output texture height in pixels (16..2048; defaults to -size) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, mask, height) |
| `-o file` |  | output checker texture PNG file (required) |
| `-rows rows` | `8` | even checker rows across Y (2..256) |
| `-scale cells` |  | even checker cells for both -cols and -rows (2..256; overridden by -cols/-rows) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture pixels (16..2048) when -width or -height is unset |
| `-softness falloff` | `0.01` | anti-aliased edge smoothing falloff (0..0.25) |
| `-style style` | `classic` | checker pattern style (classic, diamond, octagonal, nested) |
| `-wear amount` |  | seeded periodic tile tint and grain amount (0..1) |
| `-width width` |  | output texture width in pixels (16..2048; defaults to -size) |

## kiln texrough

Synthesize a physically calibrated PBR roughness or gloss map from an albedo or heightmap texture.

```sh
kiln texrough [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast contrast` | `1` | roughness signal contrast (>0) |
| `-edge-polish bias` | `-0.15` | Sobel edge roughness bias (-1..1; negative polishes worn edges, positive roughens chipped edges) |
| `-gamma gamma` | `1` | roughness signal gamma (>0) |
| `-gloss` |  | output inverted glossiness (1 - roughness) for specular-gloss workflows |
| `-invert-luma` | `true` | invert Rec.709 luminance so darker crevices are rougher and brighter highlights are smoother |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max value` | `0.85` | maximum PBR roughness value (0..1) |
| `-min value` | `0.2` | minimum PBR roughness value (0..1) |
| `-o file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `2` | local variance window radius in pixels (1..32) |
| `-tile` | `true` | enable seamless periodic wrapping for tileable game textures |
| `-variance-weight weight` | `0.35` | local micro-contrast variance weight (0..1) |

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

## kiln texmetallic

Synthesize a PBR metallic and bare-metal edge-wear mask from an albedo texture.

```sh
kiln texmetallic [flags] <albedo-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-binary` |  | snap output strictly to 0 or 255 for binary metallic/dielectric masks |
| `-edge-wear strength` | `0.6` | bare-metal edge-wear chip strength (0..1) |
| `-invert` |  | invert the resulting metallic mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-luma-min floor` | `0.35` | minimum luminance floor for metallic classification (0..1) |
| `-mode mode` | `luma-sat` | synthesis mode (luma-sat, edge-wear, painted or threshold) |
| `-o file` |  | output grayscale RGBA PNG or JPEG file |
| `-rust-cut strength` | `0.5` | rust-hue dielectric suppression strength in painted mode (0..1) |
| `-sat-max ceiling` | `0.35` | maximum saturation ceiling for metallic classification (0..1) |
| `-scale scale` | `1` | procedural wear noise frequency scale (>0) |
| `-seed seed` | `1` | deterministic wear noise seed |
| `-softness softness` | `0.1` | smoothstep transition softness (0..1) |
| `-threshold threshold` | `0.5` | luminance threshold for threshold mode (0..1) |
| `-tile` | `true` | enable periodic toroidal wrapping for tileable game textures |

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

## kiln texcurv

Bake a signed curvature, convexity edge-wear, or concave cavity map from a heightmap or normal map.

```sh
kiln texcurv [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast contrast` | `1` | output tonal contrast (>0) |
| `-directx` |  | flip normal map green channel for DirectX (-Y-up) tangent-space normal maps |
| `-input kind` | `height` | input map kind: height (luminance heightmap) or normal (tangent-space normal map) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `signed` | output curvature mode: signed (0.5 flat), convex (edge-wear mask), or concave (cavity grime mask) |
| `-o file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `2` | multi-scale curvature sampling radius in pixels (1..16) |
| `-strength strength` | `4` | curvature amplitude strength multiplier (>0) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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

## kiln texflow

Generate 2D-seamless game flow-map and curl-noise vector-field textures.

```sh
kiln texflow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | flow direction degrees (river heading or radial rotation) |
| `-blue-speed` | `true` | encode flow speed in blue channel (false writes neutral 128) |
| `-center-x center` | `0.5` | normalized horizontal center for vortex/radial modes (0..1) |
| `-center-y center` | `0.5` | normalized vertical center for vortex/radial modes (0..1) |
| `-flip-y` |  | invert green channel Y velocity for DirectX vs OpenGL UV conventions |
| `-height pixels` | `512` | output height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `curl` | flow field mode (curl, river, vortex, radial, waterfall) |
| `-o file` |  | output flow-map PNG file (required) |
| `-octaves octaves` | `3` | periodic curl fBM octaves (1..6) |
| `-scale scale` | `4` | integer periodic curl frequency scale (1..64) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | shorthand output size N\|WxH in pixels (16..2048; overridden by -width/-height) |
| `-spiral spiral` |  | inward/outward vortex spiral factor (-1..1) |
| `-strength multiplier` | `1` | velocity field magnitude multiplier (> 0..16) |
| `-turbulence amount` | `0.35` | curl eddy perturbation amount (0..8) |
| `-width pixels` | `512` | output width in pixels (16..2048) |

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

## kiln texsdf

Bake an exact 2D Signed Distance Field (SDF) texture from an alpha or channel mask.

```sh
kiln texsdf [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-copy` |  | write the baked SDF into the output alpha channel as well as RGB |
| `-channel channel` | `alpha` | source mask channel: alpha, luma (Rec.709), r, g, or b |
| `-invert` |  | swap inside and outside mask regions |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `signed` | distance output mode: signed (0.5 on boundary), unsigned (exterior halo), or inner (interior bevel) |
| `-o file` |  | output grayscale RGBA PNG or JPEG file (required) |
| `-spread radius` | `16` | SDF falloff radius in pixels (>0) |
| `-threshold threshold` | `0.5` | mask binarization threshold in \[0..1\] |
| `-tile` |  | enable periodic toroidal wrapping for seamless tileable masks |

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

Decimate animation keyframes with error-bounded Ramer-Douglas-Peucker simplification.

```sh
kiln animdecimate [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clip name` |  | target animation clip name (all clips when omitted) |
| `-collapse-constant` |  | collapse constant channels down to 1 keyframe instead of 2 endpoint keyframes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output file (.glb), required |
| `-pos-tol meters` | `0.001` | maximum translation Euclidean error in meters |
| `-rot-tol-deg degrees` | `0.25` | maximum rotation geodesic angular error in degrees |
| `-scale-tol tolerance` | `0.001` | maximum scale Euclidean error tolerance |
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

## kiln texspark

Generate procedural game VFX particle, flare, shockwave, slash-arc, and magic-rune sprite textures.

```sh
kiln texspark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | sprite rotation degrees |
| `-arms arms` | `6` | spike or polygon arms for star and rune-ring (3..16) |
| `-color #RRGGBB` | `#ff8822` | outer glow hex #RRGGBB color |
| `-core-color #RRGGBB` | `#ffffff` | hot core hex #RRGGBB color |
| `-height pixels` | `256` | output height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amount` | `0.25` | fBM turbulence amount (0..1) |
| `-o file` |  | output VFX sprite PNG file (required) |
| `-opaque-bg` |  | render over opaque black background (alpha=255) for pure additive blending |
| `-premultiply` |  | output premultiplied alpha RGB for additive/premul shaders |
| `-seed seed` | `1` | deterministic RNG seed |
| `-shape shape` | `flare` | VFX sprite shape (flare, star, ring, shockwave, puff, slash, rune-ring, spark) |
| `-size N\|WxH` |  | shorthand output size N\|WxH in pixels (16..2048; overridden by -width/-height) |
| `-softness softness` | `0.35` | falloff softness (> 0..10) |
| `-thickness thickness` | `0.15` | ring, slash, rune, or streak thickness (> 0..1) |
| `-width pixels` | `256` | output width in pixels (16..2048) |

## kiln texchroma

Remove a chroma-key or solid-color backdrop from a sprite or texture with edge feathering and despill.

```sh
kiln texchroma [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-despill strength` | `0.75` | edge spill decontamination strength in \[0..1\] to suppress key-color fringe |
| `-erode radius` |  | alpha matte erosion radius in pixels (0..4) to trim stubborn backdrop halos |
| `-invert` |  | keep only the keyed backdrop region as a mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key color` | `auto` | backdrop key color: auto (4-corner median), green, blue, magenta, black, white, or #RRGGBB |
| `-o file` |  | output transparent RGBA PNG file (required) |
| `-softness width` | `0.1` | smoothstep feather width in \[0..1\] above -tolerance for semi-transparent edges |
| `-space space` | `ycbcr` | color distance space: ycbcr (chroma-weighted for shaded screens) or rgb (Euclidean for flat backdrops) |
| `-tolerance threshold` | `0.15` | key distance threshold in \[0..1\] below which pixels become fully transparent |

## kiln texemboss

Apply directional emboss, shaded-relief, and baked-lighting stylization to a texture.

```sh
kiln texemboss [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ambient level` | `0.35` | ambient fill light level (0..1) |
| `-angle degrees` | `135` | directional light azimuth in degrees (0=+X right, 90=+Y top, 135=top-left) |
| `-blend mode` | `replace` | relief blend mode: replace (shaded relief), overlay (albedo relief pop), or multiply |
| `-elevation degrees` | `45` | directional light elevation in degrees (5..89) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color #RRGGBB` | `#ffffff` | highlight tint #RRGGBB or \`#RGB\` hex color |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-shadow-color #RRGGBB` | `#000000` | shadow tint #RRGGBB or \`#RGB\` hex color |
| `-specular intensity` |  | Blinn-Phong specular highlight intensity (0..1) |
| `-strength strength` | `2` | relief normal gradient strength multiplier (>0) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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

## kiln texdelight

Remove uneven baked lighting gradients and directional shadows from an albedo texture.

```sh
kiln texdelight [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-gain clamp` | `3` | maximum multiplicative gain clamp (1..8) in ratio mode |
| `-mode mode` | `ratio` | de-lighting mode: ratio (multiplicative albedo recovery) or highpass (subtractive gradient removal) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preserve-chroma` | `true` | preserve hue ratios when bright lifted pixels approach the highlight gamut limit |
| `-radius radius` | `32` | low-pass Gaussian illumination blur radius in pixels (1..128) |
| `-shadow-floor floor` | `0.08` | minimum low-pass luminance floor (0.01..0.5) to prevent dark shadow noise amplification |
| `-strength strength` | `0.85` | de-lighting correction strength (0..1) |
| `-target-luma luminance` |  | explicit target mean luminance in (0..1\] (0 preserves the input mean luminance) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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

## kiln texsharpen

Sharpen or isolate high-frequency detail in a texture with unsharp mask, high-pass, or Laplacian filtering.

```sh
kiln texsharpen [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `1` | sharpening amount multiplier (>=0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-luma-only` |  | sharpen luminance only while preserving original chroma ratios |
| `-mode mode` | `unsharp` | sharpening mode: unsharp (Gaussian unsharp mask), highpass (0.5-centered detail layer), or laplacian (3x3 8-neighbor kernel) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-radius radius` | `2` | Gaussian blur radius in pixels for unsharp and highpass modes (1..32) |
| `-threshold threshold` |  | minimum detail difference threshold before sharpening (0..1) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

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

## kiln texbilateral

Apply an edge-preserving bilateral denoise and painterly paint-smoothing filter to a texture.

```sh
kiln texbilateral [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-iterations passes` | `1` | number of bilateral filter passes (1..8; 3-5 for stylized paint smoothing) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preserve-alpha` | `true` | preserve the input alpha channel verbatim instead of filtering it |
| `-radius radius` | `3` | spatial kernel radius in pixels (1..12) |
| `-sigma-color sigma` | `0.15` | color range sigma in normalized \[0..1\] RGB distance ((0..1\]) |
| `-sigma-space sigma` | `2` | spatial Gaussian sigma in pixels (>0) |
| `-tile` | `true` | enable periodic toroidal wrapping for seamless tileable textures |

## kiln texinvert

Invert selected RGBA channels, flip OpenGL/DirectX normal map Y, or swizzle PBR texture channels.

```sh
kiln texinvert [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels string` |  | channels to invert as a subset of r,g,b,a (e.g. g, rgb, a, rgba; defaults to rgb when -preset is custom and -swizzle is empty) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | invert RGB channels in linear space using sRGB transfer curves |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preset preset` | `custom` | inversion preset: custom, normal-y (OpenGL\<->DirectX Y-flip), rough-to-gloss, gloss-to-rough, alpha, rgb, or rgba |
| `-renormalize-normal` |  | renormalize RGB as a unit tangent-space normal with nz >= 0 after channel operations |
| `-swizzle mapping` |  | 4-character output channel mapping from r,g,b,a,R,G,B,A,0,1 (uppercase inverts, e.g. rGb1, bgra, rrr1) |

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

## kiln texvignette

Apply a radial, box, or superellipse vignette, alpha border fade, or decal falloff mask to a texture.

```sh
kiln texvignette [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-x center` | `0.5` | normalized horizontal center in \[0..1\] |
| `-center-y center` | `0.5` | normalized vertical center in \[0..1\] |
| `-color color` | `#000000` | target hex color (#RGB or #RRGGBB) used when -mode is color |
| `-invert` |  | invert falloff to fade the center instead of the outer edges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `alpha` | vignette mode: alpha (fade border alpha), darken (darken RGB toward black), or color (blend RGB toward -color) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-power exponent` | `1` | falloff curve exponent (>0; higher values push fade closer to the edge) |
| `-radius radius` | `0.65` | inner untouched radius in \[0..1\] before falloff begins |
| `-roundness exponent` | `4` | superellipse Lp exponent (>=1; 2 matches circle, higher values approach box) |
| `-shape shape` | `circle` | falloff shape: circle (elliptical radial), box (rectangular Chebyshev), or superellipse (rounded-rect Lp norm) |
| `-softness width` | `0.35` | transition width in (0..1\] from inner radius to full falloff |
| `-strength strength` | `1` | maximum falloff strength in \[0..1\] |

## kiln texwrap

Tile a texture seamlessly via toroidal offset, raised-cosine cross-seam blend, or 2x2 mirroring.

```sh
kiln texwrap [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-expand` |  | double output dimensions (2x2) in mirror mode instead of preserving input size |
| `-feather width` | `0.25` | raised-cosine cross-seam feather width fraction in (0..0.5\] for blend mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `blend` | wrap mode: blend (cross-seam feather heal), offset (toroidal roll), or mirror (2x2 mirrored tile) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-px-x pixels` |  | horizontal toroidal offset in pixels for offset mode (overrides -shift-x when set) |
| `-px-y pixels` |  | vertical toroidal offset in pixels for offset mode (overrides -shift-y when set) |
| `-shift-x fraction` | `0.5` | horizontal toroidal offset fraction in \[0..1) for offset mode |
| `-shift-y fraction` | `0.5` | vertical toroidal offset fraction in \[0..1) for offset mode |
| `-unroll` | `true` | roll blended output back so the original composition stays centered |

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

## kiln texposter

Quantize, palette-map, pixelate, and ordered-dither a texture into a retro or pixel-art style.

```sh
kiln texposter [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cut threshold` |  | alpha cutout threshold (0 preserves alpha; >0 snaps alpha to 0/255) |
| `-colors colors` |  | comma-separated #RRGGBB hex colors for -palette custom |
| `-dither matrix` | `bayer4` | ordered dithering matrix: none, bayer2, bayer4, or bayer8 |
| `-dither-strength strength` | `0.35` | ordered dithering strength (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels steps` | `6` | per-channel quantization steps for -palette levels (2..64) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-palette mode` | `levels` | palette mode: levels (uniform channel steps), gameboy, pico8, sweetie16, cga, sepia, or custom |
| `-pixel-size size` | `1` | macro-pixel block size in pixels before palette mapping (>=1) |

## kiln texcrop

Auto-trim sprite margins, crop an explicit sub-rectangle, and pad to square or power-of-two canvases.

```sh
kiln texcrop [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align alignment` | `center` | sprite alignment inside padded canvas: center, top-left, or bottom-center |
| `-auto` | `true` | auto-trim empty margins (default true unless an explicit -x/-y/-width/-height crop rectangle is given) |
| `-bg color` | `transparent` | padded margin fill color: transparent, #RRGGBB, or #RRGGBBAA |
| `-height pixels` |  | explicit crop height in pixels (>0; disables -auto) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-pad pixels` |  | safety margin pixels added on each side of the cropped sprite (>=0) |
| `-pot` |  | pad the output canvas to the next power-of-two dimensions |
| `-square` |  | pad the output canvas into a square (max(w, h) x max(w, h)) |
| `-threshold cutoff` | `0.01` | auto-trim cutoff in \[0..1\] |
| `-trim-by mode` | `alpha` | auto-trim mode: alpha (alpha > threshold) or corner (RGB distance from top-left pixel > threshold) |
| `-width pixels` |  | explicit crop width in pixels (>0; disables -auto) |
| `-x pixels` |  | explicit crop origin X in pixels (>=0) |
| `-y pixels` |  | explicit crop origin Y in pixels (>=0) |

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

## kiln texsplat

Synthesize a normalized 4-layer RGBA terrain splat weight map from a heightmap.

```sh
kiln texsplat [flags] <heightmap.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend width` | `0.12` | smoothstep transition width in \[0.01..0.5\] between material bands (overrides preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amplitude` | `0.06` | deterministic 2D value-noise breakup amplitude in \[0..0.5\] (overrides preset) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-preset preset` | `alpine` | biome preset: alpine, desert, volcanic, coastal, or tundra |
| `-rock-slope threshold` | `0.35` | normalized Sobel slope threshold in \[0..1\] above which rock/cliff dominates (overrides preset) |
| `-sand-height threshold` | `0.25` | normalized elevation threshold in \[0..1\] below which sand/dirt dominates (overrides preset) |
| `-seed seed` | `1` | deterministic RNG/noise seed |
| `-snow-height threshold` | `0.72` | normalized elevation threshold in \[0..1\] above which snow/peak dominates (overrides preset) |
| `-strength multiplier` | `4` | height-to-slope Sobel multiplier in \[0.1..20\] (overrides preset) |
| `-wrap` |  | wrap Sobel gradient sampling at edges for seamless tiling |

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

## kiln texgrid

Synthesize anti-aliased procedural sci-fi tech-grid, blueprint, polar radar, isometric, and HUD reticle textures.

```sh
kiln texgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` |  | background #RRGGBB or \`#RRGGBBAA\` hex color (defaults to mode palette, or transparent with -transparent) |
| `-cells count` | `8` | major cell or polar ring count (1..128) |
| `-glow radius` |  | soft outer glow halo radius in pixels around major lines (0..16) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width pixels` | `2` | major line thickness in pixels (0.25..64) |
| `-major #RRGGBB` |  | major line #RRGGBB or \`#RRGGBBAA\` hex color (defaults to mode palette) |
| `-minor #RRGGBB` |  | minor line #RRGGBB or \`#RRGGBBAA\` hex color (defaults to mode palette) |
| `-minor-width pixels` | `1` | minor line thickness in pixels (0..32; 0 hides minor lines) |
| `-mode mode` | `cartesian` | pattern mode (cartesian, blueprint, polar, isometric, reticle) |
| `-o file` |  | output grid texture PNG file (required) |
| `-subdivisions multiplier` | `4` | minor subdivisions per major cell or polar spoke multiplier (1..32) |
| `-transparent` |  | render on a transparent alpha background for HUD and decal overlays |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texhalftone

Apply stylized comic or manga halftone dot, line-screen, diamond, or CMYK rosette screening to a texture.

```sh
kiln texhalftone [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `45` | base screen rotation angle in degrees |
| `-cell-size pitch` | `8` | halftone screen cell pitch in pixels (2..128) |
| `-contrast contrast` | `1` | tonal contrast curve applied before dot sizing (0.1..4.0) |
| `-ink #RRGGBB` | `#111111` | foreground ink #RRGGBB hex color in mono mode |
| `-invert` |  | invert luminance (light dots on dark ink) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-mode mode` | `mono` | halftone screening mode: mono, cmyk, or color |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-paper #RRGGBB` | `#F6F2E8` | background paper #RRGGBB hex color in mono mode |
| `-shape shape` | `circle` | halftone dot shape: circle, diamond, line, or square |
| `-softness softness` | `0.15` | anti-alias edge softness of halftone dots (0..1) |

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

## kiln texbloom

Apply Blender Compositor-style fog-glow, anamorphic streaks, or starburst bloom to a texture.

```sh
kiln texbloom [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | streak or starburst rotation angle in degrees |
| `-bloom-only` |  | output only the extracted bloom pass for additive engine compositing |
| `-intensity strength` | `0.85` | additive bloom strength (0..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `fog-glow` | bloom mode (fog-glow, streaks or star) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-radius radius` | `8` | bloom spread radius in pixels (1..128) |
| `-soft-knee width` | `0.25` | quadratic soft-knee width around threshold (0..1) |
| `-streaks rays` | `4` | number of glare rays for star mode (1..8) |
| `-threshold threshold` | `0.75` | luminance threshold above which pixels emit bloom (0..1) |
| `-tint hex` | `#FFFFFF` | bloom color hex tint (#RGB or #RRGGBB) |
| `-wrap` |  | wrap coordinates seamlessly across borders for tileable emissive textures |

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

## kiln texglitch

Apply deterministic cyberpunk, VHS, datamosh, or CRT glitch post-processing to a PNG image.

```sh
kiln texglitch [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-intensity strength` | `0.5` | overall glitch strength (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-mode mode` | `cyber` | glitch mode: cyber, vhs, datamosh, or crt |
| `-noise amount` | `0.1` | digital static snow and grain amount (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-rgb-split offset` | `4` | horizontal red/blue chromatic split offset in pixels (0..64) |
| `-scanlines depth` | `0.25` | CRT scanline darkening depth (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-shift shift` | `12` | maximum horizontal tear shift in pixels (0..256) |
| `-slices bands` | `12` | number of torn horizontal displacement bands (0..128) |

## kiln texpixelate

Pixelate or downscale a texture into crisp pixel art with optional binary alpha, silhouette outline, and pixel grid.

```sh
kiln texpixelate [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold threshold` | `128` | binary alpha threshold (0 preserves continuous alpha; 1..255 snaps alpha to 0/255) |
| `-block size` | `8` | pixel block size in source pixels (1..256) |
| `-downscale` |  | output low-resolution pixel grid (ceil(W/block) x ceil(H/block)) instead of upscaled source size |
| `-grid-alpha opacity` |  | pixel-grid separator line opacity between blocks when -downscale is false (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `average` | block sampling mode: average, center, or dominant |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-outline` |  | draw a 1-block silhouette outline around opaque sprite blocks |
| `-outline-color #RRGGBB` | `#141013` | silhouette outline #RRGGBB hex color when -outline is set |

## kiln texcaustic

Synthesize seamless tileable underwater and glass light-caustics textures with optional RGB chromatic dispersion.

```sh
kiln texcaustic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | deep water background #RRGGBB hex color |
| `-brightness multiplier` | `1` | caustic intensity multiplier (0.1..4) |
| `-cells count` | `8` | periodic cell grid count for seamless tiling (2..64) |
| `-color #RRGGBB` | `#B8F2FF` | caustic light #RRGGBB hex tint |
| `-dispersion offset` | `0.015` | RGB chromatic offset used in prism mode (0..0.1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `water` | caustic synthesis mode (water, prism, ripples) |
| `-o file` |  | output caustic texture PNG file (required) |
| `-phase phase` |  | periodic animation phase in \[0, 1) where 0 and 1 match identically |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness exponent` | `3.5` | caustic filament contrast exponent (0.5..16) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texwood

Synthesize seamless procedural wood grain, floorboards, herringbone parquet, and end-grain PBR textures.

```sh
kiln texwood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distortion distortion` | `2.5` | fBm turbulence grain distortion (0..20) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output wood texture PNG file (required) |
| `-pattern pattern` | `planks` | wood layout pattern (planks, grain, herringbone, endgrain) |
| `-planks-x columns` | `2` | plank columns across X for planks and herringbone (1..32) |
| `-planks-y rows` | `6` | plank rows across Y (1..64) |
| `-preset preset` | `oak` | wood species color preset (oak, walnut, pine, cherry, ebony, weathered) |
| `-rings density` | `12` | annual wood ring density (1..100) |
| `-seam fraction` | `0.03` | plank bevel seam gap fraction (0..0.25) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texfabric

Synthesize seamless procedural woven cloth, denim twill, tartan plaid, quilted gambeson, and chainmail PBR textures.

```sh
kiln texfabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output fabric texture PNG file (required) |
| `-preset preset` | `linen` | color palette preset (linen, denim, burlap, crimson-tartan, gambeson, steel-mail) |
| `-roughness strength` | `0.15` | fiber micro-variation and fuzz noise strength (0..1) |
| `-seed seed` | `1` | deterministic integer seed |
| `-threads count` | `32` | seamless thread or cell repeat count across the tile (4..256) |
| `-warp #RRGGBB` |  | optional warp #RRGGBB hex color override |
| `-weave weave` | `plain` | fabric weave pattern (plain, twill, tartan, quilted, chainmail) |
| `-weft #RRGGBB` |  | optional weft #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texmarble

Synthesize seamless procedural marble, granite, travertine, and terrazzo architectural stone textures.

```sh
kiln texmarble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base #RRGGBB` |  | optional base stone #RRGGBB hex color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/roughness map with recessed veins and pores |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stone texture PNG file (required) |
| `-pattern pattern` | `veined` | stone pattern (veined, granite, travertine, terrazzo) |
| `-preset preset` | `carrara` | stone color preset (carrara, nero-gold, emerald, rose, granite-gray, terrazzo-cream) |
| `-scale frequency` | `4` | periodic feature frequency (1..32; rounded to integer period for seamless tiling) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-sharpness exponent` | `2.5` | vein and pore contrast exponent (0.5..12) |
| `-turbulence intensity` | `3.5` | domain-warp distortion intensity (0..16) |
| `-vein #RRGGBB` |  | optional vein or aggregate #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texclouds

Synthesize seamless tileable procedural clouds, sky-dome cirrus/cumulus, billowing smoke, and space nebula textures.

```sh
kiln texclouds [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output transparent-background PNG where cloud density drives alpha |
| `-cloud #RRGGBB` |  | lit cloud/plasma #RRGGBB hex color (defaults to mode palette) |
| `-coverage coverage` | `0.5` | cloud density coverage bias (0.05..0.95) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cumulus` | cloud synthesis mode (cumulus, cirrus, smoke, nebula) |
| `-o file` |  | output clouds texture PNG file (required) |
| `-octaves octaves` | `5` | fBm detail octaves (1..8) |
| `-scale frequency` | `4` | base periodic cell frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-shadow #RRGGBB` |  | cloud underside/secondary #RRGGBB hex color (defaults to mode palette) |
| `-sky #RRGGBB` |  | background sky #RRGGBB hex color (defaults to mode palette) |
| `-softness softness` | `0.35` | cloud edge transition softness (0.05..1) |
| `-warp strength` | `0.6` | domain-warp turbulence strength (0..4) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texdither

Apply error-diffusion or ordered dithering with retro console palettes to a texture.

```sh
kiln texdither [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-dither` |  | dither alpha channel to binary 0/255 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `4` | per-channel quantization levels when -palette uniform (2..64) |
| `-method algorithm` | `floyd-steinberg` | dithering algorithm: floyd-steinberg, atkinson, stucki, sierra-lite, bayer4, or bayer8 |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-palette palette` | `uniform` | target color palette: uniform, 1bit, gameboy, pico8, cga, or c64 |
| `-serpentine` | `true` | alternate scanline direction on odd rows for error diffusion |
| `-strength strength` | `1` | error diffusion or ordered dither strength (0..1) |

## kiln texedge

Extract edge-wear masks, ink contours, or stylized line-art overlays from a texture.

```sh
kiln texedge [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#FFFFFF` | background #RRGGBB hex color for ink style |
| `-color-edges` | `true` | compute max gradient across R, G, B channels instead of luminance only |
| `-edge-color #RRGGBB` | `#111111` | edge line #RRGGBB hex color for ink, overlay, and alpha styles |
| `-invert` |  | invert extracted edge mask intensity |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-method method` | `sobel` | edge detection method: sobel, scharr, laplacian, or dog |
| `-mix opacity` | `1` | edge overlay opacity in overlay style (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-sigma sigma` | `1.2` | base Gaussian sigma in pixels for dog mode (0.3..8.0) |
| `-strength multiplier` | `1.5` | edge gain multiplier (0.1..20.0) |
| `-style style` | `mask` | output style: mask, ink, overlay, or alpha |
| `-threshold floor` |  | soft-threshold noise floor below which weak gradients are suppressed (0..1) |
| `-wrap` |  | wrap border sampling seamlessly for tileable textures |

## kiln texradial

Synthesize procedural radial particle, shockwave ring, starburst flare, vortex, and magic halo VFX sprites.

```sh
kiln texradial [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write intensity to alpha channel (false outputs additive RGB on opaque black) |
| `-falloff exponent` | `2.2` | radial falloff exponent (0.2..16) |
| `-height height` | `256` | output sprite height in pixels (16..4096) |
| `-inner #RRGGBB` | `#FFFFFF` | hot core #RRGGBB hex color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise noise` |  | organic angular/radial noise modulation (0..1) |
| `-o file` |  | output radial VFX sprite PNG file (required) |
| `-outer #RRGGBB` | `#38BDF8` | outer glow tint #RRGGBB hex color |
| `-radius radius` | `0.65` | ring or halo peak radius in normalized \[0, 1\] (0.05..0.95) |
| `-rays count` | `6` | ray or arm count for starburst, vortex, and halo (1..32) |
| `-seed seed` | `1` | deterministic RNG seed for noise modulation |
| `-shape shape` | `glow` | radial VFX shape (glow, ring, starburst, vortex, halo) |
| `-thickness thickness` | `0.12` | ring or halo radial thickness (0.01..0.5) |
| `-twist twist` | `3` | spiral twist factor for vortex (-20..20) |
| `-width width` | `256` | output sprite width in pixels (16..4096) |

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

## kiln texmosaic

Stylize a texture into stained-glass, Voronoi crystal, hexagonal honeycomb, triangular, or diamond mosaic cells.

```sh
kiln texmosaic [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel strength` | `0.2` | directional glass-facet shading strength across each cell (0..1) |
| `-border width` | `1.5` | stained-glass leading / grout width in pixels (0..16; 0 disables borders) |
| `-border-color #RRGGBB` | `#141418` | leading / grout #RRGGBB hex color |
| `-cell-size pixels` | `16` | mosaic cell pitch in pixels (3..256) |
| `-jitter jitter` | `0.75` | Voronoi cell seed jitter (0..1; 0 is a square grid, 1 is full organic Voronoi) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor between original image and mosaic output (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-sample mode` | `average` | cell color sampling mode: average or center |
| `-seed seed` | `1` | deterministic RNG seed for Voronoi jitter |
| `-shape shape` | `voronoi` | mosaic cell shape: voronoi, hex, triangle, or diamond |
| `-wrap` |  | wrap cells periodically across image edges for seamless tileable textures |

## kiln texmetal

Synthesize seamless procedural brushed, diamond-plate, corrugated, riveted, and hex-mesh industrial metal PBR textures.

```sh
kiln texmetal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output metal texture PNG file (required) |
| `-pattern pattern` | `brushed` | metal surface pattern (brushed, diamond-plate, corrugated, riveted, hex-mesh) |
| `-preset preset` | `steel` | metal alloy color preset (steel, aluminum, copper, brass, gunmetal, rusted-iron) |
| `-scale count` | `8` | integer tile repeat count across the texture (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear amount` | `0.25` | patina, rust, grime, and micro-scratch amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texswirl

Apply smooth bilinear UV distortion warps (swirl, bulge/pinch, ripple, or barrel lens) to a PNG image.

```sh
kiln texswirl [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `180` | peak vortex twist angle in degrees for swirl mode (-1440..1440) |
| `-cx center` | `0.5` | normalized horizontal warp center |
| `-cy center` | `0.5` | normalized vertical warp center |
| `-edge edge` | `clamp` | out-of-bounds edge sampling mode: clamp, wrap, or transparent |
| `-frequency cycles` | `6` | wave cycles across the image for ripple mode (0.5..64) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-mode mode` | `swirl` | distortion mode: swirl, bulge, ripple, or barrel |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-phase phase` |  | periodic wave phase in \[0, 1) for ripple mode |
| `-radius radius` | `0.5` | normalized effect radius for swirl and bulge modes (0.05..2) |
| `-strength intensity` | `0.5` | warp intensity for bulge/pinch, ripple, or barrel/pincushion mode (-2..2) |

## kiln texthreshold

Extract binary or soft-feathered masks, alpha cutouts, and duotone ramps from a texture.

```sh
kiln texthreshold [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | background #RRGGBB color for duotone output |
| `-bias bias` |  | offset bias in \[-0.5, 0.5\] added to local mean in adaptive mode |
| `-channel channel` | `luma` | source channel (luma, red, green, blue, alpha, saturation) |
| `-cutoff cutoff` | `0.5` | normalized threshold cutoff in \[0, 1\] for fixed mode |
| `-fg #RRGGBB` | `#FFFFFF` | foreground #RRGGBB color for duotone output |
| `-high bound` | `0.75` | upper bandpass bound in (0, 1\] for range mode |
| `-invert` |  | invert the resulting mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-low bound` | `0.25` | lower bandpass bound in \[0, 1) for range mode |
| `-method method` | `fixed` | thresholding method (fixed, otsu, range, adaptive) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-output mode` | `mask` | output mode (mask, cutout, duotone) |
| `-softness width` |  | smoothstep feather width in \[0, 0.5\] (0 for crisp binary) |
| `-window width` | `15` | local neighborhood width (odd 3..127) for adaptive mode |

## kiln texlevels

Remap PBR texture histogram levels, gamma, auto-contrast and output range.

```sh
kiln texlevels [flags] <input-image>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto` |  | compute input black and white points from histogram percentiles |
| `-auto-clip fraction` | `0.01` | tail percentile fraction clipped on each end with -auto (0..0.25) |
| `-channel channel` | `rgb` | target channel (rgb, r, g, b, a or rgba) |
| `-gamma curve` | `1` | midtone gamma curve (0.05..10; >1 brightens, \<1 darkens) |
| `-in-black [0..1]` |  | input shadow clip point in \[0..1\] |
| `-in-white [0..1]` | `1` | input highlight clip point in \[0..1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output PNG or JPEG file (required) |
| `-out-black [0..1]` |  | output black point in \[0..1\] |
| `-out-white [0..1]` | `1` | output white point in \[0..1\] |

## kiln texrust

Synthesize seamless tileable procedural iron rust, peeling industrial paint, copper verdigris patina, and rain-streak corrosion PBR textures.

```sh
kiln texrust [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base #RRGGBB` |  | base metal or paint #RRGGBB hex color override (defaults to mode palette) |
| `-coverage coverage` | `0.55` | rust or corrosion coverage fraction (0.05..0.95) |
| `-drips intensity` | `0.35` | vertical downward streak bleeding intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask` |  | output grayscale corrosion/roughness mask (0=clean metal/paint, 255=heavy corrosion) |
| `-mode mode` | `iron-rust` | corrosion synthesis mode (iron-rust, peeling-paint, verdigris, rain-streaks) |
| `-o file` |  | output rust texture PNG file (required) |
| `-rust #RRGGBB` |  | primary oxide or patina #RRGGBB hex color override (defaults to mode palette) |
| `-scale frequency` | `6` | base integer periodic frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texstripes

Synthesize seamless procedural industrial hazard, chevron, racing, crosswalk, and barber-pole stripe textures.

```sh
kiln texstripes [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` |  | primary stripe #RRGGBB or \`#RRGGBBAA\` hex color override |
| `-color-b #RRGGBB` |  | background stripe #RRGGBB or \`#RRGGBBAA\` hex color override (ignored with -transparent) |
| `-duty fraction` | `0.5` | primary stripe width fraction (0.05..0.95) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stripe texture PNG file (required) |
| `-pattern pattern` | `hazard` | stripe pattern (hazard, chevron, racing, crosswalk, barber) |
| `-preset preset` | `caution` | color palette preset (caution, danger, cyber, racing-red, road) |
| `-repeat repeat` | `6` | integer tile repeat count for seamless tiling (1..64) |
| `-seed seed` | `1` | deterministic seed for -wear distress noise |
| `-transparent` |  | make the background transparent alpha for trim-sheet and road-decal overlays |
| `-wear amount` |  | painted-wear chipping and tire-scuff grime amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texcurves

Apply RGB tone curves and split-channel color grading to a texture.

```sh
kiln texcurves [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-b points` |  | blue channel control points as "x0:y0,x1:y1,..." applied on top of the master curve |
| `-g points` |  | green channel control points as "x0:y0,x1:y1,..." applied on top of the master curve |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor with the original image (0..1) |
| `-o file` |  | output 8-bit RGBA PNG file (required) |
| `-points points` |  | master RGB curve control points as "x0:y0,x1:y1,..." with strictly increasing x in \[0,1\] and y in \[0,1\] |
| `-preset preset` |  | tone-curve preset: custom, s-curve, filmic, faded-film, cross-process, noir, or solarize (default s-curve, or custom when points are given) |
| `-r points` |  | red channel control points as "x0:y0,x1:y1,..." applied on top of the master curve |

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

## kiln texscratches

Synthesize seamless tileable procedural micro-scratches, weapon gouges, brushed wear, and spiderweb impact crack PBR masks.

```sh
kiln texscratches [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output transparent-background PNG where scratch intensity drives alpha |
| `-angle degrees` |  | preferred orientation in degrees (used in directional mode) |
| `-count N` | `180` | number of scratches or crack branches N (1..5000) |
| `-curvature bend` | `0.35` | quadratic Bezier arc bend (0..2) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-invert` |  | output dark scratches on white background instead of bright scratches on black |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width width` | `1.5` | peak scratch stroke width in pixels (0.5..24) |
| `-max-len length` | `0.22` | maximum stroke length as fraction of image diagonal (0..1\] |
| `-min-len length` | `0.04` | minimum stroke length as fraction of image diagonal (0..1\] |
| `-mode mode` | `micro` | scratch synthesis mode (micro, gouges, directional, cracks) |
| `-o file` |  | output scratches texture PNG file (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-spread spread` | `15` | angular spread in degrees for directional mode (0..180) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texscales

Synthesize seamless procedural dragon/fish scales, roof shingles, and scale-mail armor PBR textures.

```sh
kiln texscales [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-a #RRGGBB` |  | override scale center/highlight #RRGGBB color |
| `-color-b #RRGGBB` |  | override scale edge/shadow #RRGGBB color |
| `-cols columns` | `8` | scale columns across X (2..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output scale texture PNG file (required) |
| `-pattern pattern` | `dragon` | overlapping scale pattern (dragon, fish, shingles, armor) |
| `-preset preset` | `emerald-dragon` | material color preset (emerald-dragon, crimson-wyrm, koi-gold, slate-roof, cedar-shingle, steel-lamellar) |
| `-rows rows` | `10` | scale rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-variation jitter` | `0.2` | per-scale color and value jitter (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texcamo

Synthesize seamless tileable military and sci-fi camouflage PBR textures (woodland, digital, splinter, tiger, hex).

```sh
kiln texcamo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain noise` |  | fabric or matte paint micro-grain noise (0..0.5) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output camouflage texture PNG file (required) |
| `-palette palette` | `woodland` | 4-color camouflage palette (woodland, desert, arctic, urban, naval, cyber) |
| `-pattern pattern` | `woodland` | camouflage pattern (woodland, digital, splinter, tiger, hex) |
| `-scale frequency` | `4` | integer periodic base frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness crispness` | `1` | edge crispness from soft spray (0) to hard paint (1) (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texcircuit

Synthesize seamless procedural sci-fi PCB circuit board, 45-degree trace, via pad, and microchip textures.

```sh
kiln texcircuit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` |  | board solder-mask #RRGGBB hex color override |
| `-chips blocks` | `4` | number of IC microchip blocks with perimeter pins (0..32) |
| `-density density` | `0.7` | trace population density (0.1..1) |
| `-glow radius` |  | outer emissive glow radius in pixels around traces and vias (0..12) |
| `-grid cells` | `24` | toroidal routing grid cells per axis (8..128) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height and emissive mask (bright features on black) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output circuit texture PNG file (required) |
| `-pad #RRGGBB` |  | solder via pad #RRGGBB hex color override |
| `-preset preset` | `pcb-green` | circuit palette preset (pcb-green, cyber-cyan, crimson-core, gold-wafer, blueprint) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-trace #RRGGBB` |  | copper or neon trace #RRGGBB hex color override |
| `-trace-width pixels` | `2.5` | trace line width in pixels (0.8..16) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texdots

Synthesize seamless procedural dot, perforation, raised grip stud, concentric ring, and scatter textures.

```sh
kiln texdots [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#1E293B` | background #RRGGBB or \`#RRGGBBAA\` hex color (ignored with -transparent) |
| `-cols columns` | `12` | dot grid columns across the tile (2..128) |
| `-dot-color #RRGGBB` | `#F8FAFC` | dot foreground #RRGGBB or \`#RRGGBBAA\` hex color |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output a grayscale height/bump map (raised dots bright, background dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output texture PNG file (required) |
| `-pattern pattern` | `hex-dots` | dot pattern (hex-dots, grid-dots, rings, studs, scatter) |
| `-radius radius` | `0.32` | dot radius as a fraction of cell pitch (0.05..0.48) |
| `-rows rows` | `12` | dot grid rows across the tile (2..128; odd counts round up to even for hex-stagger) |
| `-seed seed` | `1` | deterministic RNG seed for scatter positions and subtle dot-size variation |
| `-softness softness` | `0.04` | anti-alias edge softness fraction (0..0.5) |
| `-transparent` |  | render on a transparent alpha background for UI and decal overlays |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texknurl

Synthesize seamless procedural diamond knurling, carbon-fiber weave, stippling, speaker grille, and rubber tread PBR textures.

```sh
kiln texknurl [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | relief depth and cavity shadow contrast (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output knurl texture PNG file (required) |
| `-pattern pattern` | `diamond` | knurl/grip surface pattern (diamond, carbon, stipple, grille, tread) |
| `-preset preset` | `gunmetal` | material color preset (gunmetal, carbon-black, polymer-fde, anodized-red, brass-machined, rubber-matte) |
| `-scale count` | `16` | integer tile repeat count across the texture (2..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texice

Synthesize seamless tileable procedural glacial ice, window frost crystals, frozen lake cracks, and sastrugi snow crust PBR/height textures.

```sh
kiln texice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks density` | `0.55` | fracture and fissure density (0..1) |
| `-depth-color #RRGGBB` |  | deep ice or water #RRGGBB hex color override (defaults to mode palette) |
| `-frost intensity` | `0.4` | surface frost and snow dusting intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/roughness map instead of albedo RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `glacier` | ice synthesis mode (glacier, frost, frozen-lake, snow-crust) |
| `-o file` |  | output ice texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-surface-color #RRGGBB` |  | bright frost or fracture #RRGGBB hex color override (defaults to mode palette) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texlava

Synthesize seamless tileable volcanic magma, cracked basalt crust, and emissive molten fissure textures.

```sh
kiln texlava [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crust thickness` | `0.5` | cooled dark basalt crust thickness (0.05..0.95) |
| `-emissive` |  | output pure emissive map (black cooled crust, vivid glowing magma veins) |
| `-heat intensity` | `0.55` | molten glow fraction and blackbody temperature intensity (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale heightmap (raised basalt plates, recessed molten fissures) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cracked` | lava synthesis mode (cracked, flowing, embers, plasma) |
| `-o file` |  | output lava texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-warp turbulence` | `1.2` | organic domain-warp turbulence distorting crust plates (0..6) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texbark

Synthesize seamless procedural tree bark furrows, birch lenticels, pine plates, and mossy trunk PBR textures.

```sh
kiln texbark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | furrow and fissure depth contrast (0.1..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss moss` |  | organic forest moss and lichen coverage in crevices (0..1) |
| `-o file` |  | output tree bark texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic base frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-species species` | `oak` | tree bark species (oak, birch, pine, redwood, charred) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texcobble

Synthesize seamless procedural cobblestone, flagstone, street sett, and medieval ashlar stone textures.

```sh
kiln texcobble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map with domed stones bright and mortar joints dark |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mortar width` | `0.12` | mortar joint width (0.02..0.4) |
| `-moss amount` |  | moss growth amount in mortar joints (0..1; preset mossy-ruin defaults to 0.55) |
| `-o file` |  | output cobblestone texture PNG file (required) |
| `-pattern pattern` | `cobble` | stone paving pattern (cobble, flagstone, sett, ashlar) |
| `-preset preset` | `granite` | stone color preset (granite, sandstone, mossy-ruin, basalt-wet, dungeon-slate, roman-travertine) |
| `-scale count` | `6` | periodic stone count across tile (2..32) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texgrass

Synthesize seamless tileable procedural meadow grass blades, forest moss, autumn fallen leaves, and mowed turf lawn PBR/height textures.

```sh
kiln texgrass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | blade, leaf, or clump coverage density (0.1..1) |
| `-flowers density` |  | scattered wildflower or clover accent density (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (bright raised tips/leaves/tufts, dark soil gaps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `meadow` | ground foliage synthesis mode (meadow, moss, autumn, turf) |
| `-o file` |  | output grass texture PNG file (required) |
| `-preset preset` | `spring` | foliage color palette preset (spring, dry-savanna, forest-deep, autumn-gold, alien-teal) |
| `-scale frequency` | `8` | base integer periodic frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texsand

Synthesize seamless tileable procedural desert sand ripples, wet beach sand, cracked dry mudflats, and riverbed gravel PBR/height textures.

```sh
kiln texsand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain amplitude` | `0.25` | fine mineral sand grain micro-noise amplitude (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (ripple crests and pebbles bright, troughs and cracks dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ripples` | terrain synthesis mode (ripples, beach, cracked-mud, gravel) |
| `-o file` |  | output sand texture PNG file (required) |
| `-preset preset` | `sahara` | mineral color preset (sahara, red-mars, white-coral, black-volcanic, dry-clay, river-pebble) |
| `-scale frequency` | `8` | integer periodic ripple or plate frequency for seamless tiling (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-warp distortion` | `0.6` | wind-drift domain-warp distortion (0..4) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texconcrete

Synthesize seamless procedural brutalist formwork concrete, cracked asphalt, sidewalk slabs, and exposed aggregate PBR textures.

```sh
kiln texconcrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks intensity` | `0.2` | surface hairline crack and spalling intensity (0..1) |
| `-grime dirt` | `0.3` | water-stain, efflorescence, and surface mottling dirt (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map with dark pores, tie-rod holes, joints, and cracks |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `formwork` | concrete surface mode (formwork, asphalt, sidewalk, aggregate) |
| `-o file` |  | output concrete texture PNG file (required) |
| `-preset preset` | `raw-gray` | material color preset (raw-gray, weathered-bunker, wet-asphalt, warm-limestone, painted-industrial) |
| `-scale frequency` | `4` | periodic panel/cell frequency (1..32) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texwater

Synthesize seamless tileable water surface textures, wave heightmaps, and tangent-space normal maps.

```sh
kiln texwater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-choppiness sharpness` | `0.6` | wave crest steepness and ridge sharpness (0..1) |
| `-deep-color #RRGGBB` |  | optional deep water #RRGGBB hex override |
| `-foam coverage` | `0.25` | whitecap and stylized foam coverage (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale wave heightfield instead of shaded albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ocean` | water surface synthesis mode (ocean, pond, toon, rapids) |
| `-normal-map` |  | output tangent-space RGB normal map derived from the periodic wave heightfield |
| `-o file` |  | output water texture PNG file (required) |
| `-phase phase` |  | periodic animation phase in \[0, 1) where 0 and 1 match identically |
| `-scale frequency` | `6` | periodic integer wave frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-shallow-color #RRGGBB` |  | optional shallow water #RRGGBB hex override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texleather

Synthesize seamless procedural pebbled full-grain leather, crocodile hide, stitched saddle leather, and suede PBR textures.

```sh
kiln texleather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pebbled` | leather surface mode (pebbled, crocodile, stitched, suede) |
| `-o file` |  | output leather texture PNG file (required) |
| `-preset preset` | `saddle-brown` | color palette preset (saddle-brown, obsidian-black, oxblood-red, tan-vintage, emerald-hide, ivory-parchment) |
| `-scale scale` | `12` | periodic cell or panel repeat scale across the tile (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear wear` | `0.25` | distress creases, scuff lightening, and patina wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texplaster

Synthesize seamless tileable procedural Venetian stucco, rough adobe plaster, painted drywall, and peeling antique wallpaper PBR/height textures.

```sh
kiln texplaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage intensity` | `0.2` | hairline cracks, water-stain mottling, and peeling intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (trowel ridges bright, pits/cracks/peeled-undercoat dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `stucco` | plaster synthesis mode (stucco, adobe, drywall, peeling) |
| `-o file` |  | output plaster texture PNG file (required) |
| `-preset preset` | `warm-cream` | architectural plaster palette preset (warm-cream, terracotta-adobe, sage-stucco, aged-ochre, haunted-teal, gallery-white) |
| `-roughness amplitude` | `0.4` | surface troweling and grit bump amplitude (0..1) |
| `-scale frequency` | `4` | base integer periodic frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texsnow

Synthesize seamless tileable procedural fresh powder snow, wind-swept alpine drifts, packed trail footprints, and road slush PBR or height textures.

```sh
kiln texsnow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth contrast` | `0.5` | shadow and height relief contrast (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (drift crests bright, shadow troughs and footprints dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `powder` | snow surface synthesis mode (powder, drifts, packed, slush) |
| `-o file` |  | output snow texture PNG file (required) |
| `-preset preset` | `alpine-blue` | snow lighting and color preset (alpine-blue, sunset-pink, overcast-gray, arctic-teal, urban-slush) |
| `-scale frequency` | `6` | integer periodic drift frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sparkle density` | `0.3` | crystalline ice-glint sparkle density (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln textile

Synthesize seamless procedural architectural ceramic subway, square, hex, checkerboard, and Moroccan zellige tile PBR textures.

```sh
kiln textile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.08` | beveled tile edge profile width (0..0.3) |
| `-cols columns` | `6` | tile columns across X (2..64) |
| `-grout fraction` | `0.06` | grout line width fraction (0.01..0.25) |
| `-grout-color #RRGGBB` |  | optional grout #RRGGBB hex color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output ceramic tile texture PNG file (required) |
| `-pattern pattern` | `subway` | tile layout pattern (subway, square, hex, checker, moroccan) |
| `-preset preset` | `white-subway` | ceramic tile color preset (white-subway, pool-aqua, terracotta, diner-bw, emerald-zellige, slate-modern) |
| `-rows rows` | `12` | tile rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-tile-color #RRGGBB` |  | optional primary tile #RRGGBB hex color override |
| `-variation amount` | `0.12` | per-tile glaze shade jitter and surface micro-glaze amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texsky

Synthesize seamless 360-degree equirectangular skybox dome textures with Rayleigh/Mie scattering, sun, clouds, stars, and aurora.

```sh
kiln texsky [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clouds fraction` | `0.35` | upper-hemisphere cloud cover fraction (0..1) |
| `-ground #RRGGBB` |  | lower-hemisphere ground bounce #RRGGBB hex color (defaults to preset) |
| `-height height` | `512` | output skybox height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output equirectangular skybox PNG file (required) |
| `-preset preset` | `day` | sky dome preset (day, sunset, night, aurora, overcast, alien) |
| `-seed seed` | `1` | deterministic integer seed |
| `-stars density` | `-1` | starfield density (0..1, or -1 for preset default) |
| `-sun-azimuth degrees` | `180` | sun compass heading degrees (0..360) |
| `-sun-elevation degrees` |  | sun elevation degrees (-30..90; defaults per preset) |
| `-turbidity turbidity` | `2.5` | atmospheric Mie haze turbidity (1..10) |
| `-width width` | `1024` | output skybox width in pixels (32..4096) |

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

## kiln texdecal

Synthesize alpha-transparent procedural game decals (scorch marks, bullet holes, splatters, puddles, and cracked glass).

```sh
kiln texdecal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional #RRGGBB hex color override (defaults per decal type) |
| `-detail int` | `14` | count of radiating rays, crack arms, or satellite droplets (3..64) |
| `-height height` | `512` | output decal height in pixels (32..4096) |
| `-intensity intensity` | `0.9` | peak decal opacity intensity (0.1..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output alpha-transparent decal PNG file (required) |
| `-radius radius` | `0.72` | normalized outer decal radius (0.15..0.92) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `scorch` | game decal type (scorch, bullet-hole, splatter, puddle, glass-crack) |
| `-width width` | `512` | output decal width in pixels (32..4096) |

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

## kiln texrune

Synthesize procedural arcane magic circle, eldritch sigil, sci-fi holo-ring, and alchemy floor rune decals.

```sh
kiln texrune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | background #RRGGBB hex color used when -transparent=false |
| `-color #RRGGBB` | `#38BDF8` | emissive rune #RRGGBB hex color (hot white core with tinted glow) |
| `-glow radius` | `6` | soft outer emissive glow halo radius in pixels (0..24) |
| `-height height` | `512` | output decal height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width thickness` | `3` | primary stroke thickness in pixels (1..16) |
| `-o file` |  | output rune decal PNG file (required) |
| `-points order` | `6` | inscribed star/polygon symmetry order (3..12) |
| `-seed seed` | `1` | deterministic RNG seed for procedural rune glyphs and arc gaps |
| `-style style` | `arcane` | rune decal style (arcane, eldritch, holo, alchemy) |
| `-transparent` | `true` | transparent alpha background for floor decals (false renders opaque background for additive blending) |
| `-width width` | `512` | output decal width in pixels (64..4096) |

## kiln texfoliage

Synthesize procedural RGBA alpha-cutout foliage cards for branches, ferns, grass tufts, palms, and ivy.

```sh
kiln texfoliage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output opaque grayscale opacity cutout mask (R=G=B=alpha, A=255) |
| `-density N` | `18` | number of leaves, blades, or leaflet pairs N (4..128) |
| `-height height` | `512` | output foliage card height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output foliage card PNG file (required) |
| `-season palette` | `summer` | seasonal color palette (summer, spring, autumn, winter, alien) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `branch` | foliage card type (branch, fern, grass-tuft, palm, ivy) |
| `-width width` | `512` | output foliage card width in pixels (64..4096) |

## kiln texfire

Synthesize procedural flame tongue, fireball, plasma thruster, and cel-shaded wisp VFX sprites.

```sh
kiln texfire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write density to alpha channel (false outputs additive RGB on opaque black) |
| `-height height` | `256` | output sprite height in pixels (32..4096) |
| `-intensity multiplier` | `1` | brightness and core temperature multiplier (0.2..3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `flame` | fire VFX sprite mode (flame, fireball, thruster, wisp) |
| `-o file` |  | output fire VFX sprite PNG file (required) |
| `-palette palette` | `fire` | temperature color palette (fire, plasma, fel, soul) |
| `-phase phase` |  | periodic rising turbulence phase in \[0, 1) for seamless looping flipbooks |
| `-seed seed` | `1` | deterministic RNG seed for turbulence synthesis |
| `-turbulence distortion` | `0.6` | turbulent upward fBm curl distortion (0..2) |
| `-width width` | `256` | output sprite width in pixels (32..4096) |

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

## kiln texcarpet

Synthesize seamless procedural hotel corridor carpet, Persian rug, tatami mat, plush shag, and ceremonial runner PBR textures.

```sh
kiln texcarpet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale pile/weave heightmap instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output carpet texture PNG file (required) |
| `-pattern pattern` | `hotel` | carpet or mat pattern (hotel, persian, tatami, shag, runner) |
| `-pile amplitude` | `0.35` | tufted yarn and pile micro-texture amplitude (0..1) |
| `-preset preset` | `crimson-gold` | color palette preset (crimson-gold, overlook-orange, royal-navy, tatami-straw, emerald-velvet, charcoal-office) |
| `-scale count` | `4` | integer motif repeat count across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear wear` | `0.1` | traffic-path fading and pile compression wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texlightning

Synthesize procedural lightning bolt, forked electric arc, Tesla orb, and storm web VFX sprites.

```sh
kiln texlightning [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write intensity to alpha channel (false outputs additive RGB on opaque black) |
| `-bolts bolts` | `2` | number of main discharge bolts (1..16) |
| `-branches branches` | `6` | number of forked secondary branches (0..48) |
| `-color #RRGGBB` | `#38BDF8` | corona glow #RRGGBB hex color |
| `-glow radius` | `14` | exponential outer corona glow radius in pixels (1..64) |
| `-height height` | `512` | output sprite height in pixels (64..4096) |
| `-jaggedness amplitude` | `0.35` | midpoint-displacement zigzag amplitude (0.05..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bolt` | lightning VFX mode (bolt, arc, orb, web) |
| `-o file` |  | output lightning VFX sprite PNG file (required) |
| `-seed seed` | `1` | deterministic RNG seed for arc displacement |
| `-thickness width` | `2.5` | core white filament width in pixels (0.8..16) |
| `-width width` | `512` | output sprite width in pixels (64..4096) |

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

## kiln texsmoke

Synthesize volumetric smoke puff, exhaust plume, dust cloud, and explosion VFX sprites.

```sh
kiln texsmoke [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | peak smoke opacity density (0.1..1) |
| `-height height` | `256` | output sprite height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light #RRGGBB` | `#E2E8F0` | lit highlight smoke tint #RRGGBB hex color |
| `-mode mode` | `puff` | volumetric smoke mode (puff, plume, dust, explosion) |
| `-o file` |  | output volumetric smoke sprite PNG file (required) |
| `-phase phase` |  | periodic swirling turbulence phase in \[0, 1) (0.0 and 1.0 match bit-for-bit) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-shadow #RRGGBB` | `#334155` | shadowed underside smoke tint #RRGGBB hex color |
| `-softness softness` | `0.4` | outer edge feather softness (0.05..1) |
| `-turbulence turbulence` | `0.6` | curl/fBm billow turbulence distortion (0..2) |
| `-width width` | `256` | output sprite width in pixels (32..4096) |

## kiln texstone

Synthesize seamless procedural cliff rock, sedimentary canyon wall, columnar basalt, and limestone cave PBR textures.

```sh
kiln texstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cliff` | geological rock mode (cliff, canyon, basalt, cave) |
| `-moss coverage` |  | upper-ledge moss and lichen coverage (0..1; mossy-cliff defaults to 0.45 when unset) |
| `-o file` |  | output stone texture PNG file (required) |
| `-preset preset` | `alpine-granite` | natural stone color preset (alpine-granite, red-canyon, obsidian-basalt, mossy-cliff, limestone-cave, desert-ochre) |
| `-scale frequency` | `6` | integer periodic rock/stratum frequency (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness sharpness` | `0.65` | rock facet and fracture ridge sharpness (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texslime

Synthesize seamless tileable toxic acid slime, bubbling swamp ooze, alien bio-membrane, and ectoplasm textures.

```sh
kiln texslime [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bubbles density` | `0.6` | bubble and blister density and dome prominence (0..1) |
| `-emissive` |  | output pure glowing neon-core emissive mask on black |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale heightmap (domed bubbles and veins bright, troughs dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bubbles` | slime synthesis mode (bubbles, veins, swamp, ectoplasm) |
| `-o file` |  | output slime texture PNG file (required) |
| `-phase phase` |  | periodic bubbling and pulsing animation phase in \[0, 1) (0.0 and 1.0 match bit-for-bit) |
| `-preset preset` | `toxic-green` | color palette preset (toxic-green, alien-purple, swamp-murk, ecto-cyan, amber-ichor) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texroof

Synthesize seamless procedural terracotta, slate, thatch, and standing-seam metal roof PBR textures.

```sh
kiln texroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `8` | tile or panel columns across X (2..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `terracotta` | roofing geometry mode (terracotta, slate, thatch, standing-seam) |
| `-moss coverage` |  | mossy lichen seam coverage (0..1) |
| `-o file` |  | output roof texture PNG file (required) |
| `-preset preset` | `tuscan-clay` | material color preset (tuscan-clay, english-slate, cottage-thatch, copper-patina, charcoal-zinc, japanese-kawara) |
| `-rows rows` | `8` | tile or eaves rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear wear` | `0.2` | per-tile tonal aging, soot, and edge chipping wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texgem

Synthesize seamless tileable procedural faceted crystal gem, geode quartz cluster, iridescent opal, and glowing mana crystal PBR/height textures.

```sh
kiln texgem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-edge-glow accent` | `0.35` | bright crystal ridge and bevel edge accent (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of albedo RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `faceted` | crystal synthesis mode (faceted, geode, opal, mana) |
| `-o file` |  | output crystal gem texture PNG file (required) |
| `-preset preset` | `amethyst` | gemstone palette preset (amethyst, ruby, emerald, sapphire, citrine, obsidian-prism) |
| `-scale frequency` | `8` | integer periodic crystal facet frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sparkle intensity` | `0.4` | specular facet highlight glint intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texpaper

Synthesize seamless tileable procedural aged parchment, corrugated cardboard, crumpled paper, Japanese washi, and vintage ledger PBR/height textures.

```sh
kiln texpaper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aging intensity` | `0.35` | foxing spots, stain blotches, and yellowing wear intensity (0..1) |
| `-fibers density` | `0.3` | visible paper fiber strand density (0..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/bump map (creases, flutes, and fibers crisp and measurable) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `parchment` | paper synthesis mode (parchment, cardboard, crumpled, washi, ledger) |
| `-o file` |  | output paper texture PNG file (required) |
| `-preset preset` | `antique` | paper color preset (antique, kraft-brown, ivory-vellum, charred-scroll, blueprint-paper, rice-white) |
| `-scale frequency` | `6` | integer periodic crease, flute, or fiber frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (32..4096) |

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

## kiln texpanel

Synthesize seamless procedural sci-fi hull plating, greeble bulkhead, and trim-sheet armor PBR, height, and emissive textures.

```sh
kiln texpanel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.06` | seam groove and panel bevel width (0.01..0.2) |
| `-emissive` |  | output pure glowing LED emissive mask on black |
| `-grid count` | `4` | base periodic tile subdivision count (2..16) |
| `-height height` | `512` | output texture height in pixels (64..4096) |
| `-heightmap` |  | output grayscale height/bump map (raised beveled plates and bolts bright, seams and vents dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include small emissive status LED strips and indicator dots on selected panels |
| `-mode mode` | `hull` | panel synthesis mode (hull, bulkhead, greeble, trim) |
| `-o file` |  | output panel texture PNG file (required) |
| `-preset preset` | `titanium` | sci-fi armor color preset (titanium, orbital-white, military-olive, cyber-dark, rust-freighter) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear amount` | `0.2` | edge scuffing and seam grime amount (0..1) |
| `-width width` | `512` | output texture width in pixels (64..4096) |

## kiln texglass

Synthesize seamless tileable raindrop-streaked window glass, frosted privacy glass, fluted reeded glass, and shattered tempered glass PBR/normal/height textures.

```sh
kiln texglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.6` | droplet, frost, or crack density (0.1..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/roughness map instead of tinted glass albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `raindrops` | glass synthesis mode (raindrops, frosted, fluted, shattered) |
| `-normal-map` |  | output tangent-space RGB refraction normal map instead of tinted glass albedo |
| `-o file` |  | output glass texture PNG file (required) |
| `-phase phase` |  | periodic downward rain-scroll phase in \[0, 1) where 0 and 1 match identically |
| `-scale frequency` | `12` | integer periodic droplet, flute, or cell frequency (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-tint #RRGGBB` | `#BAE6FD` | glass #RRGGBB hex tint color |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texskin

Synthesize seamless procedural character skin pores, reptilian hide, undead decay, and alien chitin PBR textures.

```sh
kiln texskin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blemishes blemishes` | `0.25` | freckles, mottling, and vein/scar pigmentation blemishes (0..1) |
| `-depth depth` | `0.5` | pore and crease bump relief depth (0.05..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale micro-pore/bump heightmap instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pores` | skin surface mode (pores, reptile, undead, chitin) |
| `-o file` |  | output skin texture PNG file (required) |
| `-preset preset` | `warm-fair` | color palette preset (warm-fair, olive-tan, deep-umber, orc-green, undead-ash, alien-crimson) |
| `-scale scale` | `16` | periodic pore or scale repeat scale across the tile (4..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texfur

Synthesize seamless tileable procedural animal fur strands, wolf/bear pelts, tiger stripes, leopard rosettes, and curly sheep wool PBR/height textures.

```sh
kiln texfur [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | fur strand thickness and layering density (0.1..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale fur-strand height/bump map (overlapping hair tips bright, undercoat dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pelt` | fur or wool synthesis mode (pelt, tiger, leopard, wool) |
| `-o file` |  | output fur texture PNG file (required) |
| `-preset preset` | `timber-wolf` | coat color palette preset (timber-wolf, grizzly-brown, arctic-white, bengal-orange, savanna-gold, cream-wool) |
| `-scale frequency` | `8` | integer periodic clump/pattern frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wave waviness` | `0.35` | natural strand curl and waviness (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texneon

Synthesize procedural cyberpunk neon tube signboard, synthwave sunset/grid, glowing arrow, equalizer bar, and emblem emissive textures.

```sh
kiln texneon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow radius` | `18` | outer neon bloom spread radius in pixels (2..64) |
| `-height height` | `512` | output texture height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `frame` | neon sign mode (frame, arrow, synthwave, bars, emblem) |
| `-o file` |  | output neon texture PNG file (required) |
| `-palette palette` | `cyber-pink` | dual-color neon palette (cyber-pink, outrun, toxic-lime, amber-noir, ice-blue) |
| `-primary #RRGGBB` |  | optional primary neon #RRGGBB hex color override |
| `-scanlines strength` |  | holographic scanline modulation strength (0..1) |
| `-secondary #RRGGBB` |  | optional secondary neon #RRGGBB hex color override |
| `-seed seed` | `1` | deterministic integer seed for tube flicker and segment accents |
| `-transparent` |  | render on a transparent alpha background for overlay decals |
| `-tube-width pixels` | `4` | neon glass tube core width in pixels (1..24) |
| `-width width` | `512` | output texture width in pixels (64..4096) |

## kiln texgold

Synthesize seamless procedural hammered gold, ornate filigree, coin hoard, and Damascus forged steel PBR and heightmap textures.

```sh
kiln texgold [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale relief heightmap instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `hammered` | precious-metal synthesis mode (hammered, filigree, coins, damascus) |
| `-o file` |  | output gold texture PNG file (required) |
| `-preset preset` | `royal-gold` | metal alloy color preset (royal-gold, antique-bronze, rose-gold, sterling-silver, damascus-steel, eldorado-jade) |
| `-scale scale` | `8` | integer periodic motif scale across the texture (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-tarnish amount` | `0.2` | antique oxidation and recess tarnish amount (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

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
| `-normal-angle float` | `30` | normal angle tolerance in degrees \[0, 180\] when -respect-normals is enabled |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` |  | recompute smooth vertex normals after welding |
| `-respect-normals` |  | only weld vertices whose normals are within -normal-angle degrees |
| `-respect-uvs` | `true` | only weld vertices whose TEXCOORD\_0 coordinates match within -uv-threshold |
| `-uv-threshold float` | `0.0001` | 2D UV distance tolerance when -respect-uvs is enabled (>= 0) |

## kiln texmud

Synthesize seamless tileable wet swamp mud, tire-rut dirt road, forest humus soil, and rain-puddled clay PBR albedo, height, and roughness textures.

```sh
kiln texmud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/bump map (puddle basins flat-dark, mud ridges bright) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `wet-mud` | mud terrain synthesis mode (wet-mud, tire-ruts, forest-soil, red-clay) |
| `-o file` |  | output mud texture PNG file (required) |
| `-pebbles density` | `0.25` | embedded stone and grit density (0..1) |
| `-preset preset` | `peat-brown` | soil color preset (peat-brown, trench-dark, red-laterite, marsh-olive, pale-silt) |
| `-roughness-map` |  | output grayscale PBR roughness map (water puddles smooth/dark, dry soil rough/bright) |
| `-scale frequency` | `6` | integer periodic lump or rut frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wetness level` | `0.45` | water puddle flood level (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln texnormalblend

Blend base and detail tangent-space normal maps (RNM, Whiteout, UDN, Linear).

```sh
kiln texnormalblend [flags] <base.png> <detail.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-strength strength` | `1` | base normal XY slope strength (0..4) |
| `-detail-strength strength` | `1` | detail normal XY slope strength (0..4) |
| `-detail-tile tiling` | `1` | detail UV tiling factor (>0) |
| `-flip-base-y` |  | invert base normal green channel (OpenGL \<-> DirectX) |
| `-flip-detail-y` |  | invert detail normal green channel (OpenGL \<-> DirectX) |
| `-flip-out-y` |  | invert output normal green channel (OpenGL \<-> DirectX) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask file` |  | optional grayscale mask PNG file (0=base only, 1=full detail) |
| `-method method` | `rnm` | blend method (rnm, whiteout, udn or linear) |
| `-o file` |  | output normal map PNG file (required) |

## kiln texormpack

Pack or unpack PBR channel maps in glTF/Unreal ORM, MRA or Unity Mask layouts.

```sh
kiln texormpack [flags] [packed.png]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ao file` |  | ambient occlusion input PNG/JPEG file (for -mode pack) |
| `-ao-val [0..1]` | `1` | constant AO value in \[0..1\] when -ao is omitted |
| `-height file` |  | height, detail or alpha input PNG/JPEG file (for -mode pack) |
| `-height-px height` |  | explicit output height in pixels for -mode pack (0 = largest input or 256) |
| `-height-val [0..1]` | `1` | constant height/alpha value in \[0..1\] when -height is omitted |
| `-invert-roughness` |  | invert roughness \<-> smoothness on the fly |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `orm` | channel layout (orm, mra or unity-mask) |
| `-metallic file` |  | metallic input PNG/JPEG file (for -mode pack) |
| `-metallic-val [0..1]` |  | constant metallic value in \[0..1\] when -metallic is omitted |
| `-mode mode` | `pack` | operation mode (pack or unpack) |
| `-o file` |  | output packed PNG file (required for -mode pack) |
| `-out-dir directory` |  | output directory for unpacked grayscale PNGs (required for -mode unpack) |
| `-roughness file` |  | roughness input PNG/JPEG file (for -mode pack) |
| `-roughness-val [0..1]` | `0.5` | constant roughness value in \[0..1\] when -roughness is omitted |
| `-width width` |  | explicit output width in pixels for -mode pack (0 = largest input or 256) |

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
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-error error` |  | maximum quadric error threshold (>= 0; stops early when exceeded) |
| `-o file` |  | output GLB file (required) |
| `-preserve-borders` | `true` | lock open boundary edges so terrain tiles and skirts keep crisp perimeters |
| `-ratio float` | `0.5` | target fraction of original triangles to retain in \[0.01..1.0\] |
| `-recompute-normals` | `true` | recompute smooth weighted vertex normals after decimation |
| `-target-tris count` |  | explicit target triangle count (>= 0; overrides -ratio when > 0) |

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

## kiln texheight2normal

Convert a grayscale heightmap into a tangent-space normal map.

```sh
kiln texheight2normal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur sigma` |  | optional Gaussian pre-smoothing sigma in pixels (>= 0) |
| `-channel channel` | `luma` | height source channel: luma, r, g, b, or a |
| `-filter filter` | `sobel` | gradient filter: sobel, scharr, prewitt, or central |
| `-flip-y` |  | flip green channel from OpenGL (+Y up) to DirectX (-Y down) |
| `-in file` |  | input heightmap file (PNG or JPEG, required) |
| `-invert` |  | invert height values before differentiating |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG normal map file (required) |
| `-strength multiplier` | `2` | slope multiplier before normalization (> 0) |
| `-wrap` | `true` | wrap border sampling seamlessly for tileable heightmaps (clamp when false) |

## kiln texslice

Slice a sprite sheet or flipbook grid into numbered PNG frames.

```sh
kiln texslice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `4` | grid columns (>=1) |
| `-in file` |  | input sprite sheet image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-margin pixels` |  | outer margin in pixels on all four sides (>=0) |
| `-max-frames frames` |  | maximum frames to write (0 = all cols\*rows cells) |
| `-order order` | `row-major` | grid traversal order: row-major or col-major |
| `-out-dir directory` |  | output directory for numbered PNG frames (required) |
| `-prefix prefix` | `frame_` | output filename prefix (\<prefix>000.png, ...) |
| `-rows rows` | `4` | grid rows (>=1) |
| `-skip-empty` |  | skip frames where every pixel has alpha == 0 |
| `-spacing pixels` |  | gap in pixels between adjacent cells (>=0) |
| `-trim` |  | trim transparent border (alpha == 0) per frame |

## kiln texchannel

Swizzle, invert, extract luminance from, or remap RGBA texture channels with expressions and constants.

```sh
kiln texchannel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a expr` |  | output A channel expr (default "a") |
| `-b expr` |  | output B channel expr (default "b") |
| `-g expr` |  | output G channel expr (default "g") |
| `-in file` |  | input PNG or JPEG file (required) |
| `-invert channels` |  | output channels from r,g,b,a to invert after mapping (e.g. g, rgb, rgba) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-r expr` |  | output R channel expr (default "r": r, g, b, a, luma, avg, min, max, constant in \[0,1\], or 1-/! prefix) |
| `-swizzle swizzle` |  | 4-character channel swizzle from r,g,b,a,0,1 (e.g. bgra, rrr1, grb1) overriding unset -r/-g/-b/-a |

## kiln texnormal2height

Reconstruct a grayscale height or displacement map from a tangent-space normal map via multi-scale Poisson integration.

```sh
kiln texnormal2height [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-y` |  | invert normal green channel for DirectX (-Y) normal maps |
| `-in file` |  | input tangent-space normal map PNG or JPEG file (required) |
| `-invert` |  | invert final grayscale heightmap |
| `-iterations iterations` | `64` | Gauss-Seidel relaxation iterations per pyramid level (1..1024) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normalize` | `true` | stretch reconstructed height to \[0, 1\] (false centers around 0.5 scaled by -scale) |
| `-out file` |  | output grayscale heightmap PNG or JPEG file (required) |
| `-scale multiplier` | `1` | height scale multiplier (>0) before clamping to \[0, 1\] |
| `-wrap` | `true` | use seamless toroidal boundary conditions |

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

## kiln texpad

Dilate UV island border colors into empty texture gutters with iterative dilation or Voronoi bleed.

```sh
kiln texpad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold threshold` |  | alpha threshold in \[0..254\]: pixels with alpha > threshold are UV island foreground |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `dilate` | padding mode: dilate (iterative 8-neighbor RGB average) or voronoi (nearest valid pixel) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-pixels pixels` | `16` | dilation margin in pixels (>=0; 0 fills the entire empty gutter) |
| `-preserve-alpha` |  | keep original gutter alpha while writing bled RGB (false sets padded pixels to A=255) |
| `-wrap` |  | wrap padding toroidally across opposite image borders |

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

## kiln texcurvature

Derive convex edge-wear and concave cavity curvature masks from a tangent-space normal map.

```sh
kiln texcurvature [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur radius` |  | optional Gaussian post-smoothing radius in pixels (>=0) |
| `-flip-y` |  | flip normal map green channel for DirectX (-Y) normal maps |
| `-in file` |  | input tangent-space normal map file (required) |
| `-invert` |  | invert output mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `both` | curvature output mode: both (0.5 flat), convex (edge wear), or concave (cavity) |
| `-multi-scale` |  | combine dyadic sample scales (1, 2, 4, ...) up to -radius |
| `-out file` |  | output 8-bit grayscale RGBA PNG file (required) |
| `-radius radius` | `1` | sample step radius in pixels (1..16) |
| `-strength strength` | `1` | curvature contrast strength multiplier (>0) |
| `-wrap` | `true` | enable seamless toroidal border sampling |

## kiln meshbridge

Bridge open boundary edge loops with smooth multi-segment rings.

```sh
kiln meshbridge [flags] <input.glb>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-all-pairs` |  | greedily bridge all mutually closest open boundary loop pairs instead of only the closest pair |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-recompute-normals` | `true` | recompute smooth area-weighted normals on the bridged geometry |
| `-segments segments` | `1` | number of longitudinal bridge segments in \[1, 64\] |
| `-smooth smooth` |  | cubic Hermite / bulge profile smooth factor in \[-1, 1\] (> 0 curves outward, \< 0 pinches inward) |
| `-twist twist` |  | integer vertex twist offset around Loop B |

## kiln texseamless

Convert a texture into a seamlessly tileable game texture using half-offset cross-blend, mirror symmetry, or border feathering.

```sh
kiln texseamless [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-double-size` |  | output a 2W x 2H 4-quadrant mirror tile when -mode mirror is selected |
| `-feather fraction` | `0.25` | blend or border feather width as a fraction of texture size in (0, 0.5\] |
| `-high-pass float` |  | low-frequency lighting equalization (>= 0; 0 disables, 0..1 sets blend strength with auto radius, >1 sets blur radius in pixels) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `blend` | tiling synthesis mode: blend (half-offset cosine cross-blend), mirror (2x2 mirror fold), or edge (border feather) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-sharpness sharpness` | `1` | mask transition curve sharpness (> 0) |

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

## kiln texmip

Generate mipmap chains and preview strips with sRGB-linear filtering, normal renormalization, and alpha-cutout preservation.

```sh
kiln texmip [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-cutout threshold` |  | preserve alpha-test coverage fraction at this threshold in \[0, 1\] (0 disables) |
| `-filter filter` | `box` | downsampling filter: box, bilinear, or lanczos |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-levels levels` |  | maximum number of mip levels to generate (0 = full chain) |
| `-min-size pixels` | `1` | stop once both width and height are \<= pixels (>= 1) |
| `-normal-map` |  | treat input as tangent-space normal map and renormalize each mip pixel to unit length |
| `-out-dir directory` |  | output directory for generated mipmap PNG levels (required) |
| `-prefix prefix` | `mip_` | filename prefix for output levels (\<prefix>0.png, \<prefix>1.png, ...) |
| `-srgb` | `true` | convert RGB from sRGB to linear light before downsampling and back to sRGB (ignored with -normal-map) |
| `-strip file` |  | optional output PNG file packing all mip levels side-by-side horizontally |
| `-wrap` | `true` | wrap coordinates toroidally at texture borders for tileable textures |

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

## kiln texroughness

Synthesize a physically bounded PBR roughness or Unity smoothness map from an albedo or height texture.

```sh
kiln texroughness [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast multiplier` | `1` | roughness contrast multiplier around 0.5 (>0) |
| `-in file` |  | input albedo or height texture file (required) |
| `-invert-luma` | `true` | invert luminance so dark crevices are rougher than bright ridges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max bound` | `0.85` | maximum roughness bound in \[0, 1\] (overrides preset when set) |
| `-min bound` | `0.15` | minimum roughness bound in \[0, 1\] (overrides preset when set) |
| `-out file` |  | output grayscale RGBA PNG or JPEG file (required) |
| `-preset preset` | `custom` | material roughness preset (custom, metal, stone, wood, plastic, fabric, wet) |
| `-radius radius` | `2` | local micro-variance neighborhood radius in pixels (1..16) |
| `-smoothness` |  | output Unity-style smoothness map (1 - roughness) |
| `-variance weight` | `0.3` | local micro-variance blend weight in \[0, 1\] (overrides preset when set) |
| `-wrap` | `true` | wrap neighborhood sampling toroidally for tileable textures |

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

## kiln texunpack

Unpack a packed ORM, Unity MaskMap, MRA, or RGBA texture into individual grayscale PNG channel maps.

```sh
kiln texunpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels filter` |  | optional channel subset filter from r, g, b, a (e.g. rgb or rg) |
| `-in file` |  | input packed RGBA PNG or JPEG file (required) |
| `-invert invert` |  | optional channels to invert as 255-v (e.g. a for Unity smoothness to roughness) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for unpacked grayscale PNG files (required) |
| `-prefix prefix` |  | output filename prefix (defaults to input filename stem) |
| `-preset preset` | `rgba` | channel naming preset: rgba, orm (ao/roughness/metallic), maskmap (metallic/ao/detail/smoothness), or mra (metallic/roughness/ao) |
| `-skip-opaque-alpha` | `true` | skip writing alpha PNG when all pixels have A=255 (unless a is in -channels or -preset is maskmap) |

## kiln texemissive

Extract a PBR emissive map and optional Gaussian glow halo from an albedo texture using luminance, chroma, or color keying.

```sh
kiln texemissive [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` | `#00ffff` | target key #RRGGBB hex color for color mode |
| `-glow-radius radius` |  | optional separable Gaussian halo radius in pixels (>= 0) |
| `-glow-strength strength` | `0.5` | additive Gaussian glow strength (>= 0) |
| `-in file` |  | input albedo image file (required) |
| `-intensity multiplier` | `1` | emissive gain multiplier (> 0) applied before clamping to \[0, 1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-sat threshold` | `0.4` | minimum HSV saturation threshold in \[0, 1\] for chroma mode |
| `-mode mode` | `luma` | extraction mode (luma, chroma or color) |
| `-out file` |  | output opaque RGBA PNG emissive map file (required) |
| `-softness width` | `0.1` | smooth knee feather width in \[0, 1\] |
| `-threshold threshold` | `0.75` | Rec.709 luminance threshold in \[0, 1\] for luma and chroma modes |
| `-tint #RRGGBB` |  | optional #RRGGBB hex tint multiplied onto extracted emissive pixels |
| `-tolerance tolerance` | `0.25` | Euclidean RGB distance tolerance in (0, 1.74\] for color mode |
| `-wrap` | `true` | wrap glow blur seamlessly across image borders for tileable textures |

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

## kiln texflowmap

Synthesize RG-encoded 2D UV flowmaps (curl, swirl, radial, river, waves) for water, lava, and VFX shaders.

```sh
kiln texflowmap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | flow direction degrees for river mode |
| `-encode-speed` | `true` | encode normalized flow speed in blue channel (false writes 128) |
| `-flip-y` |  | negate green-channel Y velocity for DirectX/Unreal UV convention |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `curl` | flow pattern mode (curl, swirl, radial, river, waves) |
| `-octaves octaves` | `3` | periodic FBM octaves (1..8) |
| `-out file` |  | output flowmap PNG file (required) |
| `-scale scale` | `4` | noise/wave frequency scale (> 0, rounded to integer periods) |
| `-seed seed` | `1` | deterministic integer seed |
| `-strength strength` | `1` | flow velocity strength (-4..4, non-zero) |
| `-turbulence amount` | `0.35` | periodic curl turbulence amount for river mode (0..1) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln texquantize

Quantize a sprite or texture to an N-color median-cut, retro preset, or custom palette with optional dithering.

```sh
kiln texquantize [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` | `128` | minimum alpha value included in quantization and binary cutout (0..255) |
| `-binary-alpha` |  | snap output alpha to 0 or 255 at -alpha-threshold instead of preserving alpha |
| `-colors count` | `16` | target palette color count for median-cut or grayscale (2..256) |
| `-dither mode` | `none` | dithering mode: none, bayer4, or floyd |
| `-dither-strength strength` | `0.5` | dithering strength (0..1) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-palette colors` |  | comma-separated #RRGGBB hex colors when -preset custom |
| `-preset preset` | `median-cut` | palette preset: median-cut, gameboy, pico8, cga, grayscale, or custom |

## kiln textrim

Auto-crop transparent or solid-color margins from sprites and UI icons with padding, canvas snapping, and pivot reporting.

```sh
kiln textrim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold value` |  | alpha cutoff value in \[0, 254\] for alpha mode; pixels with alpha \<= threshold are trimmed |
| `-bg-color color` |  | background hex color (#RRGGBB or #RGB) for color mode; defaults to top-left pixel when empty |
| `-even` |  | round output width and height up to even numbers |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `alpha` | trim mode: alpha or color |
| `-out file` |  | output PNG file (required) |
| `-padding pixels` |  | uniform transparent border in pixels (>= 0) around the trimmed sprite |
| `-pot` |  | round output width and height up to the next power of two, centered |
| `-square` |  | expand trimmed canvas symmetrically to max(w, h) x max(w, h), centered |
| `-tolerance tolerance` |  | per-channel RGB tolerance in \[0, 255\] for color mode |

## kiln texflip

Flip, transpose, or rotate textures by 90-degree increments with tangent-space normal map vector correction.

```sh
kiln texflip [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-directx` |  | interpret normal map green channel using DirectX (-Y) convention instead of OpenGL (+Y) |
| `-horizontal` |  | mirror horizontally (left-right) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map` |  | transform tangent-space normal (nx, ny) vectors consistently with the spatial operation |
| `-out file` |  | output PNG file (required) |
| `-rotate degrees` |  | clockwise rotation degrees (0, 90, 180 or 270; negative multiples of 90 accepted) |
| `-swap-normal-y` |  | invert green channel (G = 255 - G) to convert OpenGL \<-> DirectX normal maps |
| `-transpose` |  | swap X and Y axes (WxH -> HxW) |
| `-vertical` |  | mirror vertically (top-bottom) |

## kiln texshadow

Generate drop shadows, outer glows and sticker outlines behind transparent 2D sprites and UI icons.

```sh
kiln texshadow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blur pixels` | `4` | separable Gaussian blur sigma in pixels (>= 0) |
| `-color color` | `#000000` | shadow or glow RGB hex color (#RRGGBB) |
| `-expand` |  | expand output canvas automatically so shadows are never clipped |
| `-in file` |  | input transparent PNG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-offset-x pixels` | `4` | shadow horizontal displacement in pixels (0 for centered outer glow) |
| `-offset-y pixels` | `4` | shadow vertical displacement in pixels (0 for centered outer glow) |
| `-opacity [0..1]` | `0.65` | shadow opacity multiplier in \[0..1\] |
| `-out file` |  | output PNG file (required) |
| `-shadow-only` |  | output only the shadow layer without compositing the sprite on top |
| `-spread pixels` |  | circular alpha dilation radius in pixels applied before blurring (>= 0) |

## kiln texgrime

Synthesize procedural dirt, vertical drip streaks, ground splash, splatter, and soot grime masks or composite them onto an albedo texture.

```sh
kiln texgrime [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.5` | grime coverage and intensity amount (0..1) |
| `-color #RRGGBB` | `#3a3228` | grime tint #RRGGBB hex color when compositing onto -in |
| `-height height` | `256` | output mask height in pixels when -in is not given (1..4096) |
| `-in file` |  | optional base albedo PNG or JPEG file to composite grime onto |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask-only` |  | output grayscale grime mask even when -in is provided |
| `-out file` |  | output grime mask or composited PNG file (required) |
| `-scale scale` | `6` | procedural pattern frequency scale (>0) |
| `-seed seed` | `1` | deterministic noise seed |
| `-streak-length factor` | `0.7` | vertical drip elongation factor for streaks style (0..1) |
| `-style style` | `streaks` | grime weathering style (streaks, ground, splatter or soot) |
| `-width width` | `256` | output mask width in pixels when -in is not given (1..4096) |

## kiln texwear

Synthesize procedural or curvature-driven PBR edge-wear, paint-chipping, scuff, and scratch masks.

```sh
kiln texwear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.45` | overall wear coverage amount (0..1) |
| `-contrast contrast` | `0.75` | edge sharpness contrast (0=soft, 1=razor-sharp chips) |
| `-height height` | `256` | output height in pixels when -in is omitted |
| `-in file` |  | optional input curvature, AO, or height mask file |
| `-invert` |  | invert the output wear mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output grayscale wear mask PNG file (required) |
| `-scale scale` | `6` | grunge and chip feature frequency scale (>0) |
| `-scratches float` | `0.25` | additive micro-scratch overlay weight (0..1) |
| `-seed seed` | `1` | deterministic noise seed |
| `-style style` | `chips` | wear style (chips, scuffs, scratches, or rust-edge) |
| `-width width` | `256` | output width in pixels when -in is omitted |

## kiln texdetail

Extract high-pass albedo and normal micro-detail maps, low-pass macro bases, or detail-enhanced textures.

```sh
kiln texdetail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grayscale` |  | convert extracted detail output to grayscale luminance |
| `-in file` |  | input texture image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `overlay` | extraction mode: overlay, enhance, lowpass, or normal |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-radius radius` | `4` | Gaussian low-pass blur radius in pixels (>0) |
| `-strength strength` | `1` | high-pass detail residual strength multiplier (>0) |
| `-wrap` | `true` | wrap border sampling toroidally for seamless tiling |

## kiln texrotate

Rotate a texture by an arbitrary angle with filtering, seamless wrap or expanded canvas, and normal vector rotation.

```sh
kiln texrotate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | clockwise rotation degrees |
| `-border border` | `transparent` | out-of-bounds border mode (transparent, clamp or wrap) |
| `-directx` |  | use DirectX (+Y down) green channel convention with -normal-map |
| `-expand` |  | expand output canvas to the rotated bounding box |
| `-filter filter` | `bilinear` | resampling filter (nearest, bilinear or bicubic) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-map` |  | rotate tangent-space normal XY vectors and renormalize |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-pivot-x pivot` | `0.5` | normalized horizontal rotation pivot in \[0..1\] |
| `-pivot-y pivot` | `0.5` | normalized vertical rotation pivot in \[0..1\] |

## kiln texsplatmap

Generate a normalized 4-layer RGBA terrain splatmap (sand, grass, rock slope, snow) from a grayscale heightmap.

```sh
kiln texsplatmap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blend width` | `0.08` | smoothstep transition band width in \`(0..0.5\]\` |
| `-height-scale scale` | `16` | Sobel gradient height scale factor (> 0) |
| `-in file` |  | input grayscale heightmap PNG/JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amount` | `0.05` | organic boundary noise breakup amount in \`\[0..0.5\]\` |
| `-out file` |  | output 8-bit RGBA PNG splatmap file (required) |
| `-rock-slope [0..1]` | `0.38` | minimum normalized slope for cliff/rock B layer in \[0..1\] |
| `-sand-max [0..1]` | `0.25` | maximum normalized elevation for lowland/sand R layer in \[0..1\] |
| `-seed seed` | `1` | deterministic noise seed |
| `-snow-min [0..1]` | `0.78` | minimum normalized elevation for highland/snow A layer in \[0..1\] |
| `-wrap` |  | wrap Sobel neighborhood across tile borders for seamless heightmaps |

## kiln texcolorgrade

Color-grade textures with ASC-CDL lift/gamma/gain, exposure, white balance, contrast, saturation, vibrance and look presets.

```sh
kiln texcolorgrade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contrast multiplier` | `1` | contrast multiplier pivoted around 0.5 (0..4) |
| `-exposure stops` |  | exposure shift in stops (-5..5) |
| `-gain r,g,b` | `1,1,1` | ASC-CDL highlight gain r,g,b (>=0 per channel) |
| `-gamma r,g,b` | `1,1,1` | ASC-CDL midtone gamma r,g,b (>0 per channel) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift r,g,b` | `0,0,0` | ASC-CDL shadow lift r,g,b (-1..1 per channel) |
| `-out file` |  | output PNG or JPEG file (required) |
| `-preset preset` | `none` | look preset (none, cinematic, warm, cold, noir, vintage or cyberpunk) |
| `-saturation multiplier` | `1` | saturation multiplier (0..4) |
| `-temperature shift` |  | white-balance temperature shift (-1 cool blue .. +1 warm amber) |
| `-tint shift` |  | white-balance tint shift (-1 green .. +1 magenta) |
| `-vibrance boost` |  | vibrance boost (-1..1; boosts muted colors more than vivid colors) |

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

## kiln texmatcap

Synthesize spherical MatCap shader textures with studio lighting, Fresnel rim, and border extension.

```sh
kiln texmatcap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional #RRGGBB base color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key-azimuth degrees` | `-35` | key light horizontal degrees |
| `-key-elevation degrees` | `45` | key light vertical degrees |
| `-metallic factor` | `-1` | metallic reflection factor (0..1, -1 uses preset default) |
| `-out file` |  | output MatCap texture PNG file (required) |
| `-preset preset` | `clay` | MatCap shading preset (clay, chrome, gold, toon, jade, pearl, normal) |
| `-rim-color #RRGGBB` |  | optional #RRGGBB Fresnel rim color override |
| `-rim-strength strength` | `-1` | Fresnel rim light strength (0..2, -1 uses preset default) |
| `-roughness roughness` | `-1` | specular surface roughness (0.02..1, -1 uses preset default) |
| `-size size` | `256` | square texture size in pixels (32..2048) |
| `-toon-steps bands` |  | cel-shading quantization bands (0 = preset default/smooth, 2..8 = quantized) |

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

## kiln texnormalfix

Repair, renormalize, scale strength, flip OpenGL/DirectX axes, reconstruct BC5 Z, and unpack DXT5nm normal maps.

```sh
kiln texnormalfix [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clamp-z value` | `0.01` | minimum Z value in \[0, 1\] before renormalization |
| `-flip-x` |  | negate normal X (red) channel |
| `-flip-y` |  | negate normal Y (green) channel for OpenGL/DirectX conversion |
| `-in file` |  | input tangent-space normal map PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output repaired normal map PNG or JPEG file (required) |
| `-reconstruct-z` |  | reconstruct blue Z channel from RG via sqrt(max(0, 1 - x^2 - y^2)) for BC5/ATI2 maps |
| `-renormalize` | `true` | normalize (nx, ny, nz) to unit length |
| `-strength multiplier` | `1` | normal slope multiplier (>=0; 0 flattens to neutral 128,128,255) |
| `-unpack-dxt5nm` |  | unpack DXT5nm AG->RG swizzled normal map and reconstruct Z |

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

## kiln texpremul

Convert textures between straight and premultiplied alpha, bleed RGB into transparent pixels, or flatten onto a solid matte.

```sh
kiln texpremul [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` | `#000000` | matte background #RRGGBB color for flatten mode |
| `-bleed iterations` |  | anti-halo RGB dilation iterations into alpha==0 pixels (>=0; defaults to 8 in bleed mode) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | perform premultiply, unpremultiply, and flatten in linear light (sRGB \<-> linear) |
| `-mode mode` | `premultiply` | alpha mode: premultiply, unpremultiply, bleed, or flatten |
| `-out file` |  | output 8-bit RGBA PNG file (required) |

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

## kiln texhald

Generate identity 3D LUT strips or Hald CLUTs and apply graded 3D LUTs via trilinear interpolation.

```sh
kiln texhald [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-in file` |  | input PNG or JPEG file for apply mode |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `strip` | identity LUT layout: strip (N\*N x N horizontal strip) or hald (L^3 x L^3 square Hald CLUT) |
| `-level level` | `8` | Hald CLUT level in \[2..16\] for hald layout (produces level^3 x level^3, e.g. 8 -> 512x512) |
| `-lut file` |  | 3D LUT strip or Hald CLUT PNG file for apply mode |
| `-mode mode` |  | workflow mode: identity (generate 3D LUT) or apply (grade image with LUT); defaults to identity when -in is empty, apply when -in and -lut are set |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-size size` | `16` | cube size in \[4..64\] for strip layout (produces size\*size x size, e.g. 16 -> 256x16) |
| `-strength strength` | `1` | color-grading blend strength in \[0..1\] for apply mode |

## kiln texpaletteswap

Swap sprite or texture color palettes using explicit pairs, nearest-palette remapping, or luminance-preserving recoloring.

```sh
kiln texpaletteswap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-from-palette #RRGGBB` |  | comma-separated source #RRGGBB hex colors (paired with -to-palette) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map src=dst` |  | comma-separated src=dst hex color pairs (e.g. #ff0000=#0066ff,#880000=#002288) |
| `-mode mode` | `exact` | swap mode: exact, nearest, or preserve-luma |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-softness width` |  | smooth edge feather width in \[0..1\] around tolerance |
| `-strength weight` | `1` | blend weight in \[0..1\] between original and swapped color |
| `-to-palette #RRGGBB` |  | comma-separated target #RRGGBB hex colors (paired with -from-palette) |
| `-tolerance tolerance` | `0.05` | Euclidean RGB match tolerance in \[0..1.74\] for exact and preserve-luma modes |

## kiln texcubemap

Convert between 2:1 equirectangular skyboxes and 6-face cubemaps (horizontal cross, vertical cross, strip, or face PNGs).

```sh
kiln texcubemap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-face-size pixels` |  | cubemap face pixels (0 = auto, or 16..2048) |
| `-filter filter` | `bilinear` | resampling filter: nearest or bilinear |
| `-in file` |  | input equirectangular or cubemap image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `hcross` | output layout: hcross, vcross, strip, faces, or equirect |
| `-out file` |  | output PNG file (required for hcross, vcross, strip, equirect) |
| `-out-dir directory` |  | output directory for 6 face PNGs (required for faces) |
| `-prefix prefix` | `sky` | filename prefix for faces layout (\<prefix>\_px.png, ...) |
| `-yaw degrees` |  | horizontal skybox rotation in degrees |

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

## kiln tex9slice

Resize a 9-slice UI panel or button texture while keeping corners pixel-crisp and stretching or tiling edges and center.

```sh
kiln tex9slice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-border pixels` |  | uniform border inset in pixels applied to any unspecified -left/-right/-top/-bottom |
| `-bottom pixels` |  | bottom slice inset in pixels (>=0) |
| `-corner-scale factor` | `1` | integer pixel-art magnification factor for corners and border thickness (1-8) |
| `-fill-mode mode` | `stretch` | edge and center fill mode: stretch or tile |
| `-filter filter` | `bilinear` | stretch resampling filter: bilinear or nearest |
| `-height height` |  | target output panel height in pixels (>0, required) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-left pixels` |  | left slice inset in pixels (>=0) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-right pixels` |  | right slice inset in pixels (>=0) |
| `-top pixels` |  | top slice inset in pixels (>=0) |
| `-width width` |  | target output panel width in pixels (>0, required) |

## kiln texcontactsheet

Assemble PNG/JPEG frames into a uniform flipbook or contact-sheet grid.

```sh
kiln texcontactsheet [flags] [frame1.png frame2.png ...]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align alignment` | `center` | frame alignment inside each cell: center, top-left or bottom-center |
| `-bg-color color` | `transparent` | background color: transparent, #RRGGBB or #RRGGBBAA |
| `-cell-height height` |  | cell height in pixels (0 = auto max frame height, >=0) |
| `-cell-width width` |  | cell width in pixels (0 = auto max frame width, >=0) |
| `-cols columns` |  | grid columns (0 = auto ceil(sqrt(N)), >=0) |
| `-in-dir directory` |  | input directory of PNG/JPEG frames sorted by filename |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manifest file` |  | optional output JSON manifest file with cell coordinates and UVs |
| `-margin pixels` |  | outer border margin in pixels (>=0) |
| `-out file` |  | output contact-sheet PNG file (required) |
| `-padding pixels` |  | gap in pixels between adjacent cells (>=0) |
| `-pot` |  | pad output canvas up to power-of-two dimensions (top-left anchored) |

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

## kiln texstats

Inspect game texture dimensions, block alignment, alpha usage, seamlessness, VRAM and budget gates.

```sh
kiln texstats [flags] <input.png>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-max-seam-error [0,1]` |  | maximum allowed wrap-edge seam error in \[0,1\] (0 disables) |
| `-max-size pixels` |  | maximum allowed texture width or height in pixels (0 disables) |
| `-require-mul4` |  | fail if width or height is not a multiple of 4 (required for BCn/ETC2 block compression) |
| `-require-opaque` |  | fail if the texture contains any non-opaque pixels |
| `-require-pot` |  | fail if width or height is not a power of two |
| `-require-square` |  | fail if width does not equal height |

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

## kiln texheightblend

Blend two PBR textures using heightmaps, an optional weight mask, and adjustable transition contrast.

```sh
kiln texheightblend [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-a file` |  | material A texture image file (required) |
| `-b file` |  | material B texture image file (required) |
| `-contrast contrast` | `0.2` | height transition contrast width in \[0.001, 1.0\] (smaller is sharper) |
| `-factor factor` | `0.5` | material B blend factor in \[0, 1\] |
| `-height-a file` |  | optional heightmap image file for material A (defaults to material A luminance) |
| `-height-b file` |  | optional heightmap image file for material B (defaults to material B luminance) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | blend RGB channels in linear light instead of sRGB |
| `-mask file` |  | optional grayscale spatial blend mask file modulated by -factor |
| `-mask-out file` |  | optional output PNG file for the computed grayscale height-blend mask |
| `-offset offset` |  | height bias offset added to material A in \[-1, 1\] |
| `-out file` |  | output blended 8-bit RGBA PNG file (required) |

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

## kiln texmedian

Apply an edge-preserving 2D median/rank filter and Cycles firefly despeckler to a texture.

```sh
kiln texmedian [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-filter-alpha` |  | also median-filter the alpha channel instead of preserving it |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mix factor` | `1` | blend factor in \[0, 1\] between original and filtered pixel |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-percentile percentile` | `0.5` | rank order percentile in \[0, 1\] (0=erosion, 0.5=median, 1=dilation) |
| `-radius radius` | `1` | neighborhood half-size radius in pixels (1..16) |
| `-threshold threshold` |  | despeckle RGB difference threshold in \[0, 1\] (>0 replaces only outlier fireflies) |
| `-wrap` | `true` | enable toroidal border wrapping for seamless tileable textures |

## kiln texoutline2d

Generate pixel-perfect (4-way/8-way), smooth Euclidean round, or inner-rim stroke outlines for transparent 2D sprites.

```sh
kiln texoutline2d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-threshold cutoff` | `128` | alpha cutoff in \[1..255\] defining the sprite silhouette |
| `-color color` | `#000000` | outline stroke hex color (#RRGGBB or #RRGGBBAA) |
| `-expand` |  | expand output canvas by ceil(thickness+feather) on all four sides to avoid clipping outer strokes |
| `-feather pixels` | `0.5` | anti-aliasing softness in pixels in \[0..8\] for round mode (0 is hard edge) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `round` | outline mode: round (smooth Euclidean SDF), pixel4 (4-connected Manhattan), pixel8 (8-connected Chebyshev), or inner (interior rim) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-outline-only` |  | output only the stroke ring without the original sprite interior |
| `-thickness pixels` | `2` | outline stroke width in pixels (>0) |

## kiln texcrt

Apply retro CRT barrel curvature, scanlines, RGB phosphor grille, chromatic aberration, and vignette to a screen texture.

```sh
kiln texcrt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brightness multiplier` | `1.15` | gain multiplier in (0, 4\] to compensate for scanline/phosphor attenuation |
| `-chromatic offset` | `1.5` | radial horizontal R/B chromatic aberration offset in pixels \[0, 16\] |
| `-curvature strength` | `0.15` | CRT barrel distortion strength in \[0, 1\] (0 for flat screen) |
| `-in file` |  | input screen or monitor texture file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output opaque 8-bit RGBA PNG file (required) |
| `-phosphor strength` | `0.2` | RGB vertical aperture-grille phosphor strength in \[0, 1\] |
| `-scanline-pitch period` | `2` | pixels per scanline period (>= 1.0) |
| `-scanlines depth` | `0.35` | horizontal scanline darkening depth in \[0, 1\] |
| `-vignette strength` | `0.3` | CRT tube corner darkening strength in \[0, 1\] |

## kiln texborder

Add RPG rarity frames, beveled borders, rounded corners, and vignette backing to 2D icons and sprites.

```sh
kiln texborder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` |  | optional radial-vignette backing #RRGGBB color behind transparent pixels |
| `-color #RRGGBB` | `#d4af37` | border #RRGGBB color (overrides -rarity when explicitly set) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-inset` | `true` | draw border inside original bounds (false expands canvas by 2\*thickness) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-radius pixels` |  | rounded corner radius in pixels (>=0) |
| `-rarity preset` | `custom` | rarity color preset: custom, common, uncommon, rare, epic, legendary, or mythic |
| `-style style` | `bevel` | border style: solid, bevel, double, or glow |
| `-thickness pixels` | `4` | frame width in pixels (>=1) |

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

## kiln texspec2metal

Convert PBR Specular/Glossiness textures into glTF 2.0 Metallic/Roughness maps.

```sh
kiln texspec2metal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-default-gloss float` | `0.5` | fallback glossiness in \[0, 1\] when neither -gloss nor specular alpha is used |
| `-diffuse file` |  | input diffuse (albedo) PNG or JPEG file (required) |
| `-f0 float` | `0.04` | dielectric linear F0 reflectance in (0, 1) |
| `-gloss file` |  | optional separate glossiness grayscale PNG or JPEG file (overrides specular alpha) |
| `-gloss-from-spec-alpha` | `true` | read glossiness from specular alpha channel when -gloss is omitted |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out-dir directory` |  | output directory for generated Metallic/Roughness PNG files (required) |
| `-pack-orm` |  | also write a glTF 2.0 packed ORM PNG (R=255 AO, G=roughness, B=metallic) |
| `-prefix prefix` |  | output filename prefix (defaults to diffuse filename stem) |
| `-specular file` |  | input specular RGB (and optional gloss alpha) PNG or JPEG file (required) |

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

## kiln texsrgb

Convert a texture between IEC sRGB and linear light, apply custom gamma, or apply ACES Filmic or Reinhard tone mapping.

```sh
kiln texsrgb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-affect-alpha` |  | also transform the alpha channel instead of preserving it untouched |
| `-exposure stops` |  | linear exposure stops in \[-6, 6\] (scaled by 2^exposure) for aces and reinhard modes |
| `-gamma exponent` | `2.2` | power-curve exponent (> 0, out = c^gamma) for gamma mode |
| `-in file` |  | input texture image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `to-linear` | conversion mode (to-linear, to-srgb, gamma, aces or reinhard) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |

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

## kiln texgradientmap

Remap a grayscale, luminance, or channel texture through a multi-stop color ramp or game-art preset.

```sh
kiln texgradientmap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-in file` |  | input grayscale or color image file (required) |
| `-interp interpolation` | `linear` | stop interpolation mode (linear, smooth or constant) |
| `-invert` |  | reverse ramp lookup direction (t = 1 - t) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | interpolate stops and mix in linear RGB instead of sRGB |
| `-mix factor` | `1` | blend factor in \[0, 1\] between original RGB (0) and remapped ramp (1) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-preset preset` | `custom` | built-in ramp preset (custom, fire, ice, thermal, terrain, gold, toxic or sunset) |
| `-source channel` | `luma` | input scalar channel (luma, r, g, b or a) |
| `-stops stops` |  | custom ramp stops as pos:#RRGGBB,... or evenly spaced #RRGGBB,... (at least 2) |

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

## kiln texmetal2spec

Convert PBR Metallic/Roughness or packed ORM textures into Specular/Glossiness diffuse, specular, and glossiness maps.

```sh
kiln texmetal2spec [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basecolor file` |  | input sRGB BaseColor PNG/JPEG file (required) |
| `-default-metallic metallic` |  | fallback scalar metallic in \[0, 1\] when no metallic/ORM map is supplied |
| `-default-roughness roughness` | `0.5` | fallback scalar roughness in \[0, 1\] when no roughness/ORM map is supplied |
| `-f0 f0` | `0.04` | linear dielectric specular reflectance f0 in \[0, 1\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic file` |  | optional linear Metallic PNG/JPEG file (overrides -orm blue channel) |
| `-orm file` |  | optional packed glTF ORM PNG/JPEG file (G=roughness, B=metallic) |
| `-out-dir directory` |  | output directory for diffuse.png, specular.png, and glossiness.png (required) |
| `-pack-gloss-alpha` |  | pack glossiness into specular.png alpha channel |
| `-prefix prefix` |  | optional filename prefix prepended to output PNGs |
| `-roughness file` |  | optional linear Roughness PNG/JPEG file (overrides -orm green channel) |

## kiln texflipbook

Synthesize procedural VFX particle flipbook sprite sheets with clean cell-border falloff and grid metadata.

```sh
kiln texflipbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-size pixels` | `64` | per-frame square pixels (16..512) |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override |
| `-cols columns` | `4` | flipbook grid columns (1..16) |
| `-effect preset` | `explosion` | VFX particle preset (explosion, smoke, spark, shockwave, portal or flame) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output flipbook PNG sprite-sheet file (required) |
| `-rows rows` | `4` | flipbook grid rows (1..16) |
| `-seed seed` | `1` | deterministic integer seed |

## kiln texgrayscale

Convert a color texture into a perceptual grayscale, channel-mixed, auto-normalized, or tinted monochrome map.

```sh
kiln texgrayscale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auto-normalize` |  | linearly stretch grayscale range \[min, max\] to \[0, 1\] |
| `-in file` |  | input color image file (required) |
| `-invert` |  | invert output grayscale values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `luma709` | conversion mode (luma709, luma601, average, lightness, max, min or weights) |
| `-out file` |  | output PNG grayscale map file (required) |
| `-preserve-alpha` | `true` | preserve input alpha channel instead of forcing opaque alpha |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color multiplied onto grayscale values |
| `-weights r,g,b` | `0.2126,0.7152,0.0722` | comma-separated r,g,b channel-mixer weights for weights mode |

## kiln texblur2d

Apply premultiplied-alpha Gaussian, box, directional motion, radial zoom, or rotational spin blur to a 2D texture.

```sh
kiln texblur2d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | motion direction or spin arc in degrees (spin defaults to 15 when 0) |
| `-center-x x` | `0.5` | normalized horizontal origin x for zoom and spin modes |
| `-center-y y` | `0.5` | normalized vertical origin y for zoom and spin modes |
| `-in file` |  | input PNG or JPEG file (required) |
| `-iterations passes` | `1` | box blur passes (1..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `gaussian` | blur mode: gaussian, box, motion, zoom, or spin |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-radius pixels` | `3` | blur radius in pixels (> 0; sigma for gaussian, half-width for box, length for motion) |
| `-samples samples` | `16` | bilinear samples for motion, zoom, and spin modes (2..128) |
| `-strength strength` | `0.15` | radial zoom strength (0..1; must be > 0 for zoom) |
| `-wrap` |  | wrap coordinates toroidally for seamless tiling textures |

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

## kiln texpixelscale

Upscale pixel-art sprites and tilesets by integer factors using Nearest, Scale2x/EPX, Scale3x, or Eagle2x.

```sh
kiln texpixelscale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-algo algorithm` | `scale2x` | upscaling algorithm: scale2x, scale3x, eagle2x, or nearest |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output PNG file (required) |
| `-scale factor` |  | integer scale factor (0 = algo default; 2/4/8 for scale2x/eagle2x, 3/9 for scale3x, 1..16 for nearest) |
| `-wrap` |  | sample borders toroidally for seamlessly tiling pixel-art tilesets |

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

## kiln texspritetint

Generate hit-flash, status-effect and silhouette sprite variants while preserving alpha.

```sh
kiln texspritetint [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-scale multiplier` | `1` | output alpha multiplier in \`\[0..1\]\` for ghost/fading variants |
| `-blend mode` | `tint` | blend mode: tint, flash, multiply, screen, or silhouette |
| `-color color` | `#ffffff` | RGB hex color (#RRGGBB); overrides preset color when passed |
| `-in file` |  | input transparent PNG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output PNG file (required) |
| `-preset preset` | `custom` | status-effect preset: custom, hit-flash, poison, frozen, burn, petrified, ghost, gold, shadow, or silhouette |
| `-strength strength` | `0.75` | effect blend strength in \`\[0..1\]\` |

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

## kiln texcolorize

Recolor a texture via global or selective-hue HSV shifting, fixed-hue colorize, or duotone/tritone remapping.

```sh
kiln texcolorize [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-highlight #RRGGBB` | `#ffdd88` | highlight #RRGGBB color for duotone/tritone |
| `-hue-range degrees` |  | selective hue half-width in degrees \[0..180\] (0 shifts all hues) |
| `-hue-shift degrees` |  | hue rotation in degrees \[-360..360\] for hsv mode |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-midtone #RRGGBB` | `#cc4466` | midtone #RRGGBB color for tritone |
| `-min-sat float` | `0.15` | minimum saturation threshold \[0..1\] for selective hue shifting |
| `-mix float` | `1` | blend factor \[0..1\] between original and recolored texture |
| `-mode mode` | `hsv` | recolor mode (hsv, colorize, duotone, or tritone) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-sat-scale float` | `1` | saturation multiplier \[0..4\] for hsv mode |
| `-saturation float` | `0.7` | target saturation \[0..1\] for colorize mode |
| `-shadow #RRGGBB` | `#1a1033` | shadow #RRGGBB color for duotone/tritone |
| `-target-hue degrees` |  | target hue in degrees \[0..360) for selective hsv or colorize |
| `-val-scale float` | `1` | value multiplier \[0..4\] for hsv mode |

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

## kiln texwarp

Warp a texture with procedural UV distortion (wave, ripple, bulge/pinch, FBM turbulence, polar ring, or cartesian unwrap).

```sh
kiln texwarp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-border border` | `wrap` | out-of-bounds border mode: wrap, clamp, or transparent |
| `-center-x center` | `0.5` | normalized horizontal center in \[0..1\] |
| `-center-y center` | `0.5` | normalized vertical center in \[0..1\] |
| `-freq frequency` | `4` | wave, ripple, or turbulence frequency (>0) |
| `-in file` |  | input image file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `wave` | warp mode: wave, ripple, bulge, turbulence, polar, or cartesian |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-phase offset` |  | phase offset in radians |
| `-radius radius` | `0.5` | normalized effect radius in (0..2\] for bulge, polar, and cartesian modes |
| `-seed seed` | `1` | deterministic RNG seed for turbulence mode |
| `-strength strength` | `0.05` | distortion strength in \[-2..2\] (negative pinches in bulge mode) |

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

## kiln texnormal2ao

Bake multi-directional horizon ambient occlusion maps directly from tangent-space normal maps.

```sh
kiln texnormal2ao [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bias bias` | `0.05` | minimum horizon elevation bias to ignore flat-surface noise (0..0.5) |
| `-directions directions` | `16` | number of evenly spaced 2D ray directions (4..64) |
| `-flip-y` |  | flip green channel for DirectX (-Y) tangent-space normal maps |
| `-in file` |  | input tangent-space normal map file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output opaque grayscale RGBA PNG or JPEG file (required) |
| `-power exponent` | `1` | ambient occlusion contrast gamma exponent (>0) |
| `-radius radius` | `16` | horizon ray-march radius in pixels (1..64) |
| `-strength strength` | `1.2` | ambient occlusion strength multiplier (>0) |
| `-wrap` | `true` | wrap border sampling toroidally for seamless tiling |

## kiln texcolorblind

Simulate color vision deficiency (protanopia, deuteranopia, tritanopia, achromatopsia) or apply Daltonize correction in linear RGB.

```sh
kiln texcolorblind [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `simulate` | processing mode: simulate (CVD preview) or daltonize (error-redistribution correction) |
| `-out file` |  | output 8-bit RGBA PNG file (required) |
| `-severity severity` | `1` | deficiency or correction severity in \[0..1\] |
| `-type type` | `deuteranopia` | deficiency type: protanopia, deuteranopia, tritanopia, or achromatopsia |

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

## kiln texworley

Synthesize seamless tileable Worley and Voronoi cellular noise textures (F1, F2, F2-F1, distance-to-edge, smooth-F1, cell-color).

```sh
kiln texworley [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells count` | `8` | periodic toroidal cell grid count (1..128) |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-invert` |  | invert output values |
| `-jitter jitter` | `1` | feature point randomness jitter inside each cell (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metric metric` | `euclidean` | distance metric (euclidean, manhattan, or chebyshev) |
| `-mode mode` | `f1` | cellular synthesis mode (f1, f2, f2-f1, edge, smooth-f1, or cell-color) |
| `-octaves octaves` | `1` | FBM octaves for scalar modes (1..6) |
| `-out file` |  | output cellular noise texture PNG file (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-smoothness smoothness` | `0.25` | smooth-minimum smoothness for smooth-f1 mode (0..1) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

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

## kiln texchannelmix

Transform texture RGB channels with a 3x3 color matrix, bias offsets, row normalization, linear-light mode and presets.

```sh
kiln texchannelmix [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blue r,g,b` | `0,0,1` | output blue row weights r,g,b (overrides preset) |
| `-green r,g,b` | `0,1,0` | output green row weights r,g,b (overrides preset) |
| `-in file` |  | input PNG or JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-linear` |  | apply matrix multiply in IEC linear light instead of sRGB |
| `-mix factor` | `1` | blend factor between original and matrix-mixed RGB (0..1) |
| `-normalize-rows` |  | normalize each matrix row with non-zero sum to sum to 1.0 |
| `-offset r,g,b` | `0,0,0` | additive RGB bias r,g,b (-1..1 per channel; overrides preset) |
| `-out file` |  | output PNG or JPEG file (required) |
| `-preset preset` | `custom` | color-matrix preset (custom, sepia, nightvision, infrared, cross-process, swap-rb, cyber-teal, warm-amber, bleached) |
| `-red r,g,b` | `1,0,0` | output red row weights r,g,b (overrides preset) |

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

## kiln texuvgrid

Generate color-coded, monochrome, or texel-density UV calibration grid textures.

```sh
kiln texuvgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrows` | `true` | draw upward +V orientation chevrons inside each tile |
| `-circles` | `true` | draw anti-aliased stretch-detection circles inside each tile |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-labels` | `true` | draw 5x7 bitmap coordinate labels (A1..H8) in each tile |
| `-out file` |  | output UV calibration grid PNG file (required) |
| `-size size` | `512` | square texture size in pixels (64..4096) |
| `-style style` | `color` | grid visual style (color, mono, texel) |
| `-subdiv divisions` | `2` | sub-checker divisions per major tile (1..8) |
| `-tiles divisions` | `8` | major grid divisions per axis (2..26; e.g. 8 gives A1..H8) |

## kiln texperlin

Synthesize mathematically seamless periodic Perlin FBM, ridged, billow, domain-warped, and 3-channel RGB noise textures.

```sh
kiln texperlin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lacunarity multiplier` | `2` | integer frequency multiplier per octave (2..4) |
| `-mode mode` | `fbm` | noise synthesis mode (fbm, ridged, billow, warped, rgb) |
| `-normalize` | `true` | stretch output range cleanly to \[0, 1\] |
| `-octaves octaves` | `4` | fractal octaves count (1..8) |
| `-out file` |  | output Perlin noise PNG file (required) |
| `-persistence gain` | `0.5` | amplitude gain per octave (0..1\] |
| `-scale period` | `4` | base integer tiling period (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-warp amplitude` | `0.35` | periodic domain warp amplitude (0..4) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln texlensflare

Synthesize procedural optical lens-flare, sun starburst, anamorphic streak, bokeh, sparkle, and halo VFX sprites.

```sh
kiln texlensflare [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades sides` | `6` | aperture polygon sides for bokeh (3..12) |
| `-chromatic strength` | `0.35` | rainbow dispersion strength on halos and rings (0..1) |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override |
| `-intensity multiplier` | `1` | optical brightness multiplier (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output lens-flare PNG file (required) |
| `-preset preset` | `sun` | optical flare preset (sun, anamorphic, bokeh, sparkle, ring) |
| `-rays count` | `8` | diffraction starburst count for sun and sparkle (2..32) |
| `-size size` | `256` | square texture size in pixels (32..2048) |
| `-transparent` |  | encode flare intensity into alpha for standard alpha-blended quads instead of additive RGB on black |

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

## kiln texnebula

Synthesize procedural 2:1 equirectangular or seamless tileable space skyboxes with starfields and cosmic nebulae.

```sh
kiln texnebula [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-equirect` | `true` | evaluate 3D unit-sphere clouds for pinch-free 2:1 equirectangular skyboxes (false for periodic 2D tiling) |
| `-height pixels` | `256` | output height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-nebula-strength multiplier` | `1` | nebula cloud brightness multiplier (0..3; 0 disables nebula) |
| `-out file` |  | output space skybox PNG file (required) |
| `-preset preset` | `carina` | cosmic palette preset (carina, orion, void, inferno, emerald) |
| `-seed seed` | `1` | deterministic integer seed |
| `-star-density multiplier` | `1` | starfield density multiplier (0..5; 0 disables stars) |
| `-width pixels` | `512` | output width in pixels (32..4096) |

## kiln texwaternormal

Synthesize seamless, loop-animatable Gerstner-wave and capillary ripple tangent-space water normal maps.

```sh
kiln texwaternormal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flip-y` |  | negate green Y channel for DirectX -Y normal convention |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output tangent-space water normal map PNG or JPEG file (required) |
| `-phase phase` |  | looping animation phase in \[0, 1) where 0 and 1 match identically |
| `-preset preset` | `ocean` | water surface preset (ocean, pond, rain, river) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size size` | `256` | square output texture size in pixels (32..2048) |
| `-strength intensity` | `1` | normal slope intensity (> 0) |
| `-waves drops` | `12` | number of harmonic wave components or rain drops (2..48) |
| `-wind-angle angle` | `30` | dominant wave travel angle in degrees |

## kiln texhexgrid

Synthesize seamless tileable hexagonal energy-shield, beveled armor, honeycomb, heightmap, and grid-mask textures.

```sh
kiln texhexgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.15` | edge bevel or glow falloff width in \[0, 0.5\] |
| `-cell-color #RRGGBB` |  | optional #RRGGBB hex cell interior color override |
| `-cols columns` | `8` | horizontal hex columns (2..64; odd values round up to even for seamless tiling) |
| `-height height` | `256` | output texture height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-color #RRGGBB` |  | optional #RRGGBB hex border or groove color override |
| `-line-width width` | `0.12` | normalized hex groove or border width in (0, 0.5) |
| `-out file` |  | output hex-grid texture PNG file (required) |
| `-rows rows` | `8` | vertical hex rows (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `shield` | hex-grid visual style (shield, armor, honeycomb, height, mask) |
| `-variation variation` | `0.25` | per-cell deterministic brightness and color variation in \[0, 1\] |
| `-width width` | `256` | output texture width in pixels (32..4096) |

## kiln texcrosshair

Generate anti-aliased SDF FPS/TPS HUD crosshair and tactical reticle PNGs.

```sh
kiln texcrosshair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-dot` | `true` | include center aiming dot |
| `-color color` | `#00ff66` | reticle fill hex color (#RRGGBB) |
| `-gap gap` | `8` | center gap radius in pixels (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `18` | bar length or ring radius in pixels (> 0) |
| `-out file` |  | output transparent RGBA PNG file (required) |
| `-outline width` | `1.5` | contrast outline width in pixels (>= 0; 0 disables outline) |
| `-outline-color color` | `#000000` | contrast outline hex color (#RRGGBB) |
| `-size size` | `128` | output square size in pixels (16..1024) |
| `-style style` | `cross` | reticle style (cross, dot, circle, chevron, shotgun, sniper) |
| `-thickness thickness` | `3` | bar or stroke thickness in pixels (> 0) |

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

## kiln texdamage

Synthesize transparent-background impact decals (bullet hole, scorch, crack, slash, and splatter) with zero-border alpha falloff.

```sh
kiln texdamage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override (e.g. #33cc44) |
| `-intensity multiplier` | `1` | opacity and density multiplier in (0..2\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output transparent RGBA PNG file (required) |
| `-radius radius` | `0.75` | normalized decal spread radius in (0.1..0.95\] |
| `-seed seed` | `1` | deterministic integer seed |
| `-size size` | `256` | square decal size in pixels (32..2048) |
| `-style style` | `bullet` | damage decal style (bullet, scorch, crack, slash, splatter) |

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

## kiln texminimap

Render a top-down 2D game minimap and topographic contour map from a grayscale heightmap.

```sh
kiln texminimap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-contours bands` | `10` | number of topographic contour bands in \`\[0..64\]\` (\`0\` disables) |
| `-grid divisions` |  | tactical map grid divisions in \`\[0..32\]\` (\`0\` disables) |
| `-height-scale scale` | `16` | relief gradient height scale (> 0) |
| `-hillshade strength` | `0.55` | directional sun relief shading strength in \`\[0..1\]\` |
| `-in file` |  | input grayscale heightmap PNG/JPEG file (required) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-out file` |  | output 8-bit opaque RGBA PNG minimap file (required) |
| `-style style` | `topo` | cartography style (topo, parchment, tactical or satellite) |
| `-sun-azimuth azimuth` | `315` | sun light azimuth in degrees (\`315\` = NW) |
| `-water-level threshold` | `0.25` | sea-level elevation threshold in \`\[0..1\]\` |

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

## kiln texbrickwall

Synthesize seamless procedural multi-bond brick wall PBR albedo, height, roughness, and mask textures.

```sh
kiln texbrickwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.03` | edge smoothness and bevel width (0..0.2) |
| `-bond bond` | `running` | masonry bond pattern (running, flemish, stack, herringbone, basketweave, ashlar) |
| `-color1 #RRGGBB` | `#a84a32` | primary brick #RRGGBB hex color |
| `-color2 #RRGGBB` | `#6d2e1f` | secondary brick #RRGGBB hex color |
| `-cols cols` | `4` | brick grid cols across X (1..128) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary PBR output mode (albedo, height, roughness, mask) |
| `-mortar thickness` | `0.04` | mortar joint thickness (0..0.3) |
| `-mortar-color #RRGGBB` | `#b8b2a6` | mortar joint #RRGGBB hex color |
| `-o file` |  | primary output PNG file (required) |
| `-offset offset` | `0.5` | running bond row stagger offset (0..1) |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-mask file` |  | optional companion brick-vs-mortar mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `8` | brick grid rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-wear strength` | `0.25` | surface chipping and weathering strength (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texwoodplank

Synthesize seamless procedural wood plank, floorboard, decking, parquet, chevron, and shipdeck PBR maps.

```sh
kiln texwoodplank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.02` | plank edge bevel width (0..0.15) |
| `-color1 #RRGGBB` | `#c69258` | primary earlywood #RRGGBB hex color |
| `-color2 #RRGGBB` | `#7b4b24` | secondary latewood #RRGGBB hex color |
| `-cols columns` | `2` | plank columns across X (1..32) |
| `-gap width` | `0.025` | plank seam width (0..0.15) |
| `-gap-color #RRGGBB` | `#24160c` | plank seam or caulk #RRGGBB hex color |
| `-grain contrast` | `1` | wood ring and fiber contrast (0..2) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots intensity` | `0.3` | wood knot density and intensity (0..1) |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-nails` |  | add recessed nail-head or wood-plug dots near plank ends |
| `-o file` |  | output primary wood plank PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale plank-vs-seam mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pattern pattern` | `staggered` | plank layout pattern (staggered, decking, parquet, chevron, shipdeck) |
| `-rows rows` | `8` | plank rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texmetalplate

Synthesize seamless procedural industrial treadplate, riveted armor, sci-fi hull panels, corrugated metal, and walkway grate PBR textures.

```sh
kiln texmetalplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#7a848e` | base metallic #RRGGBB hex color |
| `-cols columns` | `4` | integer panel/pattern columns across X (1..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, metallic) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-metallic file` |  | optional grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-pattern pattern` | `riveted` | metal plate pattern (treadplate, riveted, scifi, corrugated, grate) |
| `-rivets` |  | add raised perimeter dome rivets (defaults to true when -pattern riveted) |
| `-rows rows` | `4` | integer panel/pattern rows across Y (1..64) |
| `-rust amount` | `0.15` | oxidation and rust weathering amount (0..1) |
| `-rust-color #RRGGBB` | `#8c3d1e` | rust oxidation #RRGGBB hex color |
| `-scratches intensity` | `0.25` | brushed metal and micro-scratch wear intensity (0..1) |
| `-seam width` | `0.025` | panel seam groove width (0..0.15) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texcobblestone

Synthesize seamless procedural cobblestone, flagstone, fan-paver, ashlar, and riverstone PBR street textures.

```sh
kiln texcobblestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#8e8a82` | primary stone #RRGGBB hex color |
| `-color2 #RRGGBB` | `#5b5852` | secondary stone #RRGGBB hex color |
| `-gap width` | `0.08` | mortar joint width (0..0.3) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-jitter amount` | `0.75` | Voronoi and stone irregularity amount (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-mortar-color #RRGGBB` | `#3b3730` | recessed mortar #RRGGBB hex color |
| `-moss moss` |  | green moss growth inside mortar crevices (0..1) |
| `-o file` |  | primary output texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion stone-vs-joint mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-pattern pattern` | `cobble` | paving pattern (cobble, flagstone, fan, ashlar, riverstone) |
| `-roundness rounding` | `0.5` | stone crown dome and bevel rounding (0..1) |
| `-scale count` | `8` | tile cell grid count for seamless tiling (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texfoliagecard

Synthesize procedural game foliage cards (branch, fern, grass, pine, vine) with albedo, alpha dilation, mask, normal, and translucency maps.

```sh
kiln texfoliagecard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#2d5a27` | base leaf hex RGB color (e.g. #2d5a27) |
| `-color2 color` | `#72a83c` | tip leaf hex RGB color (e.g. #72a83c) |
| `-density density` | `1` | leaf/blade count density multiplier (0.2..2) |
| `-dilate pixels` | `4` | RGB edge dilation pixels into transparent areas for mipmap fringe prevention (0..16) |
| `-height height` | `512` | output foliage card height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `branch` | foliage card kind (branch, fern, grass, pine, vine) |
| `-mode mode` | `albedo` | primary output channel mode (albedo, mask, normal, translucency) |
| `-o file` |  | primary output foliage card PNG file (required) |
| `-out-mask file` |  | optional companion opacity mask PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-translucency file` |  | optional companion translucency mask PNG file |
| `-seed seed` | `1` | deterministic RNG seed |
| `-stem-color color` | `#5a4228` | woody stem hex RGB color (e.g. #5a4228) |
| `-width width` | `512` | output foliage card width in pixels (16..4096) |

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

## kiln texroofing

Synthesize seamless procedural terracotta, slate, scallop, wood shake, and thatch roofing PBR texture sets.

```sh
kiln texroofing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary tile #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary tile #RRGGBB hex color (defaults to style palette) |
| `-cols columns` | `8` | tile or shingle columns across X (1..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-moss amount` | `0.1` | moss and lichen overlap weathering amount (0..1) |
| `-moss-color #RRGGBB` | `#4A6132` | moss and lichen #RRGGBB hex color |
| `-o file` |  | output primary roofing texture PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-mask file` |  | optional tile-vs-seam mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-rows rows` | `8` | tile or shingle rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `terracotta` | roofing tile style (terracotta, slate, scallop, shake, thatch) |
| `-wear variation` | `0.2` | surface chipping and weathering variation (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texchainmail

Synthesize seamless procedural chainmail, Japanese kusari, brigandine, and scale-mail PBR textures.

```sh
kiln texchainmail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color color` | `#221D1A` | backing leather or cloth hex RGB color (e.g. #221D1A) |
| `-cols columns` | `12` | ring or scale repeat columns (1..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#B8C0C8` | base metal hex RGB color (e.g. #B8C0C8) |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, height, metallic, roughness, mask) |
| `-o file` |  | primary output chainmail texture PNG file (required) |
| `-out-height file` |  | optional auxiliary seamless heightmap PNG file |
| `-out-mask file` |  | optional auxiliary opacity/cutout mask PNG file |
| `-out-metallic file` |  | optional auxiliary metallic map PNG file |
| `-out-roughness file` |  | optional auxiliary roughness map PNG file |
| `-pattern pattern` | `european` | armor weave pattern (european, japanese, scale, brigandine, ringmesh) |
| `-rows rows` | `12` | ring or scale repeat rows (1..64) |
| `-rust amount` | `0.1` | rust and tarnish weathering amount (0..1) |
| `-rust-color color` | `#8B421E` | rust and oxidation hex RGB color (e.g. #8B421E) |
| `-seed seed` | `1` | deterministic integer seed |
| `-transparent` |  | emit transparent alpha (A=0) in open gaps between rings for alpha-cutout armor |
| `-width width` | `512` | output texture width in pixels (16..4096) |
| `-wire ratio` | `0.24` | wire or ring thickness ratio (0.1..0.45) |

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

## kiln texstainedglass

Synthesize procedural Gothic rose window, lancet, diamond quarry, Voronoi mosaic, and arcane stained-glass PBR textures.

```sh
kiln texstainedglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lead thickness` | `0.04` | lead came line thickness (0.01..0.15) |
| `-lead-color color` | `#1c1e22` | hex RGB color for lead cames (e.g. #1c1e22) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, emissive, roughness, mask) |
| `-o file` |  | output stained-glass PNG file (required) |
| `-out-emissive file` |  | optional companion backlit emissive PNG file |
| `-out-mask file` |  | optional companion glass-vs-lead opacity mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-palette palette` | `cathedral` | jewel-tone glass color palette (cathedral, royal, arcane, warm, ice) |
| `-pattern pattern` | `rose` | stained-glass layout pattern (rose, lancet, diamond, mosaic, arcane) |
| `-petals petals` | `12` | radial symmetry petals for rose and arcane (4..24) |
| `-scale scale` | `8` | cell grid density scale for diamond and mosaic (2..64) |
| `-seed seed` | `1` | deterministic integer seed for pane colors and glass mottle |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texcircuitry

Synthesize seamless procedural sci-fi PCB, cyberpunk glowing traces, IC chip pads, and alien circuitry PBR textures.

```sh
kiln texcircuitry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` |  | optional substrate #RRGGBB hex color override |
| `-chips packages` | `4` | number of IC chip packages (0..16) |
| `-density density` | `0.7` | trace fill density (0.2..1) |
| `-grid count` | `24` | routing grid cell count (8..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, emissive, height, metallic) |
| `-o file` |  | output circuitry texture PNG file for -mode (required) |
| `-out-emissive file` |  | optional companion emissive mask PNG file |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-metallic file` |  | optional companion metallic mask PNG file |
| `-pad-color #RRGGBB` |  | optional via pad #RRGGBB hex color override |
| `-seed seed` | `42` | deterministic routing and chip layout seed |
| `-style style` | `pcb` | circuitry visual style (pcb, cyberpunk, gold, blueprint, alien) |
| `-trace-color #RRGGBB` |  | optional conductive trace #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texmarbletile

Synthesize seamless procedural palace marble tile, checkerboard ballroom, octagon-dot, hex mosaic, and veined travertine PBR textures.

```sh
kiln texmarbletile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#F3EFE8` | primary marble slab #RRGGBB hex color |
| `-color2 #RRGGBB` | `#23262C` | secondary/alternating marble slab #RRGGBB hex color |
| `-cols columns` | `4` | tile columns across X (1..64) |
| `-grout fraction` | `0.02` | grout seam width fraction (0.005..0.1) |
| `-grout-color #RRGGBB` | `#6E6A63` | grout seam #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary marble tile texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion tile-vs-grout mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pattern pattern` | `checker` | tile layout pattern (checker, grid, octagon, hex, brick) |
| `-rows rows` | `4` | tile rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed for per-tile vein rotation and tonal variation |
| `-vein-color #RRGGBB` | `#8C8984` | mineral vein #RRGGBB hex color |
| `-veins intensity` | `1` | marble veining intensity (0..2; 0 disables veins) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texparquet

Synthesize seamless procedural luxury hardwood parquet (Versailles, herringbone, basketweave, chevron, star-inlay) PBR textures.

```sh
kiln texparquet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#B8844E` | primary hardwood hex RGB color (#RRGGBB) |
| `-color2 color` | `#6E4427` | secondary contrasting hardwood hex RGB color (#RRGGBB) |
| `-gap width` | `0.015` | joint seam width in tile units (0.005..0.08) |
| `-gap-color color` | `#24160D` | joint seam hex RGB color (#RRGGBB) |
| `-gloss factor` | `0.65` | varnish polish factor affecting roughness (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output parquet texture PNG file (required) |
| `-out-height file` |  | optional extra output PNG file for grayscale heightmap |
| `-out-mask file` |  | optional extra output PNG file for wood-vs-seam mask |
| `-out-roughness file` |  | optional extra output PNG file for grayscale roughness map |
| `-pattern pattern` | `versailles` | parquet layout pattern (versailles, herringbone, basketweave, chevron, star) |
| `-scale count` | `4` | tile repeat count across texture (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texgravel

Synthesize seamless procedural crushed gravel, river pebble, railway ballast, volcanic scree, and beach shingle PBR maps.

```sh
kiln texgravel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary stone #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary stone #RRGGBB hex color (defaults to style palette) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary gravel PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale stone-vs-soil mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale density` | `12` | primary stone grid density across tile (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-soil-color #RRGGBB` |  | substrate soil or sand #RRGGBB hex color (defaults to style palette) |
| `-style style` | `crushed` | gravel surface style (crushed, river, ballast, scree, shingle) |
| `-wet wetness` |  | surface wetness darkening albedo and lowering roughness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texmoss

Synthesize seamless procedural forest cushion moss, lichen crust, clover turf, swamp peat, and ruin stone moss PBR maps.

```sh
kiln texmoss [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#3d362d` | underlying soil or stone #RRGGBB hex color |
| `-coverage density` | `0.75` | moss growth density over substrate (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-moss-color1 #RRGGBB` | `#5a8a32` | primary sunlit moss #RRGGBB hex color |
| `-moss-color2 #RRGGBB` | `#294a1a` | secondary shaded moss #RRGGBB hex color |
| `-o file` |  | output primary moss texture PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale moss-coverage splatmask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale frequency` | `8` | noise and colony spatial frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `cushion` | moss surface style (cushion, lichen, clover, swamp, ruin) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texdirt

Synthesize seamless procedural forest loam, cracked clay, plowed farmland, dusty trail, and red clay PBR maps.

```sh
kiln texdirt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#6d4e35` | primary topsoil #RRGGBB hex color |
| `-color2 #RRGGBB` | `#3b281a` | secondary dark soil or crevice #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary dirt PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale clod/plate/pebble mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pebbles density` | `0.25` | embedded small pebble density (0..1) |
| `-scale frequency` | `8` | primary soil, crack, or furrow frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `loam` | dirt terrain style (loam, cracked, plowed, trail, redclay) |
| `-wet wetness` |  | soil moisture and mud wetness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texasphalt

Synthesize seamless procedural urban asphalt, cracked tarmac, highway, dashed, crosswalk, and wet puddle PBR maps.

```sh
kiln texasphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#3a3d42` | base asphalt #RRGGBB hex color |
| `-cracks density` | `0.25` | Voronoi fissure road crack density (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary asphalt PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale paint-marking and puddle mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-paint-color #RRGGBB` | `#e6e2d5` | road marking paint #RRGGBB hex color |
| `-puddles coverage` |  | rain puddle wet coverage (0..1) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `weathered` | road surface style (fresh, weathered, highway, dashed, crosswalk) |
| `-wear intensity` | `0.3` | paint chipping and tire-track wear intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texterrazzo

Synthesize seamless procedural Venetian, modern, dark, pastel, and brass-inlay terrazzo PBR textures.

```sh
kiln texterrazzo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional #RRGGBB hex override for cement binder color |
| `-chip-scale scale` | `1` | stone chip size scale multiplier (0.4..2.5) |
| `-density density` | `1` | stone chip scatter density multiplier (0.2..2) |
| `-grid count` | `2` | brass divider strip panel count per tile axis for brass style (1..16) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion chip-vs-binder mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `venetian` | terrazzo style (venetian, modern, dark, pastel, brass) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texwallpaper

Synthesize seamless procedural embossed interior wallpaper PBR maps (damask, artdeco, stripes, seigaiha, trellis).

```sh
kiln texwallpaper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-age intensity` |  | antique yellowing, damp stain, and wear intensity (0..1) |
| `-bg-color #RRGGBB` | `#263c35` | base paper #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, metallic) |
| `-o file` |  | output primary wallpaper PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-metallic file` |  | optional extra grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pattern pattern` | `damask` | wallpaper motif pattern (damask, artdeco, stripes, seigaiha, trellis) |
| `-pattern-color #RRGGBB` | `#c9a45c` | embossed motif #RRGGBB hex color |
| `-scale count` | `4` | motif tile repeat count (1..32) |
| `-seed seed` | `1` | deterministic integer seed for fiber grain and aging |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texdenim

Synthesize seamless procedural denim twill, duck canvas, ripstop cloth, herringbone tweed, and burlap PBR maps.

```sh
kiln texdenim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary woven textile PNG file (required) |
| `-out-height file` |  | optional extra grayscale weave heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale warp/weft or yarn/gap mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale frequency` | `32` | thread repeat frequency across the tile (4..256) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `denim` | woven textile style (denim, canvas, ripstop, tweed, burlap) |
| `-warp-color #RRGGBB` |  | warp yarn #RRGGBB hex color (defaults per style) |
| `-wear intensity` | `0.2` | stonewash fading and fuzz distress intensity (0..1) |
| `-weft-color #RRGGBB` |  | weft yarn #RRGGBB hex color (defaults per style) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texceramic

Synthesize seamless procedural glazed ceramic tile PBR albedo, height, roughness, and mask textures.

```sh
kiln texceramic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#edf2f4` | primary glazed ceramic #RRGGBB hex color |
| `-color2 #RRGGBB` | `#2e6f8e` | secondary ceramic glaze or motif #RRGGBB hex color |
| `-cols cols` | `4` | tile grid cols across X (1..128) |
| `-grout width` | `0.035` | grout seam width (0.01..0.15) |
| `-grout-color #RRGGBB` | `#c8c4bc` | recessed grout #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary PBR output mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-mask file` |  | optional companion tile-vs-grout mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `8` | tile grid rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `subway` | ceramic tile style (subway, mosaic, zellige, scallop, azulejo) |
| `-wear wear` | `0.1` | grout grime and glaze crazing wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texknit

Synthesize seamless procedural wool sweater knit (stockinette, rib, cable, nordic) and wicker basketweave PBR textures.

```sh
kiln texknit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#9e382e` | primary yarn or reed hex RGB color (e.g. #9e382e) |
| `-color2 color` | `#efe6d5` | secondary/accent yarn or weft hex RGB color (e.g. #efe6d5) |
| `-cols cols` | `16` | horizontal stitch repeat cols across the tile (2..128) |
| `-fuzz amount` | `0.35` | yarn micro-fiber fuzz and ply twist amount (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional companion seamless heightmap PNG file |
| `-out-mask file` |  | optional companion yarn-loop-vs-gap mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `16` | vertical stitch repeat rows across the tile (2..128) |
| `-seed seed` | `1` | deterministic integer seed for yarn fuzz and dye variation |
| `-style style` | `stockinette` | knit or weave style (stockinette, rib, cable, nordic, wicker) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texhologram

Synthesize procedural sci-fi hologram scanline, hex energy shield, HUD radar, matrix data-stream, and wiregrid textures.

```sh
kiln texhologram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#FF3DF0` | secondary highlight and glitch #RRGGBB hex RGB \`color\` |
| `-color #RRGGBB` | `#00E5FF` | primary hologram #RRGGBB hex RGB \`color\` |
| `-density density` | `1` | line, cell, or column density multiplier (0.2..2.5) |
| `-glitch intensity` | `0.2` | horizontal scanline tear and chromatic aberration intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `rgba` | primary output mode (rgba, emissive, alpha) |
| `-o file` |  | primary output hologram texture PNG file (required) |
| `-out-alpha file` |  | optional auxiliary grayscale opacity/energy mask PNG file |
| `-out-emissive file` |  | optional auxiliary opaque bloom-ready emissive PNG file |
| `-phase phase` |  | animation scroll and pulse phase (0..1) |
| `-seed seed` | `1` | deterministic integer seed for glitch bands, glyphs, and impact ripples |
| `-style style` | `scanline` | hologram style (scanline, shield, hud, matrix, wiregrid) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texcarbon

Synthesize seamless procedural 2x2 twill carbon fiber, plain weave, Kevlar aramid, forged marbled carbon, and hex tech-mesh PBR textures.

```sh
kiln texcarbon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clearcoat level` | `0.8` | glossy resin clearcoat level (0..1) |
| `-color1 color` |  | optional primary carbon tow hex RGB color override (default #1A1D22) |
| `-color2 color` |  | optional secondary sheen or Kevlar accent hex RGB color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, height, roughness, anisotropy) |
| `-o file` |  | primary output carbon texture PNG file (required) |
| `-out-anisotropy file` |  | optional auxiliary anisotropy direction-angle map PNG file |
| `-out-height file` |  | optional auxiliary seamless heightmap PNG file |
| `-out-roughness file` |  | optional auxiliary roughness map PNG file |
| `-scale scale` | `16` | weave or flake repeat scale (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `twill` | carbon composite style (twill, plain, kevlar, forged, hexmesh) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln texsandstone

Synthesize procedural seamless stratified desert sandstone, red canyon cliff, Egyptian masonry, badlands, and columnar cliff PBR textures.

```sh
kiln texsandstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#c86d3b` | primary hex RGB mineral color (e.g. #c86d3b) |
| `-color2 color` | `#e2b07a` | secondary hex RGB mineral color (e.g. #e2b07a) |
| `-erosion intensity` | `0.45` | wind-warp and vertical fracture intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output sandstone PNG file (required) |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion hard-strata vs crevice mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-seed seed` | `1` | deterministic integer seed for geological strata and crack variation |
| `-strata count` | `10` | horizontal sedimentary layer frequency count (3..24) |
| `-style style` | `canyon` | sandstone geological style (canyon, desert, blocks, badlands, cliff) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texwarning

Synthesize seamless procedural industrial hazard stripes, chevrons, caution borders, radiation decals, and sci-fi airlock PBR maps.

```sh
kiln texwarning [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#f2b705` | primary safety hazard #RRGGBB hex color |
| `-color2 #RRGGBB` | `#1c1e21` | secondary contrast #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, roughness, metallic, mask) |
| `-o file` |  | output primary hazard warning PNG file (required) |
| `-out-mask file` |  | optional extra grayscale stripe pattern mask PNG file |
| `-out-metallic file` |  | optional extra grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-seed seed` | `1` | deterministic integer seed for paint chipping and scuff variation |
| `-stripes count` | `6` | stripe repeat count per tile (2..24) |
| `-style style` | `stripes` | hazard layout style (stripes, chevron, border, radiation, airlock) |
| `-wear intensity` | `0.3` | chipped paint and scuffing intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texslate

Synthesize seamless procedural cleaved slate, hexagonal basalt, shale cliff, obsidian, and slate tile PBR textures.

```sh
kiln texslate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary rock #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary rock #RRGGBB hex color (defaults to style palette) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary slate texture PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-mask file` |  | optional shelf-vs-crevice mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-scale frequency` | `8` | fracture or column spatial frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness sharpness` | `0.7` | cleavage step and facet sharpness (0..1) |
| `-style style` | `cleaved` | dark rock and slate style (cleaved, basalt, shale, obsidian, tiles) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texmetalgrid

Synthesize seamless procedural chain-link fence, perforated steel, expanded diamond mesh, industrial bar grating, and hex grille PBR maps.

```sh
kiln texmetalgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #RRGGBB` | `#B4BCC4` | base steel #RRGGBB hex color |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary metal grid PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale cutout opacity mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-rust amount` | `0.1` | rust weathering amount on steel strands (0..1) |
| `-rust-color #RRGGBB` | `#8C4420` | rust weathering #RRGGBB hex color |
| `-scale frequency` | `10` | periodic cell repeat frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-style style` | `chainlink` | metal grid style (chainlink, perforated, expanded, grating, hexgrille) |
| `-thickness ratio` | `0.22` | wire or bar thickness ratio (0.08..0.45) |
| `-transparent` | `true` | emit transparent alpha (A=0) in open holes for alpha-cutout fences and catwalks |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texpebble

Synthesize seamless procedural river pebbles, zen garden stones, mosaic courtyard paving, beach shingle, and wet stream cobbles PBR textures.

```sh
kiln texpebble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.55` | per-pebble color and mineral variation (0..1) |
| `-density density` | `0.78` | pebble packing density (0.1..1) |
| `-grout-depth depth` | `0.65` | recessed sand/mortar bed depth (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary pebble texture PNG file (required) |
| `-out-albedo file` |  | optional companion albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `river` | pebble surface preset (river, zen, mosaic, beach, stream) |
| `-roundness roundness` | `0.75` | pebble silhouette and crown roundness (0..1) |
| `-scale scale` | `1` | tiling scale multiplier (0.25..4) |
| `-seed seed` | `42` | deterministic integer seed for pebble placement and mineral variation |
| `-wetness wetness` | `0.3` | surface wetness and specular sheen (0..1; uses preset default when omitted) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texthatch

Synthesize seamless procedural straw, palm, mossy reed, Japanese kayabuki, and woven grass thatch PBR textures.

```sh
kiln texthatch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-moss-amount amount` | `0.25` | damp moss growth amount along seams (0..1) |
| `-o file` |  | output primary thatch texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `straw` | thatch material preset (straw, palm, mossy, kayabuki, woven) |
| `-scale scale` | `1` | tiling pattern scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for stalk variation and weathering |
| `-stalk-density density` | `1` | stalk, reed, or leaflet packing density (0.25..4) |
| `-tiers tiers` | `4` | horizontal bundle courses or twine tiers across Y (1..32) |
| `-weathering weathering` | `0.35` | sun-bleaching and age weathering factor (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln texstucco

Synthesize seamless procedural Mediterranean lime plaster, Tuscan terracotta stucco, desert adobe clay, weathered render, and Venetian marmorino PBR textures.

```sh
kiln texstucco [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks crack` | `0.25` | hairline and shrinkage crack density (0..1) |
| `-grit grit` | `0.4` | fine mineral sand grit intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary stucco texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `mediterranean` | stucco material preset (mediterranean, tuscan, adobe, weathered, venetian) |
| `-scale scale` | `4` | spatial pattern repeat scale (0.5..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-trowel strength` | `0.5` | hand-trowel sweep relief strength (0..1) |
| `-weathering weathering` | `0.3` | patina, staining, and flaking weathering intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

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

## kiln texbamboo

Synthesize seamless procedural bamboo stalk, woven basketry, tropical green, smoked slat, and Japanese fence PBR textures.

```sh
kiln texbamboo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fiber-strength intensity` | `0.55` | longitudinal vascular fiber grain intensity (0..1) |
| `-gloss factor` | `0.65` | natural waxy silica sheen factor (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-node-freq frequency` | `3` | horizontal bamboo node ring frequency per tile (1..12) |
| `-o file` |  | output primary bamboo texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-poles int` | `8` | vertical bamboo poles or weave repeats across X (2..32) |
| `-preset preset` | `stalks` | bamboo surface preset (stalks, woven, green, smoked, fence) |
| `-seed seed` | `1` | deterministic integer seed for pole variation and fiber detail |
| `-weathering intensity` | `0.25` | age mottling, sun-bleach, and patina intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln texshingle

Synthesize seamless procedural cedar wood shake, Victorian fish-scale, asphalt, mossy cabin, and diamond slate roof shingle PBR textures.

```sh
kiln texshingle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `6` | shingle columns across X (2..64) |
| `-grain-strength intensity` | `0.65` | wood grain, mineral grit, or slate cleavage intensity (0..1.5) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-moss-amount amount` | `0.2` | damp moss and lichen growth amount under overhangs (0..1) |
| `-o file` |  | output primary shingle texture PNG file (required) |
| `-out-albedo file` |  | optional companion albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-overlap overlap` | `0.35` | course overhang overlap fraction (0.05..0.75) |
| `-preset preset` | `cedar` | shingle material and geometry preset (cedar, fishscale, asphalt, mossy, diamond) |
| `-rows rows` | `8` | shingle course rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed for shingle variation |
| `-weathering amount` | `0.35` | surface aging, fading, and edge wear amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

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

## kiln skill

Print the agent skill (SKILL.md) that teaches the Kiln workflow end to end: author or import, check, review, match concept pictures, bake, rig, animate, export and present.

```sh
kiln skill
```

No flags.

## kiln help

Show the commands, or one command's flags.

```sh
kiln help [command]
```

No flags.
