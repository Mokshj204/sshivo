<script lang="ts">
  import { onDestroy, onMount, tick, untrack } from 'svelte'
  import { api, errText, on } from './api'
  import {
    app,
    confirmDialog,
    confirmReplace,
    hostById,
    inputDialog,
    saveSettings,
    sftpIds,
    toast,
  } from './store.svelte'
  import type { FileEntry, SftpTab as SftpTabT, Transfer } from './types'

  let { tab }: { tab: SftpTabT } = $props()

  type Side = 'local' | 'remote'
  type SortKey = 'name' | 'size' | 'mod'
  interface Pane {
    cwd: string
    input: string
    loading: boolean
    error: string
    sel: Record<string, true>
    anchor: string
    cursor: string
    sortKey: SortKey
    sortDir: 1 | -1
  }

  const MAX_EDIT = 2 << 20 // matches the 2 MiB limit of SftpReadText
  const DND = 'application/x-sshivo-files'
  const SIDES: Side[] = ['local', 'remote']

  const mk = (): Pane => ({
    cwd: '',
    input: '',
    loading: false,
    error: '',
    sel: {},
    anchor: '',
    cursor: '',
    sortKey: 'name',
    sortDir: 1,
  })
  const panes = $state<Record<Side, Pane>>({ local: mk(), remote: mk() })
  // Entry lists can be thousands long; keep them out of the deep proxy.
  let ents = $state.raw<Record<Side, FileEntry[]>>({ local: [], remote: [] })

  let sid = $state('')
  let sids = $state<string[]>([]) // every connection this tab has had, so failed uploads stay listed after reconnecting
  let home = $state('')
  let conn = $state<'connecting' | 'ready' | 'lost' | 'error'>('connecting')
  let connError = $state('')
  let drives = $state<string[]>([])
  let transfersOpen = $state(false)
  let menu = $state<{ x: number; y: number; side: Side } | null>(null)
  let dropOver = $state<{ side: Side; path: string } | null>(null)
  let editor = $state<{
    path: string
    name: string
    text: string
    orig: string
    crlf: boolean
    saving: boolean
    error: string
    warn: string
  } | null>(null)

  const ready = $derived(conn === 'ready')
  const hostLabel = $derived(hostById(tab.hostId)?.label ?? tab.title)
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

  let destroyed = false
  let unsubClosed: (() => void) | null = null
  const navTok: Record<Side, number> = { local: 0, remote: 0 }
  let dragSide: Side | null = null

  // ---------- derived views ----------

  function computeView(side: Side): FileEntry[] {
    const p = panes[side]
    const hidden = app.settings.showHiddenFiles
    const list = ents[side].filter((e) => hidden || !e.name.startsWith('.'))
    const dir = p.sortDir
    const key = p.sortKey
    list.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1
      let c = 0
      if (key === 'size') c = a.isDir || b.isDir ? 0 : a.size - b.size
      else if (key === 'mod') c = a.modTime - b.modTime
      if (c === 0) c = collator.compare(a.name, b.name) * (key === 'name' ? dir : 1)
      else c *= dir
      return c
    })
    return list
  }
  const views = $derived<Record<Side, FileEntry[]>>({ local: computeView('local'), remote: computeView('remote') })

  const myTransfers = $derived(app.transfers.filter((t) => sids.includes(t.sftpId)))
  const activeCount = $derived(myTransfers.filter((t) => t.state === 'queued' || t.state === 'running').length)
  const finishedCount = $derived(myTransfers.length - activeCount)

  // ---------- formatting & paths ----------

  const p2 = (n: number) => String(n).padStart(2, '0')
  function fmtSize(n: number): string {
    if (n < 1024) return n + ' B'
    const u = ['KB', 'MB', 'GB', 'TB']
    let i = -1
    do {
      n /= 1024
      i++
    } while (n >= 1024 && i < u.length - 1)
    return (n >= 100 ? n.toFixed(0) : n.toFixed(1)) + ' ' + u[i]
  }
  function fmtDate(sec: number): string {
    if (!sec) return ''
    const d = new Date(sec * 1000)
    return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}`
  }

  const sepOf = (p: string) => (p.includes('\\') && !p.includes('/') ? '\\' : '/')
  function joinPath(side: Side, dir: string, name: string): string {
    const sep = side === 'remote' ? '/' : sepOf(dir)
    return dir.endsWith(sep) ? dir + name : dir + sep + name
  }
  function remoteParent(p: string): string {
    if (p === '/' || p === '') return '/'
    const t = p.replace(/\/+$/, '')
    const i = t.lastIndexOf('/')
    return i <= 0 ? '/' : t.slice(0, i)
  }
  function driveOf(cwd: string): string {
    const l = cwd.toLowerCase()
    return drives.find((d) => l.startsWith(d.toLowerCase())) ?? ''
  }
  function badName(n: string): string {
    if (!n.trim()) return 'The name cannot be empty.'
    if (/[\\/]/.test(n)) return 'The name cannot contain / or \\.'
    if (n === '.' || n === '..') return 'That name is not allowed.'
    return ''
  }

  // ---------- loading ----------

  async function load(side: Side, target: string): Promise<boolean> {
    const p = panes[side]
    if (side === 'remote' && !ready) return false
    const tok = ++navTok[side]
    p.loading = true
    try {
      let dir = target.trim()
      if (side === 'remote') {
        if (dir === '~' || dir.startsWith('~/')) dir = home.replace(/\/+$/, '') + dir.slice(1)
        dir = dir.replace(/\/{2,}/g, '/')
        if (dir.length > 1) dir = dir.replace(/\/+$/, '')
        if (!dir.startsWith('/') || /(^|\/)\.\.?(\/|$)/.test(dir)) {
          try {
            dir = await api.SftpRealPath(sid, dir || '.')
          } catch {
            /* the listing below reports the real error */
          }
        }
      } else if (/^[A-Za-z]:$/.test(dir)) dir += '\\'
      const list: FileEntry[] = (side === 'local' ? await api.LocalList(dir) : await api.SftpList(sid, dir)) ?? []
      if (tok !== navTok[side]) return false
      const same = dir === p.cwd
      ents = { ...ents, [side]: list }
      p.cwd = dir
      p.input = dir
      p.error = ''
      if (same) {
        const have = new Set(list.map((e) => e.path))
        const keep: Record<string, true> = {}
        for (const k of Object.keys(p.sel)) if (have.has(k)) keep[k] = true
        p.sel = keep
      } else {
        p.sel = {}
        p.anchor = ''
        p.cursor = ''
      }
      return true
    } catch (e) {
      if (tok === navTok[side]) {
        p.error = errText(e)
        p.input = p.cwd
      }
      return false
    } finally {
      if (tok === navTok[side]) p.loading = false
    }
  }

  const reload = (side: Side) => load(side, panes[side].cwd || (side === 'local' ? '' : home))

  async function up(side: Side) {
    const p = panes[side]
    if (!p.cwd) return
    if (side === 'remote') return void (await load('remote', remoteParent(p.cwd)))
    try {
      const parent = await api.LocalParent(p.cwd)
      if (parent && parent !== p.cwd) await load('local', parent)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  function pathKey(e: KeyboardEvent, side: Side) {
    if (e.key === 'Enter') {
      e.preventDefault()
      void load(side, panes[side].input)
    } else if (e.key === 'Escape') {
      panes[side].input = panes[side].cwd
    }
  }

  // ---------- connection ----------

  async function connect() {
    conn = 'connecting'
    connError = ''
    const first = !sids.length
    const oldId = sid
    unsubClosed?.()
    unsubClosed = null
    if (oldId) api.SftpClose(oldId).catch(() => {})
    sid = ''
    try {
      const fromTerm = tab.termId && (first || !tab.hostId)
      const r = await (fromTerm ? api.SftpOpenTerm(tab.termId ?? '') : api.SftpOpen(tab.hostId))
      if (destroyed) {
        api.SftpClose(r.id).catch(() => {})
        return
      }
      sid = r.id
      sids.push(sid)
      sftpIds.set(tab.id, sid)
      home = r.home || '/'
      unsubClosed = on('sftp:closed:' + sid, () => {
        if (!destroyed) conn = 'lost'
      })
      conn = 'ready'
      const start = panes.remote.cwd || r.dir
      if (!(start && (await load('remote', start)))) await load('remote', home)
      if (fromTerm && first && r.source !== 'session')
        toast(
          r.source === 'home'
            ? 'The server does not show which folder the terminal is in, so this is the home folder.'
            : 'This folder was found on the same connection, but it may belong to another pane.',
          'info',
        )
    } catch (e) {
      conn = 'error'
      connError = errText(e)
    }
  }

  onMount(() => {
    void connect()
    void (async () => {
      try {
        const [h, d] = await Promise.all([
          api.LocalHome(),
          app.platform === 'windows' ? api.LocalDrives() : Promise.resolve([]),
        ])
        drives = d ?? []
        await load('local', h)
      } catch (e) {
        panes.local.error = errText(e)
      }
    })()
  })

  onDestroy(() => {
    destroyed = true
    unsubClosed?.()
    sftpIds.delete(tab.id)
    if (sid) api.SftpClose(sid).catch(() => {})
  })

  // ---------- selection ----------

  function selectOnly(side: Side, e: FileEntry) {
    const p = panes[side]
    p.sel = { [e.path]: true }
    p.anchor = p.cursor = e.path
  }

  function selectedEntries(side: Side): FileEntry[] {
    const sel = panes[side].sel
    return views[side].filter((e) => sel[e.path])
  }

  function rangeSelect(side: Side, from: string, to: string, additive: boolean) {
    const v = views[side]
    const a = v.findIndex((e) => e.path === from)
    const b = v.findIndex((e) => e.path === to)
    if (a < 0 || b < 0) return
    const next: Record<string, true> = additive ? { ...panes[side].sel } : {}
    for (let i = Math.min(a, b); i <= Math.max(a, b); i++) next[v[i].path] = true
    panes[side].sel = next
  }

  function rowClick(ev: MouseEvent, side: Side, ent: FileEntry) {
    const p = panes[side]
    if (ev.shiftKey && p.anchor) {
      rangeSelect(side, p.anchor, ent.path, ev.ctrlKey || ev.metaKey)
      p.cursor = ent.path
    } else if (ev.ctrlKey || ev.metaKey) {
      const next = { ...p.sel }
      if (next[ent.path]) delete next[ent.path]
      else next[ent.path] = true
      p.sel = next
      p.anchor = p.cursor = ent.path
    } else selectOnly(side, ent)
  }

  function openEntry(side: Side, ent: FileEntry) {
    if (ent.isDir) void load(side, ent.path)
    else if (side === 'remote') void editFile(ent)
  }

  function sortBy(side: Side, key: SortKey) {
    const p = panes[side]
    if (p.sortKey === key) p.sortDir = p.sortDir === 1 ? -1 : 1
    else {
      p.sortKey = key
      p.sortDir = key === 'name' ? 1 : -1
    }
  }
  const ariaSort = (side: Side, key: SortKey) =>
    panes[side].sortKey !== key ? 'none' : panes[side].sortDir === 1 ? 'ascending' : 'descending'

  function toggleHidden() {
    void saveSettings({ showHiddenFiles: !app.settings.showHiddenFiles })
  }

  function revealCursor(side: Side) {
    void tick().then(() => {
      const i = views[side].findIndex((e) => e.path === panes[side].cursor)
      document.getElementById(`${tab.id}-${side}-${i}`)?.scrollIntoView({ block: 'nearest' })
    })
  }

  function listKey(e: KeyboardEvent, side: Side) {
    if ((e.target as HTMLElement).closest('input, textarea')) return
    const p = panes[side]
    const v = views[side]
    const idx = v.findIndex((x) => x.path === p.cursor)
    const move = (to: number) => {
      if (!v.length) return
      const n = Math.max(0, Math.min(v.length - 1, to))
      e.preventDefault()
      p.cursor = v[n].path
      if (e.shiftKey) rangeSelect(side, p.anchor || v[n].path, v[n].path, false)
      else selectOnly(side, v[n])
      revealCursor(side)
    }
    const sels = selectedEntries(side)
    switch (e.key) {
      case 'ArrowDown':
        return move(idx < 0 ? 0 : idx + 1)
      case 'ArrowUp':
        return move(idx < 0 ? 0 : idx - 1)
      case 'Home':
        return move(0)
      case 'End':
        return move(v.length - 1)
      case 'PageDown':
        return move((idx < 0 ? 0 : idx) + 15)
      case 'PageUp':
        return move((idx < 0 ? 0 : idx) - 15)
      case 'Enter':
        if (sels.length === 1) {
          e.preventDefault()
          openEntry(side, sels[0])
        }
        return
      case 'Backspace':
        e.preventDefault()
        return void up(side)
      case 'Delete':
        if (sels.length) {
          e.preventDefault()
          void del(side, sels)
        }
        return
      case 'F2':
        if (sels.length === 1) {
          e.preventDefault()
          void rename(side, sels[0])
        }
        return
      case 'F5':
        e.preventDefault()
        return void reload(side)
      case 'a':
      case 'A':
        if (e.ctrlKey || e.metaKey) {
          e.preventDefault()
          const all: Record<string, true> = {}
          for (const x of v) all[x.path] = true
          p.sel = all
        }
        return
    }
  }

  // ---------- file operations ----------

  function guard(side: Side): boolean {
    if (side === 'remote' && !ready) {
      toast('Not connected to the server.', 'error')
      return false
    }
    return true
  }

  async function newFolder(side: Side) {
    if (!guard(side) || !panes[side].cwd) return
    const name = await inputDialog('New folder', '', 'Folder name')
    if (name === null) return
    const bad = badName(name)
    if (bad) return void toast(bad, 'error')
    const path = joinPath(side, panes[side].cwd, name.trim())
    try {
      if (side === 'local') await api.LocalMkdir(path)
      else await api.SftpMkdir(sid, path)
      await reload(side)
      panes[side].cursor = path
      panes[side].sel = { [path]: true }
      panes[side].anchor = path
      revealCursor(side)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function rename(side: Side, ent: FileEntry) {
    if (!guard(side)) return
    const name = await inputDialog('Rename', ent.name, 'New name')
    if (name === null || name === ent.name) return
    const bad = badName(name)
    if (bad) return void toast(bad, 'error')
    const to = joinPath(side, panes[side].cwd, name.trim())
    try {
      if (side === 'local') await api.LocalRename(ent.path, to)
      else await api.SftpRename(sid, ent.path, to)
      await reload(side)
      panes[side].sel = { [to]: true }
      panes[side].anchor = panes[side].cursor = to
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function del(side: Side, list: FileEntry[]) {
    if (!guard(side) || !list.length) return
    const shown =
      list
        .slice(0, 6)
        .map((e) => e.name)
        .join(', ') + (list.length > 6 ? `, and ${list.length - 6} more` : '')
    const where = side === 'remote' ? 'on the server' : 'on this computer'
    const ok = await confirmDialog(
      list.length === 1 ? `Delete "${list[0].name}"?` : `Delete ${list.length} items?`,
      `${shown} will be permanently deleted ${where}. Folders are deleted with everything inside.`,
      'Delete',
      true,
    )
    if (!ok) return
    try {
      const paths = list.map((e) => e.path)
      if (side === 'local') await api.LocalDelete(paths)
      else await api.SftpDelete(sid, paths)
    } catch (e) {
      toast(errText(e), 'error')
    }
    await reload(side)
  }

  async function chmod(list: FileEntry[]) {
    if (!guard('remote') || !list.length) return
    const def = list.length === 1 ? (list[0].perm & 0o777).toString(8).padStart(3, '0') : '644'
    const v = await inputDialog(
      'Permissions',
      def,
      'e.g. 755',
      list.length === 1
        ? `Octal mode for "${list[0].name}".`
        : `Octal mode applied to ${list.length} items (not recursive).`,
    )
    if (v === null) return
    const s = v.trim()
    if (!/^0?[0-7]{3}$/.test(s)) return void toast('Enter three octal digits, like 644 or 755.', 'error')
    const mode = parseInt(s, 8)
    try {
      for (const e of list) await api.SftpChmod(sid, e.path, mode)
      toast('Permissions updated', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
    await reload('remote')
  }

  async function copyPath(ent: FileEntry) {
    try {
      await api.ClipboardSet(ent.path)
      toast('Path copied', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ---------- editor ----------

  async function editFile(ent: FileEntry) {
    if (!guard('remote')) return
    if (ent.isDir) return
    if (ent.size > MAX_EDIT) return void toast('That file is larger than 2 MiB. Download it to edit it.', 'error')
    try {
      const text: string = await api.SftpReadText(sid, ent.path)
      if (text.includes('\u0000'))
        return void toast('That looks like a binary file, so it cannot be edited here.', 'error')
      const crlf = text.includes('\r\n')
      const clean = crlf ? text.replace(/\r\n/g, '\n') : text
      editor = {
        path: ent.path,
        name: ent.name,
        text: clean,
        orig: clean,
        crlf,
        saving: false,
        error: '',
        warn: text.includes('�') ? 'This file may not be valid UTF-8. Saving could replace unreadable bytes.' : '',
      }
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  const dirty = $derived(!!editor && editor.text !== editor.orig)

  async function saveEditor(close = false) {
    const ed = editor
    if (!ed || ed.saving) return
    ed.saving = true
    ed.error = ''
    try {
      const out = ed.crlf ? ed.text.replace(/\r?\n/g, '\r\n') : ed.text
      await api.SftpWriteText(sid, ed.path, out)
      ed.orig = ed.text
      toast(`Saved ${ed.name}`, 'ok')
      if (close) editor = null
      void reload('remote')
    } catch (e) {
      ed.error = errText(e)
    } finally {
      ed.saving = false
    }
  }

  async function closeEditor() {
    if (!editor) return
    if (dirty && !(await confirmDialog('Discard changes?', `${editor.name} has unsaved changes.`, 'Discard', true)))
      return
    editor = null
  }

  function editorKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      void closeEditor()
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      void saveEditor()
    }
  }

  function focusEl(n: HTMLElement) {
    setTimeout(() => n.focus(), 30)
  }

  // ---------- transfers ----------

  /** Continues a transfer that failed, reconnecting first when that is why it failed. */
  async function resume(t: Transfer) {
    try {
      if (conn !== 'ready') await connect()
      if (conn === 'ready') await api.RetryTransfer(t.id, sid)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function transferTo(from: Side, paths: string[], dir: string) {
    if (!paths.length || !guard('remote')) return
    if (!dir) return void toast('Choose a destination folder first.', 'error')
    try {
      if (from === 'local') {
        if (!(await confirmReplace(await api.UploadConflicts(sid, paths, dir)))) return
        await api.SftpUpload(sid, paths, dir)
      } else {
        if (!(await confirmReplace(await api.DownloadConflicts(paths, dir), 'on this computer'))) return
        await api.SftpDownload(sid, paths, dir)
      }
      transfersOpen = true
      toast(
        `${from === 'local' ? 'Uploading' : 'Downloading'} ${paths.length} item${paths.length === 1 ? '' : 's'}`,
        'info',
      )
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  const uploadSelected = () =>
    transferTo(
      'local',
      selectedEntries('local').map((e) => e.path),
      panes.remote.cwd,
    )
  const downloadSelected = () =>
    transferTo(
      'remote',
      selectedEntries('remote').map((e) => e.path),
      panes.local.cwd,
    )

  async function pickUpload() {
    try {
      const files: string[] = (await api.PickFiles()) ?? []
      if (files.length) await transferTo('local', files, panes.remote.cwd)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function pickDownload() {
    const list = selectedEntries('remote')
    if (!list.length) return void toast('Select something on the server first.', 'info')
    try {
      const dir: string = await api.PickFolder()
      if (dir)
        await transferTo(
          'remote',
          list.map((e) => e.path),
          dir,
        )
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function copyScp() {
    const list = selectedEntries('remote')
    try {
      const cmd = await api.DownloadCommand(
        sid,
        list.map((e) => e.path),
        list.some((e) => e.isDir),
        panes.local.cwd,
      )
      await api.ClipboardSet(cmd)
      toast('scp command copied. Run it in a terminal on this computer.', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function clearFinished() {
    try {
      await api.ClearFinishedTransfers()
      app.transfers = (await api.Transfers()) ?? []
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  const pct = (t: Transfer) => (t.total > 0 ? Math.min(100, (t.done / t.total) * 100) : t.state === 'done' ? 100 : 0)
  const stateLabel: Record<string, string> = {
    queued: 'Queued',
    running: 'Running',
    done: 'Done',
    error: 'Failed',
    cancelled: 'Cancelled',
  }

  // Refresh the destination pane when a transfer finishes.
  const seen = new Map<string, string>()
  let primed = false
  const timers: Partial<Record<Side, ReturnType<typeof setTimeout>>> = {}
  function scheduleReload(side: Side) {
    clearTimeout(timers[side])
    timers[side] = setTimeout(() => {
      if (!destroyed) void reload(side)
    }, 250)
  }
  $effect(() => {
    const list = myTransfers
    const finished: Side[] = []
    for (const t of list) {
      const prev = seen.get(t.id)
      if (primed && t.state === 'done' && prev !== 'done') finished.push(t.direction === 'upload' ? 'remote' : 'local')
      seen.set(t.id, t.state)
    }
    primed = true
    if (finished.length) untrack(() => new Set(finished).forEach(scheduleReload))
  })
  onDestroy(() => SIDES.forEach((s) => clearTimeout(timers[s])))

  // ---------- drag & drop between panes ----------

  function dragStart(e: DragEvent, side: Side, ent: FileEntry) {
    if (!panes[side].sel[ent.path]) selectOnly(side, ent)
    const paths = selectedEntries(side).map((x) => x.path)
    dragSide = side
    e.dataTransfer?.setData(DND, JSON.stringify({ side, paths }))
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy'
  }
  function dragEnd() {
    dragSide = null
    dropOver = null
  }
  function dragOver(e: DragEvent, side: Side, folder?: FileEntry) {
    if (!dragSide || dragSide === side) return
    e.preventDefault()
    if (folder) e.stopPropagation()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
    dropOver = { side, path: folder?.path ?? '' }
  }
  function dragLeave(e: DragEvent) {
    const to = e.relatedTarget as Node | null
    if (!to || !(e.currentTarget as HTMLElement).contains(to)) dropOver = null
  }
  function drop(e: DragEvent, side: Side, folder?: FileEntry) {
    if (!dragSide || dragSide === side) return
    e.preventDefault()
    e.stopPropagation()
    let paths: string[] = []
    try {
      const d = JSON.parse(e.dataTransfer?.getData(DND) || '{}') as { side?: unknown; paths?: unknown }
      if (d.side === dragSide && Array.isArray(d.paths))
        paths = d.paths.filter((x: unknown): x is string => typeof x === 'string')
    } catch {
      /* ignore malformed payloads */
    }
    const from = dragSide
    dragEnd()
    void transferTo(from, paths, folder?.path ?? panes[side].cwd)
  }

  // ---------- context menu ----------

  type MenuItem = { label: string; run: () => void; danger?: boolean } | '-'

  function menuItems(side: Side): MenuItem[] {
    const sels = selectedEntries(side)
    const one = sels.length === 1 ? sels[0] : null
    const out: MenuItem[] = []
    if (one?.isDir) out.push({ label: 'Open', run: () => load(side, one.path) })
    if (side === 'remote' && one && !one.isDir && one.size <= MAX_EDIT)
      out.push({ label: 'Edit…', run: () => editFile(one) })
    if (sels.length) {
      if (side === 'local') out.push({ label: 'Upload to remote folder', run: uploadSelected })
      else {
        out.push({ label: 'Download to local folder', run: downloadSelected })
        out.push({ label: 'Download to…', run: pickDownload })
        out.push({ label: 'Copy scp command', run: copyScp })
      }
      out.push('-')
    }
    if (one) out.push({ label: 'Rename', run: () => rename(side, one) })
    if (side === 'remote' && sels.length) out.push({ label: 'Permissions…', run: () => chmod(sels) })
    if (sels.length) out.push({ label: 'Delete', danger: true, run: () => del(side, sels) })
    if (sels.length) out.push('-')
    out.push({ label: 'New folder', run: () => newFolder(side) })
    if (side === 'remote') out.push({ label: 'Upload files…', run: pickUpload })
    out.push({ label: 'Refresh', run: () => reload(side) })
    if (one) out.push({ label: 'Copy path', run: () => copyPath(one) })
    return out
  }

  function openMenu(e: MouseEvent, side: Side, ent?: FileEntry) {
    e.preventDefault()
    if (ent && !panes[side].sel[ent.path]) {
      selectOnly(side, ent)
    }
    menu = { x: Math.min(e.clientX, window.innerWidth - 200), y: Math.min(e.clientY, window.innerHeight - 280), side }
  }
</script>

<svelte:window onclick={() => (menu = null)} onresize={() => (menu = null)} />

{#snippet ico(dir: boolean)}
  {#if dir}
    <svg class="ico dir" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
      <path d="M1.5 3.5h4.2l1.4 1.5h7.4v7.5a1 1 0 0 1-1 1h-11a1 1 0 0 1-1-1z" fill="currentColor" />
    </svg>
  {:else}
    <svg class="ico" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
      <path
        d="M3.5 1.5h5.6l3.4 3.4v9.6h-9z M9 1.8v3.4h3.3"
        fill="none"
        stroke="currentColor"
        stroke-width="1.1"
        stroke-linejoin="round"
      />
    </svg>
  {/if}
{/snippet}

{#snippet pane(side: Side)}
  {@const p = panes[side]}
  {@const v = views[side]}
  {@const nsel = Object.keys(p.sel).length}
  {@const off = side === 'remote' && !ready}
  <section class="pane" aria-label={side === 'local' ? 'Local files' : 'Remote files'}>
    <header class="phead">
      <span class="ptitle">{side === 'local' ? 'This computer' : hostLabel}</span>
      <span class="muted pinfo" aria-live="polite">
        {#if p.loading}Loading…{:else}{v.length} item{v.length === 1 ? '' : 's'}{#if nsel}, {nsel} selected{/if}{/if}
      </span>
    </header>

    <div class="ptools">
      {#if side === 'local' && app.platform === 'windows' && drives.length}
        <select
          class="input drive"
          aria-label="Drive"
          value={driveOf(p.cwd)}
          onchange={(e) => load('local', e.currentTarget.value)}
        >
          {#if !driveOf(p.cwd)}<option value="">…</option>{/if}
          {#each drives as d}<option value={d}>{d}</option>{/each}
        </select>
      {/if}
      <button
        class="btn icon sm"
        title="Up one folder (Backspace)"
        aria-label="Up one folder"
        onclick={() => up(side)}
        disabled={off}
      >
        ↑
      </button>
      <button class="btn icon sm" title="Refresh (F5)" aria-label="Refresh" onclick={() => reload(side)} disabled={off}>
        ⟳
      </button>
      <input
        class="input mono path"
        aria-label={side === 'local' ? 'Local path' : 'Remote path'}
        spellcheck="false"
        bind:value={p.input}
        onkeydown={(e) => pathKey(e, side)}
        disabled={off}
      />
      <button
        class="btn icon sm"
        title="New folder"
        aria-label="New folder"
        onclick={() => newFolder(side)}
        disabled={off}
      >
        ＋▭
      </button>
      <button
        class="btn icon sm"
        class:on={app.settings.showHiddenFiles}
        title={app.settings.showHiddenFiles ? 'Hide hidden files' : 'Show hidden files'}
        aria-label="Show hidden files"
        aria-pressed={!!app.settings.showHiddenFiles}
        onclick={toggleHidden}
      >
        .*
      </button>
    </div>

    {#if p.error}
      <div class="perr err selectable" role="alert">{p.error}</div>
    {/if}

    {#if side === 'remote' && conn !== 'ready' && !ents.remote.length}
      <div class="pstate">
        {#if conn === 'connecting'}
          <span class="muted">Connecting to {hostLabel}…</span>
        {:else if conn === 'error'}
          <div class="err selectable" role="alert">{connError}</div>
          <button class="btn primary" onclick={connect}>Try again</button>
        {:else}
          <span class="muted">Disconnected.</span>
          <button class="btn primary" onclick={connect}>Reconnect</button>
        {/if}
      </div>
    {:else}
      <div class="fhead" role="row">
        <button
          class="hbtn"
          role="columnheader"
          aria-sort={ariaSort(side, 'name')}
          onclick={() => sortBy(side, 'name')}
        >
          Name {#if p.sortKey === 'name'}<span aria-hidden="true">{p.sortDir === 1 ? '▲' : '▼'}</span>{/if}
        </button>
        <button
          class="hbtn r"
          role="columnheader"
          aria-sort={ariaSort(side, 'size')}
          onclick={() => sortBy(side, 'size')}
        >
          Size {#if p.sortKey === 'size'}<span aria-hidden="true">{p.sortDir === 1 ? '▲' : '▼'}</span>{/if}
        </button>
        <button class="hbtn" role="columnheader" aria-sort={ariaSort(side, 'mod')} onclick={() => sortBy(side, 'mod')}>
          Modified {#if p.sortKey === 'mod'}<span aria-hidden="true">{p.sortDir === 1 ? '▲' : '▼'}</span>{/if}
        </button>
        {#if side === 'remote'}<span class="hbtn static" role="columnheader">Mode</span>{/if}
      </div>

      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <div
        class="flist"
        class:dropzone={dropOver?.side === side && dropOver.path === ''}
        class:off={conn === 'lost' && side === 'remote'}
        role="listbox"
        aria-multiselectable="true"
        aria-label={side === 'local' ? 'Local files' : 'Remote files'}
        aria-activedescendant={p.cursor ? `${tab.id}-${side}-${v.findIndex((e) => e.path === p.cursor)}` : undefined}
        tabindex="0"
        onkeydown={(e) => listKey(e, side)}
        oncontextmenu={(e) => {
          if (e.target === e.currentTarget) {
            p.sel = {}
            openMenu(e, side)
          }
        }}
        onclick={(e) => {
          if (e.target === e.currentTarget) p.sel = {}
        }}
        ondragover={(e) => dragOver(e, side)}
        ondragleave={dragLeave}
        ondrop={(e) => drop(e, side)}
      >
        {#each v as ent, i (ent.path)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            id="{tab.id}-{side}-{i}"
            class="frow"
            class:sel={p.sel[ent.path]}
            class:cursor={p.cursor === ent.path}
            class:drop={dropOver?.side === side && dropOver.path === ent.path}
            class:remote={side === 'remote'}
            role="option"
            tabindex="-1"
            aria-selected={!!p.sel[ent.path]}
            draggable="true"
            onclick={(e) => rowClick(e, side, ent)}
            ondblclick={() => openEntry(side, ent)}
            oncontextmenu={(e) => openMenu(e, side, ent)}
            ondragstart={(e) => dragStart(e, side, ent)}
            ondragend={dragEnd}
            ondragover={ent.isDir ? (e) => dragOver(e, side, ent) : undefined}
            ondrop={ent.isDir ? (e) => drop(e, side, ent) : undefined}
          >
            <span class="name" title={ent.name}>
              {@render ico(ent.isDir)}
              <span class="nm">{ent.name}</span>
              {#if ent.isLink}<span class="muted" title="Symbolic link" aria-label="symbolic link">↗</span>{/if}
            </span>
            <span class="size muted">{ent.isDir ? '' : fmtSize(ent.size)}</span>
            <span class="mod muted">{fmtDate(ent.modTime)}</span>
            {#if side === 'remote'}<span class="mode muted mono">{ent.mode}</span>{/if}
          </div>
        {/each}
        {#if !v.length && !p.loading}
          <div class="empty">{p.cwd ? 'This folder is empty.' : ''}</div>
        {/if}
      </div>
    {/if}
  </section>
{/snippet}

<div class="sftp">
  {#if conn === 'lost'}
    <div class="banner" role="alert">
      <span class="dot err"></span>
      <span class="grow">Connection lost. The server closed the SFTP session.</span>
      <button class="btn sm primary" onclick={connect}>Reconnect</button>
    </div>
  {:else if conn === 'error' && ents.remote.length}
    <div class="banner" role="alert">
      <span class="dot err"></span><span class="grow selectable">{connError}</span>
      <button class="btn sm primary" onclick={connect}>Try again</button>
    </div>
  {/if}

  <div class="panes">
    {@render pane('local')}
    <div class="mid" role="group" aria-label="Transfer">
      <button
        class="btn icon"
        title="Upload selected local items to the remote folder"
        aria-label="Upload selected"
        onclick={uploadSelected}
        disabled={!ready || !Object.keys(panes.local.sel).length}
      >
        →
      </button>
      <button
        class="btn icon"
        title="Download selected remote items to the local folder"
        aria-label="Download selected"
        onclick={downloadSelected}
        disabled={!ready || !Object.keys(panes.remote.sel).length}
      >
        ←
      </button>
    </div>
    {@render pane('remote')}
  </div>

  <section class="xfers" class:open={transfersOpen} aria-label="Transfers">
    <header>
      <button class="toggle" aria-expanded={transfersOpen} onclick={() => (transfersOpen = !transfersOpen)}>
        <span aria-hidden="true">{transfersOpen ? '▾' : '▸'}</span> Transfers
        {#if activeCount}<span class="tag">{activeCount} active</span>{:else if myTransfers.length}<span class="tag">
            {myTransfers.length}
          </span>{/if}
      </button>
      <span class="spacer"></span>
      <button class="btn sm" onclick={pickUpload} disabled={!ready}>Upload files…</button>
      <button class="btn sm" onclick={pickDownload} disabled={!ready || !Object.keys(panes.remote.sel).length}>
        Download to…
      </button>
      <button class="btn sm ghost" onclick={clearFinished} disabled={!finishedCount}>Clear finished</button>
    </header>
    {#if transfersOpen}
      <div class="xlist">
        {#each myTransfers as t (t.id)}
          <div class="xrow">
            <span class="arrow" title={t.direction} aria-label={t.direction}>
              {t.direction === 'upload' ? '↑' : '↓'}
            </span>
            <span class="xname" title={t.source + ' → ' + t.target}>{t.name}</span>
            <div
              class="bar"
              class:indet={t.state === 'running' && t.total === 0}
              class:bad={t.state === 'error'}
              role="progressbar"
              aria-label={t.name}
              aria-valuemin="0"
              aria-valuemax="100"
              aria-valuenow={Math.round(pct(t))}
            >
              <i style:width="{pct(t)}%"></i>
            </div>
            <span class="xsize muted">
              {t.total ? `${fmtSize(t.done)} / ${fmtSize(t.total)}` : t.state === 'done' ? '' : '…'}
            </span>
            <span
              class="xstate"
              class:ok={t.state === 'done'}
              class:err={t.state === 'error'}
              class:muted={t.state === 'cancelled' || t.state === 'queued'}
            >
              {stateLabel[t.state] ?? t.state}
            </span>
            {#if t.state === 'queued' || t.state === 'running'}
              <button class="btn sm" onclick={() => api.CancelTransfer(t.id)}>Cancel</button>
            {:else if t.state === 'error' || t.state === 'cancelled'}
              <button class="btn sm" onclick={() => resume(t)}>Resume</button>
            {:else}
              <span class="cancelslot"></span>
            {/if}
            {#if t.error}<div class="xerr err selectable">{t.error}</div>{/if}
          </div>
        {:else}
          <div class="empty small">No transfers yet. Drag files between the panes, or use the arrow buttons.</div>
        {/each}
      </div>
    {/if}
  </section>
</div>

{#if menu}
  {@const m = menu}
  <div class="menu" role="menu" style:left="{m.x}px" style:top="{m.y}px">
    {#each menuItems(m.side) as it}
      {#if it === '-'}
        <hr />
      {:else}
        <button role="menuitem" class:err={it.danger} onclick={it.run}>{it.label}</button>
      {/if}
    {/each}
  </div>
{/if}

{#if editor}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={editorKey}>
    <div class="modal wide" role="dialog" aria-modal="true" aria-label="Edit {editor.name}">
      <header>
        <span class="grow ename" title={editor.path}>
          {editor.name}{#if dirty}
            <span class="muted">(modified)</span>{/if}
        </span>
      </header>
      <div class="body">
        <div class="muted mono epath selectable">{editor.path}</div>
        {#if editor.warn}<div class="warnbox">{editor.warn}</div>{/if}
        <textarea
          class="input etext"
          aria-label="File contents"
          spellcheck="false"
          wrap="off"
          bind:value={editor.text}
          use:focusEl></textarea>
        {#if editor.error}<div class="err selectable" role="alert" style="margin-top:6px">{editor.error}</div>{/if}
      </div>
      <footer>
        <span class="muted hint grow">Ctrl+S to save</span>
        <button class="btn" onclick={closeEditor}>Close</button>
        <button class="btn" onclick={() => saveEditor(false)} disabled={!dirty || editor.saving}>Save</button>
        <button class="btn primary" onclick={() => saveEditor(true)} disabled={!dirty || editor.saving}>
          {editor.saving ? 'Saving…' : 'Save & close'}
        </button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .sftp {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    background: var(--window);
  }
  .panes {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 0;
    padding: 8px 8px 0;
  }
  .mid {
    flex: none;
    width: 44px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
  }
  .pane {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--surface);
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    overflow: hidden;
  }
  .phead {
    display: flex;
    align-items: baseline;
    gap: 10px;
    padding: 8px 12px 2px;
  }
  .ptitle {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pinfo {
    margin-left: auto;
    font-size: 0.88em;
    white-space: nowrap;
  }
  .ptools {
    display: flex;
    gap: 4px;
    align-items: center;
    padding: 6px 8px 8px;
  }
  .ptools .path {
    flex: 1;
    min-width: 0;
    padding: 3px 8px;
  }
  .ptools .drive {
    width: 70px;
    padding: 3px 22px 3px 8px;
    flex: none;
  }
  .ptools .btn.on {
    background: var(--surface-active);
    border-color: var(--accent);
  }
  .perr {
    padding: 4px 12px;
    font-size: 0.92em;
    border-top: 1px solid var(--outline);
  }
  .pstate {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    padding: 20px;
    text-align: center;
  }

  .fhead,
  .frow {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 78px 132px;
    align-items: center;
    column-gap: 8px;
    padding: 0 12px;
  }
  .fhead:has(.static),
  .frow.remote {
    grid-template-columns: minmax(0, 1fr) 78px 132px 84px;
  }
  .fhead {
    border-top: 1px solid var(--outline);
    border-bottom: 1px solid var(--outline);
    background: var(--panel);
    font-size: 0.88em;
  }
  .hbtn {
    background: none;
    border: 0;
    padding: 4px 0;
    text-align: left;
    color: var(--secondary);
    cursor: pointer;
    white-space: nowrap;
  }
  .hbtn.r {
    text-align: right;
  }
  .hbtn:hover:not(.static) {
    color: var(--text);
  }
  .hbtn.static {
    cursor: default;
  }
  .flist {
    flex: 1;
    min-height: 0;
    overflow: auto;
    outline: none;
    position: relative;
  }
  .flist:focus-visible {
    box-shadow: inset 0 0 0 1px var(--accent);
  }
  .flist.dropzone {
    background: color-mix(in srgb, var(--accent) 10%, transparent);
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .flist.off {
    opacity: 0.55;
  }
  .frow {
    height: 26px;
    cursor: default;
    content-visibility: auto;
    contain-intrinsic-size: auto 26px;
  }
  .frow:hover {
    background: var(--surface-hover);
  }
  .frow.sel {
    background: var(--surface-active);
  }
  .frow.cursor {
    outline: 1px solid var(--accent);
    outline-offset: -1px;
  }
  .frow.drop {
    background: color-mix(in srgb, var(--accent) 22%, transparent);
    outline: 1px solid var(--accent);
    outline-offset: -1px;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
  }
  .nm {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ico {
    flex: none;
    color: var(--dim);
  }
  .ico.dir {
    color: var(--accent);
  }
  .size {
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .mod,
  .mode {
    white-space: nowrap;
    overflow: hidden;
    font-size: 0.92em;
  }
  .mode {
    font-size: 0.85em;
  }
  .empty {
    padding: 28px 10px;
  }
  .empty.small {
    padding: 14px 10px;
  }

  .banner {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 14px;
    background: color-mix(in srgb, var(--danger) 14%, var(--window));
    border-bottom: 1px solid var(--danger);
  }

  .xfers {
    flex: none;
    margin: 8px;
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .xfers > header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px;
  }
  .toggle {
    background: none;
    border: 0;
    padding: 4px 6px;
    cursor: pointer;
    display: flex;
    align-items: center;
    gap: 8px;
    border-radius: var(--radius-sm);
    font-weight: 600;
  }
  .toggle:hover {
    background: var(--surface-hover);
  }
  .xlist {
    max-height: 190px;
    overflow: auto;
    border-top: 1px solid var(--outline);
  }
  .xrow {
    display: grid;
    grid-template-columns: 18px minmax(80px, 1.2fr) minmax(100px, 2fr) 130px 76px 64px;
    align-items: center;
    column-gap: 10px;
    padding: 5px 12px;
    border-bottom: 1px solid var(--outline);
  }
  .xrow:last-child {
    border-bottom: 0;
  }
  .arrow {
    color: var(--accent);
    font-weight: 700;
    text-align: center;
  }
  .xname {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .xsize {
    text-align: right;
    font-size: 0.9em;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .xstate {
    font-size: 0.9em;
  }
  .xerr {
    grid-column: 2 / -1;
    font-size: 0.9em;
  }
  .bar {
    height: 6px;
    background: var(--panel);
    border-radius: 3px;
    overflow: hidden;
    position: relative;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width 0.15s linear;
  }
  .bar.bad i {
    background: var(--danger);
  }
  .bar.indet i {
    width: 35% !important;
    position: absolute;
    animation: slide 1.1s ease-in-out infinite alternate;
  }
  @keyframes slide {
    from {
      left: 0;
    }
    to {
      left: 65%;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar.indet i {
      animation: none;
    }
    .bar i {
      transition: none;
    }
  }

  .ename {
    font-family: var(--font-term);
  }
  .epath {
    font-size: 0.88em;
    margin-bottom: 8px;
    word-break: break-all;
  }
  .etext {
    height: min(56vh, 520px);
    font-family: var(--font-term);
    line-height: 1.4;
    white-space: pre;
    tab-size: 4;
    resize: none;
  }
  .warnbox {
    background: color-mix(in srgb, var(--warning) 15%, transparent);
    border: 1px solid var(--warning);
    border-radius: var(--radius-sm);
    padding: 6px 10px;
    margin-bottom: 8px;
  }
</style>
