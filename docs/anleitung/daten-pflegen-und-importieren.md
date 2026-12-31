# Daten pflegen und importieren

[Übersicht der Anleitung](../anleitung.md)

## Daten importieren

### Beispieldaten einlesen: alle Blätter auf einmal

Die Beispieldatei `testdata/nordwind-beispieldaten.xlsx` enthält zehn Blätter: Hinweise, Strategie, Fähigkeiten, Anwendungssysteme, IT-Systeme, Hardware, Standorte, Datenobjekte, Vorhaben und Beziehungen. Der Ordner `testdata` gehört zum Repository; im heruntergeladenen Archiv liegen dieselben Dateien im Ordner `nordwind`.

1. Oben auf **Import** klicken.
2. Unter „1. Datei wählen“ die Datei `nordwind-beispieldaten.xlsx` auswählen. Darunter steht „nordwind-beispieldaten.xlsx: 10 Blätter“.
3. Weil die Datei mehrere Blätter hat, erscheint der Kasten **Alle Blätter auf einmal übernehmen**. Er listet jedes Blatt mit Zeilenzahl und schlägt vor, was die Zeilen beschreiben. Der Vorschlag kommt aus dem Blattnamen. Das Blatt „Hinweise“ ist auf „(nicht übernehmen)“ gestellt und ohne Häkchen. Bei Bedarf lässt sich jede Zeile ändern oder abwählen.
4. „Name der Quelle“ ist mit dem Dateinamen vorbelegt, die Priorität mit 50. Beides kann so bleiben.
5. **Vorschau für alle** klicken. Je Blatt erscheint, wie viele Zeilen neu sind, sich ändern oder unverändert bleiben und ob es Fehler oder Widersprüche gibt. Bei Nordwind: 110 neu, also 41 Elemente und 69 Beziehungen. Wer als Architekt einliest, sieht beim Blatt „Anwendungssysteme“ zusätzlich den Hinweis, dass die Portfolio-Entscheidung in 9 Zeilen nicht übernommen wird; sie setzt nur ein Administrator.
6. **Alle übernehmen** klicken. Der Knopf ist erst nach der Vorschau aktiv. Oben rechts steht jetzt „41 Elemente, 69 Beziehungen“. Der Knopf heißt danach „Bereits übernommen“ und bleibt gesperrt, damit nichts doppelt angestoßen wird; mit einer neuen Vorschau wird er wieder frei. Beim Einzelimport gilt dasselbe für **Übernehmen**.

**Organisationseinheiten dazu:** Die Datei `testdata/nordwind-fachbereiche.xlsx` (Blatt „Organisationseinheiten“) ergänzt Nordwind um sechs Organisationseinheiten (Geschäftsführung, Vertrieb mit dem Innendienst als Untereinheit, Produktion, Finanzen, IT) und 12 Beziehungen. Sie wird genauso eingelesen, **nach** der Hauptdatei, weil ihre Beziehungen auf deren Fähigkeiten und Anwendungen zeigen. Wer sie zuerst einliest, bekommt im Blatt „Beziehungen“ elf Fehler „… ist unbekannt“ und darüber den gelben Kasten mit dem Hinweis, zuerst die Elemente einzulesen (siehe „[Häufige Probleme](fehlersuche.md#häufige-probleme)“). Nach der Hauptdatei meldet die Vorschau 18 neu, danach steht oben rechts „47 Elemente, 81 Beziehungen“.

**Treiber und Stakeholder dazu:** Die Datei `testdata/nordwind-stakeholder.xlsx` (Blätter „Strategie“, „Stakeholder“ und „Beziehungen“) ergänzt Nordwind um zwei Treiber, vier Stakeholder und 7 Beziehungen, darunter sechs Anliegen (siehe „[Treiber und Ziele](landkarte-und-roadmap.md#treiber-und-ziele)“ und „[Stakeholder und Anliegen](landkarte-und-roadmap.md#stakeholder-und-anliegen)“). Die Reihenfolge der drei Dateien ist fest: erst `nordwind-beispieldaten.xlsx`, dann `nordwind-fachbereiche.xlsx`, zuletzt `nordwind-stakeholder.xlsx`, weil zwei Anliegen von Organisationseinheiten kommen. Wer sie vor den Organisationseinheiten einliest, bekommt im Blatt „Beziehungen“ zwei Fehler „Element "FB-001" ist unbekannt …“ und „… "FB-002" …“; die übrigen Zeilen werden übernommen. In der richtigen Reihenfolge meldet die Vorschau 13 neu, danach steht oben rechts „53 Elemente, 88 Beziehungen“.

**Englische Fassung:** `testdata/nordwind-beispieldaten.en.xlsx`, `testdata/nordwind-fachbereiche.en.xlsx` und `testdata/nordwind-stakeholder.en.xlsx` enthalten dieselbe Firma mit englischen Blatt-, Spalten- und Namen, etwa „Sales“ statt „Vertrieb“. Die Kennungen der Ziele, Fähigkeiten, Vorhaben und Organisationseinheiten beginnen dort mit G-, C-, IN- und BU- statt mit S-, F-, V- und FB-; alle anderen sind gleich, ebenso alle Zahlen. Die passende Monitoring-Liste heißt `quelle-monitoring.en.csv`. Beide Fassungen lassen sich in jeder Sprache der Oberfläche einlesen. Nicht beide in dieselbe Datenbank einlesen: Die Kennungen A-001 und so weiter gibt es in beiden, die Namen würden sich dann widersprechen.

Die Reihenfolge erledigt das Programm: erst die Elemente, zuletzt die Beziehungen. Verhindert ein Fehler in einem Blatt den Lauf, wird gar nichts übernommen. Einzelne fehlerhafte Zeilen werden dagegen nur übersprungen und in der Vorschau genannt.

**Alles oder nichts.** Soll eine Datei nur ganz oder gar nicht übernommen werden, vor der Vorschau das Kästchen **Alles oder nichts** anhaken. Es gibt dieses Kästchen im Kasten „Alle Blätter auf einmal übernehmen“ und unter „2. Festlegen, was die Zeilen sind“; es ist zu Beginn aus. Meldet die Vorschau dann auch nur eine fehlerhafte Zeile, bleibt der Knopf zum Übernehmen gesperrt, und darunter steht in Rot „„Alles oder nichts“ ist eingeschaltet: 3 Zeilen mit Fehlern …“ (bei einer Zeile „1 Zeile mit Fehlern“). Dann die Fehler in der Datei beheben und die Datei neu wählen, oder das Kästchen ausschalten, um die fehlerfreien Zeilen zu übernehmen. Wird nichts übernommen, entsteht auch kein Eintrag im Importprotokoll.

### Eine einzelne Datei oder ein einzelnes Blatt einlesen

Nordwind hat eine zweite Liste aus der Systemüberwachung: `testdata/quelle-monitoring.csv`. Sie enthält für neun Systeme die aktuelle Version bzw. das Betriebssystem, und die Angaben sind genauer als die Excel-Liste. So liest man sie ein:

1. Auf der Seite „Import“ die Datei `quelle-monitoring.csv` wählen.
2. Unter „2. Festlegen, was die Zeilen sind“ steht schon „Vorhandene Elemente aktualisieren (nach Kennung)“, denn die Kennungen gibt es bereits. „Spalte mit der Kennung“ ist „Kennung“.
3. „Name der Quelle“ auf `monitoring` ändern und die **Priorität auf 80** setzen.
4. Unter „Spalten zuordnen“ hat das Programm jede Spalte einem Feld zugeordnet. Bei Bedarf ändern.
5. **Vorschau** klicken. Ergebnis: 2 geändert, 7 unverändert, 2 Konflikte. ProFab ERP hat laut Monitoring Version 8.3 statt 8.2, APP01 läuft unter Windows Server 2019 statt 2016.
6. Unter „3. Vorschau und Übernahme“ auf **Übernehmen** klicken. Ändert man nach der Vorschau noch die Zuordnung, die Quelle oder die Priorität, ist der Knopf wieder gesperrt, bis man die Vorschau neu erzeugt.

Die Spaltenzuordnung wird gemerkt und beim nächsten Import einer Datei mit denselben Überschriften wieder angeboten. Liest man dieselbe Datei noch einmal ein, entstehen keine doppelten Elemente: Die Vorschau zeigt dann 9 unverändert.

Bei einer Excel-Datei mit mehreren Blättern geht der Einzelimport genauso: oben unter „Blatt“ das gewünschte Blatt wählen, dann weiter mit Schritt 2.

Jeder Import erscheint im **Importprotokoll** unten auf der Seite, mit Zeitpunkt, Art („Import“ für eine Datei, „Lieferung“ für eine Sammellieferung über die Schnittstelle), wer importiert hat (Spalte „Von“), Datei, Blatt, Quelle und Zahlen.

### Eigene Daten mit einer Importvorlage erfassen

Für die eigenen Daten gibt es fertige Excel-Vorlagen. Auf der Seite **Import** ganz oben stehen im Kasten **Importvorlagen** zwei Knöpfe (nur für Konten, die importieren dürfen):

- **Vorlage „Einfach“ (nur Anwendungen):** ein Blatt „Anwendungssysteme“ mit Kennung, Name, Verantwortlich, Lebenszyklusstatus, Herstellersupport bis und Kritikalität, dazu vier freiwillige Spalten für das Portfolio (siehe „[Anwendungen für das Portfolio bewerten](#anwendungen-für-das-portfolio-bewerten)“). Gut für den Anfang: Damit lassen sich Landkarte und Support-Warnungen schon nutzen.
- **Vorlage „Bestand“ (alle Schichten mit Beziehungen):** je ein Blatt für Strategie, Fähigkeiten, Anwendungssysteme, IT-Systeme, Hardware, Standorte, Datenobjekte, Organisationseinheiten und Stakeholder und ein Blatt „Beziehungen“. Das Blatt „Anwendungssysteme“ hat dieselben vier freiwilligen Spalten für das Portfolio: Fachlicher Wert, Technische Qualität, Portfolio-Entscheidung und Begründung der Bewertung. Das Blatt „Organisationseinheiten“ hat Name, Beschreibung, Kürzel, Lebenszyklusstatus, Zustand, Gültig von, Gültig bis und Verantwortlich (die Leitung). Das Blatt „Stakeholder“ hat Name, Beschreibung, Stakeholder-Art (intern oder extern), Lebenszyklusstatus, Zustand und Verantwortlich. Vorhaben sind nicht dabei.

Die Vorlage kommt in der Sprache der Oberfläche: bei Deutsch `importvorlage-einfach.xlsx` und `importvorlage-standard.xlsx`, bei Englisch `import-template-simple.xlsx` und `import-template-inventory.xlsx`, mit englischen Blättern, Spalten, Listen, Hinweisen und Beispielen. Beim Import ist es gleich, in welcher Sprache die Datei ist.

So sind die Vorlagen aufgebaut:

- Die erste Zeile enthält die Spaltenüberschriften; sie bleibt beim Blättern stehen. Diese Überschriften nicht ändern, dann ordnet das Programm die Spalten beim Import ohne Handarbeit zu.
- **Auswahllisten:** Felder mit festen Werten (etwa Lebenszyklusstatus oder Kritikalität, im Blatt „Beziehungen“ der Beziehungstyp) bieten in Excel eine Liste an. Die Listen stehen im Blatt „Listen“ und entsprechen genau den Werten, die das Programm kennt. Bei Reifegrad (1 bis 5), Fachlicher Wert und Technische Qualität (1 bis 4) und Hierarchieebene (ab 1) prüft Excel die Zahl.
- **Beispielzeilen:** In jedem Blatt mit Elementen stehen zwei oder drei grau hinterlegte Beispielzeilen, ihre Kennungen enthalten „BSP“ (etwa A-BSP-1), in der englischen Vorlage „SAMPLE“ mit den englischen Kürzeln (etwa A-SAMPLE-1, BU-SAMPLE-1 für eine Organisationseinheit). Im Blatt „Beziehungen“ der Vorlage „Bestand“ sind es 21; zusammen ergeben die Beispiele eine kleine Landkarte, in der alles zusammenhängt (vom Ziel über Fähigkeit, Anwendung und IT-System bis zum Standort). Ein Beispiel-Treiber trägt zum ersten Beispielziel bei. Dazu gehören drei Beispiele für Organisationseinheiten: Der Vertrieb führt die Auftragsabwicklung aus, das Personal die Personalverwaltung, der Innendienst ist Teil des Vertriebs und nutzt die Zeiterfassung direkt. Übernimmt man die Beispiele zum Ausprobieren, steht bei der Zeiterfassung „Genutzt von“ mit allen drei Einheiten. Zwei Beispiel-Stakeholder haben ein Anliegen: die Kunden (extern) an der Kundenzufriedenheit, der Betriebsrat (intern) an den IT-Kosten; dazu hat der Vertrieb selbst ein Anliegen an der Kundenzufriedenheit. Datumswerte stehen als echtes Excel-Datum (TT.MM.JJJJ, in der englischen Vorlage TT/MM/JJJJ) und Zahlen als Zahl in den Zellen, so wie man sie selbst eintragen sollte. In der Spalte „Hinweis“ steht „Beispielzeile – vor dem Import löschen“. Die Spalte „Hinweis“ selbst wird nicht importiert.
- **Hinweise:** Das Blatt „Hinweise“ erklärt Pflichtspalten, Datumsformat, erlaubte Werte und Beziehungstypen, in der Vorlage „Bestand“ auch „führt aus“ (Organisationseinheit → Fähigkeit), „nutzt“ (Organisationseinheit → Anwendung), „hat Anliegen“ (Stakeholder oder Organisationseinheit → Ziel oder Treiber), in der Zeile „Treiber“, wie ein Treiber zu einem Ziel beiträgt, und in der Zeile „Stakeholder“, wofür Stakeholder da sind.

Ablauf mit der Vorlage „Bestand“:

1. Vorlage herunterladen und in Excel öffnen.
2. Die Beispielzeilen löschen und die eigenen Zeilen eintragen. Jede Zeile braucht eine eindeutige Kennung. Im Blatt „Beziehungen“ beziehen sich „Von (Kennung)“ und „Nach (Kennung)“ auf diese Kennungen.
3. Leere Blätter dürfen stehen bleiben; beim Import haben sie kein Häkchen.
4. Auf der Seite „Import“ die Datei wählen und wie bei den Beispieldaten **Alle Blätter auf einmal übernehmen** nutzen. Die Blätter „Hinweise“ und „Listen“ stehen dabei auf „(nicht übernehmen)“.
5. Unter „Name der Quelle“ einen eigenen Namen eintragen, etwa `bestand-2026`, und die Priorität festlegen. „manuell“ ist als Name nicht erlaubt; dieser Name gehört den Eingaben im Seitenfenster.

Die Vorlage „Einfach“ hat nur ein Blatt mit Daten; sie wird wie eine einzelne Datei eingelesen (siehe „[Eine einzelne Datei oder ein einzelnes Blatt einlesen](#eine-einzelne-datei-oder-ein-einzelnes-blatt-einlesen)“). Dasselbe gilt für die Vorlage „Bestand“, wenn nur ein Blatt Zeilen hat: Dann erscheint der Kasten „Alle Blätter auf einmal übernehmen“ nicht, und unter „Blatt“ ist dieses Blatt schon gewählt. Auch über die Schnittstelle lässt sich eine Vorlage ohne vorherigen Import in der Oberfläche einlesen, weil das Programm die Spalten der Vorlagen kennt.

Stehen beim Import noch Beispielzeilen in der Datei, warnt die Vorschau: „… Zeilen sind Beispielzeilen aus einer Importvorlage (Kennung mit „BSP“ …)“. Beim Import aller Blätter auf einmal kommt dazu ein einziger Hinweis für die ganze Datei, etwa „14 Beispielzeilen in 7 Blättern aus einer Importvorlage, Kennung mit „BSP“: Strategie: S-BSP-1, S-BSP-2; …“. Die Übernahme ist trotzdem möglich, es entstünden dann aber Beispielelemente. Besser: die Zeilen in der Datei löschen und die Datei neu wählen.

### Wie die Excel- oder CSV-Datei aufgebaut sein muss

- **Dateiarten:** Excel (`.xlsx`) und CSV. Bei CSV erkennt das Programm Semikolon, Komma oder Tabulator als Trennzeichen.
- **Erste Zeile:** die Spaltenüberschriften. Heißen sie wie die Felder im Programm (zum Beispiel „Name“, „Version“, „Herstellersupport bis“), werden sie automatisch zugeordnet. Groß- und Kleinschreibung spielt dabei keine Rolle. Erkannt werden die Namen jeder Sprache, gleich welche Sprache die Oberfläche hat (etwa „Betriebssystem und Version“ und „Operating system and version“), außerdem die englischen Schlüssel der Schnittstelle (etwa `os_and_version`) und für die Kennung „ID“ oder „Schlüssel“.
- **Kennung:** Jede Zeile braucht eine eindeutige Kennung, in der Beispieldatei in der Spalte „Kennung“.
- **Ein Blatt je Elementart:** Heißt das Blatt wie die Schicht („Anwendungssysteme“, „IT-Systeme“ …, auf Englisch etwa „Applications“) oder „Organisationseinheiten“ (auch „Fachbereiche“ oder „Abteilungen“), wird die Art automatisch erkannt. „Organisation“ allein wird nicht erkannt, weil das Wort für etwas anderes reserviert ist. Ein solches Blatt steht im Kasten „Alle Blätter auf einmal übernehmen“ auf „(nicht übernehmen)“, darunter ein Hinweis, und die Vorschau meldet im gelben Kasten, dass es nicht übernommen wird. Wählt man es einzeln unter „Blatt“, steht der Hinweis gelb über der Vorschau der Zeilen. Abhilfe: das Blatt „Organisationseinheiten“, „Fachbereiche“ oder „Abteilungen“ nennen oder unter „Jede Zeile beschreibt“ von Hand „Organisationseinheiten“ wählen. Sonst wählt man sie von Hand.
- **Beziehungen** stehen in einem eigenen Blatt, dessen Name „Beziehung“ enthält. Es braucht die Spalten „Beziehungstyp“, „Von (Kennung)“ und „Nach (Kennung)“. Weitere Spalten sind möglich: bei Datenaustausch „Richtung“, „Protokoll“, „Austauschformat“, „Art und Takt“, „Ausgetauschte Datenobjekte“, bei Vorhaben „Wirkung“, außerdem „Beschreibung“.
- **Datum:** als Excel-Datum oder als Text im Format `TT.MM.JJJJ`, `TT/MM/JJJJ` (wie im britischen Englisch, Tag zuerst) oder `JJJJ-MM-TT`.
- **Auswahlfelder** (zum Beispiel Lebenszyklusstatus: In Planung, Aktiv, Auslaufend, Außer Betrieb) nehmen nur die erlaubten Werte an. Groß- und Kleinschreibung, Leerzeichen am Anfang oder Ende und doppelte Leerzeichen im Wert spielen keine Rolle: „aktiv“, „ AKTIV “ oder „in  planung“ werden als „Aktiv“ bzw. „In Planung“ gespeichert. Das gilt auch für den Beziehungstyp („LÄUFT AUF“ wird „läuft auf“). Die englischen Namen („Active“, „runs on“) und die Schlüssel der Schnittstelle, etwa `active` oder `runs_on`, nimmt der Import ebenfalls an. Andere Schreibweisen, etwa „kritisch“ statt „geschäftskritisch“, lehnt das Programm ab; die Vorschau nennt dann die erlaubten Werte.
- **Zahlen:** Reifegrad muss zwischen 1 und 5 liegen, Fachlicher Wert und Technische Qualität zwischen 1 und 4, Hierarchieebene mindestens 1 sein.
- **Größe:** Eine Datei darf beim Hochladen höchstens 32 MB groß sein (über die Schnittstelle 10 MB) und höchstens 2 000 000 Zellen haben, etwa 80 000 Zeilen mit 25 Spalten. Wie in Excel gibt es höchstens 1 048 576 Zeilen je Blatt und 16 384 Spalten. Größere Bestände auf mehrere Dateien verteilen. Eine hochgeladene Datei hält das Programm 30 Minuten für Vorschau und Übernahme bereit, je Konto die beiden zuletzt hochgeladenen.

Wer keine Vorlage nimmt, findet in der Beispieldatei alle Felder, die das Programm kennt.

### Daten als Excel-Datei ausführen

Wer die Landschaft weitergeben, außerhalb des Programms auswerten oder in eine andere Installation übernehmen will, klickt auf der Seite **Import** in der Karte „Daten ausführen“ auf **Als Excel-Datei herunterladen**. Das dürfen alle Rollen; bei Lesern und Pflegern heißt die Seite **Quellen**. Der Browser speichert eine Datei wie `openeam-ausfuhr-2026-12-05.xlsx`, und neben dem Knopf steht „Ausfuhr heruntergeladen: …“. Die Datei ist in der Sprache der Oberfläche.

- **Inhalt:** je Elementart ein Blatt, auch wenn es leer ist, mit der Spalte „Kennung“ und allen Feldern; das Blatt „Beziehungen“ mit „Beziehungstyp“, „Von (Kennung)“, „Nach (Kennung)“ und den Angaben zur Beziehung; dazu das Blatt „Hinweise“ mit Zeitpunkt und Zahlen, bei Nordwind „… mit 41 Elementen und 69 Beziehungen.“. Jedes Feld enthält seinen gültigen Wert, also bei mehreren Quellen den der Quelle mit der höchsten Priorität (siehe „[Mehrere Quellen und Widersprüche](#mehrere-quellen-und-widersprüche)“). Auswahlwerte stehen so da, wie die Oberfläche sie zeigt, Daten als Excel-Datum.
- **Nicht enthalten:** woher ein Wert stammt (Quellen, Prioritäten, Zeitpunkte), Konten (auch „Pflegende Konten“), abgeleitete Angaben wie Betriebsart und Schutzbedarf (das Programm rechnet sie beim Einlesen neu), Planstände und das Protokoll.
- **Wieder einlesen:** Die Datei lässt sich ohne Handarbeit wieder einlesen, wie die Beispieldaten mit „Alle Blätter auf einmal übernehmen“ (siehe „[Beispieldaten einlesen: alle Blätter auf einmal](#beispieldaten-einlesen-alle-blätter-auf-einmal)“), auch in einer Oberfläche der anderen Sprache. Alle Werte kommen dann aus der einen Quelle, die man beim Einlesen angibt. Das Blatt „Hinweise“ wird übersprungen.
- **Grenzen:** Es gelten dieselben Grenzen wie beim Import (siehe „[Wie die Excel- oder CSV-Datei aufgebaut sein muss](#wie-die-excel--oder-csv-datei-aufgebaut-sein-muss)“), damit jede Ausfuhr wieder einlesbar ist. Ein größerer Bestand wird abgelehnt: „Die Daten sind zu umfangreich für eine Ausfuhr, die sich wieder einlesen lässt …“.

Im Mandantenbetrieb enthält die Datei nur den gewählten Mandanten (siehe „[Mandantenbetrieb](mandantenbetrieb.md#mehrere-mandanten-in-einer-installation-mandantenbetrieb)“).

## Daten von Hand pflegen

Alles, was man in der Oberfläche einträgt, gehört zur Quelle **„manuell“**, Priorität 90.

### Feld ändern

1. Im Seitenfenster neben dem Feld auf den Stift ✎ klicken.
2. Den Wert eingeben. Datumsfelder haben eine Datumsauswahl, Auswahlfelder eine Liste.
3. Mit Enter oder **Speichern** sichern, mit Esc oder **Abbrechen** verwerfen. Bei Beginn, Ende und Status eines Vorhabens zeigt „Speichern“ zuerst die Folgen (siehe „[Folgen vor dem Speichern](landkarte-und-roadmap.md#folgen-vor-dem-speichern)“).

Gespeichert wird je Feld. In der Herkunft des Felds steht danach, wer ihn eingegeben hat, etwa „manuell eingegeben von Arno Architekt, Priorität 90 · 07.11.2026“. Speichert jemand denselben Wert noch einmal, bleiben Name und Datum der ersten Eingabe stehen. Für Administratoren steht jede Änderung mit altem und neuem Wert zusätzlich im Protokoll (siehe „[Protokoll (nur Administrator)](betrieb.md#protokoll-nur-administrator)“).

**Beispiel:** Bei ProFab ERP die Version auf 9.0 setzen. Danach gilt 9.0, und darunter stehen „≠ 8.3 laut Import „monitoring““ und „≠ 8.2 laut Import „nordwind-beispieldaten.xlsx““.

Ungültige Eingaben werden am Feld abgelehnt und nicht gespeichert, zum Beispiel „Der Name darf nicht leer sein.“ oder „Reifegrad: 7 liegt nicht zwischen 1 und 5“.

Leere Felder stehen eingeklappt unter „Leere Felder“ und lassen sich dort genauso füllen.

### Handwert verwerfen und Felder leeren

- **Manuellen Wert verwerfen** in der Herkunft des Felds (unter „Weitere Angaben und Herkunft“) entfernt die Handeingabe. Danach gilt wieder der Wert der Quelle mit der höchsten Priorität, bei ProFab ERP wieder 8.3.
- Leert man ein Feld, für das ein Import einen Wert liefert, speichert das Programm „(bewusst leer)“ als Handwert. Der Importwert bleibt als Abweichung sichtbar. Liefert keine andere Quelle einen Wert, wird das Feld einfach entfernt.

### Anwendungen für das Portfolio bewerten

Jede Anwendung hat vier freiwillige Felder. Sie stehen im Seitenfenster im Bereich **Portfolio**, auch solange sie leer sind.

- **Fachlicher Wert**, 1 bis 4: Wie gut und wie wichtig unterstützt die Anwendung das Geschäft? 1 kaum, 2 wenig, 3 deutlich, 4 unverzichtbar.
- **Technische Qualität**, 1 bis 4: Wie zukunftsfähig und wartbar ist sie? 1 nicht mehr tragbar, 2 mit deutlichen Mängeln, 3 solide, 4 sehr gut.
- **Portfolio-Entscheidung:** tolerieren (laufen lassen, nicht ausbauen), investieren (ausbauen), migrieren (auf eine neue Grundlage bringen) oder eliminieren (ablösen oder abschalten).
- **Begründung der Bewertung:** ein kurzer Satz zu den Werten und zur Entscheidung.

Eine Mitte gibt es mit Absicht nicht: 1 und 2 sind niedrig, 3 und 4 hoch.

**Wer darf was:** Werte und Begründung trägt ein, wer die Anwendung pflegen darf. Die Portfolio-Entscheidung setzt, ändert und verwirft nur ein Administrator; alle anderen sehen sie ohne Stift. Importiert ein Architekt eine Datei mit dieser Spalte, übernimmt das Programm die übrigen Spalten und lässt die Entscheidung aus. Die Vorschau nennt jede Zeile, deren Entscheidung vom gültigen Wert abweicht. Mit einem Zugangsschlüssel lässt sich die Entscheidung lesen, aber nicht liefern.

**Was das Programm dazu sagt:** Unter den Feldern steht, was es aus den Daten berechnet. Eingetragen wird davon nichts von selbst.

- **Vorschlag:** Wert und Qualität hoch ergibt „investieren“, nur der Wert hoch „migrieren“, nur die Qualität hoch „tolerieren“, beides niedrig „eliminieren“. Fehlt eine der beiden Zahlen, nennt das Programm das fehlende Feld.
- **Lücken und Hinweise:** Eine Lücke steht mit Schweregrad da, dieselbe wie in der [Lückenanalyse](landkarte-und-roadmap.md#lückenanalyse) (Arten 16 bis 20), etwa „Eliminieren ohne Vorhaben“. Solange keine Anwendung bewertet ist und im Zielbild gibt es keine Lücken, nur Hinweise (⚠). Gemeldet wird außerdem: Die Entscheidung weicht vom Vorschlag ab und hat keine Begründung, oder eine hohe Technische Qualität passt nicht zum abgelaufenen Support oder zum auslaufenden Lebenszyklus. Mit einer Begründung verschwindet der Hinweis zur Abweichung; dann steht dort „Weicht vom Vorschlag ab, begründet.“
- **Umgesetzt durch:** die Vorhaben, die die Entscheidung umsetzen, mit Wirkung und Ende, bei „migrieren“ auch Nachfolger. Ein Klick auf die Kennung öffnet das Vorhaben. „eliminieren“ braucht ein Vorhaben mit der Wirkung „außer Betrieb“ oder „löst ab“, „migrieren“ eines mit „löst ab“ oder einen Nachfolger, „investieren“ ein laufendes oder geplantes mit „ändert“; „tolerieren“ braucht nichts. Ein Vorhaben ohne Ende oder mit dem Status „zurückgestellt“ zählt nicht.
- **Vorhaben anlegen** (nur Architekt und Administrator, wenn noch nichts geplant ist): öffnet das Formular für ein neues Vorhaben; „betrifft“ und die passende Wirkung sind vorbelegt, die Wirkung lässt sich ändern. Beginn und Ende gleich mit angeben.
- **Anhaltspunkte:** was die Daten zu beiden Bewertungen sagen, etwa Kritikalität, unterstützte Fähigkeiten, Lebenszyklus und Support-Ende.

**Beispiel:** In den Nordwind-Beispieldaten hat ProFab ERP den Fachlichen Wert 4 und die Technische Qualität 2. Der Vorschlag ist „migrieren“, so ist auch entschieden, und darunter steht „Umgesetzt durch V-001 (löst ab, 31.12.2027)“. Zum Ausprobieren bei SalesPilot CRM die Technische Qualität von 4 auf 2 ändern: Der Vorschlag springt von „investieren“ auf „migrieren“, und dort steht „Weicht vom Vorschlag ab, begründet.“ **Manuellen Wert verwerfen** holt den Wert aus der Datei zurück. Alle neun Anwendungen erklärt „[Beispiel: das Portfolio von Nordwind](landkarte-und-roadmap.md#beispiel-das-portfolio-von-nordwind)“.

### Neues Element anlegen

1. Auf der Landkarte links oben **+ Neues Element** klicken.
2. Elementtyp wählen. Auch ein Vorhaben legt man so an (Elementtyp „Vorhaben“, oder auf der Seite Roadmap **+ Vorhaben**). Das Programm schlägt eine freie Kennung vor, bei Anwendungen bei Nordwind „A-010“. Sie lässt sich ändern.
3. Name eingeben und **Anlegen** klicken.

Für Organisationseinheiten schlägt es „FB-001“ vor (bei Nordwind mit Organisationseinheiten „FB-007“). Gibt es von einer Elementart noch kein Element, nimmt der Vorschlag das Kürzel der Sprache: in der englischen Oberfläche etwa G-001 für ein Ziel, C-001 für eine Fähigkeit, IN-001 für ein Vorhaben und BU-001 für eine Organisationseinheit. Sobald es Elemente gibt, nimmt er deren Kürzel. Ist die Kennung schon vergeben, kommt die Meldung „Die Kennung A-001 ist schon vergeben (Anwendungssysteme).“ Nach dem Anlegen öffnet sich das Seitenfenster des neuen Elements; dort ergänzt man weitere Felder und Beziehungen. Die Kennung ist danach fest, damit spätere Importe das Element wiedererkennen.

**Beispiel: neue Organisationseinheit „Qualität“, die die Prozessverbesserung ausführt.**

1. **+ Neues Element**, Elementtyp „Organisationseinheiten“, Name „Qualität“, **Anlegen**.
2. Im Seitenfenster von „Qualität“ **+ Beziehung hinzufügen**. Die Suche bietet nur Elemente an, zu denen eine Organisationseinheit eine Beziehung haben kann: Fähigkeiten, Anwendungen, Organisationseinheiten und Vorhaben.
3. „Prozess“ eingeben und „Prozessverbesserung“ wählen. Darunter steht nur eine Möglichkeit, schon gewählt: „Qualität führt aus Prozessverbesserung“. **Hinzufügen**.
4. Das Seitenfenster von Prozessverbesserung zeigt jetzt „Genutzt von: Qualität (führt aus)“, und „Qualität“ steht in der Auswahl „Organisationseinheit“.

Soll „Qualität“ eine Untereinheit sein, im dritten Schritt die übergeordnete Einheit suchen und „Qualität ist Teil von …“ wählen.

### Beziehung anlegen und löschen

1. Im Seitenfenster **+ Beziehung hinzufügen** klicken.
2. **Mit welchem Element?** Namen oder Kennung eintippen, Groß- und Kleinschreibung egal. Die Treffer stehen nach Elementart gruppiert, höchstens 50; gibt es mehr, steht darunter „… und 12 weitere, bitte genauer suchen.“ Ohne Eingabe zeigt die Liste die Elementarten mit ihrer Anzahl; ein Klick darauf zeigt nur diese Art, ebenso die Auswahl „Elementtyp“ darüber. Angeboten werden nur Elemente, zu denen eine Beziehung möglich ist. Kommt dafür nur eine Elementart in Frage, etwa bei „+ dient“ nur Ziele, fehlt die Auswahl „Elementtyp“, und die Elemente stehen ohne Eingabe gleich da. Pfeiltasten und Enter wählen, Escape leert die Suche. **Anderes Element** führt zurück zur Suche.
3. **Wie hängen sie zusammen?** Angeboten werden nur die Arten, die zwischen genau diesen beiden Elementen erlaubt sind, jede mit der Art als fette Titelzeile und darunter als Satz mit beiden Namen, das Element des Seitenfensters vorn. Darunter steht, was der Satz bedeutet, und ob er für „Auswirkung zeigen“ zählt, etwa „Fällt FS01 Dateiserver aus, ist ProFab ERP mit betroffen.“ oder „Zählt nicht für „Auswirkung zeigen“.“ Bei „betrifft“ steht stattdessen, dass die Beziehung im Zielbild wirkt: Je nach „Wirkung“ kommt das Element neu hinzu, ändert sich, wird abgelöst oder geht außer Betrieb. Gibt es genau eine eigene Art, ist sie schon gewählt; „Allgemeine Abhängigkeit“ steht immer darunter. Gibt es mehrere, ist nichts gewählt, und **Hinzufügen** meldet über der ersten Art in Warnfarbe „Bitte eine der Arten auswählen.“; die Liste der Arten bekommt dann einen farbigen Rahmen. „tauscht Daten aus mit“ steht nur einmal da; welche Richtung die Daten nehmen, steht im Feld „Richtung“. Zwischen einem Vorhaben und einem Ziel steht „dient“ vor „betrifft“, zwischen zwei Vorhaben „betrifft“ zuletzt.
4. Bei „tauscht Daten aus mit“ lassen sich Richtung, Protokoll, Austauschformat, Art und Takt sowie die ausgetauschten Datenobjekte erfassen, bei „betrifft“ die Wirkung, bei allen eine Beschreibung.
5. **Hinzufügen** klicken.

**Beispiel Nordwind:** Im Seitenfenster von ProFab ERP **+ Beziehung hinzufügen**, „FS01“ eintippen, Enter. Gewählt ist schon „läuft auf“ mit dem Satz „ProFab ERP läuft auf FS01 Dateiserver“, darunter „Fällt FS01 Dateiserver aus, ist ProFab ERP mit betroffen.“ Es folgen „Allgemeine Abhängigkeit“ mit „ProFab ERP hängt ab von FS01 Dateiserver“ und „ProFab ERP wird benötigt von FS01 Dateiserver“. **Hinzufügen** speichert die Beziehung.

Das **×** vor einer Beziehung löscht sie nach einer Rückfrage.

### Element löschen

Ganz unten im Seitenfenster den Bereich „Leere Felder und Löschen“ aufklappen und **Element löschen** klicken. Die Rückfrage nennt die Zahl der Beziehungen, die mit verschwinden, bei APP01 sind es 6. Das lässt sich nicht rückgängig machen.

### Pflegende Konten und die Rolle Pfleger

Fachleute pflegen ihren Teil der Landschaft selbst, ohne alles ändern zu dürfen. Dafür gibt es die Rolle **Pfleger** und am Element die Zeile **Pflegende Konten**.

**Eintragen (Architekt oder Administrator):**

1. Der Administrator legt unter „Konten“ ein Konto mit der Rolle **Pfleger** an, bei Nordwind etwa `pia`, Anzeigename „Pia Pflege“.
2. Im Seitenfenster von ProFab ERP den Bereich **Pflege** aufklappen und neben **Pflegende Konten** auf den Stift ✎ klicken.
3. Es erscheint eine Liste aller Personen zum Ankreuzen. Bei Konten, deren Eintrag nichts bewirken würde, steht der Grund dabei, etwa „Lea Lesen (lea) – Leser, Eintrag wirkt nicht“.
4. Pia ankreuzen und **Speichern** klicken. In der Zeile steht danach „Pia Pflege“.

**Vererbung:** Ein Eintrag gilt auch für alle Unterelemente gleichen Typs über „ist Teil von“. Trägt man Pia bei der Fähigkeit Vertrieb ein, darf sie auch Angebotserstellung ändern; dort steht „Pia Pflege (über Vertrieb)“. Geerbte Einträge ändert man beim übergeordneten Element; im Stift-Dialog stehen sie unter „Geerbt, hier nicht änderbar“. Die Vererbung geht nur nach unten und nur innerhalb eines Typs: Wer Vertrieb (Fähigkeit) pflegt, pflegt nicht automatisch die Anwendungen, die Vertrieb unterstützen.

**Wann ein Eintrag wirkt:** nur bei einem aktiven Konto mit der Rolle Pfleger. Eine Leserin mit Eintrag darf trotzdem nichts ändern; Architekten und Administratoren dürfen ohnehin alles. Solche Einträge bleiben stehen und erscheinen grau mit „wirkt nicht: Rolle Leser“ oder „wirkt nicht: Konto gesperrt“. Bekommt die Person später die Rolle Pfleger, wirken sie sofort.

**Was ein Pfleger sieht und darf:**

- Alles ansehen wie ein Leser: Landkarte, Roadmap, Lücken, Abhängigkeiten, Quellen.
- An eigenen Elementen: Stifte an allen Feldern außer der Portfolio-Entscheidung, **Manuellen Wert verwerfen**, **+ Beziehung hinzufügen** und das × an Beziehungen, die bei einem eigenen Element beginnen. Seine Eingaben gehören wie alle Handeingaben zur Quelle „manuell“ und tragen seinen Namen.
- An fremden Elementen steht oben „Nur ansehen: Dieses Element ist Ihnen nicht zur Pflege zugeordnet. …“, ohne Stifte.
- **Beziehungen nur vom eigenen Element aus.** Der Dialog sagt das oben kurz und bietet nur Arten an, bei denen das eigene Element vorn steht, etwa „ProFab ERP läuft auf …“. Das andere Element darf ein fremdes sein. Eine Beziehung ist eine Aussage über ihr Von-Element: Dass ProFab ERP auf einem Server läuft, gehört zur Pflege von ProFab ERP, nicht zur Pflege des Servers. „betrifft“ und „dient“ (Vorhaben und Ziele) legt immer ein Architekt an.
- Nicht: Elemente anlegen oder löschen, importieren, Prioritäten ändern, „Pflegende Konten“ eintragen.
- Mit **Nur meine Elemente** auf Landkarte und Lücken sieht er schnell, was er pflegt und was daran offen ist (siehe „[Filter](landkarte-und-roadmap.md#filter)“).

Jede Änderung der Pflegenden steht im Protokoll als „Pflegende Konten geändert“, etwa „+ Pia Pflege“ oder „− Lea Lesen“.

### Priorität der Handeingaben

Auf der Seite „Import“ unter „Quellen und Prioritäten“ steht die Priorität von „manuell“ und lässt sich ändern (nur Administrator). Senkt man sie unter 80, gewinnt bei Nordwind wieder die Monitoring-Liste. Den Quellennamen „manuell“ kann man beim Import nicht verwenden; spätere Importe überschreiben Handeingaben also nie, ihr Wert erscheint als Abweichung.

## Mehrere Quellen und Widersprüche

Jede Quelle liefert je Feld höchstens einen Wert. Liefern mehrere Quellen verschiedene Werte, gilt:

1. Die Quelle mit der höchsten **Priorität** gewinnt.
2. Bei gleicher Priorität gewinnt die jüngere Lieferung.

Der unterlegene Wert geht nicht verloren. Er steht im Seitenfenster unter „Weitere Angaben und Herkunft“ in der Herkunft des Felds mit „≠ … laut …“, bei den wichtigsten Angaben steht am Wert nur das Zeichen ≠, oben unter „Handlungsbedarf“ steht das Feld mit „≠ Quellen widersprechen sich …“, die Kachel trägt das Zeichen ≠, und die Lückenanalyse führt ihn unter Art 5. Schon die Vorschau eines Imports zeigt Widersprüche in einer eigenen Tabelle „Konflikte zwischen Quellen“.

**Beispiel Nordwind:** Die Excel-Liste (Priorität 50) nennt für ProFab ERP Version 8.2, die Monitoring-Liste (Priorität 80) 8.3. Es gilt 8.3. Trägt man von Hand 9.0 ein (manuell, Priorität 90), gilt 9.0, und 8.3 und 8.2 bleiben sichtbar.

Die Prioritäten aller Quellen stehen auf der Seite „Import“ unter „Quellen und Prioritäten“. Die Priorität einer Importquelle legt man beim Import fest; ein späterer Import derselben Quelle kann sie ändern.
