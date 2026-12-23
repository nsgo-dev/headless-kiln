### Added

- `kiln import` stages a `.blend` file's volume objects as fog volumes of the scene file, filled with their density grids from OpenVDB files beside the `.blend`, packed in it or in numbered sequences, or from Mesh to Volume and Volume Displace modifiers, and shaded by their Principled Volume (#3165 by @houko)
- Blender's Volume to Mesh modifier meshes OpenVDB grids by name, with adaptivity, and grids that Volume Displace modifiers move (#3165 by @houko)
