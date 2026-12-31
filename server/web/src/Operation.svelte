<script>
  import { api, attempt, base, phone, startJob, url } from './app.svelte.js'
  import Icon from './Icon.svelte'
  import { count, num, size, t } from './i18n.svelte.js'
  import { parsePages } from './pages.js'
  import Picture from './Picture.svelte'

  // One panel for every batch operation; o holds the options the server expects.
  let { kind, title, files, chosen, onclose } = $props()

  // The panel is created anew for every kind.
  // svelte-ignore state_referenced_locally
  const stored = JSON.parse(localStorage['op_' + kind] ?? '{}')
  let o = $state({ cores: 0, permanent: false, deep: true, skipChecked: true, quality: 0, onlySmaller: true, skipWebp: true, dropInfo: true,
    rename: true, skipExisting: true, trashSource: false, webp: false, keepInfo: true, renumber: true, titles: true, ...stored })
  let pages = $state('')
  let night = $state(false)
  let everything = $state(false)
  let cpus = $state(8)
  let test = $state.raw(null)

  attempt(() => api('GET', 'settings')).then((r) => { if (r) { cpus = r.cpus; o.quality ||= r.settings.quality } })

  // Standard names: the server works them out, the job uses the same ones.
  // Chapters turned into volumes are a renaming too.
  // svelte-ignore state_referenced_locally
  const renaming = kind === 'rename' || kind === 'volumes'
  let naming = $derived({ series, titles: o.titles, volumes: kind === 'volumes' })
  // svelte-ignore state_referenced_locally
  let series = $state(base(files[0]?.path.slice(0, -files[0].name.length - 1) ?? ''))
  let plan = $state.raw(null)
  let planError = $state('')
  $effect(() => {
    if (!renaming) return
    const ask = { paths: targets.map((f) => f.path), params: naming }
    let old = false
    const timer = setTimeout(async () => {
      try {
        const r = await api('POST', 'names', {}, ask)
        if (!old) { plan = r; planError = '' }
      } catch (e) {
        if (!old) { plan = null; planError = e.message }
      }
    }, 250)
    return () => { old = true; clearTimeout(timer) }
  })
  let renamed = $derived((plan ?? []).filter((n) => !n.note))
  const noted = (note) => (plan ?? []).filter((n) => n.note === note)

  const cbr = (f) => /\.cbr$/i.test(f.name)
  const fits = { validate: () => true, webp: (f) => !cbr(f), cbr, comicinfo: (f) => !cbr(f) && f.comicinfo, delete: (f) => !cbr(f), rename: () => true, volumes: (f) => f.kind !== 'volume' }
  let scope = $derived(chosen.length && !everything ? chosen : files)
  let targets = $derived(scope.filter(fits[kind]))
  let toRead = $derived(kind !== 'validate' || !o.skipChecked ? targets : targets.filter((f) => f.depth !== 'deep' && (o.deep || f.depth !== 'quick')))
  const sum = (list) => list.reduce((n, f) => n + f.size, 0)

  let doomed = $derived(kind === 'delete' ? targets.map((f) => [f, parsePages(pages, f.pages)]) : [])
  let doomedPages = $derived(doomed.reduce((n, [, p]) => n + (p?.length ?? 0), 0))
  // These two depend on what is inside the archives, which may still be unread.
  let reading = $derived(['comicinfo', 'delete'].includes(kind) && scope.some((f) => f.pending))
  let ready = $derived(targets.length > 0 && !reading && (kind !== 'delete' || doomedPages > 0) && (!renaming || renamed.length > 0))

  async function tryPage() {
    const f = targets[0]
    test = { busy: true }
    const n = Math.max(0, Math.min(3, f.pages - 1))
    const get = async (what, params) => {
      const r = await fetch(url(what, { path: f.path, n, v: f.etag, ...params }))
      if (!r.ok) throw new Error(t('pageDamaged'))
      const b = await r.blob()
      return { size: b.size, src: URL.createObjectURL(b) }
    }
    const r = await attempt(async () => ({ before: await get('page', {}), after: await get('webp', { q: o.quality }), q: o.quality }))
    test = r ?? null
  }
  $effect(() => {
    const old = test
    return () => { for (const x of [old?.before, old?.after]) if (x) URL.revokeObjectURL(x.src) }
  })

  async function start(e) {
    e.preventDefault()
    localStorage['op_' + kind] = JSON.stringify({ ...o, permanent: false })
    const params = {
      validate: { deep: o.deep, force: !o.skipChecked },
      webp: { quality: o.quality, larger: !o.onlySmaller, reencode: !o.skipWebp, keepInfo: !o.dropInfo, keepNames: !o.rename, permanent: o.permanent },
      cbr: { overwrite: !o.skipExisting, trashSource: o.trashSource, webp: o.webp, keepInfo: o.keepInfo },
      comicinfo: { permanent: o.permanent },
      delete: { pages, keepNames: !o.renumber, permanent: o.permanent },
      rename: naming, volumes: naming,
    }[kind]
    if (await startJob(renaming ? 'rename' : kind, targets.map((f) => f.path), { ...params, cores: o.cores }, night ? 'night' : 'user')) onclose()
  }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !e.target.closest('dialog, .menu')) onclose() }} />

{#snippet check(key, label, hint = '')}
  <label class="check"><input type="checkbox" bind:checked={o[key]} /> <span>{t(label)}{#if hint}<small>{t(hint)}</small>{/if}</span></label>
{/snippet}

<form class="panel col" onsubmit={start} aria-label={t(title)}>
  {#if !phone.current}<div class="row"><h2 class="grow">{t(title)}</h2><button type="button" class="icon plain" onclick={onclose} aria-label={t('close')}><Icon name="x" /></button></div>{/if}
  <p class="muted">{targets.length === 1 ? targets[0].name : count(targets.length, 'archive', 'archives')} · {size(sum(targets))}</p>
  {#if chosen.length && chosen.length < files.length}
    <label class="check"><input type="checkbox" bind:checked={everything} /> {t('applyAll')} ({num(files.filter(fits[kind]).length)})</label>
  {/if}

  {#if kind === 'validate'}
    <fieldset><legend>{t('depth')}</legend>
      {#each [[true, 'deep'], [false, 'quick']] as [v, k] (k)}
        <label class="check"><input type="radio" bind:group={o.deep} value={v} /> <span>{t(k)}<small>{t(k + 'Hint')}</small></span></label>
      {/each}
    </fieldset>
    <fieldset><legend>{t('when')}</legend>
      <label class="check"><input type="radio" bind:group={night} value={false} /> {t('now')}</label>
      <label class="check"><input type="radio" bind:group={night} value={true} /> {t('tonight')}</label>
    </fieldset>
    {@render check('skipChecked', 'skipChecked')}
    <p><strong>{num(toRead.length)}</strong> {t('toCheck')} · <strong>{size(sum(toRead))}</strong> {t('toRead')}</p>
  {:else if kind === 'webp'}
    <label class="field">{t('quality')}: {o.quality}% <input type="range" min="1" max="100" bind:value={o.quality} /></label>
    <button type="button" onclick={tryPage} disabled={!targets.length || test?.busy}><Icon name="eye" /> {t(test?.busy ? 'loading' : 'tryPage')}</button>
    {#if test?.before}
      <div class="test">
        {#each [[t('original'), test.before], [`WebP ${test.q}%`, test.after]] as [name, x] (name)}
          <a href={x.src} target="_blank" rel="noreferrer"><img src={x.src} alt={name} /> <span class="small">{name} · {size(x.size)}</span></a>
        {/each}
      </div>
    {/if}
    {@render check('onlySmaller', 'onlySmaller')}
    {@render check('skipWebp', 'skipWebp')}
    {@render check('dropInfo', 'dropInfo')}
    {@render check('rename', 'renamePages')}
  {:else if kind === 'cbr'}
    <p class="muted small">{t('cbrHint')}</p>
    {@render check('skipExisting', 'skipExisting')}
    {@render check('trashSource', 'trashCbr', 'trashCbrHint')}
    {@render check('webp', 'alsoWebp')}
    {@render check('keepInfo', 'keepInfo')}
  {:else if reading}<p class="muted">{t('loading')}</p>
  {:else if kind === 'comicinfo'}
    <p><strong>{num(targets.length)}</strong> {t('containIt')} · <strong>{num(scope.filter((f) => !cbr(f)).length - targets.length)}</strong> {t('without')}</p>
    {#if !targets.length}<p class="muted">{t('noneHasInfo')}</p>{/if}
    <ul class="list small">{#each targets.slice(0, 100) as f (f.path)}<li>{f.name}</li>{/each}</ul>
  {:else if kind === 'delete'}
    <label class="field">{t('pagesToDelete')} <!-- svelte-ignore a11y_autofocus --><input bind:value={pages} autofocus required spellcheck="false" aria-invalid={pages !== '' && doomed[0]?.[1] === null} /></label>
    <p class="muted small">{t('pagesExample')}</p>
    {#if doomedPages}
      <h3>{t('whatGoes')}: {count(doomedPages, 'page', 'pages')}</h3>
      <div class="list col">
        {#each doomed.slice(0, 20) as [f, list] (f.path)}
          <div class="small">{f.name}: {num(list.length)} {t('of')} {num(f.pages)}</div>
          <div class="thumbs">{#each list.slice(0, 12) as n (n)}<div><Picture src={url('thumb', { path: f.path, n: n - 1, v: f.etag })} ratio="2 / 3" /><span class="small">{n}</span></div>{/each}</div>
        {/each}
      </div>
    {/if}
    {@render check('renumber', 'renumber')}
  {:else if renaming}
    {#if kind === 'volumes'}<p class="muted small">{t('toVolumesText')}</p>{/if}
    <label class="field">{t('seriesName')} <input bind:value={series} required spellcheck="false" /></label>
    {#if kind === 'rename'}{@render check('titles', 'keepTitles', 'keepTitlesHint')}{/if}
    {#if planError}<p class="error" role="alert">{planError}</p>
    {:else if !plan}<p class="muted">{t('loading')}</p>
    {:else}
      <h3>{t('newNames')}: {num(renamed.length)}</h3>
      <ul class="list small names">
        {#each renamed.slice(0, 200) as n (n.path)}<li><span class="muted">{base(n.path)}</span><br />{n.name}</li>{/each}
        {#if renamed.length > 200}<li class="muted">…</li>{/if}
      </ul>
      {#each [['conflict', 'namesConflict'], ['unknown', 'namesUnknown']] as [note, label] (note)}
        {#if noted(note).length}
          <details><summary>{t(label)}: {num(noted(note).length)}</summary>
            <ul class="list small">{#each noted(note).slice(0, 200) as n (n.path)}<li>{base(n.path)}</li>{/each}</ul></details>
        {/if}
      {/each}
      {#if noted('same').length}<p class="muted small">{t('namesSame')}: {num(noted('same').length)}</p>{/if}
    {/if}
  {/if}

  {#if ['webp', 'comicinfo', 'delete'].includes(kind)}
    <fieldset><legend>{t('original')}</legend>
      <label class="check"><input type="radio" bind:group={o.permanent} value={false} /> {t('toTrash')}</label>
      <label class="check"><input type="radio" bind:group={o.permanent} value={true} /> {t('forGood')}</label>
    </fieldset>
  {/if}
  {#if !renaming}<label class="field">{t('coresLabel')}
    <select bind:value={o.cores}><option value={0}>{t('automatic')}</option>{#each [1, 2, 4, 8, 16].filter((n) => n <= cpus) as n (n)}<option value={n}>{n}</option>{/each}</select>
  </label>{/if}
  <p class="muted small">{t('backgroundHint')}</p>
  <div class="row">
    <button class={['grow', o.permanent && kind !== 'validate' && kind !== 'cbr' ? 'danger' : 'primary']} disabled={!ready}>{t({ validate: 'start', webp: 'convert', cbr: 'convert', comicinfo: 'remove', delete: 'delete', rename: 'rename', volumes: 'convert' }[kind])}</button>
    <button type="button" onclick={onclose}>{t('cancel')}</button>
  </div>
</form>

<style>
  .panel { flex: none; position: sticky; top: 61px; width: 350px; max-height: calc(100vh - 61px); overflow: auto; padding: 18px 20px 24px; background: var(--panel); border-left: 1px solid var(--line); gap: 14px; }
  fieldset { margin: 0; padding: 0; border: 0; display: flex; flex-direction: column; gap: 10px; }
  legend { padding: 0 0 8px; color: var(--muted); font-size: 13px; }
  .list { max-height: 260px; overflow: auto; margin: 0; padding: 0; list-style: none; gap: 6px; overflow-wrap: anywhere; }
  .names li { padding: 6px 0; border-top: 1px solid var(--line); }
  .thumbs { display: grid; grid-template-columns: repeat(6, 1fr); gap: 6px; text-align: center; }
  .test { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .test img { width: 100%; display: block; border-radius: 3px; }
  :global(.phone) .panel { position: static; width: auto; max-height: none; padding: 0; border: 0; }
</style>
