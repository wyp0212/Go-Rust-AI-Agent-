use std::ffi::{c_char, CStr};
use std::sync::OnceLock;

/// 全局分词器单例，只加载一次。
/// tiktoken-rs 内嵌 cl100k_base 的 BPE 数据，无需网络下载。
static BPE: OnceLock<Option<tiktoken_rs::CoreBPE>> = OnceLock::new();

fn get_bpe() -> Option<&'static tiktoken_rs::CoreBPE> {
    BPE.get_or_init(|| match tiktoken_rs::cl100k_base() {
        Ok(bpe) => {
            eprintln!("[rust_tokenizer] cl100k_base 加载成功");
            Some(bpe)
        }
        Err(e) => {
            eprintln!("[rust_tokenizer] cl100k_base 加载失败: {}", e);
            None
        }
    })
    .as_ref()
}

/// C ABI: 统计文本的 token 数量。
///
/// # 参数
/// - `text`: 以 null 结尾的 UTF-8 C 字符串指针。
///
/// # 返回值
/// - 成功时返回非负的 token 数量。
/// - 空指针、无效 UTF-8 或分词器未就绪时返回 -1。
#[unsafe(no_mangle)]
pub unsafe extern "C" fn token_count(text: *const c_char) -> i32 {
    // 空指针检查
    if text.is_null() {
        eprintln!("[rust_tokenizer] 收到空指针");
        return -1;
    }

    // 安全读取 C 字符串
    let c_str = unsafe { CStr::from_ptr(text) };

    // 转为 UTF-8 &str
    let text_str = match c_str.to_str() {
        Ok(s) => s,
        Err(e) => {
            eprintln!("[rust_tokenizer] 无效 UTF-8: {}", e);
            return -1;
        }
    };

    if text_str.is_empty() {
        return 0;
    }

    // 获取分词器
    let bpe = match get_bpe() {
        Some(b) => b,
        None => {
            eprintln!("[rust_tokenizer] 分词器未就绪");
            return -1;
        }
    };

    // 编码并返回 token 数量
    let tokens = bpe.encode_with_special_tokens(text_str);
    tokens.len() as i32
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::ffi::CString;

    #[test]
    fn test_english() {
        let s = CString::new("Hello, world!").unwrap();
        let count = unsafe { token_count(s.as_ptr()) };
        assert!(count > 0, "英文文本应返回正数，实际: {count}");
    }

    #[test]
    fn test_chinese() {
        let s = CString::new("你好世界").unwrap();
        let count = unsafe { token_count(s.as_ptr()) };
        assert!(count > 0, "中文文本应返回正数，实际: {count}");
    }

    #[test]
    fn test_empty() {
        let s = CString::new("").unwrap();
        let count = unsafe { token_count(s.as_ptr()) };
        assert_eq!(count, 0);
    }

    #[test]
    fn test_null() {
        let count = unsafe { token_count(std::ptr::null()) };
        assert_eq!(count, -1);
    }
}
