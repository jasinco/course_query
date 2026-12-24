import {createMemo, For, Show} from 'solid-js';
import {catalog, type Course} from '../catalog';
import {setDetail} from '../dialogs';
import {DAYS, PERIODS, placeOf, type Run} from '../periods';
import {clashes, inPlan, planned} from '../plan';
import {filters, free} from '../search';

/* Weekends and period 0 get a line only when a course in view, a planned course or a chosen period needs it. */
const used = createMemo(() => [...catalog().courses.filter(c => !filters.level || c.level === filters.level || inPlan(c.code)).flatMap(c => c.slots), ...filters.slots].map(placeOf));
const same = {equals: (a: number[], b: number[]) => String(a) === String(b)};
export const days = createMemo(() => [...DAYS].map((_, d) => d).filter(d => d < 5 || used().some(u => u[0] === d)), same);
export const pers = createMemo(() => PERIODS.map((_, p) => p).filter(p => p > 0 || used().some(u => u[1] === 0)), same);

/* The small map in each result: a column for each day, the timetable in grey, and the course itself on top. */
const DAY = 7, PER = 4;
const height = () => pers().length * PER - 1;
const Block = (props: {run: Run; class: string | string[]}) =>
  <rect class={props.class} x={days().indexOf(props.run.d) * DAY} y={pers().indexOf(props.run.a) * PER} width={DAY - 1} height={(props.run.b - props.run.a + 1) * PER - 1} rx="1.5" />;

/** The grey part, which is drawn once and shared by all maps. */
export function SharedWeek() {
  return <svg width="0" height="0" style={{position: 'absolute'}} aria-hidden="true"><defs><g id="mine">
    <For each={days()}>{(_, i) => <rect class="d" x={i() * DAY} y="0" width={DAY - 1} height={height()} rx="1.5" />}</For>
    <Show when={!free()}><For each={planned().flatMap(c => c.runs)}>{run => <Block run={run} class="t" />}</For></Show>
  </g></defs></svg>;
}

export function Week(props: {course: Course; warn: boolean}) {
  const taken = createMemo(() => props.warn && !inPlan(props.course.code) ? clashes(props.course).flatMap(c => c.slots.map(placeOf)) : []);
  const hit = (r: Run) => taken().some(([d, p]) => d === r.d && p >= r.a && p <= r.b);
  return <svg class="week" viewBox={`0 0 ${days().length * DAY - 1} ${height()}`} data-act="info" data-code={props.course.code} aria-hidden="true" onClick={() => setDetail(props.course.code)}>
    <title>這門課在一週裡的時段，灰色是課表裡已有的課</title>
    <use href="#mine" />
    <For each={props.course.runs.filter(r => days().includes(r.d) && pers().includes(r.a))}>{run => <Block run={run} class={hit(run) ? ['m', 'bad'] : 'm'} />}</For>
  </svg>;
}
