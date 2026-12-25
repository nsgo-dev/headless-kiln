### Fixed

- `kiln clothsim` no longer stretches pinned cloth more the finer its `-resolution`: on `-device cpu` and `gpu` every free vertex is tethered to the nearest pin of each of up to four groups of pins at most 2% past its rest distance, or as far as `-tear-threshold` when tearing, so a hanging 2.2 m curtain stays within 2% of its height from 24x24 to 256x256, where it used to reach 14.7 m, and pinned cloth gives new `-device cpu` output (#3141 by @houko)
