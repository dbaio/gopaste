import type { AppConfig, Created, Opened, SecretInfo } from './types';

export class ApiError extends Error {
  status: number;
  data: Record<string, unknown>;
  constructor(status: number, message: string, data: Record<string, unknown> = {}) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

interface CallOptions {
  body?: BodyInit;
  json?: unknown;
  headers?: Record<string, string>;
}

async function call<T>(method: string, path: string, opts: CallOptions = {}): Promise<T> {
  const headers: Record<string, string> = { ...opts.headers };
  let body = opts.body;
  if (opts.json !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(opts.json);
  }
  let res: Response;
  try {
    res = await fetch(path, { method, headers, body, cache: 'no-store', credentials: 'omit' });
  } catch {
    throw new ApiError(0, 'Network error: is the server reachable?');
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    /* not JSON */
  }
  if (!res.ok) {
    const d = (data ?? {}) as Record<string, unknown>;
    const msg = typeof d.error === 'string' ? d.error : `HTTP ${res.status}`;
    throw new ApiError(res.status, msg.charAt(0).toUpperCase() + msg.slice(1), d);
  }
  return data as T;
}

export const api = {
  config: () => call<AppConfig>('GET', '/api/config'),
  create: (form: FormData) => call<Created>('POST', '/api/secrets', { body: form }),
  /** Describes a secret to whoever has its access key (the link) or its manage key (its creator). */
  info: (id: string, key: { access?: string; manage?: string }) =>
    call<SecretInfo>('GET', `/api/secrets/${id}`, {
      headers: key.manage ? { 'X-Manage-Key': key.manage } : { 'X-Access-Key': key.access ?? '' },
    }),
  /** Uses up a view. */
  open: (id: string, access: string, password?: string) =>
    call<Opened>('POST', `/api/secrets/${id}/open`, { json: password ? { access, password } : { access } }),
  /** Deletes a secret for its creator. */
  remove: (id: string, manage: string) => call<void>('DELETE', `/api/secrets/${id}`, { headers: { 'X-Manage-Key': manage } }),
  /** Deletes a secret for a recipient, who shows what opens it. */
  burn: (id: string, access: string, password?: string) =>
    call<void>('DELETE', `/api/secrets/${id}`, {
      headers: password ? { 'X-Access-Key': access, 'X-Password-Proof': password } : { 'X-Access-Key': access },
    }),
};

export const isID = (s: string): boolean => /^[A-Za-z0-9_-]{21}[AQgw]$/.test(s);
