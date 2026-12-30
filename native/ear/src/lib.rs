//! TinyASR as a shared library. The app loads it in a process of its own, so a panic ends that process and never the app.
//! Every pointer must be valid for the length beside it. Texts are UTF-8 and end with a zero.
//! internal/speech/tiny.go is the other side; change VERSION in both when a function changes.
use std::ffi::{CStr, CString, c_char};
use std::ptr::null_mut;
use std::slice::from_raw_parts;

const VERSION: u32 = 1;
/// How strongly the given names and terms are preferred. This is the library's own figure.
const PREFER: f32 = tinyasr::DEFAULT_CONTEXT_SCORE;
/// Below this share the guess of the language is worth little. Of 361 Vietnamese clips of one second, 36 were taken for English without this rule, and 1 with it.
const SURE: f32 = 0.5;

/// One recognizer for each language file, and a small model that tells the languages apart.
pub struct Ear {
    models: Vec<tinyasr::Models>,
    tell: tinyasr::lid::Model,
}

#[unsafe(no_mangle)]
pub extern "C" fn ear_version() -> u32 {
    VERSION
}

/// ear_open returns nothing when a file cannot be read. files holds the unpacked recognizers, the first for speech in no known language.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ear_open(files: *const *const u8, sizes: *const usize, count: usize, vad: *const u8, vad_size: usize, lid: *const u8, lid_size: usize, threads: u32) -> *mut Ear {
    let open = || -> Result<Ear, &'static str> {
        let (files, sizes) = unsafe { (from_raw_parts(files, count), from_raw_parts(sizes, count)) };
        let (vad, lid) = unsafe { (from_raw_parts(vad, vad_size), from_raw_parts(lid, lid_size)) };
        let mut models = Vec::new();
        for (at, size) in files.iter().zip(sizes) {
            let mut m = tinyasr::Models::load(tinyasr::Files { asr: unsafe { from_raw_parts(*at, *size) }, vad })?;
            m.set_threads(threads as usize);
            models.push(m);
        }
        let mut tell = tinyasr::lid::Model::from_bytes(lid)?;
        tell.set_vad(vad)?;
        tell.set_threads(threads as usize);
        if models.is_empty() { Err("no recognizer") } else { Ok(Ear { models, tell }) }
    };
    open().map_or(null_mut(), |e| Box::into_raw(Box::new(e)))
}

/// ear_hear writes down 16,000 samples a second. An empty language lets the ear find out among languages, a list with commas;
/// where it is not sure it takes likely, unless that is empty.
/// words holds names and terms, one in a line. The answer is JSON for ear_forget, or nothing for a language that no file has:
/// {"language":"vi","words":[["Chào",0.12,0.3,0],...]}, with the seconds from and to, and 1 where no space goes before the word.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ear_hear(ear: *const Ear, sound: *const f32, size: usize, language: *const c_char, languages: *const c_char, likely: *const c_char, words: *const c_char) -> *mut c_char {
    let ear = unsafe { &*ear };
    let sound = unsafe { from_raw_parts(sound, size) };
    let text = |p: *const c_char| unsafe { CStr::from_ptr(p) }.to_string_lossy().into_owned();
    let (mut language, languages, likely, words) = (text(language), text(languages), text(likely), text(words));
    if language.is_empty() {
        let among: Vec<&str> = languages.split(',').collect();
        match ear.tell.detect(sound, &among) {
            Some((_, sure)) if sure < SURE && !likely.is_empty() => language = likely,
            Some((found, _)) => language = found,
            None => return answer("{\"language\":\"\",\"words\":[]}".into()), // nobody speaks
        }
    }
    let Some(model) = ear.models.iter().find(|m| m.langs().contains(&language.as_str())) else { return null_mut() };
    let Ok(mut t) = tinyasr::Transcription::new(model, &language, tinyasr::DEFAULT_BEAM) else { return null_mut() };
    let words: Vec<&str> = words.lines().filter(|w| !w.is_empty()).collect();
    t.set_context_phrases(&words, PREFER);
    t.push(sound);
    t.finish();
    let said: Vec<String> = t.flatten().map(|w| format!("[{},{:.3},{:.3},{}]", quoted(&w.text), w.start, w.end, w.join as u8)).collect();
    answer(format!("{{\"language\":{},\"words\":[{}]}}", quoted(&language), said.join(",")))
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn ear_forget(answer: *mut c_char) {
    if !answer.is_null() {
        drop(unsafe { CString::from_raw(answer) });
    }
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn ear_close(ear: *mut Ear) {
    if !ear.is_null() {
        drop(unsafe { Box::from_raw(ear) });
    }
}

fn answer(text: String) -> *mut c_char {
    CString::new(text).map_or(null_mut(), CString::into_raw)
}

fn quoted(s: &str) -> String {
    let mut out = String::from("\"");
    for c in s.chars() {
        match c {
            '"' | '\\' => out.extend(['\\', c]),
            c if c < ' ' => out.push(' '),
            c => out.push(c),
        }
    }
    out.push('"');
    out
}
