### Added

- Read Blender `.blend` files natively, without Blender, in `kiln convert`, `import` and every command that takes a model file: meshes with Blender's corner normals, Principled BSDF materials with packed or relative images, armature skins and shape keys, laid out as Blender's glTF exporter writes them, with what is left out reported under `dropped` (#2829 by @houko)
