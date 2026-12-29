# OpenFMR applications

Ready-to-use, open-source apps for clinics, on top of the [OpenFMR engine](https://github.com/openfmr/openfmr).

> **Early development. Use made-up people only, never real patients.** Neither these apps nor the engine are ready for them.

![The patient list, with names in four scripts](docs/clinic.png)

## Try it

You need [Docker](https://docs.docker.com/get-started/get-docker/), [Go](https://go.dev/dl/) 1.26 or newer, [Node.js](https://nodejs.org) 24 or newer and [pnpm](https://pnpm.io/installation). In this folder:

```sh
scripts/dev.sh
```

When it says `OpenFMR Clinic is at http://127.0.0.1:8091`, open that address and choose **Start practising**. The first start also downloads and builds the engine, which takes a few minutes.

Ctrl+C stops the app. `docker compose down` stops the engine and keeps its data; `docker compose down -v` deletes the data too.

## What works today

- **Patients:** register, find by name in any script, and correct them. The app warns about people who may already be registered, and asks when two people change the same patient at once.
- **Visits:** start a visit, record vital signs, notes and diagnoses, and finish it. Impossible values are refused and unusual ones questioned. A clinician has not checked these limits yet.
- **Summary of a patient:** the last vital signs and the ones before, the diagnoses and the last notes, from all visits, each with the way to its visit. It does not have allergies or medicines yet, and says so.
- **Your own forms:** under *Clinic setup*, an administrator hides, orders and requires what the patient form and the visit ask for, renames the patient's fields, and adds questions: text, number, date, choice, yes or no. They try the form before they switch it on. Answers stay visible after a question is removed.
- **Your own steps of a visit:** an administrator decides the kinds of visit and their steps, who normally does each, what is required and what must be done first, such as "nurse, then doctor" with a note for each. A required step can be skipped only with a reason, which stays in the visit. A visit keeps the steps that it started with.
- **Start page:** each role sees its own blocks, such as unfinished visits and the visits of today. Administrators arrange them and can write a notice, and everybody can rearrange their own. The setup opens on the administrator's own role, and says whose page changed.
- **Rights for each role:** the engine refuses what a role may not do. Reception can start a visit, but not see the notes, diagnoses and measurements in it. *Start practising* has all roles; a login of one's own comes next. *Appointments*, *Allergies* and *Who works here* have their places on the screen and can't be used yet.
- **Languages:** English and Arabic, also on a phone. A native speaker has not checked the Arabic yet.
- **Your own look:** an administrator changes name, logo, colours, font, spacing and menu under **Clinic setup**, with a preview. Colours that are hard to read are refused, and a near one is suggested. The login screen shows the look too. Set `CLINIC_LOOK_CACHE` to the name of a file if it should do so right after a restart, before anybody has logged in; `scripts/dev.sh` does.
- **A look from a folder:** `CLINIC_THEME=themes/example scripts/dev.sh` starts the app with another look. Copy that folder to make your own, also with a font file, an icon or your own styles. What is chosen on screen goes over it.

There is only a practice login, which lets everybody in and works on your own computer only. Real login, schedules, the patient portal, admin console, automation and device connections are [planned](docs/plan.md).

## How it is made

| Folder | |
|---|---|
| `clinic` | The clinic app: a small Go server, and React screens in `clinic/web` |
| `kit` | What every app shares: the engine client, login sessions, translations, buttons and fields |
| `themes` | An example of a clinic's own look |
| `docs` | [Plan](docs/plan.md), [sprint board](docs/tasks/README.md), [what we need from the engine](docs/engine-requests.md) |

The browser talks only to the app's server. That server holds the access token and calls the engine over HTTP. You can build your own app on the same engine in any language.

Want to change something? Read [AGENTS.md](AGENTS.md).

## License

[Apache 2.0](LICENSE)
