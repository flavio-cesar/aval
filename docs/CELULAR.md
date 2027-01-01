# O painel no celular

O painel roda no seu computador, e o aplicativo de Android fala direto com ele. Não há servidor no meio: nem nosso, nem de ninguém. Fora de casa, você escolhe o caminho: uma rede privada ou uma ponte sua.

Nos comandos desta página, `painel` é o programa que você baixou ou montou. Rode na pasta dele, como `./painel`, ou diga o caminho inteiro.

## Ligar

1. Instale o APK. Ele já vem dentro do painel: em **Ajustes**, toque em **Ligar celular** e em **Baixar o aplicativo**. Pelo terminal, `painel celular -apk PASTA` copia o arquivo para onde você quiser.
2. No aplicativo, leia o QR Code que aparece em **Ligar celular**. Também dá para colar o código em texto ou digitar o endereço e o código curto.
3. Entre com seu e-mail e sua senha do painel.

O aplicativo não está na Play Store, então o Android pede licença para instalar. O Google também começou a exigir cadastro de quem distribui aplicativo fora da loja, e o nosso ainda não tem. Se o seu aparelho recusar, instale pelo cabo com `adb install` ou use o painel pelo navegador, no fim desta página.

Na primeira vez, o Windows pergunta se o painel pode usar a rede: toque em Permitir. Sem isso, o celular não alcança o computador.

Sem abrir a tela, `painel celular` mostra o QR Code e o código no terminal e salva a imagem. Um agente ligado por MCP, no mesmo computador, faz o mesmo com a ferramenta `ligar_celular` e mostra na conversa.

O código vale por 10 minutos e liga um celular só. Se der erro no meio, repita com o mesmo código: tentativa que falha não gasta, e o mesmo celular pode usar de novo. Para desligar um aparelho, use a lixeira ao lado dele em Ajustes: ele cai na hora.

## Em casa e na rua

| Situação | O que acontece |
|---|---|
| Mesmo Wi-Fi | Tudo funciona, sem mais nada. Se o roteador trocar o endereço do computador, o aplicativo procura pelo nome dele e pela ponte |
| Na rua, com ponte | Funciona sozinho em qualquer internet. O aplicativo tenta a rede de casa primeiro e a ponte depois |
| Na rua, sem ponte | Precisa de um caminho até o computador. O mais simples é o [Tailscale](https://tailscale.com/download), gratuito para uso pessoal: instale nos dois com a mesma conta. O aplicativo descobre o endereço sozinho na próxima vez que se ligar em casa |
| Computador desligado ou fora de alcance | O que já tinha baixado aparece, e dá para responder. A resposta sai sozinha quando ele voltar. Aviso novo só chega depois |

Os avisos chegam pela ligação com o computador, sem passar pelo Google. Por isso o Android mostra uma notificação fixa e discreta. Alguns fabricantes fecham aplicativos para poupar bateria: se os avisos pararem, tire a economia de bateria do aplicativo.

## Ponte

A ponte é um programa pequeno, num servidor seu com endereço público. O painel abre conexões de saída até ela, então não é preciso mexer no roteador. Ela só repassa bytes: a cifra vai do celular ao computador, e a ponte não lê nem guarda pergunta ou resposta.

1. No computador, `painel ponte ponte.seusite.com:8443` guarda o endereço e mostra a chave pública deste painel. Feche o painel e abra de novo.
2. Monte com `GOOS=linux GOARCH=amd64 go build -o ponte-linux ./ponte` e copie para o servidor.
3. Ponha a chave pública no arquivo `paineis.txt`, uma por linha, e ligue com `ponte -escuta :8443 -paineis paineis.txt`. O arquivo `ponte/ponte.service` é um modelo para o systemd, com usuário próprio e limite de memória. Abra só essa porta no firewall.
4. Celular já ligado aprende a ponte na próxima vez que falar com o painel. Um novo lê o endereço no QR Code.

`painel ponte desligar` volta atrás. O que a ponte sabe: a hora, o tamanho e os endereços de internet de cada conexão.

## Como a ligação é protegida

- A porta do celular (4786, uma acima da do painel) só abre enquanto há um código valendo ou um celular ligado.
- A conversa é cifrada com TLS. O QR Code leva a impressão digital do certificado do seu painel, e o aplicativo recusa qualquer outro computador.
- O código não passa pela rede. Cada lado prova que o conhece, com HMAC amarrado ao certificado. Dez códigos errados gastam o código.
- Cada celular tem um token próprio, criado nele. No painel fica só o resumo.
- Na ponte, o painel prova quem é com uma assinatura, e o servidor só guarda a chave pública. Quem não conhece a sala do painel, que vai dentro do convite, não chega até ele. Há limite de conexões e de tentativas por rede. Quem não tem token não chega nem na tela de entrar, e quem tem ainda precisa da senha.
- Quando um celular novo se liga, os outros aparelhos são avisados.
- No celular, a tela passa por uma porta que só existe dentro do aparelho. Outro aplicativo do mesmo celular conseguiria abrir a tela de entrar por ali, e pararia na senha.

## Montar o APK

`go test ./interno/servidor -run TestAplicativo` roda o código de rede do aplicativo no computador, sem Android.

`bash celular/montar.sh` precisa do SDK do Android (platforms/android-36 e build-tools/35.0.0) e de um JDK 17 ou mais novo, sem Gradle. Aumente `VERSAO` a cada lançamento e guarde a chave de assinatura: só um APK assinado com ela atualiza o anterior.

## iPhone, ou sem o aplicativo

O painel também se instala pelo navegador, pela rede do Tailscale:

1. No computador, `tailscale serve --bg 4785` mostra um endereço parecido com `https://meu-pc.nome-da-rede.ts.net`.
2. Ligue o painel com `painel -celular meu-pc.nome-da-rede.ts.net`.
3. Abra o endereço no celular, entre e escolha **Instalar aplicativo** (no iPhone, Compartilhar e Adicionar à Tela de Início). Os avisos passam pelo serviço do Google ou da Apple, cifrados.

> Este segundo caminho foi testado só com um proxy simulado, não com o Tailscale de verdade.
