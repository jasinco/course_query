import {createSignal, flush} from 'solid-js';
import {GROWTHS, growth, setGrowth} from './odds';
import {plan, setPlan} from './plan';
import {checkFilters, filters, noFilters, setFilters, type Filters} from './search';

export type View = 'find' | 'board';
/** Which of the two views a narrow window shows. */
export const [view, setView] = createSignal<View>('find');

/** What the browser keeps, in the form that the page has always used: a course in plan is its code and a number. */
type State = Filters & {plan: [code: string, n: number][]; wish: string[]; must: string[]; list: string[]; seen: boolean; term: string; view: View; growth: string};
export interface Kept { S?: Partial<State> }

const KEY = 'ntust-course-query';

export function state(): State {
  const {codes, ...rest} = plan();
  return {...filters, tags: [...filters.tags], slots: [...filters.slots], ...rest, plan: codes.map((code, i) => [code, i]), view: view(), growth: growth()};
}
export function store(text: string) {
  try { localStorage.setItem(KEY, text); } catch { /* private browsing */ }
}

/** Takes over what fits the present form of the state, and leaves the rest. */
function adopt(o?: Partial<State>) {
  if (!o || typeof o !== 'object') return;
  const now = state(), next = {...now};
  for (const k of Object.keys(now) as (keyof State)[]) {
    if (typeof o[k] === typeof now[k] && Array.isArray(o[k]) === Array.isArray(now[k])) Object.assign(next, {[k]: o[k]});
  }
  setFilters(f => { for (const k of Object.keys(noFilters()) as (keyof Filters)[]) Object.assign(f, {[k]: next[k]}); });
  const codes = next.plan.map(p => p[0]), wish = next.wish.filter(c => codes.includes(c));
  setPlan({codes, wish, must: next.must.filter(c => codes.includes(c) && !wish.includes(c)), list: next.list, seen: next.seen, term: next.term});
  if (GROWTHS.some(g => g.value === next.growth)) setGrowth(next.growth);
  setView(next.view === 'board' ? 'board' : 'find');
  flush();
}
export function restore(kept?: Kept) {
  try { adopt(JSON.parse(localStorage.getItem(KEY) ?? 'null')); } catch { /* not ours, or damaged */ }
  adopt(kept?.S);
  checkFilters();
  flush();
}
