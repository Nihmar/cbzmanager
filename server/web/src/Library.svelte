<script>
  import { api, app, attempt, base, folderActions, go, link, live, shortName, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import Picture from './Picture.svelte'

  let data = $state.raw(null)
  let going = $state.raw([]) // series to go on reading
  let error = $state('')
  let query = $state('')
  let filter = $state('all')
  let sort = $state(localStorage.sort || 'byName')
  let width = $state(Number(localStorage.coverWidth) || 150)

  let menu = $state(null)
  function openMenu(e, s) {
    e.preventDefault()
    const r = e.currentTarget.getBoundingClientRect()
    const at = e.type === 'contextmenu' && e.clientX ? { x: e.clientX, y: e.clientY } : { x: r.left, y: r.bottom + 4 }
    menu = { ...at, items: [
      { label: 'open', icon: 'folder', run: () => go('folder', { path: s.path }) },
      ...(s.chapters > s.cbr ? [{ label: 'mergeTitle', icon: 'merge', run: () => go('merge', { path: s.path }) }] : []),
      ...folderActions(s.path, load),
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
    cbr: (s) => s.cbr > 0,
    volumesOnly: (s) => s.volumes > 0 && !s.chapters && !s.others,
  }
  const sorts = {
    byName: (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }),
    byDate: (a, b) => b.modified - a.modified,
    bySize: (a, b) => b.size - a.size,
    byChapters: (a, b) => b.chapters - a.chapters,
  }
  const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

  let shown = $derived.by(() => {
    if (!data) return []
    const q = fold(query.trim())
    return data.series.filter((s) => filters[filter](s) && fold(s.name).includes(q)).sort(sorts[sort])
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

<Header {title} sub={data && `${data.libraries.join(' · ')} · ${num(data.series.length)} ${t('series')} · ${num(totals.files)} ${t('archives')} · ${size(totals.size)}`}>
  <label class="search"><Icon name="search" /><input type="search" bind:value={query} placeholder={t('search')} aria-label={t('search')} /></label>
  <button onclick={rescan} disabled={!data || data.scanning}><Icon name="rev" /> {t(data?.scanning ? 'scanning' : 'rescan')}</button>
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
            <a href={link('read', { path: c.path })} title={c.name}>
              <Picture src={coverOf(data.series.find((s) => s.path === c.series) ?? { path: c.series })}>
                {#if c.page}<progress max={c.pages} value={c.page + 1} aria-label={t('page')}></progress>{/if}
              </Picture>
              <div class="name">{base(c.series)}</div>
              <div class="muted small">{shortName(c.name, base(c.series))}{c.page ? ` · ${t('page')} ${num(c.page + 1)}` : ''}</div>
            </a>
            <button class="icon hide" onclick={() => hide(c)} title={t('hideThis')} aria-label="{t('hideThis')}: {base(c.series)}"><Icon name="x" size={14} /></button>
          </li>
        {/each}
      </ol>
    </section>
  {/if}
  <div class="tools">
    {#each Object.keys(filters) as f (f)}
      <button class="filter" aria-pressed={filter === f} onclick={() => (filter = f)}>{t(f)} {num(data.series.filter(filters[f]).length)}</button>
    {/each}
    {#if filter === 'merge'}<a class="button" href={link('mergeall')}><Icon name="merge" /> {t('mergeAll')}</a>{/if}
    <select class="sort" bind:value={sort} aria-label={t('sort')}>
      {#each Object.keys(sorts) as s (s)}<option value={s}>{t(s)}</option>{/each}
    </select>
    <input type="range" min="96" max="320" bind:value={width} aria-label={t('coverSize')} />
  </div>

  <ul style:--cover="{width}px">
    {#each shown as s (s.path)}
      <li class="series">
        <a href={link('folder', { path: s.path })} title={s.name} oncontextmenu={(e) => openMenu(e, s)}>
          <Picture src={coverOf(s)}>
            <span class="badges">
              {#if s.bad}<span class="badge bad">{num(s.bad)} {t('damaged')}</span>
              {:else if filters.merge(s)}<span class="badge">{t('toMerge')}</span>{/if}
            </span>
          </Picture>
          <div class="name">{s.name}</div>
          <div class="muted small">{contents(s)}<br />{size(s.size)}</div>
        </a>
        <button class="icon hide" onclick={(e) => openMenu(e, s)} title={t('folderActions')} aria-label="{t('folderActions')}: {s.name}"><Icon name="more" width={3} /></button>
      </li>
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
  ul {
    list-style: none; margin: 0; padding: 4px 24px 32px;
    display: grid; grid-template-columns: repeat(auto-fill, minmax(min(var(--cover), 100%), 1fr)); gap: 22px 18px;
  }
  li { min-width: 0; content-visibility: auto; contain-intrinsic-size: auto 300px; }
  .series { position: relative; }
  li a { display: block; color: var(--text); text-decoration: none; }
  .badges { position: absolute; left: 6px; bottom: 6px; }
  .going { padding: 16px 24px 4px; }
  ol { list-style: none; margin: 10px 0 0; padding: 0 0 8px; display: flex; gap: 14px; overflow-x: auto; }
  ol li { position: relative; flex: 0 0 112px; content-visibility: visible; }
  ol progress { position: absolute; left: 0; bottom: 0; width: 100%; height: 5px; }
  .hide { position: absolute; top: 4px; right: 4px; width: 26px; min-height: 26px; opacity: 0; }
  li:hover .hide, .hide:focus-visible { opacity: 1; }
  @media (hover: none) { .hide { opacity: 0.85; } }
  .name { margin-top: 8px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
