<script>
  import { api, attempt, phone } from './app.svelte.js'
  import { t } from './i18n.svelte.js'

  // How a series is read; value is { chosen, found } as the server knows it.
  let { path, value, onchange } = $props()
  async function set(direction) {
    const v = await attempt(() => api('PUT', 'direction', { path }, { direction }))
    if (v) onchange(v)
  }
</script>

<select value={value.chosen} onchange={(e) => set(e.target.value)} aria-label={t('direction')} title={t('direction')}>
  <option value="">{phone.current ? `${t('dir_' + (value.found || 'rtl'))} (auto)` : `${t('automatic')}: ${t('dir_' + (value.found || 'rtl'))}`}</option>
  {#each ['rtl', 'ltr', 'vertical'] as d (d)}<option value={d}>{t('dir_' + d)}</option>{/each}
</select>

<style>
  select { width: 170px; text-overflow: ellipsis; }
  :global(.phone) select { width: 100%; }
</style>
