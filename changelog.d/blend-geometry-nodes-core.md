### Added

- `.blend` conversion evaluates Geometry Nodes modifiers with kiln's own node evaluator: nested groups, modifier inputs as values or attributes, fields on every mesh domain with Blender's domain interpolation and implicit conversions, and the Position, Normal, Index, ID and Named Attribute inputs, storing the group's outputs as attributes (#2813 by @houko)
