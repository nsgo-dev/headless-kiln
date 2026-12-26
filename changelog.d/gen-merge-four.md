### Changed

- Merge `kiln stairs` with `kiln gen mesh stairs`, which keeps the types, landings, railings and collider of the former and adds `-steps N`, `-support solid|none`, `-base-color` and `-rail-color`; `-layout l-turn` and `u-turn` are `-type l-shaped` and `u-shaped` with `-turn left` (#3444 by @houko)
- Merge `kiln mech` with `kiln gen mesh mech`, which keeps the limb nodes and weapons of the former and adds `-torso-width`, `-torso-yaw`, `-leg-length`, `-arm-length`, `-weapon-scale`, `-segments` and the armor, frame, visor and accent colors; `-style loader` is `-type industrial` and `spider` is `spider-walker` (#3444 by @houko)
- Merge `kiln noise` with `kiln gen tex noise`, which keeps the types and channel packing of the former and adds `voronoi-color`, `-width`, `-height`, `-lacunarity`, `-gain`, `-color1` and `-color2`; `voronoi-f1` is `voronoi` (#3444 by @houko)
- Merge `kiln flipbook` with `kiln gen tex flipbook`, which keeps the effects, loops and normal maps of the former and adds `shockwave` and `portal`; `-cols` and `-rows` are `-grid CxR`, `spark` is `sparks` and `flame` is `fire` (#3444 by @houko)
- Make `kiln gen mesh stairs`, `gen mesh mech`, `gen tex noise` and `gen tex flipbook` build what the former top-level commands built, with their defaults, and `gen tex noise -json` report `width` and `height` instead of `size` (#3444 by @houko)

### Removed

- Remove `kiln stairs`, `kiln mech`, `kiln noise` and `kiln flipbook`, which exit 2 with the `kiln gen` command to run instead (#3444 by @houko)
