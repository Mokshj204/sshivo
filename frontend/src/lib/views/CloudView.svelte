<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errText } from '../api'
  import { app, refresh, toast } from '../store.svelte'
  import type { CloudInstance } from '../types'

  type Provider = 'digitalocean' | 'aws' | 'azure'
  interface Field {
    key: string
    label: string
    secret?: boolean
    placeholder?: string
    optional?: boolean
    hint?: string
  }

  const PROVIDERS: { id: Provider; name: string; blurb: string; fields: Field[] }[] = [
    {
      id: 'digitalocean',
      name: 'DigitalOcean',
      blurb: 'Uses a personal access token with read access.',
      fields: [{ key: 'token', label: 'API token', secret: true, placeholder: 'dop_v1_…' }],
    },
    {
      id: 'aws',
      name: 'AWS',
      blurb: 'Lists EC2 instances in one region using an access key.',
      fields: [
        { key: 'accessKey', label: 'Access key ID', placeholder: 'AKIA…' },
        { key: 'secretKey', label: 'Secret access key', secret: true },
        {
          key: 'sessionToken',
          label: 'Session token',
          secret: true,
          optional: true,
          hint: 'Only for temporary credentials.',
        },
        { key: 'region', label: 'Region', placeholder: 'us-east-1' },
      ],
    },
    {
      id: 'azure',
      name: 'Azure',
      blurb: 'Lists virtual machines using a service principal.',
      fields: [
        { key: 'tenant', label: 'Tenant ID' },
        { key: 'clientId', label: 'Client (application) ID' },
        { key: 'clientSecret', label: 'Client secret', secret: true },
        { key: 'subscription', label: 'Subscription ID' },
      ],
    },
  ]

  let provider = $state<Provider>('digitalocean')
  const cur = $derived(PROVIDERS.find((p) => p.id === provider) ?? PROVIDERS[0])

  let creds = $state<Record<Provider, Record<string, string>>>({
    digitalocean: {},
    aws: { region: 'us-east-1' },
    azure: {},
  })
  let saveCreds = $state(false)
  let loading = $state(false)
  let error = $state('')
  let fetched = $state<CloudInstance[] | null>(null)
  let fetchedFor = $state<Provider | ''>('')
  let picked = $state<Record<string, true>>({})
  let username = $state('root')
  let groupId = $state('')
  let importing = $state(false)
  let query = $state('')

  const vaultOk = $derived(app.vault.exists && app.vault.unlocked)

  // Prefill saved credentials whenever the provider (or the vault state) changes.
  let loadTok = 0
  $effect(() => {
    const p = provider
    const unlocked = vaultOk
    void untrack(() => prefill(p, unlocked))
  })

  async function prefill(p: Provider, unlocked: boolean) {
    const tok = ++loadTok
    if (!unlocked) return
    try {
      const saved = (await api.CloudCredentials(p)) ?? {}
      if (tok !== loadTok) return
      if (Object.keys(saved).length) {
        creds[p] = { ...creds[p], ...saved }
        saveCreds = true
      }
    } catch {
      /* nothing saved, or the vault locked again: leave the form as is */
    }
  }

  function switchProvider(p: Provider) {
    if (p === provider) return
    provider = p
    error = ''
  }

  const filled = $derived(cur.fields.every((f) => f.optional || (creds[provider][f.key] ?? '').trim()))

  async function fetchServers() {
    if (loading || !filled) return
    loading = true
    error = ''
    const p = provider
    const clean: Record<string, string> = {}
    for (const f of cur.fields) clean[f.key] = (creds[p][f.key] ?? '').trim()
    try {
      const list = (await api.ListCloud(p, clean, saveCreds && vaultOk)) ?? []
      fetched = list
      fetchedFor = p
      picked = {}
      query = ''
      if (!list.length) toast('No servers found for these credentials.', 'info')
    } catch (e) {
      error = errText(e)
    } finally {
      loading = false
    }
  }

  const rows = $derived.by(() => {
    if (!fetched || fetchedFor !== provider) return []
    const q = query.trim().toLowerCase()
    if (!q) return fetched
    return fetched.filter((i) =>
      [
        i.name,
        i.address,
        i.private,
        i.region,
        i.state,
        ...Object.entries(i.tags ?? {}).map(([k, v]) => (v ? `${k}:${v}` : k)),
      ].some((s) => (s ?? '').toLowerCase().includes(q)),
    )
  })
  const rkey = (i: CloudInstance) => i.provider + '|' + i.id
  const nPicked = $derived(Object.keys(picked).length)
  const allOn = $derived(rows.length > 0 && rows.every((i) => picked[rkey(i)]))
  const someOn = $derived(rows.some((i) => picked[rkey(i)]) && !allOn)

  function toggleAll(on: boolean) {
    const next = { ...picked }
    for (const i of rows) {
      if (on) next[rkey(i)] = true
      else delete next[rkey(i)]
    }
    picked = next
  }
  function toggleOne(i: CloudInstance, on: boolean) {
    const next = { ...picked }
    if (on) next[rkey(i)] = true
    else delete next[rkey(i)]
    picked = next
  }

  const tagText = (i: CloudInstance) => Object.entries(i.tags ?? {}).map(([k, v]) => (v ? `${k}:${v}` : k))

  const importable = $derived((fetched ?? []).filter((i) => picked[rkey(i)] && i.address))
  const missingAddr = $derived((fetched ?? []).filter((i) => picked[rkey(i)] && !i.address).length)

  async function doImport() {
    if (importing || !importable.length) return
    if (!username.trim()) return void (error = 'Enter the username to use for these hosts.')
    importing = true
    error = ''
    try {
      const n = await api.ImportCloud($state.snapshot(importable) as CloudInstance[], username.trim(), groupId)
      await refresh()
      picked = {}
      toast(
        n === 0
          ? 'Nothing new to import. These servers are already in your hosts.'
          : `Imported ${n} host${n === 1 ? '' : 's'}`,
        n ? 'ok' : 'info',
      )
    } catch (e) {
      error = errText(e)
    } finally {
      importing = false
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT') {
      e.preventDefault()
      void fetchServers()
    }
  }
</script>

<div class="page">
  <h1>Cloud import</h1>
  <p class="sub">
    Pull your servers from a cloud provider and add them to your hosts. Credentials are only used to list servers.
  </p>

  <div class="tabs-inline" role="tablist" aria-label="Provider">
    {#each PROVIDERS as p}
      <button
        role="tab"
        class:on={provider === p.id}
        aria-selected={provider === p.id}
        onclick={() => switchProvider(p.id)}
      >
        {p.name}
      </button>
    {/each}
  </div>

  <div class="card form" onkeydown={onKey} role="presentation">
    <p class="muted blurb">{cur.blurb}</p>
    {#each cur.fields as f (provider + f.key)}
      <div class="field">
        <label for="cl-{f.key}">
          {f.label}{#if f.optional}
            <span class="muted">(optional)</span>{/if}
        </label>
        <input
          id="cl-{f.key}"
          class="input mono"
          type={f.secret ? 'password' : 'text'}
          bind:value={creds[provider][f.key]}
          placeholder={f.placeholder ?? ''}
          autocomplete="off"
          spellcheck="false"
        />
        {#if f.hint}<span class="hint">{f.hint}</span>{/if}
      </div>
    {/each}

    <label class="check" class:dim={!vaultOk}>
      <input type="checkbox" bind:checked={saveCreds} disabled={!vaultOk} />
      Save credentials in vault
    </label>
    {#if !vaultOk}
      <div class="row hintrow">
        <span class="hint grow">
          {app.vault.exists ? 'The vault is locked.' : 'There is no vault yet.'} Unlock it to save credentials; otherwise
          they are used once and forgotten.
        </span>
        <button class="btn sm" onclick={() => (app.vaultModal = true)}>
          {app.vault.exists ? 'Unlock vault' : 'Create vault'}
        </button>
      </div>
    {/if}

    <div class="row" style="margin-top:6px">
      <button class="btn primary" disabled={loading || !filled} onclick={fetchServers}>
        {#if loading}<span class="spin" aria-hidden="true"></span> Fetching…{:else}Fetch servers{/if}
      </button>
      {#if !filled}<span class="hint">Fill in the required fields.</span>{/if}
    </div>
  </div>

  {#if error}<div class="err selectable errbox" role="alert">{error}</div>{/if}

  {#if fetched && fetchedFor === provider}
    <h2 class="sec">Servers <span class="muted count">{fetched.length}</span></h2>
    {#if !fetched.length}
      <div class="empty">No servers were found.</div>
    {:else}
      <div class="toolbar">
        <input
          class="input search"
          type="search"
          placeholder="Filter servers"
          aria-label="Filter servers"
          bind:value={query}
        />
        <span class="grow"></span>
        <span class="muted">{nPicked} selected</span>
      </div>

      <div class="tablewrap">
        <table>
          <thead>
            <tr>
              <th class="chk">
                <input
                  type="checkbox"
                  aria-label="Select all"
                  checked={allOn}
                  indeterminate={someOn}
                  onchange={(e) => toggleAll(e.currentTarget.checked)}
                />
              </th>
              <th>Name</th><th>Address</th><th>Private IP</th><th>Region</th><th>State</th><th>Tags</th>
            </tr>
          </thead>
          <tbody>
            {#each rows as i (rkey(i))}
              <tr class:sel={picked[rkey(i)]}>
                <td class="chk">
                  <input
                    type="checkbox"
                    aria-label="Select {i.name || i.id}"
                    checked={!!picked[rkey(i)]}
                    onchange={(e) => toggleOne(i, e.currentTarget.checked)}
                  />
                </td>
                <td class="strong">{i.name || i.id}</td>
                <td class="mono">{i.address || '-'}</td>
                <td class="mono muted">{i.private || ''}</td>
                <td>{i.region}</td>
                <td>
                  <span
                    class="dot"
                    class:ok={/^(active|running|poweredon)$/i.test(i.state)}
                    class:err={/^(error|failed)$/i.test(i.state)}
                    aria-hidden="true"
                  ></span>
                  {i.state}
                </td>
                <td>
                  {#each tagText(i).slice(0, 4) as t}<span class="tag">{t}</span>
                  {/each}{#if tagText(i).length > 4}<span class="muted">+{tagText(i).length - 4}</span>{/if}
                </td>
              </tr>
            {:else}
              <tr><td colspan="7" class="empty">No servers match "{query}".</td></tr>
            {/each}
          </tbody>
        </table>
      </div>

      <div class="card imp">
        <div class="row top">
          <div class="field">
            <label for="cl-user">Default username</label>
            <input
              id="cl-user"
              class="input mono"
              bind:value={username}
              autocomplete="off"
              spellcheck="false"
              style="width:180px"
            />
          </div>
          <div class="field">
            <label for="cl-group">Add to group</label>
            <select id="cl-group" class="input" bind:value={groupId} style="min-width:180px">
              <option value="">No group</option>
              {#each app.groups as g}<option value={g.id}>{g.name}</option>{/each}
            </select>
          </div>
          <span class="grow"></span>
          <button class="btn primary go" disabled={importing || !importable.length} onclick={doImport}>
            {importing ? 'Importing…' : `Import selected (${importable.length})`}
          </button>
        </div>
        <div class="hint">
          Hosts are added with SSH port 22 and automatic authentication. Servers already imported are skipped.
          {#if missingAddr}<span class="warn">
              {missingAddr} selected server{missingAddr === 1 ? ' has' : 's have'} no address and will be skipped.
            </span>{/if}
        </div>
      </div>
    {/if}
  {/if}
</div>

<style>
  .form {
    max-width: 560px;
  }
  .blurb {
    margin: 0 0 12px;
  }
  .check.dim {
    opacity: 0.7;
  }
  .hintrow {
    margin: -2px 0 8px;
    align-items: center;
  }
  .errbox {
    margin: 12px 0 0;
  }
  .sec {
    font-size: 1.1em;
    font-weight: 600;
    margin: 24px 0 10px;
  }
  .count {
    font-weight: 400;
    margin-left: 6px;
  }
  .search {
    width: 260px;
    max-width: 100%;
  }
  .tablewrap {
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    overflow: auto;
    max-height: 52vh;
    background: var(--surface);
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th {
    position: sticky;
    top: 0;
    text-align: left;
    font-weight: 500;
    font-size: 0.88em;
    color: var(--secondary);
    padding: 8px 12px;
    background: var(--panel);
    border-bottom: 1px solid var(--outline);
    white-space: nowrap;
  }
  td {
    padding: 7px 12px;
    border-bottom: 1px solid var(--outline);
  }
  tbody tr:last-child td {
    border-bottom: 0;
  }
  tbody tr:hover {
    background: var(--surface-hover);
  }
  tbody tr.sel {
    background: var(--surface-active);
  }
  .chk {
    width: 34px;
    padding-right: 0;
  }
  .strong {
    font-weight: 600;
  }
  .imp {
    margin-top: 14px;
  }
  .imp .field {
    margin-bottom: 6px;
  }
  .go {
    align-self: flex-end;
    margin-bottom: 6px;
  }
  .warn {
    color: var(--warning);
  }
  .spin {
    width: 12px;
    height: 12px;
    border: 2px solid currentColor;
    border-right-color: transparent;
    border-radius: 50%;
    display: inline-block;
    vertical-align: -2px;
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spin {
      animation-duration: 2s;
    }
  }
</style>
