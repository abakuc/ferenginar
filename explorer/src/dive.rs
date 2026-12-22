//! Four seconds of plain ASCII. The optional soundtrack never supplies pixels.
use crossterm::event::{self, Event, KeyEventKind};
use ratatui::prelude::*;
use std::{
    env,
    io::{self, IsTerminal},
    process::{Child, Command, Stdio},
    time::{Duration, Instant},
};

const SURFACE: &str = r#"                               .   .
                                \ /
   __                           |
   \ `-.          /\     _______|_________
    '.  '-.______/  '---'                 \
      >                                    |
    .'  .-'----.               o    _______|
   /_.-'        '---.    .---------'
                     \  /
                      \/"#;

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
const FRAMES: usize = 48;

fn draw(f: &mut Frame, t: usize) {
    let a = f.area();
    let buf = f.buffer_mut();
    let text = |buf: &mut Buffer, row: u16, s: &str| {
        if row < a.height && s.len() <= a.width as usize {
            buf.set_string((a.width - s.len() as u16) / 2, row, s, Style::default());
        }
    };
    if a.width < WIDTH || a.height < 18 {
        text(buf, a.height / 2, "A B A K U C");
        return;
    }
    let left = (a.width - WIDTH) / 2;
    let top = (a.height - 18) / 2;
    let (art, offset, depth) = match t {
        0..=17 => (SURFACE, t / 6, 0),
        18..=25 => (DIVING, 3, (t - 18) / 2),
        _ => (FLUKES, 0, 2 + (t - 26) / 2),
    };
    for (j, s) in art.lines().enumerate() {
        let y = top + (j + depth) as u16;
        if y < top + 10 {
            buf.set_string(left + offset as u16, y, s, Style::default());
        }
    }
    for i in 0..WIDTH {
        let wave = b"~  .  ~   . ";
        let ch = wave[(i as usize + t / 3) % wave.len()];
        buf[(left + i, top + 10)].set_char(ch as char);
    }
    text(buf, top + 12, "A B A K U C");
    text(buf, top + 13, "shapes light into living systems");
    text(buf, top + 16, "[ any key to skip ]");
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
            "out/dive.mp4",
        ])
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .ok()
}
pub fn show(term: &mut ratatui::DefaultTerminal) -> io::Result<()> {
    let _audio = Audio(soundtrack());
    let start = Instant::now();
    loop {
        let t = (start.elapsed().as_secs_f64() * 12.) as usize;
        if t >= FRAMES {
            break;
        }
        term.draw(|f| draw(f, t))?;
        let deadline = Duration::from_secs_f64((t + 1) as f64 / 12.);
        if event::poll(deadline.saturating_sub(start.elapsed()))? {
            if let Event::Key(k) = event::read()? {
                if k.kind == KeyEventKind::Press {
                    break;
                }
            }
        }
    }
    Ok(())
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
    fn frames_are_printable_ascii_and_fit() {
        for (w, h) in [(12, 2), (48, 18), (80, 24), (132, 44)] {
            let mut term = Terminal::new(ratatui::backend::TestBackend::new(w, h)).unwrap();
            for t in 0..FRAMES {
                term.draw(|f| draw(f, t)).unwrap();
                let b = term.backend().buffer();
                assert!(b.content.iter().all(|c| c
                    .symbol()
                    .bytes()
                    .all(|v| (32..=126).contains(&v))
                    && c.fg == Color::Reset
                    && c.bg == Color::Reset));
                let s: String = b.content.iter().map(|c| c.symbol()).collect();
                assert!(s.contains("A B A K U C"));
                if w >= WIDTH {
                    assert!(s.contains("shapes light into living systems"));
                }
            }
        }
    }
}
