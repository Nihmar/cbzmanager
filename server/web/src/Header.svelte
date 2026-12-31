<script>
  import { app, link, phone } from './app.svelte.js'
  import Icon from './Icon.svelte'
  import { t } from './i18n.svelte.js'

  // On a phone it is one line: the way back, the title and what compact holds.
  // With onleave the way back is a cross that leaves the selection; bare gives the
  // whole line to compact.
  let { title, bare = false, sub = '', crumbs = [], onleave, compact, children } = $props()
  let up = $derived(crumbs.at(-1) ?? (['folders', 'trash', 'settings'].includes(app.route.name) ? [t('more'), link('more')] : null))
</script>

<svelte:head><title>{title} · cbzmanager</title></svelte:head>

{#if phone.current}
  <header class={['phone-bar', { raised: onleave }]}>
    {#if bare}{:else if onleave}<button class="icon plain" onclick={onleave} aria-label={t('clearSelection')}><Icon name="x" size={22} /></button>
    {:else if up}<a class="button icon plain" href={up[1]} aria-label="{t('back')}: {up[0]}"><Icon name="left" size={22} /></a>
    {:else if app.route.name === 'library'}<img src="/icon.svg" alt="" width="30" height="30" />{/if}
    <div class="title" hidden={bare}><h1>{title}</h1>{#if sub}<div class="muted small">{sub}</div>{/if}</div>
    {@render (compact ?? children)?.()}
  </header>
{:else}
  <header>
    <div class="title">
      {#if crumbs.length}
        <nav class="small muted">{#each crumbs as [name, href] (href)}<a class="muted" {href}>{name}</a><span aria-hidden="true">/</span>{/each}</nav>
      {/if}
      <h1>{title}</h1>
      {#if sub}<div class="muted">{sub}</div>{/if}
    </div>
    {@render children?.()}
  </header>
{/if}

<style>
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 18px 24px 14px; border-bottom: 1px solid var(--line); }
  .title { flex: 1 1 260px; min-width: 0; overflow-wrap: anywhere; }
  nav a { text-decoration: none; }
  nav span { margin: 0 6px; }
  nav a:hover { text-decoration: underline; }
  .phone-bar { position: sticky; top: 0; z-index: 6; flex-wrap: nowrap; gap: 4px; min-height: 60px; padding: 6px 8px; background: var(--bg); border: 0; }
  .phone-bar.raised { background: var(--raised); }
  .phone-bar img { margin: 0 6px 0 8px; }
  .phone-bar .title { flex: 1; padding: 0 8px; }
  .phone-bar .title > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .phone-bar h1 { font-size: 20px; }
</style>
