# OpenEAM – Enterprise Architecture Management

[Deutsche Fassung](README.md)

OpenEAM is a lean tool for the enterprise architecture of small and medium-sized companies. It shows which goals a company has, which capabilities it needs for them and which applications, IT systems and devices are behind them, as a map with their relationships. On top of that come planned initiatives with their roadmap, a target state on a reference date and a gap analysis. The data comes from Excel and CSV lists and can be maintained in the user interface. OpenEAM runs on your own computer or with HTTPS on the network, always with sign-in.

<a href="docs/bilder/map-en.png"><img src="docs/bilder/map-en.png" alt="Map of the sample company Nordwind with the layers strategy, capabilities, applications, IT systems and hardware" width="80%"></a>

*Map: all elements in five layers; the colour shows the lifecycle and ⚠ marks where action is needed.*

## What makes OpenEAM different

- **Small and quick to start:** one program file, no installation, no administrator rights. The user interface runs in the browser.
- **Your data stays local:** everything is in one database file next to the program. OpenEAM opens no connections to the outside: no usage statistics, no search for updates, no fonts or scripts from other servers. It also runs without internet.
- **Start with the lists you have:** import from Excel and CSV, with import templates and a preview before every import.
- **German and English:** user interface, templates and user guide.

<a href="docs/bilder/portfolio-en.png"><img src="docs/bilder/portfolio-en.png" alt="Portfolio of the sample company Nordwind: nine applications in a matrix of business value and technical quality, with the list below" width="80%"></a>

*Portfolio: applications by business value and technical quality, with the decision to invest, tolerate, migrate or eliminate.*

<a href="docs/bilder/dependencies-en.png"><img src="docs/bilder/dependencies-en.png" alt="Dependencies of the application ProFab ERP in four levels, from applications, IT systems and hardware to the locations" width="80%"></a>

*Dependencies: what an element depends on, or what is affected if it fails, level by level.*

## Download

Ready-made programs are on the [Releases](https://github.com/sandbox-works/openeam/releases) page, one archive per computer:

| Computer | Archive ends with | Checked |
|---|---|---|
| Windows | `windows-amd64.zip` | yes (Windows 11) |
| Mac with Apple chip | `darwin-arm64.zip` | not yet |
| Mac with Intel processor | `darwin-amd64.zip` | not yet |
| Linux | `linux-amd64.tar.gz` | yes |
| Linux with ARM processor | `linux-arm64.tar.gz` | not yet |

Each archive contains the program, short start instructions (`README.txt`, `LIESMICH.txt`), the sample data in the folder `nordwind` and the licence texts. To see whether an archive arrived unchanged, compare it with the file `SHA256SUMS` ([how to do it](docs/en/user-guide/getting-started.md#downloading-the-program)). If you prefer to build it yourself: [Building and testing](#building-and-testing).

## Starting

1. Extract the archive into a folder of its own and start the program in it: on Windows and macOS with a double-click, on Linux in a terminal with `./openeam-linux-amd64`. Windows and macOS show a warning the first time because the program is not signed; what to do then is described for each system in [Getting started](docs/en/user-guide/getting-started.md#1-starting-the-program).
2. At the top of the program window you see the address for the browser (`Im Browser öffnen`) and, at the first start, a setup code, for example `Einrichtungscode:   4821-7730`. Technical messages follow below. The messages in this window are always in German.
3. Open `http://127.0.0.1:8080` in the browser and, on the page ‘Set up the first administrator’, enter the code, a user name and a password with at least 12 characters.
4. To stop the program, close the program window or press Ctrl+C in it.

Started like this, OpenEAM can only be reached from your own computer. The data is in `data/openeam.db` next to the program file.

## Getting started with Nordwind

The sample data of the fictitious company Nordwind Maschinenbau GmbH is included: in the archive as `nordwind/nordwind-beispieldaten.en.xlsx`, in this repository under `testdata/`. [Getting started](docs/en/user-guide/getting-started.md) takes you in about 15 minutes through:

1. starting the program and setting up the first administrator,
2. importing the sample data (41 elements, 69 relationships),
3. looking at the map,
4. changing an element,
5. looking at an initiative in the roadmap and opening its target state,
6. looking at the portfolio of the applications.

## Your own data

The ‘Import’ page offers two import templates for Excel: a simple one for applications only and one for the whole inventory. Fill it in, upload it, look at the preview, import it. Existing lists work without a template as well; you then assign the columns once. It is best to start with a copy of the program in a new, empty folder, so that your own data and Nordwind do not mix. More: [Maintaining and importing data](docs/en/user-guide/maintaining-and-importing-data.md).

## Alone, in a team or with several landscapes

- **Single mode** (default): one landscape, on your own computer or for several people with their own accounts and roles.
- **In a team:** on the network only with HTTPS, with your own certificate or behind a web server ([Sharing with colleagues on the network](docs/en/user-guide/operation.md#sharing-with-colleagues-on-the-network)). For Docker, `Dockerfile` and `deploy/compose.yaml` with Caddy as the web server are included ([Running in a container](docs/en/user-guide/operation.md#running-in-a-container)); there is no ready-made image to download.
- **Multi-tenant mode:** several strictly separate landscapes in one installation, switched on with `-multi-tenant` ([Multi-tenant mode](docs/en/user-guide/multi-tenant-mode.md)).

## Status and limitations

OpenEAM is an early version. It has not yet been used by real users in a company.

- **Checked** (automated tests and tests by hand): single mode on Linux with import, map, roadmap, gaps, portfolio and dependencies; on Windows 11 starting, import, gaps and portfolio.
- **No practical experience yet:** the API (details may change before version 1.0), multi-tenant mode and use on a network. There has been no independent security review; by default OpenEAM can only be reached from your own computer.
- **Size:** intended for a few hundred to a few thousand elements and a handful of simultaneous users; from about 10,000 elements it becomes noticeably slow.
- **Not checked:** macOS, Linux on ARM, Safari, Podman, screen readers, phones and tablets. Docker was only tried with an earlier state.
- **Updates** keep your data; [make a backup](docs/en/user-guide/operation.md#backing-up-and-restoring-data) first all the same. Going back is only possible with a backup.
- **English:** The English texts have not been reviewed by a native speaker; please tell us about mistakes.

Please send feedback as an [issue](https://github.com/sandbox-works/openeam/issues); see [Contributing](CONTRIBUTING.md).

## Concepts in brief

- **Layers:** The map arranges everything in five layers: strategy (goals), capabilities, applications, IT systems and hardware.
- **Elements and relationships:** Every entry is an element with an ID, for example `A-001` for an application. Relationships connect elements, for example ‘runs on’ or ‘supports’.
- **Lifecycle:** Every element is Planned, Active, Phasing out or Retired.
- **Initiatives and roadmap:** An initiative is a planned change with a start and an end; it can bring in, change, replace or retire elements. The roadmap shows the initiatives on a time axis, the target state shows the landscape afterwards.
- **Gaps:** The gap analysis reports what is missing or risky, for example an application without a relationship or a support that ends soon.
- **Portfolio:** arranges the applications by Business value and Technical quality in four fields: tolerate, invest, migrate, eliminate. The four fields follow the widely used TIME model (Tolerate, Invest, Migrate, Eliminate). The program makes a suggestion; an administrator enters the decision.
- **Dependencies:** show, level by level from one element, what is affected if it fails or what it depends on.

More, with a short glossary: [Concepts](docs/en/user-guide/concepts.md).

## Start options

`-h` shows common calls and all options in groups, `-help-all` the same in detail with examples. Every setting can also be set as an environment variable; the option goes first. An unknown variable starting with `EA_` stops the start.

| Option | Environment variable | Default | Purpose |
|---|---|---|---|
| **Operation** | | | |
| `-data` | `EA_DATA` | `data/openeam.db` next to the program | database file, default data/openeam.db next to the program |
| `-addr` | `EA_ADDR` | `127.0.0.1:8080` | address and port of the server |
| `-log-format` | `EA_LOG_FORMAT` | `text` | operations log as text or json (one line per event with an event name, see ‘Operations log’ under [Sharing with colleagues on the network](docs/en/user-guide/operation.md#sharing-with-colleagues-on-the-network)) |
| `-backup-keep` | `EA_BACKUP_KEEP` | `14` | this many daily backups are kept; the program never deletes backups made by hand or before a migration |
| **HTTPS and network** | | | |
| `-tls-cert` | `EA_TLS_CERT` | – | HTTPS: certificate (PEM) |
| `-tls-key` | `EA_TLS_KEY` | – | HTTPS: private key (PEM) |
| `-behind-proxy` | `EA_BEHIND_PROXY` | – | behind a web server: its IP addresses |
| **Multi-tenant mode** | | | |
| `-multi-tenant` | `EA_MULTI_TENANT` | `false` | switch on multi-tenant mode: several separate landscapes in one installation (see [Multi-tenant mode](docs/en/user-guide/multi-tenant-mode.md#several-tenants-in-one-installation-multi-tenant-mode)) |
| `-tenant-list` | – | – | list the tenants; only with `-multi-tenant` |
| `-tenant-create <name>` | – | – | create a tenant, empty or with `-template` as a copy of a template; only with `-multi-tenant` |
| `-template <file>` | – | – | template for `-tenant-create`, from the folder `templates` next to the database |
| `-tenant-member <number>` | – | – | set a membership, with `-user` and `-role`; only with `-multi-tenant` |
| `-user <name>` | – | – | user name for `-tenant-member` |
| `-role <role>` | – | – | reader, maintainer, architect, admin or none; role in the tenant, only with `-tenant-member` |
| **Backup** | | | |
| `-backup` | – | – | write a backup and stop; to `data/backups/`, also while the program is running |
| `-restore <file>` | – | – | restore a backup and stop; checks it first, only while the program is stopped; the previous database is kept as `openeam-ersetzt-…` |
| **Version and status** | | | |
| `-version` | – | – | show version and schema version |
| `-health` | – | – | status check of the running program on its own address, exit code 0 or 1, for the container |
| **Emergency access (stop the program first)** | | | |
| `-reset-password <name>` | – | – | new initial password for an account |
| `-unlock <name>` | – | – | lift the lock after failed attempts |
| **Help** | | | |
| `-h` | – | – | this short help |
| `-help-all` | – | – | detailed help with examples |

Emergency options and jobs have no environment variable; they do their job and stop the program. The running program holds the lock file `openeam.db.lock` next to the database; a second start on the same database stops. `-version` shows which version you have; what is new in each version is in [docs/versionen.md](docs/versionen.md) (German). More, also about running on the network with HTTPS, behind a web server and in a container: [Operation](docs/en/user-guide/operation.md).

## Further reading

User guide ([overview](docs/en/user-guide.md)):

- [Getting started with Nordwind](docs/en/user-guide/getting-started.md)
- [Concepts](docs/en/user-guide/concepts.md)
- [Map and roadmap](docs/en/user-guide/map-and-roadmap.md): map, target state, roadmap, gap analysis, portfolio, dependencies
- [Maintaining and importing data](docs/en/user-guide/maintaining-and-importing-data.md)
- [Operation](docs/en/user-guide/operation.md): start options, network, container, accounts, audit log, backups
- [Multi-tenant mode](docs/en/user-guide/multi-tenant-mode.md)
- [API](docs/en/user-guide/api.md): service accounts, access keys, `/api/v1`
- [Troubleshooting](docs/en/user-guide/troubleshooting.md): common problems and what does not work yet

Other documents:

- [docs/versionen.md](docs/versionen.md) (German): what is new in each version and what operators need to do.
- [docs/entwicklerdokumentation.md](docs/entwicklerdokumentation.md) (German): for programmers who take over the code.
- [docs/en/data-model.md](docs/en/data-model.md): all kinds of element, fields and relationships for reference.
- [docs/rollenkonzept.md](docs/rollenkonzept.md) (German): roles and rights.

## Building and testing

Go 1.26 or newer, without a C compiler. The only third-party dependency is the SQLite driver `modernc.org/sqlite`; Go fetches it itself at the first build (versions in `go.mod`/`go.sum`). The tests run against SQLite, with `EA_STORE=json go test ./...` also against the JSON variant:

```
go vet ./... && go test ./...
go run . -addr 127.0.0.1:8080
```

`go run ./tools/release <number>` builds the archives to download for all five targets into `dist/`, with checksums. Single program files:

```
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/openeam-windows-amd64.exe .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/openeam-darwin-arm64 .
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o dist/openeam-darwin-amd64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/openeam-linux-amd64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o dist/openeam-linux-arm64 .
```

For a version with a number, add `-ldflags "-X main.version=<number>"`; without it the program shows `dev+` and the Git revision.

Anyone passing on the program files or a container image passes on LICENSE, NOTICE and [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) with them (section ‘Licence’ below); that file lists all included modules with their licence texts.

Sample data for trying things out (all in `testdata/`): the sample company Nordwind `nordwind-beispieldaten.en.xlsx`, with `nordwind-fachbereiche.en.xlsx` (after the main file), `nordwind-stakeholder.en.xlsx` (after that) and the second source `quelle-monitoring.en.csv`; the same in German without `.en`.

## How it was built

OpenEAM was developed with extensive support from AI tools. Requirements, architecture and decisions remain with the author; the code is checked with automated and manual tests. As with any software, it may contain errors; the warranty disclaimer of the license applies.

## Licence

OpenEAM is licensed under the Apache License 2.0, full text in [LICENSE](LICENSE). Author and copyright line are in [NOTICE](NOTICE). Software of other authors that is included, with its licences: [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md). Anyone passing on the program or a container image passes on LICENSE, NOTICE and THIRD-PARTY-NOTICES.md with it; the image contains all three.

## Disclaimer

OpenEAM is still in development and is provided without warranty. It is not meant for critical or personal data unless you have checked it yourself (operation, access control, backups, data protection). The database is not encrypted: anyone who can read the file or a backup can read all the data. Use it at your own risk; for warranty and liability, sections 7 and 8 of the Apache License 2.0 apply.
