import { api } from './api'
import type { FontFile, Settings, Theme } from './types'

const root = document.documentElement

export const ANSI_NAMES = [
  'black',
  'red',
  'green',
  'yellow',
  'blue',
  'magenta',
  'cyan',
  'white',
  'bright black',
  'bright red',
  'bright green',
  'bright yellow',
  'bright blue',
  'bright magenta',
  'bright cyan',
  'bright white',
]

let fontStyle: HTMLStyleElement | null = null

/** Registers every file in the fonts folder as an @font-face. */
export function applyFonts(files: FontFile[]) {
  if (!fontStyle) {
    fontStyle = document.createElement('style')
    fontStyle.id = 'user-fonts'
    document.head.appendChild(fontStyle)
  }
  const stamp = Date.now()
  fontStyle.textContent = files
    .map(
      (f) =>
        `@font-face{font-family:"${f.family.replace(/"/g, '')}";src:url("/_fonts/${encodeURIComponent(f.file)}?v=${stamp}");font-weight:${f.weight};font-style:${f.style};font-display:swap}`,
    )
    .join('\n')
}

function quote(family: string): string {
  const f = family.trim()
  if (!f) return ''
  return /[,"']/.test(f) ? f : `"${f}"`
}

export const UI_FALLBACK = `"Segoe UI Variable Text","Segoe UI",system-ui,-apple-system,"Helvetica Neue",Arial,sans-serif`
export const TERM_FALLBACK = `"Cascadia Code","Cascadia Mono",Consolas,"JetBrains Mono","SF Mono",Menlo,"DejaVu Sans Mono",monospace`

export function uiFamily(theme: Theme, s: Settings): string {
  const pick = s.uiFont || theme.fonts?.ui
  return pick ? `${quote(pick)},${UI_FALLBACK}` : UI_FALLBACK
}

export function termFamily(theme: Theme, s: Settings): string {
  const pick = s.termFont || theme.fonts?.terminal
  return pick ? `${quote(pick)},${TERM_FALLBACK}` : TERM_FALLBACK
}

/** Writes the theme into CSS variables on <html>. */
export function applyTheme(theme: Theme, s: Settings) {
  for (const [k, v] of Object.entries(theme.colors)) {
    root.style.setProperty('--' + k.replace(/_/g, '-'), v)
  }
  root.dataset.base = theme.base
  root.style.colorScheme = theme.base
  root.style.setProperty('--font-ui', uiFamily(theme, s))
  root.style.setProperty('--font-term', termFamily(theme, s))
  const size = s.uiFontSize || theme.fonts?.uiSize || 13
  root.style.setProperty('--ui-size', size + 'px')
}

/** Which theme file should be shown for the current settings? */
export function wantedTheme(s: Settings): string {
  if (s.theme === 'dark') return 'dark'
  if (s.theme === 'light') return 'light'
  if (s.theme === 'custom' && s.customTheme) return s.customTheme
  const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
  return (prefersDark ? s.darkTheme : s.lightTheme) || (prefersDark ? 'dark' : 'light')
}

export async function loadTheme(s: Settings): Promise<Theme> {
  const want = wantedTheme(s)
  try {
    return await api.GetTheme(want)
  } catch {
    return await api.GetTheme(window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
  }
}

export function xtermTheme(t: Theme) {
  const a = t.terminal.ansi
  return {
    background: t.terminal.background,
    foreground: t.terminal.foreground,
    cursor: t.terminal.cursor,
    cursorAccent: t.terminal.cursorAccent,
    selectionBackground: t.terminal.selection,
    black: a[0],
    red: a[1],
    green: a[2],
    yellow: a[3],
    blue: a[4],
    magenta: a[5],
    cyan: a[6],
    white: a[7],
    brightBlack: a[8],
    brightRed: a[9],
    brightGreen: a[10],
    brightYellow: a[11],
    brightBlue: a[12],
    brightMagenta: a[13],
    brightCyan: a[14],
    brightWhite: a[15],
  }
}
