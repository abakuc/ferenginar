# Optional Mermaid terminal helper

The standalone helper reads one Mermaid diagram (up to 4096 bytes) on
standard input and writes Unicode text to standard output. It can be run
independently of Ferenginar. Source for this small wrapper is MIT.

The optional executable incorporates [graphs-tui 0.4.0](https://crates.io/crates/graphs-tui/0.4.0)
under [AGPL-3.0-or-later](https://github.com/decisiongraph/graphs-tui/blob/8e353a714a1b8793dbb453844189df1b8c87531f/LICENSE).
Treat that executable separately from MIT-only artifacts. No compiled helper
is distributed here. The default explorer builds without this dependency.
