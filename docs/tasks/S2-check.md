# The check of sprint S2

S2 ends when two people have done this without help: a newcomer completes a visit and it survives a restart, and someone who can't program adds a field, a block on the start page and a step of a visit. You need about half an hour with each. They must not have seen the app before, and must not be the same person.

## Before each person

If your own clinic from `scripts/dev.sh` is running, stop it first: press Ctrl+C there, then run `docker compose down`. Your data stays. The check needs the same ports.

Do the check on this computer. The clinic can't be opened from a phone.

In a terminal, in this folder. The name gives each person an empty clinic of their own:

```sh
export COMPOSE_PROJECT_NAME=openfmr-check-1   # openfmr-check-2 for the second person
scripts/dev.sh
```

When it says where the clinic is, open http://127.0.0.1:8091 in a new private window. Choose the person's language at the top, but leave **Start practising** to them. For the second person, first register one made-up patient.

## Rules

- Give them the card, and read it aloud if they like. Say: "I'm testing the program, not you. Think aloud. Use made-up people only."
- Don't point, name a button or nod. If they ask, say: "What would you try?" The first real hint ends that task as **not passed**; then help them, so that they can go on.
- Write down where they stop, go back or misread a word, in their own words. That is worth more than the result.

## Card 1: the newcomer

> Maya Example comes to your clinic for the first time. She was born in 1990 and has been coughing for three days.
>
> 1. Put her into the program.
> 2. Record what happens today: temperature 37.8, blood pressure 120 over 80, that she has been coughing for three days, and that it is a common cold.
> 3. Complete it, so that nothing about today is left open. Tell me when you think that you are done.

Then restart everything while they watch. In the terminal press Ctrl+C, and then:

```sh
docker compose down
scripts/dev.sh
```

> 4. Find Maya again, and tell me what her temperature was and what she had.

**Passed if** they did all four without a hint, the visit says "Finished", and after the restart her page shows 37.8 °C, 120 / 80 mmHg, the cough and the common cold.

## Card 2: someone who can't program

> You look after this program in your clinic, and you decide how it works for everybody.
>
> 1. When a new patient is registered, the form should also ask: "Who may we call in an emergency?"
> 2. When you open the program in the morning, you want to see at once which visits are not finished.
> 3. At the end of every visit somebody must write down when the patient should come back. Make this a step of its own, called "Next appointment". No visit should be finished without it.
> 4. Show me that all three work, with a made-up patient.

**Passed if** they did all four without a hint: the question is on the form for a new patient, "Unfinished visits" is on the page that opens first, and the visit asks for "Next appointment" and can't be finished before it is done or skipped with a reason.

For you only, if you must help: all of it is under **Clinic setup**, in *Patient form*, *Start page* and *Steps of a visit*, and nothing counts before **Switch on**. The practice login is an administrator, so in task 2 they must choose *For: Administrator*. If they choose another role and wonder why nothing changes, that is a finding, not their mistake.

## Afterwards

Delete their clinic, with the same name still set:

```sh
docker compose down -v
rm -f "bin/look-$COMPOSE_PROJECT_NAME"
unset COMPOSE_PROJECT_NAME
```

Write the result here, without names:

| | Person 1 | Person 2 |
|---|---|---|
| Date, their work, language | | |
| Task 1 | | |
| Task 2 | | |
| Task 3 | | |
| Task 4 | | |
| Where they stopped or misread something | | |

S2 is over when both columns say "passed". What did not pass becomes a task before S3.
