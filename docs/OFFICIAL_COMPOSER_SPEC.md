# Official Codex composer dimensions (extracted)

Source: `_reference/official_codex/webview/assets/`
- `app-CsojUw70.css` (design tokens)
- `thread-layout-CCPSNs29.js`
- `composer-layout-DIrWNnBL.js` + `composer-layout-Bytmj9aX.css`
- `right-panel-composer-overlay-scroll-reserve-CYtC_M94.js`
- `local-conversation-turn-BeNc9aYT.js` (user message align)

## Base
| Token | Value | px |
|------|-------|----|
| `--spacing` | `.25rem` | 4 |
| `--text-base` (electron) | `14px` | 14 |
| `--codex-corner-radius-scale` | `1.25` | |

## Thread / content width
| Token | Value | px |
|------|-------|----|
| `--thread-content-max-width` | `48rem` | **768** |
| Thread column classes | `mx-auto w-full max-w-(--thread-content-max-width) px-toolbar` | |
| `--padding-toolbar` (electron) | `spacing * 4` | **16** |

## Composer shell (bottom)
| Token | Value | px |
|------|-------|----|
| `--composer-inline-overhang` | `spacing * 6` | **24** |
| `--home-composer-inline-inset` | `spacing * 3.25` | **13** |
| `--composer-adjacent-max-width` | `thread + 2*overhang - 2*inset` | **~790** |
| Bottom inset | `--thread-floating-content-bottom-inset` | **16** |
| Overlay reserve height | `102 + 16` | **118** |
| Single-line radius | `spacing * 5.5` | **22** |
| Multiline radius | `radius-3xl-base(1.25rem) * 1.25` | **25** |
| Button size | `spacing * 7` | **28** |
| Surface class | `composer-surface-chrome relative flex flex-col` | border via elevation |
| Footer row | `grid grid-cols-[auto_minmax(0,1fr)_auto] gap-2 px-2 py-1` | |

## User messages
| Rule | Value |
|------|-------|
| Row | `flex w-full flex-col items-end justify-end gap-1` |
| Bubble max width | `max-w-[70%]` |

Applied into `frontend/src/styles/tokens.css` + `home.css` + `home.js`.
