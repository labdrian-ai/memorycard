// Package cli implements the memorycard command line: the MCP server entry
// point plus the diagnostics and manual commands.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/importer"
	"github.com/labdrian-ai/memorycard/internal/mcpserver"
	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/project"
	"github.com/labdrian-ai/memorycard/internal/render"
	"github.com/labdrian-ai/memorycard/internal/store"
)

var usage = fmt.Sprintf(usageText, memory.NearDuplicateCosine)

const usageText = `usage: memorycard <command> [flags]

commands:
  mcp                      serve the MCP tools over stdio
  save   --title T --body B [--type X] [--topic K] [--scope S] [--supersedes ID]
         [--defer-embed]
                           save a memory (--body - reads stdin); --defer-embed
                           skips embedding; run embed to index it later
  search [--type X] [--k N] [--titles] [--all] [--project P]
         [--since YYYY-MM-DD] [--until YYYY-MM-DD] <query>
                           find memories by meaning; --all includes superseded
                           and archived ones, --project "" searches every project;
                           --since/--until keep memories created in that UTC day
                           range (both inclusive) and let keyword search return
                           session summaries, as --type session_summary does
  get    [--history] <id>  print one memory; --history adds its earlier versions
  list   --topic-prefix P [--topic-prefix P2 ...] [--project NAME] [--json]
                           list the active memories of a project whose topic key
                           starts with any prefix (literal match); ordered by
                           document key (a part <key>/part-N counts as <key>),
                           then part number, then id; read-only: no use count
                           is recorded; a memory saved in parts is listed as
                           its parts; text is one "#id topic: title" line each,
                           --json prints {"project", "memories": [{id,
                           topic_key, scope, title, body}]} with memories [] when none
                           match
  resolve --source S --key K [--key K2 ...] [--json]
                           print the memory each import key became, from the
                           import map: the key's part-1 memory (an Engram
                           observation id with --source engram); a key never
                           imported is reported "unknown", not an error; text
                           is one "<S>:<K> #id" or "<S>:<K> unknown" line per
                           key in the order given, --json prints {"source",
                           "ids": [{key, memory_id}]} with memory_id null for
                           an unknown key; read-only
  usage  [--project P] [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--limit N]
                           summarise the log of searches, contexts, gets and abouts:
                           events per tool, times each memory was returned or
                           opened, and the active learnings no search returned in
                           the period; --project "" covers every project, each
                           list shows N lines (default 20, 0 for all); read-only
  duplicates [--project P] [--min C] [--limit N]
                           group the near-duplicate learnings of a project: each
                           repeat has a cosine of C or more (default %g) to the
                           older learning its group starts with; --project ""
                           covers every project, N groups are shown (default 20,
                           0 for all); read-only, needs the embedder's model,
                           never calls it
  names  [--project P]     count the names the active memories of a project hold
                           (code in backticks and identifiers, in the title, the
                           first 1500 characters of the body, and the topic key),
                           and the pairs of memories each candidate link rule
                           gives, then those of the decided rule: its linked
                           pairs and its groups (memories that are all linked
                           to each other); counts only, never memory text;
                           session summaries are left out; --project ""
                           covers every project; read-only
  about  [--project P] [<text>]
                           print the memories whose title holds a name of the
                           text (the arguments, or stdin when there are none;
                           a name is code in backticks or an identifier, as in
                           names): "#id type: title" lines, a title on one
                           line, the memory with the most of the text's names
                           first, ties newest first, at most 10; session
                           summaries, archived and
                           superseded memories and other projects are left out;
                           nothing printed and exit 0 when none matches, empty
                           text exits 2; --project "" covers every project;
                           logs one about event, never calls the embedder
  review [--project P] [--name N] [--limit N]
                           list the groups of linked memories of a project
                           (all linked to each other; see names), most members
                           first, each with the names all its members hold;
                           with the embedder configured each member shows its
                           highest cosine to another member of its group, the
                           pairs most likely to repeat each other first;
                           memories with no name are listed apart; N groups
                           and N of those are shown (default 20, 0 for all);
                           --name N lists the memories that hold the name N
                           (needs one project); --project "" covers every
                           project; read-only, never calls the embedder
  context [--project P] [--query Q | <query>]
                           print the project digest: pinned, up to 3 stale
                           decisions, then recent memories, one line per
                           document; session summaries and sdd/ odd/ project/
                           mirrors one line each; a query appends its top 5 hits
  capture                  read text on stdin and save each numbered item of its
                           "## Key Learnings" block as a memory (type learning,
                           topic learning/<hash>);
                           items under 60 characters or with a probe marker are
                           skipped; with the embedder on, so is an item an
                           active memory of the project already says (cosine
                           0.89 or above and no new number), which is logged;
                           no block or no items saves nothing;
                           --transcript FILE files them under the repository
                           the subagent's transcript names most;
                           it then embeds pending memories in what is left of
                           the 10 s it waits for the embedder;
                           --from claude-subagent reads a SubagentStop or
                           PostToolUse(SubagentHandback) hook event instead
                           and always exits 0
  session ingest --from claude-postcompact
                           read a PostCompact hook event on stdin and keep one
                           session_summary memory per session (topic_key
                           session/<id>, updated on each compaction): the
                           request, errors, problem solving, pending and current
                           work sections plus a trimmed list of user messages,
                           secrets redacted, saved, then its first window
                           embedded (a failure leaves it saved without a
                           vector) and pending memories after it, 10 s at most
                           in all; a subagent event (agent_id) is ignored;
                           prints nothing and exits 0 even on bad input (reason
                           on stderr)
  project                print the project the other commands resolve
  stats                    counts and embedding backlog
  embed  [--limit N]       embed what is pending, N memories per batch: first the
                           first window of every memory that has no vector yet,
                           then the further chunks, so that in the end
                           long memories get one vector per chunk (windows of
                           1500 characters with 200 of overlap, each with the
                           title)
  import engram <path>     copy an Engram database in (read-only, resumable)
  version                  print the build version
  help

environment:
  MEMORYCARD_DB            database path (default ~/.memorycard/memory.db)
  MEMORYCARD_PROJECT       default project; otherwise a .memorycard file in the
                           directory or above, the git remote name, the git root
                           name, then the directory name
  MEMORYCARD_EMBED         "off" disables the embedder (text search only)
  MEMORYCARD_OLLAMA_URL    ollama address (default http://localhost:11434)
  MEMORYCARD_EMBED_MODEL   embedding model (default bge-m3)
  MEMORYCARD_SEARCH        "dense" ranks by meaning only (default "hybrid":
                           meaning boosted by the query's keywords)
`

type app struct {
	in     io.Reader
	out    io.Writer
	err    io.Writer
	getenv func(string) string
}

// Run executes one command and returns the process exit code: 0 success,
// 1 operation failed, 2 bad usage.
func Run(args []string, in io.Reader, out, errOut io.Writer, getenv func(string) string) int {
	a := &app{in: in, out: out, err: errOut, getenv: getenv}
	if len(args) == 0 {
		fmt.Fprint(errOut, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	if cmd == "capture" && hasFromFlag(rest) {
		return a.captureFrom(rest) // a hook: opens the store itself, so a failure there exits 0
	}
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	case "version", "--version":
		fmt.Fprintf(out, "memorycard %s\n", mcpserver.Version)
		return 0
	case "project":
		fmt.Fprintln(out, a.project())
		return 0
	case "session":
		return a.session(rest)
	case "mcp", "save", "search", "get", "list", "resolve", "context", "usage", "duplicates", "names", "about", "review", "stats", "embed", "import", "capture":
	default:
		fmt.Fprintf(errOut, "unknown command %q\n%s", cmd, usage)
		return 2
	}

	svc, emb, closeDB, err := a.open()
	if err != nil {
		fmt.Fprintln(errOut, "error:", err)
		return 1
	}
	defer closeDB()

	ctx := context.Background()
	switch cmd {
	case "mcp":
		return a.fail(mcpserver.New(svc, a.project()).Run(ctx, &mcp.StdioTransport{}))
	case "save":
		return a.save(ctx, svc, rest)
	case "capture":
		return a.capture(ctx, svc, rest)
	case "search":
		return a.search(ctx, svc, rest)
	case "get":
		return a.get(ctx, svc, rest)
	case "list":
		return a.list(ctx, svc, rest)
	case "resolve":
		return a.resolve(ctx, svc, rest)
	case "context":
		return a.context(ctx, svc, rest)
	case "usage":
		return a.usageReport(ctx, svc, rest)
	case "duplicates":
		return a.duplicates(ctx, svc, rest)
	case "names":
		return a.names(ctx, svc, rest)
	case "about":
		return a.about(ctx, svc, rest)
	case "review":
		return a.review(ctx, svc, rest)
	case "stats":
		return a.stats(ctx, svc, emb)
	case "import":
		return a.importCmd(ctx, svc, rest)
	default: // embed
		return a.embed(ctx, svc, emb, rest)
	}
}

func (a *app) fail(err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(a.err, "error:", err)
	return 1
}

func (a *app) project() string {
	wd, err := os.Getwd()
	if err != nil {
		return a.getenv("MEMORYCARD_PROJECT")
	}
	return project.ResolveMain(wd, a.getenv("MEMORYCARD_PROJECT"))
}

func (a *app) dbPath() string {
	if p := a.getenv("MEMORYCARD_DB"); p != "" {
		return p
	}
	return filepath.Join(a.getenv("HOME"), ".memorycard", "memory.db")
}

// open returns the service, the embedder (nil when off) and a closer.
func (a *app) open() (*memory.Service, embed.Embedder, func(), error) {
	path := a.dbPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, nil, nil, err
	}
	db, err := store.Open(path)
	if err != nil {
		return nil, nil, nil, err
	}
	svc := memory.New(db)
	emb := embed.FromEnv(a.getenv)
	if emb != nil {
		svc.SetEmbedder(emb)
	}
	svc.SetHybrid(a.getenv("MEMORYCARD_SEARCH") != "dense")
	return svc, emb, func() { db.Close() }, nil
}

func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.err)
	return fs
}

func (a *app) save(ctx context.Context, svc *memory.Service, args []string) int {
	fs := a.flags("save")
	in := memory.SaveInput{Project: a.project()}
	fs.StringVar(&in.Title, "title", "", "title")
	fs.StringVar(&in.Body, "body", "", "body, or - for stdin")
	fs.StringVar(&in.Type, "type", "", "type")
	fs.StringVar(&in.TopicKey, "topic", "", "topic key")
	fs.StringVar(&in.Scope, "scope", "", "scope")
	fs.StringVar(&in.Project, "project", in.Project, "project")
	fs.Int64Var(&in.Supersedes, "supersedes", 0, "id this replaces")
	fs.BoolVar(&in.DeferEmbed, "defer-embed", false, "skip embedding now; run embed to index it later")
	if fs.Parse(args) != nil {
		return 2
	}
	if in.Body == "-" {
		b, err := io.ReadAll(a.in)
		if err != nil {
			return a.fail(err)
		}
		in.Body = string(b)
	}
	r, err := svc.Save(ctx, in)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Save(r))
	return 0
}

func (a *app) search(ctx context.Context, svc *memory.Service, args []string) int {
	fs := a.flags("search")
	in := memory.SearchInput{Project: a.project()}
	var titles bool
	fs.StringVar(&in.Type, "type", "", "type filter")
	fs.IntVar(&in.K, "k", 0, "results")
	fs.BoolVar(&titles, "titles", false, "titles only, no excerpt")
	fs.BoolVar(&in.IncludeOld, "all", false, "include superseded and archived")
	fs.StringVar(&in.Project, "project", in.Project, "project")
	fs.StringVar(&in.Since, "since", "", "first UTC day, YYYY-MM-DD")
	fs.StringVar(&in.Until, "until", "", "last UTC day, YYYY-MM-DD")
	if fs.Parse(args) != nil {
		return 2
	}
	in.Query = strings.Join(fs.Args(), " ")
	if titles {
		in.Detail = memory.DetailTitle
	}
	r, err := svc.Search(ctx, in)
	var de *memory.DateError
	if errors.As(err, &de) {
		fmt.Fprintf(a.err, "invalid --%s date %q (want YYYY-MM-DD)\n", de.Field, de.Value)
		return 2
	}
	if err != nil {
		return a.fail(err)
	}
	a.record(ctx, svc, memory.Event{Tool: memory.EventSearch, Project: in.Project, Query: in.Query, IDs: r.IDs()})
	fmt.Fprint(a.out, render.Search(r))
	return 0
}

// record writes an event to the usage log. A failed write is reported on
// stderr and never fails the command.
func (a *app) record(ctx context.Context, svc *memory.Service, e memory.Event) {
	if err := svc.LogEvent(ctx, e); err != nil {
		fmt.Fprintln(a.err, "memorycard: usage log:", err)
	}
}

// repeatedFlag collects every value of a repeatable flag (--topic-prefix,
// --key).
type repeatedFlag []string

func (p *repeatedFlag) String() string     { return strings.Join(*p, ",") }
func (p *repeatedFlag) Set(v string) error { *p = append(*p, v); return nil }

func (a *app) list(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard list --topic-prefix P [--topic-prefix P2 ...] [--project NAME] [--json]"
	fs := a.flags("list")
	var prefixes repeatedFlag
	var asJSON bool
	project := a.project()
	fs.Var(&prefixes, "topic-prefix", "topic key prefix, repeatable")
	fs.StringVar(&project, "project", project, "project")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	ms, err := svc.List(ctx, memory.ListInput{Project: project, TopicPrefixes: prefixes})
	if errors.Is(err, memory.ErrListInput) {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	if err != nil {
		return a.fail(err)
	}
	if !asJSON {
		fmt.Fprint(a.out, render.List(ms))
		return 0
	}
	s, err := render.ListJSON(project, ms)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, s)
	return 0
}

func (a *app) resolve(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard resolve --source S --key K [--key K2 ...] [--json]"
	fs := a.flags("resolve")
	var keys repeatedFlag
	var source string
	var asJSON bool
	fs.StringVar(&source, "source", "", "import source, for example engram")
	fs.Var(&keys, "key", "source key to resolve, repeatable")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	rs, err := svc.Resolve(ctx, memory.ResolveInput{Source: source, Keys: keys})
	if errors.Is(err, memory.ErrResolveInput) {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	if err != nil {
		return a.fail(err)
	}
	if !asJSON {
		fmt.Fprint(a.out, render.Resolve(source, rs))
		return 0
	}
	s, err := render.ResolveJSON(source, rs)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, s)
	return 0
}

func (a *app) get(ctx context.Context, svc *memory.Service, args []string) int {
	// Scanned by hand rather than with the flag package so --history may
	// follow the id and anything else, "-1" included, still reads as the id.
	history := false
	var rest []string
	for _, arg := range args {
		if arg == "--history" || arg == "-history" {
			history = true
			continue
		}
		rest = append(rest, arg)
	}
	if len(rest) != 1 {
		fmt.Fprintln(a.err, "usage: memorycard get [--history] <id>")
		return 2
	}
	id, err := strconv.ParseInt(rest[0], 10, 64)
	if err != nil {
		fmt.Fprintf(a.err, "id must be a number, got %q\n", rest[0])
		return 2
	}
	m, err := svc.Get(ctx, id)
	if errors.Is(err, memory.ErrNotFound) {
		return a.fail(fmt.Errorf("memory #%d: %w", id, err))
	}
	if err != nil {
		return a.fail(err)
	}
	a.record(ctx, svc, memory.Event{Tool: memory.EventGet, Project: m.Project, IDs: []int64{m.ID}})
	fmt.Fprint(a.out, render.Memory(m, history, "--history"))
	return 0
}

func (a *app) context(ctx context.Context, svc *memory.Service, args []string) int {
	fs := a.flags("context")
	proj := fs.String("project", a.project(), "project")
	query := fs.String("query", "", "task or question: append its top search hits")
	if fs.Parse(args) != nil {
		return 2
	}
	if *query == "" {
		*query = strings.Join(fs.Args(), " ")
	}
	d, err := mcpserver.DigestText(ctx, svc, *proj, *query)
	if err != nil {
		return a.fail(err)
	}
	a.record(ctx, svc, d.Event(*proj, *query))
	fmt.Fprint(a.out, d.Text)
	return 0
}

func (a *app) usageReport(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard usage [--project P] [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--limit N]"
	fs := a.flags("usage")
	in := memory.UsageInput{Project: a.project()}
	fs.StringVar(&in.Project, "project", in.Project, "project")
	fs.StringVar(&in.Since, "since", "", "first UTC day, YYYY-MM-DD")
	fs.StringVar(&in.Until, "until", "", "last UTC day, YYYY-MM-DD")
	limit := fs.Int("limit", 20, "lines per list, 0 for all")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 || *limit < 0 {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	r, err := svc.Usage(ctx, in)
	var de *memory.DateError
	if errors.As(err, &de) {
		fmt.Fprintf(a.err, "invalid --%s date %q (want YYYY-MM-DD)\n", de.Field, de.Value)
		return 2
	}
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Usage(in.Project, r, *limit))
	return 0
}

func (a *app) duplicates(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard duplicates [--project P] [--min C] [--limit N]"
	fs := a.flags("duplicates")
	in := memory.DuplicatesInput{Project: a.project()}
	fs.StringVar(&in.Project, "project", in.Project, "project")
	fs.Float64Var(&in.Min, "min", memory.NearDuplicateCosine, "cosine from which a learning repeats an older one")
	limit := fs.Int("limit", 20, "groups shown, 0 for all")
	if fs.Parse(args) != nil {
		return 2
	}
	// Written to reject NaN too.
	if fs.NArg() > 0 || *limit < 0 || !(in.Min > 0 && in.Min <= 1) {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	r, err := svc.Duplicates(ctx, in)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Duplicates(in.Project, in.Min, r, *limit))
	return 0
}

func (a *app) names(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard names [--project P]"
	fs := a.flags("names")
	in := memory.NamesInput{Project: a.project()}
	fs.StringVar(&in.Project, "project", in.Project, "project")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	r, err := svc.Names(ctx, in)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Names(in.Project, r))
	return 0
}

func (a *app) stats(ctx context.Context, svc *memory.Service, emb embed.Embedder) int {
	st, err := svc.Stats(ctx)
	if err != nil {
		return a.fail(err)
	}
	model := "off"
	if emb != nil {
		model = emb.Model()
	}
	fmt.Fprintf(a.out, "db: %s\nmemories: %d\nactive: %d\nsuperseded: %d\narchived: %d\nwithout embedding: %d\nembedder: %s\n",
		a.dbPath(), st.Total, st.Active, st.Superseded, st.Archived, st.WithoutEmbedding, model)
	return 0
}

func (a *app) embed(ctx context.Context, svc *memory.Service, emb embed.Embedder, args []string) int {
	if emb == nil {
		return a.fail(errors.New("the embedder is off (MEMORYCARD_EMBED=off)"))
	}
	fs := a.flags("embed")
	limit := fs.Int("limit", 8, "memories per embedder request (large notes time out in bigger batches)")
	if fs.Parse(args) != nil {
		return 2
	}
	// A long memory comes back twice, for its first window and for the further
	// chunks, and is counted once.
	seen := map[int64]bool{}
	for batch := 1; ; batch++ {
		ids, err := svc.EmbedPendingIDs(ctx, *limit)
		for _, id := range ids {
			seen[id] = true
		}
		if err != nil {
			fmt.Fprintf(a.out, "embedded %d\n", len(seen))
			return a.fail(err)
		}
		if len(ids) == 0 {
			break
		}
		fmt.Fprintf(a.err, "  embedded %d so far (batch %d)\n", len(seen), batch)
	}
	fmt.Fprintf(a.out, "embedded %d\n", len(seen))
	return 0
}

func (a *app) importCmd(ctx context.Context, svc *memory.Service, args []string) int {
	if len(args) != 2 || args[0] != "engram" {
		fmt.Fprintln(a.err, "usage: memorycard import engram <path-to-engram.db>")
		return 2
	}
	res, err := importer.FromEngram(ctx, svc, args[1], func(done, total int) {
		fmt.Fprintf(a.err, "  %d/%d\n", done, total)
	})
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.out, "imported: %d\nalready imported: %d\nmerged duplicates: %d\nempty after redaction: %d\n"+
		"chunked: %d records into %d parts\nsuperseded links: %d (skipped %d)\n"+
		"skipped deleted: %d\narchived deleted: %d\nrelations not imported: %d\nunparsable timestamps: %d\n",
		res.Imported, res.AlreadyImported, res.Duplicates, res.Empty, res.Chunked, res.Parts,
		res.Linked, res.LinksSkipped, res.SkippedDeleted, res.ArchivedDeleted, res.UnusedRelations, res.BadTimestamps)
	st, err := svc.Stats(ctx)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.out, "without embedding: %d (run `memorycard embed` to index them)\n", st.WithoutEmbedding)
	return 0
}
