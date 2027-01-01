<script>
  import '@fontsource/dela-gothic-one/latin-400.css'
  import '@fontsource/dela-gothic-one/latin-ext-400.css'
  import { untrack } from 'svelte'
  import { api, app, attempt, base, link, live, phone, toast, url } from './app.svelte.js'
  import { colours, drawCover, plain, styles } from './cover.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'

  let path = $derived(app.route.path)
  let name = $derived(base(path))
  let vols = $state.raw(null)
  let error = $state('')
  let choice = $state.raw({}) // path of a volume -> the page its cover is made of
  let pages = $state.raw({}) // path -> pages worth it, null while they are looked for
  let current = $state('') // path
  let look = $state.raw(plain)
  let title = $state('')
  let busy = $state('')
  let vol = $derived(vols?.find((v) => v.path === current))
  let ready = $derived((vols ?? []).filter((v) => choice[v.path] !== undefined))

  const kept = (p) => 'cover_' + p
  $effect(() => {
    const p = path
    ;({ title: title = base(p), ...look } = { ...plain, ...JSON.parse(localStorage[kept(p)] ?? '{}') })
    vols = null
    choice = pages = {}
    current = ''
  })
  function restyle(change) {
    look = { ...look, ...change }
    localStorage[kept(path)] = JSON.stringify({ ...look, title })
  }
  $effect(() => {
    live.changes
    const p = path
    if (untrack(() => busy)) return
    api('GET', 'jackets', { path: p }).then((l) => {
      if (p !== path) return
      const before = new Map((vols ?? []).map((v) => [v.path, v.etag]))
      const moved = (v) => before.has(v.path) && before.get(v.path) !== v.etag // other pages now
      choice = Object.fromEntries(Object.entries(choice).filter(([k]) => l.some((v) => v.path === k && !moved(v))))
      pages = Object.fromEntries(Object.entries(pages).filter(([k]) => l.some((v) => v.path === k && !moved(v))))
      vols = l
      error = ''
      if (!l.some((v) => v.path === current)) current = (l.find((v) => v.bare) ?? l[0])?.path ?? ''
      suggest(l.filter((v) => v.bare))
    }, (e) => (error = e.message))
  })
  async function find(v) {
    if (pages[v.path] !== undefined) return
    pages = { ...pages, [v.path]: null }
    const l = (await attempt(() => api('GET', 'drawings', { path: v.path }))) || []
    pages = { ...pages, [v.path]: l }
  }
  // One volume after the other: each takes a look at all its pages.
  async function suggest(bare) {
    const p = path
    for (const v of bare) {
      if (p !== path) return
      await find(v)
      const l = pages[v.path]
      if (l?.length && choice[v.path] === undefined) choice = { ...choice, [v.path]: l[0] }
    }
  }
  function open(v) { current = v.path; find(v) }
  const pick = (n) => (choice = n === undefined ? Object.fromEntries(Object.entries(choice).filter(([k]) => k !== current)) : { ...choice, [current]: n })

  const pageOf = (v) => url('page', { path: v.path, n: choice[v.path], v: v.etag })
  async function load(src) {
    const img = new Image()
    img.src = src
    await Promise.all([img.decode(), document.fonts.load('40px "Dela Gothic One"', title.toUpperCase() + '0123456789')])
    return img
  }
  function paint(canvas, img, v, width) {
    canvas.width = Math.min(width, img.naturalWidth)
    canvas.height = Math.round((canvas.width * img.naturalHeight) / img.naturalWidth)
    drawCover(canvas.getContext('2d'), img, { ...look, title, number: v.number }, canvas.width, canvas.height)
  }
  // Drawn again whenever the page, the style or the title change.
  const preview = (v) => {
    const src = pageOf(v)
    return (canvas) => {
      let img = $state.raw(null)
      load(src).then((i) => (img = i), () => {})
      $effect(() => { if (img) paint(canvas, img, v, 420) })
    }
  }

  async function make() {
    const p = path
    let done = 0, failed = ''
    for (const v of ready) { // one that fails does not stop the others
      busy = v.path
      try {
        const draft = await api('GET', 'edit', { path: v.path })
        if (draft.state) throw new Error(`${base(v.path)}: ${t('hasDraft')}`) // saving would lose it
        const canvas = document.createElement('canvas')
        paint(canvas, await load(pageOf(v)), v, Infinity)
        const data = await new Promise((resolve) => canvas.toBlob(resolve, 'image/webp', 0.9))
        const d = await api('GET', 'archive', { path: v.path })
        if (d.file.etag !== v.etag) throw new Error(t('err_changed'))
        const pic = await api('POST', 'edit/add', { path: v.path }, data)
        await api('POST', 'edit/save', { path: v.path }, { etag: v.etag, pages: [{ picture: pic.picture, name: 'zcover' + pic.ext }, ...d.pages.map((x, n) => ({ n, name: x.name }))] })
        done++
      } catch (e) { failed = e.message }
      if (p !== path) break
    }
    busy = ''
    live.changes++ // what was put off while it was busy
    if (failed) toast(failed, true)
    else if (done) toast(`${count(done, 'coverMade', 'coversMade')}. ${t('originalsToTrash')}`)
  }
</script>

<Header title={t('covers')} sub={phone.current ? name : t('coversSub')} crumbs={[[t('library'), link('library')], [name, link('folder', { path })]]} />

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !vols}<p class="body muted">{t('loading')}</p>
{:else if !vols.length}<p class="body muted">{t('noVolumes')}</p>
{:else}
  <div class="split">
    <div class="body col grow">
      <ul class="vols">
        {#each vols as v (v.path)}
          {@const n = choice[v.path]}
          <li><button type="button" class={['plain', { on: v.path === current }]} aria-pressed={v.path === current} disabled={!!busy} onclick={() => open(v)}>
            {#if n !== undefined}{#key `${n}/${v.etag}`}<canvas {@attach preview(v)}></canvas>{/key}
            {:else}<Picture src={url('thumb', { path: v.path, n: -1, v: v.etag })} />{/if}
            <strong>V{String(v.number).padStart(3, '0')}</strong>
            <span class={['small', n !== undefined || v.bare ? 'warn' : 'muted']}>{busy === v.path ? t('working') : n !== undefined ? t('toMake') : v.bare ? t('noCover') : t('hasCover')}</span>
          </button></li>
        {/each}
      </ul>
      {#if vol}
        <div class="row wrap"><h2 class="grow">{t('drawingFor')} {num(vol.number)} <span class="muted small">{t('drawingHint')}</span></h2>
          <label class="row small">{t('page')} <input class="n" type="number" min="1" max={vol.pages} value={choice[current] === undefined ? '' : choice[current] + 1} onchange={(e) => { const n = +e.target.value; if (n >= 1 && n <= vol.pages) pick(n - 1) }} /></label>
          {#if choice[current] !== undefined}<button onclick={() => pick()}><Icon name="x" /> {t('noNewCover')}</button>{/if}</div>
        {#if pages[current] === undefined}<button class="look" onclick={() => find(vol)}><Icon name="search" /> {t('findDrawings')}</button>
        {:else if !pages[current]}<p class="muted">{t('loading')}</p>
        {:else}
          <ul class="arts">
            {#each pages[current] as n (n)}
              <li><button type="button" class={['plain', { on: choice[current] === n }]} aria-pressed={choice[current] === n} disabled={!!busy} onclick={() => pick(n)}>
                <Picture src={url('thumb', { path: current, n, v: vol.etag })} ratio="2 / 3" /><span class="small muted">{t('page')} {num(n + 1)}</span></button></li>
            {:else}<li class="muted">{t('noDrawings')}</li>{/each}
          </ul>
        {/if}
      {/if}
    </div>
    <aside class="col">
      <h2>{t('coverStyle')}</h2>
      <div class="row wrap">{#each styles as s (s)}<button class="filter" aria-pressed={look.style === s} onclick={() => restyle({ style: s })}>{t('style_' + s)}</button>{/each}</div>
      <h2>{t('colour')}</h2>
      <div class="row wrap">{#each Object.entries(colours) as [c, [ink]] (c)}<button class="ink" style:background={ink} aria-pressed={look.colour === c} aria-label={t('ink_' + c)} title={t('ink_' + c)} onclick={() => restyle({ colour: c })}></button>{/each}</div>
      <label class="check"><input type="checkbox" checked={look.tint} onchange={(e) => restyle({ tint: e.target.checked })} /> {t('tintPage')}</label>
      <label class="field">{t('coverTitle')} <input value={title} oninput={(e) => { title = e.target.value; restyle({}) }} spellcheck="false" /></label>
      <p class="muted small">{t('styleHint')}</p>
      <div class="col end">
        <p class="muted small">{t('coverHint')} {t('originalsToTrash')}</p>
        <button class="primary" disabled={!ready.length || !!busy} onclick={make}><Icon name="img" /> {busy ? t('working') : `${t('create')} ${count(ready.length, 'coverOne', 'coverMany')}`}</button>
      </div>
    </aside>
  </div>
{/if}

<style>
  .split { display: flex; align-items: flex-start; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 14px; grid-template-columns: repeat(auto-fill, minmax(128px, 1fr)); }
  .vols { max-height: 58vh; overflow-y: auto; padding: 4px; }
  li button { display: flex; flex-direction: column; align-items: stretch; justify-content: flex-start; gap: 4px; width: 100%; height: 100%; min-height: 0; padding: 4px; text-align: left; white-space: normal; }
  li button:disabled { opacity: 1; }
  .on { outline: 3px solid var(--accent); }
  canvas { display: block; width: 100%; border-radius: 3px; background: var(--raised); }
  .look { align-self: flex-start; }
  .n { width: 90px; }
  aside { position: sticky; top: 0; flex: none; width: 320px; padding: 20px; background: var(--panel); border-left: 1px solid var(--line); align-self: stretch; }
  .ink { width: 44px; min-height: 44px; padding: 0; }
  .ink[aria-pressed='true'] { outline: 3px solid var(--accent); outline-offset: 2px; }
  .check { align-items: center; }
  .end { border-top: 1px solid var(--line); padding-top: 14px; }
  :global(.phone) .split { display: block; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(100px, 1fr)); gap: 8px; }
  :global(.phone) aside { position: static; width: auto; border: 0; border-top: 1px solid var(--line); }
</style>
