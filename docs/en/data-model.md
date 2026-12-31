# Data model of OpenEAM

This page is generated, not written by hand: keys, display names, data types, choice values and allowed relationships come from the model in the code (`internal/model/model.go`) and the language files (`lang/de.json`, `lang/en.json`), the descriptions from `docs/datenmodell-texte.json`. A test (`TestDataModelDoc`) fails as soon as the page no longer matches the model. Rewrite it with `go test -run TestDataModelDoc . -args -write-datamodel`. The page describes the program as it is today.

German version: [docs/datenmodell.md](../datenmodell.md).

## Element types at a glance

Every element has an ID (required, unique, never changed) and fields. Every value carries its origin: source, time and account. If several sources deliver a value, the value of the source with the highest priority applies, on a tie the more recent one. ‘Import’: the field can be delivered via Excel or CSV and via `/api/v1`. ‘Manual’: the field can be changed in the user interface; the manual value has the source ‘manual’ with priority 90 and only applies if no source with a higher priority has a value. Only ID and name are required; the state is not required, an empty state counts as ‘Current’. There is no tenant in the model; it is only prepared as the dormant column `tenant` in the database.

| Key | German | English | ID | Description | Type |
|---|---|---|---|---|---|
| `strategy` | Strategie | Strategy | G- / S- | Strategic goals of the company and their drivers (field ‘Type’); the validity of a goal counts as its period. A driver points to a goal with ‘contributes to’. Initiatives with dates are initiatives (their own type). | [→](#strategy) |
| `capability` | Fähigkeiten | Capabilities | C- / F- | Business capabilities of the company, in a hierarchy via ‘is part of’. | [→](#capability) |
| `application` | Anwendungssysteme | Applications | A- / A- | Applications that support capabilities and run on IT systems. | [→](#application) |
| `it_system` | IT-Systeme | IT systems | I- / I- | IT systems such as servers, databases, platforms or virtual machines on which applications run. | [→](#it_system) |
| `hardware` | Hardware | Hardware | H- / H- | Devices on which IT systems run, with their location via ‘is located in’. | [→](#hardware) |
| `business_unit` | Organisationseinheiten | Organization units | BU- / FB- | Organization units: departments and other parts of the organisation that perform capabilities and use applications; not a layer of the map. | [→](#business_unit) |
| `stakeholder` | Stakeholder | Stakeholders | SH- / SH- | Stakeholders: groups or classes with a concern (customers, a regulator, the works council), not persons; they perform nothing and use nothing. Not a layer of the map. | [→](#stakeholder) |
| `initiative` | Vorhaben | Initiatives | IN- / V- | Initiatives with dates and status that affect elements and serve goals; status, start and end take the place of lifecycle status, state and validity. | [→](#initiative) |
| `location` | Standorte | Locations | L- / L- | Locations such as data centres, cloud regions and offices; the deployment model follows from them. | [→](#location) |
| `data_object` | Datenobjekte | Data objects | D- / D- | Data objects with data classification and protection requirement that applications process. | [→](#data_object) |

### General notes

- **Not implemented today:** An element has exactly one ID, not several external IDs with source system; which source delivered a value is recorded per value.

## Fields per element type

<a id="strategy"></a>

### Strategy (`strategy`)

Strategic goals of the company and their drivers (field ‘Type’); the validity of a goal counts as its period. A driver points to a goal with ‘contributes to’. Initiatives with dates are initiatives (their own type). ID with the prefix G- (German user interface S-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `description` | Beschreibung | Description | Description as free text. | Text | – | optional | yes | yes |
| `kind` | Typ | Type | Sort of strategy element, shown as ‘Type’: ‘Goal’ or ‘Driver’. An empty field counts as ‘Goal’ (`model.IsGoal`), also for old data; the program writes nothing back. A driver without ‘contributes to’ to a goal is gap kind 14 (`driver_without_goal`, current state only, low). | Choice | `goal` Ziel / Goal; `driver` Treiber / Driver | optional | yes | yes |
| `priority` | Priorität | Priority | Priority of the goal. | Choice | `high` hoch / high; `medium` mittel / medium; `low` niedrig / low | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Responsible person or role as text. | Text | – | optional | yes | yes |

<a id="capability"></a>

### Capabilities (`capability`)

Business capabilities of the company, in a hierarchy via ‘is part of’. ID with the prefix C- (German user interface F-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `description` | Beschreibung | Description | Description as free text. | Text | – | optional | yes | yes |
| `hierarchy_level` | Hierarchieebene | Hierarchy level | Depth in the capability tree, whole number from 1; the hierarchy itself comes from ‘is part of’. | Number | – | optional | yes | yes |
| `maturity` | Reifegrad | Maturity | Maturity as a whole number from 1 to 5. | Number | – | optional | yes | yes |
| `strategic_importance` | Strategische Bedeutung | Strategic importance | Strategic importance of the capability. | Choice | `differentiating` differenzierend / differentiating; `standard` Standard / standard; `mandatory` Pflichtaufgabe / mandatory | optional | yes | yes |
| `capability_kind` | Fähigkeitsart | Capability type | Type of capability: daily business, steering or change. | Choice | `operational` operativ / operational; `steering` steuernd / steering; `dynamic` dynamisch / dynamic | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Responsible person or role as text. | Text | – | optional | yes | yes |

- **Not implemented today:** Maturity (`maturity`): Date of the assessment and assessor as details of their own.

<a id="application"></a>

### Applications (`application`)

Applications that support capabilities and run on IT systems. ID with the prefix A- (German user interface A-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `business_purpose` | Fachlicher Zweck | Business purpose | What the system is used for, in brief. | Text | – | optional | yes | yes |
| `application_type` | Anwendungstyp | Application type | Kind of application, for example standard software, in-house development, SaaS or customised standard software. | Text | – | optional | yes | yes |
| `vendor` | Hersteller | Vendor | Vendor or developing unit. | Text | – | optional | yes | yes |
| `version` | Version | Version | Version in use. | Text | – | optional | yes | yes |
| `criticality` | Kritikalität | Criticality | Importance for business operations. | Choice | `low` unkritisch / non-critical; `important` wichtig / important; `business_critical` geschäftskritisch / business-critical | optional | yes | yes |
| `operating_mode` | Betriebsart | Deployment model | Deployment model as text, meant for SaaS without its own IT system; an entry takes precedence over the derived value. | Text | – | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Responsible person or role as text. | Text | – | optional | yes | yes |
| `support_and_operations` | Support und Betrieb | Support and operations | Team, service provider, contact and service hours as text. | Text | – | optional | yes | yes |
| `vendor_support_until` | Herstellersupport bis | Vendor support until | Last day of vendor support; basis of the need for action. | Date | – | optional | yes | yes |
| `internal_support_until` | Interner Support bis | Internal support until | Last day of internal support; basis of the need for action. | Date | – | optional | yes | yes |
| `business_value` | Fachlicher Wert | Business value | Business value of the application for the portfolio, whole number from 1 to 4 without a middle: 1 hardly, 2 a little (low), 3 clearly, 4 indispensable (high). | Number | – | optional | yes | yes |
| `technical_quality` | Technische Qualität | Technical quality | Technical quality of the application for the portfolio, whole number from 1 to 4 without a middle: 1 no longer acceptable, 2 with clear shortcomings (low), 3 solid, 4 very good (high). | Number | – | optional | yes | yes |
| `portfolio_decision` | Portfolio-Entscheidung | Portfolio decision | What is to happen to the application: keep it running (tolerate), extend it (invest), move it to a new foundation (migrate) or replace and switch it off (eliminate). Only an administrator sets it; through the API it can only be read. | Choice | `tolerate` tolerieren / tolerate; `invest` investieren / invest; `migrate` migrieren / migrate; `eliminate` eliminieren / eliminate | optional | yes | yes |
| `assessment_note` | Begründung der Bewertung | Assessment rationale | Rationale for the two ratings and the portfolio decision, in short. | Text | – | optional | yes | yes |

- **Not implemented today:** A field ‘Description’; today ‘Business purpose’ takes its place.
- **Not implemented today:** The protection requirement cannot be overridden with a reason; it is only derived (see below).
- **Not implemented today:** Application type (`application_type`): The four values as a choice; today the field is free text.
- **Not implemented today:** Criticality (`criticality`): For applications, a derived suggested value.

<a id="it_system"></a>

### IT systems (`it_system`)

IT systems such as servers, databases, platforms or virtual machines on which applications run. ID with the prefix I- (German user interface I-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `system_kind` | Systemart | System type | Type of system, for example server, database, middleware or virtual machine. | Text | – | optional | yes | yes |
| `os_and_version` | Betriebssystem und Version | Operating system and version | Operating system with version. | Text | – | optional | yes | yes |
| `environment` | Umgebung | Environment | Environment in which the system runs. | Choice | `production` Produktion / Production; `test` Test / Test; `development` Entwicklung / Development; `acceptance` Abnahme / Acceptance | optional | yes | yes |
| `criticality` | Kritikalität | Criticality | Importance for business operations; optional, if empty the derived value applies (see below). | Choice | `low` unkritisch / non-critical; `important` wichtig / important; `business_critical` geschäftskritisch / business-critical | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Responsible person or role as text. | Text | – | optional | yes | yes |
| `support_and_operations` | Support und Betrieb | Support and operations | Team, service provider, contact and service hours as text. | Text | – | optional | yes | yes |
| `vendor_support_until` | Herstellersupport bis | Vendor support until | Last day of vendor support; basis of the need for action. | Date | – | optional | yes | yes |
| `internal_support_until` | Interner Support bis | Internal support until | Last day of internal support; basis of the need for action. | Date | – | optional | yes | yes |

- **Not implemented today:** A field ‘Description’.
- **Not implemented today:** Criticality (`criticality`): For applications, a derived suggested value.

<a id="hardware"></a>

### Hardware (`hardware`)

Devices on which IT systems run, with their location via ‘is located in’. ID with the prefix H- (German user interface H-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `device_type` | Gerätetyp | Device type | Type of device, for example server, storage or network device. | Text | – | optional | yes | yes |
| `vendor_and_model` | Hersteller und Modell | Vendor and model | Vendor and model of the device. | Text | – | optional | yes | yes |
| `serial_number` | Seriennummer | Serial number | Serial number of the device. | Text | – | optional | yes | yes |
| `purchase_date` | Anschaffungsdatum | Purchase date | Day of purchase. | Date | – | optional | yes | yes |
| `warranty_until` | Garantie bis | Warranty until | End of the warranty or of depreciation. | Date | – | optional | yes | yes |
| `criticality` | Kritikalität | Criticality | Importance for business operations; optional, if empty the derived value applies (see below). | Choice | `low` unkritisch / non-critical; `important` wichtig / important; `business_critical` geschäftskritisch / business-critical | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Responsible person or role as text. | Text | – | optional | yes | yes |

- **Not implemented today:** A field ‘Description’.
- **Not implemented today:** Criticality (`criticality`): For applications, a derived suggested value.

<a id="business_unit"></a>

### Organization units (`business_unit`)

Organization units: departments and other parts of the organisation that perform capabilities and use applications; not a layer of the map. ID with the prefix BU- (German user interface FB-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `description` | Beschreibung | Description | Description as free text. | Text | – | optional | yes | yes |
| `abbreviation` | Kürzel | Abbreviation | Abbreviation of the organization unit. | Text | – | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Head of the organization unit as text. | Text | – | optional | yes | yes |

<a id="stakeholder"></a>

### Stakeholders (`stakeholder`)

Stakeholders: groups or classes with a concern (customers, a regulator, the works council), not persons; they perform nothing and use nothing. Not a layer of the map. ID with the prefix SH- (German user interface SH-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `description` | Beschreibung | Description | Description as free text. | Text | – | optional | yes | yes |
| `stakeholder_kind` | Stakeholder-Art | Stakeholder type | Whether the group belongs to the company (internal, such as the works council) or not (external, such as customers). An organization unit with a concern needs no stakeholder of its own; it has the concern itself. | Choice | `internal` intern / internal; `external` extern / external | optional | yes | yes |
| `lifecycle_status` | Lebenszyklusstatus | Lifecycle status | Stage in the lifecycle; ‘Retired’ does not count in derived details, ‘Planned’ counts as ‘Active’ in the target state. | Choice | `planned` In Planung / Planned; `active` Aktiv / Active; `phasing_out` Auslaufend / Phasing out; `retired` Außer Betrieb / Retired | optional | yes | yes |
| `state` | Zustand | State | Which picture the element belongs to: Current (real today), Target (planned) or Transition; empty counts as Current. | Choice | `current` Ist / Current; `target` Soll / Target; `transition` Übergang / Transition | optional | yes | yes |
| `valid_from` | Gültig von | Valid from | From this day the element exists in the target state. | Date | – | optional | yes | yes |
| `valid_until` | Gültig bis | Valid until | After this day the element no longer exists in the target state. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Responsible person or role as text. | Text | – | optional | yes | yes |

<a id="initiative"></a>

### Initiatives (`initiative`)

Initiatives with dates and status that affect elements and serve goals; status, start and end take the place of lifecycle status, state and validity. ID with the prefix IN- (German user interface V-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `description` | Beschreibung | Description | Description as free text. | Text | – | optional | yes | yes |
| `status` | Status | Status | Status of the initiative; ‘on hold’ never takes effect in the target state. | Choice | `planned` geplant / planned; `in_progress` in Umsetzung / in progress; `completed` abgeschlossen / completed; `on_hold` zurückgestellt / on hold | optional | yes | yes |
| `start_date` | Beginn | Start | Start of the initiative; must not be after the end. | Date | – | optional | yes | yes |
| `end_date` | Ende | End | End of the initiative; it takes effect in the target state on this day, without an end it does not take effect. | Date | – | optional | yes | yes |
| `responsible` | Verantwortlich | Responsible | Person responsible for the initiative as text. | Text | – | optional | yes | yes |
| `adm_phase` | ADM-Phase | ADM phase | Phase in the TOGAF ADM as text. | Text | – | optional | yes | yes |

<a id="location"></a>

### Locations (`location`)

Locations such as data centres, cloud regions and offices; the deployment model follows from them. ID with the prefix L- (German user interface L-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `location_type` | Standorttyp | Location type | Type of location; a cloud region gives the deployment model cloud. | Choice | `data_center` Rechenzentrum / Data centre; `cloud_region` Cloud-Region / Cloud region; `office` Büro / Office; `branch` Außenstelle / Branch office | optional | yes | yes |
| `address_or_region` | Anschrift oder Region | Address or region | Address or region as text. | Text | – | optional | yes | yes |
| `operator` | Betreiber | Operator | Operator of the location, for example in-house or a service provider; helps determine the derived deployment model. | Text | – | optional | yes | yes |

- **Not implemented today:** A field ‘Description’.
- **Not implemented today:** Lifecycle status, state and validity, so that a location can disappear or appear in the target state; ‘Responsible’ is missing as well.

<a id="data_object"></a>

### Data objects (`data_object`)

Data objects with data classification and protection requirement that applications process. ID with the prefix D- (German user interface D-).

| Key | German | English | Description | Data type | Values | Required | Import | Manual |
|---|---|---|---|---|---|---|---|---|
| `name` | Name | Name | Name of the element as shown on the map. | Text | – | yes | yes | yes |
| `data_class` | Datenklasse | Data classification | Data classification of the data object. | Choice | `personal` personenbezogen / personal; `confidential` vertraulich / confidential; `internal` intern / internal; `public` öffentlich / public | optional | yes | yes |
| `protection_need` | Schutzbedarf | Protection requirement | Protection requirement of the data object; it is maintained here, applications inherit the highest value. | Choice | `normal` normal / normal; `high` hoch / high; `very_high` sehr hoch / very high | optional | yes | yes |
| `business_owner` | Fachlich Verantwortlicher | Business owner | Person or role with business responsibility. | Text | – | optional | yes | yes |
| `retention_period` | Aufbewahrungsdauer | Retention period | Retention period in years or as text, for example a legal period. | Text | – | optional | yes | yes |

- **Not implemented today:** A field ‘Description’.
- **Not implemented today:** Lifecycle status, state and validity, so that a data object can disappear or appear in the target state; the business owner is the responsible person.

## Relationship types

Relationships are typed and directed. Only the combinations listed are allowed; manual maintenance, import and the API check them in the same way (`RelTypeOK`). Relationships can be imported, delivered, and created and deleted by hand. Relationships have neither a state nor a validity; a relationship applies as long as both elements apply. ‘Attributes’ lists what is meant for each type and what the form in the user interface offers; manual maintenance via the endpoints, import and the API, however, accept every relationship attribute on every relationship.

### supports (`supports`)

An application supports a capability.

| Property | Value |
|---|---|
| Key | `supports` |
| Display | unterstützt / supports |
| Other direction | wird unterstützt von / is supported by |
| From → To | Applications → Capabilities |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Basis of the gap kinds ‘capability without supporting application’ and ‘application without supported capability’. |

### runs on (`runs_on`)

An application or IT system runs on an IT system or hardware.

| Property | Value |
|---|---|
| Key | `runs_on` |
| Display | läuft auf / runs on |
| Other direction | trägt / hosts |
| From → To | Applications → IT systems; IT systems → IT systems; IT systems → Hardware |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Carries criticality (against the direction), location and deployment model; safe against cycles. |

### contributes to (`contributes_to`)

A capability or goal contributes to a goal.

| Property | Value |
|---|---|
| Key | `contributes_to` |
| Display | trägt bei zu / contributes to |
| Other direction | erhält Beitrag von / receives contributions from |
| From → To | Capabilities → Strategy; Strategy → Strategy |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | – |

### exchanges data with (`exchanges_data_with`)

Interface between two applications.

| Property | Value |
|---|---|
| Key | `exchanges_data_with` |
| Display | tauscht Daten aus mit / exchanges data with |
| Other direction | tauscht Daten aus mit / exchanges data with |
| From → To | Applications → Applications |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Direction (`direction`), Protocol (`protocol`), Exchange format (`exchange_format`), Mode and frequency (`mode_and_frequency`), Data objects exchanged (`data_objects`), Description (`description`) |
| Special rules | Does not pass on criticality. |

### depends on (`depends_on`)

General dependency, basis for impact analyses.

| Property | Value |
|---|---|
| Key | `depends_on` |
| Display | hängt ab von / depends on |
| Other direction | wird benötigt von / is required by |
| From → To | any type → any type; not if one end is of one of these types: Organization units, Stakeholders |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Does not pass on criticality; for organization units there are ‘performs’ and ‘uses’ instead. With an initiative at either end, no impact in the dependency graph, only a planning hint. |

### replaces (`replaces`)

A successor replaces a predecessor.

| Property | Value |
|---|---|
| Key | `replaces` |
| Display | löst ab / replaces |
| Other direction | wird abgelöst von / is replaced by |
| From → To | both ends of the same type |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | A successor only counts for the need for action if it is valid at the end of support of the predecessor. |

### is part of (`part_of`)

Hierarchy, for example a sub-capability or a sub-unit of an organization unit.

| Property | Value |
|---|---|
| Key | `part_of` |
| Display | ist Teil von / is part of |
| Other direction | besteht aus / consists of |
| From → To | both ends of the same type |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | A ring is rejected when created, on every path; maintainers are inherited downwards; use by a sub-unit counts for the parent organization unit. |

### processes (`processes`)

An application processes or stores a data object.

| Property | Value |
|---|---|
| Key | `processes` |
| Display | verarbeitet / processes |
| Other direction | wird verarbeitet von / is processed by |
| From → To | Applications → Data objects |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Basis of the derived protection requirement. |

### affects (`affects`)

An initiative affects an element.

| Property | Value |
|---|---|
| Key | `affects` |
| Display | betrifft / affects |
| Other direction | betroffen von Vorhaben / affected by initiative |
| From → To | Initiatives → any type; not if one end is of type Stakeholders |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Effect (`effect`), Description (`description`) |
| Special rules | The effect determines the target state at the end of the initiative; without an effect it has no effect on the element. Maintainers may not create it. |

### serves (`serves`)

An initiative serves a goal.

| Property | Value |
|---|---|
| Key | `serves` |
| Display | dient / serves |
| Other direction | wird bedient durch / is served by |
| From → To | Initiatives → Strategy |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Maintainers may not create it. |

### is located in (`located_in`)

An IT system or hardware is located in a location.

| Property | Value |
|---|---|
| Key | `located_in` |
| Display | befindet sich in / is located in |
| Other direction | beherbergt / houses |
| From → To | IT systems → Locations; Hardware → Locations |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Determines location and deployment model; carries criticality like ‘runs on’. |

### performs (`performs`)

An organization unit performs a capability.

| Property | Value |
|---|---|
| Key | `performs` |
| Display | führt aus / performs |
| Other direction | wird ausgeführt von / is performed by |
| From → To | Organization units → Capabilities |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Basis of ‘Used by’ (via ‘supports’ down to applications, IT systems and hardware). |

### uses (`uses`)

An organization unit uses an application directly, for exceptions without a capability.

| Property | Value |
|---|---|
| Key | `uses` |
| Display | nutzt / uses |
| Other direction | wird genutzt von / is used by |
| From → To | Organization units → Applications |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | Basis of ‘Used by’ (‘directly’). |

### has a concern about (`has_concern`)

A stakeholder or an organization unit has a concern about a strategy element, directly about a goal or about a driver that contributes to a goal.

| Property | Value |
|---|---|
| Key | `has_concern` |
| Display | hat Anliegen / has a concern about |
| Other direction | ist Anliegen von / is a concern of |
| From → To | Stakeholders → Strategy; Organization units → Strategy |
| Direction | directed, from ‘From’ to ‘To’ |
| Attributes | Description (`description`) |
| Special rules | No impact in the dependency graph. Basis of gap kind 15 ‘Goal without a stakeholder’ (`goal_without_stakeholder`, current state only, low): a goal without a concern, neither directly nor through a driver or a sub-goal that ‘contributes to’ it over any number of steps, is a gap; elements that are ‘Retired’ do not count. The kind only applies once there is at least one ‘has a concern about’ relationship. |

## Attributes of relationships

| Key | German | English | Description | Data type | Values |
|---|---|---|---|---|---|
| `direction` | Richtung | Direction | Direction of the interface as text. | Text | – |
| `protocol` | Protokoll | Protocol | Protocol, for example REST, SOAP, SFTP or message queue. | Text | – |
| `exchange_format` | Austauschformat | Exchange format | Exchange format, for example JSON, XML or CSV. | Text | – |
| `mode_and_frequency` | Art und Takt | Mode and frequency | Mode and frequency, for example real time, batch or event-driven, with frequency. | Text | – |
| `data_objects` | Ausgetauschte Datenobjekte | Data objects exchanged | Data objects exchanged, as text. | Text | – |
| `description` | Beschreibung | Description | Description of the relationship as free text. | Text | – |
| `effect` | Wirkung | Effect | Effect of an initiative on the affected element in the target state; may stay empty. | Choice | `new` neu / new; `changes` ändert / changes; `replaces` löst ab / replaces; `retires` außer Betrieb / retires |

- **Not implemented today:** Direction (`direction`): The direction as a choice (one-way from, to or two-way).
- **Not implemented today:** Data objects exchanged (`data_objects`): A link to the data objects that also counts for their protection requirement.

## Derived details (not stored)

Only the server calculates these details; the user interface shows them, `/api/v1/elements` returns them under `derived` with the reason under `reasons`. They are never stored.

| Detail | Key in `/api/v1` (`derived`) | Rule |
|---|---|---|
| Criticality (IT systems, hardware) | `criticality` | Highest value of the elements that rest on it directly or over several levels via ‘runs on’ or ‘is located in’, in the chosen picture; ‘Retired’ does not count, an own value takes precedence. |
| Deployment model (applications, IT systems) | `operating_mode` | From the location: a cloud region gives cloud, operator ‘in-house’ gives own site, another operator a service provider’s data centre; an own value takes precedence. |
| Protection requirement (applications) | `protection_need` | Highest protection requirement of the data objects that the application processes via ‘processes’. |
| Location | `location` | The location via ‘is located in’, otherwise the first one via ‘runs on’ (up to six levels); also used to group the map by location. |
| Used by | `used_by` | Organization units that use an element: via ‘performs’ and ‘supports’ (also via sub-capabilities), via ‘uses’ and further via ‘runs on’; a sub-unit counts for its parent unit, ‘Retired’ does not count. |
| Need for action | `action_needed` | The earlier end of support falls within the lead time (default 12 months) or has passed, and no successor via ‘replaces’ is valid at the end of support; ‘Retired’ is excluded. |
| Suggested portfolio decision (applications) | `portfolio_suggestion` | From business value and technical quality, 3 and 4 count as high: both high ‘invest’, only the value high ‘migrate’, only the quality high ‘tolerate’, both low ‘eliminate’. If a rating is missing, there is no suggestion. Only in the current state and not for retired applications; the decision as entered is not affected. |

- **Not implemented today:** Protection requirement (applications) (`protection_need`): Data objects that flow through interfaces do not count.
