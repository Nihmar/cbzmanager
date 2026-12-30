<script>
  import { app, link } from './app.svelte.js'
  import Folder from './Folder.svelte'
  import Folders from './Folders.svelte'
  import Icon from './Icon.svelte'
  import { i18n, t } from './i18n.svelte.js'
  import Library from './Library.svelte'
  import Login from './Login.svelte'
  import Reader from './Reader.svelte'
  import Settings from './Settings.svelte'
  import { applyTheme } from './theme.js'

  const pages = { library: Library, folder: Folder, folders: Folders, settings: Settings }
  const nav = [['library', 'lib'], ['folders', 'folder'], ['settings', 'gear']]

  let Page = $derived(pages[app.route.name] ?? Library)
  let active = $derived(app.route.from ?? (nav.some(([n]) => n === app.route.name) ? app.route.name : 'library'))

  $effect(() => {
    document.documentElement.lang = i18n.lang
    localStorage.lang = i18n.lang
  })
  applyTheme()
</script>

{#if app.offline}<p class="offline error" role="alert">{t('offline')}</p>{/if}
{#if app.toast}<p class={['toast', { error: app.toast.error }]} role={app.toast.error ? 'alert' : 'status'}>{app.toast.text}</p>{/if}

{#if app.login}
  <Login />
{:else if app.route.name === 'read'}
  <Reader />
{:else}
  <div class="shell">
    <nav aria-label="cbzmanager">
      <a class="brand" href={link('library')}><img src="/icon.svg" alt="" width="30" height="30" /> cbzmanager</a>
      {#each nav as [name, icon] (name)}
        <a href={link(name)} aria-current={active === name ? 'page' : undefined} title={t(name)}>
          <Icon name={icon} size={19} /> <span class="grow label">{t(name)}</span>
        </a>
      {/each}
    </nav>
    <main><Page /></main>
  </div>
{/if}

<style>
  .shell { display: grid; grid-template-columns: 200px minmax(0, 1fr); min-height: 100vh; }
  .shell > nav {
    position: sticky; top: 0; height: 100vh; padding: 16px 12px; display: flex; flex-direction: column; gap: 4px;
    background: var(--panel); border-right: 1px solid var(--line);
  }
  nav a {
    display: flex; align-items: center; gap: 11px; min-height: 42px; padding: 0 12px; border-radius: 6px;
    color: var(--text); font-weight: 500; text-decoration: none;
  }
  nav a:hover { background: var(--raised); }
  nav a[aria-current] { background: var(--accent); color: var(--on-accent); font-weight: 700; }
  nav .brand { gap: 10px; padding: 2px 8px 16px; font-size: 16px; font-weight: 700; background: none; }
  main { min-width: 0; display: flex; flex-direction: column; }
  .offline { padding: 10px 24px; background: var(--raised); }
  .toast {
    position: fixed; z-index: 30; left: 50%; bottom: 24px; transform: translateX(-50%); max-width: min(90vw, 560px);
    padding: 12px 18px; background: var(--raised); border: 1px solid var(--line); border-radius: 6px; box-shadow: 0 8px 30px rgb(0 0 0 / 0.4);
  }
  @media (max-width: 720px) {
    .shell { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto 1fr; }
    .shell > nav { z-index: 10; height: auto; flex-direction: row; align-items: center; padding: 8px 12px; overflow-x: auto; border-right: 0; border-bottom: 1px solid var(--line); }
    nav .brand { padding: 0 6px; font-size: 0; gap: 0; }
    .label { display: none; }
  }
</style>
