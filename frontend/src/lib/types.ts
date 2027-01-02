// Shapes that cross the Go <-> JS boundary (mirrors internal/model and friends).

export interface Forward {
  id: string
  label: string
  type: 'local' | 'remote' | 'dynamic'
  bindHost: string
  bindPort: number
  destHost: string
  destPort: number
  autoStart: boolean
}

export interface SerialConfig {
  port: string
  baud: number
  dataBits: number
  stopBits: string
  parity: string
  flowControl?: string
}

export interface HostIssue {
  level: 'error' | 'warn'
  msg: string
}

export interface Host {
  id: string
  label: string
  kind: 'ssh' | 'local' | 'serial'
  address: string
  port: number
  username: string
  auth: 'auto' | 'password' | 'key' | 'agent' | 'interactive'
  keyId: string
  keyPath: string
  jumpHostId: string
  groupId: string
  tags: string[]
  color: string
  notes: string
  favorite: boolean
  agentForward: boolean
  keepAlive: number
  startupCommand: string
  env: Record<string, string>
  localShell: string
  serial: SerialConfig | null
  forwards: Forward[]
  source: string
  created: number
  lastUsed: number
}

export interface Group {
  id: string
  name: string
  parentId: string
  color: string
}

export interface Snippet {
  id: string
  name: string
  command: string
  description: string
  tags: string[]
}

export interface Settings {
  tabLayout: 'horizontal' | 'vertical'
  verticalTabWidth: number
  theme: 'system' | 'dark' | 'light' | 'custom'
  customTheme: string
  lightTheme: string
  darkTheme: string
  uiFont: string
  uiFontSize: number
  termFont: string
  termFontSize: number
  lineHeight: number
  cursorStyle: 'block' | 'bar' | 'underline'
  cursorBlink: boolean
  scrollback: number
  copyOnSelect: boolean
  rightClickPaste: boolean
  gpuRendering: boolean
  defaultShell: string
  keepAlive: number
  autoReconnect: boolean
  reconnectMax: number
  logSessions: boolean
  rememberVault: boolean
  autoLockMinutes: number
  showHiddenFiles: boolean
  sidebarCollapsed: boolean
  autoUpdate: boolean
}

export interface VaultStatus {
  exists: boolean
  unlocked: boolean
  hasRecovery: boolean
}

export interface RemovableDrive {
  path: string
  name: string
}

export interface RecoveryFile {
  path: string
  drive: string
  matches: boolean
}

export interface KeyInfo {
  id: string
  name: string
  type: string
  publicKey: string
  fingerprint: string
  created: number
  hardware?: boolean
}

export interface ThemeInfo {
  name: string
  base: 'dark' | 'light'
  error: string
}

export interface Theme {
  name?: string
  base: 'dark' | 'light'
  colors: Record<string, string>
  terminal: {
    background: string
    foreground: string
    cursor: string
    cursorAccent: string
    selection: string
    ansi: string[]
  }
  fonts: { ui: string; terminal: string; uiSize: number; terminalSize: number }
}

export interface FontFile {
  file: string
  family: string
  weight: number
  style: string
}

export interface Shell {
  id: string
  name: string
  path: string
  args: string[]
}

export interface PromptField {
  label: string
  secret: boolean
}

export interface Prompt {
  id: string
  sessionId: string
  kind: 'hostkey' | 'hostkey-changed' | 'password' | 'passphrase' | 'keyboard-interactive'
  title: string
  message: string
  host: string
  keyType: string
  fingerprint: string
  oldFingerprints: string[]
  fields: PromptField[]
  canSave: boolean
}

export interface FileEntry {
  name: string
  path: string
  size: number
  mode: string
  perm: number
  isDir: boolean
  isLink: boolean
  modTime: number
}

export interface Transfer {
  id: string
  sftpId: string
  direction: 'upload' | 'download'
  name: string
  source: string
  target: string
  done: number
  total: number
  state: 'queued' | 'running' | 'done' | 'error' | 'cancelled'
  error: string
}

export interface DropPlan {
  termId: string
  host: string
  dest: string
  source: 'session' | 'connection' | 'home'
  names: string[]
  command: string
}

export interface ForwardState {
  hostId: string
  forwardId: string
  state: string
  message: string
  connections: number
}

export interface KnownHost {
  hosts: string | string[]
  keyType: string
  fingerprint: string
}

export interface CloudInstance {
  provider: string
  id: string
  name: string
  address: string
  private: string
  region: string
  state: string
  tags: Record<string, string>
}

export interface PromptAnswer {
  ok: boolean
  values: string[]
  save: boolean
}

export interface SecurityKeyStatus {
  available: boolean
  error?: string
  devices: { path: string; product: string; manufacturer: string }[]
}

export interface State {
  data: { hosts: Host[] | null; groups: Group[] | null; snippets: Snippet[] | null }
  settings: Settings
  vault: VaultStatus
  version: string
  dataDir: string
  platform: string
  notice: string
}

export interface ExportInfo {
  created: number // unix seconds, 0 = unknown
  hosts: number
  groups: number
  snippets: number
  keys: number
  passwords: number
  themes: number
  hasSettings: boolean
  needsVault: boolean
}

export interface UpdateStatus {
  phase: 'idle' | 'checking' | 'current' | 'available' | 'downloading' | 'ready' | 'error'
  version: string
  notes: string
  url: string
  message: string
  progress: number
  lastCheck: number // unix seconds, 0 = never
  canInstall: boolean
}

// ---- tabs and panes (frontend only) ----

export type PaneSpec =
  | { kind: 'ssh'; hostId: string }
  | { kind: 'quick'; target: string }
  | { kind: 'local'; shellId: string }
  | { kind: 'serial'; hostId?: string; cfg?: SerialConfig }

export interface Leaf {
  type: 'leaf'
  id: string
  spec: PaneSpec
  title: string
}

export interface Split {
  type: 'split'
  id: string
  dir: 'row' | 'col'
  ratio: number
  a: PaneNode
  b: PaneNode
}

export type PaneNode = Leaf | Split

export interface TermTab {
  id: string
  kind: 'term'
  title: string
  color: string
  root: PaneNode
  focused: string // leaf id
  broadcast: boolean
}

export interface SftpTab {
  id: string
  kind: 'sftp'
  title: string
  color: string
  hostId: string // empty for a quick connection, which is not saved
  termId?: string // opened from this terminal: start in its folder
}

export type Tab = TermTab | SftpTab
