### Added

- Add `kiln manifold` to audit GLB meshes for manifoldness and watertightness (boundary edges, non-manifold edges, inconsistent winding, degenerate and duplicate triangles, NaN/Inf vertices, connected shells, Euler characteristic, and signed volume) and optionally strip degenerate and duplicate triangles into a repaired `.glb`.
