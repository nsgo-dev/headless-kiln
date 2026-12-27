### Added

- `kiln parts filter` takes `-one-mesh`, `-sort` and `-min-tris`, writes every mesh format and warns with `parts-unmatched` when a `-keep` or `-drop` pattern matches nothing (#3503 by @houko)
- `kiln merge -keep-parts` stacks models without joining them, each part keeping its node, name, material and skin (#3503 by @houko)
- `kiln road -mode slab` builds a flat slab with camber, thickness and curbs, and `-style straight`, `s-curve`, `turn90`, `loop` or `bridge` gives any road a built-in path (#3503 by @houko)
- `kiln curve -profile` sweeps curb, guardrail, track, pipe, trench, arch-tunnel, molding or custom `-profile-points` sections, with `-bank` for turns (#3503 by @houko)
- `kiln vcolor -bake dirty` takes `-blur-strength`, `-blur-iterations`, `-clean-angle`, `-dirt-angle`, `-dirt-only`, `-normalize`, `-attr` and `-png` (#3503 by @houko)

### Changed

- `kiln vcolor -bake dirty` bakes Blender's Dirty Vertex Colors, as `dirtyvc` did, instead of the curvature `-bake curvature` gives (#3503 by @houko)
- `kiln morph -pack facial` and `kiln lip -auto-morph` move the face found on the model's head, as `kiln mesh -add-shapes arkit` does, instead of a share of the whole model's bounds, and exit with an error when they find no face (#3503 by @houko)
- `kiln gen -search` and `kiln help -search` lead `house`, `home` and `village` to `gen mesh cabin` and `gen mesh building`, and `several angles` to `views` (#3503 by @houko)

### Removed

- `kiln texdetail`, whose modes `kiln texblur` takes over (#3503 by @houko)
- `kiln meshtransform`, which `kiln pivot -keep-nodes` takes over (#3503 by @houko)
- `kiln seam`, which `kiln meshclean -all` takes over (#3503 by @houko)
- `kiln meshinst`, whose layouts and `-transforms` `kiln array` takes over (#3503 by @houko)
- `kiln meshsubmesh`, which `kiln parts filter -one-mesh` takes over (#3503 by @houko)
- `kiln parts merge`, which `kiln merge -keep-parts` takes over (#3503 by @houko)
- `kiln gen mesh road`, which `kiln road -mode slab` takes over (#3503 by @houko)
- `kiln gen mesh spline`, which `kiln curve -profile` takes over (#3503 by @houko)
- `kiln dirtyvc`, which `kiln vcolor -bake dirty` takes over (#3503 by @houko)

### Fixed

- `kiln merge` and `kiln array` keep the names of the materials they join or repeat (#3503 by @houko)
- `kiln init` says that its character template is made of rigid parts without a skeleton and names `-template skinned` and `kiln rig` for a skinned one (#3503 by @houko)
