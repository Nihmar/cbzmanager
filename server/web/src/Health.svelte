<script>
  import { api, ask, attempt, base, link, live, parent, phone, startJob } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, i18n, num, problemHelp, problemsText, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'

  let data = $state.raw(null)
  let tab = $state('damaged')
  async function load() {
    const r = await attempt(() => api('GET', 'health'))
    if (r) data = r
  }
  $effect(() => { live.changes; live.bad; load() })

  let rows = $derived(data?.issues[tab].rows ?? [])
  const validate = (lane) => startJob('validate', data.libraries, { deep: true }, lane)
  async function trash(paths) {
    if (await ask({ title: 'moveToTrashAsk', text: `${paths.length === 1 ? base(paths[0]) : count(paths.length, 'file', 'files')}. ${t('recoverable')}`, ok: 'moveToTrash' })) {
      await attempt(() => api('POST', 'trash', {}, { paths }), t('moved'))
      load()
    }
  }
  async function rename(r) {
    const name = await ask({ title: 'rename', input: r.name, label: 'newName', ok: 'rename' })
    if (name && name !== r.name && (await attempt(() => api('POST', 'rename', {}, { path: r.path, name })))) load()
  }
  let menu = $state(null)
  const more = () => (menu = { title: t('health'), items: [
    { label: 'validateNight', icon: 'job', hint: t('validateNightHint'), run: () => validate('night') },
    { label: 'validateAll', icon: 'check', hint: t('validateAllHint'), run: () => validate('user') },
  ].map((i) => ({ ...i, disabled: !data?.libraries?.length })) })
  const kinds = ['damaged', 'gaps', 'copies', 'merge', 'backup', 'names', 'cbr', 'wide']
  let ignored = $derived(data?.issues[tab].ignored ?? [])
  let all = $state(false) // the ignored ones too
  async function ignore(r, on) {
    if (await attempt(() => api('POST', 'health/ignore', {}, { issue: tab, path: r.path, on }))) load()
  }
</script>

<Header title={t('health')} sub={!phone.current && data && `${num(data.deep)} ${t('of')} ${num(data.total)} ${t('checkedDeep')} · ${num(data.quick)} ${t('checkedQuick')}`}>
  <button onclick={() => validate('night')} disabled={!data?.libraries?.length}>{t('validateNight')}</button>
  <button class="primary" onclick={() => validate('user')} disabled={!data?.libraries?.length}><Icon name="check" /> {t('validateAll')}</button>
  {#snippet compact()}<button class="icon plain" onclick={more} aria-label={t('more')}><Icon name="more" size={22} width={3} /></button>{/snippet}
</Header>

{#if data}
  <div class="body col">
    {#if data.deep < data.total}
      <div class="check-up">
        {#if phone.current}<div class="row"><strong class="grow">{t('checkedNow')}</strong> <span class="muted">{(data.deep / data.total).toLocaleString(i18n.lang, { style: 'percent' })}</span></div>{/if}
        <progress max={data.total} value={data.deep} aria-label={t('checkedDeep')}></progress>
        <p class="muted small">
          {#if phone.current}{num(data.deep)} {t('of')} {num(data.total)}. {/if}
          {#if !data.night.on}{t('nightOff')} <a href={link('settings')}>{t('settings')}</a>
          {:else if data.night.nights}{t('lastNight')} {count(data.night.last, 'file', 'files')}. {t('nightsLeft')} {count(data.night.nights, 'night', 'nights')}.
          {:else}{t('nightStarts')} {data.night.from}:00.{/if}
        </p>
      </div>
    {/if}
    <div class="row wrap">
      <div class="chips">
        {#each kinds as k (k)}
          <button class="filter" aria-pressed={tab === k} onclick={() => (tab = k)}>{t('issue_' + k)} {num(data.issues[k].count)}</button>
        {/each}
      </div>
      <span class="grow desk"></span>
      {#if tab === 'backup' && rows.length > 1}<button onclick={() => trash(rows.map((r) => r.path))}><Icon name="trash" /> {t('moveAll')}</button>{/if}
      {#if tab === 'merge' && rows.length}<a class="button" href={link('mergeall')}><Icon name="merge" /> {t('mergeAll')}</a>{/if}
      {#if tab === 'cbr' && rows.length}<button onclick={() => startJob('cbr', rows.map((r) => r.path), { keepInfo: true })}>{t('cbrTitle')}</button>{/if}
    </div>
    {#if tab === 'gaps' || tab === 'copies'}
      <div class="row wrap"><p class="muted small grow">{t('hint_' + tab)}</p>
        {#if ignored.length}<label class="check small"><input type="checkbox" bind:checked={all} /> {t('showIgnored')} ({num(ignored.length)})</label>{/if}</div>
    {/if}
    {#if rows.length || (all && ignored.length)}
      <div class="scroll"><table class="cards">
        <thead><tr><th>{t(['merge', 'gaps', 'copies'].includes(tab) ? 'seriesHead' : 'fileHead')}</th><th>{t('problem')}</th><th>{t('remedy')}</th></tr></thead>
        <tbody>
          {#each all ? [...rows, ...ignored] : rows as r (r.path)}
            <tr class={{ off: ignored.includes(r) }}>
              <td class="name"><strong>{r.name}</strong></td>
              <td class={tab === 'damaged' ? 'error' : 'muted'}>
                {#if tab === 'damaged'}{problemsText(r.problems)}
                  {#each problemHelp(r.problems) as h (h)}<div class="muted small why">{h}</div>{/each}
                {:else if tab === 'merge'}{count(r.count, 'chapter', 'chapters')}{r.volumes ? ` · ${t('coversFound')}: ${count(r.volumes, 'volume', 'volumes')}` : ''}
                {:else if tab === 'gaps'}{#each r.gaps as g (g.kind)}<div>{num(g.count)} {t(g.count === 1 ? g.kind : g.kind + 's')}: {g.numbers}</div>{/each}
                {:else if tab === 'copies'}
                  {#each r.files as f (f.path)}
                    <div class="row"><a class="grow" href={link('read', { path: f.path })}>{f.name}</a> {size(f.size)}
                      <button class="icon plain" onclick={() => trash([f.path])} title={t('moveToTrash')} aria-label="{t('moveToTrash')} {f.name}"><Icon name="trash" /></button></div>
                  {/each}
                {:else}{t('detail_' + tab)}{/if}
              </td>
              <td><div class="row">
                {#if tab === 'wide'}<a class="button" href={link('archive', { path: r.path, edit: 0 })}>{t('cut')}</a>
                {:else if tab === 'damaged'}
                  {#if r.problems[0].page}<a class="button" href={link('archive', { path: r.path, show: r.problems[0].page - 1 })}>{t('seePages')}</a>
                  {:else}<a class="button" href={link('folder', { path: parent(r.path) })}>{t('openSeries')}</a>{/if}
                  {#if phone.current}<button onclick={() => trash([r.path])}><Icon name="trash" /> {t('trash')}</button>{/if}
                {:else if tab === 'backup'}<button onclick={() => trash([r.path])}>{t('moveToTrash')}</button>
                {:else if tab === 'names'}<button onclick={() => rename(r)}>{t('rename')}</button>
                {:else if tab === 'cbr'}<button onclick={() => startJob('cbr', [r.path], { keepInfo: true })}>{t('convert')}</button>
                {:else if tab === 'gaps' || tab === 'copies'}
                  {#if tab === 'gaps'}<a class="button" href={link('folder', { path: r.path })}>{t('open')}</a>{/if}
                  <button onclick={() => ignore(r, !ignored.includes(r))}>{t(ignored.includes(r) ? 'stopIgnoring' : 'ignore')}</button>
                {:else}<a class="button" href={link('merge', { path: r.path })}>{t('mergeTitle')}</a>{/if}
              </div></td>
            </tr>
          {/each}
        </tbody>
      </table></div>
      {#if rows.length < data.issues[tab].count}<p class="muted small">{t('firstRows')}</p>{/if}
    {:else}<p class="muted">{t('healthy')}</p>{/if}
  </div>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .scroll { overflow-x: auto; }
  .name { overflow-wrap: anywhere; min-width: 180px; }
  .check-up progress { width: 100%; height: 6px; }
  .why { max-width: 70ch; margin-top: 4px; }
  .off { opacity: 0.55; }
  :global(.phone) .check-up { padding: 14px; background: var(--panel); border: 1px solid var(--line); border-radius: 12px; }
  :global(.phone) .row.wrap { flex-flow: column nowrap; align-items: stretch; }
  :global(.phone) td > .row { margin-top: 8px; }
  :global(.phone) td:last-child .row > * { flex: 1; }
</style>
