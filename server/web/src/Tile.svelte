<script>
  import Icon from './Icon.svelte'
  import { t } from './i18n.svelte.js'
  import Picture from './Picture.svelte'

  let { src, label, title = label, note = '', badge = '', bad = false, selected, selecting = false, ratio, fit, filter, onselect, ontoggle, onopen, onmenu, ...rest } = $props()
</script>

<li {...rest}>
  <button
    type="button" class="tile plain" aria-pressed={selected} {title}
    onclick={(e) => (e.pointerType === 'touch' && !selecting ? onopen(e) : onselect(e))}
    ondblclick={onopen} oncontextmenu={onmenu}
    onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); onopen(e) } }}
  >
    <span class={['frame', { selected }]} style:filter={filter}>
      <Picture {src} {ratio} {fit}>{#if badge}<span class={['badge', { bad }]}>{badge}</span>{/if}</Picture>
    </span>
    <span class="row line"><strong>{label}</strong><span class="muted small">{note}</span></span>
  </button>
  <input type="checkbox" checked={selected} onclick={(e) => { e.stopPropagation(); ontoggle(e) }} aria-label="{t('select')} {title}" />
</li>

<style>
  li { position: relative; min-width: 0; content-visibility: auto; contain-intrinsic-size: auto 210px; padding: 4px; }
  .tile { display: block; width: 100%; padding: 0; border: 0; border-radius: 3px; text-align: left; }
  .frame { display: block; border-radius: 3px; }
  .selected { outline: 3px solid var(--accent); outline-offset: 1px; }
  .badge { position: absolute; right: 0; top: 0; }
  .line { justify-content: space-between; margin-top: 6px; }
  strong { overflow: hidden; text-overflow: ellipsis; }
  input { position: absolute; left: 10px; top: 10px; width: 20px !important; height: 20px !important; opacity: 0; }
  li:hover input, input:checked, input:focus-visible { opacity: 1; }
  @media (hover: none) { input { opacity: 1; } }
</style>
