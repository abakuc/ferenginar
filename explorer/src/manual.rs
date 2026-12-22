//! One section per Markdown H2. Headings and key descriptions stay in the guide.
use crossterm::event::KeyCode as Key;
use ratatui::{
    prelude::*,
    widgets::{Block, Borders, Paragraph},
};

const GUIDE: &str = include_str!("../../docs/explorer.md");
const CYAN: Color = Color::Rgb(83, 223, 236);
const GOLD: Color = Color::Rgb(255, 193, 100);
const MUTED: Color = Color::Rgb(150, 179, 202);

pub struct Manual {
    pages: Vec<&'static str>,
    page: usize,
    offset: usize,
}
impl Manual {
    pub fn new(topic: &str) -> Self {
        let pages: Vec<_> = GUIDE.split("\n## ").skip(1).map(str::trim).collect();
        let page = pages
            .iter()
            .position(|s| s.lines().next() == Some(topic))
            .unwrap_or(0);
        Self {
            pages,
            page,
            offset: 0,
        }
    }
    fn body(&self) -> impl Iterator<Item = &'static str> {
        self.pages[self.page]
            .lines()
            .skip(2)
            .filter(|s| !s.is_empty())
            .flat_map(|s| {
                s.starts_with("### ")
                    .then_some("")
                    .into_iter()
                    .chain(std::iter::once(s))
            })
            .skip_while(|s| s.is_empty())
    }
    fn rows(height: u16) -> usize {
        height.saturating_sub(6) as usize
    }
    pub fn key(&mut self, k: Key, height: u16) {
        let step = Self::rows(height);
        let max = self.body().count().saturating_sub(step);
        let n = self.pages.len();
        self.offset = self.offset.min(max);
        match k {
            Key::Right | Key::Tab => {
                self.page = (self.page + 1) % n;
                self.offset = 0;
            }
            Key::Left | Key::BackTab => {
                self.page = (self.page + n - 1) % n;
                self.offset = 0;
            }
            Key::Up | Key::Char('k') => self.offset = self.offset.saturating_sub(1),
            Key::Down | Key::Char('j') => self.offset = (self.offset + 1).min(max),
            Key::PageDown | Key::Char(' ') => self.offset = (self.offset + step).min(max),
            Key::PageUp => self.offset = self.offset.saturating_sub(step),
            Key::Home => self.offset = 0,
            Key::End => self.offset = max,
            _ => (),
        }
    }

    pub fn draw(&self, f: &mut Frame) -> Rect {
        let a = f.area();
        let width = (a.width / 3).clamp(40, 48).min(a.width);
        let side = Rect::new(a.width - width, 0, width, a.height);
        let left = Rect::new(0, 0, a.width - width, a.height);
        f.render_widget(
            Block::default()
                .bg(Color::Rgb(12, 29, 46))
                .borders(Borders::LEFT)
                .border_style(CYAN),
            side,
        );
        if width < 40 || a.height < 10 {
            f.render_widget(Paragraph::new("Esc back · Resize for help").fg(GOLD), side);
            return left;
        }
        let mut line = |y: u16, text: Line| {
            f.render_widget(Paragraph::new(text), Rect::new(side.x + 2, y, width - 3, 1))
        };
        let title = self.pages[self.page].lines().next().unwrap_or_default();
        line(
            0,
            Line::from(vec![
                "FERENGINAR(1)".fg(CYAN).bold(),
                format!("   Manual    {}/{}", self.page + 1, self.pages.len()).fg(MUTED),
            ]),
        );
        line(2, format!("←  {title}  →").fg(GOLD).bold().into());
        let rows = Self::rows(a.height);
        let count = self.body().count();
        let start = self.offset.min(count.saturating_sub(rows));
        for (i, s) in self.body().skip(start).take(rows).enumerate() {
            line(4 + i as u16, format_line(s));
        }
        line(
            a.height - 2,
            format!(
                "↑↓ scroll   {}–{} of {}",
                start + 1,
                (start + rows).min(count),
                count
            )
            .fg(MUTED)
            .into(),
        );
        line(a.height - 1, "← → section    q / Esc close".fg(CYAN).into());
        left
    }
}
fn format_line(s: &'static str) -> Line<'static> {
    if let Some(label) = s.strip_prefix("### ") {
        return label.bold().fg(GOLD).into();
    }
    if let Some((key, desc)) = s.strip_prefix("- `").and_then(|item| item.split_once("` ")) {
        return Line::from(vec![format!("{key:<12}").bold().fg(CYAN), desc.white()]);
    }
    if let Some(example) = s.strip_prefix("    ") {
        return format!("$ {example}").fg(CYAN).into();
    }
    s.white().into()
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn all_sections_fit_and_are_reachable() {
        let mut help = Manual::new("HOME");
        for page in 0..8 {
            assert_eq!(help.page, page);
            for s in help.body() {
                assert!(format_line(s).width() <= 37, "{s}");
            }
            help.key(Key::End, 12);
            assert!(help.offset > 0);
            help.key(Key::Right, 12);
            assert_eq!(help.offset, 0);
        }
        assert_eq!(help.page, 0);
        help.key(Key::Left, 24);
        assert_eq!(help.page, 7);
    }
}
