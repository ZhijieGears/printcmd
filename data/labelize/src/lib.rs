// The C ABI labelize.wasm exports to labelize/labelize.go (wasm32-wasip1 reactor, labelize 1.13.0):
// lz_alloc and lz_free manage buffers in linear memory; lz_render parses command data in one language and draws
// every label as a 1-bit PNG, leaving the pages in one buffer that lz_result and lz_result_len give.
use std::cell::RefCell;

use labelize::{DrawerOptions, Language, Renderer, ZplParseOptions, ZplParser, parse_labels};

const MAX_PAGES: usize = 100;

thread_local! {
    static RESULT: RefCell<Vec<u8>> = const { RefCell::new(Vec::new()) };
}

#[unsafe(no_mangle)]
pub extern "C" fn lz_alloc(len: u32) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len as usize);
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

#[unsafe(no_mangle)]
pub extern "C" fn lz_free(p: *mut u8, len: u32) {
    drop(unsafe { Vec::from_raw_parts(p, 0, len as usize) });
}

/// Renders the data: lang 0 ZPL, 1 EPL, 2 TSPL; dpmm the dots per millimetre; width and height the label size in
/// dots used when the data does not set it. Returns the number of pages, or -1 when the data cannot be parsed and -2
/// when a page cannot be drawn. The result buffer holds, for each page, its length as a little-endian u32 and the
/// PNG file (labelize 1.13.0).
#[unsafe(no_mangle)]
pub extern "C" fn lz_render(lang: u32, p: *const u8, len: u32, dpmm: i32, width: u32, height: u32) -> i32 {
    let data = unsafe { std::slice::from_raw_parts(p, len as usize) };
    let language = match lang {
        0 => Language::Zpl,
        1 => Language::Epl,
        _ => Language::Tspl,
    };
    // ZPL: ^PW and ^LL give the page size, and a job of more than MAX_PAGES labels is refused (labelize expands
    // ^PQ copies into labels; labelize/labelize.go turns ^PQ into a comment first) (labelize 1.13.0).
    let parsed = match language {
        Language::Zpl => ZplParser::with_dpmm(dpmm)
            .parse_with_options(
                data,
                ZplParseOptions { use_declared_dimensions: true, max_labels: Some(MAX_PAGES), require_complete_formats: false },
            )
            .map_err(|_| ()),
        _ => parse_labels(language, data, dpmm).map_err(|_| ()),
    };
    let Ok(labels) = parsed else {
        return -1;
    };
    if labels.len() > MAX_PAGES {
        return -1;
    }
    let renderer = Renderer::new();
    let mut out = Vec::new();
    for label in &labels {
        let options = DrawerOptions {
            label_width_mm: label.label_width_mm.unwrap_or(width as f64 / dpmm as f64),
            label_height_mm: label.label_height_mm.unwrap_or(height as f64 / dpmm as f64),
            dpmm,
            enable_inverted_labels: true,
            antialias: false,
        };
        let mut png = Vec::new();
        if renderer.draw_label_as_png(label, &mut png, options).is_err() {
            return -2;
        }
        out.extend_from_slice(&(png.len() as u32).to_le_bytes());
        out.extend_from_slice(&png);
    }
    RESULT.with(|r| *r.borrow_mut() = out);
    labels.len() as i32
}

#[unsafe(no_mangle)]
pub extern "C" fn lz_result() -> *const u8 {
    RESULT.with(|r| r.borrow().as_ptr())
}

#[unsafe(no_mangle)]
pub extern "C" fn lz_result_len() -> u32 {
    RESULT.with(|r| r.borrow().len() as u32)
}
