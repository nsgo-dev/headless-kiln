### Fixed

- Guess `kiln retarget` bone maps for Mixamo arms and legs and for `pelvis`, `thigh_l` and `shin_l` bones such as the skinned template's, by bumping NSGo Game (#158 by @houko).
- Warn with `retarget-dropped-channel`, and list the bones under `dropped`, when `kiln retarget` source clips move bones that map to no humanoid role or to one the target lacks, instead of reporting ok with those channels silently lost (#158 by @houko).
