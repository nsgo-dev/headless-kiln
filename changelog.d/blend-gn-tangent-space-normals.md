### Added

- Evaluate Set Mesh Normal's Tangent Space mode in `.blend` files, storing the normals in each corner's fan and marking the edges that split fans as Blender does (#2815 by @houko)

### Fixed

- Set Shade Smooth leaves out the sharp face or edge attribute when nothing is sharp, and corner normals follow custom normals a Set Mesh Normal node stores on the corners (#2815 by @houko)
