<script lang="ts">
  import { api } from './api'
  import { app } from './store.svelte'
</script>

{#if app.fido.active}
  <div class="back" role="alertdialog" aria-live="assertive" aria-label="Security key">
    <div class="box">
      <div class="pulse" aria-hidden="true"></div>
      <div class="msg">{app.fido.message || 'Touch your security key'}</div>
      <div class="sub muted">The light on the key should be blinking.</div>
      <button class="btn" onclick={() => api.CancelSecurityKey()}>Cancel</button>
    </div>
  </div>
{/if}

<style>
  .back {
    position: fixed;
    inset: 0;
    z-index: 90;
    display: grid;
    place-items: center;
    background: var(--overlay);
  }
  .box {
    background: var(--panel);
    border: 1px solid var(--outline);
    border-radius: 12px;
    padding: 26px 32px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    box-shadow: 0 12px 40px var(--shadow);
    max-width: 380px;
    text-align: center;
  }
  .msg {
    font-weight: 600;
  }
  .sub {
    font-size: 0.9em;
    margin-bottom: 6px;
  }
  .pulse {
    width: 34px;
    height: 34px;
    border-radius: 50%;
    background: var(--accent);
    animation: p 1.2s ease-in-out infinite;
  }
  @keyframes p {
    0%,
    100% {
      transform: scale(0.7);
      opacity: 0.55;
    }
    50% {
      transform: scale(1);
      opacity: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse {
      animation: none;
    }
  }
</style>
