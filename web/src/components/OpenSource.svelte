<script lang="ts">
  // Where the code is, and what this server runs.
  import Bug from '@lucide/svelte/icons/bug';
  import GitFork from '@lucide/svelte/icons/git-fork';
  import ServerCog from '@lucide/svelte/icons/server-cog';
  import Star from '@lucide/svelte/icons/star';
  import { t } from '../lib/i18n.svelte';
  import { FORK_URL, ISSUES_URL, LICENSE_URL, PROJECT, REPO, REPO_URL, SELF_HOST_URL } from '../lib/project';
  import { app } from '../lib/state.svelte';
  import GitHubMark from './GitHubMark.svelte';
</script>

<section class="oss">
  <p>
    <GitHubMark size={18} />
    <span>
      {#if app.config.app_name !== PROJECT}{t().madeWith(app.config.app_name)}{/if}
      <strong>{PROJECT}</strong>
      {t().ossBody}
    </span>
  </p>
  <div class="actions">
    <a class="btn sm" href={REPO_URL} target="_blank" rel="noopener">
      <Star /> {t().star}
    </a>
    <a class="btn sm" href={FORK_URL} target="_blank" rel="noopener">
      <GitFork /> {t().fork}
    </a>
    <a class="btn ghost sm" href={SELF_HOST_URL} target="_blank" rel="noopener"><ServerCog /> {t().selfHost}</a>
    <a class="btn ghost sm" href={ISSUES_URL} target="_blank" rel="noopener"><Bug /> {t().reportIssue}</a>
  </div>
  <p class="meta">
    <a href={REPO_URL} target="_blank" rel="noopener">github.com/{REPO}</a>
    <span aria-hidden="true">·</span>
    <a href={LICENSE_URL} target="_blank" rel="noopener">{t().license}</a>
    <span aria-hidden="true">·</span>
    <span>Go, Svelte, Redis</span>
    {#if app.config.version}
      <span aria-hidden="true">·</span>
      <span>{t().versionRunning(app.config.version)}</span>
    {/if}
  </p>
</section>

<style>
  .oss {
    display: grid;
    justify-items: center;
    gap: 12px;
    width: 100%;
    margin-top: 32px;
    padding-top: 22px;
    border-top: 1px solid var(--border);
  }
  p {
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: 560px;
    color: var(--text-2);
    font-size: 13px;
    line-height: 1.5;
    text-align: left;
  }
  p > :global(svg) {
    flex: none;
    color: var(--text);
  }
  strong {
    color: var(--text);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
  }
  .meta {
    flex-wrap: wrap;
    justify-content: center;
    gap: 2px 8px;
    max-width: none;
    color: var(--text-3);
    font-size: 12px;
    text-align: center;
  }
  .meta a {
    color: var(--text-3);
  }
  .meta a:hover {
    color: var(--text-2);
  }
  @media (max-width: 640px) {
    /* The line wraps here, and would leave its dots at the ends. */
    .meta {
      column-gap: 14px;
    }
    .meta [aria-hidden] {
      display: none;
    }
  }
</style>
