<script lang="ts">
  import Logo from './Logo.svelte'
  import {
    app,
    libraryLocked,
    moveTab,
    openHost,
    openLocal,
    requestCloseTabs,
    leaves,
    saveSettings,
  } from './store.svelte'

  const vertical = $derived(app.settings.tabLayout === 'vertical')
  let dragFrom = -1
  let overIdx = $state(-1)
  let menu = $state<{ x: number; y: number; id: string } | null>(null)
  let picker = $state<{ x: number; y: number } | null>(null)
  let pq = $state('')

  const matches = $derived.by(() => {
    const q = pq.trim().toLowerCase()
    const hs = app.hosts.filter((h) => h.kind !== 'local')
    if (!q) return hs
    return hs.filter((h) =>
      [h.label, h.address, h.username, ...(h.tags ?? [])].some((v) => (v ?? '').toLowerCase().includes(q)),
    )
  })

  function togglePicker(e: MouseEvent) {
    e.stopPropagation()
    if (picker) return (picker = null)
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    pq = ''
    picker = { x: Math.min(r.left, window.innerWidth - 300), y: r.bottom + 6 }
  }

  function pick(run: () => void) {
    picker = null
    run()
  }

  function focusInput(node: HTMLElement) {
    setTimeout(() => node.focus(), 20)
  }

  function stateOf(t: (typeof app.tabs)[number]) {
    if (t.kind !== 'term') return ''
    const sts = leaves(t.root).map((l) => app.termStates[l.id])
    if (sts.includes('error')) return 'err'
    if (sts.includes('reconnecting') || sts.includes('connecting')) return 'wait'
    if (sts.includes('connected')) return 'ok'
    return ''
  }

  function mid(e: MouseEvent, id: string) {
    if (e.button === 1) {
      e.preventDefault()
      void requestCloseTabs([id])
    }
  }

  function startResize(e: PointerEvent) {
    e.preventDefault()
    const move = (ev: PointerEvent) => {
      app.settings.verticalTabWidth = Math.min(420, Math.max(140, ev.clientX))
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      void saveSettings({ verticalTabWidth: app.settings.verticalTabWidth })
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }
</script>

<svelte:window
  onclick={() => {
    menu = null
    picker = null
  }}
  onkeydown={(e: KeyboardEvent) => e.key === 'Escape' && (picker = null)}
/>

{#snippet icon(kind: string)}
  <svg
    class="ico"
    viewBox="0 0 24 24"
    width="15"
    height="15"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    {#if kind === 'home'}
      <path d="M4 11 12 4l8 7" /><path d="M6 10v9h12v-9" />
    {:else if kind === 'sftp'}
      <path d="M3.5 7.5a2 2 0 0 1 2-2H10l2 2.5h6.5a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z" />
    {:else if kind === 'plus'}
      <path d="M12 5v14M5 12h14" />
    {:else if kind === 'rows'}
      <rect x="4" y="4.5" width="16" height="15" rx="2.2" /><path d="M4 9.5h16" />
    {:else if kind === 'cols'}
      <rect x="4" y="4.5" width="16" height="15" rx="2.2" /><path d="M9.5 4.5v15" />
    {:else}
      <rect x="3.5" y="5" width="17" height="14" rx="2.4" /><path d="m7.5 10 3 2.2-3 2.2M12.5 14.5h4" />
    {/if}
  </svg>
{/snippet}

{#snippet tabItem(t: (typeof app.tabs)[number], i: number)}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="tab"
    class:active={app.active === t.id}
    class:over={overIdx === i}
    class:tinted={!!t.color}
    style:--c={t.color || null}
    draggable="true"
    onclick={() => (app.active = t.id)}
    onkeydown={(e) => e.key === 'Enter' && (app.active = t.id)}
    onauxclick={(e) => mid(e, t.id)}
    oncontextmenu={(e) => {
      e.preventDefault()
      menu = { x: e.clientX, y: e.clientY, id: t.id }
    }}
    ondragstart={() => (dragFrom = i)}
    ondragover={(e) => {
      e.preventDefault()
      overIdx = i
    }}
    ondragleave={() => (overIdx = -1)}
    ondrop={() => {
      moveTab(dragFrom, i)
      overIdx = -1
    }}
    role="tab"
    tabindex="0"
  >
    {@render icon(t.kind === 'sftp' ? 'sftp' : 'term')}
    <span class="lbl" title={t.title}>{t.title}</span>
    <span class="dot" class:ok={stateOf(t) === 'ok'} class:err={stateOf(t) === 'err'} class:wait={stateOf(t) === 'wait'}
    ></span>
    <button
      class="x"
      onclick={(e) => {
        e.stopPropagation()
        void requestCloseTabs([t.id])
      }}
      title="Close tab"
      aria-label="Close tab"
    >
      <svg
        viewBox="0 0 24 24"
        width="12"
        height="12"
        fill="none"
        stroke="currentColor"
        stroke-width="2.2"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <path d="m6 6 12 12M18 6 6 18" />
      </svg>
    </button>
  </div>
{/snippet}

<div class="tabs" class:vertical style:width={vertical ? app.settings.verticalTabWidth + 'px' : undefined}>
  {#if vertical}
    <div class="brand"><Logo size={24} /><span>Sshivo</span></div>
  {/if}

  <button
    class="tab home"
    class:active={app.active === 'home'}
    onclick={() => (app.active = 'home')}
    title="Hosts and settings"
  >
    {@render icon('home')}<span class="lbl">Home</span>
  </button>

  {#if vertical}
    <div class="section">
      <span>
        Sessions{#if app.tabs.length}<span class="n">{app.tabs.length}</span>{/if}
      </span>
      <button class="plus" onclick={togglePicker} title="New connection" aria-label="New connection">
        {@render icon('plus')}
      </button>
    </div>
  {:else}
    <span class="sep"></span>
  {/if}

  <div class="scroll">
    {#each app.tabs as t, i (t.id)}{@render tabItem(t, i)}{/each}
    {#if !vertical}
      <button class="plus" onclick={togglePicker} title="New connection" aria-label="New connection">
        {@render icon('plus')}
      </button>
    {/if}
    {#if vertical && !app.tabs.length}
      <div class="none">No open sessions.<br />Connect to a host or press Ctrl+T.</div>
    {/if}
  </div>

  <div class="tools">
    <button
      class="tool"
      onclick={() => saveSettings({ tabLayout: vertical ? 'horizontal' : 'vertical' })}
      title={vertical ? 'Switch to horizontal tabs' : 'Switch to vertical tabs'}
    >
      {@render icon(vertical ? 'rows' : 'cols')}{#if vertical}<span>Horizontal tabs</span>{/if}
    </button>
  </div>

  {#if vertical}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="resizer" onpointerdown={startResize}></div>
  {/if}
</div>

{#if picker}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="picker"
    style:left="{picker.x}px"
    style:top="{picker.y}px"
    onclick={(e) => e.stopPropagation()}
    onkeydown={(e) => e.stopPropagation()}
  >
    <input
      class="input"
      placeholder="Search saved connections"
      bind:value={pq}
      use:focusInput
      onkeydown={(e) => {
        if (e.key === 'Enter' && matches[0]) pick(() => openHost(matches[0]))
        if (e.key === 'Escape') picker = null
      }}
    />
    <div class="plist">
      {#if !pq}
        <button class="pi" onclick={() => pick(() => openLocal(app.settings.defaultShell))}>
          {@render icon('term')}<span class="pn">Local terminal</span><span class="ps">Ctrl+T</span>
        </button>
      {/if}
      {#each matches as h (h.id)}
        <button class="pi" onclick={() => pick(() => openHost(h))}>
          <span class="swatch" style:background={h.color || 'var(--dim)'}></span>
          <span class="pn">{h.label}</span>
          <span class="ps">{h.kind === 'serial' ? 'serial' : (h.username ? h.username + '@' : '') + h.address}</span>
        </button>
      {/each}
      {#if !matches.length}
        <div class="none">
          {app.hosts.length
            ? 'No matches.'
            : libraryLocked()
              ? 'Unlock the vault to see your hosts.'
              : 'No saved connections yet. Add one from Home.'}
        </div>
      {/if}
    </div>
  </div>
{/if}

{#if menu}
  {@const id = menu.id}
  <div class="menu" style:left="{menu.x}px" style:top="{menu.y}px">
    <button onclick={() => requestCloseTabs([id])}>Close</button>
    <button
      onclick={() => {
        void requestCloseTabs(app.tabs.filter((t) => t.id !== id).map((t) => t.id))
      }}
    >
      Close others
    </button>
    <button
      onclick={() => {
        const i = app.tabs.findIndex((t) => t.id === id)
        void requestCloseTabs(app.tabs.slice(i + 1).map((t) => t.id))
      }}
    >
      Close to the right
    </button>
  </div>
{/if}

<style>
  .tabs {
    display: flex;
    background: var(--panel);
    border-bottom: 1px solid var(--outline);
    flex: none;
    position: relative;
    user-select: none;
  }
  .tabs:not(.vertical) {
    height: 38px;
    align-items: center;
    padding: 0 6px;
    gap: 2px;
  }
  .tabs.vertical {
    flex-direction: column;
    border-bottom: 0;
    border-right: 1px solid var(--outline);
    padding: 10px 8px 8px;
    gap: 2px;
  }
  .scroll {
    display: flex;
    flex: 1;
    min-width: 0;
    min-height: 0;
    gap: 2px;
    overflow: hidden;
    align-self: stretch;
  }
  .tabs:not(.vertical) .scroll {
    overflow-x: auto;
    align-items: center;
  }
  .tabs.vertical .scroll {
    flex-direction: column;
    overflow-y: auto;
  }
  .scroll::-webkit-scrollbar {
    height: 0;
    width: 0;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 2px 8px 12px;
    font-weight: 700;
    font-size: 1.05em;
    letter-spacing: 0.02em;
  }
  .section {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 14px 8px 6px;
    font-size: 0.72em;
    letter-spacing: 0.09em;
    text-transform: uppercase;
    color: var(--dim);
    font-weight: 600;
  }
  .section .n {
    background: var(--surface-active);
    color: var(--secondary);
    border-radius: 8px;
    padding: 0 6px;
    letter-spacing: 0;
  }
  .sep {
    width: 1px;
    height: 18px;
    background: var(--outline);
    margin: 0 6px;
    flex: none;
  }
  .none {
    padding: 10px 8px;
    color: var(--dim);
    font-size: 0.88em;
    line-height: 1.5;
  }

  .tab {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 8px 0 10px;
    border: 0;
    background: transparent;
    color: var(--secondary);
    border-radius: 7px;
    cursor: pointer;
    min-width: 0;
    font: inherit;
    height: 28px;
  }
  .tabs:not(.vertical) .tab:not(.home) {
    max-width: 220px;
    min-width: 110px;
    flex: 0 1 190px;
  }
  .tabs.vertical .tab {
    height: 34px;
    flex: none;
  }
  .tab:hover {
    background: var(--surface-hover);
    color: var(--text);
  }
  .tab.active {
    background: var(--surface-active);
    color: var(--text);
  }
  .tab.over {
    outline: 1px dashed var(--accent);
  }
  .home {
    flex: none;
    padding: 0 12px 0 10px;
  }
  .tabs.vertical .home {
    align-self: stretch;
  }
  .ico {
    flex: none;
    opacity: 0.85;
  }
  .lbl {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
    text-align: left;
  }
  /* A host's colour tints the whole tab (solid fill) instead of an edge stripe. */
  .tab.tinted:not(.active):not(:hover) {
    background: color-mix(in srgb, var(--c) 16%, transparent);
  }
  .tab.tinted.active {
    background: color-mix(in srgb, var(--c) 30%, var(--surface-active));
  }
  .x {
    opacity: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: none;
    border: 0;
    color: var(--dim);
    cursor: pointer;
    border-radius: 4px;
    padding: 3px;
  }
  .tab:hover .x,
  .tab.active .x {
    opacity: 1;
  }
  .x:hover {
    background: var(--surface-hover);
    color: var(--text);
  }

  .tools {
    display: flex;
    align-items: center;
    flex: none;
    gap: 2px;
  }
  .tool {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    background: none;
    border: 0;
    color: var(--secondary);
    cursor: pointer;
    border-radius: 7px;
    padding: 0 8px;
    height: 28px;
    font: inherit;
  }
  .tool:hover {
    background: var(--surface-hover);
    color: var(--text);
  }
  .tabs.vertical .tools {
    flex-direction: column;
    align-items: stretch;
    padding-top: 8px;
    margin-top: 4px;
    border-top: 1px solid var(--outline);
  }
  .tabs.vertical .tool {
    height: 32px;
    padding: 0 10px;
  }
  .plus {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 28px;
    height: 28px;
    background: none;
    border: 0;
    border-radius: 7px;
    color: var(--secondary);
    cursor: pointer;
    padding: 0;
  }
  .plus:hover {
    background: var(--surface-hover);
    color: var(--text);
  }
  .section .plus {
    width: 24px;
    height: 24px;
  }
  .section .n {
    margin-left: 8px;
  }
  .picker {
    position: fixed;
    z-index: 200;
    width: 290px;
    background: var(--surface);
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    box-shadow: 0 8px 28px var(--shadow);
    padding: 8px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .plist {
    max-height: 340px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .pi {
    display: flex;
    align-items: center;
    gap: 9px;
    background: none;
    border: 0;
    color: var(--text);
    font: inherit;
    text-align: left;
    padding: 6px 8px;
    border-radius: 6px;
    cursor: pointer;
    min-width: 0;
  }
  .pi:hover {
    background: var(--surface-hover);
  }
  .pn {
    flex: none;
    max-width: 55%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ps {
    flex: 1;
    min-width: 0;
    text-align: right;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--dim);
    font-size: 0.85em;
  }
  .swatch {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex: none;
  }
  .resizer {
    position: absolute;
    top: 0;
    right: -3px;
    bottom: 0;
    width: 6px;
    cursor: col-resize;
    z-index: 10;
  }
  .resizer:hover {
    background: var(--accent);
    opacity: 0.5;
  }
</style>
