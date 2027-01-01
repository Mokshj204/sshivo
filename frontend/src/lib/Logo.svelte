<script lang="ts">
  let { size = 22 }: { size?: number } = $props()
</script>

<!-- The Sshivo mark: two mirrored S shapes. The left one follows the text colour, the right one is the brand red. -->
<svg class="logo" width={size} height={Math.round((size * 160) / 192)} viewBox="32 48 192 160" aria-hidden="true">
  <g fill="none" stroke-width="32">
    <path
      class="l"
      transform="translate(256 0) scale(-1 1)"
      d="M202.21 77.65 A32 32 0 1 0 176 128 A32 32 0 1 1 144 160"
    />
    <path class="r" d="M202.21 77.65 A32 32 0 1 0 176 128 A32 32 0 1 1 144 160" />
  </g>
</svg>

<style>
  .logo {
    flex: none;
    display: block;
  }
  .l {
    stroke: var(--text);
  }
  .r {
    stroke: #e63b2e;
  }
  :global(html[data-base='dark']) .r {
    stroke: #ff5c4d;
  }
</style>
