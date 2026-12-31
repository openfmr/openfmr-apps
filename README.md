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

## Log in as yourself

`scripts/dev.sh --login` also starts Keycloak, which needs about 600 MB of memory and one or two minutes to start. Log in as `reception`, `nurse`, `doctor` or `administrator`. The password is the name and `-practice`, such as `nurse-practice`. **These are for trying out only:** everybody can read them in [login/realm.json](login/realm.json).

For a login server of your own, set these for the clinic app:

| Setting | What it is |
|---|---|
| `CLINIC_LOGIN_ISSUER` | The address of the login server, exactly as it names itself. It must use `https` |
| `CLINIC_LOGIN_CLIENT` | What the app is called there. `openfmr-clinic` if you don't say |
| `CLINIC_LOGIN_SECRET_FILE` | A file with the app's secret. Or put it in `CLINIC_LOGIN_SECRET` |
| `CLINIC_LOGIN_ROLES` | The claim of the ID token that has the roles `staff`, `nurse`, `doctor` and `administrator`. `roles` if you don't say |
| `CLINIC_LOGIN_SCOPES` | Scopes to ask for, if the login server doesn't give them by itself |

There, allow the address `/api/login/callback` of the app, and give each role the scopes that `login/realm.json` lists. Then register the login server with the engine: `openfmr tenant add-issuer -slug clinic -issuer ADDRESS -audience openfmr -users all`. The token must name `openfmr` as its audience.

## What works today

- **Patients:** register, find by name in any script, and correct them. The app warns about people who may already be registered, and asks when two people change the same patient at once.
- **Visits:** start a visit, record vital signs, notes, diagnoses and prescriptions, and finish it. Impossible values are refused and unusual ones questioned. A clinician has not checked these limits yet.
- **Summary of a patient:** the last vital signs and the ones before, the diagnoses and the last notes, from all visits, each with the way to its visit. It also shows the allergies and what is prescribed now.
- **Allergies:** at the top of each patient and visit. "None known", "not asked yet" and "can't be read" never look alike. Reception can only look.
- **Prescriptions:** a doctor prescribes in a visit, with the allergies beside it. If the medicine has the same code as an allergy, or a name that is alike, the app asks for a reason, also if a colleague records the allergy at that moment. **It compares names only.** It does not find the same medicine under another name, and checks neither doses nor whether medicines go together. To change a prescription, stop it with a reason and write a new one.
- **Your own forms:** under *Clinic setup*, an administrator hides, orders and requires what the patient form and the visit ask for, renames the patient's fields, and adds questions: text, number, date, choice, yes or no. They try the form before they switch it on. Answers stay visible after a question is removed.
- **Your own steps of a visit:** an administrator decides the kinds of visit and their steps, who normally does each, what is required and what must be done first, such as "nurse, then doctor" with a note for each. A required step can be skipped only with a reason, which stays in the visit. A visit keeps the steps that it started with.
- **Start page:** each role sees its own blocks, such as unfinished visits and the visits of today. Administrators arrange them and can write a notice, and everybody can rearrange their own. The setup opens on the administrator's own role, and says whose page changed.
- **Rights for each role:** the engine refuses what a role may not do. Reception can start a visit, but not see the notes, diagnoses and measurements in it. *Start practising* has all roles.
- **Appointments:** the desk books a patient, or a new one, with a person and one of their free times, and sees each day with who is here and for how long. Appointments can be moved, cancelled with a reason, or marked as "did not come". If two people book the same time at once, one gets it and the other is told who has it. Checking in starts the visit. Under *Clinic setup*, an administrator sets the time zone, opening hours and closed days, also for one person. First mark under *Who works here* who can be booked.
- **Logins of your own:** people log in at a login server that speaks OpenID Connect, such as Keycloak. Under *Clinic setup*, an administrator adds who works here and links each to a login. See [how to try it](#log-in-as-yourself).
- **Languages:** English and Arabic, also on a phone. A native speaker has not checked the Arabic yet.
- **Your own look:** an administrator changes name, logo, colours, font, spacing and menu under **Clinic setup**, with a preview. Colours that are hard to read are refused, and a near one is suggested. The login screen shows the look too. Set `CLINIC_LOOK_CACHE` to the name of a file if it should do so right after a restart, before anybody has logged in; `scripts/dev.sh` does.
- **A look from a folder:** `CLINIC_THEME=themes/example scripts/dev.sh` starts the app with another look. Copy that folder to make your own, also with a font file, an icon or your own styles. What is chosen on screen goes over it.
- **Marketplace:** ready-made looks, forms, visit steps and start pages from others, in *Clinic setup*. What an administrator chooses or buys installs itself and works at once; the clinic's name and logo stay, and earlier versions can be opened again. The same parts can be saved as a file and opened in another clinic. Only a practice version is online; see [how to try it](docs/marketplace.md).

Without a login server there is only the practice login, which lets everybody in and works on your own computer only. The patient portal, admin console, automation and device connections are [planned](docs/plan.md).

## How it is made

| Folder | |
|---|---|
| `clinic` | The clinic app: a small Go server, and React screens in `clinic/web` |
| `market` | [The marketplace](docs/marketplace.md): people send in ready-made parts, others review them, and clinics get or buy them |
| `kit` | What every app shares: the engine client, login sessions, translations, buttons and fields |
| `themes` | An example of a clinic's own look |
| `deploy/demo` | The public demo, and how to put it on a server. See [its README](deploy/demo/README.md) |
| [`website`](website) | The website openfmr.com, and [`deploy/site`](deploy/site) puts it online |
| `docs` | [Plan](docs/plan.md), [sprint board](docs/tasks/README.md), [what we need from the engine](docs/engine-requests.md) |

The browser talks only to the app's server. That server holds the access token and calls the engine over HTTP. You can build your own app on the same engine in any language.

Want to change something? Read [AGENTS.md](AGENTS.md).

## License

[Apache 2.0](LICENSE)
