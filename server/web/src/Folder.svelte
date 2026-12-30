<script>
  import { api, app, attempt, base, go, link, toast, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import { Selection } from './selection.svelte.js'
  import Tile from './Tile.svelte'

  let folder = $state.raw(null)
  let error = $state('')
  let menu = $state(null)
  const sel = new Selection()

  let path = $derived(app.route.path)
  let from = $derived(folder?.inLibrary === false ? 'folders' : undefined)

  async function load(p) {
    try {
      const f = await api('GET', 'folder', { path: p })
      if (p !== path) return // the user already moved on
      folder = f
      error = ''
      sel.keep(order)
    } catch (e) {
      if (p === path) error = e.message
    }
  }
  $effect(() => {
    if (folder?.path !== path) { folder = null; sel.clear() }
    load(path)
  })

  const kinds = { volumeGroup: ['volume'], chapterGroup: ['chapter', 'special'], otherGroup: ['other', 'backup'] }
  let groups = $derived(
    Object.entries(kinds)
      .map(([key, k]) => [key, (folder?.files ?? []).filter((f) => k.includes(f.kind))])
      .filter(([, files]) => files.length),
  )
  let files = $derived(groups.flatMap(([, f]) => f))
  let order = $derived(files.map((f) => f.path))
  let chosen = $derived(files.filter((f) => sel.has(f.path)))
  let total = $derived(files.reduce((n, f) => n + f.size, 0))

  // Inside a series the common "Series - " prefix only gets in the way.
  const label = (f) => {
    const name = f.name.replace(/\.cb[zr]$/i, '')
    const prefix = folder.name
    return name.startsWith(prefix + ' - ') ? name.slice(prefix.length + 3) : name.startsWith(prefix + ' V') ? name.slice(prefix.length + 1) : name
  }

  const read = (f) => go('read', { path: f.path })
  async function copy(f) {
    await attempt(() => navigator.clipboard.writeText(f.path), t('copied'))
  }
  const actions = (f) => [
    { label: 'read', icon: 'eye', key: '↵', run: () => read(f) },
    { label: 'download', icon: 'down', href: url('download', { path: f.path }) },
    ...(navigator.clipboard ? [{ label: 'copyPath', icon: 'file', run: () => copy(f) }] : []),
  ]
  function openMenu(e, f) {
    e.preventDefault()
    if (!sel.has(f.path)) sel.click(f.path, order, {})
    menu = { x: e.clientX, y: e.clientY, items: actions(f) }
  }

  function keydown(e) {
    if (e.target.closest('input, select, textarea, dialog') || menu) return
    if (e.key === 'a' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); sel.set(order) }
    else if (e.key === 'Escape') sel.clear()
    else if (e.key === 'F5' && !e.ctrlKey) { e.preventDefault(); load(path) }
  }
</script>

<svelte:window onkeydown={keydown} />

<Header
  title={folder?.name ?? base(path)}
  crumbs={[from ? [t('folders'), link('folders')] : [t('library'), link('library')]]}
  sub={folder && `${path} · ${count(files.length, 'archive', 'archives')} · ${size(total)}`}
>
  <button class="icon" onclick={() => load(path)} title={t('refresh') + ' (F5)'} aria-label={t('refresh')}><Icon name="rev" /></button>
</Header>

{#if sel.size}
  <div class="bar row wrap">
    <strong>{num(sel.size)} {t('selected')}</strong>
    <button class="icon plain" onclick={() => sel.clear()} aria-label={t('clearSelection')} title={t('clearSelection')}><Icon name="x" /></button>
    {#if chosen.length === 1}
      <button onclick={() => read(chosen[0])}><Icon name="eye" /> {t('read')}</button>
      <button class="icon" aria-label={t('more')} title={t('more')} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.bottom + 4, items: actions(chosen[0]) } }}><Icon name="more" /></button>
    {/if}
  </div>
{/if}

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !folder}<p class="body muted">{t('loading')}</p>
{:else}
  <div class="body">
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
            src={url('thumb', { path: f.path, n: -1, v: f.etag })}
            label={label(f)} title={f.name}
            note={/\.cbr$/i.test(f.name) ? t('readonlyCbr') : `${num(f.pages)} ${t('pagesShort')}`}
            badge={f.problems.length ? t('damaged') : /\.cbr$/i.test(f.name) ? 'CBR' : ''} bad={f.problems.length > 0}
            selected={sel.has(f.path)}
            onselect={(e) => sel.click(f.path, order, e)} ontoggle={() => sel.toggle(f.path)}
            onopen={() => read(f)} onmenu={(e) => openMenu(e, f)}
          />
        {/each}
      </ul>
    {:else}
      {#if !folder.dirs.length}<p class="muted">{t('emptyFolder')}</p>{/if}
    {/each}
  </div>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .bar { position: sticky; top: 0; z-index: 5; padding: 10px 24px; background: var(--panel); border-bottom: 1px solid var(--line); }
  .dirs { margin: 12px 0 24px; }
  .head { margin-bottom: 14px; }
  .hint { text-align: right; }
  ul { list-style: none; margin: 0 0 28px; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 18px 16px; }
  @media (max-width: 720px) { .hint { display: none; } .bar { top: 0; } }
</style>
