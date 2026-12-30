<script>
  import { count, i18n, num, size, t } from './i18n.svelte.js'

  let { data, rescan } = $props()
  let query = $state('')
  let filter = $state('all')
  let sort = $state('byName')
  let width = $state(Number(localStorage.coverWidth) || 150)

  const filters = {
    all: () => true,
    merge: (s) => s.chapters >= 7, // the default chapters per volume
    cbr: (s) => s.cbr > 0,
    volumesOnly: (s) => s.volumes > 0 && !s.chapters && !s.others,
  }
  const sorts = {
    byName: null, // the server's order
    byDate: (a, b) => b.modified - a.modified,
    bySize: (a, b) => b.size - a.size,
    byChapters: (a, b) => b.chapters - a.chapters,
  }
  const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

  let shown = $derived.by(() => {
    const q = fold(query.trim())
    const list = data.series.filter((s) => filters[filter](s) && fold(s.name).includes(q))
    return sorts[sort] ? list.sort(sorts[sort]) : list
  })
  let totals = $derived(
    data.series.reduce((a, s) => ({ files: a.files + s.volumes + s.chapters + s.others, size: a.size + s.size }), { files: 0, size: 0 }),
  )
  let title = $derived(data.root.split(/[\\/]/).filter(Boolean).at(-1) ?? data.root)

  const contents = (s) =>
    [
      s.volumes && count(s.volumes, 'volume', 'volumes'),
      s.chapters && count(s.chapters, 'chapter', 'chapters'),
      s.others && count(s.others, 'other', 'others'),
    ].filter(Boolean).join(', ')

  $effect(() => { localStorage.coverWidth = width })
</script>

<svelte:head><title>{title} · cbzmanager</title></svelte:head>

<main lang={i18n.lang}>
  <header>
    <div class="title">
      <h1>{title}</h1>
      <div class="muted">{data.root} · {num(data.series.length)} {t('series')} · {num(totals.files)} {t('archives')} · {size(totals.size)}</div>
    </div>
    <input type="search" bind:value={query} placeholder={t('search')} aria-label={t('search')} />
    <button onclick={rescan} disabled={data.scanning} aria-live="polite">{t(data.scanning ? 'scanning' : 'rescan')}</button>
  </header>

  {#if data.error}<p class="notice error" role="alert">{t('scanFailed')}: {data.error}</p>{/if}
  {#if data.last?.errors.length}<p class="notice error" role="alert">{t('unreadable')}: {data.last.errors.join(', ')}</p>{/if}

  <div class="tools">
    {#each Object.keys(filters) as f (f)}
      <button class="filter" aria-pressed={filter === f} onclick={() => (filter = f)}>
        {t(f)} {num(data.series.filter(filters[f]).length)}
      </button>
    {/each}
    <select class="sort" bind:value={sort} aria-label={t('sort')}>
      {#each Object.keys(sorts) as s (s)}<option value={s}>{t(s)}</option>{/each}
    </select>
    <input type="range" min="96" max="320" bind:value={width} aria-label={t('coverSize')} />
  </div>

  <ul style:--cover="{width}px">
    {#each shown as s (s.name)}
      <li>
        <div class="cover">
          <img src="/api/cover?series={encodeURIComponent(s.name)}" alt="" loading="lazy" onerror={(e) => (e.target.hidden = true)} />
          {#if filters.merge(s)}<span class="badge">{t('toMerge')}</span>{/if}
        </div>
        <div class="name" title={s.name}>{s.name}</div>
        <div class="muted small">{contents(s)}<br />{size(s.size)}</div>
      </li>
    {/each}
  </ul>
  {#if !shown.length}<p class="notice muted">{t(data.series.length ? 'nothing' : data.scanning ? 'scanning' : 'empty')}</p>{/if}
</main>

<style>
  header, .tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 18px 24px 14px; }
  header { border-bottom: 1px solid var(--line); }
  .title { flex: 1 1 260px; min-width: 0; overflow-wrap: anywhere; }
  input[type='search'] { flex: 0 1 280px; }
  .tools { padding: 14px 24px; }
  .filter { min-height: 36px; padding: 0 12px; background: transparent; }
  .filter[aria-pressed='true'] { background: var(--text); border-color: var(--text); color: var(--bg); font-weight: 700; }
  .sort { margin-left: auto; }
  .notice { margin: 0; padding: 12px 24px 0; }
  ul {
    list-style: none; margin: 0; padding: 4px 24px 32px;
    display: grid; grid-template-columns: repeat(auto-fill, minmax(min(var(--cover), 100%), 1fr)); gap: 22px 18px;
  }
  li { min-width: 0; content-visibility: auto; contain-intrinsic-size: auto 300px; }
  .cover { position: relative; aspect-ratio: 300 / 440; background: var(--raised); border-radius: 3px; overflow: hidden; }
  .cover img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .badge {
    position: absolute; left: 6px; bottom: 6px; padding: 2px 7px; border-radius: 3px;
    background: var(--accent); color: var(--on-accent); font-size: 12px; font-weight: 700;
  }
  .name { margin-top: 8px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .small { font-size: 12.5px; }
</style>
