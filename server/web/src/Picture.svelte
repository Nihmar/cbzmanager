<script>
  import Icon from './Icon.svelte'

  // A thumbnail that turns into a warning sign when it cannot be made.
  let { src, alt = '', fit = 'cover', ratio = '300 / 440', children } = $props()
  let failed = $state(false)
  $effect(() => { src; failed = false })
</script>

<div class="picture" style:aspect-ratio={ratio}>
  {#if failed}<span class="muted"><Icon name="warn" size={28} /></span>
  {:else}<img {src} {alt} loading="lazy" draggable="false" style:object-fit={fit} onerror={() => (failed = true)} />{/if}
  {@render children?.()}
</div>

<style>
  .picture { position: relative; width: 100%; background: var(--raised); border-radius: 3px; overflow: hidden; }
  img { width: 100%; height: 100%; display: block; }
  span { position: absolute; inset: 0; display: grid; place-items: center; }
</style>
