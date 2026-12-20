### Added

- Add `kiln acoustics -ir`, which writes a convolution reverb impulse response WAV per room (direct sound, image-source early reflections off the room's walls and a late tail decaying at its per-band RT60, checked by Schroeder integration), with `-ir-order`, `-ir-channels`, `-ir-rate`, `-ir-bits`, `-ir-seconds` and `-seed`, and names it from the Wwise, Godot, Unity and Unreal files. (#2544 by @houko)
