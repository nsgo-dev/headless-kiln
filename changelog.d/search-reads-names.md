### Added

- Search in Chinese with `kiln help -search` and `kiln gen -search`, which read about 100 common terms as English and otherwise say that English works best (#3480 by @houko)
- `kiln gen -search` also finds the commands that make sound, UI and 2D art, places and skies, such as `kiln sfx` and `kiln uikit`, and each search names the other as the next step, `next` with `-json` (#3480 by @houko)

### Changed

- List 2D art and UI, and sound and music, in groups of their own in `kiln help`, and `budgetfit`, `clothproxy` and `colorcycle` with the commands they work beside (#3480 by @houko)
- Say in the summaries what `clip`, `cad`, `glbopt` and `meshdecimate` are for first, and in those of `modular` and `gen kit arch` when to use the other (#3480 by @houko)

### Fixed

- `kiln help -search` finds every generator by its own name, such as `car` and `table`, and ranks `texheight2normal`, `bakemaps`, `meshdecimate`, `glbopt`, `lodgen` and `cad` in the top three for the tasks they do (#3480 by @houko)
- `kiln help` prints no space before a comma where a parenthesis was left out, and no default of a flag twice (#3480 by @houko)
