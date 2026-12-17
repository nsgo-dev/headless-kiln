### Added

- Add `kiln optimize -overdraw factor`, which reorders cache-optimized triangles into clusters drawn outside-in (Tipsify-style, like meshoptimizer) to cut pixel overdraw for at most `factor` ACMR growth, and reports six-view overdraw before and after (#2242 by @houko).
