<script lang="ts">
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import Clock from '@lucide/svelte/icons/clock';
  import Eye from '@lucide/svelte/icons/eye';
  import Flame from '@lucide/svelte/icons/flame';
  import MessageSquareText from '@lucide/svelte/icons/message-square-text';
  import Paperclip from '@lucide/svelte/icons/paperclip';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import { api, ApiError } from '../lib/api';
  import { notALogin } from '../lib/fields';
  import { at, countdown } from '../lib/format';
  import { errorText, t } from '../lib/i18n.svelte';
  import { shareMessage } from '../lib/message';
  import { app } from '../lib/state.svelte';
  import type { CreatedLink } from './Composer.svelte';
  import CopyButton from './CopyButton.svelte';

  interface Props {
    link: CreatedLink;
    onnew: () => void;
  }
  let { link, onnew }: Props = $props();

  let confirming = $state(false);
  let deleting = $state(false);
  let deleted = $state(false);
  let confirmTimer: ReturnType<typeof setTimeout> | undefined;

  const shared = $derived({ ...link, views: link.max_views });
  const message = $derived(shareMessage(shared, app.prefs.sharePassword, app.now));

  function setSharePassword(on: boolean) {
    app.prefs.sharePassword = on;
    app.savePrefs();
  }

  async function destroy() {
    if (!confirming) {
      confirming = true;
      clearTimeout(confirmTimer);
      confirmTimer = setTimeout(() => (confirming = false), 4000);
      return;
    }
    deleting = true;
    try {
      await api.remove(link.id, link.manage_key);
      deleted = true;
      app.scrub(link.id);
      app.toast(t().deletedToast, 'success');
    } catch (e) {
      if (e instanceof ApiError && (e.status === 410 || e.status === 404)) {
        deleted = true;
        app.scrub(link.id);
        const state = e.data.state;
        app.toast(state === 'burned' ? t().openedDestroyed : state === 'locked' ? t().destroyedWrongPasswords : state === 'deleted' ? t().deleted : t().expired, 'info');
      } else {
        app.toast(errorText(e), 'error');
      }
    } finally {
      deleting = false;
      confirming = false;
    }
  }
</script>

<section class="created card" class:deleted>
  <div class="head">
    {#if deleted}
      <span class="badge gone"><Trash2 size={20} /></span>
      <div>
        <h1>{t().deleted}</h1>
        <p>{t().noLongerOpens}</p>
      </div>
    {:else}
      <span class="badge"><CircleCheck size={20} /></span>
      <div>
        <h1>{t().linkReady}</h1>
        <p>{app.prefs.remember ? t().linkReadyKept : t().linkReadyNotKept}</p>
      </div>
    {/if}
  </div>

  {#if !deleted}
    <div class="field">
      <label class="label" for="link">{t().link}</label>
      <div class="row">
        <input id="link" class="input mono" readonly value={link.link} {...notALogin} onfocus={(e) => e.currentTarget.select()} />
        <CopyButton text={link.link} label={t().copyLink} class="btn" toast={t().linkCopied} />
      </div>
    </div>

    {#if link.password}
      <div class="field">
        <label class="label" for="created-code">{t().password}</label>
        <div class="row">
          <input id="created-code" class="input mono" readonly value={link.password} {...notALogin} onfocus={(e) => e.currentTarget.select()} />
          <CopyButton text={link.password} label={t().copyPassword} class="btn" toast={t().passwordCopied} />
        </div>
      </div>
    {/if}

    <div class="message">
      <div class="message-head">
        <span class="label"><MessageSquareText size={15} /> {t().messageTitle}</span>
        {#if link.password}
          <label class="mini-toggle">
            <span>{t().includePassword}</span>
            <input type="checkbox" class="switch" checked={app.prefs.sharePassword} onchange={(e) => setSharePassword(e.currentTarget.checked)} />
          </label>
        {/if}
      </div>
      <pre class="preview">{message}</pre>
      {#if link.password}<p class="hint">{app.prefs.sharePassword ? t().includePasswordHint : t().separatePasswordHint}</p>{/if}
      <div>
        <CopyButton text={() => shareMessage(shared, app.prefs.sharePassword)} label={t().copyMessage} class="btn primary" toast={t().messageCopied} />
      </div>
    </div>

    <ul class="facts">
      <li><Clock size={15} /> {t().expiresAt(at(link.expires_at, app.now), countdown(link.expires_at, app.now))}</li>
      <li>
        {#if link.max_views === 1}<Flame size={15} /> {t().destroyedOnceOpened}{:else}<Eye size={15} /> {t().canBeOpenedTimes(link.max_views)}{/if}
      </li>
      {#if link.files}<li><Paperclip size={15} /> {t().filesAttached(link.files)}</li>{/if}
    </ul>
  {/if}

  <div class="actions">
    <button type="button" class="btn" onclick={onnew}><Plus /> {t().newSecret}</button>
    {#if !deleted}
      <button type="button" class="btn danger" class:confirm={confirming} disabled={deleting} onclick={destroy}>
        <Trash2 />
        {confirming ? t().clickAgainToDelete : t().deleteNow}
      </button>
    {/if}
  </div>
</section>

<style>
  .created {
    display: grid;
    gap: 18px;
    padding: 22px;
    box-shadow: var(--shadow-md);
  }
  .head {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  .badge {
    display: grid;
    flex: none;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--success-soft);
    color: var(--success);
  }
  .badge.gone {
    background: var(--bg-sunken);
    color: var(--text-3);
  }
  h1 {
    font-size: 18px;
    letter-spacing: -0.015em;
  }
  .head p {
    margin-top: 2px;
    color: var(--text-2);
  }
  .row {
    display: flex;
    gap: 8px;
  }
  .row .input {
    height: 38px;
    text-overflow: ellipsis;
  }
  .mono {
    font: 13px var(--mono);
  }
  .row :global(.btn) {
    flex: none;
    height: 38px;
  }
  .message {
    display: grid;
    gap: 8px;
    padding: 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
  }
  .message-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .message-head .label {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    margin: 0;
  }
  .message-head .label :global(svg) {
    color: var(--accent);
  }
  .mini-toggle {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    color: var(--text-2);
    font-size: 12.5px;
    cursor: pointer;
  }
  .preview {
    margin: 0;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-elev);
    color: var(--text);
    font: 12.5px/1.55 var(--mono);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 20px;
    margin: 0;
    padding: 0;
    color: var(--text-2);
    list-style: none;
  }
  .facts li {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .facts :global(svg) {
    color: var(--text-3);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    padding-top: 4px;
  }
  @media (max-width: 640px) {
    .created {
      padding: 18px 16px;
    }
    .row {
      flex-direction: column;
    }
  }
</style>
