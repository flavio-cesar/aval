# Aval

**Seus agentes perguntam, você decide.** Uma tela só para o que o Claude Code, o Codex e outros agentes precisam de você: aprove, negue, escolha entre opções ou escreva, no computador ou no celular. As respostas voltam para quem perguntou, com as suas palavras.

![Fila de perguntas com uma decisão aberta](docs/telas/computador.png)

*Tela com dados inventados.*

> **In English:** Aval is a local, self-hosted inbox for the decisions your AI agents need from you. Agents ask through MCP, HTTP or the command line; you approve, reject, choose or write back, on your computer or on Android, and the answer returns to the conversation that asked. One Go binary, one SQLite file, no cloud account. The interface and the docs are in Brazilian Portuguese. AGPL-3.0.

## O que é

- **Vale o que você leu.** Se a pergunta mudou depois, a tela mostra o que mudou e a resposta antiga não serve.
- **Sai uma vez.** Cada resposta vai para uma conversa só. Dá para desfazer antes de o agente ler e corrigir depois.
- **Silêncio não é sim.** Pergunta não vence e não tem resposta padrão. O agente só tem chave para perguntar.
- **Ação sem volta pede confirmação.** Apagar, gastar, publicar e enviar ficam marcados.
- **É seu.** Um programa só, com o banco num arquivo no seu computador.

## O que não é

- **Não é uma trava.** O painel registra o que você decidiu, mas não impede um agente de agir sem perguntar.
- **Não é para equipe.** Cada painel tem um dono só.
- **Não protege de um agente mal-intencionado** que já tem acesso aos seus arquivos. Leia [Segurança](docs/SEGURANCA.md).
- **Não está pronto para a internet aberta.** Foi feito para rodar no seu computador. O modo servidor existe, mas ainda não foi provado com certificado e proxy reais.
- Não há aplicativo para iPhone, e a tela só existe em português.

## Instalar

### Pronto para usar

No Windows ou no Linux, baixe o pacote do seu sistema em [Releases](https://github.com/flavio-cesar/aval/releases/latest) e extraia numa **pasta fixa**: os agentes guardam o caminho do programa. Não precisa instalar mais nada.

Abra um terminal nessa pasta e rode:

```bash
./painel exemplo
```

O navegador abre com perguntas inventadas. Toque em **Ver o exemplo**. No Linux, abra o endereço que aparece no terminal. Ctrl+C desliga.

O programa não tem assinatura paga, então o Windows pode avisar que não conhece quem fez. Para conferir se o arquivo é o mesmo que saiu daqui, compare a soma dele com a de `SOMAS.txt`, na mesma página:

```powershell
Get-FileHash aval-*-windows-amd64.zip
```

No Linux, `sha256sum -c SOMAS.txt --ignore-missing`. Bateu, no aviso do Windows vá em **Mais informações** e **Executar assim mesmo**.

### Montar do código

Precisa de [Go 1.27](https://go.dev/dl/), [Node 22](https://nodejs.org) ou mais novo e [Git](https://git-scm.com/downloads). No Windows, rode no **Git Bash**, que vem com o Git. A primeira montagem leva alguns minutos.

```bash
git clone https://github.com/flavio-cesar/aval.git
cd aval
bash montar.sh
```

O programa aparece nessa pasta. No macOS, este é o caminho.

## Usar de verdade

1. Ligue o painel e crie sua entrada no navegador:

   ```bash
   ./painel
   ```

2. Em outro terminal, na mesma pasta, conecte o agente. Isto registra o MCP `painel` no Claude Code. Para o Codex, use `-em codex`:

   ```bash
   ./painel agente "Claude Code" -em claude
   ```

3. Abra uma conversa nova com o agente e peça: "me pergunte uma coisa de teste pelo painel".

Com até cinco perguntas, o agente é orientado a ficar no chat. Quer tudo no painel? Diga isso a ele, ou escreva no seu `CLAUDE.md` ou `AGENTS.md`.

O painel precisa estar ligado para os agentes perguntarem. No Windows, ele pode ligar sozinho, sem janela:

```bash
./painel automatico
```

`./painel parar` desliga, e `./painel automatico desligar` volta atrás.

Os dados ficam em `.painel-decisoes`, na sua pasta de usuário. Para fazer uma cópia, desligue o painel e copie essa pasta. Para tirar tudo, feche as conversas dos agentes, rode `./painel automatico desligar`, `./painel parar` e `claude mcp remove painel --scope user`, e apague as duas pastas.

Para atualizar, feche as conversas dos agentes, desligue o painel e troque o programa pelo novo, na mesma pasta. Os dados continuam.

| Quero | Veja |
|---|---|
| Responder pelo celular | [docs/CELULAR.md](docs/CELULAR.md) |
| Ligar outro agente, ou usar sem MCP | [docs/AGENTES.md](docs/AGENTES.md) |
| Saber quem consegue entrar | [docs/SEGURANCA.md](docs/SEGURANCA.md) |

## O que depende do quê

| Parte | Windows | Linux | macOS |
|---|---|---|---|
| Painel, MCP e comandos | Usado e testado | Testado no Ubuntu 24.04, sem uso no dia a dia | O código compila, mas ninguém testou |
| Ligar junto com o computador | Sim | Ainda não | Ainda não |
| Celular | Android 8 ou mais novo, na mesma rede | Igual, sem teste | Igual, sem teste |
| Celular fora de casa | Tailscale ou uma ponte num servidor seu | Igual, sem teste | Igual, sem teste |

Nada exige programa pago nem conta. A internet só é usada para baixar ou montar o programa, para os avisos do navegador e para o celular fora de casa.

## No teclado

`S` sim, `N` não, `T` escrever, `Ctrl+Enter` enviar só o texto, `D` depois, `E` explica melhor, `J` e `K` próxima e anterior.

## Mexer no código

| Pasta | O que tem |
|---|---|
| `interno/decisoes` | As regras: versão, uma resposta por pergunta, entrega, histórico |
| `interno/contas` | O dono, as sessões e as chaves dos agentes |
| `interno/agente` | Ferramentas MCP e o cliente que os comandos usam |
| `interno/celular`, `celular` | Ligação cifrada com o aplicativo e o aplicativo de Android |
| `interno/ponte`, `ponte` | A ponte opcional para usar fora de casa |
| `interno/servidor` | As rotas: `/api` do dono, `/agente/v1` e `/mcp` dos agentes |
| `web` | A tela, em Vue |

`go test ./...` prova as regras, as permissões e a entrega. Quer mandar uma mudança? Leia [CONTRIBUTING.md](CONTRIBUTING.md). Achou uma falha de segurança? [SECURITY.md](SECURITY.md).

## Licença

Copyright (C) 2026 Flávio César. [AGPL-3.0](LICENSE): pode usar, mudar e distribuir de graça, até em empresa. Quem distribuir uma versão mudada, ou oferecer essa versão pela rede, precisa abrir o código dela. As peças de terceiros estão em [docs/LICENCAS.md](docs/LICENCAS.md).
