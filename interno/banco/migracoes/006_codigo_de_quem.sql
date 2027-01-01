-- Quem usou o código. O mesmo celular pode repetir a tentativa: se a resposta se
-- perder no caminho, ele não fica sem código.
ALTER TABLE celular_codigo ADD COLUMN usado_por BLOB;
