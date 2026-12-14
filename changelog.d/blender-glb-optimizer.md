### Added

- Add `kiln glbopt` to merge static GLB primitives sharing identical PBR materials into minimal draw calls, deduplicate vertices within epsilon while preserving hard edges and UV seams, strip degenerate triangles and optional attributes (`-strip-uv2`, `-strip-colors`, `-strip-tangents`), optimize vertex-cache locality with before/after ACMR, and enforce `-max-draw-calls` and `-max-kb` production budgets.
