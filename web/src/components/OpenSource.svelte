<script lang="ts">
  // The license and what this server runs. The links to the code are in the
  // top bar.
  import { t } from '../lib/i18n.svelte';
  import { LICENSE_URL } from '../lib/project';
  import { app } from '../lib/state.svelte';
</script>

<p class="meta">
  <a href={LICENSE_URL} target="_blank" rel="noopener">{t().license}</a>
  <span aria-hidden="true">·</span>
  <span>Go, Svelte, Redis</span>
  {#if app.config.version}
    <span aria-hidden="true">·</span>
    <span>{t().versionRunning(app.config.version)}</span>
  {/if}
</p>

<style>
  .meta {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 2px 8px;
    width: 100%;
    margin-top: 32px;
    padding-top: 18px;
    border-top: 1px solid var(--border);
    color: var(--text-3);
    font-size: 12px;
    line-height: 1.5;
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
