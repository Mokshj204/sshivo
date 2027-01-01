<script lang="ts">
  import { api, errText } from './api'
  import { app, refresh, refreshThemes, requestVault, toast } from './store.svelte'
  import type { ExportInfo } from './types'

  let { mode, onclose }: { mode: 'export' | 'import'; onclose: () => void } = $props()

  let pw = $state('')
  let pw2 = $state('')
  let path = $state('')
  let encrypted = $state(true)
  let info = $state<ExportInfo | null>(null)
  let useSettings = $state(app.hosts.length === 0) // a fresh install most likely wants them
  let busy = $state(false)
  let error = $state('')

  async function run(fn: () => Promise<void>) {
    error = ''
    busy = true
    try {
      await fn()
    } catch (e) {
      error = errText(e)
    } finally {
      busy = false
    }
  }

  const doExport = () =>
    run(async () => {
      if (pw.length < 8) throw new Error('Use at least 8 characters.')
      if (pw !== pw2) throw new Error('Passwords do not match.')
      const saved = await api.ExportData(pw)
      if (!saved) return
      toast('Exported to ' + saved, 'ok', 8000)
      onclose()
    })

  const choose = () =>
    run(async () => {
      const p = await api.PickImportFile()
      if (!p) return
      path = p
      info = null
      encrypted = await api.ImportNeedsPassword(p)
      if (!encrypted) info = await api.ReadExport(p, '')
    })

  const read = () =>
    run(async () => {
      info = await api.ReadExport(path, pw)
    })

  const doImport = () =>
    run(async () => {
      if (info?.needsVault && !(await requestVault())) return
      const n = await api.ImportData(path, pw, useSettings && !!info?.hasSettings)
      await refresh()
      await refreshThemes()
      const added = describe(n)
      toast(added ? 'Imported ' + added : 'Everything in that file was already here', 'ok', 8000)
      onclose()
    })

  function describe(n: ExportInfo): string {
    const part = (count: number, word: string) => (count ? [`${count} ${word}${count === 1 ? '' : 's'}`] : [])
    return [
      ...part(n.hosts, 'host'),
      ...part(n.groups, 'group'),
      ...part(n.snippets, 'snippet'),
      ...part(n.keys, 'key'),
      ...part(n.passwords, 'password'),
      ...part(n.themes, 'theme'),
    ].join(', ')
  }

  function enter() {
    if (busy) return
    if (mode === 'export') void doExport()
    else if (info) void doImport()
    else if (path) void read()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="modal-back"
  onkeydown={(e) => {
    if (app.vaultModal) return
    if (e.key === 'Escape') onclose()
    if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT') enter()
  }}
>
  <div class="modal" role="dialog" aria-modal="true" aria-label={mode === 'export' ? 'Export' : 'Import'}>
    <header>{mode === 'export' ? 'Export everything' : 'Import'}</header>
    <div class="body">
      {#if mode === 'export'}
        <p class="muted" style="margin-top:0">
          Saves hosts, groups, snippets, trusted servers, settings, themes, keys, passwords and cloud credentials in one
          encrypted file. Font files are not included.
        </p>
        <div class="field">
          <label for="bk-pw">Password for this file</label>
          <input id="bk-pw" class="input" type="password" bind:value={pw} autocomplete="off" />
        </div>
        <div class="field">
          <label for="bk-pw2">Repeat the password</label>
          <input id="bk-pw2" class="input" type="password" bind:value={pw2} autocomplete="off" />
          <span class="hint">Without it nobody can open the file, not even you.</span>
        </div>
      {:else}
        <p class="muted" style="margin-top:0">
          Choose an SSHivo export, or the <span class="mono">data.json</span> from an old data folder. It only adds what is
          missing: nothing you have is changed.
        </p>
        <div class="field">
          <button class="btn" disabled={busy} onclick={choose}>Choose file…</button>
          {#if path}<span class="mono selectable path">{path}</span>{/if}
        </div>
        {#if path && encrypted && !info}
          <div class="field">
            <label for="bk-open">Password of the file</label>
            <input id="bk-open" class="input" type="password" bind:value={pw} autocomplete="off" />
          </div>
        {/if}
        {#if info}
          <div class="card">
            <b>{describe(info) || 'This file is empty'}</b>
            {#if info.created}
              <div class="hint">Exported {new Date(info.created * 1000).toLocaleString()}</div>
            {/if}
          </div>
          {#if info.hasSettings}
            <label class="check">
              <input type="checkbox" bind:checked={useSettings} /> Replace my settings with the ones in the file
            </label>
          {/if}
          {#if info.needsVault}
            <p class="hint">
              You will be asked to {app.vault.exists ? 'unlock your vault' : 'create a vault'} first, to keep this safe.
            </p>
          {/if}
        {/if}
      {/if}
      {#if error}<div class="err selectable" role="alert">{error}</div>{/if}
    </div>
    <footer>
      <button class="btn" onclick={onclose}>Cancel</button>
      {#if mode === 'export'}
        <button class="btn primary" disabled={busy || !pw} onclick={doExport}>{busy ? 'Working…' : 'Export…'}</button>
      {:else if info}
        <button class="btn primary" disabled={busy} onclick={doImport}>{busy ? 'Working…' : 'Import'}</button>
      {:else}
        <button class="btn primary" disabled={busy || !path || !pw} onclick={read}>{busy ? 'Opening…' : 'Open'}</button>
      {/if}
    </footer>
  </div>
</div>

<style>
  .path {
    word-break: break-all;
    font-size: 0.88em;
  }
</style>
