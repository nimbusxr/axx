// The screens: a browser, a phone, a desktop, as the run's cameras saw them.
// A take has their pictures, each with the moment of the run it was taken
// at; a screen shows the picture of the moment the stage plays. The pictures
// are loaded before the first is asked for, and drawn on a canvas, so that
// the picture of a moment is there the moment it is asked for.
//
// A screen stands on the stage as what it is: a page in a browser's window,
// with its title on the tab and its address in the bar; a phone's screen in
// a phone. The window and the phone are drawn here, of no make.
(() => {
	const pictures = {};
	// A stage that films loads a picture only as a frame asks for it (film.go:
	// asked), knowing each one's size from the start: sized, by file. Those
	// on their way, and when each was last asked for, by the video's time.
	let sized = null;
	const coming = new Set(), used = {};
	axxStage.preload = (take, sizes) => {
		sized = sizes || null;
		if (sized) return Promise.resolve();
		const wanted = (take.footage || []).filter((shot) => !pictures[shot.file]);
		let left = wanted.length;
		const say = () => { axxStage.starting = 'loading the pictures of its screens: ' + left + ' of ' + wanted.length + ' to come'; };
		say();
		return Promise.all(wanted.map((shot) => new Promise((done) => {
			const img = new Image();
			img.onload = img.onerror = () => { left--; say(); done(); };
			img.src = 'footage/' + shot.file;
			pictures[shot.file] = img;
		})));
	};
	// pictureOf is a shot's picture: where the stage loads them as asked, it
	// is on its way the first time, and seek waits for it (film.go).
	function pictureOf(shot) {
		let img = pictures[shot.file];
		if (!sized) return img;
		if (axxStage.measuring) return img || notHere;
		if (axxStage.state) used[shot.file] = axxStage.state.t;
		if (img) return img;
		// Loaded as a preloaded one is: a picture decoded otherwise (decode())
		// can be drawn a shade apart.
		img = new Image();
		const on = new Promise((done) => { img.onload = img.onerror = done; }).then(() => coming.delete(on));
		coming.add(on);
		img.src = 'footage/' + shot.file;
		pictures[shot.file] = img;
		return img;
	}
	// What a screen has of a picture that has not come: its size is known.
	const notHere = {};
	// Whether a picture a frame asked for is on its way, and its coming.
	axxStage.loading = () => coming.size > 0;
	axxStage.loaded = async () => {
		while (coming.size) await Promise.all([...coming]);
		// What has not been asked for in a while goes: a canvas keeps what was
		// drawn of it, and a picture asked for again is loaded again.
		const now = axxStage.state ? axxStage.state.t : 0;
		for (const [file, at] of Object.entries(used)) {
			if (Math.abs(now - at) > FORGET) { delete pictures[file]; delete used[file]; }
		}
	};
	// How long, in the video's time, a picture asked for no more is kept.
	const FORGET = 20;

	// The last picture taken of a screen by the moment of the run the stage
	// plays, or the screen's first, where the moment is before it.
	function shotOf(state, surface) {
		let shot = null, first = null;
		for (const s of state.take.footage || []) {
			if (s.surface !== surface) continue;
			first = first || s;
			if (s.at <= state.runTime + 1e-6) shot = s;
		}
		return shot || first;
	}

	// The screens in a shot's picture, each as [x, y, width, height]: those
	// the take says, or the whole picture.
	const screensOf = (shot, img) => (shot.screens && shot.screens.length ? shot.screens : [[0, 0, ...pictureSize(shot, img)]]);
	// pictureSize is a picture's size: the picture's own, or, where the stage loads
	// them as asked, what Go said of it, so that a screen is laid out the same
	// before its picture comes as after (it is drawn when it comes).
	const pictureSize = (shot, img) => (img && img.naturalWidth ? [img.naturalWidth, img.naturalHeight] : (sized && sized[shot.file]) || null);
	// here is whether a picture has come, to be drawn.
	const here = (img) => !!(img && img.naturalWidth);
	// unpainted lays a canvas out at the size a part of a picture that has not
	// come yet will have: drawn as it comes (seek waits for it).
	function unpainted(canvas, w, h) {
		if (canvas.width === w && canvas.height === h) return;
		// A canvas sized anew is empty: it has no picture drawn on it now.
		canvas.width = w;
		canvas.height = h;
		delete canvas.dataset.file;
	}

	// paint draws a part of a picture on a canvas, once.
	function paint(canvas, shot, img, part) {
		const key = shot.file + ' ' + part.join(',');
		if (canvas.dataset.file === key) return;
		if (!here(img)) return unpainted(canvas, part[2], part[3]);
		canvas.dataset.file = key;
		canvas.width = part[2];
		canvas.height = part[3];
		canvas.getContext('2d').drawImage(img, part[0], part[1], part[2], part[3], 0, 0, part[2], part[3]);
		axxStage.touch();
	}
	const px = (n) => n.toFixed(2) + 'px';
	const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x));
	const ease = (x) => (x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2);

	// The moment of the video at which its picture is first of a moment of
	// the run: a screen shows then what it showed at that moment.
	function videoTimeOf(tl, at) {
		for (const seg of tl.segments) {
			if (seg.kind === 'card' || seg.to === undefined || seg.to < at - 1e-6) continue;
			const lead = seg.kind === 'step' ? seg.lead || 0 : 0;
			if (seg.kind !== 'step' || at <= seg.from || seg.to <= seg.from) return seg.start + lead;
			return seg.start + lead + (at - seg.from) / (seg.to - seg.from) * (seg.end - seg.start - lead);
		}
		return tl.duration;
	}

	// Where a screen's pointer is at the moment the stage plays, where the
	// take has it apart from the pictures (a shot's pointer): x and y in the
	// picture, how much of it shows, and how far a press has spread (0 to 1,
	// or none). The run only says where the pointer was when a step acted;
	// the stage has it set off before that, so that it glides there and is
	// there as the step acts, and presses.
	function pointerOf(state, surface) {
		const tl = state.timeline, hand = surface === 'phone' || surface === 'tablet' || surface === 'foldable';
		// What a step did with the camera off stays out of the picture: only
		// where the pointer was during a step the video shows counts.
		const filmed = (at) => tl.segments.some((seg) => seg.kind === 'step' && seg.to !== undefined && at >= seg.from - 0.05 && at <= seg.to + 0.05);
		const events = [];
		let last = null;
		for (const s of state.take.footage || []) {
			if (s.surface !== surface || !s.pointer) continue;
			const presses = s.presses || 0;
			if (last && s.pointer[0] === last.x && s.pointer[1] === last.y && presses === last.presses) continue;
			last = { x: s.pointer[0], y: s.pointer[1], presses, press: presses > (last ? last.presses : 0), at: videoTimeOf(tl, s.at) };
			if (filmed(s.at)) events.push(last);
		}
		const t = state.t;
		// A hand has not been on the screen for a while when it touches again
		// after this long: it comes afresh then, as for its first touch.
		const away = 3.4;
		const fresh = (i) => !i || hand && events[i].at - events[i - 1].at > away;
		// How long it takes to each place: longer the further it is, and no
		// longer than the time since it came to the one before. A hand takes
		// longer to come than a pointer does.
		const takes = (i) => {
			if (fresh(i)) return hand ? 0.7 : 0.3;
			const a = events[i - 1], b = events[i], far = Math.hypot(b.x - a.x, b.y - a.y);
			return Math.max(0.12, Math.min(0.3 + far / 2400, b.at - a.at));
		};
		let k = -1;
		for (let i = 0; i < events.length; i++) if (events[i].at - takes(i) <= t) k = i;
		if (k < 0) return null;
		const to = events[k], comes = fresh(k), from = comes ? to : events[k - 1], m = ease(clamp((t - (to.at - takes(k))) / takes(k)));
		let shows = comes ? m : 1;
		// A hand with nothing more to touch for a while goes, a moment after
		// its touch: it does not stay over the screen.
		if (hand && (k === events.length - 1 || fresh(k + 1)) && t > to.at + 0.9) shows = 1 - ease(clamp((t - to.at - 0.9) / 0.5));
		if (shows < 0.002) return null;
		const press = to.press && t >= to.at && t < to.at + 0.5 ? (t - to.at) / 0.5 : null;
		return { x: from.x + (to.x - from.x) * m, y: from.y + (to.y - from.y) * m, shows, press };
	}

	// pointerIn is where a screen's pointer or hand is at a moment, as parts
	// of the screen's page (its width and its height), or null where it is
	// on none: for the camera, which can look where a step acts.
	axxStage.pointerIn = (state, surface) => {
		const shot = shotOf(state, surface), img = shot && pictureOf(shot);
		if (!img || !pictureSize(shot, img)) return null;
		const part = screensOf(shot, img)[0], p = pointerOf(state, surface);
		if (!p || p.x < part[0] || p.y < part[1] || p.x > part[0] + part[2] || p.y > part[1] + part[3]) return null;
		return { x: (p.x - part[0]) / part[2], y: (p.y - part[1]) / part[3] };
	};

	// The pointer, an arrow as desktops draw it (axx's own videos have the
	// same), with the ring a press leaves.
	const arrow = '<b class="pointer" hidden><i></i><svg viewBox="-1 -1 15 22"><path d="M0 0L0 17L4.2 13.2L7 19.6L9.8 18.4L7.1 12.1L12.4 12.1Z" fill="#141418"/><path d="M1.2 2.9L1.2 14.2L4.6 11.1L7.6 18L8.2 17.7L5.4 11L9.6 11Z" fill="#fafafa"/></svg></b>';
	// point puts a screen's pointer where it is, over the part of the picture
	// the screen shows.
	function point(el, state, surface, part) {
		const p = pointerOf(state, surface);
		// Not where it is off what the screen shows.
		el.hidden = !p || p.x < part[0] || p.y < part[1] || p.x > part[0] + part[2] || p.y > part[1] + part[3];
		if (el.hidden) return;
		el.style.cssText = 'left:' + ((p.x - part[0]) / part[2] * 100).toFixed(3) + '%;top:' + ((p.y - part[1]) / part[3] * 100).toFixed(3) + '%' +
			(p.shows < 0.999 ? ';opacity:' + p.shows.toFixed(3) : '') + (p.press === null ? '' : ';--press:' + p.press.toFixed(3));
		el.dataset.press = p.press === null ? '' : 'on';
	}

	// The room a screen has, as its surface lays it out.
	const roomOf = (el) => {
		const s = el.querySelector('.screen');
		return { w: s.clientWidth, h: s.clientHeight, half: el.dataset.slot === 'half' };
	};


	axxStage.scene('browser', {
		mount(el) {
			el.innerHTML = '<div class="screen screen-browser"><div class="window pane">' +
				'<div class="win-bar pane-bar"><i></i><i></i><i></i><span class="win-tab pane-tab"></span></div>' +
				'<div class="win-tools"><em>‹</em><em>›</em><em>↻</em><div class="win-address"><span class="win-host"></span><span class="win-path"></span></div></div>' +
				'<div class="win-page"><canvas></canvas>' + arrow + '</div></div></div>';
		},
		render(el, state) {
			const shot = shotOf(state, 'browser'), win = el.querySelector('.window');
			const img = shot && pictureOf(shot);
			win.hidden = !img || !pictureSize(shot, img);
			if (win.hidden) return;
			const part = screensOf(shot, img)[0];
			paint(el.querySelector('canvas'), shot, img, part);
			// The page as large as its room lets it be, under the window's bar
			// and its address, which are as high as every window's.
			const room = roomOf(el), aspect = part[2] / part[3];
			const over = win.querySelector('.win-bar').offsetHeight + win.querySelector('.win-tools').offsetHeight;
			const high = Math.min(room.h - over, room.w / aspect);
			win.style.cssText = 'width:' + px(high * aspect) + ';--page:' + px(high);
			const address = shot.address || '', cut = address.indexOf('/');
			const host = cut < 0 ? address : address.slice(0, cut);
			el.querySelector('.win-host').textContent = host;
			el.querySelector('.win-path').textContent = cut < 0 ? '' : address.slice(cut);
			el.querySelector('.win-tab').textContent = shot.title || host || 'New tab';
			point(el.querySelector('.pointer'), state, 'browser', part);
		},
	});

	// What works a phone where the stage has no model of a hand (hand.js): a
	// pointer as a browser has it over what can be clicked, a small hand,
	// white with a dark edge as the browser's arrow is, its forefinger's tip
	// where the run touched the screen, and the ring a touch leaves. It is
	// drawn from plain shapes, of no one's make.
	const hand = '<b class="hand" hidden><i></i><svg viewBox="0 0 18 24"><g fill="#fafafa" stroke="#141418" stroke-width="0.8" stroke-linejoin="round">' +
		'<rect x="9.2" y="8" width="3" height="6.5" rx="1.5"/><rect x="12.2" y="9" width="2.8" height="6" rx="1.4"/><rect x="15" y="10.2" width="2.4" height="5.2" rx="1.2"/>' +
		'<rect x="2.2" y="10.5" width="3.4" height="6.2" rx="1.7" transform="rotate(-35 3.9 13.6)"/>' +
		'<path d="M4.8 13.4Q4.6 12 6 12H16Q17.4 12 17.4 13.5V16.5Q17.4 20 14.6 20.5H8.4Q5.6 20.2 4.8 16.6Z"/>' +
		'<rect x="5.8" y="1" width="3.6" height="13" rx="1.8"/><rect x="6.6" y="20.3" width="9.4" height="3.2" rx="0.8"/></g></svg></b>';
	// touch puts the hand where it is on a phone's screen, which is a part of
	// the picture: it comes up from under the screen for its first touch,
	// goes from touch to touch, and dips as it touches. On a screen on its
	// side (turned), the picture is painted on the device upright, a quarter
	// turned to its left: its top edge on the device's left.
	function touch(el, p, part, turned) {
		const here = !!p && p.x >= part[0] && p.y >= part[1] && p.x <= part[0] + part[2] && p.y <= part[1] + part[3];
		el.hidden = !here;
		if (!here) return null;
		// Down as it touches, and up again: quicker down than up.
		const down = p.press === null ? 0 : p.press < 0.3 ? p.press / 0.3 : 1 - (p.press - 0.3) / 0.7;
		const x = (p.x - part[0]) / part[2], y = (p.y - part[1]) / part[3];
		const [left, top] = turned ? [y, 1 - x] : [x, y];
		el.style.cssText = 'left:' + (left * 100).toFixed(3) + '%;top:' + (top * 100).toFixed(3) + '%' +
			(p.shows < 0.999 ? ';--come:' + p.shows.toFixed(3) : '') + (down > 0.004 ? ';--down:' + down.toFixed(3) : '') + (p.press === null ? '' : ';--press:' + p.press.toFixed(3));
		el.dataset.press = p.press === null ? '' : 'on';
		return down;
	}
	// The hand as a model of one, where the stage has it (hand.js): it then
	// draws the hand, turned as the phone is, and the pointer only marks
	// where its finger's tip is.
	let model = null;

	// The devices a screen can be in, of no make, sized as real ones are: a
	// phone, a tablet and a folding phone, each a surface of its own, as the
	// run's device said what it is (never what its picture's shape is). rim
	// is how thick a device's body is round its screen, in hundredths of its
	// long side (a folding phone's: its hinge): each is drawn as long as the
	// room is high, so every device's rim is as thin on the screen as a
	// phone's. long is how long its long side is, in metres, so that the
	// hand beside it is as large as a hand is; keys are its buttons as it
	// stands upright, each on an edge, from so far along it for so long (in
	// hundredths of the edge, from its top or its left). A phone has its
	// power button on its right and its volume on its left; a tablet its
	// button on its top edge and its volume on its right; a folding phone
	// its buttons on the right of the half that stays as it folds.
	const devices = {
		phone: { rim: 2, long: 0.15, keys: [['right', 24, 10], ['left', 19, 7], ['left', 28, 7]] },
		tablet: { rim: 2, long: 0.2476, keys: [['top', 84, 7], ['right', 9, 5], ['right', 16, 5]] },
		foldable: { rim: 2, long: 0.155, keys: [['right', 22, 9], ['right', 36, 12]] },
	};
	// A phone's short side, in metres: a phone 15 cm long, of a screen of
	// 19.5 by 9.
	const PHONE_SHORT = 0.0725;
	// A phone's or a tablet's body for its screen's picture, upright: w and h
	// for a short side of 1, and its rim in hundredths of that short side,
	// which the stylesheet sizes it by. A screen on its side is the device
	// upright, turned (rolled) a quarter to its right, so that turning it is
	// one motion.
	const bodyOf = (kind, part) => {
		const a = Math.min(part[2], part[3]) / Math.max(part[2], part[3]), r = devices[kind].rim / 100;
		const h = 1 / (a * (1 - 2 * r) + 2 * r);
		return { kind, ...devices[kind], w: 1, h, rim: 100 * r * h };
	};
	const key = ([edge, from, long]) => {
		const across = edge === 'top' || edge === 'bottom';
		return '<u class="key" style="' + edge + ':calc(var(--key) * -1.05);' + (across ? 'left:' + from + '%;width:' + long + '%;height' : 'top:' + from + '%;height:' + long + '%;width') + ':calc(var(--key) * 1.7)"></u>';
	};

	// A device is a solid thing: a slab, as thick as one is, made of thin
	// layers one behind another from its glass to its back, each the device's
	// outline, so that its side is there to see from wherever it is looked
	// at. The layers in its middle carry its buttons. It stands turned a
	// little (--rest), and turns further as the camera does (--turn, which the
	// camera gives a scene that is solid instead of turning its picture).
	const layers = 22;
	// slab is a slab's layers, from its back to under its glass, with its
	// buttons on those in from to to of its thickness.
	const slab = (keys, from, to) => {
		let html = '';
		for (let i = layers; i >= 1; i--) {
			// The side is brightest at its two rims, and darker between.
			// A folding phone's halves are one body shut, their glass faces
			// together: the shine of those faces' edges goes (--glassward).
			const along = i / layers, shine = Math.pow(Math.abs(along - 0.5) * 2, 2.2);
			html += '<i class="phone-layer" style="--i:' + i + ';--shine:' + shine.toFixed(3) + ';--glassward:' + (along < 0.5 ? 1 : 0) + '">' + (along > from && along < to ? keys : '') + '</i>';
		}
		return html;
	};
	// A screen's glass: the picture the run's screen showed, and the next one
	// over it, which shows through as the device turns (cross).
	const front = (cls) => '<div class="phone-front' + (cls ? ' ' + cls : '') + '"><div class="phone-screen"><canvas class="now"></canvas><canvas class="next"></canvas>' + hand + '</div><b class="phone-glass"></b></div>';
	// A phone or a tablet: one slab and its glass.
	const handheld = (d) => '<div class="phone' + (d.kind === 'tablet' ? ' tablet' : '') + '" data-kind="' + d.kind + '" data-long="' + d.long + '"><div class="phone-slab"><div class="phone-large">' +
		slab(d.keys.map(key).join(''), 0.3, 0.7) + front() + '</div></div><b class="phone-shade"></b></div>';
	// A folding phone: two halves side by side about the hinge between them,
	// the inner screen across both. The half on the left swings about the
	// hinge over the other as it shuts, and its back has the outer screen.
	// One body whichever way it is folded, so that folding it is one motion:
	// shut, it is the two halves one on the other, twice as thick.
	const foldable = (d) => '<div class="phone fold" data-kind="foldable" data-long="' + d.long + '"><div class="phone-slab"><div class="phone-large">' +
		'<div class="fold-half fold-right">' + slab(d.keys.map(key).join(''), 0.2, 0.8) + front('inner') + '</div>' +
		'<div class="fold-half fold-left">' + slab('', 0, 0) + front('inner') + '<div class="fold-back">' + front('outer') + '</div></div>' +
		'</div></div><b class="phone-shade"></b></div>';

	// How long a device takes, in seconds of the video, to turn on its side
	// or back (as a hand turns it), to fold shut or open, and to go between
	// partly open and unfolded. A change plays around the moment the run's
	// screen first showed it, so that the screen shows what the run's did
	// before it and after it.
	const TURN = 0.8, FOLD = 1.2, BEND = 0.6;
	// How long the picture before a turn and the one after show through each
	// other, around that moment.
	const CROSS = 0.24;
	// How a folding phone's halves stand, in degrees, each turned toward the
	// other about the hinge: shut, the left one is over the right one; partly
	// open, both are turned a little; unfolded, they lie flat.
	const swings = { closed: [180, 0], half: [7, 7], open: [0, 0] };
	const swingOf = (fold) => swings[fold] || swings.open;
	// The screens in a shot's picture, as screensOf has them, of a picture
	// that is loaded (the stage loads them all before it draws).
	const partsOf = (shot) => {
		if (shot.screens && shot.screens.length) return shot.screens;
		const size = sized && sized[shot.file];
		if (size) return [[0, 0, size[0], size[1]]];
		const img = pictures[shot.file];
		return img && img.naturalWidth ? [[0, 0, img.naturalWidth, img.naturalHeight]] : [];
	};
	// A device's pose in a shot: on its side (its screen wider than it is
	// tall), and how it is folded.
	const poseIn = (shot, i) => {
		const part = partsOf(shot)[i];
		return part ? { side: part[2] > part[3], fold: (shot.folds || [])[i] || '' } : null;
	};
	// rolled is how far a device in a pose is turned to its right, in
	// degrees: a quarter when it is on its side. A folding phone open is
	// whatever shape its inner screen is, its hinge upright: only shut does it
	// turn on its side.
	const rolled = (surface, pose) => (pose.side && (surface !== 'foldable' || pose.fold === 'closed') ? 90 : 0);

	// The changes of pose of each device of a surface, as the run's pictures
	// of it changed, worked out once a take: each with the device's index,
	// when the run's screen first showed it, the poses before and after, and
	// the pictures either side of it.
	const posings = new WeakMap();
	function changesOf(take, surface) {
		const footage = take.footage || [];
		let mine = posings.get(footage);
		if (!mine || mine.n !== footage.length) {
			mine = { n: footage.length, by: {} };
			posings.set(footage, mine);
		}
		if (mine.by[surface]) return mine.by[surface];
		const out = [], last = [];
		for (const s of footage) {
			if (s.surface !== surface) continue;
			partsOf(s).forEach((_, i) => {
				const pose = poseIn(s, i), was = last[i];
				if (was && (was.pose.fold !== pose.fold || rolled(surface, was.pose) !== rolled(surface, pose))) {
					out.push({ i, at: s.at, from: was.pose, to: pose, before: was.shot, after: s });
				}
				last[i] = { pose, shot: s };
			});
		}
		mine.by[surface] = out;
		return out;
	}
	// motionOf is the change device i of a surface is in at the moment the
	// stage plays, with how far along it is (k, eased, from 0 to 1) and the
	// moment of the video the run's screen first showed it (mid); null where
	// the device is still.
	function motionOf(state, surface, i) {
		for (const c of changesOf(state.take, surface)) {
			if (c.i !== i) continue;
			const shut = c.from.fold === 'closed' || c.to.fold === 'closed';
			const d = c.from.fold !== c.to.fold ? (shut ? FOLD : BEND) : TURN;
			const mid = videoTimeOf(state.timeline, c.at), k = (state.t - (mid - d / 2)) / d;
			if (k > 0 && k < 1) return { ...c, k: ease(k), mid };
		}
		return null;
	}

	// The last picture of device i of a surface by the moment the stage
	// plays whose pose is what want says, or its first after that moment.
	function shotWhere(state, surface, i, want) {
		let shot = null, first = null;
		for (const s of state.take.footage || []) {
			if (s.surface !== surface || !partsOf(s)[i] || !want(poseIn(s, i))) continue;
			first = first || s;
			if (s.at <= state.runTime + 1e-6) shot = s;
			else if (shot) break;
		}
		return shot || first;
	}

	// saidOf is what device i said of its screen in a shot (what: its sizes,
	// how large it is, or its corners, how round), or what the nearest shot of
	// the device folded alike says: a device's screen is what it is, and the
	// first pictures of a run may come before the device said it (it is asked
	// as its screen first shows). Without that, its model would change as
	// what it said came.
	function saidOf(state, surface, i, shot, what) {
		const ok = (z) => !!z && Math.max(...z) > 0;
		if (!shot) return null;
		if (ok((shot[what] || [])[i])) return shot[what][i];
		const shut = (poseIn(shot, i) || {}).fold === 'closed';
		let best = null, gap = Infinity;
		for (const s of state.take.footage || []) {
			const z = (s[what] || [])[i], pose = poseIn(s, i);
			if (s.surface !== surface || !ok(z) || !pose || (pose.fold === 'closed') !== shut) continue;
			if (Math.abs(s.at - shot.at) < gap) [best, gap] = [z, Math.abs(s.at - shot.at)];
		}
		return best;
	}
	// sizeOf is how large device i's screen is in a shot, in metres.
	function sizeOf(state, surface, i, shot) {
		return saidOf(state, surface, i, shot, 'sizes');
	}
	// rounds gives a screen's glass its corners: each as round, next to the
	// roundest, as device i says of the screen in a shot (upper left, upper
	// right, lower right, lower left, as the device stands upright). A device
	// that does not say is as round at every corner.
	function rounds(front, state, surface, i, shot) {
		if (!front) return;
		const said = saidOf(state, surface, i, shot, 'corners');
		const most = said ? Math.max(...said) : 0;
		['ul', 'ur', 'lr', 'll'].forEach((corner, j) => {
			front.style.setProperty('--screen-' + corner, (most > 0 ? said[j] / most : 1).toFixed(3));
		});
	}

	// drawTurned paints a part of a picture on a canvas upright, or a quarter
	// turned to its left (turned), as the screen of a device on its side is
	// painted on the device upright, which is then turned to its right.
	function drawTurned(canvas, shot, part, turned) {
		const img = shot && pictureOf(shot);
		if (!img || !pictureSize(shot, img)) return;
		const key = shot.file + ' ' + part.join(',') + (turned ? ' turned' : '');
		if (canvas.dataset.file === key) return;
		if (!here(img)) return unpainted(canvas, turned ? part[3] : part[2], turned ? part[2] : part[3]);
		canvas.dataset.file = key;
		const [x, y, w, h] = part, ctx = canvas.getContext('2d');
		canvas.width = turned ? h : w;
		canvas.height = turned ? w : h;
		if (turned) {
			ctx.translate(0, w);
			ctx.rotate(-Math.PI / 2);
		}
		ctx.drawImage(img, x, y, w, h, 0, 0, w, h);
		axxStage.touch();
	}
	// show puts a screen's two pictures on its glass: now, and next over it as
	// much as through says (0 to 1).
	function show(screen, now, next, through) {
		const [a, b] = screen.querySelectorAll('canvas');
		drawTurned(a, now.shot, now.part, now.turned);
		b.hidden = !next || through <= 0.001;
		if (!b.hidden) {
			drawTurned(b, next.shot, next.part, next.turned);
			b.style.opacity = through.toFixed(3);
		}
	}
	// The pictures a turning device shows: the one before the turn until the
	// moment its screen turned, the one after from then, and both through
	// each other around that moment.
	function crossOf(state, m) {
		return clamp((state.t - (m.mid - CROSS / 2)) / CROSS);
	}

	// lookOf is how device i of a surface stands at the moment the stage
	// plays: its body (upright, for a short side of 1, or a folding phone's
	// for a hinge 1 long), how far it is rolled, how a folding phone's halves
	// stand, and the pictures on its glass.
	function lookOf(state, surface, shot, part, i) {
		const m = motionOf(state, surface, i), pose = poseIn(shot, i);
		const roll = m ? rolled(surface, m.from) + (rolled(surface, m.to) - rolled(surface, m.from)) * m.k : rolled(surface, pose);
		if (surface !== 'foldable') {
			const b = bodyOf(surface, part);
			const screen = (s) => ({ shot: s, part: partsOf(s)[i], turned: partsOf(s)[i][2] > partsOf(s)[i][3] });
			let now = screen(shot), next = null, through = 0;
			if (m && m.from.side !== m.to.side) {
				const t = crossOf(state, m);
				if (t > 0 && t < 1) [now, next, through] = [screen(m.before), screen(m.after), t];
			}
			return { b, roll, uw: b.w, uh: b.h, now, next, through, moving: !!m };
		}
		// A folding phone: its halves as each is as tall as its hinge is long
		// (1), its rim as thin as a phone's. Its screens are the pictures of
		// them nearest the moment the stage plays.
		const d = devices.foldable, r = d.rim / 100;
		const ishot = shotWhere(state, surface, i, (p) => p.fold !== 'closed'), oshot = shotWhere(state, surface, i, (p) => p.fold === 'closed');
		const inner = ishot && partsOf(ishot)[i], outer = oshot && partsOf(oshot)[i];
		const [l0, r0] = swingOf(m ? m.from.fold : pose.fold), [l1, r1] = swingOf(m ? m.to.fold : pose.fold);
		const k = m ? m.k : 0;
		const left = l0 + (l1 - l0) * k, right = r0 + (r1 - r0) * k;
		// A half fits the screen that shows: open, half the inner screen (side
		// by side about the hinge); shut, the outer screen, which fills it.
		// As it folds, it goes from the one to the other as far as it is shut.
		// A screen the run never showed is as the other is.
		const fits = (aspect) => aspect * (1 - 2 * r) + 2 * r;
		const open = inner ? fits(inner[2] / 2 / inner[3]) : null;
		const shut = outer ? fits(Math.min(outer[2], outer[3]) / Math.max(outer[2], outer[3])) : null;
		const shutness = (1 - Math.cos(left * Math.PI / 180)) / 2;
		const hw = open === null ? shut || 0.45 : shut === null ? open : open + (shut - open) * shutness;
		// What it takes of the room: both halves while the left one is out to
		// the side, the right one alone once it is over it, and between them
		// as smoothly as the half swings (no faster where it is edge on).
		const deg = Math.PI / 180;
		const uw = hw * (1 + (1 + Math.cos(left * deg)) / 2 * Math.cos(right * deg));
		// Shut and turning on its side or back: its outer screen's pictures
		// through each other around the moment the run's turned.
		let turn = null;
		if (m && m.from.fold === m.to.fold && m.from.side !== m.to.side) {
			const t = crossOf(state, m);
			turn = { before: m.before, after: m.after, through: t > 0 && t < 1 ? t : -1 };
		}
		return { b: { kind: 'foldable', ...d, w: uw, h: 1, rim: 100 * r / hw }, roll, uw, uh: 1, hw, left, right, turn, inner: ishot, outer: oshot, moving: !!m };
	}

	// render draws the devices of a surface as they stand at the moment the
	// stage plays: each turned as its screen is, a folding phone folded as it
	// is, and each change of those a motion, as a hand makes it.
	function renderDevices(el, state, surface) {
		const shot = shotOf(state, surface), host = el.querySelector('.phones');
		const img = shot && pictureOf(shot);
		host.hidden = !img || !pictureSize(shot, img);
		if (host.hidden) return;
		const parts = screensOf(shot, img);
		while (host.children.length > parts.length) host.lastChild.remove();
		const looks = parts.map((part, i) => lookOf(state, surface, shot, part, i));
		looks.forEach((look, i) => {
			if (host.children[i]) return;
			const html = surface === 'foldable' ? foldable(look.b) : handheld(look.b);
			host.appendChild(new DOMParser().parseFromString(html, 'text/html').body.firstChild);
		});
		// Each as long as the room is high, upright or on its side (a folding
		// phone: its hinge), and all of them no wider than the room. Beside
		// something else on a wide page, a device takes its own width, and one
		// on its side no more than half the page.
		const room = roomOf(el), gap = room.h * 0.045, between = gap * (parts.length - 1);
		const most = room.half && innerWidth > innerHeight ? innerWidth * 0.5 : room.w;
		const deg = Math.PI / 180;
		// A device's footprint as it is turned: the box round it.
		const box = (l) => {
			const c = Math.abs(Math.cos(l.roll * deg)), s = Math.abs(Math.sin(l.roll * deg));
			return { w: c * l.uw + s * l.uh, h: s * l.uw + c * l.uh };
		};
		// How long a device is, in the room's height: a phone's or a tablet's
		// long side, a folding phone's hinge.
		const longOf = (l) => (surface === 'foldable' ? 1 : l.uh);
		const all = looks.reduce((sum, l) => sum + box(l).w * room.h / longOf(l), 0) + between;
		let scale = 1;
		if ((!room.half || looks.some((l) => l.roll > 45)) && all > most) scale = (most - between) / (all - between);
		host.style.cssText = 'gap:' + px(gap);
		const finger = pointerOf(state, surface);
		const fine = Math.max(1, Math.min(4, Math.ceil(devicePixelRatio || 1)));
		looks.forEach((l, i) => {
			const body = host.children[i], part = parts[i];
			const unit = scale * room.h / longOf(l), size = box(l);
			let down = null;
			if (surface === 'foldable') {
				// The inner screen's picture across its halves, the outer one's on
				// the back of the half that swings.
				const ishot = l.inner, oshot = l.outer;
				if (ishot) {
					const p = partsOf(ishot)[i], w = Math.round(p[2] / 2);
					// The left half's picture goes on past the hinge as far as its
					// glass does (stage.css: 1.5 of the half's hundredths, its rim
					// left out), under the right half's.
					const past = Math.min(p[2] - w, Math.round(w * 1.5 / (100 - l.b.rim)));
					show(body.querySelector('.fold-left > .phone-front .phone-screen'), { shot: ishot, part: [p[0], p[1], w + past, p[3]] });
					show(body.querySelector('.fold-right > .phone-front .phone-screen'), { shot: ishot, part: [p[0] + w, p[1], p[2] - w, p[3]] });
				}
				// A screen on its side is painted on the half upright, turned.
				const screen = (s) => ({ shot: s, part: partsOf(s)[i], turned: partsOf(s)[i][2] > partsOf(s)[i][3] });
				const back = body.querySelector('.fold-back .phone-screen');
				if (l.turn && l.turn.through >= 0) show(back, screen(l.turn.before), screen(l.turn.after), l.turn.through);
				else if (oshot) show(back, screen(oshot));
				// Each screen's corners as its device says: the outer one's
				// nearly square at the hinge, as an iPhone Duo's is.
				rounds(body.querySelector('.fold-back > .phone-front'), state, surface, i, oshot);
				rounds(body.querySelector('.fold-left > .phone-front'), state, surface, i, ishot);
				rounds(body.querySelector('.fold-right > .phone-front'), state, surface, i, ishot);
				// The hand on the screen that shows, while the phone is still.
				const marks = body.querySelectorAll('.hand');
				marks.forEach((mark) => (mark.hidden = true));
				if (!l.moving) {
					if (poseIn(shot, i).fold === 'closed') {
						down = touch(body.querySelector('.fold-back .hand'), finger, part, part[2] > part[3]);
					} else {
						const w = Math.round(part[2] / 2);
						const d0 = touch(body.querySelector('.fold-left > .phone-front .hand'), finger, [part[0], part[1], w, part[3]]);
						const d1 = touch(body.querySelector('.fold-right > .phone-front .hand'), finger, [part[0] + w, part[1], part[2] - w, part[3]]);
						down = d0 !== null ? d0 : d1;
					}
				}
				body.style.setProperty('--hw', px(l.hw * unit));
				body.style.setProperty('--swing-l', l.left.toFixed(3) + 'deg');
				body.style.setProperty('--swing-r', l.right.toFixed(3) + 'deg');
				// How far it is shut, which its spine rounds by, and how flat its
				// halves lie, unfolded, over the last few degrees.
				body.style.setProperty('--shut', ((1 - Math.cos(l.left * deg)) / 2).toFixed(3));
				body.style.setProperty('--flat', clamp(1 - (Math.abs(l.left) + Math.abs(l.right)) / 10).toFixed(3));
			} else {
				const screen = body.querySelector('.phone-screen');
				show(screen, l.now, l.next, l.through);
				rounds(body.querySelector('.phone-front'), state, surface, i, l.now.shot);
				const mark = body.querySelector('.hand');
				down = l.moving ? null : touch(mark, finger, part, l.now.turned);
				if (l.moving) mark.hidden = true;
			}
			body.querySelectorAll('.hand').forEach((mark) => mark.classList.toggle('model', !!model));
			if (down !== null && model) body.dataset.touched = '1';
			else delete body.dataset.touched;
			// Each is turned toward the middle of those it stands among, and
			// one alone a little to its left.
			const rest = parts.length > 1 ? (i - (parts.length - 1) / 2) * -18 : restOf(el);
			// A browser paints what is turned in space at the page's own pixels,
			// which are fewer than the picture's where the video is large: so
			// the device is laid out as many times larger as the picture has
			// pixels for each of the page's, and made that much smaller again
			// as it is turned (--fine). Its box is its footprint as it is
			// turned; the device itself is laid out upright in its middle
			// (--uw, --uh), and turned to its right as far as it is on its side (--side).
			const short = surface === 'foldable' ? l.hw * unit : unit;
			body.style.width = px(size.w * unit);
			body.style.height = px(size.h * unit);
			body.style.setProperty('--uw', px(l.uw * unit));
			body.style.setProperty('--uh', px(l.uh * unit));
			body.style.setProperty('--wide', px((surface === 'foldable' ? 2 * l.hw : l.uw) * unit));
			body.style.setProperty('--short', px(short));
			body.style.setProperty('--rest', rest.toFixed(1) + 'deg');
			body.style.setProperty('--side', l.roll.toFixed(3) + 'deg');
			body.style.setProperty('--fine', fine);
			body.style.setProperty('--rim', l.b.rim.toFixed(3));
			// How long the side is that its length in metres (data-long) is of:
			// a phone's or a tablet's long side, a folding phone's hinge, which
			// the hand is sized by.
			body.dataset.span = ((surface === 'foldable' ? 1 : l.uh) * unit).toFixed(2);
			// How long it really is, where its device said how large its screen
			// is (a shot's sizes, in metres): a phone's or a tablet's long side,
			// a folding phone's hinge (its screen's height open, its long side
			// shut), with its rim. A wide folding phone is shorter than a phone.
			// Else as long as one of its kind.
			const real = sizeOf(state, surface, i, shot), rim = devices[surface].rim / 100;
			let long = devices[surface].long;
			if (real && real[0] > 0 && real[1] > 0) {
				const screen = surface === 'foldable' && poseIn(shot, i).fold !== 'closed' ? real[1] : Math.max(real[0], real[1]);
				long = screen / (1 - 2 * rim);
			}
			body.dataset.long = long.toFixed(4);
			// What is as large on every device as it really is (its buttons, its
			// edge, the hand that works it where the stage has no model of one)
			// is sized for a phone's short side, 7.25 cm, as many times smaller
			// as this one's short side is larger (--phone-ratio): a tablet's is
			// 2.5 times a phone's, a wide folding phone's half a little more.
			const shortSide = surface === 'foldable' ? long * l.hw : long / l.uh;
			body.style.setProperty('--phone-ratio', (PHONE_SHORT / shortSide).toFixed(4));
		});
		// The model of a hand is drawn once the devices are where they are.
		if (!model) return;
		const body = host.querySelector('.phone[data-touched]');
		try {
			if (body && finger) {
				const down = finger.press === null ? 0 : finger.press < 0.3 ? finger.press / 0.3 : 1 - (finger.press - 0.3) / 0.7;
				model.draw(model.made, el, body, body.querySelector('.hand:not([hidden])') || body.querySelector('.hand'), { shows: finger.shows, down });
			} else {
				model.hide(el);
			}
		} catch (e) {
			// A browser that cannot draw it: the pointer, from now on.
			axxStage.handProblem = String(e && e.stack || e);
			model = null;
		}
	}

	// The devices' surfaces: a phone's, a tablet's and a folding phone's
	// screens, each in its device, as the run's device said what it is.
	for (const surface of ['phone', 'tablet', 'foldable']) {
		axxStage.scene(surface, {
			// The camera turns the device itself, not a picture of it.
			solid: true,
			// It is a device: the stylesheet lays it out as one (stage.js).
			device: true,
			async prepare() {
				if (window.axxHand && !model) model = await window.axxHand;
			},
			mount(el) {
				el.innerHTML = '<div class="screen screen-phone"><div class="phones"></div></div>';
			},
			render(el, state) {
				renderDevices(el, state, surface);
			},
		});
	}

	// restOf is how far a device stands turned, by where it is on the page:
	// in its middle, alone, a little to its left (-17deg), so that its side
	// shows; toward what stands beside it, a quarter of the page away from the
	// middle, turned to it (15deg). Between the two, between: as the device
	// slides aside for what comes beside it, it turns as it goes, and its
	// model does not jump from one way to the other.
	function restOf(el) {
		const r = el.getBoundingClientRect();
		const d = Math.max(-1, Math.min(1, (r.left + r.width / 2 - innerWidth / 2) / (innerWidth / 4)));
		return d <= 0 ? -17 + 32 * -d : -17 + 2 * d;
	}

	// The part of a desktop's pictures its apps' windows are ever in, over
	// the whole take: what the stage shows of the desktop, so that its
	// picture stays as large as it is when a window comes or goes.
	const frames = new WeakMap();
	function frameOf(take) {
		const footage = take.footage || [];
		const had = frames.get(footage);
		if (had && had.n === footage.length) return had.frame;
		let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
		for (const s of footage) {
			if (s.surface !== 'desktop') continue;
			for (const [x, y, w, h] of s.screens || []) {
				x0 = Math.min(x0, x); y0 = Math.min(y0, y); x1 = Math.max(x1, x + w); y1 = Math.max(y1, y + h);
			}
		}
		const frame = x1 > x0 && y1 > y0 ? [x0, y0, x1 - x0, y1 - y0] : null;
		frames.set(footage, { n: footage.length, frame });
		return frame;
	}

	// A desktop app is its windows: each as the screen showed it, where it
	// was, and nothing of the screen around them. The run says where the
	// windows are in each picture (a shot's screens, the front one first);
	// a take that does not say shows the whole screen.
	const corner = 9;
	axxStage.scene('desktop', {
		mount(el) {
			el.innerHTML = '<div class="screen screen-desktop"><div class="desk"><canvas></canvas>' + arrow + '</div></div>';
		},
		render(el, state) {
			const shot = shotOf(state, 'desktop'), canvas = el.querySelector('canvas'), desk = el.querySelector('.desk');
			const img = shot && pictureOf(shot);
			el.querySelector('.screen').hidden = !img || !pictureSize(shot, img);
			if (!img || !pictureSize(shot, img)) return;
			const frame = frameOf(state.take), part = frame || [0, 0, ...pictureSize(shot, img)];
			desk.classList.toggle('whole', !frame);
			if (!frame) {
				paint(canvas, shot, img, part);
			} else {
				const windows = shot.screens || [], key = shot.file + ' ' + part.join(',') + ' ' + windows.join(';');
				if (canvas.dataset.file !== key && !here(img)) unpainted(canvas, part[2], part[3]);
				else if (canvas.dataset.file !== key) {
					canvas.dataset.file = key;
					canvas.width = part[2];
					canvas.height = part[3];
					const ctx = canvas.getContext('2d');
					// From the back one to the front one, each with a window's
					// round corners: what the screen has behind a corner is not
					// the window's.
					for (const [x, y, w, h] of [...windows].reverse()) {
						ctx.save();
						ctx.beginPath();
						ctx.roundRect(x - part[0], y - part[1], w, h, Math.min(corner, w / 2, h / 2));
						ctx.clip();
						ctx.drawImage(img, x, y, w, h, x - part[0], y - part[1], w, h);
						ctx.restore();
					}
					axxStage.touch();
				}
			}
			// As large as its room lets it be, and not much larger than its
			// pixels: a small window is not blown up. The pointer is as large
			// as it was on that screen, whose points are several pixels where
			// it draws at a scale (a shot's scale), and no larger than reads
			// well on the stage.
			const room = roomOf(el), aspect = part[2] / part[3];
			const high = Math.min(room.h, room.w / aspect, part[3] * 1.5);
			const u = Math.min(5.4 * high / part[3] * (shot.scale || 1), Math.min(innerWidth, innerHeight) * 0.0075);
			desk.style.cssText = 'width:' + px(high * aspect) + ';height:' + px(high) + ';--u:' + px(u);
			point(el.querySelector('.pointer'), state, 'desktop', part);
		},
	});
})();
