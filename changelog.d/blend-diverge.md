### Fixed

- `.blend` import holds the last sound frame of a mesh whose simulation diverges until its values overflow, and reports the first bad frame, instead of refusing the whole file (#3386 by @houko)
