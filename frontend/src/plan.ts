import {createMemo, createSignal, flush} from 'solid-js';
import {catalog, courseOf, nameOf, type Course} from './catalog';
import type {Slot} from './periods';
import {toast} from './toast';

/** The timetable. A course is either settled or a ranked wish. */
export interface Plan {
  codes: string[];
  /** The wishes, first choice first. */
  wish: string[];
  /** The settled ones that are required classes: the school has already given them, so they are never ranked. */
  must: string[];
  /** The last imported 選課清單, and whether a 志願序 has been imported. See importCodes(). */
  list: string[];
  seen: boolean;
  /** The semester that this is for, once saved by the server. */
  term: string;
}

export const [plan, setPlan] = createSignal<Plan>({codes: [], wish: [], must: [], list: [], seen: false, term: ''});
/** Courses that were just added. They land with a small movement. */
export const [fresh, setFresh] = createSignal<ReadonlySet<string>>(new Set<string>());

export const inPlan = (code: string) => plan().codes.includes(code);
/** The place in the ranking from 1, or 0. */
export const rankOf = (code: string) => plan().wish.indexOf(code) + 1;
/** The planned courses that are in the data. */
export const planned = createMemo(() => plan().codes.map(courseOf).filter(c => c !== undefined));

/** A ranked course keeps its colour while it is ranked, however the order changes. The first few hues lie far apart, and
    none is near the matcha of a settled course or the red of a clash. */
const HUES = [235, 70, 335, 180, 290, 205, 0, 90, 260, 160, 315, 55];
const tints = createMemo<Map<string, number>>(before => {
  const now = new Map([...before ?? []].filter(([code]) => rankOf(code)));
  for (const code of plan().codes) {
    if (!rankOf(code) || now.has(code)) continue;
    const used = new Set(now.values());
    let i = 0;
    while (used.has(i)) i++;
    now.set(code, i);
  }
  return now;
});
const hue = (code: string) => {
  const i = tints().get(code);
  return i === undefined ? undefined : HUES[i % HUES.length];
};
/** The colour of a planned course, for a style attribute: a hue of its own if it is ranked, or else one of three matcha greens,
    so that neighbours in the timetable can be told apart. */
export const glaze = (code: string) => rankOf(code) ? {'--h': hue(code)} : {'--tone': [...code].reduce((n, c) => n + c.charCodeAt(0), 0) % 3 - 1};

export const shared = (a: Course, b: Course): Slot[] => a.slots.filter(s => b.slots.includes(s));
const overlap = (a: Course, b: Course) => a.week.some((day, i) => (day & b.week[i]) !== 0);
/** Only one of two rivals can be taken. The first seven characters of a code name the course and the last two its
    section, so they match between sections. */
const rivals = (a: Course, b: Course) => overlap(a, b) || a.code.slice(0, 7) === b.code.slice(0, 7);
/** Two wishes at the same time are alternatives. Any other overlap is a clash. */
export const clashes = (c: Course) => planned().filter(o => o.code !== c.code && overlap(o, c) && !(rankOf(c.code) && rankOf(o.code)));
/** Whether an unplanned course can join the ranking as another option: it rivals a wish and clashes with nothing settled. */
export const joins = (c: Course) => !inPlan(c.code)
  && plan().wish.some(w => { const o = courseOf(w); return o && rivals(o, c); })
  && clashes(c).every(o => rankOf(o.code));
/** Codes, in the given order, that overlap another one of them and are not ranked yet. */
export function unranked(codes: string[]) {
  const any = codes.map(courseOf).filter(c => c !== undefined && !plan().must.includes(c.code)) as Course[];
  return any.filter(a => !rankOf(a.code) && any.some(b => b !== a && overlap(a, b))).map(c => c.code);
}

/** The timetable if every first choice comes through: a wish that rivals an earlier one waits as its backup. */
export const outcome = createMemo(() => {
  const taken = planned().filter(c => !rankOf(c.code)), backup = new Map<string, Course>();
  for (const c of plan().wish.map(courseOf)) {
    if (!c) continue;
    const over = taken.find(t => rivals(t, c));
    if (over) backup.set(c.code, over);
    else taken.push(c);
  }
  return {taken, backup};
});

/** Changes the timetable and says so, with a way back. What is left out stays as it is. undone runs after the way back. */
export function change(next: Partial<Plan>, text?: string, undone?: () => void) {
  const old = plan(), codes = next.codes ?? old.codes;
  const wish = (next.wish ?? old.wish).filter(c => codes.includes(c));
  const must = (next.must ?? old.must).filter(c => codes.includes(c) && !wish.includes(c));
  setFresh(new Set(codes.filter(c => !old.codes.includes(c))));
  setPlan({...old, ...next, codes, wish, must});
  flush();
  if (text) toast(text, () => { setPlan(now => ({...old, term: now.term})); undone?.(); });
}

export function toggle(code: string) {
  const {codes, wish} = plan(), name = nameOf(code), c = courseOf(code);
  if (inPlan(code)) return change({codes: codes.filter(o => o !== code)}, `已移除 ${name}`);
  if (!c) return;
  if (joins(c)) return change({codes: [...codes, code], wish: [...wish, code]}, `已加入 ${name}，排為志願 ${wish.length + 1}`);
  const bad = clashes(c).map(o => o.name).join('、');
  change({codes: [...codes, code]}, bad ? `已加入，但與${bad}衝堂` : `已加入 ${name}`);
}

export function toggleWish(code: string) {
  const {wish} = plan();
  if (rankOf(code)) change({wish: wish.filter(w => w !== code)}, '已移出志願序，仍在課表中');
  else change({wish: [...wish, code]}, `已排為志願 ${wish.length + 1}`);
}

/** Moves a wish to another place, counted from 0. Returns whether there was anything to do. */
export function place(code: string, to: number) {
  const next = plan().wish.filter(w => w !== code);
  if (!rankOf(code) || to < 0 || to > next.length || to === rankOf(code) - 1) return false;
  next.splice(to, 0, code);
  change({wish: next}, `${nameOf(code)} 移到志願 ${to + 1}`);
  return true;
}

export const rankClashing = () => change({wish: [...plan().wish, ...unranked(plan().codes)]}, '已排入志願序，拖曳 ☰ 調整先後');
export const wipe = () => change({codes: [], wish: [], must: [], list: [], seen: false}, '已清空課表');

/** Adds the codes of a list from the school. A 志願序 goes ahead of any other choices. A 選課清單 has every course, so
    those that are in it and not in the 志願序 are the required classes. That is known once both have been imported, in
    either order: list keeps the 選課清單, and seen is set by a 志願序. Codes typed by hand have no kind and say nothing
    about this. */
export function importCodes(listed: string[], kind?: string, term?: string) {
  const now = plan(), semester = catalog().semester;
  if (term && semester && term !== semester) return toast(`沒有匯入：這份清單是 ${term} 學期，目前的課程資料是 ${semester} 學期`);
  const codes = [...new Set(listed)], added = codes.filter(c => !inPlan(c)), had = codes.length - added.length, lost = added.filter(c => !courseOf(c)).length;
  const notes = `${lost ? `。有 ${lost} 門不在課程資料中` : ''}${term ? '' : `。清單沒有標示學期，請確認是 ${semester} 學期`}`;
  const all = [...now.codes, ...added], known = now.seen || now.must.length > 0;
  if (kind === '志願序') {
    const must = (known ? now.must : now.list).filter(c => !codes.includes(c));
    return change({codes: all, wish: [...codes, ...now.wish.filter(w => !codes.includes(w) && !must.includes(w))], must, seen: true},
      `已依學校的順序匯入 ${codes.length} 個志願${must.length ? `，選課清單的另外 ${must.length} 門列為必修課` : ''}${notes}`);
  }
  const whole = kind === '選課清單', must = whole && known ? codes.filter(c => !rankOf(c)) : now.must, alts = whole && known ? [] : unranked(codes);
  const list = whole ? codes : now.list, marked = String(must) !== String(now.must);
  const done = added.length ? `已匯入 ${added.length} 門課${had ? `，另外 ${had} 門原本就在課表中` : ''}` : `清單裡的 ${had} 門課都已在課表中`;
  if (!added.length && !alts.length && !marked) { setPlan({...now, must, list}); return toast(done); }
  change({codes: all, wish: [...now.wish, ...alts], must, list},
    `${done}${notes}${alts.length ? `。時間重疊的 ${alts.length} 門已排入志願序，請確認先後` : ''}${marked && must.length ? `。不在志願序裡的 ${must.length} 門列為必修課` : ''}`);
}

/** The ranking alone, for plugins/firefox to bring into the school's page. import.ts reads the same heading. */
export async function copyWishes() {
  const {wish} = plan(), {semester} = catalog();
  const text = [`臺科大志願序${semester ? ` ${semester}` : ''}`, ...wish.map(code => `${code}\t${courseOf(code)?.name ?? ''}`)].join('\n') + '\n';
  try { await navigator.clipboard.writeText(text); toast(`已複製 ${wish.length} 個志願，到學校的「初選登記選課」按外掛的「匯入志願序」`); } catch { toast('瀏覽器不允許複製'); }
}

export async function copy() {
  const {codes, wish} = plan();
  const text = [...codes.filter(c => !rankOf(c)), ...wish].map(code => {
    const c = courseOf(code), no = rankOf(code);
    return [code, ...(c ? [c.name, c.teacher, c.when, `${c.credit} 學分`] : []), ...(no ? [`志願 ${no}`] : [])].join('\t');
  }).join('\n');
  try { await navigator.clipboard.writeText(text); toast('已複製課號、課名、教師、時間與學分'); } catch { toast('瀏覽器不允許複製'); }
}
