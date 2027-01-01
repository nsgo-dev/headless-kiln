### Added

- `fur` in a sculpt file, on the document or a material, grows real fur that the rig, the clips and the morph targets move, in one draw call; the fox recipe wears it (#3704 by @houko)
- `kiln fur -material`, `-bare`, `-bone` and `-clump` choose what is furry and how the strands gather, from an even plush to shaggy (#3704 by @houko)
- `kiln rig`, `kiln lodgen` and `kiln mesh -lods` carry a coat of fur along, with fewer shells at each level and none at the last (#3704 by @houko)
- `kiln glbopt` and `kiln optimize` keep the shells of a coat of fur whole and in order, so that it still sorts, thins and renders as one (#3704 by @houko)

### Changed

- `kiln fur` adds the fur to the input model as one primitive with one material, in the model's own colours, and keeps its rig, morph targets and clips; `-format layers` writes the separate shells of before (#3704 by @houko)
- `kiln fur` grows no fur on eyes, noses, claws, clothes and glossy parts, shortens it beside them, on thin parts and above the floor, and picks its number of shells to suit `-budget` (#3704 by @houko)
