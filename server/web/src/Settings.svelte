<script>
  import { api, app, attempt, live, phone } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { i18n, num, size, t } from './i18n.svelte.js'
  import { applyTheme, theme } from './theme.js'

  let data = $state(null)
  let look = $state(theme())
  let old = $state('')
  let fresh = $state('')
  let s = $derived(data?.settings)
  const phoneApp = globalThis.phoneApp // the Android app; before 0.3.0 it has no update()

  async function load() {
    const r = await attempt(() => api('GET', 'settings'))
    if (r) data = r
  }
  load()

  const save = () => attempt(() => api('PUT', 'settings', {}, data.settings), t('saved'))
  async function removeLibrary(path) {
    if (await attempt(() => api('DELETE', 'libraries', { path }))) load()
  }
  async function changePassword(e) {
    e.preventDefault()
    if (await attempt(() => api('POST', 'password', {}, { old, new: fresh }), t('saved'))) old = fresh = ''
  }
  async function logout() {
    await attempt(() => api('POST', 'logout'))
    app.login = true
  }
</script>

<Header title={t('settings')} sub={phone.current ? '' : t('settingsHint') + (live.version && ` · ${t('version')} ${live.version}`)}>
  <button class="primary" onclick={save} disabled={!data}><Icon name="check" /> {t('save')}</button>
</Header>

{#if s}
  <div class="body cards">
    <section class="card col">
      <h2>{t('libraries')}</h2>
      {#each s.libraries ?? [] as p (p)}
        <div class="row"><Icon name="folder" /> <span class="grow path">{p}</span>
          <button class="icon plain" onclick={() => removeLibrary(p)} title={t('removeLibrary')} aria-label="{t('removeLibrary')} {p}"><Icon name="x" /></button></div>
      {/each}
      <a class="button" href="#/folders"><Icon name="plus" /> {t('addLibrary')}</a>
      <label class="field">{t('rescanEvery')}
        <select bind:value={s.rescan}>
          <option value={0}>{t('manual')}</option>
          {#each [15, 30, 60, 360, 1440] as m (m)}<option value={m}>{m < 60 ? `${m} min` : `${m / 60} h`}</option>{/each}
        </select>
      </label>
    </section>

    <section class="card col">
      <h2>{t('performance')}</h2>
      <label class="field">{t('cores')}: {s.cores} <input type="range" min="1" max={data.cpus} bind:value={s.cores} /></label>
      <label class="field">{t('memory')}: {size(s.memoryMB * 1048576)} <input type="range" min="256" max="8192" step="256" bind:value={s.memoryMB} /></label>
      <p class="muted small">{t('memoryHint')}</p>
    </section>

    <section class="card col">
      <h2>{t('defaults')}</h2>
      <label class="field">{t('webpQuality')} <input type="number" min="1" max="100" bind:value={s.quality} /></label>
      <label class="field">{t('perVolume')} <input type="number" min="1" bind:value={s.perVolume} /></label>
    </section>

    <section class="card col">
      <h2>{t('trash')}</h2>
      <label class="field">{t('trashDays')} <input type="number" min="0" bind:value={s.trashDays} /></label>
      <label class="field">{t('trashLimit')} <input type="number" min="0" bind:value={s.trashGB} /></label>
      <h2>{t('nightHours')}</h2>
      <div class="row">
        <label class="field grow">{t('fromHour')} <input type="number" min="0" max="23" bind:value={s.nightFrom} /></label>
        <label class="field grow">{t('toHour')} <input type="number" min="0" max="23" bind:value={s.nightTo} /></label>
      </div>
      <label class="check"><input type="checkbox" bind:checked={s.nightCheck} /> {t('nightCheck')}</label>
      <label class="check"><input type="checkbox" bind:checked={s.nightCovers} /> {t('nightCovers')}</label>
      <p class="muted small">{t('nightHint')}</p>
    </section>

    <section class="card col">
      <h2>{t('thisBrowser')}</h2>
      <label class="field">{t('language')}
        <select bind:value={i18n.lang}><option value="it">Italiano</option><option value="en">English</option></select>
      </label>
      <label class="field">{t('theme')}
        <select bind:value={look} onchange={() => applyTheme(look)}>
          {#each ['dark', 'light', 'system'] as v (v)}<option value={v}>{t(v)}</option>{/each}
        </select>
      </label>
    </section>

    {#if phoneApp?.update}
      <section class="card col">
        <h2>{t('androidApp')}</h2>
        <p class="small">{t('version')} {phoneApp.version()}</p>
        <button onclick={() => phoneApp.update()}><Icon name="rev" /> {t('checkUpdates')}</button>
        <p class="muted small">{t('updatesHint')}</p>
      </section>
    {/if}

    <section class="card col">
      <h2>{t('readingApps')}</h2>
      <p class="small">{t('readingAppsHint')}</p>
      <label class="field">{t('catalogueAddress')} <input readonly value="{location.origin}/opds" onfocus={(e) => e.target.select()} /></label>
      <p class="muted small">{t('catalogueLogin')}</p>
    </section>

    <form class="card col" onsubmit={changePassword}>
      <h2>{t('access')}</h2>
      <input type="text" autocomplete="username" value="cbzmanager" hidden readonly />
      <label class="field">{t('currentPassword')} <input type="password" autocomplete="current-password" required bind:value={old} /></label>
      <label class="field">{t('newPassword')} <input type="password" autocomplete="new-password" minlength="8" required bind:value={fresh} /></label>
      <div class="row wrap"><button><Icon name="edit" /> {t('changePassword')}</button> <button type="button" class="plain" onclick={logout}>{t('logout')}</button></div>
      <p class="muted small">{t('changePasswordHint')}</p>
    </form>
  </div>
{/if}

<style>
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr)); gap: 16px; align-items: start; }
  .path { overflow-wrap: anywhere; }
</style>
