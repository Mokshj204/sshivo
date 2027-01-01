<script lang="ts">
  import { api } from './api'
  import { app } from './store.svelte'

  const p = $derived(app.prompts[0])
  let values = $state<string[]>([])
  let save = $state(true)
  let lastId = ''

  $effect(() => {
    if (p && p.id !== lastId) {
      lastId = p.id
      values = (p.fields?.length ? p.fields : [{ label: '', secret: true }]).map(() => '')
      save = true
    }
  })

  function answer(ok: boolean) {
    if (!p) return
    const id = p.id
    app.prompts = app.prompts.filter((x) => x.id !== id)
    void api.AnswerPrompt(id, { ok, values: ok ? $state.snapshot(values) : [], save: ok && save && app.vault.unlocked })
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Enter') answer(true)
    if (e.key === 'Escape') answer(false)
  }

  const isHostKey = $derived(p?.kind === 'hostkey' || p?.kind === 'hostkey-changed')
  const fields = $derived(
    p?.fields?.length ? p.fields : [{ label: p?.kind === 'passphrase' ? 'Passphrase' : 'Password', secret: true }],
  )
  function focusFirst(node: HTMLElement) {
    setTimeout(() => node.querySelector('input')?.focus(), 30)
  }
</script>

{#if p}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" style="z-index:250" onkeydown={key}>
    <div class="modal" use:focusFirst>
      <header>{p.title}</header>
      <div class="body">
        {#if p.kind === 'hostkey-changed'}
          <div class="warn">
            <b>Warning: the host key has changed.</b>
            Someone may be intercepting the connection, or the server was reinstalled. Only continue if you expected this.
          </div>
        {/if}
        {#if p.message}<p class="selectable" style="margin-top:0">{p.message}</p>{/if}

        {#if isHostKey}
          <div class="card selectable">
            <div class="label">Host</div>
            <div class="mono">{p.host}</div>
            <div class="label" style="margin-top:8px">{p.keyType} fingerprint</div>
            <div class="mono" style="word-break:break-all">{p.fingerprint}</div>
            {#if p.oldFingerprints?.length}
              <div class="label" style="margin-top:8px">Previously trusted</div>
              {#each p.oldFingerprints as f}<div class="mono err" style="word-break:break-all">{f}</div>{/each}
            {/if}
          </div>
        {:else}
          {#each fields as f, i}
            <div class="field" style="margin-top:8px">
              <label for="prompt-{i}">{f.label || 'Response'}</label>
              <input
                id="prompt-{i}"
                class="input"
                type={f.secret ? 'password' : 'text'}
                bind:value={values[i]}
                autocomplete="off"
              />
            </div>
          {/each}
          {#if p.canSave && p.kind === 'password'}
            {#if app.vault.unlocked}
              <label class="check">
                <input type="checkbox" bind:checked={save} /> Remember this password (encrypted in the vault)
              </label>
            {:else}
              <div class="vnote">
                <span>
                  {app.vault.exists ? 'Unlock the vault' : 'Create a vault'} to remember this password, otherwise you will
                  be asked again next time.
                </span>
                <button class="btn sm" onclick={() => (app.vaultModal = true)}>
                  {app.vault.exists ? 'Unlock vault' : 'Create vault'}
                </button>
              </div>
            {/if}
          {/if}
        {/if}
      </div>
      <footer>
        <button class="btn" onclick={() => answer(false)}>{isHostKey ? 'Cancel' : 'Cancel'}</button>
        <button class="btn primary" class:danger={p.kind === 'hostkey-changed'} onclick={() => answer(true)}>
          {#if p.kind === 'hostkey'}Trust &amp; connect{:else if p.kind === 'hostkey-changed'}Replace key &amp; connect{:else}Continue{/if}
        </button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .warn {
    background: color-mix(in srgb, var(--danger) 15%, transparent);
    border: 1px solid var(--danger);
    border-radius: var(--radius-sm);
    padding: 8px 12px;
    margin-bottom: 10px;
  }
  .vnote {
    display: flex;
    gap: 10px;
    align-items: center;
    justify-content: space-between;
    background: var(--surface-active);
    border-radius: var(--radius-sm);
    padding: 8px 12px;
    margin-top: 8px;
    font-size: 0.92em;
  }
  .vnote .btn {
    flex: none;
  }
</style>
