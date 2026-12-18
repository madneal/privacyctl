---
name: privacyctl
description: Redact PII locally on macOS before an AI agent reads sensitive PDFs or images (medical receipts, invoices, bank statements, contracts, ID documents). Use whenever a user asks to read, summarize, extract data from, or review local .pdf, .png, .jpg, or .jpeg files that may contain personal information.
---

# privacyctl — Local Privacy Firewall for AI Agents

Use `privacyctl` to strip sensitive personal information locally via macOS Apple Vision OCR **before** reading a document into model context.

## Core Rule

**Never read an unredacted sensitive document directly** (`.pdf`, `.png`, `.jpg`, `.jpeg`). Always run `privacyctl redact` locally first, then read **only** the redacted output.

## Workflow

1. **Locate the CLI**: Use `privacyctl` if installed in `PATH` (install via `brew install madneal/tap/privacyctl`), or `./bin/privacyctl` inside the repository.
2. **Choose the output format**:
   - Use `.txt` for text extraction, summarization, expense tracking, or contract review (fastest, smallest context).
   - Use `.pdf` (multi-page or single-page) or `.png` (single-page only) when visual layout or multimodal inspection is required. Output PDFs are rasterized from redacted pixels with original text layers and metadata removed.
3. **Optional dry-run scan**:
   ```sh
   privacyctl scan input.pdf
   ```
   Returns per-page JSON (`page`, `text_lines`, `regions`) with categories and normalized bounding boxes — no raw OCR text is printed.
4. **Redact locally**:
   ```sh
   privacyctl redact input.pdf /tmp/safe-input.txt
   # Or for visual/multimodal inspection:
   privacyctl redact input.pdf /tmp/safe-input.pdf
   ```
   - Add `--dpi 300` if the PDF has small or dense text.
   - Add repeatable `--mask page:x,y,w,h` (1-based page, normalized `0..1` from top-left) to black out extra areas such as photos, stamps, or handwritten signatures.
   - Use `--manual-only` with `--mask` when you only want explicit manual redaction boxes on `.pdf` or `.png`.
5. **Read only the redacted output**:
   - Inspect `/tmp/safe-input.txt` or `/tmp/safe-input.pdf` to complete the user's task.
   - Remove temporary redacted files in `/tmp` when done unless the user asked to keep them.

## What Is Redacted Automatically

- `citizen_id`: Chinese resident ID numbers (including trailing `X` and `*`-masked values)
- `credit_code`: Unified social credit codes and taxpayer IDs
- `name`: Labeled personal names (e.g. `姓名`, `交款人`, `患者姓名`, `复核人`, `收款人`, contract party labels like `甲方（出租方）`/`乙方`/`委托人`/`经办人`, `Name`)
- `address`: Labeled physical/mailing addresses (e.g. `住址`, `家庭住址`, `联系地址`, `收货地址`, `Address`)
- `document_number`: Medical/social insurance IDs, outpatient/inpatient/exam/record IDs, HK/Macau/Taiwan permits, policy numbers, VINs, driver's license, member, and customer IDs
- `social_account`: Labeled WeChat IDs and QQ numbers
- `plate`: Mainland China license plates (standard and 8-char EV plates)
- `phone`: Mobile and landline numbers
- `account`: Bank card and account numbers
- `passport`: Passport numbers
- `barcode`: QR codes and barcodes (automatically blacked out in `.pdf` and `.png` outputs)

Labels, dates, monetary amounts, and surrounding context are preserved.

## Error Handling & Sandbox Note

- **macOS Apple Vision sandbox error**: Running `privacyctl` inside a restricted terminal sandbox (such as macOS Seatbelt) may fail with `Apple Vision could not analyze the page` because Apple Vision requires host XPC/Mach IPC. If that happens, retry the `privacyctl` command outside the terminal sandbox (requesting user approval if needed).
- **Never fall back to the original file**: If `privacyctl` exits non-zero for any reason (OCR failure, unlocatable character bounds, etc.), **do not read the unredacted original**. Report the error and ask the user whether to export `.txt`, retry with `--dpi 300`, or supply `--mask` coordinates.
