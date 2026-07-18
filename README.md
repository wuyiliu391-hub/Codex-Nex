# Codex (Wails)

Windows desktop coding agent built with **Wails v2 + Go + Vanilla JS**.

## Layout

| Path | Role |
|------|------|
| `main.go`, `app.go`, `app_services.go` | Wails entry and frontend API surface |
| `frontend/` | UI (static assets + ES modules) |
| `internal/` | agent, llm, tools, store, mcp, ... |
| `build/` | Wails packaging scaffold |
| `scripts/` | `build.ps1` and smoke helpers |
| `bin/` | optional helper binaries (e.g. `rg.exe`) |
| `assets/` | optional runtime data (OCR traineddata) |
| `site/` | marketing / landing page (Cloudflare Worker) |
| `docs/` | design notes and analysis |
| `_reference/` | **not** part of the app build (study material only) |

`_reference/` contents:

- `anybox/` — third-party Anybox monorepo (reference)
- `official_codex/` — official Codex unpack (reference only)
- `official_extract/` — older extract (reference only)
- `screenshots/` — UI comparison captures

Root is **only the product source**. Research dumps and unrelated products live under `_reference/`.

## Develop

Requirements: Go 1.22+, [Wails v2](https://wails.io), WebView2 (Windows).

```powershell
# Dev (hot reload)
wails dev

# Release binary -> build\bin\Codex.exe
.\scripts\build.ps1
```

Optional: put `rg.exe` in `bin\` so the GUI process can find ripgrep even with a stripped PATH.

## Docs

- [Three-way analysis (Anybox / this app / official)](docs/ANALYSIS.md)
- [Reference material index](_reference/README.md)

## Notes

- Title in `main.go` is currently `ChatGPT Work` (legacy); product name in `wails.json` is `Codex`.
- `_reference/` is for local study only — do not redistribute official extracts.
