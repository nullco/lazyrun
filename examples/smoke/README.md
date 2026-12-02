# Lifecycle smoke project

Two local shell scripts, no Python packages or network services:

- `server.sh` simulates a service with a child process. Both log readiness and
  handle `SIGTERM`. If a file named `hold-shutdown` exists, the server waits for
  it to be removed before exiting. This lets the test exercise restart timeouts
  without relying on a fixed shutdown delay.
- `task.sh` writes to stdout and stderr, then exits with the requested status
  (zero by default).

On Linux, run `make smoke` from the repository root to test reconnecting to a
running service, stopping the whole group, restarting without overlap, and
collecting task outcomes and logs. These tests also run in the normal Go suite.

To try the same scripts in the dashboard, copy the example to a disposable
directory and run `lazyrun` there. Start `server` or run either task with `S`.
Stop the service with `s` before removing the directory; quitting the dashboard
does not stop it.
