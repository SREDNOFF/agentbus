- **No agent runs in the box any more.** The box was a wall round an agent that
  limited where it could write. An agent you saved with it runs without it from
  its first turn on 0.7.9. It keeps its id, key, sessions, home and scratches.
  It can then read and change what your user account can on its machine. Before
  you update, look at the agents you kept in the box on purpose: move them to a
  machine that holds nothing they may not reach, or remove them.
- **An agent has no `box` setting any more.** `POST` and `PUT /api/v0/agents`
  refuse a request that sends it, with 400, whatever its value: leave it out. No
  reply has it. An agent you saved with one still loads and runs.
- **A key that does not allow running without the box stops no agent any more.**
  Before, each such turn ended failed. Now the agent runs.
