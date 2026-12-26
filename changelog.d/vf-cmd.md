### Changed

- The 13 generators outside `gen mesh` and `gen tex` that picked their variant with `-preset`, `bullets`, `cardtable`, `cues`, `emitter`, `enginesound`, `gen tex cookie`, `grass`, `pbrtex`, `rock`, `skybox`, `terrain`, `terraintile` and `tree`, take it with `-style`, or `rock` with `-type`, `shader` takes its matcap material with `-finish` and `touchkit` its starter layout with `-layout`; `-preset` answers with the new name, and tools whose `-preset` is a bundle of settings for their input keep it (#3304 by @houko)
