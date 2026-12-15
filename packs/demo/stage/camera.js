// The camera: in a look that has one ("set", "layers"), every surface of the
// video stands on the stage all the time, each at a place of its own, and the
// picture is what a camera sees of them. What a segment shows is in front of
// it, sharp and square to it; the others stand to the sides, further off and
// out of focus.
//
// Two things move, apart. A transition is how one thing goes as another
// comes: the whole picture from one scene to the next
// (timeline.segments[].camera.move), one thing in it, the window under the
// diagram or a surface (timeline.segments[].things), and a card over the set
// (timeline.segments[].transition). A move of the camera is what it does
// within a scene, at any moment (timeline.camera): it goes where the move
// says, and stays there until the next move or the next scene.
//
// Nothing here keeps a clock or a state of its own: where everything stands
// at a moment is worked out from that moment (at), so a video can ask for any
// moment in any order, and a show plays the same moves.
(() => {
	const S = axxStage;
	const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x));
	const ease = (x) => (x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2);
	const mix = (a, b, m) => a + (b - a) * m;
	const px = (n) => (Math.abs(n) < 0.005 ? '0' : n.toFixed(2)) + 'px';

	// A look's numbers, in widths of the picture where they are lengths. far
	// is how far the camera is from what it frames: the further, the flatter.
	// fill is how much of its plain room what is shown takes, the rest being
	// left for what stands beside it. A surface the segment does not show
	// stands aside of the middle and back behind it, turned turn degrees
	// toward the middle, out of focus by blur and dimmed by dim; each one
	// beyond it stands further (the ...More numbers). swing is how far the
	// camera draws back on its way from one picture to another. When the
	// camera shows them all, each is turned wideTurn degrees more than the one
	// nearer the middle.
	const looks = {
		set: { far: 1.5, fill: 0.9, turn: 40, turnMore: 7, aside: 0.52, asideMore: 0.2, back: 0.2, backMore: 0.22, blur: 2.5, blurMore: 1.5, dim: 0.5, swing: 0.1, wideTurn: 7 },
		layers: { far: 1.5, fill: 0.92, turn: 0, turnMore: 0, aside: 0.4, asideMore: 0.17, back: 0.34, backMore: 0.34, blur: 3, blurMore: 2.5, dim: 0.5, swing: 0.03, wideTurn: 0 },
	};
	S.looks = looks;
	// look registers a look of a pack's or a project's own, by its numbers:
	// what it leaves out is as in the set.
	S.look = (name, numbers) => { looks[name] = { ...looks.set, ...numbers }; };

	// The transitions from one picture to the next. One draws back on its way
	// (swing: how much of the look's), goes at its own pace (ease: from 0 to
	// 1) and, with place, puts a surface where it wants it on the way:
	// place(pose, on) is given where the surface would be (turn, x, y, w, h,
	// back, blur, dim, zoom, opacity) and how far it is (on.raw and on.m,
	// from 0 to 1, the surface's name, and whether it is what comes), and
	// changes the pose.
	//
	// The pack's own: from one scene to the next the camera is there at once
	// (cut), goes straight across the set (glide) or swings round, drawing
	// back (swing); where only how a scene is framed changes, it comes in or
	// draws back (in, out). By the others the one scene goes as the other
	// comes, each where it shows: what comes is where it will be, what goes
	// where it was, and cross says what each does on the way (e: how far the
	// transition is, from 0 to 1; comes: whether it is what comes). They are
	// the ways one thing in the picture comes and goes too, and the ways a
	// surface comes in and goes out at its moment ([animate ... in]).
	// Which way a side is: across (x) and down (y).
	const WAYS = { left: [-1, 0], right: [1, 0], up: [0, -1], down: [0, 1] };
	// What comes in from a side, by the time it is there (e from 0 to 1).
	const fromSide = (q, on) => {
		const [x, y] = WAYS[on.side] || WAYS.left, far = -(1 - on.e);
		q.x += x * far * on.wide * 1.05 / q.zoom;
		q.y += y * far * on.high * 1.05 / q.zoom;
	};
	const moves = {
		cut: {},
		// What is in both scenes goes to where it stands in the next, making
		// room, and what comes fades in where it will be once there is room:
		// what goes fades where it was.
		merge: { merge: true },
		glide: {},
		swing: { swing: 1 },
		in: {},
		out: {},
		// It fades in, or away: the one fades as the other comes.
		dissolve: { cross: (q, on) => { q.opacity *= on.comes ? on.e : 1 - on.e; } },
		// It slides in from a side, or off to it.
		slide: {
			cross: (q, on) => {
				if (on.comes) return fromSide(q, on);
				const [x, y] = WAYS[on.side] || WAYS.left;
				q.x += x * on.e * on.wide * 1.05 / q.zoom;
				q.y += y * on.e * on.high * 1.05 / q.zoom;
			},
		},
		// A line goes across the picture: the scene is wiped away before it,
		// and the next is there behind it.
		wipe: { cross: (q, on) => { q.wipe = { side: on.side || 'left', e: on.e, comes: on.comes }; } },
		// It comes from far off, or goes toward you.
		scale: {
			cross: (q, on) => {
				q.zoom *= on.comes ? 0.55 + 0.45 * on.e : 1 + on.e * 1.3;
				q.opacity *= on.comes ? clamp(on.e * 1.6) : 1 - clamp(on.e * 1.6);
			},
		},
		// The scene goes out of focus as the next comes into it.
		blur: { cross: (q, on) => { q.blur += (on.comes ? 1 - on.e : on.e) * 26; q.opacity *= on.comes ? on.e : 1 - on.e; } },
		// The scene turns away on its edge, and the next turns to face.
		flip: {
			cross: (q, on) => {
				const turn = on.comes ? clamp(2 - on.e * 2) : clamp(on.e * 2);
				q.turn += (on.comes ? -1 : 1) * turn * 88;
				q.opacity *= on.comes ? (on.e < 0.5 ? 0 : 1) : (on.e < 0.5 ? 1 : 0);
			},
		},
		// It opens from its middle in a circle that grows, or closes into it
		// (alone: going out by itself, not under what comes).
		iris: { cross: (q, on) => { if (on.comes || on.alone) q.clip = 'circle(' + ((on.comes ? on.e : 1 - on.e) * 75).toFixed(2) + '% at 50% 50%)'; } },
		// The one spins, and as it is edge on it is the other, which spins on
		// to face: the one's frame grows into the other's on the way. Alone,
		// it spins away, or in.
		spin: { pairs: true, cross: (q, on) => turnInto(q, on, 90) },
		// The one's frame goes to where the other stands, and takes its
		// shape, the one fading into the other.
		morph: { pairs: true, cross: (q, on) => turnInto(q, on, 0) },
	};
	// turnInto has the one that goes become the one that comes (on.partner:
	// where the other stands, as a pose): the two share one frame, from the
	// one's place and shape to the other's, and turn (angle) as they go. A
	// way that pairs (pairs) is given the other where there is one.
	function turnInto(q, on, angle) {
		const e = on.e, s = ease(e);
		if (on.partner) {
			const A = on.comes ? on.partner : { ...q }, B = on.comes ? { ...q } : on.partner;
			q.x = mix(A.zoom * A.x, B.zoom * B.x, s) / q.zoom;
			q.y = mix(A.zoom * A.y, B.zoom * B.y, s) / q.zoom;
			q.sx = mix(A.w * A.zoom, B.w * B.zoom, s) / (q.w * q.zoom);
			q.sy = mix(A.h * A.zoom, B.h * B.zoom, s) / (q.h * q.zoom);
			for (const key of ['back', 'blur', 'dim']) q[key] = mix(A[key], B[key], s);
		}
		if (!angle) {
			const f = clamp((e - 0.25) / 0.5);
			q.opacity *= on.comes ? f : 1 - f;
			return;
		}
		// Edge on at the middle: the one until then, the other after.
		const half = on.comes ? clamp(e * 2 - 1) : clamp(e * 2), dir = on.side === 'left' || on.side === 'down' ? -1 : 1;
		const turned = on.comes ? -dir * angle * (1 - ease(half)) : dir * angle * ease(half);
		if (on.side === 'up' || on.side === 'down') q.pitch = (q.pitch || 0) + turned;
		else q.turn -= turned;
		q.opacity *= on.comes ? (e >= 0.5 ? 1 : 0) : (e < 0.5 ? 1 : 0);
	}
	// How a transition gets there, as its cue says (motion.go's Eases).
	const EASE_OF = {
		smooth: ease,
		linear: (x) => x,
		snap: (x) => 1 - Math.pow(1 - x, 4),
	};
	// How much of a crossing's time, at its start and its end, a surface that
	// stands aside takes to go from there and to come back there.
	const EDGE = 0.12;
	// What one thing in the picture does where it changes and no cue says
	// how: nothing, it is there at once, but where the project has the video
	// animate by itself (auto).
	const THING = { kind: 'dissolve', over: 0.5 };
	const thingBy = (tl) => (tl.auto ? THING : { kind: 'cut', over: 0 });


	// What each segment's picture is of: the surfaces it shows and how they
	// are framed. A card's is the picture it lies over.
	function shots(tl) {
		if (tl.__shots && tl.__shots.length === tl.segments.length) return tl.__shots;
		const out = [];
		tl.segments.forEach((seg, i) => {
			if (seg.kind === 'card' || !(seg.show || []).length && seg.kind !== 'step') { out.push(null); return; }
			const show = seg.show && seg.show.length ? seg.show : ['diagram'];
			const before = out.slice(0, i).reverse().find((s) => s);
			const same = before && before.show.join() === show.join();
			out.push({ show, framing: seg.camera ? seg.camera.framing || '' : same ? before.framing : '', window: seg.window || '', card: seg.card ? { scale: seg.card.scale || 0.5, place: seg.card.place || 'right' } : null });
		});
		// A card, and a picture of nothing, is of what was there before it, or,
		// at the start, of what comes.
		for (let i = 0; i < out.length; i++) if (!out[i]) out[i] = out[i - 1] || out.slice(i).find((s) => s) || { show: ['diagram'], framing: '' };
		// What a shot shows has what stands with it there too (a scene's with,
		// or another's standsWith): asked is what the cut asked for, show all of
		// it, and owner whose each of the others is.
		for (const s of out) {
			if (s.asked) continue;
			s.asked = s.show;
			s.owner = {};
			s.show = [];
			for (const name of s.asked) {
				s.show.push(name);
				for (const w of S.standing(name)) {
					if (!s.asked.includes(w) && !s.owner[w]) { s.show.push(w); s.owner[w] = name; }
				}
			}
			s.key = s.asked.join('+') + (s.window ? '|' + s.window : '') + (s.card ? '|card:' + s.card.scale + ':' + s.card.place : '');
		}
		Object.defineProperty(tl, '__shots', { value: out, enumerable: false, configurable: true });
		return out;
	}

	// Every surface the video shows, in the order it first shows them: that
	// is the order they stand in, from left to right.
	const setOf = (tl) => [...new Set(shots(tl).flatMap((s) => s.show))];

	// at is the camera at a moment: the picture it comes from and the one it
	// goes to, how far it is between them (0 to 1), and what a card does.
	function at(state, data) {
		const tl = data.timeline, look = looks[tl.look];
		if (!look) return null;
		const all = shots(tl), i = Math.max(0, state.segmentIndex), seg = state.segment;
		const to = all[i], from = i > 0 ? all[i - 1] : to;
		const cam = seg.camera || {};
		const since = state.t - (seg.start || 0);
		let raw = 1;
		if (cam.move && cam.move !== 'cut' && cam.over > 0 && i > 0) raw = clamp(since / cam.over);
		// A move the stage does not know is a sweep.
		const how = moves[cam.move || 'cut'] || moves.swing;
		const c = { look, name: tl.look, from, to, index: i, raw, since, m: (how.ease || EASE_OF[cam.ease] || ease)(raw), move: cam.move || 'cut', side: cam.side || '', how, turned: 0, set: setOf(tl), things: seg.things || {}, pair: cam.from && cam.to ? [cam.from, cam.to] : null };
		// mains are the surfaces the cut asks for, in the order they stand in;
		// owners whose each of the others is, which stand with one of them.
		c.mains = [...new Set(all.flatMap((s) => s.asked))];
		c.owners = {};
		for (const s of all) for (const [name, owner] of Object.entries(s.owner)) if (!c.mains.includes(name)) c.owners[name] = owner;
		// A card is there in its own segment, with what is behind its words:
		// the stage, out of focus and dimmed (blur), a ground of its own
		// (solid), or the stage as it is (clear); what it does is its
		// animations, at their moments.
		const k = seg.kind === 'card' ? seg : state.lingering;
		if (k) {
			const bg = k.background || 'blur';
			c.card = { text: k.text, lies: bg === 'solid' ? 'solid' : 'over', bg, start: k.start, end: k.end };
		}
		return c;
	}

	// Where each surface would be laid out for a shot, were it shown the
	// plain way: measured once for each shot, by laying it out so.
	const measured = new WeakMap();
	// A show's page is in a window its presenter moves and makes larger: when
	// it changes size, every room is measured again. A video's page never does.
	addEventListener('resize', () => {
		const host = document.querySelector('#stage .surfaces');
		if (host) measured.delete(host);
	});
	// What a scene draws only to be measured asks for no picture of a screen
	// that the stage loads as asked (footage.js): a screen is laid out by its
	// picture's size, which is known before the picture comes.
	function measuring(f) {
		S.measuring = (S.measuring || 0) + 1;
		try { return f(); } finally { S.measuring--; }
	}
	function rects(host, mounted, shot, state) {
		return measuring(() => rectsOf(host, mounted, shot, state));
	}
	function rectsOf(host, mounted, shot, state) {
		let cache = measured.get(host);
		if (!cache) measured.set(host, cache = {});
		if (cache[shot.key]) return cache[shot.key];
		// With everything the video has to show in it: a surface's letters are
		// measured too, and one that is still empty has none.
		const full = S.stateAt(state.duration);
		const names = Object.keys(mounted);
		// What a card above or below the others leaves them.
		host.style.setProperty('--card-scale-of', String(shot.card ? shot.card.scale : 0.5));
		for (const name of names) {
			const el = mounted[name].el, shown = shot.asked.includes(name);
			el.hidden = !shown;
			el.style.cssText = '';
			if (shown) { S.slot(el, name, shot.asked); mounted[name].scene.render(el, full); }
			// A card smaller than the picture takes its share, where it stands.
			if (shown && name === 'card' && shot.card) { el.dataset.place = shot.card.place; el.style.setProperty('--card-scale', String(shot.card.scale)); }
		}
		const base = host.getBoundingClientRect(), out = {};
		for (const name of shot.asked) {
			const el = mounted[name].el, r = el.getBoundingClientRect();
			out[name] = { x: r.left - base.left, y: r.top - base.top, w: r.width, h: r.height, filled: filled(el, r.width), font: lettersOf(el) };
		}
		// What stands with one of them has the lower part of its room, under
		// it: a row as wide as it is, which those that are there at a moment
		// share side by side (placed). None covers another.
		for (const owner of shot.asked) {
			const with_ = shot.show.filter((name) => shot.owner[name] === owner);
			if (!with_.length) continue;
			const R = { ...out[owner] };
			let row;
			if (innerHeight > innerWidth) {
				// In an upright video the surface is as high as what it draws
				// needs, and the row has all that is left under it.
				const el = mounted[owner].el, style = getComputedStyle(el);
				let top = Infinity, bottom = -Infinity;
				for (const child of el.children) {
					const r = child.getBoundingClientRect();
					if (r.height > 0) { top = Math.min(top, r.top); bottom = Math.max(bottom, r.bottom); }
				}
				const drawn = bottom > top ? bottom - top : R.h * 0.4;
				const high = Math.min(R.h * 0.6, Math.max(R.h * 0.2, drawn + parseFloat(style.paddingTop) + parseFloat(style.paddingBottom) + R.w * 0.05));
				const gap = R.h * 0.015;
				out[owner].h = high;
				row = { x: R.x, y: R.y + high + gap, w: R.w, h: R.h - high - gap };
			} else if (shot.window === 'right' || shot.window === 'left') {
				// Where a cue says so ([window right], [window left]), what
				// stands with a surface stands at that side of it, as high as it
				// is, and not under: a narrow diagram leaves that room empty,
				// and a payload has more lines there. The surface has the width
				// of what it draws (its stylesheet draws it for that room:
				// data-window), between a third and three fifths of the room.
				mounted[owner].el.dataset.window = 'side';
				const wide = Math.min(0.6, Math.max(0.36, drawn(mounted[owner], R, state) / R.w + 0.1)) * R.w, gap = R.w * 0.02;
				delete mounted[owner].el.dataset.window;
				out[owner].w = wide;
				out[owner].filled = wide;
				if (shot.window === 'right') {
					row = { x: R.x + wide + gap, y: R.y, w: R.w - wide - gap, h: R.h, side: 'right' };
				} else {
					out[owner].x = R.x + R.w - wide;
					row = { x: R.x, y: R.y, w: R.w - wide - gap, h: R.h, side: 'left' };
				}
			} else if (shot.window === 'top') {
				// Over the surface ([window top]): the same two rooms, the
				// other way up.
				out[owner].h = R.h * 0.58;
				out[owner].y = R.y + R.h * 0.42;
				row = { x: R.x, y: R.y, w: R.w, h: R.h * 0.39 };
			} else {
				out[owner].h = R.h * 0.58;
				row = { x: R.x, y: R.y + R.h * 0.61, w: R.w, h: R.h * 0.39 };
			}
			out[owner].beside = !!row.side;
			for (const name of with_) {
				const el = mounted[name].el;
				el.hidden = false;
				el.style.cssText = 'position:absolute;flex:none;left:' + px(row.x) + ';top:' + px(row.y) + ';width:' + px(row.w) + ';height:' + px(row.h);
				el.dataset.with = owner;
				if (row.side) el.dataset.side = row.side; else delete el.dataset.side;
				S.slot(el, owner, shot.asked);
				mounted[name].scene.render(el, full);
				out[name] = { ...row, row, gap: R.w * 0.03, filled: row.w, font: lettersOf(el) };
			}
		}
		return cache[shot.key] = out;
	}

	// drawn is how wide what a surface draws is, at its widest in the video:
	// a surface draws other things over a video (a diagram's cue goes to
	// another map), so every picture of it is looked at.
	function drawn(mo, R, state) {
		return measuring(() => drawnOver(mo, R, state));
	}
	function drawnOver(mo, R, state) {
		const el = mo.el;
		let most = 0;
		for (const seg of state.timeline.segments) {
			if (seg.kind === 'card') continue;
			mo.scene.render(el, S.stateAt(Math.max(seg.start, seg.end - 0.001)));
			let left = Infinity, right = -Infinity;
			const look = (node, depth) => {
				for (const child of node.children) {
					const r = child.getBoundingClientRect();
					if (!(r.width > 0)) continue;
					// What only takes its room's width says nothing of what is drawn.
					if (r.width >= R.w * 0.9 && depth < 3) { look(child, depth + 1); continue; }
					left = Math.min(left, r.left); right = Math.max(right, r.right);
				}
			};
			look(el, 0);
			if (right > left) most = Math.max(most, right - left);
		}
		return most || R.w * 0.5;
	}

	// The size most of a surface's letters are: what it is read at.
	function lettersOf(el) {
		const sizes = {};
		const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
		for (let n = walk.nextNode(); n; n = walk.nextNode()) {
			const length = n.nodeValue.trim().length;
			if (!length || !n.parentElement) continue;
			// As large as they show: a part of a page can be drawn larger (zoom).
			const size = parseFloat(getComputedStyle(n.parentElement).fontSize) * (n.parentElement.currentCSSZoom || 1);
			sizes[size] = (sizes[size] || 0) + length;
		}
		let most = 0, at = 0;
		for (const [size, length] of Object.entries(sizes)) if (length > most) { most = length; at = parseFloat(size); }
		return at;
	}

	// How wide what a surface draws is, in its room: a phone's picture is
	// narrower than the room it stands in. It is the widest thing in it that
	// does not just take the room's width.
	function filled(el, width) {
		// A surface with a ground of its own (a board) is as wide as its room.
		if (!/rgba\(0, 0, 0, 0\)|transparent/.test(getComputedStyle(el).backgroundColor)) return width;
		let most = 0;
		const look = (node, depth) => {
			for (const child of node.children) {
				const w = child.getBoundingClientRect().width;
				if (w > 0 && w < width * 0.97) most = Math.max(most, w);
				else if (w > 0 && depth < 4) look(child, depth + 1);
			}
		};
		look(el, 0);
		return most || width;
	}

	// The shot a surface was last shown in, by a segment, or the one it is
	// first shown in: it keeps that one's room while it stands aside.
	function homeOf(all, name, i) {
		for (let j = i; j >= 0; j--) if (all[j].show.includes(name)) return all[j];
		return all.find((s) => s.show.includes(name));
	}

	// Where a surface stands in a shot. turn is degrees round the camera, x
	// and y its middle from the middle of the picture, w and h its size, back
	// how far behind, zoom how much nearer the whole picture is.
	function pose(c, shot, name, box, area) {
		// What stands with another goes where it goes, and is not seen, when
		// the shot does not show the two of them together.
		const owner = c.owners[name];
		if (owner && (shot.framing === 'set' || !shot.show.includes(name))) {
			const p = pose(c, shot, owner, box, area);
			p.opacity = 0;
			return p;
		}
		const L = c.look, W = area.w, order = c.mains, n = order.length, k = order.indexOf(name);
		const p = { turn: 0, x: 0, y: box.y + box.h / 2 - area.cy, w: box.w, h: box.h, back: 0, blur: 0, dim: 0, zoom: L.fill, opacity: 1 };
		if (shot.framing === 'set') {
			// The whole set, from afar: in a row (c.row has where each stands in
			// it, and how long it is), the ones at its ends turned toward its
			// middle, and as far back as shows them all.
			const off = k - (n - 1) / 2;
			p.zoom = 1;
			p.x = c.row.at[name];
			p.turn = off * L.wideTurn;
			p.back = Math.max(0, L.far * W * (c.row.length / (0.94 * W) - 1));
			return p;
		}
		if (shot.framing === 'close') p.zoom = 1.12;
		if (shot.show.includes(name)) {
			p.x = box.x + box.w / 2 - area.cx;
			return p;
		}
		// Aside: left of what is shown, or right, as it stands in the set, and
		// the further out the more surfaces stand between.
		const shown = shot.asked.map((s) => order.indexOf(s));
		const side = k < Math.min(...shown) ? -1 : k > Math.max(...shown) ? 1 : k < (Math.min(...shown) + Math.max(...shown)) / 2 ? -1 : 1;
		const between = order.filter((s, j) => !shot.asked.includes(s) && (side < 0 ? j > k && j < Math.min(...shown) : j < k && j > Math.max(...shown))).length;
		p.turn = side * (L.turn + between * L.turnMore);
		p.x = side * (L.aside + between * L.asideMore) * W;
		p.back = (L.back + between * L.backMore) * W;
		p.blur = L.blur + between * L.blurMore;
		p.dim = L.dim + between * 0.1;
		return p;
	}

	// wiped is the style of a surface a wipe has partly taken, or an iris
	// partly opened: what is left of it, or what shows of it so far. A wipe
	// is one line across the whole picture (box is where the surface is in
	// it, and area the picture): what goes is on the side the line goes to,
	// what comes on the side it comes from.
	function wiped(q, box, area) {
		if (q.clip) return ';clip-path:' + q.clip;
		const w = q.wipe;
		if (!w) return '';
		const across = w.side !== 'up' && w.side !== 'down', toward = w.side === 'left' || w.side === 'up' ? -1 : 1;
		const size = across ? area.w : area.h, lo = across ? box.x0 : box.y0, len = across ? box.w : box.h;
		// Where the line is: it sets off from the side opposite the way it goes.
		const line = toward < 0 ? size * (1 - w.e) : size * w.e;
		// What goes keeps the part the line has not reached; what comes, the
		// part it has passed.
		const keepBefore = (toward < 0) !== w.comes;
		const cut = clamp((keepBefore ? lo + len - line : line - lo) / len) * 100;
		if (cut < 0.05) return '';
		const at = across ? (keepBefore ? 'right' : 'left') : (keepBefore ? 'bottom' : 'top');
		const inset = { top: cut + '% 0 0 0', right: '0 ' + cut + '% 0 0', bottom: '0 0 ' + cut + '% 0', left: '0 0 0 ' + cut + '%' }[at];
		return ';clip-path:inset(' + inset + ')';
	}

	// --- What moves within a scene: the camera (timeline.camera) and the
	// animations at their moments (timeline.animations). Each move takes what
	// it moves to where it says, and leaves it there: a move that comes
	// before another is over where the other begins. A new scene has the
	// camera back where it plainly stands. Go has worked out every option
	// (motion.go): a move here has its kind, what it is of (surface: the
	// camera's anchor, or what an animation animates), how an animation goes
	// (way: "" in place, "in" or "out"), and angle, near, by, point, side,
	// ease and its time.
	const EASES = EASE_OF;
	// How near a zoom on where the step acts comes.
	const FOLLOW = 1.8;
	// The camera, where it plainly stands: x and y how far it has moved across
	// and down (in the picture's pixels, where nothing is turned), z how far
	// toward the stage (as how near it has come: 1 is where it stands), orbit
	// and orbitUp how far round its anchor it has gone (degrees: round it,
	// and over it) and pivot the anchor, lens how near its lens has it (1 is
	// the plain lens), focus what it has sharp (a surface's name, and how far
	// it has come to it), and blur how blurred it is on its way.
	const plain = () => ({ x: 0, y: 0, z: 1, yaw: 0, pitch: 0, roll: 0, orbit: 0, orbitUp: 0, pivot: { x: 0, y: 0 }, lens: 1, focus: null, sharp: 0, sway: 0, blur: 0 });
	// A shot as a scene: what it shows, in any order.
	const sceneKey = (shot) => shot.asked.slice().sort().join('+');
	// When the scene a segment is in began: where what the picture is of
	// last changed. A card does not end a scene: the picture under it is.
	function sceneStart(tl, index) {
		const all = shots(tl);
		let k = Math.max(0, index);
		while (k > 0 && sceneKey(all[k - 1]) === sceneKey(all[index])) k--;
		return tl.segments[k] ? tl.segments[k].start : 0;
	}
	// The moves of a list up to a moment, each from where the one before left
	// what it moves.
	function fold(list, t, start, each) {
		let p = start;
		list.forEach((m, k) => {
			const next = list[k + 1], until = next ? Math.min(t, next.start) : t;
			p = each(m, p, until);
		});
		return p;
	}
	// Where the camera is at a moment of its scene. geo has where what it
	// can be anchored on is: each surface's middle and size (of), all of them
	// together (content), where the step acts (pointer, at a moment), the
	// picture (area), and how far the camera plainly stands (far, in widths).
	// The camera is one over the whole video: a move goes on across a change
	// of scene, and the camera stays where its moves leave it, scene after
	// scene, until another move.
	// Moves of different kinds combine (a zoom with a wider lens): a move goes
	// on until the next of its own kind begins, which goes on from where it
	// left the camera. A zoom and a move both say where the camera is.
	function poseAt(tl, state, geo) {
		const t = state.t;
		const list = (tl.camera || []).filter((m) => m.start <= t + 1e-6).sort((a, b) => a.start - b.start);
		const kindOf = (m) => CAMERA_PART[m.kind] || 'place';
		let p = plain();
		list.forEach((m, k) => {
			const next = list.slice(k + 1).find((n) => kindOf(n) === kindOf(m));
			p = moveTo(m, p, next ? Math.min(t, next.start) : t, geo);
		});
		return p;
	}
	// What of the camera a move changes, where it is not where it stands.
	const CAMERA_PART = { rotate: 'orbit', fov: 'lens', focus: 'focus' };
	const sign = (side, minus) => (side === minus ? -1 : 1);
	const deg = Math.PI / 180;
	// The pose a move of the camera has it in at a moment, from where it was.
	// A value is where the camera ends: zoom 1x, move everything and rotate
	// 0deg are where it plainly stands.
	function moveTo(m, was, at, geo) {
		const own = cameraMoves[m.kind];
		const over = Math.max(0.05, m.over || 1), k = clamp((at - m.start) / over), e = (EASES[m.ease] || ease)(k);
		const to = { ...was, blur: 0 };
		// Its anchor: a surface's middle, a place in the picture, where the
		// step acts, or the whole stage; fit is as near as fills the picture
		// with it.
		const aim = (moment) => {
			if (m.point) return { x: (m.point[0] - 0.5) * geo.area.w, y: (m.point[1] - 0.5) * geo.area.h, fit: 2 };
			if (m.surface === 'step') { const pt = geo.pointer(moment); return pt ? { ...pt, fit: FOLLOW } : null; }
			if (m.surface === 'everything') return { x: 0, y: 0, fit: 1 };
			const r = m.surface && geo.of(m.surface);
			return r ? { x: r.x, y: r.y, fit: clamp(Math.min(geo.area.w * 0.94 / r.w, geo.area.h * 0.94 / r.h), 1, 3) } : null;
		};
		if (own) {
			// A pack's or a project's own: it says where the camera goes.
			Object.assign(to, own(m, was, { k, e, at, aim, geo }) || {});
		} else switch (m.kind) {
			case 'zoom': {
				// Where the step acts, it keeps on it while the move lasts.
				const a = aim(m.surface === 'step' ? Math.min(at, m.start + over) : m.start + over);
				to.z = m.near || (a ? a.fit : 1.6);
				if (a) { to.x = a.x; to.y = a.y; }
				break;
			}
			case 'move': {
				const a = aim(m.start + over);
				if (a) { to.x = a.x; to.y = a.y; } else if (m.by && m.side) {
					const across = m.side === 'left' || m.side === 'right';
					to.x = across ? sign(m.side, 'left') * m.by * geo.area.w : 0;
					to.y = across ? 0 : sign(m.side, 'up') * m.by * geo.area.h;
				}
				break;
			}
			case 'rotate': {
				// Round its anchor: what it goes round is where it is from the
				// start.
				const a = aim(m.start);
				if (a) to.pivot = { x: a.x, y: a.y };
				const up = m.side === 'up' || m.side === 'down';
				if (up) to.orbitUp = sign(m.side, 'down') * (m.angle || 0);
				else to.orbit = sign(m.side, 'left') * (m.angle || 0);
				break;
			}
			case 'fov': {
				// The lens: as much nearer as the plain field of view is wider.
				const plainFov = 2 * Math.atan(0.5 / geo.far);
				to.lens = Math.tan(plainFov / 2) / Math.tan(clamp((m.angle || 37) * deg, 0.05, 2.8) / 2);
				break;
			}
			case 'focus': to.focus = m.surface && m.surface !== 'everything' ? m.surface : null; to.sharp = to.focus ? 1 : 0; break;
		}
		// From where it was to where it goes. What it has in focus changes
		// at once, and comes sharp over the move.
		const out = { ...to };
		for (const key of ['x', 'y', 'z', 'yaw', 'pitch', 'roll', 'orbit', 'orbitUp', 'lens', 'sway']) out[key] = mix(was[key], to[key], e);
		if (to.focus !== was.focus) out.sharp = to.focus ? e : (1 - e) * was.sharp, out.focus = to.focus || (k < 1 ? was.focus : null);
		out.pivot = to.pivot;
		return out;
	}
	// cameraMove registers a move of the camera of a pack's or a project's
	// own: given the move (its options worked out), where the camera was, and
	// how far the move is (k, e eased, at, aim, geo), it returns where the
	// camera goes (x, y, z, orbit, orbitUp, pivot, lens), and the camera goes
	// there over the move, as its ease says.
	const cameraMoves = {};
	S.cameraMove = (name, fn) => { cameraMoves[name] = fn; };

	// A surface, where its animations in place have it: how far it has gone
	// across, down and toward the camera (parts of the picture), how it is
	// turned (yaw, pitch, roll, degrees) and how much larger it is (scale).
	const rest = () => ({ x: 0, y: 0, z: 0, yaw: 0, pitch: 0, roll: 0, scale: 1 });
	// An animation of a surface: of it by its name, of several with it
	// ("browser + diagram"), or of everything; a card only by its own.
	const animates = (m, name) => m.surface === name || name !== 'card' && (m.surface === 'everything' || (m.surface || '').split(' + ').includes(name));
	// What an animation leaves a surface: posed (turned, moved, larger),
	// where the others leave it gone. Forward goes to its end; reverse is
	// played back.
	const POSE = new Set(['spin', 'flip', 'turn', 'move', 'scale']);
	const isPose = (kind) => POSE.has(kind) || !!(animations[kind] && animations[kind].place);
	const reversed = (m) => m.way === 'reverse';
	// Where a surface is at a moment, from its animations in place up to
	// then, in its scene. home is where it plainly stands, as parts of the
	// picture from its middle.
	function surfaceAt(tl, name, t, from, home) {
		const list = (tl.animations || []).filter((m) => isPose(m.kind) && animates(m, name) && m.start >= from - 1e-6 && m.start <= t + 1e-6).sort((a, b) => a.start - b.start);
		if (!list.length) return null;
		return fold(list, t, rest(), (m, was, until) => placeMove(m, was, until, home));
	}
	// What each of the posing animations moves: reverse, it goes from where
	// forward would leave it back to how it plainly stands.
	const POSED = { turn: (m) => (m.side === 'up' || m.side === 'down' ? ['pitch'] : ['yaw']), move: () => ['x', 'y'], scale: () => ['scale'] };
	function placeMove(m, was, at, home) {
		// Spinning and flipping in reverse go the other way round, and turning
		// turns to the other side.
		if (reversed(m) && (m.kind === 'spin' || m.kind === 'flip')) m = { ...m, way: '', angle: -(m.angle || 360) };
		if (reversed(m) && m.kind === 'turn') m = { ...m, way: '', side: { left: 'right', right: 'left', up: 'down', down: 'up' }[m.side || 'right'] };
		const own = (animations[m.kind] || {}).place;
		const over = Math.max(0.05, m.over || 0.8), k = clamp((at - m.start) / over), e = (EASES[m.ease] || ease)(k);
		const to = { ...was };
		const up = m.side === 'up' || m.side === 'down';
		if (own) {
			Object.assign(to, own(m, was, { k, e, at, home }) || {});
		} else switch (m.kind) {
			case 'spin': if (up) to.pitch = was.pitch + sign(m.side, 'down') * (m.angle || 360); else to.yaw = was.yaw + sign(m.side, 'left') * (m.angle || 360); break;
			case 'flip': if (up) to.pitch = was.pitch + sign(m.side, 'down') * (m.angle || 360); else to.yaw = was.yaw + sign(m.side, 'left') * (m.angle || 360); break;
			case 'turn': if (up) to.pitch = sign(m.side, 'down') * (m.angle || 0); else to.yaw = sign(m.side, 'left') * (m.angle || 0); break;
			case 'move': if (m.point) { to.x = m.point[0] - 0.5 - home.x; to.y = m.point[1] - 0.5 - home.y; } break;
			case 'scale': to.scale = m.near || 1.2; break;
		}
		const out = { ...to };
		let from = was, end = to;
		if (reversed(m)) {
			// Played back: from where it would go, back to how it plainly
			// stands (an own animation: back to where it was).
			const back = { ...was }, plain = rest();
			const keys = POSED[m.kind] ? POSED[m.kind](m) : ['x', 'y', 'z', 'yaw', 'pitch', 'roll', 'scale'];
			for (const key of keys) back[key] = own ? was[key] : plain[key];
			from = to; end = back;
		}
		for (const key of ['x', 'y', 'z', 'yaw', 'pitch', 'roll', 'scale']) out[key] = mix(from[key], end[key], e);
		return out;
	}
	// Whether a surface is there at a moment, by the animations that have it
	// come or go: each brings it in where it is not showing, and takes it
	// away where it is, whichever way it goes. A surface shows from its
	// scene's start, but for one new to the scene whose first animation is
	// at that first moment: that one brings it in. Reverse is the same
	// motion the other way: a slide or a wipe to the other side. A surface
	// that went in the scene before is gone still while that scene goes.
	const FIRST = 0.05;
	const OTHER = { left: 'right', right: 'left', up: 'down', down: 'up' };
	const sideOf = (m) => (reversed(m) ? OTHER[m.side || 'left'] : m.side || '');
	// The animations of a list, each with whether it brings the surface in.
	function comings(list, from, fresh) {
		let showing = true;
		return list.map((m, i) => {
			const comes = (i === 0 && fresh && m.start <= from + FIRST) || !showing;
			showing = comes;
			return { m, comes };
		});
	}
	function presence(tl, name, t, from, going, fresh) {
		let all = (tl.animations || []).filter((m) => !isPose(m.kind) && animates(m, name)).sort((a, b) => a.start - b.start);
		// Every card is the surface card, each with animations of its own: what
		// has the card come and go is the one that is on, or was last, and it
		// is new at its start.
		if (name === 'card') {
			const since = cardSince(tl, t);
			all = all.filter((m) => m.start >= since - 1e-6);
			if (from < since) { from = since; fresh = true; }
		}
		const own = comings(all.filter((m) => m.start >= from - 1e-6), from, fresh).filter((x) => x.m.start <= t + 1e-6);
		if (!own.length) {
			const before = comings(all.filter((m) => m.start < from - 1e-6), -Infinity, false);
			if (!going || !before.length) return null;
			return before[before.length - 1].comes ? null : { gone: true };
		}
		const { m: last, comes } = own[own.length - 1];
		const k = clamp((t - last.start) / Math.max(0.05, last.over || 0.5));
		if (k >= 1) return comes ? null : { gone: true };
		return { how: moves[last.kind] || moves.dissolve, e: (EASES[last.ease] || ease)(k), comes, side: sideOf(last), angle: last.angle, point: last.point };
	}
	// cardSince is when the card that is on at t began, or the last one before
	// it: a card as large as the picture is a segment of its own, and one
	// smaller than it goes on over the segments that show it.
	function cardSince(tl, t) {
		const segs = tl.segments;
		let j = -1;
		for (let i = 0; i < segs.length && segs[i].start <= t + 1e-6; i++) if (segs[i].kind === 'card' || segs[i].card) j = i;
		if (j < 0) return -Infinity;
		while (j > 0 && segs[j].card && segs[j - 1].card && segs[j - 1].card.line === segs[j].card.line) j--;
		return segs[j].start;
	}
	// Where a surface's scene starts for what has it come and go (a card at
	// its start lies over it, and is not of it), and whether the surface is
	// new to it: not in the picture before it.
	function showingFrom(tl, index, name) {
		const all = shots(tl), segs = tl.segments;
		let k = Math.max(0, index);
		while (k > 0 && sceneKey(all[k - 1]) === sceneKey(all[index])) k--;
		while (k < index && segs[k].kind === 'card') k++;
		let j = k - 1;
		while (j >= 0 && segs[j].kind === 'card') j--;
		return { from: segs[k] ? segs[k].start : 0, fresh: j < 0 || !all[j].show.includes(name) };
	}
	// animation registers an animation of a pack's or a project's own, for
	// [animate name ...]: cross(pose, on) is what it does to a surface coming
	// in (on.comes) or going out, as it goes (on.e, from 0 to 1), and with
	// pairs: true it is given, in on.partner, where the surface it turns into
	// stands; place(move, was, how) is where a surface goes in place, as a
	// camera move's is. A card is a surface: it comes, goes and moves in
	// place by the same.
	const animations = {};
	S.animation = (name, def) => {
		def = def || {};
		animations[name] = def;
		if (def.cross || !def.place) moves[name] = def;
	};

	// --- Seeing it: what the camera sees of a surface, as a 4x4 matrix (as
	// CSS's matrix3d has it: by columns). The picture's middle is 0, x goes
	// right, y down and z toward the camera, which plainly stands far in
	// front of the middle.
	const I = () => [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1];
	const mul = (a, b) => {
		const o = new Array(16).fill(0);
		for (let c = 0; c < 4; c++) for (let r = 0; r < 4; r++) for (let i = 0; i < 4; i++) o[c * 4 + r] += a[i * 4 + r] * b[c * 4 + i];
		return o;
	};
	const T = (x, y, z) => [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, x, y, z, 1];
	const Sc = (x, y, z) => [x, 0, 0, 0, 0, y, 0, 0, 0, 0, z, 0, 0, 0, 0, 1];
	const rad = (d) => d * Math.PI / 180;
	// Turned as CSS's rotateX, rotateY and rotateZ turn.
	const RX = (d) => { const c = Math.cos(rad(d)), s = Math.sin(rad(d)); return [1, 0, 0, 0, 0, c, s, 0, 0, -s, c, 0, 0, 0, 0, 1]; };
	const RY = (d) => { const c = Math.cos(rad(d)), s = Math.sin(rad(d)); return [c, 0, -s, 0, 0, 1, 0, 0, s, 0, c, 0, 0, 0, 0, 1]; };
	const RZ = (d) => { const c = Math.cos(rad(d)), s = Math.sin(rad(d)); return [c, s, 0, 0, -s, c, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1]; };
	const apply = (m, p) => [m[0] * p[0] + m[4] * p[1] + m[8] * p[2] + m[12], m[1] * p[0] + m[5] * p[1] + m[9] * p[2] + m[13], m[2] * p[0] + m[6] * p[1] + m[10] * p[2] + m[14]];
	// The camera as a matrix: what it does to the set. far is how far it
	// plainly stands from the middle.
	function view(cam, far, area) {
		// As if held: a slow sway, the same at the same moment.
		const t = cam.t || 0, s = cam.sway || 0;
		const sx = s * area.w * (Math.sin(t * 1.7) * 0.6 + Math.sin(t * 3.1 + 1) * 0.4), sy = s * area.h * (Math.sin(t * 1.3 + 2) * 0.6 + Math.sin(t * 2.7) * 0.4), sr = s * 90 * Math.sin(t * 0.9 + 0.5);
		// Toward the set: as near as z says, what stands at the middle.
		const toward = far * (1 - 1 / Math.max(0.05, cam.z));
		let m = I();
		// Round the scene: the set turns the other way round what it goes round.
		if (cam.orbit || cam.orbitUp) m = mul(T(cam.pivot.x, cam.pivot.y, 0), mul(RX(-(cam.orbitUp || 0)), mul(RY(-cam.orbit), mul(T(-cam.pivot.x, -cam.pivot.y, 0), m))));
		// Where it stands.
		m = mul(T(-(cam.x + sx), -(cam.y + sy), toward), m);
		// Its head, turned about where it is.
		if (cam.yaw || cam.pitch || cam.roll || sr) m = mul(T(0, 0, far), mul(RZ(-(cam.roll + sr)), mul(RX(cam.pitch), mul(RY(cam.yaw), mul(T(0, 0, -far), m)))));
		// The lens: everything nearer the middle of the picture, nothing
		// shifting against anything else.
		if (cam.lens !== 1) m = mul(Sc(cam.lens, cam.lens, 1), m);
		return m;
	}
	// Whether a matrix only moves and scales: what it shows faces the
	// camera square, and is laid out at the size it shows at, sharp.
	const square = (m) => Math.abs(m[1]) + Math.abs(m[2]) + Math.abs(m[4]) + Math.abs(m[6]) + Math.abs(m[8]) + Math.abs(m[9]) < 1e-6 && Math.abs(m[0] - m[5]) < 1e-6;
	// The angles of a turn, as the phone's slab has them: rotateX(tilt)
	// rotateY(turn) rotateZ(roll), from a matrix's turn.
	function angles(m) {
		const n = Math.hypot(m[0], m[1], m[2]) || 1;
		const r = [m[0] / n, m[1] / n, m[2] / n, m[4] / n, m[5] / n, m[6] / n, m[8] / n, m[9] / n, m[10] / n];
		// By rows: M = [[r0 r3 r6], [r1 r4 r7], [r2 r5 r8]].
		const turn = Math.asin(clamp(r[6], -1, 1)) * 180 / Math.PI;
		return { turn, tilt: Math.atan2(-r[7], r[8]) * 180 / Math.PI, roll: Math.atan2(-r[3], r[0]) * 180 / Math.PI };
	}

	// draw puts every surface where the camera sees it, and has its scene
	// draw it.
	function draw(root, state, mounted, surface) {
		const c = state.camera, host = root.querySelector('.surfaces');
		const all = shots(state.timeline);
		for (const name of c.set) surface(name, state);
		// How one thing in the picture comes, goes or changes here, where a cue
		// says: a surface by its name, and what stands with a surface (the
		// window under the diagram) as window.
		const thingOf = (name) => {
			const t = c.things[c.owners[name] ? 'window' : name];
			if (!t) return null;
			const how = moves[t.kind] || moves.fade, over = t.over > 0 ? t.over : 0.5;
			return { how, raw: t.kind === 'cut' ? 1 : clamp(c.since / over), side: t.side || '' };
		};
		// Each surface goes from a room to a room: the one it had in the shot
		// the camera comes from (or, where that did not show it, the one it
		// was last shown in), and the one it has in the shot the camera goes
		// to (or keeps, where that does not show it).
		const lay = {};
		for (const name of c.set) {
			const inTo = c.to.show.includes(name), inFrom = c.from.show.includes(name);
			// How it comes or goes, where a cue says: and how one in both
			// scenes goes to where it stands in the next (merge).
			const th = thingOf(name), own = th && (inTo !== inFrom || th.how.merge) ? th : null;
			const how = own ? own.how : c.how, raw = own ? own.raw : c.raw, side = own ? own.side : c.side;
			const merging = !!how.merge && raw < 1;
			// By a merge, what comes is where it will be, and what goes where it
			// was, all along.
			const a = inFrom ? c.from : merging && inTo ? c.to : homeOf(all, name, Math.max(0, c.index - 1));
			const b = inTo ? c.to : inFrom ? c.from : homeOf(all, name, c.index);
			// What comes sets off a moment after what goes; by a merge, what is
			// in both makes room first.
			let m = c.m;
			if (merging) m = ease(clamp(raw / 0.8));
			else if (raw < 1 && inTo !== inFrom) m = ease(inTo ? clamp((raw - 0.14) / 0.86) : clamp(raw / 0.86));
			// By a crossing, what comes is where it will be from the start,
			// and what goes stays where it was to the end: but for a moment
			// at each end, where it stands aside as before and after.
			const role = how.cross && raw < 1 && inTo !== inFrom ? (inTo ? 'comes' : 'goes') : '';
			if (role) m = inTo ? (raw < EDGE ? 0 : 1) : (raw > 1 - EDGE ? 1 : 0);
			lay[name] = { a, b, m, role, how, raw, side, merging, comes: inTo && !inFrom, goes: inFrom && !inTo };
			rects(host, mounted, a, state);
			rects(host, mounted, b, state);
		}
		const cache = measured.get(host);
		const hb = host.getBoundingClientRect();
		// The room what is shown has, plainly laid out: its middle is where the
		// camera looks.
		const style = getComputedStyle(host);
		const area = { w: hb.width, h: hb.height };
		area.cx = hb.width / 2;
		area.cy = (parseFloat(style.paddingTop) + hb.height - parseFloat(style.paddingBottom)) / 2;
		const far = c.look.far * area.w;
		host.style.perspective = far.toFixed(1) + 'px';
		host.style.perspectiveOrigin = px(area.cx) + ' ' + px(area.cy);
		// The whole set in a row, each surface as wide as what it draws.
		c.row = { at: {}, length: 0 };
		let end = 0;
		for (const name of c.mains) {
			const w = cache[lay[name].b.key][name].filled;
			c.row.at[name] = end + w / 2;
			end += w + area.w * 0.03;
		}
		c.row.length = end - area.w * 0.03;
		for (const name of c.mains) c.row.at[name] -= c.row.length / 2;
		// A move draws back a little on its way, and comes in again.
		const swing = c.raw < 1 && c.how.swing ? Math.sin(Math.PI * c.raw) * c.look.swing * c.how.swing * area.w : 0;
		// Of those that stand with a surface, the ones that have something to
		// show at a moment are there (a scene's there), and where one of them
		// stands alone (a scene's alone), only it. They share the row under the
		// surface, side by side.
		const thereAt = (moment) => {
			const out = {};
			for (const name of c.set) {
				const owner = c.owners[name], scene = mounted[name].scene;
				if (owner && (!scene.there || scene.there(moment))) (out[owner] = out[owner] || []).push(name);
			}
			for (const [owner, names] of Object.entries(out)) {
				const alone = names.filter((name) => mounted[name].scene.alone);
				if (alone.length) out[owner] = alone;
			}
			return out;
		};
		const there = thereAt(state);
		// Where what stands with a surface changes in the scene (a request,
		// then a table), the one goes as the other comes, by the window's
		// transition: what goes is drawn as it was a moment before.
		let before = null, changing = null;
		const seg = state.segment;
		if (c.index > 0 && sceneKey(c.from) === sceneKey(c.to) && seg.kind !== 'card') {
			const t = c.things.window || thingBy(state.timeline), over = t.kind === 'cut' ? 0 : t.over > 0 ? t.over : THING.over;
			if (c.since < over) {
				before = S.stateAt(seg.start - 0.001);
				const was = thereAt(before);
				changing = { how: moves[t.kind] || moves.fade, raw: clamp(c.since / over), side: t.side || '', was, goes: new Set(), comes: new Set() };
				for (const [owner, names] of Object.entries(was)) for (const n of names) if (!(there[owner] || []).includes(n)) changing.goes.add(n);
				for (const [owner, names] of Object.entries(there)) for (const n of names) if (!(was[owner] || []).includes(n)) changing.comes.add(n);
				if (!changing.goes.size && !changing.comes.size) changing = null;
			}
		}
		const placed = (shot, name, list) => {
			const r = cache[shot.key][name], names = (list || there)[c.owners[name]] || [];
			if (!r.row || !names.includes(name)) return r;
			const n = names.length, w = (r.row.w - (n - 1) * r.gap) / n;
			return { ...r, x: r.row.x + names.indexOf(name) * (w + r.gap), w, filled: w };
		};
		// Each surface where it is, as the camera plainly sees it; the camera's
		// own moves are put on that after (styleOf), and what it can look at is
		// measured from it.
		const items = [];
		const sceneFrom = sceneStart(state.timeline, c.index);
		// Where each surface is in the shot the camera comes from, and in the
		// one it goes to.
		const posed = {};
		for (const name of c.set) {
			const going = changing && changing.goes.has(name), list = going ? changing.was : there;
			const ra = placed(lay[name].a, name, list), rb = placed(lay[name].b, name, list);
			posed[name] = { ra, rb, pa: pose(c, c.from, name, ra, area), pb: pose(c, c.to, name, rb, area) };
			// By a merge, what comes stands where it will, and what goes where
			// it was.
			if (lay[name].merging && lay[name].comes) posed[name].pa = posed[name].pb;
			if (lay[name].merging && lay[name].goes) posed[name].pb = posed[name].pa;
		}
		// What turns into what, by a way that pairs: the two a cue names, or
		// the one that goes and the one that comes, where there is one of each.
		const partners = {};
		const pairUp = (goes, comes, named) => {
			let g = named && named[0], k = named && named[1];
			if (!(g && k && goes.includes(g) && comes.includes(k))) {
				if (goes.length !== 1 || comes.length !== 1) return;
				[g, k] = [goes[0], comes[0]];
			}
			partners[g] = posed[k].pb;
			partners[k] = posed[g].pa;
		};
		if (c.how.pairs && c.raw < 1) pairUp(c.set.filter((n) => lay[n].role === 'goes' && lay[n].how === c.how), c.set.filter((n) => lay[n].role === 'comes' && lay[n].how === c.how), c.pair);
		if (changing && changing.how.pairs) pairUp([...changing.goes], [...changing.comes], null);
		for (const name of c.set) {
			const mo = mounted[name], el = mo.el, { a, b, m, role, how, raw, side } = lay[name];
			const going = changing && changing.goes.has(name), coming = changing && changing.comes.has(name);
			if (c.owners[name] && !(there[c.owners[name]] || []).includes(name) && !going) { el.hidden = true; continue; }
			const { ra, rb, pa, pb } = posed[name];
			const q = {};
			for (const key of Object.keys(pb)) q[key] = mix(pa[key], pb[key], m);
			// A transition that places a surface itself puts it where it wants
			// it on the way: a pack's own.
			if (how.place && raw < 1) how.place(q, { raw, m, name, to: c.to.show.includes(name), from: c.from.show.includes(name), side, wide: area.w, high: area.h });
			// A crossing: what stood aside goes from there in a moment, and
			// comes where it will show; what showed goes, and is aside again
			// a moment later.
			// One that turns into another is in the other's place all along.
			if (role && how.pairs && partners[name]) how.cross(q, { e: ease(raw), raw, comes: role === 'comes', name, side, wide: area.w, high: area.h, partner: partners[name] });
			else if (role === 'comes' && raw < EDGE) q.opacity *= 1 - raw / EDGE;
			else if (role === 'goes' && raw > 1 - EDGE) q.opacity *= (raw - (1 - EDGE)) / EDGE;
			else if (role) {
				how.cross(q, { e: ease(clamp((raw - EDGE) / (1 - 2 * EDGE))), comes: role === 'comes', name, side, wide: area.w, high: area.h });
				// What comes is over what goes.
				if (role === 'comes') q.back -= 2;
			}
			// By a merge, what comes fades in once there is room for it, and
			// what goes fades as the rest moves.
			if (lay[name].merging && lay[name].comes) q.opacity *= ease(clamp((raw - 0.35) / 0.65));
			if (lay[name].merging && lay[name].goes) q.opacity *= 1 - ease(clamp(raw / 0.45));
			// The window that changes in the scene: the one goes as the other
			// comes, in the same room.
			if ((going || coming) && changing.how.cross) {
				changing.how.cross(q, { e: ease(changing.raw), comes: coming, name, side: changing.side, wide: rb.w || area.w, high: rb.h || area.h, partner: partners[name] });
				if (coming) q.back -= 2;
			} else if (going) q.opacity = 0;
			const fa = ra.font || rb.font || 1, fb = rb.font || ra.font || 1;
			const near = m < 0.5 ? a : b, larger = mix(fa, fb, m) / (m < 0.5 ? fa : fb);
			// Whether it is there, by what has it come in or go out at its
			// moment: of it by its name, or, what stands with a surface, as
			// window.
			const named = !c.owners[name] || (state.timeline.animations || []).some((m) => m.surface !== 'everything' && animates(m, name)) ? name : 'window';
			const sf = showingFrom(state.timeline, c.index, name);
			const there_ = presence(state.timeline, named, state.t, sf.from, role === 'goes' || !c.to.show.includes(name), sf.fresh);
			// A card smaller than the picture is in the set only while it shows,
			// and while what takes it away goes on: it stands nowhere aside.
			const card = name === 'card' && !c.to.show.includes(name) && !(lay[name].goes && raw < 1) && !(there_ && there_.how);
			if (card || there_ && there_.gone) q.opacity = 0;
			else if (there_ && there_.how.cross) there_.how.cross(q, { e: there_.e, comes: there_.comes, alone: true, name, side: there_.side, angle: there_.angle, point: there_.point, wide: area.w, high: area.h });
			items.push({ name, mo, el, q, near, larger, going, named });
		}
		// styleOf is a surface's style, where the camera is (V, its matrix) and
		// where the surface's own moves have it (own). Its letters go from the
		// size they have in the one room to the size they have in the other,
		// and its room with them: it is laid out as in the nearer of the two,
		// in a room that makes its letters, shown as large as they are by now,
		// fill what it takes of the picture.
		const styleOf = (it, cam, V, own) => {
			const { name, mo, larger } = it;
			const q = it.q, o = own || rest();
			const w = q.w / larger, h = q.h / larger;
			const solid = !!(mo.scene || {}).solid;
			// Where it stands in the set, and how it is turned and sized: its
			// room's place, and its own moves.
			const scale = q.zoom * larger * o.scale;
			let M = mul(T(q.zoom * q.x + o.x * area.w, q.zoom * q.y + o.y * area.h, -q.back - swing + o.z * area.w), mul(RY(-q.turn + o.yaw), mul(RX(o.pitch + (q.pitch || 0)), mul(RZ(o.roll), Sc(scale * (q.sx || 1), scale * (q.sy || 1), scale)))));
			M = mul(V, M);
			const z = M[14], near = far / Math.max(1, far - z);
			// Where its middle shows, and how large it shows.
			const sx = area.cx + M[12] * near, sy = area.cy + M[13] * near;
			const shown = Math.hypot(M[0], M[1], M[2]) * near;
			const front = c.to.show.includes(name) && c.to.framing !== 'set';
			const filters = [];
			let blur = q.blur + (cam.blur || 0);
			// What the camera has in focus is sharp; the rest is soft, the
			// farther from it the softer.
			if (cam.focus && cam.sharp > 0 && it.depthOf && it.name !== cam.focus && !(cam.focus === 'window' && c.owners[it.name])) blur += cam.sharp * Math.min(16, 5 + Math.abs(z - it.depthOf(cam.focus)) / area.w * 40);
			if (blur > 0.05) filters.push('blur(' + (Math.round(blur * 4) / 4).toFixed(2) + 'px)');
			// What stands aside is less there: darker on a dark ground, and
			// paler on a light one, where darker would be a slab in the picture.
			if (q.dim > 0.005) filters.push(document.documentElement.dataset.mode === 'light' ? 'opacity(' + (1 - q.dim * 0.75).toFixed(3) + ')' : 'brightness(' + (1 - q.dim).toFixed(3) + ')');
			// A surface that has moved of itself is in front of those that stand.
			let css = 'position:absolute;flex:none;width:' + px(w) + ';height:' + px(h) + ';z-index:' + (Math.round(5000 + z - q.blur * 10) + (c.owners[name] ? 2 : 0) + (own ? 4 : 0));
			let back = false;
			if (solid) {
				// A solid thing turns itself, by its scene (--turn, --tilt, --roll),
				// as seen from where the camera is: what stands off to a side shows
				// that side.
				const a = angles(M), seen = Math.atan2(sx - area.cx, far - z) * 180 / Math.PI;
				css += ';left:' + px(sx - w / 2) + ';top:' + px(sy - h / 2) + (Math.abs(shown - 1) > 0.0005 ? ';transform:scale(' + shown.toFixed(4) + ')' : '') +
					';--turn:' + (a.turn - seen).toFixed(2) + 'deg' + (Math.abs(a.tilt) > 0.01 ? ';--tilt:' + (3 + a.tilt).toFixed(2) + 'deg' : '') + (Math.abs(a.roll) > 0.01 ? ';--roll:' + a.roll.toFixed(2) + 'deg' : '');
			} else if (square(M)) {
				// Square to the camera: laid out at the size it shows at, so that
				// the browser draws its letters for that size; a surface that is
				// only scaled is a picture of itself, and its letters go soft.
				const k = Math.abs(shown - 1) > 0.0005 ? shown : 1;
				css += ';left:' + px((sx - w * k / 2) / k) + ';top:' + px((sy - h * k / 2) / k) + (k !== 1 ? ';zoom:' + k.toFixed(4) : '');
			} else {
				// Turned: where the camera sees it, by the matrix, from the middle
				// of the picture.
				css += ';left:' + px(area.cx - w / 2) + ';top:' + px(area.cy - h / 2) + ';transform:matrix3d(' + M.map((v) => (Math.abs(v) < 1e-9 ? 0 : +v.toFixed(6))).join(',') + ')';
				// Turned away from the camera, it shows its back.
				const toEye = [-M[12], -M[13], far - z];
				back = M[8] * toEye[0] + M[9] * toEye[1] + M[10] * toEye[2] < 0;
			}
			if (filters.length) css += ';filter:' + filters.join(' ');
			if (q.opacity < 0.999) css += ';opacity:' + Math.max(0, q.opacity).toFixed(3);
			css += wiped(q, { x0: sx - q.w * q.zoom * near / 2, y0: sy - q.h * q.zoom * near / 2, w: q.w * q.zoom * near, h: q.h * q.zoom * near }, area);
			return { css, front, back, depth: z };
		};
		const backs = state.timeline.backs || 'plain';
		const place = (it, cam, V, own) => {
			const st = styleOf(it, cam, V, own);
			it.el.style.cssText = st.css;
			it.el.dataset.stands = st.front ? 'front' : 'aside';
			if (st.back && backs !== 'mirrored') it.el.dataset.back = backs; else delete it.el.dataset.back;
			return st;
		};
		for (const it of items) {
			const { name, el, mo, near } = it;
			el.hidden = false;
			S.slot(el, near.owner[name] || name, near.asked);
			if (c.owners[name]) el.dataset.with = c.owners[name]; else delete el.dataset.with;
			// What stands at its surface's right, where the two are side by side,
			// and the surface that has it there.
			if (c.owners[name] && (cache[near.key][name].row || {}).side) el.dataset.side = cache[near.key][name].row.side; else delete el.dataset.side;
			if (!c.owners[name] && cache[near.key][name].beside) el.dataset.window = 'side'; else delete el.dataset.window;
			place(it, plain(), I(), null);
			// What goes is drawn as it was before it went.
			mo.scene.render(el, it.going ? before : state);
		}
		// Where the camera is, in its scene, and where the surfaces' own moves
		// have them: from where the things it can look at plainly are.
		const tl = state.timeline;
		let cam = plain();
		const moving = (tl.camera || []).length > 0, owned = (tl.animations || []).some((m) => isPose(m.kind) && m.start <= state.t + 1e-6);
		if (moving || owned) {
			const rest_ = {};
			for (const name of c.to.show) {
				const r = cache[c.to.key] && cache[c.to.key][name];
				if (!r) continue;
				const q = pose(c, c.to, name, placed(c.to, name), area), d = drawnIn(mounted[name].el);
				const w = q.w * q.zoom, h = q.h * q.zoom, x0 = q.zoom * q.x - w / 2, y0 = q.zoom * q.y - h / 2;
				rest_[name] = { x: x0 + (d.fx + d.fw / 2) * w, y: y0 + (d.fy + d.fh / 2) * h, w: d.fw * w, h: d.fh * h };
			}
			const firstWith = Object.values(there).flat()[0];
			const content = { x0: Infinity, x1: -Infinity, y0: Infinity, y1: -Infinity };
			for (const r of Object.values(rest_)) {
				content.x0 = Math.min(content.x0, r.x - r.w / 2); content.x1 = Math.max(content.x1, r.x + r.w / 2);
				content.y0 = Math.min(content.y0, r.y - r.h / 2); content.y1 = Math.max(content.y1, r.y + r.h / 2);
			}
			if (!isFinite(content.x0)) Object.assign(content, { x0: -area.w / 2, x1: area.w / 2, y0: -area.h / 2, y1: area.h / 2 });
			// Where a step acts: the pointer or the hand on a screen the scene
			// shows, at a moment, where its page is in the picture now.
			const pages = {};
			for (const name of Object.keys(PAGES)) {
				const mo = mounted[name], r = rest_[name];
				if (!mo || !r) continue;
				const page = mo.el.querySelector(PAGES[name]);
				if (!page) continue;
				const er = mo.el.getBoundingClientRect(), pr = page.getBoundingClientRect();
				if (er.width < 1 || er.height < 1) continue;
				pages[name] = { r, fx: (pr.left - er.left) / er.width, fy: (pr.top - er.top) / er.height, fw: pr.width / er.width, fh: pr.height / er.height };
			}
			const of = (name) => rest_[name === 'window' ? firstWith : name] || null;
			const geo = {
				area, content, of, far: c.look.far,
				pointer: (moment) => {
					const s = moment === state.t ? state : S.stateAt(moment);
					for (const [name, pg] of Object.entries(pages)) {
						const f = S.pointerIn ? S.pointerIn(s, name) : null;
						if (!f) continue;
						return { x: pg.r.x - pg.r.w / 2 + (pg.fx + f.x * pg.fw) * pg.r.w, y: pg.r.y - pg.r.h / 2 + (pg.fy + f.y * pg.fh) * pg.r.h };
					}
					const w = firstWith && rest_[firstWith];
					return w ? { x: w.x, y: w.y } : null;
				},
			};
			if (moving) cam = poseAt(tl, state, geo);
			cam.t = state.t;
			const V = view(cam, far, area);
			// What the camera has in focus is as far as that surface stands.
			const depths = {};
			const depthOf = (name) => {
				const key = name === 'window' ? firstWith : name;
				if (depths[key] === undefined) { const r = rest_[key]; depths[key] = r ? apply(V, [r.x, r.y, 0])[2] : 0; }
				return depths[key];
			};
			for (const it of items) {
				// Where it plainly stands, as parts of the picture from its middle.
				const r = rest_[it.name] || { x: it.q.zoom * it.q.x, y: it.q.zoom * it.q.y };
				// What stands with the diagram moves by its own name, or as window.
				// What its animations left it stays so across a change of scene,
				// until another changes it.
				const own = owned ? surfaceAt(tl, it.named, state.t, 0, { x: r.x / area.w, y: r.y / area.h }) : null;
				it.depthOf = depthOf;
				place(it, cam, V, own);
				// A solid thing draws what is on it as it is turned (the hand on
				// a phone's screen): drawn again, now that it is where it is.
				if ((it.mo.scene || {}).solid) it.mo.scene.render(it.el, it.going ? before : state);
			}
		}
		// Where the camera is, for a tool that turns a place on the screen into
		// a place in the plain picture (the studio's "look here").
		S.camera.now = { z: cam.z * cam.lens, x: cam.x, y: cam.y, left: hb.left, top: hb.top, w: area.w, h: area.h, cx: area.cx, cy: area.cy, vw: innerWidth, vh: innerHeight };
		// How far along the set the camera looks: what is far behind goes by
		// more slowly.
		const along = (shot) => (shot.framing === 'set' ? (c.mains.length - 1) / 2 : shot.asked.reduce((sum, s) => sum + c.mains.indexOf(s), 0) / shot.asked.length);
		const looked = mix(along(c.from), along(c.to), c.m) - (c.mains.length - 1) / 2 + cam.x / area.w * 0.6;
		const wide = mix(c.from.framing === 'set' ? 1 : 0, c.to.framing === 'set' ? 1 : 0, c.m);
		root.style.setProperty('--looked', looked.toFixed(4));
		root.style.setProperty('--wide', wide.toFixed(4));
		root.style.setProperty('--turned', (cam.orbit + cam.yaw).toFixed(3));
		// What is behind the set is in the same space, seen through the same
		// camera: where it turns, the wind turns, and where it comes in, it
		// goes through the wind. Looking along the set (the scenes' places)
		// turns it a little.
		const along_ = mix(along(c.from), along(c.to), c.m) - (c.mains.length - 1) / 2;
		S.behind(root, state, { looked, view: { V: mul(view(cam, far, area), RY(along_ * 2.7)), far, w: area.w, x: hb.left + area.cx, y: hb.top + area.cy } });
		// Nearer than the plain picture, what is shown takes the room of the
		// line that names the step; and where the camera has come in so far
		// that the picture is under what is said, what is said has a ground of
		// its own to be read on.
		const nearer = cam.z * cam.lens;
		root.dataset.framing = nearer > 1.1 ? 'close' : c.m >= 0.5 ? c.to.framing || 'plain' : c.from.framing || 'plain';
		if (nearer > 1.1) root.dataset.zoomed = ''; else delete root.dataset.zoomed;
		// A card over the set: the set goes out of focus as it comes.
		// A card's background is its own (stage.css: what is behind it, out
		// of focus and dimmed, or a ground): it comes and goes with the card.
		host.style.filter = '';
		// A transition that goes over the whole picture (a dip to black).
		let dip = root.querySelector(':scope > .set-dip');
		const dark = c.how.over && c.raw < 1 ? clamp(c.how.over(c.raw)) : 0;
		if (dark > 0.002 && !dip) { dip = document.createElement('div'); dip.className = 'set-dip'; host.after(dip); }
		if (dip) { dip.hidden = dark <= 0.002; dip.style.opacity = dark.toFixed(3); }
	}
	// drawnIn is where what a surface draws is in it, as parts of its width
	// and its height: a window narrower than its room, a phone. It goes in
	// as long as one thing fills what it is in, and then takes what is there.
	function drawnIn(el) {
		const er = el.getBoundingClientRect();
		if (er.width < 1 || er.height < 1) return { fx: 0, fy: 0, fw: 1, fh: 1 };
		const seen = (n) => [...n.children].filter((k) => { const r = k.getBoundingClientRect(); return r.width > 0 && r.height > 0; });
		let node = el;
		for (let d = 0; d < 4; d++) {
			const kids = seen(node);
			if (kids.length !== 1) break;
			const r = kids[0].getBoundingClientRect();
			if (r.width < er.width * 0.97 || r.height < er.height * 0.97) break;
			node = kids[0];
		}
		let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
		for (const k of seen(node)) {
			const r = k.getBoundingClientRect();
			x0 = Math.min(x0, r.left); y0 = Math.min(y0, r.top); x1 = Math.max(x1, r.right); y1 = Math.max(y1, r.bottom);
		}
		if (!isFinite(x0)) return { fx: 0, fy: 0, fw: 1, fh: 1 };
		x0 = Math.max(x0, er.left); y0 = Math.max(y0, er.top); x1 = Math.min(x1, er.right); y1 = Math.min(y1, er.bottom);
		return { fx: (x0 - er.left) / er.width, fy: (y0 - er.top) / er.height, fw: (x1 - x0) / er.width, fh: (y1 - y0) / er.height };
	}
	// The part of each screen its pointer or its hand is drawn over: a folding
	// phone's, its body, whose screen is across its two halves open and on
	// the back of one of them shut.
	const PAGES = { browser: '.win-page', desktop: '.desk', phone: '.phone-screen', tablet: '.phone-screen', foldable: '.phone-large' };

	// card draws the card as a surface: it fills the picture, in front of
	// the camera, whose moves leave it where it is, and it comes in, goes
	// out and moves in place by the animations every surface does.
	function card(root, state) {
		const c = state.camera, el = root.querySelector('.card');
		const k = c.card;
		if (!k) { el.style.cssText = ''; delete el.dataset.lies; delete el.dataset.bg; delete el.dataset.back; return; }
		el.hidden = false;
		el.dataset.lies = k.lies;
		el.dataset.bg = k.bg;
		const area = { w: el.offsetWidth || innerWidth, h: el.offsetHeight || innerHeight }, far = c.look.far * area.w;
		const q = { x: 0, y: 0, zoom: 1, back: 0, turn: 0, pitch: 0, opacity: 1, blur: 0, dim: 0, w: area.w, h: area.h, sx: 1, sy: 1 };
		// Whether it is there, by its animations that have it go away or come
		// in, as any surface's.
		const tl = state.timeline, there_ = presence(tl, 'card', state.t, k.start, false, true);
		if (there_ && there_.gone) q.opacity = 0;
		else if (there_ && there_.how.cross) there_.how.cross(q, { e: there_.e, comes: there_.comes, alone: true, name: 'card', side: there_.side, angle: there_.angle, point: there_.point, wide: area.w, high: area.h });
		// Where its animations that pose it have it, from its start.
		const list = (tl.animations || []).filter((m) => isPose(m.kind) && m.surface === 'card' && m.start >= k.start - 1e-6 && m.start <= state.t + 1e-6).sort((a, b) => a.start - b.start);
		const o = list.length ? fold(list, state.t, rest(), (m, was, until) => placeMove(m, was, until, { x: 0, y: 0 })) : rest();
		const scale = q.zoom * o.scale;
		const M = mul(T(q.zoom * q.x + o.x * area.w, q.zoom * q.y + o.y * area.h, -q.back + o.z * area.w), mul(RY(-q.turn + o.yaw), mul(RX(o.pitch + (q.pitch || 0)), mul(RZ(o.roll), Sc(scale * (q.sx || 1), scale * (q.sy || 1), scale)))));
		const moved = M.some((v, i) => Math.abs(v - I()[i]) > 1e-6);
		let css = moved ? 'transform:perspective(' + far.toFixed(1) + 'px) matrix3d(' + M.map((v) => (Math.abs(v) < 1e-9 ? 0 : +v.toFixed(6))).join(',') + ')' : '';
		if (q.blur > 0.05) css += ';filter:blur(' + (Math.round(q.blur * 4) / 4).toFixed(2) + 'px)';
		if (q.opacity < 0.999) css += ';opacity:' + Math.max(0, q.opacity).toFixed(3);
		css += wiped(q, { x0: 0, y0: 0, w: area.w, h: area.h }, area);
		el.style.cssText = css.replace(/^;/, '');
		// Turned away from the camera, it shows its back, as any surface does.
		const backs = tl.backs || 'plain', toEye = [-M[12], -M[13], far - M[14]];
		if (M[8] * toEye[0] + M[9] * toEye[1] + M[10] * toEye[2] < 0 && backs !== 'mirrored') el.dataset.back = backs; else delete el.dataset.back;
	}

	// What is behind the set is there before the surfaces are (behind.js
	// draws it, once the camera is placed).
	function backdrop(root, state) {
		if (!root.querySelector('.set-behind')) S.behind(root, state, { looked: 0 });
	}

	S.camera = { at, draw, card, backdrop, shots, setOf };
})();
