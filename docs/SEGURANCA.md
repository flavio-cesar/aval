# Segurança

## Quem consegue abrir

| De onde | O que acontece |
|---|---|
| Outro computador da rede | Não abre. O painel só escuta em `127.0.0.1` |
| Outra pessoa no mesmo computador | Vê a tela de entrar e para na senha |
| Celular da rede sem convite | Encontra a porta 4786 fechada, ou cifrada e recusada se você já ligou um celular |
| Celular ligado por você | Chega à tela de entrar e ainda precisa da senha |
| Internet | Não alcança, a não ser que você ligue uma ponte, um túnel ou o modo servidor |

Se você puser o painel num servidor aberto, a senha é a única barreira contra quem achar o endereço. Quem entra vê todas as perguntas e responde no seu lugar.

O modo `exemplo` usa uma senha pública. Não guarde nada nele.

## O que o painel garante
- **Agente não responde.** A chave de agente só entra em `/agente/v1` e `/mcp`. Responder exige a sessão, aberta com senha.
- **Um agente não vê o outro.** Perguntas, respostas e decisões antigas são separadas por chave. Duas conversas com a mesma chave são o mesmo agente.
- **Mudou, você fica sabendo.** Se o texto muda depois que você leu, a tela mostra o antes e o depois, inclusive de links e imagens, e só aceita resposta depois que você diz que viu.
- **Sua correção não some.** Enquanto o agente não lê o seu "pare", ele não consegue mexer na pergunta.
- **O sim de uma ação sem volta não serve para outra**, mesmo com o assunto igual.
- **Texto de agente é só texto.** A tela não interpreta HTML nem Markdown, mostra o endereço real dos links, tira letra invisível e texto invertido, e recusa palavra com alfabetos misturados. Imagem é conferida pelo conteúdo; SVG não entra.
- **Chave ou senha dentro de uma pergunta é recusada**, nos formatos mais comuns.
- **Senhas** com Argon2id e freio de tentativas. Chaves e sessões ficam no banco só como resumo.
- **Site de fora não usa a sua sessão**, e o painel local só atende por `localhost`. Outro programa em `localhost` recebe o cookie, mas não o selo que fica no navegador, e sem ele nada abre.
- **Um agente não derruba os outros.** Perguntas, versões, frentes, imagens e esperas têm limite por agente.

## O que ele não garante
- **Quem controla a ponte** sabe quando e quanto você usa o painel no celular, e pode tirá-la do ar. Não consegue ler nem responder.
- **Agente no mesmo computador, com acesso aos seus arquivos.** Ele pode mexer no banco, trocar a sua senha com `painel senha`, desligar o painel com `painel parar` ou ler os arquivos do navegador. Para uma barreira de verdade, ponha o painel em outra máquina.
- **Outro programa seu na mesma porta, com o painel desligado.** Ele pode receber o que o navegador guarda e se passar pelo painel. Se você roda programas em que não confia, deixe o painel sempre ligado, ou em outra máquina.
- **Quem conta o andamento.** Qualquer agente ligado pode dizer como vai uma frente. A tela de Frentes mostra o nome de quem disse.
- **Que a pergunta seja honesta.** Um agente enganado pode descrever uma coisa e fazer outra. O painel guarda o texto exato que você aprovou, mas não vigia o que o agente faz.
- **Que toda ação sem volta seja reconhecida.** Se o agente não avisa, o painel procura palavras como apagar, publicar e enviar. Dá para escapar dessa procura.

## Num servidor
Use sempre com https: `-dominio` liga sozinho, e `-atras-de-proxy` com `-dominio` usa o do Caddy ou do Nginx. No Windows, deixe a pasta de dados dentro da sua pasta de usuário: em outro lugar, outras contas do computador podem ler. Proteja a pasta de dados e guarde uma cópia dela com o `chave.txt`.

## O que já foi feito
Em 22/12/2026, uma revisão feita dentro do projeto atacou o programa rodando, em três rodadas. Nenhum agente conseguiu responder no lugar do dono. O que ela achou foi corrigido e virou teste, em `interno/servidor/auditoria_test.go`. Nenhuma empresa de segurança avaliou o Aval. Falta testar com proxy e certificado de verdade antes de recomendar para servidor.

## Achou uma falha?
Não abra um relato público. Veja [SECURITY.md](../SECURITY.md).
