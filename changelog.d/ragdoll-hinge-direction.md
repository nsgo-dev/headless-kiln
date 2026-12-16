### Fixed

- Stop `kiln ragdoll` from folding knees and elbows backwards: `kiln collision -ragdoll` records each hinge's signed `bend` range about its flexion axis, and rigs without it keep their symmetric hinges (#2180 by @houko).
