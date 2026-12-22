### Added

- Evaluate a .blend file's object and bone constraints on import, in stack order after the animation and drivers at their animated influence, in the posed scene and baked into every clip, matching Blender 5.2 for the copy, limit, tracking, Child Of, Transformation, Action, Armature, Shrinkwrap and Geometry Attribute constraints and approximating IK (#2809 by @houko)

### Fixed

- Keep a connected bone's head on its parent's tail when a .blend file keys its location, as Blender does (#2809 by @houko)
