use std::path::Path;

/// The protocol versions of the tree the shell is built from, for boot.rs to
/// compare a core's with. Read from the contract itself: a number written
/// here would be right until the next version.
fn write_protocol_versions() {
    let source = Path::new("../../../protocol/version.go");
    println!("cargo:rerun-if-changed={}", source.display());
    let text = std::fs::read_to_string(source).expect("read protocol/version.go");
    let version = |name: &str| -> i64 {
        text.lines()
            .find_map(|line| line.trim().strip_prefix(name)?.strip_prefix(" = "))
            .and_then(|value| value.trim().parse().ok())
            .unwrap_or_else(|| panic!("protocol/version.go has no {name}"))
    };
    let out = std::env::var_os("OUT_DIR").expect("OUT_DIR is set for build scripts");
    std::fs::write(
        Path::new(&out).join("protocol.rs"),
        format!(
            "pub const PROTOCOL_VERSION: i64 = {};\npub const MIN_PROTOCOL_VERSION: i64 = {};\n",
            version("ProtocolVersion"),
            version("MinProtocolVersion"),
        ),
    )
    .expect("write protocol.rs");
}

fn main() {
    write_protocol_versions();
    // Commands the chat page calls. The page is served from loopback, so it
    // is a remote origin to Tauri and every command it may reach has to be
    // named here and granted in capabilities/core-page.json; without the
    // manifest the ACL rejects them all.
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(
        tauri_build::AppManifest::new().commands(&[
            "browser_open",
            "browser_bounds",
            "browser_hide",
            "browser_close",
            "browser_navigate",
            "browser_pick",
            "browser_eval",
            "browser_zoom",
            "browser_cdp",
            "browser_external",
            "browser_installed",
            "browser_devtools",
            "browser_configure",
            "browser_clear",
        ]),
    ))
    .expect("failed to run tauri-build");
}
