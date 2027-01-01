/** What a key press in a terminal means to SSHivo. null: let the terminal have it. */
export type TerminalKey = 'copy' | 'paste' | 'search' | 'handled' | 'app' | null

export function terminalKey(e: KeyboardEvent): TerminalKey {
  if (e.type !== 'keydown' || !e.ctrlKey) return null
  const k = e.key.toLowerCase()
  const ours = e.shiftKey ? ({ c: 'copy', v: 'paste', f: 'search' } as const)[k] : undefined
  if (ours) {
    // The browser has its own Ctrl+Shift+V (paste as plain text). Without this the text arrives twice.
    e.preventDefault()
    // Holding the keys a little too long must not paste again either.
    return e.repeat ? 'handled' : ours
  }
  // Shortcuts that App.svelte handles.
  if (k === 'tab' || (!e.shiftKey && ['t', 'w', 'k', ','].includes(k))) return 'app'
  return null
}
