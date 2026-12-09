### Changed

- Render `-format png16`, `hdr` and `exr` and `-tonemap falsecolor` on the GPU under `-device gpu` and `auto`, and take `deviceBackend` from the GPU's reported graphics API. (#87 by @houko)
