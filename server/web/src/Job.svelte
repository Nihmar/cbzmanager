<script>
  import { untrack } from 'svelte'
  import { api, app, attempt, base, go, link, live, parent, phone, toast } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, duration, errorText, i18n, num, problemHelp, problemsText, problemText, size, t, when } from './i18n.svelte.js'
  import Menu from './Menu.svelte'

  let data = $state.raw(null)
  let error = $state('')
  let filter = $state('all')
  let id = $derived(app.route.id)
  let rev = $derived(JSON.stringify([...live.active, ...live.recent].find((j) => j.id == id)?.counts) + live.changes)

  async function load() {
    try { data = await api('GET', 'job', { id }) } catch (e) { error = e.message }
  }
  $effect(() => {
    id; rev
    const timer = setTimeout(load, untrack(() => data) ? 700 : 0) // a busy job changes all the time
    return () => clearTimeout(timer)
  })

  let j = $derived(data?.job)
  let rows = $derived((data?.items ?? []).filter((i) => filter === 'all' || i.state === filter))
  let sizes = $derived(j && !['validate', 'merge', 'covers', 'copies', 'metadata', 'rename', 'signs', 'pick'].includes(j.kind))

  const note = (i) => {
    if (i.problems?.length) return i.problems.map(problemText).join('; ')
    if (i.note) { const k = t('note_' + i.note); return k === 'note_' + i.note ? errorText(i.note) : k }
    if (j.kind === 'rename' && i.output) return `${t('was')} ${base(i.path)}`
    if (!i.changed || j.kind === 'metadata') return ''
    if (j.kind === 'covers') return `${t('coversFound')}: ${count(i.changed, 'volume', 'volumes')}`
    if (j.kind === 'copies') return count(i.changed, 'page', 'pages')
    return j.kind === 'merge' ? count(i.changed, 'chapter', 'chapters') : `${num(i.changed)} ${t('pagesChanged')}`
  }

  async function restore() {
    const r = await attempt(() => api('POST', 'trash/restore', { batch: id }))
    if (r) { toast(`${t('restored')}: ${count(r.files, 'file', 'files')}`); load() }
  }
  async function retry() { if (await attempt(() => api('POST', 'job', { id, do: 'retry' }))) go('jobs') }
  async function undo() { if (await attempt(() => api('POST', 'job', { id, do: 'undo' }))) go('jobs') }
  async function forget() { if (await attempt(() => api('POST', 'job', { id, do: 'forget' }))) go('jobs') }
  let menu = $state(null)
  const more = () => (menu = { title: `${t('job_' + j.kind)} · ${j.label}`, items: [
    data.items.length && { label: 'openIt', icon: 'folder', run: () => go('folder', { path: folder }) },
    data.saved && j.finished && { label: 'restoreOriginals', icon: 'undo', run: restore },
    j.finished && j.kind === 'rename' && j.counts.ok && { label: 'undoNames', icon: 'undo', run: undo },
    j.finished && j.counts.errors && { label: 'retry', icon: 'rev', run: retry },
    { label: 'exportCsv', icon: 'down', run: csv },
    j.finished && { label: 'forget', icon: 'x', line: true, run: forget },
  ].filter(Boolean) })
  let folder = $derived(data?.items.length ? parent(data.items[0].output || data.items[0].path) : '')
  async function csv() {
    const all = await attempt(() => api('GET', 'job', { id, all: 1 }))
    if (!all) return
    // A leading quote keeps a spreadsheet from running a name as a formula.
    const cell = (v) => `"${String(v ?? '').replace(/^(?=[=+@\t\r-])/, "'").replaceAll('"', '""')}"`
    const lines = [['path', 'outcome', 'note', 'before', 'after'], ...all.items.map((i) => [j.kind === 'rename' && i.output ? i.output : i.path, i.state, note(i), i.before, i.after])]
    const text = '\ufeff' + lines.map((l) => l.map(cell).join(',')).join('\r\n')
    const name = `cbzmanager-${j.kind}-${id}.csv`
    if (globalThis.phoneApp) return phoneApp.save(name, text) // the Android app cannot download what the page makes
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([text], { type: 'text/csv' }))
    a.download = name
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 1000)
  }
</script>

<Header title={j ? `${t('job_' + j.kind)} · ${j.label}` : t('jobs')} crumbs={[[t('jobs'), link('jobs')]]}
  sub={j && (j.finished ? `${t('state_' + j.state)} ${when(j.finished)} · ${duration(j.finished - j.started)}` : t('state_' + j.state))}>
  {#if data?.saved && j.finished}<button onclick={restore}><Icon name="undo" /> {t('restoreOriginals')}</button>{/if}
  {#if j?.finished && j.kind === 'rename' && j.counts.ok}<button onclick={undo}><Icon name="undo" /> {t('undoNames')}</button>{/if}
  {#if j?.finished && j.counts.errors}<button onclick={retry}><Icon name="rev" /> {t('retry')}</button>{/if}
  {#if data?.items.length}<a class="button" href={link('folder', { path: folder })}><Icon name="folder" /> {t('openIt')}</a>{/if}
  {#if j?.finished}<button class="icon" onclick={forget} title={t('forget')} aria-label={t('forget')}><Icon name="x" /></button>{/if}
  {#snippet compact()}{#if data}<button class="icon plain" onclick={more} aria-label={t('more')}><Icon name="more" size={22} width={3} /></button>{/if}{/snippet}
</Header>

{#if error}<p class="body error" role="alert">{error}</p>{/if}
{#if data}
  <div class="body col">
    {#if j.counts.error}<p class="error" role="alert">{errorText(j.counts.error)}</p>{/if}
    <div class="stats">
      {#if sizes}<div><strong>{size(Math.max(0, j.counts.before - j.counts.after))}</strong> {t('savedSpace')}</div>{/if}
      <div><strong>{num(j.counts.ok)}</strong> {t('ok')}</div>
      <div><strong>{num(j.counts.skipped)}</strong> {t('skipped')}</div>
      <div class={{ error: j.counts.errors }}><strong>{num(j.counts.errors)}</strong> {t('errors')}</div>
    </div>
    <div class="row wrap">
      <div class="chips">
      {#each [['all', j.counts.total], ['error', j.counts.errors], ['ok', j.counts.ok], ['skipped', j.counts.skipped]] as [f, n] (f)}
        <button class="filter" aria-pressed={filter === f} onclick={() => (filter = f)}>{t(f === 'error' ? 'errors' : f === 'all' ? 'allRows' : f)} {num(n)}</button>
      {/each}
      </div>
      <span class="grow"></span>
      <button class="desk" onclick={csv}><Icon name="down" /> {t('exportCsv')}</button>
    </div>
    <div class="scroll">
      <table class="cards">
        <thead><tr><th>{t('fileHead')}</th><th>{t('outcome')}</th>{#if sizes}<th class="num">{t('before')}</th><th class="num">{t('after')}</th><th class="num">{t('saving')}</th>{/if}</tr></thead>
        <tbody>
          {#each rows as i (i.path)}
            <tr>
              <td class="name"><a href={j.kind === 'covers' ? link('merge', { path: i.path }) : j.kind === 'copies' ? link('copies', { path: i.path }) : link('read', { path: i.output || i.path, n: Math.max(0, (i.problems?.[0]?.page ?? 1) - 1) })}>{base(i.output || i.path)}</a></td>
              <td><span class={{ ok: i.state === 'ok', error: i.state === 'error', muted: i.state === 'skipped' || !i.state }}>{t('item_' + i.state)}</span> <span class="muted small">{i.problems?.length ? problemsText(i.problems) : note(i)}</span>
                {#each problemHelp(i.problems ?? []) as h (h)}<div class="muted small why">{h}</div>{/each}</td>
              {#if sizes}{#if phone.current}{#if i.before}<td class="muted small">{size(i.before)}{i.state === 'ok' ? ` → ${size(i.after)}` : ''}</td>{/if}
                {:else}<td class="num">{i.before ? size(i.before) : ''}</td><td class="num">{i.state === 'ok' ? size(i.after) : ''}</td>
                <td class="num">{i.state === 'ok' && i.before ? (1 - i.after / i.before).toLocaleString(i18n.lang, { style: 'percent' }) : ''}</td>{/if}{/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if data.items.length < j.counts.total}<p class="muted small">{t('onlyFirst')}</p>{/if}
  </div>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .stats { display: flex; flex-wrap: wrap; gap: 12px 40px; color: var(--muted); }
  .stats strong { display: block; font-size: 24px; color: var(--text); }
  .stats .error strong { color: var(--error); }
  .scroll { overflow-x: auto; }
  .name { overflow-wrap: anywhere; min-width: 180px; }
  .name a { color: var(--text); }
  .why { max-width: 70ch; margin-top: 4px; }
  :global(.phone) .stats { gap: 8px 28px; }
  :global(.phone) .row.wrap { display: block; }
</style>
