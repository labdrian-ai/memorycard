package cli

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/redaction"
	"github.com/labdrian-ai/memorycard/internal/render"
)

const (
	// captureTitleRunes caps a capture title; a longer first sentence is cut
	// at the last word boundary within it.
	captureTitleRunes = 100
	// captureMinRunes is the shortest item worth keeping: shorter ones are
	// fragments without enough context to be found or trusted later.
	captureMinRunes = 60
)

// captureEmbedTimeout bounds how long capture and session ingest wait for the
// embedder. capture saves nothing before it answers, and the hook that runs it
// kills it after 20 s, so the wait has to end well before that. A variable so
// tests can shorten it.
var captureEmbedTimeout = 10 * time.Second

// Reasons capture gives for not saving an item.
const (
	skipShort     = "too short"
	skipProbe     = "probe marker"
	skipDuplicate = "duplicate"
	skipNear      = "near-duplicate"
)

var (
	learningsHeading = regexp.MustCompile(`(?i)^#{1,6}\s+key learnings\s*:?\s*$`)
	numberedItem     = regexp.MustCompile(`^(\s*)\d+[.)]\s+(.*\S)\s*$`)
	bulletItem       = regexp.MustCompile(`^(\s*)[-*•]\s+(.*\S)\s*$`)
	// thematicBreak is a Markdown rule whose marks are also bullets: "* * *".
	thematicBreak = regexp.MustCompile(`^(\s*)(?:(?:-\s*){3,}|(?:\*\s*){3,})$`)
	// probeMarker matches the tokens hook and pipeline checks write on
	// purpose, such as codexprobe1730, probe42 or PROBE-42: a word ending in
	// "probe" followed by digits, with an optional - or _ between.
	probeMarker = regexp.MustCompile(`(?i)\b[a-z]*probe[-_]?\d+\b`)
	// sentenceEnd is the end of a sentence: a stop, question or exclamation
	// mark followed by white space.
	sentenceEnd = regexp.MustCompile(`[.!?]\s`)
)

// keyLearnings returns the numbered and bulleted items of every
// "## Key Learnings" block in text. A block ends at the next heading; an item
// continues over the non-blank lines that follow it. A bullet opens an item
// only when it is indented no more than the first item of its block, and that
// first item is a bullet, or the last item is, or no item is open: any other is
// detail of an item. A thematic break no deeper than the first
// item ends the item before it. A private block
// over several lines is redacted before the split.
func keyLearnings(text string) []string {
	var items []string
	in, open := false, false
	lastBullet := false
	indent, bullets := -1, false // of the block's first item; -1 before it
	add := func(item, space string, bullet bool) {
		if indent < 0 {
			indent, bullets = len(space), bullet
		}
		items = append(items, item)
		open, lastBullet = true, bullet
	}
	for _, line := range strings.Split(redaction.PrivateMultiline(text), "\n") {
		line = strings.TrimRight(line, "\r")
		num, bul := numberedItem.FindStringSubmatch(line), bulletItem.FindStringSubmatch(line)
		rule := thematicBreak.FindStringSubmatch(line)
		switch {
		case learningsHeading.MatchString(strings.TrimSpace(line)):
			in, open, indent = true, false, -1
		case !in:
		case strings.HasPrefix(strings.TrimSpace(line), "#"):
			in, open = false, false
		case rule != nil && (indent < 0 || len(rule[1]) <= indent):
			open = false
		case num != nil:
			add(num[2], num[1], false)
		case bul != nil && (indent < 0 || len(bul[1]) <= indent && (bullets || lastBullet || !open)):
			add(bul[2], bul[1], true)
		case strings.TrimSpace(line) == "":
			open = false
		case open:
			items[len(items)-1] += " " + strings.TrimSpace(line)
		}
	}
	return items
}

// hasLearningsHeading reports whether text opens a Key Learnings block.
func hasLearningsHeading(text string) bool {
	return slices.ContainsFunc(strings.Split(text, "\n"), func(line string) bool {
		return learningsHeading.MatchString(strings.TrimSpace(line))
	})
}

// learningTopic is the curated topic of a captured learning: learning/ and the first 16 hex digits of the
// content hash the store deduplicates by. Each learning gets its own key (a shared one would overwrite one
// learning with the next), the same learning gets the same key whatever its case or spacing, and the
// learning/ family is curated, so promotion to the vault can take it.
func learningTopic(title, item string) string {
	return "learning/" + memory.ContentHash(title, item)[:16]
}

// captureTitle is the item's first sentence without its final stop, with its
// <private> blocks redacted. A first sentence over captureTitleRunes is cut at
// the last space within the limit and marked with "...".
func captureTitle(item string) string {
	// Private blocks go before the cut: a block the cut splits loses its
	// closing tag, and Save would no longer recognise it.
	item = redaction.Private(item)
	first := item
	if loc := sentenceEnd.FindStringIndex(item); loc != nil {
		first = item[:loc[0]+1]
	}
	// A first sentence that is empty, or only a private block, would leave
	// Save no title: the title is then the whole item, cut below.
	if first = strings.TrimSuffix(strings.TrimSpace(first), "."); redaction.Blank(first) {
		first = strings.TrimSuffix(strings.TrimSpace(item), ".")
	}
	if utf8.RuneCountInString(first) <= captureTitleRunes {
		return first
	}
	r := []rune(first)[:captureTitleRunes+1]
	cut := string(r)
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	} else {
		cut = string(r[:captureTitleRunes])
	}
	return strings.TrimRight(cut, " ,;:") + "..."
}

// skipReason says why item is not worth saving, or "" to save it.
func skipReason(item string) string {
	switch {
	case utf8.RuneCountInString(item) < captureMinRunes:
		return skipShort
	case probeMarker.MatchString(item):
		return skipProbe
	}
	return ""
}

// capture saves each Key Learnings item read from stdin as one memory, through
// the same Save every other command uses, so redaction, caps and dedup by
// content are the save's own. Short items and probe markers are skipped. The
// items are embedded together before they are saved, so that one an active
// memory of the project already says is skipped, named and logged. An item with
// no vector, because there is no embedder, it failed or captureEmbedTimeout ran
// out, is skipped only when its content is identical. An item
// Save rejects is named on stderr and the ones after it are still saved; the
// exit code is then 1. A last line counts what was saved, skipped, and why,
// and what failed. In what is left of that time it
// then catches up memories that have no vector.
//
// With --transcript, the memories go to the project of the repository the
// subagent's transcript names most, when that is not the working directory's
// repository: a subagent started here may have worked in another repo.
func (a *app) capture(ctx context.Context, svc *memory.Service, args []string) int {
	fs := a.flags("capture")
	transcript := fs.String("transcript", "", "subagent transcript: file under the project of the repository it worked in")
	if fs.Parse(args) != nil {
		return 2
	}
	b, err := io.ReadAll(a.in)
	if err != nil {
		return a.fail(err)
	}
	items := keyLearnings(string(b))
	if len(items) == 0 {
		if hasLearningsHeading(string(b)) {
			fmt.Fprintln(a.err, "capture: the Key Learnings block has no numbered or bulleted items")
		}
		return 0
	}
	return a.saveLearnings(ctx, svc, items, a.captureProject(*transcript))
}

// saveLearnings saves items as learnings of proj, embeds them together and
// prints each result and the counts line.
func (a *app) saveLearnings(ctx context.Context, svc *memory.Service, items []string, proj string) int {
	skipped := map[string]int{}
	// Output keeps item order. A save result is rendered only after the batch
	// embed has set its duplicate hint and neighbours.
	type line struct {
		text string
		res  *memory.SaveResult
	}
	var lines []line
	var results []*memory.SaveResult
	var inputs []memory.SaveInput // of the items worth saving, in order
	for _, item := range items {
		if skipReason(item) != "" {
			continue
		}
		title := captureTitle(item)
		inputs = append(inputs, memory.SaveInput{
			Project: proj, Scope: "project", Type: "learning",
			Title: title, Body: item, TopicKey: learningTopic(title, item),
			KeepExisting: true, DeferEmbed: true, SkipNearDuplicate: true,
		})
	}
	embedCtx, cancel := context.WithTimeout(ctx, captureEmbedTimeout)
	defer cancel()
	gateErr := svc.EmbedInputs(embedCtx, inputs)
	nSaved, nFailed := 0, 0
	for _, item := range items {
		title := captureTitle(item)
		if why := skipReason(item); why != "" {
			skipped[why]++
			lines = append(lines, line{text: fmt.Sprintf("skipped (%s): %s\n", why, title)})
			continue
		}
		in := inputs[0]
		inputs = inputs[1:]
		r, err := svc.Save(ctx, in)
		if err == nil && r.Action == memory.ActionNearDuplicate {
			// The log row is the only copy of a skipped item, so when it
			// cannot be written the item is saved instead.
			logErr := svc.LogEvent(ctx, memory.Event{Tool: memory.EventCapture, Project: proj, Query: item,
				IDs: []int64{r.ID}, Score: &r.Hint.Score})
			if logErr == nil {
				skipped[skipNear]++
				lines = append(lines, line{text: fmt.Sprintf("skipped (near-duplicate of #%d): %s\n", r.ID, title)})
				continue
			}
			fmt.Fprintln(a.err, "memorycard: usage log:", logErr)
			in.SkipNearDuplicate = false
			r, err = svc.Save(ctx, in)
		}
		if err != nil {
			fmt.Fprintf(a.err, "not saved: %s: %v\n", title, err)
			nFailed++
			continue
		}
		lines = append(lines, line{res: &r})
		results = append(results, &r)
		switch r.Action {
		case memory.ActionCreated, memory.ActionUpdated:
			nSaved++
		default:
			skipped[skipDuplicate]++
		}
	}
	// Embeds whatever EmbedInputs did not, under the same deadline.
	embedErr := svc.FinishDeferred(embedCtx, results)
	for _, l := range lines {
		if l.res != nil {
			fmt.Fprint(a.out, render.Save(*l.res))
		} else {
			fmt.Fprint(a.out, l.text)
		}
	}
	if gateErr != nil {
		fmt.Fprintf(a.out, "warning: near-duplicate check skipped: %v\n", gateErr)
	}
	if embedErr != nil {
		fmt.Fprintf(a.out, "warning: embedding pending: %v\n", embedErr)
	} else if reason := svc.EmbedderError(); reason != nil && nSaved > 0 {
		fmt.Fprintf(a.out, "warning: embedding pending: %v\n", reason)
	}
	failed := ""
	if nFailed > 0 {
		failed = fmt.Sprintf(", %d failed", nFailed)
	}
	fmt.Fprintf(a.out, "captured: %d saved, %d skipped%s%s\n", nSaved,
		len(items)-nSaved-nFailed, skipDetail(skipped), failed)
	if gateErr == nil && embedErr == nil {
		catchUp(embedCtx, svc)
	}
	if nFailed > 0 {
		return 1
	}
	return 0
}

// catchUp spends what is left of ctx on memories that were saved without a
// vector. Its error is dropped: running out of time is how it normally ends,
// and what is left stays pending, which stats counts.
func catchUp(ctx context.Context, svc *memory.Service) {
	_, _ = svc.CatchUp(ctx)
}

// skipDetail lists the skip reasons with their counts, in a fixed order.
func skipDetail(skipped map[string]int) string {
	var parts []string
	for _, why := range []string{skipShort, skipProbe, skipDuplicate, skipNear} {
		if n := skipped[why]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, why))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}
