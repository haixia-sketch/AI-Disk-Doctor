# AI Disk Doctor

[**Try the browser demo**](https://haixia-sketch.github.io/AI-Disk-Doctor/) · [**Download for Windows**](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest) · [简体中文](README.zh-CN.md) · [Contributing](CONTRIBUTING.md)

**Find duplicate AI models across drives. Drop in a ComfyUI image to see which files its workflow mentions.**

If a 24 GB checkpoint shows up in three folders, you might have three real copies, three links to a single file, or three different models. AI Disk Doctor checks the files and shows which paths have matching references in your images and workflows.

![Inspect duplicates and drop a ComfyUI workflow into AI Disk Doctor](docs/walkthrough.gif)

*This walkthrough uses demo data. The scanner is read-only. [Full dashboard screenshot](docs/overview.png)*

## Try it in a minute

**Just inspect an image.** Open the [live demo](https://haixia-sketch.github.io/AI-Disk-Doctor/) or download [the offline HTML file](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest/download/AI-Disk-Doctor.html). Drop an original ComfyUI PNG or a workflow JSON onto the page. If you don't have one, try [the sample workflow](https://haixia-sketch.github.io/AI-Disk-Doctor/workflow.json). It lists `aurora.safetensors` and `ink-lines.safetensors`. The browser reads metadata locally. No model installation is required.

**Scan your library on Windows x64.** Download [AI-Disk-Doctor.exe](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest/download/AI-Disk-Doctor.exe) or build it below. The executable is unsigned. The app opens a private local dashboard in your default browser.

1. Click **Scan folders**. Pick model folders on one or more drives, plus ComfyUI output and workflow folders. Review the selection and start scanning.
2. Click a duplicate group to compare file paths, hard links, SHA-256 and up to five example references per model.
3. Drop a favorite PNG onto the dashboard. Click a matching path to see its details. Under **References**, use **Unmatched names** to find models mentioned in a workflow but absent from the scan.
4. Use **Export → Summary only** to share counts and byte totals. The full report contains private paths. **Quit** stops the local server.

## What counts as a duplicate?

| On disk | What the report counts |
| --- | --- |
| A 10 GB file with three hard links | One 10 GB file, zero duplicate bytes |
| Two independent, byte-identical 10 GB files with different names | Two files, 10 GB of duplicate content |
| Two 10 GB files with the same name and different hashes | Two files, zero duplicate bytes |

The scanner groups physical files by size, samples large candidates, and verifies surviving groups with full SHA-256. It rechecks identity, timestamps and sizes. Logical sizes use decimal units. Compression, sparse files, external hard links or filesystem deduplication can change actual disk usage. **An identical file at another path may not satisfy a workflow.**

## Coverage and limits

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
