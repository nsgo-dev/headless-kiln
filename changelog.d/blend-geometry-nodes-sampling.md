### Added

- `.blend` Geometry Nodes modifiers evaluate Geometry Proximity, Sample Nearest, Sample Nearest Surface, Raycast and Sample UV Surface as Blender 5.2 does (#2815 by @houko)

### Fixed

- A `.blend` Geometry Nodes modifier evaluates all its attribute outputs before storing any, so an output named after a built-in attribute such as position no longer changes the others (#2815 by @houko)
