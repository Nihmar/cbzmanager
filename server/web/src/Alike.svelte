<script>
  import { isPicked, keyOf, toCut } from './alike.js'
  import { api, app, ask, attempt, base, link, live, phone, shortName, startJob, toast, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'
  import Row from './Row.svelte'

  let samples = $state.raw([]) // { path, n, etag }
  let found = $state.raw(null)
  let error = $state('')
  let least = $state(65)
  let picked = $state.raw({}) // what the user decided, by page
  let path = $derived(found?.path ?? app.route.path)
  let name = $derived(base(path))
  $effect(() => { samples = JSON.parse(app.route.samples ?? '[]'); found = null; picked = {} })

  // Again whenever files changed or were looked into.
  $effect(() => {
    live.changes
    const [p, wanted] = [app.route.path, samples]
    if (!wanted.length) return
    api('POST', 'alike', { path: p }, wanted).then((r) => { if (wanted === samples) { found = r; error = '' } }, (e) => { if (wanted === samples) error = e.message })
  })
  let reading = $derived(live.active.find((j) => j.kind === 'signs'))
  let deleting = $derived(live.active.some((j) => j.kind === 'delete' && j.label === name))
  let shown = $derived((found?.pages ?? []).filter((p) => p.alike >= least))
  let cut = $derived(found ? toCut(found, shown, picked) : { files: [], pages: 0, whole: 0 })
  let left = $derived(found?.unread.length ?? 0)

  const flip = (p) => (picked = { ...picked, [keyOf(found, p)]: !isPicked(found, p, picked) })
  const setAll = (on) => (picked = { ...picked, ...Object.fromEntries(shown.map((p) => [keyOf(found, p), on])) })
  const isSample = (p) => samples.some((s) => s.path === found.files[p.file].path && s.n === p.n)
  const label = (file, n) => `${shortName(base(file), name)}, ${t('pageShort')} ${n + 1}`
  const add = (p) => (samples = [...samples, { path: found.files[p.file].path, n: p.n, etag: found.files[p.file].etag }])
  async function remove() {
    const text = `${count(cut.pages, 'page', 'pages')} ${t('from')} ${count(cut.files.length, 'archive', 'archives')}.${cut.whole ? ` ${t('nothingLeft')} ${num(cut.whole)}.` : ''} ${t('originalsToTrash')}`
    if (!(await ask({ title: 'deleteAlike', text, ok: 'removeShort', danger: true }))) return
    if (await attempt(() => api('POST', 'copies', {}, { path, files: cut.files }))) toast(t('queued'))
  }
</script>

<Header title={t('alike')} sub={phone.current ? name : t('alikeSub')} crumbs={[[t('library'), link('library')], [name, link('folder', { path })]]} />

{#if !samples.length || found?.gone.length === samples.length}
  <div class="body col"><p>{t('alikeStart')}</p><a class="button primary start" href={link('folder', { path })}><Icon name="folder" /> {t('openSeries')}</a></div>
{:else if error}<p class="body error" role="alert">{error}</p>
{:else if !found}<p class="body muted">{t('loading')}</p>
{:else}
  <div class="split">
    <div class="body col grow">
      {#if left}
        <div class="card row wrap"><p class="grow">{count(left, 'archive', 'archives')} {t(left === 1 ? 'unreadOne' : 'unreadMany')}. <span class="muted">{t('unreadHint')}</span></p>
          {#if reading}<progress max={reading.counts.total} value={reading.counts.ok + reading.counts.skipped + reading.counts.errors} aria-label={t('job_signs')}></progress>
          {:else}<button class="primary" onclick={() => startJob('signs', found.unread)}><Icon name="search" /> {t('lookInside')}</button>{/if}</div>
      {/if}
      {#if found.files.length}
        <div class="row wrap"><h2 class="grow">{count(shown.length, 'alikeOne', 'alikeMany')}, {num(cut.pages)} {t(cut.pages === 1 ? 'pickedOne' : 'pickedMany')}</h2>
          <button class="filter" disabled={!shown.length} onclick={() => setAll(true)}>{t('everything')}</button><button class="filter" disabled={!cut.pages} onclick={() => setAll(false)}>{t('none')}</button></div>
        <ul>
          {#each shown as p (keyOf(found, p))}
            {@const file = found.files[p.file]}
            {@const on = isPicked(found, p, picked)}
            <Row>
              <button type="button" class={['page plain', { on }]} aria-pressed={on} aria-label="{label(file.path, p.n)}, {p.alike}%" onclick={() => flip(p)}
                ondblclick={() => open(link('read', { path: file.path, n: p.n }))}>
                <Picture src={url('thumb', { path: file.path, n: p.n, v: file.etag })} ratio="2 / 3" fit="contain">{#if on}<span class="tick"><Icon name="check" size={16} width={3} /></span>{/if}</Picture>
              </button>
              <div class="row small"><span class="grow">{label(file.path, p.n)}</span> <strong>{p.alike}%</strong></div>
              <div class="row small">{#if isSample(p)}<span class="muted">{t('sample')}</span>{:else}<span class={['grow', p.blank ? 'warn' : '']}>{p.blank ? t('almostBlank') : ''}</span><button class="add plain small" onclick={() => add(p)} title={t('useAsSample')} aria-label="{t('useAsSample')}: {label(file.path, p.n)}"><Icon name="plus" size={14} /></button>{/if}</div>
            </Row>
          {:else}<li class="muted">{t('nothing')}</li>{/each}
        </ul>
      {/if}
    </div>
    <aside class="col">
      <h2>{t('samples')}</h2>
      <div class="refs">{#each samples.filter((_, i) => !found.gone.includes(i)) as s (s.path + s.n)}
        <figure><Picture src={url('thumb', { path: s.path, n: s.n, v: found.files.find((f) => f.path === s.path)?.etag ?? '' })} ratio="2 / 3" fit="contain" />
          <figcaption class="row small"><span class="grow muted">{label(s.path, s.n)}</span>{#if samples.length > 1}<button class="add plain" onclick={() => (samples = samples.filter((x) => x !== s))} aria-label={t('removeShort')}><Icon name="x" size={14} /></button>{/if}</figcaption></figure>
      {/each}</div>
      <p class="muted small">{t('samplesHint')}</p>
      <label class="field">{t('howAlike')}: {least}% <input type="range" min="50" max="95" bind:value={least} /></label>
      <p class="muted small">{t('blankHint')}</p>
      <div class="col end">
        <p class="muted small">{t('originalsToTrash')}</p>
        <button class="danger" disabled={!cut.pages || deleting} onclick={remove}><Icon name="trash" /> {t('removeShort')} {count(cut.pages, 'page', 'pages')}</button>
      </div>
    </aside>
  </div>
{/if}

<style>
  .start { align-self: flex-start; }
  .split { display: flex; align-items: flex-start; }
  progress { width: 160px; }
  ul { list-style: none; margin: 0; padding: 4px; display: grid; grid-template-columns: repeat(auto-fill, minmax(124px, 1fr)); gap: 10px 6px; --tall: 240px; }
  ul > :global(li) { padding: 4px; }
  .page { display: block; width: 100%; min-height: 0; padding: 0; border: 0; border-radius: 4px; }
  .page.on { outline: 3px solid var(--accent); outline-offset: 1px; }
  .tick { position: absolute; left: 6px; bottom: 6px; display: grid; place-items: center; width: 26px; height: 26px; border-radius: 4px; background: var(--accent); color: var(--on-accent); }
  .add { min-height: 26px !important; padding: 0 6px; }
  aside { position: sticky; top: 0; flex: none; width: 310px; padding: 20px; background: var(--panel); border-left: 1px solid var(--line); align-self: stretch; }
  .refs { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
  figure { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .end { border-top: 1px solid var(--line); padding-top: 14px; }
  :global(.phone) .split { display: flex; flex-direction: column-reverse; align-items: stretch; }
  :global(.phone) aside { position: static; width: auto; border: 0; border-bottom: 1px solid var(--line); padding: 12px 16px; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(100px, 1fr)); gap: 8px 0; }
</style>
