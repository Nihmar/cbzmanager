<script>
  import Icon from './Icon.svelte'
  import { t } from './i18n.svelte.js'

  // A panel that rises from the bottom of a phone. Being a dialog, the back
  // gesture closes it, and so do a tap outside and a pull on its top.
  let { title, onclose, children } = $props()
  let dialog
  let from = 0
  let pulled = $state(0)
  $effect(() => dialog.showModal())
</script>

<dialog bind:this={dialog} {onclose} onclick={(e) => { if (e.target === dialog) dialog.close() }} aria-label={title} style:transform={pulled ? `translateY(${pulled}px)` : ''}>
  <div class="row top" role="presentation" ontouchstart={(e) => (from = e.touches[0].clientY)} ontouchmove={(e) => (pulled = Math.max(0, e.touches[0].clientY - from))}
    ontouchend={() => { if (pulled > 70) dialog.close(); pulled = 0 }} ontouchcancel={() => (pulled = 0)}>
    <h2 class="grow">{title}</h2>
    <button type="button" class="icon plain" onclick={() => dialog.close()} aria-label={t('close')}><Icon name="x" /></button>
  </div>
  <div class="inside">{@render children()}</div>
</dialog>

<style>
  dialog {
    width: 100%; max-width: 560px; max-height: 88dvh; margin: auto auto 0; padding: 0; overflow: hidden;
    background: var(--panel); color: var(--text); border: 1px solid var(--line); border-width: 1px 0 0; border-radius: 18px 18px 0 0;
  }
  dialog[open] { display: flex; flex-direction: column; animation: rise 0.18s ease-out; }
  dialog::backdrop { background: rgb(0 0 0 / 0.6); }
  .top { position: relative; flex: none; padding: 20px 8px 6px 20px; touch-action: none; }
  .top::before { content: ''; position: absolute; top: 8px; left: calc(50% - 20px); width: 40px; height: 4px; border-radius: 2px; background: var(--line); }
  h2 { font-size: 18px; overflow-wrap: anywhere; }
  .inside { overflow-y: auto; overscroll-behavior: contain; padding: 4px 20px calc(18px + env(safe-area-inset-bottom)); }
  @keyframes rise { from { transform: translateY(30%); } }
  @media (prefers-reduced-motion: reduce) { dialog[open] { animation: none; } }
</style>
