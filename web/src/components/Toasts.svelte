<script lang="ts">
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import Info from '@lucide/svelte/icons/info';
  import X from '@lucide/svelte/icons/x';
  import { flip } from 'svelte/animate';
  import { fly } from 'svelte/transition';
  import { t } from '../lib/i18n.svelte';
  import { app } from '../lib/state.svelte';

  let el = $state<HTMLDivElement>();

  // A manual popover sits in the top layer, above any open menu.
  $effect(() => {
    if (!el) return;
    if (app.toasts.length) {
      if (el.matches(':popover-open')) el.hidePopover();
      el.showPopover();
    }
  });
</script>

<div bind:this={el} popover="manual" class="toasts" aria-live="polite">
  {#each app.toasts as toast (toast.id)}
    <div class="toast {toast.kind}" animate:flip={{ duration: 180 }} in:fly={{ y: 16, duration: 200 }} out:fly={{ y: 8, duration: 150 }}>
      {#if toast.kind === 'success'}<CircleCheck size={16} />{:else if toast.kind === 'error'}<CircleAlert size={16} />{:else}<Info size={16} />{/if}
      <span>{toast.message}</span>
      <button type="button" class="btn ghost icon xs" data-tip={t().dismiss} aria-label={t().dismiss} onclick={() => app.dismiss(toast.id)}><X /></button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    inset: auto 16px 16px auto;
    margin: 0;
    padding: 0;
    border: 0;
    background: transparent;
    overflow: visible;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 8px;
    width: min(420px, calc(100vw - 32px));
    pointer-events: none;
  }
  .toast {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    max-width: 100%;
    padding: 10px 8px 10px 12px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-elev);
    box-shadow: var(--shadow-lg);
    font-size: 13px;
    pointer-events: auto;
  }
  .toast > :global(svg) {
    flex: none;
    margin-top: 1px;
  }
  .toast span {
    flex: 1;
    overflow-wrap: anywhere;
  }
  .success > :global(svg) {
    color: var(--success);
  }
  .error > :global(svg) {
    color: var(--danger);
  }
  .info > :global(svg) {
    color: var(--accent);
  }
  @media (max-width: 640px) {
    .toasts {
      inset: auto 12px max(12px, env(safe-area-inset-bottom)) 12px;
      width: auto;
      align-items: stretch;
    }
  }
</style>
