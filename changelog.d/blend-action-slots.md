### Added

- `.blend` import writes each further slot an object, armature or shape keys play an action through as a clip of its own named after the action and the slot, as Blender's glTF exporter does (#3100 by @houko)

### Fixed

- `.blend` import samples a shape key clip over the shape keys' NLA tracks, as Blender's glTF exporter does (#3100 by @houko)
