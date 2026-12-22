//! A bounded 48 by 15 stage, sampled at 12 fps. Each transform uses the
//! outgoing silhouette as its particle source, including on skipped frames.
use super::{BLUE, BRAIN, CYAN, DIVING, FLUKES, GOLD, ICE, LIGHT, SURFACE};
use ratatui::prelude::*;

#[derive(Clone, Copy)]
struct Point(i32, i32, char, Color);

fn shape(art: &str, x: i32, y: i32) -> Vec<Point> {
    let mut points = Vec::new();
    for (j, line) in art.lines().enumerate() {
        for (i, ch) in line.chars().enumerate() {
            if ch == ' ' {
                continue;
            }
            let ink = match ch {
                'o' | '*' => GOLD,
                '|' => ICE,
                _ if j < 4 => CYAN,
                _ => BLUE,
            };
            points.push(Point(x + i as i32, y + j as i32, ch, ink));
        }
    }
    points
}

fn blend(a: i32, b: i32, p: f32) -> i32 {
    (a as f32 + (b - a) as f32 * p).round() as i32
}

// Pair nearby columns so the silhouettes coalesce without random flicker.
fn morph(mut a: Vec<Point>, mut b: Vec<Point>, p: f32) -> Vec<Point> {
    a.sort_by_key(|v| (v.0, v.1));
    b.sort_by_key(|v| (v.0, v.1));
    let n = a.len().max(b.len());
    (0..n)
        .map(|i| {
            let from = a[i * a.len() / n];
            let to = b[i * b.len() / n];
            let Point(_, _, ch, ink) = if p < 0.5 { from } else { to };
            Point(
                blend(from.0, to.0, p),
                blend(from.1, to.1, p),
                if (0.3..0.7).contains(&p) { '.' } else { ch },
                ink,
            )
        })
        .collect()
}

fn galaxy(t: usize, x: i32, y: i32, size: f32, tilt: f32) -> Vec<Point> {
    let mut stars = Vec::new();
    let count = (size * 2.5) as usize;
    for arm in 0..3 {
        for i in 1..=count {
            let r = i as f32 / count as f32;
            let angle = arm as f32 * std::f32::consts::TAU / 3. + r * 5. - t as f32 * 0.15;
            let dx = r * size * angle.cos();
            let dy = r * size * angle.sin() * tilt;
            stars.push(Point(
                x + dx.round() as i32,
                y + dy.round() as i32,
                if i % 9 == 0 {
                    '*'
                } else if i % 3 == 0 {
                    '+'
                } else {
                    '.'
                },
                [CYAN, BLUE, ICE][arm],
            ));
        }
    }
    stars.push(Point(x, y, '*', GOLD));
    stars
}

fn spiral(t: usize) -> Vec<Point> {
    let size = ((t - 8) as f32 * 1.6).min(21.);
    let tilt = 0.33 - 0.29 * (t.saturating_sub(29) as f32 / 11.).min(1.);
    galaxy(t, 23, 7, size, tilt)
}

fn swim(t: usize) -> Vec<Point> {
    let mut body = shape(SURFACE, ((t - 96) / 6) as i32, 3);
    for Point(x, y, _, _) in &mut body {
        // The flukes beat vertically while the head stays nearly level.
        if *x < 10 {
            *y += (((t - 96) as f32 * 0.35).sin() * (10 - *x) as f32 / 6.).round() as i32;
        }
    }
    body
}

fn circuits(t: usize) -> Vec<Point> {
    let mut board = Vec::new();
    for side in [0, 37] {
        for j in 0..15 {
            let y = (j + 15 - (t / 3) % 15) % 15;
            let line = match j {
                3 | 9 => "   |||||   ",
                4 | 8 => " +-------+ ",
                5..=7 => "=|       |=",
                _ => " . | | | . ",
            };
            for (i, c) in line.chars().enumerate() {
                if c != ' ' {
                    board.push(Point(
                        side + i as i32,
                        y as i32,
                        c,
                        if (i + t) % 13 == 0 { GOLD } else { BLUE },
                    ));
                }
            }
        }
    }
    board
}

// Bilateral pairs trace two lobes and meet at the lower tip.
fn flock(t: usize) -> Vec<Point> {
    let outline = [
        (2, 3),
        (5, 2),
        (9, 1),
        (13, 1),
        (17, 2),
        (20, 4),
        (19, 6),
        (16, 8),
        (12, 10),
        (8, 11),
        (4, 12),
    ];
    let mut swarm = Vec::new();
    for (i, (dx, y)) in outline.into_iter().enumerate() {
        for side in [-1, 1] {
            let age = t.saturating_sub(151 + i / 2);
            let spread = (age as f32 / 12.).min(1.);
            let gather = (age.saturating_sub(12) as f32 / 13.).min(1.);
            let sx = blend(23, 23 + side * (3 + (i as i32 * 7) % 18), spread);
            let sy = blend(8, (i as i32 * 5 + 2) % 14, spread);
            let x = blend(sx, 23 + side * dx, gather);
            let y = blend(sy, y, gather);
            let wings = if (t / 3 + i) % 2 == 0 { r"\o/" } else { ">i<" };
            let ink = if i % 4 == 0 {
                GOLD
            } else if side < 0 {
                CYAN
            } else {
                ICE
            };
            for (j, ch) in wings.chars().enumerate() {
                swarm.push(Point(x + j as i32 - 1, y, ch, ink));
            }
        }
    }
    if t >= 176 {
        swarm.extend(shape(">i<", 22, 13));
    }
    swarm
}

fn scene(t: usize) -> Vec<Point> {
    let brain = || shape(BRAIN, 10, 2);
    match t {
        0..=8 => vec![Point(
            23,
            7,
            match t {
                0..=4 => '.',
                5..=6 => 'o',
                _ => '*',
            },
            CYAN,
        )],
        9..=40 => spiral(t),
        41..=52 => morph(spiral(40), brain(), (t - 40) as f32 / 12.),
        53..=80 => {
            let mut points = brain();
            let (x, y) = [(4, 4), (7, 3), (10, 2), (11, 4), (9, 6), (6, 7)][(t - 53) / 5];
            for dx in [x, 27 - x] {
                points.push(Point(10 + dx, 2 + y, '*', GOLD));
            }
            points
        }
        81..=95 => morph(brain(), swim(96), (t - 80) as f32 / 16.),
        96..=125 => {
            let mut stars = galaxy(t, 12 - ((t - 96) / 4) as i32, 2, 6., 0.32);
            stars.extend(galaxy(t, 40 - ((t - 96) / 3) as i32, 12, 7., 0.28));
            stars.retain(|p| p.1 < 2 || p.1 > 10 || (p.1 > 8 && p.0 > 32));
            stars.extend(swim(t));
            stars
        }
        126..=150 => {
            let mut points = circuits(t);
            let diving = || shape(DIVING, 13, 2);
            let tail = || shape(FLUKES, 0, 5);
            points.extend(match t {
                126..=130 => morph(swim(125), diving(), (t - 125) as f32 / 5.),
                131..=137 => diving(),
                138..=142 => morph(diving(), tail(), (t - 137) as f32 / 5.),
                _ => shape(FLUKES, 0, 5 + ((t - 142) / 2) as i32),
            });
            points
        }
        151..=161 => morph(shape(FLUKES, 0, 9), flock(t), (t - 150) as f32 / 11.),
        162..=195 => flock(t),
        _ => morph(flock(195), shape(LIGHT, 8, 0), (t - 195) as f32 / 14.),
    }
}

pub(super) fn render(buf: &mut Buffer, left: u16, top: u16, t: usize, colour: bool) {
    for Point(x, y, ch, ink) in scene(t) {
        if (0..48).contains(&x) && (0..15).contains(&y) {
            let cell = &mut buf[(left + x as u16, top + y as u16)];
            cell.set_char(ch);
            if colour {
                cell.set_fg(ink);
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn dive_fits_between_chips() {
        let whale = shape(DIVING, 13, 2);
        assert!(whale.iter().all(|p| (11..37).contains(&p.0) && p.1 < 15));
        assert!(scene(134)
            .iter()
            .any(|p| p.2 == 'o' && (11..37).contains(&p.0)));
    }
    #[test]
    fn spiral_rotates_then_flattens_and_the_heart_has_two_lobes() {
        let rows = |t| {
            spiral(t)
                .into_iter()
                .map(|p| (p.1 - 7).abs())
                .max()
                .unwrap()
        };
        assert_ne!(spiral(24)[30].0, spiral(27)[30].0);
        assert!(rows(24) >= 6 && rows(40) <= 1);
        let heart = flock(190);
        for (x, y) in [(10, 1), (36, 1), (3, 4), (43, 4), (23, 13)] {
            assert!(heart.iter().any(|p| (p.0, p.1) == (x, y)));
        }
        assert!(!heart.iter().any(|p| p.0 == 23 && p.1 < 13));
    }
}
