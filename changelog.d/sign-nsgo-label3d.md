### Added

- Add `kiln gen mesh sign -engine nsgo`, which writes the sign with a blank face and `<stem>.scene.yaml`, an NSGo Game prefab whose `label3d` children draw `-text` in `-fg-color` over each display face, fitted to the baked text's box, with `-font` choosing the font, so a game can translate or change it. (#2691 by @houko)
