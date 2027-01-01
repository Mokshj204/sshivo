<script lang="ts">
  import { api, errText } from './api'
  import { app, refreshDropCommand, startDrop, toast } from './store.svelte'

  const d = $derived(app.drop)
  const items = $derived(d ? app.transfers.filter((t) => d.ids.includes(t.id)) : [])
  const finished = $derived(
    !!d &&
      d.phase === 'running' &&
      d.ids.length > 0 &&
      items.length === d.ids.length &&
      items.every((t) => ['done', 'error', 'cancelled'].includes(t.state)),
  )
  const failed = $derived(items.filter((t) => t.state === 'error' || t.state === 'cancelled'))
  const done = $derived(items.reduce((n, t) => n + t.done, 0))
  const total = $derived(items.reduce((n, t) => n + t.total, 0))
  let showCmd = $state(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  $effect(() => {
    clearTimeout(timer)
    if (finished && !failed.length) timer = setTimeout(close, 6000)
  })

  const source: Record<string, string> = {
    session: "this pane's current folder",
    connection: 'a folder found on this connection (may be another pane)',
    home: "the home folder (the server doesn't show this pane's folder)",
  }

  function close() {
    app.drop = null
    showCmd = false
  }
  /** Continues what failed. Go connects again when the connection is gone. */
  async function resume() {
    if (!d) return
    d.error = ''
    try {
      for (const t of failed) await api.RetryTransfer(t.id, t.sftpId)
    } catch (e) {
      d.error = errText(e)
    }
  }
  function cancelAll() {
    for (const t of items) if (t.state === 'queued' || t.state === 'running') void api.CancelTransfer(t.id)
  }
  async function copyCmd() {
    if (d) {
      await api.ClipboardSet(d.command)
      toast('scp command copied', 'ok')
    }
  }
  const pct = (a: number, b: number) => (b > 0 ? Math.min(100, Math.round((a / b) * 100)) : 0)
</script>

{#if d}
  <div class="card drop" role="status" aria-live="polite">
    <div class="head">
      <b>
        {d.phase === 'confirm'
          ? 'Upload to '
          : finished
            ? failed.length
              ? 'Upload finished with problems'
              : 'Uploaded to '
            : 'Uploading to '}{d.plan.host}
      </b>
      <button class="x" onclick={close} aria-label="Dismiss">✕</button>
    </div>
    <div class="names muted">
      {d.plan.names.slice(0, 3).join(', ')}{d.plan.names.length > 3 ? ` and ${d.plan.names.length - 3} more` : ''}
    </div>

    {#if d.phase === 'confirm'}
      <label class="lbl" for="drop-dest">Destination folder · {source[d.plan.source]}</label>
      <input
        id="drop-dest"
        class="input mono"
        bind:value={d.dest}
        oninput={refreshDropCommand}
        onkeydown={(e) => e.key === 'Enter' && startDrop()}
        spellcheck="false"
      />
    {:else}
      <div class="dest mono">{d.dest}</div>
      {#if items.length}
        <div class="bar"><i style:width="{pct(done, total)}%"></i></div>
        {#each items as t (t.id)}
          <div class="row2">
            <span class="nm">{t.name}</span><span class:err={t.state === 'error'} class="muted">
              {t.state === 'error' ? t.error : t.state === 'running' ? pct(t.done, t.total) + '%' : t.state}
            </span>
          </div>
        {/each}
      {/if}
    {/if}
    {#if d.error}<div class="err selectable">{d.error}</div>{/if}

    <button class="link" onclick={() => (showCmd = !showCmd)}>
      {showCmd ? 'Hide' : 'Show'} the equivalent scp command
    </button>
    {#if showCmd}
      <div class="cmd mono selectable">{d.command}</div>
      <button class="btn sm" onclick={copyCmd}>Copy command</button>
      <div class="hint">SSHivo doesn't run this. It uploads over your open connection, so no new login is needed.</div>
    {/if}

    <div class="foot">
      {#if d.phase === 'confirm'}
        <button class="btn" onclick={close}>Cancel</button>
        <button class="btn primary" disabled={d.busy} onclick={startDrop}>Upload</button>
      {:else if finished}
        <button class="btn" onclick={close}>Close</button>
        {#if failed.length}<button class="btn primary" onclick={resume}>Resume</button>{/if}
      {:else}
        <button class="btn" onclick={cancelAll}>Cancel upload</button>
      {/if}
    </div>
  </div>
{/if}

<style>
  .drop {
    position: fixed;
    left: 16px;
    bottom: 16px;
    width: 360px;
    z-index: 150;
    display: flex;
    flex-direction: column;
    gap: 8px;
    box-shadow: 0 10px 30px var(--shadow);
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .x {
    background: none;
    border: 0;
    color: var(--dim);
    cursor: pointer;
  }
  .names,
  .dest {
    word-break: break-all;
    font-size: 0.9em;
  }
  .lbl {
    font-size: 0.85em;
    color: var(--secondary);
  }
  .bar {
    height: 6px;
    background: var(--panel);
    border-radius: 3px;
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width 0.15s linear;
  }
  .row2 {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    font-size: 0.88em;
  }
  .nm {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .link {
    align-self: flex-start;
    background: none;
    border: 0;
    padding: 0;
    color: var(--accent);
    cursor: pointer;
    font: inherit;
    font-size: 0.88em;
  }
  .cmd {
    background: var(--panel);
    border-radius: var(--radius-sm);
    padding: 8px 10px;
    font-size: 0.85em;
    word-break: break-all;
  }
  .foot {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
