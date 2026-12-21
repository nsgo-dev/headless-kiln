### Added

- Add `kiln cad -bake-ao` (with `-ao-size`, `-ao-samples`, `-ao-distance`, and `-ao-strength`) to bake per-part raytraced geometric crevice ambient occlusion into embedded `.glb` occlusion/ORM maps, compositing cleanly with `materials.<name>.texture` procedural ORM maps while keeping untextured scalar metallic/roughness factors and the default fast path unchanged (#2764)
