// Global UI state (Svelte 5 runes). Import `app` and read/write its fields.
import { api, errText, on } from './api'
import { OnFileDrop } from '../../wailsjs/runtime/runtime'
import { applyFonts, applyTheme, loadTheme } from './theme'
import type {
  DropPlan,
  FontFile,
  ForwardState,
  Group,
  Host,
  HostIssue,
  KeyInfo,
  Leaf,
  PaneNode,
  PaneSpec,
  Prompt,
  SerialConfig,
  Settings,
  Snippet,
  Tab,
  TermTab,
  Theme,
  ThemeInfo,
  Transfer,
  UpdateStatus,
  VaultStatus,
} from './types'

export type Section = 'hosts' | 'keys' | 'snippets' | 'forwards' | 'known' | 'cloud' | 'themes' | 'settings'

export interface DropState {
  plan: DropPlan
  paths: string[]
  dest: string
  command: string
  phase: 'confirm' | 'running'
  ids: string[]
  error: string
  busy: boolean // checking and asking before the upload starts
}

export interface Toast {
  id: number
  text: string
  kind: 'info' | 'error' | 'ok'
}

export type DialogReq = {
  title: string
  message?: string
  value?: string
  placeholder?: string
  okLabel?: string
  danger?: boolean
} & ({ kind: 'confirm'; resolve: (ok: boolean) => void } | { kind: 'input'; resolve: (text: string | null) => void })

export const app = $state({
  ready: false,
  version: '',
  dataDir: '',
  platform: 'windows',
  hosts: [] as Host[],
  groups: [] as Group[],
  snippets: [] as Snippet[],
  keys: [] as KeyInfo[],
  issues: {} as Record<string, HostIssue[]>,
  settings: {} as Settings,
  vault: { exists: false, unlocked: false, hasRecovery: false } as VaultStatus,
  theme: null as Theme | null,
  themes: [] as ThemeInfo[],
  fonts: [] as FontFile[],

  tabs: [] as Tab[],
  active: 'home', // 'home' or a tab id
  section: 'hosts' as Section,
  editHost: null as Host | null, // non-null opens the host editor
  prompts: [] as Prompt[],
  toasts: [] as Toast[],
  dialog: null as DialogReq | null,
  palette: false,
  vaultModal: false,
  transfers: [] as Transfer[],
  forwards: [] as ForwardState[],
  termStates: {} as Record<string, string>, // leaf id -> state
  fido: { active: false, message: '' }, // waiting for a security key touch
  update: { phase: 'idle', lastCheck: 0 } as UpdateStatus,
  drop: null as DropState | null, // a file drop onto an SSH terminal
})

/** True while hosts, snippets and known hosts are out of reach inside the locked vault. */
export const libraryLocked = () => app.vault.exists && !app.vault.unlocked

let seq = 1
export const uid = () => 'x' + (seq++).toString(36) + Math.random().toString(36).slice(2, 7)

// ---------- loading ----------

export async function refresh() {
  const st = await api.GetState()
  app.hosts = st.data.hosts ?? []
  app.groups = st.data.groups ?? []
  app.snippets = st.data.snippets ?? []
  app.settings = st.settings
  app.vault = st.vault
  app.version = st.version
  app.dataDir = st.dataDir
  app.platform = st.platform
  if (st.vault.unlocked) app.keys = (await api.ListKeys()) ?? []
  else app.keys = []
  app.issues = (await api.CheckHosts()) ?? {}
  if (st.notice) toast(st.notice, 'info', 15000)
}

export async function refreshThemes() {
  app.themes = (await api.ListThemes()) ?? []
  app.fonts = (await api.ListFonts()) ?? []
  applyFonts(app.fonts)
  await restyle()
}

export async function restyle() {
  const t = await loadTheme(app.settings)
  app.theme = t
  applyTheme(t, app.settings)
}

export async function init() {
  await refresh()
  await refreshThemes()
  app.transfers = (await api.Transfers()) ?? []
  app.forwards = (await api.ListForwards()) ?? []
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    if (app.settings.theme === 'system') void restyle()
  })
  on('themes:changed', () => refreshThemes())
  on<Prompt>('prompt', (p) => app.prompts.push(p))
  on<string>('prompt:cancel', (id) => {
    app.prompts = app.prompts.filter((p) => p.id !== id)
  })
  OnFileDrop((x, y, paths) => handleDrop(x, y, paths), false)
  on<{ active: boolean; message: string }>('fido:wait', (e) => {
    app.fido = { active: !!e?.active, message: e?.message ?? '' }
  })
  on('vault:locked', async () => {
    app.editHost = null
    await refresh()
    toast('Vault locked. Open connections keep running.', 'info')
  })
  on<Transfer>('transfer:update', (t) => {
    const i = app.transfers.findIndex((x) => x.id === t.id)
    if (i >= 0) app.transfers[i] = t
    else app.transfers.push(t)
  })
  on<ForwardState>('forward:state', (f) => {
    const i = app.forwards.findIndex((x) => x.hostId === f.hostId && x.forwardId === f.forwardId)
    if (f.state === 'stopped') {
      if (i >= 0) app.forwards.splice(i, 1)
    } else if (i >= 0) app.forwards[i] = f
    else app.forwards.push(f)
  })
  on<UpdateStatus>('update:state', (s) => (app.update = s))
  app.update = await api.UpdateStatus()
  app.ready = true
  if (libraryLocked()) app.vaultModal = true
}

// ---------- settings ----------

export async function saveSettings(patch: Partial<Settings>) {
  const next = { ...app.settings, ...patch }
  try {
    await api.SaveSettings(next)
    app.settings = next
    await restyle()
  } catch (e) {
    toast(errText(e), 'error')
  }
}

// ---------- toasts & dialogs ----------

export function toast(text: string, kind: Toast['kind'] = 'info', ms = kind === 'error' ? 7000 : 3500) {
  const id = seq++
  app.toasts.push({ id, text, kind })
  setTimeout(() => {
    app.toasts = app.toasts.filter((t) => t.id !== id)
  }, ms)
}

export function confirmDialog(title: string, message = '', okLabel = 'OK', danger = false): Promise<boolean> {
  return new Promise((resolve) => {
    app.dialog = { kind: 'confirm', title, message, okLabel, danger, resolve }
  })
}

export function inputDialog(title: string, value = '', placeholder = '', message = ''): Promise<string | null> {
  return new Promise((resolve) => {
    app.dialog = { kind: 'input', title, value, placeholder, message, resolve }
  })
}

// ---------- tabs & panes ----------

export function hostById(id: string): Host | undefined {
  return app.hosts.find((h) => h.id === id)
}

function leaf(spec: PaneSpec, title: string): Leaf {
  return { type: 'leaf', id: uid(), spec, title }
}

function addTab(t: Tab) {
  app.tabs.push(t)
  app.active = t.id
}

export function openHost(h: Host) {
  if (h.kind === 'local') return openLocal(h.localShell, h.label)
  const spec: PaneSpec = h.kind === 'serial' ? { kind: 'serial', hostId: h.id } : { kind: 'ssh', hostId: h.id }
  const l = leaf(spec, h.label)
  addTab({ id: uid(), kind: 'term', title: h.label, color: h.color, root: l, focused: l.id, broadcast: false })
}

export function openQuick(target: string) {
  // The trusted server keys are in the vault, and without them a server cannot be checked.
  if (libraryLocked()) return void requestVault().then((ok) => ok && openQuick(target))
  const l = leaf({ kind: 'quick', target }, target)
  addTab({ id: uid(), kind: 'term', title: target, color: '', root: l, focused: l.id, broadcast: false })
}

export function openLocal(shellId = '', title = 'Local') {
  const l = leaf({ kind: 'local', shellId }, title)
  addTab({ id: uid(), kind: 'term', title, color: '', root: l, focused: l.id, broadcast: false })
}

export function openSerial(cfg: SerialConfig) {
  const l = leaf({ kind: 'serial', cfg }, cfg.port)
  addTab({ id: uid(), kind: 'term', title: cfg.port, color: '', root: l, focused: l.id, broadcast: false })
}

export function openSftp(h: Host) {
  addTab({ id: uid(), kind: 'sftp', title: h.label + ' · files', color: h.color, hostId: h.id })
}

/** Opens the files of the server the focused pane is connected to, in the folder its shell is in. */
export function openPaneFiles(tab: TermTab) {
  const termId = termIds.get(tab.focused)
  const spec = leaves(tab.root).find((l) => l.id === tab.focused)?.spec
  if (!termId || (spec?.kind !== 'ssh' && spec?.kind !== 'quick')) return
  const hostId = spec.kind === 'ssh' ? spec.hostId : ''
  addTab({ id: uid(), kind: 'sftp', title: tab.title + ' · files', color: tab.color, hostId, termId })
}

export function closeTab(id: string) {
  const i = app.tabs.findIndex((t) => t.id === id)
  if (i < 0) return
  app.tabs.splice(i, 1)
  if (app.active === id) app.active = app.tabs[Math.min(i, app.tabs.length - 1)]?.id ?? 'home'
}

/** Closes tabs for the user. Asks first when files are still being transferred in them. */
export async function requestCloseTabs(ids: string[]) {
  const busy = app.tabs.filter((t) => ids.includes(t.id)).flatMap(tabTransfers)
  if (!(await stopTransfers(busy))) return
  for (const id of ids) closeTab(id)
}

/** Closes one pane for the user, with the same question. */
export async function requestClosePane(tab: TermTab, leafId: string) {
  if (await stopTransfers(paneTransfers(leafId))) closePane(tab, leafId)
}

const running = (t: Transfer) => t.state === 'queued' || t.state === 'running'
const paneTransfers = (leafId: string) =>
  app.transfers.filter((t) => running(t) && termIds.has(leafId) && t.sftpId === 'drop-' + termIds.get(leafId))
const tabTransfers = (t: Tab) =>
  t.kind === 'term'
    ? leaves(t.root).flatMap((l) => paneTransfers(l.id))
    : app.transfers.filter((x) => running(x) && x.sftpId === sftpIds.get(t.id))

/** Resolves to false when the user wants to keep the transfers. */
async function stopTransfers(list: Transfer[]): Promise<boolean> {
  if (!list.length) return true
  const what = list.length === 1 ? `"${list[0].name}" is` : `${list.length} items are`
  const ok = await confirmDialog(
    'Stop the transfer?',
    `${what} still being transferred. Closing this stops it. Starting a large file again later continues where it stopped.`,
    'Stop and close',
    true,
  )
  if (ok) for (const t of list) void api.StopTransfer(t.id)
  return ok
}

/** Asks before files are replaced. Resolves to true when it is fine to go on. */
export async function confirmReplace(names: string[] | null, where = 'on the server'): Promise<boolean> {
  if (!names?.length) return true
  const list = names.slice(0, 5).join(', ') + (names.length > 5 ? ` and ${names.length - 5} more` : '')
  return confirmDialog(
    names.length === 1 ? `Replace it ${where}?` : `Replace ${names.length} items ${where}?`,
    `Already there: ${list}. Files with the same name are overwritten; in folders, other files stay.`,
    'Replace',
    true,
  )
}

export function leaves(n: PaneNode): Leaf[] {
  return n.type === 'leaf' ? [n] : [...leaves(n.a), ...leaves(n.b)]
}

export function moveTab(from: number, to: number) {
  if (from === to || from < 0 || to < 0 || from >= app.tabs.length || to >= app.tabs.length) return
  const [t] = app.tabs.splice(from, 1)
  app.tabs.splice(to, 0, t)
}

export function splitPane(tab: TermTab, leafId: string, dir: 'row' | 'col') {
  const find = (n: PaneNode): PaneNode => {
    if (n.type === 'leaf') {
      if (n.id !== leafId) return n
      const copy = leaf(n.spec, n.title)
      tab.focused = copy.id
      return { type: 'split', id: uid(), dir, ratio: 0.5, a: n, b: copy }
    }
    return { ...n, a: find(n.a), b: find(n.b) }
  }
  tab.root = find(tab.root)
}

export function closePane(tab: TermTab, leafId: string) {
  const strip = (n: PaneNode): PaneNode | null => {
    if (n.type === 'leaf') return n.id === leafId ? null : n
    const a = strip(n.a)
    const b = strip(n.b)
    if (!a) return b
    if (!b) return a
    return { ...n, a, b }
  }
  const next = strip(tab.root)
  if (!next) return closeTab(tab.id)
  tab.root = next
  if (tab.focused === leafId) tab.focused = leaves(next)[0].id
}

// Terminal ids by leaf, so snippets and broadcast can find them.
export const termIds = new Map<string, string>()
// SFTP connection ids by tab, to find the transfers of a file tab.
export const sftpIds = new Map<string, string>()

export function activeTerm(): { tab: TermTab; termId: string } | null {
  const t = app.tabs.find((x) => x.id === app.active)
  if (!t || t.kind !== 'term') return null
  const termId = termIds.get(t.focused)
  return termId ? { tab: t, termId } : null
}

/** Sends text to the focused terminal, or every terminal in the tab when broadcasting. */
export function sendToTerminal(text: string, all = false) {
  const t = app.tabs.find((x) => x.id === app.active)
  if (!t || t.kind !== 'term') return false
  const targets = all || t.broadcast ? leaves(t.root).map((l) => l.id) : [t.focused]
  let sent = false
  for (const l of targets) {
    const id = termIds.get(l)
    if (id) {
      void api.WriteTerm(id, text)
      sent = true
    }
  }
  return sent
}

let vaultWaiters: ((ok: boolean) => void)[] = []

/** Opens the vault dialog (create or unlock) and resolves once it closes: true if the vault is now unlocked. */
export function requestVault(): Promise<boolean> {
  if (app.vault.unlocked) return Promise.resolve(true)
  app.vaultModal = true
  return new Promise((res) => vaultWaiters.push(res))
}

/** Called by the vault dialog when it closes. */
export function vaultDialogClosed() {
  const w = vaultWaiters
  vaultWaiters = []
  for (const r of w) r(app.vault.unlocked)
}

// ---------- dropping files onto an SSH terminal ----------

function leafAt(x: number, y: number): string | null {
  const hit = (document.elementFromPoint(x, y) as HTMLElement | null)?.closest<HTMLElement>('[data-leaf]')
  if (hit?.dataset.leaf) return hit.dataset.leaf
  const t = app.tabs.find((v) => v.id === app.active)
  return t && t.kind === 'term' ? t.focused : null
}

export async function handleDrop(x: number, y: number, paths: string[]) {
  if (!paths?.length) return
  const t = app.tabs.find((v) => v.id === app.active)
  if (!t || t.kind !== 'term') return toast('Drop files onto an SSH terminal to upload them.', 'info')
  const termId = termIds.get(leafAt(x, y) ?? '')
  if (!termId) return toast('That terminal is not connected yet.', 'info')
  const ids = app.drop?.phase === 'running' ? app.drop.ids : []
  if (app.transfers.some((x) => running(x) && ids.includes(x.id)))
    return toast('Wait for the current upload to finish.', 'info')
  try {
    const plan: DropPlan = await api.PrepareDrop(termId, paths)
    app.drop = {
      plan,
      paths,
      dest: plan.dest,
      command: plan.command,
      phase: 'confirm',
      ids: [],
      error: '',
      busy: false,
    }
    // We know the exact folder of this pane's shell: no questions asked.
    if (plan.source === 'session') await startDrop()
  } catch (e) {
    toast(errText(e), 'error')
  }
}

export async function startDrop() {
  const d = app.drop
  if (!d || d.busy) return
  d.error = ''
  d.busy = true
  try {
    if (!(await confirmReplace(await api.DropConflicts(d.plan.termId, d.paths, d.dest)))) return
    d.ids = (await api.StartDrop(d.plan.termId, d.paths, d.dest)) ?? []
    d.phase = 'running'
  } catch (e) {
    d.error = errText(e)
  } finally {
    d.busy = false
  }
}

export async function refreshDropCommand() {
  const d = app.drop
  if (d) d.command = (await api.ScpCommand(d.plan.termId, d.paths, d.dest)) ?? ''
}
