### Fixed

- `.blend` import leaves the property of a muted F-curve or muted driver at its saved value, muted NLA strip influence and time curves included, instead of playing it (#PR by @houko)
- `.blend` import keeps the saved value of a quaternion component that an active action without NLA tracks does not key, as Blender does (#PR by @houko)
