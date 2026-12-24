import {createMemo, For, Show} from 'solid-js';
import {catalog, type Course} from '../catalog';
import {DAYS, PERIODS, placeOf, type Run} from '../periods';
import {clashes, inPlan, planned} from '../plan';
import {filters, free} from '../search';

/* Weekends and period 0 get a line only when a course in view, a planned course or a chosen period needs it. */
const used = createMemo(() => [...catalog().courses.filter(c => !filters.level || c.level === filters.level || inPlan(c.code)).flatMap(c => c.slots), ...filters.slots].map(placeOf));
const same = {equals: (a: number[], b: number[]) => String(a) === String(b)};
export const days = createMemo(() => [...DAYS].map((_, d) => d).filter(d => d < 5 || used().some(u => u[0] === d)), same);
export const pers = createMemo(() => PERIODS.map((_, p) => p).filter(p => p > 0 || used().some(u => u[1] === 0)), same);

const DAY = 8, PER = 4, SCALE = 1.7;

/** The timetable in miniature, in a course's details: a tile for each period, the planned courses, and the course itself
    on top. */
export function Week(props: {course: Course; warn: boolean}) {
  const taken = createMemo(() => props.warn && !inPlan(props.course.code) ? clashes(props.course).flatMap(c => c.slots.map(placeOf)) : []);
  const hit = (r: Run) => taken().some(([d, p]) => d === r.d && p >= r.a && p <= r.b);
  const width = () => days().length * DAY - 1, height = () => pers().length * PER - 1;
  const Block = (block: {run: Run; class: string | string[]}) =>
    <rect class={block.class} x={days().indexOf(block.run.d) * DAY} y={pers().indexOf(block.run.a) * PER} width={DAY - 1} height={(block.run.b - block.run.a + 1) * PER - 1} rx="1" />;
  return <svg class="week" viewBox={`0 0 ${width()} ${height()}`} width={width() * SCALE} height={height() * SCALE} aria-hidden="true">
    <title>這門課在一週裡的時段，綠色是課表裡已有的課</title>
    <For each={days()}>{d => <For each={pers()}>{p => <Block run={{d, a: p, b: p}} class="d" />}</For>}</For>
    <Show when={!free()}><For each={planned().flatMap(c => c.runs)}>{run => <Block run={run} class="t" />}</For></Show>
    <For each={props.course.runs.filter(r => days().includes(r.d) && pers().includes(r.a))}>{run => <Block run={run} class={hit(run) ? ['m', 'bad'] : 'm'} />}</For>
  </svg>;
}
