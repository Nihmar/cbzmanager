<script>
  import { untrack } from 'svelte'
  import { api, app, ask, attempt, base, link, live, phone, shortName, toast, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'
  import Row from './Row.svelte'
  import { Selection } from './selection.svelte.js'
  import { freeName, isChanged, pack, parted, placed, rowOf, toSave, unpack, without } from './table.js'

  let path = $derived(app.route.path)
  let name = $derived(base(path))
  let folder = $state.raw(null)
  let rows = $state.raw([])
  let history = $state.raw([])
  let error = $state('')
  let stale = $state(false) // a file changed under the unsaved table
  let busy = $state(false)
  let wanted = [] // the files it was opened with
  let dest = $state('')
  let over = $state('') // the page, or the row, something is dragged on
  const sel = new Selection()

  const all = $derived(rows.flatMap((r) => r.pages.map((p) => p.id)))
  const files = $derived((folder?.files ?? []).filter((f) => /\.cbz$/i.test(f.name) && f.pages && f.kind !== 'backup'))
  const spare = $derived(files.filter((f) => !rows.some((r) => r.name === f.name)))
  const dirty = $derived(rows.filter(isChanged).length)
  const etags = $derived(new Map(rows.map((r) => [r.name, r.etag])))
  const fits = (list) => list.every((r) => !r.etag || files.some((f) => f.name === r.name && f.etag === r.etag))

  async function load(p) {
    try {
      const [f, draft] = await Promise.all([api('GET', 'folder', { path: p }), folder ? {} : api('GET', 'edit', { path: p })])
      if (p !== path || busy) return
      folder = f
      error = ''
      if (draft.state) { rows = unpack(draft.state.rows); history = draft.state.history.map(unpack) }
      const names = new Set([...rows.map((r) => r.name), ...wanted])
      wanted = [] // once: they may leave the table
      if (history.length) { stale = !fits(rows); add([...names]); return }
      stale = false
      rows = files.filter((x) => names.has(x.name)).map(rowOf)
      sel.keep(all)
    } catch (e) { if (p === path) error = e.message }
  }
  function add(names) {
    rows = [...rows, ...spare.filter((f) => names.includes(f.name)).map(rowOf)]
  }
  $effect(() => {
    live.changes
    if (untrack(() => folder)?.path !== path) { folder = null; rows = []; history = []; stale = false; sel.clear(); wanted = JSON.parse(app.route.files ?? '[]') }
    load(path)
  })

  let waiting
  function store() {
    clearTimeout(waiting)
    const p = path
    const state = { rows, history }
    waiting = setTimeout(() => attempt(() => (state.history.length ? api('PUT', 'edit', { path: p }, { etag: '', state: { rows: pack(state.rows), history: state.history.map(pack) } }) : api('DELETE', 'edit', { path: p }))), 300)
  }
  function change(list) {
    if (JSON.stringify(toSave(list)) === JSON.stringify(toSave(rows))) return
    history = [...history.slice(-29), rows]
    rows = list
    sel.keep(all)
    store()
  }
  function undo() {
    if (!history.length) return
    rows = history.at(-1)
    history = history.slice(0, -1)
    sel.keep(all)
    store()
  }
  async function revert() {
    if (!stale && !(await ask({ title: 'revertAsk', text: t('revertHint'), ok: 'revert', danger: true }))) return
    history = []
    store()
    load(path)
  }
  async function save() {
    if (!dirty || busy || stale) return
    const gone = rows.filter((r) => r.etag && !r.pages.length).map((r) => r.name)
    if (gone.length && !(await ask({ title: 'saveTable', text: `${t('emptiedFiles')} ${gone.join(', ')}. ${t('recoverable')}`, ok: 'save' }))) return
    clearTimeout(waiting)
    busy = true
    const n = dirty
    if (await attempt(() => api('POST', 'table', { path }, toSave(rows)))) {
      toast(`${count(n, 'archive', 'archives')} ${t(n === 1 ? 'rewrittenOne' : 'rewritten')}. ${t('originalsToTrash')}`)
      history = []
      sel.clear()
    }
    busy = false
    load(path)
  }

  const chosen = $derived(all.filter((id) => sel.has(id)))
  const move = (row, before) => change(placed(rows, sel.ids, row, before))
  const toStart = () => move(target, rows.find((r) => r.name === target).pages.find((p) => !sel.has(p.id))?.id)
  const first = $derived(rows.find((r) => r.pages.some((p) => p.id === chosen[0])))
  const target = $derived(rows.some((r) => r.name === dest) ? dest : (rows[rows.indexOf(first) + 1] ?? rows.at(-2) ?? rows[0])?.name) // the next one
  async function split() {
    const taken = [...folder.files.map((f) => f.name), ...rows.map((r) => r.name)]
    let typed = await ask({ title: 'splitHere', text: t('splitHereHint'), label: 'newName', input: freeName(first.name, taken), ok: 'split' })
    if (!typed) return
    if (!/\.cbz$/i.test(typed)) typed += '.cbz'
    if (taken.some((n) => n.toLowerCase() === typed.toLowerCase())) return toast(t('err_exists'), true)
    change(parted(rows, chosen[0], typed))
    sel.clear()
  }
  const src = (p) => url('thumb', { path: `${path}/${p.file}`, n: p.n, v: etags.get(p.file) ?? '' })
  function drag(e, p) {
    if (!sel.has(p.id)) sel.set([p.id])
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', p.id)
  }
  const after = (e) => { const r = e.currentTarget.getBoundingClientRect(); return e.clientX > r.left + r.width / 2 }
  function drop(e, r, i) {
    e.preventDefault()
    e.stopPropagation()
    move(r.name, i === undefined ? undefined : r.pages[i + (after(e) ? 1 : 0)]?.id)
    over = ''
  }
  function keydown(e) {
    if (app.question || e.target.closest('input:not([type=checkbox]), select, textarea')) return
    const ctrl = e.ctrlKey || e.metaKey
    if (ctrl && e.key === 'z') { e.preventDefault(); undo() }
    else if (ctrl && e.key === 's') { e.preventDefault(); save() }
    else if (e.key === 'Escape') sel.clear()
    else if (e.key === 'Delete' && sel.size) change(without(rows, sel.ids))
  }
</script>

<svelte:window onkeydown={keydown} />

<Header title={t('table')} sub={phone.current ? name : t('tableSub')} crumbs={[[t('library'), link('library')], [name, link('folder', { path })]]}>
  <button class={{ icon: phone.current }} disabled={!history.length || busy} onclick={undo} title="Ctrl Z" aria-label={t('undo')}><Icon name="undo" /> <span class="desk">{t('undo')}</span></button>
  <button class="desk" disabled={!history.length || busy} onclick={revert}>{t('revert')}</button>
  <button class="primary" disabled={!dirty || busy || stale} onclick={save} title="Ctrl S"><Icon name="check" /> {t(busy ? 'working' : 'save')}{dirty ? ` (${num(dirty)})` : ''}</button>
</Header>

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !folder}<p class="body muted">{t('loading')}</p>
{:else}
  <div class="body col grow">
    {#if stale}<div class="row wrap"><p class="warn grow">{t('staleTable')}</p><button onclick={revert}>{t('startOver')}</button></div>{/if}
    {#each rows as r (r.name)}
      <section class="card" aria-label={r.name}>
        <div class="row wrap">
          <h2 class="grow">{shortName(r.name, name)} <span class="muted small">{count(r.pages.length, 'page', 'pages')}{!r.etag ? ` · ${t('newArchive')}` : !r.pages.length ? ` · ${t('goesToTrash')}` : r.pages.length !== r.count ? ` · ${t('were')} ${num(r.count)}` : ''}</span></h2>
          {#if isChanged(r)}<span class="chip accent">{t('changedArchive')}</span>
          {:else}<button class="icon plain" onclick={() => { rows = rows.filter((x) => x !== r); sel.keep(all) }} title={t('offTable')} aria-label="{t('offTable')}: {r.name}"><Icon name="x" /></button>{/if}
        </div>
        <ul class={{ over: over === r.name }} role="list" ondragover={(e) => { e.preventDefault(); over = r.name }} ondragleave={() => (over = '')} ondrop={(e) => drop(e, r)}>
          {#each r.pages as p, i (p.id)}
            <Row data-over={over === p.id || undefined} draggable={!phone.current} ondragstart={(e) => drag(e, p)} ondragend={() => (over = '')}
              ondragover={(e) => { e.preventDefault(); e.stopPropagation(); over = after(e) ? (r.pages[i + 1]?.id ?? r.name) : p.id }} ondrop={(e) => drop(e, r, i)}>
              <button type="button" class={['page plain', { chosen: sel.has(p.id) }]} aria-pressed={sel.has(p.id)} aria-label="{t('page')} {i + 1}, {r.name}"
                onclick={(e) => sel.click(p.id, all, e)} ondblclick={() => open(link('read', { path: `${path}/${p.file}`, n: p.n }))}>
                <Picture src={src(p)} ratio="2 / 3" fit="contain" />
                <span class={['small', p.file === r.name ? 'muted' : 'from']}>{num(i + 1)}</span>
              </button>
            </Row>
          {:else}<li class="empty muted small">{t('dropPages')}</li>{/each}
        </ul>
      </section>
    {:else}<p class="muted">{t('tableEmpty')}</p>{/each}
    <div class="row wrap">
      <select aria-label={t('addArchive')} value="" onchange={(e) => { add([e.target.value]); e.target.value = '' }} disabled={!spare.length || stale}>
        <option value="">+ {t('addArchive')}</option>
        {#each spare as f (f.path)}<option value={f.name}>{shortName(f.name, name)} ({num(f.pages)})</option>{/each}
      </select>
      <span class="muted small grow desk">{t('tableHint')}</span>
    </div>
  </div>
  {#if sel.size}
    <footer class="row wrap" role="toolbar" aria-label={t('selected')}>
      <strong class="grow">{count(sel.size, 'pageOne', 'pageMany')}</strong>
      <label class="row small">{t('moveInto')} <select bind:value={() => target, (v) => (dest = v)}>{#each rows as r (r.name)}<option value={r.name}>{shortName(r.name, name)}</option>{/each}</select></label>
      <button onclick={toStart}><Icon name="first" /> {t('atStart')}</button>
      <button onclick={() => move(target)}><Icon name="last" /> {t('atEnd')}</button>
      <button onclick={split} disabled={first?.pages[0].id === chosen[0]}><Icon name="cut" /> {t('splitHere')}</button>
      <button class="danger" onclick={() => change(without(rows, sel.ids))}><Icon name="trash" /> {t('removeShort')}</button>
      <button class="icon plain" onclick={() => sel.clear()} aria-label={t('clearSelection')} title={t('clearSelection')}><Icon name="x" /></button>
    </footer>
  {/if}
{/if}

<style>
  h2 .small { font-weight: 400; margin-left: 6px; }
  .card { padding: 14px 16px; }
  .accent { color: var(--accent-text); }
  ul { list-style: none; margin: 12px 0 0; padding: 4px; max-height: 40vh; overflow-y: auto; border-radius: 4px;
    display: grid; grid-template-columns: repeat(auto-fill, minmax(84px, 1fr)); gap: 2px 0; --tall: 146px; }
  ul > :global(li) { padding: 4px; } /* room for the mark of the selection */
  ul.over { box-shadow: inset 0 0 0 2px var(--accent); }
  ul :global([data-over]) { box-shadow: -4px 0 0 var(--accent); }
  .page { display: block; width: 100%; padding: 0; border: 0; border-radius: 3px; text-align: center; cursor: grab; }
  .page.chosen { outline: 3px solid var(--accent); outline-offset: 1px; }
  .from { color: var(--accent-text); font-weight: 700; }
  .empty { grid-column: 1 / -1; padding: 28px; border: 1px dashed var(--line); border-radius: 4px; text-align: center; }
  footer { position: sticky; bottom: 0; z-index: 5; padding: 12px 24px; background: var(--raised); border-top: 1px solid var(--accent); }
  footer select { max-width: 200px; }
  :global(.phone) .card { padding: 12px; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(72px, 1fr)); }
  :global(.phone) .page { min-height: 0; user-select: none; -webkit-touch-callout: none; }
  :global(.phone) footer { bottom: var(--foot); padding: 8px 12px; }
  :global(.phone) footer strong { flex-basis: 60%; }
  :global(.phone) footer label { flex: 1 1 100%; }
  :global(.phone) footer label select { flex: 1; max-width: none; }
  :global(.phone) footer button { padding: 0 10px; }
</style>
