### Fixed

- `.blend` import keys each frame of a liquid, a mesh whose vertex count changes and a Grease Pencil layer only where it appears and disappears, so long clips no longer use memory by the square of their length, and a clip past 512 seconds converts (#3384 by @houko)
