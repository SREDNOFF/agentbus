- **Removing a machine ends a session's first turn too** (#650). A first turn
  that waited for the machine stayed `submitted`, and ran if the machine joined
  again. It now ends `failed` and says the machine was removed, as later turns
  do. A new turn to that session gets 409 with the same words, and
  `GET /api/v0/sessions` says why. Once the machine joins again, the session
  takes new turns.
