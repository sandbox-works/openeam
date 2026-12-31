# Versionen von OpenEAM

OpenEAM zählt seine Versionen nach Semantic Versioning (`MAJOR.MINOR.PATCH`):

- **0.x:** in Entwicklung, noch nicht für den Einsatz in der Praxis freigegeben. Eine neue zweite Stelle bringt neue Funktionen, eine neue dritte nur Fehlerbehebungen.
- **1.0.0** wird erst vergeben, wenn das Programm einen Durchlauf mit echten Anwendern bestanden hat.

Welche Version läuft, zeigen die Startzeile, `-version` und nach dem Anmelden die Kontoleiste oben rechts. Ein selbst gebautes Programm ohne Nummer zeigt `dev+` und den Stand des Quellcodes. Die Beschreibung der Schnittstelle hat eine eigene Fassung (`info.version` in `/api/v1/openapi.json`), unabhängig von der Version des Programms.

**Vor jedem Update eine Sicherung anlegen** ([Daten sichern und zurückspielen](anleitung/betrieb.md#daten-sichern-und-zurückspielen)). Muss eine neue Version die Datenbank umstellen, tut sie das beim ersten Start und legt vorher selbst eine Sicherung an; danach öffnet eine ältere Version die Datenbank nicht mehr.

Je Version steht hier, was neu ist und was Betreiber tun müssen.

## 0.1.0

Veröffentlicht am 31.12.2026. Erste öffentliche Version. Sie enthält:

- die **Landkarte** in fünf Schichten (Strategie, Fähigkeiten, Anwendungen, IT-Systeme, Hardware) mit Beziehungen, Organisationseinheiten, Stakeholdern und Treibern,
- **Vorhaben und Roadmap** mit Zielbild zu einem Stichtag, Planständen, Vergleich zweier Termine und Folgenvorschau,
- **Lückenanalyse**, **Portfolio** der Anwendungen und **Abhängigkeiten**,
- **Import** aus Excel und CSV mit Importvorlagen, Pflege von Hand, mehrere Quellen mit Prioritäten, Ausfuhr als Excel-Datei,
- **Konten und Rollen**, Protokoll, automatische Sicherungen,
- **Betrieb** auf dem eigenen Rechner, mit HTTPS im Netz oder im Container, wahlweise im Mandantenbetrieb,
- die **Schnittstelle** `/api/v1` für andere Programme,
- Oberfläche und Anleitung auf Deutsch und Englisch.

Fertige Programme gibt es für Windows, macOS (Apple-Chip und Intel) und Linux (x86-64 und ARM). Geprüft ist das Programm unter Linux mit x86-64 und unter Windows 11; macOS und Linux mit ARM sind noch ungeprüft.

Betreiber müssen nichts tun.
