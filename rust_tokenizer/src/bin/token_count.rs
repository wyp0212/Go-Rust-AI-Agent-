use std::io::{self, Read};
use std::process;

fn main() {
    let mut text = String::new();
    io::stdin()
        .read_to_string(&mut text)
        .expect("读取 stdin 失败");

    if text.trim().is_empty() {
        println!("0");
        return;
    }

    let bpe = match tiktoken_rs::cl100k_base() {
        Ok(b) => b,
        Err(e) => {
            eprintln!("加载 cl100k_base 失败: {}", e);
            process::exit(1);
        }
    };

    let tokens = bpe.encode_with_special_tokens(text.trim());
    println!("{}", tokens.len());
}
