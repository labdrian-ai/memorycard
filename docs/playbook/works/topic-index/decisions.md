# Decisions of topic-index

| ID | Date | Decision | Who decided | Their words |
|----|------|----------|-------------|-------------|
| topic-index-1 | 2026-12-13 | Every memory belongs to a topic of its project; one that fits none is visible as not classified, never left out of the index. Chosen over an index computed only when it is read, which may leave memories out. | Andres Frei | "pero cada memoria deberia tener pertenecer a un índice" |
| topic-index-2 | 2026-12-13 | The index is a map: it says what a project's memory covers, to orient an agent and to audit. It never filters or ranks a search, which still compares against every memory, so a wrong topic cannot hide one. Chosen over choosing a topic first and searching inside it. | Andres Frei | "si", asked "¿Te cierra que el índice sea un mapa y no un filtro de la búsqueda?" |
| topic-index-3 | 2026-12-13 | This is a work of its own, built before the pending unit U6 of `embed-providers`, which waits on its branch. Chosen over adding it to that work. | Andres Frei | "haría un nuevo work separado de los de gemini y openia, dejaria eso pendiente y primero aplicaría esto" |
| topic-index-4 | 2026-12-13 | The topics are measured with OpenAI (`text-embedding-3-small`) on a copy of Andres Frei's store: its 1321 memories of every project, with detectable credentials redacted. Chosen over a local ollama with `bge-m3`, and over no embeddings. | Andres Frei | "OpenAI, con las 1321 notas" |
