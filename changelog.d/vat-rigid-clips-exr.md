### Added

- Add `kiln vat -mode rigid` to bake rigid pieces (rigidbody, fracture and destruct output, node animation) into per-piece pivot position and rotation quaternion textures, with each vertex's piece index and pivot in `UV2` and `UV3` (#2286 by @houko).
- Add `kiln vat -clips` to stack several clips into one texture, with a clip table (start row, frame count, fps, duration, loop) in `vat.json` (#2286 by @houko).
- Add `kiln vat -format png8|png16|exr-half|exr-float`, and a `decode` block in `vat.json` that spells out the texture layout and decoding maths for the bundle (#2286 by @houko).
