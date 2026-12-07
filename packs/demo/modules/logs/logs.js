// The logs: what a step looked for in a log and found there, as someone who
// searches a log sees it: what was searched for, and the log's lines round
// the entry that was found, the entry marked.
//
// It is a module of the stage like the terminal and the table: a scene of a
// name of its own, [show logs], that draws from the state of a moment. In a
// look with a camera it also comes with the diagram, in place of the two
// windows that say what was sent and what came back, while what plays is a
// look at a log (standsWith, there, alone). It shows what any pack says of a
// log (core.Exchange's kind): the logs pack's entries, and the logs of a
// trace.
(() => {
	const { acts, escape, colourLines } = axxStage;
	const clamp = (x) => Math.max(0, Math.min(1, x));

	const looks = (x) => !!x && x.kind === 'log' && !!x.sent;

	// The look at a log a moment shows: the one that plays, with how far it
	// has come, or the last one a step the video has shown made, whole.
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

	// What was searched for: what a step's words say of it, and the pattern
	// or the conditions themselves.
	function searched(title) {
		const m = /^(.*? (?:matching|where)) (.*)$/.exec(title);
		return m ? '<span class="lg-what">' + escape(m[1]) + '</span> <span class="lg-pattern">' + escape(m[2]) + '</span>' : '<span class="lg-pattern">' + escape(title) + '</span>';
	}

	axxStage.scene('logs', {
		// With the diagram, where the look has a camera: there while a look at
		// a log plays, and then alone, in place of what else stands with the
		// diagram.
		standsWith: 'diagram',
		there: (state) => looks(state.now.exchange),
		alone: true,
		mount(el) {
			el.innerHTML = '<div class="lg pane"><div class="lg-bar pane-bar"><i></i><i></i><i></i><span class="lg-peer pane-tab"></span><em class="pane-path">log</em><b class="lg-count pane-note"></b></div>' +
				'<div class="lg-ask"></div><div class="lg-lines"></div></div>';
		},
		render(el, state) {
			const s = shownAt(state), win = el.querySelector('.lg');
			win.hidden = !s || !s.asked;
			if (win.hidden) return;
			const x = s.x, seen = s.seen ? x.seen : null;
			// Under the diagram it has room for a few of the log's lines; alone,
			// for many.
			const room = el.dataset.with ? (axxStage.tall(el) ? axxStage.lines(el, win, 11, 2.1, 5, 24) : 5) : 16;
			const key = room + '|' + x.peer + '|' + x.sent.title + '|' + (seen ? seen.title + (seen.body || '').length : '');
			if (win.dataset.key !== key) {
				win.dataset.key = key;
				el.querySelector('.lg-peer').textContent = x.peer;
				el.querySelector('.lg-ask').innerHTML = searched(x.sent.title);
				let lines = seen ? (seen.body || seen.title || '').split('\n') : [];
				// The entry is the line the step names: where it names none of
				// them (a count's lines are all entries), every line is one.
				let found = lines.map((l) => l === seen.title);
				if (!found.includes(true)) found = lines.map(() => true);
				// The entry and the lines before it, where there are more lines
				// than room.
				const at = found.indexOf(true), from = Math.max(0, Math.min(at - (room - 2), lines.length - room));
				const colored = seen ? colourLines(lines.join('\n'), 'log') : [];
				// Before an audience all of the log's lines are there, and
				// scroll: it shows the same ones first.
				const whole = axxStage.whole(el), first = whole ? 0 : from, list = el.querySelector('.lg-lines');
				list.innerHTML = lines.slice(first, whole ? lines.length : from + room).map((_, i) =>
					'<div class="lg-line' + (found[first + i] ? ' found' : '') + '"><i></i><span>' + (colored[first + i] || ' ') + '</span></div>').join('');
				list.dataset.from = String(from - first);
				if (whole) axxStage.scrolls(list, room, list.children[from] || null);
				el.querySelector('.lg-count').textContent = seen ? (found.every(Boolean) && lines.length > 1 ? seen.title : 'found') : '';
			}
			el.querySelector('.lg-count').classList.toggle('failed', s.failed);
			el.querySelector('.lg-count').style.opacity = clamp(s.seenIn).toFixed(3);
			el.querySelector('.lg-lines').hidden = !seen;
			// The window comes as what was searched for does, the log's lines as
			// they were read, and the entry is marked last.
			win.style.cssText = s.sentIn < 0.999 ? 'opacity:' + s.sentIn.toFixed(3) + ';transform:translateY(' + ((1 - s.sentIn) * 3.2).toFixed(3) + 'vmin)' : '';
			// The lines that show first come one after another; those above
			// them are there with the first, and those under them with the last.
			const lines = el.querySelectorAll('.lg-line'), from = Number(el.querySelector('.lg-lines').dataset.from) || 0, count = Math.min(lines.length - from, room);
			lines.forEach((line, i) => {
				const come = clamp(s.seenIn * (count + 2) - Math.max(0, Math.min(i - from, count - 1))), marked = clamp(s.seenIn * 3 - 2);
				line.style.cssText = (come < 0.999 ? 'opacity:' + come.toFixed(3) + ';' : '') + (line.classList.contains('found') ? '--found:' + marked.toFixed(3) : '');
			});
		},
	});
})();
