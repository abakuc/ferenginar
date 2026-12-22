use std::{env, process::Command};
fn main() {
    println!("cargo:rerun-if-changed=layout.zig");
    println!("cargo:rerun-if-changed=build-layout.sh");
    let out = env::var("OUT_DIR").unwrap();
    assert_eq!(
        env::var("HOST"),
        env::var("TARGET"),
        "native explorer builds only"
    );
    assert!(
        Command::new("bash")
            .arg("build-layout.sh")
            .arg(&out)
            .status()
            .expect("run Gooey layout build")
            .success(),
        "Gooey layout build failed"
    );
    println!("cargo:rustc-link-search=native={out}");
    println!("cargo:rustc-link-lib=static=market_layout");
}
