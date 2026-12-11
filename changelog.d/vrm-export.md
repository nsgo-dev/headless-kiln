### Added

- Add `kiln vrm`, writing a rigged humanoid as a VRM 1.0 avatar with its bone map, expressions, spring bones and MToon materials (#214 by @houko).
- Add `kiln mesh -add-shapes vrm`, VRM's 17 expressions for a face painted on a generated character's texture (#214 by @houko).
- Write `kiln rig -chains` hair and skirt chains as `VRMC_springBone` springs with colliders, kept by `kiln mesh` (#214 by @houko).

### Fixed

- Keep a skirt's chain weights off the legs in `kiln rig`, cutting skirt-to-leg weight bleed without joining a chain's root to its tip (#214 by @houko).
- Smooth `kiln rig`'s clavicle weights across layered sleeves, which tore when the arm lifted (#214 by @houko).
