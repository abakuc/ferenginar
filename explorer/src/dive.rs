//! Ferenginar supplies build identity and owns the optional media cache.
use abakuc_origin::Project;
use std::{
    env,
    io::{self, IsTerminal},
    path::Path,
    process::Command,
};

fn project() -> Project<'static> {
    Project {
        name: "Ferenginar",
        version: option_env!("FERENGINAR_VERSION").unwrap_or(env!("CARGO_PKG_VERSION")),
        revision: option_env!("FERENGINAR_REVISION").unwrap_or("unknown"),
        description: "Market Explorer  |  MIT License",
        website: "https://abakuc.com",
        repository: "https://github.com/abakuc/ferenginar",
    }
}

fn score() -> Option<&'static Path> {
    if env::var("SOUND").as_deref() != Ok("1")
        || env::var("REDUCE_MOTION").as_deref() == Ok("1")
        || !io::stdin().is_terminal()
        || !io::stdout().is_terminal()
    {
        return None;
    }
    Command::new("bash")
        .args(["explorer/media.sh", "terminal"])
        .status()
        .ok()?
        .success()
        .then_some(Path::new("out/terminal.mp4"))
}

pub fn show(term: &mut ratatui::DefaultTerminal) -> io::Result<()> {
    project().show(term, score())
}

pub fn standalone() -> io::Result<()> {
    project().standalone(score())
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn version_uses_the_host_build() {
        let lines = project().lines();
        assert_eq!(
            lines[2],
            format!(
                "Ferenginar v{}  /  {}",
                project().version,
                project().revision
            )
        );
        assert_eq!(lines[5], "https://github.com/abakuc/ferenginar");
        if !io::stdin().is_terminal() {
            assert_eq!(score(), None);
        }
    }
}
