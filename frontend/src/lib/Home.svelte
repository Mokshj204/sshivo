<script lang="ts">
  import Logo from './Logo.svelte'
  import LockedCard from './LockedCard.svelte'
  import { api } from './api'
  import { app, libraryLocked, saveSettings, type Section } from './store.svelte'
  import HostsView from './views/HostsView.svelte'
  import KeysView from './views/KeysView.svelte'
  import SnippetsView from './views/SnippetsView.svelte'
  import ForwardsView from './views/ForwardsView.svelte'
  import KnownHostsView from './views/KnownHostsView.svelte'
  import CloudView from './views/CloudView.svelte'
  import ThemesView from './views/ThemesView.svelte'
  import SettingsView from './views/SettingsView.svelte'

  const items: { id: Section; label: string; icon: string }[] = [
    { id: 'hosts', label: 'Hosts', icon: '▤' },
    { id: 'keys', label: 'Keys & vault', icon: '⚿' },
    { id: 'snippets', label: 'Snippets', icon: '❯' },
    { id: 'forwards', label: 'Port forwarding', icon: '⇄' },
    { id: 'known', label: 'Known hosts', icon: '✓' },
    { id: 'cloud', label: 'Cloud import', icon: '☁' },
    { id: 'themes', label: 'Themes & fonts', icon: '◐' },
    { id: 'settings', label: 'Settings', icon: '⚙' },
  ]

  const collapsed = $derived(app.settings.sidebarCollapsed)

  async function toggleVault() {
    if (app.vault.unlocked) await api.LockVault()
    else app.vaultModal = true
  }

  // What is inside the vault, and how to call it while that is locked.
  const inVault: Partial<Record<Section, string>> = {
    hosts: 'Your hosts',
    snippets: 'Your snippets',
    forwards: 'Your port forwardings',
    known: 'Your known hosts',
  }
  const locked = $derived(libraryLocked() ? inVault[app.section] : undefined)
</script>

<div class="home">
  <nav class:collapsed>
    {#if app.settings.tabLayout !== 'vertical'}
      <div class="brand">
        <Logo size={24} />
        {#if !collapsed}<span>Sshivo</span>{/if}
      </div>
    {:else if !collapsed}
      <div class="navtitle">Manage</div>
    {/if}
    {#each items as it}
      <button class="nav" class:on={app.section === it.id} onclick={() => (app.section = it.id)} title={it.label}>
        <span class="ic">{it.icon}</span>
        {#if !collapsed}<span>{it.label}</span>{/if}
      </button>
    {/each}
    <div class="spacer"></div>
    {#if app.update.phase === 'ready'}
      <button
        class="nav update"
        onclick={() => (app.section = 'settings')}
        title="Update to {app.update.version} is ready"
      >
        <span class="ic">↑</span>
        {#if !collapsed}<span>Update ready</span>{/if}
      </button>
    {/if}
    <button
      class="nav"
      onclick={toggleVault}
      title={app.vault.unlocked ? 'Lock vault' : app.vault.exists ? 'Unlock vault' : 'Create vault'}
    >
      <span class="ic">
        <svg
          viewBox="0 0 24 24"
          width="18"
          height="18"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          {#if app.vault.unlocked}
            <path d="M8 10.5V7a4 4 0 0 1 7.6-1.7" />
          {:else}
            <path d="M8 10.5V7a4 4 0 0 1 8 0v3.5" />
          {/if}
          <rect x="5" y="10.5" width="14" height="10" rx="2.4" fill="currentColor" fill-opacity=".16" />
          <circle cx="12" cy="14.6" r="1.35" fill="currentColor" stroke="none" />
          <path d="M12 15.6v2.4" />
        </svg>
      </span>
      {#if !collapsed}<span>
          {app.vault.unlocked ? 'Vault unlocked' : app.vault.exists ? 'Vault locked' : 'Create vault'}
        </span>{/if}
    </button>
    <button class="nav" onclick={() => (app.palette = true)} title="Command palette (Ctrl+K)">
      <span class="ic">⌕</span>{#if !collapsed}<span>Search <kbd>Ctrl K</kbd></span>{/if}
    </button>
    <button class="nav" onclick={() => saveSettings({ sidebarCollapsed: !collapsed })} title="Collapse sidebar">
      <span class="ic">{collapsed ? '»' : '«'}</span>
    </button>
  </nav>

  <main>
    {#if locked}<LockedCard what={locked} />
    {:else if app.section === 'hosts'}<HostsView />
    {:else if app.section === 'keys'}<KeysView />
    {:else if app.section === 'snippets'}<SnippetsView />
    {:else if app.section === 'forwards'}<ForwardsView />
    {:else if app.section === 'known'}<KnownHostsView />
    {:else if app.section === 'cloud'}<CloudView />
    {:else if app.section === 'themes'}<ThemesView />
    {:else if app.section === 'settings'}<SettingsView />
    {/if}
  </main>
</div>

<style>
  .home {
    display: flex;
    height: 100%;
  }
  nav {
    width: 208px;
    flex: none;
    background: var(--panel);
    border-right: 1px solid var(--outline);
    padding: 10px 8px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  nav.collapsed {
    width: 52px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 10px 14px;
    font-weight: 700;
    font-size: 1.1em;
    letter-spacing: 0.02em;
  }
  .navtitle {
    padding: 6px 10px 8px;
    font-size: 0.72em;
    letter-spacing: 0.09em;
    text-transform: uppercase;
    color: var(--dim);
    font-weight: 600;
  }
  .nav {
    display: flex;
    align-items: center;
    gap: 10px;
    background: none;
    border: 0;
    padding: 7px 10px;
    border-radius: 6px;
    color: var(--secondary);
    cursor: pointer;
    text-align: left;
  }
  .nav:hover {
    background: var(--surface-hover);
    color: var(--text);
  }
  .nav.on {
    background: var(--surface-active);
    color: var(--text);
  }
  .nav.update {
    color: var(--accent);
  }
  .ic {
    width: 18px;
    text-align: center;
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  nav.collapsed .nav {
    justify-content: center;
    padding: 8px 0;
  }
  main {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    background: var(--window);
  }
</style>
