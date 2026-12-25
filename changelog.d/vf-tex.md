### Changed

- The 30 texture generators that picked their variant with `-preset`, such as `gen tex felt`, `shingle`, `copper`, `diamond` and `sky`, take it with `-style`, and `gen tex ceramic` takes its tile colour styles (`white-subway` and the rest) with `-style` too; `-preset` answers with `-preset is now -style` (#3303 by @houko)
- The 21 texture generators whose `-preset` picked a colour scheme next to their variant, such as `gen tex leather`, `knurl`, `carpet`, `marble`, `wood` and `roof`, take it with `-finish`; `gen tex circuitry`'s 45-degree chip boards are `-board` and `gen tex water`'s loop-animatable normal maps `-wave-normal`, and each old `-preset` answers with its new name (#3303 by @houko)
