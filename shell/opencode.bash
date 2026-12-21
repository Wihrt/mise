# The workstation's opencode command always goes through the barrier.
# harness execs the real binary: this function does not call itself again.
opencode() {
  harness barrier run --agent opencode -- opencode "$@"
}
