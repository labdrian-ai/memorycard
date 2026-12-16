# Decisions of session-episode

| ID | Date | Decision | Who decided | Their words |
|----|------|----------|-------------|-------------|
| session-episode-1 | 2026-12-16 | The next improvement of memorycard is the episode per session: a Claude Code `SessionEnd` hook saves one memory for a session, with no model call. Chosen over a mod that has a fork of the session write the summary with a model on `/clear`, and over a mod that only shows in the UI what memorycard recalled and saved. | owner | "Episodio sin tokens (Recomendado)" |
| session-episode-2 | 2026-12-16 | An episode holds the text with which the agent ended each turn of the session, capped, plus the session title and the recap Claude Code wrote when the transcript has them. Chosen over only the title and the recap, which most sessions lack, and over the first prompt with the last report, which in most sessions are "seguí" and the handoff to `/clear`. | owner | "Todos los cierres de turno (Recomendado)" |
| session-episode-3 | 2026-12-16 | The sessions that already ended and still have their transcript on disk get their episode too, loaded by the last unit of the work and tried first on a copy of the store. Chosen over capturing only from now on, with which they are lost as Claude Code deletes the transcripts. | owner | "Sí, como última unidad (Recomendado)" |
| session-episode-4 | 2026-12-16 | The spec is accepted as written in `spec.md`, with its proposals. | owner | "Acepto (Recomendado)" |
