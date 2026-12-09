### Fixed

- Report an unknown key in sculpt, assembly and reference files on its line and column with the key it likely means instead of a Go type name, suggest the key for a misspelt CAD part, op or selector key, and point scene `position`, `rotation` and `scale` to `x`/`y`/`posZ`, `rotX`… and `scaleX`… (#107 by @houko).
- Report a sculpt vector with the wrong number of values on its line without hiding the file's other errors (#107 by @houko).
- Write CAD schema error field paths as `parts[0].heigth` instead of `["parts[0]"].heigth` (#107 by @houko).
