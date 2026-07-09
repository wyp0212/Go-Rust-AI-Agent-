// Prevents additional console window on Windows in release
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::process::Command;

/// 检查 Go 后端服务是否正在运行
#[tauri::command]
fn check_backend() -> Result<String, String> {
    let client = reqwest::blocking::Client::new()
        .get("http://localhost:8080/health")
        .timeout(std::time::Duration::from_secs(3));

    match client.send() {
        Ok(resp) => {
            if resp.status().is_success() {
                Ok("running".to_string())
            } else {
                Ok(format!("unexpected_status: {}", resp.status()))
            }
        }
        Err(e) => Err(format!("Go 后端服务未启动 (http://localhost:8080): {}", e)),
    }
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![check_backend])
        .run(tauri::generate_context!())
        .expect("启动 Tauri 应用失败");
}
