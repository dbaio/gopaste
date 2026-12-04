// The password fields here are not logins: one makes up a password for a
// secret, the other takes the one a recipient was given. Password managers
// that take them for logins offer to fill or save them, so they are kept away.

/**
 * Attributes that keep password managers off a field: Bitwarden,
 * 1Password, LastPass, Dashlane and Proton Pass each look for their own.
 */
export const notALogin = {
  autocomplete: 'off',
  'data-bwignore': 'true',
  'data-1p-ignore': 'true',
  'data-lpignore': 'true',
  'data-form-type': 'other',
  'data-protonpass-ignore': 'true',
} as const;

/**
 * Whether a text field can hide what it holds with CSS (class "conceal"). A
 * type="password" field is what makes password managers see a login, so
 * it's only the fallback for browsers that can't.
 */
export const cssMask = typeof CSS !== 'undefined' && CSS.supports('-webkit-text-security', 'disc');

/** The type for a field that hides its value unless shown. */
export const maskedType = (shown: boolean) => (shown || cssMask ? 'text' : 'password');
