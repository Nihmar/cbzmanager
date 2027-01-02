<script>
  import { onMount, tick, untrack } from 'svelte'
  import { api, stem, url } from './app.svelte.js'
  import { t } from './i18n.svelte.js'

  // The pages one under the other, without an end: the next file follows by
  // itself. onplace hears which page of which file is in the middle.
  let { first, page, part, width, onplace } = $props()
  let files = $state.raw([]) // { data, sizes }
  let stage = $state()
  let pages = [] // { file, page, el } of every file, from the top
  let at = 0 // the one in the middle of the window
  let place = { file: 0, page, part }
  let quiet = true // the scrolling is not the user's
  let busy = false
  let ended = $state(false)

  async function add(path, data) {
    data ??= await api('GET', 'archive', { path })
    const sizes = await api('GET', 'sizes', { path }).catch(() => [])
    files = [...files, { data, sizes }]
    await tick()
    if (stage) pages = [...stage.querySelectorAll('section')].flatMap((s, file) => Array.from(s.querySelectorAll('.page'), (el, page) => ({ file, page, el })))
  }

  // Where the middle of the window is; at the very end, on the last page. It
  // goes on from the last answer: a strip has thousands of pages.
  function look() {
    if (!pages.length) return null
    const middle = stage.scrollTop + stage.clientHeight / 2
    if (stage.scrollTop + stage.clientHeight >= stage.scrollHeight - 4) at = pages.length - 1
    else {
      while (at + 1 < pages.length && pages[at + 1].el.offsetTop <= middle) at++
      while (at && pages[at].el.offsetTop > middle) at--
    }
    // The browser alone asks for a page too late for a quick swipe.
    for (const p of pages.slice(at + 1, at + 9)) p.el.loading = 'eager'
    const { file, page, el } = pages[at]
    return { file, page, part: Math.max(0, Math.min(1, (middle - el.offsetTop) / el.offsetHeight)) }
  }
  function restore() {
    if (!stage) return // closed meanwhile
    const el = pages.find((p) => p.file === place.file && p.page === place.page)?.el
    if (!el) return
    quiet = true
    // Without a part the page starts at the top of the window.
    stage.scrollTop = place.part ? el.offsetTop + el.offsetHeight * place.part - stage.clientHeight / 2 : el.offsetTop
    requestAnimationFrame(() => requestAnimationFrame(() => (quiet = false)))
  }
  async function scrolled() {
    if (!stage) return
    if (!quiet) {
      const now = look()
      if (now) {
        place = now
        onplace(files[now.file].data, now.page, now.part)
      }
    }
    // Early enough that a quick swipe does not get to the end first.
    if (busy || ended || !files.length || stage.scrollTop + stage.clientHeight * 20 < stage.scrollHeight) return
    const { next, readonly } = files.at(-1).data
    if (!next || readonly) { ended = true; return }
    busy = true
    try { await add(next) } catch { ended = true }
    busy = false
  }
  onMount(async () => {
    await add(first.file.path, first)
    restore()
    stage?.focus({ preventScroll: true })
    scrolled()
  })
  // Another width moves everything: stay on the same spot. Never for a file that
  // is added: writing the position stops the swipe under way.
  $effect(() => { width; if (untrack(() => files.length)) tick().then(restore) })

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
