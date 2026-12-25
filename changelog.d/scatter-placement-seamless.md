### Changed

- `kiln scatter -engine nsgo` names each density map by its file beside the placement, which NSGo Game loads itself, writes `tiltMax` and `sink` as the placement's `tilt` and `heightOffset` instead of dropping them, and reports every layer's streamed cells as seamless, as NSGo Game now samples them (#3291 by @houko).
