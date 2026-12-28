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
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/importer"
	"github.com/labdrian-ai/memorycard/internal/mcpserver"
	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/project"
	"github.com/labdrian-ai/memorycard/internal/render"
	"github.com/labdrian-ai/memorycard/internal/store"
)

var usage = fmt.Sprintf(usageText,
	memory.ThresholdsFor("bge-m3").NearDuplicate,
	memory.ThresholdsFor("openai:text-embedding-3-small").NearDuplicate)

const usageText = `usage: memorycard <command> [flags]

commands:
  mcp                      serve the MCP tools over stdio
  save   --title T --body B [--type X] [--topic K] [--scope S] [--supersedes ID]
         [--defer-embed]
                           save a memory (--body - reads stdin); --defer-embed
                           skips embedding; run embed to index it later;
                           repeating a superseded memory stores nothing and
                           names what replaced it: pass that id as --supersedes
                           to go back to the earlier content; --supersedes
                           with any part of a document retires all its parts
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
                           opened, the active learnings no search returned in
                           the period, and the learnings capture skipped, with
                           credentials redacted; --project "" covers every
                           project, each list shows N lines (default 20, 0 for
                           all); read-only
  duplicates [--project P] [--min C] [--limit N]
                           group the near-duplicate learnings of a project: each
                           repeat has a cosine of C or more to the older learning
                           its group starts with (default %g with bge-m3, %g with
                           text-embedding-3-small, as measured; another model
                           needs --min); --project "" covers every project, N
                           groups are shown (default 20, 0 for all); read-only,
                           needs the embedder's model, never calls it
  repeats [--project P] [--limit N]
                           list the question topics of a project, largest first:
                           a question is a search, or a context with a query;
                           two questions of a project are linked when they share
                           2 words and at least 0.4 of the shorter one's (lower
                           case, accents and a final s dropped, common words of
                           English and Spanish left out), and linked questions
                           are joined in chains; a topic has 3 or more questions
                           on 2 or more UTC days and is of one project; it has
                           an id (q and its oldest question's), the words most
                           of its questions share, the questions, and the active
                           memories they returned, most first (the digest lines
                           of a context are not counted); --project "" covers
                           every project, N topics are shown (default 20, 0 for
                           all); then the fact topics: the active learnings of
                           a project whose titles share 3 words and at least
                           0.5 of the shorter title's, every one linked to
                           every other, plus the learnings capture skipped as
                           repeats of them (each counts for the memory it
                           repeated, none links); a fact topic has 3 or more
                           times (memories and skips) on 2 or more UTC days, an
                           id (f and its oldest memory's), its memories and its
                           skips, most times first, N shown of each list;
                           credentials in questions and skips are redacted;
                           read-only, never calls the embedder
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
                           mirrors one line each, learnings up to 3 besides
                           the pinned ones; a query appends its top 5 hits
  capture                  read text on stdin and save each numbered or bulleted
                           item of its "## Key Learnings" block as a memory
                           (type learning, topic learning/<hash>);
                           items under 60 characters or with a probe marker are
                           skipped; with the embedder on, so is an item an
                           active memory of the project already says (cosine
                           0.89 or above with bge-m3, 0.86 with
                           text-embedding-3-small, as measured, and no new
                           number), which is logged;
                           no block saves nothing; a block with no items also
                           says so on stderr; an item that cannot be saved is
                           named there, the rest are saved and it exits 1;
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
  session ingest --from claude-session-end
                           read a SessionEnd hook event on stdin and keep the
                           same memory for the session that ended, from its
                           transcript: Claude Code's recap and the text the agent
                           ended each turn with, the newest that fit in 8 KB,
                           secrets redacted; a session that compacted keeps its
                           summary and gets the turn ends since then after it;
                           a headless session and one with fewer than 10 tool
                           calls get none; never calls the embedder, so embed
                           indexes it later; prints nothing and exits 0 even on
                           bad input (reason on stderr)
  session backfill [--dry-run] [--dir DIR ...]
                           save the episode that --from claude-session-end makes,
                           for each past session whose transcript is on disk
                           under DIR/projects (DIR is a Claude Code config
                           directory, repeatable; default $CLAUDE_CONFIG_DIR, else
                           ~/.claude), dated when the session ran; the project
                           is that of the last directory the session worked in
                           that still exists, not MEMORYCARD_PROJECT, and when
                           none exists the directory is listed with the project
                           it gets, which a .memorycard file in a directory above
                           it changes; a session is left out when a memory has its key (session/<id>, in any project, also
                           archived or superseded) and when its transcript was
                           written in the last 24 hours, since it may be open;
                           prints the episodes per project and why the other
                           sessions got none; --dry-run prints that and saves
                           nothing; never calls the embedder, so embed indexes
                           them; with a hosted provider they are held
  project                print the project the other commands resolve
  stats                    counts and embedding backlog; with a hosted provider
                           also the host that receives memory text and how many
                           memories are held
  embed  [--limit N] [--send-stored]
                           embed what is pending, N memories per batch: first the
                           first window of every memory that has no vector yet,
                           then the further chunks, so that in the end
                           long memories get one vector per chunk (windows of
                           1500 characters with 200 of overlap, each with the
                           title); with a hosted provider it waits and retries
                           when the provider limits requests (not for an
                           exhausted credit or quota); with a hosted provider
                           it does not send the memories saved or imported
                           while it was not the configured one, nor the episodes
                           of session backfill, and says how many are held; it keeps a vector of an openai: or
                           gemini: model (also one a local server made), and
                           every vector when the embedder is hosted, unless
                           --send-stored is given or the memory is edited,
                           and says how many it kept; --send-stored with a
                           hosted provider prints how many are held, and
                           which host and model receive them, then sends what
                           was stored when it started; a hosted provider is
                           sent active memories only; with a local one it
                           prints how many vectors it replaces and with which
                           model
  import engram <path>     copy an Engram database in (read-only, resumable)
  version                  print the build version
  help

environment:
  MEMORYCARD_DB            database path (default ~/.memorycard/memory.db)
  MEMORYCARD_PROJECT       default project; otherwise a .memorycard file in the
                           directory or above, the git remote name, the git root
                           name, then the directory name
  MEMORYCARD_EMBED         "off" disables the embedder (text search only)
                           an invalid embedder configuration works as "off", with
                           the reason on stderr; embed and duplicates fail with it
  MEMORYCARD_OLLAMA_URL    ollama address (default http://localhost:11434)
  MEMORYCARD_EMBED_PROVIDER  ollama (default), openai or gemini; the last two
                           send memory text and queries to that service,
                           with detectable credentials redacted
  MEMORYCARD_EMBED_URL     base URL; for ollama it wins over MEMORYCARD_OLLAMA_URL;
                           one of another machine needs
                           MEMORYCARD_EMBED_PROVIDER set by name
  MEMORYCARD_EMBED_MODEL   embedding model (default bge-m3; for openai,
                           text-embedding-3-small; for gemini, gemini-embedding-2).
                           The similarity values (hint, near-duplicate, similar,
                           confidence) are measured for bge-m3 (0.97, 0.89, 0.75,
                           0.48) and for text-embedding-3-small at its default
                           dimension (0.94, 0.86, 0.61, 0.39). With any other
                           model, or a dimension set, no near-duplicate is
                           skipped, no hint or similar memory is named,
                           confidence is unknown (so a search does not widen to
                           other projects) and duplicates needs --min
  MEMORYCARD_EMBED_API_KEY API key; OPENAI_API_KEY and GEMINI_API_KEY are
                           used only at the provider's official URL
  MEMORYCARD_EMBED_DIM     output dimension (openai and gemini only)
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
	case "mcp", "save", "search", "get", "list", "resolve", "context", "usage", "duplicates", "repeats", "names", "about", "review", "stats", "embed", "import", "capture":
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
	if cmd != "embed" && cmd != "duplicates" && cmd != "repeats" {
		a.noticeText(svc)
	}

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
	case "repeats":
		return a.repeats(ctx, svc, rest)
	case "names":
		return a.names(ctx, svc, rest)
	case "about":
		return a.about(ctx, svc, rest)
	case "review":
		return a.review(ctx, svc, rest)
	case "stats":
		return a.stats(ctx, svc, emb)
	case "import":
		return a.importCmd(ctx, svc, emb, rest)
	default: // embed
		return a.embed(ctx, svc, emb, rest)
	}
}

// noticeText says on stderr, once, that an invalid embedder configuration
// leaves memorycard working by text. stdout may be a protocol or a hook's
// output, so it is never written here.
func (a *app) noticeText(svc *memory.Service) {
	if err := svc.EmbedderError(); err != nil {
		fmt.Fprintf(a.err, "memorycard: %v; saving and searching by text only\n", err)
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

// wrapEmbedder, when set, wraps the embedder open builds. Tests use it to make
// an embedder at a loopback httptest URL count as hosted.
var wrapEmbedder func(embed.Embedder) embed.Embedder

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
	// An invalid configuration does not stop memorycard: it works by text, as
	// with MEMORYCARD_EMBED=off, and the service holds the reason.
	emb, embErr := embed.FromEnv(a.getenv)
	if emb != nil && wrapEmbedder != nil {
		emb = wrapEmbedder(emb)
	}
	svc := memory.New(db)
	if embErr != nil {
		svc.SetEmbedderError(embErr)
	} else if emb != nil {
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
	fs.Float64Var(&in.Min, "min", 0, "cosine from which a learning repeats an older one (default: the model's, if measured)")
	limit := fs.Int("limit", 20, "groups shown, 0 for all")
	if fs.Parse(args) != nil {
		return 2
	}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "min" })
	// Written to reject NaN too. An unset --min is 0 for the service: the model's.
	if fs.NArg() > 0 || *limit < 0 || (given && !(in.Min > 0 && in.Min <= 1)) {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	r, err := svc.Duplicates(ctx, in)
	var nt *memory.NoThresholdError
	if errors.As(err, &nt) {
		fmt.Fprintln(a.err, nt)
		return 2
	}
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Duplicates(in.Project, r.Min, r, *limit))
	return 0
}

func (a *app) repeats(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard repeats [--project P] [--limit N]"
	fs := a.flags("repeats")
	in := memory.RepeatsInput{Project: a.project()}
	fs.StringVar(&in.Project, "project", in.Project, "project")
	limit := fs.Int("limit", 20, "topics shown, 0 for all")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 || *limit < 0 {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	r, err := svc.Repeats(ctx, in)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Repeats(in.Project, r, *limit))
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
	} else if err := svc.EmbedderError(); err != nil {
		model = "invalid configuration: " + err.Error()
	}
	fmt.Fprintf(a.out, "db: %s\nmemories: %d\nactive: %d\nsuperseded: %d\narchived: %d\nwithout embedding: %d\nembedder: %s\n",
		a.dbPath(), st.Total, st.Active, st.Superseded, st.Archived, st.WithoutEmbedding, model)
	if embed.Hosted(emb) {
		held, err := svc.HeldCount(ctx)
		if err != nil {
			return a.fail(err)
		}
		fmt.Fprintf(a.out, "sends memory text to: %s\nheld: %d\n", embed.Host(emb), held)
	}
	return 0
}

// retrySleep replaces the real wait of the embed command's retries; tests set it.
var retrySleep func(ctx context.Context, d time.Duration) error

func (a *app) embed(ctx context.Context, svc *memory.Service, emb embed.Embedder, args []string) int {
	if emb == nil {
		if err := svc.EmbedderError(); err != nil {
			return a.fail(err)
		}
		return a.fail(errors.New("the embedder is off (MEMORYCARD_EMBED=off)"))
	}
	fs := a.flags("embed")
	limit := fs.Int("limit", 8, "memories per batch; ollama gets one text per request whatever the limit")
	sendStored := fs.Bool("send-stored", false, "also embed what is left out: memories held back from a hosted provider, and vectors of another model that are kept")
	if fs.Parse(args) != nil {
		return 2
	}
	retrying := embed.WithRetry(emb, func(wait time.Duration, _ error) {
		fmt.Fprintf(a.err, "  the provider is limiting requests, waiting %s before trying again\n", wait.Round(100*time.Millisecond))
	})
	if retrySleep != nil {
		retrying.SetSleep(retrySleep)
	}
	svc.SetEmbedder(retrying)
	if *sendStored {
		// First, so that the count below holds everything that will be sent.
		if err := svc.SendStored(ctx); err != nil {
			return a.fail(err)
		}
		if embed.Hosted(emb) {
			held, err := svc.HeldCount(ctx)
			if err != nil {
				return a.fail(err)
			}
			if held > 0 {
				// Before anything is sent. No confirmation: the flag is the step.
				fmt.Fprintf(a.out, "sending %d held memories to %s with the model %s\n", held, embed.Host(emb), emb.Model())
			}
		} else {
			// A local embedder sends nothing out: it only replaces vectors.
			kept, err := svc.ProtectedCount(ctx)
			if err != nil {
				return a.fail(err)
			}
			if kept > 0 {
				fmt.Fprintf(a.out, "replacing %d vectors of a hosted model with the model %s\n", kept, emb.Model())
			}
		}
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
	if *sendStored {
		return 0
	}
	if embed.Hosted(emb) {
		if held, err := svc.HeldCount(ctx); err != nil {
			return a.fail(err)
		} else if held > 0 {
			fmt.Fprintf(a.out, "held: %d memories are not sent: they were saved or imported without %s at %s configured, are episodes of past sessions, or have vectors of another model; `memorycard embed --send-stored` sends them\n",
				held, emb.Model(), embed.Host(emb))
		}
	} else if kept, err := svc.ProtectedCount(ctx); err != nil {
		return a.fail(err)
	} else if kept > 0 {
		fmt.Fprintf(a.out, "kept: %d memories have vectors of a hosted model and were left as they are; `memorycard embed --send-stored` replaces them with %s\n",
			kept, emb.Model())
	}
	return 0
}

func (a *app) importCmd(ctx context.Context, svc *memory.Service, emb embed.Embedder, args []string) int {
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
	// With a hosted provider the imported memories are held: a plain embed
	// would not send them. The count of held memories also holds memories that
	// have a vector of another model, so it is not a part of "without embedding".
	if held, err := svc.HeldCount(ctx); err != nil {
		return a.fail(err)
	} else if held > 0 {
		fmt.Fprintf(a.out, "without embedding: %d\n%d held, not sent to %s; run `memorycard embed --send-stored` to send them\n",
			st.WithoutEmbedding, held, embed.Host(emb))
		return 0
	}
	fmt.Fprintf(a.out, "without embedding: %d (run `memorycard embed` to index them)\n", st.WithoutEmbedding)
	return 0
}
