# privacyctl

Local macOS CLI tool (Go + Apple Vision) for redacting sensitive values in documents and images — citizen IDs, unified social credit codes, personal names, medical/social insurance IDs, phone numbers, bank accounts, and passport numbers — while preserving labels, dates, amounts, and layout.

## Supported Formats

| Direction | Extensions | Notes |
| --- | --- | --- |
| **Input** | `.pdf`, `.png`, `.jpg`, `.jpeg` | Standard or scanned PDFs, single-frame PNG/JPEG (password-protected PDFs and multi-frame images unsupported) |
| **Output** | `.pdf`, `.png`, `.txt` | `.pdf`: rasterized image PDF (no text layer/metadata); `.png`: single-page only; `.txt`: redacted OCR text for LLMs |

## Install

### Homebrew (Recommended)

```sh
brew install madneal/tap/privacyctl
```

### Download Prebuilt Binary (macOS)

Download the archive for your architecture (`darwin_arm64` for Apple Silicon or `darwin_amd64` for Intel) from [GitHub Releases](https://github.com/madneal/privacyctl/releases):

```sh
tar -xzf privacyctl_<version>_darwin_arm64.tar.gz
sudo mv privacyctl_<version>_darwin_arm64/privacyctl /usr/local/bin/
```

Verify checksums against `checksums.txt` with `shasum -a 256 -c checksums.txt`.

### Build from Source

Requires macOS with Go 1.22+ and Xcode Command Line Tools (no third-party Go modules):

```sh
GO111MODULE=on CGO_ENABLED=1 go build -trimpath -o bin/privacyctl .
GO111MODULE=on CGO_ENABLED=1 go test ./...
```

## Usage

```sh
./bin/privacyctl --help
./bin/privacyctl scan source.pdf
./bin/privacyctl redact source.pdf redacted.pdf
./bin/privacyctl redact source.pdf llm-input.txt
./bin/privacyctl redact document.jpg redacted.png
```

- Place flags before file paths (quote paths only if they contain spaces or special characters).
- Existing output files are overwritten atomically; overwriting the input file itself is blocked.
- Legacy `-o <output> <input>` syntax is also supported.

### Options

- `--dpi <72-400>`: PDF render resolution (default `200`; use `300` for small text).
- `--mask <page:x,y,w,h>`: Add a manual blackout rectangle (1-based page, normalized `0..1` from top-left; repeatable):
  ```sh
  ./bin/privacyctl redact --mask 1:0.65,0.15,0.27,0.52 document.jpg redacted.png
  ```
- `--manual-only`: Apply only `--mask` boxes without OCR (`.pdf` and `.png` output).

## Auto-Redacted Fields

`scan` prints per-page JSON (`page`, `text_lines`, `regions`) without exposing raw OCR text. `redact` blacks out matched values in images/PDFs or replaces them with `[category]` tags in `.txt`:

- `citizen_id`: Chinese resident ID numbers (including trailing `X` and `*`-masked values)
- `credit_code`: Unified social credit codes and taxpayer IDs
- `name`: Labeled personal names (e.g. `姓名`, `交款人`, `患者姓名`, `复核人`, `收款人`, contract party roles like `甲方（出租方）`/`乙方`/`委托人`/`经办人`, `Name`)
- `address`: Labeled addresses (e.g. `住址`, `家庭住址`, `联系地址`, `收货地址`, `Address`; excludes IP/email/web URLs)
- `document_number`: Medical/social insurance IDs, outpatient/inpatient/exam/record IDs, Hong Kong/Macau/Taiwan travel permits, policy numbers, vehicle VINs, driver's license, member, and customer IDs
- `social_account`: Labeled WeChat IDs and QQ numbers
- `plate`: Mainland China license plates (standard and 8-char EV plates)
- `phone`: Mobile and landline numbers
- `account`: Bank card and account numbers
- `passport`: Passport numbers
- `barcode`: QR codes and barcodes (blacked out in `.pdf` / `.png` outputs)

| Input | TXT Output |
| --- | --- |
| `加急联系：13800138000，费用50元` | `加急联系：[phone]，费用50元` |
| `公民身份号码 11010519491231002X` | `公民身份号码 [citizen_id]` |
| `交款人统一社会信用代码：310101********1234` | `交款人统一社会信用代码：[credit_code]` |
| `交款人 张三` | `交款人 [name]` |
| `医保编号：G12345678` | `医保编号：[document_number]` |

## AI Agent Integration

`privacyctl` acts as a local privacy firewall between sensitive files on disk and cloud LLMs/agents.

- **Agent Skill**: The Homebrew package bundles [skills/privacyctl/SKILL.md](skills/privacyctl/SKILL.md) under `$(brew --prefix privacyctl)/share/privacyctl/SKILL.md`. Link it into your agent's skills directory:
  ```sh
  mkdir -p ~/.agents/skills/privacyctl
  ln -sf "$(brew --prefix privacyctl)/share/privacyctl/SKILL.md" ~/.agents/skills/privacyctl/SKILL.md
  ```
  (Or copy `skills/privacyctl/SKILL.md` directly from this repository.) Agents will automatically run `privacyctl redact` locally and only read the redacted `.txt` or image-based `.pdf`/`.png`.
- **PreToolUse Hook**: Block direct file reads on sensitive folders (such as `~/Downloads/*.pdf`) unless the file has been redacted first.
- **MCP / Automation**: Wrap `privacyctl scan` (JSON metadata only, zero raw text) and `privacyctl redact` as local tools for desktop agents without granting general shell access.

Common use cases:
- **Medical receipts & lab reports**: Redact patient/payer names, ID/credit codes, medical insurance IDs, and outpatient numbers while keeping line items, dates, and amounts for insurance claims or expense tracking.
- **Financial & reimbursement docs**: Strip bank accounts, card numbers, phone numbers, and tax IDs before summarizing invoices or statements.
- **Contract review**: Mask party names, IDs, and contact info while keeping full legal clauses intact for AI review.
- **Multimodal troubleshooting**: Flatten screenshots/PDFs with blacked-out PII and stripped metadata before sending to vision models.

## Privacy & Limits

- **100% local**: Native macOS PDFKit, Core Graphics, Image I/O, and Vision via cgo — no Python, Poppler, network, or cloud models.
- **Stateless**: Read-only input, in-memory page-by-page processing, no databases or reversible mapping tables. Output PDFs are rebuilt from redacted pixels with text layers, attachments, and metadata stripped.
- **Limits**: Max 48 MP (`48 × 1024²`) and 32,768 px per side per page. macOS only.

## Attribution

Detection rules and Apple Vision OCR handling are adapted from [Local Privacy Workbench](https://github.com/zhangjiong-dev/local-privacy-workbench/tree/652bb94726d93b8a93ebf641a1e3db4ec93b4fa6) under Apache-2.0 ([LICENSE](LICENSE), [NOTICE](NOTICE)).
