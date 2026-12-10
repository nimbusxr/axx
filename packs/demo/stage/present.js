// A show before an audience. The stage plays the take as far as the run has
// come; where the audience is in it (the cursor, a beat) is the show's, kept
// by axx, so that the presenter's page and this one agree. The keys of a
// clicker work: right, page down, space and enter go on; left and page up go
// back. On a step that failed: r tries it once more, t plays on from the last
// take, 0 starts again from the top.
//
// The presenter looks into the picture: a window scrolls where it stands,
// and a click on a surface pulls it forward, as large as the picture, with
// everything it has (f does so for what the step is about, and up and down
// scroll it there); a click beside it or Esc puts it back, and so does
// going on. The presenter's page and the audience's show the same.
(() => {
	axxStage.present = (first) => {
		let data = first, cursor = -1, row = -1, t = 0, around = 0, last = performance.now();
		const say = (word) => fetch('control/' + word, { method: 'POST' });
		// The presenter's page has the show in a frame of its own (?mirror),
		// to draw on: it follows the show, and opens nothing.
		const mirror = new URLSearchParams(location.search).has('mirror');
		// --- A recording of the show (the presenter's page starts it): this
		// page says where the show is, many times a second, and what is drawn
		// on it or pointed at, which the audience sees as it is drawn, here
		// or on the presenter's page.
		let rec = null, samples = [], sent = 0, stroke = null, strokes = [], remote = null, heard = 0, recordedAny = false, strokeSent = 0;
		const channel = 'BroadcastChannel' in window ? new BroadcastChannel('axx-show-pen') : null;
		const pen = document.createElement('div');
		pen.className = 'pen-layer';
		pen.hidden = true;
		pen.innerHTML = '<svg></svg>';
		document.body.appendChild(pen);
		const svg = pen.querySelector('svg');
		const tool = () => (rec && rec.tracks.includes('pen') ? 'pen' : rec && rec.tracks.includes('point') ? 'point' : '');
		const drawPen = () => {
			const box = pen.getBoundingClientRect(), unit = Math.min(box.width, box.height) / 100;
			const d = (points) => points.map((q, i) => (i ? 'L' : 'M') + (q[1] * box.width).toFixed(1) + ' ' + (q[2] * box.height).toFixed(1)).join('');
			const all = strokes.concat(stroke ? [stroke] : [], remote ? [remote] : []);
			svg.innerHTML = all.filter((k) => k.tool === 'pen').map((k) => '<path class="ink" d="' + d(k.points.length > 1 ? k.points : [k.points[0], k.points[0]]) + '" stroke-width="' + (0.55 * unit).toFixed(2) + '"/>').join('') +
				all.filter((k) => k.tool === 'point' && k.live).map((k) => { const q = k.points[k.points.length - 1]; return '<circle class="halo" cx="' + (q[1] * box.width).toFixed(1) + '" cy="' + (q[2] * box.height).toFixed(1) + '" r="' + (2.2 * unit).toFixed(2) + '"/><circle class="dot" cx="' + (q[1] * box.width).toFixed(1) + '" cy="' + (q[2] * box.height).toFixed(1) + '" r="' + (0.9 * unit).toFixed(2) + '"/>'; }).join('');
		};
		const where = (e) => { const box = pen.getBoundingClientRect(); return [Date.now(), Math.max(0, Math.min(1, (e.clientX - box.left) / box.width)), Math.max(0, Math.min(1, (e.clientY - box.top) / box.height))]; };
		// A stroke goes to axx as it is drawn, a few times a second, by its
		// id: the video is made as the show records, a moment behind it.
		const strokeId = () => (crypto.randomUUID ? crypto.randomUUID() : String(Math.random()).slice(2) + Date.now());
		const sendStroke = (k) => {
			if (!rec) return;
			strokeSent = Date.now();
			fetch('record/strokes?stamp=' + rec.stamp, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify([{ id: k.id, tool: k.tool, points: k.points }]) });
		};
		// What is under the pen's layer at a place of the page.
		const under = (x, y) => document.elementsFromPoint(x, y).find((n) => !pen.contains(n) && !face.contains(n)) || null;
		let down = null;
		pen.addEventListener('pointerdown', (e) => {
			if (!tool()) return;
			pen.setPointerCapture(e.pointerId);
			down = { x: e.clientX, y: e.clientY, at: performance.now() };
			stroke = { id: strokeId(), tool: tool(), points: [where(e)], live: true };
			drawPen();
			if (channel) channel.postMessage({ stroke });
			sendStroke(stroke);
		});
		pen.addEventListener('pointermove', (e) => {
			if (!stroke) return;
			stroke.points.push(where(e));
			drawPen();
			if (channel) channel.postMessage({ stroke });
			if (Date.now() - strokeSent > 300) sendStroke(stroke);
		});
		const lift = () => {
			if (!stroke) return;
			const done = { id: stroke.id, tool: stroke.tool, points: stroke.points };
			if (done.tool === 'pen') strokes.push(done);
			stroke = null;
			drawPen();
			if (channel) channel.postMessage({ done });
			sendStroke(done);
		};
		pen.addEventListener('pointerup', (e) => {
			// The pointer only points: a click with it is a click on what it
			// points at. The pen draws, and a click with it is a dot.
			const click = stroke && stroke.tool === 'point' && down && Math.hypot(e.clientX - down.x, e.clientY - down.y) < 6 && performance.now() - down.at < 400;
			lift();
			if (click) clicked(under(e.clientX, e.clientY));
		});
		pen.addEventListener('pointercancel', lift);
		// The wheel goes through the pen's layer to what scrolls under it.
		pen.addEventListener('wheel', (e) => {
			let node = under(e.clientX, e.clientY);
			node = node && node.closest('[data-scroll]');
			if (node) axxStage.scrollBy(node, e.deltaX, e.deltaY);
		}, { passive: true });
		if (channel) channel.onmessage = (e) => {
			if (e.data.sending) { heard = Date.now(); return; }
			if (e.data.facing) return;
			if (e.data.pulled !== undefined) { if (e.data.pulled) pull(e.data.pulled, true); else putBack(true); return; }
			if (e.data.scrolled) { scrolledTo(e.data.scrolled); return; }
			if (e.data.face) {
				if (face.hidden || face.dataset.from === 'camera') return;
				const url = URL.createObjectURL(e.data.face);
				faceImg.src = url;
				if (faceUrl) URL.revokeObjectURL(faceUrl);
				faceUrl = url;
				face.dataset.from = 'sent';
				return;
			}
			if (e.data.stroke) remote = e.data.stroke;
			if (e.data.done) { remote = null; if (e.data.done.tool === 'pen') strokes.push(e.data.done); }
			drawPen();
		};
		// --- Looking into the picture. A surface that is pulled forward
		// (pulled: its name, since when, and whether it is on its way back)
		// comes and goes in a quarter of a second of the page's own time: it
		// is no part of the demo's. The show's other page is told, and does
		// the same.
		const PULL = 260;
		let pulled = null;
		const pull = (name, told) => {
			if (pulled && !pulled.back && pulled.name === name) return;
			pulled = { name, since: performance.now(), back: false };
			if (!told && channel) channel.postMessage({ pulled: name });
		};
		const putBack = (told) => {
			if (!pulled || pulled.back) return;
			// From as far as it has come.
			const m = Math.min(1, (performance.now() - pulled.since) / PULL);
			pulled = { name: pulled.name, since: performance.now() - (1 - m) * PULL, back: true };
			if (!told && channel) channel.postMessage({ pulled: '' });
		};
		const pulledAt = (now) => {
			if (!pulled) return null;
			let m = Math.max(0, Math.min(1, (now - pulled.since) / PULL));
			if (pulled.back) m = 1 - m;
			if (pulled.back && m <= 0) { pulled = null; return null; }
			return { name: pulled.name, m };
		};
		const nameOf = (surface) => ([...surface.classList].find((c) => c.startsWith('surface-')) || '').slice(8);
		// A click: on a surface, where it shows something, it pulls it
		// forward; beside the one that is forward, it puts it back.
		const clicked = (target) => {
			if (!target || !(target instanceof Element)) return;
			if (target.closest('.forward')) {
				if (target.closest('.forward-scrim, .forward-back')) putBack();
				return;
			}
			const surface = target.closest('.surfaces > .surface');
			// Not on the room round what it shows, and not while a text of it is selected.
			if (!surface || target === surface || String(getSelection())) return;
			const name = nameOf(surface);
			if (name && name !== 'card') pull(name);
		};
		document.getElementById('stage').addEventListener('click', (e) => clicked(e.target));
		document.body.dataset.show = 'live';
		// What the step is about, for the key that pulls it forward: the
		// window that stands with the surface in front, or that surface.
		const about = () => {
			const shown = [...document.querySelectorAll('#stage .surfaces > .surface:not([hidden])')].filter((s) => !s.classList.contains('surface-card') && getComputedStyle(s).opacity !== '0');
			const front = shown.filter((s) => s.dataset.stands !== 'aside');
			const pick = front.find((s) => s.dataset.with) || front[0] || shown[0];
			return pick ? nameOf(pick) : '';
		};
		// Where a part of a window is scrolled to goes to the show's other
		// page as parts of what there is to scroll, as the two are not of
		// one size: by its surface, whether that is the one pulled forward,
		// and which of its parts that scroll it is.
		const partsOf = (name, forward) => {
			const surface = document.querySelector(forward ? '#stage > .forward > .surface-' + CSS.escape(name) : '#stage .surfaces > .surface-' + CSS.escape(name));
			return surface ? [...surface.querySelectorAll('[data-scroll]')] : [];
		};
		const scrolledTo = (to) => {
			const part = partsOf(to.name, to.forward)[to.part];
			if (!part) return;
			axxStage.scrollTo(part, to.x * (part.scrollWidth - part.clientWidth), to.y * (part.scrollHeight - part.clientHeight));
		};
		// Only the presenter's own scrolling: where a scene puts a part by
		// itself, it does so on every page.
		axxStage.on('scroll', ({ part }) => {
			const surface = part.closest('.surface');
			if (!channel || !surface) return;
			const forward = surface.dataset.forward !== undefined, of = (at, all) => (all > 0 ? at / all : 0);
			channel.postMessage({ scrolled: { name: nameOf(surface), forward, part: [...surface.querySelectorAll('[data-scroll]')].indexOf(part), x: of(part.scrollLeft, part.scrollWidth - part.clientWidth), y: of(part.scrollTop, part.scrollHeight - part.clientHeight) } });
		});
		// The presenter's face, while the presenter's page has it chosen or it
		// is recorded: in a circle at the bottom right, where the video has
		// it. From the camera, which this page asks for as the presenter's
		// page did; where it cannot have it, the pictures the presenter's page
		// records, as it sends them, and nothing while nothing records.
		const face = document.createElement('div');
		face.className = 'face-live';
		face.hidden = true;
		face.innerHTML = '<video muted playsinline></video><img alt="">';
		document.body.appendChild(face);
		const faceVideo = face.querySelector('video'), faceImg = face.querySelector('img');
		let faceStream = null, faceUrl = '';
		const faceOn = async (on) => {
			if (on === !face.hidden) return;
			face.hidden = !on;
			if (!on) {
				if (faceStream) faceStream.getTracks().forEach((k) => k.stop());
				faceStream = null;
				faceVideo.srcObject = null;
				delete face.dataset.from;
				return;
			}
			try {
				const stream = await navigator.mediaDevices.getUserMedia({ video: { width: 640, height: 480, facingMode: 'user' } });
				if (face.hidden) { stream.getTracks().forEach((k) => k.stop()); return; }
				faceStream = stream;
				faceVideo.srcObject = stream;
				await faceVideo.play().catch(() => {});
				face.dataset.from = 'camera';
			} catch (e) {
				face.dataset.from = 'sent';
			}
		};
		let faceShown = false;
		// The face's pictures, for the video: taken here while this page is
		// seen and has the camera, twelve a second. A page out of sight is
		// slowed down by the browser, and the presenter's is often behind
		// this one: it takes them only while it does not hear that this
		// page does.
		const shoot = document.createElement('canvas');
		shoot.width = shoot.height = 480;
		let faceTimer = 0, faceFrames = [], faceSent = 0;
		const sendFace = (stamp) => {
			if (!faceFrames.length) return;
			const form = new FormData();
			form.append('times', JSON.stringify(faceFrames.map((f) => f.at)));
			faceFrames.forEach((f) => form.append('frame', f.blob, 'face.jpg'));
			faceFrames = [];
			fetch('record/face?stamp=' + stamp, { method: 'POST', body: form });
		};
		const takeFace = () => {
			if (!rec || document.visibilityState !== 'visible' || face.dataset.from !== 'camera' || !faceVideo.videoWidth) return;
			const side = Math.min(faceVideo.videoWidth, faceVideo.videoHeight), when = Date.now(), stamp = rec.stamp;
			shoot.getContext('2d').drawImage(faceVideo, (faceVideo.videoWidth - side) / 2, (faceVideo.videoHeight - side) / 2, side, side, 0, 0, 480, 480);
			shoot.toBlob((blob) => { if (blob && rec && rec.stamp === stamp) faceFrames.push({ at: when, blob }); }, 'image/jpeg', 0.82);
			if (when - faceSent > 500) {
				faceSent = when;
				sendFace(stamp);
				if (channel) channel.postMessage({ facing: true });
			}
		};
		// What was said of the show's place goes to axx once a second.
		const send = (stamp) => {
			if (!samples.length) return;
			const body = JSON.stringify(samples);
			samples = [];
			fetch('record/show?stamp=' + stamp, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
		};
		const recording = (next) => {
			if (next && (!rec || rec.stamp !== next.stamp)) { strokes = []; samples = []; faceFrames = []; sent = performance.now(); recordedAny = true; }
			if (!next && rec) { send(rec.stamp); sendFace(rec.stamp); strokes = []; stroke = remote = null; }
			rec = next;
			faceOn(faceShown || (!!rec && rec.tracks.includes('face')));
			const shooting = !mirror && !!rec && rec.tracks.includes('face');
			if (shooting && !faceTimer) faceTimer = setInterval(takeFace, 1000 / 12);
			if (!shooting && faceTimer) { clearInterval(faceTimer); faceTimer = 0; }
			pen.hidden = !tool();
			pen.dataset.tool = tool();
			drawPen();
		};
		// A line at the top of the picture while the audience waits for the
		// run: what the demo sets up, a step that takes its time, a run that
		// starts again. It shows when the stage has nothing left to play.
		const loading = document.createElement('div');
		loading.className = 'loading';
		loading.hidden = true;
		document.body.appendChild(loading);
		// The presenter's page, in a small window of its own. A browser lets a
		// page open a window only when the person asked for it, so where it
		// refuses, the page says which key does: p.
		const hint = document.createElement('div');
		hint.className = 'presenter-hint';
		hint.textContent = 'Press P for the presenter\u2019s page';
		hint.hidden = true;
		document.body.appendChild(hint);
		let presenter = null;
		const openPresenter = () => {
			if (presenter && !presenter.closed) { presenter.focus(); return true; }
			try { presenter = window.open('presenter', 'axx-presenter', 'popup=yes,width=520,height=760'); } catch (e) { presenter = null; }
			return !!presenter;
		};
		let asked = mirror || openPresenter();
		let ended = false;
		const apply = async (d) => {
			await axxStage.update(d);
			data = d;
			faceShown = !!d.live.face;
			recording(d.live.recording || null);
			// Another beat, or the same one of another row: what was drawn
			// on the one before goes.
			if (d.live.cursor !== cursor || d.live.row !== row) {
				// And what was pulled forward goes back: every page of the
				// show hears of the beat by itself.
				putBack(true);
				cursor = d.live.cursor;
				row = d.live.row;
				strokes = [];
				drawPen();
				const beats = d.timeline.beats;
				t = beats.length ? beats[Math.min(cursor, beats.length - 1)] : 0;
			}
			// What plays again is marked, as what plays from a take is.
			const again = d.live.mode === 'live' && cursor < d.live.entered - 1;
			axxStage.mark(d.mark || (again ? 'again' : ''));
		};
		const tick = (now) => {
			const dt = (now - last) / 1000;
			last = now;
			const tl = data.timeline, beats = tl.beats;
			// The beat plays to where the next begins, or as far as the run has come.
			const until = cursor + 1 < beats.length ? beats[cursor + 1] - 0.001 : tl.duration;
			t = Math.min(until, t + dt);
			// The show waits at a beat's end; what is around it goes on.
			around += dt;
			axxStage.view(pulledAt(now));
			axxStage.seek(t, around);
			// Where the show is, while it is recorded: from the audience's page
			// while it is seen (one that is hidden draws nothing), and else from
			// the presenter's picture of it; one at a time, so that the two
			// clocks of the show are not mixed.
			const seen = document.visibilityState === 'visible';
			if (rec && seen && (!mirror || (Date.now() - heard > 1500 && Date.now() - rec.since > 1500))) {
				samples.push([Date.now(), +t.toFixed(4), +around.toFixed(4), row, cursor]);
				if (now - sent > 1000) {
					sent = now;
					send(rec.stamp);
					if (!mirror && channel) channel.postMessage({ sending: true });
				}
			}
			// The run works and the stage has played what there is of it.
			const live = data.live;
			const working = live.mode === 'restarting' || live.mode === 'live' && (!live.waiting || !!live.failure);
			loading.hidden = ended || !(working && t >= tl.duration - 0.01);
			// Until the show begins, how to get the presenter's page.
			hint.hidden = ended || asked || mirror || !(live.row === 0 && live.cursor === 0 && (live.mode === 'recorded' || live.mode === 'live' && live.entered <= 1));
			requestAnimationFrame(tick);
		};
		addEventListener('keydown', (e) => {
			if (['ArrowRight', 'PageDown', ' ', 'Enter'].includes(e.key)) { e.preventDefault(); say('forward'); }
			if (['ArrowLeft', 'PageUp'].includes(e.key)) { e.preventDefault(); say('back'); }
			if ((e.key === 'p' || e.key === 'P') && !mirror) asked = openPresenter() || asked;
			// What the step is about comes forward, and goes back.
			if (e.key === 'f' || e.key === 'F') { if (pulled && !pulled.back) putBack(); else { const name = about(); if (name) pull(name); } }
			// Esc puts back what is forward, and with nothing forward ends the show.
			if (e.key === 'Escape' && pulled && !pulled.back) { putBack(); return; }
			// Up and down scroll what is forward: the part of it the pointer
			// is over, or its first that has more than it shows.
			if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && pulled && !pulled.back) {
				e.preventDefault();
				const parts = partsOf(pulled.name, true);
				const part = parts.find((p) => p.matches(':hover')) || parts.find((p) => p.scrollHeight > p.clientHeight + 1);
				if (part) axxStage.scrollBy(part, 0, (e.key === 'ArrowDown' ? 1 : -1) * Math.max(40, part.clientHeight * 0.3));
			}
			// As a slide show ends: the show is over, for every page of it.
			if (e.key === 'q' || e.key === 'Q' || e.key === 'Escape') say('quit');
			if (e.key === 'r') say('retry');
			if (e.key === 't') say('take');
			if (e.key === '0') say('top');
		});
		// When the show is over (the presenter ended it, or Ctrl+C in the
		// terminal), its pages close: the presenter's window, and this one
		// where the browser lets a page close itself. Where it does not, the
		// page says that the show is over. A show that recorded leaves the
		// presenter's window open: it shows the video being made, and closes
		// itself after.
		const over = () => {
			if (ended) return;
			ended = true;
			events.close();
			// What it had of a recording goes to axx before the page goes.
			recording(null);
			if (presenter && !presenter.closed && !recordedAny) presenter.close();
			loading.hidden = hint.hidden = true;
			window.close();
			setTimeout(() => {
				const card = document.createElement('div');
				card.className = 'over';
				card.textContent = 'The show is over. You can close this page.';
				document.body.appendChild(card);
			}, 400);
		};
		const events = new EventSource('events');
		events.onmessage = async () => { if (!ended) apply(await axxStage.what()); };
		events.addEventListener('over', over);
		// A show that went without a word (its process was stopped) is over too:
		// one whose server does not answer, asked again for a second or so. A
		// connection the network dropped (the machine's networks changed) is
		// not, and the browser connects again by itself.
		events.onerror = () => axxStage.what().catch(over);
		apply(first).then(() => requestAnimationFrame(tick));
	};
})();
