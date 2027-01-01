-- O cookie de localhost vale para todas as portas do computador: outro site
-- local o receberia. O selo fica no navegador, separado por porta, e os dois
-- juntos abrem a sessão.
ALTER TABLE sessoes ADD COLUMN selo_hash BLOB;
-- Para o limite de frentes ser de cada agente, e não de todos juntos.
ALTER TABLE frentes ADD COLUMN criada_por INTEGER REFERENCES agentes(id);
CREATE INDEX versoes_dia ON versoes(criada_em);
