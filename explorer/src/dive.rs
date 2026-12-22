//! Six seconds of coloured ASCII. The optional soundtrack never supplies pixels.
use crossterm::event::{self, Event, KeyEventKind};
use ratatui::prelude::*;
use std::{
    env,
    io::{self, IsTerminal},
    process::{Child, Command, Stdio},
    time::{Duration, Instant},
};

const BRAIN: &str = r#"       .----.  .----.
    .-'  _   \/   _  '-.
  .'  .-' )  ||  ( '-.  '.
 / .-'  .-'  ||  '-.  '-. \
( (  .-'  _  ||  _  '-.  ) )
 \ '-'  .' ) || ( '.  '-' /
 (  .--'  /  ||  \  '--.  )
  '-.__.-'  /  \  '-.__.-'
       '---' || '---'
             ||"#;

const SURFACE: &str = r#"   __
   \ `-.          /\     _________________
    '.  '-.______/  '---'                 \
      >                                    |
    .'  .-'----.               o    _______|
   /_.-'        '---.    .---------'
                     \  /
                      \/"#;
const WINGS: &str = r#".--.   .--.
\   \|/   /
 `--(*)--'
 /.-/|\-.\
 '-'   '-'"#;
const FOLDED: &str = r#"   .   .
   |\|/|
    (*)
   ./|\.
   '   '"#;
const DIVING: &str = r#"   __
   \ `-.          /\
    '.  '-.______/  '----.._____
      >                         '---..____
    .'  .-'----.                          \
   /_.-'        '-.                        |
                   '-.           o         |
                      \  \----..___________|
                       \__>"#;

const FLUKES: &str = r#"          __                      __
          \ `--..__        __..--' /
           '.      `-.  .-'      .'
             '---.    \/    .---'
                  \        /
                   |      |
                   |      |
                  /        \"#;
const WIDTH: u16 = 48;
const FRAMES: usize = 72;

pub fn version() -> [String; 6] {
    let version = option_env!("FERENGINAR_VERSION").unwrap_or(env!("CARGO_PKG_VERSION"));
    let revision = option_env!("FERENGINAR_REVISION").unwrap_or("unknown");
    [
        "A B A K U C".into(),
        "shapes light into living systems".into(),
        format!("Ferenginar v{version}  /  {revision}"),
        "Market Explorer  |  MIT License".into(),
        "https://abakuc.com".into(),
        "https://github.com/abakuc/ferenginar".into(),
    ]
}

// ASCII interpretation of the design system's Abakuc quantum mark.
const LIGHT: &str = r#"             .-==-.
           .' .-.. `.
         .'/.'    `. \
       .'/.'        `.\`.
    .-'.-'            `-.`-.
..--='                   `=--.."#;
const CYAN: Color = Color::Rgb(25, 217, 245);
const BLUE: Color = Color::Rgb(63, 156, 255);
const GOLD: Color = Color::Rgb(244, 182, 77);
const ICE: Color = Color::Rgb(180, 222, 255);

fn draw(f: &mut Frame, t: usize, colour: bool) {
    layout(f, t);
    let a = f.area();
    if !colour || a.width < WIDTH || a.height < 18 {
        return;
    }
    let buf = f.buffer_mut();
    let left = (a.width - WIDTH) / 2;
    let top = (a.height - 18) / 2;
    for y in 0..17 {
        for x in 0..WIDTH {
            let cell = &mut buf[(left + x, top + y)];
            let ch = cell.symbol();
            if ch == " " {
                continue;
            }
            let ink = match (t, y) {
                (_, 16) => ICE,
                (0..=8, _) => {
                    if t < 5 {
                        CYAN
                    } else {
                        GOLD
                    }
                }
                (9..=25, _) => match ch {
                    "*" => GOLD,
                    "|" => ICE,
                    _ if x < 24 => CYAN,
                    _ => BLUE,
                },
                (26..=52, 10) => {
                    if ch == "~" {
                        BLUE
                    } else {
                        CYAN
                    }
                }
                (26..=52, _) => match ch {
                    "o" => GOLD,
                    _ if y < 6 => ICE,
                    _ => CYAN,
                },
                (53..=65, _) => match ch {
                    "*" | "i" | "o" => GOLD,
                    _ if x < 24 => CYAN,
                    _ => GOLD,
                },
                (_, 0..=5) => match x {
                    0..=16 => CYAN,
                    17..=22 => BLUE,
                    23..=25 => ICE,
                    26..=30 => Color::Rgb(255, 212, 138),
                    _ => GOLD,
                },
                (_, 10) => GOLD,
                (_, 13..=14) => CYAN,
                _ => ICE,
            };
            cell.set_fg(ink);
        }
    }
}

fn layout(f: &mut Frame, t: usize) {
    let a = f.area();
    let buf = f.buffer_mut();
    let text = |buf: &mut Buffer, row: u16, s: &str| {
        if row < a.height && s.len() <= a.width as usize {
            buf.set_string((a.width - s.len() as u16) / 2, row, s, Style::default());
        }
    };
    let finale = t == FRAMES;
    if finale && (a.width < WIDTH || a.height < 18) && a.height >= 5 {
        let lines = version();
        let y = (a.height - 5) / 2;
        text(buf, y, &lines[0]);
        text(buf, y + 1, &lines[2]);
        text(buf, y + 2, &lines[4]);
        text(buf, y + 4, "[ any key ]");
        return;
    }
    if a.width < WIDTH || a.height < 18 {
        text(buf, a.height / 2, "A B A K U C");
        return;
    }
    let left = (a.width - WIDTH) / 2;
    let top = (a.height - 18) / 2;
    // In a 48 x 11 stage the whale and both outer butterflies fit even
    // when the terminal is resized mid-frame.
    let sprite = |buf: &mut Buffer, art: &str, x: u16, y: u16| {
        for (j, s) in art.lines().enumerate() {
            let row = y + j as u16;
            if row < 10 {
                buf.set_string(left + x, top + row, s, Style::default());
            }
        }
    };
    match t {
        0..=8 => {
            let spark = match t {
                0..=4 => ".",
                5..=6 => "o",
                _ => "*",
            };
            text(buf, top + 5, spark);
        }
        9..=25 => {
            sprite(buf, BRAIN, 10, 0);
            // Paired pulses travel across the folds.
            let (x, y) = [(4, 4), (7, 3), (10, 2), (11, 4), (9, 6), (6, 7)][(t - 9) / 3];
            for dx in [x, 27 - x] {
                buf[(left + 10 + dx, top + y)].set_char('*');
            }
        }
        26..=52 => {
            let (art, x, y) = match t {
                26..=35 => (SURFACE, ((t - 26) / 3) as u16, 2),
                36..=42 => (DIVING, 3, ((t - 36) / 2 + 1) as u16),
                _ => (FLUKES, 0, (t - 43) as u16),
            };
            sprite(buf, art, x, y);
            let wave = b"~  .  ~   . ";
            for i in 0..WIDTH {
                buf[(left + i, top + 10)].set_char(wave[(i as usize + t / 3) % wave.len()] as char);
            }
        }
        53..=65 => {
            let age = (t - 53) as u16;
            let wings = if age % 6 < 4 { WINGS } else { FOLDED };
            sprite(buf, wings, 18, 5 - age / 4);
            if age >= 3 {
                let spread = (age - 3).min(12);
                let small = if age % 4 < 2 { r"\o/" } else { r">i<" };
                sprite(buf, small, 14 - spread, 7 - spread / 3);
                sprite(buf, small, 31 + spread, 8 - spread / 3);
            }
        }
        _ => {
            // Reveal the wave from the centre before holding the complete mark.
            let radius = (t - 65) * 3;
            for (y, line) in LIGHT.lines().enumerate() {
                for (x, ch) in line.chars().enumerate() {
                    if x.abs_diff(15) <= radius {
                        buf[(left + 8 + x as u16, top + y as u16)].set_char(ch);
                    }
                }
            }
            let lines = version();
            let title = top + 7;
            text(buf, title, &lines[0]);
            text(buf, title + 1, &lines[1]);
            if finale {
                for (i, row) in [(2, 10), (3, 11), (4, 13), (5, 14)] {
                    text(buf, top + row, &lines[i]);
                }
                text(buf, top + 16, "[ any key to continue ]");
                return;
            }
        }
    }
    if t >= 9 {
        text(buf, top + 16, "[ any key to skip ]");
    }
}

struct Audio(Option<Child>);
impl Drop for Audio {
    fn drop(&mut self) {
        if let Some(mut c) = self.0.take() {
            let _ = c.kill();
            let _ = c.wait();
        }
    }
}
fn soundtrack() -> Option<Child> {
    if env::var("SOUND").as_deref() != Ok("1") {
        return None;
    }
    if !Command::new("bash")
        .args(["explorer/media.sh", "dive"])
        .status()
        .ok()?
        .success()
    {
        return None;
    }
    Command::new("ffplay")
        .args([
            "-nodisp",
            "-autoexit",
            "-loglevel",
            "quiet",
            "-volume",
            "65",
            "-af",
            "atempo=0.666667",
            "out/dive.mp4",
        ])
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .ok()
}
pub fn show(term: &mut ratatui::DefaultTerminal) -> io::Result<()> {
    let colour = env::var_os("NO_COLOR").is_none_or(|v| v.is_empty());
    if env::var("REDUCE_MOTION").as_deref() == Ok("1") {
        return card(term, colour);
    }
    let audio = Audio(soundtrack());
    let start = Instant::now();
    loop {
        let t = (start.elapsed().as_secs_f64() * 12.) as usize;
        if t >= FRAMES {
            break;
        }
        term.draw(|f| draw(f, t, colour))?;
        let deadline = Duration::from_secs_f64((t + 1) as f64 / 12.);
        if event::poll(deadline.saturating_sub(start.elapsed()))? {
            if let Event::Key(k) = event::read()? {
                if k.kind == KeyEventKind::Press {
                    break;
                }
            }
        }
    }
    drop(audio);
    card(term, colour)
}

fn card(term: &mut ratatui::DefaultTerminal, colour: bool) -> io::Result<()> {
    loop {
        term.draw(|f| draw(f, FRAMES, colour))?;
        if matches!(event::read()?, Event::Key(k) if k.kind == KeyEventKind::Press) {
            return Ok(());
        }
    }
}

pub fn standalone() -> io::Result<()> {
    if !io::stdout().is_terminal() || !io::stdin().is_terminal() {
        return Err(io::Error::other("Interactive terminal required"));
    }
    let mut terminal = ratatui::try_init()?;
    let result = show(&mut terminal);
    ratatui::restore();
    result
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn every_scene_has_colour_and_the_mark_runs_from_cyan_to_gold() {
        let mut term = Terminal::new(ratatui::backend::TestBackend::new(48, 18)).unwrap();
        for t in 0..=FRAMES {
            term.draw(|f| draw(f, t, true)).unwrap();
            let buf = term.backend().buffer();
            assert!(buf.content.iter().any(|c| c.fg != Color::Reset));
            if t == FRAMES {
                assert_eq!(buf[(8, 5)].fg, CYAN);
                assert_eq!(buf[(37, 5)].fg, GOLD);
                assert_eq!(buf[(21, 0)].fg, BLUE);
            }
        }
    }
    #[test]
    fn frames_are_printable_ascii_and_fit() {
        for (w, h) in [(12, 2), (48, 18), (80, 24), (132, 44)] {
            let mut term = Terminal::new(ratatui::backend::TestBackend::new(w, h)).unwrap();
            for t in 0..=FRAMES {
                term.draw(|f| draw(f, t, false)).unwrap();
                let b = term.backend().buffer();
                assert!(b.content.iter().all(|c| c
                    .symbol()
                    .bytes()
                    .all(|v| (32..=126).contains(&v))
                    && c.fg == Color::Reset
                    && c.bg == Color::Reset));
                let s: String = b.content.iter().map(|c| c.symbol()).collect();
                if w < WIDTH {
                    assert!(s.contains("A B A K U C"));
                    continue;
                }
                if t == FRAMES {
                    for line in version() {
                        assert!(s.contains(&line));
                    }
                    assert!(s.contains("any key to continue"));
                    assert!(!s.contains("skip"));
                }
                match t {
                    0 => assert_eq!(s.trim(), "."),
                    9..=25 => assert!(s.contains(".----.")),
                    26..=35 => assert!(s.contains("o    _______")),
                    36..=42 => assert!(s.contains("----.._____")),
                    53..=65 => assert!(s.contains("(*)")),
                    66.. => {
                        assert!(s.contains(".-==-."));
                        assert!(!s.contains("(*)"));
                        assert!(s.contains("shapes light into living systems"));
                    }
                    _ => (),
                }
            }
        }
    }
}
