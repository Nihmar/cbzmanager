<script>
  import { api, app, attempt, base, link, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'

  let data = $state.raw(null)
  let error = $state('')
  let query = $state('')
  let filter = $state('all')
  let sort = $state(localStorage.sort || 'byName')
  let width = $state(Number(localStorage.coverWidth) || 150)

  async function load() {
    try {
      data = await api('GET', 'library')
      error = ''
    } catch (e) {
      error = e.message
    }
  }
  load()
  $effect(() => {
    if (!data?.scanning) return
    const timer = setTimeout(load, 1000)
    return () => clearTimeout(timer)
  })

  async function rescan() {
    await attempt(() => api('POST', 'scan'))
    load()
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
  <div class="tools">
    {#each Object.keys(filters) as f (f)}
      <button class="filter" aria-pressed={filter === f} onclick={() => (filter = f)}>{t(f)} {num(data.series.filter(filters[f]).length)}</button>
    {/each}
    <select class="sort" bind:value={sort} aria-label={t('sort')}>
      {#each Object.keys(sorts) as s (s)}<option value={s}>{t(s)}</option>{/each}
    </select>
    <input type="range" min="96" max="320" bind:value={width} aria-label={t('coverSize')} />
  </div>

  <ul style:--cover="{width}px">
    {#each shown as s (s.path)}
      <li>
        <a href={link('folder', { path: s.path })} title={s.name}>
          <Picture src={url('cover', { path: s.path, v: s.modified })}>
            <span class="badges">
              {#if s.bad}<span class="badge bad">{num(s.bad)} {t('damaged')}</span>
              {:else if filters.merge(s)}<span class="badge">{t('toMerge')}</span>{/if}
            </span>
          </Picture>
          <div class="name">{s.name}</div>
          <div class="muted small">{contents(s)}<br />{size(s.size)}</div>
        </a>
      </li>
    {/each}
  </ul>
  {#if !shown.length}<p class="notice muted">{t(data.scanning ? 'scanning' : 'nothing')}</p>{/if}
{:else if !error}<p class="notice muted">{t('loading')}</p>{/if}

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
  li a { display: block; color: var(--text); text-decoration: none; }
  .badges { position: absolute; left: 6px; bottom: 6px; }
  .name { margin-top: 8px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
