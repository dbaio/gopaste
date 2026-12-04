// The message to paste in a chat with a link: what it is, the link, the
// password if the sender wants it there, until when it works, and what to do
// once it is read.
import { remaining, whenShort } from './format';
import { t } from './i18n.svelte';

export interface Shared {
  link: string;
  password?: string;
  label: string;
  files: number;
  views: number; // how many times it can still be opened
  expires_at: string;
}

export function shareMessage(s: Shared, withPassword: boolean, now = Date.now()): string {
  const m = t();
  const intro = (s.label ? m.msgIntroLabel(s.label) : m.msgIntro) + (s.files ? m.msgWithFiles(s.files) : '');
  const left = remaining(s.expires_at, now);
  const until = whenShort(s.expires_at, now);
  const lines = [intro, s.link];
  if (withPassword && s.password) lines.push(m.msgPassword(s.password));
  lines.push(s.views === 1 ? m.msgExpiresOnce(left, until) : m.msgExpiresMany(left, until, s.views));
  lines.push(s.views === 1 ? m.msgAfterOnce : m.msgAfterMany);
  return lines.join('\n');
}
