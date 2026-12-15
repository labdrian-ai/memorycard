package store

// SchemaVersion is the number of entries in migrations.
const SchemaVersion = 7

// migrations[i] upgrades a database from version i to i+1.
var migrations = [...]string{
	// v1: episodic core.
	`
create table memories (
	id            integer primary key autoincrement,
	project       text not null,
	scope         text not null default 'project' check (scope in ('project','personal','global')),
	type          text not null default 'manual',
	title         text not null,
	body          text not null,
	topic_key     text,
	content_hash  text not null,
	pinned        integer not null default 0,
	status        text not null default 'active' check (status in ('active','superseded','archived')),
	superseded_by integer references memories(id),
	use_count     integer not null default 0,
	last_used_at  text,
	created_at    text not null,
	updated_at    text not null
);
create index idx_memories_hash  on memories(project, content_hash);
create index idx_memories_topic on memories(project, scope, topic_key);
create index idx_memories_status on memories(status);

create table memory_versions (
	memory_id integer not null references memories(id) on delete cascade,
	version   integer not null,
	title     text not null,
	body      text not null,
	saved_at  text not null,
	primary key (memory_id, version)
);

create table vectors (
	memory_id integer primary key references memories(id) on delete cascade,
	model     text not null,
	dim       integer not null,
	vec       blob not null
);

create table sessions (
	id         text primary key,
	project    text not null,
	started_at text not null,
	ended_at   text
);

create virtual table fts using fts5(
	title, body,
	content = 'memories', content_rowid = 'id',
	tokenize = 'unicode61 remove_diacritics 2'
);

create trigger memories_ai after insert on memories begin
	insert into fts(rowid, title, body) values (new.id, new.title, new.body);
end;
create trigger memories_ad after delete on memories begin
	insert into fts(fts, rowid, title, body) values ('delete', old.id, old.title, old.body);
end;
create trigger memories_au after update of title, body on memories begin
	insert into fts(fts, rowid, title, body) values ('delete', old.id, old.title, old.body);
	insert into fts(rowid, title, body) values (new.id, new.title, new.body);
end;
`,
	// v2: remembers which source record became which memory, so an import can
	// resume and so supersession links can be resolved by source key.
	`
create table import_map (
	source     text    not null,
	source_key text    not null,
	part       integer not null default 1,
	memory_id  integer not null references memories(id) on delete cascade,
	primary key (source, source_key, part)
);
create index idx_import_map_memory on import_map(memory_id);
`,
	// v3: one live memory per topic_key, which the topic_key upsert relies on.
	// Earlier imports could leave two (a chunk part keyed <key>/part-N next to
	// a source note that already had that key); the source's own note keeps the
	// key, then the newest, and the others become <key>~<id>.
	`
with ranked as (
	select m.id, row_number() over (
		partition by m.project, m.scope, m.topic_key
		order by exists (select 1 from import_map i where i.memory_id = m.id and i.part > 1), m.id desc
	) as rn
	from memories m
	where m.topic_key is not null and m.status != 'superseded'
)
update memories set topic_key = topic_key || '~' || id
where id in (select id from ranked where rn > 1);
create unique index idx_memories_topic_live on memories(project, scope, topic_key)
	where topic_key is not null and status != 'superseded';
`,
	// v4: a memory longer than the embed window gets more vectors. Chunk 0
	// stays the single row in vectors (unchanged, so every v3 vector keeps
	// working); chunks 1..n-1 live here and go away with their vectors row.
	// Additive and reversible: "drop table vector_chunks; pragma user_version = 3"
	// returns the database to v3 with no other change.
	`
create table if not exists vector_chunks (
	memory_id integer not null references vectors(memory_id) on delete cascade,
	chunk     integer not null,
	vec       blob    not null,
	primary key (memory_id, chunk)
) without rowid;
`,
	// v5: a log of what the entry points showed an agent and what it opened.
	// ids is a JSON array of memory ids: for search the ids returned, in rank
	// order; for context the digest lines, then the hits for the query, with
	// digest counting the lines; for get the id opened; for a skipped capture
	// item the id it matched. Not a foreign key: the log keeps its rows if a
	// memory is ever deleted. Additive and reversible: "drop table
	// events; pragma user_version = 4" returns the database to v4.
	`
create table if not exists events (
	id      integer primary key autoincrement,
	at      text    not null,
	tool    text    not null,
	project text    not null,
	query   text    not null default '',
	ids     text    not null default '[]',
	digest  integer not null default 0,
	score   real
);
create index if not exists idx_events_at on events(at);
`,
	// v6: which memories may be embedded by a hosted embedder. A memory saved
	// or edited while a hosted embedder is configured gets a row with that
	// embedder's model identity and the host that receives memory text; an edit
	// under any other configuration deletes it. A memory with no row for the
	// current model and host is held: "memorycard embed" does not send it
	// until "memorycard embed --send-stored". Keyed by memory, so a save
	// for another model or host replaces the row. Additive and reversible (see
	// the next migration): dropping it returns the database to v5 with no other
	// change (every memory is then held for a hosted embedder).
	`
create table if not exists embed_marks (
	memory_id integer primary key references memories(id) on delete cascade,
	model     text    not null,
	host      text    not null
);
`,
	// v6 -> v7: the trigger takes the mark off a changed title or body whoever
	// writes it, a running process of an older build included. A migration of
	// its own, so a store that reached v6 before it existed gets it too.
	// Reversible: "drop trigger memories_marks_au; drop table embed_marks;
	// pragma user_version = 5" returns the database to v5. The trigger names the
	// table, so both go together.
	`
create trigger if not exists memories_marks_au after update of title, body on memories
when old.title is not new.title or old.body is not new.body begin
	delete from embed_marks where memory_id = old.id;
end;
`,
}
