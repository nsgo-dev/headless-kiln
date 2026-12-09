### Added

- CAD files can declare `up: z` to be read +Z up, as CAD tools and Blender write them; kiln stands the result up for export (#101 by @houko).
- `axis: x|y|z` lays a CAD cylinder, cone or pipe along another axis (#101 by @houko).
- `frame: world` on a CAD op places the part first, so boolean tools are written where the part ends up (#101 by @houko).
- A CAD sweep takes `radius` for a circular profile and an `arc` or `ellipse` path (#101 by @houko).
- CAD patterns repeat a part on a `grid` or at a list of `points` (#101 by @houko).
