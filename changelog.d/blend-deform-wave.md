### Added

- `.blend` import evaluates the Wave modifier, hooks aimed at a bone, warps between bones and the custom falloff curves of hooks and warps, matching where Blender moves each vertex (#2798 by @houko)

### Changed

- `.blend` import evaluates time-dependent modifiers at frame 0 in rest pose, as Blender's glTF exporter does, and at the saved frame with `-pose current` (#2798 by @houko)
