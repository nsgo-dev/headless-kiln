### Fixed

- `.blend` import writes a skinned mesh under its object's name and parent, such as the armature object, as Blender's glTF exporter does, instead of as a `<name>_skin` scene root beside an empty `<name>_skin_transform` node (#3005 by @houko)
