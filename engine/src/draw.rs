//! The seeded generator shared by the stress market and the money lab.
/// Draw n of game g for a seed. See specs/stress.md.
pub fn draw(seed: u64, game: u32, n: u64) -> u64 {
    let mut x = seed
        .wrapping_add(u64::from(game).wrapping_mul(0x9e3779b97f4a7c15))
        .wrapping_add(n);
    x = (x ^ (x >> 30)).wrapping_mul(0xbf58476d1ce4e5b9);
    x = (x ^ (x >> 27)).wrapping_mul(0x94d049bb133111eb);
    x ^ (x >> 31)
}
