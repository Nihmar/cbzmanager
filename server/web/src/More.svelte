<script>
  import { api, attempt, link, live } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { count, size, t } from './i18n.svelte.js'

  // On a phone: what has no place in the menu at the bottom.
  let trash = $state.raw(null)
  $effect(() => { live.changes; attempt(() => api('GET', 'trash')).then((r) => { if (r) trash = r }) })
  let inTrash = $derived(trash ? `${count(trash.groups.length, 'item', 'items')} · ${size(trash.groups.reduce((n, g) => n + g.size, 0))}` : ' ')
</script>

<Header title={t('more')} />

{#snippet row(icon, title, hint)}
  <Icon name={icon} size={22} /> <span class="grow">{t(title)}<small class="muted">{hint}</small></span>
{/snippet}
<ul>
  <li><a href={link('shelf')}>{@render row('lib', 'shelf', t('shelfSub'))}<Icon name="right" /></a></li>
  <li><a href={link('map')}>{@render row('num', 'map', t('mapSub'))}<Icon name="right" /></a></li>
  <li><a href={link('fronts')}>{@render row('img', 'fronts', t('frontsSub'))}<Icon name="right" /></a></li>
  <li><a href={link('folders')}>{@render row('folder', 'folders', t('foldersShort'))}<Icon name="right" /></a></li>
  <li><a href={link('trash')}>{@render row('trash', 'trash', inTrash)}<Icon name="right" /></a></li>
  <li><a href={link('settings')}>{@render row('gear', 'settings', t('settingsShort'))}<Icon name="right" /></a></li>
  <li><button disabled={live.scanning} onclick={() => attempt(() => api('POST', 'scan'))}>{@render row('rev', live.scanning ? 'scanning' : 'rescan', t('rescanHint'))}</button></li>
  <li>{@render row('net', 'readingApps', `${location.origin}/opds`)}</li>
</ul>
{#if live.version}<p class="muted small">{t('version')} {live.version}</p>{/if}

<style>
  ul { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--line); }
  li { border-bottom: 1px solid var(--line); }
  li:last-child, a, button { display: flex; align-items: center; gap: 18px; width: 100%; min-height: 70px !important; padding: 8px 20px; border: 0; border-radius: 0; background: none; color: var(--text); font-size: 16px; font-weight: 500; text-align: left; text-decoration: none; }
  li:last-child { border-bottom: 1px solid var(--line); }
  small { display: block; font-weight: 400; user-select: text; overflow-wrap: anywhere; }
  p { margin-top: auto; padding: 20px; }
</style>
