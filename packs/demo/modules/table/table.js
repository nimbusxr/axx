// The table: what a step found in a database, as a database's client shows
// it: what it asked, and the rows that came back, in a grid with a column
// for each of theirs.
//
// It is a module of the stage like the terminal: a scene of a name of its
// own, [show table], that draws from the state of a moment. In a look with a
// camera it also comes with the diagram, in place of the two windows that
// say what was sent and what came back, while what plays is a selection
// (standsWith, there, alone).
(() => {
	const { acts, escape } = axxStage;
	const clamp = (x) => Math.max(0, Math.min(1, x));
	const span = (is, text) => '<span class="tb-' + is + '">' + escape(text) + '</span>';

	// A selection: what a database gave back when it was asked.
	const selection = (x) => !!x && x.kind === 'database' && !!x.seen;

	// The selection a moment shows: the one that plays, with how far it has
	// come, or the last one a step the video has shown made, whole.
	function shownAt(state) {
		const now = state.now;
		if (selection(now.exchange)) {
			// Its rows are fresh as they come, and less so as the step goes on.
			const fresh = now.over || !now.seen ? 0 : clamp(1.15 - now.phase);
			return { x: now.exchange, asked: !!now.sent, sentIn: now.sentIn, seen: !!now.seen, seenIn: now.seenIn, fresh, failed: !!now.failed };
		}
		let last = null;
		const upTo = state.playing ? state.stepIndex : state.done;
		for (let i = 0; i < Math.min(upTo, state.take.steps.length); i++) {
			if (!state.filmed.has(i)) continue;
			for (const x of acts(state.take.steps[i])) if (selection(x)) last = { x, failed: state.take.steps[i].status !== 'passed' };
		}
		return last && { ...last, asked: true, sentIn: 1, seen: true, seenIn: 1, fresh: 0 };
	}

	// The rows of what came back: a JSON array of objects, or one object.
	function rowsOf(m) {
		const object = (v) => !!v && typeof v === 'object' && !Array.isArray(v);
		try {
			const v = JSON.parse(m.body || '');
			return Array.isArray(v) ? v.filter(object) : object(v) ? [v] : [];
		} catch (e) {
			return [];
		}
	}

	// A value as a cell shows it, and what it is: in so many letters, more
	// where the table has everything of its rows (whole).
	function cell(v, most = 40) {
		if (v === null || v === undefined) return { is: 'null', text: 'null' };
		if (typeof v === 'number') return { is: 'number', text: String(v) };
		if (typeof v === 'boolean') return { is: 'bool', text: String(v) };
		const text = typeof v === 'string' ? v : JSON.stringify(v);
		// What is no text (a picture's bytes) is not shown as one.
		if (/[\u0000-\u0008\u000e-\u001f�]/.test(text)) return { is: 'null', text: 'bytes' };
		const line = text.replace(/\s+/g, ' ');
		return { is: typeof v === 'string' ? 'text' : 'json', text: line.length > most ? line.slice(0, most - 1) + '…' : line };
	}

	// What was asked, with the colors of what it is made of, and the columns
	// it asked by: "select parcels.holds where parcel_ref = PX-1 and day =
	// Friday".
	function asking(title) {
		const cut = title.indexOf(' where ');
		const head = cut < 0 ? title : title.slice(0, cut), verb = /^\S+/.exec(head)[0];
		let html = span('word', verb) + span('name', head.slice(verb.length));
		const by = [];
		if (cut >= 0) {
			html += span('word', ' where ');
			html += title.slice(cut + 7).split(' and ').map((part) => {
				const m = /^(\S+)( = | contains )(.*)$/.exec(part);
				if (!m) return span('value', part);
				by.push(m[1]);
				return span('column', m[1]) + span('sign', m[2]) + span('value', m[3]);
			}).join(span('word', ' and '));
		}
		return { html, by };
	}

	axxStage.scene('table', {
		// With the diagram, where the look has a camera: there while a
		// selection plays, and then alone, in place of what else stands with
		// the diagram.
		standsWith: 'diagram',
		there: (state) => selection(state.now.exchange),
		alone: true,
		mount(el) {
			el.innerHTML = '<div class="tb pane"><div class="tb-bar pane-bar"><i></i><i></i><i></i><span class="tb-peer pane-tab"></span><b class="tb-count pane-note"></b></div>' +
				'<div class="tb-ask"></div><div class="tb-body"><table class="tb-grid"><thead></thead><tbody></tbody></table></div></div>';
		},
		render(el, state) {
			const s = shownAt(state), win = el.querySelector('.tb');
			win.hidden = !s || !s.asked;
			if (win.hidden) return;
			const x = s.x, rows = s.seen ? rowsOf(x.seen) : [];
			const key = x.peer + '|' + (x.sent ? x.sent.title : '') + '|' + (s.seen ? x.seen.title + (x.seen.body || '').length : '');
			if (win.dataset.key !== key) {
				win.dataset.key = key;
				const ask = x.sent ? asking(x.sent.title) : { html: '', by: [] };
				el.querySelector('.tb-peer').textContent = x.peer;
				el.querySelector('.tb-ask').innerHTML = ask.html;
				// A column for everything a row has, in the order the rows have them.
				const columns = [...new Set(rows.flatMap((r) => Object.keys(r)))];
				const by = (c) => (ask.by.includes(c) ? ' tb-by' : '');
				el.querySelector('thead').innerHTML = columns.length ? '<tr><th class="tb-no"></th>' + columns.map((c) => '<th>' + escape(c) + '</th>').join('') + '<th class="tb-rest"></th></tr>' : '';
				// Before an audience a cell has more of its value, and the rows
				// scroll, down and across.
				const whole = axxStage.whole(el);
				let body = rows.map((r, i) => '<tr><td class="tb-no">' + (i + 1) + '</td>' + columns.map((c) => {
					const v = cell(r[c], whole ? 240 : 40);
					return '<td class="tb-' + v.is + by(c) + '">' + escape(v.text) + '</td>';
				}).join('') + '<td class="tb-rest"></td></tr>').join('');
				// More came back than the take has: it says how many.
				const all = /^(\d+) /.exec(s.seen ? x.seen.title : '');
				if (all && Number(all[1]) > rows.length && rows.length) body += '<tr class="tb-more"><td class="tb-no">…</td><td colspan="' + (columns.length + 1) + '">' + (Number(all[1]) - rows.length) + ' more</td></tr>';
				el.querySelector('tbody').innerHTML = body;
				if (whole) axxStage.scrolls(el.querySelector('.tb-body'));
			}
			const count = el.querySelector('.tb-count');
			count.textContent = s.seen ? x.seen.title : '';
			count.classList.toggle('failed', s.failed);
			el.querySelector('.tb-body').hidden = !rows.length;
			// The window comes as what was asked does, and the rows as they
			// came back, one after another.
			win.style.cssText = s.sentIn < 0.999 ? 'opacity:' + s.sentIn.toFixed(3) + ';transform:translateY(' + ((1 - s.sentIn) * 3.2).toFixed(3) + 'vmin)' : '';
			const lines = el.querySelectorAll('tbody tr');
			lines.forEach((tr, i) => {
				const come = clamp(s.seenIn * (lines.length + 1) - i);
				tr.style.cssText = (come < 0.999 ? 'opacity:' + come.toFixed(3) + ';' : '') + (s.fresh > 0.004 ? '--fresh:' + s.fresh.toFixed(2) : '');
			});
		},
	});
})();
