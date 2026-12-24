import {createEffect, createSignal, For, onSettled} from 'solid-js';
import {nameOf} from '../catalog';
import {glaze, place, plan, rankOf} from '../plan';
import {Line} from './Board';

/** A row of the ranking that is being dragged: from and to are places from 0, by is how far it has moved. */
interface Lift { from: number; to: number; by: number; size: number[] }

/* Dragging ☰ reorders the ranked wishes. The rows only shift on screen until the drop, and the panel scrolls when the
   pointer is near its edge. */
export function Wishes() {
  let list!: HTMLOListElement;
  const [lift, setLift] = createSignal<Lift | null>(null);
  let drag: {code: string; tops: number[]; size: number[]; from: number; to: number; end: number; y: number; last: number; scroll: number; up?: boolean; down?: boolean} | null = null;

  /** Where the row at place k is on screen. */
  const at = (k: number) => {
    const l = lift();
    if (!l) return k;
    return k === l.from ? l.to : k > l.from && k <= l.to ? k - 1 : k < l.from && k >= l.to ? k + 1 : k;
  };
  const shift = (k: number) => {
    const l = lift();
    return l ? `translateY(${k === l.from ? l.by : (at(k) - k) * l.size[l.from]}px)` : undefined;
  };
  const panel = () => document.getElementById('board')!;

  function dragTo(y: number) {
    const d = drag!, i = d.from;
    const least = -d.tops[i], most = d.end - d.tops[i] - d.size[i], by = Math.max(least, Math.min(most, y - d.y + panel().scrollTop - d.scroll));
    const middle = d.tops[i] + by + d.size[i] / 2;
    Object.assign(d, {last: y, up: by > least, down: by < most});
    d.to = d.tops.filter((top, k) => k !== i && top + d.size[k] / 2 + (k > i ? -1 : 1) * d.size[i] / 2 < middle).length;
    setLift({from: i, to: d.to, by, size: d.size});
  }
  function edge(d: typeof drag) {
    if (!d || drag !== d) return;
    const board = panel(), box = board.getBoundingClientRect(), y = d.last, was = board.scrollTop, above = y - box.top - 48, below = y - box.bottom + 48;
    if (d.up && above < 0) board.scrollTop += Math.floor(above / 4);
    else if (d.down && below > 0) board.scrollTop += Math.ceil(below / 4);
    if (board.scrollTop !== was) dragTo(y);
    requestAnimationFrame(() => edge(d));
  }
  function drop(keep: boolean) {
    const d = drag;
    if (!d) return;
    drag = null;
    setLift(null);
    if (keep) move(d.code, d.to);
  }
  function move(code: string, to: number) {
    if (!place(code, to)) return;
    // Moving a row takes the keyboard focus from its button.
    const row = list.children[to];
    row.querySelector<HTMLElement>('.grip')!.focus({preventScroll: true});
    row.scrollIntoView({block: 'nearest'});
  }

  const start = (e: PointerEvent & {currentTarget: HTMLElement}, code: string) => {
    if (e.button || !e.isPrimary || drag) return;
    const rows = [...list.children] as HTMLElement[], tops = rows.map(r => r.offsetTop - rows[0].offsetTop), size = rows.map(r => r.offsetHeight), from = rankOf(code) - 1;
    drag = {code, tops, size, from, to: from, end: tops.at(-1)! + size.at(-1)!, y: e.clientY, last: e.clientY, scroll: panel().scrollTop};
    e.currentTarget.setPointerCapture(e.pointerId);
    setLift({from, to: from, by: 0, size});
    edge(drag);
  };
  const step = (e: KeyboardEvent, code: string) => {
    const by = {ArrowUp: -1, ArrowDown: 1}[e.key];
    if (!by || drag) return;
    e.preventDefault();
    move(code, rankOf(code) - 1 + by);
  };
  onSettled(() => {
    const up = (e: PointerEvent) => { if (e.isPrimary) drop(true); }, cancel = () => drop(false);
    const escape = (e: KeyboardEvent) => { if (drag && e.key === 'Escape') { e.preventDefault(); drop(false); } };
    addEventListener('pointerup', up);
    addEventListener('pointercancel', cancel);
    addEventListener('blur', cancel);
    addEventListener('keydown', escape);
    return () => { removeEventListener('pointerup', up); removeEventListener('pointercancel', cancel); removeEventListener('blur', cancel); removeEventListener('keydown', escape); };
  });
  // The timetable changed elsewhere, so the places that the drag started from are gone.
  createEffect(() => plan().wish, () => drop(false), {defer: true});

  return <ol id="ranked" ref={list} class={{sorting: lift() !== null}} onPointerMove={e => { if (drag && e.isPrimary) dragTo(e.clientY); }}>
    <For each={plan().wish}>{(code, i) => <Line code={code} class={{lift: lift()?.from === i()}} shift={shift(i())} before={<>
      <button type="button" class="grip" data-act="grip" data-code={code} title="拖曳調整順序，或按 ↑ ↓ 鍵" aria-label={`志願 ${i() + 1} ${nameOf(code)}，按上下鍵調整順序`} onPointerDown={e => start(e, code)} onKeyDown={e => step(e, code)}>
        <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M3 5h14M3 10h14M3 15h14" /></svg></button>
      <i class="glaze hue num" style={glaze(code)}>{at(i()) + 1}</i>
    </>} />}</For>
  </ol>;
}
