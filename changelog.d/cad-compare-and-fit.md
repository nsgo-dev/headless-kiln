### Added

- Extend `kiln compare` to `*.cad.yaml`, `*.assembly.yaml` and standalone `.glb`/`.gltf`/`.obj`/`.stl` models with CAD/assembly/glTF part-level over/under attribution, add direct orthographic reference-image flags (`-ref-front`, `-ref-right`/`-ref-side`, `-ref-left`, `-ref-back`, `-ref-top`, `-ref-bottom`, `-ref-height`) to `kiln compare` and `kiln fit`, and extend `kiln fit` to optimize `*.cad.yaml` scalar parameters and numeric part fields with fast deterministic silhouette rasterization and comment-preserving YAML splicing (#60 by @oneo-me).
