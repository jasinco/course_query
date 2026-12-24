import {createSignal} from 'solid-js';
import {runs, say, type Run, type Slot} from './periods';

/** A course as the server sends it. Fields that the school left blank are missing. */
interface Row {
  code: string; name: string; teacher?: string; credit: number; req?: string; term?: string; dim?: string;
  slots?: Slot[]; tags?: string[]; note?: string[]; room?: string[]; closed?: boolean;
  enrolled: number; cap?: number; cap0?: number; foreign?: number; ntu?: number; ntnu?: number; lecture?: number; lab?: number;
}

export interface Course extends Row {
  teacher: string; slots: Slot[]; tags: string[]; note: string[]; room: string[];
  dept: string;
  level: 'ug' | 'gr';
  /** Free seats: below zero if over the limit, Infinity if there is none. */
  left: number;
  runs: Run[];
  when: string;
  /** For ordering by the start of the week. */
  first: number;
  /** What the search words are looked up in, best match first. */
  keys: string[];
}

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

function course(row: Row, depts: Source['depts']): Course {
  const {code, name, teacher = '', slots = [], tags = [], note = [], room = []} = row, times = runs(slots), dept = code.slice(0, 2);
  return {
    ...row, teacher, slots, tags, note, room, dept, runs: times,
    // NTUST course numbers: a third digit of 5 to 9 is graduate, except EP where it is only a serial.
    level: /^(?!EP)..[5-9]/.test(code) ? 'gr' : 'ug',
    left: row.cap == null ? Infinity : row.cap - row.enrolled,
    when: times.map(say).join('、') || '時間未定',
    first: times[0] ? times[0].d * 20 + times[0].a : 999,
    keys: [name, code, teacher, `${depts[dept] || ''} ${note.join(' ')}`].map(fold),
  };
}

export function read(source: Source): Catalog {
  const courses = source.courses.map(c => course(c, source.depts));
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
