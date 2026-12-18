### Added

- Add `kiln budgetfit`, which reduces a GLB until it fits each `-profile` budget (materials and atlas, textures, skin influences and bones, morphs, then decimation), keeps its clips and events, and writes one GLB and step-by-step report per profile (#2324 by @houko).

### Changed

- `kiln glbbudget` and `kiln preflight` read one platform budget table, both accepting `mobile`, `web`, `vr`, `nsgo`, `desktop`, `console` and `hero`; preflight takes glbbudget's draw call, texture size and bone limits where they differed, and glbbudget checks bone influences per vertex (`-max-influences`) (#2324 by @houko).
