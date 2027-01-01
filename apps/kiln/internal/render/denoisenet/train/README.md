# Training the denoiser

`../weights.bin` holds the weights of the network behind `-denoise`. They come from these scripts and kiln alone: no picture, model or weight of anyone else's is used, so they carry kiln's own licence.

```sh
python3 -m venv venv && venv/bin/pip install torch numpy
venv/bin/python scenes.py assets data --kiln kiln     # 15 minutes: models and textures from kiln gen
venv/bin/python scenes.py scenes data --count 400     # seconds: scene files that place them
venv/bin/python scenes.py render data --kiln kiln     # 20 seconds a scene on a GPU: noisy and clean pictures
venv/bin/python train.py data --hours 4 --out ../weights.bin
```

The weights in the repository come from 376 scenes, 37 of them held back, and 50,000 steps of `train.py`, three and a half hours on an Apple M4 Pro that was busy with other work. 181 of the scenes were written by an earlier `scenes.py`, without skies, plants and model files, so a new run does not give the same bytes.

A run of `render` or `train.py` that was stopped goes on where it left off; `train.py --fresh` starts over. Then run the tests of this package and `TestDenoiseCloserToReference` in `internal/cli/clitests4`.

## What it learns from

- **Scenes**: `scenes.py` furnishes rooms, sets up studio still lifes, landscapes and night scenes with random models, materials, lights, skies and cameras, and stands model files alone under kiln's studio lights. The models and textures that the comparison with Blender in #3598 is made of are held out (`HELD_OUT`), as is every tenth scene.
- **Pictures**: each scene is rendered at four sample counts with a seed of its own and once with many samples. `KILN_DENOISE_GUIDES=file kiln render …` makes any path-traced render write what the denoiser sees (`Guides.Write`) to a file.
- **Loss**: the difference of the log-compressed pictures at four sizes, of their gradients, and of what a display shows. The coarse sizes are there against blotches, which a loss per pixel hardly sees.

## The network

`model.py` is a U-Net that starts at half the size, with 774,000 weights stored as half floats. It gives 5x5 kernels at five sizes for the diffuse light and for the rest, both divided by the colors of their surfaces; the levels are joined from the coarsest up, each saying how much of the next it takes. It reads the picture at a brightness of its own, so exposure does not matter.

`../net.go` and `../denoise.go` run it on the CPU and `../gpu.go` on the GPU. A change to `model.py` has to be made in all three and needs new weights.
