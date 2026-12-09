#!/bin/sh
# knowledge-fresh.sh stops a release whose agent knowledge was last reviewed
# more than 7 days before the run's UTC day. The date is ReviewedOn in
# internal/knowledge/knowledge.go, read from its source line so the check runs
# before anything is built. There is no way to skip it: a release that needs
# to go out with an older review needs a signed change to this rule.
#
# KNOWLEDGE_FILE and KNOWLEDGE_TODAY (YYYY-MM-DD) exist only so ci.yml can
# check the script on a fixed date; release.yml sets neither.
set -eu
file=${KNOWLEDGE_FILE:-internal/knowledge/knowledge.go}
today=${KNOWLEDGE_TODAY:-$(date -u +%F)}
reviewed=$(sed -n 's/^const ReviewedOn = "\([0-9]\{4\}-[0-9]\{2\}-[0-9]\{2\}\)"$/\1/p' "$file")
if [ -z "$reviewed" ]; then
  echo "No «const ReviewedOn = \"YYYY-MM-DD\"» line in $file"; exit 1
fi
days=$(( ($(date -u -d "$today" +%s) - $(date -u -d "$reviewed" +%s)) / 86400 ))
if [ "$days" -gt 7 ]; then
  echo "The agent knowledge was last reviewed on $reviewed, more than 7 days ago: review it before releasing"
  exit 1
fi
echo "The agent knowledge was reviewed on $reviewed, $days days before $today"
