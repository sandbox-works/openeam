# API

[Overview of the user guide](../user-guide.md)

## Service accounts and access keys (administrators only)

Other programs should not sign in with a person's password. At Nordwind, for example, the monitoring system is to deliver the application versions every night, and a dashboard for the head of IT is to query the gaps. That is what **access keys** are for. In the **Accounts** tab, they are below the list of people, in the section **Service accounts and access keys**.

How programs read and deliver with them is described further below under ‘Reading data with a key’ and ‘Delivering data with a key’.

**Creating a service account:** A key always belongs to a service account, never to a person. This way the nightly import does not break when a person leaves the company. Enter a name and display name, for example `monitoring` and ‘Monitoring’, then click **Create service account**. The same rules apply to the name as for people, and it must not already be taken as a user name. A service account has no password and cannot sign in on the sign-in page; there it behaves like an unknown name. It does not appear in the list of people above.

**Creating an access key:**

1. Choose the service account and enter a label, for example ‘Nightly monitoring’.
2. Choose the role:
   - **read only**, for example for the dashboard;
   - **read and deliver**, for example for the monitoring system. **Source** and **Only for these element types** then appear as well. The program may only write under this source, for example ‘Monitoring’. If the source is new, the page asks for its **Priority**, for monitoring for example 80 (above Excel with 50, below manual entries with 90). For an existing source, its priority stays. If you tick element types, for example only ‘Applications’, the key may only write those. No program ever writes under ‘manual’; the page rejects that.
3. Choose **Valid until**. One year is suggested; the maximum is two years. There is no key without an expiry date.
4. Click **Create key**.

The key appears **this one time only** in the box with the green border, with a **Copy** button. It starts with `eak_`, followed by a prefix of 12 characters, an underscore and a long secret part. Please enter it directly in the program that is to use it, and do not send it by email. The tool only stores a check value from which the key cannot be recovered. After the page is reloaded, the key can no longer be seen.

**List of service accounts:** name, display name, status and number of valid keys. After a confirmation, **Lock** immediately invalidates all keys of the service account; **Unlock** reverses this. Immediately means: even a delivery that is still running at that moment is not saved; the delivering program gets the answer 401. Like people, service accounts are never deleted.

**List of keys:**

- The list shows the label, prefix (for example `eak_RACJNDR7TUGH`), service account with name and display name (for example ‘monitoring (Monitoring)’, as in the selection field when creating it) and what the key is allowed to do, for example ‘read and deliver, source ‘Monitoring’, only IT systems, Hardware’. In addition, there is the expiry date, the state and ‘Last used’ with time and address; until the first use it says ‘never’.
- The prefix is not secret. It identifies the key in the audit log.
- Possible states: ‘valid’, ‘expires soon’ (marked orange), ‘expired’, ‘revoked’ and ‘service account locked’. If the source of a delivery key has no priority, ‘Source without priority’ is shown as well.
- **Changing the expiry date:** choose a new date in the date field, at most two years from today. The key itself stays the same; the program that uses it does not notice anything.
- **Lock:** after a confirmation, the lock takes effect immediately and cannot be undone. As with the service account, a delivery with this key that is running at that moment is not saved either (401); the same applies if the key expires during a delivery. If a key is lost or has fallen into the wrong hands, create a new one, enter it in the program and lock the old one.

**Note before expiry:** If a key expires within the next 30 days, a note with an orange border appears at the top of the section, for example “‘Dashboard’ (service account IT management dashboard) is valid until 27/11/2026”. In addition, ‘Access key expires soon’ is recorded once per key in the audit log. The program checks this at start-up, then once a day, and straight away when a key is created or extended.

## Reading data with a key

A program, for example a dashboard for the head of IT, reads the map through addresses that start with `/api/v1/`. It sends the key with every request in the header `Authorization: Bearer …`, never in the address. You can try this out with `curl` in a command prompt (on Windows `curl.exe`). Put the key into a variable first, so that it does not appear in every line. Its name must not start with `EA_`: the program reads such variables itself, and an unknown one stops its start if it is started in the same window.

```
export OPENEAM_KEY='eak_…'          # Windows PowerShell: $env:OPENEAM_KEY = 'eak_…'
curl -s -H "Authorization: Bearer $OPENEAM_KEY" http://127.0.0.1:8080/api/v1/whoami
```

The response gives the service account, role and expiry of the key, for example `"role":"read"`, `"expires":"2027-11-07"` and `"daysLeft":365`.

What you can read:

- `/api/v1/elements`: all elements sorted by ID, with the valid values, the fields in which sources contradict each other, and the derived information `criticality` (for IT systems and hardware), `action_needed` (support has expired or ends within the lead time, no successor; lead time 12 months by default, with `lead=18` for example 18), `operating_mode` (deployment model, for applications and IT systems), `protection_need` (protection requirement, for applications), `location` and `used_by` (Used by: for capabilities, applications, IT systems and hardware, the IDs of the organization units that use the element today, with the reason, for example ‘Sales (via Sales back office)’), each with an explanation as in the side panel. Filters: `type=it_system`, `lifecycle=active`, `state=current`, `q=erp` (name or ID contains), `source=Monitoring`, `usedBy=BU-002` (what this organization unit uses, including through its sub-units) and `changedSince=2026-11-01`. Each response contains at most 100 elements (up to 1000 with `limit=`); if there is a value `next` at the end, `after=<this value>` fetches the next page.
- `/api/v1/elements/A-001`: one element; with `?detail=origin` also all values of every source with priority, time and person.
- `/api/v1/relations`: relationships, filters `type`, `from`, `to` and `element`.
- `/api/v1/sources` (sources with priority), `/api/v1/initiatives` (initiatives with affected elements, effect and goals, filter `status=planned`) and `/api/v1/imports` (import log).
- `/api/v1/picture`: the current state; with `?mode=target&date=2027-12-31` the target state on the reference date, as on the map.
- `/api/v1/gaps`: the gap analysis as in the ‘Gaps’ tab, with `date`, `lead` and the filters `severity=high,medium` and `kind=support`. For the kinds `eliminate_without_initiative` and `migrate_without_successor`, `effect` names the effect with which a new initiative closes the gap.
- `/api/v1/compare?to=2028-01-01`: the plan comparison as in the view ‘Changes by reference date’: what is removed, new or changed between the target state today (another day with `from=`) and the target state on the day `to`, each with the initiative, plus closed and new gaps and gaps with a different severity (`before`, `after`), and for new gaps the reason (`cause`). `to` is required, `lead` as for the gaps.
- `/api/v1/plans`: the plan states with ID (`id`), name, reference date (`date`), description, when they were created and last changed and by whom (display name), sorted by reference date. A program can use the date directly as `date` in `/api/v1/picture?mode=target` or as `from`/`to` in `/api/v1/compare`. Plan states cannot be changed through the interface.
- `/api/v1/portfolio`: the application portfolio. For each application it contains Business value (`businessValue`), Technical quality (`technicalQuality`), the decision as entered (`decision`) and the program's suggestion (`suggestion`): value and quality high (3 or 4) gives invest, only the value high migrate, only the quality high tolerate, both low eliminate. If one of the two numbers is missing, there is no suggestion; it is never stored. `facts` names supporting facts from the data, such as criticality, supported capabilities and the end of support. `hints` names a decision that differs from the suggestion without a rationale, and a high Technical quality that does not fit the support or the lifecycle. `implementation` names the initiatives and successors that implement the decision; `open` is `true` if nothing is planned yet, and `effect` then names the effect an initiative needs for it. `gaps` names the portfolio gaps of the application, the same as in `/api/v1/gaps`; in the target state and without any rating the list is empty. Applications that are ‘Retired’ are left out. With `mode=target&date=2027-12-31` the target state on that day applies, with today's ratings; `lead` is the lead time for the end of support in months (default 12). In the user interface the same is on the page ‘Portfolio’ and in the side panel of an application. The suggestion alone is also in `/api/v1/elements` under `derived.portfolio_suggestion`.
- `/api/v1/graph?key=A-001&dir=down`: the dependencies of an element as in the ‘Dependencies’ tab.
- `/api/v1/model`: element types with their fields and allowed values, and the relationship types.

Lists are always present in the responses, empty if necessary (`[]`), so that a program does not have to check whether they exist. With `?detail=origin`, every value also shows the route it came by: `import` (from a file), `delivery` (through the API) or `manual` (entered in the user interface). People who are signed in can also open these addresses in the browser, but only to read. Each key may make about 600 requests per minute. A description for developers is available at `/api/v1/openapi.json` (see ‘Description for developers’ further below).

## Delivering data with a key

With a key with the role ‘read and deliver’, a program writes values, always under the key's source, for example ‘Monitoring’. The same rules apply as for the Excel import: values are checked and standardised (a date like `31.12.2029` becomes `2029-12-31`), and the value of the source with the highest priority applies. A manual value (priority 90) therefore stays valid even if the monitoring system (80) reports something different; the difference can be seen in the side panel and in the gap analysis. In the side panel, delivered values show ‘Delivery’ instead of ‘Import’ together with the service account, for example ‘Delivery ‘Monitoring’ by monitoring (service account)’.

Nordwind example: the monitoring system reports a new version for the file server FS01.

```
curl -s -X PUT -H "Authorization: Bearer $OPENEAM_KEY" -H "Content-Type: application/json" \
  -d '{"type":"it_system","attrs":{"os_and_version":"Windows Server 2025"}}' \
  http://127.0.0.1:8080/api/v1/elements/I-004
```

The response gives `"status":"changed"`, the change and, if other sources say something different, the difference. What a program can do:

- **Set values or create an element:** as in the example (`PUT /api/v1/elements/<ID>`). If the ID does not exist yet, the program creates the element; for that it needs at least the name. Fields that are not mentioned stay as they are. The value `null` withdraws this source's value for a field.
- **Not possible is the portfolio decision** (`portfolio_decision`): only an administrator sets it. A delivery with this field is rejected (400, `field_not_deliverable`), also with `null`. A file is imported, only without this column; the rows concerned say so under `notes`. The other fields of the assessment (`business_value`, `technical_quality`, `assessment_note`) can be delivered.
- **Withdraw all own values on an element:** `DELETE /api/v1/elements/<ID>`. The element, the values of other sources and a portfolio decision stay. Only a person in the user interface can delete an element completely.
- **Set and delete relationships:** `PUT /api/v1/relations` with type, from and to, `DELETE /api/v1/relations?type=…&from=…&to=…`, for example `type=runs_on&from=I-004&to=I-003`. A program can only delete relationships completely if its source created them and no other source has information on them. For all others, it only withdraws its own information.
- **Bulk delivery:** many elements and relationships at once (`POST /api/v1/elements/bulk`, at most 5000 entries). As with the Excel import, faulty entries are reported and the rest are taken over. With `"atomic":true`, nothing at all is taken over if there is a single error; with `"preview":true`, everything is only checked. Every bulk delivery appears in the import log with the kind ‘Delivery’, ‘API’ as the file and ‘Bulk delivery’ as the content. Single deliveries only appear in the audit log (‘Audit log’ tab).

## Importing a file through the API

A program can also send a whole Excel or CSV file, for example the nightly export of the monitoring system. The program reads it like the import in the user interface, but in one step and under the source of the delivery key; that source's priority stays as it is. This requires that a person has **imported the same file once in the user interface** (same columns, same target). In doing so, the program remembers which column is which field. Exception: the program already knows the sheets of an import template (section ‘[Entering your own data with an import template](maintaining-and-importing-data.md#entering-your-own-data-with-an-import-template)’); the response then gives `template` as the mapping. Nordwind example, the monitoring list updates existing elements:

```
curl -s -H "Authorization: Bearer $OPENEAM_KEY" \
  -F file=@quelle-monitoring.en.csv -F target=update -F preview=true \
  http://127.0.0.1:8080/api/v1/imports
```

With `preview=true`, everything is only checked; without this line, the data is taken over. With `-F atomic=true`, ‘all or nothing’ applies: if one row has an error, nothing is taken over and nothing is logged; the response is then an error (400) with the list of rows. For each sheet, the response gives the numbers of new, changed, unchanged and failed rows, the differences from other sources and the warnings that the user interface also shows. Further fields:

- `sheet`: for Excel files the sheet, or `all` for all sheets whose name matches an element type or ‘Relationships’ (like ‘Import all sheets at once’ in the user interface). Not needed for CSV files.
- `target`: what the rows are, for example `it_system` for IT systems, `business_unit` for organization units, `update` for ‘Update existing elements (by ID)’ or `relations` for relationships. If it is not given, the program works it out from the sheet name, as in the user interface (so a sheet ‘Departments’ or ‘Business units’ counts as organization units). The ‘Inventory’ template, including its ‘Organization units’ sheet, works without `mapping`. The yellow notes of the preview are in the response under `warnings`, including the one about the order of the relationships. With `sheet=all`, `warnings` at the very top of the response also mentions a sheet ‘Organisation’ that is not taken over.
- `mapping`: send the mapping itself if there is no stored one, for example `-F 'mapping={"keyColumn":"ID","columns":{"Hostname":"name"}}'` (on the left the column of the file, on the right the key of the field). It is not stored.

A file import through the API is an import: the import log shows the kind ‘Import’ with the file name and the service account under ‘By’, and the side panel shows ‘Import ‘Monitoring’ by monitoring (service account)’. The program does not keep the file itself. If the key is restricted to certain element types, the whole file is rejected if even one row concerns a different element; the response names these rows.

If a program sends the same delivery twice, nothing is duplicated: the second run reports `"status":"unchanged"` with an empty list `"changes":[]`, and the time and account of the first delivery stay. If the key is restricted to certain element types, for example only IT systems and hardware, the program rejects everything else, and for relationships also if just one end has a different type. An HR system that delivers organization units and connects them with ‘performs’ and ‘uses’ therefore needs a key for organization units, capabilities and applications (or one without restriction). A program cannot change priorities, manage accounts or delete data completely.

## Fixed names (keys)

The API uses fixed English names (keys), whatever language the user interface has: for example `it_system` for IT systems, `criticality` for criticality, `active` for active and `runs_on` for ‘runs on’. The user interface, the import templates and the reading of Excel and CSV files use the names of the chosen language instead.

`/api/v1/model` provides the complete list of all types, fields, selection values and relationship types. Deliveries only accept these keys: a field `"Kritikalität"` or a value `"Aktiv"` is rejected with `invalid_value`. For selection values, the message names the allowed keys; which fields a type has is shown under `/api/v1/model`. Texts for people in the responses, such as explanations and messages (`detail`), come in the language that the calling program gives in the `Accept-Language` header (`de` or `en`), otherwise in German; the fixed codes (`code`) are the same in every language.

## Description for developers and examples for PowerShell

The program itself provides the complete description of the API, in OpenAPI 3.1 format (the version is in its field `info.version`): all addresses with parameters, the shape of every response, the possible errors with their fixed code, and the right needed. New fields and values may be added: a program that fetches gaps should simply skip kinds it does not know. The description is always in English, whatever language is set. The lists of element types, fields and relationship types in it come from the program and are therefore always up to date. To fetch it with a key (or signed in, in the browser):

```
curl -s -H "Authorization: Bearer $OPENEAM_KEY" -o openapi.json http://127.0.0.1:8080/api/v1/openapi.json
```

You can load the file `openapi.json` into tools that read OpenAPI 3.1, such as Postman, or use it as the basis for program code. There is no built-in page for clicking through it.

**PowerShell** (Windows PowerShell 5.1 and PowerShell 7). Set the key and address once, then read:

```
$env:OPENEAM_KEY = 'eak_…'
$kopf  = @{ Authorization = "Bearer $env:OPENEAM_KEY" }
$basis = 'http://127.0.0.1:8080/api/v1'

Invoke-RestMethod -Uri "$basis/whoami" -Headers $kopf

# all IT systems, page by page
$nach = ''
do {
    $seite = Invoke-RestMethod -Uri "$basis/elements?type=it_system&limit=500&after=$nach" -Headers $kopf
    $seite.items | ForEach-Object { '{0}  {1}' -f $_.key, $_.attrs.name }
    $nach = $seite.next
} while ($nach)
```

Delivering with a delivery key. Send the body as UTF-8, otherwise accented characters such as umlauts arrive garbled in Windows PowerShell 5.1:

```
$koerper = @{ type = 'it_system'; attrs = @{ os_and_version = 'Windows Server 2025' } } | ConvertTo-Json
Invoke-RestMethod -Method Put -Uri "$basis/elements/I-004" -Headers $kopf `
    -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($koerper))
```

In PowerShell 7, you can import a file with `-Form`:

```
Invoke-RestMethod -Method Post -Uri "$basis/imports" -Headers $kopf `
    -Form @{ file = Get-Item 'quelle-monitoring.en.csv'; target = 'update'; preview = 'true' }
```

Windows PowerShell 5.1 does not know `-Form`; there, use `curl.exe` with `-F` as in the section ‘Importing a file through the API’. If the program rejects a request, `Invoke-RestMethod` stops with an error; in PowerShell 7, the program's response with `code` and `detail` is in `$_.ErrorDetails.Message`.
