---
paths:
  - internal/memory/**
---

A query that reads `vectors` to say what a search can reach filters by the configured model: a vector of another model is never compared.

A vector never describes text its memory no longer holds: a content edit drops the vector in its own transaction, and a vector is stored only if the title and body are still the ones that were embedded.

Store a first window alone with `putFirstWindow`, never `putVectors`: another process may be embedding the same memory (a save commits the text before it embeds it), and `putVectors` deletes the further chunks already stored.
