# Troubleshooting

[Overview of the user guide](../user-guide.md)

## Common problems

**The program does not start and reports ‘address already in use’.**
Something is already running on that address, often a second copy of OpenEAM. Stop the other copy, or start with `-addr 127.0.0.1:8081` and then open this address in the browser.

**Yesterday's data is gone.**
Probably a different copy of the program was started, which keeps its data in a different folder. The storage location is shown at the bottom of the ‘Import’ page and in the terminal at start-up. If there is a backup, it can be restored (see ‘[Backing up and restoring data](operation.md#backing-up-and-restoring-data)’).

**A program gets ‘invalid_value’ or ‘unknown_type’ (400).**
It often sends the names from the user interface, for example the field `"Criticality"`. The API only accepts the fixed English keys (see ‘[Fixed names (keys)](api.md#fixed-names-keys)’). For selection values, the message names the allowed keys; all others are listed under `/api/v1/model`.

**The program does not start and reports „Das Programm läuft schon mit der Datenbank …“** (the program is already running with the database …).
A copy of the program is already running on the same database, perhaps in another terminal or as a service. Stop it and start again. `-restore` and the emergency options `-reset-password` and `-unlock` give the same message while the program is running.

**The preview shows a yellow box ‘⚠ Please check before you import’.**
The program suspects that the chosen element type or the order is wrong. The box states the suspicion and the solution. It appears in three cases:

- *Update list before the main file:* There are no elements yet, and the file has columns that belong to a different element type. Example: if you read in `quelle-monitoring.en.csv` first, the program suggests ‘Applications’, and the preview shows ‘9 new’, including for the IT systems APP01 and DB01. The box reports that the column ‘Operating system and version’ belongs to the type ‘IT systems’. Solution: do not import; first read in the main file, then the list with ‘Update existing elements (by ID)’.
- *Relationships before the elements:* On the relationships sheet, most of the IDs in ‘From’ and ‘To’ exist neither in the data nor in the same file. Example: if you read in `nordwind-fachbereiche.en.xlsx` before the main file, the box reports ‘8 of 14 IDs in ‘From’ and ‘To’ exist neither in the data nor in this import (A-005, A-007, C-001 …)’, plus eleven row errors. Solution: do not import; first read in the main file, then the organization units file. When importing all sheets at once, the elements from the other sheets of the same file count as well; the main file alone therefore does not trigger the box.
- *IDs of a different element type:* More than half of the IDs begin with the prefix of a different type, for example ‘I-’ for IT systems, while ‘Applications’ is selected. The prefixes S-, F-, A-, I-, H-, L-, D- and V- count, as well as the prefixes that already occur in your own data (such as G-, C-, IN- and BU- in the English sample data). Solution: choose the matching type under ‘Each row describes’.

The box does not block anything: ‘Import’ remains possible in case the choice is right after all. In the regular sequence (main file, then monitoring list) it does not appear.

**If you choose ‘Update existing elements’ although there are no elements yet,** you get a message instead of a preview saying that the file with the elements must be read in first.

**‘ID is unknown (choose the element type to create it)’.**
When updating, there is no element for this row. The row is skipped. If the element is to be created, choose the element type instead of ‘Update existing elements’.

**‘Element "A-001" is unknown: it is not in the data and is not created by this import’.**
Usually the relationships sheet was read in before the elements. When importing all sheets at once, the order is correct automatically. Otherwise the ID in the column ‘From (ID)’ or ‘To (ID)’ has a typo.

**‘Element "A-2" is unknown or was rejected in this import (Row 3 in sheet ‘Applications’)’.**
The element's row had an error and was not imported, so the relationship is missing too. Fix the error in the row named (it is shown in the preview for the elements sheet); the relationship then comes along with the next import.

**‘… is not allowed between … and …’.**
This kind of relationship does not fit the two element types, for example ‘supports’ from hardware to a capability.

**‘… is not a valid date’ or ‘unknown value’.**
The message names the sheet (for CSV the file), row, column, the value found and, for selection fields, the allowed values, for example: ‘Sheet ‘Applications’, row 3, column ‘Criticality’: unknown value "critical" (allowed: non-critical, important, business-critical)’. If the column in the file has a different name from the field, the field follows, for example ‘column ‘Crit’ (field Criticality)’. For the relationship type, the message lists all relationship types. The API returns the same messages. Correct the file and choose it again. Rows with errors are not imported; the rest is. A single wrong value is enough for the whole row to be missing; the other fields of that row are not imported either. Upper and lower case is not an error. With the drop-down lists of the import templates, such errors do not happen in the first place.

**After an update everything looks as before.**
The old program is still running. A new program file only takes effect once the program has been stopped (Ctrl+C in the terminal) and started again. Then reload the page in the browser.

**A sheet is not recognised.**
In the box ‘Import all sheets at once’, choose the element type under ‘Each row describes’ by hand, or name the sheet like the layer. If it is called ‘Organisation’, the note in the preview says so: for organization units, name the sheet ‘Organization units’, ‘Business units’ or ‘Departments’.

**A manual entry is not overwritten by an import.**
That is intended. If the imported value is to apply again, click ‘Discard manual value’.

**In the target state an element is still there, although an initiative replaces it.**
The initiative needs an end on or before the reference date, must not be ‘on hold’, and the ‘affects’ relationship needs the effect ‘replaces’ or ‘retires’. The side panel of the initiative shows status, end and relationships.

**A replaced element is still shown in the current state, although the initiative is completed.**
That is intended: the current state shows what is in the data; initiatives do not change it. On the element, set the lifecycle to ‘Retired’ or enter ‘Valid until’, or delete the element.

**A colleague has forgotten their password.**
An administrator clicks **New initial password** for this account on the ‘Accounts’ page and passes on the password shown.

**Forgotten password or sign-in locked** (your own account, no other administrator available).
Stop the program (Ctrl+C) and start it once in the same folder with the emergency option, for example on Linux:

`./openeam-linux-amd64 -reset-password max`

The program sets a new initial password, shows it once in the terminal (for example `Neues Startpasswort für max: b39L-VfEg-EfPw-NjBp`), ends all sign-ins of this account, lifts locks, unlocks the account if it was locked, and exits. Then start normally, sign in with the initial password and choose your own straight away. If the only problem is the lock after failed attempts, `-unlock max` is enough; the password then stays the same. In multi-tenant mode a wrong own password when confirming counts as well (initial password, accounts from a file, resetting, archiving, reactivating, deleting, restoring); which step it was is shown in the tab **System log** at the entry ‘Confirmation failed’. If the account does not exist, the program reports „Fehler: ein Konto "…" gibt es nicht“ (error: there is no account "…"). If you use `-data`, give it here as well, in multi-tenant mode also `-multi-tenant`. If the program is still running, the emergency option changes nothing and reports ‘Das Programm läuft schon mit der Datenbank …’ (‘The program is already running with the database …’).

**The page ‘Set up the first administrator’ reports ‘The setup code is not correct’.**
The code is shown in the terminal in which the program is running and is only valid for this run. After a restart, use the new code.

**The sign-in page appears in the middle of your work.**
The sign-in has expired (12 hours without use or 7 days in total) or was ended via the emergency option. Sign in again; changes that were already saved are not lost.

**‘… is already part of …; ‘… is part of …’ would create a cycle.’**
The new ‘is part of’ relationship would close a hierarchy into a circle. The message names the path that already exists, for example ‘BU-001 is already part of BU-003 (via BU-002)’. Remedy: check the hierarchy and delete the wrong one of the relationships involved. When importing, only this row is rejected.

**‘The start (…) is after the end (…) for ….’**
An initiative cannot end before it starts. The program rejects every change after which the valid start would lie after the valid end: in the side panel, when importing (only this row; a relationship to this initiative in the same file is rejected with a reference to the row) and through the API (error `start_after_end`). Remedy: change both dates together in the ‘Dates’ window of the roadmap (see [Roadmap and initiatives](map-and-roadmap.md#roadmap-and-initiatives)), or in the side panel adjust the other date first, for example move the end later first and then the start. The same day for start and end is allowed. Older data with swapped dates stays until one of the two dates is changed; other fields can still be changed. The roadmap shows it with the note ‘Start is after end’.

**‘Not saved: the dates or the status of … have changed since the preview’.**
While the window ‘Consequences of the change’ was open, an import, a delivery or another person changed the start, end or status of this initiative. Nothing was saved, and the data have been loaded again. Look at the dates and make the change again if needed; the window then shows the consequences on the new state.

**The window ‘Consequences of the change’ shows a conflict, although only a date was changed.**
The new manual value differs from an imported value. Both stay, and the one with the higher priority applies (see [Several sources and contradictions](maintaining-and-importing-data.md#several-sources-and-contradictions)). The conflict then also appears in the gap analysis. To go back to the imported value, use ‘Discard manual value’ in the side panel.

**The ‘Undo’ bar is missing after changing a date.**
The bar above the roadmap only appears after ‘Save’ in the ‘Dates’ window, after dragging a bar and after dragging a plan state line (see [Roadmap and initiatives](map-and-roadmap.md#roadmap-and-initiatives)). There is only ever one bar: if you then drag something else, ‘Undo’ only applies to the last change. If you change the start or end with the pencil in the side panel, there is no bar. There, ‘Discard manual value’ takes the manual value back; the value from another source then applies again, if there is one. The bar also disappears after ‘Undo’, after the × and when the page is reloaded.

**On the roadmap ‘+ affects’ and ‘+ serves’ are missing, on the Gaps page ‘Create initiative for this gap’.**
Only architects and administrators see these buttons. Maintainers never create ‘affects’ and ‘serves’, not even for their own initiatives, and do not create elements; they see ‘+ depends on’ at their own initiatives. Readers change nothing. On the Gaps page the button is also missing for every gap at an initiative, including kinds 10 to 13.

**As a maintainer, the pencils are missing and the top says ‘View only’.**
The element is not assigned to you. An architect or administrator enters you in the side panel under ‘Maintainers’ (area ‘Maintenance’), on the element itself or on a parent element of the same type. Then reload the page. If the pencils are also missing on elements with your name, check your role at the top right: the entry only takes effect with the role Maintainer.

**‘You do not maintain ‘…’ (…). You may only change elements for which you are listed under ‘Maintainers’, and their sub-elements.’**
The entry has been removed in the meantime, or another window shows an old state. Reload the page; then the pencils are right again.

**‘You can only create relationships starting from an element you maintain: …’**
As a maintainer, you only create relationships that start at your element. If another element is to point to yours, for example another organization unit that uses your application, whoever maintains that element does it, or an architect.

**“‘affects’ relationships belong to initiative planning and are maintained by architects.”** (likewise ‘serves’)
Initiatives and goals are planned by an architect; maintainers never create these relationships and do not delete them.

**After a name under ‘Maintainers’ it says ‘no effect’.**
The account is locked or does not have the role Maintainer. The entry then gives no rights but remains. Under ‘Accounts’, set the role to Maintainer or lift the lock, or remove the entry.

**At start-up the program reports „die Datenbank hat Schemastand …, dieses Programm kennt nur …“** (the database has schema version …, this program only knows …).
The database has already been used and adapted by a newer version of the program. Older versions then no longer open it. Start the newer version or restore a backup from before that time.

**At start-up: „Start abgebrochen: ohne HTTPS lauscht das Programm nur auf dem eigenen Rechner“** (start aborted: without HTTPS, the program only listens on this computer).
`-addr` contains an address that would be reachable from the network, for example `:8080` or `192.168.1.5:8080`. For working alone, use `-addr 127.0.0.1:8080`; for colleagues on the network, set up HTTPS (see ‘[Sharing with colleagues on the network](operation.md#sharing-with-colleagues-on-the-network)’).

**At start-up: „hinter einem Webserver lauscht das Programm ohne eigenes HTTPS nur auf 127.0.0.1 oder ::1“** (behind a web server without its own HTTPS, the program only listens on 127.0.0.1 or ::1).
`-behind-proxy` is given, but the program is to listen on a network address. If the web server runs on the same computer, use `-addr 127.0.0.1:8080`. If it runs on another computer, also give the program a certificate (`-tls-cert`, `-tls-key`) and have the web server forward via HTTPS.

**At start-up: „Zertifikat oder Schlüssel lässt sich nicht laden“** (certificate or key cannot be loaded) **or „das Zertifikat ist … abgelaufen“** (the certificate expired …).
The files are missing, swapped or do not match each other, or the certificate is no longer valid. Both files must be in PEM format (text, beginning with `-----BEGIN`).

**The browser only shows ‘This address can only be reached through the web server.’**
The program runs with `-behind-proxy` and was called directly instead of via the web server. Open the web server's address, for example `https://landkarte.nordwind.example`. If the message still appears, the address given with `-behind-proxy` does not match that of the web server.

**‘The web server does not send a client address (X-Forwarded-For)’ or ‘The web server reports no HTTPS connection’.**
Part of the web server configuration is missing. For nginx, add the three `proxy_set_header` lines from the example under ‘[Sharing with colleagues on the network](operation.md#sharing-with-colleagues-on-the-network)’ and open the page via `https://`. Caddy sets both by itself.

**The access key can no longer be seen.**
That is intentional: it appears only once, directly after it is created. The tool cannot show it again. Create a new key and revoke the old one.

**‘A key is valid for at most 24 months’ or ‘The expiry date must be in the future’.**
When creating and extending a key, the earliest allowed date is tomorrow and the latest is the same day two years from now. For programs that run longer, extend in good time; 30 days beforehand the note on the accounts page reminds you.

**‘The source … is new. Please set its priority’.**
For a delivery key with a source that does not exist yet, the administrator sets the priority straight away (1 to 100). For an existing source, its priority stays; it can only be changed in the user interface.

**A program gets ‘Not signed in’ (401) with its key.**
The key is missing, was copied incorrectly, has expired or has been revoked; the response says which of these applies. The key must be in the header `Authorization: Bearer …`. Keys only apply to addresses that begin with `/api/v1/`, not to the pages of the user interface. After 20 wrong keys from the same computer, the program answers with ‘Too many requests’ (429) for 15 minutes.

**‘Access keys belong in the header …’ (400).**
The key was in the address, for example `?token=eak_…`. The program rejects this, because addresses end up in web server logs and in the browser history. To be safe, revoke the key, create a new one and send it in the `Authorization` header.

**A service account cannot sign in on the sign-in page.**
That is intentional. Service accounts have no password and work only with access keys. The emergency option `-reset-password` rejects them too.

**Starting again.**
At the very bottom of the ‘Import’ page, click **Delete all data** and confirm. This cannot be undone, except by restoring a backup. So click **Create backup** first. All plan states and all entries under ‘Maintainers’ are deleted as well. Accounts, service accounts, access keys and the audit log are kept; the priorities of the sources are gone afterwards and are set again at the next import. The confirmation names both, what is deleted and what stays. Delivery keys cannot deliver afterwards until their source has a priority again: on the **Accounts** tab, in the section ‘Service accounts and access keys’, an orange note ‘Deliveries are rejected’ appears at the very top, with a field for the priority (suggested: 80) and the button **Set**. It appears only for administrators and only while the priority is missing; after that it disappears.

**A program gets ‘source_without_priority’ (409) when delivering.**
The source of the delivery key has no priority, usually because all data was deleted. The message names the source. Set the priority on the **Accounts** tab, see above; the program then accepts deliveries again.

**A program gets ‘mapping_missing’ (400) when importing a file.**
There is no saved mapping yet for the columns of this file, and the file is not an unchanged import template either. Import the file once in the user interface (‘Import’ page, with the same target); the program then remembers which column is which field. If column headings or their order change, it counts as a new file. Alternatively, the program sends the mapping in the field `mapping`.

**When uploading: ‘The file has more than 2000000 cells and is not read’ (or ‘more than … rows’, ‘more than … columns’, ‘invalid row number’, ‘too large when unpacked’).**
The file exceeds one of the limits from ‘[How the Excel or CSV file must be structured](maintaining-and-importing-data.md#how-the-excel-or-csv-file-must-be-structured)’, or it is damaged and names, for example, a row number that does not exist in Excel. Split the data into several files; open a damaged file in Excel and save it again. Through the API the same message comes with the code `payload_too_large` (413).

**When uploading: ‘The memory for uploaded files is full at the moment’.**
All accounts together (in multi-tenant mode also the other tenants) have just uploaded as many large files as the program keeps in memory. Try again in a few minutes; uploaded files expire after 30 minutes. Through the API you get `rate_limited` (429) with `Retry-After`, also when an account already runs two file imports at the same time.

**‘The uploaded file is no longer available. Please upload it again.’**
More than 30 minutes have passed since the upload, the account has uploaded two more files in the meantime, or the program was restarted. Upload the file again.

**A program gets ‘type_not_allowed’ (403).**
The key is restricted to certain element types, for example only IT systems and hardware, and the delivery concerns a different type, for example an application or a location. If needed, create a key without this restriction.

**A driver is in the group ‘Goals’.**
The field ‘Type’ is empty or set to ‘Goal’; empty counts as a goal. In the side panel choose ‘Driver’ at the field ‘Type’. When importing, the ‘Type’ column must say ‘Driver’ (in German ‘Treiber’).

**The ‘Organization unit’ selection is missing on the map.**
It only appears once there is at least one organization unit that exists in the chosen picture and is not ‘Retired’. You create organization units with ‘+ New element’ or read them in (sheet ‘Organization units’).

**An application has no ‘Used by’ line, although an organization unit performs the capability.**
The application must ‘support’ the capability itself or one of its sub-capabilities; a parent capability is not enough. In addition, elements that are ‘Retired’ and elements that do not exist in the chosen picture do not count. If in doubt, look at the chain in the graph (‘Show dependencies’ on the organization unit).

**‘Changes by reference date’ only shows faded tiles and no figures.**
The reference date is still today. Enter a later day or choose a plan state or an initiative under ‘Target state after …’ (see ‘[Changes by reference date](map-and-roadmap.md#changes-by-reference-date)’).

**The ‘Target state after …’ list shows ‘freely chosen date’, although a plan state was chosen a moment ago.**
The plan state has been deleted in the meantime, perhaps by someone else. The reference date stays; the audit log shows who deleted it. To keep the date, create it again under ‘Plan states …’ (see ‘[Plan states](map-and-roadmap.md#plan-states)’).

**There is no ‘Plan states …’ button.**
It only appears in the views ‘Target state on a date’ and ‘Changes by reference date’, and only for architects and administrators. Readers and maintainers can only choose plan states.

**A plan state line in the roadmap cannot be dragged.**
Only architects and administrators can drag, and only with the mouse. If several plan states are on the same day, they share one line, which cannot be dragged; change the reference date with ‘Plan states …’ on the map instead.

**The initial passwords from ‘Create accounts from a file’ are gone.**
The program shows them only once and does not store them. For each account concerned, click **New initial password** in the tab **Accounts**; the memberships stay.

**‘Create accounts’ stays grey.**
The reason is shown next to it: with ‘All or nothing’ the file has rows with errors (fix them or remove the tick), or the file changes nothing (‘There is nothing to create or change.’).

## What does not work yet

- **Maintainers:** Whole organization units cannot be entered as maintainers, only individual people. Maintainers do not create elements, do not import, and cannot exclude individual fields from maintenance. ‘Maintainers’ can neither be read nor set via the API, and cannot be read in by import. There is no separate start page for maintainers; the filter ‘My elements only’ is the way in.
- **English:** The messages in the terminal at start-up are only available in German. The German version of this guide is `docs/anleitung.md`.
- **Two-factor sign-in, single sign-on, password reset by e-mail:** not available. An administrator resets a forgotten password; for the last administrator, the emergency option helps.
- **Encrypted database:** The database and backups are stored unencrypted in the folder `data`. Anyone who can read it sees everything. Give access to the folder only to the account under which the program runs.
- **Obtaining certificates:** The program does not obtain or renew certificates itself. A web server such as Caddy does this, or you replace the files by hand; the program then loads them without a restart.
- **Container:** There is no ready-made image to download, only the build on your own computer (see ‘[Running in a container](operation.md#running-in-a-container)’). Nothing is prepared for Kubernetes or for several containers with the same database.
- **History per field:** For each source, the program only keeps the current value with person and date. Earlier values only appear as a short text in the audit log (‘old → new’), and only administrators see that. There is no history on the field to browse or to restore from. For imports, the audit log only gives the numbers, not the individual changed values.
- **Export:** The Excel file holds only the valid values, no origin, no accounts, no plan states and no audit log. Other formats (CSV, JSON, ArchiMate) are not available; a single element type or a selection cannot be exported on its own.
- **Exporting or cleaning up the audit log:** The audit log cannot be saved as a file, and the program does not delete old entries by itself; only restoring, resetting and deleting a tenant replace it together with the whole file (see ‘Audit log’ on the page about operation).
- **API for other programs:** Programs can read, deliver and import files with an access key. Withdrawing all deliveries of a source in one go is not possible yet, only value by value in the side panel or element by element via the API. There is no page for browsing the API description.
- **Many users at the same time:** The program works with a single database connection (in multi-tenant mode one per file); all accesses to the same file run one after the other. That is enough for a handful of simultaneous users, not for many.
- **Managing backups:** In single mode, backups can only be created in the user interface; restoring only works with `-restore` while the program is stopped (in multi-tenant mode in the tab **Tenants**). The program only cleans up old automatic backups; you clean up backups made by hand, before an update, replaced ones and, in multi-tenant mode, those before resetting and before archiving yourself in the folder `data`. The program does not copy backups to another computer.
- **Multi-tenant mode:** The program never deletes archived tenants on its own, not even after a period; a deleted tenant cannot be brought back in the program (the last backup in `data/backups/deleted` stays for the operator). A tenant whose file is missing can be neither archived nor deleted. The program does not clean up older backups of a deleted tenant. A template cannot be uploaded in the user interface (the operator puts a finished database into the folder `data/templates`). The program does not clean up the backups made before a reset. Only the system administrator changes the role in a tenant, not the administrator of the tenant. Accounts from a file do not create tenants. An existing installation cannot be switched to multi-tenant mode. `-backup` and `-restore` are not available there; you back up the whole installation by copying the data folder while the server is stopped. Of the bulk exports in the folder `data/exports` the program keeps only the five newest; the number cannot be set. The tab **Audit log** shows only the log of the chosen tenant; changes made in account management are shown in the tab **System log**, without the label and source of access keys.
- **Dependencies as an image:** The graph cannot be saved as an image or printed.
- **Mapping other spellings in selection fields:** If the file says ‘critical’ instead of ‘business-critical’, the row is rejected. There is no prompt that maps such values to an allowed value and remembers the choice for the next import. Workaround: correct it in Excel with Find and Replace, or use an import template with drop-down lists from the start.
- **Import template with initiatives:** The templates contain no initiatives and no ‘affects’ and ‘serves’ relationships. If you want to import initiatives, use the structure of the sample file `nordwind-beispieldaten.en.xlsx` (sheets ‘Initiatives’ and ‘Relationships’ with the column ‘Effect’).
- **Accepting or rejecting imported values:** If an import supplies a value different from a manual entry, it only appears as a deviation. You cannot explicitly reject it and have the rejection remembered. ‘Discard manual value’ works like accepting.
- **Changing details of relationships:** The protocol, effect or description of an existing relationship cannot be edited. Workaround: delete the relationship and create it again.
- **Planned changes to individual values:** You cannot record that a field gets a new value from a certain date. In the target state, ‘changes’ only shows a sign, not a new value.
- **Comparison in the dependencies and with the current state:** The view ‘Changes by reference date’ exists only on the map; it compares the target state today or on a plan state with the target state on the reference date, not the current state. It does not compare values of individual fields or relationships on their own. If the reference date is before the start of the comparison (for example ‘Compare from’ a plan state in 2027 and the reference date today), it reads the changes backwards, without a note: what is removed by the plan state then appears as ‘new’, and new gaps appear as ‘closed’.
- **Preview of consequences:** The program shows the consequences only before a change to the start, end or status of an initiative, not when adding or deleting ‘affects’, not for ‘Discard manual value’ and not through the interface. The preview does not calculate gaps for each plan state. With large data, other people wait while a preview is calculating.
- **Moving bars without a mouse:** Dragging only works with the mouse. There are no keyboard shortcuts on the bar, no announcement for screen readers and no dragging with a finger on a tablet or phone yet. With the keyboard and on touch devices, you change dates with the ‘Dates’ button (see [Roadmap and initiatives](map-and-roadmap.md#roadmap-and-initiatives)).
- **Plan states:** A plan state does not freeze the target state; it always shows today's plan on its reference date. In the roadmap, plan states can only be moved with the mouse, not with the keyboard or a finger, and not when several are on the same day. If a second browser already shows the map and a plan state is chosen there (under ‘Target state after …’ or ‘Compare from’), it checks the plan states at every change of view or reference date: a plan state deleted in the meantime falls back to ‘freely chosen date’ or ‘today’, a moved one brings its new reference date. If no plan state is chosen, it only sees new or changed plan states after the page is reloaded.
- **Overdue initiatives and dependencies:** An initiative that is ‘planned’ or ‘in progress’ and whose end has passed is reported by the gap analysis (kind 10); in the target state it still counts as done. Dependencies between initiatives appear on the roadmap only as text, without arrows. The program does not reject a circular dependency (two initiatives depend on each other); the gap analysis only reports it when the ends differ.
- **Drivers in the dependencies:** The summary under ‘Dependencies’ counts drivers as ‘goal’, for example ‘depends on: 1 goal, …’ for ‘Cut delivery times by 20 %’ (see ‘[Drivers and goals](map-and-roadmap.md#drivers-and-goals)’).
- **Stakeholders in the dependencies:** ‘has a concern about’ has no effect in the dependency graph; a stakeholder has neither dependencies nor impact there.
- **Lead time per element type:** The lead time for the support warning is the same for all element types.
- **Reference date of the gap analysis:** On the ‘Gaps’ tab it always checks as of today, with the current state. Initiatives have no effect there. Only via the API (`/api/v1/gaps?date=…`) can you give a different day, and then too with the current state without initiatives.
