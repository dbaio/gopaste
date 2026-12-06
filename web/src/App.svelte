<script lang="ts">
  // The home page: write a secret, get a link.
  import Ban from '@lucide/svelte/icons/ban';
  import Flame from '@lucide/svelte/icons/flame';
  import LockKeyhole from '@lucide/svelte/icons/lock-keyhole';
  import ServerOff from '@lucide/svelte/icons/server-off';
  import ShieldAlert from '@lucide/svelte/icons/shield-alert';
  import Timer from '@lucide/svelte/icons/timer';
  import { onMount } from 'svelte';
  import Composer, { type CreatedLink } from './components/Composer.svelte';
  import Created from './components/Created.svelte';
  import Notice from './components/Notice.svelte';
  import OpenSource from './components/OpenSource.svelte';
  import RecentLinks from './components/RecentLinks.svelte';
  import Toasts from './components/Toasts.svelte';
  import TopBar from './components/TopBar.svelte';
  import { canEncrypt } from './lib/crypto';
  import { duration } from './lib/format';
  import { t } from './lib/i18n.svelte';
  import { REPO_URL } from './lib/project';
  import { app } from './lib/state.svelte';

  let created = $state<CreatedLink | null>(null);
  const secure = canEncrypt();

  onMount(() => {
    void app.loadConfig();
  });

  $effect(() => {
    document.title = app.config.app_name;
  });
</script>

<div class="page">
  <TopBar newButton={!!created} />
  <main>
    {#if !secure}
      <Notice icon={ShieldAlert} title={t().needsHttps}>{t().needsHttpsCreate(app.config.app_name)}</Notice>
    {:else if !app.configLoaded}
      <!-- the composer needs the server's limits -->
    {:else if app.configError}
      <Notice icon={ServerOff} title={t().cantReach}>{app.configError}</Notice>
    {:else if !app.config.can_create}
      <Notice icon={Ban} title={t().notFromNetwork}>{t().notFromNetworkBody}</Notice>
    {:else if created}
      <Created link={created} onnew={() => (created = null)} />
    {:else}
      <header class="hero">
        <h1>{t().heroTitle}</h1>
        <p>{t().heroBody}</p>
        <ul class="points">
          <li><LockKeyhole size={14} /> {t().pointE2E}</li>
          <li><Flame size={14} /> {t().pointBurn}</li>
          <li><Timer size={14} /> {t().pointGone(duration(app.config.default_ttl))}</li>
        </ul>
      </header>
      <Composer oncreated={(c) => (created = c)} />
    {/if}

    {#if secure && app.configLoaded && !app.configError}<RecentLinks />{/if}
    <OpenSource />
  </main>
  <footer>
    <a href="/security">{t().howAppKeeps(app.config.app_name)}</a>
    <span aria-hidden="true">·</span>
    <a href="/cli">{t().fromTerminal}</a>
    <span aria-hidden="true">·</span>
    <a href={REPO_URL} target="_blank" rel="noopener">{t().sourceCode}</a>
  </footer>
</div>
<Toasts />

<style>
  .hero {
    display: grid;
    gap: 8px;
    margin-bottom: 22px;
  }
  h1 {
    font-size: 26px;
    font-weight: 700;
    letter-spacing: -0.025em;
  }
  .hero p {
    max-width: 640px;
    color: var(--text-2);
    font-size: 14.5px;
  }
  .points {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin: 4px 0 0;
    padding: 0;
    color: var(--text-2);
    font-size: 12.5px;
    font-weight: 500;
    list-style: none;
  }
  .points li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .points :global(svg) {
    color: var(--accent);
  }
  main :global(.notice) {
    margin: 40px auto 0;
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 4px 0;
    padding: 16px 16px max(20px, env(safe-area-inset-bottom));
    color: var(--text-3);
    font-size: 12.5px;
    text-align: center;
  }
  footer a {
    color: var(--text-3);
  }
  footer a:hover {
    color: var(--text-2);
  }
  footer span {
    margin: 0 8px;
  }
  @media (max-width: 640px) {
    h1 {
      font-size: 22px;
    }
    /* The links wrap here, and would leave their dots at the ends. */
    footer {
      column-gap: 16px;
    }
    footer span {
      display: none;
    }
  }
</style>
