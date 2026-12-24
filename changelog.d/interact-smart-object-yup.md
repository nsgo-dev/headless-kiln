### Changed

- `kiln interact -engine nsgo` writes smart object slots in glTF's Y-up axes for NSGo Game's `ExtractSmartObjects3D` and `PopulateSmartObjects3D`: `offset` is X and the height, `offsetZ` is Z, and `contact` and `handIK` are glTF (x, y, z), so game code that read the old ground-plane axes must change (#3241 by @houko)
