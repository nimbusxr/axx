// What a step sent, and what came back: each in a window of its own, "sent"
// and "seen", which a cue shows like any surface ([show terminal + seen]).
// The two together, as they come under the diagram by themselves, are the
// API call's window (modules/api).
//
// A window comes as its message does: up into its place, as the exchange
// that plays gets that far (state.now.sentIn, seenIn).
(() => {
	const { pretty } = axxStage;
	const said = (which) => ({
		// With another surface, it is there when what plays has such a message.
		there: (state) => !!(state.now.exchange && state.now.exchange[which]),
		mount(el) {
			el.innerHTML = '<div class="said pane said-' + which + '"><div class="said-bar pane-bar"><i></i><i></i><i></i><span class="pane-tab"></span></div><div class="said-body"><div class="title"></div><pre></pre></div></div>';
		},
		render(el, state) {
			const now = state.now, x = now.exchange, win = el.querySelector('.said');
			const m = which === 'sent' ? now.sent : now.seen;
			win.hidden = !m;
			if (!m) return;
			// Who it went to, or came from: a call a mock got came from the system.
			const from = x.from ? (x.from === 'system' ? 'the system' : x.from) + ' ' : '';
			el.querySelector('.said-bar span').textContent = which === 'sent' ? from + '→ ' + x.peer : '← ' + x.peer;
			win.classList.toggle('failed', which === 'seen' && !!now.failed);
			const key = x.peer + '|' + m.title + '|' + (m.body || '').length;
			if (win.dataset.key !== key) {
				win.dataset.key = key;
				el.querySelector('.title').textContent = m.title;
				// Before an audience it has all of its body, and scrolls.
				const whole = axxStage.whole(el), body = whole ? pretty(m, Infinity, Infinity) : pretty(m, 12, 60);
				el.querySelector('pre').innerHTML = axxStage.colour(body, axxStage.languageOf('', m.mediaType, body));
				el.querySelector('pre').hidden = !body;
				if (whole) axxStage.scrolls(el.querySelector('.said-body'));
			}
			const come = which === 'sent' ? now.sentIn : now.seenIn;
			win.style.cssText = come < 0.999 ? 'opacity:' + come.toFixed(3) + ';transform:translateY(' + ((1 - come) * 3.2).toFixed(3) + 'vmin)' : '';
		},
	});
	axxStage.scene('sent', said('sent'));
	axxStage.scene('seen', said('seen'));
})();
