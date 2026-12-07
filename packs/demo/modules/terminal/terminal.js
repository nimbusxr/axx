// The terminal: a demo's steps as someone would type them. A command a step
// ran is that command, typed out, with what it printed. A request is the
// curl command that makes it, and what came back is what curl would print;
// what the scenario found in a database or a topic is a line that says where,
// and what was there.
//
// It is a module of the stage like any other, and the example of one: a scene
// registered under a name of its own, [show terminal], that draws what the
// stage says is happening (state.now) and what happened before. Nothing here
// keeps a clock: the picture of a moment is made from the state of that
// moment, so the video can ask for any moment in any order.
(() => {
	const { acts, escape, pretty, colour, languageOf } = axxStage;

	// An exchange as a command, in lines.
	function command(x) {
		// A command a step ran: as it ran.
		if (x.kind === 'command' && x.sent) return [x.sent.title];
		const request = x.sent && /^([A-Z]+) (\S+)$/.exec(x.sent.title);
		if (x.kind === 'service' && request && !x.from) {
			const [, method, path] = request;
			const lines = ['curl ' + (method === 'GET' ? '' : '-X ' + method + ' ') + quote((x.address || 'http://' + x.peer) + path)];
			if (x.sent.body) {
				lines.push("-H 'Content-Type: " + (x.sent.mediaType || 'application/json').split(';')[0] + "'");
				lines.push('-d ' + quote(compact(x.sent.body)));
			}
			return lines.map((l, i) => (i ? '    ' : '') + l + (i < lines.length - 1 ? ' \\' : ''));
		}
		// What the scenario looked at, or a call a mock received: a remark.
		const where = x.from ? (x.from === 'system' ? '' : x.from + ' → ') + x.peer : x.peer;
		return ['# ' + where + (x.sent ? ': ' + x.sent.title : '')];
	}
	const quote = (s) => "'" + String(s).replace(/'/g, "'\\''") + "'";
	function compact(body) {
		let text = body;
		try { text = JSON.stringify(JSON.parse(body)); } catch (e) { text = body.replace(/\s+/g, ' '); }
		return text.length > 160 ? text.slice(0, 159) + '…' : text;
	}

	// What came back, in lines, each with what it is: the status, the body, a
	// failure, or a cue of a demo's file, which a demo of demos shows.
	function answer(x, failed) {
		if (!x.seen) return [];
		const line = (text, is, language) => ({ text, is, language });
		if (x.kind === 'command') {
			// What it printed, and how it ended where that was not well.
			const body = x.seen.body || '', language = languageOf('', x.seen.mediaType === 'text/plain' ? '' : x.seen.mediaType, body) || 'output';
			const out = (body ? body.split('\n') : []).map((l) => (/^\s*#\s*demo:/.test(l) ? line(l, 'cue') : line(l, 'body', language)));
			if (x.seen.title !== 'exit code 0') out.push(line(x.seen.title, 'failed'));
			return out;
		}
		const first = x.kind === 'service' && /^\d{3}\b/.test(x.seen.title) ? 'HTTP/1.1 ' + x.seen.title : x.seen.title;
		const body = pretty(x.seen, 8, 72);
		const language = languageOf('', x.seen.mediaType, body);
		return [line(first, failed ? 'failed' : 'status')].concat(body ? body.split('\n').map((l) => line(l, 'body', language)) : []);
	}

	// When what an exchange printed comes into the picture: its step's
	// time, from its lead, as the stage plays its exchanges one after
	// another, each answering once it is sent (stage.js, happening).
	function printedAt(state, i, x) {
		const segs = state.timeline.segments.filter((s) => s.kind === 'step' && s.step === i);
		if (!segs.length) return state.t;
		const start = segs[0].start + (segs[0].lead || 0), span = segs[segs.length - 1].end - start;
		const list = acts(state.take.steps[i]), k = Math.max(0, list.indexOf(x));
		return start + (span * (k + (x.sent ? 0.62 : 0.36))) / list.length;
	}

	axxStage.scene('terminal', {
		mount(el, state) {
			el.innerHTML = '<div class="term pane"><div class="term-bar pane-bar"><i></i><i></i><i></i><span class="pane-tab"></span></div><div class="term-body"><pre class="term-lines"></pre></div></div>';
			el.querySelector('.term-bar span').textContent = state.theme.caller || 'demo';
		},
		render(el, state) {
			const take = state.take, now = state.now;
			const out = [];
			let lastBlock = 0; // how many lines the last command and what it printed take
			let blockFrom = 0, blockAt = null; // where it starts in the lines, and when what it printed shows
			const prompt = '<span class="t-prompt">$</span> ';
			// A line of a command, as far as it shows: a remark is one, and
			// anything else has a shell's colors.
			const said = (shown, line) => line.startsWith('#') ? '<span class="t-remark">' + escape(shown) + '</span>' : '<span class="t-command">' + colour(shown, 'shell') + '</span>';
			const typed = (lines, chars, done) => {
				// The command as far as it is typed, with the cursor after it
				// until what it printed is under it.
				let left = chars;
				lines.forEach((line, i) => {
					if (left <= 0 && i > 0) return;
					const shown = line.slice(0, Math.max(0, left));
					left -= line.length;
					const cursor = left <= 0 && !done ? '<span class="t-cursor"> </span>' : '';
					out.push((i ? '' : prompt) + said(shown, line) + cursor);
				});
			};
			const whole = (lines) => lines.forEach((line, i) => out.push((i ? '' : prompt) + said(line, line)));
			// What it printed has the colors of what it is (JSON, say), a line
			// at a time: a line stands for itself in a terminal.
			const printed = (x, failed) => answer(x, failed).forEach((l) => out.push('<span class="t-' + l.is + '">' + (l.language ? colour(l.text, l.language) : escape(l.text)) + '</span>'));
			// Every step the video has shown, in order: what was typed, and what
			// came back; then the exchange that plays, as far as it has got.
			for (const seg of state.timeline.segments) {
				if (seg.kind !== 'step' || seg.start > state.t) continue;
				// A terminal has what happened while it was on: what a step did
				// on another surface (a file read in the editor) is not in it.
				if (seg.show && seg.show.length && !seg.show.includes('terminal')) continue;
				const step = take.steps[seg.step];
				for (const x of acts(step)) {
					const from = out.length;
					if (x === now.exchange && !now.over) {
						const lines = command(x), length = lines.reduce((n, l) => n + l.length, 0);
						// Typed while the exchange goes out; what came back when it shows.
						typed(lines, x.sent ? Math.ceil(length * Math.min(1, now.phase / 0.3)) : length, !!now.seen);
						if (now.seen) printed(x, now.failed);
						lastBlock = out.length - from;
						blockFrom = from;
						blockAt = now.seen ? printedAt(state, seg.step, x) : null;
						break;
					}
					// One whose time has not come within the step that plays.
					if (seg.step === now.step && !now.over && now.list.indexOf(x) > now.list.indexOf(now.exchange)) break;
					whole(command(x));
					// What came back, unless it is still held for the step after.
					if (x !== now.kept || now.answered) printed(x, step.status !== 'passed');
					lastBlock = out.length - from;
					blockFrom = from;
					blockAt = printedAt(state, seg.step, x);
					out.push('');
				}
			}
			if (!out.length || out[out.length - 1] === '') out.push(prompt + '<span class="t-cursor"> </span>');
			// The last lines: a terminal scrolls. Where the last thing printed
			// is long (a file), its letters are smaller, so that more of it
			// shows.
			const small = lastBlock > 20;
			el.querySelector('.term').classList.toggle('dense', small);
			const rows = small ? 34 : 22;
			let shown = out.slice(-rows), first = -1;
			// What a command printed past a screen shows a page at a time, each
			// for the pace's page seconds (the cut holds the step for them),
			// from its first: a terminal paged through, rather than its end.
			const page = state.timeline.page || 0;
			if (page > 0 && lastBlock > rows && blockAt !== null) {
				// The last page is the terminal's last lines, as before: a whole
				// screen, never a few lines at the bottom of an empty one.
				const pages = Math.ceil(lastBlock / rows);
				const k = Math.max(0, Math.min(pages - 1, Math.floor((state.t - blockAt) / page)));
				if (k < pages - 1) { first = blockFrom + k * rows; shown = out.slice(first, first + rows); }
			}
			const lines = el.querySelector('.term-lines');
			if (!axxStage.whole(el)) { lines.innerHTML = shown.join('\n'); return; }
			// Before an audience the terminal has every line, and scrolls back:
			// it shows its last lines, or the page it is at, each time it has
			// another line or another page, and stays where it is scrolled to
			// until then.
			const html = out.map((l) => '<span class="t-line">' + (l || ' ') + '</span>').join('');
			if (el._lines !== html) { el._lines = html; lines.innerHTML = html; }
			const at = out.length + '|' + first;
			if (el._at !== at) { el._at = at; axxStage.scrolls(el.querySelector('.term-body'), null, first < 0 ? 'end' : lines.children[first]); }
		},
	});
})();
