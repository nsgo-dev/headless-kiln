### Added

- Imported `.blend` IK constraints follow the target's rotation (Rotation, alone or with Location, at its weights) as Blender does (#3025 by @houko)

### Fixed

- Imported `.blend` IK constraints match Blender with a pole target at an influence below 1, on bones free about one axis posed away from their rest, and when a step reaches one IK limit, where the other bones take up what the limit holds back (#3025 by @houko)
