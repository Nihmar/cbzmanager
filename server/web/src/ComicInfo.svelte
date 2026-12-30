<script>
  import { api, app, attempt, base, live, link, phone, startJob } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  import { count, errorText, num, t } from './i18n.svelte.js'
  import { infoJobs, shared } from './metadata.js'

  let path = $derived(app.route.path)
  let dir = $derived(path.slice(0, Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'))))
  let data = $state.raw(null)
  let siblings = $state.raw([])
  let error = $state('')
  let v = $state({})
  let everywhere = $state(false)
  let showXml = $state(false)
  let menu = $state(null)
  let permanent = $state(false)
  let etag = ''

  async function load(p) {
    try {
      const f = await api('GET', 'folder', { path: dir })
      const me = f.files.find((x) => x.path === p)
      if (data?.path === p && me?.etag === etag) return // nothing new: keep what is being typed
      const d = await api('GET', 'comicinfo', { path: p })
      if (p !== path) return
      etag = me?.etag
      siblings = f.files.filter((x) => !/\.cbr$/i.test(x.name))
      data = { ...d, path: p }
      v = { ...Object.fromEntries(d.names.map((n) => [n, ''])), ...d.fields }
      error = ''
    } catch (e) { error = e.message }
  }
  $effect(() => { live.changes; load(path) })

  // What differs from the file is what gets written, here or everywhere.
  let changes = $derived(data ? Object.fromEntries(data.names.filter((n) => String(v[n] ?? '').trim() !== (data.fields[n] ?? '')).map((n) => [n, String(v[n] ?? '').trim()])) : {})
  let me = $derived(siblings.find((f) => f.path === path))
  let group = $derived(siblings.filter((f) => f.kind === me?.kind))

  const groups = [
    ['general', ['Series', 'Number', 'Title', 'Volume', 'Count', 'PageCount', 'AlternateSeries', 'AlternateNumber', 'AlternateCount', 'Format']],
    ['story', ['Summary', 'Notes', 'Genre', 'Tags', 'StoryArc', 'StoryArcNumber', 'SeriesGroup', 'Characters', 'Teams', 'Locations']],
    ['authors', ['Writer', 'Penciller', 'Inker', 'Colorist', 'Letterer', 'CoverArtist', 'Editor']],
    ['publication', ['Publisher', 'Imprint', 'Year', 'Month', 'Day', 'Web', 'LanguageISO', 'Manga', 'BlackAndWhite', 'AgeRating', 'ScanInformation', 'CommunityRating']],
  ]
  const choices = {
    Manga: ['', 'Unknown', 'No', 'Yes', 'YesAndRightToLeft'], BlackAndWhite: ['', 'Unknown', 'No', 'Yes'],
    AgeRating: ['', 'Unknown', 'Adults Only 18+', 'Early Childhood', 'Everyone', 'Everyone 10+', 'G', 'Kids to Adults', 'M', 'MA15+', 'Mature 17+', 'PG', 'R18+', 'Rating Pending', 'Teen', 'X18+'],
  }
  const numbers = ['Volume', 'Count', 'PageCount', 'AlternateCount', 'Year', 'Month', 'Day']
  const fill = (from) => { for (const [k, x] of Object.entries(from)) v[k] = x }

  async function save(e) {
    e.preventDefault()
    for (const { paths, fields, force } of infoJobs(path, changes, everywhere ? group.map((f) => f.path) : [], data.bad)) {
      if (!(await startJob('metadata', paths, { fields, force, permanent }))) return
    }
  }
  const remove = () => startJob('comicinfo', [path], { permanent })
</script>

<Header title="ComicInfo.xml" sub="{base(path)}{data ? ` · ${count(data.pages, 'page', 'pages')}${data.exists ? '' : ' · ' + t('noInfoYet')}` : ''}"
  crumbs={[[base(dir), link('folder', { path: dir })], [base(path), link('archive', { path })]]}>
  {#if data?.xml}<button aria-pressed={showXml} onclick={() => (showXml = !showXml)}>{t(showXml ? 'showFields' : 'showXml')}</button>{/if}
  {#if data?.exists && !data.readonly}<button class="danger" onclick={remove}>{t('remove')}</button>{/if}
  {#snippet compact()}{#if data?.exists}<button class="icon plain" aria-label={t('more')} onclick={() => (menu = { title: 'ComicInfo.xml', items: [
    { label: showXml ? 'showFields' : 'showXml', icon: 'file', run: () => (showXml = !showXml) },
    ...(data.readonly ? [] : [{ label: 'remove', icon: 'trash', danger: true, run: remove }]),
  ] })}><Icon name="more" size={22} width={3} /></button>{/if}{/snippet}
</Header>

{#if error}<p class="body error" role="alert">{error}</p>
{:else if !data}<p class="body muted">{t('loading')}</p>
{:else if showXml}<pre class="body">{data.xml}</pre>
{:else}
  <form class="split" onsubmit={save}>
    <div class="body grow groups">
      {#if data.bad}<p class="error">{errorText('badxml')}. {t('badInfoHint')}</p>{/if}
      {#each groups as [g, names] (g)}
        <fieldset disabled={data.readonly}><legend>{t('g_' + g)}</legend>
          {#each names as n (n)}
            <label class={['field', { wide: ['Summary', 'Notes'].includes(n), changed: n in changes }]}>{t('f_' + n)}
              {#if choices[n]}
                <select bind:value={v[n]}>{#each choices[n].includes(v[n]) ? choices[n] : [v[n], ...choices[n]] as x (x)}<option value={x}>{x === '' ? t('notStated') : t('v_' + x) === 'v_' + x ? x : t('v_' + x)}</option>{/each}</select>
              {:else if ['Summary', 'Notes'].includes(n)}<textarea rows="3" bind:value={v[n]}></textarea>
              {:else if numbers.includes(n)}<input inputmode="numeric" pattern="\d*" bind:value={v[n]} />
              {:else}<input bind:value={v[n]} />{/if}
            </label>
          {/each}
        </fieldset>
      {/each}
    </div>
    {#if !data.readonly}
      <aside class="panel col">
        <h2>{t('applyTo')}</h2>
        <label class="check"><input type="radio" bind:group={everywhere} value={false} /> {t('onlyThis')}</label>
        <label class="check"><input type="radio" bind:group={everywhere} value={true} /> <span>{t(me?.kind === 'volume' ? 'allVolumes' : 'allChapters')} ({num(group.length)})<small>{t('ownFields')}</small></span></label>
        <h2>{t('fillIn')}</h2>
        <button type="button" onclick={() => fill(data.guess)}>{t('fromFileName')}</button>
        <button type="button" disabled={!data.previous} title={data.previousName} onclick={() => fill(shared(data.previous))}>{t('fromPrevious')}</button>
        <label class="check"><input type="checkbox" bind:checked={() => !permanent, (x) => (permanent = !x)} /> {t('keepOriginal')}</label>
        <button class={['primary', { fixed: phone.current }]} disabled={!Object.keys(changes).length}><Icon name="check" /> {t('save')}{Object.keys(changes).length ? ` (${num(Object.keys(changes).length)})` : ''}</button>
      </aside>
    {/if}
  </form>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .split { display: flex; align-items: flex-start; }
  .groups { display: flex; flex-direction: column; gap: 24px; }
  fieldset { margin: 0; padding: 0; border: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 12px; }
  legend { padding: 0 0 10px; font-weight: 700; }
  .wide { grid-column: 1 / -1; }
  .changed > :global(*) { border-color: var(--accent); }
  pre { margin: 0; overflow: auto; font-size: 13px; }
  .panel { flex: none; position: sticky; top: 0; width: 300px; padding: 18px 20px 24px; background: var(--panel); border-left: 1px solid var(--line); }
  :global(.phone) .split { flex-direction: column; }
  :global(.phone) .split > * { width: 100%; }
  :global(.phone) fieldset { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  :global(.phone) .panel { position: static; padding: 16px; border: 0; }
  .fixed { position: sticky; bottom: calc(var(--foot) + 10px); }
</style>
