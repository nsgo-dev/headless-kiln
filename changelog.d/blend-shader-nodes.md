### Added

- Convert `.blend` materials from their shader node trees as Cycles renders them, folding constant parts to glTF factors and baking the rest over the render UV map into base colour, alpha, metallic-roughness, normal, emission, coat, sheen and transmission maps, with Principled BSDF coat, sheen, transmission, IOR, specular, anisotropy, thin film and subsurface written as KHR material extensions, 49 node kinds evaluated besides groups and reroutes, and `-bake-size` on `convert` and `import` to set the map size (#2804 by @houko)
