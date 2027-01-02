<script>
  import { onDestroy, untrack } from 'svelte'
  import { api, app, go, link, phone, stem, url } from './app.svelte.js'
  import Direction from './Direction.svelte'
  import Icon from './Icon.svelte'
  import { num, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import Picture from './Picture.svelte'
  import { spreads } from './spread.js'
  import Strip from './Strip.svelte'

  let data = $state.raw(null)
  let error = $state('')
  let mode = $state(localStorage.fit || 'height') // height, width or a zoom factor
  let two = $state(localStorage.two === 'true')
  let wide = $state(Number(localStorage.strip) || 800) // of a webtoon, in pixels
  let sizes = $state.raw([]) // [width, height] of every page, for two at a time
  let failed = $state.raw([])
  let loaded = $state.raw({}) // page -> [width, height]
  let stage = $state()
  let high = $state(0), broad = $state(0) // the size of the stage
  let bars = $state(true) // on a phone a tap hides them
  let menu = $state(null)
  let dragged = $state(null) // page under the finger on the slider
  let strip = $state()
  let session = $state(0) // another strip starts when a file is chosen, not when one follows
  let part = $state(0)

  let path = $derived(app.route.path)
  let way = $derived(data?.direction.chosen || data?.direction.found || 'rtl')
  let vertical = $derived(way === 'vertical')
  let back = $derived(way === 'rtl' ? 1 : -1) // what the left side does
  // Without a page, go on from where the reader stopped.
  let left = $derived(data?.file.reading)
  let start = $derived(left && left.page + 1 < left.pages ? left.page : 0)
  let n = $derived(Math.max(0, Math.min(Number(app.route.n ?? start) || 0, (data?.pages.length ?? 1) - 1)))
  let pairs = $derived(two && !vertical ? spreads(data?.pages.map((_, i) => sizes[i] ?? [0, 0]) ?? []) : null)
  let shown = $derived(pairs?.find((p) => p.includes(n)) ?? [n])
  let src = $derived((i) => url('page', { path: data.file.path, n: i, v: data.file.etag }))

  $effect(() => {
    const p = path
    if (untrack(() => data?.file.path) === p) return // followed, it would ask twice
    data = null
    api('GET', 'archive', { path: p }).then((d) => {
      if (p !== path) return
      ;[data, error, sizes, failed, loaded] = [d, '', [], [], {}]
      part = app.route.n === undefined && start ? d.file.reading.part : 0
      session++
    }, (e) => { if (p === path) error = e.message })
  })
  $effect(() => {
    if (!two || vertical || !data || sizes.length) return
    const p = data.file.path
    api('GET', 'sizes', { path: p }).then((s) => { if (p === path) sizes = s }, () => {})
  })
  $effect(() => {
    shown[0]
    if (vertical) return
    stage?.scrollTo(0, 0)
    strip?.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest', inline: 'center' })
    for (const i of [1, 2]) if (data && shown.at(-1) + i < data.pages.length && i <= shown.length) new Image().src = src(shown.at(-1) + i)
  })
  $effect(() => {
    if (typeof mode === 'string') localStorage.fit = mode
    localStorage.two = two
    localStorage.strip = wide
  })

  // Keep the place, but not of a page opened only to look at it.
  let looking = app.route.n !== undefined
  let unsaved = null
  function save() {
    if (!unsaved) return
    clearTimeout(unsaved.timer)
    api('PUT', 'reading', { path: unsaved.path }, unsaved.at).catch(() => {}) // the next page tries again
    unsaved = null
  }
  $effect(() => {
    const at = { page: vertical ? n : shown.at(-1), pages: data?.pages.length, part: vertical ? part : 0 }
    if (looking || !at.pages || data.file.path !== path) return
    if (unsaved?.path !== path) save()
    clearTimeout(unsaved?.timer)
    unsaved = { path, at, timer: setTimeout(save, 800) }
  })
  onDestroy(save)

  const show = (i) => location.replace(link('read', { path, n: i }))
  const file = (p, i = 0) => { if (p) location.replace(link('read', { path: p, n: i })) }
  function step(d) {
    if (!data) return
    looking = bars = false
    const to = d < 0 ? shown[0] - 1 : shown.at(-1) + 1
    if (to < 0) return
    if (to >= data.pages.length) return file(data.next)
    show(to)
  }
  // The address follows once the strip rests: changing it at every page of a quick
  // swipe is slow, and browsers refuse it after a while.
  let rest
  onDestroy(() => clearTimeout(rest))
  function moved(d, i, p) { // the strip was scrolled, maybe into the next file
    looking = false
    part = p
    if (d.file.path === path && i === n && app.route.n !== undefined) return
    // The route at once too: with the old one the old file would load again.
    app.route = { name: 'read', path: d.file.path, n: i }
    data = d
    clearTimeout(rest)
    rest = setTimeout(() => history.replaceState(history.state, '', link('read', { path: app.route.path, n: app.route.n })), 300)
  }
  // Pages side by side are as high as the higher one.
  let natural = $derived.by(() => {
    const s = shown.map((i) => loaded[i])
    if (!s.length || s.some((x) => !x)) return null
    const h = Math.max(...s.map((x) => x[1]))
    return { h, w: s.reduce((w, x) => w + (x[0] * h) / x[1], 0) }
  })
  let zoom = $derived.by(() => {
    if (!natural || !stage) return 1
    if (mode === 'width') return Math.min(1.5, (broad - 2) / natural.w)
    if (mode === 'height') return Math.min((high - 2) / natural.h, (broad - 2) / natural.w)
    return mode
  })
  // Zoom around the middle of what is visible, like the desktop app.
  function setZoom(z) {
    z = Math.max(0.05, Math.min(8, z))
    const k = z / zoom, s = stage
    const cx = s.scrollLeft + s.clientWidth / 2, cy = s.scrollTop + s.clientHeight / 2
    mode = z
    requestAnimationFrame(() => s.scrollTo(cx * k - s.clientWidth / 2, cy * k - s.clientHeight / 2))
  }
  const larger = (k) => { if (vertical) wide = Math.round(Math.max(240, Math.min(2400, wide * k))); else setZoom(zoom * k) }
  function wheel(e) {
    if (!e.ctrlKey && !e.metaKey) return
    e.preventDefault()
    larger(e.deltaY < 0 ? 1.1 : 1 / 1.1)
  }
  function click(e) { // the sides of the page turn it
    const r = stage.getBoundingClientRect(), x = (e.clientX - r.left) / r.width
    if (x < 0.33) step(back)
    else if (x > 0.67) step(-back)
    else if (phone.current) bars = !bars
  }
  // A swipe turns the page, unless it is larger than the screen.
  let touch = null
  function touchstart(e) {
    const wide = stage && stage.scrollWidth > stage.clientWidth + 2
    touch = vertical || wide || e.touches.length > 1 || visualViewport.scale > 1.05 ? null : e.touches[0]
  }
  function touchend(e) {
    if (!touch) return
    const to = e.changedTouches[0], x = to.clientX - touch.clientX, y = to.clientY - touch.clientY
    touch = null
    if (Math.abs(x) > 50 && Math.abs(x) > 2 * Math.abs(y)) step(x > 0 ? back : -back)
  }
  function jump(i) {
    dragged = null
    looking = false
    if (vertical) { // the strip starts again from there
      app.route = { name: 'read', path, n: i }
      part = 0
      session++
    }
    show(i)
  }
  const full = () => (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => {})
  onDestroy(() => { if (document.fullscreenElement) document.exitFullscreen().catch(() => {}) })
  const more = () => (menu = { title: stem(data.file.name), items: [
    ...(vertical ? [] : [
      { label: 'wholePage', icon: 'img', on: mode === 'height', run: () => (mode = 'height') },
      { label: 'fitWidth', icon: 'rev', on: mode === 'width', run: () => (mode = 'width') },
    ]),
    ...(document.fullscreenEnabled ? [{ label: 'fullScreen', icon: 'eye', on: !!document.fullscreenElement, run: full }] : []),
    ...(data.readonly ? [] : [{ label: 'editPage', icon: 'edit', line: true, run: () => go('archive', { path, edit: n }) }]),
    { label: 'openSeries', icon: 'folder', line: data.readonly, run: leave },
  ] })
  const leave = () => (data ? go('folder', { path: data.dir }) : history.back())
  function keydown(e) {
    if (e.altKey || e.ctrlKey || e.metaKey || e.target.closest('select')) return
    const keys = {
      Escape: leave, '+': () => larger(1.25), '-': () => larger(1 / 1.25),
      ...(!vertical && {
        ArrowRight: () => step(-back), ArrowLeft: () => step(back), PageDown: () => step(1), PageUp: () => step(-1),
        Home: () => show(0), End: () => show(data.pages.length - 1),
        ' ': () => {
          const s = stage
          if (s.scrollTop + s.clientHeight >= s.scrollHeight - 2) step(1)
          else s.scrollBy({ top: s.clientHeight * 0.9, behavior: 'smooth' })
        },
      }),
    }
    if (keys[e.key] && data) { e.preventDefault(); keys[e.key]() }
  }
  const atEnd = (d) => (d < 0 ? shown[0] === 0 : !data || (shown.at(-1) + 1 >= data.pages.length && !data.next))
</script>

<svelte:window onkeydown={keydown} />
<svelte:head><title>{data?.file.name ?? ''} · cbzmanager</title></svelte:head>

<div class={['reader', { bare: !bars }]}>
  {#if phone.current}
    {#if bars}
      <header class="row over">
        <button class="icon plain" onclick={leave} aria-label={t('close')}><Icon name="left" size={22} /></button>
        <div class="grow name">
          <strong>{stem(data?.file.name ?? '')}</strong>
          {#if data?.pages.length}<div class="muted small">{t('page')} {dragged === null ? shown.map((i) => num(i + 1)).join('-') : num(dragged + 1)} {t('of')} {num(data.pages.length)}</div>{/if}
        </div>
        {#if data}<button class="icon plain" onclick={more} aria-label={t('more')}><Icon name="more" size={22} width={3} /></button>{/if}
      </header>
      {#if data}
        <footer class="over col">
          <div class="row" dir={way === 'rtl' ? 'rtl' : 'ltr'}>
            <button class={['icon plain', way]} disabled={!data.prev} onclick={() => file(data.prev)} aria-label={t('previousFile')}><Icon name="first" size={22} /></button>
            <input class="grow" type="range" min="0" max={Math.max(0, data.pages.length - 1)} value={dragged ?? n} oninput={(e) => (dragged = +e.target.value)} onchange={(e) => jump(+e.target.value)} aria-label={t('page')} />
            <button class={['icon plain', way]} disabled={!data.next} onclick={() => file(data.next)} aria-label={t('nextFile')}><Icon name="last" size={22} /></button>
          </div>
          <div class="row">
            {#if !vertical}<button class="grow" aria-pressed={two} onclick={() => (two = !two)}>{t('twoPages')}</button>{/if}
            <Direction {path} value={data.direction} onchange={(direction) => { data = { ...data, direction }; session++ }} />
          </div>
        </footer>
      {/if}
    {/if}
  {:else}
  <header class="row wrap">
    <button class="icon plain" onclick={leave} aria-label={t('close')} title={t('close')}><Icon name="x" /></button>
    <div class="grow name">
      <strong>{data?.file.name ?? ''}</strong>
      {#if data?.pages.length}<div class="muted small">{t('page')} {shown.map((i) => num(i + 1)).join('-')} {t('of')} {num(data.pages.length)}{vertical ? '' : ` · ${data.pages[n].name}`}{loaded[n] ? ` · ${loaded[n][0]} × ${loaded[n][1]}` : ''}</div>{/if}
    </div>
    {#if data && !data.readonly}<a class="button" href={link('archive', { path, edit: n })}><Icon name="edit" /> <span>{t('edit')}</span></a>{/if}
    {#if data}<Direction {path} value={data.direction} onchange={(direction) => { data = { ...data, direction }; session++ }} />{/if}
    {#if !vertical}
      <button class="filter" aria-pressed={two} onclick={() => (two = !two)}>{t('twoPages')}</button>
      <button class="filter" aria-pressed={mode === 'width'} onclick={() => (mode = 'width')}>{t('fitWidth')}</button>
      <button class="filter" aria-pressed={mode === 'height'} onclick={() => (mode = 'height')}>{t('fitHeight')}</button>
      <button class="filter" aria-pressed={mode === 1} onclick={() => setZoom(1)}>100%</button>
    {/if}
    <button class="icon" onclick={() => larger(1 / 1.25)} aria-label={t('zoomOut')}>−</button>
    <span class="percent">{vertical ? `${num(wide)} px` : `${num(zoom * 100)}%`}</span>
    <button class="icon" onclick={() => larger(1.25)} aria-label={t('zoomIn')}>+</button>
  </header>
  {/if}

  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (the keys work everywhere) -->
  <div class="middle" onwheel={wheel} ontouchstart={touchstart} ontouchend={touchend} onclick={() => { if (vertical && phone.current) bars = !bars }}>
    {#if vertical && data?.pages.length}
      {#key session}<Strip first={data} page={n} {part} width={wide} onplace={moved} />{/key}
    {:else}
      <button class="icon side left" onclick={() => step(back)} disabled={atEnd(back)} aria-label={t(back > 0 ? 'next' : 'previous')}><Icon name="left" /></button>
      <div class="stage" bind:this={stage} bind:clientHeight={high} bind:clientWidth={broad} onclick={click}>
        {#if error}<p class="error" role="alert">{error}</p>
        {:else if data && (shown.some((i) => failed.includes(i)) || !data.pages.length)}<p class="muted"><Icon name="warn" size={32} /> {t('pageDamaged')}</p>
        {:else if data}
          <div class={['pages', way]}>
            {#each shown as i (data.file.path + i)}
              <img src={src(i)} alt="{t('page')} {i + 1}" draggable="false" onload={(e) => (loaded = { ...loaded, [i]: [e.target.naturalWidth, e.target.naturalHeight] })}
                onerror={() => (failed = [...failed, i])} style:height={natural ? natural.h * zoom + 'px' : 'auto'} style:visibility={natural ? 'visible' : 'hidden'} />
            {/each}
          </div>
        {/if}
      </div>
      <button class="icon side right" onclick={() => step(-back)} disabled={atEnd(-back)} aria-label={t(back > 0 ? 'previous' : 'next')}><Icon name="right" /></button>
    {/if}
  </div>

  {#if data && !phone.current}
    <div class={['strip', way]} bind:this={strip}>
      <button class="icon turn" disabled={!data.prev} onclick={() => file(data.prev)} title={t('previousFile')} aria-label={t('previousFile')}><Icon name="first" /></button>
      {#if vertical}<progress class="grow" max={data.pages.length} value={n + 1} aria-label={t('page')}></progress>
      {:else}
        {#each data.pages as p, i (i)}
          <button class="mini plain" aria-current={shown.includes(i) ? 'true' : undefined} onclick={() => { looking = false; show(i) }} aria-label="{t('page')} {i + 1}">
            <Picture src={url('thumb', { path: data.file.path, n: i, v: data.file.etag })} ratio="2 / 3" />
          </button>
        {/each}
      {/if}
      <button class="icon turn" disabled={!data.next} onclick={() => file(data.next)} title={t('nextFile')} aria-label={t('nextFile')}><Icon name="last" /></button>
    </div>
  {/if}
</div>
{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .reader { height: 100dvh; display: flex; flex-direction: column; }
  header { padding: 8px 16px; border-bottom: 1px solid var(--line); }
  .name { min-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .percent { width: 48px; text-align: center; font-variant-numeric: tabular-nums; }
  .middle { position: relative; flex: 1; min-height: 0; }
  .stage { height: 100%; overflow: auto; display: grid; place-items: safe center; }
  .pages { display: flex; } .rtl { flex-direction: row-reverse; }
  .pages img { display: block; max-width: none; user-select: none; }
  .stage p { display: flex; align-items: center; gap: 10px; }
  .side { position: absolute; z-index: 2; top: calc(50% - 20px); }
  .left { left: 16px; } .right { right: 24px; }
  .strip { display: flex; align-items: center; gap: 6px; padding: 8px 16px; overflow-x: auto; border-top: 1px solid var(--line); }
  .strip.rtl { flex-direction: row; direction: rtl; } .strip.rtl .turn { transform: scaleX(-1); }
  .mini { flex: none; width: 40px; min-height: 0; padding: 0; border: 2px solid transparent; display: block; opacity: 0.6; content-visibility: auto; contain-intrinsic-size: 40px 60px; }
  .mini[aria-current] { border-color: var(--accent); opacity: 1; }
  :global(.phone) .side { display: none; }
  :global(.phone) .reader { position: fixed; inset: 0; background: #000; user-select: none; -webkit-touch-callout: none; }
  :global(.phone) .stage { overscroll-behavior: none; touch-action: pan-x pan-y pinch-zoom; }
  :global(.phone) .stage p { color: #eceef1; }
  /* Over the page, which does not move when they come and go. */
  .over { position: absolute; left: 0; right: 0; z-index: 3; background: var(--panel); border: 0 solid var(--line); }
  header.over { top: 0; min-height: 60px; padding: 6px 8px; border-bottom-width: 1px; }
  footer.over { bottom: 0; gap: 8px; padding: 8px 12px calc(10px + env(safe-area-inset-bottom)); border-top-width: 1px; }
  .over .rtl { transform: scaleX(-1); }
  .over [aria-pressed='true'] { border-color: var(--accent); color: var(--accent-text); }
  .over :global(select) { flex: 1; }
</style>
