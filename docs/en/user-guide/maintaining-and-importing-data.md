# Maintaining and importing data

[Overview of the user guide](../user-guide.md)

## Importing data

### Importing the sample data: all sheets at once

The sample file `testdata/nordwind-beispieldaten.en.xlsx` contains ten sheets: Notes, Strategy, Capabilities, Applications, IT systems, Hardware, Locations, Data objects, Initiatives and Relationships. The folder `testdata` belongs to the repository; in the downloaded archive, the same files are in the folder `nordwind`.

1. Click **Import** at the top.
2. Under ‘1. Choose a file’, select the file `nordwind-beispieldaten.en.xlsx`. Below it you see ‘nordwind-beispieldaten.en.xlsx: 10 sheets’.
3. Because the file has several sheets, the box **Import all sheets at once** appears. It lists every sheet with its number of rows and suggests what the rows describe. The suggestion comes from the sheet name. The ‘Notes’ sheet is set to ‘(do not import)’ and is not ticked. You can change or untick any row if needed.
4. ‘Source name’ is filled in with the file name, and the priority with 50. You can leave both as they are.
5. Click **Preview all**. For each sheet you see how many rows are new, will change or stay unchanged, and whether there are errors or contradictions. For Nordwind: 110 new, that is 41 elements and 69 relationships. If you import as an architect, the ‘Applications’ sheet also shows a note that the portfolio decision is not imported in 9 rows; only an administrator sets it.
6. Click **Import all**. The button only becomes active after the preview. The top right now shows ‘41 elements, 69 relationships’. The button is then labelled ‘Already imported’ and stays disabled so that nothing is started twice; a new preview enables it again. The same applies to **Import** for a single import.

**Adding the organization units:** The file `testdata/nordwind-fachbereiche.en.xlsx` (sheet ‘Organization units’) adds six organization units to Nordwind (Management board, Sales with the Sales back office as a sub-unit, Production, Finance, IT) and 12 relationships. You import it in the same way, **after** the main file, because its relationships point to the main file's capabilities and applications. If you import it first, you get eleven errors ‘… is unknown’ in the ‘Relationships’ sheet and, above them, the yellow box telling you to import the elements first (see ‘[Common problems](troubleshooting.md#common-problems)’). After the main file, the preview reports 18 new, and afterwards the top right shows ‘47 elements, 81 relationships’.

**Adding drivers and stakeholders:** The file `testdata/nordwind-stakeholder.en.xlsx` (sheets ‘Strategy’, ‘Stakeholders’ and ‘Relationships’) adds two drivers, four stakeholders and 7 relationships to Nordwind, among them six concerns (see ‘[Drivers and goals](map-and-roadmap.md#drivers-and-goals)’ and ‘[Stakeholders and concerns](map-and-roadmap.md#stakeholders-and-concerns)’). The order of the three files is fixed: first `nordwind-beispieldaten.en.xlsx`, then `nordwind-fachbereiche.en.xlsx`, last `nordwind-stakeholder.en.xlsx`, because two concerns come from organization units. If you import it before the organization units, you get two errors ‘Element "BU-001" is unknown …’ and ‘… "BU-002" …’ in the ‘Relationships’ sheet; the other rows are taken over. In the right order the preview reports 13 new, and afterwards the top right shows ‘53 elements, 88 relationships’.

**German version:** `testdata/nordwind-beispieldaten.xlsx`, `testdata/nordwind-fachbereiche.xlsx` and `testdata/nordwind-stakeholder.xlsx` contain the same company with German sheet names, column names and names, for example ‘Vertrieb’ instead of ‘Sales’. There, the IDs of goals, capabilities, initiatives and organization units start with S-, F-, V- and FB- instead of G-, C-, IN- and BU-; all other IDs are the same, as are all figures. The matching monitoring list is `quelle-monitoring.csv`. Both versions can be imported with the user interface in any language. Do not import both into the same database: the IDs A-001 and so on exist in both, and the names would then contradict each other.

The program takes care of the order: elements first, relationships last. If an error in a sheet prevents the run, nothing at all is imported. Individual faulty rows, on the other hand, are only skipped and listed in the preview.

**All or nothing.** If a file should be imported either completely or not at all, tick the **All or nothing** box before the preview. This box is in the ‘Import all sheets at once’ box and under ‘2. Specify what the rows are’; it is off at the start. If the preview then reports even one faulty row, the import button stays disabled, and below it you see in red “‘All or nothing’ is switched on: 3 rows have errors …” (for one row ‘1 row has errors’). Then fix the errors in the file and choose the file again, or untick the box to import the rows without errors. If nothing is imported, no entry is made in the import log either.

### Importing a single file or a single sheet

Nordwind has a second list from its system monitoring: `testdata/quelle-monitoring.en.csv`. It contains the current version or operating system for nine systems, and its details are more accurate than the Excel list. This is how you import it:

1. On the ‘Import’ page, choose the file `quelle-monitoring.en.csv`.
2. Under ‘2. Specify what the rows are’, ‘Update existing elements (by ID)’ is already selected, because the IDs already exist. ‘Column with the ID’ is ‘ID’.
3. Change ‘Source name’ to `monitoring` and set the **priority to 80**.
4. Under ‘Map columns’, the program has assigned each column to a field. Change this if needed.
5. Click **Preview**. Result: 2 changed, 7 unchanged, 2 conflicts. According to monitoring, ProFab ERP has version 8.3 instead of 8.2, and APP01 runs on Windows Server 2019 instead of 2016.
6. Under ‘3. Preview and import’, click **Import**. If you change the mapping, the source or the priority after the preview, the button is disabled again until you create a new preview.

The column mapping is remembered and offered again the next time you import a file with the same headings. If you import the same file again, no duplicate elements are created: the preview then shows 9 unchanged.

For an Excel file with several sheets, a single import works the same way: choose the sheet you want under ‘Sheet’ at the top, then continue with step 2.

Every import appears in the **Import log** at the bottom of the page, with the time, the kind (‘Import’ for a file, ‘Delivery’ for a bulk delivery via the API), who imported it (column ‘By’), file, sheet, source and figures.

### Entering your own data with an import template

There are ready-made Excel templates for your own data. At the very top of the **Import** page, the **Import templates** box has two buttons (only for accounts that are allowed to import):

- **‘Simple’ template (applications only):** one ‘Applications’ sheet with ID, Name, Responsible, Lifecycle status, Vendor support until and Criticality, plus four optional columns for the portfolio (see ‘[Assessing applications for the portfolio](#assessing-applications-for-the-portfolio)’). Good for getting started: with it you can already use the map and the support warnings.
- **‘Inventory’ template (all layers with relationships):** one sheet each for Strategy, Capabilities, Applications, IT systems, Hardware, Locations, Data objects, Organization units and Stakeholders, and a ‘Relationships’ sheet. The ‘Applications’ sheet has the same four optional columns for the portfolio: Business value, Technical quality, Portfolio decision and Assessment rationale. The ‘Organization units’ sheet has Name, Description, Abbreviation, Lifecycle status, State, Valid from, Valid until and Responsible (the head of the unit). The ‘Stakeholders’ sheet has Name, Description, Stakeholder type (internal or external), Lifecycle status, State and Responsible. Initiatives are not included.

The template comes in the language of the user interface: in German `importvorlage-einfach.xlsx` and `importvorlage-standard.xlsx`, in English `import-template-simple.xlsx` and `import-template-inventory.xlsx`, with English sheets, columns, lists, notes and samples. For the import it does not matter which language the file is in.

This is how the templates are built:

- The first row contains the column headings; it stays in place when you scroll. Do not change these headings, and the program will map the columns on import without any manual work.
- **Drop-down lists:** fields with fixed values (such as Lifecycle status or Criticality, and the relationship type in the ‘Relationships’ sheet) offer a list in Excel. The lists are in the ‘Lists’ sheet and match exactly the values the program knows. For Maturity (1 to 5), Business value and Technical quality (1 to 4) and Hierarchy level (1 or more), Excel checks the number.
- **Sample rows:** every sheet with elements contains two or three sample rows shaded grey; their IDs contain ‘SAMPLE’ and the English prefixes (for example A-SAMPLE-1, or BU-SAMPLE-1 for an organization unit), in the German template ‘BSP’ and the German prefixes (for example A-BSP-1, FB-BSP-1). In the ‘Relationships’ sheet of the ‘Inventory’ template there are 21; together the samples make a small map in which everything is connected (from the goal through capability, application and IT system down to the location). A sample driver contributes to the first sample goal. This includes three sample organization units: Sales performs Order processing, Human resources performs HR administration, and the Sales back office is part of Sales and uses Time recording directly. If you import the samples to try things out, Time recording shows ‘Used by’ with all three units. Two sample stakeholders have a concern: the customers (external) about customer satisfaction, the works council (internal) about IT costs; Sales itself also has a concern about customer satisfaction. Dates are stored as real Excel dates (DD/MM/YYYY, in the German template DD.MM.YYYY) and numbers as numbers in the cells, just as you should enter them yourself. The ‘Note’ column says ‘Sample row – delete before importing’. The ‘Note’ column itself is not imported.
- **Notes:** the ‘Notes’ sheet explains the required columns, the date format, the allowed values and the relationship types, and in the ‘Inventory’ template also ‘performs’ (organization unit → capability), ‘uses’ (organization unit → application), ‘has a concern about’ (stakeholder or organization unit → goal or driver), in the row ‘Driver’, how a driver contributes to a goal, and in the row ‘Stakeholders’, what stakeholders are for.

Working with the ‘Inventory’ template:

1. Download the template and open it in Excel.
2. Delete the sample rows and enter your own rows. Each row needs a unique ID. In the ‘Relationships’ sheet, ‘From (ID)’ and ‘To (ID)’ refer to these IDs.
3. Empty sheets can stay in the file; they are not ticked on import.
4. On the ‘Import’ page, choose the file and use **Import all sheets at once**, as with the sample data. The ‘Notes’ and ‘Lists’ sheets are set to ‘(do not import)’.
5. Under ‘Source name’, enter a name of your own, for example `bestand-2026`, and set the priority. ‘manual’ is not allowed as a name; that name belongs to entries made in the side panel.

The ‘Simple’ template has only one sheet with data; it is imported like a single file (see ‘[Importing a single file or a single sheet](#importing-a-single-file-or-a-single-sheet)’). The same applies to the ‘Inventory’ template if only one sheet has rows: the ‘Import all sheets at once’ box then does not appear, and that sheet is already selected under ‘Sheet’. A template can also be imported via the API without a previous import in the user interface, because the program knows the columns of the templates.

If sample rows are still in the file when you import, the preview warns: ‘… rows are sample rows from an import template (ID containing ‘SAMPLE’ or ‘BSP’ …)’. When importing all sheets at once, you get a single note for the whole file instead, for example ‘14 sample rows from an import template in 7 sheets, ID containing ‘SAMPLE’ or ‘BSP’: Strategy: G-SAMPLE-1, G-SAMPLE-2; …’. You can still import, but this would create sample elements. Better: delete the rows in the file and choose the file again.

### How the Excel or CSV file must be structured

- **File types:** Excel (`.xlsx`) and CSV. For CSV, the program recognises semicolon, comma or tab as the separator.
- **First row:** the column headings. If they have the same names as the fields in the program (for example ‘Name’, ‘Version’, ‘Vendor support until’), they are mapped automatically. Upper and lower case do not matter. The names of every language are recognised, whatever the language of the user interface (for example ‘Operating system and version’ and ‘Betriebssystem und Version’), as well as the English keys of the API (for example `os_and_version`) and, for the ID, ‘Key’ or ‘Identifier’.
- **ID:** each row needs a unique ID; in the sample file it is in the ‘ID’ column.
- **One sheet per element type:** if the sheet has the same name as the layer (‘Applications’, ‘IT systems’ …, in German for example ‘Anwendungssysteme’) or ‘Organization units’ (also ‘Business units’ or ‘Departments’), the type is recognised automatically. ‘Organisation’ on its own is not recognised, because that word is reserved for something else. Such a sheet is set to ‘(do not import)’ in the ‘Import all sheets at once’ box, with a note below it, and the preview reports in the yellow box that it is not imported. If you choose it on its own under ‘Sheet’, the note appears in yellow above the preview of the rows. Remedy: name the sheet ‘Organization units’, ‘Business units’ or ‘Departments’, or choose ‘Organization units’ by hand under ‘Each row describes’. Otherwise you choose the type by hand.
- **Relationships** are in a separate sheet whose name contains ‘Relationship’. It needs the columns ‘Relationship type’, ‘From (ID)’ and ‘To (ID)’. Further columns are possible: for data exchange ‘Direction’, ‘Protocol’, ‘Exchange format’, ‘Mode and frequency’, ‘Data objects exchanged’, for initiatives ‘Effect’, and also ‘Description’.
- **Date:** as an Excel date or as text in the format `DD/MM/YYYY` (day first, as in British English), `DD.MM.YYYY` or `YYYY-MM-DD`.
- **Selection fields** (for example Lifecycle status: Planned, Active, Phasing out, Retired) only accept the allowed values. Upper and lower case, spaces at the start or end and double spaces inside the value do not matter: ‘active’, ‘ ACTIVE ’ or ‘phasing  out’ are stored as ‘Active’ or ‘Phasing out’. This also applies to the relationship type (‘RUNS ON’ becomes ‘runs on’). The import also accepts the German names (‘Aktiv’, ‘läuft auf’) and the keys of the API, such as `active` or `runs_on`. Other spellings, such as ‘critical’ instead of ‘business-critical’, are rejected by the program; the preview then lists the allowed values.
- **Numbers:** Maturity must be between 1 and 5, Business value and Technical quality between 1 and 4, Hierarchy level at least 1.
- **Size:** A file may be at most 32 MB when uploaded (10 MB through the API) and have at most 2,000,000 cells, for example 80,000 rows with 25 columns. As in Excel, a sheet has at most 1,048,576 rows and 16,384 columns. Split larger inventories into several files. The program keeps an uploaded file ready for preview and import for 30 minutes, per account the two most recently uploaded.

If you do not use a template, you will find all the fields the program knows in the sample file.

### Exporting the data as an Excel file

If you want to pass on the landscape, evaluate it outside the program or take it into another installation, click **Download as Excel file** in the card ‘Export data’ on the page **Import**. All roles may do this; for readers and maintainers the page is called **Sources**. The browser saves a file such as `openeam-export-2026-12-05.xlsx`, and next to the button it says ‘Export downloaded: …’. The file is in the language of the user interface.

- **Content:** one sheet per element type, also if it is empty, with the column ‘ID’ and all fields; the sheet ‘Relationships’ with ‘Relationship type’, ‘From (ID)’, ‘To (ID)’ and the details of the relationship; and the sheet ‘Notes’ with the time and the numbers, for Nordwind ‘… with 41 elements and 69 relationships.’. Every field holds its valid value, so with several sources the value of the source with the highest priority (see ‘[Several sources and contradictions](#several-sources-and-contradictions)’). Selection values appear as the user interface shows them, dates as Excel dates.
- **Not included:** where a value comes from (sources, priorities, times), accounts (also ‘Maintainers’), derived values such as operating mode and protection need (the program calculates them again when importing), plan states and the audit log.
- **Importing again:** The file can be imported again without manual work, like the sample data with ‘Import all sheets at once’ (see ‘[Importing the sample data: all sheets at once](#importing-the-sample-data-all-sheets-at-once)’), also in a user interface in the other language. All values then come from the one source you give when importing. The sheet ‘Notes’ is skipped.
- **Limits:** The same limits apply as for importing (see ‘[How the Excel or CSV file must be structured](#how-the-excel-or-csv-file-must-be-structured)’), so that every export can be imported again. A larger inventory is refused: ‘The data are too large for an export that can be imported again …’.

In multi-tenant mode the file holds only the chosen tenant (see ‘[Multi-tenant mode](multi-tenant-mode.md#several-tenants-in-one-installation-multi-tenant-mode)’).

## Maintaining data by hand

Everything you enter in the user interface belongs to the source **‘manual’**, priority 90.

### Changing a field

1. In the side panel, click the pencil ✎ next to the field.
2. Enter the value. Date fields have a date picker, selection fields a list.
3. Press Enter or click **Save** to keep it; press Esc or click **Cancel** to discard it. For start, end and status of an initiative, ‘Save’ first shows the consequences (see ‘[Consequences before saving](map-and-roadmap.md#consequences-before-saving)’).

Each field is saved on its own. Afterwards, the origin of the field shows who entered it, for example ‘entered manually by Arno Architekt, priority 90 · 07/11/2026’. If someone saves the same value again, the name and date of the first entry stay. For administrators, every change is also recorded in the audit log with the old and the new value (see ‘[Audit log (administrators only)](operation.md#audit-log-administrators-only)’).

**Example:** Set the version of ProFab ERP to 9.0. From then on, 9.0 applies, and underneath it says ≠ 8.3 according to Import ‘monitoring’ and ≠ 8.2 according to Import ‘nordwind-beispieldaten.en.xlsx’.

Invalid entries are rejected at the field and not saved, for example ‘The name must not be empty.’ or ‘Maturity: 7 is not between 1 and 5’.

Empty fields are collapsed under ‘Empty fields’ and can be filled there in the same way.

### Discarding a manual value and clearing fields

- **Discard manual value** in the origin of the field (under ‘More details and origin’) removes the manual entry. Then the value of the source with the highest priority applies again; for ProFab ERP that is 8.3 again.
- If you clear a field for which an import supplies a value, the program saves ‘(deliberately empty)’ as a manual value. The imported value stays visible as a deviation. If no other source supplies a value, the field is simply removed.

### Assessing applications for the portfolio

Each application has four optional fields. They are in the side panel in the area **Portfolio**, also while they are empty.

- **Business value**, 1 to 4: how well and how strongly does the application support the business? 1 hardly, 2 a little, 3 clearly, 4 indispensable.
- **Technical quality**, 1 to 4: how future-proof and maintainable is it? 1 no longer acceptable, 2 with clear shortcomings, 3 solid, 4 very good.
- **Portfolio decision:** tolerate (keep running, do not extend), invest (extend), migrate (move to a new foundation) or eliminate (replace or switch off).
- **Assessment rationale:** a short sentence on the values and the decision.

There is no middle on purpose: 1 and 2 are low, 3 and 4 are high.

**Who may do what:** whoever may maintain the application enters the values and the rationale. Only an administrator sets, changes and discards the portfolio decision; everyone else sees it without a pencil. If an architect imports a file with this column, the program imports the other columns and leaves the decision out. The preview names each row whose decision differs from the value in effect. With an access key the decision can be read, but not delivered.

**What the program says about it:** below the fields is what it calculates from the data. It never enters any of this by itself.

- **Suggestion:** value and quality high gives ‘invest’, only the value high ‘migrate’, only the quality high ‘tolerate’, both low ‘eliminate’. If one of the two numbers is missing, the program names the missing field.
- **Gaps and hints:** a gap is shown with its severity, the same one as in the [gap analysis](map-and-roadmap.md#gap-analysis) (kinds 16 to 20), such as ‘Eliminate without an initiative’. As long as no application is rated, and in the target state, there are no gaps, only hints (⚠). Also reported: the decision differs from the suggestion and has no rationale, or a high Technical quality does not fit the expired support or the phasing-out lifecycle. With a rationale the hint about the difference disappears; it then says ‘Differs from the suggestion, with a rationale.’
- **Implemented by:** the initiatives that implement the decision, with effect and end, for ‘migrate’ also successors. A click on the ID opens the initiative. ‘eliminate’ needs an initiative with the effect ‘retires’ or ‘replaces’, ‘migrate’ one with ‘replaces’ or a successor, ‘invest’ a planned or running one with ‘changes’; ‘tolerate’ needs nothing. An initiative without an end or with the status ‘on hold’ does not count.
- **Create initiative** (only architect and administrator, while nothing is planned yet): opens the form for a new initiative; ‘affects’ and the matching effect are filled in, and the effect can be changed. Enter start and end right away.
- **Supporting facts:** what the data says about the two ratings, such as criticality, supported capabilities, lifecycle and end of support.

**Example:** In the Nordwind sample data, ProFab ERP has the Business value 4 and the Technical quality 2. The suggestion is ‘migrate’, which is also the decision, and below it says ‘Implemented by IN-001 (replaces, 31/12/2027)’. To try it out, change the Technical quality of SalesPilot CRM from 4 to 2: the suggestion moves from ‘invest’ to ‘migrate’, and it says ‘Differs from the suggestion, with a rationale.’ **Discard manual value** brings back the value from the file. All nine applications are explained in ‘[Example: the Nordwind portfolio](map-and-roadmap.md#example-the-nordwind-portfolio)’.

### Creating a new element

1. On the map, click **+ New element** at the top left.
2. Choose the element type. You create an initiative the same way (element type ‘Initiatives’, or **+ Initiative** on the Roadmap page). The program suggests a free ID; for applications at Nordwind this is ‘A-010’. You can change it.
3. Enter a name and click **Create**.

For organization units it suggests ‘BU-001’ (at Nordwind with organization units ‘BU-007’). If there is no element of a type yet, the suggestion uses the prefix of the language: in the English user interface, for example, G-001 for a goal, C-001 for a capability, IN-001 for an initiative and BU-001 for an organization unit. As soon as elements exist, it uses their prefix. If the ID is already in use, the message ‘The ID A-001 is already in use (Applications).’ appears. After creating the element, its side panel opens; there you add further fields and relationships. The ID is then fixed, so that later imports recognise the element.

**Example: a new organization unit ‘Quality’ that performs process improvement.**

1. **+ New element**, element type ‘Organization units’, name ‘Quality’, **Create**.
2. In the side panel of ‘Quality’, click **+ Add relationship**. The search only offers elements an organization unit can have a relationship with: capabilities, applications, organization units and initiatives.
3. Enter ‘Process’ and choose ‘Process improvement’. Below, there is only one option, already chosen: ‘Quality performs Process improvement’. Click **Add**.
4. The side panel of Process improvement now shows ‘Used by: Quality (performs)’, and ‘Quality’ appears in the ‘Organization unit’ selection.

If ‘Quality’ is to be a sub-unit, search for the parent unit in step three and choose ‘Quality is part of …’.

### Creating and deleting relationships

1. In the side panel, click **+ Add relationship**.
2. **With which element?** Type a name or ID; upper and lower case do not matter. The results are grouped by element type, at most 50; if there are more, ‘… and 12 more, please narrow your search.’ appears below. Without input, the list shows the element types with their number; clicking one shows only that type, as does the ‘Element type’ selection above. Only elements a relationship is possible with are offered. If only one kind of element is possible, for example only goals for ‘+ serves’, the ‘Element type’ selection is missing and the elements are listed at once without input. The arrow keys and Enter choose, Escape clears the search. **Other element** goes back to the search.
3. **How are they connected?** Only the kinds allowed between exactly these two elements are offered, each with the kind as a bold title line and below it as a sentence with both names, the element of the side panel first. Below it, you see what the sentence means and whether it counts for ‘Show impact’, for example ‘If FS01 file server fails, ProFab ERP is affected too.’ or ‘Does not count for ‘Show impact’.’ For ‘affects’, it says instead that the relationship takes effect in the target state: depending on ‘Effect’, the element is added, changes, is replaced or retired. If there is exactly one specific kind, it is already chosen; ‘General dependency’ is always below. If there are several, nothing is chosen, and **Add** reports ‘Please choose one of the kinds.’ in the warning colour above the first kind; the list of kinds then gets a coloured frame. ‘exchanges data with’ appears only once; the field ‘Direction’ says which way the data flows. Between an initiative and a goal, ‘serves’ comes before ‘affects’; between two initiatives, ‘affects’ comes last.
4. For ‘exchanges data with’ you can enter direction, protocol, exchange format, type and frequency as well as the data objects exchanged; for ‘affects’ the effect; for all of them a description.
5. Click **Add**.

**Nordwind example:** In the side panel of ProFab ERP, click **+ Add relationship**, type ‘FS01’ and press Enter. ‘runs on’ is already chosen, with the sentence ‘ProFab ERP runs on FS01 file server’ and ‘If FS01 file server fails, ProFab ERP is affected too.’ below it. Then follow ‘General dependency’ with ‘ProFab ERP depends on FS01 file server’ and ‘ProFab ERP is required by FS01 file server’. **Add** saves the relationship.

The **×** in front of a relationship deletes it after asking for confirmation.

### Deleting an element

At the very bottom of the side panel, open the area ‘Empty fields and deleting’ and click **Delete element**. The confirmation states how many relationships will disappear with it; for APP01 there are 6. This cannot be undone.

### Maintainers and the Maintainer role

Specialists maintain their own part of the landscape without being allowed to change everything. For this there is the role **Maintainer** and, on each element, the line **Maintainers**.

**Entering maintainers (architect or administrator):**

1. Under ‘Accounts’, the administrator creates an account with the role **Maintainer**, at Nordwind for example `pia`, display name ‘Pia Pflege’.
2. In the side panel of ProFab ERP, open the area **Maintenance** and click the pencil ✎ next to **Maintainers**.
3. A list of all people appears, with a tick box for each. For accounts where an entry would have no effect, the reason is shown, for example ‘Lea Lesen (lea) – Reader, entry has no effect’.
4. Tick Pia and click **Save**. The line then shows ‘Pia Pflege’.

**Inheritance:** An entry also applies to all sub-elements of the same type via ‘is part of’. If you enter Pia on the capability Sales, she may also change Quotation; there it says ‘Pia Pflege (via Sales)’. You change inherited entries on the parent element; in the pencil dialog they are listed under ‘Inherited, cannot be changed here’. Inheritance only goes downwards and only within one type: whoever maintains Sales (capability) does not automatically maintain the applications that support Sales.

**When an entry takes effect:** only for an active account with the role Maintainer. A reader with an entry still may not change anything; architects and administrators may change everything anyway. Such entries remain and appear in grey with ‘no effect: role Reader’ or ‘no effect: account locked’. If the person later gets the role Maintainer, they take effect immediately.

**What a maintainer sees and may do:**

- View everything like a reader: map, roadmap, gaps, dependencies, sources.
- On their own elements: pencils on all fields except the portfolio decision, **Discard manual value**, **+ Add relationship** and the × on relationships that start at one of their own elements. Their entries, like all manual entries, belong to the source ‘manual’ and carry their name.
- On other elements, the top says ‘View only: this element is not assigned to you for maintenance. …’, with no pencils.
- **Relationships only from their own element.** The dialog says so briefly at the top and only offers kinds with their own element first, for example ‘ProFab ERP runs on …’. The other element may belong to someone else. A relationship is a statement about its From element: that ProFab ERP runs on a server is part of maintaining ProFab ERP, not part of maintaining the server. ‘affects’ and ‘serves’ (initiatives and goals) are always created by an architect.
- Not allowed: creating or deleting elements, importing, changing priorities, entering ‘Maintainers’.
- With **My elements only** on the map and on gaps, they quickly see what they maintain and what is still open there (see ‘[Filters](map-and-roadmap.md#filters)’).

Every change to the maintainers is recorded in the audit log as ‘Maintainers changed’, for example ‘+ Pia Pflege’ or ‘− Lea Lesen’.

### Priority of manual entries

On the ‘Import’ page, under ‘Sources and priorities’, you find the priority of ‘manual’ and can change it (administrator only). If you lower it below 80, the monitoring list wins again at Nordwind. The source name ‘manual’ cannot be used for an import; so later imports never overwrite manual entries, and their value appears as a deviation.

## Several sources and contradictions

Each source supplies at most one value per field. If several sources supply different values, the following applies:

1. The source with the highest **priority** wins.
2. With equal priority, the more recent delivery wins.

The losing value is not lost. It is shown in the side panel under ‘More details and origin’ in the origin of the field with ‘≠ … according to …’; for key details only the sign ≠ appears at the value; at the top under ‘Action needed’ the field is named with ‘≠ Sources disagree …’, the tile carries the sign ≠, and the gap analysis lists it under kind 5. Even the preview of an import shows contradictions in a separate table ‘Conflicts between sources’.

**Nordwind example:** The Excel list (priority 50) gives version 8.2 for ProFab ERP, the monitoring list (priority 80) gives 8.3. 8.3 applies. If you enter 9.0 by hand (manual, priority 90), 9.0 applies, and 8.3 and 8.2 remain visible.

The priorities of all sources are shown on the ‘Import’ page under ‘Sources and priorities’. You set the priority of an import source when importing; a later import of the same source can change it.
