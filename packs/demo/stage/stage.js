// The stage: the one page that plays a demo. It is given a take (what a run
// did) and a timeline (what the video shows when), and draws the picture of
// any moment: seek(t). A video is the stage, moment after moment; a live show
// is the stage in a window, its moment moved by a presenter.
//
// What it draws is made of scenes. The pack's own are registered as a
// project's are: axxStage.scene("diagram", {...}) replaces the diagram.
(() => {
	const scenes = {};
	const handlers = {};
	let data = null;
	let mounted = {};
	let lastSegment = -1;
	// What changed() goes by: how many times a scene drew on a canvas, and
	// the picture's elements as they last were.
	let touched = 0;
	let last = null;
	// The surface the presenter pulled forward, and how far it has come
	// (view: its name and m, from 0 to 1), and the copy of it that shows
	// there (pulled).
	let view = null;
	let pulled = null;

	const emit = (name, detail) => (handlers[name] || []).forEach((fn) => fn(detail));

	// What a step did: each thing it sent or saw.
	const acts = (step) => (step.exchanges || []).filter((x) => x.sent || x.seen);
	// What the scenario looks at, rather than calls: what it finds there got
	// there by a line of the system's own.
	const looked = (kind) => ['database', 'topic', 'broker', 'mock', 'log', 'trace'].includes(kind);
	// What is no part of the system the scenario talks to, but a look at what
	// the system did: a log, a trace. A map of the system has no box for it.
	const beside = (kind) => ['log', 'trace'].includes(kind);

	// What is happening at a moment: the exchange that plays, how far along it
	// is, and what of it shows. Every scene draws from this, so that the video's
	// rules are the same on a diagram, in a terminal and in a project's own
	// scene: an exchange goes out, comes back, and stays to be read; a step
	// whose response is held ([hold response]) shows what it sent, and what
	// came back shows with the step after it.
	function happening(state) {
		const take = state.take, segs = state.timeline.segments;
		let hold = null;
		for (let i = state.segmentIndex; i >= 0; i--) {
			if (segs[i].kind !== 'step') continue;
			const here = i === state.segmentIndex;
			const after = segs.findIndex((s, j) => j > i && s.kind === 'step');
			// Before an audience the step after it has not run yet.
			const open = !!data.live && (data.live.mode === 'live' || data.live.mode === 'restarting');
			if (segs[i].holdResponse && (after >= 0 || open)) {
				hold = { step: segs[i].step, stage: here ? 'out' : 'waiting' };
			} else if (here) {
				// The step after a held one, when it sends nothing of its own.
				let before = -1;
				for (let j = i - 1; j >= 0 && before < 0; j--) if (segs[j].kind === 'step') before = j;
				if (before >= 0 && segs[before].holdResponse && !acts(state.step).length) hold = { step: segs[before].step, stage: 'reveal' };
			}
			break;
		}
		const held = hold ? acts(take.steps[hold.step]) : [];
		// The exchange whose answer is held: the step's last that was sent and answered.
		const kept = [...held].reverse().find((x) => x.sent && x.seen) || null;
		let now = null;
		if (state.playing && state.step) {
			const list = acts(state.step);
			if (list.length) {
				const at = Math.min(list.length - 1e-9, state.progress * list.length);
				const k = Math.floor(at);
				now = { exchange: list[k], phase: at - k, failed: state.step.status !== 'passed', list, step: state.stepIndex };
				// Out, and no further for now.
				if (hold && hold.stage === 'out' && list[k] === kept) now.phase *= 0.34;
			}
		}
		if (kept && hold.stage !== 'out') {
			// Waiting for the step after it, or, in that step, coming back.
			const phase = hold.stage === 'waiting' ? 0.34 : 0.36 + 0.64 * state.progress;
			now = { exchange: kept, phase, failed: take.steps[hold.step].status !== 'passed', list: held, step: hold.step, held: hold.step };
		}
		if (!now) {
			// A step that sent nothing (a check of what came back) leaves the
			// last thing that was sent and seen on the stage: it is what the
			// step is about.
			// Of the steps the video showed: what a step did with the camera off
			// ([cut]) the audience never saw.
			const upTo = state.playing ? state.stepIndex : state.done - 1;
			for (let i = Math.min(upTo, take.steps.length - 1); i >= 0 && !now; i--) {
				if (!state.filmed.has(i)) continue;
				const list = acts(take.steps[i]);
				if (list.length) now = { exchange: list[list.length - 1], phase: 1, failed: take.steps[i].status !== 'passed', over: true, list, step: i };
			}
		}
		now = now || { exchange: null, phase: 0, list: [] };
		const x = now.exchange;
		now.kept = kept;
		now.answered = !kept || (hold.stage === 'reveal' && now.phase >= 0.62);
		// What the scenario found there, rather than asked for.
		now.found = !!x && (!!x.from || looked(x.kind));
		// What of the exchange shows by now.
		const back = now.found ? 0.38 : x && x.sent ? 0.62 : 0.36;
		now.sent = x && x.sent && (now.over || now.phase > 0.05) ? x.sent : null;
		now.seen = x && x.seen && (now.over || now.phase >= back) ? x.seen : null;
		// How far each has come into the picture, from 0 to 1: what shows it
		// has it come in over a moment, not all at once.
		const come = (from) => (now.over ? 1 : Math.max(0, Math.min(1, (now.phase - from) / 0.09)));
		now.sentIn = now.sent ? come(0.05) : 0;
		now.seenIn = now.seen ? come(back) : 0;
		return now;
	}

	// The card before a segment that stays over it a while: until its last
	// animation ends (until).
	function lingeringAt(tl, index, t) {
		for (let i = index - 1; i >= 0; i--) {
			const s = tl.segments[i];
			if (s.kind !== 'card') continue;
			return s.until > t ? s : null;
		}
		return null;
	}
	// The state of a moment: everything a scene draws from.
	function stateAt(t) {
		const tl = data.timeline;
		t = Math.max(0, Math.min(t, tl.duration));
		let index = -1;
		for (let i = 0; i < tl.segments.length; i++) {
			if (tl.segments[i].start <= t) index = i;
		}
		const seg = index >= 0 ? tl.segments[index] : { kind: 'hold', step: -1, start: 0, end: 0 };
		const playing = seg.kind === 'step';
		// A step the camera comes to waits for it (lead), and plays from then.
		const lead = playing ? seg.lead || 0 : 0, span = seg.end - seg.start - lead;
		const progress = playing && span > 0 ? Math.max(0, Math.min(1, (t - seg.start - lead) / span)) : 1;
		const subtitle = tl.subtitles.find((s) => s.start <= t && (t < s.end || s.end >= tl.duration));
		const state = {
			t, duration: tl.duration, segment: seg, segmentIndex: index,
			// step is the take's step that plays or was last played; done is how
			// many of the take's steps are over.
			step: seg.step >= 0 ? data.take.steps[seg.step] : null,
			stepIndex: seg.step,
			done: playing ? seg.step : seg.step + 1,
			playing, progress,
			// runTime is the moment of the run the picture is of, in the take's
			// seconds: a screen shows its picture of that moment.
			runTime: (seg.from || 0) + progress * ((seg.to || 0) - (seg.from || 0)),
			card: seg.kind === 'card' ? seg.text : null,
			// A card whose animations go on past its end, over what came after
			// it, until they end.
			lingering: seg.kind === 'card' ? null : lingeringAt(tl, index, t),
			subtitle: subtitle ? subtitle.text : null,
			show: seg.show && seg.show.length ? seg.show : ['diagram'],
			take: data.take, timeline: tl, theme: data.theme || {},
		};
		// The steps the video has shown by now: those with time of their own in it.
		state.filmed = new Set(tl.segments.filter((s) => s.kind === 'step' && s.start <= t).map((s) => s.step));
		state.now = happening(state);
		// Where the camera is, in a look that has one (camera.js).
		state.camera = S.camera ? S.camera.at(state, data) : null;
		return state;
	}

	function mount() {
		const root = document.getElementById('stage');
		root.innerHTML = '<div class="surfaces"></div><div class="ticker"></div><div class="subtitle"></div><div class="card"></div><div class="mark"></div>' +
			'<div class="forward" hidden><div class="forward-scrim"></div><b class="forward-back" title="Put it back (Esc)">×</b></div>';
		mounted = {};
		pulled = null;
		lastSegment = -1;
		const theme = data.theme || {};
		root.dataset.look = (data.timeline && data.timeline.look) || 'flat';
		// Dark or light: the stylesheet has the pack's colors for each, and a
		// project's own colors over either.
		document.documentElement.dataset.mode = theme.mode === 'light' ? 'light' : 'dark';
		for (const [k, v] of Object.entries(theme.colors || {})) root.style.setProperty('--' + k, v);
		if (theme.font) root.style.setProperty('--font', theme.font);
	}

	function surface(name, state) {
		const host = document.querySelector('#stage .surfaces');
		if (!mounted[name]) {
			const el = document.createElement('section');
			const scene = scenes[name] || scenes.missing;
			// A device's screen (a phone's, a tablet's, a folding phone's) is a
			// device, which the stylesheet lays out as one.
			el.className = 'surface surface-' + name + (scene.device ? ' surface-device' : '');
			host.appendChild(el);
			mounted[name] = { el, scene };
			if (scene.mount) scene.mount(el, state);
		}
		return mounted[name];
	}

	// What a surface draws, in the picture: its one window, where it is one
	// thing in a room larger than itself.
	function drawnOf(el) {
		let node = el;
		for (let depth = 0; depth < 3; depth++) {
			const kids = [...node.children].filter((k) => { const r = k.getBoundingClientRect(); return r.width > 0 && r.height > 0; });
			if (kids.length !== 1) break;
			node = kids[0];
		}
		return node.getBoundingClientRect();
	}
	// A surface pulled forward (S.view): the same scene, drawn once more in
	// a room as large as the picture, over the rest, which is dimmed. It
	// comes from where the surface stands, and goes back there. The camera
	// knows nothing of it: where everything stands stays as it is.
	function forward(root, state) {
		const layer = root.querySelector(':scope > .forward');
		const from = view && mounted[view.name];
		if (!from || from.el.hidden) {
			if (pulled) { pulled.el.remove(); pulled = null; }
			layer.hidden = true;
			return;
		}
		if (!pulled || pulled.name !== view.name) {
			if (pulled) pulled.el.remove();
			const el = document.createElement('section');
			el.className = 'surface surface-' + view.name + (from.scene.device ? ' surface-device' : '');
			// What it showed where it stood, it shows here: with another
			// surface it may have shown something else than by itself.
			el.dataset.forward = from.el.dataset.with ? 'with' : '';
			el.dataset.slot = 'solo';
			layer.appendChild(el);
			pulled = { name: view.name, el, scene: from.scene, fresh: true };
			if (pulled.scene.mount) pulled.scene.mount(el, state);
		}
		layer.hidden = false;
		const m = Math.max(0, Math.min(1, view.m)), e = m < 0.5 ? 4 * m * m * m : 1 - Math.pow(-2 * m + 2, 3) / 2;
		layer.style.setProperty('--come', e.toFixed(3));
		pulled.el.style.cssText = '';
		pulled.scene.render(pulled.el, state);
		if (pulled.fresh) {
			// What was scrolled where it stood shows from there here too: as
			// far into what it has.
			pulled.fresh = false;
			const here = [...pulled.el.querySelectorAll('[data-scroll]')];
			[...from.el.querySelectorAll('[data-scroll]')].forEach((was, i) => {
				const part = here[i];
				if (!part || !was._at || !was._at.by || was.scrollHeight < 1 || was.scrollWidth < 1) return;
				part._at = { left: was.scrollLeft / was.scrollWidth * part.scrollWidth, top: was.scrollTop / was.scrollHeight * part.scrollHeight, by: true };
			});
		}
		if (e >= 0.999) return;
		// On its way it is a picture of itself, as small as where it stood.
		const a = drawnOf(from.el), b = pulled.el.getBoundingClientRect();
		if (b.width < 1 || b.height < 1) return;
		const small = Math.max(0.12, Math.min(1, a.width / b.width, a.height / b.height * 1.6)), k = small + (1 - small) * e;
		const dx = (a.left + a.width / 2 - b.left - b.width / 2) * (1 - e), dy = (a.top + a.height / 2 - b.top - b.height / 2) * (1 - e);
		pulled.el.style.cssText = 'transform:translate(' + dx.toFixed(1) + 'px,' + dy.toFixed(1) + 'px) scale(' + k.toFixed(4) + ');opacity:' + Math.min(1, m / 0.55).toFixed(3);
	}

	// What has to be there before a picture is drawn: the take's pictures of
	// its screens, and what each scene makes ready (the diagrams, read).
	async function prepare(d) {
		// Where it is, for whoever waits for it: a stage that does not start
		// says what it was doing (film.go).
		S.starting = 'loading the pictures of its screens';
		if (S.preload) await S.preload(d.take, d.sizes);
		for (const [name, scene] of Object.entries(scenes)) {
			if (!scene.prepare) continue;
			S.starting = 'preparing the ' + name + ' scene';
			await scene.prepare(d);
		}
		S.starting = 'drawing its first picture';
		// What a cue shows is a surface some scene draws.
		const said = new Set();
		for (const seg of d.timeline.segments) {
			for (const name of seg.show || []) {
				if (scenes[name] || said.has(name)) continue;
				said.add(name);
				S.problems.push('[show ' + name + ']: no scene draws ' + name + ' (a script registers one with axxStage.scene("' + name + '", ...))');
			}
		}
	}

	const S = {
		// problems are what the stage could not make sense of in what it was
		// given: a video is not made of a stage that has any.
		problems: [],
		// scene registers what draws a surface ("diagram", "browser"), the
		// card or the subtitles: { mount(el, state), render(el, state) }.
		scene(name, def) { scenes[name] = def; },
		// on listens to what the playhead passes: "segment", "step",
		// "direction" (a project's own directions), "frame"; and "scroll",
		// when someone scrolled a part of a window (its part).
		on(name, fn) { (handlers[name] = handlers[name] || []).push(fn); },
		// load takes what the stage plays, and is done when its pictures are in.
		async load(d) {
			data = d;
			S.problems = [];
			mount();
			await prepare(d);
			S.seek(0);
		},
		// update takes what the stage plays as it grew: a show's take, as its
		// run goes on. The surfaces are made again when what the scenario
		// talks to changed.
		async update(d) {
			const key = (x) => JSON.stringify([x.take.peers, (x.live || {}).mode]);
			const again = !data || key(d) !== key(data);
			data = d;
			if (again) mount();
			await prepare(d);
		},
		// mark puts a word in the stage's corner, or takes it away.
		mark(word) { if (data) data.mark = word; },
		// what asks the stage's server for what it plays (demo.json), and asks
		// again where the network dropped the asking: a browser drops what is
		// on its way when the machine's networks change (Docker starting a
		// demo's services). It gives up after four tries, a second or so.
		async what() {
			for (let tries = 1; ; tries++) {
				try {
					const r = await fetch('demo.json', { cache: 'no-store' });
					if (!r.ok) throw new Error('demo.json: ' + r.status);
					return await r.json();
				} catch (e) {
					if (tries >= 4) throw e;
					await new Promise((done) => setTimeout(done, 300));
				}
			}
		},
		// slot tells a surface what room it has among those shown with it
		// ("solo", or "half" beside another) and what stands beside it: its
		// stylesheet goes by that.
		slot(el, name, shown) {
			el.dataset.slot = shown.length > 1 ? 'half' : 'solo';
			// Beside a device (a phone, a tablet, a folding phone), it is beside
			// a device too.
			const beside = shown.filter((n) => n !== name);
			if (beside.some((n) => scenes[n] && scenes[n].device)) beside.push('device');
			el.dataset.beside = beside.join(' ');
		},
		// touch says that the picture changed where the page's elements do not
		// show it: a scene that draws on a canvas calls it when it has drawn.
		touch() { touched++; },
		// upright reports whether the video is an upright one (a phone's): its
		// page is taller than it is wide, and has more room down it than a
		// wide video's.
		upright() { return innerHeight > innerWidth; },
		// tall reports whether a window that stands with a surface has room
		// down the page: under it in an upright video, or at its right in a
		// wide one (the camera says so on the window's surface: data-side).
		tall(el) { return innerHeight > innerWidth || !!el.dataset.side; },
		// lines is how many lines a window has room for in its surface: of
		// the surface's height, what is left after what the window always
		// has (taken), in lines of a height (each), both in the stage's unit
		// (a hundredth of the page's short side) as the window draws them.
		lines(el, win, taken, each, least, most) {
			const unit = Math.min(innerWidth, innerHeight) / 100 * (parseFloat(getComputedStyle(win).zoom) || 1);
			return Math.max(least, Math.min(most, Math.floor((el.clientHeight / unit - taken) / each)));
		},
		// changed reports whether the picture is another than when it was
		// last asked: a video has a frame for each picture that is.
		changed() {
			const now = touched + ' ' + document.getElementById('stage').outerHTML;
			const is = now !== last;
			last = now;
			return is;
		},
		// seek draws a moment. Before an audience the show's time stops at a
		// beat and waits for the presenter, but the room does not: around is
		// the time that goes on meanwhile, for what is only around the demo
		// (the wind behind it). A video has one time, and around is it.
		seek(t, around) {
			if (!data) return;
			const state = stateAt(t);
			state.around = around === undefined ? state.t : around;
			S.state = state;
			const root = document.getElementById('stage');
			// What shows, for a stylesheet: a phone is narrow, and what stands
			// beside it has the room it leaves. Said before anything is drawn,
			// as what a surface draws goes by where it stands (the hand that
			// works a phone is drawn where the phone is).
			root.dataset.surfaces = state.card ? '0' : String(state.show.length);
			root.dataset.show = state.card ? '' : state.show.join(' ');
			// With a camera, every surface stands where the camera sees it.
			if (state.camera) {
				S.camera.backdrop(root, state);
				S.camera.draw(root, state, mounted, surface);
			}
			// Without one, the surfaces the moment shows stand side by side, and
			// the others are hidden.
			if (!state.camera) for (const m of Object.values(mounted)) m.el.hidden = true;
			if (!state.camera && !state.card) {
				// Each stands where it does before any draws: what one draws goes
				// by where it stands, beside the others (the hand that works a
				// phone is drawn where the phone is).
				const shown = state.show.map((name) => [name, surface(name, state)]);
				for (const [name, m] of shown) {
					m.el.hidden = false;
					S.slot(m.el, name, state.show);
				}
				for (const [, m] of shown) m.scene.render(m.el, state);
			}
			(scenes.card || {}).render?.(root.querySelector('.card'), state);
			if (state.camera) S.camera.card(root, state);
			(scenes.subtitle || {}).render?.(root.querySelector('.subtitle'), state);
			(scenes.ticker || {}).render?.(root.querySelector('.ticker'), state);
			const mark = root.querySelector('.mark');
			mark.textContent = data.mark || '';
			mark.hidden = !data.mark;
			forward(root, state);
			// Each part that scrolls is where it is scrolled to, and says
			// where it has more than it shows, now that everything stands.
			for (const part of root.querySelectorAll('[data-scroll]')) { settle(part); more(part); }
			if (state.segmentIndex !== lastSegment) {
				const forward = state.segmentIndex > lastSegment;
				lastSegment = state.segmentIndex;
				emit('segment', state);
				if (forward && state.playing) {
					emit('step', state);
					for (const d of state.segment.directions || []) emit('direction', { ...d, state });
				}
			}
			emit('frame', state);
		},
		state: null,
	};
	window.axxStage = S;

	// stateAt is the state of a moment, without drawing it.
	S.stateAt = stateAt;
	// sceneOf is the scene that draws a surface, as it was registered.
	S.sceneOf = (name) => scenes[name] || null;
	// standing are the surfaces that stand with one, in a look with a camera:
	// those its scene names (with), and those whose scenes name it
	// (standsWith), which is how a module adds one.
	S.standing = (name) => {
		const named = (scenes[name] || {}).with || [];
		return [...named, ...Object.keys(scenes).filter((n) => scenes[n].standsWith === name && !named.includes(n))].filter((n) => scenes[n]);
	};

	// --- Before an audience the presenter looks into the picture: a window
	// has everything of what it shows, in parts that scroll, and a click
	// pulls a surface forward, as large as the picture (present.js).

	// view says which surface is pulled forward, by its name, and how far it
	// has come (m, from 0 to 1); nothing takes it back. The next picture
	// drawn has it.
	S.view = (v) => { view = v && v.name && v.m > 0 ? { name: v.name, m: v.m } : null; };
	// forward reports whether a surface is the one pulled forward: its
	// scene draws it there as anywhere, in a room as large as the picture.
	S.forward = (el) => el.dataset.forward !== undefined;
	// whole reports whether a surface shows everything it has, in parts that
	// scroll (scrolls), rather than the lines it has room for: in a show
	// before an audience, where the presenter can scroll it, and pulled
	// forward. A video shows what its room has, as ever.
	S.whole = (el) => (!!data && !!data.live) || S.forward(el);
	// Where a part that scrolls is scrolled to is the stage's to keep
	// (part._at): where its scene put it (from its start, from one of its
	// lines, from its end), or where someone scrolled it to. The camera lays
	// a surface out more than once for a picture, at more than one size, and
	// a browser moves what is scrolled as its size changes: so the stage puts
	// each part where it is to be once everything stands, picture after
	// picture, and takes only what follows someone's hand (a wheel, a
	// finger, a bar that is dragged) for scrolling.
	function settle(part) {
		const at = part._at;
		if (!at || part.clientHeight === 0) return;
		let left = at.left || 0, top = at.top || 0;
		if (at.end) top = part.scrollHeight;
		else if (at.of) {
			const line = at.of.children[at.line];
			top = line ? line.offsetTop - part.offsetTop - part.clientTop - at.over : 0;
		}
		left = Math.max(0, Math.min(left, part.scrollWidth - part.clientWidth));
		top = Math.max(0, Math.min(top, part.scrollHeight - part.clientHeight));
		if (Math.abs(part.scrollLeft - left) > 1) part.scrollLeft = left;
		if (Math.abs(part.scrollTop - top) > 1) part.scrollTop = top;
	}
	// more marks where a part that scrolls has more than it shows (down,
	// right, and up: "over" where its scene put it there, with its first
	// line whole, and "up" once someone scrolled it): the stylesheet fades it
	// out there.
	function more(part) {
		const sides = [];
		if (part.scrollTop > 1) sides.push(part._at && part._at.by ? 'up' : 'over');
		if (part.scrollTop + part.clientHeight < part.scrollHeight - 1) sides.push('down');
		if (part.scrollLeft + part.clientWidth < part.scrollWidth - 1) sides.push('right');
		const now = sides.join(' ');
		if (part.dataset.more !== now) part.dataset.more = now;
	}
	// highAs makes a part that scrolls as high as its lines (part._lines),
	// with what it has round them, where it stands; pulled forward it has
	// the room its window gives it. It gives back how to read the part's
	// own lengths.
	function highAs(part) {
		const cs = getComputedStyle(part), px = (k) => parseFloat(cs[k]) || 0, lines = part._lines;
		let high = '';
		if (!part.closest('[data-forward]') && lines !== undefined && lines !== null) {
			high = 'calc(' + (typeof lines === 'number' ? lines + 'lh' : lines) + ' + ' + (px('paddingTop') + px('paddingBottom') + px('borderTopWidth') + px('borderBottomWidth')).toFixed(2) + 'px)';
		}
		if (part.dataset.high !== high) { part.dataset.high = high; part.style.maxHeight = high; }
		return px;
	}
	// What a part has round its lines is so much of the window: in a window
	// that changed size, each part is as high as its lines again.
	addEventListener('resize', () => { for (const part of document.querySelectorAll('#stage [data-scroll]')) highAs(part); });
	// scrolls says that a part of a window scrolls: a scene calls it when it
	// has put everything into the part (whole). Where the window stands the
	// part is as high as so many of its lines (lines: a number, or a CSS
	// length), which is what a video shows of it; pulled forward it has the
	// room its window gives it. It shows from its start, from one of the
	// lines in it (from: an element, which then is its first line under what
	// the part has round its lines), or from its end ("end"), until someone
	// scrolls it or its scene says so again.
	S.scrolls = (part, lines, from) => {
		part.dataset.scroll = '';
		part._lines = lines;
		const px = highAs(part);
		// A line is kept as which of its parent's it is: a scene may write
		// its lines anew.
		part._at = from === 'end' ? { end: true } : from && from.parentElement ? { of: from.parentElement, line: [...from.parentElement.children].indexOf(from), over: px('paddingTop') } : { left: 0, top: 0 };
	};
	// scrollTo scrolls a part to a place, as someone's scrolling of it that
	// nobody is told of: where the show's other page was scrolled to.
	S.scrollTo = (part, left, top) => {
		part._at = { left, top, by: true };
		settle(part);
	};
	// scrollBy scrolls a part by so much, as someone's hand does: for what
	// takes a wheel that is not over the part itself.
	S.scrollBy = (part, left, top) => {
		part._hand = performance.now();
		part.scrollBy(left, top);
	};
	// Someone's hand on a part that scrolls: a wheel, a finger, a pointer
	// that is down (on its bar). What it scrolls in the moments after is
	// that someone's scrolling, which whoever listens is told ("scroll").
	// held is the part a pointer went down on, until it is up again: a bar
	// that is dragged says nothing while it is.
	let held = null;
	const handOn = (e) => {
		const part = e.target instanceof Element && e.target.closest('[data-scroll]');
		if (part) part._hand = performance.now() + (e.type.startsWith('touch') ? 1200 : 0);
		if (e.type === 'pointerdown') held = part || null;
	};
	for (const kind of ['wheel', 'touchstart', 'touchmove', 'touchend', 'pointerdown']) addEventListener(kind, handOn, { capture: true, passive: true });
	for (const kind of ['pointerup', 'pointercancel']) addEventListener(kind, () => { if (held) held._hand = performance.now(); held = null; }, { capture: true, passive: true });
	addEventListener('pointermove', (e) => { if (!e.buttons && held) { held._hand = performance.now(); held = null; } }, { capture: true, passive: true });
	addEventListener('scroll', (e) => {
		const part = e.target;
		if (!(part instanceof Element) || part.dataset.scroll === undefined || part !== held && performance.now() - (part._hand || -1e9) > 400) return;
		part._at = { left: part.scrollLeft, top: part.scrollTop, by: true };
		more(part);
		emit('scroll', { part });
	}, true);

	// Text made safe for HTML, in an element or in an attribute's quotes.
	const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');
	S.escape = esc;
	S.acts = acts;
	S.looked = looked;
	S.besideTheSystem = beside;
	// A message's body as a few lines to read: JSON laid out, long lines and
	// long bodies cut.
	S.pretty = (m, lines = 9, width = 56) => {
		if (!m || !m.body) return '';
		let body = m.body;
		if ((m.mediaType || '').includes('json') || /^\s*[[{]/.test(body)) {
			try { body = JSON.stringify(JSON.parse(body), null, 2); } catch (e) { /* as it is */ }
		}
		const all = body.split('\n');
		const shown = all.slice(0, lines).map((l) => (l.length > width ? l.slice(0, width - 1) + '…' : l));
		if (all.length > lines) shown.push('…');
		return shown.join('\n');
	};

	S.scene('card', {
		render(el, state) {
			// A card smaller than the picture is a surface beside the others:
			// its words on what is behind them, as large and where its cue
			// says. Where it goes, it keeps the words it had.
			if (el.classList.contains('surface')) {
				const k = state.segment && state.segment.card;
				if (!k) return;
				el.dataset.bg = k.background || 'blur';
				el.dataset.place = k.place || 'right';
				el.style.setProperty('--card-scale', String(k.scale || 0.5));
				if (el.parentElement) el.parentElement.style.setProperty('--card-scale-of', String(k.scale || 0.5));
				if (el.dataset.text !== k.text) {
					el.dataset.text = k.text;
					el.innerHTML = '<div class="laid"><p>' + esc(k.text) + '</p></div>';
				}
				return;
			}
			// A card stays over what comes after it while its animations go on,
			// in a look that animates it.
			const text = state.card || (state.camera && state.lingering ? state.lingering.text : null);
			el.hidden = !text;
			if (text && el.dataset.text !== text) {
				el.dataset.text = text;
				el.innerHTML = '<p>' + esc(text) + '</p>';
			}
		},
	});

	S.scene('subtitle', {
		render(el, state) {
			const text = state.card ? null : state.subtitle;
			el.hidden = !text;
			if (text && el.dataset.text !== text) {
				el.dataset.text = text;
				el.innerHTML = '<p>' + esc(text) + '</p>';
			}
		},
	});

	// The ticker says which step the picture is of, in the feature's words:
	// what the audience sees is a step that ran.
	S.scene('ticker', {
		render(el, state) {
			// Only a step the video showed: while the picture holds on what the
			// camera was off for (an introduction, say), there is no step to name.
			const st = state.step;
			const shown = st && state.timeline.segments.some((s) => s.kind === 'step' && s.step === state.stepIndex);
			el.hidden = !shown || !!state.card || state.theme.steps === false;
			if (!shown) return;
			const over = !state.playing || state.progress >= 1;
			const sign = !over ? '›' : st.status === 'passed' ? '✓' : '✕';
			const cls = !over ? 'running' : st.status === 'passed' ? 'passed' : 'failed';
			el.innerHTML = '<span class="' + cls + '">' + sign + '</span> <b>' + esc(st.keyword) + '</b> ' + esc(st.text);
		},
	});

	// A surface the stage has no scene for yet says so, rather than show nothing.
	S.scene('missing', {
		render(el, state) {
			el.innerHTML = '<p class="missing">No picture of this surface in the take.</p>';
		},
	});
})();
