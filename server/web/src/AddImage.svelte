<script>
  import { onDestroy } from 'svelte'
  import { api, attempt, base, phone, url } from './app.svelte.js'
  import { onBack } from './back.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'

  // onadd may take its time; hint says what it does with the file.
  let { path, current, hint = t('applyHint'), onadd, onclose } = $props()

  const sources = { mangadex: 'MangaDex', anilist: 'AniList', all: '', openverse: 'Openverse', wikimedia: 'Wikimedia Commons', openlibrary: 'Open Library', artic: 'Art Institute of Chicago', met: 'Metropolitan Museum', cleveland: 'Cleveland Museum of Art', wellcome: 'Wellcome Collection', nasa: 'NASA Images' }
  // svelte-ignore state_referenced_locally
  let q = $state(base(path).replace(/\.[^.]*$/, '').replace(/( V\d+| - [^-]*)$/, ''))
  let source = $state(localStorage.imageSource ?? 'mangadex')
  let found = $state.raw(null)
  let picked = $state.raw(null)
  let busy = $state(false)
  let error = $state('')
  let replace = $state(false)
  $effect(() => (phone.current ? onBack(onclose) : undefined))

  const show = (address) => url('images/show', { url: address, v: 1 })
  async function search(e) {
    e.preventDefault()
    localStorage.imageSource = source
    picked = null
    error = ''
    if (/^https?:\/\//.test(q.trim())) {
      found = [{ source: '', title: q.trim(), url: q.trim(), thumb: q.trim(), page: q.trim(), license: '' }]
      picked = found[0]
      return
    }
    busy = true
    found = null
    try { found = await api('GET', 'images', { source, q }) } catch (e) { error = e.message }
    busy = false
  }
  let closed = false
  onDestroy(() => (closed = true))
  async function add() {
    busy = true
    const pic = await attempt(() => api('POST', 'edit/fetch', { path }, { url: picked.url }))
    if (pic && !closed) await onadd(pic, replace)
    busy = false
  }
  const license = (l) => (['publisher', 'publicdomain', 'copyright', ''].includes(l) ? t('license_' + (l || 'none')) : l)
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape') onclose() }} />

<Header title={t('addCover')} sub="{t('becomesFirst')} {base(path)}">
  <button onclick={onclose}>{t('cancel')}</button>
</Header>

<div class="split">
  <div class="body grow col">
    <form class="row wrap" onsubmit={search}>
      <label class="field grow">{t('searchOrPaste')} <!-- svelte-ignore a11y_autofocus --><input type="search" bind:value={q} autofocus required /></label>
      <label class="field">{t('source')} <select bind:value={source}>{#each Object.entries(sources) as [k, name] (k)}<option value={k}>{name || t('allSources')}</option>{/each}</select></label>
      <button class="primary" disabled={busy}><Icon name="search" /> {t('searchButton')}</button>
    </form>
    <p class="muted small">{t('searchPrivacy')}</p>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if busy && !found}<p class="muted">{t('searching')}</p>{/if}
    {#if found}
      <p class="muted small">{num(found.length)} {t('results')}</p>
      <ul>
        {#each found as f (f.url)}
          <li><button class="plain" aria-pressed={picked === f} onclick={() => (picked = f)}>
            <Picture src={show(f.thumb)} ratio="2 / 3" fit="contain" alt={f.title} />
            <span class="small name">{f.title}</span><span class="muted small">{sources[f.source] ?? ''}</span>
          </button></li>
        {/each}
      </ul>
    {/if}
  </div>
  <aside class="panel col">
    {#if picked}
      <Picture src={show(picked.thumb)} ratio="2 / 3" fit="contain" alt={picked.title} />
      <strong class="name">{picked.title}</strong>
      <p class="small"><span class="muted">{t('license')}:</span> {license(picked.license)}</p>
      {#if picked.page}<a class="small name" href={picked.page} target="_blank" rel="noreferrer">{t('openSource')}</a>{/if}
    {:else if current}
      <h3>{t('firstNow')}</h3>
      <Picture src={current} ratio="2 / 3" fit="contain" />
    {/if}
    <label class="check"><input type="checkbox" bind:checked={replace} /> {t('replaceFirst')}</label>
    <button class="primary desk" disabled={!picked || busy} onclick={add}>{t(busy && picked ? 'working' : replace ? 'replaceIt' : 'addFront')}</button>
    <p class="muted small">{hint}</p>
  </aside>
</div>
{#if phone.current}
  <div class="actions">
    <button class="primary grow" disabled={!picked || busy} onclick={add}>{t(busy && picked ? 'working' : replace ? 'replaceIt' : 'addFront')}</button>
  </div>
{/if}

<style>
  .split { flex: 1; display: flex; align-items: stretch; }
  form { align-items: flex-end; }
  form .grow { flex-basis: 260px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(130px, 1fr)); gap: 16px; }
  li button { display: block; width: 100%; padding: 4px; text-align: left; white-space: normal; border: 0; }
  li button[aria-pressed='true'] { outline: 3px solid var(--accent); }
  .name { display: block; overflow-wrap: anywhere; }
  .panel { flex: none; width: 300px; padding: 18px 20px 24px; background: var(--panel); border-left: 1px solid var(--line); }
  :global(.phone) .split { flex-direction: column; }
  :global(.phone) .panel { width: 100%; padding: 16px; border: 0; }
  :global(.phone) .panel > :global(.picture) { max-width: 160px; }
  :global(.phone) ul { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 12px 8px; }
</style>
