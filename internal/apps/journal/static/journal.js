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
	// replaceRange puts text in place of ta's characters from start to end.
	// It goes through execCommand("insertText"), still the only way to keep
	// the browser's undo history in a textarea: setting .value clears it, so
	// Cmd/Ctrl+Z could not step back past a formatting change (#649). Where
	// insertText is unsupported or refused it falls back to setRangeText.
	function replaceRange(ta, start, end, text) {
		ta.focus();
		ta.setSelectionRange(start, end);
		var v = ta.value, want = v.slice(0, start) + text + v.slice(end), ok = false;
		try { ok = document.execCommand("insertText", false, text); } catch (e) { ok = false; }
		if (!ok || ta.value !== want) {
			ta.value = v;
			ta.setRangeText(text, start, end, "end");
		}
	}

	function wrap(ta, mark) {
		var a = ta.selectionStart, b = ta.selectionEnd;
		var sel = ta.value.slice(a, b);
		replaceRange(ta, a, b, mark + sel + mark);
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
		replaceRange(ta, start, end, out);
		ta.setSelectionRange(start, start + out.length);
	}

	function link(ta) {
		var a = ta.selectionStart, b = ta.selectionEnd;
		var text = ta.value.slice(a, b) || "text";
		replaceRange(ta, a, b, "[" + text + "](https://)");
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
	var PICKER_TYPES = ["date", "time", "datetime-local", "month", "week"];

	// hasPicker reports whether el is an input that opens a native picker.
	function hasPicker(el) {
		return !!el && el.tagName === "INPUT" && PICKER_TYPES.indexOf(el.type) !== -1;
	}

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
			// Esc in a date or time field closes its native picker. Let that
			// Esc only leave the field, so the next one leaves full screen.
			if (hasPicker(e.target)) {
				e.target.blur();
				return;
			}
			fs.checked = false;
			fs.dispatchEvent(new Event("change", { bubbles: true }));
		});
	}

	// ---- drafts -------------------------------------------------------------
	// DRAFT_KEYS are the fields a draft keeps. Photos are not among them:
	// a reload restores the words, place and coordinates only.
	var DRAFT_KEYS = ["title", "body", "date", "time", "tags", "place", "lat", "lng", "mood"];

	function fields(form) {
		var f = {};
		DRAFT_KEYS.forEach(function (k) { f[k] = form.elements[k]; });
		return f;
	}

	function snapshot(f) {
		var d = {};
		DRAFT_KEYS.forEach(function (k) { d[k] = f[k] ? f[k].value : ""; });
		return d;
	}

	// restoreField puts a saved value back. A radio group is a RadioNodeList whose
	// value setter checks the matching radio but, for "", checks nothing and
	// clears nothing: so the group is cleared by hand.
	function restoreField(el, value) {
		if (typeof RadioNodeList !== "undefined" && el instanceof RadioNodeList) {
			var picked = "";
			Array.prototype.forEach.call(el, function (r) {
				r.checked = r.value === value;
				if (r.checked) picked = r.value;
			});
			if (el[0] && el[0].closest(".journal-chips")) el[0].closest(".journal-chips").dataset.mood = picked;
			return;
		}
		el.value = value;
	}

	// changed tells the form's listeners (draft, details summary) that the
	// script changed it: a script-set value fires no input event of its own.
	function changed(el) {
		el.dispatchEvent(new Event("input", { bubbles: true }));
	}

	// ---- coordinates --------------------------------------------------------
	// coordsText mirrors the server's coordsText: both numbers to 4 places,
	// or nothing when either is missing.
	function coordsText(lat, lng) {
		lat = lat.trim();
		lng = lng.trim();
		if (!lat || !lng) return "";
		var a = Number(lat), b = Number(lng);
		if (!isFinite(a) || !isFinite(b)) return "";
		return a.toFixed(4) + ", " + b.toFixed(4);
	}

	function showCoords(form) {
		var wrap = $(".journal-coords", form), text = $("[data-coords-text]", form);
		var lat = form.elements.lat, lng = form.elements.lng;
		if (!wrap || !lat || !lng) return;
		var t = coordsText(lat.value, lng.value);
		if (text) text.textContent = t;
		wrap.hidden = !t;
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
		var notice = $(".journal-draft:not(.journal-draft-offer)", form), offer = $(".journal-draft-offer", form), count = $(".journal-wordcount", form);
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

		function applyDraft(d) {
			DRAFT_KEYS.forEach(function (k) {
				if (f[k] && typeof d[k] === "string") restoreField(f[k], d[k]);
			});
			showCoords(form);
			if (notice) notice.hidden = false;
			// The meta line listens on When's fields: a draft restored after
			// load (the Restore offer on a template page) must tell them (#661).
			["body", "date", "time"].forEach(function (k) {
				if (f[k]) f[k].dispatchEvent(new Event("input", { bubbles: true }));
			});
		}

		// Back on the form means the last save did not land.
		store(function () { sessionStorage.removeItem(PENDING); });

		var raw = store(function () { return localStorage.getItem(key); }), d = null;
		if (raw) { try { d = JSON.parse(raw); } catch (e) { d = null; } }
		if (d) {
			var cur = snapshot(f), differs = false;
			DRAFT_KEYS.forEach(function (k) {
				if (typeof d[k] === "string" && d[k] !== cur[k]) differs = true;
			});
			if (differs && form.dataset.prefilled && offer) {
				// Filled from a template or the quick box: the draft waits for a click.
				offer.hidden = false;
				var restore = $("[data-draft-restore]", offer);
				if (restore) {
					restore.addEventListener("click", function () {
						offer.hidden = true;
						applyDraft(d);
					});
				}
			} else if (differs) {
				applyDraft(d);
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

	function plural(n, one, many) { return n + " " + (n === 1 ? one : many); }

	// checkedMood is the label of the chosen mood chip in root, "" for none.
	function checkedMood(root) {
		var r = $('input[name="mood"]:checked', root), l = r && r.id ? $('label[for="' + r.id + '"]', root) : null;
		return l ? l.textContent.trim() : "";
	}

	// The closed summary names what is set: Steady · Home · 2 tags · 1 photo ▸.
	function detailsSummary() {
		var det = $("details.journal-details");
		if (!det) return;
		var label = $("summary span", det) || $("summary", det);
		var tags = $("#journal-tags"), place = $("#journal-place"), box = $("#journal-photos");
		function update() {
			if (det.open) { label.textContent = "Details ▾"; return; }
			var parts = [], n, mood = checkedMood(det.closest("form") || det);
			if (mood) parts.push(mood);
			if (place && place.value.trim()) parts.push(place.value.trim());
			n = tags ? countTags(tags.value) : 0;
			if (n) parts.push(plural(n, "tag", "tags"));
			n = box ? box.querySelectorAll(".journal-photo[data-photo]").length : 0;
			if (n) parts.push(plural(n, "photo", "photos"));
			label.textContent = (parts.length ? parts.join(" · ") : "Details") + " ▸";
		}
		det.addEventListener("toggle", update);
		// Typing in tags or place, and the photo script's changes, all reach
		// the form as input events.
		(det.closest("form") || det).addEventListener("input", update);
		update();
	}

	// ---- mood chips ---------------------------------------------------------
	// A radio group can't be cleared by the person using it, so clicking the
	// chosen chip again unchecks it. The group remembers its last choice in
	// data-mood; a group that has none (swapped in fresh) had nothing chosen.
	function moodChips() {
		document.addEventListener("click", function (e) {
			var r = e.target;
			if (!r || r.tagName !== "INPUT" || r.type !== "radio" || r.name !== "mood") return;
			var group = r.closest(".journal-chips");
			if (!group) return;
			if (r.checked && group.dataset.mood === r.value) {
				r.checked = false;
				group.dataset.mood = "";
				changed(r);
				return;
			}
			group.dataset.mood = r.checked ? r.value : "";
		});
		Array.prototype.forEach.call(document.querySelectorAll(".journal-chips"), function (g) {
			var on = $('input[name="mood"]:checked', g);
			g.dataset.mood = on ? on.value : "";
		});
	}

	// ---- filter clear links -------------------------------------------------
	// The mood and day clear links' hrefs are baked at page load from the
	// then-current filters. Search and the tag select swap only #journal-stream,
	// so without this the links keep the values from load. Rebuild each from the
	// whole form (its hidden mood and date inputs come along), then drop the
	// filter that link clears and any empty values.
	function filterClearLinks() {
		var form = $(".journal-filters");
		if (!form) return;
		var links = [
			{ a: $(".journal-mood-filter a[aria-label]", form), name: "mood" },
			{ a: $(".journal-date-filter a[aria-label]", form), name: "date" }
		].filter(function (l) { return l.a; });
		if (!links.length) return;
		function sync() {
			var all = new URLSearchParams();
			new FormData(form).forEach(function (val, key) {
				if (typeof val !== "string") return;
				val = key === "q" ? val.trim() : val;
				if (val) all.set(key, val);
			});
			links.forEach(function (l) {
				var v = new URLSearchParams(all);
				v.delete(l.name);
				var qs = v.toString();
				l.a.setAttribute("href", qs ? "/journal/?" + qs : "/journal/");
			});
		}
		form.addEventListener("input", sync);
		form.addEventListener("change", sync);
		sync();
	}

	// ---- prompt -------------------------------------------------------------
	// The quiet line above the title. Its buttons need script, so they start
	// hidden. Dismiss is remembered for the rest of the day (local date); Use
	// puts the prompt at the top of the body as a quote.
	var PROMPT_KEY = "journal:prompt-dismissed";

	function today() {
		var d = new Date();
		return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate());
	}

	function promptLine() {
		var form = $("form.journal-compose");
		var body = form && form.elements.body;
		var line = $("#journal-prompt");
		if (!line || !body) return;
		var gone = store(function () { return localStorage.getItem(PROMPT_KEY); }) === today();
		if (gone || /\S/.test(body.value)) { line.hidden = true; return; }

		function show(root) {
			Array.prototype.forEach.call(root.querySelectorAll("button"), function (b) { b.hidden = false; });
		}
		show(line);
		// A shuffle swaps in a fresh block (buttons hidden again): htmx:load
		// fires for it, and the clicks are delegated so nothing is re-wired.
		document.body.addEventListener("htmx:load", function (e) {
			var t = e.target;
			if (t && t.id === "journal-prompt") show(t);
		});
		document.addEventListener("click", function (e) {
			var el = e.target && e.target.closest ? e.target.closest("[data-prompt-use], [data-prompt-dismiss]") : null;
			var cur = $("#journal-prompt");
			if (!el || !cur) return;
			if (el.hasAttribute("data-prompt-use")) {
				var text = $(".journal-prompt-text", cur).textContent.trim();
				body.value = "> " + text + "\n\n" + body.value;
				body.dispatchEvent(new Event("input", { bubbles: true }));
				body.focus();
				body.setSelectionRange(text.length + 4, text.length + 4);
			} else {
				store(function () { localStorage.setItem(PROMPT_KEY, today()); });
			}
			cur.hidden = true;
		});
	}

	// ---- On This Day ----------------------------------------------------------
	// The strip's dismiss button needs script, so it starts hidden. Dismissing
	// lasts for the browser session and only for the day it was dismissed on.
	// It is a session cookie, not storage, so the server can leave a hidden
	// strip out of the page instead of the script hiding it after a flash.
	var OTD_COOKIE = "journal_otd_hidden";

	function onThisDay() {
		var strip = $("#journal-otd");
		var btn = strip && $("button", strip);
		if (!btn) return;
		var day = strip.getAttribute("data-otd-day");
		btn.hidden = false;
		btn.addEventListener("click", function () {
			var secure = location.protocol === "https:" ? "; Secure" : "";
			document.cookie = OTD_COOKIE + "=" + encodeURIComponent(day) + "; path=/journal; SameSite=Lax" + secure;
			strip.hidden = true;
		});
	}

	// templatePicker fills the body (and tags) from the chosen template. It asks
	// first when the body already has text, and puts the picker back on Cancel.
	function templatePicker() {
		var form = $("form.journal-compose");
		var sel = $("#journal-template");
		if (!form || !sel) return;
		var body = form.elements.body, tags = form.elements.tags;
		var label = $('label[for="journal-template"]');
		if (label) label.hidden = false;
		sel.hidden = false;
		var prev = sel.value;
		sel.addEventListener("change", function () {
			var opt = sel.options[sel.selectedIndex];
			if (!opt || !opt.value) { prev = ""; return; }
			if (/\S/.test(body.value) && !window.confirm("Replace what you've written with this template?")) {
				sel.value = prev;
				return;
			}
			prev = opt.value;
			body.value = opt.getAttribute("data-body") || "";
			body.dispatchEvent(new Event("input", { bubbles: true }));
			var line = $("#journal-prompt");
			if (line) line.hidden = true;
			var add = (opt.getAttribute("data-tags") || "").split(",");
			if (tags && opt.getAttribute("data-tags")) {
				var have = {};
				var list = tags.value.split(",").map(function (t) { return t.trim(); }).filter(Boolean);
				list.forEach(function (t) { have[t.replace(/^#+/, "").trim().toLowerCase()] = true; });
				add.forEach(function (t) {
					t = t.trim();
					var k = t.replace(/^#+/, "").trim().toLowerCase();
					if (k && !have[k]) { have[k] = true; list.push(t); }
				});
				tags.value = list.join(", ");
				tags.dispatchEvent(new Event("input", { bubbles: true }));
			}
			var nl = body.value.indexOf("\n");
			var at = nl < 0 ? body.value.length : nl;
			body.focus();
			body.setSelectionRange(at, at);
		});
	}

	// ---- photos -------------------------------------------------------------
	var MAX_PHOTOS = 10, MAX_PHOTO_BYTES = 20 * 1024 * 1024;
	var PHOTO_LIMIT = "An entry can have up to 10 photos.";
	var PHOTO_TOO_BIG = "Photos can be up to 20 MB.";
	var PHOTO_FAILED = "Couldn't add that photo. Try again.";
	var PHOTO_OFFLINE = "You're offline: couldn't add the photo.";

	function csrfToken(form) {
		var input = $('input[name="csrf_token"]', form);
		return input ? input.value : "";
	}

	function showActions(root) {
		Array.prototype.forEach.call(root.querySelectorAll(".journal-photo-actions"), function (el) {
			el.hidden = false;
		});
	}

	// tileFrom reads an upload's answer: the new tile, or null when the
	// answer isn't one (a sign-in page after a redirect, say).
	function tileFrom(html) {
		var tpl = document.createElement("template");
		tpl.innerHTML = html;
		return tpl.content.querySelector(".journal-photo[data-photo]");
	}

	// neighbour is the nearest photo tile before (-1) or after (1) tile.
	function neighbour(tile, dir) {
		var s = dir < 0 ? tile.previousElementSibling : tile.nextElementSibling;
		while (s && !s.classList.contains("journal-photo")) {
			s = dir < 0 ? s.previousElementSibling : s.nextElementSibling;
		}
		return s;
	}

	function photos() {
		var box = $("#journal-photos"), input = $("#journal-photo-input");
		if (!box || !input || !window.fetch || !window.FormData) return;
		var form = box.closest("form");
		if (!form) return;
		var add = $(".journal-photo-add", box), btn = $(".journal-photo-btn", form);
		var det = $("details.journal-details", form);
		var n = window.OnSuite && window.OnSuite.notices;
		var queue = [], busy = false, shown = {}, noticeIDs = [];

		if (add) add.hidden = false;
		if (btn) btn.hidden = false;
		// Still visually hidden, but reachable from the keyboard: the
		// labels that open it are not focusable.
		input.hidden = false;
		showActions(box);

		// warn shows each distinct failure of a batch once, a notice each.
		function warn(msg) {
			if (!n || shown[msg]) return;
			shown[msg] = true;
			var id = "journal-photo-error-" + noticeIDs.length;
			noticeIDs.push(id);
			n.show(box, id, msg);
		}
		function clearWarnings() {
			if (n) noticeIDs.forEach(function (id) { n.clear(id); });
			noticeIDs = [];
			shown = {};
		}
		function count() { return box.querySelectorAll(".journal-photo").length; }

		function upload(file, done) {
			var tile = document.createElement("div");
			tile.className = "journal-photo journal-photo-pending";
			tile.textContent = "Adding…";
			box.insertBefore(tile, add && add.parentNode === box ? add : null);
			var fd = new FormData();
			fd.append("photo", file);
			fetch("/journal/photos", {
				method: "POST", body: fd, credentials: "same-origin",
				headers: { "X-CSRF-Token": csrfToken(form) }
			}).then(function (res) {
				var type = res.headers.get("Content-Type") || "";
				return res.text().then(function (text) {
					var fresh = res.status === 200 ? tileFrom(text) : null;
					if (fresh) {
						showActions(fresh);
						box.replaceChild(fresh, tile);
						exifChip(fresh);
						return;
					}
					tile.remove();
					// Only our own plain-text reasons are shown; any other
					// answer gets a fixed message, never its body.
					if (res.status === 413) warn(PHOTO_TOO_BIG);
					else if (res.status === 422 && /^text\/plain/.test(type) && text.trim()) warn(text.trim());
					else warn(PHOTO_FAILED);
				});
			}, function () {
				tile.remove();
				warn(PHOTO_OFFLINE);
			}).catch(function () {
				if (tile.parentNode) tile.remove();
				warn(PHOTO_FAILED);
			}).then(function () {
				changed(form);
				done();
			});
		}

		// next uploads the queued files one at a time, in order.
		function next() {
			if (!queue.length) { busy = false; return; }
			busy = true;
			var file = queue.shift();
			if (count() >= MAX_PHOTOS) { warn(PHOTO_LIMIT); next(); return; }
			if (file.size > MAX_PHOTO_BYTES) { warn(PHOTO_TOO_BIG); next(); return; }
			upload(file, next);
		}

		input.addEventListener("change", function () {
			var files = Array.prototype.slice.call(input.files || []);
			input.value = "";
			if (!files.length) return;
			if (det && !det.open) det.open = true;
			if (!busy) clearWarnings();
			queue = queue.concat(files);
			if (!busy) next();
		});

		box.addEventListener("click", function (e) {
			var b = e.target.closest ? e.target.closest("[data-photo-move], [data-photo-remove]") : null;
			if (!b || !box.contains(b)) return;
			var tile = b.closest(".journal-photo");
			if (!tile) return;
			if (b.hasAttribute("data-photo-remove")) {
				if (tile === exifTile) hideExif();
				tile.remove();
			} else {
				// Move the neighbour, not the tile, so the pressed button
				// keeps its focus.
				var dir = b.getAttribute("data-photo-move") === "-1" ? -1 : 1;
				var other = neighbour(tile, dir);
				if (!other) return;
				if (dir < 0) box.insertBefore(other, tile.nextSibling);
				else box.insertBefore(other, tile);
			}
			changed(form);
		});
	}

	// ---- photo EXIF chip ----------------------------------------------------
	// The chip offers the latest added photo's date and place to the entry.
	var exifTile = null, exifWired = false;

	function hideExif() {
		var chip = $(".journal-exif");
		if (chip) chip.hidden = true;
		exifTile = null;
	}

	function setField(el, value) {
		if (!el || el.value === value) return;
		el.value = value;
		el.dispatchEvent(new Event("input", { bubbles: true }));
		el.dispatchEvent(new Event("change", { bubbles: true }));
	}

	function applyExif() {
		var tile = exifTile;
		if (!tile) return;
		var form = tile.closest("form");
		var date = tile.getAttribute("data-exif-date"), time = tile.getAttribute("data-exif-time");
		var lat = tile.getAttribute("data-exif-lat"), lng = tile.getAttribute("data-exif-lng");
		if (date) {
			setField($("#journal-date"), date);
			if (time) setField($("#journal-time"), time);
		}
		if (lat && lng && form) {
			setField(form.elements.lat, lat);
			setField(form.elements.lng, lng);
			showCoords(form);
		}
		hideExif();
	}

	function exifChip(tile) {
		var chip = $(".journal-exif");
		if (!chip || !tile) return;
		var date = tile.getAttribute("data-exif-date");
		var hasPlace = tile.getAttribute("data-exif-lat") && tile.getAttribute("data-exif-lng");
		if (!date && !hasPlace) return;
		if (!exifWired) {
			var apply = $("[data-exif-apply]", chip);
			if (apply) apply.addEventListener("click", applyExif);
			exifWired = true;
		}
		exifTile = tile;
		var text = $("[data-exif-text]", chip), detail = $(".journal-exif-detail", chip);
		if (text) {
			text.textContent = date && hasPlace ? "Photo has date & place — " :
				date ? "Photo has a date — " : "Photo has a place — ";
		}
		if (detail) detail.textContent = tile.getAttribute("data-exif-label") || "";
		chip.hidden = false;
	}

	// ---- place --------------------------------------------------------------
	function place() {
		var form = $("form.journal-compose");
		if (!form || !form.elements.lat || !form.elements.lng) return;
		var lat = form.elements.lat, lng = form.elements.lng;
		var geo = $("[data-geo]", form), clear = $("[data-coords-clear]", form);
		var status = $(".journal-geo-status", form);
		function say(msg) { if (status) status.textContent = msg; }

		if (clear) {
			clear.hidden = false;
			clear.addEventListener("click", function () {
				lat.value = "";
				lng.value = "";
				showCoords(form);
				say("");
				changed(lat);
				// The button just hid with its container: keep focus nearby.
				var name = $("#journal-place", form);
				if (name) name.focus();
			});
		}
		if (!geo || !navigator.geolocation) return;
		geo.hidden = false;
		geo.addEventListener("click", function () {
			say("Finding your location…");
			navigator.geolocation.getCurrentPosition(function (pos) {
				lat.value = pos.coords.latitude.toFixed(6);
				lng.value = pos.coords.longitude.toFixed(6);
				showCoords(form);
				say("");
				changed(lat);
			}, function (err) {
				// 1 is GeolocationPositionError.PERMISSION_DENIED.
				say(err && err.code === 1 ? "Location permission was denied." : "Couldn't find your location.");
			}, { enableHighAccuracy: false, timeout: 15000, maximumAge: 60000 });
		});
	}

	// ---- preview ------------------------------------------------------------
	function preview() {
		var btn = $(".journal-preview-btn"), pane = $("#journal-preview"), ta = $("#journal-body");
		if (!btn || !pane || !ta) return;
		btn.hidden = false;
		function show(on) {
			btn.setAttribute("aria-pressed", on ? "true" : "false");
			pane.hidden = !on;
			ta.hidden = on;
		}
		show(false);
		btn.addEventListener("click", function () {
			var on = btn.getAttribute("aria-pressed") !== "true";
			show(on);
			if (on && window.htmx) window.htmx.trigger(btn, "journal-preview");
		});
		// A failed preview goes back to the editor, so the words are never
		// hidden behind an empty pane; notices() still says what went wrong
		// (#650).
		["htmx:responseError", "htmx:sendError", "htmx:timeout"].forEach(function (name) {
			btn.addEventListener(name, function () { show(false); });
		});
	}

	// ---- lightbox -----------------------------------------------------------
	// A click on a photo in the reading view opens it full size in the
	// dialog; without script the link just opens the image.
	function lightbox() {
		var box = document.querySelector("dialog.journal-lightbox");
		if (!box || typeof box.showModal !== "function") return;
		var img = box.querySelector("img");
		var cap = box.querySelector("p");
		document.addEventListener("click", function (evt) {
			var link = evt.target.closest && evt.target.closest("a[data-lightbox]");
			if (!link || evt.button !== 0 || evt.ctrlKey || evt.metaKey || evt.shiftKey || evt.altKey) return;
			evt.preventDefault();
			var caption = link.getAttribute("data-caption") || "";
			img.src = link.getAttribute("href");
			img.alt = caption || "Photo";
			cap.textContent = caption;
			cap.hidden = !caption;
			box.showModal();
		});
		box.addEventListener("click", function (evt) {
			// The backdrop is the dialog itself; the photo and caption are children.
			if (evt.target === box || (evt.target.closest && evt.target.closest(".journal-lightbox-close"))) box.close();
		});
		box.addEventListener("close", function () { img.removeAttribute("src"); });
	}

	// ---- quick capture's photo --------------------------------------------------
	// Shows the chosen file's name with a button that drops it. A save swaps
	// the form out of band (new input, empty name), so the listeners sit on
	// the document and look the form up each time.
	function quickPhoto() {
		function show() {
			var form = $("#journal-quick");
			var input = form && $("input[type=file]", form);
			var out = form && $(".journal-quick-file", form);
			var name = out && $(".journal-quick-file-name", out);
			if (!input || !name) return;
			var file = input.files && input.files[0];
			name.textContent = file ? file.name : "";
			out.hidden = !file;
		}
		document.addEventListener("change", function (evt) {
			if (!(evt.target.closest && evt.target.closest("#journal-quick") && evt.target.type === "file")) return;
			var big = evt.target.files && evt.target.files[0] && evt.target.files[0].size > 20 * 1024 * 1024;
			if (big) {
				evt.target.value = "";
				var n = window.OnSuite && window.OnSuite.notices;
				if (n) n.show(evt.target.closest("form"), ERR_ID, "Photos can be up to 20 MB.");
			}
			show();
		});
		document.addEventListener("click", function (evt) {
			var x = evt.target.closest && evt.target.closest("#journal-quick .journal-quick-file button");
			if (!x) return;
			var input = $("#journal-quick input[type=file]");
			if (input) input.value = "";
			show();
		});
	}

	// ---- quick capture's Full editor -----------------------------------------
	// Full editor is a submit button whose formaction posts the box to the
	// composer (#694). htmx listens for the form's submit and would send it to
	// hx-post instead, so a capture-phase listener stops the event before it
	// reaches the form and the browser carries out the plain POST, photo and
	// all. Without JS the button just works.
	function quickFullEditor() {
		document.addEventListener("submit", function (evt) {
			var by = evt.submitter;
			if (by && by.closest && by.closest("#journal-quick .journal-quick-full")) evt.stopPropagation();
		}, true);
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

	function isText(xhr) {
		var ct = xhr.getResponseHeader && xhr.getResponseHeader("Content-Type");
		return !!ct && ct.indexOf("text/plain") === 0 && !!xhr.responseText;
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
			} else if (status === 413 && kind === "quick") {
				msg = "Photos can be up to 20 MB.";
			} else if (status === 422 && kind === "quick" && isText(evt.detail.xhr)) {
				msg = evt.detail.xhr.responseText;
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
		moodChips();
		filterClearLinks();
		promptLine();
		onThisDay();
		templatePicker();
		savedDraft();
		metaLine();
		detailsSummary();
		photos();
		quickPhoto();
		quickFullEditor();
		place();
		preview();
		lightbox();
		notices();
	}

	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
	else init();
})();
