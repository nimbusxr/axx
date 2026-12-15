package demo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/nimbusxr/axx/core"
	webcore "github.com/nimbusxr/axx/packs/web/core"
)

// A demo's guide is a document that goes with its video, for whoever wants
// more than the video shows in passing: each scene's narration as prose,
// a picture of it, and what its steps sent and what came back, in full.
// It is written from a take, as the video is, in Markdown (the default),
// HTML or PDF. Its introduction is the feature's and the scenario's own
// descriptions, the text a person writes under their Feature and Scenario
// lines: a guide says nothing a person did not write or a run did not do.

// Guide is a demo's guide, before it is written in a format.
type Guide struct {
	// Title is the feature's name (or the scenario's, where it has none)
	// and Description the text under it.
	Title       string
	Description string
	// Scenario is the scenario's name, and ScenarioDescription the text
	// under its line.
	Scenario            string
	ScenarioDescription string
	// Video is the demo's video, as a link from the guide, where there is
	// one, and Seconds how long it lasts.
	Video   string
	Seconds float64
	// At is when the scenario ran.
	At    time.Time
	Peers []Peer
	Parts []GuidePart
}

// GuidePart is a take of the guide: the guide of one scenario has one, of a
// Scenario Outline one for each row, with its title.
type GuidePart struct {
	Title    string
	Sections []GuideSection
}

// GuideSection is a scene of the video: a subtitle, with the steps that play
// while it shows, or a card.
type GuideSection struct {
	// Heading is the subtitle's first sentence, or the card's text, and
	// Prose what the subtitle says after it.
	Heading string
	Prose   string
	Card    bool
	// At is the moment of the video the picture is of, in seconds from its
	// start; Picture the picture's file, as a link from the guide ("" for a
	// card, which is its heading).
	At      float64
	Picture string
	Steps   []GuideStep
	// stage is the moment of its take's own timeline the picture is of.
	stage float64
}

// GuideStep is a step that ran, with what it sent and saw.
type GuideStep struct {
	Keyword string
	Text    string
	// Argument is its table or its doc string, as the feature file has it,
	// a row's values in place of an outline's names.
	Argument  StepArgument
	Status    string
	Error     string
	Exchanges []core.Exchange
	// line is the step's line in the feature file.
	line int
}

// argumentOf is a step's argument with a row's values in place of the
// outline's names.
func argumentOf(a StepArgument, row map[string]string) StepArgument {
	out := StepArgument{DocString: fill(a.DocString, row), MediaType: a.MediaType}
	for _, cells := range a.Table {
		filled := make([]string, len(cells))
		for i, c := range cells {
			filled[i] = fill(c, row)
		}
		out.Table = append(out.Table, filled)
	}
	return out
}

// tableText is a step's table as a feature file lays it out: its columns
// lined up.
func tableText(rows [][]string) string {
	var widths []int
	for _, r := range rows {
		for i, c := range r {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len([]rune(c)))
		}
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("|")
		for i, c := range r {
			b.WriteString(" " + c + strings.Repeat(" ", widths[i]-len([]rune(c))) + " |")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// argumentText is a step's argument as its feature file has it, and the
// language a code block of it is colored as.
func argumentText(a StepArgument) (text, lang string) {
	if len(a.Table) > 0 {
		return tableText(a.Table), ""
	}
	return strings.TrimRight(a.DocString, "\n"), language(a.MediaType)
}

// guideOf lays a guide out from a demo's takes, cut as its video is.
func guideOf(script *Script, parts []*Staged, titles []string) *Guide {
	g := &Guide{}
	if len(parts) == 0 {
		return g
	}
	first := parts[0].Take
	g.Title, g.Description = script.Feature, script.Description
	g.Scenario, g.At, g.Peers = first.Scenario, first.At, first.Peers
	for _, sc := range script.Scenarios {
		if sc.Name == first.Scenario {
			g.ScenarioDescription = sc.Description
		}
	}
	if g.Title == "" {
		g.Title = g.Scenario
	}
	offset := 0.0
	for i, p := range parts {
		part := GuidePart{Sections: sectionsOf(p.Take, p.Timeline, offset)}
		row := script.Rows[p.Take.Line]
		for j := range part.Sections {
			for k := range part.Sections[j].Steps {
				st := &part.Sections[j].Steps[k]
				st.Argument = argumentOf(script.Arguments[st.line], row)
			}
		}
		if len(parts) > 1 && i < len(titles) {
			part.Title = titles[i]
		}
		g.Parts = append(g.Parts, part)
		offset += p.Timeline.Duration
	}
	g.Seconds = offset
	return g
}

// sectionsOf are a take's scenes, in the video's order: each card, and each
// subtitle with the steps that start while it shows. A step the video does
// not show (its camera was off) is with the scene of the step before it, as
// it ran then; a step before the first scene is with the first.
func sectionsOf(take *Take, tl *Timeline, offset float64) []GuideSection {
	type beat struct {
		start float64
		s     GuideSection
	}
	var beats []beat
	for _, seg := range tl.Segments {
		if seg.Kind == "card" && strings.TrimSpace(seg.Text) != "" {
			beats = append(beats, beat{seg.Start, GuideSection{Heading: strings.TrimSpace(seg.Text), Card: true}})
		}
	}
	for _, sub := range tl.Subtitles {
		heading, prose := headingOf(sub.Text)
		beats = append(beats, beat{sub.Start, GuideSection{Heading: heading, Prose: prose, stage: sub.End}})
	}
	// A card comes before a subtitle that starts with it.
	sort.SliceStable(beats, func(i, j int) bool {
		if beats[i].start != beats[j].start {
			return beats[i].start < beats[j].start
		}
		return beats[i].s.Card && !beats[j].s.Card
	})
	if len(beats) == 0 {
		beats = []beat{{0, GuideSection{Heading: take.Scenario, stage: tl.Duration}}}
	}
	// The picture of a scene is of its last moment, when what its steps did
	// shows: just before the next scene, or its subtitle's end.
	for i := range beats {
		if beats[i].s.Card {
			continue
		}
		end := beats[i].s.stage
		if i+1 < len(beats) {
			end = min(end, beats[i+1].start)
		}
		end = min(end, tl.Duration)
		beats[i].s.stage = max(beats[i].start, end-0.15)
		beats[i].s.At = offset + beats[i].s.stage
	}
	// Where each step starts in the video, where it does.
	starts := map[int]float64{}
	for _, seg := range tl.Segments {
		if seg.Kind != "step" {
			continue
		}
		if _, ok := starts[seg.Step]; !ok {
			starts[seg.Step] = seg.Start
		}
	}
	at := 0
	for i, st := range take.Steps {
		if t, ok := starts[i]; ok {
			at = 0
			for j, b := range beats {
				if b.start <= t+1e-6 {
					at = j
				}
			}
			// A step is shown in a scene with a picture, not a card's.
			for at < len(beats)-1 && beats[at].s.Card {
				at++
			}
		}
		beats[at].s.Steps = append(beats[at].s.Steps, GuideStep{Keyword: st.Keyword, Text: st.Text, Status: st.Status, Error: st.Error, Exchanges: st.Exchanges, line: st.Line})
	}
	out := make([]GuideSection, len(beats))
	for i, b := range beats {
		out[i] = b.s
	}
	return out
}

// sentenceEnd is where a subtitle's first sentence ends: a full stop, a
// question or an exclamation, and the space after it.
var sentenceEnd = regexp.MustCompile(`[.?!]["”’)]?\s+`)

// headingOf is a subtitle's first sentence, for its scene's heading, and
// the rest of what it says.
func headingOf(text string) (heading, prose string) {
	text = strings.Join(strings.Fields(text), " ")
	if loc := sentenceEnd.FindStringIndex(text); loc != nil {
		return strings.TrimSpace(text[:loc[1]]), strings.TrimSpace(text[loc[1]:])
	}
	return text, ""
}

// clock is a moment of a video as its player shows it: 1:05, or 1:02:05.
func clock(seconds float64) string {
	s := int(seconds)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// stepLine is a step as its feature file has it.
func stepLine(st GuideStep) string {
	return strings.TrimSpace(st.Keyword) + " " + st.Text
}

// exchangeLine is an exchange in a line: who talked to what, what went and
// what came back.
func exchangeLine(x core.Exchange) string {
	who := x.Peer
	if x.Kind != "" {
		who += " (" + x.Kind + ")"
	}
	if x.From != "" {
		from := x.From
		if from == core.FromSystem {
			from = "the system"
		}
		who = from + " → " + who
	}
	var said []string
	if x.Sent != nil && x.Sent.Title != "" {
		said = append(said, x.Sent.Title)
	}
	if x.Seen != nil && x.Seen.Title != "" {
		said = append(said, x.Seen.Title)
	}
	if len(said) == 0 {
		return who
	}
	return who + ": " + strings.Join(said, " → ")
}

// language is the language a code block of a body is colored as, from its
// media type.
func language(mediaType string) string {
	m := strings.ToLower(mediaType)
	for _, l := range []string{"json", "xml", "sql", "yaml", "html", "graphql", "csv"} {
		if strings.Contains(m, l) {
			return l
		}
	}
	return ""
}

// bodyOf is a message's body as the guide shows it: JSON laid out, the rest
// as it came.
func bodyOf(m *core.Message) string {
	if m == nil {
		return ""
	}
	body := strings.TrimRight(m.Body, "\n")
	if language(m.MediaType) == "json" && json.Valid([]byte(body)) {
		var b bytes.Buffer
		if json.Indent(&b, []byte(body), "", "  ") == nil {
			return b.String()
		}
	}
	return body
}

// ranOn is how the guide says when and how its scenario ran.
func (g *Guide) ranOn() string {
	if g.At.IsZero() {
		return ""
	}
	return "Its scenario ran on " + g.At.Format("2 January 2006") + ", and every step passed."
}

// mdEscape keeps text from being read as Markdown.
var mdEscape = strings.NewReplacer(`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, `<`, `&lt;`, `>`, `&gt;`, `#`, `\#`, `|`, `\|`)

// fence is a code block's fence: longer than any run of backticks in it.
func fence(body string) string {
	most := 0
	for _, run := range regexp.MustCompile("`+").FindAllString(body, -1) {
		most = max(most, len(run))
	}
	return strings.Repeat("`", max(3, most+1))
}

// Markdown is the guide in Markdown, its pictures and its video linked as
// they are named.
func (g *Guide) Markdown(look *guideLook) string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("# %s\n\n", mdEscape.Replace(g.Title))
	if g.Description != "" {
		p("%s\n\n", g.Description)
	}
	if g.Scenario != "" && g.Scenario != g.Title {
		p("**Scenario:** %s\n\n", mdEscape.Replace(g.Scenario))
	}
	if g.ScenarioDescription != "" {
		p("%s\n\n", g.ScenarioDescription)
	}
	var about []string
	if g.Video != "" {
		about = append(about, fmt.Sprintf("This guide goes with the video [%s](%s) (%s).", mdEscape.Replace(filepath.Base(g.Video)), linkPath(g.Video), clock(g.Seconds)))
	}
	if r := g.ranOn(); r != "" {
		about = append(about, r)
	}
	if len(about) > 0 {
		p("> %s\n\n", strings.Join(about, " "))
	}
	if len(g.Peers) > 0 {
		p("## What it talks to\n\n| Name | What it is |\n| --- | --- |\n")
		for _, peer := range g.Peers {
			p("| %s | %s |\n", mdEscape.Replace(peer.Name), mdEscape.Replace(peer.Kind))
		}
		p("\n")
	}
	n := 0
	for _, part := range g.Parts {
		// A row's title is over its cards, and a card over its scenes.
		level := 2
		if part.Title != "" {
			p("## %s\n\n", mdEscape.Replace(part.Title))
			level++
		}
		scene := level
		if slices.ContainsFunc(part.Sections, func(s GuideSection) bool { return s.Card }) {
			scene++
		}
		for _, s := range part.Sections {
			if s.Card {
				p("%s %s\n\n", strings.Repeat("#", level), mdEscape.Replace(s.Heading))
				continue
			}
			n++
			p("%s %d. %s\n\n", strings.Repeat("#", scene), n, mdEscape.Replace(s.Heading))
			if s.Prose != "" {
				p("%s\n\n", mdEscape.Replace(s.Prose))
			}
			if s.Picture != "" {
				p("![%s](%s)\n\n", mdEscape.Replace(s.Heading), linkPath(s.Picture))
			}
			if g.Video != "" {
				p("*[At %s in the video](%s#t=%.1f)*\n\n", clock(s.At), linkPath(g.Video), s.At)
			} else {
				p("*At %s in the video.*\n\n", clock(s.At))
			}
			for _, st := range s.Steps {
				p("**%s**", mdEscape.Replace(stepLine(st)))
				if st.Status != "" && st.Status != "passed" {
					p(" (%s)", mdEscape.Replace(st.Status))
				}
				p("\n\n")
				if arg, lang := argumentText(st.Argument); arg != "" {
					if len(st.Argument.Table) == 0 {
						lang = look.fenceLanguage(guideText{text: arg, media: st.Argument.MediaType})
					}
					f := fence(arg)
					p("%s%s\n%s\n%s\n\n", f, lang, arg, f)
				}
				if st.Error != "" {
					f := fence(st.Error)
					p("%s\n%s\n%s\n\n", f, st.Error, f)
				}
				for _, x := range st.Exchanges {
					p("- %s\n\n", mdEscape.Replace(exchangeLine(x)))
					for _, m := range []struct {
						name string
						msg  *core.Message
					}{{"Sent", x.Sent}, {"Came back", x.Seen}} {
						body := bodyOf(m.msg)
						if body == "" {
							continue
						}
						f := fence(body)
						lang := look.fenceLanguage(guideText{text: body, media: m.msg.MediaType, file: m.msg.Title})
						p("  %s:\n\n  %s%s\n%s\n  %s\n\n", m.name, f, lang, indent(body, "  "), f)
					}
				}
			}
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// indent puts a prefix before each line of a text.
func indent(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}

// paragraphs are a description's paragraphs, as Markdown reads them: lines
// with no blank line between them are one.
func paragraphs(text string) []string {
	var out []string
	for _, p := range regexp.MustCompile(`\n\s*\n`).Split(text, -1) {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// linkPath is a file's path as a link of a document: slashes, and spaces
// and the like escaped.
func linkPath(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, part := range parts {
		parts[i] = strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "#", "%23", "?", "%3F").Replace(part)
	}
	return strings.Join(parts, "/")
}

// guideLook is how a guide looks: the stage's look, as its page has it (the
// project's theme, its light or dark ground and its stylesheets with it),
// and each of the guide's texts colored by the stage's languages
// (colour.js), as the video's windows color them.
type guideLook struct {
	Mode string            `json:"mode"`
	Vars map[string]string `json:"vars"`
	// texts are the guide's texts, colored: the language each is and its
	// HTML.
	texts map[guideText]coloured
}

// guideText is a text of a guide the stage colors: a body, a doc string,
// with its media type and the name of its file, where they say what it is.
type guideText struct{ text, media, file string }

// coloured is a text the stage colored: the language it is ("" for none it
// knows) and its HTML.
type coloured struct {
	Lang string `json:"lang"`
	HTML string `json:"html"`
}

// lookVars are the stage's variables a guide's page takes.
var lookVars = []string{
	"--background", "--surface", "--rule", "--text", "--muted", "--line", "--sent", "--seen", "--failed", "--accent", "--mark", "--font", "--text-font",
	"--code-keyword", "--code-string", "--code-number", "--code-value", "--code-comment", "--code-name", "--code-call", "--code-type", "--code-sign", "--code-meta",
}

// texts are the guide's texts the stage colors.
func (g *Guide) texts() []guideText {
	var out []guideText
	seen := map[guideText]bool{}
	add := func(t guideText) {
		if t.text != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	for _, p := range g.Parts {
		for _, s := range p.Sections {
			for _, st := range s.Steps {
				if len(st.Argument.Table) == 0 {
					add(guideText{text: strings.TrimRight(st.Argument.DocString, "\n"), media: st.Argument.MediaType})
				}
				for _, x := range st.Exchanges {
					for _, m := range []*core.Message{x.Sent, x.Seen} {
						if m != nil {
							add(guideText{text: bodyOf(m), media: m.MediaType, file: m.Title})
						}
					}
				}
			}
		}
	}
	return out
}

// lookOf is the stage's look, from its page, with the guide's texts colored
// there.
func lookOf(page playwright.Page, texts []guideText) (*guideLook, error) {
	said, err := page.Evaluate(`(names) => {
		const root = getComputedStyle(document.documentElement), stage = getComputedStyle(document.getElementById('stage'));
		const vars = {};
		for (const n of names) vars[n] = (stage.getPropertyValue(n) || root.getPropertyValue(n)).trim();
		return JSON.stringify({ mode: document.documentElement.dataset.mode || 'dark', vars });
	}`, lookVars)
	if err != nil {
		return nil, fmt.Errorf("the stage did not say how it looks: %w", err)
	}
	look := &guideLook{texts: map[guideText]coloured{}}
	if err := json.Unmarshal([]byte(said.(string)), look); err != nil {
		return nil, err
	}
	// Each text as a list: Playwright hands a page Go's slices, not its
	// arrays.
	in := make([][]string, len(texts))
	for i, t := range texts {
		in[i] = []string{t.text, t.media, t.file}
	}
	said, err = page.Evaluate(`(texts) => JSON.stringify(texts.map(([text, media, file]) => {
		const lang = axxStage.languageOf(file, media, text);
		return { lang, html: axxStage.colour(text, lang) };
	}))`, in)
	if err != nil {
		return nil, fmt.Errorf("the stage did not color the guide's texts: %w", err)
	}
	var out []coloured
	if err := json.Unmarshal([]byte(said.(string)), &out); err != nil {
		return nil, err
	}
	for i, c := range out {
		if i < len(texts) {
			look.texts[texts[i]] = c
		}
	}
	return look, nil
}

// fenceLanguage is the language a Markdown code block of a text is colored
// as: the stage's name of it where a reader of Markdown knows it, or the one
// its media type says.
func (l *guideLook) fenceLanguage(t guideText) string {
	if l != nil {
		if c, ok := l.texts[t]; ok {
			switch c.Lang {
			case "", "log", "output":
				return ""
			}
			return c.Lang
		}
	}
	return language(t.media)
}

// coloured is a text as HTML, colored as the stage colors it, or as it is.
func (l *guideLook) coloured(t guideText) template.HTML {
	if l != nil {
		if c, ok := l.texts[t]; ok {
			return template.HTML(c.HTML) //nolint:gosec // the stage's coloring escapes the text
		}
	}
	return template.HTML(template.HTMLEscapeString(t.text)) //nolint:gosec // escaped
}

// quoted is a step's quoted values, which a step's line colors as strings.
var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// stepHTML is a step's line, its keyword and its quoted values colored.
func stepHTML(st GuideStep) template.HTML {
	text := st.Text
	var b strings.Builder
	b.WriteString(`<span class="c-keyword">` + template.HTMLEscapeString(strings.TrimSpace(st.Keyword)) + `</span> `)
	at := 0
	for _, loc := range quoted.FindAllStringIndex(text, -1) {
		b.WriteString(template.HTMLEscapeString(text[at:loc[0]]))
		b.WriteString(`<span class="c-string">` + template.HTMLEscapeString(text[loc[0]:loc[1]]) + `</span>`)
		at = loc[1]
	}
	b.WriteString(template.HTMLEscapeString(text[at:]))
	return template.HTML(b.String()) //nolint:gosec // escaped piece by piece
}

// tableHTML is a step's table as its feature file lays it out, its bars
// colored as signs.
func tableHTML(rows [][]string) template.HTML {
	lines := strings.Split(tableText(rows), "\n")
	for i, l := range lines {
		cells := strings.Split(l, "|")
		for j, c := range cells {
			cells[j] = template.HTMLEscapeString(c)
		}
		lines[i] = strings.Join(cells, `<span class="c-sign">|</span>`)
	}
	return template.HTML(strings.Join(lines, "\n")) //nolint:gosec // escaped cell by cell
}

// failedStatus is an answer that says the request failed: 4xx or 5xx.
var failedStatus = regexp.MustCompile(`^[45]\d\d\b`)

// HTML is the guide as a page, in the stage's look, its pictures and its
// video linked as they are named, or, with embed, its pictures in the page
// (for a PDF).
func (g *Guide) HTML(look *guideLook, embed func(picture string) (string, error)) (string, error) {
	type exchange struct {
		Tab, Path, Note string
		Failed          bool
		Sent, Seen      template.HTML
	}
	type step struct {
		Line          template.HTML
		Argument      template.HTML
		Status, Error string
		Exchanges     []exchange
	}
	type section struct {
		N                     int
		Heading, Prose, Clock string
		Card                  bool
		Picture, Link         template.URL
		Steps                 []step
	}
	type part struct {
		Title    string
		Cards    bool
		Sections []section
	}
	data := struct {
		Title, Scenario                  string
		Description, ScenarioDescription []string
		Video, VideoName, Length, RanOn  string
		Mode                             string
		Vars                             template.CSS
		// Ground is the page's background as a value, for the paper's
		// margins, which a printed page paints outside its variables.
		Ground template.CSS
		Peers  []Peer
		Parts  []part
	}{Title: g.Title, Description: paragraphs(g.Description), ScenarioDescription: paragraphs(g.ScenarioDescription), Length: clock(g.Seconds), RanOn: g.ranOn(), Peers: g.Peers, Mode: "dark", Ground: "#080808"}
	if look != nil {
		if look.Mode != "" {
			data.Mode = look.Mode
		}
		var vars strings.Builder
		for _, name := range lookVars {
			if v := look.Vars[name]; v != "" && !strings.ContainsAny(v, "{};<>") {
				vars.WriteString(name + ": " + v + "; ")
			}
		}
		data.Vars = template.CSS(vars.String()) //nolint:gosec // the stage's own values, without a brace or a tag
		if v := look.Vars["--background"]; v != "" && !strings.ContainsAny(v, "{};<>") {
			data.Ground = template.CSS(v) //nolint:gosec // the stage's own value, without a brace or a tag
		}
	}
	if g.Scenario != g.Title {
		data.Scenario = g.Scenario
	}
	if g.Video != "" {
		data.Video, data.VideoName = linkPath(g.Video), filepath.Base(g.Video)
	}
	n := 0
	for _, gp := range g.Parts {
		pt := part{Title: gp.Title, Cards: slices.ContainsFunc(gp.Sections, func(s GuideSection) bool { return s.Card })}
		for _, s := range gp.Sections {
			sec := section{Heading: s.Heading, Prose: s.Prose, Card: s.Card, Clock: clock(s.At)}
			if !s.Card {
				n++
				sec.N = n
			}
			if s.Picture != "" {
				src := linkPath(s.Picture)
				if embed != nil {
					var err error
					if src, err = embed(s.Picture); err != nil {
						return "", err
					}
				}
				sec.Picture = template.URL(src) //nolint:gosec // a picture the guide wrote, or its data
			}
			if g.Video != "" {
				sec.Link = template.URL(fmt.Sprintf("%s#t=%.1f", linkPath(g.Video), s.At)) //nolint:gosec // the guide's own video
			}
			for _, st := range s.Steps {
				one := step{Line: stepHTML(st), Error: st.Error}
				if len(st.Argument.Table) > 0 {
					one.Argument = tableHTML(st.Argument.Table)
				} else if d := strings.TrimRight(st.Argument.DocString, "\n"); d != "" {
					one.Argument = look.coloured(guideText{text: d, media: st.Argument.MediaType})
				}
				if st.Status != "" && st.Status != "passed" {
					one.Status = st.Status
				}
				for _, x := range st.Exchanges {
					e := exchange{Tab: x.Peer}
					if x.From != "" {
						from := x.From
						if from == core.FromSystem {
							from = "the system"
						}
						e.Tab = from + " → " + x.Peer
					}
					if x.Sent != nil {
						e.Path = x.Sent.Title
						if b := bodyOf(x.Sent); b != "" {
							e.Sent = look.coloured(guideText{text: b, media: x.Sent.MediaType, file: x.Sent.Title})
						}
					}
					if x.Seen != nil {
						e.Note = x.Seen.Title
						e.Failed = failedStatus.MatchString(x.Seen.Title)
						if b := bodyOf(x.Seen); b != "" {
							e.Seen = look.coloured(guideText{text: b, media: x.Seen.MediaType, file: x.Seen.Title})
						}
					}
					if e.Path == "" {
						e.Path = x.Kind
					}
					one.Exchanges = append(one.Exchanges, e)
				}
				sec.Steps = append(sec.Steps, one)
			}
			pt.Sections = append(pt.Sections, sec)
		}
		data.Parts = append(data.Parts, pt)
	}
	var b strings.Builder
	if err := guidePage.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// guidePage is a guide's page, in the stage's look: its colors and fonts, a
// request and its answer in a window as the video's are, and the code
// colored as the stage colors it. It prints as it shows, its ground and all.
var guidePage = template.Must(template.New("guide").Parse(`<!doctype html>
<html lang="en" data-mode="{{.Mode}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
:root { --background: #080808; --surface: #111112; --rule: #2b2b2d; --text: #d0d0d5; --muted: #8c8c90; --line: #606065; --sent: #e2e2e6; --seen: #7bc792; --failed: #e48a8a; --accent: #b89470; --mark: #a8443a; --font: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; --text-font: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; {{.Vars}} }
:root { color-scheme: {{if eq .Mode "light"}}light{{else}}dark{{end}}; }
* { box-sizing: border-box; }
html { background: var(--background); -webkit-print-color-adjust: exact; print-color-adjust: exact; }
body { margin: 0; background: var(--background); color: var(--text); font: 16px/1.65 var(--text-font); }
main { max-width: 56rem; margin: 0 auto; padding: 4rem 2rem 6rem; }
.kicker { font-family: var(--font); font-size: 0.75rem; letter-spacing: 0.12em; text-transform: uppercase; color: var(--accent); margin: 0 0 0.75rem; }
h1 { font-size: 2.2rem; line-height: 1.15; letter-spacing: -0.015em; color: var(--sent); margin: 0 0 1.5rem; }
h2 { font-size: 1.3rem; line-height: 1.3; color: var(--sent); margin: 3.5rem 0 0.75rem; padding-top: 1.5rem; border-top: 1px solid var(--rule); }
h2.card, h2.part { font-size: 1.7rem; letter-spacing: -0.01em; border-top: 2px solid var(--mark); }
h3 { font-size: 1.1rem; line-height: 1.35; color: var(--sent); margin: 2.75rem 0 0.6rem; }
h2 .n, h3 .n { font-family: var(--font); font-weight: 400; color: var(--accent); margin-right: 0.4rem; }
p { margin: 0 0 1rem; }
a { color: var(--accent); text-underline-offset: 0.15em; }
strong { color: var(--sent); }
.about { color: var(--muted); border-left: 2px solid var(--mark); padding-left: 1rem; margin: 1.5rem 0; }
table { border-collapse: collapse; margin: 0.5rem 0 1rem; font-family: var(--font); font-size: 0.85rem; }
th { text-align: left; font-weight: 400; font-size: 0.7rem; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); padding: 0.4rem 2rem 0.4rem 0; border-bottom: 1px solid var(--rule); }
td { padding: 0.4rem 2rem 0.4rem 0; border-bottom: 1px solid var(--rule); }
td:last-child { color: var(--muted); }
figure { margin: 1.25rem 0 0.5rem; }
figure img { display: block; width: 100%; height: auto; border-radius: 10px; border: 1px solid var(--rule); }
figcaption { font-family: var(--font); font-size: 0.75rem; color: var(--muted); margin-top: 0.5rem; }
figcaption a { color: var(--muted); }
.step { break-after: avoid; font-family: var(--font); font-size: 0.88rem; line-height: 1.5; color: var(--text); margin: 1.5rem 0 0.6rem; }
.step .status { color: var(--failed); }
pre { margin: 0; padding: 0.75rem 1rem 0.9rem; font: 0.8rem/1.55 var(--font); color: var(--text); white-space: pre-wrap; word-break: break-word; }
.code { position: relative; }
.code.argument { margin: 0 0 0.75rem; border: 1px solid var(--rule); border-radius: 8px; background: var(--surface); }
.copy { position: absolute; top: 0.45rem; right: 0.6rem; padding: 0.2rem 0.6rem; font: 0.7rem/1.4 var(--font); letter-spacing: 0.04em; color: var(--muted); background: var(--surface); border: 1px solid var(--rule); border-radius: 6px; cursor: pointer; opacity: 0.75; }
.copy:hover, .copy:focus-visible { opacity: 1; color: var(--text); border-color: var(--line); }
.copy[data-done] { color: var(--seen); border-color: var(--seen); opacity: 1; }
.code:has(.copy) > pre { padding-right: 4.5rem; }
pre.error { margin: 0 0 0.75rem; border: 1px solid var(--failed); border-radius: 8px; color: var(--failed); }
.pane { margin: 0 0 0.9rem; border: 1px solid var(--rule); border-radius: 10px; background: var(--surface); overflow: hidden; }
.pane-bar { break-after: avoid; display: flex; align-items: center; gap: 0.5rem; padding: 0 0.9rem; min-height: 2.3rem; border-bottom: 1px solid var(--rule); background: color-mix(in srgb, var(--background) 55%, var(--surface)); font-family: var(--text-font); }
.pane:not(:has(pre)) .pane-bar { border-bottom: 0; }
.dots { display: inline-flex; gap: 0.35rem; flex: none; }
.dots i { width: 0.55rem; height: 0.55rem; border-radius: 50%; background: var(--rule); }
.pane-tab { flex: 0 1 auto; min-width: 0; margin: 0 0 -1px 0.6rem; padding: 0.45rem 0.9rem; font-size: 0.8rem; color: var(--text); background: var(--surface); border: 1px solid var(--rule); border-bottom: 0; border-top: 2px solid var(--mark); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pane-path { flex: 0 1 auto; min-width: 0; font-family: var(--font); font-size: 0.78rem; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pane-note { flex: none; margin-left: auto; padding-left: 1rem; font-family: var(--font); font-size: 0.78rem; font-weight: 600; color: var(--seen); }
.pane-note.failed { color: var(--failed); }
.pane-label { break-after: avoid; padding: 0.7rem 1rem 0; font-family: var(--font); font-size: 0.65rem; letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
.pane-label + pre { padding-top: 0.35rem; }
.pane .code + .code { border-top: 1px solid var(--rule); }
.c-keyword { color: var(--code-keyword, #bc9aeb); font-weight: 600; }
.c-string { color: var(--code-string, #a4c879); }
.c-number { color: var(--code-number, #e0b267); }
.c-value { color: var(--code-value, #e0b267); }
.c-comment { color: var(--code-comment, #75757e); font-style: italic; }
.c-name { color: var(--code-name, #78b7ed); }
.c-call { color: var(--code-call, #78b7ed); }
.c-type { color: var(--code-type, #67c5ba); }
.c-sign { color: var(--code-sign, #85858d); }
.c-meta { color: var(--code-meta, #bc9aeb); }
@page { size: A4; margin: 14mm 0; background: {{.Ground}}; }
@media print {
  body { font-size: 11pt; }
  main { max-width: none; padding: 0 16mm; }
  h2, h3 { break-after: avoid; }
  figure, .pane-bar { break-inside: avoid; }
  .copy { display: none; }
}
</style>
</head>
<body>
<main>
<p class="kicker">A guide to the demo</p>
<h1>{{.Title}}</h1>
{{range .Description}}<p>{{.}}</p>
{{end}}{{with .Scenario}}<p><strong>Scenario:</strong> {{.}}</p>{{end}}
{{range .ScenarioDescription}}<p>{{.}}</p>
{{end}}{{if or .Video .RanOn}}<p class="about">{{if .Video}}This guide goes with the video <a href="{{.Video}}">{{.VideoName}}</a> ({{.Length}}).{{end}} {{.RanOn}}</p>{{end}}
{{with .Peers}}<h2>What it talks to</h2>
<table><thead><tr><th>Name</th><th>What it is</th></tr></thead><tbody>
{{range .}}<tr><td>{{.Name}}</td><td>{{.Kind}}</td></tr>
{{end}}</tbody></table>{{end}}
{{range .Parts}}{{if .Title}}<h2 class="part">{{.Title}}</h2>{{end}}{{$cards := .Cards}}
{{range .Sections}}{{if .Card}}<h2 class="card">{{.Heading}}</h2>
{{else}}{{if $cards}}<h3><span class="n">{{.N}}</span>{{.Heading}}</h3>{{else}}<h2><span class="n">{{.N}}</span>{{.Heading}}</h2>{{end}}
{{with .Prose}}<p>{{.}}</p>{{end}}
<figure>{{with .Picture}}<img src="{{.}}" alt="">{{end}}
<figcaption>{{if .Link}}<a href="{{.Link}}">At {{.Clock}} in the video</a>{{else}}At {{.Clock}} in the video{{end}}</figcaption></figure>
{{range .Steps}}<p class="step">{{.Line}}{{with .Status}} <span class="status">({{.}})</span>{{end}}</p>
{{with .Argument}}<div class="code argument">{{template "copy"}}<pre>{{.}}</pre></div>{{end}}
{{with .Error}}<pre class="error">{{.}}</pre>{{end}}
{{range .Exchanges}}<div class="pane"><div class="pane-bar"><span class="dots"><i></i><i></i><i></i></span><span class="pane-tab">{{.Tab}}</span><span class="pane-path">{{.Path}}</span>{{if .Note}}<span class="pane-note{{if .Failed}} failed{{end}}">{{.Note}}</span>{{end}}</div>
{{with .Sent}}<div class="code"><div class="pane-label">Sent</div>{{template "copy"}}<pre>{{.}}</pre></div>{{end}}
{{with .Seen}}<div class="code"><div class="pane-label">Came back</div>{{template "copy"}}<pre>{{.}}</pre></div>{{end}}
</div>
{{end}}{{end}}{{end}}{{end}}{{end}}
</main>
<script>
// A code block's Copy puts its text on the clipboard: a page opened from a
// file has the clipboard's API, and an older browser copies a selection.
document.addEventListener('click', async (e) => {
	const button = e.target.closest('.copy');
	if (!button) return;
	const text = button.parentElement.querySelector('pre').textContent;
	try {
		await navigator.clipboard.writeText(text);
	} catch {
		const area = document.createElement('textarea');
		area.value = text;
		document.body.append(area);
		area.select();
		document.execCommand('copy');
		area.remove();
	}
	button.dataset.done = '';
	button.textContent = 'Copied';
	setTimeout(() => { delete button.dataset.done; button.textContent = 'Copy'; }, 1500);
});
</script>
</body>
</html>
{{define "copy"}}<button class="copy" type="button" title="Copy to the clipboard">Copy</button>{{end}}`))

// guideFormat is the format a guide's file is written in, by its name:
// Markdown, HTML or PDF.
func guideFormat(out string) (string, error) {
	switch strings.ToLower(filepath.Ext(out)) {
	case ".md", ".markdown":
		return "markdown", nil
	case ".html", ".htm":
		return "html", nil
	case ".pdf":
		return "pdf", nil
	}
	return "", fmt.Errorf("a demo's guide is written in Markdown (.md), HTML (.html) or PDF (.pdf), by its file's name: %s is none of them", filepath.Base(out))
}

// stillSettings are the settings of a guide's pictures: the video's, no
// larger than 1920 pixels a side, which a page shows at its width.
func stillSettings(st Settings) Settings {
	w, h, scale := st.size()
	pw, ph := float64(w)*scale, float64(h)*scale
	if most := max(pw, ph); most > 1920 {
		st.Size = fmt.Sprintf("%dx%d", int(pw*1920/most+0.5), int(ph*1920/most+0.5))
	}
	return st
}

// writeGuide writes a demo's guide to out, in the format its name says, with
// a picture of each scene: beside it in a folder of its own (name-pictures)
// for Markdown and HTML, and in it for PDF. video is the demo's video, where
// there is one, which the guide links to.
func writeGuide(ctx context.Context, projectDir string, st Settings, script *Script, parts []*Staged, titles []string, out, video string) (*MadeGuide, error) {
	format, err := guideFormat(out)
	if err != nil {
		return nil, err
	}
	g := guideOf(script, parts, titles)
	dir := filepath.Dir(out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if video != "" {
		if rel, err := filepath.Rel(dir, video); err == nil {
			g.Video = rel
		}
	}
	// The pictures, in a folder named after the guide, made afresh.
	pictures := strings.TrimSuffix(out, filepath.Ext(out)) + "-pictures"
	if format == "pdf" {
		tmp, err := os.MkdirTemp("", "axx-guide-")
		if err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		pictures = tmp
	} else if err := os.RemoveAll(pictures); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(pictures, 0o755); err != nil {
		return nil, err
	}
	made := &MadeGuide{Scenario: g.Scenario, Guide: out, Format: format}
	still := stillSettings(st)
	n := 0
	var look *guideLook
	for i, p := range parts {
		sections := g.Parts[i].Sections
		if look != nil && !slices.ContainsFunc(sections, func(s GuideSection) bool { return !s.Card }) {
			continue
		}
		s, err := openStudio(ctx, projectDir, still, p)
		if err != nil {
			return nil, err
		}
		// The guide looks as the stage does, and colors its code as the
		// stage's windows do.
		if look == nil {
			if look, err = lookOf(s.page, g.texts()); err != nil {
				s.close()
				return nil, err
			}
		}
		// A picture of a scene is of what it shows: the narration is the
		// guide's prose, and the step the line under it.
		if _, err := s.page.AddStyleTag(playwright.PageAddStyleTagOptions{Content: playwright.String(".subtitle, .ticker { visibility: hidden !important; }")}); err != nil {
			s.close()
			return nil, err
		}
		for j := range sections {
			sec := &sections[j]
			if sec.Card {
				continue
			}
			n++
			if _, err := s.seek(time.Duration(sec.stage * float64(time.Second))); err != nil {
				s.close()
				return nil, err
			}
			img, err := s.shot()
			if err != nil {
				s.close()
				return nil, fmt.Errorf("no picture of the demo's stage at %s: %w", clock(sec.At), err)
			}
			name := fmt.Sprintf("%02d.png", n)
			f, err := os.Create(filepath.Join(pictures, name))
			if err != nil {
				s.close()
				return nil, err
			}
			err = png.Encode(f, img)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				s.close()
				return nil, err
			}
			sec.Picture = filepath.Join(filepath.Base(pictures), name)
			if format == "pdf" {
				sec.Picture = filepath.Join(pictures, name)
			}
		}
		s.close()
	}
	made.Pictures = n
	if format != "pdf" {
		made.PicturesDir = pictures
	}
	var doc []byte
	switch format {
	case "markdown":
		doc = []byte(g.Markdown(look))
	case "html":
		page, err := g.HTML(look, nil)
		if err != nil {
			return nil, err
		}
		doc = []byte(page)
	case "pdf":
		if doc, err = guidePDF(projectDir, g, look); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(out, doc, 0o644); err != nil {
		return nil, err
	}
	return made, nil
}

// guidePDF prints a guide's page, its pictures in it, in a browser of
// web-core's: A4, its ground to the paper's edges.
func guidePDF(projectDir string, g *Guide, look *guideLook) ([]byte, error) {
	page, err := g.HTML(look, func(picture string) (string, error) {
		raw, err := os.ReadFile(picture)
		if err != nil {
			return "", err
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw), nil
	})
	if err != nil {
		return nil, err
	}
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: projectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	p, err := webcore.OwnPage(suite, 1280, 720, 1)
	if err != nil {
		return nil, fmt.Errorf("a guide's PDF is printed by a browser, which did not start: %w", err)
	}
	defer func() { _ = p.Close() }()
	if err := p.SetContent(page, playwright.PageSetContentOptions{WaitUntil: playwright.WaitUntilStateLoad}); err != nil {
		return nil, err
	}
	pdf, err := p.PDF(playwright.PagePdfOptions{
		PrintBackground:   playwright.Bool(true),
		PreferCSSPageSize: playwright.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("the browser did not print the guide: %w", err)
	}
	if len(pdf) == 0 {
		return nil, errors.New("the browser printed the guide as nothing")
	}
	return pdf, nil
}

// MadeGuide is a guide `axx demo --guide` wrote: where, in what format, and
// how many pictures it has (in PicturesDir, but in a PDF).
type MadeGuide struct {
	Scenario    string `json:"scenario"`
	Guide       string `json:"guide"`
	Format      string `json:"format"`
	Pictures    int    `json:"pictures"`
	PicturesDir string `json:"picturesDir,omitempty"`
}
