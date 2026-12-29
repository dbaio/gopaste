<script lang="ts">
  // /s/<id>#<key>: a secret someone shared. Looking it up spends nothing;
  // only the Reveal button uses up a view, so chat link previews and mail
  // scanners, which merely load the page, can't burn it. Once it is read, the
  // recipient can delete it rather than leave it to expire.
  import type { LucideIcon } from '@lucide/svelte';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import Download from '@lucide/svelte/icons/download';
  import Eye from '@lucide/svelte/icons/eye';
  import EyeOff from '@lucide/svelte/icons/eye-off';
  import FileIcon from '@lucide/svelte/icons/file';
  import Flame from '@lucide/svelte/icons/flame';
  import KeyRound from '@lucide/svelte/icons/key-round';
  import Link2Off from '@lucide/svelte/icons/link-2-off';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import LockKeyhole from '@lucide/svelte/icons/lock-keyhole';
  import LockKeyholeOpen from '@lucide/svelte/icons/lock-keyhole-open';
  import Paperclip from '@lucide/svelte/icons/paperclip';
  import SearchX from '@lucide/svelte/icons/search-x';
  import ServerOff from '@lucide/svelte/icons/server-off';
  import ShieldAlert from '@lucide/svelte/icons/shield-alert';
  import ShieldX from '@lucide/svelte/icons/shield-x';
  import Timer from '@lucide/svelte/icons/timer';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import WrapText from '@lucide/svelte/icons/wrap-text';
  import { onMount } from 'svelte';
  import CopyButton from './components/CopyButton.svelte';
  import Notice from './components/Notice.svelte';
  import Toasts from './components/Toasts.svelte';
  import TopBar from './components/TopBar.svelte';
  import { api, ApiError, isID } from './lib/api';
  import {
    MANIFEST_AAD,
    accessKey,
    canEncrypt,
    decodeKey,
    decodeManifest,
    deriveKeys,
    fileAAD,
    fromB64,
    open,
    toB64url,
    type Bytes,
    type FileInfo,
  } from './lib/crypto';
  import { cssMask, maskedType, notALogin } from './lib/fields';
  import { at, browser, bytes, countdown } from './lib/format';
  import { errorText, t } from './lib/i18n.svelte';
  import { app } from './lib/state.svelte';
  import type { SecretInfo, Status } from './lib/types';

  type ProblemKind = 'notFound' | 'unreachable' | 'https' | 'incomplete';
  interface Content {
    text: string;
    mask: boolean;
    files: (FileInfo & { data: Bytes })[];
    views: number;
    max_views: number;
    burned: boolean;
  }

  const id = location.pathname.slice('/s/'.length);
  let seed: Bytes | null = decodeKey(location.hash.slice(1));

  let phase = $state<'loading' | 'ready' | 'opening' | 'revealed' | 'ended' | 'problem'>('loading');
  let info = $state<SecretInfo | null>(null);
  let problem = $state<ProblemKind | null>(null);
  let problemDetail = $state('');
  let password = $state('');
  let showPassword = $state(false);
  let pwError = $state('');
  let content = $state<Content | null>(null);
  let shown = $state(false);
  let pwInput = $state<HTMLInputElement>();
  // What opened it, kept to delete it: the proofs, not the key.
  let proofs: { access: string; password?: string } | null = null;
  let confirming = $state(false);
  let deleting = $state(false);
  let deleted = $state(false);
  let confirmTimer: ReturnType<typeof setTimeout> | undefined;

  const left = $derived(info ? info.max_views - info.views : 0);
  const expired = $derived(!!info && phase === 'ready' && Date.parse(info.expires_at) <= app.now);
  const canDelete = $derived(!!content && !content.burned && !deleted && !!info && Date.parse(info.expires_at) > app.now);

  const problems: Record<ProblemKind, () => { icon: LucideIcon; title: string; body: string }> = {
    notFound: () => ({ icon: SearchX, title: t().nothingHere, body: t().nothingHereBody }),
    unreachable: () => ({ icon: ServerOff, title: t().cantReach, body: problemDetail }),
    https: () => ({ icon: ShieldAlert, title: t().needsHttps, body: t().needsHttpsOpen }),
    incomplete: () => ({ icon: Link2Off, title: t().incompleteLink, body: t().incompleteLinkBody }),
  };

  function fail(e: unknown) {
    if (e instanceof ApiError && e.status === 404) problem = 'notFound';
    else {
      problem = 'unreachable';
      problemDetail = errorText(e);
    }
    phase = 'problem';
  }

  async function lookup() {
    if (!seed) return;
    info = await api.info(id, { access: toB64url(await accessKey(seed)) });
    phase = info.status === 'active' ? 'ready' : 'ended';
  }

  onMount(() => {
    void app.loadConfig();
    if (!canEncrypt()) {
      problem = 'https';
      phase = 'problem';
    } else if (!isID(id) || !seed) {
      problem = 'incomplete';
      phase = 'problem';
    } else {
      lookup().catch(fail);
    }
  });

  $effect(() => {
    document.title = t().secretTitle(app.config.app_name);
  });

  $effect(() => {
    if (phase === 'ready' && info?.password) pwInput?.focus();
  });

  async function reveal(e: SubmitEvent) {
    e.preventDefault();
    if (!seed || !info || phase !== 'ready') return;
    if (info.password && !password) {
      pwError = t().enterPassword;
      pwInput?.focus();
      return;
    }
    phase = 'opening';
    pwError = '';
    try {
      const keys = await deriveKeys(seed, info.password ? password : '');
      const access = toB64url(keys.access);
      const proof = keys.password ? toB64url(keys.password) : undefined;
      const res = await api.open(id, access, proof);
      const manifest = decodeManifest(await open(keys, fromB64(res.manifest), MANIFEST_AAD));
      const files = await Promise.all((manifest.files ?? []).map(async (f, i) => ({ ...f, data: await open(keys, fromB64(res.files[i] ?? ''), fileAAD(i)) })));
      content = { text: manifest.text, mask: !!manifest.mask, files, views: res.views, max_views: res.max_views, burned: res.burned };
      proofs = res.burned ? null : { access, password: proof };
      phase = 'revealed';
      // The key leaves the address bar and the browser's history.
      seed = null;
      password = '';
      history.replaceState(null, '', location.pathname);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        phase = 'ready';
        const tries = err.data.attempts_left;
        pwError = err.data.password_required ? t().enterPassword : typeof tries === 'number' ? t().wrongPasswordLeft(tries) : t().wrongPassword;
        password = '';
        return;
      }
      if (err instanceof ApiError && err.status === 410) {
        try {
          await lookup();
        } catch {
          info = { ...info, status: (err.data.state as Status) ?? 'burned', ended_at: new Date().toISOString() };
          phase = 'ended';
        }
        return;
      }
      fail(err);
    }
  }

  async function destroy() {
    if (!proofs || deleting) return;
    if (!confirming) {
      confirming = true;
      clearTimeout(confirmTimer);
      confirmTimer = setTimeout(() => (confirming = false), 4000);
      return;
    }
    deleting = true;
    try {
      await api.burn(id, proofs.access, proofs.password);
      deleted = true;
      proofs = null;
      app.toast(t().deletedToast, 'success');
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.status === 410)) {
        // Used up, deleted or expired meanwhile: gone all the same.
        deleted = true;
        proofs = null;
      } else {
        app.toast(errorText(e), 'error');
      }
    } finally {
      deleting = false;
      confirming = false;
    }
  }

  function save(name: string, data: BlobPart) {
    // Always as a download: a file a stranger sent never renders on this site.
    const url = URL.createObjectURL(new Blob([data], { type: 'application/octet-stream' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = name || 'file';
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 30_000);
  }

  function toggleWrap() {
    app.prefs.wrap = !app.prefs.wrap;
    app.savePrefs();
  }

  function endedNotice(i: SecretInfo): { icon: LucideIcon; title: string; body: string } {
    const m = t();
    const moment = i.ended_at ? at(i.ended_at, app.now) : m.earlier;
    switch (i.status) {
      case 'burned':
        return { icon: Flame, title: m.alreadyOpened, body: m.alreadyOpenedBody(moment) };
      case 'deleted':
        return {
          icon: Trash2,
          title: m.deleted,
          body: i.deleted_by === 'recipient' ? m.deletedByRecipientBody(moment) : m.deletedBySenderBody(moment),
        };
      default:
        return { icon: ShieldX, title: m.destroyed, body: m.lockedBody(moment) };
    }
  }
</script>

<div class="page">
  <TopBar newButton />
  <main>
    {#if phase === 'loading'}
      <div class="loading"><LoaderCircle class="spin" size={22} /></div>
    {:else if phase === 'problem' && problem}
      {@const p = problems[problem]()}
      <Notice icon={p.icon} title={p.title}>{p.body}</Notice>
    {:else if expired}
      <Notice icon={SearchX} title={t().expired}>{t().expiredBody}</Notice>
    {:else if phase === 'ended' && info && info.status !== 'active'}
      {@const e = endedNotice(info)}
      <Notice icon={e.icon} title={e.title}>
        {e.body}
        {#if info.last_view?.ip}
          <span class="opened-from" title={info.last_view.user_agent}>{t().openedFrom(info.last_view.ip, browser(info.last_view.user_agent))}</span>
        {/if}
      </Notice>
    {:else if (phase === 'ready' || phase === 'opening') && info}
      <section class="gate card">
        <span class="badge"><LockKeyhole size={22} /></span>
        <h1>{t().sharedWithYou}</h1>
        <p class="lead">
          {#if left === 1}
            <strong>{t().destroyedWhenOpened}</strong>{t().destroyedWhenOpenedTail}
          {:else}
            {t().canBeOpenedMore(left)}
          {/if}
        </p>
        <ul class="facts">
          <li><Timer size={15} /> {t().expiresIn(countdown(info.expires_at, app.now))}</li>
          {#if info.files}<li><Paperclip size={15} /> {t().files(info.files)}</li>{/if}
          {#if info.password}<li><KeyRound size={15} /> {t().passwordProtected}</li>{/if}
        </ul>
        <form onsubmit={reveal}>
          {#if info.password}
            <div class="field">
              <label for="lock-code" class="label">{t().password}</label>
              <div class="pw">
                <input
                  id="lock-code"
                  bind:this={pwInput}
                  class="input"
                  class:conceal={!showPassword && cssMask}
                  type={maskedType(showPassword)}
                  bind:value={password}
                  spellcheck="false"
                  autocapitalize="off"
                  disabled={phase === 'opening'}
                  {...notALogin}
                />
                <button type="button" class="btn ghost icon xs" data-tip={showPassword ? t().hidePassword : t().showPassword} aria-label={showPassword ? t().hidePassword : t().showPassword} onclick={() => (showPassword = !showPassword)}>
                  {#if showPassword}<EyeOff />{:else}<Eye />{/if}
                </button>
              </div>
            </div>
          {/if}
          {#if pwError}<p class="error" role="alert"><CircleAlert size={15} /> {pwError}</p>{/if}
          <button type="submit" class="btn primary lg" disabled={phase === 'opening'}>
            {#if phase === 'opening'}<LoaderCircle class="spin" /> {t().decrypting}{:else}<LockKeyholeOpen /> {t().reveal}{/if}
          </button>
        </form>
        <p class="hint">{t().revealHint}</p>
      </section>
    {:else if phase === 'revealed' && content}
      <section class="secret">
        {#if content.text}
          <div class="text card">
            <header>
              <h1><LockKeyholeOpen size={16} /> {t().secret}</h1>
              <div class="tools">
                {#if content.mask}
                  <button type="button" class="btn ghost sm" onclick={() => (shown = !shown)}>
                    {#if shown}<EyeOff /> {t().hide}{:else}<Eye /> {t().show}{/if}
                  </button>
                {/if}
                <button type="button" class="btn ghost icon sm" class:on={app.prefs.wrap} data-tip={t().wrapLines} aria-label={t().wrapLines} aria-pressed={app.prefs.wrap} onclick={toggleWrap}><WrapText /></button>
                <button type="button" class="btn ghost icon sm" data-tip={t().downloadAsFile} aria-label={t().downloadAsFile} onclick={() => save('secret.txt', content!.text)}><Download /></button>
                <CopyButton text={content.text} label={t().copy} class="btn sm" toast={canDelete ? t().copiedDeleteHint : t().copied} />
              </div>
            </header>
            {#if content.mask && !shown}
              <button type="button" class="masked" onclick={() => (shown = true)}>
                <span aria-hidden="true">{'•'.repeat(Math.min(24, Math.max(8, content.text.length)))}</span>
                <span class="hint"><Eye size={14} /> {t().hiddenBySender}</span>
              </button>
            {:else}
              <pre class="code" class:wrap={app.prefs.wrap}>{content.text}</pre>
            {/if}
          </div>
        {/if}
        {#if content.files.length}
          <ul class="files card">
            {#each content.files as f, i (i)}
              <li>
                <FileIcon size={16} />
                <span class="fname" title={f.name}>{f.name || `file-${i + 1}`}</span>
                <span class="muted">{bytes(f.data.length)}</span>
                <button type="button" class="btn sm" onclick={() => save(f.name, f.data)}><Download /> {t().download}</button>
              </li>
            {/each}
          </ul>
        {/if}
        {#if content.burned || deleted}
          <p class="after burned">
            {#if deleted}<Trash2 size={16} />{:else}<Flame size={16} />{/if}
            <span>{deleted ? t().afterDeleted : t().afterBurned} <strong>{t().afterBurnedStrong}</strong></span>
          </p>
        {:else}
          <div class="after">
            <Eye size={16} />
            <div class="after-body">
              <p>{t().afterViewsLeft(content.max_views - content.views, info ? at(info.expires_at, app.now) : '')}</p>
              {#if canDelete}
                <p class="advice">{t().deleteAdvice}</p>
                <div>
                  <button type="button" class="btn danger sm" class:confirm={confirming} disabled={deleting} onclick={destroy}>
                    <Trash2 />
                    {confirming ? t().clickAgainToDelete : t().deleteNow}
                  </button>
                </div>
              {/if}
            </div>
          </div>
        {/if}
      </section>
    {/if}
  </main>
</div>
<Toasts />

<style>
  main :global(.notice) {
    margin: 40px auto 0;
  }
  .opened-from {
    display: block;
    margin-top: 12px;
    color: var(--text);
    font-size: 13px;
  }
  .loading {
    display: grid;
    place-items: center;
    padding: 80px 0;
    color: var(--text-3);
  }
  .gate {
    display: grid;
    justify-items: center;
    gap: 12px;
    max-width: 480px;
    margin: 32px auto 0;
    padding: 32px 28px 26px;
    text-align: center;
    box-shadow: var(--shadow-md);
  }
  .badge {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 14px;
    background: var(--accent-soft);
    color: var(--accent-strong);
  }
  .gate h1 {
    font-size: 19px;
    letter-spacing: -0.015em;
  }
  .lead {
    color: var(--text-2);
  }
  .lead strong {
    color: var(--text);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px 16px;
    margin: 0;
    padding: 0;
    color: var(--text-2);
    font-size: 13px;
    list-style: none;
  }
  .facts li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .facts :global(svg) {
    color: var(--text-3);
  }
  form {
    display: grid;
    gap: 12px;
    width: 100%;
    margin-top: 8px;
    text-align: left;
  }
  .pw {
    position: relative;
  }
  .pw .input {
    height: 40px;
    padding-right: 40px;
    font-family: var(--mono);
  }
  .pw .btn {
    position: absolute;
    top: 50%;
    right: 6px;
    transform: translateY(-50%);
  }
  .error {
    display: flex;
    align-items: center;
    gap: 7px;
    color: var(--danger);
    font-size: 13px;
  }
  .error :global(svg) {
    flex: none;
  }
  form .btn.primary {
    width: 100%;
  }

  .secret {
    display: grid;
    gap: 14px;
  }
  .text {
    overflow: hidden;
    box-shadow: var(--shadow-sm);
  }
  .text header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 8px 8px 8px 16px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-sunken);
  }
  .text h1 {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: 13.5px;
    font-weight: 650;
  }
  .text h1 :global(svg) {
    color: var(--success);
  }
  .tools {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .code {
    max-height: 60vh;
    font-size: 13px;
  }
  .masked {
    display: grid;
    justify-items: start;
    gap: 6px;
    width: 100%;
    padding: 16px;
    border: 0;
    background: transparent;
    color: var(--text-2);
    font: 15px/1 var(--mono);
    letter-spacing: 0.1em;
    text-align: left;
    cursor: pointer;
  }
  .masked .hint {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-family: var(--font);
    letter-spacing: 0;
  }
  .files {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .files li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 10px 10px 14px;
  }
  .files li + li {
    border-top: 1px solid var(--border);
  }
  .files li > :global(svg) {
    flex: none;
    color: var(--text-3);
  }
  .fname {
    flex: 1;
    overflow: hidden;
    font-weight: 550;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .after {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 12px 14px;
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
    color: var(--text-2);
    font-size: 13px;
  }
  .after :global(svg) {
    flex: none;
    margin-top: 1px;
  }
  .after-body {
    display: grid;
    gap: 8px;
  }
  .advice {
    color: var(--text);
  }
  .after.burned {
    background: var(--warning-soft);
  }
  .after.burned :global(svg) {
    color: var(--warning);
  }
  @media (max-width: 640px) {
    .gate {
      margin-top: 8px;
      padding: 26px 18px 22px;
    }
    .text header {
      flex-wrap: wrap;
    }
  }
</style>
