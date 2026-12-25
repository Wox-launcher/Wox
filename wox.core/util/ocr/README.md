# OCR engines

Wox uses the operating system OCR implementation by default. It does not download an OCR model until an OCR consumer selects and downloads `PaddleOCR v6 Small`.

On Windows, Wox tries the optional Windows App SDK AI helper first and falls back to `--internal-helper windows-ocr`, which calls `Windows.Media.Ocr` through WinRT in a short-lived process so WinRT/WIC allocations are reclaimed on exit. The built-in engine uses the OCR languages installed in Windows.

On macOS, Wox starts `--internal-helper vision-ocr` for each Apple Vision request. The helper reads one JSON request from stdin and writes its OCR result or engine error to stdout. When it exits, macOS reclaims the memory used by `Vision.framework`, `TextRecognition`, and `CoreML`.

When `PaddleOCR v6 Small` is selected, Wox runs inference inside `--internal-helper paddle-ocr` and shuts the worker down after an idle timeout (or immediately when no consumer keeps it enabled), keeping ONNX Runtime and model weights out of the main launcher process.

The worker uses an independent `internal/rpcprocess` session. Startup supplies the model and library directories once. Each serialized `recognize` call sends an image path and returns recognized lines, bounds and engine status. The parent closes a cancelled or disconnected session before reuse. The request timeout is 60 seconds and the idle timeout is 30 seconds. Disabling the last consumer releases the worker immediately after any ongoing inference.

Each OCR consumer keeps its own `ocr_model` setting. The setting stores `system` or `paddle_ppocrv6_small`; model files themselves are shared.

The local layout is:

```text
~/.wox/runtime/onnxruntime/1.27.0/<goos>-<goarch>/
~/.wox/runtime/sherpa-onnx/v1.13.4-wox.1/<goos>-<goarch>/
~/.wox/models/ocr/paddle_ppocrv6_small/
```

The PaddleOCR model downloader verifies the size and SHA-256 of every upstream ONNX/config file before atomically replacing the installed model. The PP-OCRv6 recognition character dictionary is generated from the verified `inference.yml` file.

The current signed Wox native release delivers ONNX Runtime together with sherpa-onnx; the runtime manager separates the installed files by runtime ownership. Native libraries intentionally remain loaded after first use because ONNX Runtime and sherpa-onnx keep process-wide state.
