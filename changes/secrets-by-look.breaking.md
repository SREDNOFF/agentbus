- **AgentBus no longer guesses what a secret looks like.** It never stores the
  credentials it handles or issues. What agents and tools print themselves is
  recorded as they print it, in errors too. Before, an error or an integration's
  answer also lost what looked like a key, and what followed words such as
  `password:`. A package or an answer is no longer refused for its look.
