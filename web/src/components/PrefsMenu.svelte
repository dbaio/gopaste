<script lang="ts">
  import Bug from '@lucide/svelte/icons/bug';
  import Ellipsis from '@lucide/svelte/icons/ellipsis';
  import GitFork from '@lucide/svelte/icons/git-fork';
  import Monitor from '@lucide/svelte/icons/monitor';
  import Moon from '@lucide/svelte/icons/moon';
  import ShieldCheck from '@lucide/svelte/icons/shield-check';
  import SquareTerminal from '@lucide/svelte/icons/square-terminal';
  import Star from '@lucide/svelte/icons/star';
  import Sun from '@lucide/svelte/icons/sun';
  import { t } from '../lib/i18n.svelte';
  import { FORK_URL, ISSUES_URL, REPO_URL } from '../lib/project';
  import { app, type Prefs } from '../lib/state.svelte';
  import Dropdown from './Dropdown.svelte';

  const themes = $derived([
    { v: 'system', label: t().themeSystem, icon: Monitor },
    { v: 'light', label: t().themeLight, icon: Sun },
    { v: 'dark', label: t().themeDark, icon: Moon },
  ] as const);
  const langs = $derived([
    { v: 'auto', label: t().langAuto },
    { v: 'en', label: 'English' },
    { v: 'pt', label: 'Português' },
  ] as const);

  function setTheme(v: Prefs['theme']) {
    app.prefs.theme = v;
    app.savePrefs();
  }

  function setLang(v: Prefs['lang']) {
    app.prefs.lang = v;
    app.savePrefs();
  }
</script>

<Dropdown class="btn ghost icon sm" title={t().menu} width={300}>
  {#snippet button()}<Ellipsis />{/snippet}
  {#snippet children(close)}
    <div class="menu-label">{t().theme}</div>
    <div class="group">
      <div class="seg">
        {#each themes as th (th.v)}
          <button type="button" class:on={app.prefs.theme === th.v} onclick={() => setTheme(th.v)}><th.icon /> {th.label}</button>
        {/each}
      </div>
    </div>
    <div class="menu-label">{t().language}</div>
    <div class="group">
      <div class="seg">
        {#each langs as l (l.v)}
          <button type="button" class:on={app.prefs.lang === l.v} onclick={() => setLang(l.v)}>{l.label}</button>
        {/each}
      </div>
    </div>
    <div class="menu-sep"></div>
    <label class="remember">
      <input type="checkbox" class="switch" checked={app.prefs.remember} onchange={(e) => app.setRemember(e.currentTarget.checked)} />
      <span>{t().rememberLinks}<small>{t().rememberHint}</small></span>
    </label>
    <div class="menu-sep"></div>
    <a class="menu-item" href="/security" onclick={close}><ShieldCheck /> <span class="grow">{t().howItKeeps}</span></a>
    <a class="menu-item" href="/cli" onclick={close}><SquareTerminal /> <span class="grow">{t().fromTerminal}</span></a>
    <div class="menu-sep"></div>
    <a class="menu-item" href={REPO_URL} target="_blank" rel="noopener" onclick={close}><Star /> <span class="grow">{t().starOnGitHub}</span></a>
    <a class="menu-item" href={FORK_URL} target="_blank" rel="noopener" onclick={close}><GitFork /> <span class="grow">{t().forkOnGitHub}</span></a>
    <a class="menu-item" href={ISSUES_URL} target="_blank" rel="noopener" onclick={close}><Bug /> <span class="grow">{t().reportIssue}</span></a>
    {#if app.config.version}<p class="version">{app.config.app_name} {app.config.version}</p>{/if}
  {/snippet}
</Dropdown>

<style>
  .group {
    padding: 2px 6px 8px;
  }
  .group .seg {
    display: flex;
  }
  .group .seg button {
    flex: 1;
    justify-content: center;
  }
  .remember {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 6px 10px;
    font-size: 13px;
    cursor: pointer;
  }
  .remember .switch {
    flex: none;
    margin-top: 1px;
  }
  .remember small {
    display: block;
    margin-top: 2px;
    color: var(--text-3);
    font-size: 11.5px;
    line-height: 1.4;
  }
  .version {
    padding: 6px 10px 4px;
    color: var(--text-3);
    font: 11px var(--mono);
  }
</style>
