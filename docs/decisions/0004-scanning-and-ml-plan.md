# ADR 0004 — Scanning decisions and ML Scan Identifier plan

- **Status:** Accepted (scanning v0.1 implemented; ML phases proposed only)
- **Deciders:** Owner (keep scanning; note ML plan), Agent
- **Related:** `internal/cli/qr.go`, `internal/cli/data.go`, `internal/server/scan.go`, `docs/scanning.md`

## Context

INV.OS had printable labels with a small from-scratch QR encoder and camera scanning
via `BarcodeDetector`. The owner asked to keep scanning in the cmd-only app and to
make a note of a possible Machine Learning Scan Identifier. Too large a scanning
dependency would violate the "small as possible" goal; auto-identifying parts from a
camera introduces privacy and data-collection questions.

## Decision

1. **Keep QR labels with a minimal self-contained encoder.** Port the verified
   Version 1-M mask-0 QR algorithm to Go for payloads ≤14 bytes; label payload is
   `INV:<4-digit bin>`. Label sheet is a self-contained HTML page printed from
   stdout or `-o file`.
2. **Keep scanning as codes + actions.** `scan` accepts `INV:1101`, `1101`, and
   C-IDs; can read stdin lines for USB wedge scanners; supports `--action
   take|stock|count` with `--qty`/`--actual`. Server exposes `GET
   /api/v1/scan?code=...`.
3. **Phone page is one embedded bare HTML string** with token input, lookup, per-item
   action buttons, and optional `BarcodeDetector` camera; no external assets, strict
   CSP, same-origin API.
4. **ML Scan Identifier is a documented phased plan only** (see
   `docs/scanning.md`): offline/opt-in local helper, QR→OCR→search→visual similarity
   ladder, human confirmation before any stock mutation, on-device small model,
   metrics/data governance, and a requirement for a new ADR before adding any
   model/runtime dependency. No model code or dependency is added in v0.1.

## Options considered

| Topic | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| QR | Minimal V1-M port | Third-party QR lib | Tiny fixed payload; port already verified |
| Camera | BarcodeDetector in page | Server image decode / native | Server decode needs camera transport; page API is free on Android/Chrome |
| Coordinates | Bin payload only | C-ID QR per item | Bins are the physical label contract; item lookup by bin/C-ID covers both |
| ML | Plan only, opt-in helper | Bundle model now | Scope, dependencies, privacy needs owner decision |

## Consequences

**Positive:** scanning works with labels, USB wedges, typing, and phone camera
without new dependencies; QR encoder is small and tested structurally; ML path is
documented without committing to a stack.

**Negative / limits:** QR payload cap 14 bytes; no camera in Safari/Firefox; no
image recognition yet; label HTML printing relies on browser/OS print; camera
requires HTTPS.

## Verification

QR matrix tests (21×21, finder/separator/format, payload cap, determinism), CLI scan
resolution/actions, server scan API test, scan page CSP/self-contained check; labels
HTML test in CLI workflow.
