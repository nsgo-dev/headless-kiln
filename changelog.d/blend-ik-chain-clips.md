### Fixed

- `.blend` import bakes every bone an IK or Spline IK constraint turns, in clips and with `-pose current`, not only the bone that carries it (#3347 by @houko)
- `.blend` import bakes a constrained object into each clip that moves what its constraints read through a parent, another constraint, a custom space or an IK pole target, or that moves its own parent (#3347 by @houko)
- `.blend` import no longer reports a driver of a constraint's influence as left out of the clips that bake it (#3347 by @houko)
