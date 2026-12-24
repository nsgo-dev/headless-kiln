### Added

- `kiln cropset` also writes `cropset.crops.yaml`, NSGo Game's crops document with each crop's frames by stage and withered frame (#3222 by @houko)
- `kiln uiscreens` and the NSGo Game UI theme give sliders, scrollbars, toggles and progress bars their track, fill, thumb, knob and check parts, and switch toggles a `switch` variation (#3222 by @houko)
- `kiln cardface` takes a card's text, flavor, attributes and art from its NSGo Game deck definition, with `flavor` and `attrs.<name>` layout fields (#3222 by @houko)
- The lit sprite preview (`kiln texspritelight`) draws a specular highlight from the specular map (#3222 by @houko)
- `kiln touchkit` writes a touch layout skinned with the kit's atlas (#3222 by @houko)

### Changed

- Sprite shape scenes get one NSGo Game `chain` collider per spline (#3222 by @houko)
- The `flower` and `wave` bullet presets are one NSGo Game pattern each, and the wave sweeps at exactly its period (#3222 by @houko)
- The jump check presses down (and jump when the config asks) to drop through platforms and dashes only in the config's dash directions (#3222 by @houko)
- Sprite-sheet keying uses NSGo Game's chroma key edge unmixing (#3222 by @houko)
- Skeleton event payloads are written as the event's string value (#3222 by @houko)
- Aseprite state scenes draw each frame about its own pivot instead of a fixed origin (#3222 by @houko)
- Repeating parallax layers are one sprite each (#3222 by @houko)
- Stroke scenes write a layer's opacity on the layer and transparent black as `#00000000` (#3222 by @houko)
- Dynamic sprite physics bodies and shatter shards collide on every piece, not their convex hull (#3222 by @houko)
