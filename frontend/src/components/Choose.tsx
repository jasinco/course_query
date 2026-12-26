import {createMemo, createSignal, flush, For, Show} from 'solid-js';
import {fold} from '../catalog';

export interface Choice {
  value: string; text: string; code?: string; count?: number; group?: string;
  /** The level that the choice belongs to, if it is not the one being looked at. */
  away?: string;
}

/** How well a choice fits what was typed: by code or the start of its name, by a part of the name, or by the characters of a
    short name in their order, such as 資工 for 資訊工程系. 0 is no match. */
function fits(c: Choice, typed: string) {
  const name = fold(c.text);
  if (c.code?.toLowerCase().startsWith(typed) || name.startsWith(typed)) return 3;
  if (name.includes(typed)) return 2;
  let i = 0;
  for (const char of name) if (char === typed[i]) i++;
  return i === typed.length ? 1 : 0;
}

/** Every drop-down of the page: a button that opens a panel with all the choices. */
export function Choose(props: {
  id: string; label: string; value: string; choices: Choice[]; onPick: (value: string) => void;
  /** The choice that filters nothing out, which is '' if not given. Any other one makes the button stand out. */
  usual?: string;
  /** Never stands out, because it is not a filter. */
  quiet?: boolean;
  /** More than one of the choices with a code can be on. value then has all their codes, and the panel stays open. */
  many?: boolean;
  /** What the button says, if not the name of the choice. */
  text?: string;
  /** The words in the box for searching, which is there only with them. */
  search?: string;
  /** The words on the button that closes the panel, which is there only with them. */
  done?: string;
  width?: number; end?: boolean; hidden?: boolean;
}) {
  const [typed, setTyped] = createSignal(''), [at, setAt] = createSignal('');
  /** Most panels are never opened, so their choices are only drawn once one is. */
  const [opened, setOpened] = createSignal(false);
  let button!: HTMLButtonElement, panel!: HTMLDivElement, list!: HTMLDivElement, box: HTMLInputElement | undefined;
  const width = () => props.width ?? 240, usual = () => props.usual ?? '';
  const on = (c: Choice) => props.many && c.code ? props.value.includes(c.value) : c.value === props.value;
  const text = () => props.text ?? props.choices.find(on)?.text ?? '', stands = () => !props.quiet && props.value !== usual();
  const listed = createMemo((): Choice[] => {
    const words = fold(typed()).replaceAll(' ', '');
    return !words ? props.choices
      : props.choices.map(c => ({c, fit: c.value ? fits(c, words) : 0})).filter(o => o.fit).sort((a, b) => b.fit - a.fit).map(o => o.c);
  });
  const groups = createMemo(() => {
    const out = new Map<string, Choice[]>();
    for (const c of listed()) { const name = typed().trim() ? '' : c.group ?? ''; out.set(name, [...out.get(name) ?? [], c]); }
    return [...out].map(([name, of]) => ({name, of}));
  });
  const row = (value: string) => `${props.id}-${value || 'any'}`;
  const show = () => { flush(); document.getElementById(row(at()))?.scrollIntoView({block: 'nearest'}); };
  const pick = (c: Choice) => {
    setAt(c.value);
    props.onPick(c.value);
    if (!(props.many && c.code)) panel.hidePopover();
  };

  const opening = (e: ToggleEvent) => {
    if (e.newState !== 'open') return;
    const {left, right, bottom} = button.getBoundingClientRect(), height = props.search ? 400 : props.choices.length * 33 + (props.done ? 84 : 28);
    panel.style.setProperty('--x', `${Math.max(12, Math.min(props.end ? right - width() : left, innerWidth - width() - 12))}px`);
    panel.style.setProperty('--y', `${Math.max(12, Math.min(bottom + 6, innerHeight - height))}px`);
    if (box) box.value = '';
    setTyped('');
    setOpened(true);
    setAt(props.choices.find(on)?.value ?? '');
    // The browser moves there as it opens the panel, so that no key is lost. On a phone the keyboard would cover the list, so
    // it waits until the box is touched.
    const first = box && !matchMedia('(pointer:coarse)').matches ? box : list;
    for (const e of [box, list]) e?.toggleAttribute('autofocus', e === first);
  };
  const key = (e: KeyboardEvent) => {
    // Enter also ends the composing of a Chinese word.
    if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey || (e.target as Element).tagName === 'BUTTON') return;
    const all = listed(), i = all.findIndex(c => c.value === at()), step = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
    const direct = e.target === box ? undefined : all.find(c => c.code?.toLowerCase() === e.key.toLowerCase());
    if (step && all.length) { setAt(all[(i + step + all.length) % all.length].value); show(); }
    else if (direct) pick(direct);
    else if (e.key === 'Enter' || e.key === ' ' && e.target !== box) { if (i >= 0) pick(all[i]); }
    else return;
    e.preventDefault();
  };

  return <div class="pick" hidden={props.hidden}><span>{props.label}</span>
    <button ref={button} type="button" id={props.id} class={['choose', {on: stands()}]} popovertarget={`${props.id}-panel`} aria-haspopup="dialog" aria-label={`${props.label}：${text()}`} title={stands() ? text() : undefined}
      onKeyDown={e => { if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); panel.showPopover(); } }}>{text()}</button>
    <button type="button" class="unpick" hidden={!stands()} aria-label={`清除${props.label}`} onClick={() => { props.onPick(usual()); button.focus(); }}><svg class="icon" viewBox="0 0 18 18" aria-hidden="true"><path d="M5 5l8 8M13 5l-8 8" /></svg></button>
    <div ref={panel} id={`${props.id}-panel`} class="panel" style={{'--w': `${width()}px`}} popover="auto" role="dialog" aria-label={props.label} onBeforeToggle={opening} onToggle={e => { if (e.newState === 'open') show(); }} onKeyDown={key}>
      <Show when={props.search}><input ref={box} type="text" class="find" role="combobox" autocomplete="off" spellcheck={false} enterkeyhint="done" aria-expanded="true" aria-controls={`${props.id}-list`} aria-activedescendant={row(at())} aria-label={`搜尋${props.label}`} placeholder={props.search}
        onInput={e => { setTyped(e.currentTarget.value); flush(); setAt(typed().trim() ? listed()[0]?.value ?? '' : props.value); show(); }} /></Show>
      <div ref={list} id={`${props.id}-list`} class={['choices', {many: !!props.many}]} role="listbox" tabindex="-1" aria-label={props.label} aria-multiselectable={props.many ? 'true' : undefined} aria-activedescendant={row(at())}>
        <Show when={opened()}><For each={groups()} keyed={g => g.name}>{g => <div role="group" aria-label={g().name || undefined}>
          <Show when={g().name}><p aria-hidden="true">{g().name}</p></Show>
          <div class="cols"><For each={g().of} keyed={c => c.value}>{c =>
            <div role="option" id={row(c().value)} class={{at: at() === c().value}} data-value={c().value} aria-selected={on(c()) ? 'true' : 'false'} onPointerMove={() => setAt(c().value)} onClick={() => pick(c())}>
              <Show when={c().code}><span class="code">{c().code}</span></Show><span class="name">{c().text}</span>
              <Show when={c().count !== undefined}><span class="n">{`${typed().trim() && c().away ? `${c().away} ` : ''}${c().count}`}</span></Show></div>}</For></div>
        </div>}</For></Show>
        <Show when={!listed().length}><p>沒有符合的{props.label}</p></Show>
      </div>
      <Show when={props.done}><button type="button" class="solid done" onClick={() => panel.hidePopover()}>{props.done}</button></Show>
    </div></div>;
}
