<script lang="ts">
  import { api, errText } from '../api'
  import { app, refresh, toast, uid } from '../store.svelte'
  import type { Forward, Host } from '../types'

  const sshHosts = $derived(app.hosts.filter((h) => h.kind === 'ssh'))

  interface Row {
    host: Host
    fwd: Forward
    state: string
    message: string
    connections: number
  }

  const rows = $derived.by<Row[]>(() => {
    const out: Row[] = []
    for (const host of app.hosts) {
      for (const fwd of host.forwards ?? []) {
        const st = app.forwards.find((f) => f.hostId === host.id && f.forwardId === fwd.id)
        out.push({
          host,
          fwd,
          state: st?.state ?? 'stopped',
          message: st?.message ?? '',
          connections: st?.connections ?? 0,
        })
      }
    }
    return out.sort((a, b) => a.host.label.localeCompare(b.host.label) || a.fwd.bindPort - b.fwd.bindPort)
  })

  const TYPE_LABEL: Record<string, string> = { local: 'Local', remote: 'Remote', dynamic: 'Dynamic (SOCKS)' }
  const STATE_LABEL: Record<string, string> = {
    stopped: 'Stopped',
    connecting: 'Connecting',
    active: 'Active',
    reconnecting: 'Reconnecting',
    error: 'Error',
  }
  const dotClass = (s: string) =>
    s === 'active' ? 'ok' : s === 'error' ? 'err' : s === 'connecting' || s === 'reconnecting' ? 'wait' : ''

  const bind = (f: Forward) => `${f.bindHost || '127.0.0.1'}:${f.bindPort}`
  const dest = (f: Forward) => (f.type === 'dynamic' ? 'SOCKS5 proxy' : `${f.destHost}:${f.destPort}`)

  let busy = $state<Record<string, boolean>>({})

  async function toggle(r: Row) {
    const key = r.host.id + r.fwd.id
    if (busy[key]) return
    busy[key] = true
    try {
      if (r.state === 'stopped' || r.state === 'error') await api.StartForward(r.host.id, r.fwd.id)
      else await api.StopForward(r.host.id, r.fwd.id)
      app.forwards = (await api.ListForwards()) ?? app.forwards
    } catch (e) {
      toast(errText(e), 'error')
    } finally {
      busy[key] = false
    }
  }

  function editHost(h: Host) {
    app.editHost = $state.snapshot(h) as Host
  }

  // ---------- add modal ----------

  let addOpen = $state(false)
  let busyAdd = $state(false)
  let err = $state('')
  let form = $state({
    hostId: '',
    type: 'local' as Forward['type'],
    label: '',
    bindHost: '127.0.0.1',
    bindPort: '',
    destHost: 'localhost',
    destPort: '',
    autoStart: false,
  })

  function openAdd() {
    form = {
      hostId: sshHosts[0]?.id ?? '',
      type: 'local',
      label: '',
      bindHost: '127.0.0.1',
      bindPort: '',
      destHost: 'localhost',
      destPort: '',
      autoStart: false,
    }
    err = ''
    addOpen = true
  }

  function pickType(t: Forward['type']) {
    form.type = t
    // remote forwards listen on the server, so 0.0.0.0/127.0.0.1 there is the server's loopback
    form.bindHost = '127.0.0.1'
    if (t === 'dynamic') form.bindPort = form.bindPort || '1080'
  }

  const validPort = (s: string) => /^\d+$/.test(s.trim()) && +s >= 1 && +s <= 65535

  async function add() {
    if (busyAdd) return
    const host = app.hosts.find((h) => h.id === form.hostId)
    if (!host) return void (err = 'Choose a host.')
    if (!validPort(form.bindPort)) return void (err = 'Enter a listen port between 1 and 65535.')
    if (form.type !== 'dynamic') {
      if (!form.destHost.trim()) return void (err = 'Enter the destination host.')
      if (!validPort(form.destPort)) return void (err = 'Enter a destination port between 1 and 65535.')
    }
    const bp = +form.bindPort
    if (
      (host.forwards ?? []).some(
        (f) =>
          f.bindPort === bp &&
          (f.bindHost || '127.0.0.1') === (form.bindHost.trim() || '127.0.0.1') &&
          f.type === form.type,
      )
    )
      return void (err = 'This host already has a forward listening on that port.')
    const fwd: Forward = {
      id: uid(),
      label: form.label.trim(),
      type: form.type,
      bindHost: form.bindHost.trim() || '127.0.0.1',
      bindPort: bp,
      destHost: form.type === 'dynamic' ? '' : form.destHost.trim(),
      destPort: form.type === 'dynamic' ? 0 : +form.destPort,
      autoStart: form.autoStart,
    }
    busyAdd = true
    err = ''
    try {
      const next = $state.snapshot(host) as Host
      next.forwards = [...(next.forwards ?? []), fwd]
      await api.SaveHost(next)
      await refresh()
      addOpen = false
      toast('Forward added', 'ok')
    } catch (e) {
      err = errText(e)
    } finally {
      busyAdd = false
    }
  }

  function modalKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      addOpen = false
    } else if (e.key === 'Enter') {
      const t = e.target as HTMLElement
      if (t.tagName === 'BUTTON' || t.tagName === 'SELECT') return
      e.preventDefault()
      void add()
    }
  }

  function focusFirst(node: HTMLElement) {
    setTimeout(() => node.querySelector<HTMLElement>('select,input')?.focus(), 30)
  }
</script>

<div class="page">
  <h1>Port forwarding</h1>
  <p class="sub">
    Tunnel traffic through your SSH hosts. Forwards belong to a host and are started here or from its connection.
  </p>

  <div class="toolbar">
    <button class="btn primary" onclick={openAdd} disabled={!sshHosts.length}>Add forward</button>
    {#if !sshHosts.length}<span class="hint">Add an SSH host first.</span>{/if}
  </div>

  {#if !rows.length}
    <div class="empty">
      <div style="font-size:1.1em;color:var(--secondary)">No port forwards yet</div>
      <p>
        Forward a local port to a service behind your server, expose a local port on the server, or run a SOCKS proxy.
      </p>
    </div>
  {:else}
    <div class="tablewrap">
      <table>
        <thead>
          <tr>
            <th>Host</th><th>Type</th><th>Listen</th><th>Destination</th><th>Status</th><th>
              <span class="sr">Actions</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {#each rows as r (r.host.id + r.fwd.id)}
            {@const running = r.state !== 'stopped' && r.state !== 'error'}
            <tr>
              <td>
                <div class="strong">{r.host.label}</div>
                {#if r.fwd.label}<div class="muted small">{r.fwd.label}</div>{/if}
              </td>
              <td><span class="tag">{TYPE_LABEL[r.fwd.type] ?? r.fwd.type}</span></td>
              <td class="mono">{r.fwd.type === 'remote' ? 'server ' : ''}{bind(r.fwd)}</td>
              <td class="mono">{r.fwd.type === 'remote' ? 'local ' : ''}{dest(r.fwd)}</td>
              <td>
                <span class="state" title={r.message}>
                  <span class="dot {dotClass(r.state)}" aria-hidden="true"></span>
                  <span>{STATE_LABEL[r.state] ?? r.state}</span>
                  {#if r.state === 'active' && r.connections > 0}
                    <span class="muted small">{r.connections} connection{r.connections === 1 ? '' : 's'}</span>
                  {/if}
                </span>
                {#if r.message && r.state !== 'active'}<div class="err small selectable">{r.message}</div>{/if}
              </td>
              <td class="act">
                <button
                  class="btn sm"
                  class:primary={!running}
                  disabled={busy[r.host.id + r.fwd.id]}
                  onclick={() => toggle(r)}
                >
                  {running ? 'Stop' : 'Start'}
                </button>
                <button class="btn sm ghost" onclick={() => editHost(r.host)}>Edit host</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

{#if addOpen}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={modalKey}>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Add port forward" use:focusFirst>
      <header>Add port forward</header>
      <div class="body">
        <div class="field">
          <label for="fw-host">Host</label>
          <select id="fw-host" class="input" bind:value={form.hostId}>
            {#each sshHosts as h}<option value={h.id}>{h.label} ({h.address})</option>{/each}
          </select>
        </div>
        <div class="field">
          <label for="fw-type">Type</label>
          <select
            id="fw-type"
            class="input"
            value={form.type}
            onchange={(e) => pickType(e.currentTarget.value as Forward['type'])}
          >
            <option value="local">Local - listen here, connect from the server</option>
            <option value="remote">Remote - listen on the server, connect from here</option>
            <option value="dynamic">Dynamic - SOCKS5 proxy on this computer</option>
          </select>
        </div>
        <div class="field">
          <label for="fw-label">Label (optional)</label>
          <input
            id="fw-label"
            class="input"
            bind:value={form.label}
            placeholder="e.g. Staging database"
            autocomplete="off"
          />
        </div>
        <div class="row top">
          <div class="field grow">
            <label for="fw-bh">{form.type === 'remote' ? 'Listen address (on server)' : 'Listen address'}</label>
            <input id="fw-bh" class="input mono" bind:value={form.bindHost} spellcheck="false" autocomplete="off" />
          </div>
          <div class="field" style="width:110px">
            <label for="fw-bp">Listen port</label>
            <input
              id="fw-bp"
              class="input mono"
              inputmode="numeric"
              bind:value={form.bindPort}
              placeholder={form.type === 'dynamic' ? '1080' : '8080'}
              autocomplete="off"
            />
          </div>
        </div>
        {#if form.type !== 'dynamic'}
          <div class="row top">
            <div class="field grow">
              <label for="fw-dh">
                {form.type === 'remote'
                  ? 'Destination (reachable from this computer)'
                  : 'Destination (as seen from the server)'}
              </label>
              <input id="fw-dh" class="input mono" bind:value={form.destHost} spellcheck="false" autocomplete="off" />
            </div>
            <div class="field" style="width:110px">
              <label for="fw-dp">Port</label>
              <input
                id="fw-dp"
                class="input mono"
                inputmode="numeric"
                bind:value={form.destPort}
                placeholder="5432"
                autocomplete="off"
              />
            </div>
          </div>
        {/if}
        <label class="check">
          <input type="checkbox" bind:checked={form.autoStart} /> Start automatically when connecting to this host
        </label>
        {#if err}<div class="err selectable" role="alert">{err}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (addOpen = false)}>Cancel</button>
        <button class="btn primary" disabled={busyAdd} onclick={add}>{busyAdd ? 'Adding…' : 'Add forward'}</button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .tablewrap {
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    overflow: auto;
    background: var(--surface);
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th {
    text-align: left;
    font-weight: 500;
    font-size: 0.88em;
    color: var(--secondary);
    padding: 8px 14px;
    background: var(--panel);
    border-bottom: 1px solid var(--outline);
    white-space: nowrap;
  }
  td {
    padding: 9px 14px;
    border-bottom: 1px solid var(--outline);
    vertical-align: middle;
  }
  tbody tr:last-child td {
    border-bottom: 0;
  }
  tbody tr:hover {
    background: var(--surface-hover);
  }
  .strong {
    font-weight: 600;
  }
  .small {
    font-size: 0.85em;
  }
  .state {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .act {
    white-space: nowrap;
    text-align: right;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
</style>
