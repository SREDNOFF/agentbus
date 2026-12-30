- **A release carries no tools for the box,** so its download is smaller: no
  srt, Node.js or, on Linux, bubblewrap, socat and ripgrep, and no AppArmor
  profile. The install script and Homebrew install the binary alone. The tools
  an earlier install script put in `libexec/agentbus-tools`, beside the binary's
  folder, stay, so a runner of 0.7.8 that still runs keeps them: remove that
  folder once none does. `install.sh` still installs 0.7.8 with its tools
  (`AGENTBUS_VERSION=0.7.8`), and `install.sh apparmor` still writes its profile.
