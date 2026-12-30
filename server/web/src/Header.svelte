<script>
  let { title, sub = '', crumbs = [], children } = $props()
</script>

<svelte:head><title>{title} · cbzmanager</title></svelte:head>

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

<style>
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 18px 24px 14px; border-bottom: 1px solid var(--line); }
  .title { flex: 1 1 260px; min-width: 0; overflow-wrap: anywhere; }
  nav a { text-decoration: none; }
  nav span { margin: 0 6px; }
  nav a:hover { text-decoration: underline; }
</style>
