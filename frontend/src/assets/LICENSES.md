# Codex third-party asset notices

This file documents every third-party asset bundled into `frontend/src/assets/`.

All assets were extracted from the official Microsoft Store Codex build
(`C:\Program Files\WindowsApps\OpenAI.Codex_*\app\resources\app.asar`).
They are mirrored here only as the verified visual baseline for the
in-house Wails rebuild. No remote assets were downloaded; if a needed
asset cannot be sourced from the official bundle or another permissively
licensed upstream, the corresponding UI element degrades to text.

## Fonts

- **OpenAI Sans** (regular 400, medium 500) — bundled with Codex, used
  as the primary UI font. License: bundled with the upstream Codex
  application; see `THIRD_PARTY_NOTICES.txt` in the WindowsApps Codex
  install.
- **Carlito** (regular 400, bold 700) — bundled with Codex, used for the
  code / monospace family. License: SIL Open Font License 1.1
  (see `OFL.txt` upstream).

## Pets / spritesheets

`frontend/src/assets/pets/` — sprite sheets are direct copies of the
official Codex desktop pet bundles:

- bsod-spritesheet-v5-*.webp
- codex-spritesheet-v6-*.webp
- dewey-spritesheet-v5-*.webp
- fireball-spritesheet-v5-*.webp
- hoots-spritesheet-v8-*.webp
- null-signal-spritesheet-v7-*.webp
- rocky-spritesheet-v5-*.webp
- seedy-spritesheet-v10-*.webp
- stacky-spritesheet-v6-*.webp

Source: Codex app.asar `webview/assets/`. License: bundled with the
upstream Codex application; no redistribution outside the Codex app is
intended.

## Plugins / apps icons

`frontend/src/assets/plugins/` — 27 IDE/terminal app icons (`android-studio`,
`antigravity`, `bbedit`, `cmder`, `cursor`, `emacs`, `file-explorer`,
`finder`, `ghostty`, `goland`, `intellij`, `iterm2`,
`microsoft-terminal`, `phpstorm`, `pycharm`, `rider`, `rustrover`,
`sublime-text`, `terminal`, `textmate`, `vscode`, `vscode-insiders`,
`warp`, `webstorm`, `windsurf`, `xcode`, `zed`).

Source: Codex app.asar `webview/apps/`. Each icon is the upstream
application's own brand mark. Trademarks belong to their respective
owners and are used here only to populate the Codex Plugins UI in a
faithful 1:1 reproduction of the upstream layout.

## Hero / brand media

- `codex-home-hero-light-still-*.png` / `*.mp4`
- `codex-home-hero-dark-still-*.png` / `*.mp4`
- `codex-app-ga-logo-*.png`

Source: Codex app.asar `webview/assets/`. License: bundled with the
upstream Codex application.