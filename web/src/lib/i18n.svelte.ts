// The pages in English or Brazilian Portuguese: the browser's language
// unless the menu picks one. t() hands out the words of the language in use;
// reading it in a template keeps that part in step when the language changes.
import { read } from './storage';

export type Lang = 'en' | 'pt';
export type LangPref = 'auto' | Lang;

const pl = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

const en = {
  // Shared bits
  newSecret: 'New secret',
  newSecretTitle: (app: string) => `New secret · ${app}`,
  dismiss: 'Dismiss',
  copy: 'Copy',
  copied: 'Copied',
  copyFailed: 'Copy failed: select the text and copy it yourself',
  menu: 'Menu',
  theme: 'Theme',
  themeSystem: 'System',
  themeLight: 'Light',
  themeDark: 'Dark',
  language: 'Language',
  langAuto: 'Automatic',
  rememberLinks: 'Remember my links',
  rememberHint:
    'Keep the links and passwords you create in this browser, to copy them again until they are used up or expire. Turn it off on a shared computer.',
  howItKeeps: 'How it keeps secrets',
  howAppKeeps: (app: string) => `How ${app} keeps secrets`,
  fromTerminal: 'Use it from the terminal',
  sourceCode: 'Source code',
  onGitHub: 'gopaste on GitHub: the source code and issues',
  madeWith: (app: string) => `${app} is made with gopaste.`,
  ossBody:
    'is free and open source. The code that encrypts your secrets is public: read it, star it on GitHub, or run your own server.',
  star: 'Star',
  fork: 'Fork',
  starOnGitHub: 'Star on GitHub',
  forkOnGitHub: 'Fork on GitHub',
  selfHost: 'Self-host',
  reportIssue: 'Report an issue',
  license: 'BSD 2-Clause license',
  versionRunning: (v: string) => `version ${v}`,
  password: 'Password',
  passwordProtected: 'Password protected',
  showPassword: 'Show password',
  hidePassword: 'Hide password',
  copyPassword: 'Copy password',
  passwordCopied: 'Password copied',
  copyLink: 'Copy link',
  linkCopied: 'Link copied',
  copyMessage: 'Copy message',
  messageCopied: 'Message copied: paste it in the chat',
  deleteNow: 'Delete now',
  clickAgainToDelete: 'Click again to delete',
  deletedToast: 'Deleted: the link no longer opens anything',
  files: (n: number) => pl(n, 'file'),
  times: (n: number) => pl(n, 'time'),
  moreTimes: (n: number) => pl(n, 'more time'),
  wrongPasswords: (n: number) => pl(n, 'wrong password'),
  expiresIn: (d: string) => `Expires in ${d}`,

  // Errors
  needsHttps: 'This page needs HTTPS',
  needsHttpsCreate: (app: string) =>
    `Browsers only encrypt on secure pages. Open ${app} over https://; whoever runs it can put it behind a reverse proxy with a certificate (see the README).`,
  needsHttpsOpen: 'Browsers only decrypt on secure pages. Open the link with https:// instead of http://.',
  cantReach: "Can't reach the server",
  networkError: 'Network error: is the server reachable?',
  tooLarge: 'Too large for this server.',
  rateLimited: 'Too many requests: wait a minute and try again.',
  serverFull: 'The server is out of space for secrets: try again later.',
  forbidden: 'Not allowed from this network.',
  serverFailed: (status: number) => `The server failed (HTTP ${status}): try again.`,

  // Home page
  notFromNetwork: 'Not from this network',
  notFromNetworkBody: 'Secrets can only be created from the company network. Links you receive still open from here.',
  heroTitle: 'Share a secret',
  heroBody:
    'Passwords, keys, configs, files: they are encrypted in your browser before they leave it, and the link destroys itself after it is opened or when it expires. The server never sees what you share.',
  pointE2E: 'End-to-end encrypted',
  pointBurn: 'Burns after reading',
  pointGone: (d: string) => `Gone in ${d} by default`,

  // Composer
  secret: 'Secret',
  textToShare: 'Text to share',
  textPlaceholder: 'Paste a password, a key, a config… Only whoever opens the link will be able to read it.',
  atMostFiles: (n: number) => `At most ${pl(n, 'file')} per secret`,
  fileTooLarge: (name: string, max: string) => `${name} is larger than ${max}`,
  fileEmpty: (name: string) => `${name} is empty`,
  removeFile: (name: string) => `Remove ${name}`,
  attachFiles: 'Attach files',
  attachHint: (n: number, size: string) => `or drop or paste them · up to ${n} × ${size}`,
  dropToAttach: 'Drop to attach',
  expiresAfter: 'Expires after',
  canBeOpened: 'Can be opened',
  viewsOnce: 'Once, then destroyed',
  viewsMany: (n: number) => `${n} times`,
  requirePassword: 'Require a password',
  generatePassword: 'Generate another password',
  passwordHintOn: 'Made up for you. Safest sent some other way than the link: another chat, a call.',
  passwordHintOff: 'Without one, the link alone opens the secret.',
  passwordPlaceholder: 'Type one, or generate it',
  description: 'Description',
  descriptionWhere: 'only in this browser',
  descriptionPlaceholder: 'e.g. Staging DB password',
  descriptionHint: 'To recognise it in your links and in the message you copy. Never sent to the server.',
  maskLabel: 'Hide the text until the recipient clicks Show',
  maskHint: 'In case their screen is shared or recorded',
  encrypting: 'Encrypting…',
  createLink: 'Create secure link',

  // A link just made
  deleted: 'Deleted',
  noLongerOpens: 'The link no longer opens anything.',
  linkReady: 'Your link is ready',
  linkReadyKept: 'You can copy it again from your links below, in this browser only, until it is used up or expires.',
  linkReadyNotKept: 'Copy it now: it is kept nowhere, and the key inside it never reaches the server.',
  link: 'Link',
  messageTitle: 'Message to send',
  includePassword: 'Include the password',
  includePasswordHint: 'Simplest, but whoever reads the message gets both. Safer: leave it out and send the password some other way.',
  separatePasswordHint: 'Send the password some other way than the message: another chat, a call.',
  expiresAt: (at: string, left: string) => `Expires ${at} (in ${left})`,
  destroyedOnceOpened: 'Destroyed once opened',
  canBeOpenedTimes: (n: number) => `Can be opened ${pl(n, 'time')}`,
  filesAttached: (n: number) => `${pl(n, 'file')} attached`,

  // The message to paste in a chat
  msgIntro: 'I shared a secret with you',
  msgIntroLabel: (label: string) => `I shared a secret with you: ${label}`,
  msgWithFiles: (n: number) => ` (with ${pl(n, 'file')})`,
  msgPassword: (pw: string) => `Password: ${pw}`,
  msgExpiresOnce: (left: string, at: string) => `It expires in ${left} (${at}) and is destroyed once opened.`,
  msgExpiresMany: (left: string, at: string, n: number) => `It expires in ${left} (${at}) and can be opened ${pl(n, 'time')}.`,
  msgAfterOnce: "Copy what you need before you close the page: it won't open again.",
  msgAfterMany: 'Once you have copied it, you can delete it from the page itself, which is recommended if it is sensitive.',

  // Recent links
  yourLinks: 'Your recent links',
  yourLinksHint: 'In this browser only',
  clearList: 'Clear list',
  untitled: 'Untitled secret',
  unknown: 'Unknown',
  expired: 'Expired',
  notOpenedYet: 'Not opened yet',
  openedOf: (v: number, m: number) => `Opened ${v}/${m}`,
  openedDestroyed: 'Opened, destroyed',
  openedNDestroyed: (n: number) => `Opened ${n}×, destroyed`,
  deletedByYou: 'Deleted by you',
  deletedByRecipient: 'Deleted by the recipient',
  destroyedWrongPasswords: 'Destroyed: wrong passwords',
  expiresInShort: (d: string) => `· expires in ${d}`,
  removeFromList: 'Remove from the list',
  canBeOpenedUntil: (n: number, at: string) => `Can be opened ${pl(n, 'time')}; it expires ${at}.`,
  endedBurned: (at: string) => `Destroyed after its last view ${at}.`,
  endedDeletedByYou: (at: string) => `Deleted by you ${at}.`,
  endedDeletedByRecipient: (at: string) => `Deleted by the recipient ${at}.`,
  endedLocked: (at: string) => `Destroyed after too many wrong passwords ${at}.`,
  wrongPasswordsTried: (n: number) => `${pl(n, 'wrong password')} tried.`,
  colOpened: 'Opened',
  colFrom: 'From',
  colWith: 'With',
  noViewLog: 'This server does not record where views come from.',
  nobodyOpened: 'Nobody has opened it yet.',
  expiredGone: 'It expired: the server no longer knows anything about it.',
  couldNotReach: 'Could not reach the server.',
  linkNotKept: 'Its link was not kept in this browser: it can be followed and deleted here, not copied.',

  // Opening a secret
  secretTitle: (app: string) => `Secret · ${app}`,
  nothingHere: 'Nothing here',
  nothingHereBody: 'This link expired or was never valid. Expired secrets are erased for good: ask whoever sent it for a new one.',
  incompleteLink: 'This link is incomplete',
  incompleteLinkBody: 'The part after the # is missing or damaged, and it holds the key. Copy the whole link again, or ask for it again.',
  enterPassword: 'Enter the password you were given.',
  wrongPassword: 'Wrong password.',
  wrongPasswordLeft: (n: number) => `Wrong password. ${pl(n, 'more try', 'more tries')} before the secret is destroyed.`,
  alreadyOpened: 'Already opened',
  alreadyOpenedBody: (at: string) =>
    `This secret was opened ${at} and then destroyed. If that wasn't you, someone else had the link: tell whoever sent it.`,
  deletedBySenderBody: (at: string) => `Whoever sent this secret deleted it ${at}.`,
  deletedByRecipientBody: (at: string) => `Someone who had the link deleted this secret ${at}, after reading it.`,
  destroyed: 'Destroyed',
  lockedBody: (at: string) => `Too many wrong passwords were tried, so this secret was destroyed ${at}. Ask whoever sent it for a new link.`,
  earlier: 'earlier',
  expiredBody: 'This secret just expired and is erased for good. Ask whoever sent it for a new link.',
  sharedWithYou: 'Someone shared a secret with you',
  destroyedWhenOpened: 'It will be destroyed as soon as you open it',
  destroyedWhenOpenedTail: ': have somewhere to keep it ready.',
  canBeOpenedMore: (n: number) => `It can be opened ${pl(n, 'more time')}.`,
  decrypting: 'Decrypting…',
  reveal: 'Reveal secret',
  revealHint: 'Decrypted here, in your browser. Nothing is used up until you click.',
  hide: 'Hide',
  show: 'Show',
  wrapLines: 'Wrap long lines',
  downloadAsFile: 'Download as a file',
  download: 'Download',
  hiddenBySender: 'Hidden by the sender: click to show',
  copiedDeleteHint: 'Copied. If it is sensitive, delete it now.',
  afterBurned: 'This secret is now destroyed: nobody can open it again.',
  afterBurnedStrong: 'Copy what you need before you leave this page.',
  afterViewsLeft: (n: number, at: string) => `It can still be opened ${pl(n, 'more time')}; it expires ${at}.`,
  deleteAdvice: 'Once you have copied what you need, delete it so nobody else can open it: recommended if it is sensitive.',
  afterDeleted: 'Deleted: nobody can open it again.',
} satisfies Record<string, string | ((...args: never[]) => string)>;

export type Messages = typeof en;

const ptPl = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

const pt: Messages = {
  newSecret: 'Novo segredo',
  newSecretTitle: (app) => `Novo segredo · ${app}`,
  dismiss: 'Fechar',
  copy: 'Copiar',
  copied: 'Copiado',
  copyFailed: 'Não deu para copiar: selecione o texto e copie você mesmo',
  menu: 'Menu',
  theme: 'Tema',
  themeSystem: 'Sistema',
  themeLight: 'Claro',
  themeDark: 'Escuro',
  language: 'Idioma',
  langAuto: 'Automático',
  rememberLinks: 'Lembrar meus links',
  rememberHint:
    'Guarda neste navegador os links e senhas que você cria, para copiá-los de novo até serem usados ou expirarem. Desligue em computador compartilhado.',
  howItKeeps: 'Como ele protege os segredos',
  howAppKeeps: (app) => `Como o ${app} protege os segredos`,
  fromTerminal: 'Usar pelo terminal',
  sourceCode: 'Código-fonte',
  onGitHub: 'gopaste no GitHub: o código-fonte e as issues',
  madeWith: (app) => `O ${app} é feito com o gopaste.`,
  ossBody:
    'é livre e de código aberto. O código que criptografa os seus segredos é público: leia, dê uma estrela no GitHub ou rode o seu próprio servidor.',
  star: 'Estrela',
  fork: 'Fork',
  starOnGitHub: 'Dar estrela no GitHub',
  forkOnGitHub: 'Fazer fork no GitHub',
  selfHost: 'Hospedar o seu',
  reportIssue: 'Relatar um problema',
  license: 'Licença BSD 2-Clause',
  versionRunning: (v) => `versão ${v}`,
  password: 'Senha',
  passwordProtected: 'Protegido por senha',
  showPassword: 'Mostrar a senha',
  hidePassword: 'Ocultar a senha',
  copyPassword: 'Copiar senha',
  passwordCopied: 'Senha copiada',
  copyLink: 'Copiar link',
  linkCopied: 'Link copiado',
  copyMessage: 'Copiar mensagem',
  messageCopied: 'Mensagem copiada: cole no chat',
  deleteNow: 'Excluir agora',
  clickAgainToDelete: 'Clique de novo para excluir',
  deletedToast: 'Excluído: o link não abre mais nada',
  files: (n) => ptPl(n, 'arquivo', 'arquivos'),
  times: (n) => ptPl(n, 'vez', 'vezes'),
  moreTimes: (n) => `mais ${ptPl(n, 'vez', 'vezes')}`,
  wrongPasswords: (n) => ptPl(n, 'senha errada', 'senhas erradas'),
  expiresIn: (d) => `Expira em ${d}`,

  needsHttps: 'Esta página precisa de HTTPS',
  needsHttpsCreate: (app) =>
    `Os navegadores só criptografam em páginas seguras. Abra o ${app} com https://; quem o mantém pode colocá-lo atrás de um proxy reverso com certificado (veja o README).`,
  needsHttpsOpen: 'Os navegadores só descriptografam em páginas seguras. Abra o link com https:// em vez de http://.',
  cantReach: 'Não foi possível falar com o servidor',
  networkError: 'Erro de rede: o servidor está acessível?',
  tooLarge: 'Grande demais para este servidor.',
  rateLimited: 'Muitas requisições: espere um minuto e tente de novo.',
  serverFull: 'O servidor está sem espaço para segredos: tente mais tarde.',
  forbidden: 'Não permitido a partir desta rede.',
  serverFailed: (status) => `O servidor falhou (HTTP ${status}): tente de novo.`,

  notFromNetwork: 'Não a partir desta rede',
  notFromNetworkBody: 'Segredos só podem ser criados a partir da rede da empresa. Os links que você recebe continuam abrindo daqui.',
  heroTitle: 'Compartilhe um segredo',
  heroBody:
    'Senhas, chaves, configurações, arquivos: tudo é criptografado no seu navegador antes de sair dele, e o link se autodestrói depois de aberto ou quando expira. O servidor nunca vê o que você compartilha.',
  pointE2E: 'Criptografia de ponta a ponta',
  pointBurn: 'Some depois de lido',
  pointGone: (d) => `Expira em ${d} por padrão`,

  secret: 'Segredo',
  textToShare: 'Texto a compartilhar',
  textPlaceholder: 'Cole uma senha, uma chave, uma configuração… Só quem abrir o link vai conseguir ler.',
  atMostFiles: (n) => `No máximo ${ptPl(n, 'arquivo', 'arquivos')} por segredo`,
  fileTooLarge: (name, max) => `${name} tem mais de ${max}`,
  fileEmpty: (name) => `${name} está vazio`,
  removeFile: (name) => `Remover ${name}`,
  attachFiles: 'Anexar arquivos',
  attachHint: (n, size) => `ou arraste ou cole aqui · até ${n} × ${size}`,
  dropToAttach: 'Solte para anexar',
  expiresAfter: 'Expira em',
  canBeOpened: 'Pode ser aberto',
  viewsOnce: 'Uma vez, depois é destruído',
  viewsMany: (n) => `${n} vezes`,
  requirePassword: 'Exigir senha',
  generatePassword: 'Gerar outra senha',
  passwordHintOn: 'Gerada para você. O mais seguro é mandá-la por outro canal que não o do link: outro chat, uma ligação.',
  passwordHintOff: 'Sem senha, o link sozinho abre o segredo.',
  passwordPlaceholder: 'Digite uma ou gere',
  description: 'Descrição',
  descriptionWhere: 'só neste navegador',
  descriptionPlaceholder: 'ex.: Senha do banco de staging',
  descriptionHint: 'Para reconhecê-lo nos seus links e na mensagem para copiar. Nunca vai para o servidor.',
  maskLabel: 'Ocultar o texto até quem recebe clicar em Mostrar',
  maskHint: 'Caso a tela da pessoa esteja sendo compartilhada ou gravada',
  encrypting: 'Criptografando…',
  createLink: 'Criar link seguro',

  deleted: 'Excluído',
  noLongerOpens: 'O link não abre mais nada.',
  linkReady: 'Seu link está pronto',
  linkReadyKept: 'Você pode copiá-lo de novo nos seus links, abaixo, só neste navegador, até ele ser usado ou expirar.',
  linkReadyNotKept: 'Copie agora: ele não fica guardado em lugar nenhum, e a chave dentro dele nunca chega ao servidor.',
  link: 'Link',
  messageTitle: 'Mensagem para enviar',
  includePassword: 'Incluir a senha',
  includePasswordHint: 'Mais prático, mas quem ler a mensagem leva as duas coisas. Mais seguro: deixe a senha de fora e mande por outro canal.',
  separatePasswordHint: 'Mande a senha por outro canal que não o da mensagem: outro chat, uma ligação.',
  expiresAt: (at, left) => `Expira ${at} (em ${left})`,
  destroyedOnceOpened: 'Destruído ao ser aberto',
  canBeOpenedTimes: (n) => `Pode ser aberto ${ptPl(n, 'vez', 'vezes')}`,
  filesAttached: (n) => `${ptPl(n, 'arquivo anexado', 'arquivos anexados')}`,

  msgIntro: 'Compartilhei um segredo com você',
  msgIntroLabel: (label) => `Compartilhei com você: ${label}`,
  msgWithFiles: (n) => ` (com ${ptPl(n, 'arquivo', 'arquivos')})`,
  msgPassword: (pw) => `Senha: ${pw}`,
  msgExpiresOnce: (left, at) => `Expira em ${left} (${at}) e se autodestrói ao ser aberto.`,
  msgExpiresMany: (left, at, n) => `Expira em ${left} (${at}) e pode ser aberto ${ptPl(n, 'vez', 'vezes')}.`,
  msgAfterOnce: 'Copie o que precisar antes de fechar a página: ele não abre de novo.',
  msgAfterMany: 'Depois de copiar, você pode excluí-lo na própria página, o que é recomendado se for algo sensível.',

  yourLinks: 'Seus links recentes',
  yourLinksHint: 'Só neste navegador',
  clearList: 'Limpar lista',
  untitled: 'Segredo sem descrição',
  unknown: 'Desconhecido',
  expired: 'Expirado',
  notOpenedYet: 'Ainda não aberto',
  openedOf: (v, m) => `Aberto ${v}/${m}`,
  openedDestroyed: 'Aberto e destruído',
  openedNDestroyed: (n) => `Aberto ${n}×, destruído`,
  deletedByYou: 'Excluído por você',
  deletedByRecipient: 'Excluído por quem recebeu',
  destroyedWrongPasswords: 'Destruído: senhas erradas',
  expiresInShort: (d) => `· expira em ${d}`,
  removeFromList: 'Remover da lista',
  canBeOpenedUntil: (n, at) => `Pode ser aberto ${ptPl(n, 'vez', 'vezes')}; expira ${at}.`,
  endedBurned: (at) => `Destruído depois da última visualização ${at}.`,
  endedDeletedByYou: (at) => `Excluído por você ${at}.`,
  endedDeletedByRecipient: (at) => `Excluído por quem recebeu ${at}.`,
  endedLocked: (at) => `Destruído depois de senhas erradas demais ${at}.`,
  wrongPasswordsTried: (n) => `${ptPl(n, 'senha errada tentada', 'senhas erradas tentadas')}.`,
  colOpened: 'Aberto',
  colFrom: 'De',
  colWith: 'Com',
  noViewLog: 'Este servidor não registra de onde vêm as visualizações.',
  nobodyOpened: 'Ninguém abriu ainda.',
  expiredGone: 'Expirou: o servidor não sabe mais nada sobre ele.',
  couldNotReach: 'Não foi possível falar com o servidor.',
  linkNotKept: 'O link dele não ficou guardado neste navegador: dá para acompanhar e excluir daqui, mas não copiar.',

  secretTitle: (app) => `Segredo · ${app}`,
  nothingHere: 'Não há nada aqui',
  nothingHereBody:
    'Este link expirou ou nunca foi válido. Segredos expirados são apagados de vez: peça um novo a quem enviou.',
  incompleteLink: 'Este link está incompleto',
  incompleteLinkBody: 'Falta a parte depois do #, ou ela está danificada, e é ela que guarda a chave. Copie o link inteiro de novo, ou peça outro.',
  enterPassword: 'Digite a senha que você recebeu.',
  wrongPassword: 'Senha errada.',
  wrongPasswordLeft: (n) =>
    `Senha errada. ${n === 1 ? 'Resta 1 tentativa' : `Restam ${n} tentativas`} antes de o segredo ser destruído.`,
  alreadyOpened: 'Já foi aberto',
  alreadyOpenedBody: (at) =>
    `Este segredo foi aberto ${at} e depois destruído. Se não foi você, outra pessoa tinha o link: avise quem enviou.`,
  deletedBySenderBody: (at) => `Quem enviou este segredo o excluiu ${at}.`,
  deletedByRecipientBody: (at) => `Alguém que tinha o link excluiu este segredo ${at}, depois de lê-lo.`,
  destroyed: 'Destruído',
  lockedBody: (at) => `Tentaram senhas erradas demais, então este segredo foi destruído ${at}. Peça um novo link a quem enviou.`,
  earlier: 'antes',
  expiredBody: 'Este segredo acabou de expirar e foi apagado de vez. Peça um novo link a quem enviou.',
  sharedWithYou: 'Compartilharam um segredo com você',
  destroyedWhenOpened: 'Ele será destruído assim que você abrir',
  destroyedWhenOpenedTail: ': tenha onde guardá-lo.',
  canBeOpenedMore: (n) => `Ele pode ser aberto mais ${ptPl(n, 'vez', 'vezes')}.`,
  decrypting: 'Descriptografando…',
  reveal: 'Revelar segredo',
  revealHint: 'Descriptografado aqui, no seu navegador. Nada é gasto até você clicar.',
  hide: 'Ocultar',
  show: 'Mostrar',
  wrapLines: 'Quebrar linhas longas',
  downloadAsFile: 'Baixar como arquivo',
  download: 'Baixar',
  hiddenBySender: 'Ocultado por quem enviou: clique para mostrar',
  copiedDeleteHint: 'Copiado. Se for algo sensível, exclua agora.',
  afterBurned: 'Este segredo foi destruído: ninguém consegue abri-lo de novo.',
  afterBurnedStrong: 'Copie o que precisar antes de sair desta página.',
  afterViewsLeft: (n, at) => `Ele ainda pode ser aberto mais ${ptPl(n, 'vez', 'vezes')}; expira ${at}.`,
  deleteAdvice: 'Depois de copiar o que precisa, exclua para ninguém mais conseguir abrir: recomendado se for algo sensível.',
  afterDeleted: 'Excluído: ninguém consegue abri-lo de novo.',
};

function detect(): Lang {
  const langs = typeof navigator === 'undefined' ? [] : navigator.languages?.length ? navigator.languages : [navigator.language];
  for (const l of langs) {
    const s = (l || '').toLowerCase();
    if (s.startsWith('pt')) return 'pt';
    if (s.startsWith('en')) return 'en';
  }
  return 'en';
}

let pref = $state<LangPref>(read<{ lang?: LangPref }>('gopaste:prefs', {}).lang ?? 'auto');
let detected = $state<Lang>(detect());

if (typeof addEventListener !== 'undefined') addEventListener('languagechange', () => (detected = detect()));

/** The language in use. */
export function lang(): Lang {
  return pref === 'auto' ? detected : pref;
}

/** The locale for dates and numbers in the language in use. */
export function locale(): string {
  if (lang() === 'pt') return 'pt-BR';
  return navigator.languages?.find((l) => l.toLowerCase().startsWith('en')) ?? 'en';
}

export function setLang(p: LangPref): void {
  pref = p;
  document.documentElement.lang = locale();
}

/** The words of the language in use. */
export function t(): Messages {
  return lang() === 'pt' ? pt : en;
}

/** What to tell the user when a call to the server failed. */
export function errorText(e: unknown): string {
  const m = t();
  if (e && typeof e === 'object' && 'status' in e && typeof e.status === 'number') {
    switch (e.status) {
      case 0:
        return m.networkError;
      case 403:
        return m.forbidden;
      case 413:
        return m.tooLarge;
      case 429:
        return m.rateLimited;
      case 507:
        return m.serverFull;
    }
    if (e.status >= 500) return m.serverFailed(e.status);
  }
  return e instanceof Error ? e.message : String(e);
}

if (typeof document !== 'undefined') document.documentElement.lang = locale();
