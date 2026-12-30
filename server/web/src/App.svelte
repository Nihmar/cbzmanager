<script>
  import { app, follow, link, live, phone } from './app.svelte.js'
  import Archive from './Archive.svelte'
  import Ask from './Ask.svelte'
  import ComicInfo from './ComicInfo.svelte'
  import Folder from './Folder.svelte'
  import Folders from './Folders.svelte'
  import Health from './Health.svelte'
  import Icon from './Icon.svelte'
  import { i18n, num, t } from './i18n.svelte.js'
  import Job from './Job.svelte'
  import Jobs from './Jobs.svelte'
  import Library from './Library.svelte'
  import Login from './Login.svelte'
  import Reader from './Reader.svelte'
  import Settings from './Settings.svelte'
  import Merge from './Merge.svelte'
  import MergeAll from './MergeAll.svelte'
  import More from './More.svelte'
  import { applyTheme } from './theme.js'
  import Trash from './Trash.svelte'

  const pages = { library: Library, folder: Folder, archive: Archive, comicinfo: ComicInfo, folders: Folders, jobs: Jobs, job: Job, merge: Merge, mergeall: MergeAll, health: Health, trash: Trash, settings: Settings, more: More }
  const all = [['library', 'lib'], ['folders', 'folder'], ['jobs', 'job'], ['health', 'heart'], ['trash', 'trash'], ['settings', 'gear']]
  // A thumb reaches four of them, the others are behind the last one.
  let nav = $derived(phone.current ? [...all.filter(([n]) => ['library', 'jobs', 'health'].includes(n)), ['more', 'menu']] : all)
  const counts = $derived({ jobs: live.active.filter((j) => j.state !== 'paused').length, health: live.bad })

  let Page = $derived(pages[app.route.name] ?? Library)
  let section = $derived(app.route.from ?? (all.some(([n]) => n === app.route.name) ? app.route.name : ({ job: 'jobs', mergeall: 'health', more: 'more' })[app.route.name] ?? 'library'))
  let active = $derived(nav.some(([n]) => n === section) ? section : 'more')

  $effect(() => {
    document.documentElement.lang = i18n.lang
    localStorage.lang = i18n.lang
  })
  $effect.pre(() => { document.documentElement.classList.toggle('phone', phone.current) })
  applyTheme()
  let j = $derived(live.active.find((a) => a.state === 'running' && !a.waiting)) // shown at the foot of the menu
  $effect(() => { if (!app.login) follow() })
</script>

{#if app.offline}<p class="offline error" role="alert">{t('offline')}</p>{/if}
{#key app.toast}
  <!-- A popover, to be seen above an open dialog too. -->
  {#if app.toast}<p class={['toast', { error: app.toast.error }]} role={app.toast.error ? 'alert' : 'status'} popover="manual" {@attach (el) => el.showPopover?.()}>{app.toast.text}</p>{/if}
{/key}

{#if app.question}<Ask />{/if}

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
          <span class="sign"><Icon name={icon} size={phone.current ? 22 : 19} /></span> <span class="grow label">{t(name)}</span>
          {#if counts[name]}<span class={['count', name]} title={name === 'jobs' ? `${num(counts[name])} ${t('underway')}` : undefined}>{num(counts[name])}</span>{/if}
        </a>
      {/each}
      {#if j}
        <a class="job" href={link('jobs')}>
          <span class="small">{t('job_' + j.kind)} · {j.label}</span>
          <progress max={j.counts.total} value={j.counts.ok + j.counts.skipped + j.counts.errors}></progress>
        </a>
      {/if}
      {#if live.version}<p class="version muted small">{t('version')} {live.version}</p>{/if}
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
  .count { padding: 0 7px; border-radius: 10px; background: var(--raised); color: var(--text); font-size: 12px; }
  .count.jobs { background: var(--accent); color: var(--on-accent); font-weight: 700; }
  nav a[aria-current] .count.jobs { background: var(--on-accent); color: var(--accent); }
  .count.health { background: var(--error); color: var(--on-error); }
  nav .job { margin-top: auto; flex-direction: column; align-items: stretch; gap: 6px; padding: 10px 12px; background: var(--raised); }
  .job span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .version { margin: auto 0 0; padding: 6px 12px 0; }
  .job + .version { margin-top: 0; }
  progress { width: 100%; height: 6px; }
  main { min-width: 0; display: flex; flex-direction: column; }
  .offline { padding: 10px 24px; background: var(--raised); }
  .toast {
    position: fixed; z-index: 30; inset: auto auto calc(24px + var(--foot)) 50%; transform: translateX(-50%); width: max-content; max-width: min(90vw, 560px); margin: 0;
    padding: 12px 18px; background: var(--raised); color: var(--text); border: 1px solid var(--line); border-radius: 6px; box-shadow: 0 8px 30px rgb(0 0 0 / 0.4);
  }
  .toast.error { color: var(--error); }
  :global(.phone) .shell { display: block; min-height: 100dvh; }
  :global(.phone) main { min-height: 100dvh; padding-bottom: var(--foot); }
  :global(.phone) .shell > nav {
    position: fixed; inset: auto 0 0; z-index: 10; height: var(--foot); flex-direction: row; justify-content: space-around; gap: 0;
    padding: 6px 4px env(safe-area-inset-bottom); border-right: 0; border-top: 1px solid var(--line);
  }
  :global(.phone:has(.actions)) .shell > nav { visibility: hidden; }
  :global(.phone) nav a { position: relative; flex: 1; flex-direction: column; justify-content: center; gap: 3px; min-height: 0; padding: 0; font-size: 12px; background: none; color: var(--muted); }
  :global(.phone) nav a[aria-current] { color: var(--text); }
  :global(.phone) .sign { padding: 4px 18px; border-radius: 16px; }
  :global(.phone) nav a[aria-current] .sign { background: var(--accent); color: var(--on-accent); }
  :global(.phone) .label { flex: none; }
  :global(.phone) .count { position: absolute; top: 0; left: calc(50% + 8px); font-weight: 700; }
  :global(.phone) nav a[aria-current] .count.jobs { box-shadow: 0 0 0 1px var(--accent); }
  :global(.phone) nav :is(.brand, .job, .version), :global(.phone) .version { display: none; }
</style>
