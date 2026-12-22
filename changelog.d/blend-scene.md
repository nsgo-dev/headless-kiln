### Added

- Carry a `.blend` scene's actions and NLA strips as clips, its cameras, sun, point and spot lights and its collection instances into `kiln convert` and `import`, as Blender's glTF exporter writes them, and take `.blend` files as animation sources (#2830 by @houko)
- Pose a `.blend` model as Blender shows it at the frame it was saved on with `-pose current`, its active action over the unmuted NLA tracks, and have `kiln import` write a cutscene that loops the file's active actions (#2830 by @houko)
