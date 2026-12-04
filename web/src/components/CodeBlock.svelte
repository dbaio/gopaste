<script lang="ts">
  // Commands to copy: a block of shell, with a copy button. Comments stay out
  // of what is copied: zsh, the macOS shell, doesn't take them as comments
  // when typed or pasted, unless interactive_comments is set. A comment after
  // a command is two spaces and "# ", so a link's # is never one.
  import { t } from '../lib/i18n.svelte';
  import CopyButton from './CopyButton.svelte';

  interface Props {
    code: string;
    label?: string;
  }
  let { code, label }: Props = $props();

  const isComment = (l: string) => /^\s*#/.test(l);
  const lines = $derived(code.split('\n'));
  const runnable = $derived(
    code
      .split('\n')
      .filter((l) => !/^\s*#/.test(l))
      .map((l) => l.replace(/\s{2,}# .*$/, ''))
      .join('\n')
      .trim(),
  );
</script>

<div class="block">
  {#if label}<span class="lang">{label}</span>{/if}
  <pre>{#each lines as l, i (i)}<span class:comment={isComment(l)}>{l}</span>{i < lines.length - 1 ? '\n' : ''}{/each}</pre>
  <div class="copy"><CopyButton text={runnable} title={t().copy} toast={t().copied} /></div>
</div>

<style>
  .block {
    position: relative;
    min-width: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
  }
  pre {
    margin: 0;
    padding: 12px 44px 12px 14px;
    overflow-x: auto;
    color: var(--text);
    font: 12.5px/1.6 var(--mono);
    white-space: pre;
  }
  .comment {
    color: var(--text-3);
  }
  .lang {
    position: absolute;
    top: -9px;
    left: 10px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--bg);
    color: var(--text-3);
    font-size: 11px;
    font-weight: 600;
  }
  .copy {
    position: absolute;
    top: 7px;
    right: 7px;
  }
</style>
