<script>
  import { t } from './i18n.svelte.js'

  let { ondone } = $props()
  let password = $state('')
  let error = $state('')
  let busy = $state(false)

  async function submit(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const r = await fetch('/api/login', { method: 'POST', body: JSON.stringify({ password }) })
      if (r.ok) return ondone()
      error = r.status === 401 ? 'wrongPassword' : 'offline'
    } catch {
      error = 'offline'
    } finally {
      busy = false
    }
  }
</script>

<main>
  <form onsubmit={submit}>
    <img src="/icon.svg" alt="" width="64" height="64" />
    <h1>cbzmanager</h1>
    <label>
      {t('password')}
      <!-- svelte-ignore a11y_autofocus -->
      <input type="password" autocomplete="current-password" required autofocus bind:value={password} />
    </label>
    {#if error}<p class="error" role="alert">{t(error)}</p>{/if}
    <button class="primary" disabled={busy}>{t('enter')}</button>
  </form>
</main>

<style>
  main { min-height: 100vh; display: grid; place-items: center; padding: 24px; }
  form { width: min(300px, 100%); display: flex; flex-direction: column; gap: 16px; }
  label { display: flex; flex-direction: column; gap: 6px; }
  p { margin: 0; }
</style>
