### Fixed

- `.fbx` files open in Blender 5.2's default importer every time, where some, such as skinned rigs, were refused with "Bad DEFLATE data" (#3590 by @houko)
- `.fbx` files carry metallic and opacity as a Standard Surface shader beside the Phong material, so Blender's default importer no longer reads every material as non-metallic and opaque (#3590 by @houko)
- `.fbx` files keep a metallic-roughness map as a roughness and a metallic map, where they had only its mean (#3590 by @houko)
