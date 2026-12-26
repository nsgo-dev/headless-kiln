### Changed

- `-o` of a `gen tex` kind that makes a set of maps is a folder of `albedo.png`, `normal.png` and so on, or a .png path for the albedo with the others beside it as `x_normal.png`; `-o x` no longer writes `x_albedo.png` but a folder `x`, and `-o x.png` no longer makes a folder named `x.png` (#3453 by @houko)
- `-o` of a `gen tex` kind that makes one image has to end in .png, and another path exits 2 (#3453 by @houko)
- `gen tex bake`, `causticloop`, `decalgen`, `skybox`, `trimpack` and `shader` take `-o` in place of `-out-dir`, which exits 2 and names it (#3453 by @houko)
