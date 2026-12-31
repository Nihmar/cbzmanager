<script>
  import { api, app, base, link, live, phone, url } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'
  import Row from './Row.svelte'
  import Sheet from './Sheet.svelte'
  import { missing, stand, thick } from './shelf.js'

  let path = $derived(app.route.path ?? '') // one series, or all of them
  let list = $state.raw(null)
  let error = $state('')
  let query = $state('')
  let chosen = $state.raw(null) // { s, b }
  $effect(() => {
    live.changes
    const p = path
    api('GET', 'shelf', { path: p }).then((r) => {
      if (p !== path) return
      list = r.map((s) => ({ ...s, books: stand(s.volumes), text: fold(s.name) })).map((s) => ({ ...s, missing: missing(s.books) }))
      error = ''
      const s = list.find((x) => x.path === chosen?.s.path) // as it is now
      chosen = s ? { s, b: s.books.find((b) => keyOf(b) === keyOf(chosen.b)) ?? s.books[0] } : phone.current || !list.length ? null : { s: list[0], b: list[0].books[0] }
    }, (e) => (error = e.message))
  })
  const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
  const keyOf = (b) => b.path ?? 'no' + b.from
  let only = $state(false) // those with something missing
  let shown = $derived((list ?? []).filter((s) => s.text.includes(fold(query.trim())) && (!only || s.missing.length)))
  const cover = (s, b) => url('thumb', { path: b.path, n: -1, v: b.etag + (s.ltr ? 'l' : '') })
  const vol = (n) => 'V' + String(n).padStart(3, '0')
  const title = (b) => (b.from === undefined ? vol(b.number) : b.from === b.to ? vol(b.from) : `${vol(b.from)}-${vol(b.to)}`)
  const long = (s) => s.books.reduce((n, b) => n + thick(b) + 2, 0) + 16
</script>

{#snippet about()}
  {@const { s, b } = chosen}
  {#if b.path}<div class="cover"><Picture src={cover(s, b)} /></div>
  {:else}<div class="cover hole big"><Icon name="warn" size={34} /> <strong>{t('missingBook')}</strong></div>{/if}
  <div><h2>{s.name} {title(b)}</h2>
    <p class="muted">{b.path ? (b.pages ? count(b.pages, 'page', 'pages') : '') : t('missingHint')}</p></div>
  <div class="row wrap">
    {#if b.path}
      <a class="button primary" href={link('read', { path: b.path })}><Icon name="play" /> {t('read')}</a>
      <a class="button" href={link('archive', { path: b.path })}><Icon name="edit" /> {t('seePages')}</a>
      <a class="button" href={link('covers', { path: s.path })}><Icon name="img" /> {t('covers')}</a>
    {/if}
    <a class="button" href={link('folder', { path: s.path })}><Icon name="folder" /> {t('openSeries')}</a>
  </div>
{/snippet}

<Header title={path ? `${t('shelf')} · ${base(path)}` : t('shelf')} sub={phone.current ? '' : t('shelfSub')}
  crumbs={[[t('library'), link('library')], ...(path ? [[base(path), link('folder', { path })]] : [])]}>
  {#if !path && !phone.current}<input type="search" bind:value={query} placeholder={t('search')} aria-label={t('search')} />{/if}
</Header>

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !list}<p class="body muted">{t('loading')}</p>
{:else if !list.length}<p class="body muted">{t('noVolumes')}</p>
{:else}
  <div class="split">
    <div class="body grow">
      {#if !path}
        {#if phone.current}<input class="find" type="search" bind:value={query} placeholder={t('search')} aria-label={t('search')} />{/if}
        <div class="which"><div class="chips row">
          <button class="filter" aria-pressed={!only} onclick={() => (only = false)}>{t('all')} {num(list.length)}</button>
          <button class="filter" aria-pressed={only} onclick={() => (only = true)}>{t('withHoles')} {num(list.filter((s) => s.missing.length).length)}</button>
        </div></div>
      {/if}
      <ul>
        {#each shown as s (s.path)}
          <Row style="width: {long(s)}px">
            <h2><a href={link('folder', { path: s.path })}>{s.name}</a></h2>
            <p class={['small', s.missing.length ? 'warn' : 'muted']}>{count(s.volumes.length, 'volume', 'volumes')}{s.missing.length ? ` · ${t('missingLabel')} ${s.missing.join(', ')}` : ''}</p>
            <div class="books">
              {#each s.books as b (keyOf(b))}
                {@const on = chosen && keyOf(chosen.b) === keyOf(b) && chosen.s.path === s.path}
                <button type="button" class={['book', { hole: !b.path, on }]} style:width="{thick(b)}px" aria-pressed={on}
                  title="{s.name} {title(b)}{b.path ? '' : `: ${t('missingBook')}`}" onclick={() => (chosen = { s, b })} ondblclick={() => b.path && (location.hash = link('read', { path: b.path }))}>
                  {#if b.path}<img src={cover(s, b)} alt="" loading="lazy" draggable="false" />{/if}
                  <span>{b.path ? b.number : b.from === b.to ? b.from : `${b.from}–${b.to}`}</span>
                </button>
              {/each}
            </div>
          </Row>
        {:else}<li class="muted">{t('nothing')}</li>{/each}
      </ul>
    </div>
    {#if chosen && !phone.current}<aside><div class="col stay">{@render about()}</div></aside>{/if}
  </div>
  {#if chosen && phone.current}<Sheet title={chosen.s.name} onclose={() => (chosen = null)}><div class="col">{@render about()}</div></Sheet>{/if}
{/if}

<style>
  .split { display: flex; align-items: flex-start; }
  .which { display: flex; gap: 8px; margin-bottom: 18px; }
  .find { width: 100%; margin-bottom: 10px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 26px 32px; --tall: 270px; }
  ul > :global(li) { max-width: 100%; }
  h2 a { color: var(--text); text-decoration: none; }
  h2 a:hover { text-decoration: underline; }
  li > .small { margin-bottom: 4px; }
  .books { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 26px 2px; padding: 16px 6px 12px;
    background: repeating-linear-gradient(to bottom, transparent 0 216px, #6b543c 216px 218px, #4a3a2a 218px 226px, transparent 226px 226px); }
  .book { position: relative; flex: none; height: 200px; min-height: 0; padding: 0; border: 0; border-radius: 2px; overflow: hidden; background: var(--raised); }
  .book img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .book::after { content: ''; position: absolute; inset: 0; box-shadow: inset 3px 0 4px -2px rgb(255 255 255 / 0.35), inset -4px 0 5px -2px rgb(0 0 0 / 0.6); }
  .book span { position: absolute; inset: auto 0 8px; padding: 2px 0; background: rgb(17 19 22 / 0.86); color: #fff; font-size: 12px; font-weight: 700; line-height: 1.2; }
  .book.on { transform: translateY(-12px); outline: 3px solid var(--accent); outline-offset: 1px; z-index: 1; }
  .hole { border: 2px dashed var(--error); background: none; color: var(--error); }
  .hole::after { display: none; }
  .book.hole span { background: none; color: var(--error); font-size: 11px; }
  aside { flex: none; align-self: stretch; min-height: calc(100vh - 95px); width: 300px; padding: 20px; background: var(--panel); border-left: 1px solid var(--line); }
  .stay { position: sticky; top: 20px; }
  .cover { width: 100%; max-width: 230px; margin: 0 auto; }
  .big { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; aspect-ratio: 300 / 440; border-radius: 4px; }
  :global(.phone) .cover { max-width: 150px; }
  :global(.phone) .book { border-radius: 2px; }
</style>
