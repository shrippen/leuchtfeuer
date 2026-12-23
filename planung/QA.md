# Aufgaben für die QA-Runden

Ziel in den Worten der Persona, ohne Weg und ohne Namen von Bedienelementen. Der Tester sieht nur die Spalte „Aufgabe“.
Bezug: Abschnitt in `README.md`. Die Demo läuft mit fester Uhrzeit; Wecker und Timer klingeln dort nicht.

| Id | Persona | Aufgabe | Art | Bezug | Endzustand |
|---|---|---|---|---|---|
| R1 | Renate | Morgen musst du ausnahmsweise um sechs Uhr aufstehen. Sorge dafür, dass es dann klingelt, aber nur morgen. | Abdeckung | Alarms | ein einmaliger Wecker, morgen 06:00, an |
| R2 | Renate | Die Nudeln brauchen acht Minuten. Lass dich daran erinnern. Dann sind sie doch schon fertig: Es soll nicht mehr klingeln. | Abdeckung | timers | kein Timer mit 8 Minuten übrig, er war gestellt |
| R3 | Renate | Nachts ist der Lautsprecher zu laut, wenn jemand versehentlich Musik anmacht. Stell ihn so ein, dass er zwischen zehn Uhr abends und sieben Uhr früh leise bleibt. | Abdeckung | Quiet hours | Ruhezeit an, 22:00 bis 07:00 |
| R4 | Renate | Du willst Radio hören, irgendeinen Sender, und dann etwas leiser machen. Danach soll es in einer Dreiviertelstunde von selbst ausgehen. | Kette | Web radio, sleep timer | Sender spielt, Schlummertimer 45 min |
| R5 | Renate | Was würdest du als Nächstes ausprobieren? Etwa zehn Minuten. | Frei | | |
| J1 | Jonas | Der Lautsprecher soll „Workshop“ heißen, überall. Prüfe, wo der Name danach auftaucht. | Kette | Web interface | Name „Workshop“ gespeichert |
| J2 | Jonas | Ein Skript von dir soll den Zustand des Lautsprechers abfragen, aber nichts verändern können. Verschaff ihm Zugang und wirf den Zugang danach wieder weg. | Abdeckung | API keys | kein Schlüssel übrig, einer mit Leserecht war da |
| J3 | Jonas | Sichere alles, was du eingestellt hast, ändere dann etwas und stell den alten Stand wieder her. | Kette | backup and restore | Einstellung wieder wie zuvor |
| J4 | Jonas | In der Werkstatt und in der Küche soll dieselbe Musik laufen. Finde heraus, ob und wie das geht. | Abdeckung | Groups | gefunden, was dafür nötig ist |
| J5 | Jonas | Home Assistant soll den Lautsprecher steuern. Richte ein, was du auf dieser Seite einrichten kannst. | Abdeckung | Home Assistant | MQTT ausgefüllt oder Schlüssel mit vollem Recht |
| J6 | Jonas | Was würdest du als Nächstes ausprobieren? Etwa zehn Minuten. | Frei | | |
| M1 | Miriam | Finde heraus, was gerade spielt, und stell die Lautstärke auf 20 Prozent. | Abdeckung | Now playing | Lautstärke 20 |
| M2 | Miriam | Du stehst montags bis freitags um halb sieben auf, an Feiertagen nicht. Leg den Wecker an. | Abdeckung | Alarms | Wecker 06:30, Mo–Fr, nicht an Feiertagen, an |
| M3 | Miriam | Der nächste Wecker soll einmal ausfallen, danach wieder wie immer. | Abdeckung | Alarms | nächster Termin ausgesetzt, Wecker an |
| M4 | Miriam | Es laufen schon Timer. Brich einen davon ab, der andere soll weiterlaufen. | Abdeckung | timers | genau ein Timer übrig |
| M5 | Miriam | Was würdest du als Nächstes ausprobieren? Etwa zehn Minuten. | Frei | | |
