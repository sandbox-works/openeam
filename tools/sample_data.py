import csv, datetime as dt
from openpyxl import Workbook
from openpyxl.styles import Font, PatternFill, Alignment, Border, Side
from openpyxl.utils import get_column_letter

D = dt.date
OUT = "testdata/nordwind-beispieldaten.xlsx"
CSV = "testdata/quelle-monitoring.csv"
FB = "testdata/nordwind-fachbereiche.xlsx"
SH = "testdata/nordwind-stakeholder.xlsx"

# ---------------- Data ----------------
strategie = {
 "cols": ["Kennung","Name","Beschreibung","Typ","Priorität","Lebenszyklusstatus","Zustand","Gültig von","Gültig bis","Verantwortlich"],
 "rows": [
  ["S-001","Durchgängige digitale Auftragsabwicklung","Von der Anfrage bis zur Rechnung ohne Medienbruch.","Ziel","hoch","Aktiv","Ist",D(2025,1,1),None,"Geschäftsführung"],
  ["S-002","Lieferzeiten um 20 % senken","Durchlaufzeit vom Auftrag bis zur Auslieferung deutlich verkürzen.","Ziel","hoch","Aktiv","Ist",D(2025,1,1),D(2028,12,31),"Geschäftsführung"],
 ]}
faehigkeiten = {
 "cols": ["Kennung","Name","Beschreibung","Hierarchieebene","Reifegrad","Strategische Bedeutung","Fähigkeitsart","Lebenszyklusstatus","Zustand","Verantwortlich"],
 "rows": [
  ["F-001","Vertrieb","Kundenakquise, Betreuung und Verkauf.",1,3,"differenzierend","operativ","Aktiv","Ist","Vertriebsleitung"],
  ["F-002","Auftragsabwicklung","Annahme, Planung und Abrechnung von Kundenaufträgen.",1,3,"differenzierend","operativ","Aktiv","Ist","Leitung Auftragsabwicklung"],
  ["F-003","Fertigung und Montage","Herstellung und Montage der Maschinen.",1,4,"differenzierend","operativ","Aktiv","Ist","Produktionsleitung"],
  ["F-004","Einkauf und Lager","Beschaffung von Material und Lagerhaltung.",1,2,"Standard","operativ","Aktiv","Ist","Leitung Einkauf"],
  ["F-005","Finanzen und Controlling","Buchhaltung, Berichtswesen und Steuerung.",1,4,"Pflichtaufgabe","steuernd","Aktiv","Ist","Leitung Finanzen"],
  ["F-006","Angebotserstellung","Kalkulation und Erstellung von Kundenangeboten.",2,2,"differenzierend","operativ","Aktiv","Ist","Vertriebsleitung"],
  ["F-007","Zusammenarbeit und Kommunikation","E-Mail, Dokumentenablage und interne Abstimmung.",1,3,"Standard","operativ","Aktiv","Ist","IT-Leitung"],
  ["F-008","Prozessverbesserung","Kontinuierliche Weiterentwicklung der Abläufe.",1,1,"differenzierend","dynamisch","Aktiv","Ist","Geschäftsführung"],
 ]}
anwendungen = {
 "cols": ["Kennung","Name","Fachlicher Zweck","Anwendungstyp","Hersteller","Version","Kritikalität","Betriebsart","Lebenszyklusstatus","Zustand","Verantwortlich","Support und Betrieb","Herstellersupport bis","Interner Support bis","Fachlicher Wert","Technische Qualität","Portfolio-Entscheidung","Begründung der Bewertung"],
 # All four portfolio decisions and the gap kinds 16 to 19 once each: A-007 (16),
 # A-003 (17), A-008 (18, the rationale is missing on purpose), A-009 (19).
 "rows": [
  ["A-001","ProFab ERP","Auftragsabwicklung, Materialwirtschaft und Fakturierung.","Standardsoftware","ProFab Systems AG","8.2","geschäftskritisch","","Aktiv","Ist","Leitung Auftragsabwicklung","Betrieb: IT-Team intern, Support: Hersteller-Hotline Mo–Fr 8–17 Uhr",D(2026,12,31),D(2027,6,30),4,2,"migrieren","Trägt Aufträge, Lager und Rechnungen; der Herstellersupport endet, ein neues ERP löst es ab."],
  ["A-002","SalesPilot CRM","Verwaltung von Kunden, Kontakten und Verkaufschancen.","SaaS","SalesPilot GmbH","2026.3","wichtig","Cloud (SaaS)","Aktiv","Ist","Vertriebsleitung","Betrieb und Support: Hersteller, Ansprechpartner Vertriebsassistenz",None,None,3,4,"investieren","Gute Grundlage im Vertrieb; die Angebotserstellung soll darin ausgebaut werden."],
  ["A-003","ShopWerk Webshop","Online-Bestellung von Ersatzteilen und Zubehör.","Individualanpassung einer Standardsoftware","ShopWerk AG","6.5.8","wichtig","","Aktiv","Ist","Vertriebsleitung","Betrieb: IT-Team intern, Anpassungen: externer Dienstleister WebForm GmbH",D(2028,6,30),D(2028,6,30),3,2,"migrieren","Wichtig für Ersatzteile, aber stark angepasst und vom Dienstleister abhängig."],
  ["A-004","FertigPlus MES","Steuerung und Erfassung der Fertigungsaufträge.","Standardsoftware","MES Solutions GmbH","4.1","geschäftskritisch","","Aktiv","Ist","Produktionsleitung","Betrieb: IT-Team intern, Support: Hersteller 24/7-Vertrag",D(2029,12,31),D(2029,12,31),4,3,"investieren","Steuert die Fertigung zuverlässig; Rückmeldungen sollen ausgebaut werden."],
  ["A-005","FinBook Buchhaltung","Finanzbuchhaltung, Anlagenbuchhaltung und Abschlüsse.","Standardsoftware","FinBook GmbH","12.0","geschäftskritisch","","Aktiv","Ist","Leitung Finanzen","Betrieb: IT-Team intern, Support: Hersteller-Hotline",D(2029,3,31),D(2029,3,31),4,3,"tolerieren","Pflichtaufgabe, erfüllt ihren Zweck; kein Ausbau geplant."],
  ["A-006","DocuFlow DMS","Ablage und Verwaltung von Dokumenten und Verträgen.","Standardsoftware","DocuFlow AG","3.7","wichtig","","Aktiv","Ist","IT-Leitung","Betrieb: IT-Team intern, Support: Hersteller",D(2030,6,30),D(2030,6,30),3,3,"investieren","Wird zentrale Ablage und übernimmt das Altarchiv."],
  ["A-007","TravelEasy Reisekosten","Erfassung und Abrechnung von Reisekosten.","SaaS","TravelEasy GmbH","2025.4","unkritisch","Cloud (SaaS)","Aktiv","Ist","Leitung Finanzen","Betrieb und Support: Hersteller",None,None,2,2,"eliminieren","Insellösung ohne Schnittstelle; Reisekosten sollen in die Buchhaltung."],
  ["A-008","CloudOffice 365","E-Mail, Kalender, Dateiablage und Videokonferenz.","SaaS","CloudOffice AG","laufend","wichtig","Cloud (SaaS)","Aktiv","Ist","IT-Leitung","Betrieb: Hersteller, Administration: IT-Team intern",None,None,3,4,"tolerieren",""],
  ["A-009","ArchivPro (Altsystem)","Altes Archiv für gescannte Belege bis 2022.","Eigenentwicklung","Nordwind GmbH (intern)","2.1","unkritisch","","Auslaufend","Ist","IT-Leitung","Betrieb: IT-Team intern, kein Herstellersupport mehr",D(2025,12,31),D(2026,12,31),1,3,"eliminieren","Läuft stabil, wird aber nur noch zum Nachschlagen gebraucht."],
 ]}
it = {
 "cols": ["Kennung","Name","Systemart","Betriebssystem und Version","Umgebung","Lebenszyklusstatus","Zustand","Verantwortlich","Support und Betrieb","Herstellersupport bis","Interner Support bis"],
 "rows": [
  ["I-001","DB01 Datenbankserver","Datenbank","Debian 12","Produktion","Aktiv","Ist","IT-Leitung","Betrieb: IT-Team intern",D(2028,6,30),D(2028,6,30)],
  ["I-002","APP01 Anwendungsserver","Virtuelle Maschine","Windows Server 2016","Produktion","Aktiv","Ist","IT-Leitung","Betrieb: IT-Team intern",D(2027,1,12),D(2027,1,12)],
  ["I-003","Virtualisierungscluster","Virtualisierungsplattform","Linux (KVM)","Produktion","Aktiv","Ist","IT-Leitung","Betrieb: IT-Team intern, Hardwarewartung: Servicepartner NetCare GmbH",D(2029,12,31),D(2029,12,31)],
  ["I-004","FS01 Dateiserver","Virtuelle Maschine","Windows Server 2022","Produktion","Aktiv","Ist","IT-Leitung","Betrieb: IT-Team intern",D(2031,10,14),D(2031,10,14)],
  ["I-005","Cloud-Backup-Speicher","Cloud-Speicher","","Produktion","Aktiv","Ist","IT-Leitung","Betrieb: Cloud-Anbieter, Administration: IT-Team intern",None,None],
 ]}
hardware = {
 "cols": ["Kennung","Name","Gerätetyp","Hersteller und Modell","Seriennummer","Anschaffungsdatum","Garantie bis","Lebenszyklusstatus","Zustand","Verantwortlich"],
 "rows": [
  ["H-001","Server Werk 1","Server","Servo Systems SR-740","SV740-19-0381",D(2019,3,15),D(2024,3,14),"Aktiv","Ist","IT-Leitung"],
  ["H-002","Server Werk 2","Server","Servo Systems SR-740","SV740-19-0382",D(2019,3,15),D(2024,3,14),"Aktiv","Ist","IT-Leitung"],
  ["H-003","Server Frankfurt","Server","Servo Systems SR-850","SV850-22-0117",D(2022,6,1),D(2027,5,31),"Aktiv","Ist","IT-Leitung"],
  ["H-004","Core-Switch Werk","Netzwerkgerät","NetLine CS-48","NL48-21-5520",D(2021,9,10),D(2026,9,30),"Aktiv","Ist","IT-Leitung"],
 ]}
standorte = {
 "cols": ["Kennung","Name","Standorttyp","Anschrift oder Region","Betreiber"],
 "rows": [
  ["L-001","Serverraum Werk Bielefeld","Rechenzentrum","Musterstraße 1, 33602 Bielefeld","Eigenes Haus"],
  ["L-002","Colocation Frankfurt","Rechenzentrum","Frankfurt am Main","Dienstleister (DataHub Frankfurt GmbH)"],
  ["L-003","Cloud-Region Deutschland","Cloud-Region","Deutschland (Mitte)","Cloud-Anbieter (CloudOffice AG)"],
 ]}
daten = {
 "cols": ["Kennung","Name","Datenklasse","Schutzbedarf","Fachlich Verantwortlicher","Aufbewahrungsdauer"],
 "rows": [
  ["D-001","Kundenstammdaten","personenbezogen","hoch","Vertriebsleitung","10 Jahre"],
  ["D-002","Auftragsdaten","vertraulich","hoch","Leitung Auftragsabwicklung","10 Jahre"],
  ["D-003","Fertigungs- und Maschinendaten","intern","normal","Produktionsleitung","2 Jahre"],
  ["D-004","Finanzbuchungen","vertraulich","sehr hoch","Leitung Finanzen","10 Jahre"],
  ["D-005","Dokumente und Verträge","vertraulich","hoch","IT-Leitung","je nach Dokumentenart"],
 ]}

REL_COLS = ["Beziehungstyp","Von (Kennung)","Nach (Kennung)","Richtung","Protokoll","Austauschformat","Art und Takt","Ausgetauschte Datenobjekte","Beschreibung","Wirkung"]
rel = []
def R(t,a,b,**k): rel.append([t,a,b,k.get("richtung",""),k.get("proto",""),k.get("fmt",""),k.get("takt",""),k.get("daten",""),k.get("text",""),k.get("wirkung","")])
for a,f in [("A-001","F-002"),("A-001","F-004"),("A-001","F-005"),("A-002","F-001"),("A-002","F-006"),("A-003","F-001"),
            ("A-004","F-003"),("A-005","F-005"),("A-006","F-006"),("A-006","F-007"),("A-008","F-007"),("A-009","F-005")]:
    R("unterstützt",a,f)
R("ist Teil von","F-006","F-001")
for f,s in [("F-001","S-001"),("F-002","S-001"),("F-008","S-001"),("F-003","S-002"),("F-004","S-002")]:
    R("trägt bei zu",f,s)
for a,i in [("A-001","I-002"),("A-001","I-001"),("A-003","I-002"),("A-003","I-001"),("A-004","I-002"),("A-005","I-002"),("A-005","I-001"),("A-006","I-004"),("A-009","I-004"),
            ("I-002","I-003"),("I-004","I-003"),("I-003","H-001"),("I-003","H-002"),("I-001","H-003")]:
    R("läuft auf",a,i)
for h,l in [("H-001","L-001"),("H-002","L-001"),("H-004","L-001"),("H-003","L-002"),("I-005","L-003")]:
    R("befindet sich in",h,l)
R("tauscht Daten aus mit","A-003","A-001",richtung="bidirektional",proto="REST",fmt="JSON",takt="Echtzeit",daten="D-001; D-002",text="Bestellungen und Lagerbestände")
R("tauscht Daten aus mit","A-002","A-001",richtung="von → nach",proto="REST",fmt="JSON",takt="Batch, stündlich",daten="D-001",text="Kundenstammdaten aus dem CRM ins ERP")
R("tauscht Daten aus mit","A-001","A-005",richtung="von → nach",proto="SFTP",fmt="CSV",takt="Batch, täglich",daten="D-004",text="Buchungssätze zur Finanzbuchhaltung")
R("tauscht Daten aus mit","A-004","A-001",richtung="bidirektional",proto="Message Queue",fmt="XML",takt="ereignisgesteuert",daten="D-002; D-003",text="Fertigungsaufträge und Rückmeldungen")
R("tauscht Daten aus mit","A-001","A-006",richtung="von → nach",proto="REST",fmt="PDF",takt="ereignisgesteuert",daten="D-005",text="Belege zur Ablage im DMS")
for a,d in [("A-001","D-001"),("A-001","D-002"),("A-001","D-004"),("A-002","D-001"),("A-003","D-001"),("A-003","D-002"),("A-004","D-002"),("A-004","D-003"),
            ("A-005","D-004"),("A-006","D-005"),("A-008","D-005"),("A-009","D-005")]:
    R("verarbeitet",a,d)
R("löst ab","A-006","A-009",text="DocuFlow löst das Altarchiv ab")

vorhaben = {
 "cols": ["Kennung","Name","Beschreibung","Status","Beginn","Ende","Verantwortlich","ADM-Phase"],
 "rows": [
  ["V-001","Einführung neues ERP","Auswahl und Einführung eines Nachfolgesystems für ProFab ERP.","geplant",D(2027,1,1),D(2027,12,31),"IT-Leitung","E – Möglichkeiten und Lösungen"],
  ["V-002","Migration Altarchiv","Archivbestände aus ArchivPro in DocuFlow übernehmen, ArchivPro abschalten.","in Umsetzung",D(2026,9,1),D(2027,3,31),"IT-Betrieb","G – Umsetzungs-Governance"],
  ["V-003","Serverhardware Werk Bielefeld erneuern","Austausch der beiden Server im Serverraum.","geplant",D(2026,11,1),D(2027,6,30),"IT-Betrieb","F – Migrationsplanung"],
  ["V-004","Webshop-Relaunch","Neue Shopversion mit Anbindung an das künftige ERP.","zurückgestellt",D(2027,4,1),D(2027,12,31),"Vertrieb","E – Möglichkeiten und Lösungen"],
  ["V-005","Cloud-Backup einführen","Offsite-Sicherung der Datenbanken in einer Cloud-Region.","abgeschlossen",D(2026,3,1),D(2026,10,31),"IT-Betrieb","G – Umsetzungs-Governance"],
 ]}
R("dient","V-001","S-001"); R("dient","V-002","S-001"); R("dient","V-004","S-001")
for v,e,w in [("V-001","A-001","löst ab"),("V-001","A-003","ändert"),("V-001","A-005","ändert"),("V-001","I-002","ändert"),
              ("V-002","A-009","außer Betrieb"),("V-002","A-006","ändert"),
              ("V-003","H-001","löst ab"),("V-003","H-002","löst ab"),("V-003","I-003","ändert"),
              ("V-004","A-003","ändert"),("V-005","I-005","neu")]:
    R("betrifft",v,e,wirkung=w)
sheets = [("Strategie",strategie),("Fähigkeiten",faehigkeiten),("Anwendungssysteme",anwendungen),("IT-Systeme",it),
          ("Hardware",hardware),("Standorte",standorte),("Datenobjekte",daten),("Vorhaben",vorhaben)]

# ---------------- Checks ----------------
names = {}
for _,s in sheets:
    for r in s["rows"]:
        assert r[0] not in names, r[0]
        names[r[0]] = r[1]
for r in rel:
    assert r[1] in names and r[2] in names, r
used = {r[1] for r in rel} | {r[2] for r in rel}
orphans = [k for k in names if k not in used]
print("Elemente:", len(names), "Beziehungen:", len(rel), "ohne Verbindung:", orphans)

# ---------------- Writing ----------------
F = "Arial"
hdr_fill = PatternFill("solid", fgColor="DCE6F5")
thin = Side(style="thin", color="BBBBBB")
wb = Workbook()
ws = wb.active; ws.title = "Hinweise"
lines = [
 ("Beispieldaten: Nordwind Maschinenbau GmbH (erfunden)", "title"),
 ("Alle Daten sind erfunden und dienen dem Test des Excel-Imports und der Landkarte. Das Unternehmen ist ein kleiner Maschinenbauer mit etwa 250 Mitarbeitenden.", ""),
 ("", ""),
 ("Aufbau", "h"),
 ("Jedes Tabellenblatt ist ein Elementtyp. Die Spalte \"Kennung\" ist der Erkennungsschlüssel für den Import und wird als externe ID gespeichert.", ""),
 ("Das Blatt \"Beziehungen\" verbindet Elemente über ihre Kennung. Die Spaltennamen entsprechen den Attributen im Dokument (Abschnitte 4.3 bis 4.6).", ""),
 ("Die Organisationseinheit fehlt bewusst: In Phase 1 gilt der Standardwert \"Nordwind GmbH\".", ""),
 ("Die Quelle \"quelle-monitoring.csv\" ist eine zweite Datei mit Versionsangaben und dient dem Konflikttest.", ""),
 ("", ""),
 ("Eingebaute Besonderheiten zum Testen", "h"),
 ("1. Support läuft aus, kein Nachfolger: ProFab ERP (A-001), Herstellersupport bis 31.12.2026. Das Vorhaben V-001 löst es ab, aber es gibt noch kein Nachfolgesystem als Element.", ""),
 ("2. Support läuft aus, Hinweis auf IT-System: APP01 (I-002) mit Windows Server 2016, Herstellersupport bis 12.01.2027.", ""),
 ("3. Auslaufendes System mit Nachfolger: ArchivPro (A-009) wird von DocuFlow (A-006) abgelöst. Hier darf kein Handlungsbedarf gemeldet werden.", ""),
 ("4. Konflikt aus zwei Quellen: ProFab ERP hat im Excel die Version 8.2, im Monitoring 8.3. APP01 hat im Excel Windows Server 2016, im Monitoring Windows Server 2019.", ""),
 ("5. Element ohne Verbindung: TravelEasy Reisekosten (A-007) hat keine einzige Beziehung.", ""),
 ("6. Fähigkeit ohne Anwendung: Prozessverbesserung (F-008, dynamisch) wird von keinem System unterstützt.", ""),
 ("7. Betriebsart: Drei SaaS-Anwendungen haben die Betriebsart direkt, der Cloud-Backup-Speicher (I-005) leitet sie über den Standort ab.", ""),
 ("8. Schnittstellen: Fünf Beziehungen \"tauscht Daten aus mit\" tragen Richtung, Protokoll, Format, Takt und Datenobjekte.", ""),
 ("9. Portfolio: Alle neun Anwendungen sind bewertet. Eliminieren ohne Vorhaben: TravelEasy (A-007). Migrieren ohne Nachfolger: ShopWerk Webshop (A-003). Entscheidung ohne Begründung gegen den Vorschlag: CloudOffice 365 (A-008). Bewertung gegen die Fakten: ArchivPro (A-009).", ""),
 ("10. Die Portfolio-Entscheidung übernimmt der Import nur bei einem Administrator; sonst bleibt sie leer, mit Hinweis in der Vorschau.", ""),
]
for i,(t,k) in enumerate(lines, start=1):
    c = ws.cell(row=i, column=1, value=t)
    c.font = Font(name=F, size=14 if k=="title" else 11 if k=="h" else 10, bold=k in("title","h"))
    c.alignment = Alignment(wrap_text=True, vertical="top")
ws.column_dimensions["A"].width = 120
ws.sheet_view.showGridLines = False

def write(title, cols, rows, widths=None):
    s = wb.create_sheet(title)
    for j,h in enumerate(cols, start=1):
        c = s.cell(row=1, column=j, value=h)
        c.font = Font(name=F, size=10, bold=True); c.fill = hdr_fill
        c.alignment = Alignment(wrap_text=True, vertical="center")
        c.border = Border(bottom=thin)
    for i,r in enumerate(rows, start=2):
        for j,v in enumerate(r, start=1):
            c = s.cell(row=i, column=j, value=v)
            c.font = Font(name=F, size=10)
            c.alignment = Alignment(wrap_text=True, vertical="top")
            if isinstance(v, dt.date): c.number_format = "yyyy-mm-dd"
    for j,h in enumerate(cols, start=1):
        mx = max([len(str(h))] + [len(str(r[j-1])) if r[j-1] is not None else 0 for r in rows])
        s.column_dimensions[get_column_letter(j)].width = min(max(12, mx*0.95+2), 48)
    s.freeze_panes = s.cell(row=2, column=2)
    s.row_dimensions[1].height = 32

for t,s in sheets: write(t, s["cols"], s["rows"])
# Relationships with plain-text names as a reading aid (at the end, not mapped on import)
relrows = [r + [names[r[1]], names[r[2]]] for r in rel]
write("Beziehungen", REL_COLS + ["Von (Name, nur zur Lesbarkeit)","Nach (Name, nur zur Lesbarkeit)"], relrows)
wb.save(OUT)

# ---------------- Business units (additional file for Nordwind) ----------------
# A separate file, so that the numbers of the main file (41 elements, 69 relationships)
# and all tests based on them stay unchanged. Import after the main file.
fb_cols = ["Kennung","Name","Kürzel","Beschreibung","Lebenszyklusstatus","Zustand","Verantwortlich"]
fb_rows = [
 ["FB-001","Geschäftsführung","GF","Leitung des Unternehmens.","Aktiv","Ist","Geschäftsführung"],
 ["FB-002","Vertrieb","VT","Verkauf und Kundenbetreuung.","Aktiv","Ist","Vertriebsleitung"],
 ["FB-003","Innendienst","ID","Auftragsannahme und -bearbeitung, Teil des Vertriebs.","Aktiv","Ist","Leitung Innendienst"],
 ["FB-004","Produktion","PR","Fertigung, Montage und Arbeitsvorbereitung.","Aktiv","Ist","Produktionsleitung"],
 ["FB-005","Finanzen","FI","Buchhaltung, Controlling, Einkauf und Lager.","Aktiv","Ist","Kaufmännische Leitung"],
 ["FB-006","IT","IT","Betrieb und Betreuung der IT.","Aktiv","Ist","IT-Leitung"],
]
fb_rel = []
def FR(t,a,b): fb_rel.append([t,a,b])
FR("ist Teil von","FB-003","FB-002")
FR("nutzt","FB-001","A-005")
FR("führt aus","FB-002","F-001")
FR("führt aus","FB-003","F-002")
FR("führt aus","FB-004","F-003")
FR("führt aus","FB-004","F-002")
FR("führt aus","FB-005","F-005")
FR("führt aus","FB-005","F-004")
FR("führt aus","FB-006","F-007")
for k in ("FB-002","FB-004","FB-005"): FR("nutzt",k,"A-007")
fb_names = dict(names, **{r[0]: r[1] for r in fb_rows})
for r in fb_rel:
    assert r[1] in fb_names and r[2] in fb_names, r
wb_main = wb
wb = Workbook()
ws = wb.active; ws.title = "Hinweise"
for i,t in enumerate([
 "Zusatzdatei zu den Nordwind-Beispieldaten: Organisationseinheiten (erfunden).",
 "Erst nordwind-beispieldaten.xlsx importieren, dann diese Datei (Blatt Organisationseinheiten, danach Beziehungen).",
 "Innendienst ist Teil des Vertriebs. Auftragsabwicklung führen Innendienst und Produktion aus.",
 "Prozessverbesserung (F-008) hat bewusst keine Organisationseinheit; Angebotserstellung (F-006) gehört über Vertrieb (F-001) dazu.",
], start=1):
    ws.cell(row=i, column=1, value=t).font = Font(name=F, size=10)
ws.column_dimensions["A"].width = 120
write("Organisationseinheiten", fb_cols, fb_rows)
write("Beziehungen", ["Beziehungstyp","Von (Kennung)","Nach (Kennung)","Von (Name, nur zur Lesbarkeit)","Nach (Name, nur zur Lesbarkeit)"],
      [r + [fb_names[r[1]], fb_names[r[2]]] for r in fb_rel])
wb.save(FB)
wb = wb_main

# ---------------- Drivers and stakeholders (additional file for Nordwind) ----------------
# A separate file, so that the main file and the file with the organization
# units stay unchanged. Import after both (concerns of organization units).
# Exactly one driver without a goal (S-004, gap kind 14) and exactly one goal
# without a concern (S-001, gap kind 15).
sh_drivers = [
 ["S-003","Kunden erwarten kürzere Lieferzeiten","Kunden vergleichen Lieferzeiten und bestellen dort, wo es schneller geht.","Treiber","hoch","Aktiv","Ist",D(2025,1,1),None,"Vertriebsleitung"],
 ["S-004","Neue Datenschutzvorschrift","Neue Pflichten beim Umgang mit Kunden- und Beschäftigtendaten.","Treiber","mittel","Aktiv","Ist",D(2026,1,1),None,"Geschäftsführung"],
]
sh_cols = ["Kennung","Name","Beschreibung","Stakeholder-Art","Lebenszyklusstatus","Zustand","Verantwortlich"]
sh_rows = [
 ["SH-001","Kunden","Firmen, die Maschinen bei Nordwind kaufen.","extern","Aktiv","Ist","Vertriebsleitung"],
 ["SH-002","Lieferanten","Firmen, die Material und Teile liefern.","extern","Aktiv","Ist","Leitung Einkauf"],
 ["SH-003","Betriebsrat","Vertretung der Beschäftigten.","intern","Aktiv","Ist","Geschäftsführung"],
 ["SH-004","Datenschutzbehörde","Aufsicht über den Umgang mit personenbezogenen Daten.","extern","Aktiv","Ist","IT-Leitung"],
]
sh_rel = []
def SR(t,a,b): sh_rel.append([t,a,b])
SR("trägt bei zu","S-003","S-002")
SR("hat Anliegen","FB-001","S-002")
SR("hat Anliegen","SH-002","S-002")
SR("hat Anliegen","SH-001","S-003")
SR("hat Anliegen","FB-002","S-003")
SR("hat Anliegen","SH-003","S-004")
SR("hat Anliegen","SH-004","S-004")
sh_names = dict(fb_names, **{r[0]: r[1] for r in sh_drivers + sh_rows})
for r in sh_rel:
    assert r[1] in sh_names and r[2] in sh_names, r
wb = Workbook()
ws = wb.active; ws.title = "Hinweise"
for i,t in enumerate([
 "Zusatzdatei zu den Nordwind-Beispieldaten: Treiber, Stakeholder und Anliegen (erfunden).",
 "Reihenfolge: erst nordwind-beispieldaten.xlsx, dann nordwind-fachbereiche.xlsx (Organisationseinheiten), dann diese Datei.",
 "Geschäftsführung und Lieferanten haben ein Anliegen direkt am Ziel „Lieferzeiten um 20 % senken“; Kunden und Vertrieb am Treiber, der dazu beiträgt.",
 "„Neue Datenschutzvorschrift“ (S-004) trägt bewusst zu keinem Ziel bei, und an „Durchgängige digitale Auftragsabwicklung“ (S-001) hat niemand ein Anliegen.",
], start=1):
    ws.cell(row=i, column=1, value=t).font = Font(name=F, size=10)
ws.column_dimensions["A"].width = 120
write("Strategie", strategie["cols"], sh_drivers)
write("Stakeholder", sh_cols, sh_rows)
write("Beziehungen", ["Beziehungstyp","Von (Kennung)","Nach (Kennung)","Von (Name, nur zur Lesbarkeit)","Nach (Name, nur zur Lesbarkeit)"],
      [r + [sh_names[r[1]], sh_names[r[2]]] for r in sh_rel])
wb.save(SH)
wb = wb_main

# ---------------- Second source ----------------
mon = [
 ["A-001","ProFab ERP","8.3",""],
 ["A-002","SalesPilot CRM","2026.3",""],
 ["A-003","ShopWerk Webshop","6.5.8",""],
 ["A-004","FertigPlus MES","4.1",""],
 ["A-005","FinBook Buchhaltung","12.0",""],
 ["A-006","DocuFlow DMS","3.7",""],
 ["I-001","DB01 Datenbankserver","","Debian 12"],
 ["I-002","APP01 Anwendungsserver","","Windows Server 2019"],
 ["I-004","FS01 Dateiserver","","Windows Server 2022"],
]
with open(CSV,"w",newline="",encoding="utf-8-sig") as f:
    w = csv.writer(f, delimiter=";")
    w.writerow(["Kennung","Name","Version","Betriebssystem und Version"]); w.writerows(mon)
print("fertig")

# ---------------- English version ----------------
# Same structure and same numbers, English names and keys.
# Column headers, choice values, relationship types and sheet names come from
# the language files (German display text -> key -> English display text),
# free texts from TX. If a translation is missing, the script stops.
import json, re
LDE = json.load(open("lang/de.json", encoding="utf-8"))
LEN = json.load(open("lang/en.json", encoding="utf-8"))
OUT_EN = "testdata/nordwind-beispieldaten.en.xlsx"
FB_EN = "testdata/nordwind-fachbereiche.en.xlsx"
SH_EN = "testdata/nordwind-stakeholder.en.xlsx"
CSV_EN = "testdata/quelle-monitoring.en.csv"

# Key prefixes from the language files (prefix.key.<type>): S- becomes G-,
# F- becomes C-, V- becomes IN-, FB- becomes BU-; A, I, H, L, D stay.
PREFIX = {LDE[k][:-1]: LEN[k][:-1] for k in LDE if k.startswith("prefix.key.")}
KEY = re.compile(r"^([A-Z]{1,2})-(\d{3})$")
def key_en(k):
    m = KEY.match(k)
    return PREFIX.get(m.group(1), m.group(1)) + "-" + m.group(2)
def keys_en(v):  # "D-001; D-002"
    return "; ".join(key_en(k) for k in v.split("; "))

COL, ATTR, ENUM, REL, SHEET = {}, {}, {}, {}, {}
for k, v in LDE.items():
    if k.startswith(("attr.", "relattr.")):
        COL.setdefault(v, LEN[k]); ATTR.setdefault(v, k.split(".", 1)[1])
    if k.startswith(("import.column.", "tmpl.column.")):
        COL.setdefault(v, LEN[k])
    if k.startswith("enum."):
        _, attr, val = k.split(".", 2)
        ENUM[(attr, v)] = LEN[k]
    if k.startswith("rel.") and not k.endswith(".inverse"):
        REL[v] = LEN[k]
    if k.startswith("type.") and k.count(".") == 1:
        SHEET[v] = LEN[k]
SHEET[LDE["import.target.relations"]] = LEN["import.target.relations"]
COL["Von (Name, nur zur Lesbarkeit)"] = "From (name, for readability only)"
COL["Nach (Name, nur zur Lesbarkeit)"] = "To (name, for readability only)"

TX = {
 # Goals and capabilities
 "Durchgängige digitale Auftragsabwicklung": "End-to-end digital order processing",
 # Drivers and stakeholders
 "Kunden erwarten kürzere Lieferzeiten": "Customers expect shorter delivery times",
 "Kunden vergleichen Lieferzeiten und bestellen dort, wo es schneller geht.": "Customers compare delivery times and order where it is faster.",
 "Neue Datenschutzvorschrift": "New data protection regulation",
 "Neue Pflichten beim Umgang mit Kunden- und Beschäftigtendaten.": "New duties when handling customer and employee data.",
 "Kunden": "Customers",
 "Firmen, die Maschinen bei Nordwind kaufen.": "Companies that buy machines from Nordwind.",
 "Lieferanten": "Suppliers",
 "Firmen, die Material und Teile liefern.": "Companies that supply material and parts.",
 "Betriebsrat": "Works council",
 "Vertretung der Beschäftigten.": "Representation of the employees.",
 "Datenschutzbehörde": "Data protection authority",
 "Aufsicht über den Umgang mit personenbezogenen Daten.": "Supervises the handling of personal data.",
 "Von der Anfrage bis zur Rechnung ohne Medienbruch.": "From enquiry to invoice without switching media.",
 "Geschäftsführung": "Management board",
 "Lieferzeiten um 20 % senken": "Cut delivery times by 20 %",
 "Durchlaufzeit vom Auftrag bis zur Auslieferung deutlich verkürzen.": "Significantly shorten the lead time from order to delivery.",
 "Vertrieb": "Sales",
 "Kundenakquise, Betreuung und Verkauf.": "Customer acquisition, account management and selling.",
 "Vertriebsleitung": "Head of Sales",
 "Auftragsabwicklung": "Order processing",
 "Annahme, Planung und Abrechnung von Kundenaufträgen.": "Accepting, planning and invoicing customer orders.",
 "Leitung Auftragsabwicklung": "Head of Order Processing",
 "Fertigung und Montage": "Manufacturing and assembly",
 "Herstellung und Montage der Maschinen.": "Building and assembling the machines.",
 "Produktionsleitung": "Head of Production",
 "Einkauf und Lager": "Purchasing and warehouse",
 "Beschaffung von Material und Lagerhaltung.": "Procurement of materials and stock keeping.",
 "Leitung Einkauf": "Head of Purchasing",
 "Finanzen und Controlling": "Finance and controlling",
 "Buchhaltung, Berichtswesen und Steuerung.": "Accounting, reporting and management control.",
 "Leitung Finanzen": "Head of Finance",
 "Angebotserstellung": "Quotation",
 "Kalkulation und Erstellung von Kundenangeboten.": "Costing and preparing customer quotes.",
 "Zusammenarbeit und Kommunikation": "Collaboration and communication",
 "E-Mail, Dokumentenablage und interne Abstimmung.": "Email, document storage and internal coordination.",
 "IT-Leitung": "Head of IT",
 "Prozessverbesserung": "Process improvement",
 "Kontinuierliche Weiterentwicklung der Abläufe.": "Continuous improvement of processes.",
 # Applications
 "Auftragsabwicklung, Materialwirtschaft und Fakturierung.": "Order processing, materials management and invoicing.",
 "Standardsoftware": "Off-the-shelf software",
 "Betrieb: IT-Team intern, Support: Hersteller-Hotline Mo–Fr 8–17 Uhr": "Operations: internal IT team, support: vendor hotline Mon–Fri 8 am–5 pm",
 "Verwaltung von Kunden, Kontakten und Verkaufschancen.": "Managing customers, contacts and sales opportunities.",
 "Betrieb und Support: Hersteller, Ansprechpartner Vertriebsassistenz": "Operations and support: vendor, contact: sales assistant",
 "Online-Bestellung von Ersatzteilen und Zubehör.": "Online ordering of spare parts and accessories.",
 "Individualanpassung einer Standardsoftware": "Customised off-the-shelf software",
 "Betrieb: IT-Team intern, Anpassungen: externer Dienstleister WebForm GmbH": "Operations: internal IT team, customisation: external provider WebForm GmbH",
 "Steuerung und Erfassung der Fertigungsaufträge.": "Controlling and recording production orders.",
 "Betrieb: IT-Team intern, Support: Hersteller 24/7-Vertrag": "Operations: internal IT team, support: vendor 24/7 contract",
 "FinBook Buchhaltung": "FinBook Accounting",
 "Finanzbuchhaltung, Anlagenbuchhaltung und Abschlüsse.": "Financial accounting, fixed asset accounting and closing.",
 "Betrieb: IT-Team intern, Support: Hersteller-Hotline": "Operations: internal IT team, support: vendor hotline",
 "Ablage und Verwaltung von Dokumenten und Verträgen.": "Storing and managing documents and contracts.",
 "Betrieb: IT-Team intern, Support: Hersteller": "Operations: internal IT team, support: vendor",
 "TravelEasy Reisekosten": "TravelEasy Expenses",
 "Erfassung und Abrechnung von Reisekosten.": "Recording and settling travel expenses.",
 "Betrieb und Support: Hersteller": "Operations and support: vendor",
 "E-Mail, Kalender, Dateiablage und Videokonferenz.": "Email, calendar, file storage and video conferencing.",
 "laufend": "rolling",
 "Betrieb: Hersteller, Administration: IT-Team intern": "Operations: vendor, administration: internal IT team",
 "ArchivPro (Altsystem)": "ArchivPro (legacy system)",
 "Altes Archiv für gescannte Belege bis 2022.": "Old archive for scanned receipts up to 2022.",
 "Eigenentwicklung": "In-house development",
 "Nordwind GmbH (intern)": "Nordwind GmbH (internal)",
 "Betrieb: IT-Team intern, kein Herstellersupport mehr": "Operations: internal IT team, no vendor support any more",
 # Portfolio ratings
 "Trägt Aufträge, Lager und Rechnungen; der Herstellersupport endet, ein neues ERP löst es ab.": "Carries orders, warehouse and invoices; vendor support ends and a new ERP replaces it.",
 "Gute Grundlage im Vertrieb; die Angebotserstellung soll darin ausgebaut werden.": "Good foundation in Sales; quotation is to be extended in it.",
 "Wichtig für Ersatzteile, aber stark angepasst und vom Dienstleister abhängig.": "Important for spare parts, but heavily customised and dependent on the service provider.",
 "Steuert die Fertigung zuverlässig; Rückmeldungen sollen ausgebaut werden.": "Controls production reliably; confirmations are to be extended.",
 "Pflichtaufgabe, erfüllt ihren Zweck; kein Ausbau geplant.": "Mandatory task, serves its purpose; no extension planned.",
 "Wird zentrale Ablage und übernimmt das Altarchiv.": "Becomes the central document store and takes over the legacy archive.",
 "Insellösung ohne Schnittstelle; Reisekosten sollen in die Buchhaltung.": "Isolated solution without an interface; travel expenses are to move to accounting.",
 "Läuft stabil, wird aber nur noch zum Nachschlagen gebraucht.": "Runs reliably, but is only needed for looking things up.",
 # IT systems, hardware, locations, data
 "DB01 Datenbankserver": "DB01 database server",
 "Datenbank": "Database",
 "Betrieb: IT-Team intern": "Operations: internal IT team",
 "APP01 Anwendungsserver": "APP01 application server",
 "Virtuelle Maschine": "Virtual machine",
 "Virtualisierungscluster": "Virtualisation cluster",
 "Virtualisierungsplattform": "Virtualisation platform",
 "Betrieb: IT-Team intern, Hardwarewartung: Servicepartner NetCare GmbH": "Operations: internal IT team, hardware maintenance: service partner NetCare GmbH",
 "FS01 Dateiserver": "FS01 file server",
 "Cloud-Backup-Speicher": "Cloud backup storage",
 "Cloud-Speicher": "Cloud storage",
 "Betrieb: Cloud-Anbieter, Administration: IT-Team intern": "Operations: cloud provider, administration: internal IT team",
 "Server Werk 1": "Server plant 1",
 "Server Werk 2": "Server plant 2",
 "Core-Switch Werk": "Core switch plant",
 "Netzwerkgerät": "Network device",
 "Serverraum Werk Bielefeld": "Server room Bielefeld plant",
 "Musterstraße 1, 33602 Bielefeld": "Musterstraße 1, 33602 Bielefeld, Germany",
 "Eigenes Haus": "In-house",
 "Dienstleister (DataHub Frankfurt GmbH)": "Service provider (DataHub Frankfurt GmbH)",
 "Cloud-Region Deutschland": "Cloud region Germany",
 "Deutschland (Mitte)": "Germany (Central)",
 "Cloud-Anbieter (CloudOffice AG)": "Cloud provider (CloudOffice AG)",
 "Kundenstammdaten": "Customer master data",
 "10 Jahre": "10 years",
 "Auftragsdaten": "Order data",
 "Fertigungs- und Maschinendaten": "Production and machine data",
 "2 Jahre": "2 years",
 "Finanzbuchungen": "Financial postings",
 "Dokumente und Verträge": "Documents and contracts",
 "je nach Dokumentenart": "depending on document type",
 # Initiatives
 "Einführung neues ERP": "New ERP introduction",
 "Auswahl und Einführung eines Nachfolgesystems für ProFab ERP.": "Selecting and introducing a successor system for ProFab ERP.",
 "E – Möglichkeiten und Lösungen": "E – Opportunities and Solutions",
 "Migration Altarchiv": "Legacy archive migration",
 "Archivbestände aus ArchivPro in DocuFlow übernehmen, ArchivPro abschalten.": "Move the archive from ArchivPro to DocuFlow and switch ArchivPro off.",
 "IT-Betrieb": "IT operations",
 "G – Umsetzungs-Governance": "G – Implementation Governance",
 "Serverhardware Werk Bielefeld erneuern": "Renew server hardware at Bielefeld plant",
 "Austausch der beiden Server im Serverraum.": "Replacing the two servers in the server room.",
 "F – Migrationsplanung": "F – Migration Planning",
 "Webshop-Relaunch": "Web shop relaunch",
 "Neue Shopversion mit Anbindung an das künftige ERP.": "New shop version connected to the future ERP.",
 "Cloud-Backup einführen": "Introduce cloud backup",
 "Offsite-Sicherung der Datenbanken in einer Cloud-Region.": "Off-site backup of the databases in a cloud region.",
 # Relationships
 "bidirektional": "bidirectional",
 "von → nach": "from → to",
 "Echtzeit": "real time",
 "Batch, stündlich": "batch, hourly",
 "Batch, täglich": "batch, daily",
 "ereignisgesteuert": "event-driven",
 "Bestellungen und Lagerbestände": "Orders and stock levels",
 "Kundenstammdaten aus dem CRM ins ERP": "Customer master data from the CRM to the ERP",
 "Buchungssätze zur Finanzbuchhaltung": "Posting records to financial accounting",
 "Fertigungsaufträge und Rückmeldungen": "Production orders and confirmations",
 "Belege zur Ablage im DMS": "Documents for filing in the DMS",
 "DocuFlow löst das Altarchiv ab": "DocuFlow replaces the legacy archive",
 # Business units
 "GF": "MB", "VT": "SAL", "ID": "SBO", "PR": "PRD", "FI": "FIN",
 "Leitung des Unternehmens.": "Running the company.",
 "Verkauf und Kundenbetreuung.": "Selling and customer care.",
 "Innendienst": "Sales back office",
 "Auftragsannahme und -bearbeitung, Teil des Vertriebs.": "Order intake and processing, part of Sales.",
 "Leitung Innendienst": "Head of Sales Back Office",
 "Produktion": "Production",
 "Fertigung, Montage und Arbeitsvorbereitung.": "Manufacturing, assembly and production planning.",
 "Finanzen": "Finance",
 "Buchhaltung, Controlling, Einkauf und Lager.": "Accounting, controlling, purchasing and warehouse.",
 "Kaufmännische Leitung": "Head of Commercial",
 "Betrieb und Betreuung der IT.": "Running and supporting IT.",
}
# stay as they are: product and company names, versions, labels
KEEP = re.compile(r"^(ProFab ERP|ProFab Systems AG|SalesPilot CRM|SalesPilot GmbH|ShopWerk Webshop|ShopWerk AG|FertigPlus MES|MES Solutions GmbH|"
                  r"FinBook GmbH|DocuFlow DMS|DocuFlow AG|TravelEasy GmbH|CloudOffice 365|CloudOffice AG|SaaS|Cloud \(SaaS\)|Debian 12|"
                  r"Windows Server 20\d\d|Linux \(KVM\)|Server|Server Frankfurt|Servo Systems SR-\d+|SV\d+-\d+-\d+|NetLine CS-48|NL48-21-5520|"
                  r"Colocation Frankfurt|Frankfurt am Main|REST|JSON|SFTP|CSV|XML|PDF|Message Queue|IT|[\d.]+)$")

def tx(v):
    if v in TX:
        return TX[v]
    assert KEEP.match(v), "Übersetzung fehlt: %r" % v
    return v

def cell_en(col, v):
    if not isinstance(v, str) or v == "":
        return v
    if KEY.match(v):
        return key_en(v)
    if col in ("Ausgetauschte Datenobjekte",):
        return keys_en(v)
    if col == "Beziehungstyp":
        return REL[v]
    attr = ATTR.get(col)
    if attr and (attr, v) in ENUM:
        return ENUM[(attr, v)]
    return tx(v)

def rows_en(cols, rows):
    return [[cell_en(c, v) for c, v in zip(cols, r)] for r in rows]

# Main file
wb = Workbook()
ws = wb.active; ws.title = LEN["tmpl.sheet.notes"]
lines = [
 ("Sample data: Nordwind Maschinenbau GmbH (fictitious)", "title"),
 ("All data is made up and is meant for testing the Excel import and the map. The company is a small machine builder with about 250 employees.", ""),
 ("", ""),
 ("Structure", "h"),
 ("Each sheet is an element type. The column \"ID\" identifies the element on import and is stored as its external ID.", ""),
 ("The sheet \"Relationships\" connects elements by their ID. The column names match the attributes of the map.", ""),
 ("The file \"quelle-monitoring.en.csv\" is a second source with version details and is used for the conflict test.", ""),
 ("", ""),
 ("Built-in special cases for testing", "h"),
 ("1. Support ends, no successor: ProFab ERP (A-001), vendor support until 31/12/2026. Initiative IN-001 replaces it, but there is no successor system as an element yet.", ""),
 ("2. Support ends, note on the IT system: APP01 (I-002) with Windows Server 2016, vendor support until 12/01/2027.", ""),
 ("3. System being phased out with a successor: ArchivPro (A-009) is replaced by DocuFlow (A-006). No action needed must be reported here.", ""),
 ("4. Conflict between two sources: ProFab ERP has version 8.2 in Excel and 8.3 in monitoring. APP01 has Windows Server 2016 in Excel and Windows Server 2019 in monitoring.", ""),
 ("5. Element without connection: TravelEasy Expenses (A-007) has no relationship at all.", ""),
 ("6. Capability without application: Process improvement (C-008, dynamic) is not supported by any system.", ""),
 ("7. Deployment model: three SaaS applications have the deployment model set directly; the cloud backup storage (I-005) derives it from its location.", ""),
 ("8. Interfaces: five \"exchanges data with\" relationships carry direction, protocol, format, frequency and data objects.", ""),
 ("9. Portfolio: all nine applications are rated. Eliminate without an initiative: TravelEasy (A-007). Migrate without a successor: ShopWerk Webshop (A-003). Decision against the suggestion without a rationale: CloudOffice 365 (A-008). Rating against the facts: ArchivPro (A-009).", ""),
 ("10. The import sets the portfolio decision only for an administrator; otherwise it stays empty, with a note in the preview.", ""),
]
for i,(t,k) in enumerate(lines, start=1):
    c = ws.cell(row=i, column=1, value=t)
    c.font = Font(name=F, size=14 if k=="title" else 11 if k=="h" else 10, bold=k in("title","h"))
    c.alignment = Alignment(wrap_text=True, vertical="top")
ws.column_dimensions["A"].width = 120
ws.sheet_view.showGridLines = False
for t,s in sheets:
    write(SHEET[t], [COL[c] for c in s["cols"]], rows_en(s["cols"], s["rows"]))
names_en = {key_en(k): tx(v) if not KEEP.match(v) else v for k, v in names.items()}
relrows = [rows_en(REL_COLS, [r])[0] + [names_en[key_en(r[1])], names_en[key_en(r[2])]] for r in rel]
write(SHEET["Beziehungen"], [COL[c] for c in REL_COLS] + [COL["Von (Name, nur zur Lesbarkeit)"], COL["Nach (Name, nur zur Lesbarkeit)"]], relrows)
wb.save(OUT_EN)

# Business units
wb = Workbook()
ws = wb.active; ws.title = LEN["tmpl.sheet.notes"]
for i,t in enumerate([
 "Additional file for the Nordwind sample data: organization units (fictitious).",
 "Import nordwind-beispieldaten.en.xlsx first, then this file (sheet Organization units, then Relationships).",
 "The sales back office is part of Sales. Order processing is performed by the sales back office and Production.",
 "Process improvement (C-008) deliberately has no organization unit; Quotation (C-006) belongs to it via Sales (C-001).",
], start=1):
    ws.cell(row=i, column=1, value=t).font = Font(name=F, size=10)
ws.column_dimensions["A"].width = 120
write(SHEET["Organisationseinheiten"], [COL[c] for c in fb_cols], rows_en(fb_cols, fb_rows))
fb_names_en = dict(names_en, **{key_en(r[0]): tx(r[1]) for r in fb_rows})
fb_rel_cols = ["Beziehungstyp","Von (Kennung)","Nach (Kennung)"]
write(SHEET["Beziehungen"], [COL[c] for c in fb_rel_cols] + [COL["Von (Name, nur zur Lesbarkeit)"], COL["Nach (Name, nur zur Lesbarkeit)"]],
      [rows_en(fb_rel_cols, [r])[0] + [fb_names_en[key_en(r[1])], fb_names_en[key_en(r[2])]] for r in fb_rel])
wb.save(FB_EN)

# Second source
with open(CSV_EN,"w",newline="",encoding="utf-8-sig") as f:
    w = csv.writer(f, delimiter=";")
    w.writerow([LEN["import.column.key"], LEN["attr.name"], LEN["attr.version"], LEN["attr.os_and_version"]])
    w.writerows([[key_en(r[0]), names_en[key_en(r[0])], r[2], r[3]] for r in mon])
print("englisch fertig")

# Drivers and stakeholders
wb = Workbook()
ws = wb.active; ws.title = LEN["tmpl.sheet.notes"]
for i,t in enumerate([
 "Additional file for the Nordwind sample data: drivers, stakeholders and concerns (fictitious).",
 "Order: first nordwind-beispieldaten.en.xlsx, then nordwind-fachbereiche.en.xlsx (organization units), then this file.",
 "The management board and the suppliers have a concern directly about the goal ‘Cut delivery times by 20 %’; the customers and Sales about the driver that contributes to it.",
 "‘New data protection regulation’ (G-004) deliberately contributes to no goal, and nobody has a concern about ‘End-to-end digital order processing’ (G-001).",
], start=1):
    ws.cell(row=i, column=1, value=t).font = Font(name=F, size=10)
ws.column_dimensions["A"].width = 120
write(SHEET["Strategie"], [COL[c] for c in strategie["cols"]], rows_en(strategie["cols"], sh_drivers))
write(SHEET["Stakeholder"], [COL[c] for c in sh_cols], rows_en(sh_cols, sh_rows))
sh_names_en = dict(fb_names_en, **{key_en(r[0]): tx(r[1]) for r in sh_drivers + sh_rows})
write(SHEET["Beziehungen"], [COL[c] for c in fb_rel_cols] + [COL["Von (Name, nur zur Lesbarkeit)"], COL["Nach (Name, nur zur Lesbarkeit)"]],
      [rows_en(fb_rel_cols, [r])[0] + [sh_names_en[key_en(r[1])], sh_names_en[key_en(r[2])]] for r in sh_rel])
wb.save(SH_EN)
