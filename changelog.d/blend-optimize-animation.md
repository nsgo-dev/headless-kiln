### Changed

- `.blend` conversion thins its animation channels as Blender's glTF exporter does with Optimize Animation Size on: channels that hold within 1e-4 keep only their first and last keys, an object's unkeyed transforms that hold are left out, and a one-frame action writes one key, with STEP and LINEAR chosen by the exporter's rules (#2808 by @houko)
