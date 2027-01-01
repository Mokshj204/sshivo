<script lang="ts">
  import { api, errText } from '../api'
  import { app, confirmDialog, refresh, sendToTerminal, toast } from '../store.svelte'
  import type { Snippet } from '../types'

  let query = $state('')
  let tagFilter = $state('')

  const allTags = $derived([...new Set(app.snippets.flatMap((s) => s.tags ?? []))].sort((a, b) => a.localeCompare(b)))

  const list = $derived.by(() => {
    const q = query.trim().toLowerCase()
    return app.snippets
      .filter((s) => {
        if (tagFilter && !(s.tags ?? []).includes(tagFilter)) return false
        if (!q) return true
        return [s.name, s.command, s.description, ...(s.tags ?? [])].join('\n').toLowerCase().includes(q)
      })
      .sort((a, b) => a.name.localeCompare(b.name))
  })

  // ---------- running ----------

  const delay = (ms: number) => new Promise((r) => setTimeout(r, ms))

  // Terminals take CR as Enter, so convert line breaks and finish with one.
  const payload = (s: Snippet) => s.command.replace(/\r\n?|\n/g, '\r').replace(/\r+$/, '') + '\r'

  async function run(s: Snippet, all: boolean) {
    const terms = app.tabs.filter((t) => t.kind === 'term')
    if (!terms.length) {
      toast('Open a terminal tab first', 'error')
      return
    }
    // Prefer the terminal tab the user was in; otherwise jump to the most recently opened one.
    const current = terms.find((t) => t.id === app.active)
    const target = current ?? terms[terms.length - 1]
    app.active = target.id
    if (!current) await delay(50)
    if (sendToTerminal(payload(s), all)) {
      toast(`Sent "${s.name}"${all ? ' to all panes' : ''}`, 'ok')
    } else {
      // the pane may not have its session yet; give it one more moment
      await delay(250)
      if (sendToTerminal(payload(s), all)) toast(`Sent "${s.name}"${all ? ' to all panes' : ''}`, 'ok')
      else toast('Open a terminal tab first', 'error')
    }
  }

  async function copy(s: Snippet) {
    try {
      await api.ClipboardSet(s.command)
      toast('Command copied', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function remove(s: Snippet) {
    if (!(await confirmDialog('Delete snippet?', `"${s.name}" will be removed.`, 'Delete', true))) return
    try {
      await api.DeleteSnippet(s.id)
      await refresh()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ---------- editor ----------

  let ed = $state<Snippet | null>(null)
  let tagText = $state('')
  let err = $state('')
  let saving = $state(false)

  function openNew() {
    ed = { id: '', name: '', command: '', description: '', tags: [] }
    tagText = ''
    err = ''
  }
  function openEdit(s: Snippet) {
    ed = $state.snapshot(s) as Snippet
    tagText = (s.tags ?? []).join(', ')
    err = ''
  }

  async function save() {
    if (!ed || saving) return
    const out: Snippet = {
      ...$state.snapshot(ed),
      name: ed.name.trim(),
      description: ed.description.trim(),
      tags: [
        ...new Set(
          tagText
            .split(',')
            .map((t) => t.trim())
            .filter(Boolean),
        ),
      ],
    }
    if (!out.name) {
      err = 'Give the snippet a name.'
      return
    }
    if (!out.command.trim()) {
      err = 'Enter a command.'
      return
    }
    saving = true
    err = ''
    try {
      // Go assigns the id when it is empty, so no client-side id is needed.
      await api.SaveSnippet(out)
      await refresh()
      ed = null
    } catch (e) {
      err = errText(e)
    } finally {
      saving = false
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      ed = null
    } else if (e.key === 'Enter') {
      const t = e.target as HTMLElement
      if (t.tagName === 'BUTTON') return
      // Enter inside the command box inserts a line break; Ctrl+Enter saves from anywhere.
      if (t.tagName === 'TEXTAREA' && !(e.ctrlKey || e.metaKey)) return
      e.preventDefault()
      void save()
    }
  }

  function focusFirst(node: HTMLElement) {
    setTimeout(() => node.querySelector<HTMLElement>('input')?.focus(), 30)
  }

  const firstLine = (s: string) => {
    const lines = s.split(/\r?\n/).filter((l) => l.trim())
    return lines[0] ?? ''
  }
  const extra = (s: string) => Math.max(0, s.split(/\r?\n/).filter((l) => l.trim()).length - 1)
</script>

<div class="page">
  <h1>Snippets</h1>
  <p class="sub">Saved commands you can send to a terminal in one click.</p>

  <div class="toolbar">
    <button class="btn primary" onclick={openNew}>New snippet</button>
    <input
      class="input search"
      placeholder="Search name, command, tag…"
      aria-label="Search snippets"
      bind:value={query}
    />
    {#if tagFilter}
      <button class="tag chip on" onclick={() => (tagFilter = '')} title="Clear tag filter">{tagFilter} ✕</button>
    {/if}
    {#each allTags.filter((t) => t !== tagFilter) as t}
      <button class="tag chip" onclick={() => (tagFilter = t)} title="Filter by tag">{t}</button>
    {/each}
  </div>

  {#if !app.snippets.length}
    <div class="empty">
      <div style="font-size:1.1em;color:var(--secondary)">No snippets yet</div>
      <p>Save the commands you type often, then run them in any open terminal.</p>
    </div>
  {:else if !list.length}
    <div class="empty">No snippets match your search.</div>
  {:else}
    <div class="list">
      {#each list as s (s.id)}
        <div class="item snip">
          <div class="grow">
            <div class="top">
              <span class="name">{s.name}</span>
              {#each s.tags ?? [] as t}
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
            {#if s.description}<div class="muted desc">{s.description}</div>{/if}
            <div class="cmd mono" title={s.command}>
              {firstLine(s.command)}{#if extra(s.command)}<span class="muted">
                  &nbsp;+{extra(s.command)} more line{extra(s.command) === 1 ? '' : 's'}
                </span>{/if}
            </div>
          </div>
          <div class="actions">
            <button class="btn sm primary" onclick={() => run(s, false)} title="Send to the focused terminal pane">
              Run
            </button>
            <button class="btn sm" onclick={() => run(s, true)} title="Send to every pane in the terminal tab">
              Run in all panes
            </button>
            <button class="btn sm ghost" onclick={() => copy(s)}>Copy</button>
            <button class="btn sm ghost" onclick={() => openEdit(s)}>Edit</button>
            <button class="btn sm ghost danger" onclick={() => remove(s)} aria-label="Delete {s.name}">Delete</button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

{#if ed}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={key}>
    <div
      class="modal wide"
      role="dialog"
      aria-modal="true"
      aria-label={ed.id ? 'Edit snippet' : 'New snippet'}
      use:focusFirst
    >
      <header>{ed.id ? 'Edit snippet' : 'New snippet'}</header>
      <div class="body">
        <div class="field">
          <label for="sn-name">Name</label>
          <input id="sn-name" class="input" bind:value={ed.name} placeholder="Restart nginx" autocomplete="off" />
        </div>
        <div class="field">
          <label for="sn-cmd">Command</label>
          <textarea
            id="sn-cmd"
            class="input mono"
            rows="8"
            bind:value={ed.command}
            placeholder="sudo systemctl restart nginx"
            spellcheck="false"
            autocomplete="off"></textarea>
          <span class="hint">Each line is sent followed by Enter. Ctrl+Enter saves.</span>
        </div>
        <div class="field">
          <label for="sn-desc">Description</label>
          <input id="sn-desc" class="input" bind:value={ed.description} autocomplete="off" />
        </div>
        <div class="field">
          <label for="sn-tags">Tags</label>
          <input id="sn-tags" class="input" bind:value={tagText} placeholder="nginx, deploy" autocomplete="off" />
          <span class="hint">Comma separated.</span>
        </div>
        {#if err}<div class="err selectable" role="alert">{err}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (ed = null)}>Cancel</button>
        <button class="btn primary" disabled={saving} onclick={save}>{saving ? 'Saving…' : 'Save'}</button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .search {
    width: 280px;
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
  .snip {
    align-items: flex-start;
  }
  .top {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .name {
    font-weight: 600;
  }
  .desc {
    font-size: 0.92em;
    margin-top: 1px;
  }
  .cmd {
    margin-top: 4px;
    padding: 3px 8px;
    background: var(--panel);
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    font-size: 0.9em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .actions {
    display: flex;
    gap: 2px;
    flex: none;
    flex-wrap: wrap;
    justify-content: flex-end;
    max-width: 330px;
  }
  textarea.input {
    resize: vertical;
  }
</style>
