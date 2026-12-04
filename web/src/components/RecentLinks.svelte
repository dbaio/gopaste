<script lang="ts">
  // The links this browser made, checked on with their manage keys: whether
  // they were opened, when and from where. While one can still be opened, and
  // if the user lets this browser remember them, its link and password can be
  // copied again; they are forgotten as soon as it is used up, deleted or
  // expires.
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import History from '@lucide/svelte/icons/history';
  import KeyRound from '@lucide/svelte/icons/key-round';
  import Paperclip from '@lucide/svelte/icons/paperclip';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import X from '@lucide/svelte/icons/x';
  import { onMount } from 'svelte';
  import { SvelteMap } from 'svelte/reactivity';
  import { api, ApiError } from '../lib/api';
  import { at, browser, countdown, when } from '../lib/format';
  import { errorText, t } from '../lib/i18n.svelte';
  import { shareMessage } from '../lib/message';
  import { app } from '../lib/state.svelte';
  import type { RecentEntry, SecretInfo } from '../lib/types';
  import CopyButton from './CopyButton.svelte';

  const REFRESH_MS = 20_000;

  type Known = SecretInfo | 'expired' | 'error';
  const infos = new SvelteMap<string, Known>();
  let open = $state<string | null>(null);
  let confirming = $state<string | null>(null);
  let confirmTimer: ReturnType<typeof setTimeout> | undefined;

  async function refresh(r: RecentEntry) {
    try {
      const info = await api.info(r.id, { manage: r.manage_key });
      infos.set(r.id, info);
      if (info.status !== 'active') app.scrub(r.id);
    } catch (e) {
      const gone = e instanceof ApiError && e.status === 404;
      infos.set(r.id, gone ? 'expired' : 'error');
      if (gone) app.scrub(r.id);
    }
  }

  function refreshAll() {
    if (document.visibilityState !== 'visible') return;
    for (const r of app.recent) {
      const known = infos.get(r.id);
      // An ended secret doesn't change any more; an expired one is gone.
      if (known === 'expired' || (typeof known === 'object' && known.status !== 'active')) continue;
      void refresh(r);
    }
  }

  // The first look at each link comes from the $effect below.
  onMount(() => {
    const timer = setInterval(refreshAll, REFRESH_MS);
    addEventListener('focus', refreshAll);
    return () => {
      clearInterval(timer);
      removeEventListener('focus', refreshAll);
    };
  });

  // A link made a moment ago in this tab or another one.
  $effect(() => {
    for (const r of app.recent) if (!infos.has(r.id)) void refresh(r);
  });

  async function destroy(r: RecentEntry) {
    if (confirming !== r.id) {
      confirming = r.id;
      clearTimeout(confirmTimer);
      confirmTimer = setTimeout(() => (confirming = null), 4000);
      return;
    }
    confirming = null;
    try {
      await api.remove(r.id, r.manage_key);
      app.toast(t().deletedToast, 'success');
    } catch (e) {
      if (!(e instanceof ApiError && (e.status === 404 || e.status === 410))) app.toast(errorText(e), 'error');
    }
    void refresh(r);
  }

  function statusOf(r: RecentEntry, now: number): { text: string; tone: string } {
    const m = t();
    const i = infos.get(r.id);
    if (i === undefined) return { text: '…', tone: '' };
    if (i === 'error') return { text: m.unknown, tone: '' };
    if (i === 'expired' || Date.parse(r.expires_at) <= now) return { text: m.expired, tone: '' };
    switch (i.status) {
      case 'active':
        return i.views === 0 ? { text: m.notOpenedYet, tone: 'warn' } : { text: m.openedOf(i.views, i.max_views), tone: 'ok' };
      case 'burned':
        return { text: i.max_views === 1 ? m.openedDestroyed : m.openedNDestroyed(i.max_views), tone: 'ok' };
      case 'deleted':
        return i.deleted_by === 'recipient' ? { text: m.deletedByRecipient, tone: 'ok' } : { text: m.deletedByYou, tone: '' };
      case 'locked':
        return { text: m.destroyedWrongPasswords, tone: 'bad' };
    }
  }

  function endedText(info: SecretInfo, now: number): string {
    const m = t();
    const moment = info.ended_at ? at(info.ended_at, now) : m.earlier;
    switch (info.status) {
      case 'burned':
        return m.endedBurned(moment);
      case 'deleted':
        return info.deleted_by === 'recipient' ? m.endedDeletedByRecipient(moment) : m.endedDeletedByYou(moment);
      default:
        return m.endedLocked(moment);
    }
  }

  function message(r: RecentEntry, info: SecretInfo | null): string {
    const views = info ? info.max_views - info.views : r.max_views;
    return shareMessage({ link: r.link ?? '', password: r.pw, label: r.label, files: r.files, views, expires_at: r.expires_at }, app.prefs.sharePassword);
  }
</script>

{#if app.recent.length}
  <section class="recent">
    <header>
      <h2><History size={16} /> {t().yourLinks}</h2>
      <span class="hint grow">{t().yourLinksHint}</span>
      <button type="button" class="btn ghost xs" onclick={() => app.forgetAll()}>{t().clearList}</button>
    </header>
    <ul class="card">
      {#each app.recent as r (r.id)}
        {@const i = infos.get(r.id)}
        {@const info = typeof i === 'object' ? i : null}
        {@const st = statusOf(r, app.now)}
        {@const live = info?.status === 'active' && Date.parse(r.expires_at) > app.now}
        <li class:expanded={open === r.id}>
          <div class="row">
            <button type="button" class="main" aria-expanded={open === r.id} onclick={() => (open = open === r.id ? null : r.id)}>
              <span class="title">
                <span class="name" class:untitled={!r.label}>{r.label || t().untitled}</span>
                <span class="meta">
                  {when(r.created_at, app.now)}
                  {#if r.files}<span title={t().files(r.files)}><Paperclip size={12} />{r.files}</span>{/if}
                  {#if r.password}<span title={t().passwordProtected}><KeyRound size={12} /></span>{/if}
                  {#if live}<span>{t().expiresInShort(countdown(r.expires_at, app.now))}</span>{/if}
                </span>
              </span>
              <span class="chip {st.tone}">{st.text}</span>
              <ChevronDown size={16} class="chev" />
            </button>
            {#if live && r.link}
              <CopyButton text={r.link} title={t().copyLink} class="btn ghost icon sm" toast={t().linkCopied} />
            {/if}
            {#if live}
              <button type="button" class="btn ghost icon sm danger" class:confirm={confirming === r.id} data-tip={confirming === r.id ? t().clickAgainToDelete : t().deleteNow} aria-label={t().deleteNow} onclick={() => destroy(r)}><Trash2 /></button>
            {:else}
              <button type="button" class="btn ghost icon sm" data-tip={t().removeFromList} aria-label={t().removeFromList} onclick={() => app.forget(r.id)}><X /></button>
            {/if}
          </div>
          {#if open === r.id}
            <div class="details">
              {#if live && r.link}
                <div class="share">
                  <CopyButton text={() => message(r, info)} label={t().copyMessage} class="btn sm primary" toast={t().messageCopied} />
                  <CopyButton text={r.link} label={t().copyLink} class="btn sm" toast={t().linkCopied} />
                  {#if r.pw}<CopyButton text={r.pw} label={t().copyPassword} class="btn sm" toast={t().passwordCopied} />{/if}
                </div>
              {:else if live}
                <p class="hint">{t().linkNotKept}</p>
              {/if}
              {#if info}
                <p>
                  {t().canBeOpenedUntil(info.max_views, at(info.expires_at, app.now))}
                  {#if info.status !== 'active'}{endedText(info, app.now)}{/if}
                  {#if info.failed_attempts}<span class="warn-text">{t().wrongPasswordsTried(info.failed_attempts)}</span>{/if}
                </p>
                {#if info.log?.length}
                  <table>
                    <thead><tr><th>{t().colOpened}</th><th>{t().colFrom}</th><th>{t().colWith}</th></tr></thead>
                    <tbody>
                      {#each info.log as v, k (k)}
                        <tr>
                          <td>{when(v.at, app.now)}</td>
                          <td class="mono">{v.ip || '—'}</td>
                          <td title={v.user_agent}>{browser(v.user_agent) || '—'}</td>
                        </tr>
                      {/each}
                    </tbody>
                  </table>
                  {#if !app.config.view_log}<p class="hint">{t().noViewLog}</p>{/if}
                {:else}
                  <p class="hint">{t().nobodyOpened}</p>
                {/if}
              {:else if i === 'expired'}
                <p class="hint">{t().expiredGone}</p>
              {:else}
                <p class="hint">{t().couldNotReach}</p>
              {/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .recent {
    display: grid;
    gap: 10px;
    margin-top: 40px;
  }
  header {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 2px;
  }
  h2 {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: 14px;
    font-weight: 650;
  }
  h2 :global(svg) {
    color: var(--text-3);
  }
  .grow {
    flex: 1;
  }
  ul {
    margin: 0;
    padding: 0;
    overflow: hidden;
    list-style: none;
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 4px;
    padding-right: 8px;
  }
  .main {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 10px;
    min-width: 0;
    padding: 10px 6px 10px 14px;
    border: 0;
    background: transparent;
    text-align: left;
    cursor: pointer;
  }
  .row:hover {
    background: var(--bg-hover);
  }
  .title {
    display: grid;
    flex: 1;
    gap: 1px;
    min-width: 0;
  }
  .name {
    overflow: hidden;
    font-weight: 550;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name.untitled {
    color: var(--text-2);
    font-weight: 450;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    color: var(--text-3);
    font-size: 12px;
  }
  .meta span {
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }
  .main :global(.chev) {
    flex: none;
    color: var(--text-3);
    transition: transform 0.15s;
  }
  .expanded .main :global(.chev) {
    transform: rotate(180deg);
  }
  .details {
    display: grid;
    gap: 10px;
    padding: 2px 14px 14px;
    color: var(--text-2);
    font-size: 13px;
  }
  .share {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .warn-text {
    color: var(--warning);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
  }
  th {
    padding: 4px 8px 4px 0;
    color: var(--text-3);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-align: left;
    text-transform: uppercase;
  }
  td {
    padding: 5px 8px 5px 0;
    border-top: 1px solid var(--border);
    vertical-align: top;
  }
  .confirm {
    color: #fff !important;
  }
  @media (max-width: 640px) {
    header .hint {
      display: none;
    }
    header {
      justify-content: space-between;
    }
  }
</style>
