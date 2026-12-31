<script>
  import { untrack } from 'svelte'
  import { api, app, ask, attempt, base, link, live, phone, shortName, startJob, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, t } from './i18n.svelte.js'
  import { clean, picture, ready, same, samples, steps } from './recipe.js'

  let path = $derived(app.route.path)
  let name = $derived(base(path))
  let files = $state.raw(null)
  let error = $state('')
  let r = $state.raw(clean(ready[0]))
  let last = $state.raw(Object.fromEntries(steps)) // values to go back to when a step is switched on again
  let saved = $state.raw([])
  let current = $state(0) // which of the samples is shown large
  let shown = $state.raw([]) // answers of the server for the samples
  let big = $state.raw(null)
  let any = $derived(Object.keys(r).length > 0)

  // A second one would drop and cut again what the first already did.
  let sent = $state(false)
  let running = $derived(live.active.some((j) => j.kind === 'recipe' && [name, files?.length === 1 && files[0].name].includes(j.label)))
  async function apply() {
    if (sent || running) return
    sent = true
    await startJob('recipe', files.map((f) => f.path), { recipe: r })
    setTimeout(() => (sent = false), 2000) // by then running knows
  }
  const marks = (l) => l?.map((f) => f.path + f.etag).join()
  let opened = ''
  // Again when files changed, but not at every file of the job.
  $effect(() => {
    live.changes
    const p = path
    const now = p + app.route.files
    const only = app.route.files ? new Set(JSON.parse(app.route.files)) : null
    if (opened !== now) { opened = now; files = null; current = 0 }
    else if (running) return
    api('GET', 'folder', { path: p }).then((f) => {
      if (opened !== now) return
      const l = f.files.filter((x) => /\.cbz$/i.test(x.name) && x.kind !== 'backup' && x.pages && (!only || only.has(x.name)))
      if (marks(l) !== marks(untrack(() => files))) files = l
      error = ''
    }, (e) => (error = e.message))
  })
  attempt(() => api('GET', 'recipes')).then((l) => { if (l) saved = l })
  let tries = $derived(samples(files ?? []))

  const drop = (l) => l.forEach((x) => x?.src?.forEach(URL.revokeObjectURL))
  async function cook([f, n], recipe, small) {
    try {
      const v = await api('POST', 'recipe', { path: f.path }, { n, recipe, small })
      return { ...v, pictures: null, src: v.pictures.map(picture) }
    } catch (e) { return { error: e.message } }
  }
  function follow(list, small, show) {
    let old = false
    const recipe = r
    const timer = setTimeout(async () => {
      const l = await Promise.all(list.map((x) => cook(x, recipe, small)))
      if (old) drop(l)
      else show(l)
    }, 250)
    return () => { old = true; clearTimeout(timer) }
  }
  $effect(() => follow(tries, true, (l) => { drop(shown); shown = l }))
  $effect(() => follow(tries.slice(current, current + 1), false, (l) => { drop([big]); big = l[0] ?? null }))
  $effect(() => () => { drop(shown); drop([big]) })

  function flip(k, on) {
    if (r[k]) last = { ...last, [k]: r[k] }
    r = clean({ ...r, [k]: on ? last[k] : 0 })
  }
  const value = (k) => ({ first: () => count(r.first, 'page', 'pages'), last: () => count(r.last, 'page', 'pages'), crop: () => `≤ ${r.crop}%`, black: () => `${r.black}%`, width: () => `${r.width} px` }[k]?.() ?? t('step_' + k + '_how'))
  const says = (v) => !v ? '' : v.error ?? (v.gone ? t('pageGoes') : [v.coloured && (r.black || r.yellow) && t('colouredPage'), v.cropped && t('wasCut'), v.pictures !== undefined && v.src?.length > 1 && t('wasSplit')].filter(Boolean).join(', ') || t(v.changed ? 'inOrder' : 'staysSame'))
  const label = ([f, n]) => `${shortName(f.name, name)}, ${t('page')} ${n + 1}`

  let all = $derived([...ready.map((x) => ({ ...x, name: t(x.key) })), ...saved])
  let which = $derived(all.findIndex((x) => same(x, r)))
  const store = async (list) => { if (await attempt(() => api('PUT', 'recipes', {}, list), t('saved'))) saved = list }
  async function keep() {
    const typed = (await ask({ title: 'saveRecipe', label: 'recipeName', input: '', ok: 'save' }))?.trim()
    if (typed) store([...saved.filter((x) => x.name !== typed), { ...r, name: typed }])
  }
</script>

<Header title={t('recipe')} sub={phone.current ? name : t('recipeSub')} crumbs={[[t('library'), link('library')], [name, link('folder', { path })]]} />

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !files}<p class="body muted">{t('loading')}</p>
{:else if !files.length}<p class="body muted">{t('nothingHere')}</p>
{:else}
  <div class="split">
    <div class="body col grow">
      {#if tries[current]}
        {@const [f, n] = tries[current]}
        <div class="pair">
          <figure><figcaption><h2>{t('before')}</h2> <span class="muted small">{label(tries[current])}</span></figcaption><img src={url('page', { path: f.path, n, v: f.etag })} alt={t('before')} /></figure>
          <figure><figcaption><h2>{t('after')}</h2> <span class="muted small">{says(big)}</span></figcaption>
            <div class={['made', { gone: big?.gone }]}>{#each big?.src ?? [] as s (s)}<img src={s} alt={t('after')} />{/each}</div></figure>
        </div>
      {/if}
      <h2>{t('spotCheck')} <span class="muted small">{t('spotCheckHint')}</span></h2>
      <ul class="samples">
        {#each tries as s, i (label(s))}
          <li><button type="button" class={['plain', { on: i === current }]} aria-pressed={i === current} onclick={() => (current = i)}>
            <span class={['small-made', { gone: shown[i]?.gone }]}>{#each shown[i]?.src ?? [] as x (x)}<img src={x} alt="" />{/each}</span>
            <span class="small">{label(s)}</span><span class="small muted">{says(shown[i])}</span></button></li>
        {/each}
      </ul>
    </div>
    <aside class="col">
      <label class="field">{t('recipe')}
        <select value={which} onchange={(e) => (r = clean(all[e.target.value]))}>
          <option value={-1} hidden>{t('ownRecipe')}</option>
          {#each all as x, i (i)}<option value={i}>{x.name}</option>{/each}
        </select></label>
      <ol>
        {#each steps as [k, , least, most] (k)}
          <li class="card">
            <label class="check"><input type="checkbox" checked={!!r[k]} onchange={(e) => flip(k, e.target.checked)} /> <strong class="grow">{t('step_' + k)}</strong> {#if r[k]}<span class="muted small">{value(k)}</span>{/if}</label>
            {#if r[k] && least !== undefined}<input type="range" aria-label={t('step_' + k)} min={least} max={most} step={k === 'width' ? 100 : 1} value={r[k]} oninput={(e) => (r = { ...r, [k]: +e.target.value })} />{/if}
          </li>
        {/each}
      </ol>
      <div class="row wrap">
        <button disabled={!any || which >= 0} onclick={keep}><Icon name="plus" /> {t('saveRecipe')}</button>
        {#if which >= ready.length}<button class="danger" onclick={() => store(saved.filter((_, i) => i !== which - ready.length))}><Icon name="trash" /> {t('removeShort')}</button>{/if}
        <button class="plain" disabled={!any} onclick={() => (r = {})}><Icon name="undo" /> {t('clear')}</button>
      </div>
      <div class="col end">
        <p class="muted small">{t('recipeHint')} {t('originalsToTrash')}</p>
        <button class="primary" disabled={!any || sent || running} onclick={apply}><Icon name="zap" /> {t('applyTo')} {count(files.length, 'archive', 'archives')}</button>
      </div>
    </aside>
  </div>
{/if}

<style>
  .split { display: flex; align-items: flex-start; }
  .pair { display: flex; flex-wrap: wrap; gap: 20px; }
  figure { flex: 1 1 260px; min-width: 0; max-width: 520px; margin: 0; }
  figcaption { display: flex; flex-wrap: wrap; align-items: baseline; gap: 10px; margin-bottom: 8px; }
  figure img { display: block; width: 100%; border-radius: 3px; background: var(--raised); }
  .made { display: flex; gap: 6px; min-height: 200px; }
  .made img { flex: 1; min-width: 0; align-self: flex-start; }
  .gone { opacity: 0.25; }
  .samples { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(116px, 1fr)); gap: 14px; }
  .samples button { display: flex; flex-direction: column; align-items: stretch; gap: 4px; width: 100%; height: 100%; min-height: 0; padding: 4px; text-align: left; white-space: normal; justify-content: flex-start; }
  .samples .on { outline: 3px solid var(--accent); }
  .small-made { display: flex; gap: 3px; align-items: center; aspect-ratio: 2 / 3; background: var(--raised); border-radius: 3px; overflow: hidden; }
  .small-made img { flex: 1; min-width: 0; width: 100%; max-height: 100%; object-fit: contain; }
  aside { position: sticky; top: 0; flex: none; width: 350px; max-height: 100vh; overflow: auto; padding: 20px; background: var(--panel); border-left: 1px solid var(--line); gap: 14px; }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li.card { padding: 10px 14px; background: var(--bg); }
  .check { align-items: center; min-height: 28px; cursor: pointer; }
  li input[type='range'] { width: 100%; margin: 6px 0 0; }
  .end { border-top: 1px solid var(--line); padding-top: 14px; }
  :global(.phone) .split { display: block; }
  :global(.phone) aside { position: static; width: auto; max-height: none; border: 0; border-top: 1px solid var(--line); }
  :global(.phone) .pair { flex-wrap: nowrap; gap: 10px; }
  :global(.phone) figure { flex-basis: 0; }
  :global(.phone) .samples { display: flex; overflow-x: auto; padding: 4px; }
  :global(.phone) .samples li { flex: 0 0 104px; }
</style>
