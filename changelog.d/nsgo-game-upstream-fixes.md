### Changed

- Subdivide skinned parts with NSGo Game's skinned Loop subdivision, smoothing joint weights so seams between rigid pieces stay closed when posed. (#72 by @houko)
- Make `kiln sculpt -color-texture auto` bake a boned sculpt's colours only for `aoDarken`, since NSGo Game now draws vertex colours on skinned parts. (#72 by @houko)

### Removed

- Remove the `anim-model-joint` and `sculpt-skin-colors` warnings, which NSGo Game's node-path joints and skinned vertex colours made obsolete. (#72 by @houko)
