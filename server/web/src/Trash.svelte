<script>
  import { api, ask, attempt, base, link, live, phone, toast } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, num, size, t, when } from './i18n.svelte.js'
  import Menu from './Menu.svelte'

  let data = $state.raw(null)
  let backups = $state.raw([])
  let menu = $state(null)
  let open = $state.raw(null) // { batch, files }
  async function load() {
    const [r, h] = await Promise.all([attempt(() => api('GET', 'trash')), attempt(() => api('GET', 'health'))])
    if (r) data = r
    if (h) backups = h.issues.backup
  }
  $effect(() => { live.changes; load() })

  let total = $derived((data?.groups ?? []).reduce((n, g) => n + g.size, 0))
  const daysLeft = (g) => Math.max(0, Math.ceil(data.days - (Date.now() / 1000 - g.time) / 86400))

  async function restore(which, name) {
    const r = await attempt(() => api('POST', 'trash/restore', which))
    if (r) toast(`${t('restored')}: ${name ?? count(r.files, 'file', 'files')}`)
    open = null
    load()
  }
  async function purge(which, title) {
    if (!(await ask({ title, text: t('cannotUndo'), ok: 'deleteForGood', danger: true }))) return
    await attempt(() => api('DELETE', 'trash', which))
    open = null
    load()
  }
  async function toggle(g) {
    if (open?.batch === g.batch) return (open = null)
    const files = await attempt(() => api('GET', 'trash', { batch: g.batch }))
    if (files) open = { batch: g.batch, files }
  }
  async function moveBackups() {
    const n = backups.count
    if (!(await ask({ title: 'moveToTrashAsk', text: `${count(n, 'file', 'files')} _OLD.cbz. ${t('recoverable')}`, ok: 'moveToTrash' }))) return
    // The list comes in parts: go on while it shrinks.
    for (let last = Infinity; backups.count && backups.count < last; ) {
      last = backups.count
      if (!(await attempt(() => api('POST', 'trash', {}, { paths: backups.rows.map((r) => r.path) }), t('moved')))) break
      await load()
    }
  }
</script>

<Header title={t('trash')} sub={data && `${phone.current ? '' : t('trashHint') + ' · '}${size(total)} ${t('occupied')}${data.limitGB ? ` ${t('of')} ${data.limitGB} GB` : ''}`}>
  <a class="button" href={link('settings')}><Icon name="gear" /> {t('settings')}</a>
  <button class="danger" disabled={!data?.groups.length} onclick={() => purge({ all: 1 }, 'emptyTrashAsk')}>{t('emptyTrash')}</button>
  {#snippet compact()}<button class="icon plain" aria-label={t('more')} onclick={() => (menu = { title: t('trash'), items: [
    { label: 'emptyTrash', icon: 'trash', danger: true, disabled: !data?.groups.length, run: () => purge({ all: 1 }, 'emptyTrashAsk') }] })}><Icon name="more" size={22} width={3} /></button>{/snippet}
</Header>

{#if data}
  <div class="body col">
    {#if backups.count}
      <div class="card row wrap"><span class="grow">{num(backups.count)} {t('oldBackups')}</span><button onclick={moveBackups}>{t('moveHere')}</button></div>
    {/if}
    {#if data.groups.length}
      <div class="scroll"><table class="cards">
        <thead><tr><th>{t('content')}</th><th>{t('reason')}</th><th>{t('whenHead')}</th><th class="num">{t('weight')}</th><th>{t('left')}</th><th>{t('action')}</th></tr></thead>
        <tbody>
          {#each data.groups as g (g.batch)}
            <tr>
              <td class="name">
                {#if g.files > 1}<button class="plain more" aria-expanded={open?.batch === g.batch} onclick={() => toggle(g)}><Icon name={open?.batch === g.batch ? 'up' : 'down'} /> <span><strong>{base(g.path)}</strong>, {count(g.files, 'archive', 'archives')}</span></button>
                {:else}<strong>{base(g.path)}</strong>{/if}
                {#if phone.current}<div class="muted small">{t('job_' + g.reason)} · {size(g.size)}<br />{when(g.time)}{#if data.days}{' '}· {t('left')} {count(daysLeft(g), 'day', 'days')}{/if}</div>{/if}
              </td>
              <td class="desk">{t('job_' + g.reason)}</td>
              <td class="muted desk">{when(g.time)}</td>
              <td class="num desk">{size(g.size)}</td>
              <td class="muted desk">{data.days ? count(daysLeft(g), 'day', 'days') : t('forever')}</td>
              <td><div class="row">
                <button onclick={() => restore({ batch: g.batch }, g.reason === 'folder' ? base(g.path) : undefined)}>{t('restore')}</button>
                <button class="icon plain" onclick={() => purge({ batch: g.batch }, 'deleteForGood')} aria-label={t('deleteForGood')} title={t('deleteForGood')}><Icon name="x" /></button>
              </div></td>
            </tr>
            {#if open?.batch === g.batch}
              {#each open.files as f (f.id)}
                <tr class="sub"><td colspan="5" class="name">{base(f.path)}</td><td><button onclick={() => restore({ id: f.id })}>{t('restore')}</button></td></tr>
              {/each}
            {/if}
          {/each}
        </tbody>
      </table></div>
    {:else}<p class="muted">{t('trashEmpty')}</p>{/if}
  </div>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .scroll { overflow-x: auto; }
  .name { overflow-wrap: anywhere; min-width: 200px; }
  .more { padding: 0; white-space: normal; text-align: left; }
  .sub td:first-child { padding-left: 38px; }
  /* What it is at the left, one under the other, and what to do at the right. */
  :global(.phone) tr { display: grid !important; grid-template-columns: minmax(0, 1fr) auto; column-gap: 12px; }
  :global(.phone) td.name { min-width: 0; }
  :global(.phone) .more { min-height: 32px; }
  :global(.phone) td:last-child { align-self: center; }
  :global(.phone) .sub { margin-left: 16px; }
  :global(.phone) .sub td:first-child { padding-left: 0; font-size: 14px; }
</style>
