### Added

- Add `kiln soundbake`, Blender's Sound to Samples: a .wav band-passed between `-low-freq` and `-high-freq`, followed by an attack and release envelope with threshold, accumulate, additive and square gating, keyed at `-fps` onto node translation, rotation (degrees composed onto the rotation), scale or morph weights with a min to max range per target, in a new or existing clip, and split with `-bands` into log-spaced bands across name-sorted nodes for equalizer bars (#2161 by @houko).
