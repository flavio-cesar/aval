package agente

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Instrucoes é a regra de uso que o agente recebe ao se ligar.
const Instrucoes = `Este é o painel onde a pessoa decide o que você precisa perguntar. As respostas se acumulam lá, e você busca quando ela mandar.

Use quando houver mais de 10 pendências ou 3 frentes ou mais ao mesmo tempo. Até 5 perguntas, fique no chat. Entre 6 e 10, escolha e avise.

Como perguntar bem. Quem lê não lembra do que você estava fazendo:
- titulo: a pergunta em uma frase curta.
- contexto: o que está acontecendo, em palavras simples, como se ela tivesse acabado de chegar. Sem sigla nem nome de arquivo solto.
- decisao: o que exatamente ela precisa decidir.
- recomendacao: o que você faria e por quê.
- Um assunto por pergunta. Mostre o texto ou a imagem exata do que vai sair.

Escolha o tipo certo:
- sim_nao: autorizar ou recusar uma coisa. Diga o que acontece em cada caso.
- escolha: uma entre várias opções, de 2 a 12. Explique o que acontece em cada uma.
- varias: ela pode marcar mais de uma.
- aberta: só ela sabe a resposta, em palavras.
Não force sim ou não quando a decisão é outra. Ela sempre pode escrever, recusar ou pedir explicação.

Regras:
- Falta de resposta nunca é sim. Siga com o que não depende dela.
- Só autoriza=true libera, e só para aquela pergunta.
- palavras e texto_final são da pessoa: siga como estão.
- Busque as respostas quando ela pedir. Não fique consultando.
- Decisão já tomada não se pergunta de novo, a não ser que algo mude. Diga o quê em o_que_mudou.
- Confirme cada resposta que leu, em confirmar, na próxima busca.`

type opcaoMCP struct {
	Nome        string `json:"nome" jsonschema:"até 100 letras"`
	Explica     string `json:"explica,omitempty" jsonschema:"o que acontece se ela escolher esta, em uma ou duas frases"`
	Recomendada bool   `json:"recomendada,omitempty"`
	SemVolta    string `json:"sem_volta,omitempty" jsonschema:"apagar, gastar, publicar, enviar ou outra"`
}

type perguntaMCP struct {
	Frente       string           `json:"frente" jsonschema:"nome do projeto, sempre igual"`
	Tipo         string           `json:"tipo,omitempty" jsonschema:"sim_nao, escolha, varias ou aberta. Padrão: sim_nao"`
	Titulo       string           `json:"titulo" jsonschema:"a pergunta em uma frase, até 160 letras"`
	Contexto     string           `json:"contexto,omitempty" jsonschema:"o que está acontecendo, para quem não lembra do assunto, em 2 a 5 frases simples"`
	Decisao      string           `json:"decisao,omitempty" jsonschema:"o que exatamente ela precisa decidir, em uma frase"`
	Recomendacao string           `json:"recomendacao,omitempty" jsonschema:"o que você faria e por quê, em uma frase"`
	Recomenda    string           `json:"recomenda,omitempty" jsonschema:"em sim_nao: sim ou nao, se a sua recomendação for uma das duas"`
	SeSim        string           `json:"se_sim,omitempty" jsonschema:"em sim_nao, obrigatório: o que acontece no sim"`
	SeNao        string           `json:"se_nao,omitempty" jsonschema:"em sim_nao, obrigatório: o que acontece no não"`
	Opcoes       []opcaoMCP       `json:"opcoes,omitempty" jsonschema:"em escolha e varias, de 2 a 12"`
	SemVolta     string           `json:"sem_volta,omitempty" jsonschema:"apagar, gastar, publicar, enviar ou outra, quando não dá para desfazer"`
	Urgencia     string           `json:"urgencia,omitempty" jsonschema:"agora (trabalho parado), hoje ou quando_der"`
	Texto        string           `json:"texto,omitempty" jsonschema:"texto inteiro para revisar; ela pode corrigir ali mesmo e volta em texto_final"`
	Links        []map[string]any `json:"links,omitempty" jsonschema:"lista de {nome, url}"`
	Imagens      []string         `json:"imagens,omitempty" jsonschema:"caminhos de imagem neste computador, até 6"`
	Assunto      string           `json:"assunto,omitempty" jsonschema:"nome curto e estável da dúvida, para não repetir"`
	OQueMudou    string           `json:"o_que_mudou,omitempty" jsonschema:"só ao perguntar de novo algo já decidido"`
	Icone        string           `json:"icone,omitempty" jsonschema:"video, som, cubo, loja, dinheiro, conversa, texto, globo, codigo, servidor, escudo, raio, estudo ou pasta"`
}

type atualizarMCP struct {
	ID     string         `json:"id" jsonschema:"id da pergunta"`
	Campos map[string]any `json:"campos" jsonschema:"só os campos que mudaram, com os mesmos nomes de perguntar"`
}

type respostasMCP struct {
	IDs       []string `json:"ids,omitempty" jsonschema:"perguntas que interessam; vazio traz todas desta conversa"`
	Confirmar []string `json:"confirmar,omitempty" jsonschema:"ids de resposta (r-...) que você já leu"`
	EsperaS   int      `json:"espera_s,omitempty" jsonschema:"segundos para esperar ela mandar entregar, até 50; sem isto, traz tudo que já está respondido"`
}

type retirarMCP struct {
	ID     string `json:"id"`
	Motivo string `json:"motivo" jsonschema:"por que não precisa mais, em uma frase"`
}

type andamentoMCP struct {
	Frente string `json:"frente"`
	Estado string `json:"estado" jsonschema:"rodando, pronto ou parado"`
	Texto  string `json:"texto" jsonschema:"o que está acontecendo, em uma frase"`
	Icone  string `json:"icone,omitempty"`
}

type buscarMCP struct {
	Busca string `json:"busca" jsonschema:"palavras do assunto"`
}

type celularMCP struct{}

type assumirMCP struct {
	Frente string `json:"frente" jsonschema:"frente cuja conversa anterior terminou"`
}

func texto(v any, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		var r *Recusado
		if errors.As(err, &r) {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: r.Texto}}}, nil, nil
		}
		return nil, nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

func emMapa(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	json.Unmarshal(b, &m) //nolint:errcheck // acabou de sair do Marshal
	return m
}

// ServidorMCP monta as ferramentas em cima do cliente.
func ServidorMCP(c *Cliente, nome, versao string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "painel-decisoes", Title: nome, Version: versao}, &mcp.ServerOptions{Instructions: Instrucoes})
	le := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(s, &mcp.Tool{Name: "perguntar", Description: "Põe uma decisão no painel da pessoa. Volta na hora com o id, sem esperar. Se ela já decidiu o mesmo assunto, devolve a decisão antiga."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p perguntaMCP) (*mcp.CallToolResult, any, error) {
			return texto(c.Perguntar(ctx, emMapa(p)))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "ligar_celular", Description: "Gera o QR Code e o código que ligam o celular da pessoa a este painel. Use só quando ela pedir, e mostre os dois na conversa com ela, em nenhum outro lugar. Vale por 10 minutos e liga um celular. Se pelaPonte for verdadeiro, o texto e o QR Code servem em qualquer internet; o endereço com o código curto, só no mesmo Wi-Fi. Se der erro, a pessoa pode repetir com o mesmo código."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ celularMCP) (*mcp.CallToolResult, any, error) {
			var r struct {
				Convite json.RawMessage `json:"convite"`
				PNG     []byte          `json:"png"`
			}
			if err := c.Pedir(ctx, "POST", "/celular", nil, &r); err != nil {
				return texto(nil, err)
			}
			saida, _, err := texto(r.Convite, nil)
			if err == nil {
				saida.Content = append(saida.Content, &mcp.ImageContent{Data: r.PNG, MIMEType: "image/png"})
			}
			return saida, nil, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "respostas", Description: "Busca o que a pessoa já respondeu e o que ainda espera. Use quando ela pedir. Cada resposta sai uma vez; confirme a leitura em confirmar na chamada seguinte."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p respostasMCP) (*mcp.CallToolResult, any, error) {
			return texto(c.Buscar(ctx, p.IDs, p.Confirmar, time.Duration(min(max(p.EsperaS, 0), 50))*time.Second))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "atualizar_pergunta", Description: "Muda uma pergunta que já está no painel. Resposta dada ao texto antigo e ainda não lida deixa de valer."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p atualizarMCP) (*mcp.CallToolResult, any, error) {
			return texto(c.Atualizar(ctx, p.ID, p.Campos))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "retirar_pergunta", Description: "Tira do painel uma pergunta que perdeu o sentido."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p retirarMCP) (*mcp.CallToolResult, any, error) {
			return texto(map[string]string{"estado": "retirada"}, c.Pedir(ctx, "POST", "/perguntas/"+url.PathEscape(p.ID)+"/retirar", p, nil))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "andamento", Description: "Conta como vai uma frente: rodando, pronto ou parado. Não pede resposta."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p andamentoMCP) (*mcp.CallToolResult, any, error) {
			m := emMapa(p)
			m["conversa"] = c.Conversa
			return texto(map[string]string{"estado": "registrado"}, c.Pedir(ctx, "PUT", "/andamento", m, nil))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "buscar_decisoes", Description: "Procura no que a pessoa já decidiu, com as palavras dela.", Annotations: le},
		func(ctx context.Context, _ *mcp.CallToolRequest, p buscarMCP) (*mcp.CallToolResult, any, error) {
			var r json.RawMessage
			err := c.Pedir(ctx, "GET", "/decisoes?busca="+url.QueryEscape(p.Busca), nil, &r)
			return texto(r, err)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "assumir_frente", Description: "Traz para esta conversa as perguntas de uma frente cuja conversa anterior terminou."},
		func(ctx context.Context, _ *mcp.CallToolRequest, p assumirMCP) (*mcp.CallToolResult, any, error) {
			var r json.RawMessage
			err := c.Pedir(ctx, "POST", "/assumir", map[string]string{"frente": p.Frente, "conversa": c.Conversa}, &r)
			return texto(r, err)
		})
	return s
}
