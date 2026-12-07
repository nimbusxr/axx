// The trace: what a step looked for in the scenario's trace, as a tracing
// tool shows a trace: its spans one under another, each a bar from when it
// began to when it ended, a child under its parent, and the span the step
// is about marked.
//
// It is a module of the stage like the terminal and the table: a scene of a
// name of its own, [show trace], that draws from the state of a moment. In a
// look with a camera it also comes with the diagram, in place of the two
// windows that say what was sent and what came back, while what plays is a
// look at a trace (standsWith, there, alone). It shows what a pack says of a
// trace (core.Exchange's kind): a JSON array of spans, each with its id, its
// parent's, its name and service, when it began and how long it took, in
// milliseconds, and whether the step is about it.
(() => {
	const { acts, escape } = axxStage;
	const clamp = (x) => Math.max(0, Math.min(1, x));

	const looks = (x) => !!x && x.kind === 'trace' && !!x.sent;

	// The look at a trace a moment shows: the one that plays, with how far
	// it has come, or the last one a step the video has shown made, whole.
	function shownAt(state) {
		const now = state.now;
		if (looks(now.exchange)) return { x: now.exchange, asked: !!now.sent, sentIn: now.sentIn, seen: !!now.seen, seenIn: now.seenIn, failed: !!now.failed };
		let last = null;
		const upTo = state.playing ? state.stepIndex : state.done;
		for (let i = 0; i < Math.min(upTo, state.take.steps.length); i++) {
			if (!state.filmed.has(i)) continue;
			for (const x of acts(state.take.steps[i])) if (looks(x)) last = { x, failed: state.take.steps[i].status !== 'passed' };
		}
		return last && { ...last, asked: true, sentIn: 1, seen: true, seenIn: 1 };
	}

	// The spans of what came back, each with how deep it is under its
	// parents, a child right under its parent.
	function spansOf(m) {
		let spans = [];
		try { spans = JSON.parse(m.body || '[]'); } catch (e) { return []; }
		if (!Array.isArray(spans)) return [];
		spans = spans.filter((s) => s && typeof s === 'object' && typeof s.name === 'string');
		const ids = new Set(spans.map((s) => s.id)), out = [];
		const under = (parent, depth) => {
			for (const s of spans) {
				if ((ids.has(s.parent) ? s.parent : '') !== parent || out.includes(s)) continue;
				s.depth = depth;
				out.push(s);
				if (s.id) under(s.id, depth + 1);
			}
		};
		under('', 0);
		return out;
	}

	// A time in milliseconds, as a person reads it.
	const took = (ms) => (ms >= 1000 ? (ms / 1000).toFixed(2) + ' s' : ms >= 10 ? Math.round(ms) + ' ms' : (Math.round(ms * 10) / 10) + ' ms');

	axxStage.scene('trace', {
		// With the diagram, where the look has a camera: there while a look at
		// a trace plays, and then alone, in place of what else stands with the
		// diagram.
		standsWith: 'diagram',
		there: (state) => looks(state.now.exchange),
		alone: true,
		mount(el) {
			el.innerHTML = '<div class="tr pane"><div class="tr-bar pane-bar"><i></i><i></i><i></i><span class="tr-peer pane-tab"></span><b class="tr-count pane-note"></b></div>' +
				'<div class="tr-ask"></div><div class="tr-spans"></div></div>';
		},
		render(el, state) {
			const s = shownAt(state), win = el.querySelector('.tr');
			win.hidden = !s || !s.asked;
			if (win.hidden) return;
			const x = s.x, seen = s.seen ? x.seen : null;
			// Under the diagram it has room for a few spans; alone, for many.
			const room = el.dataset.with ? (axxStage.tall(el) ? axxStage.lines(el, win, 11, 2.6, 5, 24) : 5) : 16;
			const key = room + '|' + x.sent.title + '|' + (seen ? seen.title + (seen.body || '').length : '');
			if (win.dataset.key !== key) {
				win.dataset.key = key;
				el.querySelector('.tr-peer').textContent = x.peer;
				el.querySelector('.tr-ask').textContent = x.sent.title;
				const all = seen ? spansOf(seen) : [];
				// The first span the step is about is among those shown.
				const at = Math.max(0, all.findIndex((sp) => sp.about)), from = Math.max(0, Math.min(at - (room - 2), all.length - room));
				// Before an audience all of the trace's spans are there, and
				// scroll: it shows the same ones first.
				const whole = axxStage.whole(el), spans = whole ? all : all.slice(from, from + room);
				const end = Math.max(1e-6, ...all.map((sp) => sp.start + sp.duration));
				el.querySelector('.tr-spans').innerHTML = spans.map((sp) =>
					'<div class="tr-span' + (sp.about ? ' about' : '') + (sp.status === 'ERROR' ? ' error' : '') + '">' +
					'<div class="tr-name" style="padding-left:' + (sp.depth * 1.6).toFixed(1) + 'vmin"><b>' + escape(sp.name) + '</b><span>' + escape(sp.service || '') + '</span></div>' +
					'<div class="tr-time"><i style="left:' + (sp.start / end * 100).toFixed(3) + '%;width:' + Math.max(0.6, sp.duration / end * 100).toFixed(3) + '%"></i>' +
					// How long it took, after its bar, or in it where the bar goes
					// to the trace's end.
					((sp.start + sp.duration) / end > 0.82
						? '<em class="in" style="right:' + (100 - (sp.start + sp.duration) / end * 100).toFixed(3) + '%">' + escape(took(sp.duration)) + '</em>'
						: '<em style="left:' + ((sp.start + sp.duration) / end * 100).toFixed(3) + '%">' + escape(took(sp.duration)) + '</em>') + '</div></div>').join('') +
					// Where a video says how many more there are, a show, which
					// has them all, has that line's room under its last span.
					(all.length > spans.length ? '<div class="tr-more">' + (all.length - spans.length) + ' more</div>' : whole && all.length > room ? '<div class="tr-more">&nbsp;</div>' : '');
				const list = el.querySelector('.tr-spans');
				list.dataset.from = String(whole ? from : 0);
				if (whole) {
					// As high as a video has it: its spans, and where there are
					// more, the line that says how many.
					const more = list.querySelector('.tr-more'), line = more ? more.offsetHeight + (parseFloat(getComputedStyle(more).marginTop) || 0) : 0;
					axxStage.scrolls(list, 'calc(' + room + ' * 2.6vmin + ' + line.toFixed(2) + 'px)', list.children[from] || null);
				}
				el.querySelector('.tr-count').textContent = seen ? (all.length === 1 ? '1 span' : all.length + ' spans') + (all.length ? ', ' + took(end) : '') : '';
			}
			el.querySelector('.tr-count').classList.toggle('failed', s.failed);
			el.querySelector('.tr-count').style.opacity = clamp(s.seenIn).toFixed(3);
			el.querySelector('.tr-spans').hidden = !seen;
			// The window comes as what was asked does; each span's bar grows
			// from when it began, one span after another, and the one the step
			// is about is marked last.
			win.style.cssText = s.sentIn < 0.999 ? 'opacity:' + s.sentIn.toFixed(3) + ';transform:translateY(' + ((1 - s.sentIn) * 3.2).toFixed(3) + 'vmin)' : '';
			// The spans that show first come one after another; those above
			// them are there with the first, and those under them with the last.
			const rows = el.querySelectorAll('.tr-span'), from = Number(el.querySelector('.tr-spans').dataset.from) || 0, count = Math.min(rows.length - from, room);
			rows.forEach((row, i) => {
				const come = clamp(s.seenIn * (count + 3) - Math.max(0, Math.min(i - from, count - 1))), marked = clamp(s.seenIn * 3 - 2);
				row.style.cssText = '--come:' + come.toFixed(3) + (row.classList.contains('about') ? ';--about:' + marked.toFixed(3) : '');
			});
		},
	});
})();
