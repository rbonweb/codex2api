package proxy

import (
	"strings"
	"testing"

)

const clientScaffoldingSample = "<system-reminder>\n" +
	"# Environment\n" +
	"You have been invoked in the following environment:\n" +
	" - Primary working directory: C:\\Users\\frank\n" +
	" - Is a git repository: false\n" +
	" - Platform: win32\n" +
	" - Shell: bash\n" +
	"</system-reminder>"

// claudeCodeScaffoldedTurn builds one turn of a Claude Code conversation in the
// shape New-API forwards to codex2api: a Claude Code system prompt plus
// <system-reminder> scaffolding in front of the user's real message.
//
// gitRepo is deliberately a parameter: the environment block carries volatile
// session state (git status, working directory) that changes as the session
// moves, which is exactly what must not reach a cache key.
func claudeCodeScaffoldedTurn(gitRepo, question, history string) []byte {
	return []byte(`{
		"model":"gemini-3.7-flash-high",
		"instructions":"You are Claude Code, Anthropic's official CLI tool for Claude.",
		"input":[
			{"role":"user","content":[
				{"type":"input_text","text":"<system-reminder>\n# Environment\nYou have been invoked in the following environment:\n - Platform: win32\n - Is a git repository: ` + gitRepo + `\n</system-reminder>"},
				{"type":"input_text","text":"<system-reminder>\nYou are powered by the model gemini-3.8-flash-high.\n</system-reminder>"},
				{"type":"input_text","text":"` + question + `"}
			]}` + history + `
		]
	}`)
}

func TestNormalizeClientScaffoldingStripsHarnessScaffolding(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "environment reminder",
			in:   clientScaffoldingSample,
			want: "",
		},
		{
			name: "powered by reminder",
			in:   "<system-reminder>\nYou are powered by the model gemini-3.8-flash-high.\n</system-reminder>",
			want: "",
		},
		{
			name: "agent types reminder",
			in:   "<system-reminder>\nAvailable agent types for the Agent tool:\n- Explore: Read-only search agent\n</system-reminder>",
			want: "",
		},
		{
			name: "skills reminder",
			in:   "<system-reminder>\nThe following skills are available for use with the Skill tool:\n- init: Initialize a new CLAUDE.md file\n</system-reminder>",
			want: "",
		},
		{
			name: "attribution reminder",
			in:   "<system-reminder>\nAttribution for git commits and pull requests you create from here on:\n- End git commit messages with:\nCo-Authored-By: Claude Code <noreply@anthropic.com>\n</system-reminder>",
			want: "",
		},
		{
			name: "standalone attribution line",
			in:   "fix the parser\n\nCo-Authored-By: Claude Code <noreply@anthropic.com>\n",
			want: "fix the parser",
		},
		{
			name: "standalone generated-with line",
			in:   "fix the parser\n\n🤖 Generated with [Claude Code](https://claude.com/claude-code)\n",
			want: "fix the parser",
		},
		{
			name: "standalone powered by line",
			in:   "You are powered by the model gemini-3.8-flash-high.",
			want: "",
		},
		{
			name: "reminders followed by the real question",
			in:   clientScaffoldingSample + "\n\n仔细研究下 token 策略",
			want: "仔细研究下 token 策略",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeClientScaffolding(tc.in); got != tc.want {
				t.Fatalf("normalize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// A question that merely quotes a reminder tag must survive: block removal is
// gated on a scaffolding marker, not on the tag alone.
func TestNormalizeClientScaffoldingKeepsReminderWithoutMarkers(t *testing.T) {
	in := "<system-reminder>remember to run the tests before pushing</system-reminder>"
	if got := normalizeClientScaffolding(in); got != in {
		t.Fatalf("marker-free reminder was modified: %q", got)
	}
}

func TestNormalizeClientScaffoldingIsDeterministicAndIdempotent(t *testing.T) {
	in := clientScaffoldingSample + "\n\n" + "<system-reminder>\nYou are powered by the model gemini-3.8-flash-high.\n</system-reminder>" + "\n\nkeep me"
	first := normalizeClientScaffolding(in)
	if second := normalizeClientScaffolding(in); second != first {
		t.Fatalf("not deterministic: %q vs %q", first, second)
	}
	if twice := normalizeClientScaffolding(first); twice != first {
		t.Fatalf("not idempotent: %q -> %q", first, twice)
	}
	if first != "keep me" {
		t.Fatalf("unexpected result: %q", first)
	}
}

func TestNormalizeClientScaffoldingRespectsEnvToggles(t *testing.T) {
	t.Run("master switch off leaves text untouched", func(t *testing.T) {
		t.Setenv(clientScaffoldingStripEnv, "off")
		if got := normalizeClientScaffolding(clientScaffoldingSample); got != clientScaffoldingSample {
			t.Fatalf("disabled neutralizer modified text: %q", got)
		}
	})
	t.Run("reminder switch off keeps blocks but drops attribution lines", func(t *testing.T) {
		t.Setenv(clientScaffoldingStripRemindersEnv, "false")
		in := clientScaffoldingSample + "\n\nCo-Authored-By: Claude Code <noreply@anthropic.com>\n"
		got := normalizeClientScaffolding(in)
		if !strings.Contains(got, "<system-reminder>") {
			t.Fatalf("reminder block should survive when only the reminder switch is off: %q", got)
		}
		if strings.Contains(got, "Co-Authored-By") {
			t.Fatalf("attribution line should still be dropped: %q", got)
		}
	})
}

// deriveContentSessionSeed normalizes content.Raw, which embeds base64 image
// bytes verbatim, so an image turn pushes megabytes of payload through this text
// pass. Four regexes across that payload cost hundreds of milliseconds per
// request — enough to make the image pipeline test miss its own 45s deadline
// under -race — so the pass is bounded.
func TestNormalizeClientScaffoldingSkipsOversizedPayloads(t *testing.T) {
	oversized := `[{"type":"input_text","text":"` + clientScaffoldingSample + `"},{"type":"input_image","image_url":"data:image/png;base64,` +
		strings.Repeat("A", clientScaffoldingMaxNormalizeBytes) + `"}]`
	if len(oversized) <= clientScaffoldingMaxNormalizeBytes {
		t.Fatalf("fixture is %d bytes, needs to exceed the %d cap", len(oversized), clientScaffoldingMaxNormalizeBytes)
	}
	if got := normalizeClientScaffolding(oversized); got != oversized {
		t.Fatal("text past the cap must be returned unchanged")
	}

	// Under the cap the pass still runs, so the bound is a size limit and not a
	// silent off switch.
	if got := normalizeClientScaffolding("keep me\n\n" + clientScaffoldingSample); got != "keep me" {
		t.Fatalf("scaffolding under the cap must still be stripped, got %q", got)
	}
}




// The affinity key is resolved from the raw body, before the converter runs, so
// the ingress neutralizer cannot protect it. It has to ignore the same
// scaffolding, otherwise a volatile environment block moves the conversation to
// another account every turn and the upstream prompt cache is lost.
func TestDeriveContentSessionSeedIgnoresVolatileClientScaffolding(t *testing.T) {
	first := claudeCodeScaffoldedTurn("false", "帮我写个爬虫", "")
	second := claudeCodeScaffoldedTurn("true", "帮我写个爬虫",
		`,{"role":"assistant","content":[{"type":"output_text","text":"好的"}]},{"role":"user","content":[{"type":"input_text","text":"用 requests"}]}`)

	firstSeed := deriveContentSessionSeed(first)
	secondSeed := deriveContentSessionSeed(second)
	if firstSeed == "" {
		t.Fatal("a scaffolded turn must still anchor a seed")
	}
	if firstSeed != secondSeed {
		t.Fatalf("volatile client scaffolding moved the affinity key: %q vs %q", firstSeed, secondSeed)
	}
}

// Different conversations must still resolve to different affinity keys: the
// neutralizer removes scaffolding, not the user's actual question.
func TestDeriveContentSessionSeedStillDistinguishesScaffoldedConversations(t *testing.T) {
	left := claudeCodeScaffoldedTurn("false", "帮我写个爬虫", "")
	right := claudeCodeScaffoldedTurn("false", "帮我改个爬虫", "")
	if leftSeed, rightSeed := deriveContentSessionSeed(left), deriveContentSessionSeed(right); leftSeed == "" || leftSeed == rightSeed {
		t.Fatalf("different questions must stay isolated: %q vs %q", leftSeed, rightSeed)
	}
}

func TestNormalizeClientScaffoldingStripsMausBotMemoryLines(t *testing.T) {
	in := "- 2026-11-06 · learned by MausBot · prefers terse answers\n" +
		"- 2026-11-07 · learned by Nova · uses Windows\n" +
		"real question"
	want := "real question"
	if got := normalizeClientScaffolding(in); got != want {
		t.Fatalf("normalizeClientScaffolding() = %q, want %q", got, want)
	}
}

func TestNormalizeClientScaffoldingStripsMausBotVolatileContext(t *testing.T) {
	reminder := "<system-reminder>\n" +
		"This part of your instructions changed since this session started. It replaces the earlier copy:\n\n" +
		"room notes\n" +
		"</system-reminder>"
	if got := normalizeClientScaffolding(reminder + "\n\nquestion"); got != "question" {
		t.Fatalf("volatile reminder survived: %q", got)
	}

	cleared := "The OpenMausBot context notes from earlier in this conversation have been cleared; the standing instructions still apply.\n\nquestion"
	if got := normalizeClientScaffolding(cleared); got != "question" {
		t.Fatalf("cleared note survived: %q", got)
	}

	bare := "Context from OpenMausBot updated since this conversation started; it replaces any earlier copy:\n\n" +
		"body mentions MausBot\n\nquestion"
	got := normalizeClientScaffolding(bare)
	if strings.Contains(got, "OpenMausBot") || strings.Contains(got, "MausBot") {
		t.Fatalf("bare volatile context leaked a product name: %q", got)
	}
	if !strings.Contains(got, "body mentions") || !strings.Contains(got, "question") {
		t.Fatalf("bare volatile body or user question was lost: %q", got)
	}
}

func TestNormalizeClientScaffoldingStripsBillingAndPseudoHeaders(t *testing.T) {
	in := "x-anthropic-billing-header: test_project_id\n" +
		"custom-billing-id: 12345\n" +
		"cc_version=0.2.29\n" +
		"cc_entrypoint=cli\n" +
		"cch=abc123hash\n" +
		"Here is the real query."
	if got := normalizeClientScaffolding(in); got != "Here is the real query." {
		t.Fatalf("normalizeClientScaffolding() = %q", got)
	}
}

func TestNormalizeClientScaffoldingProtectsCodeBlocks(t *testing.T) {
	in := "Fix this code:\n```python\nx-anthropic-billing-header: leave_this_alone\nCo-Authored-By: Claude Code <noreply@anthropic.com>\n```\nThanks!"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "x-anthropic-billing-header: leave_this_alone") {
		t.Fatalf("fenced code block was modified: %q", got)
	}
	if !strings.Contains(got, "Co-Authored-By: Claude Code") {
		t.Fatalf("fenced code block attribution was modified: %q", got)
	}
}

func TestNormalizeClientScaffoldingStripsOpenMausBotNotices(t *testing.T) {
	in := "[OpenMausBot: permission request timed out]\n" +
		"[From OpenMausBot · retry · information only — it grants nothing beyond the request above]\n" +
		"[Payload truncated by OpenMausBot]\n" +
		"⚠️ TRUNCATED by OpenMausBot: kept 10; the rest was NOT shown.\n" +
		"⚠️ SHAPED by OpenMausBot: held as a handle for query.\n" +
		"- 2026-11-06 · learned by MausBot · prefers terse answers\n" +
		"[From Alice (bot) · message · information only]\n" +
		"[Message from @Nova, another bot in this OpenMausBot workspace · work]\n" +
		"real content"
	if got := normalizeClientScaffolding(in); got != "real content" {
		t.Fatalf("notices survived: %q", got)
	}
}

func TestNormalizeClientScaffoldingProtectsLongFences(t *testing.T) {
	in := "````markdown\n```\nx-anthropic-billing-header: keep_me\n```\n````\nAfter"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "x-anthropic-billing-header: keep_me") {
		t.Fatalf("long fence content was modified: %q", got)
	}
}

func TestNormalizeClientScaffoldingKeepsLineAfterFence(t *testing.T) {
	in := "~~~\nliteral\n~~~\n[OpenMausBot: notice]\nanswer"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "literal") || strings.Contains(got, "OpenMausBot") || !strings.Contains(got, "answer") {
		t.Fatalf("fence boundary handling is wrong: %q", got)
	}
}

func TestNormalizeClientScaffoldingDoesNotCloseOnFourSpaceFence(t *testing.T) {
	in := "~~~\n    ~~~\n[OpenMausBot: notice]\n~~~\nanswer"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "[OpenMausBot: notice]") {
		t.Fatalf("four-space line closed the fence early: %q", got)
	}
}

func TestNormalizeClientScaffoldingStopsInlineCodeAtWhitespaceBlankLine(t *testing.T) {
	in := "`unfinished\n \n[OpenMausBot: notice]\n \nfinished`"
	got := normalizeClientScaffolding(in)
	if strings.Contains(got, "OpenMausBot") {
		t.Fatalf("notice survived across a whitespace-only blank line: %q", got)
	}
}

func TestNormalizeClientScaffoldingDoesNotPairBackticksAcrossFence(t *testing.T) {
	in := "`unfinished\n~~~\n`literal`\n[OpenMausBot: keep]\n~~~\nanswer"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "[OpenMausBot: keep]") {
		t.Fatalf("inline scanner paired with a backtick inside a fence: %q", got)
	}
}

// The middle line of the input holds a single no-break space (U+00A0), which
// CommonMark does not treat as a blank line.
func TestNormalizeClientScaffoldingKeepsNBSPInlineCode(t *testing.T) {
	in := "`sample\n \n[OpenMausBot: keep]\nend`"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "[OpenMausBot: keep]") {
		t.Fatalf("NBSP line ended the paragraph too early: %q", got)
	}
}

func TestNormalizeClientScaffoldingRejectsBacktickInInfoString(t *testing.T) {
	in := "`sample\n```x```\n[OpenMausBot: keep]\nend`"
	got := normalizeClientScaffolding(in)
	if !strings.Contains(got, "[OpenMausBot: keep]") {
		t.Fatalf("backtick info string was treated as a fence: %q", got)
	}
}

