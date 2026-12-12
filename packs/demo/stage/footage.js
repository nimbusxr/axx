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
	axxStage.preload = (take) => {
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
	const screensOf = (shot, img) => (shot.screens && shot.screens.length ? shot.screens : [[0, 0, img.naturalWidth, img.naturalHeight]]);

	// paint draws a part of a picture on a canvas, once.
	function paint(canvas, shot, img, part) {
		const key = shot.file + ' ' + part.join(',');
		if (canvas.dataset.file === key) return;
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
		const tl = state.timeline, hand = surface === 'phone';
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
		const shot = shotOf(state, surface), img = shot && pictures[shot.file];
		if (!img || !img.naturalWidth) return null;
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
			const img = shot && pictures[shot.file];
			win.hidden = !img || !img.naturalWidth;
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
	// goes from touch to touch, and dips as it touches.
	function touch(el, p, part) {
		const here = !!p && p.x >= part[0] && p.y >= part[1] && p.x <= part[0] + part[2] && p.y <= part[1] + part[3];
		el.hidden = !here;
		if (!here) return null;
		// Down as it touches, and up again: quicker down than up.
		const down = p.press === null ? 0 : p.press < 0.3 ? p.press / 0.3 : 1 - (p.press - 0.3) / 0.7;
		el.style.cssText = 'left:' + ((p.x - part[0]) / part[2] * 100).toFixed(3) + '%;top:' + ((p.y - part[1]) / part[3] * 100).toFixed(3) + '%' +
			(p.shows < 0.999 ? ';--come:' + p.shows.toFixed(3) : '') + (down > 0.004 ? ';--down:' + down.toFixed(3) : '') + (p.press === null ? '' : ';--press:' + p.press.toFixed(3));
		el.dataset.press = p.press === null ? '' : 'on';
		return down;
	}
	// The hand as a model of one, where the stage has it (hand.js): it then
	// draws the hand, turned as the phone is, and the pointer only marks
	// where its finger's tip is.
	let model = null;

	// The devices a screen can be in, of no make, sized as real ones are: a
	// phone, and a tablet, whose screen is nearer square. rim is how thick a
	// device's body is round its screen, in hundredths of its short side;
	// long is how long its long side is, in metres, so that the hand beside
	// it is as large as a hand is; keys are its buttons as it stands upright,
	// each on an edge, from so far along it for so long (in hundredths of the
	// edge, from its top or its left). A phone has its power button on its
	// right and its volume on its left; a tablet its button on its top edge
	// and its volume on its right.
	const devices = {
		phone: { rim: 4.2, long: 0.15, keys: [['right', 24, 10], ['left', 19, 7], ['left', 28, 7]] },
		tablet: { rim: 6, long: 0.2476, keys: [['top', 84, 7], ['right', 9, 5], ['right', 16, 5]] },
		// A folding phone: shut, its outer screen on a body of two halves, one on
		// the other; open, its inner screen across both, side by side, flat
		// when it is unfolded and toward each other when it is partly open.
		shut: { rim: 4.2, long: 0.155, keys: [['right', 22, 9], ['right', 36, 12]] },
		open: { rim: 3, long: 0.155, keys: [['right', 22, 9], ['right', 36, 12]] },
	};
	// What a screen's picture says of the device it is in: a tablet where its
	// short side is more than 0.6 of its long side, and on its side where it
	// is wider than it is tall. w and h are its body's, for a short side of 1.
	const deviceOf = (part, fold) => {
		const a = part[2] / part[3], side = a > 1;
		// A folding phone is one where the run says so (a shot's folds): its
		// screens' shapes are a phone's or a tablet's.
		const kind = fold === 'open' || fold === 'half' ? 'open' : fold === 'closed' ? 'shut' : Math.min(a, 1 / a) >= 0.6 ? 'tablet' : 'phone', r = devices[kind].rim / 100;
		return { kind, side, ...devices[kind], w: side ? a * (1 - 2 * r) + 2 * r : 1, h: side ? 1 : (1 - 2 * r) / a + 2 * r };
	};
	// A device on its side is turned to its right: its top edge is its right,
	// and its right edge its bottom, which the camera sees, with the buttons
	// on them.
	const turned = { top: 'right', right: 'bottom', bottom: 'left', left: 'top' };
	const key = (d, [edge, from, long]) => {
		if (d.side) [edge, from] = [turned[edge], edge === 'left' || edge === 'right' ? 100 - from - long : from];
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
	// buttons on those in from to to of its thickness. A folding phone shut is
	// two slabs with a seam between them: its layers in the middle are dark.
	const slab = (keys, from, to, seam) => {
		let html = '';
		for (let i = layers; i >= 1; i--) {
			// The side is brightest at its two rims, and darker between.
			const along = i / layers, shine = Math.pow(Math.abs(along - 0.5) * 2, 2.2);
			const dark = seam && Math.abs(along - 0.52) < 0.05;
			html += '<i class="phone-layer' + (dark ? ' seam' : '') + '" style="--i:' + i + ';--shine:' + (seam ? Math.pow(Math.abs((along * 2) % 1 - 0.5) * 2, 2.2) : shine).toFixed(3) + '">' + (along > from && along < to ? keys : '') + '</i>';
		}
		return html;
	};
	const front = (mark) => '<div class="phone-front"><div class="phone-screen"><canvas></canvas>' + mark + '</div><b class="phone-glass"></b></div>';
	const phone = (d) => {
		const shape = d.kind + (d.side ? ' side' : ''), keys = d.keys.map((k) => key(d, k)).join('');
		const open = d.kind === 'open', cls = d.kind === 'tablet' ? ' tablet' : d.kind === 'shut' ? ' fold shut' : open ? ' fold open' : '';
		let html = '<div class="phone' + cls + (d.side ? ' side' : '') + '" data-shape="' + shape + '" data-long="' + d.long + '"><div class="phone-slab"><div class="phone-large">';
		if (open) {
			// Its two halves, each a slab, turned a little toward each other
			// about the hinge between them; the buttons on the right one.
			html += '<div class="fold-half fold-left">' + slab('', 0, 0) + front(hand) + '</div>' +
				'<div class="fold-half fold-right">' + slab(keys, 0.2, 0.8) + front(hand) + '</div>';
		} else if (d.kind === 'shut') {
			// The buttons on the half its screen is on.
			html += slab(keys, 0.08, 0.42, true) + front(hand);
		} else {
			html += slab(keys, 0.3, 0.7) + front(hand);
		}
		return html + '</div></div><b class="phone-shade"></b></div>';
	};

	axxStage.scene('phone', {
		// The camera turns the phone itself, not a picture of it.
		solid: true,
		async prepare() {
			if (window.axxHand && !model) model = await window.axxHand;
		},
		mount(el) {
			el.innerHTML = '<div class="screen screen-phone"><div class="phones"></div></div>';
		},
		render(el, state) {
			const shot = shotOf(state, 'phone'), host = el.querySelector('.phones');
			const img = shot && pictures[shot.file];
			host.hidden = !img || !img.naturalWidth;
			if (host.hidden) return;
			const parts = screensOf(shot, img), made = parts.map((part, i) => deviceOf(part, (shot.folds || [])[i]));
			while (host.children.length > parts.length) host.lastChild.remove();
			// A device whose screen is now of another shape is made again.
			made.forEach((d, i) => {
				const shape = d.kind + (d.side ? ' side' : ''), body = host.children[i];
				if (body && body.dataset.shape === shape) return;
				if (body) body.remove();
				host.insertBefore(new DOMParser().parseFromString(phone(d), 'text/html').body.firstChild, host.children[i] || null);
			});
			// Each as tall as the room, and all of them no wider than it. Beside
			// something else on a wide page, a device takes its own width, and
			// one on its side no more than half the page.
			const room = roomOf(el), gap = room.h * 0.045, between = gap * (parts.length - 1);
			const most = room.half && innerWidth > innerHeight ? innerWidth * 0.5 : room.w;
			let scale = 1;
			// A device on its side is as large as it is upright: its long side is
			// as long as the room is high, whichever way it stands.
			const longest = (d) => (d.side ? d.w : d.h);
			const all = made.reduce((sum, d) => sum + d.w * room.h / longest(d), 0) + between;
			if ((!room.half || made.some((d) => d.side)) && all > most) scale = (most - between) / (all - between);
			host.style.cssText = 'gap:' + px(gap);
			const finger = pointerOf(state, 'phone');
			let modelled = false;
			parts.forEach((part, i) => {
				const body = host.children[i];
				const glass = body.querySelectorAll('canvas'), marks = body.querySelectorAll('.hand');
				let down = null;
				if (glass.length > 1) {
					// A folding phone open: its screen's picture across its halves,
					// and the hand on the half it touches.
					const half = Math.round(part[2] / 2);
					const halves = [[part[0], part[1], half, part[3]], [part[0] + half, part[1], part[2] - half, part[3]]];
					halves.forEach((h, j) => {
						paint(glass[j], shot, img, h);
						const d = touch(marks[j], finger, h);
						if (d !== null) down = d;
					});
					body.classList.toggle('half', (shot.folds || [])[i] === 'half');
				} else {
					paint(glass[0], shot, img, part);
					down = touch(marks[0], finger, part);
				}
				marks.forEach((mark) => mark.classList.toggle('model', !!model));
				if (down !== null && model) body.dataset.touched = '1';
				else delete body.dataset.touched;
				modelled = modelled || down !== null;
				// Each is turned toward the middle of those it stands among, and
				// one alone a little to its left.
				const rest = parts.length > 1 ? (i - (parts.length - 1) / 2) * -18 : beside(el) * 15 || -17;
				// A browser paints what is turned in space at the page's own pixels,
				// which are fewer than the picture's where the video is large: so
				// the phone is laid out as many times larger as the picture has
				// pixels for each of the page's, and made that much smaller again
				// as it is turned (--fine).
				const fine = Math.max(1, Math.min(4, Math.ceil(devicePixelRatio || 1)));
				const d = made[i], short = scale * room.h / longest(d);
				body.style.cssText = 'width:' + px(d.w * short) + ';height:' + px(d.h * short) + ';--wide:' + px(d.w * short) + ';--short:' + px(short) + ';--rest:' + rest.toFixed(1) + 'deg;--fine:' + fine;
			});
			// The model of a hand is drawn once the phones are where they are.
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
		},
	});

	// Which side of a phone what stands beside it is on: 1 to its right, -1
	// to its left, 0 where it stands alone.
	function beside(el) {
		if (!el.dataset.beside) return 0;
		const r = el.getBoundingClientRect();
		return r.left + r.width / 2 < innerWidth / 2 ? 1 : -1;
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
			const img = shot && pictures[shot.file];
			el.querySelector('.screen').hidden = !img || !img.naturalWidth;
			if (!img || !img.naturalWidth) return;
			const frame = frameOf(state.take), part = frame || [0, 0, img.naturalWidth, img.naturalHeight];
			desk.classList.toggle('whole', !frame);
			if (!frame) {
				paint(canvas, shot, img, part);
			} else {
				const windows = shot.screens || [], key = shot.file + ' ' + part.join(',') + ' ' + windows.join(';');
				if (canvas.dataset.file !== key) {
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
