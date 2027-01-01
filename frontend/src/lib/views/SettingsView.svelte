<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../api'
  import BackupModal from '../BackupModal.svelte'
  import { app, libraryLocked, requestVault, saveSettings, toast } from '../store.svelte'
  import type { Settings, Shell } from '../types'

  const s = $derived(app.settings)

  let shells = $state<Shell[]>([])
  onMount(async () => {
    try {
      shells = (await api.ListShells()) ?? []
    } catch {
      shells = []
    }
  })

  async function save(patch: Partial<Settings>) {
    try {
      await saveSettings(patch)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  /** Number input that clamps on commit (change/blur), not on each keystroke. */
  function num(key: keyof Settings, min: number, max: number, opts: { float?: boolean; fallback: number }) {
    return (e: Event) => {
      const el = e.currentTarget as HTMLInputElement
      let n = Number(el.value.trim())
      if (el.value.trim() === '' || !Number.isFinite(n)) n = opts.fallback
      n = Math.min(max, Math.max(min, n))
      n = opts.float ? Math.round(n * 100) / 100 : Math.round(n)
      el.value = String(n)
      if (n !== s[key]) void save({ [key]: n } as Partial<Settings>)
    }
  }

  // slider: live preview of the label while dragging, save on release
  let dragW = $state<number | null>(null)
  const widthShown = $derived(dragW ?? s.verticalTabWidth ?? 200)
  function widthCommit(e: Event) {
    const n = Math.min(420, Math.max(140, Math.round(Number((e.currentTarget as HTMLInputElement).value) || 200)))
    dragW = null
    if (n !== s.verticalTabWidth) void save({ verticalTabWidth: n })
  }

  async function open(fn: () => Promise<void>) {
    try {
      await fn()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ---------- backup ----------
  let backup = $state<'' | 'export' | 'import'>('')
  async function exportAll() {
    if (libraryLocked() && !(await requestVault())) return
    backup = 'export'
  }

  // ---------- updates ----------
  const up = $derived(app.update)
  const checked = $derived(up.lastCheck ? 'Last checked ' + new Date(up.lastCheck * 1000).toLocaleString() : '')
  const updateText = $derived.by(() => {
    switch (up.phase) {
      case 'checking':
        return 'Checking…'
      case 'current':
        return 'You have the latest version.'
      case 'downloading':
        return `Downloading version ${up.version}… ${up.progress}%`
      case 'ready':
        return s.autoUpdate && !up.message
          ? `Version ${up.version} is ready. It installs when you close SSHivo.`
          : `Version ${up.version} is ready to install.`
      case 'available':
        return `Version ${up.version} is available.`
      case 'error':
        return 'The update did not work.'
      case 'idle':
        return ''
    }
  })
  async function check() {
    try {
      app.update = await api.CheckForUpdates()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  const SHORTCUTS: [string, string][] = [
    ['Ctrl+K', 'Command palette'],
    ['Ctrl+T', 'New local terminal'],
    ['Ctrl+W', 'Close tab'],
    ['Ctrl+Tab', 'Next tab'],
    ['Ctrl+Shift+Tab', 'Previous tab'],
    ['Ctrl+1 to 9', 'Jump to tab'],
    ['Ctrl+,', 'Settings'],
    ['Ctrl+Shift+C', 'Copy in terminal'],
    ['Ctrl+Shift+V', 'Paste in terminal'],
    ['Ctrl+Shift+F', 'Find in terminal'],
  ]
</script>

<div class="page">
  <h1>Settings</h1>
  <p class="sub">Changes are saved automatically.</p>

  <!-- ===================== Tabs ===================== -->
  <section class="card">
    <h3>Tabs</h3>
    <div class="layouts" role="radiogroup" aria-label="Tab layout">
      <label class="lay" class:on={s.tabLayout !== 'vertical'}>
        <input
          type="radio"
          name="layout"
          checked={s.tabLayout !== 'vertical'}
          onchange={() => save({ tabLayout: 'horizontal' })}
        />
        <span class="mock h" aria-hidden="true">
          <span class="mbar"><i class="t on"></i><i class="t"></i><i class="t"></i></span>
          <span class="mbody"></span>
        </span>
        <span class="lname">Horizontal</span>
        <span class="muted lhint">Tabs run along the top, like a browser.</span>
      </label>
      <label class="lay" class:on={s.tabLayout === 'vertical'}>
        <input
          type="radio"
          name="layout"
          checked={s.tabLayout === 'vertical'}
          onchange={() => save({ tabLayout: 'vertical' })}
        />
        <span class="mock v" aria-hidden="true">
          <span class="mside"><i class="t on"></i><i class="t"></i><i class="t"></i></span>
          <span class="mbody"></span>
        </span>
        <span class="lname">Vertical</span>
        <span class="muted lhint">A sidebar list on the left. Great for many open sessions.</span>
      </label>
    </div>

    {#if s.tabLayout === 'vertical'}
      <div class="field" style="margin-top:14px;max-width:420px">
        <label for="st-vw">Sidebar width <span class="muted">({widthShown}px)</span></label>
        <input
          id="st-vw"
          class="range"
          type="range"
          min="140"
          max="420"
          step="2"
          value={s.verticalTabWidth ?? 200}
          oninput={(e) => (dragW = Number(e.currentTarget.value))}
          onchange={widthCommit}
        />
      </div>
    {/if}
  </section>

  <!-- ===================== Terminal ===================== -->
  <section class="card">
    <h3>Terminal</h3>
    <div class="grid">
      <div class="field">
        <label for="st-fs">Font size</label>
        <input
          id="st-fs"
          class="input"
          type="number"
          min="8"
          max="32"
          step="1"
          value={s.termFontSize}
          onchange={num('termFontSize', 8, 32, { fallback: 14 })}
        />
        <span class="hint">8 to 32. Change the font itself under Themes &amp; fonts.</span>
      </div>
      <div class="field">
        <label for="st-lh">Line height</label>
        <input
          id="st-lh"
          class="input"
          type="number"
          min="1"
          max="2"
          step="0.05"
          value={s.lineHeight}
          onchange={num('lineHeight', 1, 2, { float: true, fallback: 1.15 })}
        />
        <span class="hint">1.0 to 2.0</span>
      </div>
      <div class="field">
        <label for="st-cs">Cursor</label>
        <select
          id="st-cs"
          class="input"
          value={s.cursorStyle}
          onchange={(e) => save({ cursorStyle: e.currentTarget.value as Settings['cursorStyle'] })}
        >
          <option value="bar">Bar</option>
          <option value="block">Block</option>
          <option value="underline">Underline</option>
        </select>
      </div>
      <div class="field">
        <label for="st-sb">Scrollback lines</label>
        <input
          id="st-sb"
          class="input"
          type="number"
          min="500"
          max="200000"
          step="500"
          value={s.scrollback}
          onchange={num('scrollback', 500, 200000, { fallback: 10000 })}
        />
        <span class="hint">500 to 200,000. More lines use more memory.</span>
      </div>
      <div class="field">
        <label for="st-sh">Default shell</label>
        <select
          id="st-sh"
          class="input"
          value={s.defaultShell ?? ''}
          onchange={(e) => save({ defaultShell: e.currentTarget.value })}
        >
          <option value="">Default</option>
          {#each shells as sh}<option value={sh.id}>{sh.name}</option>{/each}
          {#if s.defaultShell && !shells.some((x) => x.id === s.defaultShell)}<option value={s.defaultShell}>
              {s.defaultShell} (not found)
            </option>{/if}
        </select>
        <span class="hint">Used for new local terminals.</span>
      </div>
    </div>
    <label class="check">
      <input type="checkbox" checked={s.cursorBlink} onchange={(e) => save({ cursorBlink: e.currentTarget.checked })} /> Blinking
      cursor
    </label>
    <label class="check">
      <input
        type="checkbox"
        checked={s.copyOnSelect}
        onchange={(e) => save({ copyOnSelect: e.currentTarget.checked })}
      /> Copy text automatically when selected
    </label>
    <label class="check">
      <input
        type="checkbox"
        checked={s.rightClickPaste}
        onchange={(e) => save({ rightClickPaste: e.currentTarget.checked })}
      /> Right-click pastes (otherwise opens a menu)
    </label>
    <label class="check">
      <input
        type="checkbox"
        checked={s.gpuRendering}
        onchange={(e) => save({ gpuRendering: e.currentTarget.checked })}
      /> GPU-accelerated rendering
    </label>
    <div class="hint" style="margin-left:26px;margin-top:-4px">
      Turn this off if text looks glitchy or the terminal is blank. Applies to terminals opened afterwards.
    </div>
  </section>

  <!-- ===================== Connection ===================== -->
  <section class="card">
    <h3>Connection</h3>
    <div class="grid">
      <div class="field">
        <label for="st-ka">Keep-alive interval (seconds)</label>
        <input
          id="st-ka"
          class="input"
          type="number"
          min="0"
          max="3600"
          step="5"
          value={s.keepAlive}
          onchange={num('keepAlive', 0, 3600, { fallback: 30 })}
        />
        <span class="hint">Sends a heartbeat so idle sessions stay open. 0 turns it off.</span>
      </div>
      <div class="field">
        <label for="st-rm">Maximum reconnect attempts</label>
        <input
          id="st-rm"
          class="input"
          type="number"
          min="1"
          max="100"
          step="1"
          value={s.reconnectMax}
          onchange={num('reconnectMax', 1, 100, { fallback: 5 })}
          disabled={!s.autoReconnect}
        />
        <span class="hint">Before giving up on a dropped connection.</span>
      </div>
    </div>
    <label class="check">
      <input
        type="checkbox"
        checked={s.autoReconnect}
        onchange={(e) => save({ autoReconnect: e.currentTarget.checked })}
      /> Reconnect automatically when a session drops
    </label>
  </section>

  <!-- ===================== Privacy ===================== -->
  <section class="card">
    <h3>Privacy &amp; security</h3>
    <label class="check">
      <input type="checkbox" checked={s.logSessions} onchange={(e) => save({ logSessions: e.currentTarget.checked })} /> Save
      a log of each terminal session
    </label>
    <div class="hint" style="margin:-4px 0 8px 26px">
      Logs contain everything shown in the terminal, including anything sensitive that gets printed.
    </div>
    <div style="margin:0 0 14px 26px">
      <button class="btn sm" onclick={() => open(() => api.OpenLogsFolder())}>Open logs folder</button>
    </div>

    <label class="check">
      <input
        type="checkbox"
        checked={s.rememberVault}
        onchange={async (e) => {
          const box = e.currentTarget
          await save({ rememberVault: box.checked })
          box.checked = app.settings.rememberVault // it may have been refused
        }}
      /> Open the vault automatically on this computer
    </label>
    <div class="hint" style="margin:-4px 0 8px 26px">
      Less safe: any program on your account could open it too. Manage the vault itself under Keys &amp; vault.
    </div>

    <div class="field" style="max-width:300px;margin-top:10px">
      <label for="st-al">Lock the vault after (minutes of inactivity)</label>
      <input
        id="st-al"
        class="input"
        type="number"
        min="0"
        max="1440"
        step="1"
        value={s.autoLockMinutes}
        onchange={num('autoLockMinutes', 0, 1440, { fallback: 0 })}
      />
      <span class="hint">0 means never lock automatically.</span>
    </div>
  </section>

  <!-- ===================== Files ===================== -->
  <section class="card">
    <h3>Files</h3>
    <label class="check">
      <input
        type="checkbox"
        checked={s.showHiddenFiles}
        onchange={(e) => save({ showHiddenFiles: e.currentTarget.checked })}
      /> Show hidden files (names starting with a dot) in the file manager
    </label>
  </section>

  <!-- ===================== Backup ===================== -->
  <section class="card">
    <h3>Backup</h3>
    <p class="muted" style="margin-top:0">
      Move everything to another computer, or keep a copy, in one file protected by a password.
    </p>
    <div class="uprow">
      <button class="btn" onclick={exportAll}>Export…</button>
      <button class="btn" onclick={() => (backup = 'import')}>Import…</button>
    </div>
  </section>

  <!-- ===================== About ===================== -->
  <section class="card">
    <h3>About</h3>
    <dl class="about">
      <dt>Version</dt>
      <dd>SSHivo {app.version || 'dev'}</dd>
      <dt>Updates</dt>
      <dd class="updates">
        <div class="uprow">
          <button class="btn sm" disabled={up.phase === 'checking' || up.phase === 'downloading'} onclick={check}>
            Check for updates
          </button>
          {#if up.phase === 'ready'}
            <button class="btn sm primary" onclick={() => open(() => api.RestartToUpdate())}>Restart to update</button>
          {/if}
          {#if up.url}
            <button class="btn sm ghost" onclick={() => open(() => api.OpenURL(up.url))}>What's new</button>
          {/if}
        </div>
        <div role="status">{updateText}</div>
        {#if up.message}<div class:err={up.phase === 'error'} class:hint={up.phase !== 'error'}>{up.message}</div>{/if}
        {#if checked}<div class="hint">{checked}</div>{/if}
        <label class="check">
          <input
            type="checkbox"
            checked={s.autoUpdate}
            onchange={(e) => save({ autoUpdate: e.currentTarget.checked })}
          />
          Update automatically
        </label>
        <div class="hint">
          Asks GitHub for a new version at most twice a day and installs it after you close SSHivo, never while you
          work.
        </div>
      </dd>
      <dt>Data folder</dt>
      <dd class="datadir">
        <span class="mono selectable path">{app.dataDir}</span>
        <button class="btn sm" onclick={() => open(() => api.OpenDataFolder())}>Open</button>
      </dd>
    </dl>

    <h4 class="kh">Keyboard shortcuts</h4>
    <table class="keys">
      <tbody>
        {#each SHORTCUTS as [k, d]}
          <tr>
            <td>
              {#each k.split('+') as part, i}{#if i}<span class="plus">+</span>{/if}<kbd>{part}</kbd>{/each}
            </td>
            <td>{d}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </section>
</div>

{#if backup}<BackupModal mode={backup} onclose={() => (backup = '')} />{/if}

<style>
  .updates {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .uprow {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .card {
    margin-bottom: 14px;
    max-width: 820px;
  }
  .card h3 {
    margin: 0 0 12px;
    font-size: 1.05em;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 0 18px;
  }
  .grid .input {
    max-width: 100%;
  }
  .hint {
    display: block;
  }
  input[type='checkbox'],
  input[type='radio'] {
    accent-color: var(--accent);
  }

  .layouts {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  @media (max-width: 640px) {
    .layouts {
      grid-template-columns: 1fr;
    }
  }
  .lay {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 10px;
    border: 2px solid var(--outline);
    border-radius: var(--radius);
    cursor: pointer;
  }
  .lay:hover {
    background: var(--surface-hover);
  }
  .lay.on {
    border-color: var(--accent);
    background: var(--surface-active);
  }
  .lay:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .lay input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .lname {
    font-weight: 600;
    margin-top: 6px;
  }
  .lname::after {
    content: '';
  }
  .lay.on .lname::before {
    content: '\2713\00a0';
    color: var(--accent);
  }
  .lhint {
    font-size: 0.88em;
  }

  .mock {
    display: flex;
    height: 96px;
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    background: var(--window);
    overflow: hidden;
  }
  .mock.h {
    flex-direction: column;
  }
  .mock .mbody {
    flex: 1;
    margin: 6px;
    border-radius: 3px;
    background: var(--panel);
    border: 1px solid var(--outline);
    position: relative;
  }
  .mock .mbody::before,
  .mock .mbody::after {
    content: '';
    position: absolute;
    left: 8px;
    height: 4px;
    border-radius: 2px;
    background: var(--dim);
    opacity: 0.6;
  }
  .mock .mbody::before {
    top: 9px;
    width: 45%;
  }
  .mock .mbody::after {
    top: 19px;
    width: 30%;
    background: var(--accent);
    opacity: 0.9;
  }
  .mbar {
    display: flex;
    gap: 4px;
    padding: 6px 6px 0;
    background: var(--panel);
    border-bottom: 1px solid var(--outline);
  }
  .mbar .t {
    display: block;
    width: 44px;
    height: 14px;
    border-radius: 4px 4px 0 0;
    background: var(--surface);
  }
  .mbar .t.on {
    background: var(--window);
    border: 1px solid var(--outline);
    border-bottom: 0;
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .mside {
    width: 38%;
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 6px;
    background: var(--panel);
    border-right: 1px solid var(--outline);
  }
  .mside .t {
    display: block;
    height: 14px;
    border-radius: 4px;
    background: var(--surface);
  }
  .mside .t.on {
    background: var(--surface-active);
  }

  .range {
    width: 100%;
    accent-color: var(--accent);
  }

  .about {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: 8px 12px;
    margin: 0 0 16px;
    align-items: center;
  }
  .about dt {
    color: var(--secondary);
  }
  .about dd {
    margin: 0;
  }
  .datadir {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .datadir .path {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
  }
  .kh {
    margin: 4px 0 8px;
    font-size: 0.95em;
    color: var(--secondary);
  }
  .keys {
    border-collapse: collapse;
    width: 100%;
    max-width: 520px;
  }
  .keys td {
    padding: 5px 0;
    border-bottom: 1px solid var(--outline);
  }
  .keys td:first-child {
    width: 220px;
    white-space: nowrap;
  }
  .keys tr:last-child td {
    border-bottom: 0;
  }
  kbd {
    font-family: var(--font-term);
    font-size: 0.85em;
    padding: 1px 6px;
    border: 1px solid var(--outline);
    border-bottom-width: 2px;
    border-radius: 4px;
    background: var(--panel);
  }
  .plus {
    margin: 0 4px;
    color: var(--dim);
  }
</style>
