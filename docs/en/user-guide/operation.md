# Operation

[Overview of the user guide](../user-guide.md)

## Starting the program

Ready-made programs to download are described in [Getting started](getting-started.md#downloading-the-program), including the first start on Windows, macOS and Linux and the warnings you may see; how to build the program yourself is in the [README](../../../README.en.md#building-and-testing). The name of the program file depends on the computer:

| Computer | File |
|---|---|
| Windows | `openeam-windows-amd64.exe` |
| Mac with Apple chip | `openeam-darwin-arm64` |
| Mac with Intel processor | `openeam-darwin-amd64` |
| Linux | `openeam-linux-amd64` |
| Linux with ARM processor | `openeam-linux-arm64` |

1. Put the right file into a folder of its own, for example `OpenEAM`; with the archive, this is the extracted folder.
2. Start the file, most easily in a terminal (Windows: Command Prompt) from inside this folder, for example on Linux with `./openeam-linux-amd64`.
3. When you start it on your own computer, plain lines at the top of the terminal show the address for the browser, at the first start the setup code, the location of the data and how to stop the program. After that the program reports: `OpenEAM … läuft auf http://127.0.0.1:8080 (Daten: …, Schemastand …)` (‘OpenEAM … is running at … (data: …, schema version …)’; the terminal messages are always in German); in place of ‘…’ you see the version, the location and the schema version of the database (see below). Open this address in the browser. Every line in the terminal starts with the time and level and ends with an event name, for example `time=… level=INFO msg="OpenEAM … läuft auf …" event=start …`; the text follows `msg=` (more under ‘Operations log’ in the next section).
4. On the very first start, you first create the administrator account, then you sign in (see ‘Signing in’).
5. To stop the program, close the window or, better while requests are running, press Ctrl+C in the terminal. With Ctrl+C the program accepts no new requests, lets running ones finish for up to 8 seconds, closes the database and reports ‘Programm beendet, Datenbank geschlossen.’ (‘Program stopped, database closed.’). A second Ctrl+C stops it at once.

After the first start, the map is empty and shows ‘No data yet’. At the top right it says ‘no data’.

Note: The program has been tested on Linux (x86-64) and on Windows 11. The programs for macOS and for Linux with ARM are built as well, but nobody has started them there yet.

**No connections to the outside:** The program only accepts connections on its own address and never opens one itself. The user interface loads no fonts, scripts or images from other servers, there are no usage statistics and no search for updates; a computer without internet is enough. The browser is also told to load only files of the program.

The program stores the data in a database in the `data` folder next to the program file, in the file `openeam.db`. Every change is saved immediately. The **Import** page also shows the exact storage location at the very bottom, under ‘Import log’.

**Update:** Before an update, create a backup (see ‘[Backing up and restoring data](#backing-up-and-restoring-data)’), stop the program, replace the program file with the new one and start it again. The folder `data` stays where it is. The program upgrades a database from an older version by itself when it starts; after that, the older version no longer opens it. What changes is listed in [Versions](../../versionen.md) (German).

**Start options:** `-h` (or `-help`) shows a short help: at the top common calls (starting in single mode, on the network with HTTPS, starting in multi-tenant mode, creating a tenant and a member, backup, resetting a password), below all options in groups (operation, HTTPS and network, multi-tenant mode, backup, version and status, emergency access, help), one line per option with the environment variable in square brackets. `-help-all` shows the same in detail, each option with an explanation, an example and the default. Like all output in the terminal, the help is in German. Every setting can also be set as an environment variable, for example for a service or a container; an option given at start-up goes before the variable. The line ‘Einstellungen: …’ (‘Settings: …’) at start-up shows the value of every setting and where it comes from (‘Option’, the name of the variable, or ‘Vorgabe’, meaning default).

| Option | Environment variable | Default | Purpose |
|---|---|---|---|
| **Operation** | | | |
| `-data` | `EA_DATA` | `data/openeam.db` next to the program | database file, default data/openeam.db next to the program; a different one for example for trying things out (see below) |
| `-addr` | `EA_ADDR` | `127.0.0.1:8080` | address and port of the server, for example `-addr 127.0.0.1:8081` if 8080 is already in use |
| `-log-format` | `EA_LOG_FORMAT` | `text` | operations log as text or json (see ‘Operations log’) |
| `-backup-keep` | `EA_BACKUP_KEEP` | `14` | this many daily backups are kept (1 to 3650), see ‘Backing up and restoring data’ |
| **HTTPS and network** | | | |
| `-tls-cert` | `EA_TLS_CERT` | – | HTTPS: certificate (PEM) (see ‘Sharing with colleagues on the network’) |
| `-tls-key` | `EA_TLS_KEY` | – | HTTPS: private key (PEM) (same section) |
| `-behind-proxy` | `EA_BEHIND_PROXY` | – | behind a web server: its IP addresses (same section) |
| **Multi-tenant mode** | | | |
| `-multi-tenant` | `EA_MULTI_TENANT` | `false` | switch on multi-tenant mode: several separate landscapes in one installation (see ‘[Several tenants in one installation (multi-tenant mode)](multi-tenant-mode.md#several-tenants-in-one-installation-multi-tenant-mode)’) |
| `-tenant-list` | – | – | list the tenants; job, only with `-multi-tenant` (see ‘[Several tenants in one installation (multi-tenant mode)](multi-tenant-mode.md#several-tenants-in-one-installation-multi-tenant-mode)’) |
| `-tenant-create <name>` | – | – | create a tenant, empty or with `-template`; job, only with `-multi-tenant` (same section) |
| `-template <file>` | – | – | template for `-tenant-create`: the new tenant becomes a copy of this template from the folder `templates` next to the database |
| `-tenant-member <number>` | – | – | set a membership, with `-user` and `-role`; job, only with `-multi-tenant` (same section) |
| `-user <name>` | – | – | user name for `-tenant-member` (account) |
| `-role <role>` | – | – | reader, maintainer, architect, admin or none (ends the membership); only with `-tenant-member` |
| **Backup** | | | |
| `-backup` | – | – | write a backup and stop; job, also while the program is running (see ‘Backing up and restoring data’) |
| `-restore <file>` | – | – | restore a backup and stop; job, checks it first, only while the program is stopped (same section) |
| **Version and status** | | | |
| `-version` | – | – | show version and schema version; job (see below) |
| `-health` | – | – | status check of the running program; job (see below) |
| **Emergency access (stop the program first)** | | | |
| `-reset-password <name>` | – | – | new initial password for an account (see [Common problems](troubleshooting.md#common-problems), ‘Forgotten password or sign-in locked’) |
| `-unlock <name>` | – | – | lift the lock after failed attempts (same section) |
| **Help** | | | |
| `-h` | – | – | this short help |
| `-help-all` | – | – | detailed help with examples and defaults |

Emergency options and jobs have no environment variable, because they should do something only once; afterwards the program exits. Only one job can be given at a time, and `-version` and `-health` count as jobs too: a call with two of them, for example `-backup -version`, stops with ‘Start abgebrochen: Nur einen Auftrag auf einmal angeben, nicht -backup, -version zusammen.’ (‘Start aborted: Give only one job at a time, not -backup, -version together.’) and does nothing. The emergency options run only while the program is stopped; if it is still running, they report ‘Das Programm läuft schon mit der Datenbank …’ (‘The program is already running with the database …’) and change nothing. The jobs of multi-tenant mode (`-tenant-list`, `-tenant-create`, `-tenant-member`) also work while the program is running; only if a file would have to be upgraded first do they stop ([Multi-tenant mode](multi-tenant-mode.md#several-tenants-in-one-installation-multi-tenant-mode)).

An unknown environment variable starting with `EA_`, for example the typo `EA_ADRR`, stops the start: ‘Start abgebrochen: unbekannte Umgebungsvariable EA_ADRR. Meinten Sie EA_ADDR? Erlaubt sind …’ (‘Start aborted: unknown environment variable EA_ADRR. Did you mean EA_ADDR? Allowed are …’).

A wrong call stops with one line that says what is expected; the exit code is then 2. For a typo the program suggests up to two similar options, for example ‘Start abgebrochen: -multi-tanant gibt es nicht. Meinten Sie -multi-tenant? (alle Optionen mit -h)’ (‘there is no option -multi-tanant. Did you mean -multi-tenant?’). If a value is missing, it gives an example (‘-addr braucht einen Wert, zum Beispiel -addr 127.0.0.1:9090.’, ‘-addr needs a value, for example …’). It does not accept values without an option: the database is always given with `-data`, in multi-tenant mode the central file `openeam.db`, never a file in the `tenants` folder. If `-data` does point to such a file, the message names the central file that is meant instead.

About `-data`: if the file does not exist yet, the program creates it empty.

**Version:** The start line shows the program version and the schema version of the database. `-version` prints the version and the schema version this program knows (it upgrades an older database to it at the start) and exits at once, for example `OpenEAM … – Enterprise Architecture Management (Schemastand dieses Programms: …)` (‘schema version of this program’). After signing in, the version is also shown at the top right next to ‘Sign out’. A program without a version number, for example one you built yourself, shows `dev+` and the state of the source code, for example `dev+1b8aca5`. What changes with each version, and what operators need to do, is in `docs/versionen.md` (German). Please give the version when you ask for help.

**Is the program running?** `-health` asks the running program with the same settings (`-addr`, `-tls-cert`, `-behind-proxy` or their variables) on its own address, shows for example `Status check http://127.0.0.1:8080/api/v1/health: ok, version …` and exits with code 0; if it does not answer or reports a database error, `-health` exits with 1. It is meant for the status check in a container (see ‘Running in a container’); behind a web server it only works if the list for `-behind-proxy` contains the own computer (`127.0.0.1`).

## Sharing with colleagues on the network

Without HTTPS, the program only starts for your own computer (`127.0.0.1`, `::1` or `localhost`). If you give, for example, `-addr :8080` so that colleagues can connect, you get ‘Start abgebrochen: ohne HTTPS lauscht das Programm nur auf dem eigenen Rechner …’ (‘Start aborted: without HTTPS, the program only listens on this computer …’). Passwords should never travel across the network unencrypted; that is why there is no switch that allows it anyway.

To run on the network you need HTTPS, in one of two ways:

- **Your own HTTPS:** With a company certificate, for example for `landkarte.nordwind.example`, you start with `-addr :8443 -tls-cert landkarte.crt -tls-key landkarte.key`. The terminal then reports `OpenEAM läuft auf https://:8443`, and colleagues open `https://landkarte.nordwind.example:8443`. The program rejects an expired certificate at start-up. From 30 days before expiry it warns at start-up and then once a day in the terminal (‘Das Zertifikat … läuft am … ab, in … Tagen …’, ‘The certificate … expires on …, in … days …’, event `cert_expiring`; after expiry `cert_expired`). Simply put a renewed certificate in the same place (certificate and key): the program notices the change at the next connection, at most once a minute, and loads it without restart (‘Zertifikat … ohne Neustart neu geladen, gültig bis …’, ‘Certificate … reloaded without restart, valid until …’). If the new pair does not match, has expired or cannot be read, the program discards it with a message (`cert_reload_failed`) and keeps working with the previous one.
- **Behind a web server:** A web server such as Caddy or nginx handles HTTPS and forwards to the program, which only listens on `127.0.0.1`: `-addr 127.0.0.1:8080 -behind-proxy 127.0.0.1,::1`. The terminal then also says ‘Betrieb hinter einem Webserver; angenommen werden nur Verbindungen von 127.0.0.1,::1.’ (‘Running behind a web server; only connections from 127.0.0.1,::1 are accepted.’). Examples for Caddy and nginx are below under ‘Setting up a web server: examples’.

**Operations log:** The program writes what it does to the terminal as one line per event (for a service or container, to its log): time, level (`INFO`, `WARN`, `ERROR`), the text and a fixed English event name, plus the values one by one. With `-log-format json` each line comes as JSON, for tools that collect logs. The plain lines at the top appear only in a terminal and only when starting on your own computer, not with `json`, as a service, in a container, with HTTPS or behind a web server. Important events for monitoring: `backup_failed` (daily backup failed), `tokens_expiring` (access keys expire), `ui_error` and `api_error` (error 500 in the user interface or the API, with the cause), `login_locked` and `address_locked` (sign-in or access keys of an address locked, without user names), `health_failed` (status check: database not readable), in multi-tenant mode `tenant_file_failed`, `mirror_failed` and `tenant_audit_failed` (a file of a tenant could not be written; the text names the tenant), `generation_failed` (a tenant was restored or reset, but open windows get no notice to reload), `tenant_unavailable` (the file of a tenant could not be opened; the tenant is locked until the next start), `tenant_backups` (daily backup of the tenants), `tenant_remove_failed` (the file of a deleted tenant could not be removed; the next start tries again) and `export_skipped` (a tenant is missing from a bulk export, with the cause). Passwords, access keys and sessions never appear in it; the only exception is the setup code at the very first start, which is valid only for that run. The jobs (`-backup`, `-restore`, `-version`, `-health` and the jobs of multi-tenant mode) and emergency options, by contrast, answer as plain text. The audit log (who changed what) stays separate, in the ‘Audit log’ tab.

**Status check for monitoring:** `https://landkarte.nordwind.example/api/v1/health` answers without signing in with `{"status":"ok","version":"…"}` as long as the program is running and the database is readable, otherwise with status 503 and `"error"`. It shows no data. A monitoring tool may call it at most 60 times per minute. A service that stops the program (for example stopping a container) also lets running requests finish, as with Ctrl+C.

With HTTPS, the browser remembers that this site may only be opened encrypted. Even behind the web server, the lock-out after failed attempts and the audit log show the address of the computer where someone is sitting, not that of the web server.

## Setting up a web server: examples

This section adds examples for operators to the two ways in ‘Sharing with colleagues on the network’.

**1. Your own HTTPS** with certificate and key as PEM files (certificate with intermediate certificates):

```
openeam-linux-amd64 -addr :8443 -tls-cert /etc/landkarte/landkarte.crt -tls-key /etc/landkarte/landkarte.key
```

Then `https://landkarte.nordwind.example:8443` applies. The program refuses expired certificates at start-up and warns from 30 days before, at start-up and daily (`cert_expiring`). Put a renewed certificate in the same place: the program loads it without a restart (checked at most once a minute); it discards a faulty new pair (`cert_reload_failed`) and keeps the old one.

**2. Behind a web server with HTTPS** (recommended; the web server takes care of certificates). The program only listens on `127.0.0.1`, and `-behind-proxy` names the addresses of the web server (IP addresses or networks, no names):

```
openeam-linux-amd64 -addr 127.0.0.1:8080 -behind-proxy 127.0.0.1,::1
```

The program then only accepts connections from these addresses, and only with the headers `X-Forwarded-For` (sender) and `X-Forwarded-Proto: https`. It reads the sender address for locks and the audit log from the right of `X-Forwarded-For`: the first entry that is not the web server applies; what a browser enters itself does not count. Without `-behind-proxy`, the program would only see the address of the web server behind it: failed attempts of all users would then be counted together, and the same would apply to the lock after invalid access keys of other programs. So behind a web server, always give `-behind-proxy`. If the web server runs on another computer, also give `-tls-cert`/`-tls-key` and connect from the web server to the program by HTTPS.

Caddy (gets the certificate itself; to try it out without a public name, add `tls internal`):

```
landkarte.nordwind.example {
    reverse_proxy 127.0.0.1:8080
}
```

nginx:

```
server {
    listen 443 ssl;
    server_name landkarte.nordwind.example;
    ssl_certificate     /etc/ssl/landkarte.crt;
    ssl_certificate_key /etc/ssl/landkarte.key;
    client_max_body_size 32m;
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-For   $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**Access keys in web server logs:** Other programs send their key in the header `Authorization: Bearer …`. nginx does not write this header to the access log in its standard format, and Caddy redacts it; it should stay that way. So in nginx do not add `$http_authorization` to a `log_format`, and in Caddy do not switch on `log_credentials`. The program itself never writes keys to the log or the audit log, only their prefix `eak_…`.

With HTTPS the session cookie is called `__Host-session` (only over HTTPS, only for this site), and the browser gets `Strict-Transport-Security` (one year). To try it out without a real certificate, create a self-signed one (the browser then warns once):

```
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" -keyout test.key -out test.crt
openeam-linux-amd64 -addr 127.0.0.1:8443 -tls-cert test.crt -tls-key test.key
```

**What the program does not do, even with HTTPS:**

- no two-factor sign-in, no single sign-on, no directory service;
- no ‘forgotten password’ by email; an administrator sets a new initial password, and for the last administrator there is only the emergency option in the terminal;
- the database and the backups are not encrypted; anyone who can read the folder `data` sees all data and the password hashes. So make the folder and the backups readable only for the account the program runs under;
- no fetching or renewing of certificates in the program itself (use way 2 with Caddy for that);
- one database connection, meant for a handful of users at the same time.

## Running in a container

If you use Docker or Podman, you can run the program as a container. There is no ready-made image to download; the image is built on your own computer from the source code. It contains only the program, no operating system, and the program does not run as administrator (root) in it, but as user 65532. The licence (`/LICENSE`, `/NOTICE`) and the third-party notices with all licence texts (`/THIRD-PARTY-NOTICES.md`) are in the image; if you pass the image on, they go with it.

**With Caddy (recommended):** The folder `deploy` contains a Compose file for two containers: the program and, in front of it, the web server Caddy, which handles HTTPS and gets the certificate itself. Caddy shares the network of the program; for both, `127.0.0.1` is the same computer, and the program listens only there.

1. Start in the folder `deploy`: `DOMAIN=landscape.northwind.example docker compose up -d --build`. The name must point to this computer, and ports 80 and 443 must be reachable. To try it out, leave out `DOMAIN=…`: then `https://localhost` is used with a certificate from Caddy itself, which the browser warns about.
2. `docker compose logs openeam` shows the operations log, with the setup code at the very first start.
3. Open `https://landscape.northwind.example` in the browser and set up the first account as described under ‘Signing in’.
4. After at most one minute, `docker compose ps` shows `healthy` for the program: the container checks itself every 30 seconds with `-health`. Caddy starts only when the program is `healthy`.
5. **Restart and update:** Always restart both containers, with `docker compose restart` without a service name (after an update `docker compose up -d --build`, then also `docker compose restart`). Caddy uses the network of the program container; if only the program is restarted, `https://…` no longer answers (in the browser for example `PR_END_OF_FILE_ERROR`) until Caddy restarts too. Sign-ins and data are kept. The Compose file does restart Caddy itself on `docker compose restart openeam`, but not after a crash and an automatic restart by Docker.

The data is in the volume `openeam-data`: database, `backups/` and `languages/`. So the daily backup ends up in the same volume; also copy it somewhere else, for example with `docker compose cp openeam:/data/backups ./backup-copy`. A backup by hand: `docker compose exec openeam /openeam -backup`. Restoring: `docker compose stop`, then `docker compose run --rm --no-deps openeam -restore /data/backups/openeam-….db`, then `docker compose up -d` again. For an update, get the new source code and call `docker compose up -d --build`; if the database has to be upgraded, the program backs it up first. The settings (time zone, number of backups, format of the operations log) are in `deploy/compose.yaml` as environment variables.

**Without Caddy, with your own certificate:** The program handles HTTPS itself. Mount the folder with certificate and key as a whole (not the single files), so that a renewed certificate arrives without a restart; both files must be readable for user 65532. For example: `docker build -t openeam:local .` in the main folder, then `docker run -d --name openeam -p 443:8443 -v openeam-data:/data -v /etc/landkarte:/certs:ro -e EA_ADDR=:8443 -e EA_TLS_CERT=/certs/landkarte.crt -e EA_TLS_KEY=/certs/landkarte.key openeam:local`.

**Podman:** Instead of Compose, a pod for both containers. For the status check to work, build the image with `--format docker`; without root, ports below 1024 need `net.ipv4.ip_unprivileged_port_start=80`:

```
podman build --format docker -t openeam:local .
podman pod create --name openeam -p 80:80 -p 443:443
podman run -d --pod openeam --name openeam-app --read-only --tmpfs /tmp -v openeam-data:/data -e EA_ADDR=127.0.0.1:8080 -e EA_BEHIND_PROXY=127.0.0.1 openeam:local
podman run -d --pod openeam --name openeam-caddy -e DOMAIN=landkarte.nordwind.example -v ./deploy/Caddyfile:/etc/caddy/Caddyfile:ro,Z -v caddy-data:/data docker.io/library/caddy:2
```

**Version number in the image:** Without it, the program in the container shows `dev`; with `VERSION=<number> docker compose up -d --build` it carries the given number.

Note: the way with Docker and Compose was tried by hand (Docker 29 with Compose 5); Podman not yet.

## Signing in

OpenEAM always requires you to sign in with a user name and password, even on your own computer.

**First start: setting up the administrator.** As long as there is no account yet, the terminal shows the line `Einrichtungscode:   4821-7730 (für das erste Konto)` (‘Setup code … (for the first account)’) at the top at start-up. In the operations log, also for a service or container, it is in the line

`Noch kein Konto eingerichtet. Einrichtungscode für den ersten Verwalter: 4821-7730`

(‘No account set up yet. Setup code for the first administrator: 4821-7730’.) Instead of the map, the browser shows the page ‘Set up the first administrator’. Enter:

- the **Setup code** from the terminal. It is only valid for this run of the program; after a restart, a new code appears in the terminal.
- a **User name**, for example `max`. Upper and lower case do not matter when signing in. Letters, digits and `.` `_` `-` `@` are allowed.
- a **Display name**, for example ‘Max Muster’ (may be left empty).
- a **Password** with at least 12 characters, twice. Special characters are not required; a sentence of several words is a good choice. Passwords that consist almost entirely of the user name are rejected, as are very common ones such as `123456789012`.

After **Set up and sign in**, you are signed in as Administrator and see the map. The data stays as it is.

**First sign-in with an initial password.** If you received your password from an administrator (new account or ‘New initial password’) or reset it via the emergency route, the window ‘Please choose your own password’ appears straight after signing in. It cannot be closed, not even with Esc; instead of ‘Cancel’ there is only **Sign out**. Enter the password you received in the ‘Initial password’ field, and your own password twice below it (at least 12 characters, not the same as the initial password, otherwise you get ‘The new password must differ from the current one.’). The map then loads, and sign-ins with the initial password on other devices end. Nothing else works before that; a direct call reports ‘Please choose your own password first.’ The first administrator from the setup chose their password themselves and does not see this window.

**Later: signing in.** Every visit without a valid sign-in shows the ‘Sign in’ page. A sign-in lasts 12 hours without activity and at most 7 days; after that the sign-in page appears again, even in the middle of your work. After signing in, the map reloads.

**Wrong password.** The message is always ‘Wrong user name or password.’, even if the name does not exist. After 5 failed attempts in a row, signing in with this name from this computer is blocked for 15 minutes; the message gives the time. The same account is not blocked from another computer. So anyone guessing passwords from someone else's computer only locks themselves out.

**At the top right** you see who is signed in, with the role in brackets, for example ‘Max Muster (Administrator)’. Next to it:

- **Change password:** opens a small window. Enter the current password and the new one twice (at least 12 characters). Other sign-ins of the same account, for example on a second computer, end; your own stays.
- **Sign out:** ends the sign-in immediately and shows the sign-in page again.
- **Language:** choice of the language of the user interface. The choice applies to your own account, on every computer, and the page reloads immediately. ‘as in the browser’ takes the language set in the browser; if it is not available, German appears. You can choose German (‘Deutsch’) and English (British English). If ‘(incomplete)’ follows a language, some texts are still missing there; they appear in German. This can only happen with additional language files (next paragraph). The sign-in page follows the language of the browser, even after signing out. The import templates come in the chosen language (section ‘[Entering your own data with an import template](maintaining-and-importing-data.md#entering-your-own-data-with-an-import-template)’). Names and descriptions from your own data are never translated. Dates and numbers also follow the chosen language.

**Further languages.** Whoever runs the program can put an additional language file into the `languages` folder next to the database, with the usual start that is `data/languages/`, for example `fr.json`. The program checks it at start-up; if it is faulty, the program leaves it out and names the file and the error in the terminal. How such a file is structured is described in the developer documentation.

If you have forgotten your password, use the emergency route under [Common problems](troubleshooting.md#common-problems).

**Roles.** Every account has one of four roles. The user interface only shows what the role is allowed to do; the server also checks it on every click.

| | Reader | Maintainer | Architect | Administrator |
|---|:-:|:-:|:-:|:-:|
| View map, roadmap, gaps, portfolio, dependencies | ✓ | ✓ | ✓ | ✓ |
| Change fields, create and delete relationships | – | own elements only | ✓ | ✓ |
| Create and delete elements | – | – | ✓ | ✓ |
| Set the portfolio decision of an application, also on import | – | – | – | ✓ |
| Enter ‘Maintainers’ | – | – | ✓ | ✓ |
| Import files | – | – | ✓ | ✓ |
| Set the priority of a **new** source when importing | – | – | ✓ | ✓ |
| Change the priority of existing sources and of ‘manual’ | – | – | – | ✓ |
| Export the data as an Excel file | ✓ | ✓ | ✓ | ✓ |
| Create a backup | – | – | ✓ | ✓ |
| Delete all data, see the storage location | – | – | – | ✓ |
| Manage accounts, view the audit log | – | – | – | ✓ |
| Change own password, sign out | ✓ | ✓ | ✓ | ✓ |

A **Maintainer** is a subject expert who only maintains their part of the landscape, for example the head of sales their applications. What counts as ‘own elements’ is set by an architect or administrator in the side panel under ‘Maintainers’ (see ‘[Maintainers and the Maintainer role](maintaining-and-importing-data.md#maintainers-and-the-maintainer-role)’).

A Reader sees no pencils and no delete buttons in the side panel, a Maintainer only on their own elements. For both, the tab is called ‘Sources’ instead of ‘Import’: it shows only the sources with their priorities and the import log. An Architect who reads a file into a source that already exists, for example the monitoring list again under the name ‘monitoring’, sees the priority greyed out with the note ‘The source ‘monitoring’ already exists; its priority 80 stays. Only an administrator can change it.’ For a new source name, the priority entered applies.

The account created during setup is an Administrator. An administrator creates further accounts on the ‘Accounts’ page.

## Managing accounts (administrators only)

Administrators see the additional tab **Accounts** at the top.

**Creating an account:** Enter the user name, display name and role, then click **Create**. At Nordwind, for example, `lea` as Reader for the management board, `arno` as Architect for the head of IT and `pia` as Maintainer for Sales. The program assigns an initial password of four groups of four characters, for example `eeyw-94RB-AdUv-cPEr`, and shows it in a box with a green border **this one time only**, with a **Copy** button. Pass the password on to the person; they sign in with it and must choose their own straight away (see ‘First sign-in with an initial password’). If the name already exists, the program reports ‘The user name "lea" already exists.’; ‘Lea’ and ‘lea’ count as the same name.

User names may only contain the letters a–z, ä, ö, ü and ß, the digits 0–9 and the characters . _ - @, with 2 to 64 characters. Capital letters are converted to lower case, so ‘Jürgen.Weiß@Nordwind’ becomes `jürgen.weiß@nordwind`. The program rejects spaces, other special characters and letters from other scripts and names the character, for example ‘A space is not allowed.’ This way there cannot be two accounts that look the same, such as ‘anna’ once with a Latin and once with a Cyrillic ‘а’. The rule applies to new accounts and to the setup; older accounts with other characters can still sign in as before.

**List of accounts:** For each account you see the user name, display name, role, status (active or locked) and when it last signed in (‘never’ for new accounts). Your own account is marked ‘(you)’.

- **Changing the display name:** overwrite it in the field and leave the field or press Enter.
- **Changing the role:** choose a different role in the selection. Current sign-ins of this account end; the person signs in again and then has the new rights.
- **Lock:** after a confirmation, the person can no longer sign in, and current sign-ins end immediately. When they try to sign in, they see ‘This account is locked. Please contact an administrator.’ **Unlock** reverses this.
- **New initial password:** after a confirmation, the previous password is no longer valid, current sign-ins end and blocks after failed attempts are lifted. The new initial password again appears once in the green box; at the next sign-in, the person must again choose their own.

Accounts cannot be deleted, only locked; this way it stays clear who did what in the past. Only another administrator can change your own role or lock your own account; this way nobody locks themselves out by accident. Each of these actions is recorded in the audit log.

## Audit log (administrators only)

Administrators see the **Audit log** tab at the top. It shows who did what and when, newest entries first, 50 per page. Use **← Newer** and **Older →** to page through; below the table you see something like ‘Page 1 of 3 · 123 entries’.

Each row shows the time, account, action, object, a short text and the address the work was done from (`127.0.0.1` on your own computer, ‘command line’ for the emergency route). The audit log records:

- sign-ins, sign-outs and failed attempts, password changes, setup and the emergency route;
- accounts created and changed, for example ‘role Reader → Architect’ or ‘locked’;
- service accounts and access keys: created, revoked, expiry date changed, for example ‘valid until 27/11/2026 → 07/11/2027’, and ‘expires soon’. A key is only ever named there by its label and identifier, for example “‘Nightly monitoring’ (eak_RACJNDR7TUGH)”, never with its secret part;
- changed fields with the old and new value, for example for ProFab ERP (A-001) “Version: ‘8.3’ → ‘9.0’”. If a manual value does not change the value in effect, the entry says what it does: “Maturity: manual value ‘3’ set, valid value unchanged” (the value is now fixed by hand; a later import from a source with a lower priority, such as Excel, no longer changes it) or “… set, not in effect, source ‘excel’ takes precedence” (a source with a higher priority wins); also discarded manual values, and elements and relationships created and deleted;
- deliveries and withdrawals via the API with element, source and key, for example ‘changed, source ‘Monitoring’: Operating system and version: … (‘Nightly monitoring’ …)’; bulk deliveries are listed like imports, with their figures;
- imports with file and sheet, source, priority and figures, for example ‘Applications, source ‘excel’ (priority 50): 9 new, 0 changed, …’; for the first sheet of a new source it also says ‘new source’;
- changes to the priority of ‘manual’, backups and ‘Delete all data’.

**Filter:** Above the table you can choose a period (**From**, **To**, both days included), an **Account** and an **Action**, for example all ‘Field changed’ entries by Arno in November. The table updates straight away. **Reset filter** shows everything again. Under ‘Account’ there is also ‘No account (unknown name)’: failed attempts with a user name that does not exist.

Passwords, initial passwords and the setup code never appear in the audit log. For a failed attempt with an unknown name, the entry only says ‘unknown user name’, not the text that was typed; often that is a password entered in the wrong field. The audit log cannot be changed or deleted, not even with ‘Delete all data’. Only steps that replace the whole database take it along: restoring a backup brings back the audit log of that backup, and in multi-tenant mode the audit log of a tenant starts again when it is reset and goes with its file when it is deleted (the backups before still contain it; the system log stays).

## Backing up and restoring data

- **Back up:** On the ‘Import’ page, click **Create backup** at the very bottom. The program creates a complete copy in the folder `data/backups`, with the date and time in its name, for example `openeam-2026-11-07-1313.db`, and shows the path. This also works while you are working. If you back up several times in the same minute, `-2`, `-3` and so on are added to the name.
- **Without the user interface:** `./openeam-linux-amd64 -backup` creates the same backup and exits straight away, also while the program is running, for example for a nightly job of the operator. It reports, for example, ‘Sicherung erstellt: …/data/backups/openeam-2026-11-13-2008.db (3844 KB, Schemastand …, 1050 Elemente, 1818 Beziehungen)’ (‘Backup created: … (3844 KB, schema version …, 1050 elements, 1818 relationships)’). If you use `-data`, give it here as well. When the program is not running, it is also enough to copy the file `data/openeam.db`.
- **Restore:** Stop the program (Ctrl+C), then call `./openeam-linux-amd64 -restore data/backups/openeam-2026-11-13-2008.db`. The program checks the backup first (readable, undamaged, a OpenEAM database, not from a newer version), keeps the previous database as `openeam-ersetzt-…` with the backups, puts the backup in its place and reports ‘Zurückgespielt: … (Schemastand …, 1050 Elemente, 1818 Beziehungen) …’ (‘Restored: … (schema version …, 1050 elements, 1818 relationships) …’). Then start normally; it shows exactly the state of the backup. If the program is still running, `-restore` refuses (‘Das Programm läuft schon mit der Datenbank …’, ‘The program is already running with the database …’) and changes nothing. The program upgrades a backup from an older version at the next start, with a backup first.
- **Lock file:** While the program is running, it holds the file `openeam.db.lock` next to the database (always after the name of the database in use). This is how `-restore` knows that it is still running, and a second start on the same database stops. The file stays after the program ends and does no harm; the lock itself ends with the program, also after a crash.
- **Automatically every day:** While the program is running, it backs up once a day to the same folder, with `auto` in the name, for example `openeam-auto-2026-11-13-0930.db`: right after the first start of a day and then every 24 hours. The audit log shows ‘Automatic backup created (… KB)’ without an account, the terminal ‘Automatische Sicherung erstellt: …’ (‘Automatic backup created: …’). The 14 newest automatic backups are kept, which is two weeks if the program runs every day; the program deletes older ones and records that in the audit log (‘4 older automatic backups deleted (14 remain)’). You can change the number with `-backup-keep` (see ‘Starting the program’). The program never deletes backups made by hand or before an update. If an automatic backup fails, this appears in the audit log and in the terminal, and the program tries again after an hour.
- **Automatically before an update:** If a new version has to upgrade the database, the program first copies it into the backup folder at start-up, for example to `openeam-vor-schema-…-2026-12-01-0900.db` (in place of ‘…’ the new schema version), and reports in the terminal ‘Datenbank von Schemastand … auf … aufgerüstet; vorher gesichert nach …’ (‘Database upgraded from schema version … to …; backed up before to …’). The program never deletes these backups. If the copy fails, for example because the drive is full, the program does not start and leaves the database unchanged (‘Vor dem Aufrüsten … ließ sich keine Sicherung … anlegen …’, ‘Before upgrading … no backup could be created …’). Then free up space and start again. To go back to the old version: put the old program file back and restore this backup as described above.
- **In multi-tenant mode:** There every tenant backs up into its own folder, the administration of the program restores backups of a tenant in the user interface while the program keeps running, and the daily backup covers only tenants that have changed. `-backup` and `-restore` are not available there. Details under ‘[Multi-tenant mode](multi-tenant-mode.md#several-tenants-in-one-installation-multi-tenant-mode)’.
