### Added

- Add `kiln export -deform-only` to strip the bones no vertex is weighted to (control, IK target, pole and helper bones) from a rigged `.glb`, reparenting what they held and baking every clip so the remaining joints keep their world motion, with `-keep-bones` for sockets and attach points (#2204 by @houko).
