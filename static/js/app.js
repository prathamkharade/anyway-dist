// App JavaScript. Rules (strict CSP, see docs/ui.md):
//  - No inline <script> or onclick in templates: put behaviour here.
//  - Alpine runs its CSP build: keep expressions in markup simple
//    (property reads, method names) and put logic in Alpine.data() below.
//  - htmx 4 event names use colons: htmx:after:request, htmx:config:request …

document.addEventListener("alpine:init", () => {
  // Mobile navigation. The menu uses the native `hidden` attribute (x-bind:hidden="closed"),
  // not x-show: x-show writes inline styles, which htmx copies while settling swaps and the CSP blocks.
  Alpine.data("navbar", () => ({
    open: false,
    get closed() { return !this.open; },
    toggle() { this.open = !this.open; },
    close() { this.open = false; },
  }));

  // Light/dark switch (initial value set by theme.js)
  Alpine.data("theme", () => ({
    toggle() {
      const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
      document.documentElement.dataset.theme = next;
      try { localStorage.setItem("theme", next); } catch (e) {}
    },
  }));

  // Toasts: the server sends HX-Trigger {"toast": {kind, msg}} (httpx.Toast)
  Alpine.data("toasts", () => ({
    items: [],
    seq: 0,
    add(event) {
      const d = (event && event.detail) || {};
      if (!d.msg) return;
      const id = ++this.seq;
      this.items.push({ id: id, msg: String(d.msg), cls: "alert-" + (d.kind || "info") });
      setTimeout(() => { this.items = this.items.filter((t) => t.id !== id); }, d.kind === "error" ? 8000 : 4000);
    },
  }));

  // Native <dialog> wrapper: x-data="dialog" + components.Dialog
  Alpine.data("dialog", () => ({
    show() { this.$refs.dialog.showModal(); },
    hide() { this.$refs.dialog.close(); },
  }));

  // Instant filter for tiles/rows carrying data-name (categories, brands, admin lists).
  Alpine.data("filterList", () => ({
    hasMatches: true,
    filter(event) {
      const q = String(event.target.value || "").trim().toLowerCase();
      let n = 0;
      this.$root.querySelectorAll("[data-name]").forEach((el) => {
        const ok = !q || el.dataset.name.indexOf(q) !== -1;
        el.hidden = !ok;
        if (ok) n++;
      });
      this.hasMatches = n > 0;
    },
  }));

  // Searchable <select>: hides options that do not match the typed text.
  Alpine.data("pick", () => ({
    filter(event) {
      const q = String(event.target.value || "").trim().toLowerCase();
      const sel = this.$refs.select;
      let first = null;
      Array.from(sel.options).forEach((o) => {
        if (!o.value) return;
        const ok = !q || o.text.toLowerCase().indexOf(q) !== -1;
        o.hidden = !ok;
        if (ok && !first) first = o;
      });
      if (q && first && (sel.selectedIndex < 1 || sel.options[sel.selectedIndex].hidden)) sel.value = first.value;
    },
  }));

  // Category → subcategory: only subcategories of the chosen category can be picked.
  Alpine.data("catSub", () => ({
    cat: "",
    get noCat() { return !this.cat; },
    init() {
      if (!this.$refs.cat) return;
      this.cat = this.$refs.cat.value;
      this.apply(false);
    },
    sync() {
      this.cat = this.$refs.cat.value;
      this.apply(true);
    },
    apply(reset) {
      const sub = this.$refs.sub;
      if (!sub) return;
      Array.from(sub.options).forEach((o) => {
        if (!o.value) return;
        o.hidden = !!this.cat && o.dataset.cat !== this.cat;
        o.disabled = o.hidden;
      });
      const cur = sub.options[sub.selectedIndex];
      if (reset && cur && cur.value && cur.hidden) sub.value = "";
    },
  }));

  // Product photo gallery: thumbnails switch the big photo.
  Alpine.data("gallery", () => ({
    show(event) {
      const i = event.currentTarget.dataset.i;
      this.$root.querySelectorAll("[data-slide]").forEach((el) => { el.hidden = el.dataset.slide !== i; });
      this.$root.querySelectorAll("[data-i]").forEach((b) => { b.setAttribute("aria-pressed", String(b.dataset.i === i)); });
    },
  }));

  // Quantity stepper shared by "Add to cart" and "Order now".
  Alpine.data("qty", () => ({
    val() { const n = parseInt(this.$refs.input.value, 10); return isNaN(n) ? 1 : Math.min(999, Math.max(1, n)); },
    inc() { this.$refs.input.value = Math.min(999, this.val() + 1); },
    dec() { this.$refs.input.value = Math.max(1, this.val() - 1); },
    copy(event) { event.target.querySelectorAll("[data-qty]").forEach((el) => { el.value = this.val(); }); },
  }));

  Alpine.data("printer", () => ({ print() { window.print(); } }));

  // Upload form: clear the file input after a successful upload
  Alpine.data("uploader", () => ({
    reset(event) {
      const ctx = event && event.detail && event.detail.ctx;
      if (!ctx || !ctx.response || ctx.response.status < 300) this.$root.reset();
    },
  }));
});

// Network errors and timeouts (no response from server) -> toast
document.addEventListener("htmx:error", () => {
  window.dispatchEvent(new CustomEvent("toast", { detail: { kind: "error", msg: "Network problem. Check your connection and try again." } }));
});

// Move focus to new content after boosted navigation (screen readers, keyboard users)
document.addEventListener("htmx:after:swap", (e) => {
  const ctx = e.detail && e.detail.ctx;
  if (ctx && ctx.target === document.body) {
    const main = document.getElementById("main");
    if (main) main.focus({ preventScroll: true });
  }
});
