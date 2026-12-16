### Added

- Add `kiln ragdoll`, Blender's rigid body per bone baked to keyframes: simulate a rigged character as the ragdoll `kiln collision -ragdoll` fits (from `-rig` or on the fly) and bake its fall into a new clip of bone rotations and root translation, starting at rest or from a clip's pose and velocities (`-from-clip`, `-from-time`, `-blend-in`), hit by `-impulse`, landing on `-ground` and `-colliders`, optionally powered toward the source pose by `-motor` (#2176 by @houko).
