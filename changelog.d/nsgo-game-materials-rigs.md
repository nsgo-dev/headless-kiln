### Added

- `kiln retarget -map` and `-from-map` take NSGo Game quadruped and custom-profile bone maps, such as the ones `kiln rig -map-out` writes, and carry their roles and the chains both maps name (#3181 by @houko)

### Changed

- `kiln material -engine nsgo` writes clear coat, transmission and sheen maps, a toon look's rim colour, an emission brighter than 1 as `emissiveStrength` instead of a white emission map, and each map's own clamp or repeat (#3181 by @houko)
- Kiln draws a toon look's rim colour on its toon parts (#3181 by @houko)
- `kiln gen kit floorplan -engine nsgo` lights its windows through `emissiveStrength` and no longer writes `<stem>.emissive.png` (#3181 by @houko)
- `kiln collision -ragdoll -engine nsgo` limits each swing-twist joint's swings around the bone's own swing axis and keeps touching bodies apart with `collisionIgnore3d` instead of free `sixDof` joints (#3181 by @houko)
- `kiln surfacetype` writes each collision node's surface name into `extras.collider.surface`, which NSGo Game gives that part of a body (#3181 by @houko)
- `kiln retargetmap -map-out` maps shoulders, toes, fingers, jaw and eyes to NSGo Game's humanoid roles instead of chains (#3181 by @houko)
- `kiln export -usd-material materialx` writes a material's specular lobe and clear coat maps (#3181 by @houko)
