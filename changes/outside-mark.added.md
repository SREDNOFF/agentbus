- **The record says when a file tool writes outside the turn's folders.** The
  call's `tool.requested` carries `outside: true`, for Claude Code, Codex,
  OpenCode and Antigravity. The turn's folders are the folder it works in and
  its own temp folder. Nothing is refused, and the agent is not told. A shell
  command is not marked: the record keeps the command.
