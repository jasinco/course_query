import {createMemo, createSignal, createStore} from 'solid-js';
import {CLASSES, LIVE, catalog, courseOf, fold, nameOf, type Course} from './catalog';
import {byTime, type Slot} from './periods';
import {inPlan, joins, planned} from './plan';
import {setStar, starred} from './stars';
import {toast} from './toast';

export interface Filters {
  q: string; level: string; dept: string; year: string;
  /** Only the department's own courses, in the list of one class. */
  own: boolean;
  /** The letters of the dimensions to list, such as BD, or '*' for all of them. */
  dim: string;
  req: string; sort: string; seats: boolean; fit: boolean; open: boolean; star: boolean;
  /** Only courses with all their periods among slots. */
  within: boolean;
  tags: string[]; slots: Slot[];
}
export const noFilters = (): Filters => ({q: '', level: 'ug', dept: '', year: '', own: false, dim: '', req: '', sort: '', seats: false, fit: false, open: false, star: false, within: false, tags: [], slots: []});

export const [filters, setFilters] = createStore<Filters>(noFilters());

const PAGE = 50;
export const [shown, setShown] = createSignal(PAGE);
export const showMore = () => setShown(n => n + PAGE);
/** While on, the planned courses fade, any period can be chosen, and results ignore clashes. Not kept after a reload. */
export const [free, setFree] = createSignal(false);

/** Starts the list again from the top, for results that have changed. */
export function rewind() {
  setShown(PAGE);
  requestAnimationFrame(() => {
    const list = document.getElementById('find');
    if (list) list.scrollTop = 0;
  });
}
export function narrow(next: Partial<Filters>) {
  setFilters(f => { Object.assign(f, next); });
  rewind();
}
/** A year means nothing for graduates, so the later choice of the two wins. */
export const pickLevel = (level: string) => narrow({level, ...(level === 'gr' && {year: ''})});
export const pickYear = (year: string) => narrow({year, ...(filters.level === 'gr' && {level: 'ug'})});
export const otherLevel = () => filters.level === 'ug' ? 'gr' : 'ug';
const inDim = (c: Course, dim: string) => !!c.dim && (dim === '*' || dim.includes(c.dim));
/** How many courses of a level, or of both, a department or some dimensions have. */
export const countOf = (key: 'dept' | 'dim', value: string, level: string) =>
  catalog().courses.filter(c => (key === 'dim' ? inDim(c, value) : c.dept === value) && (!level || c.level === level)).length;
/** What has no courses of the chosen level brings the other level with it. */
export const pickGroup = (key: 'dept' | 'dim', value: string) => {
  if (value && filters.level && !countOf(key, value, filters.level)) pickLevel(otherLevel());
  narrow({[key]: value});
};
/** Adds or removes one dimension. '' and '*' take the place of all the others. */
export const flipDim = (dim: string) => {
  const now = filters.dim === '*' ? '' : filters.dim;
  pickGroup('dim', !dim || dim === '*' ? dim : now.includes(dim) ? now.replace(dim, '') : [...now, dim].sort().join(''));
};
/** How many of the courses in the present data have a star. */
export const starCount = createMemo(() => catalog().courses.filter(c => starred(c.code)).length);
/** Starred courses of the other level would seem to be lost, so they bring both levels with them. */
export const pickStars = (star: boolean) =>
  narrow({star, ...(star && filters.level && catalog().courses.some(c => starred(c.code) && c.level !== filters.level) && {level: ''})});
export function flipStar(code: string) {
  const on = !starred(code);
  setStar(code, on);
  // With only starred courses listed, this one is gone from the list at once.
  if (!on && filters.star) toast(`已取消收藏${nameOf(code)}`, () => setStar(code, true));
}
export const resetFilters = (keep: Partial<Filters> = {}) => narrow({...noFilters(), sort: filters.sort, ...keep});
export const anyFilter = () => {
  const none = noFilters();
  return (Object.keys(none) as (keyof Filters)[]).some(k => k !== 'sort' && k !== 'within' && k !== 'own' && String(filters[k]) !== String(none[k]));
};
export function setSlots(list: Slot[], on: boolean) {
  const slots = new Set(filters.slots);
  for (const s of list) if (on) slots.add(s); else slots.delete(s);
  narrow({slots: [...slots].sort(byTime)});
}
export const flipSlots = (list: Slot[]) => setSlots(list, !list.every(s => filters.slots.includes(s)));

/** Drops what the present data does not have, such as a department of another semester. */
export function checkFilters() {
  const {depts, tags, courses} = catalog(), or = (ok: boolean, v: string) => ok ? v : '';
  setFilters(f => {
    f.level = or(['ug', 'gr'].includes(f.level), f.level);
    f.dept = or(f.dept in depts, f.dept);
    f.year = or(LIVE && /^[1-4]$/.test(f.year), f.year);
    f.dim = f.dim === '*' ? '*' : [...f.dim].filter(d => courses.some(c => c.dim === d)).join('');
    f.req = or(['必', '選'].includes(f.req), f.req);
    f.sort = or(f.sort in ORDER, f.sort);
    f.tags = f.tags.filter(t => tags.includes(t));
  });
}

/* A department and a year name a class, and the school has a list of courses for each. That list also has courses of other
   departments, such as 國文, so it takes the place of the department filter. */
export interface ClassList { key: string; name: string; codes: ReadonlySet<string>; others: string[] }
export const [classList, setClassList] = createSignal<ClassList | null>(null);
export const classKey = createMemo(() => LIVE && filters.year && filters.level !== 'gr' && CLASSES.includes(filters.dept) ? `${filters.dept}/${filters.year}` : '');
export const activeClass = createMemo(() => { const list = classList(); return list && list.key === classKey() ? list : null; });

/** One part of a search: text that is already folded, or a regular expression. */
type Word = string | RegExp;
/** Someone's regular expression, for folded text. Lowering its case would turn \D into \d, so it ignores case instead. A
    full-width sign such as （ stands for itself, not for the operator that it is folded to. */
const pattern = (s: string) => new RegExp([...s].map(c => {
  const n = c.normalize('NFKC').replace('臺', '台');
  return n === c ? c : n.replace(/[\\^$.*+?()[\]{}|/]/g, '\\$&');
}).join('').replace(/\\([ -/:-@[-`{-~])/g, (_, sign) => `\\x${sign.charCodeAt(0).toString(16)}`), 'iu'); // \- alone is an error in this mode
/** What the server's regular expressions cannot do. (?! would mislead here too, because each text of a course is tried on its own. */
const UNKNOWN = /\(\?<?[=!]|\\[1-9k]/;
/** Splits what was searched for. words is null if it cannot be used, and wrong says why. search.go does the same. */
const wanted = createMemo((): {words: Word[] | null; wrong: string} => {
  const words: Word[] = [];
  let rest = filters.q.trim(), wrong = '';
  while (rest) {
    // A regular expression between slashes, which may have spaces in it, or else everything up to a space.
    const [all, source] = /^(?:\/(.+?)\/|\S+)(?:\s+|$)/.exec(rest)!;
    rest = rest.slice(all.length);
    if (!source) {
      words.push(...fold(all).split(' ').filter(Boolean));
      if (all[0] === '/') wrong = '正規表示式的前後都要有 /，例如 /^資料|結構/。';
      continue;
    }
    if (UNKNOWN.test(source.replace(/\\[^1-9k]/g, ''))) return {words: null, wrong: `/${source}/ 用了這裡不支援的寫法，例如 (?=、(?! 或 \\1。`};
    try {
      words.push(pattern(source));
    } catch {
      return {words: null, wrong: `/${source}/ 不是正確的正規表示式。請檢查括號有沒有成對；要找符號本身，就在前面加 \\，例如 \\(。`};
    }
  }
  return {words, wrong};
});
/** What to change in the search box, for when nothing is found. */
export const wrong = () => wanted().wrong;

const SLOT = /^[mtwrfsu](10|[0-9a-d])$/;
/** How well a course fits the words, 0 being best: by name, code, teacher, or department and notes. -1 is no match. */
function rank(c: Course, words: Word[]) {
  let worst = 0;
  for (const w of words) {
    let i = c.keys.findIndex(k => typeof w === 'string' ? k.includes(w) : w.test(k));
    if (i < 0) {
      if (typeof w !== 'string' || !SLOT.test(w) || !c.slots.includes(w.toUpperCase())) return -1;
      i = 0;
    }
    worst = Math.max(worst, i);
  }
  return worst;
}
const ORDER: Record<string, (a: Course, b: Course) => number> = {
  left: (a, b) => b.left - a.left, hot: (a, b) => b.enrolled - a.enrolled, time: (a, b) => a.first - b.first, credit: (a, b) => b.credit - a.credit,
};
/** The server's GET /api/courses gives the same courses in the same order, but takes only one dimension. */
function search(level: string): Course[] {
  const {dept, dim, req, own, seats, open, star, within} = filters, tags = [...filters.tags], slots = new Set(filters.slots);
  const listed = activeClass()?.codes, {words} = wanted(), by = ORDER[filters.sort];
  const fit = filters.fit && !free(), mine = new Set(fit ? planned().flatMap(c => c.slots) : []);
  const hits: [number, Course][] = [];
  if (!words) return [];
  for (const c of catalog().courses) {
    if (listed ? !listed.has(c.code) || own && c.dept !== dept : level && c.level !== level || dept && c.dept !== dept) continue;
    if (dim && !inDim(c, dim)) continue;
    if (star && !starred(c.code)) continue;
    if (req && c.req !== req || seats && c.left <= 0 || open && c.closed) continue;
    if (tags.some(t => !c.tags.includes(t))) continue;
    if (fit && !inPlan(c.code) && c.slots.some(s => mine.has(s)) && !joins(c)) continue;
    if (slots.size && !(c.slots.length && (within ? c.slots.every(s => slots.has(s)) : c.slots.some(s => slots.has(s))))) continue;
    const r = rank(c, words);
    if (r >= 0) hits.push([r, c]);
  }
  return hits.sort((a, b) => (by ? by(a[1], b[1]) : a[0] - b[0]) || (a[1].code < b[1].code ? -1 : 1)).map(h => h[1]);
}
export const hits = createMemo(() => search(filters.level));
/** How many courses the other level has, if this one has none. */
export const elsewhere = createMemo(() => !hits().length && filters.level ? search('').length : 0);

/** The course in the list that is pointed at, shown as an outline in the timetable. */
export const [pointed, setPointed] = createSignal('');
export const pointedCourse = () => { const c = courseOf(pointed()); return c && !inPlan(c.code) ? c : undefined; };
