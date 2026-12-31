<script>
  import { api, app, attempt, base, go, link, live, phone, toast, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import { better, chosen, outcome } from './versus.js'

  let path = $derived(app.route.path)
  let other = $derived(app.route.with ?? '')
  let name = $derived(base(path))
  let found = $state.raw(null)
  let error = $state('')
  let keep = $state.raw({}) // key -> 'A' or 'B'
  let current = $state('')
  let n = $state(0) // the page seen
  let shift = $state(0) // how many pages later the same one is in B
  let edge = $state(50)
  let trashB = $state(false)

  $effect(() => { path; other; found = null; keep = {}; current = ''; n = shift = 0 })
  $effect(() => {
    live.changes
    const [a, b] = [path, other]
    if (!b) return
    api('GET', 'versus', { path: a, with: b }).then((r) => {
      if (a !== path || b !== other) return
      found = r
      error = ''
      if (!r.pairs.some((p) => p.key === current)) show(r.pairs.find((p) => p.a && p.b) ?? r.pairs[0])
    }, (e) => (error = e.message))
  })
  function show(p) {
    current = p?.key ?? ''
    shift = 0
    n = Math.min(8, Math.floor(((p?.a ?? p?.b)?.pages ?? 1) / 2)) // the first ones are often credits
  }
  let pair = $derived(found?.pairs.find((p) => p.key === current))
  let pages = $derived(Math.max(pair?.a?.pages ?? 0, pair?.b?.pages ?? 0))
  let sum = $derived(outcome(found?.pairs ?? [], keep))
  let running = $derived(live.active.some((j) => j.kind === 'pick' && j.label === name))
  const setAll = (f) => (keep = Object.fromEntries(found.pairs.map((p) => [p.key, f(p)])))
  const page = (v, i) => (v && i >= 0 && i < v.pages ? url('page', { path: v.path, n: i, v: v.etag }) : '')
  let why = $derived.by(() => {
    const { a, b } = pair ?? {}
    if (!a || !b) return t(a ? 'onlyInA' : 'onlyInB')
    if (a.pages !== b.pages) return `${t('version')} ${a.pages > b.pages ? 'A' : 'B'}: ${count(Math.abs(a.pages - b.pages), 'pageMore', 'pagesMore')}`
    if (a.width !== b.width) return `${t('samePages')}: ${t('largerOne')} ${a.width > b.width ? 'A' : 'B'} (${Math.max(a.width, b.width)} px / ${Math.min(a.width, b.width)} px)`
    return t('noDifference')
  })
  async function start() {
    if (await attempt(() => api('POST', 'versus', { path, with: other }, { picks: sum.picks, trash: trashB }))) { toast(t('queued')); keep = {} }
  }

  // The second folder is looked for from the one that holds the first.
  let place = $state.raw(null)
  const browse = async (p) => { place = (await attempt(() => api('GET', 'browse', { path: p }))) ?? place }
  $effect(() => { if (!other) browse('') })
</script>

<Header title={t('versus')} sub={phone.current ? name : t('versusSub')} crumbs={[[t('library'), link('library')], [name, link('folder', { path })]]}>
  {#if other}<button onclick={() => go('versus', { path })}><Icon name="folder" /> {t('otherFolder')}</button>{/if}
  {#snippet compact()}{#if other}<button class="icon plain" onclick={() => go('versus', { path })} aria-label={t('otherFolder')}><Icon name="folder" /></button>{/if}{/snippet}
</Header>

{#if !other}
  <div class="body"><section class="card col choose">
    <h2>{t('whereIsB')}</h2>
    {#if place}
      {#if place.path}<p class="muted small where">{place.path}</p>{/if}
      <div class="dirs">
        {#if place.path}<button class="plain" onclick={() => browse(place.parent)}><Icon name="up" /> <span class="grow">{t('up')}</span></button>{/if}
        {#each place.dirs.filter((d) => d.path !== path) as d (d.path)}
          <button class="plain" onclick={() => browse(d.path)}><Icon name="folder" /> <span class="grow">{d.name}</span> {#if d.archives}<span class="muted small">{num(d.archives)}</span>{/if}</button>
        {/each}
      </div>
      <button class="primary" disabled={!place.path || place.path === path} onclick={() => go('versus', { path, with: place.path })}><Icon name="merge" /> {t('compareThis')}</button>
    {/if}
  </section></div>
{:else if error}<p class="body error" role="alert">{error}</p>
{:else if !found}<p class="body muted">{t('loading')}</p>
{:else if !found.pairs.length}<p class="body muted">{t('nothing')}</p>
{:else}
  <div class="split">
    <div class="body col grow">
      <div class="row wrap"><h2 class="grow">{current}, {t('page')} {num(n + 1)}</h2>
        <button class="icon" disabled={n <= 0} onclick={() => n--} aria-label={t('previousPage')}><Icon name="left" /></button>
        <button class="icon" disabled={n + 1 >= pages} onclick={() => n++} aria-label={t('nextPage')}><Icon name="right" /></button>
        {#if pair?.a && pair?.b}<label class="row small">{t('shiftB')} <input class="n" type="number" bind:value={shift} min={-pages} max={pages} /></label>{/if}
      </div>
      {#if pair?.a && pair?.b}
        <div class="stage">
          {#if page(pair.b, n + (shift || 0))}<img src={page(pair.b, n + (shift || 0))} alt={t('pageOfB')} />{:else}<span class="muted">{t('noPageB')}</span>{/if}
          <div class="top" style:clip-path="inset(0 {100 - edge}% 0 0)">{#if page(pair.a, n)}<img src={page(pair.a, n)} alt={t('pageOfA')} />{/if}</div>
          <i style:left="{edge}%"></i><b>A</b><b class="b">B</b>
          <input type="range" min="0" max="100" bind:value={edge} aria-label={t('moveEdge')} />
        </div>
      {:else if pair}<div class="stage"><img src={page(pair.a ?? pair.b, n)} alt={t('page')} /><b class={{ b: !pair.a }}>{pair.a ? 'A' : 'B'}</b></div>{/if}
      <p class="why">{why}</p>
    </div>
    <aside class="col">
      <div class="line"><span></span><div><strong>A</strong> <span class="muted small">{t('inLibraryNow')}</span></div><div><strong>B</strong> <span class="muted small where" title={other}>{base(other)}</span></div></div>
      <ul>
        {#each found.pairs as p (p.key)}
          <li class={['line', { on: p.key === current }]}>
            <button class="plain key" onclick={() => show(p)} aria-label="{t('compareIt')} {p.key}">{p.key}</button>
            {#each [['A', p.a, p.b], ['B', p.b, p.a]] as [side, v, against] (side)}
              {@const on = v && chosen(p, keep) === side}
              {#if v}<button class={['side', { on }]} aria-pressed={on} onclick={() => { keep = { ...keep, [p.key]: side === 'B' && on ? 'A' : side }; if (current !== p.key) show(p) }}>
                <span class="row"><strong>{v.width ? `${v.width} px` : '?'}</strong>{#if on}<Icon name="check" size={15} width={2.6} />{/if}</span>
                <span class={['small', against && v.pages < against.pages ? 'warn' : 'muted']}>{num(v.pages)} {t('pagesShort')} · {size(v.size)}</span></button>
              {:else}<span class="muted small none">{t('notThere')}</span>{/if}
            {/each}
          </li>
        {/each}
      </ul>
      {#if found.apart.length}<details><summary class="small">{t('leftApart')}: {num(found.apart.length)}</summary><ul class="small apart">{#each found.apart as f (f)}<li>{f}</li>{/each}</ul></details>{/if}
      <div class="row wrap"><button onclick={() => setAll(better)}><Icon name="zap" /> {t('takeBest')}</button><button class="plain" onclick={() => setAll(() => 'A')}>{t('allA')}</button><button class="plain" onclick={() => setAll(() => 'B')}>{t('allB')}</button></div>
      <div class="col end">
        <strong>{num(sum.a)} {t('fromA')}, {num(sum.b)} {t('fromB')} · {size(sum.size)}</strong>
        <p class={['small', sum.lost ? 'warn' : 'ok']}>{sum.lost ? `${count(sum.lost, 'pageLost', 'pagesLost')}` : t('noneLost')}</p>
        <label class="check"><input type="checkbox" bind:checked={trashB} /> <span>{t('trashB')}</span></label>
        <button class="primary" disabled={!sum.b || running} onclick={start}><Icon name="merge" /> {t('takeFromB')} {count(sum.b, 'archive', 'archives')}</button>
        <p class="muted small">{t('originalsToTrash')}</p>
      </div>
    </aside>
  </div>
{/if}

<style>
  .choose { max-width: 620px; }
  .dirs { max-height: 50vh; overflow: auto; }
  .dirs button { width: 100%; justify-content: flex-start; text-align: left; }
  .where { overflow-wrap: anywhere; }
  .split { display: flex; align-items: flex-start; }
  .stage { position: relative; width: 100%; max-width: min(640px, 62vh); aspect-ratio: 2 / 3; margin: 0 auto; background: var(--raised); border-radius: 4px; overflow: hidden; }
  .stage img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
  .stage > span { position: absolute; inset: 0; display: grid; place-items: center; }
  .top { position: absolute; inset: 0; background: var(--raised); }
  .stage i { position: absolute; top: 0; bottom: 0; width: 3px; margin-left: -1px; background: var(--accent); }
  .stage b { position: absolute; left: 10px; top: 10px; padding: 3px 9px; border-radius: 4px; background: #111316; color: #eceef1; }
  .stage b.b { left: auto; right: 10px; }
  .stage input { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: 0; cursor: ew-resize; }
  .stage:has(input:focus-visible) { outline: 2px solid var(--accent-text); }
  .why { text-align: center; }
  .n { width: 76px; }
  aside { position: sticky; top: 0; flex: none; width: 420px; max-height: 100vh; padding: 20px; background: var(--panel); border-left: 1px solid var(--line); }
  aside > ul { flex: 1 1 auto; min-height: 120px; overflow-y: auto; list-style: none; margin: 0 -8px; padding: 0; }
  .line { display: grid; grid-template-columns: 60px minmax(0, 1fr) minmax(0, 1fr); gap: 8px; align-items: center; padding: 5px 8px; border-radius: 6px; }
  .line.on { background: var(--raised); }
  .key { padding: 0; font-weight: 700; font-variant-numeric: tabular-nums; white-space: normal; overflow-wrap: anywhere; }
  .side { flex-direction: column; align-items: flex-start; gap: 0; min-height: 48px; padding: 4px 10px; background: transparent; white-space: normal; text-align: left; }
  .side.on { border-color: var(--accent); background: var(--raised); }
  .none { padding: 0 10px; }
  .apart { max-height: 120px; overflow: auto; overflow-wrap: anywhere; padding-left: 18px; }
  .check { align-items: center; }
  .end { border-top: 1px solid var(--line); padding-top: 14px; gap: 8px; }
  :global(.phone) .split { display: block; }
  :global(.phone) aside { position: static; width: auto; max-height: none; border: 0; border-top: 1px solid var(--line); padding: 16px; }
</style>
