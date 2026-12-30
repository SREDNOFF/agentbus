- **On Linux, `agentbus up` and `agentbus runner` no longer start in a user
  namespace of their own.** `AGENTBUS_USERNS` does nothing now, and they no
  longer say at start why they run outside one. systemd sees the service as its
  one main process. Its agents can now do what any program of your account can
  there: run `sudo` and other set-user-ID programs, and read the environment of
  your other processes. A runner still finds and stops what an earlier one left
  running, also in such a namespace.
- **A folder its mode keeps closed (`chmod 000`) is refused on Linux too,** as
  on macOS: the runner's namespace could read it, and its agents could not.
