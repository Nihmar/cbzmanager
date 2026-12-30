<script>
  import { api, ask, attempt, base, link, live, startJob } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, problemText, t } from './i18n.svelte.js'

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
  const firstBad = (r) => Math.max(0, (r.problems?.[0]?.page ?? 1) - 1)
</script>

<Header title={t('health')} sub={data && `${num(data.deep)} ${t('of')} ${num(data.total)} ${t('checkedDeep')} · ${num(data.quick)} ${t('checkedQuick')}`}>
  <button onclick={() => validate('night')} disabled={!data?.libraries?.length}>{t('validateNight')}</button>
  <button class="primary" onclick={() => validate('user')} disabled={!data?.libraries?.length}><Icon name="check" /> {t('validateAll')}</button>
</Header>

{#if data}
  <div class="body col">
    <div class="row wrap">
      {#each ['damaged', 'merge', 'backup', 'names', 'cbr', 'wide'] as k (k)}
        <button class="filter" aria-pressed={tab === k} onclick={() => (tab = k)}>{t('issue_' + k)} {num(data.issues[k].count)}</button>
      {/each}
      <span class="grow"></span>
      {#if tab === 'backup' && rows.length > 1}<button onclick={() => trash(rows.map((r) => r.path))}><Icon name="trash" /> {t('moveAll')}</button>{/if}
      {#if tab === 'cbr' && rows.length}<button onclick={() => startJob('cbr', rows.map((r) => r.path), { keepInfo: true })}>{t('cbrTitle')}</button>{/if}
    </div>
    {#if rows.length}
      <div class="scroll"><table>
        <thead><tr><th>{t(tab === 'merge' ? 'seriesHead' : 'fileHead')}</th><th>{t('problem')}</th><th>{t('remedy')}</th></tr></thead>
        <tbody>
          {#each rows as r (r.path)}
            <tr>
              <td class="name"><strong>{r.name}</strong></td>
              <td class="muted">
                {#if tab === 'damaged'}{r.problems.slice(0, 3).map(problemText).join('; ')}{r.problems.length > 3 ? ` (+${r.problems.length - 3})` : ''}
                {:else if tab === 'merge'}{count(r.count, 'chapter', 'chapters')}{r.volumes ? ` · ${t('coversFound')}: ${count(r.volumes, 'volume', 'volumes')}` : ''}
                {:else}{t('detail_' + tab)}{/if}
              </td>
              <td><div class="row">
                {#if tab === 'wide'}<a class="button" href={link('archive', { path: r.path, edit: 0 })}>{t('cut')}</a>
                {:else if tab === 'damaged'}<a class="button" href={link('read', { path: r.path, n: firstBad(r) })}>{t('seePages')}</a>
                {:else if tab === 'backup'}<button onclick={() => trash([r.path])}>{t('moveToTrash')}</button>
                {:else if tab === 'names'}<button onclick={() => rename(r)}>{t('rename')}</button>
                {:else if tab === 'cbr'}<button onclick={() => startJob('cbr', [r.path], { keepInfo: true })}>{t('convert')}</button>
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

<style>
  .scroll { overflow-x: auto; }
  .name { overflow-wrap: anywhere; min-width: 180px; }
</style>
