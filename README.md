# OpenEAM – Enterprise Architecture Management

[English version](README.en.md)

OpenEAM ist ein schlankes Werkzeug für die Unternehmensarchitektur (Enterprise Architecture) kleiner und mittlerer Unternehmen. Es zeigt, welche Ziele ein Unternehmen hat, welche Fähigkeiten es dafür braucht und welche Anwendungen, IT-Systeme und Geräte dahinter stehen, als Landkarte mit ihren Beziehungen. Dazu kommen geplante Vorhaben mit ihrer Roadmap, ein Zielbild zu einem Stichtag und eine Lückenanalyse. Die Daten kommen aus Excel- und CSV-Listen und lassen sich in der Oberfläche pflegen. OpenEAM läuft auf dem eigenen Rechner oder mit HTTPS im Netz, immer mit Anmeldung.

<a href="docs/bilder/landkarte-de.png"><img src="docs/bilder/landkarte-de.png" alt="Landkarte der Beispielfirma Nordwind mit den Schichten Strategie, Fähigkeiten, Anwendungen, IT-Systeme und Hardware" width="80%"></a>

*Landkarte: alle Elemente in fünf Schichten, die Farbe zeigt den Lebenszyklus und ⚠ den Handlungsbedarf.*

## Was OpenEAM ausmacht

- **Klein und schnell gestartet:** eine Programmdatei, keine Installation, keine Administratorrechte. Die Oberfläche läuft im Browser.
- **Daten bleiben lokal:** Alles steht in einer Datenbankdatei neben dem Programm. OpenEAM baut keine Verbindungen nach außen auf: keine Nutzungsstatistik, keine Suche nach Updates, keine Schriften oder Skripte von fremden Servern. Es läuft auch ohne Internet.
- **Mit vorhandenen Listen beginnen:** Import aus Excel und CSV, mit Importvorlagen und einer Vorschau vor jeder Übernahme.
- **Deutsch und Englisch:** Oberfläche, Vorlagen und Anleitung.

<a href="docs/bilder/portfolio-de.png"><img src="docs/bilder/portfolio-de.png" alt="Portfolio der Beispielfirma Nordwind: neun Anwendungen in einer Matrix aus Fachlichem Wert und Technischer Qualität, darunter die Liste" width="80%"></a>

*Portfolio: Anwendungen nach Fachlichem Wert und Technischer Qualität, mit der Entscheidung zu investieren, zu tolerieren, zu migrieren oder zu eliminieren.*

<a href="docs/bilder/abhaengigkeiten-de.png"><img src="docs/bilder/abhaengigkeiten-de.png" alt="Abhängigkeiten der Anwendung ProFab ERP in vier Stufen über Anwendungen, IT-Systeme und Hardware bis zu den Standorten" width="80%"></a>

*Abhängigkeiten: wovon ein Element abhängt oder was betroffen ist, wenn es ausfällt, Stufe für Stufe.*

## Herunterladen

Fertige Programme liegen auf der Seite [Releases](https://github.com/sandbox-works/openeam/releases), je Rechner ein Archiv:

| Rechner | Archiv endet auf | Geprüft |
|---|---|---|
| Windows | `windows-amd64.zip` | ja (Windows 11) |
| Mac mit Apple-Chip | `darwin-arm64.zip` | noch nicht |
| Mac mit Intel-Prozessor | `darwin-amd64.zip` | noch nicht |
| Linux | `linux-amd64.tar.gz` | ja |
| Linux mit ARM-Prozessor | `linux-arm64.tar.gz` | noch nicht |

Jedes Archiv enthält das Programm, eine kurze Startanleitung (`LIESMICH.txt`, `README.txt`), die Beispieldaten im Ordner `nordwind` und die Lizenztexte. Ob ein Archiv unverändert angekommen ist, zeigt der Vergleich mit der Datei `SHA256SUMS` ([so geht es](docs/anleitung/erste-schritte.md#programm-herunterladen)). Wer lieber selbst baut: [Bauen und testen](#bauen-und-testen).

## Starten

1. Das Archiv in einen eigenen Ordner entpacken und das Programm darin starten: unter Windows und macOS mit einem Doppelklick, unter Linux im Terminal mit `./openeam-linux-amd64`. Windows und macOS warnen beim ersten Mal, weil das Programm nicht signiert ist; was dann zu tun ist, steht je System unter [Erste Schritte](docs/anleitung/erste-schritte.md#1-programm-starten).
2. Oben im Fenster des Programms stehen die Adresse für den Browser und beim ersten Start ein Einrichtungscode, etwa `Einrichtungscode:   4821-7730`. Darunter folgen technische Meldungen.
3. Im Browser `http://127.0.0.1:8080` öffnen, auf der Seite „Ersten Verwalter einrichten“ den Code, einen Benutzernamen und ein Passwort mit mindestens 12 Zeichen eingeben.
4. Zum Beenden das Fenster des Programms schließen oder darin Strg+C drücken.

So gestartet ist OpenEAM nur auf dem eigenen Rechner erreichbar. Die Daten liegen in `data/openeam.db` neben der Programmdatei.

## Erste Schritte mit Nordwind

Die Beispieldaten der erfundenen Firma Nordwind Maschinenbau GmbH liegen bei: im Archiv unter `nordwind/nordwind-beispieldaten.xlsx`, in diesem Repository unter `testdata/`. [Erste Schritte](docs/anleitung/erste-schritte.md) führt in etwa 15 Minuten durch:

1. Programm starten und den ersten Verwalter einrichten,
2. die Beispieldaten einlesen (41 Elemente, 69 Beziehungen),
3. die Landkarte ansehen,
4. ein Element ändern,
5. ein Vorhaben in der Roadmap ansehen und sein Zielbild öffnen,
6. das Portfolio der Anwendungen ansehen.

## Eigene Daten

Auf der Seite „Import“ gibt es zwei Importvorlagen für Excel: eine einfache nur für Anwendungen und eine für den ganzen Bestand. Ausfüllen, hochladen, die Vorschau ansehen, übernehmen. Vorhandene Listen gehen auch ohne Vorlage; dann ordnet man die Spalten einmal zu. Am besten nimmt man dafür eine Kopie des Programms in einem neuen, leeren Ordner, damit sich eigene Daten und Nordwind nicht mischen. Mehr: [Daten pflegen und importieren](docs/anleitung/daten-pflegen-und-importieren.md).

## Allein, im Team oder mit mehreren Landschaften

- **Einzelbetrieb** (Vorgabe): eine Landschaft, auf dem eigenen Rechner oder für mehrere Personen mit eigenen Konten und Rollen.
- **Im Team:** im Netz nur mit HTTPS, mit eigenem Zertifikat oder hinter einem Webserver ([Für Kollegen im Netz freigeben](docs/anleitung/betrieb.md#für-kollegen-im-netz-freigeben)). Für Docker liegen `Dockerfile` und `deploy/compose.yaml` mit Caddy als Webserver bei ([Im Container betreiben](docs/anleitung/betrieb.md#im-container-betreiben)); ein fertiges Image zum Herunterladen gibt es nicht.
- **Mandantenbetrieb:** mehrere streng getrennte Landschaften in einer Installation, eingeschaltet mit `-multi-tenant` ([Mandantenbetrieb](docs/anleitung/mandantenbetrieb.md)).

## Stand und Grenzen

OpenEAM ist eine frühe Version. Einen Einsatz mit echten Anwendern in einem Unternehmen gab es noch nicht.

- **Geprüft** (automatische Tests und Handtests): Einzelbetrieb unter Linux mit Import, Landkarte, Roadmap, Lücken, Portfolio und Abhängigkeiten; unter Windows 11 Start, Import, Lücken und Portfolio.
- **Noch ohne Praxiserfahrung:** Schnittstelle (Einzelheiten können sich bis Version 1.0 ändern), Mandantenbetrieb und Betrieb im Netz. Eine unabhängige Sicherheitsprüfung gab es nicht; ohne weitere Einstellung ist OpenEAM nur auf dem eigenen Rechner erreichbar.
- **Größe:** gedacht für einige hundert bis wenige tausend Elemente und eine Handvoll gleichzeitiger Benutzer; ab etwa 10.000 Elementen wird es spürbar langsam.
- **Nicht geprüft:** macOS, Linux mit ARM, Safari, Podman, Screenreader, Telefone und Tablets. Docker wurde nur mit einem früheren Stand ausprobiert.
- **Updates** übernehmen die Daten; vorher trotzdem eine [Sicherung anlegen](docs/anleitung/betrieb.md#daten-sichern-und-zurückspielen). Zurück geht es nur mit einer Sicherung.
- **Englisch:** Die englischen Texte sind nicht muttersprachlich geprüft; Hinweise auf Fehler sind willkommen.

Rückmeldungen bitte als [Issue](https://github.com/sandbox-works/openeam/issues), Näheres unter [Beitragen](CONTRIBUTING.md).

## Grundbegriffe in Kürze

- **Schichten:** Die Landkarte ordnet alles in fünf Schichten: Strategie (Ziele), Fähigkeiten, Anwendungen, IT-Systeme und Hardware.
- **Elemente und Beziehungen:** Jeder Eintrag ist ein Element mit einer Kennung, etwa `A-001` für eine Anwendung. Beziehungen verbinden Elemente, etwa „läuft auf“ oder „unterstützt“.
- **Lebenszyklus:** Jedes Element ist In Planung, Aktiv, Auslaufend oder Außer Betrieb.
- **Vorhaben und Roadmap:** Ein Vorhaben ist eine geplante Veränderung mit Beginn und Ende; es kann Elemente neu bringen, ändern, ablösen oder außer Betrieb nehmen. Die Roadmap zeigt die Vorhaben auf einer Zeitachse, das Zielbild die Landschaft danach.
- **Lücken:** Die Lückenanalyse meldet, was fehlt oder riskant ist, etwa eine Anwendung ohne Beziehung oder ein Support, der bald endet.
- **Portfolio:** ordnet die Anwendungen nach Fachlichem Wert und Technischer Qualität in vier Felder: tolerieren, investieren, migrieren, eliminieren. Die vier Felder folgen dem verbreiteten TIME-Modell (Tolerate, Invest, Migrate, Eliminate). Das Programm macht einen Vorschlag, die Entscheidung trägt ein Administrator ein.
- **Abhängigkeiten:** zeigen von einem Element aus Stufe für Stufe, was betroffen ist, wenn es ausfällt, oder wovon es abhängt.

Mehr dazu mit einem kleinen Glossar: [Grundbegriffe](docs/anleitung/grundbegriffe.md).

## Startoptionen

`-h` zeigt häufige Aufrufe und alle Optionen in Gruppen, `-help-all` dasselbe ausführlich mit Beispielen. Jede Einstellung lässt sich auch als Umgebungsvariable setzen, die Option geht vor; eine unbekannte Variable mit `EA_` am Anfang bricht den Start ab.

| Option | Umgebungsvariable | Vorgabe | Wozu |
|---|---|---|---|
| **Betrieb** | | | |
| `-data` | `EA_DATA` | `data/openeam.db` neben dem Programm | Datenbankdatei, Vorgabe data/openeam.db neben dem Programm |
| `-addr` | `EA_ADDR` | `127.0.0.1:8080` | Adresse und Port des Servers |
| `-log-format` | `EA_LOG_FORMAT` | `text` | Betriebsausgabe als text oder json (eine Zeile je Ereignis mit Ereignisnamen, siehe „Betriebsausgabe“ unter [Für Kollegen im Netz freigeben](docs/anleitung/betrieb.md#für-kollegen-im-netz-freigeben)) |
| `-backup-keep` | `EA_BACKUP_KEEP` | `14` | so viele tägliche Sicherungen bleiben; von Hand erstellte und die vor einer Migration löscht das Programm nie |
| **HTTPS und Netz** | | | |
| `-tls-cert` | `EA_TLS_CERT` | – | HTTPS: Zertifikat (PEM) |
| `-tls-key` | `EA_TLS_KEY` | – | HTTPS: privater Schlüssel (PEM) |
| `-behind-proxy` | `EA_BEHIND_PROXY` | – | hinter einem Webserver: dessen IP-Adressen |
| **Mandantenbetrieb** | | | |
| `-multi-tenant` | `EA_MULTI_TENANT` | `false` | Mandantenbetrieb einschalten: mehrere getrennte Landschaften in einer Installation (siehe [Mandantenbetrieb](docs/anleitung/mandantenbetrieb.md#mehrere-mandanten-in-einer-installation-mandantenbetrieb)) |
| `-tenant-list` | – | – | Mandanten auflisten; nur mit `-multi-tenant` |
| `-tenant-create <Name>` | – | – | Mandanten anlegen, leer oder mit `-template` als Kopie einer Vorlage; nur mit `-multi-tenant` |
| `-template <Datei>` | – | – | Vorlage für `-tenant-create`, aus dem Ordner `templates` neben der Datenbank |
| `-tenant-member <Nummer>` | – | – | Mitgliedschaft setzen, mit `-user` und `-role`; nur mit `-multi-tenant` |
| `-user <name>` | – | – | Benutzername für `-tenant-member` |
| `-role <Rolle>` | – | – | reader, maintainer, architect, admin oder none; Rolle im Mandanten, nur mit `-tenant-member` |
| **Sicherung** | | | |
| `-backup` | – | – | Sicherung schreiben und beenden; nach `data/backups/`, auch bei laufendem Programm |
| `-restore <Datei>` | – | – | Sicherung zurückspielen und beenden; prüft sie vorher, nur bei beendetem Programm; die bisherige Datenbank bleibt als `openeam-ersetzt-…` |
| **Version und Status** | | | |
| `-version` | – | – | Version und Schemastand zeigen |
| `-health` | – | – | Statusabruf des laufenden Programms auf der eigenen Adresse, Rückgabewert 0 oder 1, für den Container |
| **Notwege (Programm vorher beenden)** | | | |
| `-reset-password <name>` | – | – | neues Startpasswort für ein Konto |
| `-unlock <name>` | – | – | Sperre nach Fehlversuchen aufheben |
| **Hilfe** | | | |
| `-h` | – | – | diese kurze Hilfe |
| `-help-all` | – | – | ausführliche Hilfe mit Beispielen |

Notwege und Aufträge haben keine Umgebungsvariable; sie tun ihre Sache und beenden das Programm. Das laufende Programm hält die Sperrdatei `openeam.db.lock` neben der Datenbank; ein zweiter Start auf derselben Datenbank bricht ab. Welche Version man vor sich hat, zeigt `-version`; was je Version neu ist, steht in [docs/versionen.md](docs/versionen.md). Mehr, auch zum Betrieb im Netz mit HTTPS, hinter einem Webserver und im Container: [Betrieb](docs/anleitung/betrieb.md).

## Weiterlesen

Anleitung ([Übersicht](docs/anleitung.md)):

- [Erste Schritte mit Nordwind](docs/anleitung/erste-schritte.md)
- [Grundbegriffe](docs/anleitung/grundbegriffe.md)
- [Landkarte und Roadmap](docs/anleitung/landkarte-und-roadmap.md): Landkarte, Zielbild, Roadmap, Lückenanalyse, Portfolio, Abhängigkeiten
- [Daten pflegen und importieren](docs/anleitung/daten-pflegen-und-importieren.md)
- [Betrieb](docs/anleitung/betrieb.md): Startoptionen, Netz, Container, Konten, Protokoll, Sicherung
- [Mandantenbetrieb](docs/anleitung/mandantenbetrieb.md)
- [Schnittstelle](docs/anleitung/schnittstelle.md): Dienstkonten, Zugangsschlüssel, `/api/v1`
- [Fehlersuche](docs/anleitung/fehlersuche.md): häufige Probleme und was noch nicht geht

Weitere Dokumente:

- [docs/versionen.md](docs/versionen.md): was je Version neu ist und was Betreiber tun müssen.
- [docs/entwicklerdokumentation.md](docs/entwicklerdokumentation.md): für Programmierer, die den Code übernehmen.
- [docs/datenmodell.md](docs/datenmodell.md): alle Elementarten, Felder und Beziehungen zum Nachschlagen.
- [docs/rollenkonzept.md](docs/rollenkonzept.md): Rollen und Rechte.

## Bauen und testen

Go 1.26 oder neuer, ohne C-Compiler. Einzige Fremdabhängigkeit ist der SQLite-Treiber `modernc.org/sqlite`; Go lädt ihn beim ersten Bau selbst (Versionen in `go.mod`/`go.sum`). Die Tests laufen gegen SQLite, mit `EA_STORE=json go test ./...` zusätzlich gegen die JSON-Variante:

```
go vet ./... && go test ./...
go run . -addr 127.0.0.1:8080
```

Die Archive zum Herunterladen für alle fünf Ziele baut `go run ./tools/release <Nummer>` nach `dist/`, mit Prüfsummen. Einzelne Programmdateien:

```
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/openeam-windows-amd64.exe .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/openeam-darwin-arm64 .
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o dist/openeam-darwin-amd64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/openeam-linux-amd64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o dist/openeam-linux-arm64 .
```

Für eine Version mit Nummer zusätzlich `-ldflags "-X main.version=<Nummer>"`; ohne zeigt das Programm `dev+` und den Git-Stand.

Wer die Programmdateien oder ein Container-Image weitergibt, gibt LICENSE, NOTICE und [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) mit (Abschnitt „Lizenz“ unten); dort stehen alle eingebundenen Module mit ihren Lizenztexten.

Beispieldaten zum Ausprobieren (alle in `testdata/`): Beispielfirma Nordwind `nordwind-beispieldaten.xlsx`, dazu `nordwind-fachbereiche.xlsx` (nach der Hauptdatei), `nordwind-stakeholder.xlsx` (danach) und die zweite Quelle `quelle-monitoring.csv`; dieselben auf Englisch als `*.en.xlsx` und `quelle-monitoring.en.csv`.

## Entstehung

OpenEAM wurde mit starker Unterstützung durch KI-Werkzeuge entwickelt. Anforderungen, Architektur und Entscheidungen liegen beim Autor; der Code wird mit automatischen Tests und Handtests geprüft. Wie bei jeder Software können Fehler enthalten sein; es gilt der Gewährleistungsausschluss der Lizenz.

## Lizenz

OpenEAM steht unter der Apache License 2.0, Volltext in [LICENSE](LICENSE). Urheber und Copyright-Zeile stehen in [NOTICE](NOTICE). Eingebundene Software anderer Urheber mit ihren Lizenzen: [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md). Wer das Programm oder ein Container-Image weitergibt, gibt LICENSE, NOTICE und THIRD-PARTY-NOTICES.md mit; das Image enthält alle drei.

## Hinweis

OpenEAM ist noch in Entwicklung und wird ohne Gewähr bereitgestellt. Für kritische oder personenbezogene Daten ist es nicht gedacht, solange man es nicht selbst geprüft hat (Betrieb, Zugriffsschutz, Sicherungen, Datenschutz). Die Datenbank ist nicht verschlüsselt: Wer die Datei oder eine Sicherung lesen kann, kann alle Daten lesen. Die Nutzung erfolgt auf eigene Verantwortung; für Gewährleistung und Haftung gelten die Abschnitte 7 und 8 der Apache License 2.0.
