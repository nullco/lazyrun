#!/bin/sh

printf '%s\n' 'task stdout'
printf '%s\n' 'task stderr' >&2
exit "${1:-0}"
