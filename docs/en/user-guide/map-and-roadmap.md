# Map and roadmap

[Overview of the user guide](../user-guide.md)

## The map

The **Map** page shows the five layers one below the other. The name of the layer is on the left edge (where a short form is used, the full name appears when you hover over it with the mouse). In each layer the elements appear as tiles, in groups:

- goals under ‘Goals’,
- capabilities under their parent capability,
- applications under the capability they support (‘No capability’ if there is none), for Nordwind for example ProFab ERP under ‘Order processing’,
- IT systems and hardware under their location (‘No location’ if there is none).

### Using the map

- **Hovering with the mouse:** the connected tiles are highlighted, the others fade, and the relationships appear as lines. A solid line is a relationship between layers, a dashed line a data exchange, a dotted line ‘replaces’ or ‘depends on’. The ‘Relationship lines’ checkbox switches the lines off.
- **Clicking a tile** opens the side panel on the right. Esc or the × closes it.
- **Reset** sets all filters back to the start.

### Filters

- **View:** ‘Current state today’ shows elements in the state ‘Current’ that are valid today. Valid means: the day lies between ‘Valid from’ and ‘Valid until’, as far as these fields are filled in. Initiatives play no part here; the current state shows what is in the data. ‘Target state on a date’ shows the landscape as it is meant to look on a reference date you choose, including planned elements and the effect of the initiatives (see ‘Target state on a reference date’ below). ‘Changes by reference date’ shows what changes between the target state today and the target state on the reference date (see ‘Changes by reference date’ below).
- **Responsible:** shows only the elements of one responsible party, for example ‘Head of IT’.
- **My elements only** (only for Maintainers, with the number of your own elements): shows only the elements you maintain, including inherited ones. Your own elements without a tile, such as organization units, then appear above the map as links, for example ‘Other elements of mine without a tile: Sales (organization units), Sales back office (organization units)’. The same filter is on the pages ‘Gaps’ and ‘Portfolio’; all are linked.
- **Organization unit** (appears as soon as there are organization units): shows only what an organization unit uses, see ‘Organization units on the map’ below.
- **Lifecycle:** shows only elements with the ticked statuses. If nothing is ticked, all of them appear.
- **Show initiative:** highlights the elements an initiative affects, with a symbol for the effect: ＋ new, ↻ changes, ⊖ replaces, ✕ retires. For ‘New ERP introduction’, ProFab ERP has the ⊖, and FinBook, ShopWerk and APP01 have the ↻.
- **Support lead time (months):** how far in advance expiring support is reported, 12 months by default. The same value applies in the gap analysis; ⚠, the dashed border and the ‘End of support’ colour come from the same calculation as the gap analysis and therefore always show the same elements. Example Nordwind: the ShopWerk web shop has support until 30/06/2028. As long as that is further away than the lead time, nothing is shown. With a longer lead time (about 24 months in the sample company) it turns orange in the ‘End of support’ colour and gets a ⚠ with the note ‘Vendor support ends on 30/06/2028 (within 24 months), no successor’. If there is a successor that only arrives after the end of support, the note names it and its date.

### Colours and symbols

The coloured stripe on the left of each tile follows ‘Colour by’: Lifecycle status, Criticality, Maturity (for capabilities), End of support, Organization units (see ‘Organization units on the map’) or Portfolio decision. The legend above the map explains the colours.

**Colour by ‘Portfolio decision’:** each of the four decisions has its colour, the same as on the page [Portfolio](#portfolio). If the stripe is hatched, there is only the program’s suggestion and no decision yet. Applications with neither and all other elements are grey. The tooltip names the decision or the suggestion.

- **⚠** Support ends within the lead time or has already expired, and there is no timely successor. Only an element that points to the old one with the relationship ‘replaces’ counts as a successor, and only if it is already in place by the end of support: its ‘Valid from’ or, if that is missing, the end of the initiative that brings it with the effect ‘new’ is on or before the end of support. If the successor comes later, the ⚠ stays, and the note names it with its date. A successor with no date at all only counts if it already exists (state ‘Current’ and lifecycle not ‘Planned’). If it is only planned and has no date, the ⚠ stays with the note ‘successor … is planned, but without a date’. An initiative with the effect ‘replaces’ is not enough: ProFab ERP has the ⚠ even though ‘New ERP introduction’ is meant to replace it, because the new ERP does not yet exist as an element.
- **≠** Two sources give different values for a field (see [Several sources and contradictions](maintaining-and-importing-data.md#several-sources-and-contradictions)).
- **↻ on a green background** (only in the target state): an initiative with the effect ‘changes’ is completed by the reference date. The tooltip names the initiative. Not to be confused with the blue ↻ of ‘Show initiative’, which only says that an initiative will change the element.
- **Dashed border:** the element has no relationship at all, or a capability is not supported by any application.
- Elements with the lifecycle ‘Retired’ get no ⚠ and no dashed border.

### Side panel

The side panel is divided into areas. At the top there are always the name, the element type and the ID. If you may not change the element, it says ‘View only.’ below; a maintainer reads ‘You maintain this element.’ at their own elements.

In the target state and in the view ‘Changes by reference date’, a note on the view follows: for an element that does not exist on the reference date, the reason, for example ‘Not in the target state on 01/01/2028: removed by ‘New ERP introduction’ (IN-001, replaces), ending 31/12/2027’; for a completed change, the initiative behind it.

Then the areas, in this order:

- **Action needed** (always open, missing when there is nothing to do): for example ‘⚠ Vendor support ends on 31/12/2026 (within 12 months), no successor’, ‘Gap: Not a single relationship’, ‘Will be replaced by …’, for initiatives the planning gaps. If sources contradict each other, it says ‘≠ Sources disagree on 1 field: Version’; clicking the field name opens the area with the field and jumps to it. The wording is the same as in the gap analysis.
  The ⚠ always refers to today, even in the target state. That is why it is preceded by ‘Today:’ there, and if the element is removed by an initiative, the initiative and its end follow. Example Nordwind, target state on 01/12/2026, ProFab ERP: ‘Today: ⚠ Vendor support ends on 31/12/2026 (within 12 months), no successor · removed with IN-001 on 31/12/2027’. This keeps the need for action visible until the initiative is really finished. The same applies to gaps: in the target state it says ‘Today: Gap: …’, for example for Process improvement ‘Today: Gap: Not supported by any application’. The tooltip of the tile shows the same texts.
- **Relationships (14):** grouped by type. Clicking a name opens its side panel. In the target state, elements that no longer exist on the reference date are marked ‘not in the target state’. To the right of the heading there is **+ Add relationship** (only for people who may change the element): the form opens right below the heading; first search for the other element, then choose how the two are connected (see [Maintaining data by hand](maintaining-and-importing-data.md#maintaining-data-by-hand)).
- **Key details:** three to five fields per kind of element, for applications for example Business purpose, Criticality, Lifecycle status, Responsible and Vendor support until; an empty one is shown with ‘–’ and a pencil. For IT systems and hardware, the derived criticality follows right below. Only the value is shown here, without its origin. If sources contradict each other in one of these fields, the sign **≠** appears next to the value; a click on it jumps to the origin of the field.
- **Portfolio** (applications only): Business value, Technical quality, Portfolio decision and rationale, below them the program’s suggestion, gaps and hints, supporting facts and the initiatives that implement the decision (see [Assessing applications for the portfolio](maintaining-and-importing-data.md#assessing-applications-for-the-portfolio)).
- **More details and origin:** the other filled-in fields with their origin, the derived details with their reason (Deployment model, Protection requirement, Used by) and finally, under **Origin of key details**, the origin of the fields from ‘Key details’. The origin names the source, who entered or imported the value, priority and date, for example ‘Import ‘monitoring’ by Max Muster, priority 80 · 07/11/2026’. If another program delivered the value via the API, it says ‘Delivery’ instead of ‘Import’. Values from before sign-in was introduced carry no name. Below it are deviating values of other sources (‘≠ … according to …’) and, for a manual value, **Discard manual value**.
- **Maintenance:** the line **Maintainers**: who may maintain the element, inherited entries with their origin, for example ‘Pia Pflege (via Sales)’. If a name is followed by ‘no effect: role Reader’ or ‘no effect: account locked’, the entry gives that person no rights (see [Maintaining data by hand](maintaining-and-importing-data.md#maintaining-data-by-hand)). The area is missing if nobody is entered and you may not enter anyone.
- **Tools:** the buttons **Show impact** and **Show dependencies** (see [Dependencies](#dependencies)), for initiatives **Show on the map**, for organization units **Filter on the map**.
- **Empty fields (3) and deleting:** the other empty fields with a pencil, and **Delete element** (only for people who may delete; for everyone else the area is called ‘Empty fields’).

The areas from ‘Relationships’ on open and close with a click on the heading, with the keyboard via Tab and Enter. At first, ‘Relationships’ and ‘Key details’ are open, the others closed. The browser remembers what you open or close, for all elements. Three exceptions: if sources contradict each other in a field of the element, ‘More details and origin’ is open (for a field of the portfolio the area ‘Portfolio’); ‘+ Add relationship’ opens ‘Relationships’; a field you are changing stays visible.

### Calculated details

Three details are not maintained by you; the program calculates them. The side panel always says where the value comes from.

- **Deployment model** of applications and IT systems: from the location where the system ultimately runs. For ProFab ERP: ‘On-premises (own site), derived from location Server room Bielefeld plant’. If the ‘Deployment model’ field itself is filled in, that value applies.
- **Protection requirement** of an application: the highest protection requirement of the data objects it processes. ProFab ERP processes financial postings, among other things, and therefore has ‘very high’.
- **Criticality** of IT systems and hardware, see the next section.

### Inherited criticality

For applications you enter the criticality (non-critical, important, business-critical). A server is as important as the most important thing running on it. That is why IT systems and hardware **inherit** criticality from above:

- Everything that builds on the system via ‘runs on’ or ‘is located in’ counts, across several levels too. The highest value applies.
- Data exchange and ‘depends on’ pass nothing on. Applications inherit nothing.
- Elements that are ‘Retired’ do not count.

Example Nordwind: ProFab ERP, FertigPlus MES and FinBook Accounting run on APP01, all three business-critical. APP01 runs on the virtualisation cluster, and the cluster on Server plant 1 and Server plant 2. So APP01, the cluster and both servers are ‘business-critical’. The side panel of Server plant 1 shows the line ‘Criticality (derived)’ with the text ‘carries business-critical applications FertigPlus MES, FinBook Accounting and ProFab ERP via Virtualisation cluster’. The file server FS01 only carries DocuFlow (important) and ArchivPro (non-critical) and is therefore ‘important’.

In the ‘Criticality’ colour mode, inherited values are **hatched**, and the tooltip of the tile names the origin. This applies on the map and in the dependencies.

An **own value** takes precedence: you can enter a value in the ‘Criticality’ field of an IT system or a hardware item. It applies only to that element. The side panel then also shows what would be derived. The elements below still inherit the highest value of the whole chain: if you set the virtualisation cluster to ‘important’, Server plant 1 and 2 stay ‘business-critical’.

Inheritance follows the view you have chosen. In the current state, what exists today counts. In the target state, what exists on the reference date counts: removed applications no longer pass anything on, new ones count from the moment they appear. For Nordwind, DB01 carries ‘business-critical applications FinBook Accounting and ProFab ERP’ in the current state, but in the target state on 01/01/2028 only ‘business-critical application FinBook Accounting’. The value stays ‘business-critical’; the reason changes. The side panel then also gives the reference date.

### Organization units on the map

Organization units do not get a row of their own; the map stays at five layers. The program works out from the relationships which organization units use an element:

- A **capability** is used by any unit that ‘performs’ it or performs a parent capability. At Nordwind, the Sales unit performs ‘Sales’ and therefore also ‘Quotation’.
- An **application** is used by any unit that ‘uses’ it directly or performs a capability that it supports.
- **IT systems and hardware** are used by any unit that uses an application running on them, across several levels too.
- What a **sub-unit** uses is also used by its parent unit: ProFab ERP is used by the Sales back office and therefore also by Sales (‘via Sales back office’). Not the other way round.
- Elements that are ‘Retired’ do not count, not even as an intermediate link. If the path goes through an element that is ‘Planned’, ‘(planned)’ is added.
- Data objects, locations and goals are not ‘used’.

**Side panel of an element.** Under ‘More details and origin’ there is the line **Used by** with the reason for each organization unit and the number of units. For ProFab ERP: ‘Sales (via Sales back office), Sales back office (via Order processing), Production (via Order processing), Finance (via Purchasing and warehouse; via Finance and controlling)’, with ‘3 units’ below it: the Sales back office counts towards Sales. ‘directly’ means the organization unit uses the application via ‘uses’ (for FinBook Accounting, the Management board). For IT systems and hardware only the names are shown, because the paths get long; the reason is in the tooltip. Clicking a name opens the side panel of the organization unit. If nobody uses the element, the line is missing, for example for Process improvement.

**Side panel of an organization unit.** You reach it through a name under ‘Used by’, through the relationships (‘is performed by …’, ‘is used by …’) or with the **Side panel** button next to the filter. It shows the fields, under ‘More details and origin’ at ‘Applications used’ the number of applications (including sub-units; 5 for Sales), the relationships (‘performs’, ‘uses’, ‘is part of’, ‘consists of’) and, under ‘Tools’, the **Filter on the map** button. ‘Show dependencies’ shows the unit's whole landscape in the graph.

**‘Organization unit’ filter.** The list shows the organization units by hierarchy, with sub-units indented. Once a unit is selected, these stay visible: the capabilities the unit performs, the applications it uses, the IT systems and hardware beneath them, and the goals its capabilities contribute to. For Sales that is 16 tiles: 1 goal, 3 capabilities, 5 applications, 4 IT systems and 3 hardware items. The **including sub-units** checkbox is on at the start. Without it, only what the unit uses itself counts: for Sales, Order processing and ProFab ERP, which only the Sales back office uses, then disappear; 14 tiles remain. The filter also applies in the graph.

**Colour by ‘Organization units’.** The stripe shows how many units use an element: grey none, blue one, purple several (shared element). Sub-units count towards their parent unit. At Nordwind, ProFab ERP, FinBook Accounting, DocuFlow DMS, TravelEasy, Order processing and almost all servers are purple; Process improvement, the core switch and the cloud backup storage are grey.

**In the target state** everything applies as of the reference date: initiatives take effect, and ‘Planned’ counts as in operation. In the target state on 01/01/2028, ProFab ERP has been replaced. The Sales back office then no longer uses any application, and in the side panel the line is called ‘Used by (in the target state on 01/01/2028)’.

### Drivers and goals

The Strategy layer knows two kinds of element: **goals** that the company wants to reach, and **drivers**, the reasons for them, such as a law, a market trend or a customer wish. The field **Type** says which of the two an element is: ‘Goal’ or ‘Driver’. If the field is empty, the element counts as a goal; this mainly concerns data created or imported before drivers existed. A driver points with ‘contributes to’ to the goal it motivates.

The Strategy row of the map has two groups: **Drivers** on the left, **Goals** on the right. If there are no drivers, it shows only ‘Goals’. If there are stakeholders, they stand above in a row of their own, **Stakeholders** (next section); without stakeholders this row is missing. The ‘Organization unit’ filter hides stakeholders and drivers. On a narrow screen all groups stand one below the other, and the row becomes taller.

The Nordwind main file contains no drivers. The additional file `nordwind-stakeholder.en.xlsx` (see ‘[Importing the sample data: all sheets at once](maintaining-and-importing-data.md#importing-the-sample-data-all-sheets-at-once)’) brings two: ‘Customers expect shorter delivery times’ contributes to ‘Cut delivery times by 20 %’; ‘New data protection regulation’ contributes to no goal, because Nordwind has no goal for it yet. The gap analysis therefore reports it as kind 14 ‘Driver without a goal’ (see [Gap analysis](#gap-analysis)).

**Example: driver ‘Price pressure from new competitors’ for the goal ‘Cut delivery times by 20 %’.** The starting point is Nordwind with all three files; you create the driver by hand.

1. On the map click **+ New element**, element type ‘Strategy’, name ‘Price pressure from new competitors’, **Create**. The program suggests the ID ‘G-005’ (with the main file only, ‘G-003’).
2. In the side panel click the pencil ✎ at the field **Type**, choose ‘Driver’ and save. The element moves to the group ‘Drivers’ in the Strategy row.
3. **+ Add relationship**, type ‘delivery’ and choose ‘Cut delivery times by 20 %’, not the driver ‘Customers expect shorter delivery times’. Between two strategy elements the dialog offers several kinds; choose the top one: ‘contributes to’ with the sentence ‘Price pressure from new competitors contributes to Cut delivery times by 20 %’ and the explanation ‘Price pressure from new competitors helps to reach the goal Cut delivery times by 20 %.’ Not the second one, ‘receives contributions from’: it reverses the direction. **Add**.

Until the third step, the gap analysis reports the new driver as kind 14 ‘Driver without a goal’ next to ‘New data protection regulation’, and, because it has no relationship at all yet, also under kind 4. Afterwards kind 14 only shows ‘New data protection regulation’. When importing, enter ‘Driver’ in the ‘Type’ column of the ‘Strategy’ sheet and ‘contributes to’ from the driver to the goal in the ‘Relationships’ sheet; the ‘Inventory’ template and `nordwind-stakeholder.en.xlsx` contain examples.

**Drivers in the dependencies.** In the dependency graph, ‘contributes to’ acts from the driver to the goal. For ‘Cut delivery times by 20 %’, ‘What does the element depend on?’ therefore shows the drivers. The summary counts them as goals: it reads “‘Cut delivery times by 20 %’ depends on: 1 goal, 2 capabilities, 6 applications, 2 IT systems, 3 initiatives”, and the ‘1 goal’ is the driver ‘Customers expect shorter delivery times’; after the example it says ‘2 goals’. The tiles below show the drivers correctly.

The next section describes stakeholders and their concerns.

### Stakeholders and concerns

A **stakeholder** is a group with a concern about the strategy, such as the customers, an authority or the works council: the name of a group or role, not an individual person. The field **Stakeholder type** says whether the group belongs to the company (‘internal’) or not (‘external’). The concern is the relationship **has a concern about** from the stakeholder to a strategy element; seen from the strategy element it is called **is a concern of**. An organization unit can also have a concern; it does not need a stakeholder of its own for that.

A concern can reach a goal in two ways:

- **Directly at the goal** (the short way): ‘Management board has a concern about Cut delivery times by 20 %’.
- **Through a driver** that contributes to the goal: ‘Customers has a concern about Customers expect shorter delivery times’, and this driver contributes to ‘Cut delivery times by 20 %’. This way you also record the reason.

**Nordwind.** The additional file `nordwind-stakeholder.en.xlsx` contains four stakeholders: Customers, Suppliers and Data protection authority (external), and the Works council (internal). It shows both ways: the Management board and the Suppliers have a concern directly about ‘Cut delivery times by 20 %’, the Customers and Sales about the driver ‘Customers expect shorter delivery times’. The Works council and the Data protection authority have a concern about the driver ‘New data protection regulation’. Nobody has a concern about ‘End-to-end digital order processing’.

**On the map** the stakeholders stand in the Strategy row in a row of their own, **Stakeholders**, above drivers and goals, only if there are stakeholders. Their tiles behave like all others: pointing at or clicking one highlights the goals and drivers it has a concern about, with a line if ‘Relationship lines’ is on, and the number in the row header counts them (for Nordwind with all three files ‘8 of 8’). The ‘Organization unit’ filter hides stakeholders and drivers. ‘Has a concern about’ has no effect in the dependencies: for a stakeholder they show ‘does not depend on any other element’ and ‘Nothing affected’.

**Creating a stakeholder by hand**:

1. On the map click **+ New element**, element type ‘Stakeholders’, name ‘Auditors’, **Create**. The program suggests the ID ‘SH-005’.
2. In the side panel click the pencil ✎ at the field **Stakeholder type**, choose ‘external’ and save.
3. **+ Add relationship**, type ‘order’ and choose ‘End-to-end digital order processing’, then ‘has a concern about’ and **Add**. The tile ‘Auditors’ now stands in the row ‘Stakeholders’.

In the side panel of the goal the relationship shows as ‘is a concern of Auditors’. If you start at the goal, choose ‘+ Add relationship’ there, search for the stakeholder and take ‘is a concern of’; this gives the same relationship.

**Gap kind 15 ‘Goal without a stakeholder’** reports every goal that neither a stakeholder nor an organization unit has a concern about, not even through a driver or a sub-goal that contributes to it. The kind only appears on the **Gaps** page from the first concern on; until then it is missing, so that a map without stakeholders is not full of gaps. For Nordwind with all three files it reports ‘End-to-end digital order processing’ with ‘Nobody has a concern about this goal’; after the three steps above it shows ‘No gaps of this kind.’ There is no button ‘Create initiative for this gap’ here. The exact rule is under [Gap analysis](#gap-analysis).

**Example: goal ‘Comply with data protection’.** The driver ‘New data protection regulation’ appears under kind 14, because Nordwind has no matching goal. This is how it is created:

1. **+ New element**, element type ‘Strategy’, name ‘Comply with data protection’, **Create**. The field ‘Type’ can stay empty; the element then counts as a goal. On the **Gaps** page it now appears under kind 4 (no relationship yet) and under kind 15 (no concern yet).
2. On the map click ‘New data protection regulation’, **+ Add relationship**, type ‘data protection’ and choose ‘Comply with data protection’, not the Data protection authority. Choose the top kind, ‘contributes to’, **Add**.

Afterwards kind 14 reports no gap any more, and ‘Comply with data protection’ appears neither under kind 4 nor under kind 15: the Works council and the Data protection authority have a concern about the driver, and through ‘contributes to’ that also counts for the goal.

**Import.** The ‘Inventory’ template has the sheet **Stakeholders** with Name, Description, Stakeholder type (internal or external), Lifecycle status, State and Responsible; the concern goes into the ‘Relationships’ sheet as ‘has a concern about’ from the stakeholder or the organization unit to the goal or driver (see ‘[Entering your own data with an import template](maintaining-and-importing-data.md#entering-your-own-data-with-an-import-template)’).

### Target state on a reference date

With ‘View: Target state on a date’ and a date, the map shows how the landscape is meant to look on that day. For this the program calculates:

- **Validity:** an element appears from ‘Valid from’ and disappears after ‘Valid until’, as far as these are filled in. Planned elements (state ‘Target’) appear too.
- **Initiatives:** an initiative takes effect if its **end** is on or before the reference date. The start does not count, and an initiative without an end has no effect. Initiatives with the status ‘on hold’ never take effect. ‘planned’ and ‘in progress’ take effect at their end, as if the plan were kept; so does ‘completed’.
- **Effect ‘replaces’ or ‘retires’:** the element is gone from the end of the initiative, already on the end date itself.
- **Effect ‘new’:** the element only appears from the end of the initiative. If ‘Valid from’ is filled in, that date applies.
- **Effect ‘changes’:** the element stays and gets the green ↻ from the end.

**Target state after …:** next to the reference date there is a list with two groups. Under ‘Plan states’ are the saved plan states (next section), under ‘Initiatives’ the initiatives that can take effect, sorted by end (those on hold and those without an end are missing). If you choose, for example, ‘New ERP introduction (31/12/2027)’ under ‘Initiatives’, the reference date jumps to 31/12/2027, and ProFab ERP is already gone. If several initiatives end on the same day, they share one entry. If you change the date by hand, the list shows ‘freely chosen date’ again.

**Next change:** beside it, a line names the next day after the reference date on which the picture changes, with the initiative and the elements affected. An element's own ‘Valid from’ in the future is also such a day; the line then says “own ‘Valid from’”, for example “01/01/2027: own ‘Valid from’ – Cloud CRM is added”. If an element has its own ‘Valid from’, it is added on that day and not at the end of an initiative with the effect ‘new’, whether that date is earlier or later. Under ‘Initiatives’, the ‘Target state after …’ list only contains the ends of initiatives. For Nordwind, seen from today, the line says ‘31/03/2027: Legacy archive migration – ArchivPro (legacy system) is removed; DocuFlow DMS is changed’. A click sets the reference date to that day; this way you move on date by date: 30/06/2027 (server hardware), 31/12/2027 (new ERP). After the last date it says ‘no further change planned’. The line also appears in the current state; a click then switches to the target state.

Above the map, a note box with a blue border sums up what is removed by initiatives and what is **new** on the reference date. New is everything that exists on the reference date but not yet today, with the reason in brackets: its own ‘Valid from’ (‘New: Cloud CRM (from 01/01/2027)’) or the initiative with the effect ‘new’ (‘New: Cloud CRM (IN-001)’). Anything that already exists today, for example because of an initiative that has already ended, is not new. The figure next to each layer (‘7 of 9’) shows how many elements exist on the reference date.

**Example Nordwind, reference date 01/01/2028 (after the ERP change):** the box reports ‘Removed by initiatives: ProFab ERP (IN-001), ArchivPro (legacy system) (IN-002), Server plant 1 (IN-003), Server plant 2 (IN-003). 5 elements have a completed change (↻).’ The applications show ‘7 of 9’, the hardware ‘2 of 4’. FinBook Accounting, ShopWerk Webshop, APP01, DocuFlow DMS and the virtualisation cluster carry the green ↻. On the reference date 01/12/2026 ProFab ERP is still there, because ‘New ERP introduction’ only ends on 31/12/2027. The cloud backup storage from ‘Introduce cloud backup’ (end 31/10/2026) already exists today and is therefore not listed under ‘New’.

The same target state applies in the dependencies (see [Dependencies](#dependencies)) and to inherited criticality. Values of individual fields do not change in the target state: even after ‘changes’, today's value is shown there.

There is one exception for the **lifecycle**: an element that is ‘Planned’ and exists on the reference date is in operation in the target state. The side panel then shows ‘Active (in the target state, stored: Planned)’, the ‘Lifecycle’ colour shows it in green, and the Lifecycle filter counts it under ‘Active’, on the map as well as in the dependencies. Nothing is stored; in the current state and in the gap analysis it stays ‘Planned’. Other values (‘Phasing out’, ‘Retired’) stay as they are in the target state too.

### Plan states

A **plan state** is a reference date with a name, for example ‘End 2027’ on 31/12/2027. It only keeps a name, the reference date and a description, not a copy of the landscape. If you choose it, the map shows the target state on its reference date, as the initiatives are planned now. If someone later moves an initiative, the same plan state looks different afterwards.

- **Choose:** in the view ‘Target state on a date’ (and ‘Changes by reference date’), the group ‘Plan states’ under ‘Target state after …’ lists name and reference date, sorted by date. A click sets the reference date. The box above the map then names the plan state, for example ‘Target state for plan state ‘End 2027’ (31/12/2027):’. The choice also applies in the dependencies. All roles see the plan states.
- **Create, change, delete:** only architects and administrators, with the button **Plan states …** next to the list. The window shows the list with reference date and description. **Keep the current reference date as a plan state** opens a form with the reference date of the map and a suggested name (‘Target state 31/12/2027’); after saving, the new plan state is chosen. **Change** opens the same form for an entry; if this plan state is chosen, the map jumps to the new reference date. **Delete** asks first and cannot be undone; elements and initiatives stay as they are. You can also change the reference date in the roadmap by dragging the line of the plan state (see ‘[Plan states in the roadmap](#plan-states-in-the-roadmap)’).
- **Name:** required and unique, ignoring upper and lower case and spaces; so ‘end 2027’ is not possible if ‘End 2027’ already exists. The message appears directly below the field, as does one for a missing reference date. Several plan states on the same day are allowed, and so is a reference date in the past.
- **Compare from:** in the view ‘Changes by reference date’, the list **Compare from** to the left of the reference date offers ‘today’ (the default) and the plan states. If you choose a plan state there, the map compares the target state on its reference date with the target state on the reference date on the right; the reference date itself stays as it is. The box names both sides with name and date, for example ‘Changes between plan state ‘Mid 2027’ (30/06/2027) and plan state ‘End 2027’ (31/12/2027):’. If both sides have the same reference date, the box says that there are no changes.
- **Deleted while chosen:** if someone else deletes a plan state you have chosen, the reference date stays, and the list shows ‘freely chosen date’ the next time the page loads, without an error message. If it was chosen under ‘Compare from’, that list shows ‘today’ again afterwards.
- Creating, changing and deleting are recorded in the audit log, a change with the old and the new value. Through the API, plan states can only be read (`/api/v1/plans`, see [API](api.md)). ‘Delete all data’ deletes them as well.

**Example Nordwind:** as an architect, choose ‘Target state on a date’, then the initiative ‘New ERP introduction (31/12/2027)’ under ‘Target state after …’, then ‘Plan states …’ and ‘Keep the current reference date as a plan state’. Change the name to ‘End 2027’ and save. The list now shows ‘End 2027 (31/12/2027)’, and the box starts with ‘Target state for plan state ‘End 2027’ (31/12/2027):’ and, as in the example above, reports ProFab ERP, ArchivPro (legacy system), Server plant 1 and Server plant 2 as removed.

**Example Nordwind, compare from a plan state:** also create a plan state ‘Mid 2027’ with the reference date 30/06/2027. Then choose ‘View: Changes by reference date’, the plan state ‘End 2027’ under ‘Target state after …’ and the plan state ‘Mid 2027’ under ‘Compare from’. The box reports ‘Elements: removed 1, new 0, changed 3. Gaps: closed 1, new 2, different severity 0.’ From today instead of from ‘Mid 2027’ there are 4 removed and 5 changed elements: what has already happened by 30/06/2027 no longer counts in the comparison from ‘Mid 2027’.

### Changes by reference date

With ‘View: Changes by reference date’ the map shows what changes between the target state today and the target state on the reference date. Instead of from today, ‘Compare from’ can also compare from a plan state (section ‘Plan states’). Reference date, ‘Target state after …’ (also with a plan state) and ‘Next change’ work as in the target state; if a plan state is chosen, the box names it. Only elements and gaps are compared; the view does not compare values of individual fields or relationships on their own.

- **Signs on the tiles:** A red **−** means: removed by the reference date (the name is struck through, the tile stays visible). A blue **+** means: new by the reference date, through an initiative with the effect ‘new’ or through its own ‘Valid from’. A green **↻** means: an initiative with the effect ‘changes’ ends by the reference date. A **⚑** means: a gap appears at this element, one disappears, or its severity changes. The tooltip names the initiative with its effect and end.
- **Faded tiles** do not change. With the box **Changes only** they disappear, and only the tiles with a sign remain.
- **Box above the map:** It counts the elements (removed, new, changed) and the gaps (closed, new, different severity). Under ‘New gaps’ there is the list of new gaps; clicking a name opens the side panel. If a gap only appears because a relationship with a removed element is lost, the reason is given, for example ‘Relationship ‘supports’ is removed with IN-001 (ProFab ERP)’.
- **Side panel:** At the top it says what changes at this element by the reference date and through which initiative, below that the gaps that are new here, disappear or change their severity. If nothing changes, it says ‘No change to this element by …’.
- For this, the program checks **gaps** in the target state on both days, with the lead time from each day. Only elements that exist on that day count, and only relationships between such elements. The ‘Gaps’ tab stays at the current state today.
- If the reference date is today, there is nothing to compare; the box then asks for a later reference date. A reference date before today is allowed; the view then shows what has been added or removed since, in the opposite direction.

**Example Nordwind, reference date 01/01/2028, compared from 07/11/2026:** The box reports ‘Elements: removed 4, new 0, changed 5. Gaps: closed 1, new 4, different severity 1.’ ProFab ERP, ArchivPro (legacy system), Server plant 1 and Server plant 2 are marked with −, FinBook Accounting, ShopWerk Webshop, DocuFlow DMS, APP01 and the virtualisation cluster with ↻. Under ‘New gaps’ you find Order processing and Purchasing and warehouse with ‘Not supported by any application – Relationship ‘supports’ is removed with IN-001 (ProFab ERP)’. For APP01 the severity of the support gap rises from medium to high. The support gap of ProFab ERP is closed because ProFab ERP is removed.

In this view, the dependencies (see [Dependencies](#dependencies)) show the target state on the reference date. The API returns the same under `/api/v1/compare` (see [API](api.md)).

## Roadmap and initiatives

The **Roadmap** page shows the initiatives as bars on a timeline in months. The red line marks today.

- On the left, each initiative shows its name, below it the status, period and responsible people, and below that the elements affected, by effect, and the goals the initiative serves. For Nordwind, for example, ‘Renew server hardware at Bielefeld plant: replaces: Server plant 1, Server plant 2 · changes: Virtualisation cluster’ or ‘Legacy archive migration: retires: ArchivPro (legacy system) · changes: DocuFlow DMS · serves: End-to-end digital order processing’.
- The colour of the bar shows the status.
- At the top you can filter by status and responsible people. At first, completed initiatives are hidden; for Nordwind, ‘Introduce cloud backup’ only appears once you tick ‘completed’.
- **Search** finds initiatives by name or ID, ignoring upper and lower case; ‘erp’ finds ‘New ERP introduction’.
- **Goal** only shows initiatives that serve this goal (relationship ‘serves’); ‘without goal’ shows the others. **ADM phase** filters by the text in the ADM phase field, exactly as it was entered; for Nordwind, ‘E – Opportunities and Solutions’ gives two initiatives.
- **Period from … to** only shows initiatives whose period touches this period: an initiative counts if its end is on or after the ‘from’ date and its start is on or before the ‘to’ date. An initiative that ends exactly on the ‘from’ date is therefore still included. One field may stay empty. Initiatives without dates drop out as soon as a period is entered. At first both fields are empty, and no period applies.
- At the top right you can see how many initiatives are shown, for Nordwind at first ‘4 of 5 initiatives’. The filters only apply here, not on the map, and stay as they are when you change dates.
- Clicking a name or a bar opens the side panel.
- Initiatives without a start or end are listed at the end with ‘no date’.
- The diamond ◆ at the end of the bar shows from when the initiative takes effect in the target state. For ‘on hold’ it is hollow (◇), because initiatives on hold never take effect.
- The **Target state at end** button below the name opens the map in the target state at the end of this initiative. For Nordwind, for ‘Renew server hardware at Bielefeld plant’ it shows the target state on 30/06/2027, without Server plant 1 and Server plant 2.

You create initiatives by import (sheet ‘Initiatives’) or by hand with the **+ Initiative** button at the top of the Roadmap page. It opens ‘New element’ with the element type ‘Initiative’ (see [Maintaining data by hand](maintaining-and-importing-data.md#maintaining-data-by-hand)). There you can enter the start, end, status (‘planned’ by default) and responsible straight away. After ‘Create’ the initiative is in its place on the roadmap and selected. Which elements an initiative affects is recorded in ‘affects’ relationships with their effect; you add these afterwards in the side panel, most quickly with the buttons in the row (next section). On the map, ‘Show initiative’ makes them visible (see [The map](#the-map)).

### Adding relationships from the row

Architects and administrators see the buttons **+ affects** and **+ serves** below each initiative. They open the side panel of the initiative with the form for a new relationship. The kind is shown at the top, for example ‘Relationship: affects’; it cannot be changed there (use **+ Add relationship** in the side panel for that). The cursor is in the search field below ‘With which element?’. For ‘+ affects’ you search for the element and, if needed, choose the effect (new, changes, replaces, retires); for ‘+ serves’ the search finds only goals; then the ‘Element type’ selection is missing and the goals are listed at once. After the choice, the form shows the sentence with both names and its explanation, for example ‘Legacy archive migration serves End-to-end digital order processing’. ‘Add’ saves the relationship as a manual entry; the row shows it at once, for example ‘serves: End-to-end digital order processing, Cut delivery times by 20 %’. ‘+ serves’ is missing as long as there is no goal.

The buttons are on the left of the row; the side panel on the right does not cover them, even when it is already open for another initiative. Maintainers and readers do not see the buttons: only architects and administrators create ‘affects’ and ‘serves’ (see ‘[Maintainers and the Maintainer role](maintaining-and-importing-data.md#maintainers-and-the-maintainer-role)’). The effect of an existing ‘affects’ relationship cannot be changed; to do so, delete the relationship in the side panel and add it again.

### Dependencies between initiatives

If one initiative has to wait for another, record this with the relationship ‘depends on’. The button **+ depends on** in the row opens the side panel like ‘+ affects’; the search finds only initiatives. Architects and administrators see the button at every initiative, maintainers only at initiatives they maintain (the prerequisite may belong to someone else), readers never.

The row names the dependency in both directions, without arrows: at the dependent initiative ‘depends on: …’, at the prerequisite ‘prerequisite for: …’. Below, marked with ⚠, are the gaps of kinds 10 to 13 of the initiative (see [Gap analysis](#gap-analysis)), for example ‘⚠ Serves no goal’. Example for Nordwind: at ‘Renew server hardware at Bielefeld plant’ (end 30/06/2027), choose ‘New ERP introduction’ (end 31/12/2027) with ‘+ depends on’ and press ‘Add’. The row then shows ‘depends on: New ERP introduction’ and ‘⚠ Ends 30/06/2027, before its prerequisite ‘New ERP introduction’ (IN-001, end 31/12/2027)’, and the row of ‘New ERP introduction’ shows ‘prerequisite for: Renew server hardware at Bielefeld plant’. Like the gap analysis, the notes apply to today. You delete the relationship in the side panel under ‘Relationships’.

### Many initiatives: grouping and scrolling

**Group by** arranges the initiatives shown under headings: by goal, status, responsible or ADM phase. Each heading shows the number of its initiatives, for Nordwind by goal for example ‘End-to-end digital order processing · 3 initiatives’ and ‘without goal · 1 initiative’. An initiative that serves two goals appears under both goals; the number at the top right still counts it once. By ADM phase, the grouping uses the text as it is in the field; two phases written differently give two groups. Clicking a heading collapses the group (▸) and expands it again (▾). Changing dates, dragging and Undo work in groups in the same way; collapsed groups stay collapsed. At first nothing is grouped. The browser remembers your choice for next time; it does not apply on another computer or in another browser. Collapsed groups are not remembered.

With many initiatives, the roadmap scrolls inside its own frame; the row with the time axis stays at the top. Depending on the period and the width of the window, the axis shows months, quarters (‘Q1 27’) or years, so that no label is cut off.

### Plan states in the roadmap

Each plan state (see ‘[Plan states](#plan-states)’) appears in the roadmap as a vertical dashed line on its reference date, through the time axis and all rows. The line stands at the end of the day, exactly where the diamond of an initiative ending on that day stands: such initiatives are part of the target state of the plan state. Below the time axis is the row **Plan states** with the names; if names are too close together, they are placed one below the other. If you point at a line or a name with the mouse, the name, reference date and description appear. Several plan states on the same day share one line; the row shows the first name with ‘+1’ (or more), and the tooltip lists all of them.

Clicking a line or a name opens the map in the target state with this plan state under ‘Target state after …’; with several on the same day it is the first one, the target state is the same. You can also reach the names with the Tab key and open them with Enter. Plan states outside the period shown have no line. The tick box **Show plan states** at the top hides the lines and the row; at first it is ticked, and the browser remembers your choice. All roles see the lines.

**Moving a plan state:** architects and administrators drag a line with the mouse to another day; the tooltip of the line then ends with ‘Drag to move the reference date.’ While dragging, the name with the new date appears at the top of the time axis; one step is one day. Escape cancels, and the line jumps back. When you release the mouse, the new reference date is saved, without the window ‘Consequences of the change’, because a plan state changes nothing in the data. Above the roadmap you then see, for example, ‘Reference date of ‘Mid 2027’ changed (30/06/2027 → 15/07/2027).’ with **Undo**; it sets the old reference date again, even if someone else has changed it in the meantime. Name and description stay. A line with several plan states on the same day cannot be dragged; its tooltip refers to ‘Plan states …’ on the map. If someone else has deleted the plan state in the meantime, the roadmap says so, and the line disappears. Readers and maintainers do not drag; for everyone, a click opens the target state. You cannot drag with the keyboard or a finger; use ‘Plan states …’ on the map instead.

**Example Nordwind:** with the plan state ‘End 2027’ from [The map](#the-map), the roadmap shows a dashed line on 31/12/2027, exactly at the diamond of ‘New ERP introduction’. Clicking ‘End 2027’ in the row ‘Plan states’ shows the map with ‘Target state after … End 2027 (31/12/2027)’, without ProFab ERP.

### Changing dates

Below the name of each initiative is the **Dates** button, or **Set dates** for an initiative without dates. It opens a small window with start and end. ‘Save’ first shows the consequences (see ‘Consequences before saving’) and then changes both in one step. It saves a manual value (source ‘manual’), as a change in the side panel does. If the start is after the end, the message appears below the field and nothing is saved. The same applies to a date that does not exist (for example 31/09/2027: ‘Not a valid date’) and to a field that had a date and was cleared (‘Please enter a date’). To remove a date, use the side panel. A field that was already empty may stay empty, so ‘Set dates’ also works with just the start. Only people who may change the initiative see these buttons (architects, administrators, and maintainers for their own initiatives); readers only see ‘Target state at end’.

After saving, the bar ‘Dates of … changed.’ appears above the roadmap with the **Undo** button. It restores the previous dates, once and until the next change. If an import or another person has changed the dates in the meantime, Undo changes nothing and reports: ‘Cannot undo: the dates of … have changed in the meantime, for example by an import. Nothing was changed.’ The × closes the bar. Undo is only offered after the ‘Dates’ window and after dragging a bar, not after a change with the pencil in the side panel; there, **Discard manual value** takes the manual value back, and the value from another source applies again, if there is one.

A lock 🔒 after the period means that a source with a higher priority than ‘manual’ delivers this date. The note at the lock and at the top of the ‘Dates’ window names it; for an import source of your own called ‘Project planning’ with priority 95, for example ‘End: the value from ‘Project planning’ (priority 95) applies; a manual value would not take effect.’ You can still save in the ‘Dates’ window; but the manual value only applies once the priority is changed. The notice above the roadmap says so after saving, and the bar of the initiative stays where it was. A bar with a lock cannot be dragged (see ‘Dragging bars’).

Older data can have a start after the end, or this can happen when the priority of a source changes. The roadmap still shows such an initiative: the bar runs from the earlier to the later date and has a dashed red outline, and below the name it says ‘⚠ Start is after end. Please check the dates.’ You can correct it with ‘Dates’.

### Dragging bars

If you may change the dates of an initiative, you can also drag its bar with the mouse:

- **Drag the middle of the bar:** moves the whole initiative; start and end move by the same number of days.
- **Drag the left or right edge:** changes only the start or only the end. The edges show as light lines, and the mouse pointer becomes a double arrow there. The diamond ◆ at the end is also a handle for the end.
- The step is one day. While you drag, the new dates appear below the bar, for example ‘21/01/2027 – 19/09/2027’. You can drag the start up to the end at most, and the end back to the start at most; the bar stops there.
- **Releasing the mouse shows the consequences** in the window ‘Consequences of the change’ (next section). Only **Save** there saves, exactly like ‘Save’ in the ‘Dates’ window: as a manual value, followed by the bar ‘Dates of … changed.’ with **Undo**. **Cancel** puts the bar back. Nothing is saved while you drag.
- **Escape** while dragging cancels: the bar jumps back and nothing is saved.
- A click without moving opens the side panel; after dragging, it does not open.
- If the program rejects the change, for example because you no longer maintain the initiative, the bar jumps back and the reason appears below it, for example ‘Dates of ‘Legacy archive migration’ not changed: You do not maintain ‘Legacy archive migration’ (IN-002). …’. The × closes the note.

No handles on: initiatives you may not change (readers never see handles, maintainers only on their own initiatives), initiatives without dates (use ‘Set dates’ there) and initiatives with the start after the end (use ‘Dates’ there). A bar with a lock 🔒 cannot be dragged; if you try, it stays where it is and the note from the lock appears below it, for example ‘You cannot drag this bar. End: the value from ‘Project planning’ (priority 95) applies; a manual value would not take effect. Change it with ‘Dates’.’

**Dragging only works with the mouse; with the keyboard, use ‘Dates’.** There are no keyboard shortcuts on the bar and no announcement for screen readers yet. On a tablet or phone, tapping a bar opens the side panel and swiping scrolls the roadmap; nothing can be moved there. There too, ‘Dates’ is the way.

In the target state on the map, initiatives take effect at their end: replaced elements drop out, new ones are added (see ‘[Target state on a reference date](#target-state-on-a-reference-date)’).

### Consequences before saving

Before a change to the start, end or status of an initiative is saved, the window **Consequences of the change** shows what it does. It opens after you release a bar, after ‘Save’ in the ‘Dates’ window and after ‘Save’ at the pencil ✎ in the side panel for start, end or status. At first it says ‘Calculating the consequences … You can cancel at any time.’ Only people who may save the change see the window.

The window shows:

- **Effect in the target state:** from when the initiative takes effect, before and after. An initiative takes effect at its end; ‘on hold’ never takes effect.
- **Gaps today:** new and closed gaps, and gaps with another severity, in today’s gap analysis.
- **Target state at …:** the target state at the earlier of the two dates, with the period in which it differs, for example ‘The target state differs from 31/12/2027 to 30/12/2028.’ Below that the elements with − (removed), + (added) and ↻ (changed), then the gaps. If an initiative is moved later, it lists what does not happen yet in the period, for example ‘+ ProFab ERP (A-001) stays for now in the period: IN-001 (replaces)’. If only the start changes, the target state stays the same at every reference date; the start does not count in the target state.
- **Plan states in the period:** for each plan state the number of changes and the elements. The program does not calculate gaps for each plan state, only today and in the target state above.
- **Next change:** before and after.

If none of this changes, it only says ‘No consequences: …’.

**Save** saves. **Cancel** or Esc saves nothing: a dragged bar jumps back, the ‘Dates’ window stays open, and at the pencil the field stays open.

A new manual value that differs from an imported value appears under ‘Gaps today’ as a conflict, for example ‘New: New ERP introduction (Conflict between sources): … – Manual value differs from the value from excel; both values stay visible.’ This is not an error: both values stay, and the one with the higher priority applies (see [Several sources and contradictions](maintaining-and-importing-data.md#several-sources-and-contradictions)). That is why a change of the start alone also shows this conflict the first time.

If an import or another person changed the dates or the status while the window was open, ‘Save’ saves nothing. Then the bar above the roadmap (at the pencil: below the field) says ‘Not saved: the dates or the status of ‘…’ have changed since the preview, for example through an import. The data have been loaded again; please check again.’

**New elements with their own ‘Valid from’ do not move.** An element that an initiative brings with ‘new’ applies from the end of the initiative, unless it has its own ‘Valid from’; that comes first. If you drag the end of such an initiative, this element does not appear in the consequences; it still arrives on its own date. In Nordwind, the cloud backup storage has no ‘Valid from’ of its own, so it moves with ‘Introduce cloud backup’ (IN-005). If you enter one, it no longer moves.

With very many elements the calculation takes a few seconds: with 10,000 elements about 1.5 seconds, and about half a second more for each plan state in the period. While it runs, other people’s requests wait.

**Example with Nordwind:** In the roadmap, drag the right edge of the bar ‘New ERP introduction’ (IN-001) from 31/12/2027 to the end of 2028 and release it. Under ‘Target state at 31/12/2027’ you see the period up to just before the new end. ProFab ERP stays for now in the period; ShopWerk Webshop, FinBook Accounting and APP01 application server are not changed yet in the period. Among the gaps, the support gap at ProFab ERP is new, and the gaps ‘Capability without a supporting application’ at Order processing and at Purchasing and warehouse are closed. Under ‘Gaps today’ there is only the new conflict at the end. **Cancel**: the bar jumps back.

## Gap analysis

The **Gaps** page collects all the weaknesses of the landscape in one list. At the top is the number per severity, below it a table per kind. Clicking an entry opens the side panel; ‘Show impact’ opens the dependencies.

Anyone who may create elements (architects, administrators) sees the button **Create initiative for this gap** below the name of the element. It opens ‘New element’ with the element type ‘Initiative’ and, below, ‘affects: …’ with the element of the gap. For Nordwind, the first entry shows ‘affects: APP01 application server (I-002)’. You enter the name, dates, status and responsible as with ‘+ Initiative’; ‘Create’ saves the initiative and the ‘affects’ relationship in one step. The effect stays empty; the program does not suggest one: whether the initiative replaces, changes or retires the element is your decision. You can set it afterwards in the side panel by deleting the relationship and adding it again with an effect. ‘Create without this relationship’ removes the preset. For gaps at an initiative the button is missing, because creating an initiative for an initiative rarely makes sense. This covers kinds 10 to 13, which check the planning, and for example a conflict between sources or a ring when they concern an initiative. The button is also missing for kinds 14 and 15: a driver lacks a goal and a goal lacks a stakeholder, not an initiative. For kinds 16 and 17 on the portfolio the effect is preset, because the decision determines it: ‘retires’ for ‘eliminate’, ‘replaces’ for ‘migrate’; you can change it in the form. The new initiative closes these two gaps at once if it has an end. The button is missing for kinds 18 to 20, where a rationale or a rating is missing. For the other kinds: the gap does not disappear just because of the new initiative; the gap analysis checks the current state.

The check is made for today, with the current state: initiatives have no effect here, and inherited criticality also comes from the current state. The support lead time can be set at the top and is the same as on the map. Maintainers also have the **My elements only** checkbox at the top; the tables then show only gaps in their own elements, and the top shows how many there are, for example ‘· my elements only: 1 gap’.

| Kind | Reported when | Severity |
|---|---|---|
| 1. Support expired or ending soon, without a timely successor | the earlier of the two support dates (vendor, internal) has passed or lies within the lead time, and no element that is already in place by the end of support replaces the system via ‘replaces’; without a date, only a successor that already exists counts (a later or merely planned successor is named in the note) | **high** if support has expired and the system is business-critical, otherwise medium |
| 2. Capability without a supporting application | no application ‘supports’ the capability | medium |
| 3. Application without a supported capability | the application ‘supports’ no capability | low |
| 4. Element without any relationship | the element is not connected to anything; initiatives do not count here, they have kinds 11 and 12 | low |
| 5. Conflict between sources | sources deliver different values for a field | low |
| 6. Application without a responsible person | the ‘Responsible’ field is empty | low |
| 7. Validity expired, but still active | ‘Valid until’ has passed, but the status is still ‘Active’ or ‘Phasing out’ | low |
| 8. Capability without a performing organization unit | no organization unit ‘performs’ the capability or a parent capability; only if there are any organization units at all | low |
| 9. Cycle in a hierarchy | elements are connected in a circle via ‘is part of’ (‘Sales › Sales back office › Sales’); the program rejects new cycles, so this only occurs in old data that was taken over | medium |
| 10. Initiative overdue | the end of the initiative has passed, but its status is still ‘planned’ or ‘in progress’; the target state then already counts it as done | low |
| 11. Initiative without a goal | the initiative does not ‘serve’ any goal | low |
| 12. Initiative without an affected element | the initiative does not ‘affect’ any element and so has no effect in the target state | low |
| 13. Contradictory dependency between initiatives | an initiative ‘depends on’ another one but ends before it, or the prerequisite is ‘on hold’; if both end on the same day or an end is missing, that is no contradiction | medium |
| 14. Driver without a goal | a driver (strategy element with type ‘Driver’) does not ‘contribute to’ any goal; a strategy element with type ‘Goal’ or without a type counts as a goal; drivers and goals that are ‘Retired’ do not count | low |
| 15. Goal without a stakeholder | no stakeholder and no organization unit ‘has a concern about’ the goal, neither directly nor through a driver or a sub-goal that ‘contributes to’ it (over any number of steps); a strategy element with type ‘Goal’ or without a type counts as a goal; stakeholders, organization units, drivers and goals that are ‘Retired’ do not count; only from the first concern on | low |
| 16. Eliminate without an initiative | the portfolio decision is ‘eliminate’, but no initiative affects the application with ‘retires’ or ‘replaces’; initiatives without an end or on hold do not count | medium |
| 17. Migrate without a successor | the portfolio decision is ‘migrate’, but no successor is in place or has a date and no initiative affects the application with ‘replaces’; ‘changes’ is not enough | medium |
| 18. Decision differs from the suggestion | the decision and the program’s suggestion are different and the assessment rationale is missing | low |
| 19. Rating contradicts the facts | Technical quality is 3 or 4, but support has expired without a successor in time or the lifecycle is ‘Phasing out’; a rationale does not change this | low |
| 20. Application not fully rated | Business value, Technical quality or both are missing; applications that are ‘Planned’ do not count | low |

Kinds 10 to 13 check the planning, only in today's current state. Initiatives on hold and completed ones do not count for 11 to 13; for 13 it is the dependent initiative that matters. There is at most one entry per dependency. A new contradiction also appears in the preview of consequences under ‘Gaps today’ (see [Roadmap and initiatives](#roadmap-and-initiatives)). Example for Nordwind: with ‘+ depends on’ on the roadmap (see ‘[Dependencies between initiatives](#dependencies-between-initiatives)’) or in the side panel of ‘Renew server hardware at Bielefeld plant’ (end 30/06/2027), add a relationship ‘depends on’ to ‘New ERP introduction’ (end 31/12/2027); kind 13 then reports ‘Ends 30/06/2027, before its prerequisite ‘New ERP introduction’ (IN-001, end 31/12/2027)’.

As long as there are no organization units, kinds 8 and 9 are missing from the page altogether; they appear as soon as the first organization unit is created or imported. A cycle between capabilities from old data is still always shown by kind 9. Kind 14, too, is missing as long as there is no driver. Kind 14 checks the current state of today only; a driver without any relationship also appears under kind 4. The Nordwind main file has no drivers; with `nordwind-stakeholder.en.xlsx`, kind 14 reports ‘New data protection regulation’ with the note ‘Contributes to no goal’ (see ‘[Drivers and goals](#drivers-and-goals)’). Kind 15 is missing as long as there is no concern; it only appears from the first concern on. For this, every concern counts, even one of a stakeholder that is ‘Retired’: if only such a stakeholder has a concern, every goal appears under kind 15. Kind 15 checks the current state of today only and shows ‘Nobody has a concern about this goal’ at the goal; examples under ‘[Stakeholders and concerns](#stakeholders-and-concerns)’.

Kinds 16 to 20 belong to the [portfolio](#portfolio) and check the current state of today only. They are missing from the page as long as no application is rated; a decision alone is not enough. From the first rating on, kind 20 lists every application that still lacks something, including those without any rating. These kinds set no ⚠ on the map. At Nordwind, kinds 16 to 19 occur once each, see ‘[Example: the Nordwind portfolio](#example-the-nordwind-portfolio)’. Kind 20 stays empty because all nine applications are rated; if you empty the Business value of ‘TravelEasy Expenses’, it reports ‘Missing: Business value’.

For kind 1, IT systems and hardware use their inherited criticality if no own value is entered. The entry then names the origin. If there are organization units, it ends with the top-level units that use the element (sub-units count towards their parent unit), for example ‘… no successor. Used by: Finance, Production, Sales’. The same text appears with the ⚠ on the map and in the side panel. The severity does not depend on the number of organization units. Elements that are ‘Retired’ are not checked.

**Nordwind on 07/11/2026 (lead time 12 months), with both sources, loaded as an administrator:** 12 gaps, 5 of them medium and 7 low.

- Kind 1: ProFab ERP (support until 31/12/2026) and APP01 (until 12/01/2027), both medium, because support has not yet expired.
- Kind 2: ‘Process improvement’ is not supported by any application.
- Kinds 3 and 4: ‘TravelEasy Expenses’ has no relationship at all.
- Kind 5: the two contradictions from the monitoring import for ProFab ERP and APP01.
- Kind 11: ‘Renew server hardware at Bielefeld plant’ serves no goal. ‘Web shop relaunch’ (on hold) and ‘Introduce cloud backup’ (completed) do not count.
- Kinds 16 to 19: TravelEasy Expenses and ShopWerk Webshop (medium), CloudOffice 365 and ArchivPro (low), explained under ‘[Example: the Nordwind portfolio](#example-the-nordwind-portfolio)’.

**With the organization units** (`nordwind-fachbereiche.en.xlsx` imported as well) the picture changes: TravelEasy is now used directly by three units and drops out of kind 4. New is kind 8 with ‘Process improvement: No organization unit performs it (nor a parent capability)’. Quotation is not listed there, because Sales performs the parent capability ‘Sales’. Kind 1 shows ‘Used by: Finance, Production, Sales’ for ProFab ERP and ‘Used by: Finance, Management board, Production, Sales’ for APP01.

**With drivers and stakeholders** (`nordwind-stakeholder.en.xlsx` imported as well) two gaps are added, 14 in total, of which 5 medium and 9 low: kind 14 with ‘New data protection regulation: Contributes to no goal’ and kind 15 with ‘End-to-end digital order processing: Nobody has a concern about this goal’. All new elements have a relationship, so kind 4 stays the same.

From February 2027 both supports have expired. APP01 is then ‘high’, because it carries business-critical applications, even though no criticality is entered for APP01 itself. The reference date of the gap analysis cannot be set in the user interface; it is always today, so anyone who imports the sample data later sees other severities than above.

## Portfolio

The page **Portfolio** arranges the applications by Business value and Technical quality and shows what is to happen to them. Where the data comes from is described under [Assessing applications for the portfolio](maintaining-and-importing-data.md#assessing-applications-for-the-portfolio). ‘Retired’ applications are missing here.

### Matrix, list and filters

**The matrix** has four fields: ‘migrate’ (value high, quality low), ‘invest’ (both high), ‘eliminate’ (both low) and ‘tolerate’ (value low, quality high). The four fields follow the widely used TIME model (Tolerate, Invest, Migrate, Eliminate). Each field is divided once more by the individual steps.

- A tile with a **solid border** has a decision entered, one with a **dashed border** only the program’s suggestion.
- The place of the tile always follows the two ratings, the colour follows the decision. If the decision differs from the suggestion, it is also written on the tile, at Nordwind for example ‘→ eliminate’ for ArchivPro.
- **⚠** means: there is a gap or a hint, such as a difference without a rationale or a decision without an initiative. The text is in the list and in the tooltip.
- A click opens the side panel with the area ‘Portfolio’; the matrix stays.
- Each step shows at most twelve tiles. ‘and 5 more’ jumps to the first remaining application in the list.

Below the matrix it says how many applications are not rated yet; **show** lists them.

**The list** shows for each application both ratings, decision, suggestion, the initiatives that implement it and the hints. Gaps are shown there with their severity, the same ones as in kinds 16 to 20 of the [gap analysis](#gap-analysis); in the target state there are only hints. A click on a heading sorts, a second one reverses the order; empty entries are always at the end. ‘no initiative yet’ for ‘invest’ means: the decision is entered, but nothing implements it. That is only a hint, not a gap. A click on the ID under ‘Implemented by’ opens the initiative in the side panel.

**Filters:** ‘Show’ selects all applications, those without a rating, without a decision, with a hint or with a gap. View, reference date, Responsible, Organization unit, Lifecycle, ‘My elements only’ and support lead time are the same as on the map and apply to both pages. In the target state, applications that are removed by the reference date are missing; the ratings are always today’s. If ‘Changes by reference date’ is chosen on the map, the portfolio shows the target state on that day.

On narrow screens the matrix shows only the four fields; the steps are then on the tile (‘4/2’ means value 4, quality 2).

### Example: the Nordwind portfolio

In the sample data all nine applications are rated and decided. The example assumes that Nordwind was loaded as an administrator; for an architect the decisions stay empty (note in the preview).

1. **Read the matrix.** Click **Portfolio**. The field ‘migrate’ contains ProFab ERP and ShopWerk Webshop: important for the business, technically weak. The field ‘invest’ contains SalesPilot CRM, FertigPlus MES, FinBook Accounting, DocuFlow DMS and CloudOffice 365. FinBook and CloudOffice also say ‘→ tolerate’, because Nordwind has decided differently from what the program suggests. The field ‘eliminate’ contains TravelEasy Expenses, the field ‘tolerate’ only ArchivPro, which also says ‘→ eliminate’.
2. **Look at an application.** Click the tile ‘TravelEasy Expenses’. In the side panel, under ‘Portfolio’, you see both ratings (2 and 2), the decision ‘eliminate’ and the rationale ‘Isolated solution without an interface; travel expenses are to move to accounting.’ Below them are the suggestion, the gap and the supporting facts, such as ‘Criticality: non-critical’ and ‘supports no capability’.
3. **See the decisions on the map.** On the map, set ‘Colour by’ to ‘Portfolio decision’. Each application shows the colour of its decision; none is hatched, because all are decided.
4. **Read the gaps.** In the portfolio, set ‘Show’ to ‘with a gap’, or open the page **Gaps**. Four applications remain:
   - **TravelEasy Expenses** (kind 16, medium): is to go, but no initiative switches it off.
   - **ShopWerk Webshop** (kind 17, medium): is to move to a new foundation, but nothing replaces it. ‘New ERP introduction’ only changes it, and ‘Web shop relaunch’ is on hold.
   - **CloudOffice 365** (kind 18, low): ‘tolerate’ instead of ‘invest’, without a rationale. FinBook differs in the same way, but has a rationale and is therefore not listed here.
   - **ArchivPro (legacy system)** (kind 19, low): Technical quality 3, although the lifecycle is ‘Phasing out’. Here it is worth checking the rating.
5. **Implement a decision.** For TravelEasy, click **Create initiative** in the side panel. ‘affects’ and the effect ‘retires’ are filled in. Enter ‘Replace TravelEasy’ as the name, 01/07/2027 as the start and 30/09/2027 as the end, then **Create**. The gap of kind 16 is gone, TravelEasy now shows ‘Implemented by’ with the new initiative, and the roadmap has one more bar.
6. **Give a rationale.** For CloudOffice 365, enter ‘Meets the need, no extension planned’ as the Assessment rationale. The gap of kind 18 is gone; it now says ‘Differs from the suggestion, with a rationale.’

SalesPilot CRM and FertigPlus MES are to be extended but have no initiative yet. The list therefore says ‘no initiative yet’. That is a hint, not a gap. For ProFab ERP, DocuFlow DMS and ArchivPro, the column ‘Implemented by’ names the matching initiative.

## Dependencies

The **Dependencies** page shows the chain starting from one element. The start element is on the left, followed on the right by the columns ‘Level 1’, ‘Level 2’, ‘Level 3’.

### Two questions

- **‘What is affected if this fails?’** (default) goes upwards: from the server to the applications, from the applications to the capabilities, and from there to the goals.
- **‘What does the element depend on?’** goes downwards: from the application to the IT system, the hardware and the location.

Data exchange and ‘depends on’ count in both questions, because if one partner fails, the other is affected too. Organization units are linked via ‘performs’ and ‘uses’: if a capability or application fails, the organization unit is affected, and via ‘is part of’ its parent unit too. The other way round, ‘What does the element depend on?’ for an organization unit shows its capabilities, applications and the technology beneath them. ‘processes’, ‘replaces’, ‘affects’ and ‘serves’ do not count as dependencies, and neither does ‘depends on’ as soon as an initiative is involved: initiatives do not fail.

**Example Nordwind, APP01 fails:** level 1 is the four applications on it (ProFab ERP, ShopWerk Webshop, FertigPlus MES, FinBook Accounting). Level 2 is their capabilities and data partners, level 3 the goals. The summary reads: ‘Affected if ‘APP01 application server’ fails: 2 goals, 7 capabilities, 6 applications, 3 initiatives’. The three initiatives are the ones that affect elements shown; clicking one opens its side panel. If there are organization units, they come first in the summary, because ‘Who is affected?’ is usually the first question: with `nordwind-fachbereiche.en.xlsx` it reads ‘5 organization units, 2 goals, 7 capabilities, 6 applications, 3 initiatives’. At depth 3 the IT unit is still missing; it is only linked in level 4, via a data exchange and ‘Collaboration and communication’. With depth 4 the summary reads ‘6 organization units, …’.

**Example ProFab ERP, what does it depend on:** 5 applications (via data exchange), 4 IT systems, 3 hardware items and 1 location. Below that it says ‘1 more element lies beyond level 3’.

### Depth

The default is 3 levels, adjustable from 1 to 10. If there are further elements, a note gives their number; ‘Increase depth’ shows one more level. Each element appears only once, in the level where it is first reached. Cycles cause no problems.

### Display and use

- The tiles look like those on the map, with the same colour modes and symbols.
- Lines have an arrow in the direction of the relationship. If several arrows meet the same edge of a tile, they stand side by side. Hovering highlights the lines of a tile.
- A click opens the side panel; a double-click makes the tile the new start element.

### Filters

View, reference date, ‘Target state after …’ with plan states and initiatives, ‘Next change’, responsible people, organization unit and lifecycle are the same as on the map and are kept in sync with it. If the map is set to ‘Changes by reference date’, the dependencies show the target state on the reference date.

- The **View** (current state or target state on a reference date) determines which elements exist at all, in the target state with the effect of the initiatives. Anything that does not exist on the reference date breaks the chain. Example: in the target state on 01/01/2028, ProFab ERP is missing from ‘APP01 fails’, and with it the capabilities and data partners that were only affected through the ERP. The summary then reads ‘2 goals, 3 capabilities, 3 applications, 2 initiatives’ instead of ‘2 goals, 7 capabilities, 6 applications, 3 initiatives’.
- **Responsible**, **Organization unit** and **Lifecycle** only hide elements; the chain runs through the hidden elements. The number of hidden elements is shown.

### Getting started

- via the ‘Dependencies’ menu item and the search field below ‘Start element’: type a name or ID, upper and lower case do not matter; results grouped by element type, at most 50, with the ‘Element type’ selection above. The arrow keys and Enter choose, Escape clears the search. The start element is then shown at the top as text; **Other element** opens the search again, **Cancel** keeps the current one,
- from the side panel under ‘Tools’ with ‘Show impact’ or ‘Show dependencies’,
- from the gap analysis with ‘Show impact’ for each entry.

If an element has no relationships, the page shows only the start element and a note.
