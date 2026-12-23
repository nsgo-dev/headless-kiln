### Added

- String to Curves without a font falls back to Go Regular in place of Blender's built-in font, as text objects do, with a warning that its glyphs and widths differ (#3008 by @houko).

### Fixed

- Warnings raised while Geometry Nodes modifiers are evaluated, such as a String to Curves font being replaced, now reach the `.blend` import report (#3008 by @houko).
