<script lang="ts">
  import { api, errText } from './api'
  import { app, confirmDialog, refresh, toast, vaultDialogClosed } from './store.svelte'
  import type { RecoveryFile } from './types'

  let pw = $state('')
  let pw2 = $state('')
  let remember = $state(false)
  $effect(() => {
    if (app.vaultModal) remember = !!app.settings.rememberVault
  })
  let busy = $state(false)
  let error = $state('')

  const creating = $derived(!app.vault.exists)

  // Recovery mode: unlock with the USB recovery key instead of the master password.
  let recovering = $state(false)
  let code = $state('')
  let found = $state<RecoveryFile[]>([])
  let note = $state('')

  function close() {
    app.vaultModal = false
    pw = pw2 = error = code = note = ''
    recovering = false
    vaultDialogClosed()
  }

  async function startRecovery() {
    recovering = true
    error = note = ''
    found = (await api.FindRecoveryFiles()) ?? []
    const first = found.find((f) => f.matches)
    if (first) await useFile(first.path)
    else
      note =
        'No recovery key found on a connected USB drive. Plug it in and press Look again, choose the file, or type the code.'
  }

  async function lookAgain() {
    found = (await api.FindRecoveryFiles()) ?? []
    note = found.length ? '' : 'Still no recovery key on any USB drive.'
    const first = found.find((f) => f.matches)
    if (first) await useFile(first.path)
  }

  async function useFile(path: string) {
    try {
      code = await api.ReadRecoveryFile(path)
      note = 'Recovery key loaded. Choose a new master password below.'
      error = ''
    } catch (e) {
      error = errText(e)
    }
  }

  async function chooseFile() {
    const p = await api.PickRecoveryFile()
    if (p) await useFile(p)
  }

  async function recover() {
    error = ''
    if (!code.trim()) return (error = 'Enter or load the recovery code.')
    if (pw.length < 8) return (error = 'The new master password needs at least 8 characters.')
    if (pw !== pw2) return (error = 'Passwords do not match.')
    busy = true
    try {
      await api.RecoverVault(code, pw)
      await refresh()
      toast('Vault recovered. Your new master password is set.', 'ok')
      close()
    } catch (e) {
      error = errText(e)
    } finally {
      busy = false
    }
  }

  async function submit() {
    error = ''
    if (creating) {
      if (pw.length < 8) return (error = 'Use at least 8 characters.')
      if (pw !== pw2) return (error = 'Passwords do not match.')
    }
    busy = true
    try {
      if (creating) await api.CreateVault(pw)
      else await api.UnlockVault(pw)
      if (remember !== !!app.settings.rememberVault) await api.RememberVault(remember)
      await refresh()
      toast(creating ? 'Vault created' : 'Vault unlocked', 'ok')
      close()
    } catch (e) {
      error = errText(e)
    } finally {
      busy = false
    }
  }

  async function reset() {
    if (
      !(await confirmDialog(
        'Delete the vault?',
        'Everything in it is permanently erased: hosts, groups, snippets, keys, passwords and cloud credentials. Nobody can read them without the master password. This cannot be undone.',
        'Delete vault',
        true,
      ))
    )
      return
    await api.ResetVault()
    await refresh()
    pw = pw2 = ''
  }

  function focus(n: HTMLElement) {
    setTimeout(() => n.querySelector('input')?.focus(), 30)
  }
</script>

{#if app.vaultModal}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="modal-back"
    style="z-index:260"
    onkeydown={(e) => {
      if (e.key === 'Enter') void (recovering ? recover() : submit())
      if (e.key === 'Escape') close()
    }}
  >
    {#if recovering}
      <div class="modal" use:focus>
        <header>Recover vault with USB key</header>
        <div class="body">
          <p class="muted" style="margin-top:0">
            Plug in the USB drive that holds <span class="mono">sshivo-recovery.key</span>. Your saved keys and
            passwords stay as they are; only the master password changes.
          </p>
          {#if note}<div class="muted selectable" style="margin-bottom:8px">{note}</div>{/if}
          {#if found.length > 1}
            <div class="field">
              <div class="label">Recovery files found</div>
              {#each found as f}
                <button class="btn sm" style="margin-bottom:4px" onclick={() => useFile(f.path)}>
                  {f.drive}{f.matches ? '' : ' (different vault)'}
                </button>
              {/each}
            </div>
          {/if}
          <div class="row" style="margin-bottom:10px">
            <button class="btn sm" onclick={lookAgain}>Look again</button>
            <button class="btn sm" onclick={chooseFile}>Choose file…</button>
          </div>
          <div class="field">
            <label for="vault-code">Recovery code</label>
            <input
              id="vault-code"
              class="input mono"
              bind:value={code}
              autocomplete="off"
              spellcheck="false"
              placeholder="XXXX-XXXX-XXXX-…"
            />
          </div>
          <div class="field">
            <label for="vault-new">New master password</label>
            <input id="vault-new" class="input" type="password" bind:value={pw} autocomplete="off" />
          </div>
          <div class="field">
            <label for="vault-new2">Confirm new master password</label>
            <input id="vault-new2" class="input" type="password" bind:value={pw2} autocomplete="off" />
          </div>
          {#if error}<div class="err selectable">{error}</div>{/if}
        </div>
        <footer>
          <button
            class="btn"
            style="margin-right:auto"
            onclick={() => {
              recovering = false
              error = ''
            }}
          >
            Back
          </button>
          <button class="btn" onclick={close}>Cancel</button>
          <button class="btn primary" disabled={busy || !code || !pw} onclick={recover}>Recover vault</button>
        </footer>
      </div>
    {:else}
      <div class="modal" use:focus>
        <header>{creating ? 'Create your vault' : 'Unlock vault'}</header>
        <div class="body">
          <p class="muted" style="margin-top:0">
            {creating
              ? 'The vault stores your hosts, SSH keys, saved passwords and cloud credentials, encrypted with a master password. Nothing leaves this computer.'
              : 'Enter your master password to see your hosts and use saved keys and passwords.'}
          </p>
          <div class="field">
            <label for="vault-pw">Master password</label>
            <input id="vault-pw" class="input" type="password" bind:value={pw} autocomplete="off" />
          </div>
          {#if creating}
            <div class="field">
              <label for="vault-pw2">Confirm master password</label>
              <input id="vault-pw2" class="input" type="password" bind:value={pw2} autocomplete="off" />
              <span class="hint">
                Forgetting it locks you out unless you make a USB recovery key afterwards (Keys &amp; vault → Recovery
                key).
              </span>
            </div>
          {/if}
          <label class="check">
            <input type="checkbox" bind:checked={remember} /> Open automatically on this device (less safe: programs on this
            account could open it too)
          </label>
          {#if error}<div class="err selectable">{error}</div>{/if}
        </div>
        <footer>
          {#if !creating}
            {#if app.vault.hasRecovery}<button class="btn" onclick={startRecovery}>Recover with USB key…</button>{/if}
            <button class="btn danger" style="margin-right:auto" onclick={reset}>Delete vault…</button>
          {/if}
          <button class="btn" onclick={close}>Cancel</button>
          <button class="btn primary" disabled={busy || !pw} onclick={submit}>
            {creating ? 'Create vault' : 'Unlock'}
          </button>
        </footer>
      </div>
    {/if}
  </div>
{/if}
