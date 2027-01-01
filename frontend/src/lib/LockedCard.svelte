<script lang="ts">
  import { requestVault } from './store.svelte'

  let { what }: { what: string } = $props()
</script>

<div class="page">
  <div class="locked">
    <svg
      viewBox="0 0 24 24"
      width="42"
      height="42"
      fill="none"
      stroke="currentColor"
      stroke-width="1.5"
      aria-hidden="true"
    >
      <path d="M8 10.5V7a4 4 0 0 1 8 0v3.5" stroke-linecap="round" />
      <rect x="5" y="10.5" width="14" height="10" rx="2.4" />
      <path d="M12 14.5v2.5" stroke-linecap="round" />
    </svg>
    <h2>{what} are locked</h2>
    <p class="muted">They are encrypted in your vault, together with your keys and passwords.</p>
    <button class="btn primary" onclick={requestVault}>Unlock vault</button>
  </div>
</div>

<style>
  .locked {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    padding: 12vh 20px 0;
    text-align: center;
    color: var(--secondary);
  }
  .locked h2 {
    margin: 8px 0 0;
    color: var(--text);
  }
  .locked p {
    margin: 0 0 10px;
  }
</style>
