<script lang="ts">
  // /cli: how to install and use the command line, with this server's address
  // in every command.
  import SquareTerminal from '@lucide/svelte/icons/square-terminal';
  import { onMount } from 'svelte';
  import CodeBlock from './components/CodeBlock.svelte';
  import Toasts from './components/Toasts.svelte';
  import TopBar from './components/TopBar.svelte';
  import { duration } from './lib/format';
  import { lang, t } from './lib/i18n.svelte';
  import { app } from './lib/state.svelte';

  type Platform = 'unix' | 'windows' | 'go';

  onMount(() => {
    void app.loadConfig();
  });

  const c = $derived(app.config);
  const pt = $derived(lang() === 'pt');
  const base = $derived(app.base);
  const dl = $derived(c.download_url);
  let platform = $state<Platform>(typeof navigator !== 'undefined' && /Windows/.test(navigator.userAgent) ? 'windows' : 'unix');

  $effect(() => {
    document.title = `${t().fromTerminal} · ${c.app_name}`;
  });

  // The commands, with comments in the page's language.
  const code = $derived.by(() => {
    const p = pt;
    return {
      unix: [
        p ? '# Baixa a versão para o seu sistema e processador' : '# Downloads the build for your system and processor',
        "os=$(uname -s | tr '[:upper:]' '[:lower:]')",
        "arch=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')",
        `curl -fsSL "${dl}/pastego_\${os}_\${arch}.tar.gz" | tar -xzf - pastego`,
        'sudo mv pastego /usr/local/bin/',
        'pastego version',
      ].join('\n'),
      windows: [
        p ? '# No PowerShell' : '# In PowerShell',
        '$arch = $env:PROCESSOR_ARCHITECTURE.ToLower()',
        '$dir = "$env:LOCALAPPDATA\\pastego"',
        `Invoke-WebRequest "${dl}/pastego_windows_$arch.zip" -OutFile pastego.zip`,
        'Expand-Archive pastego.zip -DestinationPath $dir -Force',
        "$path = [Environment]::GetEnvironmentVariable('Path', 'User')",
        "[Environment]::SetEnvironmentVariable('Path', \"$path;$dir\", 'User')",
        p ? '# Abra um terminal novo e confira:' : '# Open a new terminal, then:',
        'pastego version',
      ].join('\n'),
      go: ['go install github.com/dbaio/pastego/cmd/pastego@latest', 'pastego version'].join('\n'),
      env:
        platform === 'windows'
          ? [
              p ? '# Nesta sessão' : '# In this session',
              `$env:PASTEGO_URL = "${base}"`,
              p ? '# E de vez, para o seu usuário' : '# And for good, for your user',
              `[Environment]::SetEnvironmentVariable('PASTEGO_URL', '${base}', 'User')`,
            ].join('\n')
          : [
              `export PASTEGO_URL=${base}`,
              p ? '# De vez: no fim do ~/.zshrc ou ~/.bashrc, conforme o seu shell' : '# For good: at the end of ~/.zshrc or ~/.bashrc, for your shell',
              `echo 'export PASTEGO_URL=${base}' >> ~/."$(basename "$SHELL")"rc`,
            ].join('\n'),
      send: [
        p ? '# Um texto: o link sai na tela' : '# Some text: the link comes out',
        "echo 'hunter2' | pastego send",
        p ? '# Arquivos (as opções vêm antes dos arquivos)' : '# Files (flags go before the files)',
        'pastego send -expires 8h -views 3 .env id_ed25519',
        p ? '# O que estiver na área de transferência, e o link volta para ela (macOS)' : '# Whatever is on the clipboard, and the link back onto it (macOS)',
        'pbpaste | pastego send | pbcopy',
        p ? '# A saída de um comando' : "# A command's output",
        'kubectl get secret db -o json | pastego send -expires 1h',
      ].join('\n'),
      password: [
        p ? '# Gera uma senha forte, envia, e mostra a senha para você repassar por outro canal' : '# Makes up a strong password, sends, and shows the password to pass on some other way',
        'export PASTEGO_PASSWORD=$(openssl rand -base64 15)',
        'pastego send credenciais.txt',
        'echo "$PASTEGO_PASSWORD"',
        'unset PASTEGO_PASSWORD',
      ].join('\n'),
      open: [
        p ? '# Mostra o texto e salva os arquivos na pasta atual' : '# Prints the text and saves the files here',
        `pastego open '${base}/s/…#…'`,
        p ? '# Os arquivos em outra pasta' : '# The files elsewhere',
        "pastego open -o ~/Downloads '…'",
        p ? '# Com senha (ou PASTEGO_PASSWORD)' : '# With a password (or PASTEGO_PASSWORD)',
        "pastego open -password \"$PW\" '…'",
        p ? '# Abre e já exclui, se ainda restarem aberturas' : '# Opens it, then deletes it if views are left',
        "pastego open -delete '…'",
        p ? '# O texto direto para a área de transferência (macOS)' : '# The text straight onto the clipboard (macOS)',
        "pastego open '…' | pbcopy",
      ].join('\n'),
      remove: [
        p ? '# Quem enviou: o comando que o send mostrou' : '# Its sender: the command send printed',
        `pastego delete ${base}/s/<id> <manage-key>`,
        p ? '# Quem recebeu: o link inteiro (e a senha, se tiver)' : '# A recipient: the whole link (and the password, if any)',
        `pastego delete -password "$PW" '${base}/s/…#…'`,
      ].join('\n'),
    };
  });

  const platforms = $derived([
    ...(dl
      ? [
          { v: 'unix', label: 'macOS · Linux' },
          { v: 'windows', label: 'Windows' },
        ]
      : []),
    { v: 'go', label: 'Go' },
  ] as { v: Platform; label: string }[]);
  const shown = $derived(dl || platform === 'go' ? platform : 'go');
</script>

<div class="page">
  <TopBar newButton />
  <main>
    <h1><SquareTerminal size={22} /> {t().fromTerminal}</h1>
    {#if pt}
      <p class="lead">
        O comando <code>pastego</code> envia e abre segredos pelo terminal, com a mesma criptografia desta página: o conteúdo é cifrado na
        sua máquina e só o link abre. Um link criado no terminal abre no navegador, e vice-versa. Bom para arquivos, saídas de comandos e
        scripts.
      </p>
    {:else}
      <p class="lead">
        The <code>pastego</code> command sends and opens secrets from a terminal, with the same encryption as this page: the content is
        encrypted on your machine and only the link opens it. A link made in a terminal opens in a browser, and the other way round. Handy for
        files, the output of commands, and scripts.
      </p>
    {/if}

    <section>
      <h2><span class="step">1</span> {pt ? 'Instale' : 'Install it'}</h2>
      <div class="seg tabs" role="tablist">
        {#each platforms as p (p.v)}
          <button type="button" role="tab" aria-selected={shown === p.v} class:on={shown === p.v} onclick={() => (platform = p.v)}>{p.label}</button>
        {/each}
      </div>
      {#if shown === 'unix'}
        <CodeBlock code={code.unix} />
        <p class="hint">
          {#if pt}
            Sem <code>sudo</code>, mova para uma pasta sua que esteja no <code>PATH</code>, como <code>~/.local/bin</code>. Baixado assim,
            pelo terminal, o macOS não bloqueia o binário; se baixar pelo navegador, libere com
            <code>xattr -d com.apple.quarantine pastego</code>.
          {:else}
            Without <code>sudo</code>, move it to a folder of yours on your <code>PATH</code>, such as <code>~/.local/bin</code>. Downloaded
            this way, from a terminal, macOS doesn't block it; if you download it with a browser, let it run with
            <code>xattr -d com.apple.quarantine pastego</code>.
          {/if}
        </p>
      {:else if shown === 'windows'}
        <CodeBlock code={code.windows} label="PowerShell" />
      {:else}
        <CodeBlock code={code.go} />
        <p class="hint">{pt ? 'Precisa do Go 1.26 ou mais novo.' : 'Takes Go 1.26 or newer.'}</p>
      {/if}
      {#if dl && shown !== 'go'}
        <p class="hint">
          {pt ? 'Os arquivos e o' : 'The archives and'}
          <code>checksums.txt</code>
          {pt ? 'para conferi-los estão em' : 'to check them are at'}
          <a href={dl.replace(/\/latest\/download$/, '/latest')} rel="noreferrer" target="_blank">{dl.replace(/\/latest\/download$/, '/latest')}</a>.
        </p>
      {/if}
    </section>

    <section>
      <h2><span class="step">2</span> {pt ? 'Aponte para este servidor' : 'Point it at this server'}</h2>
      <CodeBlock code={code.env} label={platform === 'windows' ? 'PowerShell' : undefined} />
      <p class="hint">
        {pt ? 'Ou passe' : 'Or pass'} <code>-url {base}</code> {pt ? 'em cada comando.' : 'to each command.'}
      </p>
    </section>

    <section>
      <h2><span class="step">3</span> {pt ? 'Envie' : 'Send'}</h2>
      <CodeBlock code={code.send} />
      <p>
        {#if pt}
          O link sai na saída padrão, então dá para encadear com outros comandos. Na saída de erro aparecem quando ele expira e o comando para
          excluí-lo antes. Por padrão, como nesta página: {duration(c.default_ttl)}, {t().times(c.default_views)},
          {c.default_hide_text ? 'texto oculto até clicar' : 'texto à mostra'}.
        {:else}
          The link goes to standard output, so it can be piped on. Standard error tells when it expires and the command that deletes it
          sooner. By default, as on this page: {duration(c.default_ttl)}, {t().times(c.default_views)},
          {c.default_hide_text ? 'text hidden until clicked' : 'text shown at once'}.
        {/if}
      </p>
      <table>
        <tbody>
          <tr><td><code>-expires</code></td><td>{pt ? `5m, 1h, 8h, 1d, 7d… (até ${duration(c.max_ttl)})` : `5m, 1h, 8h, 1d, 7d… (up to ${duration(c.max_ttl)})`}</td></tr>
          <tr><td><code>-views</code></td><td>{pt ? `quantas vezes pode ser aberto (até ${c.max_views})` : `how many times it can be opened (up to ${c.max_views})`}</td></tr>
          <tr><td><code>-password</code></td><td>{pt ? 'exige também uma senha; ou PASTEGO_PASSWORD' : 'also asks for a password; or PASTEGO_PASSWORD'}</td></tr>
          {#if c.default_hide_text}
            <tr><td><code>-mask=false</code></td><td>{pt ? 'mostra o texto direto, sem precisar clicar' : 'shows the text at once, without a click'}</td></tr>
          {:else}
            <tr><td><code>-mask</code></td><td>{pt ? 'oculta o texto até quem recebe clicar em Mostrar' : 'hides the text until the recipient clicks Show'}</td></tr>
          {/if}
        </tbody>
      </table>
      <p>
        {#if pt}
          O terminal não gera senha sozinho como esta página. Para gerar uma, e mantê-la fora do histórico do shell:
        {:else}
          Unlike this page, the terminal doesn't make up a password. To make one, and keep it out of your shell history:
        {/if}
      </p>
      <CodeBlock code={code.password} />
    </section>

    <section>
      <h2><span class="step">4</span> {pt ? 'Abra' : 'Open'}</h2>
      <CodeBlock code={code.open} />
      <p class="hint">
        {#if pt}
          Coloque o link entre aspas simples: no shell, o <code>#</code> começa um comentário. Arquivos nunca sobrescrevem outros: um nome
          repetido vira <code>nome (2).txt</code>.
        {:else}
          Put the link in single quotes: in a shell, <code>#</code> starts a comment. Files never overwrite others: a name that is taken
          becomes <code>name (2).txt</code>.
        {/if}
      </p>
    </section>

    <section>
      <h2><span class="step">5</span> {pt ? 'Exclua antes da hora' : 'Delete it early'}</h2>
      <CodeBlock code={code.remove} />
    </section>

    <section>
      <h2>{pt ? 'Bom saber' : 'Good to know'}</h2>
      <ul>
        {#if pt}
          <li>
            Links criados no terminal não aparecem em <em>Seus links recentes</em> no navegador: guarde o comando de exclusão que o
            <code>send</code> mostra, se quiser apagar antes de expirar.
          </li>
          <li>O link é o próprio segredo: não o imprima em logs de CI que outras pessoas leem.</li>
          <li>Todas as opções: <code>pastego send -h</code>, <code>pastego open -h</code>, <code>pastego delete -h</code>.</li>
        {:else}
          <li>
            Links made in a terminal don't show under <em>Your recent links</em> in a browser: keep the delete command <code>send</code>
            prints, if you may want to delete one before it expires.
          </li>
          <li>The link is the secret: don't print it in CI logs other people read.</li>
          <li>Every option: <code>pastego send -h</code>, <code>pastego open -h</code>, <code>pastego delete -h</code>.</li>
        {/if}
      </ul>
    </section>
  </main>
</div>
<Toasts />

<style>
  main {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
    color: var(--text-2);
    line-height: 1.6;
  }
  h1 {
    display: flex;
    align-items: center;
    gap: 9px;
    color: var(--text);
    font-size: 22px;
    letter-spacing: -0.015em;
  }
  h1 :global(svg) {
    color: var(--accent);
  }
  .lead {
    color: var(--text);
    font-size: 15px;
  }
  section {
    display: grid;
    gap: 10px;
    min-width: 0;
    padding-top: 14px;
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 9px;
    color: var(--text);
    font-size: 15px;
    letter-spacing: -0.01em;
  }
  .step {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--accent-soft);
    color: var(--accent-strong);
    font-size: 12px;
    font-weight: 700;
  }
  .tabs {
    display: inline-flex;
    justify-self: start;
  }
  ul {
    display: grid;
    gap: 6px;
    margin: 0;
    padding-left: 20px;
  }
  table {
    border-collapse: collapse;
    font-size: 13px;
  }
  td {
    padding: 5px 16px 5px 0;
    border-top: 1px solid var(--border);
    vertical-align: top;
  }
  td:first-child {
    white-space: nowrap;
  }
  .hint a {
    overflow-wrap: anywhere;
  }
</style>
