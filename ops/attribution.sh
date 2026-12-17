# Older callers pass "tool / model". Only the tool gets attribution.
NARITA_AGENT=${NARITA_AGENT:-}
agent_tool=${NARITA_AGENT%% / *}
coauthor=
if [ "$agent_tool" = Codex ]; then
	coauthor='Co-authored-by: Codex <noreply@openai.com>'
fi
