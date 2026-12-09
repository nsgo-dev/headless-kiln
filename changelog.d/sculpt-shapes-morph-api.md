### Changed

- Bump NSGo Game for `Drawable.SetMorphTargets`, published schemas with descriptions and its check of 3D state clips (#134 by @houko).
- Attach sculpt `shapes:` to the sculpt's drawable as morph targets, so NSGo Game's exporter writes them; the `.glb` holds the same targets with its accessors in a different order (#134 by @houko).
- Print NSGo Game's own published schemas, with its descriptions, for `kiln schema material`, `animation` and `cutscene` (#134 by @houko).
- Keep 3D `state` clips, which NSGo Game's player now refuses when nothing plays them, as `anim-unsupported` warnings rather than errors (#134 by @houko).
