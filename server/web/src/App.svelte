<script>
  import { i18n, t } from './i18n.svelte.js'
  import Library from './Library.svelte'
  import Login from './Login.svelte'

  let data = $state.raw(null)
  let login = $state(false)
  let offline = $state(false)
  let timer

  async function load() {
    clearTimeout(timer)
    try {
      const r = await fetch('/api/library')
      login = r.status === 401
      if (r.ok) data = await r.json()
      offline = !r.ok && !login
    } catch {
      offline = true
    }
    // ponytail: polling; server push arrives with the job queue
    if (offline || (!login && data?.scanning)) timer = setTimeout(load, offline ? 5000 : 1000)
  }

  async function rescan() {
    await fetch('/api/scan', { method: 'POST' }).catch(() => {})
    load()
  }

  async function logout() {
    await fetch('/api/logout', { method: 'POST' }).catch(() => {})
    data = null
    load()
  }

  $effect(() => {
    document.documentElement.lang = i18n.lang
    localStorage.lang = i18n.lang
  })
  load()
</script>

{#if offline}<p class="offline error" role="alert">{t('offline')}</p>{/if}

{#if login}
  <Login ondone={load} />
{:else if data}
  <div class="shell">
    <nav aria-label="cbzmanager">
      <div class="brand"><img src="/icon.svg" alt="" width="30" height="30" /> cbzmanager</div>
      <a href="/" aria-current="page">{t('library')}</a>
      <div class="foot">
        <select bind:value={i18n.lang} aria-label={t('language')}>
          <option value="it">Italiano</option>
          <option value="en">English</option>
        </select>
        <button onclick={logout}>{t('logout')}</button>
      </div>
    </nav>
    <Library {data} {rescan} />
  </div>
{/if}

<style>
  .shell { display: grid; grid-template-columns: 200px minmax(0, 1fr); min-height: 100vh; }
  nav {
    position: sticky; top: 0; height: 100vh; padding: 16px 12px;
    display: flex; flex-direction: column; gap: 4px;
    background: var(--panel); border-right: 1px solid var(--line);
  }
  .brand { display: flex; align-items: center; gap: 10px; padding: 2px 8px 16px; font-size: 16px; font-weight: 700; }
  nav a {
    display: flex; align-items: center; min-height: 42px; padding: 0 12px; border-radius: 6px;
    background: var(--accent); color: var(--on-accent); font-weight: 700; text-decoration: none;
  }
  .foot { margin-top: auto; display: flex; flex-direction: column; gap: 8px; }
  .offline { margin: 0; padding: 10px 24px; background: var(--raised); }
  @media (max-width: 720px) {
    .shell { grid-template-columns: minmax(0, 1fr); align-content: start; }
    nav { position: static; height: auto; flex-direction: row; flex-wrap: wrap; align-items: center; border: 0; }
    .brand { padding: 0 8px; }
    .foot { margin: 0 0 0 auto; flex-direction: row; }
  }
</style>
