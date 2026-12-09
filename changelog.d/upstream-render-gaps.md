### Changed

- Render decal normal maps, `label3d` and `sprite3d`, material `blend` (`lighter`, `multiply`, `screen`) and `vertexColors` on CSG parts, and `environment.autoExposure`, which NSGo Game now draws, so `unrendered-field` no longer flags them; it still flags a 3D `blend` mode drawn as alpha blending. Auto exposure converges on each frame, on the 8-bit and `-format png16` paths alike (#82 by @houko).
- Place a 2D sprite's missing atlas and missing frame from NSGo Game's typed errors instead of matching their messages (#82 by @houko).
