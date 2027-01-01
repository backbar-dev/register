// The app's behaviour. Alpine's CSP build cannot evaluate expressions written
// in the HTML, so every component is defined here with Alpine.data and the
// templates refer to it by name (x-data="damageReport"). Attributes may name a
// property or call a method, nothing more.
document.addEventListener("alpine:init", () => {
  // The masthead menu on narrow screens.
  Alpine.data("menu", () => ({
    open: false,
    toggle() { this.open = !this.open; },
    get expanded() { return this.open ? "true" : "false"; },
    get menuClass() { return this.open ? "is-open" : ""; },
  }));

  // Keep the original form mounted while the member checks the equipment.
  Alpine.data("damageReport", () => ({
    actionLabel: "Report damage",
    openReport(event) {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const report = this.$refs.report;
      if (!report.showModal) return;
      report.showModal();
      report.querySelector("textarea").focus({ preventScroll: true });
      report.scrollTop = 0;
      event.preventDefault();
    },
    closeReport() { this.$refs.report.close(); },
    rememberDraft() {
      const fields = this.$refs.report.querySelector("form").elements;
      this.actionLabel = fields.details.value || fields.photo?.files.length ? "Continue damage report" : "Report damage";
    },
  }));

  // Native submission and htmx both build FormData from this form. Keep the
  // original selection on screen, and reuse the same prepared bytes on retry.
  Alpine.data("registerPhoto", () => ({
    init() {
      let selected, prepared;
      const input = this.$el.querySelector('input[type="file"]');
      const remove = this.$el.querySelector("[data-remove-photo]");
      const omit = this.$el.querySelector('[name="omit_photo"]');
      const help = this.$el.querySelector("#photo-help");
      const limit = Number(input.dataset.limit);
      const canPrepare = window.createImageBitmap && window.FormDataEvent && HTMLCanvasElement.prototype.toBlob;
      const hint = canPrepare ? "Choose a JPEG or PNG." : help.textContent;
      const notice = (message, state = "") => {
        input.setCustomValidity(state ? message : "");
        help.classList.toggle("register-error", state === "error");
        help.textContent = message;
      };
      const clear = () => {
        selected = prepared = null;
        if (remove) remove.disabled = true;
        notice(hint);
      };
      const discard = () => {
        input.value = "";
        clear();
        input.dispatchEvent(new Event("input", { bubbles: true }));
      };
      clear();
      remove?.addEventListener("click", () => {
        discard();
        input.focus({ preventScroll: true });
      });
      omit?.addEventListener("change", () => {
        if (omit.checked) discard();
      });
      input.form.addEventListener("reset", clear);
      input.form.addEventListener("formdata", ({ formData }) => {
        if (prepared && input.files[0] === selected) formData.set(input.name, prepared);
      });
      input.addEventListener("change", async () => {
        const file = input.files[0];
        if (!file) return clear();
        if (remove) remove.disabled = false;
        if (omit) omit.checked = false;
        prepared = null;
        if (!canPrepare) {
          notice(hint, file.size > limit ? "error" : "");
          return;
        }
        selected = file;
        notice("Preparing the photo…", "pending");
        try {
          const copy = await preparePhoto(file, limit);
          if (selected !== file) return;
          prepared = copy;
          notice("The photo is ready.");
        } catch {
          if (selected === file) notice("The photo could not be prepared. Choose another JPEG or PNG.", "error");
        }
      });
    },
  }));

  // A dialog that asks before something that cannot be undone. A button
  // with x-on:click="ask" opens the <dialog x-ref="dialog"> inside the
  // component, and x-on:click="cancel" closes it. The confirming button is
  // an ordinary submit button in a form inside the dialog.
  Alpine.data("confirm", () => ({
    ask() { this.$refs.dialog.showModal(); },
    cancel() { this.$refs.dialog.close(); },
  }));
});

document.getElementById("print-asset")?.addEventListener("click", () => window.print());

if (document.getElementById("reservation-panel")) {
  // Never replace the list with a sign-in page or an error document.
  document.addEventListener("htmx:beforeSwap", event => {
    const { target, xhr } = event.detail;
    if (target.id === "reservation-panel" && xhr.getResponseHeader("HX-Retarget") !== "#reservation-panel") {
      event.preventDefault();
    }
  });
  // A lost reply can follow a successful write. Offer a fresh read.
  document.addEventListener("htmx:afterRequest", ({ detail }) => {
    const form = detail.elt;
    if (detail.successful || !form?.matches?.("form.reservation-action, form.reservation-cancel")) return;
    form.querySelector('[role="alert"]').hidden = false;
  });
  document.addEventListener("htmx:afterSettle", ({ target }) => {
    if (target.id === "reservation-panel" && document.activeElement === document.body) {
      document.getElementById("reservation-receipt")?.focus({ preventScroll: true });
    }
  });
}

// Leave the form and photo in place until a receipt comes back.
const damage = document.querySelector('form[hx-target="#damage-error"]');
if (damage) {
  const feedback = damage.querySelector("#damage-error");
  const details = damage.elements.details;
  // Use the browser's required-field prompt for a blank description, including
  // whitespace. This leaves the photo and the submit button in place.
  details.addEventListener("input", () => {
    details.setCustomValidity(details.value && !details.value.trim() ? "Describe the damage." : "");
  });
  let edited = false;
  function reportStatus(text, role) {
    const message = document.createElement("p");
    message.setAttribute("role", role);
    message.textContent = text;
    feedback.replaceChildren(message);
  }
  damage.addEventListener("htmx:beforeRequest", () => { edited = false; });
  damage.addEventListener("input", ({ target }) => {
    if (!["details", "photo", "omit_photo"].includes(target.name)) return;
    edited = true;
    feedback.replaceChildren();
  });
  // Closing the dialog preserves the draft. Switching to another app
  // would discard it. Do not save descriptions or photos in the browser.
  if (document.querySelector("[data-club-tabs]")) {
    const warn = event => event.preventDefault();
    const release = () => window.removeEventListener("beforeunload", warn);
    const protect = () => {
      const match = damage.elements.repeat_of;
      if ((!match || match.checked) && (details.value.trim() || damage.elements.photo?.files.length)) {
        window.addEventListener("beforeunload", warn);
      } else release();
    };
    window.addEventListener("pageshow", protect);
    window.addEventListener("submit", event => {
      if (event.target === damage && !event.defaultPrevented) release();
    });
    damage.addEventListener("htmx:beforeOnLoad", ({ detail: { xhr } }) => {
      const next = xhr.getResponseHeader("HX-Redirect");
      if ((!edited && xhr.status === 204 && next?.startsWith("/faults/")) ||
          (xhr.status === 409 && next === "/assets?visit=ended")) release();
    });
    damage.addEventListener("htmx:afterSwap", protect);
    damage.addEventListener("input", protect);
  }
  // Suppress the old receipt redirect or match prompt if the member kept typing.
  damage.addEventListener("htmx:beforeOnLoad", (event) => {
    if (!edited) return;
    const xhr = event.detail.xhr;
    if (xhr.status === 204 && xhr.getResponseHeader("HX-Redirect")?.startsWith("/faults/")) {
      event.preventDefault();
      reportStatus("The earlier report was saved. Your changes have not been sent.", "status");
    } else if (xhr.status === 422) {
      event.preventDefault();
      reportStatus("No new report was saved. Check your changes before sending.", "status");
    }
  });
  damage.addEventListener("htmx:afterRequest", ({ detail }) => {
    if (detail.elt !== damage) return;
    if (detail.xhr.status === 422 && damage.elements.repeat_of) {
      damage.elements.repeat_of.required = true;
    }
    if (detail.xhr.status && detail.xhr.status < 500) return;
    if (edited) {
      reportStatus("No reply. Check your reports before sending your changes.", "alert");
      return;
    }
    reportStatus(damage.elements.photo?.files.length
      ? "No reply. Try again with the same details and photo. We’ll check for a saved copy."
      : "No reply. Try again with the same details. We’ll check for a saved copy.", "alert");
  });
}

// Canvas encoders vary. If the browser emits a progressive JPEG, use an
// 8-bit PNG instead. The server checks the actual frame again on receipt.
async function sequentialJPEG(blob) {
  const data = new DataView(await blob.arrayBuffer());
  for (let pos = 2; pos + 3 < data.byteLength;) {
    if (data.getUint8(pos++) !== 0xff) return false;
    const marker = data.getUint8(pos++);
    if (marker === 0xc0 || marker === 0xc1) return true;
    if (marker === 0xc2 || marker === 0xda) return false;
    const length = data.getUint16(pos);
    if (length < 2) return false;
    pos += length;
  }
  return false;
}

async function preparePhoto(file, limit) {
  // Phones can report an empty or generic file type. Check the file itself
  // before handing it to the decoder, just as we do on the server.
  const header = new DataView(await file.slice(0, 8).arrayBuffer());
  if (header.byteLength < 8) throw new Error();
  const jpeg = header.getUint16(0) === 0xffd8 && header.getUint8(2) === 0xff;
  const png = header.getUint32(0) === 0x89504e47 && header.getUint32(4) === 0x0d0a1a0a;
  if (!jpeg && !png) throw new Error();
  const image = await createImageBitmap(file.slice(0, file.size, jpeg ? "image/jpeg" : "image/png"));
  try {
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d");
    const longest = Math.max(image.width, image.height);
    let format = "image/jpeg";
    // Leave room for the server's own JPEG encoding.
    const target = limit * 0.8;
    for (let edge = Math.min(longest, 1200); edge > 0;) {
      canvas.width = Math.max(1, Math.round(image.width * edge / longest));
      canvas.height = Math.max(1, Math.round(image.height * edge / longest));
      ctx.drawImage(image, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise(resolve => canvas.toBlob(resolve, format, 0.85));
      if (!blob || !blob.size) break;
      if (blob.size <= target) {
        if (blob.type === "image/png") return new File([blob], "photo.png", { type: blob.type });
        if (blob.type === "image/jpeg" && await sequentialJPEG(blob)) {
          return new File([blob], "photo.jpg", { type: blob.type });
        }
        if (format === "image/png") break;
        format = "image/png";
        continue;
      }
      edge = Math.floor(edge * Math.min(0.8, Math.sqrt(target / blob.size)));
    }
    throw new Error();
  } finally {
    image.close();
  }
}
