use crate::{
    data::{units, Kind, Market},
    App, Run,
};
use ratatui::{
    prelude::*,
    widgets::{Block, Borders, Paragraph},
};

const BG: Color = Color::Rgb(7, 17, 29);
const PANEL: Color = Color::Rgb(12, 29, 46);
const EDGE: Color = Color::Rgb(62, 98, 124);
const TEXT: Color = Color::Rgb(222, 235, 248);
const MUTED: Color = Color::Rgb(150, 179, 202);
const ICE: Color = Color::Rgb(83, 223, 236);
const GOLD: Color = Color::Rgb(255, 193, 100);
const PALETTE: [Color; 5] = [
    GOLD,
    ICE,
    Color::LightMagenta,
    Color::LightBlue,
    Color::LightGreen,
];
use crate::play::{Playback, NAMES};

fn panel(f: &mut Frame, area: Rect, title: String, active: bool) -> Rect {
    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if active { ICE } else { EDGE })
        .title(
            format!(" {title} ")
                .fg(if active { ICE } else { TEXT })
                .bold(),
        )
        .bg(PANEL);
    let inner = block.inner(area);
    f.render_widget(block, area);
    inner
}
fn line(f: &mut Frame, a: Rect, y: u16, l: Line, chosen: bool) {
    if y < a.height {
        f.render_widget(
            Paragraph::new(l).style(if chosen {
                Style::new().bg(ICE).fg(BG).bold()
            } else {
                Style::new().fg(TEXT)
            }),
            Rect::new(a.x, a.y + y, a.width, 1),
        )
    }
}
fn start(index: usize, count: usize, height: usize) -> usize {
    index
        .saturating_sub(height / 2)
        .min(count.saturating_sub(height))
}
fn compact(f: &mut Frame, area: Rect, app: &App, r: &Run) {
    let g = app
        .playback
        .as_ref()
        .map_or(&r.games[app.game], |p| &p.prefix);
    let mut rows = vec![
        " Ferenginar · Offline".fg(ICE).bold().into(),
        format!(" Seed {}", r.seed).fg(MUTED).into(),
        format!(" Game {} of {}", app.game + 1, r.games.len())
            .bold()
            .into(),
        Line::default(),
    ];
    if let Some(p) = &app.playback {
        rows.push(format!(" PAUSED   Event {}", p.index()).fg(GOLD).into());
    } else if app.journal {
        rows.push(
            match app.filtered.get(app.row) {
                Some(i) => format!(" Journal   Event {i}"),
                None => " No matching events".into(),
            }
            .fg(GOLD)
            .into(),
        );
    } else {
        let [_, b, rent, stay, d] = g.counts;
        rows.push(" TURN MIX".fg(GOLD).bold().into());
        for (label, n) in [
            ("Bought", b),
            ("Rent", rent),
            ("Stay", stay),
            ("Declined", d),
        ] {
            rows.push(format!(" {label:<12}{n:>10}").into());
        }
    }
    rows.push(Line::default());
    rows.push(" POSITIONS".fg(GOLD).bold().into());
    for (i, n) in g.positions.iter().enumerate() {
        let text = format!(" {:<10}{:>16}", NAMES[i], units(*n));
        rows.push(
            if app.account == Some(i) {
                text.fg(BG).bg(ICE)
            } else {
                text.fg(TEXT)
            }
            .into(),
        );
    }
    rows.push(Line::default());
    rows.push(" Esc  Return to dashboard".fg(MUTED).into());
    f.render_widget(Paragraph::new(rows).fg(TEXT), area);
}

pub fn draw(f: &mut Frame, area: Rect, app: &App, r: &Run) {
    f.render_widget(Block::default().bg(BG), area);
    if area.width < f.area().width && area.width < 78 {
        return compact(f, area, app, r);
    }
    if area.width < 78 || area.height < 24 {
        f.render_widget(
            Paragraph::new("Resize to 78 × 24 or larger · q quit").fg(GOLD),
            area,
        );
        return;
    }
    let Some([top, path, upper, lower, keys, note, extra]) =
        panels(area, app.journal && app.playback.is_none())
    else {
        f.render_widget(
            Paragraph::new("Gooey layout unavailable · q quit").fg(GOLD),
            area,
        );
        return;
    };
    let g = &r.games[app.game];
    line(
        f,
        top,
        0,
        Line::from(vec![
            " Ferenginar · ".fg(MUTED),
            "Offline model".fg(ICE),
            format!(
                "  Seed {}  Games {}  Turns/game {}",
                r.seed,
                r.games.len(),
                r.turns
            )
            .fg(TEXT),
        ]),
        false,
    );
    let file: String = app
        .file
        .to_string_lossy()
        .chars()
        .filter(|c| !c.is_control())
        .collect();
    line(
        f,
        path,
        0,
        Line::from(vec![" Trace  ".fg(MUTED), file.fg(TEXT)]),
        false,
    );
    if let Some(p) = &app.playback {
        playback(f, path, upper, p, app.game, g.events.len());
        if app.matrix {
            matrix(f, lower, &p.prefix, None);
            if !extra.is_empty() {
                chart(f, extra, &p.prefix, None)
            }
        } else {
            chart(f, lower, &p.prefix, None);
            if !extra.is_empty() {
                matrix(f, extra, &p.prefix, None)
            }
        }
        line(
            f,
            keys,
            0,
            " Space play/pause  ←→ step  +/- speed  m flows  t traces  ? help  Esc back"
                .fg(ICE)
                .into(),
            false,
        );
        line(
            f,
            note,
            0,
            " Recorded model · source revision excluded · scale 7 · no ledger"
                .fg(MUTED)
                .into(),
            false,
        );
        return;
    }
    let stage = if app.journal {
        2
    } else if app.account.is_some() {
        1
    } else {
        0
    };
    let labels = [
        format!(" 01  Game {}/{} ", app.game + 1, r.games.len()),
        format!(" 02  {} ", app.account.map_or("All accounts", |a| NAMES[a])),
        format!(
            " 03  {} ",
            if app.declines { "Declines" } else { "Journal" }
        ),
    ];
    let mut route = vec!["  ".into()];
    for (i, s) in labels.into_iter().enumerate() {
        if i != 0 {
            route.push(" ──▶ ".fg(EDGE))
        }
        route.push(if stage == i {
            s.bg(GOLD).fg(BG).bold()
        } else {
            s.bg(PANEL).fg(TEXT)
        })
    }
    line(f, path, 1, Line::from(route), false);
    if app.journal {
        journal(f, upper, lower, app, g)
    } else {
        if let Some(a) = app.account {
            accounts(f, upper, g, a)
        } else {
            markets(f, upper, r, app.game)
        }
        if !extra.is_empty() {
            if app.matrix {
                chart(f, extra, g, app.account)
            } else {
                matrix(f, extra, g, app.account)
            }
        }
        if app.matrix {
            matrix(f, lower, g, app.account)
        } else {
            chart(f, lower, g, app.account)
        }
    }
    line(
        f,
        keys,
        0,
        if app.journal {
            " ↑↓ move  ← back  a all  d declines  g play  n/p game  t traces  ? help  q"
        } else {
            " ↑↓ move  ↵ open  ← back  m flows  g playback  t traces  ? help  q exit"
        }
        .fg(ICE)
        .into(),
        false,
    );
    line(
        f,
        note,
        0,
        " Report · source revision excluded · scale 7 · offline model only"
            .fg(MUTED)
            .into(),
        false,
    );
}

fn markets(f: &mut Frame, area: Rect, r: &Run, game: usize) {
    let a = panel(f, area, "GAMES   /   Turn mix".into(), true);
    line(
        f,
        a,
        0,
        "  Game    Bought    Rent    Stay    Declined     Declines / turns"
            .fg(MUTED)
            .into(),
        false,
    );
    let h = a.height as usize - 1;
    let begin = start(game, r.games.len(), h);
    for (y, (id, g)) in r.games.iter().enumerate().skip(begin).take(h).enumerate() {
        let [_, b, rent, s, d] = g.counts;
        let bp = (d * 10000 + r.turns / 2) / r.turns;
        let ratio = format!("{}.{:02}", bp / 100, bp % 100);
        let bar = "█".repeat((d * 16).div_ceil(r.turns));
        let selected = id == game;
        let row = format!(
            " {} {:>3}    {b:>6}  {rent:>6}  {s:>6}      {d:>6}     {ratio:>6}%  ",
            if selected { "▶" } else { " " },
            id + 1
        );
        line(
            f,
            a,
            y as u16 + 1,
            Line::from(vec![
                row.into(),
                if selected { bar.into() } else { bar.fg(GOLD) },
            ]),
            selected,
        )
    }
}
fn accounts(f: &mut Frame, area: Rect, g: &Market, selected: usize) {
    let a = panel(f, area, "ACCOUNTS   /   Final positions".into(), true);
    line(
        f,
        a,
        0,
        "   Account         In        Out       Final       Sites owned"
            .fg(MUTED)
            .into(),
        false,
    );
    for (id, name) in NAMES.iter().enumerate() {
        let mut incoming = 0;
        let mut outgoing = 0;
        let mut prior = 0;
        for e in &g.events {
            let delta = e.after[id] - prior;
            prior = e.after[id];
            incoming += delta.max(0);
            outgoing += (-delta).max(0)
        }
        let sites = g
            .owners
            .iter()
            .enumerate()
            .filter(|(_, owner)| **owner == id && id != 0)
            .map(|(s, _)| (s + 1).to_string())
            .collect::<Vec<_>>()
            .join(", ");
        line(
            f,
            a,
            id as u16 + 1,
            format!(
                " {} {name:<9} {:>8}   {:>8}   {:>9}       {sites}",
                if id == selected { "▶" } else { " " },
                units(incoming),
                units(outgoing),
                units(prior)
            )
            .into(),
            id == selected,
        );
    }
}
fn chart(f: &mut Frame, area: Rect, g: &Market, account: Option<usize>) {
    let a = panel(
        f,
        area,
        format!(
            "POSITION HISTORY   /   Game net {}   ·   current values at right",
            units(g.positions.iter().sum())
        ),
        false,
    );
    let width = (a.width as usize - 26).min(g.events.len());
    let max = g
        .events
        .iter()
        .flat_map(|e| e.after[1..].iter())
        .copied()
        .max()
        .unwrap_or(1)
        .max(1);
    for id in 0..5 {
        let mut path = String::new();
        for x in 1..=width {
            let v = g.events[x * g.events.len() / width - 1].after[id];
            let level = if id == 0 {
                (4000000000 + v) * 8 / 4000000000
            } else {
                v * 8 / max
            };
            path.push(['·', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'][level.clamp(0, 8) as usize]);
        }
        let color = if account.is_none_or(|a| a == id) {
            PALETTE[id]
        } else {
            MUTED
        };
        line(
            f,
            a,
            id as u16,
            Line::from(vec![
                format!(" {:<9}", NAMES[id]).fg(color),
                path.fg(color),
                format!("{:>11}", units(g.positions[id])).bold(),
            ]),
            false,
        )
    }
    line(
        f,
        a,
        6,
        format!(
            " Players 0…{}  ·  Treasury −400…0  ·  sampled left to right",
            units(max)
        )
        .fg(MUTED)
        .into(),
        false,
    );
}
fn journal(f: &mut Frame, area: Rect, detail: Rect, app: &App, g: &Market) {
    let n = app.filtered.len();
    let a = panel(
        f,
        area,
        format!(
            "JOURNAL   /   {} of {n}   ·   Home / End   ·   PgUp / PgDn",
            if n == 0 { 0 } else { app.row + 1 }
        ),
        true,
    );
    line(
        f,
        a,
        0,
        "    Index    Turn    Action        Site    From       To          Moved"
            .fg(MUTED)
            .into(),
        false,
    );
    let h = a.height as usize - 1;
    let begin = start(app.row, n, h);
    for (y, &i) in app.filtered.iter().skip(begin).take(h).enumerate() {
        let e = &g.events[i];
        let turn = i.checked_sub(4).map_or("-".into(), |t| t.to_string());
        let site = if e.site == 0 {
            "-".into()
        } else {
            e.site.to_string()
        };
        let before = if i == 0 {
            0
        } else {
            g.events[i - 1].after[e.to]
        };
        let selected = begin + y == app.row;
        let text = format!(
            " {} {:>6}  {turn:>6}    {:<10}    {site:<4}    {:<9}  {:<8} {:>8}",
            if selected { "▶" } else { " " },
            i,
            format!("{:?}", e.kind),
            NAMES[e.from],
            NAMES[e.to],
            units(e.after[e.to] - before)
        );
        line(
            f,
            a,
            y as u16 + 1,
            if !selected && e.kind == Kind::Decline {
                text.fg(GOLD).into()
            } else {
                text.into()
            },
            selected,
        );
    }
    let Some(&i) = app.filtered.get(app.row) else {
        line(
            f,
            a,
            2,
            " No matching events. Press d to clear the decline filter."
                .fg(GOLD)
                .into(),
            false,
        );
        return;
    };
    let e = &g.events[i];
    let before = if i == 0 {
        [0; 5]
    } else {
        g.events[i - 1].after
    };
    let moved = e.after[e.to] - before[e.to];
    let b = panel(
        f,
        detail,
        format!(
            "EVENT {i}   /   {:?}   ·   Net {}",
            e.kind,
            units(e.after.iter().sum())
        ),
        false,
    );
    let description = match e.kind {
        Kind::Decline => format!(
            "Insufficient funds for rent · required 5 · available {} · moved 0",
            units(before[e.from])
        ),
        Kind::Stay => "Own site · no payment due".into(),
        _ => format!(
            "{}  ────  {} units  ────▶  {}",
            NAMES[e.from],
            units(moved),
            NAMES[e.to]
        ),
    };
    line(
        f,
        b,
        1,
        format!("   {description}").fg(GOLD).bold().into(),
        false,
    );
    line(
        f,
        b,
        3,
        "   Account         Before       Change        After"
            .fg(MUTED)
            .into(),
        false,
    );
    for (y, id) in [e.from, e.to].into_iter().enumerate() {
        if y == 1 && e.from == e.to {
            break;
        }
        line(
            f,
            b,
            y as u16 + 4,
            format!(
                "   {:<9}   {:>10}   {:>10}   {:>10}",
                NAMES[id],
                units(before[id]),
                units(e.after[id] - before[id]),
                units(e.after[id])
            )
            .fg(PALETTE[id])
            .into(),
            false,
        )
    }
}

fn matrix(f: &mut Frame, area: Rect, g: &Market, selected: Option<usize>) {
    let a = panel(
        f,
        area,
        "TRANSFER MAP   /   Gross units   ·   m history".into(),
        false,
    );
    let max = g
        .flows
        .iter()
        .flatten()
        .copied()
        .max()
        .unwrap_or_default()
        .max(1);
    let mut header = " From ↓   To →".to_string();
    for name in NAMES {
        header.push_str(&format!("{name:>11}"))
    }
    line(f, a, 0, header.fg(MUTED).into(), false);
    for (from, flows) in g.flows.iter().enumerate() {
        let mut cells = vec![format!(" {:<13}", NAMES[from]).fg(PALETTE[from])];
        for (to, &amount) in flows.iter().enumerate() {
            let level = (amount * 145 / max) as u8;
            let value = if amount == 0 {
                "·".into()
            } else {
                units(amount)
            };
            let mut cell = format!("{value:>10} ")
                .bg(Color::Rgb(12, 35 + level / 2, 50 + level))
                .fg(TEXT);
            if selected.is_some_and(|a| a != from && a != to) {
                cell = cell.fg(MUTED).bg(PANEL)
            }
            cells.push(cell);
        }
        line(f, a, from as u16 + 1, Line::from(cells), false);
    }
    line(
        f,
        a,
        7,
        " Rows pay columns   ·   Brighter = more value   ·   Dot = zero"
            .fg(MUTED)
            .into(),
        false,
    );
}

unsafe extern "C" {
    fn market_layout(width: u16, height: u16, journal: bool, out: *mut [[u16; 4]; 7]) -> bool;
}
fn panels(area: Rect, journal: bool) -> Option<[Rect; 7]> {
    let mut cells = [[0; 4]; 7];
    // SAFETY: layout.zig writes exactly seven arrays of four u16 cells,
    // synchronously, without retaining the aligned pointer.
    if !unsafe { market_layout(area.width, area.height, journal, &mut cells) } {
        return None;
    }
    let boxes = cells.map(|[x, y, w, h]| Rect::new(x, y, w, h));
    if boxes
        .iter()
        .any(|r| r.right() > area.width || r.bottom() > area.height)
        || boxes[2].height < 9
        || boxes[3].height < 10
    {
        return None;
    }
    Some(boxes)
}

#[test]
fn gooey_reflows_modules() {
    for (w, h, journal, split) in [
        (78, 24, false, false),
        (98, 34, false, true),
        (157, 24, false, true),
        (160, 40, true, false),
    ] {
        let boxes = panels(Rect::new(0, 0, w, h), journal).unwrap();
        assert_eq!(!boxes[6].is_empty(), split);
        for (i, a) in boxes.iter().enumerate() {
            for b in &boxes[i + 1..] {
                assert!(!a.intersects(*b), "{boxes:?}");
            }
        }
        assert_eq!(boxes[5].bottom(), h);
    }
}

fn playback(f: &mut Frame, path: Rect, upper: Rect, p: &Playback, game: usize, total: usize) {
    let g = &p.prefix;
    let i = p.index();
    let e = &g.events[i];
    let state = if p.playing {
        "PLAYING"
    } else if i + 1 == total {
        "END"
    } else {
        "PAUSED"
    };
    let turn = if i < 4 {
        "Issuance".into()
    } else {
        format!("Turn {}", i - 4)
    };
    line(
        f,
        path,
        1,
        Line::from(vec![
            format!(" {state} ").bg(GOLD).fg(BG).bold(),
            format!(
                "  Game {}   ·   Event {i}/{}   ·   {turn}   ·   {} events/s",
                game + 1,
                total - 1,
                p.rate()
            )
            .fg(TEXT),
        ]),
        false,
    );
    let title = if e.site == 0 {
        "ISSUANCE".into()
    } else {
        format!(
            "SITE {}   /   Owner {}",
            e.site,
            NAMES[g.owners[e.site - 1]]
        )
    };
    let a = panel(f, upper, format!("{title}   ·   Recorded action"), true);
    let done = a.width as usize * (i + 1) / total;
    line(
        f,
        a,
        0,
        Line::from(vec![
            "━".repeat(done).fg(ICE),
            "─".repeat(a.width as usize - done).fg(EDGE),
        ]),
        false,
    );
    for (y, s) in p.diagram.lines().take(3).enumerate() {
        line(
            f,
            a,
            y as u16 + 1,
            format!("   {s}")
                .fg(if e.kind == Kind::Decline { GOLD } else { ICE })
                .into(),
            false,
        );
    }
    let [_, buy, rent, stay, decline] = g.counts;
    line(
        f,
        a,
        4,
        format!("   Purchased {buy}   ·   Rent {rent}   ·   Stays {stay}   ·   Declined {decline}")
            .fg(TEXT)
            .into(),
        false,
    );
    let mut sites = String::from("   Titles   ");
    for (s, &owner) in g.owners.iter().enumerate() {
        sites.push_str(&format!(
            " {} → {:<4}  ",
            s + 1,
            if owner == 0 { "—" } else { NAMES[owner] }
        ));
    }
    line(f, a, 5, sites.fg(MUTED).into(), false);
    let before = if i == 0 {
        [0; 5]
    } else {
        g.events[i - 1].after
    };
    line(
        f,
        a,
        6,
        format!(
            "   {}  {} → {}       {}  {} → {}",
            NAMES[e.from],
            units(before[e.from]),
            units(e.after[e.from]),
            NAMES[e.to],
            units(before[e.to]),
            units(e.after[e.to])
        )
        .fg(GOLD)
        .into(),
        false,
    );
}
