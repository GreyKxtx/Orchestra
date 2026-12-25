//! What the settings page says of the browser panel, done in its engine: where
//! files go, the privacy signal sites are given, and the clearing of what the
//! panel's profile has kept. browser.rs draws the panel.
//!
//! WebView2 only. On the other platforms the page is told so
//! (`Can`) and leaves the rows out.

use std::path::{Component, Path, PathBuf};
use std::sync::Mutex;

use serde::Serialize;

#[cfg(windows)]
pub use engine::{attach, clear, save_files, signal_privacy};

/// The settings of the page the panel obeys. They live in the page's own
/// store and are told to the shell at every start.
#[derive(Default)]
pub struct PanelSettings(Mutex<Settings>);

#[derive(Default, Clone)]
struct Settings {
    /// None: the system's folder, as the engine picks it.
    folder: Option<PathBuf>,
    /// Ask where to save every file.
    ask: bool,
    /// Tell sites not to sell or share what they learn (Global Privacy Control).
    gpc: bool,
    /// Files being written: their names are taken before they exist.
    #[cfg_attr(not(windows), allow(dead_code))]
    writing: Vec<PathBuf>,
}

/// What this platform's engine can do for the settings page, and what is
/// wrong with the folder it was given ("" when nothing is).
#[derive(Serialize)]
pub struct Can {
    downloads: bool,
    clear: bool,
    gpc: bool,
    folder_error: String,
}

impl PanelSettings {
    /// A folder that cannot be used is not kept: files go to the system's one,
    /// and the answer says so.
    pub fn set(&self, folder: &str, ask: bool, gpc: bool) -> Can {
        let (folder, folder_error) = match checked_folder(folder) {
            Ok(folder) => (folder, String::new()),
            Err(e) => (None, e),
        };
        self.with(|s| {
            s.folder = folder;
            s.ask = ask;
            s.gpc = gpc;
        });
        Can {
            downloads: cfg!(windows),
            clear: cfg!(windows),
            gpc: cfg!(windows),
            folder_error,
        }
    }

    pub fn gpc(&self) -> bool {
        self.with(|s| s.gpc)
    }

    fn with<T>(&self, f: impl FnOnce(&mut Settings) -> T) -> T {
        f(&mut self.0.lock().unwrap_or_else(|e| e.into_inner()))
    }
}

/// `""` is the system's folder; anything else has to be a whole path to a
/// folder that is there.
fn checked_folder(raw: &str) -> Result<Option<PathBuf>, String> {
    if raw.is_empty() {
        return Ok(None);
    }
    let path = PathBuf::from(raw);
    if !path.is_absolute() || path.components().any(|c| c == Component::ParentDir) {
        return Err(format!("{raw}: not a whole path"));
    }
    if !path.is_dir() {
        return Err(format!("{raw}: there is no such folder"));
    }
    Ok(Some(path))
}

/// Longer names are refused by the file system once the folder is added.
const MAX_NAME: usize = 150;

/// The name a file is saved under. It comes from the site, so what is left of
/// it is one plain component: no path, no drive or stream (`:`), no device
/// name, nothing that shows the extension in another place than it is.
#[cfg_attr(not(windows), allow(dead_code))]
fn safe_name(raw: &str) -> String {
    let last = raw.rsplit(['/', '\\']).next().unwrap_or_default();
    let clean: String = last
        .chars()
        .filter(|c| {
            !c.is_control()
                && !matches!(c, '\u{200e}' | '\u{200f}' | '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}')
        })
        .map(|c| if "<>:\"|?*".contains(c) { '_' } else { c })
        .collect();
    // Windows drops trailing dots and spaces by itself: "nul. " is a device.
    let clean = clean.trim_start().trim_end_matches(['.', ' ']);
    if clean.is_empty() {
        return "download".into();
    }
    let stem = clean.split('.').next().unwrap_or_default().trim_end();
    let mut name = if is_device(stem) {
        format!("_{clean}")
    } else {
        clean.to_string()
    };
    if name.chars().count() > MAX_NAME {
        let (stem, ext) = split_ext(&name);
        // An extension that long is not one.
        let ext = if ext.chars().count() > 16 { "" } else { ext };
        let keep = MAX_NAME - ext.chars().count();
        let short: String = stem.chars().take(keep).collect();
        name = format!("{}{ext}", short.trim_end_matches(['.', ' ']));
    }
    name
}

#[cfg_attr(not(windows), allow(dead_code))]
fn is_device(stem: &str) -> bool {
    let up = stem.to_uppercase();
    if matches!(
        up.as_str(),
        "CON" | "PRN" | "AUX" | "NUL" | "CONIN$" | "CONOUT$"
    ) {
        return true;
    }
    let rest = up.strip_prefix("COM").or_else(|| up.strip_prefix("LPT"));
    rest.is_some_and(|n| {
        let mut c = n.chars();
        matches!(c.next(), Some('0'..='9' | '¹' | '²' | '³')) && c.next().is_none()
    })
}

/// `("report", ".pdf")`; a name that only starts with a dot has no extension.
#[cfg_attr(not(windows), allow(dead_code))]
fn split_ext(name: &str) -> (&str, &str) {
    match name.rfind('.') {
        Some(at) if at > 0 => name.split_at(at),
        _ => (name, ""),
    }
}

/// Where a file named so by a site goes in `folder`, over nothing that is
/// there or on its way there.
#[cfg_attr(not(windows), allow(dead_code))]
fn target_in(folder: &Path, raw: &str, writing: &[PathBuf]) -> PathBuf {
    let name = safe_name(raw);
    let (stem, ext) = split_ext(&name);
    // symlink_metadata: a link to nowhere is there too, and would be followed.
    // A name on its way has no file yet, and the file system sees one name in
    // "A.pdf" and "a.pdf".
    let same = |a: &Path, b: &Path| {
        a.to_string_lossy().to_lowercase() == b.to_string_lossy().to_lowercase()
    };
    let taken =
        |p: &PathBuf| std::fs::symlink_metadata(p).is_ok() || writing.iter().any(|w| same(w, p));
    let mut path = folder.join(&name);
    let mut n = 1;
    while taken(&path) {
        path = folder.join(format!("{stem} ({n}){ext}"));
        n += 1;
    }
    path
}

/// What can be cleared, by the names the page uses. A profile also holds
/// passwords, autofill and permissions: they are not in this list, so nothing
/// here can take them.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Kind {
    History,
    Site,
    Cache,
    Downloads,
}

/// A name that is not known fails the whole call: half of what was asked,
/// said to be done, would be worse.
pub fn kinds_of(names: &[String]) -> Result<Vec<Kind>, String> {
    if names.is_empty() {
        return Err("nothing was chosen to clear".into());
    }
    names
        .iter()
        .map(|name| match name.as_str() {
            "history" => Ok(Kind::History),
            "site" => Ok(Kind::Site),
            "cache" => Ok(Kind::Cache),
            "downloads" => Ok(Kind::Downloads),
            other => Err(format!("{other}: not something that can be cleared")),
        })
        .collect()
}

/// Whether the profile an engine names lies in the panel's own folder. Asked
/// before anything is cleared: the application's page has a profile too, and
/// a mistake there takes the user's settings.
#[cfg_attr(not(windows), allow(dead_code))]
fn is_panel_profile(profile: &Path, panel: &Path) -> bool {
    let real = |p: &Path| std::fs::canonicalize(p);
    match (real(profile), real(panel)) {
        (Ok(profile), Ok(panel)) => profile != panel && profile.starts_with(panel),
        _ => false,
    }
}

#[cfg(windows)]
mod engine {
    use std::cell::RefCell;
    use std::collections::HashMap;
    use std::path::{Path, PathBuf};
    use std::sync::mpsc::Sender;
    use std::time::{SystemTime, UNIX_EPOCH};

    use tauri::webview::PlatformWebview;
    use tauri::{AppHandle, Manager};
    use tauri_plugin_dialog::DialogExt;
    use webview2_com::Microsoft::Web::WebView2::Win32::*;
    use webview2_com::{
        take_pwstr, AddScriptToExecuteOnDocumentCreatedCompletedHandler,
        ClearBrowsingDataCompletedHandler, DownloadStartingEventHandler, StateChangedEventHandler,
        WebResourceRequestedEventHandler,
    };
    use windows::core::{w, Interface, HSTRING, PWSTR};

    use super::{is_panel_profile, safe_name, target_in, Kind, PanelSettings};

    /// The property a page reads, in every frame. Workers have none: no script
    /// of ours runs in them. Their requests carry the header all the same.
    const GPC_JS: windows::core::PCWSTR = w!("Object.defineProperty(Navigator.prototype, 'globalPrivacyControl', { get: () => true, configurable: true, enumerable: true })");

    /// The privacy signal of the panel that is open.
    #[derive(Default)]
    struct Signal {
        on: bool,
        /// How the engine calls the script, once it has said so.
        script: Option<HSTRING>,
        /// Told apart, so an answer about a panel that is gone is dropped.
        turn: u64,
    }

    thread_local! {
        static SIGNAL: RefCell<Signal> = RefCell::default();
    }

    /// A panel has been built: its requests go past the signal's handler, and
    /// it has no signal yet.
    fn watch_requests(core: &ICoreWebView2) -> windows::core::Result<()> {
        SIGNAL.with_borrow_mut(|s| {
            *s = Signal {
                turn: s.turn + 1,
                ..Signal::default()
            }
        });
        let handler = WebResourceRequestedEventHandler::create(Box::new(|_, args| {
            if let (Some(args), true) = (args, SIGNAL.with_borrow(|s| s.on)) {
                unsafe {
                    args.Request()?
                        .Headers()?
                        .SetHeader(w!("Sec-GPC"), w!("1"))?
                };
            }
            Ok(())
        }));
        unsafe { core.add_WebResourceRequested(&handler, &mut Default::default()) }
    }

    /// Turns the Global Privacy Control signal on or off: the header on what
    /// the panel asks for, the property for pages opened from now on. The
    /// engine shows every request to this process while it is on, so off takes
    /// the filter away and does not only stop adding the header.
    pub fn signal_privacy(platform: &PlatformWebview, on: bool) -> Result<(), String> {
        let (was, script, turn) = SIGNAL.with_borrow_mut(|s| {
            let was = std::mem::replace(&mut s.on, on);
            if was != on {
                s.turn += 1;
            }
            (was, if was && !on { s.script.take() } else { None }, s.turn)
        });
        if was == on {
            return Ok(());
        }
        let switch = || unsafe {
            let core = platform.controller().CoreWebView2()?;
            // The older filter leaves out frames of other sites and workers.
            let filters = core.cast::<ICoreWebView2_22>()?;
            let (all, context, sources) = (
                w!("*"),
                COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL,
                COREWEBVIEW2_WEB_RESOURCE_REQUEST_SOURCE_KINDS_ALL,
            );
            if !on {
                if let Some(id) = script {
                    core.RemoveScriptToExecuteOnDocumentCreated(&id)?;
                }
                return filters
                    .RemoveWebResourceRequestedFilterWithRequestSourceKinds(all, context, sources);
            }
            filters.AddWebResourceRequestedFilterWithRequestSourceKinds(all, context, sources)?;
            let added = core.clone();
            core.AddScriptToExecuteOnDocumentCreated(
                GPC_JS,
                &AddScriptToExecuteOnDocumentCreatedCompletedHandler::create(Box::new(
                    move |status, id| {
                        status?;
                        let id = HSTRING::from(id);
                        let kept = SIGNAL.with_borrow_mut(|s| {
                            let ours = s.turn == turn;
                            if ours {
                                s.script = Some(id.clone());
                            }
                            ours
                        });
                        // Turned off before the engine had named it.
                        if !kept {
                            let _ = added.RemoveScriptToExecuteOnDocumentCreated(&id);
                        }
                        Ok(())
                    },
                )),
            )
        };
        switch().map_err(|e| {
            SIGNAL.with_borrow_mut(|s| s.on = was);
            no_signal(on, &e.to_string())
        })
    }

    /// Puts a new panel under the settings.
    pub fn attach(platform: &PlatformWebview, app: AppHandle) -> Result<(), String> {
        let gpc = app.state::<PanelSettings>().gpc();
        save_files(platform, app)?;
        unsafe { platform.controller().CoreWebView2() }
            .and_then(|core| watch_requests(&core))
            .map_err(|e| e.to_string())?;
        signal_privacy(platform, gpc)
    }

    /// What this webview saves goes where the settings say. The engine's own
    /// list of downloads stays: it shows the progress and opens a file only
    /// when the person says so.
    pub fn save_files(platform: &PlatformWebview, app: AppHandle) -> Result<(), String> {
        let handler = DownloadStartingEventHandler::create(Box::new(move |_, args| {
            if let Some(args) = args {
                starting(&app, &args)?;
            }
            Ok(())
        }));
        let settle = || unsafe {
            let core = platform.controller().CoreWebView2()?;
            core.cast::<ICoreWebView2_4>()?
                .add_DownloadStarting(&handler, &mut Default::default())
        };
        settle().map_err(|e: windows::core::Error| e.to_string())
    }

    /// Downloads waiting for the person to say where.
    type Waiting = HashMap<
        u64,
        (
            ICoreWebView2DownloadStartingEventArgs,
            ICoreWebView2Deferral,
        ),
    >;

    thread_local! {
        // The engine's objects belong to the main thread; the dialog answers
        // on another, so only the number travels.
        static WAITING: RefCell<(u64, Waiting)> = RefCell::default();
    }

    fn starting(
        app: &AppHandle,
        args: &ICoreWebView2DownloadStartingEventArgs,
    ) -> windows::core::Result<()> {
        let suggested = PathBuf::from(unsafe {
            let mut path = PWSTR::null();
            args.ResultFilePath(&mut path)?;
            take_pwstr(path)
        });
        let raw = suggested.to_string_lossy().into_owned();
        let state = app.state::<PanelSettings>();
        let (folder, ask) = state.with(|s| (s.folder.clone(), s.ask));
        // It may have gone since it was chosen.
        let folder = folder.filter(|f| f.is_dir());
        if ask {
            let deferral = unsafe { args.GetDeferral()? };
            let id = WAITING.with_borrow_mut(|(last, waiting)| {
                *last += 1;
                waiting.insert(*last, (args.clone(), deferral));
                *last
            });
            let mut dialog = app.dialog().file().set_file_name(safe_name(&raw));
            if let Some(dir) = folder.as_deref().or(suggested.parent()) {
                dialog = dialog.set_directory(dir);
            }
            if let Some(window) = app.get_window("main") {
                dialog = dialog.set_parent(&window);
            }
            let handle = app.clone();
            dialog.save_file(move |chosen| {
                let chosen = chosen.and_then(|p| p.into_path().ok());
                let _ = handle.run_on_main_thread(move || answer(id, chosen));
            });
            return Ok(());
        }
        // Nothing chosen: the engine's own path stands.
        let Some(folder) = folder else {
            return Ok(());
        };
        let target = state.with(|s| {
            let target = target_in(&folder, &raw, &s.writing);
            s.writing.push(target.clone());
            target
        });
        let done = target.clone();
        let handle = app.clone();
        let mut token = Default::default();
        unsafe {
            args.SetResultFilePath(&HSTRING::from(target.as_path()))?;
            args.DownloadOperation()?.add_StateChanged(
                &StateChangedEventHandler::create(Box::new(move |operation, _| {
                    let mut now = COREWEBVIEW2_DOWNLOAD_STATE_IN_PROGRESS;
                    let mut can_resume = Default::default();
                    if let Some(operation) = operation {
                        operation.State(&mut now)?;
                        operation.CanResume(&mut can_resume)?;
                    }
                    if name_is_free(now, can_resume.as_bool()) {
                        let state = handle.state::<PanelSettings>();
                        state.with(|s| s.writing.retain(|p| *p != done));
                    }
                    Ok(())
                })),
                &mut token,
            )
        }
    }

    /// The person has said where, or that nowhere.
    fn answer(id: u64, chosen: Option<PathBuf>) {
        let Some((args, deferral)) = WAITING.with_borrow_mut(|(_, waiting)| waiting.remove(&id))
        else {
            return;
        };
        // The panel may be gone by now, and the download with it.
        unsafe {
            let _ = match chosen {
                Some(path) => args.SetResultFilePath(&HSTRING::from(path.as_path())),
                None => args.SetCancel(true),
            };
            let _ = deferral.Complete();
        }
    }

    /// Whether a download has let go of its name: one that was interrupted
    /// goes on under it when the person resumes it.
    fn name_is_free(now: COREWEBVIEW2_DOWNLOAD_STATE, can_resume: bool) -> bool {
        now == COREWEBVIEW2_DOWNLOAD_STATE_COMPLETED
            || (now == COREWEBVIEW2_DOWNLOAD_STATE_INTERRUPTED && !can_resume)
    }

    /// Why the signal could not be turned on or off.
    fn no_signal(on: bool, e: &str) -> String {
        let help = if on {
            " To open pages without it, turn off Global Privacy Control in Settings, Browser."
        } else {
            ""
        };
        format!("the browser's engine cannot switch Global Privacy Control ({e}).{help}")
    }

    fn mask(kinds: &[Kind]) -> COREWEBVIEW2_BROWSING_DATA_KINDS {
        COREWEBVIEW2_BROWSING_DATA_KINDS(kinds.iter().fold(0, |all, kind| {
            all | match kind {
                Kind::History => COREWEBVIEW2_BROWSING_DATA_KINDS_BROWSING_HISTORY.0,
                // The second is not part of the first.
                Kind::Site => {
                    COREWEBVIEW2_BROWSING_DATA_KINDS_ALL_SITE.0
                        | COREWEBVIEW2_BROWSING_DATA_KINDS_SERVICE_WORKERS.0
                }
                Kind::Cache => COREWEBVIEW2_BROWSING_DATA_KINDS_DISK_CACHE.0,
                Kind::Downloads => COREWEBVIEW2_BROWSING_DATA_KINDS_DOWNLOAD_HISTORY.0,
            }
        }))
    }

    /// Clears `kinds` in the profile of this webview, which has to be the one
    /// in `panel`. `tx` hears how it went once the engine is done.
    pub fn clear(
        platform: &PlatformWebview,
        kinds: &[Kind],
        hours: Option<u32>,
        panel: &Path,
        tx: Sender<Result<(), String>>,
    ) -> Result<(), String> {
        let said = |e: windows::core::Error| e.to_string();
        let profile = unsafe {
            platform
                .controller()
                .CoreWebView2()
                .and_then(|core| core.cast::<ICoreWebView2_13>())
                .and_then(|core| core.Profile())
                .map_err(said)?
        };
        let path = unsafe {
            let mut path = PWSTR::null();
            profile.ProfilePath(&mut path).map_err(said)?;
            take_pwstr(path)
        };
        if !is_panel_profile(Path::new(&path), panel) {
            return Err("this is not the browser panel's profile, nothing was cleared".into());
        }
        let profile = profile.cast::<ICoreWebView2Profile2>().map_err(said)?;
        let done = ClearBrowsingDataCompletedHandler::create(Box::new(move |status| {
            let _ = tx.send(status.map_err(|e| e.to_string()));
            Ok(())
        }));
        unsafe {
            match hours {
                None => profile.ClearBrowsingData(mask(kinds), &done),
                Some(hours) => {
                    let now = SystemTime::now()
                        .duration_since(UNIX_EPOCH)
                        .unwrap_or_default()
                        .as_secs_f64();
                    let from = now - f64::from(hours) * 3600.0;
                    profile.ClearBrowsingDataInTimeRange(mask(kinds), from, now, &done)
                }
            }
        }
        .map_err(said)
    }

    #[cfg(test)]
    mod tests {
        use super::*;

        #[test]
        fn a_name_is_kept_while_its_download_can_go_on() {
            let interrupted = COREWEBVIEW2_DOWNLOAD_STATE_INTERRUPTED;
            assert!(!name_is_free(
                COREWEBVIEW2_DOWNLOAD_STATE_IN_PROGRESS,
                false
            ));
            assert!(!name_is_free(interrupted, true), "it can be resumed");
            assert!(name_is_free(interrupted, false));
            assert!(name_is_free(COREWEBVIEW2_DOWNLOAD_STATE_COMPLETED, false));
        }

        #[test]
        fn a_page_that_cannot_open_for_the_signal_names_the_setting() {
            let said = no_signal(true, "no such interface");
            assert!(said.contains("turn off Global Privacy Control"), "{said}");
            assert!(said.contains("Settings") && said.contains("no such interface"));
            let off = no_signal(false, "x");
            assert!(!off.contains("turn off"), "it is being turned off: {off}");
        }

        #[test]
        fn passwords_and_autofill_are_never_in_what_is_cleared() {
            let all = mask(&[Kind::History, Kind::Site, Kind::Cache, Kind::Downloads]).0;
            for kept in [
                COREWEBVIEW2_BROWSING_DATA_KINDS_PASSWORD_AUTOSAVE,
                COREWEBVIEW2_BROWSING_DATA_KINDS_GENERAL_AUTOFILL,
                COREWEBVIEW2_BROWSING_DATA_KINDS_SETTINGS,
                COREWEBVIEW2_BROWSING_DATA_KINDS_ALL_PROFILE,
            ] {
                assert_eq!(all & kept.0, 0, "{kept:?}");
            }
            assert_eq!(mask(&[Kind::Cache]).0, 256, "one kind takes itself alone");
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// A folder of this test's own, gone with it.
    struct Temp(PathBuf);
    impl Temp {
        fn new(name: &str) -> Self {
            let dir =
                std::env::temp_dir().join(format!("orchestra-panel-{name}-{}", std::process::id()));
            let _ = std::fs::remove_dir_all(&dir);
            std::fs::create_dir_all(&dir).unwrap();
            Temp(dir)
        }
    }
    impl Drop for Temp {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    #[test]
    fn a_downloaded_name_with_a_path_or_a_reserved_name_stays_in_the_folder() {
        let dir = Temp::new("names");
        for (raw, saved) in [
            ("report.pdf", "report.pdf"),
            ("../../evil.exe", "evil.exe"),
            ("..\\..\\evil.exe", "evil.exe"),
            ("C:\\Windows\\System32\\a.dll", "a.dll"),
            ("\\\\server\\share\\b.txt", "b.txt"),
            ("C:evil.exe", "C_evil.exe"),
            ("notes.txt:hidden.exe", "notes.txt_hidden.exe"),
            ("CON", "_CON"),
            ("nul.txt", "_nul.txt"),
            ("Com1.tar.gz", "_Com1.tar.gz"),
            ("lpt\u{b9}.log", "_lpt\u{b9}.log"),
            ("nul . ", "_nul"),
            ("common.txt", "common.txt"),
            ("..", "download"),
            ("a/", "download"),
            ("", "download"),
            ("photo\u{202e}gpj.exe", "photogpj.exe"),
            ("line\nbreak\0.txt", "linebreak.txt"),
            (".env", ".env"),
        ] {
            let target = target_in(&dir.0, raw, &[]);
            assert_eq!(target, dir.0.join(saved), "{raw:?}");
            assert_eq!(target.parent(), Some(dir.0.as_path()), "{raw:?}");
        }
        let long = safe_name(&format!("{}.pdf", "я".repeat(400)));
        assert_eq!(long.chars().count(), MAX_NAME);
        assert!(long.ends_with(".pdf"), "{long}");
    }

    #[test]
    fn a_download_overwrites_nothing() {
        let dir = Temp::new("taken");
        std::fs::write(dir.0.join("a.tar.gz"), "mine").unwrap();
        let second = target_in(&dir.0, "a.tar.gz", &[]);
        assert_eq!(second, dir.0.join("a.tar (1).gz"));
        // Two at once: the first has no file yet.
        let third = target_in(&dir.0, "a.tar.gz", &[second]);
        assert_eq!(third, dir.0.join("a.tar (2).gz"));
        // The file system sees one name in both.
        let running = dir.0.join("Отчёт.PDF");
        assert_eq!(
            target_in(&dir.0, "отчёт.pdf", &[running]),
            dir.0.join("отчёт (1).pdf")
        );
    }

    #[test]
    fn a_folder_is_a_whole_path_to_a_folder_that_is_there() {
        let dir = Temp::new("folder");
        let file = dir.0.join("file");
        std::fs::write(&file, "").unwrap();
        assert_eq!(checked_folder(""), Ok(None));
        assert_eq!(
            checked_folder(dir.0.to_str().unwrap()),
            Ok(Some(dir.0.clone()))
        );
        for bad in [
            "Downloads".to_string(),
            file.to_string_lossy().into_owned(),
            dir.0.join("none").to_string_lossy().into_owned(),
            dir.0.join("..").to_string_lossy().into_owned(),
        ] {
            assert!(checked_folder(&bad).is_err(), "{bad}");
        }
        // A bad one leaves the system's folder, and says why.
        let state = PanelSettings::default();
        assert_eq!(
            state.set(dir.0.to_str().unwrap(), true, false).folder_error,
            String::new()
        );
        assert!(state
            .set("nowhere", true, false)
            .folder_error
            .contains("nowhere"));
        assert_eq!(state.with(|s| s.folder.clone()), None);
    }

    #[test]
    fn clearing_touches_the_panels_profile_only() {
        let app = Temp::new("profile");
        // As WebView2 lays them out: the application's own page and the panel.
        let own = app.0.join("EBWebView").join("Default");
        let panel = app.0.join("browser-profile");
        let browsed = panel.join("EBWebView").join("Default");
        for dir in [&own, &browsed] {
            std::fs::create_dir_all(dir).unwrap();
        }
        assert!(is_panel_profile(&browsed, &panel));
        assert!(!is_panel_profile(&own, &panel), "the application's page");
        assert!(!is_panel_profile(
            &panel.join("../EBWebView/Default"),
            &panel
        ));
        assert!(!is_panel_profile(&panel, &panel));
        assert!(!is_panel_profile(&panel.join("gone"), &panel));
        // A neighbour whose name only starts the same.
        let near = app.0.join("browser-profile-2").join("Default");
        std::fs::create_dir_all(&near).unwrap();
        assert!(!is_panel_profile(&near, &panel));
    }

    #[test]
    fn only_what_is_known_can_be_cleared() {
        let names = |list: &[&str]| list.iter().map(|s| s.to_string()).collect::<Vec<_>>();
        assert_eq!(
            kinds_of(&names(&["history", "site", "cache", "downloads"])).unwrap(),
            [Kind::History, Kind::Site, Kind::Cache, Kind::Downloads]
        );
        assert!(kinds_of(&[]).is_err());
        assert!(kinds_of(&names(&["history", "passwords"])).is_err());
    }
}
