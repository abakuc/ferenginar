# First market proof packet

Check the syntax with Allium 3.0.3. The manifest binds the source, initial
state and six single-guard removals for the portable Bend 2.0.37 evaluator.
The evaluator must independently require both transitions and their source
stages. Removing any funds, matching or scope guard must produce a rejected
proof. A runner without the pinned ARM64 BendTT kernel cannot issue a pass.

The finite state records one site through one acquisition and one rent.
It assumes checked inputs. It cannot prove the Rust generator, monetary
arithmetic, delivery, operating system scheduling or a deployed system.
A successful replay is comparison evidence only.

## Explorer and playback

The second entry models a sealed viewer, paused inspection, running ticks
and completion. Eight negative controls remove comparison or prefix guards.
Run the same protected finite gate on both entries. The two self-transitions
(Tick and Seek) intentionally abstract away the actual event number.
See [the contract](../specs/playback.md) for assumptions and concrete tests.
This model was added after the original static explorer and before playback.

## Terminal home

The [launcher contract](../specs/home.md) covers selection of a known action
and successful exit. Three additional controls remove the selection,
allowlist and exit guards one at a time. These checks cover one invocation.
They give no authority to an animation, a timer or an external command.

## EV-01

The [energy model](../specs/energy.allium) represents one positive interval.
Measure requires ordered evidence from a dedicated register. Price requires
eligibility and exact arithmetic. Four single-guard removals exercise these
obligations. Invalid intervals and unresolved credits cannot advance to priced.
The model assumes correct classification. Wasm arithmetic, duplicate detection,
digest binding and connected readback require separate implementation checks.

## Stress market

The [stress model](../specs/stress.allium) represents one instruction. Send
requires an instruction derived beforehand and inside its grant. Pass requires
the answer, balances and journal to have been compared. Five single-guard
removals exercise these obligations. The [separate record](stress-manifest.json)
is proposed and is not registered with the protected gate.

## Money lab

The [money model](../specs/money.allium) represents one event. Apply requires
a permitted and funded event. Agree requires matching books and an explained
change in money. Four single-guard removals exercise these obligations. The
[separate record](money-manifest.json) is proposed and is not registered with
the protected gate.
