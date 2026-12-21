# embed-providers

Learned: 2026-12-11

Delivery: one branch and one pull request ([embed-providers-7](decisions.md)). Issue [#45](https://github.com/labdrian-ai/memorycard/issues/45) proposed four; Adrian Labrador accepted the work on 2026-12-14 and asked to deliver it now, with the fixes of the review, before U6 ([embed-providers-18](decisions.md)).

## What and why

memorycard embeds only through ollama. A machine without ollama searches by words only: on 2026-12-11 Andres Frei's store held 536 memories and no vector. The change makes the embedding provider a setting: `ollama` (default, local), `openai` (and any server compatible with its API) and `gemini`. With no new variable set, nothing changes for `bge-m3`.

A hosted provider gets memory text, so the change also decides what leaves the machine and when.

**Hosted** means provider `openai` or `gemini`, unless its URL is a loopback address. `ollama` is never treated as hosted, whatever its URL, so it behaves as before.

## Configuration

| Variable | Meaning |
|---|---|
| `MEMORYCARD_EMBED_PROVIDER` | `ollama` (default), `openai`, `gemini` |
| `MEMORYCARD_EMBED_MODEL` | default `bge-m3`, `text-embedding-3-small`, `gemini-embedding-2` |
| `MEMORYCARD_EMBED_URL` | base URL with its version path: `https://api.openai.com/v1`, `https://generativelanguage.googleapis.com/v1beta`; for ollama it wins over `MEMORYCARD_OLLAMA_URL`, which keeps working |
| `MEMORYCARD_EMBED_API_KEY` | the key; without it `OPENAI_API_KEY` or `GEMINI_API_KEY`, only when the URL is the provider's default, so that key never reaches another server |
| `MEMORYCARD_EMBED_DIM` | optional output dimension, `openai` and `gemini` only |

A `MEMORYCARD_EMBED_URL` of another machine needs `MEMORYCARD_EMBED_PROVIDER` set by name, `ollama` included: otherwise the configuration is invalid, so that a hosted service whose provider was forgotten gets nothing.

A key is required at the provider's default URL and optional at any other. `MEMORYCARD_EMBED=off` still turns everything off.

## Behaviour

1. **Providers.** One file each behind the existing `Embedder` interface, built by a registry from a `Config`; a fourth provider is one file and one registry line. Request building, status mapping, batch splitting and the vector-count check are shared by the HTTP providers.
2. **Identity.** `Model()` of ollama stays the bare model name, for every model, so no existing store is embedded again. The others are `openai:<model>` and `gemini:<model>`, with `@<dim>` when a dimension is set.
3. **OpenAI.** `POST {url}/embeddings`, results ordered by `data[].index`. No query or document distinction exists.
4. **Gemini.** `models/{model}:batchEmbedContents`, one request entry per text, key in `x-goog-api-key`. `gemini-embedding-2` does not accept the task field, so a query is sent as `task: search result | query: {text}` and a document as `title: none | text: {text}`, since our text already starts with the title.
5. **Invalid configuration** (unknown provider, missing key, bad dimension): saving and searching go on by text, the reason is shown on stderr, in `stats` and in the save warning; `embed` and the other commands that need the provider fail with it. ([embed-providers-5](decisions.md))
6. **Failures.** Network errors, timeouts, every HTTP error status and, from a hosted provider, a response without usable vectors are `ErrUnavailable`, so search falls back and says `mode: lexical`. 401 and 403 say the key was refused. No error, log or output holds the key: a hosted provider's response body is never copied into an error, only its status and error code, and redirects are not followed. A query to a hosted provider waits at most the 10 s `capture` already waits, instead of 60 s.
7. **Rate limits.** `embed` waits and retries on 429, honouring `Retry-After`, else with exponential backoff and jitter, up to a fixed number of tries. A 429 for credit, spend or quota is not retried. Search, save and the catch-up of `capture` and `session ingest` never wait for a retry, and the catch-up stops at the first 429.
8. **What was stored without the provider is held.** Saving or editing a memory with a hosted provider configured marks it for that destination, the model and the host; an edit under any other configuration removes the mark. A memory without the mark of the current destination is not sent by `embed`, the catch-up or the plugin's hook; `embed` says how many are held. So what was stored before the provider was chosen, with ollama or no embedder between two uses, or for another model or server, is held, and so is what `import engram` brings in, which the import says. `memorycard embed --send-stored` prints how many there are and which service and model receive them, then sends them. New and edited memories, and queries, are sent. Only an edit of the text counts, not a pin, an archive or a restore. `capture` does not send a text that is already stored. ([embed-providers-3](decisions.md), [13](decisions.md), [14](decisions.md), [16](decisions.md)) The mark is a small new table, an additive migration, with a trigger (a migration of its own, so the store goes from v5 to v7) that takes it off a changed title or body, so that a running process of an older build cannot leave a mark on text it edited. `--send-stored` sends what was stored when it started: a memory saved or edited while it runs follows the rule above. Only active memories are sent: an archived or superseded one is not, since search reads active memories only ([embed-providers-19](decisions.md)).
9. **No overwriting.** When the stored or the configured model is hosted, a vector of another model is replaced only by `embed --send-stored`, or by an edit of its memory. From a hosted model back to ollama the same flag is needed, and nothing leaves the machine. A stored `openai:` or `gemini:` vector counts as hosted, also when a loopback server made it. ([embed-providers-6](decisions.md), [15](decisions.md))
10. **Chunks never mix models.** Further chunks are stored only if the first window is still of the same model, checked in the same transaction. Today two processes with different models can leave the chunks of one under the vector of the other.
11. **Redaction.** Detectable credentials are redacted in every text sent to a hosted provider; the stored text does not change. ([embed-providers-4](decisions.md)) A memory is redacted whole, title and body, before it is cut into windows. Limit: one over 64 KB is stored in parts and each is redacted alone, so a credential cut between two parts, or by the title an import derives for them, may be sent. ([embed-providers-11](decisions.md))
12. **Thresholds belong to a model.** The gate of `capture`, the confidence, the neighbours and the duplicate hint use the values measured for the configured model. Without them: no near-duplicate is skipped, no hint or neighbour is named, confidence is `unknown` and the search output says so, and `duplicates` needs `--min`. A search then does not widen to other projects, as in text mode. `bge-m3:latest` is `bge-m3`. This also applies to an ollama model other than `bge-m3`, which today uses the values of `bge-m3`. ([embed-providers-1](decisions.md)) Ranking weights (chunk lift, keyword boost, summary weight) stay as they are for every model.
13. **`stats`** shows provider, model and, when hosted, the host that receives memory text and how many memories are held.

## Measuring the thresholds

On a copy of the store made with `.backup`, redacted before sending, for `text-embedding-3-small` and `gemini-embedding-2` at their default dimension ([embed-providers-2](decisions.md)):

- Near-duplicate gate: pairs of active learnings of one project listed by similarity band and read, as in [measure-and-clean](../measure-and-clean/spec.md); the value is the lowest at which every pair read states the same fact.
- Confidence: off-topic questions against questions the store answers; the value lies between the two groups.
- Neighbours and duplicate hint: from the same pairs.

A value the 536 memories do not support with enough pairs is left unset, and the owner is told. The owner decides each value. The questions and the pairs hold private text: they stay out of the repository, and only counts and values are written here.

It needs an OpenAI key and a Gemini key of a project with active billing, set by the owner in the environment, never in the conversation or a file of the repository.

## Out of scope

- Images, audio or video; a provider per project; storing the key anywhere but the environment.
- `gemini-embedding-001`: it takes a task field instead of a prefix, and is retired on 2028-05-14. It is an invalid configuration.
- Vectors of two models for one memory.
- Running the benchmarks with the new models; the README says the published numbers are of `bge-m3` only.
- Redacting credentials in the stored text.

## Technology and skills

Plain `net/http`, no SDK and no new dependency. Checked in the official documentation on 2026-12-11:

- [OpenAI embeddings](https://developers.openai.com/api/reference/resources/embeddings/methods/create): 8192 tokens per text, 2048 texts and 300,000 tokens per request, 1536 dimensions by default, USD 0.02 per 1M tokens. [Not used for training, kept up to 30 days](https://developers.openai.com/api/docs/guides/your-data). [A 429 is also sent for credit and spend limits](https://developers.openai.com/api/docs/guides/error-codes).
- [Gemini embeddings](https://aistudio.google.com/docs/embeddings): 8192 tokens per text, 3072 dimensions by default, USD 0.20 per 1M tokens with a free tier whose content is [used to improve products](https://aistudio.google.com/docs/models/gemini-embedding-2).
- [Ollama](https://docs.ollama.com/api/openai-compatibility) also serves the OpenAI API at `http://localhost:11434/v1/`.

[`batchEmbedContents`](https://aistudio.google.com/api-reference/embeddings/batch-embed-contents) returns `embeddings[].values` in the order of the requests, and takes the dimension in `requests[].embedContentConfig.outputDimensionality`.

Confirmed with real calls to Gemini on 2026-12-13, with invented texts only: one `batchEmbedContents` takes at most 100 texts (101 is a 400), and a refused key is a 400 with `reason: API_KEY_INVALID` in the `google.rpc` details, which the client reports as a refused key. Saving, searching by meaning, the hold with `--send-stored`, the redaction and the fallback to words also worked. No 429 was seen: the client reads its details (a `PerDay` quota, `retryDelay`) as recalled, and a 429 for spend without a `PerDay` quota would be retried. The same test passed against OpenAI on the same day: a refused key is a 401 `invalid_api_key`, and 100 texts in one request are accepted. Requests to either hosted provider hold at most 100 texts.

Skills: none needed.

## Units

| Unit | What | Check | Status |
|---|---|---|---|
| U1a | Package `internal/embed`: config, registry, shared HTTP helpers (1, 2) | Tests for provider selection, defaults, both URL variables, unknown provider, missing key, bad dimension, key fallback only at the default URL. | Done |
| U1b | CLI and service: invalid configuration (5), after U1a | With an invalid configuration `save`, `search` and `session ingest` work by text, the reason is on stderr, in `stats` and in the save warning, and `embed` fails with it. | Done |
| U2a | OpenAI client and its failures (3, 6) | Against `httptest`: request shape, order by index, batches, count mismatch, 401, 403, 429 of both kinds, 5xx, bad JSON, redirect, and the key in no error string. | Done |
| U2b | Retries on 429 (7), after U2a | Against a server that answers 429: `embed` waits and retries, except for credit, spend or quota; search and save never wait for a retry; the catch-up of `capture` and `session ingest` stops at the first 429. | Done |
| U3 | Gemini (4) | The same cases, plus the prefix of each kind. | Done |
| U4a | Chunks never mix models (10) | A chunk write that lost its first window to another model stores nothing. | Done |
| U4b | Redaction (11), after U4a | The request to a hosted provider holds no detectable credential, in a memory or a query, and the store still does; ollama gets the text as it is. | Done |
| U4c | Held memories and `stats` (8, 13), after U4b | Held memories are not sent by `embed` nor the catch-up and are with the flag, including those saved with ollama between two uses and those imported; `stats` shows the host and the held count; migration from v5. | Done |
| U4d | No overwriting (9), after U4c | A hosted vector survives an `embed` of another model, and an ollama vector an `embed` of a hosted one, unless the flag is given or the memory is edited. | Done |
| U5 | Thresholds per model (12) | With an unmeasured model nothing is skipped, hinted or named and confidence is `unknown`; with `bge-m3` the output is the same as the base build. | Done |
| U6a | Measure and set the values for `text-embedding-3-small` | The values and counts in this spec, each accepted by the owner; a real call to OpenAI; an optional integration test that runs only with a key. | Done on 2026-12-17: 0.86, 0.94, 0.61 and 0.39 ([embed-providers-20](decisions.md) to [-23](decisions.md)), measured on a copy of 1,910 active memories; an integration test calls OpenAI when a key is set |
| U6b | Measure and set the values for `gemini-embedding-2` | The same, for Gemini. | Pending: needs a Gemini key of a project with active billing |

Each unit updates the usage text and `README.md` with the behaviour it changes; U4c also `SECURITY.md`, which says the only network call is to ollama. `product.md` ("no cloud account") and `technology.md` are updated at the close.

Two existing tests change: `env_test.go`, because building the embedder can now fail, and the fixtures whose fake model needs thresholds. Every other existing test passes unchanged.

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass, and no test calls a hosted service without a key.
- With no new variable set, the commands give the same stdout, stderr and exit code with the base build and the branch, each on a scratch store, except `help`.
- On a store copy, a search by meaning returns the expected memory with each hosted provider.
- The `reviewer` agent has read the change: stored data, security and an interface others use.

## Left

- U6b is open: `gemini-embedding-2`, and a model with a dimension set, have no thresholds. `bge-m3` and `text-embedding-3-small` have them (U6a).
- Titles that `capture` stored before `captureTitle` redacted `<private>` blocks may hold part of one, and a `<private>` with no closing tag is redacted nowhere. Finding and fixing them in a store is the owner's call.
