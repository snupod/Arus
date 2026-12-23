//! Minimal byte-pair-encoding tokenizer (GPT-2 style vocab/merges files).
//! Stdlib-only: includes a tiny JSON string/object parser for the vocab file.

use std::collections::HashMap;

pub struct BpeTokenizer {
    #[allow(dead_code)]
    vocab: HashMap<String, u32>,
    merges: HashMap<(String, String), usize>,
}

impl BpeTokenizer {
    pub fn new(vocab: HashMap<String, u32>, merges: Vec<(String, String)>) -> Self {
        let ranks = merges
            .into_iter()
            .enumerate()
            .map(|(rank, pair)| (pair, rank))
            .collect();
        Self {
            vocab,
            merges: ranks,
        }
    }

    pub fn count_tokens(&self, text: &str) -> usize {
        self.encode(text).len()
    }

    pub fn encode(&self, text: &str) -> Vec<String> {
        let mut out = Vec::new();
        for piece in pretokenize(text) {
            out.extend(self.encode_piece(&piece));
        }
        out
    }

    fn encode_piece(&self, piece: &str) -> Vec<String> {
        let mut symbols: Vec<String> = piece.chars().map(|c| c.to_string()).collect();
        loop {
            let mut best: Option<(usize, usize)> = None; // (rank, position)
            for i in 0..symbols.len().saturating_sub(1) {
                if let Some(rank) = self
                    .merges
                    .get(&(symbols[i].clone(), symbols[i + 1].clone()))
                {
                    if best.map_or(true, |(best_rank, _)| *rank < best_rank) {
                        best = Some((*rank, i));
                    }
                }
            }
            match best {
                Some((_, position)) => {
                    let merged = format!("{}{}", symbols[position], symbols[position + 1]);
                    symbols.splice(position..position + 2, [merged]);
                }
                None => return symbols,
            }
        }
    }
}

/// Splits text into pieces roughly matching GPT-2's pre-tokenization:
/// whitespace groups (attached to the following word), letter runs, digit
/// runs and single punctuation characters.
pub fn pretokenize(text: &str) -> Vec<String> {
    let mut pieces = Vec::new();
    let mut pending_whitespace = String::new();
    let mut current = String::new();
    let mut current_class: Option<u8> = None;

    for ch in text.chars() {
        if ch.is_whitespace() {
            if !current.is_empty() {
                pieces.push(std::mem::take(&mut current));
            }
            pending_whitespace.push(ch);
            current_class = None;
            continue;
        }
        let class: u8 = if ch.is_alphabetic() {
            0
        } else if ch.is_numeric() {
            1
        } else {
            2
        };
        if current_class == Some(class) && class != 2 {
            current.push(ch);
        } else {
            if !current.is_empty() {
                pieces.push(std::mem::take(&mut current));
            }
            current.push_str(&pending_whitespace);
            pending_whitespace.clear();
            current.push(ch);
            current_class = Some(class);
        }
    }
    if !current.is_empty() {
        pieces.push(current);
    }
    if !pending_whitespace.is_empty() {
        pieces.push(pending_whitespace);
    }
    pieces
}

/// Parses the flat `{"token": id, ...}` vocab file.
pub fn parse_vocab_json(input: &str) -> Result<HashMap<String, u32>, String> {
    let chars: Vec<char> = input.chars().collect();
    let mut vocab = HashMap::new();
    let mut i = 0;
    while i < chars.len() {
        if chars[i] != '"' {
            i += 1;
            continue;
        }
        let (key, next) = parse_json_string(&chars, i)?;
        i = next;
        while i < chars.len() && (chars[i].is_whitespace() || chars[i] == ':') {
            i += 1;
        }
        let start = i;
        while i < chars.len() && chars[i].is_ascii_digit() {
            i += 1;
        }
        if start == i {
            return Err(format!("expected a number for vocab key {key:?}"));
        }
        let value: u32 = chars[start..i]
            .iter()
            .collect::<String>()
            .parse()
            .map_err(|e| format!("invalid number for vocab key {key:?}: {e}"))?;
        vocab.insert(key, value);
    }
    Ok(vocab)
}

pub(crate) fn parse_json_string(chars: &[char], start: usize) -> Result<(String, usize), String> {
    let mut out = String::new();
    let mut i = start + 1;
    while i < chars.len() {
        match chars[i] {
            '"' => return Ok((out, i + 1)),
            '\\' => {
                i += 1;
                if i >= chars.len() {
                    return Err("unterminated escape sequence".into());
                }
                match chars[i] {
                    '"' => out.push('"'),
                    '\\' => out.push('\\'),
                    '/' => out.push('/'),
                    'n' => out.push('\n'),
                    't' => out.push('\t'),
                    'r' => out.push('\r'),
                    'b' => out.push('\u{0008}'),
                    'f' => out.push('\u{000C}'),
                    'u' => {
                        if i + 4 >= chars.len() {
                            return Err("truncated \\u escape".into());
                        }
                        let hex: String = chars[i + 1..i + 5].iter().collect();
                        let code = u32::from_str_radix(&hex, 16)
                            .map_err(|e| format!("invalid \\u escape {hex:?}: {e}"))?;
                        out.push(char::from_u32(code).unwrap_or('\u{FFFD}'));
                        i += 4;
                    }
                    other => out.push(other),
                }
                i += 1;
            }
            c => {
                out.push(c);
                i += 1;
            }
        }
    }
    Err("unterminated string".into())
}

/// Parses a merges file: one `left right` pair per line, rank = line order.
pub fn parse_merges(input: &str) -> Vec<(String, String)> {
    input
        .lines()
        .filter(|line| !line.trim().is_empty())
        .filter_map(|line| {
            let mut parts = line.splitn(2, ' ');
            match (parts.next(), parts.next()) {
                (Some(left), Some(right)) if !left.is_empty() && !right.is_empty() => {
                    Some((left.to_string(), right.to_string()))
                }
                _ => None,
            }
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn tiny_tokenizer() -> BpeTokenizer {
        let vocab = r#"{"h":0,"e":1,"l":2,"o":3,"w":4,"r":5,"d":6,"he":7,"hel":8,"hell":9,"hello":10,"wo":11,"wor":12,"worl":13,"world":14," ":15}"#;
        let merges = "h e\nhe l\nhel l\nhell o\nw o\nwo r\nwor l\nworl d";
        BpeTokenizer::new(parse_vocab_json(vocab).unwrap(), parse_merges(merges))
    }

    #[test]
    fn pretokenizes_words_and_whitespace() {
        assert_eq!(pretokenize("hello world"), vec!["hello", " world"]);
        assert_eq!(pretokenize("abc123"), vec!["abc", "123"]);
        assert_eq!(pretokenize("a-b"), vec!["a", "-", "b"]);
        assert_eq!(pretokenize("  "), vec!["  "]);
    }

    #[test]
    fn applies_merges_in_rank_order() {
        let tokenizer = tiny_tokenizer();
        assert_eq!(tokenizer.encode("hello"), vec!["hello"]);
        assert_eq!(tokenizer.encode("hello hello"), vec!["hello", " ", "hello"]);
        assert_eq!(tokenizer.count_tokens("hello world"), 3); // "hello" + " " + "world"
    }

    #[test]
    fn parses_vocab_with_escapes() {
        let vocab = parse_vocab_json(r#"{"\u0120": 42, "a\"b": 7, "x": 0}"#).unwrap();
        assert_eq!(vocab.get("\u{0120}"), Some(&42));
        assert_eq!(vocab.get("a\"b"), Some(&7));
        assert_eq!(vocab.get("x"), Some(&0));
        assert!(parse_vocab_json("{\"unterminated: 1}").is_err());
    }

    #[test]
    fn parses_merges_lines() {
        let merges = parse_merges("a b\n\nc d \nbad-line\n");
        assert_eq!(
            merges,
            vec![
                ("a".to_string(), "b".to_string()),
                ("c".to_string(), "d ".to_string())
            ]
        );
    }
}
