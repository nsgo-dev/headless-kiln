### Added

- Add `kiln hidemask`, which finds the body faces each outfit covers in every sampled pose (rest, every clip or one clip, skinning outfits by joint name) and writes them as a per-outfit `_HIDE` bitmask vertex attribute, optionally a COLOR_0 channel and a sidecar of hidden faces, and let `kiln mask -attr _HIDE -bit N[,M]` remove them (#2314 by @houko).
