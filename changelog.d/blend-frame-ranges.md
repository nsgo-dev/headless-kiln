### Fixed

- `.blend` import reports a scene or action whose frame range no Blender scene has, or whose clips or changing meshes run over more frames than kiln keeps, instead of using all memory or never finishing, and runs an unbaked simulation once a frame when nothing but the frame changes it (#3373 by @houko)
