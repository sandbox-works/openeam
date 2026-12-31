# Fehlersuche

[Übersicht der Anleitung](../anleitung.md)

## Häufige Probleme

**Das Programm startet nicht und meldet „address already in use“.**
Auf der Adresse läuft schon etwas, oft eine zweite Kopie von OpenEAM. Die andere Kopie beenden oder mit `-addr 127.0.0.1:8081` starten und dann diese Adresse im Browser öffnen.

**Die Daten von gestern sind weg.**
Wahrscheinlich wurde eine andere Kopie des Programms gestartet, die ihre Daten in einem anderen Ordner hat. Den Speicherort zeigt die Seite „Import“ unten und das Terminal beim Start. Liegt eine Sicherung vor, lässt sie sich zurückspielen (siehe „[Daten sichern und zurückspielen](betrieb.md#daten-sichern-und-zurückspielen)“).

**Ein Programm bekommt „invalid_value“ oder „unknown_type“ (400).**
Oft schickt es die Namen aus der Oberfläche, etwa das Feld `"Kritikalität"`. Die Schnittstelle nimmt nur die festen englischen Schlüssel an (siehe „[Feste Namen (Schlüssel)](schnittstelle.md#feste-namen-schlüssel)“). Bei Auswahlwerten nennt die Meldung die erlaubten Schlüssel, alle anderen stehen unter `/api/v1/model`.

**Das Programm startet nicht und meldet „Das Programm läuft schon mit der Datenbank …“.**
Auf derselben Datenbank läuft schon eine Kopie des Programms, vielleicht in einem anderen Terminal oder als Dienst. Diese beenden und neu starten. Dieselbe Meldung kommt von `-restore` und von den Notwegen `-reset-password` und `-unlock`, solange das Programm läuft.

**Die Vorschau zeigt einen gelben Kasten „⚠ Bitte prüfen, bevor du übernimmst“.**
Das Programm vermutet, dass die gewählte Elementart oder die Reihenfolge nicht stimmt. Der Kasten nennt den Verdacht und die Lösung. Er erscheint in drei Fällen:

- *Aktualisierungsliste vor der Hauptdatei:* Es gibt noch keine Elemente, und die Datei hat Spalten, die zu einer anderen Elementart gehören. Beispiel: Liest man `quelle-monitoring.csv` als Erstes ein, schlägt das Programm „Anwendungssysteme“ vor, und die Vorschau zeigt „9 neu“, auch für die IT-Systeme APP01 und DB01. Der Kasten meldet, dass die Spalte „Betriebssystem und Version“ zum Typ „IT-Systeme“ gehört. Lösung: nicht übernehmen, zuerst die Hauptdatei einlesen, dann die Liste mit „Vorhandene Elemente aktualisieren (nach Kennung)“.
- *Beziehungen vor den Elementen:* Beim Blatt mit den Beziehungen gibt es die meisten Kennungen aus „Von“ und „Nach“ weder im Bestand noch in derselben Datei. Beispiel: Liest man `nordwind-fachbereiche.xlsx` vor der Hauptdatei ein, meldet der Kasten „8 von 14 Kennungen in „Von“ und „Nach“ gibt es weder im Bestand noch in diesem Import (A-005, A-007, F-001 …)“, dazu kommen elf Zeilenfehler. Lösung: nicht übernehmen, zuerst die Hauptdatei einlesen, dann die Datei mit den Organisationseinheiten. Beim Import aller Blätter auf einmal zählen die Elemente aus den anderen Blättern derselben Datei mit; die Hauptdatei allein löst den Kasten deshalb nicht aus.
- *Kennungen einer anderen Elementart:* Mehr als die Hälfte der Kennungen beginnt mit dem Kürzel einer anderen Art, zum Beispiel „I-“ für IT-Systeme, während „Anwendungssysteme“ gewählt ist. Als Kürzel gelten S-, F-, A-, I-, H-, L-, D- und V- wie in den Beispieldaten, und zusätzlich die Kürzel, die in den eigenen Daten schon vorkommen. Lösung: unter „Jede Zeile beschreibt“ die passende Art wählen.

Der Kasten hält nichts auf: „Übernehmen“ bleibt möglich, falls die Wahl doch stimmt. Beim regulären Ablauf (Hauptdatei, danach Monitoring-Liste) erscheint er nicht.

**Wählt man „Vorhandene Elemente aktualisieren“, obwohl es noch keine Elemente gibt,** kommt statt einer Vorschau eine Meldung, dass zuerst die Datei mit den Elementen einzulesen ist.

**„Kennung ist unbekannt (zum Anlegen den Elementtyp wählen)“.**
Beim Aktualisieren gibt es zu dieser Zeile kein Element. Die Zeile wird übersprungen. Soll das Element neu entstehen, die Elementart statt „Vorhandene Elemente aktualisieren“ wählen.

**„Element "A-001" ist unbekannt: Es fehlt im Bestand und wird in diesem Import nicht angelegt“.**
Meist wurde das Blatt mit den Beziehungen vor den Elementen eingelesen. Beim Import aller Blätter auf einmal stimmt die Reihenfolge automatisch. Sonst ist die Kennung in der Spalte „Von (Kennung)“ oder „Nach (Kennung)“ vertippt.

**„Element "A-2" ist unbekannt oder wurde in diesem Import abgelehnt (Zeile 3 im Blatt „Anwendungssysteme“)“.**
Die Zeile des Elements hatte einen Fehler und wurde nicht übernommen, darum fehlt auch die Beziehung. Den Fehler in der genannten Zeile beheben (er steht in der Vorschau beim Blatt der Elemente), dann kommt die Beziehung beim nächsten Import mit.

**„… ist zwischen … und … nicht erlaubt“.**
Diese Beziehungsart passt nicht zu den beiden Elementarten, zum Beispiel „unterstützt“ von Hardware zu einer Fähigkeit.

**„… ist kein gültiges Datum“ oder „unbekannter Wert“.**
Die Meldung nennt Blatt (bei CSV die Datei), Zeile, Spalte, den gefundenen Wert und bei Auswahlfeldern die erlaubten Werte, zum Beispiel: „Blatt „Anwendungssysteme“, Zeile 3, Spalte „Kritikalität“: unbekannter Wert "kritisch" (erlaubt: unkritisch, wichtig, geschäftskritisch)“. Heißt die Spalte in der Datei anders als das Feld, steht das Feld dahinter, etwa „Spalte „Krit“ (Feld Kritikalität)“. Beim Beziehungstyp zählt die Meldung alle Beziehungstypen auf. Über die Schnittstelle kommen dieselben Meldungen. In der Datei korrigieren und neu wählen. Fehlerhafte Zeilen werden nicht übernommen, der Rest schon. Ein einziger falscher Wert genügt, damit die ganze Zeile fehlt; die übrigen Felder dieser Zeile werden also auch nicht übernommen. Groß- und Kleinschreibung ist kein Fehler. Mit den Auswahllisten der Importvorlagen passieren solche Fehler gar nicht erst.

**Nach einem Update sieht alles aus wie vorher.**
Es läuft noch das alte Programm. Eine neue Programmdatei wirkt erst, wenn das Programm beendet (im Terminal Strg+C) und neu gestartet wird. Danach die Seite im Browser neu laden.

**Ein Blatt wird nicht erkannt.**
Im Kasten „Alle Blätter auf einmal übernehmen“ die Elementart unter „Jede Zeile beschreibt“ von Hand wählen, oder das Blatt so benennen wie die Schicht. Heißt es „Organisation“, sagt das der Hinweis in der Vorschau: Für Organisationseinheiten das Blatt „Organisationseinheiten“, „Fachbereiche“ oder „Abteilungen“ nennen.

**Eine Handeingabe wird von einem Import nicht überschrieben.**
Das ist gewollt. Gilt wieder der Importwert, „Manuellen Wert verwerfen“ klicken.

**Im Zielbild fehlt ein Element nicht, obwohl ein Vorhaben es ablöst.**
Das Vorhaben braucht ein Ende vor oder am Stichtag, darf nicht „zurückgestellt“ sein, und die Beziehung „betrifft“ braucht die Wirkung „löst ab“ oder „außer Betrieb“. Das Seitenfenster des Vorhabens zeigt Status, Ende und Beziehungen.

**Ein abgelöstes Element steht im Ist-Stand noch da, obwohl das Vorhaben abgeschlossen ist.**
Das ist gewollt: Der Ist-Stand zeigt, was in den Daten steht, Vorhaben verändern ihn nicht. Beim Element den Lebenszyklus auf „Außer Betrieb“ setzen oder „Gültig bis“ eintragen, oder das Element löschen.

**Ein Kollege hat sein Passwort vergessen.**
Ein Administrator klickt auf der Seite „Konten“ bei diesem Konto auf **Neues Startpasswort** und gibt das angezeigte Passwort weiter.

**Passwort vergessen oder Anmelden gesperrt** (eigenes Konto, kein anderer Administrator da).
Programm beenden (Strg+C) und im selben Ordner einmal mit dem Notweg starten, zum Beispiel unter Linux:

`./openeam-linux-amd64 -reset-password max`

Das Programm setzt ein neues Startpasswort, zeigt es einmal im Terminal an (etwa `Neues Startpasswort für max: b39L-VfEg-EfPw-NjBp`), beendet alle Anmeldungen dieses Kontos, hebt Sperren auf, entsperrt das Konto, falls es gesperrt war, und beendet sich. Danach normal starten, mit dem Startpasswort anmelden und gleich ein eigenes wählen. Ist nur die Sperre nach Fehlversuchen das Problem, reicht `-unlock max`; das Passwort bleibt dann gleich. Im Mandantenbetrieb zählt auch ein falsches eigenes Passwort beim Bestätigen mit (Startpasswort, Konten aus einer Datei, Zurücksetzen, Archivieren, Wiederaktivieren, Löschen, Wiederherstellen); welcher Schritt es war, steht im Reiter **Systemprotokoll** beim Eintrag „Bestätigung fehlgeschlagen“. Gibt es das Konto nicht, meldet das Programm „Fehler: ein Konto "…" gibt es nicht“. Wer `-data` benutzt, gibt es hier ebenfalls an, im Mandantenbetrieb auch `-multi-tenant`. Läuft das Programm noch, ändert der Notweg nichts und meldet „Das Programm läuft schon mit der Datenbank …“.

**Die Seite „Ersten Verwalter einrichten“ meldet „Der Einrichtungscode stimmt nicht“.**
Der Code steht im Terminal, in dem das Programm läuft, und gilt nur für diesen Lauf. Nach einem Neustart den neuen Code nehmen.

**Mitten in der Arbeit erscheint die Anmeldeseite.**
Die Anmeldung ist abgelaufen (12 Stunden ohne Bedienung oder 7 Tage insgesamt) oder wurde über den Notweg beendet. Neu anmelden; bereits gespeicherte Änderungen sind nicht verloren.

**„… ist schon Teil von …; „… ist Teil von …“ ergäbe einen Ring.“**
Die neue Beziehung „ist Teil von“ würde eine Hierarchie im Kreis schließen. Die Meldung nennt den Weg, der schon besteht, etwa „FB-001 ist schon Teil von FB-003 (über FB-002)“. Abhilfe: die Hierarchie prüfen und die falsche der beteiligten Beziehungen löschen. Beim Import wird nur diese Zeile abgelehnt.

**„Der Beginn (…) liegt nach dem Ende (…) bei …“**
Ein Vorhaben kann nicht enden, bevor es beginnt. Das Programm lehnt jede Änderung ab, nach der der gültige Beginn hinter dem gültigen Ende läge: im Seitenfenster, beim Import (nur diese Zeile; eine Beziehung zu diesem Vorhaben in derselben Datei wird mit Hinweis auf die Zeile abgelehnt) und über die Schnittstelle (Fehler `start_after_end`). Abhilfe: beide Termine zusammen im Fenster „Termine“ der Roadmap ändern (siehe [Roadmap und Vorhaben](landkarte-und-roadmap.md#roadmap-und-vorhaben)), oder im Seitenfenster den anderen Termin zuerst anpassen, etwa erst das Ende nach hinten setzen und dann den Beginn. Gleicher Tag für Beginn und Ende ist erlaubt. Ältere Daten mit vertauschten Terminen bleiben stehen, bis einer der beiden Termine geändert wird; andere Felder lassen sich weiter ändern. Die Roadmap zeigt sie mit dem Hinweis „Beginn liegt nach dem Ende“.

**„Nicht gespeichert: Termine oder Status von … wurden seit der Vorschau geändert“.**
Während das Fenster „Folgen der Änderung“ offen war, hat ein Import, eine Lieferung oder eine andere Person Beginn, Ende oder Status dieses Vorhabens geändert. Gespeichert wurde nichts, die Daten sind neu geladen. Die Termine ansehen und die Änderung bei Bedarf noch einmal machen; das Fenster zeigt dann die Folgen auf dem neuen Stand.

**Das Fenster „Folgen der Änderung“ meldet einen Konflikt, obwohl nur ein Termin geändert wurde.**
Der neue Handwert weicht vom Wert eines Imports ab. Beide bleiben stehen, es gilt der mit der höheren Priorität (siehe [Mehrere Quellen und Widersprüche](daten-pflegen-und-importieren.md#mehrere-quellen-und-widersprüche)). Der Konflikt steht danach auch in der Lückenanalyse. Wer zum Wert des Imports zurück will, nimmt „Manuellen Wert verwerfen“ im Seitenfenster.

**Die Leiste „Rückgängig“ fehlt nach einer Terminänderung.**
Die Leiste über der Roadmap erscheint nur nach „Speichern“ im Fenster „Termine“, nach dem Ziehen eines Balkens und nach dem Ziehen einer Planstandlinie (siehe [Roadmap und Vorhaben](landkarte-und-roadmap.md#roadmap-und-vorhaben)). Es gibt immer nur eine Leiste: Zieht man danach etwas anderes, gilt „Rückgängig“ nur noch für das Letzte. Wer Beginn oder Ende mit dem Stift im Seitenfenster ändert, bekommt keine Leiste. Dort nimmt „Manuellen Wert verwerfen“ den Handwert zurück; danach gilt wieder der Wert einer anderen Quelle, falls es einen gibt. Die Leiste verschwindet auch nach „Rückgängig“, nach dem × und beim Neuladen der Seite.

**In der Roadmap fehlen „+ betrifft“ und „+ dient“, in den Lücken „Vorhaben zu dieser Lücke anlegen“.**
Diese Knöpfe sehen nur Architekten und Administratoren. Pfleger legen „betrifft“ und „dient“ nie an, auch nicht bei eigenen Vorhaben, und legen keine Elemente an; „+ hängt ab von“ sehen sie bei ihren eigenen Vorhaben. Leser ändern nichts. In den Lücken fehlt der Knopf außerdem bei allen Lücken an einem Vorhaben, auch bei den Arten 10 bis 13.

**Als Pfleger fehlen die Stifte, oben steht „Nur ansehen“.**
Das Element ist Ihnen nicht zugeordnet. Ein Architekt oder Administrator trägt Sie im Seitenfenster unter „Pflegende Konten“ (Bereich „Pflege“) ein, beim Element selbst oder bei einem übergeordneten Element gleichen Typs. Danach die Seite neu laden. Fehlen die Stifte auch an Elementen mit Ihrem Namen, prüfen Sie oben rechts die Rolle: Nur mit der Rolle Pfleger wirkt der Eintrag.

**„Sie pflegen „…“ (…) nicht. Ändern dürfen Sie nur Elemente, bei denen Sie unter „Pflegende Konten“ stehen, und deren Unterelemente.“**
Der Eintrag wurde inzwischen entfernt, oder ein anderes Fenster zeigt einen alten Stand. Seite neu laden; dann stimmen die Stifte wieder.

**„Beziehungen legen Sie nur von einem Element aus an, das Sie pflegen: …“**
Als Pfleger legen Sie nur Beziehungen an, die bei Ihrem Element beginnen. Soll ein fremdes Element auf Ihres zeigen, etwa eine andere Organisationseinheit, die Ihre Anwendung nutzt, pflegt das, wer jenes Element pflegt, oder ein Architekt.

**„Beziehungen „betrifft“ gehören zur Planung der Vorhaben und werden von Architekten gepflegt.“** (ebenso „dient“)
Vorhaben und Ziele plant ein Architekt; Pfleger legen diese Beziehungen nie an und löschen sie nicht.

**Hinter einem Namen unter „Pflegende Konten“ steht „wirkt nicht“.**
Das Konto ist gesperrt oder hat nicht die Rolle Pfleger. Der Eintrag gibt dann keine Rechte, bleibt aber stehen. Unter „Konten“ die Rolle auf Pfleger setzen oder die Sperre aufheben, oder den Eintrag entfernen.

**Beim Start meldet das Programm „die Datenbank hat Schemastand …, dieses Programm kennt nur …“.**
Die Datenbank wurde schon von einer neueren Version des Programms benutzt und angepasst. Ältere Versionen öffnen sie dann nicht mehr. Die neuere Version starten oder eine Sicherung aus der Zeit davor zurückspielen.

**Beim Start: „Start abgebrochen: ohne HTTPS lauscht das Programm nur auf dem eigenen Rechner“.**
Bei `-addr` steht eine Adresse, die aus dem Netz erreichbar wäre, etwa `:8080` oder `192.168.1.5:8080`. Für die Arbeit allein `-addr 127.0.0.1:8080` nehmen, für Kollegen im Netz HTTPS einrichten (siehe „[Für Kollegen im Netz freigeben](betrieb.md#für-kollegen-im-netz-freigeben)“).

**Beim Start: „hinter einem Webserver lauscht das Programm ohne eigenes HTTPS nur auf 127.0.0.1 oder ::1“.**
`-behind-proxy` ist angegeben, aber das Programm soll auf einer Netzadresse lauschen. Läuft der Webserver auf demselben Rechner, `-addr 127.0.0.1:8080` nehmen. Läuft er auf einem anderen Rechner, dem Programm zusätzlich ein Zertifikat geben (`-tls-cert`, `-tls-key`) und den Webserver per HTTPS weiterleiten lassen.

**Beim Start: „Zertifikat oder Schlüssel lässt sich nicht laden“ oder „das Zertifikat ist … abgelaufen“.**
Die Dateien fehlen, sind vertauscht oder passen nicht zueinander, oder das Zertifikat gilt nicht mehr. Beide Dateien müssen im PEM-Format vorliegen (Text, beginnt mit `-----BEGIN`).

**Im Browser steht nur „Diese Adresse ist nur über den Webserver erreichbar.“**
Das Programm läuft mit `-behind-proxy` und wurde direkt aufgerufen statt über den Webserver. Die Adresse des Webservers öffnen, etwa `https://landkarte.nordwind.example`. Erscheint die Meldung trotzdem, stimmt die Adresse bei `-behind-proxy` nicht mit der des Webservers überein.

**„Der Webserver schickt keine Absenderadresse (X-Forwarded-For)“ oder „Der Webserver meldet keine HTTPS-Verbindung“.**
Dem Webserver fehlt ein Teil der Einrichtung. Bei nginx die drei Zeilen `proxy_set_header` aus dem Beispiel unter „[Für Kollegen im Netz freigeben](betrieb.md#für-kollegen-im-netz-freigeben)“ ergänzen und die Seite über `https://` aufrufen. Caddy setzt beides von selbst.

**Der Zugangsschlüssel ist nicht mehr zu sehen.**
Das ist Absicht: Er erscheint nur einmal direkt nach dem Anlegen. Das Werkzeug kann ihn nicht wieder anzeigen. Einen neuen Schlüssel anlegen und den alten sperren.

**„Ein Schlüssel gilt höchstens 24 Monate“ oder „Das Ablaufdatum muss in der Zukunft liegen“.**
Beim Anlegen und Verlängern ist frühestens morgen und spätestens der Tag in zwei Jahren erlaubt. Für länger laufende Programme rechtzeitig verlängern; 30 Tage vorher erinnert der Hinweis auf der Kontenseite.

**„Die Quelle … ist neu. Bitte ihre Priorität angeben“.**
Für einen Lieferschlüssel mit einer Quelle, die es noch nicht gibt, legt der Administrator gleich die Priorität fest (1 bis 100). Bei einer vorhandenen Quelle bleibt deren Priorität; ändern lässt sie sich nur in der Oberfläche.

**Ein Programm bekommt mit seinem Schlüssel „Nicht angemeldet“ (401).**
Der Schlüssel fehlt, ist falsch kopiert, abgelaufen oder gesperrt; die Antwort sagt, was davon zutrifft. Der Schlüssel muss im Kopf `Authorization: Bearer …` stehen. Schlüssel gelten nur für Adressen, die mit `/api/v1/` beginnen, nicht für die Seiten der Oberfläche. Nach 20 falschen Schlüsseln vom selben Rechner antwortet das Programm 15 Minuten lang mit „Zu viele Anfragen“ (429).

**„Zugangsschlüssel gehören in den Kopf …“ (400).**
Der Schlüssel stand in der Adresse, etwa `?token=eak_…`. Das lehnt das Programm ab, denn Adressen landen in Protokollen von Webservern und im Verlauf des Browsers. Den Schlüssel sicherheitshalber sperren, einen neuen anlegen und ihn im Kopf `Authorization` mitschicken.

**Ein Dienstkonto meldet sich auf der Anmeldeseite nicht an.**
Das ist Absicht. Dienstkonten haben kein Passwort und arbeiten nur mit Zugangsschlüsseln. Auch der Notweg `-reset-password` lehnt sie ab.

**Neu anfangen.**
Auf der Seite „Import“ ganz unten **Alle Daten löschen** und die Rückfrage bestätigen. Das lässt sich nicht rückgängig machen, außer durch Zurückspielen einer Sicherung. Deshalb vorher **Sicherung erstellen** klicken. Gelöscht werden auch alle Planstände und alle Einträge unter „Pflegende Konten“. Konten, Dienstkonten, Zugangsschlüssel und Protokoll bleiben erhalten; die Prioritäten der Quellen sind danach weg und werden beim nächsten Import neu festgelegt. Die Rückfrage nennt beides, was gelöscht wird und was bleibt. Lieferschlüssel können danach nicht liefern, bis ihre Quelle wieder eine Priorität hat: Im Reiter **Konten** erscheint dazu im Bereich „Dienstkonten und Zugangsschlüssel“ ganz oben ein orange hinterlegter Hinweis „Lieferungen werden abgelehnt“ mit einem Feld für die Priorität (vorgeschlagen 80) und dem Knopf **Festlegen**. Er erscheint nur für Administratoren und nur, solange die Priorität fehlt; danach verschwindet er.

**Ein Programm bekommt beim Liefern „source_without_priority“ (409).**
Die Quelle des Lieferschlüssels hat keine Priorität, meist weil alle Daten gelöscht wurden. Die Meldung nennt die Quelle. Im Reiter **Konten** die Priorität festlegen, siehe oben; danach nimmt das Programm die Lieferungen wieder an.

**Ein Programm bekommt beim Dateiimport „mapping_missing“ (400).**
Für die Spalten dieser Datei gibt es noch keine gespeicherte Zuordnung, und sie stammt auch nicht unverändert aus einer Importvorlage. Die Datei einmal in der Oberfläche importieren (Seite „Import“, mit demselben Ziel), dann merkt sich das Programm, welche Spalte welches Feld ist. Ändern sich Spaltenüberschriften oder ihre Reihenfolge, gilt das als neue Datei. Alternativ schickt das Programm die Zuordnung im Feld `mapping` mit.

**Beim Hochladen: „Die Datei hat mehr als 2000000 Zellen und wird nicht eingelesen“ (oder „mehr als … Zeilen“, „mehr als … Spalten“, „ungültige Zeilennummer“, „entpackt zu groß“).**
Die Datei überschreitet eine der Grenzen aus „[Wie die Excel- oder CSV-Datei aufgebaut sein muss](daten-pflegen-und-importieren.md#wie-die-excel--oder-csv-datei-aufgebaut-sein-muss)“, oder sie ist beschädigt und nennt etwa eine Zeilennummer, die es in Excel nicht gibt. Die Daten auf mehrere Dateien verteilen; bei einer beschädigten Datei sie in Excel öffnen und neu speichern. Über die Schnittstelle kommt dieselbe Meldung mit dem Code `payload_too_large` (413).

**Beim Hochladen: „Der Speicher für hochgeladene Dateien ist gerade voll“.**
Alle Konten zusammen (im Mandantenbetrieb auch die anderen Mandanten) haben gerade so viele große Dateien hochgeladen, wie das Programm im Arbeitsspeicher bereithält. Nach einigen Minuten erneut versuchen; hochgeladene Dateien verfallen nach 30 Minuten. Über die Schnittstelle kommt `rate_limited` (429) mit `Retry-After`, ebenso, wenn ein Konto schon zwei Dateiimporte gleichzeitig laufen hat.

**„Die hochgeladene Datei ist nicht mehr vorhanden. Bitte erneut hochladen.“**
Seit dem Hochladen sind mehr als 30 Minuten vergangen, das Konto hat inzwischen zwei weitere Dateien hochgeladen, oder das Programm wurde neu gestartet. Die Datei noch einmal hochladen.

**Ein Programm bekommt „type_not_allowed“ (403).**
Der Schlüssel ist auf bestimmte Elementtypen beschränkt, etwa nur IT-Systeme und Hardware, und die Lieferung betrifft einen anderen Typ, zum Beispiel eine Anwendung oder einen Standort. Bei Bedarf einen Schlüssel ohne diese Beschränkung anlegen.

**Ein Treiber steht in der Gruppe „Ziele“.**
Das Feld „Typ“ ist leer oder steht auf „Ziel“; leer gilt als Ziel. Im Seitenfenster beim Feld „Typ“ „Treiber“ wählen. Beim Import muss in der Spalte „Typ“ „Treiber“ stehen (englisch „Driver“).

**Die Auswahl „Organisationseinheit“ fehlt auf der Landkarte.**
Sie erscheint erst, wenn es mindestens eine Organisationseinheit gibt, die im gewählten Bild vorhanden und nicht „Außer Betrieb“ ist. Organisationseinheiten legt man mit „+ Neues Element“ an oder liest sie ein (Blatt „Organisationseinheiten“).

**Bei einer Anwendung fehlt die Zeile „Genutzt von“, obwohl eine Organisationseinheit die Fähigkeit ausführt.**
Die Anwendung muss die Fähigkeit selbst oder eine ihrer Unterfähigkeiten „unterstützen“; eine übergeordnete Fähigkeit reicht nicht. Außerdem zählen Elemente „Außer Betrieb“ und Elemente, die es im gewählten Bild nicht gibt, nicht mit. Im Zweifel die Kette im Graphen ansehen („Abhängigkeiten zeigen“ bei der Organisationseinheit).

**„Änderungen bis Stichtag“ zeigt nur blasse Kacheln und keine Zahlen.**
Der Stichtag ist noch heute. Einen späteren Tag eintragen oder unter „Zielbild nach …“ einen Planstand oder ein Vorhaben wählen (siehe „[Änderungen bis Stichtag](landkarte-und-roadmap.md#änderungen-bis-stichtag)“).

**Die Auswahl „Zielbild nach …“ zeigt „frei gewähltes Datum“, obwohl eben noch ein Planstand gewählt war.**
Der Planstand wurde inzwischen gelöscht, vielleicht von jemand anderem. Der Stichtag bleibt stehen; im Protokoll steht, wer ihn gelöscht hat. Wer den Stichtag behalten will, legt ihn unter „Planstände …“ neu an (siehe „[Planstände](landkarte-und-roadmap.md#planstände)“).

**Den Knopf „Planstände …“ gibt es nicht.**
Er erscheint nur in den Ansichten „Zielbild zum Stichtag“ und „Änderungen bis Stichtag“ und nur für Architekten und Administratoren. Leser und Pfleger wählen Planstände nur aus.

**Eine Planstandlinie in der Roadmap lässt sich nicht ziehen.**
Ziehen dürfen nur Architekten und Administratoren, und nur mit der Maus. Liegen mehrere Planstände am selben Tag, teilen sie sich eine Linie, die sich nicht ziehen lässt; dann den Stichtag über „Planstände …“ in der Landkarte ändern.

**Die Startpasswörter aus „Konten aus einer Datei anlegen“ sind weg.**
Das Programm zeigt sie nur einmal und speichert sie nicht. Für jedes betroffene Konto im Reiter **Konten** **Neues Startpasswort** klicken; die Mitgliedschaften bleiben.

**„Konten anlegen“ bleibt grau.**
Daneben steht der Grund: Mit „Alles oder nichts“ hat die Datei Zeilen mit Fehlern (beheben oder das Häkchen abschalten), oder die Datei ändert nichts („Es gibt nichts anzulegen oder zu ändern.“).

## Was noch nicht geht

- **Pfleger:** Ganze Organisationseinheiten lassen sich nicht als Pflegende eintragen, nur einzelne Personen. Pfleger legen keine Elemente an, importieren nicht und können einzelne Felder nicht von der Pflege ausnehmen. „Pflegende Konten“ lassen sich über die Schnittstelle weder lesen noch setzen und nicht per Import einlesen. Eine eigene Startseite für Pfleger gibt es nicht; der Filter „Nur meine Elemente“ ist der Einstieg.
- **Englisch:** Die Meldungen im Terminal beim Start gibt es nur auf Deutsch. Die Anleitung gibt es auf Englisch unter `docs/en/user-guide.md`.
- **Zwei-Faktor-Anmeldung, Single Sign-on, Passwort per E-Mail zurücksetzen:** gibt es nicht. Ein vergessenes Passwort setzt ein Administrator neu, für den letzten Administrator hilft der Notweg.
- **Verschlüsselte Datenbank:** Datenbank und Sicherungen liegen unverschlüsselt im Ordner `data`. Wer ihn lesen kann, sieht alles. Den Ordner nur für das Konto freigeben, unter dem das Programm läuft.
- **Zertifikate holen:** Das Programm besorgt und erneuert Zertifikate nicht selbst. Das übernimmt ein Webserver wie Caddy, oder man tauscht die Dateien von Hand; das Programm lädt sie dann ohne Neustart.
- **Container:** Ein fertiges Image zum Herunterladen gibt es nicht, nur den Bau auf dem eigenen Rechner (siehe „[Im Container betreiben](betrieb.md#im-container-betreiben)“). Für Kubernetes oder mehrere Container mit derselben Datenbank ist nichts vorbereitet.
- **Verlauf je Feld:** Das Programm merkt sich je Quelle nur den aktuellen Wert mit Person und Datum. Frühere Werte stehen nur als Kurztext im Protokoll („alt → neu“), und das sehen nur Administratoren. Einen Verlauf am Feld zum Durchblättern oder Zurückholen gibt es nicht. Bei Importen nennt das Protokoll nur die Zahlen, nicht die einzelnen geänderten Werte.
- **Ausfuhr:** Die Excel-Datei enthält nur die gültigen Werte, keine Herkunft, keine Konten, keine Planstände und kein Protokoll. Andere Formate (CSV, JSON, ArchiMate) gibt es nicht; eine einzelne Elementart oder eine Auswahl lässt sich nicht für sich ausführen.
- **Protokoll ausgeben oder aufräumen:** Das Protokoll lässt sich nicht als Datei speichern, und alte Einträge löscht das Programm nicht von selbst; nur Zurückspielen, Zurücksetzen und Löschen eines Mandanten ersetzen es mit der ganzen Datei (siehe „Protokoll“ in der Seite zum Betrieb).
- **Schnittstelle für andere Programme:** Programme können mit einem Zugangsschlüssel lesen, liefern und Dateien importieren. Alle Lieferungen einer Quelle in einem Zug zurücknehmen geht noch nicht, nur Wert für Wert im Seitenfenster oder Element für Element über die Schnittstelle. Eine Seite zum Durchklicken der Beschreibung gibt es nicht.
- **Viele Benutzer gleichzeitig:** Das Programm arbeitet mit einer einzigen Datenbankverbindung (im Mandantenbetrieb einer je Datei); alle Zugriffe auf dieselbe Datei laufen nacheinander. Das reicht für eine Handvoll gleichzeitiger Benutzer, nicht für viele.
- **Sicherungen verwalten:** Im Einzelbetrieb lassen sich Sicherungen in der Oberfläche nur anlegen; Zurückspielen geht nur mit `-restore` bei beendetem Programm (im Mandantenbetrieb über den Reiter **Mandanten**). Das Programm räumt nur alte automatische Sicherungen auf; von Hand erstellte, die vor einem Update, die ersetzten und im Mandantenbetrieb die vor dem Zurücksetzen und vor dem Archivieren räumt man selbst im Ordner `data` auf. Sicherungen auf einen anderen Rechner kopiert das Programm nicht.
- **Mandantenbetrieb:** Archivierte Mandanten löscht das Programm nie von selbst, auch nicht nach einer Frist; ein gelöschter Mandant lässt sich im Programm nicht zurückholen (die letzte Sicherung in `data/backups/deleted` bleibt für den Betreiber). Einen Mandanten, dessen Datei fehlt, kann man weder archivieren noch löschen. Ältere Sicherungen eines gelöschten Mandanten räumt das Programm nicht auf. Eine Vorlage lässt sich in der Oberfläche nicht hochladen (eine fertige Datenbank legt der Betreiber in den Ordner `data/templates`). Die Sicherungen vor dem Zurücksetzen räumt das Programm nicht auf. Die Rolle in einem Mandanten ändert nur der Systemverwalter, nicht der Administrator des Mandanten. Konten aus einer Datei legen keinen Mandanten an. Eine bestehende Installation lässt sich nicht in den Mandantenbetrieb umstellen. `-backup` und `-restore` gibt es dort nicht; die ganze Installation sichert man durch Kopieren des Datenordners bei beendetem Server. Von den Sammelausfuhren im Ordner `data/exports` behält das Programm nur die fünf neuesten; die Zahl lässt sich nicht einstellen. Der Reiter **Protokoll** zeigt nur das Protokoll des gewählten Mandanten; was in der Kontenverwaltung geändert wurde, zeigt der Reiter **Systemprotokoll**, ohne Bezeichnung und Quelle der Zugangsschlüssel.
- **Abhängigkeiten als Bild:** Der Graph lässt sich nicht als Bild speichern oder drucken.
- **Andere Schreibweisen in Auswahlfeldern zuordnen:** Steht in der Datei „kritisch“ statt „geschäftskritisch“, wird die Zeile abgelehnt. Eine Abfrage, die solche Werte einem erlaubten Wert zuordnet und sich die Wahl für den nächsten Import merkt, gibt es nicht. Ausweg: in Excel mit Suchen und Ersetzen korrigieren oder gleich eine Importvorlage mit Auswahllisten nehmen.
- **Importvorlage mit Vorhaben:** Die Vorlagen enthalten keine Vorhaben und keine Beziehungen „betrifft“ und „dient“. Wer Vorhaben importieren will, nimmt den Aufbau der Beispieldatei `nordwind-beispieldaten.xlsx` (Blätter „Vorhaben“ und „Beziehungen“ mit Spalte „Wirkung“).
- **Importwerte annehmen oder ablehnen:** Liefert ein Import einen anderen Wert als eine Handeingabe, erscheint er nur als Abweichung. Man kann ihn nicht ausdrücklich ablehnen und sich die Ablehnung merken lassen. „Manuellen Wert verwerfen“ wirkt wie Annehmen.
- **Angaben an Beziehungen ändern:** Protokoll, Wirkung oder Beschreibung einer bestehenden Beziehung lassen sich nicht bearbeiten. Ausweg: Beziehung löschen und neu anlegen.
- **Geplante Änderungen einzelner Werte:** Man kann nicht festhalten, dass ein Feld ab einem Datum einen neuen Wert bekommt. Im Zielbild zeigt „ändert“ nur ein Zeichen, keinen neuen Wert.
- **Vergleich in den Abhängigkeiten und mit dem Ist-Stand:** Die Ansicht „Änderungen bis Stichtag“ gibt es nur auf der Landkarte; sie vergleicht das Zielbild heute oder zu einem Planstand mit dem Zielbild zum Stichtag, nicht den Ist-Stand. Werte einzelner Felder und Beziehungen für sich vergleicht sie nicht. Liegt der Stichtag vor dem Beginn des Vergleichs (etwa „Vergleich ab“ ein Planstand im Jahr 2027 und der Stichtag heute), liest sie die Änderungen rückwärts, ohne Hinweis: Was bis zum Planstand entfällt, steht dann als „neu“, und neue Lücken stehen als „geschlossen“.
- **Folgenvorschau:** Die Folgen zeigt das Programm nur vor einer Änderung an Beginn, Ende oder Status eines Vorhabens, nicht beim Anlegen oder Löschen von „betrifft“, nicht bei „Manuellen Wert verwerfen“ und nicht über die Schnittstelle. Lücken je Planstand rechnet die Vorschau nicht. Bei großen Beständen warten andere Personen, solange eine Vorschau rechnet.
- **Balken ohne Maus verschieben:** Ziehen geht nur mit der Maus. Tastenkürzel am Balken, eine Ansage für Bildschirmleser und Ziehen mit dem Finger auf Tablet oder Telefon gibt es noch nicht. Mit der Tastatur und auf Touchgeräten ändert man Termine über den Knopf „Termine“ (siehe [Roadmap und Vorhaben](landkarte-und-roadmap.md#roadmap-und-vorhaben)).
- **Planstände:** Ein Planstand friert das Zielbild nicht ein; er zeigt immer den heutigen Plan zu seinem Stichtag. In der Roadmap verschiebt man Planstände nur mit der Maus, nicht mit Tastatur oder Finger, und nicht, wenn mehrere am selben Tag liegen. Zeigt ein zweiter Browser schon die Landkarte und ist dort ein Planstand gewählt (unter „Zielbild nach …“ oder „Vergleich ab“), gleicht er die Planstände bei jeder Änderung von Ansicht oder Stichtag ab: Ein inzwischen gelöschter Planstand fällt auf „frei gewähltes Datum“ bzw. „heute“ zurück, ein verschobener bringt seinen neuen Stichtag mit. Ist kein Planstand gewählt, sieht er neue oder geänderte Planstände erst nach dem Neuladen der Seite.
- **Überfällige Vorhaben und Abhängigkeiten:** Ein Vorhaben „geplant“ oder „in Umsetzung“, dessen Ende vorbei ist, meldet die Lückenanalyse (Art 10); im Zielbild zählt es trotzdem als erfolgt. Abhängigkeiten zwischen Vorhaben stehen in der Roadmap nur als Text, ohne Pfeile. Eine Abhängigkeit im Kreis (zwei Vorhaben hängen voneinander ab) lehnt das Programm nicht ab; die Lückenanalyse meldet sie nur, wenn die Enden verschieden sind.
- **Treiber in den Abhängigkeiten:** Die Zusammenfassung unter „Abhängigkeiten“ zählt Treiber als „Ziel“, etwa „hängt ab von: 1 Ziel, …“ bei „Lieferzeiten um 20 % senken“ (siehe „[Treiber und Ziele](landkarte-und-roadmap.md#treiber-und-ziele)“).
- **Stakeholder in den Abhängigkeiten:** „hat Anliegen“ wirkt im Abhängigkeitsgraphen nicht; ein Stakeholder hat dort weder Abhängigkeiten noch Auswirkungen.
- **Vorlauf je Elementart:** Der Vorlauf für die Support-Warnung gilt für alle Elementarten gleich.
- **Stichtag der Lückenanalyse:** Im Reiter „Lücken“ prüft sie immer zum heutigen Tag, mit dem Ist-Stand. Vorhaben wirken dort nicht. Nur über die Schnittstelle (`/api/v1/gaps?date=…`) lässt sich ein anderer Tag angeben, auch dann mit dem Ist-Stand ohne Vorhaben.
