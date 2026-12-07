// The queue: what a step published to a topic or a queue, and what it found
// there, as a client of a broker shows it: the records in their order, one
// beside another, and the one the step is about with its key, where it is
// (its partition, its offset) and its payload. An event the scenario
// published and then found there is one record: it is marked as read.
//
// It is a module of the stage like the terminal and the table: a scene of a
// name of its own, [show queue], that draws from the state of a moment. In a
// look with a camera it also comes with the diagram, in place of the two
// windows that say what was sent and what came back, while what plays is a
// record (standsWith, there, alone). It shows what any pack says of a topic,
// a queue, a stream, a subject or an exchange (core.Exchange's kind).
(() => {
	const { acts, escape, pretty, colour, languageOf } = axxStage;
	const clamp = (x) => Math.max(0, Math.min(1, x));

	// What carries records: a step published one there, or found one.
	const carries = (x) => !!x && /^(topic|queue|stream|subject|exchange)$/.test(x.kind) && !!(x.sent || x.seen);

	// The records of what a moment shows: of the topic the exchange that
	// plays is of, or of the last one a step the video has shown was of; each
	// in the order the steps said it, and the one that plays with how far it
	// has come.
	function shownAt(state) {
		const now = state.now, take = state.take;
		const said = [];
		const upTo = state.playing ? state.stepIndex : state.done;
		for (let i = 0; i < Math.min(upTo, take.steps.length); i++) {
			if (!state.filmed.has(i)) continue;
			for (const x of acts(take.steps[i])) if (carries(x)) said.push({ x, failed: take.steps[i].status !== 'passed' });
		}
		// Of the step that plays: what it said until now.
		const playing = state.playing && !now.over && carries(now.exchange) ? now.exchange : null;
		if (state.playing && !now.over && now.step === state.stepIndex) {
			for (const x of now.list.slice(0, now.list.indexOf(now.exchange) + 1)) if (carries(x)) said.push({ x, failed: !!now.failed });
		}
		if (!said.length) return null;
		const peer = (playing || said[said.length - 1].x).peer;
		const records = [];
		for (const { x, failed } of said) {
			if (x.peer !== peer) continue;
			const m = x.sent || x.seen, parts = (m.title || '').split(', ');
			const come = x === playing ? (x.sent ? now.sentIn : now.seenIn) : 1;
			if (x === playing && come <= 0) continue;
			const rec = { key: parts[0], where: parts.slice(1), message: m, sent: !!x.sent, read: !x.sent, come, plays: x === playing, failed };
			// An event the scenario published and then found is one record.
			const same = !x.sent && records.find((r) => r.sent && !r.read && r.key === rec.key && (r.message.body || '') === (m.body || ''));
			if (same) Object.assign(same, { read: true, where: rec.where, reads: come, plays: x === playing });
			else records.push(rec);
		}
		const kind = (playing || said[said.length - 1].x).kind;
		return { peer, kind, records };
	}

	// A record's offset, where what it says of its place has one.
	const offsetOf = (rec) => { const at = rec.where.find((w) => /^offset /.test(w)); return at ? at.slice(7) : ''; };

	axxStage.scene('queue', {
		// With the diagram, where the look has a camera: there while a record
		// plays, and then alone, in place of what else stands with the diagram.
		standsWith: 'diagram',
		there: (state) => carries(state.now.exchange),
		alone: true,
		mount(el) {
			el.innerHTML = '<div class="qu pane"><div class="qu-bar pane-bar"><i></i><i></i><i></i><span class="qu-peer pane-tab"></span><em class="qu-kind pane-path"></em><b class="qu-count pane-note"></b></div>' +
				'<div class="qu-lane"></div><div class="qu-about"></div><pre class="qu-body"></pre></div>';
		},
		render(el, state) {
			const s = shownAt(state), win = el.querySelector('.qu');
			win.hidden = !s || !s.records.length;
			if (win.hidden) return;
			// The record the moment is about: the one that plays, or the last.
			const about = s.records.find((r) => r.plays) || s.records[s.records.length - 1];
			// Under the diagram it has room for a few lines of a payload; alone,
			// for many.
			const lines = el.dataset.with ? (axxStage.tall(el) ? axxStage.lines(el, win, 20, 1.9, 4, 30) : 4) : 14;
			const key = lines + '|' + s.peer + '|' + s.records.map((r) => r.key + (r.sent ? 's' : '') + (r.read ? 'r' : '') + r.where.join()).join('|') + '|' + s.records.indexOf(about);
			if (win.dataset.key !== key) {
				win.dataset.key = key;
				el.querySelector('.qu-peer').textContent = s.peer;
				el.querySelector('.qu-kind').textContent = s.kind;
				el.querySelector('.qu-count').textContent = s.records.length === 1 ? '1 record' : s.records.length + ' records';
				// The last of them, in their order: a lane has room for so many.
				const room = 7, from = Math.max(0, s.records.length - room);
				el.querySelector('.qu-lane').innerHTML = (from ? '<div class="qu-more">' + from + ' more</div>' : '') + s.records.slice(from).map((r, i) =>
					'<div class="qu-cell' + (r.sent ? ' sent' : '') + (r.read ? ' read' : '') + (r === about ? ' about' : '') + '" data-n="' + (from + i) + '">' +
					'<b>' + escape(offsetOf(r) || (r.sent ? 'new' : String(from + i + 1))) + '</b><span>' + escape(r.key) + '</span></div>').join('') + '<div class="qu-end"></div>';
				const how = about.sent ? (about.read ? 'published, and found on the ' + s.kind : 'published') : 'found on the ' + s.kind;
				el.querySelector('.qu-about').innerHTML = '<b>' + escape(about.key) + '</b>' + about.where.map((w) => '<span>' + escape(w) + '</span>').join('') +
					'<em class="' + (about.read ? 'read' : 'sent') + '">' + escape(how) + '</em>';
				// Before an audience the payload is all there, and scrolls.
				const whole = axxStage.whole(el), cut = pretty(about.message, lines, 76), body = whole ? pretty(about.message, Infinity, Infinity) : cut;
				el.querySelector('.qu-body').innerHTML = colour(body, languageOf('', about.message.mediaType, body));
				el.querySelector('.qu-body').hidden = !body;
				if (whole && body) axxStage.scrolls(el.querySelector('.qu-body'), cut.split('\n').length);
			}
			el.querySelector('.qu-count').classList.toggle('failed', !!about.failed);
			// A record comes onto the lane from its end, and one that is read
			// is marked as it is found.
			for (const cell of el.querySelectorAll('.qu-cell')) {
				const r = s.records[Number(cell.dataset.n)], come = clamp(r.come), reads = r.reads === undefined ? 1 : clamp(r.reads);
				cell.style.cssText = (come < 0.999 ? 'opacity:' + come.toFixed(3) + ';transform:translateX(' + ((1 - come) * 4).toFixed(3) + 'vmin);' : '') + (r.read ? '--reads:' + reads.toFixed(3) : '');
			}
			const shows = clamp(about.reads === undefined ? about.come : Math.max(about.reads, about.sent ? 1 : 0));
			const first = s.records.length === 1 ? clamp(s.records[0].come) : 1;
			win.style.cssText = first < 0.999 ? 'opacity:' + first.toFixed(3) + ';transform:translateY(' + ((1 - first) * 3.2).toFixed(3) + 'vmin)' : '';
			el.querySelector('.qu-about em').style.opacity = about.read && about.sent ? shows.toFixed(3) : '';
		},
	});
})();
