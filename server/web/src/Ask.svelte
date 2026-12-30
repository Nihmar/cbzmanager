<script>
  import { app } from './app.svelte.js'
  import { t } from './i18n.svelte.js'

  const q = app.question
  let dialog
  let value = $state(q.input ?? '')
  let answered = false

  $effect(() => {
    dialog.showModal()
    const input = dialog.querySelector('input')
    if (!input) return
    const dot = value.lastIndexOf('.')
    input.setSelectionRange(0, dot > 0 ? dot : value.length)
  })
  function answer(v) {
    if (answered) return
    answered = true
    app.question = null
    q.resolve(v)
  }
</script>

<dialog bind:this={dialog} onclose={() => answer(null)} aria-labelledby="ask-title">
  <form class="col" onsubmit={(e) => { e.preventDefault(); answer(q.input === undefined ? true : value.trim()) }}>
    <h2 id="ask-title">{t(q.title)}</h2>
    {#if q.text}<p>{q.text}</p>{/if}
    {#if q.input !== undefined}<label class="field">{t(q.label)} <!-- svelte-ignore a11y_autofocus --><input bind:value autofocus required spellcheck="false" /></label>{/if}
    <div class="row end">
      <button type="button" onclick={() => answer(null)}>{t('cancel')}</button>
      <button class={q.danger ? 'danger' : 'primary'}>{t(q.ok)}</button>
    </div>
  </form>
</dialog>

<style>
  dialog { width: min(480px, calc(100vw - 32px)); padding: 24px; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: 6px; }
  dialog::backdrop { background: rgb(0 0 0 / 0.6); }
  p { overflow-wrap: anywhere; }
  .end { justify-content: flex-end; margin-top: 8px; }
</style>
