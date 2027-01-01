// Typed access to the Go backend.
// `api.SomeGoMethod(args)` calls App.SomeGoMethod on the Go side; backend.ts lists them all.
import { EventsOn } from '../../wailsjs/runtime/runtime'
import type { Backend } from './backend'

type AnyMethod = (...args: unknown[]) => Promise<unknown>

declare global {
  interface Window {
    /** Put there by Wails before the page loads. */
    go?: { main?: { App?: Record<string, AnyMethod | undefined> } }
  }
}

export const api = new Proxy({} as Backend, {
  get:
    (_t, name) =>
    (...args: unknown[]) => {
      const fn = window.go?.main?.App?.[String(name)]
      if (!fn) return Promise.reject(new Error('backend method missing: ' + String(name)))
      return fn(...args)
    },
})

/** Subscribe to a backend event. Returns an unsubscribe function. */
export function on<T = unknown>(event: string, cb: (data: T) => void): () => void {
  return EventsOn(event, (...data: unknown[]) => cb(data[0] as T))
}

export function errText(e: unknown): string {
  if (typeof e === 'string') return e
  if (e && typeof e === 'object' && 'message' in e) return String(e.message)
  return String(e)
}

export function b64ToBytes(s: string): Uint8Array {
  const bin = atob(s)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}
