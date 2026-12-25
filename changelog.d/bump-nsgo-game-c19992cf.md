### Changed

- Exported `.glb` files keep each mesh's own name apart from its node's and store byte-identical vertex and index data once, so a `-unwrap-uv` UV set that repeats the first takes no space (#3306 by @houko)
