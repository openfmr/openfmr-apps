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
- **Your own forms:** under *Clinic setup*, an administrator hides, orders and requires what the patient form and the visit ask for, renames the patient's fields, and adds questions: text, number, date, choice, yes or no. They try the form before they switch it on. Answers stay visible after a question is removed.
- **Languages:** English and Arabic, also on a phone. A native speaker has not checked the Arabic yet.
- **Your own look:** `CLINIC_THEME=themes/example scripts/dev.sh` starts the app with another name, logo, font, colours and menu. Copy that folder to make your own.

There is only a practice login, which lets everybody in and works on your own computer only. Setting up the dashboard and workflow on screen comes next. Real login, schedules, the patient portal, admin console, automation and device connections are [planned](docs/plan.md).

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
