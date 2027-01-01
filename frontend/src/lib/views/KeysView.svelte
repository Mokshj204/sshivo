<script lang="ts">
  import { api, errText } from '../api'
  import { app, confirmDialog, inputDialog, refresh, saveSettings, toast } from '../store.svelte'
  import type { KeyInfo, RemovableDrive } from '../types'

  // ---------- helpers ----------

  async function guard(fn: () => Promise<void>) {
    try {
      await fn()
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  const fmtDate = (sec: number) => (sec ? new Date(sec * 1000).toLocaleDateString() : '')

  async function copy(text: string, what: string) {
    try {
      await api.ClipboardSet(text)
      toast(what + ' copied', 'ok')
    } catch (e) {
      toast(errText(e), 'error')
    }
  }

  function focusFirst(node: HTMLElement) {
    setTimeout(() => node.querySelector<HTMLElement>('input:not([type=file]),textarea')?.focus(), 30)
  }

  // ---------- keys ----------

  let expanded = $state('')
  const sshHosts = $derived(app.hosts.filter((h) => h.kind === 'ssh'))

  async function rename(k: KeyInfo) {
    const name = await inputDialog('Rename key', k.name, 'Key name')
    if (!name?.trim() || name.trim() === k.name) return
    await guard(async () => {
      await api.RenameKey(k.id, name.trim())
      await refresh()
    })
  }

  async function remove(k: KeyInfo) {
    const used = app.hosts.filter((h) => h.keyId === k.id).length
    const msg = used
      ? `"${k.name}" is used by ${used} host${used === 1 ? '' : 's'}. They will no longer have a key to authenticate with. This cannot be undone.`
      : `"${k.name}" will be permanently removed from the vault.`
    if (!(await confirmDialog('Delete key?', msg, 'Delete', true))) return
    await guard(async () => {
      await api.DeleteKey(k.id)
      await refresh()
    })
  }

  // ---------- generate ----------

  let genOpen = $state(false)
  let gen = $state({ name: '', kind: 'ed25519', bits: 3072, pass: '' })
  let genBusy = $state(false)
  let genErr = $state('')

  const BITS: Record<string, number[]> = { ed25519: [], rsa: [2048, 3072, 4096], ecdsa: [256, 384, 521] }

  function openGen() {
    gen = { name: '', kind: 'ed25519', bits: 3072, pass: '' }
    genErr = ''
    genOpen = true
  }
  function pickKind(kind: string) {
    gen.kind = kind
    gen.bits = kind === 'rsa' ? 3072 : kind === 'ecdsa' ? 256 : 0
  }
  async function generate() {
    if (genBusy) return
    if (!gen.name.trim()) {
      genErr = 'Give the key a name.'
      return
    }
    genBusy = true
    genErr = ''
    try {
      await api.GenerateKey(gen.kind, gen.kind === 'ed25519' ? 0 : Number(gen.bits), gen.name.trim(), gen.pass)
      await refresh()
      genOpen = false
      toast('Key generated', 'ok')
    } catch (e) {
      genErr = errText(e)
    } finally {
      genBusy = false
    }
  }

  // ---------- security key (FIDO2) ----------

  let skOpen = $state(false)
  let sk = $state({ name: '', alg: 'ed25519', resident: false })
  let skBusy = $state(false)
  let skErr = $state('')
  let skStatus = $state<{
    available: boolean
    error?: string
    devices: { path: string; product: string; manufacturer: string }[]
  } | null>(null)

  function openSk() {
    sk = { name: '', alg: 'ed25519', resident: false }
    skErr = ''
    skStatus = null
    skOpen = true
    void refreshSk()
  }
  async function refreshSk() {
    try {
      skStatus = await api.SecurityKeyStatus()
    } catch (e) {
      skErr = errText(e)
    }
  }
  async function createSk() {
    if (skBusy) return
    if (!sk.name.trim()) {
      skErr = 'Give the key a name.'
      return
    }
    skBusy = true
    skErr = ''
    try {
      await api.GenerateSecurityKey(sk.name.trim(), sk.alg, sk.resident, 'ssh:')
      await refresh()
      skOpen = false
      toast('Security key created. Deploy its public key to your servers.', 'ok')
    } catch (e) {
      skErr = errText(e)
    } finally {
      skBusy = false
    }
  }
  async function cancelSk() {
    await api.CancelSecurityKey()
  }

  // ---------- import ----------

  let impOpen = $state(false)
  let imp = $state({ name: '', pem: '', path: '', pass: '' })
  let impBusy = $state(false)
  let impErr = $state('')

  function openImp() {
    imp = { name: '', pem: '', path: '', pass: '' }
    impErr = ''
    impOpen = true
  }
  async function browseImport() {
    try {
      const p = await api.PickKeyFile()
      if (p) {
        imp.path = p
        if (!imp.name.trim()) imp.name = p.split(/[\\/]/).pop() ?? ''
      }
    } catch (e) {
      impErr = errText(e)
    }
  }
  async function doImport() {
    if (impBusy) return
    if (!imp.pem.trim() && !imp.path.trim()) {
      impErr = 'Paste a private key or choose a key file.'
      return
    }
    impBusy = true
    impErr = ''
    try {
      // pasted text wins over a file path so the two never conflict
      await api.ImportKey(
        imp.name.trim(),
        imp.pem.trim() ? imp.pem : '',
        imp.pem.trim() ? '' : imp.path.trim(),
        imp.pass,
      )
      await refresh()
      impOpen = false
      toast('Key imported', 'ok')
    } catch (e) {
      impErr = errText(e)
    } finally {
      impBusy = false
    }
  }

  // ---------- deploy ----------

  let depKey = $state<KeyInfo | null>(null)
  let depHost = $state('')
  let depBusy = $state(false)
  let depErr = $state('')

  function openDeploy(k: KeyInfo) {
    depKey = k
    depHost = sshHosts[0]?.id ?? ''
    depErr = ''
  }
  async function deploy() {
    if (!depKey || !depHost || depBusy) return
    depBusy = true
    depErr = ''
    try {
      await api.DeployKey(depKey.id, depHost)
      const h = app.hosts.find((x) => x.id === depHost)
      toast(`Public key added to ${h?.label ?? 'host'}`, 'ok')
      depKey = null
    } catch (e) {
      depErr = errText(e)
    } finally {
      depBusy = false
    }
  }

  // shared Enter / Escape handling for the three key modals
  function modalKey(e: KeyboardEvent, close: () => void, submit: () => void, multiline = false) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      close()
    } else if (e.key === 'Enter') {
      const t = e.target as HTMLElement
      if (t.tagName === 'BUTTON' || t.tagName === 'SELECT') return
      if (t.tagName === 'TEXTAREA' && !(multiline && (e.ctrlKey || e.metaKey))) return
      e.preventDefault()
      submit()
    }
  }

  // ---------- vault ----------

  let chOpen = $state(false)
  let ch = $state({ old: '', next: '', again: '' })
  let chBusy = $state(false)
  let chErr = $state('')

  function openChange() {
    ch = { old: '', next: '', again: '' }
    chErr = ''
    chOpen = true
  }
  async function changePassword() {
    if (chBusy) return
    if (ch.next.length < 8) {
      chErr = 'The new master password must be at least 8 characters.'
      return
    }
    if (ch.next !== ch.again) {
      chErr = 'The new passwords do not match.'
      return
    }
    chBusy = true
    chErr = ''
    try {
      await api.ChangeVaultPassword(ch.old, ch.next)
      chOpen = false
      toast('Master password changed', 'ok')
    } catch (e) {
      chErr = errText(e)
    } finally {
      chBusy = false
    }
  }

  async function lockNow() {
    await guard(async () => {
      await api.LockVault()
      await refresh()
    })
  }

  async function setRemember(on: boolean) {
    await guard(async () => {
      await api.RememberVault(on)
      // Go persists the flag too, but the status payload does not carry it; keep app.settings in step.
      await saveSettings({ rememberVault: on })
    })
  }

  async function setAutoLock(v: number) {
    const m = Number.isFinite(v) && v > 0 ? Math.min(Math.floor(v), 1440) : 0
    if (m === (app.settings.autoLockMinutes || 0)) return
    await saveSettings({ autoLockMinutes: m })
  }

  // ---------- recovery key ----------

  let rec = $state({ open: false, code: '', drives: [] as RemovableDrive[], saved: '', error: '' })

  async function refreshDrives() {
    rec.drives = (await api.RemovableDrives()) ?? []
  }

  async function makeRecovery() {
    if (app.vault.hasRecovery) {
      const ok = await confirmDialog(
        'Replace the recovery key?',
        'The old recovery key stops working as soon as the new one is made. Update or destroy the old USB copy.',
        'Make a new one',
      )
      if (!ok) return
    }
    await guard(async () => {
      const code = await api.CreateRecoveryKey()
      rec = { open: true, code, drives: [], saved: '', error: '' }
      await refreshDrives()
      await refresh()
    })
  }

  async function saveTo(dir: string) {
    rec.error = ''
    try {
      rec.saved = await api.SaveRecoveryFile(rec.code, dir)
    } catch (e) {
      rec.error = errText(e)
    }
  }

  async function saveToFolder() {
    const dir = await api.PickFolder()
    if (dir) await saveTo(dir)
  }

  function closeRecovery() {
    rec = { open: false, code: '', drives: [], saved: '', error: '' }
  }

  async function removeRecovery() {
    const ok = await confirmDialog(
      'Remove the recovery key?',
      'Any USB drive holding the old key will stop working. If you then forget the master password, the vault cannot be opened.',
      'Remove',
      true,
    )
    if (!ok) return
    await guard(async () => {
      await api.RemoveRecoveryKey()
      await refresh()
      toast('Recovery key removed', 'ok')
    })
  }

  async function resetVault() {
    if (
      !(await confirmDialog(
        'Delete the vault?',
        app.vault.unlocked
          ? 'This permanently deletes every stored key, saved password and cloud credential. Your hosts stay, but they are no longer encrypted. This cannot be undone.'
          : 'The vault is locked, so this permanently deletes everything in it: hosts, groups, snippets, keys, passwords and cloud credentials. Unlock it first if you want to keep your hosts. This cannot be undone.',
        'Delete vault',
        true,
      ))
    )
      return
    await guard(async () => {
      await api.ResetVault()
      await refresh()
      toast('Vault deleted', 'ok')
    })
  }
</script>

<div class="page">
  <h1>Keys &amp; vault</h1>
  <p class="sub">Hosts, private keys and saved passwords are encrypted in the vault with your master password.</p>

  <!-- ===================== Keys ===================== -->
  <h2 class="sec">Keys</h2>

  {#if !app.vault.exists}
    <div class="card lockcard">
      <div>
        <h3>No vault yet</h3>
        <p class="muted" style="margin:0">
          Create a vault to encrypt your hosts, and to store SSH keys and host passwords.
        </p>
      </div>
      <button class="btn primary" onclick={() => (app.vaultModal = true)}>Create vault</button>
    </div>
  {:else if !app.vault.unlocked}
    <div class="card lockcard">
      <div>
        <h3>Vault is locked</h3>
        <p class="muted" style="margin:0">Unlock it to see, add or use your keys.</p>
      </div>
      <button class="btn primary" onclick={() => (app.vaultModal = true)}>Unlock vault</button>
    </div>
  {:else}
    <div class="toolbar">
      <button class="btn primary" onclick={openGen}>Generate key</button>
      <button class="btn" onclick={openSk}>Security key…</button>
      <button class="btn" onclick={openImp}>Import key</button>
    </div>

    {#if !app.keys.length}
      <div class="empty">
        <div style="font-size:1.1em;color:var(--secondary)">No keys yet</div>
        <p>Generate a new key pair or import an existing private key.</p>
      </div>
    {:else}
      <div class="list">
        {#each app.keys as k (k.id)}
          <div class="keyitem">
            <div class="item">
              <div class="grow">
                <div class="name">{k.name}</div>
                <div class="fp muted mono selectable">{k.fingerprint}</div>
              </div>
              {#if k.hardware}<span class="tag" title="The private key stays on your security key">hardware</span>{/if}
              <span class="tag">{k.type}</span>
              {#if fmtDate(k.created)}<span class="muted date">{fmtDate(k.created)}</span>{/if}
              <div class="actions">
                <button class="btn sm" onclick={() => copy(k.publicKey, 'Public key')}>Copy public key</button>
                <button
                  class="btn sm ghost"
                  disabled={!sshHosts.length}
                  title={sshHosts.length ? 'Add this key to a server' : 'Add an SSH host first'}
                  onclick={() => openDeploy(k)}
                >
                  Deploy…
                </button>
                <button
                  class="btn sm ghost"
                  onclick={() => (expanded = expanded === k.id ? '' : k.id)}
                  aria-expanded={expanded === k.id}
                >
                  {expanded === k.id ? 'Hide' : 'Show'}
                </button>
                <button class="btn sm ghost" onclick={() => rename(k)}>Rename</button>
                <button class="btn sm ghost danger" onclick={() => remove(k)} aria-label="Delete {k.name}">
                  Delete
                </button>
              </div>
            </div>
            {#if expanded === k.id}
              <div class="pub">
                <div class="label">Public key</div>
                <pre class="mono selectable">{k.publicKey}</pre>
              </div>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  {/if}

  <!-- ===================== Vault ===================== -->
  <h2 class="sec">Vault</h2>
  <div class="card vault">
    <div class="row status">
      <span class="dot" class:ok={app.vault.unlocked} class:wait={app.vault.exists && !app.vault.unlocked}></span>
      <b>{!app.vault.exists ? 'No vault' : app.vault.unlocked ? 'Unlocked' : 'Locked'}</b>
      <span class="spacer"></span>
      {#if app.vault.exists && app.vault.unlocked}
        <button class="btn sm" onclick={lockNow}>Lock now</button>
      {:else if app.vault.exists}
        <button class="btn sm primary" onclick={() => (app.vaultModal = true)}>Unlock</button>
      {:else}
        <button class="btn sm primary" onclick={() => (app.vaultModal = true)}>Create vault</button>
      {/if}
    </div>

    {#if app.vault.exists}
      <div class="vrow">
        <div class="grow">
          <div>Master password</div>
          <div class="hint">Re-encrypts the vault with a new password. Needs the vault unlocked.</div>
        </div>
        <button class="btn" disabled={!app.vault.unlocked} onclick={openChange}>Change master password…</button>
      </div>

      <div class="vrow">
        <div class="grow">
          <label class="check" style="margin:0">
            <input
              type="checkbox"
              checked={!!app.settings.rememberVault}
              onchange={(e) => setRemember(e.currentTarget.checked)}
            />
            Remember on this device
          </label>
          <div class="hint">
            Keeps the vault key in the operating system keychain so the vault unlocks automatically when Sshivo starts.
            Less safe: any program running on your account could read it there.
          </div>
        </div>
      </div>

      <div class="vrow">
        <div class="grow">
          <label for="kv-auto">Auto-lock after inactivity (minutes)</label>
          <div class="hint">0 means never lock automatically.</div>
        </div>
        <input
          id="kv-auto"
          class="input"
          style="width:90px"
          type="number"
          min="0"
          max="1440"
          value={app.settings.autoLockMinutes ?? 0}
          onchange={(e) => setAutoLock(e.currentTarget.valueAsNumber)}
        />
      </div>

      <div class="vrow">
        <div class="grow">
          <div>
            Recovery key {#if app.vault.hasRecovery}<span class="tag">set</span>{:else}<span class="tag">
                not set
              </span>{/if}
          </div>
          <div class="hint">
            A code on a USB drive that unlocks the vault if you forget the master password. Keep the drive somewhere
            safe, away from this computer. Making a new one replaces the old one.
          </div>
        </div>
        {#if app.vault.hasRecovery}
          <button class="btn danger sm" disabled={!app.vault.unlocked} onclick={removeRecovery}>Remove</button>
        {/if}
        <button class="btn" disabled={!app.vault.unlocked} onclick={makeRecovery}>
          {app.vault.hasRecovery ? 'Make a new one…' : 'Create recovery key…'}
        </button>
      </div>

      <div class="vrow last">
        <div class="grow">
          <div>Delete vault</div>
          <div class="hint">
            Removes the vault with all keys and saved passwords. Hosts are kept only if it is unlocked.
          </div>
        </div>
        <button class="btn danger" onclick={resetVault}>Delete vault…</button>
      </div>
    {/if}
  </div>
</div>

<!-- ===================== Recovery key modal ===================== -->
{#if rec.open}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="modal-back"
    onkeydown={(e) => {
      if (e.key === 'Escape') closeRecovery()
    }}
  >
    <div class="modal" role="dialog" aria-modal="true" aria-label="Recovery key">
      <header>Your recovery key</header>
      <div class="body">
        <p class="muted" style="margin-top:0">
          This code is shown <b>only now</b>. Anyone who has it and this computer's vault file can open your vault, so
          treat it like a password.
        </p>
        <div class="card selectable mono" style="font-size:15px;letter-spacing:.04em;word-break:break-all;padding:12px">
          {rec.code}
        </div>
        <div class="row" style="margin:10px 0">
          <button class="btn sm" onclick={() => copy(rec.code, 'Recovery code')}>Copy code</button>
        </div>

        <h3 style="margin:14px 0 6px">Save it to a USB drive</h3>
        {#if rec.drives.length}
          {#each rec.drives as d}
            <div class="row" style="margin-bottom:4px">
              <span class="grow">{d.name}</span>
              <button class="btn sm primary" onclick={() => saveTo(d.path)}>Save here</button>
            </div>
          {/each}
        {:else}
          <div class="muted">No USB drive detected. Plug one in and press Refresh, or choose a folder yourself.</div>
        {/if}
        <div class="row" style="margin-top:8px">
          <button class="btn sm" onclick={refreshDrives}>Refresh</button>
          <button class="btn sm" onclick={saveToFolder}>Choose folder…</button>
        </div>
        {#if rec.saved}<div class="ok selectable" style="margin-top:10px">Saved to {rec.saved}</div>{/if}
        {#if rec.error}<div class="err selectable" style="margin-top:10px">{rec.error}</div>{/if}
      </div>
      <footer>
        <button class="btn primary" onclick={closeRecovery}>{rec.saved ? 'Done' : 'Close without saving'}</button>
      </footer>
    </div>
  </div>
{/if}

<!-- ===================== Generate modal ===================== -->
{#if genOpen}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={(e) => modalKey(e, () => (genOpen = false), generate)}>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Generate key" use:focusFirst>
      <header>Generate key</header>
      <div class="body">
        <div class="field">
          <label for="kg-name">Name</label>
          <input id="kg-name" class="input" bind:value={gen.name} placeholder="e.g. Work laptop" autocomplete="off" />
        </div>
        <div class="row top">
          <div class="field grow">
            <label for="kg-type">Type</label>
            <select id="kg-type" class="input" value={gen.kind} onchange={(e) => pickKind(e.currentTarget.value)}>
              <option value="ed25519">Ed25519 (recommended)</option>
              <option value="rsa">RSA</option>
              <option value="ecdsa">ECDSA</option>
            </select>
          </div>
          {#if BITS[gen.kind].length}
            <div class="field" style="width:130px">
              <label for="kg-bits">{gen.kind === 'rsa' ? 'Bits' : 'Curve (bits)'}</label>
              <select id="kg-bits" class="input" bind:value={gen.bits}>
                {#each BITS[gen.kind] as b}<option value={b}>{b}</option>{/each}
              </select>
            </div>
          {/if}
        </div>
        <div class="field">
          <label for="kg-pass">Passphrase (optional)</label>
          <input id="kg-pass" class="input" type="password" bind:value={gen.pass} autocomplete="new-password" />
          <span class="hint">Protects the private key itself, in addition to the vault.</span>
        </div>
        {#if genErr}<div class="err selectable" role="alert">{genErr}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (genOpen = false)}>Cancel</button>
        <button class="btn primary" disabled={genBusy} onclick={generate}>
          {genBusy ? 'Generating…' : 'Generate'}
        </button>
      </footer>
    </div>
  </div>
{/if}

<!-- ===================== Security key modal ===================== -->
{#if skOpen}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="modal-back"
    onkeydown={(e) =>
      modalKey(
        e,
        () => {
          if (!skBusy) skOpen = false
        },
        createSk,
      )}
  >
    <div class="modal" role="dialog" aria-modal="true" aria-label="Create security key" use:focusFirst>
      <header>Create a key on a security key</header>
      <div class="body">
        <p class="muted" style="margin-top:0">
          The private key is created inside a FIDO2 hardware key (YubiKey, Nitrokey, ...) and never leaves it. Every
          sign-in needs the key plugged in and touched. Your servers need OpenSSH 8.2 or newer.
        </p>
        {#if skStatus && !skStatus.available}
          <div class="err selectable" role="alert">Security key support is not available: {skStatus.error}</div>
        {:else if skStatus}
          <div class="field">
            <span class="label">Detected</span>
            {#if skStatus.devices.length}
              {#each skStatus.devices as d}
                <div class="mono">{d.product || d.path}{d.manufacturer ? ' - ' + d.manufacturer : ''}</div>
              {/each}
            {:else}
              <div class="muted">
                No security key found. Plug it in, then <button class="btn sm ghost" onclick={refreshSk}>
                  look again
                </button>
              </div>
            {/if}
          </div>
        {/if}
        <div class="field">
          <label for="ks-name">Name</label>
          <input id="ks-name" class="input" bind:value={sk.name} placeholder="e.g. YubiKey 5" autocomplete="off" />
        </div>
        <div class="field">
          <label for="ks-alg">Type</label>
          <select id="ks-alg" class="input" bind:value={sk.alg}>
            <option value="ed25519">Ed25519 (needs a recent key, firmware 5.2.3+)</option>
            <option value="ecdsa">ECDSA P-256 (works with every FIDO2 key)</option>
          </select>
        </div>
        <label class="check">
          <input type="checkbox" bind:checked={sk.resident} />
          Discoverable (resident) key, stored on the device itself
        </label>
        <span class="hint">
          Uses one of the key's limited slots. Leave off unless you want to recover it from the device later.
        </span>
        <p class="hint">
          If your key has a PIN, Sshivo will ask for it. Windows Hello can also appear in the list, but most servers
          will not accept it.
        </p>
        {#if skErr}<div class="err selectable" role="alert">{skErr}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (skBusy ? cancelSk() : (skOpen = false))}>
          {skBusy ? 'Stop waiting' : 'Cancel'}
        </button>
        <button class="btn primary" disabled={skBusy || (skStatus ? !skStatus.available : false)} onclick={createSk}>
          {skBusy ? 'Waiting for touch…' : 'Create key'}
        </button>
      </footer>
    </div>
  </div>
{/if}

<!-- ===================== Import modal ===================== -->
{#if impOpen}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={(e) => modalKey(e, () => (impOpen = false), doImport, true)}>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Import key" use:focusFirst>
      <header>Import private key</header>
      <div class="body">
        <div class="field">
          <label for="ki-name">Name</label>
          <input id="ki-name" class="input" bind:value={imp.name} placeholder="Imported key" autocomplete="off" />
        </div>
        <div class="field">
          <label for="ki-file">Key file</label>
          <div class="row">
            <input
              id="ki-file"
              class="input mono grow"
              bind:value={imp.path}
              placeholder="~/.ssh/id_ed25519"
              spellcheck="false"
              disabled={!!imp.pem.trim()}
            />
            <button class="btn" onclick={browseImport} disabled={!!imp.pem.trim()}>Browse…</button>
          </div>
        </div>
        <div class="field">
          <label for="ki-pem">Or paste the private key</label>
          <textarea
            id="ki-pem"
            class="input mono"
            rows="7"
            bind:value={imp.pem}
            placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
            spellcheck="false"
            autocomplete="off"></textarea>
          <span class="hint">Pasted text takes priority over the file. Ctrl+Enter to import.</span>
        </div>
        <div class="field">
          <label for="ki-pass">Passphrase (if the key is encrypted)</label>
          <input id="ki-pass" class="input" type="password" bind:value={imp.pass} autocomplete="off" />
        </div>
        {#if impErr}<div class="err selectable" role="alert">{impErr}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (impOpen = false)}>Cancel</button>
        <button class="btn primary" disabled={impBusy} onclick={doImport}>{impBusy ? 'Importing…' : 'Import'}</button>
      </footer>
    </div>
  </div>
{/if}

<!-- ===================== Deploy modal ===================== -->
{#if depKey}
  {@const dk = depKey}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={(e) => modalKey(e, () => (depKey = null), deploy)}>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Deploy key">
      <header>Deploy "{dk.name}"</header>
      <div class="body">
        <p class="muted" style="margin-top:0">
          Adds the public key to <span class="mono">~/.ssh/authorized_keys</span> on the chosen server so you can sign in
          with it. Sshivo connects to the host to do this, so it may ask you to authenticate.
        </p>
        <div class="field">
          <label for="kd-host">Host</label>
          <select id="kd-host" class="input" bind:value={depHost}>
            {#each sshHosts as h}<option value={h.id}>{h.label} ({h.address})</option>{/each}
          </select>
        </div>
        {#if depErr}<div class="err selectable" role="alert">{depErr}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (depKey = null)}>Cancel</button>
        <button class="btn primary" disabled={depBusy || !depHost} onclick={deploy}>
          {depBusy ? 'Deploying…' : 'Deploy'}
        </button>
      </footer>
    </div>
  </div>
{/if}

<!-- ===================== Change password modal ===================== -->
{#if chOpen}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-back" onkeydown={(e) => modalKey(e, () => (chOpen = false), changePassword)}>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Change master password" use:focusFirst>
      <header>Change master password</header>
      <div class="body">
        <div class="field">
          <label for="kc-old">Current password</label>
          <input id="kc-old" class="input" type="password" bind:value={ch.old} autocomplete="current-password" />
        </div>
        <div class="field">
          <label for="kc-new">New password</label>
          <input id="kc-new" class="input" type="password" bind:value={ch.next} autocomplete="new-password" />
          <span class="hint">At least 8 characters.</span>
        </div>
        <div class="field">
          <label for="kc-again">Repeat new password</label>
          <input id="kc-again" class="input" type="password" bind:value={ch.again} autocomplete="new-password" />
        </div>
        {#if chErr}<div class="err selectable" role="alert">{chErr}</div>{/if}
      </div>
      <footer>
        <button class="btn" onclick={() => (chOpen = false)}>Cancel</button>
        <button class="btn primary" disabled={chBusy || !ch.old || !ch.next} onclick={changePassword}>
          {chBusy ? 'Changing…' : 'Change password'}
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
  .lockcard {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  .lockcard h3 {
    margin-bottom: 2px;
  }
  .keyitem {
    border-bottom: 1px solid var(--outline);
  }
  .keyitem:last-child {
    border-bottom: 0;
  }
  .list .keyitem .item {
    border-bottom: 0;
  }
  .name {
    font-weight: 600;
  }
  .fp {
    font-size: 0.85em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .date {
    font-size: 0.85em;
  }
  .actions {
    display: flex;
    gap: 2px;
  }
  .pub {
    padding: 4px 14px 12px;
  }
  .pub pre {
    margin: 4px 0 0;
    padding: 8px 10px;
    background: var(--panel);
    border: 1px solid var(--outline);
    border-radius: var(--radius-sm);
    white-space: pre-wrap;
    word-break: break-all;
    font-size: 0.88em;
  }
  .vault {
    padding: 6px 16px;
  }
  .status {
    padding: 10px 0;
    border-bottom: 1px solid var(--outline);
  }
  .vrow {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 12px 0;
    border-bottom: 1px solid var(--outline);
  }
  .vrow.last {
    border-bottom: 0;
  }
  textarea.input {
    resize: vertical;
  }
</style>
