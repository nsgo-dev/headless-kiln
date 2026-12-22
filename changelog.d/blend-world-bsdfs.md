### Added

- Convert `.blend` worlds, lights, displacement, volumes and the remaining BSDFs as Cycles renders them: the world baked into a `.world.hdr` sidecar with Environment and Sky Textures, light node trees scaling light colour and power, true displacement moving vertices and bump displacement perturbing normals, volume absorption as KHR_materials_volume, and Sheen, Translucent and Subsurface Scattering as glTF's sheen, diffuse transmission and subsurface, with Toon, Hair, EEVEE Specular, Holdout and Ray Portal approximated and reported (#2806 by @houko)
