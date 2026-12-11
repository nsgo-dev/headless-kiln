### Fixed

- `kiln rig` no longer binds a flap of a skirt the hand touches to the hand as a held prop, which stretched it into blades in clips (#243 by @houko).
- `kiln mesh -lods` and `kiln character` write `MSFT_lod` again for characters with painted-face decals, which now switch with the body (#243 by @houko).
- Coarser LOD levels keep the face decals' expressions, so a painted face still blinks and speaks at a distance instead of freezing, while the body's coarser levels carry no morph targets (#243, #244 by @houko).
