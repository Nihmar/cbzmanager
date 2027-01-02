<script>
  import { onDestroy, untrack } from 'svelte'
  import { api, app, ask, attempt, base, folderActions, go, link, live, noDraft, phone, saveFirst, shortName, url } from './app.svelte.js'
  import AddImage from './AddImage.svelte'
  import Direction from './Direction.svelte'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import Operation from './Operation.svelte'
  import { resumeAt } from './pages.js'
  import Picture from './Picture.svelte'
  import { Selection } from './selection.svelte.js'
  import Sheet from './Sheet.svelte'
  import Tile from './Tile.svelte'

  let folder = $state.raw(null)
  let error = $state('')
  let menu = $state(null)
  let covering = $state.raw(null) // the file a cover is looked for
  let panel = $state('') // the operation being set up
  const sel = new Selection()
  onDestroy(() => sel.stop())

  let path = $derived(app.route.path)
  let from = $derived(folder?.inLibrary === false ? 'folders' : undefined)

  let turn = 0
  async function load(p) {
    const mine = ++turn
    try {
      // The names first: looking into hundreds of new archives takes a while.
      for (const quick of [{ quick: 1 }, {}]) {
        const f = await api('GET', 'folder', { path: p, ...quick })
        if (mine !== turn) return // the user already moved on
        folder = f
        error = ''
        sel.keep(order)
        if (!f.files.some((x) => x.pending)) return
      }
    } catch (e) {
      if (mine === turn) error = e.message
    }
  }
  $effect(() => {
    // Its own answer must not start it again.
    if (untrack(() => folder)?.path !== path) { folder = covering = null; panel = ''; sel.stop() }
    live.changes
    load(path)
  })

  const kinds = { volumeGroup: ['volume'], chapterGroup: ['chapter', 'titled', 'special'], otherGroup: ['other', 'backup'] }
  let groups = $derived(
    Object.entries(kinds)
      .map(([key, k]) => [key, (folder?.files ?? []).filter((f) => k.includes(f.kind))])
      .filter(([, files]) => files.length),
  )
  let files = $derived(groups.flatMap(([, f]) => f))
  let order = $derived(files.map((f) => f.path))
  let chosen = $derived(files.filter((f) => sel.has(f.path)))
  let total = $derived(files.reduce((n, f) => n + f.size, 0))

  // The front of a flat jacket depends on the direction.
  let front = $derived((folder?.direction.chosen || folder?.direction.found) === 'ltr' ? 'l' : '')
  const label = (f) => shortName(f.name, folder.name)

  const open = (f) => go('archive', { path: f.path })
  const read = (f) => go('read', { path: f.path })
  async function copy(f) {
    await attempt(() => navigator.clipboard.writeText(f.path), t('copied'))
  }
  async function rename(f) {
    const name = await ask({ title: 'rename', input: f.name, label: 'newName', ok: 'rename' })
    if (name && name !== f.name && (await attempt(() => api('POST', 'rename', {}, { path: f.path, name })))) load(path)
  }
  function uncover() {
    covering = null
    document.title = `${folder.name} · cbzmanager` // the header below was never redrawn
  }
  async function addCover(pic, replace) {
    const f = covering
    if (!(await attempt(() => saveFirst(f.path, f.etag, () => pic, replace), t('saved')))) return
    if (covering === f) uncover()
    load(path)
  }
  async function trash() {
    const text = `${chosen.length === 1 ? chosen[0].name : count(chosen.length, 'file', 'files')} (${size(chosen.reduce((n, f) => n + f.size, 0))}). ${t('recoverable')}`
    if (!(await ask({ title: 'moveToTrashAsk', text, ok: 'moveToTrash' }))) return
    await attempt(() => api('POST', 'trash', {}, { paths: chosen.map((f) => f.path) }), t('moved'))
    sel.stop()
    load(path)
  }
  function moved(to) {
    const next = to || folder.up
    location.replace(next ? link('folder', { path: next }) : link('library')) // the old address leads nowhere
  }
  async function mark(state) {
    if (await attempt(() => api('POST', 'reading', {}, { paths: chosen.map((f) => f.path), state }))) load(path)
  }
  const isCbr = (f) => /\.cbr$/i.test(f.name)
  // Operations on the selection, or on the whole folder when nothing is selected.
  let scope = $derived(chosen.length ? chosen : files)
  let operations = $derived([
    ['validate', 'check', true],
    ['webp', 'img', scope.some((f) => !isCbr(f))],
    ['cbr', 'file', scope.some(isCbr)],
    ['comicinfo', 'info', scope.some((f) => !isCbr(f))],
    ['delete', 'trash', scope.some((f) => !isCbr(f))],
    ['rename', 'edit', true],
    ['volumes', 'lib', scope.some((f) => f.kind === 'chapter' || f.kind === 'titled')],
  ].filter(([, , fits]) => fits))
  // On a phone a short word says what an operation is, a hint the rest.
  const hints = { validate: 'deepHint', webp: 'onlySmaller', rename: 'renameHint', volumes: 'toVolumesHint', cbr: 'cbrShort', delete: 'deleteHint' }
  const operate = (skip = []) => operations.filter(([kind]) => !skip.includes(kind))
    .map(([kind, icon], i) => ({ label: title(kind), icon, line: !i, hint: hints[kind] && t(hints[kind]), key: kind === 'validate' ? 'F8' : '', run: () => (panel = kind) }))
  // Tools with a page of their own; those for some files take the selection.
  let tools = $derived.by(() => {
    const cbz = scope.filter((f) => !isCbr(f) && f.kind !== 'backup')
    const some = chosen.length ? { files: JSON.stringify(cbz.map((f) => f.name)) } : {}
    return [
      ['table', 'cut', 'tableSub', chosen.length ? some : {}, cbz.length],
      ['recipe', 'zap', 'recipeSub', some, cbz.length],
      ['covers', 'img', 'coversSub', {}, folder?.inLibrary && files.some((f) => f.kind === 'volume')],
      ['shelf', 'lib', 'shelfSub', {}, folder?.inLibrary && files.some((f) => f.kind === 'volume')],
      ['alike', 'search', 'alikeSub', {}, folder?.inLibrary && cbz.length],
      ['copies', 'file', 'copiesSub', {}, folder?.inLibrary && cbz.length],
      ['versus', 'merge', 'versusSub', {}, true],
    ].filter(([, , , , fits]) => fits).map(([name, icon, hint, params]) => ({ label: name, icon, hint: t(hint), run: () => go(name, { path, ...params }) }))
  })
  let next = $derived(resumeAt(files))
  let seen = $derived(files.filter((f) => f.reading?.done).length)
  const folderMenu = () => (menu = { title: folder.name, items: [
    ...(files.length ? [...operate(), ...tools.map((x, i) => ({ ...x, line: !i }))] : []), ...(folder.inLibrary ? folderActions(path, moved) : []),
    { label: 'refresh', icon: 'rev', line: true, run: () => load(path) },
  ] })
  // What the bar of the selection does not show already.
  const pickedMenu = () => (menu = { title: count(chosen.length, 'selectedOne', 'selected'), items: [
    ...(chosen.length === 1 ? actions(chosen[0]).filter((a) => ['open', 'read', 'download', 'copyPath', 'rename', 'coverNet', 'manageInfo'].includes(a.label)) : []),
    ...operate(['validate', 'webp', ...(chosen.length === 1 ? ['rename'] : [])]),
    ...tools.slice(0, 2).map((x, i) => ({ ...x, line: !i })),
    ...marks().slice(0, 2).map((m, i) => ({ ...m, line: !i })),
  ] })
  const title = (kind) => ({ cbr: 'cbrTitle', rename: 'renameAll', volumes: 'toVolumes' }[kind] ?? kind)

  const marks = () => [
    ...(chosen.some((f) => !f.reading?.done) ? [{ label: 'markRead', icon: 'check', line: true, run: () => mark('read') }] : []),
    ...(chosen.some((f) => f.reading) ? [{ label: 'markUnread', icon: 'undo', run: () => mark('unread') }] : []),
  ]
  const actions = (f) => [
    { label: 'open', icon: 'folder', key: '↵', run: () => open(f) },
    { label: 'read', icon: 'eye', key: t('space'), run: () => read(f) },
    { label: 'download', icon: 'down', href: url('download', { path: f.path }) },
    ...(navigator.clipboard ? [{ label: 'copyPath', icon: 'file', run: () => copy(f) }] : []),
    { label: 'rename', icon: 'edit', key: 'F2', run: () => rename(f) },
    ...(isCbr(f) ? [] : [{ label: 'coverNet', icon: 'net', run: async () => { if (await attempt(() => noDraft(f.path))) covering = f } }]),
    { label: 'manageInfo', icon: 'info', run: () => go('comicinfo', { path: f.path }) },
    ...marks(),
    ...operate(),
    { label: 'moveToTrash', icon: 'trash', key: t('delKey'), danger: true, line: true, run: trash },
  ]
  function openMenu(e, f) {
    e.preventDefault()
    if (phone.current) return sel.picking ? sel.toggle(f.path) : sel.start(f.path)
    if (!sel.has(f.path)) sel.set([f.path])
    menu = { x: e.clientX, y: e.clientY, items: actions(f) }
  }

  function keydown(e) {
    if (e.target.closest('input, select, textarea, dialog') || menu || covering) return
    if (e.key === 'a' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); sel.set(order) }
    else if (e.key === 'Escape') sel.clear()
    else if (e.key === ' ' && chosen.length === 1 && !e.target.closest('button:not(.tile), a')) { e.preventDefault(); read(chosen[0]) }
    else if (e.key === 'F8') { e.preventDefault(); panel = 'validate' }
    else if (e.key === 'F2' && chosen.length === 1) { e.preventDefault(); rename(chosen[0]) }
    else if (e.key === 'Delete' && chosen.length) trash()
    else if (e.key === 'F5' && !e.ctrlKey) { e.preventDefault(); load(path) }
  }
</script>

<svelte:window onkeydown={keydown} />

{#if sel.picking}
<Header title={count(sel.size, 'selectedOne', 'selected')} onleave={() => sel.stop()}>
  <button class="plain all" onclick={() => sel.set(sel.size === order.length ? [] : order)}>{t(sel.size === order.length ? 'none' : 'everything')}</button>
</Header>
{:else}
<Header
  title={folder?.name ?? base(path)}
  crumbs={[from ? [t('folders'), link('folders')] : [t('library'), link('library')], ...(folder?.up ? [[base(folder.up), link('folder', { path: folder.up })]] : [])]}
  sub={!phone.current && folder && `${path} · ${count(files.length, 'archive', 'archives')} · ${size(total)}`}
>
  {#if files.some((f) => f.kind === 'chapter' && !isCbr(f))}<a class="button primary" href={link('merge', { path })}><Icon name="merge" /> {t('mergeTitle')}</a>{/if}
  {#if folder && files.length}<Direction {path} value={folder.direction} onchange={() => load(path)} />{/if}
  <button class="icon" onclick={() => load(path)} title={t('refresh') + ' (F5)'} aria-label={t('refresh')}><Icon name="rev" /></button>
  {#if folder?.inLibrary}<button class="icon" onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.bottom + 4, items: folderActions(path, moved) } }} title={t('folderActions')} aria-label={t('folderActions')}><Icon name="more" width={3} /></button>{/if}
  {#snippet compact()}{#if folder}<button class="icon plain" onclick={folderMenu} aria-label={t('folderActions')}><Icon name="more" size={22} width={3} /></button>{/if}{/snippet}
</Header>
{/if}

{#if phone.current}
  {#if files.length}
    <div class="about row">
      <div class="front"><Picture src={url('thumb', { path: files[0].path, n: -1, v: files[0].etag + front })} ratio="2 / 3" /></div>
      <div class="col grow">
        <strong>{groups.map(([key, l]) => count(l.length, ...{ volumeGroup: ['volume', 'volumes'], chapterGroup: ['chapter', 'chapters'] }[key] ?? ['other', 'others'])).join(', ')}</strong>
        <span class="muted small">{size(total)}{seen ? ` · ${num(seen)} ${t(seen === 1 ? 'readOne' : 'readMany')}` : ''}</span>
        <Direction {path} value={folder.direction} onchange={() => load(path)} />
      </div>
    </div>
    <div class="about row">
      <a class="button primary grow" href={link('read', { path: (next ?? files[0]).path })}><Icon name="play" width={2.2} /> <span class="cut">{next?.reading ? `${t('resume')} ${label(next)}` : next && seen ? `${t('read')} ${label(next)}` : t('read')}</span></a>
      {#if files.some((f) => f.kind === 'chapter' && !isCbr(f))}<a class="button" href={link('merge', { path })}><Icon name="merge" /> {t('mergeShort')}</a>{/if}
    </div>
  {/if}
  {#if sel.picking}
    <div class="actions" role="toolbar" aria-label={t('selected')}>
      <button class="tab" disabled={!sel.size} onclick={() => (panel = 'validate')}><Icon name="check" size={22} /> {t('validate')}</button>
      <button class="tab" disabled={!chosen.some((f) => !isCbr(f))} onclick={() => (panel = 'webp')}><Icon name="img" size={22} /> WebP</button>
      <button class="tab" disabled={!sel.size} onclick={() => mark(chosen.every((f) => f.reading?.done) ? 'unread' : 'read')}><Icon name="eye" size={22} /> {t(sel.size && chosen.every((f) => f.reading?.done) ? 'unreadShort' : 'readShort')}</button>
      <button class="tab error" disabled={!sel.size} onclick={trash}><Icon name="trash" size={22} /> {t('trash')}</button>
      <button class="tab" disabled={!sel.size} onclick={pickedMenu}><Icon name="more" size={22} width={3} /> {t('more')}</button>
    </div>
  {/if}
{:else if files.length}
  <div class="bar row wrap">
    <strong>{sel.size ? count(sel.size, 'selectedOne', 'selected') : t('wholeSeries')}</strong>
    {#if sel.size}<button class="icon plain" onclick={() => sel.clear()} aria-label={t('clearSelection')} title={t('clearSelection')}><Icon name="x" /></button>{/if}
    {#if chosen.length === 1}<button onclick={() => open(chosen[0])}><Icon name="folder" /> {t('open')}</button>{/if}
    {#each operations as [kind, icon] (kind)}
      <button aria-pressed={panel === kind} onclick={() => (panel = panel === kind ? '' : kind)}><Icon name={icon} /> {t(title(kind))}</button>
    {/each}
    <button aria-haspopup="menu" onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.bottom + 4, title: t('tools'), items: tools } }}><Icon name="gear" /> {t('tools')}</button>
    {#if chosen.length}
      <button class="icon" aria-label={t('more')} title={t('more')} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.bottom + 4, items: chosen.length > 1 ? marks() : actions(chosen[0]) } }}><Icon name="more" /></button>
    {/if}
    {#if chosen.length > 1}
      <button class="icon" onclick={trash} aria-label={t('moveToTrash')} title={t('moveToTrash')}><Icon name="trash" /></button>
    {/if}
  </div>
{/if}

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !folder}<p class="body muted">{t('loading')}</p>
{:else}
  <div class="split">
  <div class="body grow">
    {#if folder.dirs.length}
      <h2>{t('subfolders')}</h2>
      <div class="row wrap dirs">
        {#each folder.dirs as d (d.path)}<a class="button" href={link('folder', { path: d.path })}><Icon name="folder" /> {d.name}</a>{/each}
      </div>
    {/if}
    {#each groups as [key, list], i (key)}
      <div class="row head">
        <h2 class:grow={phone.current}>{t(key)}</h2> <span class="muted desk">{num(list.length)}</span>
        {#if phone.current}{#if !i}<button class="plain all" disabled={sel.picking} onclick={() => sel.start()}>{t('select')}</button>{/if}
        {:else if !i}<span class="grow muted small hint">{t('selectHint')}</span>{/if}
      </div>
      <ul>
        {#each list as f (f.path)}
          <Tile
            src={url('thumb', { path: f.path, n: -1, v: f.etag + front })}
            label={label(f)} title={f.name}
            note={isCbr(f) ? t('readonlyCbr') : f.pending ? '…' : `${num(f.pages)} ${t('pagesShort')}`}
            badge={f.problems.length ? t('damaged') : isCbr(f) ? 'CBR' : ''} bad={f.problems.length > 0}
            reading={f.reading}
            selected={sel.has(f.path)} selecting={sel.size > 0 || sel.picking}
            onselect={(e) => sel.click(f.path, order, e)} ontoggle={() => sel.toggle(f.path)}
            onopen={() => (phone.current ? read(f) : open(f))} onmenu={(e) => openMenu(e, f)}
          />
        {/each}
      </ul>
    {:else}
      {#if !folder.dirs.length}<p class="muted">{t('emptyFolder')}</p>{/if}
    {/each}
  </div>
  {#if panel}
    {#key panel}
      {#if phone.current}<Sheet title={t(title(panel))} onclose={() => (panel = '')}><Operation kind={panel} {files} {chosen} title={title(panel)} onclose={() => (panel = '')} /></Sheet>
      {:else}<Operation kind={panel} {files} {chosen} title={title(panel)} onclose={() => (panel = '')} />{/if}
    {/key}
  {/if}
  </div>
{/if}

{#if covering}
  <dialog class="cover" {@attach (el) => el.showModal()} onclose={uncover} aria-label={t('addCover')}>
    <AddImage path={covering.path} current={url('thumb', { path: covering.path, n: 0, v: covering.etag })} hint={t('coverNetHint')} onadd={addCover} onclose={uncover} />
  </dialog>
{/if}
{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .cover { width: min(1200px, 100vw - 64px); height: calc(100dvh - 64px); padding: 0; background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: 6px; }
  .cover[open] { display: flex; flex-direction: column; }
  .cover::backdrop { background: rgb(0 0 0 / 0.6); }
  :global(.phone) .cover { width: 100%; max-width: none; height: 100%; max-height: none; padding-bottom: var(--foot); border: 0; border-radius: 0; }
  .bar { position: sticky; top: 0; z-index: 5; padding: 10px 24px; background: var(--panel); border-bottom: 1px solid var(--line); }
  .bar button[aria-pressed='true'] { border-color: var(--accent); }
  .split { display: flex; align-items: flex-start; }
  .dirs { margin: 12px 0 24px; }
  .head { margin-bottom: 14px; }
  .hint { text-align: right; }
  ul { list-style: none; margin: 0 0 28px; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 18px 16px; }
  .all { color: var(--accent-text); font-weight: 700; }
  .about { gap: 14px; padding: 4px 16px 10px; }
  .about .col { gap: 6px; align-items: flex-start; }
  .about .front { flex: none; width: 76px; }
  .about .button { min-width: 0; }
  .about :global(select) { min-height: 40px; }
  .cut { overflow: hidden; text-overflow: ellipsis; }
  :global(.phone) .split { display: block; }
  :global(.phone) .head { margin-bottom: 8px; min-height: 48px; }
  :global(.phone) .head .all { margin-right: -14px; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(100px, 1fr)); gap: 8px 4px; margin: 0 -3px 20px; }
</style>
