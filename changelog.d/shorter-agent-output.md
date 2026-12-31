### Added

- Take `-full` on every command: it lists every finding on its own line and, with `-h`, prints the whole help (#3626 by @houko)
- Explain one topic or flag with `kiln help render shadows` or `kiln render -h spp` (#3626 by @houko)
- Print one part of a format with `kiln spec scene light` or `kiln spec sculpt tube` (#3626 by @houko)
- Warn when a `rot` or `angle` of a sculpt, CAD or assembly file looks written in degrees (#3626 by @houko)

### Changed

- Group findings of one kind under one explanation, errors first, and count notes instead of printing them (#3626 by @houko)
- Show examples, the usual flags and the names of the rest in `-h` of commands with a long help (#3626 by @houko)
- Start `kiln spec <format>` with an example and the names of its keys; `-full` prints the whole reference (#3626 by @houko)
- Stop `kiln check` warning about CAD parts sunk into each other and near-gaps between parts of one connected body (#3626 by @houko)
- Note rather than warn about sculpt detail finer than the mesh when a normal map is baked (#3626 by @houko)

### Fixed

- Name Kiln's key, value, flag or command, and how to write it, for the words of Blender, OpenSCAD and glTF (#3626 by @houko)
- Say what a vector, a unit or a colour should look like instead of a YAML type error (#3626 by @houko)
