import { expect, test, vi } from 'vitest'
import { backend, screen } from '../test/setup'
import {
  applyFonts,
  applyTheme,
  loadTheme,
  termFamily,
  TERM_FALLBACK,
  uiFamily,
  wantedTheme,
  xtermTheme,
} from './theme'
import type { Settings, Theme } from './types'

const settings = (s: Partial<Settings> = {}) =>
  ({ theme: 'system', darkTheme: 'Ember', lightTheme: 'Daylight', customTheme: '', ...s }) as Settings

const theme = {
  name: 'T',
  base: 'light',
  colors: { accent: '#112233', surface_hover: '#445566' },
  terminal: {
    background: '#000001',
    foreground: '#000002',
    cursor: '#000003',
    cursorAccent: '#000004',
    selection: '#000005',
    ansi: Array.from({ length: 16 }, (_, i) => '#0000' + (16 + i).toString(16)),
  },
  fonts: { ui: 'Inter', terminal: '', uiSize: 15, terminalSize: 0 },
} as unknown as Theme

test('system follows the light or dark setting of the computer', () => {
  expect(wantedTheme(settings())).toBe('Ember')
  screen.dark = false
  expect(wantedTheme(settings())).toBe('Daylight')
  expect(wantedTheme(settings({ lightTheme: '' }))).toBe('light')
})

test('explicit choices win over the system', () => {
  screen.dark = false
  expect(wantedTheme(settings({ theme: 'dark' }))).toBe('dark')
  expect(wantedTheme(settings({ theme: 'custom', customTheme: 'Mine' }))).toBe('Mine')
  expect(wantedTheme(settings({ theme: 'custom' }))).toBe('Daylight')
})

test('a broken theme file falls back to the built-in one', async () => {
  backend.GetTheme = vi.fn(async (name: unknown) => {
    if (name === 'Ember') throw 'bad file'
    return { name }
  })
  expect(await loadTheme(settings())).toEqual({ name: 'dark' })
})

test('colours become CSS variables', () => {
  applyTheme(theme, settings())
  const root = document.documentElement
  expect(root.style.getPropertyValue('--accent')).toBe('#112233')
  expect(root.style.getPropertyValue('--surface-hover')).toBe('#445566')
  expect(root.style.getPropertyValue('--ui-size')).toBe('15px')
  expect(root.dataset.base).toBe('light')
})

test('fonts: the setting beats the theme, and a fallback is always there', () => {
  expect(uiFamily(theme, settings())).toMatch(/^"Inter",/)
  expect(uiFamily(theme, settings({ uiFont: 'My Font' }))).toMatch(/^"My Font",/)
  expect(termFamily(theme, settings())).toBe(TERM_FALLBACK)
})

test('font file names cannot break out of the style sheet', () => {
  applyFonts([{ file: 'a"b).ttf', family: 'Evil"}body{display:none', weight: 400, style: 'normal' }])
  const css = document.getElementById('user-fonts')!.textContent!
  expect(css).toContain('/_fonts/a%22b')
  expect(css.match(/font-family:"([^"]*)"/)![1]).toBe('Evil}body{display:none')
})

test('the 16 terminal colours keep their order', () => {
  const x = xtermTheme(theme)
  expect([x.black, x.white, x.brightBlack, x.brightWhite]).toEqual(['#000010', '#000017', '#000018', '#00001f'])
})
