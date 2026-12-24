/** A period on a day in the school's notation, such as W3 or FA. */
export type Slot = string;

/** Consecutive periods on one day, as positions in DAYS and PERIODS. */
export interface Run { d: number; a: number; b: number }

/** Period times: NTUST Office of Academic Affairs. */
export const TIMES: Record<string, string> = {
  0: '07:10-08:00', 1: '08:10-09:00', 2: '09:10-10:00', 3: '10:20-11:10', 4: '11:20-12:10', 5: '12:20-13:10', 6: '13:20-14:10',
  7: '14:20-15:10', 8: '15:30-16:20', 9: '16:30-17:20', 10: '17:30-18:20', A: '18:25-19:15', B: '19:20-20:10', C: '20:15-21:05', D: '21:10-22:00',
};
export const PERIODS = ['0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '10', 'A', 'B', 'C', 'D'];
export const DAYS = 'MTWRFSU';
export const DAYNAME = '一二三四五六日';

export const slotAt = (day: number, period: number): Slot => DAYS[day] + PERIODS[period];
export const placeOf = (s: Slot): [day: number, period: number] => [DAYS.indexOf(s[0]), PERIODS.indexOf(s.slice(1))];
export const byTime = (a: Slot, b: Slot) => {
  const [d, p] = placeOf(a), [e, q] = placeOf(b);
  return d - e || p - q;
};

export function runs(slots: readonly Slot[]): Run[] {
  const out: Run[] = [];
  for (const s of [...slots].sort(byTime)) {
    const [d, p] = placeOf(s), last = out.at(-1);
    if (last && last.d === d && last.b === p - 1) last.b = p;
    else out.push({d, a: p, b: p});
  }
  return out;
}

export const say = (r: Run) => `週${DAYNAME[r.d]} ${PERIODS[r.a]}${r.b > r.a ? '–' + PERIODS[r.b] : ''}`;
export const sayAll = (slots: readonly Slot[]) => runs(slots).map(say).join('、');
export const clock = (r: Run) => `${TIMES[PERIODS[r.a]].slice(0, 5)}–${TIMES[PERIODS[r.b]].slice(6)}`;
