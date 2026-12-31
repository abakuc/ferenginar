//! EV-01. One fixed tariff and one dedicated cumulative import register.
//! A separate module keeps the property trace generator unchanged.
#![cfg_attr(target_arch = "wasm32", no_main)]
#[cfg(not(target_arch = "wasm32"))]
fn main() {}

// Zero denotes no movement. MAX denotes an invalid interval or unresolved amount.
const INVALID: u64 = u64::MAX;

#[no_mangle]
pub extern "C" fn delivery(start: u64, end: u64) -> u64 {
    end.checked_sub(start)
        .and_then(|wh| wh.checked_mul(10_000))
        .unwrap_or(INVALID)
}

#[no_mangle]
pub extern "C" fn credit(start: u64, end: u64, rate: u64, eligible: u32) -> u64 {
    if delivery(start, end) == INVALID || eligible > 1 {
        return INVALID;
    }
    if eligible == 0 || start == end {
        return 0;
    }
    if rate == 0 {
        return INVALID;
    }
    let product = u128::from(end - start) * u128::from(rate);
    if product % 1000 != 0 {
        return INVALID;
    }
    u64::try_from(product / 1000).unwrap_or(INVALID)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn independent_books() {
        assert_eq!(delivery(100000, 133000), 330000000);
        assert_eq!(credit(100000, 133000, 700000, 1), 23100000);
        assert_eq!(credit(100000, 133000, 700000, 0), 0);
        assert_eq!(credit(100000, 133000, 700000, 2), INVALID);
        assert_eq!(credit(0, 1, 0, 1), INVALID);
        assert_eq!(credit(0, 1, 1, 1), INVALID);
        assert_eq!(credit(0, 1, 1000, 1), 1);
        assert_eq!(delivery(5, 5), 0);
        assert_eq!(delivery(5, 4), INVALID);
        assert_eq!(delivery(0, u64::MAX), INVALID);
        assert_eq!(credit(0, 1001, u64::MAX, 1), INVALID);
    }
}
