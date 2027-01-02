### Changed

- On a Mac, `kiln` keeps the GPU shaders it has compiled in a cache of its own, so renders no longer compile them again because other programs run; on Windows and Linux the studio picture's shaders compile at the same time (#3849 by @houko)
