<script>
  import { untrack } from 'svelte'
  import { api, app, attempt, base, link, live, phone, stem, toast, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'
  import Sheet from './Sheet.svelte'

  const saved = JSON.parse(localStorage.merge ?? '{}')
  let path = $derived(app.route.path)
  let plan = $state.raw(null)
  let files = $state.raw({}) // name -> what is known about it
  let error = $state('')
  let covers = $state.raw(null) // { covers, sizes }
  let series = $state('')
  let custom = $state(false)
  let from = $state('')
  let to = $state('')
  let per = $state('')
  let force = $state(false)
  let list = $state.raw([]) // sizes of the volumes in custom mode
  let undo = $state.raw([])
  let options = $state(false) // on a phone they are in a sheet
  let started = $state.raw({}) // series -> the merge started here
  let before = null // what the merge began from
  let merges = $derived(live.active.filter((j) => j.kind === 'merge').map((j) => j.id).join())
  let o = $state({ info: false, sources: 'trash', cores: 0, ...saved })

  $effect(() => {
    live.changes
    api('GET', 'folder', { path }).then((f) => { files = Object.fromEntries(f.files.map((x) => [x.name, x])) }, (e) => (error = e.message))
  })
  $effect(() => {
    live.changes; merges
    const q = { path, series, per: per || 0, force, from: from === '' ? '' : from, to: to === '' ? '' : to }
    const timer = setTimeout(async () => {
      try {
        const next = await api('GET', 'merge', q)
        // The chapters leave one by one: what was asked for stays in view.
        plan = next.job && plan?.series === next.series ? { ...plan, job: next.job } : next
        if (before !== null && !next.job && stateOf(next) !== before) { // merged: the old division is of no use
          before = null
          list = undo = []
          custom = false
          from = to = ''
        }
        error = ''
        if (!series) series = plan.series
      } catch (e) { error = e.message }
    }, untrack(() => plan) ? 200 : 0) // its own answer must not start it again
    return () => clearTimeout(timer)
  })
  const stateOf = (p) => `${p.series} ${p.next} ${p.chapters.map((c) => c.name)}`
  let now = $derived(plan ? stateOf(plan) : '')
  let busy = $derived(!!plan?.job)
  // Looking at every first page takes a while on a large series.
  $effect(() => {
    const s = series, p = path
    now
    if (busy) return
    covers = null
    if (s) api('GET', 'merge/covers', { path: p, series: s }).then((c) => { if (s === series && p === path) covers = c }, () => {})
  })

  let chapters = $derived((plan?.chapters ?? []).filter((c) => (from === '' || c.number >= from) && (to === '' || c.number <= to)))
  let whole = $derived(from === '' && to === '')
  let sizes = $derived(custom ? list : (plan?.sizes ?? []))
  let volumes = $derived.by(() => {
    let at = 0
    const out = []
    for (const [i, n] of sizes.entries()) {
      if (at + n > chapters.length) break
      out.push({ name: `V${String(plan.next + i).padStart(3, '0')}`, at, list: chapters.slice(at, (at += n)) })
    }
    return Object.assign(out, { used: at })
  })
  let rest = $derived(chapters.slice(volumes.used))
  let found = $derived(whole && covers ? chapters.filter((c, i) => covers.covers[i]) : [])
  let starts = $derived(new Set(volumes.map((v) => v.list[0].name)))
  let badly = $derived(!custom && covers?.sizes && String(covers.sizes) !== String(sizes))
  let asCovers = $derived(custom && !!covers?.sizes && String(covers.sizes) === String(list))
  let damaged = $derived(volumes.flatMap((v) => v.list).filter((c) => files[c.name]?.problems.length))

  const pages = (cs) => cs.reduce((n, c) => n + (files[c.name]?.pages ?? 0), 0)
  const range = (cs) => (cs.length === 1 ? `${t('chapter')} ${cs[0].number}` : `${t('chapters')} ${cs[0].number}-${cs.at(-1).number}`)
  const label = (c) => stem(c.name).slice(series.length + 3)

  function setList(l) { undo = [...undo, list]; list = l }
  function useSuggestion() { custom = true; setList(covers.sizes) }
  function startCustom() { if (!list.length) list = [...(plan?.sizes ?? [])] }
  // A cut before chapter i: a new volume starts there, or no longer does.
  function toggle(i) {
    if (!custom) { custom = true; startCustom() }
    const cuts = new Set([0])
    let at = 0
    for (const v of volumes) cuts.add((at += v.list.length))
    if (cuts.has(i)) cuts.delete(i)
    else cuts.add(i)
    // What follows the last cut stays loose, unless the cut was put there now.
    const end = i > volumes.used ? [...cuts, i] : [...cuts]
    const sorted = [...new Set(end)].sort((a, b) => a - b)
    setList(sorted.slice(1).map((c, k) => c - sorted[k]))
  }
  const text = $derived(list.join(', '))
  const typed = (s) => setList(s.split(/[^\d]+/).map(Number).filter((n) => n > 0))

  const back = () => { list = undo.at(-1); undo = undo.slice(0, -1) }
  async function create() {
    localStorage.merge = JSON.stringify({ ...o, sources: o.sources === 'delete' ? 'trash' : o.sources })
    const used = volumes.flatMap((v) => v.list.map((c) => c.name))
    const r = await attempt(() => api('POST', 'merge', {}, { dir: path, series, chapters: used, sizes: volumes.map((v) => v.list.length), ...o }))
    if (!r) return
    before = now
    started = { ...started, [series]: r.id }
    plan = { ...plan, job: r.id }
    toast(t('queued'))
  }
  let job = $derived.by(() => {
    const id = plan?.job || started[plan?.series]
    return id && [...live.active, ...live.recent].find((j) => j.id === id)
  })
</script>

<Header title={t('mergeTitle')} sub={plan && `${series} · ${phone.current ? count(chapters.length, 'chapter', 'chapters') : t('mergeSub')}`} crumbs={[[t('library'), link('library')], [base(path), link('folder', { path })]]}>
  {#snippet compact()}<button class="icon plain" disabled={!undo.length} onclick={back} aria-label={t('undo')}><Icon name="undo" size={22} /></button>{/snippet}
</Header>

{#snippet picture(c, i)}
  {#if files[c.name]}<Picture src={url('thumb', { path: files[c.name].path, n: -1, v: files[c.name].etag })}>
    {#if files[c.name].problems.length}<span class="badge bad tag">{t('damaged')}</span>{:else if whole && covers?.covers[i]}<span class="badge tag">{t('cover')}</span>{/if}
  </Picture>{/if}
  <span class="small">{label(c)}</span>
{/snippet}
{#snippet tile(c, i)}
  {#if phone.current}
    <li><button type="button" class={['tap', { first: starts.has(c.name) || i === volumes.used }]} disabled={busy} onclick={() => { if (i) toggle(i) }} aria-label="{t('cutHere')}: {c.name}" aria-pressed={starts.has(c.name)}
      oncontextmenu={(e) => { e.preventDefault(); open(link('read', { path: `${path}/${c.name}`, n: 0 }), '_blank') }}>{@render picture(c, i)}</button></li>
  {:else}
  <li>
    <button type="button" class={['cut', { on: starts.has(c.name) || i === volumes.used }]} disabled={i === 0} onclick={() => toggle(i)}
      title={t('cutHere')} aria-label="{t('cutHere')}: {c.name}" aria-pressed={starts.has(c.name)}></button>
    <a href={link('read', { path: `${path}/${c.name}` })} target="_blank" title={c.name}>
      {@render picture(c, i)}
    </a>
  </li>
  {/if}
{/snippet}

{#snippet suggestion()}
  {#if !covers}<p class="muted small">{t('lookingCovers')}</p>
  {:else if covers.sizes && (badly || custom) && String(covers.sizes) !== String(sizes) && whole}
    <div class="hint col">
      <strong>{t('coversFound')}</strong>
      <span class="small">{num(found.length)} {t('coversAt')} {found.slice(0, 12).map((c) => c.number).join(', ')}{found.length > 12 ? '…' : ''}. {t('coversMaybe')}</span>
      <button type="button" onclick={useSuggestion}>{t('useSuggestion')}</button>
    </div>
  {/if}
{/snippet}
{#snippet broken()}
  {#if damaged.length}<p class="error small"><Icon name="warn" /> {num(damaged.length)} {t('damagedInside')} {damaged.slice(0, 8).map((c) => c.number).join(', ')}</p>{/if}
{/snippet}
{#snippet choices()}
  <form class="panel col" onsubmit={(e) => { e.preventDefault(); if (phone.current) options = false; else create() }}>
    {#if plan.all.length > 1}
      <label class="field">{t('seriesHead')} <select bind:value={series}>{#each plan.all as s (s)}<option>{s}</option>{/each}</select></label>
    {/if}
    {#if phone.current}
      {#if covers?.sizes && whole}<label class="check"><input type="radio" name="way" checked={asCovers} onchange={useSuggestion} /> <span>{t('byCovers')}<small>{t('byCoversHint')}</small></span></label>{/if}
    {:else}<h2>{t('howToDivide')}</h2>{/if}
    <label class="check"><input type="radio" name="way" checked={!custom} onchange={() => (custom = false)} /> <span>{t('fixed')}<small>{t('fixedHint')}</small></span></label>
    <label class="check"><input type="radio" name="way" checked={custom && !(phone.current && asCovers)} onchange={() => { custom = true; startCustom() }} /> <span>{t('custom')}<small>{t('customHint')}</small></span></label>
    <div class="row">
      <label class="field grow">{t('fromChapter')} <input type="number" min="0" bind:value={() => from, (v) => (from = v ?? '')} placeholder={String(plan.chapters[0].number)} /></label>
      <label class="field grow">{t('toChapter')} <input type="number" min="0" bind:value={() => to, (v) => (to = v ?? '')} placeholder={String(plan.chapters.at(-1).number)} /></label>
    </div>
    {#if custom}
      <label class="field">{t('perVolume')} <input value={text} onchange={(e) => typed(e.target.value)} spellcheck="false" placeholder="5, 6, 5" /></label>
      <p class="muted small">{t('sequenceHint')}</p>
      <div class="row"><button type="button" disabled={!undo.length} onclick={back}><Icon name="undo" /> {t('undo')}</button>
        <button type="button" disabled={!list.length} onclick={() => setList([])}>{t('clear')}</button></div>
      <p class="muted small">{num(volumes.used)} {t('of')} {num(chapters.length)} {t('assigned')}</p>
    {:else}
      <label class="field">{t('perVolume')} <input type="number" min="1" bind:value={() => per, (v) => (per = v ?? '')} placeholder="{t('automatic')}: {num(plan.per, 2)}" /></label>
      <label class="check"><input type="checkbox" bind:checked={force} /> {t('forceRest')}</label>
    {/if}

    {#if !phone.current}{@render suggestion()}{/if}

    <h2>{t('result')}</h2>
    <label class="check"><input type="checkbox" bind:checked={o.info} /> {t('makeInfo')}</label>
    <label class="field">{t('mergedChapters')}
      <select bind:value={o.sources}><option value="trash">{t('toTrash')}</option><option value="keep">{t('keepThem')}</option><option value="delete">{t('forGood')}</option></select>
    </label>
    <p class="muted small">{t('afterCheck')}</p>
    {#if phone.current}<button class="primary">{t('showVolumes')}</button>
    {:else}
      {@render broken()}
      <button class={o.sources === 'delete' ? 'danger' : 'primary'} disabled={busy || !volumes.length}>{t('create')} {count(volumes.length, 'volume', 'volumes')}</button>
      {#if !volumes.length}<p class="muted small">{t('err_fewchapters')}</p>{/if}
    {/if}
  </form>
{/snippet}

{#if job}
  <div class="job row wrap" role="status">
    {#if busy || !['done', 'cancelled'].includes(job.state)}
      <strong>{t('merging')}</strong>
      <progress class="grow" max={job.counts.total} value={job.counts.ok + job.counts.skipped + job.counts.errors} aria-label={t('merging')}></progress>
      <span class="small">{num(job.counts.ok)} {t('of')} {count(job.counts.total, 'volume', 'volumes')}</span>
    {:else if job.state === 'done' && !job.counts.errors}<strong class="grow">{t('merged')}: {count(job.counts.ok, 'volume', 'volumes')}</strong>
    {:else}<strong class="grow error">{t(job.state === 'done' ? 'mergeFailed' : 'mergeStopped')}</strong>{/if}
    <a class="button" href={link('job', { id: job.id })}>{t('details')}</a>
  </div>
{/if}

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !plan}<p class="body muted">{t('loading')}</p>
{:else if !plan.chapters.length}<p class="body muted">{t('noChapters')}</p>
{:else}
  <div class="split">
    <div class="body grow">
      {#if phone.current}
        <p class="muted small">{t('tapHint')}</p>
        {@render suggestion()}
        {@render broken()}
        {#if !volumes.length}<p class="muted small">{t('err_fewchapters')}</p>{/if}
      {/if}
      {#each volumes as v (v.name)}
        <section>
          <div class="row head"><h2>{phone.current ? '' : series} {v.name}</h2><span class="muted small">{range(v.list)}{phone.current ? '' : ` · ${count(v.list.length, 'chapter', 'chapters')}`} · {count(pages(v.list), 'page', 'pages')}</span></div>
          <ul>{#each v.list as c, i (c.name)}{@render tile(c, v.at + i)}{/each}</ul>
        </section>
      {/each}
      {#if rest.length}
        <section class="rest">
          <div class="row head"><h2>{t('leftLoose')}</h2><span class="muted small">{range(rest)} · {count(rest.length, 'chapter', 'chapters')}</span></div>
          <ul>{#each rest as c, i (c.name)}{@render tile(c, volumes.used + i)}{/each}</ul>
        </section>
      {/if}
    </div>

    {#if !phone.current}{@render choices()}{/if}
  </div>
  {#if phone.current}
    <div class="actions">
      <button onclick={() => (options = true)}><Icon name="gear" /> {t('options')}</button>
      <button class={['grow', o.sources === 'delete' ? 'danger' : 'primary']} disabled={busy || !volumes.length} onclick={create}><Icon name="merge" /> {t('create')} {count(volumes.length, 'volume', 'volumes')}</button>
    </div>
    {#if options}<Sheet title={t('howToDivide')} onclose={() => (options = false)}>{@render choices()}</Sheet>{/if}
  {/if}
{/if}

<style>
  .job { gap: 14px; padding: 12px 24px; background: var(--panel); border-bottom: 1px solid var(--line); }
  progress { min-width: 120px; height: 6px; }
  .split { display: flex; align-items: flex-start; }
  section { margin-bottom: 26px; }
  .head { margin-bottom: 10px; gap: 14px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(92px, 1fr)); gap: 12px 0; }
  li { display: flex; min-width: 0; content-visibility: auto; contain-intrinsic-size: auto 150px; }
  li a { flex: 1; min-width: 0; color: var(--text); text-decoration: none; }
  .cut { flex: none; width: 14px; min-height: 0; padding: 0; margin-bottom: 20px; border: 0; background: none; display: flex; }
  .cut::before { content: ''; width: 4px; height: 100%; border-radius: 2px; background: transparent; }
  .cut:hover:not(:disabled)::before, .cut:focus-visible::before { background: var(--muted); }
  .cut.on::before { background: var(--accent); }
  .cut:disabled { opacity: 1; }
  .rest { opacity: 0.75; }
  .tag { position: absolute; left: 4px; bottom: 4px; }
  .panel { flex: none; position: sticky; top: 0; width: 350px; max-height: 100vh; overflow: auto; padding: 18px 20px 24px; background: var(--panel); border-left: 1px solid var(--line); gap: 14px; }
  .hint { gap: 8px; padding: 14px; border: 1px solid var(--accent); border-radius: 6px; }
  .error { display: flex; gap: 8px; }
  :global(.phone) .split { display: block; }
  :global(.phone) .body { display: flex; flex-direction: column; gap: 10px; }
  :global(.phone) .panel { position: static; width: auto; max-height: none; padding: 0; border: 0; }
  :global(.phone) .job { padding: 10px 16px; }
  :global(.phone) section { margin: 0; padding: 12px 0 10px; background: var(--panel); border: 1px solid var(--line); border-radius: 12px; }
  :global(.phone) .head { justify-content: space-between; padding: 0 14px; }
  :global(.phone) ul { display: flex; gap: 6px; padding: 2px 14px 4px; overflow-x: auto; scrollbar-width: none; }
  :global(.phone) li { display: block; flex: 0 0 60px; content-visibility: visible; }
  .tap { display: block; width: 100%; min-height: 0 !important; padding: 0; border: 0; background: none; font-weight: 400; user-select: none; -webkit-touch-callout: none; }
  .tap :global(.picture) { margin-bottom: 4px; border-radius: 5px; }
  .tap.first :global(.picture) { box-shadow: 0 0 0 2px var(--accent); }
</style>
