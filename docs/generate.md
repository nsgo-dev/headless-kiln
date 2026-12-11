# Generated assets

`kiln gen` asks generative providers for what Kiln cannot model itself: concept images and character turnarounds from an OpenAI-compatible images API, and textured 3D models from Tencent Hunyuan 3D on TokenHub. `kiln character` chains them from a `*.character.yaml` to a model, a scene and a turntable. Every request is billed by the provider, so Kiln sends each one at most once and records how every file was made.

## From a character to a turntable

```sh
kiln spec character
kiln gen keys set openai
kiln gen keys set hunyuan
kiln character mira.character.yaml -dry-run
kiln character mira.character.yaml -rig
```

`kiln spec character` lists the file's keys. The front view is generated from the description; every other view is an edit of that front image, which keeps the face, outfit and colours the same across views. Every prompt adds the scaffolding a reconstruction needs, whatever the description says: the file's A- or T-pose, the whole figure, an orthographic camera and a plain white background.

`kiln character` writes into `out/<name>/`: `views/<view>.png`, `<name>.glb` from Hunyuan, with `-rig` `<name>-rigged.glb` from `kiln rig`, `<name>.scene.yaml` from `kiln import` scaled to the character's height in a studio scene, and `turntable/` with an MP4 when ffmpeg is on `PATH`, else a GIF. Existing views are kept, so a hand-fixed view survives; when the character file changed after they were drawn, the run says so. The model is made again only when the views or mesh settings it came from changed, and a model placed or edited by hand is kept. The rig, scene and turntable record their inputs in `steps.json` and rerun when the model, height, `-rig` or turntable settings change, so a run that stopped resumes where it stopped. `-force` redoes every step but takes unchanged requests from the cache; `-regenerate` pays again.

The steps run alone too:

```sh
kiln gen image a lighthouse keeper, anime concept art -o keeper.png
kiln gen image mira.character.yaml -ref style.png
kiln gen turnaround mira.character.yaml -o out/mira/views
kiln gen model out/mira/views -o out/mira/mira.glb
```

`-ref` sends reference images to `/v1/images/edits` instead of generating from the prompt alone. `kiln gen model` takes a front image or a turnaround directory, and kiln checks that it can load the model it gets back. It leaves the face count to Hunyuan, several hundred thousand by default; `kiln character` asks for 100000, a hero game budget the rig step handles, unless the file sets `mesh.faces`.

## Cost and reruns

- `-dry-run` prints each request as it would be sent, with images shown by name, size and hash, and sends nothing; it does not read the key, so it never prompts for the keychain.
- A request is keyed by everything that decides its result: endpoint, model, prompt, parameters and the hashes of its input images. An output whose provenance carries the same key is left alone; otherwise a result already paid for comes from `<user cache dir>/kiln/gen`.
- Only a 429, which says the provider refused the request, is retried. Anything else after a request was sent may have been billed, so kiln reports it instead.
- A Hunyuan job's id is recorded before kiln waits for it. A run that times out or is interrupted leaves the job running at the provider, and the next run waits for that job instead of submitting a new one, for as long as TokenHub keeps it (24 hours).

## Multi-view models

Hunyuan's `multi_view_images` takes only public URLs, and Kiln has no image host of its own, since publishing unreleased concept art is the user's decision. Without one, `kiln gen model` sends only the front and says which views it left out. Pass `-view back=https://...` for images already online, or set `KILN_GEN_UPLOAD_CMD` to a command that publishes `{file}` and prints its URL; it runs through the shell with the path quoted.

## Keys and endpoints

```sh
kiln gen keys list
kiln gen keys base openai https://gateway.example/v1
kiln gen keys remove openai
```

Keys live where `kiln assets` keys do: the environment first (`KILN_OPENAI_API_KEY`, then `OPENAI_API_KEY`; `KILN_HUNYUAN_API_KEY`, then `TOKENHUB_API_KEY`), then the system keychain, then a private `credentials.yaml`. `keys set` reads the key from the terminal or stdin, never from an argument, and no command prints more than its last four characters. Base URLs come from `-base-url`, `KILN_OPENAI_BASE_URL` (or `OPENAI_BASE_URL`) and `KILN_HUNYUAN_BASE_URL`, then `gen.yaml` beside the credentials; a trailing `/v1` is dropped, so any OpenAI-compatible gateway works. TokenHub's submit and query paths follow its published API, and `KILN_HUNYUAN_SUBMIT_PATH` and `KILN_HUNYUAN_QUERY_PATH` move them for a gateway that maps them elsewhere. None of these commands run under `kiln mcp`.

## Provenance and licence

Beside each generated file, `<file>.gen.yaml` records the provider, model, endpoint, operation, prompt and any revised prompt, parameters, the role and SHA-256 of each input image (a URL without its query), the provider's request and job ids, the request key, when it was generated, the provider's terms and the file's own hash. It never holds a key, image bytes or a signed link.

Its licence is `generated`: what the provider's terms allow, not a library licence. The NSGo Game import sidecar beside the file credits the provider and model under `LicenseRef-Kiln-Generated` with the terms page as its source, so `go tool game release` accepts it and `go tool game credits` lists it. Whether a generated asset may ship in a given product is for its owner to check against those terms.
