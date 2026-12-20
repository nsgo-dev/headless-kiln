### Added

- Write NSGo Game tint materials from `kiln tintmask`: `nsgo/kiln_tint.wgsl` and one `nsgo/<model>_<palette>.material.yaml` per palette binding the tint base, mask and channel colours, lit by the shader's own light (`tint_light_dir`, `tint_ambient`, 1 for unlit). (#2665 by @houko)
