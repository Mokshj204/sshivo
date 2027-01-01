<script lang="ts">
  import {
    app,
    openHost,
    openLocal,
    openQuick,
    openSftp,
    saveSettings,
    sendToTerminal,
    type Section,
  } from './store.svelte'

  interface Cmd {
    id: string
    label: string
    hint?: string
    run: () => void
  }

  let q = $state('')
  let idx = $state(0)
  let input: HTMLInputElement

  const go = (s: Section) => () => {
    app.section = s
    app.active = 'home'
  }

  const cmds = $derived.by<Cmd[]>(() => {
    const out: Cmd[] = []
    for (const h of app.hosts) {
      out.push({
        id: 'h' + h.id,
        label: h.label,
        hint: h.kind === 'ssh' ? `${h.username ? h.username + '@' : ''}${h.address}` : h.kind,
        run: () => openHost(h),
      })
    }
    for (const h of app.hosts.filter((x) => x.kind === 'ssh')) {
      out.push({ id: 'f' + h.id, label: 'Files: ' + h.label, hint: 'SFTP', run: () => openSftp(h) })
    }
    for (const s of app.snippets) {
      out.push({
        id: 's' + s.id,
        label: 'Snippet: ' + s.name,
        hint: s.command.split('\n')[0].slice(0, 50),
        run: () => sendToTerminal(s.command.replace(/\n/g, '\r') + '\r'),
      })
    }
    out.push(
      { id: 'local', label: 'New local terminal', hint: 'Ctrl+T', run: () => openLocal(app.settings.defaultShell) },
      {
        id: 'tabs',
        label: app.settings.tabLayout === 'vertical' ? 'Use horizontal tabs' : 'Use vertical tabs',
        run: () => saveSettings({ tabLayout: app.settings.tabLayout === 'vertical' ? 'horizontal' : 'vertical' }),
      },
      {
        id: 'new',
        label: 'New host',
        run: () => {
          app.active = 'home'
          app.section = 'hosts'
          app.editHost = {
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
            groupId: '',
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
        },
      },
      {
        id: 'vault',
        label: app.vault.unlocked ? 'Lock vault' : 'Unlock vault',
        run: () => {
          if (app.vault.unlocked)
            import('./api').then(({ api }) =>
              api.LockVault().then(() => ((app.vault.unlocked = false), (app.keys = []))),
            )
          else app.vaultModal = true
        },
      },
      { id: 'g-hosts', label: 'Go to Hosts', run: go('hosts') },
      { id: 'g-keys', label: 'Go to Keys', run: go('keys') },
      { id: 'g-snip', label: 'Go to Snippets', run: go('snippets') },
      { id: 'g-fwd', label: 'Go to Port forwarding', run: go('forwards') },
      { id: 'g-known', label: 'Go to Known hosts', run: go('known') },
      { id: 'g-cloud', label: 'Go to Cloud import', run: go('cloud') },
      { id: 'g-themes', label: 'Go to Themes & fonts', run: go('themes') },
      { id: 'g-set', label: 'Go to Settings', run: go('settings') },
    )
    return out
  })

  function score(label: string, query: string) {
    const l = label.toLowerCase()
    if (l.includes(query)) return 100 - l.indexOf(query)
    let i = 0
    for (const c of l) if (c === query[i]) i++
    return i === query.length ? 10 : -1
  }

  const results = $derived.by(() => {
    const query = q.trim().toLowerCase()
    if (!query) return cmds.slice(0, 40)
    // "user@host" quick connect shows up first when the text looks like an address
    const list = cmds
      .map((c) => ({ c, s: Math.max(score(c.label, query), c.hint ? score(c.hint, query) - 5 : -1) }))
      .filter((x) => x.s >= 0)
      .sort((a, b) => b.s - a.s)
      .map((x) => x.c)
    if (/^[\w.-]+@[\w.-]+(:\d+)?$/.test(query) || /^[\w-]+(\.[\w-]+)+(:\d+)?$/.test(query)) {
      list.unshift({
        id: 'quick',
        label: 'Connect to ' + q.trim(),
        hint: 'quick connect',
        run: () => openQuick(q.trim()),
      })
    }
    return list.slice(0, 40)
  })

  $effect(() => {
    q
    idx = 0
  })

  $effect(() => {
    if (app.palette) setTimeout(() => input?.focus(), 20)
    else q = ''
  })

  function close() {
    app.palette = false
  }

  function run(c?: Cmd) {
    if (!c) return
    close()
    c.run()
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') close()
    else if (e.key === 'ArrowDown') (e.preventDefault(), (idx = Math.min(results.length - 1, idx + 1)))
    else if (e.key === 'ArrowUp') (e.preventDefault(), (idx = Math.max(0, idx - 1)))
    else if (e.key === 'Enter') run(results[idx])
  }
</script>

{#if app.palette}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" style="align-items:flex-start;padding-top:12vh" onclick={close}>
    <div class="pal" onclick={(e) => e.stopPropagation()}>
      <input
        bind:this={input}
        class="in"
        placeholder="Search hosts, commands… or type user@host to connect"
        bind:value={q}
        onkeydown={key}
      />
      <div class="res">
        {#each results as c, i (c.id)}
          <button class="r" class:sel={i === idx} onmouseenter={() => (idx = i)} onclick={() => run(c)}>
            <span>{c.label}</span><span class="muted">{c.hint ?? ''}</span>
          </button>
        {:else}
          <div class="empty">No matches</div>
        {/each}
      </div>
    </div>
  </div>
{/if}

<style>
  .pal {
    width: min(620px, calc(100vw - 40px));
    background: var(--window);
    border: 1px solid var(--outline);
    border-radius: 12px;
    box-shadow: 0 18px 60px var(--shadow);
    overflow: hidden;
    animation: pop 0.12s;
  }
  .in {
    width: 100%;
    background: transparent;
    border: 0;
    border-bottom: 1px solid var(--outline);
    padding: 14px 18px;
    font-size: 1.1em;
    outline: none;
  }
  .res {
    max-height: 50vh;
    overflow: auto;
    padding: 6px;
  }
  .r {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    width: 100%;
    text-align: left;
    background: none;
    border: 0;
    padding: 7px 12px;
    border-radius: 6px;
    cursor: pointer;
  }
  .r.sel {
    background: var(--surface-active);
  }
</style>
