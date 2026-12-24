import {courseOf} from './catalog';

/* Course codes from the school's course selection system, from a saved page or from plugins/firefox. A saved page holds the
   student's name, so only course codes and the semester are taken from it, and nothing is sent anywhere. */
const CODE = /^[0-9A-Z]{2}[0-9G][0-9A-Z]{4}[0-9]{2}$/;

export interface Listed { codes: string[]; kind?: string; term?: string }

/** Every page links to both 選課清單 and 選課清單(1152), so the number belongs only to the page behind that link. A page
    names itself in its language switch. 初選 is for the same coming semester. */
function semesterOf(doc: Document) {
  const number = (a?: Element | null) => /[(（](\d{3}[12H])[)）]/.exec(a?.textContent ?? '')?.[1];
  const links = [...doc.querySelectorAll('a[href*="/ChooseList/"]')];
  const self = decodeURIComponent(/returnUrl=([^&]+)/.exec(doc.querySelector('a[href*="returnUrl="]')?.getAttribute('href') ?? '')?.[1] ?? '');
  return number(self.startsWith('/First/') ? links.find(number) : links.find(a => self && a.getAttribute('href')!.endsWith(self)));
}

export function codesInPage(html: string): Listed {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  const codesIn = (cells: Element[]) => cells.map(e => (e.textContent ?? '').trim()).filter(t => CODE.test(t));
  // A table with a 志願序 column is the school's own ranking, so only that table counts on such a page.
  const tables = [...doc.querySelectorAll('table')].map(t => [...t.rows].flatMap(r => [...r.cells]));
  const ranked = codesIn(tables.filter(cells => cells.some(c => (c.textContent ?? '').trim() === '志願序')).flat());
  return ranked.length ? {codes: ranked, kind: '志願序', term: semesterOf(doc)} : {codes: codesIn([...doc.querySelectorAll('td')]), kind: '選課清單', term: semesterOf(doc)};
}

/** The first line of the plugin's text, with the semester if it is known. One code per line follows. */
export const HEAD = /^\s*臺科大(選課清單|志願序)(?: (\d{3}[12H]))?\s*\n/;

/** Text without that heading can hold anything, such as a student number that looks like a code, so only courses in the
    data are taken from it. */
export function codesInText(text: string): Listed {
  const head = HEAD.exec(text), words = text.toUpperCase().split(/[^0-9A-Z]+/);
  return {codes: [...new Set(words.filter(w => CODE.test(w) && (head || courseOf(w))))], kind: head?.[1], term: head?.[2]};
}
