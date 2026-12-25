//! The desktop shell's logic lives in the library so integration tests can
//! drive it against the real binary; main.rs is Tauri glue only.
pub mod boot;
pub mod browser;
pub mod panel_data;
pub mod sidecar;
