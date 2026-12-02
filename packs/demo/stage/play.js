// What starts the stage: it gets the demo's take and timeline from where the
// page came from, and says when the first picture is drawn. With ?play in
// the address the stage plays by itself, in its own time, for a look at a
// demo in any browser: space stops and starts it, the arrows go from beat to
// beat. With ?embed it is in a frame of another page, which drives it.
(async () => {
	axxStage.starting = 'asking for what it plays';
	const data = await (await fetch('demo.json', { cache: 'no-store' })).json();
	if (data.live) {
		// A show before an audience plays as its run goes on (present.js).
		await axxStage.load(data);
		axxStage.present(data);
		window.axxReady = true;
		return;
	}
	await axxStage.load(data);
	if (new URLSearchParams(location.search).has('embed')) {
		// In a frame of a tool's page (a pack's tool, Opened.Stage): the page
		// round it says what to show, and is told where the stage is. It
		// sends, to this frame's window, {axxStage: 'seek', t}, 'play',
		// 'pause' or 'reload' (what the stage plays changed: it asks for it
		// again and stays at its moment); the stage sends back, ten times a
		// second, {axxStage: 'at', t, playing, duration, beats, camera}: camera
		// is where the camera is (camera.js, S.camera.now). Only a page
		// of the stage's own server is listened to.
		// loading is while what it plays is asked for again: nothing is drawn
		// meanwhile, and what the page says after a reload waits for it, so
		// that a seek and a play after a change play the change.
		let stage = data, t = 0, around = 0, last = performance.now(), playing = false, told = 0, loading = false, queue = Promise.resolve();
		const tell = () => parent.postMessage({ axxStage: 'at', t, playing, duration: stage.timeline.duration, beats: stage.timeline.beats, camera: axxStage.camera.now || null }, location.origin);
		const tick = (now) => {
			const dt = (now - last) / 1000;
			last = now;
			around += dt;
			if (loading) { requestAnimationFrame(tick); return; }
			if (playing) {
				t = Math.min(stage.timeline.duration, t + dt);
				if (t >= stage.timeline.duration) playing = false;
			}
			axxStage.seek(t, around);
			if (now - told > 100) { told = now; tell(); }
			requestAnimationFrame(tick);
		};
		const handle = async (m) => {
			if (m.axxStage === 'reload') {
				// The whole of it anew: a cue may have changed what shows, and
				// with it where everything stands.
				loading = true;
				try {
					const next = await (await fetch('demo.json', { cache: 'no-store' })).json();
					await axxStage.load(next);
					stage = next;
					t = Math.min(t, stage.timeline.duration);
				} finally {
					loading = false;
					last = performance.now();
				}
			}
			if (m.axxStage === 'seek') t = Math.max(0, Math.min(stage.timeline.duration, +m.t || 0));
			if (m.axxStage === 'play') { if (t >= stage.timeline.duration - 0.01) t = 0; playing = true; }
			if (m.axxStage === 'pause') playing = false;
			// Drawn at once, as it now is.
			axxStage.seek(t, around);
			tell();
		};
		addEventListener('message', (e) => {
			if (e.origin !== location.origin || !e.data) return;
			const m = e.data;
			queue = queue.then(() => handle(m)).catch(() => { loading = false; });
		});
		requestAnimationFrame(tick);
		window.axxReady = true;
		tell();
		return;
	}
	if (new URLSearchParams(location.search).has('play')) {
		let t = 0, around = 0, last = performance.now(), playing = true;
		const beats = data.timeline.beats;
		const tick = (now) => {
			if (playing) t = Math.min(data.timeline.duration, t + (now - last) / 1000);
			around += (now - last) / 1000;
			last = now;
			axxStage.seek(t, around);
			requestAnimationFrame(tick);
		};
		addEventListener('keydown', (e) => {
			if (e.key === ' ') playing = !playing;
			if (e.key === 'ArrowRight' || e.key === 'PageDown') t = beats.find((b) => b > t + 0.01) ?? data.timeline.duration;
			if (e.key === 'ArrowLeft' || e.key === 'PageUp') t = [...beats].reverse().find((b) => b < t - 0.5) ?? 0;
		});
		requestAnimationFrame(tick);
	}
	window.axxReady = true;
})();
