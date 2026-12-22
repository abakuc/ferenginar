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
