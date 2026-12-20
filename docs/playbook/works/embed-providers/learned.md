# Learned: embed-providers

- Save rejects a title that is only `[REDACTED]` with `ErrEmpty`, and `saveLearnings` treats any Save error as fatal: one learning that Save rejects stops the capture of the learnings after it.
- `learningTopic` hashes the title together with the raw, unredacted item, so changing how the title is built changes topic keys; `KeepExisting` and restoring an archived learning both depend on the key staying stable.
- Only `redaction.Redact` and `redaction.Private` remove private blocks, and neither handles a `<private>` with no closing tag; `redactMemory` cuts the title at `<private>` but sends the body to a hosted embedder as it is.
