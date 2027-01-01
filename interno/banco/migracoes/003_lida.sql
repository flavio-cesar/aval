-- Última versão que o dono aceitou como lida. Fica aqui, e não no navegador,
-- para valer em qualquer aparelho e não sumir ao recarregar.
ALTER TABLE perguntas ADD COLUMN lida_versao INTEGER;
UPDATE perguntas SET lida_versao = (SELECT max(r.versao) FROM respostas r WHERE r.pergunta_id = perguntas.id);
