### Fixed

- `.blend` import samples an action whose range starts or ends between frames at whole frames, as Blender's glTF exporter does, so CONSTANT keys switch on their frame and the clip no longer ends up to a frame early (#3346 by @houko)
