import {createSignal, flush} from 'solid-js';
import {LIVE, catalog} from './catalog';

type Texts = Readonly<Record<string, string>>;

/** What the user has written about courses, by course code. It is for their eyes only, so a copied list leaves it out. */
export const [comments, setComments] = createSignal<Texts>({});
export const commentOn = (code: string) => comments()[code] ?? '';
/** The longest comment that the server takes. */
export const MOST = 500;

/** The courses with a comment that the server has not got yet. */
export const unsent = new Set<string>();

const KEY = 'ntust-course-query-comments';
function keep() {
  try { localStorage.setItem(KEY, JSON.stringify({term: catalog().semester, comments: comments(), unsent: [...unsent]})); } catch { /* private browsing */ }
}
const put = (all: Texts, code: string, text: string): Texts => {
  const {[code]: _, ...rest} = all;
  return text ? {...rest, [code]: text} : rest;
};

/** Every letter typed comes here, so nothing is lost if the page is closed. App sends it to the server a moment later. */
export function comment(code: string, typed: string) {
  const text = typed.trim();
  if (text === commentOn(code)) return;
  unsent.add(code);
  setComments(all => put(all, code, text));
  flush();
  keep();
}
/** Takes over the server's comments, except where this page has a newer one. */
export function takeComments(all: Texts) {
  for (const code of unsent) all = put(all, code, commentOn(code));
  setComments(all);
  flush();
  keep();
}
/** With a server, only its present semester counts. Without one, the browser has the only copy. */
export function restoreComments() {
  try {
    const kept = JSON.parse(localStorage.getItem(KEY) ?? 'null');
    if (!kept || LIVE && kept.term !== catalog().semester) return;
    for (const code of kept.unsent) unsent.add(String(code));
    setComments(Object.fromEntries(Object.entries(kept.comments).filter((e): e is [string, string] => typeof e[1] === 'string')));
    flush();
  } catch { /* not ours, or damaged */ }
}
