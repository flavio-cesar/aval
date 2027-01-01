package decisoes

import (
	"crypto/sha256"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/flavio-cesar/aval/interno/contas"
)

// Link para abrir ali mesmo. A tela mostra sempre o endereço de verdade.
type Link struct {
	Nome string `json:"nome"`
	URL  string `json:"url"`
}

// Opcao de uma escolha. Aceita também só o nome, em texto.
type Opcao struct {
	Nome        string `json:"nome"`
	Explica     string `json:"explica,omitempty"` // o que acontece se ela escolher esta
	Recomendada bool   `json:"recomendada,omitempty"`
	SemVolta    string `json:"sem_volta,omitempty"`
	Imagem      string `json:"imagem,omitempty"`
}

// UnmarshalJSON aceita "Azul" no lugar de {"nome":"Azul"}.
func (o *Opcao) UnmarshalJSON(b []byte) error {
	*o = Opcao{}
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &o.Nome)
	}
	type puro Opcao
	return LerCampos(b, (*puro)(o))
}

// Jeitos de decidir.
const (
	SimNao  = "sim_nao"
	Escolha = "escolha" // uma das opções
	Varias  = "varias"  // uma ou mais
	Livre   = "aberta"  // só escrevendo
)

// Conteudo é o que a pessoa lê. Mudou qualquer parte, é outra versão.
type Conteudo struct {
	Tipo         string   `json:"tipo,omitempty"` // vazio nas antigas: sim_nao
	Titulo       string   `json:"titulo"`
	Contexto     string   `json:"contexto,omitempty"` // o que está acontecendo
	Decisao      string   `json:"decisao,omitempty"`  // o que exatamente ele precisa decidir
	Recomendacao string   `json:"recomendacao,omitempty"`
	Recomenda    string   `json:"recomenda,omitempty"` // sim, nao ou vazio
	SeSim        string   `json:"se_sim,omitempty"`
	SeNao        string   `json:"se_nao,omitempty"`
	SemVolta     string   `json:"sem_volta,omitempty"`
	Opcoes       []Opcao  `json:"opcoes,omitempty"`
	Texto        string   `json:"texto,omitempty"` // para revisar
	Links        []Link   `json:"links,omitempty"`
	Imagens      []string `json:"imagens,omitempty"`
	// SemVoltaPor diz quem ligou a trava: o agente ou o painel, pelas palavras.
	SemVoltaPor string `json:"sem_volta_por,omitempty"`
}

// tiposSemVolta e as palavras que acusam cada um. É uma rede de segurança para
// quando o agente esquece de avisar, não uma garantia.
var tiposSemVolta = []struct {
	tipo     string
	palavras *regexp.Regexp
}{
	{"apagar", raiz(`apag\w*|jog\w+ fora|descart\w+|esvazi\w+|zer(?:o|ar|e) (?:o|a|os|as) |limp(?:o|ar|e) (?:o|a|os|as) (?:banco|base|disco|pasta|servidor|dados|tabela|c[oó]pias|backups?)|exclu[ia]\w*|delet\w*|remov\w+ (?:de vez|para sempre|tudo)|sobrescrev\w*|formatar|drop table|force[- ]push|reset --hard|rm -rf|wipe|purge`)},
	{"gastar", raiz(`gast\w*|cobr(?:o|ar|e)|pag(?:o|ar|amento|ue)|compr(?:o|ar|e)|contrat(?:o|ar|e)|assin(?:o|ar|e) (?:o|a|um|uma) (?:plano|servi[cç]o|contrato)|transfer\w*|recarreg\w*|buy|pay|purchase|spend`)},
	{"publicar", raiz(`public(?:o|ar|a|ado|ada|ue|amos)|post(?:o|ar|e) |lan[cç](?:o|ar|e|amento)|(?:sub(?:o|ir|a)|vai|coloc\w+|p[oô]\w*|entra) (?:para |pra |em |a |no )?(?:o )?(?:ar|produ[cç][aã]o)|deploy\w*|publish\w*|release`)},
	{"enviar", raiz(`envi(?:o|ar|a|e|ada|ado|amos)|mand(?:o|ar|a|e) |dispar(?:o|ar|a|e|amos)|respond(?:o|er) (?:ao|a|à|o) |e-?mail para|send|e-?mail to`)},
}

func raiz(s string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}])(` + s + `)(?:$|[^\p{L}])`)
}

var negado = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:sem|n[aã]o|nunca|nada [eé]|without|not|don't)(?:\s+(?:vou|vai|vamos|irei|preciso|precisa|posso|going to))?\s*$`)

// dobrar troca letras de enfeite pelas comuns, só para a procura e para comparar
// nomes: "𝐀pago", "apa\u0301go" e "aɡora" viram o que parecem.
func dobrar(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'ɡ':
			return 'g'
		case 'ɑ':
			return 'a'
		case 'ı':
			return 'i'
		}
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFKD.String(s))
}

// acharSemVolta procura no que acontece se a pessoa disser sim.
func acharSemVolta(textos ...string) string {
	for _, t := range tiposSemVolta {
		for _, s := range textos {
			s = dobrar(s)
			for _, m := range t.palavras.FindAllStringSubmatchIndex(s+" ", -1) {
				if !negado.MatchString(s[:min(m[2], len(s))]) {
					return t.tipo
				}
			}
		}
	}
	return ""
}

// segredos que nunca deveriam entrar numa pergunta.
var segredos = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY|\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|sk-(?:ant-|proj-)?[A-Za-z0-9_-]{24,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|xox[abprs]-[A-Za-z0-9-]{20,}|agente_[A-Za-z0-9_-]{40,}|(?:APP_USR|sk_live|rk_live)[-_][A-Za-z0-9-]{16,})`)

// invisivel diz se a letra não aparece na tela. Serve para esconder palavras da
// leitura e da procura.
func invisivel(r rune) bool {
	return unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || r == 0x2800 || r >= 0x180B && r <= 0x180F
}

// limpar tira o que não se vê e serve para enganar o olho. O que junta emoji
// (U+200D e U+FE0F) só fica depois de um símbolo.
func limpar(s string, linhas bool) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r\n", "\n")
	var b strings.Builder
	simbolo, numero := false, false
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			if !linhas {
				r = ' '
			}
		case r == 0x200D || r >= 0xFE00 && r <= 0xFE0F:
			if !simbolo || r == 0x200D && numero {
				continue
			}
			b.WriteRune(r)
			continue
		case unicode.IsControl(r), invisivel(r):
			continue
		}
		numero = r == '#' || r == '*' || r >= '0' && r <= '9' // viram emoji, como 1️⃣
		simbolo = numero || unicode.In(r, unicode.So, unicode.Sk, unicode.Sm)
		b.WriteRune(r)
	}
	s = b.String()
	if !linhas {
		return strings.Join(strings.Fields(s), " ")
	}
	return strings.TrimSpace(s)
}

// alfabetosMisturados acusa palavra que junta letra latina com cirílica ou
// grega, como "Аpago" com A russo: parece igual, mas escapa da procura.
func alfabetosMisturados(s string) bool {
	latina, outra := false, false
	for _, r := range s + " " {
		switch {
		case !unicode.IsLetter(r):
			latina, outra = false, false
		case unicode.Is(unicode.Latin, r):
			latina = true
		// Do grego, só as que se confundem com latinas: μs, TGFβ e cosθ passam.
		case unicode.In(r, unicode.Cyrillic, unicode.Armenian, unicode.Cherokee), strings.ContainsRune("ΑΒΕΖΗΙΚΜΝΟΡΤΥΧανορυιϲϳ", r):
			outra = true
		}
		if latina && outra {
			return true
		}
	}
	return false
}

func (c *Conteudo) validar() error {
	c.Tipo = strings.ReplaceAll(normalizar(c.Tipo), " ", "_")
	if c.Tipo == "" { // quem só manda opções quer uma escolha
		if c.Tipo = SimNao; len(c.Opcoes) > 0 && c.SeSim == "" && c.SeNao == "" {
			c.Tipo = Escolha
		}
	}
	faltaSim, faltaNao := "", ""
	switch c.Tipo {
	case SimNao:
		faltaSim, faltaNao = "Falta se_sim: o que acontece se a pessoa disser sim.", "Falta se_nao: o que acontece se a pessoa disser não."
	case Escolha, Varias:
		if len(c.Opcoes) < 2 {
			return contas.Recusa("opcoes", "Uma escolha precisa de pelo menos 2 opções.")
		}
	case Livre:
		if len(c.Opcoes) > 0 {
			return contas.Recusa("opcoes", "Pergunta aberta não tem opções. Use tipo escolha ou varias.")
		}
	default:
		return contas.Recusa("tipo", "tipo aceita sim_nao, escolha, varias ou aberta.")
	}
	campos := []struct {
		nome   string
		v      *string
		max    int
		linhas bool
		falta  string
	}{
		{"titulo", &c.Titulo, 160, false, "Falta o título: a pergunta em uma frase."},
		{"contexto", &c.Contexto, 3000, true, ""},
		{"decisao", &c.Decisao, 300, false, ""},
		{"recomendacao", &c.Recomendacao, 400, true, ""},
		{"se_sim", &c.SeSim, 300, false, faltaSim},
		{"se_nao", &c.SeNao, 300, false, faltaNao},
		{"texto", &c.Texto, 20000, true, ""},
	}
	for _, x := range campos {
		*x.v = limpar(*x.v, x.linhas)
		if *x.v == "" && x.falta != "" {
			return contas.Recusa(x.nome, x.falta)
		}
		if alfabetosMisturados(*x.v) {
			return contas.Recusa(x.nome, "O campo "+x.nome+" mistura alfabetos numa palavra só. Escreva com letras comuns.")
		}
		if n := utf8.RuneCountInString(*x.v); n > x.max {
			return contas.Recusa(x.nome, "O campo "+x.nome+" passou do limite. Corte ou ponha o texto longo em texto.")
		}
	}
	c.Recomenda = strings.ToLower(strings.TrimSpace(c.Recomenda))
	if c.Recomenda == "não" {
		c.Recomenda = "nao"
	}
	if c.Recomenda != "" && c.Recomenda != "sim" && c.Recomenda != "nao" {
		return contas.Recusa("recomenda", "recomenda aceita sim, nao ou vazio.")
	}
	if len(c.Opcoes) > 12 || len(c.Links) > 6 || len(c.Imagens) > 6 {
		return contas.Recusa("", "São no máximo 12 opções, 6 links e 6 imagens por pergunta.")
	}
	vistas := map[string]bool{}
	for i := range c.Opcoes {
		o := &c.Opcoes[i]
		o.Nome, o.Explica = limpar(o.Nome, false), limpar(o.Explica, false)
		chave := normalizar(o.Nome)
		if n := utf8.RuneCountInString(o.Nome); chave == "" || n > 100 || vistas[chave] || alfabetosMisturados(o.Nome+" "+o.Explica) {
			return contas.Recusa("opcoes", "Cada opção precisa de um nome diferente, com até 100 letras.")
		}
		if utf8.RuneCountInString(o.Explica) > 400 {
			return contas.Recusa("opcoes", "A explicação da opção passou de 400 letras.")
		}
		vistas[chave] = true
		if o.SemVolta = strings.ToLower(strings.TrimSpace(o.SemVolta)); o.SemVolta == "" {
			o.SemVolta = acharSemVolta(o.Nome, o.Explica)
		} else if !tipoSemVolta(o.SemVolta) {
			return contas.Recusa("opcoes", "sem_volta aceita apagar, gastar, publicar, enviar, outra ou vazio.")
		}
	}
	for i := range c.Links {
		l := &c.Links[i]
		l.Nome = limpar(l.Nome, false)
		u, err := url.Parse(strings.TrimSpace(l.URL))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || len(l.URL) > 1000 || limpar(l.URL, false) != strings.TrimSpace(l.URL) {
			return contas.Recusa("links", "Link precisa começar com https:// ou http:// e não pode ter senha dentro.")
		}
		l.URL = u.String()
		if utf8.RuneCountInString(l.Nome) > 80 {
			return contas.Recusa("links", "O nome do link passou de 80 letras.")
		}
	}
	c.SemVolta, c.SemVoltaPor = strings.ToLower(strings.TrimSpace(c.SemVolta)), "agente"
	if c.SemVolta == "" {
		c.SemVoltaPor = ""
		if c.SemVolta = acharSemVolta(c.Titulo, c.SeSim); c.SemVolta != "" {
			c.SemVoltaPor = "painel"
		}
	} else if !tipoSemVolta(c.SemVolta) {
		return contas.Recusa("sem_volta", "sem_volta aceita apagar, gastar, publicar, enviar, outra ou vazio.")
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if segredos.Match(b) {
		return contas.Recusa("", "Tem uma chave ou senha nesse texto. Tire e mande de novo: segredo não entra no painel.")
	}
	return nil
}

func tipoSemVolta(s string) bool {
	return s == "apagar" || s == "gastar" || s == "publicar" || s == "enviar" || s == "outra"
}

// perigo diz se responder assim não tem volta. Numa escolha, cada opção tem a
// sua; se nenhuma tem, vale a da pergunta inteira.
func (c Conteudo) perigo(tipo string, escolhidas []string) string {
	switch tipo {
	case Sim:
		return c.SemVolta
	case "escolha":
		alguma := false
		for _, o := range c.Opcoes {
			alguma = alguma || o.SemVolta != ""
			if o.SemVolta != "" && slices.Contains(escolhidas, o.Nome) {
				return o.SemVolta
			}
		}
		if !alguma {
			return c.SemVolta
		}
	}
	return ""
}

// algumPerigo diz se existe resposta sem volta nesta pergunta.
func (c Conteudo) algumPerigo() string {
	if c.SemVolta != "" {
		return c.SemVolta
	}
	for _, o := range c.Opcoes {
		if o.SemVolta != "" {
			return o.SemVolta
		}
	}
	return ""
}

func (c Conteudo) resumo() []byte {
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return h[:]
}

// normalizar deixa duas escritas do mesmo assunto iguais.
func normalizar(s string) string {
	s = strings.ToLower(dobrar(limpar(s, false)))
	var b strings.Builder
	espaco := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if espaco && b.Len() > 0 {
				b.WriteByte(' ')
			}
			espaco = false
			b.WriteRune(r)
		} else {
			espaco = true
		}
	}
	return b.String()
}

var vazias = map[string]bool{"a": true, "o": true, "e": true, "de": true, "do": true, "da": true, "dos": true, "das": true, "para": true, "pra": true, "em": true, "no": true, "na": true, "um": true, "uma": true, "com": true, "que": true, "posso": true, "pode": true, "podemos": true, "os": true, "as": true, "the": true, "to": true, "of": true, "ou": true, "por": true, "eu": true, "quer": true, "pelo": true, "pela": true, "quem": true, "esse": true, "essa": true, "este": true, "esta": true, "se": true, "ao": true, "ja": true, "ok": true}

func palavras(s string) map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields(normalizar(s)) {
		if !vazias[p] {
			m[p] = true
		}
	}
	return m
}

// parecidos diz se dois títulos falam do mesmo assunto. Só junta na tela: nunca
// responde uma pela outra.
func parecidos(a, b map[string]bool) bool {
	juntas := 0
	for p := range a {
		if b[p] {
			juntas++
		}
	}
	return juntas >= 3 && float64(juntas) >= 0.6*float64(min(len(a), len(b)))
}
