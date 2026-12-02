// What was recorded over a demo's lines in the studio, drawn over the
// picture: the person's face in a corner, and what they drew or pointed at.
//
// It is a module of the stage as any pack's is. What it draws comes with
// what the stage plays (data.modules.studio: each line, from when to when it
// shows, with its face's pictures and its strokes, on a clock that starts
// where the line does), and it draws any moment from that: a stroke up to
// where the pen was by then, the face's picture of then.
(() => {
	const clamp = (x) => Math.max(0, Math.min(1, x));
	const pictures = new Map();
	let lines = [];

	// Nothing of a line is drawn before its pictures are there: a video's
	// frame is taken as soon as a moment is drawn.
	axxStage.scene('studio-over', {
		async prepare(d) {
			lines = ((d.modules || {}).studio || {}).lines || [];
			const files = lines.flatMap((l) => (l.face || []).map((f) => f.file)).filter((f) => !pictures.has(f));
			await Promise.all(files.map((file) => new Promise((done) => {
				const img = new Image();
				img.onload = img.onerror = () => { pictures.set(file, img); done(); };
				img.src = 'kept/studio/' + file;
			})));
		},
	});

	// The layer, made again where the stage was: the stage's own parts are
	// made anew whenever what it plays is.
	function layer(root) {
		let el = root.querySelector(':scope > .studio-over');
		if (!el) {
			el = document.createElement('div');
			el.className = 'studio-over';
			el.innerHTML = '<svg></svg><div class="so-face" hidden><canvas width="480" height="480"></canvas></div>';
			root.appendChild(el);
		}
		return el;
	}

	// A stroke's points as a path, in the page's own pixels.
	const path = (points) => points.map((p, i) => (i ? 'L' : 'M') + (p[1] * innerWidth).toFixed(1) + ' ' + (p[2] * innerHeight).toFixed(1)).join('');

	axxStage.on('frame', (state) => {
		const root = document.getElementById('stage');
		if (!lines.length && !root.querySelector(':scope > .studio-over')) return;
		const el = layer(root), svg = el.querySelector('svg'), face = el.querySelector('.so-face');
		const line = lines.find((l) => state.t >= l.start && state.t < l.end), at = line ? state.t - line.start : 0;
		const unit = Math.min(innerWidth, innerHeight) / 100;

		// What was drawn stays until the line goes, and goes with it; what was
		// pointed at shows while the pointer was there.
		let ink = '';
		for (const s of (line && line.pen) || []) {
			const drawn = s.points.filter((p) => p[0] <= at);
			if (!drawn.length) continue;
			if (s.tool === 'pen') {
				const going = clamp((line.end - state.t) / 0.3);
				ink += '<path class="so-ink" d="' + path(drawn.length > 1 ? drawn : [drawn[0], drawn[0]]) + '" stroke-width="' + (0.55 * unit).toFixed(2) + '" opacity="' + going.toFixed(3) + '"/>';
				continue;
			}
			const last = s.points[s.points.length - 1][0], shows = clamp(1 - (at - last) / 0.4);
			if (shows <= 0) continue;
			const tip = drawn[drawn.length - 1], trail = drawn.filter((p) => p[0] >= at - 0.35);
			if (trail.length > 1) ink += '<path class="so-trail" d="' + path(trail) + '" stroke-width="' + (0.5 * unit).toFixed(2) + '" opacity="' + (0.45 * shows).toFixed(3) + '"/>';
			ink += '<circle class="so-dot" cx="' + (tip[1] * innerWidth).toFixed(1) + '" cy="' + (tip[2] * innerHeight).toFixed(1) + '" r="' + (0.9 * unit).toFixed(2) + '" opacity="' + shows.toFixed(3) + '"/>';
		}
		if (svg.dataset.ink !== ink) { svg.dataset.ink = ink; svg.innerHTML = ink; }

		// The face: the picture of this moment, in a corner, coming and going
		// with what was recorded.
		const frames = (line && line.face) || [];
		const until = frames.length ? frames[frames.length - 1].at + 0.2 : 0;
		const shows = frames.length ? Math.min(clamp(at / 0.25), clamp((until - at) / 0.25), clamp((line.end - state.t) / 0.25)) : 0;
		face.hidden = shows <= 0;
		if (face.hidden) { face.dataset.file = ''; return; }
		face.style.opacity = shows.toFixed(3);
		face.style.transform = 'scale(' + (0.9 + 0.1 * shows).toFixed(3) + ')';
		let now = frames[0];
		for (const f of frames) if (f.at <= at) now = f;
		if (face.dataset.file !== now.file) {
			face.dataset.file = now.file;
			const img = pictures.get(now.file), canvas = face.querySelector('canvas');
			if (img && img.naturalWidth) {
				// The middle of the picture, as wide as it is high.
				const side = Math.min(img.naturalWidth, img.naturalHeight);
				canvas.getContext('2d').drawImage(img, (img.naturalWidth - side) / 2, (img.naturalHeight - side) / 2, side, side, 0, 0, canvas.width, canvas.height);
			}
			axxStage.touch();
		}
	});
})();
