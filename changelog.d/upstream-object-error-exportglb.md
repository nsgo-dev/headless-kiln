### Changed

- Write `kiln export`, `mesh`, `sculpt`, `texture`, `bakemaps`, `assemble` and `cad` GLBs that need skins, PBR maps, unlit or transmissive materials with NSGo Game's `scenemodel.ExportGLB`, which now writes them together with animation clips and cameras: identity layer nodes are left out, so a layer's objects become the scene's roots, and objects with the same parts and materials share one glTF mesh (#PR by @houko).
