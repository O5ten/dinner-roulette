// Two small things, and the site works without either:
//  - ask before anything marked data-confirm is submitted;
//  - spin the wheel for a moment before the server picks the theme.
document.addEventListener("click", (e) => {
	const el = e.target.closest("[data-confirm]");
	if (el && el.tagName === "BUTTON" && !confirm(el.dataset.confirm)) e.preventDefault();
});
document.addEventListener("submit", (e) => {
	const f = e.target;
	if (f.matches("form[data-confirm]") && !confirm(f.dataset.confirm)) e.preventDefault();
});

document.addEventListener("DOMContentLoaded", () => {
	const form = document.querySelector("form[data-spin]");
	const wheel = document.querySelector("[data-wheel]");
	if (!form || !wheel) return;
	const titles = (wheel.dataset.titles || "").split("|").filter(Boolean);
	const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
	if (!titles.length || reduced) return;

	form.addEventListener("submit", (e) => {
		if (form.dataset.spinning) return;
		e.preventDefault();
		form.dataset.spinning = "1";
		const kind = e.submitter ? e.submitter.value : "";
		form.querySelectorAll("button").forEach((b) => (b.disabled = true));
		wheel.classList.add("spinning");
		wheel.innerHTML = '<div class="wheel-title"></div>';
		const out = wheel.firstChild;
		let delay = 40, elapsed = 0;
		const tick = () => {
			out.textContent = titles[Math.floor(Math.random() * titles.length)];
			elapsed += delay;
			delay *= 1.12;
			if (elapsed < 1800) return setTimeout(tick, delay);
			const hidden = document.createElement("input");
			hidden.type = "hidden"; hidden.name = "kind"; hidden.value = kind;
			form.appendChild(hidden);
			form.submit();
		};
		tick();
	});
});
