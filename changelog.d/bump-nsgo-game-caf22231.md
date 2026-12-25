### Changed

- glTF materials whose maps all read `TEXCOORD_1` keep their shadows and clear coat (#3387 by @houko)
- Path-traced renders read each glTF texture from its own UV set and turn it by its `KHR_texture_transform` rotation (#3387 by @houko)
- Exported `.glb` files name a texture's UV set as core `texCoord`, which viewers without `KHR_texture_transform` read (#3387 by @houko)
- Models moved by morph targets are framed, culled and instanced at their morphed shape rather than their rest shape (#3387 by @houko)
