<script lang="ts">
  import Terminal from './Terminal.svelte'
  import { closePane, leaves } from './store.svelte'
  import type { PaneNode, TermTab } from './types'

  let { node, tab, visible }: { node: PaneNode; tab: TermTab; visible: boolean } = $props()

  // Panes are rendered as one flat, id-keyed list and positioned from the tree.
  // Nesting components per tree level would destroy (and reconnect) the existing
  // terminal every time it is split or a sibling is closed.
  type Rect = { x: number; y: number; w: number; h: number }
  type Split = Extract<PaneNode, { type: 'split' }>
  type Bar = { n: Split; at: Rect; region: Rect }

  const layout = $derived.by(() => {
    const rects: Record<string, Rect> = {}
    const bars: Bar[] = []
    const walk = (n: PaneNode, r: Rect) => {
      if (n.type === 'leaf') {
        rects[n.id] = r
        return
      }
      if (n.dir === 'row') {
        const w1 = r.w * n.ratio
        walk(n.a, { ...r, w: w1 })
        walk(n.b, { ...r, x: r.x + w1, w: r.w - w1 })
        bars.push({ n, at: { x: r.x + w1, y: r.y, w: 0, h: r.h }, region: r })
      } else {
        const h1 = r.h * n.ratio
        walk(n.a, { ...r, h: h1 })
        walk(n.b, { ...r, y: r.y + h1, h: r.h - h1 })
        bars.push({ n, at: { x: r.x, y: r.y + h1, w: r.w, h: 0 }, region: r })
      }
    }
    walk(node, { x: 0, y: 0, w: 1, h: 1 })
    return { rects, bars }
  })

  const list = $derived(leaves(node))
  let box: HTMLDivElement

  const pct = (v: number) => `${v * 100}%`

  function drag(e: PointerEvent, b: Bar) {
    e.preventDefault()
    const rect = box.getBoundingClientRect()
    const n = b.n
    const move = (ev: PointerEvent) => {
      const r =
        n.dir === 'row'
          ? ((ev.clientX - rect.left) / rect.width - b.region.x) / b.region.w
          : ((ev.clientY - rect.top) / rect.height - b.region.y) / b.region.h
      n.ratio = Math.min(0.9, Math.max(0.1, r))
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }
</script>

<div class="panes" bind:this={box}>
  {#each list as l (l.id)}
    {@const r = layout.rects[l.id]}
    {#if r}
      <div
        class="leaf"
        data-leaf={l.id}
        class:focus={tab.focused === l.id && node.type === 'split'}
        style:left={pct(r.x)}
        style:top={pct(r.y)}
        style:width={pct(r.w)}
        style:height={pct(r.h)}
      >
        <Terminal
          leaf={l}
          {visible}
          focused={tab.focused === l.id}
          onfocus={() => (tab.focused = l.id)}
          onclose={() => closePane(tab, l.id)}
        />
      </div>
    {/if}
  {/each}
  {#each layout.bars as b (b.n.id)}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="bar {b.n.dir === 'row' ? 'horiz' : 'vert'}"
      style:left={b.n.dir === 'row' ? `calc(${pct(b.at.x)} - 1.5px)` : pct(b.at.x)}
      style:top={b.n.dir === 'row' ? pct(b.at.y) : `calc(${pct(b.at.y)} - 1.5px)`}
      style:width={b.n.dir === 'row' ? '3px' : pct(b.at.w)}
      style:height={b.n.dir === 'row' ? pct(b.at.h) : '3px'}
      onpointerdown={(e) => drag(e, b)}
    ></div>
  {/each}
</div>

<style>
  .panes {
    position: relative;
    width: 100%;
    height: 100%;
    overflow: hidden;
  }
  .leaf {
    position: absolute;
    overflow: hidden;
  }
  .leaf.focus::after {
    content: '';
    position: absolute;
    inset: 0;
    border: 1px solid var(--accent);
    pointer-events: none;
    opacity: 0.55;
    z-index: 7;
  }
  .bar {
    position: absolute;
    background: var(--outline);
    z-index: 8;
  }
  .bar.horiz {
    cursor: col-resize;
  }
  .bar.vert {
    cursor: row-resize;
  }
  .bar:hover {
    background: var(--accent);
  }
</style>
