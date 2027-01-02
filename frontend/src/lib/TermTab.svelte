<script lang="ts">
  import PaneTree from './PaneTree.svelte'
  import { app, leaves, openPaneFiles, requestClosePane, sendToTerminal, splitPane } from './store.svelte'
  import type { TermTab } from './types'

  let { tab, visible }: { tab: TermTab; visible: boolean } = $props()
  let snipMenu = $state(false)
  const count = $derived(leaves(tab.root).length)
  const remote = $derived(
    ['ssh', 'quick'].includes(leaves(tab.root).find((l) => l.id === tab.focused)?.spec.kind ?? ''),
  )
  const status = $derived(app.termStates[tab.focused] ?? '')

  function runSnippet(cmd: string) {
    snipMenu = false
    sendToTerminal(cmd.endsWith('\n') ? cmd.replace(/\n/g, '\r') : cmd + '\r')
  }
</script>

<svelte:window onclick={() => (snipMenu = false)} />

<div class="tt">
  <div class="bar">
    <span
      class="dot"
      class:ok={status === 'connected'}
      class:err={status === 'error'}
      class:wait={status === 'connecting' || status === 'reconnecting'}
    ></span>
    <span class="title">{tab.title}</span>
    <span class="spacer"></span>
    {#if app.snippets.length}
      <div style="position:relative">
        <button
          class="btn sm ghost"
          onclick={(e) => {
            e.stopPropagation()
            snipMenu = !snipMenu
          }}
          title="Run snippet"
        >
          ⌘ Snippets
        </button>
        {#if snipMenu}
          <div class="menu" style="position:absolute;right:0;top:26px;max-height:300px;overflow:auto">
            {#each app.snippets as s}
              <button onclick={() => runSnippet(s.command)} title={s.command}>{s.name}</button>
            {/each}
          </div>
        {/if}
      </div>
    {/if}
    {#if remote}
      <button
        class="btn sm ghost"
        onclick={() => openPaneFiles(tab)}
        disabled={status !== 'connected'}
        title="Show the files in this terminal's folder, to download them"
      >
        ⤓ Download
      </button>
    {/if}
    {#if count > 1}
      <button
        class="btn sm ghost"
        class:on={tab.broadcast}
        onclick={() => (tab.broadcast = !tab.broadcast)}
        title="Type in all panes at once"
      >
        {tab.broadcast ? '● Broadcasting' : 'Broadcast'}
      </button>
    {/if}
    <button class="btn sm ghost" onclick={() => splitPane(tab, tab.focused, 'row')} title="Split right">
      ⬓ Split ▸
    </button>
    <button class="btn sm ghost" onclick={() => splitPane(tab, tab.focused, 'col')} title="Split down">
      ⬒ Split ▾
    </button>
    {#if count > 1}
      <button class="btn sm ghost" onclick={() => requestClosePane(tab, tab.focused)} title="Close pane">✕ Pane</button>
    {/if}
  </div>
  <div class="body">
    <PaneTree node={tab.root} {tab} {visible} />
  </div>
</div>

<style>
  .tt {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 3px 8px;
    background: var(--panel);
    border-bottom: 1px solid var(--outline);
    flex: none;
    height: 30px;
  }
  .title {
    color: var(--secondary);
    margin-left: 6px;
  }
  .body {
    flex: 1;
    min-height: 0;
  }
  .on {
    color: var(--warning);
  }
</style>
