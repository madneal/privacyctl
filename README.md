# privacyctl

A local macOS Go CLI tool for redacting sensitive field values — such as citizen ID numbers, unified social credit codes, personal names, medical/social insurance IDs, phone numbers, and bank account numbers — while preserving field labels, amounts, dates, and surrounding text. Supports standard PDFs, scanned PDFs, and single-frame PNG/JPEG images. Outputs visually preserved image-based PDFs, single-page PNGs, or redacted OCR plain text ready for LLM input.

## Usage

Build the binary (see [Build from Source](#build-from-source)) and run it from the project root:

```sh
./bin/privacyctl --help
./bin/privacyctl scan "source.pdf"
./bin/privacyctl redact "source.pdf" "redacted.pdf"
./bin/privacyctl redact "source.pdf" "llm-input.txt"
./bin/privacyctl redact "document.jpg" "redacted.png"
```

Place flags before the input file path. Existing output files are overwritten atomically (overwriting the input file itself is blocked). The legacy `-o <output> <input>` syntax is also supported. Because exported filenames may still be visible to recipients, prefer generic names such as `llm-input.txt`.

## Manual Masks & Review

`scan` writes one JSON object per page to stdout containing `page`, `text_lines`, and `regions`. Each detected region includes its category (`types`) and normalized bounding box (`rect`) without printing raw OCR text. The four numbers in `rect` are `[x, y, width, height]` relative to the top-left corner of the page (0 to 1), making it easy to pipe into scripts.

```sh
./bin/privacyctl redact --mask '1:0.65,0.15,0.27,0.52' "document.jpg" "redacted.png"
```

The example above adds a manual blackout box on page 1 starting at 65% from the left and 15% from the top, spanning 27% of the page width and 52% of its height. `--mask` can be repeated. To apply only manual rectangles without automatic OCR detection, add `--manual-only` (supported for PDF and PNG output).

Automatic mode runs Apple Vision OCR locally and locates the character-level bounds of sensitive values. Supported categories include:

- Chinese resident ID numbers (`citizen_id`, including trailing `X` and `*`-masked values)
- Unified social credit codes and taxpayer IDs (`credit_code`)
- Labeled personal names (`name`, e.g. `姓名`, `交款人`, `患者姓名`, `复核人`, `收款人`, `Name`)
- Medical/social insurance numbers, outpatient/inpatient/record IDs, driver's license, member, and customer IDs (`document_number`)
- Mobile and landline phone numbers (`phone`)
- Bank card and account numbers (`account`)
- Passport numbers (`passport`)

Field labels, dates, monetary amounts, avatars/faces, and QR codes are preserved as-is. Examples:

| Input | TXT Output |
| --- | --- |
| `加急联系：13800138000，费用50元` | `加急联系：[phone]，费用50元` |
| `公民身份号码 11010519491231002X` | `公民身份号码 [citizen_id]` |
| `交款人统一社会信用代码：310101********1234` | `交款人统一社会信用代码：[credit_code]` |
| `交款人 张三` | `交款人 [name]` |
| `医保编号：G12345678` | `医保编号：[document_number]` |

PDF and PNG outputs paint solid black boxes over matched value bounds; TXT output replaces matched values with `[category]` placeholders while keeping the rest of the OCR text. Low-resolution images may affect OCR accuracy. If a sensitive value is detected in an image but its character bounds cannot be isolated reliably, image export reports the page number so you can supply `--mask` or export TXT instead. Manual rectangles apply independently, and lines intersecting a manual rectangle in TXT output are replaced with `[manual]`.

## Runtime & Privacy Design

- **Single self-contained binary**: Uses cgo with native macOS frameworks (PDFKit, Core Graphics, Image I/O, and Vision). No Python, Poppler, background server, account, or cloud model is required.
- **Stateless & read-only input**: Input files are opened read-only and processed page by page in memory. No copies of originals, job databases, or reversible mapping tables are stored. Output PDFs are rebuilt purely from redacted raster pixels without copying original text layers, attachments, or metadata. Visible PDFKit annotations are flattened into pixels; interactive forms and digital signatures are not preserved.
- **Atomic output**: Output is written to a `0600` temporary file in the destination directory and published atomically via rename (overwriting an existing target, while refusing to overwrite the input file). Temporary files are cleaned up on normal exit and errors; if force-killed, a partial `.privacyctl-*` file may remain in the output directory.
- **Rendering limits**: PDFs render at 200 DPI by default (adjustable via `--dpi` from 72 to 400; try `--dpi 300` for small text). Single-page limits are 48 megapixels (`48 × 1024²`) and 32,768 px per side. Password-protected PDFs and multi-frame images are not supported. Automatic mode requires access to the macOS Vision service; on OCR errors, the CLI exits non-zero without publishing output.

## Build from Source

Requires macOS with Go 1.22+ and Xcode Command Line Tools:

```sh
GO111MODULE=on CGO_ENABLED=1 go build -trimpath -o bin/privacyctl .
GO111MODULE=on CGO_ENABLED=1 go test ./...
```

Zero third-party Go modules are used. Native OCR backends for Linux and Windows are not yet implemented.

## Attribution

Portions of the detection rules and Apple Vision OCR handling are adapted from [Local Privacy Workbench](https://github.com/zhangjiong-dev/local-privacy-workbench/tree/652bb94726d93b8a93ebf641a1e3db4ec93b4fa6) under the Apache-2.0 license, with [LICENSE](LICENSE) and [NOTICE](NOTICE) preserved. The Go CLI, stateless processing pipeline, and image-based PDF writer are implemented in this repository.
