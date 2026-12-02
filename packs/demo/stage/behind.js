// What is behind the set, in a look with a camera: the wind of axx's own
// landing page. Streams of air go by toward a point far behind the picture,
// drawn in characters, a dash or a stroke for the way each one goes, as the
// site draws them behind its titles and its axe (docs/src/lib/axe-scene.ts
// has the wind, axe-ascii.ts how a scene becomes characters: this is the
// same wind, by the same numbers). A gust goes through it when a step
// passes, and the point it goes toward moves as the camera goes along the
// set.
//
// It is drawn from the moment alone (the video's time, where the camera is),
// so a video has the same wind each time it is made. Its characters are the
// theme's text color, faint on its background, as the site has them on its
// dark theme and on its light one. It moves fifteen times a second:
// characters go from cell to cell, not smoothly, and a video has a frame for
// each picture that differs.
(() => {
	const S = window.axxStage;
	const PACE = 15, STREAMS = 52, FIELD = 64;
	// The size of the site's axe, which its wind is measured by.
	const ART = { wide: 175, high: 349 };
	const clamp = (n, lo = 0, hi = 1) => Math.max(lo, Math.min(hi, n));
	const ease = (n) => { const t = clamp(n); return t * t * (3 - 2 * t); };
	const noise = (n) => { const v = Math.sin(n * 127.1 + 311.7) * 43758.5453; return v - Math.floor(v); };

	// A color of the theme as the browser reads it: [r, g, b].
	const probe = document.createElement('i');
	function colour(root, name) {
		probe.style.cssText = 'display:none;color:var(' + name + ')';
		if (probe.parentNode !== root) root.appendChild(probe);
		const m = /rgba?\(([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)/.exec(getComputedStyle(probe).color);
		return m ? [+m[1], +m[2], +m[3]] : [0, 0, 0];
	}

	// The streams, as lines on a canvas: each one's color carries how bright
	// it is (red) and the way it goes (blue against red), for the characters.
	function wind(ink, time, strength, width, height, at) {
		const scale = Math.min(width * 0.62 / ART.wide, height * 0.57 / ART.high);
		const reach = Math.hypot(width, height) * 0.72;
		ink.clearRect(0, 0, width, height);
		ink.lineCap = 'round';
		for (let i = 0; i < STREAMS; i++) {
			const angle = noise(i + 7) * Math.PI * 2;
			// The air goes away from the camera, toward the point far behind.
			const phase = 1 - (noise(i + 31) + time * (0.32 + noise(i + 41) * 0.22)) % 1;
			const radius = scale * 105 + phase * reach;
			const tail = radius + scale * (70 + noise(i + 11) * 150);
			const dx = Math.cos(angle), dy = Math.sin(angle);
			const tone = 100 + Math.floor(noise(i) * 65);
			const way = Math.abs(dy) < Math.abs(dx) * 0.35 ? 0 : Math.abs(dx) < Math.abs(dy) * 0.35 ? 0.9 : dx * dy < 0 ? 0.3 : 0.6;
			ink.globalAlpha = clamp(strength * Math.sin(phase * Math.PI));
			ink.strokeStyle = 'rgb(' + tone + ' 0 ' + Math.round(tone * way) + ')';
			ink.lineWidth = Math.max(2.5, scale * (1.5 + noise(i + 2) * 1.7));
			ink.beginPath();
			ink.moveTo(at[0] + dx * radius, at[1] + dy * radius);
			ink.lineTo(at[0] + dx * tail, at[1] + dy * tail);
			ink.stroke();
		}
		ink.globalAlpha = 1;
	}

	// The streams in the set's space: each goes away from where the camera
	// plainly stands, along the line it is on, so that the camera, wherever
	// it is and however it is turned, sees them as they are there. Seen from
	// where it plainly stands, they go toward the point far behind the
	// picture, as the site's do. view is the camera: its matrix (V, as CSS's
	// matrix3d has it, by columns), how far it plainly stands (far), the
	// picture's width (w) and where its middle is on the canvas (x, y), all
	// in the canvas's pixels.
	const apply = (m, p) => [m[0] * p[0] + m[4] * p[1] + m[8] * p[2] + m[12], m[1] * p[0] + m[5] * p[1] + m[9] * p[2] + m[13], m[2] * p[0] + m[6] * p[1] + m[10] * p[2] + m[14]];
	function field(ink, time, strength, width, height, view) {
		const { V, far, w } = view;
		ink.clearRect(0, 0, width, height);
		ink.lineCap = 'round';
		// Where a point of the set shows, and how far from the camera it is.
		const seen = (p) => {
			const q = apply(V, p), d = far - q[2];
			if (d < far * 0.08) return null;
			const k = far / d;
			return [view.x + q[0] * k, view.y + q[1] * k, d];
		};
		for (let i = 0; i < FIELD; i++) {
			const angle = noise(i + 7) * Math.PI * 2, r = w * (0.2 + noise(i + 3) * 0.95);
			// Each goes on from in front of the camera to far behind the set,
			// and round again.
			const phase = (noise(i + 31) + time * (0.12 + noise(i + 41) * 0.08)) % 1;
			const z = far * (6 - phase * 14), len = far * (0.35 + noise(i + 11) * 0.9);
			const x = Math.cos(angle) * r, y = Math.sin(angle) * r;
			const a = seen([x, y, z + len]), b = seen([x, y, z]);
			if (!a || !b) continue;
			const dx = b[0] - a[0], dy = b[1] - a[1];
			if (Math.hypot(dx, dy) < 0.5) continue;
			// Faint far off, and near the camera, as the site's come and go.
			const d = (a[2] + b[2]) / 2;
			const alpha = strength * clamp((d - far * 0.25) / (far * 0.9)) * clamp((far * 11 - d) / (far * 5));
			if (alpha < 0.01) continue;
			const tone = 100 + Math.floor(noise(i) * 65);
			const way = Math.abs(dy) < Math.abs(dx) * 0.35 ? 0 : Math.abs(dx) < Math.abs(dy) * 0.35 ? 0.9 : dx * dy < 0 ? 0.3 : 0.6;
			ink.globalAlpha = alpha;
			ink.strokeStyle = 'rgb(' + tone + ' 0 ' + Math.round(tone * way) + ')';
			ink.lineWidth = clamp(w * 0.0045 * far / d, 2.5, w * 0.02);
			ink.beginPath();
			ink.moveTo(a[0], a[1]);
			ink.lineTo(b[0], b[1]);
			ink.stroke();
		}
		ink.globalAlpha = 1;
	}

	const made = new WeakMap();
	// behind draws what is behind the set at a moment, with the camera where
	// it is: looked is how far along the set it looks.
	S.behind = (root, state, camera) => {
		let el = root.querySelector('.set-behind');
		if (!el) {
			el = document.createElement('div');
			el.className = 'set-behind';
			el.innerHTML = '<canvas></canvas>';
			root.insertBefore(el, root.firstChild);
		}
		if (!made.has(el)) made.set(el, { scene: document.createElement('canvas'), sampler: document.createElement('canvas'), key: '' });
		const g = made.get(el), canvas = el.querySelector('canvas');
		const width = innerWidth, height = innerHeight, ratio = window.devicePixelRatio || 1;
		// The wind goes by the time around the demo: a video's own, and before
		// an audience the time that goes on while the show waits at a beat.
		const around = state.around === undefined ? state.t : state.around;
		const t = Math.floor(around * PACE) / PACE;
		// A step that passed lately is a gust: the wind's strength as the site
		// has it at rest, and more for a moment. Where the show waits, the
		// moment goes on, and the gust dies down.
		if (g.shown !== state.t) { g.shown = state.t; g.since = around; }
		let since = 99;
		for (const seg of state.timeline.segments) if (seg.kind === 'step' && seg.end <= state.t) since = Math.min(since, state.t - seg.end);
		since += Math.max(0, around - g.since);
		const strength = 0.46 + 0.26 * ease(1 - since / 1.4);
		const bg = colour(root, '--background'), text = colour(root, '--text');
		const light = bg[0] + bg[1] + bg[2] > 384;
		const v = camera.view;
		const key = [t, strength.toFixed(3), camera.looked.toFixed(3), v ? v.V.map((n) => n.toFixed(4)).join(',') + v.x.toFixed(1) + v.y.toFixed(1) : '', width, height, ratio, bg.join(), text.join()].join('|');
		if (g.key === key) return;
		g.key = key;
		if (canvas.width !== Math.round(width * ratio) || canvas.height !== Math.round(height * ratio)) { canvas.width = Math.round(width * ratio); canvas.height = Math.round(height * ratio); }
		// The scene is drawn small and read a cell at a time, as the site does.
		const small = Math.min(1, 1400 / width, 1000 / height);
		const sw = Math.round(width * small), sh = Math.round(height * small);
		if (g.scene.width !== sw || g.scene.height !== sh) { g.scene.width = sw; g.scene.height = sh; }
		const columns = Math.max(64, Math.min(200, Math.floor(width / 7.2)));
		const rows = Math.max(30, Math.round(height / (width / columns * 1.5)));
		if (g.sampler.width !== columns || g.sampler.height !== rows) { g.sampler.width = columns; g.sampler.height = rows; }
		// The point the air goes toward: behind the middle of the picture, and
		// off to a side as the camera looks along the set.
		// Both are drawn by the processor, never by a graphics card: the same
		// moment is then the same picture to the last value, on every machine.
		// With the camera, the wind is in the set's space; without (before it
		// is placed), as the site draws it.
		if (v) field(g.scene.getContext('2d', { willReadFrequently: true }), t, strength, sw, sh, { V: v.V.map((n, k) => (k >= 12 && k < 15 ? n * small : n)), far: v.far * small, w: v.w * small, x: v.x * small, y: v.y * small });
		else wind(g.scene.getContext('2d', { willReadFrequently: true }), t, strength, sw, sh, [sw * (0.5 - camera.looked * 0.07), sh * 0.47]);
		const sample = g.sampler.getContext('2d', { willReadFrequently: true });
		sample.clearRect(0, 0, columns, rows);
		sample.drawImage(g.scene, 0, 0, columns, rows);
		const px = sample.getImageData(0, 0, columns, rows).data;
		const ink = canvas.getContext('2d', { willReadFrequently: true });
		ink.setTransform(ratio, 0, 0, ratio, 0, 0);
		ink.clearRect(0, 0, width, height);
		const cw = width / columns, ch = height / rows;
		ink.font = (ch * 0.92).toFixed(2) + 'px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace';
		ink.textAlign = 'center';
		ink.textBaseline = 'middle';
		for (let y = 0; y < rows; y++) {
			for (let x = 0; x < columns; x++) {
				const i = (y * columns + x) * 4, value = px[i] * px[i + 3] / 255;
				if (value < 9) continue;
				// Faint on a dark theme, graphite on a light one: as far from the
				// background toward the text as the site's own characters are.
				const far = Math.min(1, light ? 0.5 + value * 0.0027 : 0.07 + value * 0.00175);
				ink.fillStyle = 'rgb(' + bg.map((c, k) => Math.round(c + (text[k] - c) * far)).join(',') + ')';
				const way = (px[i + 2] - px[i + 1]) / Math.max(1, px[i] - px[i + 1]);
				ink.fillText(way < 0.15 ? '-' : way < 0.45 ? '/' : way < 0.75 ? '\\' : '|', (x + 0.5) * cw, (y + 0.5) * ch);
			}
		}
		S.touch();
	};
})();
