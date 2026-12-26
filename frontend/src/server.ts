import {createSignal, createStore, flush} from 'solid-js';
import {LIVE, asOf, catalog, deptName, nameOf, read, setCatalog, type Source} from './catalog';
import {comments} from './comments';
import type {Own, Texts} from './own';
import {change, plan, setPlan, type Plan} from './plan';
import {offer, proposal, setProposal, type Proposal} from './proposal';
import {toTop} from './scroll';
import {checkFilters, filters, setClassList} from './search';
import {stars} from './stars';
import {toast} from './toast';

/* What this file does needs the server in course-query. API.md describes it. */
interface Reply<T> { ok: boolean; status: number; data: T & {error?: string; until?: string} }
export async function call<T = object>(path: string, method = 'GET', body?: object, signal?: AbortSignal): Promise<Reply<T>> {
  const reply = await fetch(`api/${path}`, {method, signal, ...(body && {headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)})});
  return {ok: reply.ok, status: reply.status, data: await reply.json()};
}
export const hour = (t: string | number) => new Date(t).toLocaleTimeString('zh-TW', {timeStyle: 'short', hourCycle: 'h23'});

/* ---- course data ---- */
const RETRY = 60 * 60e3;
export const [pulling, setPulling] = createSignal(false);
let retryAt = 0;

async function renew() {
  const {ok, data} = await call<Source>('catalog');
  if (!ok) throw new Error(data.error);
  setCatalog(read({...data, live: true}));
  setClassList(null);
  flush();
  checkFilters();
  flush();
}

/** Asks for new numbers. A quiet one reports only a failure. */
export async function pull(quiet = false) {
  if (pulling()) return;
  setPulling(true);
  flush();
  try {
    const {ok, status, data} = await call('refresh', 'POST');
    if (ok) {
      await renew();
      if (!quiet) toast('已更新為最新人數');
    } else {
      // The server spaces out its downloads and says when the next one may start.
      const until = Date.parse(data.until ?? ''), next = until ? `，${hour(until)} 後可以再試` : '';
      console.warn(data.error);
      retryAt = until || Date.now() + RETRY;
      if (status !== 429) toast(`更新失敗${next}。仍顯示 ${asOf()} 的資料`);
      else if (!quiet) toast(`為了不給學校網站太多負擔，更新要隔一段時間${next}`);
    }
  } catch (e) {
    console.warn(e);
    retryAt = Date.now() + RETRY;
    toast(`更新失敗。仍顯示 ${asOf()} 的資料`);
  }
  setPulling(false);
  flush();
}
/** Downloads happen on the button, or by themselves once a day: when the data is from an earlier date than today. */
function pullIfOld() {
  if (Date.now() >= retryAt && document.visibilityState === 'visible' && new Date(catalog().asof).toDateString() !== new Date().toDateString()) pull(true);
}

/* ---- the courses of one class ---- */
export interface Asking { key: string; state: 'asking' | 'none' | 'failed'; until?: string }
export const [asking, setAsking] = createSignal<Asking | null>(null);
export const className = () => `${deptName(filters.dept)}${'一二三四'[Number(filters.year) - 1]}年級`;

/** The server asks the school for a list slowly, and at most once a day for each class. */
export async function findClass(key: string, name: string, signal: AbortSignal) {
  if (!key) return;
  setAsking({key, state: 'asking'});
  try {
    const {ok, data} = await call<{courses: string[]; others: string[]}>(`classes/${key}`, 'POST', undefined, signal);
    if (signal.aborted) return;
    if (!ok) { console.warn(data.error); setAsking({key, state: 'failed', until: data.until}); }
    else if (!data.courses.length) setAsking({key, state: 'none'});
    else { setClassList({key, name, codes: new Set(data.courses), others: data.others}); setAsking(null); toTop(); }
  } catch (e) {
    if (signal.aborted) return;
    console.warn(e);
    setAsking({key, state: 'failed'});
  }
}

/* ---- past grades ---- */
export interface Grades { code: string; semester: string; teacher?: string; sameTeacher?: boolean; gpa: number; students: number; distribution?: Record<string, number> }
/** By course code; null if myNTUST has none. */
export const [grades, setGrades] = createStore<Record<string, Grades | null>>({});
/** Goes up with every token that is saved. 0 means that there is none. */
export const [token, setToken] = createSignal(0);

async function loadGrades() {
  const {ok, data} = await call<{token: boolean; grades: Record<string, Grades | null>}>('grades');
  if (!ok) return;
  setGrades(g => { Object.assign(g, data.grades); });
  if (data.token) setToken(n => n || 1);
}

/* ---- the timetable ---- */
/* The server keeps the timetable in a file that other programs can change too. Every version has a number, rev, and the
   server refuses a change that was based on an older one. rev is -1 until the first version has been read. */
interface Saved { semester: string; rev: number; courses: string[]; wishes: string[]; required: string[] }
let rev = -1, stored = '', refused = '', sending = false;
const mine = ({codes, wish, must}: Plan) => JSON.stringify([codes, wish, must]);

export async function send(p = plan(), semester = catalog().semester) {
  const now = mine(p), {codes: courses, wish: wishes, must: required, term} = p;
  if (!LIVE || sending || rev < 0 || term !== semester || now === stored || now === refused) return;
  sending = true;
  try {
    const {ok, status, data} = await call<{rev: number; plan: Saved}>('plan', 'PUT', {semester: term, rev, courses, wishes, required});
    if (ok) { rev = data.rev; stored = now; }
    else if (status === 409) receive(data.plan);
    else { refused = now; console.warn(data.error); toast('課表沒有存進電腦，只留在這個瀏覽器裡'); }
  } catch (e) { console.warn(e); sending = false; return; } // the server has stopped; follow() tries again
  sending = false;
  send();
}
function receive(p: Saved, text?: string, undone?: () => void) {
  // A browser or a window that has never shown a timetable before has nothing that could have been replaced.
  const {codes, term} = plan(), moved = term && term !== p.semester, first = !term && !codes.length;
  rev = p.rev;
  stored = JSON.stringify([p.courses, p.wishes, p.required]);
  if (stored === mine(plan())) { setPlan(now => ({...now, term: p.semester})); flush(); return; }
  // All in one step: a timetable with the new semester and the old courses would be sent back at once.
  change({term: p.semester, codes: [...codes.filter(c => p.courses.includes(c)), ...p.courses.filter(c => !codes.includes(c))].sort((a, b) => p.courses.indexOf(a) - p.courses.indexOf(b)),
    wish: p.wishes, must: p.required, ...(moved && {list: [], seen: false})}, moved ? `課表已換成 ${p.semester} 學期的` : text ?? (first ? undefined : '課表已在別處更新'), undone);
}

/* ---- the ranking that agents propose ---- */
let heardOffer = '';
/** Reads it again when it has changed, or the timetable, which decides what a pull would do. */
async function meetProposal(semester: string, rev: number, planRev: number) {
  const now = `${semester} ${rev} ${planRev}`;
  if (heardOffer === now) return;
  const {ok, data} = await call<Proposal>('proposal');
  if (!ok) { console.warn(data.error); return; }
  const was = proposal();
  heardOffer = now;
  setProposal(data);
  flush();
  if (was && was.state !== 'open' && data.state === 'open' && was.rev !== data.rev) toast('AI 代理提出了志願序建議，在「登記志願」下面');
}

async function decide(state: 'open' | 'dismissed') {
  const {ok, status, data} = await call<Proposal & {proposal: Proposal}>('proposal/state', 'PUT', {rev: proposal()!.rev, state});
  if (ok) setProposal(data);
  else if (status === 409) setProposal(data.proposal);
  else console.warn(data.error);
  flush();
  return ok;
}
const CHANGED = '建議剛剛有變動，請再看一次';
const reopen = () => { decide('open').catch(console.warn); };
export async function dismiss() {
  try {
    if (await decide('dismissed')) toast('已略過這份建議，你的志願序沒有改變', reopen);
    else toast(CHANGED);
  } catch (e) { console.warn(e); toast('沒有存進電腦，請確認 course-query 還在執行'); }
}

/** Takes the proposal, or one course of it, into the user's own ranking. The server puts the two together. */
export async function pullProposal(code?: string) {
  const p = offer();
  if (!p) return;
  try {
    // It starts from the timetable that the server has, so what was changed last must have arrived.
    for (let i = 0; i < 20 && (sending || stored !== mine(plan())); i++) { send(); await new Promise(r => setTimeout(r, 50)); }
    if (stored !== mine(plan())) throw new Error('the timetable was not saved');
    const {ok, status, data} = await call<{plan: Saved; proposal: Proposal}>('proposal/pull', 'POST', {rev: p.rev, courses: code ? [code] : []});
    if (!ok) {
      if (status === 409) { setProposal(data.proposal); flush(); }
      else console.warn(data.error);
      return toast(status === 409 ? CHANGED : '沒有採用，請再試一次');
    }
    const place = code ? data.plan.wishes.indexOf(code) + 1 : 0, more = data.plan.courses.filter(c => !plan().codes.includes(c)).length;
    setProposal(data.proposal);
    receive(data.plan, code ? `已加入 ${nameOf(code)}，排為志願 ${place}` : `已採用建議的志願序${more ? `，加入 ${more} 門課` : ''}`, data.proposal.state === 'pulled' ? reopen : undefined);
  } catch (e) { console.warn(e); toast('沒有採用，請確認 course-query 還在執行'); }
}

/* ---- the user's comments and stars ---- */
/* Each has a version of its own. The last change to a course wins, so nothing is ever refused for being old. */
function share<T extends {semester: string; rev: number}>(mine: Own, path: string, body: (text: string) => object, read: (answer: T) => Texts, lost: string) {
  let heard = '', busy = false, warned = false;
  const version = (semester: string, rev: number) => `${semester} ${rev}`;
  const hear = (answer: T) => { heard = version(answer.semester, answer.rev); mine.take(read(answer)); };
  async function send() {
    if (!LIVE || busy || !heard) return;
    busy = true;
    try {
      while (mine.unsent.size) {
        const [code] = mine.unsent, text = mine.of(code), {ok, data} = await call<T>(`${path}/${code}`, 'PUT', body(text));
        if (!ok) throw new Error(data.error);
        if (mine.of(code) === text) mine.unsent.delete(code);
        hear(data);
        warned = false;
      }
    } catch (e) { // follow() tries again
      console.warn(e);
      if (!warned && !(e instanceof TypeError)) toast(lost);
      warned = true;
    }
    busy = false;
  }
  /** Reads what has changed elsewhere, and sends what has changed here. */
  async function meet(semester: string, rev: number) {
    if (!busy && heard !== version(semester, rev)) {
      const {ok, data} = await call<T>(path);
      if (ok && !busy) hear(data);
    }
    send();
  }
  return {send, meet};
}
const said = share<{semester: string; rev: number; comments: Texts}>(comments, 'comments', text => ({text}), a => a.comments, '留言沒有存進電腦，只留在這個瀏覽器裡');
const liked = share<{semester: string; rev: number; stars: string[]}>(stars, 'stars', on => ({starred: !!on}), a => Object.fromEntries(a.stars.map(code => [code, '1'])), '收藏沒有存進電腦，只留在這個瀏覽器裡');
export const sendOwn = () => Promise.all([said.send(), liked.send()]);

/** Saves the timetable as a file for a spreadsheet, once the server has what was typed last. */
export async function savePlan() {
  await sendOwn();
  await send();
  const reply = await fetch('api/plan.csv').catch(() => null);
  if (!reply?.ok) return toast('匯出失敗，請確認 course-query 還在執行');
  const link = document.createElement('a'), url = URL.createObjectURL(await reply.blob());
  link.href = url;
  link.download = `課表-${catalog().semester}.csv`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 60e3);
  toast('已匯出課表，檔案裡有你的留言');
}

/* ---- the connection ---- */
/* The server sends its status over a connection that stays open: at once, after every change, and every 5 seconds even if
   nothing changes. So a silence means that it has stopped answering. */
interface Status { error?: string; asof: string; semester: string; planRev: number; commentsRev: number; starsRev: number; proposalRev: number }
const SILENCE = 12e3, AGAIN = 1500, PATIENCE = 4e3;
/** Whether to tell the user that the server does not answer. */
export const [lost, setLost] = createSignal(false);
let line: EventSource | undefined;
/** The next step: to give up on a silent connection, or to try a new one. */
let step: ReturnType<typeof setTimeout> | undefined;
/** Runs from the first failure until the server is back, so that a quick restart goes unnoticed. */
let patience: ReturnType<typeof setTimeout> | undefined;

function listen() {
  hangUp();
  // A browser allows only a few connections to one address, so a tab that nobody sees must not keep one.
  if (document.visibilityState !== 'visible') { calm(); return; }
  line = new EventSource('api/events');
  line.onmessage = e => {
    calm();
    clearTimeout(step);
    step = setTimeout(retry, SILENCE);
    if (lost()) { setLost(false); toast('已重新連上 course-query'); }
    meet(JSON.parse(e.data));
  };
  // Browsers differ in when they try again by themselves, and some give up.
  line.onerror = retry;
  step = setTimeout(retry, SILENCE);
}
function retry() {
  hangUp();
  patience ??= setTimeout(() => setLost(true), PATIENCE);
  step = setTimeout(listen, AGAIN);
}
function hangUp() { line?.close(); clearTimeout(step); }
function calm() { clearTimeout(patience); patience = undefined; }

let next: Status | undefined, meeting = false;
/** Takes one status at a time. Of those that arrive meanwhile, only the last one counts. */
async function meet(now: Status) {
  next = now;
  if (meeting) return;
  meeting = true;
  while (next) {
    now = next;
    next = undefined;
    try { await follow(now); } catch (e) { console.warn(e); }
  }
  meeting = false;
  // The timetable first: a download takes about 20 seconds, and nothing else is read meanwhile.
  pullIfOld();
}

/** Reads what has changed elsewhere, and sends what has changed here. The next heartbeat makes up for one that is skipped. */
async function follow(now: Status) {
  if (now.error) console.warn(now.error);
  if (now.error || pulling() || sending) return;
  if (now.asof !== catalog().asof || now.semester !== catalog().semester) await renew();
  await Promise.all([said.meet(now.semester, now.commentsRev), liked.meet(now.semester, now.starsRev)]);
  if (now.planRev !== rev || plan().term !== catalog().semester) {
    const was = rev, {ok, data: p} = await call<Saved>('plan');
    // A change that was sent meanwhile is newer than this answer.
    if (!ok || sending || rev !== was) return;
    const {codes, term} = plan();
    // Nothing saved yet: a timetable that this browser already has for the semester becomes the first version.
    if (!p.rev && codes.length && (!term || term === p.semester)) { rev = 0; stored = ''; setPlan(now => ({...now, term: p.semester})); flush(); }
    else if (p.rev !== rev || p.semester !== term) receive(p);
  }
  await meetProposal(now.semester, now.proposalRev, now.planRev);
  send();
}

/** Keeps the page in step with the server while it is open. */
export function connect() {
  if (!LIVE) return;
  listen();
  document.addEventListener('visibilitychange', listen);
  loadGrades().catch(console.warn);
}
