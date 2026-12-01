// ON Journal's script: the composer's enhancements and the error notices.
// Every behaviour is its own function and a no-op when its markup is absent.
(function () {
	"use strict";

	var FS_KEY = "journal:fullscreen";

	function $(sel, root) { return (root || document).querySelector(sel); }

	function store(fn) {
		try { return fn(); } catch (e) { return null; }
	}

	// ---- auto-grow ----------------------------------------------------------
	function autoGrow() {
		var ta = $("#journal-body");
		if (!ta) return;
		function grow() {
			ta.style.height = "auto";
			ta.style.height = ta.scrollHeight + "px";
		}
		ta.addEventListener("input", grow);
		grow();
	}

	// ---- formatting bar -----------------------------------------------------
	function wrap(ta, mark) {
		var a = ta.selectionStart, b = ta.selectionEnd, v = ta.value;
		var sel = v.slice(a, b);
		ta.value = v.slice(0, a) + mark + sel + mark + v.slice(b);
		ta.setSelectionRange(a + mark.length, b + mark.length);
	}

	function prefixLines(ta, how) {
		var v = ta.value, a = ta.selectionStart, b = ta.selectionEnd;
		var start = v.lastIndexOf("\n", a - 1) + 1;
		if (b > a && v.charAt(b - 1) === "\n") b--;
		var end = v.indexOf("\n", b);
		if (end === -1) end = v.length;
		var lines = v.slice(start, end).split("\n");
		for (var i = 0; i < lines.length; i++) {
			lines[i] = (typeof how === "function" ? how(i) : how) + lines[i];
		}
		var out = lines.join("\n");
		ta.value = v.slice(0, start) + out + v.slice(end);
		ta.setSelectionRange(start, start + out.length);
	}

	function link(ta) {
		var a = ta.selectionStart, b = ta.selectionEnd, v = ta.value;
		var text = v.slice(a, b) || "text";
		var ins = "[" + text + "](https://)";
		ta.value = v.slice(0, a) + ins + v.slice(b);
		var s = a + text.length + 3;
		ta.setSelectionRange(s, s + 8);
	}

	function applyMarkdown(ta, kind) {
		if (kind === "bold") wrap(ta, "**");
		else if (kind === "italic") wrap(ta, "*");
		else if (kind === "heading") prefixLines(ta, "## ");
		else if (kind === "quote") prefixLines(ta, "> ");
		else if (kind === "list") prefixLines(ta, "- ");
		else if (kind === "olist") prefixLines(ta, function (i) { return (i + 1) + ". "; });
		else if (kind === "link") link(ta);
		else return;
		ta.focus();
		ta.dispatchEvent(new Event("input", { bubbles: true }));
	}

	function formattingBar() {
		var bar = $(".journal-fbar"), ta = $("#journal-body");
		if (!bar || !ta) return;
		bar.hidden = false;
		bar.addEventListener("mousedown", function (e) { e.preventDefault(); });
		bar.addEventListener("click", function (e) {
			var btn = e.target.closest ? e.target.closest("button[data-md]") : null;
			if (btn) applyMarkdown(ta, btn.getAttribute("data-md"));
		});
		ta.addEventListener("keydown", function (e) {
			if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
			var kind = { b: "bold", i: "italic", k: "link" }[e.key.toLowerCase()];
			if (!kind) return;
			e.preventDefault();
			applyMarkdown(ta, kind);
		});
	}

	// ---- full screen --------------------------------------------------------
	function fullScreen() {
		var fs = $("#journal-fs");
		if (!fs) return;
		var saved = store(function () { return localStorage.getItem(FS_KEY); });
		if (saved === "1") fs.checked = true;
		fs.addEventListener("change", function () {
			store(function () { localStorage.setItem(FS_KEY, fs.checked ? "1" : "0"); });
		});
		document.addEventListener("keydown", function (e) {
			if (e.key !== "Escape" || !fs.checked) return;
			if ($("dialog[open]")) return;
			fs.checked = false;
			fs.dispatchEvent(new Event("change", { bubbles: true }));
		});
	}

	// ---- drafts -------------------------------------------------------------
	function fields(form) {
		return {
			title: form.elements.title, body: form.elements.body, date: form.elements.date,
			time: form.elements.time, tags: form.elements.tags
		};
	}

	function snapshot(f) {
		return {
			title: f.title ? f.title.value : "", body: f.body ? f.body.value : "",
			date: f.date ? f.date.value : "", time: f.time ? f.time.value : "",
			tags: f.tags ? f.tags.value : ""
		};
	}

	function pad(n) { return (n < 10 ? "0" : "") + n; }

	function words(text) {
		var m = text.trim().match(/\S+/g);
		return m ? m.length : 0;
	}

	var PENDING = "journal:draft:pending";

	function drafts() {
		var form = $("form.journal-compose");
		if (!form || !form.dataset.draftKey) return;
		var key = form.dataset.draftKey, f = fields(form);
		var notice = $(".journal-draft", form), count = $(".journal-wordcount", form);
		var timer = null, savedAt = "";

		function remove() { store(function () { localStorage.removeItem(key); }); }
		function updateCount() {
			if (!count || !f.body) return;
			var w = words(f.body.value);
			count.textContent = w + (w === 1 ? " word" : " words") + (savedAt ? " · draft saved " + savedAt : "");
		}
		function save() {
			var d = snapshot(f), now = new Date();
			d.savedAt = now.toISOString();
			savedAt = pad(now.getHours()) + ":" + pad(now.getMinutes());
			store(function () { localStorage.setItem(key, JSON.stringify(d)); });
			updateCount();
		}

		// Back on the form means the last save did not land.
		store(function () { sessionStorage.removeItem(PENDING); });

		var raw = store(function () { return localStorage.getItem(key); }), d = null;
		if (raw) { try { d = JSON.parse(raw); } catch (e) { d = null; } }
		if (d) {
			var cur = snapshot(f), differs = false;
			["title", "body", "date", "time", "tags"].forEach(function (k) {
				if (typeof d[k] === "string" && d[k] !== cur[k]) differs = true;
			});
			if (differs) {
				["title", "body", "date", "time", "tags"].forEach(function (k) {
					if (f[k] && typeof d[k] === "string") f[k].value = d[k];
				});
				if (notice) notice.hidden = false;
				if (f.body) f.body.dispatchEvent(new Event("input", { bubbles: true }));
			}
		}
		updateCount();

		form.addEventListener("input", function () {
			clearTimeout(timer);
			updateCount();
			timer = setTimeout(save, 500);
		});
		// Keep the draft until the saved entry opens (savedDraft): a save that
		// fails (dropped connection, expired sign-in) must not lose the words.
		form.addEventListener("submit", function () {
			clearTimeout(timer);
			save();
			store(function () { sessionStorage.setItem(PENDING, key); });
		});
		var discard = $("[data-draft-discard]", form);
		if (discard) {
			discard.addEventListener("click", function () {
				clearTimeout(timer);
				remove();
				window.location.reload();
			});
		}
	}

	// The reading view is where a save lands: drop the draft it came from.
	function savedDraft() {
		if (!$(".journal-read-view")) return;
		store(function () {
			var key = sessionStorage.getItem(PENDING);
			if (key) localStorage.removeItem(key);
			sessionStorage.removeItem(PENDING);
		});
	}

	// ---- meta line ----------------------------------------------------------
	// The line over the body (TUE 1 DEC 2026 · 21:12) is rendered by the
	// server from the entry's date and time. A restored draft or an edit of
	// When changes them, so the line is rebuilt from the fields.
	var DAYS = ["SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"];
	var MONTHS = ["JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"];

	function metaLabel(date, time) {
		var d = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date), t = /^(\d{2}):(\d{2})/.exec(time);
		if (!d || !t) return null;
		var at = new Date(+d[1], +d[2] - 1, +d[3]);
		if (at.getMonth() !== +d[2] - 1) return null;
		return DAYS[at.getDay()] + " " + at.getDate() + " " + MONTHS[at.getMonth()] + " " + at.getFullYear() +
			" \u00b7 " + t[1] + ":" + t[2];
	}

	function metaLine() {
		var line = $("#journal-metaline"), date = $("#journal-date"), time = $("#journal-time");
		if (!line || !date || !time) return;
		function update() {
			var label = metaLabel(date.value, time.value);
			if (label) line.textContent = label;
		}
		date.addEventListener("input", update);
		date.addEventListener("change", update);
		time.addEventListener("input", update);
		time.addEventListener("change", update);
		update();
	}

	// ---- details summary ----------------------------------------------------
	// countTags mirrors the server's ParseTags: comma-separated, trimmed,
	// leading # dropped, blanks skipped, duplicates ignored (lower case).
	function countTags(text) {
		var seen = {}, n = 0;
		text.split(",").forEach(function (t) {
			t = t.trim().replace(/^#+/, "").trim().toLowerCase();
			if (t && !seen[t]) { seen[t] = true; n++; }
		});
		return n;
	}

	function detailsSummary() {
		var det = $("details.journal-details");
		if (!det) return;
		var label = $("summary span", det) || $("summary", det);
		var tags = $("#journal-tags");
		function update() {
			var n = tags ? countTags(tags.value) : 0;
			if (det.open) label.textContent = "Details ▾";
			else label.textContent = n ? n + (n === 1 ? " tag" : " tags") + " ▸" : "Details ▸";
		}
		det.addEventListener("toggle", update);
		if (tags) tags.addEventListener("input", update);
		update();
	}

	// ---- preview ------------------------------------------------------------
	function preview() {
		var btn = $(".journal-preview-btn"), pane = $("#journal-preview"), ta = $("#journal-body");
		if (!btn || !pane || !ta) return;
		btn.hidden = false;
		btn.setAttribute("aria-pressed", "false");
		btn.addEventListener("click", function () {
			var on = btn.getAttribute("aria-pressed") !== "true";
			btn.setAttribute("aria-pressed", on ? "true" : "false");
			pane.hidden = !on;
			ta.hidden = on;
			if (on && window.htmx) window.htmx.trigger(btn, "journal-preview");
		});
	}

	// ---- notices ------------------------------------------------------------
	var ERR_ID = "journal-error";

	function ours(evt) {
		var elt = evt.detail && evt.detail.elt;
		if (!elt || !elt.closest) return null;
		if (elt.closest(".journal-preview-btn")) return "preview";
		if (elt.closest("#journal-quick")) return "quick";
		return null;
	}

	function notices() {
		var n = window.OnSuite && window.OnSuite.notices;
		if (!n) return;
		function fail(evt, offline) {
			var kind = ours(evt);
			if (!kind) return;
			var status = evt.detail.xhr && evt.detail.xhr.status, msg;
			if (kind === "preview") {
				msg = offline ? "You're offline: couldn't show the preview. Try again once you're back online." : "Couldn't show the preview. Try again.";
			} else if (offline) {
				msg = "You're offline: that couldn't be saved. Try again once you're back online.";
			} else {
				msg = status >= 500 ? "Something went wrong. Try again." : "Couldn't save that. Check it and try again.";
			}
			n.show(evt.detail.elt.closest("form") || evt.detail.elt, ERR_ID, msg);
		}
		document.body.addEventListener("htmx:responseError", function (evt) { fail(evt, false); });
		document.body.addEventListener("htmx:sendError", function (evt) { fail(evt, true); });
		document.body.addEventListener("htmx:afterRequest", function (evt) {
			if (ours(evt) && evt.detail.successful) n.clear(ERR_ID);
		});
	}

	function init() {
		autoGrow();
		formattingBar();
		fullScreen();
		drafts();
		savedDraft();
		metaLine();
		detailsSummary();
		preview();
		notices();
	}

	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
	else init();
})();
