<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../api'
  import { confirmDialog, toast } from '../store.svelte'

  // The Go side joins every host pattern of a known_hosts line with commas into one string
  // (types.ts declares string[]; accept both).
  interface Entry {
    key: string
    names: { raw: string; host: string; port: number; hashed: boolean }[]
    keyType: string
    fingerprint: string
  }

  let entries = $state<Entry[]>([])
  let loading = $state(true)
  let error = $state('')
  let query = $state('')

  function parseName(raw: string) {
    if (raw.startsWith('|')) return { raw, host: raw, port: 22, hashed: true }
    const m = /^\[(.+)\]:(\d+)$/.exec(raw)
    if (m) return { raw, host: m[1], port: +m[2], hashed: false }
    return { raw, host: raw, port: 22, hashed: false }
  }

  async function load() {
    loading = true
    error = ''
    try {
      const list = ((await api.KnownHosts()) ?? []) as unknown as {
        hosts: string | string[]
        keyType: string
        fingerprint: string
      }[]
      entries = list.map((k, i) => {
        const raw = Array.isArray(k.hosts) ? k.hosts : String(k.hosts ?? '').split(',')
        return {
          key: i + k.fingerprint,
          names: raw
            .map((s) => s.trim())
            .filter(Boolean)
            .map(parseName),
          keyType: k.keyType,
          fingerprint: k.fingerprint,
        }
      })
    } catch (e) {
      error = errText(e)
    } finally {
      loading = false
    }
  }
  onMount(load)

  const label = (n: Entry['names'][number]) =>
    n.hashed ? 'hashed entry' : n.port === 22 ? n.host : `${n.host}:${n.port}`

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    if (!q) return entries
    return entries.filter(
      (e) =>
        e.fingerprint.toLowerCase().includes(q) ||
        e.keyType.toLowerCase().includes(q) ||
        e.names.some((n) => n.raw.toLowerCase().includes(q)),
    )
  })

  async function forget(e: Entry) {
    const target = e.names.find((n) => !n.hashed)
    if (!target) return
    const name = label(target)
    const ok = await confirmDialog(
      `Forget ${name}?`,
      "Sshivo will no longer remember this server's key. The next time you connect it will ask you to trust the key again.",
      'Forget',
      true,
    )
    if (!ok) return
    try {
      await api.ForgetKnownHost(target.host, target.port)
      toast(`Forgot ${name}`, 'ok')
    } catch (err) {
      toast(errText(err), 'error')
    }
    await load()
  }

  async function copy(text: string) {
    try {
      await api.ClipboardSet(text)
      toast('Fingerprint copied', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
  }
</script>

<div class="page">
  <h1>Known hosts</h1>
  <p class="sub">
    The first time you connect to a server Sshivo remembers its key (trust on first use). If the key ever changes you
    are warned before connecting, which protects you from impostor servers.
  </p>

  <div class="toolbar">
    <input
      class="input search"
      type="search"
      placeholder="Search hosts or fingerprints"
      aria-label="Search known hosts"
      bind:value={query}
    />
    <span class="grow"></span>
    <span class="muted">
      {shown.length}{shown.length !== entries.length ? ' of ' + entries.length : ''}
      {entries.length === 1 ? 'entry' : 'entries'}
    </span>
    <button class="btn" onclick={load} disabled={loading}>Refresh</button>
  </div>

  {#if error}
    <div class="err selectable" role="alert">{error}</div>
  {:else if loading && !entries.length}
    <div class="empty">Loading…</div>
  {:else if !entries.length}
    <div class="empty">
      <div style="font-size:1.1em;color:var(--secondary)">No known hosts yet</div>
      <p>Servers you trust will appear here after your first connection.</p>
    </div>
  {:else if !shown.length}
    <div class="empty">No entries match "{query}".</div>
  {:else}
    <div class="list">
      {#each shown as e (e.key)}
        {@const canForget = e.names.some((n) => !n.hashed)}
        <div class="item">
          <div class="grow info">
            <div class="names">
              {#each e.names as n}
                <span class="host" class:muted={n.hashed}>{label(n)}</span>
              {/each}
            </div>
            <div class="fp mono selectable" title={e.fingerprint}>{e.fingerprint}</div>
          </div>
          <span class="tag">{e.keyType.replace(/^ssh-/, '')}</span>
          <button class="btn sm ghost" onclick={() => copy(e.fingerprint)}>Copy</button>
          <button
            class="btn sm ghost danger"
            disabled={!canForget}
            title={canForget ? '' : 'This entry stores a hashed host name and cannot be removed from here'}
            onclick={() => forget(e)}
          >
            Forget
          </button>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .search {
    width: 280px;
    max-width: 100%;
  }
  .info {
    min-width: 0;
  }
  .names {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 12px;
    font-weight: 600;
  }
  .fp {
    font-size: 0.85em;
    color: var(--secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
