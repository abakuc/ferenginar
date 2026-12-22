use crate::data::{units, Kind, Market};
use crossterm::event::KeyCode as Key;
use std::{
    io::Write,
    process::{Command, Stdio},
    time::Duration,
};

pub const NAMES: [&str; 5] = ["Treasury", "P1", "P2", "P3", "P4"];
const SPEEDS: [u64; 6] = [1, 2, 4, 8, 16, 32];
pub struct Playback {
    pub prefix: Market,
    pub playing: bool,
    speed: usize,
    graphs: bool,
    pub diagram: String,
}
impl Playback {
    pub fn new(g: &Market, i: usize, graphs: bool) -> Self {
        let mut p = Self {
            prefix: Market::default(),
            playing: false,
            speed: 2,
            graphs,
            diagram: String::new(),
        };
        p.seek(g, i);
        p
    }
    pub fn rate(&self) -> u64 {
        SPEEDS[self.speed]
    }
    pub fn interval(&self) -> Duration {
        Duration::from_secs_f64(1.0 / self.rate() as f64)
    }
    pub fn index(&self) -> usize {
        self.prefix.events.len() - 1
    }
    fn seek(&mut self, g: &Market, index: usize) {
        self.seek_with(g, index, render);
    }
    fn seek_with(&mut self, g: &Market, index: usize, renderer: fn(&str) -> Option<String>) {
        let end = index.min(g.events.len() - 1);
        if self.prefix.events.len() > end + 1 {
            self.prefix = Market::default()
        }
        let p = &mut self.prefix;
        for e in &g.events[p.events.len()..end + 1] {
            p.flows[e.from][e.to] += e.after[e.to] - p.positions[e.to];
            p.positions = e.after;
            p.counts[e.kind as usize] += 1;
            if e.kind == Kind::Purchase {
                p.owners[e.site - 1] = e.from;
            }
            p.events.push(e.clone());
        }
        if end + 1 == g.events.len() {
            self.playing = false
        }
        let e = &p.events[end];
        let previous = if end == 0 {
            0
        } else {
            p.events[end - 1].after[e.to]
        };
        let amount = units(e.after[e.to] - previous);
        let from = NAMES[e.from];
        let to = NAMES[e.to];
        let action = format!("{:?} {amount}", e.kind);
        let simple = format!("{from}   ──▶   {action}   ──▶   {to}");
        self.diagram = if self.graphs {
            let source = format!("flowchart LR\n A[{from}] --> B[{action}]\n B --> C[{to}]\n");
            renderer(&source).unwrap_or_else(|| format!("Diagram unavailable\n{simple}"))
        } else {
            simple
        };
    }
    pub fn tick(&mut self, g: &Market) {
        if self.playing {
            self.seek(g, self.index() + 1)
        }
    }
    pub fn key(&mut self, k: Key, g: &Market) {
        use Key::*;
        match k {
            Char(' ') => {
                if self.index() + 1 == g.events.len() {
                    self.seek(g, 0)
                }
                self.playing = !self.playing;
            }
            Char('+' | '=') | Up => self.speed = (self.speed + 1).min(SPEEDS.len() - 1),
            Char('-') | Down => self.speed = self.speed.saturating_sub(1),
            _ => {
                let target = match k {
                    Right => self.index() + 1,
                    Left => self.index().saturating_sub(1),
                    PageDown => self.index() + 10,
                    PageUp => self.index().saturating_sub(10),
                    Home => 0,
                    End => g.events.len() - 1,
                    _ => return,
                };
                self.playing = false;
                self.seek(g, target);
            }
        }
    }
}
fn render(source: &str) -> Option<String> {
    let mut child = Command::new("./mermaid/target/debug/mermaid-cells")
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let sent = child.stdin.take()?.write_all(source.as_bytes());
    let output = child.wait_with_output().ok()?;
    if sent.is_err() || !output.status.success() {
        return None;
    }
    let text = String::from_utf8(output.stdout).ok()?;
    (!text.trim().is_empty() && !text.contains('\x1b')).then(|| text.trim_end().to_owned())
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn missing_renderer_preserves_movement() {
        let mut g = Market::default();
        let mut event: crate::data::Event = serde_json::from_str(
            include_str!("../../domain/journal.jsonl")
                .lines()
                .next()
                .unwrap(),
        )
        .unwrap();
        event.after = [-1000000000, 1000000000, 0, 0, 0];
        g.events.push(event);
        let mut p = Playback::new(&g, 0, false);
        p.graphs = true;
        p.seek_with(&g, 0, |_| None);
        assert!(p.diagram.contains("unavailable"));
        assert!(p.diagram.contains("Issue 100"));
        assert_eq!(p.prefix.positions, g.events[0].after);
    }
}
