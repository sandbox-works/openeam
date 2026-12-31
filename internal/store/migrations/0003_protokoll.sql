-- Protokollseite mit Filter nach Zeitraum, Konto und Art und
-- seitenweiser Anzeige. "at" ist der Zeitpunkt in Millisekunden seit 1970
-- (UTC), damit Zeiträume über einen Index gefiltert werden können; "time"
-- bleibt der genaue Zeitpunkt mit Zeitzone.
ALTER TABLE audit_log ADD COLUMN at INTEGER NOT NULL DEFAULT 0;
UPDATE audit_log SET at = CAST(unixepoch(time, 'subsec') * 1000 AS INTEGER);
CREATE INDEX audit_log_at ON audit_log (at);
CREATE INDEX audit_log_user ON audit_log (user_id, seq);
CREATE INDEX audit_log_action ON audit_log (action, seq);
