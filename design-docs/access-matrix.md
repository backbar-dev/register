---
title: Access matrix
summary: Which Register records each reader can reach.
---

Each copy of Equipment Log uses its own database. The following roles apply
within that copy, including its fictional equipment and history.

| Action | Route | Owner | Another person | Administrator | Not signed in | Network | Break-glass card |
|---|---|---|---|---|---|---|---|
| Search the catalogue `asset.list` | `GET /assets` | yes | yes | yes | no | no | no |
| Inspect an asset `asset.read` | `GET /assets/{id}` | yes | yes | yes | no | no | no |
| Register an asset `asset.register` | `POST /admin/assets/register` | no | no | yes | no | no | no |
| Retire an asset `asset.retire` | `POST /admin/assets/{id}/retire` | no | no | yes | no | no | no |
| View loans `loan.list` | `GET /loans` | own | own | yes | no | no | no |
| Record a loan `loan.create` | `POST /admin/loans/{id}/record` | no | no | yes | no | no | no |
| Change a loan `loan.edit` | `POST /admin/loans/{id}/change` | no | no | yes | no | no | no |
| Report damage `fault.create` | `POST /report-damage/{id}` | yes | yes | yes | no | no | no |
| Read a damage report `fault.read` | `GET /faults/{id}` | own | own | yes | no | no | no |
| Record a repair for a damage report `fault.repair` | `POST /admin/maintenance/{id}/repair/{fault}` | no | no | yes | no | no | no |
| Change an inspection record `inspection.edit` | `POST /admin/inspections/{id}` | no | no | yes | no | no | no |
| See the categories `category.list` | `GET /categories` | yes | yes | yes | no | no | no |
| Manage categories `category.edit` | `POST /admin/categories/{id}` | no | no | yes | no | no | no |
| See the locations `location.list` | `GET /locations` | yes | yes | yes | no | no | no |
| Manage locations `location.edit` | `POST /admin/locations/{id}` | no | no | yes | no | no | no |
| Record an inspection `inspection.create` | `POST /admin/maintenance/{id}/record` | no | no | yes | no | no | no |
| See an asset's maintenance history `inspection.list` | `GET /admin/maintenance/{id}` | no | no | yes | no | no | no |
| See overdue returns `loan.overdue` | `GET /admin/loans/overdue` | no | no | yes | no | no | no |
| Print an asset's label `asset.label` | `GET /admin/assets/{id}/label` | no | no | yes | no | no | no |
| See repair updates on equipment `fault.repairs` | `GET /assets/{id}` | own | own | yes | no | no | no |
| List upcoming and overdue loans `admin.loans` | `GET /admin` | no | no | yes | no | no | no |
| List outstanding damage `admin.damage` | `GET /admin` | no | no | yes | no | no | no |
| List damage reports `fault.list` | `GET /faults` | own | own | yes | no | no | no |
| Read the catalogue photograph `asset.photo` | `GET /assets/{id}/photo` | yes | yes | yes | no | no | no |
| Read the printable QR image `asset.qr` | `GET /admin/assets/{id}/qr` | no | no | yes | no | no | no |
| Read one loan `loan.read` | `GET /loans/{id}` | own | own | yes | no | no | no |
| Read a damage report photo `fault.photo` | `GET /faults/{id}/photo` | own | own | yes | no | no | no |
| Add a category `category.create` | `POST /admin/categories` | no | no | yes | no | no | no |
| Add a location `location.create` | `POST /admin/locations` | no | no | yes | no | no | no |
| Show the equipment registration form `asset.register-form` | `GET /admin/assets/register` | no | no | yes | no | no | no |
| Show the loan form `loan.create-form` | `GET /admin/loans/{id}/record` | no | no | yes | no | no | no |
| Show the damage report form `fault.create-form` | `GET /report-damage/{id}` | yes | yes | yes | no | no | no |
| Show the category management page `category.manage` | `GET /admin/categories` | no | no | yes | no | no | no |
| Show the location management page `location.manage` | `GET /admin/locations` | no | no | yes | no | no | no |
| Show the maintenance recording form `inspection.create-form` | `GET /admin/maintenance/{id}/record` | no | no | yes | no | no | no |
| Show the inspection edit form `inspection.edit-form` | `GET /admin/inspections/{id}` | no | no | yes | no | no | no |
| Review my reservations `reservation.list` | `GET /reservations` | own | own | own | no | no | no |
| Reserve a dinghy session `reservation.create` | `POST /reservations` | yes | yes | yes | no | no | no |
| Cancel my reservation `reservation.cancel` | `POST /reservations/{id}/cancel` | own | own | own | no | no | no |

An unrelated signed-in user has no application role and is refused at the gateway.
