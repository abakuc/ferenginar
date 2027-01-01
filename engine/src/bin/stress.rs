//! Stress market, revision 3. See specs/stress.md.
//! Derives one whole game and every expected answer before anything is sent.
//! Where the specification leaves a term open this module fixes it: a refusal
//! drawn in a step uses the drawn accounts and one unit, and repeated or
//! changed instructions refer to the latest confirmed transfer or hold.
#![cfg_attr(target_arch = "wasm32", no_main)]
#[path = "../draw.rs"]
mod draw;
use draw::draw;
use std::cell::RefCell;

#[cfg(not(target_arch = "wasm32"))]
fn main() {}

const ISSUE: u64 = 1_000_000_000;
/// Issued to a participant after each overspend in the tour.
const TOP_UP: u64 = 10;
/// The most that can exist outside the treasury before the closing part.
const OUTSIDE: u64 = 4 * ISSUE + 2 * TOP_UP;

#[derive(Clone, Copy, PartialEq, Debug)]
#[repr(u64)]
enum Kind {
    Skip,
    Ledger,
    Account,
    Transfer,
    Reserve,
    Post,
    Partial,
    Void,
}
#[derive(Clone, Copy, PartialEq, Debug)]
#[repr(u64)]
enum Expect {
    Skip,
    Accepted,
    Conflict,
    Denied,
    Refused,
}
/// The table row an instruction exercises, or the reason a step sent nothing.
#[derive(Clone, Copy, PartialEq, Eq, Hash, Debug)]
#[repr(u64)]
enum Case {
    Ledger,
    Account,
    Transfer,
    Hold,
    Capture,
    Reduced,
    Cancel,
    Repeat,
    ChangedAmount,
    SecondResolution,
    ReducedEqual,
    ReducedAbove,
    MissingHold,
    SameAccount,
    TooWide,
    Widest,
    OverLimit,
    OtherToken,
    Overspend,
    OverspendHold,
    RefusedRepeat,
    RefusedChange,
    NoFunds,
    ZeroAmount,
    NoHold,
    HoldTooSmall,
}
/// Why the engine refused, as the ledger lists it.
#[derive(Clone, Copy, PartialEq, Debug)]
#[repr(u64)]
enum Reason {
    None,
    Funds,
    Captured,
    Cancelled,
}
/// Debits and credits, posted then pending.
type Totals = [u64; 4];

#[derive(Clone, Copy, Debug)]
struct Row {
    part: u64,
    step: u64,
    kind: Kind,
    case: Case,
    expect: Expect,
    id: u64,
    from: usize,
    to: usize,
    amount: u64,
    // 1 is 2^96 + 1 and 2 is 2^96. Neither fits the amount field.
    wide: u64,
    pending: u64,
    reason: Reason,
    accounts: u64,
    journal: u64,
    refused: u64,
    totals: [Totals; 5],
}
#[derive(Clone, Copy)]
struct Debit {
    id: u64,
    kind: Kind,
    from: usize,
    to: usize,
    amount: u64,
}
struct Game {
    rows: Vec<Row>,
    open: Vec<Debit>,
    latest: Option<Debit>,
    resolved: (u64, Reason),
    totals: [Totals; 5],
    accounts: u64,
    journal: u64,
    refused: u64,
    next: u64,
    spent: u64,
    limit: u64,
    part: u64,
    step: u64,
}

impl Game {
    fn id(&mut self) -> u64 {
        self.next += 1;
        self.next
    }
    fn available(&self, n: usize) -> u64 {
        let [debits, credits, held, _] = self.totals[n];
        credits - debits - held
    }
    fn push(&mut self, kind: Kind, case: Case, expect: Expect, d: Debit, pending: u64, wide: u64) {
        if expect == Expect::Accepted && case != Case::Repeat {
            self.journal += 1;
        }
        let reason = match case {
            Case::Overspend | Case::OverspendHold => Reason::Funds,
            Case::SecondResolution => self.resolved.1,
            _ => Reason::None,
        };
        self.rows.push(Row {
            part: self.part,
            step: self.step,
            kind,
            case,
            expect,
            id: d.id,
            from: d.from,
            to: d.to,
            amount: d.amount,
            wide,
            pending,
            reason,
            accounts: self.accounts,
            journal: self.journal,
            refused: self.refused,
            totals: self.totals,
        });
    }
    fn skip(&mut self, case: Case) {
        self.push(Kind::Skip, case, Expect::Skip, NONE, 0, 0);
    }
    fn debit(&mut self, kind: Kind, id: u64, from: usize, to: usize, amount: u64) {
        assert!(amount > 0 && from != to);
        assert!(from == 0 || self.available(from) >= amount);
        self.spent += amount;
        assert!(self.spent <= self.limit);
        // The closing part must be the only one to reach the limit.
        assert!(self.part == 3 || self.spent < self.limit);
        let d = Debit {
            id,
            kind,
            from,
            to,
            amount,
        };
        let (side, case) = if kind == Kind::Reserve {
            self.open.push(d);
            (2, Case::Hold)
        } else {
            (0, Case::Transfer)
        };
        self.totals[from][side] += amount;
        self.totals[to][side + 1] += amount;
        self.latest = Some(d);
        self.push(kind, case, Expect::Accepted, d, 0, 0);
    }
    fn resolve(&mut self, index: usize, kind: Kind, amount: u64) {
        let hold = self.open.remove(index);
        let (case, posted) = match kind {
            Kind::Post => (Case::Capture, hold.amount),
            Kind::Partial => (Case::Reduced, amount),
            _ => (Case::Cancel, 0),
        };
        assert!(kind != Kind::Partial || (amount > 0 && amount < hold.amount));
        self.totals[hold.from][2] -= hold.amount;
        self.totals[hold.to][3] -= hold.amount;
        self.totals[hold.from][0] += posted;
        self.totals[hold.to][1] += posted;
        let reason = if kind == Kind::Void {
            Reason::Cancelled
        } else {
            Reason::Captured
        };
        self.resolved = (hold.id, reason);
        let id = self.id();
        let amount = if kind == Kind::Partial { amount } else { 0 };
        self.push(
            kind,
            case,
            Expect::Accepted,
            Debit {
                id,
                kind,
                amount,
                ..NONE
            },
            hold.id,
            0,
        );
    }
    fn repeat(&mut self) {
        let d = self.latest.expect("issued funds");
        self.push(d.kind, Case::Repeat, Expect::Accepted, d, 0, 0);
    }
    /// Sends one instruction that must fail. Returns its request ID.
    fn refuse(&mut self, case: Case, from: usize, to: usize, hold: Option<Debit>) -> u64 {
        if case == Case::ChangedAmount {
            let mut d = self.latest.expect("issued funds");
            d.amount += 1;
            self.push(d.kind, case, Expect::Conflict, d, 0, 0);
            return d.id;
        }
        let id = self.id();
        let mut d = Debit {
            id,
            kind: Kind::Transfer,
            from,
            to,
            amount: 1,
        };
        let (mut expect, mut wide, mut pending) = (Expect::Conflict, 0, 0);
        match case {
            Case::SecondResolution | Case::MissingHold => {
                d = Debit { id, ..NONE };
                d.kind = Kind::Post;
                // Request zero is never issued, so it names no hold.
                if case == Case::SecondResolution {
                    pending = self.resolved.0;
                    assert!(pending != 0);
                    // The ledger keeps this ID, as it does after an overspend.
                    expect = Expect::Refused;
                    self.refused += 1;
                }
            }
            Case::ReducedEqual | Case::ReducedAbove => {
                let held = hold.expect("open hold");
                d = Debit { id, ..NONE };
                d.kind = Kind::Partial;
                d.amount = held.amount + u64::from(case == Case::ReducedAbove);
                pending = held.id;
            }
            Case::SameAccount => d.to = from,
            Case::TooWide => wide = 1,
            Case::Widest => {
                wide = 2;
                expect = Expect::Denied;
            }
            Case::OtherToken => {}
            _ => unreachable!(),
        }
        if wide != 0 {
            d.amount = 0;
        }
        self.push(d.kind, case, expect, d, pending, wide);
        id
    }
    /// Pays or holds one unit more than the participant has. The ledger refuses
    /// it, keeps the request ID and counts nothing towards the limit.
    fn overspend(&mut self, kind: Kind, from: usize, to: usize) -> Debit {
        let d = Debit {
            id: self.id(),
            kind,
            from,
            to,
            amount: self.available(from) + 1,
        };
        // Otherwise the hourly limit would answer first.
        assert!(from != 0 && from != to && self.spent + d.amount <= self.limit);
        self.refused += 1;
        let case = if kind == Kind::Reserve {
            Case::OverspendHold
        } else {
            Case::Overspend
        };
        self.push(kind, case, Expect::Refused, d, 0, 0);
        d
    }
    fn opening(&mut self) {
        let d = Debit {
            id: self.id(),
            ..NONE
        };
        self.push(Kind::Ledger, Case::Ledger, Expect::Accepted, d, 0, 0);
        for to in 0..5 {
            let id = self.id();
            self.accounts += 1;
            self.push(
                Kind::Account,
                Case::Account,
                Expect::Accepted,
                Debit { id, to, ..NONE },
                0,
                0,
            );
        }
        for to in 1..5 {
            let id = self.id();
            self.debit(Kind::Transfer, id, 0, to, ISSUE);
        }
    }
    fn tour(&mut self) {
        let id = self.id();
        self.debit(Kind::Transfer, id, 1, 2, 100);
        self.repeat();
        self.refuse(Case::ChangedAmount, 1, 2, None);
        let id = self.id();
        self.debit(Kind::Reserve, id, 2, 3, 70);
        let hold = self.open.last().copied();
        let mut free = vec![
            self.refuse(Case::ReducedEqual, 0, 0, hold),
            self.refuse(Case::ReducedAbove, 0, 0, hold),
            self.refuse(Case::MissingHold, 0, 0, None),
        ];
        self.resolve(0, Kind::Partial, 41);
        let id = self.id();
        self.debit(Kind::Reserve, id, 3, 4, 50);
        self.resolve(0, Kind::Post, 0);
        let hold = self.resolved.0;
        let again = Debit {
            id: self.refuse(Case::SecondResolution, 0, 0, None),
            ..NONE
        };
        let id = self.id();
        self.debit(Kind::Reserve, id, 4, 1, 30);
        self.resolve(0, Kind::Void, 0);
        for case in [
            Case::SameAccount,
            Case::TooWide,
            Case::Widest,
            Case::OtherToken,
        ] {
            free.push(self.refuse(case, 1, 2, None));
        }
        for id in free {
            self.debit(Kind::Transfer, id, 1, 2, 1);
        }
        // Afterwards the payer has enough. The refusal must still stand.
        for (kind, from, to) in [(Kind::Transfer, 1, 2), (Kind::Reserve, 3, 4)] {
            let d = self.overspend(kind, from, to);
            let id = self.id();
            self.debit(Kind::Transfer, id, 0, from, TOP_UP);
            assert!(self.available(from) >= d.amount);
            self.push(kind, Case::RefusedRepeat, Expect::Refused, d, 0, 0);
            let changed = Debit { amount: 1, ..d };
            self.push(kind, Case::RefusedChange, Expect::Conflict, changed, 0, 0);
        }
        // The second capture stays refused, and its ID cannot cancel instead.
        for (kind, case, expect) in [
            (Kind::Post, Case::RefusedRepeat, Expect::Refused),
            (Kind::Void, Case::RefusedChange, Expect::Conflict),
        ] {
            self.push(kind, case, expect, again, hold, 0);
        }
    }
    fn act(&mut self, d: [u64; 6]) {
        let action = d[0] % 16;
        let from = 1 + (d[1] % 4) as usize;
        let to = (0..5)
            .filter(|n| *n != from)
            .nth((d[2] % 4) as usize)
            .expect("four others");
        let index = (!self.open.is_empty()).then(|| (d[5] % self.open.len() as u64) as usize);
        match action {
            0..=7 => {
                let funds = self.available(from);
                if funds == 0 {
                    return self.skip(Case::NoFunds);
                }
                let amount = match d[3] % 4 {
                    0 => 1,
                    1 => funds,
                    2 => funds - 1,
                    _ => 1 + d[4] % funds,
                };
                if amount == 0 {
                    return self.skip(Case::ZeroAmount);
                }
                let id = self.id();
                let kind = if action < 4 {
                    Kind::Transfer
                } else {
                    Kind::Reserve
                };
                self.debit(kind, id, from, to, amount);
            }
            8..=11 => {
                let Some(index) = index else {
                    return self.skip(Case::NoHold);
                };
                let held = self.open[index].amount;
                match action {
                    10 if held < 2 => self.skip(Case::HoldTooSmall),
                    10 => self.resolve(index, Kind::Partial, 1 + d[4] % (held - 1)),
                    11 => self.resolve(index, Kind::Void, 0),
                    _ => self.resolve(index, Kind::Post, 0),
                }
            }
            12 => self.repeat(),
            _ if d[4] % 10 >= 8 => {
                let kind = if d[4] % 10 == 8 {
                    Kind::Transfer
                } else {
                    Kind::Reserve
                };
                self.overspend(kind, from, to);
            }
            _ => {
                let case = [
                    Case::ChangedAmount,
                    Case::SecondResolution,
                    Case::ReducedEqual,
                    Case::ReducedAbove,
                    Case::MissingHold,
                    Case::SameAccount,
                    Case::TooWide,
                    Case::Widest,
                ][(d[4] % 10) as usize];
                let hold = index.map(|i| self.open[i]);
                if matches!(case, Case::ReducedEqual | Case::ReducedAbove) && hold.is_none() {
                    return self.skip(Case::NoHold);
                }
                self.refuse(case, from, to, hold);
            }
        }
    }
    fn closing(&mut self) {
        while !self.open.is_empty() {
            self.resolve(0, Kind::Void, 0);
        }
        let left = self.limit - self.spent;
        for (amount, within) in [(left + 1, false), (left, true), (1, false)] {
            let id = self.id();
            if within {
                self.debit(Kind::Transfer, id, 0, 1, amount);
            } else {
                let d = Debit {
                    id,
                    kind: Kind::Transfer,
                    from: 0,
                    to: 1,
                    amount,
                };
                self.push(d.kind, Case::OverLimit, Expect::Denied, d, 0, 0);
            }
        }
    }
}
const NONE: Debit = Debit {
    id: 0,
    kind: Kind::Skip,
    from: 0,
    to: 0,
    amount: 0,
};

fn play(seed: u64, game: u32, steps: u32, limit: u64) -> Vec<Row> {
    let mut g = Game {
        rows: Vec::new(),
        open: Vec::new(),
        latest: None,
        resolved: (0, Reason::None),
        totals: [[0; 4]; 5],
        accounts: 0,
        journal: 0,
        refused: 0,
        next: 0,
        spent: 0,
        limit,
        part: 0,
        step: 0,
    };
    g.opening();
    g.part = 1;
    g.tour();
    g.part = 2;
    for step in 0..steps {
        g.step = u64::from(step) + 1;
        let first = u64::from(step) * 6;
        g.act(std::array::from_fn(|n| draw(seed, game, first + n as u64)));
    }
    g.part = 3;
    g.step = 0;
    g.closing();
    g.rows
}

thread_local! { static ROWS: RefCell<Vec<Row>> = const { RefCell::new(Vec::new()) }; }

/// Returns the number of rows, or zero when the inputs are out of bounds.
#[no_mangle]
pub extern "C" fn start_stress(seed: u64, game: u32, steps: u32, limit: u64) -> u32 {
    // Those units can move at most once per step.
    let bound = (u64::from(steps) + 2) * OUTSIDE;
    let rows = if !(1..=8).contains(&game) || !(1..=200).contains(&steps) || limit <= bound {
        Vec::new()
    } else {
        play(seed, game, steps, limit)
    };
    let count = rows.len() as u32;
    ROWS.with(|r| *r.borrow_mut() = rows);
    count
}

/// Reads one field of a derived row. MAX marks an invalid position.
#[no_mangle]
pub extern "C" fn stress_field(row: u32, field: u32) -> u64 {
    ROWS.with(|rows| {
        let rows = rows.borrow();
        let Some(r) = rows.get(row as usize) else {
            return u64::MAX;
        };
        match field {
            0 => r.part,
            1 => r.step,
            2 => r.kind as u64,
            3 => r.case as u64,
            4 => r.expect as u64,
            5 => r.id,
            6 => r.from as u64,
            7 => r.to as u64,
            8 => r.amount,
            9 => r.wide,
            10 => r.pending,
            11 => r.accounts,
            12 => r.journal,
            13 => r.refused,
            14..=33 => {
                let n = (field - 14) as usize;
                r.totals[n / 4][n % 4]
            }
            34 => r.reason as u64,
            _ => u64::MAX,
        }
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::{HashMap, HashSet};
    const LIMIT: u64 = 1_000_000_000_000;

    #[test]
    fn every_prefix_balances_and_stays_funded() {
        let mut seen: HashMap<Case, u32> = HashMap::new();
        for seed in 0..400 {
            for game in [1, 8] {
                let rows = play(seed, game, 200, LIMIT);
                assert!(rows.len() <= 1024);
                let (mut before, mut journal, mut refused) = ([[0; 4]; 5], 0, 0);
                for r in &rows {
                    *seen.entry(r.case).or_default() += 1;
                    for side in [0, 2] {
                        let debits: u64 = r.totals.iter().map(|t| t[side]).sum();
                        let credits: u64 = r.totals.iter().map(|t| t[side + 1]).sum();
                        assert_eq!(debits, credits);
                    }
                    // No account is ever in minus on its normal side.
                    assert!(r.totals[0][1] + r.totals[0][3] <= r.totals[0][0]);
                    assert!(r.part == 3 || r.totals[0][0] - r.totals[0][1] <= OUTSIDE);
                    for t in &r.totals[1..] {
                        assert!(t[0] + t[2] <= t[1]);
                    }
                    let adds = r.expect == Expect::Accepted && r.case != Case::Repeat;
                    assert_eq!(r.journal, journal + u64::from(adds));
                    if !adds {
                        assert_eq!(r.totals, before);
                    }
                    let overspent = matches!(r.case, Case::Overspend | Case::OverspendHold);
                    let new = overspent || r.case == Case::SecondResolution;
                    assert_eq!(r.refused, refused + u64::from(new));
                    assert_eq!(r.reason != Reason::None, new);
                    if overspent {
                        let [debits, credits, held, _] = before[r.from];
                        assert_eq!(r.amount, credits - debits - held + 1);
                    }
                    (before, journal, refused) = (r.totals, r.journal, r.refused);
                }
                assert!(before.iter().all(|t| t[2] == 0 && t[3] == 0));
            }
        }
        // Every row and skip reason is reachable.
        assert_eq!(seen.len(), Case::HoldTooSmall as usize + 1, "{seen:?}");
    }
    #[test]
    fn tour_covers_every_answer_for_any_seed() {
        for seed in [0, 42, u64::MAX] {
            let rows = play(seed, 1, 1, LIMIT);
            let seen: HashSet<_> = rows
                .iter()
                .filter(|r| r.part != 2)
                .map(|r| r.case as u64)
                .collect();
            assert!((0..=Case::RefusedChange as u64).all(|c| seen.contains(&c)));
        }
    }
    #[test]
    fn requests_are_new_reused_or_repeated_on_purpose() {
        let rows = play(42, 1, 200, LIMIT);
        let mut accepted = HashSet::new();
        let mut refused = HashSet::new();
        let mut burned = HashSet::new();
        for r in rows.iter().filter(|r| r.expect != Expect::Skip) {
            // The ledger keeps the ID of what it refused, and nothing reuses it.
            let again = matches!(r.case, Case::RefusedRepeat | Case::RefusedChange);
            assert_eq!(burned.contains(&r.id), again);
            if r.expect == Expect::Refused {
                burned.insert(r.id);
            }
            if burned.contains(&r.id) {
                continue;
            }
            let known = matches!(r.case, Case::Repeat | Case::ChangedAmount);
            assert_eq!(accepted.contains(&r.id), known);
            assert!(r.id != 0);
            if r.expect == Expect::Accepted {
                refused.remove(&r.id);
                accepted.insert(r.id);
            } else if !known {
                assert!(refused.insert(r.id));
            }
        }
    }
    #[test]
    fn closing_meets_the_limit_exactly() {
        let rows = play(7, 2, 200, LIMIT);
        let spent: u64 = rows
            .iter()
            .filter(|r| matches!(r.case, Case::Transfer | Case::Hold))
            .map(|r| r.amount)
            .sum();
        assert_eq!(spent, LIMIT);
        let end: Vec<_> = rows[rows.len() - 3..].iter().map(|r| r.expect).collect();
        assert_eq!(end, [Expect::Denied, Expect::Accepted, Expect::Denied]);
    }
    #[test]
    fn bounds_and_fields() {
        for (game, steps, limit) in [
            (0, 1, LIMIT),
            (9, 1, LIMIT),
            (1, 0, LIMIT),
            (1, 201, LIMIT),
            (1, 200, 202 * OUTSIDE),
        ] {
            assert_eq!(start_stress(42, game, steps, limit), 0);
        }
        assert!(start_stress(42, 8, 200, LIMIT) > 200);
        let n = start_stress(42, 1, 10, LIMIT);
        assert!(n > 40);
        assert_eq!(stress_field(n, 0), u64::MAX);
        assert_eq!(stress_field(0, 13), 0);
        assert_eq!(stress_field(0, 35), u64::MAX);
        // After the first issue the treasury owes it and one participant has it.
        assert_eq!(stress_field(6, 14), ISSUE);
        assert_eq!(stress_field(6, 14 + 4 + 1), ISSUE);
    }
}
