- **A machine can join with a code made ahead**, so nobody approves it while it
  waits. Make one with `POST /api/v0/runners/codes`, with a key that may approve
  a machine. On the machine, run `agentbus join URL -code-stdin` and give it the
  code, or set `AGENTBUS_JOIN_CODE`. A code works once, for 10 minutes, and
  gives the machine a runner's token and nothing more. A plain code adds a new
  machine only: one control knows joins again with a code made for it. The
  record says who made the code.
