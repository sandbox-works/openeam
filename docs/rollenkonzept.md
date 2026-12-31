# Rollenkonzept

Beschreibung der heutigen Rollen und Rechte, wie sie gebaut sind, mit dem Mandantenbetrieb (Abschnitt 6a: Systemverwalter, Rollen am Konto und im Mandanten, Startpasswort, Verwaltung der Mandanten, Sichern und Wiederherstellen, Zurücksetzen, Vorlagen, Systemprotokoll, Archivieren, Wiederaktivieren und Löschen). Bei Änderungen an Rechten wird sie mitgeführt. Diese Datei ist eine Beschreibung, keine Quelle: Maßgeblich ist der Code. Feinere Rollen sind nur eine Idee, nichts davon beschlossen.

## 1. Überblick

Es gibt zwei Arten von Konten (`model.User.Kind`):

- **Personen** melden sich mit Benutzername und Passwort an (Sitzung, Cookie). Jede Person hat genau eine von vier Rollen:

  | Rolle | Schlüssel im Code | Kurz |
  |---|---|---|
  | Leser | `reader` | sieht alles, ändert nichts |
  | Pfleger | `maintainer` | sieht alles, ändert nur eigene Elemente (Felder, Termine, Beziehungen vom eigenen Element aus) |
  | Architekt | `architect` | pflegt die ganze Landschaft: ändern, anlegen, löschen, importieren, sichern, „Pflegende Konten“ eintragen |
  | Administrator | `admin` | alles des Architekten, dazu Prioritäten, Konten, Dienstkonten und Schlüssel, Protokoll, „Alle Daten löschen“ |

- **Dienstkonten** (`KindService`) haben kein Passwort und melden sich nie an; `Login` behandelt sie wie unbekannte Namen (`internal/accounts/auth.go`). Sie handeln nur über **Zugangsschlüssel** an `/api/v1`. Jeder Schlüssel hat eine von zwei **Schlüsselrollen**: `read` (lesen) oder `deliver` (liefern, an eine Quelle gebunden). Es zählt nur die Schlüsselrolle, nie eine gespeicherte Rolle des Dienstkontos.

Grundregeln:

- Anmeldung ist immer Pflicht, ohne Schalter zum Abschalten.
- Gesperrte Konten und Dienstkonten haben in `accounts.Allowed` nie ein Recht (`internal/accounts/auth.go`).
- Konten werden nie gelöscht, nur gesperrt.
- Maßgeblich ist allein der Server: Jeder Endpunkt unter `/api/` hat in `routeRights` (`internal/server/authhttp.go`) genau ein Recht; ein Endpunkt ohne Eintrag ist für alle gesperrt. Die Oberfläche blendet nur aus, was die Rolle nicht darf (`can(R.…)`, `canEdit`, `canRel` in `web/app.js`).
- Wer mit Startpasswort angemeldet ist, darf bis zum eigenen Passwort nur „Passwort ändern“ und „Abmelden“ (`mustChangeRoutes`).

## 2. Rechte im Code

Die Rechte (`accounts.Action`) und ihre Rollen stehen in `accounts.Rights` (`internal/accounts/auth.go`). L = Leser, P = Pfleger, A = Architekt, V = Administrator.

| Recht | L | P | A | V | Bemerkung |
|---|:-:|:-:|:-:|:-:|---|
| `view` | ✓ | ✓ | ✓ | ✓ | Landkarte, Zielbild, Roadmap, Lücken, Abhängigkeiten |
| `own_password` | ✓ | ✓ | ✓ | ✓ | abmelden, eigenes Passwort, eigene Sprache |
| `element_edit` | – | (✓) | ✓ | ✓ | Pfleger nur an eigenen Elementen über `condRights` (Abschnitt 4) |
| `element_create` | – | – | ✓ | ✓ | |
| `element_delete` | – | – | ✓ | ✓ | |
| `import` | – | – | ✓ | ✓ | |
| `priority_new` | – | – | ✓ | ✓ | steht in der Tabelle und in der Rechteliste für die Oberfläche; kein Endpunkt prüft es eigens (siehe Abschnitt 9) |
| `priority_change` | – | – | – | ✓ | bestehende Prioritäten, auch „manuell“ |
| `backup` | – | – | ✓ | ✓ | im Mandantenbetrieb nur der eigene Mandant (Abschnitt 6a) |
| `export` | ✓ | ✓ | ✓ | ✓ | Excel-Ausfuhr der Landschaft, im Mandantenbetrieb nur der eigene Mandant |
| `reset_all` | – | – | – | ✓ | „Alle Daten löschen“ |
| `accounts_manage` | – | – | – | ✓ | Personen, Dienstkonten, Schlüssel |
| `audit_view` | – | – | – | ✓ | Protokoll |
| `data_file_view` | – | – | – | ✓ | Feld `dataFile` in `/api/state` |
| `api_read` | ✓ | ✓ | ✓ | ✓ | mit Sitzung über `/api/v1` lesen |
| `api_deliver` | – | – | – | – | Personen schreiben nicht über `/api/v1`; nur Lieferschlüssel |
| `maintainers_change` | – | – | ✓ | ✓ | „Pflegende Konten“ eintragen, Namensliste |
| `plan_edit` | – | – | ✓ | ✓ | Planstände anlegen, ändern, löschen; Dienstkonten nie (`Allowed`) |
| `portfolio_decide` | – | – | – | ✓ | Feld „Portfolio-Entscheidung“ setzen, ändern, leeren, verwerfen, auch beim Anlegen und beim Import; einziges Recht je Feld (`fieldRights`, `FieldRight`), gilt zusätzlich zu `element_edit` |

Geprüft durch `TestRights` (`internal/accounts/auth_test.go`, Tabelle unabhängig vom Code aufgeschrieben, auch: gesperrt nie).

## 3. Rolle gegen Funktion

Recht aus `routeRights`; „Test“ nennt den Test, der es prüft. `TestRightsPerEndpoint` (`internal/server/authhttp_test.go`) ruft jeden Endpunkt mit jeder der vier Rollen auf und vergleicht mit `endpointTable` (unabhängig vom Code aufgeschrieben); `TestEveryEndpointHasARight` prüft, dass jeder Endpunkt im Code ein Recht hat. Beide gelten für alle Zeilen und sind unten nicht jedes Mal genannt.

| Funktion | Endpunkte | Recht | L | P | A | V | Test (zusätzlich) |
|---|---|---|:-:|:-:|:-:|:-:|---|
| Lesen in der Oberfläche | `GET /api/state`, `/api/picture`, `/api/gaps`, `/api/graph`, `/api/compare`, `/api/portfolio` | `view` | ✓ | ✓ | ✓ | ✓ | |
| Lesen über `/api/v1` mit Sitzung | `GET /api/v1/…` | `api_read` | ✓ | ✓ | ✓ | ✓ | `TestV1OnlyKeyRoleCounts`, `apiv1_read_test.go` (Lesen mit Sitzung) |
| Feld ändern, Handwert verwerfen, eigene Elemente | `POST /api/manual/attr`, `/discard` | `element_edit` | – | eigene | ✓ | ✓ | `TestMaintainerFields` (`internal/maintenance/maintainers_test.go`), `TestMaintainerHTTP` |
| Feld ändern, alle Elemente | dieselben | `element_edit` | – | – | ✓ | ✓ | `internal/server/manual_test.go` |
| Anwendung bewerten (Fachlicher Wert, Technische Qualität, Begründung) | dieselben | `element_edit` | – | eigene | ✓ | ✓ | `TestPortfolioRightsManual` |
| Portfolio-Entscheidung von Hand | dieselben, `POST /api/manual/element` | `element_edit` oder `element_create`, dazu `portfolio_decide` | – | – | – | ✓ | `TestPortfolioRightsManual`, `TestPortfolioTenantRole` (Rolle im Mandanten) |
| Portfolio-Entscheidung aus einer Datei | `/api/import/…` | `import`, dazu `portfolio_decide`; ohne dieses Recht bleibt nur die Entscheidung aus, mit Hinweis an der Zeile | – | – | – | ✓ | `TestPortfolioImportRights`, `TestPortfolioExportAgain` |
| Portfolio-Entscheidung mit einem Schlüssel | schreibende Endpunkte unter `/api/v1` | nie (400 `field_not_deliverable`; Dateiimport lässt sie aus, Rückzug lässt sie stehen) | – | – | – | – | `TestPortfolioDeliveryNever` |
| Element anlegen, Kennung vorschlagen | `POST /api/manual/element`, `GET /api/manual/suggest-key` | `element_create` | – | – | ✓ | ✓ | `TestManualCreateWithFields` (Pfleger 403) |
| Element löschen (mit seinen Beziehungen) | `POST /api/manual/element/delete` | `element_delete` | – | – | ✓ | ✓ | |
| Beziehung anlegen, löschen | `POST /api/manual/relation`, `/relation/delete` | `element_edit` | – | Von-Ende eigen, nie „betrifft“/„dient“ | ✓ | ✓ | `TestMaintainerRelations`, `TestMaintainerHTTP` |
| „Pflegende Konten“ eintragen, Namensliste | `POST /api/manual/maintainers`, `GET /api/users/names` | `maintainers_change` | – | – | ✓ | ✓ | `TestSetMaintainers`, `TestMaintainerHTTP` |
| Planstände lesen (Liste `plans`) | `GET /api/state` | `view` | ✓ | ✓ | ✓ | ✓ | `TestPlansInState` (alle Rollen, Deutsch und Englisch) |
| Planstände lesen über `/api/v1` | `GET /api/v1/plans` | `api_read` | ✓ | ✓ | ✓ | ✓ | `TestV1Plans` (Lese- und Lieferschlüssel, alle Rollen mit Sitzung, gleiche Antwort), `TestV1PlansReadOnly` |
| Planstände anlegen, ändern, löschen | `POST /api/plans`, `/api/plans/update`, `/api/plans/delete` | `plan_edit` | – | – | ✓ | ✓ | `TestPlanRights` (Leser und Pfleger 403, nichts ändert sich; Zugangsschlüssel 401), `TestPlanAudit` |
| Import (hochladen, Vorschau, Zuordnung, übernehmen, Vorlagen) | `/api/import/…`, `GET /api/templates` | `import` | – | – | ✓ | ✓ | `TestStorageLocationAndUploadPerAccount` (Upload je Konto) |
| Priorität einer neuen Quelle beim Import | `/api/import/commit`, `/batch/commit` | `import` (`keepPriority`) | – | – | ✓ | ✓ | `TestPriorityOnImport` |
| Bestehende Prioritäten ändern | `POST /api/manual/priority`, `POST /api/tokens/source-priority` | `priority_change` | – | – | – | ✓ | `TestPriorityOnImport`, `TestDeleteDeliverPriorityFlow` |
| Sicherung erstellen | `POST /api/backup` | `backup` | – | – | ✓ | ✓ | `TestBackup`, im Mandantenbetrieb `TestTenantBackupRights` |
| Daten als Excel-Datei ausführen | `GET /api/export` | `export` | ✓ | ✓ | ✓ | ✓ | `TestExportHTTP` (alle Rollen), `TestExportMultiTenant` (nur der Mandant der Sitzung, Systemverwalter ohne Mitgliedschaft 403), `TestExportAndBackupUI` (Karte nach `can(R.exp)`) |
| Alle Daten löschen | `POST /api/reset` | `reset_all` | – | – | – | ✓ | |
| Konten verwalten (anlegen, Rolle, sperren, Startpasswort) | `GET/POST /api/users`, `/api/users/update` | `accounts_manage` | – | – | – | ✓ | `TestAccountManagement`, `TestAccountManagementHTTP` |
| Dienstkonten und Schlüssel verwalten | `/api/service-accounts…`, `POST /api/tokens`, `/api/tokens/update` | `accounts_manage` | – | – | – | ✓ | `TestServiceAccount`, `TestTokenManagementHTTP`, `TestTokenExtendAndRevoke` |
| Protokoll ansehen | `GET /api/audit` | `audit_view` | – | – | – | ✓ | `TestAuditHTTP` |
| Speicherort der Datenbank sehen | Feld `dataFile` in `/api/state` | `data_file_view` | – | – | – | ✓ | `TestStorageLocationAndUploadPerAccount` |
| Abmelden, eigenes Passwort, eigene Sprache, Hinweis zum neuen Startpasswort gelesen | `POST /api/auth/logout`, `/password`, `/language`, `/reset-note` | `own_password` | ✓ | ✓ | ✓ | ✓ | `TestOwnPassword`, `language_files_test.go` |
| Mandant wählen (Mandantenbetrieb) | `POST /api/auth/tenant` | `own_password`, ohne gewählten Mandanten; nur ein Mandant mit Mitgliedschaft (`accounts.ChooseTenant`) | ✓ | ✓ | ✓ | ✓ | `TestTenantChoice`, Fälle in `TestTenantIsolation` |
| Beschreibung `/api/v1/openapi.json` (Mandantenbetrieb) | `GET /api/v1/openapi.json` | jede Anmeldung, auch ohne gewählten Mandanten (`tenantFreeRoutes`) | ✓ | ✓ | ✓ | ✓ | `TestOpenAPIWithoutTenant` |
| Roadmap: „Termine“ und Balken ziehen | `POST /api/manual/dates`, `/dates/undo` | `element_edit` | – | eigene Vorhaben | ✓ | ✓ | `TestManualDatesRights` (Leser 403, Pfleger an fremdem Vorhaben 403, Rückgängig fremd 403), `TestRoadmapDragRules` (Oberfläche) |
| Roadmap: „+ Vorhaben“ | `POST /api/manual/element` | `element_create` | – | – | ✓ | ✓ | `TestManualCreateWithFields` |
| Roadmap: „Zielbild zum Ende“, Filter, Gruppen | nur lesend | `view` | ✓ | ✓ | ✓ | ✓ | `TestRoadmapFiltersOwn`, `TestRoadmapGroups` (statisch) |
| Roadmap: „+ betrifft“, „+ dient“ | `POST /api/manual/relation` | `element_edit` | – | – | ✓ | ✓ | `TestRoadmapRowButtons` (Knopf nur bei `can(R.edit)`), `TestMaintainerRelations` (Server lehnt „betrifft“/„dient“ für Pfleger ab) |
| Lücken: „Vorhaben zu dieser Lücke anlegen“ | `POST /api/manual/element` mit `affects` | `element_create` | – | – | ✓ | ✓ | `TestInitiativeForGap` (Leser und Pfleger 403), `TestRoadmapRowButtons` |

In der Oberfläche (`web/app.js`): Stifte nach `canEdit(k)`, Beziehungen löschen nach `canRel(r)`, „Termine“ und Griffe am Balken nach `canEdit(p.key)`, „+ betrifft“/„+ dient“ nach `can(R.edit)` (also nie beim Pfleger, auch nicht an eigenen Vorhaben), „+ Vorhaben“, „+ Neues Element“ und der Lücken-Knopf nach `can(R.create)`. `TestRightNamesInUI` prüft, dass die Namen in `R` zu den Rechten des Servers passen.

## 4. Der Pfleger im Einzelnen

Code: `internal/maintenance/maintainers.go`.

**„Pflegende Konten“.** Je Element eine Liste von Personenkonten in der eigenen Tabelle `element_maintainers` (Migration 0008), kein Attributwert mit Quelle; daher weder importierbar noch lieferbar und nicht in `/api/v1`. Eintragen dürfen nur Architekt und Administrator (`maintainers_change`). Eingetragen werden dürfen Personen jeder Rolle, keine Dienstkonten; der Eintrag **wirkt nur, solange das Konto die Rolle Pfleger hat und nicht gesperrt ist** (`maintScope`). Jede Änderung steht im Protokoll („+ Name“, „− Name“). Die Speicherung kennt neben `account` schon die Art `business_unit`, genutzt wird sie nicht (vorbereitet für Rechte je Organisationseinheit, nur eine Idee).

**Vererbung nach unten.** `effectiveMaintainers` ist die einzige Rechnung: Ein Eintrag gilt auch für alle Elemente, die über „ist Teil von“ darunter hängen, nur **innerhalb desselben Typs** (Unterfähigkeiten, Untereinheiten), nicht über andere Beziehungen; zyklenfest; ein direkter Eintrag geht einem geerbten vor, sonst der kürzeste Weg. Die Oberfläche zeigt geerbte Einträge mit Herkunft („über …“) und rechnet die Vererbung nicht selbst (`S.mine` aus `/api/state`). Test `TestMaintainerInheritanceRing`, `TestMaintainerFields`.

**Was der Pfleger darf.**
- Lesen wie ein Leser, auch über `/api/v1` mit Sitzung.
- An eigenen Elementen alle Felder außer der Portfolio-Entscheidung (`fieldAllowed`) ändern und Handwerte verwerfen (`editAllowed`; eine allgemeine Feldhoheit gibt es nicht, siehe Abschnitt 7), Termine eigener Vorhaben in der Roadmap ändern und ziehen.
- **Beziehungen nur vom eigenen Element aus** anlegen und löschen: Das Von-Ende muss ein eigenes Element sein (`relationAllowed`). Das schützt auch die Vererbung: „ist Teil von“ geht vom Kind zum Elternteil, also kann ein Pfleger kein fremdes Element unter sein eigenes hängen.
- **Nie „betrifft“ und „dient“** (`RelTypesNever`, auch nicht an eigenen Vorhaben), weil sie Zielbild, Roadmap und Lücken anderer Elemente ändern. Die Oberfläche hält dieselbe Liste in `MAINT_NEVER` (`TestMaintainerUI`) und erklärt die Regel im Beziehungsdialog.
- Filter „Nur meine Elemente“ auf Landkarte und Lücken.

**Was der Pfleger nicht darf.** Elemente anlegen oder löschen, importieren, Prioritäten ändern, sichern, „Pflegende Konten“ eintragen, Konten verwalten, Protokoll sehen. Eine Ablehnung je Element kommt als `*ForbiddenError` und wird zu HTTP 403 mit verständlicher Meldung.

**Technisch.** `condRights` lässt `element_edit` für die Rolle Pfleger auf Endpunktebene durch (`AllowedRoute`); die Prüfung je Element machen `editAllowed` und `relationAllowed` in der Transaktion. Interne Aufrufe ohne Konto (`Actor.UserID` leer, Tests und Programm) prüfen nicht; über HTTP gibt es immer ein Konto.

## 5. Dienstkonten und Zugangsschlüssel

Code: `internal/accounts/tokens.go`, `internal/server/tokenhttp.go`, `internal/server/apiv1*.go`.

- **Verwaltung** nur durch den Administrator (`accounts_manage`), nur mit Sitzung. Ein Schlüssel gehört immer einem Dienstkonto, nie einer Person; persönliche Schlüssel gibt es nicht.
- **Aufbau** `eak_<Kennzeichen>_<Geheimnis>`; der volle Schlüssel kommt nur einmal in der Antwort beim Anlegen, gespeichert wird ein Hash. Übertragen nur im Kopf `Authorization: Bearer`, in der Adresse 400; Schlüssel gelten nur unter `/api/v1`, an anderen `/api/`-Pfaden 401.
- **Rolle `read`:** lesende v1-Endpunkte, auch die Planstände (`GET /api/v1/plans`, mit Anzeigenamen der Konten wie `origin[].by` und `imports[].userName`, ohne Konto-IDs). Ein Leseschlüssel hat keine Quelle und keine Typen (`err.token.read_with_source`).
- **Rolle `deliver`:** liest ebenfalls und schreibt (`api_deliver`). An **genau eine Quelle** gebunden, nie „manuell“ (`err.token.source_manual`). Ist die Quelle neu, legt der Administrator beim Anlegen ihre Priorität fest; ändern kann der Schlüssel keine Priorität. Fehlt der Quelle eine Priorität (etwa nach „Alle Daten löschen“), antworten schreibende Aufrufe mit 409 `source_without_priority`, bis ein Administrator sie vergibt (`POST /api/tokens/source-priority`).
- **Beschränkung auf Elementtypen**: optional nur beim Lieferschlüssel; gilt für Elemente und für beide Enden einer Beziehung (`deliverer.typeAllowed`) und je Zeile beim Dateiimport (`checkPlanTypes`). Lesen ist nicht nach Typ beschränkt.
- **Was ein Lieferschlüssel nicht kann:** Elemente ganz löschen (DELETE zieht nur die Werte der eigenen Quelle zurück); eine Beziehung ganz löschen nur, wenn die eigene Quelle sie angelegt hat und keine fremden Werte daran hängen.
- **Ablauf:** Ablaufdatum ist Pflicht, Vorschlag 12, höchstens 24 Monate (`TokenMaxMonths`), verlängern ebenfalls bis 24 Monate; 30 Tage vorher ein Eintrag „läuft bald ab“ im Protokoll (`NoteExpiringTokens`, beim Start und täglich).
- **Sperre:** endgültig (`err.token.revoked_final`). Ein gesperrtes Dienstkonto macht alle seine Schlüssel unbrauchbar (`TokenState` „owner_locked“, `AuthenticateToken`).
- **Fehlversuche:** ungültige Schlüssel zählen je Absenderadresse getrennt von der Anmeldung, nach 20 in 15 Minuten wird die Adresse 15 Minuten abgewiesen (`TokenMaxFailures`, `TokenLockDuration`). Abgelaufen oder gesperrt meldet der Server nur bei richtigem Geheimnis.
- **Rechteprüfung** nur über `TokenAllowed` (`apiAllowed` im Server); `Allowed` ist für Dienstkonten immer falsch.

Tests: `TestTokenRights`, `TestCheckToken`, `TestTokenFailedAttempts`, `TestTokenExtendAndRevoke`, `TestTokenState`, `TestServiceAccount` (`internal/server/tokens_test.go`); `TestV1OnlyKeyRoleCounts`, `TestV1RightsPerKeyRole`, `TestV1Authentication` (`internal/server/apiv1_test.go`); `TestDeliveryKeyLimits`, `TestV1SourceWithoutPriority` (`internal/server/apiv1_write_test.go`).

## 6. Weitere Regeln zu Konten

- Erster Administrator über die Einrichtungsseite mit Einrichtungscode aus dem Terminal.
- Administratoren ändern ihre eigene Rolle nicht und sperren sich nicht selbst; es bleibt immer mindestens ein aktiver Administrator (`err.account.own_role`, `err.account.own_lock`, `err.account.last_admin` in `AdminUpdateUser`).
- Sitzungen enden nach 12 Stunden ohne Zugriff, spätestens nach 7 Tagen (`sessionIdle`, `SessionMax`); Rollenwechsel, Sperre und neues Passwort beenden alle Sitzungen des Kontos.
- „Alle Daten löschen“ (`reset_all`) löscht mit den Elementen auch alle Einträge in „Pflegende Konten“ (`element_maintainers`); Konten, Dienstkonten und Schlüssel bleiben.
- Sperre nach 5 Fehlversuchen für 15 Minuten, je Benutzername und je Absenderadresse.
- Notweg bei beendetem Programm: neues Startpasswort oder Sperre aufheben.
- Jede schreibende Aktion steht mit Person im Protokoll; Werte tragen das Konto.

## 6a. Rollen im Mandantenbetrieb

Mit `-multi-tenant` gelten die Rollen je Mandant (Entwicklerdokumentation 5.7):

- **Rolle im Mandanten:** Eine Person ist Mitglied in keinem, einem oder mehreren Mandanten, je mit einer der vier Rollen (`tenant_members`). Für alle Fachrechte zählt nur die Rolle im aktiven Mandanten (`accounts.InTenant`); ohne aktiven Mandanten hat die Person kein Fachrecht. Die Mitgliedschaft wird bei jeder Anfrage geprüft; endet sie, wirkt das beim nächsten Klick.
- **Rolle am Konto:** zählt nur für die Systemrechte (`accounts.SystemActions`, heute `accounts_manage`: Konten, Dienstkonten, Zugangsschlüssel), entschieden mit `accounts.SystemAllowed`. Ein Administrator eines Mandanten darf deshalb keine Konten verwalten (403, `err.tenant.system_only`). Am Konto gibt es im Mandantenbetrieb nur zwei Rollen: „ohne Systemrecht“ (`none`, gespeichert als `reader`) und „Systemverwalter“ (`admin`). Leser, Pfleger und Architekt am Konto lehnt der Server ab (400, `err.role.system_only`), damit niemand einen Systemverwalter anlegt, wenn er den Administrator eines Mandanten meint; ältere Konten mit einer solchen Rolle erscheinen als „ohne Systemrecht“, und „ohne Systemrecht“ ändert an ihnen nichts (`accounts.SystemRoleOf`, `storedSystemRole`). Formular, Kontentabelle und Kopfzeile ohne aktiven Mandanten zeigen nur diese zwei Rollen. Test `TestAccountRolesMultiTenant`.
- **Systemverwalter ohne Fachdaten:** Der Systemverwalter sieht ohne Mitgliedschaft keine Daten eines Mandanten. In der Übersicht der Dienstkonten und Schlüssel stehen nur die Mandanten, in denen er Administrator ist, mit ihren Schlüsseln und Quellen; die zentralen Dienstkonten bleiben sichtbar, ihre Zahl gültiger Schlüssel zählt nur diese Schlüssel. Einen Schlüssel eines fremden Mandanten kann er weder sehen noch sperren oder verlängern; die Antwort ist dieselbe wie für einen unbekannten Schlüssel. Das Sperren eines ganzen Dienstkontos bleibt als Not-Aus erlaubt (zentral, im Systemprotokoll); es macht alle seine Schlüssel unbrauchbar, auch die in fremden Mandanten. Die einzige Angabe über fremde Mandanten sind die Namen der Mandanten eines Kontos in der Kontenliste, für die Bestätigung eines neuen Startpassworts. Test `TestSystemAdminSeesNoTenantData` (`internal/server/system_admin_test.go`, alle Systemendpunkte).
- **Neues Startpasswort:** Im Mandantenbetrieb bestätigt der Systemverwalter ein neues Startpasswort mit seinem eigenen Passwort (Feld `adminPassword`, sonst 400), nachdem ihm die Mandanten des Kontos gezeigt wurden. Ein falsches Passwort zählt als Fehlversuch mit demselben Zähler wie die Anmeldung (nach fünf in Folge 15 Minuten gesperrt; Test `TestConfirmCountsAsFailedAttempt`). Die Person sieht nach der Anmeldung einen Hinweis mit dem Zeitpunkt, bis sie ihn bestätigt (`users.password_reset_at`, `POST /api/auth/reset-note`); jeder ihrer Mandanten bekommt im Protokoll den Eintrag „Neues Startpasswort“ ohne Namen des Systemverwalters, das Systemprotokoll „Konto geändert“. Im Einzelbetrieb gibt es das nicht. Test `TestStartPasswordMultiTenant`.
- **Verwaltung der Mandanten:** Mandanten auflisten, anlegen und umbenennen, Mitglieder mit ihrer Rolle im Mandanten hinzufügen, ändern und entfernen sowie Konten mit Mitgliedschaft aus einer Datei anlegen darf nur der Systemverwalter (`accounts_manage` am Konto, `systemRoutes`, Endpunkte `/api/tenants…`, Reiter „Mandanten“). Ein Administrator eines Mandanten darf das nicht, auch nicht für seinen eigenen Mandanten (403); das ist für später vorgesehen. Der Systemverwalter sieht dabei Namen, Nummern und Mitglieder aller Mandanten (Daten der zentralen Datei), aber keine Landschaft; dafür braucht er eine Mitgliedschaft. Konten aus einer Datei bestätigt er mit dem eigenen Passwort (Fehlversuch wie oben). Jede Änderung an Mitgliedern steht im Systemprotokoll und im Protokoll des Mandanten (Anzeigename und Rolle, ohne den Systemverwalter). Tests `TestTenantAdminRoles` (Administrator, Pfleger und Leser eines Mandanten und ein Systemverwalter ohne Mitgliedschaft auf allen diesen Endpunkten), `TestTenantAdminMembers`, `TestBulkCreate`.
- **Sicherung (`backup`) und Ausfuhr (`export`):** Mit `backup` sichert ein Architekt oder Administrator eines Mandanten nur diesen Mandanten (`POST /api/backup`, Mandant allein aus der Sitzung, Antwort ohne Pfad); mit `export` führt jedes Mitglied nur den gewählten Mandanten aus (`GET /api/export`). Ein Mandant in der Anfrage zählt nie. Tests `TestTenantBackupRights`, `TestExportMultiTenant`, Fälle in `TestTenantIsolation`.
- **Sichern, Wiederherstellen und Sammelausfuhr durch die Verwaltung des Programms:** nur der Systemverwalter (`accounts_manage` am Konto, `systemRoutes`): Liste der Sicherungen eines Mandanten (`GET /api/tenants/backups`), Sicherung (`POST /api/tenants/backup`), Wiederherstellen ohne Stopp mit dem eigenen Passwort (`POST /api/tenants/restore`) und die Sammelausfuhr aller Mandanten in den Ordner `data/exports` auf dem Server (`POST /api/tenants/export-all`). Er bekommt dabei keine Landschaft in die Antwort: Sicherungen erscheinen mit Name, Art, Zeit und Größe, die Sammelausfuhr wird nicht heruntergeladen; Fehler nennen nichts über andere Mandanten. Ein Administrator eines Mandanten darf nichts davon (403), auch nicht für den eigenen Mandanten. Jede dieser Aktionen steht im Protokoll des Mandanten (ohne Namen des Systemverwalters) und im Systemprotokoll. Tests `TestTenantBackupBySystemAdmin`, `TestRestoreOtherTenantRefused`, `TestBulkExport`, `TestTenantAdminRoles`, `TestSystemAdminSeesNoTenantData`.
- **Zurücksetzen, Vorlagen und Systemprotokoll:** nur der Systemverwalter (`accounts_manage` am Konto, `systemRoutes`). Zurücksetzen eines Mandanten auf leer oder auf eine Vorlage (`POST /api/tenants/reset`) bestätigt er mit dem eigenen Passwort (Fehlversuch wie oben); vorher legt das Programm eine Sicherung an, scheitert sie, bleibt der Mandant unverändert. Mitglieder und Zugangsschlüssel bleiben. Vorlagen auflisten und löschen (`GET /api/tenants/templates`, `POST /api/tenants/templates/delete`) darf er immer; eine Vorlage aus einem Mandanten erzeugen (`POST /api/tenants/templates`) nur, wenn er dort selbst Mitglied mit der Rolle Administrator ist, sonst dieselbe Antwort wie bei einem unbekannten Mandanten (eine Vorlage enthält die Landschaft). Das Systemprotokoll (`GET /api/system/audit`) liest nur die zentrale Datei; Einträge zu Zugangsschlüsseln zeigt es ohne Objekt und Kurztext, weil Bezeichnung und Quelle eines Schlüssels zum Mandanten gehören. Ein Administrator, Pfleger oder Leser eines Mandanten darf nichts davon (403). Tests `TestTenantResetHTTP`, `TestTenantTemplatesHTTP`, `TestSystemAuditPage`, `TestTenantAdminRoles`, `TestSystemAdminSeesNoTenantData`, Fälle in `TestTenantIsolation`.
- **Archivieren, Wiederaktivieren, Löschen:** nur der Systemverwalter (`accounts_manage` am Konto, `systemRoutes`), jeweils mit dem eigenen Passwort (Fehlversuch wie oben): `POST /api/tenants/archive`, `/reactivate`, `/delete`; vorher liest der Dialog `GET /api/tenants/archive-check` (ebenfalls nur der Systemverwalter, nur lesend, ohne Passwort: Name und Zeit der neuesten Sammelausfuhr, ob der Mandant darin ist, Zeit der letzten Änderung; kein Name und keine Daten der Landkarte, Fall in `TestSystemAdminSeesNoTenantData`); Löschen nur bei einem archivierten Mandanten und mit dem genau eingetippten Namen (Feld `name`, geprüft vor dem Passwort). In einem archivierten Mandanten gilt keine Mitgliedschaft und kein Zugangsschlüssel (`accounts.MemberRole` nur bei aktivem Mandanten, `tenantReject` in `AuthenticateToken`: 409 `tenant_archived`, ein gesperrter Schlüssel bleibt 401 `token_revoked`); offene Sitzungen bekommen 409 `tenantArchived` bzw. `tenant_archived`. Ändern (Umbenennen, Mitglieder, auch über Konten aus einer Datei, Wiederherstellen, Zurücksetzen, eine Vorlage aus ihm erzeugen) ist abgelehnt, bis er wieder aktiv ist; Sichern, Mitglieder und Sicherungen ansehen und die Sammelausfuhr gehen weiter. Beim Löschen werden die Schlüssel gesperrt, die Mitgliedschaften beendet (die Zeilen bleiben, wirkungslos, je Mitgliedschaft ein Eintrag im Systemprotokoll) und die Sitzungen im Mandanten entfernt. Tests `TestTenantArchiveHTTP`, `TestArchiveCheck`, `TestTenantDeleteHTTP`, `TestTenantDeleteKeysAndSessions`, `TestTenantArchiveCentral`, Fälle in `TestTenantIsolation` und `TestRightsPerEndpoint`.
- **Zugangsschlüssel:** gehören zu genau einem Mandanten (`api_tokens.tenant_id`); die Schlüsselrolle gilt nur dort. Anlegen und die Priorität der Quelle festlegen darf die Verwaltung des Programms (`accounts_manage` am Konto) nur für einen Mandanten, in dem sie zugleich Mitglied mit der Rolle Administrator ist (`accounts.KeysAllowedIn`, Test `TestKeyOnlyWhereAdmin`).
- **Tests:** `TestSystemRoutesCentralAdminOnly`, `TestMembershipCheckedEveryRequest` (`internal/server/tenant_http_test.go`), `TestTenantIsolation` (`internal/server/tenant_isolation_test.go`), `TestSystemAdminSeesNoTenantData`, `TestAccountRolesMultiTenant`, `TestStartPasswordMultiTenant` (`internal/server/accounts_multi_test.go`).

## 7. Was bewusst nicht geht und wo die Grenzen liegen

- **Rechte je Elementtyp für Personen:** gibt es nicht; Typgrenzen gibt es nur bei Lieferschlüsseln. `Allowed` bekommt ein Element übergeben, wertet es aber nicht aus; die Stelle ist für eine spätere Prüfung nach Element oder Typ vorgesehen.
- **Rechte je Organisationseinheit**: gibt es nicht. Die Speicherung wäre darauf vorbereitet, dass ein Eintrag unter „Pflegende Konten“ auch eine Organisationseinheit nennt.
- **Eingeschränktes Lesen:** Jede Rolle sieht alles, auch der Leser und jeder Leseschlüssel. Es gibt kein Lesen nur für Teile (Organisationseinheit, Typ). Pflege und Lesen in Ausschnitten sind nur Ideen; getrennte Landschaften gibt es im Mandantenbetrieb (Abschnitt 6a).
- **Feldhoheit:** Ein eigenes Recht hat nur die Portfolio-Entscheidung (`portfolio_decide`). Sonst darf ein Pfleger alle Felder seiner Elemente ändern, auch technische, die eine Quelle liefert; ob der Handwert gilt, entscheidet die Priorität.
- **Planen getrennt vom Architekten:** Das eigene Recht `plan_edit` ist für Planstände gebaut, gehört aber wie entschieden Architekt und Administrator; eine eigene Rolle „Planer“ gibt es nicht. Für Vorhaben gilt weiter dasselbe wie für alle Elemente (`element_edit`, `element_create`). Planstände lassen sich über Zugangsschlüssel nur lesen (`GET /api/v1/plans`, beide Schlüsselrollen), nie ändern.
- **Verzeichnisdienst:** keine Anmeldung über LDAP oder OpenID Connect, keine Rollen aus dem Verzeichnis.
- **Personen schreiben nicht über `/api/v1`**.
- **Eine Rolle je Konto**, keine Kombination von Rollen und keine eigenen Rollen.
- **Grenzen des Pflegers:** Er kann eine Beziehung „ist Teil von“ seines Kindelements löschen und damit einem anderen Pfleger Rechte am Kind entziehen; das ist hingenommen und steht im Protokoll.

## 8. Verweise

- Entwicklerdokumentation Abschnitt 5 „Anmeldung und Rechte“.

## 9. Ungeprüft oder offen

- **`priority_new` wird von keinem Endpunkt geprüft.** Im Code steht es in `Rights` und in der Liste der Rechte für die Oberfläche (`actionOrder`), sonst nirgends. Dass ein Architekt die Priorität einer neuen Quelle setzt, ergibt sich aus dem Recht `import` und aus `keepPriority` (wer nicht `priority_change` hat, behält die gespeicherte Priorität einer bekannten Quelle). Gesehen am Code; ob das so gewollt ist, ist nicht entschieden.
- **Rechte der Knöpfe der Roadmap** (Termine ändern, ziehen, Vorhaben und Beziehungen anlegen) sind in der Oberfläche nur statisch geprüft (Tests oben) und von Hand im Browser; für die übrigen Knöpfe der Oberfläche (Stifte, Import, Konten) ist das Ausblenden für diese Beschreibung nicht erneut im Browser geprüft.
- **„Alle Daten löschen“ (`reset_all`)** hat einen eigenen Test (`TestResetAll` in `internal/server/reset_test.go`: Architekt 403, nichts ändert sich).
- Offen als Ideen, nichts beschlossen: Rechte je Organisationseinheit, Feldhoheit für Handwerte, Pflege in Ausschnitten, Anmeldung über einen Verzeichnisdienst, feinere Rollen für den Mehrbenutzerbetrieb.
