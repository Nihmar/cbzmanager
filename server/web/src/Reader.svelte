<script>
  import { onDestroy } from 'svelte'
  import { api, app, go, link, url } from './app.svelte.js'
  import Icon from './Icon.svelte'
  import { num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'

  let data = $state.raw(null)
  let error = $state('')
  let mode = $state(localStorage.fit || 'height') // height, width or a zoom factor
  let failed = $state(false)
  let natural = $state(null)
  let stage = $state()
  let strip = $state()

  let path = $derived(app.route.path)
  // Without a page, go on from where the reader stopped.
  let start = $derived(data?.file.reading && data.file.reading.page + 1 < data.file.reading.pages ? data.file.reading.page : 0)
  let n = $derived(Math.max(0, Math.min(Number(app.route.n ?? start) || 0, (data?.pages.length ?? 1) - 1)))
  let src = $derived(data?.pages.length ? url('page', { path, n, v: data.file.etag }) : '')

  $effect(() => {
    const p = path
    if (data?.file.path === p) return
    data = null
    api('GET', 'archive', { path: p }).then((d) => { if (p === path) { data = d; error = '' } }, (e) => { if (p === path) error = e.message })
  })
  $effect(() => {
    src
    failed = false
    natural = null
    stage?.scrollTo(0, 0)
    strip?.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest', inline: 'center' })
    if (data && n + 1 < data.pages.length) new Image().src = url('page', { path, n: n + 1, v: data.file.etag })
  })
  $effect(() => { if (typeof mode === 'string') localStorage.fit = mode })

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
    const at = { page: n, pages: data?.pages.length }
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
    looking = false
    if (n + d < 0) return
    if (n + d >= data.pages.length) return file(data.next)
    show(n + d)
  }
  let zoom = $derived.by(() => {
    if (!natural || !stage) return 1
    if (mode === 'width') return Math.min(1.5, (stage.clientWidth - 2) / natural.w)
    if (mode === 'height') return Math.min((stage.clientHeight - 2) / natural.h, (stage.clientWidth - 2) / natural.w)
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
  function wheel(e) {
    if (!e.ctrlKey && !e.metaKey) return
    e.preventDefault()
    setZoom(zoom * (e.deltaY < 0 ? 1.1 : 1 / 1.1))
  }
  const leave = () => (data ? go('folder', { path: data.dir }) : history.back())
  function keydown(e) {
    if (e.altKey || e.ctrlKey || e.metaKey) return
    const keys = {
      ArrowRight: () => step(1), ArrowLeft: () => step(-1), PageDown: () => step(1), PageUp: () => step(-1),
      Home: () => show(0), End: () => show(data.pages.length - 1), Escape: leave,
      '+': () => setZoom(zoom * 1.25), '-': () => setZoom(zoom / 1.25),
      ' ': () => {
        const s = stage
        if (s.scrollTop + s.clientHeight >= s.scrollHeight - 2) step(1)
        else s.scrollBy({ top: s.clientHeight * 0.9, behavior: 'smooth' })
      },
    }
    if (keys[e.key] && data) { e.preventDefault(); keys[e.key]() }
  }
</script>

<svelte:window onkeydown={keydown} />
<svelte:head><title>{data?.file.name ?? ''} · cbzmanager</title></svelte:head>

<div class="reader">
  <header class="row wrap">
    <button class="icon plain" onclick={leave} aria-label={t('close')} title={t('close')}><Icon name="x" /></button>
    <div class="grow name">
      <strong>{data?.file.name ?? ''}</strong>
      {#if data?.pages.length}<div class="muted small">{t('page')} {num(n + 1)} {t('of')} {num(data.pages.length)} · {data.pages[n].name}{natural ? ` · ${natural.w} × ${natural.h}` : ''}</div>{/if}
    </div>
    {#if data && !data.readonly}<a class="button" href={link('archive', { path, edit: n })}><Icon name="edit" /> {t('edit')}</a>{/if}
    <button class="filter" aria-pressed={mode === 'width'} onclick={() => (mode = 'width')}>{t('fitWidth')}</button>
    <button class="filter" aria-pressed={mode === 'height'} onclick={() => (mode = 'height')}>{t('fitHeight')}</button>
    <button class="filter" aria-pressed={mode === 1} onclick={() => setZoom(1)}>100%</button>
    <button class="icon" onclick={() => setZoom(zoom / 1.25)} aria-label={t('zoomOut')}>−</button>
    <span class="percent">{num(zoom * 100)}%</span>
    <button class="icon" onclick={() => setZoom(zoom * 1.25)} aria-label={t('zoomIn')}>+</button>
  </header>

  <div class="middle">
    <button class="icon side left" onclick={() => step(-1)} disabled={n === 0} aria-label={t('previous')}><Icon name="left" /></button>
    <div class="stage" bind:this={stage} onwheel={wheel}>
      {#if error}<p class="error" role="alert">{error}</p>
      {:else if data && (failed || !data.pages.length)}<p class="muted"><Icon name="warn" size={32} /> {t('pageDamaged')}</p>
      {:else if src}
        <img {src} alt="{t('page')} {n + 1}" onload={(e) => (natural = { w: e.target.naturalWidth, h: e.target.naturalHeight })} onerror={() => (failed = true)}
          style:width={natural ? natural.w * zoom + 'px' : 'auto'} style:visibility={natural ? 'visible' : 'hidden'} />
      {/if}
    </div>
    <button class="icon side right" onclick={() => step(1)} disabled={!data || (n + 1 >= data.pages.length && !data.next)} aria-label={t('next')}><Icon name="right" /></button>
  </div>

  {#if data}
    <div class="strip" bind:this={strip}>
      <button class="icon" disabled={!data.prev} onclick={() => file(data.prev)} title={t('previousFile')} aria-label={t('previousFile')}><Icon name="first" /></button>
      {#each data.pages as p, i (i)}
        <button class="mini plain" aria-current={i === n ? 'true' : undefined} onclick={() => show(i)} aria-label="{t('page')} {i + 1}">
          <Picture src={url('thumb', { path, n: i, v: data.file.etag })} ratio="2 / 3" />
        </button>
      {/each}
      <button class="icon" disabled={!data.next} onclick={() => file(data.next)} title={t('nextFile')} aria-label={t('nextFile')}><Icon name="last" /></button>
    </div>
  {/if}
</div>

<style>
  .reader { height: 100dvh; display: flex; flex-direction: column; }
  header { padding: 8px 16px; border-bottom: 1px solid var(--line); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .percent { width: 48px; text-align: center; font-variant-numeric: tabular-nums; }
  .middle { position: relative; flex: 1; min-height: 0; }
  .stage { height: 100%; overflow: auto; display: grid; place-items: safe center; }
  .stage img { display: block; max-width: none; }
  .stage p { display: flex; align-items: center; gap: 10px; }
  .side { position: absolute; z-index: 2; top: calc(50% - 20px); }
  .left { left: 16px; } .right { right: 24px; }
  .strip { display: flex; align-items: center; gap: 6px; padding: 8px 16px; overflow-x: auto; border-top: 1px solid var(--line); }
  .mini { flex: none; width: 40px; min-height: 0; padding: 0; border: 2px solid transparent; display: block; opacity: 0.6; content-visibility: auto; contain-intrinsic-size: 40px 60px; }
  .mini[aria-current] { border-color: var(--accent); opacity: 1; }
  @media (max-width: 720px) { .side { display: none; } .percent { display: none; } header .icon:not(:first-child) { display: none; } }
</style>
