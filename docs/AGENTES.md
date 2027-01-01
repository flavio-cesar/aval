# Para quem vai perguntar

Nos comandos desta página, `painel` é o programa que você baixou ou montou. Rode na pasta dele, como `./painel`, ou diga o caminho inteiro.

## Com MCP

`painel agente "Claude Code" -em claude` já registra o painel no Claude Code. Para o Codex, `-em codex`. Sem `-em`, ele só mostra o comando. As ferramentas:

| Ferramenta | Para quê |
|---|---|
| `perguntar` | Põe uma decisão no painel e volta na hora com o id |
| `respostas` | Busca o que já foi respondido. Use quando a pessoa pedir |
| `atualizar_pergunta` | Muda o texto. Resposta que você ainda não leu deixa de valer |
| `retirar_pergunta` | Tira o que perdeu o sentido |
| `andamento` | Conta como vai a frente: rodando, pronto ou parado |
| `buscar_decisoes` | Procura no que já foi decidido |
| `assumir_frente` | Traz as perguntas de uma conversa que terminou |
| `ligar_celular` | Mostra o QR Code e o código para ligar um celular. Só no mesmo computador |

Se o agente só aceita MCP por HTTP, o endereço é `http://localhost:4785/mcp`, com `Authorization: Bearer <chave>`. Mande também `X-Conversa` com um nome por conversa, para uma não ler a resposta da outra.

## Sem MCP

```bash
painel perguntar perguntas.json
painel esperar p-abc12345
```

`perguntas.json` é um objeto ou uma lista. Quem lê não lembra do que você estava fazendo, então conte a situação antes de pedir a decisão:

```json
{
  "frente": "App de Treino",
  "tipo": "escolha",
  "titulo": "Qual cor principal eu uso no app?",
  "contexto": "O app tem 15 telas e só a primeira está pronta. As outras 14 esperam a cor dos botões e dos números.",
  "decisao": "Escolher a cor dos botões e dos números do app inteiro.",
  "recomendacao": "Verde-limão. É o que mais aparece no fundo preto.",
  "opcoes": [
    {"nome": "Verde-limão", "explica": "Aparece bem no preto e no sol.", "recomendada": true},
    {"nome": "Azul claro", "explica": "Perde um pouco de força no sol."},
    {"nome": "Branco", "explica": "Discreto. As fotos viram o destaque."}
  ],
  "urgencia": "agora",
  "assunto": "cor-principal"
}
```

| `tipo` | Quando usar | Precisa de |
|---|---|---|
| `sim_nao` (padrão) | Autorizar ou recusar uma coisa | `se_sim` e `se_nao` |
| `escolha` | Uma entre várias | `opcoes`, de 2 a 12 |
| `varias` | Pode marcar mais de uma | `opcoes`, de 2 a 12 |
| `aberta` | Só a pessoa sabe a resposta | nada além do título |

Em qualquer tipo, ela também pode escrever, recusar, pedir explicação, deixar para depois ou dispensar.

Todos os campos:

| Campo | Precisa? | O que é |
|---|---|---|
| `frente` | sim | Nome do projeto, sempre igual |
| `titulo` | sim | A pergunta em uma frase, até 160 letras |
| `tipo` | não | `sim_nao`, `escolha`, `varias` ou `aberta` |
| `contexto` | ajuda muito | O que está acontecendo, em palavras simples, até 3.000 letras |
| `decisao` | ajuda muito | O que exatamente ela precisa decidir, até 300 letras |
| `se_sim`, `se_nao` | em `sim_nao` | O que acontece em cada caso |
| `recomendacao` | ajuda muito | O que você faria e por quê |
| `recomenda` | não | `sim` ou `nao`, para marcar o botão |
| `texto` | não | Texto inteiro para revisar, até 20.000 letras. Ela pode corrigir ali mesmo |
| `opcoes` | em `escolha` e `varias` | Cada uma com `nome`, `explica`, `recomendada` e `sem_volta` |
| `imagens` | não | Até 6 caminhos de PNG, JPEG, WebP ou GIF |
| `links` | não | Até 6, como `{"nome": "Ver a página", "url": "https://..."}` |
| `sem_volta` | se for o caso | `apagar`, `gastar`, `publicar`, `enviar` ou `outra` |
| `urgencia` | não | `agora` (o trabalho parou), `hoje` ou `quando_der` |
| `assunto` | ajuda muito | Nome curto e estável da dúvida, para não repetir |
| `o_que_mudou` | ao repetir | Obrigatório para perguntar de novo algo já decidido |
| `conversa` | não | Quem recebe a resposta. O padrão é a sua conversa |

Campo com nome errado é recusado.

Depois do toque, a pessoa tem 6 segundos para desfazer, ou 10 em ação sem volta. Só então a resposta fica disponível.

A resposta volta para a **conversa** que perguntou. No terminal, ela é a pasta em que você está, ou a sessão do Claude Code e do Codex. Mudou de pasta? Use o id, ou `painel assumir "Loja de Velas"`.

As respostas se **acumulam** no painel. `painel respostas` leva o que já foi respondido, e é para rodar quando a pessoa mandar. `painel esperar` fica aguardando até ela tocar em Entregar, e termina nessa hora. No Claude Code, rode em segundo plano: o fim do comando acorda o agente.

| Saída do `esperar` | Quer dizer |
|---|---|
| 0 | Chegou resposta, uma por linha, em JSON |
| 3 | O prazo acabou sem resposta. **Não é um sim** |
| 4 | Não há pergunta esperando nesta conversa |

## O que volta

```json
{"pergunta":"p-abc12345","decisao":"sim","palavras":"pode, mas às 19h","autoriza":true,"como_agir":"..."}
```

- `decisao`: `sim`, `nao`, `escolha`, `texto`, `explica` (não entendeu: reescreva) ou `dispensa` (tirou da lista sem decidir; não é sim).
- `escolhidas`: os nomes das opções marcadas.
- `texto_final`: o texto que você mandou, como ela corrigiu.
- `palavras`: exatamente o que ela escreveu.
- `autoriza`: só é `true` quando ela disse sim ou escolheu, e só para aquela pergunta.
- `repetida`: já foi entregue antes e você não confirmou.
- `corrige`: ela mudou de ideia. Pare e siga a nova.
