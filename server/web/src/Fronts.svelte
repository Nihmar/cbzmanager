<script module>
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { api, saveFirst } from './app.svelte.js'
  import { propose, wordsOf } from './fronts.js'
  import { t } from './i18n.svelte.js'

  // Out of the page: a long search goes on, and what it found stays, while the
  // user looks at something else.
  const found = new SvelteMap() // path of a series -> { list, at, sure, replace, error }
  const chosen = new SvelteSet()
  const run = $state({ kind: '', done: 0, total: 0, stop: false, error: '' })

  const pause = async (ms) => { for (let n = 0; n < ms && !run.stop; n += 200) await new Promise((r) => setTimeout(r, 200)) }
  async function ask1(source, name) {
    for (let again = 3; ; again--) {
      try { return await api('GET', 'images', { source, q: wordsOf(name) }) } catch (e) {
        if (!again || run.stop || e.message !== t('err_toomany')) throw e
        await pause(30_000)
      }
    }
  }
  async function search(list, source) {
    Object.assign(run, { kind: 'search', done: 0, total: list.length, stop: false, error: '' })
    for (const f of list) {
      if (run.stop) break
      try {
        const l = await ask1(source, f.name)
        const best = propose(l, f.name)
        found.set(f.path, { list: l, ...best, replace: f.cover })
        if (best.sure) chosen.add(f.path)
        else chosen.delete(f.path)
      } catch (e) { run.error = e.message; break } // the others would fail too
      if (++run.done < run.total) await pause(source === 'anilist' ? 2000 : 600) // it takes 30 a minute
    }
    run.kind = ''
  }
  async function save(list) {
    Object.assign(run, { kind: 'save', done: 0, total: list.length, stop: false, error: '' })
    for (const f of list) { // one that fails does not stop the others
      if (run.stop) break
      const p = found.get(f.path)
      try {
        await saveFirst(f.file, f.etag, () => api('POST', 'edit/fetch', { path: f.file }, { url: p.list[p.at].url }), p.replace)
        found.delete(f.path)
      } catch (e) { found.set(f.path, { ...p, error: e.message }) }
      chosen.delete(f.path)
      run.done++
    }
    run.kind = ''
  }
</script>

<script>
  import { ask, link, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num } from './i18n.svelte.js'
  import Picture from './Picture.svelte'
  import Row from './Row.svelte'

  const sources = { anilist: 'AniList', mangadex: 'MangaDex', openlibrary: 'Open Library' }
  let source = $state(localStorage.frontSource ?? 'anilist')
  let rows = $state.raw(null)
  let error = $state('')
  let query = $state('')
  let tab = $state([...found.values()].some((p) => p.list.length) ? 'proposed' : 'bare')

  async function load() {
    try { rows = await api('GET', 'fronts'); error = '' } catch (e) { error = e.message }
  }
  let saving = $derived(run.kind === 'save')
  $effect(() => { if (!saving) load() }) // at once, and after every saving

  const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
  const tabs = {
    bare: (f) => !f.cover && !found.get(f.path)?.list.length,
    proposed: (f) => found.get(f.path)?.list.length > 0,
    cover: (f) => f.cover && !found.get(f.path)?.list.length,
  }
  let inTab = $derived((rows ?? []).filter(tabs[tab]))
  let shown = $derived(inTab.filter((f) => fold(f.name).includes(fold(query.trim()))))
  let picked = $derived(inTab.filter((f) => chosen.has(f.path)))
  let all = $derived(shown.length > 0 && shown.every((f) => chosen.has(f.path)))
  // Without a choice the search is for all those shown, once; never for those
  // that have a cover.
  let todo = $derived(picked.length || tab === 'cover' ? picked : shown.filter((f) => !found.has(f.path)))

  const toggle = (f) => { if (!chosen.delete(f.path)) chosen.add(f.path) }
  function toggleAll() {
    const off = all
    for (const f of shown) off ? chosen.delete(f.path) : chosen.add(f.path)
  }
  function step(f, d) {
    const p = found.get(f.path)
    found.set(f.path, { ...p, at: (p.at + d + p.list.length) % p.list.length, sure: true })
  }
  function look() {
    localStorage.frontSource = source
    search(todo, source)
    tab = 'proposed'
  }
  async function write() {
    const text = `${count(picked.length, 'coverOne', 'coverMany')}. ${t('originalsToTrash')}`
    if (await ask({ title: 'frontsSave', text, ok: 'save' })) save(picked)
  }
  const show = (address) => url('images/show', { url: address, v: 1 })
</script>

<Header title={t('fronts')} sub={t('frontsSub')} crumbs={[[t('library'), link('library')]]}>
  <button onclick={load} disabled={saving}><Icon name="rev" /> {t('refresh')}</button>
  {#snippet compact()}<button class="icon plain" onclick={load} disabled={saving} aria-label={t('refresh')}><Icon name="rev" size={22} /></button>{/snippet}
</Header>

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !rows}<p class="body muted">{t('frontsLoading')}</p>
{:else}
  <div class="body col">
    <div class="tabs"><div class="chips">
      {#each Object.keys(tabs) as k (k)}<button class="filter" aria-pressed={tab === k} onclick={() => (tab = k)}>{t('fronts_' + k)} {num(rows.filter(tabs[k]).length)}</button>{/each}
    </div></div>
    <p class="muted small">{t('hint_fronts_' + tab)}</p>
    <div class="row wrap">
      <input class="grow" type="search" bind:value={query} placeholder={t('search')} aria-label={t('search')} />
      <label class="check"><input type="checkbox" checked={all} disabled={!shown.length} onchange={toggleAll} /> {t('chooseShown')}</label>
    </div>
    <ul class={{ few: tab !== 'proposed' }}>
      {#each shown as f (f.path)}
        {@const p = found.get(f.path)}
        {@const best = p?.list[p.at]}
        <Row>
          <div class={['card', { on: chosen.has(f.path) }]}>
            <label class="check"><input type="checkbox" checked={chosen.has(f.path)} onchange={() => toggle(f)} /> <strong class="name">{f.name}</strong></label>
            <!-- As in the grids: while something is selected a click selects, it does not
                 open; nor does the second of a double one, when the first emptied the selection. -->
            <div class="pair">
              <a href={link('folder', { path: f.path })} title={picked.length ? undefined : t('openSeries')} onclick={(e) => { if (picked.length || e.detail > 1) e.preventDefault(); if (picked.length) toggle(f) }}><Picture src={url('cover', { path: f.path, v: f.etag })} alt={t('firstNow')} /></a>
              {#if best}
                <Icon name="right" />
                <button type="button" class="plain new" aria-pressed={chosen.has(f.path)} onclick={() => toggle(f)}><Picture src={show(best.thumb)} fit="contain" alt={best.title} /></button>
              {/if}
            </div>
            {#if best}
              <p class="small name">{best.title} {#if !p.sure}<span class="badge">{t('toCheck')}</span>{/if}</p>
              <div class="row">
                {#if p.list.length > 1}
                  <button class="icon" onclick={() => step(f, -1)} aria-label={t('previous')} title={t('previous')}><Icon name="left" /></button>
                  <span class="muted small">{p.at + 1}/{p.list.length}</span>
                  <button class="icon" onclick={() => step(f, 1)} aria-label={t('next')} title={t('next')}><Icon name="right" /></button>
                {/if}
                <span class="grow"></span>
                <button class="icon plain" onclick={() => { found.delete(f.path); chosen.delete(f.path) }} aria-label={t('dropIt')} title={t('dropIt')}><Icon name="x" /></button>
              </div>
              <label class="check small"><input type="checkbox" checked={p.replace} onchange={(e) => found.set(f.path, { ...p, replace: e.target.checked })} /> {t('replaceFirst')}</label>
              {#if p.error}<p class="error small" role="alert">{p.error}</p>{/if}
            {:else if p}<p class="muted small">{t('notFound')}</p>{/if}
          </div>
        </Row>
      {/each}
    </ul>
    {#if !shown.length}<p class="muted">{t(run.kind === 'search' && tab === 'proposed' ? 'searching' : 'nothingHere')}</p>{/if}
  </div>

  <div class="foot row wrap">
    {#if run.error}<p class="error small all" role="alert">{run.error}</p>{/if}
    {#if run.kind}
      <progress class="grow" max={run.total} value={run.done} aria-label={t(saving ? 'working' : 'searching')}></progress>
      <span>{num(run.done)}/{num(run.total)}</span>
      <button disabled={run.stop} onclick={() => (run.stop = true)}><Icon name="x" /> {t('cancelJob')}</button>
    {/if}
    {#if tab === 'proposed'}
      {#if !saving}<span class="grow"></span><button class="primary" disabled={!picked.length || !!run.kind} onclick={write}><Icon name="check" /> {t('save')} {count(picked.length, 'coverOne', 'coverMany')}</button>{/if}
    {:else if !run.kind}
      <label class="row">{t('source')} <select bind:value={source}>{#each Object.entries(sources) as [k, name] (k)}<option value={k}>{name}</option>{/each}</select></label>
      <span class="grow"></span>
      <button class="primary" disabled={!todo.length} onclick={look}><Icon name="search" /> {t('searchFor')} {num(todo.length)} {t('series')}</button>
    {/if}
  </div>
{/if}

<style>
  .body { flex: 1; }
  .tabs { display: flex; gap: 8px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 14px; --tall: 300px; }
  .few { grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); --tall: 250px; }
  .card { display: flex; flex-direction: column; gap: 10px; height: 100%; }
  .card.on { border-color: var(--accent); }
  .name { overflow-wrap: anywhere; }
  .pair { display: flex; align-items: center; gap: 8px; }
  .pair > a, .new { flex: 0 1 104px; min-width: 0; }
  .pair > :global(svg) { flex: none; color: var(--muted); }
  .new { min-height: 0; padding: 0; border: 0; border-radius: 3px; }
  .new[aria-pressed='true'] { outline: 3px solid var(--accent); }
  .all { flex-basis: 100%; }
  .foot { position: sticky; bottom: 0; z-index: 5; gap: 10px 16px; padding: 12px 24px; background: var(--panel); border-top: 1px solid var(--accent); }
  progress { min-width: 100px; height: 8px; }
  :global(.phone) .tabs { display: block; }
  :global(.phone) .foot { bottom: var(--foot); padding: 8px 16px; }
  :global(.phone) .foot .primary { flex: 1; }
</style>
