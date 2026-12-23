// arus-index: flat vector index with cosine search, an optional text corpus,
// BM25 text search and hybrid RRF retrieval.
// Stdlib-only on purpose: builds offline and is easy to audit.
mod chunk;
mod server;
mod tokenizer;
use std::cmp::Ordering;
use std::collections::{HashMap, HashSet};
use std::env;
use std::fs::File;
use std::io::{BufRead, BufReader, BufWriter, Read, Write};
use std::path::Path;

const MAGIC_V1: &[u8; 8] = b"ARUSIDX1";
const MAGIC_V2: &[u8; 8] = b"ARUSIDX2";
const BM25_K1: f32 = 1.5;
const BM25_B: f32 = 0.75;
const RRF_K: usize = 60;

struct Record {
    id: String,
    vector: Vec<f32>,
}

struct Index {
    dim: usize,
    records: Vec<Record>,
    texts: Vec<(String, String)>,
}

fn usage() -> ! {
    eprintln!(
        "arus-index - flat vector index with text search (cosine, BM25, RRF)

Usage:
  arus-index build --input <records.csv> --output <index.arus> [--texts <texts.tsv>]
  arus-index query --index <index.arus> --vector \"0.1,0.2,0.3\" [--top 5]
  arus-index search --index <index.arus> --text \"query terms\" [--top 5]
  arus-index hybrid --index <index.arus> --vector \"0.1,0.2,0.3\" --text \"query terms\" [--top 5] [--rrf-k 60]
  arus-index mmr --index <index.arus> --vector \"0.1,0.2\" [--top 5] [--lambda 0.5] [--candidates 20]
  arus-index chunk --input <file.md> [--max-tokens 400] [--overlap-tokens 40]
  arus-index tokens --input <file.txt> [--vocab vocab.json --merges merges.txt]
  arus-index serve --index <index.arus> [--addr 127.0.0.1:7700]
  arus-index bench [--dim 256] [--count 10000] [--top 10] [--queries 20]

Input format, one record per line:
  <id>,<v1>,<v2>,...
Optional text corpus (TSV), one text per line:
  <id>\t<text>"
    );
    std::process::exit(1)
}

fn arg_value(args: &[String], name: &str) -> Option<String> {
    args.iter()
        .position(|a| a == name)
        .and_then(|i| args.get(i + 1))
        .cloned()
}

fn parse_top(args: &[String]) -> usize {
    arg_value(args, "--top")
        .and_then(|t| t.parse::<usize>().ok())
        .unwrap_or(5)
}

fn io_err(e: std::io::Error) -> String {
    e.to_string()
}

fn parse_vector(s: &str) -> Result<Vec<f32>, String> {
    s.split(',')
        .map(|p| {
            p.trim()
                .parse::<f32>()
                .map_err(|e| format!("invalid number {:?}: {e}", p.trim()))
        })
        .collect()
}

fn read_texts(path: &Path) -> Result<Vec<(String, String)>, String> {
    let file = File::open(path).map_err(|e| format!("cannot open {}: {e}", path.display()))?;
    let reader = BufReader::new(file);
    let mut texts = Vec::new();
    for (n, line) in reader.lines().enumerate() {
        let line = line.map_err(|e| format!("read error at line {}: {e}", n + 1))?;
        if line.trim().is_empty() {
            continue;
        }
        let (id, text) = line
            .split_once('\t')
            .ok_or_else(|| format!("line {}: expected <id>\\t<text>", n + 1))?;
        texts.push((id.trim().to_string(), text.to_string()));
    }
    Ok(texts)
}

fn build(input: &Path, output: &Path, texts_path: Option<&Path>) -> Result<(), String> {
    let file = File::open(input).map_err(|e| format!("cannot open {}: {e}", input.display()))?;
    let reader = BufReader::new(file);
    let mut records: Vec<Record> = Vec::new();
    let mut dim: Option<usize> = None;

    for (n, line) in reader.lines().enumerate() {
        let line = line.map_err(|e| format!("read error at line {}: {e}", n + 1))?;
        let line = line.trim();
        if line.is_empty() {
            continue;
        }
        let (id, rest) = line
            .split_once(',')
            .ok_or_else(|| format!("line {}: expected <id>,<v1>,<v2>,...", n + 1))?;
        let vector = parse_vector(rest).map_err(|e| format!("line {}: {e}", n + 1))?;
        if vector.is_empty() {
            return Err(format!("line {}: empty vector", n + 1));
        }
        match dim {
            Some(d) if d != vector.len() => {
                return Err(format!("line {}: dimension {} != {d}", n + 1, vector.len()))
            }
            None => dim = Some(vector.len()),
            _ => {}
        }
        records.push(Record {
            id: id.trim().to_string(),
            vector,
        });
    }

    let dim = dim.ok_or("input contained no records")?;

    // Keep only texts whose id exists in the vector records, one text per id.
    let texts = match texts_path {
        Some(path) => {
            let ids: HashSet<&str> = records.iter().map(|r| r.id.as_str()).collect();
            let mut seen: HashSet<String> = HashSet::new();
            let mut texts = Vec::new();
            for (id, text) in read_texts(path)? {
                if ids.contains(id.as_str()) && seen.insert(id.clone()) {
                    texts.push((id, text));
                }
            }
            texts
        }
        None => Vec::new(),
    };

    let out =
        File::create(output).map_err(|e| format!("cannot create {}: {e}", output.display()))?;
    let mut w = BufWriter::new(out);
    let magic = if texts_path.is_some() {
        MAGIC_V2
    } else {
        MAGIC_V1
    };
    w.write_all(magic).map_err(io_err)?;
    w.write_all(&(dim as u32).to_le_bytes()).map_err(io_err)?;
    w.write_all(&(records.len() as u32).to_le_bytes())
        .map_err(io_err)?;
    for r in &records {
        w.write_all(&(r.id.len() as u32).to_le_bytes())
            .map_err(io_err)?;
        w.write_all(r.id.as_bytes()).map_err(io_err)?;
        for v in &r.vector {
            w.write_all(&v.to_le_bytes()).map_err(io_err)?;
        }
    }
    if texts_path.is_some() {
        w.write_all(&(texts.len() as u32).to_le_bytes())
            .map_err(io_err)?;
        for (id, text) in &texts {
            w.write_all(&(id.len() as u32).to_le_bytes())
                .map_err(io_err)?;
            w.write_all(id.as_bytes()).map_err(io_err)?;
            w.write_all(&(text.len() as u32).to_le_bytes())
                .map_err(io_err)?;
            w.write_all(text.as_bytes()).map_err(io_err)?;
        }
    }
    w.flush().map_err(io_err)?;

    if texts_path.is_some() {
        println!(
            "built {} with {} records, dimension {}, {} texts",
            output.display(),
            records.len(),
            dim,
            texts.len()
        );
    } else {
        println!(
            "built {} with {} records, dimension {}",
            output.display(),
            records.len(),
            dim
        );
    }
    Ok(())
}

fn read_u32<R: Read>(r: &mut R) -> Result<u32, String> {
    let mut b = [0u8; 4];
    r.read_exact(&mut b).map_err(io_err)?;
    Ok(u32::from_le_bytes(b))
}

fn read_f32<R: Read>(r: &mut R) -> Result<f32, String> {
    let mut b = [0u8; 4];
    r.read_exact(&mut b).map_err(io_err)?;
    Ok(f32::from_le_bytes(b))
}

fn read_string<R: Read>(r: &mut R) -> Result<String, String> {
    let len = read_u32(r)? as usize;
    let mut bytes = vec![0u8; len];
    r.read_exact(&mut bytes).map_err(io_err)?;
    String::from_utf8(bytes).map_err(|e| e.to_string())
}

fn load(index: &Path) -> Result<Index, String> {
    let mut f = File::open(index).map_err(|e| format!("cannot open {}: {e}", index.display()))?;
    let mut magic = [0u8; 8];
    f.read_exact(&mut magic).map_err(io_err)?;
    let has_texts = if &magic == MAGIC_V1 {
        false
    } else if &magic == MAGIC_V2 {
        true
    } else {
        return Err(format!("{} is not an arus index file", index.display()));
    };
    let dim = read_u32(&mut f)? as usize;
    let count = read_u32(&mut f)? as usize;
    let mut records = Vec::with_capacity(count);
    for _ in 0..count {
        let id = read_string(&mut f)?;
        let mut vector = Vec::with_capacity(dim);
        for _ in 0..dim {
            vector.push(read_f32(&mut f)?);
        }
        records.push(Record { id, vector });
    }
    let mut texts = Vec::new();
    if has_texts {
        let text_count = read_u32(&mut f)? as usize;
        texts.reserve(text_count);
        for _ in 0..text_count {
            let id = read_string(&mut f)?;
            let text = read_string(&mut f)?;
            texts.push((id, text));
        }
    }
    Ok(Index {
        dim,
        records,
        texts,
    })
}

fn cosine(a: &[f32], b: &[f32]) -> f32 {
    let mut dot = 0.0f32;
    let mut na = 0.0f32;
    let mut nb = 0.0f32;
    for (x, y) in a.iter().zip(b.iter()) {
        dot += x * y;
        na += x * x;
        nb += y * y;
    }
    if na == 0.0 || nb == 0.0 {
        0.0
    } else {
        dot / (na.sqrt() * nb.sqrt())
    }
}

struct Scored {
    score: f32,
    id: String,
}

impl PartialEq for Scored {
    fn eq(&self, other: &Self) -> bool {
        self.score == other.score
    }
}
impl Eq for Scored {}
impl PartialOrd for Scored {
    fn partial_cmp(&self, other: &Self) -> Option<Ordering> {
        Some(self.cmp(other))
    }
}
impl Ord for Scored {
    fn cmp(&self, other: &Self) -> Ordering {
        self.score.total_cmp(&other.score)
    }
}

fn sort_scored(scored: &mut [Scored]) {
    scored.sort_by(|a, b| b.score.total_cmp(&a.score).then_with(|| a.id.cmp(&b.id)));
}

fn print_scored(scored: &[Scored], top: usize) {
    for s in scored.iter().take(top) {
        println!("{:.4}\t{}", s.score, s.id);
    }
}

fn cosine_ranking(q: &[f32], records: &[Record]) -> Vec<Scored> {
    let mut scored: Vec<Scored> = records
        .iter()
        .map(|r| Scored {
            score: cosine(q, &r.vector),
            id: r.id.clone(),
        })
        .collect();
    sort_scored(&mut scored);
    scored
}

fn cosine_query(idx: &Index, q: &[f32]) -> Result<Vec<Scored>, String> {
    if q.len() != idx.dim {
        return Err(format!(
            "query dimension {} != index dimension {}",
            q.len(),
            idx.dim
        ));
    }
    Ok(cosine_ranking(q, &idx.records))
}

fn query(index: &Path, vector: &str, top: usize) -> Result<(), String> {
    let q = parse_vector(vector)?;
    let idx = load(index)?;
    let ranked = cosine_query(&idx, &q)?;
    print_scored(&ranked, top);
    Ok(())
}

/// Maximal Marginal Relevance: re-ranks a cosine candidate pool to balance
/// relevance (lambda) against redundancy with already selected results.
fn mmr_select(
    idx: &Index,
    query: &[f32],
    top: usize,
    lambda: f32,
    candidates: usize,
) -> Vec<Scored> {
    let mut pool: Vec<(f32, usize)> = idx
        .records
        .iter()
        .enumerate()
        .map(|(i, record)| (cosine(query, &record.vector), i))
        .collect();
    pool.sort_by(|a, b| b.0.total_cmp(&a.0));
    pool.truncate(candidates.max(top));

    let mut selected: Vec<usize> = Vec::new();
    while selected.len() < top && !pool.is_empty() {
        let mut best: Option<(f32, usize)> = None;
        for (position, (query_similarity, candidate)) in pool.iter().enumerate() {
            let max_similarity = selected
                .iter()
                .map(|chosen| {
                    cosine(
                        &idx.records[*candidate].vector,
                        &idx.records[*chosen].vector,
                    )
                })
                .fold(0.0f32, f32::max);
            let score = lambda * query_similarity - (1.0 - lambda) * max_similarity;
            if best.map_or(true, |(best_score, _)| score > best_score) {
                best = Some((score, position));
            }
        }
        match best {
            Some((_, position)) => {
                let (_, chosen) = pool.remove(position);
                selected.push(chosen);
            }
            None => break,
        }
    }

    selected
        .into_iter()
        .map(|i| Scored {
            score: cosine(query, &idx.records[i].vector),
            id: idx.records[i].id.clone(),
        })
        .collect()
}

fn mmr(
    index: &Path,
    vector: &str,
    top: usize,
    lambda: f32,
    candidates: usize,
) -> Result<(), String> {
    if !(0.0..=1.0).contains(&lambda) {
        return Err("--lambda must be between 0 and 1".to_string());
    }
    let q = parse_vector(vector)?;
    let idx = load(index)?;
    if q.len() != idx.dim {
        return Err(format!(
            "query dimension {} != index dimension {}",
            q.len(),
            idx.dim
        ));
    }
    let ranked = mmr_select(&idx, &q, top, lambda, candidates);
    print_scored(&ranked, top);
    Ok(())
}

#[cfg(test)]
mod mmr_tests {
    use super::*;

    #[test]
    fn mmr_prefers_diverse_results() {
        let idx = Index {
            dim: 2,
            records: vec![
                Record {
                    id: "d1".into(),
                    vector: vec![1.0, 0.0],
                },
                Record {
                    id: "d2".into(),
                    vector: vec![0.999, 0.001],
                },
                Record {
                    id: "d3".into(),
                    vector: vec![0.6, 0.8],
                },
            ],
            texts: Vec::new(),
        };
        let query = vec![1.0, 0.0];

        // lambda = 1 is plain relevance ordering.
        let pure = mmr_select(&idx, &query, 2, 1.0, 3);
        let pure_ids: Vec<&str> = pure.iter().map(|s| s.id.as_str()).collect();
        assert_eq!(pure_ids, vec!["d1", "d2"]);

        // lambda = 0.3 trades some relevance for diversity.
        let diverse = mmr_select(&idx, &query, 2, 0.3, 3);
        let diverse_ids: Vec<&str> = diverse.iter().map(|s| s.id.as_str()).collect();
        assert_eq!(diverse_ids, vec!["d1", "d3"]);
    }
}

fn tokenize(text: &str) -> Vec<String> {
    let lower = text.to_lowercase();
    lower
        .split(|c: char| !c.is_alphanumeric())
        .filter(|t| !t.is_empty())
        .map(str::to_string)
        .collect()
}

struct Bm25Doc {
    id: String,
    len: usize,
    tf: HashMap<String, usize>,
}

fn bm25_scores(texts: &[(String, String)], query: &str) -> Vec<Scored> {
    if texts.is_empty() {
        return Vec::new();
    }
    let docs: Vec<Bm25Doc> = texts
        .iter()
        .map(|(id, text)| {
            let tokens = tokenize(text);
            let mut tf: HashMap<String, usize> = HashMap::new();
            for token in &tokens {
                *tf.entry(token.clone()).or_insert(0) += 1;
            }
            Bm25Doc {
                id: id.clone(),
                len: tokens.len(),
                tf,
            }
        })
        .collect();
    let n = docs.len() as f32;
    let avgdl = docs.iter().map(|d| d.len).sum::<usize>() as f32 / n;
    if avgdl == 0.0 {
        return Vec::new();
    }

    let query_tokens = tokenize(query);
    let mut terms: Vec<&str> = Vec::new();
    for term in &query_tokens {
        if !terms.contains(&term.as_str()) {
            terms.push(term.as_str());
        }
    }
    let mut idf: HashMap<&str, f32> = HashMap::new();
    for term in &terms {
        let df = docs.iter().filter(|d| d.tf.contains_key(*term)).count() as f32;
        idf.insert(*term, (1.0 + (n - df + 0.5) / (df + 0.5)).ln());
    }

    let mut scored = Vec::new();
    for doc in &docs {
        let mut score = 0.0f32;
        for term in &terms {
            let f = doc.tf.get(*term).copied().unwrap_or(0) as f32;
            if f == 0.0 {
                continue;
            }
            let dl = doc.len as f32;
            let denom = f + BM25_K1 * (1.0 - BM25_B + BM25_B * dl / avgdl);
            score += idf.get(*term).copied().unwrap_or(0.0) * f * (BM25_K1 + 1.0) / denom;
        }
        if score > 0.0 {
            scored.push(Scored {
                score,
                id: doc.id.clone(),
            });
        }
    }
    sort_scored(&mut scored);
    scored
}

fn text_query(idx: &Index, text: &str) -> Result<Vec<Scored>, String> {
    if idx.texts.is_empty() {
        return Err("index contains no texts; rebuild it with --texts <file.tsv>".to_string());
    }
    Ok(bm25_scores(&idx.texts, text))
}

fn search(index: &Path, text: &str, top: usize) -> Result<(), String> {
    let idx = load(index)?;
    let scored = text_query(&idx, text)?;
    print_scored(&scored, top);
    Ok(())
}

fn rrf_fuse(rankings: &[Vec<String>], k: usize) -> Vec<Scored> {
    let mut scores: HashMap<String, f64> = HashMap::new();
    for ranking in rankings {
        for (i, id) in ranking.iter().enumerate() {
            *scores.entry(id.clone()).or_insert(0.0) += 1.0 / (k + i + 1) as f64;
        }
    }
    let mut fused: Vec<Scored> = scores
        .into_iter()
        .map(|(id, score)| Scored {
            score: score as f32,
            id,
        })
        .collect();
    sort_scored(&mut fused);
    fused
}

fn hybrid_query(idx: &Index, q: &[f32], text: &str, rrf_k: usize) -> Result<Vec<Scored>, String> {
    let by_vector: Vec<String> = cosine_query(idx, q)?.into_iter().map(|s| s.id).collect();
    let by_text: Vec<String> = text_query(idx, text)?.into_iter().map(|s| s.id).collect();
    Ok(rrf_fuse(&[by_vector, by_text], rrf_k))
}

fn hybrid(index: &Path, vector: &str, text: &str, top: usize, rrf_k: usize) -> Result<(), String> {
    let q = parse_vector(vector)?;
    let idx = load(index)?;
    let fused = hybrid_query(&idx, &q, text, rrf_k)?;
    print_scored(&fused, top);
    Ok(())
}

fn chunk_command(input: &Path, max_tokens: usize, overlap_tokens: usize) -> Result<(), String> {
    let text = std::fs::read_to_string(input)
        .map_err(|e| format!("cannot read {}: {e}", input.display()))?;
    let chunks = chunk::chunk_text(&text, max_tokens, overlap_tokens);
    for (i, c) in chunks.iter().enumerate() {
        let escaped = c.replace('\r', "").replace('\n', "\\n");
        println!("chunk-{:04}\t{}", i + 1, escaped);
    }
    Ok(())
}

fn bench_command(dim: usize, count: usize, top: usize, queries: usize) -> Result<(), String> {
    if dim == 0 || count == 0 || queries == 0 {
        return Err("dim, count and queries must be greater than 0".into());
    }
    // Deterministic pseudo-random data (LCG) so runs are comparable.
    let mut seed: u64 = 42;
    let mut next = || {
        seed = seed
            .wrapping_mul(6364136223846793005)
            .wrapping_add(1442695040888963407);
        ((seed >> 33) as f32) / ((1u64 << 31) as f32)
    };
    let mut records: Vec<Vec<f32>> = Vec::with_capacity(count);
    for _ in 0..count {
        let mut v = Vec::with_capacity(dim);
        for _ in 0..dim {
            v.push(next());
        }
        records.push(v);
    }
    let mut query = Vec::with_capacity(dim);
    for _ in 0..dim {
        query.push(next());
    }

    let mut timings: Vec<f64> = Vec::with_capacity(queries);
    for _ in 0..queries {
        let start = std::time::Instant::now();
        let mut scored: Vec<(f32, usize)> = records
            .iter()
            .enumerate()
            .map(|(i, r)| (cosine(&query, r), i))
            .collect();
        scored.sort_by(|a, b| b.0.total_cmp(&a.0));
        let _topk = &scored[..top.min(scored.len())];
        timings.push(start.elapsed().as_secs_f64() * 1000.0);
    }
    timings.sort_by(|a, b| a.partial_cmp(b).unwrap_or(Ordering::Equal));
    let percentile = |p: f64| timings[((timings.len() as f64 * p) as usize).min(timings.len() - 1)];
    let avg: f64 = timings.iter().sum::<f64>() / timings.len() as f64;
    println!("vectors: {count}, dim: {dim}, top: {top}, queries: {queries}");
    println!(
        "avg: {avg:.3} ms  p50: {:.3} ms  p95: {:.3} ms  min: {:.3} ms  max: {:.3} ms",
        percentile(0.5),
        percentile(0.95),
        timings[0],
        timings[timings.len() - 1]
    );
    Ok(())
}

fn tokens_command(input: &Path, vocab: Option<&Path>, merges: Option<&Path>) -> Result<(), String> {
    let text = std::fs::read_to_string(input)
        .map_err(|e| format!("cannot read {}: {e}", input.display()))?;
    match (vocab, merges) {
        (Some(vocab_path), Some(merges_path)) => {
            let vocab_text = std::fs::read_to_string(vocab_path)
                .map_err(|e| format!("cannot read {}: {e}", vocab_path.display()))?;
            let merges_text = std::fs::read_to_string(merges_path)
                .map_err(|e| format!("cannot read {}: {e}", merges_path.display()))?;
            let bpe = tokenizer::BpeTokenizer::new(
                tokenizer::parse_vocab_json(&vocab_text)?,
                tokenizer::parse_merges(&merges_text),
            );
            println!("{}", bpe.count_tokens(&text));
        }
        _ => {
            println!("{}", chunk::approx_tokens(&text));
        }
    }
    Ok(())
}

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        usage();
    }
    let result = match args[1].as_str() {
        "build" => {
            let input = arg_value(&args, "--input").unwrap_or_else(|| usage());
            let output = arg_value(&args, "--output").unwrap_or_else(|| usage());
            let texts = arg_value(&args, "--texts");
            build(
                Path::new(&input),
                Path::new(&output),
                texts.as_deref().map(Path::new),
            )
        }
        "query" => {
            let index = arg_value(&args, "--index").unwrap_or_else(|| usage());
            let vector = arg_value(&args, "--vector").unwrap_or_else(|| usage());
            query(Path::new(&index), &vector, parse_top(&args))
        }
        "search" => {
            let index = arg_value(&args, "--index").unwrap_or_else(|| usage());
            let text = arg_value(&args, "--text").unwrap_or_else(|| usage());
            search(Path::new(&index), &text, parse_top(&args))
        }
        "hybrid" => {
            let index = arg_value(&args, "--index").unwrap_or_else(|| usage());
            let vector = arg_value(&args, "--vector").unwrap_or_else(|| usage());
            let text = arg_value(&args, "--text").unwrap_or_else(|| usage());
            let rrf_k = arg_value(&args, "--rrf-k")
                .and_then(|k| k.parse::<usize>().ok())
                .unwrap_or(RRF_K);
            hybrid(Path::new(&index), &vector, &text, parse_top(&args), rrf_k)
        }
        "mmr" => {
            let index = arg_value(&args, "--index").unwrap_or_else(|| usage());
            let vector = arg_value(&args, "--vector").unwrap_or_else(|| usage());
            let lambda = arg_value(&args, "--lambda")
                .and_then(|v| v.parse().ok())
                .unwrap_or(0.5f32);
            let candidates = arg_value(&args, "--candidates")
                .and_then(|v| v.parse().ok())
                .unwrap_or(20);
            mmr(
                Path::new(&index),
                &vector,
                parse_top(&args),
                lambda,
                candidates,
            )
        }
        "serve" => {
            let index = arg_value(&args, "--index").unwrap_or_else(|| usage());
            let addr =
                arg_value(&args, "--addr").unwrap_or_else(|| server::DEFAULT_ADDR.to_string());
            server::serve(Path::new(&index), &addr)
        }
        "chunk" => {
            let input = arg_value(&args, "--input").unwrap_or_else(|| usage());
            let max_tokens = arg_value(&args, "--max-tokens")
                .and_then(|v| v.parse::<usize>().ok())
                .unwrap_or(400);
            let overlap_tokens = arg_value(&args, "--overlap-tokens")
                .and_then(|v| v.parse::<usize>().ok())
                .unwrap_or(40);
            chunk_command(Path::new(&input), max_tokens, overlap_tokens)
        }
        "bench" => {
            let dim = arg_value(&args, "--dim")
                .and_then(|v| v.parse().ok())
                .unwrap_or(256);
            let count = arg_value(&args, "--count")
                .and_then(|v| v.parse().ok())
                .unwrap_or(10000);
            let queries = arg_value(&args, "--queries")
                .and_then(|v| v.parse().ok())
                .unwrap_or(20);
            bench_command(dim, count, parse_top(&args), queries)
        }
        "tokens" => {
            let input = arg_value(&args, "--input").unwrap_or_else(|| usage());
            let vocab = arg_value(&args, "--vocab").map(std::path::PathBuf::from);
            let merges = arg_value(&args, "--merges").map(std::path::PathBuf::from);
            tokens_command(Path::new(&input), vocab.as_deref(), merges.as_deref())
        }
        _ => usage(),
    };
    if let Err(e) = result {
        eprintln!("error: {e}");
        std::process::exit(1);
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;
    use std::path::PathBuf;
    use std::sync::atomic::{AtomicUsize, Ordering as AtomicOrdering};

    static TEMP_COUNTER: AtomicUsize = AtomicUsize::new(0);

    fn temp_path(name: &str) -> PathBuf {
        let n = TEMP_COUNTER.fetch_add(1, AtomicOrdering::SeqCst);
        std::env::temp_dir().join(format!(
            "arus-index-test-{}-{}-{name}",
            std::process::id(),
            n
        ))
    }

    #[test]
    fn cosine_similarity_basics() {
        let a = [1.0f32, 2.0, 3.0];
        assert!((cosine(&a, &a) - 1.0).abs() < 1e-6);
        assert!(cosine(&[1.0, 0.0], &[0.0, 1.0]).abs() < 1e-6);
        assert!((cosine(&[1.0, 0.0], &[-1.0, 0.0]) + 1.0).abs() < 1e-6);
        assert_eq!(cosine(&[0.0, 0.0], &[1.0, 2.0]), 0.0);
    }

    #[test]
    fn bm25_ranks_relevant_document_first() {
        let texts = vec![
            ("d1".to_string(), "rust ownership and borrowing".to_string()),
            (
                "d2".to_string(),
                "cooking pasta with tomato sauce".to_string(),
            ),
            (
                "d3".to_string(),
                "rust memory safety without garbage collection".to_string(),
            ),
        ];
        let ranked = bm25_scores(&texts, "rust memory");
        assert!(!ranked.is_empty());
        assert_eq!(ranked[0].id, "d3");

        let pasta = bm25_scores(&texts, "pasta");
        assert_eq!(pasta.len(), 1);
        assert_eq!(pasta[0].id, "d2");

        assert!(bm25_scores(&texts, "nonexistentterm").is_empty());
    }

    #[test]
    fn rrf_fusion_orders_by_combined_rank() {
        let by_vector = vec!["A".to_string(), "B".to_string(), "C".to_string()];
        let by_text = vec!["B".to_string(), "C".to_string(), "A".to_string()];
        let fused = rrf_fuse(&[by_vector, by_text], 60);
        let ids: Vec<&str> = fused.iter().map(|s| s.id.as_str()).collect();
        // B: 1/62 + 1/61 > A: 1/61 + 1/63 > C: 1/63 + 1/62
        assert_eq!(ids, vec!["B", "A", "C"]);

        let single = rrf_fuse(&[vec!["X".to_string()]], 60);
        assert_eq!(single.len(), 1);
        assert!((single[0].score - (1.0 / 61.0) as f32).abs() < 1e-6);
    }

    #[test]
    fn build_load_round_trip_with_texts() {
        let csv = temp_path("records.csv");
        let tsv = temp_path("texts.tsv");
        let index_v2 = temp_path("index-v2.arus");
        let index_v1 = temp_path("index-v1.arus");

        fs::write(&csv, "doc-1,1.0,0.0\ndoc-2,0.0,1.0\n").unwrap();
        fs::write(
            &tsv,
            "doc-1\trust language\ndoc-2\tcooking pasta\ndoc-9\torphan text\n",
        )
        .unwrap();

        build(&csv, &index_v2, Some(&tsv)).unwrap();
        let loaded = load(&index_v2).unwrap();
        assert_eq!(loaded.dim, 2);
        assert_eq!(loaded.records.len(), 2);
        assert_eq!(loaded.records[0].id, "doc-1");
        assert_eq!(loaded.records[1].vector, vec![0.0, 1.0]);
        assert_eq!(
            loaded.texts,
            vec![
                ("doc-1".to_string(), "rust language".to_string()),
                ("doc-2".to_string(), "cooking pasta".to_string()),
            ]
        );
        let raw_v2 = fs::read(&index_v2).unwrap();
        assert_eq!(&raw_v2[..8], &b"ARUSIDX2"[..]);

        build(&csv, &index_v1, None).unwrap();
        let loaded_v1 = load(&index_v1).unwrap();
        assert_eq!(loaded_v1.records.len(), 2);
        assert!(loaded_v1.texts.is_empty());
        let raw_v1 = fs::read(&index_v1).unwrap();
        assert_eq!(&raw_v1[..8], &b"ARUSIDX1"[..]);

        fs::remove_file(&csv).unwrap();
        fs::remove_file(&tsv).unwrap();
        fs::remove_file(&index_v2).unwrap();
        fs::remove_file(&index_v1).unwrap();
    }
}
