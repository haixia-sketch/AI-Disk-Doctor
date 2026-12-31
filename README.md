# AI Disk Doctor

[**Try the browser demo**](https://haixia-sketch.github.io/AI-Disk-Doctor/) · [**Download for Windows**](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest) · [简体中文](README.zh-CN.md) · [Contributing](CONTRIBUTING.md)

**Can I run this ComfyUI image?**

Drop the original PNG or a workflow JSON. Scan the folders you choose, even across multiple drives. See which models look ready, which you may already have elsewhere, and which names are missing from the scan.

![Check a ComfyUI file, compare locations and copy missing model names](docs/walkthrough.gif)

*Recorded in the app with the built-in example. [See the full dashboard](docs/overview.png).*

| Result | What to check |
| --- | --- |
| **In place** | A same-name file is in a matching ComfyUI folder. When the loader is unknown, **In ComfyUI · verify folder** flags a file in the model tree for manual checking. Verify the version and selected subfolder. |
| **Elsewhere** | A same-name file, alias or snapshot was found outside the expected location. Inspect its path before downloading another copy. |
| **Not found** | No matching name was found in the selected folders. **Copy missing** copies just those basenames. |

The desktop scanner is read-only. It also compares duplicate files by content. It cannot verify node execution, custom model paths, VRAM or whether the whole graph will run.

## Try it in a minute

**Just inspect an image.** Open the [live demo](https://haixia-sketch.github.io/AI-Disk-Doctor/) or download [the offline HTML file](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest/download/AI-Disk-Doctor.html). Drop an original ComfyUI PNG or a workflow JSON onto the page. If you don't have one, try [the sample workflow](https://haixia-sketch.github.io/AI-Disk-Doctor/workflow.json). It lists `aurora.safetensors` and `ink-lines.safetensors`. The browser reads metadata locally. No model installation is required.

**Scan your library on Windows x64.** Download [AI-Disk-Doctor.exe](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest/download/AI-Disk-Doctor.exe) or build it below. The executable is unsigned. The app opens a private local dashboard in your default browser.

1. Click **Scan folders**. Pick model folders on one or more drives, plus ComfyUI output and workflow folders. Review the selection and start scanning.
2. Click a duplicate group to compare file paths, hard links, SHA-256 and up to five example references per model.
3. Drop a favorite PNG onto the dashboard. Click a matching path to see its details. Under **References**, use **Unmatched names** to find models mentioned in a workflow but absent from the scan.
4. Use **Export → Summary only** to share counts and byte totals. The full report contains private paths. **Quit** stops the local server.

## Compare a batch of renders

Select or drop **2–50 ComfyUI PNGs or JSON workflows** in one go. The list starts with models used by the most files. Filter to models shared by two or more files, models found in just one file, or a single input. Expand a model's file count to see which inputs need it. On Windows you can compare the result with your scanned folders.

The combined view groups filenames without regard to case. A model required anywhere takes precedence over inactive references. Open an individual file to see its bypassed nodes and original links. Different folder hints for the same name need a manual check.

**All files · JSON** saves filenames, per-file model lists and read warnings. It excludes prompts, URLs and local paths. Filenames may still be sensitive. Copy buttons use the current filter. Missing or incomplete inputs can affect which models look unique. A batch retains up to 10,000 references and 2 Mi characters of model names and links. Files exceeding either budget are flagged and skipped.

## What counts as a duplicate?

| On disk | What the report counts |
| --- | --- |
| A 10 GB file with three hard links | One 10 GB file, zero duplicate bytes |
| Two independent, byte-identical 10 GB files with different names | Two files, 10 GB of duplicate content |
| Two 10 GB files with the same name and different hashes | Two files, zero duplicate bytes |

The scanner groups physical files by size, samples large candidates, and verifies surviving groups with full SHA-256. It rechecks identity, timestamps and sizes. Logical sizes use decimal units. Compression, sparse files, external hard links or filesystem deduplication can change actual disk usage. **An identical file at another path may not satisfy a workflow.**

## Coverage and limits

- The inspector recognizes [ComfyUI's folder aliases](https://github.com/Comfy-Org/ComfyUI/blob/master/folder_paths.py), [GGUF loaders](https://github.com/city96/ComfyUI-GGUF/blob/main/nodes.py) and the [rgthree Power Lora Loader](https://github.com/rgthree/rgthree-comfy/blob/main/py/power_lora_loader.py). The workflow's selected filename takes precedence over template defaults. Declarations without a selection appear separately. The model list marks disabled-only references.

- The browser lists required filenames, hints and workflow-supplied links. Only the built-in example simulates a scan. To compare against your files, use **Scan & match** in the desktop app. Labels come from `properties.models` or common loader types. A directory hint never becomes a filesystem operation. Only HTTPS links on `huggingface.co` and `civitai.com` are shown. Check each address before clicking. A site may redirect or start a download.
- When a PNG has a readable ComfyUI `prompt`, it determines the required models. The saved `workflow` can supply matching links and folder hints, plus a separate list of disabled nodes. If the prompt is absent or damaged, the inspector uses the readable workflow.
- For workflow JSON, the inspector follows each subgraph instance to its loaders. If an input has no external link and no saved choice, the loader’s default applies. A connected input or an explicit choice, including a blank, overrides the default.
- Older `proxyWidgets` entries with source `-1` refer to inputs by name. This keeps folder hints correct when controls appear in a different order. Custom layouts and missing links may still limit detection.
- Bypassed and muted nodes (modes 4 and 2) and explicit off switches are listed separately. Active references take priority for shared basenames.
- Known Ollama support layers appear under scan details with their sizes. Model, adapter, projector and unknown blobs stay in the inventory. HF cache filtering uses repository layouts and a small set of metadata names at cache roots, so a shared `HF_HOME` can also contain user workflows. PNG `tEXt` and `zTXt` support Latin-1 when UTF-8 fails.

- **Ollama and Hugging Face names.** Include both the Ollama `manifests` and `blobs` directories to resolve shared layer and config tags. A cache name describes a reference, not a verified file digest. Hugging Face blobs show the repository name and, when available, matching filenames from same-repository snapshot symlinks. Link targets are never opened via those symlinks.
- **Metadata recovery.** Bare `NaN`, `Infinity` and `-Infinity` values are treated as null. If a PNG has one damaged prompt or workflow block, valid blocks are retained with a partial-read notice. Framing and size limits still apply. Hugging Face cache JSON and other JSON files over 8 MiB have separate counters in scan details.

- Recognizes common ComfyUI, Hugging Face Hub, LM Studio and Ollama directory layouts. Includes common weight formats such as Safetensors, GGUF, CKPT, ONNX and PyTorch. Cache blobs can include auxiliary data. App attribution is a path heuristic.
- Reads ComfyUI UI graphs and API prompts from JSON and PNG text chunks. It matches basenames without case or directory. Two versions can share a name. Stripped metadata, custom nodes, renamed models and hash-only blobs can obscure a match. A recorded node may never have run. **No match does not mean unused.**
- Skips symlinks, Windows reparse points, empty model files, common virtual environments, Git metadata and dependency directories. Select the real model location if an app uses links. Avoid changing files during a scan.
- Limits include 8 MiB of decoded workflow metadata per input, 250,000 model paths, 250,000 metadata files and 100,000 unmatched names. Check scan details for skipped items and warnings.
- No external API, telemetry, model execution or disk cleanup. The desktop process binds to `127.0.0.1` on a random port and requires a per-launch token for scan requests. Keep the launch URL private. Closing the tab leaves the service active until about five minutes after the last request or scan finishes. Use **Quit** to stop it immediately.

## Build from source

Go 1.23 or later. The desktop app uses the standard library and embeds its web assets. There is no JavaScript build step.

Optionally run `node scripts/standalone.cjs` to bundle the browser demo and single-file inspector into `dist/AI-Disk-Doctor.html`.

```sh
go test ./...
go vet ./...
go run .
```

For the Windows portable executable, run on a Windows x64 machine.

```powershell
go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o AI-Disk-Doctor.exe .
```

Run `go run . -no-browser` to print the local URL instead. Linux and macOS builds are experimental. Paste an absolute local path on those systems and avoid network mounts. Run browser parser tests with Node 22+ using `node --test tests/inspect.test.cjs`.

## Help improve compatibility

A small, anonymized example that reproduces a missing match is especially useful. Read [CONTRIBUTING.md](CONTRIBUTING.md) before sharing data. Please leave personal images, prompts and model weights out of reports.

[MIT license](LICENSE)
