export interface AppConfig {
  app_name: string;
  version: string;
  public_url: string;
  download_url: string; // where the command line's release archives are; "" = not offered
  max_ttl: number; // seconds
  default_ttl: number; // seconds
  default_views: number; // what the form starts with, like the three below
  default_password: boolean; // "Require a password" on
  default_hide_text: boolean; // "Hide the text" on
  max_views: number;
  max_text_size: number; // bytes
  max_file_size: number; // bytes, each
  max_files: number;
  max_attempts: number; // wrong passwords before a secret is destroyed; 0 = no limit
  view_log: boolean; // the creator sees viewers' IP address and browser, and a used-up link its last viewer's
  can_create: boolean; // from this network
}

export type Status = 'active' | 'burned' | 'deleted' | 'locked';

export interface ViewEntry {
  at: string;
  ip?: string;
  user_agent?: string;
}

/** GET /api/secrets/{id}: never the content. */
export interface SecretInfo {
  id: string;
  status: Status;
  created_at: string;
  expires_at: string;
  ended_at?: string;
  max_views: number;
  views: number;
  password: boolean;
  files: number;
  size: number;
  deleted_by?: 'creator' | 'recipient';
  last_view?: ViewEntry; // once burned, unless the view log is off
  failed_attempts?: number; // creator only
  log?: ViewEntry[]; // creator only
}

export interface Created {
  id: string;
  manage_key: string;
  expires_at: string;
  max_views: number;
  password: boolean;
  files: number;
  size: number;
}

export interface Opened {
  manifest: string; // standard base64
  files: string[];
  views: number;
  max_views: number;
  burned: boolean;
}

/**
 * A link this browser made, kept so it can be checked on and deleted, and
 * while it can be opened (if the user lets it), copied again.
 */
export interface RecentEntry {
  id: string;
  manage_key: string;
  link?: string; // with its key; dropped once it can't be opened
  pw?: string; // its password, likewise
  label: string;
  created_at: string;
  expires_at: string;
  max_views: number;
  files: number;
  password: boolean;
}
