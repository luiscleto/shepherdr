# Project Bloodhound: the documents

Shepherdr rewritten in Blood. How it works is in [architecture.md](architecture.md), how to use it in [`blood/`](../../blood/README.md).

| File | What it is for | Later |
|---|---|---|
| [decisions.md](decisions.md) | What only the human decides. D11 is open | Decide it, then delete |
| [parity/already-wrong.md](parity/already-wrong.md) | What is wrong or odd in the released version too | Keep, or make issues of it |
| [release-proposal.md](release-proposal.md) | How it is released beside the Go version | Keep |
| [shared-files.md](shared-files.md) | The guide for users | Keep |
| [on-a-mac.md](on-a-mac.md) | What has to be tried on a Mac | Keep until it's done |
| [blood-problems.md](blood-problems.md) | Problems in Blood 0.0.23, with small cases | Keep while on 0.0.23 |
| [parity/ledger.md](parity/ledger.md) | What is proved, and the 13 rows that are left. The reports it names are only on the machine it was built on | Delete once those are done |
| [parity.md](parity.md) and the other files in `parity/` | The checklist: 995 rows of what the released version does | Delete with the Go code |

Tests and comments under `blood/` name rows of the checklist, such as AUTH-39.
