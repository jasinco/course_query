import {createSignal, flush} from 'solid-js';
import {LIVE, catalog, type Course} from './catalog';
import {change, plan} from './plan';
import {offer, setOffered} from './proposal';
import {call} from './server';
import {toast} from './toast';

/* The chances of the ranked wishes, and a better order. The server works them out (odds.go), so that the command line says
   the same. */
export interface Wish { code: string; rank: number; chance: number; why?: 'clash' | 'limit' | 'open'; with?: string }
export interface Subject { subject: string; chance: number; weak: boolean; wishes: Wish[] }
/** dept is the student's own: only its courses are suggested, and those for everyone. */
interface Odds { dept: string; subjects: Subject[]; suggestion: {wishes: string[]; added: Course[]; subjects: Subject[]} | null }

/** How many percent more may still register. */
export const GROWTHS = [{value: '0', text: '不再增加'}, {value: '30', text: '再多三成'}, {value: '100', text: '再多一倍'}];
export const [growth, setGrowth] = createSignal('30');
/** The answer, and the timetable that it is for. */
export const [odds, setOdds] = createSignal<Odds & {key: string} | null>(null);
export const oddsKey = () => JSON.stringify([plan().codes, plan().wish, plan().must, growth(), catalog().asof]);

export async function askOdds(key: string, signal: AbortSignal) {
  const {codes, wish, must} = plan();
  if (!LIVE || !wish.length) { setOdds(null); return; }
  try {
    const {ok, data} = await call<Odds>(`plan/odds?${new URLSearchParams({growth: growth(), courses: codes.join(), wishes: wish.join(), required: must.join()})}`, 'GET', undefined, signal);
    if (signal.aborted) return;
    if (!ok) console.warn(data.error);
    setOdds(ok ? {...data, key} : null);
    flush();
  } catch (e) {
    if (!signal.aborted) { console.warn(e); setOdds(null); }
  }
}

/** What the chances after a pull depend on. */
export const offerKey = () => { const p = offer(); return p ? JSON.stringify([p.after.courses, p.after.wishes, p.after.required, growth(), catalog().asof]) : ''; };
/** Asks for the chances after pulling the proposal. */
export async function askOffer(key: string, signal: AbortSignal) {
  const p = offer();
  if (!key || !p) { setOffered([]); return; }
  try {
    const {ok, data} = await call<Odds>(`plan/odds?${new URLSearchParams({growth: growth(), courses: p.after.courses.join(), wishes: p.after.wishes.join(), required: p.after.required.join()})}`, 'GET', undefined, signal);
    if (!signal.aborted) { setOffered(ok ? data.subjects : []); flush(); }
  } catch (e) {
    if (!signal.aborted) { console.warn(e); setOffered([]); }
  }
}

/** Only as exact as it can be known. */
export const likely = (p: number) => p >= .975 ? '95% 以上' : p < .025 ? '不到 5%' : `約 ${Math.round(p * 20) * 5}%`;

export function takeAdvice() {
  const now = odds(), {codes} = plan();
  if (!now?.suggestion) return;
  if (now.key !== oddsKey()) return toast('課表剛剛有變動，請再看一次建議');
  const {wishes, added} = now.suggestion;
  change({codes: [...codes, ...added.map(c => c.code)], wish: wishes}, `已套用建議的順序${added.length ? `，加入 ${added.length} 門備選` : ''}`);
}
