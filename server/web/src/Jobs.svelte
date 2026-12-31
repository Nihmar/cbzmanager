<script>
  import { api, ask, attempt, link, live, phone } from './app.svelte.js'
  import Header from './Header.svelte'
  import Icon from './Icon.svelte'
  import { duration, num, size, t, when } from './i18n.svelte.js'
  import Menu from './Menu.svelte'
  import { base } from './app.svelte.js'

  const act = (j, what) => attempt(() => api('POST', 'job', { id: j.id, do: what }))
  async function cancel(j) {
    if (await ask({ title: 'cancelJob', text: t('cancelJobHint'), ok: 'cancelJob', danger: true })) act(j, 'cancel')
  }
  const all = (what) => attempt(() => api('POST', 'job', { id: 'all', do: what }))
  async function cancelAll() {
    if (await ask({ title: 'cancelAll', text: t('cancelJobHint'), ok: 'cancelAll', danger: true })) all('cancel')
  }
  const done = (j) => j.counts.ok + j.counts.skipped + j.counts.errors

  let menu = $state(null)
  let running = $derived(live.active.some((j) => j.state !== 'finishing'))
  let pausable = $derived(live.active.some((j) => ['queued', 'running'].includes(j.state)))
  let paused = $derived(live.active.some((j) => j.state === 'paused'))
  const more = () => (menu = { title: t('jobs'), items: [
    { label: 'clearFinished', icon: 'check', disabled: !live.recent.length, run: () => all('forget') },
    ...(pausable ? [{ label: 'pauseAll', icon: 'pause', run: () => all('pause') }] : []),
    ...(paused ? [{ label: 'resumeAll', icon: 'play', run: () => all('resume') }] : []),
    { label: 'cancelAll', icon: 'x', danger: true, disabled: !running, run: cancelAll },
  ] })

  // Speed is measured from when this page first saw the job, so that pauses do not count.
  const seen = {}
  let clock = $state(Date.now())
  $effect(() => { const i = setInterval(() => (clock = Date.now()), 1000); return () => clearInterval(i) })
  function left(j) {
    const s = (seen[j.id] ??= { at: Date.now(), done: done(j) })
    const n = done(j) - s.done
    return n > 0 ? duration(((clock - s.at) / 1000 / n) * (j.counts.total - done(j))) : ''
  }
</script>

<Header title={t('jobs')}>
  {#if pausable}<button onclick={() => all('pause')}><Icon name="pause" /> {t('pauseAll')}</button>{/if}
  {#if paused}<button onclick={() => all('resume')}><Icon name="play" /> {t('resumeAll')}</button>{/if}
  {#if running}<button onclick={cancelAll}><Icon name="x" /> {t('cancelAll')}</button>{/if}
  {#snippet compact()}<button class="icon plain" onclick={more} aria-label={t('more')}><Icon name="more" size={22} width={3} /></button>{/snippet}
</Header>

<div class="body col">
  {#each live.active as j (j.id)}
    <section class="card col">
      <div class={['row', { wrap: !phone.current }]}>
        <svelte:element this={phone.current ? 'a' : 'div'} class="grow what" href={phone.current ? link('job', { id: j.id }) : undefined}><strong>{t('job_' + j.kind)}</strong> · {j.label}
          <div class="muted small">{t(j.waiting ? 'waitingNight' : 'state_' + j.state)} · {num(done(j))} {t('of')} {num(j.counts.total)}{#if j.counts.errors}{' '}· <span class="error">{num(j.counts.errors)} {t(j.counts.errors === 1 ? 'error' : 'errors')}</span>{/if}{#if j.state === 'running' && left(j)}{' '}· {left(j)} {t('remaining')}{/if}</div>
        </svelte:element>
        {#if j.state === 'finishing'}{:else if j.lane === 'night'}<button class={{ 'icon plain': phone.current }} onclick={() => act(j, 'now')} aria-label={t('runNow')}>{#if phone.current}<Icon name="zap" />{:else}{t('runNow')}{/if}</button>
        {:else if j.state === 'queued'}<button class="icon" onclick={() => act(j, 'first')} title={t('first')} aria-label={t('first')}><Icon name="up" /></button>{/if}
        {#if j.state === 'paused'}<button class={{ 'icon plain': phone.current }} onclick={() => act(j, 'resume')} aria-label={t('resume')}><Icon name="play" /> <span class="desk">{t('resume')}</span></button>
        {:else if j.state !== 'finishing'}<button class={{ 'icon plain': phone.current }} onclick={() => act(j, 'pause')} aria-label={t('pause')}><Icon name="pause" /> <span class="desk">{t('pause')}</span></button>{/if}
        <a class="button desk" href={link('job', { id: j.id })}>{t('details')}</a>
        <button class={['icon', { plain: phone.current }]} disabled={j.state === 'finishing'} onclick={() => cancel(j)} title={t('cancelJob')} aria-label={t('cancelJob')}><Icon name="x" /></button>
      </div>
      <progress max={j.counts.total} value={done(j)}></progress>
      {#each j.current ?? [] as c (c.path)}
        <div class="now small"><span class="name">{base(c.path)}</span> <progress max={c.total || 1} value={c.done}></progress> <span class="muted num">{c.total ? `${num(c.done)}/${num(c.total)}` : ''}</span></div>
      {/each}
    </section>
  {:else}<p class="muted">{t('noJobs')}</p>{/each}

  {#if live.recent.length}
    <div class="row"><h2 class="grow">{t('finished')}</h2><button class="desk" onclick={() => all('forget')}><Icon name="x" /> {t('clearFinished')}</button></div>
    <div class="card list">
      {#each live.recent as j (j.id)}
        <a class="row" href={link('job', { id: j.id })}>
          <span class={j.counts.errors || j.counts.error ? 'error' : j.state === 'done' ? 'ok' : 'muted'}><Icon name={j.counts.errors || j.counts.error ? 'warn' : j.state === 'done' ? 'check' : 'x'} /></span>
          <span class="grow"><strong>{t('job_' + j.kind)}</strong> · {j.label}
            <span class="muted small sub">{num(j.counts.ok)} {t('ok')}, {num(j.counts.skipped)} {t('skipped')}, {num(j.counts.errors)} {t('errors')}{j.kind !== 'validate' && j.counts.before > j.counts.after ? ` · ${size(j.counts.before - j.counts.after)} ${t('savedSpace')}` : ''}{#if phone.current}<br />{when(j.finished)}{/if}</span></span>
          {#if phone.current}<Icon name="right" />{:else}<span class="muted small">{when(j.finished)}</span>{/if}
        </a>
      {/each}
    </div>
  {/if}
</div>
{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
  .what { color: var(--text); text-decoration: none; }
  :global(.phone) section .row { gap: 0; }
  :global(.phone) .now { grid-template-columns: minmax(0, 1fr) 80px; }
  :global(.phone) .now .num { display: none; }
  progress { width: 100%; height: 8px; }
  .now { display: grid; grid-template-columns: minmax(0, 1fr) minmax(80px, 200px) 70px; gap: 12px; align-items: center; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .list { padding: 0; }
  .list a { padding: 12px 16px; color: var(--text); text-decoration: none; gap: 12px; }
  .list a + a { border-top: 1px solid var(--line); }
  .list a:hover { background: var(--raised); }
  .sub { display: block; }
</style>
