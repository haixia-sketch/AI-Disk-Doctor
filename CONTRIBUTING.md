# Contributing

Try a small reproduction first. A synthetic workflow or a few harmless bytes saved with a model extension work well. Keep private paths, images, prompts, browser session URLs and model weights out of issues.

## Good first patches

- Recognize a cache layout in `internal/scan/formats.go`. Include examples of paths that should and should not match.
- Add a workflow format to `internal/refs` and `web/inspect.js`. Include tiny fixtures for both readers. Describe any ambiguity.
- Improve English and Simplified Chinese labels together. Test long filenames and narrow windows.

## Checks

Run `go test ./...`, `go vet ./...`, `node --check web/app.js` and `node --test tests/inspect.test.cjs`. The JavaScript tests need Node 22 or newer. Test both `web/index.html` and `go run .` after UI changes.

Push and pull request checks run the tests on Windows and Linux. The Linux job also vets and cross-compiles the application and test binaries for Intel and Apple Silicon macOS. To run the tests on an actual Mac, use **Actions → Test and build → Run workflow** with the native macOS option checked. Hosted Mac capacity can be limited. A successful cross-build alone does not verify macOS runtime behavior.

Use `refs.Inspect` or `refs.ReadWithStatus` and `inspect(file, status)` to check **required** models. In a PNG, a readable prompt takes precedence even if it selects no models. The legacy filename-only calls `refs.Read` and `inspect(file)` keep their broader inventory of hints from both chunks. The dashboard and directory scan use the detailed readers. Both suites share `internal/refs/testdata/promoted.json`, a small synthetic reproduction of [issue #1](https://github.com/haixia-sketch/AI-Disk-Doctor/issues/1).

Keep scanning read-only. Never execute model files, resolve a path from workflow metadata, follow links into a different tree or label a file safe to delete based on a missing reference.

## Browser previews

Use `node scripts/standalone.cjs` to generate the offline HTML file. Use `node scripts/pages.cjs OWNER/REPO` to build a static site in `dist/pages` with repository and release links. Both commands run locally and leave the original web assets intact. For a hosted preview, check that the sample workflow downloads, both model names appear after dropping it onto the page, and no requests are sent when parsing a file.

## Manual check

1. Put two byte-identical small files called `aurora.safetensors` and `copy.gguf` in a temporary folder. Copy [the example](examples/workflow.json) into it.
2. Scan that folder. Expect two model files, one duplicate group, one matching reference and one unmatched LoRA name.
3. Drop the example JSON onto the dashboard and inspect the matched path. Export the summary and check that no private filenames appear.
4. Add a hard link to either file and repeat. The total size should remain unchanged.
