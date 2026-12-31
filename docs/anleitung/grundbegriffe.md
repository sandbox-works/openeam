# Grundbegriffe

[Übersicht der Anleitung](../anleitung.md)

## Wofür das Werkzeug da ist

OpenEAM zeigt auf einen Blick, welche Ziele, Fähigkeiten, Anwendungen, Server und Geräte es in einem Unternehmen gibt und wie sie zusammenhängen. Sie hilft bei Fragen wie:

- Was haben wir, und wofür brauchen wir es?
- Wo gibt es Handlungsbedarf, zum Beispiel weil der Support eines Systems ausläuft?
- Was fällt aus, wenn ein Server ausfällt?
- Was ist geplant, und was ändert sich dadurch?

Die Daten kommen aus Excel- oder CSV-Listen, die man ohnehin pflegt, und lassen sich in der Oberfläche ergänzen. Das Programm läuft auf dem eigenen Rechner oder, mit HTTPS, im Firmennetz, immer mit Anmeldung. Es ist zum Ausprobieren gedacht.

## Grundidee

### Fünf Schichten

Alles, was die Landkarte kennt, ist ein **Element**. Jedes Element gehört zu einer von fünf Schichten. Jede Schicht stützt die darüber:

| Schicht | Was steht dort | Beispiel bei Nordwind |
|---|---|---|
| Strategie | Ziele des Unternehmens und ihre Treiber | „Lieferzeiten um 20 % senken“ |
| Fähigkeiten | Was das Unternehmen können muss | „Auftragsabwicklung“, „Fertigung und Montage“ |
| Anwendungssysteme | Software, die eine Fähigkeit unterstützt | „ProFab ERP“, „FinBook Buchhaltung“ |
| IT-Systeme | Server, Datenbanken, Plattformen, auf denen Anwendungen laufen | „APP01 Anwendungsserver“, „Virtualisierungscluster“ |
| Hardware | Geräte darunter | „Server Werk 1“, „Core-Switch Werk“ |

Dazu kommen vier Elementarten, die nicht als eigene Schicht in der Landkarte stehen, aber Angaben liefern:

- **Standorte**, zum Beispiel „Serverraum Werk Bielefeld“ oder „Cloud-Region Deutschland“. Nach ihnen werden IT-Systeme und Hardware in der Landkarte gruppiert.
- **Datenobjekte**, zum Beispiel „Kundenstammdaten“ oder „Finanzbuchungen“, mit ihrem Schutzbedarf.
- **Vorhaben**, also geplante Veränderungen, zum Beispiel „Einführung neues ERP“.
- **Organisationseinheiten**, zum Beispiel „Vertrieb“ und darunter „Innendienst“. Eine Organisationseinheit **führt** Fähigkeiten **aus**; in Ausnahmefällen **nutzt** sie eine Anwendung direkt, etwa die Zeiterfassung. Untereinheiten hängen mit „ist Teil von“ an der übergeordneten Einheit. Organisationseinheiten erreicht man über die Beziehungen im Seitenfenster einer Fähigkeit oder Anwendung („wird ausgeführt von …“, „wird genutzt von …“).

Auch Stakeholder, zum Beispiel „Kunden“ oder „Betriebsrat“, haben keine eigene Schicht. Sie stehen in der Strategie-Zeile der Landkarte, in einer eigenen Reihe über Treibern und Zielen, sobald es einen gibt (siehe „[Stakeholder und Anliegen](landkarte-und-roadmap.md#stakeholder-und-anliegen)“).

### Kennung

Jedes Element hat eine eindeutige **Kennung**, bei Nordwind etwa A-001 für ProFab ERP oder I-002 für APP01. Über die Kennung erkennt das Programm ein Element beim nächsten Import wieder, statt es doppelt anzulegen. Sie lässt sich nach dem Anlegen nicht mehr ändern.

### Beziehungen

Beziehungen verbinden zwei Elemente und haben eine Richtung. Bei Nordwind zum Beispiel:

- „ProFab ERP **unterstützt** Auftragsabwicklung“
- „ProFab ERP **läuft auf** APP01 Anwendungsserver“
- „Server Werk 1 **befindet sich in** Serverraum Werk Bielefeld“
- „ProFab ERP **tauscht Daten aus mit** FinBook Buchhaltung“
- „Einführung neues ERP **betrifft** ProFab ERP“ (mit der Wirkung „löst ab“)

Nicht jede Beziehung passt zwischen alle Elementarten. Hardware kann zum Beispiel keine Fähigkeit unterstützen. Das Programm lässt nur sinnvolle Kombinationen zu; welche das sind, steht im nächsten Abschnitt „Beziehungen je Elementart“.

Beim Anlegen nennt das Programm je Art einen Satz mit beiden Namen und erklärt, was er bedeutet und ob er für „Auswirkung zeigen“ zählt (siehe „[Beziehung anlegen und löschen](daten-pflegen-und-importieren.md#beziehung-anlegen-und-löschen)“). „hängt ab von“ heißt dort „Allgemeine Abhängigkeit“: Sie passt fast immer, deshalb nur wählen, wenn keine genauere Art passt.

„ist Teil von“ baut eine Hierarchie, bei Fähigkeiten wie bei Organisationseinheiten. Ein Ring darin ist nicht möglich: Ist „Innendienst“ Teil von „Vertrieb“, kann „Vertrieb“ nicht Teil von „Innendienst“ werden, auch nicht über Zwischenstufen. Ein Element kann aber Teil von mehreren übergeordneten sein.

### Beziehungen je Elementart

<!-- generated: relationship overview (go test -run TestGuideRelationTable . -args -write-guide) -->

Die folgende Übersicht ist aus dem Programm erzeugt. Sie nennt je Elementart alle Beziehungen, die das Programm erlaubt. **A** ist ein Element dieser Art, **B** das andere Element. „Allgemeine Abhängigkeit“ steht jeweils zuletzt: Sie passt fast immer, deshalb nur wählen, wenn keine genauere Art passt.

**Strategie**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A trägt bei zu B | Strategie | A hilft, das Ziel B zu erreichen. |
| A erhält Beitrag von B | Strategie, Fähigkeiten | B hilft, das Ziel A zu erreichen. |
| A löst ab B | Strategie | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Strategie | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Strategie | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Strategie | A besteht aus mehreren Teilen, einer davon ist B. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A wird bedient durch B | Vorhaben | Das Vorhaben B soll helfen, das Ziel A zu erreichen. |
| A ist Anliegen von B | Organisationseinheiten, Stakeholder | A ist für B wichtig; B hat daran ein Anliegen. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**Fähigkeiten**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A wird unterstützt von B | Anwendungssysteme | Die Fähigkeit A wird mit Hilfe von B erledigt. |
| A trägt bei zu B | Strategie | A hilft, das Ziel B zu erreichen. |
| A löst ab B | Fähigkeiten | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Fähigkeiten | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Fähigkeiten | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Fähigkeiten | A besteht aus mehreren Teilen, einer davon ist B. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A wird ausgeführt von B | Organisationseinheiten | A wird von der Organisationseinheit B erledigt. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**Anwendungssysteme**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A unterstützt B | Fähigkeiten | A wird gebraucht, damit die Fähigkeit B erledigt werden kann. |
| A läuft auf B | IT-Systeme | A braucht B, um zu laufen, etwa ein Programm auf einem Server oder ein Server auf einer Hardware. |
| A tauscht Daten aus mit B | Anwendungssysteme | A und B tauschen über eine Schnittstelle Daten aus. In welche Richtung, steht im Feld „Richtung“. |
| A löst ab B | Anwendungssysteme | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Anwendungssysteme | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Anwendungssysteme | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Anwendungssysteme | A besteht aus mehreren Teilen, einer davon ist B. |
| A verarbeitet B | Datenobjekte | A legt die Daten B an, liest, ändert oder speichert sie. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A wird genutzt von B | Organisationseinheiten | Die Organisationseinheit B arbeitet direkt mit A, auch ohne eine Fähigkeit dazwischen. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**IT-Systeme**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A läuft auf B | IT-Systeme, Hardware | A braucht B, um zu laufen, etwa ein Programm auf einem Server oder ein Server auf einer Hardware. |
| A trägt B | Anwendungssysteme, IT-Systeme | B läuft auf A; A stellt den Betrieb dafür bereit. |
| A löst ab B | IT-Systeme | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | IT-Systeme | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | IT-Systeme | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | IT-Systeme | A besteht aus mehreren Teilen, einer davon ist B. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A befindet sich in B | Standorte | A steht am Standort B, etwa in einem Serverraum oder Rechenzentrum. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**Hardware**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A trägt B | IT-Systeme | B läuft auf A; A stellt den Betrieb dafür bereit. |
| A löst ab B | Hardware | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Hardware | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Hardware | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Hardware | A besteht aus mehreren Teilen, einer davon ist B. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A befindet sich in B | Standorte | A steht am Standort B, etwa in einem Serverraum oder Rechenzentrum. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**Organisationseinheiten**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A löst ab B | Organisationseinheiten | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Organisationseinheiten | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Organisationseinheiten | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Organisationseinheiten | A besteht aus mehreren Teilen, einer davon ist B. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A führt aus B | Fähigkeiten | Die Organisationseinheit A erledigt die Aufgabe B. |
| A nutzt B | Anwendungssysteme | Die Organisationseinheit A arbeitet direkt mit B, auch ohne eine Fähigkeit dazwischen. |
| A hat Anliegen B | Strategie | B ist für A wichtig; A hat daran ein Anliegen. |

**Stakeholder**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A löst ab B | Stakeholder | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Stakeholder | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Stakeholder | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Stakeholder | A besteht aus mehreren Teilen, einer davon ist B. |
| A hat Anliegen B | Strategie | B ist für A wichtig; A hat daran ein Anliegen. |

**Vorhaben**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A dient B | Strategie | Das Vorhaben A soll helfen, das Ziel B zu erreichen. Am Ziel selbst ändert es nichts. |
| A löst ab B | Vorhaben | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Vorhaben | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Vorhaben | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Vorhaben | A besteht aus mehreren Teilen, einer davon ist B. |
| A betrifft B | alle Elementarten außer Stakeholder | Das Vorhaben A ändert B. Wie, steht im Feld „Wirkung“: neu, ändert, löst ab oder außer Betrieb. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**Standorte**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A löst ab B | Standorte | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Standorte | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Standorte | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Standorte | A besteht aus mehreren Teilen, einer davon ist B. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| A beherbergt B | IT-Systeme, Hardware | B steht am Standort A. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

**Datenobjekte**

| Beziehung | Elementart von B | Bedeutung |
|---|---|---|
| A löst ab B | Datenobjekte | A ist der Nachfolger und ersetzt B. |
| A wird abgelöst von B | Datenobjekte | A wird durch den Nachfolger B ersetzt. |
| A ist Teil von B | Datenobjekte | A ist ein Teil von B; B ist das übergeordnete Element. |
| A besteht aus B | Datenobjekte | A besteht aus mehreren Teilen, einer davon ist B. |
| A wird verarbeitet von B | Anwendungssysteme | Die Daten A werden in B angelegt, gelesen, geändert oder gespeichert. |
| A betroffen von Vorhaben B | Vorhaben | A wird durch das Vorhaben B geändert; wie, steht im Feld „Wirkung“. |
| Allgemeine Abhängigkeit: A hängt ab von B | alle Elementarten außer Organisationseinheiten und Stakeholder | A braucht B. Nur wählen, wenn keine genauere Art passt. |
| Allgemeine Abhängigkeit: A wird benötigt von B | alle Elementarten außer Organisationseinheiten und Stakeholder | B braucht A. Nur wählen, wenn keine genauere Art passt. |

<!-- end of the generated relationship overview -->

### Quellen

Jede Angabe merkt sich, woher sie stammt: aus welcher Datei (der **Quelle**) und wann. Jede Quelle hat eine **Priorität** von 1 bis 100. Widersprechen sich zwei Quellen, gilt die mit der höheren Priorität, der andere Wert bleibt sichtbar (siehe [Mehrere Quellen und Widersprüche](daten-pflegen-und-importieren.md#mehrere-quellen-und-widersprüche)). Was Sie in der Oberfläche eintragen, zählt als eigene Quelle „manuell“.

### Vorhaben

Ein Vorhaben hat einen Status (geplant, in Umsetzung, abgeschlossen, zurückgestellt), einen Beginn und ein Ende. Es **betrifft** Elemente, jeweils mit einer Wirkung: neu, ändert, löst ab oder außer Betrieb. Und es **dient** einem Ziel. Die Strategie-Schicht enthält nur Ziele und ihre Treiber (siehe „[Treiber und Ziele](landkarte-und-roadmap.md#treiber-und-ziele)“); Projekte und Initiativen sind immer Vorhaben.

### Alle Felder im Überblick

Welche Felder jede Elementart hat, welche Werte eine Auswahl erlaubt, welche Beziehungen zwischen welchen Arten möglich sind und wie das Programm die berechneten Angaben ermittelt, steht vollständig in der Referenz [Datenmodell](../datenmodell.md). Kurz:

| Elementart | Kennung | Wofür |
|---|---|---|
| Strategie | S- | Ziele des Unternehmens und ihre Treiber, mit Priorität; das Feld „Typ“ sagt „Ziel“ oder „Treiber“, leer gilt als Ziel. |
| Fähigkeiten | F- | Was das Unternehmen können muss, mit Reifegrad, strategischer Bedeutung und Hierarchie. |
| Anwendungssysteme | A- | Software mit Zweck, Hersteller, Version, Kritikalität und Support-Terminen. |
| IT-Systeme | I- | Server, Datenbanken und Plattformen mit Betriebssystem, Umgebung und Support-Terminen. |
| Hardware | H- | Geräte mit Modell, Seriennummer, Anschaffung und Garantie. |
| Stakeholder | SH- | Gruppen mit einem Anliegen an der Strategie, mit Stakeholder-Art (intern oder extern) und Lebenszyklus; das Anliegen ist die Beziehung „hat Anliegen“ zu einem Ziel oder Treiber. |
| Organisationseinheiten | FB- | Abteilungen und andere Teile der Organisation mit Kürzel und Leitung. |
| Vorhaben | V- | Geplante Veränderungen mit Status, Beginn, Ende und ADM-Phase. |
| Standorte | L- | Rechenzentren, Cloud-Regionen und Büros mit Betreiber. |
| Datenobjekte | D- | Daten mit Datenklasse, Schutzbedarf und Aufbewahrungsdauer. |

Pflicht sind nur Kennung und Name. Alle übrigen Felder sind freiwillig; jedes lässt sich importieren und von Hand ändern. Betriebsart, Schutzbedarf einer Anwendung, Standort, „Genutzt von“, Handlungsbedarf und die vererbte Kritikalität rechnet das Programm selbst (siehe „[Berechnete Angaben](landkarte-und-roadmap.md#berechnete-angaben)“).

### Glossar

Die wichtigsten Begriffe, so wie sie in der Oberfläche stehen:

- **Element:** ein Eintrag der Landschaft, etwa eine Anwendung oder ein Server. Jedes hat eine Elementart (Ziel, Fähigkeit, Anwendung, IT-System, Hardware, Standort, Datenobjekt, Organisationseinheit, Stakeholder, Vorhaben) und eine Kennung.
- **Kennung:** der feste Schlüssel eines Elements, etwa `A-001`. Über sie erkennt ein Import ein Element wieder.
- **Beziehung:** eine gerichtete Verbindung zwischen zwei Elementen mit einem Typ, etwa „läuft auf“ oder „unterstützt“.
- **Ziel:** etwas, das das Unternehmen erreichen will; die oberste Schicht der Landkarte. Ein **Treiber** ist ein Anlass von außen oder innen, der zu einem Ziel beiträgt.
- **Fähigkeit:** etwas, das das Unternehmen können muss, unabhängig davon, mit welcher Anwendung, etwa „Auftragsabwicklung“.
- **Anwendung** (Anwendungssystem): Software, mit der Menschen arbeiten, etwa ein ERP-System.
- **IT-System:** Server, Datenbanken und Plattformen, auf denen Anwendungen laufen. **Hardware:** die Geräte darunter.
- **Organisationseinheit:** ein Teil des Unternehmens, etwa der Vertrieb. **Stakeholder:** eine Person oder Gruppe mit **Anliegen** an Ziele oder Treiber.
- **Lebenszyklusstatus:** In Planung, Aktiv, Auslaufend oder Außer Betrieb.
- **Vorhaben:** eine geplante Veränderung mit Beginn, Ende und Status. Was es betrifft, sagt die Beziehung „betrifft“ mit ihrer **Wirkung** (neu, ändert, löst ab, außer Betrieb).
- **Ist-Stand heute:** die Landschaft, wie sie in den Daten steht. **Zielbild zum Stichtag:** die Landschaft an einem gewählten Tag, nachdem die Vorhaben bis dahin gewirkt haben. Ein **Planstand** ist ein Stichtag mit Namen.
- **Roadmap:** die Vorhaben als Balken auf einer Zeitachse.
- **Lücke:** etwas, das die Lückenanalyse als fehlend oder riskant meldet, etwa eine Anwendung ohne Beziehung oder ein Support, der bald endet. **Handlungsbedarf** fasst das für ein Element zusammen.
- **Portfolio:** die Anwendungen, geordnet nach **Fachlichem Wert** und **Technischer Qualität** (je 1 bis 4) in vier Felder: tolerieren, investieren, migrieren, eliminieren. Die vier Felder folgen dem verbreiteten TIME-Modell (Tolerate, Invest, Migrate, Eliminate). Aus den beiden Zahlen rechnet das Programm einen **Vorschlag**; die **Portfolio-Entscheidung** trägt ein Administrator ein (siehe „[Portfolio](landkarte-und-roadmap.md#portfolio)“).
- **Kritikalität**, **Schutzbedarf**, **Betriebsart:** wie wichtig ein Element ist, wie schutzbedürftig seine Daten sind und wo es betrieben wird; Schutzbedarf und Betriebsart berechnet das Programm.
- **Quelle** und **Priorität:** woher ein Wert kommt (eine Datei, eine Lieferung über die Schnittstelle oder „manuell“) und welche Quelle bei Widersprüchen gilt. Abweichende Werte heißen **Konflikte**.
- **Pflegende Konten:** Konten mit der Rolle Pfleger, die nur bestimmte Elemente ändern dürfen.
- **Dienstkonto** und **Zugangsschlüssel:** ein Konto für ein anderes Programm, das mit einem Schlüssel über die Schnittstelle liest oder liefert.
- **Mandant:** eine von mehreren getrennten Landschaften in einer Installation (Mandantenbetrieb).
