<script>
  import Icon from './Icon.svelte'
  import { phone } from './app.svelte.js'
  import { t } from './i18n.svelte.js'
  import { near } from './near.js'
  import Picture from './Picture.svelte'

  let { src, label, title = label, note = '', badge = '', bad = false, selected, selecting = false, ratio, fit, filter, reading, onselect, ontoggle, onopen, onmenu, ...rest } = $props()
  let ready = $state(false) // empty until it comes near the screen
</script>

<li class={{ selecting }} {...rest} {@attach near(() => (ready = true))}>
{#if ready}
  <!-- While something is selected a double click only selects twice. Its second tap
       (detail 2) never opens: the first may have just emptied the selection. -->
  <button
    type="button" class="tile plain" aria-pressed={selected} {title}
    onclick={(e) => ((phone.current || e.pointerType === 'touch') && !selecting && e.detail < 2 ? onopen(e) : onselect(e))}
    ondblclick={(e) => selecting || onopen(e)} oncontextmenu={onmenu}
    onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); onopen(e) } }}
  >
    <span class={['frame', { selected }]} style:filter={filter}>
      <Picture {src} {ratio} {fit}>{#if badge}<span class={['badge', { bad }]}>{badge}</span>{/if}
        {#if reading?.done}<span class="read" title={t('alreadyRead')}><Icon name="check" size={13} width={3} /></span>
        {:else if reading}<progress max={reading.pages} value={reading.page + 1} aria-label={t('page')}></progress>{/if}</Picture>
    </span>
    <span class="row line"><strong>{label}</strong><span class="muted small">{note}</span></span>
  </button>
  <input type="checkbox" checked={selected} onclick={(e) => { e.stopPropagation(); ontoggle(e) }} aria-label="{t('select')} {title}" />
{/if}
</li>

<style>
  li { position: relative; min-width: 0; content-visibility: auto; contain-intrinsic-size: auto 210px; padding: 4px; }
  li:empty { min-height: 210px; }
  .tile { display: block; width: 100%; padding: 0; border: 0; border-radius: 3px; text-align: left; }
  .frame { display: block; border-radius: 3px; }
  .selected { outline: 3px solid var(--accent); outline-offset: 1px; }
  .badge { position: absolute; right: 0; top: 0; }
  .read { position: absolute; right: 5px; bottom: 5px; padding: 3px; border-radius: 50%; background: var(--ok); color: var(--bg); }
  progress { position: absolute; left: 0; bottom: 0; width: 100%; height: 5px; }
  .line { justify-content: space-between; margin-top: 6px; }
  strong { overflow: hidden; text-overflow: ellipsis; }
  input { position: absolute; left: 10px; top: 10px; width: 20px !important; height: 20px !important; opacity: 0; }
  li:hover input, input:checked, input:focus-visible { opacity: 1; }
  @media (hover: none) { input { opacity: 1; } }
  :global(.phone) li { padding: 3px; contain-intrinsic-size: auto 200px; }
  :global(.phone) li:empty { min-height: 200px; }
  :global(.phone) .selected { outline-width: 2px; }
  :global(.phone) .frame, :global(.phone) .frame :global(.picture) { border-radius: 6px; }
  :global(.phone) .tile { min-height: 0; border-radius: 6px; user-select: none; -webkit-touch-callout: none; }
  :global(.phone) input {
    left: 10px; top: 10px; width: 28px !important; height: 28px !important; opacity: 0; pointer-events: none; appearance: none;
    border: 2px solid #fff; border-radius: 50%; background: rgb(17 19 22 / 0.55);
  }
  :global(.phone) .selecting input { opacity: 1; }
  :global(.phone) input:checked { border-color: var(--accent); background: var(--accent) url('/tick.svg') center / 18px no-repeat; }
</style>
