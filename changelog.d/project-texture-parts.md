### Added

- `kiln project -fill texture` fills from a generated model's own texture read through its source UVs, `-delight` removes the lighting baked into it, and its colours are matched to the concept art's. (#213 by @houko)
- `kiln project -parts` splits a character into hair, skin, face, eyes and cloth, paints and registers each part from its own pixels, and moves hair colour off the jaw and neck; `-face-density` gives the face more texels. (#213 by @houko)
- `kiln project -flatten` takes a strength, and concept images are sampled bicubically. (#213 by @houko)
