import {createSignal, flush} from 'solid-js';
import {catalog, courseOf, type Course} from './catalog';
import {codesInPage, codesInText, type Listed} from './import';
import {importCodes} from './plan';
import {setView} from './storage';
import {toast} from './toast';

/** The code of the course whose details are open. */
export const [detail, setDetail] = createSignal('');
export const detailCourse = () => courseOf(detail());

/* The syllabus stays on the school's own search page. That page opens in a frame when this one runs on the user's
   computer; a hosted copy may not frame other sites, so there it is a plain link. */
export const FRAMES = location.protocol === 'file:' || /^(localhost|127\.0\.0\.1)$/.test(location.hostname);
export const syllabus = (c: Course) => {
  const term = catalog().semester;
  return `https://querycourse.ntust.edu.tw/QueryCourse/?CourseNo=${encodeURIComponent(c.code)}${term ? `&Semester=${encodeURIComponent(term)}` : ''}#/`;
};
export const [framed, setFramed] = createSignal<Course | null>(null);

export const [importing, setImporting] = createSignal(false);
export const [importText, setImportText] = createSignal('');
/** What is wrong with a chosen file, until the text changes. */
export const [importError, setImportError] = createSignal('');

export function openImport(text = '') {
  setImportText(text);
  setImportError('');
  setImporting(true);
  flush();
  document.getElementById(codesInText(text).codes.length ? 'ptake' : 'ptext')?.focus();
}
function finish({codes, kind, term}: Listed) {
  setImporting(false);
  setView('board');
  importCodes(codes, kind, term);
}
export const importTyped = () => finish(codesInText(importText()));
export async function importFile(file?: File) {
  if (!file) return;
  const fail = (text: string) => { if (importing()) setImportError(text); else toast(text); };
  let listed: Listed;
  try { listed = codesInPage(await file.text()); } catch { return fail('讀不到這個檔案'); }
  if (listed.codes.length) finish(listed);
  else fail('這個檔案裡沒有課號。請選「選課清單」頁存下的 .html 檔');
}
