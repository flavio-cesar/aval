/** Como ele respondeu. Escrever, recusar, pedir explicação e dispensar cabem em qualquer pergunta. */
export type Tipo = 'sim' | 'nao' | 'texto' | 'explica' | 'escolha' | 'dispensa'
/** Que decisão a pergunta pede. Vazio nas antigas: sim_nao. */
export type Jeito = 'sim_nao' | 'escolha' | 'varias' | 'aberta'
export interface Opcao {
  nome: string
  /** O que acontece se ele escolher esta. */
  explica?: string
  recomendada?: boolean
  sem_volta?: SemVolta
  imagem?: string
}
export type SemVolta = 'apagar' | 'gastar' | 'publicar' | 'enviar' | 'outra'

export interface Conteudo {
  tipo?: Jeito
  titulo: string
  /** O que está acontecendo. */
  contexto?: string
  /** O que exatamente ele precisa decidir. */
  decisao?: string
  recomendacao?: string
  recomenda?: 'sim' | 'nao'
  /** Só em sim_nao. */
  se_sim?: string
  se_nao?: string
  sem_volta?: SemVolta
  sem_volta_por?: 'agente' | 'painel'
  /** De 2 a 12 em escolha e varias. Em sim_nao, são respostas prontas. */
  opcoes?: Opcao[]
  texto?: string
  links?: { nome: string; url: string }[]
  imagens?: string[]
}
export interface Resposta {
  id: string
  versao: number
  tipo: Tipo
  texto: string
  escolhidas: string[]
  /** O texto para revisar, como ele deixou. Vazio: não mexeu. */
  textoFinal: string
  estado: 'valendo' | 'desfeita' | 'vencida' | 'corrigida' | 'encerrada'
  criadaEm: number
  saiEm: number
  /** Ele mandou entregar. Nulo: ainda acumulando no painel. */
  liberadaEm: number | null
  entregueEm: number | null
  confirmadaEm: number | null
}
export interface Decidida {
  pergunta: string
  titulo: string
  decisao: Tipo
  palavras: string
  escolhidas?: string[]
  decidida_em: number
  sem_volta?: SemVolta
  agente?: string
}
export interface Pergunta {
  id: string
  frente: number
  agente: string
  conversa: string
  versao: number
  urgencia: 1 | 2 | 3
  estado: 'aberta' | 'adiada' | 'explicando' | 'respondida' | 'retirada'
  voltaEm: number | null
  criadaEm: number
  mudouEm: number
  conteudo: Conteudo
  oQueMudou: string
  motivo?: string
  grupo: string
  resposta: Resposta | null
  /** O que ele tinha lido, se a pergunta mudou depois. */
  lida: Conteudo | null
  antes: { conteudo: Conteudo; resposta: Resposta } | null
  jaDecidiu: Decidida | null
  tamanhos: { id: string; largura: number; altura: number }[]
  ninguemLeu: boolean
  lixeiraEm: number | null
}
export interface Frente {
  id: number
  nome: string
  icone: string
  cor: number
  estado: '' | 'rodando' | 'pronto' | 'parado'
  texto: string
  agente: string
  atualizadaEm: number
  vistoEm: number | null
  arquivada: boolean
}
export interface Painel {
  agora: number
  /** As respostas se acumulam até ele mandar entregar. */
  acumular: boolean
  /** Quantas esperam esse sinal. */
  prontas: number
  perguntas: Pergunta[]
  frentes: Frente[]
}
/** O que já foi decidido: uma linha por pergunta, com a resposta que vale. */
export interface Historico {
  itens: Pergunta[]
  mais: boolean
  /** Quantas há de cada: todas, lixeira, sim, nao, escolha, texto, explica, dispensa. */
  contas: Record<string, number>
}
export interface Detalhe {
  pergunta: Pergunta
  /** Tudo que já foi respondido nela, da mais nova para a mais antiga. */
  trilha: { conteudo: Conteudo; resposta: Resposta }[]
}
export interface Eu {
  eu: { nome: string; email: string }
  sessoes: { id: string; aparelho: string; usadaEm: number; atual: boolean }[]
  aparelhos: { id: number; nome: string; criadoEm: number; ultimoOk: number | null }[]
  avisoAberto: boolean
  acumular: boolean
  /** Caminho do programa neste computador, para montar o comando. Vazio pela rede. */
  programa: string
  /** windows, darwin ou linux. */
  sistema: string
  chavePush: string
  versao: string
  servidor: boolean
  /** Celulares com o aplicativo, ligados por código. */
  celulares: { id: number; nome: string; criadoEm: number; vistoEm: number | null; agora: boolean }[]
  aceitaCelular: boolean
  temApk: boolean
}
/** Uma conexão MCP. */
export interface Agente {
  id: number
  nome: string
  programa: 'claude' | 'codex' | 'outro'
  criadoEm: number
  vistoEm: number | null
}
