//! Fixed comparison corpus. The public launcher uses the Wasm build.
fn main() {
    for (seed, game) in [(42, 1), (0, 2), (u64::MAX, 64)] {
        ferenginar::start_game(seed, game);
        for index in 0..if game == 1 { 284 } else { 36 } {
            println!("{:016x}", ferenginar::next_event(index));
            assert_eq!(ferenginar::next_event(index), 0);
        }
    }
}
