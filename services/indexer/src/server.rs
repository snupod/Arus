//! Minimal HTTP/1.1 server exposing an in-memory index over JSON endpoints.
//!
//! Stdlib only: a [`TcpListener`] with one thread per connection, read/write
//! timeouts, a 1 MiB request cap and `Connection: close` responses. No TLS and
//! no authentication: bind it to localhost. Graceful shutdown on Ctrl-C is not
//! implemented; stopping the process stops the server.

use super::{cosine_query, hybrid_query, load, text_query, Index, Scored, RRF_K};
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::path::Path;
use std::sync::Arc;
use std::time::Duration;

/// Default bind address for `arus-index serve`.
pub const DEFAULT_ADDR: &str = "127.0.0.1:7700";
/// Maximum accepted request body size.
pub const MAX_REQUEST_BYTES: usize = 1024 * 1024;
const MAX_HEADER_BYTES: usize = 64 * 1024;
const IO_TIMEOUT: Duration = Duration::from_secs(10);

/// Loads `index` once and serves it on `addr` until the process is killed.
pub fn serve(index: &Path, addr: &str) -> Result<(), String> {
    let index = Arc::new(load(index)?);
    let listener = TcpListener::bind(addr).map_err(|e| format!("cannot bind {addr}: {e}"))?;
    let local = listener.local_addr().map_err(|e| e.to_string())?;
    println!(
        "serving {} records (dim {}, {} texts) on http://{local}",
        index.records.len(),
        index.dim,
        index.texts.len()
    );
    accept_loop(listener, index)
}

/// Accepts connections forever, handling each one on its own thread.
fn accept_loop(listener: TcpListener, index: Arc<Index>) -> Result<(), String> {
    for incoming in listener.incoming() {
        match incoming {
            Ok(stream) => {
                let index = Arc::clone(&index);
                std::thread::spawn(move || handle_connection(stream, &index));
            }
            Err(e) => eprintln!("arus-index serve: accept failed: {e}"),
        }
    }
    Ok(())
}

fn handle_connection(stream: TcpStream, index: &Index) {
    let _ = stream.set_read_timeout(Some(IO_TIMEOUT));
    let _ = stream.set_write_timeout(Some(IO_TIMEOUT));
    if let Err(e) = handle_request(stream, index) {
        eprintln!("arus-index serve: connection error: {e}");
    }
}

fn handle_request(stream: TcpStream, index: &Index) -> Result<(), String> {
    let mut reader = BufReader::new(stream);

    let mut request_line = String::new();
    let n = reader
        .by_ref()
        .take(MAX_HEADER_BYTES as u64)
        .read_line(&mut request_line)
        .map_err(|e| e.to_string())?;
    if n == 0 {
        return Ok(()); // client closed without sending anything
    }
    if !request_line.ends_with('\n') {
        return respond(
            reader.get_mut(),
            413,
            "Payload Too Large",
            &json_error("request line too long"),
        );
    }
    let mut parts = request_line.split_whitespace();
    let method = parts.next().unwrap_or("").to_string();
    let target = parts.next().unwrap_or("").to_string();
    let version = parts.next().unwrap_or("");
    if method.is_empty() || target.is_empty() || !version.starts_with("HTTP/") {
        return respond(
            reader.get_mut(),
            400,
            "Bad Request",
            &json_error("malformed request line"),
        );
    }

    let mut header_bytes = request_line.len();
    let mut content_length = 0usize;
    loop {
        let remaining = MAX_HEADER_BYTES.saturating_sub(header_bytes);
        if remaining == 0 {
            return respond(
                reader.get_mut(),
                413,
                "Payload Too Large",
                &json_error("request headers too large"),
            );
        }
        let mut header = String::new();
        let n = reader
            .by_ref()
            .take(remaining as u64)
            .read_line(&mut header)
            .map_err(|e| e.to_string())?;
        if n == 0 {
            break;
        }
        header_bytes += n;
        if !header.ends_with('\n') {
            return respond(
                reader.get_mut(),
                413,
                "Payload Too Large",
                &json_error("request headers too large"),
            );
        }
        let line = header.trim_end_matches(['\r', '\n']);
        if line.is_empty() {
            break;
        }
        if let Some((name, value)) = line.split_once(':') {
            let name = name.trim();
            let value = value.trim();
            if name.eq_ignore_ascii_case("content-length") {
                content_length = match value.parse::<usize>() {
                    Ok(n) => n,
                    Err(_) => {
                        return respond(
                            reader.get_mut(),
                            400,
                            "Bad Request",
                            &json_error("invalid Content-Length"),
                        )
                    }
                };
            } else if name.eq_ignore_ascii_case("transfer-encoding") {
                return respond(
                    reader.get_mut(),
                    400,
                    "Bad Request",
                    &json_error("transfer encodings are not supported; send Content-Length"),
                );
            }
        }
    }

    if content_length > MAX_REQUEST_BYTES {
        return respond(
            reader.get_mut(),
            413,
            "Payload Too Large",
            &json_error("request body exceeds 1 MiB limit"),
        );
    }
    let mut body = vec![0u8; content_length];
    reader
        .read_exact(&mut body)
        .map_err(|e| format!("reading request body: {e}"))?;

    let (status, reason, payload) = route(index, &method, &target, &body);
    respond(reader.get_mut(), status, reason, &payload)
}

fn respond(stream: &mut TcpStream, status: u16, reason: &str, body: &str) -> Result<(), String> {
    let head = format!(
        "HTTP/1.1 {status} {reason}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
        body.len()
    );
    stream
        .write_all(head.as_bytes())
        .map_err(|e| e.to_string())?;
    stream
        .write_all(body.as_bytes())
        .map_err(|e| e.to_string())?;
    stream.flush().map_err(|e| e.to_string())
}

fn route(index: &Index, method: &str, target: &str, body: &[u8]) -> (u16, &'static str, String) {
    let path = target.split('?').next().unwrap_or(target);
    match (method, path) {
        ("GET", "/healthz") => ok("{\"status\":\"ok\"}".to_string()),
        ("POST", "/query") => handle_query(index, body),
        ("POST", "/search") => handle_search(index, body),
        ("POST", "/hybrid") => handle_hybrid(index, body),
        (_, "/healthz" | "/query" | "/search" | "/hybrid") => {
            (405, "Method Not Allowed", json_error("method not allowed"))
        }
        _ => (404, "Not Found", json_error("not found")),
    }
}

fn ok(body: String) -> (u16, &'static str, String) {
    (200, "OK", body)
}

fn bad_request(message: &str) -> (u16, &'static str, String) {
    (400, "Bad Request", json_error(message))
}

fn handle_query(index: &Index, body: &[u8]) -> (u16, &'static str, String) {
    let request = match parse_json_body(body) {
        Ok(request) => request,
        Err(e) => return bad_request(&e),
    };
    let vector = match request.required_f32_array("vector") {
        Ok(vector) => vector,
        Err(e) => return bad_request(&e),
    };
    let top = match request.optional_usize("top") {
        Ok(top) => top.unwrap_or(5),
        Err(e) => return bad_request(&e),
    };
    match cosine_query(index, &vector) {
        Ok(scored) => ok(scored_json(&scored, top)),
        Err(e) => bad_request(&e),
    }
}

fn handle_search(index: &Index, body: &[u8]) -> (u16, &'static str, String) {
    let request = match parse_json_body(body) {
        Ok(request) => request,
        Err(e) => return bad_request(&e),
    };
    let text = match request.required_string("text") {
        Ok(text) => text,
        Err(e) => return bad_request(&e),
    };
    let top = match request.optional_usize("top") {
        Ok(top) => top.unwrap_or(5),
        Err(e) => return bad_request(&e),
    };
    match text_query(index, &text) {
        Ok(scored) => ok(scored_json(&scored, top)),
        Err(e) => bad_request(&e),
    }
}

fn handle_hybrid(index: &Index, body: &[u8]) -> (u16, &'static str, String) {
    let request = match parse_json_body(body) {
        Ok(request) => request,
        Err(e) => return bad_request(&e),
    };
    let vector = match request.required_f32_array("vector") {
        Ok(vector) => vector,
        Err(e) => return bad_request(&e),
    };
    let text = match request.required_string("text") {
        Ok(text) => text,
        Err(e) => return bad_request(&e),
    };
    let top = match request.optional_usize("top") {
        Ok(top) => top.unwrap_or(5),
        Err(e) => return bad_request(&e),
    };
    let rrf_k = match request.optional_usize("rrf_k") {
        Ok(k) => k.unwrap_or(RRF_K),
        Err(e) => return bad_request(&e),
    };
    match hybrid_query(index, &vector, &text, rrf_k) {
        Ok(scored) => ok(scored_json(&scored, top)),
        Err(e) => bad_request(&e),
    }
}

fn scored_json(scored: &[Scored], top: usize) -> String {
    let mut out = String::from("[");
    for (i, s) in scored.iter().take(top).enumerate() {
        if i > 0 {
            out.push(',');
        }
        let score = if s.score.is_finite() { s.score } else { 0.0 };
        out.push_str(&format!(
            "{{\"id\":\"{}\",\"score\":{}}}",
            json_escape(&s.id),
            score
        ));
    }
    out.push(']');
    out
}

fn json_error(message: &str) -> String {
    format!("{{\"error\":\"{}\"}}", json_escape(message))
}

fn json_escape(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c if (c as u32) < 0x20 => out.push_str(&format!("\\u{:04x}", c as u32)),
            c => out.push(c),
        }
    }
    out
}

fn parse_json_body(body: &[u8]) -> Result<Json, String> {
    let text =
        std::str::from_utf8(body).map_err(|_| "request body is not valid UTF-8".to_string())?;
    Json::parse(text).map_err(|e| format!("invalid JSON: {e}"))
}

/// Tiny JSON value tree: enough to read request objects and inspect responses.
#[derive(Debug, Clone, PartialEq)]
enum Json {
    Null,
    Bool(bool),
    Number(f64),
    String(String),
    Array(Vec<Json>),
    Object(Vec<(String, Json)>),
}

const MAX_JSON_DEPTH: usize = 64;

impl Json {
    fn parse(input: &str) -> Result<Json, String> {
        let chars: Vec<char> = input.chars().collect();
        let mut parser = JsonParser {
            chars: &chars,
            pos: 0,
            depth: 0,
        };
        parser.skip_ws();
        let value = parser.value()?;
        parser.skip_ws();
        if parser.pos != chars.len() {
            return Err(format!("trailing characters at offset {}", parser.pos));
        }
        Ok(value)
    }

    fn kind(&self) -> &'static str {
        match self {
            Json::Null => "null",
            Json::Bool(_) => "a boolean",
            Json::Number(_) => "a number",
            Json::String(_) => "a string",
            Json::Array(_) => "an array",
            Json::Object(_) => "an object",
        }
    }

    fn get(&self, key: &str) -> Option<&Json> {
        match self {
            Json::Object(entries) => entries.iter().find(|(k, _)| k == key).map(|(_, v)| v),
            _ => None,
        }
    }

    fn as_str(&self) -> Result<&str, String> {
        match self {
            Json::String(s) => Ok(s),
            other => Err(format!("expected a string, got {}", other.kind())),
        }
    }

    fn as_f32_array(&self) -> Result<Vec<f32>, String> {
        match self {
            Json::Array(items) => items
                .iter()
                .map(|item| match item {
                    Json::Number(n) => Ok(*n as f32),
                    other => Err(format!("expected a number in array, got {}", other.kind())),
                })
                .collect(),
            other => Err(format!("expected an array, got {}", other.kind())),
        }
    }

    fn as_usize(&self) -> Result<usize, String> {
        match self {
            Json::Number(n) if *n >= 0.0 && n.fract() == 0.0 && *n <= usize::MAX as f64 => {
                Ok(*n as usize)
            }
            Json::Number(_) => Err("expected a non-negative integer".to_string()),
            other => Err(format!("expected a number, got {}", other.kind())),
        }
    }

    fn required_string(&self, key: &str) -> Result<String, String> {
        match self.get(key) {
            Some(value) => value
                .as_str()
                .map(str::to_string)
                .map_err(|e| format!("field \"{key}\": {e}")),
            None => Err(format!("missing field \"{key}\"")),
        }
    }

    fn required_f32_array(&self, key: &str) -> Result<Vec<f32>, String> {
        match self.get(key) {
            Some(value) => value
                .as_f32_array()
                .map_err(|e| format!("field \"{key}\": {e}")),
            None => Err(format!("missing field \"{key}\"")),
        }
    }

    fn optional_usize(&self, key: &str) -> Result<Option<usize>, String> {
        match self.get(key) {
            Some(value) => value
                .as_usize()
                .map(Some)
                .map_err(|e| format!("field \"{key}\": {e}")),
            None => Ok(None),
        }
    }
}

struct JsonParser<'a> {
    chars: &'a [char],
    pos: usize,
    depth: usize,
}

impl JsonParser<'_> {
    fn peek(&self) -> Option<char> {
        self.chars.get(self.pos).copied()
    }

    fn bump(&mut self) -> Option<char> {
        let c = self.peek();
        if c.is_some() {
            self.pos += 1;
        }
        c
    }

    fn skip_ws(&mut self) {
        while matches!(self.peek(), Some(c) if c.is_whitespace()) {
            self.pos += 1;
        }
    }

    fn expect(&mut self, expected: char) -> Result<(), String> {
        match self.bump() {
            Some(c) if c == expected => Ok(()),
            Some(c) => Err(format!(
                "expected '{expected}', found '{c}' at offset {}",
                self.pos - 1
            )),
            None => Err(format!("expected '{expected}', found end of input")),
        }
    }

    fn value(&mut self) -> Result<Json, String> {
        if self.depth >= MAX_JSON_DEPTH {
            return Err("JSON nesting too deep".to_string());
        }
        self.skip_ws();
        match self.peek() {
            Some('{') => {
                self.pos += 1;
                self.depth += 1;
                let value = self.object();
                self.depth -= 1;
                value
            }
            Some('[') => {
                self.pos += 1;
                self.depth += 1;
                let value = self.array();
                self.depth -= 1;
                value
            }
            Some('"') => Ok(Json::String(self.string()?)),
            Some('t') => {
                self.literal("true")?;
                Ok(Json::Bool(true))
            }
            Some('f') => {
                self.literal("false")?;
                Ok(Json::Bool(false))
            }
            Some('n') => {
                self.literal("null")?;
                Ok(Json::Null)
            }
            Some(c) if c == '-' || c.is_ascii_digit() => self.number(),
            Some(c) => Err(format!("unexpected character '{c}' at offset {}", self.pos)),
            None => Err("unexpected end of input".to_string()),
        }
    }

    fn object(&mut self) -> Result<Json, String> {
        let mut entries = Vec::new();
        self.skip_ws();
        if self.peek() == Some('}') {
            self.pos += 1;
            return Ok(Json::Object(entries));
        }
        loop {
            self.skip_ws();
            if self.peek() != Some('"') {
                return Err(format!("expected a string key at offset {}", self.pos));
            }
            let key = self.string()?;
            self.skip_ws();
            self.expect(':')?;
            let value = self.value()?;
            entries.push((key, value));
            self.skip_ws();
            match self.bump() {
                Some(',') => continue,
                Some('}') => break,
                Some(c) => {
                    return Err(format!(
                        "expected ',' or '}}', found '{c}' at offset {}",
                        self.pos - 1
                    ))
                }
                None => return Err("unterminated object".to_string()),
            }
        }
        Ok(Json::Object(entries))
    }

    fn array(&mut self) -> Result<Json, String> {
        let mut items = Vec::new();
        self.skip_ws();
        if self.peek() == Some(']') {
            self.pos += 1;
            return Ok(Json::Array(items));
        }
        loop {
            items.push(self.value()?);
            self.skip_ws();
            match self.bump() {
                Some(',') => continue,
                Some(']') => break,
                Some(c) => {
                    return Err(format!(
                        "expected ',' or ']', found '{c}' at offset {}",
                        self.pos - 1
                    ))
                }
                None => return Err("unterminated array".to_string()),
            }
        }
        Ok(Json::Array(items))
    }

    fn string(&mut self) -> Result<String, String> {
        // Reuse the string parser from the tokenizer module.
        let (s, next) = crate::tokenizer::parse_json_string(self.chars, self.pos)?;
        self.pos = next;
        Ok(s)
    }

    fn number(&mut self) -> Result<Json, String> {
        let start = self.pos;
        while matches!(self.peek(), Some(c) if c.is_ascii_digit() || matches!(c, '.' | 'e' | 'E' | '+' | '-'))
        {
            self.pos += 1;
        }
        let text: String = self.chars[start..self.pos].iter().collect();
        text.parse::<f64>()
            .map(Json::Number)
            .map_err(|e| format!("invalid number {text:?}: {e}"))
    }

    fn literal(&mut self, word: &str) -> Result<(), String> {
        for expected in word.chars() {
            if self.bump() != Some(expected) {
                return Err(format!(
                    "expected {word:?} at offset {}",
                    self.pos.saturating_sub(1)
                ));
            }
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::Record;
    use std::net::{Shutdown, SocketAddr};

    fn tiny_index(with_texts: bool) -> Arc<Index> {
        let records = vec![
            Record {
                id: "doc-1".to_string(),
                vector: vec![1.0, 0.0],
            },
            Record {
                id: "doc-2".to_string(),
                vector: vec![0.0, 1.0],
            },
        ];
        let texts = if with_texts {
            vec![
                ("doc-1".to_string(), "rust memory safety".to_string()),
                ("doc-2".to_string(), "cooking pasta".to_string()),
            ]
        } else {
            Vec::new()
        };
        Arc::new(Index {
            dim: 2,
            records,
            texts,
        })
    }

    /// Starts a server on an ephemeral port and returns its address.
    fn start(index: Arc<Index>) -> SocketAddr {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        std::thread::spawn(move || {
            let _ = accept_loop(listener, index);
        });
        addr
    }

    fn raw_request(addr: SocketAddr, request: &[u8]) -> (u16, String) {
        let mut stream = TcpStream::connect(addr).unwrap();
        stream
            .set_read_timeout(Some(Duration::from_secs(10)))
            .unwrap();
        stream.write_all(request).unwrap();
        stream.shutdown(Shutdown::Write).ok();
        let mut response = String::new();
        stream.read_to_string(&mut response).unwrap();
        parse_response(&response)
    }

    fn request(addr: SocketAddr, method: &str, path: &str, body: Option<&str>) -> (u16, String) {
        let mut req = format!("{method} {path} HTTP/1.1\r\nHost: test\r\n");
        if let Some(body) = body {
            req.push_str(&format!(
                "Content-Type: application/json\r\nContent-Length: {}\r\n",
                body.len()
            ));
        }
        req.push_str("\r\n");
        if let Some(body) = body {
            req.push_str(body);
        }
        raw_request(addr, req.as_bytes())
    }

    fn parse_response(response: &str) -> (u16, String) {
        let (head, body) = response
            .split_once("\r\n\r\n")
            .expect("response missing header separator");
        assert!(
            head.contains("Content-Type: application/json"),
            "missing JSON content type: {head}"
        );
        let status = head
            .lines()
            .next()
            .unwrap()
            .split_whitespace()
            .nth(1)
            .unwrap()
            .parse()
            .unwrap();
        (status, body.to_string())
    }

    fn parse(body: &str) -> Json {
        Json::parse(body).unwrap_or_else(|e| panic!("invalid JSON {body:?}: {e}"))
    }

    fn error_message(body: &str) -> String {
        parse(body)
            .get("error")
            .expect("missing error field")
            .as_str()
            .expect("error is not a string")
            .to_string()
    }

    fn ids(body: &str) -> Vec<String> {
        match parse(body) {
            Json::Array(items) => items
                .iter()
                .map(|item| {
                    item.get("id")
                        .expect("missing id")
                        .as_str()
                        .expect("id is not a string")
                        .to_string()
                })
                .collect(),
            other => panic!("expected an array, got {}", other.kind()),
        }
    }

    #[test]
    fn healthz_endpoint() {
        let addr = start(tiny_index(false));
        let (status, body) = request(addr, "GET", "/healthz", None);
        assert_eq!(status, 200);
        assert_eq!(body, "{\"status\":\"ok\"}");
    }

    #[test]
    fn query_endpoint_returns_cosine_topk() {
        let addr = start(tiny_index(false));
        let (status, body) = request(
            addr,
            "POST",
            "/query",
            Some(r#"{"vector":[1.0,0.0],"top":1}"#),
        );
        assert_eq!(status, 200);
        assert_eq!(ids(&body), vec!["doc-1"]);
        match parse(&body) {
            Json::Array(items) => match items[0].get("score") {
                Some(Json::Number(n)) => assert!((*n - 1.0).abs() < 1e-6),
                other => panic!("missing score: {other:?}"),
            },
            other => panic!("expected an array, got {}", other.kind()),
        }

        // Wrong vector dimension is a 400, not a panic.
        let (status, body) = request(addr, "POST", "/query", Some(r#"{"vector":[1.0]}"#));
        assert_eq!(status, 400);
        assert!(error_message(&body).contains("dimension"));
    }

    #[test]
    fn search_without_texts_is_bad_request() {
        let addr = start(tiny_index(false));
        let (status, body) = request(addr, "POST", "/search", Some(r#"{"text":"rust"}"#));
        assert_eq!(status, 400);
        assert!(error_message(&body).contains("no texts"));
    }

    #[test]
    fn search_with_texts_returns_bm25() {
        let addr = start(tiny_index(true));
        let (status, body) = request(addr, "POST", "/search", Some(r#"{"text":"pasta"}"#));
        assert_eq!(status, 200);
        assert_eq!(ids(&body), vec!["doc-2"]);
    }

    #[test]
    fn hybrid_endpoint_fuses_rankings() {
        let addr = start(tiny_index(true));
        let (status, body) = request(
            addr,
            "POST",
            "/hybrid",
            Some(r#"{"vector":[1.0,0.0],"text":"pasta","top":5,"rrf_k":60}"#),
        );
        assert_eq!(status, 200);
        let ranked = ids(&body);
        assert_eq!(ranked.len(), 2);
        // doc-2 appears in both rankings, so RRF puts it first.
        assert_eq!(ranked, vec!["doc-2", "doc-1"]);
    }

    #[test]
    fn malformed_json_is_bad_request() {
        let addr = start(tiny_index(false));
        let (status, body) = request(addr, "POST", "/query", Some("{not json"));
        assert_eq!(status, 400);
        assert!(error_message(&body).contains("invalid JSON"));
    }

    #[test]
    fn unknown_path_is_404_and_wrong_method_is_405() {
        let addr = start(tiny_index(false));
        let (status, body) = request(addr, "GET", "/nope", None);
        assert_eq!(status, 404);
        assert_eq!(error_message(&body), "not found");

        let (status, _) = request(addr, "GET", "/query", None);
        assert_eq!(status, 405);
    }

    #[test]
    fn oversized_body_is_413_and_server_survives() {
        let addr = start(tiny_index(false));
        // Announce a body over the cap without sending it: the server must
        // reject on the headers alone.
        let req = format!(
            "POST /query HTTP/1.1\r\nHost: test\r\nContent-Length: {}\r\n\r\n",
            MAX_REQUEST_BYTES + 1
        );
        let (status, body) = raw_request(addr, req.as_bytes());
        assert_eq!(status, 413);
        assert!(error_message(&body).contains("1 MiB"));

        let (status, _) = request(addr, "GET", "/healthz", None);
        assert_eq!(status, 200);
    }

    #[test]
    fn json_parser_handles_requests_and_rejects_garbage() {
        let value =
            Json::parse(r#"{"vector":[0.1,-2,3e2],"text":"a\"b","top":5,"ok":true}"#).unwrap();
        assert_eq!(value.get("text").unwrap().as_str().unwrap(), "a\"b");
        assert_eq!(
            value.get("vector").unwrap().as_f32_array().unwrap(),
            vec![0.1, -2.0, 300.0]
        );
        assert_eq!(value.get("top").unwrap().as_usize().unwrap(), 5);
        assert!(Json::parse("[1,2,").is_err());
        assert!(Json::parse("{} trailing").is_err());
        assert!(Json::parse(&"[".repeat(MAX_JSON_DEPTH + 1)).is_err());
        assert!(Json::parse("").is_err());
    }
}
