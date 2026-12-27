### Changed

- `kiln check` warns of triangles without area and vertices that are not finite in a model file, which `-no-degenerate` still makes an error (#3517 by @houko)
- `kiln check` on a model that passes ends with a line of what it checked and what it did not, with the flags that add it, also in `-json` as `checked` and `notChecked` (#3517 by @houko)
