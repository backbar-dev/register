"""Check Register pages for CSP violations and exercise the member journey.

The check uses the local dev sign-in stand-in and opens pages at desktop
and phone widths. The phone journey searches the seeded catalogue and
saves one fictional damage report with a photo. Run it with a disposable
database.

    DEV_DB="$(mktemp -d)/register.db" make run
    python3 e2e/browser_check.py http://127.0.0.1:8080

Needs: pip install playwright && playwright install chromium
"""

import sys
from base64 import b64decode

from playwright.sync_api import Error as PlaywrightError
from playwright.sync_api import TimeoutError as PlaywrightTimeout
from playwright.sync_api import sync_playwright

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8080").rstrip("/")
MEMBER = "staff@example.org|user"
ADMIN = "staff@example.org|user,admin"
ASSET_CODE = "SBSC-DGY-001"
ASSET_PATH = f"/assets/{ASSET_CODE}"
REPORT_PATH = f"/report-damage/{ASSET_CODE}"
PHOTO_LIMIT = 48 * 1024
PHOTO_MAX_DIMENSION = 1200

PAGES = [
    ("/", None),
    ("/privacy", None),
    ("/assets", MEMBER),
    (ASSET_PATH, MEMBER),
    ("/categories", MEMBER),
    ("/locations", MEMBER),
    ("/loans", MEMBER),
    ("/faults", MEMBER),
    (REPORT_PATH, MEMBER),
    ("/admin", ADMIN),
    ("/admin/assets/register", ADMIN),
    (f"/admin/assets/{ASSET_CODE}/label", ADMIN),
    ("/admin/categories", ADMIN),
    ("/admin/locations", ADMIN),
    ("/admin/loans/overdue", ADMIN),
    (f"/admin/loans/{ASSET_CODE}/record", ADMIN),
    (f"/admin/maintenance/{ASSET_CODE}", ADMIN),
    (f"/admin/maintenance/{ASSET_CODE}/record", ADMIN),
    ("/elements", None),
]
# Pages that must refuse, and show the app's error page while doing so.
REFUSED = {
    ("/admin", MEMBER): 403,
    (ASSET_PATH, None): 401,
}
PAGES += list(REFUSED)
WIDTHS = [1280, 390]


def sign_in(page, identity):
    email, roles = identity.split("|")
    page.goto(BASE + "/dev/identity")
    page.fill("input[name=email]", email)
    page.fill("input[name=roles]", roles)
    page.click("form button")
    page.wait_for_url(BASE + "/")


def watch_page(page, seen):
    page.on("console", lambda m: seen.append(f"console {m.type}: {m.text}") if m.type in ("error", "warning") else None)
    page.on("pageerror", lambda e: seen.append(f"page error: {e}"))
    page.on("requestfailed", lambda r: seen.append(f"request failed: {r.url} ({r.failure})"))


# Habits docs/DESIGN.md asks pages to avoid. Each is reported as a warning
# and never fails the check: the author may have a reason for the page.
DESIGN_JS = """(width) => {
  const out = [];
  const shown = el => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
  for (const a of document.querySelectorAll('.menu a')) {
    if (!shown(a)) continue;
    const s = getComputedStyle(a), lh = parseFloat(s.lineHeight) || parseFloat(s.fontSize) * 1.3;
    if (a.getBoundingClientRect().height - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom) - parseFloat(s.borderBottomWidth) > lh * 1.5)
      out.push('the menu link "' + a.textContent.trim() + '" breaks across two lines');
  }
  const badges = [...document.querySelectorAll('main .badge')].filter(shown).length;
  if (badges > 12) out.push(badges + ' badges on one page; a column of states reads better as .status');
  const h1 = document.querySelectorAll('main h1').length;
  if (h1 !== 1) out.push(h1 + ' h1 headings; a page has exactly one');
  for (const t of document.querySelectorAll('main table'))
    if (!t.closest('.table-wrap')) out.push('a table outside .table-wrap, which cannot scroll on a phone');
  if (width >= 1024) {
    let widest = 0;
    for (const p of document.querySelectorAll('main p, main li, main dd')) {
      const text = p.textContent.trim();
      if (text.length < 160 || !shown(p)) continue;
      const lh = parseFloat(getComputedStyle(p).lineHeight) || 26;
      const lines = Math.max(1, Math.round(p.getBoundingClientRect().height / lh));
      if (lines > 1) widest = Math.max(widest, Math.round(text.length / lines));
    }
    if (widest > 85) out.push('a paragraph about ' + widest + ' characters wide; keep lines within the measure');
  }
  return out;
}"""


def main():
    problems = []
    warnings = []
    with sync_playwright() as p:
        browser = p.chromium.launch()
        for width in WIDTHS:
            for path, identity in PAGES:
                ctx = browser.new_context(viewport={"width": width, "height": 900})
                page = ctx.new_page()
                if identity:
                    sign_in(page, identity)
                seen = []
                watch_page(page, seen)
                resp = page.goto(BASE + path)
                # The loan form replaces its fallback link with the latest damage report.
                page.locator('#loan-reports a[href^="/faults?equipment="]').wait_for(state="detached")
                page.evaluate("document.fonts.ready")
                want = REFUSED.get((path, identity), 200)
                if resp is None or resp.status != want:
                    seen.append(f"status {resp.status if resp else 'none'}")
                overflow = page.evaluate("document.documentElement.scrollWidth > window.innerWidth")
                if overflow:
                    seen.append("the page scrolls sideways")
                if want != 200:
                    # The browser logs the page's own refusal; that is the point.
                    seen = [s for s in seen if f"status of {want}" not in s]
                    if not page.locator("main h1").count():
                        seen.append("the refusal is not the app's error page")
                problems += [f"{path} at {width}px: {s}" for s in seen]
                if want == 200:
                    warnings += [f"{path} at {width}px: {w}" for w in page.evaluate(DESIGN_JS, width)]
                ctx.close()

        problems += check_wide_table(browser)
        problems += check_member_journey(browser)
        browser.close()

    for line in warnings:
        print("WARN", line)
    for line in problems:
        print("FAIL", line)
    if problems:
        sys.exit(1)
    print(f"ok: {len(PAGES) * len(WIDTHS)} page views and the member damage report journey")


def check_wide_table(browser):
    """A table wider than a phone scrolls inside its .table-wrap, and never
    makes the page scroll sideways, even with a visually hidden label in a
    header cell. Such a label is positioned absolutely, and without a
    positioned wrapper it escapes the wrapper's scrolling and widens the
    page (clean-room round 4)."""
    ctx = browser.new_context(viewport={"width": 390, "height": 900})
    page = ctx.new_page()
    page.goto(BASE + "/elements")
    page.evaluate("document.fonts.ready")
    widened = page.evaluate(
        """() => {
            const table = document.querySelector('.table-wrap table');
            if (!table) return false;
            table.style.minWidth = '60rem';
            const label = document.createElement('span');
            label.className = 'visually-hidden';
            label.textContent = 'Actions';
            const th = document.createElement('th');
            th.scope = 'col';
            th.appendChild(label);
            table.querySelector('thead tr').appendChild(th);
            return true;
        }"""
    )
    problems = []
    if not widened:
        problems.append("/elements has no table inside .table-wrap to check")
    elif page.evaluate("document.documentElement.scrollWidth > window.innerWidth"):
        problems.append("/elements at 390px: a wide table with a visually hidden header label makes the page scroll sideways")
    ctx.close()
    return problems


def make_phone_photo(page):
    """Build a landscape JPEG bigger than the upload limit."""
    encoded = page.evaluate(
        """() => {
            const canvas = document.createElement('canvas');
            canvas.width = 2400;
            canvas.height = 1800;
            const ctx = canvas.getContext('2d');
            // Stripes keep the source large enough to require resizing.
            ctx.fillStyle = 'white';
            for (let x = 0; x < canvas.width; x += 7) ctx.fillRect(x, 0, 3, canvas.height);
            return canvas.toDataURL('image/jpeg', 1).split(',')[1];
        }"""
    )
    photo_bytes = b64decode(encoded)
    if len(photo_bytes) <= PHOTO_LIMIT:
        raise AssertionError("the generated photo must exceed the upload limit")
    # Some phones expose a camera file with no useful MIME type.
    return {"name": "phone-photo.jpg", "mimeType": "application/octet-stream", "buffer": photo_bytes}


def check_member_journey(browser):
    """Find seeded equipment and submit a report from its detail page."""
    problems = []
    ctx = browser.new_context(viewport={"width": 390, "height": 900})
    try:
        page = ctx.new_page()
        sign_in(page, MEMBER)
        watch_page(page, problems)

        page.goto(BASE + "/assets")
        search = page.get_by_role("search")
        search.get_by_label("Search equipment").fill(ASSET_CODE)
        search.get_by_role("button", name="Search", exact=True).click()
        results = page.get_by_role("region", name="Equipment search results")
        asset_name = "Single-handed training dinghy 1"
        item = results.get_by_role("link", name=asset_name, exact=True)
        item.wait_for()
        if results.locator("tbody tr").count() != 1:
            problems.append(f"searching for {ASSET_CODE} should return one item")
        if results.evaluate("el => el.scrollWidth > el.clientWidth"):
            problems.append("equipment search results scroll sideways")

        item.click()
        page.wait_for_url(f"{BASE}{ASSET_PATH}*")
        page.get_by_role("link", name="Report damage", exact=True).click()
        dialog = page.get_by_role("dialog", name="Report damage")
        details = dialog.get_by_label("What is damaged")
        draft = "Browser check: a small crack near the tiller fitting."
        details.fill(draft)
        photo = dialog.get_by_label("Photo (optional)", exact=True)
        photo.set_input_files({"name": "broken.jpg", "mimeType": "image/jpeg", "buffer": b"broken"})
        dialog.locator("#photo-help.register-error").wait_for()
        dialog.get_by_role("button", name="Remove photo").click()
        if details.input_value() != draft or not photo.evaluate(
            """input => input.files.length === 0 && input.form.checkValidity()
                && !new FormData(input.form).get('photo')?.size"""
        ):
            problems.append("removing a bad photo should leave the draft ready to send without it")
        photo.set_input_files(make_phone_photo(page))
        page.keyboard.press("Escape")
        dialog.wait_for(state="hidden")
        page.get_by_role("link", name="Continue damage report", exact=True).click()
        if details.input_value() != draft:
            problems.append("reopening the damage report lost the draft")
        elif not photo.evaluate("input => input.files.length === 1 && input.files[0].size > 0"):
            problems.append("reopening the damage report lost the selected photo")
        else:
            page.wait_for_function(
                """({input, limit}) => {
                    const file = new FormData(input.form).get('photo');
                    return file instanceof File && file.size > 0
                        && file.size <= limit && input.checkValidity();
                }""",
                arg={"input": photo.element_handle(), "limit": PHOTO_LIMIT},
            )
            dialog.get_by_role("button", name="Send the damage report").click()
            page.wait_for_url(f"{BASE}/faults/*")
            page.get_by_role("heading", name="Damage report", level=1, exact=True).wait_for()
            page.get_by_text(ASSET_CODE, exact=True).wait_for()
            page.get_by_text(draft, exact=True).wait_for()
            receipt_photo = page.get_by_role(
                "img", name=f"Photo submitted with the damage report for {asset_name}", exact=True
            )
            width, height = receipt_photo.evaluate(
                """async img => {
                    await img.decode();
                    return [img.naturalWidth, img.naturalHeight];
                }"""
            )
            if not (0 < height < width <= PHOTO_MAX_DIMENSION and abs(width * 3 - height * 4) <= 4):
                problems.append(
                    f"expected a landscape receipt photo up to {PHOTO_MAX_DIMENSION}px per side, got {width}×{height}"
                )
    finally:
        ctx.close()
    return [f"Member journey: {problem}" for problem in problems]


if __name__ == "__main__":
    try:
        main()
    except PlaywrightTimeout as e:
        first = str(e).splitlines()[0]
        sys.exit(f"FAIL the browser waited too long: {first}\n"
                 f"Check that the app is running at {BASE} (make run), and that every page in PAGES "
                 "and every element the checks wait for still exists.")
    except PlaywrightError as e:
        first = str(e).splitlines()[0]
        sys.exit(f"FAIL the browser could not finish: {first}\nCheck that the app is running at {BASE} (make run).")
