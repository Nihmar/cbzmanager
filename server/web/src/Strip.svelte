<script>
  import { onMount, tick } from 'svelte'
  import { api, stem, url } from './app.svelte.js'
  import { t } from './i18n.svelte.js'

  // The pages one under the other, without an end: the next file follows by
  // itself. onplace hears which page of which file is in the middle.
  let { first, page, part, width, onplace } = $props()
  let files = $state.raw([]) // { data, sizes }
  let stage = $state()
  let place = { file: 0, page, part }
  let quiet = true // the scrolling is not the user's
  let busy = false
  let ended = $state(false)

  async function add(path, data) {
    data ??= await api('GET', 'archive', { path })
    const sizes = await api('GET', 'sizes', { path }).catch(() => [])
    files = [...files, { data, sizes }]
    await tick()
  }
  const frames = (i) => stage.children[i]?.querySelectorAll('.page') ?? []

  // Where the middle of the window is; at the very end, on the last page.
  function look() {
    const middle = stage.scrollTop + stage.clientHeight / 2
    const bottom = stage.scrollTop + stage.clientHeight >= stage.scrollHeight - 4
    let found = null
    for (let i = 0; i < files.length; i++) {
      for (const [n, el] of frames(i).entries()) {
        if (el.offsetTop > middle && !bottom) return found
        found = { file: i, page: n, part: Math.max(0, Math.min(1, (middle - el.offsetTop) / el.offsetHeight)) }
      }
    }
    return found
  }
  function restore() {
    const el = frames(place.file)[place.page]
    if (!el) return
    quiet = true
    // Without a part the page starts at the top of the window.
    stage.scrollTop = place.part ? el.offsetTop + el.offsetHeight * place.part - stage.clientHeight / 2 : el.offsetTop
    requestAnimationFrame(() => requestAnimationFrame(() => (quiet = false)))
  }
  async function scrolled() {
    if (!quiet) {
      const at = look()
      if (at) {
        place = at
        onplace(files[at.file].data, at.page, at.part)
      }
    }
    if (busy || ended || !files.length || stage.scrollTop + stage.clientHeight * 3 < stage.scrollHeight) return
    const { next, readonly } = files.at(-1).data
    if (!next || readonly) { ended = true; return }
    busy = true
    try { await add(next) } catch { ended = true }
    busy = false
  }
  onMount(async () => {
    await add(first.file.path, first)
    restore()
    stage.focus({ preventScroll: true })
    scrolled()
  })
  // Another width moves everything: stay on the same spot.
  $effect(() => { width; if (files.length) tick().then(restore) })

  export function goTo(n) { place = { file: files.findIndex((f) => f.data.file.path === first.file.path), page: n, part: 0 }; restore() }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="stage" bind:this={stage} onscroll={scrolled} tabindex="0" role="region" aria-label={t('pages')} style:--width="{width}px">
  {#each files as f, i (f.data.file.path)}
    <section>
      {#if i}<p class="muted small">{stem(f.data.file.name)}</p>{/if}
      {#each f.data.pages as p, n (n)}
        <img class="page" src={url('page', { path: f.data.file.path, n, v: f.data.file.etag })} alt="{t('page')} {n + 1}" loading="lazy" draggable="false"
          style:aspect-ratio={f.sizes[n]?.[0] ? f.sizes[n].join(' / ') : '2 / 3'}
          onload={(e) => (e.target.style.aspectRatio = `${e.target.naturalWidth} / ${e.target.naturalHeight}`)} />
      {/each}
    </section>
  {/each}
  {#if ended}<p class="muted">{t('theEnd')}</p>{/if}
</div>

<style>
  .stage { height: 100%; overflow-y: auto; position: relative; }
  .stage:focus-visible { outline: none; }
  .page { display: block; width: min(100%, var(--width)); margin: 0 auto; background: var(--raised); }
  p { padding: 28px; text-align: center; }
</style>
