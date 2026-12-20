### Added

- Add `kiln mergeset`: draw a merge-2 game's item art in NSGo Game's mergegame terms, per chain a ladder of tiers from built-in plant, coin, gem, potion and star themes whose icons grow in size, detail and value, a generator chain per chain whose levels drop its low tiers, and optional order-board and crate frames, in flat or pixel style, in a TexturePacker atlas whose frame names are the tier IDs; write the chains and generators YAML `mergegame.Parse` and `mergegame.ParseGenerators` read; and draw a sample board filled by tapping the generators with `Board.Tap`. (#2700 by @houko)
