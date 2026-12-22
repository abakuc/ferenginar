use serde::Deserialize;
use std::io::{self, BufRead};

#[derive(Deserialize)]
struct Header {
    config: Config,
    scale: u8,
}
#[derive(Deserialize)]
struct Config {
    seed: String,
    games: usize,
    turns: usize,
}

#[derive(Deserialize, Debug, Clone, Copy, PartialEq)]
#[serde(rename_all = "lowercase")]
pub enum Kind {
    Issue,
    Purchase,
    Rent,
    Stay,
    Decline,
}
#[derive(Deserialize, Clone)]
pub struct Event {
    pub index: usize,
    pub kind: Kind,
    pub from: usize,
    pub to: usize,
    pub site: usize,
    amount: String,
    #[serde(skip)]
    pub after: [i64; 5],
}
#[derive(Deserialize)]
struct Summary {
    positions: [String; 5],
    owners: [usize; 4],
}
#[derive(Default)]
pub struct Market {
    pub events: Vec<Event>,
    pub counts: [usize; 5],
    pub owners: [usize; 4],
    pub positions: [i64; 5],
    pub flows: [[i64; 5]; 5],
}
pub struct Run {
    pub seed: u64,
    pub turns: usize,
    pub games: Vec<Market>,
}

pub fn units(n: i64) -> String {
    let v = n.unsigned_abs();
    let mut s = format!(
        "{}{}.{:07}",
        if n < 0 { "-" } else { "" },
        v / 10_000_000,
        v % 10_000_000
    );
    while s.ends_with('0') {
        s.pop();
    }
    if s.ends_with('.') {
        s.pop();
    }
    s
}

pub fn read(input: impl BufRead) -> io::Result<Run> {
    let mut lines = input.lines();
    let mut next = || lines.next().ok_or(io::ErrorKind::UnexpectedEof)?;
    let invalid = || io::Error::new(io::ErrorKind::InvalidData, "invalid market stream");
    let h: Header = serde_json::from_str(&next()?)?;
    let Config { seed, games, turns } = h.config;
    if h.scale != 7
        || !(1..=64).contains(&games)
        || !(1..=10000).contains(&turns)
        || games * turns > 100000
    {
        return Err(invalid());
    }
    let mut run = Run {
        seed: seed.parse().map_err(|_| invalid())?,
        turns,
        games: vec![],
    };
    for _ in 0..games {
        let mut g = Market::default();
        for i in 0..turns + 4 {
            let mut e: Event = serde_json::from_str(&next()?)?;
            if e.index != i || e.from > 4 || e.to > 4 || e.site > 4 {
                return Err(invalid());
            }
            let amount = i64::from(e.amount.parse::<u32>().map_err(|_| invalid())?);
            g.positions[e.from] -= amount;
            g.flows[e.from][e.to] += amount;
            g.positions[e.to] += amount;
            e.after = g.positions;
            g.counts[e.kind as usize] += 1;
            g.events.push(e);
        }
        let summary: Summary = serde_json::from_str(&next()?)?;
        if summary.positions != g.positions.map(|v| v.to_string())
            || summary.owners.iter().any(|&id| id > 4)
        {
            return Err(invalid());
        }
        g.owners = summary.owners;
        run.games.push(g);
    }
    if lines.next().is_some() {
        return Err(invalid());
    }
    Ok(run)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::play::Playback;
    use crossterm::event::KeyCode as Key;

    #[test]
    #[ignore = "make verify-tui supplies a freshly generated trace"]
    fn every_playback_prefix() {
        let trace = std::fs::read(std::env::var("PLAYBACK_FIXTURE").unwrap()).unwrap();
        let run = read(&trace[..]).unwrap();
        assert_eq!((run.seed, run.games.len(), run.turns), (42, 4, 500));
        for g in &run.games {
            let mut p = Playback::new(g, 0, false);
            p.tick(g);
            assert_eq!(p.index(), 0);
            assert!(!p.playing);
            p.key(Key::Char(' '), g);
            let mut balances = [0i64; 5];
            let mut flows = [[0i64; 5]; 5];
            let mut counts = [0usize; 5];
            let mut owners = [0usize; 4];
            for (i, e) in g.events.iter().enumerate() {
                if i > 0 {
                    p.tick(g);
                }
                let amount = e.amount.parse::<i64>().unwrap();
                balances[e.from] -= amount;
                balances[e.to] += amount;
                flows[e.from][e.to] += amount;
                if e.kind == Kind::Purchase {
                    owners[e.site - 1] = e.from;
                }
                counts[e.kind as usize] += 1;
                assert_eq!(p.index(), i);
                assert_eq!(p.prefix.events.len(), i + 1);
                assert_eq!(p.prefix.positions, balances);
                assert_eq!(p.prefix.flows, flows);
                assert_eq!(p.prefix.owners, owners);
                assert_eq!(p.prefix.counts, counts);
                assert!(p
                    .diagram
                    .contains(&format!("{:?} {}", e.kind, units(amount))));
                assert_eq!(p.playing, i + 1 < g.events.len());
            }
            p.tick(g);
            assert_eq!(p.index(), 503);
            p.key(Key::Char(' '), g);
            assert_eq!(p.index(), 0);
            assert!(p.playing);
            p.key(Key::Char('+'), g);
            assert_eq!(p.rate(), 8);
            assert_eq!(p.index(), 0);
            p.key(Key::Char(' '), g);
            p.tick(g);
            assert_eq!(p.index(), 0);
            p.key(Key::End, g);
            assert_eq!(p.prefix.flows, g.flows);
            p.key(Key::Char(' '), g);
            p.key(Key::Right, g);
            assert!(!p.playing);
            p.key(Key::Left, g);
            p.key(Key::Left, g);
            assert_eq!(p.index(), 0);
            assert_eq!(p.prefix.owners, [0; 4]);
            assert_eq!(p.prefix.positions, g.events[0].after);
        }
    }
}
