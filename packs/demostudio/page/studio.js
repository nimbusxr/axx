// The studio's page, laid out as a video editor is: the picture, the video's
// time under it as tracks of blocks, a library at the left of every move of
// the camera, every transition and every way a card comes, and at the right
// the one thing that is picked and nothing else.
//
// Every change is a cue of the feature file written anew (the studio
// answers with the demo as it then is), and what changed plays again, so
// that it is seen. Moves of the camera are at any moment and stay; a
// transition is of the whole picture (Everything) or of one thing in it, on
// that thing's row; a click picks, a drag moves and times, a right click (or
// a long press) has what can be done there.
(() => {
	const $ = (id) => document.getElementById(id);
	const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
	const clamp = (x, lo, hi) => Math.max(lo, Math.min(hi, x));
	const stage = $('stage');
	// sel is what is picked (see kinds below); at where the video is.
	let state = null, sel = null, at = { t: 0, playing: false, duration: 0 }, typing = 0, zoom = 1, replaying = null, recording = null, writing = 0, clip = null, taken = 0;
	const stored = (key, otherwise) => { try { return { ...otherwise, ...JSON.parse(localStorage.getItem(key) || '{}') }; } catch (e) { return otherwise; } };
	const store = (key, value) => { try { localStorage.setItem(key, JSON.stringify(value)); } catch (e) { /* not kept */ } };
	// What the person chose, kept in this browser: whether what changed plays
	// again, and what a recording takes.
	const prefs = stored('axx-studio', { replays: true });
	const takes = stored('axx-studio-takes', { voice: true, face: false, pen: '' });
	// The recordings' tracks, and what each is called.
	const RECS = [['voice', 'voice'], ['face', 'face'], ['pen', 'pen'], ['point', 'pointer']];
	const recName = (track) => (RECS.find((r) => r[0] === track) || [track, track])[1];
	const takeOf = (id) => (state.recordings || []).find((r) => r.id === id) || null;

	const tell = (what, more) => stage.contentWindow && stage.contentWindow.postMessage({ axxStage: what, ...more }, location.origin);
	const ask = async (path, body) => {
		const res = await fetch(path, body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
		return res.status === 204 ? {} : res.json();
	};
	const clock = (t) => Math.floor(t / 60) + ':' + (t % 60).toFixed(1).padStart(4, '0');
	// A time as a cue writes it, to a tenth of a second, and a cue's time in
	// seconds.
	const time = (v) => String(Math.round(v * 10) / 10) + 's';
	const seconds = (arg) => (arg ? parseFloat(arg) * (/ms$/.test(arg) ? 0.001 : /m$/.test(arg) ? 60 : 1) : 0);
	const short = (v) => (Math.round(v * 10) / 10).toFixed(1) + ' s';

	// --- The cues.
	const written = (d) => (d.name === 'lasts' ? '[' + d.args[0] + ']' : d.name === 'flow' ? '[' + d.args.join(' --> ') + ']' : '[' + [d.name, ...(d.args || [])].join(' ') + ']');
	const isCard = (c) => (c.directions || []).some((d) => d.name === 'card');
	const dir = (cue, name) => cue && (cue.directions || []).find((d) => d.name === name);
	const cueAt = (line) => state.cues.find((c) => c.line === line) || null;
	// The cues of a step that are no cards, in the file's order.
	const cuesOf = (step) => state.cues.filter((c) => c.step === step && !isCard(c));
	// The cue a direction of a step goes on: the one that says something, or
	// the first.
	const mainCue = (step) => { const cs = cuesOf(step); return cs.find((c) => c.text) || cs[0] || null; };

	// --- The video's time.
	const segments = () => state.timeline.segments;
	const total = () => state.timeline.duration || 1;
	// The tracks show a little past the video's end, so that what ends with
	// it (the last hold, a move) can be dragged longer.
	const shown = () => total() * 1.05;
	// The step a moment of the video is in, for what is put there: the last
	// that begins before it, and how long after it begins the moment is.
	// The line said at a moment of the video, or the nearest one.
	const lineAt = (t) => state.said.find((x) => t >= x.start && t < x.end) || state.said.slice().sort((a, b) => Math.abs(a.start - t) - Math.abs(b.start - t))[0] || null;
	// The card a moment of the video is in, if any.
	// --- [auto]: the video adds gentle animations of its own where no cue
	// says, which the timeline shows dashed. Each is adopted (written as a
	// cue of its own), all of them at once, or auto is turned off.
	const autoCue = () => state.cues.find((c) => (c.directions || []).some((d) => d.name === 'auto')) || null;
	function autoBar() {
		const by = state.timeline.autoBy || '', b = $('auto');
		b.classList.toggle('on', !!by);
		b.textContent = by ? 'Auto on' : 'Auto off';
		b.disabled = by === 'project';
		if (by === 'project') b.title = 'axx.yaml has auto: true: the video adds its own animations to every demo of the project';
		$('adoptall').hidden = by !== 'file';
	}
	// The edit that has the file say [auto], or say it no more.
	function autoEdit(on) {
		const cue = autoCue();
		if (!on) return cue ? { line: cue.line, directions: listOf(cue).filter((d) => d !== '[auto]').join(' '), text: cue.text || '' } : null;
		const first = state.cues.filter((c) => c.line < state.featureLine).sort((a, b) => a.line - b.line)[0];
		return first ? { line: first.line, directions: ['[auto]', ...listOf(first)].join(' '), text: first.text || '' } : { above: state.featureLine, directions: '[auto]', text: '' };
	}
	async function setAuto(on) {
		const e = autoEdit(on);
		if (e && await write([e], true)) saved(on ? '✓ Auto is on: what it adds is dashed' : '✓ Auto is off');
	}
	// The edits that write what auto adds as cues: where the scenes change,
	// and each card's.
	function adoptEdits(only) {
		const edits = [];
		for (const c of scenes()) {
			if (c.tr.cue || c.tr.kind === 'cut' || (only && (only.move !== undefined || Math.abs(only.at - c.at) > 0.01))) continue;
			edits.push(addTo(stepOf(segments()[c.i], c.at), motionText('animate', { kind: c.tr.kind, surfaces: ['everything'], way: '', into: '', opts: {}, at: 0 })));
		}
		const done = new Set();
		for (const m of movesOf('animate')) {
			if (m.surface !== 'card' || (m.cue && m.cue.line) || (only && only.move !== m.k)) continue;
			const c = cardOfMove(m);
			if (!c || done.has(c.line)) continue;
			done.add(c.line);
			edits.push(cardEdit(c, m, motionText('animate', { ...parsedOf(m), at: m.start - c.start })));
		}
		return edits;
	}
	// adopt writes what is picked, which auto adds, as a cue of its own.
	async function adopt() {
		const m = sel && sel.kind === 'move' ? pickedMove() : null, t = !m && sel ? transitionPicked() : null;
		const edits = m ? adoptEdits({ move: m.k }) : t ? adoptEdits({ at: t.c.at }) : [];
		if (edits.length && await write(edits)) { timeline(); inspector(); library(); saved('✓ Adopted: it is a cue of its own'); }
	}
	// adoptAll writes everything auto adds as cues, and turns auto off: the
	// video looks the same, and every move is in the file.
	async function adoptAll() {
		const edits = adoptEdits(null), off = autoEdit(false), same = off && edits.find((e) => e.line === off.line);
		if (same) same.directions = same.directions.split(/ (?=\[)/).filter((d) => d !== '[auto]').join(' ');
		else if (off) edits.push(off);
		edits.sort((a, b) => (b.line || b.above) - (a.line || a.above));
		if (await write(edits)) { timeline(); inspector(); library(); saved('✓ Adopted ' + (edits.length - (same ? 0 : 1)) + ': every animation is a cue, and auto is off'); }
	}

	// The cards of the video: one as large as the picture (a segment of its
	// own), and one smaller, beside what the picture shows (laid), from when
	// it shows to when it goes; each by its cue's line.
	function cardsAll() {
		const out = [], laid = {};
		for (const s of segments()) {
			if (s.kind === 'card') out.push({ line: s.line, start: s.start, end: s.end, text: s.text, background: s.background || '', laid: false });
			else if (s.card) {
				const c = laid[s.card.line];
				if (c && Math.abs(c.end - s.start) < 0.01) c.end = s.end;
				else out.push(laid[s.card.line] = { line: s.card.line, start: s.start, end: s.end, text: s.card.text, background: s.card.background || '', laid: true, scale: s.card.scale, place: s.card.place });
			}
		}
		return out.sort((a, b) => a.start - b.start);
	}
	const cardSpan = (line) => cardsAll().find((c) => c.line === line) || null;
	const cardAt = (t) => cardsAll().filter((c) => t >= c.start - 1e-6 && t < c.end).pop() || null;
	// What a card's direction says, and the direction that says it.
	const PLACES = ['right', 'left', 'top', 'bottom'];
	function readCardArgs(args) {
		const c = { for: 0, at: 0, bg: '', scale: 1, place: '' };
		for (let i = 0; i < args.length; i++) {
			const a = args[i];
			if (a === 'at') c.at = seconds(args[++i] || '0');
			else if (/^\d+(\.\d+)?x$/.test(a)) c.scale = parseFloat(a);
			else if (PLACES.includes(a)) c.place = a;
			else if (['blur', 'solid', 'clear'].includes(a)) c.bg = a;
			else c.for = seconds(a);
		}
		return c;
	}
	const cardWords = (c) => '[' + ['card', c.for ? time(c.for) : '', c.at > 0.04 ? 'at ' + time(c.at) : '', c.scale < 0.995 ? +c.scale.toFixed(2) + 'x' : '', c.scale < 0.995 && c.place && c.place !== 'right' ? c.place : '', c.bg && c.bg !== 'blur' ? c.bg : ''].filter(Boolean).join(' ') + ']';
	// setCard writes the picked card's direction anew, as change says.
	function setCard(change) {
		const cue = cueAt(sel.line), d = dir(cue, 'card'), c = { ...readCardArgs(d ? d.args || [] : []), ...change };
		return write([setNamed(null, 'card', cardWords(c), cue)]);
	}
	// without, a card as large as the picture, is the video as it would be
	// without that card's own time: where a card that is dragged lands.
	function anchorAt(t, without) {
		const d = without && !without.laid ? without.end - without.start : 0;
		const un = (x) => (!d || x <= without.start + 1e-6 ? x : x >= without.end - 1e-6 ? x - d : without.start);
		const starts = (state.timeline.starts || []).map((x) => (x >= 0 ? un(x) : x)), u = un(t);
		let step = 0;
		for (let i = 0; i < state.steps.length; i++) if (starts[i] >= 0 && starts[i] <= u + 1e-6) step = i;
		return { step, at: Math.max(0, u - (starts[step] || 0)) };
	}
	// What is in the picture in a segment, each thing by itself.
	const WINDOWS = { service: 'request', mock: 'request', database: 'table', topic: 'queue', queue: 'queue', log: 'log', trace: 'trace' };
	function inPicture(seg) {
		if (!seg || seg.kind === 'card') return null;
		const surfaces = seg.show && seg.show.length ? seg.show : ['diagram'], camera = moving();
		let window = '';
		if (camera && surfaces.includes('diagram')) {
			for (const s of segments()) {
				if (s.start > seg.start) break;
				const step = state.steps[s.step];
				if (s.kind === 'step' && step && WINDOWS[step.kind]) window = WINDOWS[step.kind];
			}
		}
		return { surfaces, window, where: seg.window || 'bottom', diagram: (seg.diagrams || []).join(' + ') };
	}
	const moving = () => !!state.timeline.look && state.timeline.look !== 'flat';
	// A scene: what the picture is of. A card is in the scene under it.
	// A card beside the others is the card's, not a scene of its own: how
	// the others make room for it is its animations'.
	const sceneOf = (i) => { const segs = segments(); while (i > 0 && segs[i].kind === 'card') i--; const p = inPicture(segs[i]); return p ? p.surfaces.filter((x) => x !== 'card').sort().join(' + ') : ''; };
	// The step a segment is of, for what is picked there.
	function stepOf(seg, t) {
		const segs = segments();
		if (seg.kind === 'step' || segs.some((s) => s.kind === 'step' && s.step === seg.step && s.end <= seg.start + 0.001)) return seg.step;
		const sub = state.said.find((s) => !s.card && t >= s.start && t < s.end), cue = sub && cueAt(sub.line);
		return cue ? cue.step : Math.max(0, seg.step);
	}
	// How each card and each scene comes in and goes out (part 'in' or
	// 'out'), or where one scene turns into the next at once (part ''): a
	// card's in at its start and its out at its end; the video's first scene
	// coming in; and each change of scene, one into the other or the one
	// going out and then the other coming in.
	const trOf = (x) => (x ? { kind: x.kind || 'cut', over: x.over || 0, side: x.side || '', cue: x.cue || null } : { kind: 'cut', over: 0, side: '', cue: null });
	const firstPicture = () => segments().findIndex((s) => s.kind !== 'card');
	// The animation that brings the video's first scene in, where a cue says
	// one: it is that scene's in, not an animation of its own.
	const opening = () => { const i = firstPicture(), s = segments()[i]; return s ? (state.timeline.animations || []).find((m) => m.surface === 'everything' && m.way === 'in' && Math.abs(m.start - s.start) < 0.05) || null : null; };
	function scenes() {
		const out = [], segs = segments();
		segs.forEach((s, i) => {
			if (s.kind === 'card' || i === 0) return;
			const before = sceneOf(i - 1), now = sceneOf(i);
			if (segs[i - 1].kind === 'card' || before === now) return;
			const cam = s.camera || {};
			out.push({ i, at: s.start, part: '', from: before, to: now, tr: { kind: cam.move || 'cut', over: cam.over || 0, side: cam.side || '', cue: cam.cue || null } });
		});
		return out;
	}
	// The rows of the picture: a row for each thing in it, the window under
	// the diagram after it.
	function rowsOf() {
		const rows = cardsAll().length ? ['card'] : [];
		for (const s of segments()) {
			const p = inPicture(s);
			if (!p) continue;
			for (const name of p.surfaces) if (!rows.includes(name)) rows.push(name);
			if (p.window && !rows.includes('window')) rows.splice(rows.indexOf('diagram') + 1, 0, 'window');
		}
		return rows;
	}
	// What a row shows in a segment, in a few words: '' where it is not there.
	const labelIn = (row, p) => (!p ? '' : row === 'window' ? (p.window ? p.window + (p.where !== 'bottom' ? ' · ' + p.where : '') : '') : !p.surfaces.includes(row) ? '' : row === 'diagram' && p.diagram ? 'diagram · ' + p.diagram : row);
	// Where one thing comes, goes or changes, on its row: a transition each.
	function thingChanges(row) {
		const out = [], segs = segments();
		let was = null;
		segs.forEach((s, i) => {
			if (s.kind === 'card') return;
			const now = labelIn(row, inPicture(s));
			if (was !== null && now && now === was && sceneOf(i) !== sceneOf(i - 1)) {
				// In both scenes: how it goes to where it stands in the next, where
				// a cue says (merge).
				const own = (s.things || {})[row];
				out.push({ i, at: s.start, row, from: was, to: now, tr: own || { kind: 'cut' }, own: !!own });
			} else if (was !== null && now !== was) {
				const own = (s.things || {})[row];
				const sceneChanged = sceneOf(i) !== sceneOf(i - 1);
				// A window that changes in the scene fades by itself where the
				// project has auto; a thing that comes with a new scene goes by
				// the scene's transition.
				const by = own ? null : row === 'window' && !sceneChanged && state.timeline.auto ? { kind: 'dissolve', over: 0.5 } : (s.camera ? { kind: s.camera.move || 'cut', over: s.camera.over } : { kind: 'cut' });
				out.push({ i, at: s.start, row, from: was, to: now, tr: own || by, own: !!own });
			}
			was = now;
		});
		return out;
	}
	// The moves of the camera (who 'camera') or the animations ('animate'),
	// each with how long what it moved stays so: to the next (of the same
	// surface), across changes of scene.
	function movesOf(who) {
		const list = ((who === 'camera' ? state.timeline.camera : state.timeline.animations) || []).map((m, k) => ({ ...m, k, who }));
		if (who === 'animate') {
			list.forEach((m) => { const next = list.find((n) => n.surface === m.surface && n.start > m.start); m.until = next ? next.start : total(); });
			return list;
		}
		list.forEach((m, k) => { const next = list.slice(k + 1).find((n) => n.start >= m.start); m.until = next ? next.start : total(); });
		return list;
	}
	const cameraMoves = () => movesOf('camera');

	// --- What is picked. One of:
	//   { kind: 'move', who, k, start }   a move of the camera, or an animation
	//   { kind: 'scene', at, part }       how a scene comes in or goes out there (part 'in', 'out'), or turns into the next ('')
	//   { kind: 'cardtr', line, part }    how a card comes in, or goes out
	//   { kind: 'thing', row, at }        the transition of one thing, on its row
	//   { kind: 'step', step }            a step: how long it plays and holds
	//   { kind: 'card', line }            a card: its words and how long it stays
	//   { kind: 'line', step }            what is said at a step
	//   { kind: 'picture', row, at, step} what the picture shows, from a step
	//   { kind: 'take', id }              a take recorded over the video
	//   { kind: 'recat', track, at }      a moment of a recording's track, to record from
	const near = (list, t) => list.slice().sort((a, b) => Math.abs(a.at - t) - Math.abs(b.at - t))[0] || null;
	const pickedMove = () => {
		if (!sel || sel.kind !== 'move') return null;
		const overlap = (a, b) => (a || '').split(' + ').some((x) => (b || '').split(' + ').includes(x));
		const all = movesOf(sel.who).filter((m) => sel.who === 'camera' || overlap(m.surface, sel.surface));
		return all.find((m) => m.k === sel.k && Math.abs(m.start - sel.start) < 0.06) || all.slice().sort((a, b) => Math.abs(a.start - sel.start) - Math.abs(b.start - sel.start))[0] || null;
	};
	const pickOf = (m) => ({ kind: 'move', who: m.who, k: m.k, start: m.start, surface: m.surface || '' });
	const pickedScene = () => (sel && sel.kind === 'scene' ? near(scenes().filter((s) => !s.card && s.part === (sel.part || '')), sel.at) : sel && sel.kind === 'cardtr' ? scenes().find((s) => s.card === sel.line && s.part === (sel.part || 'in')) || null : null);
	const pickedThing = () => (sel && sel.kind === 'thing' ? near(thingChanges(sel.row), sel.at) : null);
	// What the video says with what is picked.
	const saying = (line) => state.said.find((s) => s.line === line);
	function sayingPicked() {
		if (!sel) return null;
		if (sel.kind === 'cardtr' || sel.kind === 'card') return state.said.find((s) => s.line === sel.line) || null;
		if (sel.kind !== 'line' && sel.kind !== 'step') return null;
		const lines = cuesOf(sel.step).map((c) => c.line);
		return state.said.find((s) => !s.card && lines.includes(s.line)) || null;
	}
	// Where what is picked is in the video: from when to when, to play it.
	function spanOf() {
		if (!sel) return null;
		const segs = segments();
		if (sel.kind === 'move') { const m = pickedMove(); return m && { from: m.start - 0.6, to: m.start + m.over + 1.2 }; }
		if (sel.kind === 'scene' || sel.kind === 'thing') { const c = sel.kind === 'scene' ? pickedScene() : pickedThing(); return c && { from: c.at - 0.8, to: c.at + (c.tr.over || 0.5) + 1 }; }
		if (sel.kind === 'cardtr' && sel.part === 'out') { const s = cardSpan(sel.line); return s && { from: Math.max(0, s.end - 1), to: s.end + ((s.out || {}).over || 0) + 0.8 }; }
		if (sel.kind === 'cardtr' || sel.kind === 'card') { const s = cardSpan(sel.line); return s && { from: Math.max(0, s.start - 0.5), to: s.end + ((s.out || {}).over || 0) + 0.6 }; }
		if (sel.kind === 'line') { const s = sayingPicked(); return s && { from: s.start - 0.2, to: s.end + 0.2 }; }
		if (sel.kind === 'take') { const r = takeOf(sel.id); return r && { from: Math.max(0, r.start - 0.3), to: r.end + 0.3 }; }
		if (sel.kind === 'picture') return { from: sel.at - 0.5, to: sel.at + 2.5 };
		if (sel.kind === 'step') {
			const i = segs.findIndex((x) => x.kind === 'step' && x.step === sel.step);
			if (i < 0) return null;
			let end = total();
			for (let k = i + 1; k < segs.length; k++) if (segs[k].kind !== 'hold') { end = segs[k].start; break; }
			return { from: segs[i].start - 0.5, to: end + 0.25 };
		}
		return null;
	}
	// The beat of a step: its segment, and when what waits after it ends.
	function beatOf(step) {
		const segs = segments(), i = segs.findIndex((x) => x.kind === 'step' && x.step === step);
		if (i < 0) return null;
		let end = total();
		for (let k = i + 1; k < segs.length; k++) if (segs[k].kind !== 'hold') { end = segs[k].start; break; }
		return { seg: segs[i], end };
	}

	// --- What the studio says of a change, where it is looked for.
	function saved(text, refused) {
		const el = $('saved');
		el.textContent = text;
		el.className = 'saved' + (refused ? ' refused' : ' just');
		clearTimeout(saved.timer);
		if (!refused) saved.timer = setTimeout(() => { el.className = 'saved'; el.textContent = 'Every change is written into the feature file'; }, 3500);
	}
	function refused(error) {
		const el = $('refused');
		if (el) { el.hidden = false; el.textContent = 'Not written: ' + error; }
		saved('Not written: ' + error, true);
	}

	// take shows the demo as the studio has it now.
	function take(next, quiet) {
		taken++;
		const changed = !state || next.version !== state.version;
		state = next;
		// A cue of words alone comes with no directions, and a motion with no
		// options (cut) or ways comes without those lists.
		for (const c of state.cues) c.directions = c.directions || [];
		for (const list of Object.values((state.names || {}).motions || {})) for (const m of list) { m.takes = m.takes || []; m.ways = m.ways || []; }
		$('feature').textContent = state.feature;
		$('undo').disabled = !state.undo;
		autoBar();
		const size = /^(\d+)x(\d+)$/.exec(state.size || '');
		$('picture').style.aspectRatio = size ? size[1] + ' / ' + size[2] : '16 / 9';
		const pick = $('takes');
		pick.hidden = state.takes.length < 2;
		pick.innerHTML = state.takes.map((t, i) => '<option value="' + i + '"' + (i === state.take ? ' selected' : '') + '>' + esc(t.scenario) + '</option>').join('');
		const problems = $('problems');
		problems.hidden = !state.problems.length;
		problems.innerHTML = state.problems.map((p) => 'line ' + p.line + ': ' + esc(p.message)).join('<br>');
		video();
		timeline();
		if (!quiet) inspector();
		library();
		if (changed) { tell('reload'); sounds.forEach((a) => a.pause()); sounds.clear(); }
		fileView();
	}

	// --- The feature file: as it is, with what changed in it since the
	// studio opened marked, line by line: the whole of it, or the changes
	// alone, with a few lines round each.
	const drawer = document.createElement('div');
	drawer.className = 'filedrawer';
	drawer.hidden = true;
	document.body.appendChild(drawer);
	let fileMode = 'changes';
	// diffLines is what of b is a's, and what was taken out and put in: the
	// longest run the two have in common, line by line.
	function diffLines(a, b) {
		const n = a.length, m = b.length, L = Array.from({ length: n + 1 }, () => new Int32Array(m + 1));
		for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) L[i][j] = a[i] === b[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
		const out = [];
		let i = 0, j = 0;
		while (i < n || j < m) {
			if (i < n && j < m && a[i] === b[j]) { out.push({ t: ' ', a: i + 1, b: j + 1, text: a[i] }); i++; j++; }
			else if (i < n && (j >= m || L[i + 1][j] >= L[i][j + 1])) { out.push({ t: '-', a: i + 1, text: a[i] }); i++; }
			else { out.push({ t: '+', b: j + 1, text: b[j] }); j++; }
		}
		return out;
	}
	async function fileView() {
		const changed = $('changed');
		let f;
		try { f = await (await fetch('file', { cache: 'no-store' })).json(); } catch (e) { return; }
		const ops = diffLines(f.was.replace(/\n$/, '').split('\n'), f.now.replace(/\n$/, '').split('\n'));
		const added = ops.filter((o) => o.t === '+').length, taken = ops.filter((o) => o.t === '-').length;
		changed.hidden = !added && !taken;
		changed.textContent = '+' + added + ' −' + taken;
		if (drawer.hidden) return;
		// Changes alone: each with three lines round it.
		const near = ops.map((o, i) => o.t !== ' ' || ops.slice(Math.max(0, i - 3), i + 4).some((x) => x.t !== ' '));
		let rows = '', gap = false;
		ops.forEach((o, i) => {
			if (fileMode === 'changes' && !near[i]) { if (!gap) rows += '<div class="dl gap">⋯</div>'; gap = true; return; }
			gap = false;
			rows += '<div class="dl ' + (o.t === '+' ? 'add' : o.t === '-' ? 'del' : 'same') + '"><span class="ln">' + (o.a || '') + '</span><span class="ln">' + (o.b || '') + '</span><span class="sg">' + (o.t === ' ' ? '' : o.t === '-' ? '−' : '+') + '</span><code>' + esc(o.text) + '</code></div>';
		});
		if (fileMode === 'changes' && !added && !taken) rows = '<p class="hint" style="padding:12px 16px">Nothing has changed since the studio opened.</p>';
		drawer.innerHTML = '<div class="fd-head"><b>' + esc(f.name) + '</b><span class="fd-sum">' + (added || taken ? '<i class="add">+' + added + '</i> <i class="del">−' + taken + '</i> since the studio opened' : 'unchanged since the studio opened') + '</span>' +
			'<span class="segs"><button type="button" data-mode="changes" class="' + (fileMode === 'changes' ? 'on' : '') + '">Changes</button><button type="button" data-mode="whole" class="' + (fileMode === 'whole' ? 'on' : '') + '">Whole file</button></span>' +
			'<button type="button" class="fd-close" title="Close (Esc)">×</button></div><div class="fd-body">' + rows + '</div>';
	}
	$('file').addEventListener('click', () => { drawer.hidden = !drawer.hidden; fileView(); });
	drawer.addEventListener('click', (e) => {
		const b = e.target.closest('button');
		if (!b) return;
		if (b.dataset.mode) { fileMode = b.dataset.mode; return fileView(); }
		if (b.classList.contains('fd-close')) drawer.hidden = true;
	});
	function video() {
		const el = $('video'), v = state.video || {};
		$('make').disabled = !!v.making;
		el.className = 'video' + (v.error ? ' failed' : '');
		el.title = v.error || '';
		el.innerHTML = v.making ? 'Making the video…' : v.error ? esc(v.error) : v.file ? '<a href="video.mp4" target="_blank">Watch the video</a> (' + Math.round(v.seconds) + ' s)' : '';
	}

	// --- The tracks.
	// What a move's block says: its motion, and what the camera looks at.
	const moveLabel = (m) => [m.kind, m.who === 'camera' ? (m.surface === 'step' ? 'the step' : m.surface || (m.point ? 'a place' : '')) : m.surface === 'everything' ? 'everything' : '', m.way || ''].filter(Boolean).join(' ');
	function timeline() {
		document.querySelectorAll('#views button').forEach((b) => b.classList.toggle('on', b.dataset.view === view));
		if (view === 'run') return runTimeline();
		const tl = state.timeline, all = total(), pct = (v) => (clamp(v, 0, shown()) / shown() * 100).toFixed(3) + '%';
		const span = (a, b) => 'left:' + pct(a) + ';width:' + pct(Math.max(0, b - a));
		const k = sel ? sel.kind : '';

		// A mark every few seconds, as many as there is room for.
		const every = [1, 2, 5, 10, 15, 30, 60].find((s) => all / s <= 14 * zoom) || 120;
		let ruler = '';
		for (let t = 0; t < all; t += every) ruler += '<span style="left:' + pct(t) + '">' + Math.floor(t / 60) + ':' + String(Math.floor(t % 60)).padStart(2, '0') + '</span>';

		// Steps and cards.
		let steps = '';
		const beat = sel && sel.kind === 'step' ? beatOf(sel.step) : null;
		tl.segments.forEach((s, i) => {
			if (s.kind === 'card') return;
			// A step a card beside it splits is one block.
			const prev = tl.segments[i - 1];
			if (s.kind === 'step' && prev && prev.kind === 'step' && prev.step === s.step && Math.abs(prev.end - s.start) < 0.01) return;
			let end = s.end;
			for (let j = i + 1; s.kind === 'step' && j < tl.segments.length && tl.segments[j].kind === 'step' && tl.segments[j].step === s.step && Math.abs(tl.segments[j].start - end) < 0.01; j++) end = tl.segments[j].end;
			s = { ...s, end };
			const step = state.steps[s.step];
			const label = s.kind === 'step' && step ? step.keyword + ' ' + step.text : '';
			const mine = (s.kind === 'card' && (k === 'card' || k === 'cardtr') && sel.line === s.line) || (s.kind === 'step' && k === 'step' && sel.step === s.step);
			const held = !mine && s.kind === 'hold' && beat && s.start >= beat.seg.start - 0.001 && s.end <= beat.end + 0.001;
			steps += '<div class="blk ' + s.kind + (mine ? ' sel' : held ? ' selh' : '') + '" data-seg="' + i + '"' + (s.kind === 'card' ? ' data-drag="card"' : '') + ' style="' + span(s.start, s.end) + '" title="' + esc(label) + '"><span>' + esc(label) + '</span></div>';
		});
		if (beat) steps += '<i class="grip" data-grip="lasts" style="left:' + pct(beat.seg.end) + '"></i>' + (beat.end - beat.seg.end > 0.08 ? '<i class="grip" data-grip="pause" style="left:' + pct(beat.end) + '"></i>' : '');

		// What is said: each line can be moved within its step, and made to
		// stay longer or shorter.
		let said = '';
		state.said.filter((s) => !s.card).forEach((s) => {
			const cue = cueAt(s.line), mine = cue && k === 'line' && sel.step === cue.step;
			said += '<div class="blk say' + (mine ? ' sel' : '') + '" data-said="' + s.line + '" data-drag="line" style="' + span(s.start, s.end) + '" title="' + esc(s.text) + '"><span>' + esc(s.text) + '</span>' + (mine ? '<i class="edge l" data-grip="at"></i><i class="edge r" data-grip="for"></i>' : '') + '</div>';
		});

		// How each scene comes in and goes out, across the picture's rows
		// (one chip where one turns into the next at once); and how each card
		// comes in and goes out, on the card's row.
		const sc = scenes().map((c, n) => ({ ...c, n })).filter((c) => c.tr.kind !== 'cut');
		const chipOf = (c) => {
			const n = c.n;
			const mine = c.card ? k === 'cardtr' && sel.line === c.card && (sel.part || 'in') === c.part : k === 'scene' && (sel.part || '') === c.part && Math.abs(sel.at - c.at) < 0.06;
			const own = !!c.tr.cue, label = (c.part === 'in' ? 'in · ' : c.part === 'out' ? 'out · ' : '') + c.tr.kind;
			const what = c.card ? 'the card ' + (c.part === 'in' ? 'comes in' : 'goes out') : c.first ? 'the video opens on ' + c.to : c.part === 'out' ? c.from + ' goes out' : c.part === 'in' ? c.to + ' comes in' : c.from + ' turns into ' + c.to;
			return '<div class="blk mark' + (c.card ? ' ofcard' : ' all') + (c.part ? ' ' + c.part : ' cross') + (own ? '' : ' auto') + (mine ? ' sel' : '') + '" data-scene="' + n + '" style="left:' + (c.after === undefined ? pct(c.at) : 'max(' + pct(c.at) + ', calc(' + pct(c.after) + ' + 88px))') + ';width:max(' + pct(c.tr.over || 0) + ', 86px)" title="' + esc(what + ': ' + c.tr.kind + (own ? '' : ', by itself')) + '"><span>' + esc(label) + '</span></div>';
		};
		const everything = sc.map((c) => (c.card ? '' : chipOf(c))).join('');

		// A move's block, as long as it takes, and what it moved staying so
		// (striped) until its next; the picked one has its two ends to drag,
		// just outside it, so that a short move still has its middle to drag
		// it by.
		const moveBlocks = (list, stays) => list.map((m) => {
			const picked = pickedMove(), mine = k === 'move' && picked && picked.who === m.who && picked.k === m.k;
			const end = Math.min(m.start + m.over, all), id = ' data-move="' + m.k + '" data-who="' + m.who + '"';
			let html = stays && m.until > end + 0.05 ? '<div class="stay" style="' + span(end, m.until) + '" title="the camera stays here"></div>' : '';
			html += '<div class="blk move' + (m.who === 'animate' ? ' own' : '') + (m.who === 'animate' && !(m.cue && m.cue.line) ? ' auto' : '') + (mine ? ' sel' : '') + '"' + id + ' data-drag="move" style="left:' + pct(m.start) + ';width:max(' + pct(end - m.start) + ', 26px)" title="' + esc(moveLabel(m) + ', ' + short(m.over)) + '"><span>' + esc(moveLabel(m)) + '</span></div>';
			if (mine) html += '<i class="grip out l" data-grip="start"' + id + ' style="left:' + pct(m.start) + '" title="Drag to start it sooner or later"></i><i class="grip out r" data-grip="over"' + id + ' style="left:calc(' + pct(m.start) + ' + max(' + pct(end - m.start) + ', 26px))" title="Drag to make it take longer or shorter"></i>';
			return html;
		}).join('');

		// The picture: a row for each thing in it, and on each row a
		// transition where that thing comes, goes or changes, and its own
		// moves.
		const rows = rowsOf(), owned = movesOf('animate');
		const isOpening = () => false;
		const of_ = (m, row) => (m.surface || '').split(' + ').includes(row);
		const picture = rows.map((row) => {
			// The card's row: each card, and how it comes and goes.
			if (row === 'card') {
				let html = '';
				cardsAll().forEach((s) => {
					const mine = (k === 'card' || k === 'cardtr') && sel.line === s.line;
					const i = tl.segments.findIndex((x) => (x.kind === 'card' && x.line === s.line) || (x.card && x.card.line === s.line));
					html += '<div class="blk card led' + (s.laid ? ' laid' : '') + (mine && k === 'card' ? ' sel' : '') + '" data-seg="' + i + '" data-cardline="' + s.line + '" data-drag="card" style="' + span(s.start, s.end) + '" title="' + esc(s.text + (s.laid ? ' · ' + Math.round(s.scale * 100) + '%, at the ' + s.place : '')) + '"><span>' + esc(s.text) + '</span></div>';
					if (mine && k === 'card') html += '<i class="grip" data-grip="card" style="left:' + pct(s.end) + '"></i>';
				});
				sc.forEach((c) => { if (c.card) html += chipOf(c); });
				if (moving()) html += moveBlocks(owned.filter((m) => m.surface === 'card'), false);
				return '<div class="row" data-row="card">' + html + '</div>';
			}
			let html = '', run = null;
			const changes = thingChanges(row);
			const flush = () => {
				if (!run) return;
				const mine = k === 'picture' && sel.row === row && Math.abs(sel.at - run.start) < 0.06;
				// What it shows begins after the transition it comes by.
				const led = changes.some((c) => Math.abs(c.at - run.start) < 0.002) || sc.some((c) => !c.card && Math.abs(c.at - run.start) < 0.002);
				html += '<div class="blk' + (led ? ' led' : '') + (mine ? ' sel' : '') + '" data-pic="' + esc(row) + '|' + run.i + '" style="' + span(run.start, run.end) + '" title="' + esc(run.label) + '"><span>' + esc(run.label) + '</span></div>';
				run = null;
			};
			tl.segments.forEach((s, i) => {
				const label = labelIn(row, inPicture(s));
				if (run && run.label === label && Math.abs(run.end - s.start) < 0.002) { run.end = s.end; return; }
				flush();
				if (label) run = { label, start: s.start, end: s.end, i };
			});
			flush();
			changes.forEach((c, n) => {
				const mine = k === 'thing' && sel.row === row && Math.abs(sel.at - c.at) < 0.06;
				if (c.tr.kind === 'cut') return;
				html += '<div class="blk mark thing' + (c.own ? '' : ' auto') + (mine ? ' sel' : '') + '" data-thing="' + esc(row) + '|' + n + '" style="left:' + pct(c.at) + ';width:max(' + pct(c.tr.over || 0) + ', 70px)" title="' + esc(row + ': ' + (c.from || 'nothing') + ' → ' + (c.to || 'nothing') + ', by ' + c.tr.kind + (c.own ? '' : ', by itself')) + '"><span>' + esc(c.tr.kind) + '</span></div>';
			});
			if (moving()) html += moveBlocks(owned.filter((m) => of_(m, row)), false);
			return '<div class="row" data-row="' + esc(row) + '">' + html + '</div>';
		}).join('') +
			// An animation of everything: across all the rows.
			everything + (moving() ? moveBlocks(owned.filter((m) => m.surface === 'everything' && !isOpening(m)), false).replace(/class="blk move/g, 'class="blk move all') : '');

		// The camera: each move as long as it takes, and the camera staying
		// where it went (striped) until the next move or the next scene.
		const camera = moving() ? moveBlocks(cameraMoves(), true) : '';

		// What was recorded over the video: a row for each track, a block for
		// each take, as long as what of it plays; the picked one has its two
		// ends to trim it, and its middle to move it.
		const recs = RECS.map(([track, label]) => {
			let html = '';
			for (const r of (state.recordings || []).filter((x) => x.track === track)) {
				const mine = k === 'take' && sel.id === r.id, end = Math.min(all, r.end);
				html += '<div class="blk take ' + track + (mine ? ' sel' : '') + '" data-tk="' + r.id + '" data-drag="take" style="' + span(r.start, end) + '" title="' + esc(label + ' · ' + short(r.end - r.start) + (r.past ? ' · goes on past its step' : '')) + '"><span>' + esc(label) + '</span></div>';
				if (mine) html += '<i class="grip out l" data-grip="tfrom" data-tk="' + r.id + '" style="left:' + pct(r.start) + '" title="Drag to trim its start"></i><i class="grip out r" data-grip="tto" data-tk="' + r.id + '" style="left:' + pct(end) + '" title="Drag to trim its end"></i>';
			}
			if (recording && recording.tracks.includes(track)) html += '<div class="blk take live ' + track + '" style="left:' + pct(recording.at) + ';width:4px"></div>';
			return '<div class="row" data-rec="' + track + '">' + html + '</div>';
		}).join('');

		const high = Math.max(1, rows.length);
		$('names').innerHTML = '<div>Steps</div>' +
			'<div>Narration</div>' +
			'<div class="tall" style="--rows:' + high + '"><b>Picture</b>' + rows.map((r) => '<span>' + esc(r) + '</span>').join('') + '</div>' +
			'<div>Camera</div>' +
			'<div class="tall" style="--rows:' + RECS.length + '"><b>Recordings</b>' + RECS.map((r) => '<span>' + r[1] + '</span>').join('') + '</div>';
		const lanes = $('lanes');
		lanes.style.width = (zoom * 100) + '%';
		lanes.innerHTML = '<div class="ruler">' + ruler + '</div>' +
			'<div class="lane" data-part="step">' + steps + leftOut().map((r) => '<div class="blk leftout" data-leftout="' + r.from + '" style="left:' + pct(r.at) + '" title="' + esc((r.to - r.from + 1) + ' step' + (r.to > r.from ? 's' : '') + ' left out of the video: click to see them in the run') + '">' + ICON.cut + (r.to - r.from + 1) + '</div>').join('') + '</div>' +
			'<div class="lane" data-part="narration">' + said + '</div>' +
			'<div class="lane things' + (rows[0] === 'card' ? ' carded' : '') + '" style="--rows:' + high + '">' + (picture || '<div class="row"></div>') + '</div>' +
			'<div class="lane" data-part="camera">' + (moving() ? camera : '<span class="none">The flat look has no camera.</span>') + '</div>' +
			'<div class="lane recs" data-part="recording" style="--rows:' + RECS.length + '">' + recs + '</div>' +
			'<div class="end" style="left:' + pct(all) + '" title="The video ends here"></div>' +
			'<div class="head" id="head"></div>';
		head();
	}

	function head() {
		const el = $('head');
		if (el && state) el.style.left = (view === 'run' ? runAt(at.t) / runShown() : clamp(at.t, 0, total()) / shown()) * 100 + '%';
		$('clock').textContent = clock(at.t) + ' / ' + clock(state ? total() : 0);
		$('play').textContent = at.playing ? '❚❚' : '▶';
		if (!state) return;
		document.querySelectorAll('#lanes .say').forEach((say) => { const s = state.said.find((x) => !x.card && x.line === +say.dataset.said); say.classList.toggle('now', !!s && at.t >= s.start && at.t < s.end); });
	}

	// --- Directions, read and written as a cue has them.
	// A cue of the camera, a surface or a transition, as Go reads it
	// (motion.go): its motion, the surfaces it names right after, then its
	// options, each by its shape, and at and for.
	const OPTIONS = ['angle', 'near', 'by', 'place', 'side', 'ease'];
	const motionOf = (who, kind) => ((state.names.motions || {})[who] || []).find((m) => m.name === kind) || null;
	const takesOpt = (who, kind, name) => !!(motionOf(who, kind) || { takes: [] }).takes.find((o) => o.name === name);
	function parseMotion(who, args) {
		const p = { kind: args[0] || '', surfaces: [], way: '', into: '', opts: {}, at: 0 }, place = [];
		const shaped = (a) => /^(at|for|forward|reverse|into|\+)$/.test(a) || /^-?\d+(\.\d+)?(deg|x|%|ms|s|m)$/.test(a) || state.names.sides.includes(a) || state.names.eases.includes(a);
		let i = 1;
		// What it is of, right after its name, others joined by +; an
		// animation's way after that.
		if (i < args.length && !shaped(args[i])) p.surfaces.push(args[i++]);
		while (args[i] === '+' && i + 1 < args.length) { p.surfaces.push(args[i + 1]); i += 2; }
		if (who === 'animate' && (args[i] === 'forward' || args[i] === 'reverse')) p.way = args[i++];
		else if (who === 'animate' && args[i] === 'into') { p.way = 'into'; p.into = args[i + 1] || ''; i += 2; }
		for (; i < args.length; i++) {
			const a = args[i];
			if ((a === 'at' || a === 'for') && i + 1 < args.length) { if (a === 'at') p.at = seconds(args[++i]); else p.opts.for = args[++i]; continue; }
			if (/^-?\d+(\.\d+)?deg$/.test(a)) p.opts.angle = a;
			else if (/^\d+(\.\d+)?x$/.test(a)) p.opts.near = a;
			else if (/^-?\d+(\.\d+)?%$/.test(a)) place.push(a);
			else if (state.names.sides.includes(a)) p.opts.side = a;
			else if (state.names.eases.includes(a)) p.opts.ease = a;
			else if (/^\d+(\.\d+)?(ms|s|m)$/.test(a)) p.opts.for = a;
		}
		if (place.length === 1) p.opts.by = place[0];
		if (place.length === 2) p.opts.place = place.join(' ');
		return p;
	}
	// motionText writes one, in the order Go reads it, with only the options
	// the cue sets: what it leaves out is the project's default, or the
	// motion's own.
	function motionText(who, p) {
		const words = [who, p.kind, ...p.surfaces.flatMap((x, i) => (i ? ['+', x] : [x]))];
		if (p.way) words.push(...(p.way === 'into' ? ['into', p.into] : [p.way]));
		for (const o of OPTIONS) if (p.opts[o] && takesOpt(who, p.kind, o)) words.push(p.opts[o]);
		if (p.at > 0.04) words.push('at', time(p.at));
		if (p.opts.for && takesOpt(who, p.kind, 'for')) words.push('for', p.opts.for);
		return '[' + words.join(' ') + ']';
	}
	// What an option of a motion is, and where that comes from: the cue
	// ('cue'), the project's axx.yaml ('project') or the motion itself
	// ('default'). A value of axx.yaml is written as a cue writes it.
	function valueOf(who, p, name) {
		if (p.opts[name]) return { value: p.opts[name], from: 'cue' };
		const d = (((state.names.defaults || {})[who] || {})[p.kind] || {})[name];
		if (d !== undefined && d !== null) return { value: typeof d === 'number' ? d + ({ angle: 'deg', near: 'x', by: '%', for: 's' }[name] || '') : String(d), from: 'project' };
		const o = (motionOf(who, p.kind) || { takes: [] }).takes.find((x) => x.name === name);
		return { value: o ? o.default || '' : '', from: 'default' };
	}
	// An option's number, from what a cue writes: 45deg is 45, 2x is 2, 10% is
	// 10, 1.5s is 1.5.
	const number = (word) => parseFloat(word) || 0;
	// What a move as the timeline has it is as a cue: what it names and its
	// options as the cue writes them, read again from the cue.
	// One the video has by itself (no cue says it) is what it is of, and the
	// way it goes.
	const parsedOf = (m) => {
		const args = refArgs(m.cue), p = parseMotion(m.who || 'camera', args || [m.kind]);
		if (!args && m.who === 'animate') {
			p.surfaces = (m.surface || '').split(' + ').filter(Boolean);
			p.way = m.way === 'reverse' ? 'reverse' : '';
		}
		return p;
	};

	// The directions of a cue as written, to change.
	const listOf = (cue) => (cue ? cue.directions.map(written) : []);
	// An edit that sets one direction of a cue (ref) to text, or takes it out.
	const setAt = (ref, text) => { const c = cueAt(ref.line), l = listOf(c); if (text) l[ref.index] = text; else l.splice(ref.index, 1); return { line: c.line, directions: l.join(' '), text: c.text || '' }; };
	// An edit that puts a direction on a step: on its cue, or on a cue of its
	// own above it.
	const addTo = (step, text) => {
		const c = mainCue(step);
		if (c) return { line: c.line, directions: [...listOf(c), text].join(' '), text: c.text || '' };
		return { above: state.steps[step].line, directions: text, text: '' };
	};
	// An edit that sets the direction of a name a step's cues have (or puts
	// it on the step), or takes it out (text '').
	const setNamed = (step, name, text, only) => {
		const cues = only ? [only] : cuesOf(step);
		for (const c of cues) {
			const k = (c.directions || []).findIndex((d) => d.name === name);
			if (k >= 0) return setAt({ line: c.line, index: k }, text);
		}
		return text ? (only ? { line: only.line, directions: [...listOf(only), text].join(' '), text: only.text || '' } : addTo(step, text)) : null;
	};
	// A direction where a cue has it: its cue and its words.
	const refArgs = (ref) => { const c = ref && cueAt(ref.line), d = c && c.directions[ref.index]; return d ? d.args : null; };

	// write sends edits: one, or several as one, which one undo takes back.
	// The video then plays what changed, unless it looks the same.
	async function write(edits, quiet) {
		edits = edits.filter(Boolean);
		if (!edits.length) return false;
		const was = JSON.stringify(state.timeline), version = state.version;
		writing++;
		const res = await ask(edits.length === 1 ? 'edit' : 'edits', edits.length === 1 ? edits[0] : edits).finally(() => { writing--; });
		if (res.error) { refused(res.error); return false; }
		take(res.state, quiet);
		if (state.version === version) { saved('Nothing changed: the file already says this.'); return true; }
		const same = was === JSON.stringify(state.timeline);
		saved('✓ Saved' + (same ? ' · the video looks the same: it already did this by itself' : quiet || !prefs.replays ? '' : ' · it plays again'));
		if (!quiet && !same) replay();
		return true;
	}
	// replay plays what is picked, and stops where it ends.
	function replay() {
		const s = spanOf();
		if (!s || !prefs.replays) return;
		replaying = { until: Math.min(total(), s.to) };
		tell('seek', { t: Math.max(0, s.from) });
		tell('play');
	}

	// --- The side: the one thing that is picked, and nothing else.
	const chip = (set, value, label, cls, title, ic) => '<button type="button" data-set="' + set + '" data-value="' + esc(value) + '" class="' + cls + (ic ? ' ic' : '') + '"' + (title ? ' title="' + esc(title) + '"' : '') + '>' + (ic ? sideIcon(ic) : '') + esc(label) + '</button>';
	// The side's icons: line drawings, as the menu's.
	const SI = {
		in: 'M2 8h8M7 5l3 3-3 3M13 3v10', out: 'M6 8h8M11 5l3 3-3 3M3 3v10', place: 'M8 8m-2.2 0a2.2 2.2 0 1 0 4.4 0a2.2 2.2 0 1 0-4.4 0M8 2v2M8 12v2M2 8h2M12 8h2',
		left: 'M13 8H3M7 4L3 8l4 4', right: 'M3 8h10M9 4l4 4-4 4', up: 'M8 13V3M4 7l4-4 4 4', down: 'M8 3v10M4 9l4 4 4-4',
		both: 'M2 8h12M5 5L2 8l3 3M11 5l3 3-3 3', together: 'M3 5h10M3 11h10', after: 'M2 5h5M9 11h5',
		blur: 'M8 8m-5 0a5 5 0 1 0 10 0a5 5 0 1 0-10 0', solid: 'M3 3h10v10H3z', clear: 'M3 3h10v10H3zM3 13L13 3',
		play: 'M5 3.5v9l7-4.5z', del: 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5', dup: 'M5 5h8v8H5zM3 10.5V3h7.5', back: 'M6 4L2.5 7.5 6 11M3 7.5h6.5a3.5 3.5 0 0 1 0 7H8',
		cut: 'M6 10l6-8M10 10L4 2M4.5 9.5a2 2 0 1 0 .01 0M11.5 9.5a2 2 0 1 0 .01 0', action: 'M5 3.5v9l7-4.5z',
	};
	SI.adopt = 'M8 2v7M4.5 5.5L8 9l3.5-3.5M3 12.5h10';
	const sideIcon = (name) => '<svg viewBox="0 0 16 16"><path d="' + (SI[name] || '') + '"/></svg>';
	// A section of the side that folds: its title, and in a line what it
	// holds; it stays open or folded as it was left.
	const opened = new Set();
	const fold = (id, title, summary, inner) => '<details class="sec" data-sec="' + id + '"' + (opened.has(id) ? ' open' : '') + '><summary><span>' + esc(title) + '</span><em>' + esc(summary || '') + '</em></summary>' + inner + '</details>';
	// A choice's look: filled where the cue says it, marked where the video
	// does it by itself.
	const look = (said, has) => (said ? 'set' : has ? 'now' : '');
	const timeField = (name, label, value, max, shown, min) => '<div class="field"><label>' + label + '</label><div class="time">' +
		'<input type="range" data-time="' + name + '" min="' + (min || 0) + '" max="' + max + '" step="0.1" value="' + value.toFixed(1) + '"><input type="number" data-time="' + name + '" min="' + (min || 0) + '" step="0.1" value="' + value.toFixed(1) + '"><em>s</em></div>' + (shown || '') + '</div>';
	const inFile = (ref) => { const c = ref && cueAt(ref.line); return fold('file', 'In the file', c ? 'line ' + c.line : 'by itself', '<div class="quiet">' + (c ? 'line ' + c.line + ' · <b>' + esc(written(c.directions[ref.index])) + '</b>' : 'nothing in the file: the video does this by itself') + '</div>'); };
	const cueInFile = (c) => fold('file', 'In the file', c ? 'line ' + c.line : 'nothing yet', '<div class="quiet">' + (c ? 'line ' + c.line + ' · <b>' + esc(listOf(c).join(' ')) + '</b> ' + esc(c.text || '') : 'nothing in the file yet') + '</div>');
	// What each does: what Go says of it (motion.go), the one place the docs,
	// the studio and axx validate take it from. In and out are the cut's own,
	// where only how near a scene is framed changes.
	const docOf = (who, kind) => (motionOf(who, kind) || {}).doc || { in: 'the camera comes nearer, where only how near the scene is framed changes', out: 'the camera draws back, where only how near the scene is framed changes', glide: 'the camera goes straight across the stage to the next scene', swing: 'the camera swings round to the next scene, drawing back on the way' }[kind] || '';
	const EASE = { smooth: 'gently', linear: 'at one pace', snap: 'fast, settling', whip: 'very fast, blurred' };
	// The sides a motion goes to.
	const sidesOf = () => ['left', 'right', 'up', 'down'];
	// A little picture of each, drawn: what goes, or where it was (a), and what
	// comes, or where it goes (b).
	const a = (css) => '<i class="a" style="' + css + '"></i>', b = (css) => '<i class="b" style="' + css + '"></i>';
	const box = 'left:30%;top:16%;width:40%;height:68%';
	const GLYPHS = {
		camera: {
			zoom: a('left:10%;top:8%;width:80%;height:84%;opacity:.45') + b('left:30%;top:28%;width:40%;height:44%'),
			move: a('left:8%;top:22%;width:44%;height:56%;opacity:.45') + b('left:46%;top:22%;width:44%;height:56%'),
			rotate: a('left:26%;top:18%;width:48%;height:64%;transform:perspective(60px) rotateY(22deg)'),
			fov: a('left:6%;top:8%;width:88%;height:84%;opacity:.35') + b('left:22%;top:20%;width:56%;height:60%;outline:1px solid #b89470'),
			focus: a('left:8%;top:22%;width:36%;height:56%;filter:blur(2px)') + b('left:54%;top:22%;width:36%;height:56%'),
		},
		animate: {
			cut: a('left:8%;top:18%;width:40%;height:64%') + b('right:8%;top:18%;width:40%;height:64%'),
			dissolve: a('left:18%;top:18%;width:54%;height:64%;opacity:.6') + b('right:18%;top:18%;width:54%;height:64%;opacity:.5'),
			slide: a('left:8%;top:18%;width:60%;height:64%') + b('left:42%;top:18%;width:56%;height:64%'),
			wipe: a('left:8%;top:18%;right:8%;height:64%') + b('left:8%;top:18%;width:46%;height:64%;border-radius:3px 0 0 3px'),
			iris: a('left:8%;top:18%;right:8%;height:64%') + b('left:34%;top:22%;width:32%;height:56%;border-radius:50%'),
			blur: a('left:14%;top:18%;right:14%;height:64%;filter:blur(3px)'),
			scale: a('left:6%;top:8%;right:6%;height:84%;opacity:.45') + b('left:32%;top:30%;width:36%;height:40%'),
			spin: a('left:42%;top:14%;width:16%;height:72%') + b('left:20%;top:14%;width:4%;height:72%;opacity:.5') + b('right:20%;top:14%;width:4%;height:72%;opacity:.5'),
			flip: a('left:26%;top:44%;width:48%;height:10%') + b(box + ';opacity:.3'),
			turn: a(box + ';opacity:.3') + b(box + ';transform:perspective(50px) rotateY(-24deg)'),
			move: a('left:10%;top:16%;width:30%;height:52%;opacity:.3') + b('left:56%;top:30%;width:30%;height:52%'),
			morph: a('left:10%;top:14%;width:18%;height:72%;opacity:.5') + b('left:38%;top:22%;width:54%;height:56%'),
			merge: a('left:8%;top:14%;width:84%;height:72%;opacity:.25') + b('left:8%;top:24%;width:44%;height:52%') + a('left:56%;top:24%;width:36%;height:52%;opacity:.7'),
		},
	};
	const glyph = (shelf, name) => (GLYPHS[shelf === 'camera' ? 'camera' : 'animate'] || {})[name] || a('left:22%;top:18%;width:56%;height:64%');
	const big = (shelf, name, says, auto) => '<div class="big" title="' + esc(says || '') + '"><div class="th">' + glyph(shelf, name) + '</div><div><b>' + esc(name) + (auto ? '<em>by itself</em>' : '') + '</b></div></div>';
	const headOf = (title, where) => '<p class="what">' + esc(title) + '</p><p class="where">' + esc(where || '') + '</p>';
	const acts = (...extra) => '<div class="acts"><button type="button" data-act="play" title="Play it (Space)">' + sideIcon('play') + '</button>' + extra.filter(Boolean).join('') + '</div>';
	const ACT_ICON = { adopt: 'adopt', remove: 'del', duplicate: 'dup', auto: 'back', ranlike: 'back', show: 'action', leave: 'cut' };
	const act = (name, label) => (ACT_ICON[name] ? '<button type="button" data-act="' + name + '" class="' + (name === 'remove' ? 'del' : '') + '" title="' + esc(label + (name === 'remove' ? ' (Delete)' : '')) + '">' + sideIcon(ACT_ICON[name]) + '</button>' : '<button type="button" data-act="' + name + '">' + label + '</button>');
	// A number to set: a slider and a box, which are one, and what it is
	// in. from says where the value comes from.
	const numField = (name, label, value, min, max, step, unit, from) => '<div class="field"><label>' + label + (from || '') + '</label><div class="time">' +
		'<input type="range" data-time="' + name + '" min="' + min + '" max="' + max + '" step="' + step + '" value="' + value + '"><input type="number" data-time="' + name + '" min="' + min + '" step="' + step + '" value="' + value + '"><em>' + unit + '</em></div></div>';
	// Where an option's value comes from: the cue (with a way back to what it
	// would be without), the project, or the motion itself.
	function fromOf(who, p, name) {
		const v = valueOf(who, p, name);
		if (v.from !== 'cue') return '<span class="from" title="' + (v.from === 'project' ? 'Your project\'s default, from axx.yaml' : 'The default') + '">' + (v.from === 'project' ? 'project' : '') + '</span>';
		const without = valueOf(who, { ...p, opts: { ...p.opts, [name]: undefined } }, name);
		return '<span class="from set"><a data-reset="' + name + '" title="Back to ' + esc(without.value || 'none') + ': take it out of the cue">↺</a></span>';
	}
	// The field of one option of a motion, as what it is.
	function optionField(who, p, name) {
		const v = valueOf(who, p, name), from = fromOf(who, p, name), set = v.from === 'cue';
		const pickOne = (label, list, says, icons) => '<div class="field"><label>' + label + from + '</label><div class="chips">' + list.map((x) => chip(name, x, icons ? '' : x, look(set && v.value === x, !set && v.value === x), icons ? x : says ? says[x] : '', icons ? x : '')).join('') + '</div></div>';
		switch (name) {
			case 'angle': { const n = number(v.value); return numField('angle', 'Angle', n, 0, Math.max(90, Math.ceil(n / 90) * 90 + 90), 1, '°', from); }
			case 'near': return v.value ? numField('near', 'How near', number(v.value), 0.2, 4, 0.05, '×', from) : '<div class="field"><label title="As near as fills the picture with what it is of">How near' + from + '</label>' + numField('near', '', 1.6, 0.2, 4, 0.05, '×', '').replace('<div class="field"><label></label>', '') + '</div>';
			case 'by': return numField('by', 'How far', number(v.value), 0, 60, 0.5, '%', from);
			case 'place': return '<div class="field"><label title="Right-click the picture to pick a place">Place' + from + '</label><p class="why">' + esc(v.value || 'none') + '</p></div>';
			case 'side': return pickOne('Side', sidesOf(who, p.kind), null, true);
			case 'ease': return pickOne('Ease', state.names.eases, EASE);
			case 'for': return numField('for', 'Length', number(v.value), 0.1, Math.max(6, Math.ceil(number(v.value) * 2)), 0.1, 's', from);
		}
		return '';
	}

	// Forward, from how it is to the animation's end, or reverse, played back.
	const goesField = (p, motion) => ((motion.ways || []).includes('reverse') ? '<div class="field"><label>Goes</label><div class="chips">' +
		chip('way', 'forward', 'forward', look((p.way || 'forward') === 'forward', false), 'From how it is to the animation\'s end', 'right') + chip('way', 'reverse', 'reverse', look(p.way === 'reverse', false), 'Played back: to how it is, from the animation\'s end', 'left') + '</div></div>' : '');
	// A motion's options, folded, with their values in a line.
	function optionsFold(who, p, motion) {
		const list = (motion.takes || []).filter((o) => o.name !== 'place' || who === 'camera');
		if (!list.length) return '';
		const sum = list.map((o) => { const v = valueOf(who, p, o.name).value; return v && o.name === 'angle' ? v.replace('deg', '°') : v; }).filter(Boolean).join(' · ');
		return fold('options', 'Options', sum, list.map((o) => optionField(who, p, o.name)).join(''));
	}
	function inspector() {
		const el = $('inspector');
		if (document.activeElement && el.contains(document.activeElement) && /TEXTAREA|INPUT/.test(document.activeElement.tagName) && typing) return;
		let html = '';
		if (!sel) {
			html = '<p class="nothing">Nothing is picked.</p><p class="nothing">Click a block on the timeline to change it, or right-click it for more.</p><p class="nothing">To add something, right-click a place on a track.</p>';
		} else if (sel.kind === 'move') html = sideOfMove();
		else if (sel.kind === 'scene' || sel.kind === 'cardtr' || sel.kind === 'thing') html = sideOfTransition();
		else if (sel.kind === 'line') html = sideOfLine();
		else if (sel.kind === 'step') html = sideOfStep();
		else if (sel.kind === 'call') html = sideOfCall();
		else if (sel.kind === 'card') html = sideOfCard();
		else if (sel.kind === 'picture') html = sideOfPicture();
		else if (sel.kind === 'take') html = sideOfTake();
		else if (sel.kind === 'recat') html = sideOfRecordAt();
		html += '<div class="refused" id="refused" hidden></div>';
		const scroll = el.scrollTop;
		el.innerHTML = html;
		el.scrollTop = scroll;
	}

	// A move of the camera, or of a surface: what it does (from Go), what it
	// is of, every option it takes with where its value comes from, and when.
	function sideOfMove() {
		const m = pickedMove();
		if (!m) return headOf('Move', '') + '<p class="hint keep">That move is no longer there.</p>';
		const who = m.who, p = parsedOf(m), motion = motionOf(who, m.kind) || { takes: [], surfaces: 0 };
		let html = headOf(who === 'camera' ? 'Camera' : 'Animation · ' + m.surface, 'at ' + clock(m.start) + ' · takes ' + short(m.over)) + big(who, m.kind, docOf(who, m.kind));
		// What the camera looks at, goes round or has sharp: what the picture
		// shows there, where the step acts, or the whole picture.
		if (who === 'camera' && motion.anchor) {
			const segs = segments(), i = segs.findIndex((s) => s.start <= m.start + 1e-6 && s.end > m.start), pic = inPicture(segs[Math.max(0, i)]) || { surfaces: [], window: '' };
			const things = [...pic.surfaces, ...(pic.window ? ['window'] : [])], named = p.surfaces[0] || '';
			const none = m.kind === 'focus' ? 'everything sharp' : m.kind === 'rotate' ? 'the middle' : 'where it looks now';
			html += '<div class="field"><label title="What it looks at, goes round or has sharp; right-click the picture for a place">Anchor</label><div class="chips">' + chip('surface', '', none, look(!named && !p.opts.place, false)) +
				things.map((t) => chip('surface', t, t, look(named === t, false))).join('') +
				(m.kind === 'zoom' ? chip('surface', 'step', 'where the step acts', look(named === 'step', false)) : '') + chip('surface', 'everything', 'the whole stage', look(named === 'everything', false)) +
				'</div><p class="why">Right-click the picture to anchor it on a place.</p></div>';
		}
		// What an animation animates, and the way it goes.
		if (who === 'animate' && m.surface === 'card') {
			// A card's animation is on the card's own cue; in or out, it is how
			// the card comes in or goes out, on its chips.
			html += '<div class="field"><label>Of</label><div class="chips">' + chip('surface', 'card', 'card', look(true, false)) + '</div></div>';
			html += goesField(p, motion);
		} else if (who === 'animate') {
			const named = p.surfaces.length ? p.surfaces : (m.surface || '').split(' + '), rows = rowsOf().filter((r) => r !== 'card');
			html += '<div class="field"><label title="Press several to animate them together">Of</label><div class="chips">' + [...rows, 'everything'].map((t) => chip('surface', t, t, look(named.includes(t), false))).join('') + '</div></div>';
			html += goesField(p, motion);
		}
		html += numField('start', 'Starts', +m.start.toFixed(1), 0, Math.ceil(total()), 0.1, 's', '');
		html += optionsFold(who, p, motion);
		const comes = ['spin', 'flip'].includes(m.kind) && !m.way;
		html += '<p class="hint">' + (who === 'camera' ? 'Then the camera stays here until the next move.' : m.way === 'out' ? 'Then it is gone, until it comes in again.' : comes ? 'Then it is as it was.' : 'Then it stays so until its next animation.') + '</p>';
		if (m.who === 'animate' && !(m.cue && m.cue.line)) return html + acts(act('adopt', 'Adopt: write it into the file as a cue of its own')) + inFile(m.cue);
		return html + acts(act('duplicate', 'Duplicate'), act('remove', 'Remove')) + inFile(m.cue);
	}

	// A transition: of the whole picture, of one surface (or one into
	// another), or of a card; the cue's, or the video's own.
	function sideOfTransition() {
		const t = transitionPicked();
		if (!t) return headOf('Transition', '') + '<p class="hint keep">It is no longer there.</p>';
		const c = t.c, kind = c.tr.kind, p = t.ref ? parseMotion('animate', refArgs(t.ref) || [kind]) : { kind, surfaces: [], opts: {} };
		const title = t.card ? (t.part === 'out' ? 'The card goes out' : 'The card comes in') : t.on ? 'Animation · ' + t.on : c.first ? 'The video opens' : t.part === 'out' ? 'The scene goes out' : t.part === 'in' ? 'The scene comes in' : 'The scene changes';
		const where = t.card ? t.card.text : c.first ? c.to + ' comes in at ' + clock(c.at) : (c.from || 'nothing') + ' → ' + (c.to || 'nothing') + ' at ' + clock(c.at);
		let html = headOf(title, where);
		if (kind !== 'cut') html += big('animate', kind, docOf('animate', kind), !t.ref);
		if (kind === 'cut') html += '<p class="hint keep">No animation here. Pick one in the library to add it.</p>';

		const motion = motionOf('animate', kind);
		if (motion && kind !== 'cut') html += optionsFold('animate', p, motion);
		else if (!motion && kind !== 'cut') html += '<p class="hint">It takes ' + short(c.tr.over || 0.5) + '.</p>';
		html += '<p class="hint">Pick another in the library on the left, or drop one on it.</p>';
		if (!t.ref && kind !== 'cut') return html + acts(act('adopt', 'Adopt: write it into the file as a cue of its own')) + inFile(t.ref);
		return html + acts(kind !== 'cut' ? act('remove', 'Remove') : '', t.ref && state.timeline.autoBy ? act('auto', 'Back to what auto has') : '') + inFile(t.ref);
	}

	function sideOfLine() {
		const texts = cuesOf(sel.step).filter((c) => c.text), cue = texts[0] || null, s = sayingPicked(), step = state.steps[sel.step];
		let html = headOf('Narration', step ? step.keyword + ' ' + step.text : '');
		(texts.length ? texts : [null]).forEach((c, i) => { html += '<textarea data-words="' + i + '" spellcheck="true" placeholder="Type what the audience reads here.">' + esc(c ? c.text : '') + '</textarea>'; });
		if (cue) {
			const atD = dir(cue, 'at'), forD = dir(cue, 'for');
			html += timeField('sayat', 'Shows at', atD ? seconds(atD.args[0]) : 0, 10, '') +
				timeField('sayfor', 'Stays', forD ? seconds(forD.args[0]) : s ? s.end - s.start : 3, 15, '', 0.5);
		}
		return html + acts(cue ? act('remove', 'Remove') : '') + cueInFile(cue);
	}

	function sideOfStep() {
		const step = state.steps[sel.step], cue = mainCue(sel.step), b = beatOf(sel.step);
		let html = headOf('Step', step ? step.keyword + ' ' + step.text : '');
		if (!ranStep(sel.step)) return html + '<p class="hint keep">The last run did not get to this step: run the demo again to have it.</p>' + cueInFile(cue);
		if (!b) return html + '<p class="hint keep">The video leaves this step out: it runs, and the picture does not show it.</p><div class="acts">' + act('show', 'Bring it back into the video') + '</div>' + cueInFile(cue);
		const seg = b.seg, plays = seg.end - seg.start - (seg.lead || 0), pause = cuesOf(sel.step).map((c) => dir(c, 'pause')).find(Boolean), holds = pause ? seconds(pause.args[0] || '2s') : 0, s = sayingPicked();
		const waits = b.end - seg.end - holds;
		const why = s && waits > 0.15 ? '<p class="why">The picture already waits ' + short(waits) + ' after the step, so that the line can be read. A hold adds only past that.</p>' : '';
		html += timeField('lasts', 'Plays', plays, Math.max(10, Math.ceil(plays * 2)), '') + timeField('pause', 'Holds after', holds, 10, why);
		return html + acts(cuesOf(sel.step).some((c) => dir(c, 'lasts')) ? act('ranlike', 'As it ran') : '', act('leave', 'Leave it out of the video')) + cueInFile(cue);
	}

	function sideOfCard() {
		const cue = cueAt(sel.line), seg = cardSpan(sel.line), stays = seg ? seg.end - seg.start : 3, said = readCardArgs((dir(cue, 'card') || {}).args || []);
		return headOf('Card', 'line ' + sel.line) + '<textarea data-words="card" spellcheck="true" placeholder="What the card says">' + esc(cue ? cue.text : '') + '</textarea>' +
			timeField('card', 'Stays', stays, Math.max(10, Math.ceil(stays * 2)), '', 0.5) +
			numField('cardsize', '<span title="100%: the whole picture, and the video waits for it. Smaller: beside the others, and the video goes on">Size</span>', Math.round(said.scale * 100), 10, 100, 5, '%', '') +
			(said.scale < 1 ? '<div class="field"><label>Stands at</label><div class="chips">' + PLACES.map((p) => chip('cardplace', p, p, look((said.place || 'right') === p, false))).join('') + '</div></div>' : '') +
			'<div class="field"><label>Behind</label><div class="chips">' + [['blur', 'the stage, out of focus'], ['solid', 'a ground of its own'], ['clear', 'the stage as it is']].map(([v, l]) => chip('cardbg', v, v, look((seg && seg.background || 'blur') === v && (v !== 'blur' || !!(dir(cue, 'card').args || []).find((a) => a === 'blur')), (seg && seg.background || 'blur') === v), l, v)).join('') + '</div></div>' +
			'<p class="hint">Drag it to any moment. Right-click it to animate it.</p>' + acts(act('remove', 'Remove')) + cueInFile(cue);
	}

	function sideOfPicture() {
		const seg = segments()[sel.seg] || segments().find((s) => Math.abs(s.start - sel.at) < 0.06), p = inPicture(seg);
		if (!p) return headOf('Picture', '');
		const step = stepOf(seg, seg.start), cue = mainCue(step), st = state.steps[step];
		const where = 'from: ' + (st ? st.keyword + ' ' + st.text : '');
		if (sel.row === 'window') {
			const win = cuesOf(step).map((c) => dir(c, 'window')).find(Boolean);
			const place = (x) => chip('window', x, x, look(win && win.args[0] === x, !win && p.where === x));
			return headOf('Window', 'the ' + p.window + ' · ' + where) + '<div class="field"><label>Stands at</label><div class="places"><span></span>' + place('top') + '<span></span>' + place('left') + '<span class="mid">diagram</span>' + place('right') + '<span></span>' + place('bottom') + '<span></span></div></div>' +
				'<p class="hint">It stays there until another line moves it.</p>' + acts() + cueInFile(cue);
		}
		const show = cuesOf(step).map((c) => dir(c, 'show')).find(Boolean), shown = show ? show.args.join(' ').split(/[+\s]+/).filter(Boolean) : [];
		let html = headOf('Picture', where) + '<div class="field"><label title="Press two to have them side by side">Shows</label><div class="chips">' + chip('show', 'auto', 'by itself', look(shown.includes('auto'), !show)) +
			state.names.surfaces.map((n) => chip('show', n, n, look(shown.includes(n), !show && p.surfaces.includes(n)))).join('') + '</div></div>';
		if (p.surfaces.includes('diagram') && state.names.diagrams.length > 1) {
			const d = cuesOf(step).map((c) => dir(c, 'diagram')).find(Boolean), is = p.diagram || state.names.diagrams[0];
			html += '<div class="field"><label>Diagram</label><div class="chips">' + state.names.diagrams.map((n) => chip('diagram', n, n, look(d && d.args[0] === n, !d && is === n))).join('') + '</div></div>';
		}
		return html + '<p class="hint">Press two to have them side by side. It stays so until another line changes it.</p>' + acts() + cueInFile(cue);
	}

	// A take: when it plays, and for how long; where it goes on past its
	// step, the picture can hold for it.
	function sideOfTake() {
		const r = takeOf(sel.id);
		if (!r) return headOf('Recording', '') + '<p class="hint keep">It is no longer there.</p>';
		let html = headOf(recName(r.track), clock(r.start) + ' · ' + short(r.end - r.start) + (r.count ? ' · ' + r.count + (r.track === 'face' ? ' pictures' : r.count === 1 ? ' stroke' : ' strokes') : ''));
		html += numField('tstart', 'Starts', +r.start.toFixed(1), 0, Math.ceil(total()), 0.1, 's', '');
		if (r.past) html += '<div class="field"><label title="The picture holds after the step it starts in until the recording ends: a [pause] on the step\'s cue, and everything after it later">Past its step by ' + short(r.past) + '</label><div class="chips"><button type="button" data-act="hold">Hold the step for it</button></div></div>';
		if (r.from > 0.01 || r.to < r.seconds - 0.01) html += '<p class="hint keep">Plays ' + short(r.from) + ' to ' + short(r.to) + ' of its ' + short(r.seconds) + '.</p>';
		return html + acts(act('remove', 'Remove'));
	}
	// A moment of the video to record from: what to record, and Record.
	function sideOfRecordAt() {
		let html = headOf('Record', 'from ' + clock(sel.at));
		const pill = (name, value, label) => '<button type="button" class="pill' + ((value === true ? takes[name] : takes[name] === value) ? ' on' : '') + '" data-take="' + name + '" data-value="' + value + '">' + label + '</button>';
		html += recording ? '<div class="record"><button type="button" class="rec" data-stop>■ Stop</button><span class="level"><i></i></span><span class="took">0.0 s</span></div><p class="hint keep">' +
			[takes.voice ? 'Speak.' : '', takes.pen === 'pen' ? 'Press and draw on the picture.' : takes.pen === 'point' ? 'Press and move on the picture to point.' : '', 'The video plays from here meanwhile.'].filter(Boolean).join(' ') + '</p>'
			: '<div class="record">' + pill('voice', true, 'voice') + pill('face', true, 'face') + pill('pen', 'pen', 'pen') + pill('pen', 'point', 'pointer') + '</div>' +
			'<div class="record" style="margin-top:10px"><button type="button" class="rec" data-record>● Record</button></div>';
		return html;
	}
	// recordOn has what is recorded be one track's, where a track's row is
	// picked to record from.
	function recordOn(track) {
		takes.voice = track === 'voice';
		takes.face = track === 'face';
		takes.pen = track === 'pen' ? 'pen' : track === 'point' ? 'point' : '';
		store('axx-studio-takes', takes);
	}
	// takeAct changes a take: moved, trimmed, removed, held for.
	async function takeAct(what, params) {
		const q = new URLSearchParams(params).toString();
		const res = await (await fetch(what === 'remove' ? 'takes?' + q : 'takes/' + what + '?' + q, { method: what === 'remove' ? 'DELETE' : 'POST' })).json();
		if (res.error) { refused(res.error); timeline(); return false; }
		take(res.state);
		saved({ move: '✓ Moved', trim: '✓ Trimmed', remove: '✓ The recording is removed', hold: '✓ The step holds for it' }[what] || '✓ Saved');
		if (what === 'remove') { sel = null; timeline(); inspector(); library(); }
		return true;
	}

	// --- The calls: [cut] has the video leave out the steps from it on, and
	// [action] has it show them again. Each step's call, and whether the video
	// shows it.
	const callOf = (i) => { for (const c of cuesOf(i)) for (const d of c.directions) if (d.name === 'cut' || d.name === 'action') return d.name; return ''; };
	function shownSteps() {
		let on = true;
		return state.steps.map((_, i) => { const c = callOf(i); if (c === 'cut') on = false; if (c === 'action') on = true; return on; });
	}
	// The runs of steps the video leaves out: from, to, and where in the
	// video they would be.
	function leftOut() {
		const shown = shownSteps(), starts = state.timeline.starts || [], out = [];
		shown.forEach((on, i) => {
			if (on) return;
			const run = out[out.length - 1];
			if (run && run.to === i - 1) run.to = i; else out.push({ from: i, to: i, at: Math.max(0, starts[i] >= 0 ? starts[i] : 0) });
		});
		return out;
	}
	// setShown has the video show step k, or leave it out, and the other steps
	// as they were: the calls go where the steps it shows begin and end, and
	// nowhere else.
	async function setShown(k, show) {
		const want = shownSteps();
		want[k] = show;
		return showOnly(want, show ? '✓ The step is back in the video' : '✓ The step is left out of the video');
	}
	// showOnly has the video show the steps want says, each true or false,
	// with the calls written where what it shows changes.
	async function showOnly(want, done) {
		const was = shownSteps(), edits = [];
		want.forEach((on, i) => {
			// Only where what it shows changes, at the step or before it.
			if (on === was[i] && (i === 0 || want[i - 1] === was[i - 1])) return;
			const call = i === 0 ? (on ? '' : 'cut') : on !== want[i - 1] ? (on ? 'action' : 'cut') : '';
			if (call === callOf(i)) return;
			// The step's calls go, and the one it needs is on its first cue.
			let placed = !call;
			for (const c of cuesOf(i)) {
				const l = listOf(c).filter((d) => d !== '[cut]' && d !== '[action]');
				if (!placed && c === mainCue(i)) { l.unshift('[' + call + ']'); placed = true; }
				if (l.join(' ') !== listOf(c).join(' ')) edits.push({ line: c.line, directions: l.join(' '), text: c.text || '' });
			}
			if (!placed) edits.push({ above: state.steps[i].line, directions: '[' + call + ']', text: '' });
		});
		// From the bottom of the file up, so that a line put in moves none
		// of the others.
		edits.sort((a, b) => (b.line || b.above) - (a.line || a.above));
		if (!edits.length) { timeline(); return false; }
		const later = want.some((on, i) => on && !was[i] && !ranStep(i));
		if (await write(edits)) { timeline(); inspector(); saved(done + (later ? '. The run did not get to some of them: run the demo again to have them' : '')); return true; }
		return false;
	}
	const ranStep = (i) => !!state.steps[i] && !!state.steps[i].status && state.steps[i].status !== 'skipped';

	// --- The run: the timeline's other view. The whole run, laid out as the
	// video would show it if it left out no step: the steps the video leaves
	// out among the others, hatched, and the calls where they are, to drag
	// from one step to another. What a step the run did not get to would be
	// is unknown: each is a slot of its own after the end.
	let view = 'video';
	const RUN_SLOT = 2;
	const runData = () => state.run || { duration: 0, steps: [], cards: [] };
	function runSpan(i) {
		const r = runData(), s = r.steps[i] || { start: r.duration, end: r.duration };
		if (ranStep(i) || s.end - s.start > 0.01) return s;
		let n = 0;
		for (let k = 0; k < i; k++) if (!ranStep(k)) n++;
		return { start: r.duration + n * RUN_SLOT, end: r.duration + (n + 1) * RUN_SLOT };
	}
	const runAll = () => { let end = runData().duration || 0; state.steps.forEach((_, i) => { end = Math.max(end, runSpan(i).end); }); return end || 1; };
	const runShown = () => runAll() * 1.05;
	const runTimeAt = (x) => { const box = lanes.getBoundingClientRect(); return clamp((x - box.left) / box.width, 0, 1) * runShown(); };
	// The calls as they act: where the video stops showing the steps, and
	// where it shows them again.
	function callsInRun() {
		const shown = shownSteps(), out = [];
		shown.forEach((on, i) => { if (on !== (i === 0 ? true : shown[i - 1])) out.push({ step: i, call: on ? 'action' : 'cut' }); });
		return out;
	}
	// Where a moment of the video is in the run, and the moment of the video
	// a moment of the run is (where the video would have it, for a step it
	// leaves out).
	function runAt(t) {
		const starts = state.timeline.starts || [], shown = shownSteps();
		let i = -1;
		for (let k = 0; k < state.steps.length; k++) if (shown[k] && starts[k] >= 0 && starts[k] <= t + 1e-6) i = k;
		if (i < 0) return 0;
		const s = runSpan(i);
		return Math.min(s.start + (t - starts[i]), s.end);
	}
	function videoAt(rt) {
		const starts = state.timeline.starts || [], shown = shownSteps();
		let i = 0;
		for (let k = 0; k < state.steps.length; k++) if (runSpan(k).start <= rt + 1e-6) i = k;
		if (shown[i] && starts[i] >= 0) return clamp(starts[i] + (rt - runSpan(i).start), 0, total());
		const run = leftOut().find((x) => x.from <= i && i <= x.to);
		return run ? run.at : 0;
	}
	function runTimeline() {
		const all = runAll(), pct = (v) => (clamp(v, 0, runShown()) / runShown() * 100).toFixed(3) + '%';
		const span = (a, b, least) => 'left:' + pct(a) + ';width:max(' + pct(Math.max(0, b - a)) + ', ' + (least || 4) + 'px)';
		const shown = shownSteps(), k = sel ? sel.kind : '', starts = state.timeline.starts || [];
		const every = [1, 2, 5, 10, 15, 30, 60].find((x) => all / x <= 14 * zoom) || 120;
		let ruler = '';
		for (let t = 0; t < all; t += every) ruler += '<span style="left:' + pct(t) + '">' + Math.floor(t / 60) + ':' + String(Math.floor(t % 60)).padStart(2, '0') + '</span>';
		// The steps, and the cards between them.
		let steps = '';
		for (const c of runData().cards) steps += '<div class="blk card" style="' + span(c.start, c.end) + '" title="A card"><span>' + esc((cueAt(c.line) || {}).text || 'Card') + '</span></div>';
		state.steps.forEach((st, i) => {
			const s = runSpan(i), on = shown[i], ran = ranStep(i);
			steps += '<div class="blk step run' + (on ? '' : ' out') + (ran ? '' : ' norun') + (st.status === 'failed' ? ' failed' : '') + (k === 'step' && sel.step === i ? ' sel' : '') + '" data-runstep="' + i + '" style="' + span(s.start, s.end, 6) + '" title="' +
				esc(st.keyword + ' ' + st.text + (on ? '' : ' · left out of the video') + (ran ? '' : ' · the run did not get to it: run the demo again to have it')) + '"><span>' + esc(st.keyword + ' ' + st.text) + '</span></div>';
		});
		// The calls, where they act.
		let calls = '';
		for (const c of callsInRun()) {
			calls += '<div class="blk call ' + c.call + (k === 'call' && sel.step === c.step ? ' sel' : '') + '" data-call="' + c.step + '" data-drag="call" style="left:' + pct(runSpan(c.step).start) + '" title="' +
				(c.call === 'cut' ? 'Cut: the video leaves out the steps from here. Drag it to another step.' : 'Action: the video shows the steps again from here. Drag it to another step.') + '">' + ICON[c.call] + '<span>' + c.call + '</span></div>';
		}
		// What of the run is in the video, and where.
		let inVideo = '';
		for (let i = 0; i < shown.length; i++) {
			if (!shown[i]) continue;
			let j = i;
			while (j + 1 < shown.length && shown[j + 1]) j++;
			const from = starts[i] >= 0 ? starts[i] : 0, next = shown.findIndex((on, x) => x > j && on), to = next >= 0 && starts[next] >= 0 ? starts[next] : total();
			inVideo += '<div class="blk invideo" style="' + span(runSpan(i).start, runSpan(j).end) + '" title="In the video from ' + clock(from) + ' to ' + clock(to) + '"><span>' + clock(from) + ' – ' + clock(to) + '</span></div>';
			i = j;
		}
		$('names').innerHTML = '<div>Calls</div><div>Steps</div><div>In the video</div>';
		const lanes_ = $('lanes');
		lanes_.style.width = (zoom * 100) + '%';
		lanes_.innerHTML = '<div class="ruler">' + ruler + '</div>' +
			'<div class="lane" data-part="calls">' + (calls || '<span class="none">No calls: the video shows every step. Right-click a step to leave it out.</span>') + '</div>' +
			'<div class="lane runsteps" data-part="runsteps">' + steps + '</div>' +
			'<div class="lane" data-part="invideo">' + inVideo + '</div>' +
			'<div class="end" style="left:' + pct(all) + '" title="The run ends here"></div>' +
			'<div class="head" id="head"></div>';
		head();
	}
	// runPick picks what is under the pointer in the run, and says the
	// moment of the video to show.
	function runPick(rt, target) {
		const blk = target.closest('.blk');
		if (blk && blk.dataset.runstep !== undefined) {
			const i = +blk.dataset.runstep;
			sel = { kind: 'step', step: i };
			const starts = state.timeline.starts || [];
			return shownSteps()[i] && starts[i] >= 0 ? starts[i] : videoAt(rt);
		}
		if (blk && blk.dataset.call !== undefined) { sel = { kind: 'call', step: +blk.dataset.call }; return null; }
		if (!target.closest('.ruler')) sel = null;
		return videoAt(rt);
	}
	// dragCall moves a call to the step nearest the pointer: what lies
	// between where it was and where it goes goes the other side's way.
	function dragCall(p, rt, e, done) {
		const from = +p.el.dataset.call, call = p.el.classList.contains('cut') ? 'cut' : 'action', n = state.steps.length;
		let j = from, best = Infinity;
		for (let x = 0; x <= n; x++) { const d = Math.abs((x < n ? runSpan(x).start : runAll()) - rt); if (d < best) { best = d; j = x; } }
		p.el.style.left = ((j < n ? runSpan(j).start : runAll()) / runShown() * 100).toFixed(3) + '%';
		const st = state.steps[j];
		tip.hidden = false;
		tip.textContent = st ? call + ' before: ' + st.keyword + ' ' + st.text : call + ' at the end';
		tip.style.left = clamp(e.clientX + 12, 8, innerWidth - 280) + 'px';
		tip.style.top = (lanes.getBoundingClientRect().top - 30) + 'px';
		if (!done) return;
		tip.hidden = true;
		if (j === from) return timeline();
		const want = shownSteps(), side = call === 'action';
		for (let x = Math.min(j, from); x < Math.max(j, from); x++) want[x] = j < from ? side : !side;
		return showOnly(want, '✓ The ' + call + ' is moved');
	}
	// The steps from i on, to the next call: what a call put there acts on.
	function fromHere(i, show) {
		const want = shownSteps();
		for (let x = i; x < want.length && (x === i || want[x] !== show); x++) want[x] = show;
		return showOnly(want, show ? '✓ The steps are back in the video from here' : '✓ The steps are left out from here');
	}
	// A call's side: what it does, and Remove.
	function sideOfCall() {
		const c = callsInRun().find((x) => x.step === sel.step);
		if (!c) return headOf('Call', '') + '<p class="hint keep">It is no longer there.</p>';
		const st = state.steps[c.step], shown = shownSteps();
		let n = 0;
		for (let x = c.step; x < shown.length && shown[x] === (c.call === 'action'); x++) n++;
		return headOf(c.call === 'cut' ? 'Cut' : 'Action', 'before ' + st.keyword + ' ' + st.text) +
			'<p class="hint keep" title="' + (c.call === 'cut' ? 'They run, and the picture does not show them. ' : '') + 'Drag it on the run to another step.">' + (c.call === 'cut' ? 'Leaves out ' : 'Shows again ') + (n === 1 ? '1 step' : n + ' steps') + '</p>' +
			'<div class="acts">' + act('remove', 'Remove') + '</div>' + cueInFile(mainCue(c.step));
	}
	// Removing a call: a cut's steps are back; past an action's, the steps
	// before it go on being left out.
	function removeCall() {
		const c = callsInRun().find((x) => x.step === sel.step);
		if (!c) return null;
		sel = null;
		return fromHere(c.step, c.call === 'cut');
	}

	// --- The library: every move of the camera and every animation, each
	// with a picture and what Go says it does. A click uses one on what is
	// picked: another way for a move or an animation that is picked; a move of
	// the camera with nothing of its kind picked is put where the video is,
	// and an animation on the surface whose row is picked. Each can be
	// dragged onto the timeline: an animation onto a surface's row.
	let shelf = 'camera';
	const SHELVES = [['camera', 'Camera'], ['animate', 'Animations']];
	function shelfOf() {
		if (!sel) return null;
		if (sel.kind === 'move') return sel.who;
		if (['card', 'cardtr', 'scene', 'thing'].includes(sel.kind)) return 'animate';
		return null;
	}
	// The motions on a shelf: the camera's, or the animations that suit what
	// is picked (a card's ways for a card, those that change a scene for
	// where the scene changes).
	function shelfList() {
		const all = (who) => ((state.names.motions || {})[who] || []);
		if (shelf === 'camera') return all('camera');
		if (sel && sel.kind === 'cardtr') return all('animate').filter((m) => (m.ways || []).includes(sel.part || 'in'));
		if (sel && sel.kind === 'card') return all('animate').filter((m) => (m.ways || []).includes('forward'));
		if (sel && sel.kind === 'scene' && sel.part) return all('animate').filter((m) => (m.ways || []).includes(sel.part));
		if (sel && sel.kind === 'scene') return all('animate').filter((m) => (m.ways || []).includes('scene'));
		// How one surface comes, goes or goes to the next scene: what goes
		// so on a surface (not glide or swing, which are the whole scene's).
		if (sel && sel.kind === 'thing') return all('animate').filter((m) => (m.ways || []).includes('scene') && !m.pose && ((m.ways || []).includes('forward') || m.each));
		return all('animate').filter((m) => (m.ways || []).includes('forward') || (m.ways || []).includes('scene'));
	}
	function library(looking) {
		if (!state) return;
		const own = shelfOf();
		if (own && !looking) shelf = own;
		if (!moving() && shelf === 'camera') shelf = 'animate';
		const picked = sel && sel.kind === 'move' ? pickedMove() : null;
		const tr = sel && ['scene', 'thing', 'cardtr'].includes(sel.kind) ? transitionPicked() : null;
		const now = picked ? picked.kind : tr ? tr.c.tr.kind : '';
		const hint = {
			camera: 'What the camera does: it moves, and every surface looks different from where it is. Click one to put it where the video is, or drag it onto the Camera track.',
			animate: sel && ['scene', 'thing', 'cardtr', 'card'].includes(sel.kind) ? 'How the picked one comes, goes or changes.' : 'What a surface does, or the whole stage. Click a surface\'s row under Picture, then one of these; or drag one onto a row.',
		}[shelf];
		$('library').innerHTML = '<div class="tabs">' + SHELVES.filter(([t]) => moving() || t !== 'camera').map(([t, label]) => '<button type="button" data-tab="' + t + '" class="' + (t === shelf ? 'on' : '') + '">' + label + '</button>').join('') + '</div>' +
			'<div class="tiles">' + shelfList().map((m) => '<button type="button" draggable="true" class="tile' + (own === shelf && now === m.name ? ' on' : '') + '" data-use="' + esc(m.name) + '" title="' + esc(m.doc || '') + '"><span class="th">' + glyph(shelf, m.name) + (shelf === 'animate' && sceneOnly(m.name) ? '<i class="tag" title="Goes where the scene changes">⇄</i>' : '') + '</span>' + esc(m.name) + '</button>').join('') + '</div>' +
			'<p class="hint">' + hint + '</p>';
	}

	// The calls' pictures.
	const ICON = {
		cut: '<svg viewBox="0 0 16 16"><circle cx="4.5" cy="11.5" r="2"/><circle cx="11.5" cy="11.5" r="2"/><path d="M6 10l6-8M10 10L4 2"/></svg>',
		back: '<svg viewBox="0 0 16 16"><path d="M6 4L2.5 7.5 6 11"/><path d="M3 7.5h6.5a4 4 0 0 1 0 8H8"/></svg>',
		action: '<svg viewBox="0 0 16 16"><path d="M5 3.5v9l7-4.5z"/></svg>',
	};
	// --- Changes to what is picked.
	// A move, set anew as change says (kind: another motion; surfaces; opts:
	// options as a cue writes them, null taking one out), and where it starts
	// in the video, which puts it on the step it starts in.
	function setMove(m, change, start) {
		const p = parsedOf(m);
		if (change.kind) {
			// Another motion keeps what of this one it takes too.
			p.kind = change.kind;
			for (const o of Object.keys(p.opts)) if (!takesOpt(m.who, p.kind, o)) delete p.opts[o];
			if (m.who === 'camera' && !(motionOf('camera', p.kind) || {}).surfaces) p.surfaces = [];
		}
		if (change.surfaces) p.surfaces = change.surfaces;
		if (change.way !== undefined) p.way = change.way;
		// Forward is said by no word.
		if (p.way === 'forward') p.way = '';
		for (const [o, v] of Object.entries(change.opts || {})) { if (v === null || v === '') delete p.opts[o]; else p.opts[o] = v; }
		const t = start === undefined ? m.start : Math.max(0, start), there = anchorAt(t), cue = cueAt(m.cue.line);
		sel = { ...pickOf(m), start: t };
		if (m.who === 'animate' && p.surfaces.length) sel.surface = p.surfaces.join(' + ');
		if (m.surface === 'card') {
			const c = cardOfMove(m);
			if (!c) return null;
			p.at = clamp(t - c.start, 0, c.end - c.start);
			return write([cardEdit(c, m, motionText(m.who, p))]);
		}
		p.at = there.at;
		if (cue && cue.step === there.step) return write([setAt(m.cue, motionText(m.who, p))]);
		return write([setAt(m.cue, null), addTo(there.step, motionText(m.who, p))]);
	}
	// The card a card's animation is of: the card whose time it starts in,
	// the later one where one card starts as the other ends.
	const cardOfMove = (m) => (m.cue && m.cue.line ? cardSpan(m.cue.line) : null) || cardsAll().filter((x) => m.start >= x.start - 0.01 && m.start <= x.end + 0.01).sort((a, b) => b.start - a.start)[0] || null;
	// cardEdit is the edit of a card's cue that has one of its animations be
	// text ('' takes it out). Where the card's animations are the video's own
	// (the project has auto, and no cue says them), the others are written
	// out too, as they are: from then on, the cue says them all.
	function cardEdit(c, m, text) {
		const cue = cueAt(c.line), list = listOf(cue);
		const own = (state.timeline.animations || []).filter((x) => x.surface === 'card' && (cardOfMove(x) || {}).line === c.line);
		if (m.cue && m.cue.line) {
			if (text) list[m.cue.index] = text; else list.splice(m.cue.index, 1);
		} else {
			for (const x of own) {
				if (x.cue && x.cue.line) continue;
				const words = x === m || (x.kind === m.kind && x.way === m.way && Math.abs(x.start - m.start) < 0.01) ? text : motionText('animate', { kind: x.kind, surfaces: ['card'], way: x.way === 'forward' ? '' : x.way || '', into: '', opts: {}, at: x.start - c.start });
				if (words) list.push(words);
			}
		}
		return { line: cue.line, directions: list.join(' '), text: cue.text || '' };
	}
	// addMove puts a move of the camera, or of a surface, at a moment of the
	// video, and picks it.
	async function addMove(who, given, t) {
		const there = anchorAt(t), p = { kind: 'zoom', surfaces: [], way: '', opts: {}, ...given, at: there.at };
		let edit = null;
		if (p.surfaces[0] === 'card') {
			// A card's animation is on the card's own cue, from its start,
			// beside the others it has.
			const c = cardAt(t), cue = c && cueAt(c.line);
			if (!cue) return saved('Put it where a card is.', true);
			p.at = t - c.start;
			edit = cardEdit(c, { cue: null, kind: '', way: '', start: -1 }, '');
			edit.directions = [...edit.directions.split(/ (?=\[)/).filter(Boolean), motionText(who, p)].join(' ');
		}
		if (await write([edit || addTo(there.step, motionText(who, p))])) {
			const m = movesOf(who).filter((x) => x.kind === p.kind && (who === 'camera' || x.surface === p.surfaces.join(' + '))).sort((x, y) => Math.abs(x.start - t) - Math.abs(y.start - t))[0];
			if (m) { sel = pickOf(m); timeline(); inspector(); library(); replay(); }
		}
	}
	// The direction of a transition that is picked, where a cue has it, and
	// the step it goes on where none does.
	function transitionPicked() {
		if (!sel) return null;
		if (sel.kind === 'thing') {
			const c = pickedThing();
			if (!c) return null;
			return { c, ref: c.own ? c.tr.cue : null, step: stepOf(segments()[c.i], c.at), on: c.row, part: '' };
		}
		const c = pickedScene();
		if (!c) return null;
		if (c.card) return { c, ref: c.tr.cue, card: cueAt(c.card), part: c.part };
		return { c, ref: c.tr.cue, step: stepOf(segments()[c.i], c.at), on: '', part: c.part || '' };
	}
	const waysOf = (kind) => (motionOf('animate', kind) || {}).ways || [];
	// An edit of the cues of refs: each taken out, and texts put where the
	// first of them was (or on the step, where there is none).
	function rewrite(refs, texts, step) {
		refs = refs.filter(Boolean);
		if (!refs.length) return texts.length ? [addTo(step, texts.join(' '))] : [];
		const lines = [...new Set(refs.map((r) => r.line))];
		return lines.map((line, n) => {
			const c = cueAt(line), l = listOf(c), idx = refs.filter((r) => r.line === line).map((r) => r.index).sort((a, b) => b - a), first = Math.min(...idx);
			for (const i of idx) l.splice(i, 1);
			if (n === 0) l.splice(first, 0, ...texts);
			return { line: c.line, directions: l.join(' '), text: c.text || '' };
		});
	}
	// setTransition sets what is picked as change says (kind, opts), or back
	// to the video's own (null). A card's cue that says one animation for
	// both ways keeps it for the other way when one way changes.
	function setTransition(change) {
		const t = transitionPicked();
		if (!t) return;
		const part = t.part || '';
		const p = t.ref ? parseMotion('animate', refArgs(t.ref) || [t.c.tr.kind]) : { kind: t.c.tr.kind, surfaces: [t.card ? 'card' : t.on || 'everything'], way: part, into: '', opts: {}, at: 0 };
		const both = !!(t.card && t.ref && part && !p.way);
		const other = both ? { ...p, opts: { ...p.opts }, way: part === 'in' ? 'out' : 'in' } : null;
		if (!change) {
			if (!t.ref) return null;
			return write(both ? [setAt(t.ref, motionText('animate', other))] : [setAt(t.ref, null)]);
		}
		if (change.kind) {
			p.kind = change.kind;
			for (const o of Object.keys(p.opts)) if (!takesOpt('animate', p.kind, o)) delete p.opts[o];
			// Into another surface only where the new one turns one into another.
			if (p.way === 'into' && !waysOf(p.kind).includes('into')) p.way = '', p.into = '', p.surfaces = ['everything'];
		}
		for (const [o, v] of Object.entries(change.opts || {})) { if (v === null || v === '') delete p.opts[o]; else p.opts[o] = v; }
		if (part) p.way = part;
		const text = motionText('animate', p);
		if (both) return write([setAt(t.ref, motionText('animate', other) + ' ' + text)]);
		if (t.ref) return write([setAt(t.ref, text)]);
		if (t.card) return write([{ line: t.card.line, directions: [...listOf(t.card), text].join(' '), text: t.card.text || '' }]);
		return write([addTo(t.step, text)]);
	}
	// The row of a surface that is picked: its row, a transition on it, or
	// one of its moves.
	const rowPicked = () => (!sel ? '' : (sel.kind === 'picture' || sel.kind === 'thing') && sel.row !== 'card' ? sel.row : sel.kind === 'move' && sel.who === 'animate' ? sel.surface : '');
	// The way a new animation goes: in place where it can, else out.
	const wayFor = () => '';
	// use puts one of the library's on what is picked.
	// An animation that goes only where the scene changes (merge, glide,
	// swing).
	const sceneOnly = (name) => { const w = waysOf(name); return w.includes('scene') && !w.includes('forward') && !w.includes('into'); };
	// toChange puts one at the change of scene nearest t: of the surface
	// whose row it is, where it goes on a surface (merge), or of the whole
	// scene.
	function toChange(name, t, row) {
		const c = near(scenes(), t);
		if (!c) return saved('It goes where the scene changes, and this video has no change of scene.', true);
		const each = (motionOf('animate', name) || {}).each;
		const th = each && row && row !== 'card' ? thingChanges(row).find((x) => Math.abs(x.at - c.at) < 0.05) : null;
		sel = th ? { kind: 'thing', row, at: th.at } : { kind: 'scene', at: c.at, part: c.part || '' };
		timeline(); inspector(); library();
		return setTransition({ kind: name });
	}
	function use(name) {
		const m = sel && sel.kind === 'move' && sel.who === shelf ? pickedMove() : null;
		if (m && !sceneOnly(name)) return setMove(m, { kind: name });
		if (shelf === 'animate' && sceneOnly(name) && !(sel && ['scene', 'thing'].includes(sel.kind))) return toChange(name, at.t, rowPicked());
		if (shelf === 'camera') return addMove('camera', { kind: name }, at.t);
		if (sel && sel.kind === 'card' && waysOf(name).includes('forward')) {
			const c = cardSpan(sel.line);
			return addMove('animate', { kind: name, surfaces: ['card'], way: '' }, c && (at.t < c.start || at.t >= c.end) ? c.start : at.t);
		}
		if (sel && sel.kind === 'card') sel = { kind: 'cardtr', line: sel.line, part: 'in' };
		if (sel && ['scene', 'thing', 'cardtr'].includes(sel.kind)) return setTransition({ kind: name });
		if (rowPicked()) return addMove('animate', { kind: name, surfaces: [rowPicked()], way: wayFor(name) }, at.t);
		flash('.lane.things .row > .blk:not(.mark)');
		return saved('Click a surface\'s row under Picture first, or what changes there: the animation is of it.', true);
	}
	// flash shows where to click: the places light up for a moment.
	function flash(selector) {
		const cells = [...$('lanes').querySelectorAll(selector)];
		cells.forEach((el) => el.classList.add('flash'));
		setTimeout(() => cells.forEach((el) => el.classList.remove('flash')), 1400);
	}
	// A line of narration at a moment: what is said at the step there, a
	// while after it begins.
	async function addLine(t) {
		const there = anchorAt(t), has = cuesOf(there.step).find((c) => c.text);
		if (has) { sel = { kind: 'line', step: there.step }; timeline(); inspector(); library(); return saved('This step has its line already: change it at the side.'); }
		if (await write([{ above: state.steps[there.step].line, directions: there.at > 0.2 ? '[at ' + time(there.at) + ']' : '', text: 'Say what happens here.' }], true)) {
			sel = { kind: 'line', step: there.step };
			timeline(); inspector(); library();
			const words = $('inspector').querySelector('textarea');
			if (words) { words.focus(); words.select(); }
		}
	}
	// A card at a moment: before the step that begins after it.
	function stepAfter(t) {
		const starts = state.timeline.starts || [];
		for (let i = 0; i < state.steps.length; i++) if (starts[i] >= t - 0.01 && segments().some((s) => s.kind === 'step' && s.step === i)) return i;
		return -1;
	}
	// addCard adds a card: before the step after a moment, or, at, at the
	// moment itself.
	async function addCard(t, at) {
		let step = stepAfter(t), words = '[card 3s]';
		if (at) { const there = anchorAt(t); step = there.step; if (there.at > 0.15) words = '[card 3s at ' + time(there.at) + ']'; }
		if (step < 0) step = anchorAt(t).step;
		if (await write([{ above: state.steps[step].line, directions: words, text: 'A card' }], true)) {
			const card = state.cues.filter((c) => isCard(c) && c.step === step).pop();
			sel = card ? { kind: 'card', line: card.line } : null;
			timeline(); inspector(); library();
			const seg = card && cardSpan(card.line);
			if (seg) { tell('pause'); tell('seek', { t: seg.start + (seg.end - seg.start) / 2 }); }
			const words = $('inspector').querySelector('textarea');
			if (words) { words.focus(); words.select(); }
			saved('✓ A card is added');
		}
	}
	// remove takes what is picked out of the file, or back to the video's own.
	// Nothing is picked then, unless something else was picked while the
	// studio's answer was on its way: that stays picked.
	async function remove() {
		if (!sel) return;
		const was = sel;
		if (sel.kind === 'take') return takeAct('remove', { id: sel.id });
		if (sel.kind === 'call') return removeCall();
		if (sel.kind === 'move') { const m = pickedMove(); if (m && await write([m.surface === 'card' ? cardOfMove(m) && cardEdit(cardOfMove(m), m, '') : setAt(m.cue, null)], true)) { if (sel === was) sel = null; timeline(); inspector(); library(); saved(m.who === 'animate' ? '✓ The animation is removed' : '✓ The move is removed'); } return; }
		// An animation is taken away: its cue goes, and the picture changes
		// at once there.
		if (sel.kind === 'scene' || sel.kind === 'thing' || sel.kind === 'cardtr') {
			const t = transitionPicked();
			if (t && t.c.tr.kind === 'cut') return saved('There is no animation here.');
			if (!t || !t.ref) return saved(state.timeline.autoBy === 'file' ? 'Auto adds this one: adopt it to change it, or turn auto off.' : 'The video adds this one by itself: axx.yaml has auto on.', true);
			if (await write([setAt(t.ref, null)])) { timeline(); inspector(); library(); saved('✓ The animation is removed'); }
			return;
		}
		if (sel.kind === 'card') { if (await write([{ line: sel.line, directions: '', text: '' }], true)) { if (sel === was) sel = null; timeline(); inspector(); library(); saved('✓ The card is taken out'); } return; }
		if (sel.kind === 'line') {
			const cue = cuesOf(sel.step).find((c) => c.text);
			if (!cue) return;
			const keep = listOf(cue).filter((d) => !/^\[(at|for|voice) /.test(d));
			if (await write([{ line: cue.line, directions: keep.join(' '), text: '' }], true)) { timeline(); inspector(); saved('✓ The line is taken out'); }
		}
	}
	// copy keeps what is picked to put elsewhere: a move of the camera, or
	// the way of a transition.
	function copy() {
		if (sel && sel.kind === 'move') { const m = pickedMove(); if (m) { clip = { who: m.who, move: parsedOf(m) }; saved('Copied the move: paste puts it where the video is.'); } }
		else if (sel && ['scene', 'thing', 'cardtr'].includes(sel.kind)) { const p = transitionPicked(); if (p) { clip = { transition: p.c.tr.kind }; saved('Copied the transition: paste puts it on the one you pick.'); } }
	}
	function paste(t) {
		if (!clip) return saved('Nothing is copied.', true);
		if (clip.move) return addMove(clip.who, { ...clip.move, at: 0 }, t === undefined ? at.t : t);
		if (clip.transition && sel && ['scene', 'thing', 'cardtr'].includes(sel.kind)) return setTransition({ kind: clip.transition });
		saved('Click a transition to paste the copied one on it.', true);
	}
	function duplicate() {
		const m = sel && sel.kind === 'move' ? pickedMove() : null;
		if (m) return addMove(m.who, { ...parsedOf(m), at: 0 }, m.start + m.over + 0.1);
	}

	// The side's controls.
	const setTime = (name, v) => {
		if (sel && sel.kind === 'take' && name === 'tstart') return takeAct('move', { id: sel.id, at: Math.max(0, v).toFixed(3) });
		if (sel.kind === 'move') {
			const m = pickedMove();
			if (!m) return;
			const unit = { angle: 'deg', near: 'x', by: '%' }[name];
			if (unit) return setMove(m, { opts: { [name]: +(+v).toFixed(2) + unit } });
			if (name === 'for') return setMove(m, { opts: { for: time(Math.max(0.1, v)) } });
			if (name === 'start') return setMove(m, {}, v);
		}
		if (['scene', 'thing', 'cardtr'].includes(sel.kind) && name === 'for') return setTransition({ opts: { for: time(Math.max(0.1, v)) } });
		if (sel.kind === 'line') {
			const cue = cuesOf(sel.step).find((c) => c.text);
			if (!cue) return;
			if (name === 'sayat') return write([setNamed(sel.step, 'at', v > 0.04 ? '[at ' + time(v) + ']' : '', cue)]);
			if (name === 'sayfor') return write([setNamed(sel.step, 'for', '[for ' + time(Math.max(0.5, v)) + ']', cue)]);
		}
		if (sel.kind === 'step') {
			if (name === 'lasts') return write([setNamed(sel.step, 'lasts', '[' + time(Math.max(0, v)) + ']')]);
			if (name === 'pause') return write([setNamed(sel.step, 'pause', v > 0.04 ? '[pause ' + time(v) + ']' : '')]);
		}
		if (sel.kind === 'card' && name === 'card') return setCard({ for: Math.max(0.5, v) });
		if (sel.kind === 'card' && name === 'cardsize') return setCard({ scale: clamp(v / 100, 0.1, 1) });
	};
	const stepOfPicture = () => { const seg = segments()[sel.seg] || segments().find((s) => Math.abs(s.start - sel.at) < 0.06); return seg ? stepOf(seg, seg.start) : 0; };
	$('inspector').addEventListener('click', async (e) => {
		const t = e.target.closest('button, a') || e.target;
		const m = sel && sel.kind === 'move' ? pickedMove() : null;
		if (t.dataset.act) {
			const name = t.dataset.act;
			if (name === 'play') return replay();
			if (name === 'remove') return remove();
			if (name === 'adopt') return adopt();
			if (name === 'hold' && sel && sel.kind === 'take') return takeAct('hold', { id: sel.id });
			if (name === 'auto') return setTransition(null);
			if (name === 'duplicate') return duplicate();
			if (name === 'ranlike') return write([setNamed(sel.step, 'lasts', '')]);
			if (name === 'show') return setShown(sel.step, true);
			if (name === 'leave') return setShown(sel.step, false);
		}
		// An option back to what it is without the cue's word for it.
		if (t.dataset.reset) {
			const name = t.dataset.reset;
			if (m) return setMove(m, { opts: { [name]: null } });
			return setTransition({ opts: { [name]: null } });
		}
		if (t.dataset.set) {
			const name = t.dataset.set, value = t.dataset.value, was = t.classList.contains('set');
			if (m && name === 'surface' && m.surface === 'card') return null;
			if (m && name === 'surface' && m.who === 'animate') {
				// Several surfaces together, or everything alone.
				const now = (m.surface || '').split(' + ').filter((x) => x && x !== 'everything');
				let next = value === 'everything' ? ['everything'] : now.includes(value) ? now.filter((x) => x !== value) : [...now, value];
				if (!next.length) next = [value];
				return setMove(m, { surfaces: next });
			}
			if (m && name === 'surface') return setMove(m, { surfaces: value ? [value] : [], opts: { place: null } });
			if (m && name === 'way') return setMove(m, { way: value });
			if (m && (name === 'side' || name === 'ease')) return setMove(m, { opts: { [name]: value } });
			if (!m && (name === 'side' || name === 'ease')) return setTransition({ opts: { [name]: value } });

		if (name === 'cardbg') return setCard({ bg: value });
		if (name === 'cardplace') return setCard({ place: value });
			const step = sel.kind === 'picture' ? stepOfPicture() : sel.step;
			if (name === 'show') {
				// One surface, or two side by side: a click adds one or takes it
				// away, and "by itself" is what the step is on.
				const d = cuesOf(step).map((c) => dir(c, 'show')).find(Boolean);
				let now = d ? d.args.join(' ').split(/[+\s]+/).filter(Boolean) : [];
				if (value === 'auto') now = was ? [] : ['auto'];
				else now = (was ? now.filter((n) => n !== value) : [...now.filter((n) => n !== 'auto'), value]).slice(-2);
				return write([setNamed(step, 'show', now.length ? '[show ' + now.join(' + ') + ']' : '')]);
			}
			if (name === 'window' || name === 'diagram') return write([setNamed(step, name, was ? '' : '[' + name + ' ' + value + ']')]);
		}
		if (t.dataset.take) {
			const name = t.dataset.take, value = t.dataset.value === 'true' ? true : t.dataset.value;
			takes[name] = value === true ? !takes[name] : takes[name] === value ? '' : value;
			store('axx-studio-takes', takes);
			return inspector();
		}
		if (t.matches('[data-record]') && sel && sel.kind === 'recat') return record(sel.at);
		if (t.matches('[data-stop]') && recording) return recording.stop();
	});
	// A section folded or opened stays so as the side is drawn again.
	$('inspector').addEventListener('toggle', (e) => {
		const d = e.target;
		if (!d.matches || !d.matches('details.sec')) return;
		if (d.open) opened.add(d.dataset.sec); else opened.delete(d.dataset.sec);
	}, true);
	$('inspector').addEventListener('input', (e) => {
		const t = e.target;
		if (t.dataset.time) {
			// The slider and the number are one: each shows the other's.
			$('inspector').querySelectorAll('[data-time="' + t.dataset.time + '"]').forEach((other) => { if (other !== t) other.value = t.value; });
			if (t.type === 'number') { clearTimeout(typing); typing = setTimeout(() => { typing = 0; setTime(t.dataset.time, +t.value || 0); }, 600); }
			return;
		}
		if (t.dataset.words !== undefined) {
			// The words are written once the typing rests, and the picture is
			// where they show.
			clearTimeout(typing);
			typing = setTimeout(async () => {
				typing = 0;
				if (t.dataset.words === 'card') { const cue = cueAt(sel.line); if (cue) await write([{ line: cue.line, directions: listOf(cue).join(' '), text: t.value }], true); return; }
				const cue = cuesOf(sel.step).filter((c) => c.text)[+t.dataset.words] || mainCue(sel.step);
				await write([cue ? { line: cue.line, directions: listOf(cue).join(' '), text: t.value } : { above: state.steps[sel.step].line, directions: '', text: t.value }], true);
				const s = sayingPicked();
				if (s && (at.t < s.start || at.t >= s.end)) tell('seek', { t: s.start + 0.05 });
			}, 500);
		}
	});
	$('inspector').addEventListener('change', (e) => {
		const t = e.target;
		if (t.dataset.time && t.type === 'range') setTime(t.dataset.time, +t.value);
	});
	$('library').addEventListener('click', (e) => {
		const t = e.target.closest('button');
		if (!t) return;
		if (t.dataset.tab) { shelf = t.dataset.tab; return library(true); }
		const row = e.target.closest('[data-stepi]');
		if (row && state) {
			// A step the video shows is picked, and the video goes to it.
			const i = +row.dataset.stepi, seg = segments().find((x) => x.kind === 'step' && x.step === i);
			if (seg) { sel = { kind: 'step', step: i }; timeline(); inspector(); library(true); tell('pause'); tell('seek', { t: seg.start + 0.05 }); }
			return;
		}
		if (t.dataset.use) use(t.dataset.use);
	});
	$('library').addEventListener('dragstart', (e) => {
		const t = e.target.closest('[data-use]');
		if (t) { e.dataTransfer.setData('text/plain', shelf + ':' + t.dataset.use); e.dataTransfer.effectAllowed = 'copy'; }
	});

	// --- The tracks: a click picks what is there and goes there; a drag
	// moves a block, or one of its edges, and times it; a right click, or a
	// long press, has what can be done there.
	const lanes = $('lanes'), tip = $('tip');
	const timeAt = (x) => { const box = lanes.getBoundingClientRect(); return clamp((x - box.left) / box.width, 0, 1) * shown(); };
	// pickAt picks what is under the pointer, and says whether it plays when
	// picked (a move, a transition: that is what they are).
	function pickAt(t, target) {
		const blk = target.closest('.blk, .stay'), segs = segments();
		const recRow = target.closest('.lane.recs .row');
		if (!blk && recRow) { sel = { kind: 'recat', track: recRow.dataset.rec, at: t }; recordOn(recRow.dataset.rec); return false; }
		if (!blk) { sel = null; return false; }
		if (blk.dataset.leftout !== undefined) { const bottom = $('lanes').closest('.bottom'); bottom.style.minHeight = bottom.offsetHeight + 'px'; sel = { kind: 'step', step: +blk.dataset.leftout }; view = 'run'; return false; }
		if (blk.dataset.move !== undefined) { const m = movesOf(blk.dataset.who || 'camera').find((x) => x.k === +blk.dataset.move); sel = m ? pickOf(m) : null; return true; }
		if (blk.classList.contains('stay')) { sel = null; return false; }
		if (blk.dataset.scene !== undefined) { const c = scenes()[+blk.dataset.scene]; sel = c.card ? { kind: 'cardtr', line: c.card, part: c.part } : { kind: 'scene', at: c.at, part: c.part }; return true; }
		if (blk.dataset.thing !== undefined) { const [row, n] = blk.dataset.thing.split('|'); const c = thingChanges(row)[+n]; sel = { kind: 'thing', row, at: c.at }; return true; }
		if (blk.dataset.said !== undefined) { const cue = cueAt(+blk.dataset.said); sel = cue ? { kind: 'line', step: cue.step } : null; return false; }
		if (blk.dataset.tk !== undefined) { sel = { kind: 'take', id: blk.dataset.tk }; return false; }
		if (blk.dataset.pic !== undefined) { const [row, i] = blk.dataset.pic.split('|'); const seg = segs[+i]; sel = { kind: 'picture', row, at: seg.start, seg: +i, step: stepOf(seg, seg.start) }; return false; }
		if (blk.dataset.cardline !== undefined) { sel = { kind: 'card', line: +blk.dataset.cardline }; return false; }
		if (blk.dataset.seg !== undefined) {
			const seg = segs[+blk.dataset.seg];
			sel = seg.kind === 'card' ? { kind: 'card', line: seg.line } : { kind: 'step', step: stepOf(seg, t) };
			return false;
		}
		sel = null;
		return false;
	}
	let press = null; // what the pointer is doing on the tracks
	lanes.addEventListener('pointerdown', (e) => {
		if (!state || e.button) return;
		replaying = null;
		hideMenu();
		try { lanes.setPointerCapture(e.pointerId); } catch (err) { /* a pointer the page made up */ }
		if (view === 'run') {
			const call = e.target.closest('[data-drag="call"]');
			press = { x: e.clientX, y: e.clientY, run: true, el: call, moved: false, target: e.target };
			press.long = setTimeout(() => { if (press && !press.moved) { const p = press; press = null; openMenu(p.x, p.y, p.target); } }, 550);
			if (!call) {
				const before = JSON.stringify(sel), t = runPick(runTimeAt(e.clientX), e.target);
				if (JSON.stringify(sel) !== before) { timeline(); inspector(); }
				tell('pause');
				if (t !== null) tell('seek', { t });
				press.scrub = true;
			}
			return;
		}
		const grip = e.target.closest('[data-grip]'), body = e.target.closest('[data-drag]');
		press = { x: e.clientX, y: e.clientY, t: timeAt(e.clientX), grip: grip && grip.dataset.grip, el: grip ? (grip.dataset.tk ? grip : grip.closest('.blk') || grip) : body, body: !grip && body ? body.dataset.drag : '', moved: false, target: e.target };
		// A long press is a right click.
		press.long = setTimeout(() => { if (press && !press.moved) { const p = press; press = null; openMenu(p.x, p.y, p.target); } }, 550);
		if (!grip && !body) {
			const before = JSON.stringify(sel), wasShelf = shelf, plays = e.target.closest('.ruler') ? false : pickAt(press.t, e.target);
			if (JSON.stringify(sel) !== before || shelf !== wasShelf) { timeline(); inspector(); library(shelf !== wasShelf); }
			if (plays) { press.done = true; replay(); return; }
			tell('pause');
			tell('seek', { t: press.t });
			press.scrub = true;
		}
	});
	lanes.addEventListener('pointermove', (e) => {
		if (!press) return;
		if (Math.hypot(e.clientX - press.x, e.clientY - press.y) > 5) { press.moved = true; clearTimeout(press.long); }
		if (!press.moved) return;
		if (press.run) return press.scrub ? tell('seek', { t: videoAt(runTimeAt(e.clientX)) }) : dragCall(press, runTimeAt(e.clientX), e, false);
		const t = timeAt(e.clientX);
		if (press.scrub) return tell('seek', { t });
		if (press.done) return;
		drag(press, t, e, false);
	});
	const drop = (e) => {
		const p = press;
		press = null;
		if (!p) return;
		clearTimeout(p.long);
		tip.hidden = true;
		if (p.run && p.el && !p.moved) { sel = { kind: 'call', step: +p.el.dataset.call }; timeline(); inspector(); return; }
		if (p.run) return p.moved && p.el ? dragCall(p, runTimeAt(e.clientX), e, true) : undefined;
		if (p.done || p.scrub) return;
		if (!p.moved) {
			// A click on what can be dragged picks it.
			const before = JSON.stringify(sel), wasShelf = shelf, plays = pickAt(p.t, p.target);
			if (JSON.stringify(sel) !== before || shelf !== wasShelf) { timeline(); inspector(); library(shelf !== wasShelf); }
			if (plays) replay(); else { tell('pause'); tell('seek', { t: p.t }); }
			return;
		}
		drag(p, timeAt(e.clientX), e, true);
	};
	lanes.addEventListener('pointerup', drop);
	lanes.addEventListener('pointercancel', () => { if (press) clearTimeout(press.long); press = null; tip.hidden = true; timeline(); });

	// drag shows where a block or an edge goes while it is dragged, and
	// writes it when it is let go (done).
	function drag(p, t, e, done) {
		const all = total(), pct = (v) => (clamp(v, 0, shown()) / shown() * 100).toFixed(3) + '%', dt = t - p.t;
		let says = '', commit = null;
		const show = (left, width) => { if (p.el) { p.el.style.left = pct(left); if (width !== undefined) p.el.style.width = 'max(' + pct(width) + ', 18px)'; } };
		const grip = (v) => { if (p.el && p.el.matches('[data-grip]')) p.el.style.left = pct(v); };
		if (p.body === 'move' || p.grip === 'start' || p.grip === 'over') {
			const k = +p.el.dataset.move, who = p.el.dataset.who || 'camera', m = movesOf(who).find((x) => x.k === k);
			if (!m) return;
			// The block and its ends go together.
			const of = '[data-move="' + k + '"][data-who="' + who + '"]', block = lanes.querySelector('.blk.move' + of), ends = lanes.querySelectorAll('.grip' + of);
			const place = (s, o) => {
				block.style.left = pct(s);
				block.style.width = 'max(' + pct(o) + ', 26px)';
				if (ends[0]) ends[0].style.left = pct(s);
				if (ends[1]) ends[1].style.left = 'calc(' + pct(s) + ' + max(' + pct(o) + ', 26px))';
			};
			if (p.body === 'move') { const s = Math.max(0, m.start + dt); place(s, m.over); says = 'starts at ' + clock(s); commit = () => setMove(m, {}, s); }
			else if (p.grip === 'start') { const s = clamp(t, 0, m.start + m.over - 0.1); place(s, m.start + m.over - s); says = 'starts at ' + clock(s) + ', takes ' + short(m.start + m.over - s); commit = () => setMove(m, { opts: { for: time(m.start + m.over - s) } }, s); }
			else { const o = Math.max(0.1, t - m.start); place(m.start, o); says = 'takes ' + short(o); commit = () => setMove(m, { opts: { for: time(o) } }); }
		} else if (p.body === 'line' || p.grip === 'at' || p.grip === 'for') {
			const cue = cueAt(+(p.el.closest('[data-said]') || p.el).dataset.said), s = cue && saying(cue.line);
			if (!cue || !s) return;
			const begin = (state.timeline.starts || [])[cue.step] || 0;
			if (p.body === 'line' || p.grip === 'at') {
				const start = Math.max(begin, s.start + dt);
				show(start, p.grip === 'at' ? s.end - start : s.end - s.start);
				says = 'shows ' + short(start - begin) + ' after its step begins';
				commit = () => write([setNamed(cue.step, 'at', start - begin > 0.04 ? '[at ' + time(start - begin) + ']' : '', cue)]);
			} else {
				const stays = Math.max(0.5, t - s.start);
				show(s.start, stays);
				says = 'stays for ' + short(stays);
				commit = () => write([setNamed(cue.step, 'for', '[for ' + time(stays) + ']', cue)]);
			}
		} else if (p.body === 'card') {
			const sp = cardSpan(+p.el.dataset.cardline), cue = sp && cueAt(sp.line);
			if (!cue) return;
			const s0 = Math.max(0, sp.start + dt), there = anchorAt(s0, sp), st = state.steps[there.step];
			show(s0, sp.end - sp.start);
			says = st ? (there.at > 0.15 ? short(there.at) + ' into: ' : 'as it begins: ') + st.keyword + ' ' + st.text : '';
			const d = dir(cue, 'card'), c = { ...readCardArgs(d ? d.args || [] : []), at: there.at > 0.15 ? there.at : 0 };
			const words = cardWords(c), list = listOf(cue).map((x) => (/^\[card\b/.test(x) ? words : x));
			if (st) commit = () => (there.step === cue.step ? write([setNamed(null, 'card', words, cue)]) : write([{ line: cue.line, directions: '', text: '' }, { above: st.line, directions: list.join(' '), text: cue.text }]));
		} else if (p.body === 'take' || p.grip === 'tfrom' || p.grip === 'tto') {
			const id = p.el.dataset.tk, r = takeOf(id), block = lanes.querySelector('.blk.take[data-tk="' + id + '"]');
			if (!r || !block) return;
			const place = (s, e_) => { block.style.left = pct(s); block.style.width = pct(Math.max(0.05, e_ - s)); };
			if (p.body === 'take') { const s = Math.max(0, r.start + dt); place(s, s + r.end - r.start); says = 'starts at ' + clock(s); commit = () => takeAct('move', { id, at: s.toFixed(3) }); }
			else if (p.grip === 'tfrom') { const from = clamp(r.from + (t - r.start), 0, r.to - 0.1), s = r.start + (from - r.from); place(s, r.end); says = 'plays from ' + short(from) + ' of it'; commit = () => takeAct('trim', { id, from: from.toFixed(3), to: r.to.toFixed(3) }); }
			else { const to = clamp(r.to + (t - r.end), r.from + 0.1, r.seconds), e_ = r.start + (to - r.from); place(r.start, e_); says = 'plays to ' + short(to) + ' of it'; commit = () => takeAct('trim', { id, from: r.from.toFixed(3), to: to.toFixed(3) }); }
		} else if (p.grip === 'lasts' || p.grip === 'pause' || p.grip === 'card') {
			if (p.grip === 'card') {
				const seg = cardSpan(sel.line);
				const v = Math.max(0.5, t - seg.start);
				grip(seg.start + v); says = 'the card stays for ' + short(v); commit = () => setTime('card', v);
			} else {
				const b = beatOf(sel.step), seg = b.seg;
				if (p.grip === 'lasts') { const v = Math.max(0.2, t - seg.start - (seg.lead || 0)); grip(seg.start + (seg.lead || 0) + v); says = 'the step plays for ' + short(v); commit = () => setTime('lasts', v); }
				else {
					// The picture cannot go on sooner than the line is read: before
					// that, a hold adds nothing.
					const s = sayingPicked(), floor = s ? Math.max(seg.end, s.start + (s.reads || 0)) : seg.end, v = Math.max(0, t - seg.end);
					grip(Math.max(t, floor));
					says = t < floor - 0.05 ? 'the line needs until here to be read' : 'the picture holds for ' + short(v);
					commit = () => setTime('pause', t < floor - 0.05 ? 0 : v);
				}
			}
		}
		tip.hidden = !says;
		tip.textContent = says;
		tip.style.left = clamp(e.clientX + 12, 8, innerWidth - 280) + 'px';
		tip.style.top = (lanes.getBoundingClientRect().top - 30) + 'px';
		if (done) { tip.hidden = true; if (commit) commit(); else timeline(); }
	}
	// What is dragged from the library is put where it is dropped.
	lanes.addEventListener('dragover', (e) => { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; });
	lanes.addEventListener('drop', (e) => {
		e.preventDefault();
		const [from, name] = (e.dataTransfer.getData('text/plain') || '').split(':');
		if (!name || !state) return;
		const t = timeAt(e.clientX);
		shelf = from;
		if (from === 'camera') return addMove('camera', { kind: name }, t);
		// An animation dropped on a change is how that changes; on a surface's
		// row, the card's too, it is of that surface, there, forward.
		const onto = e.target.closest('[data-scene], [data-thing]');
		if (onto) {
			pickAt(t, onto);
			timeline(); inspector();
			return setTransition({ kind: name });
		}
		const row = e.target.closest('.lane.things .row');
		if (row && sceneOnly(name)) return toChange(name, t, row.dataset.row);
		if (row && (row.dataset.row !== 'card' || cardAt(t))) return addMove('animate', { kind: name, surfaces: [row.dataset.row], way: '' }, t);
		flash('.lane.things .row > .blk:not(.mark)');
		return saved('Drop an animation on a surface\'s row, under Picture.', true);
	});

	// --- The menu of a right click, or a long press.
	const menu = document.createElement('div');
	menu.className = 'menu';
	menu.hidden = true;
	document.body.appendChild(menu);
	let hideMenu = () => { menu.hidden = true; };
	// placeOf is a place on the screen (parts of its width and height) as a
	// place in the plain picture, where the camera is now (camera.js tells it,
	// S.camera.now), in percent.
	function placeOf(fx, fy) {
		const c = at.camera;
		if (!c || !c.w) return [clamp(fx * 100, 0, 100), clamp(fy * 100, 0, 100)];
		const sx = fx * c.vw - c.left, sy = fy * c.vh - c.top;
		return [clamp(50 + ((sx - c.cx) / c.z + c.x) / c.w * 100, 0, 100), clamp(50 + ((sy - c.cy) / c.z + c.y) / c.h * 100, 0, 100)];
	}
	// The menu's icons: a line drawing each, in the colour of the text.
	const MI = {
		play: 'M5 3.5v9l7-4.5z', dup: 'M5 5h8v8H5zM3 10.5V3h7.5', copy: 'M5 5h8v8H5zM3 10.5V3h7.5', paste: 'M4 3.5h8v10H4zM6.5 3.5V2.5h3v1',
		del: 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5', back: 'M6 4L2.5 7.5 6 11M3 7.5h6.5a3.5 3.5 0 0 1 0 7H8',
		anim: 'M3 12c2-6 8-6 10 0M8 4.1a1.4 1.4 0 1 0 0 .01', all: 'M2 2h12v12H2zM5 8h6', scene: 'M8 2v12M3 5l-1 3 1 3M13 5l1 3-1 3',
		cam: 'M2 5h9v7H2zM11 7l3-2v7l-3-2', card: 'M2 3.5h12v9H2zM6 7h4M5 9.5h6', line: 'M3 4h10M3 8h7M3 12h9',
		cut: 'M6 10l6-8M10 10L4 2M4.5 9.5a2 2 0 1 0 .01 0M11.5 9.5a2 2 0 1 0 .01 0', action: 'M5 3.5v9l7-4.5z',
		move: 'M8 2v12M2 8h12M8 2l-2 2M8 2l2 2M14 8l-2-2M14 8l-2 2', zoom: 'M7 7m-4.5 0a4.5 4.5 0 1 0 9 0a4.5 4.5 0 1 0-9 0M10.5 10.5L14 14M5 7h4M7 5v4',
		whole: 'M2 5V2h3M11 2h3v3M14 11v3h-3M5 14H2v-3', merge: 'M2 4h5l3 4-3 4H2M14 8H9', right: 'M3 8h10M9 4l4 4-4 4', left: 'M13 8H3M7 4L3 8l4 4', rec: 'M8 2.5a2 2 0 0 1 2 2v3.5a2 2 0 0 1-4 0V4.5a2 2 0 0 1 2-2M4.5 7.5a3.5 3.5 0 0 0 7 0M8 11v2.5', in: 'M2 8h8M7 5l3 3-3 3M13 3v10', out: 'M6 8h8M11 5l3 3-3 3M3 3v10', place: 'M8 8m-2.2 0a2.2 2.2 0 1 0 4.4 0a2.2 2.2 0 1 0-4.4 0M8 2v2M8 12v2M2 8h2M12 8h2',
	};
	const icon = (name) => '<svg viewBox="0 0 16 16"><path d="' + (MI[name] || MI.anim) + '"/></svg>';
	// The animations a menu offers for a surface, forward or reverse.
	const animGroups = (of) => {
		const all = (state.names.motions.animate || []);
		const of_ = (way) => all.filter((m) => m.ways.includes(way));
		return [['Forward', 'forward', 'right'], ['Reverse', 'reverse', 'left']].map(([head, way, ic]) => ({ head, icon: ic, tiles: of_(way).map((m) => ({ shelf: 'animate', name: m.name, title: m.doc, run: () => of(m.name, way === 'forward' ? '' : way) })) }));
	};
	function openMenu(x, y, target) {
		if (!state) return;
		// A menu is groups of lines, each an icon, what it does and its key,
		// or a submenu of pictures to pick from; Remove is last, apart.
		const groups = [[]];
		const add = (it) => groups[groups.length - 1].push(it);
		const group = () => { if (groups[groups.length - 1].length) groups.push([]); };
		const inPick = target.closest && target.closest('#pick');
		if (inPick) {
			// The picture: the camera can look at a place in it.
			const r = $('pick').getBoundingClientRect(), [px, py] = placeOf((x - r.left) / r.width, (y - r.top) / r.height);
			if (moving()) {
				const place = Math.round(px) + '% ' + Math.round(py) + '%';
				add({ icon: 'move', label: 'Move here', run: () => addMove('camera', { kind: 'move', opts: { place } }, at.t) });
				add({ icon: 'zoom', label: 'Zoom in here', run: () => addMove('camera', { kind: 'zoom', opts: { place, near: '2.4x' } }, at.t) });
				add({ icon: 'whole', label: 'Back to the whole stage', run: () => addMove('camera', { kind: 'zoom', surfaces: ['everything'] }, at.t) });
			}
		} else if (view === 'run') {
			// On the run: a step, to leave out or bring back, and a call.
			const blk = target.closest('.blk');
			if (blk) { runPick(runTimeAt(x), target); timeline(); inspector(); }
			if (sel && sel.kind === 'step' && blk && blk.dataset.runstep !== undefined) {
				const i = sel.step, on = shownSteps()[i];
				if (!ranStep(i)) add({ icon: 'back', label: 'The run did not get to it: run the demo again', run: () => {} });
				else if (on) {
					add({ icon: 'cut', label: 'Leave it out of the video', run: () => setShown(i, false) });
					add({ icon: 'cut', label: 'Cut here: leave out the steps from here', run: () => fromHere(i, false) });
				} else {
					add({ icon: 'back', label: 'Bring it back into the video', run: () => setShown(i, true) });
					add({ icon: 'action', label: 'Action here: show the steps from here', run: () => fromHere(i, true) });
				}
			}
			if (sel && sel.kind === 'call') add({ icon: 'del', label: 'Remove', key: '⌫', danger: true, run: remove });
		} else {
			const t = timeAt(x), lane = target.closest('.lane[data-part]'), part = lane ? lane.dataset.part : '';
			// The mark of the steps left out is no block of the video: a click on
			// it shows them in the run, and a right click there is one on its
			// track, which leaves the video where it is.
			const blk = target.closest('.blk:not(.leftout)');
			if (blk) { pickAt(t, target); timeline(); inspector(); library(); }
			const k = sel ? sel.kind : '';
			const onMark = blk && (blk.classList.contains('mark') || blk.classList.contains('move'));
			let removal = null;
			if (blk && sel && k !== 'picture') {
				add({ icon: 'play', label: 'Play it', key: 'Space', run: replay });
				if (k === 'move') {
					const m = pickedMove();
					add({ icon: 'anim', label: 'Change to', build: () => [{ head: '', tiles: (m.who === 'camera' ? (state.names.motions.camera || []) : (state.names.motions.animate || []).filter((x) => x.ways.includes('forward'))).map((x) => ({ shelf: m.who === 'camera' ? 'camera' : 'animate', name: x.name, title: x.doc, on: x.name === m.kind, run: () => setMove(m, { kind: x.name }) })) }] });
					group();
					add({ icon: 'dup', label: 'Duplicate', key: '⌘D', run: duplicate });
					add({ icon: 'copy', label: 'Copy', key: '⌘C', run: copy });
					removal = { icon: 'del', label: 'Remove', key: '⌫', run: remove };
				}
				if (['scene', 'thing', 'cardtr'].includes(k)) {
					const tp = transitionPicked();
					add({ icon: 'anim', label: tp && tp.c.tr.kind === 'cut' ? 'Animate it' : 'Change to', build: () => [{ head: '', tiles: shelfList().map((x) => ({ shelf: 'animate', name: x.name, title: x.doc, on: tp && x.name === tp.c.tr.kind, run: () => setTransition({ kind: x.name }) })) }] });
					group();
					add({ icon: 'copy', label: 'Copy', key: '⌘C', run: copy });
					if (clip && clip.transition) add({ icon: 'paste', label: 'Paste ' + clip.transition, key: '⌘V', run: () => paste() });
					if (tp && tp.ref) add({ icon: 'back', label: 'Back to by itself', run: () => setTransition(null) });
					if (tp && tp.c.tr.kind !== 'cut') removal = { icon: 'del', label: 'Remove', key: '⌫', run: remove };
				}
				if (k === 'card') {
					const line = sel.line, c = cardSpan(line);
					if (moving()) add({ icon: 'anim', label: 'Animate the card', build: () => animGroups((name, way) => addMove('animate', { kind: name, surfaces: ['card'], way }, c && (t < c.start || t >= c.end) ? c.start : t)) });
					removal = { icon: 'del', label: 'Remove the card', key: '⌫', run: remove };
				}
				if (k === 'step') {
					const i = sel.step;
					add({ icon: 'cut', label: 'Leave it out of the video', run: () => setShown(i, false) });
				}
				if (k === 'line') removal = { icon: 'del', label: 'Remove the line', run: remove };
				group();
			}
			if (part === 'step') add({ icon: 'card', label: 'Add a card here', run: () => addCard(t) });
			if (part === 'narration') add({ icon: 'line', label: 'Add a line here', run: () => addLine(t) });
			const recRow = target.closest('.lane.recs .row');
			if (recRow) add({ icon: 'rec', label: 'Record ' + recName(recRow.dataset.rec) + ' here', run: () => { recordOn(recRow.dataset.rec); sel = { kind: 'recat', track: recRow.dataset.rec, at: t }; timeline(); inspector(); library(); } });
			if (blk && k === 'take') removal = { icon: 'del', label: 'Remove the recording', key: '⌫', run: remove };
			if (part === 'camera' && moving()) {
				add({ icon: 'cam', label: 'Add a camera move', build: () => [{ head: '', tiles: (state.names.motions.camera || []).map((x) => ({ shelf: 'camera', name: x.name, title: x.doc, run: () => addMove('camera', { kind: x.name }, t) })) }] });
				if (clip && clip.move && clip.who === 'camera') add({ icon: 'paste', label: 'Paste the move here', key: '⌘V', run: () => paste(t) });
			}
			// A surface's row: its animations, and the whole stage's.
			const row = target.closest('.lane.things .row');
			if (row && moving() && !onMark) {
				const name = row.dataset.row;
				add({ icon: 'card', label: 'Add a card here', run: () => addCard(t, true) });
				if (name === 'card') {
					if (cardAt(t) && k !== 'card') add({ icon: 'anim', label: 'Animate the card', build: () => animGroups((kind, way) => addMove('animate', { kind, surfaces: ['card'], way }, t)) });
				} else {
					add({ icon: 'anim', label: 'Animate the ' + name, build: () => animGroups((kind, way) => addMove('animate', { kind, surfaces: [name], way }, t)) });
					add({ icon: 'all', label: 'Animate everything', build: () => animGroups((kind, way) => addMove('animate', { kind, surfaces: ['everything'], way }, t)) });
				}
				if (clip && clip.move && clip.who === 'animate') add({ icon: 'paste', label: 'Paste the animation here', key: '⌘V', run: () => paste(t) });
			}
			if (target.closest('.lane.things') && !onMark) {
				const c = near(scenes().filter((s) => !s.card), t);
				if (c && Math.abs(c.at - t) < 3) add({ icon: 'scene', label: c.first ? 'How the video opens' : 'How the scene changes here', run: () => { sel = { kind: 'scene', at: c.at, part: c.part }; timeline(); inspector(); library(); replay(); } });
				// Where what a surface's row shows changes: how it does.
				const rowOf = target.closest('.lane.things .row'), named = rowOf && rowOf.dataset.row;
				const ch = named && named !== 'card' ? near(thingChanges(named), t) : null;
				if (ch && Math.abs(ch.at - t) < 3) add({ icon: 'scene', label: 'How the ' + named + ' changes here', run: () => { sel = { kind: 'thing', row: named, at: ch.at }; timeline(); inspector(); library(); replay(); } });
				if (c && Math.abs(c.at - t) < 3 && motionOf('animate', 'merge')) {
					add({ icon: 'merge', label: 'Merge into the next scene', run: () => toChange('merge', c.at, '') });
					if (ch && Math.abs(ch.at - c.at) < 0.05) add({ icon: 'merge', label: 'Merge the ' + named + ' into the next scene', run: () => toChange('merge', c.at, named) });
				}
			}
			if (removal) { group(); add({ ...removal, danger: true }); }
		}
		const list = groups.filter((g) => g.length);
		if (!list.length) return;
		const flat = [];
		menu.innerHTML = list.map((g) => g.map((it) => {
			flat.push(it);
			const n = flat.length - 1;
			return '<button type="button" data-n="' + n + '" class="' + (it.danger ? 'danger' : '') + (it.build ? ' has' : '') + '">' + icon(it.icon) + '<span>' + esc(it.label) + '</span>' + (it.build ? '<i class="chev">›</i>' : it.key ? '<kbd>' + esc(it.key) + '</kbd>' : '') + '</button>';
		}).join('')).join('<hr>');
		menu._items = flat;
		menu.hidden = false;
		const w = menu.offsetWidth, h = menu.offsetHeight;
		menu.style.left = clamp(x, 4, innerWidth - w - 4) + 'px';
		menu.style.top = clamp(y, 4, innerHeight - h - 4) + 'px';
	}
	// A submenu: the pictures of what can be picked, in groups, beside the
	// line that has it, each with its name, and what it does on hover.
	const flyout = document.createElement('div');
	flyout.className = 'menu flyout';
	flyout.hidden = true;
	document.body.appendChild(flyout);
	function openSub(button, it, at) {
		const groups = it.build();
		const tiles = [];
		// Groups by the way they go: one at a time, picked at the top.
		const pick = Math.min(at || 0, groups.length - 1), g = groups[pick];
		flyout.innerHTML = (groups.length > 1 ? '<div class="fsegs">' + groups.map((x, n) => '<button type="button" data-g="' + n + '" class="' + (n === pick ? 'on' : '') + '" title="' + esc(x.head) + '">' + icon(x.icon) + esc(x.head) + '</button>').join('') + '</div>' : '') +
			'<div class="mtiles">' + g.tiles.map((x) => {
				tiles.push(x);
				return '<button type="button" class="mtile' + (x.on ? ' on' : '') + '" data-t="' + (tiles.length - 1) + '" title="' + esc(x.title || '') + '"><span class="th">' + glyph(x.shelf, x.name) + '</span>' + esc(x.name) + '</button>';
			}).join('') + '</div>';
		flyout._tiles = tiles;
		flyout._sub = { button, it };
		flyout.hidden = false;
		const b = button.getBoundingClientRect(), m = menu.getBoundingClientRect(), w = flyout.offsetWidth, h = flyout.offsetHeight;
		flyout.style.left = (m.right + 4 + w < innerWidth ? m.right + 4 : Math.max(4, m.left - w - 4)) + 'px';
		flyout.style.top = clamp(b.top - 6, 4, innerHeight - h - 4) + 'px';
		menu.querySelectorAll('button.open').forEach((x) => x.classList.remove('open'));
		button.classList.add('open');
	}
	const hideMenuWas = hideMenu;
	hideMenu = () => { hideMenuWas(); flyout.hidden = true; };
	menu.addEventListener('pointerover', (e) => {
		const b = e.target.closest('[data-n]');
		if (!b) return;
		const it = menu._items[+b.dataset.n];
		if (it && it.build) openSub(b, it); else { flyout.hidden = true; menu.querySelectorAll('button.open').forEach((x) => x.classList.remove('open')); }
	});
	menu.addEventListener('click', (e) => {
		const b = e.target.closest('[data-n]');
		if (!b) return;
		const it = menu._items[+b.dataset.n];
		if (it && it.build) return openSub(b, it);
		hideMenu();
		if (it && it.run) it.run();
	});
	flyout.addEventListener('click', (e) => {
		const gb = e.target.closest('[data-g]');
		if (gb) return openSub(flyout._sub.button, flyout._sub.it, +gb.dataset.g);
		const b = e.target.closest('[data-t]');
		if (!b) return;
		const x = flyout._tiles[+b.dataset.t];
		hideMenu();
		if (x && x.run) x.run();
	});
	document.addEventListener('pointerdown', (e) => { if (!menu.hidden && !menu.contains(e.target) && !flyout.contains(e.target)) hideMenu(); });
	lanes.addEventListener('contextmenu', (e) => { e.preventDefault(); if (press) { clearTimeout(press.long); press = null; } openMenu(e.clientX, e.clientY, e.target); });
	// The picture: a right click, or a long press, has the camera look there.
	const pick = $('pick');
	pick.addEventListener('contextmenu', (e) => { e.preventDefault(); openMenu(e.clientX, e.clientY, e.target); });
	let pickPress = null;
	pick.addEventListener('pointerdown', (e) => {
		if (e.button) return;
		hideMenu();
		const x = e.clientX, y = e.clientY;
		pickPress = setTimeout(() => { pickPress = null; openMenu(x, y, pick); }, 550);
	});
	pick.addEventListener('pointerup', () => { clearTimeout(pickPress); pickPress = null; });
	pick.addEventListener('pointermove', () => { clearTimeout(pickPress); });
	$('zoom-in').addEventListener('click', () => { zoom = Math.min(8, zoom * 1.5); timeline(); });
	$('auto').addEventListener('click', () => state && setAuto(!state.timeline.autoBy));
	$('adoptall').addEventListener('click', () => state && adoptAll());
	// The two views keep the timeline's height: the picture does not jump.
	$('views').addEventListener('click', (e) => {
		const b = e.target.closest('[data-view]'), bottom = $('lanes').closest('.bottom');
		if (!b || !state || view === b.dataset.view) return;
		if (view === 'video') bottom.style.minHeight = bottom.offsetHeight + 'px';
		view = b.dataset.view;
		zoom = 1;
		timeline();
	});
	$('zoom-out').addEventListener('click', () => { zoom = Math.max(1, zoom / 1.5); timeline(); });

	// --- A recording of what is picked: what is said until "Stop", and with
	// it the camera's pictures of the person and what they draw on the
	// picture, all on one clock, which starts where the line does. The
	// silence before the first word is cut off, and the clock starts there.
	async function record(from) {
		if (recording) return;
		if (!takes.voice && !takes.face && !takes.pen) return saved('Choose what to record: a voice, a face, a pen or a pointer.', true);
		let stream = null;
		if (takes.voice || takes.face) {
			try {
				stream = await navigator.mediaDevices.getUserMedia({
					audio: takes.voice ? { channelCount: 1, echoCancellation: false, noiseSuppression: true, autoGainControl: true } : false,
					video: takes.face ? { width: 640, height: 480, facingMode: 'user' } : false,
				});
			} catch (e) {
				return saved('The ' + (takes.voice && takes.face ? 'microphone or the camera' : takes.face ? 'camera' : 'microphone') + ' is not open to this page: allow it in the browser, and record again.', true);
			}
		}
		const tracks = [takes.voice ? 'voice' : '', takes.face ? 'face' : '', takes.pen === 'pen' ? 'pen' : takes.pen === 'point' ? 'point' : ''].filter(Boolean);
		const r = recording = { at: from, tracks, stream, began: 0, chunks: [], frames: [], strokes: [], rec: null, stop: null };
		// The voice, and how loud it is now, for the person to see the
		// microphone hears them.
		let meter = null, ctx = null;
		const heard = new Float32Array(1024);
		if (takes.voice) {
			r.rec = new MediaRecorder(new MediaStream(stream.getAudioTracks()));
			r.rec.ondataavailable = (e) => r.chunks.push(e.data);
			ctx = new AudioContext();
			meter = ctx.createAnalyser();
			ctx.createMediaStreamSource(stream).connect(meter);
		}
		// The face: the camera's picture, in the corner it will have, and a
		// picture of it kept twelve times a second.
		const over = $('over');
		over.hidden = false;
		over.className = 'over' + (takes.pen ? ' draws' : '');
		over.innerHTML = '<svg></svg>' + (takes.face ? '<video class="me" muted playsinline></video>' : '');
		const me = over.querySelector('video'), shot = document.createElement('canvas');
		shot.width = shot.height = 480;
		let snaps = null;
		if (me) {
			me.srcObject = new MediaStream(stream.getVideoTracks());
			await me.play().catch(() => {});
			const snap = () => {
				if (!me.videoWidth) return;
				const side = Math.min(me.videoWidth, me.videoHeight), when = (performance.now() - r.began) / 1000;
				shot.getContext('2d').drawImage(me, (me.videoWidth - side) / 2, (me.videoHeight - side) / 2, side, side, 0, 0, 480, 480);
				shot.toBlob((blob) => { if (blob) r.frames.push({ at: when, blob }); }, 'image/jpeg', 0.82);
			};
			snaps = setInterval(snap, 1000 / 12);
		}
		// The pen: where it is pressed on the picture, as parts of the
		// picture's width and height, drawn here as it is in the video.
		const svg = over.querySelector('svg');
		let stroke = null;
		const where = (e) => { const box = over.getBoundingClientRect(); return [(performance.now() - r.began) / 1000, clamp((e.clientX - box.left) / box.width, 0, 1), clamp((e.clientY - box.top) / box.height, 0, 1)]; };
		const draw = () => {
			const box = over.getBoundingClientRect(), unit = Math.min(box.width, box.height) / 100;
			const d = (points) => points.map((p, i) => (i ? 'L' : 'M') + (p[1] * box.width).toFixed(1) + ' ' + (p[2] * box.height).toFixed(1)).join('');
			svg.innerHTML = r.strokes.filter((s) => s.tool === 'pen').map((s) => '<path class="ink" d="' + d(s.points.length > 1 ? s.points : [s.points[0], s.points[0]]) + '" stroke-width="' + (0.55 * unit).toFixed(2) + '"/>').join('') +
				(stroke && stroke.tool === 'point' ? '<circle class="dot" cx="' + (stroke.points.at(-1)[1] * box.width).toFixed(1) + '" cy="' + (stroke.points.at(-1)[2] * box.height).toFixed(1) + '" r="' + (0.9 * unit).toFixed(2) + '"/>' : '');
		};
		over.onpointerdown = (e) => { if (!takes.pen) return; over.setPointerCapture(e.pointerId); stroke = { tool: takes.pen, points: [where(e)] }; r.strokes.push(stroke); draw(); };
		over.onpointermove = (e) => { if (!stroke) return; stroke.points.push(where(e)); draw(); };
		over.onpointerup = over.onpointercancel = () => { stroke = null; draw(); };

		const show = () => {
			if (recording !== r) return;
			let level = 0;
			if (meter) { meter.getFloatTimeDomainData(heard); level = Math.min(1, Math.sqrt(heard.reduce((sum, x) => sum + x * x, 0) / heard.length) * 6); }
			const box = $('inspector').querySelector('.record');
			if (box && box.querySelector('.level')) {
				box.querySelector('.level i').style.width = (level * 100).toFixed(0) + '%';
				box.querySelector('.took').textContent = ((performance.now() - r.began) / 1000).toFixed(1) + ' s';
			}
			requestAnimationFrame(show);
		};
		r.stop = async () => {
			if (recording !== r) return;
			const whole = (performance.now() - r.began) / 1000;
			clearInterval(snaps);
			if (r.rec && r.rec.state !== 'inactive') await new Promise((done) => { r.rec.onstop = done; r.rec.stop(); });
			if (stream) stream.getTracks().forEach((t) => t.stop());
			if (ctx) ctx.close();
			over.hidden = true;
			over.innerHTML = '';
			over.onpointerdown = over.onpointermove = over.onpointerup = over.onpointercancel = null;
			recording = null;
			tell('pause');
			inspector();
			try {
				// The clock starts at the first word, where there is a voice;
				// what was recorded with it starts there too.
				let lead = 0, took = takes.face ? whole : 0, sound = null;
				if (r.rec) {
					sound = await wavOf(new Blob(r.chunks, { type: r.rec.mimeType }));
					lead = sound.lead;
					took = sound.seconds;
				}
				const frames = r.frames.map((f) => ({ ...f, at: f.at - lead })).filter((f) => f.at >= 0 && f.at <= took + 0.2);
				const strokes = r.strokes.map((s) => ({ tool: s.tool, points: s.points.map((p) => [Math.max(0, +(p[0] - lead).toFixed(3)), +p[1].toFixed(4), +p[2].toFixed(4)]) }));
				for (const s of strokes) took = Math.max(took, s.points.at(-1)[0]);
				// Each track is a take of its own, from where the first word was.
				const at0 = (r.at + lead).toFixed(3);
				let res = null;
				if (sound) res = await sendTake('voice', at0, sound.buffer);
				if ((!res || !res.error) && r.tracks.includes('face') && frames.length) {
					const form = new FormData();
					form.append('times', JSON.stringify(frames.map((f) => +f.at.toFixed(3))));
					frames.forEach((f) => form.append('frame', f.blob, 'face.jpg'));
					res = await (await fetch('takes/face?at=' + at0, { method: 'POST', body: form })).json();
				}
				const drawn = r.tracks.find((x) => x === 'pen' || x === 'point');
				if ((!res || !res.error) && drawn && strokes.length) res = await (await fetch('takes/strokes?track=' + drawn + '&at=' + at0, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(strokes) })).json();
				if (!res) return saved('Nothing was recorded.', true);
				if (res.error) return saved('Not kept: ' + res.error, true);
				take(res.state);
				sel = null; timeline(); inspector(); library();
				saved('✓ Recorded');
				replaying = { until: Math.min(total(), r.at + took + 0.5) };
				tell('seek', { t: Math.max(0, r.at - 0.3) });
				tell('play');
			} catch (e) {
				saved('Not kept: the recording could not be read (' + e.message + ')', true);
			}
		};
		// The video plays from the moment, as it is recorded over.
		replaying = null;
		tell('seek', { t: from });
		tell('play');
		r.began = performance.now();
		if (r.rec) r.rec.start();
		inspector();
		requestAnimationFrame(show);
	}

	// wavOf is a recording as a WAV file: one channel, 16 bits, with the
	// silence before the first word and after the last cut off.
	async function wavOf(blob) {
		const ctx = new AudioContext({ sampleRate: 48000 });
		const sound = await ctx.decodeAudioData(await blob.arrayBuffer());
		ctx.close();
		const rate = sound.sampleRate, n = sound.length, one = new Float32Array(n);
		for (let c = 0; c < sound.numberOfChannels; c++) sound.getChannelData(c).forEach((x, i) => { one[i] += x / sound.numberOfChannels; });
		const cut = trimmed(one, rate);
		return { buffer: wav(cut.sound, rate), lead: cut.from / rate, seconds: cut.sound.length / rate };
	}
	// trimmed is a sound from a little before its first loud moment to a
	// little after its last.
	function trimmed(one, rate) {
		const win = Math.round(rate / 100), loud = (i) => { let peak = 0; for (let k = i; k < Math.min(one.length, i + win); k++) peak = Math.max(peak, Math.abs(one[k])); return peak > 0.02; };
		let from = 0, to = one.length;
		while (from < to && !loud(from)) from += win;
		while (to - win > from && !loud(to - win)) to -= win;
		const pad = Math.round(rate * 0.12), start = Math.max(0, from - pad);
		return { sound: one.subarray(start, Math.min(one.length, to + pad)), from: start };
	}
	function wav(one, rate) {
		const out = new DataView(new ArrayBuffer(44 + one.length * 2)), text = (pos, s) => [...s].forEach((c, i) => out.setUint8(pos + i, c.charCodeAt(0)));
		text(0, 'RIFF'); out.setUint32(4, 36 + one.length * 2, true); text(8, 'WAVEfmt '); out.setUint32(16, 16, true);
		out.setUint16(20, 1, true); out.setUint16(22, 1, true); out.setUint32(24, rate, true); out.setUint32(28, rate * 2, true);
		out.setUint16(32, 2, true); out.setUint16(34, 16, true); text(36, 'data'); out.setUint32(40, one.length * 2, true);
		one.forEach((x, i) => out.setInt16(44 + i * 2, clamp(x, -1, 1) * 32767, true));
		return out.buffer;
	}
	const sendTake = async (track, at, body) => (await fetch('takes/' + track + '?at=' + at, { method: 'POST', headers: { 'Content-Type': 'audio/wav' }, body })).json();
	// For what drives the studio without a microphone: a voice given as it is,
	// from a moment of the video.
	window.axxStudio = { sendVoice: async (at, body) => { const res = await sendTake('voice', at, body); if (res.state) take(res.state); return res; } };

	// The voices play with the picture: each take where it is, the part of
	// it that plays.
	const sounds = new Map();
	function voices() {
		const now = at.playing && !recording ? (state.recordings || []).filter((r) => r.track === 'voice' && r.file && at.t >= r.start && at.t < r.end) : [];
		const files = new Set(now.map((r) => r.file));
		for (const [file, audio] of sounds) if (!files.has(file)) audio.pause();
		for (const r of now) {
			let audio = sounds.get(r.file);
			if (!audio) sounds.set(r.file, audio = new Audio('takes/' + r.file));
			const want = at.t - r.start + r.from;
			if (audio.paused || Math.abs(audio.currentTime - want) > 0.3) audio.currentTime = want;
			if (audio.paused) audio.play().catch(() => {});
		}
	}

	// --- The rest of the page.
	$('undo').addEventListener('click', async () => {
		const res = await ask('undo', {});
		if (res.error) return saved(res.error, true);
		take(res.state);
		saved('✓ Taken back');
		replay();
	});
	$('takes').addEventListener('change', async (e) => { sel = null; take((await ask('take', { take: +e.target.value })).state); });
	$('close').addEventListener('click', async () => { await ask('close', {}); document.body.innerHTML = '<p style="padding:24px">The studio is closed. You can close this page.</p>'; });
	$('play').addEventListener('click', () => { replaying = null; tell(at.playing ? 'pause' : 'play'); });
	$('make').addEventListener('click', async () => { const res = await ask('video', {}); if (res.state) { state.video = res.state.video; video(); } });
	const replays = () => { $('replays').classList.toggle('on', !!prefs.replays); };
	$('replays').addEventListener('click', () => { prefs.replays = !prefs.replays; store('axx-studio', prefs); replays(); });
	replays();

	addEventListener('message', (e) => {
		if (e.origin !== location.origin || !e.data || e.data.axxStage !== 'at') return;
		at = e.data;
		if (!state) return;
		// What plays again stops where what was picked ends. The stage says
		// where it is a moment late: what plays again stops at its end only
		// once the stage has been seen before that end.
		if (replaying && !replaying.begun) replaying.begun = at.t < replaying.until - 0.05;
		else if (replaying && at.t >= replaying.until - 0.01) { replaying = null; tell('pause'); }
		voices();
		head();
	});
	addEventListener('keydown', (e) => {
		if (/INPUT|TEXTAREA|SELECT/.test(e.target.tagName) || !state) return;
		const beats = state.timeline.beats, mod = e.metaKey || e.ctrlKey;
		if (e.key === ' ') { e.preventDefault(); replaying = null; tell(at.playing ? 'pause' : 'play'); }
		if (e.key === 'Escape') { if (!drawer.hidden) { drawer.hidden = true; return; } hideMenu(); sel = null; timeline(); inspector(); library(); }
		if ((e.key === 'Delete' || e.key === 'Backspace') && sel && ['move', 'card', 'scene', 'thing', 'cardtr', 'take', 'call'].includes(sel.kind)) { e.preventDefault(); remove(); }
		if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
			replaying = null;
			const t = e.key === 'ArrowRight' ? beats.find((b) => b > at.t + 0.01) ?? total() : [...beats].reverse().find((b) => b < at.t - 0.3) ?? 0;
			tell('seek', { t });
			const s = state.said.find((x) => !x.card && t + 0.01 >= x.start && t + 0.01 < x.end), cue = s && cueAt(s.line);
			if (cue) { sel = { kind: 'line', step: cue.step }; timeline(); inspector(); library(); }
		}
		if (mod && e.key === 'z') { e.preventDefault(); $('undo').click(); }
		if (mod && e.key === 'c' && !getSelection().toString()) copy();
		if (mod && e.key === 'v') { e.preventDefault(); paste(); }
		if (mod && e.key === 'd') { e.preventDefault(); duplicate(); }
	});

	// The file may change in an editor too, and a video is made meanwhile:
	// the studio looks, and shows it.
	setInterval(async () => {
		if (typing || press || writing || recording || document.hidden) return;
		// An answer that comes after the answer to a change is from before
		// it: what the studio shows is newer.
		const asked = taken;
		const res = await ask('state').catch(() => null);
		if (!res || !res.state || !state || writing || taken !== asked) return;
		if (res.state.version !== state.version) return take(res.state);
		if (JSON.stringify(res.state.video) !== JSON.stringify(state.video)) { state.video = res.state.video; video(); }
	}, 1200);

	ask('state').then((res) => { take(res.state); saved('Every change is written into the feature file'); $('saved').className = 'saved'; });
})();
