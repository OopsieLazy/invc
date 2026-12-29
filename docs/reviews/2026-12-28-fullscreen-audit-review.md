# Review — real fullscreen, Esc-to-windowed, and codebase audit trim (v0.2.0)

- **Date:** 2026-12-28
- **Scope:** remove in-page fake Linux titlebar; make `--fullscreen` hide the OS bar
  and Esc restore the normal 1024x640 window; audit the full codebase and trim
  obsolete/unused code; verify docs/API; answer the Postgres sizing question.
- **Decision record:** `docs/decisions/0014-fullscreen-window-and-audit-trim.md`

## UX changes

| Requirement | Implementation | Evidence |
| --- | --- | --- |
| Fullscreen hides OS bar | `chromiumWindowArgs` always passes `--window-size=1024,640` and adds `--start-fullscreen` for `--fullscreen`; real Edge test window rect `0,0..1920,1080` covers the 1920x1080 screen whose work area ends at 1040 (taskbar hidden) | Real `invc station --fullscreen` e2e; unit test checks both args |
| Esc returns to normal mode | Page Esc peels layers then calls `POST /api/v1/window/fullscreen {fullscreen:false}`; Windows helper finds the launched browser window, checks actual fullscreen, sends F11; endpoint no-ops if windowed | Edges: `1920x1080` -> Esc -> `1024x640`; second Esc unchanged; F11 -> `1920x1080` -> Esc -> `1024x640`; handler unit test |
| No fake OS chrome | Removed `#bar`, app icon, version fetch, `key` button and `.wbtn` decorative glyphs; `#term` fills window; `key` command opens token bar; CSS button class renamed `.barbtn` -> `.tbtn` | Playwright: no `#bar`/`.wbtn`, term `1024x640` at `y=0`, key command works |
| No middle dots in visible UI | Replaced `·` in CLI stats/health/map/help/usage/serve lines and `/scan` page with ` | ` | Playwright app HTML/scan no `·`; `rg -n '·' internal cmd` empty |
| Honest lifecycle text | Station startup now says "press ctrl+c in this terminal to stop" instead of claiming closing window stops it | Code review; running station log |

## Audit and trims

| Finding | Action |
| --- | --- |
| Galaxy leftovers: `SharedPart`, `Store.SharedParts`, `/api/v1/shared-parts`, SQLite/remote impls | Removed; old `bulkBefore` undo payload handling kept for existing databases |
| Unused tidy/doctor bulk-edit path: `ItemPatch`, `Store.BulkUpdate`, `/api/v1/items/bulk-update`, remote impl, dead validation assertion | Removed; docs/api.md updated |
| Unused `App.UpdatedExe`, placeholder `var _ = context.Background`, unused `context` import | Removed |
| Stale package comments (cli "no browser app"; store "INV.OS"; BomLine galaxy comment) | Updated |
| Stripped-prefix reverse proxy dropped `/app` and `/info` (`isAppPath`) | Added both; server test covers stripped `/app`, `/info`, `/scan` |
| `serve` update summary printed middle dots | Replaced with ` | ` |
| README/MANUAL/hosting/known-issues still described the v0.1.9 titlebar/decorative buttons | Rewritten for real fullscreen/Esc/no titlebar |
| Docs screenshot still showed fake titlebar | Regenerated `docs/assets/app-window.png` (1024x640, no bar) |
| Postgres question | Documented in `docs/ARCHITECTURE.md`: not needed for a single-shop SQLite-sized inventory; Store seam preserves optional future Postgres for multi-tenant SaaS only |

No bundler/framework/runtime dependency was added; the UI stayed one inline-script
HTML file and the binary stays CGO-free.

## Verification gate

- `gofmt -l .` empty
- `go vet ./...` clean
- `go test ./...` all packages pass (new window endpoint 400/501/200/500 tests,
  stripped-prefix page checks, fullscreen+size window args test)
- Playwright v0.2.0 UI check, keyboard navigation suite, `/scan` frontend suite all
  PASS against the rebuilt station; no external requests/console errors
- Real fullscreen/Esc e2e on Windows/Edge PASS (rects above)
- Cross-build 6 targets + `SHA256SUMS` via `scripts/build.ps1 -Version v0.2.0`

## Honest limits

- Esc-to-windowed sends synthetic F11: verified on Windows/Edge; Linux needs
  `xdotool` (X11/XWayland), macOS needs Accessibility permission; native
  F11/Ctrl+Cmd+F always works.
- Closing the browser window does not stop the station server (by design; stop via
  Ctrl+C/Stop-Process/service manager).
- Removing the two unused HTTP endpoints is a minor API break (no CLI/UI caller).
- Linux shell scripts/CI still not executed on this Windows-only host; signing and
  GitHub release remain owner ops.
