# Triage Labels

The skills speak in terms of five canonical triage roles. This file maps those roles to the actual label strings used in this repo's issue tracker.

| Label in mattpocock/skills | Label in our tracker | Meaning                                  |
| -------------------------- | -------------------- | ---------------------------------------- |
| `needs-triage`             | `needs-triage`       | Maintainer needs to evaluate this issue  |
| `needs-info`               | `needs-info`         | Waiting on reporter for more information |
| `ready-for-agent`          | `ready-for-agent`    | Fully specified, ready for an AFK agent  |
| `ready-for-human`          | `ready-for-human`    | Requires human implementation            |
| `wontfix`                  | `wontfix`            | Will not be actioned                     |

When a skill mentions a role (e.g. "apply the AFK-ready triage label"), use the corresponding label string from this table.

Edit the "Label in our tracker" column to match whatever vocabulary you actually use.

## Wayfinder labels

`/wayfinder` uses a separate label family and never mixes it with triage labels:

| Label                 | Use                                            |
| --------------------- | ---------------------------------------------- |
| `wayfinder:map`       | The map issue for one wayfinding effort        |
| `wayfinder:research`  | Ticket: gather facts before a decision         |
| `wayfinder:prototype` | Ticket: build a throwaway to answer a question |
| `wayfinder:grilling`  | Ticket: grill the user to settle a decision    |
| `wayfinder:task`      | Ticket: settled work that can just be done     |
