import { expect, test } from 'vitest'
import { terminalKey } from './terminalKeys'

const press = (key: string, init: KeyboardEventInit = {}, type = 'keydown') => {
  const e = new KeyboardEvent(type, { key, ctrlKey: true, cancelable: true, ...init })
  return { does: terminalKey(e), browserStopped: e.defaultPrevented }
}

test('Ctrl+Shift+V pastes once: the browser must not paste as well', () => {
  expect(press('V', { shiftKey: true })).toEqual({ does: 'paste', browserStopped: true })
})

test('holding Ctrl+Shift+V does not paste again', () => {
  expect(press('V', { shiftKey: true, repeat: true })).toEqual({ does: 'handled', browserStopped: true })
})

test('releasing the keys does nothing', () => {
  expect(press('V', { shiftKey: true }, 'keyup').does).toBeNull()
})

test('copy and search', () => {
  expect(press('C', { shiftKey: true })).toEqual({ does: 'copy', browserStopped: true })
  expect(press('F', { shiftKey: true })).toEqual({ does: 'search', browserStopped: true })
})

test('app shortcuts are left for the app, everything else goes to the shell', () => {
  for (const k of ['t', 'w', 'k', ',', 'Tab']) expect(press(k).does).toBe('app')
  for (const k of ['c', 'v', 'f', 'd', 'z']) expect(press(k)).toEqual({ does: null, browserStopped: false })
  expect(press('T', { shiftKey: true }).does).toBeNull()
  expect(press('v', { ctrlKey: false }).does).toBeNull()
})
