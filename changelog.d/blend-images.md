### Added

- `.blend` materials read UDIM images, splitting each into a material per tile as Blender's glTF exporter does, image sequences at the scene's frame, and the blank, UV grid and colour grid images Blender generates (#2802 by @houko)
- `.blend` images are converted from their colour space, Rec.2020, Display P3, ACEScg and the other linear and gamma-encoded spaces Blender offers, with their alpha read straight, premultiplied, channel-packed or ignored as Cycles reads it (#2802 by @houko)
