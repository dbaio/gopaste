<script lang="ts">
  // One tooltip for the whole page: any element with data-tip shows it.
  import { onMount } from 'svelte';

  const HOVER_DELAY_MS = 350;
  const GAP = 6;
  const EDGE = 8;

  let bubble = $state<HTMLDivElement>();
  let text = $state('');
  let anchor: HTMLElement | null = null;
  let showTimer: ReturnType<typeof setTimeout> | undefined;

  const tipOf = (node: EventTarget | null) =>
    node instanceof Element ? node.closest<HTMLElement>('[data-tip]') : null;

  function place() {
    if (!anchor || !bubble) return;
    const box = anchor.getBoundingClientRect();
    const tip = bubble.getBoundingClientRect();
    const viewportWidth = document.documentElement.clientWidth;
    const fitsAbove = box.top - tip.height - GAP >= EDGE;
    const top = fitsAbove ? box.top - tip.height - GAP : box.bottom + GAP;
    const centered = box.left + box.width / 2 - tip.width / 2;
    const left = Math.min(Math.max(EDGE, centered), viewportWidth - tip.width - EDGE);
    bubble.style.top = `${top}px`;
    bubble.style.left = `${left}px`;
  }

  function show(target: HTMLElement) {
    if (!bubble) return;
    anchor = target;
    text = target.dataset.tip ?? '';
    if (!text) return hide();
    if (!bubble.matches(':popover-open')) bubble.showPopover();
    // The new text must be in the DOM before it is measured.
    queueMicrotask(place);
  }

  function hide() {
    clearTimeout(showTimer);
    anchor = null;
    if (bubble?.matches(':popover-open')) bubble.hidePopover();
  }

  onMount(() => {
    function onpointerover(e: PointerEvent) {
      if (e.pointerType === 'touch') return;
      const target = tipOf(e.target);
      if (target === anchor) return;
      clearTimeout(showTimer);
      if (!target) return hide();
      if (anchor) return show(target);
      showTimer = setTimeout(() => show(target), HOVER_DELAY_MS);
    }

    function onpointerout(e: PointerEvent) {
      const leaving = tipOf(e.target);
      if (leaving && leaving.contains(e.relatedTarget as Node | null)) return;
      if (!tipOf(e.relatedTarget)) hide();
    }

    function onfocusin(e: FocusEvent) {
      const target = tipOf(e.target);
      if (target?.matches(':focus-visible')) show(target);
    }

    function onfocusout(e: FocusEvent) {
      if (tipOf(e.target) === anchor && !anchor?.matches(':hover')) hide();
    }

    function onkeydown(e: KeyboardEvent) {
      if (e.key === 'Escape') hide();
    }

    // Follows changes of text (e.g. "click again to delete") and buttons that go away.
    const watcher = new MutationObserver(() => {
      if (!anchor) return;
      if (!anchor.isConnected) return hide();
      if (anchor.dataset.tip !== text) show(anchor);
    });
    watcher.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-tip'] });

    document.addEventListener('pointerover', onpointerover);
    document.addEventListener('pointerout', onpointerout);
    document.addEventListener('focusin', onfocusin);
    document.addEventListener('focusout', onfocusout);
    document.addEventListener('keydown', onkeydown);
    addEventListener('scroll', hide, true);
    addEventListener('resize', hide);
    return () => {
      watcher.disconnect();
      document.removeEventListener('pointerover', onpointerover);
      document.removeEventListener('pointerout', onpointerout);
      document.removeEventListener('focusin', onfocusin);
      document.removeEventListener('focusout', onfocusout);
      document.removeEventListener('keydown', onkeydown);
      removeEventListener('scroll', hide, true);
      removeEventListener('resize', hide);
    };
  });
</script>

<div bind:this={bubble} popover="manual" class="tooltip" role="tooltip">{text}</div>

<style>
  .tooltip {
    position: fixed;
    inset: auto;
    margin: 0;
    max-width: 240px;
    padding: 5px 8px;
    border: 0;
    border-radius: var(--radius-xs);
    background: light-dark(#1d2027, #e9ebef);
    color: light-dark(#ffffff, #14161b);
    font: 500 12px/1.35 var(--font);
    box-shadow: var(--shadow-md);
    pointer-events: none;
    white-space: normal;
    text-align: center;
  }
  .tooltip:popover-open {
    animation: tip-in 120ms ease-out;
  }
  @keyframes tip-in {
    from {
      opacity: 0;
      transform: translateY(2px);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .tooltip:popover-open {
      animation: none;
    }
  }
</style>
