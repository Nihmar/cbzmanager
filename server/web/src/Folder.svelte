<script>
  import { untrack } from 'svelte'
  import { api, app, ask, attempt, base, folderActions, go, link, live, shortName, url } from './app.svelte.js'
  import Direction from './Direction.svelte'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import Operation from './Operation.svelte'
  import { Selection } from './selection.svelte.js'
  import Tile from './Tile.svelte'

  let folder = $state.raw(null)
  let error = $state('')
  let menu = $state(null)
  let panel = $state('') // the operation being set up
  const sel = new Selection()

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
    if (untrack(() => folder)?.path !== path) { folder = null; panel = ''; sel.clear() }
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
  async function trash() {
    const text = `${chosen.length === 1 ? chosen[0].name : count(chosen.length, 'file', 'files')} (${size(chosen.reduce((n, f) => n + f.size, 0))}). ${t('recoverable')}`
    if (!(await ask({ title: 'moveToTrashAsk', text, ok: 'moveToTrash' }))) return
    await attempt(() => api('POST', 'trash', {}, { paths: chosen.map((f) => f.path) }), t('moved'))
    sel.clear()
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
  ].filter(([, , fits]) => fits))
  const title = (kind) => ({ cbr: 'cbrTitle', rename: 'renameAll' }[kind] ?? kind)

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
    { label: 'manageInfo', icon: 'info', run: () => go('comicinfo', { path: f.path }) },
    ...marks(),
    ...operations.map(([kind, icon], i) => ({ label: title(kind), icon, line: !i, key: kind === 'validate' ? 'F8' : '', run: () => (panel = kind) })),
    { label: 'moveToTrash', icon: 'trash', key: t('delKey'), danger: true, line: true, run: trash },
  ]
  function openMenu(e, f) {
    e.preventDefault()
    if (!sel.has(f.path)) sel.set([f.path])
    menu = { x: e.clientX, y: e.clientY, items: actions(f) }
  }

  function keydown(e) {
    if (e.target.closest('input, select, textarea, dialog') || menu) return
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

<Header
  title={folder?.name ?? base(path)}
  crumbs={[from ? [t('folders'), link('folders')] : [t('library'), link('library')], ...(folder?.up ? [[base(folder.up), link('folder', { path: folder.up })]] : [])]}
  sub={folder && `${path} · ${count(files.length, 'archive', 'archives')} · ${size(total)}`}
>
  {#if files.some((f) => f.kind === 'chapter' && !isCbr(f))}<a class="button primary" href={link('merge', { path })}><Icon name="merge" /> {t('mergeTitle')}</a>{/if}
  {#if folder && files.length}<Direction {path} value={folder.direction} onchange={() => load(path)} />{/if}
  <button class="icon" onclick={() => load(path)} title={t('refresh') + ' (F5)'} aria-label={t('refresh')}><Icon name="rev" /></button>
  {#if folder?.inLibrary}<button class="icon" onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.bottom + 4, items: folderActions(path, moved) } }} title={t('folderActions')} aria-label={t('folderActions')}><Icon name="more" width={3} /></button>{/if}
</Header>

{#if files.length}
  <div class="bar row wrap">
    <strong>{sel.size ? count(sel.size, 'selectedOne', 'selected') : t('wholeSeries')}</strong>
    {#if sel.size}<button class="icon plain" onclick={() => sel.clear()} aria-label={t('clearSelection')} title={t('clearSelection')}><Icon name="x" /></button>{/if}
    {#if chosen.length === 1}<button onclick={() => open(chosen[0])}><Icon name="folder" /> {t('open')}</button>{/if}
    {#each operations as [kind, icon] (kind)}
      <button aria-pressed={panel === kind} onclick={() => (panel = panel === kind ? '' : kind)}><Icon name={icon} /> {t(title(kind))}</button>
    {/each}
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
        <h2>{t(key)}</h2> <span class="muted">{num(list.length)}</span>
        {#if !i}<span class="grow muted small hint">{t('selectHint')}</span>{/if}
      </div>
      <ul>
        {#each list as f (f.path)}
          <Tile
            src={url('thumb', { path: f.path, n: -1, v: f.etag + front })}
            label={label(f)} title={f.name}
            note={isCbr(f) ? t('readonlyCbr') : f.pending ? '…' : `${num(f.pages)} ${t('pagesShort')}`}
            badge={f.problems.length ? t('damaged') : isCbr(f) ? 'CBR' : ''} bad={f.problems.length > 0}
            reading={f.reading}
            selected={sel.has(f.path)} selecting={sel.size > 0}
            onselect={(e) => sel.click(f.path, order, e)} ontoggle={() => sel.toggle(f.path)}
            onopen={() => open(f)} onmenu={(e) => openMenu(e, f)}
          />
        {/each}
      </ul>
    {:else}
      {#if !folder.dirs.length}<p class="muted">{t('emptyFolder')}</p>{/if}
    {/each}
  </div>
  {#if panel}
    {#key panel}<Operation kind={panel} {files} {chosen} title={title(panel)} onclose={() => (panel = '')} />{/key}
  {/if}
  </div>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .bar { position: sticky; top: 0; z-index: 5; padding: 10px 24px; background: var(--panel); border-bottom: 1px solid var(--line); }
  .bar button[aria-pressed='true'] { border-color: var(--accent); }
  .split { display: flex; align-items: flex-start; }
  .dirs { margin: 12px 0 24px; }
  .head { margin-bottom: 14px; }
  .hint { text-align: right; }
  ul { list-style: none; margin: 0 0 28px; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 18px 16px; }
  @media (max-width: 720px) { .hint { display: none; } .split { flex-direction: column-reverse; } .split > :global(*) { width: 100%; } }
</style>
