import {createMemo, createSignal, For, onSettled} from 'solid-js';
import type {Course} from '../catalog';
import {commentOn} from '../comments';
import {setDetail} from '../dialogs';
import {clock, DAYNAME, PERIODS, slotAt, TIMES, type Run, type Slot} from '../periods';
import {clashes, fresh, glaze, joins, planned, rankOf} from '../plan';
import {filters, flipSlots, free, pointedCourse, setSlots} from '../search';
import {days, pers} from './Week';

interface Block extends Run { key: string; c: Course; no: number; clash: boolean; alt: boolean; left: number; width: number }

/** Lays out one day. Overlapping blocks share the column width: one lane each within a connected group. */
function layOut(blocks: Block[]): Block[] {
  const out: Block[] = [];
  const over = (x: Run, y: Run) => x.a <= y.b && y.a <= x.b;
  let group: Block[] = [], end = -1;
  const finish = () => {
    const lanes: Block[][] = [], lane = new Map<Block, number>();
    group.sort((x, y) => x.no - y.no || x.a - y.a);
    for (const b of group) {
      let i = lanes.findIndex(l => !l.some(o => over(o, b)));
      if (i < 0) i = lanes.push([]) - 1;
      lanes[i].push(b);
      lane.set(b, i);
      b.clash = group.some(o => o !== b && over(o, b) && !(o.no && b.no));
    }
    // Clashing blocks share the width evenly. Backups shrink to a numbered strip beside the preferred course.
    const n = lanes.length, soft = n > 1 && !group.some(b => b.clash), strip = Math.min(30, 60 / (n - 1));
    for (const b of group) {
      const i = lane.get(b)!;
      b.alt = soft && i > 0;
      b.width = !soft ? 100 / n : b.alt ? strip : 100 - strip * (n - 1);
      b.left = !soft ? b.width * i : b.alt ? 100 - strip * (n - i) : 0;
    }
    out.push(...group);
    group = [];
  };
  for (const b of blocks.sort((x, y) => x.a - y.a)) {
    if (b.a > end) finish();
    group.push(b);
    end = Math.max(end, b.b);
  }
  finish();
  return out;
}

export function Grid() {
  const blocks = createMemo(() => days().flatMap(d => layOut(planned().flatMap(c => c.runs.filter(r => r.d === d)
    .map((r): Block => ({...r, key: `${c.code} ${r.d} ${r.a}`, c, no: rankOf(c.code), clash: false, alt: false, left: 0, width: 100}))))));
  const area = (r: Run) => ({'grid-column': `${days().indexOf(r.d) + 2}`, 'grid-row': `${pers().indexOf(r.a) + 2}/span ${r.b - r.a + 1}`});
  const ghost = createMemo(() => {
    const c = pointedCourse();
    return c ? c.runs.map(run => ({run, name: c.name, bad: !free() && clashes(c).length > 0 && !joins(c)})) : [];
  });

  /* The course under the mouse opens into a card, and its other periods light up. It takes a moment, so that a mouse on its way
     elsewhere does not leave a trail of cards. From one course to the next there is no wait. */
  const [near, setNear] = createSignal('');
  let soon = 0;
  const approach = (key: string) => {
    clearTimeout(soon);
    if (key && near()) setNear(key);
    else soon = setTimeout(setNear, 90, key);
  };

  /* Mouse drags paint periods; touch and keyboard toggle one at a time so the page can still scroll. */
  let paint: boolean | null = null, mouse = false;
  const press = (e: PointerEvent, slot: Slot) => {
    mouse = e.pointerType === 'mouse';
    if (mouse && e.button === 0) { paint = !filters.slots.includes(slot); setSlots([slot], paint); }
  };
  onSettled(() => {
    const stop = () => { paint = null; };
    addEventListener('pointerup', stop);
    addEventListener('pointercancel', stop);
    return () => { removeEventListener('pointerup', stop); removeEventListener('pointercancel', stop); clearTimeout(soon); };
  });

  return <div id="grid" class={{free: free(), looking: !!near()}} style={{'grid-template': `auto repeat(${pers().length},var(--row))/auto repeat(${days().length},minmax(0,1fr))`}}>
    <For each={days()}>{(d, i) =>
      <button type="button" class="h" data-day={d} style={{'grid-column': `${i() + 2}`, 'grid-row': '1'}} aria-label={`選取星期${DAYNAME[d]}整天`} onClick={() => flipSlots(pers().map(p => slotAt(d, p)))}>{DAYNAME[d]}</button>}</For>
    <For each={pers()}>{(p, i) =>
      <button type="button" class="h p num" data-per={p} style={{'grid-column': '1', 'grid-row': `${i() + 2}`}} aria-label={`選取每天第 ${PERIODS[p]} 節`} onClick={() => flipSlots(days().map(d => slotAt(d, p)))}>{PERIODS[p]}<span style={{'margin-left': 'auto'}}>{TIMES[PERIODS[p]].slice(0, 5)}</span></button>}</For>
    <For each={pers()}>{p => <For each={days()}>{d => {
      const slot = slotAt(d, p);
      return <button type="button" class={['c', {late: p > PERIODS.indexOf('10')}]} data-slot={slot} aria-pressed={filters.slots.includes(slot) ? 'true' : 'false'} style={area({d, a: p, b: p})} aria-label={`星期${DAYNAME[d]}第 ${PERIODS[p]} 節`}
        onPointerDown={e => press(e, slot)} onPointerOver={() => { if (paint !== null) setSlots([slot], paint); }} onClick={e => { if (!mouse || e.detail === 0) flipSlots([slot]); }} />;
    }}</For>}</For>
    <For each={blocks()} keyed={b => b.key}>{b =>
      <button type="button" class={['k', 'glaze', {hue: b().no > 0, tall: b().b - b().a > 1 && b().width === 100, slim: b().width < 40 && !b().alt, new: fresh().has(b().c.code), clash: b().clash, alt: b().alt, said: !!commentOn(b().c.code), one: b().b === b().a, end: days().indexOf(b().d) * 2 >= days().length, kin: near().split(' ')[0] === b().c.code, near: near() === b().key}]} data-act="info" data-code={b().c.code} inert={free()}
        aria-label={b().alt ? `志願 ${b().no} ${b().c.name}` : undefined} aria-description={commentOn(b().c.code) ? `留言：${commentOn(b().c.code)}` : undefined}
        style={{...area(b()), ...glaze(b().c.code), '--s': b().b - b().a + 1, 'margin-left': `${b().left}%`, width: b().left + b().width < 99.9 ? `calc(${b().width}% - var(--gap))` : `${b().width}%`}}
        onPointerEnter={e => { if (e.pointerType === 'mouse') approach(b().key); }} onPointerLeave={() => approach('')}
        onFocus={() => { if (document.documentElement.dataset.by === 'keys') approach(b().key); }} onBlur={() => approach('')}
        onClick={() => setDetail(b().c.code)}><span class="face"><b>{b().no ? <em>{b().no}</em> : null}<span>{b().c.name}</span></b><small>{b().c.teacher}</small>
          <small class="more num">{clock(b())}</small><small class="more">{b().c.room.join('、')}</small><small class="more word">{commentOn(b().c.code)}</small></span></button>}</For>
    <For each={ghost()}>{g => <div class={['ghost', {clash: g.bad}]} style={{...area(g.run), '--s': g.run.b - g.run.a + 1}} aria-hidden="true"><span>{g.name}</span></div>}</For>
  </div>;
}
