// Colour: a text with the colors of what it is made of, for the scenes that
// show one (a file in the editor, a command and what it printed in the
// terminal, a message's body in a window).
//
// A language is a list of rules, each what a piece of the text is and the
// pattern that finds one: the text is read from its start, and at each place
// the first rule whose pattern matches there has it. What a piece is names
// its class (c-keyword, c-string, ...), whose colors the stylesheet has
// (--code-keyword and the others, which a project changes). The pack's
// languages are registered as a project's or another pack's are:
// axxStage.language("ini", { files: /\.ini$/, rules: [["comment", /;.*/]] }).
(() => {
	const S = axxStage;
	const languages = {};

	// language registers one: files is the pattern of the names of its files,
	// media of its media types, and rules what its texts are made of. Instead
	// of rules it may color a text itself: lines(text) gives the HTML of each
	// of its lines.
	S.language = (name, def) => {
		const rules = (def.rules || []).map(([is, re]) => [is, new RegExp(re.source, [...new Set((re.flags + 'y').replace('g', ''))].join(''))]);
		languages[name] = { ...def, rules };
		memo.clear();
	};

	// languageOf is the language of a text, by its file's name, its media
	// type, or how it begins; "" where none is known.
	S.languageOf = (file, media, body) => {
		const base = String(file || '').split('/').pop();
		for (const [name, def] of Object.entries(languages)) if (base && def.files && def.files.test(base)) return name;
		for (const [name, def] of Object.entries(languages)) if (media && def.media && def.media.test(media)) return name;
		const text = String(body || '').trimStart();
		if (/^[[{]/.test(text)) return 'json';
		if (/^<[?!\w]/.test(text)) return 'xml';
		if (/^(?:diff --git |--- \S+\n\+\+\+ )/.test(text)) return 'diff';
		if (/^HTTP\/[\d.]+ \d{3}|^(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) \S+ HTTP\//.test(text)) return 'http';
		if (/^\S*\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d/.test(text)) return 'log';
		return '';
	};

	// The pieces of a text: [what it is, its text], "" being nothing in
	// particular.
	const word = /[A-Za-z_][\w]*|\s+|[^]/y;
	function pieces(text, rules) {
		const out = [];
		let at = 0, plain = '';
		while (at < text.length) {
			let hit = null;
			for (const [is, re] of rules) {
				re.lastIndex = at;
				const m = re.exec(text);
				if (m && m[0].length) { hit = [is, m[0]]; break; }
			}
			if (!hit) {
				// A word no rule has from its start is none's: a keyword is no
				// keyword inside a name.
				word.lastIndex = at;
				const m = word.exec(text);
				plain += m[0];
				at += m[0].length;
				continue;
			}
			if (plain) { out.push(['', plain]); plain = ''; }
			out.push(hit);
			at += hit[1].length;
		}
		if (plain) out.push(['', plain]);
		return out;
	}

	const memo = new Map();
	// colourLines is a text's lines as HTML, colored as its language says; a
	// text of no known language is as it is.
	S.colourLines = (text, language) => {
		text = String(text == null ? '' : text);
		const def = languages[language];
		if (!def) return text.split('\n').map(S.escape);
		const key = language + '\n' + text;
		if (memo.has(key)) return memo.get(key);
		let lines;
		if (def.lines) {
			lines = def.lines(text);
		} else {
			// A piece that goes over several lines is closed on each, and opened
			// again on the next.
			lines = [''];
			for (const [is, piece] of pieces(text, def.rules)) {
				piece.split('\n').forEach((part, i) => {
					if (i) lines.push('');
					if (part) lines[lines.length - 1] += is ? '<span class="c-' + is + '">' + S.escape(part) + '</span>' : S.escape(part);
				});
			}
		}
		if (memo.size > 300) memo.clear();
		memo.set(key, lines);
		return lines;
	};
	// colour is a text as HTML, colored as its language says.
	S.colour = (text, language) => S.colourLines(text, language).join('\n');

	const words = (list, flags = '') => new RegExp('\\b(?:' + list.trim().split(/\s+/).join('|') + ')\\b', flags);
	// The end of the text: a piece that was cut short (a long line, a command
	// as far as it is typed) is still what it began as.
	const end = '(?![^])';
	const string = /"(?:[^"\\\n]|\\.)*(?:"|$)|'(?:[^'\\\n]|\\.)*(?:'|$)/m;
	const number = /\b(?:0x[\da-fA-F]+|\d[\d_]*(?:\.\d+)?(?:[eE][+-]?\d+)?)\b/;
	const slashes = new RegExp('\\/\\/.*|\\/\\*[^]*?(?:\\*\\/|' + end + ')');
	const call = /\b[A-Za-z_]\w*(?=\()/;
	const sign = /[{}()[\];,.:=<>+\-*/%!&|^~?]/;

	S.language('json', {
		files: /\.(?:json|jsonl|ndjson|har)$/i, media: /json/i,
		rules: [
			['name', /"(?:[^"\\\n]|\\.)*"(?=\s*:)/],
			['string', string],
			['number', /-?\b\d+(?:\.\d+)?(?:[eE][+-]?\d+)?\b/],
			['value', words('true false null')],
			['sign', /[{}[\],:]/],
		],
	});
	S.language('yaml', {
		files: /\.ya?ml$/i, media: /yaml/i,
		rules: [
			['comment', /(?<=^|\s)#.*/m],
			['meta', /^---$|^\.\.\.$|(?<=:[ \t]+)[|>][+-]?(?=[ \t]*$)|[&*][\w-]+|\$\{[^}\n]*\}/m],
			['name', /(?<=^[ \t]*(?:-[ \t]+)*)[^\s#:'"-][^\s:]*(?=:(?:\s|$))/m],
			['string', string],
			['value', /(?<=[:-][ \t]+)(?:true|false|null|~)(?=[ \t]*(?:#.*)?$)/m],
			['number', /(?<=[:-][ \t]+)-?\d[\d_.]*(?=[ \t]*(?:#.*)?$)/m],
			['sign', /(?<=^[ \t]*)-(?=[ \t])|:(?=\s|$)/m],
		],
	});
	S.language('go', {
		files: /\.go$/, media: /x-go/,
		rules: [
			['comment', slashes],
			['string', new RegExp(string.source + '|`[^`]*(?:`|' + end + ')', 'm')],
			['keyword', words('break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var')],
			['type', words('any bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr')],
			['value', words('true false nil iota')],
			['number', number], ['call', call], ['sign', sign],
		],
	});
	S.language('shell', {
		files: /\.(?:sh|bash|zsh|ksh)$|^(?:Dockerfile|Makefile|\.env.*)$/, media: /x-sh|shellscript/,
		rules: [
			['comment', /(?<=^|\s)#.*/m],
			['string', new RegExp('"(?:[^"\\\\]|\\\\.)*(?:"|' + end + ")|'[^']*(?:'|" + end + ')')],
			['name', /\$\{[^}\n]*\}|\$[\w@#?*!$]+/],
			['keyword', /(?<=^[ \t]*|[;&|][ \t]*)(?:if|then|else|elif|fi|for|while|until|do|done|case|esac|function|return|exit|export|local|readonly|set|unset|source)(?=\s|;|$)/m],
			['type', /(?<=^|\s)-{1,2}[A-Za-z][\w-]*/m],
			['call', /(?<=^[ \t]*|[|;&(][ \t]*)[\w./~-]+(?=\s|$|;|\))/m],
			['number', /(?<=\s|=)\d+(?=\s|$)/m],
			['sign', /[|&;<>()]|\\$/m],
		],
	});
	S.language('sql', {
		files: /\.sql$/i, media: /sql/i,
		rules: [
			['comment', new RegExp('--.*|\\/\\*[^]*?(?:\\*\\/|' + end + ')')],
			['string', new RegExp("'(?:[^']|'')*(?:'|" + end + ')')],
			['name', /"[^"\n]*"/],
			['keyword', words('select from where and or not insert into values update set delete create table alter drop index view primary key foreign references constraint unique default null is in like between join inner left right outer full on as group by order having limit offset union all distinct case when then else end exists returning with begin commit rollback if cascade', 'i')],
			['type', words('int integer bigint smallint serial bigserial text varchar char boolean bool timestamp timestamptz date time numeric decimal real double precision uuid json jsonb bytea', 'i')],
			['value', words('true false', 'i')],
			['number', number], ['call', call], ['sign', sign],
		],
	});
	S.language('javascript', {
		files: /\.(?:[cm]?[jt]sx?)$/, media: /javascript|typescript/,
		rules: [
			['comment', slashes],
			['string', new RegExp(string.source + '|`(?:[^`\\\\]|\\\\.)*(?:`|' + end + ')', 'm')],
			['keyword', words('async await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while with yield interface type enum implements declare readonly public private protected as satisfies namespace abstract')],
			['type', words('string number boolean any unknown never object symbol bigint')],
			['value', words('true false null undefined NaN Infinity')],
			['number', number], ['call', call], ['sign', sign],
		],
	});
	S.language('python', {
		files: /\.pyi?$/, media: /python/,
		rules: [
			['comment', /#.*/],
			['string', new RegExp('[rbfuRBFU]{0,2}(?:"""[^]*?(?:"""|' + end + ")|'''[^]*?(?:'''|" + end + ')|' + string.source + ')', 'm')],
			['meta', /@[\w.]+/],
			['keyword', words('and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield match case')],
			['value', words('True False None self cls')],
			['number', number], ['call', call], ['sign', sign],
		],
	});
	S.language('xml', {
		files: /\.(?:xml|html?|xhtml|svg|plist|xsd|xsl)$/i, media: /xml|html/i,
		rules: [
			['comment', new RegExp('<!--[^]*?(?:-->|' + end + ')')],
			['meta', /<[!?][^>]*>?/],
			['keyword', /<\/?[\w:.-]+|\/?>/],
			['name', /[\w:.-]+(?==)/],
			['string', string],
			['value', /&[\w#]+;/],
		],
	});
	S.language('toml', {
		files: /\.(?:toml|ini|cfg|conf|properties)$/i, media: /toml/i,
		rules: [
			['comment', /(?<=^|\s)[#;].*/m],
			['keyword', /^[ \t]*\[\[?[^\]\n]*\]\]?/m],
			['name', /(?<=^[ \t]*)[\w."-]+(?=[ \t]*=)/m],
			['string', new RegExp('"""[^]*?(?:"""|' + end + ")|'''[^]*?(?:'''|" + end + ')|' + string.source, 'm')],
			['value', words('true false')],
			['number', /\b\d{4}-\d\d-\d\d(?:[T ][\d:.]+(?:Z|[+-]\d\d:\d\d)?)?\b/],
			['number', number],
			['sign', /[=,[\]{}]/],
		],
	});
	S.language('http', {
		files: /\.http$/i, media: /^message\/http/i,
		rules: [
			['keyword', /^(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\b/m],
			['added', /(?<=HTTP\/[\d.]+ )[123]\d\d.*/],
			['removed', /(?<=HTTP\/[\d.]+ )[45]\d\d.*/],
			['meta', /HTTP\/[\d.]+/],
			['name', /^[\w-]+(?=:)/m],
			['string', string], ['number', number],
		],
	});
	S.language('diff', {
		files: /\.(?:diff|patch)$/i, media: /diff|patch/i,
		rules: [
			['meta', /^(?:diff |index |--- |\+\+\+ |@@).*$/m],
			['added', /^\+.*$/m],
			['removed', /^-.*$/m],
		],
	});
	S.language('log', {
		files: /\.log$/i,
		rules: [
			['comment', /\b\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?|\b\d\d:\d\d:\d\d(?:[.,]\d+)?\b/],
			['removed', /\b(?:ERROR|FATAL|SEVERE|CRITICAL|PANIC|error|fatal|panic)\b/],
			['value', /\b(?:WARN|WARNING|warn|warning)\b/],
			['added', /\b(?:INFO|info)\b/],
			['comment', /\b(?:DEBUG|TRACE|debug|trace)\b/],
			['name', /\b[\w.-]+(?==)/],
			['string', string], ['number', /(?<![\w.-])\d+(?:\.\d+)?\b/],
		],
	});
	// What a command printed, where it is of no language: what it names, and
	// how it says things went.
	S.language('output', {
		rules: [
			['string', /"[^"\n]*"|(?<=^|[\s(=])'[^'\n]*'/m],
			['name', /\bhttps?:\/\/[^\s'")]+/],
			['added', /[✓✔]|\b(?:passed|PASS|PASSED|ok|OK|done)\b/],
			['removed', /[✗✕✘]|\b(?:failed|FAIL|FAILED|error|Error|ERROR|fatal)\b/],
			['value', /\b(?:warning|Warning|WARN|skipped|pending|undefined)\b/],
			['call', /(?<=^|[\s(=])(?:\.{0,2}\/)?[\w.@-]+(?:\/[\w.@-]+)+|\b[\w-]+\.(?:feature|mp4|srt|json|ya?ml|go|js|ts|py|html|xml|md|txt|log|png|jpg|sql|sh)\b/m],
			['number', /(?<=^|[\s(])\d+(?:\.\d+)?(?=$|[\s),.:%]|[a-z]{1,2}\b)/m],
		],
	});
})();
