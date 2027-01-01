// What the app expects from the Wails window, without a Go backend.
import { beforeEach, vi } from 'vitest'

export const backend: Record<string, ReturnType<typeof vi.fn>> = {}
export const screen = { dark: true }

beforeEach(() => {
  for (const k of Object.keys(backend)) delete backend[k]
  screen.dark = true
  const w = window as any
  w.go = { main: { App: backend } }
  w.matchMedia = (q: string) => ({ matches: q.includes('dark') === screen.dark, addEventListener() {} })
})
