//! The home screen has no command line. User input can only select fixed
//! targets or supply digits for a bounded simulation.
use crate::dive;
use crossterm::event::{self, Event, KeyCode as Key, KeyEventKind, KeyModifiers};
use ratatui::{
    prelude::*,
    widgets::{Block, Borders, Paragraph},
};
use std::{
    env,
    io::{self, IsTerminal},
    path::{Path, PathBuf},
    process::Command,
};

const ACTIONS: [(&str, &str, &str); 7] = [
    (
        "Market Explorer",
        "explore",
        "Open accounts, flows and playback",
    ),
    ("New simulation", "simulate", "Set seed, games and turns"),
    ("Human report", "report", "Compare and summarise the trace"),
    (
        "Strict replay",
        "replay",
        "Require the original Git revision",
    ),
    ("Verify model", "verify", "Rust and Go checks"),
    (
        "Verify terminal",
        "verify-tui",
        "Layout and playback checks",
    ),
    ("Build", "build", "Compile the engine and launcher"),
];
const SEA: Color = Color::Rgb(4, 14, 23);
const CYAN: Color = Color::Rgb(77, 222, 243);
const GOLD: Color = Color::Rgb(255, 202, 112);
const PALE: Color = Color::Rgb(221, 237, 246);
struct Home {
    pos: usize,
    file: PathBuf,
    values: [String; 3],
    field: Option<usize>,
    status: String,
}
fn number(name: &str, default: &str) -> String {
    env::var(name)
        .ok()
        .filter(|s| !s.is_empty() && s.len() <= 20 && s.bytes().all(|b| b.is_ascii_digit()))
        .unwrap_or_else(|| default.into())
}
impl Home {
    fn new() -> Self {
        let file = PathBuf::from(env::var_os("FILE").unwrap_or_else(|| "out/market.jsonl".into()));
        Self {
            pos: usize::from(!file.is_file()),
            file,
            values: [
                number("SEED", "42"),
                number("GAMES", "1"),
                number("TURNS", "32"),
            ],
            field: None,
            status: String::new(),
        }
    }
    fn valid(&self) -> bool {
        let [s, g, t] = &self.values;
        let g = g.parse::<u32>().unwrap_or_default();
        let t = t.parse::<u32>().unwrap_or_default();
        s.parse::<u64>().is_ok()
            && (1..=64).contains(&g)
            && (1..=10000).contains(&t)
            && g * t <= 100000
    }
    fn next_file(&mut self) {
        let mut files = crate::library::files();
        if files.is_empty() {
            self.status = "No traces in out/ yet".into();
            return;
        }
        let i = files
            .iter()
            .position(|p| p == &self.file)
            .map_or(0, |i| (i + 1) % files.len());
        self.file = files.swap_remove(i);
        self.status.clear()
    }
    fn destination(&self) -> PathBuf {
        if !self.file.try_exists().unwrap_or(true) {
            return self.file.clone();
        }
        let mut i = 1u64;
        loop {
            let p = PathBuf::from(format!("out/market-{i}.jsonl"));
            if !p.exists() {
                return p;
            }
            i += 1
        }
    }
    fn key(&mut self, k: Key) -> bool {
        use Key::*;
        if let Some(i) = self.field {
            match k {
                Esc => self.field = None,
                Tab | Down => self.field = Some((i + 1) % 3),
                Up | BackTab => self.field = Some((i + 2) % 3),
                Backspace => {
                    self.values[i].pop();
                }
                Delete => self.values[i].clear(),
                Char(c) if c.is_ascii_digit() && self.values[i].len() < 20 => {
                    self.values[i].push(c)
                }
                Enter if self.valid() => {
                    self.field = None;
                    return true;
                }
                _ => (),
            }
            return false;
        }
        match k {
            Down | Char('j') => self.pos = (self.pos + 1) % ACTIONS.len(),
            Up | Char('k') => self.pos = (self.pos + ACTIONS.len() - 1) % ACTIONS.len(),
            Char('f') => self.next_file(),
            Enter if self.pos == 1 => self.field = Some(0),
            Enter => return true,
            _ => (),
        }
        false
    }
    fn command(&self, path: &Path) -> Command {
        let mut cmd = Command::new("make");
        cmd.args(["-s", "--", ACTIONS[self.pos].1])
            .env("FILE", path)
            .env("MODE", "model")
            .env("HUMAN", "1");
        for (key, value) in ["SEED", "GAMES", "TURNS"].iter().zip(&self.values) {
            cmd.env(key, value);
        }
        for name in [
            "MAKEFLAGS",
            "MFLAGS",
            "MAKEOVERRIDES",
            "GNUMAKEFLAGS",
            "MAKEFILES",
        ] {
            cmd.env_remove(name);
        }
        cmd
    }
    fn launch(&mut self) -> io::Result<()> {
        let (name, _, _) = ACTIONS[self.pos];
        let viewer = self.pos == 0;
        let file = if self.pos == 1 {
            self.destination()
        } else {
            self.file.clone()
        };
        let result = self.command(&file).status();
        let ok = result.as_ref().is_ok_and(|s| s.success());
        self.status = if ok {
            if self.pos == 1 {
                self.file = file;
                self.pos = 0;
                "Trace saved · Enter opens Market Explorer".into()
            } else if self.pos == 0 {
                "Returned from Market Explorer".into()
            } else {
                format!("{name} finished")
            }
        } else {
            format!("{name} failed · see terminal output")
        };
        if !viewer || !ok {
            if let Err(err) = result {
                eprintln!("{err}")
            }
            println!("\n{}    Press Enter to return home.", self.status);
            io::stdin().read_line(&mut String::new())?;
        }
        Ok(())
    }
    fn draw(&self, f: &mut Frame, a: Rect) {
        f.render_widget(Block::default().bg(SEA), a);
        if a.width < f.area().width && a.width < 70 {
            let mut rows = vec![
                " FERENGINAR".fg(CYAN).bold().into(),
                " Offline market lab".fg(PALE).into(),
                Line::default(),
            ];
            if let Some(field) = self.field {
                rows.push(" New simulation".fg(GOLD).into());
                for (i, label) in ["Seed", "Games", "Turns"].iter().enumerate() {
                    let text = format!(" {label:<7}{}", self.values[i]);
                    rows.push(
                        if i == field {
                            text.fg(SEA).bg(CYAN)
                        } else {
                            text.fg(PALE)
                        }
                        .into(),
                    );
                }
            } else {
                for (i, (name, _, _)) in ACTIONS.iter().enumerate() {
                    let text = format!(" {} {name}", if self.pos == i { "▶" } else { " " });
                    rows.push(
                        if self.pos == i {
                            text.fg(SEA).bg(CYAN)
                        } else {
                            text.fg(PALE)
                        }
                        .into(),
                    );
                }
                rows.push(Line::default());
                rows.push(" Selected trace".fg(GOLD).into());
                let file: String = self
                    .file
                    .to_string_lossy()
                    .chars()
                    .filter(|c| !c.is_control())
                    .collect();
                rows.push(format!(" {file}").fg(PALE).into());
            }
            f.render_widget(Paragraph::new(rows), a);
            return;
        }
        if a.width < 70 || a.height < 21 {
            f.render_widget(
                Paragraph::new("Resize to 70 × 21 or larger · q quit").fg(GOLD),
                a,
            );
            return;
        }
        let w = a.width.min(88);
        let x = (a.width - w) / 2;
        let y = (a.height - 21) / 2;
        let area = Rect::new(x, y, w, 21);
        f.render_widget(
            Block::default()
                .borders(Borders::ALL)
                .border_style(Color::Rgb(42, 87, 112))
                .title("  A B A K U C  ".fg(CYAN).bold()),
            area,
        );
        let mut row =
            |i: u16, l: Line| f.render_widget(Paragraph::new(l), Rect::new(x + 3, y + i, w - 6, 1));
        row(
            2,
            Line::from(vec![
                "FERENGINAR".fg(PALE).bold(),
                "    /    OFFLINE MARKET LAB".fg(CYAN),
            ]),
        );
        let file: String = self
            .file
            .to_string_lossy()
            .chars()
            .filter(|c| !c.is_control())
            .collect();
        let state = if self.file.is_file() {
            "Selected"
        } else {
            "No trace"
        };
        row(4, format!("{state}   {file}").fg(GOLD).into());
        if let Some(chosen) = self.field {
            row(
                6,
                "New simulation    /    Whole scale-seven units"
                    .fg(PALE)
                    .bold()
                    .into(),
            );
            for (i, label) in ["Seed", "Games", "Turns per game"].iter().enumerate() {
                let s = format!("  {label:<19} {:<22}", self.values[i]);
                row(
                    8 + i as u16,
                    if chosen == i {
                        s.fg(SEA).bg(CYAN).into()
                    } else {
                        s.fg(PALE).into()
                    },
                )
            }
            row(
                12,
                "Games 1–64  ·  Turns 1–10,000  ·  Total turns ≤ 100,000"
                    .fg(PALE)
                    .into(),
            );
            row(
                14,
                format!("Save to  {}", self.destination().display())
                    .fg(GOLD)
                    .into(),
            );
            row(
                16,
                if self.valid() {
                    "Enter runs the model".fg(CYAN)
                } else {
                    "Check the simulation limits".fg(GOLD)
                }
                .into(),
            );
            row(
                18,
                "Tab field   Del clear   Backspace erase   Esc cancel   ? help"
                    .fg(PALE)
                    .into(),
            )
        } else {
            for (i, (name, _, desc)) in ACTIONS.iter().enumerate() {
                let text = format!(
                    " {}  {name:<20} {desc:<36}",
                    if self.pos == i { "▶" } else { " " }
                );
                row(
                    6 + i as u16,
                    if self.pos == i {
                        text.fg(SEA).bg(CYAN).bold().into()
                    } else {
                        text.fg(PALE).into()
                    },
                );
            }
            row(
                14,
                format!("make {}   ·   No live ledger", ACTIONS[self.pos].1)
                    .fg(CYAN)
                    .into(),
            );
            row(16, self.status.as_str().fg(GOLD).into());
            row(
                18,
                "↑↓ move  Enter open  t traces  ? help  v Version  q quit"
                    .fg(PALE)
                    .into(),
            )
        }
    }
}
pub fn run() -> io::Result<()> {
    if !io::stdout().is_terminal() || !io::stdin().is_terminal() {
        return Err(io::Error::other("Use make tui in an interactive terminal"));
    }
    let mut home = Home::new();
    let mut panel: Option<crate::library::Overlay> = None;
    let mut intro =
        env::var("INTRO").as_deref() == Ok("1") && env::var("REDUCE_MOTION").as_deref() != Ok("1");
    loop {
        let mut term = ratatui::try_init()?;
        let action = (|| -> io::Result<bool> {
            if intro {
                intro = false;
                if let Err(e) = dive::show(&mut term) {
                    home.status = e.to_string()
                }
            }
            loop {
                term.draw(|f| {
                    crate::library::Overlay::draw(panel.as_ref(), f, |f, a| home.draw(f, a))
                })?;
                let Event::Key(k) = event::read()? else {
                    continue;
                };
                if k.kind != KeyEventKind::Press {
                    continue;
                }
                if k.code == Key::Char('q')
                    && matches!(panel, Some(crate::library::Overlay::Help(_)))
                {
                    panel = None;
                    continue;
                }
                if k.code == Key::Char('q')
                    || (k.code == Key::Char('c') && k.modifiers.contains(KeyModifiers::CONTROL))
                {
                    return Ok(false);
                }
                if let Some(p) = &mut panel {
                    if matches!(k.code, Key::Esc | Key::Char('?') | Key::Backspace) {
                        panel = None;
                    } else if let Some(file) = p.key(k.code, term.size()?.height) {
                        home.file = file;
                        home.pos = 0;
                        home.status = "Selected · Enter to compare and open".into();
                        panel = None;
                    }
                    continue;
                }
                if home.field.is_none() || k.code == Key::Char('?') {
                    let topic = if home.field.is_some() {
                        "SIMULATION"
                    } else {
                        "HOME"
                    };
                    panel = crate::library::Overlay::open(k.code, &home.file, topic);
                    if panel.is_some() {
                        continue;
                    }
                }
                if k.code == Key::Char('v') && home.field.is_none() {
                    if let Err(e) = dive::show(&mut term) {
                        home.status = e.to_string()
                    }
                    continue;
                }
                let size = term.size()?;
                if size.width >= 70 && size.height >= 21 && home.key(k.code) {
                    return Ok(true);
                }
            }
        })();
        ratatui::restore();
        if !action? {
            return Ok(());
        }
        home.launch()?;
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn fixed_targets_only() {
        let mut h = Home::new();
        for (i, target) in [
            "explore",
            "simulate",
            "report",
            "replay",
            "verify",
            "verify-tui",
            "build",
        ]
        .into_iter()
        .enumerate()
        {
            h.pos = i;
            let cmd = h.command(Path::new("out/a file.jsonl"));
            assert_eq!(cmd.get_program(), "make");
            assert_eq!(cmd.get_args().collect::<Vec<_>>(), ["-s", "--", target]);
            assert!(cmd
                .get_envs()
                .any(|(k, v)| k == "MODE" && v.is_some_and(|s| s == "model")));
        }
    }
    #[test]
    fn simulation_requires_an_explicit_valid_run() {
        let mut h = Home::new();
        h.pos = 1;
        h.values = ["42".into(), "4".into(), "500".into()];
        assert!(!h.key(Key::Enter));
        assert!(!h.key(Key::Tab));
        assert!(!h.key(Key::Delete));
        for k in "65".chars() {
            assert!(!h.key(Key::Char(k)))
        }
        assert!(!h.key(Key::Enter));
        assert!(h.field.is_some());
        h.key(Key::Backspace);
        assert!(h.key(Key::Enter));
        h.values = ["42".into(), "64".into(), "10000".into()];
        assert!(!h.valid());
    }
}
