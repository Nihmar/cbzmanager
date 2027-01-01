<script>
  import { onDestroy } from 'svelte'
  import { api, attempt, phone } from './app.svelte.js'
  import { onBack } from './back.js'
  import { gutters, isNeutral, levels, matrix, neutral, svgMatrix } from './colours.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, t } from './i18n.svelte.js'

  // Edits one page, or several in the same way. Nothing is written until the
  // archive is saved: onapply receives the new pictures of each page.
  let { path, pages, total, src, onapply, onclose } = $props()

  let single = $derived(pages.length === 1)
  let tab = $state('size')
  let c = $state(neutral())
  let natural = $state.raw(null)
  let width = $state(0)
  let height = $state(0)
  let locked = $state(true)
  let percent = $state(100)
  let vertical = $state(false)
  let rtl = $state(true)
  let cuts = $state([]) // percent
  let before = $state(false)
  let progress = $state(-1)
  let img = $state()
  let frame = $state()
  let stopped = false
  onDestroy(() => (stopped = true)) // the back gesture, or another file opened

  function loaded(e) {
    if (!single) return
    natural = { w: e.target.naturalWidth, h: e.target.naturalHeight }
    width ||= natural.w
    height ||= natural.h
  }
  function setWidth(v) { width = v; if (locked && v) height = Math.max(1, Math.round((v * natural.h) / natural.w)) }
  function setHeight(v) { height = v; if (locked && v) width = Math.max(1, Math.round((v * natural.w) / natural.h)) }
  function preset(p) { width = Math.max(1, Math.round((natural.w * p) / 100)); height = Math.max(1, Math.round((natural.h * p) / 100)) }

  let resized = $derived(single ? natural && (width !== natural.w || height !== natural.h) : percent !== 100)
  let recoloured = $derived(!isNeutral(c))
  let lines = $derived([...new Set(cuts.filter((x) => x > 0 && x < 100))].sort((a, b) => a - b))
  let changed = $derived(resized || recoloured || lines.length > 0)
  let m = $derived(matrix(c))
  let ready = $derived(changed && progress < 0 && (!single || (width > 0 && height > 0)))

  const sliders = [['brightness', -100, 100], ['contrast', -100, 100], ['saturation', 0, 200], ['gamma', 20, 300], ['red', -100, 100], ['green', -100, 100], ['blue', -100, 100]]
  const presets = {
    yellowed: { ...neutral(), saturation: 0, contrast: 18, brightness: 14 },
    faded: { ...neutral(), contrast: 35, gamma: 80 },
  }

  function addLine(at) {
    // By default in the middle of the largest piece.
    const edges = [0, ...lines, 100]
    let best = 0
    for (let i = 1; i < edges.length; i++) if (edges[i] - edges[i - 1] > edges[best + 1] - edges[best]) best = i - 1
    cuts = [...cuts, at ?? Math.round((edges[best] + edges[best + 1]) / 2)]
  }
  function findGutters() {
    const found = gutters(img, vertical)
    if (found.length) cuts = found.map((x) => Math.round(x * 1000) / 10)
    else cuts = []
    none = !found.length
  }
  let none = $state(false)

  const position = (e) => {
    const r = frame.getBoundingClientRect()
    const x = vertical ? (e.clientX - r.left) / r.width : (e.clientY - r.top) / r.height
    return Math.round(Math.max(0.1, Math.min(99.9, x * 100)) * 10) / 10
  }
  // Dragging moves the nearest line, or draws a new one.
  function down(e) {
    if (tab !== 'split' || e.button) return
    e.preventDefault()
    const at = position(e)
    let i = cuts.findIndex((x) => Math.abs(x - at) < 3)
    if (i < 0) { cuts = [...cuts, at]; i = cuts.length - 1 }
    frame.setPointerCapture(e.pointerId)
    const move = (e) => { cuts[i] = position(e) }
    frame.addEventListener('pointermove', move)
    frame.addEventListener('pointerup', () => frame.removeEventListener('pointermove', move), { once: true })
  }

  async function apply() {
    const change = {
      ...(single ? (resized ? { width, height } : {}) : { percent: resized ? percent : 0 }),
      ...(recoloured ? { matrix: m, gamma: c.gamma / 100 } : {}),
      cuts: lines.map((x) => x / 100), vertical, rightToLeft: vertical && rtl,
    }
    const result = {}
    const todo = [...pages]
    progress = 0
    stopped = false
    let failed = false
    await Promise.all([1, 2, 3, 4].map(async () => {
      for (let p; !stopped && !failed && (p = todo.shift()); ) {
        const r = await attempt(() => api('POST', 'edit/page', { path }, { page: { n: p.n ?? 0, picture: p.picture ?? 0 }, change }))
        if (r) { result[p.id] = r; progress++ } else failed = true
      }
    }))
    progress = -1
    if (!failed && !stopped) onapply(result)
  }
  function close() { if (progress >= 0) stopped = true; else onclose() }
  $effect(() => (phone.current ? onBack(onclose) : undefined))
  const shown = (key, v) => (key === 'gamma' ? num(v / 100, 2) : key === 'saturation' ? `${v}%` : (v > 0 ? '+' : '') + v)
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape') close() }} />

<svg width="0" height="0" aria-hidden="true" class="defs">
  <filter id="colours" color-interpolation-filters="sRGB">
    <feColorMatrix type="matrix" values={svgMatrix(m)} />
    <feComponentTransfer>{#each ['feFuncR', 'feFuncG', 'feFuncB'] as f (f)}<svelte:element this={f} xmlns="http://www.w3.org/2000/svg" type="gamma" exponent={100 / c.gamma} />{/each}</feComponentTransfer>
  </filter>
</svg>

{#snippet overlay()}
  {#each lines as x (x)}<i class={{ vertical }} style={vertical ? `left:${x}%` : `top:${x}%`}><b>{num(x, 1)}%</b></i>{/each}
{/snippet}

<Header title={single ? `${t('editPage')} ${pages[0].name}` : `${t('editTogether')}: ${count(pages.length, 'page', 'pages')}`} sub={natural && single ? `${natural.w} × ${natural.h}` : t('livePreview')} />

<div class="split">
  <div class="grow stage">
    {#if single}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class={['frame', { cutting: tab === 'split' }]} bind:this={frame} onpointerdown={down}>
        <img bind:this={img} src={src(pages[0], false)} alt={pages[0].name} draggable="false" onload={loaded} style:filter={recoloured && !before ? 'url(#colours)' : ''} />
        {@render overlay()}
      </div>
    {:else}
      <div class="grid">
        {#each pages as p (p.id)}
          <div class="frame"><img src={src(p, true)} alt={p.name} loading="lazy" style:filter={recoloured && !before ? 'url(#colours)' : ''} />{@render overlay()}</div>
        {/each}
      </div>
    {/if}
  </div>

  <aside class="panel col">
    <div class="row tabs">
      {#each [['size', 'dimensions', resized], ['colour', 'colours', recoloured], ['split', 'cut', lines.length]] as [k, label, on] (k)}
        <button class="filter grow" aria-pressed={tab === k} onclick={() => (tab = k)}>{t(label)}{on ? ' •' : ''}</button>
      {/each}
    </div>

    {#if tab === 'size'}
      {#if single && natural}
        <div class="row">
          <label class="field grow">{t('width')} <input type="number" min="1" max="16383" bind:value={() => width, setWidth} /></label>
          <label class="field grow">{t('height')} <input type="number" min="1" max="16383" bind:value={() => height, setHeight} /></label>
        </div>
        <label class="check"><input type="checkbox" bind:checked={locked} onchange={() => locked && setWidth(width)} /> {t('keepRatio')}</label>
        <div class="row wrap">{#each [50, 75, 100, 150, 200] as p (p)}<button onclick={() => preset(p)}>{p}%</button>{/each}</div>
        <p>{natural.w} × {natural.h} → <strong>{num(width || 0)} × {num(height || 0)}</strong></p>
        {#if width > natural.w}<p class="muted small">{t('enlargeHint')}</p>{/if}
      {:else if !single}
        <label class="field">{t('scale')}: {percent}% <input type="range" min="10" max="200" bind:value={percent} /></label>
      {/if}
    {:else if tab === 'colour'}
      {#each sliders as [k, lo, hi] (k)}
        <label class="slider"><span>{t('c_' + k)}</span><span class="num">{shown(k, c[k])}</span><input type="range" min={lo} max={hi} bind:value={c[k]} /></label>
      {/each}
      <div class="row wrap">
        {#each ['gray', 'sepia', 'invert'] as k (k)}<button class="filter" aria-pressed={c[k]} onclick={() => (c[k] = !c[k])}>{t('c_' + k)}</button>{/each}
      </div>
      <h3>{t('presets')}</h3>
      <div class="row wrap">
        {#each Object.keys(presets) as k (k)}<button onclick={() => (c = { ...presets[k] })}>{t('p_' + k)}</button>{/each}
        {#if single}<button class="filter" aria-pressed={!!c.auto} onclick={() => (c.auto = c.auto ? null : levels(img))}>{t('autoLevels')}</button>{/if}
      </div>
      <div class="row">
        <button class="grow" disabled={!recoloured} onpointerdown={() => (before = true)} onpointerup={() => (before = false)} onpointerleave={() => (before = false)}
          onkeydown={(e) => { if (e.key === ' ') before = true }} onkeyup={() => (before = false)}>{t('holdBefore')}</button>
        <button disabled={!recoloured} onclick={() => (c = neutral())}>{t('clear')}</button>
      </div>
    {:else}
      <fieldset><legend>{t('cutDirection')}</legend>
        <label class="check"><input type="radio" bind:group={vertical} value={false} /> {t('cutAcross')}</label>
        <label class="check"><input type="radio" bind:group={vertical} value={true} /> {t('cutDown')}</label>
      </fieldset>
      {#each cuts as _, i (i)}
        <div class="row end"><label class="field grow">{t('line')} {i + 1}, {t(vertical ? 'fromLeft' : 'fromTop')} <input type="number" min="0.1" max="99.9" step="0.1" bind:value={cuts[i]} /></label>
          <button class="icon" onclick={() => (cuts = cuts.filter((_, k) => k !== i))} aria-label="{t('removeLine')} {i + 1}"><Icon name="x" /></button></div>
      {/each}
      <div class="row wrap"><button onclick={() => addLine()}><Icon name="plus" /> {t('addLine')}</button>
        {#if single}<button onclick={findGutters}>{t('findGutters')}</button>{/if}</div>
      {#if none && !cuts.length}<p class="muted small">{t('noGutters')}</p>{/if}
      {#if single}<p class="muted small">{t('dragHint')}</p>{/if}
      {#if vertical}<label class="check"><input type="checkbox" bind:checked={rtl} /> <span>{t('rtl')}<small>{t('rtlHint')}</small></span></label>{/if}
      <p><strong>{num(pages.length)} → {num(pages.length * (lines.length + 1))}</strong> {t('pages')} · {num(total + pages.length * lines.length)} {t('inTotal')}</p>
    {/if}

    {#if progress >= 0}<progress max={pages.length} value={progress}></progress>{/if}
    <div class={phone.current ? 'actions' : 'row'}>
      <button class="primary grow" disabled={!ready} onclick={apply}>{t(progress >= 0 ? 'working' : 'apply')}</button>
      <button onclick={close}>{t('cancel')}</button>
    </div>
    <p class="muted small">{t('applyHint')}</p>
  </aside>
</div>

<style>
  .defs { position: absolute; }
  .split { flex: 1; display: flex; align-items: stretch; min-height: 0; }
  .stage { padding: 18px 24px; display: grid; place-items: start center; }
  .frame { position: relative; overflow: hidden; }
  .frame img { display: block; max-width: 100%; max-height: calc(100vh - 140px); user-select: none; }
  .cutting { cursor: crosshair; touch-action: none; }
  .grid { width: 100%; display: grid; grid-template-columns: repeat(auto-fill, minmax(130px, 1fr)); gap: 14px; align-items: start; }
  .grid img { width: 100%; }
  i { position: absolute; left: 0; right: 0; height: 0; border-top: 2px dashed var(--accent); }
  i.vertical { top: 0; bottom: 0; right: auto; width: 0; height: auto; border-top: 0; border-left: 2px dashed var(--accent); }
  i b { position: absolute; padding: 0 5px; background: var(--accent); color: var(--on-accent); font-size: 11px; font-style: normal; }
  .panel { flex: none; width: 330px; padding: 18px 20px 24px; background: var(--panel); border-left: 1px solid var(--line); gap: 14px; }
  .slider { display: grid; grid-template-columns: 1fr auto; font-size: 13px; }
  .slider input { grid-column: 1 / -1; width: 100%; }
  .end { align-items: flex-end; }
  fieldset { margin: 0; padding: 0; border: 0; display: flex; flex-direction: column; gap: 10px; }
  legend { padding: 0 0 8px; color: var(--muted); font-size: 13px; }
  progress { width: 100%; }
  /* The page stays in sight while the finger is on the controls below it. */
  :global(.phone) .split { display: block; }
  :global(.phone) .stage { position: sticky; top: 60px; z-index: 5; max-height: 46dvh; padding: 8px 16px; overflow-y: auto; background: var(--bg); }
  :global(.phone) .frame img { max-height: calc(46dvh - 16px); }
  :global(.phone) .grid { grid-template-columns: repeat(auto-fill, minmax(80px, 1fr)); gap: 8px; }
  :global(.phone) .panel { width: 100%; padding: 14px 16px 24px; border: 0; }
</style>
