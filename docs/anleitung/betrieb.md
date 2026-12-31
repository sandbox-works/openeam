# Betrieb

[Übersicht der Anleitung](../anleitung.md)

## Programm starten

Fertige Programme zum Herunterladen beschreibt [Erste Schritte](erste-schritte.md#programm-herunterladen), auch den ersten Start unter Windows, macOS und Linux und die Warnungen dabei; wie man das Programm selbst baut, steht in der [README](../../README.md#bauen-und-testen). Die Programmdatei heißt je nach Rechner anders:

| Rechner | Datei |
|---|---|
| Windows | `openeam-windows-amd64.exe` |
| Mac mit Apple-Chip | `openeam-darwin-arm64` |
| Mac mit Intel-Prozessor | `openeam-darwin-amd64` |
| Linux | `openeam-linux-amd64` |
| Linux mit ARM-Prozessor | `openeam-linux-arm64` |

1. Die passende Datei in einen eigenen Ordner legen, zum Beispiel `OpenEAM`; beim Archiv ist es der entpackte Ordner.
2. Die Datei starten, am einfachsten in einem Terminal (Windows: Eingabeaufforderung) aus diesem Ordner heraus, zum Beispiel unter Linux mit `./openeam-linux-amd64`.
3. Beim Start auf dem eigenen Rechner stehen oben im Terminal in schlichten Zeilen die Adresse für den Browser, beim ersten Start der Einrichtungscode, der Speicherort der Daten und wie man das Programm beendet. Danach meldet das Programm: `OpenEAM … läuft auf http://127.0.0.1:8080 (Daten: …, Schemastand …)`; an der Stelle von „…“ stehen die Version, der Speicherort und der Schemastand der Datenbank (siehe unten). Diese Adresse im Browser öffnen. Jede Zeile im Terminal beginnt mit Zeit und Stufe und endet mit einem Ereignisnamen, etwa `time=… level=INFO msg="OpenEAM … läuft auf …" event=start …`; der Text steht hinter `msg=` (mehr unter „Betriebsausgabe“ im nächsten Abschnitt).
4. Beim allerersten Start legt man zuerst das Verwalterkonto an, danach meldet man sich an (siehe „Anmelden“).
5. Zum Beenden das Fenster schließen oder, besser bei laufenden Anfragen, im Terminal Strg+C drücken. Mit Strg+C nimmt das Programm keine neuen Anfragen mehr an, lässt laufende bis zu 8 Sekunden zu Ende laufen, schließt die Datenbank und meldet „Programm beendet, Datenbank geschlossen.“ Ein zweites Strg+C beendet es sofort.

Nach dem ersten Start ist die Landkarte leer und meldet „Noch keine Daten“. Oben rechts steht „keine Daten“.

Hinweis: Geprüft ist das Programm unter Linux (x86-64) und unter Windows 11. Die Programme für macOS und für Linux mit ARM werden mitgebaut, dort hat sie aber noch niemand gestartet.

**Keine Verbindungen nach außen:** Das Programm nimmt nur Verbindungen auf seiner eigenen Adresse an und baut selbst keine auf. Die Oberfläche lädt keine Schriften, Skripte oder Bilder von fremden Servern, es gibt keine Nutzungsstatistik und keine Suche nach Updates; auch ein Rechner ohne Internet genügt. Der Browser bekommt dazu die Regel, nur Dateien des Programms zu laden.

Die Daten speichert das Programm in einer Datenbank im Ordner `data` neben der Programmdatei, in der Datei `openeam.db`. Jede Änderung wird sofort gespeichert. Den genauen Speicherort zeigt auch die Seite „Import“ ganz unten unter „Importprotokoll“.

**Update:** Vor einem Update eine Sicherung anlegen (siehe „[Daten sichern und zurückspielen](#daten-sichern-und-zurückspielen)“), das Programm beenden, die Programmdatei durch die neue ersetzen und wieder starten. Der Ordner `data` bleibt, wo er ist. Eine Datenbank einer älteren Version rüstet das Programm beim Start von selbst auf; danach öffnet die ältere Version sie nicht mehr. Was sich ändert, steht in [Versionen](../versionen.md).

**Startoptionen:** `-h` (oder `-help`) zeigt eine kurze Hilfe: oben häufige Aufrufe (Einzelbetrieb starten, im Netz mit HTTPS, Mandantenbetrieb starten, Mandant und Mitglied anlegen, Sicherung, Passwort zurücksetzen), darunter alle Optionen in Gruppen (Betrieb, HTTPS und Netz, Mandantenbetrieb, Sicherung, Version und Status, Notwege, Hilfe), je Option eine Zeile mit der Umgebungsvariable in eckigen Klammern. `-help-all` zeigt dasselbe ausführlich, je Option mit Erklärung, Beispiel und Vorgabe. Die Hilfe ist wie alle Ausgaben im Terminal deutsch. Jede Einstellung lässt sich auch als Umgebungsvariable setzen, etwa für einen Dienst oder einen Container; eine Option beim Start geht vor der Variable. Die Zeile „Einstellungen: …“ beim Start nennt für jede Einstellung den Wert und woher er kommt („Option“, der Name der Variable oder „Vorgabe“).

| Option | Umgebungsvariable | Vorgabe | Wozu |
|---|---|---|---|
| **Betrieb** | | | |
| `-data` | `EA_DATA` | `data/openeam.db` neben dem Programm | Datenbankdatei, Vorgabe data/openeam.db neben dem Programm; eine andere zum Beispiel zum Ausprobieren (siehe unten) |
| `-addr` | `EA_ADDR` | `127.0.0.1:8080` | Adresse und Port des Servers, zum Beispiel `-addr 127.0.0.1:8081`, wenn 8080 schon belegt ist |
| `-log-format` | `EA_LOG_FORMAT` | `text` | Betriebsausgabe als text oder json (siehe „Betriebsausgabe“) |
| `-backup-keep` | `EA_BACKUP_KEEP` | `14` | so viele tägliche Sicherungen bleiben (1 bis 3650), siehe „Daten sichern und zurückspielen“ |
| **HTTPS und Netz** | | | |
| `-tls-cert` | `EA_TLS_CERT` | – | HTTPS: Zertifikat (PEM) (siehe „Für Kollegen im Netz freigeben“) |
| `-tls-key` | `EA_TLS_KEY` | – | HTTPS: privater Schlüssel (PEM) (ebenda) |
| `-behind-proxy` | `EA_BEHIND_PROXY` | – | hinter einem Webserver: dessen IP-Adressen (ebenda) |
| **Mandantenbetrieb** | | | |
| `-multi-tenant` | `EA_MULTI_TENANT` | `false` | Mandantenbetrieb einschalten: mehrere getrennte Landschaften in einer Installation (siehe „[Mehrere Mandanten in einer Installation](mandantenbetrieb.md#mehrere-mandanten-in-einer-installation-mandantenbetrieb)“) |
| `-tenant-list` | – | – | Mandanten auflisten; Auftrag, nur mit `-multi-tenant` (siehe „[Mehrere Mandanten in einer Installation](mandantenbetrieb.md#mehrere-mandanten-in-einer-installation-mandantenbetrieb)“) |
| `-tenant-create <Name>` | – | – | Mandanten anlegen, leer oder mit `-template`; Auftrag, nur mit `-multi-tenant` (ebenda) |
| `-template <Datei>` | – | – | Vorlage für `-tenant-create`: der neue Mandant wird eine Kopie dieser Vorlage aus dem Ordner `templates` neben der Datenbank |
| `-tenant-member <Nummer>` | – | – | Mitgliedschaft setzen, mit `-user` und `-role`; Auftrag, nur mit `-multi-tenant` (ebenda) |
| `-user <name>` | – | – | Benutzername für `-tenant-member` (Konto) |
| `-role <Rolle>` | – | – | reader, maintainer, architect, admin oder none (beendet die Mitgliedschaft); nur mit `-tenant-member` |
| **Sicherung** | | | |
| `-backup` | – | – | Sicherung schreiben und beenden; Auftrag, auch während das Programm läuft (siehe „Daten sichern und zurückspielen“) |
| `-restore <Datei>` | – | – | Sicherung zurückspielen und beenden; Auftrag, prüft sie vorher, nur bei beendetem Programm (ebenda) |
| **Version und Status** | | | |
| `-version` | – | – | Version und Schemastand zeigen; Auftrag (siehe unten) |
| `-health` | – | – | Statusabruf des laufenden Programms; Auftrag (siehe unten) |
| **Notwege (Programm vorher beenden)** | | | |
| `-reset-password <name>` | – | – | neues Startpasswort für ein Konto (siehe [Häufige Probleme](fehlersuche.md#häufige-probleme), „Passwort vergessen oder Anmelden gesperrt“) |
| `-unlock <name>` | – | – | Sperre nach Fehlversuchen aufheben (ebenda) |
| **Hilfe** | | | |
| `-h` | – | – | diese kurze Hilfe |
| `-help-all` | – | – | ausführliche Hilfe mit Beispielen und Vorgaben |

Notwege und Aufträge haben keine Umgebungsvariable, weil sie nur einmal etwas tun sollen; danach beendet sich das Programm. Es geht immer nur ein Auftrag auf einmal, auch `-version` und `-health` zählen dazu: Ein Aufruf mit zweien, etwa `-backup -version`, bricht mit „Start abgebrochen: Nur einen Auftrag auf einmal angeben, nicht -backup, -version zusammen.“ ab und tut nichts. Die Notwege laufen nur bei beendetem Programm; läuft es noch, melden sie „Das Programm läuft schon mit der Datenbank …“ und ändern nichts. Die Aufträge des Mandantenbetriebs (`-tenant-list`, `-tenant-create`, `-tenant-member`) gehen auch, während das Programm läuft; nur wenn eine Datei dafür erst aufgerüstet werden müsste, brechen sie ab ([Mandantenbetrieb](mandantenbetrieb.md#mehrere-mandanten-in-einer-installation-mandantenbetrieb)).

Eine unbekannte Umgebungsvariable mit `EA_` am Anfang, etwa der Tippfehler `EA_ADRR`, bricht den Start ab: „Start abgebrochen: unbekannte Umgebungsvariable EA_ADRR. Meinten Sie EA_ADDR? Erlaubt sind …“.

Ein falscher Aufruf bricht mit einer Zeile ab, die sagt, was erwartet wird; der Rückgabewert ist dann 2. Bei einem Tippfehler schlägt das Programm bis zu zwei ähnliche Optionen vor, etwa „Start abgebrochen: -multi-tanant gibt es nicht. Meinten Sie -multi-tenant? (alle Optionen mit -h)“. Fehlt ein Wert, nennt es ein Beispiel („-addr braucht einen Wert, zum Beispiel -addr 127.0.0.1:9090.“). Angaben ohne Option nimmt es nicht an: Die Datenbank wird immer mit `-data` angegeben, im Mandantenbetrieb die zentrale Datei `openeam.db`, nie eine Datei im Ordner `tenants`. Zeigt `-data` doch auf eine solche Datei, nennt die Meldung die zentrale Datei, die stattdessen gemeint ist.

Zu `-data`: Gibt es die Datei noch nicht, legt das Programm sie leer an.

**Version:** Die Startzeile nennt die Version des Programms und den Schemastand der Datenbank. `-version` gibt die Version und den Schemastand aus, den dieses Programm kennt (eine ältere Datenbank rüstet es beim Start darauf auf), und beendet sich gleich wieder, zum Beispiel `OpenEAM … – Enterprise Architecture Management (Schemastand dieses Programms: …)`. Nach dem Anmelden steht die Version auch oben rechts neben „Abmelden“. Ein Programm ohne Versionsnummer, etwa selbst gebaut, zeigt `dev+` und den Stand des Quellcodes, zum Beispiel `dev+1b8aca5`. Was sich mit jeder Version ändert und was Betreiber dabei tun müssen, steht in `docs/versionen.md`. Bei Rückfragen hilft es, die Version zu nennen.

**Läuft das Programm?** `-health` fragt das laufende Programm mit denselben Einstellungen (`-addr`, `-tls-cert`, `-behind-proxy` oder die Variablen dazu) auf der eigenen Adresse ab, zeigt zum Beispiel `Statusabruf http://127.0.0.1:8080/api/v1/health: ok, Version …` und endet mit dem Rückgabewert 0; antwortet es nicht oder meldet es einen Fehler der Datenbank, endet `-health` mit 1. Gedacht ist das für die Statusprüfung im Container (siehe „Im Container betreiben“); hinter einem Webserver geht es nur, wenn die Liste bei `-behind-proxy` den eigenen Rechner (`127.0.0.1`) enthält.

## Für Kollegen im Netz freigeben

Ohne HTTPS startet das Programm nur für den eigenen Rechner (`127.0.0.1`, `::1` oder `localhost`). Wer zum Beispiel `-addr :8080` angibt, damit Kollegen zugreifen können, bekommt „Start abgebrochen: ohne HTTPS lauscht das Programm nur auf dem eigenen Rechner …“. Passwörter sollen nie unverschlüsselt durchs Netz gehen; einen Schalter, der das trotzdem erlaubt, gibt es deshalb nicht.

Für den Betrieb im Netz braucht es HTTPS, auf einem von zwei Wegen:

- **Eigenes HTTPS:** Mit einem Zertifikat der Firma, etwa für `landkarte.nordwind.example`, startet man mit `-addr :8443 -tls-cert landkarte.crt -tls-key landkarte.key`. Das Terminal meldet dann `OpenEAM läuft auf https://:8443`, und die Kollegen öffnen `https://landkarte.nordwind.example:8443`. Ein abgelaufenes Zertifikat lehnt das Programm beim Start ab. Ab 30 Tagen vor Ablauf warnt es beim Start und danach einmal täglich im Terminal („Das Zertifikat … läuft am … ab, in … Tagen …“, Ereignis `cert_expiring`; nach Ablauf `cert_expired`). Ein erneuertes Zertifikat einfach an dieselbe Stelle legen (Zertifikat und Schlüssel): Das Programm merkt die Änderung beim nächsten Verbindungsaufbau, höchstens einmal je Minute, und lädt es ohne Neustart („Zertifikat … ohne Neustart neu geladen, gültig bis …“). Passt das neue Paar nicht zusammen, ist es abgelaufen oder unlesbar, verwirft es das Programm mit einer Meldung (`cert_reload_failed`) und arbeitet mit dem bisherigen weiter.
- **Hinter einem Webserver:** Ein Webserver wie Caddy oder nginx übernimmt HTTPS und leitet an das Programm weiter, das nur auf `127.0.0.1` lauscht: `-addr 127.0.0.1:8080 -behind-proxy 127.0.0.1,::1`. Das Terminal nennt dann zusätzlich „Betrieb hinter einem Webserver; angenommen werden nur Verbindungen von 127.0.0.1,::1.“ Beispiele für Caddy und nginx stehen unten unter „Webserver einrichten: Beispiele“.

**Betriebsausgabe:** Was das Programm tut, schreibt es als eine Zeile je Ereignis ins Terminal (bei einem Dienst oder Container in dessen Log): Zeit, Stufe (`INFO`, `WARN`, `ERROR`), den Text und einen festen englischen Ereignisnamen, dazu die Werte einzeln. Mit `-log-format json` kommt jede Zeile als JSON, für Werkzeuge, die Logs sammeln. Die schlichten Zeilen am Anfang erscheinen nur in einem Terminal und nur beim Start auf dem eigenen Rechner, nicht bei `json`, Dienst, Container, HTTPS oder hinter einem Webserver. Wichtige Ereignisse für die Überwachung: `backup_failed` (tägliche Sicherung fehlgeschlagen), `tokens_expiring` (Zugangsschlüssel laufen ab), `ui_error` und `api_error` (Fehler 500 in Oberfläche oder Schnittstelle, mit Ursache), `login_locked` und `address_locked` (Anmeldung oder Zugangsschlüssel einer Adresse gesperrt, ohne Benutzernamen), `health_failed` (Statusabruf: Datenbank nicht lesbar), im Mandantenbetrieb `tenant_file_failed`, `mirror_failed` und `tenant_audit_failed` (eine Datei eines Mandanten ließ sich nicht schreiben; der Text nennt den Mandanten), `generation_failed` (ein Mandant wurde wiederhergestellt oder zurückgesetzt, aber offene Fenster bekommen keinen Hinweis zum Neuladen), `tenant_unavailable` (die Datei eines Mandanten ließ sich nicht öffnen, der Mandant ist bis zum nächsten Start gesperrt), `tenant_backups` (tägliche Sicherung der Mandanten), `tenant_remove_failed` (die Datei eines gelöschten Mandanten ließ sich nicht entfernen; der nächste Start versucht es erneut) und `export_skipped` (ein Mandant fehlt in einer Sammelausfuhr, mit Ursache). Passwörter, Zugangsschlüssel und Sitzungen stehen nie darin; einzige Ausnahme ist der Einrichtungscode beim allerersten Start, der nur für diesen Lauf gilt. Die Aufträge (`-backup`, `-restore`, `-version`, `-health` und die Aufträge des Mandantenbetriebs) und Notwege antworten dagegen als schlichter Text. Das fachliche Protokoll (wer hat was geändert) bleibt davon getrennt im Reiter „Protokoll“.

**Statusabruf für die Überwachung:** `https://landkarte.nordwind.example/api/v1/health` antwortet ohne Anmeldung mit `{"status":"ok","version":"…"}`, solange das Programm läuft und die Datenbank lesbar ist, sonst mit dem Status 503 und `"error"`. Daten zeigt er nicht. Ein Überwachungswerkzeug darf ihn höchstens 60-mal je Minute abrufen. Auch ein Dienst, der das Programm beendet (etwa ein Container-Stopp), lässt laufende Anfragen wie bei Strg+C noch zu Ende laufen.

Mit HTTPS merkt sich der Browser, dass diese Seite nur noch verschlüsselt aufgerufen wird. Die Sperre nach Fehlversuchen und das Protokoll nennen auch hinter dem Webserver die Adresse des Rechners, an dem jemand sitzt, nicht die des Webservers.

## Webserver einrichten: Beispiele

Dieser Abschnitt ergänzt die beiden Wege aus „Für Kollegen im Netz freigeben“ um Beispiele für Betreiber.

**1. Eigenes HTTPS** mit Zertifikat und Schlüssel als PEM-Dateien (Zertifikat mit Zwischenzertifikaten):

```
openeam-linux-amd64 -addr :8443 -tls-cert /etc/landkarte/landkarte.crt -tls-key /etc/landkarte/landkarte.key
```

Dann gilt `https://landkarte.nordwind.example:8443`. Abgelaufene Zertifikate lehnt das Programm beim Start ab und warnt ab 30 Tagen vorher beim Start und täglich (`cert_expiring`). Ein erneuertes Zertifikat an dieselbe Stelle legen: Das Programm lädt es ohne Neustart (Prüfung höchstens einmal je Minute); ein fehlerhaftes neues Paar verwirft es (`cert_reload_failed`) und behält das alte.

**2. Hinter einem Webserver mit HTTPS** (empfohlen, der Webserver kümmert sich um Zertifikate). Das Programm lauscht nur auf `127.0.0.1`, `-behind-proxy` nennt die Adressen des Webservers (IP-Adressen oder Netze, keine Namen):

```
openeam-linux-amd64 -addr 127.0.0.1:8080 -behind-proxy 127.0.0.1,::1
```

Dann nimmt das Programm nur Verbindungen dieser Adressen an, und nur mit den Köpfen `X-Forwarded-For` (Absender) und `X-Forwarded-Proto: https`. Die Absenderadresse für Sperre und Protokoll liest es von rechts aus `X-Forwarded-For`: Der erste Eintrag, der nicht der Webserver ist, gilt; was ein Browser selbst einträgt, zählt nicht. Ohne `-behind-proxy` sähe das Programm hinter einem Webserver nur dessen Adresse: Dann würden Fehlversuche aller Benutzer zusammengezählt, und dasselbe gälte für die Sperre nach ungültigen Zugangsschlüsseln anderer Programme. Hinter einem Webserver deshalb immer `-behind-proxy` angeben. Steht der Webserver auf einem anderen Rechner, zusätzlich `-tls-cert`/`-tls-key` angeben und vom Webserver per HTTPS zum Programm verbinden.

Caddy (holt das Zertifikat selbst; zum Ausprobieren ohne öffentlichen Namen `tls internal` ergänzen):

```
landkarte.nordwind.example {
    reverse_proxy 127.0.0.1:8080
}
```

nginx:

```
server {
    listen 443 ssl;
    server_name landkarte.nordwind.example;
    ssl_certificate     /etc/ssl/landkarte.crt;
    ssl_certificate_key /etc/ssl/landkarte.key;
    client_max_body_size 32m;
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-For   $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**Zugangsschlüssel in Logs des Webservers:** Andere Programme schicken ihren Schlüssel im Kopf `Authorization: Bearer …`. nginx schreibt diesen Kopf im Standardformat nicht ins Zugriffsprotokoll, Caddy schwärzt ihn; das soll so bleiben. Also in nginx kein `$http_authorization` in ein `log_format` aufnehmen und in Caddy nicht `log_credentials` einschalten. Das Programm selbst schreibt Schlüssel nie in Log oder Protokoll, nur ihr Kennzeichen `eak_…`.

Mit HTTPS heißt das Sitzungscookie `__Host-session` (nur über HTTPS, nur für diese Seite), und der Browser bekommt `Strict-Transport-Security` (ein Jahr). Zum Ausprobieren ohne echtes Zertifikat ein selbst signiertes erzeugen (der Browser warnt dann einmal):

```
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" -keyout test.key -out test.crt
openeam-linux-amd64 -addr 127.0.0.1:8443 -tls-cert test.crt -tls-key test.key
```

**Was das Programm auch mit HTTPS nicht leistet:**

- keine Zwei-Faktor-Anmeldung, kein Single Sign-on, kein Verzeichnisdienst;
- kein „Passwort vergessen“ per E-Mail; ein Administrator setzt ein neues Startpasswort, für den letzten Administrator gibt es nur den Notweg im Terminal;
- die Datenbank und die Sicherungen sind nicht verschlüsselt; wer den Ordner `data` lesen kann, sieht alle Daten und die Passwort-Hashes. Ordner und Sicherungen deshalb nur für das Konto lesbar machen, unter dem das Programm läuft;
- kein Abruf und keine Erneuerung von Zertifikaten im Programm selbst (dafür Weg 2 mit Caddy);
- eine Datenbankverbindung, gedacht für eine Handvoll gleichzeitiger Benutzer.

## Im Container betreiben

Wer Docker oder Podman nutzt, kann das Programm als Container betreiben. Ein fertiges Image zum Herunterladen gibt es nicht; das Image entsteht auf dem eigenen Rechner aus dem Quellcode. Es enthält nur das Programm, kein Betriebssystem, und das Programm läuft darin nicht als Administrator (Root), sondern als Benutzer 65532. Lizenz (`/LICENSE`, `/NOTICE`) und die Hinweise zu Fremdsoftware mit allen Lizenztexten (`/THIRD-PARTY-NOTICES.md`) liegen im Image; wer das Image weitergibt, gibt sie damit schon mit.

**Mit Caddy (empfohlen):** Im Ordner `deploy` liegt eine Compose-Datei für zwei Container: das Programm und davor den Webserver Caddy, der HTTPS übernimmt und sich das Zertifikat selbst holt. Caddy teilt das Netz des Programms; für beide ist `127.0.0.1` derselbe Rechner, das Programm lauscht nur dort.

1. Im Ordner `deploy` starten: `DOMAIN=landkarte.nordwind.example docker compose up -d --build`. Der Name muss auf diesen Rechner zeigen, und die Ports 80 und 443 müssen erreichbar sein. Zum Ausprobieren `DOMAIN=…` weglassen: Dann gilt `https://localhost` mit einem Zertifikat von Caddy selbst, vor dem der Browser warnt.
2. `docker compose logs openeam` zeigt die Betriebsausgabe, beim allerersten Start mit dem Einrichtungscode.
3. Im Browser `https://landkarte.nordwind.example` öffnen und das erste Konto einrichten wie unter „Anmelden“ beschrieben.
4. `docker compose ps` zeigt beim Programm nach spätestens einer Minute `healthy`: Der Container prüft sich alle 30 Sekunden selbst mit `-health`. Caddy startet erst, wenn das Programm `healthy` ist.
5. **Neustart und Aktualisierung:** Immer beide Container neu starten, mit `docker compose restart` ohne Dienstnamen (nach einem Update `docker compose up -d --build`, danach ebenso `docker compose restart`). Caddy hängt am Netz des Programm-Containers; wird nur das Programm neu gestartet, ist `https://…` nicht mehr erreichbar (im Browser etwa `PR_END_OF_FILE_ERROR`), bis auch Caddy neu startet. Anmeldung und Daten bleiben dabei erhalten. Die Compose-Datei startet Caddy bei `docker compose restart openeam` zwar selbst mit, nach einem Absturz und automatischem Neustart durch Docker aber nicht.

Die Daten liegen im Volume `openeam-data`: Datenbank, `backups/` und `languages/`. Die tägliche Sicherung landet damit im selben Volume; sie zusätzlich nach außen kopieren, etwa mit `docker compose cp openeam:/data/backups ./sicherungen-kopie`. Eine Sicherung von Hand: `docker compose exec openeam /openeam -backup`. Zurückspielen: `docker compose stop`, dann `docker compose run --rm --no-deps openeam -restore /data/backups/openeam-….db`, danach wieder `docker compose up -d`. Für ein Update den Quellcode erneuern und `docker compose up -d --build` aufrufen; muss die Datenbank aufgerüstet werden, sichert das Programm sie vorher selbst. Die Einstellungen (Zeitzone, Zahl der Sicherungen, Format der Betriebsausgabe) stehen in `deploy/compose.yaml` als Umgebungsvariablen.

**Ohne Caddy, mit eigenem Zertifikat:** Das Programm übernimmt HTTPS selbst. Den Ordner mit Zertifikat und Schlüssel als Ganzes einhängen (nicht die einzelnen Dateien), damit ein erneuertes Zertifikat ohne Neustart ankommt; beide Dateien müssen für den Benutzer 65532 lesbar sein. Zum Beispiel: `docker build -t openeam:local .` im Hauptordner, dann `docker run -d --name openeam -p 443:8443 -v openeam-data:/data -v /etc/landkarte:/certs:ro -e EA_ADDR=:8443 -e EA_TLS_CERT=/certs/landkarte.crt -e EA_TLS_KEY=/certs/landkarte.key openeam:local`.

**Podman:** Statt Compose ein Pod für beide Container. Damit die Statusprüfung wirkt, das Image mit `--format docker` bauen; Ports unter 1024 brauchen ohne Root `net.ipv4.ip_unprivileged_port_start=80`:

```
podman build --format docker -t openeam:local .
podman pod create --name openeam -p 80:80 -p 443:443
podman run -d --pod openeam --name openeam-app --read-only --tmpfs /tmp -v openeam-data:/data -e EA_ADDR=127.0.0.1:8080 -e EA_BEHIND_PROXY=127.0.0.1 openeam:local
podman run -d --pod openeam --name openeam-caddy -e DOMAIN=landkarte.nordwind.example -v ./deploy/Caddyfile:/etc/caddy/Caddyfile:ro,Z -v caddy-data:/data docker.io/library/caddy:2
```

**Versionsnummer im Image:** Ohne Angabe zeigt das Programm im Container `dev`; mit `VERSION=<Nummer> docker compose up -d --build` trägt es die angegebene Nummer.

Hinweis: Der Weg mit Docker und Compose ist von Hand ausprobiert (Docker 29 mit Compose 5), Podman bisher nicht.

## Anmelden

OpenEAM verlangt immer eine Anmeldung mit Benutzername und Passwort, auch auf dem eigenen Rechner.

**Erster Start: Verwalter einrichten.** Solange es noch kein Konto gibt, zeigt das Terminal beim Start oben die Zeile `Einrichtungscode:   4821-7730 (für das erste Konto)`. In der Betriebsausgabe, auch bei Dienst und Container, steht er in der Zeile

`Noch kein Konto eingerichtet. Einrichtungscode für den ersten Verwalter: 4821-7730`

Der Browser zeigt statt der Landkarte die Seite „Ersten Verwalter einrichten“. Dort eintragen:

- den **Einrichtungscode** aus dem Terminal. Er gilt nur für diesen Programmlauf; nach einem Neustart steht ein neuer Code im Terminal.
- einen **Benutzernamen**, zum Beispiel `max`. Groß- und Kleinschreibung spielen beim Anmelden keine Rolle. Erlaubt sind Buchstaben, Ziffern und `.` `_` `-` `@`.
- einen **Anzeigenamen**, zum Beispiel „Max Muster“ (darf leer bleiben).
- ein **Passwort** mit mindestens 12 Zeichen, zweimal. Sonderzeichen sind keine Pflicht; ein Satz aus mehreren Wörtern ist gut. Abgelehnt werden Passwörter, die fast nur aus dem Benutzernamen bestehen, und sehr bekannte wie `123456789012`.

Nach **Einrichten und anmelden** ist man als Administrator angemeldet und sieht die Landkarte. Die Daten bleiben dabei, wie sie sind.

**Erste Anmeldung mit einem Startpasswort.** Wer sein Passwort von einem Administrator bekommen hat (neues Konto oder „Neues Startpasswort“) oder es über den Notweg neu gesetzt hat, sieht nach der Anmeldung sofort das Fenster „Bitte ein eigenes Passwort wählen“. Es lässt sich nicht schließen, auch nicht mit Esc; statt „Abbrechen“ gibt es nur **Abmelden**. Ins Feld „Startpasswort“ das erhaltene Passwort eingeben, darunter zweimal ein eigenes (mindestens 12 Zeichen, nicht dasselbe wie das Startpasswort, sonst kommt „Das neue Passwort muss sich vom bisherigen unterscheiden.“). Danach lädt die Landkarte, und Anmeldungen auf anderen Geräten mit dem Startpasswort enden. Vorher geht nichts anderes; ein direkter Aufruf meldet „Bitte zuerst ein eigenes Passwort wählen.“ Der erste Verwalter aus der Einrichtung hat sein Passwort selbst gewählt und sieht das Fenster nicht.

**Später: Anmelden.** Bei jedem Besuch ohne gültige Anmeldung erscheint die Seite „Anmelden“. Eine Anmeldung hält 12 Stunden ohne Bedienung und höchstens 7 Tage; danach erscheint die Anmeldeseite wieder, auch mitten in der Arbeit. Nach dem Anmelden lädt die Landkarte neu.

**Falsches Passwort.** Die Meldung lautet immer „Benutzername oder Passwort falsch.“, auch wenn es den Namen nicht gibt. Nach 5 Fehlversuchen in Folge ist das Anmelden mit diesem Namen von diesem Rechner aus 15 Minuten gesperrt; die Meldung nennt die Uhrzeit. Von einem anderen Rechner aus ist dasselbe Konto nicht gesperrt. Wer also von einem fremden Rechner aus Passwörter rät, sperrt nur sich selbst aus.

**Oben rechts** steht, wer angemeldet ist, mit der Rolle in Klammern, zum Beispiel „Max Muster (Administrator)“. Daneben:

- **Passwort ändern:** öffnet ein kleines Fenster. Das bisherige Passwort und zweimal das neue eingeben (mindestens 12 Zeichen). Andere Anmeldungen desselben Kontos, etwa auf einem zweiten Rechner, enden dabei; die eigene bleibt.
- **Abmelden:** beendet die Anmeldung sofort und zeigt wieder die Anmeldeseite.
- **Sprache:** Auswahl der Sprache der Oberfläche. Die Wahl gilt für das eigene Konto, auf jedem Rechner, und die Seite lädt sofort neu. „wie im Browser“ nimmt die Sprache, die im Browser eingestellt ist; gibt es sie nicht, erscheint Deutsch. Zur Wahl stehen Deutsch und Englisch (britisches Englisch). Steht hinter einer Sprache „(unvollständig)“, fehlen dort noch Texte; sie erscheinen auf Deutsch. Das kann nur bei zusätzlichen Sprachdateien vorkommen (nächster Absatz). Die Anmeldeseite folgt der Sprache des Browsers, auch nach dem Abmelden. Die Importvorlagen kommen in der gewählten Sprache (Abschnitt „[Eigene Daten mit einer Importvorlage erfassen](daten-pflegen-und-importieren.md#eigene-daten-mit-einer-importvorlage-erfassen)“). Namen und Beschreibungen aus den eigenen Daten werden nie übersetzt. Auch Datum und Zahlen richten sich nach der gewählten Sprache.

**Weitere Sprachen.** Wer das Programm betreibt, kann eine zusätzliche Sprachdatei in den Ordner `languages` neben der Datenbank legen, beim üblichen Start also `data/languages/`, etwa `fr.json`. Das Programm prüft sie beim Start; ist sie fehlerhaft, lässt es sie weg und nennt im Terminal Datei und Fehler. Wie eine solche Datei aufgebaut ist, steht in der Entwicklerdokumentation.

Wer das Passwort vergessen hat, nutzt den Notweg unter [Häufige Probleme](fehlersuche.md#häufige-probleme).

**Rollen.** Jedes Konto hat eine von vier Rollen. Die Oberfläche zeigt nur, was die Rolle darf; der Server prüft es zusätzlich bei jedem Klick.

| | Leser | Pfleger | Architekt | Administrator |
|---|:-:|:-:|:-:|:-:|
| Landkarte, Roadmap, Lücken, Portfolio, Abhängigkeiten ansehen | ✓ | ✓ | ✓ | ✓ |
| Felder ändern, Beziehungen anlegen und löschen | – | nur eigene Elemente | ✓ | ✓ |
| Elemente anlegen und löschen | – | – | ✓ | ✓ |
| Portfolio-Entscheidung einer Anwendung setzen, auch beim Import | – | – | – | ✓ |
| „Pflegende Konten“ eintragen | – | – | ✓ | ✓ |
| Dateien importieren | – | – | ✓ | ✓ |
| Priorität einer **neuen** Quelle beim Import festlegen | – | – | ✓ | ✓ |
| Priorität bestehender Quellen und von „manuell“ ändern | – | – | – | ✓ |
| Daten als Excel-Datei ausführen | ✓ | ✓ | ✓ | ✓ |
| Sicherung erstellen | – | – | ✓ | ✓ |
| Alle Daten löschen, Speicherort sehen | – | – | – | ✓ |
| Konten verwalten, Protokoll ansehen | – | – | – | ✓ |
| eigenes Passwort ändern, abmelden | ✓ | ✓ | ✓ | ✓ |

Ein **Pfleger** ist eine Fachperson, die nur ihren Teil der Landschaft pflegt, etwa die Vertriebsleitung ihre Anwendungen. Was „eigene Elemente“ sind, legt ein Architekt oder Administrator im Seitenfenster unter „Pflegende Konten“ fest (siehe „[Pflegende Konten und die Rolle Pfleger](daten-pflegen-und-importieren.md#pflegende-konten-und-die-rolle-pfleger)“).

Ein Leser sieht im Seitenfenster keine Stifte und keine Löschknöpfe, ein Pfleger nur an seinen eigenen Elementen. Bei beiden heißt der Reiter „Quellen“ statt „Import“: Dort stehen nur die Quellen mit ihren Prioritäten und das Importprotokoll. Ein Architekt, der eine Datei in eine schon bestehende Quelle einliest, etwa noch einmal die Monitoring-Liste unter dem Namen „monitoring“, sieht die Priorität ausgegraut mit dem Hinweis „Die Quelle „monitoring“ gibt es schon; ihre Priorität 80 bleibt. Ändern kann sie nur ein Administrator.“ Für einen neuen Quellennamen gilt die eingetragene Priorität.

Das bei der Einrichtung angelegte Konto ist Administrator. Weitere Konten legt ein Administrator auf der Seite „Konten“ an.

## Konten verwalten (nur Administrator)

Administratoren sehen oben den zusätzlichen Reiter **Konten**.

**Konto anlegen:** Benutzername, Anzeigename und Rolle eintragen, **Anlegen** klicken. Bei Nordwind etwa `lea` als Leserin für die Geschäftsführung, `arno` als Architekt für die IT-Leitung und `pia` als Pflegerin für den Vertrieb. Das Programm vergibt ein Startpasswort aus vier Vierergruppen, zum Beispiel `eeyw-94RB-AdUv-cPEr`, und zeigt es in einem grün umrandeten Kasten **nur dieses eine Mal** an, mit Knopf **Kopieren**. Das Passwort an die Person weitergeben; sie meldet sich damit an und muss sofort ein eigenes wählen (siehe „Erste Anmeldung mit einem Startpasswort“). Gibt es den Namen schon, meldet das Programm „Den Benutzernamen "lea" gibt es schon.“; „Lea“ und „lea“ sind dabei derselbe Name.

Im Benutzernamen sind nur die Buchstaben a–z, ä, ö, ü und ß, die Ziffern 0–9 und die Zeichen . _ - @ erlaubt, 2 bis 64 Zeichen. Großbuchstaben werden klein geschrieben, aus „Jürgen.Weiß@Nordwind“ wird `jürgen.weiß@nordwind`. Leerzeichen, andere Sonderzeichen und Buchstaben anderer Schriften lehnt das Programm ab und nennt das Zeichen, etwa „Nicht erlaubt ist ein Leerzeichen.“ So entstehen keine zwei Konten, die gleich aussehen, etwa „anna“ einmal mit lateinischem und einmal mit kyrillischem „а“. Die Regel gilt für neue Konten und für die Einrichtung; ältere Konten mit anderen Zeichen melden sich weiter an wie bisher.

**Liste der Konten:** Für jedes Konto stehen Benutzername, Anzeigename, Rolle, Status (aktiv oder gesperrt) und wann es sich zuletzt angemeldet hat („noch nie“ bei neuen Konten). Das eigene Konto ist mit „(Sie)“ markiert.

- **Anzeigename ändern:** im Feld überschreiben und das Feld verlassen oder Enter drücken.
- **Rolle ändern:** in der Auswahl eine andere Rolle wählen. Laufende Anmeldungen dieses Kontos enden; die Person meldet sich neu an und hat dann die neuen Rechte.
- **Sperren:** nach einer Rückfrage kann sich die Person nicht mehr anmelden, laufende Anmeldungen enden sofort. Beim Anmeldeversuch sieht sie „Dieses Konto ist gesperrt. Bitte an einen Verwalter wenden.“ **Entsperren** macht das rückgängig.
- **Neues Startpasswort:** nach einer Rückfrage gilt das bisherige Passwort nicht mehr, laufende Anmeldungen enden, Sperren nach Fehlversuchen werden aufgehoben. Das neue Startpasswort erscheint wieder einmal im grünen Kasten; bei der nächsten Anmeldung muss die Person wieder ein eigenes wählen.

Konten lassen sich nicht löschen, nur sperren; so bleibt nachvollziehbar, wer früher etwas getan hat. Die eigene Rolle und das eigene Konto sperren kann nur ein anderer Administrator; so sperrt sich niemand versehentlich selbst aus. Jede dieser Aktionen steht im Protokoll.

## Protokoll (nur Administrator)

Administratoren sehen oben den Reiter **Protokoll**. Er zeigt, wer wann was getan hat, die neuesten Einträge oben, 50 je Seite. Mit **← Neuere** und **Ältere →** blättert man; darunter steht etwa „Seite 1 von 3 · 123 Einträge“.

Jede Zeile nennt Zeitpunkt, Konto, Art, Objekt, einen Kurztext und die Adresse, von der aus gearbeitet wurde (auf dem eigenen Rechner `127.0.0.1`, beim Notweg „Kommandozeile“). Im Protokoll stehen:

- Anmeldungen, Abmeldungen und Fehlversuche, Passwortwechsel, Einrichtung und Notweg;
- angelegte und geänderte Konten, etwa „Rolle Leser → Architekt“ oder „gesperrt“;
- Dienstkonten und Zugangsschlüssel: angelegt, gesperrt, Ablaufdatum geändert, etwa „gültig bis 27.11.2026 → 07.11.2027“, und „läuft bald ab“. Ein Schlüssel heißt dort nur mit Bezeichnung und Kennzeichen, etwa „„Monitoring nachts“ (eak_RACJNDR7TUGH)“, nie mit dem geheimen Teil;
- geänderte Felder mit altem und neuem Wert, zum Beispiel bei ProFab ERP (A-001) „Version: „8.3“ → „9.0““. Ändert ein Handwert den geltenden Wert nicht, steht dort, was er bewirkt: „Reifegrad: Handwert „3“ gesetzt, gültiger Wert unverändert“ (der Wert ist jetzt per Hand festgehalten; ein späterer Import aus einer Quelle mit niedrigerer Priorität, etwa Excel, ändert ihn nicht mehr) oder „… gesetzt, gilt nicht, Quelle „excel“ hat Vorrang“ (eine Quelle mit höherer Priorität gewinnt); dazu verworfene Handwerte, angelegte und gelöschte Elemente und Beziehungen;
- Lieferungen und Rückzüge über die Schnittstelle mit Element, Quelle und Schlüssel, etwa „geändert, Quelle „Monitoring“: Betriebssystem und Version: … („Monitoring nachts“ …)“; Sammellieferungen stehen wie Importe mit ihren Zahlen darin;
- Importe mit Datei und Blatt, Quelle, Priorität und Zahlen, etwa „Anwendungssysteme, Quelle „excel“ (Priorität 50): 9 neu, 0 geändert, …“; beim ersten Blatt einer neuen Quelle steht zusätzlich „neue Quelle“;
- Änderungen der Priorität von „manuell“, Sicherungen und „Alle Daten löschen“.

**Filter:** Über der Tabelle lassen sich ein Zeitraum (**Von**, **Bis**, beide Tage eingeschlossen), ein **Konto** und eine **Art** wählen, zum Beispiel alle „Feld geändert“ von Arno im November. Die Tabelle passt sich sofort an. **Filter zurücksetzen** zeigt wieder alles. Unter „Konto“ gibt es zusätzlich „Ohne Konto (unbekannter Name)“: Fehlversuche mit einem Benutzernamen, den es nicht gibt.

Passwörter, Startpasswörter und der Einrichtungscode stehen nie im Protokoll. Bei einem Fehlversuch mit einem unbekannten Namen steht nur „unbekannter Benutzername“, nicht der eingetippte Text; oft ist das ein Passwort im falschen Feld. Das Protokoll lässt sich nicht ändern und nicht löschen, auch nicht mit „Alle Daten löschen“. Nur Schritte, die die ganze Datenbank ersetzen, nehmen es mit: Zurückspielen einer Sicherung bringt das Protokoll dieser Sicherung zurück, und im Mandantenbetrieb beginnt das Protokoll eines Mandanten beim Zurücksetzen neu und verschwindet beim Löschen mit seiner Datei (die Sicherungen davor enthalten es weiter; das Systemprotokoll bleibt).

## Daten sichern und zurückspielen

- **Sichern:** Auf der Seite „Import“ ganz unten **Sicherung erstellen** klicken. Das Programm legt eine vollständige Kopie im Ordner `data/backups` an, mit Datum und Uhrzeit im Namen, zum Beispiel `openeam-2026-11-07-1313.db`, und nennt den Pfad. Das geht auch, während man arbeitet. Wer mehrmals in derselben Minute sichert, bekommt `-2`, `-3` und so weiter angehängt.
- **Ohne Oberfläche:** `./openeam-linux-amd64 -backup` legt dieselbe Sicherung an und beendet sich gleich wieder, auch während das Programm läuft, etwa für einen nächtlichen Auftrag des Betreibers. Es meldet zum Beispiel „Sicherung erstellt: …/data/backups/openeam-2026-11-13-2008.db (3844 KB, Schemastand …, 1050 Elemente, 1818 Beziehungen)“. Wer `-data` benutzt, gibt es hier ebenfalls an. Bei beendetem Programm reicht es auch, die Datei `data/openeam.db` zu kopieren.
- **Zurückspielen:** Programm beenden (Strg+C), dann `./openeam-linux-amd64 -restore data/backups/openeam-2026-11-13-2008.db` aufrufen. Das Programm prüft die Sicherung vorher (lesbar, unbeschädigt, eine Datenbank von OpenEAM, nicht von einer neueren Version), legt die bisherige Datenbank als `openeam-ersetzt-…` zu den Sicherungen, setzt die Sicherung an ihre Stelle und meldet „Zurückgespielt: … (Schemastand …, 1050 Elemente, 1818 Beziehungen) …“. Danach normal starten; es zeigt dann genau den Stand der Sicherung. Läuft das Programm noch, lehnt `-restore` ab („Das Programm läuft schon mit der Datenbank …“) und ändert nichts. Eine Sicherung einer älteren Version rüstet das Programm beim nächsten Start auf, mit Sicherung vorher.
- **Sperrdatei:** Solange das Programm läuft, hält es neben der Datenbank die Datei `openeam.db.lock` (immer zum Namen der benutzten Datenbank). Daran erkennt `-restore`, dass es noch läuft, und ein zweiter Start auf derselben Datenbank bricht ab. Die Datei bleibt nach dem Beenden liegen und stört nicht; die Sperre selbst endet mit dem Programm, auch nach einem Absturz.
- **Täglich von selbst:** Solange das Programm läuft, sichert es einmal am Tag in denselben Ordner, mit `auto` im Namen, zum Beispiel `openeam-auto-2026-11-13-0930.db`: gleich nach dem ersten Start eines Tages und danach alle 24 Stunden. Das Protokoll zeigt „Automatische Sicherung erstellt (… KB)“ ohne Konto, das Terminal „Automatische Sicherung erstellt: …“. Es bleiben die 14 jüngsten automatischen Sicherungen, bei täglichem Betrieb also zwei Wochen; ältere löscht das Programm und schreibt das ins Protokoll („4 ältere automatische Sicherungen gelöscht (es bleiben 14)“). Die Zahl lässt sich mit `-backup-keep` ändern (siehe „Programm starten“). Von Hand erstellte Sicherungen und die vor einem Update löscht das Programm nie. Schlägt eine automatische Sicherung fehl, steht das im Protokoll und im Terminal, und das Programm versucht es nach einer Stunde wieder.
- **Vor einem Update von selbst:** Muss eine neue Version die Datenbank aufrüsten, kopiert das Programm sie beim Start vorher in den Ordner der Sicherungen, zum Beispiel nach `openeam-vor-schema-…-2026-12-01-0900.db` (an der Stelle von „…“ steht der neue Schemastand), und meldet im Terminal „Datenbank von Schemastand … auf … aufgerüstet; vorher gesichert nach …“. Diese Sicherungen löscht das Programm nie. Gelingt die Kopie nicht, etwa weil das Laufwerk voll ist, startet das Programm nicht und lässt die Datenbank unverändert („Vor dem Aufrüsten … ließ sich keine Sicherung … anlegen …“). Dann Platz schaffen und neu starten. Zurück zur alten Version: alte Programmdatei einspielen und diese Sicherung wie oben zurückspielen.
- **Im Mandantenbetrieb:** Dort sichert jeder Mandant in seinen eigenen Ordner, die Verwaltung des Programms spielt Sicherungen eines Mandanten in der Oberfläche zurück, während das Programm läuft, und die tägliche Sicherung erfasst nur geänderte Mandanten. `-backup` und `-restore` gibt es dort nicht. Einzelheiten unter „[Mandantenbetrieb](mandantenbetrieb.md#mehrere-mandanten-in-einer-installation-mandantenbetrieb)“.
