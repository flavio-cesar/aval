-- Celulares ligados por código. O token fica só no aparelho; aqui, o resumo.
CREATE TABLE celulares (
  id         INTEGER PRIMARY KEY,
  nome       TEXT NOT NULL CHECK (length(nome) BETWEEN 1 AND 60),
  token_hash BLOB NOT NULL UNIQUE,
  criado_em  INTEGER NOT NULL,
  visto_em   INTEGER
) STRICT;

-- Um código por vez. Quem pede outro invalida o anterior.
CREATE TABLE celular_codigo (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  cifrado BLOB NOT NULL,
  ate     INTEGER NOT NULL,
  erros   INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Identidade deste painel para os celulares: certificado e chave, cifrados.
CREATE TABLE celular_identidade (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  cifrado BLOB NOT NULL
) STRICT;
