- **Each machine says which AgentBus it runs** (#24). `GET /api/v0/runners`
  has `version` on each row, as its runner reported it. A machine on 0.7.8 or
  before reports none, so its row has no `version`.
