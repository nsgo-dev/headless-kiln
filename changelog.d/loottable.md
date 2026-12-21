### Added

- Add `kiln loottable`, which writes an NSGo Game loot document from drop tables with rarity tiers, target percentages converted exactly to integer weights, quantity ranges, nested tables, guaranteed drops and pity rules, checks item IDs against an inventory catalog, and with `-simulate` rolls it on NSGo Game's own `loot.Roller` with a fixed seed to report each entry's observed rate against its pity-adjusted expectation and 95% interval, pity triggers and rolls to the first legendary, with an expected-versus-observed chart per rarity (#2708 by @houko).
