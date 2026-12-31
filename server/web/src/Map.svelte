<script>
  import { api, link, live, phone } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { num, size, t } from './i18n.svelte.js'
  import { kindOf, perPage, squarify, steps, weightOf } from './map.js'

  const most = 120
  let series = $state.raw(null)
  let error = $state('')
  let mode = $state('weight')
  let table = $state(phone.current)
  let picked = $state('')
  let width = $state(0)
  $effect(() => {
    live.changes
    api('GET', 'library').then((r) => { series = r.series.toSorted((a, b) => b.size - a.size); error = '' }, (e) => (error = e.message))
  })
  let top = $derived((series ?? []).slice(0, phone.current ? 40 : most).filter((s) => s.size))
  let height = $derived(Math.max(420, Math.round(width * (phone.current ? 1.5 : 0.72))))
  let boxes = $derived(squarify(top.map((s) => s.size), width, height))
  let total = $derived((series ?? []).reduce((n, s) => n + s.size, 0))
  let one = $derived(top.find((s) => s.path === picked) ?? top[0])
  const sum = (l) => l.reduce((n, s) => n + s.size, 0)
  const shade = (s) => (mode === 'weight' ? weightOf(s) : kindOf(s))
  const mb = (n) => `${num(n, 2)} MB`
  let legend = $derived(mode === 'weight'
    ? [`< ${mb(steps[0])}`, ...steps.slice(1).map((x, i) => `${num(steps[i], 2)}–${mb(x)}`), `> ${mb(steps.at(-1))}`].map((name, i) => [i, name])
    : [[0, t('onlyVolumes')], [2, t('bothKinds')], [4, t('onlyChapters')]])
  const files = (s) => s.volumes + s.chapters + s.others
  // The page in the middle of those of all the series shown.
  let middle = $derived.by(() => { const l = top.map(perPage).filter((x) => x).sort((a, b) => a - b); return l[l.length >> 1] ?? 0 })
</script>

<Header title={t('map')} sub={phone.current ? '' : t('mapSub')} crumbs={[[t('library'), link('library')]]} />

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !series}<p class="body muted">{t('loading')}</p>
{:else if !top.length}<p class="body muted">{t('nothingHere')}</p>
{:else}
  <div class="split">
    <div class="body col grow">
      <div class="row wrap">
        {#each ['weight', 'kind'] as m (m)}<button class="filter" aria-pressed={!table && mode === m} onclick={() => { mode = m; table = false }}>{t('map_' + m)}</button>{/each}
        <button class="filter" aria-pressed={table} onclick={() => (table = !table)}>{t('asTable')}</button>
      </div>
      {#if table}
        <div class="scroll"><table>
          <thead><tr><th>{t('seriesHead')}</th><th class="num">{t('space_')}</th><th class="num">{t('archives')}</th><th class="num">{t('pages')}</th><th class="num">{t('onePage')}</th></tr></thead>
          <tbody>{#each top as s (s.path)}<tr><td><a href={link('folder', { path: s.path })}>{s.name}</a></td><td class="num">{size(s.size)}</td><td class="num">{num(files(s))}</td><td class="num">{s.pages ? num(s.pages) : '–'}</td><td class="num">{s.perPage ? mb(perPage(s)) : '–'}</td></tr>{/each}</tbody>
        </table></div>
      {:else}
        <div class="row wrap legend">{#each legend as [i, name] (i)}<span class="row small muted"><i class="s{i}"></i> {name}</span>{/each}</div>
        <div class="map" bind:clientWidth={width} style:height="{height}px">
          {#each top as s, i (s.path)}
            {@const b = boxes[i]}
            {#if b}<button type="button" class={['box', 's' + shade(s), { on: s === one }]} title="{s.name}, {size(s.size)}" aria-label="{s.name}, {size(s.size)}" aria-pressed={s === one}
              style:left="{b.x}px" style:top="{b.y}px" style:width="{b.w}px" style:height="{b.h}px" onclick={() => (picked = s.path)} ondblclick={() => (location.hash = link('folder', { path: s.path }))}>
              {#if b.w > 52 && b.h > 24}<span style:-webkit-line-clamp={Math.max(1, Math.floor((b.h - 10) / 15) - (b.h > 40 ? 1 : 0))}>{s.name}</span>{#if b.h > 40}<span class="gb">{size(s.size)}</span>{/if}{/if}
            </button>{/if}
          {/each}
        </div>
      {/if}
    </div>
    <aside class="col">
      <div><strong class="total">{size(total)}</strong><p class="muted">{num(series.length)} {t('series')}</p></div>
      {#if top.length < series.length}<p class="small">{t('mapShows')} {num(top.length)}: {size(sum(top))}.</p>{/if}
      {#if one}
        <div class="card">
          <h2>{one.name}</h2>
          <dl>
            {#each [['space_', size(one.size)], ['archives', num(files(one))], ['pages', one.pages ? num(one.pages) : '–'], ['onePage', one.perPage ? mb(perPage(one)) : '–']] as [k, v] (k)}<div><dt class="muted">{t(k)}</dt><dd>{v}</dd></div>{/each}
          </dl>
          {#if one.perPage}<p class="muted small">{t(perPage(one) > middle * 1.5 ? 'heavyPages' : perPage(one) > middle ? 'averagePages' : 'lightPages')} ({t('middleIs')} {mb(middle)})</p>{/if}
        </div>
        <div class="row wrap">
          <a class="button" href={link('folder', { path: one.path })}><Icon name="folder" /> {t('openSeries')}</a>
          <a class="button" href={link('recipe', { path: one.path })}><Icon name="zap" /> {t('lighten')}</a>
        </div>
      {/if}
      <p class="muted small">{t('mapHint')}</p>
    </aside>
  </div>
{/if}

<style>
  .split { display: flex; align-items: flex-start; }
  .legend { gap: 6px 16px; }
  .legend i { width: 16px; height: 16px; border-radius: 3px; }
  .map { position: relative; }
  .box { position: absolute; display: flex; flex-direction: column; align-items: flex-start; justify-content: flex-start; gap: 0; min-height: 0; padding: 5px; border: 1px solid var(--bg); border-radius: 4px; overflow: hidden; text-align: left; white-space: normal; font-size: 12px; line-height: 15px; }
  .box:hover { border-color: var(--bg) !important; filter: brightness(1.15); }
  .box span { display: -webkit-box; -webkit-box-orient: vertical; overflow: hidden; font-weight: 700; overflow-wrap: anywhere; }
  .box .gb { font-weight: 400; font-variant-numeric: tabular-nums; }
  .box.on { box-shadow: inset 0 0 0 3px var(--accent); z-index: 1; }
  /* One hue, light for more; the text keeps its contrast on each. */
  .s0 { background: #1b3350; color: #fff; } .s1 { background: #26507f; color: #fff; } .s2 { background: #2f68a5; color: #fff; }
  .s3 { background: #6ea3e0; color: #0d1a2b; } .s4 { background: #b5d3fa; color: #0d1a2b; } .s-1 { background: var(--raised); color: var(--text); }
  aside { position: sticky; top: 0; flex: none; width: 310px; padding: 20px; background: var(--panel); border-left: 1px solid var(--line); align-self: stretch; }
  .total { font-size: 34px; line-height: 1.1; }
  .card { background: var(--bg); }
  h2 { overflow-wrap: anywhere; }
  dl { margin: 8px 0; }
  dl div { display: flex; justify-content: space-between; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--line); }
  dd { margin: 0; font-weight: 700; font-variant-numeric: tabular-nums; }
  .scroll { overflow-x: auto; }
  :global(.phone) .split { display: block; }
  :global(.phone) aside { position: static; width: auto; padding: 16px; border: 0; border-top: 1px solid var(--line); }
  :global(.phone) .box { min-height: 0; border-radius: 4px; }
</style>
