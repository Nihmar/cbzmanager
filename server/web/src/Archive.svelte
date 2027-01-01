<script>
  import { onDestroy, tick } from 'svelte'
  import AddImage from './AddImage.svelte'
  import { api, app, ask, attempt, base, go, link, live, phone, toast, url } from './app.svelte.js'
  import Editor from './Editor.svelte'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, problemHelp, problemsText, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import { ext, moved, movedTo, numbered } from './pages.js'
  import { Selection } from './selection.svelte.js'
  import Tile from './Tile.svelte'

  // A page is { id, name, size, n } (position in the archive) or
  // { id, name, size, picture } (a new or changed one, kept by the server).
  let data = $state.raw(null)
  let pages = $state.raw([])
  let history = $state.raw([]) // earlier lists, for undo
  let error = $state('')
  let stale = $state(false)
  let busy = $state(false)
  let menu = $state(null)
  let editing = $state.raw(null) // pages open in the editor
  let adding = $state(false)
  let permanent = $state(false)
  let over = $state(-1)
  let grid = $state()
  let input = $state()
  let other = $state() // the input for the picture that takes the place of a page
  let target = '' // that page
  const sel = new Selection()
  onDestroy(() => sel.stop())

  let path = $derived(app.route.path)
  let order = $derived(pages.map((p) => p.id))
  let chosen = $derived(pages.filter((p) => sel.has(p.id)))
  let f = $derived(data?.file)
  let dirty = $derived(history.length > 0)
  const original = (d) => d.pages.map((p, n) => ({ id: 'n' + n, name: p.name, size: p.size, n }))

  async function load(p, keep) {
    try {
      const d = await api('GET', 'archive', { path: p })
      if (p !== path || (keep && d.file.etag === data?.file.etag)) return
      const e = d.readonly ? {} : await api('GET', 'edit', { path: p })
      if (p !== path) return
      data = d
      pages = original(d)
      history = []
      stale = !!e.stale
      if (e.state && !e.stale) { pages = e.state.pages; history = e.state.history }
      sel.keep(order)
      error = ''
      const wanted = d.readonly || app.route.edit === undefined ? null : pages.find((x) => x.n === +app.route.edit)
      const shown = pages.findIndex((x) => x.n === +app.route.show)
      if (wanted || shown >= 0) { // once: not again after saving or going back
        if (wanted) editing = [wanted]
        delete app.route.edit
        delete app.route.show
        window.history.replaceState(null, '', link('archive', { path: p }))
        await tick()
        grid?.children[shown]?.scrollIntoView({ block: 'center' })
      }
    } catch (e) { if (p === path) error = e.message }
  }
  $effect(() => {
    live.changes
    if (data?.file.path !== path) { data = null; editing = null; adding = false; sel.stop(); load(path) }
    else if (!busy) load(path, true)
  })

  const pageUrl = (p, small) => p.picture
    ? url('edit/picture', { path, id: p.picture, v: 1, ...(small ? { small: 1 } : {}) })
    : url(small ? 'thumb' : 'page', { path, n: p.n, v: f.etag })

  // Every change goes through here: undo list, then a copy on the server.
  function change(list) {
    history = [...history.slice(-49), pages]
    pages = list
    sel.keep(order)
    store()
  }
  let waiting
  function store() {
    clearTimeout(waiting)
    const p = path
    const body = { etag: f.etag, state: { pages, history } }
    waiting = setTimeout(() => attempt(() => (body.state.history.length ? api('PUT', 'edit', { path: p }, body) : api('DELETE', 'edit', { path: p }))), 300)
  }
  function undo() {
    if (!dirty) return
    pages = history.at(-1)
    history = history.slice(0, -1)
    sel.keep(order)
    store()
  }
  async function revert() {
    if (!(await ask({ title: 'revertAsk', text: t('revertHint'), ok: 'revert', danger: true }))) return
    pages = original(data)
    history = []
    store()
  }
  async function save() {
    if (!dirty || busy) return
    clearTimeout(waiting)
    busy = true
    const body = { etag: f.etag, permanent, pages: pages.map((p) => ({ n: p.n ?? 0, picture: p.picture ?? 0, name: p.name })) }
    if (await attempt(() => api('POST', 'edit/save', { path }, body), t('saved'))) { data = null; await load(path) }
    busy = false
  }

  // The server renumbers when names do not follow the order: show it beforehand.
  let willNumber = $derived(dirty && pages.some((p, i) => i && pages[i - 1].name >= p.name))
  let shownNames = $derived(willNumber ? numbered(pages).map((p) => p.name) : pages.map((p) => p.name))

  let displaced = $derived(moved(pages))

  const remove = () => { if (chosen.length && chosen.length < pages.length) change(pages.filter((p) => !sel.has(p.id))); else if (chosen.length) toast(t('err_allpages'), true) }
  function moveTo(to) {
    const list = movedTo(pages, sel.ids, to)
    if (list.some((p, i) => p !== pages[i])) change(list)
  }
  function step(d) {
    if (!chosen.length) return
    const i = d < 0 ? pages.indexOf(chosen[0]) : pages.indexOf(chosen.at(-1))
    moveTo(d < 0 ? Math.max(0, i - 1) : Math.min(pages.length, i + 2))
  }
  const byName = (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true })

  let last = 0
  const fresh = (pic, name) => ({ id: `p${pic.picture}-${++last}`, name: name + pic.ext, size: pic.size, picture: pic.picture, w: pic.width, h: pic.height })
  function insertFront(pics, replace = false) {
    const list = [...pics.map((p) => fresh(p, 'new')), ...pages.slice(replace ? 1 : 0)]
    change(numbered(list))
    sel.set(list.slice(0, pics.length).map((p) => p.id))
  }
  async function addFiles(files) {
    const p = path
    const pics = []
    for (const file of files) {
      const r = await attempt(() => api('POST', 'edit/add', { path: p }, file))
      if (p !== path) return // another file was opened
      if (r) pics.push(r)
    }
    if (pics.length) insertFront(pics)
  }
  function replace() {
    target = chosen[0].id
    other.click()
  }
  async function replaceWith(file) {
    const p = path
    const r = await attempt(() => api('POST', 'edit/add', { path: p }, file))
    const i = pages.findIndex((x) => x.id === target)
    if (!r || p !== path || i < 0) return // another file was opened, or the page is gone
    applyEdit({ [target]: [r] })
    sel.set([pages[i].id])
  }
  // result: page id -> the pictures that take its place
  function applyEdit(result) {
    const split = Object.values(result).some((p) => p.length > 1)
    const list = pages.flatMap((p) => {
      const pics = result[p.id]
      return pics ? pics.map((x) => fresh(x, p.name.slice(0, p.name.lastIndexOf('.')))) : [p]
    })
    change(split ? numbered(list) : list)
    editing = null
  }

  const findAlike = () => go('alike', { path: data.dir, samples: JSON.stringify(chosen.filter((p) => p.n !== undefined).slice(0, 20).map((p) => ({ path, n: p.n, etag: f.etag }))) })

  let actions = $derived([
    { label: 'edit', icon: 'edit', key: '↵', disabled: !chosen.length, run: () => (editing = chosen) },
    { label: 'replaceIt', icon: 'img', hint: t('replaceHint'), disabled: chosen.length !== 1, run: replace },
    { label: 'read', icon: 'eye', key: t('space'), disabled: chosen[0]?.n === undefined, run: () => read(chosen[0]) },
    { label: 'findAlike', icon: 'search', disabled: !chosen.some((p) => p.n !== undefined), run: findAlike },
    { label: 'moveFirst', icon: 'first', line: true, run: () => moveTo(0) },
    { label: 'moveUp', icon: 'left', key: 'Alt ←', run: () => step(-1) },
    { label: 'moveDown', icon: 'right', key: 'Alt →', run: () => step(1) },
    { label: 'moveLast', icon: 'last', run: () => moveTo(pages.length) },
    ...listActions,
    { label: 'removePages', icon: 'trash', key: t('delKey'), danger: true, line: true, run: remove },
  ])
  const listActions = [
    { label: 'sortByName', icon: 'sort', line: true, run: () => change([...pages].sort(byName)) },
    { label: 'reverse', icon: 'rev', run: () => change([...pages].reverse()) },
    { label: 'renumberAll', icon: 'num', run: () => change(numbered(pages)) },
  ]
  // On a phone: what concerns the whole file, and the selected pages.
  const fileMenu = () => (menu = { title: f.name, items: [
    { label: 'manageInfo', icon: 'info', run: () => go('comicinfo', { path }) },
    ...(data.readonly ? [] : [
      { label: 'addFront', icon: 'plus', line: true, run: () => input.click() },
      { label: 'fromInternet', icon: 'net', run: () => (adding = true) },
      ...listActions,
    ]),
    { label: 'previousFile', icon: 'left', line: true, disabled: !data.prev, run: () => go('archive', { path: data.prev }) },
    { label: 'nextFile', icon: 'right', disabled: !data.next, run: () => go('archive', { path: data.next }) },
  ] })
  const pickedMenu = () => (menu = { title: count(sel.size, 'pageOne', 'pageMany'), items: actions.filter((a) => ['replaceIt', 'read', 'findAlike', 'moveFirst', 'moveLast'].includes(a.label)) })
  const read = (p) => go('read', { path, n: p?.n ?? 0 })
  function openMenu(e, p) {
    e.preventDefault()
    if (data.readonly) return
    if (phone.current) return sel.picking ? sel.toggle(p.id) : sel.start(p.id)
    if (!sel.has(p.id)) sel.set([p.id])
    menu = { x: e.clientX, y: e.clientY, items: actions }
  }
  function keydown(e) {
    if (editing || adding || menu || app.question || e.target.closest('input:not([type=checkbox]), select, textarea')) return
    const ctrl = e.ctrlKey || e.metaKey
    const run = (f) => { e.preventDefault(); f() }
    if (ctrl && e.key === 'a') run(() => sel.set(order))
    else if (e.key === 'Escape') sel.clear()
    else if (e.key === ' ' && !e.target.closest('button:not(.tile), a')) run(() => read(chosen[0]))
    else if (data?.readonly) return
    else if (ctrl && e.key === 'z') run(undo)
    else if (ctrl && e.key === 's') run(save)
    else if (e.key === 'Delete') run(remove)
    else if (e.altKey && e.key === 'ArrowLeft') run(() => step(-1))
    else if (e.altKey && e.key === 'ArrowRight') run(() => step(1))
  }
  function drag(e, p) {
    if (data.readonly) return e.preventDefault()
    if (!sel.has(p.id)) sel.set([p.id])
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', p.name)
  }
  function drop(e, i) {
    e.preventDefault()
    const at = i + (after(e) ? 1 : 0)
    over = -1
    if (e.dataTransfer.files.length) addFiles([...e.dataTransfer.files])
    else moveTo(at)
  }
  const after = (e) => { const r = e.currentTarget.getBoundingClientRect(); return e.clientX > r.left + r.width / 2 }
</script>

<svelte:window onkeydown={keydown} onbeforeunload={() => clearTimeout(waiting)} />

{#if editing}
  <Editor {path} pages={editing} total={pages.length} src={pageUrl} onapply={applyEdit} onclose={() => (editing = null)} />
{:else if adding}
  <AddImage {path} current={pages[0] && pageUrl(pages[0], true)} onadd={(pic, replace) => { adding = false; insertFront([pic], replace) }} onclose={() => (adding = false)} />
{:else if sel.picking}
  <Header title={count(sel.size, 'selectedOne', 'selected')} onleave={() => sel.stop()}>
    <button class="plain all" onclick={() => sel.set(sel.size === order.length ? [] : order)}>{t(sel.size === order.length ? 'none' : 'everything')}</button>
  </Header>
  <div class="actions" role="toolbar" aria-label={t('selected')}>
    <button class="tab" disabled={!sel.size} onclick={() => (editing = chosen)}><Icon name="edit" size={22} /> {t('edit')}</button>
    <button class="tab" disabled={!sel.size} onclick={() => step(-1)}><Icon name="left" size={22} /> {t('before')}</button>
    <button class="tab" disabled={!sel.size} onclick={() => step(1)}><Icon name="right" size={22} /> {t('after')}</button>
    <button class="tab error" disabled={!sel.size} onclick={remove}><Icon name="trash" size={22} /> {t('removeShort')}</button>
    <button class="tab" disabled={!sel.size} onclick={pickedMenu}><Icon name="more" size={22} width={3} /> {t('more')}</button>
  </div>
{:else}
  <Header title={base(path)} crumbs={data ? [[t('library'), link('library')], [base(data.dir), link('folder', { path: data.dir })]] : []}
    sub={f && `${count(pages.length, 'page', 'pages')} · ${size(f.size)}${f.pages && f.webp === f.pages ? ' · WebP' : ''}${data.readonly ? ' · ' + t('readonlyCbr') : f.depth ? ' · ' + t(f.problems.length ? 'damaged' : 'validated') : ''}`}>
    {#if data}
      <button class="icon" disabled={!data.prev} onclick={() => go('archive', { path: data.prev })} title={t('previousFile')} aria-label={t('previousFile')}><Icon name="left" /></button>
      <button class="icon" disabled={!data.next} onclick={() => go('archive', { path: data.next })} title={t('nextFile')} aria-label={t('nextFile')}><Icon name="right" /></button>
      <a class="button" href={link('comicinfo', { path })}><Icon name="info" /> ComicInfo.xml</a>
      <button class="primary" onclick={() => read(chosen[0])}><Icon name="eye" /> {t('read')}</button>
    {/if}
    {#snippet compact()}{#if data}<button class="icon plain" onclick={fileMenu} aria-label={t('more')}><Icon name="more" size={22} width={3} /></button>{/if}{/snippet}
  </Header>
{/if}
{#if !editing && !adding}

  {#if error}<p class="body error" role="alert">{error}</p>
  {:else if !data}<p class="body muted">{t('loading')}</p>
  {:else}
    {#if data.readonly}<p class="note muted">{t('cbrHint')}</p>
    {:else if !phone.current}
      <div class="bar row wrap">
        <strong>{sel.size ? count(sel.size, 'pageOne', 'pageMany') : t('noneSelected')}</strong>
        {#if sel.size}<button class="icon plain" onclick={() => sel.clear()} aria-label={t('clearSelection')} title={t('clearSelection')}><Icon name="x" /></button>{/if}
        <button disabled={!sel.size} onclick={remove}><Icon name="trash" /> {t('removePages')}</button>
        <button disabled={!sel.size} onclick={() => (editing = chosen)}><Icon name="edit" /> {t(sel.size > 1 ? 'editMany' : 'edit')}</button>
        <button disabled={sel.size !== 1} onclick={replace} title={t('replaceHint')}><Icon name="img" /> {t('replaceIt')}</button>
        <button onclick={() => input.click()}><Icon name="plus" /> {t('addFront')}</button>
        <button onclick={() => (adding = true)}><Icon name="net" /> {t('fromInternet')}</button>
        <button onclick={() => change(numbered(pages))}><Icon name="num" /> {t('renumberAll')}</button>
        <button class="icon" aria-label={t('more')} title={t('more')} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.bottom + 4, items: sel.size ? actions : listActions } }}><Icon name="more" /></button>
      </div>
    {/if}
    {#if phone.current}
      <div class="row start">
        <button class="primary grow" onclick={() => read()}><Icon name="play" width={2.2} /> {t('read')}</button>
        {#if !data.readonly}<button disabled={sel.picking} onclick={() => sel.start()}><Icon name="check" /> {t('select')}</button>{/if}
      </div>
    {/if}
    <input bind:this={input} type="file" accept="image/*" multiple hidden onchange={() => { addFiles([...input.files]); input.value = '' }} />
    <input bind:this={other} type="file" accept="image/*" hidden onchange={() => { if (other.files[0]) replaceWith(other.files[0]); other.value = '' }} />
    {#if f.problems.length}
      <div class="note"><p class="error">{problemsText(f.problems)}</p>
        {#each problemHelp(f.problems) as h (h)}<p class="muted small">{h}</p>{/each}</div>
    {/if}
    {#if stale}<p class="note warn">{t('staleEdit')}</p>{/if}
    <ul class="body" bind:this={grid} ondragover={(e) => e.preventDefault()} role="list">
      {#each pages as p, i (p.id)}
        <Tile src={pageUrl(p, true)} ratio="2 / 3" fit="contain" label={num(i + 1)} title={shownNames[i]}
          note={p.picture ? t('changed') : displaced.has(p.id) ? t('movedPage') : ext(p.name).slice(1)}
          badge={f.problems.some((x) => x.page === p.n + 1) && !p.picture ? t('damaged') : ''} bad
          selected={sel.has(p.id)} selecting={sel.size > 0 || sel.picking} data-over={over === i || undefined}
          draggable={!data.readonly && !phone.current} ondragstart={(e) => drag(e, p)} ondragend={() => (over = -1)}
          ondragover={(e) => { e.preventDefault(); over = i + (after(e) ? 1 : 0) }} ondrop={(e) => { e.stopPropagation(); drop(e, i) }}
          onselect={(e) => sel.click(p.id, order, e)} ontoggle={() => sel.toggle(p.id)}
          onopen={() => (data.readonly || (phone.current && p.n !== undefined) ? read(p) : (editing = [p]))} onmenu={(e) => openMenu(e, p)} />
      {/each}
    </ul>
    {#if dirty}
      <footer class="row wrap">
        <div class="grow"><strong>{count(history.length, 'pendingOne', 'pendingMany')}</strong>
          <div class="muted small">{t(willNumber ? 'willNumber' : 'staysOnServer')}</div></div>
        <label class="check"><input type="checkbox" bind:checked={() => !permanent, (v) => (permanent = !v)} /> {t('keepOriginal')}</label>
        <button class={{ icon: phone.current }} onclick={undo} title="Ctrl Z" aria-label={t('undo')}><Icon name="undo" /> <span class="desk">{t('undo')}</span></button>
        <button onclick={revert}>{t('revert')}</button>
        <button class={permanent ? 'danger' : 'primary'} disabled={busy} onclick={save} title="Ctrl S"><Icon name="check" /> {t('saveChanges')}</button>
      </footer>
    {/if}
  {/if}
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .bar { position: sticky; top: 0; z-index: 5; padding: 10px 24px; background: var(--panel); border-bottom: 1px solid var(--line); }
  .note { padding: 12px 24px 0; }
  ul { flex: 1; align-content: start; list-style: none; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 14px 12px; }
  ul :global([data-over]) { box-shadow: -4px 0 0 var(--accent); }
  footer { position: sticky; bottom: 0; z-index: 5; padding: 12px 24px; background: var(--raised); border-top: 1px solid var(--accent); }
  footer .grow { min-width: 240px; }
  footer .check { align-items: center; margin-right: 8px; }
  .all { color: var(--accent-text); font-weight: 700; }
  :global(.phone) .start { padding: 4px 16px 8px; }
  :global(.phone) .note { padding: 4px 16px 8px; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(100px, 1fr)); gap: 8px 4px; padding-inline: 13px; }
  :global(.phone) footer { bottom: var(--foot); padding: 10px 16px; }
  :global(.phone) footer .grow { flex: 1 1 calc(100% - 60px); min-width: 0; }
  :global(.phone) footer .check { order: 1; flex-basis: 100%; }
  :global(.phone) footer button:not(.icon) { order: 2; }
  :global(.phone) footer .primary, :global(.phone) footer .danger { flex: 1; }
</style>
