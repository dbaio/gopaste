<script lang="ts" module>
  /** What the composer hands over once the server has the secret. */
  export interface CreatedLink {
    link: string; // with the key
    id: string;
    manage_key: string;
    expires_at: string;
    max_views: number;
    files: number;
    password: string; // "" = none
    label: string;
  }
</script>

<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import Eye from '@lucide/svelte/icons/eye';
  import EyeOff from '@lucide/svelte/icons/eye-off';
  import FileIcon from '@lucide/svelte/icons/file';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import LockKeyhole from '@lucide/svelte/icons/lock-keyhole';
  import Paperclip from '@lucide/svelte/icons/paperclip';
  import RotateCw from '@lucide/svelte/icons/rotate-cw';
  import X from '@lucide/svelte/icons/x';
  import { api } from '../lib/api';
  import { MANIFEST_AAD, deriveKeys, encodeManifest, fileAAD, newSeed, seal, toB64url } from '../lib/crypto';
  import { cssMask, maskedType, notALogin } from '../lib/fields';
  import { bytes, shortDuration } from '../lib/format';
  import { errorText, t } from '../lib/i18n.svelte';
  import { generatePassword } from '../lib/password';
  import { app } from '../lib/state.svelte';
  import CopyButton from './CopyButton.svelte';

  interface Props {
    oncreated: (link: CreatedLink) => void;
  }
  let { oncreated }: Props = $props();

  const c = $derived(app.config);
  const utf8 = new TextEncoder();

  let text = $state('');
  let files = $state<File[]>([]);
  let expires = $state(app.config.default_ttl);
  // The form starts as the server says (DEFAULT_* in its settings). A
  // password is made up ready for when it is asked for, so the creator only
  // has to pass it on.
  let views = $state(app.config.default_views);
  let usePassword = $state(app.config.default_password);
  let password = $state(generatePassword());
  let showPassword = $state(true);
  let mask = $state(app.config.default_hide_text);
  let label = $state('');
  let busy = $state(false);
  let error = $state('');
  let dragging = $state(0); // dragenter/leave nest: a counter, not a flag
  let fileInput = $state<HTMLInputElement>();
  let textarea = $state<HTMLTextAreaElement>();

  const textBytes = $derived(utf8.encode(text).length);
  const tooLong = $derived(textBytes > c.max_text_size);
  const empty = $derived(!text.trim() && files.length === 0);
  const secret = $derived(usePassword ? password : '');
  const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent);

  // The usual lifetimes up to MAX_TTL, plus the default and the maximum
  // when they are something else.
  const ttlOptions = $derived.by(() => {
    const set = new Set([300, 3600, 8 * 3600, 86400, 7 * 86400].filter((s) => s <= c.max_ttl));
    set.add(c.default_ttl);
    set.add(c.max_ttl);
    return [...set].sort((a, b) => a - b);
  });
  const viewOptions = $derived.by(() => {
    const set = new Set([1, 2, 3, 5, 10, 25, 50, 100].filter((n) => n <= c.max_views));
    set.add(c.default_views);
    set.add(c.max_views);
    return [...set].sort((a, b) => a - b);
  });

  // Not on phones: the keyboard would cover the page before it is read.
  $effect(() => {
    if (!app.touch) textarea?.focus();
  });

  function addFiles(list: Iterable<File>) {
    for (const f of list) {
      if (files.length >= c.max_files) {
        app.toast(t().atMostFiles(c.max_files), 'error');
        return;
      }
      if (f.size > c.max_file_size) {
        app.toast(t().fileTooLarge(f.name, bytes(c.max_file_size)), 'error');
        continue;
      }
      if (f.size === 0) {
        app.toast(t().fileEmpty(f.name), 'error');
        continue;
      }
      if (!files.some((x) => x.name === f.name && x.size === f.size && x.lastModified === f.lastModified)) files.push(f);
    }
  }

  const carriesFiles = (e: DragEvent) => c.max_files > 0 && !!e.dataTransfer?.types.includes('Files');

  // Dropped files are attached; dropped text lands in the text as usual.
  function ondrop(e: DragEvent) {
    dragging = 0;
    if (carriesFiles(e) && e.dataTransfer?.files.length) {
      e.preventDefault();
      addFiles(e.dataTransfer.files);
    }
  }

  // Pasting a screenshot or a copied file attaches it. Spreadsheets and word
  // processors put an image of the selection next to its text: text wins.
  function onpaste(e: ClipboardEvent) {
    const data = e.clipboardData;
    if (c.max_files > 0 && data?.files.length && !data.types.includes('text/plain')) {
      e.preventDefault();
      addFiles(data.files);
    }
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      void create();
    }
  }

  function generate() {
    password = generatePassword();
    showPassword = true;
  }

  function togglePassword() {
    usePassword = !usePassword;
    if (usePassword && !password) generate();
  }

  async function create() {
    if (busy || empty || tooLong) return;
    error = '';
    busy = true;
    try {
      const seed = newSeed();
      const keys = await deriveKeys(seed, secret);
      const manifest = encodeManifest({
        text,
        files: files.map((f) => ({ name: f.name.slice(0, 255), type: f.type.slice(0, 255) || undefined, size: f.size })),
        mask,
      });
      const form = new FormData();
      form.append('expires', String(expires));
      form.append('views', String(views));
      form.append('access', toB64url(keys.access));
      if (keys.password) form.append('password', toB64url(keys.password));
      form.append('manifest', new Blob([await seal(keys, manifest, MANIFEST_AAD)]));
      for (const [i, f] of files.entries()) {
        const data = new Uint8Array(await f.arrayBuffer());
        form.append('file', new Blob([await seal(keys, data, fileAAD(i))]));
      }

      const res = await api.create(form);
      const link = `${app.base}/s/${res.id}#${toB64url(seed)}`;
      app.addRecent({
        id: res.id,
        manage_key: res.manage_key,
        link,
        pw: secret || undefined,
        label: label.trim(),
        created_at: new Date().toISOString(),
        expires_at: res.expires_at,
        max_views: res.max_views,
        files: res.files,
        password: res.password,
      });
      oncreated({ link, id: res.id, manage_key: res.manage_key, expires_at: res.expires_at, max_views: res.max_views, files: res.files, password: secret, label: label.trim() });
    } catch (e) {
      error = errorText(e);
    } finally {
      busy = false;
    }
  }
</script>

<form
  class="composer"
  onsubmit={(e) => {
    e.preventDefault();
    void create();
  }}
>
  <div
    class="editor card"
    class:dragging={dragging > 0}
    role="group"
    aria-label={t().secret}
    ondragenter={(e) => {
      if (carriesFiles(e)) dragging++;
    }}
    ondragleave={(e) => {
      if (carriesFiles(e)) dragging = Math.max(0, dragging - 1);
    }}
    ondragover={(e) => {
      if (carriesFiles(e)) e.preventDefault();
    }}
    {ondrop}
  >
    <textarea
      bind:this={textarea}
      bind:value={text}
      class="text"
      aria-label={t().textToShare}
      placeholder={t().textPlaceholder}
      spellcheck="false"
      autocapitalize="off"
      {...notALogin}
      {onpaste}
      {onkeydown}
    ></textarea>

    {#if files.length}
      <ul class="files">
        {#each files as f, i (f.name + f.size + f.lastModified)}
          <li>
            <FileIcon size={14} />
            <span class="fname" title={f.name}>{f.name}</span>
            <span class="muted">{bytes(f.size)}</span>
            <button type="button" class="btn ghost icon xs" data-tip={t().removeFile(f.name)} aria-label={t().removeFile(f.name)} onclick={() => files.splice(i, 1)}><X /></button>
          </li>
        {/each}
      </ul>
    {/if}

    <div class="editor-bar">
      {#if c.max_files > 0}
        <button type="button" class="btn ghost sm" onclick={() => fileInput?.click()} disabled={files.length >= c.max_files}>
          <Paperclip /> {t().attachFiles}
        </button>
        <span class="hint attach-hint">{t().attachHint(c.max_files, bytes(c.max_file_size))}</span>
        <input
          bind:this={fileInput}
          type="file"
          multiple
          hidden
          onchange={(e) => {
            addFiles(e.currentTarget.files ?? []);
            e.currentTarget.value = '';
          }}
        />
      {/if}
      <span class="count" class:over={tooLong}>{bytes(textBytes)} / {bytes(c.max_text_size)}</span>
    </div>

    {#if dragging > 0}<div class="drop"><Paperclip size={20} /> {t().dropToAttach}</div>{/if}
  </div>

  <div class="options">
    <div class="field">
      <span class="label" id="expires-label">{t().expiresAfter}</span>
      <div class="seg ttl" role="radiogroup" aria-labelledby="expires-label">
        {#each ttlOptions as s (s)}
          <button type="button" role="radio" aria-checked={expires === s} class:on={expires === s} onclick={() => (expires = s)}>{shortDuration(s)}</button>
        {/each}
      </div>
    </div>

    <div class="field">
      <label class="label" for="views">{t().canBeOpened}</label>
      <select id="views" class="input" bind:value={views}>
        {#each viewOptions as n (n)}
          <option value={n}>{n === 1 ? t().viewsOnce : t().viewsMany(n)}</option>
        {/each}
      </select>
    </div>

    <div class="field">
      <div class="label-row">
        <label class="label" for="lock-code">{t().password}</label>
        <label class="mini-toggle">
          <span>{t().requirePassword}</span>
          <input type="checkbox" class="switch" checked={usePassword} onchange={togglePassword} />
        </label>
      </div>
      {#if usePassword}
        <div class="pw">
          <input
            id="lock-code"
            class="input"
            class:conceal={!showPassword && cssMask}
            type={maskedType(showPassword)}
            bind:value={password}
            spellcheck="false"
            placeholder={t().passwordPlaceholder}
            {...notALogin}
            {onkeydown}
          />
          <div class="pw-tools">
            {#if password && showPassword}<CopyButton text={password} title={t().copyPassword} />{/if}
            {#if password}
              <button type="button" class="btn ghost icon xs" data-tip={showPassword ? t().hidePassword : t().showPassword} aria-label={showPassword ? t().hidePassword : t().showPassword} onclick={() => (showPassword = !showPassword)}>
                {#if showPassword}<EyeOff />{:else}<Eye />{/if}
              </button>
            {/if}
            <button type="button" class="btn ghost icon xs" data-tip={t().generatePassword} aria-label={t().generatePassword} onclick={generate}><RotateCw /></button>
          </div>
        </div>
      {:else}
        <input id="lock-code" class="input" disabled value="" aria-label={t().password} {...notALogin} />
      {/if}
      <p class="hint">{usePassword ? t().passwordHintOn : t().passwordHintOff}</p>
    </div>

    <div class="field">
      <label class="label" for="label">{t().description} <span class="optional">{t().descriptionWhere}</span></label>
      <input id="label" class="input" bind:value={label} maxlength="80" placeholder={t().descriptionPlaceholder} {...notALogin} {onkeydown} />
      <p class="hint">{t().descriptionHint}</p>
    </div>

    <label class="toggle">
      <input type="checkbox" class="switch" bind:checked={mask} />
      <span>{t().maskLabel} <small>{t().maskHint}</small></span>
    </label>
  </div>

  {#if error}<p class="error" role="alert"><CircleAlert size={16} /> {error}</p>{/if}

  <div class="submit">
    <button class="btn primary lg" type="submit" disabled={busy || empty || tooLong || (usePassword && !password)}>
      {#if busy}<LoaderCircle class="spin" /> {t().encrypting}{:else}<LockKeyhole /> {t().createLink}{/if}
    </button>
    {#if !app.touch}<span class="hint"><kbd>{mac ? '⌘' : 'Ctrl'}</kbd> <kbd>↵</kbd></span>{/if}
  </div>
</form>

<style>
  .composer {
    display: grid;
    gap: 18px;
  }
  .editor {
    position: relative;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow: var(--shadow-sm);
    transition:
      border-color 0.12s,
      box-shadow 0.12s;
  }
  .editor:focus-within {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }
  .text {
    width: 100%;
    min-height: 220px;
    max-height: 60vh;
    padding: 14px 16px;
    border: 0;
    background: transparent;
    font: 13px/1.6 var(--mono);
    resize: vertical;
    tab-size: 2;
  }
  .text:focus {
    outline: none;
  }
  .text::placeholder {
    color: var(--text-3);
    font-family: var(--font);
    font-size: 14px;
  }
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    padding: 0 12px 10px;
    list-style: none;
  }
  .files li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    height: 30px;
    padding: 0 2px 0 9px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-sunken);
    font-size: 12.5px;
  }
  .files li :global(svg) {
    flex: none;
    color: var(--text-3);
  }
  .fname {
    overflow: hidden;
    max-width: 260px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .editor-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    padding: 6px 10px 6px 6px;
    border-top: 1px solid var(--border);
    background: var(--bg-sunken);
  }
  .count {
    margin-left: auto;
    color: var(--text-3);
    font: 11.5px var(--mono);
    white-space: nowrap;
  }
  .count.over {
    color: var(--danger);
    font-weight: 600;
  }
  .drop {
    position: absolute;
    inset: 6px;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    border: 2px dashed var(--accent);
    border-radius: 9px;
    background: color-mix(in srgb, var(--bg-elev) 85%, transparent);
    color: var(--accent-strong);
    font-weight: 600;
    pointer-events: none;
  }

  .options {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 18px 20px;
  }
  .optional {
    margin-left: 4px;
    color: var(--text-3);
    font-weight: 400;
  }
  .label-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .label-row .label {
    margin: 0;
  }
  .mini-toggle {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    color: var(--text-3);
    font-size: 12px;
    cursor: pointer;
  }
  .ttl {
    display: flex;
  }
  .ttl button {
    flex: 1;
    justify-content: center;
    height: 28px;
  }
  .pw {
    position: relative;
  }
  .pw .input {
    padding-right: 90px;
    font-family: var(--mono);
  }
  .pw-tools {
    position: absolute;
    top: 50%;
    right: 4px;
    display: flex;
    gap: 2px;
    transform: translateY(-50%);
  }
  .toggle {
    display: flex;
    grid-column: 1 / -1;
    align-items: flex-start;
    gap: 10px;
    color: var(--text-2);
    font-size: 13px;
    cursor: pointer;
  }
  .toggle .switch {
    margin-top: 1px;
  }
  .toggle small {
    display: block;
    color: var(--text-3);
    font-size: 12px;
  }

  .error {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
  }
  .error :global(svg) {
    flex: none;
  }
  .submit {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .submit kbd {
    min-width: 22px;
  }

  @media (max-width: 640px) {
    .options {
      grid-template-columns: 1fr;
    }
    .attach-hint {
      display: none;
    }
    .text {
      min-height: 180px;
    }
    .submit .btn {
      flex: 1;
    }
  }
</style>
