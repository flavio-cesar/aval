-- Instantes em milissegundos (Unix, UTC). Nada que o dono respondeu é apagado:
-- desfazer, corrigir e vencer são estados, não DELETE.

CREATE TABLE conta (
  id            INTEGER PRIMARY KEY CHECK (id = 1),
  vapid_cifrado BLOB,
  -- Mostrar a pergunta na tela bloqueada, ou só avisar que há uma.
  aviso_aberto  INTEGER NOT NULL DEFAULT 1 CHECK (aviso_aberto IN (0,1)),
  criada_em     INTEGER NOT NULL
) STRICT;

CREATE TABLE usuarios (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  nome       TEXT NOT NULL CHECK (length(nome) BETWEEN 1 AND 80),
  email      TEXT NOT NULL COLLATE NOCASE UNIQUE,
  senha_hash TEXT NOT NULL,
  criado_em  INTEGER NOT NULL
) STRICT;

CREATE TABLE sessoes (
  hash       BLOB PRIMARY KEY,
  usuario_id INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
  aparelho   TEXT NOT NULL DEFAULT '',
  criada_em  INTEGER NOT NULL,
  usada_em   INTEGER NOT NULL,
  expira_em  INTEGER NOT NULL
) STRICT;

CREATE TABLE agentes (
  id          INTEGER PRIMARY KEY,
  nome        TEXT NOT NULL CHECK (length(nome) BETWEEN 1 AND 40),
  chave_hash  BLOB NOT NULL UNIQUE,
  criado_em   INTEGER NOT NULL,
  visto_em    INTEGER,
  removido_em INTEGER
) STRICT;
CREATE UNIQUE INDEX agente_nome ON agentes(nome COLLATE NOCASE) WHERE removido_em IS NULL;

-- Uma conversa de um agente. Serve para a resposta voltar a quem perguntou.
CREATE TABLE conversas (
  agente_id INTEGER NOT NULL REFERENCES agentes(id) ON DELETE CASCADE,
  nome      TEXT NOT NULL CHECK (length(nome) BETWEEN 1 AND 80),
  visto_em  INTEGER NOT NULL,
  PRIMARY KEY (agente_id, nome)
) STRICT, WITHOUT ROWID;

CREATE TABLE frentes (
  id            INTEGER PRIMARY KEY,
  nome          TEXT NOT NULL CHECK (length(nome) BETWEEN 1 AND 60),
  chave         TEXT NOT NULL UNIQUE,
  icone         TEXT NOT NULL,
  cor           INTEGER NOT NULL CHECK (cor BETWEEN 0 AND 7),
  estado        TEXT NOT NULL DEFAULT '' CHECK (estado IN ('','rodando','pronto','parado')),
  texto         TEXT NOT NULL DEFAULT '',
  agente_id     INTEGER REFERENCES agentes(id),
  conversa      TEXT NOT NULL DEFAULT '',
  atualizada_em INTEGER NOT NULL,
  arquivada_em  INTEGER
) STRICT;

CREATE TABLE perguntas (
  id            TEXT PRIMARY KEY,
  frente_id     INTEGER NOT NULL REFERENCES frentes(id),
  agente_id     INTEGER NOT NULL REFERENCES agentes(id),
  conversa      TEXT NOT NULL,
  assunto       TEXT NOT NULL,
  versao        INTEGER NOT NULL CHECK (versao >= 1),
  urgencia      INTEGER NOT NULL DEFAULT 2 CHECK (urgencia BETWEEN 1 AND 3),
  estado        TEXT NOT NULL CHECK (estado IN ('aberta','adiada','explicando','respondida','retirada')),
  volta_em      INTEGER, -- quando a adiada reaparece
  avisada_volta INTEGER NOT NULL DEFAULT 0,
  motivo        TEXT NOT NULL DEFAULT '', -- por que foi retirada
  criada_em     INTEGER NOT NULL,
  mudou_em      INTEGER NOT NULL,
  CHECK ((estado = 'adiada') = (volta_em IS NOT NULL))
) STRICT;
CREATE INDEX perguntas_estado ON perguntas(estado, mudou_em);
CREATE INDEX perguntas_assunto ON perguntas(frente_id, assunto);
CREATE INDEX perguntas_agente ON perguntas(agente_id, conversa);

-- O texto exato de cada versão. É o que prova o que foi aprovado.
CREATE TABLE versoes (
  pergunta_id TEXT NOT NULL REFERENCES perguntas(id),
  versao      INTEGER NOT NULL,
  conteudo    TEXT NOT NULL CHECK (json_valid(conteudo)),
  resumo      BLOB NOT NULL,
  o_que_mudou TEXT NOT NULL DEFAULT '',
  criada_em   INTEGER NOT NULL,
  PRIMARY KEY (pergunta_id, versao)
) STRICT, WITHOUT ROWID;

CREATE TABLE imagens (
  id          TEXT PRIMARY KEY,
  agente_id   INTEGER NOT NULL REFERENCES agentes(id),
  pergunta_id TEXT REFERENCES perguntas(id),
  tipo        TEXT NOT NULL CHECK (tipo IN ('image/png','image/jpeg','image/webp','image/gif')),
  largura     INTEGER NOT NULL DEFAULT 0,
  altura      INTEGER NOT NULL DEFAULT 0,
  dados       BLOB NOT NULL,
  criada_em   INTEGER NOT NULL
) STRICT;

CREATE TABLE respostas (
  id            TEXT PRIMARY KEY,
  pergunta_id   TEXT NOT NULL,
  versao        INTEGER NOT NULL,
  tipo          TEXT NOT NULL CHECK (tipo IN ('sim','nao','texto','explica')),
  texto         TEXT NOT NULL DEFAULT '',
  confirmou     INTEGER NOT NULL DEFAULT 0 CHECK (confirmou IN (0,1)),
  estado        TEXT NOT NULL CHECK (estado IN ('valendo','desfeita','vencida','corrigida','encerrada')),
  chave         TEXT NOT NULL UNIQUE, -- criada na tela, para o reenvio não duplicar
  corrige_id    TEXT REFERENCES respostas(id),
  criada_em     INTEGER NOT NULL,
  sai_em        INTEGER NOT NULL, -- até aqui dá para desfazer sem o agente ver
  entregue_em   INTEGER,
  entregue_para TEXT NOT NULL DEFAULT '',
  entregas      INTEGER NOT NULL DEFAULT 0,
  reservada_ate INTEGER,
  confirmada_em INTEGER,
  CHECK (tipo <> 'texto' OR length(texto) > 0),
  CHECK (confirmada_em IS NULL OR entregue_em IS NOT NULL),
  FOREIGN KEY (pergunta_id, versao) REFERENCES versoes(pergunta_id, versao)
) STRICT;
-- Uma pergunta tem no máximo uma resposta valendo, mesmo com duas telas abertas.
CREATE UNIQUE INDEX uma_resposta ON respostas(pergunta_id) WHERE estado = 'valendo';
CREATE INDEX respostas_pergunta ON respostas(pergunta_id, criada_em);
CREATE INDEX respostas_fila ON respostas(sai_em) WHERE estado = 'valendo' AND confirmada_em IS NULL;

CREATE TABLE aparelhos (
  id          INTEGER PRIMARY KEY,
  sessao_hash BLOB NOT NULL REFERENCES sessoes(hash) ON DELETE CASCADE,
  nome        TEXT NOT NULL,
  endereco    TEXT NOT NULL UNIQUE,
  p256dh      BLOB NOT NULL,
  auth        BLOB NOT NULL,
  criado_em   INTEGER NOT NULL,
  ultimo_ok   INTEGER
) STRICT;

CREATE TABLE entregas (
  id          INTEGER PRIMARY KEY,
  aparelho_id INTEGER NOT NULL REFERENCES aparelhos(id) ON DELETE CASCADE,
  carga       TEXT NOT NULL,
  tentativas  INTEGER NOT NULL DEFAULT 0,
  proxima_em  INTEGER NOT NULL,
  criada_em   INTEGER NOT NULL
) STRICT;
CREATE INDEX entregas_fila ON entregas(proxima_em);
