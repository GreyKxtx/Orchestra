//! Process behaviour of the sidecar module, driven against the real
//! orchestra-desktop binary running as a fake core (see
//! sidecar::maybe_run_fake_sidecar). Tests that touch the process environment
//! serialise on FAKE_LOCK.

use orchestra_desktop::sidecar::{spawn_and_announce, start, watch};
use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard};
use std::time::{Duration, Instant};

static FAKE_LOCK: Mutex<()> = Mutex::new(());

/// Serialises the tests that touch the process environment. A test that
/// panics while holding the lock poisons it; the next test takes it anyway,
/// so one failure stays one failure instead of failing the whole file with
/// `PoisonError`.
fn serial() -> MutexGuard<'static, ()> {
    FAKE_LOCK.lock().unwrap_or_else(|e| e.into_inner())
}

/// How long a fake sidecar gets to start and speak. It is a freshly spawned
/// copy of this binary; on a loaded CI runner that alone took longer than
/// the 800 ms the timeout test used to allow, and the test failed with an
/// empty stderr tail although the sidecar had not misbehaved.
const FAKE_STARTUP: Duration = Duration::from_secs(5);

fn fake(mode: &str) -> (PathBuf, Vec<String>) {
    std::env::set_var("FAKE_SIDECAR", mode);
    (
        PathBuf::from(env!("CARGO_BIN_EXE_orchestra-desktop")),
        vec!["--fake-sidecar".into()],
    )
}

#[test]
fn announce_is_read_and_stop_closes_cleanly() {
    let _g = serial();
    let (exe, args) = fake("announce-then-wait-eof");
    let (sc, a) = spawn_and_announce(&exe, &args, Duration::from_secs(10))
        .map_err(|e| e.message)
        .unwrap();
    assert_eq!(a.url, "http://127.0.0.1:1");
    assert_eq!(a.token, "t");
    let started = Instant::now();
    sc.stop(Duration::from_secs(5));
    assert!(
        started.elapsed() < Duration::from_secs(4),
        "stop waited for the kill instead of the EOF exit"
    );
}

#[test]
fn a_child_that_never_announces_is_a_timeout_with_its_stderr() {
    let _g = serial();
    let (exe, args) = fake("stderr-then-hang");
    let err = spawn_and_announce(&exe, &args, FAKE_STARTUP)
        .err()
        .expect("must time out");
    assert!(err.message.contains("announce"), "message: {}", err.message);
    assert!(
        err.stderr_tail.contains("boom"),
        "stderr tail was not captured: {:?}",
        err.stderr_tail
    );
}

#[test]
fn a_child_that_prints_garbage_is_an_error() {
    let _g = serial();
    let (exe, args) = fake("garbage");
    let err = spawn_and_announce(&exe, &args, Duration::from_secs(10))
        .err()
        .expect("must fail");
    assert!(err.message.contains("discovery object"), "{}", err.message);
}

#[test]
fn a_missing_binary_is_skipped_and_the_next_candidate_used() {
    // start() with an exe_dir that has no orchestra falls through to PATH.
    // The developer machine may well have a real orchestra on PATH, so the
    // test empties PATH for its duration (under the lock) — both candidates
    // must then fail, and the error must say what was looked for.
    let _g = serial();
    let saved = std::env::var_os("PATH");
    std::env::set_var("PATH", "");
    let empty = std::env::temp_dir().join("orchestra-desktop-empty-dir");
    let _ = std::fs::create_dir_all(&empty);
    let result = start(
        Some(&empty),
        Some(Path::new(".")),
        Duration::from_millis(500),
    );
    if let Some(p) = saved {
        std::env::set_var("PATH", p);
    }
    let err = result.err().expect("no orchestra anywhere here");
    assert!(err.message.contains("orchestra"), "{}", err.message);
}

#[test]
fn a_missing_binary_falls_back_to_a_working_one_on_path() {
    // The other half of the fallback story: candidate 0 (next to the app) is
    // missing, candidate 1 (bare name, resolved via PATH) exists and
    // announces. This is the path every developer run actually takes; only
    // the "both fail" half was covered before.
    let _g = serial();
    std::env::set_var("FAKE_SIDECAR", "announce-then-wait-eof");

    let exe_dir = std::env::temp_dir().join("orchestra-desktop-fallback-empty");
    let _ = std::fs::create_dir_all(&exe_dir);

    let path_dir = std::env::temp_dir().join("orchestra-desktop-fallback-path");
    let _ = std::fs::create_dir_all(&path_dir);
    let name = if cfg!(windows) {
        "orchestra.exe"
    } else {
        "orchestra"
    };
    let fake_path = path_dir.join(name);
    std::fs::copy(env!("CARGO_BIN_EXE_orchestra-desktop"), &fake_path)
        .expect("copy the test binary to act as the fake orchestra on PATH");

    let saved_path = std::env::var_os("PATH");
    std::env::set_var("PATH", &path_dir);

    let result = start(Some(&exe_dir), Some(Path::new(".")), Duration::from_secs(5));

    if let Some(p) = saved_path {
        std::env::set_var("PATH", p);
    } else {
        std::env::remove_var("PATH");
    }
    std::env::remove_var("FAKE_SIDECAR");

    let (sc, a) = result
        .map_err(|e| e.message)
        .expect("candidate 1 on PATH should have spawned and announced");
    assert_eq!(a.url, "http://127.0.0.1:1");
    assert_eq!(a.token, "t");
    sc.stop(Duration::from_secs(5));
}

/// The app has no console of its own, so without a word about it Windows opens
/// one for the core: an empty black window beside the app.
#[cfg(windows)]
#[test]
fn the_core_gets_no_console_window() {
    let _g = serial();
    let (exe, args) = fake("report-console");
    let (sc, a) = spawn_and_announce(&exe, &args, Duration::from_secs(10))
        .map_err(|e| e.message)
        .unwrap();
    sc.stop(Duration::from_secs(5));
    assert_eq!(a.token, "hidden", "the core was started with a window");
}

#[test]
fn a_core_that_dies_is_noticed_with_its_last_words() {
    let _g = serial();
    let (exe, args) = fake("announce-then-die");
    let (sc, _) = spawn_and_announce(&exe, &args, Duration::from_secs(10))
        .map_err(|e| e.message)
        .unwrap();
    let slot = Mutex::new(Some(sc));
    let exit = watch(&slot, Duration::from_millis(20)).expect("the death was not noticed");
    assert!(exit.status.contains('3'), "status: {}", exit.status);
    assert!(
        exit.stderr_tail.contains("panic: out of luck"),
        "last words: {:?}",
        exit.stderr_tail
    );
    assert!(
        slot.lock().unwrap().is_none(),
        "a dead core must not be left for the exit to stop"
    );
}

#[test]
fn a_core_the_app_stops_is_not_reported_as_dead() {
    let _g = serial();
    let (exe, args) = fake("announce-then-wait-eof");
    let (sc, _) = spawn_and_announce(&exe, &args, Duration::from_secs(10))
        .map_err(|e| e.message)
        .unwrap();
    let slot = Mutex::new(Some(sc));
    std::thread::scope(|s| {
        let watching = s.spawn(|| watch(&slot, Duration::from_millis(20)));
        std::thread::sleep(Duration::from_millis(100));
        assert!(!watching.is_finished(), "a live core was reported");
        // What RunEvent::Exit does.
        let core = slot.lock().unwrap().take().expect("the core is there");
        core.stop(Duration::from_secs(5));
        assert!(watching.join().unwrap().is_none());
    });
}
