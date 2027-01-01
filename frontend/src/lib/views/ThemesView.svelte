<script lang="ts">
  import { untrack } from 'svelte'
  import { api, errText } from '../api'
  import { app, confirmDialog, refreshThemes, saveSettings, toast } from '../store.svelte'
  import { ANSI_NAMES, wantedTheme } from '../theme'
  import type { Theme } from '../types'

  // ============================================================
  // Palette defaults. These mirror internal/themes/themes.go so the editor can show
  // what an omitted value resolves to. They are theme data, not UI colours.
  // ============================================================
  const DARK: Record<string, string> = {
    window: '#1b1a1f',
    panel: '#141317',
    surface: '#26242b',
    surface_hover: '#2f2d36',
    surface_active: '#3a3742',
    outline: '#3d3a46',
    text: '#ece7e1',
    secondary: '#b7b0a8',
    dim: '#7d7770',
    accent: '#ff9e64',
    accent_hover: '#ffb27f',
    on_accent: '#1b1a1f',
    danger: '#f7768e',
    warning: '#e0af68',
    success: '#9ece6a',
    overlay: '#000000b0',
    shadow: '#00000080',
    tint: '#00000000',
  }
  const LIGHT: Record<string, string> = {
    window: '#f6f3ee',
    panel: '#ebe6de',
    surface: '#ffffff',
    surface_hover: '#f0ebe3',
    surface_active: '#e4ddd1',
    outline: '#d6cfc2',
    text: '#2b2823',
    secondary: '#5d574d',
    dim: '#8d8679',
    accent: '#c2410c',
    accent_hover: '#ea580c',
    on_accent: '#ffffff',
    danger: '#c9304a',
    warning: '#a16207',
    success: '#3f7d20',
    overlay: '#00000066',
    shadow: '#00000030',
    tint: '#00000000',
  }
  const DARK_ANSI = [
    '#2b2930',
    '#f7768e',
    '#9ece6a',
    '#e0af68',
    '#7aa2f7',
    '#bb9af7',
    '#7dcfff',
    '#c0b9b0',
    '#58545e',
    '#ff8fa3',
    '#b5e07f',
    '#f0c27a',
    '#94b4ff',
    '#cdb0ff',
    '#9ae0ff',
    '#ece7e1',
  ]
  const LIGHT_ANSI = [
    '#2b2823',
    '#c9304a',
    '#3f7d20',
    '#a16207',
    '#2563eb',
    '#7e3ac1',
    '#0e7490',
    '#8d8679',
    '#5d574d',
    '#e0405c',
    '#52a02a',
    '#c27c0e',
    '#3b82f6',
    '#9d57e0',
    '#0891b2',
    '#b8b1a4',
  ]

  const HEX = /^#([0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/
  const HEX6 = /^#[0-9a-fA-F]{6}$/
  const NAME_RE = /^[A-Za-z0-9][A-Za-z0-9 _.-]{0,63}$/

  const COLOR_GROUPS: { title: string; items: [string, string][] }[] = [
    {
      title: 'Surfaces',
      items: [
        ['window', 'Window background'],
        ['panel', 'Side panels'],
        ['surface', 'Cards and inputs'],
        ['surface_hover', 'Hover'],
        ['surface_active', 'Selected'],
        ['outline', 'Borders'],
      ],
    },
    {
      title: 'Text',
      items: [
        ['text', 'Primary text'],
        ['secondary', 'Secondary text'],
        ['dim', 'Dimmed text'],
      ],
    },
    {
      title: 'Accent',
      items: [
        ['accent', 'Accent'],
        ['accent_hover', 'Accent hover'],
        ['on_accent', 'Text on accent'],
      ],
    },
    {
      title: 'Status',
      items: [
        ['danger', 'Danger'],
        ['warning', 'Warning'],
        ['success', 'Success'],
      ],
    },
    {
      title: 'Effects',
      items: [
        ['overlay', 'Dialog backdrop'],
        ['shadow', 'Shadows'],
        ['tint', 'Window tint'],
      ],
    },
  ]
  const TERM_COLORS: [TermColor, string][] = [
    ['background', 'Background'],
    ['foreground', 'Text'],
    ['cursor', 'Cursor'],
    ['cursorAccent', 'Text under cursor'],
    ['selection', 'Selection'],
  ]

  type Doc = {
    base?: string
    colors?: Record<string, string>
    terminal?: Partial<Theme['terminal']>
    fonts?: Partial<Theme['fonts']>
  }
  type TermColor = Exclude<keyof Theme['terminal'], 'ansi'>

  /** Same fill-in rules as themes.resolve() in Go. */
  function resolveLocal(d: Doc): Theme {
    const light = d.base === 'light'
    const colors: Record<string, string> = { ...(light ? LIGHT : DARK), ...(d.colors ?? {}) }
    const t = d.terminal ?? {}
    const term = {
      background: t.background || colors.panel,
      foreground: t.foreground || colors.text,
      cursor: t.cursor || colors.accent,
      cursorAccent: t.cursorAccent || t.background || colors.panel,
      selection: t.selection || (colors.accent.length === 7 ? colors.accent + '55' : colors.accent),
      ansi: Array.isArray(t.ansi) && t.ansi.length === 16 ? t.ansi : [...(light ? LIGHT_ANSI : DARK_ANSI)],
    }
    return {
      base: light ? 'light' : 'dark',
      colors,
      terminal: term,
      fonts: { ui: '', terminal: '', uiSize: 0, terminalSize: 0, ...(d.fonts ?? {}) },
    }
  }

  // ============================================================
  // Gallery
  // ============================================================
  let cache = $state.raw<Record<string, Theme>>({})
  let galleryErr = $state('')

  const entries = $derived([
    { name: 'dark', label: 'Dark', base: 'dark' as const, error: '', builtin: true },
    { name: 'light', label: 'Light', base: 'light' as const, error: '', builtin: true },
    ...app.themes.map((t) => ({ name: t.name, label: t.name, base: t.base, error: t.error, builtin: false })),
  ])

  // Resolve every theme once for its preview. Re-run whenever the list changes (file edits emit themes:changed).
  $effect(() => {
    const names = entries.filter((e) => !e.error).map((e) => e.name)
    void untrack(() => loadAll(names))
  })
  let loadSeq = 0
  async function loadAll(names: string[]) {
    const seq = ++loadSeq
    const next: Record<string, Theme> = {}
    await Promise.all(
      names.map(async (n) => {
        try {
          next[n] = await api.GetTheme(n)
        } catch {
          /* leave without a preview */
        }
      }),
    )
    if (seq === loadSeq) cache = next
  }

  const active = $derived(wantedTheme(app.settings))
  const mode = $derived(app.settings.theme)

  const MODES: { id: Settings_theme; label: string; hint: string }[] = [
    { id: 'system', label: 'Match system', hint: 'Follow the operating system light or dark setting.' },
    { id: 'dark', label: 'Dark', hint: 'The built-in dark theme.' },
    { id: 'light', label: 'Light', hint: 'The built-in light theme.' },
    { id: 'custom', label: 'Custom theme', hint: 'Always use the theme you pick below.' },
  ]
  type Settings_theme = 'system' | 'dark' | 'light' | 'custom'

  async function setMode(m: Settings_theme) {
    if (m === 'custom') {
      const pick = app.settings.customTheme || app.themes.find((t) => !t.error)?.name
      if (!pick) return void toast('Import or create a theme first.', 'info')
      await saveSettings({ theme: 'custom', customTheme: pick })
    } else await saveSettings({ theme: m })
  }

  async function useTheme(name: string) {
    if (name === 'dark' || name === 'light') await saveSettings({ theme: name })
    else await saveSettings({ theme: 'custom', customTheme: name })
  }

  const darkChoices = $derived(entries.filter((e) => e.base === 'dark' && !e.error))
  const lightChoices = $derived(entries.filter((e) => e.base === 'light' && !e.error))

  async function importTheme() {
    try {
      const name = await api.ImportTheme()
      if (name) {
        await refreshThemes()
        toast(`Imported ${name}`, 'ok')
      }
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function openFolder(which: 'themes' | 'fonts') {
    try {
      if (which === 'themes') await api.OpenThemesFolder()
      else await api.OpenFontsFolder()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  async function deleteTheme(name: string) {
    const ok = await confirmDialog(
      `Delete "${name}"?`,
      'The theme file will be removed from the themes folder.',
      'Delete',
      true,
    )
    if (!ok) return
    try {
      await api.DeleteTheme(name)
      const s = app.settings
      const patch: Record<string, string> = {}
      if (s.customTheme === name) {
        patch.customTheme = ''
        if (s.theme === 'custom') patch.theme = 'system'
      }
      if (s.darkTheme === name) patch.darkTheme = ''
      if (s.lightTheme === name) patch.lightTheme = ''
      if (Object.keys(patch).length) await saveSettings(patch)
      await refreshThemes()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  // ============================================================
  // Editor
  // ============================================================
  let ed = $state<{
    name: string
    isNew: boolean
    text: string
    tab: 'visual' | 'json'
    busy: boolean
    error: string
  } | null>(null)

  const parsed = $derived.by(() => {
    if (!ed) return { ok: false as const, err: '' }
    try {
      const o: unknown = JSON.parse(ed.text)
      if (!o || typeof o !== 'object' || Array.isArray(o))
        return { ok: false as const, err: 'The theme must be a JSON object.' }
      return { ok: true as const, doc: o as Doc }
    } catch (e) {
      return { ok: false as const, err: (e as Error).message }
    }
  })
  const res = $derived(parsed.ok ? resolveLocal(parsed.doc) : null)

  async function newTheme() {
    try {
      ed = { name: '', isNew: true, text: await api.ThemeTemplate(), tab: 'visual', busy: false, error: '' }
    } catch (e) {
      toast(errText(e), 'error')
    }
  }
  async function editTheme(name: string) {
    try {
      ed = { name, isNew: false, text: await api.ThemeRaw(name), tab: 'visual', busy: false, error: '' }
    } catch (e) {
      toast(errText(e), 'error')
    }
  }
  async function duplicate(name: string, builtin: boolean) {
    try {
      let text: string
      if (builtin)
        text = JSON.stringify({ base: name, colors: {}, terminal: {}, fonts: { ui: '', terminal: '' } }, null, 2) + '\n'
      else text = await api.ThemeRaw(name)
      ed = { name: name + ' copy', isNew: true, text, tab: 'visual', busy: false, error: '' }
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  function mutate(fn: (d: Doc) => void) {
    if (!ed || !parsed.ok) return
    const d = JSON.parse(ed.text) as Doc
    fn(d)
    ed.text = JSON.stringify(d, null, 2) + '\n'
  }

  const colorVal = (k: string) => res?.colors[k] ?? ''
  const colorSet = (k: string) => parsed.ok && !!parsed.doc.colors?.[k]
  const termVal = (k: TermColor) => res?.terminal[k] ?? ''
  const termSet = (k: TermColor) => parsed.ok && !!parsed.doc.terminal?.[k]
  const ansiSet = $derived(
    parsed.ok && Array.isArray(parsed.doc.terminal?.ansi) && parsed.doc.terminal.ansi.length === 16,
  )

  function setColor(k: string, v: string) {
    mutate((d) => ((d.colors ??= {})[k] = v.toLowerCase()))
  }
  function resetColor(k: string) {
    mutate((d) => {
      if (d.colors) delete d.colors[k]
    })
  }
  function setTerm(k: TermColor, v: string) {
    mutate((d) => ((d.terminal ??= {})[k] = v.toLowerCase()))
  }
  function resetTerm(k: TermColor) {
    mutate((d) => {
      if (d.terminal) delete d.terminal[k]
    })
  }
  function setAnsi(i: number, v: string) {
    mutate((d) => {
      const t = (d.terminal ??= {})
      const base =
        Array.isArray(t.ansi) && t.ansi.length === 16 ? t.ansi : [...(d.base === 'light' ? LIGHT_ANSI : DARK_ANSI)]
      base[i] = v.toLowerCase()
      t.ansi = base
    })
  }
  function resetAnsi() {
    mutate((d) => {
      if (d.terminal) delete d.terminal.ansi
    })
  }
  function setBase(b: string) {
    mutate((d) => (d.base = b))
  }

  /** Commit a text hex input; only valid values are accepted. */
  function hexCommit(e: Event, allowAlpha: boolean, apply: (v: string) => void, current: string) {
    const el = e.currentTarget as HTMLInputElement
    let v = el.value.trim()
    if (v && !v.startsWith('#')) v = '#' + v
    if ((allowAlpha ? HEX : HEX6).test(v)) apply(v)
    else el.value = current
  }
  function pickerCommit(e: Event, current: string, apply: (v: string) => void) {
    const v = (e.currentTarget as HTMLInputElement).value
    // keep an existing alpha channel when the picker only gives rgb
    apply(current.length === 9 ? v + current.slice(7) : v)
  }

  async function saveTheme(applyAfter: boolean) {
    if (!ed || ed.busy) return
    if (!parsed.ok) return void (ed.error = 'The JSON is not valid yet: ' + parsed.err)
    const name = ed.name.trim()
    if (!NAME_RE.test(name))
      return void (ed.error =
        'Use a name of letters, digits, spaces, - _ . (up to 64 characters), starting with a letter or digit.')
    if (ed.isNew && app.themes.some((t) => t.name.toLowerCase() === name.toLowerCase())) {
      if (
        !(await confirmDialog(
          `Replace "${name}"?`,
          'A theme with this name already exists and will be overwritten.',
          'Replace',
          true,
        ))
      )
        return
    }
    ed.busy = true
    ed.error = ''
    try {
      await api.SaveTheme(name, ed.text)
      if (applyAfter) await saveSettings({ theme: 'custom', customTheme: name })
      await refreshThemes()
      toast(applyAfter ? `Saved and applied ${name}` : `Saved ${name}`, 'ok')
      ed = null
    } catch (e) {
      if (ed) ed.error = errText(e)
    } finally {
      if (ed) ed.busy = false
    }
  }

  function edKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      ed = null
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      void saveTheme(false)
    }
  }
  function focusName(n: HTMLElement) {
    setTimeout(() => n.querySelector<HTMLElement>(ed?.isNew ? 'input.nm' : 'button[role=tab]')?.focus(), 30)
  }

  /** Inline CSS variables for the live preview, from the colours being edited. */
  const pvStyle = $derived.by(() => {
    if (!res) return ''
    const c = res.colors
    const t = res.terminal
    const v: Record<string, string> = {
      window: c.window,
      panel: c.panel,
      surface: c.surface,
      hover: c.surface_hover,
      active: c.surface_active,
      outline: c.outline,
      text: c.text,
      secondary: c.secondary,
      dim: c.dim,
      accent: c.accent,
      onaccent: c.on_accent,
      danger: c.danger,
      warning: c.warning,
      success: c.success,
      tbg: t.background,
      tfg: t.foreground,
      tcur: t.cursor,
      tsel: t.selection,
    }
    return Object.entries(v)
      .map(([k, x]) => `--pv-${k}:${x}`)
      .join(';')
  })

  // ============================================================
  // Fonts
  // ============================================================
  const installed = $derived([...new Set(app.fonts.map((f) => f.family))].sort((a, b) => a.localeCompare(b)))
  const UI_COMMON = [
    'Segoe UI',
    'Inter',
    'Arial',
    'Cascadia Code',
    'Cascadia Mono',
    'Consolas',
    'JetBrains Mono',
    'Fira Code',
    'Courier New',
    'Menlo',
    'SF Mono',
    'Monaco',
  ]
  const TERM_COMMON = [
    'Cascadia Code',
    'Cascadia Mono',
    'Consolas',
    'JetBrains Mono',
    'Fira Code',
    'Courier New',
    'Menlo',
    'SF Mono',
    'Monaco',
    'Segoe UI',
    'Inter',
    'Arial',
  ]
  const uniq = (a: string[]) => [...new Set(a)]
  const uiOptions = $derived(uniq([...installed, ...UI_COMMON]))
  const termOptions = $derived(uniq([...installed, ...TERM_COMMON]))

  const fam = (f: string, fallback: string) => (f.trim() ? `"${f.trim().replace(/"/g, '')}",${fallback}` : fallback)

  function fontCommit(key: 'uiFont' | 'termFont', e: Event) {
    const v = (e.currentTarget as HTMLInputElement).value.trim()
    if (v !== (app.settings[key] ?? '')) void saveSettings({ [key]: v })
  }
  function sizeCommit(key: 'uiFontSize' | 'termFontSize', min: number, max: number, e: Event) {
    const el = e.currentTarget as HTMLInputElement
    const raw = el.value.trim()
    let n = 0
    if (raw !== '') {
      n = Math.round(Number(raw))
      if (!Number.isFinite(n)) n = 0
      else n = Math.min(max, Math.max(min, n))
    }
    el.value = n ? String(n) : ''
    if (n !== (app.settings[key] || 0)) void saveSettings({ [key]: n })
  }

  async function addFont() {
    try {
      const f = await api.ImportFont()
      if (f) {
        await refreshThemes()
        toast(`Added ${f}`, 'ok')
      }
    } catch (e) {
      toast(errText(e), 'error')
    }
  }
</script>

<div class="page">
  <h1>Themes &amp; fonts</h1>
  <p class="sub">
    Choose how SSHivo looks. Themes are plain JSON files, so you can edit them here or in any text editor.
  </p>

  <!-- ===================== Appearance ===================== -->
  <h2 class="sec">Appearance</h2>
  <div class="card">
    <div class="modes" role="radiogroup" aria-label="Appearance mode">
      {#each MODES as m}
        <label class="mode" class:on={mode === m.id}>
          <input type="radio" name="mode" value={m.id} checked={mode === m.id} onchange={() => setMode(m.id)} />
          <span class="mname">{m.label}</span>
          <span class="muted mhint">{m.hint}</span>
        </label>
      {/each}
    </div>
    {#if mode === 'system'}
      <div class="row sysrow">
        <div class="field grow">
          <label for="th-light">Light theme</label>
          <select
            id="th-light"
            class="input"
            value={app.settings.lightTheme || 'light'}
            onchange={(e) => saveSettings({ lightTheme: e.currentTarget.value })}
          >
            {#each lightChoices as t}<option value={t.name}>{t.label}</option>{/each}
          </select>
        </div>
        <div class="field grow">
          <label for="th-dark">Dark theme</label>
          <select
            id="th-dark"
            class="input"
            value={app.settings.darkTheme || 'dark'}
            onchange={(e) => saveSettings({ darkTheme: e.currentTarget.value })}
          >
            {#each darkChoices as t}<option value={t.name}>{t.label}</option>{/each}
          </select>
        </div>
      </div>
    {/if}
  </div>

  <!-- ===================== Gallery ===================== -->
  <h2 class="sec">Themes</h2>
  <div class="toolbar">
    <button class="btn primary" onclick={newTheme}>New theme</button>
    <button class="btn" onclick={importTheme}>Import theme…</button>
    <button class="btn" onclick={() => openFolder('themes')}>Open themes folder</button>
  </div>
  {#if galleryErr}<div class="err">{galleryErr}</div>{/if}

  <div class="gallery">
    {#each entries as e (e.name)}
      {@const t = cache[e.name]}
      <div class="tcard" class:on={active === e.name} class:bad={!!e.error}>
        {#if e.error}
          <div class="prev bad-prev"><span class="err selectable">{e.error}</span></div>
        {:else if t}
          <button
            class="prev"
            style:background={t.colors.window}
            onclick={() => useTheme(e.name)}
            aria-label="Use {e.label}"
            tabindex="-1"
          >
            <span class="side" style:background={t.colors.panel} style:border-color={t.colors.outline}>
              <i style:background={t.colors.surface_active}></i><i style:background={t.colors.surface}></i><i
                style:background={t.colors.surface}
              ></i>
            </span>
            <span class="main">
              <span class="line" style:background={t.colors.text} style:width="60%"></span>
              <span class="line" style:background={t.colors.secondary} style:width="40%"></span>
              <span class="mbtn" style:background={t.colors.accent}></span>
              <span class="mterm" style:background={t.terminal.background}>
                {#each [1, 2, 3, 4, 5, 6] as n}<b style:background={t.terminal.ansi[n]}></b>{/each}
              </span>
            </span>
          </button>
        {:else}
          <div class="prev"></div>
        {/if}
        <div class="tinfo">
          <div class="tname" title={e.label}>{e.label}</div>
          <span class="tag">{e.base}</span>
          {#if active === e.name}<span class="tag act">Active</span>{/if}
        </div>
        <div class="tact">
          {#if !e.error}
            <button class="btn sm" disabled={active === e.name && mode !== 'system'} onclick={() => useTheme(e.name)}>
              {active === e.name && mode !== 'system' ? 'In use' : 'Use'}
            </button>
          {/if}
          {#if !e.builtin}<button class="btn sm ghost" onclick={() => editTheme(e.name)}>Edit</button>{/if}
          {#if !e.error}<button class="btn sm ghost" onclick={() => duplicate(e.name, e.builtin)}>
              Duplicate
            </button>{/if}
          {#if !e.builtin}<button class="btn sm ghost danger" onclick={() => deleteTheme(e.name)}>Delete</button>{/if}
        </div>
      </div>
    {/each}
  </div>

  <p class="hint helpbox">
    Theme files live in the themes folder as <span class="mono">Name.json</span>. A file has a
    <span class="mono">base</span>
    ("dark" or "light"), optional
    <span class="mono">colors</span>, <span class="mono">terminal</span> colours (including 16
    <span class="mono">ansi</span>
    entries) and <span class="mono">fonts</span>. Anything you leave out is filled in from the base palette. Changes to
    files in the folder are picked up automatically.
  </p>

  <!-- ===================== Fonts ===================== -->
  <h2 class="sec">Fonts</h2>
  <div class="card">
    <div class="row top fonts">
      <div class="field grow">
        <label for="f-ui">Interface font</label>
        <input
          id="f-ui"
          class="input"
          list="dl-ui"
          value={app.settings.uiFont ?? ''}
          placeholder="Theme default"
          onchange={(e) => fontCommit('uiFont', e)}
          autocomplete="off"
          spellcheck="false"
        />
        <datalist id="dl-ui">
          {#each uiOptions as f}<option value={f}></option>{/each}
        </datalist>
      </div>
      <div class="field size">
        <label for="f-uis">Size</label>
        <input
          id="f-uis"
          class="input"
          type="number"
          min="10"
          max="20"
          step="1"
          value={app.settings.uiFontSize || ''}
          placeholder="13"
          onchange={(e) => sizeCommit('uiFontSize', 10, 20, e)}
        />
      </div>
    </div>
    <div
      class="sample"
      style:font-family={fam(app.settings.uiFont ?? '', 'var(--font-ui)')}
      style:font-size="{app.settings.uiFontSize || 13}px"
    >
      The quick brown fox jumps over the lazy dog 0123456789
    </div>

    <div class="row top fonts" style="margin-top:14px">
      <div class="field grow">
        <label for="f-term">Terminal font</label>
        <input
          id="f-term"
          class="input"
          list="dl-term"
          value={app.settings.termFont ?? ''}
          placeholder="Theme default"
          onchange={(e) => fontCommit('termFont', e)}
          autocomplete="off"
          spellcheck="false"
        />
        <datalist id="dl-term">
          {#each termOptions as f}<option value={f}></option>{/each}
        </datalist>
      </div>
      <div class="field size">
        <label for="f-terms">Size</label>
        <input
          id="f-terms"
          class="input"
          type="number"
          min="8"
          max="32"
          step="1"
          value={app.settings.termFontSize || ''}
          placeholder="14"
          onchange={(e) => sizeCommit('termFontSize', 8, 32, e)}
        />
      </div>
    </div>
    <div
      class="sample mono"
      style:font-family={fam(app.settings.termFont ?? '', 'var(--font-term)')}
      style:font-size="{app.settings.termFontSize || 14}px"
    >
      $ ls -la ~/projects &amp;&amp; echo "iIl1 O0o {'{}'} [] -&gt; =&gt; !="
    </div>
    <p class="hint" style="margin-top:8px">
      Leave a font empty to use the theme's font, or the default. Type any font installed on this computer, or pick one
      from the list.
    </p>
  </div>

  <div class="card" style="margin-top:12px">
    <div class="row fonthead">
      <div class="grow">
        <h3 style="margin:0">Your fonts</h3>
        <span class="hint">
          Font files (.ttf, .otf, .woff, .woff2) placed in the fonts folder show up here automatically.
        </span>
      </div>
      <button class="btn" onclick={addFont}>Add font file…</button>
      <button class="btn" onclick={() => openFolder('fonts')}>Open fonts folder</button>
    </div>
    {#if !installed.length}
      <p class="muted" style="margin:10px 0 0">No custom fonts yet.</p>
    {:else}
      <ul class="fontlist">
        {#each installed as f}
          <li>
            <span class="fn" style:font-family={fam(f, 'var(--font-ui)')}>{f}</span>
            <span class="muted fw">
              {app.fonts
                .filter((x) => x.family === f)
                .map((x) => x.weight + (x.style === 'italic' ? ' italic' : ''))
                .join(', ')}
            </span>
            <button class="btn sm ghost" onclick={() => saveSettings({ termFont: f })}>Use in terminal</button>
            <button class="btn sm ghost" onclick={() => saveSettings({ uiFont: f })}>Use in interface</button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</div>

<!-- ===================== Editor modal ===================== -->
{#if ed}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={edKey}>
    <div class="modal wide editor" role="dialog" aria-modal="true" aria-label="Theme editor" use:focusName>
      <header>
        <span class="grow">{ed.isNew ? 'New theme' : 'Edit theme'}</span>
      </header>
      <div class="body">
        <div class="row top head">
          <div class="field grow">
            <label for="te-name">Name</label>
            <input
              id="te-name"
              class="input nm"
              bind:value={ed.name}
              readonly={!ed.isNew}
              placeholder="My theme"
              autocomplete="off"
              spellcheck="false"
            />
          </div>
          <div class="field" style="width:140px">
            <label for="te-base">Base</label>
            <select
              id="te-base"
              class="input"
              value={parsed.ok ? (parsed.doc.base ?? 'dark') : 'dark'}
              disabled={!parsed.ok}
              onchange={(e) => setBase(e.currentTarget.value)}
            >
              <option value="dark">Dark</option>
              <option value="light">Light</option>
            </select>
          </div>
        </div>

        <div class="tabs-inline" role="tablist">
          <button
            role="tab"
            class:on={ed.tab === 'visual'}
            aria-selected={ed.tab === 'visual'}
            onclick={() => ed && (ed.tab = 'visual')}
          >
            Colours
          </button>
          <button
            role="tab"
            class:on={ed.tab === 'json'}
            aria-selected={ed.tab === 'json'}
            onclick={() => ed && (ed.tab = 'json')}
          >
            JSON
          </button>
        </div>

        <div class="split">
          <div class="pane">
            {#if ed.tab === 'json'}
              <textarea
                class="input jsonbox mono"
                bind:value={ed.text}
                spellcheck="false"
                aria-label="Theme JSON"
                wrap="off"></textarea>
              {#if !parsed.ok}<div class="err selectable" role="alert">Invalid JSON: {parsed.err}</div>{:else}<div
                  class="hint"
                >
                  Looks good. Unknown colour keys or malformed colours are reported when you save.
                </div>{/if}
            {:else if !parsed.ok}
              <div class="err selectable" role="alert">
                The JSON has an error, so the colour editor is unavailable: {parsed.err}
              </div>
              <button class="btn" style="margin-top:8px" onclick={() => ed && (ed.tab = 'json')}>
                Fix in JSON tab
              </button>
            {:else}
              {#each COLOR_GROUPS as g}
                <h4 class="grp">{g.title}</h4>
                {#each g.items as [k, label]}
                  {@const v = colorVal(k)}
                  {@const set = colorSet(k)}
                  <div class="crow">
                    <input
                      class="pick"
                      type="color"
                      value={v.slice(0, 7)}
                      aria-label={label}
                      onchange={(e) => pickerCommit(e, v, (x) => setColor(k, x))}
                    />
                    <span class="clabel" title={k}>{label}</span>
                    <input
                      class="input mono hex"
                      value={v}
                      aria-label="{label} hex"
                      maxlength="9"
                      spellcheck="false"
                      onchange={(e) => hexCommit(e, true, (x) => setColor(k, x), v)}
                    />
                    <button
                      class="btn sm ghost rst"
                      disabled={!set}
                      onclick={() => resetColor(k)}
                      aria-label="Reset {label}"
                      title="Reset to base value"
                    >
                      Reset
                    </button>
                  </div>
                {/each}
              {/each}

              <h4 class="grp">Terminal</h4>
              {#each TERM_COLORS as [k, label]}
                {@const v = termVal(k)}
                <div class="crow">
                  <input
                    class="pick"
                    type="color"
                    value={v.slice(0, 7)}
                    aria-label={'Terminal ' + label}
                    onchange={(e) => pickerCommit(e, v, (x) => setTerm(k, x))}
                  />
                  <span class="clabel">{label}</span>
                  <input
                    class="input mono hex"
                    value={v}
                    aria-label="Terminal {label} hex"
                    maxlength="9"
                    spellcheck="false"
                    onchange={(e) => hexCommit(e, true, (x) => setTerm(k, x), v)}
                  />
                  <button
                    class="btn sm ghost rst"
                    disabled={!termSet(k)}
                    onclick={() => resetTerm(k)}
                    aria-label="Reset terminal {label}"
                    title="Reset to default"
                  >
                    Reset
                  </button>
                </div>
              {/each}

              <h4 class="grp">
                Terminal palette
                <button class="btn sm ghost" disabled={!ansiSet} onclick={resetAnsi}>Reset palette</button>
              </h4>
              <div class="ansi">
                {#each res?.terminal.ansi ?? [] as c, i}
                  <div class="acell">
                    <input
                      class="pick"
                      type="color"
                      value={c.slice(0, 7)}
                      aria-label={ANSI_NAMES[i]}
                      onchange={(e) => pickerCommit(e, c, (x) => setAnsi(i, x.slice(0, 7)))}
                    />
                    <input
                      class="input mono hex"
                      value={c}
                      aria-label="{ANSI_NAMES[i]} hex"
                      maxlength="7"
                      spellcheck="false"
                      onchange={(e) => hexCommit(e, false, (x) => setAnsi(i, x), c)}
                    />
                    <span class="muted aname">{ANSI_NAMES[i]}</span>
                  </div>
                {/each}
              </div>
            {/if}
          </div>

          <div class="pvwrap" aria-hidden="true">
            <div class="muted pvt">Preview</div>
            {#if res}
              <div class="pv" style={pvStyle}>
                <div class="pv-side">
                  <i class="sel"></i><i></i><i></i>
                </div>
                <div class="pv-main">
                  <div class="pv-h">Hosts</div>
                  <div class="pv-card">
                    <div class="pv-t">production-web-01</div>
                    <div class="pv-s">deploy@10.0.4.21</div>
                    <div class="pv-d">last used 2 hours ago</div>
                    <div class="pv-btns">
                      <span class="pv-btn pri">Connect</span>
                      <span class="pv-btn">Edit</span>
                      <span class="pv-dots"><b class="d"></b><b class="w"></b><b class="s"></b></span>
                    </div>
                  </div>
                  <div class="pv-term">
                    <div>
                      <span class="g">deploy@web</span>:<span class="b">~</span>$ ls
                      <span class="sl">selected</span><span class="cur"> </span>
                    </div>
                    <div class="pv-pal">
                      {#each res.terminal.ansi as c}<b style:background={c}></b>{/each}
                    </div>
                  </div>
                </div>
              </div>
            {/if}
          </div>
        </div>

        {#if ed.error}<div class="err selectable" role="alert" style="margin-top:8px">{ed.error}</div>{/if}
      </div>
      <footer>
        <span class="hint grow">Ctrl+S to save</span>
        <button class="btn" onclick={() => (ed = null)}>Cancel</button>
        <button class="btn" disabled={ed.busy} onclick={() => saveTheme(false)}>Save</button>
        <button class="btn primary" disabled={ed.busy} onclick={() => saveTheme(true)}>
          {ed.busy ? 'Saving…' : 'Save and use'}
        </button>
      </footer>
    </div>
  </div>
{/if}

<style>
  .sec {
    font-size: 1.1em;
    font-weight: 600;
    margin: 22px 0 10px;
  }
  .sec:first-of-type {
    margin-top: 4px;
  }

  .modes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: 8px;
  }
  .mode {
    display: grid;
    grid-template-columns: auto 1fr;
    column-gap: 8px;
    align-items: start;
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    padding: 10px 12px;
    cursor: pointer;
  }
  .mode:hover {
    background: var(--surface-hover);
  }
  .mode.on {
    border-color: var(--accent);
    background: var(--surface-active);
  }
  .mode:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .mname {
    font-weight: 600;
  }
  .mhint {
    grid-column: 2;
    font-size: 0.88em;
  }
  .sysrow {
    margin-top: 14px;
  }
  .sysrow .field {
    margin-bottom: 0;
  }

  .gallery {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
    gap: 12px;
    margin-top: 10px;
  }
  .tcard {
    background: var(--surface);
    border: 1px solid var(--outline);
    border-radius: var(--radius);
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .tcard.on {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .tcard.bad {
    border-color: var(--danger);
  }
  .prev {
    display: flex;
    height: 92px;
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    overflow: hidden;
    padding: 0;
    cursor: pointer;
    width: 100%;
    text-align: left;
  }
  .bad-prev {
    padding: 8px;
    overflow: auto;
    font-size: 0.88em;
    cursor: default;
    background: var(--panel);
  }
  .prev .side {
    flex: none;
    width: 30%;
    border-right: 1px solid;
    padding: 6px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .prev .side i {
    display: block;
    height: 7px;
    border-radius: 2px;
  }
  .prev .main {
    flex: 1;
    padding: 7px 8px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  .prev .line {
    display: block;
    height: 5px;
    border-radius: 2px;
  }
  .prev .mbtn {
    display: block;
    width: 28px;
    height: 8px;
    border-radius: 3px;
    margin: 1px 0;
  }
  .prev .mterm {
    display: flex;
    gap: 3px;
    align-items: center;
    padding: 4px 5px;
    border-radius: 3px;
    margin-top: auto;
  }
  .prev .mterm b {
    width: 9px;
    height: 6px;
    border-radius: 1px;
    display: block;
  }
  .tinfo {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .tname {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
    min-width: 0;
  }
  .tag.act {
    color: var(--accent);
    border-color: var(--accent);
  }
  .tact {
    display: flex;
    flex-wrap: wrap;
    gap: 2px;
    margin: 0 -4px -2px;
  }
  .helpbox {
    max-width: 760px;
    margin-top: 12px;
    line-height: 1.5;
  }

  .fonts {
    align-items: flex-start;
  }
  .fonts .size {
    width: 90px;
    flex: none;
  }
  .sample {
    padding: 10px 12px;
    background: var(--panel);
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .fonthead {
    align-items: center;
    gap: 8px;
  }
  .fontlist {
    list-style: none;
    padding: 0;
    margin: 10px 0 0;
  }
  .fontlist li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 0;
    border-top: 1px solid var(--outline);
  }
  .fn {
    flex: 1;
    min-width: 0;
    font-size: 1.1em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .fw {
    font-size: 0.85em;
  }

  /* editor */
  .editor {
    width: min(1020px, 96vw);
  }
  .editor .body {
    max-height: min(78vh, 760px);
    overflow: auto;
  }
  .head .field {
    margin-bottom: 8px;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 300px;
    gap: 18px;
    align-items: start;
  }
  @media (max-width: 860px) {
    .split {
      grid-template-columns: 1fr;
    }
  }
  .grp {
    margin: 14px 0 6px;
    font-size: 0.92em;
    color: var(--secondary);
    font-weight: 600;
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .grp:first-child {
    margin-top: 0;
  }
  .crow {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) 96px 56px;
    gap: 8px;
    align-items: center;
    padding: 2px 0;
  }
  .clabel {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hex {
    padding: 3px 6px;
    font-size: 0.92em;
  }
  .pick {
    width: 32px;
    height: 26px;
    padding: 0;
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    background: none;
    cursor: pointer;
  }
  .rst {
    visibility: visible;
  }
  .rst:disabled {
    visibility: hidden;
  }
  .ansi {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 4px 14px;
  }
  .acell {
    display: grid;
    grid-template-columns: 32px 76px minmax(0, 1fr);
    gap: 8px;
    align-items: center;
  }
  .aname {
    font-size: 0.85em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .jsonbox {
    width: 100%;
    height: 420px;
    resize: vertical;
    white-space: pre;
    tab-size: 2;
    line-height: 1.45;
  }

  .pvwrap {
    position: sticky;
    top: 0;
  }
  .pvt {
    font-size: 0.85em;
    margin-bottom: 6px;
  }
  .pv {
    display: flex;
    height: 340px;
    border: 1px solid var(--pv-outline);
    border-radius: var(--radius);
    overflow: hidden;
    background: var(--pv-window);
    color: var(--pv-text);
    font-size: 12px;
  }
  .pv-side {
    flex: none;
    width: 52px;
    background: var(--pv-panel);
    border-right: 1px solid var(--pv-outline);
    padding: 8px 6px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .pv-side i {
    display: block;
    height: 8px;
    border-radius: 3px;
    background: var(--pv-surface);
  }
  .pv-side i.sel {
    background: var(--pv-active);
  }
  .pv-main {
    flex: 1;
    min-width: 0;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .pv-h {
    font-weight: 700;
    font-size: 14px;
  }
  .pv-card {
    background: var(--pv-surface);
    border: 1px solid var(--pv-outline);
    border-radius: 8px;
    padding: 8px 10px;
  }
  .pv-t {
    font-weight: 600;
  }
  .pv-s {
    color: var(--pv-secondary);
  }
  .pv-d {
    color: var(--pv-dim);
    font-size: 11px;
  }
  .pv-btns {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 8px;
  }
  .pv-btn {
    padding: 2px 9px;
    border-radius: 5px;
    border: 1px solid var(--pv-outline);
    background: var(--pv-hover);
  }
  .pv-btn.pri {
    background: var(--pv-accent);
    color: var(--pv-onaccent);
    border-color: var(--pv-accent);
  }
  .pv-dots {
    margin-left: auto;
    display: flex;
    gap: 4px;
  }
  .pv-dots b {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    display: block;
  }
  .pv-dots .d {
    background: var(--pv-danger);
  }
  .pv-dots .w {
    background: var(--pv-warning);
  }
  .pv-dots .s {
    background: var(--pv-success);
  }
  .pv-term {
    margin-top: auto;
    background: var(--pv-tbg);
    color: var(--pv-tfg);
    border-radius: 6px;
    padding: 8px;
    font-family: var(--font-term);
    font-size: 11px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .pv-term .g {
    color: var(--pv-success);
  }
  .pv-term .b {
    color: var(--pv-accent);
  }
  .pv-term .sl {
    background: var(--pv-tsel);
  }
  .pv-term .cur {
    background: var(--pv-tcur);
    display: inline-block;
    width: 6px;
  }
  .pv-pal {
    display: grid;
    grid-template-columns: repeat(8, 1fr);
    gap: 2px;
  }
  .pv-pal b {
    height: 10px;
    border-radius: 2px;
    display: block;
  }
</style>
