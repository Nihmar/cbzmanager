<script module>
  const paths = {
    lib: 'M4 4h4v16H4zM10 4h4v16h-4zM16.5 5l3.5-1 3 15-3.6 1z',
    folder: 'M3 6h6l2 3h10v10H3z',
    job: 'M4 6h10M4 12h16M4 18h7',
    heart: 'M3 12h4l3-7 4 14 3-7h4',
    trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
    gear: 'M4 7h10M18 7h2M4 17h2M10 17h10M14 4v6M6 14v6',
    search: 'M10 4a6 6 0 100 12 6 6 0 000-12zM15 15l5 5',
    check: 'M5 12l5 5L20 6',
    x: 'M6 6l12 12M18 6L6 18',
    warn: 'M12 4l9 16H3zM12 10v4M12 17v.5',
    plus: 'M12 5v14M5 12h14',
    up: 'M6 15l6-6 6 6',
    down: 'M6 9l6 6 6-6',
    first: 'M6 5v14M18 6l-8 6 8 6',
    last: 'M18 5v14M6 6l8 6-8 6',
    sort: 'M7 5v14M4 16l3 3 3-3M14 7h6M14 12h5M14 17h3',
    rev: 'M4 8h14l-3-3M20 16H6l3 3',
    edit: 'M4 20l1-4L16 5l3 3L8 19z',
    net: 'M12 3a9 9 0 100 18 9 9 0 000-18zM3 12h18M12 3c5 5 5 13 0 18M12 3c-5 5-5 13 0 18',
    img: 'M4 5h16v14H4zM4 16l5-5 4 4 3-3 4 4',
    pause: 'M8 5v14M16 5v14',
    play: 'M7 5l12 7-12 7z',
    undo: 'M9 7L4 12l5 5M4 12h11a5 5 0 010 10',
    num: 'M5 6h2v6M13 6h6M13 12h6M13 18h6M5 18h3',
    more: 'M5 12h.5M12 12h.5M19 12h.5',
    merge: 'M5 4v5l7 5v6M19 4v5l-7 5',
    file: 'M6 3h8l4 4v14H6zM14 3v4h4',
    eye: 'M2 12c5-8 15-8 20 0-5 8-15 8-20 0zM12 9a3 3 0 100 6 3 3 0 000-6z',
    info: 'M12 3a9 9 0 100 18 9 9 0 000-18zM12 11v6M12 7v.5',
    zap: 'M13 3L5 14h6l-1 7 8-11h-6z',
    cut: 'M12 3v3M12 9v3M12 15v3M12 20v1M4 6h5v12H4zM15 6h5v12h-5z',
    right: 'M9 5l7 7-7 7',
    left: 'M15 5l-7 7 7 7',
    menu: 'M4 7h16M4 12h16M4 17h16',
  }
</script>

<script>
  let { name, size = 18, width = 1.8 } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width={width}
  stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={paths[name]} /></svg>

<style>
  svg { flex: none; display: block; }
</style>
