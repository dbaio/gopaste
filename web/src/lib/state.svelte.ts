import { api } from './api';
import { errorText, setLang, type LangPref } from './i18n.svelte';
import { read, write } from './storage';
import type { AppConfig, RecentEntry } from './types';

export interface Prefs {
  theme: 'system' | 'light' | 'dark';
  lang: LangPref;
  wrap: boolean; // wrap long lines of a revealed secret
  remember: boolean; // keep the links (and passwords) this browser makes, until they are used up or expire
  sharePassword: boolean; // put the password in the message to copy
}

export interface Toast {
  id: number;
  message: string;
  kind: 'info' | 'success' | 'error';
}

const PREFS = 'gopaste:prefs';
const RECENT = 'gopaste:recent';
const RECENT_MAX = 30;
const RECENT_KEEP = 86_400_000; // an expired link stays listed a day longer

/** Without what opens it: the link and the password. */
const scrubbed = ({ link: _l, pw: _p, ...rest }: RecentEntry): RecentEntry => rest;

/** Drops links that expired more than a day ago, and the keys of expired ones. */
function prune(list: RecentEntry[], now = Date.now()): RecentEntry[] {
  if (!Array.isArray(list)) return [];
  return list
    .filter((r) => r?.id && Date.parse(r.expires_at) + RECENT_KEEP > now)
    .slice(0, RECENT_MAX)
    .map((r) => (Date.parse(r.expires_at) <= now ? scrubbed(r) : r));
}

function applyTheme(theme: Prefs['theme']) {
  const root = document.documentElement;
  if (theme === 'system') delete root.dataset.theme;
  else root.dataset.theme = theme;
}

class Store {
  config = $state<AppConfig>({
    app_name: 'gopaste',
    version: '',
    public_url: '',
    download_url: '',
    max_ttl: 7 * 86400,
    default_ttl: 3600,
    default_views: 1,
    default_password: false,
    default_hide_text: true,
    max_views: 100,
    max_text_size: 512 << 10,
    max_file_size: 1 << 20,
    max_files: 3,
    max_attempts: 5,
    view_log: true,
    can_create: true,
  });
  configLoaded = $state(false);
  configError = $state('');
  prefs = $state<Prefs>({ theme: 'system', lang: 'auto', wrap: true, remember: true, sharePassword: true, ...read<Partial<Prefs>>(PREFS, {}) });
  toasts = $state<Toast[]>([]);
  /**
   * Links this browser made: id and manage key, to follow and delete them,
   * and while they can be opened, with prefs.remember, the link and password.
   */
  recent = $state<RecentEntry[]>(prune(read<RecentEntry[]>(RECENT, [])));
  now = $state(Date.now());
  touch = typeof matchMedia !== 'undefined' && matchMedia('(pointer: coarse)').matches;
  #toastSeq = 0;

  constructor() {
    setInterval(() => {
      this.now = Date.now();
      // An expired link loses its key at once.
      if (this.recent.some((r) => r.link && Date.parse(r.expires_at) <= this.now)) this.#store(prune(this.recent, this.now));
    }, 1000);
    applyTheme(this.prefs.theme);
    setLang(this.prefs.lang);
    if (!this.prefs.remember && this.recent.some((r) => r.link || r.pw)) this.#store(this.recent.map(scrubbed));
    // Links made in another tab show up here too.
    addEventListener('storage', (e) => {
      if (e.key === RECENT) this.recent = prune(read<RecentEntry[]>(RECENT, []));
    });
  }

  /** Where links point: PUBLIC_URL, or this page's origin. */
  get base(): string {
    return this.config.public_url || location.origin;
  }

  async loadConfig(): Promise<void> {
    try {
      this.config = await api.config();
      this.configError = '';
    } catch (e) {
      this.configError = errorText(e);
    } finally {
      this.configLoaded = true;
    }
  }

  savePrefs(): void {
    write(PREFS, $state.snapshot(this.prefs));
    applyTheme(this.prefs.theme);
    setLang(this.prefs.lang);
  }

  /** Off: forgets the links and passwords kept so far, and keeps no more. */
  setRemember(on: boolean): void {
    this.prefs.remember = on;
    this.savePrefs();
    if (!on) this.#store(this.recent.map(scrubbed));
  }

  toast(message: string, kind: Toast['kind'] = 'info', ms = 4000): void {
    const id = ++this.#toastSeq;
    this.toasts = [...this.toasts.slice(-3), { id, message, kind }];
    setTimeout(() => this.dismiss(id), ms);
  }

  dismiss(id: number): void {
    this.toasts = this.toasts.filter((t) => t.id !== id);
  }

  #store(list: RecentEntry[]): void {
    this.recent = list;
    write(RECENT, list);
  }

  addRecent(entry: RecentEntry): void {
    const kept = this.prefs.remember ? entry : scrubbed(entry);
    this.#store(prune([kept, ...this.recent.filter((r) => r.id !== entry.id)]));
  }

  /** Forgets the link and password of a secret that can no longer be opened. */
  scrub(id: string): void {
    if (this.recent.some((r) => r.id === id && (r.link || r.pw))) this.#store(this.recent.map((r) => (r.id === id ? scrubbed(r) : r)));
  }

  forget(id: string): void {
    this.#store(this.recent.filter((r) => r.id !== id));
  }

  forgetAll(): void {
    this.#store([]);
  }
}

export const app = new Store();
