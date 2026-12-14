### Added

- Add `kiln mataudit` to audit GLB materials for real-time game-engine issues (unused slots, duplicate materials, double-sided opaque shading, opaque `BLEND` modes, non-PBR mid-metallic factors, near-zero roughness spikes, and material slot budgets) and optionally auto-fix, deduplicate, prune, and clamp roughness into a cleaned `.glb`.
