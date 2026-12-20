### Added

- Add `kiln audiopack -captions`, which writes an NSGo Game `.sound.yaml` caption (key, kind, minInterval) and an English string table for every packed sound from a `-captions-table` or from captions derived from file names and flagged for review, merges the text into a `kiln localize` table with `-captions-merge`, and reports missing, derived, too-long and duplicate-key captions, loops without a repeat interval and unused table entries. (#2565 by @houko)
