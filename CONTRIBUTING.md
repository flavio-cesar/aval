# Como contribuir

Conserto pequeno pode vir direto num pull request. Para mudança grande ou ideia nova, abra uma issue antes, para ninguém trabalhar à toa. Pode escrever em português ou inglês.

## Montar e testar

Precisa de Go 1.27, Node 22 ou mais novo e Git. No Windows, use o Git Bash.

```bash
bash montar.sh
go vet ./...
go test ./...
```

Rode o `montar.sh` antes dos testes: o programa leva a tela dentro dele. Com um JDK 17 instalado, os testes também exercitam o código de rede do aplicativo de Android. Sem ele, essa parte é pulada.

Para mexer sem encostar no seu painel de verdade, use outra pasta e outra porta:

```bash
PAINEL_PASTA=/tmp/aval-teste ./painel -porta 4795
```

`node web/ferramentas/jornada.mjs` faz o caminho inteiro num Chrome sem janela: cria o acesso, liga um agente, pergunta e responde.

## O que ajuda a entrar

- Um assunto por pull request, com o problema que ele resolve.
- Conserto de defeito vem com um teste que falhava antes.
- Nomes, textos e comentários em português, como o resto do código.
- Mudou a tela? Ponha uma imagem de antes e uma de depois, com dados inventados.
- Não mande o `painel.apk` refeito. Ele é assinado com a chave do projeto, e um APK de outra chave não atualiza o de ninguém.
- Banco novo pede migração nova em `interno/banco/migracoes`. As que já saíram não mudam.

O que você mandar entra sob a mesma licença do projeto, a [AGPL-3.0](LICENSE). Falha de segurança tem caminho próprio: [SECURITY.md](SECURITY.md).
