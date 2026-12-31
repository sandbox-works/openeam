# Getting started with Nordwind

[Overview of the user guide](../user-guide.md)

This page takes you from the program to your first map in about 15 minutes. The example is the fictitious company Nordwind Maschinenbau GmbH, whose data comes with the program. It describes the usual setup with one landscape on your own computer; several separate landscapes in one installation are described in [Multi-tenant mode](multi-tenant-mode.md).

## What you need

- a computer with Windows, macOS or Linux and an up-to-date browser,
- the OpenEAM archive for this computer (next section).

Nothing is installed, and you need no administrator rights. Started like this, the program can only be reached from your own computer (address `127.0.0.1`), the data stays there, and it opens no connections to the outside.

## Downloading the program

On the [Releases](https://github.com/sandbox-works/openeam/releases) page, download the archive for your computer:

| Computer | Archive ends with | Program in the archive |
|---|---|---|
| Windows | `windows-amd64.zip` | `openeam-windows-amd64.exe` |
| Mac with Apple chip | `darwin-arm64.zip` | `openeam-darwin-arm64` |
| Mac with Intel processor | `darwin-amd64.zip` | `openeam-darwin-amd64` |
| Linux | `linux-amd64.tar.gz` | `openeam-linux-amd64` |
| Linux with ARM processor | `linux-arm64.tar.gz` | `openeam-linux-arm64` |

Which processor a Mac has is shown in the Apple menu under ‘About This Mac’.

To be sure that the archive arrived unchanged, also download the file `SHA256SUMS` and compare the long number next to the name of the archive with the output of this command (replace `<archive>` with the file name):

- Windows (command prompt): `certutil -hashfile <archive> SHA256`
- macOS: `shasum -a 256 <archive>`
- Linux: `sha256sum <archive>`

If you prefer to build the program yourself, the commands are in the [README](../../../README.en.md#building-and-testing).

## 1. Starting the program

The program has been checked on Windows 11 and on Linux (x86-64). Nobody has started it on a Mac or on Linux with ARM yet.

### Windows

1. Right-click the archive, choose **Extract All** and give a permanent folder, for example under ‘Documents’. Do not start the program from inside the opened archive.
2. In the extracted folder, double-click `openeam-windows-amd64.exe`.
3. If ‘Windows protected your PC’ appears (SmartScreen), click **More info** and then **Run anyway**. The message appears only the first time, because the program is not signed.

The Windows firewall normally does not ask, because OpenEAM started like this can only be reached from your own computer (`127.0.0.1`). If it does ask, refuse: OpenEAM needs no access from outside.

On computers managed by a company, ‘Run anyway’ may be missing; then only your own IT department can help.

### macOS

These steps follow the information from Apple; we have not tried them ourselves.

1. Extract the archive with a double-click and put the folder in a permanent place, for example under ‘Documents’.
2. Double-click the program. macOS (Gatekeeper) blocks it the first time because it is not signed. Close the message; do not move the program to the Bin.
3. Open **System Settings**, choose **Privacy & Security**, scroll down and click **Open Anyway** next to the note about the program, then confirm. macOS remembers the exception; the program opens in a Terminal window.

### Linux

1. Extract the archive in the file manager or in a terminal with `tar -xzf <archive>`.
2. Open a terminal in the extracted folder and enter `./openeam-linux-amd64` (with an ARM processor `./openeam-linux-arm64`).

### Then, on every system

1. At the top of the program window you see (the messages in this window are always in German):

   ```
   OpenEAM … läuft.

     Im Browser öffnen:  http://127.0.0.1:8080
     Einrichtungscode:   4821-7730 (für das erste Konto)
     Ihre Daten:         …
     Beenden:            dieses Fenster schließen oder Strg+C drücken

   Es folgen technische Meldungen.
   ```

   These are the address to open in the browser, the setup code for the first account, the place of your data and how to stop the program. You need the code in a moment. It is different at every start and no longer appears once there is an account. You can ignore the technical messages below.
2. Open `http://127.0.0.1:8080` in the browser. Leave the program window open while you work.

Next to the program file, the program creates the folder `data` with the database `openeam.db`. Every change is saved at once. To stop the program, close the program window or press Ctrl+C in it (on a Mac also the Control key).

## 2. Setting up the first administrator

The browser shows the page **Set up the first administrator**.

1. Enter the **Setup code** from the program window.
2. Choose a user name, for example `max`, and a display name, for example ‘Max Muster’.
3. Enter a password with at least 12 characters twice; a sentence of several words is good.
4. Click **Set up and sign in**.

The top right now shows ‘Max Muster (Administrator)’. The map is still empty and reports ‘No data yet’.

## 3. Importing the sample data

1. Click **Import** at the top.
2. Under ‘1. Choose a file’, select the file `nordwind-beispieldaten.en.xlsx`. It is in the folder `nordwind` of the extracted archive, or in the folder `testdata` of the repository. Below it you see ‘nordwind-beispieldaten.en.xlsx: 10 sheets’.
3. The box **Import all sheets at once** appears. Leave ‘Source name’ and the priority 50 as they are.
4. Click **Preview all**. The preview reports 110 new rows: 41 elements and 69 relationships.
5. Click **Import all**. The top right now shows ‘41 elements, 69 relationships’.

If you use the user interface in German, take the German version `nordwind-beispieldaten.xlsx` from the same folder instead. More about importing, also about the additional files with organization units, drivers and stakeholders, is in [Maintaining and importing data](maintaining-and-importing-data.md).

## 4. Looking at the map

1. Click **Map** at the top. The five layers are shown one below the other: strategy with the goals, capabilities, applications, IT systems and hardware.
2. Move the mouse over the tile **ProFab ERP** (in the applications, under ‘Order processing’). The connected tiles are highlighted and the relationships appear as lines.
3. Click ProFab ERP. The side panel opens on the right with the relationships and the key details. Below the name, the area **Action needed** shows ⚠ for the vendor support.

What the layers mean is in [Concepts](concepts.md); filters, colours and symbols of the map are in [Map and roadmap](map-and-roadmap.md).

## 5. Changing an element

1. In the side panel of ProFab ERP, open the area **More details and origin** (one click on the heading).
2. Click the pencil ✎ next to **Version** (8.2), enter 9.0 and click **Save**.
3. 9.0 now applies. Below it you see ‘≠ 8.2 according to Import ‘nordwind-beispieldaten.en.xlsx’ (priority 50)’: the value from the file stays visible, the value entered by hand takes precedence.

How values from several sources come together is in [Maintaining and importing data](maintaining-and-importing-data.md).

## 6. Looking at an initiative

1. Click **Roadmap** at the top. The initiatives are shown as bars on a time axis, above them ‘4 of 5 initiatives’ (completed ones are hidden at first).
2. The initiative **New ERP introduction** runs from 01/01/2027 to 31/12/2027. Below the name you see what it affects, among other things ‘replaces: ProFab ERP’.
3. Click **Target state at end** below the name. The map shows the landscape on 31/12/2027: ProFab ERP is no longer part of it.

## 7. Looking at the portfolio

1. Click **Portfolio** at the top and choose ‘Current state today’ again under ‘View’; the target state from the previous step applies here as well.
2. The matrix arranges the nine applications by Business value and Technical quality in four fields: migrate, invest, eliminate and tolerate. The four fields follow the widely used TIME model (Tolerate, Invest, Migrate, Eliminate).
3. In the field ‘eliminate’, click **TravelEasy Expenses**. In the side panel, under **Portfolio**, you see the two ratings, the decision with its rationale and the suggestion of the program. The ⚠ on the tile means here: no initiative implements the decision yet.

The whole example is under [Portfolio](map-and-roadmap.md#portfolio).

## How date fields are written

The form in which a date field appears for filling in (31.12.2027, 31/12/2027 or 12/31/2027) is decided by the browser, following its language or the region of the operating system, not by OpenEAM and not by the language of the user interface. What is saved is always the same unambiguous form YYYY-MM-DD, for example 2027-12-31; the display does not change the value. You can change it here:

- **Firefox:** in the settings under ‘General’, at ‘Language and Appearance’. There you set the language and whether Firefox uses the settings of the operating system to write dates and numbers.
- **Chrome and Edge:** on Windows, in the browser settings under ‘Languages’, choose the language in which the browser is displayed and restart it; on a Mac and on Linux, the language of the operating system applies. This has not been checked separately for Edge.
- **Safari:** in the System Settings of macOS under ‘General’, ‘Language & Region’.

## What comes next

- [Concepts](concepts.md): layers, elements, relationships, initiatives, with a short glossary.
- [Map and roadmap](map-and-roadmap.md): map, target state, roadmap, gap analysis, portfolio and dependencies.
- [Maintaining and importing data](maintaining-and-importing-data.md): your own data with an import template, maintaining by hand.
- [Operation](operation.md): start options, running on the network and in a container, accounts, backups.
- [Troubleshooting](troubleshooting.md): common problems and what does not work yet.
