// The native measurement of labelize 1.13.0 for render-zpl (devkit README, bench/native.yaml): the render cases of
// language zpl from tests/cases/render.json, each drawn as data/labelize/src/lib.rs draws it, timed in process with a
// counting allocator. Prints `value <ns/value> <cpu-ns/value> <B/value>` per sample, `mem <bytes>` when
// GEARBENCH_MEM=1, and `cases <passed>/<total>` (pages and their sizes as the case gives them).
use std::alloc::{GlobalAlloc, Layout, System};
use std::sync::atomic::{AtomicI64, AtomicU64, Ordering};
use std::time::Instant;

use base64::Engine;
use labelize::{DrawerOptions, Renderer, ZplParseOptions, ZplParser};

struct Counting;

static ALLOCATED: AtomicU64 = AtomicU64::new(0);
static LIVE: AtomicI64 = AtomicI64::new(0);

unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, l: Layout) -> *mut u8 {
        ALLOCATED.fetch_add(l.size() as u64, Ordering::Relaxed);
        LIVE.fetch_add(l.size() as i64, Ordering::Relaxed);
        unsafe { System.alloc(l) }
    }
    unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
        LIVE.fetch_sub(l.size() as i64, Ordering::Relaxed);
        unsafe { System.dealloc(p, l) }
    }
}

#[global_allocator]
static GLOBAL: Counting = Counting;

struct Case {
    data: Vec<u8>,
    dpmm: i32,
    width: u32,
    height: u32,
    pages: Option<Vec<(u32, u32)>>,
}

fn cpu_ns() -> u64 {
    let mut ru: libc::rusage = unsafe { std::mem::zeroed() };
    unsafe { libc::getrusage(libc::RUSAGE_SELF, &mut ru) };
    let t = |tv: libc::timeval| tv.tv_sec as u64 * 1_000_000_000 + tv.tv_usec as u64 * 1000;
    t(ru.ru_utime) + t(ru.ru_stime)
}

fn render(c: &Case) -> Option<Vec<(u32, u32)>> {
    let data: Vec<u8> = String::from_utf8_lossy(&c.data).replace("^PQ", "^FX").into_bytes();
    let options = ZplParseOptions { use_declared_dimensions: true, max_labels: Some(100), require_complete_formats: false };
    let labels = ZplParser::with_dpmm(c.dpmm).parse_with_options(&data, options).ok()?;
    if labels.is_empty() {
        return None;
    }
    let renderer = Renderer::new();
    let mut sizes = Vec::new();
    for label in &labels {
        let o = DrawerOptions {
            label_width_mm: label.label_width_mm.unwrap_or(c.width as f64 / c.dpmm as f64),
            label_height_mm: label.label_height_mm.unwrap_or(c.height as f64 / c.dpmm as f64),
            dpmm: c.dpmm,
            enable_inverted_labels: true,
            antialias: false,
        };
        let mut png = Vec::new();
        renderer.draw_label_as_png(label, &mut png, o).ok()?;
        sizes.push((u32::from_be_bytes(png[16..20].try_into().ok()?), u32::from_be_bytes(png[20..24].try_into().ok()?)));
    }
    Some(sizes)
}

fn main() {
    let text = std::fs::read_to_string("../../tests/cases/render.json").expect("tests/cases/render.json");
    let file: serde_json::Value = serde_json::from_str(&text).expect("render.json");
    let mut cases = Vec::new();
    for c in file["cases"].as_array().expect("cases") {
        let p = &c["params"];
        if p["language"] != "zpl" {
            continue;
        }
        let dpi = p["dpi"].as_u64().unwrap_or(203) as u32;
        let dpmm = match dpi { 300 => 12, 600 => 24, _ => 8 };
        let data = base64::engine::general_purpose::STANDARD.decode(c["value"].as_str().unwrap_or("")).unwrap_or_default();
        let pages = c["valid"].as_bool().unwrap_or(false).then(|| {
            c["pages"].as_array().unwrap().iter().map(|p| (p["width"].as_u64().unwrap() as u32, p["height"].as_u64().unwrap() as u32)).collect()
        });
        cases.push(Case {
            data,
            dpmm,
            width: p["width"].as_u64().map(|v| v as u32).unwrap_or(dpi * 4),
            height: p["height"].as_u64().map(|v| v as u32).unwrap_or(dpi * 6),
            pages,
        });
    }
    let passed = cases.iter().filter(|c| render(c) == c.pages).count();
    let count: usize = std::env::var("GEARBENCH_COUNT").ok().and_then(|v| v.parse().ok()).unwrap_or(5);
    if std::env::var("GEARBENCH_MEM").as_deref() == Ok("1") {
        let before = LIVE.load(Ordering::Relaxed);
        for _ in 0..20 {
            for c in &cases {
                std::hint::black_box(render(c));
            }
        }
        println!("mem {}", LIVE.load(Ordering::Relaxed) - before);
    }
    let n = cases.len() as u64;
    let reps: u64 = 20;
    for _ in 0..count {
        let a0 = ALLOCATED.load(Ordering::Relaxed);
        let c0 = cpu_ns();
        let t0 = Instant::now();
        for _ in 0..reps {
            for c in &cases {
                std::hint::black_box(render(c));
            }
        }
        let ns = t0.elapsed().as_nanos() as u64;
        let cpu = cpu_ns() - c0;
        let b = ALLOCATED.load(Ordering::Relaxed) - a0;
        println!("value {} {} {}", ns / (reps * n), cpu / (reps * n), b / (reps * n));
    }
    println!("cases {}/{}", passed, cases.len());
}
