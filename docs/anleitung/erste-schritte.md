# Erste Schritte mit Nordwind

[Übersicht der Anleitung](../anleitung.md)

Diese Seite führt in etwa 15 Minuten vom Programm zur ersten Landkarte. Als Beispiel dient die erfundene Firma Nordwind Maschinenbau GmbH, deren Daten dem Programm beiliegen. Beschrieben ist der übliche Betrieb mit einer Landschaft auf dem eigenen Rechner; mehrere getrennte Landschaften in einer Installation beschreibt [Mandantenbetrieb](mandantenbetrieb.md).

## Was Sie brauchen

- einen Rechner mit Windows, macOS oder Linux und einen aktuellen Browser,
- das Archiv von OpenEAM für diesen Rechner (nächster Abschnitt).

Installiert wird nichts, und Administratorrechte sind nicht nötig. Das Programm ist so gestartet nur auf dem eigenen Rechner erreichbar (Adresse `127.0.0.1`), die Daten bleiben dort, und es baut keine Verbindungen nach außen auf.

## Programm herunterladen

Auf der Seite [Releases](https://github.com/sandbox-works/openeam/releases) das Archiv für den eigenen Rechner herunterladen:

| Rechner | Archiv endet auf | Programm im Archiv |
|---|---|---|
| Windows | `windows-amd64.zip` | `openeam-windows-amd64.exe` |
| Mac mit Apple-Chip | `darwin-arm64.zip` | `openeam-darwin-arm64` |
| Mac mit Intel-Prozessor | `darwin-amd64.zip` | `openeam-darwin-amd64` |
| Linux | `linux-amd64.tar.gz` | `openeam-linux-amd64` |
| Linux mit ARM-Prozessor | `linux-arm64.tar.gz` | `openeam-linux-arm64` |

Welchen Prozessor ein Mac hat, steht im Apple-Menü unter „Über diesen Mac“.

Wer sicher sein will, dass das Archiv unverändert angekommen ist, lädt auch die Datei `SHA256SUMS` herunter und vergleicht die lange Zahl neben dem Namen des Archivs mit der Ausgabe dieses Befehls (`<Archiv>` durch den Dateinamen ersetzen):

- Windows (Eingabeaufforderung): `certutil -hashfile <Archiv> SHA256`
- macOS: `shasum -a 256 <Archiv>`
- Linux: `sha256sum <Archiv>`

Wer das Programm lieber selbst baut, findet die Befehle in der [README](../../README.md#bauen-und-testen).

## 1. Programm starten

Geprüft ist das Programm unter Windows 11 und unter Linux (x86-64). Auf dem Mac und unter Linux mit ARM hat es noch niemand gestartet.

### Windows

1. Das Archiv mit der rechten Maustaste anklicken, **Alle extrahieren** wählen und einen festen Ordner angeben, etwa unter „Dokumente“. Nicht aus dem geöffneten Archiv heraus starten.
2. Im entpackten Ordner `openeam-windows-amd64.exe` doppelt anklicken.
3. Erscheint „Der Computer wurde durch Windows geschützt“ (SmartScreen), auf **Weitere Informationen** und dann auf **Trotzdem ausführen** klicken. Die Meldung kommt nur beim ersten Mal, weil das Programm nicht signiert ist.

Die Windows-Firewall fragt normalerweise nicht nach, weil OpenEAM so gestartet nur auf dem eigenen Rechner (`127.0.0.1`) erreichbar ist. Fragt sie doch, die Anfrage ablehnen: OpenEAM braucht keinen Zugriff von außen.

Auf Rechnern, die eine Firma verwaltet, kann „Trotzdem ausführen“ fehlen; dann hilft nur die eigene IT.

### macOS

Diese Schritte folgen den Angaben von Apple; wir haben sie nicht selbst ausprobiert.

1. Das Archiv mit einem Doppelklick entpacken und den Ordner an einen festen Platz legen, etwa unter „Dokumente“.
2. Das Programm doppelt anklicken. macOS (Gatekeeper) blockiert es beim ersten Mal, weil es nicht signiert ist. Die Meldung schließen, das Programm nicht in den Papierkorb legen.
3. **Systemeinstellungen** öffnen, **Datenschutz und Sicherheit** wählen, nach unten scrollen und neben dem Hinweis auf das Programm **Dennoch öffnen** klicken, dann bestätigen. macOS merkt sich die Ausnahme; das Programm öffnet sich in einem Terminalfenster.

### Linux

1. Das Archiv im Dateimanager entpacken oder im Terminal mit `tar -xzf <Archiv>`.
2. Im entpackten Ordner ein Terminal öffnen und `./openeam-linux-amd64` eingeben (mit ARM-Prozessor `./openeam-linux-arm64`).

### Danach auf jedem System

1. Oben im Fenster des Programms steht:

   ```
   OpenEAM … läuft.

     Im Browser öffnen:  http://127.0.0.1:8080
     Einrichtungscode:   4821-7730 (für das erste Konto)
     Ihre Daten:         …
     Beenden:            dieses Fenster schließen oder Strg+C drücken

   Es folgen technische Meldungen.
   ```

   Den Code braucht man gleich. Er ist bei jedem Start ein anderer und fehlt, sobald es ein Konto gibt. Die technischen Meldungen darunter kann man übergehen.
2. Im Browser `http://127.0.0.1:8080` öffnen. Das Fenster des Programms bleibt offen, solange man arbeitet.

Das Programm legt neben der Programmdatei den Ordner `data` mit der Datenbank `openeam.db` an. Jede Änderung wird sofort gespeichert. Zum Beenden das Fenster des Programms schließen oder darin Strg+C drücken (auch auf dem Mac die Taste Control).

## 2. Ersten Verwalter einrichten

Der Browser zeigt die Seite **Ersten Verwalter einrichten**.

1. Den **Einrichtungscode** aus dem Fenster des Programms eintragen.
2. Einen Benutzernamen wählen, etwa `max`, und einen Anzeigenamen, etwa „Max Muster“.
3. Ein Passwort mit mindestens 12 Zeichen zweimal eingeben; ein Satz aus mehreren Wörtern ist gut.
4. **Einrichten und anmelden** klicken.

Oben rechts steht jetzt „Max Muster (Administrator)“. Die Landkarte ist noch leer und meldet „Noch keine Daten“.

## 3. Beispieldaten einlesen

1. Oben auf **Import** klicken.
2. Unter „1. Datei wählen“ die Datei `nordwind-beispieldaten.xlsx` auswählen. Sie liegt im entpackten Archiv im Ordner `nordwind`, im Repository im Ordner `testdata`. Darunter steht „nordwind-beispieldaten.xlsx: 10 Blätter“.
3. Es erscheint der Kasten **Alle Blätter auf einmal übernehmen**. „Name der Quelle“ und die Priorität 50 so lassen.
4. **Vorschau für alle** klicken. Die Vorschau meldet 110 neue Zeilen: 41 Elemente und 69 Beziehungen.
5. **Alle übernehmen** klicken. Oben rechts steht jetzt „41 Elemente, 69 Beziehungen“.

Wer die Oberfläche auf Englisch eingestellt hat, nimmt besser die englische Fassung `nordwind-beispieldaten.en.xlsx` aus demselben Ordner. Mehr zum Import, auch zu den Zusatzdateien mit Organisationseinheiten, Treibern und Stakeholdern, steht unter [Daten pflegen und importieren](daten-pflegen-und-importieren.md).

## 4. Die Landkarte ansehen

1. Oben auf **Landkarte** klicken. Untereinander stehen die fünf Schichten: Strategie mit den Zielen, Fähigkeiten, Anwendungen, IT-Systeme und Hardware.
2. Mit der Maus über die Kachel **ProFab ERP** fahren (bei den Anwendungen unter „Auftragsabwicklung“). Die verbundenen Kacheln werden hervorgehoben, die Beziehungen erscheinen als Linien.
3. Auf ProFab ERP klicken. Rechts öffnet sich das Seitenfenster mit den Beziehungen und den wichtigsten Angaben. Unter dem Namen zeigt der Bereich **Handlungsbedarf** ein ⚠ zum Herstellersupport.

Was die Schichten bedeuten, steht unter [Grundbegriffe](grundbegriffe.md); Filter, Farben und Zeichen der Landkarte unter [Landkarte und Roadmap](landkarte-und-roadmap.md).

## 5. Ein Element ändern

1. Im Seitenfenster von ProFab ERP den Bereich **Weitere Angaben und Herkunft** öffnen (ein Klick auf die Überschrift).
2. Neben **Version** (8.2) auf den Stift ✎ klicken, 9.0 eintragen und **Speichern** klicken.
3. Jetzt gilt 9.0. Darunter steht „≠ 8.2 laut Import „nordwind-beispieldaten.xlsx“ (Priorität 50)“: Der Wert aus der Datei bleibt sichtbar, der von Hand eingetragene geht vor.

Wie Werte aus mehreren Quellen zusammenkommen, steht unter [Daten pflegen und importieren](daten-pflegen-und-importieren.md).

## 6. Ein Vorhaben ansehen

1. Oben auf **Roadmap** klicken. Die Vorhaben stehen als Balken auf einer Zeitachse, darüber „4 von 5 Vorhaben“ (abgeschlossene sind anfangs ausgeblendet).
2. Das Vorhaben **Einführung neues ERP** läuft vom 01.01.2027 bis 31.12.2027. Unter dem Namen steht, was es betrifft, unter anderem „löst ab: ProFab ERP“.
3. Unter dem Namen auf **Zielbild zum Ende** klicken. Die Landkarte zeigt die Landschaft zum 31.12.2027: ProFab ERP ist dort nicht mehr dabei.

## 7. Das Portfolio ansehen

1. Oben auf **Portfolio** klicken und unter „Ansicht“ wieder „Ist-Stand heute“ wählen; das Zielbild aus dem vorigen Schritt gilt auch hier.
2. Die Matrix ordnet die neun Anwendungen nach Fachlichem Wert und Technischer Qualität in vier Felder: migrieren, investieren, eliminieren und tolerieren. Die vier Felder folgen dem verbreiteten TIME-Modell (Tolerate, Invest, Migrate, Eliminate).
3. Im Feld „eliminieren“ auf **TravelEasy Reisekosten** klicken. Im Seitenfenster stehen unter **Portfolio** die beiden Bewertungen, die Entscheidung mit Begründung und der Vorschlag des Programms. Das ⚠ auf der Kachel heißt hier: Noch kein Vorhaben setzt die Entscheidung um.

Das ganze Beispiel steht unter [Portfolio](landkarte-und-roadmap.md#portfolio).

## Schreibweise von Datumsfeldern

In welcher Form ein Datumsfeld zum Ausfüllen erscheint (31.12.2027, 31/12/2027 oder 12/31/2027), bestimmt der Browser nach seiner Sprache oder nach der Region des Betriebssystems, nicht OpenEAM und nicht die Sprache der Oberfläche. Gespeichert wird immer dieselbe eindeutige Form JJJJ-MM-TT, etwa 2027-12-31; am Wert ändert die Anzeige nichts. Umstellen lässt sie sich hier:

- **Firefox:** in den Einstellungen unter „Allgemein“ bei Sprache und Erscheinungsbild. Dort legt man die Sprache fest und ob Firefox Datum und Zahlen nach den Einstellungen des Betriebssystems schreibt.
- **Chrome und Edge:** unter Windows in den Einstellungen des Browsers unter „Sprachen“ die Sprache wählen, in der der Browser angezeigt wird, und ihn neu starten; auf dem Mac und unter Linux gilt die Sprache des Betriebssystems. Für Edge ist das nicht eigens geprüft.
- **Safari:** in den Systemeinstellungen von macOS unter „Allgemein“, „Sprache & Region“.

## Wie es weitergeht

- [Grundbegriffe](grundbegriffe.md): Schichten, Elemente, Beziehungen, Vorhaben, mit einem kleinen Glossar.
- [Landkarte und Roadmap](landkarte-und-roadmap.md): Landkarte, Zielbild, Roadmap, Lückenanalyse, Portfolio und Abhängigkeiten.
- [Daten pflegen und importieren](daten-pflegen-und-importieren.md): eigene Daten mit einer Importvorlage, Pflege von Hand.
- [Betrieb](betrieb.md): Startoptionen, Betrieb im Netz und im Container, Konten, Sicherung.
- [Fehlersuche](fehlersuche.md): häufige Probleme und was noch nicht geht.
