// Sizes, times and durations in the language in use (see i18n).
import { lang, locale } from './i18n.svelte';

/** Intl formatters, made once per locale. */
function cached<T>(make: (loc: string) => T): () => T {
  const made = new Map<string, T>();
  return () => {
    const loc = locale();
    let f = made.get(loc);
    if (!f) made.set(loc, (f = make(loc)));
    return f;
  };
}

const num = cached((loc) => new Intl.NumberFormat(loc, { maximumFractionDigits: 1 }));
const rtf = cached((loc) => new Intl.RelativeTimeFormat(loc, { numeric: 'auto' }));
const dt = cached((loc) => new Intl.DateTimeFormat(loc, { dateStyle: 'medium', timeStyle: 'short' }));
const tm = cached((loc) => new Intl.DateTimeFormat(loc, { hour: '2-digit', minute: '2-digit' }));
const dm = cached((loc) => new Intl.DateTimeFormat(loc, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }));

export function bytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ['KB', 'MB', 'GB'];
  let i = -1;
  do {
    n /= 1024;
    i++;
  } while (n >= 1024 && i < units.length - 1);
  return `${num().format(n < 10 ? n : Math.round(n))} ${units[i]}`;
}

/** "in 5 minutes", "3 hours ago" */
export function relative(iso: string, now: number): string {
  const s = Math.round((Date.parse(iso) - now) / 1000);
  const abs = Math.abs(s);
  if (abs < 45) return s >= 0 ? rtf().format(s, 'second') : rtf().format(0, 'second');
  if (abs < 3600) return rtf().format(Math.round(s / 60), 'minute');
  if (abs < 86400) return rtf().format(Math.round(s / 3600), 'hour');
  return rtf().format(Math.round(s / 86400), 'day');
}

/** Time left, for a countdown: "4:59", "2h 05m", "3d 4h", "expired" */
export function countdown(iso: string, now: number): string {
  const s = Math.floor((Date.parse(iso) - now) / 1000);
  if (s <= 0) return lang() === 'pt' ? 'expirado' : 'expired';
  if (s < 3600) return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ${String(Math.floor((s % 3600) / 60)).padStart(2, '0')}m`;
  return `${Math.floor(s / 86400)}d ${Math.floor((s % 86400) / 3600)}h`;
}

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

/** "14:05" today, "Dec 3, 2026, 14:05" on other days */
export function when(iso: string, now = Date.now()): string {
  const d = new Date(iso);
  return sameDay(d, new Date(now)) ? tm().format(d) : dt().format(d);
}
export const dateTime = (iso: string) => dt().format(new Date(iso));

/** "14:05" today, "Dec 4, 06:55" on other days: for a message read soon */
export function whenShort(iso: string, now = Date.now()): string {
  const d = new Date(iso);
  return sameDay(d, new Date(now)) ? tm().format(d) : dm().format(d);
}

/** when() to go in a sentence: "at 14:05", "on Dec 3, 2026, 14:05" (pt: "às 14:05", "em 3 de dez. de 2026 14:05") */
export function at(iso: string, now = Date.now()): string {
  const today = sameDay(new Date(iso), new Date(now));
  const w = when(iso, now);
  if (lang() === 'pt') return `${today ? 'às' : 'em'} ${w}`;
  return `${today ? 'at' : 'on'} ${w}`;
}

const units = {
  en: { minute: ['minute', 'minutes'], hour: ['hour', 'hours'], day: ['day', 'days'] },
  pt: { minute: ['minuto', 'minutos'], hour: ['hora', 'horas'], day: ['dia', 'dias'] },
} as const;

function unit(n: number, u: keyof (typeof units)['en']): string {
  const [one, many] = units[lang()][u];
  return `${n} ${n === 1 ? one : many}`;
}

/** "5 minutes", "1 hour", "7 days" */
export function duration(seconds: number): string {
  if (seconds % 86400 === 0) return unit(seconds / 86400, 'day');
  if (seconds % 3600 === 0) return unit(seconds / 3600, 'hour');
  return unit(Math.round(seconds / 60), 'minute');
}

/** "5 min", "1 hour", "8 hours", "7 days": for buttons */
export const shortDuration = (seconds: number) => duration(seconds).replace(/ (minutes?|minutos?)$/, ' min');

/** Roughly how long until iso: "8 hours", "25 minutes", "3 days" */
export function remaining(iso: string, now: number): string {
  const s = Math.max(0, (Date.parse(iso) - now) / 1000);
  if (s >= 23.5 * 3600) return unit(Math.round(s / 86400), 'day');
  if (s >= 59.5 * 60) return unit(Math.round(s / 3600), 'hour');
  return unit(Math.max(1, Math.ceil(s / 60)), 'minute');
}

/** "Firefox on Windows", "gopaste-cli", from a user agent. */
export function browser(ua = ''): string {
  if (!ua) return '';
  const cli = /^(curl|Wget|gopaste-cli|Go-http-client|python-requests|HTTPie)[/ ]?/i.exec(ua);
  if (cli) return cli[1];
  const name = /Edg\//.test(ua)
    ? 'Edge'
    : /OPR\//.test(ua)
      ? 'Opera'
      : /Firefox\//.test(ua)
        ? 'Firefox'
        : /Chrome\//.test(ua)
          ? 'Chrome'
          : /Safari\//.test(ua)
            ? 'Safari'
            : '';
  const os = /Android/.test(ua)
    ? 'Android'
    : /iPhone|iPad/.test(ua)
      ? 'iOS'
      : /Windows/.test(ua)
        ? 'Windows'
        : /Mac OS X/.test(ua)
          ? 'macOS'
          : /Linux/.test(ua)
            ? 'Linux'
            : '';
  if (!name) return ua.length > 40 ? `${ua.slice(0, 40)}…` : ua;
  if (!os) return name;
  return lang() === 'pt' ? `${name} no ${os}` : `${name} on ${os}`;
}
