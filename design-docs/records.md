---
title: Records
summary: Who can read and who can change each kind of record the app keeps.
---

This page is generated from the app's declaration (`backbar.yaml`) and its code. Do not edit it by hand.

| Records | Who can read them | Who can change them | Who can add them |
|---|---|---|---|
| Seed equipment (`baseline_assets`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Seed categories (`baseline_categories`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Seed locations (`baseline_locations`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Seed inspections (`baseline_inspections`) | Everyone who holds the Administrator role | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Equipment (`assets`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Categories (`categories`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Locations (`locations`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Loans (`loans`) | The person who added the record, and everyone who holds the Administrator role | Everyone who holds the Administrator role | Administrators, on behalf of the person they name |
| Equipment on loan (`availability`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Equipment condition (`equipment_condition`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Dinghy reservations (`reservations`) | Only the person who added the record | Only the person who added the record | Everyone who holds the user role |
| Taken dinghy sessions (`reserved_sessions`) | Everyone who can open the page | Everyone who holds the Administrator role | Everyone who holds the Administrator role |
| Damage reports (`faults`) | The person who added the record, and everyone who holds the Administrator role | Everyone who holds the Administrator role | Everyone who holds the user role |
| Damage report repairs (`fault_repairs`) | Everyone who can read its damage report | Everyone who can change its damage report | Everyone who can change its damage report |
| Inspections and maintenance (`inspections`) | Everyone who holds the Administrator role | Everyone who holds the Administrator role | Everyone who holds the Administrator role |

Each loan records who added it (`recorded_by`) as well as whom it belongs to.

A break-glass card and a device on the organisation's network name nobody, so they never reach records kept for one person.

## Records open to everyone who can open the page

| Records | Reason |
|---|---|
| Seed equipment | Immutable fictional equipment in this copy. No route writes this table. |
| Seed categories | Immutable fictional categories in this copy. No route writes this table. |
| Seed locations | Immutable fictional locations in this copy. No route writes this table. |
| Equipment | Catalogue and availability are shared with signed-in members of the same workspace. |
| Categories | Categories are shown with equipment in the workspace catalogue. |
| Locations | Locations are shown with equipment in the workspace catalogue. |
| Equipment on loan | Lists equipment on loan within this copy, without dates or member details. |
| Equipment condition | Members need to know the equipment's condition. Inspection and maintenance notes stay private to administrators. |
| Taken dinghy sessions | This read-only view shows members which boat, day and session are taken. No account or reservation identifiers. |

## Reading across everyone's records

The app's code reads every person's records in these places, for the reasons given.

| Records | Reason |
|---|---|
| Seed equipment | South Bay demo mail uses only the immutable original equipment names and codes. |
| Damage report repairs | South Bay demo mail shows when the club recorded a repair for a fictional account’s damage report. No maintenance ID or findings. |
| Damage reports | Public South Bay demo mail lists damage report references for the two fictional accounts without details or photos. |
| Loans | Public South Bay demo mail lists loan and return references for the two fictional accounts without names or notes. |
