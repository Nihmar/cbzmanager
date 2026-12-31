<script>
  import { near } from './near.js'

  // An element of a long list, empty until it comes near the screen. The
  // list gives --tall, about the height of a full one.
  let { children, ...rest } = $props()
  let ready = $state(false)
</script>

<li {...rest} {@attach near(() => (ready = true))}>{#if ready}{@render children()}{/if}</li>

<style>
  li { position: relative; min-width: 0; content-visibility: auto; contain-intrinsic-size: auto var(--tall); }
  li:empty { min-height: var(--tall); }
</style>
