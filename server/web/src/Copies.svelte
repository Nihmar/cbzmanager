<script>
  import { api, app, ask, attempt, base, link, live, phone, shortName, toast, url } from './app.svelte.js'
  import { cuts, places } from './copies.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'
  import Row from './Row.svelte'

  let path = $derived(app.route.path)
  let name = $derived(base(path))
  let found = $state.raw(null)
  let error = $state('')
  let choice = $state({}) // group -> 'first' or 'all'
  let foot = $derived(cuts(found ?? { files: [], groups: [] }, choice))

  // Again when a deletion of this series ends: the pages have other numbers.
  const mine = (j) => j.kind === 'delete' && j.label === name
  let busy = $derived(live.active.some(mine))
  let last = $derived(live.recent.find(mine)?.id)
  $effect(() => {
    last
    if (!busy) api('GET', 'copies', { path }).then((r) => { found = r; choice = {}; error = '' }, (e) => (error = e.message))
  })

  const setAll = (what) => { choice = Object.fromEntries(found.groups.map((_, i) => [i, what])) }
  const options = [['', 'keepAll'], ['first', 'keepFirst'], ['all', 'deleteAll']]
  async function remove() {
    const whole = foot.whole ? ` ${t('nothingLeft')} ${num(foot.whole)}.` : ''
    const text = `${count(foot.pages, 'page', 'pages')} ${t('from')} ${count(foot.files.length, 'archive', 'archives')}.${whole} ${t('originalsToTrash')}`
    if (!(await ask({ title: 'deleteCopies', text, ok: 'delete', danger: true }))) return
    if (await attempt(() => api('POST', 'copies', {}, { path, files: foot.files }))) { choice = {}; toast(t('queued')) }
  }
</script>

<Header title={t('copies')} sub={phone.current ? name : t('copiesSub')} crumbs={[[t('library'), link('library')], [name, link('folder', { path })]]} />

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !found}<p class="body muted">{t('lookingCopies')}</p>
{:else if !found.groups.length}<p class="body muted">{t('note_nocopies')}</p>
{:else}
  <div class="body col">
    <div class="row wrap"><div class="chips">
      <button class="filter" onclick={() => setAll('first')}>{t('allFirst')}</button>
      <button class="filter" disabled={!foot.pages} onclick={() => (choice = {})}>{t('clear')}</button>
      <a class="button filter" href={link('alike', { path })}>{t('alike')}</a>
    </div></div>
    <ul>
      {#each found.groups as g, i (i)}
        {@const [f, n] = g.at[0]}
        {@const where = places(g)}
        <Row>
          <div class={['card', { chosen: choice[i] }]}>
            <a href={link('read', { path: found.files[f].path, n })} target="_blank" title={t('openPage')}>
              <Picture src={url('thumb', { path: found.files[f].path, n, v: found.files[f].etag })} fit="contain" />
            </a>
            <div class="what">
              <strong>{num(g.at.length)} {t('times')}</strong>
              <div class="muted small">{t('inFiles')} {count(where.length, 'archive', 'archives')} · {size(g.size)}</div>
              <details><summary class="small">{t('where')}</summary>
                <ol class="small">{#each where as [file, pages] (file)}<li>{shortName(found.files[file].name, name)}: {t('page')} {pages.join(', ')} <span class="muted">/ {num(found.files[file].pages)}</span></li>{/each}</ol>
              </details>
              <div class="options" role="group" aria-label={t('action')}>
                {#each options as [what, label] (what)}<button class="filter" aria-pressed={(choice[i] ?? '') === what} onclick={() => (choice[i] = what)}>{t(label)}</button>{/each}
              </div>
            </div>
          </div>
        </Row>
      {/each}
    </ul>
  </div>
  <div class="foot row">
    <span class="grow"><strong>{count(foot.pages, 'page', 'pages')}</strong> <span class="muted">· {size(foot.size)}</span></span>
    <button class="danger" disabled={!foot.pages || busy} onclick={remove}><Icon name="trash" /> {t('delete')}</button>
  </div>
{/if}

<style>
  .body { flex: 1; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(360px, 100%), 1fr)); gap: 14px; --tall: 230px; }
  .card { display: grid; grid-template-columns: 120px minmax(0, 1fr); gap: 14px; height: 100%; }
  .chosen { border-color: var(--accent); }
  .what { display: flex; flex-direction: column; gap: 6px; }
  .options { display: flex; flex-direction: column; gap: 4px; margin-top: auto; }
  .options .filter { text-align: left; }
  summary { cursor: pointer; }
  ol { max-height: 180px; margin: 6px 0; padding-left: 18px; overflow-y: auto; overflow-wrap: anywhere; }
  .foot { position: sticky; bottom: 0; z-index: 5; gap: 16px; padding: 12px 24px; background: var(--panel); border-top: 1px solid var(--accent); }
  :global(.phone) .foot { bottom: var(--foot); padding: 8px 16px; }
</style>
