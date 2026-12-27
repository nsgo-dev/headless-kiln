### Fixed

- `kiln gen mesh` writes no triangle without an area in any style, so generated models pass `kiln check -no-degenerate` (#3522 by @houko)
- `kiln gen mesh crypt` keeps its stones, trims and metals off one another's planes in every style, so none of them flickers (#3522 by @houko)
- About 60 more styles of `kiln gen mesh`, from `arch` and `bank` to `stagecurtain` and `tavernbar`, no longer z-fight over a large part of what is seen (#3522 by @houko)
