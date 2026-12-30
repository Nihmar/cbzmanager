<script>
  import { api, attempt, base, go, link, phone, toast } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { num, t } from './i18n.svelte.js'

  let settings = $state.raw(null)
  let place = $state.raw(null)
  let typed = $state('')
  let sending = $state('')
  let input

  async function load() {
    const r = await attempt(() => api('GET', 'settings'))
    if (r) settings = r
  }
  async function browse(path) {
    const r = await attempt(() => api('GET', 'browse', { path }))
    if (r) { place = r; typed = r.path }
  }
  load()
  browse('')

  async function addLibrary() {
    if (await attempt(() => api('POST', 'libraries', {}, { path: place.path }))) go('library')
  }
  async function upload(files) {
    let last
    for (const f of files) {
      sending = f.name
      last = (await attempt(() => api('POST', 'upload', { name: f.name }, f))) ?? last
    }
    sending = ''
    if (last) go('folder', { path: last.dir })
  }
  let known = $derived(settings ? [
    ...(settings.settings.libraries ?? []).map((p) => [p, 'libraryTag', link('library')]),
    ...(settings.settings.recent ?? []).map((p) => [p, '', link('folder', { path: p })]),
  ] : [])
</script>

<Header title={t('folders')} sub={phone.current ? t('foldersShort') : t('foldersHint')}>
  <button onclick={() => input.click()} disabled={!!sending}><Icon name="up" /> {t('upload')}</button>
  {#snippet compact()}{/snippet}
</Header>
<input bind:this={input} type="file" accept=".cbz,.cbr" multiple hidden onchange={() => upload([...input.files])} />

<div class="body two">
  <section class="col">
    <h2>{t('recent')}</h2>
    {#each known as [path, tag, href] (path + tag)}
      <a class="card row" {href}>
        <Icon name="folder" />
        <span class="grow"><strong>{base(path)}</strong><br /><span class="muted small path">{path}</span></span>
        {#if tag}<span class="chip accent">{t(tag)}</span>{/if}
      </a>
    {/each}
    <button class="drop" disabled={!!sending} onclick={() => input.click()}
      ondragover={(e) => e.preventDefault()} ondrop={(e) => { e.preventDefault(); upload([...e.dataTransfer.files]) }}>
      <Icon name="up" />
      <strong>{sending ? `${t('uploading')} ${sending}` : t(phone.current ? 'upload' : 'dropHere')}</strong>
      <span class="muted small">{t('dropHint')}</span>
    </button>
  </section>

  <section class="card col">
    <h2>{t('browseServer')}</h2>
    <form onsubmit={(e) => { e.preventDefault(); browse(typed) }}>
      <label class="field">{t('path')} <input bind:value={typed} spellcheck="false" /></label>
    </form>
    {#if place}
      <div class="list">
        {#if place.path}<button class="plain" onclick={() => browse(place.parent)}><Icon name="up" /> <span class="grow">{t('up')}</span></button>{/if}
        {#each place.dirs as d (d.path)}
          <button class="plain" onclick={() => browse(d.path)}><Icon name="folder" /> <span class="grow">{d.name}</span>
            {#if d.archives}<span class="muted small">{num(d.archives)}</span>{/if}</button>
        {/each}
      </div>
      <div class="row wrap">
        <span class="grow muted small only">{t('onlyAllowed')}</span>
        <button disabled={!place.path} onclick={addLibrary}><Icon name="plus" /> {t('addLibrary')}</button>
        <button class="primary" disabled={!place.path} onclick={() => go('folder', { path: place.path })}>{t('openFolder')}</button>
      </div>
    {/if}
  </section>
</div>

<style>
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(360px, 100%), 1fr)); gap: 24px; align-items: start; }
  a.card { color: var(--text); text-decoration: none; gap: 14px; }
  a.card:hover { border-color: var(--muted); }
  .path { overflow-wrap: anywhere; }
  .accent { color: var(--accent-text); }
  .drop { flex-direction: column; gap: 6px; padding: 28px 16px; background: none; border-style: dashed; white-space: normal; }
  .list { max-height: 55vh; overflow: auto; border-block: 1px solid var(--line); }
  .list button { width: 100%; justify-content: flex-start; text-align: left; border-radius: 0; border-bottom-color: var(--line); white-space: normal; }
  .list .grow { overflow-wrap: anywhere; }
  :global(.phone) .only { flex-basis: 100%; }
  :global(.phone) .list button { padding: 0 4px; }
</style>
