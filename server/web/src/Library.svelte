<script module>
  let kept = null // the list as it was left, to come back to the same place
</script>

<script>
  import { onDestroy, onMount, tick } from 'svelte'
  import { api, app, ask, attempt, base, folderActions, go, link, live, phone, shortName, startJob, toast, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import Picture from './Picture.svelte'
  import Row from './Row.svelte'

  let data = $state.raw(kept?.data ?? null)
  let going = $state.raw(kept?.going ?? []) // series to go on reading
  let error = $state('')
  let query = $state(kept?.query ?? '')
  let filter = $state(kept?.filter ?? 'all')
  let searching = $state(!!kept?.query) // on a phone the field takes the place of the title, on request
  let field = $state()
  async function search() {
    searching = !searching
    query = ''
    await tick()
    field?.focus() // within the tap, or the keyboard stays closed
  }
  let sort = $state(localStorage.sort || 'byName')
  let width = $state(Number(localStorage.coverWidth) || 150)

  let menu = $state(null)
  function openMenu(e, s) {
    e.preventDefault()
    const r = e.currentTarget.getBoundingClientRect()
    const at = e.type === 'contextmenu' && e.clientX ? { x: e.clientX, y: e.clientY } : { x: r.left, y: r.bottom + 4 }
    menu = { ...at, title: s.name, items: [
      { label: 'open', icon: 'folder', run: () => go('folder', { path: s.path }) },
      ...(s.chapters > s.cbr ? [{ label: 'mergeTitle', icon: 'merge', run: () => go('merge', { path: s.path }) }] : []),
      ...(s.toWebp ? [{ label: 'webp', icon: 'img', run: () => convert([s]) }] : []),
      { label: 'copies', icon: 'file', run: () => go('copies', { path: s.path }) },
      ...folderActions(s.path, load),
    ] }
  }

  // Converts to WebP what is not yet: the server knows which files.
  const webpMenu = (e) => {
    const r = e.currentTarget.getBoundingClientRect()
    menu = { x: r.left, y: r.bottom + 4, title: t('webp'), items: [
      { label: 'now', icon: 'play', run: () => convert(shown) },
      { label: 'tonight', icon: 'job', run: () => convert(shown, 'night') },
    ] }
  }
  async function convert(list, lane) {
    const n = list.reduce((sum, s) => sum + s.toWebp, 0)
    if (await ask({ title: 'webp', text: `${count(n, 'archive', 'archives')}. ${t('webpText')}`, ok: 'convert' })) startJob('webp', list.map((s) => s.path), { keepInfo: true, keepNames: true }, lane)
  }

  let looking = $derived(live.active.some((j) => j.kind === 'copies'))
  async function look() { if (await attempt(() => api('POST', 'copies/look'))) toast(t('queued')) }

  let left = '' // the series that was opened
  onMount(async () => {
    if (!kept?.left) return
    const want = kept.left
    await tick()
    document.querySelector(`[data-path="${CSS.escape(want)}"]`)?.scrollIntoView({ block: 'center' })
  })
  onDestroy(() => { kept = { data, going, query, filter, left } })
  const sortMenu = () => (menu = { title: t('sort'), items: Object.keys(sorts).map((s) => ({ label: s, icon: 'sort', on: s === sort, run: () => (sort = s) })) })
  function goingMenu(e, c) {
    if (!phone.current) return
    e.preventDefault()
    menu = { title: base(c.series), items: [
      { label: 'open', icon: 'folder', run: () => go('folder', { path: c.series }) },
      { label: 'hideThis', icon: 'x', run: () => hide(c) },
    ] }
  }

  async function load() {
    try {
      ;[data, going] = await Promise.all([api('GET', 'library'), api('GET', 'reading')])
      error = ''
    } catch (e) {
      error = e.message
    }
  }
  // Again whenever files changed or a scan began or ended.
  $effect(() => { live.changes; live.scanning; load() })

  async function rescan() {
    await attempt(() => api('POST', 'scan'))
    load()
  }

  const coverOf = (s) => url('cover', { path: s.path, v: s.modified + (s.ltr ? 'l' : '') })
  async function hide(c) {
    if (await attempt(() => api('POST', 'reading', {}, { paths: [c.path], state: 'hidden' }))) going = going.filter((x) => x !== c)
  }

  const filters = {
    all: () => true,
    merge: (s) => s.chapters >= data.perVolume,
    bad: (s) => s.bad > 0,
    toWebp: (s) => s.toWebp > 0,
    copies: (s) => s.copies > 0,
    cbr: (s) => s.cbr > 0,
    volumesOnly: (s) => s.volumes > 0 && !s.chapters && !s.others,
  }
  const names = new Intl.Collator(undefined, { numeric: true })
  const sorts = {
    byName: (a, b) => names.compare(a.name, b.name),
    byDate: (a, b) => b.modified - a.modified,
    bySize: (a, b) => b.size - a.size,
    byChapters: (a, b) => b.chapters - a.chapters,
  }
  const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

  let sorted = $derived((data?.series ?? []).toSorted(sorts[sort]))
  let shown = $derived.by(() => {
    const q = fold(query.trim())
    return sorted.filter((s) => filters[filter](s) && fold(s.name).includes(q))
  })
  let totals = $derived(
    (data?.series ?? []).reduce((a, s) => ({ files: a.files + s.volumes + s.chapters + s.others, size: a.size + s.size }), { files: 0, size: 0 }),
  )
  let title = $derived(data?.libraries.length === 1 ? base(data.libraries[0]) : t('library'))

  const contents = (s) =>
    [
      s.volumes && count(s.volumes, 'volume', 'volumes'),
      s.chapters && count(s.chapters, 'chapter', 'chapters'),
      s.others && count(s.others, 'other', 'others'),
    ].filter(Boolean).join(', ')

  $effect(() => { localStorage.coverWidth = width; localStorage.sort = sort })
</script>

{#snippet box()}<label class="search"><Icon name="search" /><input type="search" bind:this={field} bind:value={query} oninput={() => scrollTo(0, 0)} placeholder={t('search')} aria-label={t('search')} enterkeyhint="search" /></label>{/snippet}

<Header {title} bare={phone.current && searching} sub={!phone.current && data && `${data.libraries.join(' · ')} · ${num(data.series.length)} ${t('series')} · ${num(totals.files)} ${t('archives')} · ${size(totals.size)}`}>
  {@render box()}
  <a class="button" href={link('shelf')} title={t('shelfSub')}><Icon name="lib" /> {t('shelf')}</a>
  <a class="button" href={link('map')} title={t('mapSub')}><Icon name="num" /> {t('map')}</a>
  <a class="button" href={link('fronts')} title={t('frontsSub')}><Icon name="img" /> {t('fronts')}</a>
  <button onclick={rescan} disabled={!data || data.scanning}><Icon name="rev" /> {t(data?.scanning ? 'scanning' : 'rescan')}</button>
  {#snippet compact()}
    {#if searching}{@render box()}{/if}
    <button class="icon plain" aria-pressed={searching} onclick={search} aria-label={t('search')}><Icon name={searching ? 'x' : 'search'} size={22} /></button>
    <button class="icon plain" onclick={sortMenu} aria-label={t('sort')}><Icon name="sort" size={22} /></button>
  {/snippet}
</Header>
{#if error}<p class="notice error" role="alert">{error}</p>{/if}
{#if data?.error}<p class="notice error" role="alert">{t('scanFailed')}: {data.error}</p>{/if}
{#if data?.last?.errors.length}<p class="notice error" role="alert">{t('unreadable')}: {data.last.errors.join(', ')}</p>{/if}

{#if data && !data.libraries.length}
  <div class="body col" style="align-items: flex-start">
    <h2>{t('noLibrary')}</h2>
    <p class="muted">{t('noLibraryHint')}</p>
    <a class="button primary" href={link('folders')}><Icon name="plus" /> {t('addLibrary')}</a>
  </div>
{:else if data}
  {#if going.length && !query && filter === 'all'}
    <section class="going">
      <h2>{t('continue')}</h2>
      <ol>
        {#each going as c (c.series)}
          <li>
            <a href={link('read', { path: c.path })} title={c.name} oncontextmenu={(e) => goingMenu(e, c)}>
              <Picture src={coverOf(data.series.find((s) => s.path === c.series) ?? { path: c.series })}>
                {#if c.page}<progress max={c.pages} value={c.page + 1} aria-label={t('page')}></progress>{/if}
              </Picture>
              <div class="what">
                <div class="name">{base(c.series)}</div>
                <div class="muted small">{shortName(c.name, base(c.series))}{c.page ? ` · ${t('page')} ${num(c.page + 1)}` : ''}</div>
              </div>
              {#if phone.current}<span class="go"><Icon name="play" size={20} width={2.2} /></span>{/if}
            </a>
            <button class="icon hide" onclick={() => hide(c)} title={t('hideThis')} aria-label="{t('hideThis')}: {base(c.series)}"><Icon name="x" size={14} /></button>
          </li>
        {/each}
      </ol>
    </section>
  {/if}
  <div class="tools">
    <div class="chips">
      {#each Object.keys(filters) as f (f)}
        <button class="filter" aria-pressed={filter === f} onclick={() => (filter = f)}>{t(f)} {num(data.series.filter(filters[f]).length)}</button>
      {/each}
    </div>
    {#if filter === 'merge'}<a class="button" href={link('mergeall')}><Icon name="merge" /> {t('mergeAll')}</a>{/if}
    {#if filter === 'toWebp' && shown.length}<button onclick={webpMenu}><Icon name="img" /> {t('webp')}</button>{/if}
    {#if !phone.current}<select class="sort" bind:value={sort} aria-label={t('sort')}>
      {#each Object.keys(sorts) as s (s)}<option value={s}>{t(s)}</option>{/each}
    </select>
    <input type="range" min="96" max="320" bind:value={width} aria-label={t('coverSize')} />{/if}
  </div>

  {#if filter === 'copies'}
    <div class="notice row wrap">
      <p class="muted small grow">{t('copiesHint')}</p>
      <button onclick={look} disabled={looking}><Icon name="search" /> {t(looking ? 'lookingCopies' : 'lookCopies')}</button>
    </div>
  {/if}
  <ul style:--cover="{width}px">
    {#each shown as s (s.path)}
      <Row data-path={s.path}>
        <a href={link(filter === 'copies' ? 'copies' : 'folder', { path: s.path })} title={s.name} onclick={() => (left = s.path)} oncontextmenu={(e) => openMenu(e, s)}>
          <Picture src={coverOf(s)}>
            <span class="badges">
              {#if filter === 'copies'}<span class="badge">{count(s.copies, 'page', 'pages')}</span>
              {:else if s.bad}<span class="badge bad">{num(s.bad)} {t('damaged')}</span>
              {:else if filters.merge(s)}<span class="badge">{t('toMerge')}</span>{/if}
            </span>
          </Picture>
          <div class="name">{s.name}</div>
          <div class="muted small">{contents(s)}{#if !phone.current}<br />{size(s.size)}{/if}</div>
        </a>
        <button class="icon hide" onclick={(e) => openMenu(e, s)} title={t('folderActions')} aria-label="{t('folderActions')}: {s.name}"><Icon name="more" width={3} /></button>
      </Row>
    {/each}
  </ul>
  {#if !shown.length}<p class="notice muted">{t(data.scanning ? 'scanning' : 'nothing')}</p>{/if}
{:else if !error}<p class="notice muted">{t('loading')}</p>{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .search { position: relative; flex: 0 1 280px; color: var(--muted); }
  .search :global(svg) { position: absolute; left: 11px; top: 11px; }
  .search input { width: 100%; padding-left: 38px; color: var(--text); }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 14px 24px; }
  .sort { margin-left: auto; }
  .notice { padding: 12px 24px 0; }
  .notice.row { padding-bottom: 14px; }
  .notice .grow { flex-basis: 300px; }
  ul {
    list-style: none; margin: 0; padding: 4px 24px 32px;
    display: grid; grid-template-columns: repeat(auto-fill, minmax(min(var(--cover), 100%), 1fr)); gap: 22px 18px;
  }
  ul { --tall: calc(var(--cover) * 1.47 + 70px); }
  li a, ul a { display: block; color: var(--text); text-decoration: none; }
  .badges { position: absolute; left: 6px; bottom: 6px; }
  .going { padding: 16px 24px 4px; }
  ol { list-style: none; margin: 10px 0 0; padding: 0 0 8px; display: flex; gap: 14px; overflow-x: auto; }
  ol li { position: relative; flex: 0 0 112px; min-width: 0; }
  ol progress { position: absolute; left: 0; bottom: 0; width: 100%; height: 5px; }
  .hide { position: absolute; top: 4px; right: 4px; width: 26px; min-height: 26px; opacity: 0; }
  :global(li:hover) .hide, .hide:focus-visible { opacity: 1; }
  @media (hover: none) { .hide { opacity: 0.85; } }
  .name { margin-top: 8px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  :global(.phone) .search { flex: 1; margin-left: 8px; }
  :global(.phone) .search :global(svg) { top: 15px; }
  :global(.phone) .search input::-webkit-search-cancel-button { display: none; } /* the button at its side does it */
  :global(.phone) .tools { padding: 10px 16px; flex-wrap: nowrap; flex-direction: column; align-items: stretch; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 16px 10px; padding: 4px 16px 24px; --tall: 215px; }
  :global(.phone) :is(ul, ol) { -webkit-touch-callout: none; user-select: none; }
  :global(.phone) :is(ul, ol) :global(.picture) { border-radius: 6px; }
  :global(.phone) .name { margin-top: 6px; font-size: 14px; }
  :global(.phone) .hide { display: none; }
  /* The series to go on with: one card, the others wait at its side. */
  :global(.phone) .going { padding: 4px 0; }
  :global(.phone) .going h2 { padding: 0 16px; font-size: 14px; font-weight: 500; color: var(--muted); }
  :global(.phone) ol { margin-top: 6px; padding: 0 16px 4px; gap: 10px; scroll-snap-type: x mandatory; scroll-padding: 0 16px; scrollbar-width: none; }
  :global(.phone) ol li { flex: 0 0 min(88%, 420px); scroll-snap-align: start; }
  :global(.phone) ol li:only-child { flex-basis: 100%; }
  :global(.phone) ol a { position: relative; display: flex; align-items: center; gap: 14px; padding: 10px; background: var(--panel); border: 1px solid var(--line); border-radius: 12px; }
  :global(.phone) ol a > :global(.picture) { flex: none; width: 50px; }
  :global(.phone) ol progress { height: 4px; }
  .what { min-width: 0; flex: 1; }
  :global(.phone) .what .name { margin: 0; font-size: 17px; }
  .go { flex: none; display: grid; place-items: center; width: 46px; height: 46px; border-radius: 50%; background: var(--accent); color: var(--on-accent); }
</style>
