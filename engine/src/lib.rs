//! A single isolated model instance. One ordered stream per instance.
use std::cell::RefCell;

pub const PLAYERS: u32 = 4;
const ISSUE: i64 = 1_000_000_000;
const PRICE: i64 = 300_000_000;
const RENT: i64 = 50_000_000;

#[derive(Default)]
struct Market {
    seed: u64,
    game: u32,
    index: u32,
    positions: [i64; 5],
    owners: [usize; 4],
}

fn site(seed: u64, game: u32, turn: u32) -> usize {
    let mut x = seed
        .wrapping_add(u64::from(game).wrapping_mul(0x9e3779b97f4a7c15))
        .wrapping_add(u64::from(turn));
    x = (x ^ (x >> 30)).wrapping_mul(0xbf58476d1ce4e5b9);
    x = (x ^ (x >> 27)).wrapping_mul(0x94d049bb133111eb);
    ((x ^ (x >> 31)) & 3) as usize
}

impl Market {
    // Encoded as amount:32, kind:8, site:8, from:8, to:8. Zero is refusal
    // of an invalid stream position and is never an economic event.
    fn step(&mut self, index: u32) -> u64 {
        if self.game == 0 || self.game > 64 || index != self.index || index >= PLAYERS + 10_000 {
            return 0;
        }
        let player = (index % PLAYERS + 1) as usize;
        let (kind, lot, from, to, amount) = if index < PLAYERS {
            (1, 0, 0, player, ISSUE)
        } else {
            let slot = site(self.seed, self.game, index - PLAYERS);
            let owner = self.owners[slot];
            let due = if owner == 0 { PRICE } else { RENT };
            if owner == player {
                (4, slot + 1, player, player, 0)
            } else if self.positions[player] < due {
                (5, slot + 1, player, owner, 0)
            } else if owner == 0 {
                self.owners[slot] = player;
                (2, slot + 1, player, 0, due)
            } else {
                (3, slot + 1, player, owner, due)
            }
        };
        if amount != 0 {
            self.positions[from] -= amount;
            self.positions[to] += amount;
        }
        self.index += 1;
        ((amount as u64) << 32)
            | (kind << 24)
            | ((lot as u64) << 16)
            | ((from as u64) << 8)
            | to as u64
    }
}

thread_local! { static INSTANCE:RefCell<Market>=RefCell::default(); }

#[no_mangle]
pub extern "C" fn start_game(seed: u64, game: u32) {
    INSTANCE.with(|s| {
        *s.borrow_mut() = Market {
            seed,
            game,
            ..Market::default()
        }
    });
}

#[no_mangle]
pub extern "C" fn next_event(index: u32) -> u64 {
    INSTANCE.with(|s| s.borrow_mut().step(index))
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn every_prefix_is_balanced_and_titles_never_move() {
        let mut seen = [false; 6];
        for seed in [0, 42, u64::MAX] {
            for game in 1..=64 {
                let mut m = Market {
                    seed,
                    game,
                    ..Market::default()
                };
                for i in 0..504 {
                    let owners = m.owners;
                    let before = m.positions;
                    let word = m.step(i);
                    let kind = ((word >> 24) & 255) as usize;
                    seen[kind] = true;
                    assert_eq!(m.positions.iter().sum::<i64>(), 0);
                    assert!(m.positions[1..].iter().all(|n| *n >= 0));
                    for (a, b) in owners.iter().zip(m.owners) {
                        assert!(*a == 0 || *a == b);
                    }
                    if kind == 4 || kind == 5 {
                        assert_eq!(m.positions, before);
                        assert_eq!(m.owners, owners);
                    }
                    assert_eq!(m.step(i), 0);
                    assert_eq!(m.step(i + 2), 0);
                }
            }
        }
        assert_eq!(seen, [false, true, true, true, true, true]);
    }
    #[test]
    fn invalid_game_and_restart() {
        start_game(42, 0);
        assert_eq!(next_event(0), 0);
        start_game(42, 1);
        let a = next_event(0);
        assert_eq!(a >> 32, ISSUE as u64);
        start_game(42, 1);
        assert_eq!(next_event(0), a);
    }
}
