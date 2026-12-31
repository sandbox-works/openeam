# Schnittstelle

[Übersicht der Anleitung](../anleitung.md)

## Dienstkonten und Zugangsschlüssel (nur Administrator)

Andere Programme sollen sich nicht mit dem Passwort einer Person anmelden. Bei Nordwind soll etwa das Monitoring jede Nacht die Versionen der Anwendungen liefern, und ein Dashboard der IT-Leitung soll die Lücken abfragen. Dafür gibt es **Zugangsschlüssel**. Im Reiter **Konten** stehen sie unter der Liste der Personen im Bereich **Dienstkonten und Zugangsschlüssel**.

Wie Programme damit lesen und liefern, steht weiter unten unter „Daten mit einem Schlüssel lesen“ und „Daten mit einem Schlüssel liefern“.

**Dienstkonto anlegen:** Ein Schlüssel gehört immer zu einem Dienstkonto, nie zu einer Person. So bricht der nächtliche Import nicht ab, wenn eine Person das Unternehmen verlässt. Name und Anzeigename eintragen, etwa `monitoring` und „Monitoring“, dann **Dienstkonto anlegen**. Für den Namen gelten dieselben Regeln wie bei Personen, und er darf nicht schon als Benutzername vergeben sein. Ein Dienstkonto hat kein Passwort und kann sich auf der Anmeldeseite nicht anmelden; dort wirkt es wie ein unbekannter Name. In der Liste der Personen darüber erscheint es nicht.

**Zugangsschlüssel anlegen:**

1. Dienstkonto wählen und eine Bezeichnung eintragen, etwa „Monitoring nachts“.
2. Rolle wählen:
   - **nur lesen**, zum Beispiel für das Dashboard;
   - **lesen und liefern**, zum Beispiel für das Monitoring. Dann erscheinen zusätzlich **Quelle** und **Elementtypen**. Das Programm darf nur unter dieser Quelle schreiben, etwa „Monitoring“. Ist die Quelle neu, fragt die Seite nach ihrer **Priorität**, für das Monitoring etwa 80 (über Excel mit 50, unter den Handeingaben mit 90). Bei einer vorhandenen Quelle bleibt deren Priorität. Kreuzt man Elementtypen an, etwa nur „Anwendungssysteme“, darf der Schlüssel nur diese schreiben. Unter „manuell“ schreibt nie ein Programm; das lehnt die Seite ab.
3. **Gültig bis** wählen. Vorgeschlagen ist ein Jahr, höchstens geht es zwei Jahre. Einen Schlüssel ohne Ablauf gibt es nicht.
4. **Schlüssel anlegen** klicken.

Der Schlüssel erscheint **nur dieses eine Mal** im grün umrandeten Kasten, mit Knopf **Kopieren**. Er beginnt mit `eak_`, darauf folgen ein Kennzeichen aus 12 Zeichen, ein Unterstrich und ein langer geheimer Teil. Bitte direkt im Programm eintragen, das ihn benutzen soll, und nicht per E-Mail verschicken. Das Werkzeug speichert nur einen Prüfwert, aus dem sich der Schlüssel nicht zurückgewinnen lässt. Nach dem Neuladen der Seite ist er nicht mehr zu sehen.

**Liste der Dienstkonten:** Name, Anzeigename, Status und Zahl der gültigen Schlüssel. **Sperren** macht nach einer Rückfrage alle Schlüssel des Dienstkontos sofort ungültig, **Entsperren** macht das rückgängig. Sofort heißt: auch eine Lieferung, die in diesem Augenblick noch läuft, wird nicht mehr gespeichert; das liefernde Programm bekommt die Antwort 401. Wie Personen werden Dienstkonten nie gelöscht.

**Liste der Schlüssel:**

- Die Liste zeigt Bezeichnung, Kennzeichen (etwa `eak_RACJNDR7TUGH`), Dienstkonto mit Name und Anzeigename (etwa „monitoring (Monitoring)“, wie im Auswahlfeld beim Anlegen) und was der Schlüssel darf, etwa „lesen und liefern, Quelle „Monitoring“, nur IT-Systeme, Hardware“. Dazu kommen Ablaufdatum, Zustand und „Zuletzt benutzt“ mit Zeitpunkt und Adresse; bis zur ersten Benutzung steht dort „noch nie“.
- Das Kennzeichen ist nicht geheim. Es nennt den Schlüssel im Protokoll.
- Mögliche Zustände: „gültig“, „läuft bald ab“ (orange markiert), „abgelaufen“, „gesperrt“ und „Dienstkonto gesperrt“. Hat die Quelle eines Lieferschlüssels keine Priorität, steht zusätzlich „Quelle ohne Priorität“ dabei.
- **Ablaufdatum ändern:** im Datumsfeld ein neues Datum wählen, höchstens zwei Jahre ab heute. Der Schlüssel selbst bleibt gleich; das Programm, das ihn benutzt, merkt nichts davon.
- **Sperren:** nach einer Rückfrage wirkt die Sperre sofort und lässt sich nicht aufheben. Wie beim Dienstkonto wird auch eine gerade laufende Lieferung mit diesem Schlüssel nicht mehr gespeichert (401); dasselbe gilt, wenn der Schlüssel während einer Lieferung abläuft. Ist ein Schlüssel verloren oder in falsche Hände geraten, einen neuen anlegen, im Programm eintragen und den alten sperren.

**Hinweis vor dem Ablauf:** Läuft ein Schlüssel in den nächsten 30 Tagen ab, erscheint oben im Bereich ein Hinweis mit orangem Rand, etwa „„Dashboard“ (Dienstkonto Dashboard IT-Leitung) gilt bis 27.11.2026“. Zusätzlich steht einmal je Schlüssel „Zugangsschlüssel läuft bald ab“ im Protokoll. Das prüft das Programm beim Start, danach einmal täglich und gleich beim Anlegen oder Verlängern.

## Daten mit einem Schlüssel lesen

Ein Programm, etwa ein Dashboard der IT-Leitung, liest die Landkarte über Adressen, die mit `/api/v1/` beginnen. Den Schlüssel schickt es bei jeder Anfrage im Kopf `Authorization: Bearer …` mit, nie in der Adresse. Ausprobieren lässt sich das mit `curl` in einer Eingabeaufforderung (unter Windows `curl.exe`). Den Schlüssel vorher in eine Variable legen, damit er nicht in jeder Zeile steht. Ihr Name darf nicht mit `EA_` beginnen: Solche Variablen liest das Programm selbst, und eine unbekannte bricht seinen Start ab, wenn es im selben Fenster gestartet wird.

```
export OPENEAM_SCHLUESSEL='eak_…'          # Windows PowerShell: $env:OPENEAM_SCHLUESSEL = 'eak_…'
curl -s -H "Authorization: Bearer $OPENEAM_SCHLUESSEL" http://127.0.0.1:8080/api/v1/whoami
```

Die Antwort nennt Dienstkonto, Rolle und Ablauf des Schlüssels, etwa `"role":"read"`, `"expires":"2027-11-07"` und `"daysLeft":365`.

Was sich lesen lässt:

- `/api/v1/elements`: alle Elemente nach Kennung sortiert, mit den gültigen Werten, den Feldern, in denen Quellen sich widersprechen, und den abgeleiteten Angaben `criticality` (Kritikalität, bei IT-Systemen und Hardware), `action_needed` (Handlungsbedarf: Support abgelaufen oder endet innerhalb des Vorlaufs, kein Nachfolger; Vorlauf Standard 12 Monate, mit `lead=18` zum Beispiel 18), `operating_mode` (Betriebsart, bei Anwendungen und IT-Systemen), `protection_need` (Schutzbedarf, bei Anwendungen), `location` (Standort) und `used_by` (Genutzt von: bei Fähigkeiten, Anwendungen, IT-Systemen und Hardware: die Kennungen der Organisationseinheiten, die das Element heute nutzen, mit Grund, etwa „Vertrieb (über Innendienst)“), jeweils mit Begründung wie im Seitenfenster. Filter: `type=it_system`, `lifecycle=active`, `state=current`, `q=erp` (Name oder Kennung enthält), `source=Monitoring`, `usedBy=FB-002` (was diese Organisationseinheit nutzt, auch über ihre Untereinheiten) und `changedSince=2026-11-01`. Je Antwort kommen höchstens 100 Elemente (mit `limit=` bis 1000); steht am Ende ein Wert `next`, holt `after=<dieser Wert>` die nächste Seite.
- `/api/v1/elements/A-001`: ein Element, mit `?detail=origin` zusätzlich alle Werte jeder Quelle mit Priorität, Zeitpunkt und Person.
- `/api/v1/relations`: Beziehungen, Filter `type`, `from`, `to` und `element`.
- `/api/v1/sources` (Quellen mit Priorität), `/api/v1/initiatives` (Vorhaben mit betroffenen Elementen, Wirkung und Zielen, Filter `status=planned`) und `/api/v1/imports` (Importprotokoll).
- `/api/v1/picture`: der Ist-Stand, mit `?mode=target&date=2027-12-31` das Zielbild zum Stichtag, wie auf der Landkarte.
- `/api/v1/gaps`: die Lückenanalyse wie im Reiter „Lücken“, mit `date`, `lead` und den Filtern `severity=high,medium` und `kind=support`. Bei den Arten `eliminate_without_initiative` und `migrate_without_successor` nennt `effect` die Wirkung, mit der ein neues Vorhaben die Lücke schließt.
- `/api/v1/compare?to=2028-01-01`: der Planvergleich wie in der Ansicht „Änderungen bis Stichtag“: was zwischen dem Zielbild heute (mit `from=` ein anderer Tag) und dem Zielbild am Tag `to` entfällt, neu ist oder sich ändert, jeweils mit dem Vorhaben, dazu geschlossene und neue Lücken und solche mit anderem Schweregrad (`before`, `after`) und bei neuen Lücken der Grund (`cause`). `to` ist Pflicht, `lead` wie bei den Lücken.
- `/api/v1/plans`: die Planstände mit Kennung (`id`), Name, Stichtag (`date`), Beschreibung, wann angelegt und zuletzt geändert und von wem (Anzeigename), nach Stichtag sortiert. Den Stichtag kann ein Programm direkt als `date` bei `/api/v1/picture?mode=target` oder als `from`/`to` bei `/api/v1/compare` einsetzen. Ändern lassen sich Planstände über die Schnittstelle nicht.
- `/api/v1/portfolio`: das Portfolio der Anwendungen. Je Anwendung stehen dort Fachlicher Wert (`businessValue`), Technische Qualität (`technicalQuality`), die eingetragene Entscheidung (`decision`) und der Vorschlag des Programms (`suggestion`): Wert und Qualität hoch (3 oder 4) ergibt investieren, nur der Wert hoch migrieren, nur die Qualität hoch tolerieren, beides niedrig eliminieren. Fehlt eine der beiden Zahlen, gibt es keinen Vorschlag; gespeichert wird er nie. `facts` nennt Anhaltspunkte aus den Daten, etwa Kritikalität, unterstützte Fähigkeiten und Support-Ende. `hints` nennt eine Entscheidung, die ohne Begründung vom Vorschlag abweicht, und eine hohe Technische Qualität, die nicht zum Support oder Lebenszyklus passt. `implementation` nennt die Vorhaben und Nachfolger, die die Entscheidung umsetzen; `open` ist `true`, wenn noch nichts geplant ist, und `effect` nennt dann die Wirkung, die ein Vorhaben dafür braucht. `gaps` nennt die Lücken der Anwendung zum Portfolio, dieselben wie in `/api/v1/gaps`; im Zielbild und ohne jede Bewertung ist die Liste leer. Anwendungen „Außer Betrieb“ fehlen. Mit `mode=target&date=2027-12-31` gilt das Zielbild an diesem Tag, mit den Bewertungen von heute; `lead` ist der Vorlauf für das Support-Ende in Monaten (Vorgabe 12). In der Oberfläche steht dasselbe auf der Seite „Portfolio“ und im Seitenfenster einer Anwendung. Den Vorschlag allein liefert auch `/api/v1/elements` unter `derived.portfolio_suggestion`.
- `/api/v1/graph?key=A-001&dir=down`: die Abhängigkeiten eines Elements wie im Reiter „Abhängigkeiten“.
- `/api/v1/model`: Elementtypen mit ihren Feldern und erlaubten Werten sowie die Beziehungstypen.

Listen stehen in den Antworten immer da, notfalls leer (`[]`), damit ein Programm nicht prüfen muss, ob es sie gibt. Mit `?detail=origin` steht bei jedem Wert zusätzlich der Weg: `import` (aus einer Datei), `delivery` (über die Schnittstelle) oder `manual` (in der Oberfläche eingegeben). Angemeldete Personen können diese Adressen im Browser ebenfalls aufrufen, aber nur lesen. Jeder Schlüssel darf etwa 600 Anfragen je Minute stellen. Eine Beschreibung für Entwickler steht unter `/api/v1/openapi.json` (siehe „Beschreibung für Entwickler“ weiter unten).

## Daten mit einem Schlüssel liefern

Mit einem Schlüssel der Rolle „lesen und liefern“ schreibt ein Programm Werte, immer unter der Quelle des Schlüssels, etwa „Monitoring“. Es gelten dieselben Regeln wie beim Excel-Import: Werte werden geprüft und vereinheitlicht (ein Datum wie `31.12.2029` wird zu `2029-12-31`), und es gilt der Wert der Quelle mit der höchsten Priorität. Ein Handwert (Priorität 90) bleibt also gültig, auch wenn das Monitoring (80) etwas anderes meldet; die Abweichung ist im Seitenfenster und in der Lückenanalyse zu sehen. Im Seitenfenster steht bei gelieferten Werten „Lieferung“ statt „Import“ und das Dienstkonto, etwa „Lieferung „Monitoring“ von monitoring (Dienstkonto)“.

Beispiel Nordwind: Das Monitoring meldet für den Dateiserver FS01 eine neue Version.

```
curl -s -X PUT -H "Authorization: Bearer $OPENEAM_SCHLUESSEL" -H "Content-Type: application/json" \
  -d '{"type":"it_system","attrs":{"os_and_version":"Windows Server 2025"}}' \
  http://127.0.0.1:8080/api/v1/elements/I-004
```

Die Antwort nennt `"status":"changed"`, die Änderung und, falls andere Quellen etwas anderes sagen, die Abweichung. Was ein Programm tun kann:

- **Werte setzen oder ein Element anlegen:** wie im Beispiel (`PUT /api/v1/elements/<Kennung>`). Gibt es die Kennung noch nicht, legt das Programm das Element an; dafür braucht es mindestens den Namen. Felder, die nicht genannt sind, bleiben, wie sie sind. Der Wert `null` zieht den Wert dieser Quelle an einem Feld zurück.
- **Nicht möglich ist die Portfolio-Entscheidung** (`portfolio_decision`): Sie setzt nur ein Administrator. Eine Lieferung mit diesem Feld wird abgelehnt (400, `field_not_deliverable`), auch mit `null`. Eine Datei wird eingelesen, nur ohne diese Spalte; die betroffenen Zeilen nennen das unter `notes`. Die übrigen Felder der Bewertung (`business_value`, `technical_quality`, `assessment_note`) lassen sich liefern.
- **Alle eigenen Werte an einem Element zurückziehen:** `DELETE /api/v1/elements/<Kennung>`. Das Element, die Werte anderer Quellen und eine Portfolio-Entscheidung bleiben. Ganz löschen kann ein Element nur eine Person in der Oberfläche.
- **Beziehungen setzen und löschen:** `PUT /api/v1/relations` mit Typ, Von und Nach, `DELETE /api/v1/relations?type=…&from=…&to=…`, etwa `type=runs_on&from=I-004&to=I-003`. Ganz löschen kann ein Programm nur Beziehungen, die seine Quelle angelegt hat und an denen keine andere Quelle Angaben hat. Bei allen anderen zieht es nur die eigenen Angaben zurück.
- **Sammellieferung:** viele Elemente und Beziehungen auf einmal (`POST /api/v1/elements/bulk`, höchstens 5000 Einträge). Wie beim Excel-Import werden fehlerhafte Einträge gemeldet und die übrigen übernommen. Mit `"atomic":true` wird bei einem einzigen Fehler gar nichts übernommen, mit `"preview":true` nur geprüft. Jede Sammellieferung steht im Importprotokoll mit der Art „Lieferung“, „Schnittstelle“ als Datei und „Sammellieferung“ als Inhalt. Einzelne Lieferungen stehen nur im Protokoll (Reiter Protokoll).

## Eine Datei über die Schnittstelle importieren

Ein Programm kann auch eine ganze Excel- oder CSV-Datei schicken, etwa den nächtlichen Export des Monitorings. Das Programm liest sie wie der Import in der Oberfläche, aber in einem Schritt und unter der Quelle des Lieferschlüssels; deren Priorität bleibt, wie sie ist. Voraussetzung ist, dass eine Person dieselbe Datei (gleiche Spalten, gleiches Ziel) **einmal in der Oberfläche importiert** hat. Dabei merkt sich das Programm, welche Spalte welches Feld ist. Ausnahme: Blätter einer Importvorlage (Abschnitt „[Eigene Daten mit einer Importvorlage erfassen](daten-pflegen-und-importieren.md#eigene-daten-mit-einer-importvorlage-erfassen)“) kennt das Programm schon, die Antwort nennt dann als Zuordnung `template`. Beispiel Nordwind, die Monitoring-Liste aktualisiert vorhandene Elemente:

```
curl -s -H "Authorization: Bearer $OPENEAM_SCHLUESSEL" \
  -F file=@quelle-monitoring.csv -F target=update -F preview=true \
  http://127.0.0.1:8080/api/v1/imports
```

Mit `preview=true` wird nur geprüft; ohne diese Zeile wird übernommen. Mit `-F atomic=true` gilt „alles oder nichts“: Hat eine Zeile einen Fehler, wird nichts übernommen und nichts protokolliert; die Antwort ist dann ein Fehler (400) mit der Liste der Zeilen. Die Antwort nennt je Blatt die Zahlen neu, geändert, unverändert und Fehler, die Abweichungen zu anderen Quellen und die Warnungen, die auch die Oberfläche zeigt. Weitere Felder:

- `sheet`: bei Excel-Dateien das Blatt, oder `all` für alle Blätter, deren Name zu einem Elementtyp oder zu „Beziehungen“ passt (wie „Mehrere Blätter auf einmal“ in der Oberfläche). Bei CSV-Dateien entfällt es.
- `target`: was die Zeilen sind, etwa `it_system` für IT-Systeme, `business_unit` für Organisationseinheiten, `update` für „Vorhandene Elemente aktualisieren“ oder `relations` für Beziehungen. Ohne Angabe schließt das Programm aus dem Blattnamen darauf, wie in der Oberfläche (ein Blatt „Abteilungen“ oder „Fachbereiche“ gilt also als Organisationseinheiten). Die Vorlage „Bestand“ samt Blatt „Organisationseinheiten“ geht ohne `mapping`. Die gelben Hinweise der Vorschau stehen in der Antwort unter `warnings`, auch der zur Reihenfolge der Beziehungen. Mit `sheet=all` nennt `warnings` ganz oben in der Antwort auch ein Blatt „Organisation“, das nicht übernommen wird.
- `mapping`: die Zuordnung selbst mitschicken, wenn es keine gespeicherte gibt, etwa `-F 'mapping={"keyColumn":"ID","columns":{"Hostname":"name"}}'` (links die Spalte der Datei, rechts der Schlüssel des Felds). Gespeichert wird sie dabei nicht.

Ein Dateiimport über die Schnittstelle ist ein Import: Im Importprotokoll steht die Art „Import“ mit dem Dateinamen und dem Dienstkonto in „Von“, im Seitenfenster „Import „Monitoring“ von monitoring (Dienstkonto)“. Die Datei selbst bewahrt das Programm nicht auf. Ist der Schlüssel auf bestimmte Elementtypen beschränkt, wird die ganze Datei abgelehnt, wenn auch nur eine Zeile ein anderes Element betrifft; die Antwort nennt diese Zeilen.

Schickt ein Programm dieselbe Lieferung zweimal, entsteht nichts doppelt: Der zweite Durchlauf meldet `"status":"unchanged"` mit einer leeren Liste `"changes":[]`, und Zeitpunkt und Konto der ersten Lieferung bleiben stehen. Ist der Schlüssel auf bestimmte Elementtypen beschränkt, etwa nur IT-Systeme und Hardware, lehnt das Programm alles andere ab, bei Beziehungen auch, wenn nur ein Ende einen anderen Typ hat. Ein Personalsystem, das Organisationseinheiten liefert und mit „führt aus“ und „nutzt“ verbindet, braucht deshalb einen Schlüssel für Organisationseinheiten, Fähigkeiten und Anwendungssysteme (oder ohne Beschränkung). Prioritäten ändern, Konten verwalten und Daten ganz löschen kann ein Programm nicht.

## Feste Namen (Schlüssel)

Die Schnittstelle spricht in festen englischen Namen (Schlüsseln), gleich welche Sprache die Oberfläche hat: etwa `it_system` für IT-Systeme, `criticality` für Kritikalität, `active` für Aktiv und `runs_on` für „läuft auf“. Die Oberfläche, die Importvorlagen und das Einlesen von Excel- und CSV-Dateien nutzen dagegen die Namen der gewählten Sprache.

Die vollständige Liste aller Typen, Felder, Auswahlwerte und Beziehungstypen liefert `/api/v1/model`. Lieferungen nehmen nur diese Schlüssel an: Ein Feld `"Kritikalität"` oder ein Wert `"Aktiv"` wird mit `invalid_value` abgelehnt. Bei Auswahlwerten nennt die Meldung die erlaubten Schlüssel; welche Felder ein Typ hat, steht unter `/api/v1/model`. Texte für Menschen in den Antworten, etwa Begründungen und Meldungen (`detail`), kommen in der Sprache, die das abrufende Programm im Kopf `Accept-Language` nennt (`de` oder `en`), sonst auf Deutsch; die festen Codes (`code`) bleiben in jeder Sprache gleich.

## Beschreibung für Entwickler und Beispiele für PowerShell

Die vollständige Beschreibung der Schnittstelle liefert das Programm selbst, im Format OpenAPI 3.1 (die Fassung steht dort im Feld `info.version`): alle Adressen mit Parametern, die Form jeder Antwort, die möglichen Fehler mit ihrem festen Code und das nötige Recht. Neue Felder und Werte können dazukommen: Ein Programm, das Lücken abruft, sollte Arten, die es nicht kennt, einfach übergehen. Die Beschreibung ist immer englisch, gleich welche Sprache eingestellt ist. Die Listen der Elementtypen, Felder und Beziehungstypen darin stammen aus dem Programm und sind deshalb immer aktuell. Abrufen mit einem Schlüssel (oder angemeldet im Browser):

```
curl -s -H "Authorization: Bearer $OPENEAM_SCHLUESSEL" -o openapi.json http://127.0.0.1:8080/api/v1/openapi.json
```

Die Datei `openapi.json` lässt sich in Werkzeuge laden, die OpenAPI 3.1 lesen, etwa Postman, oder als Grundlage für Programmcode nehmen. Eine eingebaute Seite zum Durchklicken gibt es nicht.

**PowerShell** (Windows PowerShell 5.1 und PowerShell 7). Schlüssel und Adresse einmal festlegen, dann lesen:

```
$env:OPENEAM_SCHLUESSEL = 'eak_…'
$kopf  = @{ Authorization = "Bearer $env:OPENEAM_SCHLUESSEL" }
$basis = 'http://127.0.0.1:8080/api/v1'

Invoke-RestMethod -Uri "$basis/whoami" -Headers $kopf

# alle IT-Systeme, Seite für Seite
$nach = ''
do {
    $seite = Invoke-RestMethod -Uri "$basis/elements?type=it_system&limit=500&after=$nach" -Headers $kopf
    $seite.items | ForEach-Object { '{0}  {1}' -f $_.key, $_.attrs.name }
    $nach = $seite.next
} while ($nach)
```

Liefern mit einem Lieferschlüssel. Den Körper als UTF-8 schicken, sonst kommen Umlaute in Windows PowerShell 5.1 falsch an:

```
$koerper = @{ type = 'it_system'; attrs = @{ os_and_version = 'Windows Server 2025' } } | ConvertTo-Json
Invoke-RestMethod -Method Put -Uri "$basis/elements/I-004" -Headers $kopf `
    -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($koerper))
```

Eine Datei importieren geht in PowerShell 7 mit `-Form`:

```
Invoke-RestMethod -Method Post -Uri "$basis/imports" -Headers $kopf `
    -Form @{ file = Get-Item 'quelle-monitoring.csv'; target = 'update'; preview = 'true' }
```

Windows PowerShell 5.1 kennt `-Form` nicht; dort `curl.exe` mit `-F` nehmen wie im Abschnitt „Eine Datei über die Schnittstelle importieren“. Lehnt das Programm eine Anfrage ab, bricht `Invoke-RestMethod` mit einem Fehler ab; die Antwort des Programms mit `code` und `detail` steht in PowerShell 7 in `$_.ErrorDetails.Message`.
