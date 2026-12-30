-- CORR2-GO: lista de presença do mensal aberta até o início do jogo (closes_at = starts_at).
-- Idempotente: corrige apenas jogos futuros de rachas mensais ainda com corte antigo (ex.: 48h antes).

UPDATE game_sessions g
SET closes_at = g.starts_at
FROM teams t
WHERE t.id = g.team_id
  AND t.payment_frequency = 'mensal'
  AND g.starts_at > now()
  AND g.closes_at <> g.starts_at;
