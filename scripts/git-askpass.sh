#!/bin/sh
# Used by `make push GIT_TOKEN_FILE=/path/to/token`: answers git's HTTPS
# username/password prompts from a token file, so the token never appears in
# the remote URL, git config or the process list.
case "$1" in
  *sername*) echo "${GIT_USERNAME:-x-access-token}" ;;
  *) tr -d '\n\r ' < "$GIT_TOKEN_FILE" ;;
esac
