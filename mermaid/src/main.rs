// SPDX-License-Identifier: MIT
//! Standalone Mermaid text in, Unicode text out. No market data format or file access.
use graphs_tui::{render_mermaid_to_tui, RenderOptions};
use std::io::{self, Read};

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut source = String::new();
    io::stdin().take(4097).read_to_string(&mut source)?;
    if source.len() > 4096 {
        return Err("diagram too large".into());
    }
    let result = render_mermaid_to_tui(&source, RenderOptions::default())?;
    println!("{}", result.output);
    Ok(())
}
