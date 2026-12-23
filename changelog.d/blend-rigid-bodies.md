### Added

- `.blend` import plays baked rigid body caches in the `simulation` clip, and `import` turns unbaked rigid bodies and constraints into NSGo Game `body3d`, `collider3d` and `joint3d` objects (#2932 by @houko)
- `kiln rigidbody` bakes a `.blend` file's rigid body world, its bodies, constraints and world settings, when no `-bodies` file is given (#2932 by @houko)
