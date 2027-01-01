<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { Terminal } from '@xterm/xterm'
  import { FitAddon } from '@xterm/addon-fit'
  import { SearchAddon } from '@xterm/addon-search'
  import { WebLinksAddon } from '@xterm/addon-web-links'
  import { Unicode11Addon } from '@xterm/addon-unicode11'
  import { WebglAddon } from '@xterm/addon-webgl'
  import '@xterm/xterm/css/xterm.css'
  import { api, b64ToBytes, errText, on } from './api'
  import { app, termIds } from './store.svelte'
  import { termFamily, xtermTheme } from './theme'
  import type { Leaf } from './types'

  let {
    leaf,
    visible,
    focused,
    onfocus,
    onclose,
  }: {
    leaf: Leaf
    visible: boolean
    focused: boolean
    onfocus: () => void
    onclose: () => void
  } = $props()

  let host: HTMLDivElement
  let term: Terminal
  let fit: FitAddon
  let search: SearchAddon
  let webgl: WebglAddon | null = null
  let termId = ''
  let offs: (() => void)[] = []
  let ro: ResizeObserver
  let status = $state('connecting')
  let message = $state('')
  let searchOpen = $state(false)
  let query = $state('')
  let ctx = $state<{ x: number; y: number } | null>(null)
  let pendingFit = 0

  function setState(s: string, m = '') {
    status = s
    message = m
    app.termStates[leaf.id] = s
  }

  async function connect() {
    setState('connecting')
    term.reset()
    const cols = term.cols,
      rows = term.rows
    try {
      const sp = leaf.spec
      let id: string
      if (sp.kind === 'ssh') id = await api.OpenSSH(sp.hostId, cols, rows)
      else if (sp.kind === 'quick') id = await api.OpenQuick(sp.target, cols, rows)
      else if (sp.kind === 'local') id = await api.OpenLocal(sp.shellId, cols, rows)
      else if (sp.hostId) id = await api.OpenSSH(sp.hostId, cols, rows)
      else id = await api.OpenSerialPort(sp.cfg, cols, rows)
      termId = id
      termIds.set(leaf.id, id)
      offs.push(
        on<string>('term:data:' + id, (b64) => term.write(b64ToBytes(b64))),
        on<{ state: string; message: string }>('term:state:' + id, (s) => {
          setState(s.state, s.message)
          // The shell ended on its own (e.g. you typed `exit`): just close the pane, no card.
          // Errors and unexpected drops still show the card so you can read why and reconnect.
          if (s.state === 'closed' && (s.message === '' || s.message === 'Process exited')) onclose()
        }),
      )
      const st = await api.TermState(id)
      if (st && status === 'connecting') setState(st)
    } catch (e) {
      setState('error', errText(e))
    }
  }

  function cleanupConn() {
    for (const o of offs) o()
    offs = []
    if (termId) {
      api.CloseTerm(termId)
      termIds.delete(leaf.id)
      termId = ''
    }
  }

  function reconnect() {
    cleanupConn()
    connect()
  }

  function applyOptions() {
    const s = app.settings
    const t = app.theme
    if (!term || !t) return
    term.options.theme = xtermTheme(t)
    term.options.fontFamily = termFamily(t, s)
    term.options.fontSize = s.termFontSize || t.fonts?.terminalSize || 14
    term.options.lineHeight = s.lineHeight || 1.15
    term.options.cursorStyle = s.cursorStyle || 'block'
    term.options.cursorBlink = !!s.cursorBlink
    term.options.scrollback = s.scrollback || 10000
    refit()
  }

  function refit() {
    cancelAnimationFrame(pendingFit)
    pendingFit = requestAnimationFrame(() => {
      if (!visible || !host || host.clientWidth < 20 || host.clientHeight < 20) return
      try {
        fit.fit()
      } catch {}
    })
  }

  function setGpu(on: boolean) {
    if (on && !webgl) {
      try {
        webgl = new WebglAddon()
        webgl.onContextLoss(() => {
          webgl?.dispose()
          webgl = null
        })
        term.loadAddon(webgl)
      } catch {
        webgl = null
      }
    } else if (!on && webgl) {
      webgl.dispose()
      webgl = null
    }
  }

  async function paste() {
    try {
      const t = await api.ClipboardGet()
      if (t) term.paste(t)
    } catch {}
  }

  async function copy() {
    const sel = term.getSelection()
    if (sel) await api.ClipboardSet(sel)
  }

  onMount(() => {
    const t = app.theme!
    const s = app.settings
    term = new Terminal({
      allowProposedApi: true,
      theme: xtermTheme(t),
      fontFamily: termFamily(t, s),
      fontSize: s.termFontSize || t.fonts?.terminalSize || 14,
      lineHeight: s.lineHeight || 1.15,
      cursorStyle: s.cursorStyle || 'block',
      cursorBlink: !!s.cursorBlink,
      scrollback: s.scrollback || 10000,
      macOptionIsMeta: true,
      allowTransparency: false,
      convertEol: false,
    })
    fit = new FitAddon()
    search = new SearchAddon()
    term.loadAddon(fit)
    term.loadAddon(search)
    term.loadAddon(
      new WebLinksAddon((_e, uri) => {
        api.OpenURL(uri)
      }),
    )
    const u11 = new Unicode11Addon()
    term.loadAddon(u11)
    term.unicode.activeVersion = '11'
    term.open(host)
    setGpu(s.gpuRendering)

    term.onData((d) => {
      if (!termId) return
      const tab = app.tabs.find((x) => x.kind === 'term' && 'root' in x && x.focused === leaf.id) as any
      if (tab?.broadcast) {
        // mirror input to every pane of this tab
        const all: string[] = []
        const walk = (n: any): void => {
          if (n.type === 'leaf') all.push(n.id)
          else {
            walk(n.a)
            walk(n.b)
          }
        }
        walk(tab.root)
        for (const l of all) {
          const id = termIds.get(l)
          if (id) api.WriteTerm(id, d)
        }
      } else api.WriteTerm(termId, d)
    })
    term.onResize(({ cols, rows }) => {
      if (termId) api.ResizeTerm(termId, cols, rows)
    })
    term.onSelectionChange(() => {
      if (app.settings.copyOnSelect && term.hasSelection()) copy()
    })
    term.attachCustomKeyEventHandler((e) => {
      if (e.type !== 'keydown') return true
      const k = e.key.toLowerCase()
      if (e.ctrlKey && e.shiftKey && k === 'c') {
        copy()
        return false
      }
      if (e.ctrlKey && e.shiftKey && k === 'v') {
        paste()
        return false
      }
      if (e.ctrlKey && e.shiftKey && k === 'f') {
        searchOpen = true
        setTimeout(() => (host.querySelector('.search-in') as HTMLInputElement)?.focus(), 0)
        return false
      }
      // let app-level shortcuts through
      if (e.ctrlKey && (k === 'tab' || (!e.shiftKey && (k === 't' || k === 'w' || k === 'k' || k === ','))))
        return false
      return true
    })

    ro = new ResizeObserver(refit)
    ro.observe(host)
    refit()
    // connect after first layout so we send the right size
    setTimeout(() => {
      try {
        fit.fit()
      } catch {}
      connect()
    }, 30)
  })

  onDestroy(() => {
    ro?.disconnect()
    cleanupConn()
    webgl?.dispose()
    term?.dispose()
    delete app.termStates[leaf.id]
  })

  // react to settings/theme/visibility changes
  $effect(() => {
    app.theme
    app.settings.termFont
    app.settings.termFontSize
    app.settings.lineHeight
    app.settings.cursorStyle
    app.settings.cursorBlink
    app.settings.scrollback
    app.fonts
    if (term) applyOptions()
  })
  $effect(() => {
    if (term) setGpu(app.settings.gpuRendering)
  })
  $effect(() => {
    if (visible && term) {
      refit()
    }
  })
  $effect(() => {
    if (focused && visible && term) term.focus()
  })

  function onSearch(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      searchOpen = false
      search.clearDecorations()
      term.focus()
    } else if (e.key === 'Enter') {
      if (e.shiftKey) search.findPrevious(query)
      else search.findNext(query)
    }
  }

  function onContext(e: MouseEvent) {
    e.preventDefault()
    if (app.settings.rightClickPaste) {
      if (term.hasSelection()) copy()
      else paste()
      return
    }
    ctx = { x: e.clientX, y: e.clientY }
  }
</script>

<svelte:window onclick={() => (ctx = null)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="wrap" onmousedown={onfocus} oncontextmenu={onContext} style:background={app.theme?.terminal.background}>
  <div class="host" bind:this={host}></div>

  {#if searchOpen}
    <div class="search">
      <input
        class="input search-in"
        placeholder="Find"
        bind:value={query}
        oninput={() => search.findNext(query, { incremental: true })}
        onkeydown={onSearch}
      />
      <button class="btn sm ghost" onclick={() => search.findPrevious(query)} title="Previous">↑</button>
      <button class="btn sm ghost" onclick={() => search.findNext(query)} title="Next">↓</button>
      <button
        class="btn sm ghost"
        onclick={() => {
          searchOpen = false
          search.clearDecorations()
          term.focus()
        }}
      >
        ✕
      </button>
    </div>
  {/if}

  {#if status === 'connecting' || status === 'reconnecting'}
    <div class="badge">
      <span class="dot wait"></span>{status === 'connecting' ? 'Connecting…' : 'Reconnecting…'}
      {message}
    </div>
  {/if}

  {#if status === 'closed' || status === 'error'}
    <!-- A login that worked but gave no shell keeps the server's own words readable above the card. -->
    <div class="overlay" class:note={status === 'closed' && message.startsWith('Signed in')}>
      <div class="card">
        <div class:err={status === 'error'}>
          {status === 'error'
            ? 'Connection failed'
            : message.startsWith('Signed in')
              ? 'Signed in, but no shell'
              : 'Session closed'}
        </div>
        {#if message}<div class="muted selectable msg">{message}</div>{/if}
        <div class="row" style="margin-top:10px;justify-content:center">
          <button class="btn primary" onclick={reconnect}>Reconnect</button>
          <button class="btn" onclick={onclose}>Close pane</button>
        </div>
      </div>
    </div>
  {/if}

  {#if ctx}
    <div class="menu" style:left="{ctx.x}px" style:top="{ctx.y}px">
      <button onclick={copy} disabled={!term?.hasSelection()}>Copy</button>
      <button onclick={paste}>Paste</button>
      <button onclick={() => term.selectAll()}>Select all</button>
      <hr />
      <button
        onclick={() => {
          searchOpen = true
        }}
      >
        Find…
      </button>
      <button onclick={() => term.clear()}>Clear</button>
    </div>
  {/if}
</div>

<style>
  .wrap {
    position: relative;
    width: 100%;
    height: 100%;
    overflow: hidden;
  }
  .host {
    position: absolute;
    inset: 6px 4px 4px 8px;
  }
  :global(.host .xterm) {
    height: 100%;
  }
  :global(.host .xterm-viewport) {
    background: transparent !important;
  }
  .search {
    position: absolute;
    top: 8px;
    right: 18px;
    display: flex;
    gap: 4px;
    background: var(--surface);
    border: 1px solid var(--outline);
    padding: 4px;
    border-radius: var(--radius-sm);
    z-index: 5;
    box-shadow: 0 4px 14px var(--shadow);
  }
  .search .input {
    width: 200px;
  }
  .badge {
    position: absolute;
    top: 8px;
    left: 50%;
    transform: translateX(-50%);
    background: var(--surface);
    border: 1px solid var(--outline);
    border-radius: 14px;
    padding: 2px 12px;
    display: flex;
    gap: 8px;
    align-items: center;
    z-index: 5;
    color: var(--secondary);
  }
  .overlay {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    background: color-mix(in srgb, var(--window) 70%, transparent);
    z-index: 6;
  }
  .overlay.note {
    align-items: flex-end;
    background: none;
    pointer-events: none;
    padding-bottom: 16px;
  }
  .overlay.note .card {
    pointer-events: auto;
    box-shadow: 0 6px 24px var(--shadow);
  }
  .overlay .card {
    text-align: center;
    min-width: 280px;
    max-width: 520px;
  }
  .msg {
    margin-top: 6px;
    word-break: break-word;
  }
</style>
