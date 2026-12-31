// Thin wrapper over the generated Wails bindings.
// `api.SomeGoMethod(args)` calls App.SomeGoMethod on the Go side.
import { EventsOn } from '../../wailsjs/runtime/runtime'

type Fn = (...args: any[]) => Promise<any>

export const api: Record<string, Fn> = new Proxy(
  {},
  {
    get:
      (_t, name: string) =>
      (...args: any[]) => {
        const fn = (window as any).go?.main?.App?.[name]
        if (!fn) return Promise.reject(new Error('backend method missing: ' + name))
        return fn(...args)
      },
  },
) as Record<string, Fn>

/** Subscribe to a backend event. Returns an unsubscribe function. */
export function on<T = any>(event: string, cb: (data: T) => void): () => void {
  return EventsOn(event, cb as any)
}

export function errText(e: unknown): string {
  if (typeof e === 'string') return e
  if (e && typeof e === 'object' && 'message' in e) return String((e as any).message)
  return String(e)
}

export function b64ToBytes(s: string): Uint8Array {
  const bin = atob(s)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}
