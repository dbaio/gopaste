<script lang="ts">
  import LockKeyhole from '@lucide/svelte/icons/lock-keyhole';
  import Plus from '@lucide/svelte/icons/plus';
  import { t } from '../lib/i18n.svelte';
  import { REPO_URL } from '../lib/project';
  import { app } from '../lib/state.svelte';
  import GitHubMark from './GitHubMark.svelte';
  import PrefsMenu from './PrefsMenu.svelte';

  interface Props {
    /** Offer a "New secret" button (pages other than the composer). */
    newButton?: boolean;
  }
  let { newButton = false }: Props = $props();
</script>

<header class="bar">
  <a class="brand" href="/" title={t().newSecretTitle(app.config.app_name)}>
    <span class="logo"><LockKeyhole size={17} strokeWidth={2.2} /></span>
    <span class="name">{app.config.app_name}</span>
  </a>
  <div class="actions">
    {#if newButton && app.config.can_create}
      <a class="btn sm" href="/"><Plus /> <span class="label">{t().newSecret}</span></a>
    {/if}
    <a class="btn ghost sm gh" href={REPO_URL} target="_blank" rel="noopener" data-tip={t().onGitHub} aria-label={t().onGitHub}>
      <GitHubMark /> <span class="label">GitHub</span>
    </a>
    <PrefsMenu />
  </div>
</header>

<style>
  .bar {
    position: sticky;
    top: 0;
    z-index: 5;
    display: flex;
    flex: none;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    height: var(--topbar-h);
    padding: 0 14px;
    border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg-elev) 88%, transparent);
    backdrop-filter: saturate(1.4) blur(10px);
  }
  .brand {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    min-width: 0;
    color: var(--text);
    text-decoration: none !important;
  }
  .logo {
    display: grid;
    flex: none;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 9px;
    background: linear-gradient(140deg, color-mix(in srgb, var(--accent) 70%, #a78bfa), var(--accent));
    color: #fff;
    box-shadow: 0 1px 2px rgb(40 30 120 / 0.3);
  }
  .name {
    overflow: hidden;
    font-size: 15px;
    font-weight: 700;
    letter-spacing: -0.015em;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  @media (max-width: 420px) {
    .label {
      display: none;
    }
  }
</style>
