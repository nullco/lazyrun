#!/bin/sh

if [ "${1:-}" = child ]; then
    trap 'printf "%s\n" "child stopped"; exit 0' TERM
    printf '%s\n' 'child ready'
    while :; do sleep 0.1; done
fi

shutdown() {
    printf '%s\n' 'server got SIGTERM'
    # The test can hold the server open until a restart times out.
    while [ -f hold-shutdown ]; do sleep 0.1; done
    # The child should get SIGTERM from lazyrun too, not from this script.
    wait "$child" || exit 1
    printf '%s\n' 'server stopped'
    exit 0
}

trap shutdown TERM
/bin/sh "$0" child &
child=$!
printf 'server ready:%s\n' "$$"
wait "$child"
