# Command reference

<!-- Code generated from kiln's command table by `go test ./internal/cli -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every command of `kiln`, with its usage line and flags, generated from the command table so it always matches `kiln help`. Flags may come before or after the scene file (`kiln check scene.yaml -json`), and `--` ends the flags. Exit codes: 0 for success or help, 1 when the command fails or reports an error-severity diagnostic, 2 when it is called wrongly. With `-json`, stdout carries exactly one JSON document, also on failure. [Authoring scenes for kiln](authoring.md) explains the files these commands read and every diagnostic code they report.

## kiln render

Render the scene, posed at -t or -frame when -anim is given, to one PNG.

```sh
kiln render [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-bounces N` | `3` | path tracer indirect bounces N (0-64; needs -renderer pathtrace) |
| `-camera id` |  | render through the camera object with this id instead of the scene's current camera; a camera track of -anim takes over once its first clip starts |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-format format` | `png` | output PNG bit depth format: png (8-bit sRGB) or png16 (16-bit tone-mapped from linear RGBA16Float) |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame n` |  | pose at 1-based frame n of -anim, at t=(n-1)/fps; excludes -t |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-motion-blur N` | `1` | sub-frame motion-blur samples N per frame (1-64, 1 disables motion blur; needs -anim). Cost grows linearly with N |
| `-motion-path ids` |  | comma-separated object ids whose animated world-space path is drawn over the rendered image (needs -anim) |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-o file` |  | output PNG file (default out/\<scene name>.png) |
| `-panorama mode` |  | panoramic projection mode: equirect renders a 360x180 equirectangular image from 6 cube faces of ceil(W/pi) px (needs 2:1 -size) |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto (bake at authored pose, cached by scene hash) or off |
| `-renderer backend` | `raster` | renderer backend: raster (software GPU) or pathtrace (offline CPU path tracer) |
| `-seed seed` | `1` | path tracer deterministic random seed (positive; needs -renderer pathtrace) |
| `-shading mode` | `lit` | shading mode: lit, unlit, depth, normal or id |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-shutter F` | `0.5` | shutter open fraction F of one frame interval (0 \< F \<= 1; needs -anim) |
| `-size WxH` | `960x540` | output size WxH. The software GPU uses every core and costs about 8 us per pixel on 12 cores: 960x540 takes about 4 s per frame, 480x270 about 1 s |
| `-spp N` | `64` | path tracer samples per pixel N (1-65536; needs -renderer pathtrace) |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-transparent` |  | write the background (sky and clear color) as alpha 0 in RGBA PNG; the sky still lights the scene through IBL |

## kiln frames

Render the frames of -anim, a timeline cutscene at -fps, to frame-%06d.png, with manifest.json, a contact sheet and optionally a GIF and an MP4.

```sh
kiln frames [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-bounces N` | `3` | path tracer indirect bounces N (0-64; needs -renderer pathtrace) |
| `-camera id` |  | render through the camera object with this id instead of the scene's current camera; a camera track of -anim takes over once its first clip starts |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-format format` | `png` | output PNG bit depth format: png (8-bit sRGB) or png16 (16-bit tone-mapped from linear RGBA16Float) |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-gif` |  | also write anim.gif from the rendered frames |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-motion-blur N` | `1` | sub-frame motion-blur samples N per frame (1-64, 1 disables motion blur; needs -anim). Cost grows linearly with N |
| `-motion-path ids` |  | comma-separated object ids whose animated world-space path is drawn over the rendered image (needs -anim) |
| `-mp4` |  | also write anim.mp4 with ffmpeg, which must be on PATH; the frames must be consecutive |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-o dir` |  | output dir (default out/\<scene name>) |
| `-only list` |  | render only the frames in this comma-separated list, such as 1,7,13, under their own numbers |
| `-panorama mode` |  | panoramic projection mode: equirect renders a 360x180 equirectangular image from 6 cube faces of ceil(W/pi) px (needs 2:1 -size) |
| `-probes mode` | `auto` | unbaked reflectionProbe and lightProbeGrid mode: auto (bake at authored pose, cached by scene hash) or off |
| `-range A:B` |  | render frames A:B only, 1-based and inclusive |
| `-renderer backend` | `raster` | renderer backend: raster (software GPU) or pathtrace (offline CPU path tracer) |
| `-seed seed` | `1` | path tracer deterministic random seed (positive; needs -renderer pathtrace) |
| `-shading mode` | `lit` | shading mode: lit, unlit, depth, normal or id |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-sheet` | `true` | write contact.png, every rendered frame in a grid labelled with its number |
| `-shutter F` | `0.5` | shutter open fraction F of one frame interval (0 \< F \<= 1; needs -anim) |
| `-size WxH` | `960x540` | output size WxH. The software GPU uses every core and costs about 8 us per pixel on 12 cores: 960x540 takes about 4 s per frame, 480x270 about 1 s |
| `-spp N` | `64` | path tracer samples per pixel N (1-65536; needs -renderer pathtrace) |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame |
| `-transparent` |  | write the background (sky and clear color) as alpha 0 in RGBA PNG; the sky still lights the scene through IBL |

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

## kiln export

Export a 3D scene and optional timeline cutscene to a binary glTF (.glb) file.

```sh
kiln export [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | optional timeline cutscene file (\*.cutscene.yaml) to sample into glTF animation channels |
| `-fps N` | `30` | cutscene sampling rate N in frames per second (1-240; needs -anim) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output .glb file (default out/\<scene name>.glb) |

## kiln inspect

Report the built scene's counts, bounds, camera, lights, islands and, with -anim, its animation over every frame, with every diagnostic; CPU only unless -render.

```sh
kiln inspect [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-camera id` |  | render through the camera object with this id instead of the scene's current camera; a camera track of -anim takes over once its first clip starts |
| `-fog-shadow-samples N` | `4` | directional shadow samples N per local fog volume ray (0-8, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-frame n` |  | pose at 1-based frame n of -anim, at t=(n-1)/fps; excludes -t |
| `-fxaa mode` | `auto` | FXAA post-process mode (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-msaa N` |  | multisample count N, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 follows the scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1 |
| `-nodes` |  | add one record per object: world transform, bounds, triangles and where it lands on screen |
| `-render` |  | also render one frame at -size and -ss: adds the render stats, each node's visibleAfterRender and the empty-render check. It costs as much as kiln render |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `960x540` | output size WxH. The software GPU uses every core and costs about 8 us per pixel on 12 cores: 960x540 takes about 4 s per frame, 480x270 about 1 s |
| `-ss N` | `1` | supersampling factor N (1-3): render at W\*N x H\*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame |
| `-t seconds` |  | pose time in seconds, from 0 to the length of -anim; excludes -frame |
| `-track ids` |  | comma-separated object ids whose world position is reported at every frame of -anim |

## kiln check

Check the scene and the -anim cutscene on the CPU (schema, lint, build, framing, animation sweep over every frame) and print the findings; exit 1 on any error.

```sh
kiln check [flags] <scene.yaml>
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anim file` |  | timeline cutscene file (\*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument |
| `-camera id` |  | render through the camera object with this id instead of the scene's current camera; a camera track of -anim takes over once its first clip starts |
| `-fps N` | `12` | frames per second N of -anim, 1-240: the clip has round(length\*N) frames, and frame n is posed at t=(n-1)/N |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-loop` |  | -anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; the length must be a whole number of frames |
| `-shadow-res texels` |  | width and height in texels of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it |
| `-size WxH` | `960x540` | viewport WxH the framing checks measure against, such as the size you will render at; nothing is rendered |

## kiln schema

Write the JSON Schema of the scene format (NSGo Game sceneformat) to stdout.

```sh
kiln schema
```

No flags.

## kiln help

Show the commands, or one command's flags.

```sh
kiln help [command]
```

No flags.
