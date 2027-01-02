---
title: Privacy
summary: What Register stores and who can see it.
---

Register stores signed-in addresses of borrowers, loan recorders and damage
reporters, equipment details, loan times, work histories and optional photos.
The application displays the account name and role that the gateway verified.
Equipment availability presents the coarse state only.

Members can view their own loans and fault reports, including when the
club recorded a repair. Other members see no report or repair link on the
equipment page. Only administrators can read the maintenance notes.
The South Bay demonstration’s public Club mail shows the fictional
account, original equipment label, report reference and repair notice time.
It excludes findings, photos, addresses and maintenance record identifiers.

The workspace
administrator can view those reports, loans and maintenance history.
Equipment and equipment photos are visible to members in the same workspace.
Fault photos use the report's owner or administrator rule. The public home
and privacy pages contain no workspace records.

The demonstration server stores the catalogue, records and photos in
one SQLite file per installation. The platform owns backup and retention
settings. A retained backup may include earlier records. Please use
fictional information in the demonstration.

People can contact the app's published contact address to request
correction or deletion.

When removing a repaired report by hand, delete its link in
`fault_repairs` first. Then delete the linked maintenance row in
`inspections` if requested. Delete the report in `faults` last.
