# Landkarte und Roadmap

[Übersicht der Anleitung](../anleitung.md)

## Die Landkarte

Die Seite **Landkarte** zeigt die fünf Schichten untereinander. Am linken Rand steht der Name der Schicht, für die Anwendungssysteme kurz „Anwendungen“ (der volle Name erscheint beim Überfahren mit der Maus). In jeder Schicht stehen die Elemente als Kacheln, in Gruppen:

- Ziele unter „Ziele“,
- Fähigkeiten unter ihrer übergeordneten Fähigkeit,
- Anwendungen unter der Fähigkeit, die sie unterstützen („Ohne Fähigkeit“, wenn es keine gibt), bei Nordwind etwa ProFab ERP unter „Auftragsabwicklung“,
- IT-Systeme und Hardware unter ihrem Standort („Ohne Standort“, wenn es keinen gibt).

### Bedienung

- **Überfahren mit der Maus:** Die verbundenen Kacheln werden hervorgehoben, die übrigen blassen ab, und die Beziehungen erscheinen als Linien. Durchgezogen ist eine Beziehung zwischen Schichten, gestrichelt ein Datenaustausch, gepunktet „löst ab“ oder „hängt ab von“. Das Häkchen „Beziehungslinien“ schaltet die Linien ab.
- **Klick auf eine Kachel** öffnet rechts das Seitenfenster. Esc oder das × schließen es.
- **Zurücksetzen** stellt alle Filter auf den Anfang.

### Filter

- **Ansicht:** „Ist-Stand heute“ zeigt Elemente im Zustand „Ist“, die heute gültig sind. Gültig heißt: Der Tag liegt zwischen „Gültig von“ und „Gültig bis“, soweit diese Felder gefüllt sind. Vorhaben spielen dabei keine Rolle; der Ist-Stand zeigt, was in den Daten steht. „Zielbild zum Stichtag“ zeigt die Landschaft, wie sie zu einem wählbaren Stichtag aussehen soll, auch mit geplanten Elementen und mit der Wirkung der Vorhaben (siehe „Zielbild zum Stichtag“ weiter unten). „Änderungen bis Stichtag“ zeigt, was sich zwischen dem Zielbild heute und dem Zielbild zum Stichtag ändert (siehe „Änderungen bis Stichtag“ weiter unten).
- **Verantwortlich:** zeigt nur Elemente einer verantwortlichen Stelle, zum Beispiel „IT-Leitung“.
- **Nur meine Elemente** (nur für Pfleger, mit der Zahl der eigenen Elemente): zeigt nur die Elemente, die man pflegt, auch die geerbten. Eigene Elemente ohne Kachel, etwa Organisationseinheiten, stehen dann über der Landkarte als Verweise, zum Beispiel „Weitere eigene Elemente ohne Kachel: Vertrieb (Organisationseinheiten), Innendienst (Organisationseinheiten)“. Derselbe Filter steht auf den Seiten „Lücken“ und „Portfolio“; alle sind gekoppelt.
- **Organisationseinheit** (erscheint, sobald es Organisationseinheiten gibt): zeigt nur, was eine Organisationseinheit nutzt, siehe „Organisationseinheiten auf der Landkarte“ weiter unten.
- **Lebenszyklus:** zeigt nur Elemente mit den angehakten Status. Ist nichts angehakt, erscheinen alle.
- **Vorhaben zeigen:** hebt die Elemente hervor, die ein Vorhaben betrifft, mit einem Zeichen für die Wirkung: ＋ neu, ↻ ändert, ⊖ löst ab, ✕ außer Betrieb. Bei „Einführung neues ERP“ trägt ProFab ERP das ⊖, FinBook, ShopWerk und APP01 tragen das ↻.
- **Vorlauf Support (Monate):** wie weit im Voraus ein auslaufender Support gemeldet wird, Standard 12 Monate. Derselbe Wert gilt in der Lückenanalyse; ⚠, gestrichelter Rand und die Farbe „Support-Ende“ kommen aus derselben Rechnung wie die Lückenanalyse und zeigen deshalb immer dieselben Elemente. Beispiel Nordwind: Der ShopWerk Webshop hat Support bis 30.06.2028. Solange das weiter weg liegt als der Vorlauf, ist er unauffällig. Mit einem längeren Vorlauf (in der Beispielfirma etwa 24 Monate) wird er in der Farbe „Support-Ende“ orange und bekommt ein ⚠ mit dem Hinweis „Herstellersupport endet am 30.06.2028 (innerhalb von 24 Monaten), kein Nachfolger“. Gibt es einen Nachfolger, der erst nach dem Support-Ende kommt, nennt der Hinweis ihn und seinen Termin.

### Farben und Zeichen

Der farbige Streifen links an jeder Kachel richtet sich nach „Farbe nach“: Lebenszyklusstatus, Kritikalität, Reifegrad (bei Fähigkeiten), Support-Ende, Organisationseinheiten (siehe „Organisationseinheiten auf der Landkarte“) oder Portfolio-Entscheidung. Die Legende über der Karte erklärt die Farben.

**Farbe nach „Portfolio-Entscheidung“:** Jede der vier Entscheidungen hat ihre Farbe, dieselbe wie auf der Seite [Portfolio](#portfolio). Ist der Streifen schraffiert, gibt es nur den Vorschlag des Programms und noch keine Entscheidung. Grau sind Anwendungen ohne beides und alle anderen Elemente. Der Tooltip nennt Entscheidung oder Vorschlag.

- **⚠** Der Support endet innerhalb des Vorlaufs oder ist schon abgelaufen, und es gibt keinen rechtzeitigen Nachfolger. Als Nachfolger zählt nur ein Element, das mit der Beziehung „löst ab“ auf das alte zeigt, und nur, wenn es zum Support-Ende schon gilt: Sein „Gültig von“ oder, wenn das fehlt, das Ende des Vorhabens, das es mit der Wirkung „neu“ bringt, liegt am oder vor dem Support-Ende. Kommt der Nachfolger später, bleibt das ⚠, und der Hinweis nennt ihn mit Datum. Ein Nachfolger ganz ohne Termin zählt nur, wenn es ihn schon gibt (Zustand „Ist“ und Lebenszyklus nicht „In Planung“). Ist er nur geplant und hat keinen Termin, bleibt das ⚠ mit dem Hinweis „Nachfolger … ist geplant, aber ohne Termin“. Ein Vorhaben mit der Wirkung „löst ab“ reicht dafür nicht: ProFab ERP trägt das ⚠, obwohl „Einführung neues ERP“ es ablösen soll, denn das neue ERP gibt es noch nicht als Element.
- **≠** Zwei Quellen nennen für ein Feld verschiedene Werte (siehe [Mehrere Quellen und Widersprüche](daten-pflegen-und-importieren.md#mehrere-quellen-und-widersprüche)).
- **↻ auf grünem Grund** (nur im Zielbild): Ein Vorhaben mit der Wirkung „ändert“ ist bis zum Stichtag abgeschlossen. Der Tooltip nennt das Vorhaben. Nicht zu verwechseln mit dem blauen ↻ von „Vorhaben zeigen“, das nur sagt, dass ein Vorhaben das Element ändern wird.
- **Gestrichelter Rand:** Das Element hat keine einzige Beziehung, oder eine Fähigkeit wird von keiner Anwendung unterstützt.
- Elemente mit Lebenszyklus „Außer Betrieb“ bekommen kein ⚠ und keinen gestrichelten Rand.

### Seitenfenster

Das Seitenfenster ist in Bereiche gegliedert. Oben stehen immer der Name, die Elementart und die Kennung. Wer das Element nicht ändern darf, liest darunter „Nur ansehen.“; ein Pfleger liest an seinen eigenen Elementen „Sie pflegen dieses Element.“

Im Zielbild und in der Ansicht „Änderungen bis Stichtag“ folgt ein Hinweis zur Ansicht: bei einem Element, das es zum Stichtag nicht gibt, der Grund, etwa „Nicht im Zielbild zum 01.01.2028: entfällt durch „Einführung neues ERP“ (V-001, löst ab), Ende 31.12.2027“; bei einer abgeschlossenen Änderung das Vorhaben dazu.

Danach die Bereiche, in dieser Reihenfolge:

- **Handlungsbedarf** (immer offen, fehlt, wenn nichts zu tun ist): zum Beispiel „⚠ Herstellersupport endet am 31.12.2026 (innerhalb von 12 Monaten), kein Nachfolger“, „Lücke: Keine einzige Beziehung“, „Wird abgelöst durch …“, bei Vorhaben die Lücken der Planung. Widersprechen sich Quellen, steht hier „≠ Quellen widersprechen sich bei 1 Feld: Version“; ein Klick auf den Feldnamen klappt den Bereich mit dem Feld auf und springt hin. Der Wortlaut ist derselbe wie in der Lückenanalyse.
  Das ⚠ gilt immer für heute, auch im Zielbild. Dort steht deshalb „Heute:“ davor, und entfällt das Element durch ein Vorhaben, steht das Vorhaben mit seinem Ende dahinter. Beispiel Nordwind, Zielbild zum 01.12.2026, ProFab ERP: „Heute: ⚠ Herstellersupport endet am 31.12.2026 (innerhalb von 12 Monaten), kein Nachfolger · entfällt mit V-001 am 31.12.2027“. Der Handlungsbedarf bleibt so sichtbar, bis das Vorhaben wirklich fertig ist. Dasselbe gilt für Lücken: Im Zielbild steht „Heute: Lücke: …“, etwa bei Prozessverbesserung „Heute: Lücke: Wird von keiner Anwendung unterstützt“. Der Tooltip der Kachel zeigt dieselben Texte.
- **Beziehungen (14):** nach Art gruppiert. Ein Klick auf einen Namen öffnet dessen Seitenfenster. Im Zielbild steht hinter Elementen, die es zum Stichtag nicht mehr gibt, „nicht im Zielbild“. Rechts neben der Überschrift steht **+ Beziehung hinzufügen** (nur, wer das Element ändern darf): Das Formular öffnet direkt unter der Überschrift, erst das andere Element suchen, dann wählen, wie beide zusammenhängen (siehe [Daten von Hand pflegen](daten-pflegen-und-importieren.md#daten-von-hand-pflegen)).
- **Wichtigste Angaben:** je Elementart drei bis fünf Felder, bei Anwendungen etwa Fachlicher Zweck, Kritikalität, Lebenszyklusstatus, Verantwortlich und Herstellersupport bis; ein leeres steht mit „–“ und Stift da. Bei IT-Systemen und Hardware steht die berechnete Kritikalität gleich darunter. Hier steht nur der Wert, ohne Herkunft. Widersprechen sich Quellen bei einem dieser Felder, steht neben dem Wert das Zeichen **≠**; ein Klick darauf springt zur Herkunft des Felds.
- **Portfolio** (nur bei Anwendungen): Fachlicher Wert, Technische Qualität, Portfolio-Entscheidung und Begründung, darunter der Vorschlag des Programms, Lücken und Hinweise, Anhaltspunkte und die umsetzenden Vorhaben (siehe [Anwendungen für das Portfolio bewerten](daten-pflegen-und-importieren.md#anwendungen-für-das-portfolio-bewerten)).
- **Weitere Angaben und Herkunft:** die übrigen gefüllten Felder mit ihrer Herkunft, die berechneten Angaben mit ihrem Grund (Betriebsart, Schutzbedarf, Genutzt von) und zuletzt unter **Herkunft der wichtigsten Angaben** die Herkunft der Felder aus „Wichtigste Angaben“. Die Herkunft nennt Quelle, wer den Wert eingegeben oder importiert hat, Priorität und Datum, etwa „Import „monitoring“ von Max Muster, Priorität 80 · 07.11.2026“. Hat ein anderes Programm den Wert über die Schnittstelle geliefert, steht dort „Lieferung“ statt „Import“. Werte aus der Zeit vor der Anmeldung tragen keinen Namen. Darunter stehen abweichende Werte anderer Quellen („≠ … laut …“) und bei einem Handwert **Manuellen Wert verwerfen**.
- **Pflege:** die Zeile **Pflegende Konten**: wer das Element pflegen darf, geerbte Einträge mit Herkunft, etwa „Pia Pflege (über Vertrieb)“. Steht hinter einem Namen „wirkt nicht: Rolle Leser“ oder „wirkt nicht: Konto gesperrt“, gibt der Eintrag dieser Person keine Rechte (siehe [Daten von Hand pflegen](daten-pflegen-und-importieren.md#daten-von-hand-pflegen)). Der Bereich fehlt, wenn niemand eingetragen ist und man keine eintragen darf.
- **Werkzeuge:** die Knöpfe **Auswirkung zeigen** und **Abhängigkeiten zeigen** (siehe [Abhängigkeiten](#abhängigkeiten)), bei Vorhaben **Auf der Landkarte zeigen**, bei Organisationseinheiten **Auf der Landkarte filtern**.
- **Leere Felder (3) und Löschen:** die leeren übrigen Felder mit Stift und **Element löschen** (nur, wer löschen darf; für alle anderen heißt der Bereich „Leere Felder“).

Die Bereiche ab „Beziehungen“ lassen sich mit einem Klick auf die Überschrift auf- und zuklappen, mit der Tastatur über Tab und Enter. Am Anfang sind „Beziehungen“ und „Wichtigste Angaben“ offen, die übrigen zu. Der Browser merkt sich, was man auf- oder zuklappt, für alle Elemente. Drei Ausnahmen: Widersprechen sich Quellen bei einem Feld des Elements, ist „Weitere Angaben und Herkunft“ offen (bei einem Feld des Portfolios der Bereich „Portfolio“); „+ Beziehung hinzufügen“ öffnet „Beziehungen“; ein Feld, das man gerade ändert, bleibt sichtbar.

### Berechnete Angaben

Drei Angaben pflegt man nicht selbst, das Programm berechnet sie. Das Seitenfenster sagt jeweils, woher der Wert kommt.

- **Betriebsart** von Anwendungen und IT-Systemen: aus dem Standort, an dem das System letztlich läuft. Bei ProFab ERP: „On-Premises (eigenes Haus), abgeleitet aus Standort Serverraum Werk Bielefeld“. Ist das Feld „Betriebsart“ selbst gefüllt, gilt dieser Wert.
- **Schutzbedarf** einer Anwendung: der höchste Schutzbedarf der Datenobjekte, die sie verarbeitet. ProFab ERP verarbeitet unter anderem Finanzbuchungen und hat deshalb „sehr hoch“.
- **Kritikalität** von IT-Systemen und Hardware, siehe nächster Abschnitt.

### Vererbte Kritikalität

Bei Anwendungen trägt man die Kritikalität ein (unkritisch, wichtig, geschäftskritisch). Ein Server ist so wichtig wie das Wichtigste, was auf ihm läuft. Deshalb **erben** IT-Systeme und Hardware die Kritikalität von oben:

- Gezählt wird alles, was über „läuft auf“ oder „befindet sich in“ auf dem System aufbaut, auch über mehrere Stufen. Es gilt der höchste Wert.
- Datenaustausch und „hängt ab von“ geben nichts weiter. Anwendungen erben nichts.
- Elemente „Außer Betrieb“ zählen nicht.

Beispiel Nordwind: Auf APP01 laufen ProFab ERP, FertigPlus MES und FinBook Buchhaltung, alle drei geschäftskritisch. APP01 läuft auf dem Virtualisierungscluster, der Cluster auf Server Werk 1 und Server Werk 2. Damit sind APP01, der Cluster und beide Server „geschäftskritisch“. Das Seitenfenster von Server Werk 1 zeigt die Zeile „Kritikalität (abgeleitet)“ mit dem Text „trägt geschäftskritische Anwendungen FertigPlus MES, FinBook Buchhaltung und ProFab ERP über Virtualisierungscluster“. Der Dateiserver FS01 trägt nur DocuFlow (wichtig) und ArchivPro (unkritisch) und ist deshalb „wichtig“.

Im Farbmodus „Kritikalität“ sind geerbte Werte **schraffiert**, der Tooltip der Kachel nennt die Herkunft. Das gilt in der Landkarte und in den Abhängigkeiten.

Ein **eigener Wert** geht vor: Im Feld „Kritikalität“ eines IT-Systems oder einer Hardware lässt sich ein Wert eintragen. Er gilt nur für dieses Element. Das Seitenfenster zeigt dann daneben, was abgeleitet wäre. Die Elemente darunter erben trotzdem den höchsten Wert der ganzen Kette: Setzt man den Virtualisierungscluster auf „wichtig“, bleiben Server Werk 1 und 2 „geschäftskritisch“.

Die Vererbung richtet sich nach der gewählten Ansicht. Im Ist-Stand zählt, was heute da ist. Im Zielbild zählt, was es zum Stichtag gibt: Entfallene Anwendungen geben nichts mehr weiter, neue zählen ab ihrem Erscheinen. Bei Nordwind trägt DB01 im Ist-Stand „geschäftskritische Anwendungen FinBook Buchhaltung und ProFab ERP“, im Zielbild zum 01.01.2028 nur noch „geschäftskritische Anwendung FinBook Buchhaltung“. Der Wert bleibt „geschäftskritisch“, die Begründung ändert sich. Das Seitenfenster nennt dann den Stichtag dazu.

### Organisationseinheiten auf der Landkarte

Organisationseinheiten bekommen keine eigene Zeile; die Landkarte bleibt bei fünf Schichten. Welche Organisationseinheiten ein Element nutzen, rechnet das Programm aus den Beziehungen aus:

- Eine **Fähigkeit** nutzt, wer sie „führt aus“ oder eine übergeordnete Fähigkeit ausführt. Bei Nordwind führt der Vertrieb „Vertrieb“ aus und damit auch „Angebotserstellung“.
- Eine **Anwendung** nutzt, wer sie direkt „nutzt“ oder eine Fähigkeit ausführt, die sie unterstützt.
- **IT-Systeme und Hardware** nutzt, wer eine Anwendung nutzt, die darauf läuft, auch über mehrere Stufen.
- Was eine **Untereinheit** nutzt, nutzt auch die übergeordnete Einheit: ProFab ERP wird vom Innendienst genutzt und deshalb auch vom Vertrieb („über Innendienst“). Umgekehrt nicht.
- Elemente „Außer Betrieb“ zählen nicht, auch nicht als Zwischenglied. Geht der Weg über ein Element „In Planung“, steht „(geplant)“ dahinter.
- Datenobjekte, Standorte und Ziele werden nicht „genutzt“.

**Seitenfenster eines Elements.** Unter „Weitere Angaben und Herkunft“ steht die Zeile **Genutzt von** mit dem Grund je Organisationseinheit und der Zahl der Einheiten. Bei ProFab ERP: „Vertrieb (über Innendienst), Innendienst (über Auftragsabwicklung), Produktion (über Auftragsabwicklung), Finanzen (über Einkauf und Lager; über Finanzen und Controlling)“, darunter „3 Einheiten“: Innendienst zählt beim Vertrieb mit. „direkt“ heißt, die Organisationseinheit nutzt die Anwendung über „nutzt“ (bei FinBook Buchhaltung die Geschäftsführung). Bei IT-Systemen und Hardware stehen nur die Namen, weil die Wege lang werden; der Grund steht im Tooltip. Ein Klick auf einen Namen öffnet das Seitenfenster der Organisationseinheit. Nutzt niemand das Element, fehlt die Zeile, etwa bei Prozessverbesserung.

**Seitenfenster einer Organisationseinheit.** Man erreicht es über einen Namen unter „Genutzt von“, über die Beziehungen („wird ausgeführt von …“, „wird genutzt von …“) oder über den Knopf **Seitenfenster** neben dem Filter. Es zeigt die Felder, unter „Weitere Angaben und Herkunft“ bei „Genutzte Anwendungen“ die Zahl der Anwendungen (mit Untereinheiten; beim Vertrieb 5), die Beziehungen („führt aus“, „nutzt“, „ist Teil von“, „besteht aus“) und unter „Werkzeuge“ den Knopf **Auf der Landkarte filtern**. „Abhängigkeiten zeigen“ zeigt die ganze Landschaft der Einheit im Graphen.

**Filter „Organisationseinheit“.** Die Auswahl listet die Organisationseinheiten nach Hierarchie, Untereinheiten eingerückt. Gewählt bleiben sichtbar: die Fähigkeiten, die die Einheit ausführt, die Anwendungen, die sie nutzt, die IT-Systeme und Hardware darunter und die Ziele, zu denen ihre Fähigkeiten beitragen. Bei Vertrieb sind das 16 Kacheln: 1 Ziel, 3 Fähigkeiten, 5 Anwendungen, 4 IT-Systeme und 3 Hardware. Das Häkchen **mit Untereinheiten** ist zu Beginn an. Ohne Häkchen zählt nur, was die Einheit selbst nutzt: Beim Vertrieb verschwinden dann Auftragsabwicklung und ProFab ERP, die nur der Innendienst nutzt; 14 Kacheln bleiben. Der Filter gilt auch im Graphen.

**Farbe nach „Organisationseinheiten“.** Der Streifen zeigt, wie viele Einheiten ein Element nutzen: grau keine, blau eine, lila mehrere (gemeinsames Element). Untereinheiten zählen bei ihrer Einheit. Bei Nordwind sind ProFab ERP, FinBook Buchhaltung, DocuFlow DMS, TravelEasy, die Auftragsabwicklung und fast alle Server lila, Prozessverbesserung, der Core-Switch und der Cloud-Backup-Speicher grau.

**Im Zielbild** gilt alles zum Stichtag: Vorhaben wirken, und „In Planung“ zählt wie in Betrieb. Im Zielbild zum 01.01.2028 ist ProFab ERP abgelöst. Der Innendienst nutzt dann keine Anwendung mehr, und im Seitenfenster heißt die Zeile „Genutzt von (im Zielbild zum 01.01.2028)“.

### Treiber und Ziele

Die Strategie-Schicht kennt zwei Arten von Elementen: **Ziele**, die das Unternehmen erreichen will, und **Treiber**, also Anlässe dafür, etwa ein Gesetz, eine Marktentwicklung oder ein Kundenwunsch. Welche der beiden ein Element ist, sagt das Feld **Typ**: „Ziel“ oder „Treiber“. Ist das Feld leer, gilt das Element als Ziel; das betrifft vor allem Daten, die vor den Treibern angelegt oder eingelesen wurden. Ein Treiber zeigt mit „trägt bei zu“ auf das Ziel, das er begründet.

In der Strategie-Zeile der Landkarte stehen zwei Gruppen: links **Treiber**, rechts **Ziele**. Gibt es keine Treiber, steht dort nur „Ziele“. Gibt es Stakeholder, stehen sie darüber in einer eigenen Reihe **Stakeholder** (nächster Abschnitt); ohne Stakeholder fehlt diese Reihe. Der Filter „Organisationseinheit“ blendet Stakeholder und Treiber aus. Auf einem schmalen Bildschirm stehen alle Gruppen untereinander, die Zeile wird dann höher.

Die Hauptdatei von Nordwind enthält keine Treiber. Die Zusatzdatei `nordwind-stakeholder.xlsx` (siehe „[Beispieldaten einlesen: alle Blätter auf einmal](daten-pflegen-und-importieren.md#beispieldaten-einlesen-alle-blätter-auf-einmal)“) bringt zwei mit: „Kunden erwarten kürzere Lieferzeiten“ trägt bei zu „Lieferzeiten um 20 % senken“; „Neue Datenschutzvorschrift“ trägt zu keinem Ziel bei, weil Nordwind dafür noch kein Ziel hat. Die Lückenanalyse meldet sie darum als Art 14 „Treiber ohne Ziel“ (siehe [Lückenanalyse](#lückenanalyse)).

**Beispiel: Treiber „Preisdruck durch neue Wettbewerber“ für das Ziel „Lieferzeiten um 20 % senken“.** Ausgangspunkt ist Nordwind mit allen drei Dateien; den Treiber legt man von Hand an.

1. Auf der Landkarte **+ Neues Element** klicken, Elementtyp „Strategie“, Name „Preisdruck durch neue Wettbewerber“, **Anlegen**. Das Programm schlägt die Kennung „S-005“ vor (nur mit der Hauptdatei „S-003“).
2. Im Seitenfenster beim Feld **Typ** auf den Stift ✎ klicken, „Treiber“ wählen und speichern. Das Element wandert in der Strategie-Zeile in die Gruppe „Treiber“.
3. **+ Beziehung hinzufügen**, „Lieferzeiten“ eingeben und „Lieferzeiten um 20 % senken“ wählen, nicht den Treiber „Kunden erwarten kürzere Lieferzeiten“. Zwischen zwei Strategie-Elementen bietet der Dialog mehrere Arten an; die oberste wählen: „trägt bei zu“ mit dem Satz „Preisdruck durch neue Wettbewerber trägt bei zu Lieferzeiten um 20 % senken“ und der Erklärung „Preisdruck durch neue Wettbewerber hilft, das Ziel Lieferzeiten um 20 % senken zu erreichen.“ Nicht die zweite, „erhält Beitrag von“: Sie dreht die Richtung um. **Hinzufügen**.

Bis zum dritten Schritt meldet die Lückenanalyse den neuen Treiber als Art 14 „Treiber ohne Ziel“ neben „Neue Datenschutzvorschrift“, und weil er noch gar keine Beziehung hat, zusätzlich bei Art 4. Danach steht bei Art 14 nur noch „Neue Datenschutzvorschrift“. Beim Import trägt man in der Spalte „Typ“ des Blatts „Strategie“ „Treiber“ ein und im Blatt „Beziehungen“ „trägt bei zu“ vom Treiber zum Ziel; die Vorlage „Bestand“ und `nordwind-stakeholder.xlsx` enthalten dafür Beispiele.

**Treiber in den Abhängigkeiten.** „Trägt bei zu“ wirkt im Abhängigkeitsgraphen vom Treiber zum Ziel. Bei „Lieferzeiten um 20 % senken“ zeigt „Wovon hängt das Element ab?“ darum die Treiber. Die Zusammenfassung zählt sie dabei als Ziele: Sie lautet „‚Lieferzeiten um 20 % senken‘ hängt ab von: 1 Ziel, 2 Fähigkeiten, 6 Anwendungen, 2 IT-Systeme, 3 Vorhaben“, gemeint ist mit „1 Ziel“ der Treiber „Kunden erwarten kürzere Lieferzeiten“; nach dem Beispiel steht dort „2 Ziele“. Die Kacheln darunter zeigen die Treiber richtig.

Stakeholder und ihre Anliegen beschreibt der nächste Abschnitt.

### Stakeholder und Anliegen

Ein **Stakeholder** ist eine Gruppe mit einem Anliegen an der Strategie, etwa die Kunden, eine Behörde oder der Betriebsrat: ein Gruppen- oder Rollenname, keine einzelne Person. Das Feld **Stakeholder-Art** sagt, ob die Gruppe zum Unternehmen gehört („intern“) oder nicht („extern“). Das Anliegen ist die Beziehung **hat Anliegen** vom Stakeholder zu einem Strategie-Element; vom Strategie-Element aus gesehen heißt sie **ist Anliegen von**. Auch eine Organisationseinheit kann ein Anliegen haben; dafür braucht sie keinen eigenen Stakeholder.

Ein Anliegen kann auf zwei Wegen an ein Ziel kommen:

- **Direkt am Ziel** (der kurze Weg): „Geschäftsführung hat Anliegen Lieferzeiten um 20 % senken“.
- **Über einen Treiber**, der zum Ziel beiträgt: „Kunden hat Anliegen Kunden erwarten kürzere Lieferzeiten“, und dieser Treiber trägt bei zu „Lieferzeiten um 20 % senken“. So hält man auch den Anlass fest.

**Nordwind.** Die Zusatzdatei `nordwind-stakeholder.xlsx` enthält vier Stakeholder: Kunden, Lieferanten und Datenschutzbehörde (extern) sowie den Betriebsrat (intern). Sie zeigt beide Wege: Geschäftsführung und Lieferanten haben ein Anliegen direkt an „Lieferzeiten um 20 % senken“, Kunden und Vertrieb am Treiber „Kunden erwarten kürzere Lieferzeiten“. Betriebsrat und Datenschutzbehörde haben ein Anliegen am Treiber „Neue Datenschutzvorschrift“. An „Durchgängige digitale Auftragsabwicklung“ hat niemand ein Anliegen.

**Auf der Landkarte** stehen die Stakeholder in der Strategie-Zeile in einer eigenen Reihe **Stakeholder** über Treibern und Zielen, nur wenn es Stakeholder gibt. Ihre Kacheln verhalten sich wie alle anderen: Beim Zeigen oder Anklicken leuchten die Ziele und Treiber auf, an denen sie ein Anliegen haben, mit „Beziehungslinien“ auch mit Linie, und die Zahl im Zeilenkopf zählt sie mit (bei Nordwind mit allen drei Dateien „8 von 8“). Der Filter „Organisationseinheit“ blendet Stakeholder und Treiber aus. In den Abhängigkeiten wirkt „hat Anliegen“ nicht: Bei einem Stakeholder steht dort „hängt von keinem anderen Element ab“ und „Nichts betroffen“.

**Stakeholder von Hand anlegen**:

1. Auf der Landkarte **+ Neues Element** klicken, Elementtyp „Stakeholder“, Name „Wirtschaftsprüfer“, **Anlegen**. Das Programm schlägt die Kennung „SH-005“ vor.
2. Im Seitenfenster beim Feld **Stakeholder-Art** auf den Stift ✎ klicken, „extern“ wählen und speichern.
3. **+ Beziehung hinzufügen**, „Auftrags“ eingeben und „Durchgängige digitale Auftragsabwicklung“ wählen, dann „hat Anliegen“ und **Hinzufügen**. Die Kachel „Wirtschaftsprüfer“ steht jetzt in der Reihe „Stakeholder“.

Im Seitenfenster des Ziels steht die Beziehung als „ist Anliegen von Wirtschaftsprüfer“. Wer beim Ziel anfängt, wählt dort „+ Beziehung hinzufügen“, sucht den Stakeholder und nimmt „ist Anliegen von“; das ergibt dieselbe Beziehung.

**Lückenart 15 „Ziel ohne Stakeholder“** meldet jedes Ziel, an dem weder ein Stakeholder noch eine Organisationseinheit ein Anliegen hat, auch nicht über einen Treiber oder ein untergeordnetes Ziel, das zu ihm beiträgt. Die Art erscheint auf der Seite **Lücken** erst ab dem ersten Anliegen; bis dahin fehlt sie, damit eine Landkarte ohne Stakeholder nicht voller Lücken steht. Bei Nordwind mit allen drei Dateien meldet sie „Durchgängige digitale Auftragsabwicklung“ mit „Niemand hat ein Anliegen an diesem Ziel“; nach den drei Schritten oben steht dort „Keine Lücken dieser Art.“ Einen Knopf „Vorhaben zu dieser Lücke anlegen“ gibt es dabei nicht. Die genaue Regel steht unter [Lückenanalyse](#lückenanalyse).

**Beispiel: Ziel „Datenschutz einhalten“.** Der Treiber „Neue Datenschutzvorschrift“ steht bei Art 14, weil Nordwind kein passendes Ziel hat. So entsteht es:

1. **+ Neues Element**, Elementtyp „Strategie“, Name „Datenschutz einhalten“, **Anlegen**. Das Feld „Typ“ kann leer bleiben, das Element gilt dann als Ziel. Auf der Seite **Lücken** steht es jetzt bei Art 4 (noch keine Beziehung) und bei Art 15 (noch kein Anliegen).
2. Auf der Landkarte „Neue Datenschutzvorschrift“ anklicken, **+ Beziehung hinzufügen**, „Datenschutz“ eingeben und „Datenschutz einhalten“ wählen, nicht die Datenschutzbehörde. Die oberste Art „trägt bei zu“ wählen, **Hinzufügen**.

Danach meldet Art 14 keine Lücke mehr, und „Datenschutz einhalten“ steht weder bei Art 4 noch bei Art 15: Betriebsrat und Datenschutzbehörde haben ein Anliegen am Treiber, und das zählt über „trägt bei zu“ auch für das Ziel.

**Import.** In der Vorlage „Bestand“ gibt es das Blatt **Stakeholder** mit Name, Beschreibung, Stakeholder-Art (intern oder extern), Lebenszyklusstatus, Zustand und Verantwortlich; das Anliegen kommt ins Blatt „Beziehungen“ als „hat Anliegen“ vom Stakeholder oder von der Organisationseinheit zum Ziel oder Treiber (siehe „[Eigene Daten mit einer Importvorlage erfassen](daten-pflegen-und-importieren.md#eigene-daten-mit-einer-importvorlage-erfassen)“).

### Zielbild zum Stichtag

Mit „Ansicht: Zielbild zum Stichtag“ und einem Datum zeigt die Landkarte, wie die Landschaft an diesem Tag aussehen soll. Das Programm rechnet dafür:

- **Gültigkeit:** Ein Element erscheint ab „Gültig von“ und verschwindet nach „Gültig bis“, soweit gefüllt. Geplante Elemente (Zustand „Soll“) erscheinen auch.
- **Vorhaben:** Ein Vorhaben wirkt, wenn sein **Ende** vor oder am Stichtag liegt. Der Beginn zählt nicht, und ein Vorhaben ohne Ende wirkt nicht. Vorhaben mit Status „zurückgestellt“ wirken nie. „Geplant“ und „in Umsetzung“ wirken zum Ende, so als würde der Plan eingehalten; „abgeschlossen“ ebenso.
- **Wirkung „löst ab“ oder „außer Betrieb“:** Das Element fehlt ab dem Ende des Vorhabens, am Ende-Tag selbst schon.
- **Wirkung „neu“:** Das Element erscheint erst ab dem Ende des Vorhabens. Ist „Gültig von“ gefüllt, gilt dieses Datum.
- **Wirkung „ändert“:** Das Element bleibt und bekommt ab dem Ende das grüne ↻.

**Zielbild nach …:** Neben dem Stichtag steht eine Auswahl mit zwei Gruppen. Unter „Planstände“ stehen die gespeicherten Planstände (nächster Abschnitt), unter „Vorhaben“ die Vorhaben, die wirken können, nach Ende sortiert (zurückgestellte und solche ohne Ende fehlen). Wählt man zum Beispiel unter „Vorhaben“ den Eintrag „Einführung neues ERP (31.12.2027)“, springt der Stichtag auf den 31.12.2027, und ProFab ERP ist schon weg. Enden mehrere Vorhaben am selben Tag, stehen sie in einem Eintrag. Ändert man das Datum von Hand, zeigt die Auswahl wieder „frei gewähltes Datum“.

**Nächste Änderung:** Daneben nennt eine Zeile den nächsten Tag nach dem Stichtag, an dem sich das Bild ändert, mit dem Vorhaben und den betroffenen Elementen. Auch ein eigenes „Gültig von“ in der Zukunft ist so ein Tag; dann steht dort „eigenes „Gültig von““, etwa „01.01.2027: eigenes „Gültig von“ – Cloud-CRM kommt hinzu“. Hat ein Element ein eigenes „Gültig von“, kommt es an diesem Tag hinzu und nicht zum Ende eines Vorhabens mit Wirkung „neu“, egal ob das Datum früher oder später liegt. In der Auswahl „Zielbild nach …“ stehen unter „Vorhaben“ nur die Enden von Vorhaben. Bei Nordwind steht vom heutigen Tag aus dort „31.03.2027: Migration Altarchiv – ArchivPro (Altsystem) entfällt; DocuFlow DMS wird geändert“. Ein Klick setzt den Stichtag auf diesen Tag; so geht man Termin für Termin weiter: 30.06.2027 (Serverhardware), 31.12.2027 (neues ERP). Nach dem letzten Termin steht „keine weitere Änderung geplant“. Die Zeile erscheint auch im Ist-Stand; ein Klick wechselt dann ins Zielbild.

Über der Karte fasst ein Hinweiskasten mit blauem Rand zusammen, was durch Vorhaben entfällt und was zum Stichtag **neu** ist. Neu ist alles, was es zum Stichtag gibt, heute aber noch nicht, mit dem Grund in Klammern: das eigene „Gültig von“ („Neu: Cloud-CRM (ab 01.01.2027)“) oder das Vorhaben mit Wirkung „neu“ („Neu: Cloud-CRM (V-001)“). Was heute schon da ist, etwa durch ein bereits beendetes Vorhaben, ist nicht neu. Die Zahl neben jeder Schicht („7 von 9“) zeigt, wie viele Elemente zum Stichtag da sind.

**Beispiel Nordwind, Stichtag 01.01.2028 (nach dem ERP-Wechsel):** Der Kasten meldet „Entfallen durch Vorhaben: ProFab ERP (V-001), ArchivPro (Altsystem) (V-002), Server Werk 1 (V-003), Server Werk 2 (V-003). 5 Elemente haben eine abgeschlossene Änderung (↻).“ Die Anwendungen zeigen „7 von 9“, die Hardware „2 von 4“. Das grüne ↻ tragen FinBook Buchhaltung, ShopWerk Webshop, APP01, DocuFlow DMS und der Virtualisierungscluster. Zum Stichtag 01.12.2026 ist ProFab ERP noch da, denn „Einführung neues ERP“ endet erst am 31.12.2027. Der Cloud-Backup-Speicher aus „Cloud-Backup einführen“ (Ende 31.10.2026) ist heute schon da und steht deshalb nicht unter „Neu“.

Dasselbe Zielbild gilt in den Abhängigkeiten (siehe [Abhängigkeiten](#abhängigkeiten)) und für die vererbte Kritikalität. Werte einzelner Felder ändern sich im Zielbild nicht: Auch nach „ändert“ steht dort der heutige Wert.

Eine Ausnahme gibt es beim **Lebenszyklus**: Ein Element mit „In Planung“, das es zum Stichtag gibt, ist im Zielbild in Betrieb. Das Seitenfenster zeigt dann „Aktiv (im Zielbild, gespeichert: In Planung)“, die Farbe „Lebenszyklus“ färbt es grün, und der Filter Lebenszyklus zählt es unter „Aktiv“, auf der Landkarte wie in den Abhängigkeiten. Gespeichert wird dabei nichts; im Ist-Stand und in der Lückenanalyse bleibt „In Planung“. Andere Werte („Auslaufend“, „Außer Betrieb“) bleiben auch im Zielbild, wie sie sind.

### Planstände

Ein **Planstand** ist ein Stichtag mit Namen, etwa „Ende 2027“ am 31.12.2027. Er merkt sich nur Name, Stichtag und eine Beschreibung, keine Kopie der Landschaft. Wählt man ihn, zeigt die Landkarte das Zielbild zu seinem Stichtag, so wie die Vorhaben gerade geplant sind. Verschiebt jemand später ein Vorhaben, sieht derselbe Planstand danach anders aus.

- **Wählen:** In der Ansicht „Zielbild zum Stichtag“ (und „Änderungen bis Stichtag“) steht unter „Zielbild nach …“ die Gruppe „Planstände“ mit Name und Stichtag, nach Stichtag sortiert. Ein Klick setzt den Stichtag. Der Kasten über der Karte nennt dann den Planstand mit Namen, etwa „Zielbild zum Planstand „Ende 2027“ (31.12.2027):“. Die Auswahl gilt auch in den Abhängigkeiten. Alle Rollen sehen die Planstände.
- **Anlegen, ändern, löschen** dürfen nur Architekten und Administratoren, über den Knopf **Planstände …** neben der Auswahl. Das Fenster zeigt die Liste mit Stichtag und Beschreibung. **Aktuellen Stichtag als Planstand merken** öffnet ein Formular mit dem Stichtag der Landkarte und einem Namensvorschlag („Zielbild 31.12.2027“); nach dem Speichern ist der neue Planstand gewählt. **Ändern** öffnet dasselbe Formular für einen Eintrag; ist dieser Planstand gewählt, springt die Landkarte auf den neuen Stichtag. **Löschen** fragt vorher nach und lässt sich nicht rückgängig machen; Elemente und Vorhaben bleiben dabei unverändert. Den Stichtag kann man auch in der Roadmap ändern, indem man die Linie des Planstands zieht (siehe „[Planstände in der Roadmap](#planstände-in-der-roadmap)“).
- **Name:** Pflicht und eindeutig, ohne Rücksicht auf Groß- und Kleinschreibung und auf Leerzeichen; „ende 2027“ geht also nicht, wenn es „Ende 2027“ schon gibt. Der Hinweis steht direkt unter dem Feld, ebenso bei einem fehlenden Stichtag. Mehrere Planstände am selben Tag sind erlaubt, ein Stichtag in der Vergangenheit auch.
- **Vergleich ab:** In der Ansicht „Änderungen bis Stichtag“ steht links neben dem Stichtag die Auswahl **Vergleich ab** mit „heute“ (Vorgabe) und den Planständen. Wählt man dort einen Planstand, vergleicht die Landkarte das Zielbild zu seinem Stichtag mit dem Zielbild zum Stichtag rechts; der Stichtag selbst bleibt, wie er ist. Der Kasten nennt beide Seiten mit Namen und Datum, etwa „Änderungen zwischen dem Planstand „Mitte 2027“ (30.06.2027) und dem Planstand „Ende 2027“ (31.12.2027):“. Haben beide Seiten denselben Stichtag, sagt der Kasten, dass es keine Änderungen gibt.
- **Gelöscht, während man ihn gewählt hat:** Löscht jemand anderes einen Planstand, den man gerade gewählt hat, bleibt der Stichtag stehen, und die Auswahl zeigt beim nächsten Laden „frei gewähltes Datum“, ohne Fehlermeldung. War er unter „Vergleich ab“ gewählt, steht dort danach wieder „heute“.
- Anlegen, Ändern und Löschen stehen im Protokoll, bei einer Änderung mit altem und neuem Wert. Über die Schnittstelle lassen sich Planstände nur lesen (`/api/v1/plans`, siehe [Schnittstelle](schnittstelle.md)). „Alle Daten löschen“ löscht sie mit.

**Beispiel Nordwind:** Als Architekt „Zielbild zum Stichtag“ wählen, unter „Zielbild nach …“ das Vorhaben „Einführung neues ERP (31.12.2027)“ wählen, dann „Planstände …“ und „Aktuellen Stichtag als Planstand merken“. Den Namen auf „Ende 2027“ ändern und speichern. Die Auswahl zeigt jetzt „Ende 2027 (31.12.2027)“, und der Kasten beginnt mit „Zielbild zum Planstand „Ende 2027“ (31.12.2027):“ und meldet wie im Beispiel oben ProFab ERP, ArchivPro (Altsystem), Server Werk 1 und Server Werk 2 als entfallen.

**Beispiel Nordwind, Vergleich ab einem Planstand:** Zusätzlich einen Planstand „Mitte 2027“ mit Stichtag 30.06.2027 anlegen. Dann „Ansicht: Änderungen bis Stichtag“, unter „Zielbild nach …“ den Planstand „Ende 2027“ und unter „Vergleich ab“ den Planstand „Mitte 2027“ wählen. Der Kasten meldet „Elemente: entfallen 1, neu 0, geändert 3. Lücken: geschlossen 1, neu 2, anderer Schweregrad 0.“ Ab heute statt ab „Mitte 2027“ sind es dagegen 4 entfallene und 5 geänderte Elemente: Was bis zum 30.06.2027 schon geschehen ist, zählt im Vergleich ab „Mitte 2027“ nicht mehr mit.

### Änderungen bis Stichtag

Mit „Ansicht: Änderungen bis Stichtag“ zeigt die Landkarte, was sich zwischen dem Zielbild heute und dem Zielbild zum Stichtag ändert. Statt ab heute lässt sich mit „Vergleich ab“ auch ab einem Planstand vergleichen (Abschnitt „Planstände“). Stichtag, „Zielbild nach …“ (auch mit einem Planstand) und „Nächste Änderung“ gelten wie im Zielbild; ist ein Planstand gewählt, nennt der Kasten ihn mit Namen. Verglichen werden nur Elemente und Lücken; Werte einzelner Felder und Beziehungen für sich vergleicht die Ansicht nicht.

- **Zeichen an den Kacheln:** Ein rotes **−** heißt: entfällt bis zum Stichtag (der Name ist durchgestrichen, die Kachel bleibt sichtbar). Ein blaues **+** heißt: neu bis zum Stichtag, durch ein Vorhaben mit Wirkung „neu“ oder durch ein eigenes „Gültig von“. Ein grünes **↻** heißt: ein Vorhaben mit Wirkung „ändert“ endet bis zum Stichtag. Ein **⚑** heißt: an diesem Element entsteht eine Lücke, eine fällt weg, oder ihr Schweregrad ändert sich. Der Tooltip nennt jeweils das Vorhaben mit Wirkung und Ende.
- **Blasse Kacheln** ändern sich nicht. Mit dem Häkchen **Nur Änderungen** verschwinden sie, und es bleiben nur die Kacheln mit Zeichen.
- **Kasten über der Karte:** Er zählt die Elemente (entfallen, neu, geändert) und die Lücken (geschlossen, neu, anderer Schweregrad). Unter „Neue Lücken“ steht die Liste der neuen Lücken; ein Klick auf einen Namen öffnet das Seitenfenster. Entsteht eine Lücke nur, weil eine Beziehung mit einem entfallenden Element wegfällt, steht der Grund dabei, etwa „Beziehung „unterstützt“ entfällt mit V-001 (ProFab ERP)“.
- **Seitenfenster:** Oben steht, was sich an diesem Element bis zum Stichtag ändert und durch welches Vorhaben, darunter die Lücken, die hier neu sind, wegfallen oder ihren Schweregrad ändern. Ändert sich nichts, steht dort „Bis … keine Änderung an diesem Element“.
- **Lücken** prüft das Programm dafür im Zielbild zu beiden Tagen, mit dem Vorlauf ab dem jeweiligen Tag. Es zählen nur Elemente, die es an dem Tag gibt, und nur Beziehungen zwischen solchen Elementen. Der Reiter „Lücken“ bleibt beim Ist-Stand heute.
- Ist der Stichtag heute, gibt es nichts zu vergleichen; der Kasten bittet dann um einen späteren Stichtag. Ein Stichtag vor heute ist erlaubt, dann zeigt die Ansicht, was seitdem dazugekommen oder weggefallen ist, in umgekehrter Richtung.

**Beispiel Nordwind, Stichtag 01.01.2028, Vergleich ab dem 07.11.2026:** Der Kasten meldet „Elemente: entfallen 4, neu 0, geändert 5. Lücken: geschlossen 1, neu 4, anderer Schweregrad 1.“ Mit − markiert sind ProFab ERP, ArchivPro (Altsystem), Server Werk 1 und Server Werk 2, mit ↻ FinBook Buchhaltung, ShopWerk Webshop, DocuFlow DMS, APP01 und der Virtualisierungscluster. Unter „Neue Lücken“ stehen Auftragsabwicklung sowie Einkauf und Lager mit „Wird von keiner Anwendung unterstützt – Beziehung „unterstützt“ entfällt mit V-001 (ProFab ERP)“. Bei APP01 steigt der Schweregrad der Support-Lücke von mittel auf hoch. Die Support-Lücke von ProFab ERP ist geschlossen, weil ProFab ERP entfällt.

Die Abhängigkeiten (siehe [Abhängigkeiten](#abhängigkeiten)) zeigen in dieser Ansicht das Zielbild zum Stichtag. Dasselbe liefert die Schnittstelle unter `/api/v1/compare` (siehe [Schnittstelle](schnittstelle.md)).

## Roadmap und Vorhaben

Die Seite **Roadmap** zeigt die Vorhaben als Balken auf einer Zeitachse in Monaten. Die rote Linie markiert heute.

- Links steht je Vorhaben der Name, darunter Status, Zeitraum und Verantwortliche, darunter die betroffenen Elemente nach Wirkung und die Ziele, denen das Vorhaben dient. Bei Nordwind etwa „Serverhardware Werk Bielefeld erneuern: löst ab: Server Werk 1, Server Werk 2 · ändert: Virtualisierungscluster“ oder „Migration Altarchiv: außer Betrieb: ArchivPro (Altsystem) · ändert: DocuFlow DMS · dient: Durchgängige digitale Auftragsabwicklung“.
- Die Balkenfarbe zeigt den Status.
- Oben lässt sich nach Status und Verantwortlichen filtern. Anfangs sind abgeschlossene Vorhaben ausgeblendet; bei Nordwind erscheint „Cloud-Backup einführen“ erst, wenn man „abgeschlossen“ anhakt.
- **Suche** findet Vorhaben nach Name oder Kennung, ohne Rücksicht auf Groß- und Kleinschreibung; „erp“ findet „Einführung neues ERP“.
- **Ziel** zeigt nur Vorhaben, die diesem Ziel dienen (Beziehung „dient“); „ohne Ziel“ zeigt die übrigen. **ADM-Phase** filtert nach dem Text im Feld ADM-Phase, genau so, wie er eingetragen ist; bei Nordwind ergibt „E – Möglichkeiten und Lösungen“ zwei Vorhaben.
- **Zeitraum von … bis** zeigt nur Vorhaben, deren Zeitraum diesen Zeitraum berührt: Ein Vorhaben zählt, wenn sein Ende am oder nach dem „von“ liegt und sein Beginn am oder vor dem „bis“. Endet ein Vorhaben genau am „von“-Tag, ist es also noch dabei. Ein Feld darf leer bleiben. Vorhaben ohne Termin fallen weg, sobald ein Zeitraum eingetragen ist. Anfangs sind beide Felder leer, dann gilt kein Zeitraum.
- Rechts oben steht, wie viele Vorhaben zu sehen sind, bei Nordwind anfangs „4 von 5 Vorhaben“. Die Filter gelten nur hier, nicht auf der Landkarte, und bleiben stehen, wenn man Termine ändert.
- Ein Klick auf Namen oder Balken öffnet das Seitenfenster.
- Vorhaben ohne Beginn oder Ende stehen am Ende mit „ohne Termin“.
- Die Raute ◆ am Ende des Balkens zeigt, ab wann das Vorhaben im Zielbild wirkt. Bei „zurückgestellt“ ist sie hohl (◇), denn zurückgestellte Vorhaben wirken nie.
- Der Knopf **Zielbild zum Ende** unter dem Namen öffnet die Landkarte im Zielbild zum Ende dieses Vorhabens. Bei Nordwind zeigt er für „Serverhardware Werk Bielefeld erneuern“ das Zielbild zum 30.06.2027, ohne Server Werk 1 und Server Werk 2.

Vorhaben legt man per Import an (Blatt „Vorhaben“) oder von Hand mit dem Knopf **+ Vorhaben** oben auf der Seite Roadmap. Er öffnet „Neues Element“ mit dem Elementtyp „Vorhaben“ (siehe [Daten von Hand pflegen](daten-pflegen-und-importieren.md#daten-von-hand-pflegen)). Dort lassen sich gleich Beginn, Ende, Status (vorgegeben „geplant“) und Verantwortlich eintragen. Nach „Anlegen“ steht das Vorhaben an seinem Platz in der Roadmap und ist ausgewählt. Welche Elemente ein Vorhaben betrifft, steht in Beziehungen „betrifft“ mit der Wirkung; diese legt man danach im Seitenfenster an, am schnellsten mit den Knöpfen in der Zeile (nächster Abschnitt). In der Landkarte macht „Vorhaben zeigen“ sie sichtbar (siehe [Die Landkarte](#die-landkarte)).

### Beziehungen aus der Zeile anlegen

Architekten und Administratoren sehen unter jedem Vorhaben die Knöpfe **+ betrifft** und **+ dient**. Sie öffnen das Seitenfenster des Vorhabens mit dem Formular für eine neue Beziehung. Oben steht die Art, etwa „Beziehung: betrifft“; sie lässt sich hier nicht umstellen (dafür gibt es **+ Beziehung hinzufügen** im Seitenfenster). Der Cursor steht im Suchfeld unter „Mit welchem Element?“. Bei „+ betrifft“ sucht man das Element und wählt bei Bedarf die Wirkung (neu, ändert, löst ab, außer Betrieb), bei „+ dient“ findet die Suche nur Ziele; dann fehlt die Auswahl „Elementtyp“, und die Ziele stehen gleich in der Liste. Nach der Wahl zeigt das Formular den Satz mit beiden Namen und seine Erklärung, etwa „Migration Altarchiv dient Durchgängige digitale Auftragsabwicklung“. „Hinzufügen“ speichert die Beziehung als Handeingabe; die Zeile zeigt sie sofort, etwa „dient: Durchgängige digitale Auftragsabwicklung, Lieferzeiten um 20 % senken“. „+ dient“ fehlt, solange es kein Ziel gibt.

Die Knöpfe stehen links in der Zeile; das Seitenfenster rechts verdeckt sie nicht, auch nicht, wenn es schon für ein anderes Vorhaben offen ist. Pfleger und Leser sehen die Knöpfe nicht: „betrifft“ und „dient“ legen nur Architekten und Administratoren an (siehe „[Pflegende Konten und die Rolle Pfleger](daten-pflegen-und-importieren.md#pflegende-konten-und-die-rolle-pfleger)“). Die Wirkung einer bestehenden Beziehung „betrifft“ lässt sich nicht ändern; dafür die Beziehung im Seitenfenster löschen und neu anlegen.

### Abhängigkeiten zwischen Vorhaben

Muss ein Vorhaben auf ein anderes warten, hält man das mit der Beziehung „hängt ab von“ fest. Der Knopf **+ hängt ab von** in der Zeile öffnet das Seitenfenster wie „+ betrifft“; die Suche findet nur Vorhaben. Architekten und Administratoren sehen den Knopf bei jedem Vorhaben, Pfleger nur bei Vorhaben, die sie pflegen (die Voraussetzung darf ein fremdes Vorhaben sein), Leser nie.

Die Zeile nennt die Abhängigkeit in beide Richtungen, ohne Pfeile: beim abhängigen Vorhaben „hängt ab von: …“, bei der Voraussetzung „Voraussetzung für: …“. Darunter stehen mit ⚠ die Lücken der Arten 10 bis 13 des Vorhabens (siehe [Lückenanalyse](#lückenanalyse)), etwa „⚠ Dient keinem Ziel“. Beispiel bei Nordwind: Bei „Serverhardware Werk Bielefeld erneuern“ (Ende 30.06.2027) mit „+ hängt ab von“ „Einführung neues ERP“ (Ende 31.12.2027) wählen und „Hinzufügen“ drücken. Die Zeile zeigt dann „hängt ab von: Einführung neues ERP“ und „⚠ Endet 30.06.2027, vor seiner Voraussetzung „Einführung neues ERP“ (V-001, Ende 31.12.2027)“, die Zeile von „Einführung neues ERP“ „Voraussetzung für: Serverhardware Werk Bielefeld erneuern“. Die Hinweise gelten wie die Lückenanalyse für heute. Gelöscht wird die Beziehung im Seitenfenster unter „Beziehungen“.

### Viele Vorhaben: gruppieren und rollen

**Gruppieren nach** ordnet die gezeigten Vorhaben unter Überschriften: nach Ziel, Status, Verantwortlich oder ADM-Phase. Jede Überschrift nennt die Zahl ihrer Vorhaben, bei Nordwind nach Ziel etwa „Durchgängige digitale Auftragsabwicklung · 3 Vorhaben“ und „ohne Ziel · 1 Vorhaben“. Ein Vorhaben, das zwei Zielen dient, steht unter beiden Zielen; die Zahl oben rechts zählt es trotzdem einmal. Nach ADM-Phase wird nach dem Text gruppiert, wie er im Feld steht; zwei verschieden geschriebene Phasen ergeben zwei Gruppen. Ein Klick auf eine Überschrift klappt die Gruppe ein (▸) und wieder aus (▾). Termine ändern, Ziehen und Rückgängig gehen in Gruppen genauso; eingeklappte Gruppen bleiben dabei eingeklappt. Anfangs ist nichts gruppiert. Der Browser merkt sich die Wahl für das nächste Mal, auf einem anderen Rechner oder in einem anderen Browser gilt sie nicht. Eingeklappte Gruppen merkt er sich nicht.

Bei vielen Vorhaben rollt die Roadmap in ihrem eigenen Rahmen; die Zeile mit der Zeitachse bleibt dabei oben stehen. Je nach Zeitraum und Fensterbreite beschriftet die Achse Monate, Quartale („Q1 27“) oder Jahre, damit keine Beschriftung abgeschnitten wird.

### Planstände in der Roadmap

Jeder Planstand (siehe „[Planstände](#planstände)“) erscheint in der Roadmap als senkrechte, gestrichelte Linie an seinem Stichtag, durch die Zeitachse und alle Zeilen. Die Linie steht am Ende des Tages, also genau dort, wo die Raute eines Vorhabens steht, das an diesem Tag endet: Solche Vorhaben gehören zum Zielbild des Planstands. Unter der Zeitachse steht die Zeile **Planstände** mit den Namen; liegen Namen zu dicht beieinander, stehen sie untereinander. Zeigt man mit der Maus auf eine Linie oder einen Namen, erscheinen Name, Stichtag und Beschreibung. Mehrere Planstände am selben Tag teilen sich eine Linie; die Zeile zeigt den ersten Namen mit „+1“ (oder mehr), der Hinweis nennt alle.

Ein Klick auf eine Linie oder einen Namen öffnet die Landkarte im Zielbild mit diesem Planstand unter „Zielbild nach …“; bei mehreren am selben Tag ist es der erste, das Zielbild ist dasselbe. Die Namen lassen sich auch mit der Tabulatortaste erreichen und mit der Eingabetaste öffnen. Planstände außerhalb des gezeigten Zeitraums haben keine Linie. Das Häkchen **Planstände zeigen** oben blendet Linien und Zeile aus; anfangs ist es gesetzt, der Browser merkt sich die Wahl. Alle Rollen sehen die Linien.

**Planstand verschieben:** Architekten und Administratoren ziehen eine Linie mit der Maus auf einen anderen Tag; der Hinweis zur Linie endet dann mit „Ziehen verschiebt den Stichtag.“ Während des Ziehens steht oben an der Zeitachse der Name mit dem neuen Datum, ein Schritt ist ein Tag. Escape bricht ab, die Linie springt zurück. Beim Loslassen ist der neue Stichtag gespeichert, ohne Fenster „Folgen der Änderung“, denn ein Planstand ändert nichts am Bestand. Über der Roadmap steht dann etwa „Stichtag von „Mitte 2027“ geändert (30.06.2027 → 15.07.2027).“ mit **Rückgängig**; das setzt den alten Stichtag wieder, auch wenn jemand anderes ihn inzwischen geändert hat. Name und Beschreibung bleiben. Eine Linie mit mehreren Planständen am selben Tag lässt sich nicht ziehen; ihr Hinweis verweist auf „Planstände …“ in der Landkarte. Hat jemand anderes den Planstand inzwischen gelöscht, meldet die Roadmap das, und die Linie verschwindet. Leser und Pfleger ziehen nicht; ein Klick öffnet bei allen das Zielbild. Mit Tastatur oder Finger lässt sich nicht ziehen; dafür gibt es „Planstände …“ in der Landkarte.

**Beispiel Nordwind:** Mit dem Planstand „Ende 2027“ aus [Die Landkarte](#die-landkarte) steht in der Roadmap eine gestrichelte Linie am 31.12.2027, genau an der Raute von „Einführung neues ERP“. Ein Klick auf „Ende 2027“ in der Zeile „Planstände“ zeigt die Landkarte mit „Zielbild nach … Ende 2027 (31.12.2027)“, ohne ProFab ERP.

### Termine ändern

Unter dem Namen jedes Vorhabens steht der Knopf **Termine**, bei einem Vorhaben ohne Termin **Termin setzen**. Er öffnet ein kleines Fenster mit Beginn und Ende. „Speichern“ zeigt zuerst die Folgen (siehe „Folgen vor dem Speichern“) und ändert dann beide in einem Schritt. Gespeichert wird ein Handwert (Quelle „manuell“), wie bei einer Änderung im Seitenfenster. Liegt der Beginn nach dem Ende, steht die Meldung unter dem Feld und es wird nichts gespeichert. Dasselbe gilt für ein Datum, das es nicht gibt (etwa 31.09.2027: „Kein gültiges Datum“), und für ein Feld, das einen Termin hatte und geleert wurde („Bitte ein Datum eingeben“). Einen Termin löschen geht im Seitenfenster. Ein Feld, das schon leer war, darf leer bleiben; „Termin setzen“ geht also auch nur mit dem Beginn. Die Knöpfe sehen nur Personen, die das Vorhaben ändern dürfen (Architekten, Verwalter und Pfleger bei ihren eigenen Vorhaben); Leser sehen nur „Zielbild zum Ende“.

Nach dem Speichern erscheint über der Roadmap die Leiste „Termine von … geändert.“ mit dem Knopf **Rückgängig**. Er stellt die Termine von vorher wieder her, einmal und bis zur nächsten Änderung. Hat inzwischen ein Import oder eine andere Person die Termine geändert, ändert Rückgängig nichts und meldet: „Rückgängig nicht möglich: Die Termine von … wurden inzwischen geändert, etwa durch einen Import. Es wurde nichts geändert.“ Das × schließt die Leiste. Rückgängig gibt es nur nach dem Fenster „Termine“ und nach dem Ziehen eines Balkens, nicht nach einer Änderung mit dem Stift im Seitenfenster; dort nimmt **Manuellen Wert verwerfen** den Handwert zurück, dann gilt wieder der Wert einer anderen Quelle, falls es einen gibt.

Ein Schloss 🔒 hinter dem Zeitraum heißt: Eine Quelle mit höherer Priorität als „manuell“ liefert diesen Termin. Der Hinweis beim Schloss und oben im Fenster „Termine“ nennt sie, bei einer eigenen Importquelle „Projektplanung“ mit Priorität 95 etwa „Ende: Der Wert aus „Projektplanung“ (Priorität 95) gilt; ein Handwert würde nicht wirken.“ Speichern im Fenster „Termine“ geht trotzdem; der Handwert gilt aber erst, wenn die Priorität geändert wird. Die Leiste nennt das nach dem Speichern, und der Balken des Vorhabens bleibt, wo er war. Ziehen lässt sich ein Balken mit Schloss nicht (siehe „Balken ziehen“).

Ältere Daten können einen Beginn nach dem Ende haben, oder das entsteht, wenn sich die Priorität einer Quelle ändert. Die Roadmap zeigt ein solches Vorhaben trotzdem: Der Balken reicht vom früheren zum späteren Termin und ist rot gestrichelt umrandet, unter dem Namen steht „⚠ Beginn liegt nach dem Ende. Bitte Termine prüfen.“ Mit „Termine“ lässt es sich richtigstellen.

### Balken ziehen

Wer die Termine eines Vorhabens ändern darf, kann den Balken auch mit der Maus ziehen:

- **Mitte des Balkens ziehen:** verschiebt das ganze Vorhaben, Beginn und Ende um gleich viele Tage.
- **Linken oder rechten Rand ziehen:** ändert nur den Beginn oder nur das Ende. Die Ränder sind als helle Striche zu sehen, der Mauszeiger wird dort zum Doppelpfeil. Die Raute ◆ am Ende ist ebenfalls ein Griff für das Ende.
- Die Schrittweite ist ein Tag. Während des Ziehens stehen die neuen Termine unter dem Balken, etwa „21.01.2027 – 19.09.2027“. Der Beginn lässt sich höchstens bis zum Ende ziehen und das Ende höchstens bis zum Beginn; dort bleibt der Balken stehen.
- **Loslassen zeigt die Folgen** im Fenster „Folgen der Änderung“ (nächster Abschnitt). Erst **Speichern** dort speichert, genau wie „Speichern“ im Fenster „Termine“: als Handwert, danach mit der Leiste „Termine von … geändert.“ und **Rückgängig**. **Abbrechen** setzt den Balken zurück. Während des Ziehens wird nichts gespeichert.
- **Escape** während des Ziehens bricht ab: Der Balken springt zurück, nichts wird gespeichert.
- Ein Klick ohne Bewegung öffnet das Seitenfenster; nach dem Ziehen öffnet es sich nicht.
- Lehnt das Programm die Änderung ab, etwa weil man das Vorhaben inzwischen nicht mehr pflegt, springt der Balken zurück, und unter ihm steht der Grund, zum Beispiel „Termine von „Migration Altarchiv“ nicht geändert: Sie pflegen „Migration Altarchiv“ (V-002) nicht. …“. Das × schließt den Hinweis.

Keine Griffe haben: Vorhaben, die man nicht ändern darf (Leser sehen nie Griffe, Pfleger nur bei ihren eigenen Vorhaben), Vorhaben ohne Termin (dort „Termin setzen“) und Vorhaben mit Beginn nach dem Ende (dort „Termine“). Ein Balken mit Schloss 🔒 lässt sich nicht ziehen; versucht man es, bleibt er stehen, und darunter steht der Hinweis vom Schloss, etwa „Ziehen geht hier nicht. Ende: Der Wert aus „Projektplanung“ (Priorität 95) gilt; ein Handwert würde nicht wirken. Ändern über „Termine“.“

**Ziehen geht nur mit der Maus; mit der Tastatur über „Termine“.** Tastenkürzel am Balken und eine Ansage für Bildschirmleser gibt es noch nicht. Auf einem Tablet oder Telefon öffnet Tippen auf einen Balken das Seitenfenster, Wischen rollt die Roadmap; verschieben lässt sich dort nichts. Auch dort ist „Termine“ der Weg.

Im Zielbild der Landkarte wirken Vorhaben zu ihrem Ende: Abgelöste Elemente fallen weg, neue kommen hinzu (siehe „[Zielbild zum Stichtag](#zielbild-zum-stichtag)“).

### Folgen vor dem Speichern

Bevor eine Änderung an Beginn, Ende oder Status eines Vorhabens gespeichert wird, zeigt das Fenster **Folgen der Änderung**, was sie bewirkt. Es öffnet sich nach dem Loslassen eines Balkens, nach „Speichern“ im Fenster „Termine“ und nach „Speichern“ beim Stift ✎ im Seitenfenster an Beginn, Ende oder Status. Zuerst steht dort „Folgen werden berechnet … Abbrechen ist jederzeit möglich.“ Das Fenster sehen nur Personen, die die Änderung auch speichern dürfen.

Das Fenster nennt:

- **Wirkung im Zielbild:** ab wann das Vorhaben bisher und künftig wirkt. Ein Vorhaben wirkt zu seinem Ende; „zurückgestellt“ wirkt nie.
- **Lücken heute:** neue, geschlossene und Lücken mit anderem Schweregrad in der Lückenanalyse von heute.
- **Zielbild zum …:** das Zielbild zum früheren der beiden Termine, mit dem Zeitraum, in dem es sich ändert, etwa „Das Zielbild ändert sich vom 31.12.2027 bis 30.12.2028.“ Darunter die Elemente mit − (entfällt), + (kommt hinzu) und ↻ (wird geändert), dann die Lücken. Wird ein Vorhaben später gelegt, steht dort, was im Zeitraum noch nicht passiert, etwa „+ ProFab ERP (A-001) bleibt im Zeitraum noch: V-001 (löst ab)“. Ändert sich nur der Beginn, bleibt das Zielbild zu jedem Stichtag gleich; der Beginn zählt im Zielbild nicht.
- **Planstände im Zeitraum:** je Planstand die Zahl der Änderungen und die Elemente. Lücken rechnet das Programm je Planstand nicht, nur heute und im Zielbild oben.
- **Nächste Änderung:** bisher und künftig.

Ändert sich nichts davon, steht dort nur „Keine Folgen: …“.

**Speichern** speichert. **Abbrechen** oder Esc speichert nichts: Ein gezogener Balken springt zurück, das Fenster „Termine“ bleibt offen, beim Stift bleibt das Feld offen.

Ein neuer Handwert, der vom Wert eines Imports abweicht, erscheint unter „Lücken heute“ als Konflikt, etwa „Neu: Einführung neues ERP (Konflikt zwischen Quellen): … – Handwert weicht vom Wert aus excel ab; beide Werte bleiben sichtbar.“ Das ist kein Fehler: Beide Werte bleiben stehen, es gilt der mit der höheren Priorität (siehe [Mehrere Quellen und Widersprüche](daten-pflegen-und-importieren.md#mehrere-quellen-und-widersprüche)). Darum zeigt auch eine Änderung nur am Beginn beim ersten Mal diesen Konflikt.

Hat ein Import oder eine andere Person Termine oder Status geändert, während das Fenster offen war, speichert „Speichern“ nichts. Dann steht über der Roadmap (beim Stift am Feld) „Nicht gespeichert: Termine oder Status von „…“ wurden seit der Vorschau geändert, etwa durch einen Import. Die Daten sind neu geladen; bitte erneut prüfen.“

**Neue Elemente mit eigenem „Gültig von“ wandern nicht mit.** Ein Element, das ein Vorhaben mit „neu“ bringt, gilt ab dem Ende des Vorhabens, außer es hat ein eigenes „Gültig von“; das geht vor. Wer das Ende eines solchen Vorhabens zieht, sieht dieses Element deshalb nicht in den Folgen; es kommt weiter zu seinem eigenen Datum. Bei Nordwind hat der Cloud-Backup-Speicher kein eigenes „Gültig von“; er wandert mit „Cloud-Backup einführen“ (V-005) mit. Trägt man ihm eines ein, wandert er nicht mehr mit.

Bei sehr vielen Elementen dauert die Rechnung einige Sekunden, bei 10 000 Elementen etwa 1,5 Sekunden und je Planstand im Zeitraum etwa eine halbe Sekunde mehr. Solange sie läuft, warten andere Personen mit ihren Anfragen.

**Beispiel mit Nordwind:** In der Roadmap den rechten Rand des Balkens „Einführung neues ERP“ (V-001) vom 31.12.2027 bis Ende 2028 ziehen und loslassen. Unter „Zielbild zum 31.12.2027“ steht der Zeitraum bis kurz vor dem neuen Ende. ProFab ERP bleibt im Zeitraum noch, ShopWerk Webshop, FinBook Buchhaltung und APP01 Anwendungsserver werden im Zeitraum noch nicht geändert. Bei den Lücken ist die Support-Lücke an ProFab ERP neu, die Lücken „Fähigkeit ohne unterstützende Anwendung“ an Auftragsabwicklung und an Einkauf und Lager sind geschlossen. Unter „Lücken heute“ steht nur der neue Konflikt am Ende. **Abbrechen**: Der Balken springt zurück.

## Lückenanalyse

Die Seite **Lücken** sammelt alle Mängel der Landschaft in einer Liste. Oben steht die Zahl je Schweregrad, darunter je Art eine Tabelle. Ein Klick auf einen Eintrag öffnet das Seitenfenster, „Auswirkung zeigen“ öffnet die Abhängigkeiten.

Wer Elemente anlegen darf (Architekten, Administratoren), sieht unter dem Namen des Elements den Knopf **Vorhaben zu dieser Lücke anlegen**. Er öffnet „Neues Element“ mit dem Elementtyp „Vorhaben“ und darunter „betrifft: …“ mit dem Element der Lücke. Bei Nordwind steht beim ersten Eintrag „betrifft: APP01 Anwendungsserver (I-002)“. Name, Termine, Status und Verantwortlich trägt man wie bei „+ Vorhaben“ ein; „Anlegen“ speichert das Vorhaben und die Beziehung „betrifft“ in einem Schritt. Die Wirkung bleibt dabei leer, das Programm schlägt keine vor: Ob das Vorhaben das Element ablöst, ändert oder außer Betrieb nimmt, entscheidet man selbst. Eintragen lässt sie sich danach im Seitenfenster, indem man die Beziehung löscht und mit Wirkung neu anlegt. „Ohne diese Beziehung anlegen“ nimmt die Vorbelegung weg. Bei Lücken an einem Vorhaben fehlt der Knopf, denn ein Vorhaben für ein Vorhaben anzulegen ergibt selten Sinn. Das betrifft die Arten 10 bis 13, die die Planung prüfen, und etwa einen Konflikt zwischen Quellen oder einen Ring, wenn sie ein Vorhaben betreffen. Bei den Arten 14 und 15 fehlt der Knopf ebenfalls: Einem Treiber fehlt ein Ziel und einem Ziel ein Stakeholder, kein Vorhaben. Bei den Arten 16 und 17 zum Portfolio ist die Wirkung ausnahmsweise vorbelegt, weil die Entscheidung sie vorgibt: „außer Betrieb“ bei „eliminieren“, „löst ab“ bei „migrieren“; ändern lässt sie sich im Formular. Diese beiden Lücken schließt das neue Vorhaben sofort, wenn es ein Ende hat. Bei den Arten 18 bis 20 fehlt der Knopf, dort fehlt eine Begründung oder eine Bewertung. Bei den übrigen Arten gilt: Die Lücke verschwindet nicht schon durch das neue Vorhaben; die Lückenanalyse prüft den Ist-Stand.

Geprüft wird zum heutigen Tag, mit dem Ist-Stand: Vorhaben wirken hier nicht, auch die vererbte Kritikalität kommt aus dem Ist-Stand. Der Vorlauf für den Support ist oben einstellbar und derselbe wie in der Landkarte. Pfleger haben oben zusätzlich das Häkchen **Nur meine Elemente**; dann zeigen die Tabellen nur Lücken an den eigenen Elementen, und oben steht, wie viele das sind, etwa „· nur meine Elemente: 1 Lücke“.

| Art | Gemeldet, wenn | Schweregrad |
|---|---|---|
| 1. Support abgelaufen oder bald auslaufend, ohne rechtzeitigen Nachfolger | das frühere der beiden Support-Daten (Hersteller, intern) abgelaufen ist oder im Vorlauf liegt und kein Element das System über „löst ab“ ersetzt, das zum Support-Ende schon gilt; ohne Termin zählt nur ein Nachfolger, den es schon gibt (ein späterer oder nur geplanter Nachfolger steht im Hinweis) | **hoch**, wenn der Support abgelaufen und das System geschäftskritisch ist, sonst mittel |
| 2. Fähigkeit ohne unterstützende Anwendung | keine Anwendung die Fähigkeit „unterstützt“ | mittel |
| 3. Anwendung ohne unterstützte Fähigkeit | die Anwendung keine Fähigkeit „unterstützt“ | niedrig |
| 4. Element ohne jede Beziehung | das Element mit nichts verbunden ist; Vorhaben zählen hier nicht, für sie gibt es die Arten 11 und 12 | niedrig |
| 5. Konflikt zwischen Quellen | Quellen für ein Feld verschiedene Werte liefern | niedrig |
| 6. Anwendung ohne Verantwortlichen | das Feld „Verantwortlich“ leer ist | niedrig |
| 7. Gültigkeit abgelaufen, aber noch aktiv | „Gültig bis“ vorbei ist, der Status aber noch „Aktiv“ oder „Auslaufend“ lautet | niedrig |
| 8. Fähigkeit ohne ausführende Organisationseinheit | keine Organisationseinheit die Fähigkeit oder eine übergeordnete Fähigkeit „führt aus“; nur, wenn es überhaupt Organisationseinheiten gibt | niedrig |
| 9. Ring in einer Hierarchie | Elemente über „ist Teil von“ im Kreis verbunden sind („Vertrieb › Innendienst › Vertrieb“); neue Ringe lehnt das Programm ab, das kommt nur in übernommenen alten Daten vor | mittel |
| 10. Vorhaben überfällig | das Ende des Vorhabens vorbei ist, der Status aber noch „geplant“ oder „in Umsetzung“ lautet; das Zielbild zählt es dann schon als erfolgt | niedrig |
| 11. Vorhaben ohne Ziel | das Vorhaben keinem Ziel „dient“ | niedrig |
| 12. Vorhaben ohne betroffenes Element | das Vorhaben kein Element „betrifft“ und darum nicht im Zielbild wirkt | niedrig |
| 13. Abhängigkeit zwischen Vorhaben widersprüchlich | ein Vorhaben „hängt ab von“ einem anderen, aber vor dessen Ende endet, oder die Voraussetzung „zurückgestellt“ ist; endet beides am selben Tag oder fehlt ein Ende, ist das kein Widerspruch | mittel |
| 14. Treiber ohne Ziel | ein Treiber (Strategie-Element mit Typ „Treiber“) zu keinem Ziel „trägt bei zu“; als Ziel zählt ein Strategie-Element mit Typ „Ziel“ oder ohne Typ; Treiber und Ziele „Außer Betrieb“ zählen nicht | niedrig |
| 15. Ziel ohne Stakeholder | kein Stakeholder und keine Organisationseinheit „hat Anliegen“ an dem Ziel, weder direkt noch über einen Treiber oder ein untergeordnetes Ziel, das zu ihm „trägt bei zu“ (über beliebig viele Stufen); als Ziel zählt ein Strategie-Element mit Typ „Ziel“ oder ohne Typ; Stakeholder, Organisationseinheiten, Treiber und Ziele „Außer Betrieb“ zählen nicht; erst ab dem ersten Anliegen | niedrig |
| 16. Eliminieren ohne Vorhaben | die Portfolio-Entscheidung „eliminieren“ lautet, aber kein Vorhaben die Anwendung mit „außer Betrieb“ oder „löst ab“ betrifft; Vorhaben ohne Ende oder zurückgestellte zählen nicht | mittel |
| 17. Migrieren ohne Nachfolger | die Portfolio-Entscheidung „migrieren“ lautet, aber weder ein Nachfolger da ist oder einen Termin hat noch ein Vorhaben die Anwendung mit „löst ab“ betrifft; „ändert“ genügt nicht | mittel |
| 18. Entscheidung weicht vom Vorschlag ab | Entscheidung und Vorschlag des Programms verschieden sind und die Begründung der Bewertung fehlt | niedrig |
| 19. Bewertung widerspricht den Fakten | die Technische Qualität 3 oder 4 ist, der Support aber ohne rechtzeitigen Nachfolger abgelaufen ist oder der Lebenszyklus „Auslaufend“ lautet; eine Begründung ändert daran nichts | niedrig |
| 20. Anwendung nicht vollständig bewertet | Fachlicher Wert, Technische Qualität oder beide fehlen; Anwendungen „In Planung“ zählen nicht | niedrig |

Die Arten 10 bis 13 prüfen die Planung, nur im Ist-Stand von heute. Zurückgestellte und abgeschlossene Vorhaben zählen bei 11 bis 13 nicht; bei 13 kommt es auf das abhängige Vorhaben an. Je Abhängigkeit gibt es höchstens einen Eintrag. Ein neuer Widerspruch erscheint auch in der Folgenvorschau unter „Lücken heute“ (siehe [Roadmap und Vorhaben](#roadmap-und-vorhaben)). Beispiel bei Nordwind: Mit „+ hängt ab von“ in der Roadmap (siehe „[Abhängigkeiten zwischen Vorhaben](#abhängigkeiten-zwischen-vorhaben)“) oder im Seitenfenster von „Serverhardware Werk Bielefeld erneuern“ (Ende 30.06.2027) eine Beziehung „hängt ab von“ zu „Einführung neues ERP“ (Ende 31.12.2027) anlegen; Art 13 meldet dann „Endet 30.06.2027, vor seiner Voraussetzung „Einführung neues ERP“ (V-001, Ende 31.12.2027)“.

Solange es keine Organisationseinheiten gibt, fehlen die Arten 8 und 9 auf der Seite ganz; sie erscheinen, sobald die erste Organisationseinheit angelegt oder eingelesen ist. Einen Ring zwischen Fähigkeiten aus alten Daten zeigt Art 9 trotzdem immer an. Ebenso fehlt Art 14, solange es keinen Treiber gibt. Art 14 prüft nur den Ist-Stand von heute; ein Treiber ganz ohne Beziehung steht zusätzlich bei Art 4. Die Hauptdatei von Nordwind enthält keine Treiber; mit `nordwind-stakeholder.xlsx` meldet Art 14 „Neue Datenschutzvorschrift“ mit dem Hinweis „Trägt zu keinem Ziel bei“ (siehe „[Treiber und Ziele](#treiber-und-ziele)“). Art 15 fehlt, solange es kein Anliegen gibt; sie erscheint erst ab dem ersten Anliegen. Dafür zählt jedes Anliegen, auch das eines Stakeholders „Außer Betrieb“: Hat nur ein solcher Stakeholder ein Anliegen, steht jedes Ziel bei Art 15. Art 15 prüft nur den Ist-Stand von heute und nennt beim Ziel „Niemand hat ein Anliegen an diesem Ziel“; Beispiele unter „[Stakeholder und Anliegen](#stakeholder-und-anliegen)“.

Die Arten 16 bis 20 gehören zum [Portfolio](#portfolio) und prüfen nur den Ist-Stand von heute. Sie fehlen auf der Seite, solange keine Anwendung bewertet ist; eine Entscheidung allein genügt nicht. Ab der ersten Bewertung nennt Art 20 alle Anwendungen, denen noch etwas fehlt, auch die ganz ohne Bewertung. Auf der Landkarte setzen diese Arten kein ⚠. Bei Nordwind kommen die Arten 16 bis 19 je einmal vor, siehe „[Beispiel: das Portfolio von Nordwind](#beispiel-das-portfolio-von-nordwind)“. Art 20 bleibt leer, weil alle neun Anwendungen bewertet sind; leert man bei „TravelEasy Reisekosten“ den Fachlichen Wert, meldet sie „Es fehlt: Fachlicher Wert“.

Bei Art 1 zählt für IT-Systeme und Hardware die geerbte Kritikalität, wenn kein eigener Wert eingetragen ist. Der Eintrag nennt dann die Herkunft. Gibt es Organisationseinheiten, nennt er am Ende die obersten Einheiten, die das Element nutzen (Untereinheiten zählen bei ihrer Einheit), etwa „… kein Nachfolger. Genutzt von: Finanzen, Produktion, Vertrieb“. Derselbe Text steht beim ⚠ auf der Landkarte und im Seitenfenster. Der Schweregrad hängt nicht von der Zahl der Organisationseinheiten ab. Elemente „Außer Betrieb“ werden nicht geprüft.

**Nordwind am 07.11.2026 (Vorlauf 12 Monate), mit beiden Quellen, als Administrator geladen:** 12 Lücken, davon 5 mittel und 7 niedrig.

- Art 1: ProFab ERP (Support bis 31.12.2026) und APP01 (bis 12.01.2027), beide mittel, weil der Support noch nicht abgelaufen ist.
- Art 2: „Prozessverbesserung“ wird von keiner Anwendung unterstützt.
- Art 3 und 4: „TravelEasy Reisekosten“ hat gar keine Beziehung.
- Art 5: die beiden Widersprüche aus dem Monitoring-Import bei ProFab ERP und APP01.
- Art 11: „Serverhardware Werk Bielefeld erneuern“ dient keinem Ziel. „Webshop-Relaunch“ (zurückgestellt) und „Cloud-Backup einführen“ (abgeschlossen) zählen nicht.
- Art 16 bis 19: TravelEasy Reisekosten und ShopWerk Webshop (mittel), CloudOffice 365 und ArchivPro (niedrig), erklärt unter „[Beispiel: das Portfolio von Nordwind](#beispiel-das-portfolio-von-nordwind)“.

**Mit den Organisationseinheiten** (`nordwind-fachbereiche.xlsx` dazu eingelesen) ändert sich das Bild: TravelEasy wird jetzt von drei Einheiten direkt genutzt und fällt bei Art 4 heraus. Neu ist Art 8 mit „Prozessverbesserung: Keine Organisationseinheit führt sie aus (auch keine übergeordnete Fähigkeit)“. Angebotserstellung fehlt dort, weil der Vertrieb die übergeordnete Fähigkeit „Vertrieb“ ausführt. Art 1 nennt bei ProFab ERP „Genutzt von: Finanzen, Produktion, Vertrieb“ und bei APP01 „Genutzt von: Finanzen, Geschäftsführung, Produktion, Vertrieb“.

**Mit Treibern und Stakeholdern** (`nordwind-stakeholder.xlsx` dazu eingelesen) kommen zwei Lücken dazu, zusammen 14, davon 5 mittel und 9 niedrig: Art 14 mit „Neue Datenschutzvorschrift: Trägt zu keinem Ziel bei“ und Art 15 mit „Durchgängige digitale Auftragsabwicklung: Niemand hat ein Anliegen an diesem Ziel“. Alle neuen Elemente haben eine Beziehung, Art 4 bleibt also gleich.

Ab Februar 2027 sind beide Supports abgelaufen. Dann wird APP01 „hoch“, weil es geschäftskritische Anwendungen trägt, obwohl bei APP01 selbst keine Kritikalität eingetragen ist. Der Stichtag der Lückenanalyse ist in der Oberfläche nicht einstellbar, es gilt immer heute; wer die Beispieldaten später einliest, sieht deshalb andere Schweregrade als oben.

## Portfolio

Die Seite **Portfolio** ordnet die Anwendungen nach Fachlichem Wert und Technischer Qualität und zeigt, was mit ihnen geschehen soll. Woher die Angaben kommen, steht unter [Anwendungen für das Portfolio bewerten](daten-pflegen-und-importieren.md#anwendungen-für-das-portfolio-bewerten). Anwendungen „Außer Betrieb“ fehlen hier.

### Matrix, Liste und Filter

**Die Matrix** hat vier Felder: „migrieren“ (Wert hoch, Qualität niedrig), „investieren“ (beides hoch), „eliminieren“ (beides niedrig) und „tolerieren“ (Wert niedrig, Qualität hoch). Die vier Felder folgen dem verbreiteten TIME-Modell (Tolerate, Invest, Migrate, Eliminate). Jedes Feld ist noch einmal nach den einzelnen Stufen geteilt.

- Eine Kachel mit **durchgezogenem Rand** hat eine eingetragene Entscheidung, eine mit **gestricheltem Rand** nur den Vorschlag des Programms.
- Der Ort der Kachel folgt immer den beiden Bewertungen, die Farbe der Entscheidung. Weicht sie vom Vorschlag ab, steht sie zusätzlich auf der Kachel, bei Nordwind zum Beispiel „→ eliminieren“ bei ArchivPro.
- **⚠** heißt: Es gibt eine Lücke oder einen Hinweis, etwa eine Abweichung ohne Begründung oder eine Entscheidung ohne Vorhaben. Der Text steht in der Liste und beim Überfahren mit der Maus.
- Ein Klick öffnet das Seitenfenster mit dem Bereich „Portfolio“; die Matrix bleibt stehen.
- Je Stufe erscheinen höchstens zwölf Kacheln. „und 5 weitere“ springt zur ersten übrigen Anwendung in der Liste.

Unter der Matrix steht, wie viele Anwendungen noch nicht bewertet sind; **anzeigen** listet sie auf.

**Die Liste** zeigt je Anwendung beide Bewertungen, Entscheidung, Vorschlag, die umsetzenden Vorhaben und die Hinweise. Lücken stehen dort mit ihrem Schweregrad, dieselben wie bei den Arten 16 bis 20 der [Lückenanalyse](#lückenanalyse); im Zielbild gibt es nur Hinweise. Ein Klick auf eine Überschrift sortiert, ein zweiter kehrt die Reihenfolge um; leere Einträge stehen immer am Ende. „noch kein Vorhaben“ bei „investieren“ heißt: Die Entscheidung ist eingetragen, aber nichts setzt sie um. Das ist nur ein Hinweis, keine Lücke. Ein Klick auf die Kennung unter „Umgesetzt durch“ öffnet das Vorhaben im Seitenfenster.

**Filter:** „Anzeigen“ wählt alle Anwendungen, solche ohne Bewertung, ohne Entscheidung, mit Hinweis oder mit Lücke. Ansicht, Stichtag, Verantwortlich, Organisationseinheit, Lebenszyklus, „Nur meine Elemente“ und Vorlauf Support sind dieselben wie in der Landkarte und gelten für beide Seiten. Im Zielbild fehlen Anwendungen, die bis zum Stichtag entfallen; die Bewertungen sind immer die von heute. Ist in der Landkarte „Änderungen bis Stichtag“ gewählt, zeigt das Portfolio das Zielbild zu diesem Tag.

Auf schmalen Bildschirmen zeigt die Matrix nur die vier Felder, die Stufen stehen dann auf der Kachel („4/2“ heißt Wert 4, Qualität 2).

### Beispiel: das Portfolio von Nordwind

In den Beispieldaten sind alle neun Anwendungen bewertet und entschieden. Das Beispiel setzt voraus, dass Nordwind als Administrator geladen wurde; als Architekt bleiben die Entscheidungen leer (Hinweis in der Vorschau).

1. **Die Matrix lesen.** Auf **Portfolio** klicken. Im Feld „migrieren“ liegen ProFab ERP und ShopWerk Webshop: fachlich wichtig, technisch schwach. Im Feld „investieren“ liegen SalesPilot CRM, FertigPlus MES, FinBook Buchhaltung, DocuFlow DMS und CloudOffice 365. FinBook und CloudOffice tragen den Zusatz „→ tolerieren“, denn Nordwind hat anders entschieden, als das Programm vorschlägt. Im Feld „eliminieren“ liegt TravelEasy Reisekosten, im Feld „tolerieren“ nur ArchivPro mit dem Zusatz „→ eliminieren“.
2. **Eine Anwendung ansehen.** Auf die Kachel „TravelEasy Reisekosten“ klicken. Im Seitenfenster stehen unter „Portfolio“ beide Bewertungen (2 und 2), die Entscheidung „eliminieren“ und die Begründung „Insellösung ohne Schnittstelle; Reisekosten sollen in die Buchhaltung.“ Darunter folgen Vorschlag, Lücke und Anhaltspunkte, etwa „Kritikalität: unkritisch“ und „unterstützt keine Fähigkeit“.
3. **Die Entscheidungen auf der Landkarte sehen.** Auf der Landkarte „Farbe nach“ auf „Portfolio-Entscheidung“ stellen. Jede Anwendung zeigt die Farbe ihrer Entscheidung; schraffiert ist keine, weil alle entschieden sind.
4. **Die Lücken lesen.** Im Portfolio „Anzeigen“ auf „mit Lücke“ stellen oder die Seite **Lücken** öffnen. Vier Anwendungen bleiben übrig:
   - **TravelEasy Reisekosten** (Art 16, mittel): soll weg, aber kein Vorhaben schaltet sie ab.
   - **ShopWerk Webshop** (Art 17, mittel): soll auf eine neue Grundlage, aber nichts löst ihn ab. „Einführung neues ERP“ ändert ihn nur, und „Webshop-Relaunch“ ist zurückgestellt.
   - **CloudOffice 365** (Art 18, niedrig): „tolerieren“ statt „investieren“, ohne Begründung. FinBook weicht genauso ab, hat aber eine Begründung und fehlt deshalb hier.
   - **ArchivPro (Altsystem)** (Art 19, niedrig): Technische Qualität 3, obwohl der Lebenszyklus „Auslaufend“ lautet. Hier lohnt es sich, die Bewertung zu prüfen.
5. **Eine Entscheidung umsetzen.** Bei TravelEasy im Seitenfenster **Vorhaben anlegen** klicken. „betrifft“ und die Wirkung „außer Betrieb“ sind vorbelegt. Als Name „TravelEasy ablösen“, als Beginn den 01.07.2027 und als Ende den 30.09.2027 eintragen, dann **Anlegen**. Die Lücke der Art 16 ist weg, bei TravelEasy steht „Umgesetzt durch“ mit dem neuen Vorhaben, und in der Roadmap gibt es einen Balken mehr.
6. **Eine Abweichung begründen.** Bei CloudOffice 365 als Begründung der Bewertung „Reicht für den Bedarf, kein Ausbau geplant“ eintragen. Die Lücke der Art 18 ist weg; dort steht jetzt „Weicht vom Vorschlag ab, begründet.“

SalesPilot CRM und FertigPlus MES sollen ausgebaut werden, haben aber noch kein Vorhaben. In der Liste steht deshalb „noch kein Vorhaben“. Das ist ein Hinweis, keine Lücke. Bei ProFab ERP, DocuFlow DMS und ArchivPro nennt die Spalte „Umgesetzt durch“ das passende Vorhaben.

## Abhängigkeiten

Die Seite **Abhängigkeiten** zeigt die Kette von einem Element aus. Das Startelement steht links, rechts folgen Spalten „Stufe 1“, „Stufe 2“, „Stufe 3“.

### Zwei Fragen

- **„Was ist betroffen, wenn das ausfällt?“** (Standard) geht nach oben: vom Server zu den Anwendungen, von den Anwendungen zu den Fähigkeiten, von dort zu den Zielen.
- **„Wovon hängt das Element ab?“** geht nach unten: von der Anwendung zum IT-System, zur Hardware und zum Standort.

Datenaustausch und „hängt ab von“ zählen in beiden Fragen mit, denn fällt ein Partner aus, ist auch der andere betroffen. Organisationseinheiten hängen an „führt aus“ und „nutzt“: Fällt eine Fähigkeit oder Anwendung aus, ist die Organisationseinheit betroffen, über „ist Teil von“ auch die übergeordnete. Umgekehrt zeigt „Wovon hängt das Element ab?“ bei einer Organisationseinheit ihre Fähigkeiten, Anwendungen und die Technik darunter. „verarbeitet“, „löst ab“, „betrifft“ und „dient“ zählen nicht als Abhängigkeit, ebenso wenig „hängt ab von“, sobald ein Vorhaben beteiligt ist: Vorhaben fallen nicht aus.

**Beispiel Nordwind, APP01 fällt aus:** Stufe 1 sind die vier Anwendungen darauf (ProFab ERP, ShopWerk Webshop, FertigPlus MES, FinBook Buchhaltung). Stufe 2 sind deren Fähigkeiten und Datenpartner, Stufe 3 die Ziele. Die Zusammenfassung lautet: „Betroffen, wenn „APP01 Anwendungsserver“ ausfällt: 2 Ziele, 7 Fähigkeiten, 6 Anwendungen, 3 Vorhaben“. Die drei Vorhaben sind die, die gezeigte Elemente betreffen; ein Klick darauf öffnet ihr Seitenfenster. Gibt es Organisationseinheiten, stehen sie in der Zusammenfassung zuerst, weil „Wen trifft es?“ meist die erste Frage ist: Mit `nordwind-fachbereiche.xlsx` lautet sie „5 Organisationseinheiten, 2 Ziele, 7 Fähigkeiten, 6 Anwendungen, 3 Vorhaben“. Bei Tiefe 3 fehlt noch die IT; sie hängt über einen Datenaustausch und „Zusammenarbeit und Kommunikation“ erst in Stufe 4 daran, mit Tiefe 4 lautet die Zusammenfassung „6 Organisationseinheiten, …“.

**Beispiel ProFab ERP, wovon hängt es ab:** 5 Anwendungen (über Datenaustausch), 4 IT-Systeme, 3 Hardware und 1 Standort. Darunter steht „1 weiteres Element liegt jenseits von Stufe 3“.

### Tiefe

Standard sind 3 Stufen, einstellbar von 1 bis 10. Gibt es weitere Elemente, nennt ein Hinweis ihre Zahl; „Tiefe erhöhen“ zeigt eine Stufe mehr. Jedes Element erscheint nur einmal, in der Stufe, in der es zuerst erreicht wird. Kreisläufe stören nicht.

### Darstellung und Bedienung

- Die Kacheln sehen aus wie in der Landkarte, mit denselben Farbmodi und Zeichen.
- Linien haben einen Pfeil in Richtung der Beziehung. Treffen mehrere Pfeile auf denselben Rand einer Kachel, stehen sie nebeneinander. Überfahren hebt die Linien einer Kachel hervor.
- Klick öffnet das Seitenfenster, Doppelklick macht die Kachel zum neuen Startelement.

### Filter

Ansicht, Stichtag, „Zielbild nach …“ mit Planständen und Vorhaben, „Nächste Änderung“, Verantwortliche, Organisationseinheit und Lebenszyklus sind dieselben wie in der Landkarte und werden mit ihr abgeglichen. Steht die Landkarte auf „Änderungen bis Stichtag“, zeigen die Abhängigkeiten das Zielbild zum Stichtag.

- Die **Ansicht** (Ist-Stand oder Zielbild zum Stichtag) bestimmt, welche Elemente es überhaupt gibt, im Zielbild mit der Wirkung der Vorhaben. Was es zum Stichtag nicht gibt, unterbricht die Kette. Beispiel: Im Zielbild zum 01.01.2028 fehlt ProFab ERP bei „APP01 fällt aus“, und mit ihm die Fähigkeiten und Datenpartner, die nur über das ERP betroffen waren. Die Zusammenfassung lautet dann „2 Ziele, 3 Fähigkeiten, 3 Anwendungen, 2 Vorhaben“ statt „2 Ziele, 7 Fähigkeiten, 6 Anwendungen, 3 Vorhaben“.
- **Verantwortlich**, **Organisationseinheit** und **Lebenszyklus** blenden nur aus; die Kette läuft durch die ausgeblendeten Elemente hindurch. Die Zahl der ausgeblendeten Elemente wird genannt.

### Einstieg

- über den Menüpunkt „Abhängigkeiten“ und das Suchfeld unter „Startelement“: Namen oder Kennung eintippen, Groß- und Kleinschreibung egal; Treffer nach Elementart gruppiert, höchstens 50, darüber die Auswahl „Elementtyp“. Pfeiltasten und Enter wählen, Escape leert die Suche. Danach steht das Startelement oben als Text; **Anderes Element** öffnet die Suche wieder, **Abbrechen** bleibt beim bisherigen,
- aus dem Seitenfenster unter „Werkzeuge“ mit „Auswirkung zeigen“ oder „Abhängigkeiten zeigen“,
- aus der Lückenanalyse mit „Auswirkung zeigen“ je Eintrag.

Hat ein Element keine Beziehungen, zeigt die Seite nur das Startelement und einen Hinweis.
