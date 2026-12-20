### Added

- Add `kiln localize -font-sidecar <font>[=<locales>]`, which writes the characters the string tables use beside the game's font and points its NSGo Game import sidecar at them with `charsFile`, so the build bakes only those glyphs, with `-font-chars`, `-font-size` and `-font-padding` and a `localize-missing-glyph` warning for characters the font lacks. (#2688 by @houko)
