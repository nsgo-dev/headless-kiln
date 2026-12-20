### Added

- Add `kiln movelist`, which turns a fighting game's move list in numpad notation (`236P`, `623K`, `41236HS`, charge `[4]6P`, dash `66`, chords `P+K`, target combos) into an NSGo Game `fighting.MoveSet` its `Recognizer` runs for either facing, draws a command-list sheet of direction arrows and buttons in `kiln prompts`' styles, and with `-framedata` reports moves and `kiln framedata` clips that do not match, with JUnit or SARIF reports (#2702 by @houko).
