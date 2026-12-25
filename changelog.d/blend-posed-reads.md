### Fixed

- `.blend` import poses a mesh whose modifiers read a moving object, constraint or bone with them where they are at the posed frame, as Blender's glTF export does, not where the file was saved (#3382 by @houko)
