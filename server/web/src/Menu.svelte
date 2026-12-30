<script>
  import { tick } from 'svelte'
  import { phone } from './app.svelte.js'
  import Icon from './Icon.svelte'
  import { t } from './i18n.svelte.js'
  import Sheet from './Sheet.svelte'

  // items: { label, icon, key?, hint?, on?, run? | href?, danger?, line? }; on a phone
  // they fill a sheet, which also shows the title and the hints.
  let { x, y, title = t('more'), items, onclose } = $props()
  let el
  let pos = $state({ left: 0, top: 0 })

  $effect(() => {
    if (phone.current) return
    const r = el.getBoundingClientRect()
    pos = { left: Math.max(8, Math.min(x, innerWidth - r.width - 8)), top: Math.max(8, Math.min(y, innerHeight - r.height - 8)) }
    const back = document.activeElement
    tick().then(() => el?.querySelector('button, a')?.focus())
    return () => back?.focus?.()
  })
  function keydown(e) {
    if (phone.current) return
    const all = [...el.querySelectorAll('button:not(:disabled), a')]
    const i = all.indexOf(document.activeElement)
    if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); onclose() }
    else if (e.key === 'ArrowDown') { e.preventDefault(); all[(i + 1) % all.length].focus() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); all.at(i - 1).focus() }
  }
</script>

<svelte:window onpointerdown={(e) => { if (!phone.current && !el.contains(e.target)) onclose() }} onscroll={() => { if (!phone.current) onclose() }} />

{#snippet list()}
  {#each items as i (i.label)}
    {#if i.line}<hr />{/if}
    {#if i.href}
      <a role="menuitem" href={i.href} onclick={onclose}><Icon name={i.icon} /> <span class="grow">{t(i.label)}</span></a>
    {:else}
      <button role="menuitem" class={{ error: i.danger }} disabled={i.disabled} onclick={() => { onclose(); i.run() }}>
        <Icon name={i.icon} /> <span class="grow">{t(i.label)}{#if i.hint && phone.current}<small>{i.hint}</small>{/if}</span> {#if phone.current}{#if i.on}<Icon name="check" />{/if}{:else}<span class="muted small">{i.key ?? ''}</span>{/if}
      </button>
    {/if}
  {/each}
{/snippet}

{#if phone.current}<Sheet {title} {onclose}><div role="menu" class="long">{@render list()}</div></Sheet>
{:else}
  <div bind:this={el} class="menu" role="menu" tabindex="-1" style:left="{pos.left}px" style:top="{pos.top}px" onkeydown={keydown}>{@render list()}</div>
{/if}

<style>
  .menu {
    position: fixed; z-index: 20; min-width: 230px; max-height: calc(100vh - 16px); overflow: auto; padding: 6px;
    background: var(--raised); border: 1px solid var(--line); border-radius: 6px; box-shadow: 0 12px 40px rgb(0 0 0 / 0.45);
  }
  a, button { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 36px; padding: 0 10px; border: 0; border-radius: 4px; background: none; color: var(--text); text-align: left; text-decoration: none; font-weight: 500; }
  button.error { color: var(--error); }
  a:hover, button:hover:not(:disabled), a:focus-visible, button:focus-visible { background: var(--line); outline: 0; }
  small { display: block; color: var(--muted); font-weight: 400; overflow-wrap: anywhere; }
  .long > :global(hr:first-child) { display: none; }
  .long :is(a, button) { gap: 16px; min-height: 54px; padding: 4px 0; font-size: 16px; white-space: normal; }
  .long :is(a, button):is(:hover, :focus-visible) { background: none; }
  .long :focus-visible { outline: 2px solid var(--accent-text); }
  hr { margin: 6px 0; border: 0; border-top: 1px solid var(--line); }
</style>
