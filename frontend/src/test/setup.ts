// What the app expects from the Wails window, without a Go backend.
import { beforeEach, type Mock } from 'vitest'

export const backend: Record<string, Mock<(...args: unknown[]) => Promise<unknown>> | undefined> = {}
export const screen = { dark: true }

beforeEach(() => {
  for (const k of Object.keys(backend)) delete backend[k]
  screen.dark = true
  window.go = { main: { App: backend } }
  window.matchMedia = (q) =>
    ({ matches: q.includes('dark') === screen.dark, addEventListener() {} }) as unknown as MediaQueryList
})
