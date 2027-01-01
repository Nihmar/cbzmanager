<script>
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { api, ask, attempt, link, live, toast, url } from './app.svelte.js'
  import { proposal, shift, typedSizes } from './bulk.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, errorText, num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'

  const step = 25
  let rows = $state.raw(null)
  let error = $state('')
  let tab = $state('found')
  let most = $state(step)
  let failed = $state.raw([])
  let o = $state({ keepLast: true, info: false, sources: 'trash', ...JSON.parse(localStorage.mergeAll ?? '{}') })
  const chosen = new SvelteSet()
  const typed = new SvelteMap() // path -> sizes changed by the user
  const chapters = new SvelteMap() // path -> the chapters, once the row is seen

  const kinds = ['found', 'none', 'unknown']
  let looking = $derived(live.active.some((j) => j.kind === 'covers' && j.lane === 'user'))
  $effect(() => {
    live.changes; live.active.length
    api('GET', 'merge/all').then((r) => {
      for (const x of r) if (rows?.find((y) => y.path === x.path)?.mark !== x.mark) { typed.delete(x.path); chapters.delete(x.path) }
      rows = r
      error = ''
      for (const p of chosen) if (!r.some((x) => x.path === p)) chosen.delete(p)
    }, (e) => (error = e.message))
  })

  let shown = $derived((rows ?? []).filter((r) => r.covers === tab))
  const plan = (r) => proposal(r, typed.get(r.path), o.keepLast)
  let ready = $derived((rows ?? []).filter((r) => chosen.has(r.path)).map((r) => ({ r, p: plan(r) })).filter((x) => x.p.valid))
  let volumes = $derived(ready.reduce((n, x) => n + x.p.sizes.length, 0))

  // The chapters of a row are asked for when it comes into view.
  function seen(r) {
    return (node) => {
      const eye = new IntersectionObserver(([e]) => {
        if (!e.isIntersecting) return
        eye.disconnect()
        if (!chapters.has(r.path)) api('GET', 'merge', { path: r.path, series: r.series }).then((m) => chapters.set(r.path, m.chapters), () => {})
      }, { rootMargin: '300px' })
      eye.observe(node)
      return () => eye.disconnect()
    }
  }
  const toggle = (r) => { if (!chosen.delete(r.path)) chosen.add(r.path) }
  // A merge with a damaged chapter would fail: those are left to the user.
  let easy = $derived(shown.slice(0, most).filter((r) => !r.damaged))
  let allChosen = $derived(easy.length > 0 && easy.every((r) => chosen.has(r.path)))
  function toggleAll() {
    const all = allChosen
    for (const r of easy) all ? chosen.delete(r.path) : chosen.add(r.path)
  }

  async function look() {
    const r = await attempt(() => api('POST', 'merge/look'))
    if (r) toast(t('queued'))
  }
  async function create() {
    localStorage.mergeAll = JSON.stringify(o)
    const text = `${num(ready.length)} ${t('series')} · ${count(volumes, 'volume', 'volumes')}. ${t(o.sources === 'keep' ? 'bulkKeep' : 'bulkTrash')}`
    if (!(await ask({ title: 'mergeAll', text, ok: 'create' }))) return
    const body = { info: o.info, sources: o.sources, rows: ready.map(({ r, p }) => ({ path: r.path, mark: r.mark, sizes: p.sizes })) }
    const r = await attempt(() => api('POST', 'merge/all', {}, body))
    if (!r) return
    failed = r.failed
    if (r.queued) { chosen.clear(); toast(t('queued')) }
  }
</script>

<Header title={t('mergeAll')} sub={t('mergeAllSub')} crumbs={[[t('health'), link('health')]]}>
  <button onclick={look} disabled={looking || !rows?.some((r) => r.covers === 'unknown')}><Icon name="search" /> {t(looking ? 'lookingCovers' : 'lookNow')}</button>
  {#snippet compact()}<button class="icon plain" onclick={look} disabled={looking || !rows?.some((r) => r.covers === 'unknown')} aria-label={t(looking ? 'lookingCovers' : 'lookNow')}><Icon name="search" size={22} /></button>{/snippet}
</Header>

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !rows}<p class="body muted">{t('loading')}</p>
{:else}
  <div class="body col">
    <div class="row wrap"><div class="chips">
      {#each kinds as k (k)}<button class="filter" aria-pressed={tab === k} onclick={() => { tab = k; most = step }}>{t('covers_' + k)} {num(rows.filter((r) => r.covers === k).length)}</button>{/each}
    </div></div>
    <p class="muted small">{t('hint_covers_' + tab)}</p>
    <div class="row wrap options">
      <label class="check"><input type="checkbox" bind:checked={o.keepLast} /> {t('keepLast')}</label>
      <label class="check"><input type="checkbox" bind:checked={o.info} /> {t('makeInfo')}</label>
      <select bind:value={o.sources} aria-label={t('mergedChapters')}><option value="trash">{t('mergedChapters')}: {t('toTrash')}</option><option value="keep">{t('mergedChapters')}: {t('keepThem')}</option></select>
    </div>
    {#each failed as f (f.name)}<p class="error small" role="alert">{f.name}: {errorText(f.error)}</p>{/each}
    {#if shown.length}
      <label class="check"><input type="checkbox" checked={allChosen} disabled={!easy.length} onchange={toggleAll} /> {t('chooseShown')}</label>
      <ul>
        {#each shown.slice(0, most) as r (r.path)}
          {@const p = plan(r)}
          {@const list = chapters.get(r.path)}
          <li class="card" {@attach seen(r)}>
            <div class="row wrap">
              <input type="checkbox" checked={chosen.has(r.path)} onchange={() => toggle(r)} aria-label="{t('select')} {r.name}" />
              <a class="grow name" href={link('merge', { path: r.path })} title={t('openMerge')}><strong>{r.name}</strong></a>
              <span class="muted small">{count(r.chapters, 'chapter', 'chapters')}{r.volumes ? ` · ${count(r.volumes, 'volume', 'volumes')} ${t('already')}` : ''}</span>
              {#if r.damaged}<span class="badge bad">{num(r.damaged)} {t('damaged')}</span>{/if}
              <label class="row small">{t('perVolume')} <input class="sizes" value={p.sizes.join(', ')} onchange={(e) => typed.set(r.path, typedSizes(e.target.value))} spellcheck="false" /></label>
              {#if typed.has(r.path)}<button class="icon plain" onclick={() => typed.delete(r.path)} title={t('undo')} aria-label={t('undo')}><Icon name="undo" /></button>{/if}
            </div>
            {#if !p.valid}<p class="error small">{t('tooManyChapters')}</p>
            {:else}
              <ol>
                {#each p.sizes as n, i (i)}
                  {@const first = list?.[p.starts[i]]}
                  <li>
                    {#if first}
                      <a href={link('read', { path: `${r.path}/${first.name}`, n: 0 })} target="_blank" title={first.name}><Picture src={url('thumb', { path: `${r.path}/${first.name}`, n: -1, v: r.mark })} /></a>
                    {:else}<div class="blank"></div>{/if}
                    <div class="small"><strong>V{String(r.next + i).padStart(3, '0')}</strong>{first ? ` ${first.number}-${list[p.starts[i] + n - 1].number}` : ''}</div>
                    {#if i}
                      <div class="row"><button class="icon plain" onclick={() => typed.set(r.path, shift(p.sizes, i, -1))} title={t('cutEarlier')} aria-label="{t('cutEarlier')} V{r.next + i}"><Icon name="left" size={14} /></button>
                        <button class="icon plain" onclick={() => typed.set(r.path, shift(p.sizes, i, 1))} title={t('cutLater')} aria-label="{t('cutLater')} V{r.next + i}"><Icon name="right" size={14} /></button></div>
                    {/if}
                  </li>
                {/each}
              </ol>
              {#if p.loose}<p class="muted small">{t('leftLoose')}: {count(p.loose, 'chapter', 'chapters')}</p>{/if}
            {/if}
          </li>
        {/each}
      </ul>
      {#if shown.length > most}<button onclick={() => (most += step)}>{t('showMore')} ({num(shown.length - most)})</button>{/if}
    {:else}<p class="muted">{t('nothingHere')}</p>{/if}
  </div>

  <div class="foot row wrap">
    <strong>{num(ready.length)} {t('series')} · {count(volumes, 'volume', 'volumes')}</strong>
    <span class="grow"></span>
    <button class="primary" disabled={!volumes} onclick={create}><Icon name="merge" /> {t('create')} {count(volumes, 'volume', 'volumes')}</button>
  </div>
{/if}

<style>
  .body { flex: 1; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 14px; }
  .card { display: flex; flex-direction: column; gap: 12px; }
  .name { overflow-wrap: anywhere; min-width: 160px; }
  .sizes { width: 210px; }
  ol { list-style: none; margin: 0; padding: 0 0 6px; display: flex; gap: 12px; overflow-x: auto; }
  ol li { flex: 0 0 84px; }
  ol .icon { flex: 1; min-width: 0; min-height: 28px; }
  .blank { aspect-ratio: 300 / 440; background: var(--raised); border-radius: 3px; }
  .options { gap: 10px 20px; }
  :global(.phone) .row.wrap:has(> .chips) { display: block; }
  :global(.phone) .foot { bottom: var(--foot); padding: 8px 16px; }
  :global(.phone) .options > * { flex: 1 1 100%; }
  :global(.phone) ol .icon { width: auto; min-height: 36px; }
  .foot { position: sticky; bottom: 0; z-index: 5; gap: 16px; padding: 12px 24px; background: var(--panel); border-top: 1px solid var(--accent); }
</style>
