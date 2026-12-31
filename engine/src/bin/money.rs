//! Money lab, revision 1. See specs/money.md.
//! Derives one whole economy and every expected answer before anything is sent.
#![cfg_attr(target_arch = "wasm32", no_main)]
#[path = "../draw.rs"]
mod draw;
use draw::draw;
use std::cell::RefCell;

#[cfg(not(target_arch = "wasm32"))]
fn main() {}

const DOLLAR: u64 = 1_000_000;
/// One tenant's journal, refusals included.
const SLOTS: u64 = 1024;
/// Bank shares bought in the opening of system two.
const SHARES: u64 = 1000 * DOLLAR;
const ACCOUNTS: usize = 15;
// The central bank's book, then five accounts for each bank.
const SECURITIES: usize = 0;
const LENDING: usize = 1;
const DUE: usize = 3;
const RESERVES: usize = 5;
const LOANS: usize = 6;
const DEPOSITS: usize = 7;
const BORROWING: usize = 8;
const EQUITY: usize = 9;

fn of(account: usize, bank: usize) -> usize {
    account + 5 * bank
}
fn debit_normal(account: usize) -> bool {
    account < DUE || (account >= RESERVES && account % 5 < 2)
}

#[derive(Clone, Copy, PartialEq, Debug)]
#[repr(u64)]
enum Part {
    Opening,
    Stage,
    Period,
    Probe,
    Reverse,
}
#[derive(Clone, Copy, PartialEq, Debug)]
#[repr(u64)]
enum Kind {
    Skip,
    Ledger,
    Account,
    Transfer,
    Linked,
}
#[derive(Clone, Copy, PartialEq, Debug)]
#[repr(u64)]
enum Code {
    None,
    ExceedsCredits,
    ExceedsDebits,
    LinkedFailed,
}
#[derive(Clone, Copy, PartialEq, Eq, Hash, Debug)]
#[repr(u64)]
enum Case {
    Ledger,
    Account,
    Purchase,
    Shares,
    Loan,
    Payment,
    Settle,
    Borrow,
    Interest,
    Repayment,
    Default,
    Sale,
    Call,
    // Refused by the ledger.
    UnfundedPayment,
    Overpayment,
    ExcessWriteOff,
    ExcessSale,
    BankFailed,
    // Nothing is sent.
    Declined,
    NoPayment,
    NoInterest,
    NoRepayment,
    NoDefault,
}
#[derive(Clone, Copy, PartialEq, Debug, Default)]
struct Leg {
    debit: usize,
    credit: usize,
    amount: u64,
}
fn leg(debit: usize, credit: usize, amount: u64) -> Leg {
    Leg {
        debit,
        credit,
        amount,
    }
}
/// Posted debits and credits. The lab holds nothing.
type Totals = [[u64; 2]; ACCOUNTS];

#[derive(Clone, Copy, Debug)]
struct Row {
    part: Part,
    step: u64,
    bank: usize,
    event: u64,
    case: Case,
    kind: Kind,
    refused: bool,
    id: u64,
    legs: [Leg; 2],
    codes: [Code; 2],
    accounts: u64,
    journal: u64,
    refusals: u64,
    // The event is complete, so the books must agree.
    done: bool,
    // The amount was cut to what was available.
    limited: bool,
    totals: Totals,
}
struct Economy {
    rows: Vec<Row>,
    totals: Totals,
    part: Part,
    step: u64,
    bank: usize,
    event: u64,
    accounts: u64,
    journal: u64,
    refusals: u64,
    next: u64,
    spent: u64,
    failed: bool,
}

/// Applies the legs in order, as the ledger does. The debit side is checked
/// first, and a failed leg fails its partner.
fn post(totals: &Totals, legs: &[Leg]) -> Result<Totals, [Code; 2]> {
    let mut after = *totals;
    for (n, l) in legs.iter().enumerate() {
        assert!(l.amount > 0 && l.debit != l.credit);
        let [debits, credits] = after[l.debit];
        let cause = if !debit_normal(l.debit) && debits + l.amount > credits {
            Code::ExceedsCredits
        } else {
            let [debits, credits] = after[l.credit];
            if debit_normal(l.credit) && credits + l.amount > debits {
                Code::ExceedsDebits
            } else {
                Code::None
            }
        };
        if cause != Code::None {
            let mut codes = [Code::None; 2];
            codes[..legs.len()].fill(Code::LinkedFailed);
            codes[n] = cause;
            return Err(codes);
        }
        after[l.debit][0] += l.amount;
        after[l.credit][1] += l.amount;
    }
    Ok(after)
}

/// Ten percent of deposits, rounded up to a unit.
fn required(deposits: u64) -> u64 {
    deposits.div_ceil(10)
}
/// The most a bank may lend when reserves are the limit.
fn excess(reserves: u64, deposits: u64) -> u64 {
    reserves.saturating_sub(required(deposits))
}
/// Whether equity is at least 8 percent of loans after lending.
fn capital_allows(equity: u64, loans: u64, amount: u64) -> bool {
    equity * 100 >= (loans + amount) * 8
}

impl Economy {
    fn new() -> Self {
        let mut e = Economy {
            rows: Vec::new(),
            totals: [[0; 2]; ACCOUNTS],
            part: Part::Opening,
            step: 0,
            bank: 0,
            event: 0,
            accounts: 0,
            journal: 0,
            refusals: 0,
            next: 0,
            spent: 0,
            failed: false,
        };
        e.register(Kind::Ledger, Case::Ledger, 0);
        for account in 0..ACCOUNTS {
            e.accounts += 1;
            e.register(Kind::Account, Case::Account, account);
        }
        e
    }
    fn balance(&self, account: usize) -> u64 {
        let [debits, credits] = self.totals[account];
        if debit_normal(account) {
            debits - credits
        } else {
            credits - debits
        }
    }
    fn bank(&self, account: usize) -> u64 {
        self.balance(of(account, self.bank))
    }
    fn push(&mut self, kind: Kind, case: Case, legs: [Leg; 2]) -> &mut Row {
        self.rows.push(Row {
            part: self.part,
            step: self.step,
            bank: self.bank,
            event: self.event,
            case,
            kind,
            refused: false,
            id: self.next,
            legs,
            codes: [Code::None; 2],
            accounts: self.accounts,
            journal: self.journal,
            refusals: self.refusals,
            done: true,
            limited: false,
            totals: self.totals,
        });
        self.rows.last_mut().expect("just pushed")
    }
    fn register(&mut self, kind: Kind, case: Case, account: usize) {
        self.next += 1;
        self.journal += 1;
        self.push(kind, case, [leg(0, account, 0), Leg::default()]);
    }
    fn skip(&mut self, case: Case) {
        self.event += 1;
        self.push(Kind::Skip, case, [Leg::default(); 2]);
    }
    /// Sends one instruction of the current event and records the answer.
    fn send(&mut self, case: Case, legs: &[Leg]) -> &mut Row {
        self.next += 1;
        let answer = post(&self.totals, legs);
        match answer {
            Ok(after) => {
                self.totals = after;
                self.journal += 1;
                self.spent += legs.iter().map(|l| l.amount).sum::<u64>();
            }
            Err(_) => self.refusals += 1,
        }
        let mut both = [Leg::default(); 2];
        both[..legs.len()].copy_from_slice(legs);
        let kind = if legs.len() == 2 {
            Kind::Linked
        } else {
            Kind::Transfer
        };
        let row = self.push(kind, case, both);
        if let Err(codes) = answer {
            (row.refused, row.codes) = (true, codes);
        }
        row
    }
    fn event(&mut self, case: Case, legs: &[Leg]) -> &mut Row {
        self.event += 1;
        self.send(case, legs)
    }
    /// An event the rules permit and fund. The ledger must accept it.
    fn apply(&mut self, case: Case, legs: &[Leg]) -> &mut Row {
        let row = self.event(case, legs);
        assert!(!row.refused, "{case:?} was refused");
        row
    }

    fn purchase(&mut self, amount: u64) {
        let b = self.bank;
        self.apply(
            Case::Purchase,
            &[
                leg(SECURITIES, DUE + b, amount),
                leg(of(RESERVES, b), of(DEPOSITS, b), amount),
            ],
        );
    }
    fn lend(&mut self, amount: u64) {
        let b = self.bank;
        self.apply(Case::Loan, &[leg(of(LOANS, b), of(DEPOSITS, b), amount)]);
    }
    /// Pays a customer of the other bank, which takes two instructions.
    fn pay(&mut self, amount: u64) {
        let (b, other) = (self.bank, 1 - self.bank);
        self.apply(
            Case::Payment,
            &[
                leg(of(DEPOSITS, b), of(RESERVES, b), amount),
                leg(DUE + b, DUE + other, amount),
            ],
        )
        .done = false;
        let row = self.send(
            Case::Settle,
            &[leg(of(RESERVES, other), of(DEPOSITS, other), amount)],
        );
        assert!(!row.refused);
    }
    fn borrow(&mut self, amount: u64) {
        let b = self.bank;
        self.apply(
            Case::Borrow,
            &[
                leg(LENDING + b, DUE + b, amount),
                leg(of(RESERVES, b), of(BORROWING, b), amount),
            ],
        );
    }
    /// Takes an amount from deposits, or all of them if there are fewer.
    fn collect(&mut self, case: Case, none: Case, to: usize, wanted: u64) {
        let amount = wanted.min(self.bank(DEPOSITS));
        if amount == 0 {
            return self.skip(none);
        }
        let b = self.bank;
        self.apply(case, &[leg(of(DEPOSITS, b), of(to, b), amount)])
            .limited = amount < wanted;
    }

    /// Four instructions that would each put an account in minus.
    fn probe(&mut self) {
        (self.part, self.step, self.bank) = (Part::Probe, 0, 0);
        let amount = self.bank(RESERVES) + 1;
        let unfunded = [
            leg(of(DEPOSITS, 0), of(RESERVES, 0), amount),
            leg(DUE, DUE + 1, amount),
        ];
        let over = [leg(of(DEPOSITS, 0), of(LOANS, 0), self.bank(LOANS) + 1)];
        let write = [leg(of(EQUITY, 0), of(LOANS, 0), self.bank(EQUITY) + 1)];
        let amount = self.balance(SECURITIES) + 1;
        let sale = [
            leg(DUE, SECURITIES, amount),
            leg(of(DEPOSITS, 0), of(RESERVES, 0), amount),
        ];
        for (case, legs) in [
            (Case::UnfundedPayment, &unfunded[..]),
            (Case::Overpayment, &over[..]),
            (Case::ExcessWriteOff, &write[..]),
            (Case::ExcessSale, &sale[..]),
        ] {
            assert!(self.event(case, legs).refused, "{case:?} was accepted");
        }
    }

    /// System one. The bank that last received reserves lends its whole excess.
    fn reserve(&mut self, stages: u64) {
        self.purchase(10_000 * DOLLAR);
        self.part = Part::Stage;
        for stage in 1..=stages {
            let amount = excess(self.bank(RESERVES), self.bank(DEPOSITS));
            if amount == 0 {
                break;
            }
            self.step = stage;
            self.lend(amount);
            self.pay(amount);
            self.bank = 1 - self.bank;
        }
        self.probe();
        self.reverse(10_000 * DOLLAR);
    }
    /// Sells securities to customers of each bank, up to what its reserves can
    /// settle. Then each bank calls the fewest loans that restore the ratio.
    fn reverse(&mut self, mut amount: u64) {
        self.part = Part::Reverse;
        for bank in 0..2 {
            self.bank = bank;
            let sold = amount.min(self.bank(RESERVES));
            if sold > 0 {
                amount -= sold;
                self.apply(
                    Case::Sale,
                    &[
                        leg(DUE + bank, SECURITIES, sold),
                        leg(of(DEPOSITS, bank), of(RESERVES, bank), sold),
                    ],
                );
            }
        }
        assert!(amount == 0);
        for bank in 0..2 {
            self.bank = bank;
            let over = self.bank(DEPOSITS).saturating_sub(self.bank(RESERVES) * 10);
            if over > 0 {
                self.apply(
                    Case::Call,
                    &[leg(of(DEPOSITS, bank), of(LOANS, bank), over)],
                );
            }
        }
    }

    /// System two. Capital limits lending, and reserves are borrowed as needed.
    fn modern(&mut self, seed: u64, periods: u64, shares: u64) {
        for bank in 0..2 {
            self.bank = bank;
            self.purchase(10_000 * DOLLAR);
        }
        for bank in 0..2 {
            self.bank = bank;
            self.apply(
                Case::Shares,
                &[leg(of(DEPOSITS, bank), of(EQUITY, bank), shares)],
            );
        }
        self.probe();
        self.part = Part::Period;
        for period in 0..periods {
            self.step = period + 1;
            for bank in 0..2 {
                self.bank = bank;
                let d = std::array::from_fn(|n| draw(seed, bank as u32 + 1, period * 8 + n as u64));
                self.period(d);
                if self.failed {
                    return;
                }
            }
        }
    }
    fn period(&mut self, d: [u64; 8]) {
        let request = (1 + d[0] % 1000) * DOLLAR;
        let lent = capital_allows(self.bank(EQUITY), self.bank(LOANS), request);
        if lent {
            self.lend(request);
        } else {
            self.skip(Case::Declined);
        }
        if lent && d[1] % 2 == 1 {
            let short = request.saturating_sub(self.bank(RESERVES));
            if short > 0 {
                self.borrow(short);
            }
            self.pay(request);
        } else {
            self.skip(Case::NoPayment);
        }
        let interest = self.bank(LOANS) * 5 / 1000;
        self.collect(Case::Interest, Case::NoInterest, EQUITY, interest);
        let repaid = self.bank(LOANS) * (d[2] % 11) / 100;
        self.collect(Case::Repayment, Case::NoRepayment, LOANS, repaid);
        let wanted = (1 + d[4] % 100) * DOLLAR;
        let lost = wanted.min(self.bank(LOANS));
        if d[3] % 16 != 0 || lost == 0 {
            return self.skip(Case::NoDefault);
        }
        self.failed = lost > self.bank(EQUITY);
        let case = if self.failed {
            Case::BankFailed
        } else {
            Case::Default
        };
        let b = self.bank;
        let failed = self.failed;
        let row = self.event(case, &[leg(of(EQUITY, b), of(LOANS, b), lost)]);
        row.limited = lost < wanted;
        assert!(row.refused == failed);
    }
}

fn economy(system: u32, seed: u64, length: u32) -> Economy {
    let mut e = Economy::new();
    if system == 0 {
        e.reserve(u64::from(length));
    } else {
        e.modern(seed, u64::from(length), SHARES);
    }
    e
}

thread_local! { static ROWS: RefCell<Vec<Row>> = const { RefCell::new(Vec::new()) }; }

/// Returns the number of rows, or zero when the inputs are out of bounds or the
/// run would not fit the journal or the hourly limit.
#[no_mangle]
pub extern "C" fn start_money(system: u32, seed: u64, length: u32, limit: u64) -> u32 {
    let longest = if system == 0 { 300 } else { 60 };
    let mut rows = Vec::new();
    if system <= 1 && (1..=longest).contains(&length) {
        let e = economy(system, seed, length);
        if e.journal + e.refusals <= SLOTS && e.spent < limit {
            rows = e.rows;
        }
    }
    let count = rows.len() as u32;
    ROWS.with(|r| *r.borrow_mut() = rows);
    count
}

/// Reads one field of a derived row. MAX marks an invalid position.
#[no_mangle]
pub extern "C" fn money_field(row: u32, field: u32) -> u64 {
    ROWS.with(|rows| {
        let rows = rows.borrow();
        let Some(r) = rows.get(row as usize) else {
            return u64::MAX;
        };
        match field {
            0 => r.part as u64,
            1 => r.step,
            2 => r.bank as u64,
            3 => r.event,
            4 => r.case as u64,
            5 => r.kind as u64,
            6 => u64::from(r.refused),
            7 => r.id,
            8 => r.legs[0].debit as u64,
            9 => r.legs[0].credit as u64,
            10 => r.legs[0].amount,
            11 => r.legs[1].debit as u64,
            12 => r.legs[1].credit as u64,
            13 => r.legs[1].amount,
            14 => r.codes[0] as u64,
            15 => r.codes[1] as u64,
            16 => r.accounts,
            17 => r.journal,
            18 => r.refusals,
            19 => u64::from(r.done),
            20 => u64::from(r.limited),
            21..=50 => {
                let n = (field - 21) as usize;
                r.totals[n / 2][n % 2]
            }
            _ => u64::MAX,
        }
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::HashSet;
    const LIMIT: u64 = 1_000_000_000_000;

    fn at(t: &Totals, account: usize) -> i128 {
        let n = i128::from(t[account][0]) - i128::from(t[account][1]);
        if debit_normal(account) {
            n
        } else {
            -n
        }
    }
    fn deposits(t: &Totals) -> i128 {
        at(t, DEPOSITS) + at(t, of(DEPOSITS, 1))
    }
    /// Checks 6 to 9 on the model itself.
    fn consistent(e: &Economy) {
        let mut before = [[0; 2]; ACCOUNTS];
        let mut change = 0;
        for r in &e.rows {
            let t = &r.totals;
            for n in 0..ACCOUNTS {
                assert!(at(t, n) >= 0, "{r:?}");
            }
            assert_eq!(
                t.iter().map(|x| x[0]).sum::<u64>(),
                t.iter().map(|x| x[1]).sum::<u64>()
            );
            let amount = i128::from(r.legs[0].amount);
            if !r.refused {
                change += match r.case {
                    Case::Purchase | Case::Loan => amount,
                    Case::Shares | Case::Interest | Case::Repayment | Case::Sale | Case::Call => {
                        -amount
                    }
                    _ => 0,
                };
            }
            if !r.done {
                continue;
            }
            assert_eq!(deposits(t) - deposits(&before), change);
            (before, change) = (*t, 0);
            for b in 0..2 {
                let bank = |a| at(t, of(a, b));
                assert_eq!(bank(RESERVES), at(t, DUE + b));
                assert_eq!(bank(BORROWING), at(t, LENDING + b));
                assert_eq!(
                    bank(RESERVES) + bank(LOANS),
                    bank(DEPOSITS) + bank(BORROWING) + bank(EQUITY)
                );
            }
        }
        assert!(e.journal + e.refusals <= SLOTS && e.spent < LIMIT);
    }

    #[test]
    fn accounts_have_their_normal_side() {
        let debit: Vec<_> = (0..ACCOUNTS).filter(|n| debit_normal(*n)).collect();
        assert_eq!(debit, [0, 1, 2, 5, 6, 10, 11]);
    }
    #[test]
    fn published_example_is_reproduced() {
        let e = economy(0, 0, 300);
        consistent(&e);
        let expansion: Vec<_> = e
            .rows
            .iter()
            .filter(|r| r.part == Part::Stage || r.case == Case::Purchase)
            .collect();
        for (stage, dollars) in [
            (0, 10_000),
            (1, 19_000),
            (2, 27_100),
            (3, 34_390),
            (10, 68_619),
            (20, 89_058),
        ] {
            let last = expansion.iter().rfind(|r| r.step == stage).unwrap();
            let half = i128::from(DOLLAR) / 2;
            assert_eq!(
                (deposits(&last.totals) + half) / i128::from(DOLLAR),
                dollars
            );
        }
        let last = expansion.last().unwrap();
        assert_eq!((last.step, expansion.len()), (224, 673));
        assert_eq!(deposits(&last.totals), 100_000 * i128::from(DOLLAR) - 13);
        let moved: u64 = expansion
            .iter()
            .map(|r| r.legs[0].amount + r.legs[1].amount)
            .sum();
        assert_eq!(moved, 379_999_999_948);
        // Selling every security takes all money back out.
        assert!((0..ACCOUNTS).all(|n| at(&e.totals, n) == 0));
    }
    #[test]
    fn every_length_of_system_one_is_consistent() {
        for stages in 1..=60 {
            let e = economy(0, 0, stages);
            consistent(&e);
            assert_eq!(deposits(&e.totals), 0);
        }
    }
    #[test]
    fn modern_banks_stay_consistent_until_one_fails() {
        // The approved shares keep capital above the floor. Less capital also
        // reaches declined loans and failed banks.
        for shares in [SHARES, 200 * DOLLAR, 20 * DOLLAR] {
            let mut seen = HashSet::new();
            let mut limited = false;
            for seed in 0..600 {
                let mut e = Economy::new();
                e.modern(seed, 60, shares);
                consistent(&e);
                seen.extend(e.rows.iter().map(|r| r.case));
                limited |= e.rows.iter().any(|r| r.limited);
                let end = e.rows.last().unwrap();
                assert_eq!(e.failed, end.case == Case::BankFailed);
                assert_eq!(e.failed, end.refused);
                for r in e.rows.iter().filter(|r| r.case == Case::Loan) {
                    let b = r.bank;
                    assert!(at(&r.totals, of(EQUITY, b)) * 100 >= at(&r.totals, of(LOANS, b)) * 8);
                }
            }
            for case in [Case::Default, Case::NoDefault, Case::NoPayment] {
                assert!(seen.contains(&case), "{case:?}");
            }
            assert!(limited);
            assert_eq!(seen.contains(&Case::Declined), shares != SHARES);
            if shares != 200 * DOLLAR {
                assert_eq!(seen.contains(&Case::BankFailed), shares != SHARES);
            }
            assert!(shares != SHARES || seen.contains(&Case::Borrow));
        }
    }
    #[test]
    fn the_two_systems_stop_for_different_reasons() {
        let request = 100 * DOLLAR;
        // Ample capital and no excess reserves.
        let (reserves, owed, equity, loans) =
            (100 * DOLLAR, 1000 * DOLLAR, 900 * DOLLAR, 1800 * DOLLAR);
        assert!(excess(reserves, owed) < request);
        assert!(capital_allows(equity, loans, request));
        // Ample reserves and no spare capital.
        let (reserves, equity) = (900 * DOLLAR, 144 * DOLLAR);
        assert!(excess(reserves, owed) >= request);
        assert!(!capital_allows(equity, loans, request));
        // The boundary itself is allowed.
        assert!(capital_allows(8, 0, 100) && !capital_allows(8, 0, 101));
        assert_eq!((required(100), required(101)), (10, 11));
        // Repaying a loan reduces deposits in both.
        for system in [0, 1] {
            let e = economy(system, 42, 20);
            for w in e.rows.windows(2) {
                if matches!(w[1].case, Case::Repayment | Case::Call) {
                    assert!(deposits(&w[1].totals) < deposits(&w[0].totals));
                }
            }
        }
    }
    #[test]
    fn overspends_have_exact_reasons() {
        let codes = |system| -> Vec<_> {
            let e = economy(system, 42, 20);
            let probes = e.rows.iter().filter(|r| r.part == Part::Probe);
            probes.map(|r| (r.case, r.codes)).collect()
        };
        use Code::*;
        assert_eq!(
            codes(0),
            [
                (Case::UnfundedPayment, [ExceedsDebits, LinkedFailed]),
                (Case::Overpayment, [ExceedsDebits, None]),
                (Case::ExcessWriteOff, [ExceedsCredits, None]),
                (Case::ExcessSale, [ExceedsCredits, LinkedFailed]),
            ]
        );
        // With more reserves than deposits, the customer runs out first.
        assert_eq!(
            codes(1)[0],
            (Case::UnfundedPayment, [ExceedsCredits, LinkedFailed])
        );
        // The second half of a pair can be the cause.
        let mut t = [[0; 2]; ACCOUNTS];
        t[SECURITIES] = [5, 0];
        let pair = [
            leg(of(LOANS, 0), of(DEPOSITS, 0), 9),
            leg(LENDING, SECURITIES, 6),
        ];
        assert_eq!(post(&t, &pair), Err([LinkedFailed, ExceedsDebits]));
    }
    #[test]
    fn bounds_and_fields() {
        for (system, length, limit) in [
            (0, 0, LIMIT),
            (0, 301, LIMIT),
            (1, 61, LIMIT),
            (2, 1, LIMIT),
            (0, 224, 400_000_000_000),
        ] {
            assert_eq!(start_money(system, 1, length, limit), 0);
        }
        let n = start_money(0, 1, 1, LIMIT);
        assert!(n > 20);
        assert_eq!(money_field(n, 0), u64::MAX);
        assert_eq!(money_field(0, 51), u64::MAX);
        assert_eq!(money_field(16, 21), 10_000 * DOLLAR);
        assert_eq!(money_field(16, 50), 0);
    }
}
