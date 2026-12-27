import {createSignal} from 'solid-js';

/* The list is as long as all its courses, so that the scrollbar tells the truth and reaches any of them. Only the rows in or
   near the view exist. This needs rows of one height, which the style sheet sets. */

/** The lines of the list that exist, and how many courses stand side by side in one. */
export interface Span { from: number; to: number; across: number }
/** Lines beyond the view on each side, so that a turn of the wheel does not reach missing ones. */
const SPARE = 8;
/** Lines come and go a few at a time. */
const STEP = 4;
export const [span, setSpan] = createSignal<Span>({from: 0, to: 20, across: 1}, {equals: (a, b) => a.from === b.from && a.to === b.to && a.across === b.across});
/** How many courses are above the view. */
export const [passed, setPassed] = createSignal(0);
/** Whether the top is more than a view away. */
export const [far, setFar] = createSignal(false);

const panel = () => document.getElementById('find');
const list = () => document.getElementById('list');
let tall = 0, across = 1, head = 0;

/** Finds out which lines are in view. */
export function look() {
  const box = panel(), rows = list();
  if (!box || !rows || !tall || !box.clientHeight) return;
  const gone = (box.getBoundingClientRect().top - rows.getBoundingClientRect().top) / tall, high = box.clientHeight / tall;
  setSpan({from: Math.max(0, Math.floor((gone - SPARE) / STEP) * STEP), to: Math.max(STEP, Math.ceil((gone + high + SPARE) / STEP) * STEP), across});
  setPassed(Math.max(0, Math.floor(gone + head / tall + .1)) * across);
  setFar(box.scrollTop > box.clientHeight);
}
/** Reads the sizes that the style sheet gives for this window. */
export function measure() {
  const box = panel(), rows = list();
  if (!box || !rows || !box.clientHeight) return;
  const style = getComputedStyle(rows);
  tall = parseFloat(style.gridAutoRows) || tall;
  across = style.gridTemplateColumns.split(' ').length;
  head = parseFloat(getComputedStyle(box).scrollPaddingTop) || 0;
  look();
}
/** Back to the first course, before the list changes, so that no empty part of it is ever in view. */
export function toTop() {
  const box = panel();
  if (box) box.scrollTop = 0;
  look();
}

const calm = matchMedia('(prefers-reduced-motion:reduce)');
/* WebKitGTK, which draws the window on Linux, starts and stops anew with every notch of a wheel, within a tenth of a second,
   so that the page moves in jerks. There a spring pulls the panel along instead. It keeps its speed from one notch to the
   next, and a turn of the wheel becomes one movement. Other browsers do well by themselves, and so does a touchpad anywhere:
   it already moves with the fingers and runs on when they let go. */
const jerky = /Linux/.test(navigator.userAgent) && /Version\/\S+ Safari/.test(navigator.userAgent) && !/Chrom|Android/.test(navigator.userAgent);
/** How hard the spring pulls, per second. It is most of the way there after 4.7 / PULL. */
const PULL = 20;
let pulled: {box: Element; at: number; goal: number; speed: number; set: number; last: number} | null = null;
const most = (box: Element) => box.scrollHeight - box.clientHeight;
/** Whether the spring still has the panel. The scrollbar, the focus or a new list may have moved it since, and they go first. */
const pulling = (box: Element) => pulled?.box === box && Math.abs(box.scrollTop - pulled.set) <= 1.5;

function pull(now: number) {
  const p = pulled;
  if (!p) return;
  if (!pulling(p.box)) { pulled = null; return; }
  // The page may have been busy or hidden for a while. It goes on from there rather than leaping ahead.
  const t = p.last ? Math.min(34, Math.max(0, now - p.last)) / 1000 : 1 / 60;
  const away = p.at - p.goal, push = (p.speed + PULL * away) * t, fade = Math.exp(-PULL * t);
  p.last = now;
  p.at = p.goal + (away + push) * fade;
  p.speed = (p.speed - PULL * push) * fade;
  const there = Math.abs(p.at - p.goal) < .5 && Math.abs(p.speed) < 20;
  p.box.scrollTop = there ? p.goal : p.at;
  p.set = p.box.scrollTop;
  if (there) pulled = null; else requestAnimationFrame(pull);
}
/** Where a panel is, or where the spring is taking it. */
const bound = (box: Element) => pulling(box) ? pulled!.goal : box.scrollTop;
function pullTo(box: Element, to: number) {
  const goal = Math.max(0, Math.min(most(box), to));
  if (pulling(box)) { pulled!.goal = goal; return; }
  const idle = !pulled;
  pulled = {box, at: box.scrollTop, goal, speed: 0, set: box.scrollTop, last: 0};
  if (idle) requestAnimationFrame(pull);
}
/** The innermost box around an element that can scroll that way. */
function scroller(at: Element | null, down: boolean): Element | null {
  for (; at; at = at.parentElement) {
    if (at.scrollHeight <= at.clientHeight) continue;
    const style = getComputedStyle(at);
    if (!/auto|scroll/.test(style.overflowY)) continue;
    if (down ? at.scrollTop < most(at) - 1 : at.scrollTop > 0) return at;
    if (style.overscrollBehaviorY !== 'auto') return null;
  }
  return null;
}
/** Takes over the wheel of a mouse, where the browser is jerky. */
export function smoothWheel(signal: AbortSignal) {
  if (!jerky) return;
  addEventListener('wheel', e => {
    // WebKitGTK counts 120 for a notch, which is about as many pixels. For a touchpad it counts 48 for each pixel.
    if (Math.abs((e as WheelEvent & {wheelDeltaY: number}).wheelDeltaY) >= 10 * Math.abs(e.deltaY)) { pulled = null; return; }
    if (calm.matches || e.defaultPrevented || !e.cancelable || e.ctrlKey || e.shiftKey || e.deltaX) return;
    // What passes under the mouse during a turn of the wheel does not take it over.
    const at = e.target as Element, box = pulled && pulling(pulled.box) && pulled.box.contains(at) ? pulled.box : scroller(at, e.deltaY > 0);
    if (!box) return;
    e.preventDefault();
    pullTo(box, bound(box) + e.deltaY);
  }, {signal, passive: false});
  // A press holds the page still.
  addEventListener('pointerdown', () => { pulled = null; }, {signal, capture: true, passive: true});
}

let goal = 0, until = 0;
/** Scrolls by a distance. Another press goes on from where the last one leads, not from where the panel is by then. */
export function glide(box: Element, by: number) {
  const now = performance.now(), from = now < until ? goal : bound(box);
  goal = Math.max(0, Math.min(most(box), from + by));
  // A long way is a jump. Nobody can read what would fly past.
  const jump = calm.matches || Math.abs(goal - box.scrollTop) > 3 * box.clientHeight;
  if (jerky && !jump) { pullTo(box, goal); return; }
  pulled = null;
  until = now + 400;
  box.scrollTo({top: goal, behavior: jump ? 'instant' : 'smooth'});
}
/** The keys that scroll, for when the focus is in neither panel. Only these two mean nothing in a text field. */
const PAGES = ['PageDown', 'PageUp'];
export function scrollKey(e: KeyboardEvent): boolean {
  const at = e.target as Element;
  if (e.ctrlKey || e.altKey || e.metaKey || e.isComposing || at !== document.body && !(at.id === 'q' && PAGES.includes(e.key))) return false;
  const board = document.getElementById('board'), find = panel();
  const box = board && (!find?.clientHeight || board.matches(':hover')) ? board : find;
  if (!box) return false;
  // Some of the old view stays, to go on reading from.
  const page = Math.max(80, box.clientHeight - parseFloat(getComputedStyle(box).scrollPaddingTop || '0') - 90);
  const by = {PageDown: page, PageUp: -page, ' ': e.shiftKey ? -page : page, ArrowDown: 60, ArrowUp: -60, End: Infinity, Home: -Infinity}[e.key];
  if (!by) return false;
  e.preventDefault();
  glide(box, by);
  return true;
}
