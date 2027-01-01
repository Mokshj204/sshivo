<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { api, errText } from '../api'
  import {
    app,
    confirmDialog,
    inputDialog,
    openHost,
    openLocal,
    openQuick,
    openSerial,
    openSftp,
    refresh,
    toast,
  } from '../store.svelte'
  import type { Group, Host, SerialConfig } from '../types'

  // Colour choices for groups (user data, stored as hex in the group record).
  const SWATCHES = ['#f7768e', '#ff9e64', '#e0af68', '#9ece6a', '#73daca', '#7dcfff', '#7aa2f7', '#bb9af7']

  let query = $state('')
  let tagFilter = $state('')
  let problemsOnly = $state(false)
  let busy = $state<Record<string, boolean>>({})
  let colorFor = $state('') // group id whose swatch row is open
  let dragOver = $state('') // group id (or '__none') being hovered by a dragged host
  let dragging = $state('')

  // collapsed sections persist between visits
  function loadCollapsed(): Record<string, boolean> {
    try {
      return JSON.parse(localStorage.getItem('sshivo.collapsed') || '{}') as Record<string, boolean>
    } catch {
      return {}
    }
  }
  let collapsed = $state<Record<string, boolean>>(loadCollapsed())
  function toggle(id: string) {
    collapsed[id] = !collapsed[id]
    try {
      localStorage.setItem('sshivo.collapsed', JSON.stringify($state.snapshot(collapsed)))
    } catch {}
  }

  // ---------- derived data ----------

  const filterActive = $derived(query.trim() !== '' || tagFilter !== '' || problemsOnly)
  const problemHosts = $derived(app.hosts.filter((h) => app.issues[h.id]?.length))
  const errorCount = $derived(problemHosts.filter((h) => app.issues[h.id].some((i) => i.level === 'error')).length)
  const fixable = $derived(
    app.hosts.filter((h) => h.source === 'sshconfig' && h.auth === 'key' && h.keyPath === '~/.ssh/identity').length,
  )
  const worst = (h: Host) =>
    app.issues[h.id]?.some((i) => i.level === 'error') ? 'error' : app.issues[h.id]?.length ? 'warn' : ''
  const issueText = (h: Host) => (app.issues[h.id] ?? []).map((i) => '• ' + i.msg).join('\n')

  async function repair() {
    await guard(async () => {
      const n = await api.RepairImportedHosts()
      await refresh()
      toast(n ? `Fixed ${n} imported host${n === 1 ? '' : 's'}` : 'Nothing to fix', n ? 'ok' : 'info')
    })
  }
  const allTags = $derived([...new Set(app.hosts.flatMap((h) => h.tags ?? []))].sort((a, b) => a.localeCompare(b)))
  const groupIds = $derived(new Set(app.groups.map((g) => g.id)))

  function matches(h: Host, q: string) {
    if (tagFilter && !(h.tags ?? []).includes(tagFilter)) return false
    if (problemsOnly && !app.issues[h.id]?.length) return false
    if (!q) return true
    const hay = [h.label, h.address, h.username, ...(h.tags ?? [])].join('\n').toLowerCase()
    return hay.includes(q)
  }

  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return app.hosts.filter((h) => matches(h, q)).sort((a, b) => a.label.localeCompare(b.label))
  })

  const favorites = $derived(filtered.filter((h) => h.favorite))

  const byGroup = $derived.by(() => {
    const m = new Map<string, Host[]>()
    for (const h of filtered) {
      const key = h.groupId && groupIds.has(h.groupId) ? h.groupId : ''
      const l = m.get(key)
      if (l) l.push(h)
      else m.set(key, [h])
    }
    return m
  })

  const sortedGroups = $derived([...app.groups].sort((a, b) => a.name.localeCompare(b.name)))
  const roots = $derived(sortedGroups.filter((g) => !g.parentId || g.parentId === g.id || !groupIds.has(g.parentId)))
  const childrenOf = (id: string) => sortedGroups.filter((g) => g.parentId === id && g.id !== id)

  function deepCount(g: Group, depth = 0): number {
    if (depth > 8) return 0
    return (byGroup.get(g.id)?.length ?? 0) + childrenOf(g.id).reduce((n, c) => n + deepCount(c, depth + 1), 0)
  }
  const visible = (g: Group) => !filterActive || deepCount(g) > 0
  const ungrouped = $derived(byGroup.get('') ?? [])

  // ---------- helpers ----------

  function rel(sec: number) {
    if (!sec) return 'never'
    const d = Date.now() / 1000 - sec
    if (d < 60) return 'just now'
    if (d < 3600) return Math.floor(d / 60) + ' min ago'
    if (d < 86400) return Math.floor(d / 3600) + ' h ago'
    if (d < 86400 * 30) return Math.floor(d / 86400) + ' d ago'
    return new Date(sec * 1000).toLocaleDateString()
  }

  function sub(h: Host) {
    if (h.kind === 'local') return 'Local shell' + (h.localShell ? ' · ' + h.localShell : '')
    if (h.kind === 'serial') return h.serial?.port ? `Serial · ${h.serial.port} @ ${h.serial.baud}` : 'Serial port'
    return `${h.username ? h.username + '@' : ''}${h.address}${h.port && h.port !== 22 ? ':' + h.port : ''}`
  }

  function blankHost(groupId = ''): Host {
    return {
      id: '',
      label: '',
      kind: 'ssh',
      address: '',
      port: 22,
      username: '',
      auth: 'auto',
      keyId: '',
      keyPath: '',
      jumpHostId: '',
      groupId,
      tags: [],
      color: '',
      notes: '',
      favorite: false,
      agentForward: false,
      keepAlive: 0,
      startupCommand: '',
      env: {},
      localShell: '',
      serial: null,
      forwards: [],
      source: '',
      created: 0,
      lastUsed: 0,
    }
  }

  function newHost(groupId = '') {
    app.editHost = blankHost(groupId)
  }

  const onNewHost = () => newHost()
  onMount(() => window.addEventListener('new-host', onNewHost))
  onDestroy(() => window.removeEventListener('new-host', onNewHost))

  async function guard(fn: () => Promise<void>) {
    try {
      await fn()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ---------- host actions ----------

  const edit = (h: Host) => (app.editHost = $state.snapshot(h) as Host)

  const duplicate = (h: Host) =>
    guard(async () => {
      await api.DuplicateHost(h.id)
      await refresh()
      toast('Duplicated ' + h.label, 'ok')
    })

  async function remove(h: Host) {
    if (!(await confirmDialog('Delete host?', `"${h.label}" and its saved password will be removed.`, 'Delete', true)))
      return
    await guard(async () => {
      await api.DeleteHost(h.id)
      await refresh()
    })
  }

  const toggleFav = (h: Host) =>
    guard(async () => {
      await api.SaveHost({ ...$state.snapshot(h), favorite: !h.favorite })
      await refresh()
    })

  async function test(h: Host) {
    busy[h.id] = true
    try {
      const r = await api.TestHost(h.id)
      toast(r ? `${h.label}: ${r}` : `${h.label}: connection OK`, 'ok')
    } catch (e) {
      toast(`${h.label}: ${errText(e)}`, 'error')
    } finally {
      busy[h.id] = false
    }
  }

  function rowKey(e: KeyboardEvent, h: Host) {
    if (e.target !== e.currentTarget) return
    if (e.key === 'Enter') openHost(h)
    else if (e.key === 'Delete') void remove(h)
  }

  // ---------- toolbar ----------

  let moreOpen = $state(false)

  // One box does both jobs: typing filters the list, Enter connects.
  //  - "user@host[:port]" that is not the name of a saved host → quick connect
  //  - exactly one host matches → open that host
  //  - nothing matches → quick connect to whatever was typed (e.g. a bare IP)
  function submitSearch() {
    const t = query.trim()
    if (!t) return
    const looksLikeTarget = /^[^\s@]+@[^\s@]+/.test(t) || /^ssh\s+\S/i.test(t)
    const exact = filtered.find(
      (h) => h.label.toLowerCase() === t.toLowerCase() || h.address.toLowerCase() === t.toLowerCase(),
    )
    if (exact) return openHost(exact)
    if (looksLikeTarget || filtered.length === 0) {
      openQuick(t)
      query = ''
    } else if (filtered.length === 1) {
      openHost(filtered[0])
    } else {
      toast(`${filtered.length} hosts match. Narrow it down, or type user@host to connect directly.`, 'info')
    }
  }

  const connectHint = $derived.by(() => {
    const t = query.trim()
    if (!t) return ''
    if (/^[^\s@]+@[^\s@]+/.test(t)) return `Enter: connect to ${t}`
    if (filtered.length === 1) return `Enter: open ${filtered[0].label || filtered[0].address}`
    if (filtered.length === 0) return `Enter: connect to ${t}`
    return `${filtered.length} matches`
  })

  async function importConfig() {
    await guard(async () => {
      const path = await api.PickSSHConfig()
      if (!path) return
      const n = await api.ImportSSHConfig(path)
      await refresh()
      toast(n ? `Imported ${n} host${n === 1 ? '' : 's'}` : 'No new hosts found in that file', n ? 'ok' : 'info')
    })
  }

  async function newGroup(parentId = '') {
    const name = await inputDialog(parentId ? 'New subgroup' : 'New group', '', 'Group name')
    if (!name?.trim()) return
    await guard(async () => {
      await api.SaveGroup({ id: '', name: name.trim(), parentId, color: '' })
      if (parentId) collapsed[parentId] = false
      await refresh()
    })
  }

  async function renameGroup(g: Group) {
    const name = await inputDialog('Rename group', g.name, 'Group name')
    if (!name?.trim() || name.trim() === g.name) return
    await guard(async () => {
      await api.SaveGroup({ ...$state.snapshot(g), name: name.trim() })
      await refresh()
    })
  }

  async function deleteGroup(g: Group) {
    if (
      !(await confirmDialog(
        'Delete group?',
        `"${g.name}" will be removed. Its hosts and subgroups move up one level.`,
        'Delete',
        true,
      ))
    )
      return
    await guard(async () => {
      await api.DeleteGroup(g.id)
      await refresh()
    })
  }

  async function setGroupColor(g: Group, color: string) {
    colorFor = ''
    await guard(async () => {
      await api.SaveGroup({ ...$state.snapshot(g), color })
      await refresh()
    })
  }

  // ---------- drag & drop (host -> group header) ----------

  function dragStart(e: DragEvent, h: Host) {
    dragging = h.id
    e.dataTransfer?.setData('text/plain', h.id)
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
  }
  function dragEnd() {
    dragging = ''
    dragOver = ''
  }
  function dragOverHdr(e: DragEvent, key: string) {
    if (!dragging) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    dragOver = key
  }
  async function dropOn(e: DragEvent, groupId: string) {
    e.preventDefault()
    const id = dragging || e.dataTransfer?.getData('text/plain') || ''
    dragEnd()
    const h = app.hosts.find((x) => x.id === id)
    if (!h || (h.groupId || '') === groupId) return
    await guard(async () => {
      await api.SaveHost({ ...$state.snapshot(h), groupId })
      await refresh()
    })
  }

  // ---------- serial modal ----------

  let serialOpen = $state(false)
  let ports = $state<string[]>([])
  let serialCfg = $state<SerialConfig>({ port: '', baud: 115200, dataBits: 8, stopBits: '1', parity: 'none' })
  const BAUDS = [1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200, 230400, 460800, 921600]

  async function openSerialModal() {
    serialOpen = true
    await loadPorts()
  }
  async function loadPorts() {
    try {
      ports = (await api.ListSerialPorts()) ?? []
      if (!serialCfg.port && ports.length) serialCfg.port = ports[0]
    } catch (e) {
      ports = []
      toast(errText(e), 'error')
    }
  }
  function connectSerial() {
    if (!serialCfg.port.trim()) return toast('Choose a serial port', 'error')
    openSerial({ ...$state.snapshot(serialCfg), port: serialCfg.port.trim() })
    serialOpen = false
  }
  function serialKey(e: KeyboardEvent) {
    if (e.key === 'Escape') serialOpen = false
    else if (e.key === 'Enter' && (e.target as HTMLElement).tagName !== 'SELECT') connectSerial()
  }
  function focusFirst(node: HTMLElement) {
    setTimeout(() => node.querySelector<HTMLElement>('input,select')?.focus(), 30)
  }
</script>

{#snippet hostRow(h: Host, indent: number)}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    class="item host"
    class:dragging={dragging === h.id}
    style:padding-left="{14 + indent * 18}px"
    role="button"
    tabindex="0"
    draggable="true"
    ondragstart={(e) => dragStart(e, h)}
    ondragend={dragEnd}
    ondblclick={(e) => {
      if (!(e.target as HTMLElement).closest('button, a, input, select')) openHost(h)
    }}
    onkeydown={(e) => rowKey(e, h)}
    aria-label="Host {h.label}. Press Enter to connect."
  >
    <span class="dot" style:background={h.color || undefined}></span>
    <div class="grow">
      <div class="name">
        {h.label}{#if worst(h)}<span class="flag {worst(h)}" title={issueText(h)} aria-label="Problems: {issueText(h)}">
            {worst(h) === 'error' ? '✕' : '!'}
          </span>{/if}
      </div>
      <div class="sub muted mono">{sub(h)}</div>
      {#if app.issues[h.id]?.length}<div class="why {worst(h)}">
          {app.issues[h.id][0].msg}{app.issues[h.id].length > 1 ? ` (+${app.issues[h.id].length - 1} more)` : ''}
        </div>{/if}
    </div>
    <div class="tags">
      {#each h.tags ?? [] as t}
        <button
          class="tag chip"
          class:on={tagFilter === t}
          onclick={() => (tagFilter = tagFilter === t ? '' : t)}
          title="Filter by tag"
        >
          {t}
        </button>
      {/each}
    </div>
    <span class="last muted" title="Last used">{rel(h.lastUsed)}</span>
    <div class="actions">
      <button class="btn sm primary" onclick={() => openHost(h)}>Connect</button>
      {#if h.kind === 'ssh'}
        <button class="btn sm" onclick={() => openSftp(h)} title="Browse files (SFTP)">Files</button>
      {/if}
      <button class="btn sm ghost" onclick={() => edit(h)} title="Edit host">Edit</button>
      <button class="btn sm ghost" onclick={() => duplicate(h)} title="Duplicate host">Copy</button>
      {#if h.kind === 'ssh'}
        <button class="btn sm ghost" disabled={busy[h.id]} onclick={() => test(h)} title="Test the connection">
          {busy[h.id] ? 'Testing…' : 'Test'}
        </button>
      {/if}
      <button class="btn sm ghost danger" onclick={() => remove(h)} title="Delete host" aria-label="Delete {h.label}">
        Delete
      </button>
    </div>
    <button
      class="btn sm icon ghost star"
      class:on={h.favorite}
      onclick={() => toggleFav(h)}
      title={h.favorite ? 'Remove from favorites' : 'Add to favorites'}
      aria-label={h.favorite ? 'Remove from favorites' : 'Add to favorites'}
      aria-pressed={h.favorite}
    >
      {h.favorite ? '★' : '☆'}
    </button>
  </div>
{/snippet}

{#snippet groupSection(g: Group, depth: number)}
  {#if visible(g)}
    {@const hosts = byGroup.get(g.id) ?? []}
    {@const kids = childrenOf(g.id)}
    <section class="group" style:margin-left="{depth * 18}px">
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class="ghead"
        class:over={dragOver === g.id}
        ondragover={(e) => dragOverHdr(e, g.id)}
        ondragleave={() => (dragOver = '')}
        ondrop={(e) => dropOn(e, g.id)}
      >
        <button
          class="caret"
          onclick={() => toggle(g.id)}
          aria-expanded={!collapsed[g.id]}
          aria-label="Toggle group {g.name}"
        >
          {collapsed[g.id] ? '▸' : '▾'}
        </button>
        <span class="gdot" style:background={g.color || undefined}></span>
        <button class="gname" onclick={() => toggle(g.id)}>{g.name}</button>
        <span class="muted count">{deepCount(g)}</span>
        <span class="spacer"></span>
        <div class="gactions">
          <button class="btn sm ghost" onclick={() => newHost(g.id)} title="Add a host to this group">+ Host</button>
          <button class="btn sm ghost" onclick={() => newGroup(g.id)} title="Add a subgroup">+ Subgroup</button>
          <button class="btn sm ghost" onclick={() => (colorFor = colorFor === g.id ? '' : g.id)} title="Group colour">
            Colour
          </button>
          <button class="btn sm ghost" onclick={() => renameGroup(g)}>Rename</button>
          <button class="btn sm ghost danger" onclick={() => deleteGroup(g)}>Delete</button>
        </div>
      </div>
      {#if colorFor === g.id}
        <div class="swatches" role="group" aria-label="Group colour">
          {#each SWATCHES as c}
            <button
              class="sw"
              class:sel={g.color === c}
              style:background={c}
              onclick={() => setGroupColor(g, c)}
              aria-label="Colour {c}"
            ></button>
          {/each}
          <button class="btn sm" onclick={() => setGroupColor(g, '')}>None</button>
        </div>
      {/if}
      {#if !collapsed[g.id] || filterActive}
        {#if hosts.length}
          <div class="list">
            {#each hosts as h (h.id)}{@render hostRow(h, 0)}{/each}
          </div>
        {:else if !kids.length && !filterActive}
          <div class="muted hint-empty">Empty group. Drag hosts here or use "+ Host".</div>
        {/if}
        {#each kids as k (k.id)}{@render groupSection(k, depth + 1)}{/each}
      {/if}
    </section>
  {/if}
{/snippet}

<svelte:window
  onclick={() => (moreOpen = false)}
  onkeydown={(e: KeyboardEvent) => e.key === 'Escape' && (moreOpen = false)}
/>

<div class="page">
  <header class="phead">
    <div>
      <h1>Hosts</h1>
      <p class="sub">
        {app.hosts.length} saved connection{app.hosts.length === 1 ? '' : 's'} · double-click a host to connect
      </p>
    </div>
    <div class="pactions">
      <button class="btn" onclick={() => openLocal(app.settings.defaultShell)}>Local terminal</button>
      <button class="btn" onclick={openSerialModal}>Serial port…</button>
      <button class="btn primary" onclick={() => newHost()}>+ New host</button>
      <div class="morewrap">
        <button
          class="btn icon"
          aria-label="More actions"
          aria-haspopup="menu"
          aria-expanded={moreOpen}
          onclick={(e) => {
            e.stopPropagation()
            moreOpen = !moreOpen
          }}
        >
          <svg viewBox="0 0 24 24" width="16" height="16" fill="currentColor" aria-hidden="true">
            <circle cx="5" cy="12" r="1.7" /><circle cx="12" cy="12" r="1.7" /><circle cx="19" cy="12" r="1.7" />
          </svg>
        </button>
        {#if moreOpen}
          <div class="moremenu" role="menu">
            <button
              role="menuitem"
              onclick={() => {
                moreOpen = false
                void newGroup()
              }}
            >
              New group
            </button>
            <button
              role="menuitem"
              onclick={() => {
                moreOpen = false
                void importConfig()
              }}
            >
              Import ssh config…
            </button>
            <button
              role="menuitem"
              onclick={() => {
                moreOpen = false
                app.section = 'cloud'
              }}
            >
              Import from cloud…
            </button>
          </div>
        {/if}
      </div>
    </div>
  </header>

  <div class="bar">
    <div class="field-icon grow">
      <svg
        viewBox="0 0 24 24"
        width="16"
        height="16"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <circle cx="11" cy="11" r="6.5" /><path d="m20 20-4-4" />
      </svg>
      <input
        class="input"
        placeholder="Search hosts, or type user@host:port (or a full ssh command) and press Enter to connect"
        aria-label="Search hosts or quick connect"
        bind:value={query}
        onkeydown={(e) => {
          if (e.key === 'Enter') submitSearch()
          else if (e.key === 'Escape') query = ''
        }}
      />
      {#if connectHint}<span class="hint">{connectHint}</span>{/if}
    </div>
  </div>

  {#if !app.vault.exists && app.hosts.length}
    <div class="problems" role="note">
      <span>Your hosts are saved without encryption. Create a vault to protect them with a master password.</span>
      <button class="btn sm primary" onclick={() => (app.vaultModal = true)}>Create vault</button>
    </div>
  {/if}

  {#if problemHosts.length}
    <div class="problems" role="status">
      <span>
        <b>{problemHosts.length}</b> host{problemHosts.length === 1 ? '' : 's'} with problems{errorCount
          ? `, ${errorCount} that cannot connect as saved`
          : ''}. Static checks only: nothing was contacted.
      </span>
      <button class="btn sm" class:primary={!problemsOnly} onclick={() => (problemsOnly = !problemsOnly)}>
        {problemsOnly ? 'Show all hosts' : 'Show only these'}
      </button>
      {#if fixable}<button
          class="btn sm primary"
          onclick={repair}
          title="Imported hosts were given a key file that does not exist. Switch them back to automatic sign-in."
        >
          Fix {fixable} imported
        </button>{/if}
    </div>
  {/if}

  {#if tagFilter || allTags.length}
    <div class="tagrow">
      {#if tagFilter}
        <button class="tag chip on" onclick={() => (tagFilter = '')} title="Clear tag filter">{tagFilter} ✕</button>
      {/if}
      {#each allTags.filter((t) => t !== tagFilter) as t}
        <button class="tag chip" onclick={() => (tagFilter = t)} title="Filter by tag">{t}</button>
      {/each}
    </div>
  {/if}

  {#if !app.hosts.length && !app.groups.length}
    <div class="welcome">
      <svg
        viewBox="0 0 64 64"
        width="56"
        height="56"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <rect x="8" y="12" width="48" height="16" rx="4" /><rect x="8" y="36" width="48" height="16" rx="4" />
        <circle cx="17" cy="20" r="1.6" fill="currentColor" /><circle cx="17" cy="44" r="1.6" fill="currentColor" />
        <path d="M28 20h18M28 44h18" />
      </svg>
      <h2>Add your first server</h2>
      <p>
        Save a host to connect in one click, or type <span class="mono">user@host</span> in the box above and press Enter.
      </p>
      <div class="steps">
        <button class="step" onclick={() => newHost()}>
          <b>New host</b><span>Label, address, user and a key or password</span>
        </button>
        <button class="step" onclick={importConfig}>
          <b>Import ssh config</b><span>Bring hosts over from <span class="mono">~/.ssh/config</span></span>
        </button>
        <button class="step" onclick={() => (app.section = 'cloud')}>
          <b>Import from cloud</b><span>DigitalOcean, AWS or Azure instances</span>
        </button>
      </div>
    </div>
  {:else if filterActive && !filtered.length}
    <div class="empty">No hosts match your search.</div>
  {:else}
    {#if favorites.length}
      <section class="group">
        <div class="ghead">
          <button
            class="caret"
            onclick={() => toggle('__fav')}
            aria-expanded={!collapsed['__fav']}
            aria-label="Toggle favorites"
          >
            {collapsed['__fav'] ? '▸' : '▾'}
          </button>
          <span class="gname static">★ Favorites</span>
          <span class="muted count">{favorites.length}</span>
        </div>
        {#if !collapsed['__fav']}
          <div class="list">
            {#each favorites as h (h.id)}{@render hostRow(h, 0)}{/each}
          </div>
        {/if}
      </section>
    {/if}

    {#each roots as g (g.id)}{@render groupSection(g, 0)}{/each}

    {#if ungrouped.length || (app.groups.length && !filterActive)}
      <section class="group">
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div
          class="ghead"
          class:over={dragOver === '__none'}
          ondragover={(e) => dragOverHdr(e, '__none')}
          ondragleave={() => (dragOver = '')}
          ondrop={(e) => dropOn(e, '')}
        >
          <button
            class="caret"
            onclick={() => toggle('__none')}
            aria-expanded={!collapsed['__none']}
            aria-label="Toggle ungrouped"
          >
            {collapsed['__none'] ? '▸' : '▾'}
          </button>
          <button class="gname" onclick={() => toggle('__none')}>
            {app.groups.length ? 'Ungrouped' : 'All hosts'}
          </button>
          <span class="muted count">{ungrouped.length}</span>
          <button
            class="btn sm ghost newgroup"
            onclick={() => newGroup()}
            title="Create a group, then drag hosts onto it"
          >
            + New group
          </button>
        </div>
        {#if !app.groups.length && !filterActive}
          <div class="muted hint-empty">
            Want folders? Create a group, then drag hosts onto it, or pick a group in a host's Edit form.
          </div>
        {/if}
        {#if !collapsed['__none'] || filterActive}
          {#if ungrouped.length}
            <div class="list">
              {#each ungrouped as h (h.id)}{@render hostRow(h, 0)}{/each}
            </div>
          {:else}
            <div class="muted hint-empty">Drop a host here to remove it from its group.</div>
          {/if}
        {/if}
      </section>
    {/if}
  {/if}
</div>

{#if serialOpen}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={serialKey}>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Serial port" use:focusFirst>
      <header>Open serial port</header>
      <div class="body">
        <div class="field">
          <label for="sp-port">Port</label>
          <div class="row">
            <input
              id="sp-port"
              class="input grow"
              list="sp-ports"
              bind:value={serialCfg.port}
              placeholder={app.platform === 'windows' ? 'COM3' : '/dev/ttyUSB0'}
            />
            <datalist id="sp-ports">
              {#each ports as p}<option value={p}></option>{/each}
            </datalist>
            <button class="btn" onclick={loadPorts} title="Rescan ports">Rescan</button>
          </div>
          {#if !ports.length}<span class="hint">No serial ports detected. You can still type one in.</span>{/if}
        </div>
        <div class="row">
          <div class="field grow">
            <label for="sp-baud">Baud rate</label>
            <select id="sp-baud" class="input" bind:value={serialCfg.baud}>
              {#each BAUDS as b}<option value={b}>{b}</option>{/each}
            </select>
          </div>
          <div class="field grow">
            <label for="sp-data">Data bits</label>
            <select id="sp-data" class="input" bind:value={serialCfg.dataBits}>
              {#each [5, 6, 7, 8] as b}<option value={b}>{b}</option>{/each}
            </select>
          </div>
          <div class="field grow">
            <label for="sp-stop">Stop bits</label>
            <select id="sp-stop" class="input" bind:value={serialCfg.stopBits}>
              {#each ['1', '1.5', '2'] as b}<option value={b}>{b}</option>{/each}
            </select>
          </div>
          <div class="field grow">
            <label for="sp-par">Parity</label>
            <select id="sp-par" class="input" bind:value={serialCfg.parity}>
              {#each ['none', 'odd', 'even', 'mark', 'space'] as b}<option value={b}>{b}</option>{/each}
            </select>
          </div>
        </div>
      </div>
      <footer>
        <button class="btn" onclick={() => (serialOpen = false)}>Cancel</button>
        <button class="btn primary" onclick={connectSerial}>Open</button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .phead {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    margin-bottom: 18px;
    flex-wrap: wrap;
  }
  .phead h1 {
    font-size: 1.5em;
    font-weight: 600;
    margin: 0 0 3px;
  }
  .phead .sub {
    color: var(--secondary);
    margin: 0;
    font-size: 0.92em;
  }
  .pactions {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .bar {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-bottom: 12px;
    flex-wrap: wrap;
  }
  .field-icon {
    position: relative;
    display: flex;
    align-items: center;
    min-width: 200px;
  }
  .field-icon.grow {
    flex: 1 1 100%;
  }
  .field-icon svg {
    position: absolute;
    left: 12px;
    color: var(--dim);
    pointer-events: none;
  }
  .field-icon .input {
    width: 100%;
    padding: 8px 12px 8px 36px;
    font-size: 1em;
  }
  .field-icon .hint {
    position: absolute;
    right: 12px;
    font-size: 0.82em;
    color: var(--dim);
    pointer-events: none;
    max-width: 45%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .morewrap {
    position: relative;
  }
  .moremenu {
    position: absolute;
    right: 0;
    top: calc(100% + 6px);
    min-width: 190px;
    background: var(--surface);
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    box-shadow: 0 8px 28px var(--shadow);
    padding: 4px;
    z-index: 50;
  }
  .moremenu button {
    display: block;
    width: 100%;
    text-align: left;
    background: none;
    border: 0;
    padding: 7px 12px;
    border-radius: 4px;
    cursor: pointer;
    color: var(--text);
    font: inherit;
  }
  .moremenu button:hover {
    background: var(--surface-hover);
  }
  .problems {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    padding: 9px 12px;
    margin-bottom: 12px;
    border-radius: 8px;
    background: var(--surface);
    border: 1px solid var(--outline);
  }
  .problems span {
    flex: 1;
    min-width: 220px;
  }
  .flag {
    display: inline-grid;
    place-items: center;
    width: 16px;
    height: 16px;
    margin-left: 8px;
    border-radius: 50%;
    font-size: 11px;
    font-weight: 800;
    vertical-align: 1px;
    color: var(--on-accent);
  }
  .flag.error {
    background: var(--danger);
  }
  .flag.warn {
    background: var(--warning);
  }
  .why {
    font-size: 0.85em;
    margin-top: 2px;
  }
  .why.error {
    color: var(--danger);
  }
  .why.warn {
    color: var(--warning);
  }
  .tagrow {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    margin-bottom: 14px;
  }
  .welcome {
    max-width: 640px;
    margin: 48px auto 0;
    text-align: center;
    color: var(--secondary);
  }
  .welcome svg {
    color: var(--dim);
    margin-bottom: 6px;
  }
  .welcome h2 {
    margin: 6px 0 4px;
    font-size: 1.25em;
    font-weight: 600;
    color: var(--text);
  }
  .welcome p {
    margin: 0 0 22px;
  }
  .steps {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
    gap: 10px;
    text-align: left;
  }
  .step {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 14px;
    background: var(--surface);
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    color: var(--secondary);
    font: inherit;
    cursor: pointer;
  }
  .step b {
    color: var(--text);
    font-weight: 600;
  }
  .step span {
    font-size: 0.88em;
  }
  .step:hover {
    background: var(--surface-hover);
    border-color: var(--dim);
  }
  .chip {
    border: 0;
    cursor: pointer;
    font: inherit;
    font-size: 0.85em;
  }
  .chip:hover {
    background: var(--surface-hover);
    color: var(--text);
  }
  .chip.on {
    background: var(--accent);
    color: var(--on-accent);
  }

  .group {
    margin-bottom: 14px;
  }
  .ghead {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 3px 6px;
    margin-bottom: 4px;
    border-radius: var(--radius-sm);
    border: 1px dashed transparent;
  }
  .ghead.over {
    border-color: var(--accent);
    background: var(--surface-hover);
  }
  .caret {
    background: none;
    border: 0;
    color: var(--secondary);
    cursor: pointer;
    width: 18px;
    padding: 0;
  }
  .gname {
    background: none;
    border: 0;
    padding: 0;
    font-weight: 600;
    cursor: pointer;
    color: var(--text);
  }
  .gname.static {
    cursor: default;
  }
  .gdot {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    background: var(--outline);
    flex: none;
  }
  .count {
    font-size: 0.85em;
  }
  .gactions {
    display: flex;
    gap: 2px;
    opacity: 0;
    transition: opacity 0.12s;
  }
  .ghead:hover .gactions,
  .ghead:focus-within .gactions {
    opacity: 1;
  }
  .swatches {
    display: flex;
    gap: 6px;
    align-items: center;
    padding: 4px 8px 8px 26px;
  }
  .sw {
    width: 20px;
    height: 20px;
    border-radius: 50%;
    border: 2px solid var(--outline);
    cursor: pointer;
    padding: 0;
  }
  .sw.sel,
  .sw:hover {
    border-color: var(--text);
  }
  .newgroup {
    margin-left: auto;
  }
  .hint-empty {
    padding: 6px 28px;
    font-size: 0.9em;
  }

  .host {
    cursor: default;
    outline: none;
  }
  .host:focus-visible {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .host.dragging {
    opacity: 0.45;
  }
  .host .dot {
    flex: none;
    width: 10px;
    height: 10px;
  }
  .name {
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sub {
    font-size: 0.88em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .tags {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
    justify-content: flex-end;
    max-width: 220px;
  }
  .last {
    width: 76px;
    text-align: right;
    font-size: 0.85em;
    flex: none;
  }
  .actions {
    display: flex;
    gap: 2px;
    opacity: 0;
    transition: opacity 0.12s;
    flex: none;
  }
  .host:hover .actions,
  .host:focus-within .actions {
    opacity: 1;
  }
  .star {
    color: var(--dim);
  }
  .star.on {
    color: var(--warning);
  }
</style>
