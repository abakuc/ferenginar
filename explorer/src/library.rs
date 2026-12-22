//! Read-only overlays shared by home and the explorer.
use crate::data::{self, Run};
use crossterm::event::KeyCode as Key;
use ratatui::{
    prelude::*,
    widgets::{Block, Paragraph},
};
use std::{
    fs,
    io::{self, BufRead, BufReader, Read},
    path::{Path, PathBuf},
    process::Command,
};

const CYAN: Color = Color::Rgb(83, 223, 236);
const MUTED: Color = Color::Rgb(150, 179, 202);
const BG: Color = Color::Rgb(7, 17, 29);
const GOLD: Color = Color::Rgb(255, 193, 100);

pub fn files() -> Vec<PathBuf> {
    let mut paths: Vec<_> = fs::read_dir("out")
        .into_iter()
        .flatten()
        .flatten()
        .filter(|e| e.file_type().is_ok_and(|t| t.is_file()))
        .map(|e| e.path())
        .filter(|p| {
            p.extension().is_some_and(|s| s == "jsonl")
                && p.to_str()
                    .is_some_and(|s| !s.contains('$') && !s.chars().any(char::is_control))
        })
        .collect();
    paths.sort();
    paths
}

fn preview(path: &Path) -> Option<String> {
    let mut header = String::new();
    BufReader::new(fs::File::open(path).ok()?.take(4096))
        .read_line(&mut header)
        .ok()?;
    let v: serde_json::Value = serde_json::from_str(&header).ok()?;
    let c = &v["config"];
    Some(format!(
        "{:>20} {:>6} {:>6}",
        c["seed"].as_str()?.parse::<u64>().ok()?,
        c["games"].as_u64()?,
        c["turns"].as_u64()?
    ))
}

pub fn compare(path: &Path) -> io::Result<Run> {
    // Use exactly the bytes compared by the Go host, never reopen the file.
    if !path.symlink_metadata()?.is_file() {
        return Err(io::Error::other("Not a trace file"));
    }
    let result = Command::new("./out/market")
        .args(["--mode", "report", "--compared-jsonl", "--file"])
        .arg(path)
        .output()?;
    if !result.status.success() {
        return Err(io::Error::other("Comparison failed"));
    }
    data::read(result.stdout.as_slice())
}

pub enum Overlay {
    Help(crate::manual::Manual),
    Files(Panel),
}

impl Overlay {
    pub fn open(key: Key, active: &Path, topic: &str) -> Option<Self> {
        match key {
            Key::Char('?') => Some(Self::Help(crate::manual::Manual::new(topic))),
            Key::Char('t') => Some(Self::Files(Panel::new(active))),
            _ => None,
        }
    }
    pub fn key(&mut self, key: Key, height: u16) -> Option<PathBuf> {
        match self {
            Self::Help(m) => {
                m.key(key, height);
                None
            }
            Self::Files(p) => p.key(key, height),
        }
    }
    pub fn draw(panel: Option<&Self>, f: &mut Frame, dashboard: impl FnOnce(&mut Frame, Rect)) {
        match panel {
            Some(Self::Files(p)) => p.draw(f),
            Some(Self::Help(m)) => {
                let left = m.draw(f);
                if !left.is_empty() {
                    dashboard(f, left);
                }
            }
            None => dashboard(f, f.area()),
        }
    }
}

pub struct Panel {
    traces: Vec<PathBuf>,
    active: PathBuf,
    cursor: usize,
    pub error: bool,
}
impl Panel {
    fn new(active: &Path) -> Self {
        let traces = files();
        let cursor = traces.iter().position(|p| p == active).unwrap_or(0);
        Self {
            traces,
            active: active.into(),
            cursor,
            error: false,
        }
    }
    fn rows(height: u16) -> usize {
        height.saturating_sub(7).max(1) as usize
    }
    pub fn key(&mut self, k: Key, height: u16) -> Option<PathBuf> {
        let step = Self::rows(height);
        let max = self.traces.len().saturating_sub(1);
        self.cursor = match k {
            Key::Enter => return self.traces.get(self.cursor).cloned(),
            Key::Up | Key::Char('k') => self.cursor.saturating_sub(1),
            Key::Down | Key::Char('j') => self.cursor + 1,
            Key::PageUp => self.cursor.saturating_sub(step),
            Key::PageDown => self.cursor + step,
            Key::Home => 0,
            Key::End => max,
            _ => self.cursor,
        }
        .min(max);
        self.error = false;
        None
    }
    pub fn draw(&self, f: &mut Frame) {
        let a = f.area();
        f.render_widget(Block::default().bg(BG), a);
        if a.width < 70 || a.height < 12 {
            f.render_widget(
                Paragraph::new("Resize to 70 x 12 or larger · Esc back").fg(GOLD),
                a,
            );
            return;
        }
        let width = (a.width - 2).min(100);
        let mut line = |y: u16, text: Line| {
            f.render_widget(
                Paragraph::new(text),
                Rect::new((a.width - width) / 2, y, width, 1),
            )
        };
        let rows = Self::rows(a.height);
        let count = self.traces.len();
        let start = self
            .cursor
            .saturating_sub(rows / 2)
            .min(count.saturating_sub(rows));
        let title = "Saved traces  /  out/";
        line(
            1,
            Line::from(vec![
                title.bold().fg(CYAN),
                format!(
                    "     {}–{} of {}",
                    (start + 1).min(count),
                    (start + rows).min(count),
                    count
                )
                .fg(MUTED),
            ]),
        );
        let paths = &self.traces;
        let name_width = width as usize - 39;
        line(
            3,
            format!("  {:name_width$} {:>20}  Games  Turns", "File", "Seed")
                .fg(MUTED)
                .into(),
        );
        if paths.is_empty() {
            line(
                5,
                "No traces yet. Choose New simulation on the home screen."
                    .fg(GOLD)
                    .into(),
            );
        }
        for (i, path) in paths.iter().enumerate().skip(start).take(rows) {
            let name = path.file_name().unwrap_or_default().to_string_lossy();
            let mark = if path == &self.active { "•" } else { " " };
            let details = preview(path).unwrap_or_else(|| "Unreadable header".into());
            let row = format!("{mark} {name:name_width$.name_width$} {details}");
            line(
                4 + (i - start) as u16,
                if i == self.cursor {
                    row.bg(CYAN).fg(BG).bold()
                } else {
                    row.white()
                }
                .into(),
            );
        }
        if self.error {
            line(
                a.height - 3,
                "Comparison failed. Current trace unchanged. Try another file."
                    .fg(GOLD)
                    .into(),
            );
        } else if let Some(path) = paths.get(self.cursor) {
            line(
                a.height - 3,
                format!("{}   ·   Header preview only", path.display())
                    .fg(MUTED)
                    .into(),
            );
        }
        line(
            a.height - 1,
            "↑↓ select   Enter choose   PgUp/PgDn   Home/End   Esc cancel"
                .fg(CYAN)
                .into(),
        );
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn trace_selection_is_bounded() {
        let mut panel = Panel {
            active: "a.jsonl".into(),
            traces: vec!["a.jsonl".into(), "b.jsonl".into()],
            cursor: 0,
            error: false,
        };
        for key in [Key::Down, Key::PageDown, Key::End] {
            assert!(panel.key(key, 24).is_none());
        }
        assert_eq!(panel.key(Key::Enter, 24), Some("b.jsonl".into()));
        assert_eq!(panel.active, Path::new("a.jsonl"));
        panel.traces = vec![];
        assert_eq!(panel.key(Key::Enter, 24), None);
    }
}
