### Added

- `.blend` import samples BMP, TIFF, WebP, TGA, DDS and Photoshop images in Displace, Wave, Warp and Vertex Weight textures and in the geometry nodes Image Texture node, through the same loader materials use, and reports an image file that is not there, which samples as zero as in Blender (#3099 by @houko)

### Fixed

- `.blend` import reads a 16-bit TIFF of associated alpha as the premultiplied values the file stores, as Blender does, rather than dividing its alpha out twice (#3099 by @houko)
