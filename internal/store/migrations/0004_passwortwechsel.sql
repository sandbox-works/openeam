-- Nach einem Startpasswort (neues Konto, neues Startpasswort durch
-- einen Administrator, Notweg) muss die Person zuerst ein eigenes Passwort
-- wählen. Bestehende Konten sind nicht betroffen.
ALTER TABLE users ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT 0;
