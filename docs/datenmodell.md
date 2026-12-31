# Datenmodell von OpenEAM

Diese Seite ist erzeugt, nicht von Hand geschrieben: Schlüssel, Anzeigenamen, Datentypen, Auswahlwerte und erlaubte Beziehungen kommen aus dem Modell im Code (`internal/model/model.go`) und den Sprachdateien (`lang/de.json`, `lang/en.json`), die Beschreibungen aus `docs/datenmodell-texte.json`. Ein Test (`TestDataModelDoc`) schlägt an, sobald die Seite nicht mehr zum Modell passt. Neu schreiben: `go test -run TestDataModelDoc . -args -write-datamodel`. Die Seite beschreibt das Programm, wie es heute ist.

English version: [docs/en/data-model.md](en/data-model.md).

## Elementtypen im Überblick

Jedes Element hat eine Kennung (Pflicht, eindeutig, wird nicht geändert) und Felder. Jeder Wert trägt seine Herkunft: Quelle, Zeitpunkt und Konto. Liefern mehrere Quellen einen Wert, gilt der Wert der Quelle mit der höchsten Priorität, bei Gleichstand der jüngere. „Import“: Das Feld lässt sich über Excel oder CSV und über `/api/v1` liefern. „Handpflege“: Das Feld lässt sich in der Oberfläche ändern; der Handwert hat die Quelle „manuell“ mit der Priorität 90 und gilt nur, wenn keine Quelle mit höherer Priorität einen Wert hat. Pflicht sind nur Kennung und Name; der Zustand ist keine Pflicht, ein leerer Zustand gilt als „Ist“. Einen Mandanten gibt es im Modell nicht; er ist nur als ruhende Spalte `tenant` in der Datenbank vorbereitet.

| Schlüssel | Deutsch | Englisch | Kennung | Beschreibung | Typ |
|---|---|---|---|---|---|
| `strategy` | Strategie | Strategy | S- / G- | Strategische Ziele des Unternehmens und ihre Treiber (Feld „Typ“); als Zeitraum eines Ziels gilt seine Gültigkeit. Ein Treiber zeigt mit „trägt bei zu“ auf ein Ziel. Initiativen mit Terminen sind Vorhaben. | [→](#strategy) |
| `capability` | Fähigkeiten | Capabilities | F- / C- | Fähigkeiten des Unternehmens (Business Capabilities), in einer Hierarchie über „ist Teil von“. | [→](#capability) |
| `application` | Anwendungssysteme | Applications | A- / A- | Anwendungssysteme, die Fähigkeiten unterstützen und auf IT-Systemen laufen. | [→](#application) |
| `it_system` | IT-Systeme | IT systems | I- / I- | IT-Systeme wie Server, Datenbanken, Plattformen oder virtuelle Maschinen, auf denen Anwendungen laufen. | [→](#it_system) |
| `hardware` | Hardware | Hardware | H- / H- | Geräte, auf denen IT-Systeme laufen, mit Standort über „befindet sich in“. | [→](#hardware) |
| `business_unit` | Organisationseinheiten | Organization units | FB- / BU- | Organisationseinheiten: Abteilungen und andere Teile der Organisation, die Fähigkeiten ausführen und Anwendungen nutzen; keine Schicht der Landkarte. | [→](#business_unit) |
| `stakeholder` | Stakeholder | Stakeholders | SH- / SH- | Stakeholder: Gruppen oder Klassen mit einem Anliegen (Kunden, Aufsichtsbehörde, Betriebsrat), keine Personen; sie führen nichts aus und nutzen nichts. Keine Schicht der Landkarte. | [→](#stakeholder) |
| `initiative` | Vorhaben | Initiatives | V- / IN- | Vorhaben mit Terminen und Status, die Elemente betreffen und Zielen dienen; Status, Beginn und Ende stehen an Stelle von Lebenszyklusstatus, Zustand und Gültigkeit. | [→](#initiative) |
| `location` | Standorte | Locations | L- / L- | Standorte wie Rechenzentren, Cloud-Regionen und Büros; aus ihnen folgt die Betriebsart. | [→](#location) |
| `data_object` | Datenobjekte | Data objects | D- / D- | Datenobjekte mit Datenklasse und Schutzbedarf, die Anwendungen verarbeiten. | [→](#data_object) |

### Allgemeine Hinweise

- **Heute nicht umgesetzt:** Ein Element hat genau eine Kennung, nicht mehrere externe IDs mit Quellsystem; welche Quelle einen Wert geliefert hat, steht je Wert.

## Felder je Elementtyp

<a id="strategy"></a>

### Strategie (`strategy`)

Strategische Ziele des Unternehmens und ihre Treiber (Feld „Typ“); als Zeitraum eines Ziels gilt seine Gültigkeit. Ein Treiber zeigt mit „trägt bei zu“ auf ein Ziel. Initiativen mit Terminen sind Vorhaben. Kennung mit Präfix S- (englische Oberfläche G-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `description` | Beschreibung | Description | Beschreibung in freiem Text. | Text | – | optional | ja | ja |
| `kind` | Typ | Type | Sorte des Strategie-Elements, angezeigt als „Typ“: „Ziel“ oder „Treiber“. Ein leeres Feld gilt als „Ziel“ (`model.IsGoal`), auch für alte Daten; das Programm schreibt dabei nichts nach. Ein Treiber ohne „trägt bei zu“ zu einem Ziel ist Lückenart 14 (`driver_without_goal`, nur Ist-Stand, niedrig). | Auswahl | `goal` Ziel / Goal; `driver` Treiber / Driver | optional | ja | ja |
| `priority` | Priorität | Priority | Priorität des Ziels. | Auswahl | `high` hoch / high; `medium` mittel / medium; `low` niedrig / low | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person oder Rolle als Text. | Text | – | optional | ja | ja |

<a id="capability"></a>

### Fähigkeiten (`capability`)

Fähigkeiten des Unternehmens (Business Capabilities), in einer Hierarchie über „ist Teil von“. Kennung mit Präfix F- (englische Oberfläche C-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `description` | Beschreibung | Description | Beschreibung in freiem Text. | Text | – | optional | ja | ja |
| `hierarchy_level` | Hierarchieebene | Hierarchy level | Tiefe im Fähigkeitsbaum, ganze Zahl ab 1; die Hierarchie selbst entsteht über „ist Teil von“. | Zahl | – | optional | ja | ja |
| `maturity` | Reifegrad | Maturity | Reifegrad als ganze Zahl von 1 bis 5. | Zahl | – | optional | ja | ja |
| `strategic_importance` | Strategische Bedeutung | Strategic importance | Strategische Bedeutung der Fähigkeit. | Auswahl | `differentiating` differenzierend / differentiating; `standard` Standard / standard; `mandatory` Pflichtaufgabe / mandatory | optional | ja | ja |
| `capability_kind` | Fähigkeitsart | Capability type | Art der Fähigkeit: Tagesgeschäft, Steuerung oder Veränderung. | Auswahl | `operational` operativ / operational; `steering` steuernd / steering; `dynamic` dynamisch / dynamic | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person oder Rolle als Text. | Text | – | optional | ja | ja |

- **Heute nicht umgesetzt:** Reifegrad (`maturity`): Datum der Einschätzung und Bewertender als eigene Angaben.

<a id="application"></a>

### Anwendungssysteme (`application`)

Anwendungssysteme, die Fähigkeiten unterstützen und auf IT-Systemen laufen. Kennung mit Präfix A- (englische Oberfläche A-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `business_purpose` | Fachlicher Zweck | Business purpose | Wofür das System genutzt wird, kurz beschrieben. | Text | – | optional | ja | ja |
| `application_type` | Anwendungstyp | Application type | Art der Anwendung, etwa Standardsoftware, Eigenentwicklung, SaaS oder Individualanpassung. | Text | – | optional | ja | ja |
| `vendor` | Hersteller | Vendor | Hersteller oder entwickelnde Einheit. | Text | – | optional | ja | ja |
| `version` | Version | Version | Eingesetzte Version. | Text | – | optional | ja | ja |
| `criticality` | Kritikalität | Criticality | Bedeutung für den Geschäftsbetrieb. | Auswahl | `low` unkritisch / non-critical; `important` wichtig / important; `business_critical` geschäftskritisch / business-critical | optional | ja | ja |
| `operating_mode` | Betriebsart | Deployment model | Betriebsart als Text, gedacht für SaaS ohne eigenes IT-System; ein Eintrag geht der Ableitung vor. | Text | – | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person oder Rolle als Text. | Text | – | optional | ja | ja |
| `support_and_operations` | Support und Betrieb | Support and operations | Zuständiges Team, Dienstleister, Kontakt und Service-Zeiten als Text. | Text | – | optional | ja | ja |
| `vendor_support_until` | Herstellersupport bis | Vendor support until | Letzter Tag des Herstellersupports; Grundlage des Handlungsbedarfs. | Datum | – | optional | ja | ja |
| `internal_support_until` | Interner Support bis | Internal support until | Letzter Tag des internen Supports; Grundlage des Handlungsbedarfs. | Datum | – | optional | ja | ja |
| `business_value` | Fachlicher Wert | Business value | Fachlicher Wert der Anwendung für das Portfolio, ganze Zahl von 1 bis 4 ohne Mitte: 1 kaum, 2 wenig (niedrig), 3 deutlich, 4 unverzichtbar (hoch). | Zahl | – | optional | ja | ja |
| `technical_quality` | Technische Qualität | Technical quality | Technische Qualität der Anwendung für das Portfolio, ganze Zahl von 1 bis 4 ohne Mitte: 1 nicht mehr tragbar, 2 mit deutlichen Mängeln (niedrig), 3 solide, 4 sehr gut (hoch). | Zahl | – | optional | ja | ja |
| `portfolio_decision` | Portfolio-Entscheidung | Portfolio decision | Was mit der Anwendung geschehen soll: laufen lassen (tolerieren), ausbauen (investieren), auf eine neue Grundlage bringen (migrieren) oder ablösen und abschalten (eliminieren). Nur ein Administrator setzt sie; über die Schnittstelle lässt sie sich nur lesen. | Auswahl | `tolerate` tolerieren / tolerate; `invest` investieren / invest; `migrate` migrieren / migrate; `eliminate` eliminieren / eliminate | optional | ja | ja |
| `assessment_note` | Begründung der Bewertung | Assessment rationale | Begründung der beiden Bewertungen und der Portfolio-Entscheidung, kurz beschrieben. | Text | – | optional | ja | ja |

- **Heute nicht umgesetzt:** Ein Feld „Beschreibung“; heute übernimmt „Fachlicher Zweck“ die Rolle.
- **Heute nicht umgesetzt:** Der Schutzbedarf lässt sich nicht mit Begründung überschreiben; er ist nur abgeleitet (siehe unten).
- **Heute nicht umgesetzt:** Anwendungstyp (`application_type`): Die vier Werte als Auswahl; heute ist das Feld Freitext.
- **Heute nicht umgesetzt:** Kritikalität (`criticality`): Bei Anwendungssystemen ein abgeleiteter Vorschlagswert.

<a id="it_system"></a>

### IT-Systeme (`it_system`)

IT-Systeme wie Server, Datenbanken, Plattformen oder virtuelle Maschinen, auf denen Anwendungen laufen. Kennung mit Präfix I- (englische Oberfläche I-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `system_kind` | Systemart | System type | Art des Systems, etwa Server, Datenbank, Middleware oder virtuelle Maschine. | Text | – | optional | ja | ja |
| `os_and_version` | Betriebssystem und Version | Operating system and version | Betriebssystem mit Version. | Text | – | optional | ja | ja |
| `environment` | Umgebung | Environment | Umgebung, in der das System läuft. | Auswahl | `production` Produktion / Production; `test` Test / Test; `development` Entwicklung / Development; `acceptance` Abnahme / Acceptance | optional | ja | ja |
| `criticality` | Kritikalität | Criticality | Bedeutung für den Geschäftsbetrieb; optional, leer gilt der abgeleitete Wert (siehe unten). | Auswahl | `low` unkritisch / non-critical; `important` wichtig / important; `business_critical` geschäftskritisch / business-critical | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person oder Rolle als Text. | Text | – | optional | ja | ja |
| `support_and_operations` | Support und Betrieb | Support and operations | Zuständiges Team, Dienstleister, Kontakt und Service-Zeiten als Text. | Text | – | optional | ja | ja |
| `vendor_support_until` | Herstellersupport bis | Vendor support until | Letzter Tag des Herstellersupports; Grundlage des Handlungsbedarfs. | Datum | – | optional | ja | ja |
| `internal_support_until` | Interner Support bis | Internal support until | Letzter Tag des internen Supports; Grundlage des Handlungsbedarfs. | Datum | – | optional | ja | ja |

- **Heute nicht umgesetzt:** Ein Feld „Beschreibung“.
- **Heute nicht umgesetzt:** Kritikalität (`criticality`): Bei Anwendungssystemen ein abgeleiteter Vorschlagswert.

<a id="hardware"></a>

### Hardware (`hardware`)

Geräte, auf denen IT-Systeme laufen, mit Standort über „befindet sich in“. Kennung mit Präfix H- (englische Oberfläche H-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `device_type` | Gerätetyp | Device type | Art des Geräts, etwa Server, Storage oder Netzwerkgerät. | Text | – | optional | ja | ja |
| `vendor_and_model` | Hersteller und Modell | Vendor and model | Hersteller und Modell des Geräts. | Text | – | optional | ja | ja |
| `serial_number` | Seriennummer | Serial number | Seriennummer des Geräts. | Text | – | optional | ja | ja |
| `purchase_date` | Anschaffungsdatum | Purchase date | Tag der Anschaffung. | Datum | – | optional | ja | ja |
| `warranty_until` | Garantie bis | Warranty until | Ende der Garantie oder der Abschreibung. | Datum | – | optional | ja | ja |
| `criticality` | Kritikalität | Criticality | Bedeutung für den Geschäftsbetrieb; optional, leer gilt der abgeleitete Wert (siehe unten). | Auswahl | `low` unkritisch / non-critical; `important` wichtig / important; `business_critical` geschäftskritisch / business-critical | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person oder Rolle als Text. | Text | – | optional | ja | ja |

- **Heute nicht umgesetzt:** Ein Feld „Beschreibung“.
- **Heute nicht umgesetzt:** Kritikalität (`criticality`): Bei Anwendungssystemen ein abgeleiteter Vorschlagswert.

<a id="business_unit"></a>

### Organisationseinheiten (`business_unit`)

Organisationseinheiten: Abteilungen und andere Teile der Organisation, die Fähigkeiten ausführen und Anwendungen nutzen; keine Schicht der Landkarte. Kennung mit Präfix FB- (englische Oberfläche BU-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `description` | Beschreibung | Description | Beschreibung in freiem Text. | Text | – | optional | ja | ja |
| `abbreviation` | Kürzel | Abbreviation | Kürzel der Organisationseinheit. | Text | – | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Leitung der Organisationseinheit als Text. | Text | – | optional | ja | ja |

<a id="stakeholder"></a>

### Stakeholder (`stakeholder`)

Stakeholder: Gruppen oder Klassen mit einem Anliegen (Kunden, Aufsichtsbehörde, Betriebsrat), keine Personen; sie führen nichts aus und nutzen nichts. Keine Schicht der Landkarte. Kennung mit Präfix SH- (englische Oberfläche SH-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `description` | Beschreibung | Description | Beschreibung in freiem Text. | Text | – | optional | ja | ja |
| `stakeholder_kind` | Stakeholder-Art | Stakeholder type | Ob die Gruppe zum Unternehmen gehört (intern, etwa Betriebsrat) oder nicht (extern, etwa Kunden). Eine Organisationseinheit mit Anliegen braucht keinen eigenen Stakeholder; sie hat das Anliegen selbst. | Auswahl | `internal` intern / internal; `external` extern / external | optional | ja | ja |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stand im Lebenszyklus; „Außer Betrieb“ zählt in Ableitungen nicht, „In Planung“ gilt im Zielbild als „Aktiv“. | Auswahl | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | ja | ja |
| `state` | Zustand | State | In welches Bild das Element gehört: Ist (heute real), Soll (geplant) oder Übergang; leer gilt als Ist. | Auswahl | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | ja | ja |
| `valid_from` | Gültig von | Valid from | Ab diesem Tag gibt es das Element im Zielbild. | Datum | – | optional | ja | ja |
| `valid_until` | Gültig bis | Valid until | Nach diesem Tag gibt es das Element im Zielbild nicht mehr. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person oder Rolle als Text. | Text | – | optional | ja | ja |

<a id="initiative"></a>

### Vorhaben (`initiative`)

Vorhaben mit Terminen und Status, die Elemente betreffen und Zielen dienen; Status, Beginn und Ende stehen an Stelle von Lebenszyklusstatus, Zustand und Gültigkeit. Kennung mit Präfix V- (englische Oberfläche IN-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `description` | Beschreibung | Description | Beschreibung in freiem Text. | Text | – | optional | ja | ja |
| `status` | Status | Status | Status des Vorhabens; „zurückgestellt“ wirkt im Zielbild nie. | Auswahl | `planned` geplant / planned; `in_progress` in Umsetzung / in progress; `completed` abgeschlossen / completed; `on_hold` zurückgestellt / on hold | optional | ja | ja |
| `start_date` | Beginn | Start | Beginn des Vorhabens; darf nicht nach dem Ende liegen. | Datum | – | optional | ja | ja |
| `end_date` | Ende | End | Ende des Vorhabens; zu diesem Tag wirkt es im Zielbild, ohne Ende wirkt es nicht. | Datum | – | optional | ja | ja |
| `responsible` | Verantwortlich | Responsible | Verantwortliche Person des Vorhabens als Text. | Text | – | optional | ja | ja |
| `adm_phase` | ADM-Phase | ADM phase | Phase im TOGAF-ADM als Text. | Text | – | optional | ja | ja |

<a id="location"></a>

### Standorte (`location`)

Standorte wie Rechenzentren, Cloud-Regionen und Büros; aus ihnen folgt die Betriebsart. Kennung mit Präfix L- (englische Oberfläche L-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `location_type` | Standorttyp | Location type | Art des Standorts; eine Cloud-Region ergibt die Betriebsart Cloud. | Auswahl | `data_center` Rechenzentrum / Data centre; `cloud_region` Cloud-Region / Cloud region; `office` Büro / Office; `branch` Außenstelle / Branch office | optional | ja | ja |
| `address_or_region` | Anschrift oder Region | Address or region | Anschrift oder Region als Text. | Text | – | optional | ja | ja |
| `operator` | Betreiber | Operator | Betreiber des Standorts, etwa eigenes Haus oder Dienstleister; bestimmt die abgeleitete Betriebsart mit. | Text | – | optional | ja | ja |

- **Heute nicht umgesetzt:** Ein Feld „Beschreibung“.
- **Heute nicht umgesetzt:** Lebenszyklusstatus, Zustand und Gültigkeit, damit ein Standort im Zielbild entfallen oder hinzukommen kann; „Verantwortlich“ fehlt ebenfalls.

<a id="data_object"></a>

### Datenobjekte (`data_object`)

Datenobjekte mit Datenklasse und Schutzbedarf, die Anwendungen verarbeiten. Kennung mit Präfix D- (englische Oberfläche D-).

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte | Pflicht | Import | Handpflege |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name des Elements, wie er auf der Landkarte steht. | Text | – | ja | ja | ja |
| `data_class` | Datenklasse | Data classification | Datenklasse des Datenobjekts. | Auswahl | `personal` personenbezogen / personal; `confidential` vertraulich / confidential; `internal` intern / internal; `public` öffentlich / public | optional | ja | ja |
| `protection_need` | Schutzbedarf | Protection requirement | Schutzbedarf des Datenobjekts; hier wird er gepflegt, Anwendungen erben den Höchstwert. | Auswahl | `normal` normal / normal; `high` hoch / high; `very_high` sehr hoch / very high | optional | ja | ja |
| `business_owner` | Fachlich Verantwortlicher | Business owner | Fachlich verantwortliche Person oder Rolle. | Text | – | optional | ja | ja |
| `retention_period` | Aufbewahrungsdauer | Retention period | Aufbewahrungsdauer in Jahren oder als Text, etwa eine gesetzliche Frist. | Text | – | optional | ja | ja |

- **Heute nicht umgesetzt:** Ein Feld „Beschreibung“.
- **Heute nicht umgesetzt:** Lebenszyklusstatus, Zustand und Gültigkeit, damit ein Datenobjekt im Zielbild entfallen oder hinzukommen kann; verantwortlich ist „Fachlich Verantwortlicher“.

## Beziehungstypen

Beziehungen sind typisiert und gerichtet. Erlaubt sind nur die genannten Kombinationen; Handpflege, Import und Schnittstelle prüfen sie gleich (`RelTypeOK`). Beziehungen lassen sich importieren, liefern und von Hand anlegen und löschen. Beziehungen haben weder Zustand noch Gültigkeit; eine Beziehung gilt, solange beide Elemente gelten. Unter „Attribute“ steht, was je Typ gedacht ist und was das Formular der Oberfläche anbietet; Handpflege über die Endpunkte, Import und Schnittstelle nehmen dagegen jedes Beziehungsattribut an jeder Beziehung an.

### unterstützt (`supports`)

Ein Anwendungssystem unterstützt eine Fähigkeit.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `supports` |
| Anzeige | unterstützt / supports |
| Gegenrichtung | wird unterstützt von / is supported by |
| Von → Nach | Anwendungssysteme → Fähigkeiten |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Grundlage der Lückenarten „Fähigkeit ohne unterstützende Anwendung“ und „Anwendung ohne unterstützte Fähigkeit“. |

### läuft auf (`runs_on`)

Ein Anwendungssystem oder IT-System läuft auf einem IT-System oder einer Hardware.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `runs_on` |
| Anzeige | läuft auf / runs on |
| Gegenrichtung | trägt / hosts |
| Von → Nach | Anwendungssysteme → IT-Systeme; IT-Systeme → IT-Systeme; IT-Systeme → Hardware |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Trägt Kritikalität (entgegen der Richtung), Standort und Betriebsart; zyklenfest. |

### trägt bei zu (`contributes_to`)

Eine Fähigkeit oder ein Ziel trägt zu einem Ziel bei.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `contributes_to` |
| Anzeige | trägt bei zu / contributes to |
| Gegenrichtung | erhält Beitrag von / receives contributions from |
| Von → Nach | Fähigkeiten → Strategie; Strategie → Strategie |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | – |

### tauscht Daten aus mit (`exchanges_data_with`)

Schnittstelle zwischen zwei Anwendungssystemen.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `exchanges_data_with` |
| Anzeige | tauscht Daten aus mit / exchanges data with |
| Gegenrichtung | tauscht Daten aus mit / exchanges data with |
| Von → Nach | Anwendungssysteme → Anwendungssysteme |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Richtung (`direction`), Protokoll (`protocol`), Austauschformat (`exchange_format`), Art und Takt (`mode_and_frequency`), Ausgetauschte Datenobjekte (`data_objects`), Beschreibung (`description`) |
| Besondere Regeln | Gibt keine Kritikalität weiter. |

### hängt ab von (`depends_on`)

Allgemeine Abhängigkeit, Grundlage für Auswirkungsanalysen.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `depends_on` |
| Anzeige | hängt ab von / depends on |
| Gegenrichtung | wird benötigt von / is required by |
| Von → Nach | jeder Typ → jeder Typ; nicht, wenn ein Ende von einem dieser Typen ist: Organisationseinheiten, Stakeholder |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Gibt keine Kritikalität weiter; mit Organisationseinheiten gibt es dafür „führt aus“ und „nutzt“. Mit einem Vorhaben an einem Ende ohne Wirkung im Abhängigkeitsgraphen, nur Hinweis für die Planung. |

### löst ab (`replaces`)

Ein Nachfolger löst einen Vorgänger ab.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `replaces` |
| Anzeige | löst ab / replaces |
| Gegenrichtung | wird abgelöst von / is replaced by |
| Von → Nach | beide Enden vom selben Typ |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Ein Nachfolger zählt beim Handlungsbedarf nur, wenn er zum Support-Ende des Vorgängers gilt. |

### ist Teil von (`part_of`)

Hierarchie, etwa Unterfähigkeit oder Untereinheit einer Organisationseinheit.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `part_of` |
| Anzeige | ist Teil von / is part of |
| Gegenrichtung | besteht aus / consists of |
| Von → Nach | beide Enden vom selben Typ |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Ein Ring wird beim Anlegen abgelehnt, auf allen Wegen; Pflegende Konten vererben sich nach unten; die Nutzung einer Untereinheit zählt bei der übergeordneten Einheit. |

### verarbeitet (`processes`)

Ein Anwendungssystem verarbeitet oder speichert ein Datenobjekt.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `processes` |
| Anzeige | verarbeitet / processes |
| Gegenrichtung | wird verarbeitet von / is processed by |
| Von → Nach | Anwendungssysteme → Datenobjekte |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Grundlage des abgeleiteten Schutzbedarfs. |

### betrifft (`affects`)

Ein Vorhaben betrifft ein Element.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `affects` |
| Anzeige | betrifft / affects |
| Gegenrichtung | betroffen von Vorhaben / affected by initiative |
| Von → Nach | Vorhaben → jeder Typ; nicht, wenn ein Ende vom Typ Stakeholder ist |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Wirkung (`effect`), Beschreibung (`description`) |
| Besondere Regeln | Die Wirkung bestimmt das Zielbild zum Ende des Vorhabens; ohne Wirkung wirkt es nicht auf das Element. Pfleger dürfen sie nicht anlegen. |

### dient (`serves`)

Ein Vorhaben dient einem Ziel.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `serves` |
| Anzeige | dient / serves |
| Gegenrichtung | wird bedient durch / is served by |
| Von → Nach | Vorhaben → Strategie |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Pfleger dürfen sie nicht anlegen. |

### befindet sich in (`located_in`)

Ein IT-System oder eine Hardware befindet sich in einem Standort.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `located_in` |
| Anzeige | befindet sich in / is located in |
| Gegenrichtung | beherbergt / houses |
| Von → Nach | IT-Systeme → Standorte; Hardware → Standorte |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Bestimmt Standort und Betriebsart; trägt Kritikalität wie „läuft auf“. |

### führt aus (`performs`)

Eine Organisationseinheit führt eine Fähigkeit aus.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `performs` |
| Anzeige | führt aus / performs |
| Gegenrichtung | wird ausgeführt von / is performed by |
| Von → Nach | Organisationseinheiten → Fähigkeiten |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Grundlage von „Genutzt von“ (über „unterstützt“ bis zu Anwendungen, IT-Systemen und Hardware). |

### nutzt (`uses`)

Eine Organisationseinheit nutzt ein Anwendungssystem direkt, für Ausnahmen ohne Fähigkeit.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `uses` |
| Anzeige | nutzt / uses |
| Gegenrichtung | wird genutzt von / is used by |
| Von → Nach | Organisationseinheiten → Anwendungssysteme |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Grundlage von „Genutzt von“ („direkt“). |

### hat Anliegen (`has_concern`)

Ein Stakeholder oder eine Organisationseinheit hat ein Anliegen an einem Strategie-Element, direkt an einem Ziel oder an einem Treiber, der zu einem Ziel beiträgt.

| Eigenschaft | Wert |
|---|---|
| Schlüssel | `has_concern` |
| Anzeige | hat Anliegen / has a concern about |
| Gegenrichtung | ist Anliegen von / is a concern of |
| Von → Nach | Stakeholder → Strategie; Organisationseinheiten → Strategie |
| Richtung | gerichtet, von „Von“ nach „Nach“ |
| Attribute | Beschreibung (`description`) |
| Besondere Regeln | Ohne Wirkung im Abhängigkeitsgraphen. Grundlage der Lückenart 15 „Ziel ohne Stakeholder“ (`goal_without_stakeholder`, nur Ist-Stand, niedrig): Ein Ziel ohne Anliegen, weder direkt noch über einen Treiber oder ein untergeordnetes Ziel, das über beliebig viele Stufen „trägt bei zu“, ist eine Lücke; Elemente „Außer Betrieb“ zählen nicht. Die Art gilt erst, wenn es mindestens eine Beziehung „hat Anliegen“ gibt. |

## Attribute von Beziehungen

| Schlüssel | Deutsch | Englisch | Beschreibung | Datentyp | Werte |
|---|---|---|---|---|---|
| `direction` | Richtung | Direction | Richtung der Schnittstelle als Text. | Text | – |
| `protocol` | Protokoll | Protocol | Protokoll, etwa REST, SOAP, SFTP oder Message Queue. | Text | – |
| `exchange_format` | Austauschformat | Exchange format | Austauschformat, etwa JSON, XML oder CSV. | Text | – |
| `mode_and_frequency` | Art und Takt | Mode and frequency | Art und Takt, etwa Echtzeit, Batch oder ereignisgesteuert, mit Frequenz. | Text | – |
| `data_objects` | Ausgetauschte Datenobjekte | Data objects exchanged | Ausgetauschte Datenobjekte als Text. | Text | – |
| `description` | Beschreibung | Description | Beschreibung der Beziehung in freiem Text. | Text | – |
| `effect` | Wirkung | Effect | Wirkung eines Vorhabens auf das betroffene Element im Zielbild; darf leer bleiben. | Auswahl | `new` neu / new; `changes` ändert / changes; `replaces` löst ab / replaces; `retires` außer Betrieb / retires |

- **Heute nicht umgesetzt:** Richtung (`direction`): Die Richtung als Auswahl (unidirektional von, nach oder bidirektional).
- **Heute nicht umgesetzt:** Ausgetauschte Datenobjekte (`data_objects`): Eine Verknüpfung zu den Datenobjekten, die auch für deren Schutzbedarf zählt.

## Abgeleitete Angaben (nicht gespeichert)

Diese Angaben rechnet nur der Server, die Oberfläche zeigt sie an, `/api/v1/elements` liefert sie unter `derived` mit Begründung unter `reasons`. Sie werden nie gespeichert.

| Angabe | Schlüssel in `/api/v1` (`derived`) | Regel |
|---|---|---|
| Kritikalität (IT-Systeme, Hardware) | `criticality` | Höchster Wert der Elemente, die direkt oder über mehrere Stufen über „läuft auf“ oder „befindet sich in“ darauf liegen, im gewählten Bild; „Außer Betrieb“ zählt nicht, ein eigener Wert geht vor. |
| Betriebsart (Anwendungen, IT-Systeme) | `operating_mode` | Aus dem Standort: Cloud-Region ergibt Cloud, Betreiber „eigenes Haus“ ergibt eigenen Standort, ein anderer Betreiber Rechenzentrum eines Dienstleisters; ein eigener Wert geht vor. |
| Schutzbedarf (Anwendungen) | `protection_need` | Höchster Schutzbedarf der Datenobjekte, die die Anwendung über „verarbeitet“ verarbeitet. |
| Standort | `location` | Der Standort über „befindet sich in“, sonst der erste über „läuft auf“ (bis zu sechs Stufen); auch für die Gruppierung der Landkarte nach Standort. |
| Genutzt von | `used_by` | Organisationseinheiten, die ein Element nutzen: über „führt aus“ und „unterstützt“ (auch über Unterfähigkeiten), über „nutzt“ und weiter über „läuft auf“; eine Untereinheit zählt bei der übergeordneten Einheit, „Außer Betrieb“ zählt nicht. |
| Handlungsbedarf | `action_needed` | Das frühere Support-Ende liegt im Vorlauf (Vorgabe 12 Monate) oder ist vorbei, und kein Nachfolger über „löst ab“ gilt zum Support-Ende; „Außer Betrieb“ ist ausgenommen. |
| Vorschlag zur Portfolio-Entscheidung (Anwendungen) | `portfolio_suggestion` | Aus Fachlichem Wert und Technischer Qualität, 3 und 4 gelten als hoch: beide hoch „investieren“, nur der Wert hoch „migrieren“, nur die Qualität hoch „tolerieren“, beide niedrig „eliminieren“. Fehlt eine Bewertung, gibt es keinen Vorschlag. Nur im Ist-Stand und nicht für Anwendungen „Außer Betrieb“; die eingetragene Entscheidung bleibt davon unberührt. |

- **Heute nicht umgesetzt:** Schutzbedarf (Anwendungen) (`protection_need`): Datenobjekte, die über Schnittstellen fließen, zählen nicht mit.
