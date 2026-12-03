// internal/ui/static/theme.js
//
// Theme and sidebar-collapsed state are plain, non-HttpOnly cookies:
// this script is the only thing that ever writes them. The server
// (internal/platform/web/prefs.go) only reads them, so there is no endpoint
// and no CSRF concern here — flipping a preference is a page-level
// enhancement, not a request to the server.

(function () {
	"use strict";

	function setCookie(name, value) {
		var secure = location.protocol === "https:" ? "; Secure" : "";
		document.cookie = name + "=" + value + "; Path=/; Max-Age=31536000; SameSite=Lax" + secure;
	}

	function markActive(buttons, attr, value) {
		for (var i = 0; i < buttons.length; i++) {
			buttons[i].classList.toggle("active", buttons[i].getAttribute(attr) === value);
		}
	}

	function initThemeSwitch() {
		var group = document.querySelector("[data-theme-switch]");
		if (!group) return;
		var buttons = group.querySelectorAll("[data-theme-value]");
		markActive(buttons, "data-theme-value", document.documentElement.getAttribute("data-theme"));
		buttons.forEach(function (btn) {
			btn.addEventListener("click", function () {
				var value = btn.getAttribute("data-theme-value");
				document.documentElement.setAttribute("data-theme", value);
				setCookie("onsuite_theme", value);
				markActive(buttons, "data-theme-value", value);
			});
		});
	}

	function initSidebarToggle() {
		var sidebar = document.querySelector("[data-sidebar]");
		var toggle = document.querySelector("[data-sidebar-toggle]");
		if (!sidebar || !toggle) return;
		toggle.addEventListener("click", function () {
			var collapsed = sidebar.hasAttribute("data-collapsed");
			if (collapsed) {
				sidebar.removeAttribute("data-collapsed");
				setCookie("onsuite_sidebar", "expanded");
			} else {
				sidebar.setAttribute("data-collapsed", "");
				setCookie("onsuite_sidebar", "collapsed");
			}
		});
	}

	// The header's user menu (#403) is a plain <details>, so it opens and
	// works without this. What <details> can't do on its own is close when
	// you click elsewhere or press Escape, which is what people expect of a
	// dropdown. Escape hands focus back to the button so keyboard users
	// aren't left on a now-hidden item.
	function initUserMenu() {
		var menu = document.querySelector("[data-shell-user-menu]");
		if (!menu) return;
		document.addEventListener("click", function (e) {
			if (menu.open && !menu.contains(e.target)) menu.open = false;
		});
		document.addEventListener("keydown", function (e) {
			if (e.key !== "Escape" || !menu.open) return;
			menu.open = false;
			menu.querySelector("summary").focus();
		});
	}

	// Any other dropdown that is a plain <details data-menu> (ON Journal's
	// ⋯ menu, for one) gets the same closing as the user menu: a click
	// outside it or Escape shuts it, and Escape hands focus back to its
	// summary. Delegated on document, so a menu an htmx swap brings in is
	// covered too.
	function initMenus() {
		document.addEventListener("click", function (e) {
			document.querySelectorAll("details[data-menu][open]").forEach(function (menu) {
				if (!menu.contains(e.target)) menu.open = false;
			});
		});
		document.addEventListener("keydown", function (e) {
			if (e.key !== "Escape") return;
			document.querySelectorAll("details[data-menu][open]").forEach(function (menu) {
				menu.open = false;
				menu.querySelector("summary").focus();
			});
		});
	}

	// On a phone the sidebar is a drawer behind the #shell-menu checkbox
	// (#683), so it opens and closes with JavaScript off. This adds what a
	// checkbox can't: opening moves focus into the drawer (otherwise the
	// next Tab would walk the header first), Escape closes it and hands
	// focus back to the menu button, and a page restored from the
	// back/forward cache comes back with it shut, not still open over the
	// app you left through it.
	function initShellMenu() {
		var toggle = document.getElementById("shell-menu");
		var sidebar = document.querySelector("[data-sidebar]");
		if (!toggle || !sidebar) return;
		toggle.addEventListener("change", function () {
			if (!toggle.checked) return;
			var link = sidebar.querySelector("a[aria-current]") || sidebar.querySelector("a");
			if (link) link.focus({ preventScroll: true });
		});
		document.addEventListener("keydown", function (e) {
			if (e.key !== "Escape" || !toggle.checked) return;
			toggle.checked = false;
			toggle.focus();
		});
		window.addEventListener("pageshow", function (e) {
			if (e.persisted) toggle.checked = false;
		});
	}

	// The server has no reliable notion of its own origin (it may sit behind
	// a reverse proxy), so the absolute share URL is built here from
	// location.origin instead of being rendered server-side.
	//
	// navigator.clipboard can still reject (e.g. no permission, or a
	// document that never received focus), so there is always a fallback
	// rather than leaving the click silently do nothing.
	function legacyCopy(text) {
		var input = document.createElement("textarea");
		input.className = "visually-hidden";
		input.value = text;
		document.body.appendChild(input);
		input.select();
		document.execCommand("copy");
		document.body.removeChild(input);
	}

	function copyText(text) {
		if (navigator.clipboard && window.isSecureContext) {
			return navigator.clipboard.writeText(text).catch(function () {
				legacyCopy(text);
			});
		}
		legacyCopy(text);
		return Promise.resolve();
	}

	// lastTextNode finds a button's own label so flashLabel can swap just
	// that, not the whole button — the paste toolbar's Copy button
	// (index.html) has an inline <svg> icon as a sibling of its "Copy" text
	// node, and btn.textContent = "..." would silently discard it (and any
	// other element child) along with the old text, never to return once
	// the label is restored. A plain-text button (e.g. shared.html's own
	// Copy, or "Copy link") is just as safe here: its whole content is
	// already one trailing text node.
	//
	// It looks through descendants, not just direct children, and skips
	// whitespace-only text: ON Notes' row-menu "Copy as Markdown" (issue
	// #392) keeps its label in a <span class="outline-menu-label">, and the
	// button's own last text node is the template's trailing indentation,
	// so swapping that would leave the label untouched and put "Copied"
	// after it.
	function lastTextNode(btn) {
		var walker = document.createTreeWalker(btn, NodeFilter.SHOW_TEXT);
		var found = null;
		while (walker.nextNode()) {
			if (walker.currentNode.nodeValue.trim() !== "") found = walker.currentNode;
		}
		return found;
	}

	function flashLabel(btn, message) {
		var node = lastTextNode(btn);
		if (!node) return;
		var original = node.nodeValue;
		node.nodeValue = message;
		setTimeout(function () { node.nodeValue = original; }, 1500);
	}

	// Delegated on document rather than attached per-button via
	// querySelectorAll at load time, for the same reason as initConfirm
	// below: a Copy/Copy-link button can arrive later via an htmx swap
	// (e.g. the paste split-view's detail pane) and would otherwise never
	// get a listener.
	function initCopyLink() {
		document.addEventListener("click", function (e) {
			var btn = e.target.closest("[data-copy-link]");
			if (!btn) return;
			var url = location.origin + btn.getAttribute("data-copy-link");
			copyText(url).then(function () { flashLabel(btn, "Copied"); });
		});
	}

	// The snippet's own content, not just its share link — fetched from the
	// same raw endpoint the "Raw" link points to rather than duplicating the
	// body into the page, so this works from the copy verbatim (no
	// highlighting markup) with no risk of drifting from what "Raw" shows.
	//
	// Delegated on document for the same reason as initCopyLink above.
	function initCopyRaw() {
		document.addEventListener("click", function (e) {
			var btn = e.target.closest("[data-copy-raw]");
			if (!btn) return;
			fetch(btn.getAttribute("data-copy-raw"))
				.then(function (res) { return res.text(); })
				.then(function (text) { return copyText(text); })
				.then(function () { flashLabel(btn, "Copied"); })
				.catch(function () { flashLabel(btn, "Copy failed"); });
		});
	}

	// A value already in the page (the one-time password on /admin/users,
	// #310), so there is nothing to fetch, unlike initCopyRaw. Delegated
	// for the same reason as initCopyLink.
	function initCopyText() {
		document.addEventListener("click", function (e) {
			var btn = e.target.closest("[data-copy-text]");
			if (!btn) return;
			copyText(btn.getAttribute("data-copy-text"))
				.then(function () { flashLabel(btn, "Copied"); })
				.catch(function () { flashLabel(btn, "Copy failed"); });
		});
	}

	// The server renders an absolute timestamp so the page is correct with
	// JS disabled; this replaces it with a relative one for anything recent
	// enough that "how long ago" is more useful than a clock reading. The
	// absolute time survives in the title attribute either way, for hover.
	function relativeTime(then, now) {
		var seconds = Math.round((now - then) / 1000);
		if (seconds < 5) return "just now";
		if (seconds < 60) return seconds + " seconds ago";
		var minutes = Math.round(seconds / 60);
		if (minutes < 60) return minutes + (minutes === 1 ? " minute ago" : " minutes ago");
		var hours = Math.round(minutes / 60);
		if (hours < 24) return hours + (hours === 1 ? " hour ago" : " hours ago");
		var days = Math.round(hours / 24);
		if (days < 7) return days + (days === 1 ? " day ago" : " days ago");
		return null; // further back reads more clearly as an absolute date
	}

	// shortRelativeTime is relativeTime's compact form, for a
	// data-relative="short" <time> in a dense list (ON Paste's, issue
	// #393): "5m", "3h", "2d". Past a week it defers to the server's own
	// short date, like relativeTime.
	function shortRelativeTime(then, now) {
		var minutes = Math.floor((now - then) / 60000);
		if (minutes < 1) return "now";
		if (minutes < 60) return minutes + "m";
		var hours = Math.floor(minutes / 60);
		if (hours < 24) return hours + "h";
		var days = Math.floor(hours / 24);
		if (days < 7) return days + "d";
		return null;
	}

	// root defaults to the whole document; htmx:load below passes just the
	// content a swap brought in, which would otherwise keep the server's
	// absolute timestamp until the next full page load.
	function applyRelativeTimes(root) {
		var times = Array.prototype.slice.call(root.querySelectorAll("time[datetime]"));
		if (root.matches && root.matches("time[datetime]")) times.push(root);
		times.forEach(function (el) {
			var then = new Date(el.getAttribute("datetime"));
			if (isNaN(then.getTime())) return;
			var format = el.getAttribute("data-relative") === "short" ? shortRelativeTime : relativeTime;
			var label = format(then, new Date());
			if (label) el.textContent = label;
		});
	}

	function initRelativeTimes() {
		applyRelativeTimes(document);
		document.addEventListener("htmx:load", function (e) {
			applyRelativeTimes(e.detail.elt);
		});
	}

	// A generic confirmation gate for any destructive form — data-confirm
	// carries the message, so a new destructive action anywhere in the
	// suite gets this for free instead of needing its own JS.
	//
	// This is delegated on document rather than attached per-form via
	// querySelectorAll at load time, because forms can arrive later via an
	// htmx swap (e.g. the paste split-view's detail pane) and would
	// otherwise never get a listener.
	//
	// A form with hx-post/hx-get is handled entirely through htmx's own
	// "htmx:confirm" event rather than the plain "submit" event: htmx
	// registers its own submit-interception on such forms, and calling
	// preventDefault() from a *different* submit listener does not stop
	// that other listener from running, so the plain-submit path alone
	// cannot actually block an HTMX-driven request. Routing HTMX-enhanced
	// forms through "htmx:confirm" instead (and never through both) avoids
	// double dialogs and makes Cancel actually cancel.
	// HTMX_VERBS mirrors htmx 2.0's own verb attributes (htmx.min.js), so
	// isHtmxForm recognizes any of them rather than just the two this file
	// happened to use first — hx-delete or hx-put on a future data-confirm
	// form would otherwise fall through to the plain-submit branch and
	// reintroduce the exact Cancel-bypass bug the split above exists to
	// prevent. The "data-hx-" prefix is htmx's own alternative spelling for
	// hosts where a bare "hx-*" attribute isn't valid (e.g. some template
	// engines); this app only ever writes the bare form, but a form is
	// still htmx-driven either way.
	var HTMX_VERBS = ["get", "post", "put", "patch", "delete"];

	function isHtmxForm(form) {
		return HTMX_VERBS.some(function (verb) {
			return form.hasAttribute("hx-" + verb) || form.hasAttribute("data-hx-" + verb);
		});
	}

	function initConfirm() {
		document.addEventListener("submit", function (e) {
			var form = e.target.closest("form[data-confirm]");
			if (!form || isHtmxForm(form)) return;
			if (!window.confirm(form.getAttribute("data-confirm"))) {
				e.preventDefault();
			}
		});

		document.addEventListener("htmx:confirm", function (e) {
			var form = e.target.closest("form[data-confirm]");
			if (!form || !isHtmxForm(form)) return;
			e.preventDefault();
			if (window.confirm(form.getAttribute("data-confirm"))) {
				e.detail.issueRequest();
			}
		});
	}

	initThemeSwitch();
	initSidebarToggle();
	initUserMenu();
	initMenus();
	initShellMenu();
	initCopyLink();
	initCopyRaw();
	initCopyText();
	initRelativeTimes();
	initConfirm();
})();
