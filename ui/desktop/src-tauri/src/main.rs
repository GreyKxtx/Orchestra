#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::io::Write;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use orchestra_desktop::{boot, browser, panel_data, sidecar};
use sidecar::Sidecar;
use tauri::{AppHandle, Manager, RunEvent, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};

/// The running core, if any. Taken (and stopped) on exit.
struct CoreSlot(Mutex<Option<Sidecar>>);

const ANNOUNCE_TIMEOUT: Duration = Duration::from_secs(15);
const STOP_GRACE: Duration = Duration::from_secs(3);
/// How often the app looks whether its core is still there.
const WATCH_INTERVAL: Duration = Duration::from_millis(500);
// Window creation is normally near-instant; 10s is generous headroom for a
// slow machine while still bounding the wait so a main thread that never
// runs the dispatched closure cannot hang the boot thread forever.
const WINDOW_DISPATCH_TIMEOUT: Duration = Duration::from_secs(10);

fn main() {
    if sidecar::maybe_run_fake_sidecar() {
        return;
    }
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_notification::init())
        .manage(CoreSlot(Mutex::new(None)))
        .manage(browser::PickerState::default())
        .manage(panel_data::PanelSettings::default())
        .invoke_handler(tauri::generate_handler![
            browser::browser_open,
            browser::browser_bounds,
            browser::browser_hide,
            browser::browser_close,
            browser::browser_navigate,
            browser::browser_pick,
            browser::browser_eval,
            browser::browser_zoom,
            browser::browser_cdp,
            browser::browser_external,
            browser::browser_installed,
            browser::browser_devtools,
            browser::browser_configure,
            browser::browser_clear,
        ])
        .setup(|app| {
            // Everything that may block — the folder picker, waiting for the
            // announce — runs off the main thread: the dialog plugin's blocking
            // calls dispatch to the main thread and would deadlock it.
            let handle = app.handle().clone();
            std::thread::spawn(move || boot(handle));
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while building Orchestra desktop")
        .run(|app, event| {
            if let RunEvent::Exit = event {
                // Recover a poisoned mutex rather than skip the stop: nothing
                // else that locks this ever panics, but if it somehow did,
                // the core still deserves to be told to shut down.
                let core = app
                    .state::<CoreSlot>()
                    .0
                    .lock()
                    .unwrap_or_else(|e| e.into_inner())
                    .take();
                if let Some(core) = core {
                    core.stop(STOP_GRACE);
                }
            }
        });
}

fn orchestra_home() -> Option<PathBuf> {
    // Same location as the Go side: %USERPROFILE% / $HOME + .orchestra.
    std::env::var_os("USERPROFILE")
        .or_else(|| std::env::var_os("HOME"))
        .map(|h| PathBuf::from(h).join(".orchestra"))
}

fn boot(app: AppHandle) {
    let arg = std::env::args().nth(1);
    let home = orchestra_home();

    // A path on the command line opens that project. With no argument the app
    // opens on the page's start screen instead of guessing: the remembered
    // list, "Open folder…" and "Clone from GitHub…" are all there, and the
    // user says which. The shell therefore reads neither desktop.json nor
    // projects.json on the way in — the core serves that list to the page
    // itself. `home` is still needed on the way out, to remember the project
    // that was opened.
    let is_dir = |p: &Path| p.is_dir();
    let workspace = boot::resolve_project(
        boot::Sources {
            arg: arg.as_deref(),
            desktop_json: None,
            projects_json: None,
        },
        &is_dir,
        &mut || None,
    )
    .map(|w| {
        let w = std::fs::canonicalize(&w).unwrap_or(w);
        boot::simplify_canonical_path(w)
    });

    let (url, version_note) = match launch_core(&app, workspace.as_deref()) {
        Ok(ok) => ok,
        Err(e) => {
            fatal(&app, &e);
            return;
        }
    };

    if let (Some(h), Some(w)) = (&home, &workspace) {
        let _ = std::fs::create_dir_all(h);
        let _ = write_atomic(
            &h.join("desktop.json"),
            boot::remember_project_json(w).as_bytes(),
        );
    }

    // `build()` and dispatch failures both must end in `fatal()` — a native
    // dialog — same as every other startup failure. `fatal()` blocks on the
    // dialog and must only be called from this (boot) thread, but the
    // closure below runs ON the main thread, so it cannot call `fatal()`
    // itself (that would deadlock the dialog against the very thread that
    // needs to pump it). Instead it sends the outcome back over a channel
    // and this thread calls `fatal()` after receiving it.
    let (tx, rx) = std::sync::mpsc::channel::<Option<String>>();
    let handle = app.clone();
    // capabilities/core-page.json grants the page a notification and a folder
    // picker on `http://127.0.0.1:*` — the port is chosen at runtime, so the
    // grant cannot name it. This pins the window to the origin the core just
    // announced, so the grant only ever reaches that page: no other loopback
    // port, and nothing outside the machine, can be navigated to and inherit
    // it. Links in chat carry target="_blank" and do not navigate this window.
    // Shared, because a core started again has a port of its own.
    let address = Arc::new(Mutex::new(url.clone()));
    let allowed = Arc::clone(&address);
    let dispatched = app.run_on_main_thread(move || {
        // Reassigned only under cfg(windows) below; elsewhere the `mut` is
        // unused and `clippy -D warnings` refuses it.
        #[cfg_attr(not(windows), allow(unused_mut))]
        let mut builder = WebviewWindowBuilder::new(&handle, "main", WebviewUrl::External(url))
            .title("Orchestra")
            .inner_size(1200.0, 800.0)
            .on_navigation(move |to| {
                let allowed = allowed.lock().unwrap_or_else(|e| e.into_inner());
                to.origin() == allowed.origin()
            });
        // ORCH_DEBUG_PORT=<port> opens WebView2's remote debugging on loopback,
        // so a script can drive the shell the way a person would (click the
        // Browser tab, type an address) and look at the result — the one way
        // to check the panel's layout without a hand on the mouse. The same
        // arguments reach the browser panel (browser::browser_args), which
        // WebView2 insists on. Windows only: that is where the flag exists.
        if let Some(args) = browser::browser_args() {
            #[cfg(windows)]
            {
                builder = builder.additional_browser_args(&args);
            }
            #[cfg(not(windows))]
            {
                let _ = args;
            }
        }
        let built = builder.build();
        if let Ok(window) = &built {
            // The window is the only thing a user can close. Tauri does
            // not exit on its own once it closes — the dialog plugin
            // keeps its own (untitled) windows alive — so drive the exit
            // explicitly here. This still funnels through
            // `AppHandle::exit` -> `RunEvent::Exit` -> `Sidecar::stop`,
            // the one place that stops the core; nothing stops it from
            // here directly.
            let handle = handle.clone();
            window.on_window_event(move |event| {
                if let WindowEvent::CloseRequested { .. } = event {
                    handle.exit(0);
                }
            });
        }
        let _ = tx.send(built.err().map(|e| e.to_string()));
    });
    if let Err(e) = dispatched {
        // Dispatch to the main thread itself failed: no window is coming and
        // the closure above will never run — without a dialog here the
        // process would sit headless with a live core and no explanation.
        fatal(
            &app,
            &sidecar::StartError {
                message: format!(
                    "Orchestra could not reach its own main thread to open a window: {e}"
                ),
                stderr_tail: String::new(),
            },
        );
        return;
    }
    match rx.recv_timeout(WINDOW_DISPATCH_TIMEOUT) {
        Ok(None) => {
            if let Some(note) = version_note {
                app.dialog()
                    .message(note)
                    .kind(MessageDialogKind::Warning)
                    .title("Orchestra")
                    .show(|_| {});
            }
            // This thread has nothing else to do from here on.
            keep_core(&app, workspace.as_deref(), &address);
        }
        Ok(Some(msg)) => {
            // In a release build there is no console (windows_subsystem =
            // "windows"), so this is the only place the user learns why the
            // app just vanished. The most likely real cause by far is a
            // missing/broken WebView2 runtime, so name it.
            fatal(
                &app,
                &sidecar::StartError {
                    message: format!(
                        "Orchestra could not open its window: {msg}\n\nThis usually means the Microsoft Edge WebView2 Runtime is missing or broken. Install it from https://developer.microsoft.com/microsoft-edge/webview2/ and try again."
                    ),
                    stderr_tail: String::new(),
                },
            );
        }
        Err(_) => {
            // The closure was dispatched but never ran (or never sent) within
            // the timeout: bounded wait, not recv() forever, so the user
            // still gets told something rather than the app hanging.
            fatal(
                &app,
                &sidecar::StartError {
                    message: format!(
                        "Orchestra's main thread did not respond within {}s while opening a window.",
                        WINDOW_DISPATCH_TIMEOUT.as_secs()
                    ),
                    stderr_tail: String::new(),
                },
            );
        }
    }
}

/// Start the core and put it where `RunEvent::Exit` finds it. Returns the
/// page's address, and a word about the core's version if there is one to say.
fn launch_core(
    app: &AppHandle,
    workspace: Option<&Path>,
) -> Result<(tauri::Url, Option<String>), sidecar::StartError> {
    let exe_dir = std::env::current_exe()
        .ok()
        .and_then(|p| p.parent().map(Path::to_path_buf));
    let (core, announce) = sidecar::start(exe_dir.as_deref(), workspace, ANNOUNCE_TIMEOUT)?;
    // Recover a poisoned mutex rather than drop `core` unstopped: nothing
    // else that locks this ever panics, but if it somehow did, the sidecar
    // must still land in the slot so `RunEvent::Exit` can stop it.
    *app.state::<CoreSlot>()
        .0
        .lock()
        .unwrap_or_else(|e| e.into_inner()) = Some(core);
    let url = format!(
        "{}/?token={}",
        announce.url.trim_end_matches('/'),
        announce.token
    );
    let url = url.parse::<tauri::Url>().map_err(|_| sidecar::StartError {
        message: format!("bad url from the core: {}", announce.url),
        stderr_tail: String::new(),
    })?;
    Ok((url, boot::version_note(announce.protocol_version)))
}

/// Watch the core for as long as the app runs. One that dies leaves a window
/// that answers nothing; say so, and start another if the user wants one.
/// Never by itself: a core that dies on every start would do it for ever.
fn keep_core(app: &AppHandle, workspace: Option<&Path>, address: &Mutex<tauri::Url>) {
    while let Some(exit) = sidecar::watch(&app.state::<CoreSlot>().0, WATCH_INTERVAL) {
        let mut text = format!(
            "The Orchestra core stopped unexpectedly ({}). An answer it was working on did not finish; what was saved of your chats is still there.",
            exit.status
        );
        if !exit.stderr_tail.is_empty() {
            text.push_str("\n\n");
            text.push_str(&exit.stderr_tail);
        }
        eprintln!("[orchestra-desktop] {text}");
        let restart = app
            .dialog()
            .message(text)
            .kind(MessageDialogKind::Error)
            .title("Orchestra stopped")
            .buttons(MessageDialogButtons::OkCancelCustom(
                "Start again".to_string(),
                "Quit".to_string(),
            ))
            .blocking_show();
        if !restart {
            app.exit(1);
            return;
        }
        let url = match launch_core(app, workspace) {
            Ok((url, _)) => url,
            Err(e) => {
                fatal(app, &e);
                return;
            }
        };
        *address.lock().unwrap_or_else(|e| e.into_inner()) = url.clone();
        // The panel is a view over the page, and the page that placed it goes.
        browser::browser_close(app.clone());
        // Not get_webview_window: it knows no window with a panel in it.
        let gone = match app.get_webview("main") {
            Some(page) => page.navigate(url).err().map(|e| e.to_string()),
            None => Some("its window is gone".to_string()),
        };
        if let Some(why) = gone {
            fatal(
                app,
                &sidecar::StartError {
                    message: format!(
                        "The core is running again, but its page could not be opened: {why}"
                    ),
                    stderr_tail: String::new(),
                },
            );
            return;
        }
    }
}

/// Show what went wrong (with the core's last stderr lines) and exit 1.
fn fatal(app: &AppHandle, e: &sidecar::StartError) {
    let mut text = e.message.clone();
    if !e.stderr_tail.is_empty() {
        text.push_str("\n\n");
        text.push_str(&e.stderr_tail);
    }
    eprintln!("[orchestra-desktop] {text}");
    app.dialog()
        .message(text)
        .kind(MessageDialogKind::Error)
        .title("Orchestra could not start")
        .blocking_show();
    app.exit(1);
}

/// Temp file → fsync → rename, so a crash never leaves a half-written or
/// not-yet-durable memory file (the atomic-write invariant in CLAUDE.md).
fn write_atomic(path: &Path, data: &[u8]) -> std::io::Result<()> {
    let tmp = path.with_extension("json.tmp");
    {
        let mut f = std::fs::File::create(&tmp)?;
        f.write_all(data)?;
        f.sync_all()?;
    }
    std::fs::rename(&tmp, path)
}
