### Added

- `kiln import` stages a `.blend` file's own scene as Cycles renders it with `-look blend`, the default for a file with a world, camera, light, light probe or speaker: its world as the scene's hdr sky and its volume or mist pass as fog, its view transform, exposure and gamma, its unit scale and frame range, and its cameras with depth of field, lights with temperature, exposure, cones, sun angle, area shapes and light and shadow linking, sphere and volume light probes, and speakers as sound emitters with their sounds written beside the scene (#2807 by @houko)

### Fixed

- A `.blend` material's Normal Map node no longer reports its displaced base normal on a mesh nothing displaces (#2807 by @houko)
