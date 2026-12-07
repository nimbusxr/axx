// The API call: a request a step made and what came back, as an API client
// shows them: the method and the address in a line with the status, and
// under it what was sent and what came back, side by side. What a step sent
// that is no request with a method (a call of another protocol) has the same
// window, with what was sent in the line.
//
// It is a module of the stage like the terminal, which shows the same call
// as a curl command: a scene of a name of its own, [show api], that draws
// from the state of a moment. In a look with a camera it also comes with the
// diagram, under it, at every step that sent something or got something
// back, unless another window has that step's (the table, the queue, the
// logs, the trace, which stand alone). What shows of a call and when (what
// was sent, then what came back; a response that is held for the step
// after) is the stage's to say (state.now), as for every scene.
(() => {
	const { acts, escape, pretty, colour, languageOf } = axxStage;
	const clamp = (x) => Math.max(0, Math.min(1, x));

	// A call: a request with a method and a path.
	const request = (x) => (x && x.sent ? /^([A-Z]+) (\S+)/.exec(x.sent.title) : null);

	// The call a moment shows: the one that plays, with how far it has come,
	// or the last one a step the video has shown made, whole. With the
	// diagram (standing) it is whatever the stage shows now, a request or
	// not.
	function shownAt(state, standing) {
		const now = state.now, x = now.exchange;
		if (standing) return x && (x.sent || x.seen) ? { x, sent: !!(now.sent || now.seen), sentIn: now.sent ? now.sentIn : now.seenIn, seen: !!now.seen, seenIn: now.seenIn, failed: !!now.failed } : null;
		if (request(now.exchange)) return { x: now.exchange, sent: !!now.sent, sentIn: now.sentIn, seen: !!now.seen, seenIn: now.seenIn, failed: !!now.failed };
		// The last call the scenario itself made, before one a mock got from
		// the system.
		let last = null;
		const upTo = state.playing ? state.stepIndex : state.done;
		for (let i = 0; i < Math.min(upTo, state.take.steps.length); i++) {
			if (!state.filmed.has(i)) continue;
			for (const x of acts(state.take.steps[i])) if (request(x) && (!x.from || !last || last.x.from)) last = { x, failed: state.take.steps[i].status !== 'passed' };
		}
		// What came back of a call that is held shows when the stage says so.
		return last && { ...last, sent: true, sentIn: 1, seen: !!last.x.seen && (last.x !== now.kept || now.answered), seenIn: 1 };
	}

	// A body in so many lines, or, where the window has everything (whole),
	// all of it.
	const body = (m, lines, whole) => {
		const text = whole ? pretty(m, Infinity, Infinity) : pretty(m, lines, 58);
		return text ? colour(text, languageOf('', m.mediaType, text)) : '<span class="ap-none">no body</span>';
	};
	// How many lines a body has in so many: its own, or those and a line
	// that says it goes on.
	const high = (m, lines) => (m && m.body ? pretty(m, lines, 58).split('\n').length : 1);

	axxStage.scene('api', {
		// With the diagram, where the look has a camera: there at a step that
		// sent something or got something back.
		standsWith: 'diagram',
		there: (state) => !!state.now.exchange && !!(state.now.exchange.sent || state.now.exchange.seen),
		mount(el) {
			el.innerHTML = '<div class="ap pane"><div class="ap-bar pane-bar"><i></i><i></i><i></i><span class="ap-peer pane-tab"></span></div>' +
				'<div class="ap-line"><b class="ap-method"></b><span class="ap-address"></span><em class="ap-status"></em></div>' +
				'<div class="ap-panes"><div class="ap-pane ap-sent"><h6>Request</h6><pre></pre></div><div class="ap-pane ap-seen"><h6>Response</h6><pre></pre></div></div></div>';
		},
		render(el, state) {
			// Pulled forward, it shows what it showed where it stood.
			const s = shownAt(state, !!el.dataset.with || el.dataset.forward === 'with'), win = el.querySelector('.ap');
			win.hidden = !s || !s.sent;
			if (win.hidden) return;
			// A request has a method and a path; what is none has what was sent
			// in their place.
			const x = s.x, [, method, path] = request(x) || [null, '', x.sent ? x.sent.title : ''];
			// Under the diagram, and beside another surface, it has room for
			// fewer lines; in an upright video there is more room under the
			// diagram.
			let lines = el.dataset.with ? 5 : el.dataset.slot === 'half' ? 10 : 14, back = lines;
			if (axxStage.tall(el) && el.dataset.with) {
				// There the two are one over the other, in the room the window
				// has: what was sent has what it needs of it, up to a half, and
				// what came back the rest.
				const room = axxStage.lines(el, win, 16, 1.9, 6, 40);
				const needs = x.sent && x.sent.body ? pretty(x.sent).split('\n').length : 1;
				lines = Math.max(3, Math.min(needs, Math.floor(room / 2)));
				back = Math.max(3, room - lines);
			} else if (axxStage.upright()) {
				lines = back = el.dataset.slot === 'half' ? 9 : 16;
			}
			// Before an audience each side has all of its body, and scrolls.
			const whole = axxStage.whole(el);
			const key = lines + '|' + back + '|' + x.peer + '|' + (x.sent ? x.sent.title + '|' + (x.sent.body || '').length : '') + '|' + (s.seen ? x.seen.title + (x.seen.body || '').length : '');
			if (win.dataset.key !== key) {
				win.dataset.key = key;
				// Who made the call, where it was not the scenario: a call a mock
				// got came from the system.
				el.querySelector('.ap-peer').textContent = (x.from ? (x.from === 'system' ? 'the system' : x.from) + ' → ' : '') + x.peer;
				const m = el.querySelector('.ap-method');
				m.textContent = method;
				m.dataset.method = method;
				m.hidden = !method;
				el.querySelector('.ap-address').innerHTML = (method ? '<span>' + escape((x.address || '').replace(/\/$/, '')) + '</span>' : '') + escape(path);
				el.querySelector('.ap-sent pre').innerHTML = x.sent ? body(x.sent, lines, whole) : '<span class="ap-none">nothing sent</span>';
				if (whole) axxStage.scrolls(el.querySelector('.ap-sent pre'), high(x.sent, lines));
				const status = el.querySelector('.ap-status');
				status.textContent = s.seen ? x.seen.title : '';
				// A status of 400 and over is an error, whatever the step made of it.
				status.classList.toggle('error', s.seen && /^[45]\d\d\b/.test(x.seen.title));
				el.querySelector('.ap-seen pre').innerHTML = s.seen ? body(x.seen, back, whole) : '';
				if (whole) axxStage.scrolls(el.querySelector('.ap-seen pre'), high(s.seen ? x.seen : null, back));
			}
			el.querySelector('.ap-status').classList.toggle('failed', s.failed);
			// The window comes as the request goes out, and the status and the
			// response as they come back.
			win.style.cssText = s.sentIn < 0.999 ? 'opacity:' + s.sentIn.toFixed(3) + ';transform:translateY(' + ((1 - s.sentIn) * 3.2).toFixed(3) + 'vmin)' : '';
			const came = s.seen ? clamp(s.seenIn) : 0;
			el.querySelector('.ap-status').style.opacity = came.toFixed(3);
			el.querySelector('.ap-seen').style.cssText = came < 0.999 ? 'opacity:' + (0.25 + 0.75 * came).toFixed(3) : '';
			const answer = el.querySelector('.ap-seen pre').style;
			answer.opacity = came < 0.999 ? came.toFixed(3) : '';
			answer.transform = came < 0.999 ? 'translateY(' + ((1 - came) * 1.4).toFixed(3) + 'vmin)' : '';
		},
	});
})();
