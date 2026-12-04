<script lang="ts">
  import Check from '@lucide/svelte/icons/check';
  import Copy from '@lucide/svelte/icons/copy';
  import { copyText } from '../lib/clipboard';
  import { t } from '../lib/i18n.svelte';
  import { app } from '../lib/state.svelte';

  interface Props {
    text: string | (() => string);
    label?: string;
    title?: string;
    class?: string;
    toast?: string;
  }
  let { text, label, title, class: cls = 'btn ghost icon xs', toast }: Props = $props();
  let done = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function copy(e: MouseEvent) {
    e.stopPropagation();
    const ok = await copyText(typeof text === 'function' ? text() : text);
    if (!ok) {
      app.toast(t().copyFailed, 'error');
      return;
    }
    if (toast) app.toast(toast, 'success', 1800);
    done = true;
    clearTimeout(timer);
    timer = setTimeout(() => (done = false), 1400);
  }
</script>

<button type="button" class={cls} class:copied={done} data-tip={title ?? (label ? undefined : t().copy)} aria-label={label ?? title ?? t().copy} onclick={copy}>
  {#if done}<Check />{:else}<Copy />{/if}
  {#if label}<span>{done ? t().copied : label}</span>{/if}
</button>

<style>
  .copied:not(:global(.primary)) {
    color: var(--success) !important;
  }
</style>
