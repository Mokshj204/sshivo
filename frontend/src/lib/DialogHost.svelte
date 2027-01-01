<script lang="ts">
  import { app } from './store.svelte'

  let text = $state('')
  let lastDialog: unknown = null

  $effect(() => {
    if (app.dialog && app.dialog !== lastDialog) {
      lastDialog = app.dialog
      text = app.dialog.value ?? ''
    }
  })

  function done(v: any) {
    const d = app.dialog
    if (!d) return
    app.dialog = null
    lastDialog = null
    d.resolve(v)
  }

  function focus(n: HTMLElement) {
    setTimeout(() => (n.querySelector('input') ?? n.querySelector('.primary'))?.focus(), 30)
  }
</script>

{#if app.dialog}
  {@const d = app.dialog}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="modal-back"
    style="z-index:260"
    onkeydown={(e) => {
      if (e.key === 'Escape') done(d.kind === 'confirm' ? false : null)
      if (e.key === 'Enter' && d.kind === 'input') done(text)
    }}
  >
    <div class="modal" style="width:min(440px,calc(100vw - 40px))" use:focus>
      <header>{d.title}</header>
      <div class="body">
        {#if d.message}<p class="selectable" style="margin:0 0 10px;color:var(--secondary)">{d.message}</p>{/if}
        {#if d.kind === 'input'}
          <input class="input" bind:value={text} placeholder={d.placeholder} />
        {/if}
      </div>
      <footer>
        <button class="btn" onclick={() => done(d.kind === 'confirm' ? false : null)}>Cancel</button>
        {#if d.kind === 'confirm'}
          <button class="btn primary" class:danger={d.danger} class:fill={d.danger} onclick={() => done(true)}>
            {d.okLabel ?? 'OK'}
          </button>
        {:else}
          <button class="btn primary" onclick={() => done(text)}>{d.okLabel ?? 'OK'}</button>
        {/if}
      </footer>
    </div>
  </div>
{/if}
