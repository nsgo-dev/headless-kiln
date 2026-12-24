### Fixed

- `kiln convert` writes a `.blend` file that draws nothing, such as a camera-only scene or the 2D Animation, Storyboarding, VFX and Video Editing templates, as a GLB of its nodes, cameras and lights as Blender's exporter does, instead of failing (#3212 by @houko)
