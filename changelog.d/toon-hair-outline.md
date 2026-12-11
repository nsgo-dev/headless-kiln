### Fixed

- Keep screen-space toon outlines at their width with `-ss`, instead of thinning them by the supersampling factor until they broke up along hair and other thin parts (#PR by @houko).
- Paint `kiln mesh -toon`'s angel ring as a soft band at one height round the crown, broken by the hair's painted strands, instead of a saw-toothed zigzag (#PR by @houko).
- Light all-toon scenes in the studio rig with a dim key and fill and no back rim, so toon skin keeps its painted colour instead of clipping to a flat pink (#PR by @houko).
