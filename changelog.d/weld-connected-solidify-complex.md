### Added

- Add Blender's Weld Connected mode as `kiln weld -mode connected` and `kiln meshweld -mode connected`, merging only along edges shorter than the distance so touching shells stay apart, and Solidify Complex mode as `kiln solidify -mode complex`, which keeps the wall thickness and closes the shell where three or more faces share an edge (#2233 by @houko).
