mod dive;
mod home;
mod library;
mod manual;
mod play;
use play::Playback;
mod data;
mod view;
use crossterm::event::{self, Event as Input, KeyCode as Key, KeyEventKind, KeyModifiers};
use data::{Kind, Market, Run};
use std::io::{self, IsTerminal};

#[derive(Default)]
struct App {
    file: std::path::PathBuf,
    playback: Option<Playback>,
    graphs: bool,
    game: usize,
    account: Option<usize>,
    journal: bool,
    matrix: bool,
    declines: bool,
    row: usize,
    filtered: Vec<usize>,
}

impl App {
    fn open_panel(&mut self, key: Key) -> Option<library::Overlay> {
        let topic = if self.playback.is_some() {
            "PLAYBACK"
        } else if self.journal {
            "JOURNAL"
        } else {
            "EXPLORER"
        };
        let panel = library::Overlay::open(key, &self.file, topic)?;
        if let Some(playback) = &mut self.playback {
            playback.playing = false;
        }
        Some(panel)
    }

    fn switch_trace(&mut self, run: &mut Run, file: std::path::PathBuf) -> io::Result<()> {
        let next = library::compare(&file)?;
        *run = next;
        *self = Self {
            file,
            graphs: self.graphs,
            ..Default::default()
        };
        Ok(())
    }
    fn select(&mut self, g: &Market) {
        self.row = 0;
        self.filtered = g
            .events
            .iter()
            .filter(|e| {
                self.account.is_none_or(|a| e.from == a || e.to == a)
                    && (!self.declines || e.kind == Kind::Decline)
            })
            .map(|e| e.index)
            .collect();
    }
    fn key(&mut self, k: Key, r: &Run) {
        use Key::*;
        let g = &r.games[self.game];
        if let Some(p) = &mut self.playback {
            match k {
                Esc | Backspace | Char('g') => self.playback = None,
                Char('m') => self.matrix = !self.matrix,
                _ => p.key(k, g),
            }
            return;
        }
        if k == Char('g') || k == Char(' ') {
            let index = if self.journal {
                let Some(&i) = self.filtered.get(self.row) else {
                    return;
                };
                i
            } else {
                0
            };
            let mut p = Playback::new(g, index, self.graphs);
            p.playing = k == Char(' ') && index + 1 < g.events.len();
            self.playback = Some(p);
            return;
        }
        match k {
            Char('m') if !self.journal => self.matrix = !self.matrix,
            Left | Esc | Backspace | Char('h') => {
                if self.journal {
                    self.journal = false;
                    self.declines = false;
                } else {
                    self.account = None;
                }
            }
            Enter | Right | Char('l') if !self.journal => {
                if self.account.is_some() {
                    self.journal = true;
                    self.select(g)
                } else {
                    self.account = Some(1)
                }
            }
            Char('a') => {
                self.account = None;
                self.journal = true;
                self.declines = false;
                self.select(g)
            }
            Char('d') => {
                self.declines = !self.declines;
                self.journal = true;
                self.select(g)
            }
            Char('n' | 'p') => {
                let total = r.games.len();
                self.game = (self.game + if k == Char('n') { 1 } else { total - 1 }) % total;
                if self.journal {
                    self.select(&r.games[self.game])
                }
            }
            _ => {
                let (cursor, max) = if self.journal {
                    (&mut self.row, self.filtered.len().saturating_sub(1))
                } else if let Some(a) = &mut self.account {
                    (a, 4)
                } else {
                    (&mut self.game, r.games.len() - 1)
                };
                *cursor = match k {
                    Up | Char('k') => cursor.saturating_sub(1),
                    Down | Char('j') => (*cursor + 1).min(max),
                    PageUp => cursor.saturating_sub(10),
                    PageDown => (*cursor + 10).min(max),
                    Home => 0,
                    End => max,
                    _ => *cursor,
                };
            }
        }
    }
}
fn main() -> io::Result<()> {
    if std::env::args_os()
        .nth(1)
        .is_some_and(|s| s == "--version" || s == "--intro")
    {
        return dive::standalone();
    }
    if std::env::args_os().nth(1).is_some_and(|s| s == "--home") {
        return home::run();
    }
    if !io::stdout().is_terminal() || io::stdin().is_terminal() {
        return Err(io::Error::other("Run make tui in an interactive terminal"));
    }
    let mut run = data::read(io::stdin().lock())?;
    let mut panel: Option<library::Overlay> = None;
    let mut terminal = ratatui::try_init()?;
    let result = (|| {
        let mut app = App {
            file: std::env::args_os()
                .nth(2)
                .unwrap_or_else(|| "stdin".into())
                .into(),
            graphs: std::env::var("FERENGINAR_GRAPHS").as_deref() == Ok("1"),
            ..Default::default()
        };
        loop {
            terminal.draw(|frame| {
                library::Overlay::draw(panel.as_ref(), frame, |f, a| view::draw(f, a, &app, &run))
            })?;
            if let Some(p) = app.playback.as_mut().filter(|p| p.playing) {
                if !event::poll(p.interval())? {
                    p.tick(&run.games[app.game]);
                    continue;
                }
            }
            if let Input::Key(k) = event::read()? {
                if k.kind == KeyEventKind::Release {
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
                    return Ok(());
                }
                if let Some(p) = &mut panel {
                    if matches!(k.code, Key::Esc | Key::Char('?') | Key::Backspace) {
                        panel = None;
                    } else if let Some(file) = p.key(k.code, terminal.size()?.height) {
                        if app.switch_trace(&mut run, file).is_ok() {
                            panel = None;
                        } else if let library::Overlay::Files(list) = p {
                            list.error = true;
                        }
                    }
                } else if let Some(p) = app.open_panel(k.code) {
                    panel = Some(p);
                } else {
                    app.key(k.code, &run);
                }
            }
        }
    })();
    ratatui::restore();
    result
}

#[cfg(test)]
mod tests {
    use super::*;
    use ratatui::{backend::TestBackend, Terminal};

    fn fixture() -> String {
        let mut s =
            String::from("{\"scale\":7,\"config\":{\"seed\":\"42\",\"games\":1,\"turns\":1}}\n");
        s.push_str(
            include_str!("../../domain/journal.jsonl")
                .lines()
                .take(5)
                .collect::<Vec<_>>()
                .join("\n")
                .as_str(),
        );
        s.push_str("\n{\"positions\":[\"-3700000000\",\"700000000\",\"1000000000\",\"1000000000\",\"1000000000\"],\"owners\":[0,1,0,0]}\n");
        s
    }
    fn screen(app: &App, r: &Run, w: u16, h: u16) -> String {
        let mut term = Terminal::new(TestBackend::new(w, h)).unwrap();
        term.draw(|f| view::draw(f, f.area(), app, r)).unwrap();
        term.backend()
            .buffer()
            .content
            .iter()
            .map(|cell| cell.symbol())
            .collect()
    }
    #[test]
    fn manual_keeps_dashboard_and_opens_the_current_topic() {
        let run = data::read(fixture().as_bytes()).unwrap();
        let mut app = App::default();
        for (key, topic) in [
            (Key::Home, "EXPLORER"),
            (Key::Char('a'), "JOURNAL"),
            (Key::Char('g'), "PLAYBACK"),
        ] {
            app.key(key, &run);
            let help = app.open_panel(Key::Char('?'));
            for width in [80, 132] {
                let mut term = Terminal::new(TestBackend::new(width, 24)).unwrap();
                term.draw(|f| {
                    library::Overlay::draw(help.as_ref(), f, |f, a| view::draw(f, a, &app, &run))
                })
                .unwrap();
                let text: String = term
                    .backend()
                    .buffer()
                    .content
                    .iter()
                    .map(|c| c.symbol())
                    .collect();
                assert!(text.contains("Seed 42") && text.contains("FERENGINAR(1)"));
                assert!(text.contains(&format!("←  {topic}  →")));
                assert!(!text.contains("Resize"));
            }
        }
    }
    #[test]
    fn help_pauses_and_failed_switch_preserves_selection() {
        let mut run = data::read(fixture().as_bytes()).unwrap();
        let mut app = App {
            file: "original.jsonl".into(),
            ..App::default()
        };
        app.key(Key::Char(' '), &run);
        assert!(app.playback.as_ref().unwrap().playing);
        let mut help = app.open_panel(Key::Char('?')).unwrap();
        let p = app.playback.as_ref().unwrap();
        assert!(!p.playing);
        let i = p.index();
        assert!(help.key(Key::End, 24).is_none());
        assert!(app.switch_trace(&mut run, ".".into()).is_err());
        assert_eq!(app.file, std::path::Path::new("original.jsonl"));
        assert_eq!(app.playback.as_ref().unwrap().index(), i);
    }
    #[test]
    fn inspect_and_filter() {
        let r = data::read(fixture().as_bytes()).unwrap();
        let mut a = App::default();
        assert!(screen(&a, &r, 40, 10).contains("Resize"));
        assert!(screen(&a, &r, 78, 24).contains("POSITION HISTORY"));
        a.key(Key::Enter, &r);
        assert!(screen(&a, &r, 80, 24).contains("Sites owned"));
        a.key(Key::Char('m'), &r);
        assert!(screen(&a, &r, 80, 24).contains("TRANSFER MAP"));
        assert_eq!(r.games[0].flows[1][0], 300000000);
        a.key(Key::Enter, &r);
        assert_eq!(a.filtered, [0, 4]);
        a.key(Key::End, &r);
        assert!(screen(&a, &r, 120, 36).contains("30 units"));
        a.key(Key::Char('d'), &r);
        assert!(screen(&a, &r, 80, 24).contains("No matching"));
        a.key(Key::Char('a'), &r);
        assert_eq!(a.filtered.len(), 5);
        a.key(Key::Esc, &r);
        assert!(!a.journal);
    }
    #[test]
    fn incomplete_or_inconsistent_input() {
        assert!(data::read(fixture().lines().next().unwrap().as_bytes()).is_err());
        assert!(data::read(fixture().replace("700000000", "700000001").as_bytes()).is_err());
        assert_eq!(data::units(-1), "-0.0000001");
    }
}
