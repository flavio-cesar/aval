-- Resposta que não é sim nem não, texto revisado, entrega na hora que o dono
-- mandar, lixeira e frentes com mais de um nome.
PRAGMA defer_foreign_keys = ON;

CREATE TABLE respostas_nova (
  id            TEXT PRIMARY KEY,
  pergunta_id   TEXT NOT NULL,
  versao        INTEGER NOT NULL,
  tipo          TEXT NOT NULL CHECK (tipo IN ('sim','nao','texto','explica','escolha','dispensa')),
  texto         TEXT NOT NULL DEFAULT '',
  escolhidas    TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(escolhidas)),
  texto_final   TEXT NOT NULL DEFAULT '', -- o texto para revisar, como ele deixou
  confirmou     INTEGER NOT NULL DEFAULT 0 CHECK (confirmou IN (0,1)),
  estado        TEXT NOT NULL CHECK (estado IN ('valendo','desfeita','vencida','corrigida','encerrada')),
  chave         TEXT NOT NULL UNIQUE,
  corrige_id    TEXT REFERENCES respostas(id),
  criada_em     INTEGER NOT NULL,
  sai_em        INTEGER NOT NULL,
  liberada_em   INTEGER, -- quando ele mandou entregar
  entregue_em   INTEGER,
  entregue_para TEXT NOT NULL DEFAULT '',
  entregas      INTEGER NOT NULL DEFAULT 0,
  reservada_ate INTEGER,
  confirmada_em INTEGER,
  CHECK (tipo <> 'texto' OR length(texto) > 0),
  CHECK ((tipo = 'escolha') = (json_array_length(escolhidas) > 0)),
  CHECK (confirmada_em IS NULL OR entregue_em IS NOT NULL),
  FOREIGN KEY (pergunta_id, versao) REFERENCES versoes(pergunta_id, versao)
) STRICT;
INSERT INTO respostas_nova (id, pergunta_id, versao, tipo, texto, confirmou, estado, chave, corrige_id, criada_em, sai_em, liberada_em, entregue_em, entregue_para, entregas, reservada_ate, confirmada_em)
  SELECT id, pergunta_id, versao, tipo, texto, confirmou, estado, chave, corrige_id, criada_em, sai_em, sai_em, entregue_em, entregue_para, entregas, reservada_ate, confirmada_em FROM respostas ORDER BY rowid;
DROP TABLE respostas;
ALTER TABLE respostas_nova RENAME TO respostas;
CREATE UNIQUE INDEX uma_resposta ON respostas(pergunta_id) WHERE estado = 'valendo';
CREATE INDEX respostas_pergunta ON respostas(pergunta_id, criada_em);
CREATE INDEX respostas_fila ON respostas(sai_em) WHERE estado = 'valendo' AND confirmada_em IS NULL;

-- 1: as respostas se acumulam até ele mandar entregar. 0: saem sozinhas.
ALTER TABLE conta ADD COLUMN acumular INTEGER NOT NULL DEFAULT 1 CHECK (acumular IN (0,1));
ALTER TABLE perguntas ADD COLUMN lixeira_em INTEGER;
ALTER TABLE agentes ADD COLUMN programa TEXT NOT NULL DEFAULT '';

-- O agente continua usando o nome antigo depois que o dono renomeia.
CREATE TABLE frente_nomes (
  chave     TEXT PRIMARY KEY,
  frente_id INTEGER NOT NULL REFERENCES frentes(id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
INSERT INTO frente_nomes (chave, frente_id) SELECT chave, id FROM frentes;
