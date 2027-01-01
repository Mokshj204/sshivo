<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errText } from './api'
  import { app, openHost, refresh, requestVault, toast, uid } from './store.svelte'
  import type { Forward, Host, SerialConfig, Shell } from './types'

  // Colour choices for hosts (user data, stored as hex on the host record).
  const SWATCHES = ['#f7768e', '#ff9e64', '#e0af68', '#9ece6a', '#73daca', '#7dcfff', '#7aa2f7', '#bb9af7']
  const BAUDS = [1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200, 230400, 460800, 921600]

  type TabId = 'general' | 'conn' | 'fwd'
  interface EnvRow {
    id: string
    k: string
    v: string
  }

  let h = $state<Host | null>(null)
  let tab = $state<TabId>('general')
  let tags = $state('')
  let env = $state<EnvRow[]>([])
  let password = $state('')
  let hasPw = $state(false)
  let saving = $state(false)
  let error = $state('')
  let shells = $state<Shell[]>([])
  let ports = $state<string[]>([])
  let savedFwdIds = $state<string[]>([]) // forwards that exist on the backend already
  let loaded: unknown = null
  let root = $state<HTMLElement | null>(null)

  const isNew = $derived(!!h && !h.id)
  const kind = $derived(h?.kind ?? 'ssh')
  const sshHosts = $derived(app.hosts.filter((x) => x.kind === 'ssh' && x.id !== h?.id))
  const tabs = $derived.by(() => {
    const t: { id: TabId; label: string }[] = [
      { id: 'general', label: 'Host' },
      { id: 'conn', label: 'More options' },
    ]
    if (kind === 'ssh')
      t.push({ id: 'fwd', label: `Port forwards${h?.forwards.length ? ' (' + h.forwards.length + ')' : ''}` })
    return t
  })

  // Load a local copy whenever the editor is opened with a new host object.
  $effect(() => {
    const src = app.editHost
    if (!src) {
      h = null
      loaded = null
      return
    }
    if (src === loaded) return
    loaded = src
    untrack(() => init($state.snapshot(src) as Host))
  })

  function init(src: Host) {
    src.tags = src.tags ?? []
    src.env = src.env ?? {}
    src.forwards = src.forwards ?? []
    src.kind = src.kind || 'ssh'
    src.auth = src.auth || 'auto'
    if (src.kind === 'ssh' && !src.port) src.port = 22
    if (src.kind === 'serial' && !src.serial) src.serial = defaultSerial()
    h = src
    tags = src.tags.join(', ')
    env = Object.entries(src.env).map(([k, v]) => ({ id: uid(), k, v }))
    savedFwdIds = src.forwards.map((f) => f.id).filter(Boolean)
    password = ''
    hasPw = false
    error = ''
    tab = 'general'
    if (src.id)
      api
        .HasHostPassword(src.id)
        .then((v) => (hasPw = !!v))
        .catch(() => (hasPw = false))
    api
      .ListShells()
      .then((s) => (shells = s ?? []))
      .catch(() => (shells = []))
    void loadPorts()
    setTimeout(() => root?.querySelector<HTMLElement>('input')?.focus(), 40)
  }

  const defaultSerial = (): SerialConfig => ({ port: '', baud: 115200, dataBits: 8, stopBits: '1', parity: 'none' })

  async function loadPorts() {
    try {
      ports = (await api.ListSerialPorts()) ?? []
    } catch {
      ports = []
    }
  }

  function setKind(k: Host['kind']) {
    if (!h) return
    h.kind = k
    if (k === 'ssh' && !h.port) h.port = 22
    if (k === 'serial' && !h.serial) h.serial = defaultSerial()
    if (!tabs.some((t) => t.id === tab)) tab = 'general'
  }

  function close() {
    app.editHost = null
  }

  // ---------- environment & forwards ----------

  const addEnv = () => env.push({ id: uid(), k: '', v: '' })
  const delEnv = (id: string) => (env = env.filter((e) => e.id !== id))

  function addForward() {
    if (!h) return
    const f: Forward = {
      id: uid(),
      label: '',
      type: 'local',
      bindHost: '127.0.0.1',
      bindPort: 0,
      destHost: 'localhost',
      destPort: 0,
      autoStart: false,
    }
    h.forwards.push(f)
  }
  const delForward = (id: string) => {
    if (h) h.forwards = h.forwards.filter((f) => f.id !== id)
  }
  const fwdState = (f: Forward) => app.forwards.find((s) => s.hostId === h?.id && s.forwardId === f.id)
  const canControl = (f: Forward) => !!h?.id && savedFwdIds.includes(f.id)

  async function startFwd(f: Forward) {
    if (!h) return
    try {
      await api.StartForward(h.id, f.id)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }
  async function stopFwd(f: Forward) {
    if (!h) return
    try {
      await api.StopForward(h.id, f.id)
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ---------- key / password ----------

  async function browseKey() {
    try {
      const p = await api.PickKeyFile()
      if (p && h) h.keyPath = p
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function clearPassword() {
    if (!h?.id) return
    try {
      await api.SetHostPassword(h.id, '')
      hasPw = false
      toast('Saved password cleared', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ---------- save ----------

  const validPort = (p: number) => Number.isInteger(p) && p >= 1 && p <= 65535

  function validate(x: Host): { msg: string; tab: TabId } | null {
    if (!x.label.trim() && !x.address.trim()) return { msg: 'Enter a label or an address.', tab: 'general' }
    if (x.kind === 'ssh') {
      if (!x.address.trim()) return { msg: 'Enter the server address.', tab: 'general' }
      if (!validPort(Number(x.port))) return { msg: 'Port must be between 1 and 65535.', tab: 'general' }
    }
    if (x.kind === 'serial' && !x.serial?.port.trim()) return { msg: 'Choose a serial port.', tab: 'general' }
    if (x.keepAlive < 0) return { msg: 'Keep-alive cannot be negative.', tab: 'conn' }
    if (x.kind === 'ssh') {
      for (const f of x.forwards) {
        const name = f.label || `${f.type} forward`
        if (!validPort(Number(f.bindPort)))
          return { msg: `${name}: bind port must be between 1 and 65535.`, tab: 'fwd' }
        if (f.type !== 'dynamic') {
          if (!f.destHost.trim()) return { msg: `${name}: enter a destination host.`, tab: 'fwd' }
          if (!validPort(Number(f.destPort)))
            return { msg: `${name}: destination port must be between 1 and 65535.`, tab: 'fwd' }
        }
      }
    }
    return null
  }

  async function save(connect = false) {
    if (!h || saving) return
    const out = $state.snapshot(h) as Host
    out.label = out.label.trim()
    out.address = out.address.trim()
    out.username = out.username.trim()
    out.port = Number(out.port) || 0
    out.keepAlive = Number(out.keepAlive) || 0
    out.tags = [
      ...new Set(
        tags
          .split(',')
          .map((t) => t.trim())
          .filter(Boolean),
      ),
    ]
    out.env = {}
    for (const r of $state.snapshot(env)) if (r.k.trim()) out.env[r.k.trim()] = r.v
    out.forwards = out.forwards.map((f) => ({
      ...f,
      bindHost: f.bindHost.trim() || '127.0.0.1',
      bindPort: Number(f.bindPort) || 0,
      destHost: f.type === 'dynamic' ? '' : f.destHost.trim(),
      destPort: f.type === 'dynamic' ? 0 : Number(f.destPort) || 0,
    }))
    if (out.kind !== 'ssh') {
      out.forwards = []
      out.jumpHostId = ''
      out.agentForward = false
    }
    if (out.kind !== 'serial') out.serial = null
    else if (out.serial) {
      out.serial.port = out.serial.port.trim()
      out.serial.baud = Number(out.serial.baud) || 115200
      out.serial.dataBits = Number(out.serial.dataBits) || 8
    }
    const bad = validate(out)
    if (bad) {
      error = bad.msg
      tab = bad.tab
      return
    }
    error = ''
    saving = true
    try {
      const saved: Host = (await api.SaveHost(out)) ?? out
      const id = saved.id || out.id
      if (out.kind === 'ssh' && (out.auth === 'password' || out.auth === 'auto') && password && id) {
        // The password field is always usable: if the vault is missing or locked, ask for it right here.
        if (!app.vault.unlocked) await requestVault()
        if (app.vault.unlocked) {
          try {
            await api.SetHostPassword(id, password)
          } catch (e) {
            toast('Host saved, but the password was not: ' + errText(e), 'error')
          }
        } else {
          toast('Host saved without its password. You will be asked for it when you connect.', 'info')
        }
      }
      await refresh()
      close()
      if (connect) openHost(saved.id ? saved : { ...out, id })
    } catch (e) {
      error = errText(e)
    } finally {
      saving = false
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      close()
    } else if (e.key === 'Enter') {
      const t = e.target as HTMLElement
      if ((t.tagName === 'INPUT' && (t as HTMLInputElement).type !== 'checkbox') || e.ctrlKey || e.metaKey) {
        e.preventDefault()
        void save(isNew && h?.kind !== 'serial')
      }
    }
  }

  // After the vault modal closes focus falls to <body>; bring it back so Escape/Enter keep working.
  $effect(() => {
    if (!app.vaultModal && app.editHost) setTimeout(() => !root?.contains(document.activeElement) && root?.focus(), 40)
  })

  function tabKey(e: KeyboardEvent) {
    const i = tabs.findIndex((t) => t.id === tab)
    let n: number
    if (e.key === 'ArrowRight') n = (i + 1) % tabs.length
    else if (e.key === 'ArrowLeft') n = (i - 1 + tabs.length) % tabs.length
    else return
    e.preventDefault()
    tab = tabs[n].id
    ;(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('[role=tab]')[n]?.focus()
  }
</script>

{#if h}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={key}>
    <div
      class="modal wide"
      bind:this={root}
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      aria-label={isNew ? 'New host' : 'Edit host'}
    >
      <header>{isNew ? 'New host' : 'Edit host'}{h.label ? ' · ' + h.label : ''}</header>
      <div class="body">
        <div class="tabs-inline" role="tablist" tabindex="-1" onkeydown={tabKey}>
          {#each tabs as t}
            <button
              role="tab"
              id="he-tab-{t.id}"
              aria-selected={tab === t.id}
              tabindex={tab === t.id ? 0 : -1}
              class:on={tab === t.id}
              onclick={() => (tab = t.id)}
            >
              {t.label}
            </button>
          {/each}
        </div>

        <!-- ================= Host (essentials, like Termius) ================= -->
        {#if tab === 'general'}
          {#if h.kind === 'ssh'}
            <div class="row top">
              <div class="field grow">
                <label for="he-addr">Address</label>
                <input
                  id="he-addr"
                  class="input mono"
                  bind:value={h.address}
                  placeholder="example.com or 192.168.1.10"
                  autocomplete="off"
                  spellcheck="false"
                />
              </div>
              <div class="field" style="width:100px">
                <label for="he-port">Port</label>
                <input id="he-port" class="input mono" type="number" min="1" max="65535" bind:value={h.port} />
              </div>
            </div>

            <div class="row top">
              <div class="field grow">
                <label for="he-user">Username</label>
                <input id="he-user" class="input mono" bind:value={h.username} autocomplete="off" spellcheck="false" />
              </div>
              {#if h.auth === 'password' || h.auth === 'auto'}
                <div class="field grow">
                  <label for="he-pw">Password{h.auth === 'auto' ? ' (optional)' : ''}</label>
                  <div class="row">
                    <input
                      id="he-pw"
                      class="input grow"
                      type="password"
                      bind:value={password}
                      autocomplete="new-password"
                      placeholder={hasPw ? 'Saved. Type to replace' : 'Ask when connecting'}
                    />
                    {#if hasPw}<button class="btn sm danger" onclick={clearPassword} disabled={!app.vault.unlocked}>
                        Clear
                      </button>{/if}
                  </div>
                </div>
              {/if}
            </div>

            {#if password && !app.vault.unlocked}
              <div class="hint gapb">
                {app.vault.exists
                  ? 'The vault is locked: you will be asked to unlock it when you save.'
                  : 'Saving a password sets up your encrypted vault first (one master password, once).'}
              </div>
            {:else if h.auth === 'key' && !app.vault.unlocked}
              <div class="notice gapb">
                <span>
                  {app.vault.exists ? 'The vault is locked.' : 'No vault exists yet.'} Choosing a stored key needs an unlocked
                  vault.
                </span>
                <button class="btn sm" onclick={() => (app.vaultModal = true)}>
                  {app.vault.exists ? 'Unlock vault' : 'Create vault'}
                </button>
              </div>
            {/if}

            {#if h.auth === 'key' || h.auth === 'auto'}
              <div class="field">
                <label for="he-key">Private key{h.auth === 'auto' ? ' (optional)' : ''}</label>
                <div class="row">
                  <select
                    id="he-key"
                    class="input"
                    style="width:220px"
                    bind:value={h.keyId}
                    disabled={!app.vault.unlocked}
                    aria-label="Key from vault"
                  >
                    <option value="">
                      {app.vault.unlocked ? (app.keys.length ? 'No vault key' : 'No keys in vault') : 'Vault locked'}
                    </option>
                    {#each app.keys as k}<option value={k.id}>{k.name} ({k.type})</option>{/each}
                    {#if h.keyId && !app.keys.some((k) => k.id === h?.keyId)}<option value={h.keyId}>
                        (unavailable key)
                      </option>{/if}
                  </select>
                  <input
                    id="he-keypath"
                    class="input mono grow"
                    bind:value={h.keyPath}
                    placeholder="or a key file, e.g. ~/.ssh/id_ed25519"
                    spellcheck="false"
                    aria-label="Key file path"
                  />
                  <button class="btn" onclick={browseKey}>Browse…</button>
                </div>
              </div>
            {/if}
            {#if h.auth === 'interactive'}
              <p class="muted">Keyboard-interactive: you will be asked for each response when connecting.</p>
            {/if}
            {#if h.auth === 'agent'}
              <p class="muted">Uses keys from your SSH agent.</p>
            {/if}
          {/if}

          <div class="row top">
            <div class="field grow">
              <label for="he-label">Label</label>
              <input
                id="he-label"
                class="input"
                bind:value={h.label}
                placeholder={h.address || 'My server'}
                autocomplete="off"
              />
            </div>
            <div class="field" style="width:150px">
              <label for="he-kind">Type</label>
              <select
                id="he-kind"
                class="input"
                value={h.kind}
                onchange={(e) => setKind(e.currentTarget.value as Host['kind'])}
              >
                <option value="ssh">SSH</option>
                <option value="local">Local shell</option>
                <option value="serial">Serial port</option>
              </select>
            </div>
          </div>

          {#if h.kind === 'local'}
            <div class="field">
              <label for="he-shell">Shell</label>
              <select id="he-shell" class="input" bind:value={h.localShell} style="max-width:360px">
                <option value="">Default shell</option>
                {#each shells as s}<option value={s.id}>{s.name}</option>{/each}
                {#if h.localShell && !shells.some((s) => s.id === h?.localShell)}<option value={h.localShell}>
                    {h.localShell}
                  </option>{/if}
              </select>
            </div>
          {/if}

          {#if h.kind === 'serial' && h.serial}
            <div class="field">
              <label for="he-sport">Port</label>
              <div class="row">
                <input
                  id="he-sport"
                  class="input mono grow"
                  list="he-ports"
                  bind:value={h.serial.port}
                  placeholder={app.platform === 'windows' ? 'COM3' : '/dev/ttyUSB0'}
                />
                <datalist id="he-ports">
                  {#each ports as p}<option value={p}></option>{/each}
                </datalist>
                <button class="btn" onclick={loadPorts}>Rescan</button>
              </div>
              {#if !ports.length}<span class="hint">No serial ports detected. You can still type one in.</span>{/if}
            </div>
            <div class="row">
              <div class="field grow">
                <label for="he-baud">Baud rate</label>
                <select id="he-baud" class="input" bind:value={h.serial.baud}>
                  {#each BAUDS as b}<option value={b}>{b}</option>{/each}
                  {#if !BAUDS.includes(h.serial.baud)}<option value={h.serial.baud}>{h.serial.baud}</option>{/if}
                </select>
              </div>
              <div class="field grow">
                <label for="he-db">Data bits</label>
                <select id="he-db" class="input" bind:value={h.serial.dataBits}>
                  {#each [5, 6, 7, 8] as b}<option value={b}>{b}</option>{/each}
                </select>
              </div>
              <div class="field grow">
                <label for="he-sb">Stop bits</label>
                <select id="he-sb" class="input" bind:value={h.serial.stopBits}>
                  {#each ['1', '1.5', '2'] as b}<option value={b}>{b}</option>{/each}
                </select>
              </div>
              <div class="field grow">
                <label for="he-par">Parity</label>
                <select id="he-par" class="input" bind:value={h.serial.parity}>
                  {#each ['none', 'odd', 'even', 'mark', 'space'] as b}<option value={b}>{b}</option>{/each}
                </select>
              </div>
            </div>
          {/if}

          <div class="row top">
            <div class="field grow">
              <label for="he-group">Group</label>
              <select id="he-group" class="input" bind:value={h.groupId}>
                <option value="">Ungrouped</option>
                {#each [...app.groups].sort((a, b) => a.name.localeCompare(b.name)) as g}
                  <option value={g.id}>{g.name}</option>
                {/each}
              </select>
            </div>
            <div class="field grow">
              <label for="he-tags">Tags</label>
              <input
                id="he-tags"
                class="input"
                bind:value={tags}
                placeholder="prod, web, eu (comma separated)"
                autocomplete="off"
              />
            </div>
          </div>

          <!-- ================= More (optional settings) ================= -->
        {:else if tab === 'conn'}
          {#if h.kind === 'ssh'}
            <div class="row top">
              <div class="field grow">
                <label for="he-auth">Authentication method</label>
                <select id="he-auth" class="input" bind:value={h.auth}>
                  <option value="auto">Automatic (agent, keys, then password)</option>
                  <option value="password">Password</option>
                  <option value="key">Private key</option>
                  <option value="agent">SSH agent</option>
                  <option value="interactive">Keyboard-interactive</option>
                </select>
              </div>
              <div class="field grow">
                <label for="he-jump">Jump host</label>
                <select id="he-jump" class="input" bind:value={h.jumpHostId}>
                  <option value="">None (connect directly)</option>
                  {#each sshHosts as j}<option value={j.id}>{j.label}</option>{/each}
                </select>
              </div>
              <div class="field" style="width:150px">
                <label for="he-ka">Keep-alive (s)</label>
                <input id="he-ka" class="input" type="number" min="0" bind:value={h.keepAlive} />
                <span class="hint">0 = app default</span>
              </div>
            </div>
            <label class="check">
              <input type="checkbox" bind:checked={h.agentForward} /> Forward the SSH agent to this host
            </label>
          {/if}

          <div class="field">
            <span class="label" id="he-color-l">Colour</span>
            <div class="swatches" role="group" aria-labelledby="he-color-l">
              {#each SWATCHES as c}
                <button
                  class="sw"
                  class:sel={h.color === c}
                  style:background={c}
                  onclick={() => h && (h.color = c)}
                  aria-label="Colour {c}"
                  aria-pressed={h.color === c}
                ></button>
              {/each}
              <input
                type="color"
                value={h.color || '#7aa2f7'}
                oninput={(e) => h && (h.color = e.currentTarget.value)}
                aria-label="Custom colour"
              />
              <button class="btn sm" disabled={!h.color} onclick={() => h && (h.color = '')}>Clear</button>
            </div>
          </div>

          <label class="check"><input type="checkbox" bind:checked={h.favorite} /> Favorite</label>

          {#if h.kind !== 'serial'}
            <div class="field">
              <label for="he-startup">Startup command</label>
              <textarea
                id="he-startup"
                class="input"
                rows="3"
                bind:value={h.startupCommand}
                placeholder="Runs right after the session opens, e.g. cd /var/www && ls"
                spellcheck="false"></textarea>
            </div>

            <div class="field">
              <span class="label">Environment variables</span>
              {#if h.kind === 'ssh'}<span class="hint">
                  The server must allow them (AcceptEnv) for these to take effect.
                </span>{/if}
              {#each env as r (r.id)}
                <div class="row" style="margin-top:4px">
                  <input
                    class="input mono"
                    style="width:200px"
                    bind:value={r.k}
                    placeholder="NAME"
                    aria-label="Variable name"
                    spellcheck="false"
                  />
                  <span class="muted">=</span>
                  <input
                    class="input mono grow"
                    bind:value={r.v}
                    placeholder="value"
                    aria-label="Variable value"
                    spellcheck="false"
                  />
                  <button
                    class="btn sm icon ghost"
                    onclick={() => delEnv(r.id)}
                    aria-label="Remove variable"
                    title="Remove"
                  >
                    ✕
                  </button>
                </div>
              {/each}
              <div><button class="btn sm" style="margin-top:6px" onclick={addEnv}>+ Add variable</button></div>
            </div>
          {/if}

          <div class="field">
            <label for="he-notes">Notes</label>
            <textarea id="he-notes" class="input" rows="3" bind:value={h.notes} style="font-family:var(--font-ui)"
            ></textarea>
          </div>

          <!-- ================= Port forwards ================= -->
        {:else if tab === 'fwd'}
          {#if !h.forwards.length}
            <div class="empty" style="padding:20px 10px">
              No port forwards. Add one to tunnel a local, remote or SOCKS port through this host.
            </div>
          {/if}
          {#each h.forwards as f (f.id)}
            {@const st = fwdState(f)}
            <div class="card fwd">
              <div class="row top">
                <div class="field grow">
                  <label for="f-label-{f.id}">Label</label>
                  <input id="f-label-{f.id}" class="input" bind:value={f.label} placeholder="Database" />
                </div>
                <div class="field" style="width:200px">
                  <label for="f-type-{f.id}">Type</label>
                  <select id="f-type-{f.id}" class="input" bind:value={f.type}>
                    <option value="local">Local (-L)</option>
                    <option value="remote">Remote (-R)</option>
                    <option value="dynamic">Dynamic / SOCKS (-D)</option>
                  </select>
                </div>
              </div>
              <div class="row top">
                <div class="field grow">
                  <label for="f-bh-{f.id}">{f.type === 'remote' ? 'Remote bind host' : 'Bind host'}</label>
                  <input
                    id="f-bh-{f.id}"
                    class="input mono"
                    bind:value={f.bindHost}
                    placeholder="127.0.0.1"
                    spellcheck="false"
                  />
                </div>
                <div class="field" style="width:110px">
                  <label for="f-bp-{f.id}">Bind port</label>
                  <input
                    id="f-bp-{f.id}"
                    class="input mono"
                    type="number"
                    min="1"
                    max="65535"
                    bind:value={f.bindPort}
                  />
                </div>
                {#if f.type !== 'dynamic'}
                  <div class="field grow">
                    <label for="f-dh-{f.id}">Destination host</label>
                    <input
                      id="f-dh-{f.id}"
                      class="input mono"
                      bind:value={f.destHost}
                      placeholder="localhost"
                      spellcheck="false"
                    />
                  </div>
                  <div class="field" style="width:110px">
                    <label for="f-dp-{f.id}">Dest. port</label>
                    <input
                      id="f-dp-{f.id}"
                      class="input mono"
                      type="number"
                      min="1"
                      max="65535"
                      bind:value={f.destPort}
                    />
                  </div>
                {/if}
              </div>
              <div class="row">
                <label class="check" style="margin:0">
                  <input type="checkbox" bind:checked={f.autoStart} /> Start automatically
                </label>
                <span class="spacer"></span>
                {#if st}
                  <span
                    class="dot"
                    class:ok={st.state === 'active'}
                    class:err={st.state === 'error'}
                    class:wait={st.state === 'connecting' || st.state === 'reconnecting'}
                  ></span>
                  <span class:err={st.state === 'error'} class="muted" title={st.message}>
                    {st.state}{st.state === 'active' && st.connections ? ` · ${st.connections} conn.` : ''}
                  </span>
                {/if}
                {#if canControl(f)}
                  {#if st}
                    <button class="btn sm" onclick={() => stopFwd(f)}>Stop</button>
                  {:else}
                    <button class="btn sm" onclick={() => startFwd(f)}>Start</button>
                  {/if}
                {:else if h.id}
                  <span class="hint">Save to start</span>
                {/if}
                <button class="btn sm danger" onclick={() => delForward(f.id)}>Remove</button>
              </div>
              {#if st?.message}<div class="hint err" style="margin-top:4px">{st.message}</div>{/if}
            </div>
          {/each}
          <button class="btn" onclick={addForward}>+ Add port forward</button>
          {#if h.id}<p class="hint">
              Start/Stop use the saved version of a forward. Save the host to apply edits.
            </p>{/if}
        {/if}

        {#if error}<div class="err selectable" role="alert" style="margin-top:8px">{error}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={close}>Cancel</button>
        <button class="btn" disabled={saving} onclick={() => save()}>{saving ? 'Saving…' : 'Save'}</button>
        {#if isNew && h.kind !== 'serial'}
          <button class="btn primary" disabled={saving} onclick={() => save(true)}>Save &amp; connect</button>
        {/if}
      </footer>
    </div>
  </div>
{/if}

<style>
  .modal.wide {
    outline: none;
    height: min(640px, calc(100vh - 50px));
  }
  .modal .body {
    flex: 1;
    min-height: 0;
  }
  .tabs-inline button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
    border-radius: 4px;
  }
  .swatches {
    display: flex;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }
  .sw {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 2px solid var(--outline);
    cursor: pointer;
    padding: 0;
  }
  .sw.sel,
  .sw:hover {
    border-color: var(--text);
  }
  .gapb {
    margin-bottom: 12px;
  }
  .notice {
    display: flex;
    align-items: center;
    gap: 10px;
    justify-content: space-between;
    background: color-mix(in srgb, var(--warning) 14%, transparent);
    border: 1px solid var(--warning);
    border-radius: var(--radius-sm);
    padding: 7px 10px;
    margin: 6px 0 10px;
    font-size: 0.95em;
  }
  .fwd {
    margin-bottom: 10px;
    padding: 10px 14px;
  }
  .fwd .field {
    margin-bottom: 8px;
  }
</style>
