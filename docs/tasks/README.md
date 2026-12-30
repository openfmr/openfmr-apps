# Sprint board

| Task | What | Needs | State |
|---|---|---|---|
| [S0](S0.md) | Foundation | – | Merged and reviewed |
| [S1-0](S1-0.md) | Integrator: places for the S1 lanes to plug in | S0 | Merged and reviewed |
| [S1-A](S1-A.md) | Register, find, edit patients; duplicates | S1-0 | Merged and reviewed |
| [S1-B](S1-B.md) | Visit, vital signs, note, diagnosis | S1-0 | Merged and reviewed |
| S1-C | openfmr.com, first version | – | In its own repo, `openfmr/openfmr-com` |
| [S1-D](S1-D.md) | Application look and themes | S1-0 | Merged and reviewed |
| [S2-0](S2-0.md) | Where a clinic's setup is kept | S1-A, S1-B | Merged and reviewed |
| [S2-A](S2-A.md) | Summary of a patient | S2-D, S2-F | Merged and reviewed |
| [S2-D](S2-D.md) | Setup of form fields | S2-0 | Merged and reviewed |
| [S2-E](S2-E.md) | Dashboard | S2-0 | Merged and reviewed |
| [S2-F](S2-F.md) | Setup of workflow | S2-0 | Merged and reviewed |
| [S2-G](S2-G.md) | Theme editor | S1-D, S2-0 | Merged and reviewed |
| [S2-setup](S2-setup.md) | Finding the way through Clinic setup | S2-E | Built, needs a review |
| [S3-0](S3-0.md) | Integrator: places for the S3 lanes to plug in | – | Built, needs a review |
| [S3-A](S3-A.md) | Login server and four roles | S3-0 | Built, needs a review |
| [S3-B](S3-B.md) | Appointments and check-in | S3-0 | Built, needs a review |
| [S3-C](S3-C.md) | Allergies and prescriptions | S3-0 | Built, needs a review |
| [M1](M1-market.md) | Marketplace | S3 | Built, needs a review |

**S2 has not passed its check with people.** The maintainer postponed it on 2026-12-29, so that S3 can begin. What is open is in [the handoff of the integrator](S2-integrator.md).

"Free" means that nobody has the branch `task/<name>`. Check with `git branch --list 'task/*'`. The integrator changes this table when merging, and writes the next sprint's tasks before the current one ends. Later sprints are in [the plan](../plan.md).
