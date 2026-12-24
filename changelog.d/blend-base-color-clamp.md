### Fixed

- A `.blend` material whose constant base colour is above 1, such as from a Blackbody or an RGB node, converts with the colour clamped to [0, 1] as Blender's exporter clamps it, instead of failing the whole conversion (#3205 by @houko)
