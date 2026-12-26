import {createSignal, flush} from 'solid-js';
import {LIVE, catalog} from './catalog';

export type Texts = Readonly<Record<string, string>>;
export type Own = ReturnType<typeof own>;

const put = (all: Texts, code: string, text: string): Texts => {
  const {[code]: _, ...rest} = all;
  return text ? {...rest, [code]: text} : rest;
};

/** Something that the user adds to courses for themselves, by course code. The browser keeps every change at once, so nothing
    is lost if the page is closed. App sends it to the server a moment later. */
export function own(name: string) {
  const KEY = `ntust-course-query-${name}`;
  const [all, setAll] = createSignal<Texts>({});
  const of = (code: string) => all()[code] ?? '';
  /** The courses with a change that the server has not got yet. */
  const unsent = new Set<string>();
  const show = (next: Texts) => { setAll(next); flush(); };
  const keep = () => {
    try { localStorage.setItem(KEY, JSON.stringify({term: catalog().semester, [name]: all(), unsent: [...unsent]})); } catch { /* private browsing */ }
  };
  return {
    all, of, unsent,
    /** '' removes it. */
    set(code: string, text: string) {
      if (text === of(code)) return;
      unsent.add(code);
      show(put(all(), code, text));
      keep();
    },
    /** Takes over what the server has, except where this page has something newer. */
    take(next: Texts) {
      for (const code of unsent) next = put(next, code, of(code));
      show(next);
      keep();
    },
    /** With a server, only its present semester counts. Without one, the browser has the only copy. */
    restore() {
      try {
        const kept = JSON.parse(localStorage.getItem(KEY) ?? 'null');
        if (!kept || LIVE && kept.term !== catalog().semester) return;
        for (const code of kept.unsent) unsent.add(String(code));
        show(Object.fromEntries(Object.entries(kept[name]).filter((e): e is [string, string] => typeof e[1] === 'string')));
      } catch { /* not ours, or damaged */ }
    },
  };
}
