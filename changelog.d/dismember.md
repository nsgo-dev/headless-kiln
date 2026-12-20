### Added

- Add `kiln dismember`, which splits a skinned character at chosen joints (`-cuts`, or `-cuts auto` from the humanoid mapping) into limb pieces on their own nodes, still skinned to the same skeleton, caps both sides of each cut with a hidden-by-default stump cap in a `stump_flesh` material, writes a manifest of nodes, bones and suggested ragdoll physics per cut, and with `-pieces` writes each limb as a standalone `.glb` re-rooted at its cut joint. (#2549 by @houko)
