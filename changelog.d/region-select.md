### Added

- Add face selectors to `kiln meshextrude` and `kiln inset` (`-faces`): normal cone, material, vertex group, box, sphere and connected flat region grown from a point, joined with `&`, `|` and `!` (#2712 by @houko)
- Add `-region` to `kiln meshextrude` and `kiln inset`, extruding or insetting each connected patch of selected faces as one region with walls or a ring only along its outline, and `-width` in metres for a selector inset, refusing a width or depth that would turn faces inside out (#2712 by @houko)
