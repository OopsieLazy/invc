# Scanning and the Machine Learning Scan Identifier plan

## What works today (v0.1)

- **Printable labels:** `invc labels [scope] [-o labels.html]` writes a
  self-contained HTML sheet of 62 × 29 mm bin labels with inline SVG QR encoding
  `INV:<4-digit bin>`, bin number, section label, and contents. `invc labels --items
  [scope] [-o file.html]` writes per-item labels with QR payload `C-###` (C-ID).
  The encoder is a minimal Version 1-M mask-0 implementation supporting payloads up
  to 14 bytes.
- **Code scanning:**
  - `invc scan INV:1101` / `invc scan 1101` / `invc scan C-001` resolves a code and
    prints the item(s).
  - `invc scan --action take --qty 2 <code>` and `--action stock` adjust a
    single-item bin or C-ID; `--action count --actual N <code>` records a count.
  - `invc scan` with no arguments reads one code per line from stdin when stdin is
    not a terminal — suitable for USB/Bluetooth keyboard-wedge scanners. Errors print
    and the loop continues.
- **Phone scanning:** `invc serve` exposes a bare `/scan` page (same-origin API,
  token stored locally in that browser, no external assets). It looks up codes via
  `GET <base>/api/v1/scan?code=...` and offers take/stock/count. If the browser
  supports `BarcodeDetector`, a Camera button opens the rear camera and detects QR
  codes; otherwise the user types the code. Camera access requires HTTPS (for
  example `tailscale cert` with `--cert/--key` or a TLS reverse proxy) or localhost.
- **Bin normalization:** any leaf bin resolves to its contents; an empty bin
  produces an add hint (`add <name> @<bin>`).

Limits today: QR only carries a bin code (not a C-ID), QR payload ≤14 bytes, camera
scanning depends on browser `BarcodeDetector` support (Chrome/Edge/Android; not
Safari/Firefox), and there is no image recognition of parts or damaged labels.

## Machine Learning Scan Identifier — plan (not built)

Goal: let a phone/station camera identify a part or bin label even when the QR is
missing, damaged, or the part has no readable text, without making ML a prerequisite
for using INVC and without sending shop data to a cloud service.

### Principles

1. **Offline-first and opt-in.** The core binary stays dependency-free. ML is an
   optional, separately installed local component/adapter, disabled by default, with
   an explicit model download/install. No telemetry or image upload to third parties.
2. **Never auto-mutate stock from a model guess.** ML returns ranked candidates with
   confidence and an "unknown" option. A human confirms before take/stock/count.
3. **Model identity is recorded.** Candidate metadata includes model name, version,
   quantization/hash, and source; results are reproducible/debuggable.
4. **Fallback ladder:** QR/barcode → printed C-ID/part text OCR → deterministic
   search → visual/similarity model. Every step can be disabled.
5. **No new dependency without an ADR and owner approval.** This plan is a note, not
   permission to add ONNX/torch/TFLite to the core Go binary.

### Integration points

- `GET <base>/scan` page gains an optional "Identify" action that captures one still
  frame and posts it to a local endpoint, e.g. `POST <base>/api/v1/identify`
  (future), same-origin + token-protected, size-capped JPEG/PNG.
- CLI: future `invc identify <image.jpg>` / `invc scan --image <file>` printing
  ranked matches (`C-ID`, name, bin, score) for confirmation, never mutating
  automatically.
- Local adapter contract (Go interface): `Identify(ctx, image []byte) ([]Candidate,
  error)` with candidates `{cid, score, label}`. The adapter may call a local
  helper process or an in-process pure-Go model; the core server only knows the
  interface.
- Reference photos: `invc photo <cid> <file>` (v0.8.0) stores one component image
  per item in SQLite for the station bibliography; any ML training/feedback use
  still needs explicit owner approval and may not collect images silently.

### Phased approach

**Phase 0 — Data & evaluation harness (no model in product).**
- Collect a small consented shop image set (parts, bins, labels at angles/low
  light) into a local calibration folder not committed to the repo.
- Define metrics: top-1/top-5 part accuracy, unknown/reject rate, confidence
  calibration, false-confirm rate, per-image latency on phone/laptop, model file
  size and RAM. Keep a held-out set by bin/part so it is not just memorizing labels.

**Phase 1 — Better deterministic scanning (cheap wins first).**
- Add OCR of printed part numbers/values on labels/parts (small optional OCR model
  or existing browser/heuristics) and map extracted strings into existing FTS search.
- Support more QR payloads (`C-0042`, URLs with `code=`) and lower-light camera
  hints; allow C-ID label sheets in addition to bin labels.
- This phase needs no visual classifier and likely solves many "unreadable QR" cases.

**Phase 2 — Local visual similarity (retrieval before classification).**
- Compute compact image embeddings from a small pre-trained model (e.g. a
  MobileNet/EfficientNet-lite or CLIP-style image encoder) on the local helper;
  store embeddings for owner-approved reference photos.
- Query: embed camera image → cosine similarity against reference embeddings →
  candidates + "no confident match" threshold.
- This supports adding new parts without retraining and degrades gracefully with a
  small shop dataset.

**Phase 3 — Small classifier / on-device fine-tune (optional).**
- Train a lightweight head on local reference photos or fine-tune a small model,
  quantized for CPU/mobile; export to a documented format and validate offline.
- Ship only the optional helper/model download instructions; core stays tiny.

**Phase 4 — Owner-trained per-shop model (optional, later).**
- Tooling to review corrections and retrain locally; never upload automatically.

### Safety, privacy, and operational limits

- Images may show a shop interior: process locally, store reference photos only in
  the owner's data directory with explicit opt-in, and delete on request.
- A wrong auto-take is worse than one extra scan; require confirmation and show
  confidence plus "unknown".
- Model/licence review is required before bundling any weights or runtime (dataset
  and model licences differ). Prefer permissive licences and record the hash.
- Resource budgets: model/helper must not be loaded by default; `serve` memory and
  CLI startup budgets in `deepseek.md` still apply.
- Do not let ML replace printed labels or C-IDs: physical QR labels remain the
  deterministic, auditable primary identifier.
