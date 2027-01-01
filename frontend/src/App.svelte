<script lang="ts">
  import { onMount } from 'svelte'
  import { app, init, openLocal, requestCloseTabs, toast } from './lib/store.svelte'
  import { errText } from './lib/api'
  import TabBar from './lib/TabBar.svelte'
  import Home from './lib/Home.svelte'
  import TermTab from './lib/TermTab.svelte'
  import SftpTab from './lib/SftpTab.svelte'
  import HostEditor from './lib/HostEditor.svelte'
  import PromptModal from './lib/PromptModal.svelte'
  import VaultModal from './lib/VaultModal.svelte'
  import DialogHost from './lib/DialogHost.svelte'
  import Toasts from './lib/Toasts.svelte'
  import CommandPalette from './lib/CommandPalette.svelte'
  import FidoOverlay from './lib/FidoOverlay.svelte'
  import DropCard from './lib/DropCard.svelte'

  let failed = $state('')
  const vertical = $derived(app.settings.tabLayout === 'vertical')

  onMount(() => {
    init().catch((e) => (failed = errText(e)))
    window.addEventListener('contextmenu', (e) => {
      const t = e.target as HTMLElement
      if (!t.closest('.xterm, input, textarea, .selectable')) e.preventDefault()
    })
    window.addEventListener('unhandledrejection', (e) => toast(errText(e.reason), 'error'))
  })

  function cycle(dir: number) {
    const ids = ['home', ...app.tabs.map((t) => t.id)]
    const i = ids.indexOf(app.active)
    app.active = ids[(i + dir + ids.length) % ids.length]
  }

  function keydown(e: KeyboardEvent) {
    if (!e.ctrlKey && !e.metaKey) return
    const k = e.key.toLowerCase()
    if (k === 'k' && !e.shiftKey) {
      e.preventDefault()
      app.palette = !app.palette
    } else if (k === 't' && !e.shiftKey) {
      e.preventDefault()
      openLocal(app.settings.defaultShell)
    } else if (k === 'w' && !e.shiftKey) {
      e.preventDefault()
      if (app.active !== 'home') void requestCloseTabs([app.active])
    } else if (k === 'tab') {
      e.preventDefault()
      cycle(e.shiftKey ? -1 : 1)
    } else if (k === ',') {
      e.preventDefault()
      app.active = 'home'
      app.section = 'settings'
    } else if (/^[1-9]$/.test(k) && !e.shiftKey) {
      e.preventDefault()
      const t = app.tabs[Number(k) - 1]
      if (t) app.active = t.id
    }
  }
</script>

<svelte:window onkeydowncapture={keydown} />

{#if failed}
  <div class="boot err selectable">Failed to start: {failed}</div>
{:else if app.ready}
  <div class="shell" class:vertical>
    <TabBar />
    <div class="content">
      <div class="layer" class:show={app.active === 'home'}><Home /></div>
      {#each app.tabs as t (t.id)}
        <div class="layer" class:show={app.active === t.id}>
          {#if t.kind === 'term'}
            <TermTab tab={t} visible={app.active === t.id} />
          {:else}
            <SftpTab tab={t} />
          {/if}
        </div>
      {/each}
    </div>
  </div>
  <HostEditor />
  <VaultModal />
  <PromptModal />
  <DialogHost />
  <CommandPalette />
  <FidoOverlay />
  <DropCard />
{:else}
  <div class="boot muted">Loading…</div>
{/if}
<Toasts />

<style>
  .shell {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .shell.vertical {
    flex-direction: row;
  }
  .content {
    flex: 1;
    min-width: 0;
    min-height: 0;
    position: relative;
  }
  .layer {
    position: absolute;
    inset: 0;
    visibility: hidden;
    pointer-events: none;
  }
  .layer.show {
    visibility: visible;
    pointer-events: auto;
  }
  .boot {
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 30px;
  }
</style>
