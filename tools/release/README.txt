OpenEAM {{.version}} – Enterprise Architecture Management
System: {{.system}}{{if .unchecked}} (not yet tested on this system){{end}}

OpenEAM was developed with extensive support from AI tools.

OpenEAM runs on your computer. It needs no installation and no administrator
rights. Your data stays in the folder "data" next to the program; the program
makes no connections to the internet.


STARTING

{{if eq .os "windows" -}}
1. Extract the ZIP archive first (right-click, "Extract All"), for example
   into a folder under "Documents". Do not start the program from inside the
   opened archive.
2. In the extracted folder, double-click {{.program}}.
3. If Windows shows "Windows protected your PC": click "More info" and then
   "Run anyway". The message appears only the first time, because the
   program is not signed. The Windows firewall normally does not ask. If it
   does, refuse: OpenEAM needs no access from outside.
{{- else if eq .os "darwin" -}}
These steps follow the information from Apple; we have not tried them
ourselves.

1. Extract the archive (double-click) and put the folder in a permanent
   place, for example under "Documents".
2. Double-click {{.program}}. macOS blocks the program the first
   time because it is not signed. Close the message; do not move the program
   to the Bin.
3. Open System Settings, "Privacy & Security", scroll down and click "Open
   Anyway", then confirm. The program then opens in Terminal.
{{- else -}}
1. Extract the archive, for example in the file manager or with
   tar -xzf <archive>.
2. Open a terminal in the extracted folder.
3. Enter: ./{{.program}}
{{- end}}
4. The top of the program window shows the address for the browser ("Im
   Browser öffnen") and, at the first start, a setup code, for example
   "Einrichtungscode:   4821-7730". The messages in this window are always in
   German. You can ignore the technical messages below.
5. Open http://127.0.0.1:8080 in the browser. Enter the code and choose a
   user name and a password with at least 12 characters.

Leave the program window open while you work. To stop the program,
close the window or press Ctrl+C in it{{if eq .os "darwin"}} (the Control key, not Command){{end}}.


FIRST STEPS WITH NORDWIND

In the browser, click "Import" at the top, choose the file
nordwind/nordwind-beispieldaten.en.xlsx, "Preview all" and then "Import all".
"Map" then shows 41 elements of the fictitious company Nordwind Maschinenbau
GmbH.

Your own data: the same page offers import templates for Excel.


MORE

User guide:  https://github.com/sandbox-works/openeam/blob/main/docs/en/user-guide.md
Licence:     Apache License 2.0 (LICENSE, NOTICE); software of other authors
             in THIRD-PARTY-NOTICES.md
