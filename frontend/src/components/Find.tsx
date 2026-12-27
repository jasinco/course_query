import {createEffect, createMemo, createSignal, flush, For, onSettled, Show} from 'solid-js';
import {LIVE, asOf, catalog, deptName, DIMS, fmt, semesterName, type Course} from '../catalog';
import {setDetail} from '../dialogs';
import {sayAll} from '../periods';
import {glaze, inPlan, rankOf, toggle} from '../plan';
import {activeClass, anyFilter, classKey, countOf, elsewhere, filters, flipDim, free, hits, narrow, otherLevel, pickGroup, pickLevel, pickStars, pickYear, pointed, resetFilters, setPointed, starCount, wrong} from '../search';
import {far, glide, look, measure, passed, span} from '../scroll';
import {asking, className, grades, hour, pull, pulling} from '../server';
import {Choose, type Choice} from './Choose';
import {Bubble} from './Comment';
import {conflict} from './parts';
import {Star} from './Star';

/** The seal of the page: the first character of 課程. */
export const Mark = () => <span id="mark" aria-hidden="true">課</span>;

const Tick = (props: {d: string}) => <svg class="icon" viewBox="0 0 18 18" aria-hidden="true"><path d={props.d} /></svg>;

function Check(props: {id?: string; tag?: string; text: string; title?: string; hidden?: boolean; disabled?: boolean; on: boolean; onChange: (on: boolean) => void}) {
  return <label class="chip" title={props.title} hidden={props.hidden} id={props.id === 'own' ? 'ownchip' : undefined}>
    <input type="checkbox" id={props.id} data-tag={props.tag} disabled={props.disabled} checked={props.on} onInput={e => props.onChange(e.currentTarget.checked)} />{props.text}</label>;
}

function Search() {
  let box!: HTMLInputElement;
  // Not bound with value=, so that nothing is written into the box while someone is still composing Chinese text in it.
  createEffect(() => filters.q, q => { if (box.value !== q) box.value = q; });
  return <form id="search" role="search" onSubmit={e => e.preventDefault()}>
    <svg class="icon" viewBox="0 0 18 18" aria-hidden="true"><circle cx="7.5" cy="7.5" r="5.5" /><path d="M11.8 11.8l4.2 4.2" /></svg>
    <input ref={box} id="q" type="search" autocomplete="off" spellcheck={false} aria-label="搜尋課程" title="前後加上 / 就能用正規表示式，例如 /^資料|結構/" placeholder="課名、老師、課號或備註" onInput={e => narrow({q: e.currentTarget.value})} />
    <kbd title="按 / 開始搜尋" aria-hidden="true">/</kbd>
  </form>;
}

/** How old the numbers are. A narrow window shows it above the results instead of in the top bar. */
const Source = (props: {id?: string; class?: string}) => <p id={props.id} class={['source', props.class]}><span>{`${semesterName(catalog().semester)}人數為 ${asOf()} 的資料。`}</span><span>非官方工具，選課前請以學校系統為準。</span></p>;

export function Top() {
  return <header id="top">
    <h1><Mark />臺科大課程查詢</h1>
    <Search />
    <Source id="src" class="wide" />
    <button type="button" class="link" id="pull" data-act="pull" hidden={!LIVE} disabled={pulling()} onClick={() => pull()}>{pulling() ? '更新中…' : '更新資料'}</button>
  </header>;
}

const LEVELS: Record<string, string> = {ug: '大學部', gr: '研究所'};
/** The kinds of department, in the order in which most students need them. */
const KINDS: [name: string, RegExp][] = [['學系', /系$/], ['通識與共同科目', /^(?!.*(學士|碩士|研究所|專班|MBA))/], ['學士班與學士學位學程', /學士/], ['研究所與專班', /./]];

function Filters() {
  /** Those without a course of the chosen level come last, because picking one changes the level. */
  const choices = (key: 'dept' | 'dim', list: Choice[]) => {
    const other = LEVELS[otherLevel()];
    const all = list.map(c => ({...c, count: countOf(key, c.value, filters.level)}));
    return [...all.filter(c => c.count), ...all.filter(c => !c.count).map(c => ({...c, count: countOf(key, c.value, ''), away: other, group: `只開${other}的課，選了會換成${other}`})).filter(c => c.count)];
  };
  const depts = createMemo(() => {
    const kind = (name: string) => KINDS.findIndex(k => k[1].test(name));
    return [{value: '', text: '所有單位'}, ...choices('dept', Object.entries(catalog().depts).sort((a, b) => kind(a[1]) - kind(b[1])).map(([d, name]) => ({value: d, code: d, text: name, group: KINDS[kind(name)][0]})))];
  });
  const dims = createMemo(() => [{value: '', text: '向度不限'}, ...choices('dim', [{value: '*', text: '所有通識向度'}, ...[...new Set(catalog().courses.map(c => c.dim ?? '').filter(Boolean))].sort().map(d => ({value: d, code: d, text: DIMS[d] || `${d} 向度`}))])]);
  const total = (level: string, req = '') => catalog().courses.filter(c => (!level || c.level === level) && (!req || c.req === req)).length;
  const note = () => {
    const list = activeClass(), key = classKey(), ask = asking(), name = className();
    if (!filters.year) return '';
    if (!key) return filters.dept ? '這個單位沒有各年級的課表，所以列出它開的所有課。' : '再選一個單位，就會列出那個系這個年級的課。';
    if (list) return `學校排給${list.name}的課，${filters.own ? '只列出本系開的。' : `包括其他單位開的課。${list.others.length ? `${list.others.join('、')}沒有逐門列出。` : ''}`}`;
    if (ask?.key !== key || ask.state === 'asking') return `正在向學校查詢${name}的課，可能要等 10 秒左右…`;
    if (ask.state === 'none') return `學校沒有列出${name}的課，所以先列出這個單位開的課。`;
    return `現在查不到${name}的課${ask.until ? `，${hour(ask.until)} 後可以再試` : ''}。先列出這個單位開的課。`;
  };
  const pickTag = (tag: string, on: boolean) => narrow({tags: catalog().tags.filter(t => t === tag ? on : filters.tags.includes(t))});

  return <form id="filters" aria-label="篩選" onSubmit={e => e.preventDefault()}>
    <div class="selects">
      <Choose id="level" label="學制" hidden={!catalog().courses.some(c => c.level === 'gr')} usual="ug" value={filters.level} onPick={pickLevel} choices={[...Object.entries(LEVELS), ['', '大學部與研究所']].map(([value, text]) => ({value, text, count: total(value)}))} />
      <Choose id="dept" label="開課單位" width={760} value={filters.dept} onPick={dept => pickGroup('dept', dept)} choices={depts()} search="系名、簡稱或代碼，例如 資工、CS" />
      <Choose id="year" label="年級" hidden={!LIVE} value={filters.year} onPick={pickYear} choices={['年級不限', '一年級', '二年級', '三年級', '四年級'].map((text, i) => ({value: i ? String(i) : '', text}))} />
      <Choose id="dim" label="通識向度" width={300} many value={filters.dim} text={filters.dim.length > 1 ? `${[...filters.dim].join('、')} 向度` : undefined} onPick={flipDim} choices={dims()} done={`看 ${fmt(hits().length)} 門課`} />
      <Choose id="req" label="必選修" value={filters.req} onPick={req => narrow({req})} choices={[{value: '', text: '必修與選修'}, ...['必', '選'].map(req => ({value: req, text: `${req}修`, count: total(filters.level, req)}))]} />
    </div>
    <div id="classbar"><p id="classnote" role="status">{note()}</p>
      <Check id="own" title="不列出國文、英文等其他單位開的課" hidden={!activeClass()} text="只看本系開的課" on={filters.own} onChange={own => narrow({own})} /></div>
    <div class="chips" id="chips">
      <Check id="star" title="只列出按過星號的課" text={starCount() ? `已收藏 ${starCount()}` : '已收藏'} on={filters.star} onChange={pickStars} />
      <Check id="seats" text="還有名額" on={filters.seats} onChange={seats => narrow({seats})} />
      <Check id="fit" text="不與課表衝堂" disabled={free()} on={filters.fit} onChange={fit => narrow({fit})} />
      <Check id="open" title="隱藏備註為「遴選不開放選修」或「不開放電腦選課」的課" text="隱藏不開放自選" on={filters.open} onChange={open => narrow({open})} />
      <For each={catalog().tags}>{(tag, i) => <Check id={`tag${i()}`} tag={tag} text={tag} on={filters.tags.includes(tag)} onChange={on => pickTag(tag, on)} />}</For>
    </div>
  </form>;
}

/** The periods painted on the timetable. */
const Slots = () => <div id="slotbar" hidden={!filters.slots.length}>
  <p>時段 <b id="slottext">{sayAll(filters.slots)}</b></p>
  <Check id="within" text="整門課都在時段內" on={filters.within} onChange={within => narrow({within})} />
  <button type="button" class="link" data-act="slots" onClick={() => narrow({slots: []})}>清除時段</button>
</div>;

function Seats(props: {course: Course}) {
  const full = () => props.course.left <= 0;
  return <Show when={props.course.cap != null} fallback={<div class="seat num"><strong>{`${props.course.enrolled} 人`}</strong><span>不限人數</span></div>}>
    <div class={['seat', 'num', {full: full()}]}><strong>{full() ? '已滿' : `剩 ${props.course.left}`}</strong><span>{`${props.course.enrolled} / ${props.course.cap}`}</span>
      <i style={{'--part': Math.min(1, props.course.enrolled / (props.course.cap || 1))}} /></div>
  </Show>;
}

/** The list shows a past GPA only if the same teacher gave it. */
const gpa = (code: string) => { const g = grades[code]; return g?.sameTeacher ? `　GPA ${g.gpa.toFixed(2)}` : ''; };

function Row(props: {course: Course; at: number}) {
  const code = () => props.course.code, on = () => inPlan(code());
  const trouble = createMemo(() => free() ? null : conflict(props.course));
  const tags = () => [...(props.course.closed ? ['不開放自選'] : []), ...props.course.tags];
  return <li class={{at: pointed() === code()}} data-code={code()} style={{'grid-area': `${Math.floor(props.at / span().across) + 1}/${props.at % span().across + 1}`}} aria-posinset={props.at + 1} aria-setsize={hits().length}>
    <div class="what">
      <button type="button" class="open num" data-act="info" data-code={code()} onClick={() => setDetail(code())}><b>{props.course.name}<Bubble code={code()} /></b>{' '}
        <span class="meta"><span class="when">{props.course.when}</span>{`　${props.course.credit} 學分　${props.course.req ?? ''}修${props.course.dim ? `　${props.course.dim} 向度` : ''}`}<span data-gpa={code()}>{gpa(code())}</span></span>{' '}
        <span class="meta"><span class="code">{code()}</span>{`　${props.course.teacher || '教師未定'}　${deptName(props.course.dept)}`}</span></button>
      <Show when={trouble() || rankOf(code()) || tags().length}><div class="tags">
        <Show when={trouble()}>{t => <span class={t().class}>{t().text}</span>}</Show>
        <Show when={rankOf(code())}>{no => <span class="tag glaze hue num" style={glaze(code())}>{`志願 ${no()}`}</span>}</Show>
        <For each={tags()}>{tag => <span class="tag">{tag}</span>}</For></div></Show>
    </div>
    <Seats course={props.course} />
    <Star code={code()} />
    <button type="button" class="add" data-act="toggle" data-code={code()} aria-pressed={on() ? 'true' : 'false'} aria-label={`${on() ? '從課表移除' : '加入課表'} ${props.course.name}`} onClick={() => toggle(code())}>
      <Tick d={on() ? 'M3 9.5l4 4 8-9' : 'M9 2v14M2 9h14'} /></button>
  </li>;
}

function List() {
  let list!: HTMLUListElement;
  const all = createMemo(() => hits().map((course, at) => ({course, at})));
  /** The row with the focus stays, however far away it is scrolled. Otherwise the keyboard would lose its place. */
  const [held, setHeld] = createSignal('');
  const rows = createMemo(() => {
    const {from, to, across} = span(), some = all().slice(from * across, to * across);
    const kept = held() && !some.some(r => r.course.code === held()) && all().find(r => r.course.code === held());
    return !kept ? some : kept.at < from * across ? [kept, ...some] : [...some, kept];
  });
  onSettled(() => {
    const box = list.closest<HTMLElement>('#find')!;
    /* The timetable and the light on the row keep up with the rows that pass under a resting mouse. Browsers notice those
       only some time after the list has moved, so the row is looked up where the mouse was last seen. */
    let mouse: {x: number; y: number} | null = null;
    const seen = (e: MouseEvent) => { mouse = {x: e.clientX, y: e.clientY}; };
    const under = () => mouse && document.elementFromPoint(mouse.x, mouse.y)?.closest<HTMLElement>('#list li')?.dataset.code || '';
    const point = (e: Event) => setPointed((e.target as Element).closest('li')?.dataset.code ?? '');
    const scrolled = () => {
      look();
      // After a jump, the row under the mouse has yet to be drawn.
      flush();
      setPointed(under() || (list.querySelector<HTMLElement>('li:focus-within')?.dataset.code ?? ''));
    };
    const listeners = new AbortController(), {signal} = listeners;
    box.addEventListener('scroll', scrolled, {signal, passive: true});
    box.addEventListener('pointermove', e => { if (e.pointerType === 'touch') mouse = null; else seen(e); }, {signal, passive: true});
    box.addEventListener('pointerleave', () => { mouse = null; }, {signal});
    box.addEventListener('wheel', seen, {signal, passive: true});
    list.addEventListener('pointerover', point, {signal});
    list.addEventListener('focusin', e => { point(e); setHeld((e.target as Element).closest('li')?.dataset.code ?? ''); }, {signal});
    // On its way to the next button of a row the focus has not left it, and a held row would be gone before it arrived.
    list.addEventListener('focusout', e => { if (!list.contains(e.relatedTarget as Node | null)) { setPointed(under()); setHeld(''); } }, {signal});
    list.addEventListener('pointerleave', () => setPointed(''), {signal});
    const sizes = new ResizeObserver(measure);
    sizes.observe(box);
    sizes.observe(list);
    measure();
    return () => { listeners.abort(); sizes.disconnect(); };
  });
  return <ul ref={list} id="list" style={{'--lines': Math.ceil(hits().length / span().across)}}>
    <For each={rows()} keyed={r => r.course.code}>{r => <Row course={r().course} at={r().at} />}</For>
  </ul>;
}

export function Find() {
  const first = () => passed() ? hits()[passed()] : undefined;
  return <main id="find">
    <Source class="narrow" />
    <Filters />
    <div id="results">
    <div id="head">
      <h2 id="count" class="num"><b aria-live="polite">{fmt(hits().length)}</b>{' '}<span>門課</span><Show when={first()}>{c => <small aria-hidden="true">{`第 ${fmt(passed() + 1)} 門${filters.sort ? '' : `，${deptName(c().dept)}`}`}</small>}</Show></h2>
      <button type="button" id="up" title="回到最上面" aria-label="回到最上面" hidden={!far()} onClick={() => glide(document.getElementById('find')!, -Infinity)}><Tick d="M9 15V3M4 8l5-5 5 5" /></button>
      <button type="button" class="link" id="reset" data-act="reset" hidden={!anyFilter()} onClick={() => resetFilters()}>清除條件</button>
      <Choose id="sort" label="排序" quiet end value={filters.sort} onPick={sort => narrow({sort})} choices={[['', '預設排序'], ['left', '剩餘名額多的在前'], ['hot', '選課人數多的在前'], ['time', '上課時間早的在前'], ['credit', '學分多的在前']].map(([value, text]) => ({value, text}))} />
    </div>
    <Slots />
    <List />
    <div id="none" hidden={hits().length > 0}><p id="why" role="status">{wrong() || (filters.star && !starCount() ? '還沒有收藏的課。按課程旁邊的星號，就能在這裡找到它。' : '沒有符合的課。試著減少關鍵字，或清除條件。')}</p>
      <button type="button" class="link" id="wider" data-act="wider" hidden={!elsewhere()} onClick={() => narrow({level: otherLevel()})}>{`看${filters.level === 'ug' ? '研究所' : '大學部'}的 ${fmt(elsewhere())} 門`}</button></div>
    </div>
  </main>;
}
