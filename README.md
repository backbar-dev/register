# Equipment Log

Equipment Log helps South Bay Sailing Club members find equipment and lets administrators keep loans, inspections and maintenance history.

The app was started from
[Gas](https://github.com/backbar-dev/gas) and runs on
Backbar behind its sign-in service. The shared parts come
from [Circuit](https://github.com/backbar-dev/circuit), which Renovate
keeps up to date.

Register uses one fictional catalogue per installation. The
shared demo at `https://register.demo.backbar.run` requires
`WORD_FILTER=on` and a server-managed reset. The reset runs the Register
image with `-demo-data`, the exact demonstration `PUBLIC_URL`, and an
absolute `SQLITE_PATH` in an empty staging directory. The command prepares
and checks the database with the 76 fictional assets and a fresh generation
value. At the demo address the first start prepares the same data if the
database is missing. The command refuses to replace a database. Interrupted
preparations at `app.db.demo-new` are replaced on the next attempt.

In the shared demo, choose a session beside a dinghy or open its name
to inspect it first. Both links to Bookings carry the seeded boat code
and can mark taken times. The return link carries only the code, local
date and session. Register checks the next 14 calendar days in Melbourne
and reserves the slot in its own database. An open loan, retirement or an
unsafe condition prevents a reservation. A reservation prevents checkout
and retirement until cancellation or the end of the session.

Members can see taken times. Only the booking account can list or cancel
its reservations. Everyone using the shared account has those permissions.
Cancellation deletes the row. Past sessions leave the list at closing time
and the next 12-hour demo reset removes every row. Ordinary installations
do not offer reservations.

The demo address also sets `Site.DisablePhotoUploads`. Members can still
view the catalogue photos and report damage, and administrators can add
equipment. Both forms refuse attachments before saving. Ordinary
installations accept photos as before.
Drain the old app before switching datasets. Keep the generation
value across restarts of the same dataset. Open the equipment again after a
reset to report damage. Local checks use disposable data. Keep existing
clubs and historical files separate.

## Working on the app

Use the Go toolchain named in `go.mod` and `make`. For a disconnected
build, install that toolchain and cache the Go modules first. A complete
source archive supports `make build` and `make run`. Use a Git checkout
for `make ci` and `make check-generated` so the generated files can be
compared with the tracked files. Docker is needed to build an image and
run the Docker checks in `make ci`.

- Run the app with `make run` and open `http://127.0.0.1:8080/`. To change
  the home page description, edit `internal/web/templates/home.html`.
  The app embeds its templates, so press `Ctrl+C` in the terminal, run
  `make run` again and refresh the page. By default the preview keeps its
  data in `./data/dev.db`. For disposable data, use the command under
  [Browser checks](#browser-checks).
- Open `http://127.0.0.1:8080/dev/identity` and choose who you are signed in as.
  Enter the roles that person holds in the app, separated by commas, such as
  `user` or `user,admin`. This stand-in for the sign-in service exists only
  in the local build.
- If you work with an AI assistant such as Claude Code, ask it to read
  `AGENTS.md` first; the rules there are the ones CI enforces.
  `docs/RECIPES.md` has worked examples of the usual changes, and
  `docs/SECURITY.md` sets out what keeps the app safe.
- Check proposed changes against the [equipment records](backbar.yaml)
  and [access matrix](design-docs/access-matrix.md). See the
  [procedure for changing stored data](docs/RECIPES.md#changing-the-data-an-app-stores).

- If you change the `TIME_ZONE` default in `backbar.yaml` after setup,
  `make generate` leaves both example files unchanged. To change the
  default for `make run`, edit `deploy/apps/register/.env.example`.
  Set the same zone in `deploy/standalone/app.env.example`. If you already
  copied it to `app.env`, update that local file too.
- Before pushing from a Git checkout, run `make generate`, then review and
  commit the output. Run `make ci` to check the change and see any skipped
  steps.

## Browser checks

The browser check submits a fictional equipment damage report. In one
terminal, start the preview with a disposable database. The snapshot
uses the same filename under `snapshot/` next to the database.

```sh
(
  trial_dir="$(mktemp -d)" || exit 1
  trap 'rm -rf -- "$trial_dir"' EXIT
  DEV_DB="$trial_dir/register.db" make run PORT=18081
)
```

In a second terminal, install Playwright in your Python environment and
install Chromium, then run the browser check.

```sh
python3 -m pip install playwright
python3 -m playwright install chromium
python3 e2e/browser_check.py http://127.0.0.1:18081
```

Stop the preview with Ctrl+C when finished. The temporary directory holds
the database and its snapshot and is removed when the command exits.

## Keeping the app up to date

Updating Circuit in `go.mod` changes the library the app uses. To run the
GitHub checks from the same release, set the Circuit `uses:` lines in
`.github/workflows/ci.yml` and `.github/workflows/mutation.yml` to that
release’s full commit SHA.

Renovate proposes updates and can merge patch releases of Circuit’s Go
module once CI passes.
Review and merge minor and major releases and changes to either workflow.
If CI reports a generated file has changed, run `make generate` on the
update branch, commit the changes and push them.

For a repository under your own account, install the [Renovate GitHub
app](https://github.com/apps/renovate). For a repository in the server
organisation, ask the platform owner to add it to the update bot.

## Commands

| Command | Does |
|---|---|
| `make run` | Runs the app locally with the dev sign-in stand-in |
| `make build` | Builds the server binary at `bin/register` |
| `make test` | Vets and tests the code, with `go test -tags kittest ./...` |
| `make lint` | Runs formatting, staticcheck, govulncheck and the platform's checks |
| `make ci` | Runs the local CI checks in a Git checkout and reports skipped steps. Docker-dependent checks run when Docker is running |
| `make generate` | Rebuilds the stylesheet, Caddy snippet, connections and records pages, app declaration, data definition and image labels |
| `make check-generated` | Regenerates files in a Git checkout and fails when the tracked output differs |
| `make pack` | Copies the brand pack that `brand/brand.yaml` names into `brand/pack/`; run `make generate` after it |
| `make image` | Builds the container image |
| `make standalone` | Runs the app behind Caddy and Authelia without the platform, and checks who can reach it (`docs/STANDALONE.md`) |

## Deploying

If you started with `--offline`, keep the trial on your computer. Set up
a fresh copy of [Gas](https://github.com/backbar-dev/gas) without `--offline`
using your repository and approver. Commit its setup and record `BASE`
again in that repository. Review the changes since the trial’s
setup commit and bring across the features, tests and design decisions you
want to keep. Use the new module path in imports and review any changes to
`backbar.yaml` with the app owner. Keep the new copy’s repository settings,
approver and deployment files. Leave trial data behind. Run `make generate`
and `make ci`, then repeat the task you tried locally.

When checks pass on `main`, CI publishes the image. Follow
`docs/DEPLOYING.md` to give the platform owner the
reviewed declaration and the image digest.

## Portability

The app does not need the platform to run. `deploy/standalone/` runs it on
any Linux host with Docker, behind Caddy and Authelia. The app generates
the standalone routes. On Backbar, Machine generates the routes for each
copy from the app's declaration and the server owner's decisions.

`docs/STANDALONE.md` sets out the steps, what the platform no longer does
for you, where the trust boundary lies, and how to bring the data across.
`make standalone` checks the profile on your computer with Docker.
`make ci` includes this check when Docker is running.
