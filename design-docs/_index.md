---
title: Equipment Log
summary: Find the club's equipment and keep its condition, loans and maintenance history.
status: in development
contact: App owner
decided-by: App owner
weight: 50
---

Equipment Log is the South Bay Sailing Club equipment catalogue. Members see
equipment and availability in their workspace, report damage and see the
signed-in account’s loans and reports. Visitors using the same demonstration
account share those records. Administrators register or retire equipment, manage
categories and locations, record and close loans, keep maintenance history
and print labels. The QR code on each label opens the signed-in catalogue.

While equipment is on loan, the administrator sees a link to workspace
loans in place of the retirement form. Recording the return makes the
form available again. The store also checks for a loan on submission.

Administrators can open Overdue returns from a loan’s details, including
after they record a return. The list shows the loans still overdue.
Workspace loans keeps each loan for the same item as a separate entry.

## Decisions

These settings apply to the shared demonstration.

1. The home and privacy pages are public. The catalogue needs the signed-in user role. Administration needs the app Administrator role.
2. The network alone opens no gated page, as specified by the demonstration's access matrix.
3. Interlock supplies the roles. The member account holds the user role. The administrator account needs both the user and Administrator roles to manage equipment and view the catalogue.
4. Members see the workspace catalogue and the signed-in account’s loans and reports. Only the booking account can list and cancel its dinghy reservations. Members see the taken sessions without the account or reservation identifier. Visitors using the same demonstration account share access. Administrators see workspace loans and reports and keep its maintenance history. The shared seed catalogue and history are immutable.
5. The personal data class applies because loans and damage reports keep a borrower's or reporter's address and can contain an equipment description. Outside the demonstration, reports can also include a photo. The equipment-only scope and instructions exclude information about health or injuries.
6. The public demo keeps records on the demonstration server. Uploads are disabled. The app sends no email or events. A visitor can choose a time from the list or the record. A boat may be in good condition with every session taken. The list and record then offer a review of times. A visitor can clear a search without losing the gear checklist. The link to Bookings carries the seeded dinghy code and can include the taken sessions shown to members. Register checks the code, date and session on return and on confirmation. Only a matching reservation on the current account can put the cancellation form beside the confirmation. Neither app connects to the other server.
7. Break-glass cards open no gated page. Equipment labels use the normal signed-in route.
8. Only an administrator can record the repair from an open damage report. This adds one maintenance record and links it to that report in the same transaction. A separate inspection never closes a report. A reporter can see when the club recorded the repair. Findings stay with administrators. Recording the repair does not guarantee availability or cancel any reservation.

On a phone the envelope counts upcoming club reservations. Club mail
leads with the selected receipt, or the newest active reservation across
all three apps. Register supplies the order. The date on each notice is
the sailing time. The reader keeps no reservation order in tab storage.

The demo returns from a role switch to the equipment, damage report,
loan or sailing being read. Switching out of maintenance returns to the
equipment. Register rechecks a selected sailing under the new account.
After cancellation the switch opens that account’s reservation list.
The browser keeps a key for at most five minutes in the same visit. The
server checks the new reader before redirecting to a report or loan.
A missing or inaccessible record leaves the reader on the list.

Administration shows up to five items in each queue. The oldest open damage
reports come first. Loans awaiting return appear in due order, split between
overdue and due in the next seven days. Each row opens the report or loan.

## Storage

Each installation has one SQLite file. It contains the versioned fictional
catalogue and past inspections alongside local assets, loans, availability,
reports, photos, maintenance records and the links between repairs and reports. The app keeps local changes to
seed items separate from the fixed catalogue rows.

A partial unique index allows one open loan for an asset in the workspace.
A database trigger updates availability in the same transaction. The public
projection for signed-in members contains just asset IDs. It carries no
borrower, due time or loan details.

A checkout form includes the number of loans for that item when the
operator opened or reviewed the form. Recording a loan checks that count
inside the write transaction. Returning the item keeps the loan in the
history. A new checkout can have exactly the same details.

A photo belongs to its equipment or report record. Where supported, the
browser prepares a smaller copy on the device and reuses it for retries.
The server accepts sequential JPEG or PNG up to 8 bits per channel, at
most 48 KiB and 1,200 pixels per side. It saves only re-encoded JPEG
pixels, without the original file name or metadata. Reads follow the
parent record's permissions.

See the [access matrix](access-matrix.md) and the [connections](connections.md).
