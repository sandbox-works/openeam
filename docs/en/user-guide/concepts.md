# Concepts

[Overview of the user guide](../user-guide.md)

## What the tool is for

OpenEAM shows at a glance which goals, capabilities, applications, servers and devices a company has and how they are connected. It helps with questions such as:

- What do we have, and what do we need it for?
- Where is action needed, for example because support for a system is running out?
- What fails if a server fails?
- What is planned, and what will change as a result?

The data comes from Excel or CSV lists that you keep anyway, and you can add to it in the user interface. The program runs on your own computer or, with HTTPS, on the company network, always with sign-in. It is meant for trying things out.

## Basic idea

### Five layers

Everything the map knows is an **element**. Each element belongs to one of five layers. Each layer supports the one above it:

| Layer | What it contains | Nordwind example |
|---|---|---|
| Strategy | The company's goals and their drivers | ‘Cut delivery times by 20 %’ |
| Capabilities | What the company must be able to do | ‘Order processing’, ‘Manufacturing and assembly’ |
| Applications | Software that supports a capability | ‘ProFab ERP’, ‘FinBook Accounting’ |
| IT systems | Servers, databases and platforms that applications run on | ‘APP01 application server’, ‘Virtualisation cluster’ |
| Hardware | The devices underneath | ‘Server plant 1’, ‘Core switch plant’ |

In addition, there are four kinds of element that do not appear as a layer of their own on the map, but provide information:

- **Locations**, for example ‘Server room Bielefeld plant’ or ‘Cloud region Germany’. IT systems and hardware are grouped by location on the map.
- **Data objects**, for example ‘Customer master data’ or ‘Financial postings’, with their protection requirement.
- **Initiatives**, that is, planned changes, for example ‘New ERP introduction’.
- **Organization units**, for example ‘Sales’ and, below it, ‘Sales back office’. An organization unit **performs** capabilities; in exceptional cases it **uses** an application directly, such as time recording. Sub-units are attached to their parent unit with ‘is part of’. You reach organization units through the relationships in the side panel of a capability or application (‘is performed by …’, ‘is used by …’).

Stakeholders, for example ‘Customers’ or ‘Works council’, have no layer of their own either. They appear in the Strategy row of the map, in a row of their own above the drivers and goals, as soon as there is one (see ‘[Stakeholders and concerns](map-and-roadmap.md#stakeholders-and-concerns)’).

### ID

Every element has a unique **ID**, at Nordwind for example A-001 for ProFab ERP or I-002 for APP01. The program uses the ID to recognise an element at the next import instead of creating it twice. The ID cannot be changed once the element has been created.

### Relationships

Relationships connect two elements and have a direction. At Nordwind, for example:

- ‘ProFab ERP **supports** Order processing’
- ‘ProFab ERP **runs on** APP01 application server’
- ‘Server plant 1 **is located in** Server room Bielefeld plant’
- ‘ProFab ERP **exchanges data with** FinBook Accounting’
- ‘New ERP introduction **affects** ProFab ERP’ (with the effect ‘replaces’)

Not every relationship fits between all kinds of element. Hardware cannot support a capability, for example. The program only allows sensible combinations; which ones is shown in the next section, ‘Relationships per kind of element’.

When you add a relationship, the program shows each kind as a sentence with both names and explains what it means and whether it counts for ‘Show impact’ (see ‘[Creating and deleting relationships](maintaining-and-importing-data.md#creating-and-deleting-relationships)’). There, ‘depends on’ is called ‘General dependency’: it almost always fits, so only choose it if no more specific kind fits.

‘is part of’ builds a hierarchy, for capabilities as well as for organization units. A cycle in it is not possible: if ‘Sales back office’ is part of ‘Sales’, ‘Sales’ cannot become part of ‘Sales back office’, not even through intermediate levels. An element can, however, be part of several parents.

### Relationships per kind of element

<!-- generated: relationship overview (go test -run TestGuideRelationTable . -args -write-guide) -->

The following overview is generated from the program. For each kind of element it lists every relationship the program allows. **A** is an element of this kind, **B** the other element. ‘General dependency’ always comes last: it almost always fits, so only choose it if no more specific kind fits.

**Strategy**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A contributes to B | Strategy | A helps to reach the goal B. |
| A receives contributions from B | Strategy, Capabilities | B helps to reach the goal A. |
| A replaces B | Strategy | A is the successor and replaces B. |
| A is replaced by B | Strategy | A is replaced by its successor B. |
| A is part of B | Strategy | A is a part of B; B is the higher-level element. |
| A consists of B | Strategy | A consists of several parts; one of them is B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A is served by B | Initiatives | The initiative B is meant to help reach the goal A. |
| A is a concern of B | Organization units, Stakeholders | A matters to B; B has a concern about it. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**Capabilities**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A is supported by B | Applications | The capability A is carried out with the help of B. |
| A contributes to B | Strategy | A helps to reach the goal B. |
| A replaces B | Capabilities | A is the successor and replaces B. |
| A is replaced by B | Capabilities | A is replaced by its successor B. |
| A is part of B | Capabilities | A is a part of B; B is the higher-level element. |
| A consists of B | Capabilities | A consists of several parts; one of them is B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A is performed by B | Organization units | A is carried out by the organization unit B. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**Applications**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A supports B | Capabilities | A is needed to carry out the capability B. |
| A runs on B | IT systems | A needs B to run, for example a program on a server or a server on hardware. |
| A exchanges data with B | Applications | A and B exchange data through an interface. The field ‘Direction’ says which way. |
| A replaces B | Applications | A is the successor and replaces B. |
| A is replaced by B | Applications | A is replaced by its successor B. |
| A is part of B | Applications | A is a part of B; B is the higher-level element. |
| A consists of B | Applications | A consists of several parts; one of them is B. |
| A processes B | Data objects | A creates, reads, changes or stores the data B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A is used by B | Organization units | The organization unit B works directly with A, even without a capability in between. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**IT systems**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A runs on B | IT systems, Hardware | A needs B to run, for example a program on a server or a server on hardware. |
| A hosts B | Applications, IT systems | B runs on A; A provides the platform for it. |
| A replaces B | IT systems | A is the successor and replaces B. |
| A is replaced by B | IT systems | A is replaced by its successor B. |
| A is part of B | IT systems | A is a part of B; B is the higher-level element. |
| A consists of B | IT systems | A consists of several parts; one of them is B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A is located in B | Locations | A is located at B, for example in a server room or data centre. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**Hardware**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A hosts B | IT systems | B runs on A; A provides the platform for it. |
| A replaces B | Hardware | A is the successor and replaces B. |
| A is replaced by B | Hardware | A is replaced by its successor B. |
| A is part of B | Hardware | A is a part of B; B is the higher-level element. |
| A consists of B | Hardware | A consists of several parts; one of them is B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A is located in B | Locations | A is located at B, for example in a server room or data centre. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**Organization units**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A replaces B | Organization units | A is the successor and replaces B. |
| A is replaced by B | Organization units | A is replaced by its successor B. |
| A is part of B | Organization units | A is a part of B; B is the higher-level element. |
| A consists of B | Organization units | A consists of several parts; one of them is B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A performs B | Capabilities | The organization unit A carries out B. |
| A uses B | Applications | The organization unit A works directly with B, even without a capability in between. |
| A has a concern about B | Strategy | B matters to A; A has a concern about it. |

**Stakeholders**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A replaces B | Stakeholders | A is the successor and replaces B. |
| A is replaced by B | Stakeholders | A is replaced by its successor B. |
| A is part of B | Stakeholders | A is a part of B; B is the higher-level element. |
| A consists of B | Stakeholders | A consists of several parts; one of them is B. |
| A has a concern about B | Strategy | B matters to A; A has a concern about it. |

**Initiatives**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A serves B | Strategy | The initiative A is meant to help reach the goal B. It does not change the goal itself. |
| A replaces B | Initiatives | A is the successor and replaces B. |
| A is replaced by B | Initiatives | A is replaced by its successor B. |
| A is part of B | Initiatives | A is a part of B; B is the higher-level element. |
| A consists of B | Initiatives | A consists of several parts; one of them is B. |
| A affects B | all kinds of element except Stakeholders | The initiative A changes B. The field ‘Effect’ says how: new, changes, replaces or retires. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**Locations**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A replaces B | Locations | A is the successor and replaces B. |
| A is replaced by B | Locations | A is replaced by its successor B. |
| A is part of B | Locations | A is a part of B; B is the higher-level element. |
| A consists of B | Locations | A consists of several parts; one of them is B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| A houses B | IT systems, Hardware | B is located at A. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

**Data objects**

| Relationship | Kind of B | Meaning |
|---|---|---|
| A replaces B | Data objects | A is the successor and replaces B. |
| A is replaced by B | Data objects | A is replaced by its successor B. |
| A is part of B | Data objects | A is a part of B; B is the higher-level element. |
| A consists of B | Data objects | A consists of several parts; one of them is B. |
| A is processed by B | Applications | The data A is created, read, changed or stored in B. |
| A affected by initiative B | Initiatives | A is changed by the initiative B; the field ‘Effect’ says how. |
| General dependency: A depends on B | all kinds of element except Organization units and Stakeholders | A needs B. Only choose this if no more specific kind fits. |
| General dependency: A is required by B | all kinds of element except Organization units and Stakeholders | B needs A. Only choose this if no more specific kind fits. |

<!-- end of the generated relationship overview -->

### Sources

Every piece of information remembers where it came from: which file (the **source**) and when. Every source has a **priority** from 1 to 100. If two sources contradict each other, the one with the higher priority applies, and the other value stays visible (see [Several sources and contradictions](maintaining-and-importing-data.md#several-sources-and-contradictions)). What you enter in the user interface counts as a source of its own, ‘manual’.

### Initiatives

An initiative has a status (planned, in progress, completed, on hold), a start and an end. It **affects** elements, each with an effect: new, changes, replaces or decommissioned. And it **serves** a goal. The Strategy layer contains only goals and their drivers (see ‘[Drivers and goals](map-and-roadmap.md#drivers-and-goals)’); projects and programmes are always initiatives.

### All fields at a glance

Which fields each kind of element has, which values a choice allows, which relationships are possible between which kinds and how the program works out the calculated details is described in full in the reference [Data model](../data-model.md). In brief:

| Kind of element | ID | What for |
|---|---|---|
| Strategy | G- | Goals of the company and their drivers, with priority; the field ‘Type’ says ‘Goal’ or ‘Driver’, empty counts as a goal. |
| Capabilities | C- | What the company must be able to do, with maturity, strategic importance and hierarchy. |
| Applications | A- | Software with purpose, vendor, version, criticality and support dates. |
| IT systems | I- | Servers, databases and platforms with operating system, environment and support dates. |
| Hardware | H- | Devices with model, serial number, purchase and warranty. |
| Stakeholders | SH- | Groups with a concern about the strategy, with stakeholder type (internal or external) and lifecycle; the concern is the relationship ‘has a concern about’ to a goal or driver. |
| Organization units | BU- | Departments and other parts of the organisation with abbreviation and head. |
| Initiatives | IN- | Planned changes with status, start, end and ADM phase. |
| Locations | L- | Data centres, cloud regions and offices with operator. |
| Data objects | D- | Data with data classification, protection requirement and retention period. |

Only ID and name are required. All other fields are optional; each can be imported and changed by hand. The deployment model, the protection requirement of an application, the location, ‘Used by’, the need for action and the inherited criticality are calculated by the program itself (see ‘[Calculated details](map-and-roadmap.md#calculated-details)’).

### Glossary

The most important terms, as they appear in the user interface:

- **Element:** an entry of the landscape, for example an application or a server. Each has a kind of element (goal, capability, application, IT system, hardware, location, data object, organization unit, stakeholder, initiative) and an ID.
- **ID:** the fixed key of an element, for example `A-001`. An import recognises an element again by it.
- **Relationship:** a directed connection between two elements with a type, for example ‘runs on’ or ‘supports’.
- **Goal:** something the company wants to achieve; the top layer of the map. A **driver** is an external or internal reason that contributes to a goal.
- **Capability:** something the company must be able to do, whatever application it uses, for example ‘Order processing’.
- **Application:** software that people work with, for example an ERP system.
- **IT system:** servers, databases and platforms on which applications run. **Hardware:** the devices underneath.
- **Organization unit:** a part of the company, for example Sales. **Stakeholder:** a person or group with **concerns** about goals or drivers.
- **Lifecycle status:** Planned, Active, Phasing out or Retired.
- **Initiative:** a planned change with start, end and status. What it affects is given by the relationship ‘affects’ with its **effect** (new, changes, replaces, retires).
- **Current state today:** the landscape as it is in the data. **Target state on a date:** the landscape on a chosen day, after the initiatives up to then have taken effect. A **plan state** is a reference date with a name.
- **Roadmap:** the initiatives as bars on a time axis.
- **Gap:** something the gap analysis reports as missing or risky, for example an application without a relationship or a support that ends soon. **Action needed** sums this up for one element.
- **Portfolio:** the applications, arranged by **Business value** and **Technical quality** (1 to 4 each) in four fields: tolerate, invest, migrate, eliminate. The four fields follow the widely used TIME model (Tolerate, Invest, Migrate, Eliminate). From the two numbers the program calculates a **suggestion**; an administrator enters the **portfolio decision** (see ‘[Portfolio](map-and-roadmap.md#portfolio)’).
- **Criticality**, **protection requirement**, **deployment model:** how important an element is, how much protection its data needs and where it is run; the program calculates protection requirement and deployment model.
- **Source** and **priority:** where a value comes from (a file, a delivery through the API or ‘manual’) and which source applies when values contradict each other. Differing values are called **conflicts**.
- **Maintainers:** accounts with the role Maintainer that may only change certain elements.
- **Service account** and **access key:** an account for another program that reads or delivers through the API with a key.
- **Tenant:** one of several separate landscapes in one installation (multi-tenant mode).
