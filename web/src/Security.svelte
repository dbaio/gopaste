<script lang="ts">
  // /security: how secrets are kept, in plain words and then precisely,
  // from this server's own settings (/api/config).
  import ShieldCheck from '@lucide/svelte/icons/shield-check';
  import { onMount } from 'svelte';
  import OpenSource from './components/OpenSource.svelte';
  import TopBar from './components/TopBar.svelte';
  import { bytes, duration } from './lib/format';
  import { lang, t } from './lib/i18n.svelte';
  import { REPO_URL } from './lib/project';
  import { app } from './lib/state.svelte';

  onMount(() => {
    void app.loadConfig();
  });

  const c = $derived(app.config);
  const pt = $derived(lang() === 'pt');
  $effect(() => {
    document.title = `${t().howItKeeps} · ${c.app_name}`;
  });
</script>

{#snippet scheme()}
  <pre class="code">pw     = PBKDF2-HMAC-SHA256(password, salt = seed, 600 000 rounds)
key    = HKDF-SHA256(seed ‖ pw, "gopaste/v1 encryption")   AES-256-GCM
access = HKDF-SHA256(seed, "gopaste/v1 access")
proof  = HKDF-SHA256(pw, "gopaste/v1 password")</pre>
{/snippet}

<div class="page">
  <TopBar newButton />
  <main>
    <h1><ShieldCheck size={22} /> {t().howAppKeeps(c.app_name)}</h1>
    {#if pt}
      <p class="lead">
        O seu segredo é criptografado no seu navegador antes de ser enviado, e a chave nunca chega ao servidor: ela viaja dentro do link,
        depois do <code>#</code>, uma parte do endereço que os navegadores não enviam. O servidor guarda um texto cifrado que não consegue
        ler, e o apaga quando o link é usado ou expira.
      </p>

      <section>
        <h2>O que acontece com um segredo</h2>
        <ul>
          <li>
            <strong>Ele expira.</strong> Um link funciona por no máximo {duration(c.max_ttl)} ({duration(c.default_ttl)}, a menos que quem
            envia escolha outro prazo). Depois, tudo sobre ele é apagado.
          </li>
          <li>
            <strong>Ele se autodestrói.</strong> Pode ser aberto quantas vezes quem enviou escolheu ({c.default_views === 1 ? 'uma' : c.default_views} por padrão, até {c.max_views}). A
            última abertura apaga o texto cifrado na hora.
          </li>
          <li>
            <strong>Pré-visualizações não contam.</strong> Abrir a página não gasta nada: só o botão <em>Revelar</em> gasta. Apps de chat e
            filtros de e-mail que carregam links para mostrar uma prévia ou verificá-los não conseguem queimar um segredo.
          </li>
          <li>
            <strong>A senha é uma segunda tranca.</strong> Com ela, o link sozinho não abre nada. Com <em>Exigir senha</em> ligado, o formulário gera uma senha forte.
            {#if c.max_attempts > 0}Depois de {t().wrongPasswords(c.max_attempts)} o segredo é destruído, então ela não pode ser adivinhada.{/if}
            O mais seguro é mandá-la por outro canal que não o do link.
          </li>
          <li>
            <strong>Quem envia pode voltar atrás.</strong> Pode excluir o segredo até ele ser aberto, e ver se e quando foi aberto{c.view_log
              ? ', e de qual endereço e navegador'
              : ''}: se ele foi aberto antes de chegar a você, a página avisa.
          </li>
          <li>
            <strong>Quem recebe pode apagar.</strong> Quando o segredo pode ser aberto mais de uma vez, quem o abriu pode excluí-lo logo depois
            de copiar, em vez de esperar ele expirar. Para isso precisa do mesmo que para abrir: o link inteiro e a senha, e uma senha errada
            conta como tentativa.
          </li>
          <li>
            <strong>Arquivos</strong> viajam do mesmo jeito, criptografados, até {t().files(c.max_files)} de {bytes(c.max_file_size)} cada, e
            sempre são baixados, nunca exibidos.
          </li>
        </ul>
      </section>

      <section>
        <h2>O que o servidor sabe</h2>
        <ul>
          <li>O texto cifrado, o tamanho dele, quando expira, quantas aberturas restam e se tem senha.</li>
          <li>
            Hashes de duas provas que o navegador deriva: uma de que quem chama tem o link, outra de que sabe a senha. O ID que aparece num
            endereço, como no log de um proxy, não basta para abrir um segredo, queimá-lo ou sequer saber que ele existe.
          </li>
          {#if c.view_log}
            <li>Só para quem enviou: quando cada abertura aconteceu, e o endereço IP e o navegador de quem abriu.</li>
            <li>
              Depois que o segredo é destruído pela última abertura, quem tem o link completo também vê o endereço IP e o navegador dessa
              abertura, para saber quem o abriu.
            </li>
          {:else}
            <li>Só para quem enviou: quando cada abertura aconteceu (não de onde: este servidor não registra).</li>
          {/if}
          <li>Nunca o texto, os nomes ou o conteúdo dos arquivos, a chave ou a senha.</li>
        </ul>
      </section>

      <section>
        <h2>O que fica no seu navegador</h2>
        <p>
          Os links que você cria aparecem em <em>Seus links recentes</em>, guardados só neste navegador (no localStorage), com a chave que
          permite excluí-los. Com <em>Lembrar meus links</em> ligado no menu, que é o padrão, o link completo e a senha também ficam
          guardados, para você copiá-los de novo; eles são apagados assim que o segredo é usado, excluído ou expira.
        </p>
        <p>
          Isso tem um custo: enquanto o segredo pode ser aberto, quem tiver acesso a este navegador (o computador desbloqueado, uma extensão
          maliciosa) também pode abri-lo. A exposição dura no máximo o prazo do segredo, e se alguém abrir antes, quem deveria receber vê
          que ele já foi aberto. Em computador compartilhado, desligue <em>Lembrar meus links</em>: o que estava guardado é apagado na hora.
        </p>
      </section>

      <section>
        <h2>Exatamente</h2>
        <p>
          O link leva uma semente aleatória de 256 bits. Dela, e da senha quando existe, o navegador deriva com a Web Crypto API:
        </p>
        {@render scheme()}
        <p>
          O texto e os nomes dos arquivos vão num manifesto completado até um múltiplo de 256 bytes, para o tamanho de uma senha curta não
          aparecer. O manifesto e cada arquivo são selados com AES-256-GCM, um nonce aleatório e o papel de cada um como dado adicional, para
          o servidor não conseguir trocá-los de lugar. O servidor guarda o SHA-256 de <code>access</code> e de <code>proof</code> e os
          exige antes de entregar qualquer coisa; a verificação, a contagem de aberturas e o apagamento acontecem num único passo atômico no
          Redis.
        </p>
        <p>
          As páginas só aceitam os próprios scripts e só falam com este servidor, então um segredo descriptografado não tem para onde ir. A
          chave sai da barra de endereço assim que o segredo é revelado.
        </p>
      </section>

      <section>
        <h2>O que ele não consegue fazer</h2>
        <ul>
          <li>Quem tiver o link inteiro (e a senha, se houver) consegue abrir o segredo: trate o link como o próprio segredo.</li>
          <li>Mandar a senha na mesma mensagem que o link é prático, mas aí quem ler a mensagem leva as duas coisas.</li>
          <li>Depois de revelado, o segredo está na tela de quem recebeu e onde quer que ele seja copiado.</li>
          <li>
            A criptografia só é tão confiável quanto o código que o servidor manda ao navegador. Esse código é
            <a href={REPO_URL} target="_blank" rel="noopener">aberto</a>, e é o mesmo para todo mundo.
          </li>
        </ul>
      </section>
    {:else}
      <p class="lead">
        Your secret is encrypted in your browser before it is sent, and the key never reaches the server: it travels inside the link, after
        the <code>#</code>, a part of addresses that browsers do not send. The server keeps ciphertext it cannot read, and erases it when the
        link is used up or expires.
      </p>

      <section>
        <h2>What happens to a secret</h2>
        <ul>
          <li>
            <strong>It expires.</strong> A link works for at most {duration(c.max_ttl)} ({duration(c.default_ttl)} unless the sender picks
            otherwise). Then everything about it is erased.
          </li>
          <li>
            <strong>It burns.</strong> It can be opened as many times as the sender chose ({c.default_views === 1 ? 'once' : t().times(c.default_views)} by default, up to {c.max_views}). The last
            view erases the ciphertext at once.
          </li>
          <li>
            <strong>Previews don't count.</strong> Opening the page uses nothing up: only the <em>Reveal</em> button does. Chat apps and mail
            scanners that load links to preview or check them can't burn a secret.
          </li>
          <li>
            <strong>A password is a second lock.</strong> With one, the link alone opens nothing. With <em>Require a password</em> on, the form makes up a strong one.
            {#if c.max_attempts > 0}After {t().wrongPasswords(c.max_attempts)} the secret is destroyed, so it can't be guessed.{/if}
            Safest sent some other way than the link.
          </li>
          <li>
            <strong>Its sender can take it back.</strong> Whoever made a link can delete it until it is opened, and see whether and when it
            was opened{c.view_log ? ', and from which address and browser' : ''}: if it was opened before it reached you, the page tells you
            so.
          </li>
          <li>
            <strong>Its recipient can delete it.</strong> When a secret can be opened more than once, whoever opened it can delete it right
            after copying it, rather than leave it until it expires. That takes what opening it takes: the whole link and the password, and
            a wrong password counts as a try.
          </li>
          <li>
            <strong>Files</strong> travel the same way, encrypted, up to {t().files(c.max_files)} of {bytes(c.max_file_size)} each, and are
            always downloaded, never displayed.
          </li>
        </ul>
      </section>

      <section>
        <h2>What the server knows</h2>
        <ul>
          <li>The ciphertext, its size, when it expires, how many views are left and whether it has a password.</li>
          <li>
            Hashes of two proofs the browser derives: one that the caller has the link, one that they know the password. The ID in an
            address, as it shows in a proxy's log, is not enough to open a secret, burn it or even learn that it exists.
          </li>
          {#if c.view_log}
            <li>For the sender only: when each view happened, and the viewer's IP address and browser.</li>
            <li>
              Once the last view destroys the secret, whoever has the whole link also sees the IP address and browser of that view, to tell
              who opened it.
            </li>
          {:else}
            <li>For the sender only: when each view happened (not from where: this server doesn't record it).</li>
          {/if}
          <li>Never the text, the file names or contents, the key or the password.</li>
        </ul>
      </section>

      <section>
        <h2>What stays in your browser</h2>
        <p>
          Links you make are listed under <em>Your recent links</em>, kept in this browser only (localStorage), with the key that lets you
          delete them. With <em>Remember my links</em> on in the menu, as it is by default, the whole link and the password are kept too, so
          you can copy them again; they are erased as soon as the secret is used up, deleted or expires.
        </p>
        <p>
          That has a cost: while a secret can be opened, whoever gets at this browser (an unlocked computer, a malicious extension) can open
          it too. That lasts no longer than the secret's lifetime, and if someone opens it first, its recipient sees that it was opened. On a
          shared computer, turn <em>Remember my links</em> off: what was kept is erased at once.
        </p>
      </section>

      <section>
        <h2>Exactly</h2>
        <p>The link carries a random 256-bit seed. From it, and the password when there is one, the browser derives with the Web Crypto API:</p>
        {@render scheme()}
        <p>
          The text and the file names go in a manifest padded to a multiple of 256 bytes, so the length of a short password doesn't show.
          The manifest and each file are sealed with AES-256-GCM, a random nonce and their role as additional data, so the server can't swap
          them around. It stores SHA-256 of <code>access</code> and <code>proof</code> and asks for them before it hands anything out; the
          check, the count of views and the erasing happen in one atomic step in Redis.
        </p>
        <p>
          The pages allow no scripts but their own and talk to no server but this one, so a decrypted secret has nowhere else to go. The
          key leaves the address bar once a secret is revealed.
        </p>
      </section>

      <section>
        <h2>What it can't do</h2>
        <ul>
          <li>Anyone who has the whole link (and the password, if any) can open the secret: treat the link as the secret itself.</li>
          <li>Sending the password in the same message as the link is convenient, but then whoever reads the message has both.</li>
          <li>Once revealed, the secret is on the recipient's screen and in what they copy it to.</li>
          <li>
            The encryption is only as trustworthy as the code the server sends to the browser. That code is
            <a href={REPO_URL} target="_blank" rel="noopener">open source</a>, and is the same for everyone.
          </li>
        </ul>
      </section>
    {/if}
    <OpenSource />
  </main>
</div>

<style>
  main {
    display: grid;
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
    gap: 8px;
    padding-top: 14px;
  }
  h2 {
    color: var(--text);
    font-size: 15px;
    letter-spacing: -0.01em;
  }
  ul {
    display: grid;
    gap: 6px;
    margin: 0;
    padding-left: 20px;
  }
  strong {
    color: var(--text);
  }
  .code {
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
    font-size: 12px;
  }
</style>
