<script>
  import { tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { t } from './i18n.svelte.js'

  // items: { label, icon, key?, run? | href?, danger?, line? }
  let { x, y, items, onclose } = $props()
  let el
  let pos = $state({ left: 0, top: 0 })

  $effect(() => {
    const r = el.getBoundingClientRect()
    pos = { left: Math.max(8, Math.min(x, innerWidth - r.width - 8)), top: Math.max(8, Math.min(y, innerHeight - r.height - 8)) }
    const back = document.activeElement
    tick().then(() => el?.querySelector('button, a')?.focus())
    return () => back?.focus?.()
  })
  function keydown(e) {
    const all = [...el.querySelectorAll('button:not(:disabled), a')]
    const i = all.indexOf(document.activeElement)
    if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); onclose() }
    else if (e.key === 'ArrowDown') { e.preventDefault(); all[(i + 1) % all.length].focus() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); all.at(i - 1).focus() }
  }
</script>

<svelte:window onpointerdown={(e) => { if (!el.contains(e.target)) onclose() }} onscroll={onclose} />

<div bind:this={el} class="menu" role="menu" tabindex="-1" style:left="{pos.left}px" style:top="{pos.top}px" onkeydown={keydown}>
  {#each items as i (i.label)}
    {#if i.line}<hr />{/if}
    {#if i.href}
      <a role="menuitem" href={i.href} onclick={onclose}><Icon name={i.icon} /> <span class="grow">{t(i.label)}</span></a>
    {:else}
      <button role="menuitem" class={{ error: i.danger }} disabled={i.disabled} onclick={() => { onclose(); i.run() }}>
        <Icon name={i.icon} /> <span class="grow">{t(i.label)}</span> <span class="muted small">{i.key ?? ''}</span>
      </button>
    {/if}
  {/each}
</div>

<style>
  .menu {
    position: fixed; z-index: 20; min-width: 230px; max-height: calc(100vh - 16px); overflow: auto; padding: 6px;
    background: var(--raised); border: 1px solid var(--line); border-radius: 6px; box-shadow: 0 12px 40px rgb(0 0 0 / 0.45);
  }
  a, button { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 36px; padding: 0 10px; border: 0; border-radius: 4px; background: none; color: var(--text); text-align: left; text-decoration: none; font-weight: 500; }
  button.error { color: var(--error); }
  a:hover, button:hover:not(:disabled), a:focus-visible, button:focus-visible { background: var(--line); outline: 0; }
  hr { margin: 6px 0; border: 0; border-top: 1px solid var(--line); }
</style>
