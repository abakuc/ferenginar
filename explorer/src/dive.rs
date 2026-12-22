//! Skippable opening. Optional checksum-pinned media stays outside model traces.
use crossterm::event::{self, Event, KeyEventKind};
use ratatui::prelude::*;
use std::{
    env,
    io::{self, IsTerminal},
    process::{Child, Command, Stdio},
    time::{Duration, Instant},
};
const W: usize = 160;
const H: usize = 90;
pub struct Dive(Option<Vec<u8>>);
impl Dive {
    fn pixel(&self, x: usize, y: usize, t: usize) -> Color {
        if let Some(p) = &self.0 {
            let i = ((t * H + y) * W + x) * 3;
            return Color::Rgb(p[i], p[i + 1], p[i + 2]);
        }
        ocean(x as f32, y as f32, t as f32 / 60.0)
    }
    pub fn draw(&self, f: &mut Frame, t: usize) {
        let a = f.area();
        if a.width < 22 || a.height < 8 {
            return;
        }
        let w = a.width.min(160).min((a.height - 3).saturating_mul(32) / 9);
        let h = (w * 9 / 32).max(1);
        let left = (a.width - w) / 2;
        let top = (a.height - h - 3) / 2;
        let buf = f.buffer_mut();
        let mono = env::var_os("NO_COLOR").is_some_and(|s| !s.is_empty());
        for j in 0..h {
            for i in 0..w {
                let x = i as usize * W / w as usize;
                let y = |offset| (2 * j as usize + offset) * H / (h as usize * 2);
                let upper = self.pixel(x, y(0), t);
                let lower = self.pixel(x, y(1), t);
                let cell = &mut buf[(left + i, top + j)];
                if mono {
                    cell.set_char(shade(upper, lower));
                } else {
                    cell.set_char('▀').set_fg(upper).set_bg(lower);
                }
            }
        }
        for (i, (s, color)) in [
            ("A B A K U C", Color::White),
            (
                "shapes light into living systems",
                Color::Rgb(255, 202, 112),
            ),
            ("any key to skip", Color::DarkGray),
        ]
        .iter()
        .enumerate()
        {
            if a.width as usize >= s.len() {
                buf.set_string(
                    (a.width - s.len() as u16) / 2,
                    top + h + i as u16,
                    *s,
                    Style::default().fg(*color),
                );
            }
        }
    }
}

fn shade(upper: Color, lower: Color) -> char {
    fn intensity(c: Color) -> u16 {
        if let Color::Rgb(r, g, b) = c {
            (3 * u16::from(r) + 6 * u16::from(g) + u16::from(b)) / 10
        } else {
            0
        }
    }
    let (a, b) = (intensity(upper), intensity(lower));
    if a.abs_diff(b) > 40 {
        return if a > b { '▀' } else { '▄' };
    }
    match (a + b) / 2 {
        0..=17 => ' ',
        18..=26 => '·',
        27..=40 => ':',
        41..=56 => '+',
        57..=75 => '░',
        76..=101 => '▒',
        102..=146 => '▓',
        _ => '█',
    }
}

// Original procedural fallback. Smooth pitch into the dive, with increasing
// lateral displacement toward the tail and two independently shaded flukes.
fn ocean(x: f32, y: f32, t: f32) -> Color {
    let d = ((t - 0.34) * 1.7).clamp(0., 1.);
    let dive = d * d * (3. - 2. * d);
    let (s, c) = (1.12 * dive).sin_cos();
    let dx = x - (-44. + 154. * (1. - (1. - t).powi(3)));
    let dy = y - (30. + 76. * dive);
    let u = dx * c + dy * s;
    let tail = ((-u - 5.) / 43.).clamp(0., 1.);
    let v = dy * c - dx * s - 7. * tail * tail * (t * 16. + u * 0.04).sin();
    let r = if u > 3. {
        11. - ((u - 32.).max(0.) / 6.).powi(2) * 5.
    } else {
        (11. + u * 0.22).max(1.2)
    };
    if (u - 29.).hypot(v - 3.) < 1.65 {
        return Color::Rgb(255, 192, 84);
    }
    if u > 13. && u < 37. && (v - 7. + u * 0.02).abs() < 0.85 {
        return Color::Rgb(186, 240, 252);
    }
    let flukes = ((-u - 43.) - v.abs() * 0.86).abs() < 4. - 0.19 * v.abs() && v.abs() < 14.;
    let fin = (v - 8. - (8. - u) * 0.52).abs() < 2.6 && (-10. ..10.).contains(&u);
    if flukes || fin || ((-45. ..38.).contains(&u) && v.abs() < r) {
        let light = (0.54 - 0.44 * v / r + 0.08 * (0.32 * u + v * 0.5).sin()).clamp(0., 1.);
        return Color::Rgb(
            14 + (34. * light) as u8,
            45 + (151. * light) as u8,
            85 + (159. * light) as u8,
        );
    }
    let wave = (x * 0.17 + t * 6.).sin() + (x * 0.49 - t * 11.).sin() * 0.45;
    let light = (1. - y / 90.).powi(2) * (0.65 + 0.22 * (x * 0.21 + y * 0.08 + t * 4.).cos());
    if (y - 3. - wave).abs() < 0.6 {
        return Color::Rgb(42, 161, 189);
    }
    if ((x as usize * 71 + y as usize * 31) % 499 == 0) && y > 6. {
        return Color::Rgb(92, 171, 202);
    }
    Color::Rgb(3, 12 + (90. * light) as u8, 27 + (120. * light) as u8)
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
fn load(name: &str, path: &str, frames: usize) -> Option<Vec<u8>> {
    if !Command::new("bash")
        .args(["explorer/media.sh", name])
        .status()
        .ok()?
        .success()
    {
        return None;
    }
    let result = Command::new("ffmpeg")
        .args([
            "-nostdin",
            "-v",
            "error",
            "-threads",
            "1",
            "-filter_threads",
            "1",
            "-i",
            path,
            "-an",
            "-pix_fmt",
            "rgb24",
            "-f",
            "rawvideo",
            "pipe:1",
        ])
        .output()
        .ok()?;
    (result.status.success() && result.stdout.len() == frames * W * H * 3).then_some(result.stdout)
}
pub fn show(term: &mut ratatui::DefaultTerminal, full: bool) -> io::Result<()> {
    let (name, mut frames, mut fps) = if full {
        ("terminal", 444usize, 12u32)
    } else {
        ("dive", 60, 15)
    };
    let path = format!("out/{name}.mp4");
    let pixels = if !full && env::var("INTRO").as_deref() == Ok("local") {
        None
    } else {
        load(name, &path, frames)
    };
    if pixels.is_none() {
        if full {
            return Err(io::Error::other(
                "Full intro needs the verified clip and ffmpeg",
            ));
        }
        frames = 60;
        fps = 15;
    }
    let dive = Dive(pixels);
    let _audio = Audio(
        if dive.0.is_some() && env::var("SOUND").as_deref() != Ok("0") {
            Command::new("ffplay")
                .args([
                    "-nodisp",
                    "-autoexit",
                    "-loglevel",
                    "quiet",
                    "-volume",
                    "65",
                    &path,
                ])
                .stdin(Stdio::null())
                .stdout(Stdio::null())
                .stderr(Stdio::null())
                .spawn()
                .ok()
        } else {
            None
        },
    );
    let start = Instant::now();
    loop {
        let t = (start.elapsed().as_secs_f64() * fps as f64) as usize;
        if t >= frames {
            break;
        }
        term.draw(|f| dive.draw(f, t))?;
        let deadline = Duration::from_secs_f64((t + 1) as f64 / fps as f64);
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
    let result = show(&mut terminal, true);
    ratatui::restore();
    result
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn monochrome_preserves_contrast() {
        let dark = Color::Rgb(4, 14, 23);
        let light = Color::Rgb(230, 245, 250);
        assert_eq!(shade(dark, dark), ' ');
        assert_eq!(shade(light, dark), '▀');
        assert_eq!(shade(dark, light), '▄');
        assert_eq!(shade(light, light), '█');
    }
    #[test]
    fn fallback_moves_inside_terminal() {
        let mut t = Terminal::new(ratatui::backend::TestBackend::new(80, 24)).unwrap();
        let d = Dive(None);
        t.draw(|f| d.draw(f, 15)).unwrap();
        let first = t.backend().buffer().clone();
        t.draw(|f| d.draw(f, 40)).unwrap();
        assert_ne!(&first, t.backend().buffer());
    }
}
