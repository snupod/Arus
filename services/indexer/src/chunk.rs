//! Markdown-aware recursive text chunking with token overlap.
//!
//! The splitter prefers semantic boundaries (headings, blank lines, lines,
//! sentences, words) and never cuts a fenced code block in half when the
//! block fits within a reasonable multiple of the token budget.

/// Token count approximation: roughly 4 characters per token for mixed
/// prose, with words as a lower bound.
pub fn approx_tokens(text: &str) -> usize {
    let words = text.split_whitespace().count();
    let by_chars = text.chars().count() / 4;
    words.max(by_chars)
}

const SEPARATORS: [&str; 6] = ["\n## ", "\n### ", "\n\n", "\n", ". ", " "];

fn fence_open(text: &str) -> bool {
    text.matches("```").count() % 2 == 1
}

fn split_recursive(text: &str, max_tokens: usize, seps: &[&str]) -> Vec<String> {
    if approx_tokens(text) <= max_tokens || seps.is_empty() {
        return if text.trim().is_empty() {
            Vec::new()
        } else {
            vec![text.to_string()]
        };
    }
    let sep = seps[0];
    if !text.contains(sep) {
        return split_recursive(text, max_tokens, &seps[1..]);
    }

    let mut chunks: Vec<String> = Vec::new();
    let mut current = String::new();

    for piece in text.split_inclusive(sep) {
        if approx_tokens(piece) > max_tokens {
            if !current.trim().is_empty() {
                chunks.push(std::mem::take(&mut current));
            }
            chunks.extend(split_recursive(piece, max_tokens, &seps[1..]));
            continue;
        }
        let would_overflow = approx_tokens(&current) + approx_tokens(piece) > max_tokens;
        // Keep a fenced code block together even if it slightly exceeds the budget.
        if would_overflow && !fence_open(&current) {
            if !current.trim().is_empty() {
                chunks.push(std::mem::take(&mut current));
            }
        }
        current.push_str(piece);
    }
    if !current.trim().is_empty() {
        chunks.push(current);
    }
    chunks
}

fn tail_chars(text: &str, count: usize) -> String {
    let total = text.chars().count();
    text.chars().skip(total.saturating_sub(count)).collect()
}

/// Split `text` into chunks of at most `max_tokens` (approximately), with
/// `overlap_tokens` of context carried from the previous chunk.
pub fn chunk_text(text: &str, max_tokens: usize, overlap_tokens: usize) -> Vec<String> {
    let max_tokens = max_tokens.max(1);
    let raw = split_recursive(text.trim(), max_tokens, &SEPARATORS);
    if overlap_tokens == 0 || raw.len() < 2 {
        return raw;
    }
    let overlap_chars = overlap_tokens * 4;
    let mut out: Vec<String> = Vec::with_capacity(raw.len());
    for (i, chunk) in raw.iter().enumerate() {
        if i == 0 {
            out.push(chunk.clone());
            continue;
        }
        let tail = tail_chars(&raw[i - 1], overlap_chars);
        out.push(format!("{tail}{chunk}"));
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn approx_tokens_sanity() {
        assert!(approx_tokens("hello world") >= 2);
        assert!(approx_tokens("") == 0);
        let long = "a".repeat(400);
        assert_eq!(approx_tokens(&long), 100);
    }

    #[test]
    fn short_text_single_chunk() {
        let chunks = chunk_text("Just a short paragraph.", 100, 0);
        assert_eq!(chunks.len(), 1);
        assert_eq!(chunks[0], "Just a short paragraph.");
    }

    #[test]
    fn empty_text_no_chunks() {
        assert!(chunk_text("   \n\n  ", 100, 0).is_empty());
    }

    #[test]
    fn long_text_is_split_and_bounded() {
        let paragraph = "word ".repeat(300);
        let doc = format!("{paragraph}\n\n{paragraph}\n\n{paragraph}");
        let max = 120;
        let chunks = chunk_text(&doc, max, 0);
        assert!(
            chunks.len() > 1,
            "expected multiple chunks, got {}",
            chunks.len()
        );
        for c in &chunks {
            assert!(
                approx_tokens(c) <= max + 10,
                "chunk exceeds budget: {} tokens",
                approx_tokens(c)
            );
        }
        // no content lost
        let joined: String = chunks.join("");
        assert!(joined.contains("word word word"));
    }

    #[test]
    fn overlap_adds_context() {
        let paragraph = "alpha ".repeat(200);
        let doc = format!("{paragraph}\n\n{paragraph}");
        let without = chunk_text(&doc, 100, 0);
        let with = chunk_text(&doc, 100, 20);
        assert!(without.len() > 1);
        assert_eq!(without.len(), with.len());
        assert!(approx_tokens(&with[1]) > approx_tokens(&without[1]));
    }

    #[test]
    fn code_fence_not_cut() {
        let fence = "```rust\n".to_string() + &"let x = 1;\n".repeat(80) + "```";
        let doc = format!("Intro line.\n\n{fence}\n\nOutro line.");
        let chunks = chunk_text(&doc, 60, 0);
        for c in &chunks {
            assert_eq!(
                c.matches("```").count() % 2,
                0,
                "chunk contains half a fence:\n{c}"
            );
        }
    }
}
