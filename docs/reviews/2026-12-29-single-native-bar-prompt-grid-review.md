# Review — single native OS bar, `name@name>` prompt, clean dept grid lines (v0.9.1)

- **Date:** 2026-12-29
- **Scope:** v0.9.0 follow-up — remove duplicate in-page titlebar/window-control
  endpoint, remove grey Excel grid lines in favor of green header line + white
  C-ID/BIN divider, add `operator@shop` prompt template with fallbacks/echo usage.
- **Decision record:** `docs/decisions/0022-single-native-bar-prompt-grid-lines.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Single OS bar | Removed `#winbar` HTML/CSS/JS, `window/control` route, server `SetWindowAction`, `appWindow.Control`, Win32/Linux control helpers; `document.title` follows `ui.title`/`shop_name`; scrollbar kept | Server HTML assert no winbar, editor/deptbanner/settings remain; real station window `PrintWindow` shows one native bar titled `Command Prompt - INVC`; Playwright asserts `#winbar` count 0 and title updates to `Test Shop - Command Prompt - INVC`/`Test Shop - Test Console` |
| Department grid | Removed grey cell/row borders and header band; kept green header underline; added 2px white `border-left` between C-ID and BIN in rows with aligned text padding | Playwright computed styles: first cell border-right none, row border-bottom none, header right border none, BIN left border 2px solid rgb(255,255,255), green header line rgb(156,204,101); header/row x columns still equal; live visual screenshot checked |
| Prompt | `ui.prompt` default `{operator}@{shop}>`, max 80 runes; expands `{operator}/{user}/{name}` and `{shop}/{station}/{host}`; fallback `invc`/`shop`; used by `#ps1` and echoed command lines | CLI test expects new default and rejects 81-char prompt; Playwright initial `invc@shop>`, after `shop_name = Test Shop` becomes `invc@Test Shop>`, after editor `ui.prompt = ->` becomes `->`; live station window shows `invc@shop>` |
| Docs | ADR 0022 + review; ADR 0021 marked partially superseded; README/MANUAL/hosting/ARCHITECTURE/known-issues/roadmap/BUILDPLAN/CHANGELOG/HANDOFF/api updated | Docs diff |

## Correctness / safety review

- Prompt placeholder replacement operates on textContent only; `ui.prompt` is
  validated nonempty/<=80 runes in CLI; legacy literal prompts pass through.
- Removing `window/control` drops unused attack surface (no window-owning action
  endpoint); fullscreen endpoint/validation left unchanged with existing tests.
- White divider overlaps no text because padding absorbs the 2px border; mobile
  4-column collapse still hides secondary columns; no horizontal overflow.
- Working note: a Win32 attempt to strip the native caption on the Chromium/Edge
  window was rejected because Chromium draws its app frame in the client area;
  removed rather than shipping a broken/extra feature.

## Limits

- Native titlebar look is OS/browser themed; only its title text follows settings.
- Legacy custom prompt values longer than 80 runes (not possible before v0.9.1)
  are rejected; blank prompt placeholders use `invc`/`shop` rather than OS
  username/hostname.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Playwright settings/chrome/grid suite PASS (single bar, title, prompt, grid
  borders, menu/editor, 390px); existing keys/inspector/look-check/fullscreen/
  scan/photo suites PASS; seeded 155-item dept paging PASS; live station window
  capture verified one native bar.
- `scripts/build.ps1 -Version v0.9.1` 6 binaries + 6 zips + 12-entry SHA256SUMS;
  root `invc.exe` v0.9.1; live station health v0.9.1.
