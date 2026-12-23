### Fixed

- `.blend` import keeps every empty, speaker and light probe as a node with its name, parent, transform and animation, as Blender's glTF exporter does, so attachment points and sockets survive conversion (#3058 by @houko)
