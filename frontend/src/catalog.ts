import {createSignal} from 'solid-js';
import {placeOf, runs, say, type Run, type Slot} from './periods';

/** A course as the server sends it. Fields that the school left blank are missing. */
interface Row {
  code: string; name: string; teacher?: string; credit: number; req?: string; term?: string; dim?: string;
  slots?: Slot[]; tags?: string[]; note?: string[]; room?: string[]; closed?: boolean;
  enrolled: number; cap?: number; cap0?: number; foreign?: number; ntu?: number; ntnu?: number; lecture?: number; lab?: number;
}

export interface Course extends Row { teacher: string; slots: Slot[]; tags: string[]; note: string[]; room: string[] }

/** The form of courses.js and of GET /api/catalog. */
export interface Source {
  semester: string; asof: string; tags: string[]; depts: Record<string, string>; courses: Row[];
  /** Set by the server in course-query: there is an API behind this page. */
  live?: boolean;
  /** The departments that the school lists courses for by year. */
  classes?: string[];
}

export interface Catalog extends Source { courses: Course[]; by: Map<string, Course> }

export const DIMS: Record<string, string> = {A: '人文素養', B: '當代文明', C: '美感與人生探索', D: '社會與歷史文化', E: '群己與制度發展', F: '自然與生命科學'};

/** Same width, case and 臺/台 spelling on both sides of every text match. The server's search does the same. */
export const fold = (s: string) => s.normalize('NFKC').toLowerCase().replaceAll('臺', '台').replace(/\s+/g, ' ').trim();

/** A search goes over thousands of these, which is faster while all of them have the same fields in the same order. What a
    getter works out is never needed for most courses, or not before the first search, and the page starts sooner without it. */
export class Course {
  dept: string;
  level: 'ug' | 'gr';
  /** Free seats: below zero if over the limit, Infinity if there is none. */
  left: number;
  private times?: Run[] = undefined;
  private days?: number[] = undefined;
  private folded?: string[] = undefined;

  constructor({code, name, teacher = '', credit, req, term, dim, slots = [], tags = [], note = [], room = [], closed, enrolled, cap, cap0, foreign, ntu, ntnu, lecture, lab}: Row, private depts: Source['depts']) {
    Object.assign(this, {code, name, teacher, credit, req, term, dim, slots, tags, note, room, closed, enrolled, cap, cap0, foreign, ntu, ntnu, lecture, lab});
    this.dept = code.slice(0, 2);
    // NTUST course numbers: a third digit of 5 to 9 is graduate, except EP where it is only a serial.
    this.level = /^(?!EP)..[5-9]/.test(code) ? 'gr' : 'ug';
    this.left = cap == null ? Infinity : cap - enrolled;
  }
  get runs() { return this.times ??= runs(this.slots); }
  get when() { return this.runs.map(say).join('、') || '時間未定'; }
  /** The periods of each day as bits, because comparing the names of periods is slow. */
  get week() {
    if (this.days) return this.days;
    const days = [0, 0, 0, 0, 0, 0, 0];
    for (const [d, p] of this.slots.map(placeOf)) days[d] |= 1 << p;
    return this.days = days;
  }
  /** For ordering by the start of the week. */
  get first() { const [run] = this.runs; return run ? run.d * 20 + run.a : 999; }
  /** What the search words are looked up in, best match first. */
  get keys() { return this.folded ??= [this.name, this.code, this.teacher, `${this.depts[this.dept] || ''} ${this.note.join(' ')}`].map(fold); }
}

/** Makes what searches look in, a few courses at a time once the page is up, so that the first letter typed need not wait. */
function prepare(courses: Course[], from = 0) {
  if (from < courses.length) setTimeout(() => { courses.slice(from, from + 200).forEach(c => c.keys); prepare(courses, from + 200); }, from ? 0 : 500);
}

export function read(source: Source): Catalog {
  const courses = source.courses.map(c => new Course(c, source.depts));
  prepare(courses);
  return {...source, courses, by: new Map(courses.map(c => [c.code, c]))};
}

const source: Source | undefined = window.CATALOG;
/** False if courses.js was not there to load. */
export const found = !!source;
/** Whether course-query serves this page, and not a file or a hosted copy. */
export const LIVE = !!source?.live;
export const CLASSES = source?.classes ?? [];

export const [catalog, setCatalog] = createSignal(read(source ?? {semester: '', asof: '', tags: [], depts: {}, courses: []}));

export const courseOf = (code: string) => catalog().by.get(code);
export const nameOf = (code: string) => courseOf(code)?.name || code;
export const deptName = (dept: string) => catalog().depts[dept] || dept;

/** 1152 is school year 115, semester 2. */
export function semesterName(s: string) {
  const m = /^(\d+)([12H])$/.exec(s);
  return m ? `${m[1]} 學年度${{1: '第 1 學期', 2: '第 2 學期', H: '暑期'}[m[2]]}，` : '';
}
export const asOf = () => {
  const at = catalog().asof;
  return at.length > 10 ? new Date(at).toLocaleString('zh-TW', {dateStyle: 'medium', timeStyle: 'short', hourCycle: 'h23'}) : at;
};

export const fmt = (n: number) => n.toLocaleString('en-US');
