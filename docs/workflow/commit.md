# Commit an approved candidate

[Workflow index](../AGENT_WORKFLOW.md)

## Git coordination

After the user approves the exact candidate, use the same coordinator
identity at the approved Git effort. If a change to Astra Low needs
approval, request it alongside candidate approval. Verify the selected
effort before staging. Do not start a parallel Git agent or silently
change the current conversation. Use deterministic Git and hash checks
for the approved candidate. Resume Medium only with authorization.

Present the exact candidate, subject, checks and gaps. Obtain explicit user
approval before each atomic commit. Only the coordinator stages/commits, after
verifying unchanged base and entire staged delta against that candidate.
A changed candidate needs renewed approval; silence is not approval.
